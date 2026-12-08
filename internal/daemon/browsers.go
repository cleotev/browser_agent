package daemon

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/transport"
)

// linkQueue is the number of messages that can wait for one link. A stopped host
// fills it, and a call then waits at its ctx, so nothing else holds.
const linkQueue = 64

// link is one host connection. seq, pingPrefix, queue, and done do not change
// after addLink.
type link struct {
	conn       transport.Link
	seq        uint64 // Newer links have larger values.
	pingPrefix string
	queue      chan sealed   // Only writeLoop reads it.
	done       chan struct{} // Closed once by closeLink.

	// helloMu guards lastHello. It may take Daemon.mu, never the reverse.
	helloMu   sync.Mutex
	lastHello string // The sealed bytes of the last hello sent. "" before the first.

	// Guarded by eventQueue.mu, so a call cannot see the event and not the block.
	// That lock may be taken under Daemon.mu, and it takes no other lock.
	blocked map[int]struct{} // Tabs of a detach that no call has used yet.

	// Guarded by Daemon.mu.
	hostHello     bool
	helloOwed     bool   // A hello found the queue full. The next ping answer sends it.
	browserID     string // "" until a hello or a status gives it.
	name          string
	os            string
	chromeVersion string
	extVersion    string
	hostVersion   string // The lba_version of the host hello. "" with none (E9).
	statusDone    bool   // browser_status was answered.
	innerOpen     int    // Inner requests in progress.
	mismatch      *proto.Error
	unanswered    int // Ticks since the last ping answer.
	pingN         uint64
	pending       map[string]pendingReq // By request id. nil after close.
}

// Browser is one connected browser. The pairing fields are "" and Paired is false
// for an unpaired browser. Name, OS, and ChromeVersion are "" until
// browser_status is answered.
type Browser struct {
	ID               string
	Name             string
	OS               string
	ChromeVersion    string
	ExtensionVersion string
	HostVersion      string
	Label            string
	ProfileDirectory string
	Paired           bool
	Asleep           bool
}

// addLink joins conn to the table and starts its loops, so a call that starts
// after this sees a pending link. During exit it closes conn. The goroutines
// start under the lock, so exit sees either no link or a link whose read loop
// runs.
func (d *Daemon) addLink(conn transport.Link) {
	d.mu.Lock()
	if d.closing {
		d.mu.Unlock()
		conn.Close()
		return
	}
	d.seq++
	l := &link{
		conn:       conn,
		seq:        d.seq,
		pingPrefix: "ping-" + strconv.FormatUint(d.seq, 10) + "-",
		queue:      make(chan sealed, linkQueue),
		done:       make(chan struct{}),
		pending:    make(map[string]pendingReq),
	}
	d.links = append(d.links, l)
	d.broadcastLocked()
	d.wg.Go(func() { d.writeLoop(l) })
	d.wg.Go(func() { d.readLoop(l) })
	d.wg.Go(func() { d.pingLoop(l) })
	d.mu.Unlock()
}

// closeLink ends l. It runs only on the read goroutine, so it runs once. The table
// changes before any waiter wakes, so a client that gets no_browser and calls at
// once also gets no_browser. A prompt wait whose response came on l ends with
// no_browser that names the browser of l, whatever other links are open (ruling R15;
// spec 17.4, The wait, item 7), unlike a bind: the extension drops such a prompt at
// a port loss and sends no event.
func (d *Daemon) closeLink(l *link) {
	l.conn.Close() // Unblocks a stuck Write.

	d.mu.Lock()
	if i := slices.Index(d.links, l); i >= 0 {
		d.links = slices.Delete(d.links, i, i+1)
	}
	waiting := l.pending
	l.pending = nil
	d.events.dropBlocked(l) // A call that chose l and has not read the set gets no_browser.
	var bind *BindWait
	if !d.idOpenLocked(l.browserID) { // Else another link can still answer.
		bind = d.binds[l.browserID]
		delete(d.binds, l.browserID)
	}
	gone := d.noBrowserLocked()
	d.endPromptsLocked(l, gone)
	d.broadcastLocked()
	d.mu.Unlock()

	close(l.done)
	for _, p := range waiting {
		p.ch <- outcome{end: closed}
	}
	if bind != nil {
		bind.finish(BindResult{Err: &gone})
	}
}

// writeLoop writes the queue to the link. On a write error it closes the link, and
// the read loop then runs closeLink.
func (d *Daemon) writeLoop(l *link) {
	for {
		select {
		case <-l.done:
			return
		case m := <-l.queue:
			if err := l.conn.Write(m.raw); err != nil {
				d.logf("link %d: write: %v", l.seq, err)
				l.conn.Close()
				return
			}
		}
	}
}

// enqueue adds m to the queue of l. It blocks while the queue is full. It reports
// whether m went in: false if the link ends or ctx ends first.
func (l *link) enqueue(ctx context.Context, m sealed) bool {
	select {
	case l.queue <- m:
		return true
	case <-l.done:
		return false
	case <-ctx.Done():
		return false
	}
}

// tryEnqueue adds m if the queue has room, and reports whether it did.
func (l *link) tryEnqueue(m sealed) bool {
	select {
	case l.queue <- m:
		return true
	default:
		return false
	}
}

// pendingLocked reports whether a call should wait for l: the browser or its
// status is still unknown. An asleep link with a known browser does not wait,
// because its status answer is unlikely to come in time and the call can refuse at
// once.
func (l *link) pendingLocked() bool {
	return l.browserID == "" || (!l.statusDone && !l.asleepLocked())
}

// asleepLocked reports whether l has the asleep mark. The ping of the tick that
// counts is still open, so the mark comes one tick after the last miss.
func (l *link) asleepLocked() bool { return l.unanswered > missedPings }

// browserLocked returns the table fields of l, with no pairing fields.
func (l *link) browserLocked() Browser {
	return Browser{
		ID:               l.browserID,
		Name:             l.name,
		OS:               l.os,
		ChromeVersion:    l.chromeVersion,
		ExtensionVersion: l.extVersion,
		HostVersion:      l.hostVersion,
		Asleep:           l.asleepLocked(),
	}
}

// connectedLocked returns the newest link of each known browser_id, oldest first.
// Two links can carry one browser for a moment after a worker restart.
func (d *Daemon) connectedLocked() []*link {
	seen := make(map[string]bool, len(d.links))
	var out []*link
	for _, l := range slices.Backward(d.links) {
		if l.browserID != "" && !seen[l.browserID] {
			seen[l.browserID] = true
			out = append(out, l)
		}
	}
	slices.Reverse(out)
	return out
}

// idOpenLocked reports whether an open link carries browser id.
func (d *Daemon) idOpenLocked(id string) bool {
	return id != "" && slices.ContainsFunc(d.links, func(l *link) bool { return l.browserID == id })
}

// newestLink returns the newest open link of browser id. It returns the
// no_browser refusal if there is none, and the mismatch of a marked link, because
// the other side cannot read a message from this build.
func (d *Daemon) newestLink(id string) (*link, *proto.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, l := range slices.Backward(d.links) {
		if id != "" && l.browserID == id {
			if l.mismatch != nil {
				return nil, new(*l.mismatch)
			}
			return l, nil
		}
	}
	return nil, new(d.noBrowserLocked())
}

// broadcastLocked wakes every holder of the channel from Changed.
func (d *Daemon) broadcastLocked() {
	close(d.changed)
	d.changed = make(chan struct{})
}

// Browsers returns the connected browsers, oldest link first. It reads the pairing
// file outside the lock.
func (d *Daemon) Browsers() []Browser {
	d.mu.Lock()
	connected := d.connectedLocked()
	list := make([]Browser, 0, len(connected))
	for _, l := range connected {
		list = append(list, l.browserLocked())
	}
	d.mu.Unlock()
	for i := range list {
		d.addPairing(&list[i])
	}
	return list
}

// browserOf returns the browser of l as it is now, with its pairing fields.
func (d *Daemon) browserOf(l *link) *Browser {
	d.mu.Lock()
	b := l.browserLocked()
	d.mu.Unlock()
	d.addPairing(&b)
	return &b
}

// addPairing fills the pairing fields of b.
func (d *Daemon) addPairing(b *Browser) {
	if b.ID == "" {
		return
	}
	if r, ok := d.byBrowserID(b.ID); ok {
		b.Label, b.ProfileDirectory, b.Paired = r.Label, r.ProfileDirectory, true
	}
}

// Changed returns a channel that closes at the next table change. Take the channel
// first, then read Browsers, so that no change is lost.
func (d *Daemon) Changed() <-chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.changed
}

// SetChoice sets the profile directory that this daemon uses. "" means no choice.
func (d *Daemon) SetChoice(dir string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.setChoiceLocked(dir)
}

// setChoiceLocked is the one writer of the choice. An open run for another directory
// loses its setChoice, so its late confirm cannot move the calls off this newer
// choice (rule R1).
func (d *Daemon) setChoiceLocked(dir string) {
	d.choice = dir
	for _, run := range d.runs {
		if run.dir != dir {
			run.setChoice = false
		}
	}
	d.broadcastLocked()
}
