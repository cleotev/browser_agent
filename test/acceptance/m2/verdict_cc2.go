package m2

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The verdict of chain claim CC2: a click that opens a confirm returns at once with the
// dialog, and an act dialog answer reaches the page (UC16). cc2.sh writes the evidence
// folder $LBA_GATE_OUT/cc2, and testdata/cc2/<case> holds the same files:
//
//	calls.json   the call list of the client, as the probe read it
//	probe.out    the probe output of the client
//	audit.jsonl  the lines that the run added to the audit log of the daemon
//	server.log   the lines that the run added to the log of the test server
const (
	CC2Pass   = "CC2 PASS"
	CC2Client = "cc2-dialog" // The client name of cc2.sh. Its audit lines carry it.

	CC2CallsFile  = "calls.json"
	CC2ProbeFile  = "probe.out"
	CC2AuditFile  = "audit.jsonl"
	CC2ServerFile = "server.log"

	// CC2ClickMS is the limit of the claim on the click that opens the confirm, in ms.
	// The daemon measures the call from its start line to its end line.
	CC2ClickMS = 2000

	// The answer to the prompt, and the fix of a navigate that meets a beforeunload
	// dialog (spec 17.3, Dialogs, item 6).
	CC2PromptText  = "LBA-PROMPT-1"
	CC2NavigateFix = "Call act with action dialog, then call navigate again."
)

// The save names of the steps that the verdict judges. cc2.sh gives each of these steps
// its name in the save key of the call list, and the verdict finds the step by it, so
// the two cannot drift. The finds also save the result that the click after them reads.
const (
	cc2AskFind      = "ask"
	cc2AskClick     = "ask_click"
	cc2AskRead      = "ask_read"   // read_page between the click and the answer.
	cc2AskAnswer    = "ask_answer" // The minimal payload: tab_id, action, accept.
	cc2AskAfter     = "ask_after"  // read_page after the answer.
	cc2PromptClick  = "prompt_click"
	cc2PromptAnswer = "prompt_answer"
	cc2AlertClick   = "alert_click"
	cc2AlertAnswer  = "alert_answer"
	cc2Leave        = "leave" // navigate to nav_target.html after Arm leave.
)

// cc2Files are the evidence files that CC2Verdict reads.
var cc2Files = []string{CC2CallsFile, CC2ProbeFile, CC2AuditFile, CC2ServerFile}

// cc2Click is a click that opens a dialog and the answer to it: the save names, the
// button, and the type and message of the dialog, the fixed strings of
// test/pages/m2/dialog.html.
type cc2Click struct{ save, answer, button, dialog, message string }

// cc2Clicks are the clicks of the list, Ask first.
var cc2Clicks = []cc2Click{
	{cc2AskClick, cc2AskAnswer, "Ask", "confirm", "LBA-CONFIRM-1"},
	{cc2PromptClick, cc2PromptAnswer, "Prompt", "prompt", "LBA-PROMPT-ASK"},
	{cc2AlertClick, cc2AlertAnswer, "Alert", "alert", "LBA-ALERT-1"},
}

// cc2Reports are the reports of dialog.html that the answers must cause, as key and
// value pairs of the query, after page=dialog.
var cc2Reports = [][]string{
	{"ev", "confirm", "v", "true"},
	{"ev", "prompt", "v", CC2PromptText},
	{"ev", "alert"},
}

// CC2Verdict reads the evidence folder dir and returns the one line of the claim, and
// whether it passed. A missing file gives its base name only, because the line can
// reach a committed table.
func CC2Verdict(dir string) (string, bool) {
	files := map[string][]byte{}
	var reasons []string
	for _, name := range cc2Files {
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
		reasons = CC2Reasons(files[CC2CallsFile], files[CC2ProbeFile], files[CC2AuditFile], files[CC2ServerFile])
	}
	return CC2Line(reasons), len(reasons) == 0
}

// CC2Line returns CC2 PASS with no reasons, else CC2 FAIL and the reasons. It is always
// one line.
func CC2Line(reasons []string) string { return claimLine("CC2", reasons) }

// cc2Run is the evidence of one run, read.
type cc2Run struct {
	list    []listEntry
	steps   map[string]int // Step numbers, from 1, by save name.
	out     probeOut
	audit   []auditCall
	reports []url.Values
}

// cc2Block is the part of a text block that the verdict reads. A success of act has
// result.dialog and page.dialog.message; a dialog_open has code, fix, and page.dialog
// with type and message.
type cc2Block struct {
	Code string `json:"code"`
	Fix  string `json:"fix"`
	Page struct {
		Matches []struct {
			Ref string `json:"ref"`
		} `json:"matches"`
		Dialog struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"dialog"`
	} `json:"page"`
	Result struct {
		Dialog string `json:"dialog"`
	} `json:"result"`
}

// CC2Reasons returns the reasons of a CC2 FAIL from the four evidence files, in the
// order of the claim. No reasons is CC2 PASS.
func CC2Reasons(calls, probe, auditLog, serverLog []byte) []string {
	list, err := readList(calls)
	if err != nil {
		return []string{"the call list cannot be read: " + err.Error()}
	}
	r := cc2Run{list: list, steps: map[string]int{}, out: readProbeOut(probe), audit: readAudit(auditLog), reports: readReports(serverLog)}
	for i, e := range list {
		if save := e.text("save"); save != "" {
			r.steps[save] = i + 1
		}
	}
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	keep := func(why string) {
		if why != "" {
			reasons = append(reasons, why)
		}
	}

	// The confirm first, then the read while it is open, the answer, and the read after
	// it, then Prompt and Alert. A dialog_open must name the dialog of the claim, because
	// a mark with no dialog also gives dialog_open (spec 17.3, Dialogs, item 16).
	keep(r.click(cc2Clicks[0]))
	switch b, why := r.result(cc2AskRead); {
	case why != "":
		add("the read_page before the answer: %s", why)
	case b.Code != string(proto.CodeDialogOpen):
		add("the read_page before the answer returned %s, want %s", cc2Code(b), proto.CodeDialogOpen)
	case b.Page.Dialog.Type != "confirm":
		add("the read_page before the answer returned %s with dialog %q, want confirm", proto.CodeDialogOpen, b.Page.Dialog.Type)
	}
	keep(r.payload())
	keep(r.answered(cc2Clicks[0]))
	switch b, why := r.result(cc2AskAfter); {
	case why != "":
		add("the read_page after the answer: %s", why)
	case b.Code == string(proto.CodeDialogOpen):
		add("%s stays after the answer: the read_page after it returned it", proto.CodeDialogOpen)
	case b.Code != "":
		add("the read_page after the answer failed with %s", b.Code)
	}
	for _, c := range cc2Clicks[1:] {
		keep(r.click(c))
		keep(r.answered(c))
	}

	for _, pairs := range cc2Reports {
		if !reported(r.reports, append([]string{"page", "dialog"}, pairs...)...) {
			add("the server log has no page=dialog&%s", cc2Query(pairs))
		}
	}

	switch b, why := r.result(cc2Leave); {
	case why != "":
		add("the navigate after Arm leave: %s", why)
	case b.Code != string(proto.CodeDialogOpen):
		add("the navigate after Arm leave returned %s, want %s", cc2Code(b), proto.CodeDialogOpen)
	case b.Page.Dialog.Type != "beforeunload":
		add("the navigate after Arm leave returned %s with dialog %q, want beforeunload", proto.CodeDialogOpen, b.Page.Dialog.Type)
	case b.Fix != CC2NavigateFix:
		add("the navigate after Arm leave has the fix %q, want %q", b.Fix, CC2NavigateFix)
	}
	return reasons
}

// result returns the block of the step with a save name, or why it has none.
func (r cc2Run) result(save string) (cc2Block, string) {
	step, ok := r.steps[save]
	if !ok {
		return cc2Block{}, "no step " + save + " in the call list"
	}
	var b cc2Block
	if why := r.out.block(step, &b); why != "" {
		return cc2Block{}, fmt.Sprintf("%s at step %d", why, step)
	}
	return b, ""
}

// click checks one click that opens a dialog, and the time of the click on Ask. It
// returns why it fails, or "".
func (r cc2Run) click(c cc2Click) string {
	b, why := r.result(c.save)
	switch {
	case why != "":
		return fmt.Sprintf("the click on %s: %s", c.button, why)
	case b.Code != "":
		return fmt.Sprintf("the click on %s ended with %s", c.button, b.Code)
	case b.Result.Dialog != c.dialog || b.Page.Dialog.Message != c.message:
		return fmt.Sprintf("the click on %s returned dialog %q with page.dialog.message %q, want %s with %s",
			c.button, b.Result.Dialog, b.Page.Dialog.Message, c.dialog, c.message)
	case c.save == cc2AskClick:
		return r.clickTime()
	}
	return ""
}

// answered checks that the answer to the dialog of a click succeeded. The server log
// shows what reached the page.
func (r cc2Run) answered(c cc2Click) string {
	switch b, why := r.result(c.answer); {
	case why != "":
		return fmt.Sprintf("the answer to the %s: %s", c.dialog, why)
	case b.Code != "":
		return fmt.Sprintf("the answer to the %s failed with %s", c.dialog, b.Code)
	}
	return ""
}

// clickTime checks the time of the click on Ask in the audit log: the call of this
// client with the ref that the find of Ask gave. It returns why it fails, or "".
func (r cc2Run) clickTime() string {
	find, why := r.result(cc2AskFind)
	if why != "" || len(find.Page.Matches) == 0 {
		return "no ref from the find of Ask, so no time of the click"
	}
	ref := find.Page.Matches[0].Ref
	i := slices.IndexFunc(r.audit, func(c auditCall) bool {
		return c.Client == CC2Client && c.Tool == "act" && c.arg("action") == "click" && c.arg("ref") == ref
	})
	switch {
	case i < 0:
		return "no audit line of the click on Ask (" + ref + ")"
	case !r.audit[i].Ended:
		return "no audit end line of the click on Ask"
	case r.audit[i].MS >= CC2ClickMS:
		return fmt.Sprintf("the click on Ask took %d ms, want less than %d", r.audit[i].MS, CC2ClickMS)
	}
	return ""
}

// payload checks the minimal payload of the claim: the answer to the confirm sends
// tab_id, action dialog, and accept true, and nothing else.
func (r cc2Run) payload() string {
	step, ok := r.steps[cc2AskAnswer]
	if !ok {
		return "" // result names the missing step.
	}
	var args map[string]json.RawMessage
	_ = json.Unmarshal(r.list[step-1]["args"], &args)
	keys := slices.Sorted(maps.Keys(args))
	e := listEntry(args)
	if r.list[step-1].call() != "act" || !slices.Equal(keys, []string{"accept", "action", "tab_id"}) ||
		e.text("action") != "dialog" || string(args["accept"]) != "true" {
		return fmt.Sprintf("the answer to the confirm sends %s %s, want act with only tab_id, action dialog, and accept true",
			r.list[step-1].call(), r.list[step-1]["args"])
	}
	return ""
}

// cc2Code names the answer of a step: its code, or a result.
func cc2Code(b cc2Block) string {
	if b.Code == "" {
		return "a result"
	}
	return b.Code
}

// cc2Query writes pairs as a query, in their order.
func cc2Query(pairs []string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, pairs[i]+"="+pairs[i+1])
	}
	return strings.Join(parts, "&")
}
