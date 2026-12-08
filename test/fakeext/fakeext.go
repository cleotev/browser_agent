// Package fakeext is a scripted stand-in for the LBA extension on the native
// messaging link, so that tests can drive the host and the daemon with no
// Chrome. Serve works on any pair of pipes, and ServeHost starts the host the
// way that Chrome does. The extension of spec section 17.1 owns the real
// behaviour. This package copies only what the tests need.
//
// A Script sets the answers. Each default answer comes from a file in
// schema/fixtures/valid/results.
package fakeext

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/proto"
)

// DefaultOrigin is the first host argument of ServeHost: the origin of the LBA
// extension, as Chrome gives it. lba refuses each other origin (spec 17.6).
const DefaultOrigin = install.Origin

const (
	// hostExitWait is the time that Chrome gives the host after stdin closes.
	hostExitWait = 2 * time.Second
	// drainWait limits the write of queued frames when a link ends, because the
	// peer can stop reading.
	drainWait = time.Second
)

// Errors of the link.
var (
	// ErrLinkOpen means that Serve or ServeHost ran while a link was open.
	ErrLinkOpen = errors.New("fakeext: a link is already open")
	// ErrNoLink means that Send ran with no open link.
	ErrNoLink = errors.New("fakeext: no open link")
	// ErrHostStuck means that the host did not exit in time after stdin closed,
	// so fakeext killed it.
	ErrHostStuck = errors.New("fakeext: host did not exit after stdin closed")
)

// Config sets up an Ext.
type Config struct {
	Script     *Script   // Nil means defaults.
	ResultsDir string    // Empty means schema/fixtures/valid/results in the repository.
	Record     io.Writer // Optional. Gets one JSON line for each frame.
	Stderr     io.Writer // Host stderr and log. Nil means os.Stderr. It must allow concurrent writes.
	Env        []string  // Host environment of ServeHost. Nil means that of this process.
}

// Record is one frame from the peer. Err is set for a frame with no envelope.
type Record struct {
	Seq  int // Counts from 1 over all links.
	Link int // Counts from 1.
	Time time.Time
	Raw  []byte
	Env  proto.Envelope
	Err  error
}

// Ext is one fake extension. It serves one link at a time, and its records,
// reply queues, and tab ids live across links.
type Ext struct {
	version          int
	noHello          bool
	browserID        string
	extensionVersion string
	resultsDir       string
	recordTo         io.Writer
	stderr           io.Writer
	env              []string
	hostWait         time.Duration // The wait of ServeHost. New sets hostExitWait.

	mu       sync.Mutex
	fixtures map[string][]byte
	tools    queues
	controls queues
	records  []Record
	changed  chan struct{} // Closed and replaced at each new record.
	links    int
	cur      *link
	sets     map[string][]int // Agent tab set of each client, oldest first.
	pages    map[tabKey]page  // Header of each tab in a set.
	nextTab  int
}

// New returns an Ext. It loads every fixture and fails if one is missing or is
// not a JSON object.
func New(cfg Config) (*Ext, error) {
	s := cfg.Script
	if s == nil {
		s = &Script{}
	}
	if err := s.check(); err != nil {
		return nil, err
	}
	dir := cfg.ResultsDir
	if dir == "" {
		var err error
		if dir, err = defaultResultsDir(); err != nil {
			return nil, err
		}
	}
	e := &Ext{
		version:    cmp.Or(s.ProtocolVersion, proto.ProtocolVersion),
		noHello:    s.NoHello,
		resultsDir: dir,
		recordTo:   cfg.Record,
		stderr:     cfg.Stderr,
		env:        cfg.Env,
		hostWait:   hostExitWait,
		fixtures:   map[string][]byte{},
		tools:      queues{},
		controls:   queues{},
		changed:    make(chan struct{}),
		sets:       map[string][]int{},
		pages:      map[tabKey]page{},
		nextTab:    firstTabID,
	}
	if e.stderr == nil {
		e.stderr = os.Stderr
	}
	for _, tool := range fixtureTools {
		if err := e.loadReplies(tool, []Reply{{}}); err != nil {
			return nil, err
		}
	}
	status, err := decodeObject(e.fixtures["browser_status"])
	if err != nil {
		return nil, fmt.Errorf("fakeext: fixture browser_status: %w", err)
	}
	fixtureID, _ := status["browser_id"].(string)
	fixtureVersion, _ := status["extension_version"].(string)
	e.browserID = cmp.Or(s.BrowserID, fixtureID)
	e.extensionVersion = cmp.Or(s.ExtensionVersion, fixtureVersion)
	if e.browserID == "" {
		return nil, errors.New("fakeext: fixture browser_status has no browser_id")
	}
	for name, replies := range s.Tools {
		if err := e.loadReplies(name, replies); err != nil {
			return nil, err
		}
		e.tools.set(name, replies)
	}
	for name, replies := range s.Controls {
		e.controls.set(name, replies)
	}
	return e, nil
}

// SetTool replaces the reply queue of a tool. No replies restores the default
// answer, not the script. It applies the parse rules of a script.
func (e *Ext) SetTool(name string, replies ...Reply) error {
	if err := checkTool(name, replies); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.loadReplies(name, replies); err != nil {
		return err
	}
	e.tools.set(name, replies)
	return nil
}

// SetControl replaces the reply queue of a control. No replies restores the
// default answer, not the script.
func (e *Ext) SetControl(name string, replies ...Reply) error {
	if err := checkControl(name, replies); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.controls.set(name, replies)
	return nil
}

// Records returns a copy of all records so far.
func (e *Ext) Records() []Record {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.records)
}

// Wait returns the first record, old or new, that match accepts. It returns the
// context error if ctx ends first.
func (e *Ext) Wait(ctx context.Context, match func(Record) bool) (Record, error) {
	for seen := 0; ; {
		e.mu.Lock()
		fresh := e.records[seen:]
		changed := e.changed
		e.mu.Unlock()
		for _, r := range fresh {
			if match(r) {
				return r, nil
			}
		}
		seen += len(fresh)
		select {
		case <-changed:
		case <-ctx.Done():
			return Record{}, ctx.Err()
		}
	}
}

// Tabs returns the agent tab set of client, oldest first.
func (e *Ext) Tabs(client string) []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.sets[client])
}

// DropTabs removes ids from the set of client. No ids removes all of its tabs.
// The link does not hear about it, as when the user takes a tab back.
func (e *Ext) DropTabs(client string, ids ...int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(ids) == 0 {
		ids = slices.Clone(e.sets[client])
	}
	e.removeTabs(client, ids...)
}

// Send sends one event on the open link. It adds v if event has none, sets type,
// and replaces the placeholders of the script for client. If client is not empty
// and event has no client key, the event gets client as its key. A bind_pick never
// gets the key, because it goes to every daemon (spec 17.3, Profile pick, item 3).
// An event with no client goes to every daemon. It returns ErrNoLink if no link is
// open.
func (e *Ext) Send(client string, event json.RawMessage) error {
	e.mu.Lock()
	l := e.cur
	e.mu.Unlock()
	if l == nil {
		return ErrNoLink
	}
	if err := checkEvent(event); err != nil {
		return fmt.Errorf("fakeext: event: %w", err)
	}
	frame, err := e.eventFrame(client, event, true)
	if err != nil {
		return err
	}
	if !l.push(frame) {
		return ErrNoLink
	}
	return nil
}

// eventFrame builds one event. tag gives the event the key client if it has none,
// except a bind_pick, which the schema allows no client. A group_lost also takes
// its tabs out of the set of its client, as the extension does when the person
// closes the group, so a later call on them gets unknown_tab.
func (e *Ext) eventFrame(client string, raw json.RawMessage, tag bool) ([]byte, error) {
	fields, err := decodeObject(raw)
	if err != nil {
		return nil, fmt.Errorf("fakeext: event: %w", err)
	}
	e.mu.Lock()
	tabs := slices.Clone(e.sets[client])
	e.mu.Unlock()
	for key, value := range fields {
		var missing bool
		switch value {
		case "$client":
			fields[key], missing = client, client == ""
		case "$browser_id":
			fields[key] = e.browserID
		case "$tab":
			if missing = len(tabs) == 0; !missing {
				fields[key] = tabs[len(tabs)-1]
			}
		case "$tabs":
			fields[key], missing = tabs, len(tabs) == 0
		}
		if missing {
			return nil, fmt.Errorf("fakeext: event %v: client %q has no value for %v", fields["name"], client, value)
		}
	}
	if _, ok := fields["client"]; !ok && tag && client != "" && fields["name"] != proto.EventBindPick {
		fields["client"] = client
	}
	if _, ok := fields["v"]; !ok {
		fields["v"] = e.version
	}
	fields["type"] = proto.TypeEvent
	merged, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("fakeext: event: %w", err)
	}
	env, err := proto.Decode(merged)
	if err != nil {
		return nil, fmt.Errorf("fakeext: event: %w", err)
	}
	if env.Name == proto.EventGroupLost && env.Client != "" && len(env.TabIDs) > 0 {
		e.DropTabs(env.Client, env.TabIDs...)
	}
	return proto.Encode(env)
}

// Serve runs one link on r and w until the peer closes, ctx ends, or CloseLink
// runs. Each of these returns nil. A broken frame stream returns a wrapped error:
// proto.ErrFrameTooLarge or io.ErrUnexpectedEOF. At the end, Serve clears all tab
// sets and closes r and w if they are closers. Serve returns ErrLinkOpen, with r
// and w left open, if a link is already open.
func (e *Ext) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	l, err := e.openLink()
	if err != nil {
		return err
	}
	return e.run(ctx, l, r, w)
}

// ServeHost starts the program at path as Chrome starts a native host, and
// serves one link on its stdin and stdout. No args means DefaultOrigin. When the
// link ends, it closes the host stdin and waits. It kills a host that is still
// running after 2 seconds and returns ErrHostStuck. A host that exits with a
// failure returns the exit error.
func (e *Ext) ServeHost(ctx context.Context, path string, args ...string) error {
	if len(args) == 0 {
		args = []string{DefaultOrigin}
	}
	l, err := e.openLink()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, args...)
	cmd.Env = e.env
	cmd.Stderr = e.stderr
	cmd.WaitDelay = e.hostWait // A child of the host can hold stderr open.
	stdin, err := cmd.StdinPipe()
	if err != nil {
		e.endLink(l)
		return fmt.Errorf("fakeext: host stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		e.endLink(l)
		return fmt.Errorf("fakeext: host stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		e.endLink(l)
		return fmt.Errorf("fakeext: start host: %w", err)
	}
	serveErr := e.run(ctx, l, stdout, stdin)
	return errors.Join(serveErr, waitHost(cmd, e.hostWait))
}

// waitHost waits for a host whose stdin is closed. limit is also cmd.WaitDelay.
func waitHost(cmd *exec.Cmd, limit time.Duration) error {
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	var err error
	select {
	case err = <-exited:
	case <-time.After(limit):
		// This wait and WaitDelay are equal, so a host that left in time and has
		// a child on stderr gets here too. A finished process cannot be killed.
		if errors.Is(cmd.Process.Kill(), os.ErrProcessDone) {
			err = <-exited
			break
		}
		<-exited
		return ErrHostStuck
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil // The host exited with status 0.
	}
	return err
}

// CloseLink ends the open link, as when Chrome closes the port, and returns when
// Serve has cleared the link state. Frames in the queue go out first, and
// delayed replies are dropped. With no open link it does nothing.
func (e *Ext) CloseLink() {
	e.mu.Lock()
	l := e.cur
	e.mu.Unlock()
	if l == nil {
		return
	}
	l.stop()
	<-l.done
}

// link is one open port. Its queue lets the read loop run while the peer does
// not read, as a port does.
type link struct {
	id         int
	turn       sync.Mutex // Held by the read loop for one frame, and by endLink.
	mu         sync.Mutex
	wake       *sync.Cond
	queue      [][]byte
	stopping   chan struct{}         // Closed when the link stops taking frames.
	writerDone chan struct{}         // Closed when the writer ends.
	done       chan struct{}         // Closed when the link state is cleared.
	tails      map[int]chan struct{} // Last reply of each tab. Read loop only.
	releases   map[string]string     // The lba_version of the last daemon hello of each client. Read loop only.
}

// push adds one body to the write queue. It returns false if the link stopped.
func (l *link) push(body []byte) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if isClosed(l.stopping) {
		return false
	}
	l.queue = append(l.queue, proto.AppendNative(nil, body))
	l.wake.Signal()
	return true
}

func (l *link) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !isClosed(l.stopping) {
		close(l.stopping)
		l.wake.Broadcast()
	}
}

// writeLoop writes each frame in one Write. After stop it writes what is queued.
// A failed write ends the link, because the peer is gone.
func (l *link) writeLoop(w io.Writer) {
	defer close(l.writerDone)
	for {
		l.mu.Lock()
		for len(l.queue) == 0 && !isClosed(l.stopping) {
			l.wake.Wait()
		}
		if len(l.queue) == 0 {
			l.mu.Unlock()
			return
		}
		frame := l.queue[0]
		l.queue[0] = nil
		l.queue = l.queue[1:]
		l.mu.Unlock()
		if _, err := w.Write(frame); err != nil {
			l.stop()
			return
		}
	}
}

// openLink makes the new link the open one and queues the hello.
func (e *Ext) openLink() (*link, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != nil {
		return nil, ErrLinkOpen
	}
	e.links++
	l := &link{
		id:         e.links,
		stopping:   make(chan struct{}),
		writerDone: make(chan struct{}),
		done:       make(chan struct{}),
		tails:      map[int]chan struct{}{},
		releases:   map[string]string{},
	}
	l.wake = sync.NewCond(&l.mu)
	e.cur = l
	if !e.noHello {
		e.sendEnvelope(l, proto.Envelope{
			V:                e.version,
			Type:             proto.TypeEvent,
			Name:             proto.EventHello,
			From:             proto.FromExtension,
			ProtocolVersion:  e.version,
			BrowserID:        e.browserID,
			ExtensionVersion: new(e.extensionVersion),
		})
	}
	return l, nil
}

// endLink clears the state of the link. Records stay. After the stop, a frame in
// hand finishes first and no other frame starts, so a read loop that outlives
// the link cannot reach the state of the next one.
func (e *Ext) endLink(l *link) {
	l.stop()
	l.turn.Lock()
	defer l.turn.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	clear(e.sets)
	clear(e.pages)
	e.cur = nil
	close(l.done)
}

// run serves l. It does not wait for a Read on an r that is not a closer.
func (e *Ext) run(ctx context.Context, l *link, r io.Reader, w io.Writer) error {
	go l.writeLoop(w)
	readDone := make(chan error, 1)
	go func() { readDone <- e.readLoop(l, r) }()

	var err error
	select {
	case err = <-readDone:
	case <-l.stopping:
	case <-ctx.Done():
	}
	l.stop()
	select {
	case <-l.writerDone:
	case <-time.After(drainWait):
	}
	closeIfCloser(r)
	closeIfCloser(w)
	e.endLink(l)
	return err
}

func closeIfCloser(v any) {
	if c, ok := v.(io.Closer); ok {
		_ = c.Close()
	}
}

func (e *Ext) readLoop(l *link, r io.Reader) error {
	for {
		raw, err := proto.ReadNative(r)
		if done, failure := e.takeFrame(l, raw, err); done {
			return failure
		}
	}
}

// takeFrame handles the result of one read under l.turn. It reports true when
// the read loop must end, with the error of that end. Nothing under l.turn waits
// for the peer: replies only queue, and delays run in goroutines.
func (e *Ext) takeFrame(l *link, raw []byte, err error) (bool, error) {
	l.turn.Lock()
	defer l.turn.Unlock()
	switch {
	case isClosed(l.stopping):
		return true, nil
	case err == nil:
		e.handle(l, raw)
	case errors.Is(err, proto.ErrEmptyMessage):
		e.record(l, nil, proto.Envelope{}, err)
	case errors.Is(err, io.EOF):
		return true, nil
	default:
		return true, fmt.Errorf("fakeext: read: %w", err)
	}
	return false, nil
}

// handle runs on the read loop, so state changes in the order of arrival.
func (e *Ext) handle(l *link, raw []byte) {
	env, err := proto.Decode(raw)
	e.record(l, raw, env, err)
	if err != nil {
		return
	}
	switch env.Type {
	case proto.TypeRequest:
		e.onRequest(l, env)
	case proto.TypeControl:
		e.onControl(l, env)
	case proto.TypeEvent:
		switch {
		case env.Name == proto.EventHello && env.From == proto.FromDaemon:
			l.releases[env.Client] = env.LBAVersion
		case env.Name == proto.EventClientGone:
			delete(l.releases, env.Client) // As helloVersions.delete in the extension.
			e.DropTabs(env.Client)
		}
	}
}

func (e *Ext) record(l *link, raw []byte, env proto.Envelope, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rec := Record{Seq: len(e.records) + 1, Link: l.id, Time: time.Now().UTC(), Raw: raw, Env: env, Err: err}
	e.records = append(e.records, rec)
	close(e.changed)
	e.changed = make(chan struct{})
	if e.recordTo != nil {
		if err := writeRecord(e.recordTo, rec); err != nil {
			fmt.Fprintf(e.stderr, "fakeext: record: %v\n", err)
		}
	}
}

func (e *Ext) onRequest(l *link, req proto.Envelope) {
	if req.ID == "" {
		return // No caller can match a response.
	}
	if req.V != e.version {
		e.sendEnvelope(l, e.failed(req, e.mismatchError(req.V, l.releases[req.Client]), nil))
		return
	}
	a := readArgs(req.Args)

	e.mu.Lock()
	if a.tab != nil && !slices.Contains(e.sets[req.Client], *a.tab) {
		e.mu.Unlock()
		e.sendEnvelope(l, e.failed(req, unknownTabError(a.tabText), nil))
		return
	}
	r, _ := e.tools.take(req.Tool)
	var resp *proto.Envelope
	if !r.Hold {
		resp = new(e.respond(req, a, r))
	}
	e.mu.Unlock()

	e.deliver(l, a.tab, req.Client, r, resp)
}

// respond builds the response of one tool call, with the page and masked of r. The
// caller holds e.mu.
func (e *Ext) respond(req proto.Envelope, a toolArgs, r Reply) proto.Envelope {
	env := e.answer(req, a, r)
	env.Page, env.Masked = r.Page, r.Masked // checkReply allows a page only with an error.
	return env
}

// answer builds the result or the error of one tool call. The caller holds e.mu.
func (e *Ext) answer(req proto.Envelope, a toolArgs, r Reply) proto.Envelope {
	if r.Error != nil {
		return e.failed(req, *r.Error, r.CDP)
	}
	if len(r.Result) > 0 && req.Tool != "tab_open" && req.Tool != "navigate" {
		e.applyResult(req.Tool, req.Client, a, nil) // Only those two read the result.
		return e.succeeded(req, r.Result, r.CDP)
	}
	m, failure := e.buildResult(req.Tool, req.Client, a, r)
	if failure != nil {
		return e.failed(req, *failure, r.CDP)
	}
	e.applyResult(req.Tool, req.Client, a, m)
	return e.succeeded(req, m, r.CDP)
}

func (e *Ext) onControl(l *link, req proto.Envelope) {
	if req.ID == "" {
		return // No caller can match a response.
	}
	e.mu.Lock()
	r, scripted := e.controls.take(req.Name)
	e.mu.Unlock()

	var resp *proto.Envelope
	switch {
	case r.Hold:
	case !scripted && !isControl(req.Name):
		resp = new(e.failed(req, proto.MustError(proto.CodeCDPError, fmt.Sprintf("no handler for control %q", req.Name),
			"Send a control that the extension has.", proto.SourceBuiltin), nil))
	case r.Error != nil:
		resp = new(e.failed(req, *r.Error, r.CDP))
	case len(r.Result) > 0:
		resp = new(e.succeeded(req, r.Result, r.CDP))
	default:
		resp = new(e.succeeded(req, nil, r.CDP))
	}
	e.deliver(l, nil, req.Client, r, resp)
}

func isControl(name string) bool {
	return slices.Contains([]string{proto.ControlPing, proto.ControlSetTabMode, proto.ControlBindPrompt, proto.ControlCancel}, name)
}

// succeeded returns a response that copies the id and client of req. Each caller
// has a request with an id and a result that checkReply or loadFixture accepted.
func (e *Ext) succeeded(req proto.Envelope, result any, cdp []string) proto.Envelope {
	env, err := proto.NewResponseOK(req.ID, result)
	if err != nil {
		panic(err)
	}
	env.V, env.Client, env.CDP = e.version, req.Client, cdp
	return env
}

// failed returns an error response that copies the id and client of req.
func (e *Ext) failed(req proto.Envelope, failure proto.Error, cdp []string) proto.Envelope {
	env := proto.NewResponseError(req.ID, failure)
	env.V, env.Client, env.CDP = e.version, req.Client, cdp
	return env
}

// mismatchError is a copy of the refusal of the extension for a daemon at protocol
// daemon and release version release (spec 17.6, protocol_mismatch). An empty
// release shows as "unknown" (rule E9).
func (e *Ext) mismatchError(daemon int, release string) proto.Error {
	fix := "Ask the user to run the LBA install command again, then to start the MCP client again."
	if daemon > e.version {
		fix = "Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome."
	}
	return proto.MustError(proto.CodeProtocolMismatch,
		fmt.Sprintf("version mismatch: the extension %s (protocol %d), the daemon %s (protocol %d)",
			e.extensionVersion, e.version, cmp.Or(release, "unknown"), daemon),
		fix, proto.SourceBuiltin)
}

func unknownTabError(tab string) proto.Error {
	return proto.MustError(proto.CodeUnknownTab, fmt.Sprintf("tab %s is not in this client's agent tab set", tab),
		"Call tab_open to get a new tab.", proto.SourceBuiltin)
}

func (e *Ext) sendEnvelope(l *link, env proto.Envelope) {
	body, err := proto.Encode(env)
	if err != nil {
		fmt.Fprintf(e.stderr, "fakeext: encode: %v\n", err)
		return
	}
	l.push(body)
}

// deliver applies the delay of r, sends resp if it is not nil, then sends the
// events of r. With no delay it sends on the read loop, in order of arrival. A
// delay does not stop the read loop, so a ping gets its answer during a slow
// call. Replies for one tab stay in order, as in the promise chain of each tab
// in the worker. A link that stops drops what is still waiting.
func (e *Ext) deliver(l *link, tab *int, client string, r Reply, resp *proto.Envelope) {
	delay, _ := time.ParseDuration(r.Delay) // An empty delay gives 0. The script check covers the rest.
	done := make(chan struct{})
	var prev chan struct{}
	if tab != nil {
		prev = l.tails[*tab]
		l.tails[*tab] = done
	}
	send := func() {
		if resp != nil {
			e.sendEnvelope(l, *resp)
		}
		for _, ev := range r.Events {
			frame, err := e.eventFrame(client, ev, false)
			if err != nil {
				fmt.Fprintln(e.stderr, err)
				continue
			}
			l.push(frame)
		}
	}
	if delay == 0 && (prev == nil || isClosed(prev)) {
		send()
		close(done)
		return
	}
	go func() {
		defer close(done)
		if prev != nil {
			select {
			case <-prev:
			case <-l.stopping:
				return
			}
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
			send()
		case <-l.stopping:
		}
	}()
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// recordLine is one line of Config.Record. It has message for an envelope, and
// bad for any other frame.
type recordLine struct {
	Seq     int             `json:"seq"`
	Link    int             `json:"link"`
	Time    time.Time       `json:"time"`
	Message json.RawMessage `json:"message,omitempty"`
	Bad     *string         `json:"bad,omitempty"`
}

func writeRecord(w io.Writer, r Record) error {
	line := recordLine{Seq: r.Seq, Link: r.Link, Time: r.Time}
	switch {
	case r.Err == nil:
		line.Message = r.Raw
	case len(r.Raw) > 0:
		line.Bad = new(string(r.Raw))
	default:
		line.Bad = new(r.Err.Error())
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(line) // One Write for the line.
}
