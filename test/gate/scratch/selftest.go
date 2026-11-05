//go:build lbatest

package scratch

import (
	"bytes"
	"encoding/json"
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
	// StubHost is the native host of test/gate/stubext. It differs from
	// install.HostName, so the self-test never starts the real host.
	StubHost = "lba.gate.stub"

	selfTestWait = 30 * time.Second
	stubRel      = "test/gate/stubext"
)

// SelfTestLayout returns the folders of the self-test. They are apart from those of
// a script, so preflight never touches a run in progress.
func SelfTestLayout() (Layout, string) {
	base := filepath.Join(BaseDir(), "preflight")
	return Layout{Home: filepath.Join(base, "home"), Root: filepath.Join(base, "root")}, filepath.Join(base, "out")
}

// StubextDir returns the stub extension in the repository.
func StubextDir(flag string) (string, error) {
	if flag != "" {
		return flag, nil
	}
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
		return fmt.Errorf("%w (kept %s)", err, h.L.Home)
	}
	return nil
}

func (h *Harness) selfTest(stubext, out string, w io.Writer) error {
	pass := func(name string) { fmt.Fprintf(w, "PASS %s\n", name) }
	owner := os.Getpid()

	if err := h.Prepare(out); err != nil {
		return err
	}
	ext := filepath.Join(h.L.Gate(), "ext")
	if err := os.CopyFS(ext, os.DirFS(stubext)); err != nil {
		return fmt.Errorf("scratch: copy stubext: %w", err)
	}
	id, err := ManifestID(ext)
	if err != nil {
		return err
	}
	hostLog, portLog := filepath.Join(h.L.Gate(), "host.log"), filepath.Join(h.L.Gate(), "port.log")
	if err := writeStubHost(h.L, id, hostLog, portLog); err != nil {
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
	if lock, ok := ReadLock(h.L.Data()); !ok || lock != pid {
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

	origin := originStart + id + "/"
	err = h.waitLog(hostLog, "no native host line with the origin and the root", origin, "root="+h.L.Root)
	if err != nil {
		return err
	}
	pass("host log")

	if err := h.waitLog(portLog, "no attached line in the port log", "attached"); err != nil {
		return err
	}
	err = h.poll(selfTestWait, "no Cancel button", func() (bool, error) {
		err := h.Driver.Press(pid, "AXButton", "cancel")
		if err == nil {
			return true, nil
		}
		// The bar can take a moment to appear in the accessibility tree.
		return false, ignoreNoMatch(err)
	})
	if err != nil {
		return err
	}
	pass("Cancel press")

	if err := h.waitLog(portLog, "no detach line in the port log", "detach:canceled_by_user"); err != nil {
		return err
	}
	pass("detach:canceled_by_user")

	if err := h.Stop(true); err != nil {
		return err
	}
	pass("real pids unchanged")
	return nil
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
		"name":            StubHost,
		"description":     "Gate self-test host",
		"path":            script,
		"type":            "stdio",
		"allowed_origins": []string{originStart + id + "/"},
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("scratch: host manifest: %w", err)
	}
	dir := filepath.Join(l.Data(), "NativeMessagingHosts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("scratch: host folder: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, StubHost+".json"), manifest, 0o600); err != nil {
		return fmt.Errorf("scratch: host manifest: %w", err)
	}
	return nil
}
