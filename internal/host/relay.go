// Package host is the thin relay between Chrome's native port and the daemon
// sockets. It has only the host duties of spec 17.1: it sets and reads client,
// changes the framing, sends its hello, follows the socket directory, removes
// the socket file of a dead process, and exits when stdin closes. It keeps no
// state beyond the open sockets and the names it has reserved.
//
// One goroutine reads stdin and only adds to queues, so a stopped daemon or a
// full stderr pipe cannot delay the exit. One goroutine writes stdout, so frames
// cannot mix.
package host

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

const (
	dialTries     = 5
	dialSpacing   = 500 * time.Millisecond // Tries at 0, 0.5, 1, 1.5, 2 s.
	goneWait      = 2 * time.Second
	gonePoll      = 50 * time.Millisecond
	queueMessages = 1024
	queueBytes    = 2 * proto.MaxNativeRead // 128 MiB. One 64 MiB frame always fits an empty queue.
	stdoutFrames  = 64                      // About 64 MiB at most.
	logBacklog    = 64
)

// host is the state of one relay.
type host struct {
	dir   string
	hello []byte           // Encoded once.
	out   chan []byte      // Prebuilt frames. Only writeStdout reads it.
	stop  chan error       // Cap 1. The first end wins.
	mu    sync.Mutex       // Held only for map work and non-blocking enqueue.
	socks map[string]*conn // By client. A nil value reserves the name.
}

// Run relays between stdin, stdout, and the sockets in dir until the host ends.
// It returns nil at a clean EOF on stdin. Any other end returns an error with
// the prefix "host: ". It does no shutdown work: the caller exits, and the exit
// closes every socket.
func Run(dir string, stdin io.Reader, stdout io.Writer) error {
	if err := paths.EnsureDir(dir); err != nil {
		return fmt.Errorf("host: %w", err)
	}
	w, err := newWatcher(dir)
	if err != nil {
		return err
	}
	h := newHost(dir)
	go writeLogs()
	go h.writeStdout(stdout)
	go func() { h.end(h.readStdin(stdin)) }()
	go func() { h.end(h.follow(w)) }()
	return <-h.stop
}

// newHost returns a host for dir with its hello encoded.
func newHost(dir string) *host {
	pid := os.Getpid()
	return &host{
		dir: dir,
		hello: mustEncode(proto.Envelope{
			V:               proto.ProtocolVersion,
			Type:            proto.TypeEvent,
			Name:            proto.EventHello,
			From:            proto.FromHost,
			ProtocolVersion: proto.ProtocolVersion,
			LBAVersion:      version.Release,
			HostPID:         &pid,
		}),
		out:   make(chan []byte, stdoutFrames),
		stop:  make(chan error, 1),
		socks: make(map[string]*conn),
	}
}

// end stops the host with err. Only the first call counts.
func (h *host) end(err error) {
	select {
	case h.stop <- err:
	default:
	}
}

// readStdin routes frames until stdin ends. It returns nil at EOF on a frame
// boundary. It must not touch h.out or do socket I/O, because each of these can
// block and delay the exit.
func (h *host) readStdin(r io.Reader) error {
	for {
		raw, err := proto.ReadNative(r)
		switch {
		case err == nil:
			h.route(raw)
		case errors.Is(err, proto.ErrEmptyMessage):
		case err == io.EOF:
			return nil
		default:
			return fmt.Errorf("host: stdin: %w", err)
		}
	}
}

// route adds raw, unchanged, to the queue of its client. An untagged event goes
// to every open socket. Anything else is dropped, and the stream stays in sync.
func (h *host) route(raw []byte) {
	r, err := proto.PeekRoute(raw)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case r.Client != "":
		if c := h.socks[r.Client]; c != nil {
			c.enqueue(raw)
		}
	case r.Type == proto.TypeEvent:
		for _, c := range h.socks {
			if c != nil {
				c.enqueue(raw)
			}
		}
	}
}

// writeStdout writes each frame in one Write call. A write error ends the host.
func (h *host) writeStdout(w io.Writer) {
	for frame := range h.out {
		if _, err := w.Write(frame); err != nil {
			h.end(fmt.Errorf("host: stdout: %w", err))
			return
		}
	}
}

// mustEncode encodes an envelope that this package builds, which cannot fail.
func mustEncode(e proto.Envelope) []byte {
	raw, err := proto.Encode(e)
	if err != nil {
		panic(err)
	}
	return raw
}
