package main

import (
	"encoding/json"
	"fmt"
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

// newFakeBed writes the scripts. The probe logs its arguments and environment,
// prints reply, and exits with code. The lba holds the seam string only if tagged.
func newFakeBed(t *testing.T, tagged bool, reply string, code int) fakeBed {
	t.Helper()
	dir := t.TempDir()
	bed := fakeBed{dir, filepath.Join(dir, "lba"), filepath.Join(dir, "probe")}
	body := `: > "$0.ran"`
	if tagged {
		body = "# " + seamName + "\n" + body
	}
	writeScript(t, bed.lba, body)
	if err := os.WriteFile(filepath.Join(dir, "reply"), []byte(reply), 0o600); err != nil {
		t.Fatal(err)
	}
	writeScript(t, bed.probe, `printf '%s\n' "$@" > "$0.args"
env > "$0.env"
cat "$2" > "$0.calls"
cat "$(dirname "$0")/reply"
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

// resultOf returns a tools/list result with tools of these names.
func resultOf(names []string) string {
	var tools []string
	for _, name := range names {
		tools = append(tools, `{"name":"`+name+`"}`)
	}
	return `{"tools":[` + strings.Join(tools, ",") + `]}`
}

var (
	toolRow       = regexp.MustCompile(`^tool (\S+) bytes=(\d+) tokens=(\d+)$`)
	measuredRow   = regexp.MustCompile(`^measured tools=7 bytes=(\d+) tokens=(\d+)$`)
	draftRow      = regexp.MustCompile(`^draft (\S+) bytes=(\d+) tokens=(\d+)$`)
	projectionRow = regexp.MustCompile(`^projection screenshot=(on|off) tools=(\d+) bytes=(\d+) tokens=(\d+) over_budget=(true|false)$`)
)

// wantTokens checks that the byte and token fields of a row agree.
func wantTokens(t *testing.T, line, sizeText, tokenText string) (size int) {
	t.Helper()
	size, err := strconv.Atoi(sizeText)
	if err != nil {
		t.Fatal(err)
	}
	if want := strconv.Itoa(tokens(size)); tokenText != want {
		t.Errorf("%q: tokens = %s, want %s", line, tokenText, want)
	}
	return size
}

// TestToolsizeSevenTools runs the real tagged lba and the real probe. It also keeps
// m1Tools equal to what lba mcp returns, and the projection equal to the sum of
// the rows.
func TestToolsizeSevenTools(t *testing.T) {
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
	drafts := map[string]int{}
	var list int
	projected := map[string][]string{}
	for _, line := range lines[1:] {
		if m := toolRow.FindStringSubmatch(line); m != nil {
			tools = append(tools, m[1])
			wantTokens(t, line, m[2], m[3])
		} else if m := measuredRow.FindStringSubmatch(line); m != nil {
			list = wantTokens(t, line, m[1], m[2])
		} else if m := draftRow.FindStringSubmatch(line); m != nil {
			drafts[m[1]] = wantTokens(t, line, m[2], m[3])
		} else if m := projectionRow.FindStringSubmatch(line); m != nil {
			wantTokens(t, line, m[3], m[4])
			projected[m[1]] = m[2:]
		} else if !strings.HasPrefix(line, "REPORT before M2: ") {
			t.Errorf("unknown line %q", line)
		}
	}
	slices.Sort(tools)
	if want := slices.Sorted(slices.Values(m1Tools)); !slices.Equal(tools, want) {
		t.Errorf("tools = %v, want %v", tools, want)
	}
	if len(drafts) != 7 {
		t.Fatalf("drafts = %v, want 7", drafts)
	}
	all := list
	for _, size := range drafts {
		all += size + 1
	}
	wantProjection(t, projected["on"], 14, all)
	wantProjection(t, projected["off"], 13, all-drafts[screenshotTool]-1)
}

// wantProjection checks the fields of one projection row: tools, bytes, tokens,
// and the budget flag.
func wantProjection(t *testing.T, got []string, tools, size int) {
	t.Helper()
	want := []string{strconv.Itoa(tools), strconv.Itoa(size), strconv.Itoa(tokens(size)),
		strconv.FormatBool(tokens(size) >= budgetTokens)}
	if !slices.Equal(got, want) {
		t.Errorf("projection = %v, want %v", got, want)
	}
}

func TestToolsizeRefusesUntagged(t *testing.T) {
	bed := newFakeBed(t, false, replyLine(t, resultOf(m1Tools)), 0)
	temp := shortTemp(t)
	code, stdout, stderr := runMain(bed.args()...)
	if code != 1 || stdout != "" {
		t.Errorf("exit code = %d, stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, "lbatest") {
		t.Errorf("stderr = %q, want the tag", stderr)
	}
	if ran(bed.lba, ".ran") || ran(bed.probe, ".args") {
		t.Error("a child ran")
	}
	wantEmpty(t, temp)
}

// TestToolsizeChildCall pins the one run of the probe: its arguments, its
// environment, and absolute paths from relative flags. An outer gate run sets
// these variables, so none may leak through.
func TestToolsizeChildCall(t *testing.T) {
	bed := newFakeBed(t, true, replyLine(t, resultOf(m1Tools)), 0)
	temp := shortTemp(t)
	t.Setenv("LBA_HOME", "/outer/home")
	t.Setenv(rootName, "/outer/root")
	t.Setenv(seamName, "/outer/chrome")
	t.Chdir(bed.dir)
	code, _, stderr := runMain("toolsize", "--lba", "lba", "--probe", "probe")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}

	read := func(mark string) string {
		data, err := os.ReadFile(bed.probe + mark)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := read(".calls"); got != callList {
		t.Errorf("call list = %q", got)
	}
	// /var and /private/var are one folder on macOS, so a test of the lba path
	// compares only its form.
	args := strings.Split(strings.TrimSuffix(read(".args"), "\n"), "\n")
	if len(args) != 5 || args[0] != "--calls" || args[2] != "--" ||
		!filepath.IsAbs(args[3]) || filepath.Base(args[3]) != "lba" || args[4] != "mcp" {
		t.Errorf("args = %q", args)
	}
	env := map[string][]string{}
	for line := range strings.Lines(read(".env")) {
		name, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		env[name] = append(env[name], value)
	}
	if got, ok := env["LBA_HOME"]; ok {
		t.Errorf("LBA_HOME = %q, want unset", got)
	}
	if got := env[seamName]; !slices.Equal(got, []string{""}) {
		t.Errorf("%s = %q, want one empty value", seamName, got)
	}
	root := env[rootName]
	if len(root) != 1 || !strings.HasPrefix(root[0], filepath.Join(temp, "lg")) {
		t.Errorf("%s = %q, want a folder under %s", rootName, root, temp)
	}
	if filepath.Dir(args[1]) != root[0] {
		t.Errorf("call list %s is not in the root %v", args[1], root)
	}
	wantEmpty(t, temp)
}

func TestToolsizeMissingBinary(t *testing.T) {
	bed := newFakeBed(t, true, "", 0)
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
	bed := newFakeBed(t, true, replyLine(t, resultOf(m1Tools)), 1)
	temp := shortTemp(t)
	code, stdout, stderr := runMain(bed.args()...)
	if code != 1 || stdout != "" {
		t.Errorf("exit code = %d, stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, "probe-stderr-line") {
		t.Errorf("stderr = %q, want the text of the probe", stderr)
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
	cases := []struct{ name, reply, want string }{
		{"empty output", "", "no tools/list line"},
		{"not JSON", "nope\n", "probe output"},
		{"no list line", `{"kind":"end"}` + "\n", "no tools/list line"},
		{"rpc error", line("rpc_error", `{"error":{}}`), "status rpc_error"},
		{"no reply", line("no_reply", ""), "status no_reply"},
		{"reply not JSON", line("result", "nope"), "reply"},
		{"no result", line("result", `{"id":2}`), "result"},
		{"result not an object", replyLine(t, "[]"), "result"},
		{"tool not an object", replyLine(t, `{"tools":[1]}`), "tool 1"},
		{"tool with no name", replyLine(t, `{"tools":[{}]}`), "no name"},
		{"no tools", replyLine(t, `{"tools":[]}`), "want"},
		{"a tool missing", replyLine(t, resultOf(m1Tools[1:])), "want"},
		{"a tool extra", replyLine(t, resultOf(append(slices.Clone(m1Tools), "extra"))), "want"},
		{"a tool twice", replyLine(t, resultOf(append(slices.Clone(m1Tools[1:]), m1Tools[1]))), "want"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bed := newFakeBed(t, true, tc.reply, 0)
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

// m1List returns a measured list of the M1 tools with this result size.
func m1List(size int) toolList {
	list := toolList{size: size}
	for _, name := range m1Tools {
		list.tools = append(list.tools, toolEntry{name, 10})
	}
	return list
}

func TestProjection(t *testing.T) {
	// The drafts add 100+1 and 19+1 bytes. Without the screenshot they add 20.
	drafts := []toolEntry{{screenshotTool, 100}, {"find", 19}}
	cases := []struct {
		name          string
		size          int
		wantOn        string
		wantOff       string
		wantReportFor string
	}{
		{"both under", 1000,
			"projection screenshot=on tools=9 bytes=1121 tokens=281 over_budget=false",
			"projection screenshot=off tools=8 bytes=1020 tokens=255 over_budget=false", ""},
		{"one token under", 11875,
			"projection screenshot=on tools=9 bytes=11996 tokens=2999 over_budget=false",
			"projection screenshot=off tools=8 bytes=11895 tokens=2974 over_budget=false", ""},
		{"first byte at the budget", 11876,
			"projection screenshot=on tools=9 bytes=11997 tokens=3000 over_budget=true",
			"projection screenshot=off tools=8 bytes=11896 tokens=2974 over_budget=false", "screenshot=on tokens=3000"},
		{"one token over", 11880,
			"projection screenshot=on tools=9 bytes=12001 tokens=3001 over_budget=true",
			"projection screenshot=off tools=8 bytes=11900 tokens=2975 over_budget=false", "screenshot=on tokens=3001"},
		{"both over", 11981,
			"projection screenshot=on tools=9 bytes=12102 tokens=3026 over_budget=true",
			"projection screenshot=off tools=8 bytes=12001 tokens=3001 over_budget=true",
			"screenshot=on tokens=3026, screenshot=off tokens=3001"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			if err := writeReport(&out, m1List(tc.size), drafts); err != nil {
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
	padding := fmt.Sprintf(`{"name":"%s","x":"%s"}`, m1Tools[0], strings.Repeat("a", 12100))
	var tools []string
	tools = append(tools, padding)
	for _, name := range m1Tools[1:] {
		tools = append(tools, `{"name":"`+name+`"}`)
	}
	bed := newFakeBed(t, true, replyLine(t, `{"tools":[`+strings.Join(tools, ",")+`]}`), 0)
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
	var out strings.Builder
	err := writeReport(&out, m1List(100), []toolEntry{{"find", 5}, {m1Tools[2], 5}})
	if err == nil || !strings.Contains(err.Error(), m1Tools[2]) {
		t.Errorf("error = %v, want the name %s", err, m1Tools[2])
	}
	if out.Len() != 0 {
		t.Errorf("output = %q, want none", out.String())
	}
}

// wantProperties lists the arguments of each draft, from the table in spec
// section 16. The list is sorted.
var wantProperties = map[string][]string{
	"read_page":  {"cursor", "filter", "max_items", "tab_id"},
	"find":       {"max_results", "query", "tab_id"},
	"act":        {"accept", "action", "dx", "dy", "field", "key", "modifiers", "option", "point", "quiet_ms", "ref", "tab_id", "text", "to_point", "to_ref"},
	"screenshot": {"max_width", "tab_id"},
	"wait_for":   {"tab_id", "timeout_ms", "until", "value"},
	"hand_over":  {"reason", "tab_id"},
	"tab_add":    nil,
}

// wantRequired lists the arguments that the same table does not mark optional.
var wantRequired = map[string][]string{
	"read_page":  {"filter", "tab_id"},
	"find":       {"query", "tab_id"},
	"act":        {"action", "tab_id"},
	"screenshot": {"tab_id"},
	"wait_for":   {"tab_id", "until"},
	"hand_over":  {"reason", "tab_id"},
}

func TestDraftsValid(t *testing.T) {
	var file struct {
		Note  string `json:"note"`
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			InputSchema struct {
				Type       string                     `json:"type"`
				Properties map[string]json.RawMessage `json:"properties"`
				Required   []string                   `json:"required"`
				Additional *bool                      `json:"additionalProperties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(draftsFile, &file); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(file.Note, "Drafts") {
		t.Errorf("note = %q", file.Note)
	}
	var names []string
	for _, tool := range file.Tools {
		names = append(names, tool.Name)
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
		slices.Sort(schema.Required)
		if !slices.Equal(schema.Required, wantRequired[tool.Name]) {
			t.Errorf("%s: required = %v, want %v", tool.Name, schema.Required, wantRequired[tool.Name])
		}
		if slices.Contains(m1Tools, tool.Name) {
			t.Errorf("%s is an M1 tool", tool.Name)
		}
	}
	want := []string{"read_page", "find", "act", "screenshot", "wait_for", "hand_over", "tab_add"}
	if !slices.Equal(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

// TestDraftsCompact checks that white space in the file does not count.
func TestDraftsCompact(t *testing.T) {
	entries, err := loadDrafts([]byte(`{"note":"n","tools":[ { "name" : "a",  "x" : [ 1, 2 ] } ]}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := len(`{"name":"a","x":[1,2]}`); len(entries) != 1 || entries[0].size != want {
		t.Errorf("entries = %v, want size %d", entries, want)
	}
}

func TestDraftsBadFile(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"not JSON", "nope", "drafts"},
		{"no note", `{"tools":[]}`, "no note"},
		{"no name", `{"note":"n","tools":[{}]}`, "no name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := loadDrafts([]byte(tc.data)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestParseProbeSizes checks that sizes count the reply as sent, with its other
// keys, and not a value encoded again.
func TestParseProbeSizes(t *testing.T) {
	first := `{"name":"a", "x":"\u00e9"}`
	result := `{"ttlMs":0,"tools":[` + first + `,{"name":"b"}]}`
	list, err := parseProbe([]byte(replyLine(t, result)))
	if err != nil {
		t.Fatal(err)
	}
	if list.size != len(result) {
		t.Errorf("size = %d, want %d", list.size, len(result))
	}
	want := []toolEntry{{"a", len(first)}, {"b", len(`{"name":"b"}`)}}
	if !slices.Equal(list.tools, want) {
		t.Errorf("tools = %v, want %v", list.tools, want)
	}
}
