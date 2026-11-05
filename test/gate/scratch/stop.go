//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	removeTries = 10 // A helper can outlive the main process and write one more file.
	removeDelay = 300 * time.Millisecond
)

// stopOne applies the stop rule to one record. A signal needs a matching start
// time and a lock that names the pid. kept is true for a pending record: a Chrome
// that may still write its lock. A live pid that no lock names gets no signal and
// its record stays, so pids.json keeps the only list of what stop left alive.
func (h *Harness) stopOne(r Record) (kept bool, err error) {
	if !h.running(r.PID, r.Started) {
		return false, dropRecord(h.l, r)
	}
	if !h.lockNames(r.PID) {
		if h.pending(r) {
			return true, nil
		}
		h.logf("pid %d: no scratch lock names it, no signal", r.PID)
		return false, nil
	}
	if err := h.procs.signal(r.PID, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return false, fmt.Errorf("scratch: stop pid %d: %w", r.PID, err)
	}
	if h.waitDead(r) {
		return false, dropRecord(h.l, r)
	}
	// Chrome removes its lock during a SIGTERM exit, so this step checks only the
	// start time.
	if h.running(r.PID, r.Started) {
		if err := h.procs.signal(r.PID, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return false, fmt.Errorf("scratch: stop pid %d: %w", r.PID, err)
		}
		if !h.waitDead(r) {
			return false, fmt.Errorf("scratch: pid %d is alive after SIGKILL", r.PID)
		}
	}
	return false, dropRecord(h.l, r)
}

// running reports whether pid is alive and is still the process with this start
// time.
func (h *Harness) running(pid int, started int64) bool {
	now, alive := h.procs.Info(pid)
	return alive && now == started
}

// lockNames reports whether the scratch lock names pid. The SIGKILL step of stopOne
// must not use it, because Chrome removes its lock during a SIGTERM exit.
func (h *Harness) lockNames(pid int) bool {
	got, ok := ReadLock(h.l.Data())
	return ok && got == pid
}

// pending reports whether r may still write its lock.
func (h *Harness) pending(r Record) bool {
	return h.clock.Now().Sub(r.Spawned) < h.LockWait
}

// waitDead waits up to StopWait for the process of r to end.
func (h *Harness) waitDead(r Record) bool {
	return h.waitUntil(h.StopWait, func() bool { return !h.running(r.PID, r.Started) })
}

// waitUntil checks done until it holds, up to limit, and reports whether it held. It
// checks once more at the deadline, and no sleep runs past the deadline.
func (h *Harness) waitUntil(limit time.Duration, done func() bool) bool {
	deadline := h.clock.Now().Add(limit)
	for {
		if done() {
			return true
		}
		left := deadline.Sub(h.clock.Now())
		if left <= 0 {
			return false
		}
		h.clock.Sleep(min(h.timing.Poll, left))
	}
}

// stopRecords applies the stop rule once to each record in scope and returns how
// many stay pending. A live pid that no lock names does not count as pending, so
// its record ends no wait. A corrupt list is an error with no signal. Every record gets
// its turn, and the first error is returned.
func (h *Harness) stopRecords(scope func(Record) bool) (kept int, err error) {
	list, err := ReadRecords(h.l)
	if err != nil {
		return 0, err
	}
	for _, r := range list {
		if !scope(r) {
			continue
		}
		pending, oneErr := h.stopOne(r)
		if pending {
			kept++
		}
		if err == nil {
			err = oneErr
		}
	}
	return kept, err
}

// stopSettled runs stopRecords until no record is pending. A record is pending for
// at most LockWait, so this ends. Records can stay after it: see stopOne.
func (h *Harness) stopSettled(scope func(Record) bool) error {
	for {
		kept, err := h.stopRecords(scope)
		if err != nil || kept == 0 {
			return err
		}
		h.clock.Sleep(min(h.timing.Poll, h.LockWait))
	}
}

func everyRecord(Record) bool { return true }

// Stop stops all recorded pids. With pass it also compares the real Chrome pids
// and removes the marked home and root. With no pass the home stays as evidence.
// A real pid that went away fails a pass and keeps the home, because the harness
// cannot tell a quit by the user from damage by the run. A live recorded pid that
// no lock names also fails a pass and keeps the home, because that Chrome may still
// use the folders. Each failure names the pid. With no pass such a pid is a note.
func (h *Harness) Stop(pass bool) error {
	if pass {
		if _, err := os.Lstat(h.l.Home); errors.Is(err, fs.ErrNotExist) {
			return nil // A pass already removed it.
		}
	}
	if err := h.stopSettled(everyRecord); err != nil {
		return err
	}
	left, err := h.leftPids()
	if !pass {
		switch {
		case err != nil:
			h.logf("note: %v", err)
		case len(left) > 0:
			h.logf("note: pids %v are alive with no scratch lock, their records stay", left)
		}
		h.noteReal()
		return nil
	}
	if !isMarked(h.l.homeMarker()) {
		return fmt.Errorf("scratch: %s has no marker, it stays", h.l.Home)
	}
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("scratch: pids %v are alive with no scratch lock, %s stays", left, h.l.Home)
	}
	gone, added, err := h.compareReal()
	if err != nil {
		return err
	}
	if len(added) > 0 {
		h.logf("note: new real Chrome pids %v", added)
	}
	if len(gone) > 0 {
		return fmt.Errorf("scratch: real Chrome pids %v went away during the run, %s stays", gone, h.l.Home)
	}
	if isMarked(h.l.rootMarker()) { // Or pairing.json would outlive the run.
		if err := h.remove(h.l.Root); err != nil {
			return err
		}
	}
	return h.remove(h.l.Home)
}

// leftPids returns the pids that are still on record after stopSettled. The stop
// rule drops a record once its pid is dead or reused, so each one is a live pid that
// no lock names.
func (h *Harness) leftPids() ([]int, error) {
	list, err := ReadRecords(h.l)
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, r := range list {
		pids = append(pids, r.PID)
	}
	return pids, nil
}

// noteReal reports a real pid change on a run that is not a pass.
func (h *Harness) noteReal() {
	gone, added, err := h.compareReal()
	switch {
	case err != nil:
		h.logf("note: %v", err)
	case len(gone) > 0 || len(added) > 0:
		h.logf("note: real Chrome pids went away %v, new %v", gone, added)
	}
}

// compareReal compares the real pids of now with the list from prepare.
func (h *Harness) compareReal() (gone, added []int, err error) {
	before, err := readPids(h.l.realBefore())
	if err != nil {
		return nil, nil, fmt.Errorf("scratch: no real pid list from prepare: %w", err)
	}
	after, err := h.lister()
	if err != nil {
		return nil, nil, err
	}
	for _, pid := range before {
		if !slices.Contains(after, pid) {
			gone = append(gone, pid)
		}
	}
	for _, pid := range after {
		if !slices.Contains(before, pid) {
			added = append(added, pid)
		}
	}
	return gone, added, nil
}

func readPids(path string) ([]int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parsePids(string(data), path)
}

// parsePids reads whitespace-separated pids. what names the source in an error.
func parsePids(text, what string) ([]int, error) {
	var pids []int
	for _, field := range strings.Fields(text) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			return nil, fmt.Errorf("%s: bad pid %q", what, field)
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

func writePids(path string, pids []int) error {
	var b bytes.Buffer
	for _, pid := range pids {
		fmt.Fprintln(&b, pid)
	}
	return os.WriteFile(path, b.Bytes(), 0o600)
}

// remove removes a marked folder, with a retry for a helper that still writes.
func (h *Harness) remove(dir string) error {
	var err error
	for range removeTries {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		h.clock.Sleep(removeDelay)
	}
	return fmt.Errorf("scratch: remove %s: %w", dir, err)
}
