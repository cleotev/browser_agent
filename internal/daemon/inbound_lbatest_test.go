//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// bindResult sends a bind_result for browser id.
func (f *fakeHost) bindResult(t *testing.T, id, answer string) {
	t.Helper()
	f.send(t, proto.Envelope{V: proto.ProtocolVersion, Type: proto.TypeEvent, Name: proto.EventBindResult,
		BrowserID: id, Answer: answer})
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
	f.next(t, "the request")
	cancel()
	wantCode(t, reply(t, ch), proto.CodeTimeout)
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
