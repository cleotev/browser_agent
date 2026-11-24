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
// row passes, and broken/<case> holds the broken case of one row. testdata/g1/m22 holds
// the hand-made files of the rows UC27 and UC39 that M2.2 changed (#264): its pass goes
// over g1/pass, so a good run of G1 is both, and its broken/<case> goes over that run. Its
// redirect goes over that run too, for form B of UC39: a good run in which a server
// redirect sends the link_click on to direct.
var (
	g1Pass = filepath.Join("testdata", "g1", "pass")
	g2Pass = filepath.Join("testdata", "g2", "pass")
	g1M22  = filepath.Join("testdata", "g1", "m22")
	// The broken cases in g1/m22/broken. Each other case is in <set>/broken.
	m22Broken = []string{"UC27", "UC27-wait", "UC39", "UC39-nolink", "UC39-offsite"}
)

// passLayers returns the folders of a good run of a set, in the order of overlay.
func passLayers(set string) []string {
	if set == "g1" {
		return []string{g1Pass, filepath.Join(g1M22, "pass")}
	}
	return []string{g2Pass}
}

// TestRowLinePass runs each row on the files of a good run. Each line is one PASS line
// with its facts, which become the evidence of the row. G1 has two good runs: UC39 in form
// A, and in form B with the redirect.
func TestRowLinePass(t *testing.T) {
	for _, set := range []struct {
		dirs []string
		ids  []string
	}{
		{passLayers("g1"), G1Rows},
		{append(passLayers("g1"), filepath.Join(g1M22, "redirect")), G1Rows},
		{passLayers("g2"), G2Rows},
	} {
		dir := overlay(t, set.dirs...)
		for _, id := range set.ids {
			line, pass, known := RowLine(id, dir)
			if !known || !pass || !strings.HasPrefix(line, id+" PASS ") || strings.Contains(line, "\n") || len(line) < len(id)+10 {
				t.Errorf("%s on %v: known %t, pass %t, line %q, want one PASS line with facts", id, set.dirs, known, pass, line)
			}
		}
	}
}

// UC39 names its form in its facts: link_click, or direct after the click and a redirect,
// with the URL where the redirect ended and the known limit.
func TestUC39Forms(t *testing.T) {
	for _, c := range []struct {
		dirs []string
		fact string
	}{
		{passLayers("g1"), "navigate to its href " + UC39Href + " gave method link_click; its end line has an Input command"},
		{append(passLayers("g1"), filepath.Join(g1M22, "redirect")), "navigate to its href " + UC39Href +
			" gave method direct after the click of the link: a server redirect sent it on to https://www.iana.org/help/example-domains, on the site iana.org (the known limit of spec 17.3, Guard, item 8); its end line has Input.dispatchMouseEvent and Page.navigate"},
	} {
		if line, pass, _ := RowLine("UC39", overlay(t, c.dirs...)); !pass || !strings.Contains(line, c.fact) {
			t.Errorf("UC39 on %v: line %q, want a PASS with %q", c.dirs, line, c.fact)
		}
	}
}

// The other refusals of form B: no Page.navigate, direct on the target itself, and a page
// with no site.
func TestUC39RedirectRefusals(t *testing.T) {
	click := []string{"Input.dispatchMouseEvent", "Page.navigate"}
	for _, c := range []struct {
		landed string
		cdp    []string
		want   string
	}{
		{"https://www.iana.org/help/example-domains", click, ""},
		{"https://www.iana.org/help/example-domains", click[:1], `navigate to ` + UC39Href + ` gave method "direct" and its end line has no Page.navigate`},
		{UC39Href, click, `navigate to ` + UC39Href + ` gave method "direct" after the click on the target itself, which no redirect explains`},
		{"about:blank", click, `navigate to ` + UC39Href + ` gave method "direct" after the click on "about:blank", another site than the target`},
	} {
		e := &rowEvidence{}
		uc39Redirect(e, UC39Href, c.landed, c.cdp)
		if got := strings.Join(e.reasons, "; "); got != c.want {
			t.Errorf("%s %v: reasons %q, want %q", c.landed, c.cdp, got, c.want)
		}
	}
}

// TestRowLineBroken runs the parser of each row on its broken sample: the broken case of
// the row in issue #146, and the reason names it. Each row has one. T20, T10, UC39
// (#200), and UC27 (#226) have extra cases. The cases UC27, UC39, and UC39-offsite are of
// M2.2 (#264): an act that gives site_not_allowed, with two reasons, a navigate that gives
// direct with no Input command, and one that gives direct after the click on another site.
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
		{"UC27", "UC27", `act exact gave site_not_allowed, source "user", want a result after the allow`},
		{"UC27", "UC27", "uc27: the end line of the act uc27-3 has no Input.dispatchMouseEvent"},
		{"UC27", "UC27-wait", "wait_for ffwait gave met false after 15098 ms, want true after 0 to 15000 ms"},
		{"UC27", "UC27-value", `wait_for ffwait waits for "Foreign frame", want the link "Learn more" of the frame`},
		{"UC37", "UC37", "the page got keydown of press"},
		{"UC38", "UC38", "uc38: step read gave cdp_error, want a result"},
		{"UC39", "UC39", `navigate to https://iana.org/help/example-domains gave method "direct" and its end line has no Input.dispatchMouseEvent, so no link was clicked`},
		{"UC39", "UC39-offsite", `navigate to https://iana.org/help/example-domains gave method "direct" after the click on "https://example.com/", another site than the target`},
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
	broken := filepath.Join("testdata", set, "broken", sample)
	if set == "g1" && slices.Contains(m22Broken, sample) {
		broken = filepath.Join(g1M22, "broken", sample)
	}
	return overlay(t, append(passLayers(set), broken)...)
}

// overlay returns a folder with the files of each folder in order: a file of a later folder
// replaces the file of the same name.
func overlay(t *testing.T, dirs ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, from := range dirs {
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

// The files of g1/m22/pass and g1/m22/redirect only replace files of g1/pass, and none is
// a call list: the lists of m2_chrome.sh stay as the samples of g1/pass say (#264), and
// the stub runs of test/acceptance lay g1/m22/pass over g1/pass by the same names.
func TestM22PassReplaces(t *testing.T) {
	for _, layer := range []string{"pass", "redirect"} {
		entries, err := os.ReadDir(filepath.Join(g1M22, layer))
		if err != nil || len(entries) == 0 {
			t.Fatalf("no files in g1/m22/%s: %v", layer, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if _, err := os.Stat(filepath.Join(g1Pass, name)); err != nil {
				t.Errorf("g1/m22/%s/%s replaces no file of g1/pass: %v", layer, name, err)
			}
			if strings.HasSuffix(name, PartCalls) {
				t.Errorf("g1/m22/%s/%s is a call list", layer, name)
			}
		}
	}
}

// TestT20Enables is the check of #146 for T20 on two plain end lines: Runtime.enable and
// DOM.enable each fail, also on a row that may send other DOM commands, and Page.enable,
// which stays on while the debugger is attached, passes. The commands that M2.2 adds pass
// in their rows and fail outside them, and the tools and the action of M2.2 have no row
// (#264, R9).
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
		{"M2.2 in the rows", line("f", "tab_open", "", `["Page.enable","Target.setAutoAttach","Emulation.setFocusEmulationEnabled","Accessibility.getFullAXTree"]`) +
			line("g", "act", "click", `["DOM.getBoxModel","DOMSnapshot.captureSnapshot","Input.dispatchMouseEvent"]`) +
			line("h", "act", "key", `["DOMSnapshot.captureSnapshot","DOM.focus","Input.dispatchKeyEvent"]`) +
			line("i", "navigate", "", `["DOM.describeNode","DOMSnapshot.captureSnapshot","Input.dispatchMouseEvent","Accessibility.getFullAXTree"]`), nil},
		{"M2.2 outside the rows", line("j", "act", "scroll", `["DOMSnapshot.captureSnapshot"]`) + line("k", "act", "select", `["DOMSnapshot.captureSnapshot"]`) +
			line("l", "tab_close", "", `["Accessibility.getFullAXTree"]`),
			[]string{"act scroll sent DOMSnapshot.captureSnapshot, which is not in its row", "act select sent DOMSnapshot.captureSnapshot, which is not in its row",
				"tab_close sent Accessibility.getFullAXTree, which is not in its row"}},
		{"no M2.2 row", line("m", "act", "type_secret", `[]`) + line("n", "hand_over", "", `[]`) + line("o", "tab_add", "", `["Page.enable"]`),
			[]string{"no command row for act type_secret", "no command row for hand_over", "no command row for tab_add"}},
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
