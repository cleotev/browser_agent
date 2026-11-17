//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
)

// The tests of spec 17.3 (Profile pick, item 4): a bind_pick of the side panel.
// No test sleeps. A dropped pick is proved by pickDone and the flush sentinel.

// pickRecord is the record of a good pick of b1.
var pickRecord = pairing.Record{BrowserID: "b1", Label: "Work-2", ProfileDirectory: "Profile 1"}

// pickOpts returns a daemon with Local State state, where "" leaves the file out,
// and the channel on which the handler of each pick reports its end.
func pickOpts(t *testing.T, state string) (daemonOpts, <-chan struct{}) {
	t.Helper()
	done := make(chan struct{}, 8)
	return daemonOpts{
		before: func(string) {
			if state != "" {
				writeLocalState(t, state)
			}
		},
		tune: func(tm *timings) { tm.pickDone = done },
	}, done
}

// pick sends the bind_pick of the panel, with no client.
func (f *fakeHost) pick(t *testing.T, id, dir, label string) {
	t.Helper()
	f.pickRaw(t, id, pairedText(dir, true), pairedText(label, true))
}

// pickRaw is pick with raw values. A nil value leaves its key out.
func (f *fakeHost) pickRaw(t *testing.T, id string, dir, label json.RawMessage) {
	t.Helper()
	f.send(t, proto.Envelope{V: proto.ProtocolVersion, Type: proto.TypeEvent, Name: proto.EventBindPick,
		BrowserID: id, ProfileDirectory: dir, Label: label})
}

// waitPick waits until the handler of one pick has ended.
func waitPick(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(deadline):
		t.Fatalf("no bind_pick handler ended within %v", deadline)
	}
}

// wantNoHello proves that a pick that has ended sent no hello and wrote nothing
// that a hello shows. The synchronous sendHello sends the content of the file now,
// so a changed file gives a line before the sentinel, whichever of it and the
// handler's own SendHello runs last.
func (h *testDaemon) wantNoHello(t *testing.T, f *fakeHost) {
	t.Helper()
	h.sendHello(f.l)
	h.wantNoLines(t, f)
}

// pairingPath returns the pairing file of the current root.
func pairingPath(t *testing.T) string {
	t.Helper()
	p, err := paths.PairingPath()
	if err != nil {
		t.Fatalf("pairing path: %v", err)
	}
	return p
}

// wantPickHello reads the hello of a good pick and checks its record fields.
func (f *fakeHost) wantPickHello(t *testing.T, label, dir string) proto.Envelope {
	t.Helper()
	e := f.nextHello(t, "the hello of the pick")
	wantPairing(t, e, string(pairedText(label, true)), string(pairedText(dir, true)), true)
	return e
}

// TestBindPickWritesRecordAndHello is AC 2 of issue 128.
func TestBindPickWritesRecordAndHello(t *testing.T) {
	opts, _ := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	f.pick(t, "b1", "Profile 1", "Work-2")
	wantProfiles(t, f.wantPickHello(t, "Work-2", "Profile 1"), twoList)
	h.wantRecords(t, pickRecord)
	wantMode(t, pairingPath(t), 0o600)
}

// TestBindPickUnknownDirectoryWritesNothing is AC 3 of issue 128.
func TestBindPickUnknownDirectoryWritesNothing(t *testing.T) {
	opts, done := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	f.pick(t, "b1", "Profile 9", "Work-2")
	waitPick(t, done)
	if !fileGone(t, pairingPath(t)) {
		t.Error("the pick wrote a pairing file")
	}
	h.wantNoHello(t, f)
}

// TestBindPickSameRecordWritesNothing is AC 4 of issue 128: the same directory and
// label are no change, so the file is not replaced and no hello goes out.
func TestBindPickSameRecordWritesNothing(t *testing.T) {
	opts, done := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	h.pair(t, "b1", "Work-2", "Profile 1")
	h.sendHello(f.l)
	f.wantPickHello(t, "Work-2", "Profile 1")

	path := pairingPath(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	f.pick(t, "b1", "Profile 1", "Work-2")
	waitPick(t, done)
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Errorf("file changed:\n%s", after)
	}
	if !os.SameFile(beforeInfo, afterInfo) { // A rename gives a new file.
		t.Error("file was replaced")
	}
	h.wantNoHello(t, f)
}

// TestBindPickRelabel: a new label for the same pair is a change.
func TestBindPickRelabel(t *testing.T) {
	opts, _ := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	h.pair(t, "b1", "Work", "Profile 1")
	h.sendHello(f.l)
	f.wantPickHello(t, "Work", "Profile 1")
	f.pick(t, "b1", "Profile 1", "Work-2")
	f.wantPickHello(t, "Work-2", "Profile 1")
	h.wantRecords(t, pickRecord)
}

// TestBindPickNewDirectory: a pick of another directory moves the browser.
func TestBindPickNewDirectory(t *testing.T) {
	opts, _ := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	h.pair(t, "b1", "Home", "Default")
	h.sendHello(f.l)
	f.wantPickHello(t, "Home", "Default")
	f.pick(t, "b1", "Profile 1", "Home")
	f.wantPickHello(t, "Home", "Profile 1")
	h.wantRecords(t, pairing.Record{BrowserID: "b1", Label: "Home", ProfileDirectory: "Profile 1"})
}

// TestBindPickLabelLength: the label is a JSON string of 1 to 40 code points.
func TestBindPickLabelLength(t *testing.T) {
	families := strings.Repeat(family, 8) // 40 code points.
	for _, tt := range []struct {
		name  string
		label json.RawMessage
	}{
		{"empty", pairedText("", true)},
		{"41 ASCII", pairedText(strings.Repeat("a", 41), true)},
		{"41 code points", pairedText(families+"a", true)},
		{"a number", json.RawMessage("7")},
		{"null", json.RawMessage("null")},
		{"absent", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts, done := pickOpts(t, twoProfiles)
			h := startDaemon(t, opts)
			f := h.connect(t, "b1")
			f.pickRaw(t, "b1", pairedText("Profile 1", true), tt.label)
			waitPick(t, done)
			if !fileGone(t, pairingPath(t)) {
				t.Error("the pick wrote a pairing file")
			}
			h.wantNoHello(t, f)
		})
	}
	for _, tt := range []struct{ name, label string }{
		{"one", "x"},
		{"40 ASCII", strings.Repeat("a", 40)},
		{"40 code points", families},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts, _ := pickOpts(t, twoProfiles)
			h := startDaemon(t, opts)
			f := h.connect(t, "b1")
			f.pick(t, "b1", "Profile 1", tt.label)
			f.wantPickHello(t, tt.label, "Profile 1")
			h.wantRecords(t, pairing.Record{BrowserID: "b1", Label: tt.label, ProfileDirectory: "Profile 1"})
		})
	}
}

// TestBindPickWrongBrowserWritesNothing: a link that knows its browser takes a pick
// of that browser only, and an empty browser_id is never a pick.
func TestBindPickWrongBrowserWritesNothing(t *testing.T) {
	for _, tt := range []struct{ name, id string }{
		{"another browser", "b2"},
		{"no browser_id", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts, done := pickOpts(t, twoProfiles)
			h := startDaemon(t, opts)
			f := h.connect(t, "b1")
			f.pick(t, tt.id, "Profile 1", "Work-2")
			waitPick(t, done)
			if !fileGone(t, pairingPath(t)) {
				t.Error("the pick wrote a pairing file")
			}
			h.wantNoHello(t, f)
		})
	}
}

// TestBindPickBeforeBrowserKnown: one host link carries one browser, so a link that
// does not know its browser yet takes the browser_id of the pick.
func TestBindPickBeforeBrowserKnown(t *testing.T) {
	opts, done := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
	f.nextStatus(t) // Not answered, so the link has no browser_id.
	f.pick(t, "b1", "Profile 1", "Work-2")
	waitPick(t, done)
	h.wantRecords(t, pickRecord)
}

// TestBindPickDropLogsNoValue: each dropped pick logs one line, and the line holds
// no value of the event, because a label is text that the person typed. An empty
// browser_id on a link that does not know its browser is also dropped.
func TestBindPickDropLogsNoValue(t *testing.T) {
	const secret, dir = "Secret-Label", "Secret-Dir"
	for _, tt := range []struct {
		name, id, dir, label string
		known                bool // The link knows b1.
	}{
		{"unknown directory", "b1", dir, secret, true},
		{"label too long", "b1", "Profile 1", strings.Repeat(secret, 4), true},
		{"another browser", "b2", "Profile 1", secret, true},
		{"no browser_id on a link with no browser", "", "Profile 1", secret, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts, done := pickOpts(t, twoProfiles)
			h := startDaemon(t, opts)
			var f *fakeHost
			if tt.known {
				f = h.connect(t, "b1")
			} else {
				f = h.dial(t)
				f.hello(t, proto.ProtocolVersion)
				f.nextHello(t, "the daemon hello")
				f.nextStatus(t) // Not answered, so the link has no browser_id.
			}
			f.pick(t, tt.id, tt.dir, tt.label)
			waitPick(t, done)
			if !fileGone(t, pairingPath(t)) {
				t.Error("the pick wrote a pairing file")
			}
			h.stop() // Flushes the log writer.
			text := h.stderr.String()
			if n := strings.Count(text, "bind_pick dropped"); n != 1 {
				t.Errorf("%d drop lines, want 1: %q", n, text)
			}
			if strings.Contains(text, "Secret") {
				t.Errorf("the log holds a value of the event: %q", text)
			}
		})
	}
}

// TestBindPickNoLocalStateWritesNothing: with no profile list, every pick drops.
func TestBindPickNoLocalStateWritesNothing(t *testing.T) {
	opts, done := pickOpts(t, "")
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	f.pick(t, "b1", "Profile 1", "Work-2")
	waitPick(t, done)
	if !fileGone(t, pairingPath(t)) {
		t.Error("the pick wrote a pairing file")
	}
	h.wantNoHello(t, f)
}

// TestBindPickWriteFailure: a corrupt file stays as it is, no hello goes out, and
// stderr names the failure of the pick.
func TestBindPickWriteFailure(t *testing.T) {
	opts, done := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	corruptPairing(t)
	f.pick(t, "b1", "Profile 1", "Work-2")
	waitPick(t, done)
	if got, err := os.ReadFile(pairingPath(t)); err != nil || string(got) != "not json" {
		t.Errorf("pairing file %q, %v", got, err)
	}
	h.wantNoHello(t, f)
	h.stop() // Flushes the log writer.
	if text := h.stderr.String(); !strings.Contains(text, "bind_pick: pairing file:") {
		t.Errorf("stderr = %q", text)
	}
}

// TestBindPickTwoDaemonsOneRecord: the host sends the pick to every daemon, and
// the two writes give one record. The daemons share one store, as in
// TestBindTwoDaemonsOneRecord, and both roots hold the same Local State.
func TestBindPickTwoDaemonsOneRecord(t *testing.T) {
	opts1, _ := pickOpts(t, twoProfiles)
	first := startDaemon(t, opts1)
	f1 := first.connect(t, "b1")
	opts2, _ := pickOpts(t, twoProfiles)
	opts2.store = first.store
	second := startDaemon(t, opts2)
	f2 := second.connect(t, "b1")

	f1.pick(t, "b1", "Profile 1", "Work-2")
	f2.pick(t, "b1", "Profile 1", "Work-2")
	f1.wantPickHello(t, "Work-2", "Profile 1")
	f2.wantPickHello(t, "Work-2", "Profile 1")
	first.wantRecords(t, pickRecord)
}

// TestBindPickClearsDecline: a pick counts as the confirm, so it ends a decline of
// that browser for this daemon. A dropped pick keeps it.
func TestBindPickClearsDecline(t *testing.T) {
	opts, done := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")
	h.mu.Lock()
	h.declined["b1"] = "Profile 1"
	h.mu.Unlock()
	declined := func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		_, ok := h.declined["b1"]
		return ok
	}

	f.pick(t, "b1", "Profile 9", "Work-2")
	waitPick(t, done)
	if !declined() {
		t.Error("a dropped pick ended the decline")
	}

	f.pick(t, "b1", "Profile 1", "Work-2")
	f.wantPickHello(t, "Work-2", "Profile 1")
	if declined() {
		t.Error("the pick kept the decline")
	}
	if got := h.view().choice; got != "" {
		t.Errorf("choice %q, want none", got)
	}
}

// TestBindPickOffReadLoop: the handler waits for the pairing lock off the read
// loop, so the link still reads while the lock is held.
func TestBindPickOffReadLoop(t *testing.T) {
	opts, _ := pickOpts(t, twoProfiles)
	h := startDaemon(t, opts)
	f := h.connect(t, "b1")

	path, err := paths.PairingLockPath()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}

	f.pick(t, "b1", "Profile 1", "Work-2")
	f.extHello(t, "b1", proto.ProtocolVersion)
	f.answerStatus(t, "b1") // The read loop moved on past the pick.
	h.wantRecords(t)
	lock.Close()

	f.wantPickHello(t, "Work-2", "Profile 1")
	h.wantRecords(t, pickRecord)
}
