package host

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"

	"github.com/cleotev/browser_agent/internal/paths"
)

// watcher is a kqueue watch on one directory.
type watcher struct{ kq int }

// newWatcher turns the watch on for dir. A bind or a remove in dir posts
// NOTE_WRITE. EV_CLEAR makes each event mean "look again", and a change between
// this call and the first wait stays pending, so no change is lost. The
// directory fd stays open for the life of the process, because the watch ends
// when it closes.
func newWatcher(dir string) (watcher, error) {
	fd, err := retryEINTR(func() (int, error) {
		return unix.Open(dir, unix.O_EVTONLY|unix.O_CLOEXEC, 0)
	})
	if err != nil {
		return watcher{}, fmt.Errorf("host: open %s: %w", dir, err)
	}
	kq, err := unix.Kqueue()
	if err != nil {
		return watcher{}, fmt.Errorf("host: kqueue: %w", err)
	}
	unix.CloseOnExec(kq)
	change := []unix.Kevent_t{{
		Ident:  uint64(fd),
		Filter: unix.EVFILT_VNODE,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
		Fflags: unix.NOTE_WRITE,
	}}
	if _, err := retryEINTR(func() (int, error) { return unix.Kevent(kq, change, nil, nil) }); err != nil {
		return watcher{}, fmt.Errorf("host: watch %s: %w", dir, err)
	}
	return watcher{kq: kq}, nil
}

// wait blocks until the directory changes.
func (w watcher) wait() error {
	events := make([]unix.Kevent_t, 1)
	_, err := retryEINTR(func() (int, error) { return unix.Kevent(w.kq, nil, events, nil) })
	return err
}

// retryEINTR repeats call until it ends with a result other than EINTR.
func retryEINTR(call func() (int, error)) (int, error) {
	for {
		n, err := call()
		if !errors.Is(err, unix.EINTR) {
			return n, err
		}
	}
}

// follow scans the directory, then waits, and repeats. The first scan is after
// the watch is on, so a socket is seen by a scan or wakes a wait. It returns only
// on an error.
func (h *host) follow(w watcher) error {
	for {
		if err := h.scan(); err != nil {
			return err
		}
		if err := w.wait(); err != nil {
			return fmt.Errorf("host: watch: %w", err)
		}
	}
}

// scan starts a connect round for each socket name that has no entry in the
// table. Other files are ignored and never removed.
func (h *host) scan() error {
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		return fmt.Errorf("host: scan: %w", err)
	}
	for _, e := range entries {
		pid, ok := paths.SocketPID(e.Name())
		if !ok {
			continue
		}
		client := strconv.Itoa(pid)
		h.mu.Lock()
		if _, busy := h.socks[client]; !busy {
			h.socks[client] = nil
			go h.connect(socket{client: client, pid: pid, path: filepath.Join(h.dir, e.Name())})
		}
		h.mu.Unlock()
	}
	return nil
}
