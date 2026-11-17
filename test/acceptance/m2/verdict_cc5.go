// The verdict of chain claim CC5: the client learns of a group that the person closed,
// and the person sees the group of an exited client as disconnected (T5, UC29).
// cc5.sh saves the evidence of a live run, and the tool cc5verdict reads it with this
// file. TestChainGroupLost runs the half of A on real daemon output. Each name here
// starts with CC5 or cc5, because each chain adds its own file to this package.

package m2

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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

// CC5Files are the evidence files that CC5Verdict reads.
var CC5Files = []string{cc5ListA, cc5OutA, cc5ListB, cc5OutB, cc5Before, cc5After, cc5Tab}

// The group titles of spec 17.3 (Orphans). The dot is U+00B7, as in extension/src/group.ts.
const (
	cc5Agent        = "agent · "
	cc5Disconnected = "disconnected · "
	cc5GroupLost    = "group_lost"
	cc5Unread       = "a block that cannot be read"
)

// cc5Row matches a row of uidrive list. Other lines, such as a message, are no row.
var cc5Row = regexp.MustCompile(`^\[[0-9]+\] role=`)

// CC5Verdict reads the evidence in dir and returns the one line of the claim, and
// whether it passed. nameB is the client name of B. A missing file gives its base name
// only, because the line can reach a committed table.
func CC5Verdict(dir, nameB string) (string, bool) {
	files := map[string][]byte{}
	var reasons []string
	for _, name := range CC5Files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			reasons = append(reasons, "no file "+name)
		case err != nil:
			reasons = append(reasons, "cannot read the file "+name)
		}
		files[name] = data
	}
	if len(reasons) == 0 {
		_, reasons = CC5LostReasons(files[cc5ListA], files[cc5OutA])
		reasons = append(reasons, CC5OrphanReasons(files[cc5ListB], files[cc5OutB],
			files[cc5Before], files[cc5After], files[cc5Tab], nameB)...)
	}
	return CC5Line(reasons), len(reasons) == 0
}

// CC5Line returns CC5 PASS with no reasons, else CC5 FAIL and the reasons. It is always
// one line.
func CC5Line(reasons []string) string {
	if len(reasons) == 0 {
		return "CC5 PASS"
	}
	return "CC5 FAIL " + strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.Join(reasons, "; "))
}

// CC5LostReasons checks the half of A: the first tab_list of A has group_lost first,
// once, with the tabs that the tab_open calls before it gave. It returns those tabs,
// sorted, and the reasons for a FAIL.
func CC5LostReasons(listA, outA []byte) (closed []int, reasons []string) {
	list, err := cc5ReadList(listA)
	if err != nil {
		return nil, []string{"the list of A cannot be read: " + err.Error()}
	}
	at := slices.IndexFunc(list, func(e cc5Entry) bool { return e.call() == "tab_list" })
	if at < 0 {
		return nil, []string{"no tab_list call in the list of A"}
	}
	// The claim is the minimal payload: tab_list with no args.
	if _, ok := list[at]["args"]; ok {
		reasons = append(reasons, "the tab_list call of A has args")
	}
	out := cc5ReadOut(outA)
	opens := 0
	for i, e := range list[:at] {
		if e.call() != "tab_open" {
			continue
		}
		opens++
		block, why := cc5Open(out, "A", i+1)
		if why != "" {
			reasons = append(reasons, why)
			continue
		}
		closed = append(closed, *block.TabID)
	}
	if opens == 0 {
		reasons = append(reasons, "no tab_open call of A before its tab_list")
	}
	slices.Sort(closed)
	// The ids say something only when each tab_open gave a tab.
	whole := opens > 0 && len(closed) == opens

	step := at + 1
	block, why := out.result(step)
	switch {
	case why == cc5Unread:
		return closed, append(reasons, fmt.Sprintf("the tab_list of A at step %d gave %s", step, why))
	case why != "":
		return closed, append(reasons, fmt.Sprintf("no result of the tab_list of A at step %d: %s", step, why))
	}
	// A failure also carries events, so the checks of the events still run.
	if block.Code != "" {
		reasons = append(reasons, "the tab_list of A failed with "+block.Code)
	}
	if block.Events == nil {
		return closed, append(reasons, "the tab_list result of A has no events key")
	}
	events := *block.Events
	if len(events) == 0 {
		return closed, append(reasons, "the tab_list of A returned events: []")
	}
	if events[0].Name != cc5GroupLost {
		reasons = append(reasons, fmt.Sprintf("events[0] of the tab_list of A is %s, want %s", events[0].Name, cc5GroupLost))
	} else if ids := slices.Sorted(slices.Values(events[0].TabIDs)); whole && !slices.Equal(ids, closed) {
		reasons = append(reasons, fmt.Sprintf("events[0].tab_ids of A are %v, want the closed tabs %v", ids, closed))
	}
	if n := len(slices.DeleteFunc(slices.Clone(events), func(e cc5Event) bool { return e.Name != cc5GroupLost })); n > 1 {
		reasons = append(reasons, fmt.Sprintf("%s %d times in the tab_list result of A", cc5GroupLost, n))
	}
	return closed, reasons
}

// CC5OrphanReasons checks the half of B: B ended with exit 0 from its stdin close, its
// header read agent · <B> before and disconnected · <B> after, and the tab of its first
// tab_open is still in the strip. It returns the reasons for a FAIL.
func CC5OrphanReasons(listB, outB, before, after, tab []byte, nameB string) []string {
	var reasons []string
	out := cc5ReadOut(outB)
	title, why := cc5TitleB(listB, out)
	if why != "" {
		reasons = append(reasons, why)
	}
	switch end := out.end; {
	case end == nil:
		reasons = append(reasons, "no end line of B")
	case end.ExitCode != 0 || end.Signal != "":
		ended := fmt.Sprintf("exit %d", end.ExitCode)
		if end.Signal != "" {
			ended += " and signal " + end.Signal
		}
		reasons = append(reasons, "B ended with "+ended+", want exit 0 from its stdin close")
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

// cc5TitleB returns the page title of the first tab_open of B, or why it has none.
func cc5TitleB(listB []byte, out cc5Out) (string, string) {
	list, err := cc5ReadList(listB)
	if err != nil {
		return "", "the list of B cannot be read: " + err.Error()
	}
	at := slices.IndexFunc(list, func(e cc5Entry) bool { return e.call() == "tab_open" })
	if at < 0 {
		return "", "no tab_open call in the list of B"
	}
	block, why := cc5Open(out, "B", at+1)
	if why == "" && block.Page.Title == "" {
		why = fmt.Sprintf("tab_open of B at step %d has no page title", at+1)
	}
	return block.Page.Title, why
}

// cc5Open returns the block of a tab_open step, or why it gave no tab. who is A or B.
func cc5Open(out cc5Out, who string, step int) (cc5Block, string) {
	block, why := out.result(step)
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

// cc5Entry is one entry of a call list. A map keeps the difference between no args
// and empty args.
type cc5Entry map[string]json.RawMessage

// call returns the tool of a call entry. A wait has none.
func (e cc5Entry) call() string {
	var name string
	_ = json.Unmarshal(e["call"], &name) // A wait has no call key.
	return name
}

func cc5ReadList(list []byte) ([]cc5Entry, error) {
	var entries []cc5Entry
	err := json.Unmarshal(list, &entries)
	return entries, err
}

// cc5OutLine is one line of the probe output.
type cc5OutLine struct {
	Step     int     `json:"step"`
	Kind     string  `json:"kind"`
	Status   string  `json:"status"`
	Text     *string `json:"text"`
	ExitCode int     `json:"exit_code"`
	Signal   string  `json:"signal"`
}

// cc5Out is the probe output of one client: the line of each call step, and the end line.
type cc5Out struct {
	steps map[int]cc5OutLine
	end   *cc5OutLine
}

// cc5ReadOut reads the probe output. The line of a step is its first call line that is
// not a wait. A line that does not parse is skipped: only the last line can be cut.
func cc5ReadOut(out []byte) cc5Out {
	o := cc5Out{steps: map[int]cc5OutLine{}}
	for raw := range bytes.Lines(out) {
		var l cc5OutLine
		if json.Unmarshal(raw, &l) != nil {
			continue
		}
		switch {
		case l.Kind == "end" && o.end == nil:
			o.end = &l
		case l.Kind == "call" && l.Status != "waiting":
			if _, seen := o.steps[l.Step]; !seen {
				o.steps[l.Step] = l
			}
		}
	}
	return o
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

// result returns the block of one step. The string is empty for a result, else what
// the step has: no line, the status of its line, or cc5Unread.
func (o cc5Out) result(step int) (cc5Block, string) {
	l, ok := o.steps[step]
	switch {
	case !ok:
		return cc5Block{}, "no line"
	case l.Status != "result" || l.Text == nil:
		return cc5Block{}, "status " + l.Status
	}
	var block cc5Block
	if json.Unmarshal([]byte(*l.Text), &block) != nil {
		return cc5Block{}, cc5Unread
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
