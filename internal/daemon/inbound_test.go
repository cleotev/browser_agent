package daemon

import (
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
)

// inboundKept sends e to a daemon with no host and returns the queue and the
// number of log lines. Nothing reads the log channel of a bare daemon, so the
// count is exact.
func inboundKept(t *testing.T, e proto.Envelope) ([]proto.Envelope, int) {
	t.Helper()
	d := bareDaemon(t, Config{})
	d.inbound(&link{}, e)
	return d.events.Drain(), len(d.logs)
}

// The daemon keeps each of the four events with a client and a tab_id, also tab 0,
// and a download_done with each of its two answers.
func TestInboundKeepsTabEvents(t *testing.T) {
	var events []proto.Envelope
	for _, name := range tabEventNames {
		events = append(events, tabEvent(name, "4242", 12), tabEvent(name, "4242", 0))
	}
	allowed := tabEvent(proto.EventDownloadDone, "4242", 12)
	allowed.Answer = proto.AnswerAllowed
	for _, e := range append(events, allowed) {
		got, logs := inboundKept(t, e)
		if len(got) != 1 || got[0].Name != e.Name || got[0].TabID == nil || *got[0].TabID != *e.TabID || got[0].Answer != e.Answer {
			t.Errorf("%s tab %d: queue = %+v, want the event", e.Name, *e.TabID, got)
		}
		if logs != 0 {
			t.Errorf("%s: %d log lines, want none", e.Name, logs)
		}
	}
}

// The daemon drops an event that the MCP form cannot show: no client, no tab_id, a
// negative tab_id, or a download_done with another answer. It writes no log line.
func TestInboundDropsBadTabEvents(t *testing.T) {
	for name, e := range badTabEvents("4242") {
		got, logs := inboundKept(t, e)
		if len(got) != 0 {
			t.Errorf("%s: queue = %+v, want none", name, got)
		}
		if logs != 0 {
			t.Errorf("%s: %d log lines, want none", name, logs)
		}
	}
}
