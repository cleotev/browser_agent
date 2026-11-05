package daemon

import (
	"encoding/json"
	"slices"

	"github.com/cleotev/browser_agent/internal/proto"
)

// helloFields is the content of a daemon hello. It is comparable, so a repeat
// hello goes out only when the content changes.
type helloFields struct {
	name   string
	path   string
	known  bool // The browser is known, so label, dir, and paired go out.
	label  string
	dir    string
	paired bool
}

// sendHello sends the daemon hello on l if the host has said hello and the content
// is new. It holds helloMu across the send, so two workers cannot send one content
// twice or put an old content last. It ends when the send does: at l.done or
// d.ctx at the latest. It reads the pairing file.
func (d *Daemon) sendHello(l *link) {
	l.helloMu.Lock()
	defer l.helloMu.Unlock()

	d.mu.Lock()
	ready, id := l.hostHello, l.browserID
	d.mu.Unlock()
	if !ready {
		return
	}
	f := helloFields{name: d.cfg.Identity.Name(), path: d.cfg.Identity.Path(), known: id != ""}
	if f.known {
		if r, ok := d.byBrowserID(id); ok {
			f.label, f.dir, f.paired = r.Label, r.ProfileDirectory, true
		}
	}
	if l.helloSent && l.lastHello == f {
		return
	}
	m, err := d.seal(helloEnvelope(f))
	if err != nil {
		d.logf("link %d: hello: %v", l.seq, err)
		return
	}
	if l.enqueue(d.ctx, m) == nil {
		l.helloSent, l.lastHello = true, f
	}
}

// helloEnvelope returns the hello of f. The schema needs label, profile_directory,
// and paired all together or not at all. An unpaired browser has null for the
// first two.
func helloEnvelope(f helloFields) proto.Envelope {
	e := proto.Envelope{
		V:               proto.ProtocolVersion,
		Type:            proto.TypeEvent,
		Name:            proto.EventHello,
		From:            proto.FromDaemon,
		ProtocolVersion: proto.ProtocolVersion,
		ClientName:      f.name,
		ClientPath:      &f.path,
		Lists:           json.RawMessage("{}"),
	}
	if f.known {
		e.Label = pairedText(f.label, f.paired)
		e.ProfileDirectory = pairedText(f.dir, f.paired)
		e.Paired = &f.paired
	}
	return e
}

// pairedText returns s as JSON, or null for an unpaired browser.
func pairedText(s string, paired bool) json.RawMessage {
	if !paired {
		return json.RawMessage("null")
	}
	raw, _ := json.Marshal(s) // A string always encodes.
	return raw
}

// SendHello sends a repeat hello on each open link whose content changed. Call it
// after Identity.Observe reports a change or after a pairing write. It does not
// wait for the sends.
func (d *Daemon) SendHello() {
	d.mu.Lock()
	links := slices.Clone(d.links)
	d.mu.Unlock()
	for _, l := range links {
		d.spawn(func() { d.sendHello(l) })
	}
}
