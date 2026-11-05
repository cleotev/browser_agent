package daemon

import (
	"sync"

	"github.com/cleotev/browser_agent/internal/proto"
)

// eventQueue holds the events for the next tool call and the tabs that a detach
// blocked. It has no bound: events come from user actions, and the next call that
// is not cancelled empties the queue. A blocked tab stays until a call names it. It
// is safe for concurrent use.
type eventQueue struct {
	mu      sync.Mutex
	items   []proto.Envelope
	blocked map[int]struct{} // Tabs of a detach that no call has used yet.
}

// push adds e to the end of the queue, and its tabs to the blocked set. One lock
// covers both, so a call cannot see the event and not the block.
func (q *eventQueue) push(e proto.Envelope) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = append(q.items, e)
	if q.blocked == nil {
		q.blocked = make(map[int]struct{})
	}
	for _, tab := range e.TabIDs {
		q.blocked[tab] = struct{}{}
	}
}

// Drain returns the events in arrival order and empties the queue. It returns nil
// if the queue is empty. The blocked set stays, because a call on another tab
// carries the event and must not free the tab.
func (q *eventQueue) Drain() []proto.Envelope {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := q.items
	q.items = nil
	return items
}

// takeBlocked reports whether tab is in the blocked set, and removes it. So only
// the first call on a tab after a detach gets the error.
func (q *eventQueue) takeBlocked(tab int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, ok := q.blocked[tab]
	delete(q.blocked, tab)
	return ok
}

// detached returns the refusal of a call on a tab in the blocked set.
func detached() proto.Error {
	return proto.MustError(proto.CodeDebuggerDetached, "the debugger left this tab",
		"Ask the user whether to go on with this tab, then call the tool again.", proto.SourceBuiltin)
}
