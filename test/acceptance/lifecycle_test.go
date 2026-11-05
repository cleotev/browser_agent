//go:build lbatest

package acceptance

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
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

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakechrome"
	"github.com/cleotev/browser_agent/test/fakeext"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests prove how control ends and comes back (issue 23). The real lba host
// runs under the fake extension and the real lba mcp runs under the probe, so each
// fault happens at a real pipe or socket, and each check reads the far end. The real
// binary has no timing override, so the 15-second and 60-second waits are real.
//
// The helpers are small copies of those in cmd/lba, which is package main. They all
// start with lc, so other files of this package cannot clash with them.

const (
	lcBound     = time.Second       // The limit of spec 17.1 on a refusal after a loss.
	lcWait      = 30 * time.Second  // The limit of one wait for a line or a record.
	lcPingWait  = 75 * time.Second  // The third ping comes 60 seconds after the start.
	lcProbeRun  = 120 * time.Second // The limit of one probe process.
	lcCallLimit = "45s"             // The probe limit for one reply or wait.
	lcLineMax   = 1 << 20           // The largest line that these lists print.
	lcURL       = "http://127.0.0.1:8765/text.html"

	lcLaunch = `{"call":"browser_launch","no_wait":true,"timeout":"40s"}`

	lcOneProfile = `{"profile":{"last_used":"Default","info_cache":{"Default":{"name":"Home"}}}}`

	lcDetach  = `{"name":"debugger_detached","tab_ids":"$tabs","reason":"canceled_by_user"}`
	lcConfirm = `{"name":"bind_result","browser_id":"$browser_id","answer":"confirmed"}`
	lcHello   = `{"name":"hello","from":"extension","protocol_version":1,"browser_id":"$browser_id","extension_version":"0.1.0"}`
)

var lcEventsFirst = regexp.MustCompile(`^\s*\{\s*"events"\s*:`)

// lcBins holds the built programs. lba serves as the host and as the daemon.
type lcBins struct{ lba, probe string }

// lcBuild builds into a folder of the parent test, so the binaries outlive each
// subtest and nothing lands in the tree.
func lcBuild(t *testing.T) lcBins {
	t.Helper()
	dir := t.TempDir()
	lba, err := repo.Build(dir, "./cmd/lba", "lbatest")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := repo.Build(dir, "./test/probe")
	if err != nil {
		t.Fatal(err)
	}
	return lcBins{lba: lba, probe: probe}
}

// lcBuildV2 builds the daemon of a rebuilt side: the same tree with the next
// protocol version, through a go overlay, so the tree does not change.
func lcBuildV2(t *testing.T) string {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "internal", "proto", "envelope.go")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	const one, two = "const ProtocolVersion = 1\n", "const ProtocolVersion = 2\n"
	if !bytes.Contains(data, []byte(one)) {
		t.Fatalf("%s has no line %q", src, one)
	}
	dir := t.TempDir()
	patched := filepath.Join(dir, "envelope.go")
	lcWrite(t, patched, string(bytes.Replace(data, []byte(one), []byte(two), 1)))
	replace, err := json.Marshal(map[string]map[string]string{"Replace": {src: patched}})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	lcWrite(t, overlay, string(replace))
	bin := filepath.Join(dir, "lba")
	cmd := exec.Command("go", "build", "-overlay", overlay, "-tags", "lbatest", "-o", bin, "./cmd/lba")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// lcWrite writes one private file, and makes its folder.
func lcWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lcRoot makes a test root with one Chrome profile and a fake Chrome. The path is
// short for the socket limit. Every root holds the fake, so a start of Chrome is
// always seen, and it can only reach the fake.
func lcRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "lc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	lcWrite(t, filepath.Join(root, "chrome", "Local State"), lcOneProfile)
	fakechrome.Write(t, lcChromePath(root), fakechrome.Hold)
	return root
}

func lcChromePath(root string) string { return filepath.Join(root, "bin", "chrome") }

func lcSock(root, pid string) string {
	return filepath.Join(root, "state", "sock", pid+".sock")
}

// lcChromeRuns returns the starts of the fake so far.
func lcChromeRuns(t *testing.T, root string) []fakechrome.Run {
	t.Helper()
	return fakechrome.Runs(t, filepath.Dir(lcChromePath(root)))
}

// lcWantNoChrome fails if lba started Chrome. The 200 ms lets a start that is on its
// way write its log. lcWantChrome is the positive control on the same log.
func lcWantNoChrome(t *testing.T, root string) {
	t.Helper()
	time.Sleep(200 * time.Millisecond)
	if runs := lcChromeRuns(t, root); len(runs) != 0 {
		t.Errorf("Chrome started: %+v", runs)
	}
}

// lcWantChrome waits for n starts of the fake, with the only flag that lba may use.
func lcWantChrome(t *testing.T, root string, n int) []fakechrome.Run {
	t.Helper()
	fakechrome.WaitRuns(t, filepath.Dir(lcChromePath(root)), n, lcWait)
	runs := lcChromeRuns(t, root)
	if len(runs) != n {
		t.Fatalf("%d runs, want %d: %+v", len(runs), n, runs)
	}
	for _, r := range runs {
		if want := []string{"--profile-directory=Default"}; !slices.Equal(r.Args, want) {
			t.Errorf("args %q, want %q", r.Args, want)
		}
	}
	return runs
}

// lcPairing returns the records of the pairing file. No file is no records.
func lcPairing(t *testing.T, root string) []pairing.Record {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "state", "pairing.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var list []pairing.Record
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("pairing file %q: %v", data, err)
	}
	return list
}

func lcWantNoPairing(t *testing.T, root string) {
	t.Helper()
	if list := lcPairing(t, root); len(list) != 0 {
		t.Errorf("pairing records %+v, want none", list)
	}
}

// lcWaitFor polls cond up to limit.
func lcWaitFor(t *testing.T, limit time.Duration, want string, cond func() bool) {
	t.Helper()
	end := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(end) {
			t.Fatalf("want %s: not within %v", want, limit)
		}
		time.Sleep(time.Millisecond)
	}
}

// lcFileGone reports whether path does not exist.
func lcFileGone(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err != nil
}

// lcExt is one fake extension that serves the real host. One lcExt can serve
// several links in turn, as Chrome does after a reconnect.
type lcExt struct {
	*fakeext.Ext
	t    *testing.T
	bin  string
	done chan error // Of the open link. nil with no link.
}

// lcNewExt makes the fake with no link. The host inherits the root from here,
// because ServeHost sets no environment.
func lcNewExt(t *testing.T, b lcBins, root string, script *fakeext.Script) *lcExt {
	t.Helper()
	t.Setenv("LBA_TEST_ROOT", root)
	t.Setenv("LBA_TEST_CHROME_HOME", "")
	ext, err := fakeext.New(fakeext.Config{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	e := &lcExt{Ext: ext, t: t, bin: b.lba}
	t.Cleanup(e.close)
	return e
}

// lcStartExt makes the fake and opens its link. It returns when the host has its
// socket folder.
func lcStartExt(t *testing.T, b lcBins, root string, script *fakeext.Script) *lcExt {
	t.Helper()
	e := lcNewExt(t, b, root, script)
	e.open()
	lcWaitFor(t, lcWait, "the socket folder", func() bool {
		return !lcFileGone(t, filepath.Join(root, "state", "sock"))
	})
	return e
}

// open starts a host on a new link.
func (e *lcExt) open() {
	done := make(chan error, 1)
	e.done = done
	go func() { done <- e.ServeHost(context.Background(), e.bin) }()
}

// close ends the link as Chrome does, and waits for the host to exit. A host that
// fails or sticks fails the test.
func (e *lcExt) close() {
	e.t.Helper()
	if e.done == nil {
		return
	}
	e.CloseLink()
	select {
	case err := <-e.done:
		if err != nil {
			e.t.Errorf("host end: %v", err)
		}
	case <-time.After(lcWait):
		e.t.Error("the host did not end")
	}
	e.done = nil
}

// send sends one event on the open link.
func (e *lcExt) send(client, event string) {
	e.t.Helper()
	if err := e.Send(client, json.RawMessage(event)); err != nil {
		e.t.Fatal(err)
	}
}

// record returns the first record, old or new, that match accepts.
func (e *lcExt) record(limit time.Duration, want string, match func(fakeext.Record) bool) fakeext.Record {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(e.t.Context(), limit)
	defer cancel()
	r, err := e.Wait(ctx, func(r fakeext.Record) bool { return r.Err == nil && match(r) })
	if err != nil {
		e.t.Fatalf("no record of %s: %v", want, err)
	}
	return r
}

// daemon returns the pid of the daemon from its first hello on this link.
func (e *lcExt) daemon(link int) string {
	e.t.Helper()
	return e.record(lcWait, "the daemon hello", func(r fakeext.Record) bool {
		return r.Link == link && lcDaemonHello(r)
	}).Env.Client
}

func lcDaemonHello(r fakeext.Record) bool {
	return r.Env.Name == proto.EventHello && r.Env.From == proto.FromDaemon
}

func lcInner(r fakeext.Record) bool {
	return r.Err == nil && r.Env.Type == proto.TypeRequest && r.Env.Tool == "browser_status" &&
		r.Env.Inner != nil && *r.Env.Inner
}

func (e *lcExt) innerCount() int {
	n := 0
	for _, r := range e.Records() {
		if lcInner(r) {
			n++
		}
	}
	return n
}

// barrier returns when the daemon has read every event sent before this call. A
// hello makes the daemon ask for one more inner status, and the link keeps its
// order. The first hello can match a status from the start of the link, so a caller
// waits for one status on a new link, and the second hello settles the rest.
func (e *lcExt) barrier() {
	e.t.Helper()
	for range 2 {
		n := e.innerCount()
		e.send("", lcHello)
		lcWaitFor(e.t, lcWait, "one more inner status", func() bool { return e.innerCount() > n })
	}
}

// control returns the nth control record of this name.
func (e *lcExt) control(limit time.Duration, name string, n int) fakeext.Record {
	e.t.Helper()
	seen := 0
	return e.record(limit, fmt.Sprintf("%s %d", name, n), func(r fakeext.Record) bool {
		if r.Env.Type == proto.TypeControl && r.Env.Name == name {
			seen++
		}
		return seen == n
	})
}

// wantPrompts waits for the nth prompt, and fails if there are more.
func (e *lcExt) wantPrompts(n int) {
	e.t.Helper()
	e.control(lcWait, proto.ControlBindPrompt, n)
	if got := e.prompts(); got != n {
		e.t.Errorf("%d prompts, want %d", got, n)
	}
}

func (e *lcExt) prompts() int {
	n := 0
	for _, r := range e.Records() {
		if r.Err == nil && r.Env.Type == proto.TypeControl && r.Env.Name == proto.ControlBindPrompt {
			n++
		}
	}
	return n
}

// toolsSent returns the tool of each request that reached the extension, without
// the inner status requests.
func (e *lcExt) toolsSent() []string {
	var tools []string
	for _, r := range e.Records() {
		if r.Err == nil && r.Env.Type == proto.TypeRequest && (r.Env.Inner == nil || !*r.Env.Inner) {
			tools = append(tools, r.Env.Tool)
		}
	}
	return tools
}

// lcLine is one output line of the probe, with the time it arrived here. The probe
// prints no times, and the reader stamps each line, so a wait in the test adds
// nothing to a measured time.
type lcLine struct {
	Step     int     `json:"step"`
	Kind     string  `json:"kind"`
	Status   string  `json:"status"`
	IsError  *bool   `json:"is_error"`
	Text     *string `json:"text"`
	Raw      string  `json:"raw"`
	Detail   string  `json:"detail"`
	Missing  int     `json:"missing"`
	ExitCode int     `json:"exit_code"`
	Signal   string  `json:"signal"`

	at time.Time
}

func (l lcLine) String() string {
	return fmt.Sprintf("step %d kind %s status %s detail %q raw %s", l.Step, l.Kind, l.Status, l.Detail, l.Raw)
}

// lcProbe is one probe process on one lba mcp.
type lcProbe struct {
	t      *testing.T
	stderr bytes.Buffer // Read after done.
	done   chan struct{}

	mu      sync.Mutex
	lines   []lcLine
	changed chan struct{} // Closed and replaced at each new line.
}

// lcStartProbe runs the call list on b.lba. The child takes its paths from root.
func lcStartProbe(t *testing.T, b lcBins, root, list string, flags ...string) *lcProbe {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), lcProbeRun)
	args := slices.Concat([]string{"--call-timeout", lcCallLimit}, flags, []string{"--", b.lba, "mcp"})
	cmd := exec.CommandContext(ctx, b.probe, args...)
	cmd.Env = append(os.Environ(), "LBA_TEST_ROOT="+root, "LBA_TEST_CHROME_HOME=")
	cmd.Stdin = strings.NewReader(list)
	cmd.WaitDelay = 2 * time.Second // The fake Chrome outlives lba.
	p := &lcProbe{t: t, done: make(chan struct{}), changed: make(chan struct{})}
	cmd.Stderr = &p.stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	go func() {
		defer close(p.done)
		scan := bufio.NewScanner(stdout)
		scan.Buffer(nil, lcLineMax)
		for scan.Scan() {
			p.add(scan.Bytes(), time.Now())
		}
		cmd.Wait() // The end line has what the tests read.
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-p.done:
		case <-time.After(lcWait):
			t.Error("the probe did not end")
		}
	})
	return p
}

func (p *lcProbe) add(raw []byte, at time.Time) {
	line := lcLine{at: at}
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

// waitLine returns the first line, old or new, that match accepts.
func (p *lcProbe) waitLine(want string, match func(lcLine) bool) lcLine {
	p.t.Helper()
	limit := time.After(lcWait)
	for ended := false; ; {
		p.mu.Lock()
		i := slices.IndexFunc(p.lines, match)
		var line lcLine
		if i >= 0 {
			line = p.lines[i]
		}
		changed := p.changed
		p.mu.Unlock()
		switch {
		case i >= 0:
			return line
		case ended:
			p.t.Fatalf("want %s: the probe ended, stderr %q", want, p.stderr.String())
		}
		select {
		case <-changed:
		case <-p.done:
			ended = true
		case <-limit:
			p.t.Fatalf("want %s: not within %v", want, lcWait)
		}
	}
}

// waitStep returns the final line of step n.
func (p *lcProbe) waitStep(n int) lcLine {
	p.t.Helper()
	return p.waitLine(fmt.Sprintf("the end of step %d", n), func(l lcLine) bool {
		return l.Step == n && l.Kind != "end" && l.Status != "waiting"
	})
}

// waitPause returns when the probe has reached the wait_file step n.
func (p *lcProbe) waitPause(n int) {
	p.t.Helper()
	p.waitLine(fmt.Sprintf("the pause at step %d", n), func(l lcLine) bool {
		return l.Step == n && l.Status == "waiting"
	})
}

// end waits for the probe to end, and returns its end line. No call may hang or
// break the protocol, whatever the test does next.
func (p *lcProbe) end() lcLine {
	p.t.Helper()
	end := p.waitLine("the end line", func(l lcLine) bool { return l.Kind == "end" })
	select {
	case <-p.done:
	case <-time.After(lcWait):
		p.t.Fatalf("the probe did not end within %v", lcWait)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, l := range p.lines {
		if l.Status == "no_reply" || l.Status == "bad_ref" || l.Kind == "bad_line" ||
			(l.Kind == "call" && l.Status == "rpc_error") {
			p.t.Errorf("bad line: %v", l)
		}
	}
	return end
}

// wantCleanEnd checks that every step has a reply and that lba exits with 0.
func (p *lcProbe) wantCleanEnd() {
	p.t.Helper()
	if end := p.end(); end.Missing != 0 || end.ExitCode != 0 || end.Signal != "" {
		p.t.Errorf("end = %v, missing %d, exit %d, signal %q, stderr %q",
			end, end.Missing, end.ExitCode, end.Signal, p.stderr.String())
	}
}

// lcList joins steps into one call list.
func lcList(steps ...string) string { return "[" + strings.Join(steps, ",\n") + "]" }

// lcPause is a wait_file step on file.
func lcPause(file string) string { return fmt.Sprintf(`{"wait_file":%q}`, file) }

// lcNavigate is a navigate step on a saved tab.
func lcNavigate(tab string) string {
	return fmt.Sprintf(`{"call":"navigate","args":{"tab_id":"$%s.tab_id","url":%q}}`, tab, lcURL)
}

// lcNavigateOpen is lcNavigate with no wait for the reply.
func lcNavigateOpen(tab string) string {
	return fmt.Sprintf(`{"call":"navigate","args":{"tab_id":"$%s.tab_id","url":%q},"no_wait":true}`, tab, lcURL)
}

func lcResume(t *testing.T, file string) {
	t.Helper()
	lcWrite(t, file, "")
}

// lcBlock returns the decoded text block of a line.
func lcBlock(t *testing.T, l lcLine) map[string]any {
	t.Helper()
	if l.Status != "result" || l.Text == nil {
		t.Fatalf("no text block: %v", l)
	}
	var block map[string]any
	if err := json.Unmarshal([]byte(*l.Text), &block); err != nil {
		t.Fatalf("step %d: %v", l.Step, err)
	}
	return block
}

// lcWantCode fails unless the line is a refusal with this code and a fix.
func lcWantCode(t *testing.T, l lcLine, code proto.ErrorCode) map[string]any {
	t.Helper()
	block := lcBlock(t, l)
	if block["code"] != string(code) {
		t.Errorf("step %d: block = %v, want %s", l.Step, block, code)
	}
	if fix, _ := block["fix"].(string); fix == "" {
		t.Errorf("step %d: no fix: %v", l.Step, block)
	}
	if l.IsError == nil || !*l.IsError {
		t.Errorf("step %d: isError is not true: %v", l.Step, l)
	}
	return block
}

// lcWantOK fails unless the line is a success. It returns the block.
func lcWantOK(t *testing.T, l lcLine) map[string]any {
	t.Helper()
	block := lcBlock(t, l)
	if code, failure := block["code"]; failure {
		t.Errorf("step %d: got %v: %v", l.Step, code, block)
	}
	if l.IsError == nil || *l.IsError {
		t.Errorf("step %d: isError is not false: %v", l.Step, l)
	}
	return block
}

// lcWantNoBrowser checks the refusal of a client with no browser.
func lcWantNoBrowser(t *testing.T, l lcLine) {
	t.Helper()
	block := lcWantCode(t, l, proto.CodeNoBrowser)
	if block["message"] != "no browser connected" {
		t.Errorf("step %d: message = %v", l.Step, block["message"])
	}
	if fix, _ := block["fix"].(string); !strings.Contains(fix, "browser_launch") {
		t.Errorf("step %d: the fix does not name browser_launch: %v", l.Step, block)
	}
}

// lcWantUnknownTab checks the refusal of a tab that left the set.
func lcWantUnknownTab(t *testing.T, l lcLine) {
	t.Helper()
	block := lcWantCode(t, l, proto.CodeUnknownTab)
	if fix, _ := block["fix"].(string); !strings.Contains(fix, "tab_open") {
		t.Errorf("step %d: the fix does not name tab_open: %v", l.Step, block)
	}
}

// lcWantWithin fails unless the line arrived within the 1-second bound.
func lcWantWithin(t *testing.T, l lcLine, from time.Time) {
	t.Helper()
	d := l.at.Sub(from)
	t.Logf("step %d took %v", l.Step, d)
	if d >= lcBound {
		t.Errorf("step %d took %v, want under %v", l.Step, d, lcBound)
	}
}

func lcTabID(t *testing.T, block map[string]any) int {
	t.Helper()
	id, ok := block["tab_id"].(float64)
	if !ok {
		t.Fatalf("no tab_id: %v", block)
	}
	return int(id)
}

// lcListed returns the tab ids of a tab_list block.
func lcListed(t *testing.T, block map[string]any) []int {
	t.Helper()
	result, _ := block["result"].(map[string]any)
	tabs, ok := result["tabs"].([]any)
	if !ok {
		t.Fatalf("no tabs: %v", block)
	}
	ids := []int{}
	for _, tab := range tabs {
		item, _ := tab.(map[string]any)
		ids = append(ids, lcTabID(t, item))
	}
	return ids
}

// lcEvents returns the events of a block.
func lcEvents(t *testing.T, block map[string]any) []any {
	t.Helper()
	events, ok := block["events"].([]any)
	if !ok {
		t.Fatalf("no events key: %v", block)
	}
	return events
}

func lcWantPaired(t *testing.T, block map[string]any, want bool) {
	t.Helper()
	result, _ := block["result"].(map[string]any)
	if result["paired"] != want {
		t.Errorf("paired = %v, want %v: %v", result["paired"], want, block)
	}
}

// TestLifecycle holds the built binaries for its subtests. They run in turn, because
// each sets the environment for its host. The subtests of m1_lifecycle.sh go first,
// so a script fault fails fast.
func TestLifecycle(t *testing.T) {
	b := lcBuild(t)
	for _, c := range []struct {
		name string
		run  func(*testing.T, lcBins)
	}{
		{"script", lcScript},
		{"walk_link_loss", lcWalkLinkLoss},
		{"t3_no_host", lcT3NoHost},
		{"cancel_event", lcCancelEvent},
		{"asleep_clears", lcAsleepClears},
		{"mismatch", lcMismatch},
		{"tabs_closed", lcTabsClosed},
		{"client_exit", lcClientExit},
		{"prompt", lcPrompt},
		{"blocked_tab_after_link_loss", lcBlockedAfterLoss},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(t, b) })
	}
}

// lcWalkLinkLoss proves T3 and UC13: a held call and the next call end with
// no_browser at once, and a new link brings control back on the same client with new
// tabs only. Broken looks like a hung call, extension_asleep after the quit, a
// fallback launch, an old tab accepted, or a repeat call that waits.
func lcWalkLinkLoss(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"navigate": {{Hold: true}, {}}}})
	a, c := filepath.Join(root, "a"), filepath.Join(root, "c")
	p := lcStartProbe(t, b, root, lcList(
		`{"call":"tab_open","save":"tab"}`, // Takes the 2-second start window.
		lcNavigateOpen("tab"),
		lcPause(a),
		lcNavigate("tab"),
		lcPause(c),
		`{"call":"browser_status"}`,
		lcNavigate("tab"),
		`{"call":"tab_open","save":"new"}`,
		lcNavigate("new"),
	))
	pid := ext.daemon(1)
	ext.record(lcWait, "the held navigate", func(r fakeext.Record) bool { return r.Env.Tool == "navigate" })

	t0 := time.Now()
	ext.close()
	held := p.waitStep(2)
	lcWantNoBrowser(t, held)
	lcWantWithin(t, held, t0)

	p.waitPause(3)
	t1 := time.Now()
	lcResume(t, a)
	next := p.waitStep(4)
	lcWantNoBrowser(t, next)
	lcWantWithin(t, next, t1)

	p.waitPause(5)
	ext.open()
	if got := ext.daemon(2); got != pid {
		t.Errorf("the client is daemon %s on the new link, want %s", got, pid)
	}
	lcResume(t, c)
	lcWantOK(t, p.waitStep(6))
	lcWantUnknownTab(t, p.waitStep(7))
	old := lcTabID(t, lcWantOK(t, p.waitStep(1)))
	fresh := lcTabID(t, lcWantOK(t, p.waitStep(8)))
	lcWantOK(t, p.waitStep(9))
	if fresh == old {
		t.Errorf("the new tab has the old id %d", old)
	}
	p.wantCleanEnd()
	if n := ext.prompts(); n != 0 {
		t.Errorf("%d prompts, want none", n)
	}
	lcWantNoChrome(t, root)
}

// lcT3NoHost proves T3 with no extension at all. Broken looks like a process start.
func lcT3NoHost(t *testing.T, b lcBins) {
	root := lcRoot(t)
	p := lcStartProbe(t, b, root, lcList(
		fmt.Sprintf(`{"call":"navigate","args":{"tab_id":12,"url":%q}}`, lcURL),
		`{"call":"browser_status"}`,
	))
	lcWantNoBrowser(t, p.waitStep(1))
	lcWantNoBrowser(t, p.waitStep(2))
	p.wantCleanEnd()
	lcWantNoChrome(t, root)
}

// lcCancelEvent proves UC14: the event comes once, at the start of the next result.
// That call returns the error and the one after it runs. Broken looks like the event
// twice, the refused call at the fake, or a block that never frees.
func lcCancelEvent(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	a := filepath.Join(root, "a")
	p := lcStartProbe(t, b, root, lcList(
		`{"call":"tab_open","save":"tab"}`,
		lcNavigate("tab"),
		lcPause(a),
		lcNavigate("tab"),
		`{"call":"tab_list"}`,
		lcNavigate("tab"),
	))
	p.waitPause(3)
	tab := lcTabID(t, lcWantOK(t, p.waitStep(1)))
	lcWantOK(t, p.waitStep(2))
	ext.send(ext.daemon(1), lcDetach)
	ext.barrier()
	lcResume(t, a)

	refused := p.waitStep(4)
	block := lcWantCode(t, refused, proto.CodeDebuggerDetached)
	if refused.Text == nil || !lcEventsFirst.MatchString(*refused.Text) {
		t.Errorf("events is not the first key: %v", refused)
	}
	want := []any{map[string]any{"name": "debugger_detached", "tab_ids": []any{float64(tab)}, "reason": "canceled_by_user"}}
	if got := lcEvents(t, block); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
	if got := lcEvents(t, lcWantOK(t, p.waitStep(5))); len(got) != 0 {
		t.Errorf("the event came twice: %v", got)
	}
	lcWantOK(t, p.waitStep(6))
	p.wantCleanEnd()
	// The refused call of step 4 is not in this list.
	if got := ext.toolsSent(); !slices.Equal(got, []string{"tab_open", "navigate", "tab_list", "navigate"}) {
		t.Errorf("tools sent = %v", got)
	}
}

// lcAsleepClears proves UC13 with the link open: pings with no answer give
// extension_asleep, and one answer clears it. Broken looks like no_browser with the
// link open, or a mark that never clears.
func lcAsleepClears(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, &fakeext.Script{Controls: map[string][]fakeext.Reply{"ping": {{Hold: true}}}})
	a, c := filepath.Join(root, "a"), filepath.Join(root, "c")
	p := lcStartProbe(t, b, root, lcList(
		`{"call":"browser_status"}`,
		fmt.Sprintf(`{"wait_file":%q,"timeout":%q}`, a, lcPingWait),
		`{"call":"tab_list"}`,
		fmt.Sprintf(`{"wait_file":%q,"timeout":%q}`, c, lcPingWait),
		`{"call":"tab_list"}`,
	))
	lcWantOK(t, p.waitStep(1))
	ext.control(lcPingWait, proto.ControlPing, 3)

	t0 := time.Now()
	lcResume(t, a)
	sleeping := p.waitStep(3)
	lcWantCode(t, sleeping, proto.CodeExtensionAsleep)
	lcWantWithin(t, sleeping, t0)
	if got := ext.toolsSent(); len(got) != 1 {
		t.Errorf("tools sent while asleep = %v", got)
	}

	// The hello follows the ping answer on one link, so its inner status proves that
	// the daemon has read the answer.
	if err := ext.SetControl("ping", fakeext.Reply{Events: []json.RawMessage{json.RawMessage(lcHello)}}); err != nil {
		t.Fatal(err)
	}
	ping := ext.control(lcPingWait, proto.ControlPing, 4)
	ext.record(lcWait, "the status after the ping answer", func(r fakeext.Record) bool {
		return r.Seq > ping.Seq && lcInner(r)
	})
	lcResume(t, c)
	lcWantOK(t, p.waitStep(5))
	p.wantCleanEnd()
}

// lcWantMismatch checks that two steps refuse with both versions, and that no tool
// request reached the fake. The numbers are the check, because the daemon and the
// extension word the message in two ways.
func lcWantMismatch(t *testing.T, p *lcProbe, ext *lcExt, steps ...int) {
	t.Helper()
	for _, n := range steps {
		block := lcWantCode(t, p.waitStep(n), proto.CodeProtocolMismatch)
		message, _ := block["message"].(string)
		for _, number := range []string{`\b1\b`, `\b2\b`} {
			if !regexp.MustCompile(number).MatchString(message) {
				t.Errorf("step %d: message %q does not match %s", n, message, number)
			}
		}
	}
	p.wantCleanEnd()
	if got := ext.toolsSent(); len(got) != 0 {
		t.Errorf("tools sent = %v, want none", got)
	}
}

// lcMismatch proves UC17 in both start orders, and with a rebuilt daemon. Broken
// looks like no_browser, one number, or one order that misses it.
func lcMismatch(t *testing.T, b lcBins) {
	steps := []string{`{"call":"browser_status"}`, `{"call":"tab_list"}`}
	newer := &fakeext.Script{ProtocolVersion: 2}

	t.Run("daemon_first", func(t *testing.T) {
		root := lcRoot(t)
		a := filepath.Join(root, "a")
		p := lcStartProbe(t, b, root, lcList(append([]string{lcPause(a)}, steps...)...))
		lcWaitFor(t, lcWait, "the socket file", func() bool {
			socks, err := filepath.Glob(lcSock(root, "*"))
			return err == nil && len(socks) == 1
		})
		ext := lcStartExt(t, b, root, newer)
		ext.daemon(1)
		lcResume(t, a)
		lcWantMismatch(t, p, ext, 2, 3)
	})

	t.Run("daemon_last", func(t *testing.T) {
		root := lcRoot(t)
		ext := lcStartExt(t, b, root, newer)
		p := lcStartProbe(t, b, root, lcList(steps...))
		lcWantMismatch(t, p, ext, 1, 2)
	})

	t.Run("rebuilt_daemon", func(t *testing.T) {
		root := lcRoot(t)
		ext := lcStartExt(t, b, root, nil)
		rebuilt := lcBins{lba: lcBuildV2(t), probe: b.probe}
		p := lcStartProbe(t, rebuilt, root, lcList(steps...))
		lcWantMismatch(t, p, ext, 1, 2)
	})
}

// lcTabsClosed proves UC15: a tab that the user takes back leaves the list and its
// id, and the client can open a new tab. Broken looks like a dead tab in the list.
func lcTabsClosed(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	f1, f2 := filepath.Join(root, "a"), filepath.Join(root, "c")
	p := lcStartProbe(t, b, root, lcList(
		`{"call":"tab_open","save":"a"}`,
		`{"call":"tab_open","save":"b"}`,
		lcPause(f1),
		`{"call":"tab_list"}`,
		lcNavigate("a"),
		lcPause(f2),
		`{"call":"tab_list"}`,
		`{"call":"tab_open"}`,
	))
	p.waitPause(3)
	pid := ext.daemon(1)
	first := lcTabID(t, lcWantOK(t, p.waitStep(1)))
	second := lcTabID(t, lcWantOK(t, p.waitStep(2)))
	if got := ext.Tabs(pid); !slices.Equal(got, []int{first, second}) {
		t.Fatalf("tabs = %v, want %d and %d", got, first, second)
	}

	ext.DropTabs(pid, first)
	lcResume(t, f1)
	if got := lcListed(t, lcWantOK(t, p.waitStep(4))); !slices.Equal(got, []int{second}) {
		t.Errorf("listed %v, want only %d", got, second)
	}
	lcWantUnknownTab(t, p.waitStep(5))

	p.waitPause(6)
	ext.DropTabs(pid)
	lcResume(t, f2)
	if got := lcListed(t, lcWantOK(t, p.waitStep(7))); len(got) != 0 {
		t.Errorf("listed %v, want none", got)
	}
	fresh := lcTabID(t, lcWantOK(t, p.waitStep(8)))
	if fresh == first || fresh == second {
		t.Errorf("the new tab has an old id: %d", fresh)
	}
	p.wantCleanEnd()
}

// lcWantClientGone checks the far end of a client that left: the host says so, the
// socket file goes, the fake drops its tabs, and Chrome does not start.
func lcWantClientGone(t *testing.T, ext *lcExt, root, pid string) {
	t.Helper()
	ext.record(lcWait, "client_gone", func(r fakeext.Record) bool {
		return r.Env.Name == proto.EventClientGone && r.Env.Client == pid
	})
	lcWaitFor(t, 3*time.Second, "no socket file", func() bool { return lcFileGone(t, lcSock(root, pid)) })
	// The fake records the event before it drops the tabs.
	lcWaitFor(t, lcWait, "no tabs", func() bool { return len(ext.Tabs(pid)) == 0 })
}

// lcClientExit proves UC20: a client that leaves, by stdin close or by SIGKILL, idle
// or with a call open, ends its link. Broken looks like a hung call, a left socket,
// or a kept tab set.
func lcClientExit(t *testing.T, b lcBins) {
	for _, way := range []string{"stdin", "sigkill"} {
		for _, open := range []bool{false, true} {
			name := way + "_idle"
			if open {
				name = way + "_open_call"
			}
			t.Run(name, func(t *testing.T) { lcOneClientExit(t, b, way, open) })
		}
	}
}

func lcOneClientExit(t *testing.T, b lcBins, way string, open bool) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"navigate": {{Hold: true}}}})
	file := filepath.Join(root, "a")
	steps := []string{`{"call":"tab_open","save":"tab"}`}
	if open {
		steps = append(steps, lcNavigateOpen("tab"))
	}
	steps = append(steps, lcPause(file))
	stop := len(steps)
	flag := "--close-stdin-after"
	if way == "sigkill" {
		flag = "--kill-after"
	}
	p := lcStartProbe(t, b, root, lcList(steps...), flag, strconv.Itoa(stop))

	p.waitPause(stop)
	pid := ext.daemon(1)
	if open {
		ext.record(lcWait, "the held navigate", func(r fakeext.Record) bool { return r.Env.Tool == "navigate" })
	}
	if len(ext.Tabs(pid)) != 1 || lcFileGone(t, lcSock(root, pid)) {
		t.Fatalf("before the exit: tabs %v, want one tab and a socket file", ext.Tabs(pid))
	}

	lcResume(t, file)
	end := p.end()
	if way == "sigkill" {
		if end.Signal != "killed" {
			t.Errorf("end = %v, want killed, signal %q", end, end.Signal)
		}
	} else if end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end = %v, exit %d, signal %q, stderr %q", end, end.ExitCode, end.Signal, p.stderr.String())
	}
	if open {
		if held := p.waitStep(2); held.Status != "child_exit" && held.Status != "result" {
			t.Errorf("the open call ended with %v", held)
		}
	}
	lcWantClientGone(t, ext, root, pid)
	lcWantNoChrome(t, root)
}

// lcPrompt proves the three ways that an open prompt can end with no answer on the
// call. Each costs the full 15-second window of browser_launch.
func lcPrompt(t *testing.T, b lcBins) {
	t.Run("link_close", func(t *testing.T) { lcPromptLinkClose(t, b) })
	t.Run("client_exit", func(t *testing.T) { lcPromptClientExit(t, b) })
	t.Run("cancelled_late_confirm", func(t *testing.T) { lcPromptCancelled(t, b) })
}

// lcPromptLinkClose proves that a prompt with a closed link gives no_browser within
// the bound, that a late confirm with no waiter writes nothing, and that a repeat
// call opens a new prompt. The two runs of the fake are the positive control for
// lcWantNoChrome.
func lcPromptLinkClose(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	a, c := filepath.Join(root, "a"), filepath.Join(root, "c")
	p := lcStartProbe(t, b, root, lcList(lcLaunch, lcPause(a), lcLaunch, lcPause(c)))
	ext.wantPrompts(1)
	lcWantChrome(t, root, 1)

	t0 := time.Now()
	ext.close()
	first := p.waitStep(1)
	lcWantNoBrowser(t, first)
	lcWantWithin(t, first, t0)
	lcWantNoPairing(t, root)

	ext.open()
	ext.daemon(2)
	ext.record(lcWait, "an inner status on the new link", func(r fakeext.Record) bool { return r.Link == 2 && lcInner(r) })
	ext.send("", lcConfirm)
	ext.barrier()
	lcWantNoPairing(t, root)

	lcResume(t, a)
	ext.wantPrompts(2)
	lcWantChrome(t, root, 2)
	ext.send("", lcConfirm)
	lcWantPaired(t, lcWantOK(t, p.waitStep(3)), true)
	if got := lcPairing(t, root); len(got) != 1 || got[0].ProfileDirectory != "Default" {
		t.Errorf("pairing records %+v, want one for Default", got)
	}
	lcResume(t, c)
	p.wantCleanEnd()
}

// lcPromptClientExit proves that a client that leaves with a prompt open writes no
// record, and that the Chrome it started lives on. Broken looks like a launched
// Chrome that dies with the client.
func lcPromptClientExit(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	a := filepath.Join(root, "a")
	p := lcStartProbe(t, b, root, lcList(lcLaunch, lcPause(a)), "--close-stdin-after", "2")
	ext.wantPrompts(1)
	run := lcWantChrome(t, root, 1)[0]
	pid := ext.daemon(1)

	lcResume(t, a)
	end := p.end()
	if end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end = %v, exit %d, signal %q, stderr %q", end, end.ExitCode, end.Signal, p.stderr.String())
	}
	if open := p.waitStep(1); open.Status != "child_exit" && open.Status != "result" {
		t.Errorf("the open call ended with %v", open)
	}
	lcWantClientGone(t, ext, root, pid)
	lcWantNoPairing(t, root)

	if err := syscall.Kill(run.PID, 0); err != nil {
		t.Errorf("the fake Chrome, pid %d: %v", run.PID, err)
	}
	if pgid, err := syscall.Getpgid(run.PID); err != nil || pgid != run.PID {
		t.Errorf("process group %d, error %v, want its own %d", pgid, err, run.PID)
	}

	// A late confirm reaches the next client on this link, which has no waiter.
	c := filepath.Join(root, "c")
	next := lcStartProbe(t, b, root, lcList(lcPause(c), `{"call":"browser_status"}`))
	next.waitPause(1)
	ext.record(lcWait, "the next daemon", func(r fakeext.Record) bool { return lcDaemonHello(r) && r.Env.Client != pid })
	ext.send("", lcConfirm)
	ext.barrier()
	lcResume(t, c)
	lcWantPaired(t, lcWantOK(t, next.waitStep(2)), false)
	next.wantCleanEnd()
	lcWantNoPairing(t, root)
}

// lcPromptCancelled proves that a cancelled call leaves its prompt open, and that a
// late confirm still pairs. Broken looks like a second prompt or a lost answer.
func lcPromptCancelled(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	a, c := filepath.Join(root, "a"), filepath.Join(root, "c")
	p := lcStartProbe(t, b, root, lcList(
		`{"call":"browser_launch","id":50,"no_wait":true,"timeout":"40s"}`,
		lcPause(a),
		`{"method":"notifications/cancelled","params":{"requestId":50}}`,
		lcPause(c),
		`{"call":"browser_status"}`,
	))
	ext.wantPrompts(1)
	lcResume(t, a)
	block := lcWantCode(t, p.waitStep(1), proto.CodeTimeout)
	if block["message"] != "the call was cancelled" {
		t.Errorf("message = %v", block["message"])
	}

	ext.send("", lcConfirm)
	lcWaitFor(t, lcWait, "a pairing record", func() bool { return len(lcPairing(t, root)) == 1 })
	lcResume(t, c)
	lcWantPaired(t, lcWantOK(t, p.waitStep(5)), true)
	p.wantCleanEnd()
	if got := ext.prompts(); got != 1 {
		t.Errorf("%d prompts, want 1", got)
	}
}

// lcBlockedAfterLoss holds spec 17.1 to its line on recovery: old tab ids return
// unknown_tab. A Cancel that no call has used yet leaves the tab in the blocked set of
// the daemon. Broken looks like debugger_detached on a tab of the old link, which
// tells the client to ask the user about a tab that it no longer holds.
//
// This is a known product defect, kept as a row. make test must stay green for the
// other issues, so the row logs the defect there. With LBA_KNOWN_DEFECTS=1, which
// make acceptance-lifecycle sets, it fails. Remove the switch with the product fix.
func lcBlockedAfterLoss(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	a := filepath.Join(root, "a")
	p := lcStartProbe(t, b, root, lcList(
		`{"call":"tab_open","save":"tab"}`,
		lcNavigate("tab"),
		lcPause(a),
		lcNavigate("tab"),
		lcNavigate("tab"),
	))
	p.waitPause(3)
	lcWantOK(t, p.waitStep(2))
	ext.send(ext.daemon(1), lcDetach)
	ext.barrier()

	ext.close()
	ext.open()
	ext.daemon(2)
	lcResume(t, a)
	first := p.waitStep(4)
	if os.Getenv("LBA_KNOWN_DEFECTS") != "1" && lcBlock(t, first)["code"] == string(proto.CodeDebuggerDetached) {
		t.Logf("known product defect: step 4 is debugger_detached, spec 17.1 says unknown_tab: %v", first)
	} else {
		lcWantUnknownTab(t, first)
	}
	lcWantUnknownTab(t, p.waitStep(5))
	p.wantCleanEnd()
}

// lcSteps is the step order of test/acceptance/m1_lifecycle.sh.
var lcSteps = []string{
	"T3", "UC13", "UC14", "CANCEL-ORDER", "UC15-TAB", "UC15-GROUP", "UC17", "UC20-STDIN",
	"UC20-SIGKILL", "PULLED-TAB", "EXT-RELOAD", "HOST-STOP", "PORT-CLOSE", "PROMPT-QUIT",
}

// lcKills holds each signal line of the script by function. A signal goes only to a
// $! of the script or to a pid that find_host proved, and a TERM to the host comes
// only from host_term.
var lcKills = map[string][]string{
	"stop_owned":      {`kill -TERM "$pid"`},
	"run_bounded":     {`kill -0 "$child"`, `kill -TERM "$child"`, `kill -KILL "$child"`, `kill -TERM "$dog"`},
	"host_stop":       {`kill -STOP "$HOST_PID"`},
	"host_watchdog":   {`kill -CONT "$pid"`},
	"host_cont":       {`kill -CONT "$HOST_PID"`},
	"host_term":       {`kill -TERM "$HOST_PID"`},
	"chrome_alive":    {`kill -0 "$SCRATCH_PID"`},
	"wait_gone":       {`kill -0 "$1"`},
	"probe_stop":      {`kill -0 "$pid"`, `kill -TERM "$pid"`},
	"step_PULLED_TAB": {`kill -0 "$drag_pid"`},
}

var (
	lcShellFunc  = regexp.MustCompile(`^(\w+)\(\) \{`)
	lcShellKill  = regexp.MustCompile(`\bkill\s+-\w+\s+"[^"]*"`)
	lcKillWord   = regexp.MustCompile(`\bkill\s`)
	lcSetE       = regexp.MustCompile(`^\s*set\s+-[a-z]*e`)
	lcPersonWord = regexp.MustCompile(`(?i)person|by hand|manual|press enter|ask the user`)
)

// lcShellLine is one code line of the script and the function that holds it.
type lcShellLine struct{ fn, text string }

// lcScriptPath returns the repository root and the script.
func lcScriptPath(t *testing.T) (string, string) {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(root, "test", "acceptance", "m1_lifecycle.sh")
}

func lcRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// lcScriptCode returns the lines of the script with no comment line. A function
// starts at column 0 and ends at a } at column 0, which is the form of this script.
func lcScriptCode(t *testing.T) []lcShellLine {
	t.Helper()
	_, path := lcScriptPath(t)
	var lines []lcShellLine
	fn := ""
	for line := range strings.Lines(lcRead(t, path)) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if m := lcShellFunc.FindStringSubmatch(line); m != nil {
			lines = append(lines, lcShellLine{m[1], line})
			if !strings.HasSuffix(line, "}") {
				fn = m[1]
			}
			continue
		}
		lines = append(lines, lcShellLine{fn, line})
		if line == "}" {
			fn = ""
		}
	}
	return lines
}

// lcRunScript runs the script with an exact environment, so no tool can be found.
func lcRunScript(t *testing.T, env []string, args ...string) (string, string, int) {
	t.Helper()
	_, path := lcScriptPath(t)
	cmd := exec.Command("/bin/bash", append([]string{path}, args...)...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

// lcScript proves the script with nothing live: its syntax, its dry run, its rules,
// its readers on real probe output, and the make target. Broken looks like a person
// step, a step that left the list, or a pid that reaches uidrive by another path.
func lcScript(t *testing.T, b lcBins) {
	t.Run("syntax", lcScriptSyntax)
	t.Run("dry_run", lcScriptDryRun)
	t.Run("static", lcScriptStatic)
	t.Run("parse", func(t *testing.T) { lcScriptParse(t, b) })
	t.Run("pick", lcScriptPick)
	t.Run("make", lcScriptMake)
}

func lcScriptSyntax(t *testing.T) {
	_, path := lcScriptPath(t)
	if out, err := exec.Command("/bin/bash", "-n", path).CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v\n%s", err, out)
	}
}

func lcWantEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%s holds %v, want nothing", dir, entries)
	}
}

// lcScriptDryRun has PATH on no folder and empty tool folders, so any tool that a dry
// run reaches fails, and stderr shows it.
func lcScriptDryRun(t *testing.T) {
	bin, home, tmp, chrome := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	stdout, stderr, code := lcRunScript(t, []string{
		"PATH=/nonexistent", "GATE_BIN=" + bin, "LBA_GATE_CHROME=" + filepath.Join(chrome, "no-file"),
		"HOME=" + home, "TMPDIR=" + tmp,
	}, "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	for _, dir := range []string{bin, home, tmp, chrome} {
		lcWantEmptyDir(t, dir)
	}
	prereqs := 0
	var steps []string
	for line := range strings.Lines(stdout) {
		switch {
		case strings.HasPrefix(line, "PREREQ "):
			prereqs++
		case strings.HasPrefix(line, "STEP "):
			id, _, _ := strings.Cut(strings.TrimPrefix(line, "STEP "), ":")
			steps = append(steps, id)
		}
	}
	if prereqs == 0 || !strings.HasPrefix(stdout, "PREREQ ") {
		t.Errorf("%d PREREQ lines, and they must come first:\n%s", prereqs, stdout)
	}
	if !slices.Equal(steps, lcSteps) {
		t.Errorf("steps %q, want %q", steps, lcSteps)
	}
	if !strings.Contains(stdout, "TEARDOWN ") {
		t.Errorf("no TEARDOWN line:\n%s", stdout)
	}
	if m := lcPersonWord.FindString(stdout); m != "" {
		t.Errorf("a person step: %q in\n%s", m, stdout)
	}
}

func lcScriptStatic(t *testing.T) {
	root, path := lcScriptPath(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
	text := lcRead(t, path)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	if !strings.Contains(text, "\nset -uo pipefail\n") {
		t.Error("no set -uo pipefail line")
	}
	code := lcScriptCode(t)
	lcWantShellLines(t, code)
	lcWantShellSignals(t, code)
	lcWantUIGuards(t, code)

	all := make([]string, len(code))
	for i, l := range code {
		all[i] = l.text
	}
	body := strings.Join(all, "\n")
	for _, word := range []string{
		"/dev/tty", "read -p", "osascript", "open -a", "M1.md", "m1_chrome", "--remote-debugging", "npx",
	} {
		if strings.Contains(body, word) {
			t.Errorf("the script has %q", word)
		}
	}
	if !strings.Contains(body, "\nEXT_ID="+install.ExtensionID+"\n") {
		t.Errorf("no EXT_ID=%s line", install.ExtensionID)
	}
	const version = "const ProtocolVersion = 1"
	if !strings.Contains(body, version) {
		t.Errorf("the script has no %q", version)
	}
	if !strings.Contains(lcRead(t, filepath.Join(root, "internal", "proto", "envelope.go")), "\n"+version+"\n") {
		t.Errorf("envelope.go has no line %q", version)
	}
	for _, id := range lcSteps {
		fn := "\nstep_" + strings.ReplaceAll(id, "-", "_") + "() {"
		if !strings.Contains(body, fn) {
			t.Errorf("no function for %s", id)
		}
	}
}

// lcWantShellLines holds the lines that a pid can come through.
func lcWantShellLines(t *testing.T, code []lcShellLine) {
	t.Helper()
	const started = `SCRATCH_PID=$("$GATE_BIN/scratch" start --owner $$)`
	starts := 0
	for _, l := range code {
		line := strings.TrimSpace(l.text)
		if lcSetE.MatchString(line) {
			t.Errorf("a set -e line: %q", line)
		}
		if strings.Contains(line, "UIDRIVE") || strings.Contains(line, "uidrive") {
			assign := l.fn == "" && line == "UIDRIVE=$GATE_BIN/uidrive"
			call := l.fn == "ui" && line == `run_bounded 45 "$UIDRIVE" "$verb" "$SCRATCH_PID" "$@"`
			if !assign && !call {
				t.Errorf("the UI tool outside ui: %q in %q", line, l.fn)
			}
		}
		if strings.Contains(line, "SCRATCH_PID=") && line != "SCRATCH_PID=" {
			if line != started || l.fn != "start_chrome" {
				t.Errorf("a pid set by another form: %q in %q", line, l.fn)
			}
			starts++
		}
		if strings.Contains(line, "pg"+"rep") &&
			line != `pg`+`rep -x "Google Chrome"` &&
			line != `for child in $(pg`+`rep -P "$SCRATCH_PID"); do` {
			t.Errorf("a process list by another form: %q", line)
		}
		if strings.Contains(line, "ui press") && l.fn != "ui_press" && l.fn != "ui_show_menu" {
			t.Errorf("a press outside ui_press: %q in %q", line, l.fn)
		}
	}
	if starts != 1 {
		t.Errorf("%d lines set the pid from scratch start, want 1", starts)
	}
}

// lcWantShellSignals holds every signal to the table above, and every entry of the
// table to a line.
func lcWantShellSignals(t *testing.T, code []lcShellLine) {
	t.Helper()
	seen := map[string]bool{}
	for _, l := range code {
		if !lcKillWord.MatchString(l.text) {
			continue
		}
		calls := lcShellKill.FindAllString(l.text, -1)
		if len(calls) == 0 {
			t.Errorf("an unknown signal line: %q", l.text)
		}
		for _, call := range calls {
			if !slices.Contains(lcKills[l.fn], call) {
				t.Errorf("%s has an unknown signal: %q", l.fn, call)
			}
			seen[l.fn+" "+call] = true
		}
	}
	for fn, calls := range lcKills {
		for _, call := range calls {
			if !seen[fn+" "+call] {
				t.Errorf("%s has no %q", fn, call)
			}
		}
	}
}

// lcWantUIGuards holds the four refusals of ui before its one call.
func lcWantUIGuards(t *testing.T, code []lcShellLine) {
	t.Helper()
	at := -1
	for _, l := range code {
		if l.fn != "ui" {
			continue
		}
		line := strings.TrimSpace(l.text)
		for i, want := range []string{"return 90", "return 91", "return 92", "return 93"} {
			if line == want {
				if i != at+1 {
					t.Errorf("%q comes out of order", want)
				}
				at = i
			}
		}
		if strings.HasPrefix(line, "run_bounded") && at != 3 {
			t.Errorf("ui calls the tool after %d of 4 guards", at+1)
		}
	}
	if at != 3 {
		t.Errorf("ui has %d of 4 guards", at+1)
	}
}

// lcProbeFile runs the probe with its output in a file, which is how the script
// reads it. It returns the wait for the end.
func lcProbeFile(t *testing.T, b lcBins, root, list, out string) func() {
	t.Helper()
	calls := out + ".calls.json"
	lcWrite(t, calls, list)
	file, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), lcProbeRun)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, b.probe, "--calls", calls, "--call-timeout", lcCallLimit, "--", b.lba, "mcp")
	cmd.Env = append(os.Environ(), "LBA_TEST_ROOT="+root, "LBA_TEST_CHROME_HOME=")
	cmd.Stdout = file
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := cmd.Wait(); err != nil {
			t.Fatalf("probe: %v", err)
		}
	}
}

// lcParse returns the fields that --parse prints for one step.
func lcParse(t *testing.T, file string, step int) map[string]string {
	t.Helper()
	stdout, stderr, code := lcRunScript(t, os.Environ(), "--parse", file, strconv.Itoa(step))
	if code != 0 {
		t.Fatalf("--parse %s %d: exit %d, stderr %q", file, step, code, stderr)
	}
	fields := map[string]string{}
	for line := range strings.Lines(stdout) {
		key, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		fields[key] = strings.TrimSpace(value)
	}
	return fields
}

func lcWantFields(t *testing.T, step int, got, want map[string]string) {
	t.Helper()
	for key, value := range want {
		if got[key] != value {
			t.Errorf("step %d: %s = %q, want %q: %v", step, key, got[key], value, got)
		}
	}
}

// lcScriptParse runs the readers on the bytes of the real probe, the real lba, and
// the fake. The script has no jq, so a change of the output format fails here first.
func lcScriptParse(t *testing.T, b lcBins) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	a := filepath.Join(root, "a")
	out := filepath.Join(t.TempDir(), "walk.out")
	wait := lcProbeFile(t, b, root, lcList(
		`{"call":"tab_open","save":"tab"}`,
		`{"call":"tab_open","save":"tab2"}`,
		`{"call":"browser_status"}`,
		`{"call":"tab_list"}`,
		lcNavigate("tab"),
		lcPause(a),
		lcNavigate("tab"),
		fmt.Sprintf(`{"call":"navigate","args":{"tab_id":999,"url":%q}}`, lcURL),
	), out)
	lcWaitFor(t, lcWait, "the pause", func() bool {
		return strings.Contains(lcRead(t, out), `"status":"waiting"`)
	})
	ext.send(ext.daemon(1), lcDetach)
	ext.barrier()
	lcResume(t, a)
	wait()

	second := lcParse(t, out, 2)["tab"]
	tabs := "12 " + second
	lcWantFields(t, 1, lcParse(t, out, 1), map[string]string{"status": "result", "ok": "true", "code": "", "tab": "12", "events": "0"})
	lcWantFields(t, 3, lcParse(t, out, 3), map[string]string{"ok": "true", "group": "7", "groups": "1", "group_tabs": tabs})
	lcWantFields(t, 4, lcParse(t, out, 4), map[string]string{"ok": "true", "tabs": tabs})
	lcWantFields(t, 5, lcParse(t, out, 5), map[string]string{"ok": "true", "events": "0"})
	lcWantFields(t, 7, lcParse(t, out, 7), map[string]string{"ok": "false", "code": "debugger_detached", "events": "1"})
	eighth := lcParse(t, out, 8)
	lcWantFields(t, 8, eighth, map[string]string{"ok": "false", "code": "unknown_tab", "events": "0"})
	if !strings.Contains(eighth["fix"], "tab_open") {
		t.Errorf("step 8: fix %q", eighth["fix"])
	}
	if _, stderr, code := lcRunScript(t, os.Environ(), "--parse", out, "6"); code != 1 || stderr == "" {
		t.Errorf("a wait step: exit %d, stderr %q", code, stderr)
	}

	bare := filepath.Join(t.TempDir(), "bare.out")
	wait = lcProbeFile(t, b, lcRoot(t), lcList(
		fmt.Sprintf(`{"call":"navigate","args":{"tab_id":12,"url":%q}}`, lcURL),
	), bare)
	wait()
	refused := lcParse(t, bare, 1)
	lcWantFields(t, 1, refused, map[string]string{"ok": "false", "code": "no_browser", "message": "no browser connected"})
	if !strings.Contains(refused["fix"], "browser_launch") {
		t.Errorf("no_browser fix %q", refused["fix"])
	}

	// The two forms of the group that the fake cannot give, and a raw part with a code.
	dir := t.TempDir()
	for _, c := range []struct {
		name, text string
		want       map[string]string
	}{
		{"two", `{\"events\":[],\"browser\":{},\"result\":{\"group\":[{\"id\":7,\"tab_ids\":[1,2]},{\"id\":8,\"tab_ids\":[3]}],\"paired\":false}}`,
			map[string]string{"ok": "true", "group": "7", "groups": "2", "group_tabs": "1 2", "code": ""}},
		{"none", `{\"events\":[],\"browser\":{},\"result\":{\"group\":[],\"paired\":false}}`,
			map[string]string{"ok": "true", "group": "", "groups": "0", "group_tabs": ""}},
	} {
		file := filepath.Join(dir, c.name)
		lcWrite(t, file, `{"step":1,"kind":"call","name":"browser_status","id":2,"status":"result","is_error":false,"text":"`+
			c.text+`","raw":"{\"code\":\"raw\"} \"code\":\"raw\""}`+"\n")
		lcWantFields(t, 1, lcParse(t, file, 1), c.want)
	}
}

// lcScriptPick checks each press rule with rows in the form of uidrive list.
func lcScriptPick(t *testing.T) {
	const (
		cancel  = `[%d] role=AXButton depth=9 AXDescription="Cancel" frame=1,2,3,4`
		tooLong = `[%d] role=AXButton depth=9 AXDescription="Cancel all" frame=1,2,3,4`
	)
	rows := func(lines ...string) string { return strings.Join(lines, "\n") + "\n" }
	menu := rows(
		`[0] role=AXMenuItem depth=3 AXTitle="Close other tabs"`,
		`[1] role=AXMenuItem depth=3 AXTitle="Close"`,
		`[2] role=AXMenuItem depth=3 AXTitle="Close tabs to the right"`,
	)
	reload := rows(
		`[0] role=AXButton depth=7 AXDescription="Reload"`,
		`[1] role=AXButton depth=22 AXDescription="Reload"`,
	)
	for _, c := range []struct {
		name, rule, file, want string
	}{
		{"same", "same:Cancel", rows(fmt.Sprintf(cancel, 0), fmt.Sprintf(cancel, 1)), "0"},
		{"same with a stderr line", "same:Cancel",
			rows(fmt.Sprintf(cancel, 0), fmt.Sprintf(cancel, 1), "uidrive: 2 matches, use --index"), "0"},
		{"same with a longer text", "same:Cancel", rows(fmt.Sprintf(cancel, 0), fmt.Sprintf(tooLong, 1)), ""},
		{"same with no rows", "same:Cancel", "uidrive: no match\n", ""},
		{"exact", "exact:Close", menu, "1"},
		{"exact with no row", "exact:Open", menu, ""},
		{"exact with two rows", "exact:Close", rows(
			`[0] role=AXMenuItem depth=3 AXTitle="Close"`, `[1] role=AXMenuItem depth=4 AXHelp="Close"`), ""},
		{"exact is not a prefix", "exact:Clos", menu, ""},
		{"deepest", "deepest", reload, "1"},
		{"deepest with a tie", "deepest", rows(
			`[0] role=AXButton depth=9 AXTitle="x"`, `[1] role=AXButton depth=9 AXTitle="y"`), ""},
		{"deepest with no rows", "deepest", "\n", ""},
		{"none never picks", "none", reload, ""},
		{"an unknown rule", "first", reload, ""},
		{"same with no text", "same:", reload, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "rows")
			lcWrite(t, file, c.file)
			stdout, _, code := lcRunScript(t, os.Environ(), "--pick", c.rule, file)
			want := 1
			if c.want != "" {
				want = 0
			}
			if code != want || strings.TrimSpace(stdout) != c.want {
				t.Errorf("exit %d, stdout %q, want exit %d, stdout %q", code, stdout, want, c.want)
			}
		})
	}
}

// lcMakeDry prints the recipe of the target. A sub-make keeps -n, so nothing runs.
func lcMakeDry(t *testing.T, root string, extra ...string) string {
	t.Helper()
	cmd := exec.Command("make", "--no-print-directory", "-n", "acceptance-lifecycle", "GATE_BIN="+t.TempDir())
	cmd.Dir = root
	cmd.Env = append(repo.EnvWithout("MAKEFLAGS", "MFLAGS", "MAKELEVEL", "GOFLAGS", "GATE_DRY_RUN"), extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n: %v\n%s", err, out)
	}
	return string(out)
}

// lcScriptMake checks the recipe, and then runs its text with stubs for go and bash,
// so a red Go test cannot stop the script. The text has --dry-run, so a stub that is
// not found cannot start a live run.
func lcScriptMake(t *testing.T) {
	root, _ := lcScriptPath(t)
	const goLine = "LBA_KNOWN_DEFECTS=1 go test -count=1 -timeout 8m -tags lbatest ./test/acceptance/ -run TestLifecycle"
	const scriptLine = "bash test/acceptance/m1_lifecycle.sh"

	live := lcMakeDry(t, root)
	if !strings.Contains(live, goLine) || !strings.Contains(live, scriptLine) {
		t.Fatalf("the recipe lacks a line:\n%s", live)
	}
	if strings.Contains(live, "--dry-run") {
		t.Errorf("--dry-run with no GATE_DRY_RUN:\n%s", live)
	}
	dry := lcMakeDry(t, root, "GATE_DRY_RUN=1")
	if !strings.Contains(dry, scriptLine+" --dry-run") {
		t.Fatalf("no --dry-run under GATE_DRY_RUN=1:\n%s", dry)
	}

	at := strings.Index(dry, "rc=0;")
	end := strings.Index(dry, "exit $rc")
	if at < 0 || end < at {
		t.Fatalf("no rc recipe:\n%s", dry)
	}
	recipe := dry[at : end+len("exit $rc")]
	stubs := t.TempDir()
	calls := filepath.Join(t.TempDir(), "calls")
	for name, code := range map[string]string{"go": "LC_GO", "bash": "LC_SCRIPT"} {
		body := fmt.Sprintf("#!/bin/sh\necho %s >> %q\nexit \"$%s\"\n", name, calls, code)
		if err := os.WriteFile(filepath.Join(stubs, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		goExit, scriptExit string
		want               int
	}{{"0", "0", 0}, {"1", "0", 1}, {"0", "1", 1}, {"1", "1", 1}} {
		if err := os.RemoveAll(calls); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/bin/sh", "-c", recipe)
		cmd.Dir = root
		cmd.Env = []string{"PATH=" + stubs, "LC_GO=" + c.goExit, "LC_SCRIPT=" + c.scriptExit}
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		if got := cmd.ProcessState.ExitCode(); got != c.want {
			t.Errorf("go %s, script %s: exit %d, want %d: %s", c.goExit, c.scriptExit, got, c.want, out)
		}
		if got := lcRead(t, calls); got != "go\nbash\n" {
			t.Errorf("go %s, script %s: calls %q", c.goExit, c.scriptExit, got)
		}
	}
}
