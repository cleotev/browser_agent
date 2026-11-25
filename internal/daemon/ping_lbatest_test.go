//go:build darwin && lbatest

package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// tick runs one tick by hand and returns the ping it sent.
func (h *testDaemon) tick(t *testing.T, f *fakeHost) proto.Envelope {
	t.Helper()
	h.pingTick(f.l)
	e := f.next(t, "a ping")
	if e.Type != proto.TypeControl || e.Name != proto.ControlPing {
		t.Fatalf("want a ping, got %+v", e)
	}
	return e
}

// sleep runs the ticks that mark f asleep and returns their pings.
func (h *testDaemon) sleep(t *testing.T, f *fakeHost) []proto.Envelope {
	t.Helper()
	pings := []proto.Envelope{h.tick(t, f), h.tick(t, f), h.tick(t, f)}
	if !h.isAsleep(f) {
		t.Fatal("not asleep after two misses")
	}
	return pings
}

// isAsleep returns the mark of f.
func (h *testDaemon) isAsleep(f *fakeHost) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return f.l.asleepLocked()
}

// waitCounted waits until a ping answer has cleared the count of f.
func (h *testDaemon) waitCounted(t *testing.T, f *fakeHost) {
	t.Helper()
	waitUntil(t, "the ping answer", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return f.l.unanswered == 0
	})
}

// TestNoPingAnswerReturnsAsleep is AC 6, on the real ticker. The last part shows
// that the ticker path also clears the mark. The mark can come back on a slow run,
// so that part reads the mark and makes no call.
func TestNoPingAnswerReturnsAsleep(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.ping = 15 * time.Millisecond }})
	f := h.dialPinged(t, func(proto.Envelope) {})
	h.handshake(t, f, "b1")
	waitUntil(t, "the asleep mark", func() bool { return h.isAsleep(f) })

	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeExtensionAsleep)
	if r.Browser == nil || r.Browser.ID != "b1" {
		t.Errorf("browser %+v, want the chosen b1", r.Browser)
	}
	if n := len(h.openLinks()); n != 1 {
		t.Errorf("%d links, want the link to stay open", n)
	}
	if list := h.Browsers(); len(list) != 1 || !list[0].Asleep {
		t.Errorf("browsers %+v, want one asleep", list)
	}

	f.onPing(func(e proto.Envelope) {
		ok, err := proto.NewResponseOK(e.ID, nil)
		if err != nil {
			return
		}
		raw, err := proto.Encode(ok)
		if err != nil {
			return
		}
		proto.WriteLine(f.c, raw)
	})
	waitUntil(t, "no asleep mark", func() bool { return !h.isAsleep(f) })
}

// TestOneAnswerClearsAsleep is AC 14. The ticks are by hand, so a slow run cannot
// add a miss between the answer and the call.
func TestOneAnswerClearsAsleep(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	pings := h.sleep(t, f)
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeExtensionAsleep)

	f.ok(t, pings[2].ID)
	h.waitCounted(t, f)
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, f)
	wantOK(t, reply(t, ch))
}

// TestAsleepLinkDoesNotHoldCall has a known browser that never answered the status
// and fell asleep. The answer is unlikely to come, so a call refuses at once.
func TestAsleepLinkDoesNotHoldCall(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	f.extHello(t, "b1", proto.ProtocolVersion)
	h.mu.Lock()
	f.l.unanswered = missedPings + 1
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	wantCode(t, h.Call(ctx, "navigate", nil), proto.CodeExtensionAsleep)
}

func TestOneMissNotAsleep(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	h.tick(t, f)
	h.tick(t, f)
	if h.isAsleep(f) {
		t.Fatal("asleep after one miss")
	}
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, f)
	wantOK(t, reply(t, ch))
}

// TestLateAnswerCounts answers the oldest ping, after two newer ones went out.
func TestLateAnswerCounts(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	pings := h.sleep(t, f)
	f.ok(t, pings[0].ID)
	h.waitCounted(t, f)

	h.tick(t, f)
	h.tick(t, f)
	if h.isAsleep(f) {
		t.Error("asleep after one miss: the answer did not clear the count")
	}
}

func TestPingErrorResponseCounts(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	pings := h.sleep(t, f)
	f.send(t, proto.NewResponseError(pings[2].ID,
		proto.MustError(proto.CodeCDPError, "failed", "Try again.", proto.SourceBuiltin)))
	h.waitCounted(t, f)
}

func TestPingsContinueWhileAsleep(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	last := h.sleep(t, f)[2]
	next := h.tick(t, f)
	if next.ID == last.ID {
		t.Errorf("two pings with id %q", next.ID)
	}
	if !h.isAsleep(f) {
		t.Error("the mark went away with no answer")
	}
}

func TestPingIDsHaveLinkPrefix(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	a := h.connect(t, "b1")
	b := h.connect(t, "b2")
	if a.l.pingPrefix == b.l.pingPrefix {
		t.Fatalf("both links have the prefix %q", a.l.pingPrefix)
	}
	first, second := h.tick(t, a), h.tick(t, a)
	if !strings.HasPrefix(first.ID, a.l.pingPrefix) || !strings.HasPrefix(second.ID, a.l.pingPrefix) {
		t.Errorf("ids %q, %q, want the prefix %q", first.ID, second.ID, a.l.pingPrefix)
	}
	if first.ID == second.ID {
		t.Errorf("two pings with id %q", first.ID)
	}
	if id := h.tick(t, b).ID; !strings.HasPrefix(id, b.l.pingPrefix) {
		t.Errorf("id %q, want the prefix %q", id, b.l.pingPrefix)
	}
	h.wantNoPending(t, a.l) // A ping is not a call.
}

// endInner ends the open inner requests of f as a run-out wait does, so a test
// keeps its long d.t.request for the request that comes next.
func (h *testDaemon) endInner(t *testing.T, f *fakeHost) {
	t.Helper()
	h.mu.Lock()
	for id, p := range f.l.pending {
		delete(f.l.pending, id)
		p.ch <- outcome{end: timedOut}
	}
	h.mu.Unlock()
	waitUntil(t, "no open inner request", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return f.l.innerOpen == 0
	})
}

// TestAnswerReasksStatusWhenUnknown is gap 1 of the plan. The inner request runs
// out, as it does at 35 seconds on a link that goes asleep at 60. The next ping
// answer asks again, once, and that answer gives the browser.
func TestAnswerReasksStatusWhenUnknown(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
	f.nextStatus(t)
	h.endInner(t, f)

	ping := h.tick(t, f)
	f.ok(t, ping.ID)
	f.ok(t, ping.ID)
	h.waitCounted(t, f)
	f.answerStatus(t, "b1")
	h.waitStatus(t, f)
	f.nextHello(t, "the repeat hello")
	if list := h.Browsers(); len(list) != 1 || list[0].ID != "b1" {
		t.Errorf("browsers %+v, want b1", list)
	}
	h.wantNoLines(t, f) // A second request would be here.
}

func TestAnswerNoReaskWhileOpen(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
	f.nextStatus(t)
	f.ok(t, h.tick(t, f).ID)
	h.waitCounted(t, f)
	h.wantNoLines(t, f)
}

func TestAnswerNoReaskWhenDone(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.ok(t, h.tick(t, f).ID)
	h.waitCounted(t, f)
	h.wantNoLines(t, f)
}

// TestFullQueueCountsAsMiss stops the host and fills the queue. Each tick must
// return, and the dropped pings must still mark the link.
func TestFullQueueCountsAsMiss(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dialStopped(t)
	big, err := proto.NewRequest(newID(), "navigate", padArgs(proto.MaxRequest-1024))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	m, err := h.seal(big)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	for f.l.tryEnqueue(m) {
		// The writer stops when the socket buffer is full, so this ends.
	}
	for range 3 {
		h.pingTick(f.l)
	}
	if !h.isAsleep(f) {
		t.Error("not asleep after two dropped pings")
	}
}
