package launch

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/fakechrome"
)

// These tests run only a fake script under t.TempDir. No test in this file may
// call paths.ChromePath. In a test build with LBA_TEST_CHROME_HOME it is the real
// Chrome.

const (
	fakeBinary = "/nonexistent/chrome" // Command runs nothing.
	waitLimit  = 5 * time.Second
)

// startFake writes the fake and starts it through Start. It returns the folder of
// the logs.
func startFake(t *testing.T, tail fakechrome.Tail) (*Process, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "chrome")
	fakechrome.Write(t, path, tail)
	p, err := Start(path, "Default")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return p, dir
}

// waitDone waits for the process to exit.
func waitDone(t *testing.T, p *Process) {
	t.Helper()
	select {
	case <-p.Done():
	case <-time.After(waitLimit):
		t.Fatal("the fake did not exit")
	}
}

// waitRun waits for the log of one run.
func waitRun(t *testing.T, dir string) fakechrome.Run {
	t.Helper()
	return fakechrome.WaitRuns(t, dir, 1, waitLimit)[0]
}

// wantExitCode fails unless err is an exit with this code.
func wantExitCode(t *testing.T, err error, code int) {
	t.Helper()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != code {
		t.Errorf("exit error %v, want exit %d", err, code)
	}
}

// TestCommandArgsR9 pins rule R9 and test T19: the binary and one argument.
func TestCommandArgsR9(t *testing.T) {
	cmd, err := Command(fakeBinary, "Default")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{fakeBinary, "--profile-directory=Default"}; !slices.Equal(cmd.Args, want) {
		t.Fatalf("args %q, want %q", cmd.Args, want)
	}
	for _, flag := range []string{
		"--remote-debugging-port",
		"--remote-debugging-pipe",
		"--enable-automation",
		"--load-extension",
		"--disable-extensions",
		"--headless",
		"--user-data-dir",
	} {
		for _, arg := range cmd.Args {
			if strings.HasPrefix(arg, flag) {
				t.Errorf("args hold the forbidden flag %s", flag)
			}
		}
	}
}

func TestCommandOneArgumentForAnyDir(t *testing.T) {
	for _, dir := range []string{"--enable-automation", "Profile 1", "a --headless", "x\n--headless", ""} {
		cmd, err := Command(fakeBinary, dir)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{fakeBinary, "--profile-directory=" + dir}; !slices.Equal(cmd.Args, want) {
			t.Errorf("args %q, want %q", cmd.Args, want)
		}
	}
}

// TestCommandEnv pins the environment of Chrome: the real home, the kept variables
// of the client, and nothing else. CFFIXED_USER_HOME is the case of the review of
// 2026-11-22: it moves the home folder that Chrome sees, as --user-data-dir does.
func TestCommandEnv(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LBA_TEST_CHROME_HOME", "") // Empty means unset.
	t.Setenv("LBA_TEST_ROOT", "")        // A tagged build passes a root to Chrome.
	t.Setenv("HOME", "/fake/home")
	kept := map[string]string{"PATH": "/kept/bin", "TMPDIR": "/kept/tmp", "LANG": "kept.UTF-8", "LC_ALL": "kept"}
	for name, value := range kept {
		t.Setenv(name, value)
	}
	dropped := []string{"CFFIXED_USER_HOME", "MAC_CHROMIUM_TMPDIR", "DYLD_INSERT_LIBRARIES", "LBA_HOME", "LBA_FAKECHROME_DROPPED"}
	for _, name := range dropped {
		t.Setenv(name, "/fake/"+name)
	}
	cmd, err := Command(fakeBinary, "Default")
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	for _, kv := range cmd.Env {
		name, value, _ := strings.Cut(kv, "=")
		if _, twice := got[name]; twice {
			t.Errorf("%s is in the environment two times", name)
		}
		got[name] = value
		if name != "HOME" && !slices.Contains(keptEnv, name) && !strings.HasPrefix(name, keptEnvPrefix) {
			t.Errorf("%s passed, and it is not a kept variable", name)
		}
	}
	if got["HOME"] != u.HomeDir {
		t.Errorf("HOME %q, want the real home %q", got["HOME"], u.HomeDir)
	}
	for name, want := range kept {
		if got[name] != want {
			t.Errorf("%s = %q, want %q", name, got[name], want)
		}
	}
	for _, name := range dropped {
		if value, ok := got[name]; ok {
			t.Errorf("%s = %q passed from the client", name, value)
		}
	}
	if cmd.Dir != u.HomeDir { // Chrome outlives the client, so it must not hold its folder.
		t.Errorf("folder %q, want %q", cmd.Dir, u.HomeDir)
	}
}

// TestStartDropsClientCFHome runs the fake, so the check is on the environment that
// the process got and not on the list of Command.
func TestStartDropsClientCFHome(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LBA_TEST_CHROME_HOME", "") // Empty means unset.
	t.Setenv("HOME", "/fake/home")
	t.Setenv("CFFIXED_USER_HOME", "/fake/cf")
	p, dir := startFake(t, fakechrome.Exit(0))
	waitDone(t, p)
	if r := waitRun(t, dir); r.CFHome != "" || r.Home != u.HomeDir {
		t.Errorf("CF home %q, home %q, want none and %q", r.CFHome, r.Home, u.HomeDir)
	}
}

func TestCommandSetsid(t *testing.T) {
	cmd, err := Command(fakeBinary, "Default")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatalf("attributes %+v, want Setsid", cmd.SysProcAttr)
	}
	_, dir := startFake(t, fakechrome.Hold)
	pid := waitRun(t, dir).PID
	if got, err := syscall.Getpgid(pid); err != nil || got != pid {
		t.Errorf("process group %d, %v, want %d", got, err, pid)
	}
}

func TestStartNilStdio(t *testing.T) {
	cmd, err := Command(fakeBinary, "Default")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Errorf("stdio %v, %v, %v, want nil", cmd.Stdin, cmd.Stdout, cmd.Stderr)
	}
	// Each of the three is a character device, /dev/null, and not a terminal or a pipe.
	const check = "[ -c /dev/fd/0 ] && [ -c /dev/fd/1 ] && [ -c /dev/fd/2 ] && ! [ -t 1 ]"
	p, _ := startFake(t, check)
	waitDone(t, p)
	if p.err != nil {
		t.Errorf("the check failed: %v", p.err)
	}
}

func TestStartNonZeroExitIsNoError(t *testing.T) {
	p, dir := startFake(t, fakechrome.Exit(21))
	waitDone(t, p)
	wantExitCode(t, p.err, 21)
	if got := fakechrome.Runs(t, dir); len(got) != 1 {
		t.Errorf("runs %+v, want one", got)
	}
}

func TestStartMissingBinary(t *testing.T) {
	p, err := Start(filepath.Join(t.TempDir(), "missing"), "Default")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want a missing file", err)
	}
	if p != nil {
		t.Errorf("got process %+v", p)
	}
}

func TestStartNotExecutable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(path, "Default"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("got %v, want a permission error", err)
	}
}

func TestRunningFalseAfterExit(t *testing.T) {
	p, _ := startFake(t, fakechrome.Exit(0))
	waitDone(t, p)
	if p.Running() {
		t.Error("Running is true after the exit")
	}
	if p.err != nil {
		t.Errorf("exit error %v", p.err)
	}
}

func TestRunningTrueWhileHeld(t *testing.T) {
	p, dir := startFake(t, fakechrome.Hold)
	pid := waitRun(t, dir).PID
	if !p.Running() {
		t.Error("Running is false during the run")
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitDone(t, p)
	if p.Running() {
		t.Error("Running is true after the exit")
	}
}
