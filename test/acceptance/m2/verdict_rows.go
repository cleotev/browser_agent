package m2

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The verdicts of the rows of the M2.1 gate scripts (#146): test/acceptance/m2_chrome.sh
// (gate step G1) and test/acceptance/m2_lifecycle.sh (gate step G2). A script writes the
// evidence of its rows in one folder, $LBA_GATE_OUT/g1 or $LBA_GATE_OUT/g2, as parts:
// one part for each probe of a row, with one base name for its files:
//
//	<part>.json         the call list of the probe
//	<part>.out          the probe output
//	<part>.server.log   the lines that the probe added to the log of the test server
//	<part>.audit.jsonl  the lines that the probe added to the audit log of the daemon
//
// Some rows have files of their own, named in their check: the output of a command
// (uc25.txt, uc32.txt), a uidrive list of the window (uc42-panel.ax, uc40-panel.ax), the
// press times of a uidrive route (uc36.stamps), or the audit lines of the whole run
// (t20-run.audit.jsonl, t10-run.audit.jsonl). testdata/g1 and testdata/g2 hold the same
// files: pass has the parts of a run in which every row passes, and broken/<ID> has the
// broken case of one row. The tool m2verdict prints the line of one row, RowLine.
const (
	PartCalls  = ".json"
	PartOut    = ".out"
	PartServer = ".server.log"
	PartAudit  = ".audit.jsonl"

	// The page strings that the rows type. No test page holds them, so a panel or a log
	// that shows one shows the text of the call.
	UC42Text = "LBA-PANEL-TEXT-1"

	// The texts of the spec that the rows compare whole. internal/daemon/result.go has
	// the hints, extension/src/guard.ts the guard, and extension/src/stop_view.ts the
	// warning of a shortcut with no key (spec 17.3, Results, Guard, and Stop).
	hintNoItems   = "The page has no interactive items. Call page_text, or call wait_for with until idle, then read again."
	hintNoMatch   = "No match. Call read_page with filter all."
	hintCanvasOff = "This page draws on a canvas. Screenshots are off. The user can set screenshots = true in the config."
	hintCanvasOn  = "This page draws on a canvas. Use screenshot, then act with a point."
	staleFix      = "Call read_page again."
	guardMessage  = "act works only on local test pages in M2.1."
	guardFix      = "M2.1 acts only on local test pages."
	noKeyText     = "The stop shortcut has no key. Set one in chrome://extensions/shortcuts."
	noKeyLine     = "Shortcut: none"

	// UC21ShotWidth is the max_width of the screenshot of UC21, and the scale of its point.
	UC21ShotWidth = 640
	// The far button of m2/offscreen.html is absolute at y 3000 (test/README.md).
	farTop = 3000
	// Each number of make toolsize stays under this budget (rule R5).
	toolBudget = 3000
)

// G1Rows and G2Rows are the rows with a verdict, in the order of their script. Each
// script also runs steps with no verdict of this file: BIND, END, and the chains.
var (
	G1Rows = []string{"T4", "T17", "UC8", "UC9", "UC10", "UC11", "UC12", "UC13", "UC14", "UC15", "UC19", "UC20",
		"UC21", "UC22", "UC23", "UC24", "UC27", "UC37", "UC38", "UC39", "UC42", "UC25", "UC32", "T20", "UC31", "T10"}
	G2Rows = []string{"UC36", "UC40", "T10-kill"}
)

// UC25Tests are the scripted Go tests of #124 that UC25 runs, with no Chrome.
var UC25Tests = []string{
	"TestActionTableRefusals", "TestActRefForms", "TestMCPActRefNoEnvelope",
	"TestM22ValuesRefused", "TestMCPActFourthRefused", "TestLoopActFourthRefused",
}

// rowChecks maps each row to its check. A check returns the facts of a PASS and adds a
// reason to the evidence for each failure.
var rowChecks = map[string]func(*rowEvidence) []string{
	"T4": rowT4, "T17": rowT17, "UC8": rowUC8, "UC9": rowUC9, "UC10": rowUC10, "UC11": rowUC11,
	"UC12": rowUC12, "UC13": rowUC13, "UC14": rowUC14, "UC15": rowUC15, "UC19": rowUC19, "UC20": rowUC20,
	"UC21": rowUC21, "UC22": rowUC22, "UC23": rowUC23, "UC24": rowUC24, "UC27": rowUC27, "UC37": rowUC37,
	"UC38": rowUC38, "UC39": rowUC39, "UC42": rowUC42, "UC25": rowUC25, "UC32": rowUC32, "T20": rowT20,
	"UC31": rowUC31, "T10": rowT10, "UC36": rowUC36, "UC40": rowUC40, "T10-kill": rowT10Kill,
}

// RowLine judges one row on the folder dir. It returns "<id> PASS <facts>" or "<id> FAIL
// <reasons>", one line, and whether it passed. known is false for an id with no check.
func RowLine(id, dir string) (line string, pass, known bool) {
	check, known := rowChecks[id]
	if !known {
		return "", false, false
	}
	e := &rowEvidence{dir: dir}
	facts := check(e)
	if len(e.reasons) > 0 {
		return claimLine(id, e.reasons), false, true
	}
	return oneLine(id + " PASS " + strings.Join(facts, "; ")), true, true
}

func oneLine(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }

// count prints a number with the singular or the plural of its noun.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// rowEvidence reads the files of one row and keeps the reasons of a FAIL.
type rowEvidence struct {
	dir     string
	reasons []string
}

func (e *rowEvidence) fail(format string, args ...any) {
	e.reasons = append(e.reasons, fmt.Sprintf(format, args...))
}

// file reads one file of the folder. A missing file adds a reason with its base name.
func (e *rowEvidence) file(name string) ([]byte, bool) {
	files, reasons := readEvidence(e.dir, []string{name})
	e.reasons = append(e.reasons, reasons...)
	return files[name], len(reasons) == 0
}

// calls reads the call list and the probe output of one part.
func (e *rowEvidence) calls(part string) (rowCalls, bool) {
	list, okList := e.file(part + PartCalls)
	out, okOut := e.file(part + PartOut)
	if !okList || !okOut {
		return rowCalls{}, false
	}
	l, err := readCallList(list, out)
	if err != nil {
		e.fail("the call list %s does not parse", part+PartCalls)
		return rowCalls{}, false
	}
	return rowCalls{part: part, list: l, out: out}, true
}

// reports reads the /204 reports of one part.
func (e *rowEvidence) reports(part string) ([]url.Values, bool) {
	log, ok := e.file(part + PartServer)
	return readReports(log), ok
}

// audit reads the audit lines of one part, or of a file of the row.
func (e *rowEvidence) audit(name string) ([]auditCall, bool) {
	log, ok := e.file(name)
	return readAudit(log), ok
}

// rowCalls is the call list and the probe output of one part.
type rowCalls struct {
	part string
	list callList
	out  []byte
}

// block reads the text block of the step with a save name. A step with no result adds
// a reason and gives false.
func (c rowCalls) block(e *rowEvidence, save string) (rowBlock, bool) {
	var b rowBlock
	if why := c.list.block(save, &b); why != "" {
		e.fail("%s: step %s has %s", c.part, save, why)
		return b, false
	}
	return b, true
}

// result reads the block of a step that item has judged already, so it adds no reason.
func (c rowCalls) result(save string) rowBlock {
	var b rowBlock
	c.list.block(save, &b)
	return b
}

// ok reads a block that must be a result with no code.
func (c rowCalls) ok(e *rowEvidence, save string) (rowBlock, bool) {
	b, ok := c.block(e, save)
	if ok && b.Code != "" {
		e.fail("%s: step %s gave %s, want a result", c.part, save, b.Code)
		return b, false
	}
	return b, ok
}

// act reads an act block that must be a result with ok: true.
func (c rowCalls) act(e *rowEvidence, save string) (rowBlock, bool) {
	b, ok := c.ok(e, save)
	if ok && !b.Result.OK {
		e.fail("%s: act %s has no ok: true", c.part, save)
		return b, false
	}
	return b, ok
}

// item checks that the item at index i of the read with a save name has the name that
// the act after it expects, and returns it. The script takes the ref by index.
func (c rowCalls) item(e *rowEvidence, save string, i int, name string) (rowItem, bool) {
	b, ok := c.ok(e, save)
	if !ok {
		return rowItem{}, false
	}
	items := b.items()
	if i >= len(items) {
		e.fail("%s: read %s has %d items, so no item %d (%s)", c.part, save, len(items), i, name)
		return rowItem{}, false
	}
	if items[i].Name != name {
		e.fail("%s: item %d of read %s is %q, want %q", c.part, i, save, items[i].Name, name)
		return items[i], false
	}
	return items[i], true
}

// rawLine is the part of a probe line that the image and the tool list need: the whole
// reply of a call or a method step.
type rawLine struct {
	Step   int    `json:"step"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Raw    string `json:"raw"`
}

// raw returns the reply of the step with a save name, from its first line with a result.
func (c rowCalls) raw(save string) (string, bool) {
	step, ok := c.list.steps[save]
	if !ok {
		return "", false
	}
	for line := range bytes.Lines(c.out) {
		var l rawLine
		if json.Unmarshal(line, &l) == nil && l.Step == step && l.Status == "result" && (l.Kind == "call" || l.Kind == "method") {
			return l.Raw, true
		}
	}
	return "", false
}

// toolNames reads the tool names of a tools/list step.
func (c rowCalls) toolNames(e *rowEvidence, save string) ([]string, bool) {
	raw, ok := c.raw(save)
	var reply struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if !ok || json.Unmarshal([]byte(raw), &reply) != nil {
		e.fail("%s: no tools/list reply at step %s", c.part, save)
		return nil, false
	}
	var names []string
	for _, t := range reply.Result.Tools {
		names = append(names, t.Name)
	}
	return names, true
}

// image reads the PNG of the image block of a screenshot step, and returns its size.
func (c rowCalls) image(e *rowEvidence, save string) (width, height int, ok bool) {
	raw, ok := c.raw(save)
	var reply struct {
		Result struct {
			Content []struct {
				Type     string `json:"type"`
				Data     string `json:"data"`
				MimeType string `json:"mimeType"`
			} `json:"content"`
		} `json:"result"`
	}
	if !ok || json.Unmarshal([]byte(raw), &reply) != nil {
		e.fail("%s: no reply of the screenshot at step %s", c.part, save)
		return 0, 0, false
	}
	for _, block := range reply.Result.Content {
		if block.Type != "image" {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(block.Data)
		if err != nil {
			e.fail("%s: the image of step %s is not base64", c.part, save)
			return 0, 0, false
		}
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			e.fail("%s: the image of step %s is not a PNG", c.part, save)
			return 0, 0, false
		}
		return config.Width, config.Height, true
	}
	e.fail("%s: the screenshot of step %s has no image block", c.part, save)
	return 0, 0, false
}

// rowItem is one item of page.items or page.matches.
type rowItem struct {
	Ref   string   `json:"ref"`
	Role  string   `json:"role"`
	Name  string   `json:"name"`
	State []string `json:"state"`
	Frame string   `json:"frame"`
}

// rowBlock is the part of a text block that the rows read.
type rowBlock struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
	Source  string `json:"source"`
	TabID   int64  `json:"tab_id"`
	Page    struct {
		Untrusted bool       `json:"untrusted"`
		URL       string     `json:"url"`
		Items     *[]rowItem `json:"items"`
		Matches   *[]rowItem `json:"matches"`
		Cover     *struct {
			Role string `json:"role"`
			Name string `json:"name"`
		} `json:"cover"`
	} `json:"page"`
	Result struct {
		OK          bool   `json:"ok"`
		PageChanged *bool  `json:"page_changed"`
		Generation  int    `json:"generation"`
		MoreCursor  string `json:"more_cursor"`
		Canvas      bool   `json:"canvas"`
		Hint        string `json:"hint"`
		Method      string `json:"method"`
		Met         *bool  `json:"met"`
		WaitedMS    int    `json:"waited_ms"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
	} `json:"result"`
}

func (b rowBlock) items() []rowItem {
	if b.Page.Items == nil {
		return nil
	}
	return *b.Page.Items
}

func (b rowBlock) matches() []rowItem {
	if b.Page.Matches == nil {
		return nil
	}
	return *b.Page.Matches
}

// changed names the page_changed of an act: true, false, or none.
func (b rowBlock) changed() string {
	if b.Result.PageChanged == nil {
		return "none"
	}
	return strconv.FormatBool(*b.Result.PageChanged)
}

// met names the met of a wait_for: true, false, or none.
func (b rowBlock) met() string {
	if b.Result.Met == nil {
		return "none"
	}
	return strconv.FormatBool(*b.Result.Met)
}

// === Reports ===

// matching returns the reports that have each key and value of query.
func matching(reports []url.Values, query string) []url.Values {
	var out []url.Values
	for _, r := range reports {
		if reported([]url.Values{r}, query) {
			out = append(out, r)
		}
	}
	return out
}

// nOf is the number of a report within its page load, 0 for none.
func nOf(r url.Values) int {
	n, _ := strconv.Atoi(r.Get("n"))
	return n
}

// last returns the report with the highest n of those that match query.
func last(reports []url.Values, query string) (url.Values, bool) {
	found := matching(reports, query)
	if len(found) == 0 {
		return nil, false
	}
	return slices.MaxFunc(found, func(a, b url.Values) int { return nOf(a) - nOf(b) }), true
}

// windowScrolls returns the scroll reports of the window of m2/offscreen.html: state
// reports, so they have no id, as test/README.md says.
func windowScrolls(reports []url.Values) []url.Values {
	var out []url.Values
	for _, r := range matching(reports, "page=offscreen&ev=scroll") {
		if !r.Has("id") {
			out = append(out, r)
		}
	}
	return out
}

// untrusted returns the events of the reports with trusted other than true.
func untrusted(reports []url.Values) []string {
	var out []string
	for _, r := range reports {
		if r.Has("trusted") && r.Get("trusted") != "true" {
			out = append(out, r.Get("ev"))
		}
	}
	return out
}

// eventsOf returns the events of the reports that are in the list, in order.
func eventsOf(reports []url.Values, events ...string) []string {
	var out []string
	for _, r := range reports {
		if slices.Contains(events, r.Get("ev")) {
			out = append(out, r.Get("ev")+" of "+r.Get("id"))
		}
	}
	return out
}

func number(r url.Values, key string) (float64, bool) {
	v, err := strconv.ParseFloat(r.Get(key), 64)
	return v, err == nil
}

// at reports whether a report has the point x, y within half a pixel.
func at(r url.Values, x, y float64) bool {
	rx, okX := number(r, "x")
	ry, okY := number(r, "y")
	return okX && okY && math.Abs(rx-x) <= 0.5 && math.Abs(ry-y) <= 0.5
}

// loads counts the requests of a log of the test server with exactly this path.
func loads(log []byte, path string) int {
	n := 0
	for raw := range bytes.Lines(log) {
		var l struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(raw, &l) == nil && l.Path == path {
			n++
		}
	}
	return n
}

// === Audit ===

// auditOf returns the calls of one tool. An act also needs its action.
func auditOf(calls []auditCall, tool, action string) []auditCall {
	var out []auditCall
	for _, c := range calls {
		if c.Tool == tool && (action == "" || c.arg("action") == action) {
			out = append(out, c)
		}
	}
	return out
}

// inputCommands returns the Input commands of an end line.
func inputCommands(c auditCall) []string {
	var out []string
	if c.End != nil {
		for _, cmd := range c.End.CDP {
			if strings.HasPrefix(cmd, "Input.") {
				out = append(out, cmd)
			}
		}
	}
	return out
}

// noInput fails each call that has no end line or that sent an Input command.
func noInput(e *rowEvidence, part, what string, calls []auditCall) {
	for _, c := range calls {
		switch cmds := inputCommands(c); {
		case c.End == nil:
			e.fail("%s: the %s has no end line", part, what)
		case len(cmds) > 0:
			e.fail("%s: the end line of the %s has %s", part, what, strings.Join(cmds, ", "))
		}
	}
}

// === G1 rows ===

// T4 (UC1): two browsers and no choice. navigate gives ambiguous_browser, and no request
// reaches the test server.
func rowT4(e *rowEvidence) []string {
	c, ok := e.calls("t4")
	if !ok {
		return nil
	}
	if b, ok := c.block(e, "nav"); ok && b.Code != "ambiguous_browser" {
		e.fail("navigate with two browsers and no choice gave %s, want ambiguous_browser", answerOf(b.Code))
	}
	if log, ok := e.file("t4" + PartServer); ok && len(bytes.TrimSpace(log)) > 0 {
		e.fail("the server log has %d requests from the run of the navigate, want none", bytes.Count(bytes.TrimSpace(log), []byte("\n"))+1)
	}
	return []string{"navigate with two browsers and no choice gave ambiguous_browser", "no request in t4.server.log"}
}

// T17 (UC3): read_page, find, and an act click leave no trace that t17.html can see.
func rowT17(e *rowEvidence) []string {
	c, ok := e.calls("t17")
	reports, okLog := e.reports("t17")
	if !ok || !okLog {
		return nil
	}
	c.item(e, "read", 0, "Press me")
	if b, ok := c.ok(e, "find"); ok && !slices.ContainsFunc(b.matches(), func(m rowItem) bool { return m.Name == "Press me" }) {
		e.fail("find Press gave no match Press me")
	}
	c.act(e, "press")
	reports = matching(reports, "page=t17")
	if len(matching(reports, "ev=click&id=press&trusted=true")) == 0 {
		e.fail("no trusted click of press: the act did not reach the page, so its counts say nothing")
	}
	resources := matching(reports, "ev=resources")
	if len(resources) < 2 {
		e.fail("%d resources reports, want one at load and one after the click", len(resources))
	} else if v := resources[0].Get("v"); slices.ContainsFunc(resources, func(r url.Values) bool { return r.Get("v") != v }) {
		e.fail("the resources count changed: %s", strings.Join(values(resources, "v"), ", "))
	}
	for _, want := range []struct{ ev, good string }{{"mutations", "0"}, {"manifest", "failed"}, {"message", "none"}} {
		found := matching(reports, "ev="+want.ev)
		if len(found) == 0 {
			e.fail("no %s report", want.ev)
		}
		for _, r := range found {
			if r.Get("v") != want.good {
				e.fail("ev=%s&v=%s, want v=%s", want.ev, r.Get("v"), want.good)
			}
		}
	}
	n := "?"
	if len(resources) > 0 {
		n = resources[0].Get("v")
	}
	return []string{"mutations 0", "resources " + n + " before and after the click", "manifest failed", "message none"}
}

func values(reports []url.Values, key string) []string {
	var out []string
	for _, r := range reports {
		out = append(out, r.Get(key))
	}
	return out
}

// UC8: the cap and the cursor of filter all, a frame item, and the canvas hint.
func rowUC8(e *rowEvidence) []string {
	c, ok := e.calls("uc8")
	if !ok {
		return nil
	}
	first, ok1 := c.ok(e, "all1")
	rest, ok2 := c.ok(e, "all2")
	frame, ok3 := c.ok(e, "frame")
	canvas, ok4 := c.ok(e, "canvas")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return nil
	}
	for save, b := range map[string]rowBlock{"all1": first, "all2": rest, "frame": frame, "canvas": canvas} {
		if !b.Page.Untrusted {
			e.fail("read %s has no page.untrusted: true", save)
		}
	}
	if n := len(first.items()); n != 100 {
		e.fail("the first read of long.html has %d items, want 100", n)
	}
	if want := fmt.Sprintf("g%d:100", first.Result.Generation); first.Result.MoreCursor != want {
		e.fail("the first read has more_cursor %q, want %q", first.Result.MoreCursor, want)
	}
	if rest.Result.MoreCursor != "" {
		e.fail("the read of the cursor has more_cursor %q, want the rest and none", rest.Result.MoreCursor)
	}
	all := append(slices.Clone(first.items()), rest.items()...)
	refs := map[string]bool{}
	names := map[string]bool{}
	for _, it := range all {
		if refs[it.Ref] {
			e.fail("ref %s comes twice in the two reads", it.Ref)
		}
		refs[it.Ref], names[it.Name] = true, true
	}
	for _, name := range []string{"Button 1", "Button 100", "Button 101", "Button 250"} {
		if !names[name] {
			e.fail("no item %s in the two reads of long.html", name)
		}
	}
	if !slices.ContainsFunc(frame.items(), func(it rowItem) bool { return it.Name == "Frame name" && it.Frame == "f1" }) {
		e.fail("frame_top.html has no item Frame name with frame f1")
	}
	if !canvas.Result.Canvas || canvas.Result.Hint != hintCanvasOff {
		e.fail("canvas.html gave canvas %t and hint %q, want true and the hint of screenshots off", canvas.Result.Canvas, canvas.Result.Hint)
	}
	return []string{fmt.Sprintf("100 items and more_cursor %s, then %d more with no cursor", first.Result.MoreCursor, len(rest.items())),
		"Frame name with frame f1", "canvas true with its hint", "each page untrusted"}
}

// UC9: find answers from the stored tree with no CDP command.
func rowUC9(e *rowEvidence) []string {
	c, ok := e.calls("uc9")
	calls, okAudit := e.audit("uc9" + PartAudit)
	if !ok || !okAudit {
		return nil
	}
	b, ok := c.ok(e, "find")
	if !ok {
		return nil
	}
	m := b.matches()
	if len(m) == 0 || len(m) > 5 {
		e.fail("find Press gave %d matches, want 1 to 5", len(m))
	}
	for _, it := range m {
		if !refPattern.MatchString(it.Ref) || !strings.Contains(strings.ToLower(it.Name), "press") {
			e.fail("find gave the match %q %q", it.Ref, it.Name)
		}
	}
	finds := auditOf(calls, "find", "")
	switch {
	case len(finds) != 1 || finds[0].End == nil:
		e.fail("%d find calls with an end line in the audit, want 1", len(finds))
	case finds[0].End.CDP == nil || len(finds[0].End.CDP) > 0:
		e.fail("the end line of find has cdp %v, want []", finds[0].End.CDP)
	}
	return []string{"find gave " + count(len(m), "match", "matches") + " with refs", "its end line has cdp []"}
}

var refPattern = regexp.MustCompile(`^e[1-9][0-9]{0,5}$`)

// UC10: double_click, right_click, and hover on click.html, and a click on the far
// button, each with trusted events.
func rowUC10(e *rowEvidence) []string {
	hover, ok1 := e.calls("uc10-hover")
	clicks, ok2 := e.calls("uc10-clicks")
	far, ok3 := e.calls("uc10-far")
	hoverLog, ok4 := e.reports("uc10-hover")
	clickLog, ok5 := e.reports("uc10-clicks")
	farLog, ok6 := e.reports("uc10-far")
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
		return nil
	}
	hover.item(e, "read", 0, "Press me")
	hover.act(e, "hover")
	if len(matching(hoverLog, "ev=mousemove&id=press&trusted=true")) == 0 {
		e.fail("the hover gave no trusted mousemove on press")
	}
	if down := eventsOf(hoverLog, "mousedown", "mouseup", "click"); len(down) > 0 {
		e.fail("the hover gave %s", strings.Join(down, ", "))
	}
	clicks.item(e, "read", 0, "Press me")
	clicks.act(e, "double")
	clicks.act(e, "right")
	if len(matching(clickLog, "ev=dblclick&id=press&trusted=true")) == 0 {
		e.fail("no trusted dblclick of press")
	}
	if len(matching(clickLog, "ev=contextmenu&id=press&button=2&trusted=true")) == 0 {
		e.fail("no trusted contextmenu with button 2 of press")
	}
	far.item(e, "read", 1, "Far button")
	far.act(e, "far")
	click, ok := last(farLog, "ev=click&id=far&trusted=true")
	if !ok {
		e.fail("no trusted click of far")
	} else if !slices.ContainsFunc(windowScrolls(farLog), func(r url.Values) bool { return nOf(r) < nOf(click) }) {
		e.fail("no scroll of the window before the click of far")
	}
	for _, log := range [][]url.Values{hoverLog, clickLog, farLog} {
		if bad := untrusted(log); len(bad) > 0 {
			e.fail("events with trusted other than true: %s", strings.Join(bad, ", "))
		}
	}
	return []string{"trusted dblclick and contextmenu (button 2) of press", "the hover gave mousemove and no mousedown",
		"the far button got a window scroll, then a trusted click"}
}

// UC11: the act result, the old refs of the same read, a page change, and quiet_ms.
func rowUC11(e *rowEvidence) []string {
	c, ok := e.calls("uc11")
	calls, okAudit := e.audit("uc11" + PartAudit)
	if !ok || !okAudit {
		return nil
	}
	c.item(e, "read", 0, "Press me")
	read := c.result("read")
	for _, save := range []string{"first", "again"} {
		if b, ok := c.act(e, save); ok && (b.changed() != "false" || b.Result.Generation != read.Result.Generation) {
			e.fail("act %s gave page_changed %s and generation %d, want false and %d", save, b.changed(), b.Result.Generation, read.Result.Generation)
		}
	}
	c.item(e, "navread", 0, "Plain link")
	navRead := c.result("navread")
	link, okLink := c.act(e, "link")
	if okLink {
		if link.changed() != "true" || link.Result.Generation != navRead.Result.Generation+1 {
			e.fail("the click of Plain link gave page_changed %s and generation %d, want true and %d", link.changed(), link.Result.Generation, navRead.Result.Generation+1)
		}
		if n := len(link.items()); n > 20 {
			e.fail("the click of Plain link gave %d page.items, want 20 at most", n)
		}
		if !strings.HasSuffix(link.Page.URL, "/m2/nav_target.html?via=plain") {
			e.fail("the click of Plain link ended on %q", link.Page.URL)
		}
	}
	c.item(e, "timerread", 0, "Start")
	c.act(e, "timer")
	clicks := auditOf(calls, "act", "click")
	var timer *auditCall
	if i := slices.IndexFunc(clicks, func(a auditCall) bool { return string(a.args["quiet_ms"]) == "500" }); i >= 0 {
		timer = &clicks[i]
	}
	ms := int64(-1)
	switch {
	case timer == nil || timer.End == nil:
		e.fail("no act with quiet_ms 500 and an end line in the audit")
	case timer.End.MS >= 1500:
		e.fail("the act with quiet_ms 500 took %d ms, want less than 1500", timer.End.MS)
	default:
		ms = timer.End.MS
	}
	return []string{fmt.Sprintf("two acts on one read gave page_changed false at generation %d", read.Result.Generation),
		fmt.Sprintf("the link gave page_changed true, generation %d, %d items", link.Result.Generation, len(link.items())),
		fmt.Sprintf("the act with quiet_ms 500 took %d ms", ms)}
}

// UC12: type, a Meta+A chord, Enter in a form, and a long type on keys.html.
func rowUC12(e *rowEvidence) []string {
	c, ok := e.calls("uc12")
	reports, okLog := e.reports("uc12")
	if !ok || !okLog {
		return nil
	}
	for _, read := range []struct {
		save string
		at   int
		name string
	}{{"r1", 0, "Notes"}, {"r2", 0, "Notes"}, {"r3", 0, "Notes"}, {"r4", 2, "Line"}, {"r5", 2, "Line"}} {
		c.item(e, read.save, read.at, read.name)
	}
	for _, save := range []string{"abc", "selall", "x", "long", "enter"} {
		c.act(e, save)
	}
	if area, ok := last(reports, "page=keys&ev=input&id=area"); !ok || area.Get("v") != "x" {
		e.fail("the last input of Notes has v=%s, want x", area.Get("v"))
	}
	if len(matching(reports, "ev=input&id=area&v=abcx")) > 0 {
		e.fail("Notes got v=abcx, so Meta+A did not select abc")
	}
	submit, ok := last(reports, "ev=submit&id=form")
	if !ok {
		e.fail("no submit of the form after Enter in Line")
	} else if n := len(submit.Get("v")); n != 300 {
		e.fail("the submit has a value of %d characters, want 300", n)
	}
	if !slices.ContainsFunc(matching(reports, "ev=input&id=line"), func(r url.Values) bool { return len(r.Get("v")) == 300 }) {
		e.fail("no input of Line with a value of 300 characters")
	}
	return []string{"Notes ends with v=x after abc, Meta+A, and x", "Enter submitted the form", "Line got 300 characters"}
}

// UC13: a scroll by dy, and a scroll by the ref of the far button.
func rowUC13(e *rowEvidence) []string {
	dy, ok1 := e.calls("uc13-dy")
	ref, ok2 := e.calls("uc13-ref")
	dyLog, ok3 := e.reports("uc13-dy")
	refLog, ok4 := e.reports("uc13-ref")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return nil
	}
	dy.act(e, "scroll")
	first := lastScroll(e, dyLog, "the scroll by dy")
	if first >= 0 && first < 600 {
		e.fail("the scroll by dy 600 ended at scrollY %d, want 600 or more", first)
	}
	ref.item(e, "read", 1, "Far button")
	ref.act(e, "scroll")
	shot, okShot := ref.ok(e, "shot")
	y := lastScroll(e, refLog, "the scroll by ref")
	if okShot && y >= 0 && (y > farTop || farTop >= y+shot.Result.Height) {
		e.fail("the far button at y %d is out of the view from scrollY %d with a height of %d", farTop, y, shot.Result.Height)
	}
	return []string{fmt.Sprintf("dy 600 scrolled the window to %d", first),
		fmt.Sprintf("the ref put the far button (y %d) in the view from scrollY %d, %d px high", farTop, y, shot.Result.Height)}
}

// lastScroll is the scrollY of the last window scroll report, or -1 with a reason.
func lastScroll(e *rowEvidence, reports []url.Values, what string) int {
	scrolls := windowScrolls(reports)
	if len(scrolls) == 0 {
		e.fail("%s gave no scroll event of the window", what)
		return -1
	}
	r := slices.MaxFunc(scrolls, func(a, b url.Values) int { return nOf(a) - nOf(b) })
	v, err := strconv.Atoi(r.Get("v"))
	if err != nil {
		e.fail("%s gave the scroll value %q", what, r.Get("v"))
		return -1
	}
	return v
}

// UC14: select by type-ahead.
func rowUC14(e *rowEvidence) []string {
	c, ok := e.calls("uc14")
	reports, okLog := e.reports("uc14")
	if !ok || !okLog {
		return nil
	}
	c.item(e, "r1", 0, "Fruit")
	c.item(e, "r2", 0, "Fruit")
	for _, s := range []struct{ save, value string }{{"banana", "banana"}, {"blood", "blood-orange"}} {
		if b, ok := c.act(e, s.save); ok && b.Result.Method != "keys" {
			e.fail("select %s gave method %q, want keys (the I8 record)", s.value, b.Result.Method)
		}
		if len(matching(reports, "ev=change&id=fruit&v="+s.value)) == 0 {
			e.fail("no change of fruit to %s", s.value)
		}
	}
	return []string{"change to banana, then to blood-orange", "method keys"}
}

// UC15: a drag of the box to a point, and a drag of the draggable item to the zone.
func rowUC15(e *rowEvidence) []string {
	c, ok := e.calls("uc15")
	reports, okLog := e.reports("uc15")
	if !ok || !okLog {
		return nil
	}
	c.act(e, "box")
	c.act(e, "item")
	if len(matching(reports, "ev=mousedown&id=box&trusted=true")) == 0 {
		e.fail("no trusted mousedown on the box")
	}
	if !slices.ContainsFunc(matching(reports, "ev=mousemove&buttons=1&trusted=true"), func(r url.Values) bool { return at(r, 600, 300) }) {
		e.fail("no trusted mousemove with the button down at the target 600,300")
	}
	if !slices.ContainsFunc(matching(reports, "ev=mouseup&trusted=true"), func(r url.Values) bool { return at(r, 600, 300) }) {
		e.fail("no trusted mouseup at the target 600,300")
	}
	if len(matching(reports, "ev=dragstart&id=item")) == 0 {
		e.fail("no dragstart of the item")
	}
	if len(matching(reports, "ev=drop&id=zone")) == 0 {
		e.fail("no drop on the zone")
	}
	return []string{"the box got the press and the moves to 600,300 and the release there", "the item gave dragstart and a drop on the zone"}
}

// UC19: wait_for text, idle, a short limit, and the ref of a disabled button.
func rowUC19(e *rowEvidence) []string {
	c, ok := e.calls("uc19")
	if !ok {
		return nil
	}
	wait := func(save, met string, low, high int) int {
		b, ok := c.ok(e, save)
		if !ok {
			return -1
		}
		if b.met() != met || b.Result.WaitedMS < low || b.Result.WaitedMS > high {
			e.fail("wait_for %s gave met %s after %d ms, want %s after %d to %d ms", save, b.met(), b.Result.WaitedMS, met, low, high)
		}
		return b.Result.WaitedMS
	}
	text := wait("text", "true", 2500, 4500)
	wait("idle", "true", 0, 20000)
	short := wait("short", "false", 1000, 1500)
	if it, ok := c.item(e, "read2", 0, "Later"); ok && !slices.Contains(it.State, "disabled") {
		e.fail("the Later button has the state %v, want disabled", it.State)
	}
	ref := wait("ref", "true", 1500, 4500)
	return []string{fmt.Sprintf("text met after %d ms", text), "idle met", fmt.Sprintf("the 1000 ms limit gave met false after %d ms", short),
		fmt.Sprintf("the disabled Later met after %d ms", ref)}
}

// UC20: navigate to the href of a plain, a covered, and a target=_blank link.
func rowUC20(e *rowEvidence) []string {
	c, ok := e.calls("uc20")
	log, okLog := e.file("uc20" + PartServer)
	if !ok || !okLog {
		return nil
	}
	for _, n := range []struct{ read, save, via, method string }{
		{"r1", "plain", "plain", "link_click"}, {"r2", "covered", "covered", "direct"}, {"r3", "blank", "nav-blank", "direct"},
	} {
		c.ok(e, n.read)
		if b, ok := c.ok(e, n.save); ok && (b.Result.Method != n.method || !strings.HasSuffix(b.Page.URL, "/m2/nav_target.html?via="+n.via)) {
			e.fail("navigate to the %s link gave method %q on %q, want %s on via=%s", n.save, b.Result.Method, b.Page.URL, n.method, n.via)
		}
		if got := loads(log, "/m2/nav_target.html?via="+n.via); got != 1 {
			e.fail("%d loads of nav_target.html?via=%s, want 1", got, n.via)
		}
	}
	return []string{"plain: link_click", "covered: direct", "target=_blank: direct", "one load of each target"}
}

// UC21Point returns the point of the click of UC21, in the pixels of a screenshot with
// max_width UC21ShotWidth: the centre of Press me in CSS pixels, from the last trusted
// mousemove of the hover of the part uc21-measure, times the scale of that screenshot.
// The screenshot of that part has max_width 2560, so its width is the CSS width of the
// viewport.
func UC21Point(dir string) (string, error) {
	e := &rowEvidence{dir: dir}
	x, y, width := uc21Center(e)
	if len(e.reasons) > 0 {
		return "", fmt.Errorf("%s", strings.Join(e.reasons, "; "))
	}
	s := math.Min(1, float64(UC21ShotWidth)/float64(width))
	return fmt.Sprintf(`{"x":%d,"y":%d}`, int(math.Round(x*s)), int(math.Round(y*s))), nil
}

// uc21Center reads the centre of Press me and the CSS width of the viewport.
func uc21Center(e *rowEvidence) (x, y float64, width int) {
	c, ok := e.calls("uc21-measure")
	reports, okLog := e.reports("uc21-measure")
	if !ok || !okLog {
		return 0, 0, 0
	}
	c.item(e, "read", 0, "Press me")
	c.act(e, "hover")
	full, okFull := c.ok(e, "full")
	move, okMove := last(reports, "ev=mousemove&id=press&trusted=true")
	x, okX := number(move, "x")
	y, okY := number(move, "y")
	switch {
	case !okMove || !okX || !okY:
		e.fail("uc21-measure: no trusted mousemove of press with a point")
	case okFull && full.Result.Width <= 0:
		e.fail("uc21-measure: the screenshot has the width %d", full.Result.Width)
	}
	return x, y, full.Result.Width
}

// UC21: a screenshot within max_width, a click at a point of it, and no screenshot tool
// with screenshots off.
func rowUC21(e *rowEvidence) []string {
	cx, cy, cssWidth := uc21Center(e)
	c, ok1 := e.calls("uc21")
	off, ok2 := e.calls("uc21-off")
	reports, ok3 := e.reports("uc21")
	if !ok1 || !ok2 || !ok3 || len(e.reasons) > 0 {
		return nil
	}
	if names, ok := c.toolNames(e, "tools"); ok && !slices.Contains(names, "screenshot") {
		e.fail("tools/list with --screenshots has no screenshot")
	}
	if names, ok := off.toolNames(e, "tools"); ok && slices.Contains(names, "screenshot") {
		e.fail("tools/list with screenshots off has screenshot")
	}
	shot, ok := c.ok(e, "shot")
	w, h, okImage := c.image(e, "shot")
	if ok && okImage && (w > UC21ShotWidth || w != shot.Result.Width || h != shot.Result.Height) {
		e.fail("the image is %dx%d and the result says %dx%d, want one size at most %d wide", w, h, shot.Result.Width, shot.Result.Height, UC21ShotWidth)
	}
	c.act(e, "click")
	click, ok := last(reports, "ev=click&id=press&trusted=true")
	if !ok {
		e.fail("no trusted click of press at the point")
		return nil
	}
	x, _ := number(click, "x")
	y, _ := number(click, "y")
	// A point in image pixels comes back to CSS pixels within half a pixel of the image.
	if limit := 1 + float64(cssWidth)/UC21ShotWidth; math.Abs(x-cx) > limit || math.Abs(y-cy) > limit {
		e.fail("the click landed at %g,%g, want the centre of Press me at %g,%g", x, y, cx, cy)
	}
	return []string{fmt.Sprintf("an image of %dx%d", w, h), fmt.Sprintf("the point gave a trusted click of press at %g,%g, centre %g,%g", x, y, cx, cy),
		"no screenshot in tools/list with screenshots off"}
}

// UC22: an old ref after a navigation gives stale_ref and no input.
func rowUC22(e *rowEvidence) []string {
	c, ok := e.calls("uc22")
	calls, okAudit := e.audit("uc22" + PartAudit)
	if !ok || !okAudit {
		return nil
	}
	c.item(e, "read", 0, "Press me")
	c.ok(e, "nav")
	if b, ok := c.block(e, "stale"); ok && (b.Code != "stale_ref" || b.Fix != staleFix) {
		e.fail("the act with the old ref gave %s with the fix %q, want stale_ref with %q", answerOf(b.Code), b.Fix, staleFix)
	}
	acts := auditOf(calls, "act", "")
	if len(acts) != 1 {
		e.fail("%d act calls in the audit, want 1", len(acts))
	}
	noInput(e, "uc22", "act", acts)
	return []string{"the old ref gave stale_ref with the fix " + staleFix, "no Input command"}
}

// UC23: a covered button gives covered, names the cover, and gets no click.
func rowUC23(e *rowEvidence) []string {
	c, ok := e.calls("uc23")
	reports, okLog := e.reports("uc23")
	if !ok || !okLog {
		return nil
	}
	c.item(e, "read", 0, "Buy")
	if b, ok := c.block(e, "buy"); ok {
		if b.Code != "covered" || b.Page.Cover == nil || b.Page.Cover.Name != "Cookie banner" || !b.Page.Untrusted {
			e.fail("the click of Buy gave %s with the page %+v, want covered with the cover Cookie banner, untrusted", answerOf(b.Code), b.Page.Cover)
		}
	}
	if got := eventsOf(reports, "mousedown", "mouseup", "click"); len(got) > 0 {
		e.fail("the page got %s", strings.Join(got, ", "))
	}
	return []string{"covered with page.cover.name Cookie banner", "no mouse event in the page"}
}

// UC24: an act on a tab that is not in front, under focus emulation.
func rowUC24(e *rowEvidence) []string {
	c, ok := e.calls("uc24")
	reports, okLog := e.reports("uc24")
	if !ok || !okLog {
		return nil
	}
	tab, ok1 := c.ok(e, "tab")
	other, ok2 := c.ok(e, "other")
	if ok1 && ok2 && tab.TabID == other.TabID {
		e.fail("both tab_open calls gave tab %d", tab.TabID)
	}
	c.item(e, "read", 0, "Press me")
	c.act(e, "press")
	if len(matching(reports, "ev=click&id=press&trusted=true")) == 0 {
		e.fail("no trusted click of press in the tab that is not in front")
	}
	return []string{fmt.Sprintf("tab %d, opened before tab %d, got a trusted click", tab.TabID, other.TabID)}
}

// UC27: the guard on a page and on a frame that are not loopback.
func rowUC27(e *rowEvidence) []string {
	c, ok := e.calls("uc27")
	calls, okAudit := e.audit("uc27" + PartAudit)
	if !ok || !okAudit {
		return nil
	}
	if b, ok := c.ok(e, "exread"); ok && (len(b.items()) == 0 || !b.Page.Untrusted) {
		e.fail("read_page of https://example.com/ gave %d items, untrusted %t, want items", len(b.items()), b.Page.Untrusted)
	}
	if b, ok := c.ok(e, "ffread"); ok && (len(b.items()) == 0 || b.items()[0].Frame == "") {
		e.fail("read_page of frame_foreign.html has no item of the frame first")
	}
	for _, save := range []string{"exact", "ffact"} {
		if b, ok := c.block(e, save); ok && (b.Code != "site_not_allowed" || b.Source != "builtin" || b.Message != guardMessage || b.Fix != guardFix) {
			e.fail("act %s gave %s, source %q, fix %q, want site_not_allowed, builtin, %q", save, answerOf(b.Code), b.Source, b.Fix, guardFix)
		}
	}
	acts := auditOf(calls, "act", "")
	if len(acts) != 2 {
		e.fail("%d act calls in the audit, want 2", len(acts))
	}
	noInput(e, "uc27", "act", acts)
	return []string{"act on https://example.com/ and on its frame gave site_not_allowed, builtin, with the fix", "no Input command", "read_page gave items there"}
}

// UC37: type and select on a node of another kind give bad_args and no input.
func rowUC37(e *rowEvidence) []string {
	c, ok := e.calls("uc37")
	reports, okLog := e.reports("uc37")
	if !ok || !okLog {
		return nil
	}
	c.item(e, "r1", 0, "Press me")
	c.item(e, "r2", 1, "Name")
	for _, s := range []struct {
		save  string
		words []string
	}{{"type", []string{"button", "find"}}, {"select", []string{"textbox"}}} {
		b, ok := c.block(e, s.save)
		if !ok {
			continue
		}
		text := b.Message + " " + b.Fix
		if b.Code != "bad_args" || slices.ContainsFunc(s.words, func(w string) bool { return !strings.Contains(text, w) }) {
			e.fail("act %s gave %s with %q, want bad_args that names %s", s.save, answerOf(b.Code), text, strings.Join(s.words, " and "))
		}
	}
	if got := eventsOf(reports, "keydown", "keyup", "input", "change", "mousedown", "click"); len(got) > 0 {
		e.fail("the page got %s", strings.Join(got, ", "))
	}
	return []string{"type on a button gave bad_args with button and find", "select on a textbox gave bad_args with textbox", "no input in the page"}
}

// UC38: an empty read and a find with no match give empty lists and a hint.
func rowUC38(e *rowEvidence) []string {
	c, ok := e.calls("uc38")
	if !ok {
		return nil
	}
	if b, ok := c.ok(e, "read"); ok && (b.Page.Items == nil || len(b.items()) > 0 || b.Result.Hint != hintNoItems) {
		e.fail("read_page of empty.html gave %d items and the hint %q, want items [] and %q", len(b.items()), b.Result.Hint, hintNoItems)
	}
	if b, ok := c.ok(e, "find"); ok && (b.Page.Matches == nil || len(b.matches()) > 0 || b.Result.Hint != hintNoMatch) {
		e.fail("find zzz gave %d matches and the hint %q, want matches [] and %q", len(b.matches()), b.Result.Hint, hintNoMatch)
	}
	return []string{"items [] with the hint", "matches [] with the hint"}
}

// UC39: navigate to the href of a link of a page that is not loopback uses direct.
func rowUC39(e *rowEvidence) []string {
	c, ok := e.calls("uc39")
	calls, okAudit := e.audit("uc39" + PartAudit)
	if !ok || !okAudit {
		return nil
	}
	c.ok(e, "read")
	href := c.list.args("nav").text("url")
	if b, ok := c.ok(e, "nav"); ok && b.Result.Method != "direct" {
		e.fail("navigate to %s gave method %q, want direct", href, b.Result.Method)
	}
	navs := auditOf(calls, "navigate", "")
	if len(navs) != 1 {
		e.fail("%d navigate calls in the audit, want 1", len(navs))
	}
	noInput(e, "uc39", "navigate", navs)
	return []string{"navigate to " + href + " gave method direct", "no Input command"}
}

// UC42: the panel log shows act click and act type with no typed text.
func rowUC42(e *rowEvidence) []string {
	c, ok := e.calls("uc42")
	ax, okAX := e.file("uc42-panel.ax")
	if !ok || !okAX {
		return nil
	}
	for _, save := range []string{"click", "type"} {
		c.act(e, save)
	}
	c.ok(e, "away")
	rows := bytes.Count(ax, []byte("\n["))
	if bytes.HasPrefix(ax, []byte("[")) {
		rows++
	}
	if rows <= 2 {
		e.fail("uc42-panel.ax has %d rows, a tree with no window", rows)
		return nil
	}
	for _, row := range []string{"act click", "act type"} {
		if !bytes.Contains(ax, []byte(`AXValue="`+row+`"`)) {
			e.fail("no row %s in the panel", row)
		}
	}
	if bytes.Contains(ax, []byte(UC42Text)) {
		e.fail("the window shows the typed text %s", UC42Text)
	}
	return []string{"the panel has the rows act click and act type", "no typed text in the window", "image a1-ready.png"}
}

// UC25: the scripted Go tests of #124 pass.
func rowUC25(e *rowEvidence) []string {
	out, ok := e.file("uc25.txt")
	if !ok {
		return nil
	}
	text := string(out)
	for _, name := range UC25Tests {
		if !strings.Contains(text, "\n--- PASS: "+name+" (") && !strings.HasPrefix(text, "--- PASS: "+name+" (") {
			e.fail("no --- PASS: %s", name)
		}
	}
	if strings.Contains(text, "--- FAIL: ") || !regexp.MustCompile(`(?m)^ok\s`).MatchString(text) {
		e.fail("go test did not pass, see uc25.txt")
	}
	return []string{fmt.Sprintf("%d tests of #124 passed: %s", len(UC25Tests), strings.Join(UC25Tests, ", "))}
}

var toolsizeLine = regexp.MustCompile(`(?m)^(measured|projection) screenshot=(on|off) tools=(\d+) bytes=\d+ tokens=(\d+)( over_budget=(true|false))?$`)

// UC32: make toolsize, with and without the screenshots, under the budget.
func rowUC32(e *rowEvidence) []string {
	out, ok := e.file("uc32.txt")
	if !ok {
		return nil
	}
	seen := map[string]string{}
	for _, m := range toolsizeLine.FindAllStringSubmatch(string(out), -1) {
		key := m[1] + " " + m[2]
		tokens, _ := strconv.Atoi(m[4])
		seen[key] = fmt.Sprintf("%s %s tools %s tokens", key, m[3], m[4])
		if tokens >= toolBudget || m[6] == "true" {
			e.fail("%s is %d tokens, want under %d", key, tokens, toolBudget)
		}
	}
	var facts []string
	for _, key := range []string{"measured off", "measured on", "projection off", "projection on"} {
		if seen[key] == "" {
			e.fail("no line %s in the toolsize output", key)
		}
		facts = append(facts, seen[key])
	}
	if strings.Contains(string(out), "REPORT before M2") {
		e.fail("toolsize reports a list over the budget")
	}
	return facts
}

// t20Accepted are the commands that T20 accepts in the list of any row (spec 17.3, CDP).
var t20Accepted = []string{"Page.enable", "Target.setAutoAttach", "Emulation.setFocusEmulationEnabled"}

// The command rows of spec 17.3, CDP, and of 18.1 for the M1 tools.
var (
	t20Click = []string{"DOM.getBoxModel", "DOM.getNodeForLocation", "DOM.describeNode", "DOM.scrollIntoViewIfNeeded",
		"Page.getLayoutMetrics", "Input.dispatchMouseEvent", "Accessibility.getFullAXTree"}
	t20Rows = map[string][]string{
		"read_page":        {"Accessibility.getFullAXTree"},
		"find":             {"Accessibility.getFullAXTree"},
		"page_text":        {"Accessibility.getFullAXTree"},
		"act click":        t20Click,
		"act double_click": t20Click,
		"act right_click":  t20Click,
		"act hover":        t20Click,
		"act type":         append(slices.Clone(t20Click), "DOM.focus", "Input.dispatchKeyEvent", "Input.insertText"),
		"act key":          append(slices.Clone(t20Click), "DOM.focus", "Input.dispatchKeyEvent", "Input.insertText"),
		"act scroll":       t20Click,
		"act select":       {"DOM.describeNode", "DOM.focus", "Input.dispatchKeyEvent", "Accessibility.getFullAXTree"},
		"act drag":         append(slices.Clone(t20Click), "Input.cancelDragging"),
		"act dialog":       {"Page.handleJavaScriptDialog", "Accessibility.getFullAXTree"},
		"screenshot":       {"Page.getLayoutMetrics", "Page.captureScreenshot"},
		"wait_for":         {"Accessibility.getFullAXTree", "DOM.getBoxModel"},
		"navigate":         append(slices.Clone(t20Click), "Page.navigate", "Page.getNavigationHistory", "Page.navigateToHistoryEntry"),
		"tab_open":         {},
		"tab_close":        {},
		"tab_list":         {},
		"browser_status":   {},
		"browser_launch":   {},
	}
	// T20Client is the client of the T20 list, which runs each tool and action once.
	T20Client = "g1-t20"
	t20Cover  = []string{"read_page", "find", "screenshot", "wait_for", "navigate", "act click", "act double_click",
		"act right_click", "act hover", "act type", "act key", "act scroll", "act select", "act drag", "act dialog"}
)

// rowOf names the row of a call: the tool, and the action of an act.
func rowOf(c auditCall) string {
	if c.Tool == "act" {
		return "act " + c.arg("action")
	}
	return c.Tool
}

// T20Reasons checks the end lines of an audit log against the command rows: each
// command is in the row of its call or accepted, no call sends Runtime.enable, and no
// call sends another .enable than Page.enable.
func T20Reasons(calls []auditCall) []string {
	var reasons []string
	for _, c := range calls {
		if c.End == nil {
			continue
		}
		row := rowOf(c)
		allowed, known := t20Rows[row]
		if !known {
			reasons = append(reasons, fmt.Sprintf("no command row for %s", row))
			continue
		}
		for _, cmd := range c.End.CDP {
			switch {
			case cmd == "Runtime.enable":
				reasons = append(reasons, fmt.Sprintf("%s sent Runtime.enable", row))
			case strings.HasSuffix(cmd, ".enable") && cmd != "Page.enable":
				reasons = append(reasons, fmt.Sprintf("%s sent %s, and only Page stays on", row, cmd))
			case !slices.Contains(allowed, cmd) && !slices.Contains(t20Accepted, cmd):
				reasons = append(reasons, fmt.Sprintf("%s sent %s, which is not in its row", row, cmd))
			}
		}
	}
	return reasons
}

// T20 (UC6): each tool and action once, and each end line of the run in its row.
func rowT20(e *rowEvidence) []string {
	calls, ok := e.audit("t20-run.audit.jsonl")
	if !ok {
		return nil
	}
	e.reasons = append(e.reasons, T20Reasons(calls)...)
	seen := map[string]bool{}
	link := false
	ends := 0
	for _, c := range calls {
		if c.End == nil {
			continue
		}
		ends++
		if c.Client == T20Client {
			seen[rowOf(c)] = true
			link = link || c.Tool == "navigate" && c.End.Method == "link_click"
		}
	}
	for _, row := range t20Cover {
		if !seen[row] {
			e.fail("the client %s has no end line of %s", T20Client, row)
		}
	}
	if !link {
		e.fail("the client %s has no navigate with method link_click", T20Client)
	}
	return []string{fmt.Sprintf("%d end lines, each command in its row, no Runtime.enable and no other .enable than Page", ends),
		fmt.Sprintf("%s ran each of %d tools and actions, and a link_click", T20Client, len(t20Cover))}
}

// The keys of a result block outside its page, and the keys of the result of each
// M2.1 tool (schema/messages.schema.json, fields_*), and the keys of a page.
var (
	uc31Success = []string{"events", "browser", "tab_id", "page", "result"}
	uc31Failure = []string{"events", "code", "message", "fix", "source", "page", "browser"}
	uc31Results = map[string][]string{
		"read_page":  {"generation", "more_cursor", "canvas", "hint"},
		"find":       {"generation", "hint"},
		"act":        {"ok", "page_changed", "generation", "more_cursor", "method", "new_tab", "dialog"},
		"screenshot": {"width", "height"},
		"wait_for":   {"met", "waited_ms", "generation"},
		"navigate":   {"status", "method"},
	}
	uc31Page    = []string{"untrusted", "url", "title", "skipped_editable", "text", "items", "matches", "cover", "dialog"}
	uc31Hints   = []string{hintNoItems, hintNoMatch, hintCanvasOff, hintCanvasOn}
	uc31Methods = []string{"fallback", "keys", "script", "direct", "history", "link_click"}
)

// UC31: each page string of the results of the G1 rows is in page.
func rowUC31(e *rowEvidence) []string {
	names, err := filepath.Glob(filepath.Join(e.dir, "*"+PartOut))
	if err != nil || len(names) == 0 {
		e.fail("no probe output in the folder")
		return nil
	}
	sort.Strings(names)
	blocks := 0
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			e.fail("cannot read %s", filepath.Base(name))
			continue
		}
		for line := range bytes.Lines(data) {
			var l struct {
				Step   int     `json:"step"`
				Kind   string  `json:"kind"`
				Name   string  `json:"name"`
				Status string  `json:"status"`
				Text   *string `json:"text"`
			}
			if json.Unmarshal(line, &l) != nil || l.Kind != "call" || l.Status != "result" || l.Text == nil {
				continue
			}
			var block map[string]json.RawMessage
			if json.Unmarshal([]byte(*l.Text), &block) != nil {
				continue
			}
			blocks++
			for _, why := range uc31Reasons(l.Name, block) {
				e.fail("%s step %d (%s): %s", filepath.Base(name), l.Step, l.Name, why)
			}
		}
	}
	return []string{fmt.Sprintf("%d result blocks of %d probe outputs: each page string in page, only tool fields outside", blocks, len(names))}
}

// uc31Reasons checks one result block of a tool.
func uc31Reasons(tool string, block map[string]json.RawMessage) []string {
	var reasons []string
	keys := uc31Success
	if _, failure := block["code"]; failure {
		keys = uc31Failure
	}
	for key := range block {
		if !slices.Contains(keys, key) {
			reasons = append(reasons, "the key "+key+" is outside page")
		}
	}
	if raw, ok := block["page"]; ok {
		var page map[string]json.RawMessage
		if json.Unmarshal(raw, &page) != nil || string(page["untrusted"]) != "true" {
			reasons = append(reasons, "a page with no untrusted: true")
		}
		for key := range page {
			if !slices.Contains(uc31Page, key) {
				reasons = append(reasons, "the page has the key "+key)
			}
		}
	}
	allowed, checked := uc31Results[tool]
	var result map[string]json.RawMessage
	if !checked || json.Unmarshal(block["result"], &result) != nil {
		return reasons
	}
	for key, raw := range result {
		var text string
		switch {
		case !slices.Contains(allowed, key):
			reasons = append(reasons, "the result has the key "+key)
		case key == "hint" && (json.Unmarshal(raw, &text) != nil || !slices.Contains(uc31Hints, text)):
			reasons = append(reasons, "the hint is not a tool text")
		case key == "method" && (json.Unmarshal(raw, &text) != nil || !slices.Contains(uc31Methods, text)):
			reasons = append(reasons, "the method is not a tool word")
		}
	}
	return reasons
}

// T10 (UC4): each call of the run has a start and an end line, and the password type is
// masked.
func rowT10(e *rowEvidence) []string {
	calls, ok := e.audit("t10-run.audit.jsonl")
	if !ok {
		return nil
	}
	var open []string
	for _, c := range calls {
		if c.End == nil {
			open = append(open, c.Tool+" "+c.ID)
		}
	}
	if len(open) > 0 {
		e.fail("start lines with no end line: %s", strings.Join(open, ", "))
	}
	secrets := 0
	for _, c := range auditOf(calls, "act", "type") {
		if t := c.arg("text"); t != "***" {
			e.fail("the start line of act type %s has the text %q, want ***", c.ID, t)
		}
		if c.End != nil && c.End.Code == "use_type_secret" {
			secrets++
			if !c.End.Masked {
				e.fail("the end line of the password type %s has masked: false", c.ID)
			}
		}
	}
	if secrets == 0 {
		e.fail("no act type with use_type_secret: the run typed into no password field")
	}
	return []string{count(len(calls), "call", "calls") + ", each with a start and an end line",
		count(secrets, "password type", "password types") + " with masked: true and text ***"}
}

// === G2 rows ===

// readStamps reads the lines "before <ms>" and "after <ms>" of uc36.stamps.
func readStamps(e *rowEvidence) (before, after int64, ok bool) {
	data, ok := e.file("uc36.stamps")
	if !ok {
		return 0, 0, false
	}
	stamps := map[string]int64{}
	for line := range strings.Lines(string(data)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.ParseInt(value, 10, 64); err == nil {
			stamps[key] = n
		}
	}
	before, okB := stamps["before"]
	after, okA := stamps["after"]
	if !okB || !okA || after < before {
		e.fail("uc36.stamps has no times before and after the close")
		return 0, 0, false
	}
	return before, after, true
}

// UC36: a tab closed during wait_for ends the call with unknown_tab at once.
func rowUC36(e *rowEvidence) []string {
	c, ok := e.calls("uc36")
	calls, okAudit := e.audit("uc36" + PartAudit)
	before, after, okStamps := readStamps(e)
	if !ok || !okAudit || !okStamps {
		return nil
	}
	if b, ok := c.block(e, "wait"); ok && b.Code != "unknown_tab" {
		e.fail("wait_for during the close gave %s, met %s after %d ms, want unknown_tab", answerOf(b.Code), b.met(), b.Result.WaitedMS)
	}
	waits := auditOf(calls, "wait_for", "")
	if len(waits) != 1 || waits[0].End == nil {
		e.fail("%d wait_for calls with an end line in the audit, want 1", len(waits))
		return nil
	}
	end := int64(math.Round(waits[0].End.TS * 1000))
	switch {
	case end < before:
		e.fail("wait_for ended %d ms before the press of the close, want less than 2000 ms after it", before-end)
	case end > after+2000:
		e.fail("wait_for ended %d ms after the press of the close, want less than 2000 ms after it", end-after)
	}
	return []string{fmt.Sprintf("wait_for ended with unknown_tab %d ms after the start of the press of %s, which took %d ms", end-before, "Close group", after-before)}
}

// UC40: with the shortcut taken by keystub, the panel shows the A2 warning.
func rowUC40(e *rowEvidence) []string {
	ax, ok := e.file("uc40-panel.ax")
	if !ok {
		return nil
	}
	for _, want := range []string{noKeyText, noKeyLine} {
		if !bytes.Contains(ax, []byte(want)) {
			e.fail("the panel has no %q", want)
		}
	}
	return []string{"the panel shows " + noKeyLine + " and the warning that names chrome://extensions/shortcuts", "image a2-warning.png"}
}

// T10-kill (UC4): a daemon killed during wait_for leaves a start line with no end line.
func rowT10Kill(e *rowEvidence) []string {
	calls, ok := e.audit("t10-kill" + PartAudit)
	out, okOut := e.file("t10-kill" + PartOut)
	if !ok || !okOut {
		return nil
	}
	waits := auditOf(calls, "wait_for", "")
	switch {
	case len(waits) != 1:
		e.fail("%d wait_for start lines in the audit, want 1", len(waits))
	case waits[0].End != nil:
		e.fail("the killed wait_for has an end line with %s", waits[0].End.Code)
	}
	if end := readProbeOut(out).end; end == nil || end.Signal != "killed" {
		e.fail("the probe did not kill the daemon")
	}
	return []string{"the wait_for of the killed daemon has a start line and no end line"}
}
