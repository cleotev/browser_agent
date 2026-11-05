package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
)

// records maps a directory to its browser_id, for the lookups of decide.
type records map[string]string

func (m records) byDir(dir string) (pairing.Record, bool) {
	id, ok := m[dir]
	return pairing.Record{BrowserID: id, Label: "L " + dir, ProfileDirectory: dir}, ok
}

func (m records) byID(id string) (pairing.Record, bool) {
	for dir, v := range m {
		if v == id {
			return m.byDir(dir)
		}
	}
	return pairing.Record{}, false
}

func TestDecideOrder(t *testing.T) {
	first := &link{}
	second := &link{}
	one := candidate{l: first, id: "b1"}
	two := candidate{l: second, id: "b2"}
	tired := candidate{l: first, id: "b1", asleep: true}
	off := proto.MustError(proto.CodeProtocolMismatch, "versions differ", "Rebuild.", proto.SourceBuiltin)
	both := records{"Work": "b1", "Home": "b2"}

	tests := []struct {
		name string
		v    view
		recs records
		code proto.ErrorCode // "" means the call goes to want.
		want *link
	}{
		{name: "empty table", code: proto.CodeNoBrowser},
		{name: "no choice, one link with no id, not asleep", code: proto.CodeNoBrowser},
		{name: "no choice, asleep link with no id", v: view{asleep: true}, code: proto.CodeExtensionAsleep},
		{name: "choice, asleep link with no id", v: view{choice: "Work", asleep: true}, recs: both, code: proto.CodeNoBrowser},
		{name: "one browser", v: view{connected: []candidate{one}}, want: first},
		{name: "one browser asleep", v: view{connected: []candidate{tired}, asleep: true}, code: proto.CodeExtensionAsleep},
		{name: "two browsers", v: view{connected: []candidate{one, two}}, code: proto.CodeAmbiguousBrowser},
		{name: "two browsers, one asleep", v: view{connected: []candidate{tired, two}, asleep: true}, code: proto.CodeAmbiguousBrowser},
		{name: "mismatch before everything", v: view{mismatch: &off, connected: []candidate{one}}, code: proto.CodeProtocolMismatch},
		{name: "mismatch before choice", v: view{mismatch: &off, choice: "Work", connected: []candidate{one}}, recs: both, code: proto.CodeProtocolMismatch},
		{name: "choice before count", v: view{choice: "Home", connected: []candidate{one, two}}, recs: both, want: second},
		{name: "choice with no record", v: view{choice: "Other", connected: []candidate{one}}, recs: both, code: proto.CodeNoBrowser},
		{name: "choice not connected", v: view{choice: "Home", connected: []candidate{one}}, recs: both, code: proto.CodeNoBrowser},
		{name: "chosen asleep", v: view{choice: "Work", connected: []candidate{tired, two}, asleep: true}, recs: both, code: proto.CodeExtensionAsleep},
		{name: "chosen awake, other asleep", v: view{choice: "Home", connected: []candidate{tired, two}, asleep: true}, recs: both, want: second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, refusal := decide(tt.v, tt.recs.byDir, tt.recs.byID, refusals{launch: true})
			if tt.code == "" {
				if refusal != nil || got != tt.want {
					t.Fatalf("got link %p, refusal %v; want link %p", got, refusal, tt.want)
				}
				return
			}
			if got != nil || refusal == nil || refusal.Code != tt.code {
				t.Fatalf("got link %p, refusal %v; want %s", got, refusal, tt.code)
			}
		})
	}
}

func TestRefusalText(t *testing.T) {
	work := pairing.Record{BrowserID: "b1", Label: "Work", ProfileDirectory: "Profile 1"}
	home := pairing.Record{BrowserID: "b2", Label: "Home", ProfileDirectory: "Default"}
	tests := []struct {
		name string
		err  func(refusals) proto.Error
		yes  string // The fix with launch on.
		no   string // The fix with launch off.
	}{
		{
			name: "no browser",
			err:  func(r refusals) proto.Error { return r.noBrowser("") },
			yes:  "Call browser_launch.",
			no:   "Ask the user to start Chrome.",
		},
		{
			name: "no browser with a choice",
			err:  func(r refusals) proto.Error { return r.noBrowser("test") },
			yes:  `Call browser_launch with profile "test".`,
			no:   `Ask the user to start Chrome with the profile "test".`,
		},
		{
			name: "ambiguous, all paired",
			err:  func(r refusals) proto.Error { return r.ambiguous([]pairing.Record{work, home}, 0) },
			yes:  "Call browser_launch with profile, or restart with --profile.",
			no:   "Ask the user to restart with --profile.",
		},
		{
			name: "ambiguous, one unpaired",
			err:  func(r refusals) proto.Error { return r.ambiguous([]pairing.Record{work}, 1) },
			yes:  "Call browser_launch with profile, or restart with --profile.",
			no:   "Ask the user to restart with --profile.",
		},
		{
			name: "ambiguous, two unpaired",
			err:  func(r refusals) proto.Error { return r.ambiguous(nil, 2) },
			yes:  "Close the windows of the other profile, then call browser_launch.",
			no:   "Ask the user to close the windows of the other profile, and to start Chrome in the profile to use if it is not open.",
		},
		{
			name: "ambiguous, one paired, two unpaired",
			err:  func(r refusals) proto.Error { return r.ambiguous([]pairing.Record{work}, 2) },
			yes:  "Close the windows of the other profile, then call browser_launch.",
			no:   "Ask the user to close the windows of the other profile, and to start Chrome in the profile to use if it is not open.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err(refusals{launch: true}).Fix; got != tt.yes {
				t.Errorf("fix with launch on: %q", got)
			}
			off := tt.err(refusals{})
			if off.Fix != tt.no {
				t.Errorf("fix with launch off: %q", off.Fix)
			}
			if text := off.Message + off.Fix; strings.Contains(text, "browser_launch") {
				t.Errorf("launch off names browser_launch: %q", text)
			}
			for _, launch := range []bool{true, false} {
				e := tt.err(refusals{launch: launch})
				for _, word := range []string{"pairing", ".json", "/"} {
					if strings.Contains(e.Message+e.Fix, word) {
						t.Errorf("the text holds %q: %q %q", word, e.Message, e.Fix)
					}
				}
			}
		})
	}
}

func TestAmbiguousMessageListsBrowsers(t *testing.T) {
	work := pairing.Record{BrowserID: "b1", Label: "Work", ProfileDirectory: "Profile 1"}
	got := refusals{}.ambiguous([]pairing.Record{work}, 2).Message
	for _, want := range []string{`"Work"`, `"Profile 1"`, "2 unpaired"} {
		if !strings.Contains(got, want) {
			t.Errorf("message %q does not hold %s", got, want)
		}
	}
}

// TestSettleEnds covers the two ends of settle that decide does not see.
func TestSettleEnds(t *testing.T) {
	long := timings{startWait: time.Hour, pendingWait: time.Hour}

	t.Run("a mismatch ends the wait", func(t *testing.T) {
		d := newDaemon(context.Background(), Config{}, long)
		t.Cleanup(d.cancel)
		off := proto.MustError(proto.CodeProtocolMismatch, "versions differ", "Rebuild.", proto.SourceBuiltin)
		d.links = []*link{{mismatch: &off}, {browserID: ""}}
		v, refusal := d.settle(t.Context())
		if refusal != nil || v.mismatch == nil || v.mismatch.Code != off.Code {
			t.Errorf("view %+v, refusal %v, want the mismatch and no refusal", v, refusal)
		}
	})

	t.Run("a cancelled call", func(t *testing.T) {
		d := newDaemon(context.Background(), Config{}, long)
		t.Cleanup(d.cancel)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, refusal := d.settle(ctx); refusal == nil || refusal.Message != callCancelled().Message {
			t.Errorf("refusal %v, want the cancelled call", refusal)
		}
	})
}
