package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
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
	devToolsFlag    = "--dev-tools"
	// evalJSLine is the config file of the runs with eval_js on, because the key
	// eval_js has no flag (D17).
	evalJSLine = "eval_js = true\n"
	maxDetail  = 500 // Bytes of child stderr in a failure line.
)

//go:embed drafts.json
var draftsFile []byte

// listKey names one tool list of D7 by its three switches.
type listKey struct{ shots, devTools, evalJS bool }

// allOn is the list with each switch on, the last of listKeys.
var allOn = listKey{shots: true, devTools: true, evalJS: true}

// listKeys are the eight lists of D7, in the order of the runs and of the report. The
// first two are the lists of M2.2. The first four run with no config file, so eval_js
// is on only in the last four.
var listKeys = []listKey{{}, {shots: true}, {devTools: true}, {shots: true, devTools: true},
	{evalJS: true}, {shots: true, evalJS: true}, {devTools: true, evalJS: true}, allOn}

// onOff returns the word of the report for a switch.
func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// label names the list in the report. The two lists with dev_tools and eval_js off
// keep the form of M2.2, so the row SIZE of M2.2 and the row UC32 of M2.1 read the
// same lines.
func (k listKey) label() string {
	if !k.devTools && !k.evalJS {
		return "screenshot=" + onOff(k.shots)
	}
	return fmt.Sprintf("screenshot=%s dev_tools=%s eval_js=%s", onOff(k.shots), onOff(k.devTools), onOff(k.evalJS))
}

// has reports whether a tool with the switch sw is in the list. A tool with the
// switch "" is in each list.
func (k listKey) has(sw string) bool {
	switch sw {
	case "":
		return true
	case "screenshots":
		return k.shots
	case "dev_tools":
		return k.devTools
	case "eval_js":
		return k.evalJS
	}
	return false
}

// args returns the flags of lba mcp for the list. eval_js has no flag, so measure
// turns it on through the config file.
func (k listKey) args() []string {
	var args []string
	if k.shots {
		args = append(args, screenshotsFlag)
	}
	if k.devTools {
		args = append(args, devToolsFlag)
	}
	return args
}

// realTool is one tool of lba with its switch: "" for a tool that is on by default,
// or the config key that puts it in the list.
type realTool struct{ name, sw string }

// realTools is every tool of lba, each with its switch. The table in internal/daemon
// is not exported. toolsize fails if lba returns any other list, and
// TestToolsizeRealList runs that check on a real lba. Each tool issue of M4 adds its
// row with its switch and removes its draft from drafts.json (AM42).
var realTools = []realTool{
	{"act", ""}, {"browser_launch", ""}, {"browser_status", ""}, {"clipboard", ""}, {"console_read", "dev_tools"},
	{"downloads_list", ""}, {"eval_js", "eval_js"}, {"file_upload", ""}, {"find", ""}, {"form_fill", ""}, {"hand_over", ""},
	{"navigate", ""}, {"network_read", "dev_tools"}, {"page_text", ""}, {"read_page", ""}, {"record_gif", "dev_tools"},
	{screenshotTool, "screenshots"}, {"tab_add", ""}, {"tab_close", ""}, {"tab_list", ""}, {"tab_open", ""}, {"wait_for", ""},
}

// toolsIn returns the names of the tools of realTools that are in the list k.
func toolsIn(k listKey) []string {
	var names []string
	for _, t := range realTools {
		if k.has(t.sw) {
			names = append(names, t.name)
		}
	}
	return names
}

// offTools returns the default list, with each switch off.
func offTools() []string { return toolsIn(listKey{}) }

// shotTools returns the list with the screenshots on and each other switch off.
func shotTools() []string { return toolsIn(listKey{shots: true}) }

// allTools returns the list with each switch on.
func allTools() []string { return toolsIn(allOn) }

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

// draftTool is a draft tool with its switch: "", "dev_tools", or "eval_js".
type draftTool struct {
	toolEntry
	sw string
}

// drafts are the tools and the fields that lba does not have yet.
type drafts struct {
	tools  []draftTool
	fields []fieldDraft
}

// projection is a measured list: in toolsize with the drafts added, and in
// clientsize a part of a captured list as it is.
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
	lists, err := measure(lba, probe)
	if err != nil {
		return err
	}
	return writeReport(stdout, lists, d)
}

// measure runs one tools/list for each list of listKeys, in one temporary root, and
// returns the lists in that order. screenshots and dev_tools go on as flags of lba
// mcp. eval_js goes on through the config file of the root, which lba reads at
// <root>/config/config under LBA_TEST_ROOT (internal/paths). It refuses an untagged
// lba before it runs it. Both paths become absolute, because a bare name would pass
// the check on a file here and then run a program from PATH.
func measure(lba, probe string) ([]toolList, error) {
	lba, err := filepath.Abs(lba)
	if err != nil {
		return nil, err
	}
	if probe, err = filepath.Abs(probe); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(lba)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(data, []byte(seamName)) {
		return nil, fmt.Errorf("%s has no %s: build it with the tag lbatest", lba, seamName)
	}

	root, err := os.MkdirTemp("", "lg") // Short, for the socket path.
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	calls := filepath.Join(root, "calls.json")
	if err := os.WriteFile(calls, []byte(callList), 0o600); err != nil {
		return nil, err
	}
	var lists []toolList
	for _, k := range listKeys {
		if err := setEvalJS(root, k.evalJS); err != nil {
			return nil, err
		}
		list, err := probeList(probe, calls, root, append([]string{lba, "mcp"}, k.args()...)...)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k.label(), err)
		}
		lists = append(lists, list)
	}
	return lists, nil
}

// setEvalJS writes the config file of root with the line eval_js = true if on, and
// else removes it, so the file is there for each run with eval_js on and for no other.
func setEvalJS(root string, on bool) error {
	dir := filepath.Join(root, "config")
	path := filepath.Join(dir, "config")
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(evalJSLine), 0o600)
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
// compact form. Each item of tools is {switch, tool}: the size is of tool only, so
// the switch adds no byte.
func loadDrafts(data []byte) (drafts, error) {
	var file struct {
		Note  string `json:"note"`
		Tools []struct {
			Switch string          `json:"switch"`
			Tool   json.RawMessage `json:"tool"`
		} `json:"tools"`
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
	for i, item := range file.Tools {
		// A null tool decodes as the text null, which is no tool either.
		if len(item.Tool) == 0 || string(item.Tool) == "null" {
			return drafts{}, fmt.Errorf("draft %d: no tool", i+1)
		}
		tool, err := parseTool(item.Tool)
		if err != nil {
			return drafts{}, fmt.Errorf("draft %d: %w", i+1, err)
		}
		if !slices.Contains([]string{"", "dev_tools", "eval_js"}, item.Switch) {
			return drafts{}, fmt.Errorf(`draft %s: switch %q is not "", "dev_tools", or "eval_js"`, tool.Name, item.Switch)
		}
		size, err := compactSize(item.Tool)
		if err != nil {
			return drafts{}, fmt.Errorf("draft %s: %w", tool.Name, err)
		}
		d.tools = append(d.tools, draftTool{toolEntry{tool.Name, size}, item.Switch})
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
		return fmt.Errorf("%s: %s returned %v, want %v", label, methodToolsList, got, want)
	}
	return nil
}

// checkLists returns an error unless each list of listKeys has exactly the tools of
// realTools whose switch is on in it, and each tool has one size in each list.
func checkLists(lists []toolList) error {
	if len(lists) != len(listKeys) {
		return fmt.Errorf("%d lists, want %d", len(lists), len(listKeys))
	}
	for i, k := range listKeys {
		if err := lists[i].checkNames(k.label(), toolsIn(k)); err != nil {
			return err
		}
	}
	first := map[string]int{} // The index of the first list with the tool.
	for i, l := range lists {
		for _, t := range l.tools {
			j, seen := first[t.name]
			if !seen {
				first[t.name] = i
				continue
			}
			if size := lists[j].sizeOf(t.name); size != t.size {
				return fmt.Errorf("tool %s has %d bytes with %s and %d bytes with %s",
					t.name, size, listKeys[j].label(), t.size, listKeys[i].label())
			}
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

// project returns each measured list, in the order of listKeys, with each draft
// whose switch is on in it. A draft tool adds its object and one comma. A field
// draft adds its size to each list that has its tool. A draft tool in a measured
// list is an error, because that tool would count twice, and so is a field draft
// that does not fit the list with each switch on.
func project(lists []toolList, d drafts) ([]projection, error) {
	var projections []projection
	for i, k := range listKeys {
		projections = append(projections, projection{k.label(), len(lists[i].tools), lists[i].size})
	}
	all := lists[slices.Index(listKeys, allOn)] // It has the tools of each list (checkLists).
	for _, t := range d.tools {
		if all.has(t.name) {
			return nil, fmt.Errorf("draft %s is also in the measured list", t.name)
		}
		for i, k := range listKeys {
			if k.has(t.sw) {
				projections[i].tools++
				projections[i].size += t.size + 1
			}
		}
	}
	for _, f := range d.fields {
		if err := all.checkField(f); err != nil {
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
// nothing if a check fails, so a reader never gets a part of a report. The tool lines
// are of the list with each switch on.
func writeReport(w io.Writer, lists []toolList, d drafts) error {
	if err := checkLists(lists); err != nil {
		return err
	}
	projections, err := project(lists, d)
	if err != nil {
		return err
	}
	fmt.Fprintln(w, "method", tokenMethod)
	for _, t := range lists[slices.Index(listKeys, allOn)].tools {
		fmt.Fprintf(w, "tool %s bytes=%d tokens=%d\n", t.name, t.size, tokens(t.size))
	}
	for i, k := range listKeys {
		fmt.Fprintf(w, "measured %s tools=%d bytes=%d tokens=%d\n",
			k.label(), len(lists[i].tools), lists[i].size, tokens(lists[i].size))
	}
	for _, t := range d.tools {
		fmt.Fprintf(w, "draft %s bytes=%d tokens=%d\n", t.name, t.size, tokens(t.size))
	}
	for _, f := range d.fields {
		fmt.Fprintf(w, "draft_field %s bytes=%d tokens=%d\n", f.label(), f.size, tokens(f.size))
	}
	var over []string
	for _, p := range projections {
		fmt.Fprintf(w, "projection %s tools=%d bytes=%d tokens=%d over_budget=%t\n",
			p.label, p.tools, p.size, p.tokens(), p.over())
		if p.over() {
			over = append(over, fmt.Sprintf("%s tokens=%d", p.label, p.tokens()))
		}
	}
	if len(over) > 0 {
		fmt.Fprintf(w, "REPORT before M2: not under the budget of %d tokens: %s\n", budgetTokens, strings.Join(over, ", "))
	}
	return nil
}
