package peer

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// socketPair returns the two ends of a connected Unix socket pair of the given
// type. The test closes them at cleanup.
func socketPair(t *testing.T, typ int) (*net.UnixConn, *net.UnixConn) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, typ, 0)
	if err != nil {
		t.Fatalf("socketpair: %v", err)
	}
	return fileConn(t, fds[0]), fileConn(t, fds[1])
}

// fileConn turns fd into a *net.UnixConn and closes fd, because net.FileConn
// keeps its own copy.
func fileConn(t *testing.T, fd int) *net.UnixConn {
	t.Helper()
	f := os.NewFile(uintptr(fd), "socketpair")
	defer f.Close()
	c, err := net.FileConn(f)
	if err != nil {
		t.Fatalf("file conn: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	uc, ok := c.(*net.UnixConn)
	if !ok {
		t.Fatalf("got %T, want *net.UnixConn", c)
	}
	return uc
}

func TestCheckSameUser(t *testing.T) {
	a, _ := socketPair(t, unix.SOCK_STREAM)
	if err := Check(a); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestCheckOtherUID(t *testing.T) {
	a, _ := socketPair(t, unix.SOCK_STREAM)
	mine := os.Geteuid()
	other := mine + 1
	err := check(a, func() int { return other })
	if !errors.Is(err, ErrOtherUser) {
		t.Fatalf("got %v, want ErrOtherUser", err)
	}
	for _, id := range []int{mine, other} {
		if !strings.Contains(err.Error(), strconv.Itoa(id)) {
			t.Errorf("error %q does not name uid %d", err, id)
		}
	}
}

func TestCheckAcceptedConn(t *testing.T) {
	t.Chdir(t.TempDir()) // A relative name keeps the path under the socket limit.
	addr := &net.UnixAddr{Name: "p.sock", Net: "unix"}
	l, err := net.ListenUnix("unix", addr)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	d, err := net.DialUnix("unix", nil, addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer d.Close()
	c, err := l.AcceptUnix()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer c.Close()
	if err := Check(c); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestCheckGetsockoptError(t *testing.T) {
	a, _ := socketPair(t, unix.SOCK_DGRAM)
	if err := Check(a); !errors.Is(err, unix.EINVAL) {
		t.Fatalf("got %v, want EINVAL", err)
	}
}

func TestCheckClosedConn(t *testing.T) {
	a, _ := socketPair(t, unix.SOCK_STREAM)
	a.Close()
	if err := Check(a); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("got %v, want net.ErrClosed", err)
	}
}

func TestCheckNilConn(t *testing.T) {
	if err := Check(nil); !errors.Is(err, errNilConn) {
		t.Fatalf("got %v, want errNilConn", err)
	}
}
