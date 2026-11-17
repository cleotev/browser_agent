//go:build lbatest

package m2

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests run cc6.sh with no Chrome: bash -n, its rules, the dry form in an empty
// environment, and the real form on the stub of the M1 tests (../testdata/m1stub.sh)
// with the real cc6verdict. Only gate step G1 runs the real form on Chrome. Package
// acceptance holds the M1 helpers and a test cannot import it, so the few helpers that
// these tests need are here, with a cc6 name.

const cc6Script = "cc6.sh"

// cc6ShFlow is the run order of the parts of the CC6 step: the ids of CC6_FLOW.
var cc6ShFlow = []string{"unpair", "pin", "chrome", "client", "before", "panel", "pick", "label", "save", "evidence", "status", "verdict"}

// cc6ShPlist gives the Chrome version of a stub run.
const cc6ShPlist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>1.2.3.4</string></dict></plist>`

// cc6ShAX is each uidrive list of a stub run: the form, the typed label, and state B1,
// so no panel read misses.
const cc6ShAX = `[1] role=AXStaticText depth=16 AXValue="Pick the profile of this browser"
[2] role=AXStaticText depth=17 AXValue="LBA-LABEL-1"
[3] role=AXButton depth=16 AXTitle="Change"
`

func cc6ShRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func cc6ShWrite(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// cc6Tree writes a tree with the frame and a copy of cc6.sh at their paths, with the
// old and new pairs applied to the copy, and a built extension. It returns the path of
// the copy. The script finds the frame, and the frame finds the tree, from their paths.
func cc6Tree(t *testing.T, pairs ...string) string {
	t.Helper()
	tree := t.TempDir()
	body := cc6ShRead(t, cc6Script)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(body, pairs[i]) {
			t.Fatalf("cc6.sh has no %q", pairs[i])
		}
	}
	body = strings.NewReplacer(pairs...).Replace(body)
	script := filepath.Join(tree, "test", "acceptance", "m2", "cc6.sh")
	cc6ShWrite(t, script, body, 0o755)
	cc6ShWrite(t, filepath.Join(tree, "test", "acceptance", "m1_chrome.sh"), cc6ShRead(t, filepath.Join("..", "m1_chrome.sh")), 0o755)
	cc6ShWrite(t, filepath.Join(tree, "extension", "dist", "worker.js"), "", 0o600)
	cc6ShWrite(t, filepath.Join(tree, "extension", "manifest.json"), `{"version":"0.1.0"}`, 0o600)
	return script
}

// cc6Result is the end of one run.
type cc6Result struct {
	stdout, stderr string
	code           int
}

// cc6Run runs argv in the folder dir with the environment env.
func cc6Run(t *testing.T, dir string, env []string, argv ...string) cc6Result {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if exit := (*exec.ExitError)(nil); !errors.As(err, &exit) {
			t.Fatal(err)
		}
	}
	return cc6Result{stdout: stdout.String(), stderr: stderr.String(), code: cmd.ProcessState.ExitCode()}
}

// cc6Env returns the environment of this process with no variable of the gate, the
// frame, the stub, or the script, and with no PATH, HOME, TMPDIR, or variable that
// changes how bash starts. Then extra follows.
func cc6Env(extra ...string) []string {
	drop := []string{"GATE_DRY_RUN", "PATH", "HOME", "TMPDIR", "BASH_ENV", "ENV", "CDPATH", "SHELLOPTS", "BASHOPTS"}
	prefixes := []string{"LBA_", "M1_", "M1STUB_", "CC2_", "CC6_", "BASH_FUNC_"}
	var names []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(drop, name) || slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
			names = append(names, name)
		}
	}
	return append(repo.EnvWithout(names...), extra...)
}

// cc6ShLines returns the lines of out with no last empty line.
func cc6ShLines(out string) []string {
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// cc6ShVerdicts returns each line of out that starts as a CC6 line, which the gate parses.
func cc6ShVerdicts(out string) []string {
	verdict := regexp.MustCompile(`^CC6 (PASS|FAIL)`)
	return slices.DeleteFunc(cc6ShLines(out), func(line string) bool { return !verdict.MatchString(line) })
}

func TestCC6ScriptSyntax(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("/bin/bash", "-n", cc6Script).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := cc6Tree(t, "cc6_main() {", "cc6_main() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// TestCC6ScriptRule pins what a run cannot show. The frame owns the pid, uidrive, and
// each path of the scratch Chrome, and a gate script starts Chrome with no flag (R9).
func TestCC6ScriptRule(t *testing.T) {
	t.Parallel()
	info, err := os.Stat(cc6Script)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o755 {
		t.Errorf("mode %o, want 755", mode)
	}
	text := cc6ShRead(t, cc6Script)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"\nset -eu\n",
		"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/../m1_chrome.sh\"\n",
		"\nM1_SECTIONS=cc6\n", "\nM1_SOFT=1 ", "\nM1_NOTE_MAX=800\n",
		"\nCC6_PROFILE='" + CC6Profile + "'\n", "\nCC6_LABEL=" + CC6Label + "\n",
		"\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || cc6_main \"$@\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	for _, id := range cc6ShFlow {
		if n := strings.Count(text, "\ncc6_"+id+"() {"); n != 1 {
			t.Errorf("%d functions cc6_%s, want 1", n, id)
		}
	}
	var code []string
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	body := strings.Join(code, "")
	for _, banned := range []string{
		`/uidrive"`, "CC2_PID=", "scratch pid", "Application Support", "$LBA_TEST_CHROME_HOME/", "kill",
		"--remote-debugging", "--enable-automation", "--load-extension", "--headless", "--user-data-dir",
		"<<", "mapfile", "readarray", "declare -A",
	} {
		if strings.Contains(body, banned) {
			t.Errorf("the script has %q", banned)
		}
	}
	// jq -R damages a long line of multi-byte text (issue 61), and a tool from PATH can be
	// the GNU one.
	raw := regexp.MustCompile(`jq\b[^|]*\s(-[a-zA-Z]*R\b|--raw-input\b)`)
	bare := regexp.MustCompile(`(^|[\s;|&(!])(stat|cmp|jq)\s`)
	for _, line := range code {
		if raw.MatchString(line) {
			t.Errorf("a reader with jq -R: %q", line)
		}
		if bare.MatchString(line) {
			t.Errorf("a tool with no /usr/bin path: %q", line)
		}
	}
}

// cc6DryBin returns the folder of PATH and M1_BIN for the dry form: dirname, which the
// source lines need, and a stub under each other tool name that logs its call in log.
func cc6DryBin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Symlink("/usr/bin/dirname", filepath.Join(dir, "dirname")); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "log")
	for _, tool := range []string{
		"scratch", "uidrive", "lba", "probe", "server", "cc6verdict", "go", "rsync",
		"jq", "cp", "rm", "mkdir", "sleep", "cat", "grep", "stat", "cmp",
	} {
		cc6ShWrite(t, filepath.Join(dir, tool), "#!/bin/sh\necho \""+tool+" $*\" >> '"+log+"'\n", 0o700)
	}
	return dir
}

// cc6ShFiles returns each path under root with its size, mode, and time.
func cc6ShFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, fmt.Sprintf("%s %d %v %v", path, info.Size(), info.Mode(), info.ModTime()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// cc6ShWantDry checks one dry run: the PREREQ lines first, then STEP CC6, a PLAN line
// for each part in flow order, and STEP END. It has no CC6 line and no step for a person.
func cc6ShWantDry(t *testing.T, name string, r cc6Result) {
	t.Helper()
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("%s: exit %d, stderr %q\n%s", name, r.code, r.stderr, r.stdout)
	}
	lines := cc6ShLines(r.stdout)
	n := slices.IndexFunc(lines, func(line string) bool { return !strings.HasPrefix(line, "PREREQ ") })
	if n < 1 {
		t.Fatalf("%s: the PREREQ lines must come first:\n%s", name, r.stdout)
	}
	rest := lines[n:]
	if len(rest) != len(cc6ShFlow)+2 || !strings.HasPrefix(rest[0], "STEP CC6: ") || !strings.HasPrefix(rest[len(rest)-1], "STEP END: ") {
		t.Fatalf("%s: want STEP CC6, %d PLAN lines, and STEP END after the PREREQ lines:\n%s", name, len(cc6ShFlow), r.stdout)
	}
	for i, id := range cc6ShFlow {
		if !strings.HasPrefix(rest[i+1], "PLAN "+id+": ") {
			t.Errorf("%s: line %q, want PLAN %s", name, rest[i+1], id)
		}
	}
	for _, want := range []string{"PREREQ tool cc6verdict: ", CC6Profile, CC6Label, "b1-bound.png"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("%s: no %q:\n%s", name, want, r.stdout)
		}
	}
	if v := cc6ShVerdicts(r.stdout); len(v) != 0 || strings.Contains(r.stdout, "\nCC6 ") {
		t.Errorf("%s: a dry run has no CC6 line:\n%s", name, r.stdout)
	}
	text := strings.ToLower(r.stdout)
	for _, word := range []string{"person", "manual", "by hand", "press enter"} {
		if strings.Contains(text, word) {
			t.Errorf("%s: a step for a person, %q:\n%s", name, word, r.stdout)
		}
	}
}

// TestCC6DryRun runs the dry form with PATH on a folder of logging stubs and empty
// folders, so any tool that a dry run reaches leaves a log line.
func TestCC6DryRun(t *testing.T) {
	t.Parallel()
	script := cc6Tree(t)
	tree := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(script))))
	bin := cc6DryBin(t)
	home, tmp, cwd := t.TempDir(), t.TempDir(), t.TempDir()
	env := func(m1Bin string, extra ...string) []string {
		return cc6Env(append([]string{
			"PATH=" + bin, "HOME=" + home, "TMPDIR=" + tmp, "M1_BIN=" + m1Bin,
			"M1_CHROME_PLIST=" + filepath.Join(bin, "missing", "Info.plist"),
		}, extra...)...)
	}
	before := cc6ShFiles(t, tree)

	// (a) and (b): GATE_DRY_RUN=1 on a direct exec, and --dry-run, give one output.
	first := ""
	for _, m1Bin := range []string{"", bin} {
		for _, tc := range []struct {
			name string
			env  []string
			argv []string
		}{
			{name: "GATE_DRY_RUN=1", env: env(m1Bin, "GATE_DRY_RUN=1"), argv: []string{script}},
			{name: "--dry-run", env: env(m1Bin), argv: []string{"/bin/bash", script, "--dry-run"}},
		} {
			name := fmt.Sprintf("%s, M1_BIN %q", tc.name, m1Bin)
			r := cc6Run(t, cwd, tc.env, tc.argv...)
			cc6ShWantDry(t, name, r)
			if first == "" {
				first = r.stdout
			} else if r.stdout != first {
				t.Errorf("%s: output differs from the first dry run:\n%s\nwant:\n%s", name, r.stdout, first)
			}
		}
	}

	// (c) Bad usage.
	for _, extra := range [][]string{nil, {"GATE_DRY_RUN=1"}} {
		r := cc6Run(t, cwd, env(bin, extra...), "/bin/bash", script, "--bogus")
		if r.code != 2 || !strings.HasPrefix(r.stderr, "usage: ") || len(cc6ShVerdicts(r.stdout)) != 0 {
			t.Errorf("--bogus with %q: exit %d, stderr %q\n%s", extra, r.code, r.stderr, r.stdout)
		}
	}

	// (d) Only the value 1 selects the dry form. The real form with no M1_BIN stops at
	// the prerequisite, and its last line is the CC6 line.
	for _, value := range []string{"0", "true"} {
		r := cc6Run(t, cwd, env("", "GATE_DRY_RUN="+value), script)
		lines := cc6ShLines(r.stdout)
		v := cc6ShVerdicts(r.stdout)
		if r.code != 1 || !strings.Contains(r.stdout, "FAIL prereq: M1_BIN is not set") || len(v) != 1 ||
			!strings.HasPrefix(lines[len(lines)-1], "CC6 FAIL ") {
			t.Errorf("GATE_DRY_RUN=%s: exit %d, stderr %q\n%s", value, r.code, r.stderr, r.stdout)
		}
	}

	// (e) A part with no function stops the dry form.
	broken := cc6Tree(t, "cc6_pick() {", "cc6_gone() {")
	if r := cc6Run(t, cwd, env(bin, "GATE_DRY_RUN=1"), broken); r.code != 1 || !strings.Contains(r.stdout, "FAIL CC6: no function cc6_pick") {
		t.Errorf("a part with no function: exit %d, stderr %q\n%s", r.code, r.stderr, r.stdout)
	}

	if _, err := os.Stat(filepath.Join(bin, "log")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a stub ran: %s", cc6ShRead(t, filepath.Join(bin, "log")))
	}
	for _, dir := range []string{home, tmp, cwd} {
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Errorf("%s holds %v, err %v, want nothing", dir, entries, err)
		}
	}
	if after := cc6ShFiles(t, tree); !slices.Equal(after, before) {
		t.Errorf("the tree changed:\n%q\nwant:\n%q", after, before)
	}
}

// cc6Stubs returns a folder with the M1 stub under each tool name, the real cc6verdict,
// and the canned answers of one run. step3 is the browser_status text at step 3.
func cc6Stubs(t *testing.T, verdict, step3 string) string {
	t.Helper()
	dir := t.TempDir()
	stub := cc6ShRead(t, filepath.Join("..", "testdata", "m1stub.sh"))
	for _, tool := range []string{"scratch", "uidrive", "lba", "probe", "server"} {
		cc6ShWrite(t, filepath.Join(dir, tool), stub, 0o700)
	}
	if err := os.Symlink(verdict, filepath.Join(dir, "cc6verdict")); err != nil {
		t.Fatal(err)
	}
	cc6ShWrite(t, filepath.Join(dir, "Info.plist"), cc6ShPlist, 0o600)
	unpaired := cc6Status(t, false, nil, nil)
	cc6ShWrite(t, filepath.Join(dir, "canned", "cc1-ready.lines"), cc6Encode(t, cc6Call(1, unpaired, false))+"\n", 0o600)
	cc6ShWrite(t, filepath.Join(dir, "canned", "cc6.lines"), string(cc6Probe(t, cc6Call(3, step3, false))), 0o600)
	cc6ShWrite(t, filepath.Join(dir, "canned", "ax"), cc6ShAX, 0o600)
	// By the stub, the first press or click-on exits 5 and the third exits 4. The CC6
	// controls have one match each and show at once, so the counter starts after both.
	cc6ShWrite(t, filepath.Join(dir, "press"), "3", 0o600)
	return dir
}

// cc6StubEnv is the environment of a stub run. A stub takes no time, so each wait is at
// its lowest. CC2_PID is set to prove that the script does not take it from outside.
func cc6StubEnv(t *testing.T, dir, mode string) []string {
	t.Helper()
	return cc6Env("PATH="+dir+":/usr/bin:/bin", "HOME=/var/empty", "TMPDIR="+t.TempDir(), "M1_BIN="+dir,
		"M1_CHROME_PLIST="+filepath.Join(dir, "Info.plist"), "M1_SETTLE=0", "M1_STOP_TRIES=1", "M1_READY_TRIES=1",
		"M1_BUTTON_WAIT=0", "M1_PANEL_TRIES=1", "M1_PANEL_POLL=0", "M1STUB_DIR="+dir, "M1STUB_MODE="+mode,
		"CC2_PID=1", "CC6_SAVE_WAIT=1")
}

// cc6ShWantStopped checks that each stub that stayed in the background got its stop.
func cc6ShWantStopped(t *testing.T, log []string) {
	t.Helper()
	n := 0
	for _, line := range log {
		pid, ok := strings.CutPrefix(line, "background pid ")
		if !ok {
			continue
		}
		n++
		p, err := strconv.Atoi(pid)
		if err != nil {
			t.Fatal(err)
		}
		if !errors.Is(syscall.Kill(p, 0), syscall.ESRCH) {
			t.Errorf("pid %d still runs", p)
		}
	}
	if n == 0 {
		t.Errorf("no background pid in the log: %q", log)
	}
}

// cc6ShUI applies the pid rule to the log of a run: one Chrome, from scratch start of
// Profile 1, and each uidrive call but the lock read names its pid, before its stop.
// It returns that pid, the uidrive calls that act or take an image, and the stops.
func cc6ShUI(t *testing.T, log []string) (pid string, acts, stops []string) {
	t.Helper()
	now, starts := "", 0
	for _, line := range log {
		f := strings.Fields(line)
		switch {
		case len(f) == 0:
		case strings.HasPrefix(line, "scratch start "):
			starts++
			if !strings.HasPrefix(line, "scratch start --profile "+CC6Profile+" --owner ") {
				t.Errorf("%q, want a start of %s", line, CC6Profile)
			}
		case f[0] == "printed":
			pid, now = f[1], f[1]
		case line == "uidrive check": // The lock read of a failed step names no pid.
		case f[0] == "uidrive":
			if len(f) < 3 || now == "" || f[2] != now {
				t.Errorf("%q, want pid %q", line, now)
			}
			if slices.Contains([]string{"press", "click-on", "click", "activate", "type", "key", "shot"}, f[1]) {
				acts = append(acts, line)
			}
		case strings.HasPrefix(line, "scratch stop"):
			now = ""
			stops = append(stops, strings.TrimPrefix(line, "scratch "))
		}
	}
	if starts != 1 || pid == "" {
		t.Errorf("%d starts and pid %q, want one Chrome", starts, pid)
	}
	return pid, acts, stops
}

// cc6ShWantList checks the probe list of the client: browser_status, the wait for
// cc6.go, browser_status, and the wait that cc2_probe adds.
func cc6ShWantList(t *testing.T, out string) {
	t.Helper()
	var list []struct {
		Call     string `json:"call"`
		WaitFile string `json:"wait_file"`
		Timeout  string `json:"timeout"`
	}
	if err := json.Unmarshal([]byte(cc6ShRead(t, filepath.Join(out, "cc6.json"))), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 || list[0].Call != "browser_status" || list[2].Call != "browser_status" ||
		list[1].WaitFile != filepath.Join(out, "cc6.go") || list[1].Timeout != "300s" ||
		list[3].WaitFile != filepath.Join(out, "cc6.done") {
		t.Errorf("cc6.json: %+v", list)
	}
}

func TestCC6StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc6verdict", "lbatest")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := repo.Build(t.TempDir(), "./test/probe")
	if err != nil {
		t.Fatal(err)
	}
	good, unpaired := cc6Good(t), cc6Status(t, false, nil, nil)
	for _, tt := range []struct {
		name, mode, step3 string
		code              int
		stops             []string // Each stop, with @<home> after it.
	}{
		{name: "pass", step3: good, code: 0, stops: []string{"stop", "stop --pass"}},
		// The failed step stops its Chrome once more, and END still runs.
		{name: "no-save", mode: "no-save", step3: unpaired, code: 1, stops: []string{"stop", "stop", "stop --pass"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := cc6Stubs(t, verdict, tt.step3)
			out := filepath.Join(dir, "gate", "out")
			home := filepath.Join(dir, "gate", "home")
			r := cc6Run(t, t.TempDir(), cc6StubEnv(t, dir, tt.mode), "/bin/bash", cc6Tree(t))
			log := cc6ShLines(cc6ShRead(t, filepath.Join(dir, "log")))
			cc6ShWantStopped(t, log)
			if r.code != tt.code {
				t.Fatalf("exit %d, want %d, stderr %q\n%s", r.code, tt.code, r.stderr, r.stdout)
			}
			if r.stderr != "" {
				t.Errorf("stderr %q", r.stderr)
			}

			// One CC6 line, and it is the last line, after the evidence folder.
			lines := cc6ShLines(r.stdout)
			last := lines[len(lines)-1]
			if v := cc6ShVerdicts(r.stdout); len(v) != 1 || v[0] != last {
				t.Errorf("CC6 lines %q, want one, the last line:\n%s", v, r.stdout)
			}
			if len(lines) < 2 || lines[len(lines)-2] != "EVIDENCE "+out {
				t.Errorf("no EVIDENCE %s before the CC6 line:\n%s", out, r.stdout)
			}
			if !strings.Contains(r.stdout, "\nPASS END: ") {
				t.Errorf("no PASS END line:\n%s", r.stdout)
			}
			switch tt.name {
			case "pass":
				if last != CC6Pass || !strings.Contains(r.stdout, "\nPASS CC6: ") {
					t.Errorf("last line %q, want %q and a PASS CC6 line:\n%s", last, CC6Pass, r.stdout)
				}
				if strings.Contains(r.stdout, "FAIL ") || strings.Contains(r.stdout, "NOTE ") {
					t.Errorf("a step failed or missed:\n%s", r.stdout)
				}
			case "no-save":
				if !strings.HasPrefix(last, "CC6 FAIL ") || !strings.Contains(r.stdout, "\nFAIL CC6: ") {
					t.Errorf("last line %q, want a CC6 FAIL and a FAIL CC6 line:\n%s", last, r.stdout)
				}
				for _, want := range []string{"the pairing file did not change", "the panel shows " + CC6Label} {
					if !strings.Contains(last, want) {
						t.Errorf("last line %q, want %q", last, want)
					}
				}
				for _, want := range []string{"\nNOTE CC6: the pairing file did not change in 1 s\n", "\nFAIL run: 1 steps failed\n"} {
					if !strings.Contains(r.stdout, want) {
						t.Errorf("no %q:\n%s", want, r.stdout)
					}
				}
			}

			// The pid rule, and the actions on the window in their order.
			pid, acts, stops := cc6ShUI(t, log)
			wantActs := []string{
				"uidrive press " + pid + " --name cc6:",
				"uidrive click-on " + pid + " --role AXButton --name Pick a profile",
				"uidrive click-on " + pid + " --role AXRadioButton --name " + CC6Profile,
				"uidrive click-on " + pid + " --role AXTextField --name Label",
				"uidrive activate " + pid,
				"uidrive type " + pid + " " + CC6Label,
				"uidrive click-on " + pid + " --role AXButton --name Save",
				"uidrive shot " + pid + " " + filepath.Join(out, "b1-bound.png"),
			}
			if !slices.Equal(acts, wantActs) {
				t.Errorf("uidrive actions:\n%q\nwant:\n%q", acts, wantActs)
			}
			var wantStops []string
			for _, stop := range tt.stops {
				wantStops = append(wantStops, stop+" @"+home)
			}
			if !slices.Equal(stops, wantStops) {
				t.Errorf("stops %q, want %q", stops, wantStops)
			}

			// The client has no --profile, so its daemon has no browser choice.
			lba := filepath.Join(dir, "lba")
			probes := slices.DeleteFunc(slices.Clone(log), func(line string) bool { return !strings.HasPrefix(line, "probe ") })
			wantProbes := []string{
				"probe --calls " + filepath.Join(out, "cc1-ready.json") + " -- " + lba + " mcp",
				"probe --calls " + filepath.Join(out, "cc6.json") + " -- " + lba + " mcp --client-name cc6",
			}
			if !slices.Equal(probes, wantProbes) {
				t.Errorf("probes:\n%q\nwant:\n%q", probes, wantProbes)
			}
			cc6ShWantList(t, out)

			// The pin went to Profile 1 only.
			chrome := filepath.Join(home, "Library", "Application Support", "Google", "Chrome")
			var prefs struct {
				Extensions struct {
					Pinned []string `json:"pinned_extensions"`
				} `json:"extensions"`
			}
			if err := json.Unmarshal([]byte(cc6ShRead(t, filepath.Join(chrome, CC6Profile, "Preferences"))), &prefs); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(prefs.Extensions.Pinned, []string{"aaaa"}) {
				t.Errorf("pinned %q in %s, want the one extension", prefs.Extensions.Pinned, CC6Profile)
			}
			if got := strings.TrimSpace(cc6ShRead(t, filepath.Join(chrome, "Default", "Preferences"))); got != "{}" {
				t.Errorf("Default/Preferences %q, want no pin", got)
			}

			// The evidence of cc6verdict.
			ev := filepath.Join(out, "cc6")
			if got, want := cc6ShRead(t, filepath.Join(ev, CC6ProbeFile)), cc6ShRead(t, filepath.Join(dir, "canned", "cc6.lines")); got != want {
				t.Errorf("%s:\n%s\nwant:\n%s", CC6ProbeFile, got, want)
			}
			if panel := cc6ShRead(t, filepath.Join(ev, CC6PanelFile)); !strings.Contains(panel, `AXTitle="Change"`) {
				t.Errorf("%s has no state B1:\n%s", CC6PanelFile, panel)
			}
			for _, name := range []string{"cc6-form-panel.ax", "b1-bound.png"} {
				if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
					t.Errorf("%s: %v", name, err)
				}
			}
			if _, err := os.Stat(filepath.Join(ev, CC6BeforeFile)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s: %v, want no file, because the run unpaired first", CC6BeforeFile, err)
			}
			kept := cc6ShRead(t, filepath.Join(ev, "verdict.txt"))
			switch tt.name {
			case "pass":
				if kept != CC6Pass+"\n" {
					t.Errorf("verdict.txt %q, want %q", kept, CC6Pass)
				}
				if got := cc6ShRead(t, filepath.Join(ev, CC6ModeFile)); got != "600\n" {
					t.Errorf("%s %q, want 600", CC6ModeFile, got)
				}
				if _, err := os.Stat(filepath.Join(ev, CC6AfterFile)); err != nil {
					t.Error(err)
				}
				// The real probe takes each list of the run: exit 1 is a good list and a
				// child with no handshake, and exit 2 is a bad list.
				for _, list := range []string{"cc1-ready.json", "cc6.json"} {
					cmd := exec.Command(probe, "--calls", filepath.Join(out, list), "--", "/usr/bin/true")
					if text, _ := cmd.CombinedOutput(); cmd.ProcessState.ExitCode() != 1 {
						t.Errorf("%s: exit %d\n%s", list, cmd.ProcessState.ExitCode(), text)
					}
				}
			case "no-save":
				// The FAIL line has the note of the frame, which m1_scrub can change, so the
				// kept line is checked by its start and the reason.
				if !strings.HasPrefix(kept, "CC6 FAIL ") || !strings.Contains(kept, "the pairing file did not change") {
					t.Errorf("verdict.txt %q, want the CC6 FAIL line of cc6verdict", kept)
				}
				for _, name := range []string{CC6AfterFile, CC6ModeFile} {
					if _, err := os.Stat(filepath.Join(ev, name)); !errors.Is(err, fs.ErrNotExist) {
						t.Errorf("%s: %v, want no file", name, err)
					}
				}
			}
		})
	}
}
