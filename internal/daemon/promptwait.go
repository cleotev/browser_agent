package daemon

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The prompt wait (spec 17.4, Response with a prompt, The wait, The answer, Grant and
// kept answer). A request that needs an answer of the person ends at once with a
// response that carries prompt, and the daemon owns the wait, with no time limit.
//
// The calls of one loop key share one wait, a promptKey: the call that opened it,
// each join, and each call whose own response came with the prompt of the key. A
// promptRun is one prompt id with the keys that wait on it, because a call with other
// arguments can meet the same prompt. The first send of a call is its own. Each later
// send of a key, after an allow and for a join, runs on a goroutine of the daemon with
// the send of the key, so a cancelled call cannot drop a send that another call of the
// key waits for. A send starts only when the key has a live call, and one send of a
// key is out at a time (ruling R15). The daemon keeps no answer (ruling R14): the
// grants and the kept declines live in the extension.
//
// The order of the read loop is the order of the extension. onResponse starts the
// wait of a response with prompt under Daemon.mu, before the call reads the response,
// so a prompt_result that comes right after it finds the wait. Daemon.mu guards each
// field of the three types below, but the fields that do not change after the value
// is made.

// promptNote is the text of each progress note of a call that waits for the person,
// on a prompt and on a bind.
const promptNote = "Waiting for the user to answer the prompt in Chrome."

// maxPromptSends is the number of requests of one wait: the first send and one
// after each allow. A call asks in two phases at most, and the site phase can ask for
// the top site and then for a frame site (spec 17.4, Stop, exit, and several prompts,
// item 4), so a sixth send means that the extension breaks the contract.
const maxPromptSends = 5

// answerKept is the audit answer of a response with grant: a kept allow, or a kept
// decline that the extension gave (ruling R14).
const answerKept = "kept"

// promptRun is one prompt that calls of this daemon wait on, by its id.
type promptRun struct {
	id   string
	keys []*promptKey
}

// promptKey is the wait of one loop key.
type promptKey struct {
	key  callKey
	send func(context.Context) Reply // Of the call that made the key. Each call of the key makes the same request.

	calls   []*promptCall   // The live calls of the key, in the order of their arrival.
	run     *promptRun      // nil before the first prompt and while a send is out.
	link    *link           // The link of the last response with prompt (ruling R15).
	facts   proto.Grant     // The prompt of run, for a join.
	held    *proto.Envelope // A response with ok true and prompt: its action ran, and its result waits for the answer.
	sending bool            // A send is out. Its response decides, so the key sends no other.
	sends   int             // The first send and each send after an allow.
}

// promptCall is one call that waits. done closes when end is set.
type promptCall struct {
	done   chan struct{}
	wait   *promptKey    // nil after the call left its key, or after the key ended.
	end    promptEnd     // Set before done closes.
	joined bool          // The call takes the outcome of a wait that another call opened.
	facts  []proto.Grant // Each prompt that the call met, in order.
	lastID string        // The id of the last prompt that the call met.
	answer string        // The audit answer of the last prompt, or "".
	cdp    []string      // The lists of the responses with prompt that the call saw. nil before one.
}

// promptEnd is the end of a wait: the response of a send, a failure from the
// event or from the daemon, or the held response with its download answer. link
// names the browser of err and of held, and nil gives no browser.
type promptEnd struct {
	reply    *Reply
	err      *proto.Error
	link     *link
	held     *proto.Envelope
	download string
}

// promptHookKey is the context key of the wait of a send.
type promptHookKey struct{}

// withPromptHook returns ctx with w, so the request of a send carries w in its
// pending entry (call.go, roundTrip).
func withPromptHook(ctx context.Context, w *promptKey) context.Context {
	return context.WithValue(ctx, promptHookKey{}, w)
}

// promptHook returns the wait on ctx, or nil.
func promptHook(ctx context.Context) *promptKey {
	w, _ := ctx.Value(promptHookKey{}).(*promptKey)
	return w
}

// sendWithPrompt sends a call and waits for the person when its response has a
// prompt. send makes one request with a new id, through route with the ctx that it
// gets, because that ctx carries the wait into the pending entry (promptHook). A
// later send of the key can run on d.ctx, after the call that made send ended. A call
// that is not a join always sends first, because the checks of the extension decide
// each answer (ruling R14). A join takes the open wait of its loop key and does not
// count for the loop breaker.
func (d *Daemon) sendWithPrompt(ctx context.Context, req *mcp.CallToolRequest, send func(context.Context) Reply) toolOutcome {
	rec := callFrom(ctx)
	c := &promptCall{done: make(chan struct{})}
	defer d.leave(c)
	key := loopKey(req.Params.Name, canonicalArgs(req.Params.Arguments))
	if !d.join(key, c) {
		w := &promptKey{key: key, send: send, sends: 1, calls: []*promptCall{c}}
		c.wait = w
		reply := send(withPromptHook(ctx, w))
		p, has := replyPrompt(reply.Envelope)
		if !has {
			rec.setPrompts(keptGrant(nil, "", reply.Envelope.Grant))
			return toolOutcome{Reply: reply}
		}
		if p == nil {
			return toolOutcome{Reply: badReply(reply)}
		}
	}
	ended := d.watch(ctx, c, req)
	d.mu.Lock()
	end, joined, facts, answer, cdp := c.end, c.joined, c.facts, c.answer, c.cdp
	d.mu.Unlock()
	if joined {
		rec.NoCount, rec.Joined = true, true
	}
	if !ended {
		rec.setPrompts(facts, answer)
		return failed(callCancelled())
	}
	if end.reply != nil {
		facts, answer = keptGrant(facts, answer, end.reply.Envelope.Grant)
	}
	rec.setPrompts(facts, answer)
	return d.promptOutcome(end, cdp)
}

// join adds c to the open wait of key, and reports whether there was one. With no
// send out, the join sends the request one more time (ruling R15): the extension
// answers with the same prompt id, so the join waits behind the other calls, or with a
// new prompt, or with an error, and that answer replaces a wait whose prompt is gone.
// A held wait sends nothing, because its action ran.
func (d *Daemon) join(key callKey, c *promptCall) bool {
	d.mu.Lock()
	w := d.promptKeys[key]
	if w == nil {
		d.mu.Unlock()
		return false
	}
	w.calls = append(w.calls, c)
	c.wait, c.joined = w, true
	if w.run != nil {
		c.facts, c.lastID = append(c.facts, w.facts), w.run.id
	}
	resend := !w.sending && w.held == nil
	if resend {
		w.sending = true
		d.detachLocked(w)
	}
	d.mu.Unlock()
	if resend {
		d.spawnSend(w)
	}
	return true
}

// spawnSend sends the request of w on a goroutine of the daemon. A response with
// prompt moves w in onResponse. Any other response ends w for each of its calls. If
// exit has started, nothing is sent, and each call ends at d.ctx. If each call of w
// left before the goroutine runs, nothing is sent and w ends, so a late allow runs
// nothing (spec 17.4, The wait, item 5).
func (d *Daemon) spawnSend(w *promptKey) {
	d.spawn(func() {
		d.mu.Lock()
		if len(w.calls) == 0 {
			w.sending = false
			d.dropKeyLocked(w)
			d.mu.Unlock()
			return
		}
		d.mu.Unlock()
		reply := w.send(withPromptHook(d.ctx, w))
		p, has := replyPrompt(reply.Envelope)
		if has && p != nil {
			return
		}
		if has {
			reply = badReply(reply)
		}
		d.mu.Lock()
		d.endKeyLocked(w, promptEnd{reply: &reply})
		d.mu.Unlock()
	})
}

// takePromptLocked starts or moves the wait w on the prompt of e, a response to a send
// of w that came on l. A prompt id that the daemon does not know opens a run. A key on
// another prompt moves to this one, because its old prompt is gone in the extension
// (ruling R15). A key with no live call ends here, so no run keeps it. A response with
// no prompt, or with a bad one, changes nothing: the sender ends w.
//
// One wait serves each loop key. The first send of a call can be out when another
// call of its key opens a wait, and the calls of that send then join that wait. A held
// response stays apart, because its action ran.
func (d *Daemon) takePromptLocked(l *link, e proto.Envelope, w *promptKey) {
	p, _ := replyPrompt(e)
	if p == nil {
		return
	}
	w.sending = false
	seen := w.calls // The calls that this response answers.
	if len(seen) == 0 {
		d.dropKeyLocked(w)
		return
	}
	if open := d.promptKeys[w.key]; open != nil && open != w && !*e.OK {
		for _, c := range seen {
			c.wait, c.joined = open, true
		}
		open.calls = append(open.calls, seen...)
		w.calls, w = nil, open
		if w.sending || w.held != nil { // The send that is out, or the held result, is the outcome.
			noteLocked(seen, seen, p, e)
			return
		}
	}
	d.detachLocked(w)
	run := d.prompts[p.ID]
	if run == nil {
		run = &promptRun{id: p.ID}
		d.prompts[p.ID] = run
	}
	run.keys = append(run.keys, w)
	w.run, w.link, w.facts = run, l, p.Grant
	if *e.OK {
		w.held = &e
	}
	if d.promptKeys[w.key] == nil {
		d.promptKeys[w.key] = w
	}
	noteLocked(w.calls, seen, p, e)
}

// noteLocked adds the prompt p to each of calls that did not meet it yet, and the list
// of the response e to each call of seen, the calls that e answers. A held response
// that ran on a grant has grant beside prompt, and that kept answer goes before p for
// each call of seen.
func noteLocked(calls, seen []*promptCall, p *proto.Prompt, e proto.Envelope) {
	for _, c := range calls {
		if c.lastID != p.ID && slices.Contains(seen, c) {
			c.facts, _ = keptGrant(c.facts, "", e.Grant)
		}
		if c.lastID != p.ID {
			c.facts, c.lastID, c.answer = append(c.facts, p.Grant), p.ID, ""
		}
		if slices.Contains(seen, c) {
			c.cdp = addCDP(c.cdp, e.CDP)
		}
	}
}

// onPromptResult takes the answer of the person for one prompt (spec 17.4, The
// answer), which came on l. With no run for the id it drops e with no log line: the
// calls ended, and the extension holds the grant or the kept decline. The daemon
// keeps no answer, so the next identical call goes to the extension. A wait belongs
// to the link that carried its response (ruling R15), so e answers only the keys of
// l: a prompt id of another browser does not answer them.
func (d *Daemon) onPromptResult(l *link, e proto.Envelope) {
	id, err := e.PromptID()
	if err != nil || id == "" {
		return
	}
	d.mu.Lock()
	run := d.prompts[id]
	if run == nil {
		d.mu.Unlock()
		return
	}
	var sends []*promptKey
	for _, w := range slices.Clone(run.keys) {
		if w.link != l {
			continue
		}
		d.detachLocked(w) // First, so the end of w does not change run.keys.
		if d.answerLocked(w, e) {
			sends = append(sends, w)
		}
	}
	d.mu.Unlock()
	for _, w := range sends {
		d.spawnSend(w)
	}
}

// answerLocked applies the answer e to w, and reports whether w sends its request
// again. A held result gets download allowed for an allow, and declined for each other
// answer (The answer, item 4). After an allow w sends one request, with the limit of
// maxPromptSends. Each other answer ends w with the error of the event, and an answer
// with no valid error breaks the contract. The audit answer is the choice of an allow,
// or once with no choice, and decline for a decline.
func (d *Daemon) answerLocked(w *promptKey, e proto.Envelope) bool {
	allow := e.Answer == proto.AnswerAllow
	var answer string
	switch {
	case allow && slices.Contains([]string{proto.ChoiceOnce, proto.ChoiceSession, proto.ChoiceAlways}, e.Choice):
		answer = e.Choice
	case allow:
		answer = proto.ChoiceOnce
	case e.Answer == proto.AnswerDecline:
		answer = proto.AnswerDecline
	}
	for _, c := range w.calls {
		c.answer = answer
	}
	switch {
	case w.held != nil:
		download := proto.AnswerDeclined
		if allow {
			download = proto.AnswerAllowed
		}
		d.endKeyLocked(w, promptEnd{held: w.held, link: w.link, download: download})
	case allow && w.sends < maxPromptSends:
		w.sends++
		w.sending = true
		return true
	case allow:
		d.endKeyLocked(w, promptEnd{err: new(badResponse()), link: w.link})
	default:
		why, ok := readFailure(e)
		if !ok {
			why = badResponse()
		}
		d.endKeyLocked(w, promptEnd{err: &why, link: w.link})
	}
	return false
}

// endPromptsLocked ends each wait whose last response with prompt came on l, a link
// that closes, with gone (ruling R15). A wait whose send is out ends with the
// response of that send. During exit the calls are cancelled, as route says for a
// link that exit closed.
func (d *Daemon) endPromptsLocked(l *link, gone proto.Error) {
	if d.ctx.Err() != nil {
		gone = callCancelled()
	}
	for _, run := range d.prompts {
		for _, w := range slices.Clone(run.keys) {
			if w.link == l {
				d.endKeyLocked(w, promptEnd{err: &gone})
			}
		}
	}
}

// endKeyLocked gives end to each call of w and ends w.
func (d *Daemon) endKeyLocked(w *promptKey, end promptEnd) {
	for _, c := range w.calls {
		c.end, c.wait = end, nil
		close(c.done)
	}
	w.calls, w.sending = nil, false
	d.dropKeyLocked(w)
}

// leave takes c out of its key, for a call that ends. A key with no live call and no
// send out ends, so the next identical call is no join and sends its own request.
func (d *Daemon) leave(c *promptCall) {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := c.wait
	if w == nil {
		return
	}
	c.wait = nil
	w.calls = slices.DeleteFunc(w.calls, func(x *promptCall) bool { return x == c })
	if len(w.calls) == 0 && !w.sending {
		d.dropKeyLocked(w)
	}
}

// dropKeyLocked takes w out of its run and out of the open waits.
func (d *Daemon) dropKeyLocked(w *promptKey) {
	d.detachLocked(w)
	if d.promptKeys[w.key] == w {
		delete(d.promptKeys, w.key)
	}
}

// detachLocked takes w off its run. A run with no key left ends, so a later answer
// for it is dropped.
func (d *Daemon) detachLocked(w *promptKey) {
	run := w.run
	if run == nil {
		return
	}
	w.run = nil
	run.keys = slices.DeleteFunc(run.keys, func(x *promptKey) bool { return x == w })
	if len(run.keys) == 0 && d.prompts[run.id] == run {
		delete(d.prompts, run.id)
	}
}

// watch waits for the end of the wait of c (spec 17.4, The wait). It reports false
// for a call that ended first: a cancel ends only this call, and the prompt stays.
func (d *Daemon) watch(ctx context.Context, c *promptCall, req *mcp.CallToolRequest) bool {
	return d.waitDone(ctx, req, c.done)
}

// waitDone waits until done closes, and reports false if ctx or d.ctx ends first. A
// client with a progress token gets a note each d.t.progressEvery, with one counter
// for the whole wait, which for a prompt spans each prompt of the call. A test learns
// through tokenRead that the call has its ticker or none, so it can start a second
// call after that point and not after a guess (issue 115).
func (d *Daemon) waitDone(ctx context.Context, req *mcp.CallToolRequest, done <-chan struct{}) bool {
	var tick <-chan time.Time
	token := req.Params.GetProgressToken()
	if token != nil {
		ticker := time.NewTicker(d.t.progressEvery)
		defer ticker.Stop()
		tick = ticker.C
	}
	notify(d.t.tokenRead)
	for n := 1.0; ; n++ {
		select {
		case <-done:
			return true
		case <-tick:
			// A lost note changes nothing, so the error needs no action.
			req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
				ProgressToken: token,
				Progress:      n,
				Message:       promptNote,
			})
		case <-ctx.Done():
			return false
		case <-d.ctx.Done():
			return false
		}
	}
}

// promptOutcome returns the outcome of a call whose wait ended with e. cdp is the
// list of the responses with prompt that the call saw, which goes before the list of
// the last response, so the end line names each command of the call.
func (d *Daemon) promptOutcome(e promptEnd, cdp []string) toolOutcome {
	switch {
	case e.held != nil:
		env := *e.held
		env.CDP = addCDP(cdp, nil)
		return toolOutcome{Reply: Reply{Envelope: env, Browser: d.browserOf(e.link)}, Result: heldResult(env, e.download)}
	case e.err != nil:
		r := refused("", *e.err)
		r.Envelope.CDP = cdp
		if e.link != nil {
			r.Browser = d.browserOf(e.link)
		}
		return toolOutcome{Reply: r}
	}
	r := *e.reply
	if cdp != nil {
		r.Envelope.CDP = append(slices.Clone(cdp), r.Envelope.CDP...)
	}
	return toolOutcome{Reply: r}
}

// heldResult returns the fields of the held success e with download set to answer
// (spec 17.4, The answer, item 4), for toolOutcome.Result. It returns nil if e has no
// result of the form of a success, and compose then refuses e as it would without
// the key.
func heldResult(e proto.Envelope, answer string) json.RawMessage {
	var inner struct {
		Result json.RawMessage `json:"result"`
	}
	var fields map[string]json.RawMessage
	if len(e.Result) > 0 && json.Unmarshal(e.Result, &inner) != nil {
		return nil
	}
	if len(inner.Result) > 0 && json.Unmarshal(inner.Result, &fields) != nil {
		return nil
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	fields["download"], _ = proto.EncodeValue(answer) // A string always encodes.
	out, _ := proto.EncodeValue(fields)               // These values always encode.
	return out
}

// replyPrompt returns the prompt of the response e, and has reports whether e has the
// key. A prompt that breaks the contract gives a nil p with has true: a response with
// ok false and prompt has no error, page, or grant, and one with ok true has the kind
// download (spec 17.4, Response with a prompt, items 1 to 3).
func replyPrompt(e proto.Envelope) (p *proto.Prompt, has bool) {
	if len(e.Prompt) == 0 {
		return nil, false
	}
	p, err := e.ResponsePrompt()
	switch {
	case err != nil, !p.Valid(), e.OK == nil:
		return nil, true
	case *e.OK && p.Kind != proto.PromptDownload:
		return nil, true
	case !*e.OK && (e.Error != nil || e.Page != nil || e.Grant != nil):
		return nil, true
	}
	return p, true
}

// addCDP returns list with more at its end. A response from the extension has a
// known list, so the result is never nil.
func addCDP(list, more []string) []string {
	if list == nil {
		list = []string{}
	}
	return append(list, more...)
}

// badReply returns r with its response replaced by the refusal of a bad response. The
// list of the response stays for the end line.
func badReply(r Reply) Reply {
	e := proto.NewResponseError(r.Envelope.ID, badResponse())
	e.CDP = r.Envelope.CDP
	return Reply{Envelope: e, Browser: r.Browser}
}

// keptGrant adds the grant of the response that ended a call to the prompts of the
// call, as a kept answer (ruling R14). A call that met no prompt ran on a grant, or got
// a kept decline. A grant of another prompt key than each prompt of the call is a kept
// answer of a later phase, such as the frame site after the top site. A grant of a
// prompt that the call met is the grant of that prompt, so it changes nothing, but for
// the last prompt with no answer seen: an answer that came while a send of the key was
// out reached the call through the grant, so the answer is kept.
func keptGrant(facts []proto.Grant, answer string, g *proto.Grant) ([]proto.Grant, string) {
	switch {
	case g == nil || !g.Valid():
		return facts, answer
	case len(facts) > 0 && sameGrant(facts[len(facts)-1], *g) && answer == "":
		return facts, answerKept
	case slices.ContainsFunc(facts, func(f proto.Grant) bool { return sameGrant(f, *g) }):
		return facts, answer
	}
	return append(facts, *g), answerKept
}

// sameGrant reports whether a and b have one prompt key: the kind with the site
// (spec 17.4, Stop, exit, and several prompts, item 3).
func sameGrant(a, b proto.Grant) bool { return a.Kind == b.Kind && a.Site == b.Site }

// setPrompts writes the prompt keys of the end line: the rules of each prompt in
// order, and the source, the site, and the answer of the last one (D77). A call that
// met no prompt and got no grant has none.
func (r *callRecord) setPrompts(facts []proto.Grant, answer string) {
	if len(facts) == 0 {
		return
	}
	for _, f := range facts {
		r.Rules = append(r.Rules, f.Rules...)
	}
	last := facts[len(facts)-1]
	r.Source, r.Site, r.Answer = last.Source, last.Site, answer
}
