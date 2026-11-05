// Package daemon is the lba mcp daemon.
package daemon

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/unix"
)

// unknownName is the client name with no flag and no name from the client.
const unknownName = "unknown"

// maxNameBytes is the limit of a client name.
const maxNameBytes = 256

// launchdPID is the parent of a process whose parent is gone.
const launchdPID = 1

// The proc_info arguments. Call 2 is the pid-info call, which no public header
// defines. Flavor 11 is PROC_PIDPATHINFO and the size is
// PROC_PIDPATHINFO_MAXSIZE, both from sys/proc_info.h.
const (
	procCallPIDInfo = 2
	procPIDPathInfo = 11
	procPathMaxSize = 4096
)

// Identity is the client_name and client_path of hello. It is safe for
// concurrent use.
type Identity struct {
	pinned bool // A flag set the name.
	path   string

	mu   sync.Mutex // Guards name.
	name string
}

// NewIdentity reads the parent path once. flagName is Settings.ClientName, and
// "" means unset. If the parent is gone or both reads fail, it warns on stderr
// and Path is "". If only the first read fails, it warns and uses the second.
func NewIdentity(flagName string, stderr io.Writer) *Identity {
	return newIdentity(flagName, os.Getppid(), procInfoPath, procArgsPath, stderr)
}

// newIdentity is NewIdentity with the parent id and the two readers supplied.
func newIdentity(flagName string, ppid int, primary, fallback func(int) (string, error), stderr io.Writer) *Identity {
	id := &Identity{name: capName(cmp.Or(flagName, unknownName)), pinned: flagName != ""}
	// launchd reads as a trusted system program, and it is not the client.
	if ppid == launchdPID {
		fmt.Fprintln(stderr, "lba mcp: client path not read: the parent process is gone")
		return id
	}
	path, err := readPath(ppid, primary, fallback, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "lba mcp: client path not read: %v\n", err)
		return id
	}
	id.path = path
	return id
}

// Name returns the flag name, else the last client name, else "unknown".
func (id *Identity) Name() string {
	id.mu.Lock()
	defer id.mu.Unlock()
	return id.name
}

// Path returns the parent path, or "" if NewIdentity did not get one.
func (id *Identity) Path() string { return id.path }

// Observe takes req.ClientInfo() on each request. It reports whether Name
// changed, so the caller sends a repeat hello. nil and an empty name change
// nothing, and a flag name never changes. It compares the capped name, so a long
// name reports a change only once.
func (id *Identity) Observe(info *mcp.Implementation) (changed bool) {
	if info == nil || info.Name == "" {
		return false
	}
	name := capName(info.Name)
	id.mu.Lock()
	defer id.mu.Unlock()
	if id.pinned || id.name == name {
		return false
	}
	id.name = name
	return true
}

// capName cuts s to at most maxNameBytes, at a rune start when one is near. The
// walk back is at most 3 bytes, so a name over the limit keeps at least 253 bytes
// and the result is never empty. Bytes that are not UTF-8 get a plain cut.
func capName(s string) string {
	if len(s) <= maxNameBytes {
		return s
	}
	for i := maxNameBytes; i > maxNameBytes-utf8.UTFMax; i-- {
		if utf8.RuneStart(s[i]) {
			return s[:i]
		}
	}
	return s[:maxNameBytes]
}

// readPath calls primary, and on error calls fallback. A fallback result gets a
// warning, because it is the exec string and not the kernel path. If both fail,
// the error holds both errors.
func readPath(pid int, primary, fallback func(int) (string, error), stderr io.Writer) (string, error) {
	path, err := primary(pid)
	if err == nil {
		return path, nil
	}
	path, err2 := fallback(pid)
	if err2 == nil {
		fmt.Fprintf(stderr, "lba mcp: client path is the exec string: %v\n", err)
		return path, nil
	}
	return "", fmt.Errorf("%w; %w", err, err2)
}

// procInfoPath returns the kernel path of the executable of pid, with symlinks
// resolved. This is what proc_pidpath reads. The syscall has no Apple stability
// promise, and spec 17.1 chose it. A success returns 0, not a length, so the path
// ends at the first NUL.
func procInfoPath(pid int) (string, error) {
	buf := make([]byte, procPathMaxSize)
	// The pointer conversion must stay inside the call expression.
	_, _, errno := unix.Syscall6(unix.SYS_PROC_INFO, procCallPIDInfo, uintptr(pid), procPIDPathInfo, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if errno != 0 {
		return "", fmt.Errorf("daemon: proc_info of pid %d: %w", pid, errno)
	}
	path := unix.ByteSliceToString(buf)
	if path == "" {
		return "", fmt.Errorf("daemon: proc_info of pid %d: empty path", pid)
	}
	return path, nil
}

// procArgsPath returns the string that pid gave to exec, so the result can be a
// symlink or a relative path. Do not resolve it here, because a relative path
// belongs to the working folder of pid. The read works only for a process of the
// same user.
func procArgsPath(pid int) (string, error) {
	var path string
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err == nil {
		path, err = parseProcArgs(b)
	}
	if err != nil {
		return "", fmt.Errorf("daemon: kern.procargs2 of pid %d: %w", pid, err)
	}
	return path, nil
}

// parseProcArgs returns the exec path from a kern.procargs2 value: a 4-byte argc,
// then the path, then a NUL.
func parseProcArgs(b []byte) (string, error) {
	if len(b) < 4 {
		return "", fmt.Errorf("value of %d bytes, want at least 4", len(b))
	}
	path, _, ok := bytes.Cut(b[4:], []byte{0})
	if !ok {
		return "", errors.New("path has no end")
	}
	if len(path) == 0 {
		return "", errors.New("empty path")
	}
	return string(path), nil
}
