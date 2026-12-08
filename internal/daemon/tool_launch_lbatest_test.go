//go:build darwin && lbatest

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakechrome"
)

const (
	// twoProfiles has last_used Default, so a dropped profile picks Default.
	twoProfiles = `{"profile":{"last_used":"Default","info_cache":{"Default":{"name":"Home"},"Profile 1":{"name":"Work"}}}}`

	workArgs = `{"profile":"Work"}`

	// untilStop keeps the fake running until a test makes the file stop.
	untilStop = `while [ ! -e "$dir/stop" ]; do sleep 0.01; done; exit 21`
)

// workRecord is the record that a confirm of browser b1 for workArgs writes.
var workRecord = pairing.Record{BrowserID: "b1", Label: "Work", ProfileDirectory: "Profile 1"}

// chromeFolder returns the folder of the fake under root.
func chromeFolder(root string) string { return filepath.Join(root, "bin") }

// writeLocalState writes Chrome's profile data under the current root.
func writeLocalState(t *testing.T, body string) {
	t.Helper()
	path, err := paths.LocalStatePath()
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("folder: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// launchOpts returns a daemon with launch on and a fake Chrome. state is the body
// of Local State, and "" leaves the file out.
func launchOpts(t *testing.T, tail fakechrome.Tail, state string) daemonOpts {
	t.Helper()
	return daemonOpts{
		settings: settingsWithLaunch(),
		before: func(root string) {
			t.Cleanup(waitProcesses) // After the cleanup of the fake, before the root goes.
			fakechrome.Write(t, paths.ChromePath(), tail)
			if state != "" {
				writeLocalState(t, state)
			}
		},
	}
}

// noEndWindow proves an early return: the window itself never ends.
func noEndWindow(tm *timings) { tm.launchWait = time.Hour }

// windowByHand adds to the tune of opts, so that only endWindow ends a launch
// window, and returns the end for endWindow. A test that dials a host inside the
// window uses it, so a slow host cannot race a clock (issues 95 and 99).
func windowByHand(opts *daemonOpts) chan<- time.Time {
	end := make(chan time.Time)
	addTune(opts, func(tm *timings) { tm.windowEnd = end })
	return end
}

// addTune runs f after the tune that opts already has, so the earlier tune stays.
func addTune(opts *daemonOpts, f func(*timings)) {
	tune := opts.tune
	opts.tune = func(tm *timings) {
		if tune != nil {
			tune(tm)
		}
		f(tm)
	}
}

// endWindow ends the launch window of a daemon whose windowEnd is end. end has no
// buffer, so the send returns only when an open window takes it. A call that ended
// its window first leaves no taker, and the test fails at the deadline.
func endWindow(t *testing.T, end chan<- time.Time) {
	t.Helper()
	select {
	case end <- time.Now():
	case <-time.After(deadline):
		t.Fatalf("no open launch window took the end within %v", deadline)
	}
}

// readByHand adds to the tune of opts, so that the launch window reports when
// started becomes true, and returns that report for stopFake (issue 103). The report
// has a buffer, because the window does not wait for a taker. It holds one report,
// so it serves one call that runs Chrome.
func readByHand(opts *daemonOpts) <-chan struct{} {
	read := make(chan struct{}, 1)
	addTune(opts, func(tm *timings) { tm.startedRead = read })
	return read
}

// waitRuns waits until the fake has logged n runs.
func (h *testDaemon) waitRuns(t *testing.T, n int) []fakechrome.Run {
	t.Helper()
	return fakechrome.WaitRuns(t, chromeFolder(h.root), n, deadline)
}

// wantRuns fails unless this daemon started exactly n processes, and returns their
// logs. The guard counts a start at once, and a log can come after the end of a
// call, so the count is the proof of "no other run".
func (h *testDaemon) wantRuns(t *testing.T, n int) []fakechrome.Run {
	t.Helper()
	if got := guardCount() - h.procs; got != n {
		t.Errorf("%d starts, want %d", got, n)
	}
	return h.waitRuns(t, n)
}

// wantArgs fails unless the only argument of run is this profile directory.
func wantArgs(t *testing.T, run fakechrome.Run, dir string) {
	t.Helper()
	if want := []string{"--profile-directory=" + dir}; !slices.Equal(run.Args, want) {
		t.Errorf("args %q, want %q", run.Args, want)
	}
}

// process returns process i of this daemon when the guard holds it.
func (h *testDaemon) process(t *testing.T, i int) *launch.Process {
	t.Helper()
	waitUntil(t, "a process", func() bool { return guardCount() > h.procs+i })
	guardMu.Lock()
	defer guardMu.Unlock()
	return guardProcs[h.procs+i]
}

// waitProcesses waits for each process that the guard let start, or the deadline. A
// late run writes its log into a root that a cleanup is removing, and the root then
// stays behind.
func waitProcesses() {
	guardMu.Lock()
	procs := slices.Clone(guardProcs)
	guardMu.Unlock()
	limit := time.After(deadline)
	for _, p := range procs {
		select {
		case <-p.Done():
		case <-limit:
			return
		}
	}
}

// waitExit waits for process i to end.
func (h *testDaemon) waitExit(t *testing.T, i int) {
	t.Helper()
	select {
	case <-h.process(t, i).Done():
	case <-time.After(deadline):
		t.Fatalf("process %d did not exit within %v", i, deadline)
	}
}

// stopFake ends an untilStop fake after read shows that the window has read started
// at the hello, and waits for the exit. read comes from readByHand.
func (h *testDaemon) stopFake(t *testing.T, read <-chan struct{}) {
	t.Helper()
	select {
	case <-read:
	case <-time.After(deadline):
		t.Fatalf("the launch window did not read started within %v", deadline)
	}
	if err := os.WriteFile(filepath.Join(chromeFolder(h.root), "stop"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.waitExit(t, 0)
}

// waitChoice waits for the choice of the daemon.
func (h *testDaemon) waitChoice(t *testing.T, dir string) {
	t.Helper()
	waitUntil(t, "the choice "+dir, func() bool { return h.view().choice == dir })
}

// wantChoice fails unless the daemon has this choice now.
func (h *testDaemon) wantChoice(t *testing.T, dir string) {
	t.Helper()
	if got := h.view().choice; got != dir {
		t.Errorf("choice %q, want %q", got, dir)
	}
}

// failCount returns the loop count of one call.
func (d *Daemon) failCount(tool, args string) int {
	key := loopKey(tool, canonicalArgs(json.RawMessage(args)))
	d.loop.mu.Lock()
	defer d.loop.mu.Unlock()
	return d.loop.fails[key]
}

// wantRecords fails unless the pairing file holds exactly these records.
func (h *testDaemon) wantRecords(t *testing.T, want ...pairing.Record) {
	t.Helper()
	got, err := h.store.Read()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("records %+v, want %+v", got, want)
	}
}

// waitRecord waits until the pairing file holds this one record.
func (h *testDaemon) waitRecord(t *testing.T, want pairing.Record) {
	t.Helper()
	waitUntil(t, "the record", func() bool {
		list, err := h.store.Read()
		return err == nil && len(list) == 1 && list[0] == want
	})
}

// nextLine returns the next line that is not a daemon hello. The repeat hello of a
// confirm runs on its own worker, so it has no fixed place.
func (f *fakeHost) nextLine(t *testing.T, want string) proto.Envelope {
	t.Helper()
	for {
		e := f.next(t, want)
		if e.Type != proto.TypeEvent || e.Name != proto.EventHello {
			return e
		}
	}
}

// nextControl reads the next line that is not a hello, and fails unless it is this
// control message.
func (f *fakeHost) nextControl(t *testing.T, name string) proto.Envelope {
	t.Helper()
	e := f.nextLine(t, "a "+name)
	if e.Type != proto.TypeControl || e.Name != name {
		t.Fatalf("want a %s, got %+v", name, e)
	}
	return e
}

// showPrompt reads the bind_prompt, answers that it shows, and returns its args.
func (f *fakeHost) showPrompt(t *testing.T) (proto.Envelope, proto.BindPromptArgs) {
	t.Helper()
	e := f.nextControl(t, proto.ControlBindPrompt)
	var args proto.BindPromptArgs
	if err := json.Unmarshal(e.Args, &args); err != nil {
		t.Fatalf("args: %v", err)
	}
	f.ok(t, e.ID)
	return e, args
}

// finishStatus answers the browser_status of a call for browser id, and returns
// the request.
func (f *fakeHost) finishStatus(t *testing.T, id string) proto.Envelope {
	t.Helper()
	req := f.nextLine(t, "the browser_status of the call")
	if req.Type != proto.TypeRequest || req.Tool != "browser_status" || req.Inner != nil {
		t.Fatalf("want the browser_status of a call, got %+v", req)
	}
	f.sendStatus(t, req.ID, id)
	return req
}

// confirmBind shows the prompt, confirms it, and answers the status.
func (f *fakeHost) confirmBind(t *testing.T, id string) proto.BindPromptArgs {
	t.Helper()
	_, args := f.showPrompt(t)
	f.bindResult(t, id, proto.AnswerConfirmed)
	f.finishStatus(t, id)
	return args
}

// declineBind shows the prompt and declines it.
func (f *fakeHost) declineBind(t *testing.T, id string) {
	t.Helper()
	f.showPrompt(t)
	f.bindResult(t, id, proto.AnswerDeclined)
}

// wantStarted fails unless block is a success with this started value. The MCP
// schema does not tie a result to a tool, so this reads the key by hand.
func wantStarted(t *testing.T, block map[string]any, want bool) {
	t.Helper()
	wantSuccess(t, block)
	result, ok := block["result"].(map[string]any)
	if !ok {
		t.Fatalf("block has no result: %v", block)
	}
	if got, ok := result["started"].(bool); !ok || got != want {
		t.Errorf("started = %v, want %v", result["started"], want)
	}
}

// wantNoPrompt fails if lines holds a bind_prompt.
func wantNoPrompt(t *testing.T, lines []proto.Envelope) {
	t.Helper()
	for _, e := range lines {
		if e.Name == proto.ControlBindPrompt {
			t.Errorf("unexpected bind_prompt: %+v", e)
		}
	}
}

// mcpSendToken is mcpSend with a progress token.
func mcpSendToken(ctx context.Context, cs *mcp.ClientSession, name, args, token string) <-chan mcpReply {
	params := &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(args)}
	params.SetProgressToken(token)
	return mcpSendParams(ctx, cs, params)
}

// progressLog holds the progress notes that a client got, by token.
type progressLog struct {
	mu    sync.Mutex
	notes map[string][]float64
}

func (p *progressLog) add(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
	token, _ := req.Params.ProgressToken.(string)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.notes == nil {
		p.notes = make(map[string][]float64)
	}
	p.notes[token] = append(p.notes[token], req.Params.Progress)
}

// of returns the notes of token.
func (p *progressLog) of(token string) []float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.notes[token])
}

// count returns the number of tokens with a note. A note proves that a call is in
// waitDone, so it is a signal of a join.
func (p *progressLog) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.notes)
}

// startProgressDaemon is startMCPDaemon with a short progress gap and a client that
// logs progress.
func startProgressDaemon(t *testing.T, opts daemonOpts) (*testDaemon, *mcp.ClientSession, *progressLog) {
	t.Helper()
	addTune(&opts, func(tm *timings) { tm.progressEvery = 5 * time.Millisecond })
	h, transport := startMCPServer(t, opts)
	notes := &progressLog{}
	cs := connectClientWith(t, transport, "test-client", &mcp.ClientOptions{ProgressNotificationHandler: notes.add})
	return h, cs, notes
}

// callLaunch runs the handler on a goroutine.
func (h *testDaemon) callLaunch(ctx context.Context, args string) <-chan Reply {
	ch := make(chan Reply, 1)
	go func() {
		ch <- h.browserLaunch(ctx, checkedArgs{Raw: json.RawMessage(args)}, toolCall("browser_launch", "")).Reply
	}()
	return ch
}

// TestChainProfileReachesChildPromptRecordStarted is the hop test: one argument
// goes from the MCP call to the child, the prompt, the record, and the block.
// last_used is Default, so a dropped profile picks Default and fails here.
func TestChainProfileReachesChildPromptRecordStarted(t *testing.T) {
	for _, value := range []string{"Profile 1", "Work"} {
		t.Run(value, func(t *testing.T) {
			opts := launchOpts(t, fakechrome.Hold, twoProfiles)
			end := windowByHand(&opts)
			h, cs := startMCPDaemon(t, opts)
			args, err := json.Marshal(map[string]string{"profile": value})
			if err != nil {
				t.Fatal(err)
			}
			ch := mcpSend(t.Context(), cs, "browser_launch", string(args))

			run := h.waitRuns(t, 1)[0]
			wantArgs(t, run, "Profile 1")
			f := h.connect(t, "b1")
			endWindow(t, end)

			prompt, shown := f.showPrompt(t)
			if prompt.Client != h.client {
				t.Errorf("client %q, want %q", prompt.Client, h.client)
			}
			want := proto.BindPromptArgs{
				BrowserID:        "b1",
				Label:            "Work",
				ProfileDirectory: "Profile 1",
				ClientName:       h.cfg.Identity.Name(),
				ClientPath:       h.cfg.Identity.Path(),
			}
			if shown != want {
				t.Errorf("prompt args %+v, want %+v", shown, want)
			}
			f.bindResult(t, "b1", proto.AnswerConfirmed)

			// The call status and the repeat hello have no fixed order.
			var status proto.Envelope
			paired := false
			for status.ID == "" || !paired {
				e := f.next(t, "the repeat hello and the status")
				switch {
				case e.Type == proto.TypeRequest && e.Tool == "browser_status":
					status = e
					f.sendStatus(t, e.ID, "b1")
				case e.Type == proto.TypeEvent && e.Name == proto.EventHello:
					paired = e.Paired != nil && *e.Paired
				default:
					t.Fatalf("unexpected line %+v", e)
				}
			}
			if string(status.Args) != "{}" {
				t.Errorf("status args %s, want {}", status.Args)
			}

			block := mcpBlock(t, ch)
			wantStarted(t, block, true)
			result := block["result"].(map[string]any)
			if result["paired"] != true {
				t.Errorf("result = %v, want paired", result)
			}
			browser := block["browser"].(map[string]any)
			if browser["label"] != "Work" || browser["profile"] != "Profile 1" {
				t.Errorf("browser = %v", browser)
			}
			h.wantRecords(t, workRecord)
			wantMode(t, pairingPath(t), 0o600)
		})
	}
}

// TestUC6HandOffClosedProfile is AC 2: the process exits non-zero before the new
// hello, and the call goes on. started is false.
func TestUC6HandOffClosedProfile(t *testing.T) {
	opts := launchOpts(t, fakechrome.Exit(21), twoProfiles)
	end := windowByHand(&opts)
	h, cs := startMCPDaemon(t, opts)
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	h.waitExit(t, 0)
	f := h.connect(t, "b1")
	endWindow(t, end)
	f.confirmBind(t, "b1")
	wantStarted(t, mcpBlock(t, ch), false)
}

// TestUC6HandOffOpenProfile: the profile is open and unpaired, so no new hello
// comes, and the window ends in an offer of the old browser.
func TestUC6HandOffOpenProfile(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(21), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	if args := f.confirmBind(t, "b1"); args.ProfileDirectory != "Profile 1" {
		t.Errorf("prompt args %+v", args)
	}
	wantStarted(t, mcpBlock(t, ch), false)
	h.wantRuns(t, 1)
}

// TestBindConfirmWritesOneRecord is AC 3.
func TestBindConfirmWritesOneRecord(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.confirmBind(t, "b1")
	wantSuccess(t, mcpBlock(t, ch))
	h.wantRecords(t, workRecord)
	wantMode(t, pairingPath(t), 0o600)
	h.wantChoice(t, "Profile 1")
}

// TestBindDeclineWritesNone is AC 3.
func TestBindDeclineWritesNone(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.declineBind(t, "b1")
	wantRefusal(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)
	h.wantRecords(t)
	if n := h.failCount("browser_launch", workArgs); n != 0 {
		t.Errorf("count %d, want 0", n)
	}
	h.wantChoice(t, "")
}

// TestBindCancelledCallLateConfirm is AC 4. The late confirm also sets the choice,
// because the record exists only then (Bind item 1).
func TestBindCancelledCallLateConfirm(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := mcpSend(ctx, cs, "browser_launch", workArgs)
	f.showPrompt(t)
	cancel()
	mcpWait(t, ch)
	h.wantNoLines(t, f)
	h.wantChoice(t, "")
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	h.waitRecord(t, workRecord)
	h.waitChoice(t, "Profile 1")
}

// TestBindRepeatJoinsNoCount is AC 5. The joins end in a failure, because a success
// clears all counts and would hide a count. The first call is the only one that
// counts. A progress note proves that each call has joined.
func TestBindRepeatJoinsNoCount(t *testing.T) {
	h, cs, notes := startProgressDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	replies := []<-chan mcpReply{mcpSend(t.Context(), cs, "browser_launch", workArgs)}
	f.showPrompt(t)
	for i := range 4 {
		replies = append(replies, mcpSendToken(t.Context(), cs, "browser_launch", workArgs, fmt.Sprint("join", i)))
	}
	waitUntil(t, "four joins", func() bool { return notes.count() == 4 })
	wantNoPrompt(t, h.flush(t, f))
	f.close()
	for _, ch := range replies {
		wantRefusal(t, mcpBlock(t, ch), proto.CodeNoBrowser, proto.SourceBuiltin)
	}
	if n := h.failCount("browser_launch", workArgs); n != 1 {
		t.Errorf("count %d, want 1", n)
	}
	h.wantRuns(t, 1)
}

// TestBindRepeatNoProfileJoinsWithTwoConnected has one old unpaired browser, and the
// first call offers the new one. Two are now connected, so the repeat must join
// before the count of connected browsers refuses it. A join ends in a failure, as in
// TestBindRepeatJoinsNoCount.
func TestBindRepeatNoProfileJoinsWithTwoConnected(t *testing.T) {
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	end := windowByHand(&opts)
	h, cs, notes := startProgressDaemon(t, opts)
	old := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", "")
	h.waitRuns(t, 1)
	fresh := h.connect(t, "b2")
	endWindow(t, end)
	if _, args := fresh.showPrompt(t); args.BrowserID != "b2" {
		t.Errorf("prompt args %+v", args)
	}

	join := mcpSendToken(t.Context(), cs, "browser_launch", "{}", "join")
	waitUntil(t, "the join", func() bool { return notes.count() == 1 })
	if n := h.failCount("browser_launch", ""); n != 0 {
		t.Errorf("count with the prompt open %d, want 0", n)
	}
	h.wantNoLines(t, old, fresh)

	fresh.close()
	wantRefusal(t, mcpBlock(t, first), proto.CodeNoBrowser, proto.SourceBuiltin)
	wantRefusal(t, mcpBlock(t, join), proto.CodeNoBrowser, proto.SourceBuiltin)
	if n := h.failCount("browser_launch", ""); n != 1 {
		t.Errorf("count %d, want 1, the first call only", n)
	}
	h.wantRuns(t, 1)
}

// TestBindOneUnpairedOffered is AC 6: the paired browser of another profile is not
// offered, and sees no line.
func TestBindOneUnpairedOffered(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	h.pair(t, "b1", "Home", "Default")
	f1 := h.connect(t, "b1")
	f2 := h.connect(t, "b2")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	if args := f2.confirmBind(t, "b2"); args.BrowserID != "b2" {
		t.Errorf("prompt args %+v", args)
	}
	wantSuccess(t, mcpBlock(t, ch))
	wantNoPrompt(t, h.flush(t, f1))
}

// TestBindTwoUnpairedAmbiguous is AC 6.
func TestBindTwoUnpairedAmbiguous(t *testing.T) {
	for _, tt := range []struct {
		name, args string
		runs       int
	}{
		{"with profile", workArgs, 1},
		{"no profile, no exec", "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
			f1 := h.connect(t, "b1")
			f2 := h.connect(t, "b2")
			block := mcpCall(t, cs, "browser_launch", tt.args)
			wantRefusal(t, block, proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
			h.wantNoLines(t, f1, f2)
			h.wantRecords(t)
			h.wantRuns(t, tt.runs)
		})
	}
}

// TestLaunchFalseNotListed is AC 7.
func TestLaunchFalseNotListed(t *testing.T) {
	opts := launchOpts(t, fakechrome.Hold, twoProfiles)
	opts.settings = config.Settings{Launch: false}
	h, cs := startMCPDaemon(t, opts)
	list, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if tool.Name == "browser_launch" {
			t.Error("browser_launch is listed")
		}
	}
	block := mcpCall(t, cs, "browser_launch", workArgs)
	wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
	if block["message"] != "unknown tool" {
		t.Errorf("block = %v", block)
	}
	h.wantRuns(t, 0)
}

// TestStartedFirstCallThenFalse is AC 8: Bind item 11. The repeat call skips exec.
func TestStartedFirstCallThenFalse(t *testing.T) {
	opts := launchOpts(t, fakechrome.Hold, twoProfiles)
	end := windowByHand(&opts)
	h, cs := startMCPDaemon(t, opts)
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	f := h.connect(t, "b1")
	endWindow(t, end)
	f.confirmBind(t, "b1")
	wantStarted(t, mcpBlock(t, ch), true)

	ch = mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.finishStatus(t, "b1")
	wantStarted(t, mcpBlock(t, ch), false)
	h.wantRuns(t, 1)
}

// TestStartedReadAtHello: the process exits after the hello and before the prompt.
// Bind item 11 reads the process when the hello comes, so started stays true.
func TestStartedReadAtHello(t *testing.T) {
	opts := launchOpts(t, untilStop, twoProfiles)
	end := windowByHand(&opts)
	read := readByHand(&opts)
	h, cs := startMCPDaemon(t, opts)
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	f := h.connect(t, "b1")
	h.stopFake(t, read)
	endWindow(t, end) // After the exit, so a read at the end of the window gives false.
	f.confirmBind(t, "b1")
	wantStarted(t, mcpBlock(t, ch), true)
}

// TestStartedKeptAtLateRecord: the record comes in the window after the process has
// exited, as a confirm in another daemon does. started is still the value at the hello.
func TestStartedKeptAtLateRecord(t *testing.T) {
	opts := launchOpts(t, untilStop, twoProfiles)
	opts.tune = noEndWindow
	read := readByHand(&opts) // After the tune, which it keeps.
	h, cs := startMCPDaemon(t, opts)
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	f := h.connect(t, "b1")
	h.stopFake(t, read)
	h.pair(t, "b1", "Work", "Profile 1")
	h.SetChoice("") // A table change wakes the window.
	f.finishStatus(t, "b1")
	wantStarted(t, mcpBlock(t, ch), true)
}

// TestLaunchUnknownProfileBadArgs is AC 12.
func TestLaunchUnknownProfileBadArgs(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
	block := mcpCall(t, cs, "browser_launch", `{"profile":"Nopeprofile"}`)
	wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
	text := fmt.Sprint(block["message"], block["fix"])
	if strings.Contains(text, "Nopeprofile") {
		t.Errorf("the refusal echoes the value: %q", text)
	}
	for _, dir := range []string{`"Default"`, `"Profile 1"`} {
		if !strings.Contains(text, dir) {
			t.Errorf("the refusal does not name %s: %q", dir, text)
		}
	}
	h.wantRuns(t, 0)
}

// TestBindClosedLinkNoBrowser is AC 13.
func TestBindClosedLinkNoBrowser(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.showPrompt(t)
	start := time.Now()
	f.close()
	wantRefusal(t, mcpBlock(t, ch), proto.CodeNoBrowser, proto.SourceBuiltin)
	if took := time.Since(start); took >= time.Second {
		t.Errorf("the call took %v after the close", took)
	}
	h.wantRecords(t)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.declined) != 0 || len(h.runs) != 0 {
		t.Errorf("declined %v, runs %v, want none", h.declined, h.runs)
	}
}

// TestBindStatusWithTwoConnected: a second browser comes while the prompt is open.
// The status goes to the bound browser, around the rules of the choice.
func TestBindStatusWithTwoConnected(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f1 := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	f1.showPrompt(t)
	f2 := h.connect(t, "b2")
	f1.bindResult(t, "b1", proto.AnswerConfirmed)
	f1.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, ch))
	wantNoPrompt(t, h.flush(t, f2))
}

// TestBindDeclineRepeatNoPrompt is AC 14.
func TestBindDeclineRepeatNoPrompt(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.declineBind(t, "b1")
	wantRefusal(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)

	block := mcpCall(t, cs, "browser_launch", workArgs)
	wantRefusal(t, block, proto.CodeBindDeclined, proto.SourceUser)
	h.wantNoLines(t, f)
	h.wantRuns(t, 1)
	if n := h.failCount("browser_launch", workArgs); n != 0 {
		t.Errorf("count %d, want 0", n)
	}
}

// TestBindTwoDaemonsOneRecord is AC 15. Daemons in one process collide on the socket
// name, so each has its own root, and they share one store. The second root is the
// current one, so the fake and Local State of both calls come from it, and the first
// host dials before the root changes.
func TestBindTwoDaemonsOneRecord(t *testing.T) {
	first, cs1 := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f1 := first.connect(t, "b1")
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	opts.store = first.store
	second, cs2 := startMCPDaemon(t, opts)
	f2 := second.connect(t, "b1")

	ch1 := mcpSend(t.Context(), cs1, "browser_launch", workArgs)
	ch2 := mcpSend(t.Context(), cs2, "browser_launch", workArgs)
	f1.showPrompt(t)
	f2.showPrompt(t)
	f1.bindResult(t, "b1", proto.AnswerConfirmed)
	f2.bindResult(t, "b1", proto.AnswerConfirmed)
	f1.finishStatus(t, "b1")
	f2.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, ch1))
	wantSuccess(t, mcpBlock(t, ch2))
	first.wantRecords(t, workRecord)
}

// TestBindReinstallReplacesRecord is AC 16: a reinstall makes a new browser_id. The
// label stays, because a confirm replaces only the id.
func TestBindReinstallReplacesRecord(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), ""))
	h.pair(t, "old", "Mine", "Profile 1")
	f := h.connect(t, "new")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	if args := f.confirmBind(t, "new"); args.BrowserID != "new" || args.Label != "Mine" {
		t.Errorf("prompt args %+v", args)
	}
	wantSuccess(t, mcpBlock(t, ch))
	h.wantRecords(t, pairing.Record{BrowserID: "new", Label: "Mine", ProfileDirectory: "Profile 1"})
}

// TestBindConfirmKeepsStoredLabel: a pick writes a label while the prompt is open,
// and the confirm keeps it. With no rule the confirm writes the display name Work,
// because a new label is a change (spec 17.3, Profile pick).
func TestBindConfirmKeepsStoredLabel(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	if _, args := f.showPrompt(t); args.Label != "Work" {
		t.Errorf("prompt args %+v", args)
	}
	h.pair(t, "b1", "Picked", "Profile 1")
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	f.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, ch))
	h.wantRecords(t, pairing.Record{BrowserID: "b1", Label: "Picked", ProfileDirectory: "Profile 1"})
}

// TestLaunchProfileKeepsChoice is AC 17.
func TestLaunchProfileKeepsChoice(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
	h.pair(t, "b1", "Home", "Default")
	h.pair(t, "b2", "Work", "Profile 1")
	f1 := h.connect(t, "b1")
	f2 := h.connect(t, "b2")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f2.finishStatus(t, "b2")
	wantStarted(t, mcpBlock(t, ch), false)

	nav := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f2.answer(t, "navigate")
	wantSuccess(t, mcpBlock(t, nav))
	h.wantNoLines(t, f1)
	h.wantRuns(t, 0)
	h.wantChoice(t, "Profile 1")
}

// TestBindOfferAfterFullWindow is AC 18, for a browser that was there and for one
// that comes in the window. The old and new browser subtests end the window by hand,
// so the host of the new browser never races a clock (issue 95). While the window is
// open, the flush shows no prompt, and the send of endWindow shows that the window
// did not end first. The clock subtest keeps the real launchWait under test. Its
// browser is there before the call, so no step of it races the window.
func TestBindOfferAfterFullWindow(t *testing.T) {
	t.Run("clock", func(t *testing.T) {
		const window = 400 * time.Millisecond
		opts := launchOpts(t, fakechrome.Exit(21), twoProfiles)
		opts.tune = func(tm *timings) { tm.launchWait = window }
		h, cs := startMCPDaemon(t, opts)
		f := h.connect(t, "b1")
		t0 := time.Now() // t0 comes before the call, so the gap is at most the wait.
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		f.showPrompt(t)
		if took := time.Since(t0); took < window {
			t.Errorf("the prompt came after %v, want at least %v", took, window)
		}
		f.bindResult(t, "b1", proto.AnswerDeclined)
		mcpBlock(t, ch)
	})

	t.Run("old browser", func(t *testing.T) {
		opts := launchOpts(t, fakechrome.Exit(21), twoProfiles)
		end := windowByHand(&opts)
		h, cs := startMCPDaemon(t, opts)
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		h.waitRuns(t, 1)
		wantNoPrompt(t, h.flush(t, f))
		endWindow(t, end)
		f.showPrompt(t)
		f.bindResult(t, "b1", proto.AnswerDeclined)
		mcpBlock(t, ch)
	})

	t.Run("new browser", func(t *testing.T) {
		opts := launchOpts(t, fakechrome.Hold, twoProfiles)
		end := windowByHand(&opts)
		h, cs := startMCPDaemon(t, opts)
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		h.waitRuns(t, 1)
		f := h.connect(t, "b1")
		wantNoPrompt(t, h.flush(t, f))
		endWindow(t, end)
		f.showPrompt(t)
		f.bindResult(t, "b1", proto.AnswerDeclined)
		mcpBlock(t, ch)
	})
}

// TestLaunchOnePairedConnectedSkipsExec has no Local State, so a read would fail.
func TestLaunchOnePairedConnectedSkipsExec(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
	h.pair(t, "b1", "Work", "Profile 1")
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	f.finishStatus(t, "b1")
	wantStarted(t, mcpBlock(t, ch), false)
	h.wantRuns(t, 0)
	h.wantChoice(t, "")
}

func TestLaunchTwoRecordsNoProfileAmbiguous(t *testing.T) {
	t.Run("two records", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
		h.pair(t, "b1", "Home", "Default")
		h.pair(t, "b2", "Work", "Profile 1")
		block := mcpCall(t, cs, "browser_launch", "")
		wantRefusal(t, block, proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
		message := block["message"].(string)
		if strings.Contains(message, "connected") || !strings.Contains(message, "Profile 1") {
			t.Errorf("message %q", message)
		}
		h.wantRuns(t, 0)
	})

	t.Run("a corrupt file counts as none", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		corruptPairing(t)
		block := mcpCall(t, cs, "browser_launch", "")
		wantRefusal(t, block, proto.CodeExtensionMissing, proto.SourceBuiltin)
		wantArgs(t, h.waitRuns(t, 1)[0], "Default")
		cs.Close()
		h.wantOneWarning(t, "pairing file:")
	})
}

func TestLaunchOneRecordUsesItsDirAndLabel(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), ""))
	h.pair(t, "gone", "Mine", "Profile 1")
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	_, args := f.showPrompt(t)
	if args.Label != "Mine" || args.ProfileDirectory != "Profile 1" {
		t.Errorf("prompt args %+v", args)
	}
	f.bindResult(t, "b1", proto.AnswerDeclined)
	mcpBlock(t, ch)
	wantArgs(t, h.wantRuns(t, 1)[0], "Profile 1")
}

func TestLaunchLastUsedFallback(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	if args := f.confirmBind(t, "b1"); args.Label != "Home" || args.ProfileDirectory != "Default" {
		t.Errorf("prompt args %+v", args)
	}
	wantSuccess(t, mcpBlock(t, ch))
	wantArgs(t, h.wantRuns(t, 1)[0], "Default")
	h.wantChoice(t, "") // A call with no want keeps the choice as it is.
}

// TestLaunchChoiceFlagSamePath: a flag takes the path of an argument.
func TestLaunchChoiceFlagSamePath(t *testing.T) {
	t.Run("known", func(t *testing.T) {
		opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
		opts.settings.Profile = "Work"
		h, cs := startMCPDaemon(t, opts)
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", "")
		f.confirmBind(t, "b1")
		wantSuccess(t, mcpBlock(t, ch))
		wantArgs(t, h.wantRuns(t, 1)[0], "Profile 1")
		h.wantChoice(t, "Profile 1")
	})

	t.Run("unknown", func(t *testing.T) {
		opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
		opts.settings.Profile = "Nope"
		h, cs := startMCPDaemon(t, opts)
		wantRefusal(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeBadArgs, proto.SourceBuiltin)
		h.wantRuns(t, 0)
	})
}

func TestLaunchDisplayNameTwiceBadArgs(t *testing.T) {
	state := `{"profile":{"info_cache":{"Default":{"name":"Same"},"Profile 1":{"name":"Same"}}}}`
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, state))
	block := mcpCall(t, cs, "browser_launch", `{"profile":"Same"}`)
	wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
	h.wantRuns(t, 0)
}

func TestLaunchNoLocalStateNoProfile(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
	block := mcpCall(t, cs, "browser_launch", "")
	wantRefusal(t, block, proto.CodeLaunchFailed, proto.SourceBuiltin)
	if block["fix"] != "Set `profile` by hand." {
		t.Errorf("fix = %v", block["fix"])
	}
	if strings.Contains(fmt.Sprint(block), "Local State") {
		t.Errorf("block = %v", block)
	}
	h.wantRuns(t, 0)
}

func TestLaunchBrokenLocalStateWithProfile(t *testing.T) {
	t.Run("with profile", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), "{"))
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", `{"profile":"Profile 9"}`)
		_, args := f.showPrompt(t)
		if args.Label != "Profile 9" || args.ProfileDirectory != "Profile 9" {
			t.Errorf("prompt args %+v", args)
		}
		f.bindResult(t, "b1", proto.AnswerDeclined)
		mcpBlock(t, ch)
		wantArgs(t, h.wantRuns(t, 1)[0], "Profile 9")
	})

	t.Run("no profile", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, "{"))
		wantRefusal(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeLaunchFailed, proto.SourceBuiltin)
		h.wantRuns(t, 0)
	})

	// No last_used, and two entries, so no directory stands out.
	t.Run("no last used", func(t *testing.T) {
		state := `{"profile":{"info_cache":{"Default":{"name":"A"},"Profile 1":{"name":"B"}}}}`
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, state))
		wantRefusal(t, mcpCall(t, cs, "browser_launch", ""), proto.CodeLaunchFailed, proto.SourceBuiltin)
		h.wantRuns(t, 0)
	})
}

// TestRefusedLocalState runs launch.Refused through the daemon (spec 17.6, S19 and
// S20). A file with mode 000 gives the class of the refusal of macOS (EACCES and
// EPERM are both fs.ErrPermission). A missing file and a file that is not JSON are
// no refusal. Each case reads the browser_launch block with no pairing record and
// the first hello form.
func TestRefusedLocalState(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	for _, tt := range []struct {
		name, state string
		refused     bool
	}{
		{"mode 000", twoProfiles, true},
		{"no file", "", false},
		{"not JSON", "{", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := launchOpts(t, fakechrome.Hold, tt.state)
			write := opts.before
			opts.before = func(root string) {
				write(root)
				if !tt.refused {
					return
				}
				path, err := paths.LocalStatePath()
				if err != nil {
					t.Fatalf("path: %v", err)
				}
				if err := os.Chmod(path, 0); err != nil {
					t.Fatalf("chmod: %v", err)
				}
			}
			h, cs := startMCPDaemon(t, opts)
			_, err := launch.ReadProfiles()
			if !errors.Is(err, launch.ErrLocalState) || launch.Refused(err) != tt.refused {
				t.Errorf("read: %v, refused %v, want ErrLocalState and refused %v", err, launch.Refused(err), tt.refused)
			}

			block := mcpCall(t, cs, "browser_launch", "")
			if tt.refused {
				wantMCPFixture(t, block, "error_launch_failed_no_access")
			} else {
				wantRefusal(t, block, proto.CodeLaunchFailed, proto.SourceBuiltin)
				if block["message"] != "the Chrome profile data cannot be read" || block["fix"] != "Set `profile` by hand." {
					t.Errorf("block = %v", block)
				}
			}
			h.wantRuns(t, 0)

			f := h.dial(t)
			f.hello(t, proto.ProtocolVersion)
			e := f.nextHello(t, "the first form") // next checks the line against the schema.
			wantProfiles(t, e, nil)
			want := ""
			if tt.refused {
				want = "no_access"
			}
			if e.ProfilesError != want {
				t.Errorf("profiles_error %q, want %q", e.ProfilesError, want)
			}
		})
	}
}

// TestLaunchExecFailure has no fake at the path of the binary.
func TestLaunchExecFailure(t *testing.T) {
	opts := daemonOpts{
		settings: settingsWithLaunch(),
		before:   func(string) { writeLocalState(t, twoProfiles) },
	}
	h, cs := startMCPDaemon(t, opts)
	block := mcpCall(t, cs, "browser_launch", workArgs)
	wantRefusal(t, block, proto.CodeLaunchFailed, proto.SourceBuiltin)
	if strings.Contains(fmt.Sprint(block), h.root) {
		t.Errorf("the block names a path: %v", block)
	}
	cs.Close()
	h.stop()
	if !strings.Contains(h.stderr.String(), "start Chrome:") {
		t.Errorf("stderr = %q", h.stderr.String())
	}
}

func TestLaunchNoHelloExtensionMissing(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	block := mcpCall(t, cs, "browser_launch", workArgs)
	wantRefusal(t, block, proto.CodeExtensionMissing, proto.SourceBuiltin)
	if block["fix"] != "Ask the user to install the LBA extension in this Chrome profile and to run `lba register`." {
		t.Errorf("fix = %v", block["fix"])
	}
	h.wantRuns(t, 1)
}

func TestLaunchNewIDPairedElsewhereNotCandidate(t *testing.T) {
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	end := windowByHand(&opts)
	h, cs := startMCPDaemon(t, opts)
	h.pair(t, "b2", "Home", "Default")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	f := h.connect(t, "b2")
	endWindow(t, end)
	wantRefusal(t, mcpBlock(t, ch), proto.CodeExtensionMissing, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestLaunchSecondNewHelloAmbiguous is spec 7.7.3.
func TestLaunchSecondNewHelloAmbiguous(t *testing.T) {
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	end := windowByHand(&opts)
	h, cs := startMCPDaemon(t, opts)
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	f1 := h.connect(t, "b1")
	f2 := h.connect(t, "b2")
	endWindow(t, end)
	wantRefusal(t, mcpBlock(t, ch), proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
	h.wantNoLines(t, f1, f2)
	h.wantRecords(t)
}

func TestLaunchPairedHelloReturnsAtOnce(t *testing.T) {
	opts := launchOpts(t, fakechrome.Hold, twoProfiles)
	opts.tune = noEndWindow
	h, cs := startMCPDaemon(t, opts)
	h.pair(t, "b1", "Work", "Profile 1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	f := h.dial(t) // The first answer ends the wait, so the handshake stops there.
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
	f.answerStatus(t, "b1")
	f.finishStatus(t, "b1")
	wantStarted(t, mcpBlock(t, ch), true)
	h.wantChoice(t, "Profile 1")
}

func TestLaunchMismatchRefusesNoExec(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
	f := h.dial(t)
	f.hello(t, otherVersion)
	h.waitMismatch(t, f)
	wantRefusal(t, mcpCall(t, cs, "browser_launch", workArgs), proto.CodeProtocolMismatch, proto.SourceBuiltin)
	h.wantRuns(t, 0)
}

func TestLaunchMismatchInWindow(t *testing.T) {
	opts := launchOpts(t, fakechrome.Hold, twoProfiles)
	opts.tune = noEndWindow
	h, cs := startMCPDaemon(t, opts)
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	h.dial(t).hello(t, otherVersion)
	wantRefusal(t, mcpBlock(t, ch), proto.CodeProtocolMismatch, proto.SourceBuiltin)
}

// TestLaunchAsleepChosen: a status on an asleep link would wait out the request
// limit, so the call refuses at once, as decide does.
func TestLaunchAsleepChosen(t *testing.T) {
	for _, args := range []string{"", workArgs} {
		t.Run("args "+args, func(t *testing.T) {
			opts := launchOpts(t, fakechrome.Hold, twoProfiles)
			opts.tune = func(tm *timings) { tm.request = time.Hour }
			h, cs := startMCPDaemon(t, opts)
			h.pair(t, "b1", "Work", "Profile 1")
			f := h.connect(t, "b1")
			h.sleep(t, f)
			wantRefusal(t, mcpCall(t, cs, "browser_launch", args), proto.CodeExtensionAsleep, proto.SourceBuiltin)
			h.wantNoLines(t, f)
			h.wantRuns(t, 0)
		})
	}
}

// TestLaunchHonoursStartWindow: a browser that comes in the start window is seen, so
// the call runs no exec. With no settle, the one record would start Chrome at once.
func TestLaunchHonoursStartWindow(t *testing.T) {
	opts := launchOpts(t, fakechrome.Hold, twoProfiles)
	opts.tune = func(tm *timings) {
		tm.startWait = time.Hour
		tm.pendingWait = 500 * time.Millisecond
	}
	h, cs := startMCPDaemon(t, opts)
	h.pair(t, "b1", "Work", "Profile 1")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	f := h.connect(t, "b1")
	f.finishStatus(t, "b1")
	wantStarted(t, mcpBlock(t, ch), false)
	h.wantRuns(t, 0)
}

func TestLaunchCancelledInWindowNoPrompt(t *testing.T) {
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	opts.tune = noEndWindow
	h, cs := startMCPDaemon(t, opts)
	f := h.connect(t, "b1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := mcpSend(ctx, cs, "browser_launch", workArgs)
	h.waitRuns(t, 1)
	cancel()
	mcpWait(t, ch)
	waitUntil(t, "a free gate", func() bool { return len(h.launchGate) == 0 })
	h.wantNoLines(t, f)
}

// TestLaunchConcurrentCallsOneExec: one binary, one prompt, and started only for the
// call that ran it.
func TestLaunchConcurrentCallsOneExec(t *testing.T) {
	opts := launchOpts(t, fakechrome.Hold, twoProfiles)
	end := windowByHand(&opts)
	h, cs := startMCPDaemon(t, opts)
	const n = 5
	var replies []<-chan mcpReply
	for range n {
		replies = append(replies, mcpSend(t.Context(), cs, "browser_launch", workArgs))
	}
	h.waitRuns(t, 1)
	f := h.connect(t, "b1")
	endWindow(t, end) // Only the call that ran the binary has a window.
	f.showPrompt(t)
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	for range n {
		f.finishStatus(t, "b1")
	}
	first := 0
	for _, ch := range replies {
		block := mcpBlock(t, ch)
		wantSuccess(t, block)
		if block["result"].(map[string]any)["started"] == true {
			first++
		}
	}
	if first != 1 {
		t.Errorf("%d calls have started true, want 1", first)
	}
	h.wantRuns(t, 1)
	wantNoPrompt(t, h.flush(t, f))
}

// doneWatch is a context that closes asked at the first call of Done. A select
// asks for Done before it blocks, so a cancel after asked comes while the select
// waits, and a check of Err alone never closes asked.
type doneWatch struct {
	context.Context
	once  sync.Once
	asked chan struct{}
}

// watchDone returns ctx with a watch on its first call of Done.
func watchDone(ctx context.Context) *doneWatch {
	return &doneWatch{Context: ctx, asked: make(chan struct{})}
}

func (w *doneWatch) Done() <-chan struct{} {
	w.once.Do(func() { close(w.asked) })
	return w.Context.Done()
}

// waitAsked waits until the select of the call has asked for Done.
func (w *doneWatch) waitAsked(t *testing.T) {
	t.Helper()
	select {
	case <-w.asked:
	case <-time.After(deadline):
		t.Fatalf("the call did not wait on its context within %v", deadline)
	}
}

// TestLaunchGateHonoursCancel: a wait for the gate ends at the cancel of its call
// and at the exit. The test calls takeGate itself, because a whole call goes through
// settle first, and settle ends a cancelled call with the same code (issue 107). The
// test holds the gate, so only ctx or d.ctx can end the wait, and it ends the wait
// only after the select of takeGate has asked for ctx.Done.
func TestLaunchGateHonoursCancel(t *testing.T) {
	for _, c := range []struct {
		name string
		end  func(h *testDaemon, cancel context.CancelFunc)
	}{
		{"call cancel", func(_ *testDaemon, cancel context.CancelFunc) { cancel() }},
		{"exit", func(h *testDaemon, _ context.CancelFunc) { h.stop() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := startDaemon(t, daemonOpts{})
			h.launchGate <- struct{}{}
			defer func() { <-h.launchGate }()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			w := watchDone(ctx)
			ch := make(chan Reply, 1)
			go func() { ch <- Reply{Envelope: proto.Envelope{Error: h.takeGate(w)}} }()
			w.waitAsked(t)
			c.end(h, cancel)
			wantCode(t, reply(t, ch), proto.CodeTimeout)
		})
	}
}

// TestLaunchGateRefusalKeepsGate: a whole call that is refused at the gate runs no
// Chrome and does not free the gate that another call holds. waitAsked makes the
// gate the usual place of the cancel, but a cancel that settle takes passes too, so
// the checks do not depend on the order.
func TestLaunchGateRefusalKeepsGate(t *testing.T) {
	h := startDaemon(t, launchOpts(t, fakechrome.Hold, twoProfiles))
	h.launchGate <- struct{}{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w := watchDone(ctx)
	ch := h.callLaunch(w, workArgs)
	w.waitAsked(t)
	cancel()
	wantCode(t, reply(t, ch), proto.CodeTimeout)
	select {
	case <-h.launchGate:
	default:
		t.Error("the refused call freed a gate that it did not take")
	}
	h.wantRuns(t, 0)
}

// TestBindDeclineStopsNoTools is Bind item 1.
func TestBindDeclineStopsNoTools(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.declineBind(t, "b1")
	wantRefusal(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)
	nav := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.answer(t, "navigate")
	wantSuccess(t, mcpBlock(t, nav))
}

func TestBindFailedWriteLaunchFailed(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.showPrompt(t)
	corruptPairing(t)
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeLaunchFailed, proto.SourceBuiltin)
	if text := fmt.Sprint(block); strings.Contains(text, h.root) || strings.Contains(text, "pairing.json") {
		t.Errorf("the block names a file: %v", block)
	}
	h.wantChoice(t, "")
	cs.Close()
	h.stop()
	if !strings.Contains(h.stderr.String(), "pairing file:") {
		t.Errorf("stderr = %q", h.stderr.String())
	}
}

// TestBindLateConfirmKeepsNewerChoice: a call moves the choice to another browser
// while a prompt is open. The late confirm writes its record, and the calls stay on
// the newer choice.
func TestBindLateConfirmKeepsNewerChoice(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	home := pairing.Record{BrowserID: "b2", Label: "Home", ProfileDirectory: "Default"}
	h.pair(t, home.BrowserID, home.Label, home.ProfileDirectory)
	f1 := h.connect(t, "b1")
	f2 := h.connect(t, "b2")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := mcpSend(ctx, cs, "browser_launch", workArgs)
	f1.showPrompt(t)
	cancel()
	mcpWait(t, ch)

	newer := mcpSend(t.Context(), cs, "browser_launch", `{"profile":"Default"}`)
	f2.finishStatus(t, "b2")
	wantStarted(t, mcpBlock(t, newer), false)

	f1.bindResult(t, "b1", proto.AnswerConfirmed)
	waitUntil(t, "the end of the run", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.runs) == 0
	})
	h.wantRecords(t, home, workRecord)
	h.wantChoice(t, "Default")
}

// TestBindSecondConfirmKeepsFirstChoice: two runs for two directories are open, and
// both calls ask for their directory. The first confirm sets the choice, so the
// second writes its record and leaves the calls on that choice (Bind item 1). Each
// call has its own window, and each takes one end.
func TestBindSecondConfirmKeepsFirstChoice(t *testing.T) {
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	end := windowByHand(&opts)
	h, cs := startMCPDaemon(t, opts)
	f1 := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	endWindow(t, end)
	f1.showPrompt(t)
	second := mcpSend(t.Context(), cs, "browser_launch", `{"profile":"Default"}`)
	h.waitRuns(t, 2)
	f2 := h.connect(t, "b2") // New in the window, so the call offers only this one.
	endWindow(t, end)
	if _, args := f2.showPrompt(t); args.BrowserID != "b2" || args.ProfileDirectory != "Default" {
		t.Errorf("prompt args %+v", args)
	}

	f1.bindResult(t, "b1", proto.AnswerConfirmed)
	f1.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, first))
	h.wantChoice(t, "Profile 1")

	f2.bindResult(t, "b2", proto.AnswerConfirmed)
	f2.finishStatus(t, "b2")
	wantSuccess(t, mcpBlock(t, second))
	h.wantRecords(t, workRecord, pairing.Record{BrowserID: "b2", Label: "Home", ProfileDirectory: "Default"})
	h.wantChoice(t, "Profile 1")
}

// TestBindAsleepNotOffered: a prompt on an asleep link would wait out the request
// limit, so the call refuses at the end of the window and leaves no run.
func TestBindAsleepNotOffered(t *testing.T) {
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	opts.tune = func(tm *timings) { tm.request = time.Hour }
	h, cs := startMCPDaemon(t, opts)
	f := h.connect(t, "b1")
	h.sleep(t, f)
	wantRefusal(t, mcpCall(t, cs, "browser_launch", workArgs), proto.CodeExtensionAsleep, proto.SourceBuiltin)
	h.wantNoLines(t, f)
	h.wantRuns(t, 1)
}

// TestBindPromptRefusedEndsRun: a dead waiter would hold each later call, so a
// repeat call must show a new prompt.
func TestBindPromptRefusedEndsRun(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	prompt := f.nextControl(t, proto.ControlBindPrompt)
	failure := navigateFailed()
	f.send(t, proto.NewResponseError(prompt.ID, failure))
	block := mcpBlock(t, ch)
	if block["code"] != string(failure.Code) {
		t.Errorf("block = %v, want %s", block, failure.Code)
	}

	ch = mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.declineBind(t, "b1")
	wantRefusal(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)
}

func TestBindProgressOnlyWithToken(t *testing.T) {
	t.Run("with a token", func(t *testing.T) {
		h, cs, notes := startProgressDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		f := h.connect(t, "b1")
		ch := mcpSendToken(t.Context(), cs, "browser_launch", workArgs, "tok")
		f.showPrompt(t)
		waitUntil(t, "three notes", func() bool { return len(notes.of("tok")) >= 3 })
		f.bindResult(t, "b1", proto.AnswerConfirmed)
		f.finishStatus(t, "b1")
		wantSuccess(t, mcpBlock(t, ch))
		for i, got := range notes.of("tok") {
			if got != float64(i+1) {
				t.Errorf("note %d is %v, want a rising row from 1", i, got)
			}
		}
	})

	// A call with a token joins the run as a witness (issues 107 and 115). The gate
	// gives no order: the call with no token frees it before waitRun, so the witness
	// could make its ticker first. The test sends the witness only after tokenRead
	// shows that the call with no token is past the place in waitDone where a ticker
	// starts. Any ticker of that call then starts before the ticker of the witness,
	// so three notes of the witness come after three gaps of that ticker. The run
	// ends only after the test confirms, so the call with no token still waits then,
	// and it must have no note.
	t.Run("no token", func(t *testing.T) {
		opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
		// waitDone does not wait for a taker, so the report needs a slot. The witness
		// comes after the take, so the report taken is of the call with no token.
		read := make(chan struct{}, 1)
		addTune(&opts, func(tm *timings) { tm.tokenRead = read })
		h, cs, notes := startProgressDaemon(t, opts)
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		f.showPrompt(t)
		waitChanged(t, read, "the ticker choice of the call with no token")
		witness := mcpSendToken(t.Context(), cs, "browser_launch", workArgs, "tok")
		waitUntil(t, "three notes of the witness", func() bool { return len(notes.of("tok")) >= 3 })
		f.bindResult(t, "b1", proto.AnswerConfirmed)
		f.finishStatus(t, "b1")
		f.finishStatus(t, "b1")
		wantSuccess(t, mcpBlock(t, ch))
		wantSuccess(t, mcpBlock(t, witness))
		if n := notes.count(); n != 1 {
			t.Errorf("%d tokens have notes, want only the witness", n)
		}
	})
}

// TestBindJoinSetsChoice: a run that sets no choice takes setChoice from a join for
// the same directory, because that record will exist.
func TestBindJoinSetsChoice(t *testing.T) {
	h, cs, notes := startProgressDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", "")
	f.showPrompt(t)
	join := mcpSendToken(t.Context(), cs, "browser_launch", `{"profile":"Default"}`, "join")
	waitUntil(t, "the join", func() bool { return notes.count() == 1 })
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	f.finishStatus(t, "b1")
	f.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, first))
	wantSuccess(t, mcpBlock(t, join))
	h.wantChoice(t, "Default")
	h.wantRuns(t, 1)
}

// TestBindOfferedDeclinedOtherDir: a call for another directory runs Chrome, finds
// the declined browser at the end of the window, and shows no new prompt.
func TestBindOfferedDeclinedOtherDir(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", `{"profile":"Default"}`)
	f.declineBind(t, "b1")
	wantRefusal(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)

	block := mcpCall(t, cs, "browser_launch", workArgs)
	wantRefusal(t, block, proto.CodeBindDeclined, proto.SourceUser)
	h.wantNoLines(t, f)
	h.wantRuns(t, 2)
}

// homeRecord is the record that a confirm of browser b1 for the directory Default
// writes.
var homeRecord = pairing.Record{BrowserID: "b1", Label: "Home", ProfileDirectory: "Default"}

// wantOtherDirRefusal fails unless block refuses a call because the prompt of Default
// is open. The message and the fix must name that prompt.
func wantOtherDirRefusal(t *testing.T, block map[string]any) {
	t.Helper()
	wantRefusal(t, block, proto.CodeAmbiguousBrowser, proto.SourceBuiltin)
	const message = `the browser has an open prompt for another profile: "Home" in profile "Default"`
	if block["message"] != message {
		t.Errorf("message = %v, want %q", block["message"], message)
	}
	const fix = `Ask the user to answer the prompt for profile "Default" in Chrome, then call browser_launch again.`
	if block["fix"] != fix {
		t.Errorf("fix = %v, want %q", block["fix"], fix)
	}
}

// TestBindOtherDirRefusedOfferedID: a call for another directory does not join the
// open run of the offered browser. A join would return success for the directory of
// that run (rule R1). The run goes on, and the refused call leaves no record and no
// choice.
func TestBindOtherDirRefusedOfferedID(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", "")
	f.showPrompt(t)
	wantOtherDirRefusal(t, mcpCall(t, cs, "browser_launch", workArgs))
	wantNoPrompt(t, h.flush(t, f))
	h.wantRecords(t)

	f.bindResult(t, "b1", proto.AnswerConfirmed)
	f.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, first))
	h.wantRecords(t, homeRecord)
	h.wantChoice(t, "")
	h.wantRuns(t, 2)
}

// TestBindOtherDirRefusedAnyName: the rule is the same for each way to name the
// directory. TestBindOtherDirRefusedOfferedID has the display name. A config profile
// and the --profile flag are both Settings.Profile, and a call with no argument then
// takes that choice.
func TestBindOtherDirRefusedAnyName(t *testing.T) {
	for _, tc := range []struct {
		name, choice, args string
	}{
		{name: "directory", args: `{"profile":"Profile 1"}`},
		{name: "config or flag", choice: "Profile 1", args: "{}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
			opts.settings.Profile = tc.choice
			h, cs := startMCPDaemon(t, opts)
			f := h.connect(t, "b1")
			first := mcpSend(t.Context(), cs, "browser_launch", `{"profile":"Default"}`)
			f.showPrompt(t)
			wantOtherDirRefusal(t, mcpCall(t, cs, "browser_launch", tc.args))
			wantNoPrompt(t, h.flush(t, f))
			h.wantChoice(t, tc.choice)

			f.bindResult(t, "b1", proto.AnswerConfirmed)
			f.finishStatus(t, "b1")
			wantSuccess(t, mcpBlock(t, first))
			h.wantRecords(t, homeRecord)
			h.wantChoice(t, "Default")
		})
	}
}

// TestBindOtherDirRefusalCounts: a refusal is no join, so the loop breaker counts it,
// and it stops the fourth call with no run of Chrome. The open run stays, and its
// success clears the counts.
func TestBindOtherDirRefusalCounts(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", "")
	f.showPrompt(t)
	for i := range loopLimit {
		wantOtherDirRefusal(t, mcpCall(t, cs, "browser_launch", workArgs))
		if n := h.failCount("browser_launch", workArgs); n != i+1 {
			t.Errorf("count after refusal %d is %d", i+1, n)
		}
	}
	wantRefusal(t, mcpCall(t, cs, "browser_launch", workArgs), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantRuns(t, 1+loopLimit)
	if n := h.failCount("browser_launch", ""); n != 0 {
		t.Errorf("count of the first call %d, want 0", n)
	}

	f.bindResult(t, "b1", proto.AnswerConfirmed)
	f.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, first))
	if n := h.failCount("browser_launch", workArgs); n != 0 {
		t.Errorf("count after the success %d, want 0", n)
	}
}

// TestBindRepeatOtherSpellingJoins: the rule compares directories, so a display name
// and its directory are one directory, and the join does not count. A join ends in a
// failure, as in TestBindRepeatJoinsNoCount.
func TestBindRepeatOtherSpellingJoins(t *testing.T) {
	h, cs, notes := startProgressDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", `{"profile":"Profile 1"}`)
	f.showPrompt(t)
	join := mcpSendToken(t.Context(), cs, "browser_launch", workArgs, "join")
	waitUntil(t, "the join", func() bool { return notes.count() == 1 })
	wantNoPrompt(t, h.flush(t, f))
	f.close()
	wantRefusal(t, mcpBlock(t, first), proto.CodeNoBrowser, proto.SourceBuiltin)
	wantRefusal(t, mcpBlock(t, join), proto.CodeNoBrowser, proto.SourceBuiltin)
	if n := h.failCount("browser_launch", workArgs); n != 0 {
		t.Errorf("count of the join %d, want 0", n)
	}
	h.wantRuns(t, 1)
}

// TestBindNoProfileJoinsRunWithDir: a call with no profile and no choice names no
// directory, so it joins the run. Its header names the directory of that run.
func TestBindNoProfileJoinsRunWithDir(t *testing.T) {
	h, cs, notes := startProgressDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.showPrompt(t)
	join := mcpSendToken(t.Context(), cs, "browser_launch", "{}", "join")
	waitUntil(t, "the join", func() bool { return notes.count() == 1 })
	wantNoPrompt(t, h.flush(t, f))
	f.bindResult(t, "b1", proto.AnswerConfirmed)
	f.finishStatus(t, "b1")
	f.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, first))
	block := mcpBlock(t, join)
	wantStarted(t, block, false)
	browser := block["browser"].(map[string]any)
	if browser["label"] != "Work" || browser["profile"] != "Profile 1" {
		t.Errorf("browser = %v", browser)
	}
	h.wantRecords(t, workRecord)
	h.wantRuns(t, 1)
}

// TestBindTwoDaemonsOtherDirRefused: the extension holds one prompt for each browser,
// and it refuses the bind_prompt of a second daemon for another directory. That
// refusal ends the run of the second daemon. So the answer writes only the directory
// that the prompt showed, also when the second daemon gets the bind_result too.
// prompt_router.test.ts tests the refusal itself.
func TestBindTwoDaemonsOtherDirRefused(t *testing.T) {
	first, cs1 := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f1 := first.connect(t, "b1")
	opts := launchOpts(t, fakechrome.Exit(0), twoProfiles)
	opts.store = first.store
	second, cs2 := startMCPDaemon(t, opts)
	f2 := second.connect(t, "b1")

	ch1 := mcpSend(t.Context(), cs1, "browser_launch", `{"profile":"Default"}`)
	f1.showPrompt(t)
	ch2 := mcpSend(t.Context(), cs2, "browser_launch", workArgs)
	prompt := f2.nextControl(t, proto.ControlBindPrompt)
	f2.send(t, proto.NewResponseError(prompt.ID, otherDirOpen("Home", "Default")))
	wantOtherDirRefusal(t, mcpBlock(t, ch2))
	second.wantChoice(t, "")
	first.wantRecords(t)

	f2.bindResultFor(t, "b1", proto.AnswerConfirmed, "Default")
	f1.bindResultFor(t, "b1", proto.AnswerConfirmed, "Default")
	f1.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, ch1))
	first.wantRecords(t, homeRecord)
	second.wantNoLines(t, f2)
}

// TestBindAnswerOtherDirDropped: the user answers the old prompt of another directory
// in the moment after this daemon sent its bind_prompt. That answer is not for this
// run, whose prompt opens after it, so only the answer that names its directory ends
// the run. Each first answer is the opposite of the second, so a run that takes it
// has the wrong end.
func TestBindAnswerOtherDirDropped(t *testing.T) {
	t.Run("the other is a decline", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		f.showPrompt(t)
		f.bindResultFor(t, "b1", proto.AnswerDeclined, "Default")
		f.bindResultFor(t, "b1", proto.AnswerConfirmed, "Profile 1")
		f.finishStatus(t, "b1")
		wantSuccess(t, mcpBlock(t, ch))
		h.wantRecords(t, workRecord)
	})

	t.Run("the other is a confirm", func(t *testing.T) {
		h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "browser_launch", workArgs)
		f.showPrompt(t)
		f.bindResultFor(t, "b1", proto.AnswerConfirmed, "Default")
		f.bindResultFor(t, "b1", proto.AnswerDeclined, "Profile 1")
		wantRefusal(t, mcpBlock(t, ch), proto.CodeBindDeclined, proto.SourceUser)
		h.wantRecords(t)
	})
}

// TestBindRunStaysThroughWrite holds the write of a confirm on the pairing lock. The
// answer has come and no record exists yet, so a repeat call in this gap must join
// the run. With no run it would start a second Chrome and a second prompt.
func TestBindRunStaysThroughWrite(t *testing.T) {
	h, cs, notes := startProgressDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	first := mcpSend(t.Context(), cs, "browser_launch", workArgs)
	f.showPrompt(t)

	path, err := paths.PairingLockPath()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}

	f.bindResult(t, "b1", proto.AnswerConfirmed)
	waitUntil(t, "the answer", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.binds) == 0
	})
	repeat := mcpSendToken(t.Context(), cs, "browser_launch", workArgs, "repeat")
	waitUntil(t, "the join", func() bool { return notes.count() == 1 })
	h.wantRecords(t)
	lock.Close()

	f.finishStatus(t, "b1")
	f.finishStatus(t, "b1")
	wantSuccess(t, mcpBlock(t, first))
	wantSuccess(t, mcpBlock(t, repeat))
	h.wantRuns(t, 1)
}

// TestBindRunEndsOnExit: exit ends the open call and the run, and leaves no
// goroutine for the exit wait to log.
func TestBindRunEndsOnExit(t *testing.T) {
	h := startDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	f := h.connect(t, "b1")
	ch := h.callLaunch(context.Background(), workArgs)
	f.showPrompt(t)
	h.stop()
	if reply(t, ch).Envelope.Error == nil {
		t.Error("the call has no error")
	}
	if text := h.stderr.String(); strings.Contains(text, "still running") {
		t.Errorf("stderr = %q", text)
	}
}

// TestBindNoSpawnDuringExit: spawn runs nothing during exit, so a run can stay open
// with no owner. Its caller must still return.
func TestBindNoSpawnDuringExit(t *testing.T) {
	h := startDaemon(t, launchOpts(t, fakechrome.Exit(0), twoProfiles))
	h.stop()
	end := h.offer(launchTarget{dir: "Default", label: "Home"}, "b1", false)
	if end.run == nil {
		t.Fatalf("end = %+v, want a run", end)
	}
	ch := make(chan Reply, 1)
	go func() { ch <- h.waitRun(context.Background(), end, toolCall("browser_launch", "")).Reply }()
	wantCode(t, reply(t, ch), proto.CodeTimeout)
}
