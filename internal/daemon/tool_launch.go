package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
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

// launchTarget is the profile that one call starts. setChoice is true if the
// directory comes from the argument or the choice, and false if the call found it by
// itself. Only a true value sets the choice of the daemon.
type launchTarget struct {
	dir, label string
	setChoice  bool
}

// bindRun is one open bind. A goroutine of the daemon owns it, and each call only
// watches it, so a cancelled call keeps the prompt, the record, and the choice. A
// run stays in Daemon.runs until its work is done, so a repeat call joins it and
// sees no gap. A new choice clears setChoice, so a late confirm cannot undo it.
type bindRun struct {
	id, dir, label string
	setChoice      bool // Guarded by Daemon.mu.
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
// the start, and it finds the browser or the run of its directory. A call for another
// directory goes on to its own window, and offer can refuse it. A call with a
// mismatch refuses before the gate. The second settle gives a fresh table.
func (d *Daemon) prepareLaunch(ctx context.Context, want string) launchEnd {
	if _, refusal := d.settle(ctx); refusal != nil {
		return ended(failed(*refusal))
	}
	if refusal := d.takeGate(ctx); refusal != nil {
		return ended(failed(*refusal))
	}
	defer func() { <-d.launchGate }()
	v, refusal := d.settle(ctx)
	if refusal != nil {
		return ended(failed(*refusal))
	}

	want = cmp.Or(want, v.choice)
	if want == "" {
		if run := d.joinOnly(); run != nil {
			return joined(ctx, run)
		}
	}
	target, outcome := d.chooseTarget(ctx, v, want)
	if outcome != nil {
		return ended(*outcome)
	}
	if outcome := d.chosenEnd(ctx, v, target, false); outcome != nil {
		return ended(*outcome)
	}
	if run := d.joinDir(target); run != nil {
		return joined(ctx, run)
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
		return wantedTarget(want)
	}
	if len(v.connected) >= 2 {
		_, refusal := decide(v, d.byDirectory, d.byBrowserID, d.refusals())
		return launchTarget{}, new(failed(*refusal))
	}
	if len(v.connected) == 1 {
		if _, ok := d.byBrowserID(v.connected[0].id); ok {
			if v.connected[0].asleep {
				return launchTarget{}, new(failed(asleep()))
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
func wantedTarget(want string) (launchTarget, *toolOutcome) {
	p, err := launch.ReadProfiles()
	if err != nil {
		return launchTarget{dir: want, label: want, setChoice: true}, nil
	}
	dir, ok := p.Resolve(want)
	if !ok {
		return launchTarget{}, new(failed(unknownProfile(p.Directories())))
	}
	return launchTarget{dir: dir, label: p.Label(dir), setChoice: true}, nil
}

// records returns all pairing records. A read failure counts as none, with the
// warning of warnPairing.
func (d *Daemon) records() []pairing.Record {
	list, err := d.store.Read()
	if err != nil {
		d.warnPairing(err)
		return nil
	}
	return list
}

// chosenEnd ends a call whose directory has a record and a connected browser. A
// launch sets the choice only here and at a confirm, so a launch never sets a choice
// with no record. It returns nil if the call goes on. An asleep link would hold the
// status for the whole request wait, so it refuses at once, as decide does.
func (d *Daemon) chosenEnd(ctx context.Context, v view, t launchTarget, started bool) *toolOutcome {
	c, ok := v.chosen(t.dir, d.byDirectory)
	if !ok {
		return nil
	}
	if c.asleep {
		return new(failed(asleep()))
	}
	if t.setChoice {
		d.SetChoice(t.dir)
	}
	return new(d.statusOf(ctx, c.id, started))
}

// joined returns the end of a call that joins run. The loop breaker skips a join.
func joined(ctx context.Context, run *bindRun) launchEnd {
	callFrom(ctx).NoCount = true
	return launchEnd{run: run}
}

// joinDir returns the open run of the directory. The record of that run is for this
// directory, so a setChoice of t also applies to it.
func (d *Daemon) joinDir(t launchTarget) *bindRun {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, run := range d.runs {
		if run.dir == t.dir {
			run.setChoice = run.setChoice || t.setChoice
			return run
		}
	}
	return nil
}

// joinOnly returns the one open run of this daemon. A call with no want names no
// directory, so its repeat must join here: the browser of the run can be the second
// connected one, and that count would refuse the call. With two open runs the call
// cannot tell them apart, so it joins neither.
func (d *Daemon) joinOnly() *bindRun {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.runs) != 1 {
		return nil
	}
	return slices.Collect(maps.Values(d.runs))[0]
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
// pairing file, outside the lock. A test ends the window through windowEnd, so
// no step of the test races a clock. A test learns through startedRead that started
// is true, so it can end the process after that read and not after a guess.
func (d *Daemon) launchWindow(ctx context.Context, t launchTarget, known map[string]bool, proc *launch.Process) launchEnd {
	end := d.t.windowEnd
	if end == nil {
		end = time.After(d.t.launchWait)
	}
	started, over := false, false
	for {
		v := d.view()
		if v.mismatch != nil {
			return ended(failed(*v.mismatch))
		}
		if !started && proc.Running() && d.newBrowser(v, known, t.dir) {
			started = true
			if d.t.startedRead != nil {
				select {
				case d.t.startedRead <- struct{}{}:
				default: // The window does not wait for the test.
				}
			}
		}
		if outcome := d.chosenEnd(ctx, v, t, started); outcome != nil {
			return ended(*outcome)
		}
		if over {
			return d.offerAfterWindow(v, t, known, started)
		}
		select {
		case <-v.changed:
		case <-end:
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
func (d *Daemon) offerAfterWindow(v view, t launchTarget, known map[string]bool, started bool) launchEnd {
	paired, unpaired := partition(v.connected, d.byBrowserID)
	var fresh []candidate
	for _, c := range unpaired {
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
		return d.offer(t, candidates[0].id, started)
	default:
		return ended(failed(d.refusals().ambiguous(paired, len(candidates))))
	}
}

// offer starts a run for id. Only one run exists for each id. An open run of id has
// another directory, because joinDir took the same directory before the window and
// the gate keeps new runs out. A join would return success for that directory, so
// the call refuses (rule R1). A run that spawn does not start leaves its callers on
// d.ctx, which ends at once during exit.
func (d *Daemon) offer(t launchTarget, id string, started bool) launchEnd {
	d.mu.Lock()
	_, declined := d.declined[id]
	run, open := d.runs[id]
	if !declined && !open {
		run = &bindRun{id: id, dir: t.dir, label: t.label, setChoice: t.setChoice, done: make(chan struct{})}
		d.runs[id] = run
	}
	d.mu.Unlock()
	switch {
	case declined:
		return ended(failed(bindDeclined()))
	case open:
		return ended(failed(otherDirOpen(run.label, run.dir)))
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
	if run.err == nil && run.setChoice {
		d.setChoiceLocked(run.dir)
	}
	d.mu.Unlock()
	close(run.done)
}

// writeBind writes the record of a confirm. The repeat hello comes after the write,
// because it reads the record. A stored record of the directory keeps its label, so
// a confirm never replaces a label that the person picked (spec 17.3, Profile
// pick). The label names the profile, so a reinstall keeps it too.
func (d *Daemon) writeBind(run *bindRun) *proto.Error {
	label := run.label
	if r, ok := d.byDirectory(run.dir); ok {
		label = r.Label
	}
	err := d.store.Upsert(d.ctx, pairing.Record{BrowserID: run.id, Label: label, ProfileDirectory: run.dir})
	if err != nil {
		d.logf("pairing file: %v", err)
		return new(pairingWriteFailed())
	}
	d.SendHello()
	return nil
}

// waitRun watches run until it ends. A cancelled call stops only its own wait, and
// the run goes on. Progress goes out only if the client sent a token. A test learns
// through tokenRead that the call has its ticker or none, so it can start a second
// call after that point and not after a guess (issue 115).
func (d *Daemon) waitRun(ctx context.Context, end launchEnd, req *mcp.CallToolRequest) toolOutcome {
	run := end.run
	var tick <-chan time.Time
	token := req.Params.GetProgressToken()
	if token != nil {
		ticker := time.NewTicker(d.t.progressEvery)
		defer ticker.Stop()
		tick = ticker.C
	}
	if d.t.tokenRead != nil {
		select {
		case d.t.tokenRead <- struct{}{}:
		default: // The wait does not wait for the test.
		}
	}
	for n := 1.0; ; n++ {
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
	return statusOutcome(d.CallTo(ctx, id, "browser_status", nil), &started)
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

// otherDirOpen returns the refusal of a call when the browser to offer has an open
// prompt for another directory. otherDirOpen in prompt_router.ts is the same refusal
// for a prompt that this daemon cannot see.
func otherDirOpen(label, dir string) proto.Error {
	return proto.MustError(proto.CodeAmbiguousBrowser,
		fmt.Sprintf("the browser has an open prompt for another profile: %q in profile %q", label, dir),
		fmt.Sprintf("Ask the user to answer the prompt for profile %q in Chrome, then call browser_launch again.", dir),
		proto.SourceBuiltin)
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
