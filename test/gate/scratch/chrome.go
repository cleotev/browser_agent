//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	// DefaultLockWait is how long Chrome has to write its lock.
	DefaultLockWait = 15 * time.Second
	// DefaultStopWait is how long a process has between SIGTERM and SIGKILL.
	DefaultStopWait = 15 * time.Second

	// DefaultProfile is the profile of `start` with no --profile.
	DefaultProfile = "Default"
)

// Harness is one run of a verb on one layout.
type Harness struct {
	l        Layout
	procs    procTable
	clock    clock
	lister   lister
	Chrome   string // The Chrome executable.
	self     string // This program, for the watcher.
	LockWait time.Duration
	StopWait time.Duration
	log      io.Writer // Diagnostics.

	timing timing
	Driver driver
}

// New returns a harness for l with the real process table and the default waits.
func New(l Layout, chrome string, log io.Writer) *Harness {
	self, err := os.Executable()
	if err != nil {
		self = "" // spawnWatcher then fails, and that stops the run.
	}
	return &Harness{
		l:        l,
		procs:    RealProcs{},
		clock:    realClock{},
		lister:   pgrepLister(chrome),
		Chrome:   chrome,
		self:     self,
		LockWait: DefaultLockWait,
		StopWait: DefaultStopWait,
		log:      log,
		timing:   defaultTiming,
	}
}

// ChromePath returns the Chrome to run: LBA_GATE_CHROME, then the path that
// internal/paths gives. The tests set LBA_GATE_CHROME to a path with no file, so a
// test that forgets its fake fails and cannot reach the real Chrome.
func ChromePath() string {
	if v := os.Getenv(EnvChrome); v != "" {
		return v
	}
	return paths.ChromePath()
}

func (h *Harness) logf(format string, args ...any) {
	if h.log != nil {
		// An error text can bring its own prefix.
		text := strings.TrimPrefix(fmt.Sprintf(format, args...), "scratch: ")
		fmt.Fprintf(h.log, "scratch: %s\n", text)
	}
}

// chromeEnv returns the environment of every Chrome spawn. CFFIXED_USER_HOME moves
// the default data folder, and the native host under Chrome gets the scratch root.
func (h *Harness) chromeEnv() []string {
	env := repo.EnvWithout("CFFIXED_USER_HOME", EnvHome, EnvRoot)
	return append(env, "CFFIXED_USER_HOME="+h.l.Home, EnvHome+"="+h.l.Home, EnvRoot+"="+h.l.Root)
}

// child is a Chrome that this process started. Wait runs in a goroutine, so it
// never stays a zombie and exited closes when it ends.
type child struct {
	cmd     *exec.Cmd
	pid     int
	started int64
	exited  chan struct{}
	record  Record // Set by launch.
}

// spawn starts Chrome with args. With nil Stdin, Stdout, and Stderr, exec gives it
// /dev/null, so it cannot hold the pipe of a caller such as $(scratch start).
// extra becomes fds 3 and up.
func (h *Harness) spawn(args []string, extra []*os.File) (*child, error) {
	cmd := exec.Command(h.Chrome, args...)
	cmd.Env = h.chromeEnv()
	cmd.ExtraFiles = extra
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("scratch: start Chrome: %w", err)
	}
	c := &child{cmd: cmd, pid: cmd.Process.Pid, exited: make(chan struct{})}
	c.started, _ = h.procs.Info(c.pid) // Before Wait, so even a zombie has its time.
	go func() {
		_ = cmd.Wait() // The exit status says nothing that the lock does not.
		close(c.exited)
	}()
	return c, nil
}

func (c *child) hasExited() bool {
	select {
	case <-c.exited:
		return true
	default:
		return false
	}
}

// launch is the common start of a Chrome: stop what a dead owner left, refuse a
// live lock, spawn, record, start the watcher, and wait for the lock of the child.
// Any failure after the spawn stops the child by pid and drops its record.
func (h *Harness) launch(kind string, args []string, extra []*os.File, owner int) (*child, error) {
	if err := h.checkPrepared(); err != nil {
		return nil, err
	}
	if err := h.refuseLive(); err != nil {
		return nil, err
	}
	c, err := h.spawn(args, extra)
	if err != nil {
		return nil, err
	}
	c.record = h.newRecord(c.pid, c.started, owner, kind)
	if err := addRecord(h.l, c.record); err != nil {
		h.stopChild(c)
		return nil, err
	}
	if err := h.spawnWatcher(owner); err != nil {
		h.abandon(c)
		return nil, err
	}
	if err := h.waitLock(c); err != nil {
		h.abandon(c)
		return nil, err
	}
	return c, nil
}

// newRecord returns the record of a process with this owner.
func (h *Harness) newRecord(pid int, started int64, owner int, kind string) Record {
	ownerStarted, _ := h.procs.Info(owner)
	return Record{PID: pid, Started: started, Owner: owner, OwnerStarted: ownerStarted,
		Kind: kind, Spawned: h.clock.Now()}
}

// abandon stops the child and drops its record. A failure here only adds to the
// failure that the caller reports, so it goes to the log.
func (h *Harness) abandon(c *child) {
	h.stopChild(c)
	if err := dropRecord(h.l, c.record); err != nil {
		h.logf("drop record of pid %d: %v", c.pid, err)
	}
}

// checkPrepared refuses folders that prepare did not make. A marker comes only from
// prepare, which refuses the real home and any folder with content, so no Chrome
// runs on a folder that this harness does not own.
func (h *Harness) checkPrepared() error {
	for _, marker := range []string{h.l.homeMarker(), h.l.rootMarker()} {
		if !isMarked(marker) {
			return fmt.Errorf("%w: no marker %s", errNoChromeEnv, marker)
		}
	}
	return nil
}

// checkProfile refuses a profile that is not one folder name. Chrome joins it to
// the data folder, so a path could leave the scratch home.
func checkProfile(profile string) error {
	if strings.Contains(profile, "/") || profile == "." || profile == ".." {
		return fmt.Errorf("scratch: profile %q is not a folder name", profile)
	}
	return nil
}

// refuseLive runs the leftover rule for records whose owner is dead, and then
// refuses a lock that a live process holds. Chrome would hand off to that process,
// and start would then have nothing to report. It waits for a pending leftover,
// which could otherwise take the lock from the Chrome of this run. It differs from
// lockHolder on purpose: any live pid in the lock counts here, also one that started
// after the lock was written. A stale lock that names a reused pid is refused rather
// than started beside. The run then needs a prepare, and that process gets no signal.
func (h *Harness) refuseLive() error {
	if err := h.stopSettled(h.ownerDead); err != nil {
		return err
	}
	if pid, ok := ReadLock(h.l.Data()); ok {
		if _, alive := h.procs.Info(pid); alive {
			return fmt.Errorf("scratch: the lock names live pid %d in %s", pid, h.l.Data())
		}
	}
	return nil
}

// ownerDead reports whether the owner of r is gone or its pid is reused.
func (h *Harness) ownerDead(r Record) bool {
	return !h.running(r.Owner, r.OwnerStarted)
}

// waitLock waits for a lock that names the child, up to LockWait. The exit of the
// child ends the wait, because no lock can come after it.
func (h *Harness) waitLock(c *child) error {
	var err error
	settled := h.waitUntil(h.LockWait, func() bool {
		if h.lockNames(c.pid) {
			return true
		}
		if !c.hasExited() {
			return false
		}
		err = fmt.Errorf("scratch: pid %d exited with no scratch lock. "+
			"If CFFIXED_USER_HOME stopped working, Chrome handed off to another Chrome", c.pid)
		return true
	})
	if !settled {
		return fmt.Errorf("scratch: no scratch lock for pid %d after %s", c.pid, h.LockWait)
	}
	return err
}

// stopChild stops a child of this process by pid: SIGTERM, then SIGKILL at
// StopWait. It needs no lock check, because a lock that never came is one reason to
// stop it. os.Process sends no signal to a child that Wait has reaped, so a reused
// pid is safe.
func (h *Harness) stopChild(c *child) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		if c.hasExited() {
			return
		}
		if err := c.cmd.Process.Signal(sig); err != nil && !errors.Is(err, os.ErrProcessDone) {
			h.logf("stop pid %d: %v", c.pid, err)
		}
		if h.waitGone(c) {
			return
		}
	}
	h.logf("pid %d did not exit after SIGKILL", c.pid)
}

// waitGone waits up to StopWait for the child to exit.
func (h *Harness) waitGone(c *child) bool { return h.waitUntil(h.StopWait, c.hasExited) }

// Start runs the proof Chrome: argv is exactly --profile-directory=<profile>, as
// in R9. It returns the pid once the lock names it.
func (h *Harness) Start(profile string, owner int) (int, error) {
	if err := checkProfile(profile); err != nil {
		return 0, err
	}
	c, err := h.launch(kindStart, []string{"--profile-directory=" + profile}, nil, owner)
	if err != nil {
		return 0, err
	}
	return c.pid, nil
}

// spawnWatcher starts a detached watcher for owner. It runs in its own session
// with no inherited stdio, so it outlives this process and any shell pipe.
func (h *Harness) spawnWatcher(owner int) error {
	cmd := exec.Command(h.self, "watch", "--home", h.l.Home, "--owner", strconv.Itoa(owner),
		"--lock-wait", h.LockWait.String(), "--stop-wait", h.StopWait.String())
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("scratch: start watcher: %w", err)
	}
	return cmd.Process.Release()
}

// LockPID returns the pid in the lock if that process is alive and can have written
// the lock.
func (h *Harness) LockPID() (int, error) {
	pid, _, err := h.lockHolder()
	return pid, err
}

// lockHolder returns the pid in the lock and its start time. A stale lock can name
// a pid that an unrelated process now has, and that process must never get a record
// or a signal.
func (h *Harness) lockHolder() (pid int, started int64, err error) {
	if pid, ok := ReadLock(h.l.Data()); ok {
		if started, alive := h.procs.Info(pid); alive && wroteLock(h.l.Data(), started) {
			return pid, started, nil
		}
	}
	return 0, 0, fmt.Errorf("scratch: no live scratch lock in %s", h.l.Data())
}

// Adopt records the Chrome that holds the lock and starts a watcher for it. This
// covers a Chrome that browser_launch started. A process that wrote the scratch
// lock is scratch by construction. A pid that is already recorded stays as it is.
func (h *Harness) Adopt(owner int) (int, error) {
	pid, started, err := h.lockHolder()
	if err != nil {
		return 0, err
	}
	r := h.newRecord(pid, started, owner, KindAdopt)
	known := false
	err = updateRecords(h.l, func(list []Record) []Record {
		if known = slices.ContainsFunc(list, r.same); known {
			return list
		}
		return append(list, r)
	})
	if err != nil {
		return 0, err
	}
	if known {
		return pid, nil
	}
	if err := h.spawnWatcher(owner); err != nil {
		if derr := dropRecord(h.l, r); derr != nil {
			h.logf("drop record of pid %d: %v", pid, derr)
		}
		return 0, err
	}
	return pid, nil
}
