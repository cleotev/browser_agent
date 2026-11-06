package fakeext

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// hostEnv selects the host behaviour of a re-exec of the test binary. The test
// binary plays the host, so a test can script the host side of the link.
const hostEnv = "FAKEEXT_TEST_HOST"

// hostStartedTool is the tool name of the first request of a test host.
const hostStartedTool = "host_started"

// shortHostWait replaces the host wait in the tests that must see it run out.
const shortHostWait = 200 * time.Millisecond

// Host modes.
const (
	hostOnEOFExit0  = "eof-exit-0"   // Runs until stdin closes, then exits 0.
	hostOnEOFExit7  = "eof-exit-7"   // Runs until stdin closes, then exits 7.
	hostQuits       = "quits"        // Exits 0 after its first frame.
	hostIgnoresEOF  = "ignores-eof"  // Stays alive after stdin closes.
	hostLeavesChild = "leaves-child" // Exits 0 at EOF. A child keeps its stderr open.
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(hostEnv); mode != "" {
		os.Exit(hostMain(mode))
	}
	os.Exit(m.Run())
}

// hostMain sends one request that shows its pid and argv, then acts by mode.
func hostMain(mode string) int {
	env, err := proto.NewRequest("host-1", hostStartedTool, map[string]any{"pid": os.Getpid(), "argv": os.Args[1:]})
	if err != nil {
		return 3
	}
	body, err := proto.Encode(env)
	if err != nil {
		return 3
	}
	if err := proto.WriteNative(os.Stdout, body); err != nil {
		return 3
	}
	if mode == hostQuits {
		return 0
	}
	for {
		if _, err := proto.ReadNative(os.Stdin); err != nil {
			break
		}
	}
	switch mode {
	case hostOnEOFExit0:
		return 0
	case hostOnEOFExit7:
		return 7
	case hostLeavesChild:
		child := exec.Command("sleep", "1") // Longer than shortHostWait.
		child.Stderr = os.Stderr
		if child.Start() != nil {
			return 3
		}
		return 0
	case hostIgnoresEOF:
		time.Sleep(time.Hour) // The test kills it. A bare select would be a deadlock crash.
	}
	return 3
}

type hostStarted struct {
	PID  int      `json:"pid"`
	Argv []string `json:"argv"`
}

// waitHostStarted waits for the first request of the current host.
func waitHostStarted(t *testing.T, e *Ext, link int) hostStarted {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), frameWait)
	defer cancel()
	rec, err := e.Wait(ctx, func(r Record) bool { return r.Env.Tool == hostStartedTool && r.Link == link })
	if err != nil {
		t.Fatal(err)
	}
	var got hostStarted
	if err := json.Unmarshal(rec.Env.Args, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func startHost(t *testing.T, e *Ext, mode string, args ...string) <-chan error {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(hostEnv, mode)
	done := make(chan error, 1)
	go func() { done <- e.ServeHost(context.Background(), self, args...) }()
	return done
}

func waitDone(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(frameWait):
		t.Fatal("ServeHost did not return")
		return nil
	}
}

// T-H1
func TestServeHostPassesOrigin(t *testing.T) {
	e := newExt(t, nil)
	done := startHost(t, e, hostOnEOFExit0)
	if got := waitHostStarted(t, e, 1).Argv; !slices.Equal(got, []string{DefaultOrigin}) {
		t.Errorf("argv = %v", got)
	}
	e.CloseLink()
	if err := waitDone(t, done); err != nil {
		t.Error(err)
	}

	done = startHost(t, e, hostOnEOFExit0, "chrome-extension://other/", "--parent-window=0")
	if got := waitHostStarted(t, e, 2).Argv; !slices.Equal(got, []string{"chrome-extension://other/", "--parent-window=0"}) {
		t.Errorf("argv = %v", got)
	}
	e.CloseLink()
	if err := waitDone(t, done); err != nil {
		t.Error(err)
	}
}

// The host exits 7 on the environment of this process, and 0 on that of the config.
func TestServeHostUsesConfigEnv(t *testing.T) {
	e, err := New(Config{Stderr: io.Discard, Env: []string{hostEnv + "=" + hostOnEOFExit0}})
	if err != nil {
		t.Fatal(err)
	}
	done := startHost(t, e, hostOnEOFExit7)
	waitHostStarted(t, e, 1)
	e.CloseLink()
	if err := waitDone(t, done); err != nil {
		t.Errorf("err = %v, want the host of the config", err)
	}
}

// T-H2
func TestCloseLinkClosesHostStdin(t *testing.T) {
	e := newExt(t, nil)
	done := startHost(t, e, hostOnEOFExit7)
	waitHostStarted(t, e, 1)
	e.CloseLink()
	err := waitDone(t, done)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Errorf("err = %v, want exit 7, which the host gives only after EOF on stdin", err)
	}
}

// T-H3
func TestNewHostAfterExit(t *testing.T) {
	e := newExt(t, nil)
	done := startHost(t, e, hostQuits)
	if err := waitDone(t, done); err != nil {
		t.Fatal(err)
	}
	done = startHost(t, e, hostOnEOFExit0)
	waitHostStarted(t, e, 2)
	e.CloseLink()
	if err := waitDone(t, done); err != nil {
		t.Error(err)
	}
}

// T-H4
func TestHostIgnoresEOFIsKilled(t *testing.T) {
	e := newExt(t, nil)
	e.hostWait = shortHostWait
	done := startHost(t, e, hostIgnoresEOF)
	pid := waitHostStarted(t, e, 1).PID
	begin := time.Now()
	e.CloseLink()
	if err := waitDone(t, done); !errors.Is(err, ErrHostStuck) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(begin); d < shortHostWait {
		t.Errorf("killed after %v, want about %v", d, shortHostWait)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("host %d: kill 0 = %v, want ESRCH", pid, err)
	}
}

// T-H6
func TestHostChildHoldsStderrIsNotStuck(t *testing.T) {
	t.Setenv("GORACE", "atexit_sleep_ms=0") // A race build sleeps 1s at exit, past the wait.
	e := newExt(t, nil)
	e.hostWait = shortHostWait
	done := startHost(t, e, hostLeavesChild)
	waitHostStarted(t, e, 1)
	e.CloseLink()
	if err := waitDone(t, done); err != nil {
		t.Errorf("err = %v, want nil: the host exited 0 at once", err)
	}
}

// T-H5
func TestHostMissingBinary(t *testing.T) {
	e := newExt(t, nil)
	if err := e.ServeHost(context.Background(), "/nonexistent/host"); err == nil || errors.Is(err, ErrLinkOpen) {
		t.Fatalf("err = %v", err)
	}
	// The failed start leaves no open link.
	p := connect(t, e)
	if env := p.next(); env.Name != proto.EventHello {
		t.Errorf("first frame = %+v", env)
	}
}
