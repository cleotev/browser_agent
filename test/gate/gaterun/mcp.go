//go:build lbatest

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/proto"
)

// This file holds the MCP client of the runner. It speaks raw JSON lines on the stdio
// of lba mcp, as test/probe does. A row must cancel a call, count the progress
// notifications of a call, close stdin, and send SIGKILL in the middle of a call, and
// an SDK client hides these.

const (
	protocolVersion = "2025-11-25"

	// outputGrace is how long the reader runs after the daemon ended. Longer than
	// this, a grandchild holds stdout, and a started Chrome can be one.
	outputGrace = 2 * time.Second
	// initLimit is the time limit of initialize.
	initLimit = 30 * time.Second
	// closeWait is the wait for a daemon to end after its stdin closed, and again
	// after the SIGKILL.
	closeWait = 5 * time.Second
	// settleTime is the time that each native host needs to link to a new daemon.
	// It is CC2_SETTLE of test/acceptance/m1_chrome.sh.
	settleTime = 3 * time.Second
)

// call is one request of a daemon. The reader fills the reply fields, and then it
// closes done. So a reader of these fields waits for done first.
type call struct {
	id     int
	as     string
	tool   string
	token  string
	stepN  int       // The number of the step that sent it, from 1. 0: no step.
	step   *CallStep // The step with the values in place, for the judge of a later wait.
	client string    // The client key.

	cleanup bool // A cleanup step sent it, so its reply file is cleanup-<nn>-<name>.json.

	done     chan struct{}   // Closed at the reply, or when the daemon is gone.
	raw      json.RawMessage // The whole reply line.
	text     string          // The first text block of a tool result.
	block    any             // The text block as JSON. nil if it is no JSON.
	isError  bool
	rpcError json.RawMessage // The error of a JSON-RPC error reply.
	result   json.RawMessage // The result of a reply.
	gone     bool            // The daemon ended with no reply.
	progress int             // The progress notifications with its token, before the reply.
}

// isDone reports whether the reply is there, or the daemon is gone.
func (c *call) isDone() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// wait waits for the reply, at most limit. It returns an error for no reply.
func (c *call) wait(limit time.Duration) error {
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-c.done:
	case <-timer.C:
		return fmt.Errorf("no reply after %s", Duration(limit))
	}
	if c.gone {
		return errors.New("the daemon ended with no reply")
	}
	return nil
}

// daemon is one lba mcp process and its MCP session.
type daemon struct {
	key  string // The client key of the row.
	name string // The client name in initialize.

	cmd     *exec.Cmd
	stdin   *os.File
	errFile *os.File

	writeMu sync.Mutex
	closed  bool // stdin is closed. writeMu guards it.

	mu     sync.Mutex
	nextID int
	calls  map[int]*call // The open calls.

	initResult json.RawMessage
	exited     chan struct{} // Closed when the process ended and its output is read.
}

// startDaemon starts <lba> mcp <flags...> with two pipes, and a reader on its stdout.
// With a profile it starts the same command under sandbox-exec (sandboxArgv, #493). The
// stderr of the daemon goes to errFile.
func startDaemon(lba, profile, key string, c Client, env []string, errFile string) (*daemon, error) {
	stdinRead, stdinWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer stdinRead.Close()
	stdoutRead, stdoutWrite, err := os.Pipe()
	if err != nil {
		stdinWrite.Close()
		return nil, err
	}
	defer stdoutWrite.Close()
	errOut, err := os.OpenFile(errFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		stdinWrite.Close()
		stdoutRead.Close()
		return nil, err
	}

	d := &daemon{
		key: key, name: c.Name,
		stdin: stdinWrite, errFile: errOut,
		calls: map[int]*call{}, exited: make(chan struct{}),
	}
	argv := sandboxArgv(profile, append([]string{lba, "mcp"}, c.Flags...)...)
	d.cmd = exec.Command(argv[0], argv[1:]...)
	d.cmd.Env = env
	d.cmd.Stdin = stdinRead
	d.cmd.Stdout = stdoutWrite
	d.cmd.Stderr = errOut
	if err := d.cmd.Start(); err != nil {
		stdinWrite.Close()
		stdoutRead.Close()
		errOut.Close()
		return nil, fmt.Errorf("start %s mcp: %w", lba, err)
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		d.read(stdoutRead)
	}()
	go func() {
		_ = d.cmd.Wait() // The exit code is no result of a row.
		// EOF ends the reader at once in the normal case.
		_ = stdoutRead.SetReadDeadline(time.Now().Add(outputGrace))
		<-readDone
		stdoutRead.Close()
		errOut.Close()
		d.markGone()
		close(d.exited)
	}()
	return d, nil
}

// read takes each line of the daemon until its stdout ends.
func (d *daemon) read(stdout *os.File) {
	lines := proto.NewLineReader(stdout)
	for {
		line, err := lines.ReadLine()
		switch {
		case err == nil:
			d.handle(line)
		case errors.Is(err, proto.ErrEmptyMessage):
		default:
			return
		}
	}
}

// handle takes one line: a reply to an open call, or a progress notification.
func (d *daemon) handle(line []byte) {
	var msg struct {
		ID     *json.RawMessage `json:"id"`
		Method string           `json:"method"`
		Params struct {
			Token json.RawMessage `json:"progressToken"`
		} `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if json.Unmarshal(line, &msg) != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if msg.Method == "notifications/progress" {
		var token string
		if json.Unmarshal(msg.Params.Token, &token) != nil {
			token = string(msg.Params.Token) // A token that is a number.
		}
		for _, c := range d.calls {
			if c.token != "" && c.token == token {
				c.progress++
			}
		}
		return
	}
	if msg.ID == nil || msg.Method != "" {
		return
	}
	var id int
	if json.Unmarshal(*msg.ID, &id) != nil {
		return
	}
	c, ok := d.calls[id]
	if !ok {
		return
	}
	delete(d.calls, id)
	c.raw = json.RawMessage(line)
	c.rpcError = msg.Error
	c.result = msg.Result
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if len(msg.Error) == 0 && json.Unmarshal(msg.Result, &result) == nil {
		c.isError = result.IsError
		for _, part := range result.Content {
			if part.Type == "text" {
				c.text = part.Text
				break
			}
		}
		var block any
		if json.Unmarshal([]byte(c.text), &block) == nil {
			c.block = block
		}
	}
	close(c.done)
}

// markGone ends each open call. All output of the daemon is read by now.
func (d *daemon) markGone() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, c := range d.calls {
		c.gone = true
		close(c.done)
		delete(d.calls, id)
	}
}

// writeLine sends one JSON value as one line.
func (d *daemon) writeLine(v any) error {
	data, err := proto.EncodeValue(v)
	if err != nil {
		return err
	}
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	return proto.WriteLine(d.stdin, data)
}

// request sends one request and returns its call. The reader settles it.
func (d *daemon) request(method string, params any) (*call, error) {
	c := d.open("", "")
	return c, d.sendCall(c, method, params)
}

// open makes the call of the next id and puts it in the open calls. The tool and the
// token are set before the reader can see the call, because a progress notification
// can come before the reply.
func (d *daemon) open(tool, token string) *call {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.nextID++
	c := &call{id: d.nextID, tool: tool, token: token, client: d.key, done: make(chan struct{})}
	d.calls[c.id] = c
	return c
}

func (d *daemon) sendCall(c *call, method string, params any) error {
	err := d.writeLine(map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	if err != nil {
		d.mu.Lock()
		if _, open := d.calls[c.id]; open {
			delete(d.calls, c.id)
			c.gone = true
			close(c.done)
		}
		d.mu.Unlock()
		return fmt.Errorf("send %s to the daemon %s: %w", method, d.name, err)
	}
	return nil
}

// initialize does the MCP handshake with the client name of the daemon.
func (d *daemon) initialize(limit time.Duration) error {
	c, err := d.request("initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": d.name, "version": "0"},
	})
	if err != nil {
		return err
	}
	if err := c.wait(limit); err != nil {
		return fmt.Errorf("initialize of %s: %w", d.name, err)
	}
	if len(c.rpcError) > 0 {
		return fmt.Errorf("initialize of %s: %s", d.name, c.rpcError)
	}
	d.initResult = c.result
	return d.writeLine(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
}

// send sends one tools/call. With a token, the call asks for progress notifications.
func (d *daemon) send(tool string, args any, token string) (*call, error) {
	if args == nil {
		args = map[string]any{}
	}
	params := map[string]any{"name": tool, "arguments": args}
	if token != "" {
		params["_meta"] = map[string]any{"progressToken": token}
	}
	c := d.open(tool, token)
	return c, d.sendCall(c, "tools/call", params)
}

// cancel sends notifications/cancelled for one call.
func (d *daemon) cancel(c *call) error {
	return d.writeLine(map[string]any{
		"jsonrpc": "2.0", "method": "notifications/cancelled",
		"params": map[string]any{"requestId": c.id},
	})
}

// closeStdin closes the stdin of the daemon, which is its normal end.
func (d *daemon) closeStdin() {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	if !d.closed {
		d.closed = true
		d.stdin.Close()
	}
}

// kill sends SIGKILL to the daemon. It is a child of this process, and no other
// process gets a signal from the runner.
func (d *daemon) kill() { _ = d.cmd.Process.Kill() }

// waitExit waits until the daemon ended, at most limit.
func (d *daemon) waitExit(limit time.Duration) bool {
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-d.exited:
		return true
	case <-timer.C:
		return false
	}
}

// isGone reports whether the daemon ended.
func (d *daemon) isGone() bool {
	select {
	case <-d.exited:
		return true
	default:
		return false
	}
}

// close ends the daemon: stdin, a wait, and then SIGKILL to the own child.
func (d *daemon) close() {
	d.closeStdin()
	if d.waitExit(closeWait) {
		return
	}
	d.kill()
	d.waitExit(closeWait)
}

// launcher starts the daemons of a run and keeps the live ones, so that a signal can
// end each of them.
type launcher struct {
	lba  string
	mu   sync.Mutex
	live map[*daemon]bool
}

func newLauncher(lba string) *launcher { return &launcher{lba: lba, live: map[*daemon]bool{}} }

// start starts one daemon with no sandbox profile. The ready loop, the pairing, and the
// seed use it.
func (l *launcher) start(key string, c Client, env []string, errFile string) (*daemon, error) {
	return l.startUnder("", key, c, env, errFile)
}

// startUnder starts one daemon, of c.Program or else of l.lba, and does the handshake.
// profile is the profile file of a row with sandbox, or "" (#493). rowRun.startClient
// has checked a program of a row (gateProgram).
func (l *launcher) startUnder(profile, key string, c Client, env []string, errFile string) (*daemon, error) {
	d, err := startDaemon(cmp.Or(c.Program, l.lba), profile, key, c, env, errFile)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.live[d] = true
	l.mu.Unlock()
	if err := d.initialize(initLimit); err != nil {
		l.stop(d)
		return nil, err
	}
	return d, nil
}

// stop ends one daemon.
func (l *launcher) stop(d *daemon) {
	d.close()
	l.mu.Lock()
	delete(l.live, d)
	l.mu.Unlock()
}

// stopAll ends each live daemon. The signal cleanup calls it.
func (l *launcher) stopAll() {
	l.mu.Lock()
	var all []*daemon
	for d := range l.live {
		all = append(all, d)
	}
	l.mu.Unlock()
	for _, d := range all {
		d.kill()
		d.waitExit(closeWait)
	}
}

// once runs one call on a new daemon and ends the daemon: the handshake, the call,
// and the reply. The loop breaker counts the identical failed calls of one daemon, so
// a poll uses a new daemon for each try.
func (l *launcher) once(c Client, env []string, errFile, tool string, limit time.Duration) (*call, error) {
	d, err := l.start("", c, env, errFile)
	if err != nil {
		return nil, err
	}
	defer l.stop(d)
	reply, err := d.send(tool, nil, "")
	if err != nil {
		return nil, err
	}
	if err := reply.wait(limit); err != nil {
		return nil, fmt.Errorf("%s of %s: %w", tool, c.Name, err)
	}
	return reply, nil
}

const (
	readyTries  = 20           // CC1_READY_TRIES of m1_chrome.sh.
	readyClient = "gate-ready" // The client name of the ready loop.
	readyLimit  = 40 * time.Second
)

// ready waits for the first host link: at most 20 times, a new daemon gate-ready
// sends one browser_status, until the result has no code and names a browser. It is
// cc1_try_ready of m1_chrome.sh. A no_browser answer takes about 2 s, so the loop
// paces itself.
func (l *launcher) ready(env, flags []string, errFile string) error {
	last := "no reply"
	for try := 0; try < readyTries; try++ {
		began := time.Now()
		reply, err := l.once(Client{Name: readyClient, Flags: flags}, env, errFile, "browser_status", readyLimit)
		switch {
		case err != nil:
			last = err.Error()
		case len(reply.rpcError) > 0:
			last = string(reply.rpcError)
		default:
			last = reply.text
			_, hasCode := pick(reply.block, "code")
			if name, ok := pick(reply.block, "browser.name"); ok && !hasCode && name != nil && name != "" {
				return nil
			}
		}
		if rest := time.Second - time.Since(began); rest > 0 {
			time.Sleep(rest) // A try that failed at once must not use up the tries.
		}
	}
	return fmt.Errorf("no browser after %d tries of browser_status: %s", readyTries, clip(last, 300))
}

// clip cuts a text for a message.
func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return cutText(s, max) + "..."
}

// cutText cuts a text at max bytes, or a little before that when the cut would land
// inside a character, so the result stays valid UTF-8.
func cutText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}
