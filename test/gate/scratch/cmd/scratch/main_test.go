//go:build lbatest

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/gate/scratch"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

const noChrome = "/nonexistent/lba-gate-no-chrome"

var (
	fakeBin    string
	scratchBin string
)

func TestMain(m *testing.M) { os.Exit(testMain(m)) }

func testMain(m *testing.M) int {
	// A test that forgets its fake fails here and cannot reach the real Chrome.
	for name, value := range map[string]string{scratch.EnvChrome: noChrome, scratch.EnvUIDrive: noChrome + "-uidrive"} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	dir, err := os.MkdirTemp("", "scratch-cli-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if fakeBin, err = repo.Build(dir, "./test/gate/scratch/cmd/fakechrome", "lbatest"); err == nil {
		scratchBin, err = repo.Build(dir, "./test/gate/scratch/cmd/scratch", "lbatest")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// bed is one prepared scratch run for the real program.
type bed struct {
	l    scratch.Layout
	dir  string
	log  string
	mode string
}

func newBed(t *testing.T, mode string) *bed {
	t.Helper()
	dir, err := os.MkdirTemp("", "lg")
	if err != nil {
		t.Fatal(err)
	}
	b := &bed{
		l:    scratch.Layout{Home: filepath.Join(dir, "home"), Root: filepath.Join(dir, "root")},
		dir:  dir,
		log:  filepath.Join(dir, "chrome.log"),
		mode: mode,
	}
	t.Cleanup(func() {
		if out, err := b.command("stop", "--stop-wait", "2s", "--lock-wait", "1s").CombinedOutput(); err != nil {
			t.Logf("cleanup stop: %v\n%s", err, out)
		}
		os.RemoveAll(dir)
	})
	out, err := b.command("prepare", "--home", b.l.Home, "--root", b.l.Root,
		"--out", filepath.Join(dir, "out")).CombinedOutput()
	if err != nil {
		t.Fatalf("prepare: %v\n%s", err, out)
	}
	return b
}

func (b *bed) env() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case scratch.EnvHome, scratch.EnvRoot, scratch.EnvOut, scratch.EnvDryRun:
		default:
			env = append(env, kv)
		}
	}
	return append(env,
		scratch.EnvHome+"="+b.l.Home, scratch.EnvRoot+"="+b.l.Root,
		scratch.EnvChrome+"="+fakeBin,
		"FAKECHROME_MODE="+b.mode, "FAKECHROME_LOG="+b.log, "FAKECHROME_TTL=30s",
		"SCRATCH="+scratchBin)
}

// command runs the program. prepare and stop list the pids named like Chrome, and
// another test package can run a fakechrome at the same time. With the name of no
// program, a process of that package cannot look like a real Chrome that went away.
func (b *bed) command(args ...string) *exec.Cmd {
	cmd := exec.Command(scratchBin, args...)
	cmd.Env = b.env()
	if len(args) > 0 && (args[0] == "prepare" || args[0] == "stop") {
		cmd.Env = append(cmd.Env, scratch.EnvChrome+"="+noChrome)
	}
	return cmd
}

// run returns stdout, stderr, and the exit code.
func (b *bed) run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	cmd := b.command(args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return stdout.String(), stderr.String(), 0
	case errors.As(err, &exit):
		return stdout.String(), stderr.String(), exit.ExitCode()
	}
	t.Fatalf("%v: %v", args, err)
	return "", "", 0
}

func (b *bed) records(t *testing.T) []scratch.Record {
	t.Helper()
	list, err := scratch.ReadRecords(b.l)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (b *bed) chromePids(t *testing.T) []int {
	t.Helper()
	data, err := os.ReadFile(b.log)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, m := range regexp.MustCompile(`"event":"start","pid":(\d+)`).FindAllSubmatch(data, -1) {
		pid, err := strconv.Atoi(string(m[1]))
		if err != nil {
			t.Fatal(err)
		}
		pids = append(pids, pid)
	}
	return pids
}

func waitFor(t *testing.T, limit time.Duration, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("%s: not after %s", what, limit)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func dead(pid int) bool {
	_, alive := scratch.RealProcs{}.Info(pid)
	return !alive
}

// waitClean waits until no recorded pid and no Chrome of this bed stays.
func (b *bed) waitClean(t *testing.T) {
	t.Helper()
	waitFor(t, 10*time.Second, "records empty", func() bool { return len(b.records(t)) == 0 })
	for _, pid := range b.chromePids(t) {
		waitFor(t, 10*time.Second, fmt.Sprintf("pid %d dead", pid), func() bool { return dead(pid) })
	}
}

// startInShell runs start in a shell with the shell as owner, and then tail. The
// tail command keeps sh -c from an exec of the last command, or the parent would be
// the test and never die.
func (b *bed) startInShell(t *testing.T, tail string) int {
	t.Helper()
	pidFile := filepath.Join(b.dir, "pid")
	cmd := exec.Command("/bin/sh", "-c",
		`"$SCRATCH" start --owner $$ --lock-wait 5s --stop-wait 3s > "$PIDFILE" || exit 9; `+tail)
	cmd.Env = append(b.env(), "PIDFILE="+pidFile)
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if exit != nil && exit.ExitCode() == 9 {
		t.Fatal("start failed in the shell")
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("pid file %q: %v", data, err)
	}
	return pid
}

func TestTeardownAfterExit(t *testing.T) {
	b := newBed(t, "ok")
	b.startInShell(t, "exit 0")
	b.waitClean(t)
}

func TestTeardownAfterCrash(t *testing.T) {
	b := newBed(t, "ok")
	b.startInShell(t, "kill -9 $$")
	b.waitClean(t)
}

func TestTeardownAfterSIGTERM(t *testing.T) {
	b := newBed(t, "ok")
	b.startInShell(t, "kill -TERM $$")
	b.waitClean(t)
}

func TestTeardownIgnoresTermThenKills(t *testing.T) {
	b := newBed(t, "ignore-term")
	cmd := exec.Command("/bin/sh", "-c", `"$SCRATCH" start --owner $$ --stop-wait 200ms; exit 0`)
	cmd.Env = b.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b.waitClean(t)
}

func TestTeardownKeepsHome(t *testing.T) {
	b := newBed(t, "ok")
	b.startInShell(t, "exit 0")
	b.waitClean(t)
	if _, err := os.Stat(b.l.Gate()); err != nil {
		t.Errorf("the watcher removed the home: %v", err)
	}
}

// waitLaunched waits for the first CDP call of a verb that stays in the foreground
// and returns its record. That call comes after launch, so the watcher exists. A
// kill before that point is the window that the next run's leftover rule covers.
func (b *bed) waitLaunched(t *testing.T) scratch.Record {
	t.Helper()
	waitFor(t, 5*time.Second, "first CDP call", func() bool {
		data, err := os.ReadFile(b.log)
		return err == nil && strings.Contains(string(data), `"event":"cdp"`)
	})
	return b.records(t)[0]
}

func writeFile(t *testing.T, path, text string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func stubext(t *testing.T) string {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "test", "gate", "stubext")
}

func TestTeardownSetupProcessKilled(t *testing.T) {
	b := newBed(t, "hang-cdp")
	uidrive := writeFile(t, filepath.Join(b.dir, "uidrive"), "#!/bin/sh\nexit 0\n", 0o700)
	setup := b.command("setup", "--ext", stubext(t), "--uidrive", uidrive, "--stop-wait", "3s")
	if err := setup.Start(); err != nil {
		t.Fatal(err)
	}
	r := b.waitLaunched(t)
	if err := setup.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	setup.Wait()
	if r.Owner != setup.Process.Pid {
		t.Errorf("owner = %d, want the verb, %d", r.Owner, setup.Process.Pid)
	}
	b.waitClean(t)
}

func TestTeardownDebugProcessSIGTERM(t *testing.T) {
	b := newBed(t, "hang-cdp")
	snippet := writeFile(t, filepath.Join(b.dir, "a.js"), "1", 0o600)
	debug := b.command("debug", "--ext-id", "abc", "--stop-wait", "3s", snippet)
	if err := debug.Start(); err != nil {
		t.Fatal(err)
	}
	b.waitLaunched(t)
	if err := debug.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	debug.Wait()
	b.waitClean(t)
}

func TestStartNoLockStopsChildExitsNonZero(t *testing.T) {
	b := newBed(t, "nolock")
	stdout, stderr, code := b.run(t, "start", "--owner", strconv.Itoa(os.Getpid()),
		"--lock-wait", "200ms", "--stop-wait", "3s")
	if code != 1 || stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	pids := b.chromePids(t)
	if len(pids) != 1 {
		t.Fatalf("pids = %v", pids)
	}
	if !dead(pids[0]) {
		t.Errorf("pid %d is alive", pids[0])
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v", list)
	}
}

func TestStartDefaultProfile(t *testing.T) {
	b := newBed(t, "ok")
	stdout, stderr, code := b.run(t, "start", "--owner", strconv.Itoa(os.Getpid()))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	pids := b.chromePids(t)
	if len(pids) != 1 || strings.TrimSpace(stdout) != strconv.Itoa(pids[0]) {
		t.Fatalf("stdout %q, pids %v", stdout, pids)
	}
	data, err := os.ReadFile(b.log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"argv":["--profile-directory=Default"]`) {
		t.Errorf("log = %s", data)
	}
}

// fakeRun starts the fake Chrome the way browser_launch would, so no verb has a
// record of it.
func (b *bed) fakeRun(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(fakeBin, "--profile-directory=Default")
	cmd.Env = append(b.env(), "CFFIXED_USER_HOME="+b.l.Home)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go cmd.Wait()
	pid := cmd.Process.Pid
	t.Cleanup(func() { cmd.Process.Kill() })
	waitFor(t, 5*time.Second, "lock", func() bool {
		got, ok := scratch.ReadLock(b.l.Data())
		return ok && got == pid
	})
	return pid
}

func TestPidPrintsLivePid(t *testing.T) {
	b := newBed(t, "ok")
	pid := b.fakeRun(t)
	stdout, stderr, code := b.run(t, "pid")
	if code != 0 || strings.TrimSpace(stdout) != strconv.Itoa(pid) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestPidNoLock(t *testing.T) {
	b := newBed(t, "ok")
	if stdout, _, code := b.run(t, "pid"); code != 1 || stdout != "" {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
	// A stale lock is no lock.
	if err := os.Symlink("host-2147483646", filepath.Join(b.l.Data(), "SingletonLock")); err != nil {
		t.Fatal(err)
	}
	if _, _, code := b.run(t, "pid"); code != 1 {
		t.Fatalf("exit %d with a stale lock", code)
	}
}

func TestAdoptRecordsLockPid(t *testing.T) {
	b := newBed(t, "ok")
	pid := b.fakeRun(t)
	stdout, stderr, code := b.run(t, "adopt", "--owner", strconv.Itoa(os.Getpid()))
	if code != 0 || strings.TrimSpace(stdout) != strconv.Itoa(pid) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	list := b.records(t)
	if len(list) != 1 || list[0].PID != pid || list[0].Kind != scratch.KindAdopt {
		t.Fatalf("records = %+v", list)
	}
	if _, stderr, code := b.run(t, "stop", "--stop-wait", "3s"); code != 0 {
		t.Fatalf("stop: exit %d: %s", code, stderr)
	}
	waitFor(t, 5*time.Second, "adopted pid dead", func() bool { return dead(pid) })
}

func TestAdoptWatcherStopsOnOwnerGone(t *testing.T) {
	b := newBed(t, "ok")
	pid := b.fakeRun(t)
	cmd := exec.Command("/bin/sh", "-c", `"$SCRATCH" adopt --owner $$ --stop-wait 3s; exit 0`)
	cmd.Env = b.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	waitFor(t, 10*time.Second, "adopted pid dead", func() bool { return dead(pid) })
}

func TestAdoptNoLock(t *testing.T) {
	b := newBed(t, "ok")
	if stdout, _, code := b.run(t, "adopt"); code != 1 || stdout != "" {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v", list)
	}
}

func TestStopPassRemovesHomeAndRoot(t *testing.T) {
	b := newBed(t, "ok")
	if _, stderr, code := b.run(t, "start", "--owner", strconv.Itoa(os.Getpid())); code != 0 {
		t.Fatalf("start: %s", stderr)
	}
	if _, stderr, code := b.run(t, "stop", "--pass", "--stop-wait", "3s"); code != 0 {
		t.Fatalf("stop: %s", stderr)
	}
	for _, dir := range []string{b.l.Home, b.l.Root} {
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stays: %v", dir, err)
		}
	}
}

func TestStopExitIsIdempotent(t *testing.T) {
	b := newBed(t, "ok")
	for range 2 {
		if _, stderr, code := b.run(t, "stop"); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	}
}

func TestPrepareOutputWorksInEval(t *testing.T) {
	dir, err := os.MkdirTemp("", "lg")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	script := `eval "$("$SCRATCH" prepare --home "$D/ho me" --root "$D/root" --out "$D/out")" && ` +
		`printf '%s\n' "$LBA_TEST_CHROME_HOME" "$LBA_TEST_ROOT" "$LBA_GATE_OUT"`
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Env = append(os.Environ(), "SCRATCH="+scratchBin, "D="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := filepath.Join(dir, "ho me") + "\n" + filepath.Join(dir, "root") + "\n" + filepath.Join(dir, "out") + "\n"
	if string(out) != want {
		t.Errorf("output %q, want %q", out, want)
	}
}

func TestUsageExitsTwo(t *testing.T) {
	cases := [][]string{
		{},
		{"nonsense"},
		{"start", "--bad-flag"},
		{"start", "stray"},
		{"start", "--owner", "-1"},
		{"start", "--owner", "2147483648"},
		{"start", "--lock-wait", "1"},
		{"setup"},
		{"debug"},
		{"debug", "--timeout", "0s", "a.js"},
		{"pid", "stray"},
		{"stop", "stray"},
		{"watch"},
		{"watch", "--home", "/x"},
		{"prepare", "stray"},
		{"preflight", "stray"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			cmd := exec.Command(scratchBin, args...)
			err := cmd.Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Fatalf("err = %v, want exit 2", err)
			}
		})
	}
}

func TestWatchRefusesRealHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(scratchBin, "watch", "--home", home, "--owner", "1")
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("err = %v, want exit 1", err)
	}
}

func TestFocusGuardExitsThree(t *testing.T) {
	b := newBed(t, "ok")
	uidrive := writeFile(t, filepath.Join(b.dir, "uidrive"), `#!/bin/sh
case "$1" in guard) exit 3;; esac
exit 0
`, 0o700)
	_, stderr, code := b.run(t, "setup", "--ext", stubext(t), "--uidrive", uidrive)
	if code != 3 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	b.waitClean(t)
}

// fakeApp makes an app bundle around a logging stub. The stub proves that no verb
// runs it.
func fakeApp(t *testing.T, dir string) (chrome, ran string) {
	t.Helper()
	contents := filepath.Join(dir, "Fake.app", "Contents")
	if err := os.MkdirAll(filepath.Join(contents, "MacOS"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(contents, "Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>156.0.8078.80</string></dict></plist>
`, 0o600)
	ran = filepath.Join(dir, "chrome-ran")
	chrome = writeFile(t, filepath.Join(contents, "MacOS", "Fake"), "#!/bin/sh\ntouch '"+ran+"'\n", 0o700)
	return chrome, ran
}

// grantState returns a fake uidrive with this answer to check.
func grantState(accessibility, screenRecording, locked bool) string {
	return fmt.Sprintf(`#!/bin/sh
case "$1" in check)
  echo accessibility=%t
  echo screen_recording=%t
  echo screen_locked=%t;;
esac
`, accessibility, screenRecording, locked)
}

var allGranted = grantState(true, true, false)

// listFiles returns every path under dir.
func listFiles(t *testing.T, dir string) []string {
	t.Helper()
	var list []string
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err == nil {
			list = append(list, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestDryRunStartsNoChrome(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	chrome, ran := fakeApp(t, dir)
	uidrive := writeFile(t, filepath.Join(dir, "uidrive"), allGranted, 0o700)
	cmd := exec.Command(scratchBin, "preflight", "--chrome", chrome, "--uidrive", uidrive)
	cmd.Env = append(os.Environ(), scratch.EnvDryRun+"=1", "TMPDIR="+tmp)
	out, _ := cmd.CombinedOutput() // cliclick may be missing, and that is a FAIL line.
	for _, want := range []string{"PASS accessibility", "PASS screen recording", "PASS screen unlocked",
		"PASS Chrome version: 156.0.8078.80", " cliclick", "SKIP self-test"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %q in %q", want, out)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a dry run ran Chrome")
	}
	if list := listFiles(t, tmp); !slices.Equal(list, []string{tmp}) {
		t.Errorf("a dry run wrote %q", list)
	}
}

func TestDryRunFailedCheckExitsOne(t *testing.T) {
	dir := t.TempDir()
	chrome, _ := fakeApp(t, dir)
	cmd := exec.Command(scratchBin, "preflight", "--chrome", chrome, "--uidrive", filepath.Join(dir, "none"))
	cmd.Env = append(os.Environ(), scratch.EnvDryRun+"=1")
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("err = %v, want exit 1", err)
	}
}

// makeEnv removes what an outer make or a GOFLAGS tag would leak into a child make.
func makeEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "MAKEFLAGS", "MFLAGS", "MAKELEVEL", "GOFLAGS":
		default:
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}

// The fake uidrive gives the grant state, so the result does not depend on the
// grants or the screen of this computer. The fake uidrive wins over the real one
// that make builds, because LBA_GATE_UIDRIVE comes before the file beside scratch.
func TestMakeGatePreflightDryRun(t *testing.T) {
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Skipf("swiftc not found: %v", err)
	}
	for _, tc := range []struct {
		name    string
		uidrive string
		dryRun  string
		want    []string
		mayPass bool // cliclick may be missing, and that is a FAIL line.
	}{
		{"all granted", allGranted, "1", []string{"PASS accessibility", "PASS screen recording",
			"PASS screen unlocked", "PASS Chrome version", " cliclick", "SKIP self-test"}, true},
		{"locked screen", grantState(true, true, true), "1", []string{"FAIL screen unlocked",
			"NEEDS PERSON: unlock the screen", "SKIP self-test"}, false},
		{"grants missing", grantState(false, false, false), "1", []string{"FAIL accessibility",
			"FAIL screen recording", "NEEDS PERSON: grant Accessibility",
			"NEEDS PERSON: grant Screen Recording", "SKIP self-test"}, false},
		// With no dry run a failed check is the only thing that stops the self-test.
		{"locked screen, no dry run", grantState(true, true, true), "0", []string{"FAIL screen unlocked",
			"NEEDS PERSON: unlock the screen", "SKIP self-test: a check failed"}, false},
		{"grants missing, no dry run", grantState(false, true, false), "0", []string{"FAIL accessibility",
			"NEEDS PERSON: grant Accessibility", "SKIP self-test: a check failed"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tmp := filepath.Join(dir, "tmp")
			if err := os.Mkdir(tmp, 0o700); err != nil {
				t.Fatal(err)
			}
			chrome, ran := fakeApp(t, dir)
			uidrive := writeFile(t, filepath.Join(dir, "fake-uidrive"), tc.uidrive, 0o700)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "make", "--no-print-directory", "gate-preflight",
				"GATE_BIN="+filepath.Join(dir, "bin"))
			cmd.Dir = root
			cmd.Env = makeEnv(scratch.EnvDryRun+"="+tc.dryRun, scratch.EnvChrome+"="+chrome,
				scratch.EnvUIDrive+"="+uidrive, "TMPDIR="+tmp)
			out, err := cmd.CombinedOutput()
			for _, want := range tc.want {
				if !strings.Contains(string(out), want) {
					t.Errorf("no %q in %q", want, out)
				}
			}
			var exit *exec.ExitError
			if !tc.mayPass && !errors.As(err, &exit) {
				t.Errorf("make: got %v, want a non-zero exit", err)
			}
			if _, err := os.Stat(ran); err == nil {
				t.Error("preflight ran Chrome")
			}
			// swiftc and go use TMPDIR too, so only this folder tells.
			if _, err := os.Stat(filepath.Join(tmp, "lba-gate")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("preflight made its folder: %v", err)
			}
		})
	}
}
