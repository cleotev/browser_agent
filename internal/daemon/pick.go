package daemon

import (
	"slices"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
)

// labelMax is the maxLength of $defs/label in schema/messages.schema.json.
const labelMax = 40

// labelFits reports whether label has 1 to 40 code points, the count of the
// schema and of labelOk in extension/src/store.ts.
func labelFits(label string) bool {
	n := utf8.RuneCountInString(label)
	return n >= 1 && n <= labelMax
}

// onBindPick handles a pick of the side panel off the read loop, because it reads
// Local State and Upsert can wait 5 seconds for the lock.
func (d *Daemon) onBindPick(l *link, e proto.Envelope) {
	d.spawn(func() {
		d.bindPick(l, e)
		if d.t.pickDone != nil {
			select {
			case d.t.pickDone <- struct{}{}:
			default: // The handler does not wait for the test.
			}
		}
	})
}

// bindPick checks a pick and writes its record (spec 17.3, Profile pick, item 4).
// The pick counts as the bind confirm of 17.1 (Bind), so it ends a decline of that
// browser for this daemon. A pick that fails a check writes nothing and sends no
// hello, and the panel shows its save failure (UI state B7). Rule R5: no field of
// the event is trusted, because Decode runs no schema check. A log line names no
// value of the event.
func (d *Daemon) bindPick(l *link, e proto.Envelope) {
	drop := func(reason string) { d.logf("link %d: bind_pick dropped: %s", l.seq, reason) }
	d.mu.Lock()
	known := l.browserID
	d.mu.Unlock()
	switch {
	case e.BrowserID == "":
		drop("no browser_id")
		return
	case known != "" && e.BrowserID != known: // One host link carries one browser.
		drop("browser_id of another browser")
		return
	}
	label, ok := jsonString(e.Label)
	if !ok || !labelFits(label) {
		drop("label is not a string of 1 to 40 code points")
		return
	}
	dir, ok := jsonString(e.ProfileDirectory)
	if !ok {
		drop("profile_directory is not a string")
		return
	}
	p, err := launch.ReadProfiles() // Read now, not the list of the last hello.
	if err != nil {
		drop("no profile list")
		return
	}
	if !slices.Contains(p.Directories(), dir) {
		drop("profile_directory is not in the profile list")
		return
	}
	err = d.store.Upsert(d.ctx, pairing.Record{BrowserID: e.BrowserID, Label: label, ProfileDirectory: dir})
	if err != nil {
		d.logf("link %d: bind_pick: pairing file: %v", l.seq, err)
		return
	}
	d.mu.Lock()
	delete(d.declined, e.BrowserID) // The pick is the confirm. It sets no choice.
	d.mu.Unlock()
	d.SendHello()
}
