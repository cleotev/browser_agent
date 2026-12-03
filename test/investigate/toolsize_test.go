package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// builtDir holds the real lba and probe, if a test built them.
var builtDir string

// TestMain removes builtDir, which outlives every test that uses the binaries.
func TestMain(m *testing.M) {
	code := m.Run()
	os.RemoveAll(builtDir)
	os.Exit(code)
}

// realBins builds the tagged lba and the probe on the first call.
var realBins = sync.OnceValues(func() ([2]string, error) {
	dir, err := os.MkdirTemp("", "li")
	if err != nil {
		return [2]string{}, err
	}
	builtDir = dir
	lba, err := repo.Build(dir, "./cmd/lba", "lbatest")
	if err != nil {
		return [2]string{}, err
	}
	probe, err := repo.Build(dir, "./test/probe")
	return [2]string{lba, probe}, err
})

// shortTemp points TMPDIR at a new short folder and returns it. The temporary root
// goes under it, so the test can see that the root is gone, and a t.TempDir path
// is too long for the socket.
func shortTemp(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lh")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("TMPDIR", dir)
	return dir
}

// wantEmpty fails the test if dir holds anything.
func wantEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%s still holds %v", dir, entries)
	}
}

// writeScript writes an executable shell script.
func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

// fakeBed is a stand-in lba and probe in one folder. Each logs its run, so a test
// can see that it ran or how it ran.
type fakeBed struct {
	dir, lba, probe string
}

// newFakeBed writes the scripts. Run N of the probe logs its arguments, its
// environment, and its call list to $0.args.N, $0.env.N, and $0.calls.N, and the
// config file of its root, if there is one, to $0.config.N. It prints replyOn if its
// arguments hold --screenshots, else replyOff, and exits with code. So the lists with
// dev_tools or eval_js on get the same replies, because no tool of lba has those
// switches yet. The lba holds the seam string only if tagged.
func newFakeBed(t *testing.T, tagged bool, replyOff, replyOn string, code int) fakeBed {
	t.Helper()
	dir := t.TempDir()
	bed := fakeBed{dir, filepath.Join(dir, "lba"), filepath.Join(dir, "probe")}
	body := `: > "$0.ran"`
	if tagged {
		body = "# " + seamName + "\n" + body
	}
	writeScript(t, bed.lba, body)
	for name, reply := range map[string]string{"reply.off": replyOff, "reply.on": replyOn} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(reply), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeScript(t, bed.probe, `n=1
while [ -e "$0.args.$n" ]; do n=$((n + 1)); done
printf '%s\n' "$@" > "$0.args.$n"
env > "$0.env.$n"
cat "$2" > "$0.calls.$n"
if [ -e "$LBA_TEST_ROOT/config/config" ]; then cp "$LBA_TEST_ROOT/config/config" "$0.config.$n"; fi
reply=off
for arg in "$@"; do
  if [ "$arg" = `+screenshotsFlag+` ]; then reply=on; fi
done
cat "$(dirname "$0")/reply.$reply"
echo probe-stderr-line >&2
exit `+strconv.Itoa(code))
	return bed
}

// args returns the toolsize arguments of the bed.
func (b fakeBed) args() []string { return []string{"toolsize", "--lba", b.lba, "--probe", b.probe} }

// ran reports whether the script at path ran.
func ran(path, mark string) bool {
	_, err := os.Stat(path + mark)
	return err == nil
}

// replyLine returns the probe line of a tools/list reply with this result.
func replyLine(t *testing.T, result string) string {
	t.Helper()
	raw := `{"jsonrpc":"2.0","id":2,"result":` + result + `}`
	line, err := json.Marshal(map[string]any{"step": 1, "kind": "method", "name": methodToolsList, "id": 2, "status": "result", "raw": raw})
	if err != nil {
		t.Fatal(err)
	}
	return string(line) + "\n"
}

// fakeTool returns a small tool object. For each enum field draft of the tool, it
// has that property with an empty enum, so the embedded drafts fit it.
func fakeTool(t *testing.T, name string) string {
	t.Helper()
	d, err := loadDrafts(draftsFile)
	if err != nil {
		t.Fatal(err)
	}
	properties := map[string]any{}
	for _, f := range d.fields {
		if f.tool == name && f.enum != "" {
			properties[f.property] = map[string]any{"enum": []string{}}
		}
	}
	if len(properties) == 0 {
		return `{"name":"` + name + `"}`
	}
	data, err := json.Marshal(map[string]any{"name": name, "inputSchema": map[string]any{"properties": properties}})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// resultOf returns a tools/list result with tools of these names.
func resultOf(t *testing.T, names []string) string {
	t.Helper()
	var tools []string
	for _, name := range names {
		tools = append(tools, fakeTool(t, name))
	}
	return `{"tools":[` + strings.Join(tools, ",") + `]}`
}

// goodReplies returns the probe lines of a good default list and of a good list
// with the screenshots on.
func goodReplies(t *testing.T) (off, on string) {
	t.Helper()
	return replyLine(t, resultOf(t, offTools())), replyLine(t, resultOf(t, toolsIn(listKey{shots: true})))
}

var (
	toolRow       = regexp.MustCompile(`^tool (\S+) bytes=(\d+) tokens=(\d+)$`)
	measuredRow   = regexp.MustCompile(`^measured (` + listLabel + `) tools=(\d+) bytes=(\d+) tokens=(\d+)$`)
	draftRow      = regexp.MustCompile(`^draft (\S+) bytes=(\d+) tokens=(\d+)$`)
	fieldRow      = regexp.MustCompile(`^draft_field ((\w+)\.\S+) bytes=(\d+) tokens=(\d+)$`)
	projectionRow = regexp.MustCompile(`^projection (` + listLabel + `) tools=(\d+) bytes=(\d+) tokens=(\d+) over_budget=(true|false)$`)
)

// listLabel matches the label of a list: the form of M2.2, or the form with the
// switches dev_tools and eval_js.
const listLabel = `screenshot=(?:on|off)(?: dev_tools=(?:on|off) eval_js=(?:on|off))?`

// wantTokens checks that the byte and token fields of a row agree, and that the
// row is under the budget of rule R5.
func wantTokens(t *testing.T, line, sizeText, tokenText string) (size int) {
	t.Helper()
	size, err := strconv.Atoi(sizeText)
	if err != nil {
		t.Fatal(err)
	}
	if want := strconv.Itoa(tokens(size)); tokenText != want {
		t.Errorf("%q: tokens = %s, want %s", line, tokenText, want)
	}
	if tokens(size) >= budgetTokens {
		t.Errorf("%q: not under the budget of %d tokens", line, budgetTokens)
	}
	return size
}

// TestToolsizeRealList runs the real tagged lba and the real probe. It keeps
// realTools equal to what lba mcp returns with each switch on, each projection equal
// to the sum of its rows with the drafts whose switch is on, and every row under the
// budget.
func TestToolsizeRealList(t *testing.T) {
	bins, err := realBins()
	if err != nil {
		t.Fatal(err)
	}
	temp := shortTemp(t)
	code, stdout, stderr := runMain("toolsize", "--lba", bins[0], "--probe", bins[1])
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	wantEmpty(t, temp)

	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if lines[0] != "method bytes/4 rounded up" {
		t.Errorf("first line = %q", lines[0])
	}
	var tools []string
	measured, counts := map[string]int{}, map[string]string{}
	draftSizes, fieldSizes := map[string]int{}, map[string]int{}
	fieldTools := map[string]string{} // The tool of each field draft.
	projected := map[string][]string{}
	for _, line := range lines[1:] {
		if m := toolRow.FindStringSubmatch(line); m != nil {
			tools = append(tools, m[1])
			wantTokens(t, line, m[2], m[3])
		} else if m := measuredRow.FindStringSubmatch(line); m != nil {
			counts[m[1]] = m[2]
			measured[m[1]] = wantTokens(t, line, m[3], m[4])
		} else if m := draftRow.FindStringSubmatch(line); m != nil {
			draftSizes[m[1]] = wantTokens(t, line, m[2], m[3])
		} else if m := fieldRow.FindStringSubmatch(line); m != nil {
			fieldSizes[m[1]] = wantTokens(t, line, m[3], m[4])
			fieldTools[m[1]] = m[2]
		} else if m := projectionRow.FindStringSubmatch(line); m != nil {
			wantTokens(t, line, m[3], m[4])
			projected[m[1]] = m[2:]
		} else {
			t.Errorf("unknown line %q", line)
		}
	}
	all := listKeys[len(listKeys)-1]
	slices.Sort(tools)
	if want := slices.Sorted(slices.Values(toolsIn(all))); !slices.Equal(tools, want) {
		t.Errorf("tools = %v, want %v", tools, want)
	}
	wantCounts := map[string]string{}
	for _, k := range listKeys {
		wantCounts[k.label()] = strconv.Itoa(len(toolsIn(k)))
	}
	if !maps.Equal(counts, wantCounts) {
		t.Errorf("measured tools = %v, want %v", counts, wantCounts)
	}
	if got := slices.Sorted(maps.Keys(projected)); !slices.Equal(got, slices.Sorted(maps.Keys(wantCounts))) {
		t.Errorf("projections = %v, want one for each of %v", got, slices.Sorted(maps.Keys(wantCounts)))
	}
	if got := slices.Sorted(maps.Keys(draftSizes)); !slices.Equal(got, draftTools) {
		t.Errorf("drafts = %v, want %v", got, draftTools)
	}
	if got := slices.Sorted(maps.Keys(fieldSizes)); !slices.Equal(got, draftFields) {
		t.Errorf("field drafts = %v, want %v", got, draftFields)
	}
	d, err := loadDrafts(draftsFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range listKeys {
		names := toolsIn(k)
		count, size := len(names), measured[k.label()]
		for _, draft := range d.tools {
			if k.has(draft.sw) {
				count++
				size += draftSizes[draft.name] + 1
			}
		}
		for label, tool := range fieldTools {
			if slices.Contains(names, tool) {
				size += fieldSizes[label]
			}
		}
		wantProjection(t, k.label(), projected[k.label()], count, size)
	}
}

// wantProjection checks the fields of one projection row: tools, bytes, tokens,
// and the budget flag, which must be false.
func wantProjection(t *testing.T, label string, got []string, tools, size int) {
	t.Helper()
	want := []string{strconv.Itoa(tools), strconv.Itoa(size), strconv.Itoa(tokens(size)), "false"}
	if !slices.Equal(got, want) {
		t.Errorf("projection %s = %v, want %v", label, got, want)
	}
}

func TestToolsizeRefusesUntagged(t *testing.T) {
	off, on := goodReplies(t)
	bed := newFakeBed(t, false, off, on, 0)
	temp := shortTemp(t)
	code, stdout, stderr := runMain(bed.args()...)
	if code != 1 || stdout != "" {
		t.Errorf("exit code = %d, stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, "lbatest") {
		t.Errorf("stderr = %q, want the tag", stderr)
	}
	if ran(bed.lba, ".ran") || ran(bed.probe, ".args.1") {
		t.Error("a child ran")
	}
	wantEmpty(t, temp)
}

// TestToolsizeChildCall pins the eight runs of the probe, in one root: their
// arguments, their environment, their config file, and absolute paths from relative
// flags. An outer gate run sets these variables, so none may leak through.
func TestToolsizeChildCall(t *testing.T) {
	off, on := goodReplies(t)
	bed := newFakeBed(t, true, off, on, 0)
	temp := shortTemp(t)
	t.Setenv("LBA_HOME", "/outer/home")
	t.Setenv(rootName, "/outer/root")
	t.Setenv(seamName, "/outer/chrome")
	t.Chdir(bed.dir)
	code, stdout, stderr := runMain("toolsize", "--lba", "lba", "--probe", "probe")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	// Each run got its own reply.
	for _, want := range []string{"measured screenshot=off tools=13 ", "measured screenshot=on tools=14 "} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output has no %q:\n%s", want, stdout)
		}
	}

	read := func(mark string) string {
		data, err := os.ReadFile(bed.probe + mark)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	var calls, root string // Of the first run.
	for i, k := range listKeys {
		extra := k.args()
		run := "." + strconv.Itoa(i+1)
		if got := read(".calls" + run); got != callList {
			t.Errorf("run %d: call list = %q", i+1, got)
		}
		// eval_js has no flag, so only its config line turns it on.
		if !k.evalJS && ran(bed.probe, ".config"+run) {
			t.Errorf("run %d: the root has a config file", i+1)
		} else if k.evalJS {
			if got := read(".config" + run); got != evalJSLine {
				t.Errorf("run %d: config file = %q, want %q", i+1, got, evalJSLine)
			}
		}
		// /var and /private/var are one folder on macOS, so a test of the lba path
		// compares only its form.
		args := strings.Split(strings.TrimSuffix(read(".args"+run), "\n"), "\n")
		if len(args) != 5+len(extra) || args[0] != "--calls" || args[2] != "--" ||
			!filepath.IsAbs(args[3]) || filepath.Base(args[3]) != "lba" || args[4] != "mcp" || !slices.Equal(args[5:], extra) {
			t.Fatalf("run %d: args = %q", i+1, args)
		}
		env := map[string][]string{}
		for line := range strings.Lines(read(".env" + run)) {
			name, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
			env[name] = append(env[name], value)
		}
		if got, ok := env["LBA_HOME"]; ok {
			t.Errorf("run %d: LBA_HOME = %q, want unset", i+1, got)
		}
		if got := env[seamName]; !slices.Equal(got, []string{""}) {
			t.Errorf("run %d: %s = %q, want one empty value", i+1, seamName, got)
		}
		roots := env[rootName]
		if len(roots) != 1 || !strings.HasPrefix(roots[0], filepath.Join(temp, "lg")) {
			t.Fatalf("run %d: %s = %q, want a folder under %s", i+1, rootName, roots, temp)
		}
		if filepath.Dir(args[1]) != roots[0] {
			t.Errorf("run %d: call list %s is not in the root %s", i+1, args[1], roots[0])
		}
		if i == 0 {
			calls, root = args[1], roots[0]
		} else if args[1] != calls || roots[0] != root {
			t.Errorf("run %d has the call list %s in %s, want %s in %s", i+1, args[1], roots[0], calls, root)
		}
	}
	if ran(bed.probe, ".args.9") {
		t.Error("the probe ran a ninth time")
	}
	wantEmpty(t, temp)
}

func TestToolsizeMissingBinary(t *testing.T) {
	bed := newFakeBed(t, true, "", "", 0)
	temp := shortTemp(t)
	missing := filepath.Join(bed.dir, "missing")
	for name, args := range map[string][]string{
		"lba":   {"toolsize", "--lba", missing, "--probe", bed.probe},
		"probe": {"toolsize", "--lba", bed.lba, "--probe", missing},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runMain(args...)
			if code != 1 || stdout != "" {
				t.Errorf("exit code = %d, stdout %q", code, stdout)
			}
			if !strings.Contains(stderr, missing) {
				t.Errorf("stderr = %q, want the path", stderr)
			}
			wantEmpty(t, temp)
		})
	}
}

func TestToolsizeProbeFails(t *testing.T) {
	off, on := goodReplies(t)
	bed := newFakeBed(t, true, off, on, 1)
	temp := shortTemp(t)
	code, stdout, stderr := runMain(bed.args()...)
	if code != 1 || stdout != "" {
		t.Errorf("exit code = %d, stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, "screenshot=off: probe: ") || !strings.Contains(stderr, "probe-stderr-line") {
		t.Errorf("stderr = %q, want the run and the text of the probe", stderr)
	}
	if ran(bed.probe, ".args.2") {
		t.Error("the probe ran again after a failure")
	}
	wantEmpty(t, temp)
}

func TestToolsizeBadReply(t *testing.T) {
	line := func(status, raw string) string {
		data, err := json.Marshal(map[string]any{"kind": "method", "name": methodToolsList, "status": status, "raw": raw})
		if err != nil {
			t.Fatal(err)
		}
		return string(data) + "\n"
	}
	goodOff, goodOn := goodReplies(t)
	off, on := offTools(), toolsIn(listKey{shots: true})
	// One tool of the default list has another object than in the list with the
	// screenshots on.
	resized := strings.Replace(resultOf(t, off), `{"name":"tab_list"}`, `{"name":"tab_list","x":1}`, 1)
	cases := []struct{ name, off, on, want string }{
		{"empty output", "", goodOn, "screenshot=off: probe output has no tools/list line"},
		{"not JSON", "nope\n", goodOn, "probe output"},
		{"no list line", `{"kind":"end"}` + "\n", goodOn, "no tools/list line"},
		{"rpc error", line("rpc_error", `{"error":{}}`), goodOn, "status rpc_error"},
		{"rpc error with the screenshots on", goodOff, line("rpc_error", `{"error":{}}`), "screenshot=on: tools/list: status rpc_error"},
		{"no reply", line("no_reply", ""), goodOn, "status no_reply"},
		{"reply not JSON", line("result", "nope"), goodOn, "reply"},
		{"no result", line("result", `{"id":2}`), goodOn, "result"},
		{"result not an object", replyLine(t, "[]"), goodOn, "result"},
		{"tool not an object", replyLine(t, `{"tools":[1]}`), goodOn, "tool 1"},
		{"tool with no name", replyLine(t, `{"tools":[{}]}`), goodOn, "no name"},
		{"no tools", replyLine(t, `{"tools":[]}`), goodOn, "want"},
		{"a tool missing", replyLine(t, resultOf(t, off[1:])), goodOn, "want"},
		{"a tool extra", replyLine(t, resultOf(t, append(slices.Clone(off), "extra"))), goodOn, "want"},
		{"a tool twice", replyLine(t, resultOf(t, append(slices.Clone(off[1:]), off[1]))), goodOn, "want"},
		{"the screenshot tool in the default list", goodOn, goodOn, "screenshot=off: tools/list returned"},
		{"no screenshot tool with the screenshots on", goodOff, goodOff, "screenshot=on: tools/list returned"},
		{"a tool missing with the screenshots on", goodOff, replyLine(t, resultOf(t, on[1:])), "screenshot=on: tools/list returned"},
		{"a tool of another size in the two lists", replyLine(t, resized), goodOn, "tool tab_list has "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bed := newFakeBed(t, true, tc.off, tc.on, 0)
			shortTemp(t)
			code, stdout, stderr := runMain(bed.args()...)
			if code != 1 || stdout != "" {
				t.Errorf("exit code = %d, stdout %q", code, stdout)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Errorf("stderr = %q, want %q", stderr, tc.want)
			}
		})
	}
}

func TestTokens(t *testing.T) {
	for _, tc := range []struct{ size, want int }{{0, 0}, {1, 1}, {4, 1}, {5, 2}, {12000, 3000}, {12001, 3001}} {
		if got := tokens(tc.size); got != tc.want {
			t.Errorf("tokens(%d) = %d, want %d", tc.size, got, tc.want)
		}
	}
}

// fakeLists returns the eight lists of listKeys. A list with the screenshots on has
// the result size onSize, and a list with them off is the default list. Each tool
// object has 10 bytes, so the default list is 11 bytes shorter. act has the
// properties action, with an enum, and ref.
func fakeLists(onSize int) []toolList {
	list := func(names []string, size int) toolList {
		l := toolList{size: size, properties: map[string]map[string]json.RawMessage{}}
		for _, name := range names {
			l.tools = append(l.tools, toolEntry{name, 10})
			l.properties[name] = map[string]json.RawMessage{}
		}
		l.properties["act"]["action"] = json.RawMessage(`{"enum":["click","type"],"type":"string"}`)
		l.properties["act"]["ref"] = json.RawMessage(`{"type":"string"}`)
		return l
	}
	var lists []toolList
	for _, k := range listKeys {
		size := onSize - 11
		if k.shots {
			size = onSize
		}
		lists = append(lists, list(toolsIn(k), size))
	}
	return lists
}

// testDrafts add 101 and 20 bytes of tools to each list, 14 bytes for the act
// field, and 30 bytes for the screenshot field to the lists with the screenshots on
// only. So a projection adds 165 bytes to on and 135 to off. The names are of no
// tool of lba, as a draft of a later milestone would be.
var testDrafts = drafts{
	tools:  []draftTool{{toolEntry{"downloads_list", 100}, ""}, {toolEntry{"clipboard", 19}, ""}},
	fields: []fieldDraft{{"act", "action", "upload_file", 14}, {screenshotTool, "format", "", 30}},
}

// TestReportForm pins the whole report: the tools of the list with each switch on,
// the eight measured lists, the drafts, and the projections.
func TestReportForm(t *testing.T) {
	var out strings.Builder
	if err := writeReport(&out, fakeLists(1000), testDrafts); err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	want.WriteString("method bytes/4 rounded up\n")
	for _, name := range toolsIn(listKeys[len(listKeys)-1]) {
		want.WriteString("tool " + name + " bytes=10 tokens=3\n")
	}
	want.WriteString(`measured screenshot=off tools=13 bytes=989 tokens=248
measured screenshot=on tools=14 bytes=1000 tokens=250
measured screenshot=off dev_tools=on eval_js=off tools=13 bytes=989 tokens=248
measured screenshot=on dev_tools=on eval_js=off tools=14 bytes=1000 tokens=250
measured screenshot=off dev_tools=off eval_js=on tools=13 bytes=989 tokens=248
measured screenshot=on dev_tools=off eval_js=on tools=14 bytes=1000 tokens=250
measured screenshot=off dev_tools=on eval_js=on tools=13 bytes=989 tokens=248
measured screenshot=on dev_tools=on eval_js=on tools=14 bytes=1000 tokens=250
draft downloads_list bytes=100 tokens=25
draft clipboard bytes=19 tokens=5
draft_field act.action=upload_file bytes=14 tokens=4
draft_field screenshot.format bytes=30 tokens=8
projection screenshot=off tools=15 bytes=1124 tokens=281 over_budget=false
projection screenshot=on tools=16 bytes=1165 tokens=292 over_budget=false
projection screenshot=off dev_tools=on eval_js=off tools=15 bytes=1124 tokens=281 over_budget=false
projection screenshot=on dev_tools=on eval_js=off tools=16 bytes=1165 tokens=292 over_budget=false
projection screenshot=off dev_tools=off eval_js=on tools=15 bytes=1124 tokens=281 over_budget=false
projection screenshot=on dev_tools=off eval_js=on tools=16 bytes=1165 tokens=292 over_budget=false
projection screenshot=off dev_tools=on eval_js=on tools=15 bytes=1124 tokens=281 over_budget=false
projection screenshot=on dev_tools=on eval_js=on tools=16 bytes=1165 tokens=292 over_budget=false
`)
	if out.String() != want.String() {
		t.Errorf("report:\n%s\nwant:\n%s", out.String(), want.String())
	}
}

func TestProjection(t *testing.T) {
	cases := []struct {
		name          string
		size          int
		wantOn        string
		wantOff       string
		wantReportFor string
	}{
		{"both under", 1000,
			"projection screenshot=on tools=16 bytes=1165 tokens=292 over_budget=false",
			"projection screenshot=off tools=15 bytes=1124 tokens=281 over_budget=false", ""},
		{"one token under", 11831,
			"projection screenshot=on tools=16 bytes=11996 tokens=2999 over_budget=false",
			"projection screenshot=off tools=15 bytes=11955 tokens=2989 over_budget=false", ""},
		{"first byte at the budget", 11832,
			"projection screenshot=on tools=16 bytes=11997 tokens=3000 over_budget=true",
			"projection screenshot=off tools=15 bytes=11956 tokens=2989 over_budget=false",
			"screenshot=on tokens=3000, screenshot=on dev_tools=on eval_js=off tokens=3000, " +
				"screenshot=on dev_tools=off eval_js=on tokens=3000, screenshot=on dev_tools=on eval_js=on tokens=3000"},
		{"one token over", 11836,
			"projection screenshot=on tools=16 bytes=12001 tokens=3001 over_budget=true",
			"projection screenshot=off tools=15 bytes=11960 tokens=2990 over_budget=false",
			"screenshot=on tokens=3001, screenshot=on dev_tools=on eval_js=off tokens=3001, " +
				"screenshot=on dev_tools=off eval_js=on tokens=3001, screenshot=on dev_tools=on eval_js=on tokens=3001"},
		{"both over", 11877,
			"projection screenshot=on tools=16 bytes=12042 tokens=3011 over_budget=true",
			"projection screenshot=off tools=15 bytes=12001 tokens=3001 over_budget=true",
			"screenshot=off tokens=3001, screenshot=on tokens=3011, " +
				"screenshot=off dev_tools=on eval_js=off tokens=3001, screenshot=on dev_tools=on eval_js=off tokens=3011, " +
				"screenshot=off dev_tools=off eval_js=on tokens=3001, screenshot=on dev_tools=off eval_js=on tokens=3011, " +
				"screenshot=off dev_tools=on eval_js=on tokens=3001, screenshot=on dev_tools=on eval_js=on tokens=3011"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			if err := writeReport(&out, fakeLists(tc.size), testDrafts); err != nil {
				t.Fatal(err)
			}
			text := out.String()
			for _, want := range []string{tc.wantOn, tc.wantOff} {
				if !strings.Contains(text, want+"\n") {
					t.Errorf("output has no %q:\n%s", want, text)
				}
			}
			report := "REPORT before M2: not under the budget of 3000 tokens: " + tc.wantReportFor + "\n"
			if got := strings.Contains(text, "REPORT"); got != (tc.wantReportFor != "") {
				t.Errorf("REPORT line = %t:\n%s", got, text)
			}
			if tc.wantReportFor != "" && !strings.HasSuffix(text, report) {
				t.Errorf("output does not end with %q:\n%s", report, text)
			}
		})
	}
}

// TestProjectionOverBudgetExitsZero runs the whole step: a list over budget is a
// report, so the exit code stays 0.
func TestProjectionOverBudgetExitsZero(t *testing.T) {
	// Both lists pad one tool the same way, so its sizes agree.
	padded := func(names []string) string {
		big := `{"name":"tab_list","x":"` + strings.Repeat("a", 12100) + `"}`
		return replyLine(t, strings.Replace(resultOf(t, names), `{"name":"tab_list"}`, big, 1))
	}
	bed := newFakeBed(t, true, padded(offTools()), padded(toolsIn(listKey{shots: true})), 0)
	shortTemp(t)
	code, stdout, stderr := runMain(bed.args()...)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "REPORT before M2: ") {
		t.Errorf("no REPORT line:\n%s", stdout)
	}
}

func TestProjectionDuplicateName(t *testing.T) {
	for _, name := range []string{"find", screenshotTool} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			err := writeReport(&out, fakeLists(100), drafts{tools: []draftTool{{toolEntry{"downloads_list", 5}, ""}, {toolEntry{name, 5}, ""}}})
			if err == nil || !strings.Contains(err.Error(), "draft "+name+" ") {
				t.Errorf("error = %v, want the name %s", err, name)
			}
			if out.Len() != 0 {
				t.Errorf("output = %q, want none", out.String())
			}
		})
	}
}

// TestFieldDraftErrors checks that a field draft fits the measured list. Each case
// writes nothing.
func TestFieldDraftErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field fieldDraft
		want  string
	}{
		{"tool absent", fieldDraft{"downloads_list", "state", "", 10}, "the measured list has no tool downloads_list"},
		{"enum property with no enum", fieldDraft{"act", "ref", "secret", 10}, "act.ref has no enum"},
		{"enum property absent", fieldDraft{"act", "nope", "secret", 10}, "act.nope has no enum"},
		{"schema property present", fieldDraft{"act", "ref", "", 10}, "act already has ref"},
		{"enum value present", fieldDraft{"act", "action", "click", 10}, "the enum already has click"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			err := writeReport(&out, fakeLists(100), drafts{fields: []fieldDraft{tc.field}})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("output = %q, want none", out.String())
			}
		})
	}
}

// wantProperties lists the arguments of each draft tool, from the tool objects of
// section 2 of docs/M4_CONTRACT_APPENDIX.md. The list is sorted.
var wantProperties = map[string][]string{
	"form_fill":      {"fields", "tab_id"},
	"file_upload":    {"path", "ref", "tab_id"},
	"downloads_list": {"max"},
	"clipboard":      {"op", "tab_id", "text"},
	"console_read":   {"level", "max", "tab_id"},
	"network_read":   {"id", "max", "tab_id"},
	"record_gif":     {"op", "tab_id"},
	"eval_js":        {"script", "tab_id"},
}

// wantRequired lists the required arguments of each draft tool, from the same
// objects. The list is sorted.
var wantRequired = map[string][]string{
	"form_fill":    {"fields", "tab_id"},
	"file_upload":  {"path", "ref", "tab_id"},
	"clipboard":    {"op", "tab_id"},
	"console_read": {"tab_id"},
	"network_read": {"tab_id"},
	"record_gif":   {"op", "tab_id"},
	"eval_js":      {"script", "tab_id"},
}

// wantSwitch is the switch of each draft tool (D8, D17).
var wantSwitch = map[string]string{
	"form_fill": "", "file_upload": "", "downloads_list": "", "clipboard": "",
	"console_read": "dev_tools", "network_read": "dev_tools", "record_gif": "dev_tools", "eval_js": "eval_js",
}

// draftTools are the tools of the drafts file, sorted: the keys of wantProperties.
var draftTools = slices.Sorted(maps.Keys(wantProperties))

// draftFields are the labels of the field drafts in the drafts file, sorted.
var draftFields []string

func TestDraftsValid(t *testing.T) {
	var file struct {
		Note  string `json:"note"`
		Tools []struct {
			Switch string `json:"switch"`
			Tool   struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				InputSchema struct {
					Type       string                     `json:"type"`
					Properties map[string]json.RawMessage `json:"properties"`
					Required   []string                   `json:"required"`
					Additional *bool                      `json:"additionalProperties"`
				} `json:"inputSchema"`
			} `json:"tool"`
		} `json:"tools"`
		Fields []struct {
			Schema map[string]any `json:"schema"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(draftsFile, &file); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(file.Note, "Drafts") {
		t.Errorf("note = %q", file.Note)
	}
	var names []string
	for _, item := range file.Tools {
		tool := item.Tool
		names = append(names, tool.Name)
		if want, ok := wantSwitch[tool.Name]; !ok || item.Switch != want {
			t.Errorf("%s: switch = %q, want %q", tool.Name, item.Switch, want)
		}
		if tool.Description == "" {
			t.Errorf("%s: no description", tool.Name)
		}
		schema := tool.InputSchema
		if schema.Type != "object" || schema.Additional == nil || *schema.Additional {
			t.Errorf("%s: schema = %+v, want a closed object", tool.Name, schema)
		}
		got := slices.Sorted(maps.Keys(schema.Properties))
		if !slices.Equal(got, wantProperties[tool.Name]) {
			t.Errorf("%s: properties = %v, want %v", tool.Name, got, wantProperties[tool.Name])
		}
		// inputSchema in internal/daemon writes a description on each field (AM64).
		for name, raw := range schema.Properties {
			var property struct {
				Description string `json:"description"`
			}
			if err := json.Unmarshal(raw, &property); err != nil || property.Description == "" {
				t.Errorf("%s.%s: no description", tool.Name, name)
			}
		}
		slices.Sort(schema.Required)
		if !slices.Equal(schema.Required, wantRequired[tool.Name]) {
			t.Errorf("%s: required = %v, want %v", tool.Name, schema.Required, wantRequired[tool.Name])
		}
		if slices.Contains(toolsIn(listKeys[len(listKeys)-1]), tool.Name) {
			t.Errorf("%s is a tool of lba", tool.Name)
		}
		if tool.Name == "form_fill" {
			var fields struct {
				Items struct {
					Properties struct {
						Value struct {
							MinLength *int `json:"minLength"`
						} `json:"value"`
					} `json:"properties"`
				} `json:"items"`
			}
			err := json.Unmarshal(schema.Properties["fields"], &fields)
			if n := fields.Items.Properties.Value.MinLength; err != nil || n == nil || *n != 1 {
				t.Errorf("form_fill: fields.items.properties.value.minLength is not 1 (AM64)")
			}
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, draftTools) {
		t.Errorf("names = %v, want %v", names, draftTools)
	}

	// Each field draft is of a tool of lba, and a new property has a description
	// and a type.
	d, err := loadDrafts(draftsFile)
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]int{}
	for i, f := range d.fields {
		sizes[f.label()] = f.size
		if !slices.Contains(toolsIn(listKeys[len(listKeys)-1]), f.tool) {
			t.Errorf("%s: %s is not a tool of lba", f.label(), f.tool)
		}
		if schema := file.Fields[i].Schema; f.enum == "" && (schema["description"] == nil || schema["type"] == nil) {
			t.Errorf("%s: schema = %v, want a description and a type", f.label(), schema)
		}
	}
	if got := slices.Sorted(maps.Keys(sizes)); !slices.Equal(got, draftFields) || len(d.fields) != len(draftFields) {
		t.Errorf("field drafts = %v, want %v", got, draftFields)
	}
}

// TestDraftsCompact checks that white space in the file does not count.
func TestDraftsCompact(t *testing.T) {
	d, err := loadDrafts([]byte(`{"note":"n","tools":[ { "switch" : "", "tool" : { "name" : "a",  "x" : [ 1, 2 ] } } ],
		"fields":[ {"tool":"t","property":"p","enum": "v" }, {"tool":"t","property":"q","schema": { "type" : "string" } } ]}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := len(`{"name":"a","x":[1,2]}`); len(d.tools) != 1 || d.tools[0].size != want {
		t.Errorf("tools = %v, want size %d", d.tools, want)
	}
	want := []fieldDraft{
		{"t", "p", "v", len(`"v",`)},
		{"t", "q", "", len(`"q":{"type":"string"},`)},
	}
	if !slices.Equal(d.fields, want) {
		t.Errorf("fields = %v, want %v", d.fields, want)
	}
}

// TestDraftSwitch checks the switch of a draft tool: its size is of tool alone, and
// the draft is in each list with eval_js on and in no other.
func TestDraftSwitch(t *testing.T) {
	d, err := loadDrafts([]byte(`{"note":"n","tools":[{"switch": "eval_js", "tool": {"name": "a", "x": [1, 2]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	size := len(`{"name":"a","x":[1,2]}`)
	if want := []draftTool{{toolEntry{"a", size}, "eval_js"}}; !slices.Equal(d.tools, want) {
		t.Fatalf("tools = %v, want %v", d.tools, want)
	}
	lists := fakeLists(1000)
	projections, err := project(lists, d)
	if err != nil {
		t.Fatal(err)
	}
	if len(projections) != len(listKeys) {
		t.Fatalf("%d projections, want %d", len(projections), len(listKeys))
	}
	for i, k := range listKeys {
		want := projection{k.label(), len(lists[i].tools), lists[i].size}
		if strings.Contains(want.label, "eval_js=on") {
			want.tools++
			want.size += size + 1
		}
		if projections[i] != want {
			t.Errorf("projection %d = %+v, want %+v", i, projections[i], want)
		}
	}
}

func TestDraftsBadFile(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"not JSON", "nope", "drafts"},
		{"no note", `{"tools":[]}`, "no note"},
		{"no name", `{"note":"n","tools":[{"switch":"","tool":{}}]}`, "draft 1: no name"},
		{"no tool", `{"note":"n","tools":[{"switch":""}]}`, "draft 1: no tool"},
		{"null tool", `{"note":"n","tools":[{"switch":"","tool":null}]}`, "draft 1: no tool"},
		{"old shape", `{"note":"n","tools":[{"name":"a"}]}`, "draft 1: no tool"},
		{"bad switch", `{"note":"n","tools":[{"switch":"screenshots","tool":{"name":"a"}}]}`, `draft a: switch "screenshots" is not`},
		{"field with no tool", `{"note":"n","fields":[{"property":"p","enum":"v"}]}`, "draft_field 1: no tool"},
		{"field with no property", `{"note":"n","fields":[{"tool":"t","enum":"v"}]}`, "draft_field 1: no property"},
		{"field with enum and schema", `{"note":"n","fields":[{"tool":"t","property":"p","enum":"v","schema":{}}]}`, "one of enum and schema"},
		{"field with neither", `{"note":"n","fields":[{"tool":"t","property":"p"}]}`, "one of enum and schema"},
		{"enum not a string", `{"note":"n","fields":[{"tool":"t","property":"p","enum":1}]}`, "enum is empty or not a string"},
		{"enum empty", `{"note":"n","fields":[{"tool":"t","property":"p","enum":""}]}`, "enum is empty or not a string"},
		{"enum null", `{"note":"n","fields":[{"tool":"t","property":"p","enum":null}]}`, "enum is empty or not a string"},
		{"schema not an object", `{"note":"n","fields":[{"tool":"t","property":"p","schema":"x"}]}`, "schema is not an object"},
		{"schema null", `{"note":"n","fields":[{"tool":"t","property":"p","schema":null}]}`, "schema is not an object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := loadDrafts([]byte(tc.data)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestParseProbeSizes checks that sizes count the reply as sent, with its other
// keys, and not a value encoded again. It also checks the properties of each tool.
func TestParseProbeSizes(t *testing.T) {
	first := `{"name":"a", "x":"\u00e9"}`
	second := `{"name":"b","inputSchema":{"properties":{"p":{"enum":["v"]}}}}`
	result := `{"ttlMs":0,"tools":[` + first + `,` + second + `]}`
	list, err := parseProbe([]byte(replyLine(t, result)))
	if err != nil {
		t.Fatal(err)
	}
	if list.size != len(result) {
		t.Errorf("size = %d, want %d", list.size, len(result))
	}
	want := []toolEntry{{"a", len(first)}, {"b", len(second)}}
	if !slices.Equal(list.tools, want) {
		t.Errorf("tools = %v, want %v", list.tools, want)
	}
	if got, ok := list.properties["a"]; !ok || got != nil {
		t.Errorf("properties of a = %v, %t, want none", got, ok)
	}
	if got := string(list.properties["b"]["p"]); got != `{"enum":["v"]}` {
		t.Errorf("property p of b = %s", got)
	}
}
