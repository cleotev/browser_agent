//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// bindResult sends a bind_result for browser id, with no directory.
func (f *fakeHost) bindResult(t *testing.T, id, answer string) {
	t.Helper()
	f.sendBind(t, id, answer, nil)
}

// bindResultFor sends a bind_result that names the directory of its prompt, as the
// extension does.
func (f *fakeHost) bindResultFor(t *testing.T, id, answer, dir string) {
	t.Helper()
	f.sendBind(t, id, answer, pairedText(dir, true))
}

func (f *fakeHost) sendBind(t *testing.T, id, answer string, dir json.RawMessage) {
	t.Helper()
	f.send(t, proto.Envelope{V: proto.ProtocolVersion, Type: proto.TypeEvent, Name: proto.EventBindResult,
		BrowserID: id, ProfileDirectory: dir, Answer: answer})
}

// bindEnd returns the end of w, or fails at the deadline.
func bindEnd(t *testing.T, w *BindWait) BindResult {
	t.Helper()
	select {
	case <-w.Done():
		return w.Result()
	case <-time.After(deadline):
		t.Fatalf("the wait did not end within %v", deadline)
		return BindResult{}
	}
}

// wantBindOpen fails if w has ended.
func wantBindOpen(t *testing.T, w *BindWait) {
	t.Helper()
	select {
	case <-w.Done():
		t.Fatalf("the wait ended: %+v", w.Result())
	default:
	}
}

// wantBindGone fails unless r is the no_browser end.
func wantBindGone(t *testing.T, r BindResult) {
	t.Helper()
	if r.Err == nil || r.Err.Code != proto.CodeNoBrowser || r.Answer != "" {
		t.Errorf("result %+v, want no_browser", r)
	}
}

// TestChainHostToTargets is the hop test: one host link, and a daemon that starts
// late, so a call must wait for the status answer. After that the host sends only
// debugger_detached, group_lost, bind_result, and responses. A dropped message
// fails at its target: an empty queue, a bind wait that does not end, or a call
// that does not return.
func TestChainHostToTargets(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)

	f.hello(t, proto.ProtocolVersion)
	hello := f.nextHello(t, "the daemon hello")
	if hello.Client != h.client || hello.ClientName != h.cfg.Identity.Name() ||
		hello.ClientPath == nil || *hello.ClientPath != h.cfg.Identity.Path() || *hello.ClientPath == "" {
		t.Errorf("daemon hello %+v", hello)
	}

	ch := callAsync(t.Context(), h.Daemon, "navigate", map[string]string{"url": "https://example.com/"})
	f.answerStatus(t, "b1")
	// The answer wakes the call and the repeat hello at once, so either can be first.
	var req proto.Envelope
	for range 2 {
		if e := f.next(t, "the request or the repeat hello"); e.Type == proto.TypeRequest {
			req = e
		}
	}
	if req.Tool != "navigate" || req.Client != h.client || string(req.Args) != `{"url":"https://example.com/"}` {
		t.Errorf("request %+v, want navigate from client %s", req, h.client)
	}
	res, err := proto.NewResponseOK(req.ID, map[string]string{"status": "complete"})
	if err != nil {
		t.Fatalf("response: %v", err)
	}
	f.send(t, res)
	r := reply(t, ch)
	wantOK(t, r)
	if string(r.Envelope.Result) != `{"status":"complete"}` || r.Browser == nil || r.Browser.ID != "b1" {
		t.Errorf("reply %s, browser %+v", r.Envelope.Result, r.Browser)
	}

	w := h.AwaitBind("b1")
	prompt := proto.BindPromptArgs{BrowserID: "b1", Label: "Work", ProfileDirectory: "Profile 1",
		ClientName: "claude-code", ClientPath: "/path/to/claude"}
	ctl := controlAsync(t.Context(), h.Daemon, "b1", proto.ControlBindPrompt, prompt)
	got := answer(t, f)
	wantOK(t, reply(t, ctl))
	if got.Type != proto.TypeControl || got.Name != proto.ControlBindPrompt || got.Client != h.client {
		t.Errorf("control %+v, want bind_prompt from client %s", got, h.client)
	}

	f.send(t, proto.Envelope{V: proto.ProtocolVersion, Type: proto.TypeEvent, Name: proto.EventDebuggerDetached,
		Client: h.client, TabIDs: []int{12}, Reason: proto.ReasonCanceledByUser})
	f.send(t, proto.Envelope{V: proto.ProtocolVersion, Type: proto.TypeEvent, Name: proto.EventGroupLost})
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	if r := bindEnd(t, w); r.Answer != proto.AnswerConfirmed || r.Err != nil {
		t.Errorf("bind result %+v", r)
	}
	// The read loop keeps the order of the link, so the bind end means that the two
	// events before it were handled.
	queued := h.events.Drain()
	if len(queued) != 1 || queued[0].Name != proto.EventDebuggerDetached ||
		!slices.Equal(queued[0].TabIDs, []int{12}) || queued[0].Reason != proto.ReasonCanceledByUser {
		t.Fatalf("queue %+v, want only the debugger_detached", queued)
	}
	if left := h.events.Drain(); len(left) != 0 {
		t.Errorf("queue after a drain %+v", left)
	}
}

func TestAwaitBindSameObject(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	w := h.AwaitBind("b1")
	if h.AwaitBind("b1") != w {
		t.Error("a second caller got another waiter")
	}
	wantBindOpen(t, w)
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	if r := bindEnd(t, w); r.Answer != proto.AnswerConfirmed || r.Err != nil {
		t.Errorf("result %+v", r)
	}
	if h.AwaitBind("b1") == w {
		t.Error("the ended waiter stayed in the map")
	}
}

func TestBindOutlivesCancelledCall(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = time.Hour }})
	f := h.connect(t, "b1")
	w := h.AwaitBind("b1")
	ctx, cancel := context.WithCancel(t.Context())
	ch := callAsync(ctx, h.Daemon, "browser_launch", nil)
	req := f.next(t, "the request")
	cancel()
	wantCode(t, reply(t, ch), proto.CodeTimeout)
	f.nextCancel(t, req.ID)
	h.wantNoLines(t, f) // The read loop and the writer still run.
	wantBindOpen(t, w)

	f.bindResult(t, "b1", proto.AnswerDeclined)
	if r := bindEnd(t, w); r.Answer != proto.AnswerDeclined {
		t.Errorf("result %+v", r)
	}
}

// TestBindEndsOnClosedLink is the 1 second limit of spec 17.1, Bind item 7.
func TestBindEndsOnClosedLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	w := h.AwaitBind("b1")
	start := time.Now()
	f.close()
	wantBindGone(t, bindEnd(t, w))
	if since := time.Since(start); since > time.Second {
		t.Errorf("the wait took %v to end", since)
	}
}

func TestBindSurvivesOtherLinkClose(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	older := h.connect(t, "b1")
	newer := h.connect(t, "b1")
	other := h.connect(t, "b2")
	w := h.AwaitBind("b1")

	older.close()
	other.close()
	waitUntil(t, "one link", func() bool { return len(h.openLinks()) == 1 })
	wantBindOpen(t, w)

	newer.bindResult(t, "b1", proto.AnswerConfirmed)
	if r := bindEnd(t, w); r.Answer != proto.AnswerConfirmed {
		t.Errorf("result %+v", r)
	}
}

func TestBindEndsOnShutdown(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	h.connect(t, "b1")
	w := h.AwaitBind("b1")
	h.stop()
	wantBindGone(t, bindEnd(t, w))
	wantBindGone(t, bindEnd(t, h.AwaitBind("b1")))
}

func TestBindNoLinkEndsAtOnce(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	h.connect(t, "b1")
	w := h.AwaitBind("b2")
	select {
	case <-w.Done():
	default:
		t.Fatal("the waiter had not ended")
	}
	wantBindGone(t, w.Result())
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.binds); n != 0 {
		t.Errorf("%d waiters in the map", n)
	}
}

func TestBindResultNoWaiterDropped(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	f.bindResult(t, "other", proto.AnswerConfirmed)
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, f)
	wantOK(t, reply(t, ch))
}

func TestBadLineKeepsLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for _, line := range []string{"not json\n", `{"no":"type"}` + "\n", "\n"} {
		if _, err := f.c.Write([]byte(line)); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, f)
	wantOK(t, reply(t, ch))
	h.stop()
	if n := strings.Count(h.stderr.String(), "bad line"); n != 2 {
		t.Errorf("%d bad lines logged, want 2: %s", n, h.stderr.String())
	}
}

func TestOverlongLineClosesLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	chunk := bytes.Repeat([]byte("x"), 1<<20)
	for written := 0; written <= proto.MaxLineRead; written += len(chunk) {
		if _, err := f.c.Write(chunk); err != nil {
			break // The daemon may close first.
		}
	}
	waitUntil(t, "no link", func() bool { return len(h.openLinks()) == 0 })
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)
	h.stop()
	if s := h.stderr.String(); !strings.Contains(s, proto.ErrLineTooLong.Error()) {
		t.Errorf("stderr %q", s)
	}
}

func TestResponseOnStatusErrorEndsWait(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	f.extHello(t, "b1", proto.ProtocolVersion)
	failure := proto.MustError(proto.CodeCDPError, "failed", "Try again.", proto.SourceBuiltin)
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.send(t, proto.NewResponseError(f.nextStatus(t).ID, failure))
	answer(t, f)
	wantOK(t, reply(t, ch))
}
