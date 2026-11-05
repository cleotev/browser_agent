package daemon

import (
	"sync"

	"github.com/cleotev/browser_agent/internal/proto"
)

// eventQueue holds the events for the next tool call. It has no bound: events
// come from user actions, and each call empties it. It is safe for concurrent
// use.
type eventQueue struct {
	mu    sync.Mutex
	items []proto.Envelope
}

// push adds e to the end of the queue.
func (q *eventQueue) push(e proto.Envelope) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = append(q.items, e)
}

// Drain returns the events in arrival order and empties the queue. It returns nil
// if the queue is empty.
func (q *eventQueue) Drain() []proto.Envelope {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := q.items
	q.items = nil
	return items
}
