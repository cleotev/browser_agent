package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

const (
	deadline = 10 * time.Second // The limit of every wait in a test.
	pollGap  = 5 * time.Millisecond
)

// waitUntil polls cond up to the deadline. A test that has a signal uses it
// instead, and this is for state with none.
func waitUntil(t *testing.T, want string, cond func() bool) {
	t.Helper()
	limit := time.Now().Add(deadline)
	for !cond() {
		if time.Now().After(limit) {
			t.Fatalf("want %s: not within %v", want, deadline)
		}
		time.Sleep(pollGap)
	}
}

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
	key := func(tool, raw string) callKey {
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

// do runs one call through h and fails the test on a Go error.
func do(t *testing.T, h mcp.MethodHandler, ctx context.Context, tool, args string) {
	t.Helper()
	if _, err := h(ctx, methodCall, toolCall(tool, args)); err != nil {
		t.Fatal(err)
	}
}

func TestLoopFourthRefused(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: failing}
	h := d.recordCall(d.breakLoop(s.next))
	for range 3 {
		do(t, h, t.Context(), "navigate", `{"tab_id":1,"url":"http://a/"}`)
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
	do(t, h, t.Context(), "navigate", `{"tab_id":2,"url":"http://a/"}`)
	if got := s.runs.Load(); got != 4 {
		t.Errorf("other arguments: handler ran %d times, want 4", got)
	}
}

// TestLoopActFourthRefused is UC25: a selector as ref gets bad_args three times,
// and the fourth identical act gets repeated_failure.
func TestLoopActFourthRefused(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	const args = `{"action":"click","ref":"button.buy","tab_id":12}`
	for i := range loopLimit {
		block := callTool(t, h, t.Context(), "act", args)
		if block["code"] != "bad_args" || block["fix"] != refFix {
			t.Fatalf("call %d: %v", i, block)
		}
	}
	if block := callTool(t, h, t.Context(), "act", args); block["code"] != "repeated_failure" {
		t.Errorf("fourth call: %v", block)
	}
}

// TestLoopTypeSecretFourthRefused is UC57: a type_secret with no field gets bad_args
// three times, and the fourth identical call gets repeated_failure.
func TestLoopTypeSecretFourthRefused(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	const args = `{"action":"type_secret","ref":"e1","tab_id":12}`
	for i := range loopLimit {
		block := callTool(t, h, t.Context(), "act", args)
		if block["code"] != "bad_args" || block["message"] != "type_secret needs field" || block["fix"] != typeSecretFix {
			t.Fatalf("call %d: %v", i, block)
		}
	}
	if block := callTool(t, h, t.Context(), "act", args); block["code"] != "repeated_failure" {
		t.Errorf("fourth call: %v", block)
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

// wantToolBlocked fails unless block is the refusal of the banned tool name, with
// the texts of spec 17.6, S15.
func wantToolBlocked(t *testing.T, block map[string]any, name string, source proto.ErrorSource) {
	t.Helper()
	if block["code"] != "tool_blocked" || block["message"] != "the tool "+name+" is blocked" ||
		block["fix"] != "Ask the user. A policy blocks this tool." || block["source"] != string(source) {
		t.Errorf("block = %v, want tool_blocked for %s from %s", block, name, source)
	}
}

// TestLoopBlockedTool is the ban of spec 17.6, S15: a tool that a policy file bans
// gets tool_blocked with the source of the file before a handler, also with bad
// arguments and with its setting off, and it is in no tool list. It is the proof of
// the source organization on the host, and of the launch rule with a ban of
// browser_launch (AM57).
func TestLoopBlockedTool(t *testing.T) {
	tools := bannable()
	parse := func(text string, source proto.ErrorSource) policy.File {
		return policy.Parse([]byte("## Block tools\n"+text), source, tools)
	}
	none := policy.File{Status: policy.StatusNone}
	// unknownFix returns the fix of a call of a tool that the daemon does not have.
	unknownFix := func(t *testing.T, h mcp.MethodHandler) string {
		t.Helper()
		block := callTool(t, h, t.Context(), "no_such_tool", "")
		if block["message"] != "unknown tool" {
			t.Fatalf("block = %v", block)
		}
		return block["fix"].(string)
	}

	t.Run("bannable", func(t *testing.T) {
		if len(tools) != len(toolTable) || !tools["screenshot"] || tools[toolStatus] {
			t.Errorf("bannable = %v", tools)
		}
	})
	t.Run("both files", func(t *testing.T) {
		d := bareDaemon(t, Config{})
		d.policy = newPolicyState(parse("- navigate\n", proto.SourceUser), parse("- navigate\n- tab_open\n", proto.SourceOrganization))
		s := &spy{f: failing}
		h := d.recordCall(d.breakLoop(s.next))
		const args = `{"tab_id":12,"url":"http://a/"}`
		for range loopLimit {
			wantToolBlocked(t, callTool(t, h, t.Context(), "navigate", args), "navigate", proto.SourceOrganization)
		}
		if block := callTool(t, h, t.Context(), "navigate", args); block["code"] != "repeated_failure" {
			t.Errorf("fourth call: %v", block)
		}
		wantToolBlocked(t, callTool(t, h, t.Context(), "tab_open", ""), "tab_open", proto.SourceOrganization)
		// Arguments that are not valid: the ban comes before the argument checks.
		wantToolBlocked(t, callTool(t, h, t.Context(), "navigate", `{"x":1}`), "navigate", proto.SourceOrganization)
		if got := s.runs.Load(); got != 0 {
			t.Errorf("next ran %d times for a banned tool", got)
		}
		names := d.toolNames()
		if slices.Contains(names, "navigate") || slices.Contains(names, "tab_open") || !slices.Contains(names, "read_page") {
			t.Errorf("tool names = %v", names)
		}
		if fix := unknownFix(t, h); strings.Contains(fix, "navigate") || strings.Contains(fix, "tab_open") || !strings.Contains(fix, "read_page") {
			t.Errorf("the fix of an unknown tool = %q", fix)
		}
		p := d.policyNow()
		if want := (policyStatus{User: policy.StatusOK, Organization: policy.StatusOK, UserTools: 1, OrganizationTools: 2}); p.status != want {
			t.Errorf("status = %+v, want %+v", p.status, want)
		}
		if string(p.lists) != emptyLists {
			t.Errorf("lists = %s", p.lists)
		}
	})
	t.Run("the user file alone", func(t *testing.T) {
		d := bareDaemon(t, Config{})
		d.policy = newPolicyState(parse("- navigate\n", proto.SourceUser), none)
		s := &spy{f: failing}
		h := d.recordCall(d.breakLoop(s.next))
		wantToolBlocked(t, callTool(t, h, t.Context(), "navigate", `{"tab_id":12,"url":"http://a/"}`), "navigate", proto.SourceUser)
		// A tool with no ban reaches the handler. The result of failing has no block.
		if _, err := h(t.Context(), methodCall, toolCall("tab_open", "")); err != nil {
			t.Fatal(err)
		}
		if got := s.runs.Load(); got != 1 {
			t.Errorf("next ran %d times, want 1", got)
		}
	})
	t.Run("a tool that a setting turned off", func(t *testing.T) {
		d := bareDaemon(t, Config{})
		if _, known := d.tools["screenshot"]; known {
			t.Fatal("the daemon has screenshot with screenshots off")
		}
		d.policy = newPolicyState(parse("- screenshot\n", proto.SourceUser), none)
		h := d.recordCall(d.breakLoop((&spy{f: failing}).next))
		wantToolBlocked(t, callTool(t, h, t.Context(), "screenshot", `{"tab_id":12}`), "screenshot", proto.SourceUser)
	})
	t.Run("browser_status cannot be banned", func(t *testing.T) {
		d := bareDaemon(t, Config{})
		user := parse("- browser_status\n- navigate\n", proto.SourceUser)
		if user.Skipped != 1 || !slices.Equal(user.Tools, []string{"navigate"}) {
			t.Fatalf("skipped %d, tools %v", user.Skipped, user.Tools)
		}
		d.policy = newPolicyState(user, none)
		if !slices.Contains(d.toolNames(), toolStatus) {
			t.Errorf("tool names = %v", d.toolNames())
		}
		s := &spy{f: failing}
		h := d.recordCall(d.breakLoop(s.next))
		if _, err := h(t.Context(), methodCall, toolCall(toolStatus, "")); err != nil {
			t.Fatal(err)
		}
		if got := s.runs.Load(); got != 1 {
			t.Errorf("next ran %d times, want 1", got)
		}
	})
	t.Run("the launch rule", func(t *testing.T) {
		d := bareDaemon(t, Config{Settings: settingsWithLaunch()})
		// noBrowserFix returns the fix of no_browser, read with d.mu held.
		noBrowserFix := func() string {
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.noBrowserLocked().Fix
		}
		if fix := noBrowserFix(); !d.refusals().launch || fix != "Call browser_launch." {
			t.Fatalf("with no ban: launch %v, fix %q", d.refusals().launch, fix)
		}
		d.policy = newPolicyState(parse("- browser_launch\n", proto.SourceUser), none)
		if fix := noBrowserFix(); d.refusals().launch || fix != "Ask the user to start Chrome." {
			t.Errorf("with the ban: launch %v, fix %q", d.refusals().launch, fix)
		}
		if names := d.toolNames(); slices.Contains(names, "browser_launch") {
			t.Errorf("tool names = %v", names)
		}
		h := d.recordCall(d.breakLoop((&spy{f: failing}).next))
		if fix := unknownFix(t, h); strings.Contains(fix, "browser_launch") {
			t.Errorf("the fix of an unknown tool names browser_launch: %q", fix)
		}
		wantToolBlocked(t, callTool(t, h, t.Context(), "browser_launch", ""), "browser_launch", proto.SourceUser)
	})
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
		do(t, h, t.Context(), "navigate", `{"tab_id":1,"url":"http://a/"}`)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.f = func(context.Context) (mcp.Result, error) { return &mcp.CallToolResult{}, nil }
	do(t, h, ctx, "tab_list", "")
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
				do(t, h, t.Context(), "tab_list", "")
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
	for range 3 {
		do(t, h, t.Context(), "tab_list", "")
		do(t, h, t.Context(), "browser_status", "")
	}
	if got := s.runs.Load(); got != 6 {
		t.Fatalf("handler ran %d times, want 6", got)
	}
	do(t, h, t.Context(), "tab_list", "")
	if got := s.runs.Load(); got != 6 {
		t.Fatalf("fourth call ran the handler")
	}
	good = true
	do(t, h, t.Context(), "tab_open", "")
	good = false
	do(t, h, t.Context(), "tab_list", "")
	do(t, h, t.Context(), "browser_status", "")
	if got := s.runs.Load(); got != 9 {
		t.Errorf("handler ran %d times, want 9: a success must clear each key", got)
	}
}

// TestLoopUserDoneClearsAll is the review point of #246 that #254 owns: an act that
// failed three times with user_has_control during a handover passes after Done, because
// the user_done event clears the counts as a success does. A captcha_detected and a bad
// user_done clear nothing, so the breaker still holds during the handover.
func TestLoopUserDoneClearsAll(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: func(ctx context.Context) (mcp.Result, error) {
		callFrom(ctx).Code = proto.CodeUserHasControl
		return &mcp.CallToolResult{IsError: true}, nil
	}}
	h := d.recordCall(d.breakLoop(s.next))
	const args = `{"action":"click","ref":"e1","tab_id":12}`
	l := &link{}
	refused := func(want int32) {
		t.Helper()
		for range loopLimit + 1 {
			do(t, h, t.Context(), "act", args)
		}
		if got := s.runs.Load(); got != want {
			t.Fatalf("handler ran %d times, want %d", got, want)
		}
	}
	refused(loopLimit)
	noTab := tabEvent(proto.EventUserDone, "4242", 12)
	noTab.TabID = nil
	for _, e := range []proto.Envelope{tabEvent(proto.EventCaptchaDetected, "4242", 12), noTab} {
		d.inbound(l, e)
		do(t, h, t.Context(), "act", args)
		if got := s.runs.Load(); got != loopLimit {
			t.Fatalf("after %s: handler ran %d times, want %d", e.Name, got, loopLimit)
		}
	}
	d.inbound(l, tabEvent(proto.EventUserDone, "4242", 12))
	refused(2 * loopLimit)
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

// openTestAudit gives d a log in a test folder and returns its path. A bare daemon
// has no log, so its other tests write no file.
func openTestAudit(t *testing.T, d *Daemon) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	log, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	d.audit = log
	return path
}

// readAudit returns each line of the log at path, decoded.
func readAudit(t *testing.T, path string) []map[string]any {
	t.Helper()
	return readAuditFrom(t, path, 0)
}

// readAuditFrom returns each line of the log at path that starts at the byte from
// or after it, decoded. from must be the start of a line. A test of the audit cap
// reads the end of a sparse file with it, because the hole of that file is no line.
func readAuditFrom(t *testing.T, path string, from int64) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	var lines []map[string]any
	for line := range bytes.Lines(raw) {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		lines = append(lines, m)
	}
	return lines
}

// TestRecordCallGoErrorIsProtocolError has a fake next, because no path in the
// daemon gives a tools/call a Go error today. A code on the record wins over the
// Go error, so one rule covers every end.
func TestRecordCallGoErrorIsProtocolError(t *testing.T) {
	failure := errors.New("failure")
	for _, tt := range []struct {
		name string
		code proto.ErrorCode
		err  error
		want string
	}{
		{"go error", "", failure, audit.CodeProtocolError},
		{"go error and code", proto.CodeBadArgs, failure, string(proto.CodeBadArgs)},
		{"code", proto.CodeBadArgs, nil, string(proto.CodeBadArgs)},
		{"neither", "", nil, audit.CodeOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := bareDaemon(t, Config{})
			path := openTestAudit(t, d)
			record := d.recordCall(func(ctx context.Context, _ string, _ mcp.Request) (mcp.Result, error) {
				callFrom(ctx).Code = tt.code
				return nil, tt.err
			})
			if _, err := record(t.Context(), methodCall, toolCall("tab_list", "")); !errors.Is(err, tt.err) {
				t.Errorf("err = %v, want %v", err, tt.err)
			}
			lines := readAudit(t, path)
			if len(lines) != 2 {
				t.Fatalf("lines = %v, want 2", lines)
			}
			if got := lines[1]["code"]; got != tt.want {
				t.Errorf("code = %v, want %s", got, tt.want)
			}
		})
	}
}

func TestRecordCallNilLogNoLine(t *testing.T) {
	d := bareDaemon(t, Config{})
	s := &spy{f: func(context.Context) (mcp.Result, error) { return &mcp.CallToolResult{}, nil }}
	if _, err := d.recordCall(s.next)(t.Context(), methodCall, toolCall("tab_list", "")); err != nil {
		t.Fatal(err)
	}
	if s.runs.Load() != 1 {
		t.Errorf("%d runs, want 1", s.runs.Load())
	}
	if n := len(d.logs); n != 0 {
		t.Errorf("%d log lines, want none", n)
	}
}

// TestRecordCallOtherRequestNoLine covers a request that is no tools/call, and a
// tools/call with no params, which has no record.
func TestRecordCallOtherRequestNoLine(t *testing.T) {
	d := bareDaemon(t, Config{})
	path := openTestAudit(t, d)
	s := &spy{f: func(context.Context) (mcp.Result, error) { return &mcp.CallToolResult{}, nil }}
	record := d.recordCall(s.next)
	if _, err := record(t.Context(), "tools/list", &mcp.ListToolsRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := record(t.Context(), methodCall, &mcp.CallToolRequest{}); err != nil {
		t.Fatal(err)
	}
	if lines := readAudit(t, path); len(lines) != 0 {
		t.Errorf("lines = %v, want none", lines)
	}
}

func TestURLArg(t *testing.T) {
	for args, want := range map[string]string{
		`{"tab_id":12,"url":"http://a/"}`:       "http://a/",
		`{"url":"chrome://x"}`:                  "chrome://x",
		`{"url":5}`:                             "",
		`{"url":null}`:                          "",
		`{"tab_id":12}`:                         "",
		`{}`:                                    "",
		`["url"]`:                               "",
		`text`:                                  "",
		`{"url":"http://a/","url":"http://b/"}`: "",
	} {
		if got := urlArg(json.RawMessage(args)); got != want {
			t.Errorf("urlArg(%s) = %q, want %q", args, got, want)
		}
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

// connectedLink makes d's table one link that pick chooses. It has no pending map, so a
// round trip on it ends as closed.
func connectedLink(d *Daemon) *link {
	l := &link{browserID: "b1", statusDone: true}
	d.links = []*link{l}
	d.store = &pairing.Store{} // No path is a missing file, so no real state is read.
	return l
}

func TestInvokeBlockedTab(t *testing.T) {
	d := bareDaemon(t, Config{})
	l := connectedLink(d)
	h := fullChain(d)
	d.events.push(l, detachEvent(12))
	block := callTool(t, h, t.Context(), "tab_close", `{"tab_id":12}`)
	if block["code"] != "debugger_detached" || len(block["events"].([]any)) != 1 {
		t.Errorf("first call: %v", block)
	}
	// The round trip ends as closed. That shows the call passed the block.
	// TestMCPBlockedTab shows that no envelope leaves.
	block = callTool(t, h, t.Context(), "tab_close", `{"tab_id":12}`)
	if block["code"] != "no_browser" || len(block["events"].([]any)) != 0 {
		t.Errorf("second call: %v", block)
	}
}

func TestInvokeBadCallKeepsBlock(t *testing.T) {
	d := bareDaemon(t, Config{})
	h := fullChain(d)
	l := connectedLink(d)
	d.events.push(l, detachEvent(12))
	if block := callTool(t, h, t.Context(), "navigate", `{"tab_id":12,"url":"chrome://x"}`); block["code"] != "not_attachable" {
		t.Errorf("block = %v", block)
	}
	if !d.events.takeBlocked(l, 12) {
		t.Error("a refused URL used up the block")
	}
}

func TestInvokeCancelledKeepsBlock(t *testing.T) {
	d := bareDaemon(t, Config{})
	l := connectedLink(d)
	d.events.push(l, detachEvent(12))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res, err := d.invoke(d.tools["tab_close"])(ctx, toolCall("tab_close", `{"tab_id":12}`))
	if err != nil {
		t.Fatal(err)
	}
	if block := blockOf(t, res); block["message"] != "the call was cancelled" {
		t.Errorf("block = %v", block)
	}
	if !d.events.takeBlocked(l, 12) {
		t.Error("a cancelled call used up the block")
	}
}

// cancelledAfter is a ctx that ends after n calls of Err.
type cancelledAfter struct {
	context.Context
	n int
}

func (c *cancelledAfter) Err() error {
	c.n--
	if c.n < 0 {
		return context.Canceled
	}
	return nil
}

// TestPickTabCancelledAfterPick ends the call after the last ctx check of pick. Its
// result never reaches the client, so it must not use up the block.
func TestPickTabCancelledAfterPick(t *testing.T) {
	d := bareDaemon(t, Config{})
	l := connectedLink(d)
	d.events.push(l, detachEvent(12))
	ctx := &cancelledAfter{Context: t.Context(), n: 1}
	if _, refusal := d.pickTab(12)(ctx); refusal == nil || refusal.Message != "the call was cancelled" {
		t.Errorf("refusal = %+v", refusal)
	}
	if !d.events.takeBlocked(l, 12) {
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

// TestAuditMaskedEndLine reads the file that internal/audit writes (T10, UC26). After
// an answer with masked true, the end line has masked true, on a failure and on a
// success, and the start line of an act type has "text": "***". The real act row
// runs through the real middleware, with a stand-in handler for the browser.
func TestAuditMaskedEndLine(t *testing.T) {
	d := bareDaemon(t, Config{})
	path := openTestAudit(t, d)
	typed := okOutcome(t, `{"tab_id":12,"page":{"untrusted":true,"url":"http://127.0.0.1:8765/m2/type.html","title":"t"},`+
		`"result":{"ok":true,"page_changed":false,"generation":4}}`)
	typed.Reply.Envelope.Masked = new(true)
	answers := []toolOutcome{
		envelopeOutcome(t, "response_error_use_type_secret"),
		typed,
		okOutcome(t, `{}`),
	}
	d.tools["act"].handler = func(*Daemon, context.Context, checkedArgs, *mcp.CallToolRequest) toolOutcome {
		o := answers[0]
		answers = answers[1:]
		return o
	}
	h := fullChain(d)
	const args = `{"action":"type","ref":"e2","tab_id":12,"text":"hunter2"}`
	if block := callTool(t, h, t.Context(), "act", args); block["code"] != string(proto.CodeUseTypeSecret) {
		t.Fatalf("block = %v", block)
	}
	callTool(t, h, t.Context(), "act", strings.Replace(args, "e2", "e3", 1))
	callTool(t, h, t.Context(), "act", strings.Replace(args, "e2", "e4", 1))

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("hunter2")) {
		t.Errorf("the typed text reached the file: %s", raw)
	}
	lines := readAudit(t, path)
	if len(lines) != 6 {
		t.Fatalf("lines = %d, want 6", len(lines))
	}
	start := lines[0]["args"].(map[string]any)
	if start["text"] != "***" || start["action"] != "type" || start["ref"] != "e2" || start["tab_id"] != 12.0 {
		t.Errorf("start args = %v", start)
	}
	for i, want := range []struct {
		code   string
		masked bool
	}{{string(proto.CodeUseTypeSecret), true}, {audit.CodeOK, true}, {audit.CodeOK, false}} {
		end := lines[2*i+1]
		if end["event"] != audit.EventEnd || end["code"] != want.code || end["masked"] != want.masked {
			t.Errorf("end line %d = %v, want code %s and masked %v", i, end, want.code, want.masked)
		}
	}
}

// TestAuditM22StartLines reads the file that internal/audit writes (spec 17.4,
// Secrets, item 15, and Hand over, item 2). The start line of a type_secret keeps
// action, ref, and field, and a field that fails its check is ***. The start line
// of hand_over has reason ***. A secret from the client is ***, and no line holds
// its value or the reason.
func TestAuditM22StartLines(t *testing.T) {
	d := bareDaemon(t, Config{})
	path := openTestAudit(t, d)
	h := fullChain(d)
	cases := []struct {
		tool, args, code string
		start            map[string]any // The args of the start line.
	}{
		{"act", `{"action":"type_secret","field":"Password","ref":"e1","tab_id":12}`, "no_browser",
			map[string]any{"action": "type_secret", "field": "Password", "ref": "e1", "tab_id": 12.0}},
		{"act", `{"action":"type_secret","field":"a/b","ref":"e1","tab_id":12}`, "bad_args",
			map[string]any{"action": "type_secret", "field": maskMark, "ref": "e1", "tab_id": 12.0}},
		{"hand_over", `{"reason":"Type the code from SMS","tab_id":12}`, "no_browser",
			map[string]any{"reason": maskMark, "tab_id": 12.0}},
		{"act", `{"action":"type_secret","field":"Password","ref":"e1","secret":{"site":"a","value":"hunter2"},"tab_id":12}`, "bad_args",
			map[string]any{"action": "type_secret", "field": "Password", "ref": "e1", "secret": maskMark, "tab_id": 12.0}},
	}
	for _, c := range cases {
		if block := callTool(t, h, t.Context(), c.tool, c.args); block["code"] != c.code {
			t.Errorf("%s %s: block = %v, want %s", c.tool, c.args, block, c.code)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"hunter2", "SMS", "a/b"} {
		if bytes.Contains(raw, []byte(text)) {
			t.Errorf("the file holds %q: %s", text, raw)
		}
	}
	lines := readAudit(t, path)
	if len(lines) != 2*len(cases) {
		t.Fatalf("lines = %d, want %d", len(lines), 2*len(cases))
	}
	for i, c := range cases {
		start := lines[2*i]
		if start["event"] != audit.EventStart || !reflect.DeepEqual(start["args"], c.start) {
			t.Errorf("start line %d = %v, want args %v", i, start, c.start)
		}
	}
}
