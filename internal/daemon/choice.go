package daemon

import (
	"context"
	"fmt"

	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
)

// pick is a placeholder that Group D of issue 9 replaces. It uses the one
// connected browser, else refuses with no_browser, and it does not wait.
func (d *Daemon) pick(context.Context) (*link, *proto.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if connected := d.connectedLocked(); len(connected) == 1 {
		return connected[0], nil
	}
	gone := d.noBrowserLocked()
	return nil, &gone
}

// byBrowserID returns the pairing record of id. Any read error counts as not
// found, with one warning for each run, because the file must not block a browser
// that needs no pairing. The refusal text never names the file.
func (d *Daemon) byBrowserID(id string) (pairing.Record, bool) {
	r, ok, err := d.store.ByBrowserID(id)
	if err != nil {
		d.pairingWarn.Do(func() { d.logf("pairing file: %v", err) })
		return pairing.Record{}, false
	}
	return r, ok
}

// noBrowserLocked returns the no_browser refusal for the current choice.
func (d *Daemon) noBrowserLocked() proto.Error {
	return refusals{launch: d.cfg.Settings.Launch}.noBrowser(d.choice)
}

// refusals holds the text of the refusals that depend on the launch setting. With
// launch false, no text names browser_launch.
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

// tooLarge returns the refusal of a request over the size limit.
func tooLarge() proto.Error {
	return proto.MustError(proto.CodeBadArgs, "the request is over the 256 KB limit",
		"Send shorter arguments.", proto.SourceBuiltin)
}

// badArgs returns the refusal of arguments that do not encode.
func badArgs(err error) proto.Error {
	return proto.MustError(proto.CodeBadArgs, err.Error(),
		"Pass the arguments as one JSON object.", proto.SourceBuiltin)
}

// waitEnded returns the refusal of a call with no answer within the wait.
func waitEnded() proto.Error {
	return proto.MustError(proto.CodeTimeout, "the browser did not answer in time",
		"Call the tool again. If it fails again, ask the user to check Chrome.", proto.SourceBuiltin)
}

// callCancelled returns the end of a call whose ctx ended. The spec list has no
// code for it. The caller tests ctx.Err(), so the loop breaker does not count it.
func callCancelled() proto.Error {
	return proto.MustError(proto.CodeTimeout, "the call was cancelled",
		"Call the tool again if it is still needed.", proto.SourceBuiltin)
}
