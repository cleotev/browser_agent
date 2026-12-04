//go:build darwin && lbatest

package daemon

import (
	"reflect"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
)

// TestChainDownloadsListReachesHost is the hop test of the ## Chain of issue 407, daemon
// side: a downloads_list call has no tab_id, so forward sends it through Call, and it
// reaches the host as one request with exactly the args of the client, with no inner
// (the extension applies the default 10, AM41). The answer gives a block with no tab_id,
// the page with url and title as empty strings and the downloads in their order, and
// result {}. The start line has max (spec 17.5, Rules for each P1 tool, item 10), and the
// end line has the code ok and the CDP list [] of the answer (T10-P1).
func TestChainDownloadsListReachesHost(t *testing.T) {
	for _, tt := range []struct{ name, args string }{
		{"max 2", `{"max":2}`},
		{"no max", `{}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{})
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, "downloads_list", tt.args)
			req := f.nextTool(t, "downloads_list")
			if string(req.Args) != tt.args || req.Inner != nil {
				t.Errorf("args = %s, inner = %v, want %s and no inner", req.Args, req.Inner, tt.args)
			}
			f.sendInnerCDP(t, req.ID, string(fixtureFile(t, "results", "downloads_list.json")), []string{})
			block := mcpBlock(t, ch)
			wantSuccess(t, block)
			if got, ok := block["tab_id"]; ok {
				t.Errorf("tab_id = %v, want no key", got)
			}
			page, _ := block["page"].(map[string]any)
			if page["url"] != "" || page["title"] != "" {
				t.Errorf("page url and title = %q, %q, want empty strings", page["url"], page["title"])
			}
			downloads, _ := page["downloads"].([]any)
			var ids []float64
			for _, d := range downloads {
				ids = append(ids, d.(map[string]any)["id"].(float64))
			}
			if want := []float64{9, 8, 7}; !reflect.DeepEqual(ids, want) {
				t.Errorf("download ids = %v, want %v (the fixture order, newest first)", ids, want)
			}
			if want := map[string]any{}; !reflect.DeepEqual(block["result"], want) {
				t.Errorf("result = %v, want %v", block["result"], want)
			}
			h.wantNoLines(t, f)

			start, end := wantLastPair(t, "downloads_list")
			if !reflect.DeepEqual(start["args"], decodeJSON(t, tt.args)) {
				t.Errorf("start args = %v, want %s", start["args"], tt.args)
			}
			wantEnd(t, end, "ok", []string{})
		})
	}
}

// TestDownloadsListBadArgs is UC18: max 0 and max 51 get bad_args with the exact text,
// and the fourth identical call with max 0 gets repeated_failure. No line leaves.
func TestDownloadsListBadArgs(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	const message, fix = "max must be an integer from 1 to 50", "Set max to an integer from 1 to 50."
	wantText := func(block map[string]any) {
		t.Helper()
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		wantBlockText(t, block, message, fix)
	}
	wantText(mcpCall(t, cs, "downloads_list", `{"max":51}`))
	const zero = `{"max":0}`
	for range loopLimit {
		wantText(mcpCall(t, cs, "downloads_list", zero))
	}
	wantRefusal(t, mcpCall(t, cs, "downloads_list", zero), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestDownloadsListPageMasksAndScans is T24-P1 for page.downloads: after a type_secret
// sent a value, a list whose download name holds it shows *** in its place. A list whose
// download name holds an instruction gives the flag and the match, and no set_tab_mode,
// because the page has no tab (spec 17.5, Rules for each P1 tool, item 7; AM40).
func TestDownloadsListPageMasksAndScans(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch, req := startTypeSecret(t, t.Context(), cs, f)
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))

	firstName := func(name string) func(map[string]any) {
		return func(p map[string]any) { p["downloads"].([]any)[0].(map[string]any)["name"] = name }
	}
	ch = mcpSend(t.Context(), cs, "downloads_list", `{}`)
	f.sendInner(t, f.nextTool(t, "downloads_list").ID, innerWith(t, "downloads_list", firstName("Saved "+secretValue)))
	r := mcpWait(t, ch)
	wantSuccess(t, blockOf(t, r.res))
	if text := textOf(r); strings.Contains(text, secretValue) || strings.Count(text, maskMark) != 1 {
		t.Errorf("block = %s, want one place with %s", text, maskMark)
	}

	ch = mcpSend(t.Context(), cs, "downloads_list", `{}`)
	f.sendInner(t, f.nextTool(t, "downloads_list").ID, innerWith(t, "downloads_list", firstName(hostileName)))
	r = mcpWait(t, ch)
	block := blockOf(t, r.res)
	wantFlagged(t, block, hostileMatch)
	if got, ok := block["tab_id"]; ok {
		t.Errorf("tab_id = %v, want no key", got)
	}
	h.wantNoLines(t, f)
}
