package host

import (
	"errors"
	"fmt"
	"net"
	"os"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/cleotev/browser_agent/internal/proto"
)

// socket names one file in the socket directory.
type socket struct {
	client string // The socket name, which is the daemon pid.
	pid    int
	path   string
}

// conn is one open daemon socket.
type conn struct {
	socket
	link   net.Conn
	q      chan []byte
	queued atomic.Int64 // Bytes in q.
	done   chan struct{}
}

var dialSocket = func(path string) (net.Conn, error) { return net.Dial("unix", path) } // replaced in tests

// newConn returns a conn with an empty queue.
func newConn(s socket, link net.Conn) *conn {
	return &conn{
		socket: s,
		link:   link,
		q:      make(chan []byte, queueMessages),
		done:   make(chan struct{}),
	}
}

// connect is one round of tries for a reserved name. Only ECONNREFUSED retries,
// because a daemon can be between bind and listen. Only a process that is gone
// loses its file.
func (h *host) connect(s socket) {
	for try := range dialTries {
		if try > 0 {
			time.Sleep(dialSpacing)
		}
		link, err := dialSocket(s.path)
		switch {
		case err == nil:
			h.open(s, link)
			return
		case errors.Is(err, unix.ENOENT):
			h.release(s.client)
			return
		case !errors.Is(err, unix.ECONNREFUSED):
			h.release(s.client)
			logf("%s: dial: %v", s.client, err)
			return
		}
		if processGone(s.pid) {
			removeFile(s)
			h.release(s.client)
			return
		}
	}
	h.release(s.client)
	logf("%s: refused, waiting for the next directory event", s.client)
}

// open starts a conn. The hello goes into the queue before the conn joins the
// table, so it is first on the socket.
func (h *host) open(s socket, link net.Conn) {
	c := newConn(s, link)
	c.enqueue(h.hello)
	h.mu.Lock()
	h.socks[s.client] = c
	h.mu.Unlock()
	go c.write()
	go h.read(c)
}

// enqueue adds raw to the queue. It never blocks. A full queue closes the socket,
// and the reader then runs teardown. After the conn joins the table, only the
// stdin reader calls it, so the checks need no lock of their own.
func (c *conn) enqueue(raw []byte) {
	if c.queued.Add(int64(len(raw))) > queueBytes {
		c.link.Close()
		return
	}
	select {
	case c.q <- raw:
	default:
		c.link.Close()
	}
}

// write sends the queue to the socket. On an error it closes the socket, and the
// reader then runs teardown.
func (c *conn) write() {
	for {
		select {
		case <-c.done:
			return
		case raw := <-c.q:
			if err := proto.WriteLine(c.link, raw); err != nil {
				c.link.Close()
				return
			}
			c.queued.Add(-int64(len(raw)))
		}
	}
}

// read relays lines to stdout until the socket ends. A line that cannot go to
// Chrome closes this socket only.
func (h *host) read(c *conn) {
	defer h.teardown(c)
	lines := proto.NewLineReader(c.link)
	for {
		line, err := lines.ReadLine()
		if errors.Is(err, proto.ErrEmptyMessage) {
			continue
		}
		if errors.Is(err, proto.ErrLineTooLong) {
			logf("%s: %v", c.client, err)
		}
		if err != nil {
			return
		}
		frame, err := tag(line, c.client)
		if err != nil {
			logf("%s: %v", c.client, err)
			return
		}
		h.out <- frame
	}
}

// tag returns line as a native frame with client set. The first check keeps a
// huge line from being parsed. The second is after SetClient, because tagging
// grows a message.
func tag(line []byte, client string) ([]byte, error) {
	if len(line) > proto.MaxNativeWrite {
		return nil, proto.ErrWriteTooLarge
	}
	body, err := proto.SetClient(line, client)
	if err != nil {
		return nil, err
	}
	if err := proto.CheckWriteSize(body); err != nil {
		return nil, err
	}
	return nativeFrame(body), nil
}

// nativeFrame returns body as a native frame.
func nativeFrame(body []byte) []byte {
	return proto.AppendNative(make([]byte, 0, 4+len(body)), body)
}

// teardown ends a conn. It runs only on the reader goroutine, so it runs once and
// client_gone follows the last message. The name stays reserved until client_gone
// is in h.out, or a new round could send a new hello before it. A live daemon
// keeps its file. A closed link makes no directory event, so the scan after the
// poll connects it again, at most once for each goneWait.
func (h *host) teardown(c *conn) {
	h.reserve(c.client)
	c.link.Close()
	close(c.done)
	h.out <- goneFrame(c.client)
	h.release(c.client)
	if waitGone(c.pid) {
		removeFile(c.socket)
		return
	}
	if err := h.scan(); err != nil {
		h.end(err)
	}
	logf("%s: process still visible, file stays", c.client)
}

// reserve stops routing to client and keeps a new round from starting.
func (h *host) reserve(client string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.socks[client] = nil
}

// release lets a later scan start a round for client.
func (h *host) release(client string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.socks, client)
}

// goneFrame returns the client_gone event as a native frame.
func goneFrame(client string) []byte {
	return nativeFrame(mustEncode(proto.Envelope{
		V:      proto.ProtocolVersion,
		Type:   proto.TypeEvent,
		Name:   proto.EventClientGone,
		Client: client,
	}))
}

// processGone reports whether no process has this pid. ESRCH is the only proof.
// EPERM means a live process of another user, and any other doubt counts as
// alive.
func processGone(pid int) bool { return errors.Is(unix.Kill(pid, 0), unix.ESRCH) }

// waitGone polls for up to goneWait and reports whether the process is gone. It
// polls because a dead process stays visible until its parent reaps it. A later
// scan removes a file that this poll misses.
func waitGone(pid int) bool {
	deadline := time.Now().Add(goneWait)
	for !processGone(pid) {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(gonePoll)
	}
	return true
}

// removeFile removes a socket file. A round and a poll can both remove one file,
// so ENOENT is not an error.
func removeFile(s socket) {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, unix.ENOENT) {
		logf("%s: remove: %v", s.client, err)
	}
}

// logLines holds the lines that writeLogs has not written.
var logLines = make(chan string, logBacklog)

// writeLogs writes log lines to stderr. A full stderr pipe stops only this
// goroutine.
func writeLogs() {
	for line := range logLines {
		os.Stderr.WriteString(line)
	}
}

// logf adds one line for stderr. It never blocks, so no log line can hold a name
// or client_gone. A line that does not fit is dropped.
func logf(format string, args ...any) {
	select {
	case logLines <- fmt.Sprintf("lba host: "+format+"\n", args...):
	default:
	}
}
