//go:build darwin && lbatest

package daemon

import (
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

// threeProfiles is twoProfiles with a third profile that has no name.
const threeProfiles = `{"profile":{"info_cache":{"Default":{"name":"Home"},"Profile 1":{"name":"Work"},"Profile 2":{}}}}`

// The profile lists of twoProfiles and threeProfiles, sorted by directory.
var (
	twoList   = []proto.Profile{{Directory: "Default", Name: "Home"}, {Directory: "Profile 1", Name: "Work"}}
	threeList = append(slices.Clone(twoList), proto.Profile{Directory: "Profile 2", Name: ""})
)

// wantProfiles fails unless e has exactly this profile list. An empty want needs
// the key with [], not an absent key.
func wantProfiles(t *testing.T, e proto.Envelope, want []proto.Profile) {
	t.Helper()
	if e.Profiles == nil || !slices.Equal(e.Profiles, want) {
		t.Errorf("profiles %+v (nil %v), want %+v", e.Profiles, e.Profiles == nil, want)
	}
}

// wantPairing fails unless e carries these exact JSON values.
func wantPairing(t *testing.T, e proto.Envelope, label, dir string, paired bool) {
	t.Helper()
	if string(e.Label) != label || string(e.ProfileDirectory) != dir {
		t.Errorf("label %s, directory %s, want %s, %s", e.Label, e.ProfileDirectory, label, dir)
	}
	if e.Paired == nil || *e.Paired != paired {
		t.Errorf("paired %v, want %v", e.Paired, paired)
	}
}

// wantNoHello proves that f has the last hello content: no hello is left to send.
// The synchronous sendHello sends the content of now, so new content gives a line
// before the flush sentinel. After a pick that has ended, a changed file gives that
// line whichever of this and the handler's own SendHello runs last, so the pick
// sent no hello and wrote nothing that a hello shows.
func (h *testDaemon) wantNoHello(t *testing.T, f *fakeHost) {
	t.Helper()
	h.sendHello(f.l)
	h.wantNoLines(t, f)
}

// TestNoHelloBeforeHostHello shows the status as the first line. greet sends a
// hello before the status, so any hello would come first.
func TestNoHelloBeforeHostHello(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dial(t)
	f.extHello(t, "b1", proto.ProtocolVersion)
	f.nextStatus(t)
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
}

// TestHelloForms reads the three forms. next checks each line against the schema.
func TestHelloForms(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)

	first := f.nextHello(t, "the first form")
	if first.Client != h.client || first.ClientName != h.cfg.Identity.Name() || first.ClientPath == nil ||
		*first.ClientPath != h.cfg.Identity.Path() || string(first.Lists) != emptyLists ||
		first.ProtocolVersion != proto.ProtocolVersion || first.LBAVersion != version.Release {
		t.Errorf("first form %+v", first)
	}
	if first.Label != nil || first.ProfileDirectory != nil || first.Paired != nil {
		t.Errorf("the first form has pairing fields: %+v", first)
	}
	wantProfiles(t, first, nil) // The test root has no Local State.

	f.answerStatus(t, "b1")
	unpaired := f.nextHello(t, "the unpaired form")
	wantPairing(t, unpaired, "null", "null", false)
	wantProfiles(t, unpaired, nil)

	h.pair(t, "b1", "Work", "Profile 1")
	h.SendHello()
	paired := f.nextHello(t, "the paired form")
	wantPairing(t, paired, `"Work"`, `"Profile 1"`, true)
	wantProfiles(t, paired, nil)
}

// TestHelloProfilesFromLocalState is AC 1 of issue 128: each hello lists the
// profiles of Local State (spec 17.3, Profile pick, item 1).
func TestHelloProfilesFromLocalState(t *testing.T) {
	h := startDaemon(t, daemonOpts{before: func(string) { writeLocalState(t, twoProfiles) }})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	wantProfiles(t, f.nextHello(t, "the first form"), twoList)
	f.answerStatus(t, "b1")
	wantProfiles(t, f.nextHello(t, "the repeat hello"), twoList)
}

// TestHelloProfilesParseFailure: a Local State that does not parse gives [] on
// every form.
func TestHelloProfilesParseFailure(t *testing.T) {
	h := startDaemon(t, daemonOpts{before: func(string) { writeLocalState(t, "{") }})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	wantProfiles(t, f.nextHello(t, "the first form"), nil)
	f.answerStatus(t, "b1")
	wantProfiles(t, f.nextHello(t, "the unpaired form"), nil)
	h.pair(t, "b1", "Work", "Profile 1")
	h.SendHello()
	wantProfiles(t, f.nextHello(t, "the paired form"), nil)
}

// TestHelloNewProfileListSendsHello: a changed list is new content, so a repeat
// hello goes out, and the same list again sends nothing.
func TestHelloNewProfileListSendsHello(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	writeLocalState(t, threeProfiles)
	h.SendHello()
	e := f.nextHello(t, "the hello with the new list")
	wantProfiles(t, e, threeList)
	wantPairing(t, e, "null", "null", false)
	h.wantNoHello(t, f)
}

func TestRepeatHelloOnlyOnChange(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.extHello(t, "b1", proto.ProtocolVersion)
	f.answerStatus(t, "b1")
	h.waitStatus(t, f)
	h.wantNoHello(t, f) // Same content as the worker of the answer, so it is last.
}

func TestSendHelloAfterNameChange(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	if !h.cfg.Identity.Observe(&mcp.Implementation{Name: "other-client"}) {
		t.Fatal("the name did not change")
	}
	h.SendHello()
	e := f.nextHello(t, "the new name")
	if e.ClientName != "other-client" {
		t.Errorf("name %q", e.ClientName)
	}
	wantPairing(t, e, "null", "null", false)
	h.wantNoHello(t, f)
}

func TestSendHelloAfterNewPairing(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	h.wantNoHello(t, f)
	h.pair(t, "b1", "Work", "Profile 1")
	h.SendHello()
	wantPairing(t, f.nextHello(t, "the paired form"), `"Work"`, `"Profile 1"`, true)
}

// TestNewLinkGetsHello has a host that closed the link and came back with the same
// pid. Its hello takes this client off the gone list of the extension, so the same
// content must still go out on the new link.
func TestNewLinkGetsHello(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	first := h.dial(t)
	first.hello(t, proto.ProtocolVersion)
	first.nextHello(t, "the hello on the first link")
	first.close()
	second := h.dial(t)
	second.hello(t, proto.ProtocolVersion)
	second.nextHello(t, "the hello on the second link")
}

// TestHelloFullQueueDoesNotWait stops the host and fills the queue. sendHello must
// return and free helloMu, with the hello owed. When the host reads again, a ping
// answer sends that hello. Before the fix of 2026-11-22, sendHello held helloMu in
// enqueue until the host read.
func TestHelloFullQueueDoesNotWait(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dialStopped(t)
	l := f.l
	h.mu.Lock()
	l.hostHello = true // As after the host hello, which a stopped fake cannot send and read.
	h.mu.Unlock()
	big, err := proto.NewRequest(newID(), "navigate", padArgs(proto.MaxRequest-1024))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	m, err := h.seal(big)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	for l.tryEnqueue(m) {
		// The writer stops when the socket buffer is full, so this ends.
	}

	done := make(chan struct{})
	go func() { h.sendHello(l); close(done) }()
	select {
	case <-done:
	case <-time.After(deadline):
		t.Fatalf("sendHello waited more than %v on a full queue", deadline)
	}
	if !l.helloMu.TryLock() {
		t.Fatal("helloMu is held after sendHello")
	}
	sent := l.lastHello
	l.helloMu.Unlock()
	h.mu.Lock()
	owed := l.helloOwed
	h.mu.Unlock()
	if sent != "" || !owed {
		t.Fatalf("last hello %q, owed %v, want none and owed", sent, owed)
	}

	go f.read() // The host reads again.
	waitUntil(t, "an empty queue", func() bool { return len(l.queue) == 0 })
	h.onPingAnswer(l)
	for {
		e := f.next(t, "the owed hello")
		if e.Name == proto.EventHello && e.From == proto.FromDaemon {
			break
		}
		if e.Tool != "navigate" && e.Tool != "browser_status" { // The fill, and the status of the answer.
			t.Fatalf("want the owed hello, got %+v", e)
		}
	}
	h.mu.Lock()
	owed = l.helloOwed
	h.mu.Unlock()
	if owed {
		t.Error("the hello is still owed after it went out")
	}
}
