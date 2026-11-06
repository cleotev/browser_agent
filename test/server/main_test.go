package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// waitLimit bounds every wait on a real goroutine, so a bug fails and does not hang.
const waitLimit = 10 * time.Second

// logSink is a log writer that tests can read while the handler writes.
type logSink struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	writes int
	wrote  chan struct{} // gets a value after a write, if nothing is waiting in it
}

func newLogSink() *logSink { return &logSink{wrote: make(chan struct{}, 1)} }

func (s *logSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes++
	select {
	case s.wrote <- struct{}{}:
	default:
	}
	return s.buf.Write(p)
}

// lines returns the log lines with no line end. It fails if the log does not end
// in a line end.
func (s *logSink) lines(t *testing.T) []string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	return splitLines(t, s.buf.String())
}

func splitLines(t *testing.T, log string) []string {
	t.Helper()
	if log == "" {
		return nil
	}
	if !strings.HasSuffix(log, "\n") {
		t.Fatalf("log does not end in a line end: %q", log)
	}
	return strings.Split(strings.TrimSuffix(log, "\n"), "\n")
}

func pagesDir(t *testing.T) string {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "test", "pages")
}

// startServer serves a handler on a free port and returns its URL and log.
func startServer(t *testing.T, o Options) (string, *logSink) {
	t.Helper()
	sink := newLogSink()
	if o.Pages == "" {
		o.Pages = pagesDir(t)
	}
	o.Log = sink
	srv := httptest.NewServer(newHandler(o))
	t.Cleanup(srv.Close)
	return srv.URL, sink
}

// get sends a GET with the given headers. An empty value sends an empty header.
func get(t *testing.T, target string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func decodeLine(t *testing.T, line string) logLine {
	t.Helper()
	var l logLine
	if err := json.Unmarshal([]byte(line), &l); err != nil {
		t.Fatalf("bad log line %q: %v", line, err)
	}
	return l
}

var threeHeaders = map[string]string{
	"Sec-Fetch-User": "?1",
	"Sec-Fetch-Site": "none",
	"Referer":        "http://example.test/a?b=1&c=2",
}

// threeHeadersLine matches the whole line, so it pins the key order and shows
// that & in a value stays unescaped.
var threeHeadersLine = regexp.MustCompile(`^\{"time":"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z","method":"GET","path":"/text\.html\?x=1",` +
	`"sec_fetch_user":"\?1","sec_fetch_site":"none","referer":"http://example\.test/a\?b=1&c=2"\}$`)

func TestLogShowsThreeHeaders(t *testing.T) { // T-S1
	base, sink := startServer(t, Options{})
	resp, _ := get(t, base+"/text.html?x=1", threeHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	lines := sink.lines(t)
	if len(lines) != 1 {
		t.Fatalf("got %d lines: %q", len(lines), lines)
	}
	if !threeHeadersLine.MatchString(lines[0]) {
		t.Errorf("line %q does not match %s", lines[0], threeHeadersLine)
	}
}

func TestLogAbsentHeadersAreNull(t *testing.T) { // T-S2
	base, sink := startServer(t, Options{})
	get(t, base+"/text.html", nil)
	get(t, base+"/text.html", map[string]string{"Sec-Fetch-User": "", "Sec-Fetch-Site": "", "Referer": ""})
	lines := sink.lines(t)
	if len(lines) != 2 {
		t.Fatalf("got %d lines: %q", len(lines), lines)
	}
	if want := `"sec_fetch_user":null,"sec_fetch_site":null,"referer":null}`; !strings.HasSuffix(lines[0], want) {
		t.Errorf("absent: line %q does not end in %s", lines[0], want)
	}
	if want := `"sec_fetch_user":"","sec_fetch_site":"","referer":""}`; !strings.HasSuffix(lines[1], want) {
		t.Errorf("empty: line %q does not end in %s", lines[1], want)
	}
}

func TestLogOneLinePerRequest(t *testing.T) { // T-S3
	const n = 20
	base, sink := startServer(t, Options{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			resp, err := http.Get(fmt.Sprintf("%s/text.html?n=%d", base, i))
			if err != nil {
				t.Error(err)
				return
			}
			resp.Body.Close()
		})
	}
	wg.Wait()

	lines := sink.lines(t)
	if len(lines) != n {
		t.Fatalf("got %d lines, want %d: %q", len(lines), n, lines)
	}
	sink.mu.Lock()
	writes := sink.writes
	sink.mu.Unlock()
	if writes != n {
		t.Errorf("got %d writes, want one per line", writes)
	}
	seen := map[string]bool{}
	for _, line := range lines {
		seen[decodeLine(t, line).Path] = true
	}
	for i := range n {
		if p := fmt.Sprintf("/text.html?n=%d", i); !seen[p] {
			t.Errorf("no line for %s", p)
		}
	}
}

func TestLogWrittenBeforeSlowResponse(t *testing.T) { // T-S4
	base, sink := startServer(t, Options{SlowDelay: time.Hour})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/slow.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
			t.Error("the request got a response during the delay")
		}
	}()

	select {
	case <-sink.wrote:
	case <-time.After(waitLimit):
		t.Fatal("no log line during the delay")
	}
	if p := decodeLine(t, sink.lines(t)[0]).Path; p != "/slow.html" {
		t.Errorf("path %q", p)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(waitLimit):
		t.Fatal("the client did not end")
	}
}

func TestStatus204(t *testing.T) { // T-S5
	base, sink := startServer(t, Options{})
	resp, body := get(t, base+"/204", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status %d", resp.StatusCode)
	}
	if body != "" {
		t.Errorf("body %q", body)
	}
	if lines := sink.lines(t); len(lines) != 1 || decodeLine(t, lines[0]).Path != "/204" {
		t.Errorf("log %q", lines)
	}
}

// timedGet runs one GET directly on h and returns the time it took on the bubble
// clock, so the numbers are exact. Only call it inside a synctest bubble.
func timedGet(h http.Handler, target string) (time.Duration, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return time.Since(start), rec
}

func TestSlowDelayedOthersNot(t *testing.T) { // T-S6
	pages := pagesDir(t)
	synctest.Test(t, func(t *testing.T) {
		const delay = 300 * time.Millisecond
		h := newHandler(Options{Pages: pages, Log: io.Discard, SlowDelay: delay})
		took, rec := timedGet(h, "/slow.html")
		if took != delay {
			t.Errorf("/slow.html took %v, want %v", took, delay)
		}
		if !strings.Contains(rec.Body.String(), "LBA-SLOW-MARKER") {
			t.Errorf("/slow.html body %q", rec.Body)
		}
		for _, target := range []string{"/text.html", "/204", "/missing.html"} {
			if took, _ := timedGet(h, target); took != 0 {
				t.Errorf("%s took %v", target, took)
			}
		}
	})
}

func TestSlowDefaultIsTwoSeconds(t *testing.T) { // T-S7
	pages := pagesDir(t)
	synctest.Test(t, func(t *testing.T) {
		h := newHandler(Options{Pages: pages, Log: io.Discard})
		if took, _ := timedGet(h, "/slow.html"); took != 2*time.Second {
			t.Errorf("took %v, want 2s", took)
		}
	})
}

func TestSlowClientGoneReturns(t *testing.T) { // T-S8
	pages := pagesDir(t)
	synctest.Test(t, func(t *testing.T) {
		h := newHandler(Options{Pages: pages, Log: io.Discard, SlowDelay: time.Hour})
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(time.Second)
			cancel()
		}()
		rec := httptest.NewRecorder()
		start := time.Now()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/slow.html", nil).WithContext(ctx))
		if took := time.Since(start); took != time.Second {
			t.Errorf("took %v, want the 1s until the client left", took)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("body %q", rec.Body)
		}
	})
}

func TestMissingPage404Logged(t *testing.T) { // T-S9
	base, sink := startServer(t, Options{})
	resp, _ := get(t, base+"/missing.html?q=1", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status %d", resp.StatusCode)
	}
	if lines := sink.lines(t); len(lines) != 1 || decodeLine(t, lines[0]).Path != "/missing.html?q=1" {
		t.Errorf("log %q", lines)
	}
}

func TestNoStoreHeader(t *testing.T) { // T-S10
	base, _ := startServer(t, Options{SlowDelay: time.Millisecond})
	for _, target := range []string{"/text.html", "/slow.html", "/204", "/missing.html", "/"} {
		resp, _ := get(t, base+target, nil)
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: status %d, Cache-Control %q", target, resp.StatusCode, got)
		}
	}
}

func TestPathEscapeRefused(t *testing.T) { // T-S11
	const secret = "LBA-SECRET"
	parent := t.TempDir()
	pages := filepath.Join(parent, "pages")
	if err := os.Mkdir(pages, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "secret.txt"), []byte(secret), 0o644); err != nil {
		t.Fatal(err)
	}
	base, _ := startServer(t, Options{Pages: pages})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/../secret.txt",
		"/%2e%2e/secret.txt",
		"/..%2fsecret.txt",
		"/%2e%2e%2fsecret.txt",
		"/a/../../secret.txt",
		`/..\secret.txt`,
	} {
		// A raw connection, so no client code cleans the path first.
		conn, err := net.DialTimeout("tcp", u.Host, waitLimit)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target, u.Host)
		if err := conn.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(conn)
		conn.Close()
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		if bytes.Contains(raw, []byte(secret)) || bytes.HasPrefix(raw, []byte("HTTP/1.1 200")) {
			t.Errorf("%s: got %q", target, raw)
		}
	}
}

// listenWriter passes on the listening line that run writes to stderr.
type listenWriter struct {
	mu     sync.Mutex
	all    strings.Builder
	listen chan string
}

func (w *listenWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.all.Write(p)
	if bytes.HasPrefix(p, []byte("listening on ")) {
		w.listen <- string(p)
	}
	return len(p), nil
}

var listeningLine = regexp.MustCompile(`^listening on (http://127\.0\.0\.1:[1-9][0-9]*)\n$`)

// startRun calls run on a free port. It returns the base URL and a function that
// ends run and returns its exit code.
func startRun(t *testing.T, stdout io.Writer, args ...string) (string, func() int) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	stderr := &listenWriter{listen: make(chan string, 1)}
	code := make(chan int, 1)
	go func() {
		code <- run(ctx, append([]string{"--addr", "127.0.0.1:0"}, args...), stdout, stderr)
	}()
	var line string
	select {
	case line = <-stderr.listen:
	case c := <-code:
		t.Fatalf("run ended with %d: %s", c, stderr.all.String())
	case <-time.After(waitLimit):
		t.Fatal("no listening line")
	}
	m := listeningLine.FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("listening line %q", line)
	}
	return m[1], func() int {
		cancel()
		select {
		case c := <-code:
			return c
		case <-time.After(waitLimit):
			t.Fatal("run did not end")
			return -1
		}
	}
}

func TestRunWritesLogFile(t *testing.T) { // T-S12
	logPath := filepath.Join(t.TempDir(), "server.log")
	const earlier = "earlier line\n"
	if err := os.WriteFile(logPath, []byte(earlier), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	// No --pages: this also proves the default pages directory.
	base, stop := startRun(t, &stdout, "--log", logPath)
	resp, body := get(t, base+"/text.html?x=1", threeHeaders)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "LBA-TEXT-MARKER-7") {
		t.Errorf("status %d, body %q", resp.StatusCode, body)
	}
	if c := stop(); c != 0 {
		t.Errorf("exit %d", c)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := splitLines(t, string(data))
	if len(lines) != 2 || lines[0]+"\n" != earlier {
		t.Fatalf("log %q", lines)
	}
	if !threeHeadersLine.MatchString(lines[1]) {
		t.Errorf("line %q does not match %s", lines[1], threeHeadersLine)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout %q", stdout.String())
	}
}

func TestRunLogsToStdoutByDefault(t *testing.T) {
	sink := newLogSink()
	base, stop := startRun(t, sink, "--pages", pagesDir(t))
	get(t, base+"/204", nil)
	if c := stop(); c != 0 {
		t.Errorf("exit %d", c)
	}
	if lines := sink.lines(t); len(lines) != 1 || decodeLine(t, lines[0]).Path != "/204" {
		t.Errorf("stdout %q", lines)
	}
}

func TestRunMissingPagesDir(t *testing.T) { // T-S13
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, pages := range []string{filepath.Join(dir, "missing"), file} {
		var stderr bytes.Buffer
		code := run(t.Context(), []string{"--addr", "127.0.0.1:0", "--pages", pages}, io.Discard, &stderr)
		if code != 1 {
			t.Errorf("%s: exit %d", pages, code)
		}
		if !strings.Contains(stderr.String(), pages) {
			t.Errorf("%s: stderr %q does not name the path", pages, stderr.String())
		}
	}
}

func TestRunLogFileOpenFails(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "missing", "server.log")
	var stderr bytes.Buffer
	code := run(t.Context(), []string{"--addr", "127.0.0.1:0", "--pages", pagesDir(t), "--log", logPath}, io.Discard, &stderr)
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), logPath) {
		t.Errorf("stderr %q does not name the path", stderr.String())
	}
}

func TestRunBadFlag(t *testing.T) { // T-S14
	for _, args := range [][]string{
		{"--no-such-flag"},
		{"--slow-delay", "soon"},
		{"--slow-delay", "0"},
		{"--slow-delay", "-1s"},
		{"stray"},
	} {
		var stderr bytes.Buffer
		code := run(t.Context(), append([]string{"--addr", "127.0.0.1:0"}, args...), io.Discard, &stderr)
		if code != 2 {
			t.Errorf("%q: exit %d", args, code)
		}
		if stderr.Len() == 0 {
			t.Errorf("%q: nothing on stderr", args)
		}
	}
}

func TestRunPortInUse(t *testing.T) { // T-S15
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var stderr bytes.Buffer
	code := run(t.Context(), []string{"--addr", ln.Addr().String(), "--pages", pagesDir(t)}, io.Discard, &stderr)
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), ln.Addr().String()) {
		t.Errorf("stderr %q does not name the address", stderr.String())
	}
}

func TestDefaultAddr(t *testing.T) { // T-S16
	c, err := parseFlags(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.addr != "127.0.0.1:8765" {
		t.Errorf("default addr %q", c.addr)
	}
	if c.slowDelay != 2*time.Second {
		t.Errorf("default slow delay %v", c.slowDelay)
	}
	// The fixture URLs name this server, so the two must agree.
	if u, err := url.Parse(pageTextFixture(t).Page.URL); err != nil || u.Host != c.addr {
		t.Errorf("fixture host %v, err %v; want %s", u, err, c.addr)
	}
}
