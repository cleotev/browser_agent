package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

// promptQuiet is the "no request leaves in 200 ms" of the issue.
const promptQuiet = 200 * time.Millisecond

// clickArgs is the act of the chain of issue 245: only tab_id, action, and ref.
const clickArgs = `{"tab_id":12,"action":"click","ref":"e1"}`

// promptLink is the fake extension of these tests. Each send puts its pending entry on
// one link with addPendingLocked, as roundTrip does, so a wait takes the link as its
// pin, and the test answers through the real onResponse and inbound. So a response
// and its event come in the order of the read loop. The send skips route and pick.
type promptLink struct {
	t    *testing.T
	d    *Daemon
	l    *link
	sent chan string // The id of each request, in order.
}

func newPromptLink(t *testing.T) *promptLink {
	t.Helper()
	return newPromptLinkOn(t, bareDaemon(t, Config{}), 1)
}

// newPromptLinkOn returns link n of d, as a second host or a second browser.
func newPromptLinkOn(t *testing.T, d *Daemon, n int) *promptLink {
	l := &link{pingPrefix: fmt.Sprintf("ping-%d-", n), pending: make(map[string]pendingReq), name: "Chrome", os: "macOS", chromeVersion: "158.0"}
	return &promptLink{t: t, d: d, l: l, sent: make(chan string, 16)}
}

// send is the send of each call: one request with a new id, and the response that the
// test gives to it.
func (p *promptLink) send(ctx context.Context) Reply {
	id := newID()
	ch := make(chan outcome, 1)
	p.d.mu.Lock()
	addPendingLocked(ctx, p.l, id, ch)
	p.d.mu.Unlock()
	p.sent <- id
	select {
	case o := <-ch:
		if o.env.CDP == nil {
			o.env.CDP = []string{}
		}
		return Reply{Envelope: o.env, Browser: p.d.browserOf(p.l)}
	case <-ctx.Done():
		p.d.mu.Lock()
		delete(p.l.pending, id)
		p.d.mu.Unlock()
		return refused(id, callCancelled())
	}
}

// actCall is one act of the test, on a goroutine.
type actCall struct {
	out    chan toolOutcome
	rec    *callRecord // Read it after out.
	cancel context.CancelFunc
}

// call starts one act with args.
func (p *promptLink) call(args string) *actCall {
	rec := &callRecord{}
	ctx, cancel := context.WithCancel(context.WithValue(p.t.Context(), recordKey{}, rec))
	p.t.Cleanup(cancel)
	r := &actCall{out: make(chan toolOutcome, 1), rec: rec, cancel: cancel}
	go func() { r.out <- p.d.sendWithPrompt(ctx, toolCall("act", args), p.send) }()
	return r
}

// next returns the id of the next request.
func (p *promptLink) next() string {
	p.t.Helper()
	select {
	case id := <-p.sent:
		return id
	case <-time.After(deadline):
		p.t.Fatal("no request")
		return ""
	}
}

// none fails if a request leaves within promptQuiet.
func (p *promptLink) none(why string) {
	p.t.Helper()
	select {
	case id := <-p.sent:
		p.t.Fatalf("%s: request %s left", why, id)
	case <-time.After(promptQuiet):
	}
}

// respond answers request id with e through onResponse.
func (p *promptLink) respond(id string, e proto.Envelope) {
	e.V, e.ID, e.Type = proto.ProtocolVersion, id, proto.TypeResponse
	p.d.onResponse(p.l, e)
}

// prompt answers request id with ok false and the site prompt pid.
func (p *promptLink) prompt(id, pid string) { p.respond(id, promptOf(pid, siteGrant)) }

// result answers request id with the act result of the fixture, and with g if it is
// not nil.
func (p *promptLink) result(id string, g *proto.Grant) {
	e, err := proto.NewResponseOK(id, json.RawMessage(fixtureFile(p.t, "results", "act.json")))
	if err != nil {
		p.t.Fatal(err)
	}
	e.Grant = g
	p.respond(id, e)
}

// fail answers request id with the error e, and with g if it is not nil.
func (p *promptLink) fail(id string, e proto.Error, g *proto.Grant) {
	env := proto.NewResponseError(id, e)
	env.Grant = g
	p.respond(id, env)
}

// answer sends the prompt_result of pid through inbound.
func (p *promptLink) answer(pid, answer, choice string, e *proto.Error) {
	p.d.inbound(p.l, promptResultOf(pid, answer, choice, e))
}

// promptResultOf returns the prompt_result of pid, as the host sends it: with no
// client.
func promptResultOf(pid, answer, choice string, e *proto.Error) proto.Envelope {
	raw, _ := json.Marshal(pid) // A string always encodes.
	return proto.Envelope{V: proto.ProtocolVersion, Type: proto.TypeEvent, Name: proto.EventPromptResult,
		Prompt: raw, Answer: answer, Choice: choice, Error: e}
}

// end returns the outcome of r.
func (r *actCall) end(t *testing.T) toolOutcome {
	t.Helper()
	select {
	case o := <-r.out:
		return o
	case <-time.After(deadline):
		t.Fatal("the call did not end")
		return toolOutcome{}
	}
}

// open fails if r ends within promptQuiet.
func (r *actCall) open(t *testing.T, why string) {
	t.Helper()
	select {
	case o := <-r.out:
		t.Fatalf("%s: the call ended with %+v", why, o.Reply.Envelope)
	case <-time.After(promptQuiet):
	}
}

// waits reports whether pid has a run with n keys, and the key of args waits on it
// with calls live calls.
func (p *promptLink) waits(pid, args string, keys, calls int) bool {
	p.d.mu.Lock()
	defer p.d.mu.Unlock()
	run := p.d.prompts[runKey{p.l, pid}]
	w := p.d.openWaitLocked(loopKey("act", canonicalArgs(json.RawMessage(args))), p.l)
	return run != nil && len(run.keys) == keys && w != nil && w.run == run && len(w.calls) == calls
}

// waitOn waits until the key of args waits on pid with calls live calls, and pid has
// keys keys.
func (p *promptLink) waitOn(pid, args string, keys, calls int) {
	p.t.Helper()
	waitUntil(p.t, fmt.Sprintf("%d calls on %s, with %d keys", calls, pid, keys), func() bool { return p.waits(pid, args, keys, calls) })
}

// openAndJoin starts an act that waits on p1, then an identical act that joins it with
// its one request, and returns both.
func (p *promptLink) openAndJoin() (first, join *actCall) {
	p.t.Helper()
	first = p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.waitOn("p1", clickArgs, 1, 1)
	join = p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.waitOn("p1", clickArgs, 1, 2)
	return first, join
}

// idle reports whether the daemon holds no wait.
func (p *promptLink) idle() bool {
	p.d.mu.Lock()
	defer p.d.mu.Unlock()
	return len(p.d.prompts) == 0 && len(p.d.promptKeys) == 0
}

var (
	siteGrant      = proto.Grant{Kind: proto.PromptSite, Rules: []string{proto.RuleSite}, Source: proto.SourceBuiltin, Site: "127.0.0.1:49555"}
	protectedGrant = proto.Grant{Kind: proto.PromptProtected, Rules: []string{proto.RulePattern, proto.RuleRForm}, Source: proto.SourceUser, Site: "127.0.0.1:49555"}
	notAllowed     = proto.MustError(proto.CodeSiteNotAllowed, "The user did not allow this site.", "Ask the user before you try this site again.", proto.SourceUser)
	frameGrant     = proto.Grant{Kind: proto.PromptSite, Rules: []string{proto.RuleSite}, Source: proto.SourceBuiltin, Site: "127.0.0.1:49556"}
	downloadGrant  = proto.Grant{Kind: proto.PromptDownload, Rules: []string{proto.RuleDownload}, Source: proto.SourceBuiltin, Site: "127.0.0.1:49555"}
)

// promptOf returns a response with ok false and the prompt pid of g.
func promptOf(pid string, g proto.Grant) proto.Envelope {
	raw, _ := json.Marshal(proto.Prompt{ID: pid, Grant: g}) // These values always encode.
	return proto.Envelope{OK: new(false), Prompt: raw}
}

// heldOf returns a response with ok true, the act result of the fixture, and the
// prompt pid of g: its action ran, and an answer is owed.
func heldOf(t *testing.T, pid string, g proto.Grant) proto.Envelope {
	e := promptOf(pid, g)
	e.OK, e.Result = new(true), fixtureFile(t, "results", "act.json")
	return e
}

// wantPromptKeys fails unless the end line of rec has these prompt keys.
func wantPromptKeys(t *testing.T, rec *callRecord, rules []string, g proto.Grant, answer string, joined bool) {
	t.Helper()
	e := rec.end(nil)
	if !slices.Equal(e.Rules, rules) || e.Source != string(g.Source) || e.Site != g.Site || e.Answer != answer || e.Joined != joined {
		t.Errorf("end line keys = %v %q %q %q %v, want %v %q %q %q %v", e.Rules, e.Source, e.Site, e.Answer, e.Joined,
			rules, g.Source, g.Site, answer, joined)
	}
}

// wantNoPromptKeys fails if a key of v, at any depth, is prompt or grant: they never
// reach the MCP result.
func wantNoPromptKeys(t *testing.T, v any) {
	t.Helper()
	switch v := v.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if key == "prompt" || key == "grant" {
				t.Errorf("the MCP result has the key %s", key)
			}
			wantNoPromptKeys(t, v[key])
		}
	case []any:
		for _, item := range v {
			wantNoPromptKeys(t, item)
		}
	}
}

// wantEndError fails unless o fails with exactly e.
func wantEndError(t *testing.T, o toolOutcome, e proto.Error) {
	t.Helper()
	got := o.Reply.Envelope.Error
	if got == nil || *got != e {
		t.Errorf("outcome error = %+v, want %+v", got, e)
	}
}

// wantEndOK fails unless o is the act success of the fixture.
func wantEndOK(t *testing.T, o toolOutcome) {
	t.Helper()
	env := o.Reply.Envelope
	if env.OK == nil || !*env.OK || env.Error != nil || o.Reply.Browser == nil {
		t.Errorf("outcome = %+v, want a success", env)
	}
}

// Allow: no second request leaves before the answer. After allow, one request leaves
// with a new id, its answer is the outcome, and the record has the four keys of the
// prompt with the answer once.
func TestPromptAllowSendsAgain(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	first := p.next()
	p.prompt(first, "p1")
	p.none("before the answer")
	r.open(t, "before the answer")
	p.answer("p1", proto.AnswerAllow, "", nil)
	second := p.next()
	if second == first {
		t.Error("the second request has the id of the first")
	}
	p.result(second, nil)
	wantEndOK(t, r.end(t))
	wantPromptKeys(t, r.rec, []string{proto.RuleSite}, siteGrant, proto.ChoiceOnce, false)
	if r.rec.NoCount {
		t.Error("the call is not counted")
	}
	if !p.idle() {
		t.Error("the daemon still holds a wait")
	}
}

// A call with no prompt and no grant has none of the five keys.
func TestPromptNoPromptNoKeys(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	p.result(p.next(), nil)
	wantEndOK(t, r.end(t))
	wantPromptKeys(t, r.rec, nil, proto.Grant{}, "", false)
}

// Decline: the call returns the error of the event, and no request leaves. The daemon
// keeps nothing, so the next identical call reaches the extension.
func TestPromptDecline(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.answer("p1", proto.AnswerDecline, "", &notAllowed)
	wantEndError(t, r.end(t), notAllowed)
	wantPromptKeys(t, r.rec, []string{proto.RuleSite}, siteGrant, proto.AnswerDecline, false)
	p.none("after the decline")
	if !p.idle() {
		t.Fatal("the daemon keeps a wait after the decline")
	}
	next := p.call(clickArgs)
	p.result(p.next(), nil)
	wantEndOK(t, next.end(t))
}

// A response with grant gives the answer kept with the facts of the grant, for a kept
// decline and for a kept allow (ruling R14).
func TestPromptKeptAnswer(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	p.fail(p.next(), notAllowed, &siteGrant)
	wantEndError(t, r.end(t), notAllowed)
	wantPromptKeys(t, r.rec, []string{proto.RuleSite}, siteGrant, answerKept, false)

	r = p.call(clickArgs)
	p.result(p.next(), &protectedGrant)
	wantEndOK(t, r.end(t))
	wantPromptKeys(t, r.rec, protectedGrant.Rules, protectedGrant, answerKept, false)
}

// When the extension answers the repeat with a new prompt in place of a kept decline,
// the call waits.
func TestPromptKeptPlaceTakesNewPrompt(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	p.prompt(p.next(), "p2")
	r.open(t, "on the new prompt")
	p.answer("p2", proto.AnswerDecline, "", &notAllowed)
	wantEndError(t, r.end(t), notAllowed)
}

// Join: an identical call sends one request, gets the same prompt id, and waits on the
// same run. After allow exactly one request leaves, and both calls return its answer.
// The join has joined and does not count.
func TestPromptJoin(t *testing.T) {
	p := newPromptLink(t)
	first, join := p.openAndJoin()
	p.none("after the join")

	p.answer("p1", proto.AnswerAllow, proto.ChoiceSession, nil)
	p.result(p.next(), nil)
	p.none("after the one send")
	a, b := first.end(t), join.end(t)
	wantEndOK(t, a)
	wantEndOK(t, b)
	blockA, blockB := blockOf(t, p.d.respond(t.Context(), "act", a)), blockOf(t, p.d.respond(t.Context(), "act", b))
	if !reflect.DeepEqual(blockA, blockB) {
		t.Errorf("two MCP results:\n%v\n%v", blockA, blockB)
	}
	wantNoPromptKeys(t, blockA)
	wantPromptKeys(t, first.rec, []string{proto.RuleSite}, siteGrant, proto.ChoiceSession, false)
	wantPromptKeys(t, join.rec, []string{proto.RuleSite}, siteGrant, proto.ChoiceSession, true)
	if first.rec.NoCount || !join.rec.NoCount {
		t.Errorf("NoCount = %v, %v, want false for the first call and true for the join", first.rec.NoCount, join.rec.NoCount)
	}
}

// A cancelled first call and a live repeat: after allow one request leaves, and the
// repeat gets its answer. With both calls cancelled no request leaves.
func TestPromptJoinCancelled(t *testing.T) {
	t.Run("first cancelled", func(t *testing.T) {
		p := newPromptLink(t)
		first, join := p.openAndJoin()
		first.cancel()
		wantEndError(t, first.end(t), callCancelled())
		p.answer("p1", proto.AnswerAllow, "", nil)
		p.result(p.next(), nil)
		wantEndOK(t, join.end(t))
		p.none("after the send of the repeat")
	})
	t.Run("both cancelled", func(t *testing.T) {
		p := newPromptLink(t)
		first, join := p.openAndJoin()
		first.cancel()
		join.cancel()
		first.end(t)
		join.end(t)
		p.answer("p1", proto.AnswerAllow, "", nil)
		p.none("with no live call")
		if !p.idle() {
			t.Error("the daemon still holds a wait")
		}
	})
}

// The answer to the request of a join is the outcome of the key: unknown_tab ends both
// calls, and a new prompt id moves both, so an answer for the old id changes nothing.
func TestPromptJoinReplies(t *testing.T) {
	t.Run("unknown_tab", func(t *testing.T) {
		p := newPromptLink(t)
		first := p.call(clickArgs)
		p.prompt(p.next(), "p1")
		p.waitOn("p1", clickArgs, 1, 1)
		join := p.call(clickArgs)
		p.fail(p.next(), unknownTab(), nil)
		wantEndError(t, first.end(t), unknownTab())
		wantEndError(t, join.end(t), unknownTab())
		if !p.idle() {
			t.Error("the old wait stays")
		}
	})
	t.Run("new id", func(t *testing.T) {
		p := newPromptLink(t)
		first := p.call(clickArgs)
		p.prompt(p.next(), "p1")
		p.waitOn("p1", clickArgs, 1, 1)
		join := p.call(clickArgs)
		p.prompt(p.next(), "p2")
		p.waitOn("p2", clickArgs, 1, 2)
		p.answer("p1", proto.AnswerDecline, "", &notAllowed)
		first.open(t, "after an answer for the old id")
		join.open(t, "after an answer for the old id")
		p.none("after an answer for the old id")
		p.answer("p2", proto.AnswerDecline, "", &notAllowed)
		wantEndError(t, first.end(t), notAllowed)
		wantEndError(t, join.end(t), notAllowed)
	})
}

// Two identical calls whose first sends are out together: the second response finds
// the wait that the first opened, and its call joins it. One wait serves the key, so
// an allow sends one request.
func TestPromptOverlapJoins(t *testing.T) {
	p := newPromptLink(t)
	a := p.call(clickArgs)
	idA := p.next()
	b := p.call(clickArgs)
	idB := p.next() // b sent, so it found no wait to join.
	p.prompt(idA, "p1")
	p.prompt(idB, "p1")
	if !p.waits("p1", clickArgs, 1, 2) {
		t.Fatal("the two calls are not on one wait")
	}
	p.answer("p1", proto.AnswerAllow, "", nil)
	p.result(p.next(), nil)
	p.none("after the one send")
	wantEndOK(t, a.end(t))
	wantEndOK(t, b.end(t))
	wantPromptKeys(t, b.rec, []string{proto.RuleSite}, siteGrant, proto.ChoiceOnce, true)
	if a.rec.Joined || !b.rec.NoCount {
		t.Errorf("records = %+v, %+v", a.rec, b.rec)
	}
}

// Two identical calls whose first sends are out together on two links do not share a
// wait (issue 304): each waits on the prompt of its own link, the pin of its calls. An
// allow on the second link sends the request of the second call there, and the
// first call still waits on the first link.
func TestPromptOverlapOtherLinkApart(t *testing.T) {
	p := newPromptLink(t)
	q := newPromptLinkOn(t, p.d, 2)
	a := p.call(clickArgs)
	idA := p.next()
	b := q.call(clickArgs)
	idB := q.next()
	p.prompt(idA, "p1")
	p.waitOn("p1", clickArgs, 1, 1)
	q.prompt(idB, "q1")
	if !q.waits("q1", clickArgs, 1, 1) || !p.waits("p1", clickArgs, 1, 1) {
		t.Fatal("the call of the second link joined the wait of the first link")
	}
	q.answer("q1", proto.AnswerAllow, "", nil)
	q.result(q.next(), nil)
	wantEndOK(t, b.end(t))
	p.none("after the allow on the other link")
	a.open(t, "after the allow on the other link")
	p.answer("p1", proto.AnswerDecline, "", &notAllowed)
	wantEndError(t, a.end(t), notAllowed)
	q.none("after the decline on the first link")
}

// The wait of a key on the second link stays the open wait of the key there: after the
// wait of the first link ends, an identical call with no pin joins it, and one allow
// sends one request, so the extension gets the request once (issue 304).
func TestPromptOneSendPerLink(t *testing.T) {
	p := newPromptLink(t)
	q := newPromptLinkOn(t, p.d, 2)
	a := p.call(clickArgs)
	idA := p.next()
	b := q.call(clickArgs)
	idB := q.next()
	p.prompt(idA, "p1")
	q.prompt(idB, "q1")
	q.waitOn("q1", clickArgs, 1, 1)
	p.answer("p1", proto.AnswerDecline, "", &notAllowed)
	wantEndError(t, a.end(t), notAllowed)
	c := q.call(clickArgs)
	q.prompt(q.next(), "q1") // The join sends its request again (ruling R15).
	q.waitOn("q1", clickArgs, 1, 2)
	q.answer("q1", proto.AnswerAllow, "", nil)
	q.result(q.next(), nil)
	q.none("after the one send")
	wantEndOK(t, b.end(t))
	wantEndOK(t, c.end(t))
}

// pick gives a send with a pin its pin, with no browser choice: the daemon has no
// link in its table, and the pin still passes, also when it closed (roundTrip ends
// that send). An asleep pin gets extension_asleep with the pin, a pin with the
// mismatch mark gets protocol_mismatch with no link, and a cancelled send is
// cancelled (issue 304).
func TestPickPinned(t *testing.T) {
	d := bareDaemon(t, Config{})
	l := &link{pending: make(map[string]pendingReq)}
	ctx := withPromptHook(t.Context(), &promptKey{}, l)
	if got, refusal := d.pick(withPromptHook(t.Context(), &promptKey{}, nil)); got != nil || refusal == nil || refusal.Code != proto.CodeNoBrowser {
		t.Fatalf("pick with no pin = %v %+v, want no_browser from the empty table", got, refusal)
	}
	if got, refusal := d.pick(ctx); got != l || refusal != nil {
		t.Errorf("pick = %v %+v, want the pin", got, refusal)
	}
	l.unanswered = missedPings + 1
	if got, refusal := d.pick(ctx); got != l || refusal == nil || refusal.Code != proto.CodeExtensionAsleep {
		t.Errorf("pick of an asleep pin = %v %+v, want extension_asleep with the pin", got, refusal)
	}
	mismatch := proto.MustError(proto.CodeProtocolMismatch, "protocol mismatch", "Rebuild the daemon.", proto.SourceBuiltin)
	l.mismatch = &mismatch
	if got, refusal := d.pick(ctx); got != nil || refusal == nil || *refusal != mismatch {
		t.Errorf("pick of a mismatched pin = %v %+v, want its mismatch with no link", got, refusal)
	}
	l.pending = nil // A closed link passes, also when it was asleep or marked.
	if got, refusal := d.pick(ctx); got != l || refusal != nil {
		t.Errorf("pick of a closed pin = %v %+v, want the pin", got, refusal)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, refusal := d.pick(cancelled); refusal == nil || *refusal != callCancelled() {
		t.Errorf("pick of a cancelled send = %+v", refusal)
	}
}

// A later send whose pin closed gets no_browser that names the browser of the pin. A
// first send whose link closed names none, as section 17.1 says (issue 304).
func TestRouteClosedPin(t *testing.T) {
	d := bareDaemon(t, Config{})
	l := &link{name: "Chrome", os: "macOS", chromeVersion: "158.0"} // Closed: no pending map.
	e, err := proto.NewRequest(newID(), "act", json.RawMessage(clickArgs))
	if err != nil {
		t.Fatal(err)
	}
	later := d.route(withPromptHook(t.Context(), &promptKey{}, l), e, d.pick)
	if got := later.Envelope.Error; got == nil || got.Code != proto.CodeNoBrowser || later.Browser == nil || later.Browser.Name != "Chrome" {
		t.Errorf("later send = %+v %+v, want no_browser that names Chrome", got, later.Browser)
	}
	first := d.route(withPromptHook(t.Context(), &promptKey{}, nil), e, func(context.Context) (*link, *proto.Error) { return l, nil })
	if got := first.Envelope.Error; got == nil || got.Code != proto.CodeNoBrowser || first.Browser != nil {
		t.Errorf("first send = %+v %+v, want no_browser that names no browser", got, first.Browser)
	}
}

// A join of a call whose earlier step went to another link takes no wait: it sends its
// own request (issue 304). A call with no pin joins, and takes the pin of the wait.
func TestJoinNeedsSamePin(t *testing.T) {
	p := newPromptLink(t)
	q := newPromptLinkOn(t, p.d, 2)
	r := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.waitOn("p1", clickArgs, 1, 1)
	key := loopKey("act", canonicalArgs(json.RawMessage(clickArgs)))
	if w := p.d.join(key, &promptCall{done: make(chan struct{})}, q.l); w != nil {
		t.Fatal("a call pinned to the second link joined the wait of the first")
	}
	p.none("after a refused join")
	if w := p.d.join(key, &promptCall{done: make(chan struct{})}, p.l); w == nil || w.pin != p.l {
		t.Fatalf("join on the same link = %v, want the wait of the first link", w)
	}
	p.prompt(p.next(), "p1") // The join sends its request again (ruling R15).
	p.answer("p1", proto.AnswerDecline, "", &notAllowed)
	wantEndError(t, r.end(t), notAllowed)
}

// A wait whose link closed while its send after an allow is out is not open: a new
// call with no pin, or with that pin, does not join it (issue 304, review).
func TestJoinSkipsClosedLink(t *testing.T) {
	p := newPromptLink(t)
	p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.waitOn("p1", clickArgs, 1, 1)
	p.answer("p1", proto.AnswerAllow, "", nil)
	p.next() // The send after the allow is out.
	p.d.mu.Lock()
	p.l.pending = nil // As closeLink does, before roundTrip ends that send.
	p.d.mu.Unlock()
	key := loopKey("act", canonicalArgs(json.RawMessage(clickArgs)))
	for _, pin := range []*link{nil, p.l} {
		if w := p.d.join(key, &promptCall{done: make(chan struct{})}, pin); w != nil {
			t.Errorf("a call with pin %v joined the wait of a closed link", pin)
		}
	}
}

// A join of a send that is out takes the outcome of that send and sends nothing.
func TestPromptJoinDuringSend(t *testing.T) {
	p := newPromptLink(t)
	first := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.waitOn("p1", clickArgs, 1, 1)
	p.answer("p1", proto.AnswerAllow, "", nil)
	second := p.next()
	join := p.call(clickArgs)
	p.none("from a join of a send that is out")
	p.result(second, nil)
	wantEndOK(t, first.end(t))
	wantEndOK(t, join.end(t))
	if !join.rec.Joined || !join.rec.NoCount {
		t.Errorf("join record = %+v", join.rec)
	}
}

// A call with other arguments whose response has the same prompt id waits on the same
// run, and one decline ends both. An allow sends one request for each key.
func TestPromptOtherArgsSameRun(t *testing.T) {
	const other = `{"tab_id":12,"action":"click","ref":"e2"}`
	for _, answer := range []string{proto.AnswerDecline, proto.AnswerAllow} {
		t.Run(answer, func(t *testing.T) {
			p := newPromptLink(t)
			a := p.call(clickArgs)
			p.prompt(p.next(), "p1")
			b := p.call(other)
			p.prompt(p.next(), "p1")
			p.waitOn("p1", other, 2, 1)
			if answer == proto.AnswerDecline {
				p.answer("p1", proto.AnswerDecline, "", &notAllowed)
				wantEndError(t, a.end(t), notAllowed)
				wantEndError(t, b.end(t), notAllowed)
				return
			}
			p.answer("p1", proto.AnswerAllow, "", nil)
			p.result(p.next(), nil)
			p.result(p.next(), nil)
			wantEndOK(t, a.end(t))
			wantEndOK(t, b.end(t))
			if b.rec.Joined {
				t.Error("a call with other arguments is a join")
			}
		})
	}
}

// Cancel: the wait ends at once. A late allow sends nothing, and a late decline changes
// nothing. After either, an identical call goes to the extension, and its response with
// grant gives the answer kept.
func TestPromptCancelThenLateAnswer(t *testing.T) {
	for _, late := range []string{proto.AnswerAllow, proto.AnswerDecline} {
		t.Run(late, func(t *testing.T) {
			p := newPromptLink(t)
			r := p.call(clickArgs)
			p.prompt(p.next(), "p1")
			p.waitOn("p1", clickArgs, 1, 1)
			r.cancel()
			wantEndError(t, r.end(t), callCancelled())
			wantPromptKeys(t, r.rec, []string{proto.RuleSite}, siteGrant, "", false)
			if late == proto.AnswerAllow {
				p.answer("p1", proto.AnswerAllow, "", nil)
			} else {
				p.answer("p1", proto.AnswerDecline, "", &notAllowed)
			}
			p.none("after a late " + late)
			if !p.idle() {
				t.Fatal("the daemon holds a wait")
			}
			next := p.call(clickArgs)
			id := p.next()
			if late == proto.AnswerAllow {
				p.result(id, &siteGrant)
				wantEndOK(t, next.end(t))
			} else {
				p.fail(id, notAllowed, &siteGrant)
				wantEndError(t, next.end(t), notAllowed)
			}
			wantPromptKeys(t, next.rec, []string{proto.RuleSite}, siteGrant, answerKept, false)
			if next.rec.Joined {
				t.Error("the call after a cancel is a join")
			}
		})
	}
}

// stopped returns the error of the event with the source builtin. A decline with
// unknown_tab returns unknown_tab. After each, the next identical call sends.
func TestPromptStoppedAndClosedTab(t *testing.T) {
	for name, e := range map[string]struct {
		answer string
		err    proto.Error
	}{
		"stopped":    {proto.AnswerStopped, stoppedError()},
		"closed tab": {proto.AnswerDecline, unknownTab()},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPromptLink(t)
			r := p.call(clickArgs)
			p.prompt(p.next(), "p1")
			p.answer("p1", e.answer, "", &e.err)
			wantEndError(t, r.end(t), e.err)
			next := p.call(clickArgs)
			p.result(p.next(), nil)
			wantEndOK(t, next.end(t))
		})
	}
}

// A response with ok true and a download prompt is held. The outcome is the held result
// with download allowed after allow, and declined after each other answer. It passes
// the MCP schema, and a join sends nothing.
func TestPromptHeldDownload(t *testing.T) {
	for answer, want := range map[string]string{
		proto.AnswerAllow:   proto.AnswerAllowed,
		proto.AnswerDecline: proto.AnswerDeclined,
		proto.AnswerStopped: proto.AnswerDeclined,
	} {
		t.Run(answer, func(t *testing.T) {
			p := newPromptLink(t)
			r := p.call(clickArgs)
			p.respond(p.next(), heldOf(t, "d1", downloadGrant))
			r.open(t, "on a held result")
			join := p.call(clickArgs)
			p.none("from a join of a held result")
			var e *proto.Error
			if answer == proto.AnswerStopped {
				e = new(stoppedError())
			}
			p.answer("d1", answer, "", e)
			for _, run := range []*actCall{r, join} {
				o := run.end(t)
				block := blockOf(t, p.d.respond(t.Context(), "act", o))
				wantNoPromptKeys(t, block)
				result, _ := block["result"].(map[string]any)
				if result["download"] != want || result["generation"] != float64(4) {
					t.Errorf("result = %v, want download %s", block["result"], want)
				}
			}
			p.none("after the answer")
		})
	}
}

// Two prompts in one call: rules holds the rules of both in order, and source, site,
// and answer come from the last one. A kept decline of a later phase is kept.
func TestPromptTwoPhases(t *testing.T) {
	t.Run("two prompts", func(t *testing.T) {
		p := newPromptLink(t)
		r := p.call(clickArgs)
		p.prompt(p.next(), "p1")
		p.answer("p1", proto.AnswerAllow, proto.ChoiceAlways, nil)
		p.respond(p.next(), promptOf("p2", protectedGrant))
		p.answer("p2", proto.AnswerAllow, "", nil)
		p.result(p.next(), &protectedGrant) // The grant of the allow of the call itself.
		wantEndOK(t, r.end(t))
		wantPromptKeys(t, r.rec, []string{proto.RuleSite, proto.RulePattern, proto.RuleRForm}, protectedGrant, proto.ChoiceOnce, false)
	})
	t.Run("kept decline of the second phase", func(t *testing.T) {
		p := newPromptLink(t)
		r := p.call(clickArgs)
		p.prompt(p.next(), "p1")
		p.answer("p1", proto.AnswerAllow, "", nil)
		declined := proto.MustError(proto.CodeProtectedActionDeclined, "The user declined this action (source: user).",
			"Do not try this action again. Ask the user what to do.", proto.SourceUser)
		p.fail(p.next(), declined, &protectedGrant)
		wantEndError(t, r.end(t), declined)
		wantPromptKeys(t, r.rec, []string{proto.RuleSite, proto.RulePattern, proto.RuleRForm}, protectedGrant, answerKept, false)
	})
}

// The limit is 5 sends in one call. A prompt after the fifth gives the bad-response
// cdp_error, and no sixth request leaves.
func TestPromptSendLimit(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	for i := range maxPromptSends {
		pid := "p" + string(rune('1'+i))
		p.prompt(p.next(), pid)
		p.answer(pid, proto.AnswerAllow, "", nil)
	}
	wantEndError(t, r.end(t), badResponse())
	p.none("after the limit")
}

// A prompt_result right after its response, before the call reads the response, ends
// the call. onResponse starts the wait before the channel send.
func TestPromptResultRightAfterResponse(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	id := p.next()
	p.prompt(id, "p1")
	p.answer("p1", proto.AnswerDecline, "", &notAllowed)
	wantEndError(t, r.end(t), notAllowed)
}

// A response or an event that breaks the contract gives the bad-response cdp_error,
// and no wait stays.
func TestPromptBadForms(t *testing.T) {
	both := promptOf("p1", siteGrant)
	both.Error = &notAllowed
	responses := map[string]proto.Envelope{
		"error and prompt":          both,
		"ok true, kind site":        heldOf(t, "p1", siteGrant),
		"a prompt with no id":       promptOf("", siteGrant),
		"a prompt that is a string": {OK: new(false), Prompt: json.RawMessage(`"p1"`)},
	}
	for name, e := range responses {
		t.Run(name, func(t *testing.T) {
			p := newPromptLink(t)
			r := p.call(clickArgs)
			p.respond(p.next(), e)
			wantEndError(t, r.end(t), badResponse())
			if !p.idle() {
				t.Error("a bad response left a wait")
			}
		})
	}
	t.Run("a decline with no error", func(t *testing.T) {
		p := newPromptLink(t)
		r := p.call(clickArgs)
		p.prompt(p.next(), "p1")
		p.answer("p1", proto.AnswerDecline, "", nil)
		wantEndError(t, r.end(t), badResponse())
	})
	t.Run("an event with no run", func(t *testing.T) {
		p := newPromptLink(t)
		p.answer("p9", proto.AnswerAllow, "", nil)
		p.none("for an id with no run")
		if len(p.d.logs) != 0 {
			t.Error("the drop wrote a log line")
		}
	})
}

// The link of the last response with prompt owns the wait: its close ends the call with
// no_browser (ruling R15). A wait on another link stays.
func TestPromptLinkEndsItsWaits(t *testing.T) {
	p := newPromptLink(t)
	q := newPromptLinkOn(t, p.d, 2)
	a := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	b := q.call(`{"tab_id":13,"action":"click","ref":"e1"}`)
	q.prompt(q.next(), "p2")
	waitUntil(t, "two runs", func() bool {
		p.d.mu.Lock()
		defer p.d.mu.Unlock()
		return len(p.d.prompts) == 2
	})
	gone := p.d.noBrowserLocked()
	p.d.mu.Lock()
	p.d.endPromptsLocked(p.l, gone)
	p.d.mu.Unlock()
	wantEndError(t, a.end(t), gone)
	b.open(t, "on another link")
	b.cancel()
	b.end(t)
}

// Through the loop breaker: a decline counts, and so does a kept decline, so the fourth
// identical call gets repeated_failure. A join does not count, and stopped does not
// count.
func TestPromptLoopCounts(t *testing.T) {
	t.Run("kept decline counts", func(t *testing.T) {
		p := newPromptLink(t)
		h := p.chain()
		ch := p.mcp(h)
		p.prompt(p.next(), "p1")
		p.answer("p1", proto.AnswerDecline, "", &notAllowed)
		wantBlockCode(t, <-ch, proto.CodeSiteNotAllowed)
		for range 2 {
			ch = p.mcp(h)
			p.fail(p.next(), notAllowed, &siteGrant)
			wantBlockCode(t, <-ch, proto.CodeSiteNotAllowed)
		}
		wantBlockCode(t, <-p.mcp(h), proto.CodeRepeatedFailure)
	})
	// If the join counted, the decline would count twice, and the second kept decline
	// would get repeated_failure with no request.
	t.Run("a join does not count", func(t *testing.T) {
		p := newPromptLink(t)
		h := p.chain()
		first := p.mcp(h)
		p.prompt(p.next(), "p1")
		p.waitOn("p1", clickArgs, 1, 1)
		join := p.mcp(h)
		p.prompt(p.next(), "p1")
		p.waitOn("p1", clickArgs, 1, 2)
		p.answer("p1", proto.AnswerDecline, "", &notAllowed)
		wantBlockCode(t, <-first, proto.CodeSiteNotAllowed)
		wantBlockCode(t, <-join, proto.CodeSiteNotAllowed)
		for range 2 {
			ch := p.mcp(h)
			p.fail(p.next(), notAllowed, &siteGrant)
			wantBlockCode(t, <-ch, proto.CodeSiteNotAllowed)
		}
		wantBlockCode(t, <-p.mcp(h), proto.CodeRepeatedFailure)
	})
	t.Run("stopped does not count", func(t *testing.T) {
		p := newPromptLink(t)
		h := p.chain()
		for range 4 {
			ch := p.mcp(h)
			p.prompt(p.next(), "p1")
			p.answer("p1", proto.AnswerStopped, "", new(stoppedError()))
			wantBlockCode(t, <-ch, proto.CodeStopped)
		}
	})
}

// chain is the middleware of the server around a handler that sends act through p.
func (p *promptLink) chain() mcp.MethodHandler {
	d := p.d
	return d.recordCall(d.breakLoop(func(ctx context.Context, _ string, req mcp.Request) (mcp.Result, error) {
		call := req.(*mcp.CallToolRequest)
		return d.respond(ctx, "act", d.sendWithPrompt(ctx, call, p.send)), nil
	}))
}

// mcp runs one act with clickArgs through h on a goroutine.
func (p *promptLink) mcp(h mcp.MethodHandler) <-chan mcp.Result {
	ch := make(chan mcp.Result, 1)
	go func() {
		res, err := h(p.t.Context(), methodCall, toolCall("act", clickArgs))
		if err != nil {
			p.t.Error(err)
		}
		ch <- res
	}()
	return ch
}

// wantBlockCode fails unless res is a failure with code.
func wantBlockCode(t *testing.T, res mcp.Result, code proto.ErrorCode) {
	t.Helper()
	if block := blockOf(t, res); block["code"] != string(code) {
		t.Errorf("block = %v, want %s", block, code)
	}
}

// keptGrant: a grant of another prompt key, such as a kept decline of the frame site
// after an allow of the top site, is a kept answer. The grant of a prompt that the call
// met changes nothing.
func TestKeptGrantSite(t *testing.T) {
	facts, answer := keptGrant([]proto.Grant{siteGrant}, proto.ChoiceOnce, &frameGrant)
	if len(facts) != 2 || facts[1].Site != frameGrant.Site || answer != answerKept {
		t.Errorf("frame grant: facts = %v, answer = %q", facts, answer)
	}
	facts, answer = keptGrant([]proto.Grant{siteGrant}, proto.ChoiceOnce, &siteGrant)
	if len(facts) != 1 || answer != proto.ChoiceOnce {
		t.Errorf("same grant: facts = %v, answer = %q", facts, answer)
	}
	facts, answer = keptGrant([]proto.Grant{siteGrant, frameGrant}, proto.ChoiceOnce, &siteGrant)
	if len(facts) != 2 || answer != proto.ChoiceOnce {
		t.Errorf("grant of an earlier prompt: facts = %v, answer = %q", facts, answer)
	}
	facts, answer = keptGrant([]proto.Grant{siteGrant}, "", &siteGrant)
	if len(facts) != 1 || answer != "" {
		t.Errorf("last prompt with no answer: facts = %v, answer = %q", facts, answer)
	}
	if facts, answer = keptGrant(nil, "", &proto.Grant{Kind: proto.PromptSite}); facts != nil || answer != "" {
		t.Errorf("a bad grant: facts = %v, answer = %q", facts, answer)
	}
}

// A kept decline of the frame site after an allow of the top site: the end line has
// both prompts, the frame site, and kept.
func TestPromptKeptFrameSite(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.answer("p1", proto.AnswerAllow, "", nil)
	p.fail(p.next(), notAllowed, &frameGrant)
	wantEndError(t, r.end(t), notAllowed)
	wantPromptKeys(t, r.rec, []string{proto.RuleSite, proto.RuleSite}, frameGrant, answerKept, false)
}

// An answer that comes while the send of a join is out still reaches the key, which
// stays on its prompt. A decline ends both calls at once. After an allow no other
// request leaves: the send of the join reaches the extension after the answer, so its
// response is the outcome. The end lines have the answer of the person.
func TestPromptAnswerDuringJoinSend(t *testing.T) {
	for _, answer := range []string{proto.AnswerAllow, proto.AnswerDecline} {
		t.Run(answer, func(t *testing.T) {
			p := newPromptLink(t)
			first := p.call(clickArgs)
			p.prompt(p.next(), "p1")
			p.waitOn("p1", clickArgs, 1, 1)
			join := p.call(clickArgs)
			id := p.next()
			want := proto.AnswerDecline
			if answer == proto.AnswerAllow {
				want = proto.ChoiceOnce
				p.answer("p1", proto.AnswerAllow, "", nil)
				p.none("after an allow with the send of the join out")
				p.result(id, &siteGrant)
				wantEndOK(t, first.end(t))
				wantEndOK(t, join.end(t))
			} else {
				p.answer("p1", proto.AnswerDecline, "", &notAllowed)
				wantEndError(t, first.end(t), notAllowed)
				wantEndError(t, join.end(t), notAllowed)
				p.fail(id, notAllowed, &siteGrant) // The late response of the join changes nothing.
				p.none("after the send of the join")
			}
			wantPromptKeys(t, first.rec, []string{proto.RuleSite}, siteGrant, want, false)
			wantPromptKeys(t, join.rec, []string{proto.RuleSite}, siteGrant, want, true)
			waitUntil(t, "no wait", p.idle)
		})
	}
}

// The send after an allow gets a held download: the key holds it, a join sends
// nothing, and the answer gives download. The kept site grant of the response comes
// before the download prompt on the end line.
func TestPromptSendAfterAllowHeld(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.answer("p1", proto.AnswerAllow, proto.ChoiceSession, nil)
	held := heldOf(t, "d1", downloadGrant)
	held.Grant = &siteGrant // The send ran on the grant of the allow.
	p.respond(p.next(), held)
	join := p.call(clickArgs)
	p.none("from a join of a held result")
	p.answer("d1", proto.AnswerAllow, "", nil)
	for _, run := range []*actCall{r, join} {
		block := blockOf(t, p.d.respond(t.Context(), "act", run.end(t)))
		if result, _ := block["result"].(map[string]any); result["download"] != proto.AnswerAllowed {
			t.Errorf("result = %v", block["result"])
		}
	}
	wantPromptKeys(t, r.rec, []string{proto.RuleSite, proto.RuleDownload}, downloadGrant, proto.ChoiceOnce, false)

	// A fresh call that runs on a kept site allow and starts a download.
	fresh := p.call(clickArgs)
	held = heldOf(t, "d2", downloadGrant)
	held.Grant = &siteGrant
	p.respond(p.next(), held)
	p.answer("d2", proto.AnswerDecline, "", nil)
	fresh.end(t)
	wantPromptKeys(t, fresh.rec, []string{proto.RuleSite, proto.RuleDownload}, downloadGrant, proto.AnswerDecline, false)
}

// Exit during a wait cancels the call, no request leaves, and no wait stays.
func TestPromptExitEndsWait(t *testing.T) {
	p := newPromptLink(t)
	r := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	p.waitOn("p1", clickArgs, 1, 1)
	p.d.cancel()
	wantEndError(t, r.end(t), callCancelled())
	p.answer("p1", proto.AnswerAllow, "", nil)
	p.none("after exit")
	if !p.idle() {
		t.Error("a wait stays after exit")
	}
}

// A first send whose call is cancelled as its response with prompt comes: whether the
// call reads the response or its cancel first, it ends cancelled, no wait stays, and a
// late allow sends nothing.
func TestPromptFirstSendCancelledAtResponse(t *testing.T) {
	for _, order := range []string{"cancel first", "response first"} {
		t.Run(order, func(t *testing.T) {
			p := newPromptLink(t)
			r := p.call(clickArgs)
			id := p.next()
			if order == "cancel first" {
				r.cancel()
				p.prompt(id, "p1")
			} else {
				p.prompt(id, "p1")
				r.cancel()
			}
			wantEndError(t, r.end(t), callCancelled())
			waitUntil(t, "no wait", p.idle)
			p.answer("p1", proto.AnswerAllow, "", nil)
			p.none("after a late allow")
		})
	}
}

// A prompt_result answers only the waits of the link that it came on (ruling R15): an
// event of another browser with the same prompt id changes nothing.
func TestPromptResultOnOtherLink(t *testing.T) {
	p := newPromptLink(t)
	q := newPromptLinkOn(t, p.d, 2)
	r := p.call(clickArgs)
	p.prompt(p.next(), "p1")
	q.answer("p1", proto.AnswerDecline, "", &notAllowed)
	r.open(t, "after an event on another link")
	p.answer("p1", proto.AnswerDecline, "", &notAllowed)
	wantEndError(t, r.end(t), notAllowed)
}
