//go:build darwin && lbatest

package daemon

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
)

// discardLog is a logf for a listener with no daemon.
func discardLog(string, ...any) {}

// withUmask sets the umask for the test and restores it.
func withUmask(t *testing.T, mask int) {
	t.Helper()
	old := syscall.Umask(mask)
	t.Cleanup(func() { syscall.Umask(old) })
}

// currentUmask reads the umask, which has no read-only call.
func currentUmask() int {
	mask := syscall.Umask(0)
	syscall.Umask(mask)
	return mask
}

func TestFirstRunFoldersUmask(t *testing.T) {
	root := testRoot(t)
	withUmask(t, 0o027)
	lis, err := listenUnix(discardLog)
	if err != nil {
		t.Fatalf("listenUnix: %v", err)
	}
	defer lis.Close()
	if got := currentUmask(); got != 0o027 {
		t.Errorf("umask after listen is %04o, want 0027", got)
	}
	wantMode(t, filepath.Join(root, "state"), 0o700)
	wantMode(t, filepath.Join(root, "state", "sock"), 0o700)
	wantMode(t, socketPath(t), 0o600)
	c, err := net.Dial("unix", socketPath(t))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c.Close()
}

func TestStaleSocketSamePID(t *testing.T) {
	root := testRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "state", "sock"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath(t), Net: "unix"})
	if err != nil {
		t.Fatalf("stale listen: %v", err)
	}
	stale.SetUnlinkOnClose(false)
	stale.Close()
	if fileGone(t, socketPath(t)) {
		t.Fatal("the stale file is gone before the test")
	}
	lis, err := listenUnix(discardLog)
	if err != nil {
		t.Fatalf("listenUnix on a stale file: %v", err)
	}
	defer lis.Close()
	c, err := net.Dial("unix", socketPath(t))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c.Close()
}

func TestListenLongRootClearError(t *testing.T) {
	root := filepath.Join(testRoot(t), strings.Repeat("x", 100))
	t.Setenv("LBA_TEST_ROOT", root)
	withUmask(t, 0o022)
	_, err := listenUnix(discardLog)
	if !errors.Is(err, paths.ErrSocketPathLong) {
		t.Fatalf("listenUnix: %v, want ErrSocketPathLong", err)
	}
	if got := currentUmask(); got != 0o022 {
		t.Errorf("umask is %04o, want 0022", got)
	}
}

func TestPeerCheckFailClosesPeer(t *testing.T) {
	realCheckPeer := checkPeer
	checkPeer = func(*net.UnixConn) error { return errors.New("refused by test") }
	t.Cleanup(func() { checkPeer = realCheckPeer })
	h := startDaemon(t, daemonOpts{})

	c, err := net.Dial("unix", socketPath(t))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(deadline))
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("read on a refused peer: %v, want EOF", err)
	}
	if got := len(h.openLinks()); got != 0 {
		t.Errorf("%d links after a refused peer, want 0", got)
	}
	waitUntil(t, "a log line", func() bool { return strings.Contains(h.stderr.String(), "refused by test") })
}

func TestListenerCloseRemovesFileTwice(t *testing.T) {
	testRoot(t)
	lis, err := listenUnix(discardLog)
	if err != nil {
		t.Fatalf("listenUnix: %v", err)
	}
	for range 2 {
		if err := lis.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
		if !fileGone(t, socketPath(t)) {
			t.Error("socket file is still there")
		}
	}
}

func TestAcceptEndsOnCtx(t *testing.T) {
	testRoot(t)
	lis, err := listenUnix(discardLog)
	if err != nil {
		t.Fatalf("listenUnix: %v", err)
	}
	defer lis.Close()
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() {
		_, err := lis.Accept(ctx)
		ended <- err
	}()
	cancel()
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Accept: %v, want context.Canceled", err)
		}
	case <-time.After(deadline):
		t.Fatal("Accept did not end on ctx")
	}
}
