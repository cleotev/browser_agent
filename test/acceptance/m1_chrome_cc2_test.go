//go:build lbatest

package acceptance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests run m1_chrome.sh with no Chrome, on one stub copied under each tool
// name. G1 is the first real run, and a wrong pid presses a window of another
// process, so the pid rule gets a run here and not only a grep.

var cc2IDs = []string{"T19", "UC7", "UC6-open", "UC6-closed", "UC18", "UC12", "END"}

const cc2Plist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>1.2.3.4</string></dict></plist>`

func cc2Write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func cc2Read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// cc2Copy writes a copy of the script with the old and new pairs applied, in a tree
// with a built extension, and returns its path. The script finds that tree from its
// own path.
func cc2Copy(t *testing.T, pairs ...string) string {
	t.Helper()
	tree := t.TempDir()
	body := strings.NewReplacer(pairs...).Replace(cc2Read(t, "m1_chrome.sh"))
	cc2Write(t, filepath.Join(tree, "test", "acceptance", "m1_chrome.sh"), body, 0o700)
	cc2Write(t, filepath.Join(tree, "extension", "dist", "worker.js"), "", 0o600)
	cc2Write(t, filepath.Join(tree, "extension", "manifest.json"), `{"version":"0.1.0"}`, 0o600)
	return filepath.Join(tree, "test", "acceptance", "m1_chrome.sh")
}

// cc2Stubs returns a new folder with the stub under each tool name, and the probe
// lines of each list.
func cc2Stubs(t *testing.T, canned map[string][]string) string {
	t.Helper()
	dir := t.TempDir()
	stub := cc2Read(t, filepath.Join("testdata", "m1stub.sh"))
	for _, tool := range []string{"scratch", "uidrive", "lba", "probe", "server", "ps", "gaterun"} {
		cc2Write(t, filepath.Join(dir, tool), stub, 0o700)
	}
	cc2WriteCanned(t, dir, canned)
	cc2Write(t, filepath.Join(dir, "Info.plist"), cc2Plist, 0o600)
	return dir
}

// cc2WriteCanned writes the probe lines of each list in dir.
func cc2WriteCanned(t *testing.T, dir string, canned map[string][]string) {
	t.Helper()
	for name, lines := range canned {
		cc2Write(t, filepath.Join(dir, "canned", name+".lines"), strings.Join(lines, "\n")+"\n", 0o600)
	}
}

// cc2Reply returns one probe line, in the shape of test/README.md.
func cc2Reply(step int, block string) string {
	line, err := json.Marshal(map[string]any{"step": step, "kind": "call", "id": step + 1, "status": "result", "is_error": false, "text": block})
	if err != nil {
		panic(err)
	}
	return string(line)
}

func cc2Launch(profile string, started bool) string {
	return fmt.Sprintf(`{"events":[],"browser":{"profile":%q},"result":{"paired":true,"started":%t}}`, profile, started)
}

// cc2Canned returns the probe lines of a good run, by list name. In a list that
// settles first, the first call is step 2.
func cc2Canned() map[string][]string {
	declined := `{"events":[],"code":"bind_declined","source":"user"}`
	ambiguous := `{"events":[],"code":"ambiguous_browser","source":"builtin"}`
	return map[string][]string{
		"t19": {
			cc2Reply(1, cc2Launch("Default", true)), cc2Reply(2, cc2Launch("Default", false)), cc2Reply(3, `{"tab_id":12}`),
			cc2Reply(4, `{"tab_id":12}`), cc2Reply(5, `{"tab_id":12,"page":{"text":"webdriver: false\nvisibilityState: visible"}}`),
		},
		"uc7-decline":  {cc2Reply(1, declined)},
		"uc7-confirm":  {cc2Reply(2, cc2Launch("Default", false))},
		"uc6-open":     {cc2Reply(2, cc2Launch("Default", false))},
		"uc6-closed":   {cc2Reply(2, cc2Launch("Profile 1", false))},
		"uc18-decline": {cc2Reply(2, declined)},
		"uc18-both":    {cc2Reply(2, ambiguous), cc2Reply(3, ambiguous)},
	}
}

// cc2ScriptRun is the end of one script run.
type cc2ScriptRun struct {
	out  string
	code int
	log  []string
}

// cc2RunScript runs the CC2 section on the stubs in dir.
func cc2RunScript(t *testing.T, script, dir, mode, bin string, args ...string) cc2ScriptRun {
	t.Helper()
	return m1RunScript(t, "cc2", script, dir, mode, bin, args...)
}

// m1RunScript runs the named sections on the stubs in dir. Empty sections leave
// M1_SECTIONS out, so the script uses its default. An outer LBA value must not leak
// in, nor an outer GATE_DRY_RUN, which makes a chain script dry, nor an INV2_ONLY or
// INV2_POLL of the M2.1 kit, whose poll gets a short wait here. CC2_PID is set to
// prove that the script does not take it from the environment.
// HOME is a path that holds no temp dir. A stub needs no time to settle, it ignores
// the end of its probe, and it has its toolbar button and its panel at once or never.
func m1RunScript(t *testing.T, sections, script, dir, mode, bin string, args ...string) cc2ScriptRun {
	t.Helper()
	cmd := exec.Command("/bin/bash", append([]string{script}, args...)...)
	cmd.Env = append(repo.EnvWithout("PATH", "HOME", "LBA_HOME", "LBA_TEST_ROOT", "LBA_TEST_CHROME_HOME", "LBA_GATE_OUT", "M1_BIN", "M1_CHROME_PLIST", "M1_SECTIONS", "M1_SETTLE", "M1_STOP_TRIES", "M1_READY_TRIES", "M1_BUTTON_WAIT", "M1_PANEL_TRIES", "M1_PANEL_POLL", "M1_PRESS_WAIT", "CC2_PID", "GATE_DRY_RUN", "INV2_ONLY", "INV2_POLL"),
		"PATH="+dir+":/usr/bin:/bin", "HOME=/var/empty", "M1_BIN="+bin, "M1_CHROME_PLIST="+filepath.Join(dir, "Info.plist"),
		"M1_SETTLE=0", "M1_STOP_TRIES=1", "M1_READY_TRIES=1", "M1_BUTTON_WAIT=0", "M1_PANEL_TRIES=1", "M1_PANEL_POLL=0", "M1_PRESS_WAIT=0", "M1STUB_DIR="+dir, "M1STUB_MODE="+mode, "CC2_PID=1",
		"INV2_POLL=0.05")
	if sections != "" {
		cmd.Env = append(cmd.Env, "M1_SECTIONS="+sections)
	}
	out, err := cmd.CombinedOutput()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	r := cc2ScriptRun{out: string(out), code: cmd.ProcessState.ExitCode()}
	if data, err := os.ReadFile(filepath.Join(dir, "log")); err == nil {
		r.log = strings.Split(strings.TrimSpace(string(data)), "\n")
	}
	for _, line := range r.log { // A stub that stays must have got its stop.
		if pid, ok := strings.CutPrefix(line, "background pid "); ok {
			n, err := strconv.Atoi(pid)
			if err != nil {
				t.Fatal(err)
			}
			if !errors.Is(syscall.Kill(n, 0), syscall.ESRCH) {
				t.Errorf("pid %d still runs", n)
			}
		}
	}
	return r
}

// m1Steps returns the STEP lines of a dry run.
func m1Steps(out string) []string {
	var steps []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "STEP ") {
			steps = append(steps, line)
		}
	}
	return steps
}

// m1WantDryRun does a dry run and checks that it has the steps of ids in order, that
// it runs no stub, and that each step is for a subagent. It returns the run.
func m1WantDryRun(t *testing.T, sections, script, dir, bin string, ids []string) cc2ScriptRun {
	t.Helper()
	r := m1RunScript(t, sections, script, dir, "", bin, "--dry-run")
	steps := m1Steps(r.out)
	if r.code != 0 || len(steps) != len(ids) {
		t.Fatalf("M1_BIN %q: exit %d, %d steps, want %d\n%s", bin, r.code, len(steps), len(ids), r.out)
	}
	for i, id := range ids {
		if !strings.HasPrefix(steps[i], "STEP "+id+": ") {
			t.Errorf("step %d = %q, want %s", i, steps[i], id)
		}
	}
	if r.log != nil {
		t.Errorf("M1_BIN %q: a stub ran: %q", bin, r.log)
	}
	if text := strings.ToLower(r.out); strings.Contains(text, "person") || strings.Contains(text, "manual") {
		t.Errorf("a step is not for a subagent:\n%s", r.out)
	}
	return r
}

func TestM1ChromeDryRunCC2(t *testing.T) {
	script := cc2Copy(t)
	dir := cc2Stubs(t, nil)
	for _, bin := range []string{"", dir} {
		m1WantDryRun(t, "cc2", script, dir, bin, cc2IDs)
	}
	broken := cc2Copy(t, "cc2_t19() {", "cc2_gone() {")
	if r := cc2RunScript(t, broken, dir, "", dir, "--dry-run"); r.code != 1 || !strings.Contains(r.out, "FAIL T19: ") {
		t.Errorf("a step with no function: exit %d\n%s", r.code, r.out)
	}
}

// TestM1ChromeScriptRule pins what a run cannot show: no other way to a pid exists.
func TestM1ChromeScriptRule(t *testing.T) {
	script := cc2Read(t, "m1_chrome.sh")
	if n := strings.Count(script, "CC2_PID="); n != 2 {
		t.Errorf("%d assignments of CC2_PID, want the clear and cc2_take_pid", n)
	}
	if n := strings.Count(script, `/uidrive"`); n != 1 {
		t.Errorf("%d uidrive calls, want the one in cc2_ui", n)
	}
	for _, banned := range []string{"pgrep", "scratch pid", "/bin/ps"} {
		if strings.Contains(script, banned) {
			t.Errorf("the script has %q", banned)
		}
	}
	// One route to a file of the scratch Chrome, and the guard comes first on it.
	if n := strings.Count(script, "Application Support"); n != 1 {
		t.Errorf("%d copies of the Chrome folder, want the one constant", n)
	}
	if n := strings.Count(script, "$LBA_TEST_CHROME_HOME/"); n != 1 {
		t.Errorf("%d paths built on the home, want the one in m1_scratch_file", n)
	}
	guarded := "m1_scratch_file() {\n  m1_scratch_home \"$1\"\n  M1_FILE=$LBA_TEST_CHROME_HOME/$M1_CHROME_DIR/$2\n}\n"
	if !strings.Contains(script, guarded) {
		t.Error("m1_scratch_file must run the guard, then build the path")
	}
	if strings.Contains(script, "$(m1_scratch_file") || strings.Contains(script, "$(m1_scratch_home") {
		t.Error("in $( ) the guard cannot end a step")
	}
}

// jq -R damages a long line of multi-byte text (issue 61). No reader of a probe file may
// use it. test/investigate/run.sh has its two readers of server.log, which holds short
// ASCII lines. A new reader must change the count here.
func TestGateNoRawJQOnProbeOutput(t *testing.T) {
	raw := regexp.MustCompile(`jq\b[^|]*\s(-[a-zA-Z]*R\b|--raw-input\b)`)
	for file, want := range map[string]int{
		"m1_chrome.sh": 0, "m1_lifecycle.sh": 0, filepath.Join("..", "investigate", "run.sh"): 2,
		filepath.Join("m2", "cc2.sh"): 0, filepath.Join("m2", "cc6.sh"): 0,
		filepath.Join("m2", "cc1.sh"): 0, "m2_chrome.sh": 0, "m2_lifecycle.sh": 0,
	} {
		got := 0
		for _, line := range strings.Split(strings.ReplaceAll(cc2Read(t, file), "\\\n", " "), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && raw.MatchString(line) {
				got++
			}
		}
		if got != want {
			t.Errorf("%s: %d readers with jq -R, want %d", file, got, want)
		}
	}
}

// cc2LongText has 120,000 code points of 1 to 4 bytes, so an edge of any part of the
// line can fall inside a character.
func cc2LongText() string { return strings.Repeat("aé日😀", 30_000) }

// cc2CutInRune returns line up to the middle of its last 😀, as a probe that has not
// finished the line leaves it.
func cc2CutInRune(line string) string { return line[:strings.LastIndex(line, "😀")+2] }

// cc2WantSameText checks that a reader kept the long text with no change.
func cc2WantSameText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("text has %d code points and %d U+FFFD, want %d code points and none",
			utf8.RuneCountInString(got), strings.Count(got, "\uFFFD"), utf8.RuneCountInString(want))
	}
}

// cc2BlockCase runs cc2_block with the output file in $1 and body before it.
func cc2BlockCase(t *testing.T, content, body string, step int) cc2ScriptRun {
	t.Helper()
	dir := cc2Stubs(t, nil)
	file := filepath.Join(t.TempDir(), "long.out")
	cc2Write(t, file, content, 0o600)
	run := fmt.Sprintf("CC2_OUT=$1\nLBA_GATE_OUT=${1%%/*}\n%s\ncc2_block %d", body, step)
	return m1RunScript(t, "", cc2Copy(t, `m1_main "$@"`, run), dir, "", dir, file)
}

// cc2WantLongBlock checks that the block of a run has the text with no change.
func cc2WantLongBlock(t *testing.T, r cc2ScriptRun, text string) {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("exit %d\n%.300s", r.code, r.out)
	}
	var block struct {
		Page struct {
			Text string `json:"text"`
		} `json:"page"`
	}
	if err := json.Unmarshal([]byte(r.out), &block); err != nil {
		t.Fatalf("%v\n%.300s", err, r.out)
	}
	cc2WantSameText(t, block.Page.Text, text)
}

// TestM1ChromeBlockLongLine runs the reader of UC3-long on the failure of a live G1:
// jq -R gave 100,015 code points and 25 U+FFFD from a text of 100,000 and none. A line
// that a live probe has not finished must not fail the step either.
func TestM1ChromeBlockLongLine(t *testing.T) {
	t.Parallel()
	text := cc2LongText()
	data, err := json.Marshal(map[string]any{"page": map[string]any{"text": text}})
	if err != nil {
		t.Fatal(err)
	}
	long := cc2Reply(3, string(data))
	if !strings.Contains(long, "😀") {
		t.Fatal("the line must hold raw multi-byte text, as the probe prints it")
	}
	next := cc2Reply(4, string(data))
	cut := cc2CutInRune(next)
	head := cc2Reply(1, `{}`) + "\n" + long + "\n"

	t.Run("whole", func(t *testing.T) {
		t.Parallel()
		cc2WantLongBlock(t, cc2BlockCase(t, head, "", 3), text)
	})
	t.Run("cut line after it", func(t *testing.T) {
		t.Parallel()
		cc2WantLongBlock(t, cc2BlockCase(t, head+cut, "", 3), text)
	})
	// The probe still runs, so the wait goes on until the line has its end.
	t.Run("cut line ends later", func(t *testing.T) {
		t.Parallel()
		rest := filepath.Join(t.TempDir(), "rest")
		cc2Write(t, rest, next[len(cut):]+"\n", 0o600)
		body := fmt.Sprintf("CC2_PROBES=\"$$:long\"\n(sleep 1; cat -- %q >> \"$CC2_OUT\") &", rest)
		cc2WantLongBlock(t, cc2BlockCase(t, head+cut, body, 4), text)
	})
	t.Run("cut line and no probe", func(t *testing.T) {
		t.Parallel()
		r := cc2BlockCase(t, head+cut, "", 4)
		if r.code != 1 || !strings.Contains(r.out, "no reply to probe step 4") {
			t.Errorf("exit %d\n%.300s", r.code, r.out)
		}
	})
}

func TestM1ChromeStubRunCC2(t *testing.T) {
	t.Parallel()
	dir := cc2Stubs(t, cc2Canned())
	r := cc2RunScript(t, cc2Copy(t), dir, "", dir)
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	out := filepath.Join(dir, "gate", "out")
	m1WantPassRows(t, r, dir, cc2IDs)

	pids, stops, presses := m1WantPidRule(t, r.log)
	if len(pids) != 5 {
		t.Errorf("pids %v, want a new one for each of 5 Chromes", pids)
	}
	home := filepath.Join(dir, "gate", "home")
	stop := "stop @" + home
	if want := []string{stop, stop, stop, stop, stop, "stop --pass @" + home + "2", "stop --pass @" + home}; !slices.Equal(stops, want) {
		t.Errorf("stops %q, want %q", stops, want)
	}

	// By the stub, the first press or click-on exits 5 and the third exits 4. The third is
	// the Always allow of T19, whose navigate meets the site prompt before the seed (#264).
	confirm, decline, allow := "--role AXButton --name Confirm", "--role AXButton --name Decline", "--role AXButton --name Always allow"
	if want := []string{confirm, confirm + " --index 0", allow, allow, decline, confirm, confirm, confirm, decline}; !slices.Equal(presses, want) {
		t.Errorf("presses %q, want %q", presses, want)
	}
	// cc2_click looks for its control before each click, so the click waits out the press
	// delay of the prompt page (#249) from the moment the control shows.
	ui := cc2UILines(r.log)
	for i, line := range ui {
		if f := strings.Fields(line); f[1] == "click-on" && !strings.Contains(line, "--index") {
			if i == 0 || ui[i-1] != "uidrive list"+strings.TrimPrefix(line, "uidrive click-on") && !strings.HasPrefix(ui[i-1], "uidrive click-on") {
				t.Errorf("click %q has no look for its control before it: %q", line, ui[max(i-1, 0)])
			}
		}
	}
	if slices.ContainsFunc(r.log, func(line string) bool { return strings.HasPrefix(line, "gaterun ") }) {
		t.Errorf("the section CC2 ran the seed: %q", r.log)
	}
	// The probe starts in the background, so its log line can fall between these calls.
	at := slices.IndexFunc(ui, func(line string) bool { return strings.HasPrefix(line, "uidrive click-on") })
	if at < 0 || at+2 >= len(ui) {
		t.Fatalf("no click-on with two calls after it: %q", ui)
	}
	if !strings.HasPrefix(ui[at+1], "uidrive list") || !strings.Contains(ui[at+2], "--index 0") {
		t.Errorf("after exit 5: %q", ui[at:at+3])
	}

	// By the stub, the first list of Decline has no match, as in each real run. Then the
	// wait of UC7 hits, and each of the two clicks of Decline looks once more.
	looks := 0
	for _, line := range r.log {
		if strings.HasPrefix(line, "uidrive list") && strings.Contains(line, "--name Decline") {
			looks++
		}
	}
	if looks != 4 {
		t.Errorf("%d looks for Decline, want a miss and a hit, then one for each click", looks)
	}
	saved, err := filepath.Glob(filepath.Join(out, "many-Confirm-*.list"))
	if err != nil || len(saved) != 1 {
		t.Errorf("saved lists %q, err %v", saved, err)
	}
	for _, name := range []string{"uc7-prompt.png", "ext-a"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Error(err)
		}
	}

	m1WantListsRun(t, out, len(cc2Canned()))
}

// m1WantPassRows checks one PASS line and one M1.md row for each id of a run.
func m1WantPassRows(t *testing.T, r cc2ScriptRun, dir string, ids []string) {
	t.Helper()
	table := cc2Read(t, filepath.Join(dir, "gate", "out", "M1.md"))
	for _, id := range ids {
		if strings.Count(r.out, "PASS "+id+": ") != 1 || !strings.Contains(table, "| 1.2.3.4 | "+id+" | PASS | ") {
			t.Errorf("no one PASS line and row for %s:\n%s\n%s", id, r.out, table)
		}
	}
}

// cc2UILines returns the uidrive lines of a run log.
func cc2UILines(log []string) []string {
	return slices.DeleteFunc(slices.Clone(log), func(line string) bool { return !strings.HasPrefix(line, "uidrive ") })
}

// m1WantPidRule pins the pid rule on the log of a run: each uidrive and ps call has
// the last pid that scratch printed, and a stop ends that pid. It returns the pids,
// the stops, and the arguments of each press and click-on.
func m1WantPidRule(t *testing.T, log []string) (pids map[string]bool, stops, presses []string) {
	t.Helper()
	pid := ""
	pids = map[string]bool{}
	for _, line := range log {
		f := strings.Fields(line)
		switch {
		case f[0] == "printed":
			pid = f[1]
			pids[pid] = true
		case line == "uidrive check":
			// The lock read of m1_step names no pid, so it acts on no Chrome (issue 91).
		case f[0] == "uidrive":
			if len(f) < 3 || pid == "" || f[2] != pid {
				t.Errorf("%q, want pid %q", line, pid)
			}
			// A press of a prompt button fires no event in the page (issue 58).
			if f[1] == "press" && (strings.Contains(line, "Confirm") || strings.Contains(line, "Decline")) {
				t.Errorf("%q: a prompt button needs click-on", line)
			}
			if f[1] == "press" || f[1] == "click-on" {
				presses = append(presses, strings.Join(f[3:], " "))
			}
		case f[0] == "ps" && line != "ps -ww -o command= -p "+pid:
			t.Errorf("%q, want pid %q", line, pid)
		case f[0] == "scratch" && f[1] == "pid":
			t.Errorf("%q ran", line)
		case f[0] == "scratch" && f[1] == "stop":
			pid = ""
			stops = append(stops, strings.TrimPrefix(line, "scratch "))
		}
	}
	return pids, stops, presses
}

// m1WantListsRun runs the real probe on each list of a run. It exits 2 for a bad list,
// and 1 for this child, which gives no handshake.
func m1WantListsRun(t *testing.T, out string, want int) {
	t.Helper()
	probe, err := repo.Build(t.TempDir(), "./test/probe")
	if err != nil {
		t.Fatal(err)
	}
	lists, err := filepath.Glob(filepath.Join(out, "*.json"))
	if err != nil || len(lists) != want {
		t.Fatalf("lists %q, err %v, want %d", lists, err, want)
	}
	for _, list := range lists {
		cmd := exec.Command(probe, "--calls", list, "--", "/usr/bin/true")
		if text, _ := cmd.CombinedOutput(); cmd.ProcessState.ExitCode() != 1 {
			t.Errorf("%s: exit %d\n%s", list, cmd.ProcessState.ExitCode(), text)
		}
	}
}

// The guard stops the --index 0 try, because exit 5 comes before it reads the front
// pid. The activate and the second try must still follow, also when activate ends at its
// limit with exit 3 (#113): the guards of the second click decide.
func TestM1ChromeStubFocusAfterManyMatches(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"focus-index", "focus-index-limit"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			dir := cc2Stubs(t, cc2Canned())
			r := cc2RunScript(t, cc2Copy(t), dir, mode, dir)
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			ui := cc2UILines(r.log)
			at := slices.IndexFunc(ui, func(line string) bool { return strings.HasPrefix(line, "uidrive activate") })
			if at < 1 || at+1 >= len(ui) {
				t.Fatalf("no activate between two tries: %q\n%s", ui, r.out)
			}
			if !strings.Contains(ui[at-1], "--index 0") || !strings.HasPrefix(ui[at+1], "uidrive click-on") {
				t.Errorf("around the activate: %q", ui[at-1:at+2])
			}
		})
	}
}

// cc2_click with a role keeps it on each try. It looks for the control first, the wait of
// the press delay (#249). By the stub, the first click-on exits 5, so the list and the
// --index 0 try follow, and they and the note name the role.
func TestM1ChromeClickRole(t *testing.T) {
	t.Parallel()
	dir, out := cc2Stubs(t, nil), t.TempDir()
	script := m1Sourcing(t, "LBA_GATE_OUT=$1\ncc2_take_pid 1000001\ncc2_click X AXRadioButton")
	r := m1RunScript(t, "", script, dir, "", dir, out)
	want := []string{
		"uidrive list 1000001 --role AXRadioButton --name X",
		"uidrive click-on 1000001 --role AXRadioButton --name X",
		"uidrive list 1000001 --role AXRadioButton --name X",
		"uidrive click-on 1000001 --role AXRadioButton --name X --index 0",
	}
	if r.code != 0 || !slices.Equal(r.log, want) {
		t.Errorf("exit %d, log %q, want %q\n%s", r.code, r.log, want, r.out)
	}
	note := regexp.MustCompile(`(?m)^NOTE more than one X AXRadioButton, see ` + regexp.QuoteMeta(out) + `/many-X-[0-9]+\.list$`)
	if !note.MatchString(r.out) {
		t.Errorf("no NOTE that names AXRadioButton:\n%s", r.out)
	}
}

// The prompt page takes no press for 500 ms after it builds a prompt (#249). cc2_click waits
// until the control shows, then CC2_PRESS_WAIT, the value of M1_PRESS_WAIT, before its click.
// The stub shows Decline only at the second look, as a prompt that opens late.
func TestM1ChromeClickPressWait(t *testing.T) {
	t.Parallel()
	dir, out := cc2Stubs(t, nil), t.TempDir()
	script := m1Sourcing(t, "LBA_GATE_OUT=$1\ncc2_take_pid 1000001\nprintf '%s\\n' \"$CC2_PRESS_WAIT\"\nCC2_PRESS_WAIT=0.5\ncc2_click Decline")
	cmd := exec.Command("/bin/bash", script, out)
	cmd.Env = append(repo.EnvWithout("PATH", "HOME", "M1_PRESS_WAIT"), "PATH="+dir+":/usr/bin:/bin", "HOME=/var/empty", "M1_BIN="+dir, "M1STUB_DIR="+dir)
	cc2Write(t, filepath.Join(dir, "press"), "3\n", 0o600) // Past the quirks of the first presses.
	start := time.Now()
	text, err := cmd.CombinedOutput()
	took := time.Since(start)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if string(text) != "0.6\n" {
		t.Errorf("output %q, want the default 0.6 of CC2_PRESS_WAIT", text)
	}
	want := []string{
		"uidrive list 1000001 --role AXButton --name Decline",
		"uidrive list 1000001 --role AXButton --name Decline",
		"uidrive click-on 1000001 --role AXButton --name Decline",
	}
	if log := strings.Split(strings.TrimSpace(cc2Read(t, filepath.Join(dir, "log"))), "\n"); !slices.Equal(log, want) {
		t.Errorf("log %q, want %q", log, want)
	}
	// The miss of the first look sleeps 1 s, and the press wait 0.5 s more.
	if took < 1500*time.Millisecond {
		t.Errorf("the click came %s after the start, want 1.5 s or more", took)
	}
}

func TestM1ChromeStubFailures(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, mode, id, reason string
		change                 func(c map[string][]string)
	}{
		{name: "ps with an extra flag", mode: "ps-flag", id: "T19", reason: "ps line"},
		{name: "click-on exits 5 twice", mode: "five-twice", id: "T19", reason: "--index 0 exited with 5"},
		{name: "focus guard", mode: "focus", id: "T19", reason: "click-on Confirm exited with 3"},
		{name: "activate with an AX error", mode: "focus-index-error", id: "T19", reason: "uidrive activate exited with 1"},
		{name: "probe exits with a fault", mode: "probe-exit", id: "T19", reason: "probe exited with 7, see "},
		{name: "pid that is not a number", mode: "bad-adopt", id: "T19", reason: "no plain pid"},
		{name: "other extension ID", mode: "other-id", id: "UC12", reason: "extension ID bbbb"},
		{name: "second call started", id: "T19", reason: "second call", change: func(c map[string][]string) {
			c["t19"][1] = cc2Reply(2, cc2Launch("Default", true))
		}},
		{name: "hand-off started", id: "UC6-open", reason: "open profile", change: func(c map[string][]string) {
			c["uc6-open"][0] = cc2Reply(2, cc2Launch("Default", true))
		}},
		{name: "launch_failed on a hand-off", id: "UC6-closed", reason: "closed profile", change: func(c map[string][]string) {
			c["uc6-closed"][0] = cc2Reply(2, `{"events":[],"code":"launch_failed","source":"builtin"}`)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			canned := cc2Canned()
			if tt.change != nil {
				tt.change(canned)
			}
			dir := cc2Stubs(t, canned)
			r := cc2RunScript(t, cc2Copy(t), dir, tt.mode, dir)
			if r.code != 1 || !strings.Contains(r.out, "FAIL "+tt.id+": ") || !strings.Contains(r.out, tt.reason) {
				t.Errorf("exit %d, want 1, FAIL %s, and %q:\n%s", r.code, tt.id, tt.reason, r.out)
			}
			if len(r.log) == 0 {
				t.Fatalf("no tool ran:\n%s", r.out)
			}
			if last := r.log[len(r.log)-1]; last != "scratch stop @"+filepath.Join(dir, "gate", "home") {
				t.Errorf("last call %q, want a stop of the first home", last)
			}
			if _, err := os.Stat(filepath.Join(dir, "gate", "out", "ext-a")); err != nil {
				t.Error(err)
			}
			// The lock read of the failed step names no pid, so only it may run.
			if tt.mode == "bad-adopt" && slices.ContainsFunc(r.log, func(line string) bool {
				return strings.HasPrefix(line, "uidrive ") && line != "uidrive check"
			}) {
				t.Errorf("uidrive ran with a bad pid: %q", r.log)
			}
		})
	}
	t.Run("missing tool", func(t *testing.T) {
		t.Parallel()
		dir := cc2Stubs(t, nil)
		if err := os.Remove(filepath.Join(dir, "probe")); err != nil {
			t.Fatal(err)
		}
		r := cc2RunScript(t, cc2Copy(t), dir, "", dir)
		if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: no tool") || r.log != nil {
			t.Errorf("exit %d, log %q\n%s", r.code, r.log, r.out)
		}
	})
	t.Run("lba with no tag", func(t *testing.T) {
		t.Parallel()
		dir := cc2Stubs(t, nil)
		cc2Write(t, filepath.Join(dir, "lba"), "#!/bin/sh\necho ran >> \"$M1STUB_DIR/log\"\n", 0o700)
		r := cc2RunScript(t, cc2Copy(t), dir, "", dir)
		if r.code != 1 || !strings.Contains(r.out, "FAIL prereq: ") || !strings.Contains(r.out, "no tag lbatest") || r.log != nil {
			t.Errorf("exit %d, log %q\n%s", r.code, r.log, r.out)
		}
	})
}
