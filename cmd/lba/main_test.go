package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// binDir holds the lbatest binary, if a test built it.
var binDir string

// TestMain removes binDir, which outlives every test that uses the binary.
func TestMain(m *testing.M) {
	code := m.Run()
	os.RemoveAll(binDir)
	os.Exit(code)
}

// hostBin builds the lbatest binary on the first call and returns its path. A
// failed build fails every test that calls it.
var hostBin = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "lba")
	if err != nil {
		return "", err
	}
	binDir = dir
	bin := filepath.Join(dir, "lba")
	cmd := exec.Command("go", "build", "-tags", "lbatest", "-o", bin, "./cmd/lba")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %v\n%s", err, out)
	}
	return bin, nil
})

// wantUsage checks that args exit with 2 and print the usage.
func wantUsage(t *testing.T, args []string) {
	t.Helper()
	var stderr bytes.Buffer
	if got := run(args, &stderr); got != 2 {
		t.Errorf("run(%q) = %d, want 2", args, got)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Errorf("stderr = %q, want usage", stderr.String())
	}
}

func TestRunNoArgs(t *testing.T) { wantUsage(t, nil) }

func TestRunUnknownMode(t *testing.T) { wantUsage(t, []string{"nope"}) }

func TestRunStubs(t *testing.T) {
	for _, mode := range []string{"register", "unregister"} {
		t.Run(mode, func(t *testing.T) {
			var stderr bytes.Buffer
			if got := run([]string{mode}, &stderr); got != 1 {
				t.Errorf("run(%s) = %d, want 1", mode, got)
			}
			want := "lba " + mode + ": not implemented\n"
			if stderr.String() != want {
				t.Errorf("stderr = %q, want %q", stderr.String(), want)
			}
		})
	}
}

// modeCmd returns a command of a lbatest binary and its test root. An untagged
// run(["host"]) or run(["mcp"]) would touch the real socket folder.
func modeCmd(t *testing.T, args ...string) (*exec.Cmd, string) {
	t.Helper()
	needTool(t, "go")
	bin, err := hostBin()
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("", "lba")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "LBA_TEST_ROOT="+root)
	return cmd, root
}

// hostCmd is modeCmd for the host mode.
func hostCmd(t *testing.T) (*exec.Cmd, string) {
	t.Helper()
	return modeCmd(t, "host")
}

func TestHostModeExitsOnStdinClose(t *testing.T) {
	cmd, root := hostCmd(t)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait: %v, stderr %q", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	fi, err := os.Stat(filepath.Join(root, "state", "sock"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o700 {
		t.Errorf("socket folder mode = %04o, want 0700", got)
	}
}

func TestHostModeBadFrameExitsOne(t *testing.T) {
	cmd, _ := hostCmd(t)
	cmd.Stdin = bytes.NewReader([]byte{1, 0}) // A header cut short.
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Run()
	if got := cmd.ProcessState.ExitCode(); got != 1 {
		t.Errorf("exit code = %d, want 1, stderr %q", got, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "lba host:") {
		t.Errorf("stderr = %q, want one line that starts with lba host:", stderr.String())
	}
}

// A full stderr pipe must not hold the host past Chrome's limit of 2 seconds.
func TestHostModeFullStderrStillExits(t *testing.T) {
	cmd, _ := hostCmd(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	for _, size := range []int{4096, 1} { // Single bytes fill what a partial write left.
		w.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
		for err == nil {
			_, err = w.Write(make([]byte, size))
		}
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal(err)
		}
		err = nil
	}
	w.SetWriteDeadline(time.Time{})

	cmd.Stdin = bytes.NewReader([]byte{1, 0}) // A header cut short.
	cmd.Stderr = w
	start := time.Now()
	cmd.Run()
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("host took %v to exit, want at most 2 s", took)
	}
	if got := cmd.ProcessState.ExitCode(); got != 1 {
		t.Errorf("exit code = %d, want 1", got)
	}
}

// A flag error returns before any path is read, so these two run in this process.
func TestRunMCPBadFlag(t *testing.T) {
	var stderr bytes.Buffer
	if got := run([]string{"mcp", "--nope"}, &stderr); got != 2 {
		t.Errorf("run = %d, want 2", got)
	}
	if !strings.Contains(stderr.String(), "-nope") {
		t.Errorf("stderr = %q, want the flag name", stderr.String())
	}
}

func TestRunMCPHelp(t *testing.T) {
	var stderr bytes.Buffer
	if got := run([]string{"mcp", "--help"}, &stderr); got != 0 {
		t.Errorf("run = %d, want 0", got)
	}
	if !strings.Contains(stderr.String(), "-client-name") {
		t.Errorf("stderr = %q, want the flags", stderr.String())
	}
}

// fileGone reports whether path does not exist.
func fileGone(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err != nil
}

// waitFor polls cond up to limit.
func waitFor(t *testing.T, limit time.Duration, want string, cond func() bool) {
	t.Helper()
	end := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(end) {
			t.Fatalf("want %s: not within %v", want, limit)
		}
		time.Sleep(time.Millisecond)
	}
}

// startMCP starts the mcp mode and waits for its socket file. The stdin pipe stays
// open until the test closes it, because EOF ends the daemon.
func startMCP(t *testing.T) (cmd *exec.Cmd, stdin io.WriteCloser, sock string, stderr *bytes.Buffer) {
	t.Helper()
	cmd, root := modeCmd(t, "mcp")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close() })
	stderr = &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	sock = filepath.Join(root, "state", "sock", strconv.Itoa(cmd.Process.Pid)+".sock")
	waitFor(t, 5*time.Second, "the socket file", func() bool { return !fileGone(t, sock) })
	return cmd, stdin, sock, stderr
}

func TestMCPModeExitsOnStdinClose(t *testing.T) {
	cmd, stdin, sock, stderr := startMCP(t)
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait: %v, stderr %q", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	if !fileGone(t, sock) {
		t.Error("socket file is still there")
	}
}

func TestMCPModeSignalRemovesSocket(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			cmd, _, sock, stderr := startMCP(t)
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			waitFor(t, 500*time.Millisecond, "no socket file", func() bool { return fileGone(t, sock) })
			if err := cmd.Wait(); err != nil {
				t.Fatalf("wait: %v, stderr %q", err, stderr.String())
			}
		})
	}
}

func TestMCPModeBadRootExitsOne(t *testing.T) {
	cmd, root := modeCmd(t, "mcp")
	cmd.Env = append(cmd.Env, "LBA_TEST_ROOT="+filepath.Join(root, strings.Repeat("x", 100)))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Run()
	if got := cmd.ProcessState.ExitCode(); got != 1 {
		t.Errorf("exit code = %d, want 1, stderr %q", got, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "lba mcp:") {
		t.Errorf("stderr = %q, want one line that starts with lba mcp:", stderr.String())
	}
}
