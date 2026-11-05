// Package transport is the interface between the daemon and a host link. All
// socket code stays behind it, so a remote transport can replace the Unix socket
// later.
package transport

import (
	"context"
	"net"
)

// ErrClosed is the end of a Link or Listener that this side closed. Read and Accept
// return an error that wraps it, so the daemon needs no socket type to tell a normal
// close from a failure.
var ErrClosed = net.ErrClosed

// Link is one open connection to a host. Messages are raw bytes with no framing,
// so the daemon decodes them and a bad message does not end the link. Read and
// Write may run at the same time, and each has one caller at a time.
type Link interface {
	// Read returns the next message. It returns an error at the end of the link:
	// io.EOF if the other side closed, and ErrClosed after Close.
	Read() ([]byte, error)
	// Write sends one message. It can block while the other side does not read.
	Write(msg []byte) error
	// Close ends the link and unblocks a blocked Read and Write. It is safe to
	// call more than once.
	Close() error
}

// Listener gives the links of hosts that connect.
type Listener interface {
	// Accept returns the next link that passed the checks of the transport. It
	// blocks until a link comes, ctx ends, or the Listener closes. It returns
	// ctx.Err() or an error that wraps ErrClosed in the last two cases.
	Accept(ctx context.Context) (Link, error)
	// Close stops the Listener. It is safe to call more than once.
	Close() error
}
