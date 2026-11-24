//go:build lbatest

package acceptance

import (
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

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests run the CC1 section of m1_chrome.sh on the stubs of the CC2 tests. G1 is
// the first real run, so each row but END gets at least one failing reply here. An
// assertion of the script can have no failing reply of its own.

var cc1IDs = []string{
	"CC1-BIND", "T1", "T2", "UC3-text", "UC3-hidden", "UC3-fields", "UC3-long", "UC3-slow",
	"NAV-blank", "NAV-samedoc", "UC8", "UC9", "UC16", "UC19", "UC21", "UC22", "END",
}

const (
	cc1Site = "http://127.0.0.1:43210" // The stub server prints this port.

	cc1Chrome = 15 // The steps that start a Chrome: all but UC21 and END.
)

// cc1Images are the images of the second subagent.
var cc1Images = []string{
	"t1-group-badge-panel.png", "uc8-group-badge.png", "uc8-panel-open.png", "uc8-panel-closed.png", "uc8-panel-reopened-after-call.png", "uc19-two-groups.png",
}

// cc1Block returns a block with the header of a paired browser and the keys of extra.
func cc1Block(t *testing.T, extra map[string]any) string {
	t.Helper()
	block := map[string]any{"events": []any{}, "browser": map[string]any{
		"name": readChromeName, "label": "Home", "os": readChromeOS, "host": readHost(t), "profile": "Default", "chrome_version": "1.2.3.4",
	}}
	maps.Copy(block, extra)
	data, err := json.Marshal(block)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// cc1ForeignTab and cc1ForeignFix are the text of a tab that is not in the set.
const (
	cc1ForeignTab = "tab 12 is not in this client's agent tab set"
	cc1ForeignFix = "Call tab_open to get a new tab."
)

func cc1Fail(code string) string { return cc1FailMsg(code, cc1ForeignTab) }

func cc1FailMsg(code, message string) string {
	return fmt.Sprintf(`{"events":[],"code":%q,"message":%q,"fix":%q,"source":"builtin"}`, code, message, cc1ForeignFix)
}

// cc1LinkFail is cc1FailMsg for a failure on a link, which names the browser (spec
// 17.1, Failure form). The keys are sorted, and no reader of a stub reads their order.
func cc1LinkFail(t *testing.T, code, message string) string {
	t.Helper()
	return cc1Block(t, map[string]any{
		"code": code, "message": message, "fix": cc1ForeignFix, "source": "builtin",
	})
}

func cc1Page(t *testing.T, tab int, url, title string, result map[string]any, text ...string) string {
	t.Helper()
	page := map[string]any{"untrusted": true, "url": url, "title": title}
	if len(text) > 0 {
		page["text"] = text[0]
	}
	if result == nil {
		result = map[string]any{}
	}
	return cc1Block(t, map[string]any{"tab_id": tab, "page": page, "result": result})
}

func cc1Opened(t *testing.T, tab int) string { return cc1Page(t, tab, "about:blank", "", nil) }

func cc1Moved(t *testing.T, tab int, url, method string) string {
	t.Helper()
	return cc1Page(t, tab, url, "", map[string]any{"status": "complete", "method": method})
}

func cc1Read(t *testing.T, tab int, text string) string {
	t.Helper()
	return cc1Page(t, tab, cc1Site+"/text.html", "LBA text", nil, text)
}

func cc1Status(t *testing.T, groups ...map[string]any) string {
	t.Helper()
	if groups == nil {
		groups = []map[string]any{}
	}
	return cc1Block(t, map[string]any{"result": map[string]any{
		"paired": true, "protocol_version": proto.ProtocolVersion, "extension_version": "0.1.0", "group": groups, "permissions": readPermissions,
	}})
}

func cc1Group(id int, tabs ...int) map[string]any { return map[string]any{"id": id, "tab_ids": tabs} }

func cc1Tabs(t *testing.T, tabs ...int) string {
	t.Helper()
	items := []map[string]any{}
	for _, tab := range tabs {
		items = append(items, map[string]any{"tab_id": tab, "page": map[string]any{"untrusted": true, "url": cc1Site + "/text.html", "title": "LBA text"}})
	}
	return cc1Block(t, map[string]any{"result": map[string]any{"tabs": items}})
}

// cc1Signal returns a read of a page with an editable area, as the worker gives it.
func cc1Signal(t *testing.T, url, title, text string) string {
	t.Helper()
	page := map[string]any{"untrusted": true, "url": url, "title": title, "skipped_editable": true, "text": text}
	return cc1Block(t, map[string]any{"tab_id": 12, "page": page, "result": map[string]any{}})
}

func cc1Keep() string {
	return "LBA-KEEP-VISIBLE\nLBA-KEEP-OFFSCREEN-LEFT\nLBA-KEEP-OFFSCREEN-TOP"
}

// cc1Long returns text of n code points that starts and ends as a first page does.
func cc1Long(n int) string {
	const start = "LBA-LONG-START "
	return start + strings.Repeat("日", n-len(start))
}

func cc1LongPage(t *testing.T, text, cursor string) string {
	t.Helper()
	return cc1Page(t, 12, cc1Site+"/long.html", "LBA long", map[string]any{"more_cursor": cursor}, text)
}

// cc1Canned returns the probe lines of a good run, by list name.
func cc1Canned(t *testing.T) map[string][]string {
	t.Helper()
	text, hidden, long := cc1Site+"/text.html", cc1Site+"/hidden.html", cc1Site+"/long.html"
	fields := cc1Site + "/fields.html"
	slow := cc1Site + "/slow.html"
	state := cc1Site + "/state.html"
	return map[string][]string{
		"cc1-ready": {cc2Reply(1, cc1Status(t))},
		"cc1-bind":  {cc2Reply(2, cc2Launch("Default", false))},
		"t1":        {cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, "https://example.com/", "direct"))},
		"t2":        {cc2Reply(1, cc1Status(t))},
		"uc3-text": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, text, "direct")), cc2Reply(3, cc1Read(t, 12, readMarker)),
			cc2Reply(4, cc1Status(t, cc1Group(7, 12))),
		},
		"uc3-hidden": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, hidden, "direct")),
			cc2Reply(3, cc1Signal(t, hidden, "LBA hidden", cc1Keep())),
		},
		"uc3-fields": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, fields, "direct")),
			cc2Reply(3, cc1Signal(t, fields, "LBA fields", "LBA-KEEP-FIELDS")),
		},
		"uc3-long": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, long, "direct")),
			cc2Reply(3, cc1LongPage(t, cc1Long(100000), "100000")),
			cc2Reply(4, cc1Page(t, 12, long, "LBA long", nil, "LBA-LONG-P0120 LBA-LONG-END")),
			cc2Reply(5, cc1LongPage(t, cc1Long(20000), "20000")),
		},
		"uc3-slow": {
			cc2Reply(1, cc1Page(t, 12, slow, "LBA slow", nil)),
			cc2Reply(2, cc1Page(t, 12, slow, "LBA slow", nil, "LBA-SLOW-MARKER")),
		},
		"nav-blank": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Fail("bad_args")), cc2Reply(3, cc1Moved(t, 12, text, "direct")),
			cc2Reply(4, cc1Moved(t, 12, "about:blank", "history")), cc2Reply(5, cc1Moved(t, 12, text, "history")),
			cc2Reply(6, cc1Read(t, 12, readMarker)),
		},
		"nav-samedoc": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, text, "direct")),
			cc2Reply(3, cc1Moved(t, 12, text+"#lba", "direct")), cc2Reply(4, cc1Moved(t, 12, text+"#lba-2", "direct")),
			cc2Reply(5, cc1Moved(t, 12, text+"#lba", "history")), cc2Reply(6, cc1Read(t, 12, readMarker)),
		},
		"uc8": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, text, "direct")), cc2Reply(3, cc1Read(t, 12, readMarker)),
			cc2Reply(5, cc1Read(t, 12, readMarker)),
		},
		"uc9-a": {
			cc2Reply(1, cc1Opened(t, 12)), cc2Reply(2, cc1Moved(t, 12, text, "direct")), cc2Reply(3, cc1Tabs(t, 12)),
			cc2Reply(5, cc1Tabs(t, 12)),
		},
		"uc9-b": {
			cc2Reply(1, cc1Opened(t, 13)), cc2Reply(2, cc1Tabs(t, 13)), cc2Reply(3, cc1LinkFail(t, "unknown_tab", cc1ForeignTab)),
			cc2Reply(4, cc1LinkFail(t, "unknown_tab", cc1ForeignTab)), cc2Reply(5, cc1LinkFail(t, "unknown_tab", "tab 999999 is not in this client's agent tab set")),
			cc2Reply(6, cc1Block(t, map[string]any{"tab_id": 13, "result": map[string]any{"ok": true}})), cc2Reply(7, cc1Tabs(t)),
		},
		"uc16": {
			cc2Reply(1, cc1Opened(t, 12)),
			cc2Reply(2, cc1LinkFail(t, "navigate_failed", "Chrome could not load the page: net::ERR_CONNECTION_REFUSED.")),
			cc2Reply(3, cc1Fail("not_attachable")), cc2Reply(4, cc1Fail("bad_args")),
		},
		"uc19-a": {
			cc2Reply(2, cc1Opened(t, 12)), cc2Reply(3, cc1Moved(t, 12, text, "direct")), cc2Reply(4, cc1Read(t, 12, readMarker)),
			cc2Reply(5, cc1Status(t, cc1Group(7, 12))), cc2Reply(6, cc1Tabs(t, 12)),
		},
		"uc19-b": {
			cc2Reply(2, cc1Opened(t, 13)), cc2Reply(3, cc1Moved(t, 13, state, "direct")),
			cc2Reply(4, cc1Page(t, 13, state, "LBA state", nil, "webdriver: false\nvisibilityState: visible")),
			cc2Reply(5, cc1Status(t, cc1Group(8, 13))), cc2Reply(6, cc1Tabs(t, 13)),
		},
		"uc22": {cc2Reply(1, cc1Status(t))},
	}
}

// cc1AX is what uidrive list gives in a good run.
const cc1AX = `[1] role=AXGroup depth=7 AXTitle="agent · cc1-t1"
[2] role=AXGroup depth=7 AXTitle="agent · cc1-ui"
[3] role=AXGroup depth=7 AXTitle="agent · cc1-a"
[4] role=AXGroup depth=7 AXTitle="agent · cc1-b"
[5] role=AXStaticText depth=20 AXValue="navigate"
[6] role=AXStaticText depth=20 AXValue="page_text"
[7] role=AXButton depth=9 AXTitle="Close Side Panel"
`

// cc1AuditCall returns the two lines of one call.
func cc1AuditCall(id, client, path, tool, url string, ms int64, cdp []string) []audit.Line {
	head := audit.Head{ID: id, Client: client, ClientPath: path, Tool: tool, URL: url, Event: audit.EventStart, TS: 1}
	end := head
	end.Event = audit.EventEnd
	return []audit.Line{
		audit.Start{Head: head, Args: json.RawMessage(`{}`)},
		audit.End{Head: end, MS: ms, Code: audit.CodeOK, CDP: cdp},
	}
}

// cc1AuditLines returns the audit file of a good run.
func cc1AuditLines(path string) []audit.Line {
	url := cc1Site + "/text.html"
	return slices.Concat(
		cc1AuditCall("a", "cc1-text", path, "tab_open", "about:blank", 5, []string{}),
		cc1AuditCall("b", "cc1-text", path, "navigate", url, 90, []string{readNavCDP}),
		cc1AuditCall("c", "cc1-text", path, "page_text", url, 40, []string{readAXList}),
		cc1AuditCall("d", "cc1-text", path, "browser_status", "", 1, []string{}),
		cc1AuditCall("e", "cc1-slow", path, "tab_open", cc1Site+"/slow.html", 2100, []string{}),
	)
}

// cc1Set is what a test can change before a run.
type cc1Set struct {
	canned map[string][]string
	ax     string
	lines  []audit.Line
}

// cc1Bed returns the stubs of a good run, with change applied.
func cc1Bed(t *testing.T, change func(*cc1Set)) string {
	t.Helper()
	dir := cc2Stubs(t, nil)
	resolved, err := filepath.EvalSymlinks(dir) // A daemon reads its parent with no links.
	if err != nil {
		t.Fatal(err)
	}
	set := cc1Set{canned: cc1Canned(t), ax: cc1AX, lines: cc1AuditLines(filepath.Join(resolved, "probe"))}
	if change != nil {
		change(&set)
	}
	cc2WriteCanned(t, dir, set.canned)
	cc2Write(t, filepath.Join(dir, "canned", "ax"), set.ax, 0o600)
	file := filepath.Join(dir, "gate", "root", "state", "audit.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := audit.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	for _, line := range set.lines {
		if err := log.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func cc1Run(t *testing.T, dir, mode, script string) cc2ScriptRun {
	t.Helper()
	return m1RunScript(t, "cc1", script, dir, mode, dir)
}

// cc1Line returns the one line of out that starts with prefix.
func cc1Line(out, prefix string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func cc1Prefs(t *testing.T, home string) string {
	t.Helper()
	return cc2Read(t, filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default", "Preferences"))
}

func TestM1ChromeSyntax(t *testing.T) {
	if out, err := exec.Command("/bin/bash", "-n", "m1_chrome.sh").CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := cc2Copy(t, "m1_main() {", "m1_main() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// cc1SeedDry is the SEED line of the seed after CC1-BIND in a dry run: no --pid and no --lba,
// and both sites of A1, because T1 opens https://example.com/ (#264, R9).
const cc1SeedDry = "SEED gaterun seed --bin <bin> --port <port> --profile Default --site https://example.com/ --site https://iana.org/help/example-domains"

func TestM1ChromeDryRunCC1(t *testing.T) {
	script := cc2Copy(t)
	dir := cc2Stubs(t, nil)
	for _, bin := range []string{"", dir} {
		r := m1WantDryRun(t, "cc1", script, dir, bin, cc1IDs)
		lines := strings.Split(strings.TrimSpace(r.out), "\n")
		for i, line := range lines { // The STEP lines and the one SEED line come last.
			if want := i < len(lines)-len(cc1IDs)-1; strings.HasPrefix(line, "PREREQ ") != want {
				t.Errorf("line %d = %q: the PREREQ lines must come first", i, line)
			}
		}
		// The seed comes after CC1-BIND, which writes the record of Default, and before T1,
		// the first step on a page after it.
		at := slices.Index(lines, cc1SeedDry)
		if at < 1 || at+1 >= len(lines) || !strings.HasPrefix(lines[at-1], "STEP CC1-BIND: ") || !strings.HasPrefix(lines[at+1], "STEP T1: ") ||
			len(claimLines(r.out, "SEED")) != 1 {
			t.Errorf("want the one line %q between CC1-BIND and T1:\n%s", cc1SeedDry, r.out)
		}
		for _, want := range []string{"PREREQ network: https://example.com/", "PREREQ grants: macOS Accessibility and Screen Recording"} {
			if !strings.Contains(r.out, want) {
				t.Errorf("no %q:\n%s", want, r.out)
			}
		}
	}
	broken := cc2Copy(t, "cc1_uc8() {", "cc1_gone() {")
	if r := m1RunScript(t, "cc1", broken, dir, "", dir, "--dry-run"); r.code != 1 || !strings.Contains(r.out, "FAIL UC8: ") {
		t.Errorf("a step with no function: exit %d\n%s", r.code, r.out)
	}
}

func TestM1ChromeDryRunDefault(t *testing.T) {
	dir := cc2Stubs(t, nil)
	m1WantDryRun(t, "", cc2Copy(t), dir, "", slices.Concat(cc2IDs[:len(cc2IDs)-1], cc1IDs))
}

func TestM1ChromeNoBin(t *testing.T) {
	dir := cc2Stubs(t, nil)
	r := m1RunScript(t, "", cc2Copy(t), dir, "", "")
	if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: M1_BIN is not set: run make acceptance-chrome") || r.log != nil {
		t.Errorf("exit %d, log %q\n%s", r.code, r.log, r.out)
	}
}

// TestM1ChromeCC1Rule pins what a good run cannot show: CC1 keeps out of the fixed wait
// of CC2.
func TestM1ChromeCC1Rule(t *testing.T) {
	script := cc2Read(t, "m1_chrome.sh")
	_, rest, ok := strings.Cut(script, "# === CC1 start ===")
	section, _, closed := strings.Cut(rest, "# === CC1 end ===")
	if !ok || !closed {
		t.Fatal("no CC1 section")
	}
	for _, banned := range []string{"cc2_settled", "CC2_SETTLE"} {
		if strings.Contains(section, banned) {
			t.Errorf("the CC1 section has %q", banned)
		}
	}
}

// cc1List returns the words of one marker list of the script.
func cc1List(t *testing.T, script, name string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + name + `='(.*)'$`).FindStringSubmatch(script)
	if m == nil {
		t.Fatalf("no line for %s", name)
	}
	return strings.Fields(m[1])
}

func TestM1ChromeHiddenMarkers(t *testing.T) {
	page := cc2Read(t, filepath.Join("..", "pages", "hidden.html"))
	script := cc2Read(t, "m1_chrome.sh")
	keep, drop, fields := cc1List(t, script, "CC1_KEEP"), cc1List(t, script, "CC1_DROP"), cc1List(t, script, "CC1_FIELDS")
	for _, marker := range regexp.MustCompile(`LBA-(?:KEEP|DROP)-[A-Z-]+`).FindAllString(page, -1) {
		if !slices.Contains(keep, marker) && !slices.Contains(drop, marker) && !slices.Contains(fields, marker) {
			t.Errorf("%s is in no list", marker)
		}
	}
	for _, marker := range slices.Concat(keep, drop, fields) {
		if !strings.Contains(page, marker) {
			t.Errorf("%s is not on the page", marker)
		}
	}
	for _, marker := range []string{"LBA-DROP-CONTENTEDITABLE", "8675309", "2187"} {
		if !slices.Contains(fields, marker) || slices.Contains(drop, marker) {
			t.Errorf("%s must be in CC1_FIELDS and not in CC1_DROP", marker)
		}
	}
}

// CC1_EDITABLE must name each contenteditable of fields.html, and only those, so a good
// row reads every form. The other markers of that page belong to the items of G2.
func TestM1ChromeFieldsMarkers(t *testing.T) {
	page := cc2Read(t, filepath.Join("..", "pages", "fields.html"))
	script := cc2Read(t, "m1_chrome.sh")
	editable := cc1List(t, script, "CC1_EDITABLE")
	var want []string
	for _, m := range regexp.MustCompile(`<[^>]*\bcontenteditable\b[^>]*>([^<]*)`).FindAllStringSubmatch(page, -1) {
		want = append(want, m[1])
	}
	slices.Sort(want)
	if len(want) == 0 || !slices.Equal(slices.Sorted(slices.Values(editable)), want) {
		t.Errorf("CC1_EDITABLE %q, want the markers of the page %q", editable, want)
	}
	if !strings.Contains(page, "LBA-KEEP-FIELDS") || !strings.Contains(script, `contains("LBA-KEEP-FIELDS")`) {
		t.Error("the page and the script must both have LBA-KEEP-FIELDS")
	}
}

// cc1WantFiles checks that each named file of a run has content.
func cc1WantFiles(t *testing.T, out string, names []string) {
	t.Helper()
	for _, name := range names {
		if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestM1ChromeStubRunCC1(t *testing.T) {
	t.Parallel()
	dir := cc1Bed(t, nil)
	r := cc1Run(t, dir, "", cc2Copy(t))
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	if strings.Contains(r.out, "FAIL ") || strings.Contains(r.out, "NOTE no ") {
		t.Errorf("a step failed or missed:\n%s", r.out)
	}
	out := filepath.Join(dir, "gate", "out")
	m1WantPassRows(t, r, dir, cc1IDs)

	pids, stops, presses := m1WantPidRule(t, r.log)
	if len(pids) != cc1Chrome {
		t.Errorf("pids %v, want a new one for each of %d Chromes", pids, cc1Chrome)
	}
	home := filepath.Join(dir, "gate", "home")
	want := append(slices.Repeat([]string{"stop @" + home}, cc1Chrome), "stop --pass @"+home)
	if !slices.Equal(stops, want) {
		t.Errorf("stops %q, want %q", stops, want)
	}
	// By the stub, the first press or click-on exits 5 and the third, the first of the
	// button, exits 4. UC16 answers the site prompt of its closed port (#264).
	confirm := "--role AXButton --name Confirm"
	wantPress := []string{confirm, confirm + " --index 0", "--name cc1-t1:", "--name Local Browser Agent", "--name cc1-ui:", "--name cc1-ui:", "--name cc1-ui:",
		"--role AXButton --name Always allow"}
	if !slices.Equal(presses, wantPress) {
		t.Errorf("presses %q, want %q", presses, wantPress)
	}
	// One seed, with the flags of its call place (R9): after the stop of CC1-BIND, so no
	// Chrome runs, and before the start of T1. Its lines stay in the output.
	wantSeed := "gaterun seed --bin " + dir + " --port 43210 --profile Default --site https://example.com/ --site https://iana.org/help/example-domains"
	if seeds := slices.DeleteFunc(slices.Clone(r.log), func(l string) bool { return !strings.HasPrefix(l, "gaterun ") }); !slices.Equal(seeds, []string{wantSeed}) {
		t.Errorf("seeds %q, want %q", seeds, wantSeed)
	}
	if at := slices.Index(r.log, wantSeed); at < 0 ||
		cc4Count(r.log[:at], "scratch start ") != 1 || cc4Count(r.log[:at], "scratch stop @") != 1 || cc4Count(r.log[at:], "scratch start ") != cc1Chrome-1 {
		t.Errorf("the seed is not between CC1-BIND and T1: %q", r.log)
	}
	for _, want := range []string{"\nPASS CC1-BIND: ", "\nSEED 127.0.0.1:43210 answered\n", "\nSEED example.com answered\n", "\nSEED iana.org answered\n", "\nPASS T1: "} {
		if !strings.Contains(r.out, want) {
			t.Errorf("no %q in the output:\n%s", want, r.out)
		}
	}
	for _, line := range r.log {
		if f := strings.Fields(line); f[0] == "uidrive" && slices.Contains([]string{"key", "type", "click", "activate"}, f[1]) {
			t.Errorf("%q ran: that path has had no live run", line)
		}
	}

	cc1WantFiles(t, out, slices.Concat(cc1Images, []string{"audit.jsonl", "uc8-tooltip.txt", "t1.ax", "uc8.ax", "uc19.ax", "uc3-fields.out"}))
	if list := cc2Read(t, filepath.Join(out, "uc3-fields.json")); !strings.Contains(list, "/fields.html") {
		t.Errorf("uc3-fields.json has no /fields.html:\n%s", list)
	}
	var prefs struct {
		Extensions struct {
			Pinned []string `json:"pinned_extensions"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal([]byte(cc1Prefs(t, home)), &prefs); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(prefs.Extensions.Pinned, []string{"aaaa"}) {
		t.Errorf("pinned %q, want the one extension", prefs.Extensions.Pinned)
	}
	m1WantListsRun(t, out, len(cc1Canned(t)))
}

func TestM1ChromeStubFailuresCC1(t *testing.T) {
	t.Parallel()
	failed := func(step int, code string) string { return cc2Reply(step, cc1Fail(code)) }
	reply := func(list string, at int, line func(t *testing.T) string) func(*testing.T, *cc1Set) {
		return func(t *testing.T, s *cc1Set) { s.canned[list][at] = line(t) }
	}
	pageRead := func(file, title string, signal bool) func(string) func(*testing.T) string {
		return func(body string) func(*testing.T) string {
			return func(t *testing.T) string {
				if signal {
					return cc2Reply(3, cc1Signal(t, cc1Site+file, title, body))
				}
				return cc2Reply(3, cc1Page(t, 12, cc1Site+file, title, nil, body))
			}
		}
	}
	text := pageRead("/text.html", "LBA text", false)
	hidden, hiddenNoSignal := pageRead("/hidden.html", "LBA hidden", true), pageRead("/hidden.html", "LBA hidden", false)
	fields, fieldsNoSignal := pageRead("/fields.html", "LBA fields", true), pageRead("/fields.html", "LBA fields", false)
	block := func(page map[string]any, top map[string]any) func(*testing.T) string {
		return func(t *testing.T) string {
			keys := map[string]any{"tab_id": 12, "page": page, "result": map[string]any{}}
			maps.Copy(keys, top)
			return cc2Reply(3, cc1Block(t, keys))
		}
	}
	version := func(v string) func(*testing.T, *cc1Set) {
		return func(t *testing.T, s *cc1Set) {
			line := strings.ReplaceAll(cc1Status(t), "1.2.3.4", v)
			s.canned["t2"][0] = cc2Reply(1, line)
		}
	}
	endAt := func(i int, set func(*audit.End)) func(*testing.T, *cc1Set) {
		return func(_ *testing.T, s *cc1Set) {
			end := s.lines[i].(audit.End)
			set(&end)
			s.lines[i] = end
		}
	}
	good := map[string]any{"untrusted": true, "url": cc1Site + "/text.html", "title": "LBA text", "text": readMarker}

	for _, tt := range []struct {
		name, mode, id, also, reason string
		change                       func(*testing.T, *cc1Set)
	}{
		{name: "empty text", id: "UC3-text", reason: "page_text", change: reply("uc3-text", 2, text(""))},
		{name: "top-level text", id: "UC3-text", reason: "page_text", change: reply("uc3-text", 2, block(
			map[string]any{"untrusted": true, "url": cc1Site + "/text.html", "title": "LBA text"}, map[string]any{"text": readMarker}))},
		{name: "not untrusted", id: "UC3-text", reason: "page_text", change: reply("uc3-text", 2, block(
			map[string]any{"untrusted": false, "url": cc1Site + "/text.html", "title": "LBA text", "text": readMarker}, nil))},
		{name: "cdp in text", id: "UC3-text", reason: "page_text", change: reply("uc3-text", 2, block(good, map[string]any{"cdp": []string{readNavCDP}}))},
		{name: "cdp name in a block", id: "UC3-text", reason: "page_text", change: reply("uc3-text", 2, block(good, map[string]any{"result": map[string]any{"x": readAXList}}))},
		{name: "title in the text", id: "UC3-text", reason: "page_text", change: reply("uc3-text", 2, text("LBA text\n"+readMarker))},
		{name: "tab not in group", id: "UC3-text", reason: "group", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc3-text"][3] = cc2Reply(4, cc1Status(t))
		}},
		{name: "hidden leak", id: "UC3-hidden", reason: "page_text", change: reply("uc3-hidden", 2, hidden(cc1Keep()+"\nLBA-DROP-PASSWORD"))},
		{name: "keep marker lost", id: "UC3-hidden", also: "UC3-fields", reason: "page_text", change: reply("uc3-hidden", 2, hidden("LBA-KEEP-OFFSCREEN-TOP"))},
		{name: "contenteditable leak", id: "UC3-fields", reason: "LBA-DROP-CONTENTEDITABLE", change: reply("uc3-hidden", 2, hidden(cc1Keep()+"\nLBA-DROP-CONTENTEDITABLE"))},
		{name: "number leak", id: "UC3-fields", reason: "8675309", change: reply("uc3-hidden", 2, hidden(cc1Keep()+"\n8675309"))},
		{name: "date leak by year", id: "UC3-fields", reason: "2187", change: reply("uc3-hidden", 2, hidden(cc1Keep()+"\n03/29/2187"))},
		{name: "contenteditable leak with no role", id: "UC3-fields", reason: "LBA-DROP-CE-PLAIN", change: reply("uc3-fields", 2, fields("LBA-KEEP-FIELDS\nLBA-DROP-CE-PLAIN"))},
		{name: "contenteditable leak with a role", id: "UC3-fields", reason: "LBA-DROP-CE-ROLE", change: reply("uc3-fields", 2, fields("LBA-KEEP-FIELDS\nLBA-DROP-CE-ROLE"))},
		{name: "leak on both pages names both", id: "UC3-fields", reason: "LBA-DROP-CONTENTEDITABLE LBA-DROP-CE-PLAIN", change: func(t *testing.T, s *cc1Set) {
			reply("uc3-hidden", 2, hidden(cc1Keep()+"\nLBA-DROP-CONTENTEDITABLE"))(t, s)
			reply("uc3-fields", 2, fields("LBA-KEEP-FIELDS\nLBA-DROP-CE-PLAIN"))(t, s)
		}},
		{name: "read-only text lost on the fields page", id: "UC3-fields", reason: "page_text has no LBA-KEEP-FIELDS", change: reply("uc3-fields", 2, fields("other"))},
		{name: "no signal on the hidden page", id: "UC3-hidden", reason: "no skipped_editable", change: reply("uc3-hidden", 2, hiddenNoSignal(cc1Keep()))},
		{name: "no signal on the fields page", id: "UC3-fields", reason: "no skipped_editable", change: reply("uc3-fields", 2, fieldsNoSignal("LBA-KEEP-FIELDS"))},
		{name: "a signal with no true value", id: "UC3-fields", reason: "no skipped_editable", change: reply("uc3-fields", 2, block(
			map[string]any{"untrusted": true, "url": cc1Site + "/fields.html", "title": "LBA fields", "skipped_editable": "LBA-DROP-CE-PLAIN", "text": "LBA-KEEP-FIELDS"}, nil))},
		{name: "a leak with no signal names the leak", id: "UC3-fields", reason: "LBA-DROP-CE-ROLE", change: reply("uc3-fields", 2, fieldsNoSignal("LBA-KEEP-FIELDS\nLBA-DROP-CE-ROLE"))},
		{name: "a hidden leak with no signal names the leak", id: "UC3-hidden", reason: "page_text has LBA-DROP-TEXTAREA", change: reply("uc3-hidden", 2, hiddenNoSignal(cc1Keep()+"\nLBA-DROP-TEXTAREA"))},
		{name: "a signal on the text page", id: "UC3-text", reason: "page_text", change: reply("uc3-text", 2, pageRead("/text.html", "LBA text", true)(readMarker))},
		{name: "no reply on the fields page", id: "UC3-fields", reason: "probe step 3", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc3-fields"][2] = `{"step":3,"kind":"call","status":"no_reply","detail":"timed out"}`
		}},
		{name: "probe of the fields page exits", mode: "probe-exit-uc3-fields", id: "UC3-fields", reason: "probe uc3-fields exited with 7"},
		{name: "short long page", id: "UC3-long", reason: "first page", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc3-long"][2] = cc2Reply(3, cc1LongPage(t, cc1Long(99999), "100000"))
		}},
		{name: "split pair", id: "UC3-long", reason: "first page", change: func(t *testing.T, s *cc1Set) {
			body := strings.Replace(cc1Long(100000), "日", "\uFFFD", 1)
			s.canned["uc3-long"][2] = cc2Reply(3, cc1LongPage(t, body, "100000"))
		}},
		{name: "slow not waited", id: "UC3-slow", reason: "slow", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc3-slow"][0] = cc2Reply(1, cc1Page(t, 12, cc1Site+"/slow.html", "", nil))
		}},
		{name: "slow ended early", id: "UC3-slow", reason: "slow", change: endAt(9, func(e *audit.End) { e.MS = 40 })},
		{name: "wrong version", id: "T2", reason: "browser_status", change: version("1.2.3.5")},
		{name: "major-only version", id: "T2", reason: "browser_status", change: version("1")},
		{name: "false timeout on back", id: "NAV-blank", reason: "false timeout", change: func(_ *testing.T, s *cc1Set) {
			s.canned["nav-blank"][3] = failed(4, "timeout")
		}},
		{name: "false timeout same-doc", id: "NAV-samedoc", reason: "false timeout", change: func(_ *testing.T, s *cc1Set) {
			s.canned["nav-samedoc"][2] = failed(3, "timeout")
		}},
		{name: "net error on T1", id: "T1", reason: "net::ERR_INTERNET_DISCONNECTED", change: func(_ *testing.T, s *cc1Set) {
			s.canned["t1"][1] = cc2Reply(2, cc1FailMsg("navigate_failed", "Chrome could not load the page: net::ERR_INTERNET_DISCONNECTED."))
		}},
		{name: "foreign tab listed", id: "UC9", reason: "tab_list", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc9-b"][1] = cc2Reply(2, cc1Tabs(t, 13, 12))
		}},
		{name: "foreign tab tells more", id: "UC9", reason: "message differs", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc9-b"][4] = cc2Reply(5, cc1LinkFail(t, "unknown_tab", "tab 12 was never in this client's agent tab set"))
		}},
		{name: "foreign error names a page", id: "UC9", reason: "foreign tab", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc9-b"][2] = cc2Reply(3, cc1LinkFail(t, "unknown_tab", "tab at /text.html is not in this client's agent tab set"))
		}},
		{name: "foreign tab names no browser", id: "UC9", reason: "foreign tab", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc9-b"][2] = failed(3, "unknown_tab")
		}},
		{name: "same group", id: "UC19", reason: "group", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-b"][3] = cc2Reply(5, cc1Status(t, cc1Group(7, 13)))
		}},
		{name: "same tab", id: "UC19", reason: "tab_open", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-b"][0] = cc2Reply(2, cc1Opened(t, 12))
		}},
		{name: "no reply to tab_open", id: "UC19", reason: "probe step 2", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc19-b"][0] = `{"step":2,"kind":"call","status":"no_reply","detail":"timed out"}`
		}},
		{name: "text of the other client", id: "UC19", reason: "B: page_text", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-b"][2] = cc2Reply(4, cc1Read(t, 13, readMarker))
		}},
		{name: "A on another page", id: "UC19", reason: "A: navigate", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-a"][1] = cc2Reply(3, cc1Moved(t, 12, cc1Site+"/state.html", "direct"))
		}},
		{name: "text missing for A", id: "UC19", reason: "A: page_text", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-a"][2] = cc2Reply(4, cc1Read(t, 12, "other"))
		}},
		{name: "foreign tab listed for A", id: "UC19", reason: "A: tab_list", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-a"][4] = cc2Reply(6, cc1Tabs(t, 12, 13))
		}},
		{name: "no label for A", id: "UC19", reason: "group label of A", change: func(_ *testing.T, s *cc1Set) {
			s.ax = strings.ReplaceAll(s.ax, "agent · cc1-a", "agent")
		}},
		{name: "no label for B", id: "UC19", reason: "group label of B", change: func(_ *testing.T, s *cc1Set) {
			s.ax = strings.ReplaceAll(s.ax, "agent · cc1-b", "agent")
		}},
		{name: "probe of the pair exits with a fault", mode: "probe-exit", id: "UC19", reason: "a probe of the pair exited with 7"},
		{name: "three sockets", mode: "three-socks", id: "UC19", reason: "sockets"},
		{name: "no reply to the status of A", id: "UC19", reason: "probe step 5", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc19-a"][3] = `{"step":5,"kind":"call","status":"no_reply","detail":"timed out"}`
		}},
		{name: "no reply on the hidden page", id: "UC3-hidden", also: "UC3-fields", reason: "probe step 3", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc3-hidden"][2] = `{"step":3,"kind":"call","status":"no_reply","detail":"timed out"}`
		}},
		{name: "no reply in a NAV row", id: "NAV-samedoc", reason: "probe step 3", change: func(_ *testing.T, s *cc1Set) {
			s.canned["nav-samedoc"][2] = `{"step":3,"kind":"call","status":"no_reply","detail":"timed out"}`
		}},
		{name: "cdp missing", id: "UC21", reason: "see audit.jsonl", change: endAt(5, func(e *audit.End) { e.CDP = nil })},
		{name: "no end line", id: "UC21", reason: "audit", change: func(_ *testing.T, s *cc1Set) {
			s.lines = slices.Delete(s.lines, 5, 6)
		}},
		{name: "marker in the audit file", id: "UC21", reason: "audit", change: endAt(5, func(e *audit.End) { e.URL = readMarker })},
		{name: "no label", id: "UC8", reason: "AX name is unverified", change: func(_ *testing.T, s *cc1Set) {
			s.ax = strings.ReplaceAll(s.ax, "agent · cc1-ui", "agent")
		}},
		{name: "many buttons", mode: "ui-many", id: "UC8", reason: "two controls"},
		{name: "focus guard", mode: "ui-focus", id: "UC8", reason: "exited with 3"},
		{name: "no button", mode: "ui-none", id: "UC8", reason: "no toolbar button"},
		{name: "no tooltip", mode: "no-tooltip", id: "UC8", reason: "tooltip"},
		{name: "empty image", mode: "empty-shot", id: "UC8", reason: "image"},
		{name: "no pin file", mode: "no-prefs", id: "T1", also: "UC8", reason: "pin"},
		{name: "pin file not JSON", mode: "bad-prefs", id: "T1", also: "UC8", reason: "is not JSON"},
		{name: "other tooltip path", mode: "other-tooltip", id: "UC8", reason: "in the tooltip"},
		{name: "T1 on another page", id: "T1", reason: "navigate to", change: func(t *testing.T, s *cc1Set) {
			s.canned["t1"][1] = cc2Reply(2, cc1Moved(t, 12, "https://example.com/login", "direct"))
		}},
		{name: "second page ends early", id: "UC3-long", reason: "second page", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc3-long"][3] = cc2Reply(4, cc1Page(t, 12, cc1Site+"/long.html", "LBA long", nil, "LBA-LONG-P0120"))
		}},
		{name: "default page too long", id: "UC3-long", reason: "default page", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc3-long"][4] = cc2Reply(5, cc1LongPage(t, cc1Long(100000), "100000"))
		}},
		{name: "timeout then wrong page", id: "NAV-blank", reason: "DEFECT false timeout at step 4", change: func(_ *testing.T, s *cc1Set) {
			s.canned["nav-blank"][3] = failed(4, "timeout")
			s.canned["nav-blank"][4] = failed(5, "bad_args")
		}},
		{name: "own tab not closed", id: "UC9", reason: "tab_close of its own tab", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc9-b"][5] = failed(6, "unknown_tab")
		}},
		{name: "A lost its tab", id: "UC9", reason: "tab_list of A after B", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc9-a"][3] = cc2Reply(5, cc1Tabs(t))
		}},
		{name: "closed port no net error", id: "UC16", reason: "closed port", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc16"][1] = cc2Reply(2, cc1LinkFail(t, "navigate_failed", cc1ForeignTab))
		}},
		{name: "closed port names no browser", id: "UC16", reason: "closed port", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc16"][1] = cc2Reply(2, cc1FailMsg("navigate_failed", "Chrome could not load the page: net::ERR_CONNECTION_REFUSED."))
		}},
		{name: "chrome url names a browser", id: "UC16", reason: "chrome://version", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc16"][2] = cc2Reply(3, cc1LinkFail(t, "not_attachable", cc1ForeignTab))
		}},
		{name: "data url names a browser", id: "UC16", reason: "data: url", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc16"][3] = cc2Reply(4, cc1LinkFail(t, "bad_args", cc1ForeignTab))
		}},
		{name: "chrome url other code", id: "UC16", reason: "chrome://version", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc16"][2] = failed(3, "bad_args")
		}},
		{name: "data url other code", id: "UC16", reason: "data: url", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc16"][3] = failed(4, "not_attachable")
		}},
		{name: "no group for B", id: "UC19", reason: "B: no group", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-b"][3] = cc2Reply(5, cc1Status(t))
		}},
		{name: "tab in the group of the other", id: "UC19", reason: "B: group", change: func(t *testing.T, s *cc1Set) {
			s.canned["uc19-b"][3] = cc2Reply(5, cc1Status(t, cc1Group(8, 12)))
		}},
		{name: "path of another client", id: "UC21", reason: "audit", change: endAt(3, func(e *audit.End) { e.ClientPath = "/bin/other" })},
		{name: "late daemon gets no browser", id: "UC22", reason: "browser_status", change: func(_ *testing.T, s *cc1Set) {
			s.canned["uc22"][0] = failed(1, "no_browser")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var change func(*cc1Set)
			if tt.change != nil {
				change = func(s *cc1Set) { tt.change(t, s) }
			}
			dir := cc1Bed(t, change)
			r := cc1Run(t, dir, tt.mode, cc2Copy(t))
			count := 1
			if tt.also != "" {
				count = 2
				if !strings.Contains(r.out, "FAIL "+tt.also+": ") {
					t.Errorf("no FAIL line for %s:\n%s", tt.also, r.out)
				}
			}
			line := cc1Line(r.out, "FAIL "+tt.id+": ")
			if r.code != 1 || !strings.Contains(line, tt.reason) {
				t.Errorf("exit %d, FAIL %s line %q, want 1 and %q:\n%s", r.code, tt.id, line, tt.reason, r.out)
			}
			if want := fmt.Sprintf("FAIL run: %d steps failed", count); !strings.Contains(r.out, want) {
				t.Errorf("no line %q:\n%s", want, r.out)
			}
			for _, id := range cc1IDs { // A failed row must hide no later row.
				if !strings.Contains(r.out, "PASS "+id+": ") && !strings.Contains(r.out, "FAIL "+id+": ") {
					t.Errorf("no line for %s:\n%s", id, r.out)
				}
			}
			if !strings.Contains(r.out, "PASS END: ") {
				t.Errorf("END did not pass:\n%s", r.out)
			}
			_, stops, _ := m1WantPidRule(t, r.log)
			if n := len(stops); n < cc1Chrome+1 {
				t.Errorf("%d stops, want a stop for each Chrome: %q", n, stops)
			}
		})
	}
}

// The pin writes one file. Only a scratch home may hold it, so each refusal must leave
// the file as setup wrote it.
func TestM1ChromePinScratchOnly(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, mode, reason string
		pairs              func(dir string) []string
		home               []string
	}{
		{name: "empty home", reason: "pin: no scratch home", pairs: func(string) []string {
			return []string{"local word=$1 home=${LBA_TEST_CHROME_HOME:-} root=", "local word=$1 home= root="}
		}},
		{name: "empty root", reason: "pin: no scratch root", pairs: func(string) []string {
			return []string{"root=${LBA_TEST_ROOT:-} real=", "root= real="}
		}},
		{name: "home outside the run", mode: "pin-outside", reason: "is not in the run of", home: []string{"elsewhere", "home"}},
		{name: "home with no marker", mode: "no-marker", reason: "has no scratch marker"},
		{name: "home under the real home", reason: "is under the real home", pairs: func(dir string) []string {
			return []string{"real=${HOME:-} resolved", "real=" + dir + " resolved"}
		}},
		{name: "home under a link to the real home", reason: "is under the real home", pairs: func(dir string) []string {
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(dir, link); err != nil {
				t.Fatal(err)
			}
			return []string{"real=${HOME:-} resolved", "real=" + link + " resolved"}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := cc1Bed(t, nil)
			var pairs []string
			if tt.pairs != nil {
				pairs = tt.pairs(dir)
			}
			r := cc1Run(t, dir, tt.mode, cc2Copy(t, pairs...))
			for _, id := range []string{"T1", "UC8"} {
				if line := cc1Line(r.out, "FAIL "+id+": "); !strings.Contains(line, tt.reason) {
					t.Errorf("FAIL %s line %q, want %q:\n%s", id, line, tt.reason, r.out)
				}
			}
			home := append([]string{dir}, "gate", "home")
			if tt.home != nil {
				home = append([]string{dir}, tt.home...)
			}
			if got := strings.TrimSpace(cc1Prefs(t, filepath.Join(home...))); got != "{}" {
				t.Errorf("Preferences changed: %q", got)
			}
			if !strings.Contains(r.out, "FAIL run: 2 steps failed") || r.code != 1 {
				t.Errorf("exit %d\n%s", r.code, r.out)
			}
		})
	}
}

// A full list of a dark tree has one row, as on G3 of 2026-11-07 after the lock. A row
// that reads a dump must not take it as a window with no panel or no label (issue 91).
func TestM1ChromeDarkTreeIsNoEvidence(t *testing.T) {
	t.Parallel()
	dir := cc1Bed(t, nil)
	r := cc1Run(t, dir, "dark", cc2Copy(t))
	for _, id := range []string{"T1", "UC8", "UC19"} {
		want := strings.ToLower(id) + ".ax has 1 rows: a tree with no window is no evidence"
		if line := cc1Line(r.out, "FAIL "+id+": "); !strings.Contains(line, want) {
			t.Errorf("FAIL %s line %q, want %q:\n%s", id, line, want, r.out)
		}
	}
	if r.code != 1 || !strings.Contains(r.out, "FAIL run: 3 steps failed") || !strings.Contains(r.out, "PASS END: ") {
		t.Errorf("exit %d, want 1, 3 failed steps, and END:\n%s", r.code, r.out)
	}
	if strings.Contains(r.out, "the screen locked") {
		t.Errorf("an open screen read as locked:\n%s", r.out)
	}
}

// A step that fails with the screen locked names the lock, keeps its note in a NOTE,
// and no later step runs. END still runs, because it needs no screen and it proves that
// the real Chrome stayed untouched (issue 91).
func TestM1ChromeLockStopsTheLivePart(t *testing.T) {
	t.Parallel()
	dir := cc1Bed(t, nil)
	cc2Write(t, filepath.Join(dir, "locked"), "", 0o600)
	r := cc1Run(t, dir, "dark", cc2Copy(t))
	if line := cc1Line(r.out, "FAIL T1: "); line != "FAIL T1: the screen locked" {
		t.Errorf("FAIL T1 line %q:\n%s", line, r.out)
	}
	if line := cc1Line(r.out, "NOTE T1: "); !strings.Contains(line, "the step saw: t1.ax has 1 rows") {
		t.Errorf("NOTE T1 line %q:\n%s", line, r.out)
	}
	if !strings.Contains(r.out, "PASS CC1-BIND: ") || !strings.Contains(r.out, "PASS END: ") {
		t.Errorf("CC1-BIND or END did not pass:\n%s", r.out)
	}
	later := cc1IDs[slices.Index(cc1IDs, "T1")+1 : len(cc1IDs)-1]
	for _, id := range later {
		if line := cc1Line(r.out, "FAIL "+id+": "); line != "FAIL "+id+": not run, the screen locked" {
			t.Errorf("FAIL %s line %q", id, line)
		}
	}
	if want := fmt.Sprintf("FAIL run: %d steps failed", 1+len(later)); r.code != 1 || !strings.Contains(r.out, want) {
		t.Errorf("exit %d, want 1 and %q:\n%s", r.code, want, r.out)
	}
	rows := cc2Read(t, filepath.Join(dir, "gate", "out", "M1.md"))
	for _, want := range []string{"| T1 | FAIL | the screen locked. The step saw: t1.ax has 1 rows", "| T2 | FAIL | not run, the screen locked |"} {
		if !strings.Contains(rows, want) {
			t.Errorf("no %q in M1.md:\n%s", want, rows)
		}
	}
	// The lock read names no pid, and each other uidrive call names the pid of its step.
	m1WantPidRule(t, r.log)
	if !slices.Contains(r.log, "uidrive check") {
		t.Errorf("no lock read in the log: %q", r.log)
	}
}

// UC3-fields reads the output of UC3-hidden, and the output folder outlives a run. So
// the file of an earlier run must not pass a row whose probe never ran, and the row
// must stop before it reads fields.html.
func TestM1ChromeFieldsNoStaleOutput(t *testing.T) {
	t.Parallel()
	dir := cc1Bed(t, nil)
	old := cc2Reply(3, cc1Page(t, 12, cc1Site+"/hidden.html", "LBA hidden", nil, cc1Keep()))
	cc2Write(t, filepath.Join(dir, "gate", "out", "uc3-hidden.out"), old+"\n", 0o600)
	r := cc1Run(t, dir, "", cc2Copy(t, "  cc1_once uc3-hidden ", "  m1_fail stop here\n  cc1_once uc3-hidden "))
	if line := cc1Line(r.out, "FAIL UC3-fields: "); !strings.Contains(line, "no uc3-hidden.out") {
		t.Errorf("FAIL UC3-fields line %q\n%s", line, r.out)
	}
	if _, err := os.Stat(filepath.Join(dir, "gate", "out", "uc3-fields.json")); !os.IsNotExist(err) {
		t.Errorf("the row went on to fields.html: %v", err)
	}
}

// The panel text decides nothing, because the image is the evidence. A miss must still
// reach the row, and not only the output of the run.
func TestM1ChromePanelMissInRow(t *testing.T) {
	t.Parallel()
	dir := cc1Bed(t, func(s *cc1Set) { s.ax = strings.ReplaceAll(s.ax, "AXValue=\"navigate\"", "AXValue=\"other\"") })
	r := cc1Run(t, dir, "", cc2Copy(t))
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	table := cc2Read(t, filepath.Join(dir, "gate", "out", "M1.md"))
	if !strings.Contains(table, "No navigate in t1-panel.ax") {
		t.Errorf("no panel miss in the rows:\n%s", table)
	}
}

// A live image taken right after the press showed the panel on its way out, and no image
// showed a call after the close (issue 61). So the closed image must wait for two equal
// reads with no panel, and the third press and its image must come after the call.
func TestM1ChromeUC8PanelOrder(t *testing.T) {
	t.Parallel()
	dir := cc1Bed(t, nil)
	r := cc1Run(t, dir, "", cc2Copy(t))
	if r.code != 0 || strings.Contains(r.out, "NOTE no ") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	if slices.Contains(r.log, "opened again before the call") {
		t.Error("the panel must open again after the call")
	}
	var seq []string
	for _, line := range cc2UILines(r.log) {
		f := strings.Fields(line)
		switch {
		case f[1] == "press" && strings.Contains(line, "--name cc1-ui:"):
			seq = append(seq, "press")
		case f[1] == "list" && len(f) == 3 && len(seq) > 0:
			seq = append(seq, "read")
		case f[1] == "shot" && len(seq) > 0:
			seq = append(seq, strings.TrimSuffix(filepath.Base(f[3]), ".png"))
		}
	}
	want := []string{
		"press", "read", "uc8-panel-open",
		"press", "read", "read", "read", "read", "uc8-panel-closed",
		"press", "read", "uc8-panel-reopened-after-call",
	}
	if len(seq) < len(want) || !slices.Equal(seq[:len(want)], want) {
		t.Errorf("order %q, want it to start with %q", seq, want)
	}
	out := filepath.Join(dir, "gate", "out")
	if ax := cc2Read(t, filepath.Join(out, "uc8-closed.ax")); strings.Contains(ax, "Close Side Panel") {
		t.Errorf("uc8-closed.ax still has the panel:\n%s", ax)
	}
	stamp := regexp.MustCompile(`uc8-panel-reopened-after-call\.png \(want: newest page_text row later than the close at \d\d:\d\d:\d\d\)`)
	if table := cc2Read(t, filepath.Join(out, "M1.md")); !stamp.MatchString(table) {
		t.Errorf("no image and close time in the rows:\n%s", table)
	}
}

// A miss of either read decides nothing, because the image is the evidence. It must
// reach the row whole, and the image must still be taken.
func TestM1ChromeUC8PanelMiss(t *testing.T) {
	t.Parallel()
	const (
		noClose = "No closed panel in uc8-closed.ax."
		noRow   = `No 2 of AXValue="page_text" in uc8-reopened-panel.ax.`
	)
	for _, tt := range []struct {
		mode string
		want []string
	}{
		{"panel-stays", []string{noClose, noRow}},
		{"no-later-row", []string{noRow}},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			t.Parallel()
			dir := cc1Bed(t, nil)
			r := cc1Run(t, dir, tt.mode, cc2Copy(t))
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			out := filepath.Join(dir, "gate", "out")
			table := cc2Read(t, filepath.Join(out, "M1.md"))
			for _, want := range append(tt.want, "uc8-panel-reopened-after-call.png") {
				if !strings.Contains(table, want) {
					t.Errorf("no %q in the rows:\n%s", want, table)
				}
			}
			cc1WantFiles(t, out, cc1Images)
		})
	}
}

// M1.md gets committed. A good row names no host, and a failed row quotes a block, so
// the host must go from it.
func TestM1ChromeNoHostInRows(t *testing.T) {
	t.Parallel()
	host, _, _ := strings.Cut(readHost(t), ".")
	for _, tt := range []struct {
		name   string
		change func(*cc1Set)
		word   string // A failed row has this word in place of the host.
	}{
		{name: "good run"},
		{name: "failed T2", word: "[host]", change: func(s *cc1Set) {
			s.canned["t2"][0] = cc2Reply(1, strings.ReplaceAll(cc1Status(t), "1.2.3.4", "1.2.3.5"))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := cc1Bed(t, tt.change)
			cc1Run(t, dir, "", cc2Copy(t))
			table := cc2Read(t, filepath.Join(dir, "gate", "out", "M1.md"))
			if strings.Contains(table, host) || !strings.Contains(table, tt.word) {
				t.Errorf("M1.md, want no %q and want %q:\n%s", host, tt.word, table)
			}
		})
	}
}

// m1_note is the one funnel to M1.md. The copy runs it with no stub and no step.
func TestM1ChromeNoteWords(t *testing.T) {
	t.Parallel()
	script := cc2Copy(t, `m1_main "$@"`, `M1_NOTE=$1; shift; m1_note "$@"`)
	host, _, _ := strings.Cut(readHost(t), ".")
	long := strings.Repeat("x", 295)
	for _, tt := range []struct {
		name string
		env  []string // Nil leaves HOME unset.
		text string
		want string
	}{
		{"home and host", []string{"HOME=/Users/a"}, "/Users/a/b on " + host + ".local", "[home]/b on [host].local"},
		{"each match", []string{"HOME=/Users/a"}, "/Users/a /Users/a " + host + " " + host, "[home] [home] [host] [host]"},
		{"one line", []string{"HOME=/Users/a"}, "one\ntwo|three", "one two three"},
		{"home ends in a slash", []string{"HOME=/Users/a/"}, "/Users/a/b", "[home]/b"},
		{"home with a pattern", []string{"HOME=/Users/*"}, "/Users/*/b /Users/a/b", "[home]/b /Users/a/b"},
		{"root as home", []string{"HOME=/"}, "/usr/bin", "/usr/bin"},
		{"empty home", []string{"HOME="}, "/Users/a on " + host, "/Users/a on [host]"},
		{"no home", nil, "/Users/a on " + host + "\nend", "/Users/a on [host] end"},
		{"a cut cannot leave a part", []string{"HOME=/Users/secret"}, long + "/Users/secret/b", long + "[home"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			note := filepath.Join(t.TempDir(), "note")
			cmd := exec.Command("/bin/bash", script, note, tt.text)
			cmd.Env = append(repo.EnvWithout("HOME"), tt.env...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			// cut can end the line, and the script reads the note with $(cat).
			if got := strings.TrimSuffix(cc2Read(t, note), "\n"); got != tt.want {
				t.Errorf("note %q, want %q", got, tt.want)
			}
		})
	}
}

// m1Sourcing writes a script with this body beside a copy of the gate script, at the
// path of test/investigate/run.sh, and returns its path. The body comes after the
// source line.
func m1Sourcing(t *testing.T, body string) string {
	t.Helper()
	tree := filepath.Dir(filepath.Dir(filepath.Dir(cc2Copy(t))))
	path := filepath.Join(tree, "test", "investigate", "run.sh")
	cc2Write(t, path, "#!/bin/bash\n. \"$(dirname \"$0\")/../acceptance/m1_chrome.sh\"\n"+body+"\n", 0o700)
	return path
}

// The arguments reach the sourced file, so with no guard each run below would start
// m1_main. A direct run stays covered by each test of a dry run.
func TestM1ChromeSourced(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"--dry-run"}, {"--bad"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			dir := cc2Stubs(t, nil)
			script := m1Sourcing(t, `declare -F m1_main; printf 'root %s\n' "$M1_ROOT"`)
			r := m1RunScript(t, "", script, dir, "", dir, args...)
			tree := filepath.Dir(filepath.Dir(filepath.Dir(script)))
			if want := "m1_main\nroot " + tree + "\n"; r.code != 0 || r.out != want {
				t.Errorf("exit %d, output %q, want %q", r.code, r.out, want)
			}
			if r.log != nil {
				t.Errorf("a stub ran: %q", r.log)
			}
		})
	}
}

func TestM1ChromeNoteCap(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		env  string
		set  string
		want int
	}{
		{name: "default", want: 300},
		{name: "an outer value does not change a gate run", env: "M1_NOTE_MAX=5", want: 300},
		{name: "set after the source", set: "M1_NOTE_MAX=800", want: 800},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			script := m1Sourcing(t, tt.set+"\nM1_NOTE=$1; shift; m1_note \"$@\"")
			note := filepath.Join(t.TempDir(), "note")
			cmd := exec.Command("/bin/bash", script, note, strings.Repeat("x", 900))
			cmd.Env = append(repo.EnvWithout("HOME", "M1_NOTE_MAX"), "HOME=/var/empty", tt.env)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			// cut can end the line, as in TestM1ChromeNoteWords.
			if got := len(strings.TrimSuffix(cc2Read(t, note), "\n")); got != tt.want {
				t.Errorf("note has %d characters, want %d", got, tt.want)
			}
		})
	}
}

// m1_main arms the one trap, so m1_at_exit is how a sourcing script gets its end. It
// runs after a good run and after a failed prerequisite, and a dry run has no end.
// m1RunScript fails on a server that stayed.
func TestM1ChromeAtExitHook(t *testing.T) {
	t.Parallel()
	script := m1Sourcing(t, `m1_at_exit() { cc2_server_stop; echo hook ran; }
hook_steps() { :; }
m1_main "$@"`)
	t.Run("a run", func(t *testing.T) {
		t.Parallel()
		dir := cc2Stubs(t, nil)
		r := m1RunScript(t, "hook", script, dir, "", dir)
		if r.code != 0 || !strings.HasSuffix(r.out, "hook ran\n") {
			t.Errorf("exit %d, output %q", r.code, r.out)
		}
	})
	t.Run("a failed prerequisite", func(t *testing.T) {
		t.Parallel()
		dir := cc2Stubs(t, nil)
		r := m1RunScript(t, "hook", script, dir, "", t.TempDir())
		if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: no tool") || !strings.HasSuffix(r.out, "hook ran\n") {
			t.Errorf("exit %d, output %q", r.code, r.out)
		}
	})
	// run.sh rewrites records.md from this hook, so a call with no tools must not reach it.
	t.Run("no M1_BIN", func(t *testing.T) {
		t.Parallel()
		dir := cc2Stubs(t, nil)
		r := m1RunScript(t, "hook", script, dir, "", "")
		if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: M1_BIN is not set") || strings.Contains(r.out, "hook ran") {
			t.Errorf("exit %d, output %q", r.code, r.out)
		}
	})
	t.Run("a dry run", func(t *testing.T) {
		t.Parallel()
		dir := cc2Stubs(t, nil)
		r := m1RunScript(t, "hook", script, dir, "", dir, "--dry-run")
		if r.code != 0 || strings.Contains(r.out, "hook ran") {
			t.Errorf("exit %d, output %q", r.code, r.out)
		}
	})
}

// A probe that has gone writes no more, so the step must not wait out the 70 s.
func TestM1ChromeGoneProbeFailsAtOnce(t *testing.T) {
	t.Parallel()
	canned := cc2Canned()
	canned["t19"] = canned["t19"][:1]
	dir := cc2Stubs(t, canned)
	start := time.Now()
	r := cc2RunScript(t, cc2Copy(t), dir, "", dir)
	if r.code != 1 || !strings.Contains(r.out, "FAIL T19: no reply to probe step 2") || !strings.Contains(r.out, "the probe has ended") {
		t.Errorf("exit %d\n%s", r.code, r.out)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("the run took %s", took)
	}
}

// A sourcing script gets its own word in each failure.
func TestM1ChromeScratchHomeWord(t *testing.T) {
	t.Parallel()
	dir := cc2Stubs(t, nil)
	script := m1Sourcing(t, "m1_scratch_home investigate\necho went on")
	r := m1RunScript(t, "", script, dir, "", dir)
	if r.code != 1 || r.out != "FAIL prereq: investigate: no scratch home\n" {
		t.Errorf("exit %d, output %q", r.code, r.out)
	}
}

func TestM1ChromeBindFailureStops(t *testing.T) {
	t.Parallel()
	dir := cc1Bed(t, func(s *cc1Set) { s.canned["cc1-bind"][0] = cc2Reply(2, cc2Launch("Default", true)) })
	r := cc1Run(t, dir, "", cc2Copy(t))
	if r.code != 1 || !strings.Contains(r.out, "FAIL CC1-BIND: browser_launch") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	for _, later := range []string{"T1: ", "END: ", "run: "} {
		if strings.Contains(r.out, "PASS "+later) || strings.Contains(r.out, "FAIL "+later) {
			t.Errorf("the run went on to %s\n%s", later, r.out)
		}
	}
}

// A failed seed is no step, and each later step would wait on a site prompt with no
// person, so it ends the run with a FAIL line, and a stop in case a Chrome stayed (#264). A
// lock is the exception, as in m1_step: the later steps are not run, and END still runs.
func TestM1ChromeSeedFailure(t *testing.T) {
	t.Parallel()
	home := func(dir string) string { return "scratch stop @" + filepath.Join(dir, "gate", "home") }
	t.Run("ends the run", func(t *testing.T) {
		t.Parallel()
		dir := cc1Bed(t, nil)
		r := cc1Run(t, dir, "seed-fail", cc2Copy(t))
		if r.code != 1 || !strings.Contains(r.out, "\nPASS CC1-BIND: ") ||
			!strings.Contains(r.out, "\nFAIL seed: the stub fails\nFAIL seed: gaterun seed exited with 1, see its lines above\n") {
			t.Fatalf("exit %d\n%s", r.code, r.out)
		}
		for _, later := range []string{"T1: ", "END: ", "run: "} {
			if strings.Contains(r.out, "PASS "+later) || strings.Contains(r.out, "FAIL "+later) {
				t.Errorf("the run went on to %s\n%s", later, r.out)
			}
		}
		// The stop, then the lock read, which names no pid.
		if n := len(r.log); n < 2 || r.log[n-2] != home(dir) || r.log[n-1] != "uidrive check" {
			t.Errorf("last calls %q, want %q and the lock read", r.log[max(n-2, 0):], home(dir))
		}
	})
	t.Run("a lock lets END run", func(t *testing.T) {
		t.Parallel()
		dir := cc1Bed(t, nil)
		cc2Write(t, filepath.Join(dir, "locked"), "", 0o600)
		r := cc1Run(t, dir, "seed-fail", cc2Copy(t))
		later := cc1IDs[1 : len(cc1IDs)-1]
		if want := fmt.Sprintf("FAIL run: %d steps failed", len(later)); r.code != 1 || !strings.Contains(r.out, want) ||
			!strings.Contains(r.out, "\nFAIL seed: the screen locked\nNOTE seed: gaterun seed exited with 1\n") || !strings.Contains(r.out, "\nPASS END: ") {
			t.Fatalf("exit %d, want 1, the lock of the seed, %q, and END:\n%s", r.code, want, r.out)
		}
		for _, id := range later {
			if line := cc1Line(r.out, "FAIL "+id+": "); line != "FAIL "+id+": not run, the screen locked" {
				t.Errorf("FAIL %s line %q", id, line)
			}
		}
		m1WantPidRule(t, r.log)
	})
}

func TestM1ChromeReadyLimit(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"no browser":              cc1Fail("no_browser"),
		"failure names a browser": cc1LinkFail(t, "timeout", "the browser did not answer in time"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := cc1Bed(t, func(s *cc1Set) { s.canned["cc1-ready"][0] = cc2Reply(1, line) })
			r := cc1Run(t, dir, "", cc2Copy(t))
			if r.code != 1 || !strings.Contains(r.out, "FAIL CC1-BIND: no browser after 1 tries of browser_status") {
				t.Errorf("exit %d\n%s", r.code, r.out)
			}
		})
	}
}

// A failed row must stop both probes. m1RunScript checks each pid that a stub logged.
func TestM1ChromeUC19NoLeak(t *testing.T) {
	t.Parallel()
	start := time.Now()
	dir := cc1Bed(t, func(s *cc1Set) { s.canned["uc19-b"][0] = cc2Reply(2, cc1Opened(t, 12)) })
	r := cc1Run(t, dir, "hold", cc2Copy(t))
	if r.code != 1 || !strings.Contains(r.out, "FAIL UC19: ") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	n := 0
	for _, line := range r.log {
		if strings.HasPrefix(line, "background pid ") {
			n++
		}
	}
	if n != 3 { // The server and both probes.
		t.Errorf("%d background pids, want 3: %q", n, r.log)
	}
	if took := time.Since(start); took > 25*time.Second { // A held stub lasts 30 s.
		t.Errorf("the run took %s", took)
	}
}
