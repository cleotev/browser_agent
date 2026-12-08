package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
)

// lookup finds a pairing record by directory or by browser_id.
type lookup func(string) (pairing.Record, bool)

// candidate is one connected browser as a call sees it.
type candidate struct {
	l      *link
	id     string
	asleep bool
}

// view is the table at one moment. It holds copies, so decide runs with no lock.
type view struct {
	choice    string
	mismatch  *proto.Error // Of the oldest link that has one.
	connected []candidate  // The newest link of each browser, oldest first.
	asleep    bool         // An open link is asleep, with or without a browser_id.
	pending   bool         // A link holds calls, see link.pendingLocked.
	changed   <-chan struct{}
}

// view returns the table as it is now.
func (d *Daemon) view() view {
	d.mu.Lock()
	defer d.mu.Unlock()
	v := view{choice: d.choice, changed: d.changed}
	for _, l := range d.links {
		if v.mismatch == nil {
			v.mismatch = l.mismatch
		}
		v.asleep = v.asleep || l.asleepLocked()
		v.pending = v.pending || l.pendingLocked()
	}
	for _, l := range d.connectedLocked() {
		v.connected = append(v.connected, candidate{l: l, id: l.browserID, asleep: l.asleepLocked()})
	}
	return v
}

// pick returns the link for a call, or its refusal. A refusal can also return the
// link that it names (see decide), so test the refusal first. settle returns a
// mismatch as the refusal. A send with a pin on ctx gets its pin (pinned).
func (d *Daemon) pick(ctx context.Context) (*link, *proto.Error) {
	if l := pinOf(ctx); l != nil {
		return d.pinned(ctx, l)
	}
	v, refusal := d.settle(ctx)
	if refusal != nil {
		return nil, refusal
	}
	return decide(v, d.byDirectory, d.byBrowserID, d.refusals())
}

// settle returns the table for a call to read. It waits while a link is pending or
// the start window is open, for at most d.t.pendingWait from this call. The limit
// is fixed here, so a pending link that closes cannot extend it. The start window
// holds a call even with a browser connected, because a second browser can still
// appear and no pick may be silent. A mismatch on any link ends the wait and is the
// refusal. A ctx or d.ctx that ends gives the refusal of a cancelled call.
func (d *Daemon) settle(ctx context.Context) (view, *proto.Error) {
	end := time.Now().Add(d.t.pendingWait)
	for {
		if ctx.Err() != nil || d.ctx.Err() != nil {
			return view{}, new(callCancelled())
		}
		v := d.view()
		wait := time.Until(end)
		if !v.pending {
			wait = min(wait, d.t.startWait-time.Since(d.started))
		}
		if v.mismatch != nil || wait <= 0 {
			return v, v.mismatch
		}
		select {
		case <-v.changed:
		case <-time.After(wait):
		case <-ctx.Done():
		case <-d.ctx.Done():
		}
	}
}

// decide applies the rules of spec 17.1 to v. The order is: a mismatch on any
// link, the choice, the count of connected browsers, then the asleep mark. It
// returns the link to use, or the refusal. The refusal of a chosen browser that is
// asleep also returns its link, so the refusal can name it.
func decide(v view, byDir, byID lookup, text refusals) (*link, *proto.Error) {
	if v.mismatch != nil {
		return nil, v.mismatch
	}
	var chosen candidate
	switch {
	case v.choice != "":
		c, ok := v.chosen(v.choice, byDir)
		if !ok {
			return nil, new(text.noBrowser(v.choice))
		}
		chosen = c
	case len(v.connected) == 0:
		if v.asleep {
			return nil, new(asleep())
		}
		return nil, new(text.noBrowser(""))
	case len(v.connected) > 1:
		paired, unpaired := partition(v.connected, byID)
		return nil, new(text.ambiguous(paired, len(unpaired)))
	default:
		chosen = v.connected[0]
	}
	if chosen.asleep {
		return chosen.l, new(asleep())
	}
	return chosen.l, nil
}

// pinned returns l, the link of the first send of a call, for a later send of that
// call (rule R1; spec 17.4, The wait, item 7). No browser choice runs and no other
// link counts, so a choice that moved, a second browser, or a newer link of the same
// browser gets nothing. The rules of the choice that hold for l itself stay. A closed
// l passes: roundTrip ends the send at once as closed, and route then gives no_browser
// that names l. An open l with the mismatch mark gets that refusal, as newestLink
// gives it, and an asleep l gets the refusal of decide with l.
func (d *Daemon) pinned(ctx context.Context, l *link) (*link, *proto.Error) {
	if ctx.Err() != nil || d.ctx.Err() != nil {
		return nil, new(callCancelled())
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case l.pending == nil:
	case l.mismatch != nil:
		return nil, new(*l.mismatch)
	case l.asleepLocked():
		return l, new(asleep())
	}
	return l, nil
}

// chosen returns the connected browser whose pairing record has directory dir.
func (v view) chosen(dir string, byDir lookup) (candidate, bool) {
	r, ok := byDir(dir)
	if !ok {
		return candidate{}, false
	}
	i := slices.IndexFunc(v.connected, func(c candidate) bool { return c.id == r.BrowserID })
	if i < 0 {
		return candidate{}, false
	}
	return v.connected[i], true
}

// partition splits cs into the records of the paired browsers and the unpaired
// browsers.
func partition(cs []candidate, byID lookup) (paired []pairing.Record, unpaired []candidate) {
	for _, c := range cs {
		if r, ok := byID(c.id); ok {
			paired = append(paired, r)
		} else {
			unpaired = append(unpaired, c)
		}
	}
	return paired, unpaired
}

// byBrowserID returns the pairing record of id.
func (d *Daemon) byBrowserID(id string) (pairing.Record, bool) {
	return d.pairingResult(d.store.ByBrowserID(id))
}

// byDirectory returns the pairing record of a profile directory.
func (d *Daemon) byDirectory(dir string) (pairing.Record, bool) {
	return d.pairingResult(d.store.ByDirectory(dir))
}

// pairingResult counts any read error as not found, because the file must not block
// a browser that needs no pairing. The refusal text never names the file.
func (d *Daemon) pairingResult(r pairing.Record, ok bool, err error) (pairing.Record, bool) {
	if err != nil {
		d.warnPairing(err)
		return pairing.Record{}, false
	}
	return r, ok
}

// warnPairing logs a read error of the pairing file, once for each run.
func (d *Daemon) warnPairing(err error) {
	d.pairingWarn.Do(func() { d.logf("pairing file: %v", err) })
}

// noBrowserLocked returns the no_browser refusal for the current choice. The caller
// holds d.mu, so it reads d.policy itself: policyNow would wait for the same lock.
func (d *Daemon) noBrowserLocked() proto.Error {
	return d.refusalsOf(d.policy).noBrowser(d.choice)
}

// refusals returns the refusal text for this daemon. The caller does not hold d.mu.
func (d *Daemon) refusals() refusals { return d.refusalsOf(d.policyNow()) }

// refusalsOf returns the refusal text for the policy state p. The launch rule is
// false when the launch setting is off, and when a policy file bans browser_launch
// (spec 17.6, S15), so no text of refusals names a browser_launch that a call
// cannot use. The rule is for browser_launch only (AM57): another daemon text can
// still name another banned tool, as the canvas hint names screenshot (hintOf).
func (d *Daemon) refusalsOf(p policyState) refusals {
	_, banned := p.blocked["browser_launch"]
	return refusals{launch: d.cfg.Settings.Launch && !banned}
}

// refusals holds the text of the refusals that depend on the launch rule. With
// launch false, by the launch setting or with a ban of browser_launch, no text names
// browser_launch.
type refusals struct{ launch bool }

// noBrowser returns no_browser. dir is the choice, or "".
func (r refusals) noBrowser(dir string) proto.Error {
	fix := "Ask the user to start Chrome."
	switch {
	case r.launch && dir != "":
		fix = fmt.Sprintf("Call browser_launch with profile %q.", dir)
	case r.launch:
		fix = "Call browser_launch."
	case dir != "":
		fix = fmt.Sprintf("Ask the user to start Chrome with the profile %q.", dir)
	}
	return proto.MustError(proto.CodeNoBrowser, "no browser connected", fix, proto.SourceBuiltin)
}

// ambiguous returns ambiguous_browser for the paired browsers and a count of the
// unpaired ones. Two unpaired browsers have no name to choose by, so the first
// step is to close one.
func (r refusals) ambiguous(paired []pairing.Record, unpaired int) proto.Error {
	return r.ambiguousAs("more than one browser connected", paired, unpaired)
}

// ambiguousAs is ambiguous with lead in place of the start of the message, for a
// call that has too many records and not too many browsers.
func (r refusals) ambiguousAs(lead string, paired []pairing.Record, unpaired int) proto.Error {
	var names []string
	for _, p := range paired {
		names = append(names, fmt.Sprintf("%q in profile %q", p.Label, p.ProfileDirectory))
	}
	if unpaired > 0 {
		names = append(names, fmt.Sprintf("%d unpaired", unpaired))
	}
	message := lead + ": " + strings.Join(names, ", ")

	var fix string
	switch {
	case unpaired >= 2 && r.launch:
		fix = "Close the windows of the other profile, then call browser_launch."
	case unpaired >= 2:
		fix = "Ask the user to close the windows of the other profile, and to start Chrome in the profile to use if it is not open."
	case r.launch:
		fix = "Call browser_launch with profile, or restart with --profile."
	default:
		fix = "Ask the user to restart with --profile."
	}
	return proto.MustError(proto.CodeAmbiguousBrowser, message, fix, proto.SourceBuiltin)
}

// asleep returns the refusal of a link that stays open and answers no ping.
func asleep() proto.Error {
	return proto.MustError(proto.CodeExtensionAsleep, "the extension did not answer two pings",
		"Ask the user to check Chrome, then call the tool again.", proto.SourceBuiltin)
}

// tooLarge returns the refusal of a message of type kind over its size limit.
func tooLarge(kind string) proto.Error {
	message := "the request is over the 256 KB limit"
	if kind == proto.TypeControl {
		message = "the control message is over the 1 MiB limit"
	}
	return proto.MustError(proto.CodeBadArgs, message, "Send shorter arguments.", proto.SourceBuiltin)
}

// badArgs returns the refusal of arguments that do not encode.
func badArgs(err error) proto.Error {
	return proto.MustError(proto.CodeBadArgs, err.Error(),
		"Pass the arguments as one JSON object.", proto.SourceBuiltin)
}

// waitEnded returns the refusal of a call with no answer within the wait.
func waitEnded() proto.Error {
	return proto.MustError(proto.CodeTimeout, "the browser did not answer in time", retryFix, proto.SourceBuiltin)
}

// callCancelled returns the end of a call whose ctx ended. The spec list has no
// code for it. The caller tests ctx.Err(), so the loop breaker does not count it.
func callCancelled() proto.Error {
	return proto.MustError(proto.CodeTimeout, "the call was cancelled",
		"Call the tool again if it is still needed.", proto.SourceBuiltin)
}
