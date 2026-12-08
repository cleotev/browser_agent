//go:build lbatest

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// This file runs one row: the start of its Chrome and its clients, the dispatcher of
// its steps and its cleanup steps, and the step kinds call, wait, save, and cmd.
// checks.go has the checks, and ui.go has the routes of a ui step.

const (
	logPoll    = 250 * time.Millisecond // The time between two reads of a log.
	createWait = 10 * time.Second       // The wait for the tap line of a new tab.
)

// rowRun is the state of one row in a run.
type rowRun struct {
	e   *engine
	row *Row
	h   *home
	dir string // <out>/<evidence>/<row id>

	sc    *scope
	marks marks
	ui    *ui // nil for a row with no Chrome.

	daemons map[string]*daemon        // By client key.
	inits   []json.RawMessage         // Each initialize result of the row.
	calls   map[string]*call          // The last call of each as.
	sent    []*call                   // Each call, in send order.
	cmds    map[string]map[string]any // The result of each cmd step with an as.
	fresh   *exec.Cmd                 // The second server of a row with a $fresh host.
	scratch bool                      // The row started a scratch Chrome.

	inCleanup bool // The cleanup steps run: their files are named cleanup-<nn>.
}

func newRowRun(e *engine, r *Row) *rowRun {
	return &rowRun{
		e: e, row: r, dir: filepath.Join(e.m22, r.ID),
		daemons: map[string]*daemon{}, calls: map[string]*call{}, cmds: map[string]map[string]any{},
	}
}

func (rr *rowRun) serverLog() string { return rr.e.serverLog() }

// run runs the row and returns the reason of its failure, or "". The order: the start,
// the steps up to the first failure, the evidence of a failure, the cleanup steps, and
// the end of the row.
func (rr *rowRun) run() string {
	reason := ""
	if err := os.RemoveAll(rr.dir); err != nil {
		return err.Error()
	}
	if err := os.MkdirAll(rr.dir, 0o700); err != nil {
		return err.Error()
	}
	if err := rr.start(); err != nil {
		reason = err.Error()
	} else {
		for i := range rr.row.Steps {
			s := &rr.row.Steps[i]
			if err := rr.step(i+1, s); err != nil {
				reason = stepError(i, s, err).Error()
				break
			}
		}
	}
	// fail.ax and fail.png show the failed state, before a cleanup step changes it.
	if reason != "" {
		rr.keepFailure()
	}
	if why := rr.runCleanup(); why != "" {
		if reason == "" {
			rr.keepFailure()
			reason = why
		} else {
			reason += "; " + why
		}
	}
	if err := rr.finish(); err != nil && reason == "" {
		reason = err.Error()
	}
	return oneLine(reason)
}

// runCleanup runs the cleanup steps of the row (AM12) after its steps, pass or fail,
// while its daemons and its Chrome still run. A step that names a reference with no
// value is skipped with a NOTE line. A failed step does not stop the others. It
// returns the faults, or "".
func (rr *rowRun) runCleanup() string {
	if len(rr.row.Cleanup) == 0 {
		return ""
	}
	if rr.sc == nil {
		rr.note("cleanup skipped, the row stopped before its references had values")
		return ""
	}
	rr.inCleanup = true
	var faults []string
	for i := range rr.row.Cleanup {
		s := &rr.row.Cleanup[i]
		if name := rr.sc.missing(s.inner()); name != "" {
			rr.note(fmt.Sprintf("cleanup step %d skipped, no value for $%s", i+1, name))
			continue
		}
		if err := rr.step(i+1, s); err != nil {
			faults = append(faults, cleanupError(i, s, err).Error())
		}
	}
	return strings.Join(faults, "; ")
}

// note prints one NOTE line of the row and puts it in gaterun.log.
func (rr *rowRun) note(text string) {
	fmt.Fprintf(rr.e.stdout, "NOTE %s: %s\n", rr.row.ID, text)
	rr.e.logf("NOTE %s: %s", rr.row.ID, text)
}

// start makes the row ready for its first step: the home, the marks, the second
// server, the files, the Chrome, and the clients that start with the row. On an
// unpaired home the Chrome comes first, with the pairing, and then the rest in that
// order. On the home of a bare row (ChromeSpec.bare) that first start has no pairing.
func (rr *rowRun) start() error {
	e, r := rr.e, rr.row
	c := r.Chrome

	// The home. A row with no Chrome uses the main home of the run, if the run has
	// one: its root, its output folder, and its server.
	switch {
	case c.Off && e.homes[homeMain] != nil:
		rr.h = e.homes[homeMain]
	case c.Off:
		rr.h = e.homes[homePlain]
	case c.OwnHome:
		h, err := e.ensureHome(homeKey(r), r.homeSpec(), []string{c.Profile})
		if err != nil {
			return fmt.Errorf("the home of the row: %w", err)
		}
		rr.h = h
	default:
		key := homeKey(r)
		h, err := e.ensureHome(key, homeSpec{tap: c.Tap}, e.profilesOf(key))
		if err != nil {
			return fmt.Errorf("the home %s: %w", key, err)
		}
		rr.h = h
	}

	if !c.Off {
		rr.ui = e.newUI(rr.h)
		for _, key := range r.clientKeys() {
			rr.ui.clients = append(rr.ui.clients, r.Clients[key].Name)
		}
	}

	// The marks come after the home is ready, so the pairing and the seed of a new
	// home are not in the scope of the row. An unpaired home is ready only after the
	// first start of the row pairs it (firstRuns), so the marks are set again after
	// that start. The first marks keep the evidence of a failed pairing to its lines.
	// The tap of that Chrome posts its start line only when its worker loads, before
	// the pairing, so the tap mark stays at the first marks.
	rr.setMarks()
	tap := rr.marks.server
	if rr.h.unpaired {
		if err := rr.startChrome(); err != nil {
			return err
		}
		rr.setMarks()
	}
	rr.marks.tap = tap

	freshPort := 0
	if usesFresh(r) {
		if e.port == 0 {
			return errors.New("a $fresh host needs the page server, and a run with no Chrome has none")
		}
		server, port, err := e.startServer("server-" + r.ID)
		if err != nil {
			return err
		}
		rr.fresh, freshPort = server, port
	}
	rr.sc = liveScope(e.port, freshPort, rr.h.home, rr.h.root, e.repo, e.bin)
	if !c.Off {
		rr.sc.set("registration", rr.h.registration())
		rr.sc.set("ext_id", rr.h.id)
	}

	for i := range r.Files {
		if err := rr.writeFile(&r.Files[i]); err != nil {
			return fmt.Errorf("file %d: %w", i+1, err)
		}
	}

	if !c.Off && !rr.scratch {
		if err := rr.startChrome(); err != nil {
			return err
		}
	}

	// A client with start: false waits for the do start of a step.
	started := false
	for _, key := range r.clientKeys() {
		if !r.Clients[key].starts() {
			continue
		}
		if err := rr.startClient(key); err != nil {
			return err
		}
		started = true
	}
	if !c.Off && started {
		time.Sleep(settleTime)
	}
	if !c.Off && c.Panel == panelOpen {
		if err := rr.ui.panelOpen(); err != nil {
			return fmt.Errorf("panel open: %w", err)
		}
	}
	return nil
}

// setMarks sets the marks of the row at the end of the audit log of its home and of
// the server log.
func (rr *rowRun) setMarks() {
	rr.marks = marks{audit: fileSize(rr.h.auditFile()), server: fileSize(rr.serverLog())}
}

// startChrome starts the scratch Chrome of the row with the link value of the row.
func (rr *rowRun) startChrome() error { return rr.chromeStart(rr.row.Chrome.links()) }

// chromeStart starts the scratch Chrome of the row, and with link it waits for the host
// link. With no link it waits for a window of the Chrome, so that a ui step can be the
// next step. On an unpaired home this is the first normal start of the home: it pairs
// the browser first, and it runs the seed only when the row names a host of the page
// server. A bare row (ChromeSpec.bare) never pairs. Its first start waits for no link,
// because the home can have no registration file yet, and a later ready loop names no
// profile, as in pairHome, because the daemons of the home have no pairing record.
func (rr *rowRun) chromeStart(link bool) error {
	e, h, c := rr.e, rr.h, rr.row.Chrome
	rr.scratch = true
	if err := e.acts.startChrome(h, c.Profile, rr.ui); err != nil {
		return err
	}
	flags := []string{"--profile", c.Profile}
	switch {
	case c.bare():
		flags, link = nil, link && !h.unpaired
	case h.unpaired:
		if err := e.pairHome(h, c.Profile, rr.ui, usesServer(rr.row)); err != nil {
			return fmt.Errorf("the pairing in the first start of the row: %w", err)
		}
	}
	h.unpaired = false
	if !link {
		return rr.ui.waitWindow()
	}
	return e.acts.waitReady(h, flags, filepath.Join(rr.dir, "ready.err"))
}

// startClient starts the daemon of one client and keeps its initialize result. Its
// pid is the value of $client_<key>, the client tag of the host (AM49), so a do start
// gives the name a new value. A program of the client gets its references and the
// check of gateProgram first, so a refused program starts no daemon.
func (rr *rowRun) startClient(key string) error {
	c := rr.row.Clients[key]
	if c.Program != "" {
		path, err := expandText(c.Program, rr.sc)
		if err == nil {
			path, err = rr.gateProgram(path)
		}
		if err != nil {
			return fmt.Errorf("client %s: %w", key, err)
		}
		c.Program = path
	}
	// A row with sandbox starts its daemons under the profile (#493). The ready loop and
	// the setup of the home use launcher.start, which takes no profile.
	profile := ""
	if rr.row.Sandbox != "" {
		profile = sandboxProfile(rr.e.repo, rr.row.Sandbox)
	}
	d, err := rr.e.launch.startUnder(profile, key, c, rr.e.envOf(rr.h), filepath.Join(rr.dir, key+".err"))
	if err != nil {
		return fmt.Errorf("client %s: %w", key, err)
	}
	if profile != "" {
		rr.e.logf("client %s of %s: %s", key, rr.row.ID, strings.Join(d.cmd.Args, " "))
	}
	rr.daemons[key] = d
	rr.sc.set(clientRef(key), float64(d.cmd.Process.Pid))
	rr.inits = append(rr.inits, d.initResult)
	rr.keep("initialize-"+key+".json", append([]byte(d.initResult), '\n'))
	return nil
}

// gateProgram is the rule of AM2 for a program that a row starts in the place of
// <bin>/lba: its clean path lies below --bin, the root, or the home of the row, and the
// file has the tag lbatest. So a row never starts the program of the real home, and
// never a build that ignores the scratch variables.
func (rr *rowRun) gateProgram(path string) (string, error) {
	path = filepath.Clean(path)
	dirs := []string{rr.e.bin, rr.h.root, rr.h.home}
	if !slices.ContainsFunc(dirs, func(dir string) bool { return under(path, dir) }) {
		return "", fmt.Errorf("the program %s is outside the gate folders", path)
	}
	if err := needTag(path); err != nil {
		return "", err
	}
	return path, nil
}

// under reports whether a clean path lies below a folder. No path is under "", the
// home of a row with no Chrome.
func under(path, dir string) bool {
	return dir != "" && strings.HasPrefix(path, filepath.Clean(dir)+string(filepath.Separator))
}

// writeFile writes one file of the row below the root, or the registration file of
// the home of the row.
func (rr *rowRun) writeFile(spec *FileSpec) error {
	f, err := expandFields(spec, rr.sc)
	if err != nil {
		return err
	}
	path := filepath.Clean(f.Path)
	registration := !rr.row.Chrome.Off && path == rr.h.registration()
	if !registration && !under(path, rr.h.root) {
		return fmt.Errorf("the path %s is outside the root", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(f.Text), spec.perm()); err != nil {
		return err
	}
	return os.Chmod(path, spec.perm()) // WriteFile keeps the mode of a file that exists.
}

// finish runs after the steps and the cleanup steps, pass or fail: the replies, the
// end of the daemons, of the second server, and of the Chrome, the logs, and for a
// home of its own the pass. run keeps the evidence of a failure before it.
func (rr *rowRun) finish() error {
	e := rr.e
	rr.keepReplies()
	for _, d := range rr.daemons {
		e.launch.stop(d)
	}
	if rr.fresh != nil {
		e.stopServer(rr.fresh)
	}
	var stopErr error
	if rr.scratch {
		// A failed row always stops its Chrome, so the next row starts clean.
		stopErr = e.acts.stopChrome(rr.h)
	}
	if rr.h == nil {
		return stopErr
	}
	rr.keepLogs()
	if rr.row.Chrome.OwnHome && !rr.row.Chrome.Off {
		// The pass removes the root, so the audit log is copied first.
		delete(e.homes, rr.h.key)
		if _, err := e.pass(rr.h); err != nil {
			return err
		}
	}
	return stopErr
}

// step runs one step.
func (rr *rowRun) step(n int, s *Step) error {
	switch s.Kind {
	case kindCall:
		return expanded(rr, s.Call, func(st *CallStep) error { return rr.callStep(n, st) })
	case kindUI:
		return expanded(rr, s.UI, rr.uiStep)
	case kindWait:
		return expanded(rr, s.Wait, func(st *WaitStep) error { return rr.waitStep(n, st) })
	case kindCheck:
		return rr.check(n, s.Check)
	case kindSave:
		return expanded(rr, s.Save, rr.saveStep)
	case kindCmd:
		return expanded(rr, s.Cmd, func(st *CmdStep) error { return rr.cmdStep(n, st) })
	}
	return fmt.Errorf("unknown step kind %q", s.Kind)
}

// client returns the live daemon of a client key.
func (rr *rowRun) client(key string) (*daemon, error) {
	d := rr.daemons[key]
	if d == nil || d.isGone() {
		return nil, fmt.Errorf("the daemon of the client %s is gone", key)
	}
	return d, nil
}

// callStep runs a call step: one tools/call, or with do another act on a call or on a
// daemon.
func (rr *rowRun) callStep(n int, st *CallStep) error {
	switch st.do() {
	case doSend:
		d, err := rr.client(st.Client)
		if err != nil {
			return err
		}
		if st.Again != nil {
			return rr.again(n, d, st)
		}
		c, err := rr.send(n, d, st)
		if err != nil || st.NoWait {
			return err
		}
		if err := c.wait(st.timeout()); err != nil {
			return err
		}
		return judge(c, st)
	case doCancel:
		c := rr.calls[st.As]
		if c == nil {
			return fmt.Errorf("no call %s", st.As)
		}
		d, err := rr.client(c.client)
		if err != nil {
			return err
		}
		return d.cancel(c)
	case doExit, doKill:
		d, err := rr.client(st.Client)
		if err != nil {
			return err
		}
		if st.do() == doExit {
			d.closeStdin()
		} else {
			d.kill()
		}
		if !d.waitExit(st.timeout()) {
			return fmt.Errorf("the daemon of the client %s did not end in %s", st.Client, Duration(st.timeout()))
		}
		return nil
	case doStart:
		if d := rr.daemons[st.Client]; d != nil && !d.isGone() {
			return fmt.Errorf("the daemon of the client %s still runs", st.Client)
		}
		if d := rr.daemons[st.Client]; d != nil {
			rr.e.launch.stop(d)
		}
		if err := rr.startClient(st.Client); err != nil {
			return err
		}
		if !rr.row.Chrome.Off {
			time.Sleep(settleTime)
		}
		return nil
	}
	return fmt.Errorf("unknown do value %q", st.Do)
}

// send sends the call of a step and keeps it under its as.
func (rr *rowRun) send(n int, d *daemon, st *CallStep) (*call, error) {
	var args any
	if len(st.Args) > 0 {
		if err := json.Unmarshal(st.Args, &args); err != nil {
			return nil, fmt.Errorf("args: %w", err)
		}
	}
	token := ""
	if st.Progress != nil {
		token = st.Progress.Token
	}
	c, err := d.send(st.Tool, args, token)
	c.as, c.stepN, c.step, c.cleanup = st.As, n, st, rr.inCleanup
	rr.sent = append(rr.sent, c)
	if st.As != "" {
		rr.calls[st.As] = c
	}
	return c, err
}

// again sends the same call every again.every until its expect holds. The step fails
// at again.timeout.
func (rr *rowRun) again(n int, d *daemon, st *CallStep) error {
	end := time.Now().Add(time.Duration(st.Again.Timeout))
	for {
		c, err := rr.send(n, d, st)
		if err == nil {
			err = c.wait(st.timeout())
		}
		if err == nil {
			err = judge(c, st)
		}
		if err == nil {
			return nil
		}
		if !time.Now().Add(time.Duration(st.Again.Every)).Before(end) {
			return fmt.Errorf("after %s of again: %w", st.Again.Timeout, err)
		}
		time.Sleep(time.Duration(st.Again.Every))
	}
}

// judge compares the reply of a call with the expect, the events, and the progress of
// its step.
func judge(c *call, st *CallStep) error {
	switch {
	case c.gone:
		return errors.New("the daemon ended with no reply")
	case len(c.rpcError) > 0:
		return fmt.Errorf("the reply is a JSON-RPC error and no tool result: %s", clip(string(c.rpcError), 300))
	case st.Expect == nil:
		return errors.New("the call has no expect")
	}
	ex := st.Expect
	if ex.Code != "" {
		if !c.isError {
			return fmt.Errorf("the result is no error, want the code %s: %s", ex.Code, clip(c.text, 300))
		}
		if code, _ := pick(c.block, "code"); code != ex.Code {
			return fmt.Errorf("the code is %s, want %s: %s", textOf(code), ex.Code, clip(c.text, 300))
		}
		if source, _ := pick(c.block, "source"); ex.Source != "" && source != ex.Source {
			return fmt.Errorf("the source is %s, want %s", textOf(source), ex.Source)
		}
	} else {
		switch {
		case c.isError:
			return fmt.Errorf("the result is an error: %s", clip(c.text, 300))
		case c.block == nil:
			return fmt.Errorf("the text block is no JSON: %s", clip(c.text, 300))
		}
		if len(ex.Has) > 0 {
			var want any
			if err := json.Unmarshal(ex.Has, &want); err != nil {
				return fmt.Errorf("has: %w", err)
			}
			if where, ok := firstMiss(want, c.block, ""); !ok {
				return fmt.Errorf("the result does not have %s: %s", where, clip(c.text, 300))
			}
		}
		for _, path := range ex.Lacks {
			if _, ok := pick(c.block, path); ok {
				return fmt.Errorf("the result has %s, which it must lack", path)
			}
		}
		if len(ex.Contains) > 0 {
			if err := containsAll(ex.Contains, c.block); err != nil {
				return err
			}
		}
	}
	if st.Events != nil {
		got, _ := pick(c.block, "events")
		events, _ := got.([]any)
		want := *st.Events
		if len(want) == 0 && len(events) > 0 {
			return fmt.Errorf("the result has events, want none: %s", textOf(got))
		}
		if len(events) < len(want) {
			return fmt.Errorf("the result has %d events, want %s first: %s", len(events), strings.Join(want, ", "), textOf(got))
		}
		for i, name := range want {
			if have, _ := pick(events[i], "name"); have != name {
				return fmt.Errorf("event %d is %s, want %s", i+1, textOf(have), name)
			}
		}
	}
	if st.Progress != nil && c.progress < st.Progress.Min {
		return fmt.Errorf("%d progress notifications before the result, want %d or more", c.progress, st.Progress.Min)
	}
	return nil
}

// containsAll is the expect form contains (AM51): for each path, each item equals at
// least one item of the list at that path, by the compare of has, in any order and
// with other items there. A path that is no list fails.
func containsAll(raw json.RawMessage, block any) error {
	var want map[string][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		return fmt.Errorf("contains: %w", err)
	}
	for _, path := range slices.Sorted(maps.Keys(want)) {
		got, ok := pick(block, path)
		if !ok {
			return fmt.Errorf("the result has no %s", path)
		}
		list, isList := got.([]any)
		if !isList {
			return fmt.Errorf("the result has no list at %s: %s", path, clip(textOf(got), 300))
		}
		for _, item := range want[path] {
			if !slices.ContainsFunc(list, func(g any) bool { return subset(item, g) }) {
				return fmt.Errorf("the list at %s has no item %s: %s", path, textOf(item), clip(textOf(got), 300))
			}
		}
	}
	return nil
}

// firstMiss is subset with the place of the first difference, for the message of a
// failed expect.
func firstMiss(want, got any, path string) (string, bool) {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Sprintf("an object at %q", path), false
		}
		// A fixed order gives the same message in each run.
		for _, key := range slices.Sorted(maps.Keys(w)) {
			at := strings.TrimPrefix(path+"."+key, ".")
			have, ok := g[key]
			if !ok {
				return fmt.Sprintf("the key %q", at), false
			}
			if where, ok := firstMiss(w[key], have, at); !ok {
				return where, false
			}
		}
		return "", true
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Sprintf("a list of %d at %q", len(w), path), false
		}
		for i := range w {
			if where, ok := firstMiss(w[i], g[i], fmt.Sprintf("%s.%d", path, i)); !ok {
				return where, false
			}
		}
		return "", true
	}
	if !subset(want, got) {
		return fmt.Sprintf("%s at %q, it has %s", textOf(want), path, textOf(got)), false
	}
	return "", true
}

// needUI returns the ui of the row, which only a row with a Chrome has.
func (rr *rowRun) needUI() (*ui, error) {
	if rr.ui == nil {
		return nil, errors.New("the row has no Chrome")
	}
	return rr.ui, nil
}

// poll reads a log every 250 ms until the read is true, at most limit.
func poll(limit time.Duration, read func() (bool, error)) (bool, error) {
	return pollEvery(logPoll, limit, read)
}

// matchOf decodes a match, which is a JSON object.
func matchOf(raw json.RawMessage) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, errors.New("match is no JSON object")
	}
	return m, nil
}

// waitStep waits for a call, a control, a text, a log line, or a fixed time.
func (rr *rowRun) waitStep(n int, w *WaitStep) error {
	limit := w.timeout()
	switch w.For {
	case "call":
		c := rr.calls[w.As]
		if c == nil {
			return fmt.Errorf("no call %s", w.As)
		}
		if err := c.wait(limit); err != nil {
			return err
		}
		return judge(c, c.step)
	case "control":
		u, err := rr.needUI()
		if err != nil {
			return err
		}
		return u.waitControl(w.In, cmp.Or(w.Role, roleButton), w.Name, w.Gone, limit)
	case "text":
		u, err := rr.needUI()
		if err != nil {
			return err
		}
		last := ""
		ok, err := until(limit, func() (bool, error) {
			rows, out, err := u.dump()
			if err != nil {
				return false, nil // A new window can have no tree for a moment.
			}
			last = out
			texts, _ := scopeTexts(rows, w.In)
			return hasText(texts, w.Contains), nil
		})
		if err != nil {
			return err
		}
		if !ok {
			rr.keep(fmt.Sprintf("step-%02d.ax", n), []byte(last))
			return fmt.Errorf("no text %q in %s after %s", w.Contains, w.In, Duration(limit))
		}
		return nil
	case "report", "audit":
		match, err := matchOf(w.Match)
		if err != nil {
			return err
		}
		ok, err := poll(limit, func() (bool, error) {
			if w.For == "audit" {
				lines, err := rr.auditLines()
				for _, line := range lines {
					if subset(match, line.obj) {
						return true, nil
					}
				}
				return false, err
			}
			lines, err := rr.serverLines()
			for _, line := range lines {
				if reportMatch(line, match) {
					return true, nil
				}
			}
			return false, err
		})
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("no %s line with %s after %s", w.For, w.Match, Duration(limit))
		}
		return nil
	case "ms":
		time.Sleep(time.Duration(w.MS) * time.Millisecond)
		return nil
	}
	return fmt.Errorf("unknown wait form %q", w.For)
}

// hasText reports whether one of the texts has the part.
func hasText(texts []string, part string) bool {
	return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, part) })
}

// auditLines returns the audit lines of the row. The ready loop of the runner sends
// its browser_status calls as the client gate-ready, after the marks of the row (on
// an unpaired home before them) and again after a chrome_start. They are no calls of
// the row, so they do not count:
// a cdp check would need a list for them, and an absent check could meet them. The
// file audit.jsonl of the row folder keeps them, and so does pairs: "run".
func (rr *rowRun) auditLines() ([]auditLine, error) {
	all, err := auditLines(rr.h.auditFile(), rr.marks.audit)
	var lines []auditLine
	for _, line := range all {
		if line.obj["client"] != readyClient {
			lines = append(lines, line)
		}
	}
	return lines, err
}

// serverLines returns the lines of the server log of the row.
func (rr *rowRun) serverLines() ([]serverLine, error) {
	return serverLines(rr.serverLog(), rr.marks.server)
}

// tapLines returns the tap lines of the row. It fails when the tap did not report.
func (rr *rowRun) tapLines() ([]map[string]any, error) {
	lines, err := rr.serverLines()
	if err != nil {
		return nil, err
	}
	return rr.tapOf(lines)
}

// tapOf returns the tap lines among lines, the server lines of the row. The start line
// counts from the tap mark, which is before the server mark only on an unpaired home,
// so the lines of its pairing stay outside the result.
func (rr *rowRun) tapOf(lines []serverLine) ([]map[string]any, error) {
	since := lines
	if rr.marks.tap < rr.marks.server {
		var err error
		if since, err = serverLines(rr.serverLog(), rr.marks.tap); err != nil {
			return nil, err
		}
	}
	if !slices.ContainsFunc(since, func(line serverLine) bool { return line.Tap["kind"] == "start" }) {
		return nil, errTapSilent
	}
	return tapLines(lines), nil
}

// saveStep keeps one value for a later step.
func (rr *rowRun) saveStep(s *SaveStep) error {
	var from any
	switch s.From {
	case fromTap, fromAudit:
		match, err := matchOf(s.Match)
		if err != nil {
			return err
		}
		// The last line of the row that matches.
		var objs []map[string]any
		if s.From == fromTap {
			if objs, err = rr.tapLines(); err != nil {
				return err
			}
		} else {
			lines, err := rr.auditLines()
			if err != nil {
				return err
			}
			for _, line := range lines {
				objs = append(objs, line.obj)
			}
		}
		for _, obj := range objs {
			if subset(match, obj) {
				from = obj
			}
		}
		if from == nil {
			return fmt.Errorf("no %s line with %s", s.From, s.Match)
		}
	default:
		if c := rr.calls[s.From]; c != nil {
			switch {
			case !c.isDone() || c.gone:
				return fmt.Errorf("the call %s has no reply", s.From)
			case c.block == nil:
				return fmt.Errorf("the text block of the call %s is no JSON: %s", s.From, clip(c.text, 300))
			}
			from = c.block
		} else if out, ok := rr.cmds[s.From]; ok {
			from = out
		} else {
			return fmt.Errorf("no call and no cmd %s", s.From)
		}
	}
	v, ok := pick(from, s.Path)
	if !ok {
		return fmt.Errorf("no %s in %s", s.Path, s.From)
	}
	rr.sc.set(s.Name, toMillis(s.From, s.Path, v))
	return nil
}

// cmdStep runs one command with no shell, from the repository root, and judges its
// exit code and its output. The output goes to cmd-<nn>.out, or for a cleanup step to
// cleanup-<nn>.out. A program with the base name of an lba passes gateProgram first,
// and a refused program does not run.
func (rr *rowRun) cmdStep(n int, c *CmdStep) error {
	if isLba(filepath.Base(c.Argv[0])) {
		if _, err := rr.gateProgram(c.Argv[0]); err != nil {
			return err
		}
	}
	limit := c.timeout()
	ctx, cancel := context.WithTimeout(rr.e.ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
	cmd.Dir = rr.e.repo
	// The entries of env come after the scratch variables, and os/exec keeps the last
	// value of a name, so an entry takes the place of a variable of the run.
	cmd.Env = rr.e.envOf(rr.h)
	for _, name := range slices.Sorted(maps.Keys(c.Env)) {
		cmd.Env = append(cmd.Env, name+"="+c.Env[name])
	}
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	file := fmt.Sprintf("cmd-%02d.out", n)
	if rr.inCleanup {
		file = fmt.Sprintf("cleanup-%02d.out", n)
	}
	rr.keep(file, out)
	code := 0
	var exit *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("%s did not end in %s", c.Argv[0], Duration(limit))
	case ctx.Err() != nil:
		return fmt.Errorf("%s: the run was stopped", c.Argv[0])
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		return err
	}
	text := string(out)
	if c.As != "" {
		rr.cmds[c.As] = map[string]any{"exit": float64(code), "out": text}
	}
	want := c.expect()
	if code != want.Exit {
		return fmt.Errorf("%s exited with %d, want %d, see %s", c.Argv[0], code, want.Exit, file)
	}
	for _, part := range want.Out {
		if !strings.Contains(text, part) {
			return fmt.Errorf("the output has no %q, see %s", part, file)
		}
	}
	for _, part := range want.NotOut {
		if strings.Contains(text, part) {
			return fmt.Errorf("the output has %q, see %s", part, file)
		}
	}
	return nil
}

// uiStep runs one act of a person on the scratch Chrome.
func (rr *rowRun) uiStep(s *UIStep) error {
	u, err := rr.needUI()
	if err != nil {
		return err
	}
	switch s.Do {
	case "click":
		return u.click(s.In, s.Role, s.Name)
	case "key":
		return u.key(s.Keys)
	case "panel_open":
		return u.panelOpen()
	case "panel_close":
		return u.panelClose()
	case "window_close":
		return u.windowClose(s.In == "chrome")
	case "tab_close":
		return u.tabClose(s.Name)
	case "user_tab", "user_window":
		mark := fileSize(rr.serverLog())
		open := u.userTab
		if s.Do == "user_window" {
			open = u.userWindow
		}
		if err := open(s.URL); err != nil {
			return err
		}
		if s.As == "" {
			return nil
		}
		return rr.newTab(s.As, mark)
	case "worker_stop":
		return u.workerStop()
	case "chrome_quit":
		return u.chromeEnd()
	case "chrome_start":
		if u.pid != 0 {
			return fmt.Errorf("the scratch Chrome %d still runs", u.pid)
		}
		link := rr.row.Chrome.links()
		if s.Link != nil {
			link = *s.Link
		}
		return rr.chromeStart(link)
	case "ungroup":
		return u.ungroup(s.Name)
	case "host_term":
		return u.hostTerm()
	}
	return fmt.Errorf("unknown do value %q", s.Do)
}

// newTab saves the id of the new tab of the person: the first created line of the tap
// after the key.
func (rr *rowRun) newTab(as string, mark int64) error {
	if _, err := rr.tapLines(); err != nil {
		return err
	}
	var tab any
	ok, err := poll(createWait, func() (bool, error) {
		lines, err := serverLines(rr.serverLog(), mark)
		for _, line := range lines {
			if line.Tap != nil && line.Tap["kind"] == "created" {
				tab = line.Tap["tab"]
				return true, nil
			}
		}
		return false, err
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("the tap reported no new tab in %s", Duration(createWait))
	}
	rr.sc.set(as, tab)
	return nil
}
