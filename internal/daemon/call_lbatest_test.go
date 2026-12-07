//go:build darwin && lbatest

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
)

// callAsync runs Call on a goroutine.
func callAsync(ctx context.Context, d *Daemon, tool string, args any) <-chan Reply {
	ch := make(chan Reply, 1)
	go func() { ch <- d.Call(ctx, tool, args) }()
	return ch
}

// controlAsync runs ControlTo on a goroutine.
func controlAsync(ctx context.Context, d *Daemon, id, name string, args any) <-chan Reply {
	ch := make(chan Reply, 1)
	go func() { ch <- d.ControlTo(ctx, id, name, args) }()
	return ch
}

// reply returns the end of a call, or fails at the deadline.
func reply(t *testing.T, ch <-chan Reply) Reply {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(deadline):
		t.Fatalf("the call did not end within %v", deadline)
		return Reply{}
	}
}

// wantCode fails unless r is a refusal with this code, source builtin, and a fix.
func wantCode(t *testing.T, r Reply, code proto.ErrorCode) {
	t.Helper()
	e := r.Envelope.Error
	if e == nil {
		t.Fatalf("want %s, got %+v", code, r.Envelope)
	}
	if e.Code != code {
		t.Fatalf("code %s, want %s (%s)", e.Code, code, e.Message)
	}
	if e.Source != proto.SourceBuiltin {
		t.Errorf("source %s, want builtin", e.Source)
	}
	if e.Fix == "" {
		t.Error("empty fix")
	}
}

// wantOK fails unless r is the successful answer to the request.
func wantOK(t *testing.T, r Reply) {
	t.Helper()
	if r.Envelope.OK == nil || !*r.Envelope.OK {
		t.Fatalf("want ok, got %+v", r.Envelope)
	}
}

// answer reads one request and sends a good response.
func answer(t *testing.T, f *fakeHost) proto.Envelope {
	t.Helper()
	req := f.next(t, "a request")
	f.ok(t, req.ID)
	return req
}

// wantNoPending fails unless no call waits on l.
func (h *testDaemon) wantNoPending(t *testing.T, l *link) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(l.pending); n != 0 {
		t.Errorf("%d pending entries, want 0", n)
	}
}

// padArgs returns args of one text field with n bytes.
func padArgs(n int) map[string]string { return map[string]string{"text": strings.Repeat("x", n)} }

// sizeOf returns the size of a request with a pad of n and a real id length. With
// client, the size is what the host sees.
func sizeOf(t *testing.T, d *Daemon, n int, client bool) int {
	t.Helper()
	e, err := proto.NewRequest(newID(), "navigate", padArgs(n))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if client {
		e.Client = d.client
	}
	raw, err := proto.Encode(e)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return len(raw)
}

func TestDefaultTimings(t *testing.T) {
	got := defaultTimings()
	want := timings{
		startWait:   2 * time.Second,
		pendingWait: 2 * time.Second,
		ping:        20 * time.Second,
		request:     35 * time.Second,
		linkGrace:   time.Second,
		serveWait:   500 * time.Millisecond,

		launchWait:    15 * time.Second,
		progressEvery: 5 * time.Second,
	}
	if got != want {
		t.Errorf("timings %+v, want %+v", got, want)
	}
}

func TestRequestCarriesClient(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", map[string]string{"url": "https://example.com/"})
	req := answer(t, f)
	wantOK(t, reply(t, ch))
	if req.Tool != "navigate" || req.Client != h.client {
		t.Errorf("request has tool %q client %q, want navigate and %s", req.Tool, req.Client, h.client)
	}
	if got := string(req.Args); got != `{"url":"https://example.com/"}` {
		t.Errorf("args %s", got)
	}
}

func TestControlKeepsArgsAbsent(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := controlAsync(t.Context(), h.Daemon, "b1", proto.ControlPing, nil)
	req := answer(t, f)
	wantOK(t, reply(t, ch))
	if req.Type != proto.TypeControl || req.Client != h.client || req.Args != nil {
		t.Errorf("control %+v", req)
	}
}

// A browser with no pairing record must still get its bind_prompt, while rule 1
// refuses it for a call.
func TestControlToUnpairedBrowser(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Profile: "Profile 1"}})
	f := h.connect(t, "b1")
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)

	ch := controlAsync(t.Context(), h.Daemon, "b1", proto.ControlBindPrompt, proto.BindPromptArgs{
		BrowserID: "b1", Label: "Default", ProfileDirectory: "Profile 1",
		ClientName: "claude-code", ClientPath: "/path/to/claude",
	})
	req := answer(t, f)
	r := reply(t, ch)
	wantOK(t, r)
	if req.Name != proto.ControlBindPrompt || r.Browser == nil || r.Browser.ID != "b1" {
		t.Errorf("control %+v, browser %+v", req, r.Browser)
	}
}

func TestControlToOneOfTwoBrowsers(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	a := h.connect(t, "b1")
	b := h.connect(t, "b2")
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeAmbiguousBrowser)

	ch := controlAsync(t.Context(), h.Daemon, "b2", proto.ControlPing, nil)
	answer(t, b)
	wantOK(t, reply(t, ch))
	h.wantNoLines(t, a)
}

func TestControlToNewestLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	older := h.connect(t, "b1")
	newer := h.connect(t, "b1")
	ch := controlAsync(t.Context(), h.Daemon, "b1", proto.ControlPing, nil)
	answer(t, newer)
	wantOK(t, reply(t, ch))
	h.wantNoLines(t, older)
}

func TestControlToNoLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	for _, id := range []string{"b2", ""} {
		r := h.ControlTo(t.Context(), id, proto.ControlPing, nil)
		wantCode(t, r, proto.CodeNoBrowser)
		if r.Browser != nil {
			t.Errorf("refusal has a browser: %+v", r.Browser)
		}
	}
	h.wantNoLines(t, f)
}

func TestControlToMismatchedLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.send(t, proto.NewResponseError("any", extensionMismatch()))
	h.waitMismatch(t, f)
	r := h.ControlTo(t.Context(), "b1", proto.ControlBindPrompt, nil)
	wantCode(t, r, proto.CodeProtocolMismatch)
	if r.Envelope.Error.Message != extensionMismatch().Message {
		t.Errorf("message %q", r.Envelope.Error.Message)
	}
	h.wantNoLines(t, f)
}

// A control has the limit of a native write. The 256 KB limit is for a request.
func TestControlToOverLimitRefused(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	r := h.ControlTo(t.Context(), "b1", proto.ControlSetTabMode, padArgs(proto.MaxNativeWrite))
	wantCode(t, r, proto.CodeBadArgs)
	if !strings.Contains(r.Envelope.Error.Message, "1 MiB") {
		t.Errorf("message %q does not name the control limit", r.Envelope.Error.Message)
	}
	h.wantNoLines(t, f)
}

// TestOversizeRequestRefusedBeforeWrite is AC 9.
func TestOversizeRequestRefusedBeforeWrite(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	r := h.Call(t.Context(), "navigate", padArgs(proto.MaxRequest))
	wantCode(t, r, proto.CodeBadArgs)
	if !strings.Contains(r.Envelope.Error.Message, "256 KB") {
		t.Errorf("message %q does not name the request limit", r.Envelope.Error.Message)
	}
	if r.Browser != nil {
		t.Errorf("refusal has a browser: %+v", r.Browser)
	}
	h.wantNoLines(t, f)
}

func TestRequestFitsOnlyWithoutClient(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	pad := proto.MaxRequest - sizeOf(t, h.Daemon, 0, false)
	if got := sizeOf(t, h.Daemon, pad, false); got != proto.MaxRequest {
		t.Fatalf("size without client is %d, want %d", got, proto.MaxRequest)
	}
	if got := sizeOf(t, h.Daemon, pad, true); got <= proto.MaxRequest {
		t.Fatalf("size with client is %d, want over %d", got, proto.MaxRequest)
	}
	wantCode(t, h.Call(t.Context(), "navigate", padArgs(pad)), proto.CodeBadArgs)
	h.wantNoLines(t, f)
}

func TestRequestExactLimitPasses(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	pad := proto.MaxRequest - sizeOf(t, h.Daemon, 0, true)
	ch := callAsync(t.Context(), h.Daemon, "navigate", padArgs(pad))
	raw := f.lines.next(t, "the request")
	if len(raw) != proto.MaxRequest {
		t.Errorf("request is %d bytes, want %d", len(raw), proto.MaxRequest)
	}
	req, err := proto.Decode(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	f.ok(t, req.ID)
	wantOK(t, reply(t, ch))
}

func TestArgsNotObjectBadArgs(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	wantCode(t, h.Call(t.Context(), "navigate", []int{1}), proto.CodeBadArgs)
	wantCode(t, h.ControlTo(t.Context(), "b1", proto.ControlSetTabMode, "text"), proto.CodeBadArgs)
	h.wantNoLines(t, f)
}

func TestTimeoutIsBuiltin(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 30 * time.Millisecond }})
	f := h.connect(t, "b1")
	r := reply(t, callAsync(t.Context(), h.Daemon, "navigate", nil))
	wantCode(t, r, proto.CodeTimeout)
	if r.Browser == nil || r.Browser.ID != "b1" {
		t.Errorf("browser %+v, want b1", r.Browser)
	}
	h.wantNoPending(t, f.l)
}

func TestCancelEndsWaitAtOnce(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = time.Hour }})
	f := h.connect(t, "b1")
	ctx, cancel := context.WithCancel(t.Context())
	ch := callAsync(ctx, h.Daemon, "navigate", nil)
	f.next(t, "the request")
	cancel()
	r := reply(t, ch)
	wantCode(t, r, proto.CodeTimeout)
	if !strings.Contains(r.Envelope.Error.Message, "cancelled") {
		t.Errorf("message %q", r.Envelope.Error.Message)
	}
	h.wantNoPending(t, f.l)
}

func TestExitEndsOpenCall(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = time.Hour }})
	f := h.connect(t, "b1")
	ch := callAsync(context.Background(), h.Daemon, "navigate", nil)
	f.next(t, "the request")
	h.cancel()
	if e := reply(t, ch).Envelope.Error; e == nil {
		t.Error("the call has no error")
	}
}

// nextCancel reads the next line that is not a hello, and fails unless it is the
// control cancel of request id.
func (f *fakeHost) nextCancel(t *testing.T, id string) proto.Envelope {
	t.Helper()
	e := f.nextControl(t, proto.ControlCancel)
	var args proto.CancelArgs
	if err := json.Unmarshal(e.Args, &args); err != nil {
		t.Fatalf("args: %v", err)
	}
	if args.ID != id {
		t.Fatalf("cancel of %q, want %q", args.ID, id)
	}
	return e
}

// wantNoCancel fails if the daemon wrote a control cancel to f so far. Other lines
// can be there.
func wantNoCancel(t *testing.T, h *testDaemon, f *fakeHost) {
	t.Helper()
	for _, e := range h.flush(t, f) {
		if e.Type == proto.TypeControl && e.Name == proto.ControlCancel {
			t.Errorf("a cancel left the daemon: %+v", e)
		}
	}
}

// TestCancelGoesToExtension is the daemon side of UC33 (spec 17.5, Cancel of a call):
// a cancel of the client sends the control cancel for the request that is out, on
// its link, and so does the stop of the send of a loop key whose last call left. Exit,
// the end of stdin, a control, and a call with no request out send none.
func TestCancelGoesToExtension(t *testing.T) {
	hour := func(tm *timings) { tm.request = time.Hour }
	t.Run("cancel", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: hour})
		f := h.connect(t, "b1")
		ctx, cancel := context.WithCancel(t.Context())
		ch := callAsync(ctx, h.Daemon, "navigate", nil)
		req := f.next(t, "the request")
		cancel()
		r := reply(t, ch)
		wantCode(t, r, proto.CodeTimeout)
		if !strings.Contains(r.Envelope.Error.Message, "cancelled") {
			t.Errorf("message %q", r.Envelope.Error.Message)
		}
		h.wantNoPending(t, f.l) // The control takes no entry.
		c := f.nextCancel(t, req.ID)
		f.ok(t, c.ID) // The daemon drops both answers.
		f.ok(t, req.ID)
		h.wantNoLines(t, f)
	})
	t.Run("loop key send", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ctx, cancel := context.WithCancel(t.Context())
		ch := mcpSend(ctx, cs, "act", clickArgs)
		f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
		f.promptResult(t, "p1", proto.AnswerAllow, nil)
		send := f.nextTool(t, "act")
		cancel()
		if r := mcpWait(t, ch); r.err == nil {
			t.Fatalf("a cancelled call ended with a result: %+v", r.res)
		}
		f.nextCancel(t, send.ID)
		waitUntil(t, "no wait", func() bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			return len(h.promptKeys) == 0 && len(h.prompts) == 0
		})
		h.waitNoPending(t, f)
	})
	// The join keeps the send after the allow, so the cancel of the first call sends
	// nothing, and the answer to that send is the outcome of the join.
	t.Run("loop key send with a live call", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ctx, cancel := context.WithCancel(t.Context())
		ch := mcpSend(ctx, cs, "act", clickArgs)
		f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
		h.waitPrompts(t, 1)
		join := mcpSend(t.Context(), cs, "act", clickArgs)
		f.sendPrompt(t, f.nextTool(t, "act").ID, "p1", siteGrant)
		f.promptResult(t, "p1", proto.AnswerAllow, nil)
		send := f.nextTool(t, "act")
		cancel()
		if r := mcpWait(t, ch); r.err == nil {
			t.Fatalf("a cancelled call ended with a result: %+v", r.res)
		}
		waitUntil(t, "the join alone on the key", func() bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			var calls []int
			for _, keys := range h.promptKeys {
				for _, w := range keys {
					calls = append(calls, len(w.calls))
				}
			}
			return slices.Equal(calls, []int{1})
		})
		h.wantNoLines(t, f)
		f.sendFixture(t, send.ID, "act")
		wantSuccess(t, mcpBlock(t, join))
	})
	// Exit cancels d.ctx, and serve holds, so the link stays open and a cancel that
	// went into its queue would show.
	t.Run("exit", func(t *testing.T) {
		held := make(chan struct{})
		h := startDaemon(t, daemonOpts{tune: hour, serve: func(context.Context, *Daemon) error {
			<-held
			return nil
		}})
		t.Cleanup(func() { close(held) }) // Before stop, which waits for serve.
		f := h.connect(t, "b1")
		ch := callAsync(context.Background(), h.Daemon, "navigate", nil)
		f.next(t, "the request")
		h.cancel()
		wantCode(t, reply(t, ch), proto.CodeTimeout)
		wantNoCancel(t, h, f)
	})
	t.Run("end of stdin", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: hour})
		f := h.connect(t, "b1")
		ctx, stop := context.WithCancelCause(t.Context())
		ch := callAsync(ctx, h.Daemon, "navigate", nil)
		f.next(t, "the request")
		stop(io.EOF) // As the SDK ends each handler when its read ends.
		wantCode(t, reply(t, ch), proto.CodeTimeout)
		wantNoCancel(t, h, f)
	})
	t.Run("control", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: hour})
		f := h.connect(t, "b1")
		ctx, cancel := context.WithCancel(t.Context())
		ch := controlAsync(ctx, h.Daemon, "b1", proto.ControlPing, nil)
		f.nextControl(t, proto.ControlPing)
		cancel()
		wantCode(t, reply(t, ch), proto.CodeTimeout)
		wantNoCancel(t, h, f)
	})
	t.Run("before the request left", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		wantCode(t, h.Call(ctx, "navigate", nil), proto.CodeTimeout)
		h.wantNoLines(t, f)
	})
}

// TestRouteAnsweredNilCDPIsEmpty shows that an answer with no list becomes an empty
// list, because null on an end line means that no list is known.
func TestRouteAnsweredNilCDPIsEmpty(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.answer(t, "navigate")
	if got := reply(t, ch).Envelope.CDP; got == nil || len(got) != 0 {
		t.Errorf("cdp = %#v, want an empty list", got)
	}

	ch = callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.refuse(t, "navigate", navigateFailed())
	if got := reply(t, ch).Envelope.CDP; got == nil || len(got) != 0 {
		t.Errorf("error: cdp = %#v, want an empty list", got)
	}
}

// TestRouteDaemonEndsKeepNilCDP covers each end where the daemon cannot know what
// the extension sent.
func TestRouteDaemonEndsKeepNilCDP(t *testing.T) {
	wantNil := func(t *testing.T, r Reply, code proto.ErrorCode) {
		t.Helper()
		wantCode(t, r, code)
		if r.Envelope.CDP != nil {
			t.Errorf("cdp = %#v, want nil", r.Envelope.CDP)
		}
	}
	t.Run("refused", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		wantNil(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)
	})
	t.Run("timed out", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 30 * time.Millisecond }})
		h.connect(t, "b1")
		wantNil(t, h.Call(t.Context(), "navigate", nil), proto.CodeTimeout)
	})
	t.Run("cancelled", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = time.Hour }})
		f := h.connect(t, "b1")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		ch := callAsync(ctx, h.Daemon, "navigate", nil)
		f.next(t, "the request")
		cancel()
		wantNil(t, reply(t, ch), proto.CodeTimeout)
	})
	t.Run("closed", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = time.Hour }})
		f := h.connect(t, "b1")
		ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
		f.next(t, "the request")
		f.close()
		wantNil(t, reply(t, ch), proto.CodeNoBrowser)
	})
}

// TestLateResponseDropped is AC 18: an answer after the wait ends does not panic,
// and the link still works.
func TestLateResponseDropped(t *testing.T) {
	check := func(t *testing.T, ctx context.Context, h *testDaemon, f *fakeHost, end func()) {
		ch := callAsync(ctx, h.Daemon, "navigate", nil)
		req := f.next(t, "the request")
		end()
		wantCode(t, reply(t, ch), proto.CodeTimeout)
		f.ok(t, req.ID)
		// The line of the next call comes after the late answer on the socket.
		ch = callAsync(t.Context(), h.Daemon, "navigate", nil)
		answer(t, f)
		wantOK(t, reply(t, ch))
	}
	t.Run("after timeout", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 200 * time.Millisecond }})
		f := h.connect(t, "b1")
		check(t, t.Context(), h, f, func() {})
	})
	t.Run("after cancel", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		check(t, ctx, h, f, func() {
			cancel()
			f.nextControl(t, proto.ControlCancel) // The cancel goes before the late answer.
		})
	})
}

// TestExtensionErrorKeepsFixAndCDP is AC 19. The times keep the ratio of spec
// 17.1: the extension gives up at 30 s, and the daemon at 35 s.
func TestExtensionErrorKeepsFixAndCDP(t *testing.T) {
	const extensionLimit = 3 * time.Second
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 3500 * time.Millisecond }})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	req := f.next(t, "the request")
	time.Sleep(extensionLimit)
	want := proto.MustError(proto.CodeNavigateFailed, "net::ERR_TIMED_OUT", "Check the address.", proto.SourceBuiltin)
	e := proto.NewResponseError(req.ID, want)
	e.CDP = []string{"Page.navigate"}
	f.send(t, e)
	r := reply(t, ch)
	if r.Envelope.Error == nil || *r.Envelope.Error != want {
		t.Fatalf("error %+v, want %+v", r.Envelope.Error, want)
	}
	if len(r.Envelope.CDP) != 1 || r.Envelope.CDP[0] != "Page.navigate" {
		t.Errorf("cdp %v", r.Envelope.CDP)
	}
	if r.Browser == nil || r.Browser.ID != "b1" {
		t.Errorf("browser %+v, want b1", r.Browser)
	}
}

// TestStoppedHostCannotHangCall stops the host with a request too big for the
// socket buffer, so the writer is stuck in Write. Then it fills the queue, so a
// call is stuck at the queue. ctx ends both calls, and a close ends the Write.
func TestStoppedHostCannotHangCall(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) {
		tm.request = time.Hour
		tm.pendingWait = 0 // A stopped host cannot answer the status.
	}})
	f := h.dialStopped(t)
	f.hello(t, proto.ProtocolVersion)
	f.extHello(t, "b1", proto.ProtocolVersion)
	h.waitBrowser(t, f)
	big := padArgs(proto.MaxRequest - 1024)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	wantCode(t, reply(t, callAsync(ctx, h.Daemon, "navigate", big)), proto.CodeTimeout)

	m, err := h.seal(mustRequest(t, "navigate"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	waitUntil(t, "a full queue", func() bool { return !f.l.tryEnqueue(m) })
	ctx, cancel = context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	wantCode(t, reply(t, callAsync(ctx, h.Daemon, "navigate", nil)), proto.CodeTimeout)
	h.mu.Lock()
	left, inner := len(f.l.pending), f.l.innerOpen // Only the unanswered status requests stay.
	h.mu.Unlock()
	if left != inner {
		t.Errorf("%d pending entries, want %d", left, inner)
	}

	f.l.conn.Close()
	waitUntil(t, "no link", func() bool { return len(h.openLinks()) == 0 })
	h.stop()
	if s := h.stderr.String(); strings.Contains(s, "still running") {
		t.Errorf("a goroutine stayed: %s", s)
	}
}

// mustRequest returns a request with a new id.
func mustRequest(t *testing.T, tool string) proto.Envelope {
	t.Helper()
	e, err := proto.NewRequest(newID(), tool, nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return e
}

func TestManyCallsOneLink(t *testing.T) {
	const calls = 50
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")

	replies := make([]<-chan Reply, calls)
	for i := range calls {
		replies[i] = callAsync(t.Context(), h.Daemon, "navigate", map[string]int{"n": i})
	}
	reqs := make([]proto.Envelope, calls)
	for i := range calls {
		reqs[i] = f.next(t, "a request")
	}
	rand.Shuffle(calls, func(i, j int) { reqs[i], reqs[j] = reqs[j], reqs[i] })
	for _, req := range reqs {
		var args struct {
			N int `json:"n"`
		}
		if err := json.Unmarshal(req.Args, &args); err != nil {
			t.Fatalf("args: %v", err)
		}
		e, err := proto.NewResponseOK(req.ID, args)
		if err != nil {
			t.Fatalf("response: %v", err)
		}
		f.send(t, e)
	}
	for i, ch := range replies {
		r := reply(t, ch)
		wantOK(t, r)
		if got, want := string(r.Envelope.Result), fmt.Sprintf(`{"n":%d}`, i); got != want {
			t.Errorf("call %d got %s", i, got)
		}
	}
	h.wantNoPending(t, f.l)
}

func TestReadLoopNotHeldByCall(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	req := f.next(t, "the request")

	f.detach(t, h, 12)
	var got []proto.Envelope
	waitUntil(t, "the event in the queue", func() bool {
		got = h.events.Drain()
		return len(got) > 0
	})
	if len(got) != 1 || got[0].Reason != proto.ReasonCanceledByUser || len(got[0].TabIDs) != 1 {
		t.Errorf("events %+v", got)
	}
	select {
	case r := <-ch:
		t.Fatalf("the call ended early: %+v", r)
	default:
	}
	f.ok(t, req.ID)
	wantOK(t, reply(t, ch))
}

// holdTune is the timing of a hold test: nothing but the event of the test ends it.
func holdTune(tm *timings) {
	tm.request = time.Hour
	tm.linkGrace = time.Hour
}

// sendWithCDP reads the next request and answers it with e and a list of one method.
func (f *fakeHost) sendWithCDP(t *testing.T, e proto.Error) {
	t.Helper()
	f.sendList(t, e, []string{"Page.navigate"})
}

// sendList reads the next request and answers it with e and this list.
func (f *fakeHost) sendList(t *testing.T, e proto.Error, cdp []string) {
	t.Helper()
	answer := proto.NewResponseError(f.next(t, "the request").ID, e)
	answer.CDP = cdp
	f.send(t, answer)
}

// wantOpen fails if the call ends within d.
func wantOpen(t *testing.T, ch <-chan Reply, d time.Duration) {
	t.Helper()
	select {
	case r := <-ch:
		t.Fatalf("the call ended early: %+v", r)
	case <-time.After(d):
	}
}

// TestTabLostAnswerThenLinkClose is the failure of issue 66: at a quit, the answer
// comes before the end of the link, and the client must get no_browser.
func TestTabLostAnswerThenLinkClose(t *testing.T) {
	navigated := []string{"Page.navigate"}
	for _, c := range []struct {
		name, tool string
		e          proto.Error
		cdp        []string
	}{
		{"unknown_tab", "navigate", unknownTab(), navigated},
		{"debugger_detached", "navigate", detached(), navigated},
		{"tab_open sends no CDP", "tab_open", unknownTab(), nil},
		{"a detach before the first command", "navigate", detached(), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := startDaemon(t, daemonOpts{settings: settingsWithLaunch(), tune: holdTune})
			f := h.connect(t, "b1")
			ch := callAsync(t.Context(), h.Daemon, c.tool, nil)
			f.sendList(t, c.e, c.cdp)
			f.close() // The socket keeps the order, so the answer is read first.
			r := reply(t, ch)
			wantCode(t, r, proto.CodeNoBrowser)
			if !strings.Contains(r.Envelope.Error.Fix, "browser_launch") {
				t.Errorf("fix %q", r.Envelope.Error.Fix)
			}
			if r.Browser != nil {
				t.Errorf("browser %+v, want nil", r.Browser)
			}
			if !slices.Equal(r.Envelope.CDP, c.cdp) {
				t.Errorf("cdp %v", r.Envelope.CDP)
			}
		})
	}
}

func TestTabLostAnswerStandsWhenLinkStays(t *testing.T) {
	const grace = 30 * time.Millisecond
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.linkGrace = grace }})
	f := h.connect(t, "b1")
	start := time.Now()
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.sendWithCDP(t, unknownTab())
	r := reply(t, ch)
	wantCode(t, r, proto.CodeUnknownTab)
	if got := time.Since(start); got < grace {
		t.Errorf("the call ended after %v, want at least %v", got, grace)
	}
	if r.Browser == nil || r.Browser.ID != "b1" {
		t.Errorf("browser %+v, want b1", r.Browser)
	}
	h.lose(t, f)
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)
}

// TestWrongTabSkipsHold is a model that passes a wrong id: the owner check of the
// extension answers before any CDP, so the call must not wait. tab_close on a tab that
// is gone has the same form.
func TestWrongTabSkipsHold(t *testing.T) {
	for _, c := range []struct {
		name, tool string
		cdp        []string
	}{
		{"no list", "navigate", nil},
		{"empty list", "navigate", []string{}},
		{"tab_close", "tab_close", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := startDaemon(t, daemonOpts{tune: holdTune})
			f := h.connect(t, "b1")
			ch := callAsync(t.Context(), h.Daemon, c.tool, nil)
			f.sendList(t, unknownTab(), c.cdp)
			wantCode(t, reply(t, ch), proto.CodeUnknownTab)
		})
	}
}

// TestHeldAnswerOneResultPerCall shows that a hold changes no count: each call has one
// result and one pair of audit lines, the fourth identical failure is refused, and it
// sends nothing.
func TestHeldAnswerOneResultPerCall(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.linkGrace = 10 * time.Millisecond }})
	f := h.connect(t, "b1")
	for range loopLimit {
		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		f.sendWithCDP(t, unknownTab())
		wantRefusal(t, mcpBlock(t, ch), proto.CodeUnknownTab, proto.SourceBuiltin)
	}
	block := mcpCall(t, cs, "navigate", goodNavigate)
	if block["code"] != string(proto.CodeRepeatedFailure) {
		t.Errorf("block = %v", block)
	}
	h.wantNoLines(t, f)
	lines := readAudit(t, auditPath(t))
	if len(lines) != 2*(loopLimit+1) {
		t.Errorf("audit lines = %d, want %d", len(lines), 2*(loopLimit+1))
	}
}

func TestOtherAnswersSkipHold(t *testing.T) {
	cdpError := proto.MustError(proto.CodeCDPError, "the command failed", "Try again.", proto.SourceBuiltin)
	for _, e := range []proto.Error{navigateFailed(), cdpError, waitEnded(), stoppedError()} {
		t.Run(string(e.Code), func(t *testing.T) {
			h := startDaemon(t, daemonOpts{tune: holdTune})
			f := h.connect(t, "b1")
			ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
			f.sendWithCDP(t, e)
			wantCode(t, reply(t, ch), e.Code)
		})
	}
	t.Run("ok", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{tune: holdTune})
		f := h.connect(t, "b1")
		ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
		answer(t, f)
		wantOK(t, reply(t, ch))
	})
}

// The hold comes after the request wait, so an answer that comes late in the wait
// still gets it.
func TestHoldOutlastsRequestLimit(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: settingsWithLaunch(), tune: func(tm *timings) {
		tm.request = 200 * time.Millisecond
		tm.linkGrace = time.Hour
	}})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.sendWithCDP(t, unknownTab())
	wantOpen(t, ch, 300*time.Millisecond)
	f.close()
	wantCode(t, reply(t, ch), proto.CodeNoBrowser)
}

func TestHoldEndsOnCancel(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: holdTune})
	f := h.connect(t, "b1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := callAsync(ctx, h.Daemon, "navigate", nil)
	f.sendWithCDP(t, unknownTab())
	wantOpen(t, ch, 100*time.Millisecond)
	cancel()
	wantCode(t, reply(t, ch), proto.CodeUnknownTab)
}

func TestHoldEndsAtExit(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: holdTune})
	f := h.connect(t, "b1")
	ch := callAsync(context.Background(), h.Daemon, "navigate", nil)
	f.sendWithCDP(t, unknownTab())
	wantOpen(t, ch, 50*time.Millisecond)
	h.cancel()
	// Exit can come first or the link end can, and in both the browser is not gone.
	if e := reply(t, ch).Envelope.Error; e == nil || e.Code == proto.CodeNoBrowser {
		t.Errorf("error %+v, want unknown_tab or the cancel of exit", e)
	}
}

// The hold is tied to the link of the call, so a newer link does not end it, and a
// close of the older link does not end the newer one.
func TestHoldOnOlderLinkWithNewerLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: holdTune})
	older := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	older.sendWithCDP(t, unknownTab())
	newer := h.connect(t, "b1")
	wantOpen(t, ch, 50*time.Millisecond)
	older.close()
	wantCode(t, reply(t, ch), proto.CodeNoBrowser)

	ch = callAsync(t.Context(), h.Daemon, "navigate", nil)
	answer(t, newer)
	wantOK(t, reply(t, ch))
}

func TestOtherLinkCloseLeavesHold(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: holdTune})
	a := h.connect(t, "b1")
	b := h.connect(t, "b2")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := make(chan Reply, 1)
	go func() { ch <- h.CallTo(ctx, "b1", "navigate", nil) }()
	a.sendWithCDP(t, unknownTab())
	h.lose(t, b)
	wantOpen(t, ch, 50*time.Millisecond)
	cancel()
	wantCode(t, reply(t, ch), proto.CodeUnknownTab)
}

// An event that comes during the hold goes out on the held answer, as on any next
// result. The block of its tab stays for the next call on that tab.
func TestEventDuringHoldOnHeldAnswer(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.linkGrace = 500 * time.Millisecond }})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.sendWithCDP(t, detached())
	f.detach(t, h, 12)
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	if got := eventsOf(block); len(got) != 1 {
		t.Errorf("events = %v, want one", got)
	}

	block = mcpCall(t, cs, "navigate", goodNavigate)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	if got := eventsOf(block); len(got) != 0 {
		t.Errorf("the event came twice: %v", got)
	}
	h.wantNoLines(t, f)
}

// TestStoppedSkipsHold is spec 17.3 (Stop, item 2): with the one-second hold of
// spec 17.1, a stopped answer with a CDP list still reaches the caller at once.
func TestStoppedSkipsHold(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.linkGrace = time.Second }})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	start := time.Now()
	f.sendWithCDP(t, stoppedError())
	wantCode(t, reply(t, ch), proto.CodeStopped)
	if got := time.Since(start); got >= 100*time.Millisecond {
		t.Errorf("the answer took %v, want under 100ms", got)
	}
}
