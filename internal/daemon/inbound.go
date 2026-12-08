package daemon

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/transport"
)

// readLoop handles messages until the link ends. A line that does not decode does
// not end the link, because the next line can still be good. It never logs a line,
// because a line can hold page text.
//
// The forward rule (spec 17.6, S3; AM13, AM40): a later build can add a field or
// change its type, and its line must still give protocol_mismatch, not a bad line.
// So the versions of a hello are read before the full decode, and v of another line
// that does not decode is read after it.
func (d *Daemon) readLoop(l *link) {
	defer d.closeLink(l)
	for {
		raw, err := l.conn.Read()
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, transport.ErrClosed) {
				d.logf("link %d: read: %v", l.seq, err)
			}
			return
		}
		h, isHello := proto.PeekHello(raw)
		skew := isHello && h.Protocol != proto.ProtocolVersion &&
			(h.From == proto.FromHost || h.From == proto.FromExtension)
		if skew {
			d.markMismatch(l, *versionError(h.From, h.Protocol, sideRelease(h.From, h.LBA, h.Extension)))
		}
		e, err := proto.Decode(raw)
		switch {
		case err == nil:
			d.inbound(l, e)
		case skew:
			d.inbound(l, versionsOnly(h))
		default:
			if v, ok := proto.PeekV(raw); ok && v != proto.ProtocolVersion {
				d.markMismatch(l, *versionError(proto.FromExtension, v, d.extVersionOf(l)))
			} else {
				d.logf("link %d: bad line: %v", l.seq, err)
			}
		}
	}
}

// extVersionOf returns the extension release that l knows, "" with none. It takes
// d.mu apart from markMismatch, which takes it too.
func (d *Daemon) extVersionOf(l *link) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return l.extVersion
}

// sideRelease returns the release of a hello from the side from: the host sends
// lba_version, and the extension sends extension_version (spec 17.6, S2).
func sideRelease(from, lba, extension string) string {
	if from == proto.FromExtension {
		return extension
	}
	return lba
}

// inbound routes one message from a host. It never blocks, so a slow call cannot
// hold the read loop. Messages it does not name are ignored. The host sends an
// event with a client only to that client's socket, and one with no client, such
// as bind_pick, to every daemon.
func (d *Daemon) inbound(l *link, e proto.Envelope) {
	switch e.Type {
	case proto.TypeResponse:
		d.onResponse(l, e)
	case proto.TypeEvent:
		switch e.Name {
		case proto.EventHello:
			switch e.From {
			case proto.FromHost:
				d.onHostHello(l, e)
			case proto.FromExtension:
				d.onExtensionHello(l, e)
			}
		case proto.EventBindResult:
			d.onBindResult(e)
		case proto.EventBindPick:
			d.onBindPick(l, e)
		case proto.EventDebuggerDetached:
			d.events.push(l, e)
		case proto.EventGroupLost:
			// One with no client names no client of this daemon, and the MCP event
			// needs a tab id.
			if e.Client != "" && len(e.TabIDs) > 0 {
				d.events.push(l, e)
			}
		case proto.EventCaptchaDetected, proto.EventUserDone, proto.EventDownloadPending, proto.EventDownloadDone:
			if !tabEventOK(e) {
				break
			}
			d.events.push(l, e)
			// Done gives the tab back, so a call that failed with user_has_control can
			// pass now. The counts clear as at a success, and an act refused three
			// times during the handover does not get repeated_failure after Done (#254).
			if e.Name == proto.EventUserDone {
				d.loop.reset()
			}
		case proto.EventPromptResult:
			d.onPromptResult(l, e)
		}
	}
}

// tabEventOK reports whether e, one of the four new events, has the form that the
// MCP event needs: a client, a tab id that is not negative, and for download_done
// an answer of allowed or declined (spec 17.4, Hand over and CAPTCHA, item 9).
// proto.Decode checks no form, so this is the only check. The daemon drops any
// other form with no log line, as it does a group_lost with no client.
func tabEventOK(e proto.Envelope) bool {
	if e.Client == "" || e.TabID == nil || *e.TabID < 0 {
		return false
	}
	if e.Name == proto.EventDownloadDone {
		return e.Answer == proto.AnswerAllowed || e.Answer == proto.AnswerDeclined
	}
	return true
}

// onResponse gives e to the call that waits for it. With no waiter it drops e: the
// call has ended, and a late response is not an error. A protocol_mismatch marks
// the link in every case, also on a late response or a ping answer. A response
// with prompt starts its wait here, under the lock and before the channel send, so
// a prompt_result that the read loop takes next finds the wait.
func (d *Daemon) onResponse(l *link, e proto.Envelope) {
	if e.Error != nil && e.Error.Code == proto.CodeProtocolMismatch {
		d.markMismatch(l, *e.Error)
	}
	if strings.HasPrefix(e.ID, l.pingPrefix) {
		d.onPingAnswer(l)
		return
	}
	d.mu.Lock()
	p, ok := l.pending[e.ID]
	delete(l.pending, e.ID)
	if ok && p.wait != nil {
		d.takePromptLocked(l, e, p.wait)
	}
	d.mu.Unlock()
	if ok {
		p.ch <- outcome{env: e}
	}
}

// onHostHello marks that the host has spoken, keeps its release, checks its
// version, and greets it. Each host hello replaces the release, and a hello with
// none leaves it empty (E9).
func (d *Daemon) onHostHello(l *link, e proto.Envelope) {
	d.mu.Lock()
	l.hostHello = true
	l.hostVersion = e.LBAVersion
	d.mu.Unlock()
	d.checkVersion(l, e)
	d.spawn(func() { d.greet(l) })
}

// onExtensionHello puts the browser in the table, checks its version, and greets
// it. An empty browser_id changes nothing, because a known id must not turn
// unknown.
func (d *Daemon) onExtensionHello(l *link, e proto.Envelope) {
	d.mu.Lock()
	if e.BrowserID != "" {
		l.browserID = e.BrowserID
	}
	if e.ExtensionVersion != nil {
		l.extVersion = *e.ExtensionVersion
	}
	d.broadcastLocked()
	d.mu.Unlock()
	d.checkVersion(l, e)
	d.spawn(func() { d.greet(l) })
}

// versionsOnly is the hello of h for the hello handlers, for a hello of another
// version that did not decode. It holds only what PeekHello read. The browser_id is
// not read, so the table learns the browser from the inner status.
func versionsOnly(h proto.HelloVersions) proto.Envelope {
	e := proto.Envelope{V: h.Protocol, Type: proto.TypeEvent, Name: proto.EventHello,
		From: h.From, ProtocolVersion: h.Protocol, LBAVersion: h.LBA}
	if h.Extension != "" {
		e.ExtensionVersion = &h.Extension
	}
	return e
}

// checkVersion marks l if the hello e has another version.
func (d *Daemon) checkVersion(l *link, e proto.Envelope) {
	var ext string
	if e.ExtensionVersion != nil {
		ext = *e.ExtensionVersion
	}
	if m := versionError(e.From, cmp.Or(e.ProtocolVersion, e.V), sideRelease(e.From, e.LBAVersion, ext)); m != nil {
		d.markMismatch(l, *m)
	}
}

// greet sends the hello, then the inner browser_status, in that order on one
// goroutine, so the hello is first on the wire.
func (d *Daemon) greet(l *link) {
	d.sendHello(l)
	d.askStatus(l)
}

// askStatus runs one inner browser_status. A late daemon gets no hello from the
// extension, so this response is how it learns the browser.
func (d *Daemon) askStatus(l *link) {
	d.mu.Lock()
	l.innerOpen++
	d.mu.Unlock()
	d.runStatus(l)
}

// statusResult is the part of the browser_status result that the table holds.
type statusResult struct {
	BrowserID        string `json:"browser_id"`
	Name             string `json:"name"`
	OS               string `json:"os"`
	ChromeVersion    string `json:"chrome_version"`
	ExtensionVersion string `json:"extension_version"`
}

// runStatus is the round trip of an inner request that the caller counted in
// innerOpen. Any answer ends the wait of a call, also an error. No answer leaves
// statusDone false, so the next extension hello or ping answer asks again. It ends
// when the round trip does: at d.t.request at the latest. The answer can name the
// browser, so a repeat hello can follow.
func (d *Daemon) runStatus(l *link) {
	env, end := d.statusTrip(l)
	var s statusResult
	if end == answered && env.OK != nil && *env.OK {
		if err := json.Unmarshal(env.Result, &s); err != nil {
			d.logf("link %d: browser_status: %v", l.seq, err)
		}
	}
	d.mu.Lock()
	l.innerOpen--
	if end == answered {
		l.browserID = cmp.Or(s.BrowserID, l.browserID)
		l.name = cmp.Or(s.Name, l.name)
		l.os = cmp.Or(s.OS, l.os)
		l.chromeVersion = cmp.Or(s.ChromeVersion, l.chromeVersion)
		l.extVersion = cmp.Or(s.ExtensionVersion, l.extVersion)
		l.statusDone = true
		d.broadcastLocked()
	}
	d.mu.Unlock()
	d.sendHello(l)
}

// statusTrip sends the inner request on l and waits for its answer. It waits on
// d.ctx and no call ctx, because the table needs the answer after any call ends.
func (d *Daemon) statusTrip(l *link) (proto.Envelope, ending) {
	e, err := proto.NewRequest(newID(), toolStatus, nil)
	if err != nil {
		d.logf("link %d: browser_status: %v", l.seq, err)
		return proto.Envelope{}, cancelled
	}
	e.Inner = new(true)
	m, err := d.seal(e)
	if err != nil {
		d.logf("link %d: browser_status: %v", l.seq, err)
		return proto.Envelope{}, cancelled
	}
	return d.roundTrip(d.ctx, l, e.ID, m, true) // No client cancels d.ctx, so no cancel goes.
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

// onBindResult ends the wait of the browser. An answer that names another directory
// is for a prompt that the run never joined: the bind_prompt of the run reached the
// extension after that answer, and it opens a prompt of its own. So the run keeps
// waiting (rule R1). An answer with no directory counts: an extension built before
// this field sends none, and the protocol version cannot tell. So do the fakes.
func (d *Daemon) onBindResult(e proto.Envelope) {
	dir, named := jsonString(e.ProfileDirectory)
	d.mu.Lock()
	run := d.runs[e.BrowserID]
	d.mu.Unlock()
	if named && run != nil && run.dir != dir {
		return
	}
	d.finishBind(e.BrowserID, BindResult{Answer: e.Answer})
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
