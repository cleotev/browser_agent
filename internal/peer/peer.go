// Package peer checks who is on the other end of a Unix socket.
package peer

import (
	"errors"
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// ErrOtherUser means the peer runs as a different user. The caller closes that
// connection.
var ErrOtherUser = errors.New("peer: other user")

// errNilConn means Check got a nil connection. A nil *net.UnixConn panics in its
// own methods, so check tests for it first.
var errNilConn = errors.New("peer: nil connection")

// Check returns nil if the peer of c runs as this user. It reads the peer's
// effective user id with LOCAL_PEERCRED, so it compares the effective id of this
// process. A peer with a different user id returns ErrOtherUser
// with both ids in the text. A nil or closed c returns an error. A failed read
// returns the wrapped socket error, and c must be treated as not checked.
func Check(c *net.UnixConn) error { return check(c, os.Geteuid) }

// check is Check with the expected user id supplied by uid.
func check(c *net.UnixConn, uid func() int) error {
	if c == nil {
		return errNilConn
	}
	raw, err := c.SyscallConn()
	if err != nil {
		return fmt.Errorf("peer: %w", err)
	}
	var cred *unix.Xucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	}); err != nil {
		return fmt.Errorf("peer: %w", err)
	}
	if credErr != nil {
		return fmt.Errorf("peer: read credentials: %w", credErr)
	}
	if got, want := int(cred.Uid), uid(); got != want {
		return fmt.Errorf("%w: uid %d, want %d", ErrOtherUser, got, want)
	}
	return nil
}
