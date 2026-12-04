//go:build lbatest

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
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

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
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

	voidClientFailed     = "client_failed"
	voidEndpointFailed   = "endpoint_failed"
	voidChromeFailed     = "chrome_failed"
	voidDaemonStayed     = "daemon_stayed"
	voidModelMismatch    = "model_mismatch"
	voidPromptUnanswered = "prompt_unanswered"
	voidLookupFailed     = "lookup_failed"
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

func ptr[T any](v T) *T { return &v }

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

	voidText  string   // The text of a void with a detail, for the NOTE and VOID lines.
	causeLine string   // The CAUSE line of a fail (#360).
	measures  Measures // measures.json of the run (#361).
}

// evidence is what one run left, for judge.
type evidence struct {
	startErr     error
	timedOut     bool
	chromeFailed bool
	promptWait   bool // The last end line is a give-up at the time limit (#470).
	stayed       bool
	hasModel     bool
	hasServed    bool
	// The cause of a lookup source that gave no served model: lookup_failed, or
	// endpoint_failed with a refusal (#470).
	servedErr    string
	events       []event
	servedExpect *string
	limitTexts   []string
	t9Tool       string // The tool of the t9 check of a T9 task, or "".
	t9Ended      bool   // The audit file has an end line of that tool.
	stoppedCalls int
	checkErr     error
	calls        int      // calls of the counter: the start lines of the audit file.
	changed      []string // The keep files of the endpoint that the run changed.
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
// stopped, then the time limit, then the checks, then calls 0. The void tests have
// chrome_failed, then prompt_unanswered, and for a lookup source that gave no served
// model endpoint_failed when client.log has a refusal, else lookup_failed (#470). A run
// whose checks hold with no call in the audit file reached the page state without LBA:
// that is a false pass and the chain fault "the check holds and calls is 0" (#354), so
// it is a fail. served is the list of scanEvents.
func judge(e evidence, served []string) (result, voidReason string) {
	switch {
	case len(e.changed) > 0:
		return resultFail, "" // The run changed a file of the person: never void (#384).
	case e.stayed:
		return resultVoid, voidDaemonStayed
	case e.startErr != nil:
		return resultVoid, voidClientFailed
	case e.chromeFailed:
		return resultVoid, voidChromeFailed
	case e.promptWait:
		return resultVoid, voidPromptUnanswered
	}
	limitFail := false
	if e.hasModel {
		if !e.hasServed {
			return resultVoid, voidModelMismatch
		}
		if e.servedErr != "" {
			// The refusal explains the missing answer.
			if slices.ContainsFunc(e.events, func(ev event) bool { return ev.kind == evRefusal }) {
				return resultVoid, voidEndpointFailed
			}
			return resultVoid, voidLookupFailed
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

// runState is one run between the start of its folder and its record. A single run
// (runOne) and each run of a pair run (runPair) go through the same steps:
// prepareRun, startClient, waitClient, endClient, the cleanup (afterRun), copyLogs,
// the audit file, judgeRun, and writeRecord.
type runState struct {
	p           *planned
	id, dir     string
	work        string
	l           *launch
	ev          evidence
	serverMark  int64
	endpointLog string
	endMark     int64
	version     string
	cmd         *exec.Cmd
	logFile     *os.File
	devNull     *os.File
	st          *stopRef
	started     time.Time
	seconds     int
	exited      time.Time // When the client process ended.
	ended       time.Time // The last time that the runner saw the client or its lba mcp alive.
	fileErrs    map[int]error
	stayed      []int
	voidText    string // The text of a void with a detail (answer failed, no handover, a stale header, an audit line).
	runAudit    string
	keepBefore  map[string]string // The hash of each keep file of the endpoint before the client.
	sockBefore  map[string]bool   // The real profile: the live sockets before the client (#368).
	cutEnd      time.Time         // The real profile: the end of the audit cut, after the daemon check.
}

// auditClear is the audit check before a run: no audit file, and no socket of a live
// lba mcp (rule 1).
func (s *session) auditClear() error {
	audit, err := auditFile(s.root)
	if err != nil {
		return err
	}
	if _, err := os.Stat(audit); err == nil {
		return fmt.Errorf("the audit file %s exists before the run", audit)
	}
	if pids := liveDaemons(s.root, s.r.lba, ""); len(pids) > 0 {
		return fmt.Errorf("an lba mcp lives before the run: %v", pids)
	}
	return nil
}

// prepareRun makes the run folder, the home, the working directory, and the files of
// the template; writes tools.json for a task with needs; notes the marks of the
// server log and of the endpoint log; and runs the version command. It starts no
// client.
func (s *session) prepareRun(p *planned) (*runState, error) {
	r := s.r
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
			return nil, err
		}
	}
	vals := values{run: dir, lba: r.lba, bin: r.bin, root: s.root, chromeHome: s.home, port: s.port,
		pages: filepath.Join(r.repo, "test", "pages"), real: s.real}
	l, err := r.t.buildLaunch(p, vals, false)
	if err != nil {
		return nil, err
	}
	if err := l.writeFiles(); err != nil {
		return nil, err
	}
	// The tool list of the run, before the client starts, in a root of its own (#360).
	if len(p.task.Needs) > 0 {
		reply, _, err := listTools(r.toolsLba, filepath.Join(r.bin, "probe"), s.root, r.o.devTools, s.logf)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(dir, toolsFile), append(reply, '\n'), 0o600); err != nil {
			return nil, err
		}
	}
	rs := &runState{p: p, id: id, dir: dir, work: filepath.Join(dir, "work"), l: l}
	if l.endpoint != nil && l.endpoint.Log != "" {
		rs.endpointLog = homePath(l.endpoint.Log)
	}
	rs.serverMark, rs.endMark = fileSize(s.serverLog()), fileSize(rs.endpointLog)
	rs.ev = evidence{hasModel: p.cell.hasModel(), hasServed: l.served != nil,
		servedExpect: p.cell.ServedExpect, limitTexts: p.cell.LimitTexts}
	if l.endpoint != nil {
		rs.keepBefore = keepHashes(l.endpoint.Keep)
	}
	rs.version = firstLine(runVersion(l.version, l.clientEnv(), rs.work))
	rs.st = &stopRef{Argv: l.stop, Env: l.env, Dir: rs.work}
	return rs, nil
}

// startClient starts the client of a run in its own process group, with no terminal
// on its stdin and its working directory in $run/work, and adds its entry to clients
// of session.json. The check of a signal, the start, and the entry hold r.mu, so the
// signal handler either sees the client in its list or keeps it from starting. It
// returns false when a signal came first, and an error of the harness (no client.log)
// that is no fault of the client.
func (s *session) startClient(rs *runState) (bool, error) {
	r := s.r
	logFile, err := os.OpenFile(filepath.Join(rs.dir, "client.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return true, err
	}
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		logFile.Close()
		return true, err
	}
	rs.logFile, rs.devNull = logFile, devNull
	cmd := exec.Command(rs.l.argv[0], rs.l.argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = rs.work, rs.l.clientEnv(), devNull, logFile, logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	rs.cmd = cmd
	rs.started = time.Now()
	r.mu.Lock()
	if r.stop {
		r.mu.Unlock()
		logFile.Close()
		devNull.Close()
		return false, nil
	}
	if rs.ev.startErr = cmd.Start(); rs.ev.startErr == nil {
		pid := cmd.Process.Pid
		start, _ := scratch.RealProcs{}.Info(pid)
		s.addClient(clientRef{Pgid: pid, Pid: pid, Start: start, Home: filepath.Join(rs.dir, "home"), Cell: rs.p.cell.ID, Stop: rs.st})
	}
	r.mu.Unlock()
	if rs.ev.startErr != nil {
		fmt.Fprintf(logFile, "clientrun: the client did not start: %v\n", rs.ev.startErr)
	}
	return true, nil
}

// waitClient waits for the exit of the client, at most its limit, and then reads the
// file checks: the check file reads the file when the client ended, before any
// cleanup. A close of cancel stops the client before its limit: the run is void
// already (an answer failed), so it spends no more time.
func (s *session) waitClient(rs *runState, cancel <-chan struct{}) {
	// startClient set cmd, the two files, and started; startErr says whether the
	// process exists.
	if rs.ev.startErr == nil {
		rs.ev.timedOut = waitLimit(rs.cmd, time.Duration(rs.l.limit)*time.Second, cancel)
	}
	rs.exited = time.Now()
	rs.seconds = int(rs.exited.Sub(rs.started).Round(time.Second) / time.Second)
	rs.logFile.Close()
	rs.devNull.Close()
	rs.fileErrs = map[int]error{}
	for i, c := range rs.l.checks {
		if c.What == formFile {
			rs.fileErrs[i] = fileExists(c.Path)
		}
	}
}

// endClient runs the stop of the template, and then waits at most 10 s until no
// socket of a live lba mcp of the run stays. only limits the daemons to those of one
// client name (a pair run, where two clients share the root); "" takes each one.
func (s *session) endClient(rs *runState, only string) {
	var stopOut io.Writer = io.Discard
	if f, err := os.OpenFile(filepath.Join(rs.dir, "stop.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		defer f.Close()
		stopOut = f
	}
	if err := runStop(rs.st, stopOut); err != nil {
		fmt.Fprintf(stopOut, "clientrun: the stop exited with %v\n", err)
	}
	rs.ended = rs.exited
	daemons := func() []int { return liveDaemons(s.root, s.r.lba, only) }
	if s.real {
		// The socket folder of a release build also holds the daemons of the person:
		// only a new socket of m3c-<cell> counts (#368).
		daemons = func() []int { return realDaemons(rs.sockBefore, s.r.lba, realName(rs.p.cell.ID)) }
	}
	for end := time.Now().Add(daemonWait); ; time.Sleep(500 * time.Millisecond) {
		at := time.Now()
		if rs.stayed = daemons(); len(rs.stayed) == 0 || time.Now().After(end) {
			break
		}
		rs.ended = at // The lba mcp of the client still lived at this read.
	}
	rs.ev.stayed = len(rs.stayed) > 0
	if s.real {
		// The end lines of the open calls of a daemon come after its socket is gone: the
		// cut ends after its process ended, at most daemonWait later.
		for end := time.Now().Add(daemonWait); len(realProcs(s.r.lba, realName(rs.p.cell.ID))) > 0 && time.Now().Before(end); {
			time.Sleep(200 * time.Millisecond)
		}
	}
	rs.cutEnd = time.Now()
}

// copyLogs copies the new lines of the server log and of the endpoint log into the
// run folder.
func (s *session) copyLogs(rs *runState) error {
	if err := copyNewLines(s.serverLog(), rs.serverMark, filepath.Join(rs.dir, "server.log")); err != nil {
		return err
	}
	return copyNewLines(rs.endpointLog, rs.endMark, filepath.Join(rs.dir, "endpoint.log"))
}

// judgeRun runs the checks, the counter, and the result tests on the files of a run
// folder, and gives its record. It writes no file. verdictFail, if not empty, is the
// reason why the T25 verdict of a pair run did not pass: the record of the actor
// passes only with the verdict (pair.go).
func (s *session) judgeRun(rs *runState, verdictFail string) (*Record, outcome, error) {
	r := s.r
	p, l := rs.p, rs.l
	counts, err := auditcount.Count(rs.runAudit, "")
	if err != nil {
		return nil, outcome{}, fmt.Errorf("the counter: %v", err)
	}
	isT9 := p.task.Test == "T9" // The T9 rule of client-stopped calls and t9_next.
	var checkErrs []string
	for i, c := range l.checks {
		var err error
		switch c.What {
		case formReport:
			err = checkReport(filepath.Join(rs.dir, "server.log"), c.Match, c.Count)
		case formT9:
			err = checkT9(counts, c.Tool)
			if isT9 {
				tc := counts.Tools[c.Tool]
				rs.ev.t9Tool, rs.ev.t9Ended = c.Tool, tc.OK+tc.Failed > 0
			}
		case formFile:
			err = rs.fileErrs[i]
		}
		if err != nil {
			checkErrs = append(checkErrs, c.What+": "+err.Error())
		}
	}
	if verdictFail != "" {
		checkErrs = append(checkErrs, "t25 verdict: "+verdictFail)
	}
	if len(checkErrs) > 0 {
		rs.ev.checkErr = errors.New(strings.Join(checkErrs, "; "))
	}
	// A Chrome that stopped is void already; its text must not read as a page with no
	// widget.
	if s.chrome && !rs.ev.chromeFailed && rs.voidText == "" {
		if why := noHandover(p.task, rs.dir); why != "" {
			rs.ev.chromeFailed, rs.voidText = true, why
		}
	}
	// A lost browser or a prompt that waits at the time limit (#470), in each session:
	// the real profile has no pid test of a scratch Chrome.
	if !rs.ev.chromeFailed && rs.voidText == "" {
		switch reason, text := auditVoid(rs.runAudit, rs.ev.timedOut); reason {
		case voidChromeFailed:
			rs.ev.chromeFailed, rs.voidText = true, text
		case voidPromptUnanswered:
			rs.ev.promptWait, rs.voidText = true, text
		}
	}
	tpl, _ := r.t.template(p.cell.Client)
	calls := readCalls(filepath.Join(rs.dir, "client.log"), tpl.Calls)
	fake, stoppedCalls := countCalls(calls, counts)
	rs.ev.stoppedCalls, rs.ev.calls = stoppedCalls, counts.Calls
	if rs.ev.hasModel && rs.ev.hasServed {
		switch src := &l.served[0]; {
		case isLookup(l.served):
			if model, why := lookupServed(src, filepath.Join(rs.dir, "home")); why != "" {
				rs.ev.servedErr = why
			} else {
				rs.ev.events = []event{{kind: evAnswer, model: model}}
			}
			// The refusals of the endpoint in client.log, after the answer (#470). No
			// served sources: the lookup source would read client.log as answers.
			rs.ev.events = append(rs.ev.events, readEvents(filepath.Join(rs.dir, "client.log"), &Endpoint{Refusal: l.endpoint.Refusal}, nil)...)
		case src.From == fromEndpoint:
			rs.ev.events = readEvents(filepath.Join(rs.dir, "endpoint.log"), l.endpoint, l.served)
		default:
			rs.ev.events = readEvents(filepath.Join(rs.dir, "client.log"), l.endpoint, l.served)
		}
	}
	var o outcome
	// The keep files of the endpoint (#384): only their hashes are printed.
	if l.endpoint != nil {
		after := keepHashes(l.endpoint.Keep)
		for _, k := range l.endpoint.Keep {
			if b, a := rs.keepBefore[k], after[k]; b != a {
				rs.ev.changed = append(rs.ev.changed, k)
				o.faults = append(o.faults, fmt.Sprintf("the run changed %s (sha256 %s before, %s after)", k, b, a))
			}
		}
		if len(rs.ev.changed) > 0 {
			keepErr := errors.New("keep: the run changed " + strings.Join(rs.ev.changed, ", "))
			rs.ev.checkErr = errors.Join(rs.ev.checkErr, keepErr)
		}
	}
	endpointErr, served := scanEvents(rs.ev.events)
	result, voidReason := judge(rs.ev, served)

	rec := &Record{RunID: rs.id, Cell: p.cell.ID, Client: p.cell.Client, ClientVersion: rs.version, Mode: p.mode,
		ModelAsked: p.cell.Model, ModelServed: strings.Join(served, ","), Task: p.task.ID, Result: result,
		Success: result == resultPass, TimedOut: rs.ev.timedOut, Calls: counts.Calls, Loops: counts.Loops,
		BadArgs: counts.BadArgs, RepeatedFailure: counts.RepeatedFailure, FakeCalls: fake,
		ClientStoppedCalls: stoppedCalls, Seconds: rs.seconds}
	o.stayed = rs.ev.stayed
	// The measures of the run (#361): from the files of the run folder only.
	rm := measureRun(rs.dir, rs.id, p.task.Test, tpl, filepath.Join(r.repo, "test", "pages"))
	rec.ResultBytes, rec.ContextTokens, o.measures = rm.resultBytes, rm.contextTokens, rm.m
	switch result {
	case resultFail:
		cause, reason, err := causeOf(rec, p.task, rs.dir)
		if err != nil {
			return nil, outcome{}, fmt.Errorf("the cause: %v", err)
		}
		rec.Cause = ptr(cause)
		o.causeLine = causeText(rs.id, cause, reason)
	case resultVoid:
		rec.VoidReason = ptr(voidReason)
		switch voidReason {
		case voidChromeFailed, voidPromptUnanswered:
			o.voidText = rs.voidText
		case voidLookupFailed, voidEndpointFailed:
			// For endpoint_failed, the cause of a lookup that gave no model, or "".
			o.voidText = rs.ev.servedErr
		}
	}
	if endpointErr != "" {
		rec.EndpointError = ptr(endpointErr)
	}
	if isT9 && counts.T9 != nil {
		rec.T9Next = ptr(counts.T9.Next)
	}
	if result != resultVoid {
		if rs.ev.checkErr == nil && counts.Calls == 0 {
			o.faults = append(o.faults, "the check holds and calls is 0")
		}
		if n := startLines(rs.runAudit); n != counts.Calls {
			o.faults = append(o.faults, fmt.Sprintf("calls is %d and the audit file has %d start lines", counts.Calls, n))
		}
	}
	return rec, o, nil
}

// writeRecord writes record.json and measures.json, and prints the lines of the run.
func (s *session) writeRecord(rs *runState, rec *Record, o outcome) error {
	r := s.r
	if err := writeJSON(filepath.Join(rs.dir, "record.json"), rec); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(rs.dir, measuresFile), o.measures); err != nil {
		return err
	}
	for _, f := range o.faults {
		r.printf("FAIL %s: %s", rs.id, f)
	}
	r.printf("RUN %s %s calls=%d seconds=%d", rs.id, rec.Result, rec.Calls, rec.Seconds)
	switch {
	case rec.Result == resultVoid && o.voidText != "":
		r.printf("NOTE %s: void, %s: %s", rs.id, *rec.VoidReason, o.voidText)
	case rec.Result == resultVoid:
		r.printf("NOTE %s: void, %s", rs.id, *rec.VoidReason)
	case rs.ev.checkErr != nil:
		r.printf("NOTE %s: %v", rs.id, rs.ev.checkErr)
	}
	if o.causeLine != "" {
		r.printf("%s", o.causeLine)
	}
	return nil
}

// writeJSON writes v as indented JSON with a final newline, mode 0600.
func writeJSON(file string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o600)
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
	if !s.real { // The real audit file and socket folder are those of the person (rule 8 of #368).
		if err := s.auditClear(); err != nil {
			return nil, outcome{harness: err}
		}
	}
	rs, err := s.prepareRun(p)
	if err != nil {
		return nil, outcome{harness: err}
	}
	if s.real {
		rs.sockBefore = realSockets()
	}
	var w *watcher
	if s.chrome {
		// The window before the client starts: no group of an earlier run (ruling R8).
		if out, _, err := s.uidrive("list"); err == nil {
			_ = os.WriteFile(filepath.Join(rs.dir, "window.ax"), []byte(out), 0o600)
		}
		// The answers of a person (#360): the watcher reads the window while the
		// client lives.
		w = s.newWatcher(rs.dir, p.task.Answers, false)
		w.start()
	}
	if ok, err := s.startClient(rs); !ok || err != nil {
		w.stop()
		if err != nil {
			return nil, outcome{harness: err}
		}
		return nil, outcome{cut: true}
	}
	s.waitClient(rs, w.cancel())
	w.stop()
	if r.stopping() {
		return nil, outcome{cut: true}
	}
	if w != nil && w.failText != "" {
		rs.ev.chromeFailed, rs.voidText = true, w.failText
	}
	if s.chrome && s.chromeAlive() != s.chromePid {
		rs.ev.chromeFailed = true
	}
	s.chromeUsed = true

	s.endClient(rs, "")
	if r.stopping() {
		return nil, outcome{cut: true}
	}
	if rs.ev.stayed {
		r.printf("FAIL %s: lba mcp %d stays after the run", rs.id, rs.stayed[0])
	}
	// A failure of the harness from here on keeps the daemon that stayed, so the call
	// still stops as rule 1 says.
	harnessFail := func(err error) (*Record, outcome) {
		return nil, outcome{harness: err, stayed: rs.ev.stayed}
	}
	if err := s.afterRun(rs); err != nil {
		return harnessFail(err)
	}

	// The logs of the run, and the audit file.
	if err := s.copyLogs(rs); err != nil {
		return harnessFail(err)
	}
	rs.runAudit = filepath.Join(rs.dir, "audit.jsonl")
	if s.real {
		// The audit cut: read only, the lines of m3c-<cell> from the start of the client
		// to the end of the daemon check (rule 8 of #368).
		src, err := realAudit()
		if err == nil {
			err = cutAudit(src, rs.runAudit, realName(p.cell.ID), rs.started, rs.cutEnd)
		}
		if err != nil {
			return harnessFail(fmt.Errorf("the audit cut: %v", err))
		}
	} else if err := moveAudit(s.root, rs.runAudit); err != nil {
		return harnessFail(err)
	}
	if rs.cmd != nil && rs.cmd.Process != nil {
		s.dropClient(rs.cmd.Process.Pid) // The stop of its template ran.
	}
	rec, o, err := s.judgeRun(rs, "")
	if err != nil {
		return harnessFail(err)
	}
	if err := s.writeRecord(rs, rec, o); err != nil {
		return harnessFail(err)
	}
	return rec, o
}

// afterRun is the cleanup after the clients of a run and their lba mcp ended, and
// after the file checks: a download prompt gets Decline, and the downloads go.
func (s *session) afterRun(rs *runState) error {
	n, err := s.cleanup(rs.dir)
	if err != nil {
		return fmt.Errorf("the cleanup: %v", err)
	}
	if n > 0 {
		s.r.printf("NOTE %s: the cleanup removed %d files from %s, which is now empty", rs.id, n, filepath.Join(s.home, "Downloads"))
	}
	return nil
}

// noHandover is the void test of a CAPTCHA task whose page showed no widget: the
// task needs hand_over, the server log of the run has a load report of the page of
// the task, and the run has no proof that LBA started a handover. The usual cause is
// no internet, so it is no model error. A proof comes from LBA, not from a call of the
// model: a handover line in answers.jsonl, or in audit.jsonl an end line with
// user_has_control or an end line of hand_over with the code ok. The watcher reads the
// window only each 500 ms or more, so a client that ends just after the alert opens
// leaves no answers.jsonl, and the end line is the proof (#431). A start line is only
// the call of the model: a hand_over that ended with an error started nothing, and on
// a page with no widget wait_for with until user_done is met at once (#434).
// handoverSign, the test of the cause, still counts the start lines: the cause asks
// what the model did, and this test asks what LBA did.
func noHandover(task *Task, dir string) string {
	if !slices.Contains(task.Needs, "hand_over") {
		return ""
	}
	page := reportPage(task)
	if page == "" {
		return ""
	}
	if checkReport(filepath.Join(dir, "server.log"), map[string]any{"page": page, "ev": "load"}, nil) != nil {
		return ""
	}
	if slices.ContainsFunc(readAnswers(dir), func(l answerLine) bool { return l.Prompt == kindHandover }) {
		return ""
	}
	lines, _ := readAuditLines(filepath.Join(dir, "audit.jsonl"))
	if slices.ContainsFunc(lines, func(l auditLine) bool {
		return l.Event == audit.EventEnd && (l.Code == string(proto.CodeUserHasControl) ||
			(l.Tool == "hand_over" && l.Code == audit.CodeOK))
	}) {
		return ""
	}
	return "no handover started"
}

// reportPage is the page key of the first report check of a task.
func reportPage(task *Task) string {
	for _, c := range task.checks {
		if page, ok := c.Match["page"].(string); ok && c.What == formReport {
			return page
		}
	}
	return ""
}

// waitLimit waits for the exit of the client, at most limit. At the limit, or when
// cancel closes, it sends SIGTERM to the process group, and SIGKILL after 10 seconds.
// It reports whether the limit came. cancel can be nil.
func waitLimit(cmd *exec.Cmd, limit time.Duration, cancel <-chan struct{}) bool {
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	timedOut := false
	select {
	case <-done:
		return false
	case <-time.After(limit):
		timedOut = true
	case <-cancel:
	}
	pgid := cmd.Process.Pid
	termThenKill(done, func(sig syscall.Signal) { _ = syscall.Kill(-pgid, sig) })
	return timedOut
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
// keepHashes gives the first 12 hex digits of the sha256 of each file, or "none" for
// a file that cannot be read.
func keepHashes(files []string) map[string]string {
	hashes := map[string]string{}
	for _, k := range files {
		data, err := os.ReadFile(homePath(k))
		if err != nil {
			hashes[k] = "none"
			continue
		}
		hashes[k] = fmt.Sprintf("%x", sha256.Sum256(data))[:12]
	}
	return hashes
}

func homePath(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return p
}
