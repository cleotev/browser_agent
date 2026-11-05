//go:build darwin && lbatest

package daemon

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
)

// pair writes one pairing record.
func (h *testDaemon) pair(t *testing.T, id, label, dir string) {
	t.Helper()
	if err := h.store.Upsert(pairing.Record{BrowserID: id, Label: label, ProfileDirectory: dir}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

// wantNoLines fails if the daemon wrote a line to any of hosts.
func (h *testDaemon) wantNoLines(t *testing.T, hosts ...*fakeHost) {
	t.Helper()
	for _, f := range hosts {
		if got := h.flush(t, f); len(got) != 0 {
			t.Errorf("%d lines left the daemon: %+v", len(got), got)
		}
	}
}

// corruptPairing makes the pairing file unreadable.
func corruptPairing(t *testing.T) {
	t.Helper()
	p, err := paths.PairingPath()
	if err != nil {
		t.Fatalf("pairing path: %v", err)
	}
	if err := os.WriteFile(p, []byte("not json"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// wantOneWarning stops the daemon and fails unless stderr has one pairing warning.
func (h *testDaemon) wantOneWarning(t *testing.T) {
	t.Helper()
	h.stop()
	if n := strings.Count(h.stderr.String(), "pairing file:"); n != 1 {
		t.Errorf("%d warnings, want 1: %s", n, h.stderr.String())
	}
}

// TestNoBrowserFix is AC 1.
func TestNoBrowserFix(t *testing.T) {
	t.Run("launch true", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{settings: config.Settings{Launch: true}})
		r := h.Call(t.Context(), "navigate", nil)
		wantCode(t, r, proto.CodeNoBrowser)
		if got := r.Envelope.Error.Fix; !strings.Contains(got, "browser_launch") {
			t.Errorf("fix %q", got)
		}
	})
	t.Run("launch false", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{settings: config.Settings{Launch: false}})
		r := h.Call(t.Context(), "navigate", nil)
		wantCode(t, r, proto.CodeNoBrowser)
		got := r.Envelope.Error.Fix
		if strings.Contains(got, "browser_launch") || !strings.Contains(got, "start Chrome") {
			t.Errorf("fix %q", got)
		}
	})
}

// TestTwoBrowsersAmbiguousNoRequest is AC 4.
func TestTwoBrowsersAmbiguousNoRequest(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Launch: true}})
	h.pair(t, "b1", "Work", "Profile 1")
	a := h.connect(t, "b1")
	b := h.connect(t, "b2")
	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeAmbiguousBrowser)
	if r.Browser != nil {
		t.Errorf("browser %+v, want nil", r.Browser)
	}
	for _, want := range []string{"Work", "Profile 1", "1 unpaired"} {
		if !strings.Contains(r.Envelope.Error.Message, want) {
			t.Errorf("message %q does not hold %q", r.Envelope.Error.Message, want)
		}
	}
	if got := r.Envelope.Error.Fix; !strings.Contains(got, "browser_launch with profile") {
		t.Errorf("fix %q", got)
	}
	h.wantNoLines(t, a, b)
}

// TestProfilePicksMatchingBrowser is AC 10.
func TestProfilePicksMatchingBrowser(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Profile: "Profile 1"}})
	h.pair(t, "b1", "Home", "Default")
	h.pair(t, "b2", "Work", "Profile 1")
	other := h.connect(t, "b1")
	match := h.connect(t, "b2")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, match)
	r := reply(t, ch)
	wantOK(t, r)
	if r.Browser == nil || r.Browser.ID != "b2" || r.Browser.ProfileDirectory != "Profile 1" {
		t.Errorf("browser %+v, want b2", r.Browser)
	}
	h.wantNoLines(t, other)
}

// TestProfileOtherConnectedNoBrowser is AC 11.
func TestProfileOtherConnectedNoBrowser(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Profile: "test", Launch: true}})
	h.pair(t, "b1", "Home", "Default")
	h.pair(t, "b2", "Test", "test")
	f := h.connect(t, "b1")
	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeNoBrowser)
	if got, want := r.Envelope.Error.Fix, `Call browser_launch with profile "test".`; got != want {
		t.Errorf("fix %q, want %q", got, want)
	}
	h.wantNoLines(t, f)
}

// TestChoiceUnpairedDirectoryNoBrowser is AC 12.
func TestChoiceUnpairedDirectoryNoBrowser(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Profile: "Profile 9", Launch: true}})
	f := h.connect(t, "b1")
	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeNoBrowser)
	if got := r.Envelope.Error.Fix; !strings.Contains(got, "browser_launch") {
		t.Errorf("fix %q", got)
	}
	h.wantNoLines(t, f)
}

// TestTwoUnpairedFixOrder is AC 13.
func TestTwoUnpairedFixOrder(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Launch: true}})
	a := h.connect(t, "b1")
	b := h.connect(t, "b2")
	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeAmbiguousBrowser)
	fix := r.Envelope.Error.Fix
	first := strings.Index(fix, "Close the windows")
	if first != 0 || strings.Index(fix, "browser_launch") < first {
		t.Errorf("fix %q does not start with the close step", fix)
	}
	h.wantNoLines(t, a, b)
}

// TestStartWindowNoSilentPick has one browser up when a call starts. A second one
// connects inside the window, so the call must not use the first. The pause is not
// a sync: it gives a silent pick time to reach the wire, and the second dial would
// otherwise hide it with a pending link. A slow run can only make this test pass
// wrongly, never fail wrongly.
func TestStartWindowNoSilentPick(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) {
		tm.startWait = time.Second
		tm.pendingWait = time.Second
	}})
	first := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	select {
	case r := <-ch:
		t.Fatalf("the call ended inside the window: %+v", r.Envelope)
	case <-time.After(50 * time.Millisecond):
	}
	h.wantNoLines(t, first)
	second := h.connect(t, "b2")
	wantCode(t, reply(t, ch), proto.CodeAmbiguousBrowser)
	h.wantNoLines(t, first, second)
}

func TestStartWindowHoldsConnectedBrowser(t *testing.T) {
	const window = 200 * time.Millisecond
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) {
		tm.startWait = window
		tm.pendingWait = time.Hour
	}})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	req := f.next(t, "the request")
	if since := time.Since(h.started); since < window {
		t.Errorf("the request left %v after start, inside the window", since)
	}
	e, err := proto.NewResponseOK(req.ID, nil)
	if err != nil {
		t.Fatalf("response: %v", err)
	}
	f.send(t, e)
	wantOK(t, reply(t, ch))
}

// TestWaitCapped has a link that never says who it is. The call waits for the cap
// and no longer, and the rules then see no browser.
func TestWaitCapped(t *testing.T) {
	const limit = 100 * time.Millisecond
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = limit }})
	h.dial(t)
	start := time.Now()
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)
	since := time.Since(start)
	if since < limit {
		t.Errorf("the wait took %v, want at least %v", since, limit)
	}
	if since > limit+deadline/2 {
		t.Errorf("the wait took %v", since)
	}
}

func TestPendingLinkClosedEndsWait(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.close()
	wantCode(t, reply(t, ch), proto.CodeNoBrowser)
}

func TestWaitEndsOnCtx(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	ctx, cancel := context.WithCancel(t.Context())
	ch := callAsync(ctx, h.Daemon, "navigate", nil)
	cancel()
	r := reply(t, ch)
	wantCode(t, r, proto.CodeTimeout)
	if !strings.Contains(r.Envelope.Error.Message, "cancelled") {
		t.Errorf("message %q", r.Envelope.Error.Message)
	}
	h.wantNoLines(t, f)
}

func TestWaitEndsOnExit(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	h.dial(t)
	ch := callAsync(context.Background(), h.Daemon, "navigate", nil)
	h.cancel()
	wantCode(t, reply(t, ch), proto.CodeTimeout)
}

func TestPairingCorruptNoChoiceUsesBrowser(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	corruptPairing(t)
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, f)
	r := reply(t, ch)
	wantOK(t, r)
	if r.Browser == nil || r.Browser.Paired {
		t.Errorf("browser %+v, want unpaired", r.Browser)
	}
	h.wantOneWarning(t)
}

func TestPairingCorruptWithChoiceNoBrowser(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Profile: "Profile 1"}})
	corruptPairing(t)
	f := h.connect(t, "b1")
	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeNoBrowser)
	text := r.Envelope.Error.Message + r.Envelope.Error.Fix
	for _, word := range []string{"pairing", ".json", "/"} {
		if strings.Contains(text, word) {
			t.Errorf("the refusal holds %q: %s", word, text)
		}
	}
	h.wantNoLines(t, f)
	h.wantOneWarning(t)
}

func TestSetChoice(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	h.pair(t, "b1", "Work", "Profile 1")
	a := h.connect(t, "b1")
	b := h.connect(t, "b2")
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeAmbiguousBrowser)

	h.SetChoice("Profile 1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, a)
	wantOK(t, reply(t, ch))
	h.wantNoLines(t, b)

	h.SetChoice("")
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeAmbiguousBrowser)
}

// TestAsleepNoIDNoChoice has an open link that fell asleep before it gave a
// browser_id. A closed link would give no_browser, and this link is still open.
func TestAsleepNoIDNoChoice(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = 10 * time.Millisecond }})
	f := h.dial(t)
	h.mu.Lock()
	f.l.asleep = true
	h.mu.Unlock()
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeExtensionAsleep)
}
