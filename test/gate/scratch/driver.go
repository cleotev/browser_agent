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

// errNoMatch is exit 4 of uidrive.
var errNoMatch = errors.New("scratch: no control matches")

const uidriveLimit = 60 * time.Second

// Grants is the result of uidrive check.
type Grants struct {
	accessibility   bool
	screenRecording bool
	screenLocked    bool
	cliclick        bool // uidrive found the program that it clicks with.
	frontKnown      bool // uidrive read the front pid, by the query of its guard.
	// defaultBrowser is the bundle id of the default browser, or "none". It is
	// empty when the output had no such line, as from a uidrive of an older build.
	defaultBrowser string
}

// driver reads and presses the native window of one pid. It sends no key.
type driver interface {
	press(pid int, role, name string) error
	// pressAt presses match index of the controls with this role and name prefix,
	// counted from 0 in the order of list.
	pressAt(pid int, role, name string, index int) error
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

// UIDrive is the real driver: one process of test/gate/uidrive for each call.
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
	if errors.As(err, &exit) && exit.ExitCode() == 4 {
		return "", fmt.Errorf("%w: %s", errNoMatch, detail)
	}
	return "", fmt.Errorf("scratch: uidrive %s: %w: %s", args[0], err, detail)
}

// Check parses the lines of uidrive check. A missing or odd line of the five
// true/false lines is an error, so an unknown state never reads as a grant. The
// default_browser line is text, and the preflight fails if it is missing.
func (u UIDrive) Check() (Grants, error) {
	out, err := u.run("check")
	if err != nil {
		return Grants{}, err
	}
	return parseCheck(out)
}

func parseCheck(out string) (Grants, error) {
	values := map[string]bool{}
	defaultBrowser := ""
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		name, value, ok := strings.Cut(line, "=")
		if ok && name == "default_browser" && value != "" {
			defaultBrowser = value
			continue
		}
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
		defaultBrowser:  defaultBrowser,
	}, nil
}

// The steps of a person for a missing grant, for preflight and the bar study.
const (
	needAccessibility   = "grant Accessibility to the terminal in System Settings, Privacy & Security"
	needScreenRecording = "grant Screen Recording to the terminal in System Settings, Privacy & Security"
	needUnlock          = "unlock the screen"
)

// ReadyToPress returns an error unless uidrive can read and press a window: it needs
// the Accessibility grant and an unlocked screen. An image also needs Screen
// Recording, and a run with no image only notes it.
func (g Grants) ReadyToPress() error {
	switch {
	case !g.accessibility:
		return errors.New("scratch: " + needAccessibility)
	case g.screenLocked:
		return errors.New("scratch: " + needUnlock)
	}
	return nil
}

func (u UIDrive) pidCall(verb string, pid int, args ...string) error {
	_, err := u.run(append([]string{verb, strconv.Itoa(pid)}, args...)...)
	return err
}

// press presses the one control with this role and name prefix.
func (u UIDrive) press(pid int, role, name string) error {
	return u.pidCall("press", pid, "--role", role, "--name", name)
}

func (u UIDrive) pressAt(pid int, role, name string, index int) error {
	return u.pidCall("press", pid, "--role", role, "--name", name, "--index", strconv.Itoa(index))
}

func (u UIDrive) list(pid int) (string, error) { return u.run("list", strconv.Itoa(pid)) }

func (u UIDrive) windows(pid int) (string, error) { return u.run("windows", strconv.Itoa(pid)) }

func (u UIDrive) shot(pid int, png string) error { return u.pidCall("shot", pid, png) }
