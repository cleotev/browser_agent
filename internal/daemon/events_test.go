package daemon

import (
	"slices"
	"sync"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
)

// detachEvent returns a debugger_detached event for tabs.
func detachEvent(tabs ...int) proto.Envelope {
	return proto.Envelope{
		V:      proto.ProtocolVersion,
		Type:   proto.TypeEvent,
		Name:   proto.EventDebuggerDetached,
		TabIDs: tabs,
		Reason: proto.ReasonCanceledByUser,
	}
}

func TestPushAddsBlocked(t *testing.T) {
	var q eventQueue
	q.push(detachEvent(12, 13))
	for _, tab := range []int{12, 13} {
		if !q.takeBlocked(tab) {
			t.Errorf("tab %d is not blocked", tab)
		}
	}
	if q.takeBlocked(14) {
		t.Error("tab 14 is blocked, and no event named it")
	}
}

func TestPushWithNoTabsBlocksNothing(t *testing.T) {
	var q eventQueue
	q.push(proto.Envelope{Type: proto.TypeEvent, Name: proto.EventGroupLost})
	if q.takeBlocked(0) {
		t.Error("tab 0 is blocked by an event with no tabs")
	}
	if got := q.Drain(); len(got) != 1 {
		t.Errorf("drained %d events, want 1", len(got))
	}
}

func TestTakeBlockedOneShot(t *testing.T) {
	var q eventQueue
	if q.takeBlocked(12) {
		t.Fatal("an empty set reports a blocked tab")
	}
	q.push(detachEvent(12))
	if !q.takeBlocked(12) {
		t.Fatal("first take: tab is not blocked")
	}
	if q.takeBlocked(12) {
		t.Error("second take: tab is still blocked")
	}
	q.push(detachEvent(12))
	if !q.takeBlocked(12) {
		t.Error("a new event does not block the tab again")
	}
}

func TestDrainKeepsBlocked(t *testing.T) {
	var q eventQueue
	q.push(detachEvent(12))
	if got := q.Drain(); len(got) != 1 {
		t.Fatalf("drained %d events, want 1", len(got))
	}
	if !q.takeBlocked(12) {
		t.Error("Drain removed the block")
	}
}

func TestEventQueueConcurrent(t *testing.T) {
	const tabs = 200
	var q eventQueue
	var wg sync.WaitGroup
	var mu sync.Mutex
	var drained, taken []int
	for tab := range tabs {
		wg.Go(func() { q.push(detachEvent(tab)) })
		wg.Go(func() {
			for _, e := range q.Drain() {
				mu.Lock()
				drained = append(drained, e.TabIDs...)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	for _, e := range q.Drain() {
		drained = append(drained, e.TabIDs...)
	}
	for tab := range tabs {
		if q.takeBlocked(tab) {
			taken = append(taken, tab)
		}
	}
	slices.Sort(drained)
	if !slices.Equal(drained, taken) || len(taken) != tabs {
		t.Errorf("drained %d tabs, took %d, want %d of each", len(drained), len(taken), tabs)
	}
}
