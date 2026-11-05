package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
)

// bareDaemon returns a daemon with no socket and no waits, which is enough for the
// code before the first host. cfg gets an identity if it has none.
func bareDaemon(t *testing.T, cfg Config) *Daemon {
	t.Helper()
	if cfg.Identity == nil {
		cfg.Identity = testIdentity("")
	}
	if cfg.Stderr == nil {
		cfg.Stderr = io.Discard
	}
	d := newDaemon(context.Background(), cfg, timings{})
	t.Cleanup(d.cancel)
	return d
}

// settingsWithLaunch returns settings with browser_launch on.
func settingsWithLaunch() config.Settings { return config.Settings{Launch: true} }

// toolCall returns a tools/call request.
func toolCall(name, args string) *mcp.CallToolRequest {
	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: name, Arguments: json.RawMessage(args)}}
}

// spy is a stand-in for the rest of the chain. It counts its runs and calls f.
type spy struct {
	runs atomic.Int32
	f    func(ctx context.Context) (mcp.Result, error)
}

func (s *spy) next(ctx context.Context, _ string, _ mcp.Request) (mcp.Result, error) {
	s.runs.Add(1)
	return s.f(ctx)
}

// failing returns a tool failure.
func failing(context.Context) (mcp.Result, error) {
	return &mcp.CallToolResult{IsError: true}, nil
}

// fullChain returns the middleware of newServer over a dispatch to the tools.
func fullChain(d *Daemon) mcp.MethodHandler {
	return d.recordCall(d.breakLoop(func(ctx context.Context, _ string, req mcp.Request) (mcp.Result, error) {
		call := req.(*mcp.CallToolRequest)
		return d.invoke(d.tools[call.Params.Name])(ctx, call)
	}))
}

// blockOf returns the decoded block of res, checked against the schema.
func blockOf(t *testing.T, res mcp.Result) map[string]any {
	t.Helper()
	cr, ok := res.(*mcp.CallToolResult)
	if !ok || cr == nil || len(cr.Content) != 1 {
		t.Fatalf("result = %+v, want one content item", res)
	}
	text, ok := cr.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content = %T, want text", cr.Content[0])
	}
	if cr.StructuredContent != nil {
		t.Error("the result has structuredContent")
	}
	block := checkBlock(t, []byte(text.Text))
	if _, failure := block["code"]; failure != cr.IsError {
		t.Errorf("isError %v does not fit the block: %s", cr.IsError, text.Text)
	}
	return block
}

// callTool runs one call through h and returns the block.
func callTool(t *testing.T, h mcp.MethodHandler, ctx context.Context, name, args string) map[string]any {
	t.Helper()
	res, err := h(ctx, methodCall, toolCall(name, args))
	if err != nil {
		t.Fatalf("%s: Go error %v", name, err)
	}
	return blockOf(t, res)
}

func TestCanonicalArgs(t *testing.T) {
	same := [][]string{
		{`{"a":1,"b":2}`, `{"b":2,"a":1}`, ` { "b" : 2 ,  "a" : 1 } `},
		{"", " ", "{}", " { } ", "null", " null "},
		{`{"a":{"y":1,"x":2}}`, `{"a":{"x":2,"y":1}}`},
	}
	for _, forms := range same {
		want := canonicalArgs(json.RawMessage(forms[0]))
		for _, raw := range forms {
			if got := canonicalArgs(json.RawMessage(raw)); string(got) != string(want) {
				t.Errorf("canonicalArgs(%q) = %s, want %s", raw, got, want)
			}
		}
	}
	if got := canonicalArgs(nil); string(got) != "{}" {
		t.Errorf("canonicalArgs(nil) = %s", got)
	}
	for _, pair := range [][2]string{{`{"a":1}`, `{"a":2}`}, {`{"a":1}`, `{"a":"1"}`}, {`{}`, `[]`}} {
		if string(canonicalArgs(json.RawMessage(pair[0]))) == string(canonicalArgs(json.RawMessage(pair[1]))) {
			t.Errorf("%s and %s give one key", pair[0], pair[1])
		}
	}
	if got := canonicalArgs(json.RawMessage(`{"a":"x & y <z>"}`)); string(got) != `{"a":"x & y <z>"}` {
		t.Errorf("got %s", got)
	}
	if got := canonicalArgs(json.RawMessage(`{"a":9007199254740993}`)); string(got) != `{"a":9007199254740993}` {
		t.Errorf("a large number changed: %s", got)
	}
}

func TestLoopKeySeparatesToolAndArgs(t *testing.T) {
	key := func(tool, raw string) [sha256.Size]byte {
		return loopKey(tool, canonicalArgs(json.RawMessage(raw)))
	}
	base := key("navigate", `{"a":1}`)
	if base == key("tab_open", `{"a":1}`) {
		t.Error("two tools give one key")
	}
	if base == key("navigate", `{"a":2}`) {
		t.Error("two arguments give one key")
	}
	if base != key("navigate", ` { "a" : 1 } `) {
		t.Error("spaces change the key")
	}
}

// TestLoopRepeatedKeyAllowsTheFix follows the fix of a repeated key. The corrected
// call has the same last values, and it must not get repeated_failure.
func TestLoopRepeatedKeyAllowsTheFix(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	for range 3 {
		block := callTool(t, h, t.Context(), "navigate", `{"tab_id":1,"tab_id":1,"url":"http://a/"}`)
		if block["code"] != "bad_args" {
			t.Fatalf("block = %v", block)
		}
	}
	if block := callTool(t, h, t.Context(), "navigate", `{"tab_id":1,"url":"http://a/"}`); block["code"] != "no_browser" {
		t.Errorf("corrected call: %v", block)
	}
	if block := callTool(t, h, t.Context(), "navigate", `{"tab_id":1,"tab_id":1,"url":"http://a/"}`); block["code"] != "repeated_failure" {
		t.Errorf("fourth call: %v", block)
	}
}

func TestLoopFourthRefused(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: failing}
	h := d.recordCall(d.breakLoop(s.next))
	for range 3 {
		if _, err := h(t.Context(), methodCall, toolCall("navigate", `{"tab_id":1,"url":"http://a/"}`)); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range []string{`{"url":"http://a/","tab_id":1}`, ` { "tab_id" : 1, "url" : "http://a/" } `} {
		block := callTool(t, h, t.Context(), "navigate", args)
		if block["code"] != "repeated_failure" || block["message"] != "stop: repeated failure" {
			t.Errorf("block = %v", block)
		}
	}
	if got := s.runs.Load(); got != 3 {
		t.Errorf("handler ran %d times, want 3", got)
	}
	if _, err := h(t.Context(), methodCall, toolCall("navigate", `{"tab_id":2,"url":"http://a/"}`)); err != nil {
		t.Fatal(err)
	}
	if got := s.runs.Load(); got != 4 {
		t.Errorf("other arguments: handler ran %d times, want 4", got)
	}
}

func TestLoopBadArgsCount(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	for i := range 3 {
		if block := callTool(t, h, t.Context(), "navigate", `{"tab_id":"x"}`); block["code"] != "bad_args" {
			t.Fatalf("call %d: %v", i, block)
		}
	}
	if block := callTool(t, h, t.Context(), "navigate", `{"tab_id":"x"}`); block["code"] != "repeated_failure" {
		t.Errorf("fourth call: %v", block)
	}
}

func TestLoopEmptyFormsAreOneKey(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	for _, args := range []string{"", "{}", "null"} {
		if block := callTool(t, h, t.Context(), "navigate", args); block["code"] != "bad_args" {
			t.Fatalf("%q: %v", args, block)
		}
	}
	if block := callTool(t, h, t.Context(), "navigate", " { } "); block["code"] != "repeated_failure" {
		t.Errorf("fourth form: %v", block)
	}
}

func TestLoopUnknownTool(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: failing}
	h := d.recordCall(d.breakLoop(s.next))
	for range 3 {
		block := callTool(t, h, t.Context(), "no_such_tool", `{"secret":1}`)
		if block["code"] != "bad_args" || block["message"] != "unknown tool" {
			t.Fatalf("block = %v", block)
		}
		fix := block["fix"].(string)
		if strings.Contains(fix, "browser_launch") {
			t.Errorf("launch false, and the fix names browser_launch: %q", fix)
		}
		if strings.Contains(fix, "no_such_tool") {
			t.Errorf("the fix echoes the name: %q", fix)
		}
		if !strings.Contains(fix, "navigate") {
			t.Errorf("fix = %q, want the tool names", fix)
		}
	}
	if block := callTool(t, h, t.Context(), "no_such_tool", `{"secret":1}`); block["code"] != "repeated_failure" {
		t.Errorf("fourth call: %v", block)
	}
	if got := s.runs.Load(); got != 0 {
		t.Errorf("next ran %d times for an unknown tool", got)
	}
}

func TestLoopUnknownToolNamesLaunch(t *testing.T) {
	d := bareDaemon(t, Config{Settings: settingsWithLaunch()})
	block := callTool(t, fullChain(d), t.Context(), "browser_launchh", "")
	if !strings.Contains(block["fix"].(string), "browser_launch") {
		t.Errorf("fix = %v", block["fix"])
	}
}

func TestLoopCancelledDoesNotCount(t *testing.T) {
	d := bareDaemon(t, Config{})
	var cancel context.CancelFunc
	s := &spy{f: func(context.Context) (mcp.Result, error) {
		cancel()
		return &mcp.CallToolResult{IsError: true}, nil
	}}
	h := d.recordCall(d.breakLoop(s.next))
	for range 5 {
		ctx, stop := context.WithCancel(t.Context())
		cancel = stop
		_, err := h(ctx, methodCall, toolCall("tab_list", ""))
		stop()
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := s.runs.Load(); got != 5 {
		t.Errorf("handler ran %d times, want 5", got)
	}
}

// TestLoopCancelledSuccessDoesNotClear ends a good call with its ctx cancelled. The
// client drops that result, so the counts stay.
func TestLoopCancelledSuccessDoesNotClear(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: failing}
	h := d.recordCall(d.breakLoop(s.next))
	for range 3 {
		if _, err := h(t.Context(), methodCall, toolCall("navigate", `{"tab_id":1,"url":"http://a/"}`)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.f = func(context.Context) (mcp.Result, error) { return &mcp.CallToolResult{}, nil }
	if _, err := h(ctx, methodCall, toolCall("tab_list", "")); err != nil {
		t.Fatal(err)
	}
	if block := callTool(t, h, t.Context(), "navigate", `{"tab_id":1,"url":"http://a/"}`); block["code"] != "repeated_failure" {
		t.Errorf("block = %v", block)
	}
}

func TestLoopTypedNilResult(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: func(context.Context) (mcp.Result, error) {
		return (*mcp.CallToolResult)(nil), errors.New("boom")
	}}
	h := d.recordCall(d.breakLoop(s.next))
	for range 3 {
		if _, err := h(t.Context(), methodCall, toolCall("tab_list", "")); err == nil {
			t.Fatal("got no error")
		}
	}
	if block := callTool(t, h, t.Context(), "tab_list", ""); block["code"] != "repeated_failure" {
		t.Errorf("fourth call: %v", block)
	}
	if got := s.runs.Load(); got != 3 {
		t.Errorf("handler ran %d times, want 3", got)
	}
}

func TestLoopNoCountAndBindDeclined(t *testing.T) {
	marks := map[string]func(*callRecord){
		"no count":     func(rec *callRecord) { rec.NoCount = true },
		"bind decline": func(rec *callRecord) { rec.Code = proto.CodeBindDeclined },
	}
	for name, mark := range marks {
		t.Run(name, func(t *testing.T) {
			d := bareDaemon(t, Config{})
			s := &spy{f: func(ctx context.Context) (mcp.Result, error) {
				mark(callFrom(ctx))
				return &mcp.CallToolResult{IsError: true}, nil
			}}
			h := d.recordCall(d.breakLoop(s.next))
			for range 5 {
				if _, err := h(t.Context(), methodCall, toolCall("tab_list", "")); err != nil {
					t.Fatal(err)
				}
			}
			if got := s.runs.Load(); got != 5 {
				t.Errorf("handler ran %d times, want 5", got)
			}
		})
	}
}

func TestLoopSuccessClearsAll(t *testing.T) {
	d := bareDaemon(t, Config{})
	good := false
	s := &spy{f: func(context.Context) (mcp.Result, error) {
		return &mcp.CallToolResult{IsError: !good}, nil
	}}
	h := d.recordCall(d.breakLoop(s.next))
	do := func(tool string) {
		t.Helper()
		if _, err := h(t.Context(), methodCall, toolCall(tool, "")); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		do("tab_list")
		do("browser_status")
	}
	if got := s.runs.Load(); got != 6 {
		t.Fatalf("handler ran %d times, want 6", got)
	}
	do("tab_list")
	if got := s.runs.Load(); got != 6 {
		t.Fatalf("fourth call ran the handler")
	}
	good = true
	do("tab_open")
	good = false
	do("tab_list")
	do("browser_status")
	if got := s.runs.Load(); got != 9 {
		t.Errorf("handler ran %d times, want 9: a success must clear each key", got)
	}
}

func TestLoopOtherMethodPasses(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: func(context.Context) (mcp.Result, error) { return nil, nil }}
	h := d.breakLoop(s.next)
	for range 5 {
		if _, err := h(t.Context(), "tools/list", &mcp.ListToolsRequest{}); err != nil {
			t.Fatal(err)
		}
		if _, err := h(t.Context(), methodCall, &mcp.CallToolRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.runs.Load(); got != 10 {
		t.Errorf("next ran %d times, want 10", got)
	}
}

func TestCallRecordFilled(t *testing.T) {
	d := bareDaemon(t, Config{Identity: testIdentity("my-client")})
	var seen *callRecord
	navigate := `{"tab_id":12,"page":{"untrusted":true,"url":"http://b/","title":"t"},"result":{"status":"complete","method":"direct"}}`
	d.tools["navigate"].handler = func(_ *Daemon, ctx context.Context, _ checkedArgs, _ *mcp.CallToolRequest) toolOutcome {
		seen = callFrom(ctx)
		o := okOutcome(t, navigate)
		o.Reply.Envelope.CDP = []string{"Page.navigate"}
		return o
	}
	h := fullChain(d)
	callTool(t, h, t.Context(), "navigate", `{"url":"http://a/","tab_id":12}`)
	if seen == nil {
		t.Fatal("the handler did not run")
	}
	if seen.ID == "" || seen.Tool != "navigate" || seen.Client != "my-client" || seen.Start.IsZero() {
		t.Errorf("record = %+v", seen)
	}
	if string(seen.Args) != `{"tab_id":12,"url":"http://a/"}` {
		t.Errorf("Args = %s", seen.Args)
	}
	if seen.URL != "http://b/" || seen.Method != "direct" || seen.Code != "" {
		t.Errorf("record = %+v, want the page URL, the method, and no code", seen)
	}
	if !slices.Equal(seen.CDP, []string{"Page.navigate"}) {
		t.Errorf("CDP = %v", seen.CDP)
	}

	// A call that ends in the daemon keeps the URL of the arguments and a nil CDP.
	var refused *callRecord
	record := d.recordCall(func(ctx context.Context, _ string, req mcp.Request) (mcp.Result, error) {
		refused = callFrom(ctx)
		return d.invoke(d.tools["tab_open"])(ctx, req.(*mcp.CallToolRequest))
	})
	if _, err := record(t.Context(), methodCall, toolCall("tab_open", `{"url":"chrome://x"}`)); err != nil {
		t.Fatal(err)
	}
	if refused.Code != proto.CodeNotAttachable || refused.CDP != nil || refused.URL != "chrome://x" {
		t.Errorf("record = %+v", refused)
	}
}

func TestCallFromNoRecord(t *testing.T) {
	rec := callFrom(context.Background())
	if rec == nil {
		t.Fatal("got nil")
	}
	rec.NoCount = true
	if callFrom(context.Background()).NoCount {
		t.Error("two calls share one throwaway record")
	}
}

func TestObserveClientOnEveryRequest(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: func(context.Context) (mcp.Result, error) { return nil, nil }}
	h := d.recordCall(s.next)
	if _, err := h(t.Context(), methodCall, clientRequest("late-client")); err != nil {
		t.Fatal(err)
	}
	if got := d.cfg.Identity.Name(); got != "late-client" {
		t.Errorf("name = %q", got)
	}
}

func TestInvokeBlockedTab(t *testing.T) {
	d := bareDaemon(t, Config{})
	ran := 0
	d.tools["tab_close"].handler = func(*Daemon, context.Context, checkedArgs, *mcp.CallToolRequest) toolOutcome {
		ran++
		return okOutcome(t, `{"tab_id":12,"result":{"ok":true}}`)
	}
	h := fullChain(d)
	d.events.push(detachEvent(12))
	block := callTool(t, h, t.Context(), "tab_close", `{"tab_id":12}`)
	if block["code"] != "debugger_detached" || len(block["events"].([]any)) != 1 {
		t.Errorf("first call: %v", block)
	}
	if ran != 0 {
		t.Error("the handler ran on a blocked tab")
	}
	block = callTool(t, h, t.Context(), "tab_close", `{"tab_id":12}`)
	if _, failure := block["code"]; failure || ran != 1 || len(block["events"].([]any)) != 0 {
		t.Errorf("second call: %v, ran %d", block, ran)
	}
}

func TestInvokeBadCallKeepsBlock(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	d.events.push(detachEvent(12))
	if block := callTool(t, h, t.Context(), "navigate", `{"tab_id":12,"url":"chrome://x"}`); block["code"] != "not_attachable" {
		t.Errorf("block = %v", block)
	}
	if !d.events.takeBlocked(12) {
		t.Error("a refused URL used up the block")
	}
}

func TestInvokeCancelledKeepsBlock(t *testing.T) {
	d := bareDaemon(t, Config{})
	d.events.push(detachEvent(12))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res, err := d.invoke(d.tools["tab_close"])(ctx, toolCall("tab_close", `{"tab_id":12}`))
	if err != nil {
		t.Fatal(err)
	}
	if block := blockOf(t, res); block["message"] != "the call was cancelled" {
		t.Errorf("block = %v", block)
	}
	if !d.events.takeBlocked(12) {
		t.Error("a cancelled call used up the block")
	}
}

func TestSchemeRefusalsForBothTools(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	calls := map[string]string{"navigate": `{"tab_id":1,"url":%}`, "tab_open": `{"url":%}`}
	for tool, form := range calls {
		for url, code := range map[string]string{`"data:text/plain,x"`: "bad_args", `"chrome://version"`: "not_attachable"} {
			args := strings.Replace(form, "%", url, 1)
			if block := callTool(t, h, t.Context(), tool, args); block["code"] != code {
				t.Errorf("%s %s: %v, want %s", tool, url, block, code)
			}
		}
	}
}

func TestForwardNoBrowser(t *testing.T) {
	d := bareDaemon(t, Config{})
	block := callTool(t, fullChain(d), t.Context(), "tab_list", "")
	if block["code"] != "no_browser" || block["fix"] != "Ask the user to start Chrome." {
		t.Errorf("block = %v", block)
	}
}

func TestInvokeLaunchPlaceholder(t *testing.T) {
	d := bareDaemon(t, Config{Settings: settingsWithLaunch()})
	block := callTool(t, fullChain(d), t.Context(), "browser_launch", "")
	if block["code"] != "launch_failed" || strings.Contains(block["fix"].(string), "browser_launch") {
		t.Errorf("block = %v", block)
	}
}
