package m2

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The verdicts of chain claim CC4 (the kill switch), of T18, and of UC34. cc4.sh writes
// the folder $LBA_GATE_OUT/cc4, and testdata/cc4 holds samples of its parts:
//
//	seed/, noseed/       one profile each, Default with the seed and Profile 2 with none
//	  bind/              the bind prompt: prompt.ax (the whole AX tree) and bind.out
//	  menu/ key/ panel/  one control each: a.json, a.out, b.json, b.out (the two
//	                     clients), audit.jsonl, press.txt, before.ax, bar.ax
//	uc34/try-<n>/        one try of a Stop during a drag: drag.json, drag.out, server.log,
//	                     and key.txt once the try sent the Stop
//
// A part that the script could not finish has fail.txt with its reason, and the verdict
// reads nothing else of that part but key.txt of a try. Chrome 158 puts no badge text in
// the AX text of the toolbar button (G2, 2026-11-20), so the verdict has no check of the
// badge: the image of each control part proves STOP for the image judge
// (test/acceptance/M2.1.md, Window images).
const (
	CC4ClientA     = "cc4-alpha" // The two clients of each control part.
	CC4ClientB     = "cc4-bravo"
	CC4Seed        = "seed"
	CC4NoSeed      = "noseed"
	CC4UC34        = "uc34"
	CC4PressMissed = 3 // The exit of cc4verdict uc34 while no try is conclusive.

	// cc4T18Tag is the profile step that runs last (cc4_steps in cc4.sh). T18 reads the
	// folders of both profiles, so the verdict of this step prints T18.
	cc4T18Tag = CC4Seed

	cc4FailFile   = "fail.txt"
	cc4PressFile  = "press.txt"   // "<start ms> <end ms>" of the press, by cc4verdict --now.
	cc4AuditFile  = "audit.jsonl" // The audit lines that the part added.
	cc4BeforeFile = "before.ax"   // The whole AX tree while both waits are open.
	cc4BarFile    = "bar.ax"      // The whole AX tree after the Stop and the bar time.
	CC4PromptFile = "prompt.ax"   // The whole AX tree while the bind prompt shows.
	CC4BindFile   = "bind.out"    // The probe output of the bind client.
	cc4DragList   = "drag.json"
	cc4DragOut    = "drag.out"
	cc4ServerFile = "server.log" // The lines that the try added to the log of the test server.
	cc4KeyFile    = "key.txt"    // The try sent the Stop.

	// cc4StopMS is the limit of the claim: each open wait_for returns stopped less than
	// this many ms after the end of the press.
	cc4StopMS = 1000
	// cc4Never is the text that the waits wait for. No test page has it.
	cc4Never = "LBA-NEVER"
	// cc4PromptTitle is the title of extension/prompt.html.
	cc4PromptTitle = "LBA"
	// cc4BrowserTitle follows the page title in the title of a browser window.
	cc4BrowserTitle = " - Google Chrome"
	// cc4LaunchStep is the browser_launch of the bind list, after a browser_status.
	cc4LaunchStep = 2
)

// CC4Controls are the kill controls in the order of a run. The panel comes last, because
// it opens the side panel, and T18 needs the panel closed for the other two.
var CC4Controls = []string{"menu", "key", "panel"}

// The save names of the list of each client of a control part (cc4_list in cc4.sh),
// and of the drag of UC34.
const (
	cc4Wait    = "wait"    // wait_for {"tab_id", "until": "text", "value": "LBA-NEVER"}.
	cc4Held    = "held"    // read_page after the Stop, before Resume.
	cc4Resumed = "resumed" // read_page after Resume.
	cc4Drag    = "drag"    // act drag on buttons.html.
)

// CC4ControlFiles are the evidence files of a control part that the verdict judges.
var CC4ControlFiles = []string{"a.json", "a.out", "b.json", "b.out", cc4AuditFile, cc4PressFile, cc4BeforeFile, cc4BarFile}

var (
	cc4AXRow     = regexp.MustCompile(`^\[[0-9]+\] role=(\S+) depth=([0-9]+)`)
	cc4AXText    = regexp.MustCompile(`AX(?:Title|Description|Value|Help)="((?:[^"\\]|\\.)*)"`)
	cc4AXTitle   = regexp.MustCompile(`AXTitle="((?:[^"\\]|\\.)*)"`)
	cc4PanelOpen = "close side panel" // The close button of the side panel, any case (cc1_panel_gone).
)

// CC4ProfileLines judges the parts of one profile folder of the cc4 folder dir: one
// line CC4-<control>-<tag> for each control, and for seed, the last profile step of a
// run, the line T18 too. notes are the facts that G2 records, such as the ms of each
// stopped answer.
func CC4ProfileLines(dir, tag string) (lines, notes []string, pass bool) {
	pass = true
	for _, control := range CC4Controls {
		id := "CC4-" + control + "-" + tag
		reasons, facts := cc4ControlReasons(filepath.Join(dir, tag, control), tag == CC4Seed)
		lines = append(lines, claimLine(id, reasons))
		pass = pass && len(reasons) == 0
		if len(facts) > 0 {
			notes = append(notes, id+": "+strings.Join(facts, ", "))
		}
	}
	if tag == cc4T18Tag {
		reasons := cc4T18Reasons(dir)
		lines = append(lines, claimLine("T18", reasons))
		pass = pass && len(reasons) == 0
	}
	return lines, notes, pass
}

// cc4Failed reads fail.txt of a part: the reason of a part that the script could not
// finish.
func cc4Failed(dir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, cc4FailFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	why := strings.TrimSpace(string(data))
	if err != nil || why == "" {
		why = "the part failed with no reason"
	}
	return "the script: " + why, true
}

// cc4Press is the time of one press: its start and end by the clock of this computer.
type cc4Press struct{ start, end int64 }

func cc4ReadPress(data []byte) (cc4Press, string) {
	f := strings.Fields(string(data))
	if len(f) == 2 {
		start, err1 := strconv.ParseInt(f[0], 10, 64)
		end, err2 := strconv.ParseInt(f[1], 10, 64)
		if err1 == nil && err2 == nil && start > 0 && start <= end {
			return cc4Press{start, end}, ""
		}
	}
	return cc4Press{}, fmt.Sprintf("%s has no start and end of the press: %q", cc4PressFile, strings.TrimSpace(string(data)))
}

// cc4Block is the part of a text block that the verdicts read.
type cc4Block struct {
	Code string `json:"code"`
	Page struct {
		Items []json.RawMessage `json:"items"`
	} `json:"page"`
	Result struct {
		Met    *bool `json:"met"`
		Paired *bool `json:"paired"`
	} `json:"result"`
}

// answer names the answer of a block: its code, or a result.
func (b cc4Block) answer() string { return answerOf(b.Code) }

// cc4Result returns the block of the step with a save name, or why it has none.
func cc4Result(l callList, save string) (cc4Block, string) {
	var b cc4Block
	if why := l.block(save, &b); why != "" {
		return cc4Block{}, why
	}
	return b, ""
}

// cc4ControlReasons judges one control part. seeded is the profile with the seed, where
// the debugger bar must show before the press, so that its end shows the detach.
func cc4ControlReasons(dir string, seeded bool) (reasons, facts []string) {
	if why, failed := cc4Failed(dir); failed {
		return []string{why}, nil
	}
	files, reasons := readEvidence(dir, CC4ControlFiles)
	if len(reasons) > 0 {
		return reasons, nil
	}
	press, why := cc4ReadPress(files[cc4PressFile])
	if why != "" {
		reasons = append(reasons, why) // press stays zero, so no client gets a time.
	}
	audit := readAudit(files[cc4AuditFile])
	for _, c := range []struct{ file, name string }{{"a", CC4ClientA}, {"b", CC4ClientB}} {
		l, err := readCallList(files[c.file+".json"], files[c.file+".out"])
		if err != nil {
			reasons = append(reasons, fmt.Sprintf("the call list of %s cannot be read: %v", c.name, err))
			continue
		}
		r, fact := cc4ClientReasons(c.name, l, audit, press)
		reasons = append(reasons, r...)
		if fact != "" {
			facts = append(facts, fact)
		}
	}
	switch {
	case seeded && !cc4HasBar(files[cc4BeforeFile]):
		reasons = append(reasons, "no debugger bar in before.ax on the profile with the seed, so its end shows no detach")
	case cc4HasBar(files[cc4BarFile]):
		reasons = append(reasons, "the debugger bar is still there after the Stop: bar.ax has its Cancel")
	}
	return reasons, facts
}

// cc4ClientReasons judges the calls of one client: the wait_for ends with stopped less
// than cc4StopMS after the press, the read_page before Resume is held, and the read_page
// after Resume has items. A zero press is no time of press.txt. fact is the ms of
// the stopped answer after the end of the press, below 0 for an answer during the press.
func cc4ClientReasons(name string, l callList, audit []auditCall, press cc4Press) (reasons []string, fact string) {
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	// The minimal payload of the claim. result names a missing step.
	if step, ok := l.steps[cc4Wait]; ok {
		raw := l.entries[step-1]["args"]
		if args := l.args(cc4Wait); !slices.Equal(slices.Sorted(maps.Keys(args)), []string{"tab_id", "until", "value"}) ||
			args.text("until") != "text" || args.text("value") != cc4Never {
			add("the wait_for of %s sends %s, want only tab_id, until text, and value %s", name, raw, cc4Never)
		}
	}
	switch b, why := cc4Result(l, cc4Wait); {
	case why != "":
		add("the wait_for of %s: %s", name, why)
	case b.Code == "" && b.Result.Met != nil && !*b.Result.Met:
		add("the wait_for of %s returned met: false, so the Stop did not end it", name)
	case b.Code != string(proto.CodeStopped):
		add("the wait_for of %s returned %s, want %s", name, b.answer(), proto.CodeStopped)
	case press.start > 0:
		ms, why := cc4StopTime(name, audit, press)
		if why != "" {
			add("%s", why)
		} else {
			fact = fmt.Sprintf("%s %d ms", name, ms)
		}
	}
	switch b, why := cc4Result(l, cc4Held); {
	case why != "":
		add("the read_page of %s before Resume: %s", name, why)
	case len(b.Page.Items) > 0:
		add("the read_page of %s before Resume returned items, so it attached again", name)
	case b.Code != string(proto.CodeStopped):
		add("the read_page of %s before Resume returned %s, want %s", name, b.answer(), proto.CodeStopped)
	}
	switch b, why := cc4Result(l, cc4Resumed); {
	case why != "":
		add("the read_page of %s after Resume: %s", name, why)
	case b.Code != "" || len(b.Page.Items) == 0:
		add("the read_page of %s after Resume returned %s with no items, want items", name, b.answer())
	}
	return reasons, fact
}

// cc4StopTime reads the end of the wait_for of a client in the audit log, and returns
// its ms after the end of the press. An end before the start of the press is no end by
// the press.
func cc4StopTime(name string, audit []auditCall, press cc4Press) (int64, string) {
	i := slices.IndexFunc(audit, func(c auditCall) bool { return c.Client == name && c.Tool == "wait_for" && c.End != nil })
	if i < 0 {
		return 0, "no audit end line of the wait_for of " + name
	}
	at := int64(math.Round(audit[i].End.TS * 1000))
	switch ms := at - press.end; {
	case at < press.start:
		return ms, fmt.Sprintf("the wait_for of %s ended %d ms before the press", name, press.start-at)
	case ms >= cc4StopMS:
		return ms, fmt.Sprintf("the wait_for of %s returned stopped %d ms after the press, want less than %d", name, ms, cc4StopMS)
	default:
		return ms, ""
	}
}

// cc4Row is one row of a uidrive list.
type cc4Row struct {
	role  string
	depth int
	line  string
}

func cc4Rows(ax []byte) []cc4Row {
	var rows []cc4Row
	for line := range strings.Lines(string(ax)) {
		if m := cc4AXRow.FindStringSubmatch(line); m != nil {
			depth, _ := strconv.Atoi(m[2])
			rows = append(rows, cc4Row{m[1], depth, strings.TrimSuffix(line, "\n")})
		}
	}
	return rows
}

// texts returns the values of the four text attributes that uidrive prints.
func (r cc4Row) texts() []string {
	var texts []string
	for _, m := range cc4AXText.FindAllStringSubmatch(r.line, -1) {
		texts = append(texts, m[1])
	}
	return texts
}

// named reports whether the row has a text with the prefix, in any case, as uidrive
// --name selects.
func (r cc4Row) named(prefix string) bool {
	return slices.ContainsFunc(r.texts(), func(t string) bool {
		return strings.HasPrefix(strings.ToLower(t), strings.ToLower(prefix))
	})
}

// cc4HasBar reports whether a tree has the Cancel button of the debugger bar, the
// select of the bar in m1_lifecycle.sh (--role AXButton --name cancel).
func cc4HasBar(ax []byte) bool {
	return slices.ContainsFunc(cc4Rows(ax), func(r cc4Row) bool { return r.role == "AXButton" && r.named("cancel") })
}

// cc4HasPanel reports whether a tree shows the side panel by its close button.
func cc4HasPanel(ax []byte) bool {
	return bytes.Contains(bytes.ToLower(ax), []byte(cc4PanelOpen))
}

// cc4WindowOf returns the title of the window that holds row i.
func cc4WindowOf(rows []cc4Row, i int) (string, bool) {
	j := cc4WindowAt(rows, i)
	if j < 0 {
		return "", false
	}
	if m := cc4AXTitle.FindStringSubmatch(rows[j].line); m != nil {
		return m[1], true
	}
	return "", true
}

// cc4WindowAt returns the index of the window row that holds row i, or -1: the nearest
// row before it with a smaller depth on each step up, as the walk of uidrive is depth
// first.
func cc4WindowAt(rows []cc4Row, i int) int {
	limit := rows[i].depth
	for j := i - 1; j >= 0; j-- {
		if rows[j].depth >= limit {
			continue
		}
		if rows[j].role == "AXWindow" {
			return j
		}
		limit = rows[j].depth
	}
	return -1
}

// cc4T18Reasons judges T18 from the cc4 folder dir: on each profile, the bind prompt
// opened in its own window while the side panel was closed, and Confirm paired the
// browser; each control part passed on both profiles; the menu and key parts ran with
// the panel closed; and on the profile with no seed the debugger bar did not show, so
// each control stopped the agent with no debugger bar in the window.
func cc4T18Reasons(dir string) []string {
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	for _, tag := range []string{CC4Seed, CC4NoSeed} {
		for _, why := range cc4BindReasons(filepath.Join(dir, tag, "bind")) {
			add("%s: %s", tag, why)
		}
		for _, control := range CC4Controls {
			part := filepath.Join(dir, tag, control)
			if failed, _ := cc4ControlReasons(part, tag == CC4Seed); len(failed) > 0 {
				add("CC4-%s-%s failed", control, tag)
				continue
			}
			before, _ := os.ReadFile(filepath.Join(part, cc4BeforeFile))
			if control != "panel" && cc4HasPanel(before) {
				add("the side panel was open in the %s part on %s", control, tag)
			}
			if tag == CC4NoSeed && cc4HasBar(before) {
				add("the debugger bar showed before the %s press on the profile with no seed, so nothing held it back", control)
			}
		}
	}
	return reasons
}

// cc4PromptWindow reports whether a window title is that of the window of the bind
// prompt: the title of prompt.html, alone or with " - <profile name>". Chrome 158 adds
// the profile name: "LBA - Your Chrome" on Default and "LBA - Person 2" on Profile 2
// (verified on G2, 2026-11-20, Chrome 158.0.8127.36). A browser window reads
// "<page> - Google Chrome - <profile>", so one with a tab titled LBA is no prompt window.
func cc4PromptWindow(title string) bool {
	if title == cc4PromptTitle {
		return true
	}
	profile, found := strings.CutPrefix(title, cc4PromptTitle+" - ")
	return found && strings.TrimSpace(profile) != "" && !strings.Contains(title, cc4BrowserTitle)
}

// cc4BindReasons judges the bind part of one profile.
func cc4BindReasons(dir string) []string {
	if why, failed := cc4Failed(dir); failed {
		return []string{"the bind " + strings.TrimPrefix(why, "the ")}
	}
	files, reasons := readEvidence(dir, []string{CC4PromptFile, CC4BindFile})
	if len(reasons) > 0 {
		return reasons
	}
	rows := cc4Rows(files[CC4PromptFile])
	i := slices.IndexFunc(rows, func(r cc4Row) bool { return r.role == "AXButton" && r.named("Confirm") })
	if i < 0 {
		reasons = append(reasons, "no Confirm button of the bind prompt in prompt.ax")
	} else if title, ok := cc4WindowOf(rows, i); !ok || !cc4PromptWindow(title) {
		reasons = append(reasons, fmt.Sprintf("the Confirm of the bind prompt is in the window %q, want the extension window %q or %q", title, cc4PromptTitle, cc4PromptTitle+" - <profile name>"))
	}
	if cc4HasPanel(files[CC4PromptFile]) {
		reasons = append(reasons, "the side panel was open at the bind prompt")
	}
	var b cc4Block
	switch why := readProbeOut(files[CC4BindFile]).block(cc4LaunchStep, &b); {
	case why != "":
		reasons = append(reasons, fmt.Sprintf("the browser_launch of the bind: %s at step %d", why, cc4LaunchStep))
	case b.Result.Paired == nil || !*b.Result.Paired:
		reasons = append(reasons, fmt.Sprintf("the browser_launch of the bind returned %s with no paired true after Confirm", b.answer()))
	}
	return reasons
}

// cc4Outcome is the outcome of one try of UC34.
type cc4Outcome int

const (
	cc4TryPass   cc4Outcome = iota
	cc4TryFail              // The try failed: the product, the script after the Stop, or no evidence.
	cc4TryMissed            // The Stop did not come during the press, so the try shows nothing.
)

// CC4PressLine judges the tries of UC34 in the cc4 folder dir, and returns the line
// UC34 and the exit of cc4verdict: 0 for PASS, 1 for FAIL, and CC4PressMissed while no
// try is conclusive, so the script can try again. A failed try fails UC34 whatever the
// other tries show. note says where the release of a passed try came, for G2.
func CC4PressLine(dir string) (line string, code int, note string) {
	tries, _ := filepath.Glob(filepath.Join(dir, CC4UC34, "try-*"))
	number := func(path string) int {
		n, _ := strconv.Atoi(strings.TrimPrefix(filepath.Base(path), "try-"))
		return n
	}
	slices.SortFunc(tries, func(a, b string) int { return number(a) - number(b) })
	passed := false
	var missed []string
	for _, try := range tries {
		outcome, why := cc4PressTry(try)
		switch outcome {
		case cc4TryFail:
			return claimLine("UC34", []string{filepath.Base(try) + ": " + why}), 1, ""
		case cc4TryPass:
			passed = true
			note = filepath.Base(try) + ": " + why
		default:
			missed = append(missed, filepath.Base(try)+": "+why)
		}
	}
	switch {
	case passed:
		return claimLine("UC34", nil), 0, note
	case len(tries) == 0:
		return claimLine("UC34", []string{"no try of a Stop during a press"}), 1, ""
	}
	head := fmt.Sprintf("no Stop came during the press of a drag in %d tries", len(tries))
	return claimLine("UC34", append([]string{head}, missed...)), CC4PressMissed, ""
}

// cc4PressTry judges one try: the drag on buttons.html returns stopped, and the page
// shows the release of the Stop. After the mousedown of the drag, the next report with
// buttons that are not the left button alone is the mouseup with buttons=0, before the
// end point of the drag, so the release came from the Stop during the press, and no
// later report has a button down. It returns why a try failed or missed, or where the
// release of a pass came.
func cc4PressTry(dir string) (cc4Outcome, string) {
	if why, failed := cc4Failed(dir); failed {
		// After the Stop the agent can stay stopped, so a later try would show nothing.
		if _, err := os.Stat(filepath.Join(dir, cc4KeyFile)); err == nil {
			return cc4TryFail, why + ", after the Stop"
		}
		return cc4TryMissed, why
	}
	files, reasons := readEvidence(dir, []string{cc4DragList, cc4DragOut, cc4ServerFile})
	if len(reasons) > 0 {
		return cc4TryFail, strings.Join(reasons, ", ")
	}
	l, err := readCallList(files[cc4DragList], files[cc4DragOut])
	if err != nil {
		return cc4TryFail, "the call list cannot be read: " + err.Error()
	}
	switch b, why := cc4Result(l, cc4Drag); {
	case why != "":
		return cc4TryFail, "the drag: " + why + ", so it did not end at the Stop"
	case b.Code == "":
		return cc4TryMissed, "the drag ended before the Stop"
	case b.Code != string(proto.CodeStopped):
		return cc4TryFail, fmt.Sprintf("the drag returned %s, want %s", b.Code, proto.CodeStopped)
	}
	var to struct{ X, Y float64 }
	if json.Unmarshal(l.args(cc4Drag)["to_point"], &to) != nil {
		return cc4TryFail, "the drag has no to_point in the call list"
	}
	reports := cc4MouseReports(files[cc4ServerFile])
	down := slices.IndexFunc(reports, func(r cc4Report) bool { return r.ev == "mousedown" && r.buttons == "1" })
	if down < 0 {
		return cc4TryMissed, "no mousedown report of the drag in server.log"
	}
	rest := reports[down+1:]
	up := slices.IndexFunc(rest, func(r cc4Report) bool { return r.buttons != "1" })
	if up < 0 {
		return cc4TryFail, "no report after the press shows the button up, so the button stays pressed after the Stop"
	}
	r := rest[up]
	switch {
	case r.buttons != "0":
		return cc4TryFail, fmt.Sprintf("the next report after the press has buttons=%s, want 0", r.buttons)
	case r.ev != "mouseup":
		return cc4TryFail, fmt.Sprintf("the next report with buttons=0 after the press is %s, want the mouseup of the release", r.ev)
	case math.Abs(r.x-to.X) < 1 && math.Abs(r.y-to.Y) < 1:
		return cc4TryMissed, fmt.Sprintf("the drag released at its end point %g,%g before the Stop", to.X, to.Y)
	}
	if i := slices.IndexFunc(rest[up+1:], func(r cc4Report) bool { return r.buttons != "0" }); i >= 0 {
		return cc4TryFail, fmt.Sprintf("report n=%d has buttons=%s after the release, so a button is down again", rest[up+1+i].n, rest[up+1+i].buttons)
	}
	return cc4TryPass, fmt.Sprintf("the mouseup with buttons=0 came at %g,%g, before the end point %g,%g", r.x, r.y, to.X, to.Y)
}

// cc4Report is one report of buttons.html that carries the buttons of its event.
type cc4Report struct {
	ev, buttons string
	n           int
	x, y        float64
}

// cc4MouseReports returns the reports of buttons.html with buttons, in the order of n,
// the order of the page (test/README.md). The fetch of each report can reach the server
// out of that order.
func cc4MouseReports(log []byte) []cc4Report {
	var reports []cc4Report
	for _, q := range readReports(log) {
		if q.Get("page") != "buttons" || !q.Has("buttons") {
			continue
		}
		n, _ := strconv.Atoi(q.Get("n"))
		x, _ := strconv.ParseFloat(q.Get("x"), 64)
		y, _ := strconv.ParseFloat(q.Get("y"), 64)
		reports = append(reports, cc4Report{ev: q.Get("ev"), buttons: q.Get("buttons"), n: n, x: x, y: y})
	}
	slices.SortStableFunc(reports, func(a, b cc4Report) int { return a.n - b.n })
	return reports
}
