//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/test/gate/scratch"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// This file holds the tool list of a run (#360): one tools/list on an lba mcp with the
// flags of the run, in a temporary root of its own (ruling R20), and the compare of
// the needs of a task with that list.

const (
	toolsFile   = "tools.json"
	toolsClient = "clientrun-tools" // The client name of the lba mcp of the tools/list call.
	toolsDetail = 500               // Bytes of the stderr of probe in a failure.
	toolsCalls  = `[{"method":"tools/list"}]`
)

// listTools sends one tools/list to an lba mcp and returns the raw reply line. The lba
// mcp runs in a new temporary root with a short path, which the call removes at its
// end, and with an empty LBA_TEST_CHROME_HOME: so its audit file and its socket are in
// that root, and never in the root of the session or in the real state folder (ruling
// R20). The arguments are those of a client template, mcp and a client name, and the
// config file of the session root, if it has one, goes into the temporary root, so
// the list is the list of the run. Screenshots are off in each run. devTools adds
// --dev-tools to the arguments, for a real-profile run with dev_tools on (#423). The
// form is that of measure in test/investigate/toolsize.go, which is package main and
// cannot be imported.
func listTools(lba, probe, sessionRoot string, devTools bool, logf func(string, ...any)) ([]byte, toolSet, error) {
	fail := func(err error) ([]byte, toolSet, error) { return nil, toolSet{}, err }
	// An lba with no tag lbatest ignores LBA_TEST_ROOT and would write to the real
	// state folder, so each call checks the tag (ruling R20).
	if err := needTag(lba); err != nil {
		return fail(err)
	}
	root, err := os.MkdirTemp("", "lc") // Short, for the socket path.
	if err != nil {
		return fail(err)
	}
	defer func() {
		err := os.RemoveAll(root)
		_, statErr := os.Stat(root)
		logf("tools/list: the temporary root %s is removed: %v, stat after: %v", root, err, statErr)
	}()
	if sessionRoot != "" {
		data, err := os.ReadFile(filepath.Join(sessionRoot, "config", "config"))
		switch {
		case err == nil:
			if err := os.MkdirAll(filepath.Join(root, "config"), 0o700); err != nil {
				return fail(err)
			}
			if err := os.WriteFile(filepath.Join(root, "config", "config"), data, 0o600); err != nil {
				return fail(err)
			}
		case !errors.Is(err, fs.ErrNotExist):
			return fail(err)
		}
	}
	calls := filepath.Join(root, "calls.json")
	if err := os.WriteFile(calls, []byte(toolsCalls), 0o600); err != nil {
		return fail(err)
	}
	args := []string{"--calls", calls, "--", lba, "mcp", "--client-name", toolsClient}
	if devTools {
		// The lba of a real-profile run reads dev_tools = true from the config of the
		// person, which this root does not have (#423, AM61).
		args = append(args, "--dev-tools")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(probe, args...)
	cmd.Env = append(repo.EnvWithout("LBA_HOME", scratch.EnvRoot, scratch.EnvHome, scratch.EnvOut),
		scratch.EnvRoot+"="+root, scratch.EnvHome+"=")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fail(fmt.Errorf("tools/list: probe: %v: %s", err, audit.CutText(strings.TrimSpace(stderr.String()), toolsDetail)))
	}
	reply, err := toolsReply(stdout.Bytes())
	if err != nil {
		return fail(fmt.Errorf("tools/list: %v", err))
	}
	ts, err := parseTools(reply)
	if err != nil {
		return fail(fmt.Errorf("tools/list: %v", err))
	}
	return reply, ts, nil
}

// toolsReply returns the raw reply on the tools/list line of probe.
func toolsReply(output []byte) ([]byte, error) {
	for line := range strings.Lines(string(output)) {
		var step probeLine
		if err := json.Unmarshal([]byte(line), &step); err != nil {
			return nil, fmt.Errorf("probe output: %v", err)
		}
		if step.Kind != "method" || step.Name != "tools/list" {
			continue
		}
		if step.Status != "result" {
			return nil, fmt.Errorf("status %s %s", step.Status, step.Detail)
		}
		return []byte(step.Raw), nil
	}
	return nil, errors.New("the probe output has no tools/list line")
}

// toolSet is the tool list of a run: the tool names, and the actions of act.
type toolSet struct {
	names   []string
	actions []string
}

// parseTools reads a tools/list reply: result.tools[].name, and the enum of the input
// field action of act (internal/daemon/tools.go).
func parseTools(reply []byte) (toolSet, error) {
	var r struct {
		Result *struct {
			Tools []struct {
				Name        string `json:"name"`
				InputSchema struct {
					Properties map[string]struct {
						Enum []string `json:"enum"`
					} `json:"properties"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(reply, &r); err != nil {
		return toolSet{}, fmt.Errorf("the reply is no JSON object: %v", err)
	}
	if r.Result == nil || len(r.Result.Tools) == 0 {
		return toolSet{}, errors.New("the reply has no result.tools")
	}
	var ts toolSet
	for _, tool := range r.Result.Tools {
		ts.names = append(ts.names, tool.Name)
		if tool.Name == "act" {
			ts.actions = tool.InputSchema.Properties["action"].Enum
		}
	}
	return ts, nil
}

// missingNeeds returns each entry of needs that the tool list does not have: a tool
// name that no tool has, or act:<action> with an action that the enum of act has not.
func missingNeeds(needs []string, ts toolSet) []string {
	var missing []string
	for _, need := range needs {
		has := slices.Contains(ts.names, need)
		if action, ok := strings.CutPrefix(need, "act:"); ok {
			has = slices.Contains(ts.names, "act") && slices.Contains(ts.actions, action)
		}
		if !has {
			missing = append(missing, need)
		}
	}
	return missing
}

// hasNeeds reports whether a planned task has needs, so that a run calls tools/list.
func hasNeeds(plan []*planned) bool {
	return slices.ContainsFunc(plan, func(p *planned) bool { return len(p.task.Needs) > 0 })
}

// planTools sends the one tools/list of a dry run, when a planned task has needs, and
// returns its tool set (empty with no such task).
func (r *runner) planTools(plan []*planned) (toolSet, error) {
	if !hasNeeds(plan) {
		return toolSet{}, nil
	}
	_, ts, err := listTools(r.toolsLba, filepath.Join(r.bin, "probe"), "", r.o.devTools, func(string, ...any) {})
	return ts, err
}
