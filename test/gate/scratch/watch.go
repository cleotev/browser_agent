//go:build lbatest

package scratch

import (
	"fmt"
	"os"
	"time"
)

const watchPoll = 500 * time.Millisecond

// Watch stops the records of owner once owner is gone. It takes the start time of
// owner first, so a dead owner, or a pid that a new process reuses, fires it. It
// also ends when no record of owner remains or the home is gone. It runs apart from
// the verb that started it, because that verb has usually exited.
func (h *Harness) Watch(owner int) error {
	ownerStarted, alive := h.Procs.Info(owner)
	own := func(r Record) bool { return r.Owner == owner }
	for {
		list, err := ReadRecords(h.L)
		if err != nil {
			h.watchLog("stop watching: %v", err)
			return err
		}
		if !hasRecord(list, own) {
			return nil
		}
		if alive {
			started, live := h.Procs.Info(owner)
			alive = live && started == ownerStarted
		}
		if !alive {
			h.watchLog("owner %d is gone, stopping its records", owner)
			if _, err := h.stopRecords(own); err != nil {
				h.watchLog("stop: %v", err)
			}
		}
		h.Clock.Sleep(watchPoll)
	}
}

func hasRecord(list []Record, match func(Record) bool) bool {
	for _, r := range list {
		if match(r) {
			return true
		}
	}
	return false
}

// watchLog appends one line to the watcher log. It makes no folder, so it cannot
// rebuild a removed home, and a failed write is dropped.
func (h *Harness) watchLog(format string, args ...any) {
	f, err := os.OpenFile(h.L.WatchLog(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid %d: %s\n", h.Clock.Now().UTC().Format(time.RFC3339),
		os.Getpid(), fmt.Sprintf(format, args...))
}
