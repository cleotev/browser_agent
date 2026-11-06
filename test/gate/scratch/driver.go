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
	ErrFocus   = errors.New("scratch: focus guard: the front pid is not the scratch pid")
	errNoMatch = errors.New("scratch: no control matches")
)

const uidriveLimit = 60 * time.Second

// Grants is the result of uidrive check.
type Grants struct {
	accessibility   bool
	screenRecording bool
	screenLocked    bool
	cliclick        bool // uidrive found the program that it clicks with.
	frontKnown      bool // uidrive read the front pid, by the query of its guard.
}

// driver controls the native window of one pid.
type driver interface {
	activate(pid int) error
	// guard returns ErrFocus unless pid is known to be the front pid.
	guard(pid int) error
	key(pid int, spec string) error
	typeText(pid int, text string) error
	press(pid int, role, name string) error
	// list returns one line for each element in the windows of pid, with no filter.
	list(pid int) (string, error)
	// windows returns one line for each window of pid.
	windows(pid int) (string, error)
	// shot writes an image of one window of pid. It never captures the screen.
	shot(pid int, png string) error
}

// FindUIDrive returns the uidrive program: LBA_GATE_UIDRIVE, then the file beside
// this program.
func FindUIDrive() (string, error) {
	bin := os.Getenv(EnvUIDrive)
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

// UIDrive is the real driver: one process of test/gate/uidrive for each call. The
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
			return "", fmt.Errorf("%w: %s", errNoMatch, detail)
		}
	}
	return "", fmt.Errorf("scratch: uidrive %s: %w: %s", args[0], err, detail)
}

// Check parses the five lines of uidrive check. A missing or odd line is an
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
	for _, name := range []string{"accessibility", "screen_recording", "screen_locked", "cliclick", "front_known"} {
		if _, ok := values[name]; !ok {
			return Grants{}, fmt.Errorf("scratch: uidrive check: no line %s", name)
		}
	}
	return Grants{
		accessibility:   values["accessibility"],
		screenRecording: values["screen_recording"],
		screenLocked:    values["screen_locked"],
		cliclick:        values["cliclick"],
		frontKnown:      values["front_known"],
	}, nil
}

func (u UIDrive) pidCall(verb string, pid int, args ...string) error {
	_, err := u.run(append([]string{verb, strconv.Itoa(pid)}, args...)...)
	return err
}

func (u UIDrive) activate(pid int) error { return u.pidCall("activate", pid) }

func (u UIDrive) guard(pid int) error { return u.pidCall("guard", pid) }

// key posts one key, such as cmd+shift+g or return.
func (u UIDrive) key(pid int, spec string) error { return u.pidCall("key", pid, spec) }

// typeText posts text, with a guard before each character.
func (u UIDrive) typeText(pid int, text string) error { return u.pidCall("type", pid, text) }

// press presses the one control with this role and name prefix.
func (u UIDrive) press(pid int, role, name string) error {
	return u.pidCall("press", pid, "--role", role, "--name", name)
}

func (u UIDrive) list(pid int) (string, error) { return u.run("list", strconv.Itoa(pid)) }

func (u UIDrive) windows(pid int) (string, error) { return u.run("windows", strconv.Itoa(pid)) }

func (u UIDrive) shot(pid int, png string) error { return u.pidCall("shot", pid, png) }
