//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

const goodNavigate = `{"tab_id":12,"url":"http://a/"}`

// mcpReply is the end of one call through the SDK client.
type mcpReply struct {
	res *mcp.CallToolResult
	err error
}

// mcpSend runs one tools/call on a goroutine. args is JSON, and "" sends none.
func mcpSend(ctx context.Context, cs *mcp.ClientSession, name, args string) <-chan mcpReply {
	ch := make(chan mcpReply, 1)
	go func() {
		params := &mcp.CallToolParams{Name: name}
		if args != "" {
			params.Arguments = json.RawMessage(args)
		}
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

// blockedNow reports whether tab is in the blocked set, and leaves it there.
func (q *eventQueue) blockedNow(tab int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, ok := q.blocked[tab]
	return ok
}

// waitBlocked waits until the read loop has taken the event of tab.
func (h *testDaemon) waitBlocked(t *testing.T, tab int) {
	t.Helper()
	waitUntil(t, "the tab in the blocked set", func() bool { return h.events.blockedNow(tab) })
}

func navigateFailed() proto.Error {
	return proto.MustError(proto.CodeNavigateFailed, "net::ERR_CONNECTION_REFUSED",
		"Check the URL, or ask the user.", proto.SourceBuiltin)
}

func TestMCPInitializeAndList(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{settings: settingsWithLaunch()})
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
	if init.ServerInfo.Name != "lba" || init.ServerInfo.Version != serverVersion {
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
	want := []string{"browser_launch", "browser_status", "navigate", "page_text", "tab_close", "tab_list", "tab_open"}
	if !slices.Equal(names, want) {
		t.Errorf("tools = %v, want %v", names, want)
	}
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
// for another tab, so the calls go on to the host and only the cancel keeps it.
func TestMCPCancelledCall(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.detach(t, h, 99)
	h.waitBlocked(t, 99)
	for range 4 {
		ctx, cancel := context.WithCancel(t.Context())
		ch := mcpSend(ctx, cs, "navigate", goodNavigate)
		f.nextTool(t, "navigate")
		cancel()
		if r := mcpWait(t, ch); r.err == nil {
			t.Fatalf("a cancelled call ended with a result: %+v", r.res)
		}
		waitUntil(t, "the end of the call", func() bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			return len(f.l.pending) == 0
		})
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
	h.waitBlocked(t, 12)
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
	h.waitBlocked(t, 13)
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
	h.waitBlocked(t, 12)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := mcpSend(ctx, cs, "tab_close", `{"tab_id":12}`)
	recv(t, entered, "the call at the gate")
	cancel()
	if r := mcpWait(t, ch); r.err == nil {
		t.Fatalf("a cancelled call ended with a result: %+v", r.res)
	}
	recv(t, left, "the call past the gate")
	h.wantNoLines(t, f)
	if !h.events.blockedNow(12) {
		t.Fatal("a cancelled call used up the block")
	}

	block := mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	if got := eventsOf(block); len(got) != 1 {
		t.Errorf("events = %v, want the event that the cancelled call kept", got)
	}
}

// recv waits for one value on ch.
func recv(t *testing.T, ch <-chan struct{}, want string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(deadline):
		t.Fatalf("want %s: not within %v", want, deadline)
	}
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

// TestOverrideReplacesForward uses the seam of #16 and #19. The test writes the
// handlers before its first call, and only a call reads them.
func TestOverrideReplacesForward(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	h.tools["browser_status"].handler = func(d *Daemon, ctx context.Context, args checkedArgs, _ *mcp.CallToolRequest) toolOutcome {
		return toolOutcome{
			Reply:  d.Call(ctx, "browser_status", args.Raw),
			Result: json.RawMessage(`{"paired":false,"protocol_version":1,"extension_version":"0.1.0","group":[],"permissions":"none (M1)"}`),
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

func TestLaunchPlaceholder(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{settings: settingsWithLaunch()})
	block := mcpCall(t, cs, "browser_launch", "")
	wantRefusal(t, block, proto.CodeLaunchFailed, proto.SourceBuiltin)
	if strings.Contains(block["fix"].(string), "browser_launch") {
		t.Errorf("fix = %v", block["fix"])
	}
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
