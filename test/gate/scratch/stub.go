//go:build lbatest

package scratch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// The self-test and the bar study each run an extension of the harness that talks to
// the stub host, in folders of their own. This file holds what they share.

// stubHost is the native host of the harness extensions. It differs from
// install.HostName, so neither flow ever starts the real host.
const stubHost = "lba.gate.stub"

// namedLayout returns the home, root, and output folders of a flow, apart from those of
// a script and of each other flow, so the flow never touches a run in progress.
func namedLayout(name string) (Layout, string) {
	base := filepath.Join(baseDir(), name)
	return Layout{Home: filepath.Join(base, "home"), Root: filepath.Join(base, "root")}, filepath.Join(base, "out")
}

// repoDir returns a folder of the repository.
func repoDir(rel string) (string, error) {
	root, err := repo.Root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, rel), nil
}

// keepOnFailure runs a flow that starts scratch Chromes. A failure stops the scratch
// pids, keeps the home, and names it in the error.
func (h *Harness) keepOnFailure(flow func() error) error {
	if err := flow(); err != nil {
		if stopErr := h.stopSettled(everyRecord); stopErr != nil {
			h.logf("stop: %v", stopErr)
		}
		return fmt.Errorf("%w (kept %s)", err, h.l.Home)
	}
	return nil
}

// stubLogs are the two logs of the stub host: one line for each start of the host,
// and the native messages of the worker.
type stubLogs struct{ host, port string }

// installStub prepares the folders, copies the extension in src, writes the stub host,
// and runs setup with o. It returns the extension ID and the logs.
func (h *Harness) installStub(src, out string, o SetupOptions) (string, stubLogs, error) {
	if err := h.Prepare(out); err != nil {
		return "", stubLogs{}, err
	}
	o.Ext = filepath.Join(h.l.Gate(), "ext")
	if err := os.CopyFS(o.Ext, os.DirFS(src)); err != nil {
		return "", stubLogs{}, fmt.Errorf("scratch: copy %s: %w", filepath.Base(src), err)
	}
	id, err := manifestID(o.Ext)
	if err != nil {
		return "", stubLogs{}, err
	}
	logs := stubLogs{host: filepath.Join(h.l.Gate(), "host.log"), port: filepath.Join(h.l.Gate(), "port.log")}
	if err := writeStubHost(h.l, id, logs); err != nil {
		return "", stubLogs{}, err
	}
	if _, err := h.Setup(o); err != nil {
		return "", stubLogs{}, err
	}
	return id, logs, nil
}

// startStub clears the logs, so no line of an earlier Chrome counts, and starts Chrome
// on the default profile. The lock must name the pid.
func (h *Harness) startStub(logs stubLogs, owner int) (int, error) {
	for _, log := range []string{logs.host, logs.port} {
		if err := os.RemoveAll(log); err != nil {
			return 0, fmt.Errorf("scratch: clear log: %w", err)
		}
	}
	pid, err := h.Start(DefaultProfile, owner)
	if err != nil {
		return 0, err
	}
	if !h.lockNames(pid) {
		return 0, fmt.Errorf("scratch: the lock does not name pid %d", pid)
	}
	return pid, nil
}

// nativeFrames returns the JSON bodies of a log of native messages. A cut frame at
// the end is left out.
func nativeFrames(data []byte) [][]byte {
	var frames [][]byte
	r := bytes.NewReader(data)
	for {
		body, err := proto.ReadNative(r)
		if err != nil {
			return frames
		}
		frames = append(frames, body)
	}
}

// workerLine is one message of a harness worker. Only the bar study worker sends T.
type workerLine struct {
	M string `json:"m"`
	T int64  `json:"t"`
}

// workerMessages returns the m of each worker line of a port log that parses.
func workerMessages(data []byte) []string {
	var list []string
	for _, body := range nativeFrames(data) {
		var line workerLine
		if json.Unmarshal(body, &line) == nil {
			list = append(list, line.M)
		}
	}
	return list
}

// attachedLine reports whether a worker line of the port log is "attached" or starts
// with "attached ". A line that only holds the word, as an error text can, does not
// count (#165).
func attachedLine(data []byte) bool {
	return slices.ContainsFunc(workerMessages(data), func(m string) bool {
		return m == "attached" || strings.HasPrefix(m, "attached ")
	})
}

// startLine returns the first worker line of the port log that names the start of the
// run, or "no startup line".
func startLine(data []byte) string {
	for _, m := range workerMessages(data) {
		if strings.HasPrefix(m, "startup") {
			return m
		}
	}
	return "no startup line"
}

// waitAttached polls the port log until it has the attached line, and returns the log
// as it read it last.
func (h *Harness) waitAttached(portLog string) ([]byte, error) {
	return h.waitLogFor(portLog, "no attached line in the port log", attachedLine)
}

// writeStubHost writes the registration file and the host script of the stub host.
// install.Register does not fit: it holds the name and origin of the real host.
func writeStubHost(l Layout, id string, logs stubLogs) error {
	script := filepath.Join(l.Gate(), "host.sh")
	body := fmt.Sprintf("#!/bin/sh\n"+
		"echo \"argv=$* parent=$(ps -o command= -p $PPID) root=$%s\" >> %s\n"+
		"cat >> %s\n", EnvRoot, shellQuote(logs.host), shellQuote(logs.port))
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
