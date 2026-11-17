package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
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

// threeHeadersLine matches the whole line of a request to host, so it pins the key
// order and shows that & in a value stays unescaped.
func threeHeadersLine(host string) *regexp.Regexp {
	return regexp.MustCompile(`^\{"time":"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z","method":"GET","host":"` + regexp.QuoteMeta(host) + `",` +
		`"path":"/text\.html\?x=1","sec_fetch_user":"\?1","sec_fetch_site":"none","referer":"http://example\.test/a\?b=1&c=2"\}$`)
}

// baseURL parses a base URL such as http://127.0.0.1:P.
func baseURL(t *testing.T, base string) *url.URL {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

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
	if re := threeHeadersLine(baseURL(t, base).Host); !re.MatchString(lines[0]) {
		t.Errorf("line %q does not match %s", lines[0], re)
	}
}

// rawGet sends request as it is on a new connection to addr, so no client code
// cleans it first, and returns all the server sends until it closes the connection.
func rawGet(t *testing.T, addr, request string) []byte {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, waitLimit)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatalf("%q: %v", request, err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("%q: %v", request, err)
	}
	return raw
}

// HTTP/1.0 may leave out Host. Go answers 400 to an HTTP/1.1 request with no Host,
// so this is the only way to get a null host.
func TestLogHostNullForHTTP10(t *testing.T) {
	base, sink := startServer(t, Options{})
	raw := rawGet(t, baseURL(t, base).Host, "GET /text.html HTTP/1.0\r\n\r\n")
	if !bytes.HasPrefix(raw, []byte("HTTP/1.0 200 ")) {
		t.Errorf("response starts %q", raw[:min(len(raw), 40)])
	}
	lines := sink.lines(t)
	if len(lines) != 1 {
		t.Fatalf("got %d lines: %q", len(lines), lines)
	}
	if want := `"method":"GET","host":null,"path":"/text.html",`; !strings.Contains(lines[0], want) {
		t.Errorf("line %q does not hold %s", lines[0], want)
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
	host := baseURL(t, base).Host
	for _, target := range []string{
		"/../secret.txt",
		"/%2e%2e/secret.txt",
		"/..%2fsecret.txt",
		"/%2e%2e%2fsecret.txt",
		"/a/../../secret.txt",
		`/..\secret.txt`,
	} {
		raw := rawGet(t, host, fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target, host))
		if bytes.Contains(raw, []byte(secret)) || bytes.HasPrefix(raw, []byte("HTTP/1.1 200")) {
			t.Errorf("%s: got %q", target, raw)
		}
	}
}

// listenWriter passes on the listening lines that run writes to stderr. It passes
// on the first two and drops any more, so a write never blocks run.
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
		select {
		case w.listen <- string(p):
		default:
		}
	}
	return len(p), nil
}

// String returns all that run wrote to stderr so far.
func (w *listenWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.all.String()
}

var (
	listeningLine  = regexp.MustCompile(`^listening on (http://127\.0\.0\.1:[1-9][0-9]*)\n$`)
	listeningLine6 = regexp.MustCompile(`^listening on http://\[::1\]:([1-9][0-9]*)\n$`)
)

// startRunLines calls run on a free port and waits for n listening lines. It
// returns the lines, the stderr of run, and a function that ends run and returns
// its exit code.
func startRunLines(t *testing.T, stdout io.Writer, n int, args ...string) ([]string, *listenWriter, func() int) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	stderr := &listenWriter{listen: make(chan string, 2)}
	code := make(chan int, 1)
	go func() {
		code <- run(ctx, append([]string{"--addr", "127.0.0.1:0"}, args...), stdout, stderr)
	}()
	var lines []string
	timeout := time.After(waitLimit)
	for len(lines) < n {
		select {
		case line := <-stderr.listen:
			lines = append(lines, line)
		case c := <-code:
			t.Fatalf("run ended with %d: %s", c, stderr.String())
		case <-timeout:
			t.Fatalf("got %d of %d listening lines: %q", len(lines), n, stderr.String())
		}
	}
	return lines, stderr, func() int {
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

// startRun calls run on a free port and checks that it listens on 127.0.0.1 and
// [::1] with one port. It returns the 127.0.0.1 base URL and a function that ends
// run and returns its exit code. A caller that passes --addr6 "" gets one line,
// so it must call startRunLines with n = 1.
func startRun(t *testing.T, stdout io.Writer, args ...string) (string, func() int) {
	t.Helper()
	lines, _, stop := startRunLines(t, stdout, 2, args...)
	m := listeningLine.FindStringSubmatch(lines[0])
	m6 := listeningLine6.FindStringSubmatch(lines[1])
	if m == nil || m6 == nil || !strings.HasSuffix(m[1], ":"+m6[1]) {
		t.Fatalf("listening lines %q", lines)
	}
	return m[1], stop
}

// fileLines returns the lines of a log file.
func fileLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return splitLines(t, string(data))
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

	lines := fileLines(t, logPath)
	if len(lines) != 2 || lines[0]+"\n" != earlier {
		t.Fatalf("log %q", lines)
	}
	if re := threeHeadersLine(baseURL(t, base).Host); !re.MatchString(lines[1]) {
		t.Errorf("line %q does not match %s", lines[1], re)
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
	// Each want is the error line, which the usage does not repeat.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--no-such-flag"}, "flag provided but not defined: -no-such-flag"},
		{[]string{"--slow-delay", "soon"}, `invalid value "soon" for flag -slow-delay: parse error`},
		{[]string{"--slow-delay", "0"}, "--slow-delay must be above 0, got 0s"},
		{[]string{"--slow-delay", "-1s"}, "--slow-delay must be above 0, got -1s"},
		{[]string{"stray"}, `unexpected argument "stray"`},
		{[]string{"--addr6", "[::1]:80"}, `--addr6 must be an IP address with no port, such as [::1], got "[::1]:80"`},
		{[]string{"--addr6", "localhost"}, `--addr6 must be an IP address with no port, such as [::1], got "localhost"`},
		{[]string{"--addr6", "::1]"}, `--addr6 must be an IP address with no port, such as [::1], got "::1]"`},
		// The host of --addr.
		{[]string{"--addr6", "127.0.0.1"}, `--addr6 must differ from the host of --addr, got "127.0.0.1"`},
	} {
		var stderr bytes.Buffer
		code := run(t.Context(), append([]string{"--addr", "127.0.0.1:0"}, tc.args...), io.Discard, &stderr)
		if code != 2 {
			t.Errorf("%q: exit %d", tc.args, code)
		}
		if !strings.Contains(stderr.String(), tc.want+"\n") {
			t.Errorf("%q: stderr %q does not hold %s", tc.args, stderr.String(), tc.want)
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
	if c.addr6 != "::1" {
		t.Errorf("default addr6 %q", c.addr6)
	}
	if c.slowDelay != 2*time.Second {
		t.Errorf("default slow delay %v", c.slowDelay)
	}
	// The fixture URLs name this server, so the two must agree.
	if u, err := url.Parse(pageTextFixture(t).Page.URL); err != nil || u.Host != c.addr {
		t.Errorf("fixture host %v, err %v; want %s", u, err, c.addr)
	}
}

// startRunLog calls startRun with a new log file. It returns the port, the log
// path, and the stop function.
func startRunLog(t *testing.T) (string, string, func() int) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "server.log")
	base, stop := startRun(t, io.Discard, "--pages", pagesDir(t), "--log", logPath)
	return baseURL(t, base).Port(), logPath, stop
}

// One port serves 127.0.0.1 and [::1], so localhost reaches the server whichever
// address the client tries first. startRun checks the [::1] listening line.
func TestRunServesBothLoopbacks(t *testing.T) {
	const title = "<title>LBA click</title>"
	port, logPath, stop := startRunLog(t)
	hosts := []string{"127.0.0.1:" + port, "[::1]:" + port, "localhost:" + port}
	for _, host := range hosts {
		resp, body := get(t, "http://"+host+"/m2/click.html", nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, title) {
			t.Errorf("%s: status %d, or no %s", host, resp.StatusCode, title)
		}
	}
	if c := stop(); c != 0 {
		t.Errorf("exit %d", c)
	}
	lines := fileLines(t, logPath)
	if len(lines) != len(hosts) {
		t.Fatalf("log %q", lines)
	}
	for i, line := range lines {
		if l := decodeLine(t, line); l.Host == nil || *l.Host != hosts[i] || l.Path != "/m2/click.html" {
			t.Errorf("line %d %q, want host %s", i+1, line, hosts[i])
		}
	}
}

func TestRunLogsLocalhostReport(t *testing.T) {
	port, logPath, stop := startRunLog(t)
	host := "localhost:" + port
	if resp, _ := get(t, "http://"+host+"/204?page=t&ev=x", nil); resp.StatusCode != http.StatusNoContent {
		t.Errorf("status %d", resp.StatusCode)
	}
	if c := stop(); c != 0 {
		t.Errorf("exit %d", c)
	}
	lines := fileLines(t, logPath)
	if len(lines) != 1 {
		t.Fatalf("log %q", lines)
	}
	l := decodeLine(t, lines[0])
	u, err := url.Parse(l.Path)
	if err != nil {
		t.Fatal(err)
	}
	if q := u.Query(); l.Host == nil || *l.Host != host || u.Path != "/204" || q.Get("page") != "t" || q.Get("ev") != "x" {
		t.Errorf("line %q, want host %s and page=t, ev=x in path", lines[0], host)
	}
}

// The hand-off to the verdicts of the chain: a reader with its own struct, keyed by
// the wire names, gets the host of the frame and every key of the report.
func TestRunHandsOnReport(t *testing.T) {
	const target = "/204?page=frame_inner&ev=input&id=frame-name&trusted=true&v=LBA-FRAME-1"
	port, logPath, stop := startRunLog(t)
	host := "localhost:" + port
	get(t, "http://"+host+target, nil)
	if c := stop(); c != 0 {
		t.Errorf("exit %d", c)
	}
	lines := fileLines(t, logPath)
	if len(lines) != 1 {
		t.Fatalf("log %q", lines)
	}
	var line struct {
		Host *string `json:"host"`
		Path string  `json:"path"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &line); err != nil {
		t.Fatalf("bad log line %q: %v", lines[0], err)
	}
	if line.Host == nil || *line.Host != host {
		t.Errorf("line %q, want host %s", lines[0], host)
	}
	// The path is the request as sent, so every key and the key order stay.
	if line.Path != target {
		t.Errorf("path %q, want %q", line.Path, target)
	}
}

func TestRunAddr6Off(t *testing.T) {
	lines, stderr, stop := startRunLines(t, io.Discard, 1, "--pages", pagesDir(t), "--addr6", "")
	m := listeningLine.FindStringSubmatch(lines[0])
	if m == nil {
		t.Fatalf("listening line %q", lines[0])
	}
	if resp, _ := get(t, m[1]+"/204", nil); resp.StatusCode != http.StatusNoContent {
		t.Errorf("status %d", resp.StatusCode)
	}
	addr6 := "[::1]:" + baseURL(t, m[1]).Port()
	if conn, err := net.DialTimeout("tcp", addr6, waitLimit); err == nil {
		conn.Close()
		t.Errorf("%s answers", addr6)
	}
	if c := stop(); c != 0 {
		t.Errorf("exit %d", c)
	}
	if n := strings.Count(stderr.String(), "listening on"); n != 1 {
		t.Errorf("%d listening lines: %q", n, stderr.String())
	}
}

func TestRunPortInUse6(t *testing.T) {
	// Hold [::1]:P where 127.0.0.1:P is free, so only the second bind fails.
	var held net.Listener
	var port string
	for range 5 {
		ln, err := net.Listen("tcp", "[::1]:0")
		if err != nil {
			t.Fatal(err)
		}
		p := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
		if probe, err := net.Listen("tcp", "127.0.0.1:"+p); err == nil {
			probe.Close()
			held, port = ln, p
			break
		}
		ln.Close()
	}
	if held == nil {
		t.Fatal("no port held on [::1] is free on 127.0.0.1")
	}
	defer held.Close()

	addr := "127.0.0.1:" + port
	var stderr bytes.Buffer
	code := run(t.Context(), []string{"--addr", addr, "--pages", pagesDir(t)}, io.Discard, &stderr)
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	if want := "[::1]:" + port; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr %q does not name %s", stderr.String(), want)
	}
	if strings.Contains(stderr.String(), "listening on") {
		t.Errorf("stderr %q has a listening line", stderr.String())
	}
	// The failed run must not keep the first bind.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("%s is still held: %v", addr, err)
	}
	ln.Close()
}

// fakeListener is a listener with no socket.
type fakeListener struct {
	addr      *net.TCPAddr
	acceptErr error // Accept returns it, or net.ErrClosed if it is nil.
	closed    bool
}

func (l *fakeListener) Accept() (net.Conn, error) {
	if l.acceptErr != nil {
		return nil, l.acceptErr
	}
	return nil, net.ErrClosed
}

func (l *fakeListener) Close() error {
	l.closed = true
	return nil
}

func (l *fakeListener) Addr() net.Addr { return l.addr }

// fakeNet is a listenFunc with no network. A bind to port 0 gets port 41000, then
// 41001, and so on. The first fail6 binds to an IPv6 address fail with errno, in
// the form of net.Listen.
type fakeNet struct {
	fail6 int
	errno syscall.Errno
	next  uint16
	calls []string        // "network address" of each call
	lns   []*fakeListener // each listener returned
}

func newFakeNet(fail6 int, errno syscall.Errno) *fakeNet {
	return &fakeNet{fail6: fail6, errno: errno, next: 41000}
}

func (f *fakeNet) listen(network, address string) (net.Listener, error) {
	f.calls = append(f.calls, network+" "+address)
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, err
	}
	if ap.Addr().Is6() && f.fail6 > 0 {
		f.fail6--
		return nil, &net.OpError{Op: "listen", Net: network, Addr: net.TCPAddrFromAddrPort(ap), Err: os.NewSyscallError("bind", f.errno)}
	}
	if ap.Port() == 0 {
		ap = netip.AddrPortFrom(ap.Addr(), f.next)
		f.next++
	}
	ln := &fakeListener{addr: net.TCPAddrFromAddrPort(ap)}
	f.lns = append(f.lns, ln)
	return ln, nil
}

func addrsOf(lns []net.Listener) []string {
	var s []string
	for _, ln := range lns {
		s = append(s, ln.Addr().String())
	}
	return s
}

func TestBindRetriesFreePort(t *testing.T) {
	f := newFakeNet(2, syscall.EADDRINUSE)
	lns, err := bind(f.listen, "127.0.0.1:0", "::1")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"tcp 127.0.0.1:0", "tcp [::1]:41000",
		"tcp 127.0.0.1:0", "tcp [::1]:41001",
		"tcp 127.0.0.1:0", "tcp [::1]:41002",
	}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls %q, want %q", f.calls, want)
	}
	if got := addrsOf(lns); !slices.Equal(got, []string{"127.0.0.1:41002", "[::1]:41002"}) {
		t.Errorf("listeners %q", got)
	}
	// The two given up first are closed; the two returned are open.
	for i, ln := range f.lns {
		if ln.closed != (i < 2) {
			t.Errorf("%s: closed %v", ln.addr, ln.closed)
		}
	}
}

func TestBindStopsAfterMaxTries(t *testing.T) {
	f := newFakeNet(100, syscall.EADDRINUSE)
	lns, err := bind(f.listen, "127.0.0.1:0", "::1")
	if lns != nil {
		t.Errorf("listeners %q", addrsOf(lns))
	}
	var want []string
	for i := range 10 {
		want = append(want, "tcp 127.0.0.1:0", fmt.Sprintf("tcp [::1]:%d", 41000+i))
	}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls %q, want %q", f.calls, want)
	}
	for _, ln := range f.lns {
		if !ln.closed {
			t.Errorf("%s is open", ln.addr)
		}
	}
	if err == nil || !errors.Is(err, syscall.EADDRINUSE) || !strings.Contains(err.Error(), "[::1]:41009") {
		t.Errorf("error %v, want address in use on [::1]:41009", err)
	}
}

// bindFailsOnce binds with one failing [::1] bind and checks that bind gave up
// after the first pair.
func bindFailsOnce(t *testing.T, addr string, errno syscall.Errno, calls []string) {
	t.Helper()
	f := newFakeNet(1, errno)
	lns, err := bind(f.listen, addr, "::1")
	if lns != nil || !errors.Is(err, errno) {
		t.Errorf("listeners %q, error %v; want none and %v", addrsOf(lns), err, errno)
	}
	if !slices.Equal(f.calls, calls) {
		t.Errorf("calls %q, want %q", f.calls, calls)
	}
	if len(f.lns) != 1 || !f.lns[0].closed {
		t.Errorf("the first listener is not closed")
	}
}

func TestBindNoRetryOnFixedPort(t *testing.T) {
	bindFailsOnce(t, "127.0.0.1:8765", syscall.EADDRINUSE, []string{"tcp 127.0.0.1:8765", "tcp [::1]:8765"})
}

func TestBindNoRetryOnOtherError(t *testing.T) {
	bindFailsOnce(t, "127.0.0.1:0", syscall.EADDRNOTAVAIL, []string{"tcp 127.0.0.1:0", "tcp [::1]:41000"})
}

func TestBindWithoutAddr6(t *testing.T) {
	f := newFakeNet(0, 0)
	lns, err := bind(f.listen, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.calls, []string{"tcp 127.0.0.1:0"}) {
		t.Errorf("calls %q", f.calls)
	}
	if got := addrsOf(lns); !slices.Equal(got, []string{"127.0.0.1:41000"}) || f.lns[0].closed {
		t.Errorf("listeners %q, closed %v", got, f.lns[0].closed)
	}
}

func TestServeEndsAllOnListenerError(t *testing.T) {
	acceptErr := errors.New("LBA accept failed")
	bad := &fakeListener{addr: &net.TCPAddr{IP: net.IPv6loopback, Port: 41000}, acceptErr: acceptErr}
	good, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := good.Addr().String()
	srv := &http.Server{Handler: http.NotFoundHandler()}
	t.Cleanup(func() { _ = srv.Close() })
	done := make(chan error, 1)
	go func() { done <- serve(t.Context(), srv, []net.Listener{good, bad}) }()
	select {
	case err := <-done:
		if !errors.Is(err, acceptErr) {
			t.Errorf("serve returned %v, want %v", err, acceptErr)
		}
	case <-time.After(waitLimit):
		t.Fatal("serve did not end")
	}
	if conn, err := net.DialTimeout("tcp", addr, waitLimit); err == nil {
		conn.Close()
		t.Errorf("%s answers after serve ended", addr)
	}
}
