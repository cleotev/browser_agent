// Command probe drives an MCP server over stdio with raw JSON lines. It runs a
// call list and prints one JSON object per line for each result, so shell
// scripts and tests can read what the server did. It keeps the reply bytes: an
// SDK client would hide the verbatim text, malformed calls, and key order.
//
// The probe reports and does not judge. A tool error or a JSON-RPC error is a
// result like any other.
//
// Usage: probe [flags] -- <command> [args...]
//
// Exit codes: 0 if every step has a reply or the requested kill or stdin close
// took effect, 1 if a step has no reply, a line is bad, or the child does not
// start, and 2 for bad usage or a bad list, before the child starts.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

const (
	defaultProtocolVersion = "2025-11-25"

	// outputGrace is how long the reader runs after the child exits. Longer
	// than this, a grandchild holds stdout, and a launched Chrome can be one.
	outputGrace = 2 * time.Second
	// stderrGrace bounds the stderr copy after the child exits.
	stderrGrace = 500 * time.Millisecond
	// filePoll is the check interval of a wait_file step.
	filePoll = 5 * time.Millisecond
)

// Status values of an output line.
const (
	statusResult    = "result"
	statusRPCError  = "rpc_error"
	statusNoReply   = "no_reply"
	statusChildExit = "child_exit"
	statusSkipped   = "skipped"
	statusBadRef    = "bad_ref"
	statusSent      = "sent"
	statusWaiting   = "waiting"
	statusResumed   = "resumed"
)

// Kinds of an output line with no step.
const (
	kindUnmatched = "unmatched"
	kindBadLine   = "bad_line"
	kindEnd       = "end"
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

type options struct {
	calls           string
	clientName      string
	protocolVersion string
	noInitialize    bool
	callTimeout     time.Duration
	killAfter       int
	closeStdinAfter int
	exitWait        time.Duration
	command         []string
}

func parseOptions(args []string, stderr io.Writer) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: probe [flags] -- <command> [args...]")
		fs.PrintDefaults()
	}
	fs.StringVar(&o.calls, "calls", "-", "call list file, - for stdin")
	fs.StringVar(&o.clientName, "client-name", "lba-probe", "clientInfo.name")
	fs.StringVar(&o.protocolVersion, "protocol-version", defaultProtocolVersion, "version sent in initialize")
	fs.BoolVar(&o.noInitialize, "no-initialize", false, "skip the handshake")
	fs.DurationVar(&o.callTimeout, "call-timeout", 120*time.Second, "time limit per reply or wait")
	fs.IntVar(&o.killAfter, "kill-after", 0, "send SIGKILL when step N finishes, 0 for off")
	fs.IntVar(&o.closeStdinAfter, "close-stdin-after", 0, "close child stdin when step N finishes, 0 for off")
	fs.DurationVar(&o.exitWait, "exit-wait", 5*time.Second, "wait after stdin close, then force a kill")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	o.command = fs.Args()

	switch {
	case len(o.command) == 0:
		return nil, errors.New("no command after --")
	case o.callTimeout <= 0:
		return nil, errors.New("--call-timeout must be positive")
	case o.exitWait <= 0:
		return nil, errors.New("--exit-wait must be positive")
	case o.killAfter < 0 || o.closeStdinAfter < 0:
		return nil, errors.New("--kill-after and --close-stdin-after take a step number")
	case o.killAfter != 0 && o.closeStdinAfter != 0:
		return nil, errors.New("--kill-after and --close-stdin-after exclude each other")
	}
	return o, nil
}

func readList(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, err := parseOptions(args, stderr)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(stderr, "probe: %v\n", err)
		}
		return 2
	}
	data, err := readList(o.calls, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "probe: %v\n", err)
		return 2
	}
	steps, err := parseList(data, !o.noInitialize)
	if err != nil {
		fmt.Fprintf(stderr, "probe: %v\n", err)
		return 2
	}
	if o.killAfter > len(steps) || o.closeStdinAfter > len(steps) {
		fmt.Fprintf(stderr, "probe: the list has only %d steps\n", len(steps))
		return 2
	}

	r := &runner{
		o:       o,
		steps:   steps,
		stdout:  stdout,
		stderr:  stderr,
		exited:  make(chan struct{}),
		over:    make(chan struct{}),
		pending: map[int]*pending{},
		vars:    map[string]any{},
	}
	return r.run()
}

// stepLine is an output line for a step. The field order is the output format.
type stepLine struct {
	Step    int     `json:"step"`
	Kind    string  `json:"kind"`
	Name    string  `json:"name,omitempty"`
	ID      *int    `json:"id,omitempty"`
	Status  string  `json:"status"`
	IsError *bool   `json:"is_error,omitempty"`
	Text    *string `json:"text,omitempty"`
	Raw     string  `json:"raw,omitempty"`
	Detail  string  `json:"detail,omitempty"`
}

// looseLine is an output line that belongs to no step.
type looseLine struct {
	Kind   string `json:"kind"`
	Raw    string `json:"raw,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// endLine is the last output line.
type endLine struct {
	Kind     string `json:"kind"`
	Steps    int    `json:"steps"`
	Answered int    `json:"answered"`
	Missing  int    `json:"missing"`
	ExitCode int    `json:"exit_code"`
	Signal   string `json:"signal,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// pending is a step that waits for a reply.
type pending struct {
	step   *step
	timer  *time.Timer
	status string        // The final status, set before done closes.
	done   chan struct{} // Closed when the step has its final line.
}

// runner is one probe run. The steps run on the main goroutine. The reader and
// the timers finish pending steps, so a step that waits only reads done.
type runner struct {
	o      *options
	steps  []*step
	stdout io.Writer
	stderr io.Writer

	cmd       *exec.Cmd
	stdin     *os.File
	closeOnce sync.Once
	exited    chan struct{} // Closed when the child is reaped.
	over      chan struct{} // Closed after the last output of the child is handled.

	// Main goroutine only.
	stop      bool // The remaining steps are skipped.
	killSent  bool
	closeSent bool // --close-stdin-after fired.
	forced    bool // --exit-wait ran out.

	mu       sync.Mutex
	pending  map[int]*pending
	waited   []*pending
	vars     map[string]any
	gone     bool // The child and its output are finished.
	answered int
	failed   bool // A fault that a requested kill does not excuse.
	detail   string
}

// emit writes one output line in one Write. The caller holds mu, except when no
// other goroutine runs.
func (r *runner) emit(line any) {
	data, err := encodeJSON(line)
	if err != nil {
		fmt.Fprintf(r.stderr, "probe: encode: %v\n", err)
		return
	}
	_, _ = r.stdout.Write(data)
}

func (s *step) line(status, detail string) stepLine {
	return stepLine{Step: s.n, Kind: s.kind, Name: s.name, ID: s.ID, Status: status, Detail: detail}
}

// record emits the final line of a step and counts it. The caller holds mu.
func (r *runner) record(line stepLine) {
	switch line.Status {
	case statusResult, statusRPCError, statusSent, statusResumed:
		if line.Step > 0 {
			r.answered++
		}
	case statusNoReply, statusBadRef:
		r.failed = true
	case statusChildExit:
		if line.Step == 0 { // Not in the step count, so nothing else shows it.
			r.failed = true
		}
	}
	r.emit(line)
}

func (r *runner) report(line stepLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.record(line)
}

// finish gives a pending step its final line. The caller holds mu, and the step
// is still in the table.
func (r *runner) finish(p *pending, line stepLine) {
	delete(r.pending, *p.step.ID)
	p.timer.Stop()
	p.status = line.Status
	r.record(line)
	close(p.done)
}

// settle finishes p if nothing else did first.
func (r *runner) settle(p *pending, status, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending[*p.step.ID] == p {
		r.finish(p, p.step.line(status, detail))
	}
}

// register adds s to the pending table, or returns nil if the child is gone.
func (r *runner) register(s *step) *pending {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gone {
		return nil
	}
	delete(r.vars, s.Save) // A reply that saves nothing must not leave an older value.
	p := &pending{step: s, done: make(chan struct{})}
	p.timer = time.AfterFunc(r.timeoutOf(s), func() {
		r.settle(p, statusNoReply, "timed out")
	})
	r.pending[*s.ID] = p
	r.waited = append(r.waited, p)
	return p
}

func (r *runner) timeoutOf(s *step) time.Duration {
	if s.timeout > 0 {
		return s.timeout
	}
	return r.o.callTimeout
}

func (r *runner) isGone() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.gone
}

// start runs the child on two os.Pipe pairs. StdoutPipe would not do: Wait closes
// its read end and drops the lines still in the pipe.
func (r *runner) start() error {
	stdinRead, stdinWrite, err := os.Pipe()
	if err != nil {
		return err
	}
	defer stdinRead.Close()
	stdoutRead, stdoutWrite, err := os.Pipe()
	if err != nil {
		stdinWrite.Close()
		return err
	}
	defer stdoutWrite.Close()

	r.cmd = exec.Command(r.o.command[0], r.o.command[1:]...)
	r.cmd.Stdin = stdinRead
	r.cmd.Stdout = stdoutWrite
	// The wrapper hides the *os.File, so exec copies stderr through a pipe of
	// its own and WaitDelay ends the copy. With the file itself, a grandchild
	// would keep the caller's stderr open.
	r.cmd.Stderr = struct{ io.Writer }{r.stderr}
	r.cmd.WaitDelay = stderrGrace
	if err := r.cmd.Start(); err != nil {
		stdinWrite.Close()
		stdoutRead.Close()
		return err
	}
	r.stdin = stdinWrite

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		r.read(stdoutRead)
	}()
	go func() {
		_ = r.cmd.Wait() // ProcessState has the result.
		close(r.exited)
		// EOF ends the reader at once in the normal case.
		if err := stdoutRead.SetReadDeadline(time.Now().Add(outputGrace)); err != nil {
			fmt.Fprintf(r.stderr, "probe: stdout deadline: %v\n", err)
		}
		<-readDone
		stdoutRead.Close()
		r.markGone()
		close(r.over)
	}()
	return nil
}

// markGone gives each open step its final line. All child output is read by now.
func (r *runner) markGone() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gone = true
	for _, id := range slices.Sorted(maps.Keys(r.pending)) {
		p := r.pending[id]
		r.finish(p, p.step.line(statusChildExit, ""))
	}
}

// read handles child output lines until EOF or the deadline.
func (r *runner) read(stdout io.Reader) {
	lines := proto.NewLineReader(stdout)
	for {
		line, err := lines.ReadLine()
		switch {
		case err == nil:
			r.handle(line)
		case errors.Is(err, proto.ErrEmptyMessage):
			r.badLine("", "blank line")
		case errors.Is(err, io.EOF):
			return
		case errors.Is(err, io.ErrUnexpectedEOF):
			r.badLine("", "output ended inside a line")
			return
		case errors.Is(err, os.ErrDeadlineExceeded):
			r.mu.Lock()
			r.detail = "another process holds child stdout after the child exit"
			r.mu.Unlock()
			return
		default:
			r.badLine("", err.Error())
			return
		}
	}
}

func (r *runner) badLine(raw, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failed = true
	r.emit(looseLine{Kind: kindBadLine, Raw: raw, Detail: detail})
}

// handle matches one child line to its pending step.
func (r *runner) handle(line []byte) {
	var reply *struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(line, &reply); err != nil {
		r.badLine(string(line), err.Error())
		return
	}
	if reply == nil {
		r.badLine(string(line), "line is null")
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	var p *pending
	// The ids of a server request are its own, so one can equal an open step.
	if id, err := strconv.Atoi(string(reply.ID)); err == nil && reply.Method == "" {
		p = r.pending[id]
	}
	if p == nil {
		r.emit(looseLine{Kind: kindUnmatched, Raw: string(line)})
		return
	}

	out := p.step.line(statusResult, "")
	out.Raw = string(line)
	if len(reply.Error) > 0 && string(reply.Error) != "null" {
		out.Status = statusRPCError
	} else {
		r.takeResult(p.step, reply.Result, &out)
	}
	r.finish(p, out)
}

// takeResult fills the text fields of a call line and stores a saved value. The
// caller holds mu. text is decoded once and never encoded again on the way in,
// so it holds the same bytes that the server encoded.
func (r *runner) takeResult(s *step, result json.RawMessage, out *stepLine) {
	saved := []byte(result)
	if s.kind == kindCall {
		var call struct {
			Content []struct {
				Text *string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		}
		if err := json.Unmarshal(result, &call); err != nil {
			out.Detail = "result is not a tool result: " + err.Error()
			return
		}
		out.IsError = &call.IsError
		if len(call.Content) == 0 || call.Content[0].Text == nil {
			return
		}
		out.Text = call.Content[0].Text
		saved = []byte(*out.Text)
	}
	if s.Save != "" {
		if value, ok := parseSaved(saved); ok {
			r.vars[s.Save] = value
		}
	}
}

// send writes one line to the child. The deadline stops a child that does not read.
func (r *runner) send(line []byte, timeout time.Duration) error {
	_ = r.stdin.SetWriteDeadline(time.Now().Add(timeout))
	_, err := r.stdin.Write(line)
	return err
}

// sendStatus returns the status of a step whose line did not reach the child.
func sendStatus(err error) string {
	if errors.Is(err, syscall.EPIPE) {
		return statusChildExit
	}
	return statusNoReply
}

// request returns the line for a call, method, or notification step.
func (r *runner) request(s *step) ([]byte, error) {
	if s.kind == kindRaw {
		return []byte(*s.Raw + "\n"), nil
	}
	var params json.RawMessage
	var err error
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case s.kind == kindCall:
		args, err := resolve(s.Args, r.vars)
		if err != nil {
			return nil, err
		}
		params, err = encodeJSON(struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}{s.name, args})
		if err != nil {
			return nil, err
		}
	case s.kind == kindInitialize:
		params = s.Params // Flag values are literal text, so no reference runs.
	case len(s.Params) > 0:
		if params, err = resolve(s.Params, r.vars); err != nil {
			return nil, err
		}
	}
	method := s.name
	switch s.kind {
	case kindCall:
		method = "tools/call"
	case kindInitialize:
		method = "initialize"
	}
	return encodeJSON(struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      *int            `json:"id,omitempty"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params,omitempty"`
	}{"2.0", s.ID, method, params})
}

// runStep sends one step, and waits for its reply unless the step says no_wait.
func (r *runner) runStep(s *step) {
	if s.kind == kindWait {
		r.waitFile(s)
		return
	}
	line, err := r.request(s)
	if err != nil {
		r.report(s.line(statusBadRef, err.Error()))
		r.stop = true
		return
	}
	var p *pending
	if s.awaits() {
		if p = r.register(s); p == nil {
			r.report(s.line(statusChildExit, ""))
			return
		}
	}
	if err := r.send(line, r.timeoutOf(s)); err != nil {
		if p != nil {
			r.settle(p, sendStatus(err), err.Error())
		} else {
			r.report(s.line(sendStatus(err), err.Error()))
		}
		r.stop = true
		return
	}
	switch {
	case p == nil:
		r.report(s.line(statusSent, ""))
	case !s.NoWait:
		<-p.done
	}
}

// waitFile pauses until the file exists, so a shell script can act between steps.
func (r *runner) waitFile(s *step) {
	r.mu.Lock()
	r.emit(s.line(statusWaiting, s.name))
	r.mu.Unlock()

	limit := time.After(r.timeoutOf(s))
	tick := time.NewTicker(filePoll)
	defer tick.Stop()
	for {
		if _, err := os.Stat(s.name); err == nil {
			r.report(s.line(statusResumed, s.name))
			return
		}
		select {
		case <-tick.C:
		case <-limit:
			r.report(s.line(statusNoReply, s.name))
			return
		case <-r.over:
			r.report(s.line(statusChildExit, s.name))
			return
		}
	}
}

func (r *runner) closeStdin() {
	r.closeOnce.Do(func() { r.stdin.Close() })
}

// afterStep runs the stop that the flags ask for at step s. A step that failed
// before the stop leaves nothing to stop.
func (r *runner) afterStep(s *step) {
	if r.stop || r.isGone() {
		return
	}
	switch s.n {
	case r.o.killAfter:
		r.killSent = true
		r.stop = true
		_ = r.cmd.Process.Kill()
	case r.o.closeStdinAfter:
		r.closeSent = true
		r.stop = true
		r.closeStdin()
	}
}

// handshake runs initialize and reports whether the steps can run. A JSON-RPC
// error is a result to report, so the steps run, with no initialized notification.
func (r *runner) handshake() bool {
	params, err := encodeJSON(map[string]any{
		"protocolVersion": r.o.protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": r.o.clientName, "version": "0"},
	})
	if err != nil {
		panic(err) // Strings and maps always encode.
	}
	s := &step{kind: kindInitialize, ID: new(initializeID), Params: params}
	line, err := r.request(s)
	if err != nil {
		panic(err) // The params hold no reference.
	}
	p := r.register(s)
	if p == nil {
		r.report(s.line(statusChildExit, ""))
		return false
	}
	if err := r.send(line, r.timeoutOf(s)); err != nil {
		r.settle(p, sendStatus(err), err.Error())
		return false
	}
	<-p.done
	if p.status != statusResult {
		return p.status == statusRPCError
	}
	return r.send([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"), r.o.callTimeout) == nil
}

func (r *runner) run() int {
	if err := r.start(); err != nil {
		fmt.Fprintf(r.stderr, "probe: start %s: %v\n", r.o.command[0], err)
		r.emit(endLine{Kind: kindEnd, Steps: len(r.steps), Missing: len(r.steps), ExitCode: -1,
			Detail: "start failed: " + err.Error()})
		return 1
	}

	if !r.o.noInitialize && !r.handshake() {
		r.stop = true
	}
	for _, s := range r.steps {
		if r.stop || r.isGone() {
			r.report(s.line(statusSkipped, ""))
			continue
		}
		r.runStep(s)
		r.afterStep(s)
	}

	// The child keeps stdin until every open call ends, unless a flag stopped it.
	if !r.killSent && !r.closeSent {
		r.mu.Lock()
		waited := slices.Clone(r.waited)
		r.mu.Unlock()
		for _, p := range waited {
			<-p.done
		}
	}
	r.closeStdin()
	select {
	case <-r.exited:
	case <-time.After(r.o.exitWait):
		r.forced = true
		_ = r.cmd.Process.Kill()
	}
	<-r.over
	return r.end()
}

// end prints the last line and returns the exit code.
func (r *runner) end() int {
	state := r.cmd.ProcessState
	line := endLine{
		Kind:     kindEnd,
		Steps:    len(r.steps),
		Answered: r.answered,
		Missing:  len(r.steps) - r.answered,
		ExitCode: state.ExitCode(),
		Detail:   r.detail,
	}
	signaled := false
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		signaled = true
		line.Signal = status.Signal().String()
	}
	r.emit(line)

	switch {
	case r.failed:
		return 1
	case line.Missing == 0:
		return 0
	case r.killSent && signaled:
		return 0
	case r.closeSent && !r.forced:
		return 0
	default:
		return 1
	}
}
