//go:build darwin && lbatest

package daemon

import (
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
)

// waitChanged fails unless ch closes.
func waitChanged(t *testing.T, ch <-chan struct{}, want string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(deadline):
		t.Fatalf("no change for %s within %v", want, deadline)
	}
}

// browserIDs returns the ids of the table.
func (d *Daemon) browserIDs() []string {
	var ids []string
	for _, b := range d.Browsers() {
		ids = append(ids, b.ID)
	}
	return ids
}

// TestLateDaemonLearnsBrowser is AC 2. The host connected before this daemon, so
// the extension sends no hello, and only the inner response names the browser.
func TestLateDaemonLearnsBrowser(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	ch := callAsync(t.Context(), h.Daemon, "browser_status", nil)
	f.nextHello(t, "the daemon hello")
	f.answerStatus(t, "b1")
	// The answer wakes the call and the repeat hello at once, so either can be first.
	for range 2 {
		e := f.next(t, "the request or the repeat hello")
		if e.Type == proto.TypeEvent {
			continue
		}
		if e.Tool != "browser_status" || e.Inner != nil {
			t.Errorf("the call sent %+v", e)
		}
		ok, err := proto.NewResponseOK(e.ID, nil)
		if err != nil {
			t.Fatalf("response: %v", err)
		}
		f.send(t, ok)
	}
	r := reply(t, ch)
	wantOK(t, r)
	if r.Browser == nil || r.Browser.ID != "b1" || r.Browser.Name != "Google Chrome" {
		t.Errorf("browser %+v", r.Browser)
	}
}

// TestHelloAndStatusOneEntry is AC 3.
func TestHelloAndStatusOneEntry(t *testing.T) {
	check := func(t *testing.T, h *testDaemon, f *fakeHost) {
		t.Helper()
		h.waitStatus(t, f)
		list := h.Browsers()
		if len(list) != 1 || len(h.openLinks()) != 1 {
			t.Fatalf("browsers %+v on %d links, want one", list, len(h.openLinks()))
		}
		b := list[0]
		if b.ID != "b1" || b.Name != "Google Chrome" || b.OS != "macOS" ||
			b.ChromeVersion != "156.0.8078.80" || b.ExtensionVersion != "0.1.0" {
			t.Errorf("browser %+v", b)
		}
	}
	t.Run("hello first", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, proto.ProtocolVersion)
		f.nextHello(t, "the daemon hello")
		first := f.nextStatus(t)
		f.extHello(t, "b1", proto.ProtocolVersion)
		f.nextHello(t, "the repeat hello")
		second := f.nextStatus(t)
		f.sendStatus(t, first.ID, "b1")
		f.sendStatus(t, second.ID, "b1")
		check(t, h, f)
	})
	t.Run("status first", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, proto.ProtocolVersion)
		f.nextHello(t, "the daemon hello")
		f.answerStatus(t, "b1")
		f.nextHello(t, "the repeat hello")
		h.waitStatus(t, f)
		f.extHello(t, "b1", proto.ProtocolVersion)
		f.answerStatus(t, "b1")
		check(t, h, f)
	})
}

// TestClosedLinkEndsOpenCall is AC 5.
func TestClosedLinkEndsOpenCall(t *testing.T) {
	const limit = time.Second
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = time.Hour }})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.next(t, "the request")

	start := time.Now()
	f.close()
	r := reply(t, ch)
	if since := time.Since(start); since > limit {
		t.Errorf("the call took %v to end", since)
	}
	wantCode(t, r, proto.CodeNoBrowser)
	if r.Browser != nil {
		t.Errorf("browser %+v, want nil", r.Browser)
	}
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)
}

func TestBrowserReturnsAfterClose(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.close()
	waitUntil(t, "no browser", func() bool { return len(h.Browsers()) == 0 })
	f = h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, f)
	wantOK(t, reply(t, ch))
}

func TestTwoLinksOneBrowserNewestCarries(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	older := h.connect(t, "b1")
	newer := h.connect(t, "b1")
	if got := h.browserIDs(); len(got) != 1 {
		t.Fatalf("browsers %v, want one", got)
	}
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, newer)
	wantOK(t, reply(t, ch))
	if got := h.flush(t, older); len(got) != 0 {
		t.Errorf("%d lines on the older link", len(got))
	}
}

func TestNewestClosesOlderCarries(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	older := h.connect(t, "b1")
	newer := h.connect(t, "b1")
	newer.close()
	waitUntil(t, "one link", func() bool { return len(h.openLinks()) == 1 })
	if got := h.browserIDs(); len(got) != 1 {
		t.Fatalf("browsers %v, want one", got)
	}
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, older)
	wantOK(t, reply(t, ch))
}

func TestChangedFiresOnEachChange(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	ch := h.Changed()
	f := h.dial(t)
	waitChanged(t, ch, "a new link")

	ch = h.Changed()
	f.extHello(t, "b1", proto.ProtocolVersion)
	waitChanged(t, ch, "a hello")
	if got := h.browserIDs(); len(got) != 1 || got[0] != "b1" {
		t.Errorf("browsers %v, want b1", got)
	}

	ch = h.Changed()
	h.SetChoice("Profile 1")
	waitChanged(t, ch, "a choice")

	ch = h.Changed()
	f.close()
	waitChanged(t, ch, "a closed link")
	if got := h.browserIDs(); len(got) != 0 {
		t.Errorf("browsers %v, want none", got)
	}
}

func TestBrowsersSnapshotPairing(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	if err := h.store.Upsert(pairing.Record{BrowserID: "b1", Label: "Work", ProfileDirectory: "Profile 1"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	h.connect(t, "b1")
	h.connect(t, "b2")
	list := h.Browsers()
	if len(list) != 2 {
		t.Fatalf("browsers %+v, want two", list)
	}
	paired, unpaired := list[0], list[1]
	if paired.ID != "b1" || !paired.Paired || paired.Label != "Work" || paired.ProfileDirectory != "Profile 1" {
		t.Errorf("paired browser %+v", paired)
	}
	if unpaired.ID != "b2" || unpaired.Paired || unpaired.Label != "" || unpaired.ProfileDirectory != "" {
		t.Errorf("unpaired browser %+v", unpaired)
	}
	if paired.ExtensionVersion != "0.1.0" {
		t.Errorf("extension version %q", paired.ExtensionVersion)
	}
}
