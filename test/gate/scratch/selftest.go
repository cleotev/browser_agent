//go:build lbatest

package scratch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	// stubHost is the native host of test/gate/stubext. It differs from
	// install.HostName, so the self-test never starts the real host.
	stubHost = "lba.gate.stub"

	selfTestWait = 30 * time.Second
	stubRel      = "test/gate/stubext"
)

// SelfTestLayout returns the folders of the self-test. They are apart from those of
// a script, so preflight never touches a run in progress.
func SelfTestLayout() (Layout, string) {
	base := filepath.Join(baseDir(), "preflight")
	return Layout{Home: filepath.Join(base, "home"), Root: filepath.Join(base, "root")}, filepath.Join(base, "out")
}

// StubextDir returns the stub extension in the repository.
func StubextDir() (string, error) {
	root, err := repo.Root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, stubRel), nil
}

// SelfTest proves the harness on the real Chrome: the steps of the spike with
// test/gate/stubext. Any failure stops the scratch pids, keeps the home, and names
// it in the error.
func (h *Harness) SelfTest(stubext, out string, w io.Writer) error {
	if err := h.selfTest(stubext, out, w); err != nil {
		if stopErr := h.stopSettled(everyRecord); stopErr != nil {
			h.logf("stop: %v", stopErr)
		}
		return fmt.Errorf("%w (kept %s)", err, h.l.Home)
	}
	return nil
}

func (h *Harness) selfTest(stubext, out string, w io.Writer) error {
	pass := func(name string) { fmt.Fprintf(w, "PASS %s\n", name) }
	owner := os.Getpid()
	if h.Driver == nil { // Before any Chrome: the press of Cancel needs uidrive.
		return errors.New("scratch: the self-test needs uidrive")
	}

	if err := h.Prepare(out); err != nil {
		return err
	}
	ext := filepath.Join(h.l.Gate(), "ext")
	if err := os.CopyFS(ext, os.DirFS(stubext)); err != nil {
		return fmt.Errorf("scratch: copy stubext: %w", err)
	}
	id, err := manifestID(ext)
	if err != nil {
		return err
	}
	hostLog, portLog := filepath.Join(h.l.Gate(), "host.log"), filepath.Join(h.l.Gate(), "port.log")
	if err := writeStubHost(h.l, id, hostLog, portLog); err != nil {
		return err
	}

	if _, err := h.Setup(SetupOptions{Ext: ext, Owner: owner}); err != nil {
		return err
	}
	pass("setup run")
	for _, log := range []string{hostLog, portLog} {
		if err := os.RemoveAll(log); err != nil {
			return fmt.Errorf("scratch: clear log: %w", err)
		}
	}

	pid, err := h.Start(DefaultProfile, owner)
	if err != nil {
		return err
	}
	if !h.lockNames(pid) {
		return fmt.Errorf("scratch: the lock does not name pid %d", pid)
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

	err = h.waitLog(hostLog, "no native host line with the origin and the root", origin(id), "root="+h.l.Root)
	if err != nil {
		return err
	}
	pass("host log")

	if err := h.pressCancel(pid, portLog, pass); err != nil {
		return h.saveWindow(pid, err)
	}

	if err := h.Stop(true); err != nil {
		return err
	}
	pass("real pids unchanged")
	return nil
}

// pressCancel is the proof of the self-test: a press of Cancel on the real debugger
// bar gives detach:canceled_by_user in the port log.
func (h *Harness) pressCancel(pid int, portLog string, pass func(string)) error {
	if err := h.waitLog(portLog, "no attached line in the port log", "attached"); err != nil {
		return err
	}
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
func (h *Harness) saveWindow(pid int, failure error) error {
	base := filepath.Join(h.l.Gate(), "selftest-failure")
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

// barTexts returns the text of each bar in a uidrive list, or "none" if the list has
// no bar. So a failure names a bar that shows in place of the debugger bar.
func barTexts(list string) string {
	var texts []string
	barDepth, bars := -1, 0
	for _, line := range strings.Split(list, "\n") {
		depth := lineDepth(line)
		switch {
		case strings.Contains(line, `AXTitle="Infobar"`):
			barDepth = depth
			bars++
		case barDepth >= 0 && depth <= barDepth:
			barDepth = -1
		case barDepth >= 0 && strings.Contains(line, "role=AXStaticText"):
			if _, value, ok := strings.Cut(line, "AXValue="); ok {
				value, _, _ = strings.Cut(value, " frame=")
				value, _, _ = strings.Cut(value, " AXHelp=") // The one text after AXValue.
				texts = append(texts, value)
			}
		}
	}
	switch {
	case len(texts) > 0:
		return strings.Join(texts, ", ")
	case bars > 0:
		return fmt.Sprintf("%d with no text", bars)
	}
	return "none"
}

// lineDepth reads depth=N of a uidrive line, and -1 if the line has none.
func lineDepth(line string) int {
	depth := -1
	if _, rest, ok := strings.Cut(line, " depth="); ok {
		fmt.Sscan(rest, &depth)
	}
	return depth
}

// waitLog polls a log until it has every text.
func (h *Harness) waitLog(path, what string, texts ...string) error {
	return h.poll(selfTestWait, what, func() (bool, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return false, nil // Chrome starts the host when it is ready.
		}
		for _, text := range texts {
			if !bytes.Contains(data, []byte(text)) {
				return false, nil
			}
		}
		return true, nil
	})
}

// writeStubHost writes the registration file and the host script of the stub host.
// install.Register does not fit: it holds the name and origin of the real host.
func writeStubHost(l Layout, id, hostLog, portLog string) error {
	script := filepath.Join(l.Gate(), "host.sh")
	body := fmt.Sprintf("#!/bin/sh\n"+
		"echo \"argv=$* parent=$(ps -o command= -p $PPID) root=$%s\" >> %s\n"+
		"cat >> %s\n", EnvRoot, shellQuote(hostLog), shellQuote(portLog))
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		return fmt.Errorf("scratch: host script: %w", err)
	}
	manifest, err := json.MarshalIndent(map[string]any{
		"name":            stubHost,
		"description":     "Gate self-test host",
		"path":            script,
		"type":            "stdio",
		"allowed_origins": []string{origin(id)},
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("scratch: host manifest: %w", err)
	}
	dir := filepath.Join(l.Data(), "NativeMessagingHosts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("scratch: host folder: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, stubHost+".json"), manifest, 0o600); err != nil {
		return fmt.Errorf("scratch: host manifest: %w", err)
	}
	return nil
}
