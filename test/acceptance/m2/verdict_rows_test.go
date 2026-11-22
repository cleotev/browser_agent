package m2

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// The samples of the rows: testdata/g1/pass and testdata/g2/pass hold a run in which each
// row passes, and broken/<case> holds the broken case of one row.
var (
	g1Pass = filepath.Join("testdata", "g1", "pass")
	g2Pass = filepath.Join("testdata", "g2", "pass")
)

// TestRowLinePass runs each row on the files of a good run. Each line is one PASS line
// with its facts, which become the evidence of the row.
func TestRowLinePass(t *testing.T) {
	for _, set := range []struct {
		dir string
		ids []string
	}{{g1Pass, G1Rows}, {g2Pass, G2Rows}} {
		for _, id := range set.ids {
			line, pass, known := RowLine(id, set.dir)
			if !known || !pass || !strings.HasPrefix(line, id+" PASS ") || strings.Contains(line, "\n") || len(line) < len(id)+10 {
				t.Errorf("%s: known %t, pass %t, line %q, want one PASS line with facts", id, known, pass, line)
			}
		}
	}
}

// TestRowLineBroken runs the parser of each row on its broken sample: the broken case of
// the row in issue #146, and the reason names it. Each row has one, T20 and T10 have
// the extra cases of the issue, UC39 a read with no link of its href and a navigate to
// another href (#200), and UC27 a frame wait that gave met: false and a frame wait for
// another text (#226).
func TestRowLineBroken(t *testing.T) {
	cases := []struct{ id, sample, reason string }{
		{"T4", "T4", "navigate with two browsers and no choice gave a result, want ambiguous_browser"},
		{"T17", "T17", "ev=mutations&v=1, want v=0"},
		{"T17", "T17-entry", `the resources count changed: 0, 1; the entries: [] then ["other http://127.0.0.1:43210/favicon.ico 900.4"]`},
		{"T17", "T17-old", "the resources report n=2 has no entries list"},
		{"T17", "T17-length", "the resources report n=6 counts 0 and lists 1 entries"},
		{"T17", "T17-own", `the resources report n=6 left out "script chrome-extension://agmbedgicndepfbaimjnlidgbflgijio/x.js 30.0", which is not the probe or the icon fetch of Chrome`},
		{"T17", "T17-icon", `the resources report n=6 left out "other http://127.0.0.1:43210/favicon.ico 11.7", but the server log has no GET /favicon.ico before the click report`},
		{"UC8", "UC8", `the first read has more_cursor "", want "g1:100"`},
		{"UC9", "UC9", "the end line of find has cdp [Accessibility.getFullAXTree], want []"},
		{"UC10", "UC10", "the hover gave mousedown of press"},
		{"UC11", "UC11", "the click of Plain link gave page_changed false and generation 1, want true and 2"},
		{"UC12", "UC12", "the last input of Notes has v=abcx, want x"},
		{"UC13", "UC13", "the scroll by dy gave no scroll event of the window"},
		{"UC14", "UC14", "no change of fruit to banana"},
		{"UC15", "UC15", "no drop on the zone"},
		{"UC19", "UC19", "wait_for short gave met true after 400 ms, want false after 1000 to 1500 ms"},
		{"UC20", "UC20", "2 loads of nav_target.html?via=nav-blank, want 1"},
		{"UC21", "UC21", "the click landed at 200,140, want the centre of Press me at 43,26"},
		{"UC22", "UC22", "the act with the old ref gave a result"},
		{"UC23", "UC23", "the page got click of buy"},
		{"UC24", "UC24", "no trusted click of press in the tab that is not in front"},
		{"UC27", "UC27", "uc27: the end line of the act has Input.dispatchMouseEvent"},
		{"UC27", "UC27-wait", "wait_for ffwait gave met false after 15098 ms, want met true"},
		{"UC27", "UC27-value", `wait_for ffwait waits for "Foreign frame", want the link "Learn more" of the frame`},
		{"UC37", "UC37", "the page got keydown of press"},
		{"UC38", "UC38", "uc38: step read gave cdp_error, want a result"},
		{"UC39", "UC39", "uc39: the end line of the navigate has Input.dispatchMouseEvent"},
		{"UC39", "UC39-nolink", `read_page of https://example.com/ has no link "Learn more", the link of G1_HREF`},
		{"UC39", "UC39-href", `navigate went to "https://iana.org/domains/example", want ` + UC39Href},
		{"UC42", "UC42", "the window shows the typed text " + uc42Text},
		{"UC25", "UC25", "no --- PASS: TestActRefForms"},
		{"UC32", "UC32", "measured on is 3100 tokens, want under 3000"},
		{"T20", "T20", "act click sent Runtime.enable"},
		{"T20", "T20-dom", "read_page sent DOM.enable, and only Page stays on"},
		{"T20", "T20-row", "act click sent Input.dispatchKeyEvent, which is not in its row"},
		{"UC31", "UC31", "uc9.out step 3 (find): the result has the key items"},
		{"T10", "T10", "start lines with no end line: wait_for t20-15"},
		{"T10", "T10-masked", "the end line of the password type t20-13 has masked: false"},
		{"UC36", "UC36", "wait_for during the close gave a result, met false after 20000 ms, want unknown_tab"},
		{"UC40", "UC40", `the panel has no "The stop shortcut has no key. Set one in chrome://extensions/shortcuts."`},
		{"T10-kill", "T10-kill", "the killed wait_for has an end line with ok"},
	}
	covered := map[string]bool{}
	for _, c := range cases {
		covered[c.id] = true
		set := "g1"
		if slices.Contains(G2Rows, c.id) {
			set = "g2"
		}
		line, pass, known := RowLine(c.id, brokenDir(t, set, c.sample))
		if !known || pass || !strings.HasPrefix(line, c.id+" FAIL ") || !strings.Contains(line, c.reason) {
			t.Errorf("%s on %s: line %q, want a FAIL with %q", c.id, c.sample, line, c.reason)
		}
	}
	for _, id := range slices.Concat(G1Rows, G2Rows) {
		if !covered[id] {
			t.Errorf("row %s has no broken sample", id)
		}
	}
}

// brokenDir returns a folder with the files of a good run of a script and the files of one
// broken case over them: each broken case holds only the files that it changes.
func brokenDir(t *testing.T, set, sample string) string {
	t.Helper()
	dir := t.TempDir()
	for _, from := range []string{filepath.Join("testdata", set, "pass"), filepath.Join("testdata", set, "broken", sample)} {
		entries, err := os.ReadDir(from)
		if err != nil || len(entries) == 0 {
			t.Fatalf("no files in %s: %v", from, err)
		}
		for _, entry := range entries {
			data, err := os.ReadFile(filepath.Join(from, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, entry.Name()), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// TestT20Enables is the check of #146 for T20 on two plain end lines: Runtime.enable and
// DOM.enable each fail, also on a row that may send other DOM commands, and Page.enable,
// which stays on while the debugger is attached, passes.
func TestT20Enables(t *testing.T) {
	line := func(id, tool, action, cdp string) string {
		return `{"event":"start","ts":1,"id":"` + id + `","client":"g1-t20","client_path":"/p","tool":"` + tool + `","url":"","args":{"action":"` + action + `"}}
{"event":"end","ts":2,"id":"` + id + `","client":"g1-t20","client_path":"/p","tool":"` + tool + `","url":"","ms":5,"code":"ok","method":"","masked":false,"cdp":` + cdp + `}
`
	}
	for _, c := range []struct {
		name, log string
		want      []string
	}{
		{"Runtime.enable", line("a", "act", "click", `["Page.enable","Runtime.enable","Input.dispatchMouseEvent"]`), []string{"act click sent Runtime.enable"}},
		{"DOM.enable", line("b", "act", "type", `["DOM.enable","DOM.focus","Input.dispatchKeyEvent"]`), []string{"act type sent DOM.enable, and only Page stays on"}},
		{"both", line("a", "read_page", "", `["Runtime.enable"]`) + line("b", "wait_for", "", `["DOM.enable","DOM.getBoxModel"]`),
			[]string{"read_page sent Runtime.enable", "wait_for sent DOM.enable, and only Page stays on"}},
		{"accepted", line("c", "act", "click", `["Page.enable","Target.setAutoAttach","Emulation.setFocusEmulationEnabled","DOM.getBoxModel"]`), nil},
		{"no row", line("d", "act", "fly", `[]`), []string{"no command row for act fly"}},
		{"no end", `{"event":"start","ts":1,"id":"e","client":"c","client_path":"/p","tool":"act","url":"","args":{"action":"click"}}` + "\n", nil},
	} {
		if got := t20Reasons(readAudit([]byte(c.log))); !slices.Equal(got, c.want) {
			t.Errorf("%s: reasons %q, want %q", c.name, got, c.want)
		}
	}
}

// Each row has one id, and a step with no verdict, such as BIND, is not a row.
func TestRowIDs(t *testing.T) {
	rows := slices.Concat(G1Rows, G2Rows)
	if len(rows) != len(rowTable) || len(slices.Compact(slices.Sorted(slices.Values(rows)))) != len(rows) {
		t.Errorf("rows %v, want each id of rowTable once", rows)
	}
	if line, pass, known := RowLine("BIND", g1Pass); known || pass || line != "" {
		t.Errorf("BIND has a check: %q", line)
	}
}

// A folder with no files fails each row with the name of its first missing file, so a
// step that stopped before its probe still gets a FAIL line.
func TestRowLineNoFiles(t *testing.T) {
	dir := t.TempDir()
	for _, id := range slices.Concat(G1Rows, G2Rows) {
		line, pass, _ := RowLine(id, dir)
		if pass || !strings.HasPrefix(line, id+" FAIL ") || !strings.Contains(line, "no ") {
			t.Errorf("%s on an empty folder: %q", id, line)
		}
	}
}

// The point of UC21 is the centre of Press me, 43,26 in CSS pixels, times 640 over the CSS
// width 1280 of the samples.
func TestUC21Point(t *testing.T) {
	if got, err := UC21Point(g1Pass); err != nil || got != `{"x":22,"y":13}` {
		t.Errorf("point %q, %v", got, err)
	}
	if got, err := UC21Point(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no file uc21-measure.json") {
		t.Errorf("an empty folder gave %q, %v", got, err)
	}
}

// The texts that the rows compare whole are the texts of the product, so a change of one
// breaks this test and not the gate.
func TestRowTextsMatchTheProduct(t *testing.T) {
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for file, texts := range map[string][]string{
		"internal/daemon/result.go":   {hintNoItems, hintNoMatch, hintCanvasOff, hintCanvasOn},
		"extension/src/guard.ts":      {guardMessage, guardFix},
		"extension/src/stop_view.ts":  {noKeyText, noKeyLine},
		"extension/src/cdp_errors.ts": {staleFix},
	} {
		body := read(file)
		for _, text := range texts {
			if !strings.Contains(body, `"`+text+`"`) {
				t.Errorf("%s has no %q", file, text)
			}
		}
	}
	daemon := read("internal/daemon/variants_test.go") + read("internal/daemon/loop_test.go") + read("internal/daemon/mcp_lbatest_test.go")
	for _, name := range UC25Tests {
		if !strings.Contains(daemon, "\nfunc "+name+"(t *testing.T) {") {
			t.Errorf("no test %s in internal/daemon", name)
		}
	}
}
