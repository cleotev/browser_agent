//go:build lbatest

package scratch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Errors of the uidrive exit codes.
var (
	ErrFocus    = errors.New("scratch: focus guard: the front pid is not the scratch pid")
	ErrNoMatch  = errors.New("scratch: no control matches")
	ErrManyHits = errors.New("scratch: more than one control matches")
)

const uidriveLimit = 60 * time.Second

// Grants is the result of uidrive check.
type Grants struct {
	Accessibility   bool
	ScreenRecording bool
	ScreenLocked    bool
}

// Driver controls the native window of one pid.
type Driver interface {
	Check() (Grants, error)
	Activate(pid int) error
	// Guard returns ErrFocus unless pid is known to be the front pid.
	Guard(pid int) error
	Key(pid int, spec string) error
	Type(pid int, text string) error
	Press(pid int, role, name string) error
}

// FindUIDrive returns the uidrive program: the flag, then LBA_GATE_UIDRIVE, then
// the file beside this program.
func FindUIDrive(flag string) (string, error) {
	bin := flag
	if bin == "" {
		bin = os.Getenv(EnvUIDrive)
	}
	if bin == "" {
		self, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("scratch: find uidrive: %w", err)
		}
		bin = filepath.Join(filepath.Dir(self), "uidrive")
	}
	info, err := os.Stat(bin)
	if err != nil {
		return "", fmt.Errorf("scratch: uidrive: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("scratch: uidrive: %s is a directory", bin)
	}
	return bin, nil
}

// UIDrive is the real Driver: one process of test/gate/uidrive for each call. The
// program runs its own guard before each key, so a Guard here is a second check.
type UIDrive struct{ Bin string }

func (u UIDrive) run(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), uidriveLimit)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, u.Bin, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), nil
	}
	detail := strings.TrimSpace(stderr.String())
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		switch exit.ExitCode() {
		case 3:
			return "", fmt.Errorf("%w: %s", ErrFocus, detail)
		case 4:
			return "", fmt.Errorf("%w: %s", ErrNoMatch, detail)
		case 5:
			return "", fmt.Errorf("%w: %s", ErrManyHits, detail)
		}
	}
	return "", fmt.Errorf("scratch: uidrive %s: %w: %s", args[0], err, detail)
}

// Check parses the three lines of uidrive check. A missing or odd line is an
// error, so an unknown state never reads as a grant.
func (u UIDrive) Check() (Grants, error) {
	out, err := u.run("check")
	if err != nil {
		return Grants{}, err
	}
	return parseCheck(out)
}

func parseCheck(out string) (Grants, error) {
	values := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		name, value, ok := strings.Cut(line, "=")
		if !ok || (value != "true" && value != "false") {
			return Grants{}, fmt.Errorf("scratch: uidrive check: bad line %q", line)
		}
		values[name] = value == "true"
	}
	for _, name := range []string{"accessibility", "screen_recording", "screen_locked"} {
		if _, ok := values[name]; !ok {
			return Grants{}, fmt.Errorf("scratch: uidrive check: no line %s", name)
		}
	}
	return Grants{
		Accessibility:   values["accessibility"],
		ScreenRecording: values["screen_recording"],
		ScreenLocked:    values["screen_locked"],
	}, nil
}

func (u UIDrive) pidCall(verb string, pid int, args ...string) error {
	_, err := u.run(append([]string{verb, strconv.Itoa(pid)}, args...)...)
	return err
}

// Activate brings pid to the front.
func (u UIDrive) Activate(pid int) error { return u.pidCall("activate", pid) }

// Guard runs the focus guard.
func (u UIDrive) Guard(pid int) error { return u.pidCall("guard", pid) }

// Key posts one key, such as cmd+shift+g or return.
func (u UIDrive) Key(pid int, spec string) error { return u.pidCall("key", pid, spec) }

// Type posts text, with a guard before each character.
func (u UIDrive) Type(pid int, text string) error { return u.pidCall("type", pid, text) }

// Press presses the one control with this role and name prefix.
func (u UIDrive) Press(pid int, role, name string) error {
	return u.pidCall("press", pid, "--role", role, "--name", name)
}

// ignoreNoMatch returns nil for ErrNoMatch, so a caller can retry.
func ignoreNoMatch(err error) error {
	if errors.Is(err, ErrNoMatch) {
		return nil
	}
	return err
}
