//go:build lbatest

package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests run m2/cc4.sh with no Chrome: its syntax and rules, its dry forms, and its
// real path on testdata/cc4stub.sh with the real cc4verdict. Gate step G2 is the first
// real run, so each broken case of the claim, of T18, and of UC34 gets a stub run here.

const cc4Script = "m2/cc4.sh"

// cc4IDs are the claim lines in the order of cc4_say, not the order of the steps.
var cc4IDs = []string{"CC4-menu-seed", "CC4-key-seed", "CC4-panel-seed", "CC4-menu-noseed", "CC4-key-noseed", "CC4-panel-noseed", "T18", "UC34", "CC4"}

// cc4Copy writes a copy of cc4.sh with the pairs applied, as chainCopy. The copy waits
// for no bar and polls faster, because a stub takes no time.
func cc4Copy(t *testing.T, pairs ...string) string {
	t.Helper()
	return chainCopy(t, cc4Script, append([]string{"CC4_POLL=0.25", "CC4_POLL=0.05", "CC4_SETTLE=1 ", "CC4_SETTLE=0 ",
		"CC4_BAR_WAIT=7 ", "CC4_BAR_WAIT=0 "}, pairs...)...)
}

// cc4Stubs returns the stubs of cc2Stubs with cc4stub.sh as scratch, uidrive, and probe in
// front of m1stub.sh, a ready browser, the bind answers of the sample, and the answers of
// the client of the part sites on Profile 2 (#264). A verdict path is copied in as
// cc4verdict.
func cc4Stubs(t *testing.T, verdict string) string {
	t.Helper()
	dir := cc2Stubs(t, map[string][]string{"cc1-ready": {cc2Reply(1, cc1Status(t))}})
	stub, m1 := cc2Read(t, filepath.Join("testdata", "cc4stub.sh")), cc2Read(t, filepath.Join("testdata", "m1stub.sh"))
	for _, tool := range []string{"scratch", "uidrive", "probe"} {
		cc2Write(t, filepath.Join(dir, tool), stub, 0o700)
		cc2Write(t, filepath.Join(dir, "m1", tool), m1, 0o700)
	}
	bind := cc2Read(t, filepath.Join("m2", "testdata", "cc4", "bind", "pass", "bind.out"))
	for _, tag := range []string{"seed", "noseed"} {
		cc2Write(t, filepath.Join(dir, "canned", "cc4-"+tag+"-bind.lines"), bind, 0o600)
	}
	page := `{"untrusted":true,"url":"http://127.0.0.1:43210/m2/buttons.html","title":"LBA buttons"}`
	cc2Write(t, filepath.Join(dir, "canned", "cc4-noseed-allow.lines"), cc2Reply(1, `{"events":[],"tab_id":12,"page":`+page+`,"result":{}}`)+"\n"+
		cc2Reply(2, `{"events":[],"tab_id":12,"page":`+page+`,"result":{"ok":true}}`)+"\n", 0o600)
	if verdict != "" {
		cc2Write(t, filepath.Join(dir, "cc4verdict"), cc2Read(t, verdict), 0o700)
	}
	return dir
}

func TestCC4ScriptSyntax(t *testing.T) {
	for _, path := range []string{cc4Script, filepath.Join("testdata", "cc4stub.sh")} {
		if out, err := exec.Command("/bin/bash", "-n", path).CombinedOutput(); err != nil {
			t.Errorf("bash -n %s: %v\n%s", path, err, out)
		}
	}
	broken := cc4Copy(t, "cc4_steps() {", "cc4_steps() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// TestCC4ScriptRule pins what a run cannot show. The frame owns the pid and each path
// of the scratch Chrome, so the script has no way to either, and cc2_ui is its only way to
// uidrive. Its functions start with cc4, so it replaces no function of the frame but the
// two hooks. cc4verdict has one call for a verdict and one for the time.
func TestCC4ScriptRule(t *testing.T) {
	info, err := os.Stat(cc4Script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
	text := cc2Read(t, cc4Script)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"\nset -eu\n",
		"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/../m1_chrome.sh\"\n",
		"\nM1_SECTIONS=cc4\n", "\nM1_SOFT=1 ", "\nM1_NOTE_MAX=800\n",
		"\nCC4_A=" + m2.CC4ClientA + " ", "\nCC4_B=" + m2.CC4ClientB + " ",
		"\nCC4_CONTROLS='" + strings.Join(m2.CC4Controls, " ") + "'\n",
		"\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || cc4_main \"$@\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	verdicts, clocks := 0, 0
	for _, l := range lcShellCode(t, cc4Script) {
		// Split words, so this file is no hit of the banned-line scan of test/gate.
		for _, word := range []string{
			`/uidrive"`, "CC2_PID=", "scratch pid", "pg" + "rep", "/bin/ps", "osascript", "open -a", ".app/", "MacOS/",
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
		switch {
		case strings.Contains(l.text, `"$M1_BIN/cc4verdict" --now`):
			clocks++
		case strings.Contains(l.text, `"$M1_BIN/cc4verdict" "$1" `):
			verdicts++
		}
	}
	if verdicts != 1 || clocks != 1 {
		t.Errorf("%d calls of cc4verdict and %d of cc4verdict --now, want 1 each", verdicts, clocks)
	}
	for _, m := range regexp.MustCompile(`(?m)^([a-z0-9_]+)\(\) \{`).FindAllStringSubmatch(text, -1) {
		if name := m[1]; !strings.HasPrefix(name, "cc4_") && name != "m1_row" && name != "m1_at_exit" {
			t.Errorf("function %s, want the cc4_ prefix or a hook of the frame", name)
		}
	}
}

// TestCC4Part runs cc4_part in one shell with set -eu, as a step runs its parts (#203): a
// part that fails by m1_fail, then one that exits with no reason and no argument after its
// function (the form of cc7.sh), then one that passes. Each failed part prints its NOTE
// line from its fail.txt, and the next part runs. The NOTE line once read $2 after shift
// 3, so set -u ended the step at the first failed part.
func TestCC4Part(t *testing.T) {
	t.Parallel()
	script, err := filepath.Abs(cc4Script)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	shell := `set -eu
. "$1"
CC4_TAG=seed
cc4_t_fails() { m1_fail "uidrive press of the part ${1##*/} exited with $2"; }
cc4_t_exits() { return 3; }
cc4_t_runs() { : > "$1/ran"; }
cc4_part "$2" menu cc4_t_fails 4
cc4_part "$2" key cc4_t_exits
cc4_part "$2" panel cc4_t_runs
echo 'the step goes on'
`
	out, err := exec.Command("/bin/bash", "-c", shell, "cc4-part", script, dir).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := "NOTE seed menu: uidrive press of the part menu exited with 4\nNOTE seed key: the part exited with 3\nthe step goes on\n"
	if string(out) != want {
		t.Errorf("output\n%s\nwant\n%s", out, want)
	}
	for part, want := range map[string]string{"menu": "uidrive press of the part menu exited with 4", "key": "the part exited with 3"} {
		if got := strings.TrimSpace(cc2Read(t, filepath.Join(dir, part, "fail.txt"))); got != want {
			t.Errorf("%s/fail.txt %q, want %q", part, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "panel", "ran")); err != nil {
		t.Errorf("the part after the failed ones did not run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel", "fail.txt")); err == nil {
		t.Error("the part that passed has a fail.txt")
	}
}

// cc4WantDry checks the parts of a dry run that m1WantDryRun does not: the tool line, the
// calls of each client, the minimal payload of the waits, and no claim line. The real
// probe takes each list.
func cc4WantDry(t *testing.T, out string) {
	t.Helper()
	if !strings.Contains(out, "\nPREREQ tool cc4verdict: in M1_BIN, from make gate-run-tools\n") {
		t.Errorf("no PREREQ line for cc4verdict:\n%s", out)
	}
	for _, id := range cc4IDs {
		if lines := claimLines(out, id); len(lines) != 0 {
			t.Errorf("a dry run printed %q", lines)
		}
	}
	lists := t.TempDir()
	for _, name := range []string{"cc4-bind", "cc4-allow", m2.CC4ClientA, m2.CC4ClientB, "cc4-press"} {
		calls := cc5Calls(t, out, name)
		line := out[strings.Index(out, "\nCALLS "+name+": "):]
		list := strings.ReplaceAll(line[strings.Index(line, "["):strings.Index(line, "]\n")+1], "<port>", "43210")
		cc2Write(t, filepath.Join(lists, name+".json"), list, 0o600)
		if name == "cc4-allow" { // The tab_open of the site prompt, then the close of its tab (#264).
			if len(calls) != 2 || calls[0]["call"] != "tab_open" || calls[1]["call"] != "tab_close" || calls[1]["save"] != "close" {
				t.Errorf("the calls of cc4-allow are %v, want tab_open and tab_close", calls)
			}
		}
		if name != m2.CC4ClientA && name != m2.CC4ClientB {
			continue
		}
		at := slices.IndexFunc(calls, func(c map[string]any) bool { return c["save"] == "wait" })
		if at < 0 {
			t.Fatalf("no wait in %v", calls)
		}
		args := calls[at]["args"].(map[string]any)
		if calls[at]["call"] != "wait_for" || len(args) != 3 || args["until"] != "text" || args["value"] != "LBA-NEVER" || args["tab_id"] == nil {
			t.Errorf("the wait of %s is %v, want wait_for with only tab_id, until text, and value LBA-NEVER", name, calls[at])
		}
		var saves []any
		for _, c := range calls {
			saves = append(saves, c["save"])
		}
		if want := []any{"tab", "wait", "held", nil, "resumed"}; !slices.Equal(saves, want) {
			t.Errorf("the saves of %s are %v, want %v", name, saves, want)
		}
	}
	m1WantListsRun(t, lists, 5)
}

// TestCC4DryRun runs --dry-run with and without M1_BIN, and GATE_DRY_RUN=1 with no
// argument or one empty argument, which m1_main reads as a real run. Each form prints the
// same lines and runs no stub, so it starts no Chrome. Bad usage prints no claim line.
func TestCC4DryRun(t *testing.T) {
	t.Parallel()
	script, dir := cc4Copy(t), cc4Stubs(t, "")
	steps := []string{"CC4-noseed", "CC4-seed", "T18", "UC34", "END"}
	want := m1WantDryRun(t, "", script, dir, "", steps).out
	cc4WantDry(t, want)
	chainWantSeedDry(t, want, "CC4-seed") // The seed of Default, in the part sites of CC4-seed.
	if r := m1WantDryRun(t, "", script, dir, dir, steps); r.out != want {
		t.Errorf("M1_BIN set: output\n%s\nwant\n%s", r.out, want)
	}
	for _, args := range []string{"", "''"} {
		r := m1RunScript(t, "", cc5GateDry(t, script, args), dir, "", dir)
		if r.code != 0 || r.out != want || r.log != nil {
			t.Errorf("GATE_DRY_RUN=1 with args %s: exit %d, log %q, output\n%s\nwant\n%s", args, r.code, r.log, r.out, want)
		}
	}
	r := m1RunScript(t, "", script, dir, "", dir, "--bogus")
	if r.code != 2 || r.log != nil || !strings.Contains(r.out, "usage: ") {
		t.Errorf("--bogus: exit %d, log %q\n%s", r.code, r.log, r.out)
	}
	for _, id := range cc4IDs {
		if lines := claimLines(r.out, id); len(lines) != 0 {
			t.Errorf("--bogus printed %q", lines)
		}
	}
}

// cc4Claims returns the claim lines of a run, the last lines, one for each id in order.
func cc4Claims(t *testing.T, out string) []string {
	t.Helper()
	return chainClaims(t, out, cc4IDs)
}

// TestCC4StubRun runs the real path of the script on the stubs with the real cc4verdict:
// the PASS run, the two broken cases of the claim, a profile with no seed where the bar
// is not held back because the home has a variations seed before the steps, a drag that
// releases before the Stop and then a good try, a release that never comes, a Resume that
// never takes effect, and a missing verdict tool. In each run a Resume takes effect only
// after two reads of browser_status, as on G2. The stub applies the variations seed at
// each start after the first normal start of the home, as Chrome 158 does (spec 12.1), so
// the PASS run fails when CC4-seed runs first.
func TestCC4StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc4verdict")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, mode string
		code       int
		fail       map[string]string // The FAIL lines, by id, with a text that each has.
		note       string            // A line of the output.
		reads      int               // The browser_status reads of cc4-stop for each Resume press, if not 0.
		noVerdict  bool
	}{
		{name: "pass", reads: 3, note: "NOTE seed: Resume took effect at browser_status read 3"},
		{name: "met false", mode: "cc4-met-false", code: 1, fail: cc4Fails("the wait_for of cc4-bravo returned met: false",
			"T18", "CC4-menu-seed failed", "CC4", strings.Join(cc4IDs[:6], ", ")+" failed")},
		{name: "attach before resume", mode: "cc4-attach", code: 1, fail: cc4Fails("the read_page of cc4-alpha before Resume returned items",
			"T18", "CC4-key-noseed failed", "CC4", "failed")},
		{name: "bar not held", mode: "cc4-varseed", code: 1,
			fail: map[string]string{"T18": "the debugger bar showed before the menu press on the profile with no seed, so nothing held it back"}},
		{name: "press late", mode: "cc4-press-late"},
		{name: "press stays", mode: "cc4-press-stays", code: 1,
			fail: map[string]string{"UC34": "UC34 FAIL try-1: no report after the press shows the button up"}},
		// The Resume of the last part on Default never takes effect: the part fails at the
		// limit of the wait with a NOTE line, and the next step starts its own Chrome.
		{name: "resume never", mode: "cc4-resume-never", code: 1,
			note: "NOTE seed panel: browser_status did not read the agent as resumed after Resume, see cc4-stop.out",
			fail: map[string]string{"CC4-panel-seed": "the script: browser_status did not read the agent as resumed after Resume",
				"T18": "CC4-panel-seed failed", "CC4": "CC4-panel-seed failed"}},
		{name: "no verdict tool", code: 1, noVerdict: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tool := verdict
			if c.noVerdict {
				tool = ""
			}
			dir := cc4Stubs(t, tool)
			r := m1RunScript(t, "", cc4Copy(t), dir, c.mode, dir)
			claims := cc4Claims(t, r.out)
			if r.code != c.code {
				t.Errorf("exit %d, want %d\n%s", r.code, c.code, r.out)
			}
			if c.noVerdict {
				for i, id := range cc4IDs {
					if !strings.HasPrefix(claims[i], id+" FAIL ") {
						t.Errorf("line %q, want FAIL", claims[i])
					}
				}
				if !strings.Contains(r.out, "\nFAIL prereq: no tool "+dir+"/cc4verdict: run make gate-run-tools\n") || r.log != nil {
					t.Errorf("log %q\n%s", r.log, r.out)
				}
				return
			}
			for i, id := range cc4IDs {
				want, failed := c.fail[id]
				if !failed && claims[i] != id+" PASS" || failed && (!strings.HasPrefix(claims[i], id+" FAIL ") || !strings.Contains(claims[i], want)) {
					t.Errorf("line %q, want %s with %q", claims[i], map[bool]string{false: "PASS", true: "FAIL"}[failed], want)
				}
			}
			if c.note != "" && !strings.Contains(r.out, "\n"+c.note+"\n") {
				t.Errorf("no line %q:\n%s", c.note, r.out)
			}
			if c.reads != 0 {
				// The look of cc2_click for the panel button is no press (#249).
				looks := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "uidrive list ") })
				reads, resumes := cc4Count(r.log, "/cc4-stop.json "), cc4Count(r.log, "Resume agent")-cc4Count(looks, "Resume agent")
				if resumes == 0 || reads != c.reads*resumes {
					t.Errorf("%d reads of cc4-stop for %d Resume presses, want %d each", reads, resumes, c.reads)
				}
			}
			cc4WantRun(t, r, dir)
			cc4WantMode(t, c.mode, dir, c.fail)
		})
	}
}

// cc4Count returns the count of the lines of a stub log that have the text.
func cc4Count(log []string, text string) int {
	n := 0
	for _, line := range log {
		if strings.Contains(line, text) {
			n++
		}
	}
	return n
}

// cc4Fails returns the FAIL text of each control id, the first six of cc4IDs, and the
// pairs that follow.
func cc4Fails(why string, pairs ...string) map[string]string {
	fail := map[string]string{}
	for _, id := range cc4IDs[:6] {
		fail[id] = why
	}
	for i := 0; i < len(pairs); i += 2 {
		fail[pairs[i]] = pairs[i+1]
	}
	return fail
}

// cc4WantRun checks what each run that reached the steps shares: END passed, the pid
// rule holds, three Chromes ran, and the presses of the three controls and of Resume came
// in the order of the parts. In the log, the one setup with no seed makes Profile 2, and
// the start of Profile 2 comes next, before the starts of Default, so it is the first
// normal start of the home and applies no variations seed (spec 12.1).
func cc4WantRun(t *testing.T, r cc2ScriptRun, dir string) {
	t.Helper()
	if !strings.Contains(r.out, "\nPASS END: ") {
		t.Errorf("END did not pass:\n%s", r.out)
	}
	if last := r.log[len(r.log)-1]; !strings.HasPrefix(last, "scratch stop --pass @"+filepath.Join(dir, "gate", "home")) {
		t.Errorf("last call %q, want stop --pass", last)
	}
	pids, _, presses := m1WantPidRule(t, r.log)
	// A setup with no seed by its profile, and a start by the first word of its profile.
	var order []string
	for _, line := range r.log {
		switch {
		case strings.HasPrefix(line, "scratch start "):
			order = append(order, strings.Join(strings.Fields(line)[1:4], " "))
		case strings.HasPrefix(line, "scratch setup ") && strings.Contains(line, " --no-seed"):
			_, profile, _ := strings.Cut(line, " --profile ")
			profile, _, _ = strings.Cut(profile, " --no-seed")
			order = append(order, "setup --no-seed "+profile)
		}
	}
	if want := []string{"setup --no-seed Profile 2", "start --profile Profile", "start --profile Default", "start --profile Default"}; len(pids) != 3 || !slices.Equal(order, want) {
		t.Errorf("pids %v, and the setups with no seed and the starts %q, want %q", pids, order, want)
	}
	stops := slices.DeleteFunc(slices.Clone(presses), func(p string) bool {
		return !strings.Contains(p, "Stop agent") && !strings.Contains(p, "Resume agent")
	})
	part := []string{"--role AXMenuItem --name Stop agent", "--role AXMenuItem --name Resume agent", "--role AXMenuItem --name Resume agent",
		"--role AXButton --name Stop agent", "--role AXButton --name Resume agent"}
	if want := slices.Concat(part, part); len(stops) < len(want) || !slices.Equal(stops[:len(want)], want) {
		t.Errorf("the Stop and Resume presses %q, want %q first", stops, want)
	}
	keys := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "uidrive key ") })
	if len(keys) < 3 || !slices.ContainsFunc(keys, func(line string) bool { return strings.HasSuffix(line, " ctrl+shift+s") }) {
		t.Errorf("keys %q, want ctrl+shift+s in each key part and each try", keys)
	}
	cc4WantSites(t, r, dir)
}

// cc4WantSites checks the part sites of both profile steps (#264). On Profile 2 the client
// cc4-allow runs, and the step clicks Always allow, between the bind and the first control
// part, and no seed starts a Chrome before it. On Default the seed runs on the Chrome of
// CC4-seed, the second Chrome, between its bind and its first control part, with --pid.
func cc4WantSites(t *testing.T, r cc2ScriptRun, dir string) {
	t.Helper()
	var printed []string
	for _, line := range r.log {
		if pid, ok := strings.CutPrefix(line, "printed "); ok {
			printed = append(printed, pid)
		}
	}
	if len(printed) < 2 {
		t.Fatalf("pids %q, want the Chromes of both profile steps", printed)
	}
	at := func(text string) int { return slices.IndexFunc(r.log, func(line string) bool { return strings.Contains(line, text) }) }
	between := func(text, after, before string) bool {
		i := at(text)
		return i > at(after) && at(after) >= 0 && i < at(before)
	}
	allow := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool {
		return !strings.HasPrefix(line, "uidrive click-on ") || !strings.HasSuffix(line, " --role AXButton --name Always allow")
	})
	// By m1stub.sh the third click exits 4, so the click of Always allow comes twice.
	if want := "uidrive click-on " + printed[0] + " --role AXButton --name Always allow"; !slices.Equal(allow, []string{want, want}) {
		t.Errorf("clicks of Always allow %q, want two on the Chrome of Profile 2", allow)
	}
	if !between("--name Always allow", "/cc4-noseed-bind.json ", "/cc4-noseed-menu-a.json ") ||
		!between("/cc4-noseed-allow.json -- "+filepath.Join(dir, "lba")+" mcp --client-name cc4-allow", "/cc4-noseed-bind.json ", "/cc4-noseed-menu-a.json ") {
		t.Errorf("the site prompt of Profile 2 is not answered between its bind and its menu part: %q", r.log)
	}
	seed := "gaterun seed --bin " + dir + " --port 43210 --pid " + printed[1]
	if seeds := slices.DeleteFunc(slices.Clone(r.log), func(l string) bool { return !strings.HasPrefix(l, "gaterun ") }); !slices.Equal(seeds, []string{seed}) {
		t.Errorf("seeds %q, want %q", seeds, seed)
	}
	if !between(seed, "/cc4-seed-bind.json ", "/cc4-seed-menu-a.json ") || !strings.Contains(r.out, "\nNOTE seed: uses Chrome "+printed[1]+"\n") {
		t.Errorf("the seed of Default is not between its bind and its menu part: %q", r.log)
	}
	ev := filepath.Join(dir, "gate", "out", "cc4", "noseed", "sites")
	for _, name := range []string{"allow.json", "allow.out"} {
		if _, err := os.Stat(filepath.Join(ev, name)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(ev, "fail.txt")); err == nil {
		t.Errorf("the part sites of Profile 2 failed: %s", cc2Read(t, filepath.Join(ev, "fail.txt")))
	}
}

// cc4WantMode checks the evidence of one mode: the folders that cc4verdict judged, the
// folder of the step T18 with its line, and the images for the image judge (cc4_shot_name
// in cc4.sh). Of a part whose line the mode fails with "the script:", the test checks
// only fail.txt. Each part takes its image before its Resume, so each image is there.
func cc4WantMode(t *testing.T, mode, dir string, fail map[string]string) {
	t.Helper()
	out := filepath.Join(dir, "gate", "out")
	ev := filepath.Join(out, "cc4")
	if line := cc2Read(t, filepath.Join(ev, m2.CC4T18, "verdict.txt")); !strings.HasPrefix(line, "T18 ") || strings.Count(line, "\n") != 1 {
		t.Errorf("t18/verdict.txt %q, want the one line T18", line)
	}
	var images []string
	for _, tag := range []string{"seed", "noseed"} {
		images = append(images, "t18-prompt-"+tag+".png")
		for _, name := range []string{m2.CC4PromptFile, m2.CC4BindFile} {
			if _, err := os.Stat(filepath.Join(ev, tag, "bind", name)); err != nil {
				t.Error(err)
			}
		}
		for _, control := range m2.CC4Controls {
			image := "cc4-" + tag + "-" + control + "-stopped.png"
			if tag+control == "seedpanel" {
				image = "a3-stopped.png"
			}
			images = append(images, image)
			files := m2.CC4ControlFiles
			if strings.HasPrefix(fail["CC4-"+control+"-"+tag], "the script:") {
				files = []string{"fail.txt"}
			}
			for _, name := range files {
				if _, err := os.Stat(filepath.Join(ev, tag, control, name)); err != nil {
					t.Error(err)
				}
			}
		}
	}
	for _, name := range images {
		if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
			t.Errorf("image %s: %v", name, err)
		}
	}
	tries, _ := filepath.Glob(filepath.Join(ev, "uc34", "try-*"))
	want := 1
	if mode == "cc4-press-late" {
		want = 2
	}
	if len(tries) != want {
		t.Errorf("tries %q, want %d", tries, want)
	}
}
