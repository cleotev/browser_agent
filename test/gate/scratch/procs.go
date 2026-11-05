//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// szomb is the zombie state of a process (SZOMB in sys/proc.h). kill(pid, 0)
// succeeds on a zombie, so it cannot tell a dead process from a live one.
const szomb = 5

const pgrepPath = "/usr/bin/pgrep"

// Procs is the process table. The fake one in the tests holds no real process.
type Procs interface {
	// Info returns the start time of pid and whether it is alive. A zombie or
	// a missing pid is not alive. started is 0 if the process is gone.
	Info(pid int) (started int64, alive bool)
	// Signal sends sig to pid.
	Signal(pid int, sig syscall.Signal) error
}

// RealProcs is the process table of this computer.
type RealProcs struct{}

// Info reads the kernel process record. The record of a zombie still has its
// start time. A failed call counts as dead, so it sends no signal.
func (RealProcs) Info(pid int) (int64, bool) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, false
	}
	t := kp.Proc.P_starttime
	return t.Sec*1_000_000 + int64(t.Usec), kp.Proc.P_stat != szomb
}

// Signal sends sig to pid only.
func (RealProcs) Signal(pid int, sig syscall.Signal) error {
	if pid <= 0 { // kill(2) on 0 or a negative value reaches a process group.
		return fmt.Errorf("scratch: bad pid %d", pid)
	}
	return syscall.Kill(pid, sig)
}

// Lister returns the pids of the programs with the name of Chrome. They include
// the real Chrome, so a run can compare them. It only reads the process table.
type Lister func() ([]int, error)

// PgrepLister lists the processes named like the chrome executable.
func PgrepLister(chrome string) Lister {
	return func() ([]int, error) { return pgrep(pgrepPath, filepath.Base(chrome)) }
}

// pgrep runs bin for an exact name. Exit 1 means no match. Any other failure is an
// error, because an empty list would look like a real Chrome that went away.
func pgrep(bin, name string) ([]int, error) {
	out, err := exec.Command(bin, "-x", regexp.QuoteMeta(name)).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("scratch: list %q: %w", name, err)
	}
	var pids []int
	for _, field := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			return nil, fmt.Errorf("scratch: list %q: bad pid %q", name, field)
		}
		pids = append(pids, pid)
	}
	slices.Sort(pids)
	return pids, nil
}

// Clock is the time source. The fake one in the tests does not sleep.
type Clock interface {
	Now() time.Time
	Sleep(time.Duration)
}

// RealClock is the clock of this computer.
type RealClock struct{}

// Now returns the time.
func (RealClock) Now() time.Time { return time.Now() }

// Sleep sleeps.
func (RealClock) Sleep(d time.Duration) { time.Sleep(d) }
