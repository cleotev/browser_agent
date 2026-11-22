package m2

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The parser test of the CC3 verdict: one PASS sample and the three FAIL samples of the
// claim in testdata/cc3, then one row for each other reason. Each row changes one part
// of the PASS sample, so each check can fail on its own. In the samples the first tab is
// 12, the popup 13, and the new tab 14, and the test server has the port 43210.

// cc3Sample reads the five files of a sample folder.
func cc3Sample(t *testing.T, sample string) map[string][]byte {
	t.Helper()
	files, reasons := readEvidence(filepath.Join("testdata", "cc3", sample), cc3Files)
	if len(reasons) != 0 {
		t.Fatal(reasons)
	}
	return files
}

// The page of the blocks that the rows put in place of a step. The rows take cc2Browser
// and cc2Failure of the CC2 test for the rest.
const cc3TopPage = `"page":{"untrusted":true,"url":"http://127.0.0.1:43210/m2/frame_top.html","title":"LBA frame_top"`

// cc3Failure returns a failure block with a code and no failure page.
func cc3Failure(code string) string { return cc2Failure(code, "...", "") }

// cc3Read returns the block of a read_page of frame_top.html with the items.
func cc3Read(items string) string {
	return `{"events":[],` + cc2Browser + `,"tab_id":12,` + cc3TopPage + `,"items":[` + items + `]},"result":{"generation":1}}`
}

// cc3Clicked returns the block of a click with the result fields.
func cc3Clicked(result string) string {
	return `{"events":[],` + cc2Browser + `,"tab_id":12,"page":{"untrusted":true,"url":"http://127.0.0.1:43210/m2/blank.html","title":"LBA blank"},"result":{"ok":true,"page_changed":false,"generation":3` + result + `}}`
}

func TestCC3VerdictSamples(t *testing.T) {
	for _, c := range []struct{ sample, want string }{
		{"pass", ""},
		{"frame-top", "the text reached page=frame_top and not the frame: the server log has no page=frame_inner&ev=input&id=frame-name&v=LBA-FRAME-1 from localhost:43210"},
		{"no-popup-tab", "tab_list has no tab 13, the new_tab of the click on Open popup"},
		{"no-opener", "the server log has no page=popup_open&ev=opener from 127.0.0.1:43210"},
	} {
		t.Run(c.sample, func(t *testing.T) {
			line, pass, facts := CC3Verdict(filepath.Join("testdata", "cc3", c.sample))
			if want := "first tab 12, popup 13, new tab 14, browser_status groups 7 with tabs [12 14]"; !strings.HasPrefix(facts, want) {
				t.Errorf("facts %q, want them to start with %q", facts, want)
			}
			if c.want == "" {
				if line != CC3Pass || !pass {
					t.Errorf("line %q, pass %t, want %s", line, pass, CC3Pass)
				}
				return
			}
			reason, ok := strings.CutPrefix(line, "CC3 FAIL ")
			if !ok || pass || strings.Contains(reason, "; ") || !strings.Contains(reason, c.want) {
				t.Errorf("line %q, pass %t, want one reason with %q", line, pass, c.want)
			}
		})
	}
}

func TestCC3Reasons(t *testing.T) {
	const (
		typed      = "ev=input&id=frame-name&trusted=true&v=LBA-FRAME-1&n=5"
		opener     = `"path":"/204?page=popup_open&ev=opener&n=3"`
		typeArgs   = `"action":"type","ref":"$frame_read.page.items.0.ref","text":"LBA-FRAME-1"}`
		firstRow   = `[5] role=AXRadioButton depth=6 AXTitle="LBA blank" AXDescription="LBA blank - Part of group agent · cc3-frames"`
		linkRow    = `[6] role=AXRadioButton depth=6 AXTitle="LBA nav_target" AXDescription="LBA nav_target - Part of group agent · cc3-frames"`
		popupWin   = `[11] role=AXWindow depth=1 AXTitle="LBA popup - Part of group agent · cc3-frames - Google Chrome - Your Chrome"`
		popupGroup = `,{\"id\":9,\"tab_ids\":[13]}`
		lateRow    = `[16] role=AXRadioButton depth=6 AXTitle="LBA nav_target" AXDescription="LBA nav_target - Memory usage - 16.5 MB"`
		lateLoad   = "page=nav_target&ev=load&v=blank-opener&opener=true"
	)
	frameItem := `{"ref":"e1","role":"textbox","name":"Frame name","frame":"f1"}`
	pass := cc3Sample(t, "pass") // Each row changes its own copy: ReplaceAll and swapStep make new slices.
	for _, c := range []struct {
		name     string
		file     string // The file that the row changes: each old becomes new.
		old, new string
		step     int // Else the probe line of this step becomes line.
		line     string
		want     string // In the one reason. Empty is a PASS.
	}{
		// The frame: the item of the field.
		{name: "item in frame f2", step: 2, line: callLine(2, "read_page", cc3Read(strings.Replace(frameItem, `"f1"`, `"f2"`, 1))),
			want: `the read_page item Frame name has frame "f2", want f1`},
		{name: "item in the top page", step: 2, line: callLine(2, "read_page", cc3Read(`{"ref":"e1","role":"textbox","name":"Frame name"}`)),
			want: `the read_page item Frame name has frame "", want f1`},
		{name: "no item", step: 2, line: callLine(2, "read_page", cc3Read(`{"ref":"e1","role":"button","name":"Frame alert","frame":"f1"}`)),
			want: "the read_page of frame_top.html has no item Frame name"},
		{name: "read failed", step: 2, line: callLine(2, "read_page", cc3Failure("timeout")),
			want: "the read_page of frame_top.html ended with timeout"},
		{name: "no read line", step: 2, want: "the read_page of frame_top.html: no line at step 2"},
		// The type: its payload, its result, and its report.
		{name: "type with quiet_ms", file: CC3CallsFile, old: typeArgs, new: strings.Replace(typeArgs, `}`, `,"quiet_ms":0}`, 1),
			want: "the type into Frame name sends act"},
		{name: "type with other text", file: CC3CallsFile, old: typeArgs, new: strings.Replace(typeArgs, "LBA-FRAME-1", "LBA-FRAME-2", 1),
			want: "want act with only [action ref tab_id text]"},
		// A find of Frame name gives the StaticText of its label first (G1, #201).
		{name: "type into a find match", file: CC3CallsFile, old: typeArgs, new: strings.Replace(typeArgs, "$frame_read.page.items.0", "$frame_find.page.matches.0", 1),
			want: `the type into Frame name takes the ref "$frame_find.page.matches.0.ref", want $<save>.page.items.<n>.ref of a read_page`},
		{name: "type into the button", file: CC3CallsFile, old: typeArgs, new: strings.Replace(typeArgs, "items.0", "items.1", 1),
			want: `item 1 of the read_page before the type into Frame name is "Frame alert", want Frame name`},
		{name: "type failed", step: 4, line: callLine(4, "act", cc3Failure("site_not_allowed")),
			want: "the type into Frame name ended with site_not_allowed"},
		{name: "type with no line", step: 4, want: "the type into Frame name: no line at step 4"},
		{name: "value from 127.0.0.1", file: CC3ServerFile, old: `"host":"localhost:43210","path":"/204?page=frame_inner&` + typed,
			new:  `"host":"127.0.0.1:43210","path":"/204?page=frame_inner&` + typed,
			want: "the server log has no page=frame_inner&ev=input&id=frame-name&v=LBA-FRAME-1 from localhost:43210"},
		{name: "value in a line of frame_top", file: CC3ServerFile, old: "page=frame_inner&" + typed, new: "page=frame_top&" + typed,
			want: "the text reached page=frame_top and not the frame"},
		{name: "another value", file: CC3ServerFile, old: typed, new: strings.Replace(typed, "LBA-FRAME-1", "LBA-FRAME", 1),
			want: "the server log has no page=frame_inner&ev=input&id=frame-name&v=LBA-FRAME-1 from localhost:43210"},
		{name: "value only in a page path", file: CC3ServerFile, old: `"path":"/204?page=frame_inner&` + typed,
			new: `"path":"/m2/frame_inner.html?page=frame_inner&` + typed, want: "the server log has no page=frame_inner&ev=input"},
		{name: "a key on the top page too", file: CC3ServerFile, old: "page=frame_inner&ev=keydown", new: "page=frame_top&ev=keydown",
			want: "the keys of the type reached page=frame_top too"},
		{name: "a tab_open with no port", file: CC3CallsFile, old: "http://127.0.0.1:43210/m2/frame_top.html", new: "http://127.0.0.1/m2/frame_top.html",
			want: `the tab_open of the call list has the url "http://127.0.0.1/m2/frame_top.html"`},
		// The popup: new_tab, the opener report, tab_list, and its window.
		{name: "popup click with no new_tab", step: 7, line: callLine(7, "act", cc3Clicked("")),
			want: "the click on Open popup has no new_tab"},
		{name: "popup click failed", step: 7, line: callLine(7, "act", cc3Failure("covered")),
			want: "the click on Open popup ended with covered"},
		{name: "popup click with a point", file: CC3CallsFile, old: `"ref":"$popup_find.page.matches.0.ref"`, new: `"point":{"x":40,"y":26}`,
			want: "the click on Open popup sends act"},
		{name: "opener of another host", file: CC3ServerFile, old: `"host":"127.0.0.1:43210",` + opener, new: `"host":"localhost:43210",` + opener,
			want: "the server log has no page=popup_open&ev=opener from 127.0.0.1:43210"},
		{name: "opener of the popup page", file: CC3ServerFile, old: "page=popup_open&ev=opener", new: "page=popup&ev=opener",
			want: "the opener message did not reach the first tab"},
		{name: "popup in the group of the first tab", file: CC3ProbeFile, old: `\"tab_ids\":[12,14]},{\"id\":9,\"tab_ids\":[13]}`,
			new: `\"tab_ids\":[12,14,13]}`, want: "browser_status puts the popup 13 in the group of the window of the first tab 12"},
		{name: "popup in a group with another tab", file: CC3ProbeFile, old: `\"tab_ids\":[13]}`, new: `\"tab_ids\":[13,15]}`,
			want: "browser_status puts the popup 13 in a group with the tabs [13 15], want a window of its own"},
		{name: "popup with no group in browser_status", file: CC3ProbeFile, old: popupGroup, new: ``,
			want: "browser_status has no group for the popup 13: T22 wants a group with the label of the client in its window"},
		{name: "popup as a tab of the first window", file: CC3WindowsFile, old: linkRow,
			new: linkRow + "\n" + `[6] role=AXRadioButton depth=6 AXTitle="LBA popup"`, want: "the popup LBA popup is in the window of the first tab"},
		{name: "no popup window", file: CC3WindowsFile, old: popupWin, new: `[11] role=AXWindow depth=1 AXTitle="Untitled"`,
			want: "windows.ax has no window LBA popup"},
		{name: "only a window of popup_open", file: CC3WindowsFile, old: popupWin, new: `[11] role=AXWindow depth=1 AXTitle="LBA popup_open"`,
			want: "windows.ax has no window LBA popup"},
		{name: "popup window in another case", file: CC3WindowsFile, old: popupWin, new: `[11] role=AXWindow depth=1 AXTitle="lba popup - part of group agent · cc3-frames"`},
		// The label of the group of the popup: only the AX title shows it (#202).
		{name: "popup window with no group label", file: CC3WindowsFile, old: popupWin, new: `[11] role=AXWindow depth=1 AXTitle="LBA popup - Google Chrome - Your Chrome"`,
			want: `windows.ax has no window or tab "LBA popup - Part of group agent · cc3-frames": the popup shows no label of the group of the client`},
		{name: "popup in a group of another client", file: CC3WindowsFile, old: "agent · cc3-frames - Google", new: "agent · cc3-frames2 - Google",
			want: "the popup shows no label of the group of the client"},
		{name: "popup in a disconnected group", file: CC3WindowsFile, old: "group agent · cc3-frames - Google", new: "group disconnected · cc3-frames - Google",
			want: "the popup shows no label of the group of the client"},
		{name: "label only on another window with the popup title", file: CC3WindowsFile, old: popupWin,
			new: `[11] role=AXWindow depth=1 AXTitle="LBA popup"
[19] role=AXWindow depth=1 AXTitle="LBA popup - Part of group agent · cc3-frames - Google Chrome"`,
			want: "the popup shows no label of the group of the client"},
		{name: "popup as a tab with the label in a window of its own", file: CC3WindowsFile, old: popupWin,
			new: `[11] role=AXWindow depth=1 AXTitle="LBA popup"
[19] role=AXRadioButton depth=6 AXTitle="LBA popup - Part of group agent · cc3-frames - Memory usage - 16.5 MB"`},
		// The new tab: new_tab, tab_list, its group, and its window.
		{name: "link click with no new_tab", step: 11, line: callLine(11, "act", cc3Clicked("")),
			want: "the click on New tab has no new_tab"},
		{name: "new tab not in tab_list", file: CC3ProbeFile, old: `,{\"tab_id\":14,`, new: `,{\"tab_id\":15,`,
			want: "tab_list has no tab 14, the new_tab of the click on New tab"},
		{name: "new tab in another group", file: CC3ProbeFile, old: `\"tab_ids\":[12,14]},{\"id\":9,\"tab_ids\":[13]}`,
			new:  `\"tab_ids\":[12]},{\"id\":9,\"tab_ids\":[13]},{\"id\":11,\"tab_ids\":[14]}`,
			want: "browser_status has no group with the first tab 12 and the new tab 14"},
		{name: "first tab in no group", file: CC3ProbeFile, old: `\"tab_ids\":[12,14]}`, new: `\"tab_ids\":[11]}`,
			want: "browser_status has no group with the first tab 12 and the new tab 14"},
		{name: "no tab row of the new tab", file: CC3WindowsFile, old: linkRow + " ", new: `[6] role=AXRadioButton depth=6 AXTitle="LBA other" `,
			want: "windows.ax has no tab LBA nav_target in a window"},
		{name: "new tab as a button", file: CC3WindowsFile, old: linkRow + " ", new: `[6] role=AXButton depth=6 AXTitle="LBA nav_target" `,
			want: "windows.ax has no tab LBA nav_target in a window"},
		{name: "first tab in an AXTab row", file: CC3WindowsFile, old: firstRow, new: `[5] role=AXTab depth=6 AXTitle="LBA blank"`},
		{name: "no first tab row", file: CC3WindowsFile, old: firstRow, new: `[5] role=AXRadioButton depth=6 AXTitle="LBA other"`,
			want: "windows.ax has no tab LBA blank in a window, so no window of the first tab"},
		// The reads after the clicks.
		{name: "tab_list failed", step: 12, line: callLine(12, "tab_list", cc3Failure("stopped")), want: "the tab_list ended with stopped"},
		{name: "no status line", step: 13, want: "the browser_status: no line at step 13"},
		{name: "no first tab", step: 1, want: "the tab_open of frame_top.html: no line at step 1"},
		{name: "new tab in another window", file: CC3WindowsFile, old: "[1] role=AXWindow depth=1 ",
			new: `[16] role=AXWindow depth=1 AXTitle="LBA nav_target" frame=0,0,800,600
[17] role=AXTabGroup depth=5 AXTitle=" group agent · cc3-frames - 1 Tab" frame=10,30,120,30
[18] role=AXRadioButton depth=6 AXTitle="LBA nav_target" frame=140,30,200,30
[1] role=AXWindow depth=1 `, want: "the tab LBA nav_target is not in the window of the first tab in windows.ax"},
		{name: "first tab failed", step: 1, line: callLine(1, "tab_open", cc3Failure("timeout")), want: "the tab_open of frame_top.html ended with timeout"},
		// The tab of the late click (#227): out of the agent group in late.ax.
		{name: "tab of the late click in the agent group", file: CC3LateFile, old: lateRow,
			new:  strings.Replace(lateRow, "LBA nav_target - Memory", "LBA nav_target - Part of group agent · cc3-frames - Memory", 1),
			want: `late.ax has 2 tabs "LBA nav_target - Part of group agent · cc3-frames", want 1: the tab that the late click opened from the first tab more than 10 s after the last act must leave the agent group`},
		{name: "no tab of the late click", file: CC3LateFile, old: lateRow + " frame=740,30,200,30\n", new: "",
			want: "late.ax has 1 tabs LBA nav_target in the window of the first tab, want 2: the tab of the click on New tab and the tab of the late click"},
		{name: "tab of the late click in another window", file: CC3LateFile, old: lateRow + " frame=740,30,200,30\n",
			new:  "[17] role=AXWindow depth=1 AXTitle=\"LBA nav_target\" frame=0,0,800,600\n[18] role=AXGroup depth=2 frame=0,0,800,600\n" + lateRow + "\n",
			want: "late.ax has 1 tabs LBA nav_target in the window of the first tab, want 2"},
		{name: "tab of the link click out of the group", file: CC3LateFile, old: linkRow, new: `[6] role=AXRadioButton depth=6 AXTitle="LBA nav_target"`,
			want: `late.ax has 0 tabs "LBA nav_target - Part of group agent · cc3-frames", want 1`},
		{name: "tab of the late click in an AXTab row", file: CC3LateFile, old: lateRow, new: strings.Replace(lateRow, "AXRadioButton", "AXTab", 1)},
		{name: "no first tab in late.ax", file: CC3LateFile, old: firstRow, new: `[5] role=AXRadioButton depth=6 AXTitle="LBA other"`,
			want: "late.ax has no tab LBA blank in a window, so no window of the first tab"},
		{name: "no load report of the tab of the late click", file: CC3ServerFile, old: lateLoad, new: "page=nav_target&ev=load&v=blank&opener=true",
			want: "the server log has no page=nav_target&ev=load&v=blank-opener from 127.0.0.1:43210: the late click opened no tab"},
		{name: "load report of the late click from localhost", file: CC3ServerFile, old: `"host":"127.0.0.1:43210","path":"/204?` + lateLoad,
			new: `"host":"localhost:43210","path":"/204?` + lateLoad, want: "the late click opened no tab"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := maps.Clone(pass)
			switch {
			case c.file != "":
				if !bytes.Contains(files[c.file], []byte(c.old)) {
					t.Fatalf("%s has no %q", c.file, c.old)
				}
				files[c.file] = bytes.ReplaceAll(files[c.file], []byte(c.old), []byte(c.new))
			default:
				files[CC3ProbeFile] = swapStep(t, files[CC3ProbeFile], c.step, c.line)
			}
			reasons, _ := cc3Reasons(files)
			wantOneReason(t, reasons, c.want)
		})
	}
}

// A tab that the click named counts in each read, and a click with no new_tab leaves the
// reads of that tab out, so one broken click gives one reason.
func TestCC3ReasonsOneClick(t *testing.T) {
	files := cc3Sample(t, "no-popup-tab")
	files[CC3ProbeFile] = swapStep(t, files[CC3ProbeFile], 7, callLine(7, "act", cc3Clicked("")))
	reasons, facts := cc3Reasons(files)
	wantOneReason(t, reasons, "the click on Open popup has no new_tab")
	if facts != "" {
		t.Errorf("facts %q with no popup, want none", facts)
	}
}

// The D20 fallback (spec 17.3, New tabs): Chrome refused the group in the popup window,
// so browser_status has no group for it and its AX title names none. That is one reason,
// from browser_status, and the label check does not add a second (#202).
func TestCC3ReasonsD20(t *testing.T) {
	files := cc3Sample(t, "pass")
	for name, cut := range map[string]string{CC3ProbeFile: `,{\"id\":9,\"tab_ids\":[13]}`, CC3WindowsFile: " - Part of group agent · cc3-frames"} {
		if !bytes.Contains(files[name], []byte(cut)) {
			t.Fatalf("%s has no %q", name, cut)
		}
		files[name] = bytes.ReplaceAll(files[name], []byte(cut), nil)
	}
	reasons, _ := cc3Reasons(files)
	wantOneReason(t, reasons, "browser_status has no group for the popup 13")
}

// A popup click that failed opens no popup, so the missing opener report is no second
// reason.
func TestCC3ReasonsPopupFailed(t *testing.T) {
	files := cc3Sample(t, "no-opener")
	files[CC3ProbeFile] = swapStep(t, files[CC3ProbeFile], 7, callLine(7, "act", cc3Failure("covered")))
	reasons, _ := cc3Reasons(files)
	wantOneReason(t, reasons, "the click on Open popup ended with covered")
}

// A list that does not parse is one reason, and the other reads do not run.
func TestCC3ReasonsBadList(t *testing.T) {
	files := cc3Sample(t, "pass")
	files[CC3CallsFile] = []byte("[{")
	reasons, facts := cc3Reasons(files)
	if len(reasons) != 1 || !strings.HasPrefix(reasons[0], "the call list cannot be read: ") || facts != "" {
		t.Errorf("reasons %q, facts %q", reasons, facts)
	}
}

// A missing file names its base name only, and the reads of the content do not run.
func TestCC3VerdictMissingFile(t *testing.T) {
	dir := t.TempDir()
	for name, data := range cc3Sample(t, "pass") {
		if name == CC3WindowsFile {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if line, pass, facts := CC3Verdict(dir); line != "CC3 FAIL no file windows.ax" || pass || facts != "" {
		t.Errorf("line %q, pass %t, facts %q", line, pass, facts)
	}
}
