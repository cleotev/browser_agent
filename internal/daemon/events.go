package daemon

import (
	"sync"

	"github.com/cleotev/browser_agent/internal/proto"
)

// eventQueue holds the events for the next tool call. Its lock also guards the
// blocked set of each link. The queue has no bound: the next call that is not
// cancelled empties the queue. A debugger_detached and a group_lost come from user
// actions. A captcha_detected and a download_pending come from a page, so the
// extension sets how many of them come between two calls. A blocked tab stays
// until a call on its link names it, a group_lost names it, or the link ends. It is
// safe for concurrent use.
type eventQueue struct {
	mu    sync.Mutex
	items []proto.Envelope
}

// push adds e to the end of the queue and applies it to the blocked set of l. One
// lock covers both, so a call cannot see the event and not its effect. A
// debugger_detached blocks its tabs. A group_lost frees them: they left the agent
// set, so a later call on one must reach the extension and get unknown_tab, also
// after an earlier detach (spec 17.3, Events, item 3). An event with one tab_id
// (captcha_detected, user_done, download_pending, download_done) has no tab_ids, so
// it goes in the queue and changes no blocked set.
func (q *eventQueue) push(l *link, e proto.Envelope) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = append(q.items, e)
	if l.blocked == nil {
		l.blocked = make(map[int]struct{})
	}
	for _, tab := range e.TabIDs {
		switch e.Name {
		case proto.EventDebuggerDetached:
			l.blocked[tab] = struct{}{}
		case proto.EventGroupLost:
			delete(l.blocked, tab)
		}
	}
}

// Drain returns the events in arrival order and empties the queue. It returns nil
// if the queue is empty. The blocked sets stay, because a call on another tab
// carries the event and must not free the tab.
func (q *eventQueue) Drain() []proto.Envelope {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := q.items
	q.items = nil
	return items
}

// takeBlocked reports whether tab is in the blocked set of l, and removes it. So
// only the first call on a tab of l after a detach gets the error.
func (q *eventQueue) takeBlocked(l *link, tab int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, ok := l.blocked[tab]
	delete(l.blocked, tab)
	return ok
}

// dropBlocked ends the blocked set of l, for a link that closes. closeLink runs on
// the read goroutine, so no push from l comes after it and the set stays empty.
func (q *eventQueue) dropBlocked(l *link) {
	q.mu.Lock()
	defer q.mu.Unlock()
	l.blocked = nil
}

// detached returns the refusal of a call on a tab in the blocked set.
func detached() proto.Error {
	return proto.MustError(proto.CodeDebuggerDetached, "the debugger left this tab",
		"Ask the user whether to go on with this tab, then call the tool again.", proto.SourceBuiltin)
}
