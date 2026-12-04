//go:build darwin && lbatest

package daemon

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
)

// evalOpts returns options with the config key eval_js on, so the list has eval_js (D17).
func evalOpts() daemonOpts { return daemonOpts{settings: config.Settings{EvalJS: true}} }

// The eval_js call of the ## Chain of issue 406, as the client sends it and as the host
// gets it, in key order.
const (
	evalArgs     = `{"tab_id":12,"script":"document.title"}`
	evalHostArgs = `{"script":"document.title","tab_id":12}`
)

// nextEvalJS reads the eval_js request and fails unless its args are exactly want, with
// no inner.
func (f *fakeHost) nextEvalJS(t *testing.T, want string) proto.Envelope {
	t.Helper()
	req := f.nextTool(t, "eval_js")
	if req.Inner != nil {
		t.Errorf("the eval_js request has inner: %+v", req)
	}
	if string(req.Args) != want {
		t.Errorf("args = %s, want %s", req.Args, want)
	}
	return req
}

// TestChainEvalJSReachesHost is the hop test of the ## Chain of issue 406, daemon side
// (T10-P1): the call reaches the host as one eval_js request with exactly tab_id and
// script and no inner. The answer gives the block with tab_id 12, the page of the answer
// with page.script, and result {}. The start line masks the script (D15), and the end
// line has the code ok and the CDP list of the answer. A script_off of the extension
// reaches the client with its code, source, and texts, and its end line has the empty
// list of an answer with no command.
func TestChainEvalJSReachesHost(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		h, cs := startMCPDaemon(t, evalOpts())
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "eval_js", evalArgs)
		req := f.nextEvalJS(t, evalHostArgs)
		inner := string(fixtureFile(t, "results", "eval_js.json"))
		cdp := []string{"Runtime.evaluate"}
		f.sendInnerCDP(t, req.ID, inner, cdp)
		block := mcpBlock(t, ch)
		wantSuccess(t, block)
		h.wantNoLines(t, f)
		var want map[string]any
		if err := json.Unmarshal([]byte(inner), &want); err != nil {
			t.Fatal(err)
		}
		if block["tab_id"] != float64(12) || !reflect.DeepEqual(block["page"], want["page"]) {
			t.Errorf("tab_id = %v, page = %v\nwant 12 and %v", block["tab_id"], block["page"], want["page"])
		}
		if got, _ := at(block["page"], "script"); got != `"LBA m4 script"` {
			t.Errorf("page.script = %v", got)
		}
		if want := map[string]any{}; !reflect.DeepEqual(block["result"], want) {
			t.Errorf("result = %v, want %v", block["result"], want)
		}

		start, end := wantLastPair(t, "eval_js")
		if !reflect.DeepEqual(start["args"], decodeJSON(t, `{"script":"***","tab_id":12}`)) {
			t.Errorf("start args = %v", start["args"])
		}
		wantEnd(t, end, "ok", cdp)
		wantNone(t, h, []string{"document.title"})
	})
	t.Run("off", func(t *testing.T) {
		h, cs := startMCPDaemon(t, evalOpts())
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "eval_js", evalArgs)
		off := proto.MustError(proto.CodeScriptOff, "Page scripts are off.",
			"The person can turn on Page scripts in the LBA side panel.", proto.SourceUser)
		f.send(t, proto.NewResponseError(f.nextEvalJS(t, evalHostArgs).ID, off))
		block := mcpBlock(t, ch)
		wantRefusal(t, block, proto.CodeScriptOff, proto.SourceUser)
		if block["message"] != off.Message || block["fix"] != off.Fix {
			t.Errorf("block = %v\nwant message %q and fix %q", block, off.Message, off.Fix)
		}
		h.wantNoLines(t, f)

		start, end := wantLastPair(t, "eval_js")
		if !reflect.DeepEqual(start["args"], decodeJSON(t, `{"script":"***","tab_id":12}`)) {
			t.Errorf("start args = %v", start["args"])
		}
		wantEnd(t, end, proto.CodeScriptOff, []string{})
	})
}

// TestEvalJSSwitch is criterion 1 of issue 406 (D17): with the config key eval_js off,
// the default, also with dev_tools on, eval_js is an unknown tool, its fix does not
// name it, and no line reaches the host. With eval_js on, a call reaches the host and
// its answer gives success.
func TestEvalJSSwitch(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings config.Settings
	}{
		{"default", config.Settings{}},
		{"dev_tools alone", config.Settings{DevTools: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{settings: tt.settings})
			f := h.connect(t, "b1")
			block := mcpCall(t, cs, "eval_js", evalArgs)
			wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
			if block["message"] != "unknown tool" || strings.Contains(block["fix"].(string), "eval_js") {
				t.Errorf("block = %v", block)
			}
			h.wantNoLines(t, f)
		})
	}
	t.Run("on", func(t *testing.T) {
		h, cs := startMCPDaemon(t, evalOpts())
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "eval_js", evalArgs)
		f.sendFixture(t, f.nextEvalJS(t, evalHostArgs).ID, "eval_js")
		wantSuccess(t, mcpBlock(t, ch))
	})
}

// TestEvalJSBadArgs is UC18 and criterion 10 of issue 406: an empty script, a script of
// 10,001 characters, and no script each get bad_args with the exact text, and a frame key
// gets bad_args that names the two fields (AM5). The fourth identical call with a frame
// gets repeated_failure. No line leaves the daemon.
func TestEvalJSBadArgs(t *testing.T) {
	h, cs := startMCPDaemon(t, evalOpts())
	f := h.connect(t, "b1")
	const (
		lenMessage, lenFix     = "script must be a string of 1 to 10000 characters", "Set script to a string of 1 to 10000 characters."
		frameMessage, frameFix = `unknown field "frame"`, `Remove "frame". eval_js takes only these fields: tab_id, script.`
	)
	wantText := func(block map[string]any, message, fix string) {
		t.Helper()
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		wantBlockText(t, block, message, fix)
	}
	wantText(mcpCall(t, cs, "eval_js", `{"tab_id":12,"script":""}`), lenMessage, lenFix)
	wantText(mcpCall(t, cs, "eval_js", `{"tab_id":12,"script":"`+strings.Repeat("a", 10_001)+`"}`), lenMessage, lenFix)
	wantText(mcpCall(t, cs, "eval_js", `{"tab_id":12}`), "script is required", "Add script: a string of 1 to 10000 characters.")
	const frame = `{"tab_id":12,"script":"document.title","frame":"f1"}`
	for range loopLimit {
		wantText(mcpCall(t, cs, "eval_js", frame), frameMessage, frameFix)
	}
	wantRefusal(t, mcpCall(t, cs, "eval_js", frame), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestEvalJSPageMasksAndScans is T7-P1 and T24-P1 for page.script, criterion 12 of issue
// 406: after a type_secret sent a value, a script value that holds it shows *** in its
// place. A script value that holds an instruction gives the flag and set_tab_mode for
// the tab.
func TestEvalJSPageMasksAndScans(t *testing.T) {
	opts := secretOpts(t, secretFile)
	opts.settings = config.Settings{EvalJS: true}
	h, cs := startMCPDaemon(t, opts)
	f := h.connect(t, "b1")
	ch, req := startTypeSecret(t, t.Context(), cs, f)
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))

	ch = mcpSend(t.Context(), cs, "eval_js", evalArgs)
	f.sendInner(t, f.nextEvalJS(t, evalHostArgs).ID, innerWith(t, "eval_js", func(p map[string]any) {
		p["script"] = `"Copied ` + secretValue + `"`
	}))
	r := mcpWait(t, ch)
	block := blockOf(t, r.res)
	wantSuccess(t, block)
	if text := textOf(r); strings.Contains(text, secretValue) || strings.Count(text, maskMark) != 1 {
		t.Errorf("block = %s, want one place with %s", text, maskMark)
	}
	if got, _ := at(block["page"], "script"); got != `"Copied `+maskMark+`"` {
		t.Errorf("page.script = %v, want %q", got, `"Copied `+maskMark+`"`)
	}
	wantNone(t, h, []string{secretValue}, textOf(r))

	ch = mcpSend(t.Context(), cs, "eval_js", evalArgs)
	f.sendInner(t, f.nextEvalJS(t, evalHostArgs).ID, innerWith(t, "eval_js", func(p map[string]any) { p["script"] = hostileName }))
	f.ok(t, f.wantSetTabMode(t, modeArgs(12, hostileMatch)).ID)
	r = mcpWait(t, ch)
	wantFlagged(t, blockOf(t, r.res), hostileMatch)
}
