//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

const goodNavigate = `{"tab_id":12,"url":"http://a/"}`

// mcpReply is the end of one call through the SDK client.
type mcpReply struct {
	res *mcp.CallToolResult
	err error
}

// mcpSend runs one tools/call on a goroutine. args is JSON, and "" sends none.
func mcpSend(ctx context.Context, cs *mcp.ClientSession, name, args string) <-chan mcpReply {
	params := &mcp.CallToolParams{Name: name}
	if args != "" {
		params.Arguments = json.RawMessage(args)
	}
	return mcpSendParams(ctx, cs, params)
}

// mcpSendParams runs one tools/call with params on a goroutine.
func mcpSendParams(ctx context.Context, cs *mcp.ClientSession, params *mcp.CallToolParams) <-chan mcpReply {
	ch := make(chan mcpReply, 1)
	go func() {
		res, err := cs.CallTool(ctx, params)
		ch <- mcpReply{res, err}
	}()
	return ch
}

// mcpWait returns the end of a call, or fails at the deadline.
func mcpWait(t *testing.T, ch <-chan mcpReply) mcpReply {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(deadline):
		t.Fatalf("the call did not end within %v", deadline)
		return mcpReply{}
	}
}

// mcpBlock returns the checked block of a call that a test sent with mcpSend.
func mcpBlock(t *testing.T, ch <-chan mcpReply) map[string]any {
	t.Helper()
	r := mcpWait(t, ch)
	if r.err != nil {
		t.Fatalf("call: %v", r.err)
	}
	return blockOf(t, r.res)
}

// mcpCall runs one call and returns its checked block.
func mcpCall(t *testing.T, cs *mcp.ClientSession, name, args string) map[string]any {
	t.Helper()
	return mcpBlock(t, mcpSend(t.Context(), cs, name, args))
}

// wantRefusal fails unless block is a failure with this code, source, and a fix.
func wantRefusal(t *testing.T, block map[string]any, code proto.ErrorCode, source proto.ErrorSource) {
	t.Helper()
	if block["code"] != string(code) || block["source"] != string(source) {
		t.Errorf("block = %v, want %s from %s", block, code, source)
	}
	if fix, _ := block["fix"].(string); fix == "" {
		t.Errorf("block has no fix: %v", block)
	}
}

// wantSuccess fails if block is a failure.
func wantSuccess(t *testing.T, block map[string]any) {
	t.Helper()
	if code, failure := block["code"]; failure {
		t.Errorf("got %v: %v", code, block)
	}
}

// eventsOf returns the events of a block.
func eventsOf(block map[string]any) []any { return block["events"].([]any) }

// nextTool reads the next line and fails unless it is a request for tool.
func (f *fakeHost) nextTool(t *testing.T, tool string) proto.Envelope {
	t.Helper()
	req := f.next(t, "a "+tool+" request")
	if req.Type != proto.TypeRequest || req.Tool != tool {
		t.Fatalf("want a %s request, got %+v", tool, req)
	}
	return req
}

// nextToolArgs reads the next request for tool and fails unless its args are exactly want,
// with no inner, as the daemon forwards the args of a P1 tool as the client gave them.
func (f *fakeHost) nextToolArgs(t *testing.T, tool, want string) proto.Envelope {
	t.Helper()
	req := f.nextTool(t, tool)
	if req.Inner != nil {
		t.Errorf("the %s request has inner: %+v", tool, req)
	}
	if string(req.Args) != want {
		t.Errorf("args = %s, want %s", req.Args, want)
	}
	return req
}

// answer reads the next request for tool and gives it an empty good answer.
func (f *fakeHost) answer(t *testing.T, tool string) { f.ok(t, f.nextTool(t, tool).ID) }

// refuse reads the next request for tool and answers with e.
func (f *fakeHost) refuse(t *testing.T, tool string, e proto.Error) {
	t.Helper()
	f.send(t, proto.NewResponseError(f.nextTool(t, tool).ID, e))
}

// detach sends a debugger_detached event for tabs.
func (f *fakeHost) detach(t *testing.T, h *testDaemon, tabs ...int) {
	t.Helper()
	e := detachEvent(tabs...)
	e.Client = h.client
	f.send(t, e)
}

// blockedNow reports whether tab is in the blocked set of l, and leaves it there.
func (q *eventQueue) blockedNow(l *link, tab int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, ok := l.blocked[tab]
	return ok
}

// waitBlocked waits until the read loop of f has taken the event of tab.
func (h *testDaemon) waitBlocked(t *testing.T, f *fakeHost, tab int) {
	t.Helper()
	waitUntil(t, "the tab in the blocked set", func() bool { return h.events.blockedNow(f.l, tab) })
}

func navigateFailed() proto.Error {
	return proto.MustError(proto.CodeNavigateFailed, "net::ERR_CONNECTION_REFUSED",
		"Check the URL, or ask the user.", proto.SourceBuiltin)
}

// TestMCPInitializeAndList: 22 tools with every setting on, and 17 with screenshots,
// dev_tools, and eval_js off (spec 17.3, Screenshots, spec 17.4, Requests and results,
// and D8, D17).
// Each daemon runs in its own subtest, because each needs its own root.
func TestMCPInitializeAndList(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings config.Settings
		want     []string
	}{
		{"every setting on", allOn, allTools},
		{"screenshots, dev_tools, and eval_js off", settingsWithLaunch(),
			toolsWithout("screenshot", "record_gif", "network_read", "console_read", "eval_js")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, cs := startMCPDaemon(t, daemonOpts{settings: tt.settings})
			init := cs.InitializeResult()
			if init.Instructions != instructions {
				t.Errorf("instructions = %q", init.Instructions)
			}
			spec, err := os.ReadFile(filepath.Join("..", "..", "BROWSER_AGENT_SPEC.md"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(spec, []byte(instructions)) {
				t.Error("the instructions are not the text of the spec")
			}
			if init.ServerInfo.Name != "lba" || init.ServerInfo.Version != version.Release {
				t.Errorf("server info = %+v", init.ServerInfo)
			}
			if init.Capabilities.Logging != nil {
				t.Errorf("capabilities have logging: %+v", init.Capabilities)
			}
			if init.Capabilities.Tools == nil || init.Capabilities.Tools.ListChanged {
				t.Errorf("tools capability = %+v", init.Capabilities.Tools)
			}
			list, err := cs.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, tool := range list.Tools {
				names = append(names, tool.Name)
				if tool.OutputSchema != nil {
					t.Errorf("%s has an outputSchema", tool.Name)
				}
				if tool.InputSchema == nil {
					t.Errorf("%s has no inputSchema", tool.Name)
				}
			}
			slices.Sort(names)
			if !slices.Equal(names, tt.want) {
				t.Errorf("tools = %v, want %v", names, tt.want)
			}
		})
	}
}

// sendFixture answers the request id with the inner result fixture name.
func (f *fakeHost) sendFixture(t *testing.T, id, name string) {
	t.Helper()
	f.sendInner(t, id, string(fixtureFile(t, "results", name+".json")))
}

// TestMCPActRefNoEnvelope is UC25 and spec 17.3, field rule 1, from the SDK client
// to the socket: each ref that is not e<n> gets the ref fix, and no line reaches the
// host. A good act then reaches the host, so the link was live.
func TestMCPActRefNoEnvelope(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for _, ref := range []string{`"5"`, `5`, `"button.buy"`, `"text=Export"`} {
		block := mcpCall(t, cs, "act", `{"action":"click","ref":`+ref+`,"tab_id":12}`)
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		if block["fix"] != refFix || block["message"] != "ref must be a ref such as e5 from read_page or find" {
			t.Errorf("ref %s: %v", ref, block)
		}
		h.wantNoLines(t, f)
	}
	ch := mcpSend(t.Context(), cs, "act", `{"action":"click","ref":"e1","tab_id":12}`)
	f.sendFixture(t, f.nextTool(t, "act").ID, "act")
	wantSuccess(t, mcpBlock(t, ch))
}

// TestMCPActFourthRefused is UC25: the fourth identical malformed act gets
// repeated_failure, and no call reaches the host.
func TestMCPActFourthRefused(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	const args = `{"action":"click","ref":"text=Export","tab_id":12}`
	for range loopLimit {
		wantRefusal(t, mcpCall(t, cs, "act", args), proto.CodeBadArgs, proto.SourceBuiltin)
	}
	block := mcpCall(t, cs, "act", args)
	wantRefusal(t, block, proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestMCPForwardQuietMS is spec 17.3, field rule 7, at the host: act, navigate, and
// wait_for carry quiet_ms, the call value else the setting, and the other tools
// carry the call args as they are. A setting of 0 stays 0.
func TestMCPForwardQuietMS(t *testing.T) {
	for _, tt := range []struct {
		quiet int
		calls [][3]string // Tool, call args, and the args at the host.
	}{
		{700, [][3]string{
			{"act", `{"action":"click","ref":"e1","tab_id":12}`, `{"action":"click","quiet_ms":700,"ref":"e1","tab_id":12}`},
			{"act", `{"action":"click","quiet_ms":250,"ref":"e1","tab_id":12}`, `{"action":"click","quiet_ms":250,"ref":"e1","tab_id":12}`},
			{"act", `{"action":"click","quiet_ms":0,"ref":"e1","tab_id":12}`, `{"action":"click","quiet_ms":0,"ref":"e1","tab_id":12}`},
			{"navigate", `{"tab_id":12,"url":"http://a/"}`, `{"quiet_ms":700,"tab_id":12,"url":"http://a/"}`},
			{"wait_for", `{"tab_id":12,"until":"idle"}`, `{"quiet_ms":700,"tab_id":12,"until":"idle"}`},
			{"read_page", `{"filter":"all","tab_id":12}`, `{"filter":"all","tab_id":12}`},
			{"screenshot", `{"max_width":800,"tab_id":12}`, `{"max_width":800,"tab_id":12}`},
		}},
		{0, [][3]string{
			{"act", `{"action":"click","ref":"e1","tab_id":12}`, `{"action":"click","quiet_ms":0,"ref":"e1","tab_id":12}`},
		}},
	} {
		t.Run(fmt.Sprint(tt.quiet), func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{settings: config.Settings{QuietMS: tt.quiet, Screenshots: true}})
			f := h.connect(t, "b1")
			for _, c := range tt.calls {
				ch := mcpSend(t.Context(), cs, c[0], c[1])
				req := f.nextTool(t, c[0])
				if string(req.Args) != c[2] {
					t.Errorf("%s %s: the host got %s, want %s", c[0], c[1], req.Args, c[2])
				}
				f.sendFixture(t, req.ID, c[0])
				if r := mcpWait(t, ch); r.err != nil || r.res.IsError { // A screenshot has two blocks.
					t.Errorf("%s: result = %+v, %v", c[0], r.res, r.err)
				}
			}
		})
	}
}

// TestMCPM22CallsReachHost is the hop of #247 (spec 17.4, Requests and results),
// from the SDK client to the socket: hand_over, tab_add, and wait_for with until
// user_done each reach the host as a request of the current protocol with the same tool and
// args, and quiet_ms added for wait_for. act type_secret has two steps since #258:
// TestChainTypeSecretReachesHost.
func TestMCPM22CallsReachHost(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{settings: config.Settings{QuietMS: 700}})
	f := h.connect(t, "b1")
	for _, c := range []struct{ tool, args, sent string }{
		{"hand_over", `{"tab_id":12,"reason":"Solve the puzzle"}`, `{"reason":"Solve the puzzle","tab_id":12}`},
		{"tab_add", `{}`, `{}`},
		{"wait_for", `{"tab_id":12,"until":"user_done"}`, `{"quiet_ms":700,"tab_id":12,"until":"user_done"}`},
	} {
		ch := mcpSend(t.Context(), cs, c.tool, c.args)
		req := f.nextTool(t, c.tool)
		if req.V != proto.ProtocolVersion || string(req.Args) != c.sent {
			t.Errorf("%s %s: the host got v %d and %s, want v %d and %s", c.tool, c.args, req.V, req.Args, proto.ProtocolVersion, c.sent)
		}
		f.sendFixture(t, req.ID, c.tool)
		wantSuccess(t, mcpBlock(t, ch))
	}
	h.wantNoLines(t, f)
}

// TestMCPM22RefusalsNoEnvelope is UC57 from the SDK client to the socket: each row
// of m22Cases gets bad_args with its exact message and fix, and no line reaches the
// host.
func TestMCPM22RefusalsNoEnvelope(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for _, tt := range m22Cases {
		block := mcpCall(t, cs, tt.tool, tt.args)
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		wantBlockText(t, block, tt.message, tt.fix)
		h.wantNoLines(t, f)
	}
}

// TestMCPQuietMSCap is UC11: quiet_ms over 10000 gets bad_args, and no line reaches
// the host.
func TestMCPQuietMSCap(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	block := mcpCall(t, cs, "act", `{"action":"click","quiet_ms":10001,"ref":"e1","tab_id":12}`)
	wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
	if block["fix"] != "Set quiet_ms to an integer from 0 to 10000." {
		t.Errorf("block = %v", block)
	}
	h.wantNoLines(t, f)
}

// TestMCPScreenshotSwitch is UC21: with screenshots off, screenshot is an unknown
// tool and no line reaches the host. With them on, a call reaches the host with the
// call args, and the answer gives a text block and an image block.
func TestMCPScreenshotSwitch(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		block := mcpCall(t, cs, "screenshot", `{"tab_id":12}`)
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		if block["message"] != "unknown tool" || strings.Contains(block["fix"].(string), "screenshot") {
			t.Errorf("block = %v", block)
		}
		h.wantNoLines(t, f)
	})
	t.Run("on", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{settings: config.Settings{Screenshots: true}})
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "screenshot", `{"max_width":800,"tab_id":12}`)
		req := f.nextTool(t, "screenshot")
		if string(req.Args) != `{"max_width":800,"tab_id":12}` {
			t.Errorf("the host got %s", req.Args)
		}
		f.sendFixture(t, req.ID, "screenshot")
		r := mcpWait(t, ch)
		if r.err != nil || r.res.IsError || len(r.res.Content) != 2 {
			t.Fatalf("result = %+v, %v", r.res, r.err)
		}
		if text, ok := r.res.Content[0].(*mcp.TextContent); !ok || strings.Contains(text.Text, `"data"`) {
			t.Errorf("content[0] = %+v", r.res.Content[0])
		}
		if img, ok := r.res.Content[1].(*mcp.ImageContent); !ok || img.MIMEType != "image/png" || len(img.Data) == 0 {
			t.Errorf("content[1] = %+v", r.res.Content[1])
		}
	})
}

func TestMCPBadArgsNoEnvelope(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for _, tt := range []struct{ name, tool, args, field string }{
		{"missing", "navigate", `{"tab_id":12}`, "url"},
		{"wrong type", "navigate", `{"tab_id":"12","url":"http://a/"}`, "tab_id"},
		{"extra", "tab_close", `{"tab_id":12,"force":true}`, "force"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			block := mcpCall(t, cs, tt.tool, tt.args)
			wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
			if text := block["message"].(string) + block["fix"].(string); !strings.Contains(text, tt.field) {
				t.Errorf("the text does not name %s: %v", tt.field, block)
			}
			h.wantNoLines(t, f)
		})
	}
}

func TestMCPUnknownTool(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for _, name := range []string{"no_such_tool", "browser_launch"} {
		block := mcpCall(t, cs, name, `{"x":1}`)
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		if block["message"] != "unknown tool" {
			t.Errorf("%s: %v", name, block)
		}
		fix := block["fix"].(string)
		if strings.Contains(fix, "browser_launch") || strings.Contains(fix, "no_such_tool") {
			t.Errorf("%s: fix = %q", name, fix)
		}
		h.wantNoLines(t, f)
	}
	ch := mcpSend(t.Context(), cs, "tab_list", "")
	f.answer(t, "tab_list")
	wantSuccess(t, mcpBlock(t, ch))
}

func TestMCPFourthFailureRefused(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for range 3 {
		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		f.refuse(t, "navigate", navigateFailed())
		wantRefusal(t, mcpBlock(t, ch), proto.CodeNavigateFailed, proto.SourceBuiltin)
	}
	block := mcpCall(t, cs, "navigate", `{ "url" : "http://a/", "tab_id" : 12 }`)
	wantRefusal(t, block, proto.CodeRepeatedFailure, proto.SourceBuiltin)
	if block["message"] != "stop: repeated failure" {
		t.Errorf("message = %v", block["message"])
	}
	h.wantNoLines(t, f)
}

func TestMCPSuccessClearsCounts(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	for range 3 {
		wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeNoBrowser, proto.SourceBuiltin)
	}
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "tab_list", "")
	f.answer(t, "tab_list")
	wantSuccess(t, mcpBlock(t, ch))

	ch = mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.answer(t, "navigate")
	wantSuccess(t, mcpBlock(t, ch))
}

// TestMCPCancelledCall cancels a call while the host holds it. The queued event is
// for another tab, so the calls go on to the host and only the cancel keeps it. Each
// cancel reaches the host as the control cancel (spec 17.5, Cancel of a call).
func TestMCPCancelledCall(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.detach(t, h, 99)
	h.waitBlocked(t, f, 99)
	for range 4 {
		ctx, cancel := context.WithCancel(t.Context())
		ch := mcpSend(ctx, cs, "navigate", goodNavigate)
		req := f.nextTool(t, "navigate")
		cancel()
		f.nextCancel(t, req.ID)
		if r := mcpWait(t, ch); r.err == nil {
			t.Fatalf("a cancelled call ended with a result: %+v", r.res)
		}
		h.waitNoPending(t, f)
	}
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.answer(t, "navigate")
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	if got := eventsOf(block); len(got) != 1 {
		t.Errorf("events = %v, want the queued event", got)
	}
}

// TestMCPPendingEventThenEmpty sends the event and then the response on one socket,
// so the read loop takes them in that order.
func TestMCPPendingEventThenEmpty(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "tab_list", "")
	req := f.nextTool(t, "tab_list")
	f.detach(t, h, 12)
	f.ok(t, req.ID)
	block := mcpBlock(t, ch)
	got := eventsOf(block)
	if len(got) != 1 {
		t.Fatalf("events = %v, want one", got)
	}
	event := got[0].(map[string]any)
	if event["name"] != "debugger_detached" || event["reason"] != "canceled_by_user" {
		t.Errorf("event = %v", event)
	}

	ch = mcpSend(t.Context(), cs, "tab_list", "")
	f.answer(t, "tab_list")
	if got := eventsOf(mcpBlock(t, ch)); len(got) != 0 {
		t.Errorf("second result has events: %v", got)
	}
	if left := h.events.Drain(); len(left) != 0 {
		t.Errorf("queue holds %d events", len(left))
	}
}

func TestMCPBlockedTab(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	block := mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	if got := eventsOf(block); len(got) != 1 {
		t.Errorf("events = %v, want the event with the error", got)
	}
	h.wantNoLines(t, f)

	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.answer(t, "navigate")
	block = mcpBlock(t, ch)
	wantSuccess(t, block)
	if got := eventsOf(block); len(got) != 0 {
		t.Errorf("following call has events: %v", got)
	}

	f.detach(t, h, 13)
	h.waitBlocked(t, f, 13)
	wantRefusal(t, mcpCall(t, cs, "tab_close", `{"tab_id":13}`), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestMCPCancelledKeepsBlockedTab holds the call in a middleware until its cancel,
// so the call reaches the tool handler with its ctx already ended. A call that the
// client cancels first never leaves the client.
func TestMCPCancelledKeepsBlockedTab(t *testing.T) {
	entered := make(chan struct{}, 1)
	left := make(chan struct{}, 1)
	gate := func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok || call.Params.Name != "tab_close" {
				return next(ctx, method, req)
			}
			entered <- struct{}{}
			<-ctx.Done()
			res, err := next(ctx, method, req)
			left <- struct{}{}
			return res, err
		}
	}
	h, cs := startMCPDaemon(t, daemonOpts{outer: gate})
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := mcpSend(ctx, cs, "tab_close", `{"tab_id":12}`)
	waitChanged(t, entered, "the call at the gate")
	cancel()
	if r := mcpWait(t, ch); r.err == nil {
		t.Fatalf("a cancelled call ended with a result: %+v", r.res)
	}
	waitChanged(t, left, "the call past the gate")
	h.wantNoLines(t, f)
	if !h.events.blockedNow(f.l, 12) {
		t.Fatal("a cancelled call used up the block")
	}

	block := mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	if got := eventsOf(block); len(got) != 1 {
		t.Errorf("events = %v, want the event that the cancelled call kept", got)
	}
}

// lose closes f and waits until its link has left the table.
func (h *testDaemon) lose(t *testing.T, f *fakeHost) {
	t.Helper()
	f.close()
	waitUntil(t, "the end of the link", func() bool { return !slices.Contains(h.openLinks(), f.l) })
}

// connectTwo pairs b1 as Work in Profile 1 and b2 as Home in Profile 2, and connects
// both.
func (h *testDaemon) connectTwo(t *testing.T) (a, b *fakeHost) {
	t.Helper()
	h.pair(t, "b1", "Work", "Profile 1")
	h.pair(t, "b2", "Home", "Profile 2")
	return h.connect(t, "b1"), h.connect(t, "b2")
}

// TestUC13BlockedTabLinkLoss proves UC13. A Cancel that no call used ends with its
// link, so after a recovery a call on an old tab id reaches the browser and returns
// unknown_tab. With no link loss the Cancel still gives debugger_detached.
func TestUC13BlockedTabLinkLoss(t *testing.T) {
	cancelled := func(t *testing.T) (*testDaemon, *mcp.ClientSession, *fakeHost) {
		t.Helper()
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		f.detach(t, h, 12)
		h.waitBlocked(t, f, 12)
		return h, cs, f
	}

	t.Run("cancel then recovery", func(t *testing.T) {
		h, cs, f := cancelled(t)
		h.lose(t, f)
		recovered := h.connect(t, "b1")

		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		recovered.refuse(t, "navigate", unknownTab())
		block := mcpBlock(t, ch)
		wantRefusal(t, block, proto.CodeUnknownTab, proto.SourceBuiltin)
		if fix := block["fix"].(string); !strings.Contains(fix, "tab_open") {
			t.Errorf("fix = %q", fix)
		}
		if got := eventsOf(block); len(got) != 1 {
			t.Errorf("events = %v, want the event of the Cancel", got)
		}

		ch = mcpSend(t.Context(), cs, "navigate", goodNavigate)
		recovered.answer(t, "navigate")
		wantSuccess(t, mcpBlock(t, ch))
	})

	t.Run("no browser in the gap", func(t *testing.T) {
		h, cs, f := cancelled(t)
		h.lose(t, f)
		if h.events.blockedNow(f.l, 12) {
			t.Error("the blocked set outlived its link")
		}
		block := mcpCall(t, cs, "navigate", goodNavigate)
		wantRefusal(t, block, proto.CodeNoBrowser, proto.SourceBuiltin)
		if got := eventsOf(block); len(got) != 1 {
			t.Errorf("events = %v, want the event of the Cancel", got)
		}
	})

	t.Run("cancel with no link loss", func(t *testing.T) {
		h, cs, f := cancelled(t)
		wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeDebuggerDetached, proto.SourceBuiltin)
		h.wantNoLines(t, f)

		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		f.answer(t, "navigate")
		wantSuccess(t, mcpBlock(t, ch))
	})
}

// TestBlockedTabRecoveryKeepsOtherBrowser has a block on two browsers. The recovery
// of one browser must not free the tab of the other.
func TestBlockedTabRecoveryKeepsOtherBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	a, b := h.connectTwo(t)
	a.detach(t, h, 12)
	b.detach(t, h, 12)
	h.waitBlocked(t, a, 12)
	h.waitBlocked(t, b, 12)
	h.lose(t, a)
	recovered := h.connect(t, "b1")

	// The recovered link goes first. One daemon-wide set would refuse this call, and
	// the other order would hide that, because B would use up the one daemon-wide block.
	h.SetChoice("Profile 1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	recovered.refuse(t, "navigate", unknownTab())
	wantRefusal(t, mcpBlock(t, ch), proto.CodeUnknownTab, proto.SourceBuiltin)
	h.wantNoLines(t, b)

	h.SetChoice("Profile 2")
	wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, recovered, b)
}

// TestBlockedTabOtherBrowserNotRefused has a block on A and a call that goes to B.
// Tab 12 of B is another tab, so the call goes on and the block on A stays.
func TestBlockedTabOtherBrowserNotRefused(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	a, b := h.connectTwo(t)
	a.detach(t, h, 12)
	h.waitBlocked(t, a, 12)

	h.SetChoice("Profile 2")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	b.answer(t, "navigate")
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	if got := eventsOf(block); len(got) != 1 {
		t.Errorf("events = %v, want the event of A", got)
	}
	if !h.events.blockedNow(a.l, 12) {
		t.Error("a call on B used up the block on A")
	}
	h.wantNoLines(t, a)

	h.SetChoice("Profile 1")
	wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, a, b)
}

// TestBlockedTabAmbiguousKeepsBlock has no choice between two browsers, so no link
// is known and the block stays. The refusal carries the event.
func TestBlockedTabAmbiguousKeepsBlock(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	a, b := h.connectTwo(t)
	a.detach(t, h, 12)
	h.waitBlocked(t, a, 12)

	wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
	h.wantNoLines(t, a, b)
	if !h.events.blockedNow(a.l, 12) {
		t.Fatal("a refused pick used up the block")
	}

	h.SetChoice("Profile 1")
	block := mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	if got := eventsOf(block); len(got) != 0 {
		t.Errorf("events = %v, want none: the refusal carried the event", got)
	}
}

// TestBlockedTabOlderLinkOfBrowser has two links of one browser, as after a worker
// restart. A call goes to the newest, so only a block on that link applies.
func TestBlockedTabOlderLinkOfBrowser(t *testing.T) {
	t.Run("block on the older link", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		older := h.connect(t, "b1")
		older.detach(t, h, 12)
		h.waitBlocked(t, older, 12)
		newer := h.connect(t, "b1")

		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		newer.refuse(t, "navigate", unknownTab())
		wantRefusal(t, mcpBlock(t, ch), proto.CodeUnknownTab, proto.SourceBuiltin)
		h.wantNoLines(t, older)
	})

	t.Run("block on the newest link", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		older := h.connect(t, "b1")
		newer := h.connect(t, "b1")
		newer.detach(t, h, 12)
		h.waitBlocked(t, newer, 12)

		wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeDebuggerDetached, proto.SourceBuiltin)
		h.wantNoLines(t, older, newer)
	})
}

// TestBlockedTabCancelledDuringPick holds a call in the wait of pick with a pending
// link. The signals come from around the handler, not from a middleware, so the call
// has passed the ctx check of runTool and only pick can end it.
func TestBlockedTabCancelledDuringPick(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	entered := make(chan struct{}, 1)
	left := make(chan struct{}, 1)
	forward := h.tools["navigate"].handler
	h.tools["navigate"].handler = func(d *Daemon, ctx context.Context, args checkedArgs, req *mcp.CallToolRequest) toolOutcome {
		entered <- struct{}{}
		defer func() { left <- struct{}{} }()
		return forward(d, ctx, args, req)
	}
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	pending := h.dial(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := mcpSend(ctx, cs, "navigate", goodNavigate)
	waitChanged(t, entered, "the call in the handler")
	cancel()
	if r := mcpWait(t, ch); r.err == nil {
		t.Fatalf("a cancelled call ended with a result: %+v", r.res)
	}
	waitChanged(t, left, "the end of the handler")
	h.wantNoLines(t, f, pending)
	if !h.events.blockedNow(f.l, 12) {
		t.Fatal("a call cancelled in the pick used up the block")
	}

	h.lose(t, pending)
	block := mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	if got := eventsOf(block); len(got) != 1 {
		t.Errorf("events = %v, want the event that the cancelled call kept", got)
	}
}

// TestBlockedTabOnPendingLink has a detach before any hello. The set is on the link
// and not its browser id, so the block holds once the id is known.
func TestBlockedTabOnPendingLink(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	h.handshake(t, f, "b1")
	wantRefusal(t, mcpBlock(t, ch), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestBlockedTabOversizeKeepsBlock has a call that route refuses before the pick, as
// the URL check does before the handler. The block stays for a call that can go out.
func TestBlockedTabOversizeKeepsBlock(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)

	args := fmt.Sprintf(`{"tab_id":12,"cursor":%q}`, strings.Repeat("x", proto.MaxRequest))
	wantRefusal(t, mcpCall(t, cs, "page_text", args), proto.CodeBadArgs, proto.SourceBuiltin)
	h.wantNoLines(t, f)
	if !h.events.blockedNow(f.l, 12) {
		t.Fatal("a call over the limit used up the block")
	}

	wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

func TestMCPChromeNoBrowser(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	for tool, args := range map[string]string{
		"navigate": `{"tab_id":12,"url":"chrome://version"}`,
		"tab_open": `{"url":"chrome://version"}`,
	} {
		wantRefusal(t, mcpCall(t, cs, tool, args), proto.CodeNotAttachable, proto.SourceBuiltin)
	}
}

func TestMCPClientNameReachesHello(t *testing.T) {
	h, transport := startMCPServer(t, daemonOpts{})
	f := h.connect(t, "b1")
	connectClient(t, transport, "late-client")
	if e := f.nextHello(t, "the hello with the name"); e.ClientName != "late-client" {
		t.Errorf("client name = %q", e.ClientName)
	}
}

// TestUC16NavigateErrorsCarryFix proves UC16. A policy applies to the whole Chrome
// install, so the host stands in for it here.
func TestUC16NavigateErrorsCarryFix(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	wantRefusal(t, mcpCall(t, cs, "navigate", `{"tab_id":12,"url":"chrome://settings"}`),
		proto.CodeNotAttachable, proto.SourceBuiltin)
	wantRefusal(t, mcpCall(t, cs, "navigate", `{"tab_id":12,"url":"data:text/html,x"}`),
		proto.CodeBadArgs, proto.SourceBuiltin)
	h.wantNoLines(t, f)

	ch := mcpSend(t.Context(), cs, "navigate", `{"tab_id":12,"url":"http://127.0.0.1:1/"}`)
	f.refuse(t, "navigate", navigateFailed())
	wantRefusal(t, mcpBlock(t, ch), proto.CodeNavigateFailed, proto.SourceBuiltin)

	policy := proto.MustError(proto.CodePolicyRestricted, "Host access is restricted by policy.",
		"Ask the user to check the Chrome policy.", proto.SourceOrganization)
	ch = mcpSend(t.Context(), cs, "navigate", `{"tab_id":12,"url":"http://blocked.example/"}`)
	f.refuse(t, "navigate", policy)
	wantRefusal(t, mcpBlock(t, ch), proto.CodePolicyRestricted, proto.SourceOrganization)
}

// TestOverrideReplacesForward sets h.tools[...].handler directly, which has the
// effect of the toolOverrides seam. browser_status has its own override, so only
// tab_list replaces forward here. It writes the second handler after the first
// call has ended, so no call runs during a write.
func TestOverrideReplacesForward(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	h.tools["browser_status"].handler = func(d *Daemon, ctx context.Context, args checkedArgs, _ *mcp.CallToolRequest) toolOutcome {
		return toolOutcome{
			Reply:  d.Call(ctx, "browser_status", args.Raw),
			Result: json.RawMessage(fmt.Sprintf(`{"paired":false,"protocol_version":%d,"extension_version":"0.1.0","lba_version":%q,"host_version":null,"group":[],"permissions":%q}`, proto.ProtocolVersion, version.Release, permissionsSite)),
		}
	}
	ch := mcpSend(t.Context(), cs, "browser_status", "")
	f.sendStatus(t, f.nextTool(t, "browser_status").ID, "b1")
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	result := block["result"].(map[string]any)
	if result["paired"] != false || result["browser_id"] != nil {
		t.Errorf("result = %v", result)
	}

	h.tools["tab_list"].handler = func(*Daemon, context.Context, checkedArgs, *mcp.CallToolRequest) toolOutcome {
		return failed(asleep())
	}
	wantRefusal(t, mcpCall(t, cs, "tab_list", ""), proto.CodeExtensionAsleep, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestConcurrentCalls runs good calls, bad calls, and events at the same time. Each
// event must reach the client once. The last good call follows the last event on
// the socket, so all events are in the queue when the host is done.
func TestConcurrentCalls(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	const n = 24
	var replies []<-chan mcpReply
	for i := range n {
		replies = append(replies,
			mcpSend(t.Context(), cs, "navigate", fmt.Sprintf(`{"tab_id":%d,"url":"http://a/"}`, i)),
			mcpSend(t.Context(), cs, "tab_list", ""),
			mcpSend(t.Context(), cs, "navigate", fmt.Sprintf(`{"tab_id":"%d"}`, i)))
	}
	for i := range 2 * n {
		req := f.next(t, "a request")
		if req.Type != proto.TypeRequest {
			t.Fatalf("want a request, got %+v", req)
		}
		f.detach(t, h, 1000+i)
		f.ok(t, req.ID)
	}
	events, bad := 0, 0
	for _, ch := range replies {
		block := mcpBlock(t, ch)
		events += len(eventsOf(block))
		if block["code"] == string(proto.CodeBadArgs) {
			bad++
		} else {
			wantSuccess(t, block)
		}
	}
	if bad != n {
		t.Errorf("%d bad calls, want %d", bad, n)
	}
	events += len(h.events.Drain())
	if events != 2*n {
		t.Errorf("%d events reached the client or the queue, want %d", events, 2*n)
	}
}

// TestMCPStoppedNotCounted is spec 17.3 (Stop, item 5): four identical calls that
// each get stopped give four stopped, and the loop breaker refuses none.
func TestMCPStoppedNotCounted(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for i := range loopLimit + 1 {
		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		f.refuse(t, "navigate", stoppedError())
		block := mcpBlock(t, ch)
		if block["code"] != string(proto.CodeStopped) || block["fix"] != stoppedError().Fix {
			t.Fatalf("call %d: %v", i+1, block)
		}
	}
}

// TestMCPGroupLost is spec 17.3 (Events, item 3) and T5: a group_lost of client A is
// first in the events of the next result of A, once, with its tab_ids, and it is
// not in a result of client B. The tab is not blocked: a later call on it reaches
// the extension and gets its unknown_tab.
func TestMCPGroupLost(t *testing.T) {
	a, csA := startMCPDaemon(t, daemonOpts{})
	fA := a.connect(t, "b1")
	b, csB := startMCPDaemon(t, daemonOpts{})
	fB := b.connect(t, "b1")

	ch := mcpSend(t.Context(), csA, "tab_list", "")
	req := fA.nextTool(t, "tab_list")
	// The host sends an event with no client to every daemon, and the MCP event needs
	// a tab id, so neither of these reaches the result.
	fA.send(t, groupLostEvent("", 14))
	fA.send(t, groupLostEvent(a.client))
	fA.send(t, groupLostEvent(a.client, 12, 13))
	fA.ok(t, req.ID)
	events := eventsOf(mcpBlock(t, ch))
	want := []any{map[string]any{"name": "group_lost", "tab_ids": []any{12.0, 13.0}}}
	if !reflect.DeepEqual(events, want) {
		t.Errorf("events of A = %v, want %v", events, want)
	}

	ch = mcpSend(t.Context(), csB, "tab_list", "")
	fB.answer(t, "tab_list")
	if got := eventsOf(mcpBlock(t, ch)); len(got) != 0 {
		t.Errorf("events of B = %v, want none", got)
	}

	ch = mcpSend(t.Context(), csA, "tab_list", "")
	fA.answer(t, "tab_list")
	if got := eventsOf(mcpBlock(t, ch)); len(got) != 0 {
		t.Errorf("second result of A has events: %v", got)
	}

	ch = mcpSend(t.Context(), csA, "read_page", `{"filter":"interactive","tab_id":12}`)
	fA.refuse(t, "read_page", unknownTab())
	wantRefusal(t, mcpBlock(t, ch), proto.CodeUnknownTab, proto.SourceBuiltin)
}

// sendDuringTabList sends events while a tab_list of cs is open on f, and returns
// the events of its result. The read loop takes the lines of one link in order, so
// each event is handled before the answer.
func sendDuringTabList(t *testing.T, cs *mcp.ClientSession, f *fakeHost, events ...proto.Envelope) []any {
	t.Helper()
	ch := mcpSend(t.Context(), cs, "tab_list", "")
	req := f.nextTool(t, "tab_list")
	for _, e := range events {
		f.send(t, e)
	}
	f.ok(t, req.ID)
	return eventsOf(mcpBlock(t, ch))
}

// queued waits until the queue of h holds n events. A call that the daemon refuses
// before the host has no line on the link to order it after an event.
func (h *testDaemon) queued(t *testing.T, n int) {
	t.Helper()
	waitUntil(t, fmt.Sprintf("%d events in the queue", n), func() bool {
		h.events.mu.Lock()
		defer h.events.mu.Unlock()
		return len(h.events.items) == n
	})
}

// waitNoPending waits until no call waits on the link of f, which is the end of a
// cancelled call.
func (h *testDaemon) waitNoPending(t *testing.T, f *fakeHost) {
	t.Helper()
	waitUntil(t, "the end of the call", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(f.l.pending) == 0
	})
}

// logMark starts the text of a line that logLines adds to the log.
const logMark = "test mark "

// logLines returns the lines that the daemon logged before this call. It logs a
// mark and waits for it in stderr. One goroutine writes the lines in their order,
// so each earlier line is in stderr when the mark is. An empty log channel does not
// prove that, because the writer can hold a line that it has not written. The marks
// of earlier calls are left out.
func (h *testDaemon) logLines(t *testing.T) []string {
	t.Helper()
	mark := logMark + newID()
	h.logf("%s", mark)
	var text string
	waitUntil(t, "the log mark in stderr", func() bool {
		var ok bool
		text, _, ok = strings.Cut(h.stderr.String(), mark)
		return ok
	})
	var lines []string
	for line := range strings.Lines(text) {
		// The last part is the start of the mark line, and it has no newline.
		if strings.HasSuffix(line, "\n") && !strings.Contains(line, logMark) {
			lines = append(lines, line)
		}
	}
	return lines
}

// wantEvents fails unless got is want.
func wantEvents(t *testing.T, what string, got []any, want ...any) {
	t.Helper()
	if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
		t.Errorf("%s: events = %v, want %v", what, got, want)
	}
}

// TestMCPTabEvents is spec 17.4 (Hand over and CAPTCHA, item 9) and plan D39 and
// D63, from the host link to the SDK client: each of the four events with a client
// is first in the events of the next result of that client, with name and tab_id,
// and download_done has its answer. mcpBlock checks each block against
// mcp_result.schema.json.
func TestMCPTabEvents(t *testing.T) {
	a, cs := startMCPDaemon(t, daemonOpts{})
	f := a.connect(t, "b1")
	event := func(name string, tab int) proto.Envelope { return tabEvent(name, a.client, tab) }
	none := func(what string) {
		t.Helper()
		wantEvents(t, what, sendDuringTabList(t, cs, f))
	}

	// Each event alone, sent before the call, with the value of the envelope. An
	// answer on one of the other three does not reach the result.
	events := []proto.Envelope{event(proto.EventDownloadDone, 12)}
	for _, name := range tabEventNames {
		e := event(name, 12)
		e.Answer = proto.AnswerAllowed
		events = append(events, e)
	}
	for _, e := range events {
		f.send(t, e)
		a.queued(t, 1)
		want := map[string]any{"name": e.Name, "tab_id": 12.0}
		if e.Name == proto.EventDownloadDone {
			want["answer"] = e.Answer
		}
		wantEvents(t, e.Name+" "+e.Answer, sendDuringTabList(t, cs, f), want)
	}
	none("the result after the single events")

	// UC25: download_pending, then download_done, in that order and once.
	got := sendDuringTabList(t, cs, f, event(proto.EventDownloadPending, 12), event(proto.EventDownloadDone, 12))
	wantEvents(t, "the download", got,
		map[string]any{"name": "download_pending", "tab_id": 12.0},
		map[string]any{"name": "download_done", "tab_id": 12.0, "answer": "declined"})
	none("the result after the download")

	// UC42: a user_done is in the result of a failed call too, here a bad_args that
	// reaches no host.
	f.send(t, event(proto.EventUserDone, 12))
	a.queued(t, 1)
	block := mcpCall(t, cs, "navigate", `{"tab_id":12}`)
	wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
	wantEvents(t, "bad_args", eventsOf(block), map[string]any{"name": "user_done", "tab_id": 12.0})
	a.wantNoLines(t, f)
	none("the result after bad_args")

	// Tab 0 stays tab 0.
	wantEvents(t, "tab 0", sendDuringTabList(t, cs, f, event(proto.EventCaptchaDetected, 0)),
		map[string]any{"name": "captcha_detected", "tab_id": 0.0})

	// An event with no client, with no tab_id, or a download_done with another
	// answer is in no result, and the daemon logs nothing for it.
	bad := slices.Collect(maps.Values(badTabEvents(a.client)))
	logBefore := a.logLines(t)
	wantEvents(t, "the bad events", sendDuringTabList(t, cs, f, bad...))
	none("the result after the bad events")
	if added := a.logLines(t)[len(logBefore):]; len(added) != 0 {
		t.Errorf("the daemon logged a dropped event: %q", added)
	}

	// A debugger_detached and a group_lost keep their form of M2.1 beside a new
	// event, in the order of arrival.
	detach := detachEvent(14)
	detach.Client = a.client
	got = sendDuringTabList(t, cs, f, detach, event(proto.EventUserDone, 12), groupLostEvent(a.client, 15, 16))
	wantEvents(t, "the mixed result", got,
		map[string]any{"name": "debugger_detached", "tab_ids": []any{14.0}, "reason": "canceled_by_user"},
		map[string]any{"name": "user_done", "tab_id": 12.0},
		map[string]any{"name": "group_lost", "tab_ids": []any{15.0, 16.0}})

	// UC40: a captcha_detected blocks no tab. A read_page on its tab reaches the host,
	// and its result has the event.
	f.send(t, event(proto.EventCaptchaDetected, 12))
	a.queued(t, 1)
	ch := mcpSend(t.Context(), cs, "read_page", `{"filter":"interactive","tab_id":12}`)
	f.refuse(t, "read_page", unknownTab())
	block = mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeUnknownTab, proto.SourceBuiltin)
	wantEvents(t, "read_page", eventsOf(block), map[string]any{"name": "captcha_detected", "tab_id": 12.0})
}

// TestMCPCancelledCallKeepsTabEvents is the rule of
// TestRespondKeepsEventsOfCancelledCall for the new events, through the SDK client:
// a call that the client cancelled does not take the events, and the next call
// gets them.
func TestMCPCancelledCallKeepsTabEvents(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ctx, cancel := context.WithCancel(t.Context())
	ch := mcpSend(ctx, cs, "tab_list", "")
	f.nextTool(t, "tab_list")
	f.send(t, tabEvent(proto.EventDownloadPending, h.client, 12))
	f.send(t, tabEvent(proto.EventDownloadDone, h.client, 12))
	h.queued(t, 2)
	cancel()
	if r := mcpWait(t, ch); r.err == nil {
		t.Fatalf("the cancelled call returned %+v", r.res)
	}
	h.waitNoPending(t, f)
	h.flush(t, f)
	wantEvents(t, "the next call", sendDuringTabList(t, cs, f),
		map[string]any{"name": "download_pending", "tab_id": 12.0},
		map[string]any{"name": "download_done", "tab_id": 12.0, "answer": "declined"})
}
