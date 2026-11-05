package daemon

import (
	"errors"
	"io"
	"net"

	"github.com/cleotev/browser_agent/internal/proto"
)

// readLoop handles messages until the link ends. A line that does not decode is
// skipped, because the next line can still be good. It never logs a line, because
// a line can hold page text.
func (d *Daemon) readLoop(l *link) {
	defer d.closeLink(l)
	for {
		raw, err := l.conn.Read()
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				d.logf("link %d: read: %v", l.seq, err)
			}
			return
		}
		e, err := proto.Decode(raw)
		if err != nil {
			d.logf("link %d: bad line: %v", l.seq, err)
			continue
		}
		d.inbound(l, e)
	}
}

// inbound routes one message from a host. It never blocks, so a slow call cannot
// hold the read loop. Messages it does not name are ignored, group_lost among
// them.
func (d *Daemon) inbound(l *link, e proto.Envelope) {
	switch e.Type {
	case proto.TypeResponse:
		d.onResponse(l, e)
	case proto.TypeEvent:
		switch e.Name {
		case proto.EventHello:
			switch e.From {
			case proto.FromHost:
				d.onHostHello(l)
			case proto.FromExtension:
				d.onExtensionHello(l, e)
			}
		case proto.EventBindResult:
			d.finishBind(e.BrowserID, BindResult{Answer: e.Answer})
		case proto.EventDebuggerDetached:
			d.events.push(e)
		}
	}
}

// onResponse gives e to the call that waits for it. With no waiter it drops e: the
// call has ended, and a late response is not an error.
func (d *Daemon) onResponse(l *link, e proto.Envelope) {
	d.mu.Lock()
	ch, ok := l.pending[e.ID]
	delete(l.pending, e.ID)
	d.mu.Unlock()
	if ok {
		ch <- outcome{env: e}
	}
}

// onHostHello marks that the host has spoken.
func (d *Daemon) onHostHello(l *link) {
	d.mu.Lock()
	defer d.mu.Unlock()
	l.hostHello = true
}

// onExtensionHello puts the browser in the table. An empty browser_id changes
// nothing, because a known id must not turn unknown.
func (d *Daemon) onExtensionHello(l *link, e proto.Envelope) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if e.BrowserID != "" {
		l.browserID = e.BrowserID
	}
	if e.ExtensionVersion != nil {
		l.extVersion = *e.ExtensionVersion
	}
	d.broadcastLocked()
}

// BindResult is the end of a bind wait: the answer of a bind_result, or Err when
// no answer can come.
type BindResult struct {
	Answer string
	Err    *proto.Error
}

// BindWait waits for the bind_result of one browser. It does not depend on any
// call, so a call that is cancelled leaves it running.
type BindWait struct {
	done chan struct{}
	res  BindResult
}

// Done returns a channel that closes at the end of the wait.
func (w *BindWait) Done() <-chan struct{} { return w.done }

// Result returns the end of the wait. It is valid after Done closes.
func (w *BindWait) Result() BindResult { return w.res }

// finish ends the wait. The caller took w out of the map, so it runs once.
func (w *BindWait) finish(r BindResult) {
	w.res = r
	close(w.done)
}

// AwaitBind returns the waiter of browser id. Every caller gets the same waiter
// while it runs. The wait ends at the bind_result, at the close of the last link
// of id, or at exit. With no open link of id, or during exit, the waiter has
// already ended with no_browser, because no answer can come.
func (d *Daemon) AwaitBind(id string) *BindWait {
	d.mu.Lock()
	defer d.mu.Unlock()
	if w := d.binds[id]; w != nil {
		return w
	}
	w := &BindWait{done: make(chan struct{})}
	if d.closing || !d.idOpenLocked(id) {
		gone := d.noBrowserLocked()
		w.finish(BindResult{Err: &gone})
		return w
	}
	d.binds[id] = w
	return w
}

// finishBind ends the waiter of id. With no waiter it drops r.
func (d *Daemon) finishBind(id string, r BindResult) {
	d.mu.Lock()
	w := d.binds[id]
	delete(d.binds, id)
	d.mu.Unlock()
	if w != nil {
		w.finish(r)
	}
}
