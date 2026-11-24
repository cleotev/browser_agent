//go:build darwin && lbatest

package daemon

import (
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

// sendPrompt answers request id with ok false and the prompt pid of g.
func (f *fakeHost) sendPrompt(t *testing.T, id, pid string, g proto.Grant) {
	t.Helper()
	e := promptOf(pid, g)
	e.V, e.ID, e.Type = proto.ProtocolVersion, id, proto.TypeResponse
	f.send(t, e)
}

// promptResult sends the prompt_result of pid, as the host does: with no client.
func (f *fakeHost) promptResult(t *testing.T, pid, answer string, e *proto.Error) {
	t.Helper()
	f.send(t, promptResultOf(pid, answer, "", e))
}

// waitPrompts waits until the daemon holds n prompts that calls wait on.
func (h *testDaemon) waitPrompts(t *testing.T, n int) {
	t.Helper()
	waitUntil(t, "the wait", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.prompts) == n
	})
}

// TestChainPromptReachesSecondSend is the hop test of the ## Chain of issue 245. An MCP
// act with only tab_id, action, and ref gets a response with prompt. No request leaves
// before the answer. After allow, the fake host reads a second request with the same
// tool and args and a new id, the answer to it is the MCP result, and the end line has
// the prompt keys. A daemon that drops the prompt sends no second request.
func TestChainPromptReachesSecondSend(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "act", clickArgs)
	first := f.nextTool(t, "act")
	f.sendPrompt(t, first.ID, "p1", siteGrant)
	time.Sleep(promptQuiet)
	h.wantNoLines(t, f)

	f.promptResult(t, "p1", proto.AnswerAllow, nil)
	second := f.nextTool(t, "act")
	if second.ID == first.ID || string(second.Args) != string(first.Args) {
		t.Errorf("second request %s %s, want a new id and the args %s", second.ID, second.Args, first.Args)
	}
	f.sendFixture(t, second.ID, "act")
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	if result, _ := block["result"].(map[string]any); result["generation"] != float64(4) {
		t.Errorf("result = %v, want the answer to the second request", block["result"])
	}
	wantNoPromptKeys(t, block)

	_, end := wantPair(t, "act")
	if rules, _ := end["rules"].([]any); len(rules) != 1 || rules[0] != proto.RuleSite {
		t.Errorf("rules = %v", end["rules"])
	}
	if end["source"] != string(proto.SourceBuiltin) || end["site"] != siteGrant.Site || end["answer"] != proto.ChoiceOnce {
		t.Errorf("end line = %v", end)
	}
	if _, ok := end["joined"]; ok {
		t.Errorf("the call that opened the wait has joined: %v", end)
	}
}

// TestPromptProgressOnlyWithToken: a call with a token gets notes that rise from 1, also
// across two prompts of one call. A call with no token gets none, while a witness with
// a token on the same prompt gets three (the model of TestBindProgressOnlyWithToken).
func TestPromptProgressOnlyWithToken(t *testing.T) {
	t.Run("with a token", func(t *testing.T) {
		h, cs, notes := startProgressDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ch := mcpSendToken(t.Context(), cs, "act", clickArgs, "tok")
		f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
		waitUntil(t, "three notes", func() bool { return len(notes.of("tok")) >= 3 })
		f.promptResult(t, "p1", proto.AnswerAllow, nil)
		f.sendPrompt(t, f.nextTool(t, "act").ID, "p2", protectedGrant)
		n := len(notes.of("tok"))
		waitUntil(t, "three notes on the second prompt", func() bool { return len(notes.of("tok")) >= n+3 })
		f.promptResult(t, "p2", proto.AnswerAllow, nil)
		f.sendFixture(t, f.nextTool(t, "act").ID, "act")
		wantSuccess(t, mcpBlock(t, ch))
		for i, got := range notes.of("tok") {
			if got != float64(i+1) {
				t.Errorf("note %d is %v, want a rising row from 1", i, got)
			}
		}
	})

	// The witness has other arguments, so it is no join: it meets the same prompt with
	// its own request. It starts after tokenRead shows that the call with no token made
	// its choice, so any ticker of that call is older than the one of the witness.
	t.Run("no token", func(t *testing.T) {
		opts := daemonOpts{}
		read := make(chan struct{}, 1)
		addTune(&opts, func(tm *timings) { tm.tokenRead = read })
		h, cs, notes := startProgressDaemon(t, opts)
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "act", clickArgs)
		f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
		waitChanged(t, read, "the ticker choice of the call with no token")
		witness := mcpSendToken(t.Context(), cs, "act", `{"tab_id":12,"action":"click","ref":"e2"}`, "tok")
		f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
		waitUntil(t, "three notes of the witness", func() bool { return len(notes.of("tok")) >= 3 })
		f.promptResult(t, "p1", proto.AnswerDecline, &notAllowed)
		wantRefusal(t, mcpBlock(t, ch), proto.CodeSiteNotAllowed, proto.SourceUser)
		wantRefusal(t, mcpBlock(t, witness), proto.CodeSiteNotAllowed, proto.SourceUser)
		if n := notes.count(); n != 1 {
			t.Errorf("%d tokens have notes, want only the witness", n)
		}
	})
}

// TestPromptEventRightAfterResponse: the fake host writes the response with prompt and
// its prompt_result at once, so the read loop takes the event before the call reads
// the response. The call ends with the decline of the event.
func TestPromptEventRightAfterResponse(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "act", clickArgs)
	f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
	f.promptResult(t, "p1", proto.AnswerDecline, &notAllowed)
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeSiteNotAllowed, proto.SourceUser)
	if block["message"] != notAllowed.Message || block["fix"] != notAllowed.Fix {
		t.Errorf("block = %v, want the error of the event", block)
	}
	wantNoPromptKeys(t, block)
	_, end := wantPair(t, "act")
	if end["answer"] != proto.AnswerDecline || end["code"] != string(proto.CodeSiteNotAllowed) {
		t.Errorf("end line = %v", end)
	}
}

// TestPromptLinkCloseEndsWait: the link that carried the response with prompt closes,
// and the call ends with no_browser within 1 second. This holds while a second link of
// the same browser stays open (ruling R15).
func TestPromptLinkCloseEndsWait(t *testing.T) {
	for _, links := range []int{1, 2} {
		t.Run(map[int]string{1: "one link", 2: "two links"}[links], func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{})
			var older *fakeHost
			if links == 2 {
				older = h.connect(t, "b1")
			}
			f := h.connect(t, "b1") // The newest link carries the call.
			ch := mcpSend(t.Context(), cs, "act", clickArgs)
			f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
			h.waitPrompts(t, 1)
			start := time.Now()
			f.close()
			block := mcpBlock(t, ch)
			if took := time.Since(start); took > time.Second {
				t.Errorf("the call ended %v after the close", took)
			}
			wantRefusal(t, block, proto.CodeNoBrowser, proto.SourceBuiltin)
			wantNoPromptKeys(t, block)
			if older != nil {
				h.wantNoLines(t, older)
				if got := h.browserIDs(); len(got) != 1 {
					t.Errorf("browsers %v, want the one of the older link", got)
				}
			}
		})
	}
}

// pinnedOnWork starts an act on two paired browsers with Work (b1, Profile 1) the
// choice, answers its first request on Work with the prompt p1, and then makes Home
// (b2, Profile 2) the choice. It returns the call, Work, and Home (issue 304).
func pinnedOnWork(t *testing.T) (h *testDaemon, cs *mcp.ClientSession, ch <-chan mcpReply, work, home *fakeHost) {
	t.Helper()
	h, cs = startMCPDaemon(t, daemonOpts{})
	work, home = h.connectTwo(t)
	h.SetChoice("Profile 1")
	ch = mcpSend(t.Context(), cs, "act", clickArgs)
	work.sendPrompt(t, work.nextTool(t, "act").ID, "p1", siteGrant)
	h.waitPrompts(t, 1)
	h.SetChoice("Profile 2")
	return h, cs, ch, work, home
}

// wantOn fails unless block is a success whose header names the browser of the status
// fixture with this label and profile.
func wantOn(t *testing.T, block map[string]any, label, profile string) {
	t.Helper()
	if b := wantHeader(t, block); b["label"] != label || b["profile"] != profile {
		t.Errorf("browser = %v, want %s in %s", b, label, profile)
	}
}

// wantWork is wantOn for Work in Profile 1.
func wantWork(t *testing.T, block map[string]any) { t.Helper(); wantOn(t, block, "Work", "Profile 1") }

// TestPromptPinAfterAllow is AC1 of issue 304: the choice moves to Home while the
// prompt of Work is open, and the send after the allow still goes to Work. Home gets
// no request (rule R1).
func TestPromptPinAfterAllow(t *testing.T) {
	h, _, ch, work, home := pinnedOnWork(t)
	work.promptResult(t, "p1", proto.AnswerAllow, nil)
	work.sendFixture(t, work.nextTool(t, "act").ID, "act")
	wantWork(t, mcpBlock(t, ch))
	h.wantNoLines(t, home)
}

// TestPromptPinGone is AC2 of issue 304: Work goes away while the call is pinned to it,
// and the call ends with no_browser that names Work. Home, the choice, gets no
// request: after the allow, and when the link closes during the prompt.
func TestPromptPinGone(t *testing.T) {
	t.Run("after the allow", func(t *testing.T) {
		h, _, ch, work, home := pinnedOnWork(t)
		work.promptResult(t, "p1", proto.AnswerAllow, nil)
		work.close()
		wantNamed(t, mcpBlock(t, ch), proto.CodeNoBrowser, proto.SourceBuiltin, "Work", "Profile 1")
		h.wantNoLines(t, home)
	})
	t.Run("during the prompt", func(t *testing.T) {
		h, _, ch, work, home := pinnedOnWork(t)
		work.close()
		wantNamed(t, mcpBlock(t, ch), proto.CodeNoBrowser, proto.SourceBuiltin, "Work", "Profile 1")
		h.wantNoLines(t, home)
	})
}

// TestPromptPinJoin is AC3 of issue 304: an identical call joins the wait of Work
// after the choice moved to Home. Its one request goes to Work, so does the send after
// the allow, and both calls take the outcome of Work.
func TestPromptPinJoin(t *testing.T) {
	h, cs, ch, work, home := pinnedOnWork(t)
	join := mcpSend(t.Context(), cs, "act", clickArgs)
	work.sendPrompt(t, work.nextTool(t, "act").ID, "p1", siteGrant)
	work.promptResult(t, "p1", proto.AnswerAllow, nil)
	work.sendFixture(t, work.nextTool(t, "act").ID, "act")
	wantWork(t, mcpBlock(t, ch))
	wantWork(t, mcpBlock(t, join))
	h.wantNoLines(t, work, home)
}
