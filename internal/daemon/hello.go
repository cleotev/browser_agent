package daemon

import (
	"encoding/json"
	"slices"

	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/proto"
)

// helloFields is the content of a daemon hello. It is comparable, so a repeat
// hello goes out only when the content changes.
type helloFields struct {
	name     string
	path     string
	known    bool // The browser is known, so label, dir, and paired go out.
	label    string
	dir      string
	paired   bool
	profiles string // The JSON of the list, so the struct stays comparable and a changed list sends a new hello.
}

// sendHello sends the daemon hello on l if the host has said hello and the content
// is new. It holds helloMu across the send, so two workers cannot send one content
// twice or put an old content last. It ends when the send does: at l.done or
// d.ctx at the latest. It reads the pairing file and Local State.
func (d *Daemon) sendHello(l *link) {
	l.helloMu.Lock()
	defer l.helloMu.Unlock()

	d.mu.Lock()
	ready := l.hostHello
	d.mu.Unlock()
	if !ready {
		return
	}
	b := d.browserOf(l)
	list := profileList()
	key, _ := json.Marshal(list) // A list of strings always encodes.
	f := helloFields{
		name:     d.cfg.Identity.Name(),
		path:     d.cfg.Identity.Path(),
		known:    b.ID != "",
		label:    b.Label,
		dir:      b.ProfileDirectory,
		paired:   b.Paired,
		profiles: string(key),
	}
	if l.lastHello == f {
		return
	}
	m, err := d.seal(helloEnvelope(f, list))
	if err != nil {
		d.logf("link %d: hello: %v", l.seq, err)
		return
	}
	if l.enqueue(d.ctx, m) {
		l.lastHello = f
	}
}

// profileList returns the profiles of Local State, sorted by directory. A failure,
// also a missing file, gives an empty list, which encodes as [] (spec 17.3,
// Profile pick, item 1).
func profileList() []proto.Profile {
	p, err := launch.ReadProfiles()
	if err != nil {
		return []proto.Profile{}
	}
	entries := p.Entries()
	list := make([]proto.Profile, len(entries))
	for i, e := range entries {
		list[i] = proto.Profile{Directory: e.Directory, Name: e.Name}
	}
	return list
}

// helloEnvelope returns the hello of f with this profile list on every form. The
// schema needs label, profile_directory, and paired all together or not at all. An
// unpaired browser has null for the first two.
func helloEnvelope(f helloFields, profiles []proto.Profile) proto.Envelope {
	e := proto.Envelope{
		V:               proto.ProtocolVersion,
		Type:            proto.TypeEvent,
		Name:            proto.EventHello,
		From:            proto.FromDaemon,
		ProtocolVersion: proto.ProtocolVersion,
		ClientName:      f.name,
		ClientPath:      &f.path,
		Lists:           json.RawMessage("{}"),
		Profiles:        profiles,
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
// after Identity.Observe reports a change or after a pairing write, also the write
// of a profile pick. It does not wait for the sends.
func (d *Daemon) SendHello() {
	d.mu.Lock()
	links := slices.Clone(d.links)
	d.mu.Unlock()
	for _, l := range links {
		d.spawn(func() { d.sendHello(l) })
	}
}
