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
	var tried []Record // One try for each: a record that a stop left must not repeat.
	untried := func(r Record) bool { return gone(r) && !slices.ContainsFunc(tried, r.same) }
	for {
		list, err := ReadRecords(h.l)
		if err != nil {
			h.watchLog("stop watching: %v", err)
			return err
		}
		if slices.ContainsFunc(list, untried) {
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
		if !slices.ContainsFunc(list, waiting) {
			return nil
		}
		h.clock.Sleep(watchPoll)
	}
}

// watchLog appends one line to the watcher log. It makes no folder, so it cannot
// rebuild a removed home, and a failed write is dropped.
func (h *Harness) watchLog(format string, args ...any) {
	f, err := os.OpenFile(h.l.watchLog(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid %d: %s\n", h.clock.Now().UTC().Format(time.RFC3339),
		os.Getpid(), fmt.Sprintf(format, args...))
}
