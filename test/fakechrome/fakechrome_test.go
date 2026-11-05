package fakechrome

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// These tests write the fake under t.TempDir and run only that file.

const waitLimit = 5 * time.Second

// clearEnv makes the environment of one run: only PATH and env.
func clearEnv(env ...string) []string {
	return append([]string{"PATH=" + os.Getenv("PATH")}, env...)
}

// run runs the fake to its end and returns the error of Wait.
func run(t *testing.T, path string, args ...string) error {
	t.Helper()
	cmd := exec.Command(path, args...)
	cmd.Env = clearEnv()
	return cmd.Run()
}

// waitRun waits for one logged run.
func waitRun(t *testing.T, dir string) Run {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		if runs := Runs(t, dir); len(runs) > 0 {
			return runs[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("no run logged in %s", dir)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitExit fails the test unless done closes in time.
func waitExit(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(waitLimit):
		t.Fatal("the process did not exit")
	}
}

func TestWriteMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bin", "chrome")
	Write(t, path, Exit(0))
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o755 {
		t.Errorf("mode %04o, want 0755", got)
	}
}

func TestRunLogsAllFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chrome")
	Write(t, path, Exit(0))
	args := []string{"--profile-directory=Profile 1", "two\nlines", ""}
	cmd := exec.Command("/bin/sh", append([]string{"-c", `umask 027; exec "$@"`, "sh", path}, args...)...)
	cmd.Env = clearEnv("HOME=/fake/home", "CFFIXED_USER_HOME=/fake/cf", "LBA_TEST_ROOT=/fake/root")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	runs := Runs(t, dir)
	if len(runs) != 1 {
		t.Fatalf("runs %+v, want one", runs)
	}
	r := runs[0]
	if r.PID <= 0 || r.Bin != path || r.Umask != 0o027 {
		t.Errorf("pid %d, bin %q, umask %04o", r.PID, r.Bin, r.Umask)
	}
	if r.Home != "/fake/home" || r.CFHome != "/fake/cf" || r.Root != "/fake/root" {
		t.Errorf("home %q, CF home %q, root %q", r.Home, r.CFHome, r.Root)
	}
	if !slices.Equal(r.Args, args) {
		t.Errorf("args %q, want %q", r.Args, args)
	}
}

func TestRunNoArgsNoEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chrome")
	Write(t, path, Exit(0))
	if err := run(t, path); err != nil {
		t.Fatal(err)
	}
	r := waitRun(t, dir)
	if r.CFHome != "" || r.Root != "" || len(r.Args) != 0 {
		t.Errorf("run %+v, want no values", r)
	}
}

func TestRunEachLogged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chrome")
	Write(t, path, Exit(0))
	for range 2 {
		if err := run(t, path); err != nil {
			t.Fatal(err)
		}
	}
	runs := Runs(t, dir)
	if len(runs) != 2 || runs[0].PID >= runs[1].PID {
		t.Errorf("runs %+v, want two, sorted by pid", runs)
	}
}

func TestRunLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chrome")
	Write(t, path, Exit(0))
	if err := run(t, path); err != nil {
		t.Fatal(err)
	}
	pid := waitRun(t, dir).PID
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	want := []string{"chrome", "run." + strconv.Itoa(pid) + ".log"}
	if !slices.Equal(got, want) {
		t.Errorf("files %q, want %q", got, want)
	}
}

func TestExitCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chrome")
	Write(t, path, Exit(21))
	var ee *exec.ExitError
	if err := run(t, path); !errors.As(err, &ee) || ee.ExitCode() != 21 {
		t.Errorf("got %v, want exit 21", err)
	}
}

func TestPathWithQuoteAndSpace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `it's a "dir" $HOME`)
	path := filepath.Join(dir, "chrome")
	Write(t, path, Exit(0))
	if err := run(t, path, "x"); err != nil {
		t.Fatal(err)
	}
	if r := waitRun(t, dir); r.Bin != path {
		t.Errorf("bin %q, want %q", r.Bin, path)
	}
}

func TestRunsMissingFolder(t *testing.T) {
	if got := Runs(t, filepath.Join(t.TempDir(), "missing")); got != nil {
		t.Errorf("runs %+v, want none", got)
	}
}

func TestParseRunRefusesBadLog(t *testing.T) {
	tests := []struct{ name, log string }{
		{"empty", ""},
		{"no last NUL", "bin\x001\x00022\x00h\x00c\x00r"},
		{"too few fields", "bin\x001\x00"},
		{"bad pid", "bin\x00x\x00022\x00h\x00c\x00r\x00"},
		{"bad umask", "bin\x001\x00999\x00h\x00c\x00r\x00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if r, err := parseRun([]byte(tt.log)); err == nil {
				t.Errorf("got %+v, want an error", r)
			}
		})
	}
}

func TestRefused(t *testing.T) {
	const chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	for path, want := range map[string]bool{
		chrome:                   true,
		"/tmp/../Applications/x": true,
		"/tmp/Applications/x":    false,
		"/tmp/x/chrome":          false,
	} {
		if got := refused(path); got != want {
			t.Errorf("refused(%q) = %v, want %v", path, got, want)
		}
	}
}

// TestCleanupStopsHold runs the write in a subtest, so its cleanup runs first.
func TestCleanupStopsHold(t *testing.T) {
	done := make(chan struct{})
	t.Run("hold", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "chrome")
		Write(t, path, Hold)
		cmd := exec.Command(path)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() {
			cmd.Wait()
			close(done)
		}()
		if r := waitRun(t, dir); r.PID != cmd.Process.Pid {
			t.Errorf("pid %d, want %d", r.PID, cmd.Process.Pid)
		}
	})
	waitExit(t, done)
}

// TestCleanupSparesOtherProcess logs the pid of a process that is not the fake,
// as when a pid comes back after the fake exits.
func TestCleanupSparesOtherProcess(t *testing.T) {
	other := exec.Command("/bin/sleep", "31")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		other.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		other.Process.Kill()
		<-done
	})
	t.Run("log", func(t *testing.T) {
		dir := t.TempDir()
		Write(t, filepath.Join(dir, "chrome"), Exit(0))
		pid := strconv.Itoa(other.Process.Pid)
		log := "bin\x00" + pid + "\x00022\x00h\x00c\x00r\x00"
		if err := os.WriteFile(filepath.Join(dir, "run."+pid+".log"), []byte(log), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	if err := other.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("the other process is gone: %v", err)
	}
}
