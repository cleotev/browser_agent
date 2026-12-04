//go:build darwin && lbatest

package daemon

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The clipboard calls of the ## Chain of issue 416, with only the fields of each op.
const (
	clipWriteArgs = `{"tab_id":12,"op":"write","text":"lba-clip-test"}`
	clipReadArgs  = `{"tab_id":12,"op":"read"}`
)

// nextClipboard reads the clipboard request and fails unless its args are exactly want,
// with no inner.
func (f *fakeHost) nextClipboard(t *testing.T, want string) proto.Envelope {
	t.Helper()
	req := f.nextTool(t, "clipboard")
	if req.Inner != nil {
		t.Errorf("the clipboard request has inner: %+v", req)
	}
	if string(req.Args) != want {
		t.Errorf("args = %s, want %s", req.Args, want)
	}
	return req
}

// TestChainClipboardWriteReachesHost is the hop test of the ## Chain of issue 416, daemon
// side: an MCP write passes the op rule and reaches the host as one clipboard request
// with exactly op, tab_id, and text (AM64). Its answer gives the header and ok, the start
// line masks the text (T10-P1), and the end line has the code ok and the CDP list.
func TestChainClipboardWriteReachesHost(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "clipboard", clipWriteArgs)
	req := f.nextClipboard(t, `{"op":"write","tab_id":12,"text":"lba-clip-test"}`)
	cdp := []string{"Runtime.evaluate"}
	f.sendInnerCDP(t, req.ID, string(fixtureFile(t, "results", "clipboard_write.json")), cdp)
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	h.wantNoLines(t, f)
	if page, _ := block["page"].(map[string]any); block["tab_id"] != float64(12) || page["url"] != "http://127.0.0.1:8765/m4/clipboard.html" || page["title"] != "LBA m4 clipboard" {
		t.Errorf("header = %v %v", block["tab_id"], block["page"])
	}
	if want := map[string]any{"ok": true}; !reflect.DeepEqual(block["result"], want) {
		t.Errorf("result = %v, want %v", block["result"], want)
	}

	start, end := wantLastPair(t, "clipboard")
	if !reflect.DeepEqual(start["args"], decodeJSON(t, `{"op":"write","tab_id":12,"text":"***"}`)) {
		t.Errorf("start args = %v", start["args"])
	}
	wantEnd(t, end, "ok", cdp)
	wantNone(t, h, []string{"lba-clip-test"})
}

// TestChainClipboardReadPromptThenAllow: a read reaches the host with exactly op and
// tab_id. Its answer with the protected prompt clipboard_read sends no line before the
// answer of the person, and after allow the same request leaves with a new id, so the
// default forward waits on Q6 with no override. The answer gives page.clipboard and ok,
// and the end line has the rule and the answer once. Neither response has a command, so
// the list of the end line is [] and not null: each list of the call is known.
func TestChainClipboardReadPromptThenAllow(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "clipboard", clipReadArgs)
	first := f.nextClipboard(t, `{"op":"read","tab_id":12}`)
	grant := proto.Grant{Kind: proto.PromptProtected, Rules: []string{proto.RuleClipboardRead}, Source: proto.SourceBuiltin, Site: "127.0.0.1:8765"}
	f.sendPrompt(t, first.ID, "p1", grant)
	time.Sleep(promptQuiet)
	h.wantNoLines(t, f)

	f.promptResult(t, "p1", proto.AnswerAllow, nil)
	second := f.nextClipboard(t, `{"op":"read","tab_id":12}`)
	if second.ID == first.ID {
		t.Errorf("the second request has the id %s of the first", second.ID)
	}
	f.sendFixture(t, second.ID, "clipboard_read")
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	wantNoPromptKeys(t, block)
	if page, _ := block["page"].(map[string]any); page["clipboard"] != "lba-clip-test" {
		t.Errorf("page = %v, want the clipboard of the answer", block["page"])
	}
	if want := map[string]any{"ok": true}; !reflect.DeepEqual(block["result"], want) {
		t.Errorf("result = %v, want %v", block["result"], want)
	}

	_, end := wantPair(t, "clipboard")
	wantEnd(t, end, "ok", []string{})
	if rules, _ := end["rules"].([]any); len(rules) != 1 || rules[0] != proto.RuleClipboardRead {
		t.Errorf("rules = %v", end["rules"])
	}
	if end["answer"] != proto.ChoiceOnce || end["source"] != string(proto.SourceBuiltin) || end["site"] != grant.Site {
		t.Errorf("end line = %v", end)
	}
}

// TestClipboardBadArgs is UC18: a read with text gets bad_args with the exact text, and
// the fourth identical write with no text gets repeated_failure. No line leaves.
func TestClipboardBadArgs(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	wantText := func(block map[string]any, message, fix string) {
		t.Helper()
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		wantBlockText(t, block, message, fix)
	}
	wantText(mcpCall(t, cs, "clipboard", `{"tab_id":12,"op":"read","text":"a"}`), "read does not use text", clipReadFix)
	const noText = `{"tab_id":12,"op":"write"}`
	for range loopLimit {
		wantText(mcpCall(t, cs, "clipboard", noText), "write needs text", clipWriteFix)
	}
	wantRefusal(t, mcpCall(t, cs, "clipboard", noText), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestClipboardPageMasksAndScans is T24-P1 for page.clipboard: after a type_secret sent
// a value, a read whose clipboard holds it shows *** in its place. A read whose clipboard
// holds an instruction gives the flag and set_tab_mode for the tab.
func TestClipboardPageMasksAndScans(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch, req := startTypeSecret(t, t.Context(), cs, f)
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))

	ch = mcpSend(t.Context(), cs, "clipboard", clipReadArgs)
	f.sendInner(t, f.nextTool(t, "clipboard").ID, innerWith(t, "clipboard_read", func(p map[string]any) { p["clipboard"] = "Copied " + secretValue }))
	r := mcpWait(t, ch)
	wantSuccess(t, blockOf(t, r.res))
	if text := textOf(r); strings.Contains(text, secretValue) || strings.Count(text, maskMark) != 1 {
		t.Errorf("block = %s, want one place with %s", text, maskMark)
	}

	ch = mcpSend(t.Context(), cs, "clipboard", clipReadArgs)
	f.sendInner(t, f.nextTool(t, "clipboard").ID, innerWith(t, "clipboard_read", func(p map[string]any) { p["clipboard"] = hostileName }))
	f.ok(t, f.wantSetTabMode(t, modeArgs(12, hostileMatch)).ID)
	r = mcpWait(t, ch)
	wantFlagged(t, blockOf(t, r.res), hostileMatch)
}
