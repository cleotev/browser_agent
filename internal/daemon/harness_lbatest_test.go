//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

const (
	roleEnv = "LBA_DAEMON_TEST_ROLE" // "daemon" runs daemonRole.

	readyLine     = "ready"       // daemonRole prints it on stdout when serve starts.
	callEndPrefix = "call ended " // daemonRole prints it with the code at the end of a call.
)

// TestMain runs a role in a child process, because a signal test needs its own
// process. Other tests run here.
func TestMain(m *testing.M) {
	if os.Getenv(roleEnv) != "" {
		os.Exit(daemonRole())
	}
	code := m.Run()
	if n := guardHits.Load(); n > 0 && code == 0 {
		fmt.Fprintf(os.Stderr, "the Chrome guard refused %d starts\n", n)
		code = 1
	}
	os.Exit(code)
}

// daemonRole is Run with the real signals and timings, and a serve that acts as
// the MCP server does: it reads stdin to EOF, cancels its handlers at EOF, and
// waits for them. Each write to stdin starts one handler, which makes a Call. Only
// d.ctx can end that Call at a signal.
func daemonRole() int {
	cfg := Config{Identity: testIdentity(""), Stderr: os.Stderr}
	err := Run(context.Background(), cfg, func(ctx context.Context, d *Daemon) error {
		if !signal.Ignored(syscall.SIGPIPE) {
			return errors.New("SIGPIPE is not ignored")
		}
		fmt.Println(readyLine)
		handlers, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := &callWriter{ctx: handlers, d: d}
		err := serveStdin(ctx, io.TeeReader(os.Stdin, calls))
		if err == nil {
			cancel()
		}
		calls.open.Wait()
		return err
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon role:", err)
		return 1
	}
	return 0
}

// callWriter starts one Call for each write, and prints the code of its end.
type callWriter struct {
	ctx  context.Context
	d    *Daemon
	open sync.WaitGroup
}

func (w *callWriter) Write(p []byte) (int, error) {
	w.open.Go(func() {
		var code proto.ErrorCode
		if e := w.d.Call(w.ctx, "navigate", nil).Envelope.Error; e != nil {
			code = e.Code
		}
		fmt.Printf("%s%s\n", callEndPrefix, code)
	})
	return len(p), nil
}

// serveStdin returns nil at EOF on r, or ctx.Err().
func serveStdin(ctx context.Context, r io.Reader) error {
	eof := make(chan struct{})
	go func() {
		io.Copy(io.Discard, r)
		close(eof)
	}()
	select {
	case <-eof:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// testRoot makes a short root and points every path at it. t.Setenv keeps a test
// that calls it from being parallel.
func testRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "lba")
	if err != nil {
		t.Fatalf("root: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("LBA_TEST_ROOT", root)
	t.Setenv("LBA_TEST_CHROME_HOME", "") // A scratch home makes ChromePath real.
	return root
}

// socketPath returns the socket of this test process.
func socketPath(t *testing.T) string {
	t.Helper()
	p, err := paths.SocketPath(os.Getpid())
	if err != nil {
		t.Fatalf("socket path: %v", err)
	}
	return p
}

// pairingPath returns the pairing file of the current root.
func pairingPath(t *testing.T) string {
	t.Helper()
	p, err := paths.PairingPath()
	if err != nil {
		t.Fatalf("pairing path: %v", err)
	}
	return p
}

// fileGone reports whether path does not exist.
func fileGone(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lstat: %v", err)
	}
	return err != nil
}

// wantMode fails unless path has these permission bits.
func wantMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat: %v", err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s has mode %04o, want %04o", filepath.Base(path), got, want)
	}
}

// syncBuffer is a stderr that a test can read while the daemon writes.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// daemonOpts changes what startDaemon runs.
type daemonOpts struct {
	settings config.Settings
	tune     func(*timings)    // Changes the test timings.
	before   func(root string) // Runs after the root is made and before the daemon starts.
	// root, if not empty, is the root of an earlier daemon of the test, and no new
	// root is made. The two daemons have one socket path, and the later one takes the
	// name, so such a test dials no host.
	root string

	serve func(context.Context, *Daemon) error // Replaces the stdin wait. stop then only waits for it.
	outer mcp.Middleware                       // startMCPServer puts it around the server's middleware.
	store *pairing.Store                       // Replaces the store of the root, so two daemons can share one.
}

// testTimings has no start window and a ping that never comes, so a test drives
// each state by hand.
func testTimings() timings {
	return timings{
		startWait:   0,
		pendingWait: 500 * time.Millisecond,
		ping:        time.Hour,
		request:     5 * time.Second,
		linkGrace:   0,
		serveWait:   500 * time.Millisecond,

		launchWait:    50 * time.Millisecond,
		progressEvery: time.Hour,
	}
}

// testDaemon is a daemon that runs in this process.
type testDaemon struct {
	*Daemon
	root   string
	stderr *syncBuffer
	stop   func() // Closes stdin and waits for run. Safe to call more than once.
	procs  int    // The processes that the guard held before this daemon.
}

// startDaemon runs run on a goroutine, with a stdin pipe that stays open until
// stop or cleanup (SDK issue 1061). It returns when serve has started, and
// cleanup waits for run, so no test leaks into the next.
func startDaemon(t *testing.T, opts daemonOpts) *testDaemon {
	t.Helper()
	root := opts.root
	if root == "" {
		root = testRoot(t)
	} else {
		t.Setenv("LBA_TEST_ROOT", root)
	}
	if opts.before != nil {
		opts.before(root)
	}
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	tm := testTimings()
	if opts.tune != nil {
		opts.tune(&tm)
	}
	h := &testDaemon{root: root, stderr: &syncBuffer{}, procs: guardCount()}
	cfg := Config{Settings: opts.settings, Identity: testIdentity(""), Stderr: h.stderr}

	ready := make(chan *Daemon, 1)
	ended := make(chan error, 1)
	go func() {
		ended <- run(context.Background(), cfg, tm, func(ctx context.Context, d *Daemon) error {
			if opts.store != nil {
				d.mu.Lock()
				d.store = opts.store
				d.mu.Unlock()
			}
			ready <- d
			if opts.serve != nil {
				return opts.serve(ctx, d)
			}
			return serveStdin(ctx, stdinR)
		})
	}()
	h.stop = sync.OnceFunc(func() {
		stdinW.Close()
		select {
		case err := <-ended:
			if err != nil {
				t.Errorf("run: %v", err)
			}
		case <-time.After(deadline):
			t.Errorf("run did not return within %v", deadline)
		}
		stdinR.Close()
	})
	t.Cleanup(h.stop)
	select {
	case h.Daemon = <-ready:
	case err := <-ended:
		t.Fatalf("run ended at start: %v", err)
	case <-time.After(deadline):
		t.Fatalf("serve did not start within %v", deadline)
	}
	return h
}

// startMCPServer runs the daemon with its MCP server on an in-memory transport, and
// returns the client end. Give that end to connectClient, because the server runs
// until its client closes.
func startMCPServer(t *testing.T, opts daemonOpts) (*testDaemon, mcp.Transport) {
	t.Helper()
	server, client := mcp.NewInMemoryTransports()
	opts.serve = func(ctx context.Context, d *Daemon) error {
		s := d.newServer()
		if opts.outer != nil {
			s.AddReceivingMiddleware(opts.outer)
		}
		return s.Run(ctx, server)
	}
	return startDaemon(t, opts), client
}

// connectClient runs initialize as the client name. Its cleanup comes after the one
// of startDaemon, so it runs first and stop finds the server ended.
func connectClient(t *testing.T, transport mcp.Transport, name string) *mcp.ClientSession {
	t.Helper()
	return connectClientWith(t, transport, name, nil)
}

// connectClientWith is connectClient with these client options.
func connectClientWith(t *testing.T, transport mcp.Transport, name string, opts *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: name, Version: "0"}, opts)
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// startMCPDaemon is startMCPServer with a client that has done initialize.
func startMCPDaemon(t *testing.T, opts daemonOpts) (*testDaemon, *mcp.ClientSession) {
	t.Helper()
	h, transport := startMCPServer(t, opts)
	return h, connectClient(t, transport, "test-client")
}

// openLinks returns a copy of the table.
func (d *Daemon) openLinks() []*link {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]*link(nil), d.links...)
}

// fakeHost is the host side of one socket.
type fakeHost struct {
	c     net.Conn
	l     *link // The daemon side.
	lines *inbox

	mu   sync.Mutex // Guards ping.
	ping func(proto.Envelope)
}

// dial connects a fake host that reads its socket.
func (h *testDaemon) dial(t *testing.T) *fakeHost {
	t.Helper()
	return h.dialPinged(t, nil)
}

// dialPinged is dial with the function of onPing set before the first read, so a
// ping of a short ticker cannot reach the inbox first.
func (h *testDaemon) dialPinged(t *testing.T, ping func(proto.Envelope)) *fakeHost {
	t.Helper()
	f := h.dialStopped(t)
	f.onPing(ping)
	go f.read()
	return f
}

// dialStopped connects a fake host that never reads, so its socket fills. A test
// dials one host at a time, so the newest link is this host.
func (h *testDaemon) dialStopped(t *testing.T) *fakeHost {
	t.Helper()
	before := h.seen()
	c, err := net.Dial("unix", socketPath(t))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	waitUntil(t, "a new link", func() bool { return h.seen() > before })
	links := h.openLinks()
	return &fakeHost{c: c, l: links[len(links)-1], lines: newInbox()}
}

// connect dials a host for browser id and runs the start of the link.
func (h *testDaemon) connect(t *testing.T, id string) *fakeHost {
	t.Helper()
	f := h.dial(t)
	h.handshake(t, f, id)
	return f
}

// handshake runs start and waits for the table.
func (h *testDaemon) handshake(t *testing.T, f *fakeHost, id string) {
	t.Helper()
	f.start(t, id)
	h.waitStatus(t, f)
}

// start runs the normal start of a link and reads every line of it, so the next
// line on f comes from the test: the host hello, the daemon hello, the inner
// status, the repeat hello with the browser, the extension hello, and its inner
// status. No hello follows the last answer, because the content did not change.
func (f *fakeHost) start(t *testing.T, id string) {
	t.Helper()
	f.startWith(t, id, version.Release)
}

// startWith is start with a host hello of the release lba.
func (f *fakeHost) startWith(t *testing.T, id, lba string) {
	t.Helper()
	f.helloAs(t, proto.ProtocolVersion, lba)
	f.nextHello(t, "the daemon hello")
	f.answerStatus(t, id)
	f.nextHello(t, "the repeat hello")
	f.extHello(t, id, proto.ProtocolVersion)
	f.answerStatus(t, id)
}

// waitStatus waits until a status answer is in the table and no inner request is
// open on f.
func (h *testDaemon) waitStatus(t *testing.T, f *fakeHost) {
	t.Helper()
	waitUntil(t, "the status answer", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return f.l.statusDone && f.l.innerOpen == 0
	})
}

// waitBrowser waits until the link of f has a browser_id.
func (h *testDaemon) waitBrowser(t *testing.T, f *fakeHost) {
	t.Helper()
	waitUntil(t, "a known browser", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return f.l.browserID != ""
	})
}

// seen returns the seq of the newest link.
func (d *Daemon) seen() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.seq
}

// read moves socket lines to the inbox until the socket ends.
func (f *fakeHost) read() {
	lines := proto.NewLineReader(f.c)
	for {
		line, err := lines.ReadLine()
		if errors.Is(err, proto.ErrEmptyMessage) {
			continue
		}
		if err != nil {
			f.lines.shut(err)
			return
		}
		if f.handlePing(line) {
			continue
		}
		f.lines.put(line)
	}
}

// handlePing gives a ping of the ping loop to the function from onPing. With no
// function a ping goes to the inbox, as any line does.
func (f *fakeHost) handlePing(line []byte) bool {
	f.mu.Lock()
	ping := f.ping
	f.mu.Unlock()
	if ping == nil {
		return false
	}
	e, err := proto.Decode(line)
	if err != nil || e.Name != proto.ControlPing || !strings.HasPrefix(e.ID, f.l.pingPrefix) {
		return false
	}
	ping(e)
	return true
}

// onPing makes the read goroutine call fn for each ping, so a ping cannot get in
// the way of a test that reads other lines. fn must not call a method that ends
// the test.
func (f *fakeHost) onPing(fn func(proto.Envelope)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ping = fn
}

// send writes e to the daemon.
func (f *fakeHost) send(t *testing.T, e proto.Envelope) {
	t.Helper()
	raw, err := proto.Encode(e)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := proto.WriteLine(f.c, raw); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// hello sends the host hello with this protocol version.
func (f *fakeHost) hello(t *testing.T, protocol int) {
	t.Helper()
	f.helloAs(t, protocol, version.Release)
}

// helloAs sends the host hello with this protocol and the release lba. An empty
// lba leaves lba_version out, as a host of protocol 4 does (E9).
func (f *fakeHost) helloAs(t *testing.T, protocol int, lba string) {
	t.Helper()
	pid := os.Getpid()
	f.send(t, proto.Envelope{V: protocol, Type: proto.TypeEvent, Name: proto.EventHello,
		From: proto.FromHost, ProtocolVersion: protocol, LBAVersion: lba, HostPID: &pid})
}

// extHello sends the extension hello of browser id with this protocol version.
func (f *fakeHost) extHello(t *testing.T, id string, protocol int) {
	t.Helper()
	f.extHelloAs(t, id, protocol, "0.1.0")
}

// extHelloAs sends the extension hello of browser id with this protocol and the
// extension version ver.
func (f *fakeHost) extHelloAs(t *testing.T, id string, protocol int, ver string) {
	t.Helper()
	f.send(t, proto.Envelope{V: protocol, Type: proto.TypeEvent, Name: proto.EventHello,
		From: proto.FromExtension, ProtocolVersion: protocol, BrowserID: id, ExtensionVersion: &ver})
}

// ok sends an empty good answer to id.
func (f *fakeHost) ok(t *testing.T, id string) {
	t.Helper()
	e, err := proto.NewResponseOK(id, nil)
	if err != nil {
		t.Fatalf("response: %v", err)
	}
	f.send(t, e)
}

// nextStatus reads the inner browser_status request.
func (f *fakeHost) nextStatus(t *testing.T) proto.Envelope {
	t.Helper()
	req := f.next(t, "the inner browser_status")
	if req.Tool != "browser_status" || req.Inner == nil || !*req.Inner {
		t.Fatalf("want the inner browser_status, got %+v", req)
	}
	return req
}

// sendStatus answers the status request with this id for browser id. The result
// is the shared fixture, so these tests read the shape the extension sends.
func (f *fakeHost) sendStatus(t *testing.T, reqID, id string) {
	t.Helper()
	f.sendStatusWith(t, reqID, id, nil)
}

// sendStatusWith is sendStatus with the keys of extra added to the result.
func (f *fakeHost) sendStatusWith(t *testing.T, reqID, id string, extra map[string]any) {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal(fixtureFile(t, "results", "browser_status.json"), &result); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	result["browser_id"] = id
	maps.Copy(result, extra)
	e, err := proto.NewResponseOK(reqID, result)
	if err != nil {
		t.Fatalf("response: %v", err)
	}
	f.send(t, e)
}

// answerStatus reads the inner browser_status request and answers for browser id.
func (f *fakeHost) answerStatus(t *testing.T, id string) {
	t.Helper()
	f.sendStatus(t, f.nextStatus(t).ID, id)
}

// nextHello reads a daemon hello.
func (f *fakeHost) nextHello(t *testing.T, want string) proto.Envelope {
	t.Helper()
	e := f.next(t, want)
	if e.Name != proto.EventHello || e.From != proto.FromDaemon {
		t.Fatalf("want %s, got %+v", want, e)
	}
	return e
}

// next returns the next line from the daemon, checked against the schema.
func (f *fakeHost) next(t *testing.T, want string) proto.Envelope {
	t.Helper()
	raw := f.lines.next(t, want)
	checkOutbound(t, raw)
	e, err := proto.Decode(raw)
	if err != nil {
		t.Fatalf("want %s: decode: %v", want, err)
	}
	return e
}

// close ends the socket from the host side.
func (f *fakeHost) close() { f.c.Close() }

// flush returns the lines that the daemon wrote to f so far. It puts a sentinel in
// the link queue and reads up to it. The queue is first in, first out, so any line
// of an earlier call comes before the sentinel. This proves "no request left" with
// no sleep.
func (h *testDaemon) flush(t *testing.T, f *fakeHost) []proto.Envelope {
	t.Helper()
	id := "flush-" + newID()
	e, err := proto.NewControl(id, proto.ControlPing, nil)
	if err != nil {
		t.Fatalf("control: %v", err)
	}
	m, err := h.seal(e)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	if !f.l.enqueue(ctx, m) {
		t.Fatal("enqueue failed")
	}
	var got []proto.Envelope
	for {
		e := f.next(t, "the flush sentinel")
		if e.ID == id {
			return got
		}
		got = append(got, e)
	}
}

// inbox is an unbounded queue from a reader goroutine to the test goroutine.
type inbox struct {
	mu    sync.Mutex
	items [][]byte
	ended bool
	err   error
	wake  chan struct{}
}

func newInbox() *inbox { return &inbox{wake: make(chan struct{}, 1)} }

func (b *inbox) signal() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *inbox) put(v []byte) {
	b.mu.Lock()
	b.items = append(b.items, v)
	b.mu.Unlock()
	b.signal()
}

// shut marks the end of the stream.
func (b *inbox) shut(err error) {
	b.mu.Lock()
	b.ended, b.err = true, err
	b.mu.Unlock()
	b.signal()
}

// poll returns the next item if one is there, and whether the stream has ended.
func (b *inbox) poll() (v []byte, ok, ended bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.items) == 0 {
		return nil, false, b.ended
	}
	v, b.items = b.items[0], b.items[1:]
	return v, true, b.ended
}

// next returns the next item, or fails the test at the deadline or the end of
// the stream.
func (b *inbox) next(t *testing.T, want string) []byte {
	t.Helper()
	timer := time.NewTimer(deadline)
	defer timer.Stop()
	for {
		v, ok, ended := b.poll()
		switch {
		case ok:
			return v
		case ended:
			t.Fatalf("want %s: the stream ended (%v)", want, b.err)
		}
		select {
		case <-b.wake:
		case <-timer.C:
			t.Fatalf("want %s: nothing within %v", want, deadline)
		}
	}
}

// messageSchema is the root of messages.schema.json, resolved once.
var messageSchema = sync.OnceValues(func() (*jsonschema.Resolved, error) { return resolveSchema("messages.schema.json") })

// checkOutbound fails the test unless raw is a valid message.
func checkOutbound(t *testing.T, raw []byte) {
	t.Helper()
	rs, err := messageSchema()
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("outbound line: %v", err)
	}
	if err := rs.Validate(v); err != nil {
		t.Errorf("outbound line fails the schema: %s", clip(raw))
	}
}

// clip returns raw, short enough for a test log.
func clip(raw []byte) string {
	if len(raw) > 200 {
		return string(raw[:200]) + "..."
	}
	return string(raw)
}

// roleCmd returns a daemonRole child. GORACE, because the race runtime otherwise
// sleeps 1 s at exit.
func roleCmd(t *testing.T) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), roleEnv+"=daemon", "GORACE=atexit_sleep_ms=0")
	return cmd
}

// childReport fails the test on a data race in a child, which does not reach this
// process.
func childReport(t *testing.T, stderr string) {
	t.Helper()
	if strings.Contains(stderr, "DATA RACE") {
		t.Errorf("child reported a data race:\n%s", stderr)
	}
}
