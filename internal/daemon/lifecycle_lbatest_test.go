//go:build darwin && lbatest

package daemon

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
)

// runAsync runs run on a goroutine and returns its result channel.
func runAsync(ctx context.Context, tm timings, serve func(context.Context, *Daemon) error) <-chan error {
	ended := make(chan error, 1)
	cfg := Config{Identity: testIdentity(""), Stderr: io.Discard}
	go func() { ended <- run(ctx, cfg, tm, serve) }()
	return ended
}

// result returns the value of run, or fails at the deadline.
func result(t *testing.T, ended <-chan error) error {
	t.Helper()
	select {
	case err := <-ended:
		return err
	case <-time.After(deadline):
		t.Fatalf("run did not return within %v", deadline)
		return nil
	}
}

// TestExitRemovesSocket is AC 8 for an idle daemon, with the real signal path.
func TestExitRemovesSocket(t *testing.T) {
	const limit = 500 * time.Millisecond
	cases := []struct {
		name string
		end  func(p *os.Process, stdin io.Closer) error
	}{
		{"SIGTERM", func(p *os.Process, _ io.Closer) error { return p.Signal(syscall.SIGTERM) }},
		{"SIGINT", func(p *os.Process, _ io.Closer) error { return p.Signal(syscall.SIGINT) }},
		{"SIGHUP", func(p *os.Process, _ io.Closer) error { return p.Signal(syscall.SIGHUP) }},
		{"stdin EOF", func(_ *os.Process, stdin io.Closer) error { return stdin.Close() }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testRoot(t)
			cmd := roleCmd(t)
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatalf("stdin: %v", err)
			}
			defer stdin.Close()
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatalf("stdout: %v", err)
			}
			stderr := &syncBuffer{}
			cmd.Stderr = stderr
			if err := cmd.Start(); err != nil {
				t.Fatalf("start: %v", err)
			}
			exited := make(chan error, 1)
			defer cmd.Process.Kill()

			line, err := bufio.NewReader(stdout).ReadString('\n')
			if err != nil || strings.TrimSpace(line) != readyLine {
				t.Fatalf("role start: %q, %v, stderr %s", line, err, stderr.String())
			}
			go func() { exited <- cmd.Wait() }()
			sock, err := paths.SocketPath(cmd.Process.Pid)
			if err != nil {
				t.Fatalf("socket path: %v", err)
			}
			if fileGone(t, sock) {
				t.Fatal("no socket file before the end")
			}

			start := time.Now()
			if err := c.end(cmd.Process, stdin); err != nil {
				t.Fatalf("end: %v", err)
			}
			for !fileGone(t, sock) {
				if since := time.Since(start); since > limit {
					t.Fatalf("socket file still there after %v", since)
				}
				time.Sleep(time.Millisecond)
			}
			select {
			case err := <-exited:
				if err != nil {
					t.Errorf("exit: %v, stderr %s", err, stderr.String())
				}
			case <-time.After(deadline):
				t.Fatalf("no exit within %v", deadline)
			}
			childReport(t, stderr.String())
		})
	}
}

func TestCleanupAfterServeError(t *testing.T) {
	testRoot(t)
	boom := errors.New("serve failed")
	err := result(t, runAsync(context.Background(), testTimings(), func(context.Context, *Daemon) error {
		if fileGone(t, socketPath(t)) {
			t.Error("no socket file while serve runs")
		}
		return boom
	}))
	if !errors.Is(err, boom) {
		t.Errorf("run: %v, want the serve error", err)
	}
	if !fileGone(t, socketPath(t)) {
		t.Error("socket file is still there")
	}
}

func TestCancelledServeIsNotAnError(t *testing.T) {
	testRoot(t)
	err := result(t, runAsync(context.Background(), testTimings(), func(context.Context, *Daemon) error {
		return context.Canceled
	}))
	if err != nil {
		t.Errorf("run: %v, want nil", err)
	}
}

func TestStuckServeStillExits(t *testing.T) {
	testRoot(t)
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tm := testTimings()
	tm.serveWait = 20 * time.Millisecond
	ended := runAsync(ctx, tm, func(context.Context, *Daemon) error {
		close(started)
		<-release
		return nil
	})
	<-started
	cancel()
	if err := result(t, ended); err != nil {
		t.Errorf("run: %v, want nil", err)
	}
	if !fileGone(t, socketPath(t)) {
		t.Error("socket file is still there")
	}
}

func TestCtxCancelRemovesFileBeforeServeReturns(t *testing.T) {
	testRoot(t)
	release := make(chan struct{})
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tm := testTimings()
	tm.serveWait = deadline
	ended := runAsync(ctx, tm, func(context.Context, *Daemon) error {
		close(started)
		<-release
		return nil
	})
	<-started
	cancel()
	waitUntil(t, "no socket file", func() bool { return fileGone(t, socketPath(t)) })
	close(release)
	if err := result(t, ended); err != nil {
		t.Errorf("run: %v, want nil", err)
	}
}

func TestStartErrorIsReturned(t *testing.T) {
	root := filepath.Join(testRoot(t), strings.Repeat("x", 100))
	t.Setenv("LBA_TEST_ROOT", root)
	err := result(t, runAsync(context.Background(), testTimings(), func(context.Context, *Daemon) error {
		t.Error("serve ran after a socket error")
		return nil
	}))
	if !errors.Is(err, paths.ErrSocketPathLong) {
		t.Errorf("run: %v, want ErrSocketPathLong", err)
	}
}

func TestConfigDirMadeAtStart(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	wantMode(t, filepath.Join(h.root, "config"), 0o700)
}

func TestConfigDirBadModeOnlyWarns(t *testing.T) {
	h := startDaemon(t, daemonOpts{before: func(root string) {
		dir := filepath.Join(root, "config")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatalf("chmod: %v", err)
		}
	}})
	h.dial(t) // The daemon still takes a link.
	h.stop()
	wantMode(t, filepath.Join(h.root, "config"), 0o755)
	if got := strings.Count(h.stderr.String(), "config folder:"); got != 1 {
		t.Errorf("%d warnings, want 1:\n%s", got, h.stderr.String())
	}
}

// stuckWriter blocks every Write until release closes.
type stuckWriter struct{ release chan struct{} }

func (w stuckWriter) Write(p []byte) (int, error) {
	<-w.release
	return len(p), nil
}

func TestLogfDoesNotBlock(t *testing.T) {
	w := stuckWriter{release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := newDaemon(ctx, Config{Stderr: w}, testTimings())
	go d.writeLogs()

	done := make(chan struct{})
	go func() {
		for i := range 10 * logBacklog {
			d.logf("line %s", strconv.Itoa(i))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(deadline):
		t.Fatal("logf blocked on a stuck stderr")
	}
	close(w.release)
	cancel()
	select {
	case <-d.logsDone:
	case <-time.After(deadline):
		t.Fatal("the log writer did not end")
	}
}
