//go:build lbatest

package gate

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// awakeFake is the scratch of a fake run. It writes its pid, then waits for the file go
// and exits with the code in it. So the run lives until the test ends it, and a fake that
// outlives a killed make still ends at the cleanup, with no signal from the test.
const awakeFake = `#!/bin/bash
printf '%s\n' "$$" > "$FAKE_DIR/run.pid"
until [ -s "$FAKE_DIR/go" ]; do sleep 0.05; done
exit "$(cat "$FAKE_DIR/go")"
`

var awakeHold = regexp.MustCompile(`^HOLD display awake: caffeinate pid ([0-9]+) ends with pid ([0-9]+)$`)

// awakeRun is one make gate-preflight on the fake scratch.
type awakeRun struct {
	cmd   *exec.Cmd
	dir   string
	lines chan string
	out   strings.Builder
}

// startAwake starts make with the tools taken as built, so the only recipes are the hold
// and the fake preflight. It returns once the fake runs, so the hold has started.
func startAwake(t *testing.T, extra ...string) *awakeRun {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "scratch"), []byte(awakeFake), 0o700); err != nil {
		t.Fatal(err)
	}
	r := &awakeRun{dir: dir, lines: make(chan string, 32)}
	r.cmd = exec.Command("make", "--no-print-directory", "-o", "gate-tools", "gate-preflight", "GATE_BIN="+bin)
	r.cmd.Dir = root
	// An outer GATE_DRY_RUN must not decide the case.
	r.cmd.Env = append(repo.EnvWithout("MAKEFLAGS", "MFLAGS", "MAKELEVEL", "GOFLAGS", "GATE_DRY_RUN"), "FAKE_DIR="+dir)
	r.cmd.Env = append(r.cmd.Env, extra...)
	pipe, err := r.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	r.cmd.Stderr = r.cmd.Stdout
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(r.lines)
		scan := bufio.NewScanner(pipe)
		for scan.Scan() {
			r.lines <- scan.Text()
		}
	}()
	// The fake ends at the cleanup, also after make died, so no process of the test stays.
	t.Cleanup(func() {
		r.release("0")
		if r.cmd.ProcessState == nil {
			r.cmd.Process.Kill()
			r.cmd.Wait()
		}
		// The fake must read go before the temp folder goes.
		data, _ := os.ReadFile(filepath.Join(dir, "run.pid"))
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			if !waitFor(5*time.Second, func() bool { return !strings.Contains(psArgs(pid), "scratch") }) {
				t.Errorf("the fake run %d did not end", pid)
			}
		}
	})
	if !waitFor(10*time.Second, func() bool { _, err := os.Stat(filepath.Join(dir, "run.pid")); return err == nil }) {
		t.Fatalf("the fake run did not start:\n%s", r.drain())
	}
	return r
}

// release lets the fake run end with this exit code.
func (r *awakeRun) release(code string) {
	os.WriteFile(filepath.Join(r.dir, "go"), []byte(code+"\n"), 0o600)
}

// drain reads the output that is there now.
func (r *awakeRun) drain() string {
	for {
		select {
		case line, ok := <-r.lines:
			if !ok {
				return r.out.String()
			}
			r.out.WriteString(line + "\n")
		case <-time.After(200 * time.Millisecond):
			return r.out.String()
		}
	}
}

// wait waits for make and returns all its output.
func (r *awakeRun) wait(t *testing.T) (string, error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- r.cmd.Wait() }()
	select {
	case err := <-done:
		for line := range r.lines {
			r.out.WriteString(line + "\n")
		}
		return r.out.String(), err
	case <-time.After(20 * time.Second):
		t.Fatalf("make did not end:\n%s", r.drain())
		return "", nil
	}
}

// hold returns the caffeinate pid and the pid it watches, from the HOLD line.
func (r *awakeRun) hold(t *testing.T) (int, int) {
	t.Helper()
	for line := range strings.Lines(r.drain()) {
		if m := awakeHold.FindStringSubmatch(strings.TrimSuffix(line, "\n")); m != nil {
			hold, _ := strconv.Atoi(m[1])
			watched, _ := strconv.Atoi(m[2])
			return hold, watched
		}
	}
	t.Fatalf("no HOLD line:\n%s", r.out.String())
	return 0, 0
}

func waitFor(limit time.Duration, ok func() bool) bool {
	for end := time.Now().Add(limit); ; time.Sleep(50 * time.Millisecond) {
		if ok() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// psArgs prints the command line of one pid, or "" if no process has it.
func psArgs(pid int) string {
	out, err := exec.Command("/bin/ps", "-o", "args=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// TestGateAwake runs the hold of a live gate target on a fake run, with no Chrome and
// no tool build. While make lives, the hold is a caffeinate that watches the pid of make
// and holds the display. After a normal end, a failure, a SIGTERM, and a SIGKILL of make,
// that pid is gone. Each check reads one pid, never a list of all processes by name,
// because another program can hold a caffeinate of its own.
func TestGateAwake(t *testing.T) {
	if _, err := os.Stat("/usr/bin/caffeinate"); err != nil {
		t.Skip("no /usr/bin/caffeinate")
	}
	for _, c := range []struct {
		name string
		end  func(*awakeRun) error
		exit func(int) bool // The exit code of make, -1 for a signal.
	}{
		{"normal end", func(r *awakeRun) error { r.release("0"); return nil }, func(c int) bool { return c == 0 }},
		{"failure", func(r *awakeRun) error { r.release("1"); return nil }, func(c int) bool { return c == 2 }},
		// make can catch SIGTERM and exit with a code of its own.
		{"SIGTERM of make", func(r *awakeRun) error { return r.cmd.Process.Signal(syscall.SIGTERM) }, func(c int) bool { return c != 0 }},
		{"SIGKILL of make", func(r *awakeRun) error { return r.cmd.Process.Kill() }, func(c int) bool { return c == -1 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := startAwake(t)
			hold, watched := r.hold(t)
			if watched != r.cmd.Process.Pid {
				t.Errorf("the hold watches pid %d, want make %d", watched, r.cmd.Process.Pid)
			}
			want := fmt.Sprintf("/usr/bin/caffeinate -d -i -w %d", r.cmd.Process.Pid)
			if got := psArgs(hold); got != want {
				t.Errorf("pid %d runs %q, want %q", hold, got, want)
			}
			wantDisplayAssertion(t, hold)
			if err := c.end(r); err != nil {
				t.Fatal(err)
			}
			out, err := r.wait(t)
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if code := r.cmd.ProcessState.ExitCode(); !c.exit(code) {
				t.Errorf("make exit %d:\n%s", code, out)
			}
			if !waitFor(5*time.Second, func() bool { return psArgs(hold) != want }) {
				t.Errorf("caffeinate pid %d still holds after make ended: %q", hold, psArgs(hold))
			}
		})
	}
}

// wantDisplayAssertion reads pmset, which only lists, and wants the display assertion of
// the hold pid.
func wantDisplayAssertion(t *testing.T, hold int) {
	t.Helper()
	out, err := exec.Command("/usr/bin/pmset", "-g", "assertions").Output()
	if err != nil {
		t.Logf("no pmset read: %v", err)
		return
	}
	owner := fmt.Sprintf("pid %d(caffeinate)", hold)
	for line := range strings.Lines(string(out)) {
		if strings.Contains(line, owner) && strings.Contains(line, "PreventUserIdleDisplaySleep") {
			return
		}
	}
	t.Errorf("pmset lists no PreventUserIdleDisplaySleep for %s:\n%s", owner, out)
}

// TestGateAwakeFirst reads each live target with make -n: the hold is its first command,
// so no build and no Chrome comes before it. make -n runs only the line of a sub-make,
// and that one prints its commands too.
func TestGateAwakeFirst(t *testing.T) {
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"gate-preflight", "acceptance-chrome", "investigate", "acceptance-lifecycle"} {
		cmd := exec.Command("make", "--no-print-directory", "-n", target, "GATE_BIN="+t.TempDir())
		cmd.Dir = root
		cmd.Env = repo.EnvWithout("MAKEFLAGS", "MFLAGS", "MAKELEVEL", "GOFLAGS", "GATE_DRY_RUN")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("make -n %s: %v\n%s", target, err, out)
		}
		if first, _, _ := strings.Cut(string(out), "\n"); first != `test/gate/awake.sh "$PPID"` {
			t.Errorf("make -n %s starts with %q, want the hold:\n%s", target, first, out)
		}
		if n := strings.Count(string(out), "test/gate/awake.sh"); n != 1 {
			t.Errorf("make -n %s has %d holds, want 1", target, n)
		}
	}
}

// TestGateAwakeDryRun holds nothing, because a dry run starts no Chrome.
func TestGateAwakeDryRun(t *testing.T) {
	r := startAwake(t, "GATE_DRY_RUN=1")
	r.release("0")
	out, err := r.wait(t)
	if err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	if !strings.Contains(out, "SKIP display hold: a dry run\n") || strings.Contains(out, "HOLD ") {
		t.Errorf("a dry run must hold nothing:\n%s", out)
	}
}

// TestAwakeScriptRefuses starts no caffeinate for a bad pid.
func TestAwakeScriptRefuses(t *testing.T) {
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	gone := exec.Command("/usr/bin/true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{nil, 2},
		{[]string{"1", "2"}, 2},
		{[]string{""}, 2},
		{[]string{"abc"}, 2},
		{[]string{"0"}, 2},
		{[]string{"012"}, 2},
		{[]string{strconv.Itoa(gone.Process.Pid)}, 1},
	} {
		cmd := exec.Command(filepath.Join(root, "test", "gate", "awake.sh"), c.args...)
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != c.code || strings.Contains(string(out), "HOLD ") {
			t.Errorf("%q: exit %d, want %d:\n%s", c.args, code, c.code, out)
		}
	}
}
