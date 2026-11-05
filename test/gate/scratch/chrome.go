//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
)

const (
	// DefaultLockWait is how long Chrome has to write its lock.
	DefaultLockWait = 15 * time.Second
	// DefaultStopWait is how long a process has between SIGTERM and SIGKILL.
	DefaultStopWait = 15 * time.Second

	// DefaultProfile is the profile of a run with no --profile.
	DefaultProfile = "Default"

	stepPoll = 100 * time.Millisecond
)

// Harness is one run of a verb on one layout.
type Harness struct {
	L        Layout
	Procs    Procs
	Clock    Clock
	Lister   Lister
	Chrome   string // The Chrome executable.
	Self     string // This program, for the watcher.
	LockWait time.Duration
	StopWait time.Duration
	Log      io.Writer // Diagnostics.

	Timing Timing
	Driver Driver
}

// New returns a harness for l with the real process table and the default waits.
func New(l Layout, chrome string, log io.Writer) *Harness {
	self, err := os.Executable()
	if err != nil {
		self = "" // spawnWatcher then fails, and that stops the run.
	}
	return &Harness{
		L:        l,
		Procs:    RealProcs{},
		Clock:    RealClock{},
		Lister:   PgrepLister(chrome),
		Chrome:   chrome,
		Self:     self,
		LockWait: DefaultLockWait,
		StopWait: DefaultStopWait,
		Log:      log,
		Timing:   DefaultTiming,
	}
}

// ChromePath returns the Chrome to run: the flag, then LBA_GATE_CHROME, then the
// path that internal/paths gives. The tests set LBA_GATE_CHROME to a path with no
// file, so a test that forgets its fake fails and cannot reach the real Chrome.
func ChromePath(flag string) string {
	if flag != "" {
		return flag
	}
	if v := os.Getenv(EnvChrome); v != "" {
		return v
	}
	return paths.ChromePath()
}

func (h *Harness) logf(format string, args ...any) {
	if h.Log != nil {
		fmt.Fprintf(h.Log, "scratch: "+format+"\n", args...)
	}
}

// chromeEnv returns the environment of every Chrome spawn. CFFIXED_USER_HOME moves
// the default data folder, and the native host under Chrome gets the scratch root.
func (h *Harness) chromeEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "CFFIXED_USER_HOME" && name != EnvHome && name != EnvRoot {
			env = append(env, kv)
		}
	}
	return append(env, "CFFIXED_USER_HOME="+h.L.Home, EnvHome+"="+h.L.Home, EnvRoot+"="+h.L.Root)
}

// child is a Chrome that this process started. Wait runs in a goroutine, so it
// never stays a zombie and exited closes when it ends.
type child struct {
	cmd     *exec.Cmd
	pid     int
	started int64
	exited  chan struct{}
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
	c.started, _ = h.Procs.Info(c.pid) // Before Wait, so even a zombie has its time.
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
func (h *Harness) launch(kind string, args []string, extra []*os.File, owner int) (*child, Record, error) {
	if err := h.checkPrepared(); err != nil {
		return nil, Record{}, err
	}
	if err := h.refuseLive(); err != nil {
		return nil, Record{}, err
	}
	c, err := h.spawn(args, extra)
	if err != nil {
		return nil, Record{}, err
	}
	ownerStarted, _ := h.Procs.Info(owner)
	r := Record{PID: c.pid, Started: c.started, Owner: owner, OwnerStarted: ownerStarted,
		Kind: kind, Spawned: h.Clock.Now()}
	if err := addRecord(h.L, r); err != nil {
		h.stopChild(c)
		return nil, Record{}, err
	}
	if err := h.spawnWatcher(owner); err != nil {
		h.abandon(c, r)
		return nil, Record{}, err
	}
	if err := h.waitLock(c); err != nil {
		h.abandon(c, r)
		return nil, Record{}, err
	}
	return c, r, nil
}

// abandon stops the child and drops its record. A failure here only adds to the
// failure that the caller reports, so it goes to the log.
func (h *Harness) abandon(c *child, r Record) {
	h.stopChild(c)
	if err := dropRecord(h.L, r); err != nil {
		h.logf("drop record of pid %d: %v", c.pid, err)
	}
}

// checkPrepared refuses folders that prepare did not make. A marker comes only from
// prepare, which refuses the real home and any folder with content, so no Chrome
// runs on a folder that this harness does not own.
func (h *Harness) checkPrepared() error {
	for _, marker := range []string{h.L.homeMarker(), h.L.rootMarker()} {
		if !isMarked(marker) {
			return fmt.Errorf("%w: no marker %s", ErrNoChromeEnv, marker)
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
	if pid, ok := ReadLock(h.L.Data()); ok {
		if _, alive := h.Procs.Info(pid); alive {
			return fmt.Errorf("scratch: the lock names live pid %d in %s", pid, h.L.Data())
		}
	}
	return nil
}

// ownerDead reports whether the owner of r is gone or its pid is reused.
func (h *Harness) ownerDead(r Record) bool {
	started, alive := h.Procs.Info(r.Owner)
	return !alive || started != r.OwnerStarted
}

// waitLock waits for a lock that names the child, up to LockWait. The exit of the
// child ends the wait, because no lock can come after it.
func (h *Harness) waitLock(c *child) error {
	deadline := h.Clock.Now().Add(h.LockWait)
	for {
		if pid, ok := ReadLock(h.L.Data()); ok && pid == c.pid {
			return nil
		}
		if c.hasExited() {
			return fmt.Errorf("scratch: pid %d exited with no scratch lock. "+
				"If CFFIXED_USER_HOME stopped working, Chrome handed off to another Chrome", c.pid)
		}
		if !h.Clock.Now().Before(deadline) {
			return fmt.Errorf("scratch: no scratch lock for pid %d after %s", c.pid, h.LockWait)
		}
		h.Clock.Sleep(min(stepPoll, h.LockWait))
	}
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
		if h.waitGone(c.exited) {
			return
		}
	}
	h.logf("pid %d did not exit after SIGKILL", c.pid)
}

// waitGone waits up to StopWait for done to close.
func (h *Harness) waitGone(done <-chan struct{}) bool {
	deadline := h.Clock.Now().Add(h.StopWait)
	for {
		select {
		case <-done:
			return true
		default:
		}
		if !h.Clock.Now().Before(deadline) {
			return false
		}
		h.Clock.Sleep(min(stepPoll, deadline.Sub(h.Clock.Now())))
	}
}

// Start runs the proof Chrome: argv is exactly --profile-directory=<profile>, as
// in R9. It returns the pid once the lock names it.
func (h *Harness) Start(profile string, owner int) (int, error) {
	if err := checkProfile(profile); err != nil {
		return 0, err
	}
	c, _, err := h.launch(KindStart, []string{"--profile-directory=" + profile}, nil, owner)
	if err != nil {
		return 0, err
	}
	return c.pid, nil
}

// spawnWatcher starts a detached watcher for owner. It runs in its own session
// with no inherited stdio, so it outlives this process and any shell pipe.
func (h *Harness) spawnWatcher(owner int) error {
	cmd := exec.Command(h.Self, "watch", "--home", h.L.Home, "--owner", strconv.Itoa(owner),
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
	if pid, ok := ReadLock(h.L.Data()); ok {
		if started, alive := h.Procs.Info(pid); alive && wroteLock(h.L.Data(), started) {
			return pid, started, nil
		}
	}
	return 0, 0, fmt.Errorf("scratch: no live scratch lock in %s", h.L.Data())
}

// Adopt records the Chrome that holds the lock and starts a watcher for it. This
// covers a Chrome that browser_launch started. A process that wrote the scratch
// lock is scratch by construction. A pid that is already recorded stays as it is.
func (h *Harness) Adopt(owner int) (int, error) {
	pid, started, err := h.lockHolder()
	if err != nil {
		return 0, err
	}
	ownerStarted, _ := h.Procs.Info(owner)
	r := Record{PID: pid, Started: started, Owner: owner, OwnerStarted: ownerStarted,
		Kind: KindAdopt, Spawned: h.Clock.Now()}
	known := false
	err = UpdateRecords(h.L, func(list []Record) []Record {
		for _, old := range list {
			known = known || old.Same(r)
		}
		if known {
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
		if derr := dropRecord(h.L, r); derr != nil {
			h.logf("drop record of pid %d: %v", pid, derr)
		}
		return 0, err
	}
	return pid, nil
}
