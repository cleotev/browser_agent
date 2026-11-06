package host

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/cleotev/browser_agent/internal/proto"
)

const (
	roleEnv = "LBA_HOST_TEST_ROLE" // "host" or "daemon".
	dirEnv  = "LBA_HOST_TEST_DIR"  // The socket directory.
	waitEnv = "LBA_HOST_TEST_WAIT" // "1": a daemon binds and waits for !listen.

	deadline = 10 * time.Second // The limit of every wait on a real signal.
	pollGap  = 5 * time.Millisecond
)

// TestMain runs a role in a child process. The relay needs real pipes, a real
// pid for each daemon, and a process that can be stopped or killed.
func TestMain(m *testing.M) {
	switch os.Getenv(roleEnv) {
	case "host":
		os.Exit(hostRole())
	case "daemon":
		os.Exit(daemonRole())
	}
	os.Exit(m.Run())
}

// hostRole is runHost with each dial try printed to stderr, because a refused
// connect leaves no other trace.
func hostRole() int {
	dial := dialSocket
	dialSocket = func(path string) (net.Conn, error) {
		fmt.Fprintf(os.Stderr, "dial %s\n", strings.TrimSuffix(filepath.Base(path), ".sock"))
		return dial(path)
	}
	if err := Run(os.Getenv(dirEnv), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "lba %v\n", err)
		return 1
	}
	return 0
}

// daemonRoleState is the state of the daemon role.
type daemonRoleState struct {
	mu   sync.Mutex // Guards cur.
	cur  net.Conn
	outM sync.Mutex // One line at a time on stdout.
	fd   int
}

func (s *daemonRoleState) say(line []byte) {
	s.outM.Lock()
	defer s.outM.Unlock()
	os.Stdout.Write(append(bytes.Clone(line), '\n'))
}

// listen starts the accept loop. A loop, so a reconnect works.
func (s *daemonRoleState) listen() error {
	if err := unix.Listen(s.fd, 128); err != nil {
		return err
	}
	f := os.NewFile(uintptr(s.fd), "listener")
	l, err := net.FileListener(f)
	if err != nil {
		return err
	}
	f.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.cur = c
			s.mu.Unlock()
			go s.bridge(c)
		}
	}()
	return nil
}

// bridge copies raw socket lines to stdout, then reports the end of the socket.
func (s *daemonRoleState) bridge(c net.Conn) {
	r := bufio.NewReaderSize(c, 64<<10)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			s.say([]byte("!eof"))
			return
		}
		s.say(line[:len(line)-1])
	}
}

func (s *daemonRoleState) conn() net.Conn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

// flood writes n event lines with a rising seq and reports how many went out.
func (s *daemonRoleState) flood(n, size int) {
	pad := strings.Repeat("x", size)
	wrote := 0
	if c := s.conn(); c != nil {
		for i := range n {
			line := fmt.Sprintf(`{"v":1,"type":"event","name":"flood","seq":%d,"pad":"%s"}`+"\n", i, pad)
			if _, err := io.WriteString(c, line); err != nil {
				break
			}
			wrote++
		}
	}
	s.say(fmt.Appendf(nil, "!wrote %d", wrote))
}

// daemonRole binds <dir>/<pid>.sock and bridges the socket to stdin and stdout.
// The file is never unlinked, so a killed or exited daemon leaves a stale file.
func daemonRole() int {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err == nil {
		path := filepath.Join(os.Getenv(dirEnv), strconv.Itoa(os.Getpid())+".sock")
		err = unix.Bind(fd, &unix.SockaddrUnix{Name: path})
	}
	s := &daemonRoleState{fd: fd}
	if err == nil && os.Getenv(waitEnv) != "1" {
		err = s.listen()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon:", err)
		return 1
	}
	s.say([]byte("!bound"))

	in := bufio.NewReaderSize(os.Stdin, 64<<10)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return 0 // The test is gone.
		}
		line = line[:len(line)-1]
		text := string(line)
		switch {
		case text == "!listen":
			if err := s.listen(); err != nil {
				fmt.Fprintln(os.Stderr, "daemon:", err)
				return 1
			}
		case text == "!exit":
			return 0
		case strings.HasPrefix(text, "!flood "):
			var n, size int
			if _, err := fmt.Sscanf(text, "!flood %d %d", &n, &size); err != nil {
				fmt.Fprintln(os.Stderr, "daemon:", err)
				return 1
			}
			s.flood(n, size)
		default:
			if c := s.conn(); c != nil {
				c.Write(append(line, '\n'))
			}
		}
	}
}

// inbox is an unbounded queue from a reader goroutine to the test goroutine.
type inbox[T any] struct {
	mu     sync.Mutex
	items  []T
	closed bool
	err    error
	wake   chan struct{}
}

func newInbox[T any]() *inbox[T] { return &inbox[T]{wake: make(chan struct{}, 1)} }

func (b *inbox[T]) signal() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *inbox[T]) put(v T) {
	b.mu.Lock()
	b.items = append(b.items, v)
	b.mu.Unlock()
	b.signal()
}

// shut marks the end of the stream. err is nil at a normal EOF.
func (b *inbox[T]) shut(err error) {
	b.mu.Lock()
	b.closed, b.err = true, err
	b.mu.Unlock()
	b.signal()
}

// poll returns the next item if one is there.
func (b *inbox[T]) poll() (v T, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.items) == 0 {
		return v, false
	}
	v = b.items[0]
	b.items = b.items[1:]
	return v, true
}

// next returns the next item, or fails the test at the deadline or the end of
// the stream.
func (b *inbox[T]) next(t *testing.T, want string) T {
	t.Helper()
	timer := time.NewTimer(deadline)
	defer timer.Stop()
	for {
		if v, ok := b.poll(); ok {
			return v
		}
		b.mu.Lock()
		closed, err := b.closed, b.err
		b.mu.Unlock()
		if closed {
			if v, ok := b.poll(); ok {
				return v
			}
			t.Fatalf("want %s: the stream ended (%v)", want, err)
		}
		select {
		case <-b.wake:
		case <-timer.C:
			t.Fatalf("want %s: nothing within %v", want, deadline)
		}
	}
}

// logTail holds the stderr lines of a child.
type logTail struct {
	mu    sync.Mutex
	lines []string
}

func (l *logTail) add(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, line)
}

func (l *logTail) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

// count returns how many lines equal line.
func (l *logTail) count(line string) int {
	n := 0
	for _, s := range l.all() {
		if s == line {
			n++
		}
	}
	return n
}

// wait returns when at least n lines equal line.
func (l *logTail) wait(t *testing.T, line string, n int) {
	t.Helper()
	waitUntil(t, fmt.Sprintf("%d of stderr line %q", n, line), func() bool { return l.count(line) >= n })
}

// drain reads r to EOF into the tail and closes done.
func (l *logTail) drain(r io.Reader, done chan<- struct{}) {
	defer close(done)
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			l.add(strings.TrimSuffix(line, "\n"))
		}
		if err != nil {
			return
		}
	}
}

// reportChild logs a child's stderr on failure. A data race in a child prints to
// its stderr and does not reach this process, so it fails the test here.
func reportChild(t *testing.T, name string, l *logTail) {
	t.Helper()
	lines := l.all()
	for _, s := range lines {
		if strings.Contains(s, "DATA RACE") {
			t.Errorf("%s reported a data race", name)
			break
		}
	}
	if t.Failed() {
		t.Logf("%s stderr:\n%s", name, strings.Join(lines, "\n"))
	}
}

// childEnv returns the environment of a role. GORACE, because the race runtime
// otherwise sleeps 1 s at exit, which is the bound of TestExitWithin1s.
func childEnv(role, dir string, extra ...string) []string {
	env := append(os.Environ(), roleEnv+"="+role, dirEnv+"="+dir, "GORACE=atexit_sleep_ms=0")
	return append(env, extra...)
}

func testExe(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

func pipe(t *testing.T) (r, w *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	return r, w
}

// spawn starts a role with env and returns its process and the test's ends of its
// pipes.
func spawn(t *testing.T, env []string) (cmd *exec.Cmd, stdin, stdout, stderr *os.File) {
	t.Helper()
	inR, inW := pipe(t)
	outR, outW := pipe(t)
	errR, errW := pipe(t)
	cmd = exec.Command(testExe(t))
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = inR, outW, errW
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	inR.Close()
	outW.Close()
	errW.Close()
	return cmd, inW, outR, errR
}

// writeAll writes data, or fails at the deadline if the reader stopped reading.
// The parent's end of an os.Pipe is pollable, so the deadline holds.
func writeAll(f *os.File, data []byte) error {
	if err := f.SetWriteDeadline(time.Now().Add(deadline)); err != nil {
		return err
	}
	_, err := f.Write(data)
	return err
}

// fakeHost is a host in a child process. In place of Chrome, the test holds its
// stdin and stdout.
type fakeHost struct {
	dir     string
	cmd     *exec.Cmd
	stdin   *os.File
	stdout  *os.File
	frames  *inbox[[]byte]
	log     *logTail
	logDone chan struct{}
	exited  chan struct{}
}

// startHost starts a host and reads its stdout into h.frames.
func startHost(t *testing.T, dir string) *fakeHost {
	t.Helper()
	h := launchHost(t, dir)
	h.readFrames()
	return h
}

// readFrames starts the reader of stdout. A test that wants frames to pile up in
// the host calls launchHost, and this later.
func (h *fakeHost) readFrames() {
	go func() {
		for {
			body, err := proto.ReadNative(h.stdout)
			switch {
			case err == nil:
				h.frames.put(body)
			case err == io.EOF:
				h.frames.shut(nil)
				return
			default:
				h.frames.shut(err)
				return
			}
		}
	}()
}

// launchHost starts a host, and nothing reads its stdout.
func launchHost(t *testing.T, dir string) *fakeHost {
	t.Helper()
	cmd, stdin, stdout, stderr := spawn(t, childEnv("host", dir))

	h := &fakeHost{
		dir:     dir,
		cmd:     cmd,
		stdin:   stdin,
		stdout:  stdout,
		frames:  newInbox[[]byte](),
		log:     new(logTail),
		logDone: make(chan struct{}),
		exited:  make(chan struct{}),
	}
	go h.log.drain(stderr, h.logDone)
	go func() {
		cmd.Wait()
		close(h.exited)
	}()
	t.Cleanup(func() {
		h.stdin.Close()
		select {
		case <-h.exited:
		case <-time.After(deadline):
			t.Errorf("host did not exit within %v of stdin closing", deadline)
			cmd.Process.Kill()
			<-h.exited
		}
		<-h.logDone
		stderr.Close()
		h.stdout.Close()
		reportChild(t, "host", h.log)
	})
	return h
}

// write puts raw bytes on the host's stdin.
func (h *fakeHost) write(t *testing.T, raw []byte) {
	t.Helper()
	if err := writeAll(h.stdin, raw); err != nil {
		t.Fatalf("write %d bytes to host stdin: %v", len(raw), err)
	}
}

// send writes body as one native frame.
func (h *fakeHost) send(t *testing.T, body []byte) {
	t.Helper()
	h.write(t, proto.AppendNative(nil, body))
}

// frame returns the next stdout frame.
func (h *fakeHost) frame(t *testing.T) []byte {
	t.Helper()
	return h.frames.next(t, "a stdout frame")
}

// waitGone reads frames up to client_gone for client and returns the frames
// before it.
func (h *fakeHost) waitGone(t *testing.T, client string) [][]byte {
	t.Helper()
	var before [][]byte
	for {
		f := h.frames.next(t, "client_gone for "+client)
		if isGone(t, f, client) {
			return before
		}
		before = append(before, f)
	}
}

// wantGoneNext checks that no frame comes before client_gone for client.
func (h *fakeHost) wantGoneNext(t *testing.T, client string) {
	t.Helper()
	if before := h.waitGone(t, client); len(before) != 0 {
		t.Fatalf("%d frames before client_gone, want 0", len(before))
	}
}

// waitExit returns the end state of the host.
func (h *fakeHost) waitExit(t *testing.T) *os.ProcessState {
	t.Helper()
	select {
	case <-h.exited:
		return h.cmd.ProcessState
	case <-time.After(deadline):
		t.Fatalf("host did not exit within %v", deadline)
		return nil
	}
}

var sentinels atomic.Int64

// sentinel sends an untagged event. Stdin is FIFO, so a daemon whose next line is
// the sentinel received nothing that the test sent before it.
func (h *fakeHost) sentinel(t *testing.T) string {
	t.Helper()
	name := fmt.Sprintf("sentinel-%d", sentinels.Add(1))
	h.send(t, fmt.Appendf(nil, `{"v":1,"type":"event","name":%q}`, name))
	return name
}

// fakeDaemon is a daemon in a child process.
type fakeDaemon struct {
	cmd    *exec.Cmd
	client string
	path   string
	stdin  *os.File
	lines  *inbox[string]
	log    *logTail
	reaped bool
}

// startDaemon starts a daemon that listens as soon as it binds.
func startDaemon(t *testing.T, dir string) *fakeDaemon { t.Helper(); return launchDaemon(t, dir, "0") }

// startBoundDaemon starts a daemon that binds and listens only on !listen.
func startBoundDaemon(t *testing.T, dir string) *fakeDaemon {
	t.Helper()
	return launchDaemon(t, dir, "1")
}

func launchDaemon(t *testing.T, dir, wait string) *fakeDaemon {
	t.Helper()
	cmd, stdin, stdout, stderr := spawn(t, childEnv("daemon", dir, waitEnv+"="+wait))

	client := strconv.Itoa(cmd.Process.Pid)
	d := &fakeDaemon{
		cmd:    cmd,
		client: client,
		path:   filepath.Join(dir, client+".sock"),
		stdin:  stdin,
		lines:  newInbox[string](),
		log:    new(logTail),
	}
	logDone := make(chan struct{})
	go d.log.drain(stderr, logDone)
	go func() {
		r := bufio.NewReaderSize(stdout, 64<<10)
		for {
			line, err := r.ReadBytes('\n')
			if err != nil {
				d.lines.shut(nil)
				return
			}
			d.lines.put(string(line[:len(line)-1]))
		}
	}()
	t.Cleanup(func() {
		if !d.reaped {
			syscall.Kill(cmd.Process.Pid, syscall.SIGCONT) // A stopped child must not stay.
			cmd.Process.Kill()
			cmd.Wait()
		}
		d.stdin.Close()
		<-logDone
		stderr.Close()
		stdout.Close()
		reportChild(t, "daemon "+client, d.log)
	})
	return d
}

// send writes one line to the daemon's stdin. The daemon must not be stopped.
func (d *fakeDaemon) send(t *testing.T, line string) {
	t.Helper()
	if err := writeAll(d.stdin, []byte(line+"\n")); err != nil {
		t.Fatalf("write to daemon %s stdin: %v", d.client, err)
	}
}

// next returns the next socket line. It skips the line that reports setup.
func (d *fakeDaemon) next(t *testing.T, want string) string {
	t.Helper()
	for {
		line := d.lines.next(t, want+" on daemon "+d.client)
		if line != "!bound" {
			return line
		}
	}
}

// waitFor reads lines until one equals want.
func (d *fakeDaemon) waitFor(t *testing.T, want string) {
	t.Helper()
	for d.lines.next(t, want+" on daemon "+d.client) != want {
	}
}

// hello checks that the next socket line is the host hello, and returns it.
func (d *fakeDaemon) hello(t *testing.T) proto.Envelope {
	t.Helper()
	line := d.next(t, "the host hello")
	e, ok := hostHello(line)
	if !ok {
		t.Fatalf("first line on daemon %s is not the host hello: %q", d.client, clip(line))
	}
	return e
}

// hostHello reports whether line is the host hello, and returns it.
func hostHello(line string) (proto.Envelope, bool) {
	e, err := proto.Decode([]byte(line))
	return e, err == nil && e.Name == proto.EventHello && e.From == proto.FromHost && e.HostPID != nil
}

// wantSentinel checks that the next socket line is the event name.
func (d *fakeDaemon) wantSentinel(t *testing.T, name string) {
	t.Helper()
	line := d.next(t, name)
	if got := eventName(t, []byte(line)); got != name {
		t.Fatalf("daemon %s: next line is %q, want the event %s, so an earlier message arrived", d.client, clip(line), name)
	}
}

// sawHello reads the lines that are there and reports if one is a host hello.
func (d *fakeDaemon) sawHello() bool {
	for {
		line, ok := d.lines.poll()
		if !ok {
			return false
		}
		if _, ok := hostHello(line); ok {
			return true
		}
	}
}

func (d *fakeDaemon) signal(t *testing.T, sig syscall.Signal) {
	t.Helper()
	if err := syscall.Kill(d.cmd.Process.Pid, sig); err != nil {
		t.Fatalf("signal %v to daemon %s: %v", sig, d.client, err)
	}
}

func (d *fakeDaemon) stop(t *testing.T) { t.Helper(); d.signal(t, syscall.SIGSTOP) }
func (d *fakeDaemon) cont(t *testing.T) { t.Helper(); d.signal(t, syscall.SIGCONT) }
func (d *fakeDaemon) kill(t *testing.T) { t.Helper(); d.signal(t, syscall.SIGKILL) }

// reap waits for the end of a daemon. Until this runs, a dead daemon is a zombie
// and kill(pid, 0) still succeeds.
func (d *fakeDaemon) reap(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		d.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
		d.reaped = true
	case <-time.After(deadline):
		t.Fatalf("daemon %s did not end within %v", d.client, deadline)
	}
}

// tempDir returns a short folder with mode 0700. A socket path has a small limit,
// so this is not t.TempDir, and never paths.SocketDir.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lba")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// waitUntil polls cond until it holds, or fails the test at the deadline.
func waitUntil(t *testing.T, want string, cond func() bool) {
	t.Helper()
	end := time.Now().Add(deadline)
	for !cond() {
		if time.Now().After(end) {
			t.Fatalf("want %s: not true within %v", want, deadline)
		}
		time.Sleep(pollGap)
	}
}

// nudgeUntil makes directory events until cond holds. A round starts only on an
// event, and an event can come just before the name is free, so one is not enough.
func nudgeUntil(t *testing.T, dir, want string, cond func() bool) {
	t.Helper()
	path := filepath.Join(dir, "nudge")
	waitUntil(t, want, func() bool {
		if cond() {
			return true
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return false
	})
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// waitNoFile returns when path is gone.
func waitNoFile(t *testing.T, path string) {
	t.Helper()
	waitUntil(t, path+" removed", func() bool { return !exists(t, path) })
}

// deadPID returns the pid of a reaped process.
func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("/usr/bin/true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

// bindOnly leaves a socket file with no listener behind it.
func bindOnly(t *testing.T, path string) {
	t.Helper()
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if err := unix.Bind(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		t.Fatal(err)
	}
}

// staleDaemonFile leaves the file of a real daemon that was killed and reaped.
func staleDaemonFile(t *testing.T, dir string) string {
	t.Helper()
	d := startDaemon(t, dir)
	d.waitFor(t, "!bound")
	d.kill(t)
	d.reap(t)
	if !exists(t, d.path) {
		t.Fatalf("killed daemon left no file at %s", d.path)
	}
	return d.path
}

// relay starts a host and n connected daemons, each past its hello.
func relay(t *testing.T, n int) (*fakeHost, []*fakeDaemon) {
	t.Helper()
	dir := tempDir(t)
	h := startHost(t, dir)
	ds := make([]*fakeDaemon, n)
	for i := range ds {
		ds[i] = startDaemon(t, dir)
		ds[i].hello(t)
	}
	return h, ds
}

// checkRelay shows that d relays both ways.
func checkRelay(t *testing.T, h *fakeHost, d *fakeDaemon) {
	t.Helper()
	d.send(t, `{"v":1,"type":"event","name":"up"}`)
	if got := clientOf(t, h.frame(t)); got != d.client {
		t.Fatalf("frame from daemon %s has client %q", d.client, got)
	}
	name := fmt.Sprintf("down-%d", sentinels.Add(1))
	h.send(t, eventTo(d.client, name))
	d.wantSentinel(t, name)
}

// eventTo returns an event tagged for client.
func eventTo(client, name string) []byte {
	return fmt.Appendf(nil, `{"v":1,"type":"event","client":%q,"name":%q}`, client, name)
}

// padded returns a message of type kind with about size bytes of padding.
func padded(kind, client string, size int) []byte {
	return fmt.Appendf(nil, `{"v":1,"type":%q,"client":%q,"name":"pad","pad":"%s"}`, kind, client, strings.Repeat("x", size))
}

// requestOf returns a request of exactly size bytes.
func requestOf(size int) string {
	const head, tail = `{"v":1,"type":"request","id":"r","pad":"`, `"}`
	return head + strings.Repeat("x", size-len(head)-len(tail)) + tail
}

func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse %q: %v", clip(string(raw)), err)
	}
	return m
}

func text(t *testing.T, raw []byte, key string) string {
	t.Helper()
	s, _ := decode(t, raw)[key].(string)
	return s
}

func clientOf(t *testing.T, raw []byte) string  { t.Helper(); return text(t, raw, "client") }
func eventName(t *testing.T, raw []byte) string { t.Helper(); return text(t, raw, "name") }

func isGone(t *testing.T, raw []byte, client string) bool {
	t.Helper()
	return eventName(t, raw) == proto.EventClientGone && clientOf(t, raw) == client
}

// sameJSON fails unless got and want are the same JSON value.
func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	if !reflect.DeepEqual(decode(t, got), decode(t, []byte(want))) {
		t.Fatalf("got %s, want the same JSON as %s", clip(string(got)), want)
	}
}

// clip keeps a failure message short.
func clip(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}
