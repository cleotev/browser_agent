package m2

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The parser tests of the CC4, T18, and UC34 verdicts. testdata/cc4 has one PASS
// sample and three FAIL samples of a control part (the broken cases of the claim), the
// bind part of T18, and three tries of UC34. Each row changes one part of a PASS
// sample, so each check can fail on its own.

// cc4Copy copies the sample folder testdata/cc4/<sample> to dir, in place of what dir
// holds.
func cc4Copy(t *testing.T, sample, dir string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "cc4", sample))); err != nil {
		t.Fatal(err)
	}
}

// cc4Edit replaces old with new in one file of dir. An empty old sets the whole file,
// and a nil new removes it.
func cc4Edit(t *testing.T, dir, file, old string, new *string) {
	t.Helper()
	path := filepath.Join(dir, file)
	if new == nil {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return
	}
	text := *new
	if old != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte(old)) {
			t.Fatalf("%s has no %q", file, old)
		}
		text = strings.ReplaceAll(string(data), old, *new)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The blocks and rows that the rows put in place.
const (
	cc4Items    = `{"events":[],"tab_id":13,"page":{"untrusted":true,"url":"http://127.0.0.1:43210/m2/buttons.html","title":"LBA buttons","items":[{"ref":"e1","role":"button","name":"Hold me"}]},"result":{"generation":1}}`
	cc4NoItems  = `{"events":[],"tab_id":13,"page":{"untrusted":true,"url":"http://127.0.0.1:43210/m2/buttons.html","title":"LBA buttons","items":[]},"result":{"generation":1}}`
	cc4MetTrue  = `{"events":[],"tab_id":13,"page":{"untrusted":true},"result":{"met":true,"waited_ms":300,"generation":1}}`
	cc4StopBlk  = `{"events":[],"code":"stopped","message":"The user stopped the agent.","source":"builtin"}`
	cc4Timeout  = `{"events":[],"code":"timeout","message":"...","source":"builtin"}`
	cc4CancelAX = `[6] role=AXButton depth=9 AXTitle="Cancel" frame=1178,153,60,24`
	cc4PanelAX  = "[9] role=AXButton depth=8 AXDescription=\"Close Side Panel\"\n"
	cc4BEnd     = `"ts":1794909610.54,"id":"C0000000000000000000000006"`
)

func TestCC4ControlSamples(t *testing.T) {
	for _, c := range []struct{ sample, want string }{
		{"pass", ""},
		{"met-false", "the wait_for of cc4-bravo returned met: false"},
		{"attached", "the read_page of cc4-alpha before Resume returned items"},
		{"late-stop", "the wait_for of cc4-bravo returned stopped 1400 ms after the press, want less than 1000"},
	} {
		t.Run(c.sample, func(t *testing.T) {
			reasons, facts := cc4ControlReasons(filepath.Join("testdata", "cc4", "control", c.sample), true)
			wantOneReason(t, reasons, c.want)
			if c.want == "" && strings.Join(facts, ", ") != "cc4-alpha 162 ms, cc4-bravo 190 ms" {
				t.Errorf("facts %q", facts)
			}
		})
	}
}

func TestCC4ControlReasons(t *testing.T) {
	for _, c := range []struct {
		name      string
		file, old string
		new       *string
		step      int    // Else the line of this step of b.out becomes line.
		line      string // An empty line drops the step.
		noSeed    bool
		want      string // In the one reason. Empty is a PASS.
	}{
		// The time of the stopped answer, by the audit end line and press.txt.
		{name: "stop at 999 ms", file: cc4AuditFile, old: cc4BEnd, new: new(strings.Replace(cc4BEnd, "10.54", "11.349", 1))},
		{name: "stop at 1000 ms", file: cc4AuditFile, old: cc4BEnd, new: new(strings.Replace(cc4BEnd, "10.54", "11.35", 1)),
			want: "returned stopped 1000 ms after the press, want less than 1000"},
		{name: "stop during the press", file: cc4AuditFile, old: cc4BEnd, new: new(strings.Replace(cc4BEnd, "10.54", "10.2", 1))},
		{name: "stop before the press", file: cc4AuditFile, old: cc4BEnd, new: new(strings.Replace(cc4BEnd, "10.54", "09.9", 1)),
			want: "the wait_for of cc4-bravo ended 100 ms before the press"},
		{name: "no audit end line", file: cc4AuditFile, old: `{"event":"end",` + cc4BEnd, new: new(`{"event":"gone",` + cc4BEnd),
			want: "no audit end line of the wait_for of cc4-bravo"},
		{name: "audit of another client", file: cc4AuditFile, old: `"client":"cc4-bravo"`, new: new(`"client":"cc1-ready"`),
			want: "no audit end line of the wait_for of cc4-bravo"},
		{name: "no press time", file: cc4PressFile, new: new("\n"), want: "press.txt has no start and end of the press"},
		{name: "press end before its start", file: cc4PressFile, new: new("1794909610350 1794909610000\n"), want: "press.txt has no start and end"},
		// The wait_for: the minimal payload, and stopped.
		{name: "wait with timeout_ms", file: "b.json", old: `"value":"LBA-NEVER"}`, new: new(`"value":"LBA-NEVER","timeout_ms":20000}`),
			want: "the wait_for of cc4-bravo sends"},
		{name: "wait for other text", file: "b.json", old: `"value":"LBA-NEVER"`, new: new(`"value":"LBA buttons"`),
			want: "want only tab_id, until text, and value LBA-NEVER"},
		{name: "wait met", step: 2, line: callLine(2, "wait_for", cc4MetTrue), want: "the wait_for of cc4-bravo returned a result, want stopped"},
		{name: "wait timeout", step: 2, line: callLine(2, "wait_for", cc4Timeout), want: "returned timeout, want stopped"},
		{name: "wait with no line", step: 2, want: "the wait_for of cc4-bravo: no line at step 2"},
		{name: "no wait in the list", file: "b.json", old: `"save":"wait"`, new: new(`"save":"other"`),
			want: "the wait_for of cc4-bravo: no step wait in the call list"},
		// The read_page before Resume is held, and the one after it has items.
		{name: "held read timeout", step: 3, line: callLine(3, "read_page", cc4Timeout),
			want: "the read_page of cc4-bravo before Resume returned timeout, want stopped"},
		{name: "resumed read stopped", step: 5, line: callLine(5, "read_page", cc4StopBlk),
			want: "the read_page of cc4-bravo after Resume returned stopped with no items, want items"},
		{name: "resumed read empty", step: 5, line: callLine(5, "read_page", cc4NoItems), want: "after Resume returned a result with no items"},
		{name: "resumed read with no line", step: 5, want: "the read_page of cc4-bravo after Resume: no line at step 5"},
		// The AX reads: the bar before and after the Stop. The badge is in the images only.
		{name: "bar stays", file: cc4BarFile, old: "\n[4]", new: new("\n" + cc4CancelAX + "\n[4]"),
			want: "the debugger bar is still there after the Stop"},
		{name: "a cancel button by its description", file: cc4BarFile, old: "\n[4]", new: new("\n[6] role=AXButton depth=9 AXDescription=\"cancel\"\n[4]"),
			want: "the debugger bar is still there"},
		{name: "a cancel text that is no button", file: cc4BarFile, old: "\n[4]", new: new("\n[6] role=AXStaticText depth=9 AXValue=\"Cancel\"\n[4]")},
		{name: "no bar before on the seed", file: cc4BeforeFile, old: cc4CancelAX + "\n", new: new(""),
			want: "no debugger bar in before.ax on the profile with the seed"},
		{name: "no bar before with no seed", file: cc4BeforeFile, old: cc4CancelAX + "\n", new: new(""), noSeed: true},
		// A part that the script could not finish, and a missing file.
		{name: "the script failed", file: cc4FailFile, new: new("uidrive key exited with 3\n"), want: "the script: uidrive key exited with 3"},
		{name: "no bar file", file: cc4BarFile, new: nil, want: "no file bar.ax"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			cc4Copy(t, filepath.Join("control", "pass"), dir)
			switch {
			case c.file != "":
				cc4Edit(t, dir, c.file, c.old, c.new)
			default:
				out, err := os.ReadFile(filepath.Join(dir, "b.out"))
				if err != nil {
					t.Fatal(err)
				}
				cc4Edit(t, dir, "b.out", "", new(string(swapStep(t, out, c.step, c.line))))
			}
			reasons, _ := cc4ControlReasons(dir, !c.noSeed)
			wantOneReason(t, reasons, c.want)
		})
	}
}

// cc4Run writes a cc4 folder of PASS samples: on each profile the bind part and the
// three control parts. The bar of the profile with no seed never shows.
func cc4Run(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, tag := range []string{CC4Seed, CC4NoSeed} {
		cc4Copy(t, filepath.Join("bind", "pass"), filepath.Join(dir, tag, "bind"))
		for _, control := range CC4Controls {
			part := filepath.Join(dir, tag, control)
			cc4Copy(t, filepath.Join("control", "pass"), part)
			if tag == CC4NoSeed {
				cc4Edit(t, part, cc4BeforeFile, cc4CancelAX+"\n", new(""))
			}
		}
	}
	return dir
}

func TestCC4T18Reasons(t *testing.T) {
	for _, c := range []struct {
		name      string
		part      string // The part under the cc4 folder that the row changes.
		file, old string
		new       *string
		sample    string // Else the part becomes this control sample.
		want      string // In the one reason. Empty is a PASS.
	}{
		{name: "pass"},
		// The bind prompt: in its own window, with the panel closed, and a Confirm that pairs.
		{name: "prompt in the browser window", part: "noseed/bind", file: CC4PromptFile, old: `depth=1 AXTitle="LBA"`, new: new(`depth=1 AXTitle="LBA buttons"`),
			want: `noseed: the Confirm of the bind prompt is in the window "LBA buttons", want the extension window "LBA" or "LBA - <profile name>"`},
		// The live form of Chrome 158 (TestCC4PromptWindow has the other titles).
		{name: "prompt with the profile name", part: "noseed/bind", file: CC4PromptFile, old: `depth=1 AXTitle="LBA"`, new: new(`depth=1 AXTitle="LBA - Person 2"`)},
		{name: "prompt in the side panel", part: "seed/bind", file: CC4PromptFile, old: "[6] role=AXWindow depth=1 AXTitle=\"New Tab\"\n",
			new: new("[6] role=AXWindow depth=1 AXTitle=\"New Tab\"\n" + cc4PanelAX), want: "seed: the side panel was open at the bind prompt"},
		{name: "no Confirm", part: "seed/bind", file: CC4PromptFile, old: `[4] role=AXButton depth=6 AXTitle="Confirm" frame=600,400,80,30` + "\n",
			new: new(""), want: "seed: no Confirm button of the bind prompt in prompt.ax"},
		{name: "a deeper node between", part: "seed/bind", file: CC4PromptFile, old: `[3] role=AXStaticText depth=6`, new: new(`[3] role=AXWindow depth=7 AXTitle="Other"`)},
		{name: "bind declined", part: "noseed/bind", file: CC4BindFile, old: `\"paired\":true`, new: new(`\"paired\":false`),
			want: "noseed: the browser_launch of the bind returned a result with no paired true after Confirm"},
		{name: "bind failed", part: "seed/bind", file: cc4FailFile, new: new("no Confirm button after 40 s\n"),
			want: "seed: the bind script: no Confirm button after 40 s"},
		// Each control passes, the menu and key parts with the panel closed, and with no seed with no bar.
		{name: "a control failed", part: "noseed/key", sample: "met-false", want: "CC4-key-noseed failed"},
		{name: "panel open in the menu part", part: "seed/menu", file: cc4BeforeFile, old: "[4]", new: new(cc4PanelAX + "[4]"),
			want: "the side panel was open in the menu part on seed"},
		{name: "panel open in the panel part", part: "noseed/panel", file: cc4BeforeFile, old: "[4]", new: new(cc4PanelAX + "[4]")},
		{name: "bar with no seed", part: "noseed/panel", file: cc4BeforeFile, old: "[4]", new: new(cc4CancelAX + "\n[4]"),
			want: "the debugger bar showed before the panel press on the profile with no seed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := cc4Run(t)
			part := filepath.Join(dir, filepath.FromSlash(c.part))
			switch {
			case c.sample != "":
				cc4Copy(t, filepath.Join("control", c.sample), part)
			case c.file != "":
				cc4Edit(t, part, c.file, c.old, c.new)
			}
			wantOneReason(t, cc4T18Reasons(dir), c.want)
		})
	}
}

// TestCC4PromptWindow covers the titles of the window of the bind prompt: Chrome 158 adds
// the profile name (G2, 2026-11-20), and a browser window has " - Google Chrome".
func TestCC4PromptWindow(t *testing.T) {
	for title, want := range map[string]bool{
		"LBA":                                   true,
		"LBA - Your Chrome":                     true,
		"LBA - Person 2":                        true,
		"LBA buttons":                           false,
		"LBA buttons - Person 2":                false,
		"LBA - ":                                false,
		"LBA - Google Chrome":                   false,
		"LBA - Google Chrome - Person 2":        false,
		"LBA - Bind - Google Chrome - Person 2": false,
		"":                                      false,
	} {
		if got := cc4PromptWindow(title); got != want {
			t.Errorf("cc4PromptWindow(%q) = %t, want %t", title, got, want)
		}
	}
}

// TestCC4ProfileLines checks that each profile gives only its three control lines. T18
// has a step of its own (TestCC4T18Line).
func TestCC4ProfileLines(t *testing.T) {
	dir := cc4Run(t)
	lines, notes, pass := CC4ProfileLines(dir, CC4Seed)
	if want := []string{"CC4-menu-seed PASS", "CC4-key-seed PASS", "CC4-panel-seed PASS"}; strings.Join(lines, "\n") != strings.Join(want, "\n") || !pass {
		t.Errorf("seed: lines %q, pass %t, want %q", lines, pass, want)
	}
	if len(notes) != 3 || notes[0] != "CC4-menu-seed: cc4-alpha 162 ms, cc4-bravo 190 ms" {
		t.Errorf("seed: notes %q", notes)
	}
	cc4Copy(t, filepath.Join("control", "late-stop"), filepath.Join(dir, CC4NoSeed, "menu"))
	cc4Edit(t, filepath.Join(dir, CC4NoSeed, "menu"), cc4BeforeFile, cc4CancelAX+"\n", new(""))
	lines, _, pass = CC4ProfileLines(dir, CC4NoSeed)
	want := []string{"CC4-menu-noseed FAIL the wait_for of cc4-bravo returned stopped 1400 ms after the press, want less than 1000",
		"CC4-key-noseed PASS", "CC4-panel-noseed PASS"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") || pass {
		t.Errorf("noseed: lines\n%s\npass %t, want\n%s", strings.Join(lines, "\n"), pass, strings.Join(want, "\n"))
	}
	// A run that stopped before a part has no folder of it.
	lines, _, pass = CC4ProfileLines(t.TempDir(), CC4Seed)
	if pass || lines[0] != "CC4-menu-seed FAIL no file a.json; no file a.out; no file b.json; no file b.out; no file audit.jsonl; no file press.txt; no file before.ax; no file bar.ax" {
		t.Errorf("no folder: lines %q, pass %t", lines, pass)
	}
}

// TestCC4T18Line checks the line of the step T18 on a whole run, and on the same run with
// a failed part on the profile with no seed. TestCC4T18Reasons has each reason.
func TestCC4T18Line(t *testing.T) {
	dir := cc4Run(t)
	if line, pass := CC4T18Line(dir); line != "T18 PASS" || !pass {
		t.Errorf("a whole run: line %q, pass %t, want T18 PASS", line, pass)
	}
	part := filepath.Join(dir, CC4NoSeed, "menu")
	cc4Copy(t, filepath.Join("control", "late-stop"), part)
	cc4Edit(t, part, cc4BeforeFile, cc4CancelAX+"\n", new(""))
	if line, pass := CC4T18Line(dir); !strings.HasPrefix(line, "T18 FAIL ") || !strings.Contains(line, "CC4-menu-noseed failed") || pass {
		t.Errorf("a failed part: line %q, pass %t, want T18 FAIL with CC4-menu-noseed failed", line, pass)
	}
}

// cc4Tries writes the samples of UC34 as tries 1, 2, ... of a cc4 folder.
func cc4Tries(t *testing.T, samples ...string) string {
	t.Helper()
	dir := t.TempDir()
	for i, sample := range samples {
		cc4Copy(t, filepath.Join("press", sample), filepath.Join(dir, CC4UC34, "try-"+strconv.Itoa(i+1)))
	}
	return dir
}

func TestCC4PressSamples(t *testing.T) {
	for _, c := range []struct {
		samples []string
		code    int
		line    string
	}{
		{[]string{"pass"}, 0, "UC34 PASS"},
		{[]string{"stays"}, 1, "UC34 FAIL try-1: no report after the press shows the button up, so the button stays pressed after the Stop"},
		{[]string{"missed"}, CC4PressMissed, "UC34 FAIL no Stop came during the press of a drag in 1 tries; try-1: the drag released at its end point 340,240 before the Stop"},
		{[]string{"missed", "pass"}, 0, "UC34 PASS"},
		{[]string{"pass", "stays"}, 1, "UC34 FAIL try-2: no report after the press shows the button up"},
		{nil, 1, "UC34 FAIL no try of a Stop during a press"},
	} {
		t.Run(strings.Join(c.samples, "+"), func(t *testing.T) {
			line, code, _ := CC4PressLine(cc4Tries(t, c.samples...))
			if code != c.code || !strings.HasPrefix(line, c.line) {
				t.Errorf("line %q, code %d, want %q and %d", line, code, c.line, c.code)
			}
		})
	}
}

func TestCC4PressTry(t *testing.T) {
	const up = "ev=mouseup&id=pad&trusted=true&button=0&buttons=0&x=116&y=96&n=7"
	for _, c := range []struct {
		name      string
		file, old string
		new       *string
		step      int // Else the line of this step of drag.out becomes line.
		line      string
		key       bool // The try sent the Stop.
		outcome   cc4Outcome
		want      string
	}{
		{name: "pass", outcome: cc4TryPass, want: "the mouseup with buttons=0 came at 116,96, before the end point 340,240"},
		{name: "a release before the press by n", file: cc4ServerFile, old: "&n=7", new: new("&n=0"), outcome: cc4TryFail,
			want: "no report after the press shows the button up"},
		{name: "drag ended before the Stop", step: 3, line: callLine(3, "act", `{"events":[],"tab_id":12,"result":{"ok":true}}`),
			outcome: cc4TryMissed, want: "the drag ended before the Stop"},
		{name: "drag timeout", step: 3, line: callLine(3, "act", cc4Timeout), outcome: cc4TryFail, want: "the drag returned timeout, want stopped"},
		{name: "drag hangs", step: 3, line: `{"step":3,"kind":"call","name":"act","id":4,"status":"no_reply","detail":"timed out"}`,
			outcome: cc4TryFail, want: "the drag: status no_reply at step 3, so it did not end at the Stop"},
		{name: "no mousedown", file: cc4ServerFile, old: "ev=mousedown", new: new("ev=pointerdown"), outcome: cc4TryMissed,
			want: "no mousedown report of the drag"},
		{name: "a second button", file: cc4ServerFile, old: up, new: new(strings.Replace(up, "buttons=0", "buttons=3", 1)), outcome: cc4TryFail,
			want: "the next report after the press has buttons=3, want 0"},
		{name: "a move with no mouseup", file: cc4ServerFile, old: "ev=mouseup&id=pad&trusted=true&button=0", new: new("ev=pointermove&id=pad&trusted=true&button=-1"),
			outcome: cc4TryFail, want: "the next report with buttons=0 after the press is pointermove, want the mouseup of the release"},
		{name: "pressed again", file: cc4ServerFile, old: up + `"`, new: new(up + `"` + ",\"sec_fetch_user\":null}\n" +
			`{"time":"2026-11-17T10:00:11Z","method":"GET","host":"127.0.0.1:43210","path":"/204?page=buttons&ev=pointermove&id=pad&trusted=true&button=-1&buttons=1&x=120&y=100&n=8"`),
			outcome: cc4TryFail, want: "report n=8 has buttons=1 after the release, so a button is down again"},
		{name: "another page", file: cc4ServerFile, old: "page=buttons&ev=mouseup", new: new("page=click&ev=mouseup"), outcome: cc4TryFail,
			want: "no report after the press shows the button up"},
		{name: "no to_point", file: cc4DragList, old: `"to_point"`, new: new(`"to_ref"`), outcome: cc4TryFail, want: "the drag has no to_point"},
		{name: "script failed", file: cc4FailFile, new: new("no mousedown report of the drag on m2/buttons.html\n"), outcome: cc4TryMissed,
			want: "the script: no mousedown report"},
		{name: "script failed after the Stop", file: cc4FailFile, new: new("uidrive press Resume agent exited with 4\n"), key: true,
			outcome: cc4TryFail, want: "the script: uidrive press Resume agent exited with 4, after the Stop"},
		{name: "no server log", file: cc4ServerFile, new: nil, outcome: cc4TryFail, want: "no file server.log"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			cc4Copy(t, filepath.Join("press", "pass"), dir)
			switch {
			case c.file != "":
				cc4Edit(t, dir, c.file, c.old, c.new)
			case c.step != 0:
				out, err := os.ReadFile(filepath.Join(dir, cc4DragOut))
				if err != nil {
					t.Fatal(err)
				}
				cc4Edit(t, dir, cc4DragOut, "", new(string(swapStep(t, out, c.step, c.line))))
			}
			if c.key {
				cc4Edit(t, dir, cc4KeyFile, "", new(""))
			}
			outcome, why := cc4PressTry(dir)
			if outcome != c.outcome || !strings.Contains(why, c.want) || c.want == "" {
				t.Errorf("outcome %d, why %q, want %d with %q", outcome, why, c.outcome, c.want)
			}
		})
	}
}

// The page numbers its reports, and a fetch can reach the server out of that order, so
// the reports of a log in reverse order give the same verdict.
func TestCC4PressReportOrder(t *testing.T) {
	dir := t.TempDir()
	cc4Copy(t, filepath.Join("press", "pass"), dir)
	data, err := os.ReadFile(filepath.Join(dir, cc4ServerFile))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	slices.Reverse(lines)
	cc4Edit(t, dir, cc4ServerFile, "", new(strings.Join(lines, "")))
	if outcome, why := cc4PressTry(dir); outcome != cc4TryPass {
		t.Errorf("outcome %d, why %q, want a pass", outcome, why)
	}
}
