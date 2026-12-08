package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"

	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

// profilesNoAccess is the value of the hello key profiles_error when macOS or the
// file mode refused the read of Local State (spec 17.6, S19).
const profilesNoAccess = "no_access"

// helloFields is the content of a daemon hello.
type helloFields struct {
	name          string
	path          string
	known         bool // The browser is known, so label, dir, and paired go out.
	label         string
	dir           string
	paired        bool
	profiles      []proto.Profile // Goes out on every form.
	profilesError string          // profilesNoAccess or "", from the read of profiles. "" leaves the key out.
	lists         json.RawMessage // The policy lists, with all six keys. Goes out on every form.
}

// sendHello sends the daemon hello on l if the host has said hello and the content
// is new. The sealed bytes are the content: an envelope has no id or time, and a
// struct encodes its fields in one order, so the same content seals the same. A
// changed profile list sends a new hello. It holds helloMu across the send, so two
// workers cannot send one content twice or put an old content last. It never waits
// for the queue, as a ping does not: a stopped host must not hold helloMu and the
// workers behind it. A full queue leaves lastHello as it is and sets helloOwed, and
// the next ping answer sends the content of that time (onPingAnswer). It reads the
// pairing file and Local State.
//
// A hello that is too large with the policy lists drops them one file at a time,
// the user file first, until it seals (spec 17.4, Policy files, item 7;
// dropLists has the order and the status). Two files at the limits fit in a
// hello, so this is for a hello that the other fields make large too, such as a
// long profile list. A hello that is too large with empty lists is still lost,
// and then no list drops: the drop would not save it, and it would switch the
// rules off until the daemon ends, also for a later hello that fits with them.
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
	profiles, profilesError := profileList()
	f := helloFields{
		name:          d.cfg.Identity.Name(),
		path:          d.cfg.Identity.Path(),
		known:         b.ID != "",
		label:         b.Label,
		dir:           b.ProfileDirectory,
		paired:        b.Paired,
		profiles:      profiles,
		profilesError: profilesError,
		lists:         d.policyNow().lists,
	}
	m, err := d.seal(helloEnvelope(f))
	if errors.Is(err, proto.ErrWriteTooLarge) && d.sealsWithNoList(f) {
		dropped := false
		for errors.Is(err, proto.ErrWriteTooLarge) {
			// The lists are also new if the worker of another link dropped items first.
			lists, file := d.dropLists(f.lists)
			if file != "" {
				dropped = true
				d.logf("link %d: hello: too large with the policy lists, so the %s lists go out empty", l.seq, file)
			}
			if bytes.Equal(lists, f.lists) {
				break // Only if the counts and the items disagree: no endless loop.
			}
			f.lists = lists
			m, err = d.seal(helloEnvelope(f))
		}
		if dropped {
			d.SendHello() // The other links get the new lists too, once.
		}
	}
	if err != nil {
		d.logf("link %d: hello: %v", l.seq, err)
		return
	}
	if string(m.raw) == l.lastHello {
		return
	}
	if l.tryEnqueue(m) {
		l.lastHello = string(m.raw)
		return
	}
	d.mu.Lock()
	l.helloOwed = true
	d.mu.Unlock()
	d.logf("link %d: hello: the queue is full, so the hello waits for a ping answer", l.seq)
}

// sealsWithNoList reports whether the hello of f seals with lists that have no
// item, so a drop of the policy lists can save it.
func (d *Daemon) sealsWithNoList(f helloFields) bool {
	f.lists = noLists
	_, err := d.seal(helloEnvelope(f))
	return err == nil
}

// profileList returns the profiles of Local State, sorted by directory, and the
// value of the hello key profiles_error. A failure, also a missing file, gives an
// empty list, which encodes as [] (spec 17.3, Profile pick, item 1). A refused read
// also gives profilesNoAccess (spec 17.6, S19), and every other result gives "".
func profileList() ([]proto.Profile, string) {
	p, err := launch.ReadProfiles()
	if err != nil {
		if launch.Refused(err) {
			return []proto.Profile{}, profilesNoAccess
		}
		return []proto.Profile{}, ""
	}
	entries := p.Entries()
	list := make([]proto.Profile, len(entries))
	for i, e := range entries {
		list[i] = proto.Profile(e)
	}
	return list, ""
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
		LBAVersion:      version.Release,
		ClientName:      f.name,
		ClientPath:      &f.path,
		Lists:           f.lists,
		Profiles:        f.profiles,
		ProfilesError:   f.profilesError,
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
