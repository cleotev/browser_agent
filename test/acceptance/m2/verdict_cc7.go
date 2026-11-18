package m2

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The verdict of chain claim CC7: lifecycle and teardown (T5, UC29, UC34, UC35). After
// each way that control ends, the next call works with full events or fails at once with
// the right code, and no group keeps a live title with no agent. cc7.sh walks the loop on
// one scratch Chrome and writes the folder $LBA_GATE_OUT/cc7, one folder for each part,
// in the order of the claim. testdata/cc7/pass holds a sample of each part:
//
//	cancel/  probe.json, probe.out, audit.jsonl
//	resume/  probe.json, probe.out, audit.jsonl, server.log
//	group/   probe.json, probe.out, audit.jsonl
//	drag/    probe.json, probe.out, audit.jsonl, windows-before.txt, windows-after.txt
//	host/    probe.json, probe.out, audit.jsonl, before.ax, after.ax
//	worker/  probe.json, probe.out, audit.jsonl, server.log, before.ax, after.ax
//	client/  first.json, first.out, second.json, second.out, audit.jsonl, gone.ax, after.ax
//	reload/  probe.json, probe.out, audit.jsonl, before.ax, after.ax
//
// probe.json and probe.out are the call list and the output of the probe of the part,
// audit.jsonl and server.log the lines that the part added to the audit log of the daemon
// and to the log of the test server, a .ax file the rows of a uidrive list of the group
// headers, and a windows file the rows of uidrive windows. A part that the script could
// not finish has fail.txt with its reason (cc4Failed), and the verdict reads nothing else
// of it. Each name here starts with CC7 or cc7, because each chain adds its own file.

// CC7Parts are the parts in the order of the claim: a Cancel, a Stop and Resume with a
// confirm open, a group close, a group drag, a port loss, a worker restart, a client
// exit, and an extension reload. The client of a part is CC7Prefix and its name, and both
// daemons of the part client have that name.
var CC7Parts = []string{"cancel", "resume", "group", "drag", "host", "worker", "client", "reload"}

const CC7Prefix = "cc7-"

// The evidence files of a part folder.
const (
	cc7Calls     = "probe.json"
	cc7Out       = "probe.out"
	cc7Audit     = "audit.jsonl"
	cc7Server    = "server.log"
	cc7BeforeAX  = "before.ax"          // The header of the group of the client before the part.
	cc7AfterAX   = "after.ax"           // The headers after the part.
	cc7GoneAX    = "gone.ax"            // The header of the first daemon of part client after its exit.
	cc7WinBefore = "windows-before.txt" // uidrive windows before the drag.
	cc7WinAfter  = "windows-after.txt"
	cc7First     = "first" // The two daemons of part client: first.json, first.out, ...
	cc7Second    = "second"
)

// CC7Files are the evidence files of each part.
var CC7Files = map[string][]string{
	"cancel": {cc7Calls, cc7Out, cc7Audit},
	"resume": {cc7Calls, cc7Out, cc7Audit, cc7Server},
	"group":  {cc7Calls, cc7Out, cc7Audit},
	"drag":   {cc7Calls, cc7Out, cc7Audit, cc7WinBefore, cc7WinAfter},
	"host":   {cc7Calls, cc7Out, cc7Audit, cc7BeforeAX, cc7AfterAX},
	"worker": {cc7Calls, cc7Out, cc7Audit, cc7Server, cc7BeforeAX, cc7AfterAX},
	"client": {cc7First + ".json", cc7First + ".out", cc7Second + ".json", cc7Second + ".out", cc7Audit, cc7GoneAX, cc7AfterAX},
	"reload": {cc7Calls, cc7Out, cc7Audit, cc7BeforeAX, cc7AfterAX},
}

// The save names of the call lists of cc7.sh. The verdict finds each step by its name.
const (
	cc7Tab    = "tab"    // The tab_open of the part.
	cc7Tab2   = "tab2"   // The second tab_open of part group.
	cc7Read   = "read"   // read_page: the attach of part cancel, the read after Resume.
	cc7Click  = "click"  // act click: the attach of part cancel, the click on Ask of part resume.
	cc7After  = "after"  // The act after the Cancel, and the browser_status after the tab_open of part group.
	cc7Next   = "next"   // The read_page after the refusal of part cancel, and after the answer of part resume.
	cc7Answer = "answer" // act dialog after Resume.
	cc7Status = "status" // browser_status: the group ids of a daemon.
	cc7Lost   = "lost"   // tab_list after the group close.
	cc7Open   = "open"   // tab_open after the group close.
	cc7List   = "list"   // tab_list before the drag.
	cc7Moved  = "moved"  // tab_list after the drag.
	cc7Old    = "old"    // The call on the old tab after a port loss or a worker restart.
)

const (
	// cc7CallMS is the limit of each call of the claim. Broken looks like a call that
	// hangs to the 30-second limit after a re-attach.
	cc7CallMS = 30_000
	// cc7ResumeMS is the limit of the read_page after Resume, and of a dialog_open at
	// once. The read with a confirm open attaches first and waits for the first-attach
	// commands up to cc7EnableLimitMS (spec 17.3, Dialogs, items 16 and 17), so a
	// dialog_open of that read may take this much more.
	cc7ResumeMS = 2_000
	// cc7EnableLimitMS is ENABLE_LIMIT_MS of extension/src/cdp.ts. A test pins the two.
	cc7EnableLimitMS = 3_000
	// cc7AskFix is the fix of a tab with the mark of a dialog that was open at a detach
	// (spec 17.3, Dialogs, item 7): act dialog cannot answer it.
	cc7AskFix = "Ask the user to answer the dialog in Chrome, then call again."
	// cc7Confirm is the report of dialog.html for an accepted confirm.
	cc7Confirm = "page=dialog&ev=confirm&v=true"
	// cc7MinWindowH is MIN_WINDOW_H of m1_lifecycle.sh: a popup or a hover card of
	// Chrome is no window of its own.
	cc7MinWindowH = 200
)

// cc7FirstAttach are the commands of each attach (ATTACH_COMMANDS of
// extension/src/cdp.ts). The call after a Cancel must send both again.
var cc7FirstAttach = []string{"Page.enable", "Target.setAutoAttach"}

// CC7Lines judges each part folder of the cc7 folder dir: one line CC7-<part> for each
// part, in order. notes are the facts that G2 records.
func CC7Lines(dir string) (lines, notes []string, pass bool) {
	pass = true
	for _, part := range CC7Parts {
		id := "CC7-" + part
		reasons, facts := cc7PartReasons(filepath.Join(dir, part), part)
		lines = append(lines, claimLine(id, reasons))
		pass = pass && len(reasons) == 0
		if len(facts) > 0 {
			notes = append(notes, id+": "+strings.Join(facts, ", "))
		}
	}
	return lines, notes, pass
}

// cc7Part is the evidence of one part, read.
type cc7Part struct {
	files  map[string][]byte
	audit  []auditCall
	client string
	facts  []string
}

// cc7Judges judge each part. Each returns the reasons for a FAIL, and adds its facts.
var cc7Judges = map[string]func(*cc7Part) []string{
	"cancel": cc7Cancel,
	"resume": cc7Resume,
	"group":  cc7Group,
	"drag":   cc7Drag,
	"host":   cc7Host,
	"worker": cc7Worker,
	"client": cc7Client,
	"reload": cc7Reload,
}

// cc7PartReasons judges one part folder: its own checks, then the time of each call.
func cc7PartReasons(dir, part string) (reasons, facts []string) {
	if why, failed := cc4Failed(dir); failed {
		return []string{why}, nil
	}
	files, reasons := readEvidence(dir, CC7Files[part])
	if len(reasons) > 0 {
		return reasons, nil
	}
	p := &cc7Part{files: files, audit: readAudit(files[cc7Audit]), client: CC7Prefix + part}
	reasons = cc7Judges[part](p)
	return append(reasons, cc7TimeReasons(p.audit, p.client)...), p.facts
}

// list reads the call list and the probe output of the files <name>.json and the probe
// output name, or returns why it cannot.
func (p *cc7Part) list(calls, out string) (callList, string) {
	l, err := readCallList(p.files[calls], p.files[out])
	if err != nil {
		return l, fmt.Sprintf("the call list %s cannot be read: %v", calls, err)
	}
	return l, ""
}

// fact adds one fact for G2.
func (p *cc7Part) fact(format string, args ...any) {
	p.facts = append(p.facts, fmt.Sprintf(format, args...))
}

// cc7Block is the part of a text block that the verdict reads.
type cc7Block struct {
	Events []cc7Event `json:"events"`
	Code   string     `json:"code"`
	Fix    string     `json:"fix"`
	TabID  *int       `json:"tab_id"`
	Page   struct {
		Items  []json.RawMessage `json:"items"`
		Dialog *struct {
			Type string `json:"type"`
		} `json:"dialog"`
	} `json:"page"`
	Result struct {
		Dialog string         `json:"dialog"`
		Group  []cc7GroupItem `json:"group"`
		Tabs   []struct {
			TabID int `json:"tab_id"`
		} `json:"tabs"`
	} `json:"result"`
}

// cc7Event is one event of a block.
type cc7Event struct {
	Name string `json:"name"`
}

// cc7GroupItem is one group item of browser_status. The daemon writes a null id for a
// group with no id (groupItem in internal/daemon), which is no id to compare.
type cc7GroupItem struct {
	ID     *int  `json:"id"`
	TabIDs []int `json:"tab_ids"`
}

// answer names the answer of a block: its code, or a result.
func (b cc7Block) answer() string {
	if b.Code == "" {
		return "a result"
	}
	return b.Code
}

// items reports whether the block is a result with page items.
func (b cc7Block) items() bool { return b.Code == "" && len(b.Page.Items) > 0 }

// cc7Step reads the block of a step with a save name. what names the step in a reason.
func cc7Step(l callList, save, what string, reasons *[]string) (cc7Block, bool) {
	var b cc7Block
	if why := l.block(save, &b); why != "" {
		*reasons = append(*reasons, what+": "+why)
		return b, false
	}
	return b, true
}

// cc7Opened checks a tab_open step and returns its tab id, or -1.
func cc7Opened(l callList, save, what string, reasons *[]string) int {
	b, ok := cc7Step(l, save, what, reasons)
	switch {
	case !ok:
		return -1
	case b.Code != "":
		*reasons = append(*reasons, what+" failed with "+b.Code)
	case b.TabID == nil:
		*reasons = append(*reasons, what+" has no tab_id")
	default:
		return *b.TabID
	}
	return -1
}

// cc7GroupOf returns the id of the group of a browser_status block that holds tab, or
// -1, and the ids of all its groups. A group with a null id counts in neither.
func cc7GroupOf(b cc7Block, tab int) (int, []int) {
	id, ids := -1, []int{}
	for _, g := range b.Result.Group {
		if g.ID == nil {
			continue
		}
		ids = append(ids, *g.ID)
		if slices.Contains(g.TabIDs, tab) {
			id = *g.ID
		}
	}
	return id, ids
}

// cc7Count returns how many events of name the call steps of a list have, in all.
func cc7Count(l callList, name string) int {
	n := 0
	for _, step := range l.steps {
		var b cc7Block
		if l.out.block(step, &b) != "" {
			continue
		}
		for _, e := range b.Events {
			if e.Name == name {
				n++
			}
		}
	}
	return n
}

// cc7Call returns the n-th call (from 0) of a tool of the client in the audit log.
func cc7Call(audit []auditCall, client, tool string, n int) (auditCall, bool) {
	for _, c := range audit {
		if c.Client != client || c.Tool != tool {
			continue
		}
		if n == 0 {
			return c, true
		}
		n--
	}
	return auditCall{}, false
}

// cc7TimeReasons applies the limit of the claim to each call of the client: each ends,
// and less than cc7CallMS after its start.
func cc7TimeReasons(audit []auditCall, client string) []string {
	var reasons []string
	seen := false
	for _, c := range audit {
		if c.Client != client {
			continue
		}
		seen = true
		switch {
		case c.End == nil:
			reasons = append(reasons, fmt.Sprintf("the %s of %s has no audit end line, so it did not end", c.Tool, client))
		case c.End.MS >= cc7CallMS:
			reasons = append(reasons, fmt.Sprintf("the %s of %s took %d ms, want less than %d", c.Tool, client, c.End.MS, cc7CallMS))
		}
	}
	if !seen {
		reasons = append(reasons, "no audit line of "+client)
	}
	return reasons
}

// cc7Cancel judges the Cancel (UC34, the Cancel half). The act after the Cancel returns
// debugger_detached, the part has that event once, and the call after the refusal
// attaches again with the first-attach commands and returns items.
func cc7Cancel(p *cc7Part) []string {
	l, why := p.list(cc7Calls, cc7Out)
	if why != "" {
		return []string{why}
	}
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	if b, ok := cc7Step(l, cc7Click, "the click that attaches", &reasons); ok && b.Code != "" {
		add("the click that attaches failed with %s", b.Code)
	}
	if b, ok := cc7Step(l, cc7After, "the act after the Cancel", &reasons); ok && b.Code != string(proto.CodeDebuggerDetached) {
		add("the act after the Cancel returned %s, want %s", b.answer(), proto.CodeDebuggerDetached)
	}
	if n := cc7Count(l, proto.EventDebuggerDetached); n != 1 {
		add("the calls of the part have %s %d times, want once after the Cancel", proto.EventDebuggerDetached, n)
	}
	if b, ok := cc7Step(l, cc7Next, "the read_page after the refusal", &reasons); ok && !b.items() {
		add("the read_page after the refusal returned %s with no items, want items", b.answer())
	}
	return append(reasons, cc7Reattach(p)...)
}

// cc7Reattach checks the audit end line of the call after the refusal of the Cancel:
// its cdp list has each first-attach command, so the call attached again in full.
func cc7Reattach(p *cc7Part) []string {
	i := slices.IndexFunc(p.audit, func(c auditCall) bool {
		return c.Client == p.client && c.End != nil && c.End.Code == string(proto.CodeDebuggerDetached)
	})
	if i < 0 {
		return []string{"no audit end line with " + string(proto.CodeDebuggerDetached) + ", so no call after the Cancel to judge"}
	}
	j := slices.IndexFunc(p.audit[i+1:], func(c auditCall) bool { return c.Client == p.client })
	if j < 0 {
		return []string{"no call after the " + string(proto.CodeDebuggerDetached) + " refusal in the audit log"}
	}
	next := p.audit[i+1+j]
	if next.End == nil {
		return nil // cc7TimeReasons names a call with no end.
	}
	var missing []string
	for _, method := range cc7FirstAttach {
		if !slices.Contains(next.End.CDP, method) {
			missing = append(missing, method)
		}
	}
	p.fact("cdp of the %s after the refusal: %v", next.Tool, next.End.CDP)
	switch len(missing) {
	case 0:
		return nil
	case len(cc7FirstAttach):
		return []string{fmt.Sprintf("the %s after the refusal has neither %s in its cdp list %v, so it did not attach again",
			next.Tool, strings.Join(cc7FirstAttach, " nor "), next.End.CDP)}
	}
	return []string{fmt.Sprintf("the %s after the refusal has no %s in its cdp list %v", next.Tool, strings.Join(missing, ", "), next.End.CDP)}
}

// cc7Resume judges a Stop with a confirm open, then Resume (UC33, UC34). The read_page
// after Resume returns dialog_open or items in time. act dialog answers the confirm, or,
// with the mark of spec 17.3 (Dialogs, item 7), returns dialog_open with its fix at once,
// and the script answers the confirm as the person would. Either way the page reports the
// accepted confirm, and the read after it returns items.
func cc7Resume(p *cc7Part) []string {
	l, why := p.list(cc7Calls, cc7Out)
	if why != "" {
		return []string{why}
	}
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	if b, ok := cc7Step(l, cc7Click, "the click on Ask", &reasons); ok && (b.Code != "" || b.Result.Dialog != "confirm") {
		add("the click on Ask returned %s with dialog %q, want the confirm open before the Stop", b.answer(), b.Result.Dialog)
	}
	if b, ok := cc7Step(l, cc7Read, "the read_page after Resume", &reasons); ok {
		limit := cc7ResumeMS
		switch {
		case b.items():
		case b.Code == string(proto.CodeDialogOpen) && (b.Page.Dialog == nil || b.Page.Dialog.Type == "confirm"):
			limit += cc7EnableLimitMS
		default:
			add("the read_page after Resume returned %s, want %s with the confirm, or items", b.answer(), proto.CodeDialogOpen)
		}
		reasons = append(reasons, cc7Within(p, "read_page", 0, "the read_page after Resume", b.answer(), limit)...)
	}
	if b, ok := cc7Step(l, cc7Answer, "the act dialog after Resume", &reasons); ok {
		switch {
		case b.Code == "":
			p.fact("act dialog answered the confirm")
		case b.Code == string(proto.CodeDialogOpen) && b.Fix == cc7AskFix:
			p.fact("act dialog returned %s with the fix of the mark, and uidrive answered the confirm", b.Code)
			reasons = append(reasons, cc7Within(p, "act", 1, "the act dialog after Resume", b.Code, cc7ResumeMS)...)
		default:
			add("the act dialog after Resume returned %s with the fix %q, want a result, or %s with the fix %q",
				b.answer(), b.Fix, proto.CodeDialogOpen, cc7AskFix)
		}
	}
	if !reported(readReports(p.files[cc7Server]), cc7Confirm) {
		add("the server log has no %s, so the confirm got no answer", cc7Confirm)
	}
	if b, ok := cc7Step(l, cc7Next, "the read_page after the answer", &reasons); ok && !b.items() {
		add("the read_page after the answer returned %s with no items, want items", b.answer())
	}
	return reasons
}

// cc7Within checks the time of the n-th call of a tool of the part client in the audit
// log against a limit, and adds the time as a fact.
func cc7Within(p *cc7Part, tool string, n int, what, answer string, limit int) []string {
	c, ok := cc7Call(p.audit, p.client, tool, n)
	switch {
	case !ok:
		return []string{"no audit line of " + what}
	case c.End == nil:
		return nil // cc7TimeReasons names a call with no end.
	}
	p.fact("%s: %s in %d ms", what, answer, c.End.MS)
	if c.End.MS >= int64(limit) {
		return []string{fmt.Sprintf("%s returned %s in %d ms, want less than %d", what, answer, c.End.MS, limit)}
	}
	return nil
}

// cc7Group judges a group close (T5, UC2). The tab_list after it starts with group_lost
// (the check of CC5), and the next tab_open gets a group with a new id.
func cc7Group(p *cc7Part) []string {
	l, why := p.list(cc7Calls, cc7Out)
	if why != "" {
		return []string{why}
	}
	_, reasons := lostReasons(p.files[cc7Calls], p.files[cc7Out], p.client)
	before, okBefore := cc7Step(l, cc7Status, "the browser_status before the close", &reasons)
	tab := cc7Opened(l, cc7Open, "the tab_open after the close", &reasons)
	after, okAfter := cc7Step(l, cc7After, "the browser_status after the tab_open", &reasons)
	_, old := cc7GroupOf(before, -1)
	if okBefore && len(old) == 0 {
		reasons = append(reasons, "the browser_status before the close lists no group, so a new id says nothing")
	}
	if !okAfter || tab < 0 || len(old) == 0 {
		return reasons
	}
	id, _ := cc7GroupOf(after, tab)
	p.fact("group %v, then %d", old, id)
	switch {
	case id < 0:
		reasons = append(reasons, fmt.Sprintf("the browser_status after the tab_open has no group with tab %d", tab))
	case slices.Contains(old, id):
		reasons = append(reasons, fmt.Sprintf("the tab_open after the close got group %d, the closed group, want a new group id", id))
	}
	return reasons
}

// cc7Drag judges a group drag to another window: the tab_list after it has no
// group_lost and the same tabs. The windows prove the move, so no event is no evidence
// unless a window came.
func cc7Drag(p *cc7Part) []string {
	l, why := p.list(cc7Calls, cc7Out)
	if why != "" {
		return []string{why}
	}
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	if n1, n2 := cc7BigWindows(p.files[cc7WinBefore]), cc7BigWindows(p.files[cc7WinAfter]); n2 <= n1 {
		add("%s has %d big windows and %s %d, so the drag moved the group to no other window", cc7WinAfter, n2, cc7WinBefore, n1)
	} else {
		p.fact("windows %d, then %d", n1, n2)
	}
	before, ok1 := cc7Step(l, cc7List, "the tab_list before the drag", &reasons)
	after, ok2 := cc7Step(l, cc7Moved, "the tab_list after the drag", &reasons)
	if ok1 && (before.Code != "" || len(before.Result.Tabs) == 0) {
		add("the tab_list before the drag returned %s with no tabs, so a list after it says nothing", before.answer())
	}
	if !ok2 {
		return reasons
	}
	if after.Code != "" {
		add("the tab_list after the drag failed with %s", after.Code)
	}
	if n := cc7Count(l, proto.EventGroupLost); n > 0 {
		add("the calls of the part have %s %d times, want none after a drag", proto.EventGroupLost, n)
	}
	if ids, want := cc7TabIDs(after), cc7TabIDs(before); ok1 && !slices.Equal(ids, want) {
		add("the tab_list after the drag lists %v, want %v as before it", ids, want)
	}
	return reasons
}

// cc7TabIDs returns the sorted tab ids of a tab_list block.
func cc7TabIDs(b cc7Block) []int {
	ids := []int{}
	for _, t := range b.Result.Tabs {
		ids = append(ids, t.TabID)
	}
	slices.Sort(ids)
	return ids
}

// cc7BigWindows counts the rows of uidrive windows that are a window of their own: on
// screen, in layer 0, and at least cc7MinWindowH high.
func cc7BigWindows(rows []byte) int {
	n := 0
	for line := range strings.Lines(string(rows)) {
		var h float64
		f := strings.Fields(line)
		if !slices.Contains(f, "layer=0") || !slices.Contains(f, "onscreen=true") {
			continue
		}
		for _, field := range f {
			if v, ok := strings.CutPrefix(field, "h="); ok {
				_, _ = fmt.Sscan(v, &h)
			}
		}
		if h >= cc7MinWindowH {
			n++
		}
	}
	return n
}

// cc7Host judges a port loss: the old tab gives unknown_tab, and the group of the client
// reads disconnected (UC29).
func cc7Host(p *cc7Part) []string { return cc7Orphan(p, "the port loss") }

// cc7Worker judges a worker restart that keeps the session store, as cc7Host, and UC35:
// the act on a ref of the old worker gives unknown_tab, and no input reached the page.
func cc7Worker(p *cc7Part) []string {
	reasons := cc7Orphan(p, "the worker restart")
	for _, r := range readReports(p.files[cc7Server]) {
		if r.Get("page") == "buttons" && (r.Get("ev") == "mousedown" || r.Get("ev") == "mouseup") {
			reasons = append(reasons, "buttons.html reported "+r.Get("ev")+" after the worker restart, so the act reached a node")
			break
		}
	}
	return reasons
}

// cc7Orphan checks the call on the old tab after an end of control, and the header of the
// group of the client before and after it.
func cc7Orphan(p *cc7Part, what string) []string {
	l, why := p.list(cc7Calls, cc7Out)
	if why != "" {
		return []string{why}
	}
	var reasons []string
	cc7Opened(l, cc7Tab, "the tab_open before "+what, &reasons)
	if b, ok := cc7Step(l, cc7Old, "the call on the old tab after "+what, &reasons); ok && b.Code != string(proto.CodeUnknownTab) {
		reasons = append(reasons, fmt.Sprintf("the call on the old tab after %s returned %s, want %s", what, b.answer(), proto.CodeUnknownTab))
	}
	return append(reasons, cc7Titles(p, cc7BeforeAX, cc7AfterAX, what)...)
}

// cc7Titles checks that the header of the client read agent in the before file and
// disconnected, and not agent, in the after file.
func cc7Titles(p *cc7Part, before, after, what string) []string {
	agent := cc5Agent + p.client
	var reasons []string
	// With no live title first, a read after says nothing of the retitle.
	if !cc5Header(p.files[before], agent) {
		reasons = append(reasons, fmt.Sprintf("no header %s in %s, so the reads are no evidence", agent, before))
	}
	if why := cc7Retitled(p, after, what); why != "" {
		reasons = append(reasons, why)
	}
	return reasons
}

// cc7Retitled checks that the header of the client reads disconnected, and not agent, in
// a read after what. It returns why not, or "".
func cc7Retitled(p *cc7Part, file, what string) string {
	agent, gone := cc5Agent+p.client, cc5Disconnected+p.client
	switch {
	case cc5Header(p.files[file], agent):
		return fmt.Sprintf("the group of %s still reads %s after %s", p.client, agent, what)
	case !cc5Header(p.files[file], gone):
		return fmt.Sprintf("no header %s after %s", gone, what)
	}
	return ""
}

// cc7Client judges a client exit and a new daemon with the same name (UC29). The group of
// the first reads disconnected after its exit, and the new daemon gets a new agent group
// with a new id.
func cc7Client(p *cc7Part) []string {
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	first, why := p.list(cc7First+".json", cc7First+".out")
	if why != "" {
		return []string{why}
	}
	second, why := p.list(cc7Second+".json", cc7Second+".out")
	if why != "" {
		return []string{why}
	}
	tab1 := cc7Opened(first, cc7Tab, "the tab_open of the first daemon", &reasons)
	b1, ok1 := cc7Step(first, cc7Status, "the browser_status of the first daemon", &reasons)
	switch end := first.out.end; {
	case end == nil:
		add("no end line of the first daemon")
	case end.ExitCode != 0 || end.Signal != "":
		add("the first daemon ended with exit %d and signal %q, want exit 0 from its stdin close", end.ExitCode, end.Signal)
	}
	tab2 := cc7Opened(second, cc7Tab, "the tab_open of the new daemon", &reasons)
	b2, ok2 := cc7Step(second, cc7Status, "the browser_status of the new daemon", &reasons)
	g1, _ := cc7GroupOf(b1, tab1)
	g2, _ := cc7GroupOf(b2, tab2)
	switch {
	case !ok1 || !ok2 || tab1 < 0 || tab2 < 0:
	case g1 < 0 || g2 < 0:
		add("no group of a tab: group %d of tab %d, then group %d of tab %d", g1, tab1, g2, tab2)
	case g1 == g2:
		add("the new daemon got group %d of the first, want a new group", g2)
	default:
		p.fact("group %d, then %d", g1, g2)
	}
	agent, gone := cc5Agent+p.client, cc5Disconnected+p.client
	if why := cc7Retitled(p, cc7GoneAX, "the exit of the first daemon"); why != "" {
		add("%s", why)
	}
	if !cc5Header(p.files[cc7AfterAX], agent) || !cc5Header(p.files[cc7AfterAX], gone) {
		add("%s does not have both a header %s for the new daemon and %s for the first", cc7AfterAX, agent, gone)
	}
	return reasons
}

// cc7Reload judges an extension reload. The read comes before any call after the reload,
// so no client has a tab in the new worker, and a title agent · <name> has no live client.
func cc7Reload(p *cc7Part) []string {
	var reasons []string
	agent, gone := cc5Agent+p.client, cc5Disconnected+p.client
	if !cc5Header(p.files[cc7BeforeAX], agent) {
		reasons = append(reasons, fmt.Sprintf("no header %s in %s, so the reads are no evidence", agent, cc7BeforeAX))
	}
	for _, r := range cc4Rows(p.files[cc7AfterAX]) {
		if r.role != "AXTabGroup" {
			continue
		}
		for _, text := range r.texts() {
			if strings.Contains(text, cc5Agent) {
				reasons = append(reasons, fmt.Sprintf("the group %q keeps the title %swith no live client after the reload", strings.TrimSpace(text), cc5Agent))
			}
		}
	}
	if !cc5Header(p.files[cc7AfterAX], gone) {
		reasons = append(reasons, fmt.Sprintf("no header %s after the reload", gone))
	}
	return reasons
}
