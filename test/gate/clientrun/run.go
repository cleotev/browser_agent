//go:build lbatest

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/test/gate/auditcount"
	"github.com/cleotev/browser_agent/test/gate/scratch"
)

// This file runs one client for one task and writes its record: the steps of "One
// run" (test/README.md, "test/gate/clientrun"), the void rule (plan 5.2, rule 3), the
// served model (plan 5.3, CC2), and the calls that the client stopped (rule 4).

const (
	versionLimit   = 30 * time.Second
	daemonWait     = 10 * time.Second // A socket of a live lba mcp after the stop: daemon_stayed.
	endpointErrMax = 300              // The cut of endpoint_error, in characters.
)

// The results and the void reasons of a record (plan 5.1, 7.4).
const (
	resultPass          = "pass"
	resultFail          = "fail"
	resultVoid          = "void"
	resultClientStopped = "client_stopped"

	causeModelError = "model_error"

	voidClientFailed   = "client_failed"
	voidEndpointFailed = "endpoint_failed"
	voidChromeFailed   = "chrome_failed"
	voidDaemonStayed   = "daemon_stayed"
	voidModelMismatch  = "model_mismatch"
)

// Record is record.json of a run, with the keys of plan 5.1 in their order.
type Record struct {
	RunID              string  `json:"run_id"`
	Cell               string  `json:"cell"`
	Client             string  `json:"client"`
	ClientVersion      string  `json:"client_version"`
	Mode               string  `json:"mode"`
	ModelAsked         string  `json:"model_asked"`
	ModelServed        string  `json:"model_served"`
	Task               string  `json:"task"`
	Result             string  `json:"result"`
	Success            bool    `json:"success"`
	Cause              *string `json:"cause"`
	VoidReason         *string `json:"void_reason"`
	TimedOut           bool    `json:"timed_out"`
	Calls              int     `json:"calls"`
	Loops              int     `json:"loops"`
	BadArgs            int     `json:"bad_args"`
	RepeatedFailure    int     `json:"repeated_failure"`
	FakeCalls          int     `json:"fake_calls"`
	ClientStoppedCalls int     `json:"client_stopped_calls"`
	T9Next             *string `json:"t9_next"`
	EndpointError      *string `json:"endpoint_error"`
	ResultBytes        *int    `json:"result_bytes"`
	ContextTokens      *int    `json:"context_tokens"`
	Seconds            int     `json:"seconds"`
}

// recordKeys are the JSON keys of the record.
func recordKeys() []string {
	var keys []string
	t := reflect.TypeOf(Record{})
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		keys = append(keys, name)
	}
	return keys
}

func ptr(s string) *string { return &s }

// runID is <UTC time>-<cell>-<task>-<mode>-r<n>.
func runID(at time.Time, p *planned) string {
	return fmt.Sprintf("%s-%s-%s-%s-r%d", stamp(at), p.cell.ID, p.task.ID, p.mode, p.n)
}

// outcome is what a run gives besides its record.
type outcome struct {
	faults  []string // The count faults of "Chain faults".
	stayed  bool     // A daemon stayed: the call stops (rule 1).
	harness error    // A failure of the harness: no record, and the call stops.
	cut     bool     // A signal cut the run: no record.
}

// evidence is what one run left, for judge.
type evidence struct {
	startErr     error
	timedOut     bool
	chromeFailed bool
	stayed       bool
	hasModel     bool
	hasServed    bool
	events       []event
	servedExpect *string
	limitTexts   []string
	t9Tool       string // The tool of the t9 check of a T9 task, or "".
	t9Ended      bool   // The audit file has an end line of that tool.
	stoppedCalls int
	checkErr     error
	calls        int // calls of the counter: the start lines of the audit file.
}

// scanEvents returns the first refusal line of the endpoint, cut to endpointErrMax
// characters, and each served model in the order of the events.
func scanEvents(events []event) (endpointErr string, served []string) {
	for _, ev := range events {
		if ev.kind == evRefusal && endpointErr == "" {
			endpointErr = cutText(ev.line, endpointErrMax)
		}
		if ev.kind == evAnswer && !slices.Contains(served, ev.model) {
			served = append(served, ev.model)
		}
	}
	return endpointErr, served
}

// judge gives the result of a run: the void tests first (ruling R23), then a limit
// refusal after a served answer (ruling R3), then the T9 rule of calls that the client
// stopped, then the time limit, then the checks, then calls 0. A run whose checks hold
// with no call in the audit file reached the page state without LBA: that is a false
// pass and the chain fault "the check holds and calls is 0" (#354), so it is a fail.
// served is the list of scanEvents.
func judge(e evidence, served []string) (result, voidReason string) {
	switch {
	case e.stayed:
		return resultVoid, voidDaemonStayed
	case e.startErr != nil:
		return resultVoid, voidClientFailed
	case e.chromeFailed:
		return resultVoid, voidChromeFailed
	}
	limitFail := false
	if e.hasModel {
		if !e.hasServed {
			return resultVoid, voidModelMismatch
		}
		first := slices.IndexFunc(e.events, func(ev event) bool { return ev.kind == evAnswer })
		if first < 0 {
			if len(e.events) == 0 {
				return resultVoid, voidClientFailed
			}
			return resultVoid, voidEndpointFailed
		}
		for i, ev := range e.events {
			if ev.kind != evRefusal {
				continue
			}
			if i < first || !isLimit(ev, e.limitTexts) {
				return resultVoid, voidEndpointFailed
			}
			limitFail = true
		}
		if e.servedExpect == nil || len(served) != 1 || served[0] != *e.servedExpect {
			return resultVoid, voidModelMismatch
		}
	}
	switch {
	case limitFail:
		return resultFail, ""
	case e.t9Tool != "" && !e.t9Ended && e.stoppedCalls > 0:
		return resultClientStopped, ""
	case e.timedOut, e.checkErr != nil, e.calls == 0:
		return resultFail, ""
	}
	return resultPass, ""
}

// isLimit reports whether a refusal is one for a context or memory limit: an HTTP
// 4xx whose line has a text of limit_texts, or with no text 400 or 413 (ruling R23).
func isLimit(ev event, texts []string) bool {
	if ev.status < 400 || ev.status > 499 {
		return false
	}
	if len(texts) == 0 {
		return ev.status == 400 || ev.status == 413
	}
	for _, t := range texts {
		if strings.Contains(ev.line, t) {
			return true
		}
	}
	return false
}

// cutText cuts a text to n characters.
func cutText(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// runOne runs one planned run on the session and writes its record.
func (s *session) runOne(p *planned) (*Record, outcome) {
	r := s.r
	// The Chrome of the run: a new start after a run, or after a Chrome that stopped.
	if s.chrome {
		if s.chromeUsed || s.chromeAlive() != s.chromePid {
			if err := s.restartChrome(); err != nil {
				return nil, outcome{harness: fmt.Errorf("the restart of Chrome: %v", err)}
			}
		}
	}

	// The audit checks: no audit file, and no socket of a live lba mcp (rule 1).
	audit, err := auditFile(s.root)
	if err != nil {
		return nil, outcome{harness: err}
	}
	if _, err := os.Stat(audit); err == nil {
		return nil, outcome{harness: fmt.Errorf("the audit file %s exists before the run", audit)}
	}
	if pids := liveDaemons(s.root, r.lba); len(pids) > 0 {
		return nil, outcome{harness: fmt.Errorf("an lba mcp lives before the run: %v", pids)}
	}

	// The run folder, the home, the working directory, and the files.
	at := time.Now()
	id := runID(at, p)
	dir := filepath.Join(s.m3, id)
	for {
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(time.Second)
		at = time.Now()
		id = runID(at, p)
		dir = filepath.Join(s.m3, id)
	}
	for _, d := range []string{dir, filepath.Join(dir, "home"), filepath.Join(dir, "work")} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return nil, outcome{harness: err}
		}
	}
	vals := values{run: dir, lba: r.lba, bin: r.bin, root: s.root, chromeHome: s.home, port: s.port,
		pages: filepath.Join(r.repo, "test", "pages")}
	l, err := r.t.buildLaunch(p, vals, false)
	if err != nil {
		return nil, outcome{harness: err}
	}
	if err := l.writeFiles(); err != nil {
		return nil, outcome{harness: err}
	}
	work := filepath.Join(dir, "work")
	endpointLog := ""
	if l.endpoint != nil && l.endpoint.Log != "" {
		endpointLog = homePath(l.endpoint.Log)
	}
	serverMark, endpointMark := fileSize(s.serverLog()), fileSize(endpointLog)
	if s.chrome {
		// The window before the client starts: no group of an earlier run (ruling R8).
		if out, _, err := s.uidrive("list"); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "window.ax"), []byte(out), 0o600)
		}
	}

	// The version, and the client in its own process group, with no terminal on its
	// stdin and its working directory in $run/work.
	env := l.clientEnv()
	version := firstLine(runVersion(l.version, env, work))
	logFile, err := os.OpenFile(filepath.Join(dir, "client.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, outcome{harness: err}
	}
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		logFile.Close()
		return nil, outcome{harness: err}
	}
	cmd := exec.Command(l.argv[0], l.argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = work, env, devNull, logFile, logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	ev := evidence{hasModel: p.cell.hasModel(), hasServed: l.served != nil,
		servedExpect: p.cell.ServedExpect, limitTexts: p.cell.LimitTexts}
	started := time.Now()
	st := &stopRef{Argv: l.stop, Env: l.env, Dir: work}
	// The check of a signal, the start, and the entry in session.json hold r.mu, so the
	// signal handler either sees the client in its list or keeps it from starting.
	r.mu.Lock()
	if r.stop {
		r.mu.Unlock()
		logFile.Close()
		devNull.Close()
		return nil, outcome{cut: true}
	}
	if ev.startErr = cmd.Start(); ev.startErr == nil {
		pid := cmd.Process.Pid
		start, _ := scratch.RealProcs{}.Info(pid)
		s.addClient(clientRef{Pgid: pid, Pid: pid, Start: start, Home: filepath.Join(dir, "home"), Cell: p.cell.ID, Stop: st})
	}
	r.mu.Unlock()
	if ev.startErr == nil {
		ev.timedOut = waitLimit(cmd, time.Duration(l.limit)*time.Second)
	} else {
		fmt.Fprintf(logFile, "clientrun: the client did not start: %v\n", ev.startErr)
	}
	seconds := int(time.Since(started).Round(time.Second) / time.Second)
	logFile.Close()
	devNull.Close()
	if r.stopping() {
		return nil, outcome{cut: true}
	}

	// The file checks read the file when the client ended, before any cleanup.
	fileErrs := map[int]error{}
	for i, c := range l.checks {
		if c.What == formFile {
			fileErrs[i] = fileExists(c.Path)
		}
	}
	if s.chrome && s.chromeAlive() != s.chromePid {
		ev.chromeFailed = true
	}
	s.chromeUsed = true

	// The stop of the template, then no socket of a live lba mcp after 10 s.
	var stopOut io.Writer = io.Discard
	if f, err := os.OpenFile(filepath.Join(dir, "stop.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		defer f.Close()
		stopOut = f
	}
	if err := runStop(st, stopOut); err != nil {
		fmt.Fprintf(stopOut, "clientrun: the stop exited with %v\n", err)
	}
	var stayed []int
	for end := time.Now().Add(daemonWait); ; time.Sleep(500 * time.Millisecond) {
		if stayed = liveDaemons(s.root, r.lba); len(stayed) == 0 || time.Now().After(end) {
			break
		}
	}
	ev.stayed = len(stayed) > 0
	if r.stopping() {
		return nil, outcome{cut: true}
	}
	if ev.stayed {
		r.printf("FAIL %s: lba mcp %d stays after the run", id, stayed[0])
	}
	// A failure of the harness from here on keeps the daemon that stayed, so the call
	// still stops as rule 1 says.
	harnessFail := func(err error) (*Record, outcome) {
		return nil, outcome{harness: err, stayed: ev.stayed}
	}

	// The logs of the run, and the audit file.
	if err := copyNewLines(s.serverLog(), serverMark, filepath.Join(dir, "server.log")); err != nil {
		return harnessFail(err)
	}
	if err := copyNewLines(endpointLog, endpointMark, filepath.Join(dir, "endpoint.log")); err != nil {
		return harnessFail(err)
	}
	runAudit := filepath.Join(dir, "audit.jsonl")
	if err := moveAudit(s.root, runAudit); err != nil {
		return harnessFail(err)
	}
	if cmd.Process != nil {
		s.dropClient(cmd.Process.Pid) // The stop of its template ran.
	}

	// The checks, the counter, and the record.
	counts, err := auditcount.Count(runAudit, "")
	if err != nil {
		return harnessFail(fmt.Errorf("the counter: %v", err))
	}
	isT9 := p.task.Test == "T9" // The T9 rule of client-stopped calls and t9_next.
	var checkErrs []string
	for i, c := range l.checks {
		var err error
		switch c.What {
		case formReport:
			err = checkReport(filepath.Join(dir, "server.log"), c.Match, c.Count)
		case formT9:
			err = checkT9(counts, c.Tool)
			if isT9 {
				tc := counts.Tools[c.Tool]
				ev.t9Tool, ev.t9Ended = c.Tool, tc.OK+tc.Failed > 0
			}
		case formFile:
			err = fileErrs[i]
		}
		if err != nil {
			checkErrs = append(checkErrs, c.What+": "+err.Error())
		}
	}
	if len(checkErrs) > 0 {
		ev.checkErr = errors.New(strings.Join(checkErrs, "; "))
	}
	tpl, _ := r.t.template(p.cell.Client)
	calls := readCalls(filepath.Join(dir, "client.log"), tpl.Calls)
	fake, stoppedCalls := countCalls(calls, counts)
	ev.stoppedCalls, ev.calls = stoppedCalls, counts.Calls
	if ev.hasModel && ev.hasServed {
		from := filepath.Join(dir, "client.log")
		if l.served[0].From == fromEndpoint {
			from = filepath.Join(dir, "endpoint.log")
		}
		ev.events = readEvents(from, l.endpoint, l.served)
	}
	endpointErr, served := scanEvents(ev.events)
	result, voidReason := judge(ev, served)

	rec := &Record{RunID: id, Cell: p.cell.ID, Client: p.cell.Client, ClientVersion: version, Mode: p.mode,
		ModelAsked: p.cell.Model, ModelServed: strings.Join(served, ","), Task: p.task.ID, Result: result,
		Success: result == resultPass, TimedOut: ev.timedOut, Calls: counts.Calls, Loops: counts.Loops,
		BadArgs: counts.BadArgs, RepeatedFailure: counts.RepeatedFailure, FakeCalls: fake,
		ClientStoppedCalls: stoppedCalls, Seconds: seconds}
	switch result {
	case resultFail:
		rec.Cause = ptr(causeModelError)
	case resultVoid:
		rec.VoidReason = ptr(voidReason)
	}
	if endpointErr != "" {
		rec.EndpointError = ptr(endpointErr)
	}
	if isT9 && counts.T9 != nil {
		rec.T9Next = ptr(counts.T9.Next)
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return harnessFail(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "record.json"), append(data, '\n'), 0o600); err != nil {
		return harnessFail(err)
	}

	var o outcome
	o.stayed = ev.stayed
	if result != resultVoid {
		if ev.checkErr == nil && counts.Calls == 0 {
			o.faults = append(o.faults, "the check holds and calls is 0")
		}
		if n := startLines(runAudit); n != counts.Calls {
			o.faults = append(o.faults, fmt.Sprintf("calls is %d and the audit file has %d start lines", counts.Calls, n))
		}
	}
	for _, f := range o.faults {
		r.printf("FAIL %s: %s", id, f)
	}
	r.printf("RUN %s %s calls=%d seconds=%d", id, result, rec.Calls, seconds)
	switch {
	case result == resultVoid:
		r.printf("NOTE %s: void, %s", id, voidReason)
	case ev.checkErr != nil:
		r.printf("NOTE %s: %v", id, ev.checkErr)
	}
	return rec, o
}

// waitLimit waits for the exit of the client, at most limit. At the limit it sends
// SIGTERM to the process group, and SIGKILL after 10 seconds. It reports whether the
// limit came.
func waitLimit(cmd *exec.Cmd, limit time.Duration) bool {
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
		return false
	case <-time.After(limit):
	}
	pgid := cmd.Process.Pid
	termThenKill(done, func(sig syscall.Signal) { _ = syscall.Kill(-pgid, sig) })
	return true
}

// runVersion runs the version command of a template and returns its output.
func runVersion(argv []string, env []string, dir string) string {
	if len(argv) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), versionLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env, cmd.Dir = env, dir
	out, _ := cmd.Output()
	return string(out)
}

func firstLine(s string) string {
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			return line
		}
	}
	return ""
}

// homePath puts the home of the runner in the place of a leading ~/.
func homePath(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return p
}
