//go:build lbatest

package scratch

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const singletonLock = "SingletonLock"

// ReadLock returns the pid in Chrome's lock in the data folder. The lock is a
// symbolic link with the target <hostname>-<pid>. ok is false for a missing lock,
// a regular file, and any target that is not in that form. The bound is the one
// of paths.SocketPID: a larger value would wrap to the pid of another process. A
// lock can be stale, so the pid may not be alive.
func ReadLock(data string) (pid int, ok bool) {
	target, err := os.Readlink(filepath.Join(data, singletonLock))
	if err != nil {
		return 0, false
	}
	cut := strings.LastIndexByte(target, '-')
	if cut <= 0 || target[cut-1] == '-' { // No host, or a negative number.
		return 0, false
	}
	digits := target[cut+1:]
	n, err := strconv.ParseInt(digits, 10, 32)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != digits {
		return 0, false
	}
	return int(n), true
}

// wroteLock reports whether a process with this start time, in microseconds, can
// have written the lock. A stale lock outlives Chrome, and a process that reuses
// the pid started after the lock was written.
func wroteLock(data string, started int64) bool {
	info, err := os.Lstat(filepath.Join(data, singletonLock))
	return err == nil && !time.UnixMicro(started).After(info.ModTime())
}
