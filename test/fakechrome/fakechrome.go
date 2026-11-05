// Package fakechrome writes a shell script that stands in for the Chrome binary,
// so that tests can check a launch with no Chrome. The script logs what it got
// and then runs its tail. The real Chrome never runs through this package.
//
// Each run writes one log file beside the script. It writes a temporary file and
// renames it, so a read never sees a partial run.
package fakechrome

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The log of a run is a list of fields, each ended by a NUL, so that any value
// keeps its spaces and new lines.
const (
	logPrefix = "run."
	logSuffix = ".log"
	logFields = 6 // The fields before the arguments.
)

const pollGap = 5 * time.Millisecond // Between two reads of WaitRuns.

// script is the source of the fake. The verbs are the quoted log folder and the
// tail.
const script = `#!/bin/sh
dir=%s
tmp="$dir/run.$$.tmp"
{
	printf '%%s\000' "$0" "$$" "$(umask)" "$HOME" "$CFFIXED_USER_HOME" "$LBA_TEST_ROOT" "$@"
} > "$tmp"
/bin/mv "$tmp" "$dir/run.$$.log"
%s
`

// Tail is the last line of the script. It sets what the fake does after the log.
type Tail string

// Hold keeps the fake running. A sleep bounds a cleanup that did not run.
const Hold Tail = "exec sleep 30"

// Exit makes the fake exit with this code.
func Exit(code int) Tail { return Tail(fmt.Sprintf("exit %d", code)) }

// Run is what one run of the fake logged.
type Run struct {
	PID    int
	Bin    string
	Umask  int
	Home   string
	CFHome string // CFFIXED_USER_HOME.
	Root   string // LBA_TEST_ROOT.
	Args   []string
}

// Write writes the fake to path with mode 0755 and makes the parent folders. The
// logs go in the folder of path, so make path under a temporary folder first:
// the cleanup stops each logged process by pid before that folder goes. It never
// uses killall or pkill.
func Write(t testing.TB, path string, tail Tail) {
	t.Helper()
	if refused(path) {
		t.Fatalf("fakechrome: refusing to write %q", path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("fakechrome: %v", err)
	}
	body := fmt.Sprintf(script, quote(dir), tail)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("fakechrome: %v", err)
	}
	if err := os.Chmod(path, 0o755); err != nil { // The umask limits WriteFile.
		t.Fatalf("fakechrome: %v", err)
	}
	t.Cleanup(func() { stop(t, dir, path) })
}

// Runs returns the finished logs in dir, the folder of the script, sorted by pid.
// It fails the test on a log it cannot read.
func Runs(t testing.TB, dir string) []Run {
	t.Helper()
	runs, err := readRuns(dir)
	if err != nil {
		t.Fatalf("fakechrome: %v", err)
	}
	return runs
}

// WaitRuns polls until dir holds at least n finished logs, and returns them. It
// fails the test at limit. The script writes the log, so it can come after the exec.
func WaitRuns(t testing.TB, dir string, n int, limit time.Duration) []Run {
	t.Helper()
	end := time.Now().Add(limit)
	for {
		runs := Runs(t, dir)
		if len(runs) >= n {
			return runs
		}
		if time.Now().After(end) {
			t.Fatalf("fakechrome: %d runs logged in %s within %v, want %d", len(runs), dir, limit, n)
		}
		time.Sleep(pollGap)
	}
}

// readRuns is Runs with an error. A missing folder has no runs.
func readRuns(dir string) ([]Run, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var runs []Run
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), logPrefix) || !strings.HasSuffix(e.Name(), logSuffix) {
			continue
		}
		name := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		r, err := parseRun(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		runs = append(runs, r)
	}
	slices.SortFunc(runs, func(a, b Run) int { return a.PID - b.PID })
	return runs, nil
}

// parseRun decodes the log of one run.
func parseRun(data []byte) (Run, error) {
	body, ok := bytes.CutSuffix(data, []byte{0})
	if !ok {
		return Run{}, errors.New("the log has no last NUL")
	}
	f := strings.Split(string(body), "\x00")
	if len(f) < logFields {
		return Run{}, fmt.Errorf("the log has %d fields, want at least %d", len(f), logFields)
	}
	pid, err := strconv.Atoi(f[1])
	if err != nil {
		return Run{}, fmt.Errorf("pid: %w", err)
	}
	umask, err := strconv.ParseInt(f[2], 8, 32)
	if err != nil {
		return Run{}, fmt.Errorf("umask: %w", err)
	}
	return Run{
		PID:    pid,
		Bin:    f[0],
		Umask:  int(umask),
		Home:   f[3],
		CFHome: f[4],
		Root:   f[5],
		Args:   f[logFields:],
	}, nil
}

// stop kills each logged process that is still the fake. A process that exited
// long ago can have left its pid to another program, even the real Chrome.
func stop(t testing.TB, dir, path string) {
	runs, err := readRuns(dir)
	if err != nil {
		t.Errorf("fakechrome: %v", err)
	}
	for _, r := range runs {
		if !isFake(r.PID, path) {
			continue
		}
		if err := syscall.Kill(r.PID, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			t.Errorf("fakechrome: stop pid %d: %v", r.PID, err)
		}
	}
}

// isFake reports whether pid runs the script at path, or the sleep of Hold.
func isFake(pid int, path string) bool {
	out, err := exec.Command("/bin/ps", "-ww", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	if err != nil { // ps exits 1 when no process has the pid.
		return false
	}
	command := strings.TrimSpace(string(out))
	return strings.Contains(command, path) || command == strings.TrimPrefix(string(Hold), "exec ")
}

// refused reports whether path is in the folder of the real Chrome.
func refused(path string) bool {
	return strings.HasPrefix(filepath.Clean(path), "/Applications/")
}

// quote returns s as one shell word.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
