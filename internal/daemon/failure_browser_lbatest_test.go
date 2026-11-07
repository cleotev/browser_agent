//go:build darwin && lbatest

package daemon

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakechrome"
)

// These tests hold the table of spec 17.1, Failure form, through the SDK. A failure
// names the browser if the call went to it or chose it. In every other case it stays
// in the code form.

// wantNoBrowserKey fails if a failure names a browser.
func wantNoBrowserKey(t *testing.T, block map[string]any) {
	t.Helper()
	if got, has := block["browser"]; has {
		t.Errorf("browser = %v, want no key: %v", got, block)
	}
}

// wantBrowserKey fails unless a failure names the browser of the status fixture, with
// these pairing fields. An unpaired browser has nil for both.
func wantBrowserKey(t *testing.T, block map[string]any, label, profile any) {
	t.Helper()
	want := map[string]any{
		"name": "Google Chrome", "label": label, "os": "macOS", "host": hostName(),
		"profile": profile, "chrome_version": "156.0.8078.80",
	}
	if got := block["browser"]; !reflect.DeepEqual(got, want) {
		t.Errorf("browser = %v, want %v", got, want)
	}
}

func TestFailureNoBrowserNoKey(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	block := mcpCall(t, cs, "tab_list", "")
	wantRefusal(t, block, proto.CodeNoBrowser, proto.SourceBuiltin)
	wantNoBrowserKey(t, block)
}

// TestFailureClosedLinkNoKey: the call went to a browser, and that browser is gone,
// so no_browser names none.
func TestFailureClosedLinkNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.nextTool(t, "navigate")
	f.close()
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeNoBrowser, proto.SourceBuiltin)
	wantNoBrowserKey(t, block)
}

func TestFailureAmbiguousNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	a, b := h.connectTwo(t)
	block := mcpCall(t, cs, "tab_list", "")
	wantRefusal(t, block, proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
	wantNoBrowserKey(t, block)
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
			block := mcpCall(t, cs, tt.tool, tt.args)
			wantRefusal(t, block, tt.code, proto.SourceBuiltin)
			wantNoBrowserKey(t, block)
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
		block := mcpBlock(t, ch)
		wantRefusal(t, block, proto.CodeNavigateFailed, proto.SourceBuiltin)
		wantBrowserKey(t, block, nil, nil)
	}
	block := mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeRepeatedFailure, proto.SourceBuiltin)
	wantNoBrowserKey(t, block)
	h.wantNoLines(t, f)
}

// TestFailureOnLinkNamesBrowser: every error that the extension answers on a link
// names the browser, also a bad_args from the extension.
func TestFailureOnLinkNamesBrowser(t *testing.T) {
	rows := []proto.Error{
		unknownTab(),
		navigateFailed(),
		detached(),
		proto.MustError(proto.CodeBadArgs, "no history entry", "Go to a URL.", proto.SourceBuiltin),
		proto.MustError(proto.CodePolicyRestricted, "blocked", "Ask the user.", proto.SourceOrganization),
	}
	for _, tt := range []struct {
		name           string
		pair           bool
		label, profile any
	}{
		{"unpaired", false, nil, nil},
		{"paired", true, "Work", "Profile 1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{})
			if tt.pair {
				h.pair(t, "b1", "Work", "Profile 1")
			}
			f := h.connect(t, "b1")
			for i, e := range rows {
				ch := mcpSend(t.Context(), cs, "tab_close", fmt.Sprintf(`{"tab_id":%d}`, i))
				f.refuse(t, "tab_close", e)
				block := mcpBlock(t, ch)
				wantRefusal(t, block, e.Code, e.Source)
				wantBrowserKey(t, block, tt.label, tt.profile)
			}
		})
	}
}

func TestFailureTimeoutNamesBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 30 * time.Millisecond }})
	h.connect(t, "b1")
	block := mcpCall(t, cs, "tab_list", "")
	wantRefusal(t, block, proto.CodeTimeout, proto.SourceBuiltin)
	wantBrowserKey(t, block, nil, nil)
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
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeCDPError, proto.SourceBuiltin)
	wantBrowserKey(t, block, nil, nil)

	ch = mcpSend(t.Context(), cs, "browser_status", "")
	f.answer(t, "browser_status") // An answer with no group.
	block = mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeCDPError, proto.SourceBuiltin)
	wantBrowserKey(t, block, nil, nil)
}

// TestFailureBlockedTabNamesBrowser: no envelope leaves, but the pick chose the link.
func TestFailureBlockedTabNamesBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	h.pair(t, "b1", "Work", "Profile 1")
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	block := mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	wantBrowserKey(t, block, "Work", "Profile 1")
	h.wantNoLines(t, f)
}

// TestFailureAsleepNamesChosenBrowser has both paths of a pick: a tool with a tab and
// a tool with none.
func TestFailureAsleepNamesChosenBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	h.sleep(t, f)
	for _, c := range []struct{ tool, args string }{{"tab_list", ""}, {"tab_close", `{"tab_id":12}`}} {
		block := mcpCall(t, cs, c.tool, c.args)
		wantRefusal(t, block, proto.CodeExtensionAsleep, proto.SourceBuiltin)
		wantBrowserKey(t, block, nil, nil)
	}
	h.wantNoLines(t, f)
}

// TestFailureAsleepNoIDNoKey: the link never named a browser.
func TestFailureAsleepNoIDNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = 10 * time.Millisecond }})
	h.sleep(t, h.dial(t))
	block := mcpCall(t, cs, "tab_list", "")
	wantRefusal(t, block, proto.CodeExtensionAsleep, proto.SourceBuiltin)
	wantNoBrowserKey(t, block)
}

// TestFailureMismatchMarkNoKey: the mark can come from any link, so it does not name
// a chosen browser. The other link here is a good one.
func TestFailureMismatchMarkNoKey(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	h.connect(t, "b1")
	f := h.dial(t)
	f.hello(t, otherVersion)
	h.waitMismatch(t, f)
	block := mcpCall(t, cs, "tab_list", "")
	wantRefusal(t, block, proto.CodeProtocolMismatch, proto.SourceBuiltin)
	wantNoBrowserKey(t, block)
}

// TestLaunchRefusalNoKey: a refusal of browser_launch itself names no browser, also
// when a browser is connected. It is one rule for a launch, so it also holds for the
// asleep browser that the call chose (spec 17.1, Failure form).
func TestLaunchRefusalNoKey(t *testing.T) {
	refusedBy := func(t *testing.T, block map[string]any, code proto.ErrorCode, source proto.ErrorSource) {
		t.Helper()
		wantRefusal(t, block, code, source)
		wantNoBrowserKey(t, block)
	}
	t.Run("unknown profile", func(t *testing.T) {
		_, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
		refusedBy(t, mcpCall(t, cs, "browser_launch", `{"profile":"Nopeprofile"}`), proto.CodeBadArgs, proto.SourceBuiltin)
	})
	t.Run("no profile data", func(t *testing.T) {
		_, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
		refusedBy(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeLaunchFailed, proto.SourceBuiltin)
	})
	t.Run("no extension", func(t *testing.T) {
		_, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		refusedBy(t, mcpCall(t, cs, "browser_launch", workArgs), proto.CodeExtensionMissing, proto.SourceBuiltin)
	})
	t.Run("declined", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		f.declineBind(t, "b1")
		refusedBy(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)
	})
	t.Run("two records", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
		h.pair(t, "b1", "Home", "Default")
		h.pair(t, "b2", "Work", "Profile 1")
		refusedBy(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
	})
	t.Run("asleep", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
		h.pair(t, "b1", "Work", "Profile 1")
		h.sleep(t, h.connect(t, "b1"))
		refusedBy(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeExtensionAsleep, proto.SourceBuiltin)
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
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeCDPError, proto.SourceBuiltin)
	wantBrowserKey(t, block, "Work", "Profile 1")
	h.wantRuns(t, 0)
}
