// The verdict of chain claim CC5: the client learns of a group that the person closed,
// and the person sees the group of an exited client as disconnected (T5, UC29).
// cc5.sh saves the evidence of a live run, and the tool cc5verdict reads it with this
// file. TestChainGroupLost runs the half of A on real daemon output. Each name here
// starts with CC5 or cc5, because each chain adds its own file to this package.

package m2

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The evidence files of cc5.sh in its output folder. cc5.sh writes them under these
// names, so the two must agree.
const (
	cc5ListA  = "cc5-a.json"      // The call list of A, as cc2_probe writes it.
	cc5OutA   = "cc5-a.out"       // The probe output of A.
	cc5ListB  = "cc5-b.json"      // The call list of B.
	cc5OutB   = "cc5-b.out"       // The probe output of B.
	cc5Before = "cc5-b-before.ax" // The header of B before B exits.
	cc5After  = "cc5-b-after.ax"  // The header of B after B exits.
	cc5Tab    = "cc5-b-tab.ax"    // The tab of B after B exits.
)

// cc5Files are the evidence files that CC5Verdict reads.
var cc5Files = []string{cc5ListA, cc5OutA, cc5ListB, cc5OutB, cc5Before, cc5After, cc5Tab}

// The group titles of spec 17.3 (Orphans). The dot is U+00B7, as in extension/src/group.ts.
const (
	cc5Agent        = "agent · "
	cc5Disconnected = "disconnected · "
)

// cc5Row matches a row of uidrive list. Other lines, such as a message, are no row.
var cc5Row = regexp.MustCompile(`^\[[0-9]+\] role=`)

// CC5Verdict reads the evidence in dir and returns the one line of the claim, and
// whether it passed. nameB is the client name of B. A missing file gives its base name
// only (readEvidence).
func CC5Verdict(dir, nameB string) (string, bool) {
	files, reasons := readEvidence(dir, cc5Files)
	if len(reasons) == 0 {
		_, reasons = CC5LostReasons(files[cc5ListA], files[cc5OutA])
		reasons = append(reasons, CC5OrphanReasons(files[cc5ListB], files[cc5OutB],
			files[cc5Before], files[cc5After], files[cc5Tab], nameB)...)
	}
	return CC5Line(reasons), len(reasons) == 0
}

// CC5Line returns CC5 PASS with no reasons, else CC5 FAIL and the reasons. It is always
// one line.
func CC5Line(reasons []string) string { return claimLine("CC5", reasons) }

// CC5LostReasons checks the half of A: the first tab_list of A has group_lost first,
// once, with the tabs that the tab_open calls before it gave. It returns those tabs,
// sorted, and the reasons for a FAIL.
func CC5LostReasons(listA, outA []byte) (closed []int, reasons []string) {
	return lostReasons(listA, outA, "A")
}

// lostReasons is CC5LostReasons for the client who. CC7 checks its group close with it.
func lostReasons(list, out []byte, who string) (closed []int, reasons []string) {
	entries, err := readList(list)
	if err != nil {
		return nil, []string{"the list of " + who + " cannot be read: " + err.Error()}
	}
	at := slices.IndexFunc(entries, func(e listEntry) bool { return e.call() == "tab_list" })
	if at < 0 {
		return nil, []string{"no tab_list call in the list of " + who}
	}
	// The claim is the minimal payload: tab_list with no args.
	if _, ok := entries[at]["args"]; ok {
		reasons = append(reasons, "the tab_list call of "+who+" has args")
	}
	probe := readProbeOut(out)
	opens := 0
	for i, e := range entries[:at] {
		if e.call() != "tab_open" {
			continue
		}
		opens++
		block, why := cc5Open(probe, who, i+1)
		if why != "" {
			reasons = append(reasons, why)
			continue
		}
		closed = append(closed, *block.TabID)
	}
	if opens == 0 {
		reasons = append(reasons, "no tab_open call of "+who+" before its tab_list")
	}
	slices.Sort(closed)
	// The ids say something only when each tab_open gave a tab.
	whole := opens > 0 && len(closed) == opens

	step := at + 1
	block, why := cc5Result(probe, step)
	if why != "" {
		return closed, append(reasons, fmt.Sprintf("no result of the tab_list of %s at step %d: %s", who, step, why))
	}
	// A failure also carries events, so the checks of the events still run.
	if block.Code != "" {
		reasons = append(reasons, "the tab_list of "+who+" failed with "+block.Code)
	}
	if block.Events == nil {
		return closed, append(reasons, "the tab_list result of "+who+" has no events key")
	}
	events := *block.Events
	if len(events) == 0 {
		return closed, append(reasons, "the tab_list of "+who+" returned events: []")
	}
	if events[0].Name != proto.EventGroupLost {
		reasons = append(reasons, fmt.Sprintf("events[0] of the tab_list of %s is %s, want %s", who, events[0].Name, proto.EventGroupLost))
	} else if ids := slices.Sorted(slices.Values(events[0].TabIDs)); whole && !slices.Equal(ids, closed) {
		reasons = append(reasons, fmt.Sprintf("events[0].tab_ids of %s are %v, want the closed tabs %v", who, ids, closed))
	}
	n := 0
	for _, e := range events {
		if e.Name == proto.EventGroupLost {
			n++
		}
	}
	if n > 1 {
		reasons = append(reasons, fmt.Sprintf("%s %d times in the tab_list result of %s", proto.EventGroupLost, n, who))
	}
	return closed, reasons
}

// CC5OrphanReasons checks the half of B: B ended with exit 0 from its stdin close, its
// header read agent · <B> before and disconnected · <B> after, and the tab of its first
// tab_open is still in the strip. It returns the reasons for a FAIL.
func CC5OrphanReasons(listB, outB, before, after, tab []byte, nameB string) []string {
	var reasons []string
	out := readProbeOut(outB)
	title, why := cc5TitleB(listB, out)
	if why != "" {
		reasons = append(reasons, why)
	}
	if why := stdinExit(out, "B"); why != "" {
		reasons = append(reasons, why)
	}
	agent, gone := cc5Agent+nameB, cc5Disconnected+nameB
	// With no live title first, a read after the exit says nothing of the retitle.
	if !cc5Header(before, agent) {
		reasons = append(reasons, "no header "+agent+" before B exited, so the reads are no evidence")
	}
	switch {
	case cc5Header(after, agent):
		reasons = append(reasons, "the title of B reads "+agent+" after B exited")
	case !cc5Header(after, gone):
		reasons = append(reasons, "no title "+gone+" after B exited")
	}
	if title != "" && !slices.ContainsFunc(cc5Rows(tab), func(r string) bool { return strings.Contains(r, title) }) {
		reasons = append(reasons, "the tab "+title+" of B is not in the strip after B exited")
	}
	return reasons
}

// stdinExit returns why the probe of who did not end with exit 0 from its stdin close,
// or "". CC7 checks the exit of its first daemon with it.
func stdinExit(out probeOut, who string) string {
	switch end := out.end; {
	case end == nil:
		return "no end line of " + who
	case end.ExitCode != 0 || end.Signal != "":
		ended := fmt.Sprintf("exit %d", end.ExitCode)
		if end.Signal != "" {
			ended += " and signal " + end.Signal
		}
		return who + " ended with " + ended + ", want exit 0 from its stdin close"
	}
	return ""
}

// cc5TitleB returns the page title of the first tab_open of B, or why it has none.
func cc5TitleB(listB []byte, out probeOut) (string, string) {
	list, err := readList(listB)
	if err != nil {
		return "", "the list of B cannot be read: " + err.Error()
	}
	at := slices.IndexFunc(list, func(e listEntry) bool { return e.call() == "tab_open" })
	if at < 0 {
		return "", "no tab_open call in the list of B"
	}
	block, why := cc5Open(out, "B", at+1)
	if why == "" && block.Page.Title == "" {
		why = fmt.Sprintf("tab_open of B at step %d has no page title", at+1)
	}
	return block.Page.Title, why
}

// cc5Open returns the block of a tab_open step, or why it gave no tab. who names the client.
func cc5Open(out probeOut, who string, step int) (cc5Block, string) {
	block, why := cc5Result(out, step)
	if why == "" && block.Code != "" {
		why = block.Code
	}
	switch {
	case why != "":
		return cc5Block{}, fmt.Sprintf("tab_open of %s at step %d: %s", who, step, why)
	case block.TabID == nil:
		return cc5Block{}, fmt.Sprintf("tab_open of %s at step %d has no tab_id", who, step)
	}
	return block, ""
}

// cc5Event is one event of a result block.
type cc5Event struct {
	Name   string `json:"name"`
	TabIDs []int  `json:"tab_ids"`
}

// cc5Block is the part of a result block that the verdict reads. A nil Events is no
// events key.
type cc5Block struct {
	Events *[]cc5Event `json:"events"`
	Code   string      `json:"code"`
	TabID  *int        `json:"tab_id"`
	Page   struct {
		Title string `json:"title"`
	} `json:"page"`
}

// cc5Result returns the block of one step, or why it has none (probeOut.block).
func cc5Result(o probeOut, step int) (cc5Block, string) {
	var block cc5Block
	if why := o.block(step, &block); why != "" {
		return cc5Block{}, why
	}
	return block, ""
}

// cc5Rows returns the rows of a uidrive list.
func cc5Rows(ax []byte) []string {
	var rows []string
	for line := range strings.Lines(string(ax)) {
		if cc5Row.MatchString(line) {
			rows = append(rows, strings.TrimSuffix(line, "\n"))
		}
	}
	return rows
}

// cc5Header reports whether a group header row has text. A tab and the button of the
// saved group also carry the name, so the role is part of the check.
func cc5Header(ax []byte, text string) bool {
	return slices.ContainsFunc(cc5Rows(ax), func(r string) bool {
		return strings.Contains(r, "role=AXTabGroup ") && strings.Contains(r, text)
	})
}
