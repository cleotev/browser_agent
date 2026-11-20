//go:build lbatest

package acceptance

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests run m2/cc3.sh with no Chrome: its syntax and rules, its dry forms, and its
// real path on testdata/m1stub.sh with the real cc3verdict. Gate step G1 is the first
// real run.

const cc3Script = "m2/cc3.sh"

// cc3Samples is the folder of the samples of the CC3 verdict. The stub server listens on
// port 43210, the port of the samples, so a stub run writes their calls.json, with its
// own output folder for /gate/out.
var cc3Samples = filepath.Join("m2", "testdata", "cc3")

// cc3Copy writes a copy of cc3.sh beside a frame copy, as chainCopy. The copy polls for
// the opener report fast and few times, because a stub takes no time.
func cc3Copy(t *testing.T, pairs ...string) string {
	t.Helper()
	return chainCopy(t, cc3Script, append([]string{"CC3_POLL=0.25", "CC3_POLL=0.01", "CC3_TRIES=40", "CC3_TRIES=3"}, pairs...)...)
}

func TestCC3ScriptSyntax(t *testing.T) {
	if out, err := exec.Command("/bin/bash", "-n", cc3Script).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := chainCopy(t, cc3Script, "cc3_steps() {", "cc3_steps() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// TestCC3ScriptRule pins what a run cannot show. The frame owns the pid, uidrive, and
// each path of the scratch Chrome, so the script reaches the windows only through the
// helpers of the frame (cc1_shot and cc1_dump, which call cc2_ui). Its own functions
// start with cc3, and only m1_row and m1_at_exit, the two hooks of the frame, replace a
// function of the frame. No reader of the probe output uses jq -R (issue 61).
func TestCC3ScriptRule(t *testing.T) {
	info, err := os.Stat(cc3Script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
	text := cc2Read(t, cc3Script)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"\nset -eu\n",
		"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/../m1_chrome.sh\"\n",
		"\nM1_SECTIONS=cc3\n", "\nM1_SOFT=1 ", "\nM1_NOTE_MAX=800\n",
		"\nCC3_CLIENT=" + m2.CC3Client + " ",
		"\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || cc3_main \"$@\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	rawJQ := regexp.MustCompile(`jq\b[^|]*\s(-[a-zA-Z]*R\b|--raw-input\b)`)
	verdicts := 0
	for _, l := range lcShellCode(t, cc3Script) {
		for _, word := range []string{
			"cc2_ui", `/uidrive"`, "CC2_PID=", "scratch pid", "pg" + "rep", "/bin/ps", "osascript", "open -a", ".app/", "MacOS/",
			"CC2_CHROME", "LBA_TEST_CHROME_HOME", "Application Support", "m1_scratch_file",
			"--remote-debugging", "--enable-automation", "--load-extension", "--headless", "--user-data-dir",
			"<<", "mapfile", "readarray", "declare -A",
		} {
			if strings.Contains(l.text, word) {
				t.Errorf("%q in %s: %q", word, l.fn, l.text)
			}
		}
		if lcKillWord.MatchString(l.text) {
			t.Errorf("a signal in %s: %q", l.fn, l.text)
		}
		if rawJQ.MatchString(l.text) {
			t.Errorf("jq -R in %s: %q", l.fn, l.text)
		}
		if strings.Contains(l.text, `$("$M1_BIN/cc3verdict" `) {
			verdicts++
		}
	}
	if verdicts != 1 {
		t.Errorf("%d calls of cc3verdict, want 1", verdicts)
	}
	for _, m := range regexp.MustCompile(`(?m)^([a-z0-9_]+)\(\) \{`).FindAllStringSubmatch(text, -1) {
		if name := m[1]; !strings.HasPrefix(name, "cc3_") && name != "m1_row" && name != "m1_at_exit" {
			t.Errorf("function %s, want the cc3_ prefix or a hook of the frame", name)
		}
	}
}

// cc3SampleList returns the list of the samples as a run writes it, with the output
// folder out in place of /gate/out.
func cc3SampleList(t *testing.T, out string) string {
	t.Helper()
	return strings.ReplaceAll(cc2Read(t, filepath.Join(cc3Samples, "pass", m2.CC3CallsFile)), "/gate/out", out)
}

// cc3WantDry checks the parts of a dry run that m1WantDryRun does not: the tool line,
// the call list, and no claim line. The calls are those of the samples of the verdict,
// but for the last wait that cc2_probe adds, so the verdict finds each of its steps by
// its save name, and it judges the minimal payload of the type and the clicks there.
// The two steps that the script waits for are the popup click and browser_status. The
// real probe takes the list.
func cc3WantDry(t *testing.T, out string) {
	t.Helper()
	if !strings.Contains(out, "\nPREREQ tool cc3verdict: in M1_BIN, from make gate-run-tools\n") {
		t.Errorf("no PREREQ line for cc3verdict:\n%s", out)
	}
	if lines := claimLines(out, "CC3"); len(lines) != 0 {
		t.Errorf("a dry run printed %q", lines)
	}
	prefix := "\nCALLS " + m2.CC3Client + ": lba mcp --client-name " + m2.CC3Client + ": ["
	at := strings.Index(out, prefix)
	if at < 0 {
		t.Fatalf("no CALLS line for lba mcp --client-name %s:\n%s", m2.CC3Client, out)
	}
	line := out[at+len(prefix)-1:]
	list := strings.NewReplacer("<port>", "43210", "<out>", "/gate/out").Replace(line[:strings.Index(line, "\n")])
	last := `,{"wait_file":"/gate/out/cc3-frames.done","timeout":"180s"}]`
	if want := cc3SampleList(t, "/gate/out"); strings.TrimSuffix(list, "]")+last+"\n" != want {
		t.Errorf("calls with port 43210 and /gate/out\n%s\nwant the calls of the samples, with the last wait of cc2_probe\n%s", list, want)
	}
	calls := cc5Calls(t, out, m2.CC3Client)
	steps := map[string]int{}
	for i, c := range calls {
		if save, _ := c["save"].(string); save != "" {
			steps[save] = i + 1
		}
	}
	cc3WantTextbox(t, calls)
	script := cc2Read(t, cc3Script)
	for save, def := range map[string]string{"popup_click": "CC3_POPUP_STEP", "status": "CC3_LAST_STEP"} {
		if !strings.Contains(script, "\n"+def+"="+strconv.Itoa(steps[save])+" ") {
			t.Errorf("%s is not step %d, the step of %s in the list", def, steps[save], save)
		}
	}
	lists := t.TempDir()
	cc2Write(t, filepath.Join(lists, "calls.json"), cc3SampleList(t, lists), 0o600)
	m1WantListsRun(t, lists, 1)
}

// cc3WantTextbox walks the ref of the type through the find of the pass sample, which
// has the matches of G1 on Chrome 158.0.8127.36 (#201): the StaticText of the label
// first, then the textbox. The type must take the textbox, not the label text.
func cc3WantTextbox(t *testing.T, calls []map[string]any) {
	t.Helper()
	stepOf := func(save string) int {
		return slices.IndexFunc(calls, func(c map[string]any) bool { return c["save"] == save }) + 1
	}
	step := stepOf("frame_type")
	if step == 0 {
		t.Fatal("no step frame_type in the calls")
	}
	args, _ := calls[step-1]["args"].(map[string]any)
	ref, _ := args["ref"].(string)
	path := strings.Split(strings.TrimPrefix(ref, "$"), ".")
	if len(path) < 3 || path[len(path)-1] != "ref" || stepOf(path[0]) == 0 {
		t.Fatalf("the type takes the ref %q, want $<save of a find>...ref", ref)
	}
	var value any = cc3SampleBlock(t, stepOf(path[0]))
	for _, key := range path[1 : len(path)-1] {
		switch v := value.(type) {
		case map[string]any:
			value = v[key]
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(v) {
				t.Fatalf("the ref %q has no index %q in the sample", ref, key)
			}
			value = v[i]
		default:
			t.Fatalf("the ref %q walks past a value at %q in the sample", ref, key)
		}
	}
	if item, _ := value.(map[string]any); item["role"] != "textbox" || item["name"] != "Frame name" {
		t.Errorf("the type takes %q, the item %v of the sample, want the textbox Frame name", ref, value)
	}
}

// cc3SampleBlock returns the text block of a step in the probe output of the pass sample.
func cc3SampleBlock(t *testing.T, step int) map[string]any {
	t.Helper()
	for line := range strings.Lines(cc2Read(t, filepath.Join(cc3Samples, "pass", m2.CC3ProbeFile))) {
		var l struct {
			Step int    `json:"step"`
			Kind string `json:"kind"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatal(err)
		}
		if l.Step != step || l.Kind != "call" {
			continue
		}
		var block map[string]any
		if err := json.Unmarshal([]byte(l.Text), &block); err != nil {
			t.Fatalf("step %d of the pass sample: %v", step, err)
		}
		return block
	}
	t.Fatalf("no call line of step %d in the pass sample", step)
	return nil
}

// TestCC3DryRun runs --dry-run with and without M1_BIN, and GATE_DRY_RUN=1 with no
// argument or one empty argument, which m1_main reads as a real run. Each form prints
// the same lines and runs no stub, so it starts no Chrome. Bad usage prints no claim line.
func TestCC3DryRun(t *testing.T) {
	t.Parallel()
	script, dir := chainCopy(t, cc3Script), cc2Stubs(t, nil)
	want := m1WantDryRun(t, "", script, dir, "", []string{"CC3", "END"}).out
	cc3WantDry(t, want)
	if r := m1WantDryRun(t, "", script, dir, dir, []string{"CC3", "END"}); r.out != want {
		t.Errorf("M1_BIN set: output\n%s\nwant\n%s", r.out, want)
	}
	for _, args := range []string{"", "''"} {
		r := m1RunScript(t, "", cc5GateDry(t, script, args), dir, "", dir)
		if r.code != 0 || r.out != want || r.log != nil {
			t.Errorf("GATE_DRY_RUN=1 with args %s: exit %d, log %q, output\n%s\nwant\n%s", args, r.code, r.log, r.out, want)
		}
	}
	r := m1RunScript(t, "", script, dir, "", dir, "--bogus")
	if r.code != 2 || len(claimLines(r.out, "CC3")) != 0 || r.log != nil || !strings.Contains(r.out, "usage: ") {
		t.Errorf("--bogus: exit %d, log %q\n%s", r.code, r.log, r.out)
	}
}

// cc3Stubs returns the stubs of cc2Stubs with a ready browser and the files of one
// sample: the probe output of the list, the lines that the probe adds to the server log,
// and the whole AX tree that uidrive list prints. A verdict path is copied in as
// cc3verdict.
func cc3Stubs(t *testing.T, verdict, sample string) string {
	t.Helper()
	dir := cc2Stubs(t, map[string][]string{"cc1-ready": {cc2Reply(1, cc1Status(t))}})
	for name, file := range map[string]string{"cc3-frames.lines": m2.CC3ProbeFile, "cc3-frames.requests": m2.CC3ServerFile, "ax": m2.CC3WindowsFile} {
		cc2Write(t, filepath.Join(dir, "canned", name), cc2Read(t, filepath.Join(cc3Samples, sample, file)), 0o600)
	}
	if verdict != "" {
		cc2Write(t, filepath.Join(dir, "cc3verdict"), cc2Read(t, verdict), 0o700)
	}
	return dir
}

// TestCC3StubRun runs the real path of the script on the stubs with the real cc3verdict:
// a PASS run, two broken cases of the claim, a dark tree, and a missing verdict tool.
// Each run ends with one CC3 line. The server log of an earlier step holds the reports
// that the claim needs, so the evidence must hold only the lines of this run.
func TestCC3StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc3verdict")
	if err != nil {
		t.Fatal(err)
	}
	earlierLog := `{"time":"2026-11-17T09:00:00Z","method":"GET","host":"localhost:43210","path":"/204?page=frame_inner&ev=input&id=frame-name&trusted=true&v=LBA-FRAME-1&n=5","sec_fetch_user":null,"sec_fetch_site":"same-origin","referer":null}
{"time":"2026-11-17T09:00:01Z","method":"GET","host":"127.0.0.1:43210","path":"/204?page=popup_open&ev=opener&n=3","sec_fetch_user":null,"sec_fetch_site":"same-origin","referer":null}
`
	for _, c := range []struct {
		name, sample, mode string
		code               int
		last               string // The whole last line.
		noVerdict          bool
	}{
		{name: "pass", sample: "pass", code: 0, last: m2.CC3Pass},
		{name: "text in the top page", sample: "frame-top", code: 1,
			last: "CC3 FAIL the text reached page=frame_top and not the frame: the server log has no page=frame_inner&ev=input&id=frame-name&v=LBA-FRAME-1 from localhost:43210"},
		{name: "no opener", sample: "no-opener", code: 1,
			last: "CC3 FAIL the server log has no page=popup_open&ev=opener from 127.0.0.1:43210: the opener message did not reach the first tab"},
		{name: "dark tree", sample: "pass", mode: "dark", code: 1, last: "CC3 FAIL cc3-windows.ax has 1 rows: a tree with no window is no evidence"},
		{name: "no verdict tool", sample: "pass", code: 1, noVerdict: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tool := verdict
			if c.noVerdict {
				tool = ""
			}
			dir := cc3Stubs(t, tool, c.sample)
			out := filepath.Join(dir, "gate", "out")
			cc2Write(t, filepath.Join(out, "server.log"), earlierLog, 0o600)
			r := m1RunScript(t, "", cc3Copy(t), dir, c.mode, dir)
			lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
			last := lines[len(lines)-1]
			if claims := claimLines(r.out, "CC3"); r.code != c.code || len(claims) != 1 || claims[0] != last {
				t.Fatalf("exit %d, claim lines %q, want %d and one claim line last\n%s", r.code, claims, c.code, r.out)
			}
			if c.noVerdict {
				want := "CC3 FAIL no tool " + dir + "/cc3verdict: run make gate-run-tools"
				if last != want || !strings.Contains(r.out, "\nFAIL prereq: ") || r.log != nil {
					t.Errorf("last line %q, want %q, log %q\n%s", last, want, r.log, r.out)
				}
				return
			}
			if last != c.last {
				t.Errorf("last line %q, want %q", last, c.last)
			}
			if !strings.Contains(r.out, "\nPASS END: ") {
				t.Errorf("END did not pass:\n%s", r.out)
			}
			cc3WantRun(t, r, dir, c.code == 0, c.mode == "dark")
			if c.mode == "" {
				cc3WantEvidence(t, dir, c.sample)
			}
			if opener := strings.Contains(r.out, "\nNOTE CC3: no opener report in the server log after 3 polls\n"); opener != (c.sample == "no-opener") {
				t.Errorf("opener note %t for %s:\n%s", opener, c.sample, r.out)
			}
		})
	}
}

// cc3WantRun checks the calls of a run that reached step CC3: one Chrome of Default, a
// ready check, the one client with its name and no browser choice, the image of the
// popup and the read of the whole tree (no press, click, or key), the release of
// popup.go, and the stops: one for the step, one more for a step that its verdict
// failed, and stop --pass for END. A dark tree fails the step before its own stop.
func cc3WantRun(t *testing.T, r cc2ScriptRun, dir string, pass, dark bool) {
	t.Helper()
	pids, stops, presses := m1WantPidRule(t, r.log)
	starts := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "scratch start ") })
	if len(pids) != 1 || len(starts) != 1 || !strings.HasPrefix(starts[0], "scratch start --profile Default --owner ") {
		t.Errorf("pids %v and starts %q, want one Chrome of Default", pids, starts)
	}
	home := " @" + filepath.Join(dir, "gate", "home")
	wantStops := []string{"stop" + home, "stop" + home, "stop --pass" + home}
	if pass || dark {
		wantStops = slices.Delete(wantStops, 1, 2)
	}
	if !slices.Equal(stops, wantStops) {
		t.Errorf("stops %q, want %q", stops, wantStops)
	}
	out, lba := filepath.Join(dir, "gate", "out"), filepath.Join(dir, "lba")
	var pid string
	for p := range pids {
		pid = p
	}
	ui := slices.DeleteFunc(cc2UILines(r.log), func(line string) bool { return line == "uidrive check" })
	if want := []string{"uidrive shot " + pid + " " + filepath.Join(out, "cc3-popup-group.png"), "uidrive list " + pid}; !slices.Equal(ui, want) || len(presses) != 0 {
		t.Errorf("window actions %q, presses %q, want %q", ui, presses, want)
	}
	probes := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "probe ") })
	wantProbes := []string{
		"probe --calls " + filepath.Join(out, "cc1-ready.json") + " -- " + lba + " mcp",
		"probe --calls " + filepath.Join(out, "cc3-frames.json") + " -- " + lba + " mcp --client-name " + m2.CC3Client,
	}
	if !slices.Equal(probes, wantProbes) {
		t.Errorf("probes:\n%q\nwant:\n%q", probes, wantProbes)
	}
	if _, err := os.Stat(filepath.Join(out, "cc3", "popup.go")); err != nil {
		t.Errorf("the script did not release popup.go: %v", err)
	}
	if dark {
		return
	}
	if pass && !strings.Contains(r.out, "\nPASS CC3: The type reached Frame name of the localhost frame f1. cc3verdict: first tab 12, popup 13, new tab 14, ") {
		t.Errorf("no PASS CC3 line with the tabs of the verdict:\n%s", r.out)
	}
}

// cc3WantEvidence checks the evidence folder: the list of the samples with the output
// folder of the run, the probe output, only the lines that this run added to the server
// log, and the whole tree that uidrive printed.
func cc3WantEvidence(t *testing.T, dir, sample string) {
	t.Helper()
	out := filepath.Join(dir, "gate", "out")
	ev := filepath.Join(out, "cc3")
	if got, want := cc2Read(t, filepath.Join(ev, m2.CC3CallsFile)), cc3SampleList(t, out); got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", m2.CC3CallsFile, got, want)
	}
	for _, name := range []string{m2.CC3ProbeFile, m2.CC3ServerFile} {
		if got, want := cc2Read(t, filepath.Join(ev, name)), cc2Read(t, filepath.Join(cc3Samples, sample, name)); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
		}
	}
	// The stub prints one button row before the canned tree.
	if got, want := cc2Read(t, filepath.Join(ev, m2.CC3WindowsFile)), "[0] role=AXButton depth=9\n"+cc2Read(t, filepath.Join(cc3Samples, sample, m2.CC3WindowsFile)); got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", m2.CC3WindowsFile, got, want)
	}
}
