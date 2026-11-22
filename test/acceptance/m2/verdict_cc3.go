package m2

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// The verdict of chain claim CC3: an act reaches a field in a frame from another site,
// and a popup and a target=_blank tab that an act opens join the agent tab set (UC17,
// UC7, UC18, and T22P, the popup case of T22). A target=_blank tab that a late click opens
// from the first tab more than 10 s after the last act leaves the agent group (#227).
// cc3.sh writes the evidence folder $LBA_GATE_OUT/cc3, and testdata/cc3/<case> holds the
// same files:
//
//	calls.json   the call list of the client, as the probe read it
//	probe.out    the probe output of the client
//	server.log   the lines that the run added to the log of the test server
//	windows.ax   the whole AX tree (uidrive list) after the last call, while the client
//	             still runs, so its groups still read agent · <client>
//	late.ax      the whole AX tree after the late click (cc3_late), while the client
//	             still runs
//
// tab_list has no window (spec 17.1), so two reads stand for the windows. browser_status
// has one group item for each window of the client (extension/src/tools/status.ts). In
// windows.ax, the window of a tab is the AXWindow row that holds its tab row, and the
// popup, whose window has no tab strip, has the AXWindow with its title. That title also
// holds the label of its group, which the image of the popup cannot show (#202).
const (
	CC3Pass   = "CC3 PASS"
	CC3Client = "cc3-frames" // The client name of cc3.sh.

	CC3CallsFile   = "calls.json"
	CC3ProbeFile   = "probe.out"
	CC3ServerFile  = "server.log"
	CC3WindowsFile = "windows.ax"
	CC3LateFile    = "late.ax"

	// The fixed strings of test/pages/m2 (test/README.md). The text is the minimal
	// payload of the type, and f1 is the frame id of the one frame of frame_top.html
	// (spec 17.3, Refs, item 5).
	cc3Text  = "LBA-FRAME-1"
	cc3Field = "Frame name"
	cc3Frame = "f1"
	// The reports that the claim needs. The frame has the host localhost, and the first
	// tab the host 127.0.0.1, each with the port of the run. Only the first tab shows
	// popup_open.html, so its opener report comes from the first tab.
	cc3Typed  = "page=frame_inner&ev=input&id=frame-name&v=" + cc3Text
	cc3Opener = "page=popup_open&ev=opener"
	// The load report of the tab of the late click: the link New tab with opener of blank.html
	// (CC3_LATE_LOAD of cc3.sh).
	cc3LateLoad = "page=nav_target&ev=load&v=blank-opener"
	// The titles of the pages, which name the tabs in the AX tree: the first tab after
	// its last navigate, the popup, and the tab of the link.
	cc3FirstTitle = "LBA blank"
	cc3PopupTitle = "LBA popup"
	cc3LinkTitle  = "LBA nav_target"
	// The text that Chrome gives the window of the popup, or a tab row (the popup, the tab
	// of the link), in the group of the client, which T22 wants for the popup: "<page title> - Part of group <group title>", and a
	// window adds " - Google Chrome - <profile>" (windows.ax of G1 and #201, 2026-11-20,
	// Chrome 158.0.8127.36). A popup window has no tab strip, so no image shows it (#202).
	cc3PopupLabel = cc3PopupTitle + " - Part of group " + cc5Agent + CC3Client
	cc3LinkLabel  = cc3LinkTitle + " - Part of group " + cc5Agent + CC3Client
)

// The save names of the steps that the verdict judges. cc3.sh gives each of these steps
// its name in the save key of the call list, and the verdict finds the step by it.
const (
	cc3Tab        = "tab"         // tab_open of frame_top.html: the first tab.
	cc3FrameRead  = "frame_read"  // read_page of frame_top.html.
	cc3FrameType  = "frame_type"  // act type into Frame name.
	cc3PopupClick = "popup_click" // act click on Open popup of popup_open.html.
	cc3LinkClick  = "link_click"  // act click on New tab of blank.html.
	cc3Tabs       = "tabs"        // tab_list after both clicks.
	cc3Status     = "status"      // browser_status after tab_list.
)

// cc3Files are the evidence files that CC3Verdict reads.
var cc3Files = []string{CC3CallsFile, CC3ProbeFile, CC3ServerFile, CC3WindowsFile, CC3LateFile}

// cc3Act is one act of the list: its save name, its action, its name in a reason, and
// the keys of its minimal payload.
type cc3Act struct {
	save, action, what string
	keys               []string
}

var (
	cc3TypeAct  = cc3Act{cc3FrameType, "type", "the type into " + cc3Field, []string{"action", "ref", "tab_id", "text"}}
	cc3PopupAct = cc3Act{cc3PopupClick, "click", "the click on Open popup", []string{"action", "ref", "tab_id"}}
	cc3LinkAct  = cc3Act{cc3LinkClick, "click", "the click on New tab", []string{"action", "ref", "tab_id"}}
)

// CC3Verdict reads the evidence folder dir and returns the one line of the claim,
// whether it passed, and the tabs and groups that it judged, or "" when it read none.
func CC3Verdict(dir string) (line string, pass bool, facts string) {
	files, reasons := readEvidence(dir, cc3Files)
	if len(reasons) == 0 {
		reasons, facts = cc3Reasons(files)
	}
	return claimLine("CC3", reasons), len(reasons) == 0, facts
}

// cc3Run is the evidence of one run, read: the call list and the probe output by save
// name, the server log, and the rows of windows.ax and of late.ax.
type cc3Run struct {
	callList
	log  []byte
	rows []cc4Row
	late []cc4Row
}

// cc3Group is one item of the group of browser_status: one window of the client.
type cc3Group struct {
	ID     int   `json:"id"`
	TabIDs []int `json:"tab_ids"`
}

// cc3Listed is one tab of tab_list.
type cc3Listed struct {
	TabID int `json:"tab_id"`
}

// cc3Item is one item of read_page.
type cc3Item struct {
	Name  string `json:"name"`
	Frame string `json:"frame"`
}

// cc3Block is the part of a text block that the verdict reads.
type cc3Block struct {
	Code  string `json:"code"`
	TabID int    `json:"tab_id"`
	Page  struct {
		Items []cc3Item `json:"items"`
	} `json:"page"`
	Result struct {
		NewTab *int        `json:"new_tab"`
		Tabs   []cc3Listed `json:"tabs"`
		Group  []cc3Group  `json:"group"`
	} `json:"result"`
}

// cc3Reasons returns the reasons of a CC3 FAIL from the evidence files, in the order of
// the claim, and the facts of the tabs. No reasons is CC3 PASS.
func cc3Reasons(files map[string][]byte) (reasons []string, facts string) {
	list, err := readCallList(files[CC3CallsFile], files[CC3ProbeFile])
	if err != nil {
		return []string{"the call list cannot be read: " + err.Error()}, ""
	}
	r := cc3Run{callList: list, log: files[CC3ServerFile], rows: cc4Rows(files[CC3WindowsFile]), late: cc4Rows(files[CC3LateFile])}
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	keep := func(why string) {
		if why != "" {
			reasons = append(reasons, why)
		}
	}
	port, why := r.port()
	keep(why)

	// The frame: the item of the field, the ref and the payload of the type, and the report.
	if b, why := r.answered(cc3FrameRead, "the read_page of frame_top.html"); why != "" {
		keep(why)
	} else {
		i := slices.IndexFunc(b.Page.Items, func(it cc3Item) bool { return it.Name == cc3Field })
		switch {
		case i < 0:
			add("the read_page of frame_top.html has no item %s", cc3Field)
		case b.Page.Items[i].Frame != cc3Frame:
			add("the read_page item %s has frame %q, want %s", cc3Field, b.Page.Items[i].Frame, cc3Frame)
		default: // The type takes the item Frame name of a read by its index (cc1Ref), not a find match.
			_, why := cc1Ref(r.callList, cc1Target{save: cc3FrameType, what: cc3TypeAct.what, name: cc3Field})
			keep(why)
		}
	}
	for _, a := range []cc3Act{cc3TypeAct, cc3PopupAct, cc3LinkAct} {
		keep(r.payload(a))
	}
	if _, why := r.answered(cc3TypeAct.save, cc3TypeAct.what); why != "" {
		keep(why)
	} else if port != "" {
		keep(r.typed(port))
	}

	// The popup and the new tab: new_tab, the opener, tab_list, browser_status, and the
	// windows. A tab that its click did not name is left out of the reads after it.
	first, firstWhy := r.answered(cc3Tab, "the tab_open of frame_top.html")
	keep(firstWhy)
	popup, popupWhy := r.newTab(cc3PopupAct)
	keep(popupWhy)
	if popupWhy == "" && port != "" && !reported(readReportsAt(r.log, "127.0.0.1:"+port), cc3Opener) {
		add("the server log has no %s from 127.0.0.1:%s: the opener message did not reach the first tab", cc3Opener, port)
	}
	link, linkWhy := r.newTab(cc3LinkAct)
	keep(linkWhy)
	listed, tabsWhy := r.answered(cc3Tabs, "the tab_list")
	keep(tabsWhy)
	status, groupsWhy := r.answered(cc3Status, "the browser_status")
	keep(groupsWhy)
	groups := status.Result.Group
	inList := func(id int) bool {
		return slices.ContainsFunc(listed.Result.Tabs, func(t cc3Listed) bool { return t.TabID == id })
	}
	if popupWhy == "" && tabsWhy == "" && !inList(popup) {
		add("tab_list has no tab %d, the new_tab of the click on Open popup", popup)
	}
	if linkWhy == "" && tabsWhy == "" && !inList(link) {
		add("tab_list has no tab %d, the new_tab of the click on New tab", link)
	}
	// The popup is in the set, or no read says it is not. A popup out of the set has no
	// group and no label either, so those reads add no second reason.
	grouped := popupWhy == "" && (tabsWhy != "" || inList(popup))
	if firstWhy == "" && groupsWhy == "" {
		at := slices.IndexFunc(groups, func(g cc3Group) bool { return slices.Contains(g.TabIDs, first.TabID) })
		own := slices.IndexFunc(groups, func(g cc3Group) bool { return slices.Contains(g.TabIDs, popup) })
		switch {
		case !grouped: // newTab or tab_list named it.
		case own < 0: // The D20 fallback, or a lost group: T22 wants the group.
			grouped = false
			add("browser_status has no group for the popup %d: T22 wants a group with the label of the client in its window", popup)
		case own == at:
			add("browser_status puts the popup %d in the group of the window of the first tab %d", popup, first.TabID)
		case len(groups[own].TabIDs) != 1:
			add("browser_status puts the popup %d in a group with the tabs %v, want a window of its own", popup, groups[own].TabIDs)
		}
		if linkWhy == "" && (at < 0 || !slices.Contains(groups[at].TabIDs, link)) {
			add("browser_status has no group with the first tab %d and the new tab %d", first.TabID, link)
		}
	}
	reasons = append(reasons, r.windows(popupWhy == "", grouped, linkWhy == "")...)
	if linkWhy == "" { // With no tab of the link click, late.ax has one tab of the page less.
		keep(r.lateTab(port))
	}

	if firstWhy == "" && popupWhy == "" && linkWhy == "" {
		facts = fmt.Sprintf("first tab %d, popup %d, new tab %d", first.TabID, popup, link)
		if groupsWhy == "" {
			var items []string
			for _, g := range groups {
				items = append(items, fmt.Sprintf("%d with tabs %v", g.ID, g.TabIDs))
			}
			facts += ", browser_status groups " + strings.Join(items, ", ")
		}
	}
	return reasons, facts
}

// port returns the port of the test server: the port of the URL of the tab_open of the
// first tab. The hosts of the reports carry it.
func (r cc3Run) port() (string, string) {
	if _, ok := r.steps[cc3Tab]; !ok {
		return "", "" // answered names the missing step.
	}
	args := r.args(cc3Tab)
	u, err := url.Parse(args.text("url"))
	if err != nil || u.Port() == "" {
		return "", fmt.Sprintf("the tab_open of the call list has the url %q, want one with the port of the test server", args.text("url"))
	}
	return u.Port(), ""
}

// answered returns the block of a step that succeeded, or why it did not, with what
// as the name of the step.
func (r cc3Run) answered(save, what string) (cc3Block, string) {
	var b cc3Block
	if why := r.block(save, &b); why != "" {
		return cc3Block{}, what + ": " + why
	}
	if b.Code != "" {
		return b, what + " ended with " + b.Code
	}
	return b, ""
}

// newTab returns the new_tab of a click, or why it has none.
func (r cc3Run) newTab(a cc3Act) (int, string) {
	b, why := r.answered(a.save, a.what)
	switch {
	case why != "":
		return 0, why
	case b.Result.NewTab == nil:
		return 0, a.what + " has no new_tab"
	}
	return *b.Result.NewTab, ""
}

// payload checks the minimal payload of an act: its action, and no keys but its own.
func (r cc3Run) payload(a cc3Act) string {
	step, ok := r.steps[a.save]
	if !ok {
		return "" // answered names the missing step.
	}
	e, args := r.entries[step-1], r.args(a.save)
	if e.call() != "act" || !slices.Equal(slices.Sorted(maps.Keys(args)), a.keys) || args.text("action") != a.action ||
		a.action == "type" && args.text("text") != cc3Text {
		return fmt.Sprintf("%s sends %s %s, want act with only %v", a.what, e.call(), e["args"], a.keys)
	}
	return ""
}

// typed checks the report of the type: the input event of the field of the frame, from
// the host of the frame. A key or the text in a report of the top page means that the
// keys reached the top document. frame_top.html has no field, so today the text shows
// there only as keydown reports; the check of the value keeps the case of the claim if
// the page ever reports one.
func (r cc3Run) typed(port string) string {
	host := "localhost:" + port
	inner := reported(readReportsAt(r.log, host), cc3Typed)
	all := readReports(r.log)
	top := reported(all, "page=frame_top&ev=keydown") || reported(all, "page=frame_top&v="+cc3Text)
	switch {
	case inner && top:
		return "the keys of the type reached page=frame_top too"
	case top:
		return fmt.Sprintf("the text reached page=frame_top and not the frame: the server log has no %s from %s", cc3Typed, host)
	case !inner:
		return fmt.Sprintf("the server log has no %s from %s", cc3Typed, host)
	}
	return ""
}

// windows checks the windows in the AX tree: the popup is not in the window of the first
// tab and shows the label of the group of the client, and the new tab is in the window of
// the first tab. A part runs only for a tab that its click named, and the label only for a
// popup that browser_status did not already fail for its group.
func (r cc3Run) windows(popup, grouped, link bool) []string {
	if !popup && !link {
		return nil
	}
	first := cc3TabWindow(r.rows, cc3FirstTitle)
	if first < 0 {
		return []string{fmt.Sprintf("%s has no tab %s in a window, so no window of the first tab", CC3WindowsFile, cc3FirstTitle)}
	}
	var whys []string
	if popup {
		switch w := r.popupWindow(); {
		case w < 0:
			whys = append(whys, fmt.Sprintf("%s has no window %s", CC3WindowsFile, cc3PopupTitle))
		case w == first:
			whys = append(whys, fmt.Sprintf("the popup %s is in the window of the first tab in %s", cc3PopupTitle, CC3WindowsFile))
		case grouped && !r.rows[w].titled(cc3PopupLabel) && cc3TabWindow(r.rows, cc3PopupLabel) != w:
			whys = append(whys, fmt.Sprintf("%s has no window or tab %q: the popup shows no label of the group of the client",
				CC3WindowsFile, cc3PopupLabel))
		}
	}
	if link {
		switch w := cc3TabWindow(r.rows, cc3LinkTitle); {
		case w < 0:
			whys = append(whys, fmt.Sprintf("%s has no tab %s in a window", CC3WindowsFile, cc3LinkTitle))
		case w != first:
			whys = append(whys, fmt.Sprintf("the tab %s is not in the window of the first tab in %s", cc3LinkTitle, CC3WindowsFile))
		}
	}
	return whys
}

// lateTab checks the tab that the late click opened from the first tab more than 10 s after
// the last act (cc3_late, #227). Chrome put it in the agent group, and the rule of New
// tabs does not take it, so LBA takes it out of the group: in late.ax the window of the
// first tab has two tabs of the link page, and only the tab of the link click shows the
// label of the group.
func (r cc3Run) lateTab(port string) string {
	if port != "" && !reported(readReportsAt(r.log, "127.0.0.1:"+port), cc3LateLoad) {
		return fmt.Sprintf("the server log has no %s from 127.0.0.1:%s: the late click opened no tab", cc3LateLoad, port)
	}
	first := cc3TabWindow(r.late, cc3FirstTitle)
	if first < 0 {
		return fmt.Sprintf("%s has no tab %s in a window, so no window of the first tab", CC3LateFile, cc3FirstTitle)
	}
	tabs, grouped := 0, 0
	for i, row := range r.late {
		if row.tab() && row.titled(cc3LinkTitle) && cc4WindowAt(r.late, i) == first {
			tabs++
			if row.titled(cc3LinkLabel) {
				grouped++
			}
		}
	}
	switch {
	case tabs != 2:
		return fmt.Sprintf("%s has %d tabs %s in the window of the first tab, want 2: the tab of the click on New tab and the tab of the late click",
			CC3LateFile, tabs, cc3LinkTitle)
	case grouped != 1:
		return fmt.Sprintf("%s has %d tabs %q, want 1: the tab that the late click opened from the first tab more than 10 s after the last act must leave the agent group",
			CC3LateFile, grouped, cc3LinkLabel)
	}
	return ""
}

// tab reports whether the row is a tab of the strip, whose role is AXRadioButton or AXTab
// (G3).
func (r cc4Row) tab() bool { return r.role == "AXRadioButton" || r.role == "AXTab" }

// cc3TabWindow returns the row of the window that holds the first tab row with the title,
// or -1.
func cc3TabWindow(rows []cc4Row, title string) int {
	i := slices.IndexFunc(rows, func(row cc4Row) bool { return row.tab() && row.titled(title) })
	if i < 0 {
		return -1
	}
	return cc4WindowAt(rows, i)
}

// popupWindow returns the row of the window of the popup: the window of a tab row with
// its title, if Chrome put it in a strip, else the AXWindow with its title, or -1. Chrome
// names the window of a popup by its page title (shown live, G1 and #201, 2026-11-20,
// Chrome 158.0.8127.36).
func (r cc3Run) popupWindow() int {
	if w := cc3TabWindow(r.rows, cc3PopupTitle); w >= 0 {
		return w
	}
	return slices.IndexFunc(r.rows, func(row cc4Row) bool { return row.role == "AXWindow" && row.titled(cc3PopupTitle) })
}

// titled reports whether a row shows a page title: a text that is the title, or that
// starts with the title and a space, in any case, as "LBA blank - Part of group ...". So
// "LBA popup" does not match the title LBA popup_open, as a prefix of named would, and the
// label cc3PopupLabel does not match a group agent · cc3-frames2.
func (r cc4Row) titled(title string) bool {
	title = strings.ToLower(title)
	return slices.ContainsFunc(r.texts(), func(t string) bool {
		t = strings.ToLower(t)
		return t == title || strings.HasPrefix(t, title+" ")
	})
}
