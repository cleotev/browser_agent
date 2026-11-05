package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
)

var startChrome = launch.Start // replaced in tests

func init() { toolOverrides["browser_launch"] = (*Daemon).browserLaunch }

// launchTarget is the profile that one call starts. want is the argument or the
// choice, and "" means the call found the directory by itself. Only a want sets the
// choice of the daemon.
type launchTarget struct{ dir, label, want string }

// bindRun is one open bind. A goroutine of the daemon owns it, and each call only
// watches it, so a cancelled call keeps the prompt, the record, and the choice. A
// run stays in Daemon.runs until its work is done, so a repeat call joins it and
// sees no gap. SetChoice clears want, so a late confirm cannot undo a newer choice.
type bindRun struct {
	id, dir, label string
	want           string // Guarded by Daemon.mu.
	done           chan struct{}
	err            *proto.Error // Set before done closes. nil means confirmed.
}

// launchEnd is the end of the part of a call that holds the gate: an outcome, or a
// run to wait on. started is the value for the result of that run.
type launchEnd struct {
	outcome *toolOutcome
	run     *bindRun
	started bool
}

// ended returns the launchEnd of an outcome.
func ended(o toolOutcome) launchEnd { return launchEnd{outcome: &o} }

// browserLaunch starts Chrome with one profile and binds that profile to one
// browser (spec 7.6, 7.7, and 17.1).
func (d *Daemon) browserLaunch(ctx context.Context, args checkedArgs, req *mcp.CallToolRequest) toolOutcome {
	var in struct {
		Profile string `json:"profile"`
	}
	if err := json.Unmarshal(args.Raw, &in); err != nil {
		return failed(badArgs(err))
	}
	end := d.prepareLaunch(ctx, in.Profile)
	if end.outcome != nil {
		return *end.outcome
	}
	return d.waitRun(ctx, end, req)
}

// prepareLaunch runs one launch up to the wait for the user. It holds the gate, so
// concurrent calls run one binary. A second call waits, then reads the table from
// the start, and it finds the browser or the run of the first. A call with a
// mismatch refuses before the gate. The second settle gives a fresh table.
func (d *Daemon) prepareLaunch(ctx context.Context, want string) launchEnd {
	if _, refusal := d.settled(ctx); refusal != nil {
		return ended(failed(*refusal))
	}
	if refusal := d.takeGate(ctx); refusal != nil {
		return ended(failed(*refusal))
	}
	defer func() { <-d.launchGate }()
	v, refusal := d.settled(ctx)
	if refusal != nil {
		return ended(failed(*refusal))
	}

	want = cmp.Or(want, v.choice)
	if want == "" {
		if run := d.joinOnly(ctx); run != nil {
			return launchEnd{run: run}
		}
	}
	target, outcome := d.chooseTarget(ctx, v, want)
	if outcome != nil {
		return ended(*outcome)
	}
	if outcome := d.chosenEnd(ctx, v, target, false); outcome != nil {
		return ended(*outcome)
	}
	if run := d.joinDir(ctx, target); run != nil {
		return launchEnd{run: run}
	}
	if d.declinedFor(v, target.dir) {
		return ended(failed(bindDeclined()))
	}

	known := make(map[string]bool)
	for _, c := range d.view().connected {
		known[c.id] = true
	}
	proc, err := startChrome(paths.ChromePath(), target.dir)
	if err != nil {
		d.logf("start Chrome: %v", err)
		return ended(failed(startFailed()))
	}
	return d.launchWindow(ctx, target, known, proc)
}

// settled returns the table after settle. A mismatch on any link is the refusal.
func (d *Daemon) settled(ctx context.Context) (view, *proto.Error) {
	v, refusal := d.settle(ctx)
	if refusal == nil {
		refusal = v.mismatch
	}
	return v, refusal
}

// takeGate waits for the launch gate. Only the end of the wait can refuse.
func (d *Daemon) takeGate(ctx context.Context) *proto.Error {
	select {
	case d.launchGate <- struct{}{}:
		return nil
	case <-ctx.Done():
	case <-d.ctx.Done():
	}
	return new(callCancelled())
}

// chooseTarget returns the profile of a call, or the end of the call. want is the
// same for the argument, the flag, and the config key. With no want, the order is
// the count of connected browsers, the pairing records, then last_used.
func (d *Daemon) chooseTarget(ctx context.Context, v view, want string) (launchTarget, *toolOutcome) {
	if want != "" {
		return d.wantedTarget(want)
	}
	if len(v.connected) >= 2 {
		_, refusal := decide(v, d.byDirectory, d.byBrowserID, d.refusals())
		return launchTarget{}, new(failed(*refusal))
	}
	if len(v.connected) == 1 {
		if _, ok := d.byBrowserID(v.connected[0].id); ok {
			if _, refusal := decide(v, d.byDirectory, d.byBrowserID, d.refusals()); refusal != nil {
				return launchTarget{}, new(failed(*refusal))
			}
			return launchTarget{}, new(d.statusOf(ctx, v.connected[0].id, false))
		}
	}
	records := d.records()
	if len(records) > 1 {
		e := d.refusals().ambiguousAs("more than one profile paired", records, 0)
		return launchTarget{}, new(failed(e))
	}
	if len(records) == 1 {
		return launchTarget{dir: records[0].ProfileDirectory, label: records[0].Label}, nil
	}
	p, err := launch.ReadProfiles()
	if err != nil {
		return launchTarget{}, new(failed(localStateFailed()))
	}
	dir, ok := p.LastUsed()
	if !ok {
		return launchTarget{}, new(failed(localStateFailed()))
	}
	return launchTarget{dir: dir, label: p.Label(dir)}, nil
}

// wantedTarget resolves want against Chrome's profile data. Data that does not
// parse must not block a known directory, so want then goes to Chrome as it is.
func (d *Daemon) wantedTarget(want string) (launchTarget, *toolOutcome) {
	p, err := launch.ReadProfiles()
	if err != nil {
		return launchTarget{dir: want, label: want, want: want}, nil
	}
	dir, ok := p.Resolve(want)
	if !ok {
		return launchTarget{}, new(failed(unknownProfile(p.Directories())))
	}
	return launchTarget{dir: dir, label: p.Label(dir), want: want}, nil
}

// records returns all pairing records. A read failure counts as none, with the
// warning of pairingResult.
func (d *Daemon) records() []pairing.Record {
	list, err := d.store.Read()
	if err != nil {
		d.pairingResult(pairing.Record{}, false, err)
		return nil
	}
	return list
}

// chosenEnd ends a call whose directory has a record and a connected browser. Only
// here and at a confirm does the choice change, so a choice always has a record.
// It returns nil if the call goes on. An asleep link would hold the status for the
// whole request wait, so it refuses at once, as decide does.
func (d *Daemon) chosenEnd(ctx context.Context, v view, t launchTarget, started bool) *toolOutcome {
	r, ok := d.byDirectory(t.dir)
	if !ok {
		return nil
	}
	i := slices.IndexFunc(v.connected, func(c candidate) bool { return c.id == r.BrowserID })
	if i < 0 {
		return nil
	}
	if v.connected[i].asleep {
		return new(failed(asleep()))
	}
	if t.want != "" {
		d.SetChoice(t.dir)
	}
	return new(d.statusOf(ctx, r.BrowserID, started))
}

// joinDir returns the open run of the directory, and marks the call as a join. The
// record of that run is for this directory, so a want also applies to it.
func (d *Daemon) joinDir(ctx context.Context, t launchTarget) *bindRun {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, run := range d.runs {
		if run.dir == t.dir {
			if t.want != "" {
				run.want = t.want
			}
			callFrom(ctx).NoCount = true
			return run
		}
	}
	return nil
}

// joinOnly returns the one open run of this daemon, and marks the call as a join. A
// call with no want names no directory, so its repeat must join here: the browser of
// the run can be the second connected one, and that count would refuse the call. With
// two open runs the call cannot tell them apart, so it joins neither.
func (d *Daemon) joinOnly(ctx context.Context) *bindRun {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.runs) != 1 {
		return nil
	}
	callFrom(ctx).NoCount = true
	for _, run := range d.runs {
		return run
	}
	return nil
}

// declinedFor reports whether a connected browser was declined for dir.
func (d *Daemon) declinedFor(v view, dir string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(v.connected, func(c candidate) bool { return d.declined[c.id] == dir })
}

// launchWindow waits for the browser of a call that ran Chrome. A browser with the
// record of the directory ends the wait at once. An unpaired browser does not: a
// prompt cannot be taken back when a second one comes, so the offer comes at the
// end of the window (spec 7.7.3). started is read at the first new browser, because
// the hand-off of a running Chrome exits at once. Each table change reads the
// pairing file, outside the lock.
func (d *Daemon) launchWindow(ctx context.Context, t launchTarget, known map[string]bool, proc *launch.Process) launchEnd {
	timer := time.NewTimer(d.t.launchWait)
	defer timer.Stop()
	seen, started, over := false, false, false
	for {
		v := d.view()
		if v.mismatch != nil {
			return ended(failed(*v.mismatch))
		}
		if !seen && d.newBrowser(v, known, t.dir) {
			seen, started = true, proc.Running()
		}
		if outcome := d.chosenEnd(ctx, v, t, started); outcome != nil {
			return ended(*outcome)
		}
		if over {
			return d.offerAfterWindow(ctx, v, t, known, started)
		}
		select {
		case <-v.changed:
		case <-timer.C:
			over = true
		case <-ctx.Done():
			return ended(failed(callCancelled()))
		case <-d.ctx.Done():
			return ended(failed(callCancelled()))
		}
	}
}

// newBrowser reports whether v has a browser that is not in known and is not paired
// to another directory.
func (d *Daemon) newBrowser(v view, known map[string]bool, dir string) bool {
	return slices.ContainsFunc(v.connected, func(c candidate) bool {
		if known[c.id] {
			return false
		}
		r, ok := d.byBrowserID(c.id)
		return !ok || r.ProfileDirectory == dir
	})
}

// offerAfterWindow picks the browser to offer. New unpaired browsers come first,
// because the old ones are other profiles. With none, an open profile sent no
// hello, so the old unpaired browsers count (spec Bind item 9).
func (d *Daemon) offerAfterWindow(ctx context.Context, v view, t launchTarget, known map[string]bool, started bool) launchEnd {
	var paired []pairing.Record
	var fresh, unpaired []candidate
	for _, c := range v.connected {
		if r, ok := d.byBrowserID(c.id); ok {
			paired = append(paired, r)
			continue
		}
		unpaired = append(unpaired, c)
		if !known[c.id] {
			fresh = append(fresh, c)
		}
	}
	candidates := unpaired
	if len(fresh) > 0 {
		candidates = fresh
	}
	switch len(candidates) {
	case 0:
		return ended(failed(extensionMissing()))
	case 1:
		if candidates[0].asleep { // A prompt would wait out the request limit, as in decide.
			return ended(failed(asleep()))
		}
		return d.offer(ctx, t, candidates[0].id, started)
	default:
		return ended(failed(d.refusals().ambiguous(paired, len(candidates))))
	}
}

// offer starts a run for id, or joins the open run of id, which can have another
// directory. Only one run exists for each id. A run that spawn does not start
// leaves its callers on d.ctx, which ends at once during exit.
func (d *Daemon) offer(ctx context.Context, t launchTarget, id string, started bool) launchEnd {
	d.mu.Lock()
	_, declined := d.declined[id]
	run := d.runs[id]
	open := run != nil
	if !declined && !open {
		run = &bindRun{id: id, dir: t.dir, label: t.label, want: t.want, done: make(chan struct{})}
		d.runs[id] = run
	}
	d.mu.Unlock()
	switch {
	case declined:
		return ended(failed(bindDeclined()))
	case open:
		callFrom(ctx).NoCount = true
		return launchEnd{run: run}
	}
	d.spawn(func() { d.runBind(run) })
	return launchEnd{run: run, started: started}
}

// runBind owns one bind. The waiter comes before the prompt, so no answer can beat
// it. d.ctx carries the prompt, so a cancelled call cannot drop it. A refused
// prompt must end the waiter, or later calls join a wait that nothing ends. The
// prompt handler returns when the prompt shows, and the answer is a bind_result.
// The waiter also ends at exit, so an answer that came first keeps its record.
func (d *Daemon) runBind(run *bindRun) {
	w := d.AwaitBind(run.id)
	reply := d.ControlTo(d.ctx, run.id, proto.ControlBindPrompt, proto.BindPromptArgs{
		BrowserID:        run.id,
		Label:            run.label,
		ProfileDirectory: run.dir,
		ClientName:       d.cfg.Identity.Name(),
		ClientPath:       d.cfg.Identity.Path(),
	})
	if e := reply.Envelope.Error; e != nil {
		d.finishBind(run.id, BindResult{Err: e})
	}
	<-w.Done()
	r := w.Result()

	confirmed := r.Err == nil && r.Answer == proto.AnswerConfirmed
	switch {
	case r.Err != nil:
		run.err = r.Err
	case confirmed:
		run.err = d.writeBind(run)
	default: // No record is the safe side of an unknown answer.
		run.err = new(bindDeclined())
	}

	d.mu.Lock()
	delete(d.runs, run.id)
	if r.Err == nil && !confirmed {
		d.declined[run.id] = run.dir
	}
	if confirmed && run.err == nil && run.want != "" {
		d.choice = run.dir
		d.broadcastLocked()
	}
	d.mu.Unlock()
	close(run.done)
}

// writeBind writes the record of a confirm. The repeat hello comes after the write,
// because it reads the record.
func (d *Daemon) writeBind(run *bindRun) *proto.Error {
	err := d.store.Upsert(d.ctx, pairing.Record{BrowserID: run.id, Label: run.label, ProfileDirectory: run.dir})
	if err != nil {
		d.logf("pairing file: %v", err)
		return new(pairingWriteFailed())
	}
	d.SendHello()
	return nil
}

// waitRun watches run until it ends. A cancelled call stops only its own wait, and
// the run goes on. Progress goes out only if the client sent a token.
func (d *Daemon) waitRun(ctx context.Context, end launchEnd, req *mcp.CallToolRequest) toolOutcome {
	run := end.run
	var tick <-chan time.Time
	token := req.Params.GetProgressToken()
	if token != nil {
		ticker := time.NewTicker(d.t.progressEvery)
		defer ticker.Stop()
		tick = ticker.C
	}
	for n := 1.0; ; {
		select {
		case <-run.done:
			if run.err != nil {
				return failed(*run.err)
			}
			return d.statusOf(ctx, run.id, end.started)
		case <-tick:
			// A lost note changes nothing, so the error needs no action.
			req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
				ProgressToken: token,
				Progress:      n,
				Message:       "Waiting for the user to answer the prompt in Chrome.",
			})
			n++
		case <-ctx.Done():
			return failed(callCancelled())
		case <-d.ctx.Done():
			return failed(callCancelled())
		}
	}
}

// statusOf returns the browser_status outcome of browser id with started set. It
// goes to the link of id and around the choice: with two connected browsers and no
// choice, Call would refuse a browser that this call just bound.
func (d *Daemon) statusOf(ctx context.Context, id string, started bool) toolOutcome {
	e, err := proto.NewRequest(newID(), "browser_status", nil)
	if err != nil {
		return failed(badArgs(err))
	}
	reply := d.route(ctx, e, func(context.Context) (*link, *proto.Error) { return d.newestLink(id) })
	return statusOutcome(reply, &started)
}

// unknownProfile returns the refusal of a profile that is not one directory or one
// display name. It does not echo the value.
func unknownProfile(dirs []string) proto.Error {
	quoted := make([]string, len(dirs))
	for i, dir := range dirs {
		quoted[i] = strconv.Quote(dir)
	}
	return fieldRefusal("profile does not name one Chrome profile",
		"Set profile to one of these directories: "+strings.Join(quoted, ", ")+".")
}

// extensionMissing returns the refusal of a start with no browser to bind.
func extensionMissing() proto.Error {
	return proto.MustError(proto.CodeExtensionMissing, "no extension connected from this profile",
		"Load the extension in this profile, and run `lba register`.", proto.SourceBuiltin)
}

// bindDeclined returns the refusal of a browser that the user declined.
func bindDeclined() proto.Error {
	return proto.MustError(proto.CodeBindDeclined, "the user declined the profile bind",
		"Use the other tools, or restart the client to ask the user again.", proto.SourceUser)
}

// localStateFailed returns the refusal of a call that needs Chrome's profile data
// and cannot read it.
func localStateFailed() proto.Error {
	return proto.MustError(proto.CodeLaunchFailed, "the Chrome profile data cannot be read",
		"Set `profile` by hand.", proto.SourceBuiltin)
}

// startFailed returns the refusal of a Chrome process that did not start.
func startFailed() proto.Error {
	return proto.MustError(proto.CodeLaunchFailed, "Chrome did not start",
		"Ask the user to check that Google Chrome is installed.", proto.SourceBuiltin)
}

// pairingWriteFailed returns the refusal of a confirm that left no record.
func pairingWriteFailed() proto.Error {
	return proto.MustError(proto.CodeLaunchFailed, "the profile bind was not saved",
		"Call the tool again. If it fails again, ask the user for help.", proto.SourceBuiltin)
}
