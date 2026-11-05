package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// testLimit stops a hung probe. No test comes near it when the probe works.
const testLimit = 30 * time.Second

var probeBin, serverBin string

func TestMain(m *testing.M) { os.Exit(testMain(m)) }

// testMain builds both binaries once for the run. t.TempDir would end with the
// first test, so the directory is made here.
func testMain(m *testing.M) int {
	dir, err := os.MkdirTemp("", "probe-test-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if probeBin, err = repo.Build(dir, "./test/probe"); err == nil {
		serverBin, err = repo.Build(dir, "./test/fakeserver")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// line is any output line of the probe.
type line struct {
	Step     *int    `json:"step"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	ID       *int    `json:"id"`
	Status   string  `json:"status"`
	IsError  *bool   `json:"is_error"`
	Text     *string `json:"text"`
	Raw      string  `json:"raw"`
	Detail   string  `json:"detail"`
	Steps    int     `json:"steps"`
	Answered int     `json:"answered"`
	Missing  int     `json:"missing"`
	ExitCode int     `json:"exit_code"`
	Signal   string  `json:"signal"`
}

func parseLine(t *testing.T, text []byte) line {
	t.Helper()
	var l line
	if err := json.Unmarshal(text, &l); err != nil {
		t.Fatalf("output line %q: %v", text, err)
	}
	return l
}

type outcome struct {
	t      *testing.T
	code   int
	stdout []byte
	stderr string
	lines  []line
}

// step returns the final line of step n. A wait step has an earlier waiting line.
func (o *outcome) step(n int) line {
	o.t.Helper()
	var found *line
	for i, l := range o.lines {
		if l.Step != nil && *l.Step == n {
			found = &o.lines[i]
		}
	}
	if found == nil {
		o.t.Fatalf("no line for step %d in\n%s", n, o.stdout)
	}
	return *found
}

func (o *outcome) kind(kind string) []line {
	var found []line
	for _, l := range o.lines {
		if l.Kind == kind {
			found = append(found, l)
		}
	}
	return found
}

// end returns the end line, which must come last.
func (o *outcome) end() line {
	o.t.Helper()
	if len(o.lines) == 0 {
		o.t.Fatalf("no output, stderr: %s", o.stderr)
	}
	last := o.lines[len(o.lines)-1]
	if last.Kind != kindEnd {
		o.t.Fatalf("last line is not end:\n%s", o.stdout)
	}
	return last
}

func (o *outcome) wantCode(want int) {
	o.t.Helper()
	if o.code != want {
		o.t.Fatalf("exit code %d, want %d\nstdout:\n%s\nstderr:\n%s", o.code, want, o.stdout, o.stderr)
	}
}

func (o *outcome) wantStatus(n int, want string) line {
	o.t.Helper()
	l := o.step(n)
	if l.Status != want {
		o.t.Fatalf("step %d status %q, want %q\n%s", n, l.Status, want, o.stdout)
	}
	return l
}

func exitCode(err error) (int, error) {
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case errors.As(err, &exit):
		return exit.ExitCode(), nil
	default:
		return 0, err
	}
}

func writeList(t *testing.T, list string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "list.json")
	if err := os.WriteFile(path, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// probe runs the built probe with list against the stub server.
func probe(t *testing.T, list string, flags []string, serverFlags ...string) *outcome {
	t.Helper()
	args := append([]string{"--calls", writeList(t, list)}, flags...)
	args = append(append(args, "--", serverBin), serverFlags...)
	return exec1(t, nil, args...)
}

func exec1(t *testing.T, stdin io.Reader, args ...string) *outcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, probeBin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &stdout, &stderr
	code, err := exitCode(cmd.Run())
	if err != nil {
		t.Fatalf("probe: %v\nstderr: %s", err, stderr.String())
	}
	if ctx.Err() != nil {
		t.Fatalf("probe hung\nstdout:\n%s", stdout.String())
	}
	o := &outcome{t: t, code: code, stdout: stdout.Bytes(), stderr: stderr.String()}
	for text := range bytes.Lines(stdout.Bytes()) {
		o.lines = append(o.lines, parseLine(t, text))
	}
	return o
}

// echoText decodes the text block of an echo reply.
type echoText struct {
	ClientInfoName string          `json:"client_info_name"`
	ClientNameFlag string          `json:"client_name_flag"`
	PID            int             `json:"pid"`
	Initialized    bool            `json:"initialized"`
	Args           json.RawMessage `json:"args"`
}

func parseEcho(t *testing.T, l line) echoText {
	t.Helper()
	if l.Text == nil {
		t.Fatalf("no text in %+v", l)
	}
	var e echoText
	if err := json.Unmarshal([]byte(*l.Text), &e); err != nil {
		t.Fatalf("echo text %q: %v", *l.Text, err)
	}
	return e
}

func processGone(pid int) bool {
	return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

func TestPrintsResultForEachCall(t *testing.T) { // T-P1
	o := probe(t, `[{"call":"echo"},{"call":"echo","args":{"n":2}},{"call":"error"}]`, nil)
	o.wantCode(0)
	for n, want := range map[int]string{1: "echo", 2: "echo", 3: "error"} {
		l := o.wantStatus(n, statusResult)
		if l.Kind != kindCall || l.Name != want || l.ID == nil || l.Raw == "" {
			t.Errorf("step %d: %+v", n, l)
		}
	}
	end := o.end()
	if end.Steps != 3 || end.Answered != 3 || end.Missing != 0 || end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end: %+v", end)
	}
}

func TestInitializeBeforeCalls(t *testing.T) { // T-P2
	o := probe(t, `[{"call":"echo"}]`, nil)
	o.wantCode(0)
	if o.lines[0].Kind != kindInitialize {
		t.Fatalf("first line: %+v", o.lines[0])
	}
	if !parseEcho(t, o.step(1)).Initialized {
		t.Error("server had no initialized notification before the call")
	}
}

func TestInitializeResultPrinted(t *testing.T) { // T-P3
	o := probe(t, `[]`, []string{"--protocol-version", "2099-01-02"})
	o.wantCode(0)
	l := o.wantStatus(0, statusResult)
	if l.Kind != kindInitialize || l.ID == nil || *l.ID != initializeID {
		t.Fatalf("line: %+v", l)
	}
	if !strings.Contains(l.Raw, `"protocolVersion": "2099-01-02"`) {
		t.Errorf("raw %q lacks the version", l.Raw)
	}
}

func TestNoInitialize(t *testing.T) { // T-P4
	o := probe(t, `[{"call":"echo"}]`, []string{"--no-initialize"})
	o.wantCode(0)
	if got := o.kind(kindInitialize); len(got) != 0 {
		t.Fatalf("initialize lines: %+v", got)
	}
	if e := parseEcho(t, o.step(1)); e.Initialized || e.ClientInfoName != "" {
		t.Errorf("echo: %+v", e)
	}
}

func TestClientNameReachesServer(t *testing.T) { // T-P5
	o := probe(t, `[{"call":"echo"}]`, []string{"--client-name", "client-a"})
	o.wantCode(0)
	if e := parseEcho(t, o.step(1)); e.ClientInfoName != "client-a" || e.ClientNameFlag != "" {
		t.Errorf("echo: %+v", e)
	}
	o = probe(t, `[{"call":"echo"}]`, nil)
	if got := parseEcho(t, o.step(1)).ClientInfoName; got != "lba-probe" {
		t.Errorf("default name %q", got)
	}
}

func TestClientNameDollarIsLiteral(t *testing.T) {
	for _, name := range []string{"$name", "$$name"} {
		o := probe(t, `[{"call":"echo"}]`, []string{"--client-name", name})
		o.wantCode(0)
		if got := parseEcho(t, o.step(1)).ClientInfoName; got != name {
			t.Errorf("name %q reached the server as %q", name, got)
		}
	}
}

func TestChildFlagPassesThrough(t *testing.T) { // T-P6
	o := probe(t, `[{"call":"echo"}]`, []string{"--client-name", "outer"}, "--client-name", "inner")
	o.wantCode(0)
	if e := parseEcho(t, o.step(1)); e.ClientNameFlag != "inner" || e.ClientInfoName != "outer" {
		t.Errorf("echo: %+v", e)
	}
}

const verbatimList = `[{"call":"echo","args":{"z":1,"s":"<b>&é😀"}}]`

func TestTextBlockVerbatim(t *testing.T) { // T-P7
	o := probe(t, verbatimList, nil)
	o.wantCode(0)
	text := *o.step(1).Text
	if !regexp.MustCompile(`^\s*\{\s*"events"\s*:`).MatchString(text) {
		t.Errorf("text does not start with events: %q", text)
	}
	if !strings.HasSuffix(text, `"args": {"z":1,"s":"<b>&é😀"}}`) {
		t.Errorf("text changed the args: %q", text)
	}
	if regexp.MustCompile(`\\u00(3c|3e|26)`).Match(o.stdout) {
		t.Errorf("output has HTML escapes: %s", o.stdout)
	}
}

func TestRawLineVerbatim(t *testing.T) { // T-P8
	o := probe(t, verbatimList, nil)
	o.wantCode(0)
	l := o.step(1)
	prefix := fmt.Sprintf(`{"jsonrpc": "2.0", "id": %d, "result": {"content": [{"type": "text", "text": "{\"events\": [], `, *l.ID)
	if !strings.HasPrefix(l.Raw, prefix) {
		t.Errorf("raw %q lacks the prefix %q", l.Raw, prefix)
	}
	if !strings.HasSuffix(l.Raw, `"args\": {\"z\":1,\"s\":\"<b>&é😀\"}}"}], "isError": false}}`) {
		t.Errorf("raw changed the tail: %q", l.Raw)
	}
}

func TestIsErrorIsNotProbeFailure(t *testing.T) { // T-P9
	o := probe(t, `[{"call":"error"}]`, nil)
	o.wantCode(0)
	l := o.wantStatus(1, statusResult)
	if l.IsError == nil || !*l.IsError || l.Text == nil {
		t.Fatalf("line: %+v", l)
	}
	o = probe(t, `[{"call":"echo"}]`, nil)
	if l := o.step(1); l.IsError == nil || *l.IsError {
		t.Fatalf("is_error is not false: %+v", l)
	}
}

func TestRPCErrorReported(t *testing.T) { // T-P10
	o := probe(t, `[{"call":"nope"},{"call":"echo"}]`, nil)
	o.wantCode(0)
	l := o.wantStatus(1, statusRPCError)
	if !strings.Contains(l.Raw, "-32602") || l.IsError != nil || l.Text != nil {
		t.Fatalf("line: %+v", l)
	}
	o.wantStatus(2, statusResult)
}

func TestRefFromPriorResult(t *testing.T) { // T-P11
	o := probe(t, `[{"call":"echo","args":{"tabs":[{"id":12}]},"save":"first"},`+
		`{"call":"echo","args":{"tab_id":"$first.args.tabs.0.id","pid":"$first.pid","name":"$first.client_info_name","lit":"$$first"}}]`, nil)
	o.wantCode(0)
	first, second := parseEcho(t, o.step(1)), parseEcho(t, o.step(2))
	want := fmt.Sprintf(`{"tab_id":12,"pid":%d,"name":"lba-probe","lit":"$first"}`, first.PID)
	if string(second.Args) != want {
		t.Fatalf("args %s, want %s", second.Args, want)
	}
}

func TestBadRefSkipsRest(t *testing.T) { // T-P12
	o := probe(t, `[{"call":"echo"},{"call":"echo","args":{"a":"$nope.x"}},{"call":"echo"},{"wait_file":"/nowhere"}]`, nil)
	o.wantCode(1)
	o.wantStatus(1, statusResult)
	if l := o.wantStatus(2, statusBadRef); !strings.Contains(l.Detail, "$nope.x") {
		t.Errorf("detail %q", l.Detail)
	}
	o.wantStatus(3, statusSkipped)
	o.wantStatus(4, statusSkipped)
	if end := o.end(); end.Answered != 1 || end.Missing != 3 {
		t.Errorf("end: %+v", end)
	}
}

func TestSaveDropsOlderValue(t *testing.T) {
	o := probe(t, `[{"call":"echo","save":"e"},{"call":"error","save":"e"},{"call":"echo","args":{"a":"$e.pid"}}]`, nil)
	o.wantCode(1)
	o.wantStatus(3, statusBadRef)
}

// TestServerRequestIsNotAReply gives step 1 a server request with its own id,
// then a null line, then the real reply.
func TestServerRequestIsNotAReply(t *testing.T) {
	child := filepath.Join(t.TempDir(), "child.sh")
	script := `#!/bin/sh
read -r line
echo '{"jsonrpc":"2.0","id":1,"result":{}}'
read -r line
read -r line
echo '{"jsonrpc":"2.0","id":2,"method":"roots/list"}'
echo 'null'
echo '{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"real"}]}}'
`
	if err := os.WriteFile(child, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	o := exec1(t, nil, "--calls", writeList(t, `[{"call":"x"}]`), "--", child)
	o.wantCode(1) // The null line.
	l := o.wantStatus(1, statusResult)
	if l.Text == nil || *l.Text != "real" {
		t.Errorf("step 1 took the wrong line: %+v", l)
	}
	if unmatched, bad := len(o.kind(kindUnmatched)), len(o.kind(kindBadLine)); unmatched != 1 || bad != 1 {
		t.Errorf("unmatched %d, bad_line %d, want 1 and 1\n%s", unmatched, bad, o.stdout)
	}
}

func TestMethodStep(t *testing.T) { // T-P13
	o := probe(t, `[{"method":"tools/list","save":"tools"},`+
		`{"call":"echo","args":{"first":"$tools.tools.0.name"}},`+
		`{"method":"tools/call","params":{"name":"echo","_meta":{"m":1}}},`+
		`{"method":"notifications/cancelled","params":{"requestId":99}}]`, nil)
	o.wantCode(0)
	if l := o.wantStatus(1, statusResult); l.Kind != kindMethod || l.Name != "tools/list" || l.Text != nil {
		t.Errorf("line: %+v", l)
	}
	if got := string(parseEcho(t, o.step(2)).Args); got != `{"first":"echo"}` {
		t.Errorf("args %s", got)
	}
	o.wantStatus(3, statusResult)
	if l := o.wantStatus(4, statusSent); l.Kind != kindNotification || l.ID != nil {
		t.Errorf("line: %+v", l)
	}
}

func TestRawStepMalformed(t *testing.T) { // T-P14
	o := probe(t, `[{"raw":"{\"jsonrpc\":\"2.0\",\"id\":900,\"method\":\"tools/call\",\"params\":{\"name\":\"nope\"}}","id":900},`+
		`{"raw":"not json"},{"call":"echo"}]`, nil)
	o.wantCode(0)
	if l := o.wantStatus(1, statusRPCError); l.Kind != kindRaw || *l.ID != 900 {
		t.Errorf("line: %+v", l)
	}
	o.wantStatus(2, statusSent)
	o.wantStatus(3, statusResult)
	got := o.kind(kindUnmatched)
	if len(got) != 1 || !strings.Contains(got[0].Raw, "-32700") {
		t.Fatalf("unmatched lines: %+v", got)
	}
}

func TestHoldsStdinUntilAllResults(t *testing.T) { // T-P15
	// EOF ends the server at once and loses a slow reply, so the result proves
	// that the probe held stdin.
	o := probe(t, `[{"call":"slow","args":{"ms":100},"no_wait":true}]`, nil)
	o.wantCode(0)
	o.wantStatus(1, statusResult)
}

func TestRepliesOutOfOrder(t *testing.T) { // T-P16
	o := probe(t, `[{"call":"slow","args":{"ms":500},"no_wait":true},{"call":"echo"}]`, nil)
	o.wantCode(0)
	var order []int
	for _, l := range o.kind(kindCall) {
		order = append(order, *l.Step)
	}
	if len(order) != 2 || order[0] != 2 || order[1] != 1 {
		t.Fatalf("step order %v, want [2 1]\n%s", order, o.stdout)
	}
}

// liveProbe is a running probe whose lines the test reads one at a time.
type liveProbe struct {
	t     *testing.T
	cmd   *exec.Cmd
	lines chan line
}

func startProbe(t *testing.T, list string, flags ...string) *liveProbe {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testLimit)
	t.Cleanup(cancel)
	args := append([]string{"--calls", writeList(t, list)}, flags...)
	cmd := exec.CommandContext(ctx, probeBin, append(args, "--", serverBin)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &liveProbe{t: t, cmd: cmd, lines: make(chan line, 64)}
	go func() {
		defer close(p.lines)
		scan := bufio.NewScanner(stdout)
		for scan.Scan() {
			var l line
			if json.Unmarshal(scan.Bytes(), &l) == nil {
				p.lines <- l
			}
		}
	}()
	return p
}

// until returns the lines up to and including the first one that matches.
func (p *liveProbe) until(match func(line) bool) []line {
	p.t.Helper()
	var seen []line
	for l := range p.lines {
		seen = append(seen, l)
		if match(l) {
			return seen
		}
	}
	p.t.Fatalf("probe output ended first: %+v", seen)
	return nil
}

func (p *liveProbe) wait() int {
	p.t.Helper()
	for range p.lines { // Wait must not close the pipe before the lines are read.
	}
	code, err := exitCode(p.cmd.Wait())
	if err != nil {
		p.t.Fatal(err)
	}
	return code
}

func hasStatus(status string) func(line) bool {
	return func(l line) bool { return l.Status == status }
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWaitFileStep(t *testing.T) { // T-P17
	path := filepath.Join(t.TempDir(), "go")
	list, _ := json.Marshal([]map[string]any{{"wait_file": path}, {"call": "echo"}})
	p := startProbe(t, string(list))
	seen := p.until(hasStatus(statusWaiting))
	last := seen[len(seen)-1]
	if last.Kind != kindWait || last.Detail != path {
		t.Fatalf("waiting line: %+v", last)
	}
	for _, l := range seen {
		if l.Name == "echo" {
			t.Fatalf("echo ran before the file existed: %+v", l)
		}
	}
	touch(t, path)
	p.until(hasStatus(statusResumed))
	if got := p.until(func(l line) bool { return l.Name == "echo" }); got[len(got)-1].Status != statusResult {
		t.Fatalf("echo: %+v", got)
	}
	if code := p.wait(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

func TestWaitFileTimeout(t *testing.T) { // T-P18
	path := filepath.Join(t.TempDir(), "never")
	list, _ := json.Marshal([]map[string]any{{"wait_file": path, "timeout": "50ms"}})
	o := probe(t, string(list), nil)
	o.wantCode(1)
	o.wantStatus(1, statusNoReply)
	if end := o.end(); end.Missing != 1 {
		t.Errorf("end: %+v", end)
	}
}

func TestCallTimeout(t *testing.T) { // T-P19
	o := probe(t, `[{"call":"hold","timeout":"50ms"},{"call":"echo"}]`, nil)
	o.wantCode(1)
	o.wantStatus(1, statusNoReply)
	o.wantStatus(2, statusResult)

	o = probe(t, `[{"call":"hold"}]`, []string{"--call-timeout", "50ms"})
	o.wantCode(1)
	o.wantStatus(1, statusNoReply)
}

func TestChildDiesWithCallPending(t *testing.T) { // T-P20
	o := probe(t, `[{"call":"hold","no_wait":true},{"call":"die","args":{"code":3}},{"call":"echo"}]`, nil)
	o.wantCode(1)
	o.wantStatus(1, statusChildExit)
	o.wantStatus(2, statusChildExit)
	o.wantStatus(3, statusSkipped)
	if end := o.end(); end.ExitCode != 3 || end.Signal != "" {
		t.Errorf("end: %+v", end)
	}
}

func TestChildDiesMidLine(t *testing.T) { // T-P21
	o := probe(t, `[{"call":"die","args":{"partial":true}}]`, nil)
	o.wantCode(1)
	o.wantStatus(1, statusChildExit)
	if got := o.kind(kindBadLine); len(got) != 1 {
		t.Fatalf("bad lines: %+v", got)
	}
}

func TestChildNonJSONLine(t *testing.T) { // T-P22
	o := probe(t, `[{"call":"garbage"},{"call":"echo"}]`, nil)
	o.wantCode(1)
	got := o.kind(kindBadLine)
	if len(got) != 1 || got[0].Raw != "this line is not JSON" {
		t.Fatalf("bad lines: %+v", got)
	}
	o.wantStatus(1, statusResult) // The reader goes on after a bad line.
	o.wantStatus(2, statusResult)
}

func TestKillAfterWithOpenCall(t *testing.T) { // T-P23
	o := probe(t, `[{"call":"echo"},{"call":"hold","no_wait":true},{"call":"echo"}]`, []string{"--kill-after", "2"})
	o.wantCode(0)
	pid := parseEcho(t, o.step(1)).PID
	o.wantStatus(2, statusChildExit)
	o.wantStatus(3, statusSkipped)
	end := o.end()
	if end.ExitCode != -1 || end.Signal != "killed" {
		t.Errorf("end: %+v", end)
	}
	if !processGone(pid) {
		t.Errorf("pid %d is alive", pid)
	}
}

func TestKillAfterBlockedStepKeepsFailure(t *testing.T) {
	// The kill excuses what it cut off, and not a call that timed out before it.
	o := probe(t, `[{"call":"hold","timeout":"20ms"},{"call":"hold","no_wait":true}]`, []string{"--kill-after", "2"})
	o.wantCode(1)
	o.wantStatus(1, statusNoReply)
	if end := o.end(); end.Signal != "killed" {
		t.Errorf("end: %+v", end)
	}
}

func TestGrandchildHoldsStdout(t *testing.T) { // T-P24
	start := time.Now()
	o := probe(t, `[{"call":"die","args":{"orphan":true,"code":4}}]`, nil)
	elapsed := time.Since(start)
	o.wantCode(1)
	o.wantStatus(1, statusChildExit)
	end := o.end()
	if end.ExitCode != 4 || !strings.Contains(end.Detail, "holds child stdout") {
		t.Errorf("end: %+v", end)
	}
	if elapsed < outputGrace {
		t.Errorf("ended in %v, so the grandchild did not hold stdout", elapsed)
	}
	if elapsed >= 3*time.Second {
		t.Errorf("took %v, want under 3s", elapsed)
	}
}

func TestCloseStdinAfter(t *testing.T) { // T-P25
	o := probe(t, `[{"call":"echo"},{"call":"slow","args":{"ms":600000},"no_wait":true},{"call":"echo"}]`,
		[]string{"--close-stdin-after", "2"})
	o.wantCode(0)
	pid := parseEcho(t, o.step(1)).PID
	o.wantStatus(2, statusChildExit)
	o.wantStatus(3, statusSkipped)
	if end := o.end(); end.ExitCode != 0 || end.Signal != "" || end.Missing != 2 {
		t.Errorf("end: %+v", end)
	}
	if !processGone(pid) {
		t.Errorf("pid %d is alive", pid)
	}
}

func TestChildIgnoresStdinClose(t *testing.T) { // T-P26
	o := probe(t, `[{"call":"echo"}]`, []string{"--exit-wait", "100ms"}, "--ignore-eof")
	o.wantCode(0)
	pid := parseEcho(t, o.step(1)).PID
	if end := o.end(); end.Signal != "killed" {
		t.Errorf("end: %+v", end)
	}
	if !processGone(pid) {
		t.Errorf("pid %d is alive", pid)
	}

	// A close that the child ignores does not excuse the steps it cut off.
	o = probe(t, `[{"call":"echo"},{"call":"echo"}]`, []string{"--exit-wait", "100ms", "--close-stdin-after", "1"}, "--ignore-eof")
	o.wantCode(1)
	o.wantStatus(2, statusSkipped)
}

func TestKillAfterOutOfRange(t *testing.T) { // T-P27
	mark := filepath.Join(t.TempDir(), "started")
	list := writeList(t, `[{"call":"echo"},{"call":"echo"}]`)
	for _, flag := range []string{"--kill-after", "--close-stdin-after"} {
		o := exec1(t, nil, "--calls", list, flag, "3", "--", "/usr/bin/touch", mark)
		o.wantCode(2)
		if len(o.stdout) != 0 {
			t.Errorf("stdout: %s", o.stdout)
		}
		if !strings.Contains(o.stderr, "2 steps") {
			t.Errorf("stderr: %s", o.stderr)
		}
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("the child started")
	}
}

func TestBadUsage(t *testing.T) {
	list := writeList(t, `[{"call":"echo"}]`)
	for name, args := range map[string][]string{
		"no command":  {"--calls", list},
		"both stops":  {"--calls", list, "--kill-after", "1", "--close-stdin-after", "1", "--", serverBin},
		"negative":    {"--calls", list, "--kill-after", "-1", "--", serverBin},
		"bad timeout": {"--calls", list, "--call-timeout", "0s", "--", serverBin},
		"bad flag":    {"--nope", "--", serverBin},
		"bad list":    {"--calls", writeList(t, `[{}]`), "--", serverBin},
	} {
		t.Run(name, func(t *testing.T) {
			exec1(t, nil, args...).wantCode(2)
		})
	}
}

func TestChildNeverStarts(t *testing.T) { // T-P28
	list := writeList(t, `[{"call":"echo"}]`)
	o := exec1(t, nil, "--calls", list, "--", filepath.Join(t.TempDir(), "no-such-child"))
	o.wantCode(1)
	end := o.end()
	if end.Missing != 1 || !strings.Contains(end.Detail, "start failed") {
		t.Errorf("end: %+v", end)
	}
}

func TestLargeResult(t *testing.T) { // T-P29
	const size = 2 << 20
	o := probe(t, fmt.Sprintf(`[{"call":"big","args":{"size":%d}},{"call":"echo"}]`, size), nil)
	o.wantCode(0)
	if got := len(*o.wantStatus(1, statusResult).Text); got != size {
		t.Fatalf("text has %d bytes, want %d", got, size)
	}
	o.wantStatus(2, statusResult)
}

func TestEmptyList(t *testing.T) { // T-P30
	o := probe(t, `[]`, nil)
	o.wantCode(0)
	o.wantStatus(0, statusResult)
	if end := o.end(); end.Steps != 0 || end.Answered != 0 || end.Missing != 0 {
		t.Errorf("end: %+v", end)
	}
	// A list of no bytes is a mistake, and an empty array is a handshake check.
	o = probe(t, ``, nil)
	o.wantCode(2)
}

func TestMissingListFile(t *testing.T) { // T-P31
	o := exec1(t, nil, "--calls", filepath.Join(t.TempDir(), "absent.json"), "--", serverBin)
	o.wantCode(2)
	if !strings.Contains(o.stderr, "absent.json") {
		t.Errorf("stderr: %s", o.stderr)
	}
}

func TestListFromStdin(t *testing.T) { // T-P32
	o := exec1(t, strings.NewReader(`[{"call":"echo"}]`), "--", serverBin)
	o.wantCode(0)
	o.wantStatus(1, statusResult)
}

func TestTwoProbesAtOnce(t *testing.T) { // T-P33
	dir := t.TempDir()
	type run struct {
		name, file string
		live       *liveProbe
		pid        int
	}
	runs := []*run{
		{name: "client-a", file: filepath.Join(dir, "a")},
		{name: "client-b", file: filepath.Join(dir, "b")},
	}
	lineOf := func(r *run, seen []line) line {
		for _, l := range seen {
			if l.Name == "echo" {
				return l
			}
		}
		t.Fatalf("%s: no echo in %+v", r.name, seen)
		return line{}
	}
	for _, r := range runs {
		list, _ := json.Marshal([]map[string]any{{"call": "echo"}, {"wait_file": r.file}, {"call": "echo"}})
		r.live = startProbe(t, string(list), "--client-name", r.name)
	}
	// Both reach waiting before either file exists, so the sessions overlap.
	for _, r := range runs {
		e := parseEcho(t, lineOf(r, r.live.until(hasStatus(statusWaiting))))
		if e.ClientInfoName != r.name {
			t.Errorf("%s: echo name %q", r.name, e.ClientInfoName)
		}
		r.pid = e.PID
	}
	if runs[0].pid == runs[1].pid {
		t.Errorf("both servers have pid %d", runs[0].pid)
	}
	for _, r := range runs {
		touch(t, r.file)
	}
	for _, r := range runs {
		seen := r.live.until(func(l line) bool { return l.Kind == kindCall && *l.Step == 3 })
		e := parseEcho(t, seen[len(seen)-1])
		if e.ClientInfoName != r.name || e.PID != r.pid {
			t.Errorf("%s: second echo %+v", r.name, e)
		}
		if code := r.live.wait(); code != 0 {
			t.Errorf("%s: exit code %d", r.name, code)
		}
	}
}

func TestBlankLineIsBad(t *testing.T) {
	list := writeList(t, `[]`)
	o := exec1(t, nil, "--calls", list, "--no-initialize", "--", "/bin/sh", "-c", "echo")
	o.wantCode(1)
	if got := o.kind(kindBadLine); len(got) != 1 || got[0].Detail != "blank line" {
		t.Fatalf("bad lines: %+v", got)
	}
}

func TestInitializeErrorSendsNoNotification(t *testing.T) {
	const script = `read a
echo '{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"no"}}'
read b
case "$b" in *notifications/initialized*) exit 9;; esac
echo '{"jsonrpc":"2.0","id":2,"result":{"content":[]}}'`
	list := writeList(t, `[{"call":"echo"}]`)
	o := exec1(t, nil, "--calls", list, "--", "/bin/sh", "-c", script)
	o.wantCode(0)
	o.wantStatus(0, statusRPCError)
	if l := o.wantStatus(1, statusResult); l.Text != nil {
		t.Errorf("line: %+v", l)
	}
	if end := o.end(); end.ExitCode != 0 {
		t.Errorf("end: %+v", end)
	}
}

// The child closes its stdin before it replies, so the notification cannot reach
// it, and the failure must show with an empty list too.
func TestInitializedSendFails(t *testing.T) {
	const script = `read a
exec 0<&-
echo '{"jsonrpc":"2.0","id":1,"result":{}}'`
	o := exec1(t, nil, "--calls", writeList(t, `[]`), "--", "/bin/sh", "-c", script)
	o.wantCode(1)
	got := o.kind(kindNotification)
	if len(got) != 1 || *got[0].Step != 0 || got[0].Name != "notifications/initialized" || got[0].Status != statusChildExit {
		t.Fatalf("notification lines: %+v\n%s", got, o.stdout)
	}
}

func TestExampleFileRuns(t *testing.T) {
	// The example names real LBA tools, so against the stub each call is an
	// RPC error. The checks are that the list runs and the ids reach the wire.
	data, err := os.ReadFile("testdata/example.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "go")
	touch(t, path)
	list := strings.ReplaceAll(string(data), "/path/to/go-file", path)
	list = strings.ReplaceAll(list, `"$tab.tab_id"`, "12")
	o := probe(t, list, nil)
	o.wantCode(0)
	if got := o.wantStatus(6, statusRPCError); *got.ID != 900 {
		t.Errorf("line: %+v", got)
	}
}
