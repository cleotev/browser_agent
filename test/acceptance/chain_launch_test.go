//go:build lbatest

// Package acceptance holds the chain tests of the milestones. They run real
// processes and start no Chrome.
package acceptance

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakechrome"
	"github.com/cleotev/browser_agent/test/fakeext"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests prove claim CC2: one browser_launch gives one normal Chrome and one
// confirmed pairing record. The chain is the real lba mcp, the probe, a fake Chrome,
// the fakeext program, and the real lba host. The lba here has the tag, so an exec
// of Chrome can only reach the fake under the test root. Each bind waits the real
// 15 seconds of the launch window, so the subtests run in parallel.

const (
	launchChainLimit  = 60 * time.Second     // The limit of one probe run, or one wait.
	launchChainGap    = 5 * time.Millisecond // Between two polls.
	launchChainCall   = `{"call":"browser_launch","timeout":"40s"}`
	launchChainStatus = `{"call":"browser_status"}`
	launchChainState  = `{"profile":{"last_used":"Default","info_cache":{"Default":{"name":"Home"},"Profile 1":{"name":"Work"}}}}`
)

// launchChainTools holds the paths that a chain needs. They are absolute, because the
// fake extension and the host run in the home folder.
type launchChainTools struct{ lba, probe, fakeext, results string }

// launchChainBuild builds the programs. This is the one build of the tagged lba,
// because an untagged lba would exec the real Chrome.
func launchChainBuild(t *testing.T) launchChainTools {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	build := func(pkg string, tags ...string) string {
		bin, err := repo.Build(dir, pkg, tags...)
		if err != nil {
			t.Fatal(err)
		}
		return bin
	}
	return launchChainTools{
		lba:     build("./cmd/lba", "lbatest"),
		probe:   build("./test/probe"),
		fakeext: build("./test/fakeext/cmd/fakeext"),
		results: filepath.Join(root, "schema", "fixtures", "valid", "results"),
	}
}

// launchChainRoot makes a short test root with two profiles. Default is last_used,
// so a run with Profile 1 proves the flag. Its cleanup waits for the process group
// of each fake run, which holds the fake and its host. Call fakechrome.Write after
// this, so that the stop of the fake comes first.
func launchChainRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "lba")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	cc2Write(t, filepath.Join(root, "chrome", "Local State"), launchChainState, 0o600)
	t.Cleanup(func() {
		for _, run := range fakechrome.Runs(t, filepath.Dir(launchChainChrome(root))) {
			launchChainPoll(t, "the end of the fake and its host", func() bool {
				return errors.Is(syscall.Kill(-run.PID, 0), syscall.ESRCH)
			})
		}
	})
	return root
}

// launchChainChrome returns the path of the fake under root.
func launchChainChrome(root string) string { return filepath.Join(root, "bin", "chrome") }

// launchChainEnv is the environment of a chain. An outer gate run must not leak in.
func launchChainEnv(root string) []string {
	env := repo.EnvWithout("LBA_HOME", "LBA_TEST_ROOT", "LBA_TEST_CHROME_HOME")
	return append(env, "LBA_TEST_ROOT="+root, "LBA_TEST_CHROME_HOME=")
}

// launchChainPoll polls ok until launchChainLimit.
func launchChainPoll(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(launchChainLimit); !ok(); time.Sleep(launchChainGap) {
		if time.Now().After(end) {
			t.Fatalf("no %s within %v", what, launchChainLimit)
		}
	}
}

// launchChainScript writes the script of one browser. An answer makes the user
// answer each bind prompt at once.
func launchChainScript(t *testing.T, root, id, answer string) string {
	t.Helper()
	script := fakeext.Script{BrowserID: id}
	if answer != "" {
		event := fmt.Sprintf(`{"name":%q,"browser_id":"$browser_id","answer":%q}`, proto.EventBindResult, answer)
		script.Controls = map[string][]fakeext.Reply{proto.ControlBindPrompt: {{Events: []json.RawMessage{json.RawMessage(event)}}}}
	}
	return launchChainSaveScript(t, root, id, script)
}

// launchChainSaveScript writes script under root, and returns its path.
func launchChainSaveScript(t *testing.T, root, id string, script fakeext.Script) string {
	t.Helper()
	data, err := json.Marshal(script)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, id+".json")
	cc2Write(t, path, string(data), 0o600)
	return path
}

// launchChainTail makes the fake Chrome become the fake extension. "$0" in the argv
// lets the cleanup of fakechrome find the process, which outlives the probe.
func (c launchChainTools) launchChainTail(script string) fakechrome.Tail {
	quoted := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	return fakechrome.Tail(fmt.Sprintf(`exec %s --script %s --results %s --record "$0.jsonl" -- %s %s`,
		quoted(c.fakeext), quoted(script), quoted(c.results), quoted(c.lba), fakeext.DefaultOrigin))
}

// launchChainBrowser starts a browser that is open before the call, and returns its
// record file. Call fakechrome.Write first, because the file goes in its folder.
func (c launchChainTools) launchChainBrowser(t *testing.T, root, id, answer string) string {
	t.Helper()
	record := filepath.Join(filepath.Dir(launchChainChrome(root)), id+".jsonl")
	c.launchChainServe(t, root, launchChainScript(t, root, id, answer), record)
	return record
}

// launchChainServe starts the fake extension on a real host. Its cleanup ends both.
func (c launchChainTools) launchChainServe(t *testing.T, root, script, record string) {
	t.Helper()
	cmd := exec.Command(c.fakeext, "--script", script, "--results", c.results,
		"--record", record, "--", c.lba, fakeext.DefaultOrigin)
	cmd.Env = launchChainEnv(root)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Errorf("stop pid %d: %v", cmd.Process.Pid, err)
		}
		if err := cmd.Wait(); err != nil {
			t.Errorf("fakeext end: %v, stderr %q", err, stderr.String())
		}
	})
}

// launchChainLine is one line of a record file.
type launchChainLine struct {
	Time  time.Time
	Frame proto.Envelope
}

// launchChainLines returns the lines of a record file. A missing file has none.
func launchChainLines(t *testing.T, path string) []launchChainLine {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var lines []launchChainLine
	for line := range bytes.Lines(data) {
		var r struct {
			Time    time.Time       `json:"time"`
			Message json.RawMessage `json:"message"`
		}
		if err := json.Unmarshal(line, &r); err != nil {
			t.Fatalf("%s: %q: %v", path, line, err)
		}
		env, err := proto.Decode(r.Message)
		if err != nil {
			t.Fatalf("%s: %q: %v", path, line, err)
		}
		lines = append(lines, launchChainLine{r.Time, env})
	}
	return lines
}

// launchChainFrames returns the frames of a record file. A missing file has none.
func launchChainFrames(t *testing.T, path string) []proto.Envelope {
	t.Helper()
	var frames []proto.Envelope
	for _, line := range launchChainLines(t, path) {
		frames = append(frames, line.Frame)
	}
	return frames
}

// launchChainWaitFile returns a probe step that waits for a file.
func launchChainWaitFile(path string) string { return fmt.Sprintf(`{"wait_file":%q}`, path) }

// launchChainWaitLinked returns when a browser has its first browser_status from the
// daemon. The daemon sends it at the link, so the call that comes next sees the
// browser, and the settle window of the call has no race.
func launchChainWaitLinked(t *testing.T, record string) {
	t.Helper()
	launchChainPoll(t, "browser_status in "+record, func() bool {
		return slices.ContainsFunc(launchChainFrames(t, record), func(e proto.Envelope) bool {
			return e.Tool == "browser_status"
		})
	})
}

// launchChainRun is one probe process.
type launchChainRun struct {
	t      *testing.T
	stdout bytes.Buffer // Read after done.
	stderr bytes.Buffer // Read after done.
	err    error        // Read after done.
	done   chan struct{}
}

// launchChainProbe starts the probe on lba mcp, with flags for lba. Only a kill at
// the limit or at the cleanup stops it early.
func (c launchChainTools) launchChainProbe(t *testing.T, root string, list []string, flags ...string) *launchChainRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), launchChainLimit)
	args := slices.Concat([]string{"--call-timeout", "45s", "--", c.lba, "mcp"}, flags)
	cmd := exec.CommandContext(ctx, c.probe, args...)
	cmd.Env = launchChainEnv(root)
	cmd.Stdin = strings.NewReader("[" + strings.Join(list, ",") + "]")
	r := &launchChainRun{t: t, done: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = &r.stdout, &r.stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	go func() {
		defer close(r.done)
		r.err = cmd.Wait()
	}()
	t.Cleanup(func() {
		cancel()
		<-r.done
	})
	return r
}

// launchChainLinked starts the probe, waits for the browsers of records, and only
// then lets the calls go.
func (c launchChainTools) launchChainLinked(t *testing.T, root string, records, calls []string, flags ...string) *launchChainRun {
	t.Helper()
	file := filepath.Join(root, "resume")
	list := append([]string{launchChainWaitFile(file)}, calls...)
	r := c.launchChainProbe(t, root, list, flags...)
	for _, record := range records {
		launchChainWaitLinked(t, record)
	}
	cc2Write(t, file, "", 0o600)
	return r
}

// blocks waits for the probe to end, checks a clean end, and returns the block of
// each call in order.
func (r *launchChainRun) blocks() []map[string]any {
	r.t.Helper()
	<-r.done
	if r.err != nil || r.stderr.Len() != 0 {
		r.t.Fatalf("probe: %v\nstderr %q\nstdout %s", r.err, r.stderr.String(), r.stdout.String())
	}
	var blocks []map[string]any
	for raw := range bytes.Lines(r.stdout.Bytes()) {
		var line struct {
			Kind     string  `json:"kind"`
			Text     *string `json:"text"`
			Missing  int     `json:"missing"`
			ExitCode int     `json:"exit_code"`
			Signal   string  `json:"signal"`
		}
		if err := json.Unmarshal(raw, &line); err != nil {
			r.t.Fatalf("probe line %q: %v", raw, err)
		}
		switch line.Kind {
		case "end":
			if line.Missing != 0 || line.ExitCode != 0 || line.Signal != "" {
				r.t.Fatalf("end line %s", raw)
			}
		case "call":
			if line.Text == nil {
				r.t.Fatalf("call with no block: %s", raw)
			}
			var block map[string]any
			if err := json.Unmarshal([]byte(*line.Text), &block); err != nil {
				r.t.Fatalf("block %q: %v", *line.Text, err)
			}
			blocks = append(blocks, block)
		}
	}
	return blocks
}

// launchChainFacts is the evidence of one chain run.
type launchChainFacts struct {
	Runs    []fakechrome.Run
	Blocks  []map[string]any // One for each call.
	Prompts []string         // Each bind_prompt that a browser got: "<browser_id> <directory>".
	Pairing []byte           // The pairing file. Nil means no file.
	Mode    fs.FileMode
}

// launchChainStep is the wanted block of one call.
type launchChainStep struct {
	Code    proto.ErrorCode   // Empty wants a result.
	Source  proto.ErrorSource // Of a refusal.
	Profile string            // Of a result.
	Started *bool             // Of a result. Nil wants no started key.
}

// launchChainWant is the wanted end of one chain run.
type launchChainWant struct {
	Args    []string // Of the one run. Nil wants no run.
	Steps   []launchChainStep
	Prompts []string
	Records []pairing.Record // Sorted by browser_id. Nil wants no file.
	Seed    []byte           // If set, the file must keep these bytes.
}

// launchChainGather reads the evidence under root.
func launchChainGather(t *testing.T, root string, blocks []map[string]any) launchChainFacts {
	t.Helper()
	bin := filepath.Dir(launchChainChrome(root))
	f := launchChainFacts{Runs: fakechrome.Runs(t, bin), Blocks: blocks}
	records, err := filepath.Glob(filepath.Join(bin, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		for _, e := range launchChainFrames(t, record) {
			if e.Name != proto.ControlBindPrompt {
				continue
			}
			var args proto.BindPromptArgs
			if err := json.Unmarshal(e.Args, &args); err != nil {
				t.Fatalf("%s: %v", record, err)
			}
			f.Prompts = append(f.Prompts, args.BrowserID+" "+args.ProfileDirectory)
		}
	}
	path := filepath.Join(root, "state", "pairing.json")
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f
	}
	if err != nil {
		t.Fatal(err)
	}
	f.Mode = info.Mode().Perm()
	if f.Pairing, err = os.ReadFile(path); err != nil {
		t.Fatal(err)
	}
	return f
}

// brokenReasons returns what in the facts does not fit want. The chain tests and the
// tests of the checks share it.
func (f launchChainFacts) brokenReasons(want launchChainWant) []string {
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	runs := 0
	if want.Args != nil {
		runs = 1
	}
	if len(f.Runs) != runs {
		add("%d Chrome runs, want %d", len(f.Runs), runs)
	} else if runs == 1 && !slices.Equal(f.Runs[0].Args, want.Args) {
		add("Chrome args %q, want %q", f.Runs[0].Args, want.Args)
	}
	if len(f.Blocks) != len(want.Steps) {
		add("%d blocks, want %d", len(f.Blocks), len(want.Steps))
	} else {
		for i, step := range want.Steps {
			bad = append(bad, step.brokenReasons(i+1, f.Blocks[i])...)
		}
	}
	if !slices.Equal(f.Prompts, want.Prompts) {
		add("prompts %q, want %q", f.Prompts, want.Prompts)
	}
	return append(bad, f.brokenPairing(want)...)
}

// brokenReasons returns what in block n does not fit the step.
func (s launchChainStep) brokenReasons(n int, block map[string]any) []string {
	var bad []string
	add := func(format string, args ...any) {
		bad = append(bad, fmt.Sprintf("step %d: ", n)+fmt.Sprintf(format, args...))
	}
	if code, _ := block["code"].(string); code != string(s.Code) {
		add("code %q, want %q", code, s.Code)
		return bad
	}
	if s.Code != "" {
		if block["source"] != string(s.Source) {
			add("source %v, want %s", block["source"], s.Source)
		}
		return bad
	}
	browser, _ := block["browser"].(map[string]any)
	result, _ := block["result"].(map[string]any)
	if browser["profile"] != s.Profile {
		add("profile %v, want %s", browser["profile"], s.Profile)
	}
	if result["paired"] != true {
		add("paired %v, want true", result["paired"])
	}
	started, has := result["started"]
	switch {
	case s.Started == nil && has:
		add("started %v, want no key", started)
	case s.Started != nil && started != *s.Started:
		add("started %v, want %v", started, *s.Started)
	}
	return bad
}

// brokenPairing returns what in the pairing file does not fit want.
func (f launchChainFacts) brokenPairing(want launchChainWant) []string {
	switch {
	case f.Pairing == nil && want.Records == nil:
		return nil
	case f.Pairing == nil:
		return []string{"no pairing file"}
	case want.Records == nil:
		return []string{"a pairing file with no confirm"}
	}
	var bad []string
	if f.Mode != 0o600 {
		bad = append(bad, fmt.Sprintf("pairing mode %04o, want 0600", f.Mode))
	}
	var got []pairing.Record
	if err := json.Unmarshal(f.Pairing, &got); err != nil {
		return append(bad, fmt.Sprintf("pairing file: %v", err))
	}
	slices.SortFunc(got, func(a, b pairing.Record) int { return cmp.Compare(a.BrowserID, b.BrowserID) })
	if !slices.Equal(got, want.Records) {
		bad = append(bad, fmt.Sprintf("records %+v, want %+v", got, want.Records))
	}
	if want.Seed != nil && !bytes.Equal(f.Pairing, want.Seed) {
		bad = append(bad, "the pairing file changed")
	}
	return bad
}

// launchChainWantFacts fails the test on each broken fact.
func launchChainWantFacts(t *testing.T, f launchChainFacts, want launchChainWant) {
	t.Helper()
	for _, reason := range f.brokenReasons(want) {
		t.Error(reason)
	}
}

// launchChainSeed writes a pairing file, and returns its bytes.
func launchChainSeed(t *testing.T, root string, records ...pairing.Record) []byte {
	t.Helper()
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	cc2Write(t, filepath.Join(root, "state", "pairing.json"), string(data), 0o600)
	return data
}

// TestChainLaunch runs the chain with no Chrome, at real timings.
func TestChainLaunch(t *testing.T) {
	t.Parallel()
	c := launchChainBuild(t)
	t.Run("confirm", func(t *testing.T) { cc2Confirm(t, c) })
	t.Run("decline", func(t *testing.T) { cc2Decline(t, c) })
	t.Run("exit1_open", func(t *testing.T) { cc2ExitOpen(t, c) })
	t.Run("exit1_closed", func(t *testing.T) { cc2ExitClosed(t, c) })
	t.Run("two_connected", func(t *testing.T) {
		t.Parallel()
		t.Run("unpaired", func(t *testing.T) { cc2TwoConnected(t, c, false) })
		t.Run("paired", func(t *testing.T) { cc2TwoConnected(t, c, true) })
	})
}

// cc2Confirm is the normal start: the fake runs on and links, and the user confirms.
// The second launch finds the browser and starts nothing.
func cc2Confirm(t *testing.T, c launchChainTools) {
	t.Parallel()
	root := launchChainRoot(t)
	script := launchChainScript(t, root, "b-confirm", proto.AnswerConfirmed)
	chrome := launchChainChrome(root)
	fakechrome.Write(t, chrome, c.launchChainTail(script))
	calls := []string{launchChainCall, launchChainStatus, launchChainCall}
	blocks := c.launchChainProbe(t, root, calls, "--profile", "Profile 1").blocks()

	f := launchChainGather(t, root, blocks)
	launchChainWantFacts(t, f, cc2ConfirmWant("b-confirm"))
	if len(f.Runs) != 1 {
		return
	}
	// The cleanup of fakechrome finds a process only by this line.
	out, err := exec.Command("/bin/ps", "-ww", "-o", "command=", "-p", strconv.Itoa(f.Runs[0].PID)).Output()
	if err != nil || !strings.Contains(string(out), chrome) {
		t.Errorf("ps line %q, err %v, want %s in it", out, err, chrome)
	}
}

// cc2Decline has the user decline. The repeat call does not ask or start again.
func cc2Decline(t *testing.T, c launchChainTools) {
	t.Parallel()
	root := launchChainRoot(t)
	script := launchChainScript(t, root, "b-decline", proto.AnswerDeclined)
	fakechrome.Write(t, launchChainChrome(root), c.launchChainTail(script))
	blocks := c.launchChainProbe(t, root, []string{launchChainCall, launchChainCall}).blocks()

	launchChainWantFacts(t, launchChainGather(t, root, blocks), cc2DeclineWant("b-decline"))
}

// cc2ConfirmWant is what cc2Confirm must show. The negative tests use it too, so they
// prove the check that the chain test runs.
func cc2ConfirmWant(id string) launchChainWant {
	return launchChainWant{
		Args: []string{"--profile-directory=Profile 1"},
		Steps: []launchChainStep{
			{Profile: "Profile 1", Started: new(true)},
			{Profile: "Profile 1"},
			{Profile: "Profile 1", Started: new(false)},
		},
		Prompts: []string{id + " Profile 1"},
		Records: []pairing.Record{{BrowserID: id, Label: "Work", ProfileDirectory: "Profile 1"}},
	}
}

// cc2DeclineWant is what cc2Decline must show.
func cc2DeclineWant(id string) launchChainWant {
	refused := launchChainStep{Code: proto.CodeBindDeclined, Source: proto.SourceUser}
	return launchChainWant{
		Args:    []string{"--profile-directory=Default"},
		Steps:   []launchChainStep{refused, refused},
		Prompts: []string{id + " Default"},
	}
}

// cc2ExitOpen is a hand-off to a Chrome that has the profile open: the new process
// exits with 1 and no hello comes. The call offers the old browser after the window.
func cc2ExitOpen(t *testing.T, c launchChainTools) {
	t.Parallel()
	root := launchChainRoot(t)
	fakechrome.Write(t, launchChainChrome(root), fakechrome.Exit(1))
	record := c.launchChainBrowser(t, root, "b-open", proto.AnswerConfirmed)
	blocks := c.launchChainLinked(t, root, []string{record}, []string{launchChainCall}).blocks()

	launchChainWantFacts(t, launchChainGather(t, root, blocks), launchChainWant{
		Args:    []string{"--profile-directory=Default"},
		Steps:   []launchChainStep{{Profile: "Default", Started: new(false)}},
		Prompts: []string{"b-open Default"},
		Records: []pairing.Record{{BrowserID: "b-open", Label: "Home", ProfileDirectory: "Default"}},
	})
}

// cc2ExitClosed is a hand-off to a Chrome that has only another profile open: the
// new process exits, and then a new browser says hello. Browser b starts only after
// the pid of the fake is gone, which forces that order.
func cc2ExitClosed(t *testing.T, c launchChainTools) {
	t.Parallel()
	root := launchChainRoot(t)
	paired := pairing.Record{BrowserID: "b-a", Label: "Home", ProfileDirectory: "Default"}
	launchChainSeed(t, root, paired)
	chrome := launchChainChrome(root)
	fakechrome.Write(t, chrome, fakechrome.Exit(1))
	record := c.launchChainBrowser(t, root, "b-a", "")
	r := c.launchChainLinked(t, root, []string{record}, []string{launchChainCall}, "--profile", "Profile 1")
	runs := fakechrome.WaitRuns(t, filepath.Dir(chrome), 1, launchChainLimit)
	launchChainPoll(t, "exit of the fake", func() bool {
		return errors.Is(syscall.Kill(runs[0].PID, 0), syscall.ESRCH)
	})
	c.launchChainBrowser(t, root, "b-b", proto.AnswerConfirmed)
	blocks := r.blocks()

	launchChainWantFacts(t, launchChainGather(t, root, blocks), launchChainWant{
		Args:    []string{"--profile-directory=Profile 1"},
		Steps:   []launchChainStep{{Profile: "Profile 1", Started: new(false)}},
		Prompts: []string{"b-b Profile 1"},
		Records: []pairing.Record{paired, {BrowserID: "b-b", Label: "Work", ProfileDirectory: "Profile 1"}},
	})
}

// cc2TwoConnected has two browsers and no choice. The call must not pick one, and
// must not start Chrome.
func cc2TwoConnected(t *testing.T, c launchChainTools, paired bool) {
	t.Parallel()
	root := launchChainRoot(t)
	want := launchChainWant{}
	if paired {
		want.Records = []pairing.Record{
			{BrowserID: "b-a", Label: "Home", ProfileDirectory: "Default"},
			{BrowserID: "b-b", Label: "Work", ProfileDirectory: "Profile 1"},
		}
		want.Seed = launchChainSeed(t, root, want.Records...)
	}
	fakechrome.Write(t, launchChainChrome(root), fakechrome.Hold)
	records := []string{
		c.launchChainBrowser(t, root, "b-a", ""),
		c.launchChainBrowser(t, root, "b-b", ""),
	}
	blocks := c.launchChainLinked(t, root, records, []string{launchChainCall, launchChainStatus}).blocks()

	refused := launchChainStep{Code: proto.CodeAmbiguousBrowser, Source: proto.SourceBuiltin}
	want.Steps = []launchChainStep{refused, refused}
	launchChainWantFacts(t, launchChainGather(t, root, blocks), want)
}

// cc2Result returns the block of a good launch. A nil started leaves the key out.
func cc2Result(profile string, started *bool) map[string]any {
	result := map[string]any{"paired": true}
	if started != nil {
		result["started"] = *started
	}
	return map[string]any{"browser": map[string]any{"profile": profile}, "result": result}
}

// cc2Refusal returns the block of a refusal.
func cc2Refusal(code proto.ErrorCode, source proto.ErrorSource) map[string]any {
	return map[string]any{"code": string(code), "source": string(source)}
}

// cc2Confirmed returns the good evidence of a confirm, and what it must fit.
func cc2Confirmed() (launchChainFacts, launchChainWant) {
	f := launchChainFacts{
		Runs: []fakechrome.Run{{PID: 7, Args: []string{"--profile-directory=Profile 1"}}},
		Blocks: []map[string]any{
			cc2Result("Profile 1", new(true)), cc2Result("Profile 1", nil), cc2Result("Profile 1", new(false)),
		},
		Prompts: []string{"b Profile 1"},
		Pairing: []byte(`[{"browser_id":"b","label":"Work","profile_directory":"Profile 1"}]`),
		Mode:    0o600,
	}
	return f, cc2ConfirmWant("b")
}

// cc2Declined returns the good evidence of a decline, and what it must fit.
func cc2Declined() (launchChainFacts, launchChainWant) {
	block := cc2Refusal(proto.CodeBindDeclined, proto.SourceUser)
	return launchChainFacts{
		Runs:    []fakechrome.Run{{PID: 7, Args: []string{"--profile-directory=Default"}}},
		Blocks:  []map[string]any{block, block},
		Prompts: []string{"b Default"},
	}, cc2DeclineWant("b")
}

// cc2Handoff returns the good evidence of an exit with 1, and what it must fit.
func cc2Handoff() (launchChainFacts, launchChainWant) {
	f, want := cc2Confirmed()
	f.Blocks = []map[string]any{cc2Result("Profile 1", new(false))}
	want.Steps = []launchChainStep{{Profile: "Profile 1", Started: new(false)}}
	return f, want
}

// TestChainLaunchChecksCatchBroken shows that each check of the chain tests can fail.
func TestChainLaunchChecksCatchBroken(t *testing.T) {
	type base = func() (launchChainFacts, launchChainWant)
	for _, good := range []base{cc2Confirmed, cc2Declined, cc2Handoff} {
		f, want := good()
		if reasons := f.brokenReasons(want); len(reasons) != 0 {
			t.Errorf("good facts: %q", reasons)
		}
	}
	for _, tt := range []struct {
		name   string
		good   base
		change func(f *launchChainFacts)
		reason string
	}{
		{"extra arg", cc2Confirmed, func(f *launchChainFacts) {
			f.Runs[0].Args = append(f.Runs[0].Args, "--headless")
		}, "Chrome args"},
		{"zero runs", cc2Confirmed, func(f *launchChainFacts) { f.Runs = nil }, "0 Chrome runs"},
		{"two runs", cc2Confirmed, func(f *launchChainFacts) {
			f.Runs = append(f.Runs, f.Runs[0])
		}, "2 Chrome runs"},
		{"started with no browser", cc2Confirmed, func(f *launchChainFacts) {
			f.Blocks[1] = cc2Refusal(proto.CodeNoBrowser, proto.SourceBuiltin)
		}, `step 2: code "no_browser"`},
		{"second call started", cc2Confirmed, func(f *launchChainFacts) {
			f.Blocks[2] = cc2Result("Profile 1", new(true))
		}, "step 3: started true"},
		{"first call not started", cc2Confirmed, func(f *launchChainFacts) {
			f.Blocks[0] = cc2Result("Profile 1", new(false))
		}, "step 1: started false"},
		{"no started key", cc2Confirmed, func(f *launchChainFacts) {
			f.Blocks[0] = cc2Result("Profile 1", nil)
		}, "step 1: started <nil>"},
		{"wrong profile", cc2Confirmed, func(f *launchChainFacts) {
			f.Blocks[1] = cc2Result("Default", nil)
		}, "step 2: profile Default"},
		{"not paired", cc2Confirmed, func(f *launchChainFacts) {
			f.Blocks[1]["result"] = map[string]any{"paired": false}
		}, "step 2: paired false"},
		{"record with no confirm", cc2Declined, func(f *launchChainFacts) {
			f.Pairing, f.Mode = []byte(`[]`), 0o600
		}, "a pairing file with no confirm"},
		{"confirm with no record", cc2Confirmed, func(f *launchChainFacts) { f.Pairing = nil }, "no pairing file"},
		{"mode 0644", cc2Confirmed, func(f *launchChainFacts) { f.Mode = 0o644 }, "pairing mode 0644"},
		{"launch_failed on exit 1", cc2Handoff, func(f *launchChainFacts) {
			f.Blocks[0] = cc2Refusal(proto.CodeLaunchFailed, proto.SourceBuiltin)
		}, `step 1: code "launch_failed"`},
		{"source not user", cc2Declined, func(f *launchChainFacts) {
			f.Blocks[0] = cc2Refusal(proto.CodeBindDeclined, proto.SourceBuiltin)
		}, "step 1: source builtin"},
		{"second prompt after a decline", cc2Declined, func(f *launchChainFacts) {
			f.Prompts = append(f.Prompts, "b Default")
		}, "prompts"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, want := tt.good()
			tt.change(&f)
			if reasons := f.brokenReasons(want); len(reasons) != 1 || !strings.Contains(reasons[0], tt.reason) {
				t.Errorf("reasons %q, want one with %q", reasons, tt.reason)
			}
		})
	}
	t.Run("changed seed", func(t *testing.T) {
		f, want := cc2Confirmed()
		want.Seed = []byte(`[]`)
		if reasons := f.brokenReasons(want); !slices.Contains(reasons, "the pairing file changed") {
			t.Errorf("reasons %q", reasons)
		}
	})
	t.Run("real extra argument", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "chrome")
		fakechrome.Write(t, path, fakechrome.Exit(0))
		if out, err := exec.Command(path, "--profile-directory=Profile 1", "--enable-automation").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		f, want := cc2Confirmed()
		f.Runs = fakechrome.Runs(t, filepath.Dir(path))
		reasons := f.brokenReasons(want)
		if len(reasons) != 1 || !strings.Contains(reasons[0], "--enable-automation") {
			t.Errorf("reasons %q, want one that names the flag", reasons)
		}
	})
}
