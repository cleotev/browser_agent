package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
	"github.com/cleotev/browser_agent/test/fakeext"
)

// These tests run the real lba mcp on real stdio pipes through test/probe. The
// probe keeps stdin open until every reply has arrived. The lbatest binary keeps
// all its paths under the test root.

const (
	// probeStepWait is the --call-timeout of the probe: the limit of one step. lba
	// mcp answers a tool request to the browser in 38 s at most (spec 17.1). That is
	// 2 s to choose the browser, 35 s for the request, and 1 s to hold a tab-lost
	// answer. This limit is longer, so a slow step under load gets the answer of the
	// daemon: a reply or a timeout block. A limit of 15 s failed under load (#229).
	// The lc helpers in test/acceptance use the same values.
	probeStepWait = 45 * time.Second
	probeRunWait  = 120 * time.Second // The limit of one probe run, and of a wait for its steps.
	probeWait     = 30 * time.Second  // The limit of one other wait, such as for a record or a file.
	probeLineMax  = 64 << 20          // The largest line the probe can print.
	eventText     = `{"name":"debugger_detached","tab_ids":"$tabs","reason":"canceled_by_user"}`
)

// probeBin builds the probe beside the lbatest binary, so TestMain removes it.
var probeBin = sync.OnceValues(func() (string, error) {
	lba, err := hostBin()
	if err != nil {
		return "", err
	}
	bin := filepath.Join(filepath.Dir(lba), "probe")
	cmd := exec.Command("go", "build", "-o", bin, "./test/probe")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %v\n%s", err, out)
	}
	return bin, nil
})

// probeEventsFirst is the check of schema/README.md for the first key of a block.
var probeEventsFirst = regexp.MustCompile(`^\s*\{\s*"events"\s*:`)

// resultSchema is the root of mcp_result.schema.json, resolved once. This package
// cannot share the loader of internal/daemon or internal/proto, which are tests.
var resultSchema = sync.OnceValues(func() (*jsonschema.Resolved, error) {
	dir := filepath.Join(repoRoot, "schema")
	load := func(u *url.URL) (*jsonschema.Schema, error) {
		data, err := os.ReadFile(filepath.Join(dir, path.Base(u.Path)))
		if err != nil {
			return nil, err
		}
		var s jsonschema.Schema
		return &s, json.Unmarshal(data, &s)
	}
	s, err := load(&url.URL{Path: "mcp_result.schema.json"})
	if err != nil {
		return nil, err
	}
	return s.Resolve(&jsonschema.ResolveOptions{Loader: load})
})

// probeLine is one output line of the probe.
type probeLine struct {
	Step     int     `json:"step"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	IsError  *bool   `json:"is_error"`
	Text     *string `json:"text"`
	Raw      string  `json:"raw"`
	Detail   string  `json:"detail"`
	Answered int     `json:"answered"`
	Missing  int     `json:"missing"`
	ExitCode int     `json:"exit_code"`
	Signal   string  `json:"signal"`
}

// probeRun is one probe process.
type probeRun struct {
	t      *testing.T
	ctx    context.Context // Its end at probeRunWait kills the probe.
	stderr bytes.Buffer    // Read after done.
	done   chan struct{}

	mu      sync.Mutex
	lines   []probeLine
	changed chan struct{} // Closed and replaced at each new line.
}

// startProbe starts the probe on lba mcp, with the call list on its stdin. The
// flags go to the probe, and the child inherits its paths from root.
func startProbe(t *testing.T, root, list string, flags ...string) *probeRun {
	t.Helper()
	return startProbeCmd(t, root, list, nil, flags, lbaBin(t), "mcp")
}

// startProbeCmd is startProbe with the child command of the caller, which must run
// the lbatest binary. env adds to the environment of the probe and the child, and a
// value in env wins.
func startProbeCmd(t *testing.T, root, list string, env, flags []string, command ...string) *probeRun {
	t.Helper()
	bin, err := probeBin()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeRunWait)
	t.Cleanup(cancel)
	args := append([]string{"--call-timeout", probeStepWait.String()}, flags...)
	cmd := exec.CommandContext(ctx, bin, slices.Concat(args, []string{"--"}, command)...)
	cmd.Env = slices.Concat(os.Environ(), []string{"LBA_TEST_ROOT=" + root, "LBA_TEST_CHROME_HOME="}, env)
	cmd.Stdin = strings.NewReader(list)
	p := &probeRun{t: t, ctx: ctx, done: make(chan struct{}), changed: make(chan struct{})}
	cmd.Stderr = &p.stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(p.done)
		scan := bufio.NewScanner(stdout)
		scan.Buffer(nil, probeLineMax)
		for scan.Scan() {
			p.add(scan.Bytes())
		}
		cmd.Wait() // The end line has what the tests read.
	}()
	return p
}

// add stores one output line and wakes the waiters.
func (p *probeRun) add(raw []byte) {
	var line probeLine
	if err := json.Unmarshal(raw, &line); err != nil {
		p.t.Errorf("probe line %q: %v", raw, err)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lines = append(p.lines, line)
	close(p.changed)
	p.changed = make(chan struct{})
}

// waitPause returns when the probe has reached its wait_file step. It reads old
// lines too.
func (p *probeRun) waitPause() {
	p.t.Helper()
	limit := time.After(probeRunWait)
	for {
		p.mu.Lock()
		paused := slices.ContainsFunc(p.lines, func(l probeLine) bool { return l.Kind == "wait" && l.Status == "waiting" })
		changed := p.changed
		p.mu.Unlock()
		if paused {
			return
		}
		select {
		case <-changed:
		case <-p.done:
			p.wantInTime()
			p.t.Fatal("want the wait step: the probe ended")
		case <-limit:
			p.t.Fatalf("want the wait step: not within %v", probeRunWait)
		}
	}
}

// wantInTime fails the test if the run limit killed the probe. A killed probe
// prints no end line.
func (p *probeRun) wantInTime() {
	p.t.Helper()
	if p.ctx.Err() != nil {
		p.t.Fatalf("the probe did not end within %v, stderr %q", probeRunWait, p.stderr.String())
	}
}

// finish waits for the probe to end and checks every result. It returns the lines
// by step, and the end line.
func (p *probeRun) finish() (probeLines, probeLine) {
	p.t.Helper()
	select {
	case <-p.done:
	case <-time.After(probeRunWait):
		p.t.Fatalf("the probe did not end within %v", probeRunWait)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	checkProbeResults(p.t, p.lines)
	if len(p.lines) == 0 || p.lines[len(p.lines)-1].Kind != "end" {
		p.wantInTime()
		p.t.Fatalf("no end line in %+v, stderr %q", p.lines, p.stderr.String())
	}
	return p.lines, p.lines[len(p.lines)-1]
}

// wantCleanEnd checks that every step has a reply, that lba exits with 0, and that
// it prints nothing on stderr.
func (p *probeRun) wantCleanEnd() probeLines {
	p.t.Helper()
	lines, end := p.finish()
	if end.Missing != 0 || end.ExitCode != 0 || end.Signal != "" {
		// A reply after the limit of its step is an unmatched line. So the loose lines
		// show if a reply came late or did not come.
		p.t.Errorf("end = %+v, stderr %q, loose lines %+v", end, p.stderr.String(), lines.loose())
	}
	if p.stderr.Len() != 0 {
		p.t.Errorf("stderr = %q, want empty", p.stderr.String())
	}
	return lines
}

// runProbe runs a call list to its end, with a clean exit. mcpFlags go to lba mcp.
func runProbe(t *testing.T, root, list string, mcpFlags ...string) probeLines {
	t.Helper()
	command := append([]string{lbaBin(t), "mcp"}, mcpFlags...)
	return startProbeCmd(t, root, list, nil, nil, command...).wantCleanEnd()
}

// checkProbeResults applies the schema and the first-key rule to the text of every
// tool result. A tools/call that a method or raw step sent counts too, so the check
// reads the reply and not the step kind.
func checkProbeResults(t *testing.T, lines []probeLine) {
	t.Helper()
	rs, err := resultSchema()
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	for _, l := range lines {
		if l.Kind == "call" && l.Status == "rpc_error" {
			t.Errorf("step %d: a tool call got a protocol error: %s", l.Step, l.Raw)
		}
		if l.Status != "result" || (l.Kind != "call" && l.Kind != "method" && l.Kind != "raw") {
			continue
		}
		var reply struct {
			Result struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
				IsError           bool            `json:"isError"`
				StructuredContent json.RawMessage `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(l.Raw), &reply); err != nil {
			t.Fatalf("step %d: %v", l.Step, err)
		}
		content := reply.Result.Content
		if content == nil && l.Kind != "call" {
			continue // The reply of another method.
		}
		if len(content) != 1 || content[0].Type != "text" {
			t.Errorf("step %d: want one text item: %s", l.Step, l.Raw)
			continue
		}
		if reply.Result.StructuredContent != nil {
			t.Errorf("step %d: the result has structuredContent", l.Step)
		}
		text := []byte(content[0].Text)
		if !probeEventsFirst.Match(text) {
			t.Errorf("step %d: events is not the first key: %s", l.Step, text)
		}
		var block map[string]any
		if err := json.Unmarshal(text, &block); err != nil {
			t.Errorf("step %d: %v", l.Step, err)
			continue
		}
		if err := rs.Validate(block); err != nil {
			t.Errorf("step %d: block fails the schema: %s", l.Step, text)
		}
		if _, failure := block["code"]; failure != reply.Result.IsError {
			t.Errorf("step %d: isError %v does not fit the block: %s", l.Step, reply.Result.IsError, text)
		}
	}
}

// probeLines is the output of one run.
type probeLines []probeLine

// step returns the final line of step n.
func (ls probeLines) step(t *testing.T, n int) probeLine {
	t.Helper()
	for _, l := range slices.Backward(ls) {
		if l.Step == n && l.Kind != "end" {
			return l
		}
	}
	t.Fatalf("no line for step %d in %+v", n, ls)
	return probeLine{}
}

// loose returns the unmatched lines and the bad lines.
func (ls probeLines) loose() probeLines {
	var out probeLines
	for _, l := range ls {
		if l.Kind == "unmatched" || l.Kind == "bad_line" {
			out = append(out, l)
		}
	}
	return out
}

// block returns the decoded text block of step n.
func (ls probeLines) block(t *testing.T, n int) map[string]any {
	t.Helper()
	l := ls.step(t, n)
	var reply struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(l.Raw), &reply); err != nil || len(reply.Result.Content) == 0 {
		t.Fatalf("step %d has no text block: %+v", n, l)
	}
	var block map[string]any
	if err := json.Unmarshal([]byte(reply.Result.Content[0].Text), &block); err != nil {
		t.Fatalf("step %d: %v", n, err)
	}
	return block
}

// wantCode fails unless step n is a refusal with this code and a fix.
func (ls probeLines) wantCode(t *testing.T, n int, code proto.ErrorCode) map[string]any {
	t.Helper()
	block := ls.block(t, n)
	if block["code"] != string(code) {
		t.Errorf("step %d: block = %v, want %s", n, block, code)
	}
	if fix, _ := block["fix"].(string); fix == "" {
		t.Errorf("step %d: no fix: %v", n, block)
	}
	if !strings.Contains(ls.step(t, n).Raw, `"isError":true`) {
		t.Errorf("step %d: isError is not true: %s", n, ls.step(t, n).Raw)
	}
	return block
}

// wantOK fails unless step n is a success. It returns the block.
func (ls probeLines) wantOK(t *testing.T, n int) map[string]any {
	t.Helper()
	block := ls.block(t, n)
	if code, failure := block["code"]; failure {
		t.Errorf("step %d: got %v: %v", n, code, block)
	}
	return block
}

// startExt sets the root for the host and runs lba host under a fake extension. It
// returns when the host has its socket folder.
func startExt(t *testing.T, root string, script *fakeext.Script) *fakeext.Ext {
	t.Helper()
	bin := lbaBin(t)
	t.Setenv("LBA_TEST_ROOT", root) // ServeHost sets no environment, so the host inherits it.
	t.Setenv("LBA_TEST_CHROME_HOME", "")
	ext, err := fakeext.New(fakeext.Config{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- ext.ServeHost(context.Background(), bin) }()
	t.Cleanup(func() {
		ext.CloseLink()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("host end: %v", err)
			}
		case <-time.After(probeWait):
			t.Error("ServeHost did not end")
		}
	})
	waitFor(t, probeWait, "the socket folder", func() bool {
		return !fileGone(t, filepath.Join(root, "state", "sock"))
	})
	return ext
}

// waitRecord returns the first record that match accepts.
func waitRecord(t *testing.T, ext *fakeext.Ext, match func(proto.Envelope) bool) proto.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), probeWait)
	defer cancel()
	r, err := ext.Wait(ctx, func(r fakeext.Record) bool { return r.Err == nil && match(r.Env) })
	if err != nil {
		t.Fatalf("no such record: %v", err)
	}
	return r.Env
}

// waitDaemon returns the first hello of the daemon. A link is then open in the
// daemon, so a call waits for the browser on it. Its Client is the daemon pid.
func waitDaemon(t *testing.T, ext *fakeext.Ext) proto.Envelope {
	t.Helper()
	return waitRecord(t, ext, func(e proto.Envelope) bool {
		return e.Name == proto.EventHello && e.From == proto.FromDaemon
	})
}

// requestsSent returns each request that reached the extension, without the inner
// status requests.
func requestsSent(ext *fakeext.Ext) []proto.Envelope {
	var reqs []proto.Envelope
	for _, r := range ext.Records() {
		if r.Err == nil && r.Env.Type == proto.TypeRequest && (r.Env.Inner == nil || !*r.Env.Inner) {
			reqs = append(reqs, r.Env)
		}
	}
	return reqs
}

// toolsSent returns the tool of each request of requestsSent.
func toolsSent(ext *fakeext.Ext) []string {
	var tools []string
	for _, e := range requestsSent(ext) {
		tools = append(tools, e.Tool)
	}
	return tools
}

// sentArgs decodes the args of a request with numberObject.
func sentArgs(t *testing.T, req proto.Envelope) map[string]any {
	t.Helper()
	return numberObject(t, req.Args)
}

// numberObject decodes a JSON object. A number keeps its text, so 1500 and 1500.0
// differ.
func numberObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var object map[string]any
	if err := dec.Decode(&object); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return object
}

// writeConfig writes the config file of lba mcp under root. The folder is 0700,
// because the daemon warns on stderr about another mode.
func writeConfig(t *testing.T, root, body string) {
	t.Helper()
	dir := filepath.Join(root, "config")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "config"), body, 0o600)
}

// openedTab returns the tab_id of a tab_open block as the number text of an
// envelope.
func openedTab(t *testing.T, block map[string]any) json.Number {
	t.Helper()
	tab, ok := block["tab_id"].(float64)
	if !ok {
		t.Fatalf("tab_open block has no tab_id: %v", block)
	}
	return json.Number(strconv.FormatFloat(tab, 'f', -1, 64))
}

// resume creates the file of a wait_file step.
func resume(t *testing.T, file string) {
	t.Helper()
	writeFile(t, file, "", 0o600)
}

// listOf joins steps into one call list.
func listOf(steps ...string) string { return "[" + strings.Join(steps, ",\n") + "]" }

// repeat returns n copies of step.
func repeat(step string, n int) []string { return slices.Repeat([]string{step}, n) }

// rawCall returns a raw step: one tools/call line with this id and params text.
func rawCall(id int, params string) string {
	line := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":%s}`, id, params)
	text, _ := json.Marshal(line) // A string always encodes.
	return fmt.Sprintf(`{"raw":%s,"id":%d}`, text, id)
}

// TestChainArgsReachEnvelopeAndOneBlockLeaves is the hop test of the ## Chain of
// #11. Each value that the client gives reaches the envelope, and one text block
// leaves. It fails if a value is dropped.
func TestChainArgsReachEnvelopeAndOneBlockLeaves(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, nil)
	lines := runProbe(t, root, listOf(
		`{"call":"tab_open","save":"tab"}`,
		`{"call":"page_text","args":{"tab_id":"$tab.tab_id","max_chars":5000,"cursor":"c-1"}}`,
	))
	req := waitRecord(t, ext, func(e proto.Envelope) bool { return e.Tool == "page_text" })
	var args map[string]any
	if err := json.Unmarshal(req.Args, &args); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"tab_id": 12.0, "max_chars": 5000.0, "cursor": "c-1"}
	if len(args) != len(want) {
		t.Errorf("args = %s", req.Args)
	}
	for key, value := range want {
		if args[key] != value {
			t.Errorf("args[%s] = %v, want %v, in %s", key, args[key], value, req.Args)
		}
	}
	var reply struct {
		Result struct {
			Content []map[string]any `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines.step(t, 2).Raw), &reply); err != nil {
		t.Fatal(err)
	}
	if got := reply.Result.Content; len(got) != 1 || got[0]["type"] != "text" {
		t.Fatalf("content = %v, want one text item", got)
	}
	if text, _ := reply.Result.Content[0]["text"].(string); !probeEventsFirst.MatchString(text) {
		t.Errorf("text = %q", text)
	}
	if got := lines.wantOK(t, 2)["tab_id"]; got != 12.0 {
		t.Errorf("tab_id = %v", got)
	}
}

// TestChainActArgsReachEnvelopeWithQuietMS is the hop test of the ## Chain of #124.
// lba mcp gets a tools/call of act with only tab_id, action, and ref, and hands the
// host a request envelope of the current protocol with the same args and quiet_ms
// added. The root has no config file, so quiet_ms is the default 1500. It fails if
// quiet_ms is dropped or any arg changes.
func TestChainActArgsReachEnvelopeWithQuietMS(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, nil)
	lines := runProbe(t, root, listOf(
		`{"call":"tab_open","save":"tab"}`,
		`{"call":"act","args":{"tab_id":"$tab.tab_id","action":"click","ref":"e1"}}`,
	))
	tab := openedTab(t, lines.wantOK(t, 1))
	lines.wantOK(t, 2)
	reqs := requestsSent(ext)
	if len(reqs) != 2 {
		t.Fatalf("tools sent = %v, want tab_open and act", toolsSent(ext))
	}
	req := reqs[1]
	if req.V != proto.ProtocolVersion {
		t.Errorf("v = %d, want %d", req.V, proto.ProtocolVersion)
	}
	if req.Tool != "act" {
		t.Errorf("tool = %q, want act", req.Tool)
	}
	want := map[string]any{"tab_id": tab, "action": "click", "ref": "e1", "quiet_ms": json.Number("1500")}
	if got := sentArgs(t, req); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %s, want %v", req.Args, want)
	}
}

// TestChainM21ToolsReachEnvelope sends the minimal payloads of the chains #139 to
// #142. Each envelope has the args of the call, and quiet_ms 1500 only for act,
// navigate, and wait_for.
func TestChainM21ToolsReachEnvelope(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, nil)
	calls := []struct {
		tool, args string // args has the tab as $tab.tab_id.
		quiet      bool
	}{
		{"read_page", `{"tab_id":"$tab.tab_id","filter":"interactive"}`, false},
		{"find", `{"tab_id":"$tab.tab_id","query":"Press me"}`, false},
		{"act", `{"tab_id":"$tab.tab_id","action":"type","ref":"e2","text":"LBA-TYPED-1"}`, true},
		{"act", `{"tab_id":"$tab.tab_id","action":"dialog","accept":true}`, true},
		{"act", `{"tab_id":"$tab.tab_id","action":"dialog","accept":true,"text":"LBA-PROMPT-1"}`, true},
		{"wait_for", `{"tab_id":"$tab.tab_id","until":"text","value":"LBA-NEVER"}`, true},
		{"navigate", `{"tab_id":"$tab.tab_id","url":"http://127.0.0.1:8765/m2/nav_target.html"}`, true},
	}
	steps := []string{`{"call":"tab_open","save":"tab"}`}
	for _, c := range calls {
		steps = append(steps, fmt.Sprintf(`{"call":%q,"args":%s}`, c.tool, c.args))
	}
	lines := runProbe(t, root, listOf(steps...))
	tab := openedTab(t, lines.wantOK(t, 1))
	reqs := requestsSent(ext)
	if len(reqs) != len(calls)+1 {
		t.Fatalf("tools sent = %v, want tab_open and %d calls", toolsSent(ext), len(calls))
	}
	for i, c := range calls {
		lines.wantOK(t, i+2)
		req := reqs[i+1]
		want := numberObject(t, []byte(strings.ReplaceAll(c.args, `"$tab.tab_id"`, tab.String())))
		if c.quiet {
			want["quiet_ms"] = json.Number("1500")
		}
		if req.V != proto.ProtocolVersion || req.Tool != c.tool {
			t.Errorf("call %d: v = %d, tool = %q, want %d and %s", i+2, req.V, req.Tool, proto.ProtocolVersion, c.tool)
		}
		if got := sentArgs(t, req); !reflect.DeepEqual(got, want) {
			t.Errorf("call %d %s: args = %s, want %v", i+2, c.tool, req.Args, want)
		}
	}
}

// TestProbeQuietMSForwarded proves UC11 on the real binary: act forwards the
// quiet_ms of the call, else the setting, which is the flag, else the config file,
// else 1500. A configured 0 stays 0. Each run starts a real host and daemon, so
// this test leaves out the case with no config file, which gives 1500:
// TestChainActArgsReachEnvelopeWithQuietMS and TestChainM21ToolsReachEnvelope prove
// it.
func TestProbeQuietMSForwarded(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string // The config file.
		flags  []string
		acts   [][2]string // Per act: its quiet_ms field with the comma ("" means none), and the quiet_ms sent.
	}{
		{"config", "quiet_ms = 700\n", nil, [][2]string{{"", "700"}, {`,"quiet_ms":50`, "50"}}},
		{"config zero", "quiet_ms = 0\n", nil, [][2]string{{"", "0"}}},
		{"flag over config", "quiet_ms = 700\n", []string{"--quiet-ms", "300"}, [][2]string{{"", "300"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newRoot(t)
			writeConfig(t, root, tc.config)
			ext := startExt(t, root, nil)
			steps := []string{`{"call":"tab_open","save":"tab"}`}
			for _, act := range tc.acts {
				steps = append(steps, `{"call":"act","args":{"tab_id":"$tab.tab_id","action":"click","ref":"e1"`+act[0]+`}}`)
			}
			lines := runProbe(t, root, listOf(steps...), tc.flags...)
			reqs := requestsSent(ext)
			if len(reqs) != len(steps) {
				t.Fatalf("tools sent = %v, want tab_open and %d act", toolsSent(ext), len(tc.acts))
			}
			for i, act := range tc.acts {
				lines.wantOK(t, i+2)
				if req := reqs[i+1]; req.Tool != "act" {
					t.Errorf("call %d: tool = %q, want act", i+2, req.Tool)
				} else if got := sentArgs(t, req)["quiet_ms"]; got != json.Number(act[1]) {
					t.Errorf("call %d: quiet_ms = %v, want %s, in %s", i+2, got, act[1], req.Args)
				}
			}
		})
	}
}

// TestProbeT9 proves UC10: test T9 with a malformed call. The last step is a good
// call, so any earlier request would be in the records by the end of the run.
func TestProbeT9(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, nil)
	bad := `{"call":"navigate","args":{"tab_id":"not a number","url":"http://a/"}}`
	steps := append(repeat(bad, 4), `{"call":"tab_list"}`)
	lines := runProbe(t, root, listOf(steps...))
	for n := 1; n <= 3; n++ {
		block := lines.wantCode(t, n, proto.CodeBadArgs)
		if !strings.Contains(block["fix"].(string), "tab_id") {
			t.Errorf("step %d: the fix does not name the field: %v", n, block)
		}
	}
	if block := lines.wantCode(t, 4, proto.CodeRepeatedFailure); block["message"] != "stop: repeated failure" {
		t.Errorf("message = %v", block["message"])
	}
	lines.wantOK(t, 5)
	if got := toolsSent(ext); !slices.Equal(got, []string{"tab_list"}) {
		t.Errorf("tools sent = %v, want only the good call", got)
	}
}

func TestProbeBadCalls(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, nil)
	lines := runProbe(t, root, listOf(
		`{"call":"navigate","args":{"tab_id":12}}`,
		`{"call":"navigate","args":{"tab_id":"12","url":"http://a/"}}`,
		`{"call":"tab_close","args":{"tab_id":12,"force":true}}`,
		`{"call":"no_such_tool","args":{"x":1}}`,
		`{"method":"tools/call","params":{"name":"tab_list","arguments":"text"}}`,
		`{"method":"tools/call","params":{"name":"tab_list","arguments":[]}}`,
		rawCall(900, `{"name":5}`),
		`{"call":"tab_list"}`,
	))
	for n := 1; n <= 6; n++ {
		lines.wantCode(t, n, proto.CodeBadArgs)
	}
	if block := lines.block(t, 4); block["message"] != "unknown tool" {
		t.Errorf("message = %v", block["message"])
	}
	if l := lines.step(t, 7); l.Status != "rpc_error" || !strings.Contains(l.Raw, "-32602") {
		t.Errorf("a name that is not text: %+v", l)
	}
	lines.wantOK(t, 8)
	if got := toolsSent(ext); !slices.Equal(got, []string{"tab_list"}) {
		t.Errorf("tools sent = %v, want only the good call", got)
	}
}

func TestProbeKeyOrderAndSpace(t *testing.T) {
	lines := runProbe(t, newRoot(t), listOf(
		rawCall(901, `{"name":"navigate","arguments":{"tab_id":"x","url":"http://a/"}}`),
		rawCall(902, `{"arguments":{"url":"http://a/","tab_id":"x"},"name":"navigate"}`),
		rawCall(903, `{ "name" : "navigate" , "arguments" : { "tab_id" : "x" ,  "url" : "http://a/" } }`),
		rawCall(904, `{"name":"navigate","arguments":{ "url":"http://a/",  "tab_id":"x" }}`),
		rawCall(905, `{"name":"navigate"}`),
		rawCall(906, `{"name":"navigate","arguments":{}}`),
		rawCall(907, `{"name":"navigate","arguments":null}`),
		rawCall(908, `{"name":"navigate","arguments":{ }}`),
	))
	for _, n := range []int{1, 2, 3, 5, 6, 7} {
		lines.wantCode(t, n, proto.CodeBadArgs)
	}
	for _, n := range []int{4, 8} {
		lines.wantCode(t, n, proto.CodeRepeatedFailure)
	}
}

func TestProbeSuccessClearsCounts(t *testing.T) {
	root := newRoot(t)
	file := filepath.Join(root, "go")
	navigate := `{"call":"navigate","args":{"tab_id":12,"url":"http://a/"}}`
	steps := repeat(navigate, 4)
	steps = append(steps, fmt.Sprintf(`{"wait_file":%q}`, file), `{"call":"tab_open"}`, navigate)
	p := startProbe(t, root, listOf(steps...))
	p.waitPause()
	ext := startExt(t, root, nil)
	waitDaemon(t, ext)
	resume(t, file)
	lines := p.wantCleanEnd()
	for n := 1; n <= 3; n++ {
		if got, has := lines.wantCode(t, n, proto.CodeNoBrowser)["browser"]; has {
			t.Errorf("step %d: browser = %v, want no key", n, got)
		}
	}
	lines.wantCode(t, 4, proto.CodeRepeatedFailure)
	lines.wantOK(t, 6)
	lines.wantOK(t, 7)
	if got := toolsSent(ext); !slices.Equal(got, []string{"tab_open", "navigate"}) {
		t.Errorf("tools sent = %v", got)
	}
}

// TestProbeInitializeAndList proves UC21 through the real flag and the real file:
// the list has 17 tools, screenshot only when a setting turns it on, record_gif,
// network_read, and console_read only with --dev-tools or the config key dev_tools (D8),
// and eval_js only with the config key eval_js (D17).
func TestProbeInitializeAndList(t *testing.T) {
	tools := []string{"act", "browser_launch", "browser_status", "clipboard", "downloads_list", "file_upload", "find", "form_fill",
		"hand_over", "navigate", "page_text", "read_page", "tab_add", "tab_close", "tab_list", "tab_open", "wait_for"}
	withShot := slices.Sorted(slices.Values(append(slices.Clone(tools), "screenshot")))
	withDev := slices.Sorted(slices.Values(append(slices.Clone(tools), "record_gif", "network_read", "console_read")))
	withEval := slices.Sorted(slices.Values(append(slices.Clone(tools), "eval_js")))
	for _, tc := range []struct {
		name   string
		config string // The config file. "" means no file.
		flags  []string
		want   []string
	}{
		{"default", "", nil, tools},
		{"flag", "", []string{"--screenshots"}, withShot},
		{"config", "screenshots = true\n", nil, withShot},
		{"dev tools flag", "", []string{"--dev-tools"}, withDev},
		{"config dev_tools", "dev_tools = true\n", nil, withDev},
		{"config eval_js", "eval_js = true\n", nil, withEval},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newRoot(t)
			if tc.config != "" {
				writeConfig(t, root, tc.config)
			}
			lines := runProbe(t, root, listOf(`{"method":"tools/list"}`), tc.flags...)
			var init struct {
				Result struct {
					Capabilities map[string]any `json:"capabilities"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(lines.step(t, 0).Raw), &init); err != nil {
				t.Fatal(err)
			}
			if _, ok := init.Result.Capabilities["logging"]; ok || init.Result.Capabilities["tools"] == nil {
				t.Errorf("capabilities = %v", init.Result.Capabilities)
			}
			raw := lines.step(t, 1).Raw
			if strings.Contains(raw, "outputSchema") {
				t.Errorf("tools/list has an outputSchema: %s", raw)
			}
			var list struct {
				Result struct {
					Tools []struct {
						Name string `json:"name"`
					} `json:"tools"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(raw), &list); err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, tool := range list.Result.Tools {
				names = append(names, tool.Name)
			}
			slices.Sort(names)
			if !slices.Equal(names, tc.want) {
				t.Errorf("tools = %v, want %v", names, tc.want)
			}
		})
	}
}

func TestProbeSchemeRefusals(t *testing.T) {
	lines := runProbe(t, newRoot(t), listOf(
		`{"call":"navigate","args":{"tab_id":12,"url":"data:text/html,x"}}`,
		`{"call":"navigate","args":{"tab_id":12,"url":"chrome://version"}}`,
		`{"call":"tab_open","args":{"url":"data:text/html,x"}}`,
		`{"call":"tab_open","args":{"url":"chrome://version"}}`,
	))
	lines.wantCode(t, 1, proto.CodeBadArgs)
	lines.wantCode(t, 2, proto.CodeNotAttachable)
	lines.wantCode(t, 3, proto.CodeBadArgs)
	lines.wantCode(t, 4, proto.CodeNotAttachable)
}

// TestProbeNavigateErrors shows UC16 on the pipes. A policy applies to the whole
// Chrome install, so the script gives that error.
func TestProbeNavigateErrors(t *testing.T) {
	root := newRoot(t)
	startExt(t, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"navigate": {
		{Error: new(proto.MustError(proto.CodeNavigateFailed, "net::ERR_CONNECTION_REFUSED",
			"Check the URL, or ask the user.", proto.SourceBuiltin))},
		{Error: new(proto.MustError(proto.CodePolicyRestricted, "Host access is restricted by policy.",
			"Ask the user to check the Chrome policy.", proto.SourceOrganization))},
	}}})
	lines := runProbe(t, root, listOf(
		`{"call":"tab_open","save":"tab"}`,
		`{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":"http://127.0.0.1:1/"}}`,
		`{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":"http://blocked.example/"}}`,
	))
	lines.wantOK(t, 1)
	if block := lines.wantCode(t, 2, proto.CodeNavigateFailed); block["source"] != "builtin" {
		t.Errorf("source = %v", block["source"])
	}
	if block := lines.wantCode(t, 3, proto.CodePolicyRestricted); block["source"] != "organization" {
		t.Errorf("source = %v", block["source"])
	}
}

// TestProbeNavigateHistory shows both methods on the pipes. fakeext copies args.url
// into page.url, so a history reply needs a Patch: the extension reads that url from
// the tab, and the word "back" must never reach page.url.
func TestProbeNavigateHistory(t *testing.T) {
	root := newRoot(t)
	const direct, earlier = "http://example.test/next", "http://example.test/start"
	history := func(url string) fakeext.Reply {
		return fakeext.Reply{Patch: json.RawMessage(fmt.Sprintf(
			`{"result":{"method":"history"},"page":{"url":%q,"title":"LBA page"}}`, url))}
	}
	ext := startExt(t, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"navigate": {
		{},
		history(earlier),
		history(direct),
		{Error: new(proto.MustError(proto.CodeBadArgs, "This tab has no history entry to go back to.",
			"Call navigate with a url.", proto.SourceBuiltin))},
	}}})
	step := func(target string) string {
		return fmt.Sprintf(`{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":%q}}`, target)
	}
	lines := runProbe(t, root, listOf(
		`{"call":"tab_open","save":"tab"}`,
		step(direct),
		step("back"),
		step("forward"),
		step("back"),
	))
	lines.wantOK(t, 1)
	for _, c := range []struct {
		step    int
		method  string
		pageURL string
	}{
		{2, "direct", direct},
		{3, "history", earlier},
		{4, "history", direct},
	} {
		block := lines.wantOK(t, c.step)
		wantResult := map[string]any{"status": "complete", "method": c.method}
		if got := block["result"]; !reflect.DeepEqual(got, wantResult) {
			t.Errorf("step %d: result = %v, want %v", c.step, got, wantResult)
		}
		if got := block["page"].(map[string]any)["url"]; got != c.pageURL {
			t.Errorf("step %d: page.url = %v, want %v", c.step, got, c.pageURL)
		}
	}
	if block := lines.wantCode(t, 5, proto.CodeBadArgs); block["source"] != "builtin" {
		t.Errorf("source = %v", block["source"])
	}
	want := []string{"tab_open", "navigate", "navigate", "navigate", "navigate"}
	if got := toolsSent(ext); !slices.Equal(got, want) {
		t.Errorf("tools sent = %v, want %v", got, want)
	}
}

// TestProbeBrowserStatus is T2 on the pipes: the group comes from the extension,
// and the keys of the table come from the daemon.
func TestProbeBrowserStatus(t *testing.T) {
	root := newRoot(t)
	startExt(t, root, nil)
	lines := runProbe(t, root, listOf(
		`{"call":"browser_status"}`,
		`{"call":"tab_open"}`,
		`{"call":"browser_status"}`,
	))
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	wantBrowser := map[string]any{
		"name":           "Google Chrome",
		"label":          nil,
		"os":             "macOS",
		"host":           strings.TrimSuffix(host, ".local"),
		"profile":        nil,
		"chrome_version": "156.0.8078.80",
	}
	for step, group := range map[int][]any{
		1: {},
		3: {map[string]any{"id": 7.0, "tab_ids": []any{12.0}}},
	} {
		block := lines.wantOK(t, step)
		if got := block["browser"]; !reflect.DeepEqual(got, wantBrowser) {
			t.Errorf("step %d: browser = %v, want %v", step, got, wantBrowser)
		}
		wantResult := map[string]any{
			"paired":            false,
			"protocol_version":  float64(proto.ProtocolVersion),
			"extension_version": "0.1.0",
			"lba_version":       version.Release,
			"host_version":      version.Release, // The lba host of the test sends its own release.
			"group":             group,
			"permissions":       "site permissions",

			// The test root has no policy file (spec 17.4, Policy files, item 8).
			"user_policy":                 "none",
			"organization_policy":         "none",
			"user_policy_rules":           0.0,
			"user_policy_skipped":         0.0,
			"organization_policy_rules":   0.0,
			"organization_policy_skipped": 0.0,
			"user_policy_tools":           0.0,
			"organization_policy_tools":   0.0,
		}
		if got := block["result"]; !reflect.DeepEqual(got, wantResult) {
			t.Errorf("step %d: result = %v, want %v", step, got, wantResult)
		}
		if text := *lines.step(t, step).Text; strings.Contains(text, "browser_id") {
			t.Errorf("step %d: the block has browser_id: %s", step, text)
		}
	}
}

// TestProbeTabOpenSlowPage shows that a late answer reaches the client with the
// final url and title, not the requested url. The file is slow.html only by name,
// because fakeext loads no page.
func TestProbeTabOpenSlowPage(t *testing.T) {
	root := newRoot(t)
	const final = "http://127.0.0.1:8765/slow.html?done=1"
	startExt(t, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"tab_open": {{
		Delay: "200ms",
		Patch: json.RawMessage(fmt.Sprintf(`{"page":{"url":%q,"title":"LBA slow"}}`, final)),
	}}}})
	lines := runProbe(t, root, listOf(`{"call":"tab_open","args":{"url":"http://127.0.0.1:8765/slow.html"}}`))
	page := lines.wantOK(t, 1)["page"].(map[string]any)
	if page["url"] != final || page["title"] != "LBA slow" {
		t.Errorf("page = %v", page)
	}
}

// TestProbePageTextSkippedEditable carries the field from the extension side to the
// client through the real host and daemon. The daemon decodes the page into a struct, so
// this hop is where a field is lost with no error.
func TestProbePageTextSkippedEditable(t *testing.T) {
	root := newRoot(t)
	startExt(t, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"page_text": {
		{Patch: json.RawMessage(`{"page":{"skipped_editable":true,"text":"kept"}}`)},
		{},
	}}})
	read := `{"call":"page_text","args":{"tab_id":"$tab.tab_id"}}`
	lines := runProbe(t, root, listOf(`{"call":"tab_open","save":"tab"}`, read, read))
	signal := lines.wantOK(t, 2)["page"].(map[string]any)
	if signal["skipped_editable"] != true || signal["text"] != "kept" {
		t.Errorf("page = %v, want the field and the text", signal)
	}
	plain := lines.wantOK(t, 3)["page"].(map[string]any)
	if _, ok := plain["skipped_editable"]; ok {
		t.Errorf("page = %v, want no skipped_editable", plain)
	}
}

// TestProbeTabCloseUnknownPasses shows the unknown_tab of the extension on the
// pipes. It names the asked tab and no tab of the set.
func TestProbeTabCloseUnknownPasses(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, nil)
	lines := runProbe(t, root, listOf(
		`{"call":"tab_open"}`,
		`{"call":"tab_close","args":{"tab_id":999}}`,
		`{"call":"tab_list"}`,
		`{"call":"navigate","args":{"tab_id":999,"url":"data:text/html,x"}}`,
		`{"call":"navigate","args":{"tab_id":999,"url":"chrome://version"}}`,
	))
	header := lines.wantOK(t, 1)["browser"]
	block := lines.wantCode(t, 2, proto.CodeUnknownTab)
	if text := fmt.Sprint(block["message"], block["fix"]); !strings.Contains(text, "999") || strings.Contains(text, "12") {
		t.Errorf("block = %v", block)
	}
	// The failure form of spec 17.1: a failure on a link has the header of a success,
	// and a failure that reaches no link has none.
	if got := block["browser"]; !reflect.DeepEqual(got, header) {
		t.Errorf("step 2: browser = %v, want %v", got, header)
	}
	for step, code := range map[int]proto.ErrorCode{4: proto.CodeBadArgs, 5: proto.CodeNotAttachable} {
		if got, has := lines.wantCode(t, step, code)["browser"]; has {
			t.Errorf("step %d: browser = %v, want no key", step, got)
		}
	}
	tabs := lines.wantOK(t, 3)["result"].(map[string]any)["tabs"].([]any)
	if len(tabs) != 1 || tabs[0].(map[string]any)["tab_id"] != 12.0 {
		t.Errorf("tabs = %v, want tab 12 still open", tabs)
	}
	want := []string{"tab_open", "tab_close", "tab_list"}
	if got := toolsSent(ext); !slices.Equal(got, want) {
		t.Errorf("tools sent = %v, want %v", got, want)
	}
}

// TestProbeFullPath walks the tools through a real host. The event goes on the one
// queue of the link before the file exists, so the tab_list reply follows it on the
// socket and the test needs no sleep. "Error plus event in one result" needs a wait
// that the probe cannot do, and TestMCPBlockedTab proves it.
func TestProbeFullPath(t *testing.T) {
	root := newRoot(t)
	file := filepath.Join(root, "go")
	ext := startExt(t, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"page_text": {
		{Patch: json.RawMessage(`{"page":{"text":"a & b <c> d"}}`)},
	}}})
	navigate := `{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":"http://example.test/?a=1&b=2"}}`
	p := startProbe(t, root, listOf(
		`{"call":"tab_open","save":"tab"}`,
		navigate,
		`{"call":"page_text","args":{"tab_id":"$tab.tab_id"}}`,
		fmt.Sprintf(`{"wait_file":%q}`, file),
		`{"call":"tab_list"}`,
		navigate,
		navigate,
		`{"call":"tab_close","args":{"tab_id":"$tab.tab_id"}}`,
	))
	p.waitPause()
	client := waitDaemon(t, ext).Client
	if err := ext.Send(client, json.RawMessage(eventText)); err != nil {
		t.Fatal(err)
	}
	resume(t, file)
	lines := p.wantCleanEnd()

	lines.wantOK(t, 1)
	if got := lines.wantOK(t, 2)["page"].(map[string]any)["url"]; got != "http://example.test/?a=1&b=2" {
		t.Errorf("url = %v", got)
	}
	lines.wantOK(t, 3)
	text := *lines.step(t, 3).Text
	if !strings.Contains(text, `"text":"a & b <c> d"`) {
		t.Errorf("the text block does not hold the page bytes: %s", text)
	}
	if strings.Contains(text, `\u00`) || strings.Contains(text, `&amp;`) {
		t.Errorf("the text block has an escape: %s", text)
	}
	events := lines.wantOK(t, 5)["events"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["name"] != "debugger_detached" {
		t.Errorf("events = %v, want the event", events)
	}
	if got := lines.wantCode(t, 6, proto.CodeDebuggerDetached)["events"].([]any); len(got) != 0 {
		t.Errorf("events = %v, want none", got)
	}
	if got := lines.wantOK(t, 7)["events"].([]any); len(got) != 0 {
		t.Errorf("events = %v, want none", got)
	}
	lines.wantOK(t, 8)
	want := []string{"tab_open", "navigate", "page_text", "tab_list", "navigate", "tab_close"}
	if got := toolsSent(ext); !slices.Equal(got, want) {
		t.Errorf("tools sent = %v, want %v", got, want)
	}
}

// TestProbeLateClientName is a client on protocol 2026-07-28. It sends no initialize,
// so the name comes only in the _meta of a request. The second pause keeps the
// daemon alive until its repeat hello has left, because that send has its own
// goroutine.
func TestProbeLateClientName(t *testing.T) {
	root := newRoot(t)
	first, last := filepath.Join(root, "first"), filepath.Join(root, "last")
	ext := startExt(t, root, nil)
	p := startProbe(t, root, listOf(
		fmt.Sprintf(`{"wait_file":%q}`, first),
		rawCall(900, `{"name":"tab_list","_meta":{`+
			`"io.modelcontextprotocol/protocolVersion":"2026-07-28",`+
			`"io.modelcontextprotocol/clientCapabilities":{},`+
			`"io.modelcontextprotocol/clientInfo":{"name":"late-client","version":"0"}}}`),
		fmt.Sprintf(`{"wait_file":%q}`, last),
	), "--no-initialize")
	p.waitPause()
	if got := waitDaemon(t, ext).ClientName; got != "unknown" {
		t.Errorf("first client name = %q", got)
	}
	resume(t, first)
	waitRecord(t, ext, func(e proto.Envelope) bool {
		return e.Name == proto.EventHello && e.From == proto.FromDaemon && e.ClientName == "late-client"
	})
	resume(t, last)
	p.wantCleanEnd().wantOK(t, 2)
}

func TestProbeMalformedFrameEnds(t *testing.T) {
	p := startProbe(t, newRoot(t), listOf(`{"raw":"not json"}`))
	_, end := p.finish()
	if end.ExitCode != 1 || end.Signal != "" {
		t.Errorf("end = %+v, want exit code 1", end)
	}
	wantOneLine(t, p.stderr.String(), "mcp")
	if strings.Contains(p.stderr.String(), "panic") {
		t.Errorf("stderr = %q", p.stderr.String())
	}
}

// TestMCPModeSignalWithCallOpen ends lba with a call that the extension holds. The
// probe keeps stdin open, so only the signal can end it.
func TestMCPModeSignalWithCallOpen(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			root := newRoot(t)
			ext := startExt(t, root, holdNavigate())
			p := startProbe(t, root, heldNavigate(filepath.Join(root, "never")))
			req := waitRecord(t, ext, func(e proto.Envelope) bool { return e.Tool == "navigate" })
			pid, err := strconv.Atoi(req.Client)
			if err != nil {
				t.Fatal(err)
			}
			sock := filepath.Join(root, "state", "sock", req.Client+".sock")
			if fileGone(t, sock) {
				t.Fatal("no socket file with the call open")
			}
			if err := syscall.Kill(pid, sig); err != nil {
				t.Fatal(err)
			}
			_, end := p.finish()
			if end.ExitCode != 0 || end.Signal != "" {
				t.Errorf("end = %+v, stderr %q", end, p.stderr.String())
			}
			if !fileGone(t, sock) {
				t.Error("socket file is still there")
			}
		})
	}
}
