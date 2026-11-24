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

	// screenshotTool is in the list only with the flag, by spec section 5 rule 6.
	screenshotTool  = "screenshot"
	screenshotsFlag = "--screenshots"
	maxDetail       = 500 // Bytes of child stderr in a failure line.
)

//go:embed drafts.json
var draftsFile []byte

// realTools is every tool of M2.2, the full P0 list, with the screenshots on. The
// table in internal/daemon is not exported. toolsize fails if lba returns any other
// list, and TestToolsizeRealList runs that check on a real lba.
var realTools = []string{
	"act", "browser_launch", "browser_status", "find", "hand_over", "navigate", "page_text",
	"read_page", "screenshot", "tab_add", "tab_close", "tab_list", "tab_open", "wait_for",
}

// offTools returns realTools without the screenshot tool: the default list.
func offTools() []string {
	return slices.DeleteFunc(slices.Clone(realTools), func(name string) bool { return name == screenshotTool })
}

// toolEntry is one tool of a list, with the byte length of its object.
type toolEntry struct {
	name string
	size int
}

// toolList is a measured list. size is the byte length of the JSON-RPC result.
// properties holds the input properties of each tool, for the field drafts.
type toolList struct {
	size       int
	tools      []toolEntry
	properties map[string]map[string]json.RawMessage
}

// fieldDraft is one draft field of a measured tool: a new value of the enum of a
// property, or a new property. size is the bytes it adds to the list.
type fieldDraft struct {
	tool, property string
	enum           string // The new value, or "" for a new property.
	size           int
}

// label names the field draft in the report.
func (f fieldDraft) label() string {
	if f.enum != "" {
		return f.tool + "." + f.property + "=" + f.enum
	}
	return f.tool + "." + f.property
}

// drafts are the tools and the fields that lba does not have yet. Since M2.2 (#247)
// lba has the full P0 list, so drafts.json has none, and each projection equals its
// measured list.
type drafts struct {
	tools  []toolEntry
	fields []fieldDraft
}

// projection is a measured list with the drafts added.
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
	d, err := loadDrafts(draftsFile)
	if err != nil {
		return err
	}
	on, off, err := measure(lba, probe)
	if err != nil {
		return err
	}
	return writeReport(stdout, on, off, d)
}

// measure runs one tools/list on lba mcp, then one on lba mcp --screenshots, in
// one temporary root, and returns the list with the screenshots on and the list
// with them off. It refuses an untagged lba before it runs it. Both paths become
// absolute, because a bare name would pass the check on a file here and then run
// a program from PATH.
func measure(lba, probe string) (on, off toolList, err error) {
	if lba, err = filepath.Abs(lba); err != nil {
		return on, off, err
	}
	if probe, err = filepath.Abs(probe); err != nil {
		return on, off, err
	}
	data, err := os.ReadFile(lba)
	if err != nil {
		return on, off, err
	}
	if !bytes.Contains(data, []byte(seamName)) {
		return on, off, fmt.Errorf("%s has no %s: build it with the tag lbatest", lba, seamName)
	}

	root, err := os.MkdirTemp("", "lg") // Short, for the socket path.
	if err != nil {
		return on, off, err
	}
	defer os.RemoveAll(root)
	calls := filepath.Join(root, "calls.json")
	if err := os.WriteFile(calls, []byte(callList), 0o600); err != nil {
		return on, off, err
	}
	if off, err = probeList(probe, calls, root, lba, "mcp"); err != nil {
		return on, off, fmt.Errorf("screenshot=off: %w", err)
	}
	if on, err = probeList(probe, calls, root, lba, "mcp", screenshotsFlag); err != nil {
		return on, off, fmt.Errorf("screenshot=on: %w", err)
	}
	return on, off, nil
}

// probeList runs the probe on one lba command in root and returns the list.
func probeList(probe, calls, root string, command ...string) (toolList, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(probe, append([]string{"--calls", calls, "--"}, command...)...)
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
	list := toolList{size: len(envelope.Result), properties: map[string]map[string]json.RawMessage{}}
	for i, raw := range result.Tools {
		tool, err := parseTool(raw)
		if err != nil {
			return toolList{}, fmt.Errorf("%s tool %d: %w", methodToolsList, i+1, err)
		}
		list.tools = append(list.tools, toolEntry{tool.Name, len(raw)})
		list.properties[tool.Name] = tool.InputSchema.Properties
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

// toolObject is the part of one tool object that toolsize reads.
type toolObject struct {
	Name        string `json:"name"`
	InputSchema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	} `json:"inputSchema"`
}

// parseTool returns the name and the properties of one tool object.
func parseTool(raw json.RawMessage) (toolObject, error) {
	var tool toolObject
	if err := json.Unmarshal(raw, &tool); err != nil {
		return tool, err
	}
	if tool.Name == "" {
		return tool, errors.New("no name")
	}
	return tool, nil
}

// compactSize returns the byte length of raw in compact form, because that is what
// a client would get.
func compactSize(raw json.RawMessage) (int, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return 0, err
	}
	return compact.Len(), nil
}

// loadDrafts returns the draft tools and the field drafts, each with its size in
// compact form.
func loadDrafts(data []byte) (drafts, error) {
	var file struct {
		Note   string            `json:"note"`
		Tools  []json.RawMessage `json:"tools"`
		Fields []struct {
			Tool     string          `json:"tool"`
			Property string          `json:"property"`
			Enum     json.RawMessage `json:"enum"`
			Schema   json.RawMessage `json:"schema"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return drafts{}, fmt.Errorf("drafts: %w", err)
	}
	if file.Note == "" {
		return drafts{}, errors.New("drafts: no note")
	}
	var d drafts
	for i, raw := range file.Tools {
		tool, err := parseTool(raw)
		if err != nil {
			return drafts{}, fmt.Errorf("draft %d: %w", i+1, err)
		}
		size, err := compactSize(raw)
		if err != nil {
			return drafts{}, fmt.Errorf("draft %s: %w", tool.Name, err)
		}
		d.tools = append(d.tools, toolEntry{tool.Name, size})
	}
	for i, f := range file.Fields {
		field, err := newFieldDraft(f.Tool, f.Property, f.Enum, f.Schema)
		if err != nil {
			return drafts{}, fmt.Errorf("draft_field %d: %w", i+1, err)
		}
		d.fields = append(d.fields, field)
	}
	return d, nil
}

// newFieldDraft returns a field draft with the bytes that it adds to compact JSON.
// A new enum value adds itself and one comma. A new property adds its quoted name,
// one colon, its schema, and one comma.
func newFieldDraft(tool, property string, enum, schema json.RawMessage) (fieldDraft, error) {
	f := fieldDraft{tool: tool, property: property}
	switch {
	case tool == "":
		return f, errors.New("no tool")
	case property == "":
		return f, errors.New("no property")
	case (enum == nil) == (schema == nil):
		return f, errors.New("want one of enum and schema")
	case enum != nil:
		if err := json.Unmarshal(enum, &f.enum); err != nil || f.enum == "" {
			return f, errors.New("enum is empty or not a string")
		}
		size, err := compactSize(enum)
		if err != nil {
			return f, err
		}
		f.size = size + 1
	default:
		var object map[string]json.RawMessage
		if err := json.Unmarshal(schema, &object); err != nil || object == nil {
			return f, errors.New("schema is not an object")
		}
		size, err := compactSize(schema)
		if err != nil {
			return f, err
		}
		name, err := json.Marshal(property)
		if err != nil {
			return f, err
		}
		f.size = len(name) + 1 + size + 1
	}
	return f, nil
}

func (l toolList) has(name string) bool { return l.sizeOf(name) >= 0 }

// sizeOf returns the size of the first tool of that name, or -1.
func (l toolList) sizeOf(name string) int {
	if i := slices.IndexFunc(l.tools, func(t toolEntry) bool { return t.name == name }); i >= 0 {
		return l.tools[i].size
	}
	return -1
}

// checkNames returns an error unless the names of l are exactly want.
func (l toolList) checkNames(label string, want []string) error {
	var got []string
	for _, t := range l.tools {
		got = append(got, t.name)
	}
	slices.Sort(got)
	if want := slices.Sorted(slices.Values(want)); !slices.Equal(got, want) {
		return fmt.Errorf("screenshot=%s: %s returned %v, want %v", label, methodToolsList, got, want)
	}
	return nil
}

// checkLists returns an error unless on has exactly realTools, and off has the
// same tools but the screenshot tool, each with the same size as in on.
func checkLists(on, off toolList) error {
	if err := on.checkNames("on", realTools); err != nil {
		return err
	}
	if err := off.checkNames("off", offTools()); err != nil {
		return err
	}
	for _, t := range off.tools {
		if size := on.sizeOf(t.name); size != t.size {
			return fmt.Errorf("tool %s has %d bytes with screenshot=off and %d bytes with screenshot=on", t.name, t.size, size)
		}
	}
	return nil
}

// checkField returns an error unless f fits l: the tool is in l, and the enum value
// is new to the enum of the property, or the property is new to the tool.
func (l toolList) checkField(f fieldDraft) error {
	properties, ok := l.properties[f.tool]
	if !ok {
		return fmt.Errorf("draft_field %s: the measured list has no tool %s", f.label(), f.tool)
	}
	property, has := properties[f.property]
	if f.enum == "" {
		if has {
			return fmt.Errorf("draft_field %s: %s already has %s", f.label(), f.tool, f.property)
		}
		return nil
	}
	var schema struct {
		Enum []string `json:"enum"`
	}
	if !has || json.Unmarshal(property, &schema) != nil || schema.Enum == nil {
		return fmt.Errorf("draft_field %s: %s.%s has no enum", f.label(), f.tool, f.property)
	}
	if slices.Contains(schema.Enum, f.enum) {
		return fmt.Errorf("draft_field %s: the enum already has %s", f.label(), f.enum)
	}
	return nil
}

// project returns each measured list with every draft. A draft tool adds its
// object and one comma. A field draft adds its size to each list that has its tool.
// A draft tool in the measured list is an error, because that tool would count
// twice, and so is a field draft that does not fit.
func project(on, off toolList, d drafts) ([]projection, error) {
	lists := []toolList{on, off}
	projections := []projection{{"on", len(on.tools), on.size}, {"off", len(off.tools), off.size}}
	for _, t := range d.tools {
		if on.has(t.name) {
			return nil, fmt.Errorf("draft %s is also in the measured list", t.name)
		}
		for i := range projections {
			projections[i].tools++
			projections[i].size += t.size + 1
		}
	}
	for _, f := range d.fields {
		if err := on.checkField(f); err != nil {
			return nil, err
		}
		for i, l := range lists {
			if l.has(f.tool) {
				projections[i].size += f.size
			}
		}
	}
	return projections, nil
}

// writeReport checks the lists and the drafts, and writes the report. It writes
// nothing if a check fails, so a reader never gets a part of a report.
func writeReport(w io.Writer, on, off toolList, d drafts) error {
	if err := checkLists(on, off); err != nil {
		return err
	}
	projections, err := project(on, off, d)
	if err != nil {
		return err
	}
	fmt.Fprintln(w, "method", tokenMethod)
	for _, t := range on.tools {
		fmt.Fprintf(w, "tool %s bytes=%d tokens=%d\n", t.name, t.size, tokens(t.size))
	}
	for _, m := range []struct {
		label string
		list  toolList
	}{{"off", off}, {"on", on}} {
		fmt.Fprintf(w, "measured screenshot=%s tools=%d bytes=%d tokens=%d\n",
			m.label, len(m.list.tools), m.list.size, tokens(m.list.size))
	}
	for _, t := range d.tools {
		fmt.Fprintf(w, "draft %s bytes=%d tokens=%d\n", t.name, t.size, tokens(t.size))
	}
	for _, f := range d.fields {
		fmt.Fprintf(w, "draft_field %s bytes=%d tokens=%d\n", f.label(), f.size, tokens(f.size))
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
