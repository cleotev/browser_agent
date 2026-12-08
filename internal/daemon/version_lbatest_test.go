//go:build darwin && lbatest

package daemon

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
)

const otherVersion = proto.ProtocolVersion + 1

// extensionMismatch is the error that a newer extension answers with.
func extensionMismatch() proto.Error {
	return proto.MustError(proto.CodeProtocolMismatch,
		fmt.Sprintf("protocol mismatch: the extension has version %d, the request has version %d", otherVersion, proto.ProtocolVersion),
		"Rebuild the daemon.", proto.SourceBuiltin)
}

// mismatchText is the message of a call after the named side sent a hello with otherVersion.
func mismatchText(side string) string {
	return fmt.Sprintf("protocol mismatch: the %s has version %d, the daemon has version %d", side, otherVersion, proto.ProtocolVersion)
}

// mismatchAnswer answers a request with the error of a newer extension.
func (f *fakeHost) mismatchAnswer(t *testing.T, id string) {
	t.Helper()
	f.send(t, proto.NewResponseError(id, extensionMismatch()))
}

// lateHost dials a host that gets to the inner request and answers it with a
// mismatch, as a late daemon sees a newer extension.
func (h *testDaemon) lateHost(t *testing.T) *fakeHost {
	t.Helper()
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
	f.mismatchAnswer(t, f.nextStatus(t).ID)
	return f
}

// wantMismatch fails unless a call returns protocol_mismatch with this message.
func (h *testDaemon) wantMismatch(t *testing.T, message string) {
	t.Helper()
	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeProtocolMismatch)
	if got := r.Envelope.Error.Message; got != message {
		t.Errorf("message %q, want %q", got, message)
	}
}

// waitMismatch waits until the link of f has a mark.
func (h *testDaemon) waitMismatch(t *testing.T, f *fakeHost) {
	t.Helper()
	waitUntil(t, "a mismatch mark", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return f.l.mismatch != nil
	})
}

// TestVersionMismatchBothNumbers is AC 7.
func TestVersionMismatchBothNumbers(t *testing.T) {
	t.Run("host", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, otherVersion)
		h.waitMismatch(t, f)
		h.wantMismatch(t, mismatchText("host"))
	})
	t.Run("extension", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, proto.ProtocolVersion)
		f.extHello(t, "b1", otherVersion)
		h.waitMismatch(t, f)
		h.wantMismatch(t, mismatchText("extension"))
	})
	t.Run("extension-found", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.lateHost(t)
		h.waitMismatch(t, f)
		h.wantMismatch(t, extensionMismatch().Message)
	})
}

// TestLateMismatchedExtension is AC 15. The call starts before the answer, with a
// wait that would otherwise never end, so the mark ends the wait.
func TestLateMismatchedExtension(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.nextHello(t, "the daemon hello")
	f.mismatchAnswer(t, f.nextStatus(t).ID)
	r := reply(t, ch)
	wantCode(t, r, proto.CodeProtocolMismatch)
	if got, want := r.Envelope.Error.Message, extensionMismatch().Message; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

// A mismatch on one link ends the wait, also with another link still pending. The
// wait would otherwise never end.
func TestMismatchEndsWaitForOtherLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	h.dial(t)
	f := h.dial(t)
	f.hello(t, otherVersion)
	h.waitMismatch(t, f)
	waitUntil(t, "two links", func() bool { return len(h.openLinks()) == 2 })
	r := reply(t, callAsync(t.Context(), h.Daemon, "navigate", nil))
	wantCode(t, r, proto.CodeProtocolMismatch)
}

func TestMismatchBeforeChoice(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Profile: "Profile 1"}})
	h.pair(t, "b1", "Work", "Profile 1")
	chosen := h.connect(t, "b1")
	other := h.lateHost(t)
	h.waitMismatch(t, other)
	h.wantMismatch(t, extensionMismatch().Message)
	h.wantNoLines(t, chosen)
}

func TestMismatchKeepsLinkOpen(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dial(t)
	f.hello(t, otherVersion)
	h.waitMismatch(t, f)
	h.wantMismatch(t, mismatchText("host"))
	if n := len(h.openLinks()); n != 1 {
		t.Fatalf("%d links, want 1", n)
	}
	f.close()
	waitUntil(t, "no link", func() bool { return len(h.openLinks()) == 0 })
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)
}

// TestExtensionMismatchTextKept shows that calls after the first get the text of
// the extension, and that a later mismatch does not replace it.
func TestExtensionMismatchTextKept(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.lateHost(t)
	h.waitMismatch(t, f)
	for range 2 {
		r := h.Call(t.Context(), "navigate", nil)
		wantCode(t, r, proto.CodeProtocolMismatch)
		if *r.Envelope.Error != extensionMismatch() {
			t.Errorf("error %+v", r.Envelope.Error)
		}
	}
	f.extHello(t, "b1", otherVersion)
	h.waitBrowser(t, f)
	h.wantMismatch(t, extensionMismatch().Message)
}

func TestLateResponseMismatchMarks(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 30 * time.Millisecond }})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	req := f.next(t, "the request")
	wantCode(t, reply(t, ch), proto.CodeTimeout)
	f.mismatchAnswer(t, req.ID)
	h.waitMismatch(t, f)
	h.wantMismatch(t, extensionMismatch().Message)
}

func TestPingResponseMismatchMarks(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.mismatchAnswer(t, f.l.pingPrefix+"1")
	h.waitMismatch(t, f)
	h.wantMismatch(t, extensionMismatch().Message)
}

// TestForwardRule is the forward rule (spec 17.6, S3; AM13, AM40): a hello of
// another version that does not decode still marks and greets the link, another
// line of another version still marks it, and neither is a bad line in the log.
func TestForwardRule(t *testing.T) {
	write := func(t *testing.T, f *fakeHost, line string) {
		t.Helper()
		if _, err := proto.Decode([]byte(line)); err == nil {
			t.Fatalf("the line decodes, so it does not test the rule: %s", line)
		}
		if err := proto.WriteLine(f.c, []byte(line)); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	wantNoBadLine := func(t *testing.T, h *testDaemon) {
		t.Helper()
		h.stop()
		if n := strings.Count(h.stderr.String(), "bad line"); n != 0 {
			t.Errorf("%d bad lines logged, want 0: %s", n, h.stderr.String())
		}
	}
	t.Run("host hello", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		write(t, f, fmt.Sprintf(`{"v":%[1]d,"type":"event","name":"hello","from":"host","protocol_version":%[1]d,`+
			`"lba_version":"0.6.0","future":true,"host_pid":"7"}`, otherVersion))
		h.waitMismatch(t, f)
		f.nextHello(t, "the daemon hello")
		h.wantMismatch(t, mismatchText("host"))
		wantNoBadLine(t, h)
	})
	t.Run("extension hello", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, proto.ProtocolVersion)
		write(t, f, fmt.Sprintf(`{"v":%[1]d,"type":"event","name":"hello","from":"extension","protocol_version":%[1]d,`+
			`"future":true,"browser_id":7,"extension_version":"0.6.0"}`, otherVersion))
		h.waitMismatch(t, f)
		h.wantMismatch(t, mismatchText("extension"))
		// readLoop puts the mark before the full decode and keeps the release after
		// it, so the release can come after the mark.
		waitUntil(t, "the extension version 0.6.0", func() bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			return f.l.extVersion == "0.6.0"
		})
		wantNoBadLine(t, h)
	})
	t.Run("response", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		write(t, f, fmt.Sprintf(`{"v":%d,"id":"late","type":"response","ok":true,"result":{},"tab_id":"12"}`, otherVersion))
		h.waitMismatch(t, f)
		h.wantMismatch(t, mismatchText("extension"))
		wantNoBadLine(t, h)
	})
}

func TestVersionErrorText(t *testing.T) {
	if e := versionError("host", proto.ProtocolVersion); e != nil {
		t.Errorf("same version: %v", e)
	}
	e := versionError("host", otherVersion)
	if e == nil || e.Source != proto.SourceBuiltin || !strings.Contains(e.Fix, "rebuild") {
		t.Fatalf("error %+v", e)
	}
}
