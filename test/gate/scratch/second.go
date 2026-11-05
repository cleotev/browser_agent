//go:build lbatest

package scratch

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"syscall"
	"time"
)

// DefaultSecondTimeout is how long a second Chrome process has to end.
const DefaultSecondTimeout = 20 * time.Second

// SecondResult is what a second Chrome process did. The field order is the output
// format of the verb.
type SecondResult struct {
	ExitCode int    `json:"exit_code"` // -1 if a signal ended it.
	Signal   string `json:"signal"`    // The signal that ended it, or empty.
	Output   string `json:"output"`    // Its stdout and stderr together.
	MS       int64  `json:"ms"`
	Stayed   bool   `json:"stayed"`    // It was still running at the limit.
	LockKept bool   `json:"lock_kept"` // The first Chrome still holds the lock.
}

// recordedHolder returns the record of the Chrome that holds the scratch lock. Such a
// Chrome ran on CFFIXED_USER_HOME alone, or the lock would not be here. So it proves,
// in this run, that the variable keeps a Chrome off the real data folder. A flagged
// Chrome proves nothing, because --user-data-dir put its lock here.
func (h *Harness) recordedHolder() (Record, error) {
	pid, started, err := h.lockHolder()
	if err != nil {
		return Record{}, err
	}
	list, err := ReadRecords(h.l)
	if err != nil {
		return Record{}, err
	}
	holder := Record{PID: pid, Started: started}
	at := slices.IndexFunc(list, holder.same)
	if at < 0 {
		return Record{}, fmt.Errorf("scratch: pid %d holds the scratch lock, and no record names it", pid)
	}
	if kind := list[at].Kind; kind != kindStart && kind != KindAdopt {
		return Record{}, fmt.Errorf("scratch: pid %d holds the scratch lock as a %s Chrome, which shows nothing about CFFIXED_USER_HOME",
			pid, kind)
	}
	return list[at], nil
}

// Second runs one more Chrome process beside the Chrome that holds the scratch lock,
// and reports how it ended. It refuses unless recordedHolder finds that Chrome: with
// no such proof, this process could hand off to the real Chrome. The process gets the
// environment of every spawn and --profile-directory as its only flag. It gets no
// record, because this call owns it and ends it. At the limit it gets SIGTERM and,
// StopWait later, SIGKILL, both by its own pid. If this process dies first, that
// process stays, as in the known gap of start.
func (h *Harness) Second(profile string, limit time.Duration) (SecondResult, error) {
	if err := checkProfile(profile); err != nil {
		return SecondResult{}, err
	}
	if err := h.checkPrepared(); err != nil {
		return SecondResult{}, err
	}
	holder, err := h.recordedHolder()
	if err != nil {
		return SecondResult{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, h.Chrome, "--profile-directory="+profile)
	cmd.Env = h.chromeEnv()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	stayed := false
	cmd.Cancel = func() error { // Runs only while Wait has not seen an exit.
		err := cmd.Process.Signal(syscall.SIGTERM)
		stayed = err == nil
		return err
	}
	cmd.WaitDelay = h.StopWait // Also bounds a helper that keeps the output pipe open.

	begin := h.clock.Now()
	err = cmd.Run()
	if cmd.ProcessState == nil { // With an exit, err only tells how it ended.
		return SecondResult{}, fmt.Errorf("scratch: start Chrome: %w", err)
	}
	r := SecondResult{
		ExitCode: cmd.ProcessState.ExitCode(),
		Output:   out.String(),
		MS:       h.clock.Now().Sub(begin).Milliseconds(),
		Stayed:   stayed,
	}
	if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		r.Signal = status.Signal().String()
	}
	if now, err := h.recordedHolder(); err == nil {
		r.LockKept = now.same(holder)
	}
	return r, nil
}
