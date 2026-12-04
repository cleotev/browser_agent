package daemon

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// errWait is the cause of a call context that ran out of d.t.request.
var errWait = errors.New("daemon: request wait ended")

// sealed is a message that passed seal. A link queue takes nothing else, so no
// message can skip the client tag or the size check.
type sealed struct{ raw []byte }

// ending says how a round trip ended.
type ending int

const (
	answered ending = iota
	closed
	timedOut
	cancelled
)

// linkFinder returns the link for a message, or its refusal. A refusal can also
// return the link of the browser that the call chose. No message goes to that link,
// and the refusal names its browser.
type linkFinder func(context.Context) (*link, *proto.Error)

// outcome goes to the channel of a pending request. Each channel gets at most one,
// from the side that took its entry out of link.pending, and has capacity 1, so
// the send never blocks. It is never closed, so a late response cannot panic.
type outcome struct {
	env proto.Envelope
	end ending
}

// pendingReq is one entry of link.pending. wait is the prompt wait of the send that
// made the request, or nil: onResponse gives it a response with prompt before the
// channel send (see promptHook).
type pendingReq struct {
	ch   chan outcome
	wait *promptKey
}

// Reply is the end of a call. Envelope is a response: the one from the extension,
// with its CDP list never nil, or a refusal from the daemon, with a nil list, or
// with the list of a held answer if the link closed during the hold. Browser is the
// browser that the call went to or chose, also for a blocked tab. It is nil if the
// call chose no browser, or if the link of a send that the choice routed closed. A
// later send of a call names its pin when that link closed (pinOf). Its Name and
// ChromeVersion can be "".
type Reply struct {
	Envelope proto.Envelope
	Browser  *Browser
}

// seal makes m from e, with client set first because the host checks the size
// after it adds client. It returns the errors of proto.Encode and
// proto.CheckWriteSize.
func (d *Daemon) seal(e proto.Envelope) (sealed, error) {
	e.Client = d.client
	raw, err := proto.Encode(e)
	if err != nil {
		return sealed{}, err
	}
	if err := proto.CheckWriteSize(raw); err != nil {
		return sealed{}, err
	}
	return sealed{raw: raw}, nil
}

// Call sends a tool request to the chosen browser and waits for the response. It
// always returns a Reply, and a failure is a response with an error. It returns
// when ctx ends, d ends, or the link closes, and after d.t.request at most, once
// a browser is chosen. The hold of a tab-lost answer can add d.t.linkGrace.
func (d *Daemon) Call(ctx context.Context, tool string, args any) Reply {
	return d.request(ctx, tool, args, d.pick)
}

// callTab is Call for a tool with a tab_id. A tab in the blocked set of the chosen
// link gets the debugger_detached refusal, and no envelope leaves.
func (d *Daemon) callTab(ctx context.Context, tab int, tool string, args any) Reply {
	return d.request(ctx, tool, args, d.pickTab(tab))
}

// callTabInner is callTab for an inner request of the daemon, such as secret_site.
// It has inner true at the root of its envelope, so the panel log of the extension
// shows no row for it (spec 17.4, Secrets, item 3).
func (d *Daemon) callTabInner(ctx context.Context, tab int, tool string, args any) Reply {
	return d.requestWith(ctx, tool, args, d.pickTab(tab), true)
}

// pickTab returns the find function of route for a call on tab. Tab ids have meaning
// only inside a link, so the blocked set is read after the pick. A refused pick uses
// up no block, and a block on another link does not apply. A call cancelled during
// the pick uses up no block either, because the client drops its result.
func (d *Daemon) pickTab(tab int) linkFinder {
	return func(ctx context.Context) (*link, *proto.Error) {
		l, refusal := d.pick(ctx)
		if refusal != nil {
			return l, refusal
		}
		if ctx.Err() != nil {
			return nil, new(callCancelled())
		}
		if d.events.takeBlocked(l, tab) {
			return l, new(detached())
		}
		return l, nil
	}
}

// request builds a tool request and sends it with route.
func (d *Daemon) request(ctx context.Context, tool string, args any, find linkFinder) Reply {
	return d.requestWith(ctx, tool, args, find, false)
}

// requestWith is request with inner: true at the root of the envelope if inner is
// set, and no inner key if not.
func (d *Daemon) requestWith(ctx context.Context, tool string, args any, find linkFinder, inner bool) Reply {
	id := newID()
	e, err := proto.NewRequest(id, tool, args)
	if err != nil {
		return refused(id, badArgs(err))
	}
	if inner {
		e.Inner = new(true)
	}
	return d.route(ctx, e, find)
}

// ControlTo sends a control message to the newest open link of browser id and
// waits for the response, with the limits of Call. It uses no browser choice, so
// it reaches a browser that the rules of pick refuse, such as one with no pairing
// record yet. With no open link of id it returns no_browser. Nil args stays absent,
// as the schema needs for ping.
func (d *Daemon) ControlTo(ctx context.Context, id, name string, args any) Reply {
	reqID := newID()
	e, err := proto.NewControl(reqID, name, args)
	if err != nil {
		return refused(reqID, badArgs(err))
	}
	return d.route(ctx, e, d.linkOf(id))
}

// CallTo sends a tool request to the newest open link of browser id and waits for
// the response, with the limits of Call. It uses no browser choice, as ControlTo
// does. Nil args becomes {}.
func (d *Daemon) CallTo(ctx context.Context, id, tool string, args any) Reply {
	return d.request(ctx, tool, args, d.linkOf(id))
}

// linkOf returns the find function of route for browser id.
func (d *Daemon) linkOf(id string) linkFinder {
	return func(context.Context) (*link, *proto.Error) { return d.newestLink(id) }
}

// route checks e, finds its link, and sends e. A message that fails the checks
// costs no wait.
func (d *Daemon) route(ctx context.Context, e proto.Envelope, find linkFinder) Reply {
	m, err := d.seal(e)
	if errors.Is(err, proto.ErrRequestTooLarge) || errors.Is(err, proto.ErrWriteTooLarge) {
		return refused(e.ID, tooLarge(e.Type))
	}
	if err != nil {
		return refused(e.ID, badArgs(err))
	}
	l, refusal := find(ctx)
	if refusal != nil {
		r := refused(e.ID, *refusal)
		if l != nil {
			r.Browser = d.browserOf(l)
		}
		return r
	}
	env, end := d.roundTrip(ctx, l, e.ID, m, e.Type == proto.TypeRequest)
	if end == answered && tabLost(e.Tool, env) && d.linkEnds(ctx, l) {
		end = closed
	}
	switch end {
	case answered:
		if env.CDP == nil { // null on an end line means that no list is known.
			env.CDP = []string{}
		}
		return Reply{Envelope: env, Browser: d.browserOf(l)}
	case closed:
		why := callCancelled() // Exit closed the link. The browser is not gone.
		if d.ctx.Err() == nil {
			d.mu.Lock()
			why = d.noBrowserLocked()
			d.mu.Unlock()
		}
		r := refused(e.ID, why)
		r.Envelope.CDP = env.CDP // A link that closed first gives nil.
		// A later send of a call names its pin, the browser that the call is bound to
		// (spec 17.4, The wait, item 7). A first send names none (17.1, Failure form).
		if pinOf(ctx) == l {
			r.Browser = d.browserOf(l)
		}
		return r
	case timedOut:
		return Reply{Envelope: proto.NewResponseError(e.ID, waitEnded()), Browser: d.browserOf(l)}
	default:
		return Reply{Envelope: proto.NewResponseError(e.ID, callCancelled()), Browser: d.browserOf(l)}
	}
}

// refused returns a Reply with no browser.
func refused(id string, e proto.Error) Reply {
	return Reply{Envelope: proto.NewResponseError(id, e)}
}

// roundTrip sends m and waits for the response to id. The entry goes in before the
// send, so an answer cannot beat it. The wait ends at d.t.request, ctx, d.ctx, or
// the end of the link. The ctx of the call and d.ctx both matter: the SDK cancels
// the first, and exit cancels the second. A response after the end is dropped. req
// says that m is a request, so a cancel of the client ends it in the extension too
// (forwardCancel). A control sends no cancel.
func (d *Daemon) roundTrip(ctx context.Context, l *link, id string, m sealed, req bool) (proto.Envelope, ending) {
	ctx, cancel := context.WithTimeoutCause(ctx, d.t.request, errWait)
	defer cancel()
	defer context.AfterFunc(d.ctx, cancel)()

	ch := make(chan outcome, 1)
	d.mu.Lock()
	if l.pending == nil {
		d.mu.Unlock()
		return proto.Envelope{}, closed
	}
	addPendingLocked(ctx, l, id, ch)
	d.mu.Unlock()

	sent := l.enqueue(ctx, m) // A failure ends in the select: closeLink answers ch.
	select {
	case o := <-ch:
		return o.env, o.end
	case <-ctx.Done():
		cause := context.Cause(ctx)
		// Only a cancel of the client: exit cancels ctx with the same cause through
		// AfterFunc, and the end of stdin with io.EOF. The control goes in before the
		// entry leaves, so a call with no entry has its cancel in the queue.
		if req && sent && errors.Is(cause, context.Canceled) && d.ctx.Err() == nil {
			d.forwardCancel(l, id)
		}
		d.mu.Lock()
		delete(l.pending, id)
		d.mu.Unlock()
		if errors.Is(cause, errWait) {
			return proto.Envelope{}, timedOut
		}
		return proto.Envelope{}, cancelled
	}
}

// forwardCancel sends the control cancel for request id on l, the link that carried
// it (spec 17.5, Cancel of a call). It takes no pending entry and waits for no
// answer: onResponse drops the answer, whose id no entry holds. It goes into the
// queue now, after its request, so the host relays it after the request. With a
// full queue a goroutine of the daemon waits for room, and a closed link takes
// nothing.
func (d *Daemon) forwardCancel(l *link, id string) {
	e, err := proto.NewControl(newID(), proto.ControlCancel, proto.CancelArgs{ID: id})
	var m sealed
	if err == nil {
		m, err = d.seal(e)
	}
	if err != nil { // A short control always encodes, so this does not happen.
		d.logf("link %d: cancel: %v", l.seq, err)
		return
	}
	if !l.tryEnqueue(m) {
		d.spawn(func() { l.enqueue(d.ctx, m) })
	}
}

// addPendingLocked puts the entry of request id on l, an open link, with the wait of
// the send on ctx. A wait with no pin yet takes l, before the request leaves, so each
// later send of the wait goes to l (spec 17.4, The wait, item 7).
func addPendingLocked(ctx context.Context, l *link, id string, ch chan outcome) {
	w := promptHook(ctx)
	if w != nil && w.pin == nil {
		w.pin = l
	}
	l.pending[id] = pendingReq{ch: ch, wait: w}
}

// tabLost reports an answer that a quit can cause. That Chrome closes the tabs before
// the port is inferred (spec 17.1, Keep-alive and link loss). A wrong tab id gets
// unknown_tab from the owner check of the extension, before any CDP, so it is not
// one. tab_open with no url sends no CDP, and it gets that code only for the tab that
// it opened.
// stopped is not one either: Stop answers at once and the link stays, so the daemon
// returns it with no hold (spec 17.3, Stop, item 2).
func tabLost(tool string, e proto.Envelope) bool {
	if e.Error == nil {
		return false
	}
	switch e.Error.Code {
	case proto.CodeDebuggerDetached:
		return true
	case proto.CodeUnknownTab:
		return len(e.CDP) > 0 || tool == "tab_open"
	}
	return false
}

// linkEnds waits d.t.linkGrace for l to end. A call that ends first keeps the answer.
// A grace of zero, as in testTimings, is no hold, so a link that is closing cannot
// make the result random.
func (d *Daemon) linkEnds(ctx context.Context, l *link) bool {
	if d.t.linkGrace == 0 {
		return false
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, d.t.linkGrace)
	defer cancel()
	select {
	case <-l.done:
		d.logf("link %d: closed %v after a tab-lost answer", l.seq, time.Since(start).Round(time.Millisecond))
		return true
	case <-ctx.Done():
		return false
	}
}

// newID returns a request id.
func newID() string { return rand.Text() }
