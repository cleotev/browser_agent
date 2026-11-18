//go:build lbatest

package acceptance

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests run test/investigate/run.sh with no Chrome, on the stub of the tests of
// m1_chrome.sh. G2 is the first real run, so each item gets a good row here and each
// failure path gets at least one failing reply. run.sh takes its Chrome through the
// frame, so a run here also proves the pid rule on what it calls.

const (
	invScript = "../investigate/run.sh"
	invReadme = "../investigate/README.md"
	invOut    = "gate/out"
	invChrome = "gate/home/Library/Application Support/Google/Chrome"
)

// invIDs is the run order of the items.
var invIDs = []string{
	"page-text-method", "focus-emulation", "event-order", "data-error-text", "ax-values",
	"ax-search-combobox", "ax-editable", "group-move", "tab-replaced", "complete-fires",
	"tab-read-drag", "history-dead-page", "debugger-bar", "navigate-method",
	"oi4-second-process", "oi5-wake", "onstartup-connect", "quit-eof", "host-per-profile",
	"last-active-profiles", "enable-column", "singleton-exit", "tool-list-size",
}

// invSteps is the dry output of a run.
func invSteps() []string { return slices.Concat([]string{"INV-BIND"}, invIDs, []string{"END"}) }

// invScriptKeys are the keys of a debug item that run.sh sets, not its snippet.
var invScriptKeys = map[string][]string{"page-text-method": {"code", "winner"}, "ax-editable": {"raw_nodes"}}

// invCopy writes a tree with run.sh, its README, the frame, and the two source files
// that name the methods, with the pairs applied. It returns the path of run.sh. A copy
// takes sqlite3 from M1_BIN, and it has no wait, because a stub takes no time.
func invCopy(t *testing.T, readmePairs, scriptPairs []string) string {
	t.Helper()
	frame := cc2Copy(t)
	tree := filepath.Dir(filepath.Dir(filepath.Dir(frame)))
	copyFile := func(from, to string, pairs ...string) {
		body := strings.NewReplacer(pairs...).Replace(cc2Read(t, from))
		cc2Write(t, filepath.Join(tree, to), body, 0o700)
	}
	copyFile(invReadme, "test/investigate/README.md", readmePairs...)
	copyFile("../../extension/src/nav_method.ts", "extension/src/nav_method.ts")
	copyFile("../../extension/src/tools/pageText.ts", "extension/src/tools/pageText.ts")
	copyFile(invScript, "test/investigate/run.sh", slices.Concat(scriptPairs, []string{
		"INV_SQLITE=${INV_SQLITE:-/usr/bin/sqlite3}", "INV_SQLITE=${INV_SQLITE:-$M1_BIN/sqlite3}",
		"INV_HISTORY_WAIT=${INV_HISTORY_WAIT:-12}", "INV_HISTORY_WAIT=${INV_HISTORY_WAIT:-0}",
		"INV_HOST_WAIT=${INV_HOST_WAIT:-20}", "INV_HOST_WAIT=${INV_HOST_WAIT:-0}",
		"INV_QUIT_WAIT=${INV_QUIT_WAIT:-15}", "INV_QUIT_WAIT=${INV_QUIT_WAIT:-0}",
	})...)
	return filepath.Join(tree, "test", "investigate", "run.sh")
}

// invItem is one row of INV_ITEMS.
type invItem struct{ id, kind, snippet, title string }

func invItems(t *testing.T) []invItem {
	t.Helper()
	_, rest, ok := strings.Cut(cc2Read(t, invScript), "INV_ITEMS='")
	list, _, closed := strings.Cut(rest, "'\n")
	if !ok || !closed {
		t.Fatal("no INV_ITEMS")
	}
	var items []invItem
	for line := range strings.Lines(list) {
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) != 4 {
			t.Fatalf("line %q", line)
		}
		items = append(items, invItem{f[0], f[1], f[2], f[3]})
	}
	return items
}

// invRecord is one Record: line of the README.
type invRecord struct {
	id, spec string
	keys     []string
}

var invRecordLine = regexp.MustCompile("^Record: `([^`]+)` \\| ([^|]+) \\| (.+)$")

func invRecords(t *testing.T, text string) map[string]invRecord {
	t.Helper()
	records := map[string]invRecord{}
	for line := range strings.Lines(text) {
		m := invRecordLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		r := invRecord{id: m[1], spec: m[2]}
		for _, field := range strings.Split(m[3], "; ") {
			key, _, ok := strings.Cut(field, "=")
			if !ok {
				t.Fatalf("%s: field %q", m[1], field)
			}
			r.keys = append(r.keys, key)
		}
		records[r.id] = r
	}
	return records
}

// invFences returns the text of each snippet fence of the README, by name.
func invFences(t *testing.T, text string) map[string]string {
	t.Helper()
	fences := map[string]string{}
	name := ""
	for line := range strings.Lines(text) {
		switch {
		case strings.HasPrefix(line, "```js snippet="):
			name = strings.TrimSpace(strings.TrimPrefix(line, "```js snippet="))
		case name != "" && strings.TrimSpace(line) == "```":
			name = ""
		case name != "":
			fences[name] += line
		}
	}
	return fences
}

// invLine returns one line of server.log.
func invLine(path string, sfu, sfs, ref any) string {
	line, err := json.Marshal(map[string]any{
		"time": "t", "method": "GET", "path": path, "sec_fetch_user": sfu, "sec_fetch_site": sfs, "referer": ref,
	})
	if err != nil {
		panic(err)
	}
	return string(line)
}

func invVia(via string, sfu, sfs, ref any) string {
	return invLine("/text.html?via="+via, sfu, sfs, ref)
}

func invViewport(run, ev string, inner int) string {
	return invLine(fmt.Sprintf("/204?page=viewport&run=%s&ev=%s&inner=%d&outer=1000&vis=visible", run, ev, inner), nil, nil, nil)
}

// invHiddenLoad is the load line of a background tab, with another height.
func invHiddenLoad(run string) string {
	return invLine(fmt.Sprintf("/204?page=viewport&run=%s&ev=load&inner=802&outer=0&vis=hidden", run), nil, nil, nil)
}

// invBarLines is what a tab that came to the front gives: the hidden load, then the
// height with no bar, the bar opening, and the bar closing.
func invBarLines(run string, inners ...int) []string {
	lines := []string{invHiddenLoad(run)}
	for _, inner := range inners {
		lines = append(lines, invViewport(run, "resize", inner))
	}
	return lines
}

// invResults returns the result of each snippet of a good run, with each field that a
// snippet sets taken from the README. Counts tie, so the method of the code stays.
func invResults(t *testing.T) map[string]map[string]any {
	t.Helper()
	records := invRecords(t, cc2Read(t, invReadme))
	results := map[string]map[string]any{}
	add := func(snippet, id string, fields map[string]any) {
		if results[snippet] == nil {
			results[snippet] = map[string]any{"ok": true, "records": map[string]any{}, "detail": map[string]any{}}
		}
		results[snippet]["records"].(map[string]any)[id] = fields
	}
	for _, item := range invItems(t) {
		if item.kind != "debug" {
			continue
		}
		fields := map[string]any{}
		for _, key := range records[item.id].keys {
			if !slices.Contains(invScriptKeys[item.id], key) {
				fields[key] = "v"
			}
		}
		add(item.snippet, item.id, fields)
	}
	maps.Copy(results["page-text-method"]["records"].(map[string]any)["page-text-method"].(map[string]any), map[string]any{
		"ax_leaks": 1, "snap_leaks": 1, "ax_lost": 0, "snap_lost": 0, "real_pages": "3/3",
	})
	add("navigate-method", "navigate-method", map[string]any{"page_navigate_type": "typed", "tabs_update_type": "link", "history_keys": "id,transitionType,url"})
	add("bar-height", "debugger-bar", map[string]any{})
	nodes := []any{}
	for _, marker := range []string{"LBA-DROP-CONTENTEDITABLE", "LBA-DROP-CE-PLAIN", "LBA-DROP-CE-ROLE"} {
		nodes = append(nodes, map[string]any{
			"page": "fields.html", "marker": marker, "node": map[string]any{"nodeId": "1"},
			"text_children": []any{map[string]any{"nodeId": "2"}},
		})
	}
	results["ax-values"]["detail"] = map[string]any{"editable_nodes": nodes}
	return results
}

// invSet is what a test can change before a run.
type invSet struct {
	cc1     *cc1Set
	results map[string]map[string]any
	lines   map[string][]string // Canned server lines, by file name under canned/.
	reports map[string]string   // The report of each verb of investigate.
}

// invGoodReports are the reports of investigate. The README has the form.
var invGoodReports = map[string]string{
	"toolsize": `method bytes/4 rounded up
tool navigate bytes=400 tokens=100
measured screenshot=off tools=11 bytes=4000 tokens=1000
measured screenshot=on tools=12 bytes=5000 tokens=1250
draft hand_over bytes=800 tokens=200
draft_field act.field bytes=80 tokens=20
projection screenshot=on tools=14 bytes=11000 tokens=2750 over_budget=false
projection screenshot=off tools=13 bytes=10000 tokens=2500 over_budget=false
`,
	"enable": `tool=browser_status calls=2 known=2 unknown=0 truncated=0 cdp= enable=none row=yes
tool=browser_launch calls=1 known=1 unknown=0 truncated=0 cdp= enable=none row=no
tool=navigate calls=3 known=3 unknown=0 truncated=0 cdp=Page.getNavigationHistory,Page.navigate enable=none row=yes
`,
}

// invBed returns the stubs of a good run, with change applied. The typed line equals
// Page.navigate, which is the method of the code, so a good run has no DEFECT.
func invBed(t *testing.T, change func(*invSet)) string {
	t.Helper()
	status := cc1Status(t)
	detached := cc1Block(t, map[string]any{
		"events": []any{map[string]any{"name": "debugger_detached", "tab_ids": []int{12}, "reason": "canceled_by_user"}},
		"result": map[string]any{"paired": true, "group": []any{}},
	})
	viewport := cc1Site + "/viewport.html?run=bar"
	set := invSet{
		results: invResults(t),
		lines: map[string][]string{
			"via-typed":               {invVia("typed", "?1", "none", nil)},
			"via-page-navigate-proof": {invVia("page-navigate-proof", "?1", "none", nil)},
			"via-page-navigate":       {invVia("page-navigate", "?1", "none", nil)},
			"via-tabs-update":         {invVia("tabs-update", nil, "none", nil)},
			"bar":                     invBarLines("bar", 900, 880, 860, 880, 900),
			"bar-height":              {invViewport("bar-height", "load", 900), invViewport("bar-height", "resize", 850), invViewport("bar-height", "resize", 900)},
		},
		reports: maps.Clone(invGoodReports),
	}
	dir := cc1Bed(t, func(s *cc1Set) {
		maps.Copy(s.canned, map[string][]string{
			"bar": {
				cc2Reply(1, cc1Page(t, 12, viewport, "LBA viewport", nil)),
				cc2Reply(3, cc1Page(t, 12, viewport, "LBA viewport", nil, "LBA-VIEWPORT-MARKER")),
				cc2Reply(5, detached), cc2Reply(6, cc1Fail("debugger_detached")),
			},
			"nav-proof":  {cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, cc1Site+"/text.html?via=page-navigate-proof", "direct"))},
			"oi5":        {cc2Reply(1, cc1Fail("no_browser")), cc2Reply(2, cc2Launch("Default", true)), cc2Reply(3, status)},
			"quit":       {cc2Reply(1, status), cc2Reply(3, cc1Fail("no_browser"))},
			"inv-enable": {cc2Reply(1, status)},
		})
		s.ax = cc1AX + `[7] role=AXStaticText depth=9 AXValue="Local Browser Agent started debugging this browser"` + "\n"
		set.cc1 = s
		if change != nil {
			change(&set)
		}
	})
	stub := cc2Read(t, filepath.Join("testdata", "m1stub.sh"))
	for _, tool := range []string{"pgrep", "sqlite3", "investigate"} {
		cc2Write(t, filepath.Join(dir, tool), stub, 0o700)
	}
	for name, result := range set.results {
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		cc2Write(t, filepath.Join(dir, "canned", "debug", name+".json"), string(data), 0o600)
	}
	for name, lines := range set.lines {
		cc2Write(t, filepath.Join(dir, "canned", name), strings.Join(lines, "\n")+"\n", 0o600)
	}
	for verb, report := range set.reports {
		cc2Write(t, filepath.Join(dir, "canned", verb+".txt"), report, 0o600)
	}
	chrome := filepath.Join(dir, invChrome)
	cc2Write(t, filepath.Join(chrome, "Default", "History"), "", 0o600)
	cc2Write(t, filepath.Join(chrome, "Local State"),
		`{"profile":{"last_used":"Profile 1","last_active_profiles":["Default","Profile 1"],"info_cache":{"Default":{},"Profile 1":{}}}}`, 0o600)
	return dir
}

// invRunScript runs this copy of run.sh on the stubs in dir.
func invRunScript(t *testing.T, dir, mode, script string) cc2ScriptRun {
	t.Helper()
	return m1RunScript(t, "", script, dir, mode, dir)
}

// invRun runs a plain copy of run.sh.
func invRun(t *testing.T, dir, mode string) cc2ScriptRun {
	t.Helper()
	return invRunScript(t, dir, mode, invCopy(t, nil, nil))
}

// invFields returns the fields that a snippet gives for one item.
func invFields(s *invSet, snippet, id string) map[string]any {
	return s.results[snippet]["records"].(map[string]any)[id].(map[string]any)
}

// invWantRecord checks that a record holds each text.
func invWantRecord(t *testing.T, record string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(record, want) {
			t.Errorf("no %q in %q", want, record)
		}
	}
}

// invRow is one row of records.md.
type invRow struct{ date, chrome, kind, spec, status, record string }

func invRows(t *testing.T, dir string) map[string]invRow {
	t.Helper()
	text := cc2Read(t, filepath.Join(dir, invOut, "records.md"))
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if lines[0] != "| Date | Chrome | ID | Kind | Spec | Status | Record |" {
		t.Fatalf("header %q", lines[0])
	}
	rows := map[string]invRow{}
	for _, line := range lines[2:] {
		f := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "| "), " |"), " | ")
		if len(f) != 7 {
			t.Fatalf("row %q has %d cells", line, len(f))
		}
		if _, dup := rows[f[2]]; dup {
			t.Errorf("two rows for %s", f[2])
		}
		rows[f[2]] = invRow{f[0], f[1], f[3], f[4], f[5], f[6]}
	}
	return rows
}

// invWantPidRule is m1WantPidRule with the two host reads of run.sh. A child list must
// name the Chrome of that moment, and a comm line gives a pid back to no other tool.
func invWantPidRule(t *testing.T, log []string) (pids map[string]bool) {
	t.Helper()
	pid := ""
	var kept []string
	for _, line := range log {
		f := strings.Fields(line)
		switch {
		case f[0] == "printed":
			pid = f[1]
		case f[0] == "scratch" && f[1] == "stop":
			pid = ""
		case f[0] == "pgrep":
			if line != "pgrep -P "+pid {
				t.Errorf("%q, want pid %q", line, pid)
			}
			continue
		case strings.HasPrefix(line, "ps -o comm= -p "):
			continue
		}
		kept = append(kept, line)
	}
	pids, _, _ = m1WantPidRule(t, kept)
	return pids
}

// invWantBlocked checks that only the items of ids are blocked, each with the reason,
// that the rest are verified, and that END ran.
func invWantBlocked(t *testing.T, r cc2ScriptRun, dir string, reason string, ids ...string) {
	t.Helper()
	if r.code != 1 || !strings.Contains(r.out, fmt.Sprintf("FAIL run: %d steps failed", len(ids))) {
		t.Errorf("exit %d, want 1 and %d failed steps:\n%s", r.code, len(ids), r.out)
	}
	rows := invRows(t, dir)
	for _, id := range invSteps() {
		row, ok := rows[id]
		switch {
		case !ok:
			t.Errorf("no row for %s", id)
		case slices.Contains(ids, id):
			if row.status != "blocked" || !strings.HasPrefix(row.record, "BLOCKED: ") || !strings.Contains(row.record, reason) {
				t.Errorf("%s: %+v, want blocked with %q", id, row, reason)
			}
		case row.status != "verified":
			t.Errorf("%s: %+v, want verified", id, row)
		}
	}
	if len(r.log) == 0 || !strings.HasPrefix(r.log[len(r.log)-1], "scratch stop --pass") {
		t.Errorf("the run did not end with stop --pass: %q", r.log)
	}
}

func TestInvestigateSyntax(t *testing.T) {
	if out, err := exec.Command("/bin/bash", "-n", invScript).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := invCopy(t, nil, []string{"inv_steps() {", "inv_steps() { if"})
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

func TestInvestigateExecutable(t *testing.T) {
	info, err := os.Stat(invScript)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o755 {
		t.Errorf("mode %o, want 755", mode)
	}
}

func TestInvestigateDryRun(t *testing.T) {
	t.Parallel()
	script := invCopy(t, nil, nil)
	dir := invBed(t, nil)
	for _, bin := range []string{"", dir} {
		r := m1WantDryRun(t, "", script, dir, bin, invSteps())
		for _, want := range []string{"PREREQ tool investigate: ", "PREREQ sqlite3: ", "https://en.wikipedia.org/wiki/Web_browser"} {
			if !strings.Contains(r.out, want) {
				t.Errorf("no %q:\n%s", want, r.out)
			}
		}
		if strings.Contains(r.out, "RECORDS") {
			t.Errorf("a dry run has no records:\n%s", r.out)
		}
	}
}

func TestInvestigateDryRunReadmeFaults(t *testing.T) {
	t.Parallel()
	body := "(async () => {\n  return 1;\n})();\n"
	for _, tt := range []struct {
		name  string
		pairs []string
		want  string
	}{
		{"no record line", []string{"Record: `quit-eof` |", "Note: `quit-eof` |"}, "0 record lines for quit-eof"},
		{"no section", []string{"## `quit-eof`:", "## quit-eof:"}, "0 sections for quit-eof"},
		{"two sections", []string{"## `quit-eof`:", "## `quit-eof`: One\n\n## `quit-eof`:"}, "2 sections for quit-eof"},
		{"two record lines", []string{"Record: `quit-eof` |", "Record: `quit-eof` | 1 | a=1\n\nRecord: `quit-eof` |"}, "2 record lines for quit-eof"},
		{"unknown id", []string{"Record: `quit-eof` |", "Record: `no-such` | 1 | a=1\n\nRecord: `quit-eof` |"}, "unknown id no-such"},
		{"no fence", []string{"```js snippet=group-move", "```js"}, "no fence for snippet group-move"},
		{"fence with no user", []string{"# Open questions", "```js snippet=no-user\n" + body + "```\n\n# Open questions"}, "fence no-user has no user"},
		{"two fences", []string{"# Open questions", "```js snippet=group-move\n" + body + "```\n\n# Open questions"}, "2 fences for snippet group-move"},
		{"bad shape", []string{"```js snippet=group-move\n(async () => {", "```js snippet=group-move\nconst a = 1;"}, "fence group-move breaks the shape rule"},
		{"no prelude", []string{"```js snippet=prelude", "```js"}, "no fence for snippet prelude"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := cc2Stubs(t, nil)
			r := m1RunScript(t, "", invCopy(t, tt.pairs, nil), dir, "", "", "--dry-run")
			if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: README: ") || !strings.Contains(r.out, tt.want) {
				t.Errorf("exit %d, want 1 and %q:\n%s", r.code, tt.want, r.out)
			}
			if r.log != nil || strings.Contains(r.out, "STEP ") {
				t.Errorf("a step or a stub ran: %q\n%s", r.log, r.out)
			}
		})
	}
	t.Run("every fault at once", func(t *testing.T) {
		t.Parallel()
		dir := cc2Stubs(t, nil)
		pairs := []string{"Record: `quit-eof` |", "Note: `quit-eof` |", "## `oi5-wake`:", "## oi5-wake:"}
		r := m1RunScript(t, "", invCopy(t, pairs, nil), dir, "", "", "--dry-run")
		for _, want := range []string{"0 record lines for quit-eof", "0 sections for oi5-wake"} {
			if !strings.Contains(r.out, want) {
				t.Errorf("no %q:\n%s", want, r.out)
			}
		}
	})
}

func TestInvestigateNoFunction(t *testing.T) {
	t.Parallel()
	dir := cc2Stubs(t, nil)
	script := invCopy(t, nil, []string{"inv_quit_eof() {", "inv_gone_away() {"})
	r := m1RunScript(t, "", script, dir, "", "", "--dry-run")
	if r.code != 1 || !strings.Contains(r.out, "FAIL quit-eof: no function inv_quit_eof") || r.log != nil {
		t.Errorf("exit %d, log %q\n%s", r.code, r.log, r.out)
	}
}

func TestInvestigateReadmeCounts(t *testing.T) {
	text := cc2Read(t, invReadme)
	var groups []int
	sections := 0
	for line := range strings.Lines(text) {
		switch {
		case line == "# M1 investigation kit\n": // The title of the file.
		case strings.HasPrefix(line, "# "):
			groups = append(groups, 0)
		case strings.HasPrefix(line, "## `"):
			sections++
			if len(groups) == 0 {
				t.Fatalf("section before a group: %q", line)
			}
			groups[len(groups)-1]++
		}
	}
	if want := []int{8, 7, 4, 4}; !slices.Equal(groups, want) {
		t.Errorf("groups %v, want %v", groups, want)
	}
	records := invRecords(t, text)
	if len(records) != 23 || sections != 23 {
		t.Errorf("%d records, %d sections, want 23", len(records), sections)
	}
	got := []string{}
	for _, item := range invItems(t) {
		if !strings.Contains(text, "## `"+item.id+"`: ") {
			t.Errorf("no section for %s", item.id)
		}
		if records[item.id].spec == "" {
			t.Errorf("no spec for %s", item.id)
		}
		got = append(got, item.id)
	}
	if !slices.Equal(got, invIDs) {
		t.Errorf("items %q, want %q", got, invIDs)
	}
}

func TestInvestigateReadmeTitles(t *testing.T) {
	text := cc2Read(t, invReadme)
	for _, item := range invItems(t) {
		if want := "## `" + item.id + "`: " + item.title + "\n"; !strings.Contains(text, want) {
			t.Errorf("no heading %q", want)
		}
	}
}

func TestInvestigateSnippetsCheck(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node not found: %v", err)
	}
	names := slices.Sorted(maps.Keys(invFences(t, cc2Read(t, invReadme))))
	if len(names) != 13 {
		t.Errorf("%d fences, want 13: %q", len(names), names)
	}
	written := func(script string) string {
		dir := cc2Stubs(t, nil)
		out := t.TempDir()
		r := m1RunScript(t, "", script, dir, "", "", "--snippets", out)
		if r.code != 0 || r.log != nil {
			t.Fatalf("exit %d, log %q\n%s", r.code, r.log, r.out)
		}
		return out
	}
	out := written(invCopy(t, nil, nil))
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
	bad := written(invCopy(t, []string{"const sleep = (ms)", "const sleep = = (ms)"}, nil))
	if text, err := exec.Command("node", "--check", filepath.Join(bad, "prelude.js")).CombinedOutput(); err == nil {
		t.Errorf("node --check passed a syntax error:\n%s", text)
	}
	dir := cc2Stubs(t, nil)
	script := invCopy(t, nil, nil)
	for _, args := range [][]string{{"--snippets"}, {"--snippets", "a", "b"}, {"--bad"}} {
		if r := m1RunScript(t, "", script, dir, "", "", args...); r.code != 2 || r.log != nil {
			t.Errorf("%q: exit %d, log %q, want 2\n%s", args, r.code, r.log, r.out)
		}
	}
}

// node --check treats a .js file as CommonJS, so it passes a top-level return, and
// Runtime.evaluate refuses one. So the shape rule must catch each place of it.
func TestInvestigateSnippetShape(t *testing.T) {
	t.Parallel()
	fence := "```js snippet=tab-replaced\n"
	for _, tt := range []struct{ name, new string }{
		{"first line", fence + "return 1;\n(async () => {"},
		{"plain code", fence + "const a = 1;\n(async () => {"},
		{"middle", fence + "(async () => {\n})();\nreturn 1;\n(async () => {"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pairs := []string{fence + "(async () => {", tt.new}
			dir := cc2Stubs(t, nil)
			r := m1RunScript(t, "", invCopy(t, pairs, nil), dir, "", "", "--dry-run")
			if r.code != 1 || !strings.Contains(r.out, "fence tab-replaced breaks the shape rule") {
				t.Errorf("exit %d\n%s", r.code, r.out)
			}
		})
	}
}

func TestInvestigateSnippetKeys(t *testing.T) {
	text := cc2Read(t, invReadme)
	records, fences := invRecords(t, text), invFences(t, text)
	for _, item := range invItems(t) {
		if item.kind != "debug" {
			continue
		}
		body, ok := fences[item.snippet]
		if !ok {
			t.Fatalf("%s: no fence %s", item.id, item.snippet)
		}
		if !strings.Contains(body, `"`+item.id+`"`) {
			t.Errorf("%s: snippet %s has no record for it", item.id, item.snippet)
		}
		for _, key := range records[item.id].keys {
			if slices.Contains(invScriptKeys[item.id], key) {
				continue
			}
			if !regexp.MustCompile(`\b` + key + `\b`).MatchString(body) {
				t.Errorf("%s: key %s is not in snippet %s", item.id, key, item.snippet)
			}
		}
	}
	for name, body := range fences {
		if name != "prelude" && !strings.Contains(body, "inv.item(") {
			t.Errorf("snippet %s has no inv.item", name)
		}
		if name != "prelude" && name != "complete-fires" && strings.Contains(body, "Page.enable") {
			t.Errorf("snippet %s sends Page.enable", name)
		}
	}
}

func TestInvestigateSnippetFieldRoles(t *testing.T) {
	roles := regexp.MustCompile(`FIELD_ROLES = new Set(?:<unknown>)?\(\[([^\]]*)\]\)`)
	set := func(text string) []string {
		m := roles.FindStringSubmatch(text)
		if m == nil {
			t.Fatal("no FIELD_ROLES")
		}
		list := regexp.MustCompile(`"([^"]+)"`).FindAllString(m[1], -1)
		slices.Sort(list)
		return list
	}
	prelude := invFences(t, cc2Read(t, invReadme))["prelude"]
	if got, want := set(prelude), set(cc2Read(t, "../../extension/src/tools/pageText.ts")); !slices.Equal(got, want) {
		t.Errorf("prelude %q, pageText.ts %q", got, want)
	}
}

// invWalk returns TEXT_ROLE, NOT_EDITABLE, isEditable, and textNames of text with no comment, no
// indent, and no TS type, so the source and the prelude can be compared.
func invWalk(t *testing.T, text string) string {
	t.Helper()
	lines := slices.Collect(strings.Lines(text))
	at := func(head string) int {
		start := slices.IndexFunc(lines, regexp.MustCompile(`^\s*`+head).MatchString)
		if start < 0 {
			t.Fatalf("no line for %s", head)
		}
		return start
	}
	var walk []string
	for _, head := range []string{`const TEXT_ROLE = `, `const NOT_EDITABLE = `} {
		walk = append(walk, strings.TrimSpace(lines[at(head)]))
	}
	body := func(head string) {
		start := at(head)
		indent := lines[start][:len(lines[start])-len(strings.TrimLeft(lines[start], " "))]
		for _, line := range lines[start+1:] {
			if strings.HasPrefix(line, indent+"}") {
				return
			}
			if line = strings.TrimSpace(line); !strings.HasPrefix(line, "//") {
				walk = append(walk, line)
			}
		}
		t.Fatalf("no end for %s", head)
	}
	body(`(function isEditable\(|const isEditable = )`)
	body(`(function textNames\(|const textNames = )`)
	return strings.NewReplacer("new Set<unknown>(", "new Set(", "const names: string[] = ", "const names = ").Replace(strings.Join(walk, "\n"))
}

// The prelude holds a copy of the walk, so G2 must measure the code that ships.
func TestInvestigateSnippetWalk(t *testing.T) {
	prelude := invFences(t, cc2Read(t, invReadme))["prelude"]
	source := invWalk(t, cc2Read(t, "../../extension/src/tools/pageText.ts"))
	if got := invWalk(t, prelude); got != source {
		t.Errorf("the walk of the prelude:\n%s\nthe walk of pageText.ts:\n%s", got, source)
	}
	stale := strings.Replace(prelude, " || isEditable(node)", "", 1)
	if stale == prelude || invWalk(t, stale) == source {
		t.Error("a prelude with no isEditable in the walk must differ from pageText.ts")
	}
}

// TestInvestigateScriptRule pins what a run cannot show: run.sh has no way to a pid,
// to Chrome, or to a file of Chrome but the ones of the frame.
func TestInvestigateScriptRule(t *testing.T) {
	script := cc2Read(t, invScript)
	var code []string
	for line := range strings.Lines(script) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	body := strings.Join(code, "")
	for _, banned := range []string{
		"CC2_PID=", `/uidrive"`, "scratch pid", "/bin/ps", ".app/", "MacOS/", "CC2_CHROME", "open -a", "osascript",
		"LBA_TEST_CHROME_HOME", "Application Support", "M1_CHROME_DIR", "$(m1_scratch_file", "$(m1_scratch_home", "$(inv_need_pid",
	} {
		if strings.Contains(script, banned) {
			t.Errorf("the script has %q", banned)
		}
	}
	if strings.Count(script, "pgrep") != 1 || strings.Count(script, `pgrep -P "$CC2_PID"`) != 1 {
		t.Errorf("want one child list, on CC2_PID")
	}
	if n := strings.Count(script, "\n  m1_scratch_file investigate "); n != 2 {
		t.Errorf("%d reads of a Chrome file, want History and Local State, each by a plain call", n)
	}
	if n := strings.Count(body, "\n  inv_need_pid\n"); n != 4 {
		t.Errorf("%d plain pid checks, want inv_children and its three callers", n)
	}
	if n := strings.Count(script, "m1_scratch second"); n != 1 {
		t.Errorf("%d calls of second, want the one in inv_second", n)
	}
	for _, line := range code {
		if regexp.MustCompile(`\bkill\b`).MatchString(line) && !strings.Contains(line, `while kill -0 "$1" 2> /dev/null; do`) {
			t.Errorf("a signal other than 0: %q", line)
		}
		if strings.Contains(line, "$(inv_hosts") && !strings.Contains(line, "$(inv_hosts | wc -l") && !strings.Contains(line, "$(inv_hosts | head -n 1)") {
			t.Errorf("a host pid reaches more than a count or signal 0: %q", line)
		}
		if strings.Contains(line, "$(inv_children") && !strings.Contains(line, "for child in $(inv_children); do") {
			t.Errorf("a child pid leaves its loop: %q", line)
		}
		if strings.Contains(line, `"$host"`) && !strings.Contains(line, `[ -n "$host" ]`) && !strings.Contains(line, `inv_gone "$host"`) {
			t.Errorf("a host pid reaches another call: %q", line)
		}
		if strings.Contains(line, `"$child"`) && !strings.Contains(line, `ps -o comm= -p "$child"`) && !strings.Contains(line, `printf '%s\n' "$child"`) {
			t.Errorf("a child pid reaches another call: %q", line)
		}
	}
	if !strings.Contains(body, `cc2_ui press --menu --name Quit`) {
		t.Error("the menu press must go through cc2_ui")
	}
}

func TestInvestigateStubRun(t *testing.T) {
	t.Parallel()
	dir := invBed(t, nil)
	r := invRun(t, dir, "")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	for _, banned := range []string{"FAIL ", "NOTE DEFECT", "NOTE REPORT"} {
		if strings.Contains(r.out, banned) {
			t.Errorf("a good run has %q:\n%s", banned, r.out)
		}
	}
	out := filepath.Join(dir, invOut)
	if !strings.Contains(r.out, "RECORDS "+filepath.Join(out, "records.md")) {
		t.Errorf("no RECORDS line:\n%s", r.out)
	}
	rows := invRows(t, dir)
	if len(rows) != len(invSteps()) {
		t.Errorf("%d rows, want %d", len(rows), len(invSteps()))
	}
	records := invRecords(t, cc2Read(t, invReadme))
	items := invItems(t)
	for _, item := range items {
		row := rows[item.id]
		if row.status != "verified" || row.chrome != "1.2.3.4" || row.kind != item.kind || row.spec != records[item.id].spec {
			t.Errorf("%s: %+v", item.id, row)
		}
		if strings.Contains(row.record, "DEFECT") {
			t.Errorf("%s: %q", item.id, row.record)
		}
		for _, key := range records[item.id].keys {
			if !regexp.MustCompile(`(^|; )` + key + `=`).MatchString(row.record) {
				t.Errorf("%s: no key %s in %q", item.id, key, row.record)
			}
		}
	}
	for _, id := range []string{"INV-BIND", "END"} {
		if row := rows[id]; row.status != "verified" || row.kind != "-" || row.spec != "-" {
			t.Errorf("%s: %+v", id, row)
		}
	}
	for id, want := range map[string][]string{
		"debugger-bar":         {"inner_before=900", "inner_after=860", "inner_end=900", "inner_delta=40", "inner_source=proof", "detach=canceled_by_user", "bar_after_cancel=no", "started debugging this browser"},
		"navigate-method":      {"code=page-navigate", "typed=sfu=?1,sfs=none,ref=null", "typed_tab=yes", "typed_type=1", "tabs_update=sfu=null,sfs=none,ref=null", "winner=page-navigate", "diff_12_5=no", "flag_effect=no"},
		"ax-editable":          {"raw_nodes=evidence/ax-editable-nodes.json"},
		"page-text-method":     {"code=ax", "winner=ax", "real_pages=3/3"},
		"oi4-second-process":   {"open_exit=0", "closed_output=Opening in existing browser session.", "windows_before=1", "windows_after=1", "lock_kept=yes"},
		"oi5-wake":             {"status_before=no_browser", "started=true", "hello=yes", "host=1", "wake=onStartup"},
		"onstartup-connect":    {"host=1", "first_tool=none", "hello=yes"},
		"quit-eof":             {"how=menu", "host_gone_s=0", "daemon_after=no_browser"},
		"host-per-profile":     {"profiles=2", "hosts=2", "one_per_profile=yes"},
		"last-active-profiles": {`last_used="Profile 1"`, `last_active_profiles=["Default","Profile 1"]`, `info_cache=["Default","Profile 1"]`},
		"enable-column":        {"navigate:Page.getNavigationHistory+Page.navigate:none", "unknown=none", "note=browser_launch has no row in spec 18.1, a fixed fact and not a measure"},
		"singleton-exit":       {"open_exit=0", "closed_exit=0", "nonzero=no"},
		"tool-list-size":       {"bytes=4000; ", "tokens=1000; ", "projection_on=2750", "projection_off=2500", "over_budget=no"},
	} {
		invWantRecord(t, rows[id].record, want...)
	}
	for _, id := range invIDs {
		if strings.Contains(rows[id].record, "=unknown") || strings.Contains(rows[id].record, "not measured") {
			t.Errorf("%s: a good run has a value with no measure: %q", id, rows[id].record)
		}
	}
	invWantPidRule(t, r.log)
	// The read of History comes after the end of Chrome, and Chrome runs on first.
	read := slices.IndexFunc(r.log, func(line string) bool { return strings.HasPrefix(line, "sqlite3 ") })
	if read < 1 || !strings.HasPrefix(r.log[read-1], "scratch stop") {
		t.Errorf("no stop right before the read: %.2000q", r.log)
	}
	if !regexp.MustCompile(`sleep "\$INV_HISTORY_WAIT"[^\n]*\n\s*m1_scratch stop`).MatchString(cc2Read(t, invScript)) {
		t.Error("Chrome must run on for the History wait before the stop")
	}
	// The read of the typed tab adds no key step.
	for _, key := range []string{" cmd+l", " return"} {
		if n := strings.Count(strings.Join(r.log, "\n"), key); n != 1 {
			t.Errorf("%d presses of%s, want 1", n, key)
		}
	}
	// The count skips a window that is not on the screen, and the file keeps it.
	if saved := cc2Read(t, filepath.Join(out, "evidence", "windows_before.txt")); !strings.Contains(saved, "onscreen=false") {
		t.Errorf("the file must keep the whole list: %q", saved)
	}
	if last := r.log[len(r.log)-1]; !strings.HasPrefix(last, "scratch stop --pass @") {
		t.Errorf("last call %q", last)
	}
	// One run for each snippet: ax-values has three items, and bar-height needs none.
	debugs := 0
	for _, line := range r.log {
		if strings.HasPrefix(line, "scratch debug") {
			debugs++
			if !strings.Contains(line, "--profile Default") || !strings.Contains(line, "/snippets/prelude.js ") {
				t.Errorf("%q", line)
			}
		}
	}
	if debugs != 11 {
		t.Errorf("%d debug runs, want 11", debugs)
	}
	for _, name := range []string{
		"evidence/bar-on.ax", "evidence/bar-off.ax", "evidence/bar-on.png", "evidence/bar-off.png", "evidence/enable.txt",
		"evidence/toolsize.txt", "evidence/oi4-open.result", "evidence/oi4-closed.result", "audit.jsonl", "snippets/prelude.js",
		"evidence/nav-typed.ax", "evidence/ax-editable-nodes.json",
	} {
		if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	body := cc2Read(t, filepath.Join(out, "snippets", "prelude.js"))
	if strings.Contains(body, "__LBA_") || !strings.Contains(body, `"`+cc1Site+`"`) || !regexp.MustCompile(`CLOSED = "48[67][0-9]{2}"`).MatchString(body) {
		t.Errorf("the tokens are not filled:\n%.200s", body)
	}
	// INV-BIND, debugger-bar, nav-proof, oi5, quit, inv-enable, and the ready list.
	m1WantListsRun(t, out, 7)
}

func TestInvestigateOneFailureKeepsOthers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, mode, reason string
		ids                []string
		also               []string // Blocked as well, for another reason.
	}{
		{"snippet throws", "debug-throw-focus-emulation", "threw: Error: boom", []string{"focus-emulation"}, nil},
		{"debug with no line", "debug-silent-event-order", "no line for event-order: no target", []string{"event-order"}, nil},
		{"ok false", "debug-false-group-move", "the snippet passed 50000 ms", []string{"group-move"}, nil},
		{"focus guard on type", "type-focus", "uidrive type exited with 3", []string{"navigate-method"}, nil},
		{"no Cancel", "no-cancel", "no Cancel button", []string{"debugger-bar"}, nil},
		{
			"second stayed", "second-stayed", "was still running at the limit",
			[]string{"oi4-second-process", "host-per-profile", "last-active-profiles"}, []string{"singleton-exit"},
		},
		{"probe exit", "probe-exit-inv-enable", "probe inv-enable exited with 7", []string{"enable-column"}, nil},
		{"probe exit of a background list", "probe-exit-quit", "", []string{"quit-eof"}, nil},
		{"toolsize fails", "toolsize-fail", "investigate toolsize: it failed", []string{"tool-list-size"}, nil},
		{"enable fails", "enable-fail", "investigate enable: it failed", []string{"enable-column"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, nil)
			r := invRun(t, dir, tt.mode)
			invWantBlocked(t, r, dir, "", slices.Concat(tt.ids, tt.also)...)
			rows := invRows(t, dir)
			for _, id := range tt.ids {
				if !strings.Contains(rows[id].record, tt.reason) {
					t.Errorf("%s: %q, want %q", id, rows[id].record, tt.reason)
				}
			}
			invWantPidRule(t, r.log)
		})
	}
	t.Run("second refused", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		r := invRun(t, dir, "second-refused")
		invWantBlocked(t, r, dir, "", "oi4-second-process", "host-per-profile", "last-active-profiles", "singleton-exit")
		rows := invRows(t, dir)
		for id, want := range map[string]string{
			"oi4-second-process":   "refused the case oi4-open",
			"host-per-profile":     "refused the case hosts-second",
			"last-active-profiles": "refused the case profiles-second",
		} {
			if !strings.Contains(rows[id].record, want) {
				t.Errorf("%s: %q, want %q", id, rows[id].record, want)
			}
		}
	})
	t.Run("a blocked row keeps its fields", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			invFields(s, "page-text-method", "page-text-method")["real_pages"] = "2/3"
		})
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "real_pages 2/3, want 3/3", "page-text-method")
		invWantRecord(t, invRows(t, dir)["page-text-method"].record, "ax_leaks=1", "code=ax", "winner=ax")
	})
	t.Run("missing investigate", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		if err := os.Remove(filepath.Join(dir, "investigate")); err != nil {
			t.Fatal(err)
		}
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "/investigate", "enable-column", "tool-list-size")
	})
}

// An item that fails with the screen locked names the lock, and each later item is
// blocked with no run, so no row reads a dark window. END still ends with stop --pass
// (issue 91).
func TestInvestigateLockStopsTheLivePart(t *testing.T) {
	t.Parallel()
	dir := invBed(t, nil)
	cc2Write(t, filepath.Join(dir, "locked"), "", 0o600)
	r := invRun(t, dir, "debug-throw-focus-emulation")
	at := slices.Index(invIDs, "focus-emulation")
	invWantBlocked(t, r, dir, "the screen locked", invIDs[at:]...)
	rows := invRows(t, dir)
	invWantRecord(t, rows["focus-emulation"].record, "The step saw: ", "Error: boom")
	for _, id := range invIDs[at+1:] {
		invWantRecord(t, rows[id].record, "not run, the screen locked")
	}
	if line := cc1Line(r.out, "FAIL focus-emulation: "); line != "FAIL focus-emulation: the screen locked" {
		t.Errorf("FAIL line %q:\n%s", line, r.out)
	}
	invWantPidRule(t, r.log)
}

// The rule of spec 18, item 9.3. The code uses Page.navigate.
func TestInvestigateNavigateRule(t *testing.T) {
	t.Parallel()
	typed := func(via string) string { return invVia(via, "?1", "none", nil) }
	other := func(via string) string { return invVia(via, nil, "same-origin", "http://a/") }
	for _, tt := range []struct {
		name, proof, tabs string
		want              []string
		defect            bool
	}{
		{name: "typed equals Page.navigate", proof: typed("page-navigate-proof"), tabs: other("tabs-update"),
			want: []string{"winner=page-navigate", "diff_12_5=no"}},
		{name: "typed equals chrome.tabs.update", proof: other("page-navigate-proof"), tabs: typed("tabs-update"),
			want: []string{"winner=tabs-update", "diff_12_5=no", "flag_effect=yes"}, defect: true},
		{name: "neither, and tabs.update sends the header", proof: other("page-navigate-proof"), tabs: invVia("tabs-update", "?1", "same-origin", nil),
			want: []string{"winner=tabs-update", "diff_12_5=yes"}, defect: true},
		{name: "neither, and no header", proof: other("page-navigate-proof"), tabs: invVia("tabs-update", nil, "none", nil),
			want: []string{"winner=page-navigate", "diff_12_5=yes"}},
		{name: "both", proof: typed("page-navigate-proof"), tabs: typed("tabs-update"),
			want: []string{"winner=page-navigate", "diff_12_5=no", "flag_effect=no"}},
		{name: "no proof line", tabs: other("tabs-update"),
			want: []string{"winner=page-navigate", "flag_effect=not measured: no line from the proof part", "page_navigate=sfu=?1,sfs=none,ref=null"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, func(s *invSet) {
				delete(s.lines, "via-page-navigate-proof")
				if tt.proof != "" {
					s.lines["via-page-navigate-proof"] = []string{tt.proof}
				}
				s.lines["via-tabs-update"] = []string{tt.tabs}
			})
			r := invRun(t, dir, "")
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			row := invRows(t, dir)["navigate-method"]
			invWantRecord(t, row.record, tt.want...)
			if row.status != "verified" || strings.Contains(row.record, "DEFECT=") != tt.defect ||
				strings.Contains(r.out, "NOTE DEFECT navigate-method: ") != tt.defect {
				t.Errorf("defect %t: %+v\n%s", tt.defect, row, r.out)
			}
		})
	}
	t.Run("no typed line", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) { delete(s.lines, "via-typed") })
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "no server line for via=typed", "navigate-method")
		invWantRecord(t, invRows(t, dir)["navigate-method"].record, "typed=not measured: no server line for via=typed", "tabs_update=", "page_navigate_type=typed", "history_keys=")
	})
	t.Run("no flagged line", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) { delete(s.lines, "via-page-navigate") })
		r := invRun(t, dir, "")
		if r.code != 0 {
			t.Fatalf("exit %d\n%s", r.code, r.out)
		}
		invWantRecord(t, invRows(t, dir)["navigate-method"].record, "flag_effect=not measured: no line from the flagged part")
	})
	t.Run("no line of the two others", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			delete(s.lines, "via-page-navigate-proof")
			delete(s.lines, "via-page-navigate")
			delete(s.lines, "via-tabs-update")
		})
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "no server line for via=page-navigate", "navigate-method")
		invWantRecord(t, invRows(t, dir)["navigate-method"].record,
			"page_navigate=not measured: no server line for via=page-navigate", "tabs_update=not measured: no server line for via=tabs-update")
	})
	for _, tt := range []struct {
		name, mode string
		noFile     bool
		want       string
	}{
		{name: "no sqlite3 answer", mode: "no-history", want: "typed_type=not measured: sqlite3 exited with 1: Error: in prepare, database is locked (5)"},
		{name: "no visit in History", mode: "empty-history", want: "typed_type=not measured: History has no visit of via=typed"},
		{name: "no History file", noFile: true, want: "typed_type=not measured: no file Default/History"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, nil)
			if tt.noFile {
				if err := os.Remove(filepath.Join(dir, invChrome, "Default", "History")); err != nil {
					t.Fatal(err)
				}
			}
			r := invRun(t, dir, tt.mode)
			if record := invRows(t, dir)["navigate-method"].record; r.code != 0 || !strings.Contains(record, tt.want) {
				t.Errorf("exit %d, record %q", r.code, record)
			}
			if tt.mode == "no-history" {
				if text := cc2Read(t, filepath.Join(dir, invOut, "evidence", "history.err")); !strings.Contains(text, "database is locked") {
					t.Errorf("history.err: %q", text)
				}
			}
		})
	}
	// The server line shows only that some browser made the request.
	for _, tt := range []struct{ name, mode string }{
		{"the keys landed in no scratch tab", "typed-elsewhere"},
		{"the return key did not land", "typed-no-return"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, nil)
			r := invRun(t, dir, tt.mode)
			invWantBlocked(t, r, dir, "the typed URL is in no tab of the scratch Chrome", "navigate-method")
			invWantRecord(t, invRows(t, dir)["navigate-method"].record, "typed_tab=no", "typed=not measured: ", "tabs_update=")
			invWantPidRule(t, r.log)
		})
	}
	t.Run("the read of the tab fails", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		r := invRun(t, dir, "typed-list-fail")
		invWantBlocked(t, r, dir, "no read of the typed tab: uidrive list exited with 1", "navigate-method")
		invWantRecord(t, invRows(t, dir)["navigate-method"].record,
			"typed_tab=not measured: uidrive list exited with 1", "typed=not measured: ")
	})
	t.Run("the title that the read wants is the title of the page", func(t *testing.T) {
		t.Parallel()
		title := "LBA text"
		if !strings.Contains(cc2Read(t, "../pages/text.html"), "<title>"+title+"</title>") {
			t.Errorf("text.html has no title %q", title)
		}
		if !strings.Contains(cc2Read(t, invScript), `'AXTitle="`+title+`"'`) {
			t.Errorf("run.sh does not look for the title %q", title)
		}
	})
}

// invRunBody runs body in a copy of run.sh in place of a run, with the files under the
// out folder, and returns the run and that folder. With stubs, the stub tools are
// M1_BIN and mode picks their failure. With no stubs, no tool runs.
func invRunBody(t *testing.T, item, mode string, stubs bool, files map[string]string, body string) (cc2ScriptRun, string) {
	t.Helper()
	out := t.TempDir()
	cc2Write(t, filepath.Join(out, "evidence", "keep"), "", 0o600)
	for name, text := range files {
		cc2Write(t, filepath.Join(out, name), text, 0o600)
	}
	run := fmt.Sprintf("LBA_GATE_OUT='%s'\nINV_ITEM=%s\nM1_NOTE=$LBA_GATE_OUT/step-note\n%s", out, item, body)
	dir := cc2Stubs(t, nil)
	bin := ""
	if stubs {
		bin = dir
	}
	return m1RunScript(t, "", invCopy(t, nil, []string{`m1_main "$@"`, run}), dir, mode, bin), out
}

// invCall runs body as invRunBody does with no stub, and gives the fields of the item.
// So a test of one function costs no whole run.
func invCall(t *testing.T, item string, files map[string]string, body string) string {
	t.Helper()
	r, out := invRunBody(t, item, "", false, files, body)
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	return cc2Read(t, filepath.Join(out, "evidence", item+".fields"))
}

// A hidden tab has another height, so only the lines of a visible tab count.
func TestInvestigateBarHeights(t *testing.T) {
	t.Parallel()
	// The lines of G2 run 3, on 7fa3a6c: 802 is the load line with outer=0 and vis=hidden.
	g2 := []int{836, 830, 822, 813, 805, 798, 790, 782, 780, 790, 797, 805, 813, 821, 829, 836}
	for _, tt := range []struct {
		name   string
		lines  []string
		wants  []string
		absent []string
	}{
		{"the lines of G2", invBarLines("bar", g2...),
			[]string{"inner_before=836", "inner_after=780", "inner_end=836", "inner_delta=56"}, nil},
		{"the tab came to the front with the bar open", invBarLines("bar", 813, 798, 780, 798, 836),
			[]string{"inner_before=not measured: the first visible line is 813, the last 836, the lowest 780", "inner_after=780", "inner_delta=not measured: "},
			[]string{"inner_delta=33"}},
		{"nothing dropped", invBarLines("bar", 836, 836),
			[]string{"inner_before=not measured: no line shows the bar", "inner_after=not measured: each visible line is 836", "inner_delta=not measured: no line shows the bar"},
			[]string{"inner_delta=0", "inner_after=836"}},
		{"the tab came to the front with the bar all open", invBarLines("bar", 780, 798, 836),
			[]string{"inner_before=not measured: ", "inner_after=780", "inner_end=836", "inner_delta=not measured: "}, nil},
		{"a line of another run", append(invBarLines("bar-other", 700, 600, 700), invBarLines("bar", 836, 780, 836)...),
			[]string{"inner_before=836", "inner_delta=56"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"server.log": strings.Join(tt.lines, "\n") + "\n"}
			fields := invCall(t, "debugger-bar", files, "inv_bar_heights bar")
			invWantRecord(t, fields, tt.wants...)
			for _, text := range tt.absent {
				if strings.Contains(fields, text) {
					t.Errorf("%q in %q", text, fields)
				}
			}
		})
	}
}

// A row holds no guess, so a value with no measure says so, whichever way it came.
func TestInvestigateNoValue(t *testing.T) {
	t.Parallel()
	record := `{"records":{"event-order":{"fast":null,"slow":"reply","count":0,"flag":false}}}`
	fields := invCall(t, "event-order", map[string]string{"evidence/r.result": record},
		`inv_take_record "$LBA_GATE_OUT/evidence/r.result"; inv_set bytes ""`)
	invWantRecord(t, fields, "fast=not measured: the snippet gave null", "slow=reply", "count=0", "flag=false", "bytes=not measured: no value")
	output := map[string]string{"evidence/s.result": `{"output":""}`}
	if fields := invCall(t, "singleton-exit", output, `inv_set message "$(inv_output s)"`); !strings.Contains(fields, "message=no output") {
		t.Errorf("no output is a result: %q", fields)
	}
}

func TestInvestigatePageTextWinner(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		change map[string]any
		winner string
		defect bool
	}{
		{"snapshot has fewer leaks", map[string]any{"ax_leaks": 3, "snap_leaks": 1}, "snapshot", true},
		{"AX has fewer lost markers", map[string]any{"ax_lost": 0, "snap_lost": 2}, "ax", false},
		{"a tie keeps the code", map[string]any{"ax_leaks": 2, "ax_lost": 0, "snap_leaks": 1, "snap_lost": 1}, "ax", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, func(s *invSet) { maps.Copy(invFields(s, "page-text-method", "page-text-method"), tt.change) })
			r := invRun(t, dir, "")
			row := invRows(t, dir)["page-text-method"]
			if r.code != 0 || row.status != "verified" || !strings.Contains(row.record, "winner="+tt.winner) || strings.Contains(row.record, "DEFECT=") != tt.defect {
				t.Errorf("exit %d, %+v", r.code, row)
			}
		})
	}
}

func TestInvestigateCodeMethodGone(t *testing.T) {
	t.Parallel()
	script := invCopy(t, nil, nil)
	tree := filepath.Dir(filepath.Dir(filepath.Dir(script)))
	cc2Write(t, filepath.Join(tree, "extension", "src", "nav_method.ts"), "// No method.\n", 0o600)
	cc2Write(t, filepath.Join(tree, "extension", "src", "tools", "pageText.ts"), "// No method.\n", 0o600)
	dir := invBed(t, nil)
	r := invRunScript(t, dir, "", script)
	invWantBlocked(t, r, dir, "no method in extension/src/", "navigate-method", "page-text-method")
	rows := invRows(t, dir)
	for _, id := range []string{"navigate-method", "page-text-method"} {
		if !strings.Contains(rows[id].record, "code=not measured: no method in extension/src/") {
			t.Errorf("%s: %q", id, rows[id].record)
		}
	}
	if strings.Contains(strings.Join(r.log, "\n"), "page-text-method.js") {
		t.Error("a snippet ran with no code method")
	}
}

// A method that moves to chrome.tabs.update must show as the code method.
func TestInvestigateCodeMethodMoved(t *testing.T) {
	t.Parallel()
	script := invCopy(t, nil, nil)
	tree := filepath.Dir(filepath.Dir(filepath.Dir(script)))
	cc2Write(t, filepath.Join(tree, "extension", "src", "nav_method.ts"), "await chrome.tabs.update(tabId, { url });\n", 0o600)
	cc2Write(t, filepath.Join(tree, "extension", "src", "tools", "pageText.ts"), `session.send(tabId, "DOMSnapshot.captureSnapshot");`+"\n", 0o600)
	dir := invBed(t, nil)
	r := invRunScript(t, dir, "", script)
	rows := invRows(t, dir)
	if r.code != 0 || !strings.Contains(rows["navigate-method"].record, "code=tabs-update") || !strings.Contains(rows["navigate-method"].record, "DEFECT=") {
		t.Errorf("exit %d, %+v", r.code, rows["navigate-method"])
	}
	if !strings.Contains(rows["page-text-method"].record, "code=snapshot") {
		t.Errorf("%+v", rows["page-text-method"])
	}
}

func TestInvestigateWakeFallback(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name          string
		window, front string
		wake          string
		blocked       bool
	}{
		{name: "a first window", window: "good", front: "none", wake: "first-window"},
		{name: "a first tab", window: "none", front: "good", wake: "first-tab"},
		{name: "no wake", window: "none", front: "none", wake: "none", blocked: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lines := func(word string) []string {
				if word == "good" {
					return []string{cc2Reply(1, cc1Status(t))}
				}
				return []string{cc2Reply(1, cc1Fail("no_browser"))}
			}
			dir := invBed(t, func(s *invSet) {
				s.cc1.canned["oi5"][1] = cc2Reply(2, cc1Fail("extension_missing"))
				s.cc1.canned["oi5"][2] = cc2Reply(3, cc1Fail("no_browser"))
				s.cc1.canned["oi5-first-window"] = lines(tt.window)
				s.cc1.canned["oi5-first-tab"] = lines(tt.front)
			})
			r := invRun(t, dir, "")
			row := invRows(t, dir)["oi5-wake"]
			if !strings.Contains(row.record, "wake="+tt.wake) {
				t.Errorf("%+v\n%s", row, r.out)
			}
			if tt.blocked {
				invWantBlocked(t, r, dir, "no hello after the launch", "oi5-wake")
			} else if r.code != 0 || row.status != "verified" || !strings.Contains(row.record, "hello=yes") {
				t.Errorf("exit %d, %+v", r.code, row)
			}
			keys := strings.Join(r.log, "\n")
			if !strings.Contains(keys, "key ") || !strings.Contains(keys, " cmd+n") {
				t.Errorf("no key press: %q", r.log)
			}
			invWantPidRule(t, r.log)
		})
	}
	t.Run("another code", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			s.cc1.canned["oi5"][1] = cc2Reply(2, cc1Fail("launch_failed"))
		})
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "browser_launch gave launch_failed", "oi5-wake")
	})
	t.Run("a browser before the launch", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			s.cc1.canned["oi5"][0] = cc2Reply(1, `{"events":[],"code":"bad_args","source":"builtin"}`)
		})
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "before the launch gave bad_args", "oi5-wake")
		// The probe goes on to the launch, and the stop of the step needs a record.
		if !strings.Contains(strings.Join(r.log, "\n"), "scratch adopt") {
			t.Errorf("no adopt after the bad status: %q", r.log)
		}
	})
}

// Issue 113: uidrive activate waits for the front pid and the key focus, so the key goes as
// soon as it returns, with no fixed sleep and no read in between. At its limit activate
// exits 3, and the key still goes, so the guards of the key give the code and the note as
// after the wait of #106. An AX error keeps its code and the key still goes, as before.
func TestInvestigateKeyFront(t *testing.T) {
	t.Parallel()
	const pid = "1000001"
	activate, key := "uidrive activate "+pid, "uidrive key "+pid+" cmd+9"
	for _, tt := range []struct {
		name, mode string
		code       string // The code in the note, or none.
	}{
		{"front at once", "", ""},
		{"the limit, and the key passes", "activate-limit", ""},
		{"the limit, and the key guard refuses", "front-never", "3"},
		{"an AX error", "activate-error", "1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// A fixed sleep of CC2_SETTLE would take 30 s here.
			body := fmt.Sprintf("CC2_SETTLE=30\ncc2_take_pid %s\ninv_front_tab", pid)
			start := time.Now()
			r, _ := invRunBody(t, "debugger-bar", tt.mode, true, nil, body)
			if took := time.Since(start); took > 15*time.Second {
				t.Errorf("the key took %v, so a fixed sleep came back", took)
			}
			if want := []string{activate, key}; r.code != 0 || !slices.Equal(r.log, want) {
				t.Errorf("exit %d, log %q, want %q\n%s", r.code, r.log, want, r.out)
			}
			if tt.code == "" {
				if strings.Contains(r.out, "NOTE debugger-bar") {
					t.Errorf("a note with no code:\n%s", r.out)
				}
			} else if note := "NOTE debugger-bar: the tab may stay in the back, uidrive exited with " + tt.code + "\n"; !strings.Contains(r.out, note) {
				t.Errorf("no note %q:\n%s", note, r.out)
			}
		})
	}
	// At the limit the key of inv_nav_proof exits 3, so navigate-method is blocked as
	// before #106, and the other items stay verified.
	t.Run("a full run with no front", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		r := invRun(t, dir, "front-never")
		invWantBlocked(t, r, dir, "uidrive key exited with 3", "navigate-method")
		invWantPidRule(t, r.log)
	})
	// An AX error at the activate of inv_nav_proof blocks navigate-method with its code, as
	// inv_ui did before #113.
	t.Run("a full run with an AX error", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		r := invRun(t, dir, "activate-error")
		invWantBlocked(t, r, dir, "uidrive activate exited with 1", "navigate-method")
		invWantPidRule(t, r.log)
	})
}

// activateRule is the form of each activate in one gate script (#113).
type activateRule struct {
	script string
	helper string // The one function that runs uidrive activate.
	call   string // The one line of the helper that runs it.
	sites  int    // The calls of the helper.
}

var (
	// activateInput matches a line that sends a key, text, a click, or a drag.
	activateInput = regexp.MustCompile(`(^|[\s"(])(key|type|click|click-on|drag|ui_click|cc2_click)(\s|$)`)
	// activateVerb matches the verb activate, on a line with activateQuoted taken out, so a
	// message does not count.
	activateVerb   = regexp.MustCompile(`\bactivate\b`)
	activateQuoted = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	// activateSleep matches a fixed wait: sleep, CC2_SETTLE, or a helper that sleeps a fixed
	// time.
	activateSleep = regexp.MustCompile(`\b(sleep|CC2_SETTLE|cc2_settled|wait_no_bar)\b`)
)

// TestActivateNoSleepRule holds every activate of G1, G2, and G3 to the form of #113: only
// the helper of its script runs uidrive activate, which waits for the front pid and the key
// focus, and no fixed wait (activateSleep) comes after a call of the helper before the next
// key, text, click, or drag, or the end of its function. A poll such as wait_until is no
// fixed wait. G2 takes its helper from the frame of G1. The timed runs of
// TestInvestigateKeyFront show the same for inv_key_front.
func TestActivateNoSleepRule(t *testing.T) {
	for _, r := range []activateRule{
		{"m1_chrome.sh", "cc2_activate", `cc2_ui activate >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?`, 1},
		{invScript, "cc2_activate", "", 2},
		{"m1_lifecycle.sh", "ui_activate", `ui_activate() { ui activate >> "$LOG" 2>&1 || [ "$?" = 3 ]; }`, 5},
		{"m2/cc5.sh", "cc2_activate", "", 1},
		{"m2/cc6.sh", "cc2_activate", "", 1},
		{"m2/cc7.sh", "cc4_front", "", 5}, // cc4_front of cc4.sh runs cc2_activate.
	} {
		code := lcShellCode(t, r.script)
		calls, sites := 0, 0
		for i, l := range code {
			line := strings.TrimSpace(l.text)
			bare := activateQuoted.ReplaceAllString(line, `""`)
			switch {
			case activateVerb.MatchString(bare):
				calls++
				if l.fn != r.helper || line != r.call {
					t.Errorf("%s: %q in %q, want only %q in %s", r.script, line, l.fn, r.call, r.helper)
				}
			case l.fn == r.helper:
				if activateSleep.MatchString(line) {
					t.Errorf("%s: %s sleeps: %q", r.script, r.helper, line)
				}
			case strings.Contains(line, r.helper):
				sites++
				// A sleep can follow the call on the same line, as in "cc2_activate; sleep 1".
				_, after, _ := strings.Cut(bare, r.helper)
				if activateSleep.MatchString(after) {
					t.Errorf("%s: %q in %s sleeps after the call", r.script, line, l.fn)
				}
				for _, next := range code[i+1:] {
					if next.fn != l.fn {
						break
					}
					if activateSleep.MatchString(next.text) {
						t.Errorf("%s: %q in %s comes before %q", r.script, line, l.fn, strings.TrimSpace(next.text))
					}
					if activateInput.MatchString(strings.TrimSpace(next.text)) {
						break
					}
				}
			}
		}
		want := 1
		if r.call == "" {
			want = 0
		}
		if calls != want {
			t.Errorf("%s: %d lines run uidrive activate, want %d", r.script, calls, want)
		}
		if sites != r.sites {
			t.Errorf("%s: %d calls of %s, want %d", r.script, sites, r.helper, r.sites)
		}
	}
}

func TestInvestigateQuitFallback(t *testing.T) {
	t.Parallel()
	dir := invBed(t, nil)
	r := invRun(t, dir, "quit-fail")
	row := invRows(t, dir)["quit-eof"]
	if r.code != 0 || row.status != "verified" || !strings.Contains(row.record, "how=sigterm") {
		t.Errorf("exit %d, %+v\n%s", r.code, row, r.out)
	}
	invWantPidRule(t, r.log)
	// The press names the pid of the last Chrome, and the host pids never reach uidrive.
	for _, line := range r.log {
		if strings.HasPrefix(line, "uidrive") && strings.Contains(line, "200000") {
			t.Errorf("a host pid reached uidrive: %q", line)
		}
		if strings.HasPrefix(line, "scratch") && strings.Contains(line, "200000") {
			t.Errorf("a host pid reached scratch: %q", line)
		}
	}
}

// A failed status can name the browser (spec 17.1, Failure form), so it is no proof
// that Chrome runs.
func TestInvestigateQuitNeedsSuccess(t *testing.T) {
	t.Parallel()
	dir := invBed(t, func(set *invSet) {
		set.cc1.canned["quit"][0] = cc2Reply(1, cc1LinkFail(t, "timeout", "the browser did not answer in time"))
	})
	r := invRun(t, dir, "")
	invWantBlocked(t, r, dir, "browser_status while Chrome runs", "quit-eof")
	invWantPidRule(t, r.log)
}

func TestInvestigateHostFacts(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, mode string }{{"no child", "no-children"}, {"a child of another binary", "other-child"}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, nil)
			r := invRun(t, dir, tt.mode)
			invWantBlocked(t, r, dir, "hosts=0", "onstartup-connect", "quit-eof", "host-per-profile")
			invWantRecord(t, invRows(t, dir)["host-per-profile"].record, "no direct child of Chrome runs lba, see evidence/hosts-children.txt")
			invWantRecord(t, invRows(t, dir)["onstartup-connect"].record, "s_to_host=not measured: no host came")
			for _, name := range []string{"onstartup", "quit", "hosts"} {
				if _, err := os.Stat(filepath.Join(dir, invOut, "evidence", name+"-children.txt")); err != nil {
					t.Error(err)
				}
			}
			if row := invRows(t, dir)["oi5-wake"]; !strings.Contains(row.record, "host=0") || row.status != "verified" {
				t.Errorf("%+v", row)
			}
		})
	}
}

// In $( ) a failure cannot end a step, so the check of the pid must come before the child
// list. A step with no Chrome then ends there, and no field says hosts=0.
func TestInvestigateHostNoPid(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		id    string
		pairs []string
	}{
		{"onstartup-connect", []string{"  cc2_start Default\n  inv_wait_hosts 1\n", "  inv_wait_hosts 1\n"}},
		{"quit-eof", []string{"  cc1_open\n  inv_need_pid\n  host=", "  inv_need_pid\n  host="}},
	} {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, nil)
			r := invRunScript(t, dir, "", invCopy(t, nil, tt.pairs))
			invWantBlocked(t, r, dir, "a child list with an empty pid", tt.id)
			if record := invRows(t, dir)[tt.id].record; strings.Contains(record, "host=") {
				t.Errorf("the step went on: %q", record)
			}
			if slices.ContainsFunc(r.log, func(line string) bool { return strings.TrimSpace(line) == "pgrep -P" }) {
				t.Errorf("a child list ran with an empty pid: %q", r.log)
			}
		})
	}
}

func TestInvestigateHomeGuard(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ mode, reason string }{
		{"pin-outside", "investigate: "},
		{"no-marker", "has no scratch marker"},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, nil)
			r := invRun(t, dir, tt.mode)
			invWantBlocked(t, r, dir, tt.reason, "navigate-method", "last-active-profiles")
			if text := strings.Join(r.log, "\n"); strings.Contains(text, "sqlite3") {
				t.Errorf("History was read: %q", r.log)
			}
			if record := invRows(t, dir)["last-active-profiles"].record; strings.Contains(record, "last_used=") {
				t.Errorf("Local State was read: %q", record)
			}
		})
	}
}

func TestInvestigateBarFallback(t *testing.T) {
	t.Parallel()
	dir := invBed(t, func(s *invSet) { s.lines["bar"] = []string{invHiddenLoad("bar")} })
	r := invRun(t, dir, "")
	row := invRows(t, dir)["debugger-bar"]
	if r.code != 0 || row.status != "verified" {
		t.Fatalf("exit %d, %+v\n%s", r.code, row, r.out)
	}
	invWantRecord(t, row.record, "inner_source=flagged", "inner_before=900", "inner_after=850", "inner_delta=50")
	if !strings.Contains(strings.Join(r.log, "\n"), "/snippets/bar-height.js") {
		t.Errorf("no flagged run: %q", r.log)
	}
	t.Run("no line of the bar text", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		file := filepath.Join(dir, "canned", "ax")
		cc2Write(t, file, strings.ReplaceAll(cc2Read(t, file), "started debugging", "started"), 0o600)
		r := invRun(t, dir, "")
		if r.code != 0 {
			t.Fatalf("exit %d\n%s", r.code, r.out)
		}
		invWantRecord(t, invRows(t, dir)["debugger-bar"].record, "bar_text=not measured: no line with debugging")
	})
	t.Run("the fallback has no line", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			s.lines["bar"] = []string{invHiddenLoad("bar")}
			delete(s.lines, "bar-height")
		})
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "no visible lines for run bar-height", "debugger-bar")
	})
}

func TestInvestigateBlocksDependents(t *testing.T) {
	t.Parallel()
	// A snippet gives one answer, so only a transport fault gets a new try.
	for _, tt := range []struct {
		name, mode, reason string
		runs               int
		failed             bool
	}{
		{"a shared snippet that throws", "debug-throw-ax-values", "threw: Error: boom", 1, true},
		{"a shared snippet with ok false", "debug-false-ax-values", "the snippet passed 50000 ms", 1, true},
		{"a shared snippet with no line", "debug-silent-ax-values", "no line for ax-values: no target", 3, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := invBed(t, nil)
			r := invRun(t, dir, tt.mode)
			invWantBlocked(t, r, dir, tt.reason, "ax-values", "ax-search-combobox", "ax-editable")
			n := 0
			for _, line := range r.log {
				if strings.HasPrefix(line, "scratch debug") && strings.Contains(line, "/ax-values.js") {
					n++
				}
			}
			if n != tt.runs {
				t.Errorf("%d runs of ax-values, want %d", n, tt.runs)
			}
			_, err := os.Stat(filepath.Join(dir, invOut, "evidence", "ax-values.failed"))
			if (err == nil) != tt.failed {
				t.Errorf("ax-values.failed: %v, want it %t", err, tt.failed)
			}
		})
	}
	t.Run("a finding is no block", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			s.results["ax-values"]["defects"] = map[string]any{"ax-editable": "field text in the walk: LBA-DROP-CE-PLAIN"}
		})
		r := invRun(t, dir, "")
		row := invRows(t, dir)["ax-editable"]
		if r.code != 0 || row.status != "verified" || !strings.Contains(row.record, "DEFECT=field text") ||
			!strings.Contains(r.out, "NOTE DEFECT ax-editable: field text") {
			t.Errorf("exit %d, %+v\n%s", r.code, row, r.out)
		}
		if strings.Contains(invRows(t, dir)["ax-values"].record, "DEFECT") {
			t.Error("a finding of ax-editable reached ax-values")
		}
	})
	for _, tt := range []struct {
		name   string
		detail map[string]any
		want   string
	}{
		{"no raw nodes", map[string]any{}, "raw_nodes=not measured: the snippet gave no node"},
		{"a node with no text child", map[string]any{"editable_nodes": []any{
			map[string]any{"marker": "LBA-DROP-CE-PLAIN", "node": map[string]any{"nodeId": "1"}, "text_children": []any{}},
		}}, "raw_nodes=not measured: no node or text child for LBA-DROP-CE-PLAIN"},
		{"no node", map[string]any{"editable_nodes": []any{
			map[string]any{"marker": "LBA-DROP-CE-ROLE", "node": nil, "text_children": []any{}},
		}}, "raw_nodes=not measured: no node or text child for LBA-DROP-CE-ROLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := json.Marshal(map[string]any{"records": map[string]any{"ax-editable": map[string]any{"leak_plain": "no"}}, "detail": tt.detail})
			if err != nil {
				t.Fatal(err)
			}
			fields := invCall(t, "ax-editable", map[string]string{"evidence/ax-values.result": string(result)}, "inv_ax_editable")
			invWantRecord(t, fields, "leak_plain=no", tt.want)
		})
	}
	t.Run("a snippet with no record", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) { delete(s.results["tab-replaced"]["records"].(map[string]any), "tab-replaced") })
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "no record for tab-replaced", "tab-replaced")
	})
}

func TestInvestigateReports(t *testing.T) {
	t.Parallel()
	t.Run("over the budget", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			s.reports["toolsize"] = strings.ReplaceAll(s.reports["toolsize"], "over_budget=false", "over_budget=true") +
				"REPORT before M2: not under the budget of 3000 tokens: on\n"
		})
		r := invRun(t, dir, "")
		row := invRows(t, dir)["tool-list-size"]
		if r.code != 0 || row.status != "verified" || !strings.Contains(row.record, "over_budget=yes") ||
			!strings.Contains(r.out, "NOTE REPORT before M2: ") {
			t.Errorf("exit %d, %+v\n%s", r.code, row, r.out)
		}
	})
	t.Run("a tool with only unknown lines", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, func(s *invSet) {
			s.reports["enable"] += "tool=tab_close calls=1 known=0 unknown=1 truncated=0 cdp= enable=unknown row=yes\n"
		})
		r := invRun(t, dir, "")
		invWantBlocked(t, r, dir, "no known CDP list for tab_close", "enable-column")
		if record := invRows(t, dir)["enable-column"].record; !strings.Contains(record, "unknown=tab_close") {
			t.Errorf("%q", record)
		}
	})
	t.Run("a failed window count is no block", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		r := invRun(t, dir, "no-windows")
		row := invRows(t, dir)["oi4-second-process"]
		if r.code != 0 {
			t.Errorf("exit %d", r.code)
		}
		invWantRecord(t, row.record, "windows_before=not measured: uidrive windows exited with 1", "windows_after=not measured: uidrive windows exited with 1")
	})
}

func TestInvestigateSetupFails(t *testing.T) {
	t.Parallel()
	t.Run("setup", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		r := invRun(t, dir, "setup-fail")
		if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: scratch setup failed") {
			t.Errorf("exit %d\n%s", r.code, r.out)
		}
		rows := invRows(t, dir)
		if len(rows) != len(invIDs) {
			t.Errorf("%d rows, want %d", len(rows), len(invIDs))
		}
		for _, id := range invIDs {
			if row := rows[id]; row.status != "blocked" || !strings.Contains(row.record, "the run stopped before this item") {
				t.Errorf("%s: %+v", id, row)
			}
		}
	})
	t.Run("prepare", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		r := invRun(t, dir, "prepare-fail")
		if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: scratch prepare failed") || strings.Contains(r.out, "RECORDS") {
			t.Errorf("exit %d\n%s", r.code, r.out)
		}
		if _, err := os.Stat(filepath.Join(dir, invOut, "records.md")); !os.IsNotExist(err) {
			t.Errorf("records.md: %v", err)
		}
	})
}

func TestInvestigateNoStaleRecords(t *testing.T) {
	t.Parallel()
	dir := invBed(t, nil)
	out := filepath.Join(dir, invOut)
	cc2Write(t, filepath.Join(out, "records.md"), "| old | old | quit-eof | old | old | verified | old-row |\n", 0o600)
	cc2Write(t, filepath.Join(out, "evidence", "oi4-open.result"), `{"exit_code":9,"output":"old"}`, 0o600)
	cc2Write(t, filepath.Join(out, "evidence", "oi4-closed.result"), `{"exit_code":9,"output":"old"}`, 0o600)
	cc2Write(t, filepath.Join(out, "evidence", "old-file"), "x", 0o600)
	cc2Write(t, filepath.Join(out, "snippets", "old.js"), "x", 0o600)
	r := invRun(t, dir, "second-refused")
	invWantBlocked(t, r, dir, "", "oi4-second-process", "host-per-profile", "last-active-profiles", "singleton-exit")
	if text := cc2Read(t, filepath.Join(out, "records.md")); strings.Contains(text, "old-row") {
		t.Errorf("an old row stayed:\n%s", text)
	}
	if record := invRows(t, dir)["singleton-exit"].record; !strings.Contains(record, "no result from oi4-second-process") {
		t.Errorf("an old result counted: %q", record)
	}
	for _, name := range []string{"evidence/old-file", "snippets/old.js"} {
		if _, err := os.Stat(filepath.Join(out, name)); !os.IsNotExist(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	t.Run("a stale file with a failed setup", func(t *testing.T) {
		t.Parallel()
		dir := invBed(t, nil)
		out := filepath.Join(dir, invOut)
		cc2Write(t, filepath.Join(out, "records.md"), "| Date | Chrome | ID | Kind | Spec | Status | Record |\n|---|\n| d | c | quit-eof | k | s | verified | old-row |\n", 0o600)
		invRun(t, dir, "setup-fail")
		if text := cc2Read(t, filepath.Join(out, "records.md")); strings.Contains(text, "old-row") {
			t.Errorf("an old row stayed:\n%s", text)
		}
	})
}

// records.md goes into the spec, so a row names neither this host nor this home, also
// in the fields of a blocked row.
func TestInvestigateNoHostInRows(t *testing.T) {
	t.Parallel()
	host, _, _ := strings.Cut(readHost(t), ".")
	value := "on " + host + " in /var/empty/x"
	dir := invBed(t, func(s *invSet) {
		invFields(s, "event-order", "event-order")["fast"] = value
		invFields(s, "navigate-method", "navigate-method")["history_keys"] = value
		delete(s.lines, "via-typed")
	})
	r := invRun(t, dir, "")
	if r.code != 1 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	text := cc2Read(t, filepath.Join(dir, invOut, "records.md"))
	if strings.Contains(text, host) || strings.Contains(text, "/var/empty") {
		t.Errorf("records.md has the host or the home:\n%s", text)
	}
	rows := invRows(t, dir)
	for _, id := range []string{"event-order", "navigate-method"} {
		if !strings.Contains(rows[id].record, "on [host] in [home]/x") {
			t.Errorf("%s: %q", id, rows[id].record)
		}
	}
}

// A record stays one row: a value with a pipe or a newline must not split it.
func TestInvestigateRowsStayOneLine(t *testing.T) {
	t.Parallel()
	dir := invBed(t, func(s *invSet) {
		invFields(s, "event-order", "event-order")["fast"] = "a|b\nc"
	})
	r := invRun(t, dir, "")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	if record := invRows(t, dir)["event-order"].record; !strings.Contains(record, "fast=a b c") {
		t.Errorf("%q", record)
	}
	lines := strings.Count(cc2Read(t, filepath.Join(dir, invOut, "records.md")), "\n")
	if want := len(invSteps()) + 2; lines != want {
		t.Errorf("%d lines, want %d", lines, want)
	}
}

// invSnippetFake is the chrome of a snippet run in node. A snippet gets the real prelude,
// and the fake gives the replies that a run of Chrome would. The AX nodes have the keys
// of a real node, with the keys that the row does not use.
const invSnippetFake = `
const fs = require("fs");
const tabs = new Map();
let nextId = 100;
const axNode = (nodeId, parentId, role, extra) => ({
  nodeId, parentId, ignored: false, role: { type: "role", value: role }, chromeRole: { type: "internalRole", value: 1 },
  backendDOMNodeId: Number(nodeId), frameId: "F", childIds: [], ...extra,
});
const field = (nodeId, role, marker) => [
  axNode(nodeId, "1", role, {
    name: { type: "computedString", value: "" }, value: { type: "string", value: marker },
    properties: [{ name: "editable", value: { type: "token", value: "plaintext" } }], childIds: [nodeId + "0", nodeId + "9"],
  }),
  axNode(nodeId + "0", nodeId, "StaticText", { name: { type: "computedString", value: marker }, childIds: [nodeId + "01"] }),
  axNode(nodeId + "01", nodeId + "0", "InlineTextBox", { name: { type: "computedString", value: marker } }),
  axNode(nodeId + "9", nodeId, "generic", {}),
];
const page = (list) => [
  axNode("1", undefined, "RootWebArea", { childIds: [...list.map(([id]) => id), "8"] }),
  ...list.flatMap(([id, role, marker]) => field(id, role, marker)),
  axNode("8", "1", "StaticText", { name: { type: "computedString", value: "LBA-OTHER-TEXT" } }),
];
const trees = {
  "hidden.html": page([["2", "generic", "LBA-DROP-CONTENTEDITABLE"]]),
  "fields.html": page([["3", "generic", "LBA-DROP-CE-PLAIN"], ["4", "textbox", "LBA-DROP-CE-ROLE"]]),
};
// The reads of a tab during a move: the last one repeats until the move ends.
const script = { "text.html": [5, 5, -1], "state.html": [7, -1, 7] };
const moves = new Set();
const pause = (ms) => new Promise((done) => setTimeout(done, ms));
const move = async (id) => {
  moves.add(id);
  await pause(30);
};
globalThis.chrome = {
  windows: { create: async ({ url }) => ({ id: nextId++, url }), remove: async () => {} },
  tabs: {
    create: async ({ url, windowId }) => {
      const id = nextId++;
      tabs.set(id, { url, windowId, reads: [...(script[url.split("/").pop()] ?? [-1])] });
      return { id };
    },
    remove: async () => {},
    get: async (id) => {
      const tab = tabs.get(id);
      const groupId = moves.has(id) && tab.reads.length > 1 ? tab.reads.shift() : tab.reads[0];
      await pause(1); // Before the throw too: a loop of microtasks alone never lets a timer fire.
      if (process.env.INV_FAKE_NO_READ && tab.grouped) throw new Error("no tab");
      return { status: "complete", windowId: tab.windowId, groupId };
    },
    group: async ({ tabIds }) => {
      tabs.get(tabIds[0]).grouped = true;
      return tabIds[0];
    },
    move: async (id) => move(id),
  },
  tabGroups: { move: async (group) => move(group) },
  debugger: {
    attach: async () => {},
    detach: async () => {},
    sendCommand: async ({ tabId }, method) => {
      if (method !== "Accessibility.getFullAXTree") throw new Error("no command " + method);
      return { nodes: trees[tabs.get(tabId).url.split("/").pop()] ?? [] };
    },
  },
};
(async () => {
  (0, eval)(fs.readFileSync(process.argv[2], "utf8"));
  const value = await (0, eval)(fs.readFileSync(process.argv[3], "utf8"));
  console.log(JSON.stringify(value));
})().catch((thrown) => {
  console.error(thrown);
  process.exit(1);
});
`

// invRunSnippet runs one snippet of the README in node on the fake, and gives its result.
func invRunSnippet(t *testing.T, name string, env ...string) map[string]any {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node not found: %v", err)
	}
	fences := invFences(t, cc2Read(t, invReadme))
	dir := t.TempDir()
	cc2Write(t, filepath.Join(dir, "prelude.js"), fences["prelude"], 0o600)
	cc2Write(t, filepath.Join(dir, "snippet.js"), fences[name], 0o600)
	cc2Write(t, filepath.Join(dir, "fake.js"), invSnippetFake, 0o600)
	// A snippet that never lets a timer fire must not cost the whole timeout of the suite.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, filepath.Join(dir, "fake.js"), filepath.Join(dir, "prelude.js"), filepath.Join(dir, "snippet.js"))
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var value map[string]any
	if err := json.Unmarshal(out, &value); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if value["ok"] != true {
		t.Fatalf("the snippet gave %s", out)
	}
	return value
}

// With no good read, each value of the row must say so. JSON would make Infinity a null.
func TestInvestigateSnippetNoRead(t *testing.T) {
	t.Parallel()
	value := invRunSnippet(t, "tab-read-drag", "INV_FAKE_NO_READ=1")
	record := value["records"].(map[string]any)["tab-read-drag"].(map[string]any)
	for _, key := range []string{"read_min_windowid", "read_min_groupid", "group_min_groupid", "tabs_move_groupids", "group_move_groupids"} {
		if text, ok := record[key].(string); !ok || !strings.HasPrefix(text, "not measured: ") {
			t.Errorf("%s: %v", key, record[key])
		}
	}
}

// Issue 60 uses these nodes as its fixture, so each must be whole, and no other node may
// reach the file.
func TestInvestigateSnippetRawNodes(t *testing.T) {
	t.Parallel()
	value := invRunSnippet(t, "ax-values")
	entries := value["detail"].(map[string]any)["editable_nodes"].([]any)
	want := map[string][]string{
		"LBA-DROP-CONTENTEDITABLE": {"hidden.html", "generic"},
		"LBA-DROP-CE-PLAIN":        {"fields.html", "generic"},
		"LBA-DROP-CE-ROLE":         {"fields.html", "textbox"},
	}
	if len(entries) != len(want) {
		t.Fatalf("%d entries, want %d", len(entries), len(want))
	}
	for _, item := range entries {
		entry := item.(map[string]any)
		marker := entry["marker"].(string)
		if entry["page"] != want[marker][0] {
			t.Errorf("%s: page %v", marker, entry["page"])
		}
		node := entry["node"].(map[string]any)
		if node["role"].(map[string]any)["value"] != want[marker][1] {
			t.Errorf("%s: role %v", marker, node["role"])
		}
		// A raw node has each key and the value of a property.
		for _, key := range []string{"nodeId", "parentId", "ignored", "chromeRole", "backendDOMNodeId", "frameId", "name", "value", "childIds"} {
			if _, ok := node[key]; !ok {
				t.Errorf("%s: no key %s in the node", marker, key)
			}
		}
		property := node["properties"].([]any)[0].(map[string]any)
		if property["name"] != "editable" || property["value"].(map[string]any)["value"] != "plaintext" {
			t.Errorf("%s: property %v", marker, property)
		}
		children := entry["text_children"].([]any)
		if len(children) != 1 {
			t.Fatalf("%s: %d text children, want the StaticText only", marker, len(children))
		}
		child := children[0].(map[string]any)
		if child["role"].(map[string]any)["value"] != "StaticText" || child["name"].(map[string]any)["value"] != marker {
			t.Errorf("%s: text child %v", marker, child)
		}
		if _, ok := child["childIds"]; !ok {
			t.Errorf("%s: the text child is not whole: %v", marker, child)
		}
	}
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "LBA-OTHER-TEXT") || strings.Contains(string(data), "RootWebArea") {
		t.Errorf("another node reached the file: %s", data)
	}
	// The record comes from the same nodes.
	record := value["records"].(map[string]any)["ax-editable"].(map[string]any)
	if record["ce_plain_role"] != "generic" || record["ce_plain_editable"] != "yes" || record["ce_role_editable"] != "yes" {
		t.Errorf("record %v", record)
	}
}

// Only the two test pages may reach the file of raw nodes.
func TestInvestigateRawNodesOnlyTestPages(t *testing.T) {
	body := invFences(t, cc2Read(t, invReadme))["ax-values"]
	var pages []string
	for _, m := range regexp.MustCompile(`await tree\("([^"]+)"\)`).FindAllStringSubmatch(body, -1) {
		pages = append(pages, m[1])
	}
	if !slices.Equal(pages, []string{"hidden.html", "fields.html"}) {
		t.Errorf("pages %q", pages)
	}
	if n := strings.Count(body, "tree("); n != 2 {
		t.Errorf("%d calls of tree, want the two test pages", n)
	}
	if !strings.Contains(body, "${inv.BASE}/${name}") {
		t.Error("a page must come from the test server")
	}
}

// The lowest value cannot split a short -1 from a tab that left its group, so the whole
// sequence must stay, in order.
func TestInvestigateSnippetReadSequence(t *testing.T) {
	t.Parallel()
	value := invRunSnippet(t, "tab-read-drag")
	record := value["records"].(map[string]any)["tab-read-drag"].(map[string]any)
	for key, want := range map[string]any{
		"tabs_move_groupids":  "5>-1",
		"group_move_groupids": "7>-1>7",
		"read_min_groupid":    float64(-1),
		"reads":               "evidence/tab-read-drag.result",
	} {
		if record[key] != want {
			t.Errorf("%s: %v, want %v", key, record[key], want)
		}
	}
	detail := value["detail"].(map[string]any)
	reads := detail["byGroup"].(map[string]any)["reads"].([]any)
	var ids []float64
	for _, item := range reads {
		entry := item.(map[string]any)
		ids = append(ids, entry["groupId"].(float64))
		if entry["count"].(float64) < 1 || entry["first_ms"].(float64) > entry["last_ms"].(float64) {
			t.Errorf("entry %v", entry)
		}
	}
	if !slices.Equal(ids, []float64{7, -1, 7}) {
		t.Errorf("ids %v", ids)
	}
	if count := reads[1].(map[string]any)["count"]; count != float64(1) {
		t.Errorf("the short -1 has count %v", count)
	}
}
