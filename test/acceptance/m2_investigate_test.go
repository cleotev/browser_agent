//go:build lbatest

package acceptance

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// These tests run test/investigate/m2/run.sh with no Chrome, on the stub of the tests
// of m1_chrome.sh. The live run of #123 is the first real run, so each item gets a good
// row here, and each failure path gets at least one failing reply.

const (
	inv2Script = "../investigate/m2/run.sh"
	inv2Readme = "../investigate/m2/README.md"
)

// inv2IDs is the run order of the items, and inv2Owners the issue that owns the
// defaults of each (#123, "Concrete changes").
var (
	inv2IDs    = []string{"I1", "I2", "I3", "I4", "I5", "I6", "I7", "I8", "I9", "I10", "I11", "I12"}
	inv2Owners = map[string]string{
		"I1": "#131", "I2": "#135", "I3": "#129", "I4": "#131", "I5": "#131", "I6": "#133",
		"I7": "#134", "I8": "#134", "I9": "#133", "I10": "#136", "I11": "#138", "I12": "#126",
	}
)

// inv2Item is one row of INV2_ITEMS.
type inv2Item struct{ id, kind, snippet, limit, owner, title string }

func inv2Items(t *testing.T) []inv2Item {
	t.Helper()
	_, rest, ok := strings.Cut(cc2Read(t, inv2Script), "INV2_ITEMS='")
	list, _, closed := strings.Cut(rest, "'\n")
	if !ok || !closed {
		t.Fatal("no INV2_ITEMS")
	}
	var items []inv2Item
	for line := range strings.Lines(list) {
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) != 6 {
			t.Fatalf("line %q", line)
		}
		items = append(items, inv2Item{f[0], f[1], f[2], f[3], f[4], f[5]})
	}
	return items
}

// inv2Copy writes a tree with run.sh and its README, the frame, a built extension,
// and one test page, with the pairs applied. It returns the path of run.sh. m1RunScript
// sets a short INV2_POLL, because a stub takes no time.
func inv2Copy(t *testing.T, readmePairs, scriptPairs []string) string {
	t.Helper()
	frame := cc2Copy(t)
	tree := filepath.Dir(filepath.Dir(filepath.Dir(frame)))
	copyFile := func(from, to string, pairs ...string) {
		body := strings.NewReplacer(pairs...).Replace(cc2Read(t, from))
		cc2Write(t, filepath.Join(tree, to), body, 0o700)
	}
	copyFile(inv2Readme, "test/investigate/m2/README.md", readmePairs...)
	copyFile(inv2Script, "test/investigate/m2/run.sh", scriptPairs...)
	cc2Write(t, filepath.Join(tree, "test", "pages", "m2", "empty.html"), "<!doctype html>\n", 0o600)
	return filepath.Join(tree, "test", "investigate", "m2", "run.sh")
}

// inv2Results returns a good answer of each snippet: one string field for each key of
// the record line of its item, and no failed check.
func inv2Results(t *testing.T) map[string]map[string]any {
	t.Helper()
	records := invRecords(t, cc2Read(t, inv2Readme))
	results := map[string]map[string]any{}
	for _, item := range inv2Items(t) {
		fields := map[string]any{}
		for _, key := range records[item.id].keys {
			fields[key] = "v-" + key
		}
		if item.id == "I1" {
			fields["b_background"] = "yes"
		}
		results[item.snippet] = map[string]any{
			"ok": true, "records": map[string]any{item.id: fields}, "fails": map[string]any{item.id: []any{}}, "detail": map[string]any{},
		}
	}
	return results
}

// inv2Bed returns the stubs of a good run, with change applied to the answers. lines
// are canned server log lines, by snippet name, that the debug stub adds when it runs
// (canned/debug/<name>.requests).
func inv2Bed(t *testing.T, change func(map[string]map[string]any), lines map[string][]string) string {
	t.Helper()
	dir := cc2Stubs(t, nil)
	results := inv2Results(t)
	if change != nil {
		change(results)
	}
	for name, result := range results {
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		cc2Write(t, filepath.Join(dir, "canned", "debug", name+".json"), string(data), 0o600)
	}
	for name, list := range lines {
		cc2Write(t, filepath.Join(dir, "canned", "debug", name+".requests"), strings.Join(list, "\n")+"\n", 0o600)
	}
	cc2Write(t, filepath.Join(dir, "canned", "ax"), "[3] role=AXMenu depth=2\n", 0o600)
	return dir
}

// inv2Row is one row of records-m2.md.
type inv2Row struct{ date, chrome, kind, spec, status, record string }

// inv2Rows reads records-m2.md: the table, then one END line after a blank line.
func inv2Rows(t *testing.T, dir string) (map[string]inv2Row, []string, string) {
	t.Helper()
	text := cc2Read(t, filepath.Join(dir, invOut, "records-m2.md"))
	table, end, ok := strings.Cut(text, "\n\n")
	if !ok {
		t.Fatalf("no blank line after the table:\n%s", text)
	}
	lines := strings.Split(table, "\n")
	if lines[0] != "| Date | Chrome | ID | Kind | Spec | Status | Record |" || lines[1] != "|---|---|---|---|---|---|---|" {
		t.Fatalf("header %q", lines[:2])
	}
	rows := map[string]inv2Row{}
	var order []string
	for _, line := range lines[2:] {
		f := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "| "), " |"), " | ")
		if len(f) != 7 {
			t.Fatalf("row %q has %d cells", line, len(f))
		}
		if _, dup := rows[f[2]]; dup {
			t.Errorf("two rows for %s", f[2])
		}
		rows[f[2]] = inv2Row{f[0], f[1], f[3], f[4], f[5], f[6]}
		order = append(order, f[2])
	}
	return rows, order, strings.TrimSpace(end)
}

// inv2Run runs a copy of run.sh on the stubs in dir.
func inv2Run(t *testing.T, dir, mode string, scriptPairs ...string) cc2ScriptRun {
	t.Helper()
	return m1RunScript(t, "", inv2Copy(t, nil, scriptPairs), dir, mode, dir)
}

// inv2Want checks the rows of a run: each id of failed has status failed, the rest are
// verified, and END passed.
func inv2Want(t *testing.T, dir string, failed ...string) map[string]inv2Row {
	t.Helper()
	rows, order, end := inv2Rows(t, dir)
	if !slices.Equal(order, inv2IDs) {
		t.Errorf("rows %q, want %q", order, inv2IDs)
	}
	records := invRecords(t, cc2Read(t, inv2Readme))
	for _, id := range inv2IDs {
		row := rows[id]
		want := "verified"
		if slices.Contains(failed, id) {
			want = "failed"
		}
		if row.status != want || row.chrome != "1.2.3.4" || row.spec != records[id].spec {
			t.Errorf("%s: %+v, want status %s, Chrome 1.2.3.4, spec %q", id, row, want, records[id].spec)
		}
	}
	if !strings.HasPrefix(end, "END PASS: scratch stop --pass found the real Chrome pids unchanged.") {
		t.Errorf("END line %q", end)
	}
	return rows
}

func TestInvestigateM2Syntax(t *testing.T) {
	if out, err := exec.Command("/bin/bash", "-n", inv2Script).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := inv2Copy(t, nil, []string{"inv2_steps() {", "inv2_steps() { if"})
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
	info, err := os.Stat(inv2Script)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o755 {
		t.Errorf("mode %o, want 755", mode)
	}
}

// TestInvestigateM2ScriptRule pins what a run cannot show: the kit reaches Chrome only
// through the frame, and its one other way to a pid is scratch pid, for a debug Chrome.
func TestInvestigateM2ScriptRule(t *testing.T) {
	script := cc2Read(t, inv2Script)
	for _, banned := range []string{"CC2_PID=", `/uidrive"`, "pg" + "rep", "/bin/ps", "osascript", "open -a", ".app/", "MacOS/", "kill -9", "kill -KILL"} {
		if strings.Contains(script, banned) {
			t.Errorf("the script has %q", banned)
		}
	}
	if n := strings.Count(script, "m1_scratch pid"); n != 1 {
		t.Errorf("%d calls of scratch pid, want the one in inv2_pid", n)
	}
	if n := strings.Count(script, `cc2_take_pid "`); n != 1 {
		t.Errorf("%d calls of cc2_take_pid, want the one in inv2_pid", n)
	}
}

// The dry form of criterion 1: each item and END, no stub, and no records.
func TestInvestigateM2DryRun(t *testing.T) {
	t.Parallel()
	script := inv2Copy(t, nil, nil)
	dir := inv2Bed(t, nil, nil)
	for _, bin := range []string{"", dir} {
		r := m1WantDryRun(t, "", script, dir, bin, append(slices.Clone(inv2IDs), "END"))
		if !strings.Contains(r.out, "PREREQ tool rsync: ") {
			t.Errorf("no rsync prerequisite:\n%s", r.out)
		}
		if strings.Contains(r.out, "RECORDS") {
			t.Errorf("a dry run has no records:\n%s", r.out)
		}
	}
}

func TestInvestigateM2ReadmeFaults(t *testing.T) {
	t.Parallel()
	body := "(async () => {\n  return 1;\n})();\n"
	for _, tt := range []struct {
		name  string
		pairs []string
		want  string
	}{
		{"no record line", []string{"Record: `I3` |", "Note: `I3` |"}, "0 record lines for I3"},
		{"no section", []string{"## `I3`:", "## I3:"}, "0 sections for I3"},
		{"two sections", []string{"## `I3`:", "## `I3`: One\n\n## `I3`:"}, "2 sections for I3"},
		{"two record lines", []string{"Record: `I3` |", "Record: `I3` | 1 | a=1\n\nRecord: `I3` |"}, "2 record lines for I3"},
		{"unknown id", []string{"Record: `I3` |", "Record: `I99` | 1 | a=1\n\nRecord: `I3` |"}, "unknown id I99"},
		{"no fence", []string{"```js snippet=i3", "```js"}, "no fence for snippet i3"},
		{"fence with no user", []string{"## `I4`:", "```js snippet=no-user\n" + body + "```\n\n## `I4`:"}, "fence no-user has no user"},
		{"two fences", []string{"## `I4`:", "```js snippet=i3\n" + body + "```\n\n## `I4`:"}, "2 fences for snippet i3"},
		{"bad shape", []string{"```js snippet=i3\n(async () => {", "```js snippet=i3\nconst a = 1;"}, "fence i3 breaks the shape rule"},
		{"top-level return", []string{"```js snippet=i9\n(async () => {", "```js snippet=i9\n(async () => {\n})();\nreturn 1;\n(async () => {"}, "fence i9 breaks the shape rule"},
		{"no prelude", []string{"```js snippet=prelude", "```js"}, "no fence for snippet prelude"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := cc2Stubs(t, nil)
			r := m1RunScript(t, "", inv2Copy(t, tt.pairs, nil), dir, "", "", "--dry-run")
			if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: README: ") || !strings.Contains(r.out, tt.want) {
				t.Errorf("exit %d, want 1 and %q:\n%s", r.code, tt.want, r.out)
			}
			if r.log != nil || strings.Contains(r.out, "STEP ") {
				t.Errorf("a step or a stub ran: %q\n%s", r.log, r.out)
			}
		})
	}
}

// The README and the list of run.sh agree: one section with the title, one record line
// with a spec, and one snippet for each item, in run order, with the owner of #123.
func TestInvestigateM2ReadmeMatchesItems(t *testing.T) {
	text := cc2Read(t, inv2Readme)
	records, fences := invRecords(t, text), invFences(t, text)
	var ids []string
	for _, item := range inv2Items(t) {
		ids = append(ids, item.id)
		if want := "## `" + item.id + "`: " + item.title + "\n"; !strings.Contains(text, want) {
			t.Errorf("no heading %q", want)
		}
		if records[item.id].spec == "" {
			t.Errorf("no record line for %s", item.id)
		}
		if fences[item.snippet] == "" {
			t.Errorf("no snippet %s for %s", item.snippet, item.id)
		}
		if item.owner != inv2Owners[item.id] {
			t.Errorf("%s: owner %s, want %s", item.id, item.owner, inv2Owners[item.id])
		}
		if item.kind != "debug" && item.kind != "debug+ui" {
			t.Errorf("%s: kind %q", item.id, item.kind)
		}
		uses := strings.Contains(fences[item.snippet], "inv.ask(")
		if uses != (item.kind == "debug+ui") {
			t.Errorf("%s: kind %s, but the snippet asks for shell help: %t", item.id, item.kind, uses)
		}
	}
	if !slices.Equal(ids, inv2IDs) {
		t.Errorf("items %q, want %q", ids, inv2IDs)
	}
}

// Each key of a record line is a field that the snippet of its item names, so a row
// cannot lose a field of the README.
func TestInvestigateM2SnippetKeys(t *testing.T) {
	text := cc2Read(t, inv2Readme)
	records, fences := invRecords(t, text), invFences(t, text)
	for _, item := range inv2Items(t) {
		fence := fences[item.snippet]
		for _, key := range records[item.id].keys {
			named := regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(key) + `(\]?)( =|:|")`)
			if !named.MatchString(fence) {
				t.Errorf("%s: snippet %s sets no field %s", item.id, item.snippet, key)
			}
		}
		if !strings.Contains(fence, `inv.done("`+item.id+`", `) {
			t.Errorf("%s: snippet %s does not return its record with inv.done", item.id, item.snippet)
		}
	}
}

func TestInvestigateM2Snippets(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node not found: %v", err)
	}
	names := slices.Sorted(maps.Keys(invFences(t, cc2Read(t, inv2Readme))))
	if len(names) != 13 {
		t.Errorf("%d fences, want 13: %q", len(names), names)
	}
	dir := cc2Stubs(t, nil)
	out := t.TempDir()
	if r := m1RunScript(t, "", inv2Copy(t, nil, nil), dir, "", "", "--snippets", out); r.code != 0 || r.log != nil {
		t.Fatalf("exit %d, log %q\n%s", r.code, r.log, r.out)
	}
	files, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(names) {
		t.Errorf("%d files, want %d", len(files), len(names))
	}
	for _, name := range names {
		path := filepath.Join(out, name+".js")
		if text, err := exec.Command("node", "--check", path).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", name, err, text)
		}
		if body := cc2Read(t, path); !strings.HasSuffix(body, "})();\n") || strings.Contains(body, "```") {
			t.Errorf("%s: not one clean snippet", name)
		}
	}
	script := inv2Copy(t, nil, nil)
	for _, args := range [][]string{{"--snippets"}, {"--snippets", "a", "b"}, {"--bad"}} {
		if r := m1RunScript(t, "", script, dir, "", "", args...); r.code != 2 || r.log != nil {
			t.Errorf("%q: exit %d, log %q, want 2\n%s", args, r.code, r.log, r.out)
		}
	}
}

// A good run: 12 verified rows in run order, END after the table, the token filled in
// each snippet, one setup of the test copy, and one debug Chrome for each item.
func TestInvestigateM2StubRun(t *testing.T) {
	t.Parallel()
	dir := inv2Bed(t, nil, nil)
	r := inv2Run(t, dir, "")
	if r.code != 0 || !strings.Contains(r.out, "RECORDS ") || strings.Contains(r.out, "NOTE FAIL") || strings.Contains(r.out, "D4-STOP") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	rows := inv2Want(t, dir)
	if !strings.Contains(rows["I1"].record, "none=v-none; ") || !strings.HasSuffix(rows["I1"].record, "source=v-source") {
		t.Errorf("I1 record %q", rows["I1"].record)
	}
	if rows["I1"].kind != "debug+ui" || rows["I2"].kind != "debug" {
		t.Errorf("kinds %q %q", rows["I1"].kind, rows["I2"].kind)
	}
	inv2WantPidRule(t, r.log)
	var setups, debugs []string
	for _, line := range r.log {
		switch {
		case strings.HasPrefix(line, "scratch setup "):
			setups = append(setups, line)
		case strings.HasPrefix(line, "scratch debug "):
			debugs = append(debugs, line)
		}
	}
	if len(setups) != 1 || !strings.Contains(setups[0], "--ext "+filepath.Join(dir, invOut, "ext-inv")) {
		t.Errorf("setups %q, want one of ext-inv", setups)
	}
	if len(debugs) != len(inv2IDs) {
		t.Errorf("%d debug runs, want %d: %q", len(debugs), len(inv2IDs), debugs)
	}
	for i, item := range inv2Items(t) {
		if i >= len(debugs) {
			break
		}
		if !strings.Contains(debugs[i], "--timeout "+item.limit+"s --profile Default ") ||
			!strings.HasSuffix(debugs[i], "/snippets/"+item.snippet+".js @"+filepath.Join(dir, "gate", "home")) {
			t.Errorf("debug run %d: %q", i, debugs[i])
		}
	}
	snippet := cc2Read(t, filepath.Join(dir, invOut, "snippets", "prelude.js"))
	if !strings.Contains(snippet, `const BASE = "http://127.0.0.1:43210";`) || strings.Contains(snippet, "__LBA_BASE__") {
		t.Errorf("the token is not filled:\n%s", snippet)
	}
	inv2WantTestCopy(t, dir)
}

// inv2WantTestCopy checks what the prepare of a run wrote: a test copy whose manifest
// adds only the server to that of the extension, the worker of the extension with no
// seam (#207), and a page copy with the folder of the answers.
func inv2WantTestCopy(t *testing.T, dir string) {
	t.Helper()
	copyDir := filepath.Join(dir, invOut, "ext-inv")
	if worker := cc2Read(t, filepath.Join(copyDir, "dist", "worker.js")); worker != "" {
		t.Errorf("worker %q, want the empty worker of the fixture extension", worker)
	}
	if _, err := os.Stat(filepath.Join(copyDir, "dist", "inv_seam.js")); !os.IsNotExist(err) {
		t.Errorf("a seam in the test copy: %v", err)
	}
	var manifest map[string]any
	if err := json.Unmarshal([]byte(cc2Read(t, filepath.Join(copyDir, "manifest.json"))), &manifest); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"version": "0.1.0", "host_permissions": []any{"http://127.0.0.1/*", "http://localhost/*"}}
	if !reflect.DeepEqual(manifest, want) {
		t.Errorf("manifest %v, want %v", manifest, want)
	}
	if info, err := os.Stat(filepath.Join(dir, invOut, "pages", "inv")); err != nil || !info.IsDir() {
		t.Errorf("no folder pages/inv: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, invOut, "pages", "m2", "empty.html")); err != nil {
		t.Errorf("no copy of the pages: %v", err)
	}
}

// A failed check is a finding: the row is failed with FAIL and the owner, a NOTE names
// it, and the exit code stays 0. Only that row changes.
func TestInvestigateM2FailedCheck(t *testing.T) {
	t.Parallel()
	dir := inv2Bed(t, func(results map[string]map[string]any) {
		results["i8"]["fails"] = map[string]any{"I8": []any{"D13: one", "D13: two"}}
	}, nil)
	r := inv2Run(t, dir, "")
	if r.code != 0 || !strings.Contains(r.out, "NOTE FAIL I8 (#134): D13: one / D13: two") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	rows := inv2Want(t, dir, "I8")
	if !strings.HasSuffix(rows["I8"].record, "; FAIL=D13: one / D13: two; owner=#134") {
		t.Errorf("I8 record %q", rows["I8"].record)
	}
}

// A key of the record line that the snippet leaves out says not measured, so the row
// keeps each field of the README.
func TestInvestigateM2MissingKey(t *testing.T) {
	t.Parallel()
	dir := inv2Bed(t, func(results map[string]map[string]any) {
		delete(results["i3"]["records"].(map[string]any)["I3"].(map[string]any), "nested_click")
	}, nil)
	if r := inv2Run(t, dir, ""); r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	rows := inv2Want(t, dir)
	if !strings.HasSuffix(rows["I3"].record, "; nested_click=not measured: the snippet gave no value") {
		t.Errorf("I3 record %q", rows["I3"].record)
	}
}

// An INV2_ONLY id that names no item stops the run before any step, also a dry one.
func TestInvestigateM2OnlyUnknown(t *testing.T) {
	t.Parallel()
	script := inv2Copy(t, nil, []string{"INV2_ONLY=${INV2_ONLY:-}", "INV2_ONLY='I3 i7'"})
	r := m1RunScript(t, "", script, cc2Stubs(t, nil), "", "", "--dry-run")
	if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: INV2_ONLY names no item i7") || strings.Contains(r.out, "STEP ") {
		t.Errorf("exit %d\n%s", r.code, r.out)
	}
}

// The stop rule of D4: b_background=no adds D4_STOP and a NOTE, and the failed check
// keeps its owner.
func TestInvestigateM2StopRule(t *testing.T) {
	t.Parallel()
	dir := inv2Bed(t, func(results map[string]map[string]any) {
		results["i1"]["records"].(map[string]any)["I1"].(map[string]any)["b_background"] = "no"
		results["i1"]["fails"] = map[string]any{"I1": []any{"D4: input does not reach a tab in the back under (b)"}}
	}, nil)
	r := inv2Run(t, dir, "")
	if r.code != 0 || !strings.Contains(r.out, "NOTE D4-STOP: ") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	rows := inv2Want(t, dir, "I1")
	if !strings.Contains(rows["I1"].record, "; b_background=no; ") || !strings.HasSuffix(rows["I1"].record, "; owner=#131; D4_STOP=yes") {
		t.Errorf("I1 record %q", rows["I1"].record)
	}
}

// A blocked item writes a failed row with BLOCKED and the reason, stops its Chrome, and
// the others still run. The run exits 1.
func TestInvestigateM2Blocked(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ mode, want string }{
		{"debug-throw-i5", "snippet i5 threw: Error: boom"},
		{"debug-false-i5", `snippet i5: ["the snippet passed 50000 ms",["so far"]]`},
		{"debug-silent-i5", "scratch debug exited with 1 and no line for i5: no target"},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			t.Parallel()
			dir := inv2Bed(t, nil, nil)
			r := inv2Run(t, dir, tt.mode)
			if r.code != 1 || !strings.Contains(r.out, "FAIL I5: "+tt.want) || !strings.Contains(r.out, "FAIL run: 1 steps failed") {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			rows := inv2Want(t, dir, "I5")
			if !strings.HasPrefix(rows["I5"].record, "BLOCKED: "+tt.want) {
				t.Errorf("I5 record %q", rows["I5"].record)
			}
		})
	}
	t.Run("no record", func(t *testing.T) {
		t.Parallel()
		dir := inv2Bed(t, func(results map[string]map[string]any) {
			results["i6"]["records"] = map[string]any{}
		}, nil)
		r := inv2Run(t, dir, "")
		if r.code != 1 || !strings.Contains(r.out, "FAIL I6: no record for I6 in i6.result") {
			t.Fatalf("exit %d\n%s", r.code, r.out)
		}
		inv2Want(t, dir, "I6")
	})
}

// A run that stops at a prerequisite writes no records file.
func TestInvestigateM2PrepareFails(t *testing.T) {
	t.Parallel()
	dir := inv2Bed(t, nil, nil)
	r := inv2Run(t, dir, "setup-fail")
	if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: scratch setup failed for the test copy") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	if _, err := os.Stat(filepath.Join(dir, invOut, "records-m2.md")); !os.IsNotExist(err) {
		t.Errorf("a records file after a failed prepare: %v", err)
	}
}

// inv2WantPidRule is m1WantPidRule with scratch pid as the source of a pid: the shell
// help takes the pid of a debug Chrome from it, which no M1 step does.
func inv2WantPidRule(t *testing.T, log []string) map[string]bool {
	t.Helper()
	var kept []string
	for _, line := range log {
		if !strings.HasPrefix(line, "scratch pid ") {
			kept = append(kept, line)
		}
	}
	pids, _, _ := m1WantPidRule(t, kept)
	return pids
}

// inv2WantLine returns one server log line of a request of a snippet.
func inv2WantLine(id, n, action string) string {
	return invLine("/204?page=inv&ev=want&id="+id+"&n="+n+"&v="+action, nil, nil, nil)
}

// The shell help reads each request once, acts on the pid of scratch pid, and writes one
// answer file. An unknown action is refused, and a request with a bad id gets nothing.
func TestInvestigateM2ShellHelp(t *testing.T) {
	t.Parallel()
	dir := inv2Bed(t, nil, map[string][]string{
		"i1": {
			inv2WantLine("I1", "1", "menu-read"), inv2WantLine("I1", "1", "menu-read"),
			inv2WantLine("I1", "2", "escape"), inv2WantLine("I1", "3", "rm-rf"),
			inv2WantLine("I1;x", "4", "escape"), inv2WantLine("I1", "5/../x", "escape"),
		},
	})
	r := inv2Run(t, dir, "")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	answers := filepath.Join(dir, invOut, "pages", "inv")
	for name, want := range map[string]string{
		"I1-1.json": `{"rc":"0","menu":"yes"}`,
		"I1-2.json": `{"rc":"0"}`,
		"I1-3.json": `{"rc":"refused"}`,
	} {
		if got := strings.TrimSpace(cc2Read(t, filepath.Join(answers, name))); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
	files, err := os.ReadDir(answers)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Errorf("%d answer files, want 3", len(files))
	}
	if _, err := os.Stat(filepath.Join(answers, "..", "x.json")); !os.IsNotExist(err) {
		t.Errorf("a key with a path wrote an answer outside inv/: %v", err)
	}
	if pids := inv2WantPidRule(t, r.log); len(pids) == 0 {
		t.Errorf("no pid from scratch pid: %q", r.log)
	}
	var lists, keys int
	for _, line := range r.log {
		switch {
		case strings.HasPrefix(line, "uidrive list ") && strings.HasSuffix(line, " --role AXMenu"):
			lists++
		case strings.HasPrefix(line, "uidrive key ") && strings.HasSuffix(line, " escape"):
			keys++
		}
	}
	if lists != 1 || keys != 1 {
		t.Errorf("%d menu reads and %d escape keys, want 1 each: %q", lists, keys, r.log)
	}
}

// inv2StopMenu is the toolbar menu that the INV rerun of 2026-11-20 read after the stop
// key (Chrome 158.0.8127.36, evidence I11-2-no-item.ax, rows 0 to 20): the item of the
// product has the title of the stopped agent (D24).
const inv2StopMenu = `[0] role=AXApplication depth=0 AXTitle="Chrome"
[1] role=AXWindow depth=1 frame=874,120,297,378
[2] role=AXGroup depth=2 frame=874,120,297,378
[3] role=AXGroup depth=3 frame=874,132,297,354
[4] role=AXMenu depth=4 frame=874,132,297,354
[5] role=AXMenuItem depth=5 AXTitle="Local Browser Agent" AXDescription="Local Browser Agent" frame=874,132,297,28
[6] role=AXMenuItem depth=5 frame=874,160,297,17
[7] role=AXMenuItem depth=5 AXTitle="Resume agent" AXDescription="Resume agent" frame=874,177,297,28
[8] role=AXMenuItem depth=5 frame=874,205,297,17
[9] role=AXMenuItem depth=5 AXTitle="This Can Read and Change Site Data" AXDescription="This Can Read and Change Site Data" frame=874,222,297,28
[10] role=AXMenu depth=6 frame=874,222,0,0
[11] role=AXMenuItem depth=5 frame=874,250,297,17
[12] role=AXMenuItem depth=5 AXTitle="Remove from Chrome" AXDescription="Remove from Chrome" frame=874,267,297,28
[13] role=AXMenuItem depth=5 AXTitle="Unpin" AXDescription="Unpin" frame=874,295,297,28
[14] role=AXMenuItem depth=5 frame=874,323,297,17
[15] role=AXMenuItem depth=5 AXTitle="Open Side Panel" AXDescription="Open Side Panel" frame=874,340,297,28
[16] role=AXMenuItem depth=5 frame=874,368,297,17
[17] role=AXMenuItem depth=5 AXTitle="Manage Extension" AXDescription="Manage Extension" frame=874,385,297,28
[18] role=AXMenuItem depth=5 AXTitle="View Web Permissions" AXDescription="View Web Permissions" frame=874,413,297,28
[19] role=AXMenuItem depth=5 frame=874,441,297,17
[20] role=AXMenuItem depth=5 AXTitle="Inspect Popup" AXDescription="Inspect Popup" frame=874,458,297,28
`

// The kill-switch acts of I11 read and press the item by the title of the stop state
// (D24, #207). On the menu of Chrome 158 after the stop key, the acts of a stopped agent
// find and press "Resume agent", and those of a running agent find no "Stop agent", the
// title that the kit read before #207. The I11 snippet asks for both pairs.
func TestInvestigateM2StopMenu(t *testing.T) {
	t.Parallel()
	fence := invFences(t, cc2Read(t, inv2Readme))["i11"]
	for _, want := range []string{`stopped ? "action-menu-stopped" : "action-menu"`, `stopped ? "resume-item" : "stop-item"`} {
		if !strings.Contains(fence, want) {
			t.Errorf("snippet i11 has no %s", want)
		}
	}
	dir := inv2Bed(t, nil, map[string][]string{
		"i11": {
			inv2WantLine("I11", "1", "action-menu-stopped"), inv2WantLine("I11", "2", "resume-item"),
			inv2WantLine("I11", "3", "action-menu"), inv2WantLine("I11", "4", "stop-item"),
		},
	})
	cc2Write(t, filepath.Join(dir, "canned", "menu"), inv2StopMenu, 0o600)
	r := inv2Run(t, dir, "")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	answers := filepath.Join(dir, invOut, "pages", "inv")
	for name, want := range map[string]string{
		"I11-1.json": `{"rc":"0","item":"yes"}`,
		"I11-2.json": `{"rc":"0"}`,
		"I11-3.json": `{"rc":"0","item":"no"}`,
		"I11-4.json": `{"rc":"4"}`,
	} {
		if got := strings.TrimSpace(cc2Read(t, filepath.Join(answers, name))); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
	// Only a read with no item saves the whole tree as evidence, and that tree has the menu.
	evidence := filepath.Join(dir, invOut, "evidence")
	if _, err := os.Stat(filepath.Join(evidence, "I11-1-no-item.ax")); !os.IsNotExist(err) {
		t.Errorf("a found item saved the tree: %v", err)
	}
	if tree := cc2Read(t, filepath.Join(evidence, "I11-3-no-item.ax")); tree != inv2StopMenu {
		t.Errorf("the tree of a missing item is %q, want the menu", tree)
	}
	var items []string
	for _, line := range r.log {
		if verb, rest, ok := strings.Cut(strings.TrimPrefix(line, "uidrive "), " "); ok && strings.Contains(rest, "--role AXMenuItem ") {
			_, sel, _ := strings.Cut(rest, "--role AXMenuItem ")
			items = append(items, verb+" "+sel)
		}
	}
	if want := []string{"list --name Resume agent", "press --name Resume agent", "list --name Stop agent", "press --name Stop agent"}; !slices.Equal(items, want) {
		t.Errorf("item calls %q, want %q", items, want)
	}
}

// The titles that run.sh reads and presses are those of the product (extension/src/stop.ts),
// and the snippet of I11 records the same two, so a change of a title in the product
// cannot leave the kit on the old one, as before #207.
func TestInvestigateM2StopTitles(t *testing.T) {
	t.Parallel()
	product, script := cc2Read(t, "../../extension/src/stop.ts"), cc2Read(t, inv2Script)
	fence := invFences(t, cc2Read(t, inv2Readme))["i11"]
	for _, pair := range [][2]string{{"STOP_TITLE", "INV2_STOP_TITLE"}, {"RESUME_TITLE", "INV2_RESUME_TITLE"}} {
		m := regexp.MustCompile(`(?m)^const ` + pair[0] + ` = "([^"]+)";$`).FindStringSubmatch(product)
		if m == nil {
			t.Fatalf("stop.ts has no %s", pair[0])
		}
		if want := pair[1] + "=\"" + m[1] + "\"\n"; !strings.Contains(script, "\n"+want) {
			t.Errorf("run.sh has no %q", want)
		}
		if !strings.Contains(fence, `"`+m[1]+`"`) {
			t.Errorf("snippet i11 has no %q", m[1])
		}
	}
}

// Each act that a snippet asks for is one that run.sh does, under the id of the item of
// the snippet, and the table of the README (Shell help) lists the acts of run.sh.
func TestInvestigateM2AskedActs(t *testing.T) {
	script, text := cc2Read(t, inv2Script), cc2Read(t, inv2Readme)
	_, body, _ := strings.Cut(script, "\ninv2_act() {\n")
	body, _, _ = strings.Cut(body, "\n}\n")
	var acts []string
	for _, m := range regexp.MustCompile(`(?m)^    ([a-z][a-z-]*(?: \| [a-z][a-z-]*)*)\) `).FindAllStringSubmatch(body, -1) {
		acts = append(acts, strings.Split(m[1], " | ")...)
	}
	if len(acts) == 0 {
		t.Fatal("no act in inv2_act")
	}
	fences := invFences(t, text)
	ask := regexp.MustCompile(`inv\.ask\("([^"]*)", ([^)]*)\)`)
	literal := regexp.MustCompile(`"([^"]*)"`)
	for _, item := range inv2Items(t) {
		for _, m := range ask.FindAllStringSubmatch(fences[item.snippet], -1) {
			if m[1] != item.id {
				t.Errorf("%s: snippet %s asks as %s", item.id, item.snippet, m[1])
			}
			names := literal.FindAllStringSubmatch(m[2], -1)
			if len(names) == 0 {
				t.Errorf("%s: %s names no act", item.id, m[0])
			}
			for _, name := range names {
				if !slices.Contains(acts, name[1]) {
					t.Errorf("%s: %s asks for %s, which run.sh does not do", item.id, m[0], name[1])
				}
			}
		}
	}
	_, table, _ := strings.Cut(text, "| Action | What `run.sh` does | Answer |\n|---|---|---|\n")
	table, _, _ = strings.Cut(table, "\n\n")
	var rows []string
	for _, m := range regexp.MustCompile("(?m)^\\| `([^`]*)` \\|").FindAllStringSubmatch(table, -1) {
		rows = append(rows, m[1])
	}
	if !slices.Equal(slices.Sorted(slices.Values(rows)), slices.Sorted(slices.Values(acts))) {
		t.Errorf("README acts %q, run.sh acts %q", rows, acts)
	}
}
