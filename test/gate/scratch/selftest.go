//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	selfTestWait = 30 * time.Second
	stubRel      = "test/gate/stubext"
)

// SelfTestLayout returns the folders of the self-test, so preflight never touches a
// run in progress.
func SelfTestLayout() (Layout, string) { return namedLayout("preflight") }

// StubextDir returns the stub extension in the repository.
func StubextDir() (string, error) { return repoDir(stubRel) }

// SelfTest proves the harness on the real Chrome: the steps of the spike with
// test/gate/stubext. Any failure stops the scratch pids, keeps the home, and names
// it in the error.
func (h *Harness) SelfTest(stubext, out string, w io.Writer) error {
	return h.keepOnFailure(func() error { return h.selfTest(stubext, out, w) })
}

func (h *Harness) selfTest(stubext, out string, w io.Writer) error {
	pass := func(name string) { fmt.Fprintf(w, "PASS %s\n", name) }
	owner := os.Getpid()
	if h.Driver == nil { // Before any Chrome: the press of Cancel needs uidrive.
		return errors.New("scratch: the self-test needs uidrive")
	}

	id, logs, err := h.installStub(stubext, out, SetupOptions{Owner: owner})
	if err != nil {
		return err
	}
	pass("setup run")

	pid, err := h.startStub(logs, owner)
	if err != nil {
		return err
	}
	pass("lock pid")

	want := h.Chrome + " --profile-directory=" + DefaultProfile
	command, err := exec.Command("/bin/ps", "-o", "command=", "-p", fmt.Sprint(pid)).Output()
	if err != nil {
		return fmt.Errorf("scratch: read ps of pid %d: %w", pid, err)
	}
	if got := strings.TrimSpace(string(command)); got != want {
		return fmt.Errorf("scratch: ps shows %q, want %q", got, want)
	}
	pass("ps")

	err = h.waitLog(logs.host, "no native host line with the origin and the root", origin(id), "root="+h.l.Root)
	if err != nil {
		return err
	}
	pass("host log")

	data, err := h.waitAttached(logs.port)
	if err != nil {
		return h.saveWindow(pid, "selftest-failure", err)
	}
	pass("attached: " + startLine(data)) // A pass removes the home, so this names the start.
	if err := h.pressCancel(pid, logs.port, pass); err != nil {
		return h.saveWindow(pid, "selftest-failure", err)
	}

	if err := h.Stop(true); err != nil {
		return err
	}
	pass("real pids unchanged")
	return nil
}

// pressCancel is the proof of the self-test: a press of Cancel on the real debugger
// bar gives detach:canceled_by_user in the port log. The caller has seen the attached
// line.
func (h *Harness) pressCancel(pid int, portLog string, pass func(string)) error {
	err := h.poll(selfTestWait, "no Cancel button", func() (bool, error) {
		err := h.Driver.press(pid, "AXButton", "cancel")
		if errors.Is(err, errNoMatch) {
			return false, nil // The bar can take a moment to appear in the tree.
		}
		return err == nil, err
	})
	if err != nil {
		return err
	}
	pass("Cancel press")

	if err := h.waitLog(portLog, "no detach line in the port log", "detach:canceled_by_user"); err != nil {
		return err
	}
	pass("detach:canceled_by_user")
	return nil
}

// saveWindow saves what the window of the scratch pid shows, while Chrome still runs:
// the full Accessibility list, the window list, and an image of the window. The files
// go in the gate folder of the home, which a failure keeps, and they add to the
// failure. A failed save is noted in the error and never replaces the failure.
func (h *Harness) saveWindow(pid int, name string, failure error) error {
	base := filepath.Join(h.l.Gate(), name)
	// save writes a text that was read, and returns the path or a note of the fault.
	save := func(ext, text string, err error) string {
		if err == nil {
			err = os.WriteFile(base+ext, []byte(text), 0o600)
		}
		if err != nil {
			return fmt.Sprintf("no %s: %v", ext, err)
		}
		return base + ext
	}
	list, err := h.Driver.list(pid)
	listNote := save(".ax.txt", list, err)
	windows, err := h.Driver.windows(pid)
	windowsNote := save(".windows.txt", windows, err)
	shotNote := base + ".png"
	if err := h.Driver.shot(pid, shotNote); err != nil {
		shotNote = fmt.Sprintf("no .png: %v", err)
	}
	// A list that failed shows nothing about the bars, so it must not read as none.
	bars := "unknown, no list"
	if list != "" {
		bars = barTexts(list)
	}
	return fmt.Errorf("%w; bars shown: %s; saved %s, %s, %s", failure, bars, listNote, windowsNote, shotNote)
}

// waitLog polls a log until it has every text.
func (h *Harness) waitLog(path, what string, texts ...string) error {
	_, err := h.waitLogFor(path, what, func(data []byte) bool {
		for _, text := range texts {
			if !bytes.Contains(data, []byte(text)) {
				return false
			}
		}
		return true
	})
	return err
}

// waitLogFor polls a log until match takes it, and returns the log as it read it last.
func (h *Harness) waitLogFor(path, what string, match func([]byte) bool) ([]byte, error) {
	var data []byte
	err := h.poll(selfTestWait, what, func() (bool, error) {
		read, err := os.ReadFile(path)
		if err != nil {
			return false, nil // Chrome starts the host when it is ready.
		}
		data = read
		return match(data), nil
	})
	return data, err
}
