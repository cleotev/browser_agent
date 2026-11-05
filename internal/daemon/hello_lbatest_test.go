//go:build darwin && lbatest

package daemon

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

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
		*first.ClientPath != h.cfg.Identity.Path() || string(first.Lists) != "{}" ||
		first.ProtocolVersion != proto.ProtocolVersion {
		t.Errorf("first form %+v", first)
	}
	if first.Label != nil || first.ProfileDirectory != nil || first.Paired != nil {
		t.Errorf("the first form has pairing fields: %+v", first)
	}

	f.answerStatus(t, "b1")
	wantPairing(t, f.nextHello(t, "the unpaired form"), "null", "null", false)

	h.pair(t, "b1", "Work", "Profile 1")
	h.SendHello()
	wantPairing(t, f.nextHello(t, "the paired form"), `"Work"`, `"Profile 1"`, true)
}

func TestRepeatHelloOnlyOnChange(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.extHello(t, "b1", proto.ProtocolVersion)
	f.answerStatus(t, "b1")
	h.waitStatus(t, f)
	h.sendHello(f.l) // Same content as the worker of the answer, so it is last.
	h.wantNoLines(t, f)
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
	h.sendHello(f.l)
	h.wantNoLines(t, f)
}

func TestSendHelloAfterNewPairing(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	h.sendHello(f.l)
	h.wantNoLines(t, f)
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
