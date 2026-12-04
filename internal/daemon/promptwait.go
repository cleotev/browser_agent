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
// The calls of one loop key on one link share one wait, a promptKey: the call that
// opened it, each join, and each call whose own response came with the prompt of the
// key on that link (spec 17.4, The wait, item 7). A promptRun is one prompt of one
// link with the keys that wait on it, because a call with other arguments can meet the
// same prompt, and a wait belongs to the link that carried its response (ruling R15).
// The first send of a call is its own. Each later send of a key, after an allow and
// for a join, runs on a goroutine of the daemon with the send of the key, so a
// cancelled call cannot drop a send that another call of the key waits for. It goes
// to the link of the first send, the pin of the key (rule R1). A send starts only
// when the key has a live call, and one send of a key is out at a time (ruling R15).
// When the last call of the key leaves, the send that is out stops, and the extension
// gets the control cancel for it (spec 17.5, Cancel of a call).
// The daemon keeps no answer (ruling R14): the grants and the kept declines live in
// the extension.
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

// runKey names one prompt: the link that carried its response, and its id. So a
// prompt_result answers only the waits of the link that it came on, and the same id
// from another browser answers none of them.
type runKey struct {
	l  *link
	id string
}

// promptRun is one prompt that calls of this daemon wait on.
type promptRun struct {
	key   runKey
	grant proto.Grant // The prompt without its id, for the audit keys of a join.
	keys  []*promptKey
}

// promptKey is the wait of one loop key on one link, its pin.
type promptKey struct {
	key  callKey
	send func(context.Context) Reply // Of the call that made the key. Each call of the key makes the same request.

	pin     *link                   // The link of the first send, or of an earlier step of the call. Each later send goes to it.
	calls   []*promptCall           // The live calls of the key, in the order of their arrival.
	run     *promptRun              // nil before the first prompt, and while a send after an allow is out.
	held    *proto.Envelope         // A response with ok true and prompt: its action ran, and its result waits for the answer.
	sending bool                    // A send is out. Its response decides, so the key sends no other.
	sends   int                     // The first send and each send after an allow.
	stop    context.CancelCauseFunc // Ends the send that is out. A stale stop of an earlier send is a no-op.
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
// names the browser of err and of held: the link of the wait.
type promptEnd struct {
	reply    *Reply
	err      *proto.Error
	link     *link
	held     *proto.Envelope
	download string
}

// promptHookKey is the context key of the sendHook of a send.
type promptHookKey struct{}

// sendHook is what a send of a wait carries on its ctx: the wait, which the request
// carries in its pending entry (call.go, roundTrip), and pin, the pin of the wait
// before the send, which the send goes to with no browser choice (pick). pin is nil
// for the first send of a call. It is a copy, so route can tell a later send from a
// first send after roundTrip pinned the wait.
type sendHook struct {
	wait *promptKey
	pin  *link
}

// withPromptHook returns ctx with w and its pin as it is now, so call it under
// Daemon.mu or before another goroutine has w.
func withPromptHook(ctx context.Context, w *promptKey) context.Context {
	return context.WithValue(ctx, promptHookKey{}, sendHook{wait: w, pin: w.pin})
}

// promptHook returns the wait on ctx, or nil.
func promptHook(ctx context.Context) *promptKey {
	h, _ := ctx.Value(promptHookKey{}).(sendHook)
	return h.wait
}

// pinOf returns the link that the send on ctx goes to, or nil for a send that the
// browser choice routes (spec 17.4, The wait, item 7).
func pinOf(ctx context.Context) *link {
	h, _ := ctx.Value(promptHookKey{}).(sendHook)
	return h.pin
}

// sendWithPrompt sends a call and waits for the person when its response has a
// prompt. send makes one request with a new id, through route with the ctx that it
// gets, because that ctx carries the wait into the pending entry (promptHook) and the
// pin of a later send into the link finder (pinOf). A later send of the key can run
// on d.ctx, after the call that made send ended. A call that is not a join always
// sends first, because the checks of the extension decide each answer (ruling R14). A
// join takes an open wait of its loop key (join) and does not count for the loop
// breaker.
//
// The link of the first send of a call is its pin (rule R1; spec 17.4, The wait,
// item 7). roundTrip sets it on the wait before the request leaves. Each later send
// of the wait, after an allow and for a join, goes to that link with no browser
// choice, or fails with no_browser that names its browser. No other browser gets it.
func (d *Daemon) sendWithPrompt(ctx context.Context, req *mcp.CallToolRequest, send func(context.Context) Reply) toolOutcome {
	return d.sendStep(ctx, req, req.Params.Name, send)
}

// sendStep is sendWithPrompt for one step of a call, named step in its loop key (see
// promptKeyOf). A handler that makes two requests in one call, as type_secret does,
// gives each step its own name, so a join of one step cannot take the send of the
// other. The prompts that the call met in an earlier step stay on the record, so a
// grant of that step on a later response is the same prompt and no kept answer, and
// the end line has each prompt once. The pin of an earlier step stays on the record
// too, so each send of a later step goes to the link of the first send of the call.
func (d *Daemon) sendStep(ctx context.Context, req *mcp.CallToolRequest, step string, send func(context.Context) Reply) toolOutcome {
	rec := callFrom(ctx)
	c := &promptCall{done: make(chan struct{}), facts: slices.Clone(rec.prompts), answer: rec.Answer}
	defer func() { d.leave(c, context.Cause(ctx)) }()
	key := promptKeyOf(rec, req, step)
	w := d.join(key, c, rec.pin)
	if w == nil {
		w = &promptKey{key: key, send: send, sends: 1, calls: []*promptCall{c}, pin: rec.pin}
		c.wait = w
		reply, waits := checkedReply(send(withPromptHook(ctx, w)))
		if !waits {
			rec.pin = w.pin // No other goroutine has w: it opened no wait.
			rec.setPrompts(keptGrant(rec.prompts, rec.Answer, reply.Envelope.Grant))
			return toolOutcome{Reply: reply}
		}
	}
	// A cancel ends only this call, and the prompt stays (The wait, item 5).
	ended := d.waitDone(ctx, req, c.done)
	d.mu.Lock()
	end, joined, facts, answer, cdp := c.end, c.joined, c.facts, c.answer, c.cdp
	rec.pin = w.pin
	d.mu.Unlock()
	if joined {
		rec.NoCount, rec.Joined = true, true
	}
	if ended && end.reply != nil {
		facts, answer = keptGrant(facts, answer, end.reply.Envelope.Grant)
	}
	rec.setPrompts(facts, answer)
	if !ended {
		return failed(callCancelled())
	}
	return d.promptOutcome(end, cdp)
}

// promptKeyOf returns the loop key of step of req, which a join matches. For the
// step that has the name of the tool it is the key of the loop breaker, from the
// canonical arguments on the record, so a join is the call that the loop breaker
// skips. A handler run with no record gets its key from req.
func promptKeyOf(rec *callRecord, req *mcp.CallToolRequest, step string) callKey {
	args := rec.Args
	if args == nil {
		args = canonicalArgs(req.Params.Arguments)
	}
	return loopKey(step, args)
}

// join adds c to the open wait of key, and returns it, or nil if there is none. A
// call with the pin of an earlier step joins only the wait on that link, so it never
// takes the outcome of another browser. A call with no pin joins the oldest wait of
// key and takes its pin (spec 17.4, The wait, item 7). With no send out, the join
// sends the request one more time (ruling R15), to the pin of the wait: the extension
// answers with the same prompt id, so the join waits behind the other calls, or with a
// new prompt, or with an error, and that answer replaces a wait whose prompt is gone.
// The key stays on its prompt during that send, so an answer that comes first still
// reaches it (answerLocked). A held wait sends nothing, because its action ran.
func (d *Daemon) join(key callKey, c *promptCall, pin *link) *promptKey {
	d.mu.Lock()
	w := d.openWaitLocked(key, pin)
	if w == nil {
		d.mu.Unlock()
		return nil
	}
	w.calls = append(w.calls, c)
	c.wait, c.joined = w, true
	if w.run != nil {
		c.meet(w.run.grant, w.run.key.id)
	}
	resend := !w.sending && w.held == nil
	w.sending = w.sending || resend
	d.mu.Unlock()
	if resend {
		d.spawnSend(w)
	}
	return w
}

// openWaitLocked returns the open wait of key on the link pin, or the oldest open wait
// of key for a nil pin, or nil.
func (d *Daemon) openWaitLocked(key callKey, pin *link) *promptKey {
	for _, w := range d.promptKeys[key] {
		if pin == nil || w.pin == pin {
			return w
		}
	}
	return nil
}

// setOpenLocked makes open the open waits of key, and drops key with none.
func (d *Daemon) setOpenLocked(key callKey, open []*promptKey) {
	if len(open) == 0 {
		delete(d.promptKeys, key)
	} else {
		d.promptKeys[key] = open
	}
}

// spawnSend sends the request of w on a goroutine of the daemon, to the pin of w. A
// response with prompt moves w in onResponse. Any other response ends w for each of
// its calls. If exit has started, nothing is sent, and each call ends at d.ctx. If
// each call of w left before the goroutine runs, nothing is sent and w ends, so a late
// allow runs nothing (spec 17.4, The wait, item 5). The send runs on a ctx of its own
// under d.ctx, which leave cancels with the cause of the end of the last call of w, so
// the extension gets the control cancel for a cancel of the client and none at the end
// of stdin (spec 17.5, Cancel of a call, items 1 and 3).
func (d *Daemon) spawnSend(w *promptKey) {
	d.spawn(func() {
		d.mu.Lock()
		if len(w.calls) == 0 {
			w.sending = false
			d.dropKeyLocked(w)
			d.mu.Unlock()
			return
		}
		ctx, stop := context.WithCancelCause(withPromptHook(d.ctx, w))
		defer stop(nil)
		w.stop = stop // Not cleared after the send: the next send can set its own first.
		d.mu.Unlock()
		if reply, waits := checkedReply(w.send(ctx)); !waits {
			d.mu.Lock()
			d.endKeyLocked(w, promptEnd{reply: &reply})
			d.mu.Unlock()
		}
	})
}

// takePromptLocked starts or moves the wait w on the prompt of e, a response to a send
// of w that came on l. A prompt id that the daemon does not know opens a run. A key on
// another prompt moves to this one, because its old prompt is gone in the extension
// (ruling R15). A key with no live call ends here, so no run keeps it. A response with
// no prompt, or with a bad one, changes nothing: the sender ends w.
//
// One wait serves each loop key on each link. The first send of a call can be out when
// another call of its key opens a wait on l, and the calls of that send then join that
// wait. A wait of the key on another link stays apart, because the pin of these calls
// is l (rule R1), and so does a held response, because its action ran. The first wait
// of the key on l is the open wait of the key on l, which a join and a later response
// on l take, so the key sends one request at a time on each link.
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
	open := d.openWaitLocked(w.key, l)
	if open != nil && open != w && !*e.OK {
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
	key := runKey{l, p.ID}
	run := d.prompts[key]
	if run == nil {
		run = &promptRun{key: key, grant: p.Grant}
		d.prompts[key] = run
	}
	run.keys = append(run.keys, w)
	w.run = run
	if *e.OK {
		w.held = &e
	}
	if open == nil {
		d.promptKeys[w.key] = append(d.promptKeys[w.key], w)
	}
	noteLocked(w.calls, seen, p, e)
}

// noteLocked adds the prompt p to each of calls that did not meet it yet, and the list
// of the response e to each call of seen, the calls that e answers. A held response
// that ran on a grant has grant beside prompt, and that kept answer goes before p for
// each call of seen.
func noteLocked(calls, seen []*promptCall, p *proto.Prompt, e proto.Envelope) {
	for _, c := range calls {
		answered := slices.Contains(seen, c)
		if c.lastID != p.ID {
			if answered {
				c.facts, _ = keptGrant(c.facts, "", e.Grant)
			}
			c.meet(p.Grant, p.ID)
		}
		if answered {
			c.cdp = addCDP(c.cdp, e.CDP)
		}
	}
}

// onPromptResult takes the answer of the person for one prompt (spec 17.4, The
// answer), which came on l. With no run for the id on l it drops e with no log line:
// the calls ended, and the extension holds the grant or the kept decline. The daemon
// keeps no answer, so the next identical call goes to the extension.
func (d *Daemon) onPromptResult(l *link, e proto.Envelope) {
	id, err := e.PromptID()
	if err != nil || id == "" {
		return
	}
	d.mu.Lock()
	run := d.prompts[runKey{l, id}]
	if run == nil {
		d.mu.Unlock()
		return
	}
	var sends []*promptKey
	for _, w := range slices.Clone(run.keys) {
		d.detachLocked(w) // First, so the end of w does not change run.keys.
		if d.answerLocked(w, l, e) {
			sends = append(sends, w)
		}
	}
	d.mu.Unlock()
	for _, w := range sends {
		d.spawnSend(w)
	}
}

// answerLocked applies the answer e, which came on l, to w, and reports whether w
// sends its request again. A held result gets download allowed for an allow, and
// declined for each other answer (The answer, item 4). After an allow w sends one
// request, with the limit of maxPromptSends, but the send of a join that is out is
// that request: it reaches the extension after the answer. Each other answer ends w
// with the error of the event, and an answer with no valid error breaks the contract.
// The audit answer is the choice of an allow, or once with no choice, and decline for
// a decline.
func (d *Daemon) answerLocked(w *promptKey, l *link, e proto.Envelope) bool {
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
		d.endKeyLocked(w, promptEnd{held: w.held, link: l, download: download})
	case allow && w.sending: // The send of a join is out, and the extension takes it after this answer.
	case allow && w.sends < maxPromptSends:
		w.sends++
		w.sending = true
		return true
	default:
		why, ok := readFailure(e)
		if allow || !ok {
			why = badResponse()
		}
		d.endKeyLocked(w, promptEnd{err: &why, link: l})
	}
	return false
}

// endPromptsLocked ends each wait on a prompt of l, a link that closes, with gone
// (ruling R15), which names the browser of l: it is the pin of each such wait (spec
// 17.4, The wait, item 7). A wait whose send after an allow is out ends with the
// response of that send, and it is open to no new call from now on. No wait of l
// opens after this, because only the read loop of l opens one. During exit the calls
// are cancelled, as route says for a link that exit closed.
func (d *Daemon) endPromptsLocked(l *link, gone proto.Error) {
	if d.ctx.Err() != nil {
		gone = callCancelled()
	}
	for key, run := range d.prompts {
		if key.l == l {
			for _, w := range slices.Clone(run.keys) {
				d.endKeyLocked(w, promptEnd{err: &gone, link: l})
			}
		}
	}
	for key, open := range d.promptKeys {
		d.setOpenLocked(key, slices.DeleteFunc(open, func(w *promptKey) bool { return w.pin == l }))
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

// leave takes c out of its key, for a call that ends. A key with no live call ends,
// so the next identical call is no join and sends its own request. A send of the key
// that is out stops with cause, the cause of the end of the ctx of c (nil while it
// lives), and its roundTrip sends the control cancel only for context.Canceled, a
// cancel of the client, so the end of stdin (io.EOF) sends none (spec 17.5, Cancel of
// a call). A key with a live call keeps its send.
func (d *Daemon) leave(c *promptCall, cause error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := c.wait
	if w == nil {
		return
	}
	c.wait = nil
	w.calls = slices.DeleteFunc(w.calls, func(x *promptCall) bool { return x == c })
	if len(w.calls) > 0 {
		return
	}
	if w.sending && w.stop != nil {
		w.stop(cause) // A send that has not set its stop yet sees no call and sends nothing.
	}
	d.dropKeyLocked(w) // No new call joins a send that stops.
}

// dropKeyLocked takes w out of its run and out of the open waits.
func (d *Daemon) dropKeyLocked(w *promptKey) {
	d.detachLocked(w)
	d.setOpenLocked(w.key, slices.DeleteFunc(d.promptKeys[w.key], func(x *promptKey) bool { return x == w }))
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
	if len(run.keys) == 0 && d.prompts[run.key] == run {
		delete(d.prompts, run.key)
	}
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
// the last response, so the end line names each command of the call. A call that saw
// a list keeps one, also an empty one, because its lists are known (addCDP).
func (d *Daemon) promptOutcome(e promptEnd, cdp []string) toolOutcome {
	switch {
	case e.held != nil:
		env := *e.held
		env.CDP = addCDP(cdp, nil)
		return toolOutcome{Reply: Reply{Envelope: env, Browser: d.browserOf(e.link)}, Result: heldResult(env, e.download)}
	case e.err != nil:
		r := refused("", *e.err)
		r.Envelope.CDP = cdp
		r.Browser = d.browserOf(e.link)
		return toolOutcome{Reply: r}
	}
	r := *e.reply
	if cdp != nil {
		r.Envelope.CDP = addCDP(cdp, r.Envelope.CDP)
	}
	return toolOutcome{Reply: r}
}

// heldResult returns the fields of the held success e with download set to answer
// (spec 17.4, The answer, item 4), for toolOutcome.Result. It returns nil if e has no
// result of the form of a success, and compose then refuses e as it would without
// the key.
func heldResult(e proto.Envelope, answer string) json.RawMessage {
	var inner innerResult
	if len(e.Result) > 0 && json.Unmarshal(e.Result, &inner) != nil {
		return nil
	}
	fields, ok := cleanResult(inner.Result)
	if !ok {
		return nil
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

// checkedReply returns the response of a send, and reports whether it starts a wait:
// it has a prompt that onResponse took. A prompt that breaks the contract gives the
// refusal of a bad response.
func checkedReply(r Reply) (Reply, bool) {
	p, has := replyPrompt(r.Envelope)
	if has && p == nil {
		return badReply(r), false
	}
	return r, has
}

// badReply returns r with its response replaced by the refusal of a bad response.
func badReply(r Reply) Reply { return errorReply(r, badResponse()) }

// errorReply returns r with its response replaced by the refusal e. The browser and
// the list of the response stay, for the failure header and the end line.
func errorReply(r Reply, e proto.Error) Reply {
	env := proto.NewResponseError(r.Envelope.ID, e)
	env.CDP = r.Envelope.CDP
	return Reply{Envelope: env, Browser: r.Browser}
}

// keptGrant adds the grant of the response that ended a call to the prompts of the
// call, as a kept answer (ruling R14). A call that met no prompt ran on a grant, or got
// a kept decline. A grant of another prompt key than each prompt of the call is a kept
// answer of a later phase, such as the frame site after the top site. A grant of a
// prompt that the call met is the grant of that prompt, so it changes nothing.
func keptGrant(facts []proto.Grant, answer string, g *proto.Grant) ([]proto.Grant, string) {
	if g == nil || !g.Valid() || slices.ContainsFunc(facts, func(f proto.Grant) bool { return sameGrant(f, *g) }) {
		return facts, answer
	}
	return append(facts, *g), answerKept
}

// sameGrant reports whether a and b have one prompt key: the kind with the site
// (spec 17.4, Stop, exit, and several prompts, item 3).
func sameGrant(a, b proto.Grant) bool { return a.Kind == b.Kind && a.Site == b.Site }

// meet adds the prompt g with this id to the prompts of c. The answer of c is the
// answer of its last prompt, so it starts again (an answer of an earlier step of the
// call does not hold for g).
func (c *promptCall) meet(g proto.Grant, id string) {
	c.facts, c.lastID, c.answer = append(c.facts, g), id, ""
}

// setPrompts writes the prompt keys of the end line (D77): facts, each prompt that the
// call met, starting with the prompts of each earlier step of the call (sendStep),
// and answer, the answer of the last one. A call that met no prompt and got no grant
// has none.
func (r *callRecord) setPrompts(facts []proto.Grant, answer string) {
	if len(facts) > 0 {
		r.prompts, r.Answer = facts, answer
	}
}
