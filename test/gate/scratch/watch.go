//go:build lbatest

package scratch

import (
	"fmt"
	"os"
	"slices"
	"time"
)

const watchPoll = 500 * time.Millisecond

// Watch stops the records of owner once owner is gone. It uses the owner start time
// in each record, so a dead owner, or a pid that a new process reuses, fires it even
// if that came before this watcher started. It stops each such record once, settled,
// and a stop can leave one: a live pid that no lock names, or a pid that outlived
// SIGKILL. It ends when no record of a live owner remains or the home is gone, so
// such a record keeps no watcher running. The next prepare moves it aside. It runs
// apart from the verb that started it, because that verb has usually exited.
func (h *Harness) Watch(owner int) error {
	gone := func(r Record) bool { return r.Owner == owner && h.ownerDead(r) }
	waiting := func(r Record) bool { return r.Owner == owner && !h.ownerDead(r) }
	var tried []Record
	untried := func(r Record) bool { return gone(r) && !slices.ContainsFunc(tried, r.Same) }
	for {
		list, err := ReadRecords(h.L)
		if err != nil {
			h.watchLog("stop watching: %v", err)
			return err
		}
		if hasRecord(list, untried) {
			h.watchLog("owner %d is gone, stopping its records", owner)
			for _, r := range list {
				if gone(r) {
					tried = append(tried, r)
				}
			}
			if err := h.stopSettled(gone); err != nil {
				h.watchLog("stop: %v", err)
			}
			continue
		}
		if !hasRecord(list, waiting) {
			return nil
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
