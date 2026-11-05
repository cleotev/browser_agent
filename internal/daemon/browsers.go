package daemon

import (
	"errors"
	"io"
	"net"
	"slices"

	"github.com/cleotev/browser_agent/internal/transport"
)

// link is one host connection.
type link struct {
	conn transport.Link
	seq  uint64
}

// addLink joins conn to the table and starts its loops. During exit it closes
// conn. The goroutines start under the lock, so exit sees either no link or a
// link whose read loop runs.
func (d *Daemon) addLink(conn transport.Link) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closing {
		conn.Close()
		return
	}
	d.seq++
	l := &link{conn: conn, seq: d.seq}
	d.links = append(d.links, l)
	d.wg.Go(func() { d.readLoop(l) })
}

// readLoop reads until the link ends.
func (d *Daemon) readLoop(l *link) {
	defer d.closeLink(l)
	for {
		if _, err := l.conn.Read(); err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				d.logf("link %d: read: %v", l.seq, err)
			}
			return
		}
	}
}

// closeLink removes l from the table. It runs only on the read goroutine.
func (d *Daemon) closeLink(l *link) {
	l.conn.Close()
	d.mu.Lock()
	defer d.mu.Unlock()
	if i := slices.Index(d.links, l); i >= 0 {
		d.links = slices.Delete(d.links, i, i+1)
	}
}
