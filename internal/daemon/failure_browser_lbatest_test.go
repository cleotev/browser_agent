//go:build darwin && lbatest

package daemon

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakechrome"
)

// These tests hold the cases of spec 17.1, Failure form, through the SDK.
// TestComposeFailureKeepsCodeForm has the case of a browser with no name.

// wantUnnamed fails unless block is a failure with this code and source that names no
// browser.
func wantUnnamed(t *testing.T, block map[string]any, code proto.ErrorCode, source proto.ErrorSource) {
	t.Helper()
	wantRefusal(t, block, code, source)
	if got, has := block["browser"]; has {
		t.Errorf("browser = %v, want no key: %v", got, block)
	}
}

// wantNamed fails unless block is a failure with this code and source that names the
// browser of the status fixture, with these pairing fields. An unpaired browser has
// nil for both.
func wantNamed(t *testing.T, block map[string]any, code proto.ErrorCode, source proto.ErrorSource, label, profile any) {
	t.Helper()
	wantRefusal(t, block, code, source)
	got, _ := block["browser"].(map[string]any)
	wantFixtureBrowser(t, got)
	if got["host"] != hostName() || got["label"] != label || got["profile"] != profile {
		t.Errorf("browser = %v, want host %s, label %v, profile %v", got, hostName(), label, profile)
	}
}

func TestFailureNoBrowserNoKey(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	wantUnnamed(t, mcpCall(t, cs, "tab_list", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
}

// TestFailureClosedLinkNoKey: the call went to a browser, and that link is gone, so
// no_browser names none.
func TestFailureClosedLinkNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.nextTool(t, "navigate")
	f.close()
	wantUnnamed(t, mcpBlock(t, ch), proto.CodeNoBrowser, proto.SourceBuiltin)
}

func TestFailureAmbiguousNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	a, b := h.connectTwo(t)
	wantUnnamed(t, mcpCall(t, cs, "tab_list", ""), proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
	h.wantNoLines(t, a, b)
}

// TestFailureBeforeLinkNoKey has a browser connected. These calls end before any pick,
// so they name no browser.
func TestFailureBeforeLinkNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	h.pair(t, "b1", "Work", "Profile 1")
	f := h.connect(t, "b1")
	oversize := fmt.Sprintf(`{"tab_id":12,"cursor":%q}`, strings.Repeat("x", proto.MaxRequest))
	for _, tt := range []struct {
		name, tool, args string
		code             proto.ErrorCode
	}{
		{"missing argument", "navigate", `{"tab_id":12}`, proto.CodeBadArgs},
		{"data URL", "navigate", `{"tab_id":12,"url":"data:text/html,x"}`, proto.CodeBadArgs},
		{"chrome URL", "navigate", `{"tab_id":12,"url":"chrome://version"}`, proto.CodeNotAttachable},
		{"unknown tool", "no_such_tool", `{"x":1}`, proto.CodeBadArgs},
		{"over the limit", "page_text", oversize, proto.CodeBadArgs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wantUnnamed(t, mcpCall(t, cs, tt.tool, tt.args), tt.code, proto.SourceBuiltin)
			h.wantNoLines(t, f)
		})
	}
}

// TestFailureRepeatedNoKey: the breaker refuses before any pick, also after failures
// that named the browser.
func TestFailureRepeatedNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for range 3 {
		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		f.refuse(t, "navigate", navigateFailed())
		wantNamed(t, mcpBlock(t, ch), proto.CodeNavigateFailed, proto.SourceBuiltin, nil, nil)
	}
	wantUnnamed(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestFailureOnLinkNamesBrowser: every error that the extension answers on a link
// names the browser, also a bad_args from the extension. Each call has its own tab id,
// so the loop breaker does not count them as one call.
func TestFailureOnLinkNamesBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for i, e := range []proto.Error{
		unknownTab(),
		navigateFailed(),
		detached(),
		proto.MustError(proto.CodeBadArgs, "no history entry", "Go to a URL.", proto.SourceBuiltin),
		proto.MustError(proto.CodePolicyRestricted, "blocked", "Ask the user.", proto.SourceOrganization),
	} {
		ch := mcpSend(t.Context(), cs, "tab_close", fmt.Sprintf(`{"tab_id":%d}`, i))
		f.refuse(t, "tab_close", e)
		wantNamed(t, mcpBlock(t, ch), e.Code, e.Source, nil, nil)
	}
}

func TestFailureTimeoutNamesBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 30 * time.Millisecond }})
	h.connect(t, "b1")
	wantNamed(t, mcpCall(t, cs, "tab_list", ""), proto.CodeTimeout, proto.SourceBuiltin, nil, nil)
}

// TestFailureBadResponseNamesBrowser: the browser answered, so a bad answer names it.
func TestFailureBadResponseNamesBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")

	ch := mcpSend(t.Context(), cs, "tab_list", "")
	bad, err := proto.NewResponseOK(f.nextTool(t, "tab_list").ID, map[string]any{"tab_id": -1})
	if err != nil {
		t.Fatal(err)
	}
	f.send(t, bad)
	wantNamed(t, mcpBlock(t, ch), proto.CodeCDPError, proto.SourceBuiltin, nil, nil)

	ch = mcpSend(t.Context(), cs, "browser_status", "")
	f.answer(t, "browser_status") // An answer with no group.
	wantNamed(t, mcpBlock(t, ch), proto.CodeCDPError, proto.SourceBuiltin, nil, nil)
}

// TestFailureBlockedTabNamesBrowser: no envelope leaves, but the pick chose the link.
func TestFailureBlockedTabNamesBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	h.pair(t, "b1", "Work", "Profile 1")
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	wantNamed(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeDebuggerDetached, proto.SourceBuiltin, "Work", "Profile 1")
	h.wantNoLines(t, f)
}

// TestFailureAsleepNamesChosenBrowser has both paths of a pick: a tool with a tab and
// a tool with none.
func TestFailureAsleepNamesChosenBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	h.sleep(t, f)
	for _, c := range []struct{ tool, args string }{{"tab_list", ""}, {"tab_close", `{"tab_id":12}`}} {
		wantNamed(t, mcpCall(t, cs, c.tool, c.args), proto.CodeExtensionAsleep, proto.SourceBuiltin, nil, nil)
	}
	h.wantNoLines(t, f)
}

// TestFailureAsleepNoIDNoKey: the link never named a browser.
func TestFailureAsleepNoIDNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = 10 * time.Millisecond }})
	h.sleep(t, h.dial(t))
	wantUnnamed(t, mcpCall(t, cs, "tab_list", ""), proto.CodeExtensionAsleep, proto.SourceBuiltin)
}

// TestFailureMismatchMarkNoKey: the mark can come from any link, so it does not name
// a chosen browser. The other link here is a good one.
func TestFailureMismatchMarkNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	h.connect(t, "b1")
	f := h.dial(t)
	f.hello(t, otherVersion)
	h.waitMismatch(t, f)
	wantUnnamed(t, mcpCall(t, cs, "tab_list", ""), proto.CodeProtocolMismatch, proto.SourceBuiltin)
}

// TestLaunchRefusalNoKey: a refusal of browser_launch itself names no browser, also
// when a browser is connected. It is one rule for a launch, so it also holds for the
// asleep browser that the call chose (spec 17.1, Failure form).
func TestLaunchRefusalNoKey(t *testing.T) {
	t.Run("unknown profile", func(t *testing.T) {
		_, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
		wantUnnamed(t, mcpCall(t, cs, "browser_launch", `{"profile":"Nopeprofile"}`), proto.CodeBadArgs, proto.SourceBuiltin)
	})
	t.Run("no profile data", func(t *testing.T) {
		_, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
		wantUnnamed(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeLaunchFailed, proto.SourceBuiltin)
	})
	t.Run("no extension", func(t *testing.T) {
		_, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		wantUnnamed(t, mcpCall(t, cs, "browser_launch", workArgs), proto.CodeExtensionMissing, proto.SourceBuiltin)
	})
	t.Run("declined", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		f.declineBind(t, "b1")
		wantUnnamed(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)
	})
	t.Run("two records", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
		h.pair(t, "b1", "Home", "Default")
		h.pair(t, "b2", "Work", "Profile 1")
		wantUnnamed(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
	})
	t.Run("asleep", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
		h.pair(t, "b1", "Work", "Profile 1")
		h.sleep(t, h.connect(t, "b1"))
		wantUnnamed(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeExtensionAsleep, proto.SourceBuiltin)
	})
}

// TestLaunchStatusFailureNamesBrowser: the status of browser_launch is a call on a
// link, so its failure names that browser.
func TestLaunchStatusFailureNamesBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
	h.pair(t, "b1", "Work", "Profile 1")
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	f.refuse(t, "browser_status", proto.MustError(proto.CodeCDPError, "read failed", retryFix, proto.SourceBuiltin))
	wantNamed(t, mcpBlock(t, ch), proto.CodeCDPError, proto.SourceBuiltin, "Work", "Profile 1")
	h.wantRuns(t, 0)
}
