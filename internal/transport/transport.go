// Package transport is the interface between the daemon and a host link. All
// socket code stays behind it, so a remote transport can replace the Unix socket
// later.
package transport

import "context"

// Link is one open connection to a host. Messages are raw bytes with no framing,
// so the daemon decodes them and a bad message does not end the link. Read and
// Write may run at the same time, and each has one caller at a time.
type Link interface {
	// Read returns the next message. It returns an error at the end of the link.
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
	// blocks until a link comes, ctx ends, or the Listener closes, and it returns
	// an error in the last two cases.
	Accept(ctx context.Context) (Link, error)
	// Close stops the Listener. It is safe to call more than once.
	Close() error
}
