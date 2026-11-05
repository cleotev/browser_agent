package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	budgetTokens = 3000
	tokenMethod  = "bytes/4 rounded up"

	// seamName is in a tagged lba only, as TestReleaseBinaryHasNoHarnessStrings
	// checks. An untagged lba ignores the temporary root and uses the real socket
	// and audit folders, so toolsize must not run one.
	seamName = "LBA_TEST_CHROME_HOME"
	rootName = "LBA_TEST_ROOT"

	methodToolsList = "tools/list"
	callList        = `[{"method":"` + methodToolsList + `"}]`

	screenshotTool = "screenshot"
	maxDetail      = 500 // Bytes of child stderr in a failure line.
)

//go:embed drafts.json
var draftsFile []byte

// toolEntry is one tool of a list, with the byte length of its object.
type toolEntry struct {
	name string
	size int
}

// toolList is the measured list. size is the byte length of the JSON-RPC result.
type toolList struct {
	size  int
	tools []toolEntry
}

// projection is the measured list with drafts added.
type projection struct {
	label string
	tools int
	size  int
}

func (p projection) tokens() int { return tokens(p.size) }

// over reports a list past rule R5, which keeps the list under the budget. So a list
// of exactly budgetTokens is over.
func (p projection) over() bool { return p.tokens() >= budgetTokens }

// tokens returns the estimate of budget rule R5 for n bytes.
func tokens(n int) int { return (n + 3) / 4 }

func runToolsize(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("toolsize", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	lba := flags.String("lba", "", "")
	probe := flags.String("probe", "", "")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *lba == "" || *probe == "" {
		return usageExit(stderr)
	}
	if err := toolsize(*lba, *probe, stdout); err != nil {
		return fail(stderr, "toolsize", err)
	}
	return 0
}

// toolsize measures lba and writes the report.
func toolsize(lba, probe string, stdout io.Writer) error {
	drafts, err := loadDrafts(draftsFile)
	if err != nil {
		return err
	}
	measured, err := measure(lba, probe)
	if err != nil {
		return err
	}
	return writeReport(stdout, measured, drafts)
}

// measure runs one tools/list on lba and returns the list. It refuses an untagged
// lba before it runs it. Both paths become absolute, because a bare name would
// pass the check on a file here and then run a program from PATH.
func measure(lba, probe string) (toolList, error) {
	lba, err := filepath.Abs(lba)
	if err != nil {
		return toolList{}, err
	}
	probe, err = filepath.Abs(probe)
	if err != nil {
		return toolList{}, err
	}
	data, err := os.ReadFile(lba)
	if err != nil {
		return toolList{}, err
	}
	if !bytes.Contains(data, []byte(seamName)) {
		return toolList{}, fmt.Errorf("%s has no %s: build it with the tag lbatest", lba, seamName)
	}

	root, err := os.MkdirTemp("", "lg") // Short, for the socket path.
	if err != nil {
		return toolList{}, err
	}
	defer os.RemoveAll(root)
	calls := filepath.Join(root, "calls.json")
	if err := os.WriteFile(calls, []byte(callList), 0o600); err != nil {
		return toolList{}, err
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.Command(probe, "--calls", calls, "--", lba, "mcp")
	cmd.Env = append(repo.EnvWithout("LBA_HOME", rootName, seamName), rootName+"="+root, seamName+"=")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		detail := audit.CutText(strings.TrimSpace(stderr.String()), maxDetail)
		return toolList{}, fmt.Errorf("probe: %v: %s", err, detail)
	}
	return parseProbe(stdout.Bytes())
}

// parseProbe returns the list in the output of probe. Each size counts the bytes
// of the reply, so it counts what a client gets.
func parseProbe(output []byte) (toolList, error) {
	reply, err := findReply(output)
	if err != nil {
		return toolList{}, err
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(reply), &envelope); err != nil {
		return toolList{}, fmt.Errorf("%s reply: %w", methodToolsList, err)
	}
	var result struct {
		Tools []json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return toolList{}, fmt.Errorf("%s result: %w", methodToolsList, err)
	}
	list := toolList{size: len(envelope.Result)}
	for i, raw := range result.Tools {
		name, err := toolName(raw)
		if err != nil {
			return toolList{}, fmt.Errorf("%s tool %d: %w", methodToolsList, i+1, err)
		}
		list.tools = append(list.tools, toolEntry{name, len(raw)})
	}
	return list, nil
}

// findReply returns the raw reply on the tools/list line of probe.
func findReply(output []byte) (string, error) {
	for line := range strings.Lines(string(output)) {
		var step struct {
			Kind   string `json:"kind"`
			Name   string `json:"name"`
			Status string `json:"status"`
			Raw    string `json:"raw"`
			Detail string `json:"detail"`
		}
		if err := json.Unmarshal([]byte(line), &step); err != nil {
			return "", fmt.Errorf("probe output: %w", err)
		}
		if step.Kind != "method" || step.Name != methodToolsList {
			continue
		}
		if step.Status != "result" {
			return "", fmt.Errorf("%s: status %s %s", methodToolsList, step.Status, step.Detail)
		}
		return step.Raw, nil
	}
	return "", fmt.Errorf("probe output has no %s line", methodToolsList)
}

// toolName returns the name in one tool object.
func toolName(raw json.RawMessage) (string, error) {
	var tool struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &tool); err != nil {
		return "", err
	}
	if tool.Name == "" {
		return "", errors.New("no name")
	}
	return tool.Name, nil
}

// loadDrafts returns the draft tools. Each size is the compact form, because
// that is what a client would get.
func loadDrafts(data []byte) ([]toolEntry, error) {
	var file struct {
		Note  string            `json:"note"`
		Tools []json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("drafts: %w", err)
	}
	if file.Note == "" {
		return nil, errors.New("drafts: no note")
	}
	var drafts []toolEntry
	for i, raw := range file.Tools {
		name, err := toolName(raw)
		if err != nil {
			return nil, fmt.Errorf("draft %d: %w", i+1, err)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return nil, fmt.Errorf("draft %s: %w", name, err)
		}
		drafts = append(drafts, toolEntry{name, compact.Len()})
	}
	return drafts, nil
}

// project returns the list with every draft, and with every draft but the
// screenshot tool, which spec section 5 rule 6 leaves off by default. A draft adds
// its object and one comma. A draft name in the measured list is an error,
// because that tool would count twice.
func project(measured toolList, drafts []toolEntry) ([]projection, error) {
	on := projection{label: "on", tools: len(measured.tools), size: measured.size}
	off := on
	off.label = "off"
	for _, draft := range drafts {
		if measured.has(draft.name) {
			return nil, fmt.Errorf("draft %s is also in the measured list", draft.name)
		}
		on.tools++
		on.size += draft.size + 1
		if draft.name != screenshotTool {
			off.tools++
			off.size += draft.size + 1
		}
	}
	return []projection{on, off}, nil
}

func (l toolList) has(name string) bool {
	return slices.ContainsFunc(l.tools, func(t toolEntry) bool { return t.name == name })
}

// checkM1 returns an error unless the names of l are exactly m1Tools.
func (l toolList) checkM1() error {
	var got []string
	for _, t := range l.tools {
		got = append(got, t.name)
	}
	slices.Sort(got)
	if want := slices.Sorted(slices.Values(m1Tools)); !slices.Equal(got, want) {
		return fmt.Errorf("%s returned %v, want %v", methodToolsList, got, want)
	}
	return nil
}

// writeReport checks the lists and writes the report. It writes nothing if a check
// fails, so a reader never gets a part of a report.
func writeReport(w io.Writer, measured toolList, drafts []toolEntry) error {
	projections, err := project(measured, drafts)
	if err != nil {
		return err
	}
	if err := measured.checkM1(); err != nil {
		return err
	}
	fmt.Fprintln(w, "method", tokenMethod)
	for _, t := range measured.tools {
		fmt.Fprintf(w, "tool %s bytes=%d tokens=%d\n", t.name, t.size, tokens(t.size))
	}
	fmt.Fprintf(w, "measured tools=%d bytes=%d tokens=%d\n", len(measured.tools), measured.size, tokens(measured.size))
	for _, t := range drafts {
		fmt.Fprintf(w, "draft %s bytes=%d tokens=%d\n", t.name, t.size, tokens(t.size))
	}
	var over []string
	for _, p := range projections {
		fmt.Fprintf(w, "projection screenshot=%s tools=%d bytes=%d tokens=%d over_budget=%t\n",
			p.label, p.tools, p.size, p.tokens(), p.over())
		if p.over() {
			over = append(over, fmt.Sprintf("screenshot=%s tokens=%d", p.label, p.tokens()))
		}
	}
	if len(over) > 0 {
		fmt.Fprintf(w, "REPORT before M2: not under the budget of %d tokens: %s\n", budgetTokens, strings.Join(over, ", "))
	}
	return nil
}
