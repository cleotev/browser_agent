package daemon

import (
	"strconv"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// missedPings is the count of pings in a row with no answer that marks a link
// asleep. A tick counts the ping before it, so the third tick sets the mark.
const missedPings = 2

// pingLoop calls pingTick each d.t.ping until l or d ends. The first ping goes out
// one period after accept.
func (d *Daemon) pingLoop(l *link) {
	ticker := time.NewTicker(d.t.ping)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			d.pingTick(l)
		case <-l.done:
			return
		case <-d.ctx.Done():
			return
		}
	}
}

// pingTick counts the last ping as missed if it has no answer, then sends the next.
// It never blocks: a full queue drops the ping, and the next tick counts it as
// missed, so a stopped host cannot hold this loop. Pings continue while a link is
// asleep, because only an answer clears the mark.
func (d *Daemon) pingTick(l *link) {
	d.mu.Lock()
	l.unanswered++
	if l.unanswered == missedPings+1 {
		d.broadcastLocked()
	}
	l.pingN++
	id := l.pingPrefix + strconv.FormatUint(l.pingN, 10)
	d.mu.Unlock()

	e, err := proto.NewControl(id, proto.ControlPing, nil)
	if err != nil {
		d.logf("link %d: ping: %v", l.seq, err)
		return
	}
	m, err := d.seal(e)
	if err != nil {
		d.logf("link %d: ping: %v", l.seq, err)
		return
	}
	l.tryEnqueue(m)
}

// onPingAnswer takes any response to a ping, also a late or failed one, because
// each proves that the path is alive. It clears the count and the mark. An inner
// request can run out while a link sleeps, and nothing else asks again, so an
// answer with the status still unknown starts one more. The count goes up here, so
// a second answer cannot start another. An answer also shows that the host reads
// again, so a hello that found the queue full goes out now, before the status, as
// in greet.
func (d *Daemon) onPingAnswer(l *link) {
	d.mu.Lock()
	if l.asleepLocked() {
		d.broadcastLocked()
	}
	l.unanswered = 0
	owed := l.helloOwed
	l.helloOwed = false
	ask := !l.statusDone && l.innerOpen == 0
	if ask {
		l.innerOpen++
	}
	d.mu.Unlock()
	if !owed && !ask {
		return
	}
	d.spawn(func() {
		if owed {
			d.sendHello(l)
		}
		if ask {
			d.runStatus(l)
		}
	})
}
