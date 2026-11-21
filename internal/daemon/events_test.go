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
	l := &link{}
	q.push(l, detachEvent(12, 13))
	for _, tab := range []int{12, 13} {
		if !q.takeBlocked(l, tab) {
			t.Errorf("tab %d is not blocked", tab)
		}
	}
	if q.takeBlocked(l, 14) {
		t.Error("tab 14 is blocked, and no event named it")
	}
}

// groupLostEvent returns a group_lost event of client for tabs.
func groupLostEvent(client string, tabs ...int) proto.Envelope {
	return proto.Envelope{V: proto.ProtocolVersion, Type: proto.TypeEvent, Name: proto.EventGroupLost, Client: client, TabIDs: tabs}
}

// TestPushGroupLostDoesNotBlock is spec 17.3 (Events, item 3): the tabs of a
// group_lost do not block later calls.
func TestPushGroupLostDoesNotBlock(t *testing.T) {
	var q eventQueue
	l := &link{}
	q.push(l, groupLostEvent("4242", 12, 13))
	for _, tab := range []int{12, 13} {
		if q.takeBlocked(l, tab) {
			t.Errorf("tab %d is blocked", tab)
		}
	}
	if got := q.Drain(); len(got) != 1 || !slices.Equal(got[0].TabIDs, []int{12, 13}) {
		t.Errorf("drained %+v, want the event", got)
	}
}

// A group_lost frees a tab that an earlier detach blocked, so the next call on it
// reaches the extension and gets unknown_tab, not debugger_detached (spec 17.3,
// Events, item 3).
func TestPushGroupLostFreesDetachedTab(t *testing.T) {
	var q eventQueue
	l := &link{}
	q.push(l, detachEvent(12))
	q.push(l, groupLostEvent("4242", 12))
	if q.takeBlocked(l, 12) {
		t.Error("tab 12 is still blocked after group_lost")
	}
	if got := q.Drain(); len(got) != 2 {
		t.Errorf("drained %+v, want both events", got)
	}
}

// Both events go in one queue, so they keep their order of arrival.
func TestPushKeepsOrderOfEvents(t *testing.T) {
	var q eventQueue
	l := &link{}
	q.push(l, detachEvent(12))
	q.push(l, groupLostEvent("4242", 13))
	got := q.Drain()
	if len(got) != 2 || got[0].Name != proto.EventDebuggerDetached || got[1].Name != proto.EventGroupLost {
		t.Errorf("drained %+v", got)
	}
	if !q.takeBlocked(l, 12) || q.takeBlocked(l, 13) {
		t.Error("the block is not on the detached tab only")
	}
}

func TestPushWithNoTabsBlocksNothing(t *testing.T) {
	var q eventQueue
	l := &link{}
	q.push(l, proto.Envelope{Type: proto.TypeEvent, Name: proto.EventDebuggerDetached})
	if q.takeBlocked(l, 0) {
		t.Error("tab 0 is blocked by an event with no tabs")
	}
	if got := q.Drain(); len(got) != 1 {
		t.Errorf("drained %d events, want 1", len(got))
	}
}

func TestTakeBlockedOneShot(t *testing.T) {
	var q eventQueue
	l := &link{}
	if q.takeBlocked(l, 12) {
		t.Fatal("an empty set reports a blocked tab")
	}
	q.push(l, detachEvent(12))
	if !q.takeBlocked(l, 12) {
		t.Fatal("first take: tab is not blocked")
	}
	if q.takeBlocked(l, 12) {
		t.Error("second take: tab is still blocked")
	}
	q.push(l, detachEvent(12))
	if !q.takeBlocked(l, 12) {
		t.Error("a new event does not block the tab again")
	}
}

func TestDrainKeepsBlocked(t *testing.T) {
	var q eventQueue
	l := &link{}
	q.push(l, detachEvent(12))
	if got := q.Drain(); len(got) != 1 {
		t.Fatalf("drained %d events, want 1", len(got))
	}
	if !q.takeBlocked(l, 12) {
		t.Error("Drain removed the block")
	}
}

func TestBlockedPerLink(t *testing.T) {
	var q eventQueue
	a, b := &link{}, &link{}
	q.push(a, detachEvent(12))
	q.push(b, detachEvent(12))
	if !q.takeBlocked(b, 12) {
		t.Fatal("tab 12 is not blocked on b")
	}
	if !q.takeBlocked(a, 12) {
		t.Error("a take on b removed the block on a")
	}
	if q.takeBlocked(&link{}, 12) {
		t.Error("a link with no block reports a blocked tab")
	}
}

func TestEventQueueConcurrent(t *testing.T) {
	const tabs = 200
	var q eventQueue
	l := &link{}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var drained, taken []int
	for tab := range tabs {
		wg.Go(func() { q.push(l, detachEvent(tab)) })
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
		if q.takeBlocked(l, tab) {
			taken = append(taken, tab)
		}
	}
	slices.Sort(drained)
	if !slices.Equal(drained, taken) || len(taken) != tabs {
		t.Errorf("drained %d tabs, took %d, want %d of each", len(drained), len(taken), tabs)
	}
}
