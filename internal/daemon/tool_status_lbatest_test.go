//go:build darwin && lbatest

package daemon

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

// callStatus runs browser_status and answers on f with the fixture for browser id.
func callStatus(t *testing.T, cs *mcp.ClientSession, f *fakeHost, id string) map[string]any {
	t.Helper()
	return callStatusWith(t, cs, f, id, nil)
}

// callStatusWith is callStatus with the keys of extra added to the inner result.
func callStatusWith(t *testing.T, cs *mcp.ClientSession, f *fakeHost, id string, extra map[string]any) map[string]any {
	t.Helper()
	ch := mcpSend(t.Context(), cs, "browser_status", "")
	f.sendStatusWith(t, f.nextTool(t, "browser_status").ID, id, extra)
	return mcpBlock(t, ch)
}

// wantHeader fails unless block has the fixture values in its browser key.
func wantHeader(t *testing.T, block map[string]any) map[string]any {
	t.Helper()
	wantSuccess(t, block)
	got := block["browser"].(map[string]any)
	wantFixtureBrowser(t, got)
	if got["host"] != hostName() {
		t.Errorf("host = %v, want %s", got["host"], hostName())
	}
	return got
}

func TestBrowserStatusFields(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	const id = "id-that-stays-inside"
	f := h.connect(t, id)
	block := callStatus(t, cs, f, id)
	wantHeader(t, block)
	result := block["result"].(map[string]any)
	keys := slices.Concat([]string{"paired", "protocol_version", "extension_version", "lba_version", "host_version", "group", "permissions"}, policyKeys)
	for _, key := range keys {
		if _, ok := result[key]; !ok {
			t.Errorf("result has no %s: %v", key, result)
		}
	}
	if len(result) != len(keys) {
		t.Errorf("result = %v, want only the keys %v", result, keys)
	}
	if result["lba_version"] != version.Release {
		t.Errorf("lba_version = %v, want %s", result["lba_version"], version.Release)
	}
	if got := result["host_version"]; got != version.Release { // The release of the fake host hello.
		t.Errorf("host_version = %v, want %s", got, version.Release)
	}
	if got := policyOf(t, block); got != noPolicy {
		t.Errorf("policy = %+v, want %+v", got, noPolicy)
	}
	if result["permissions"] != permissionsSite {
		t.Errorf("permissions = %v", result["permissions"])
	}
	text, err := json.Marshal(block)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "browser_id") || strings.Contains(string(text), id) {
		t.Errorf("the block shows the browser id: %s", text)
	}
}

func TestBrowserStatusUnpaired(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	block := callStatus(t, cs, f, "b1")
	browser := wantHeader(t, block)
	for _, key := range []string{"label", "profile"} {
		if v, ok := browser[key]; !ok || v != nil {
			t.Errorf("%s = %v, want null", key, v)
		}
	}
	if got := block["result"].(map[string]any)["paired"]; got != false {
		t.Errorf("paired = %v", got)
	}
}

// TestBrowserStatusPaired holds rule 3 of schema/README.md: label and profile are
// strings exactly when paired is true.
func TestBrowserStatusPaired(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	h.pair(t, "b1", "Work", "Profile 1")
	f := h.connect(t, "b1")
	block := callStatus(t, cs, f, "b1")
	browser := wantHeader(t, block)
	if browser["label"] != "Work" || browser["profile"] != "Profile 1" {
		t.Errorf("browser = %v", browser)
	}
	if got := block["result"].(map[string]any)["paired"]; got != true {
		t.Errorf("paired = %v", got)
	}
}

func TestBrowserStatusNoBrowser(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	wantRefusal(t, mcpCall(t, cs, "browser_status", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
}

func TestBrowserStatusRefusalPasses(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	e := proto.MustError(proto.CodePolicyRestricted, "restricted", "Ask the user.", proto.SourceOrganization)
	ch := mcpSend(t.Context(), cs, "browser_status", "")
	f.refuse(t, "browser_status", e)
	block := mcpBlock(t, ch)
	wantRefusal(t, block, e.Code, e.Source)
	if block["message"] != e.Message || block["fix"] != e.Fix {
		t.Errorf("block = %v", block)
	}
}

// TestBrowserStatusHeaderAfterFailedInner has both inner requests fail, so the
// table has no name and only the outer answer can fill the header.
func TestBrowserStatusHeaderAfterFailedInner(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.dial(t)
	failure := proto.MustError(proto.CodeCDPError, "no status", retryFix, proto.SourceBuiltin)
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
	f.send(t, proto.NewResponseError(f.nextStatus(t).ID, failure))
	f.extHello(t, "b1", proto.ProtocolVersion)
	f.nextHello(t, "the repeat hello")
	f.send(t, proto.NewResponseError(f.nextStatus(t).ID, failure))
	h.waitStatus(t, f)
	if got := h.Browsers(); len(got) != 1 || got[0].Name != "" {
		t.Fatalf("browsers = %+v, want one with no name", got)
	}
	wantHeader(t, callStatus(t, cs, f, "b1"))
}

// TestChainBrowserFieldsReachHeader is the hop to #9 in the ## Chain of #16. The
// fields of the inner status reach the header of a tool that has none of its own.
func TestChainBrowserFieldsReachHeader(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "tab_list", "")
	f.answer(t, "tab_list")
	wantHeader(t, mcpBlock(t, ch))
}

// TestBrowserStatusStopped is spec 17.3 (Stop, item 3) on the fake link: an inner
// browser_status with stopped true gives result.stopped true, and the block passes
// the schema (blockOf checks it). With no key, the result has no stopped.
func TestBrowserStatusStopped(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	block := callStatusWith(t, cs, f, "b1", map[string]any{"stopped": true})
	wantHeader(t, block)
	if result := block["result"].(map[string]any); result["stopped"] != true {
		t.Errorf("result = %v, want stopped true", result)
	}
	if result := callStatus(t, cs, f, "b1")["result"].(map[string]any); result["stopped"] != nil {
		t.Errorf("result = %v, want no stopped", result)
	}
}
