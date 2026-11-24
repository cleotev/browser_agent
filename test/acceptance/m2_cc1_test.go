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

// These tests run m2/cc1.sh with no Chrome: its syntax and rules, its dry forms, and its
// real path on testdata/m1stub.sh with the real cc1verdict. Gate step G1 is the first
// real run. The names here start with inp, as in the script, because the cc1 helpers of
// this package belong to the CC1 of M1.

const inpScript = "m2/cc1.sh"

// inpSamples is the folder of the samples of the CC1 verdict. The stub server listens
// on port 43210, the port of the samples, so a stub run writes their calls.json.
var inpSamples = filepath.Join("m2", "testdata", "cc1")

func TestCC1ScriptSyntax(t *testing.T) {
	if out, err := exec.Command("/bin/bash", "-n", inpScript).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := chainCopy(t, inpScript, "inp_steps() {", "inp_steps() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// TestCC1ScriptRule pins what a run cannot show. The frame owns the pid, uidrive, and
// each path of the scratch Chrome, and CC1 needs no window, so the script must not use
// any of them. Its own functions start with inp, so it replaces no cc1 or cc2 function
// of the frame, and only m1_row and m1_at_exit, the two hooks of the frame.
func TestCC1ScriptRule(t *testing.T) {
	info, err := os.Stat(inpScript)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
	text := cc2Read(t, inpScript)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"\nset -eu\n",
		"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/../m1_chrome.sh\"\n",
		"\nM1_SECTIONS=inp\n", "\nM1_SOFT=1 ", "\nM1_NOTE_MAX=800\n",
		"\nINP_CLIENT=" + m2.CC1Client + " ",
		"\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || inp_main \"$@\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	verdicts := 0
	for _, l := range lcShellCode(t, inpScript) {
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
		if strings.Contains(l.text, `$("$M1_BIN/cc1verdict" `) {
			verdicts++
		}
	}
	if verdicts != 1 {
		t.Errorf("%d calls of cc1verdict, want 1", verdicts)
	}
	for _, m := range regexp.MustCompile(`(?m)^([a-z0-9_]+)\(\) \{`).FindAllStringSubmatch(text, -1) {
		if name := m[1]; !strings.HasPrefix(name, "inp_") && name != "m1_row" && name != "m1_at_exit" {
			t.Errorf("function %s, want the inp_ prefix or a hook of the frame", name)
		}
	}
}

// inpWantDry checks the parts of a dry run that m1WantDryRun does not: the tool line,
// the calls of the client, and no claim line. The calls are those of the samples of the
// verdict, so the verdict finds each of its steps by its save name. The click sends only
// tab_id, action, and ref, the minimal payload of the claim, and the chord sends key a
// with the modifiers ["Meta"]. The real probe takes the list.
func inpWantDry(t *testing.T, out string) {
	t.Helper()
	if !strings.Contains(out, "\nPREREQ tool cc1verdict: in M1_BIN, from make gate-run-tools\n") {
		t.Errorf("no PREREQ line for cc1verdict:\n%s", out)
	}
	if lines := claimLines(out, "CC1"); len(lines) != 0 {
		t.Errorf("a dry run printed %q", lines)
	}
	if !strings.Contains(out, "\nCALLS "+m2.CC1Client+": lba mcp --client-name "+m2.CC1Client+": [") {
		t.Errorf("no CALLS line for lba mcp --client-name %s:\n%s", m2.CC1Client, out)
	}
	calls := cc5Calls(t, out, m2.CC1Client)
	line := out[strings.Index(out, "\nCALLS "+m2.CC1Client+": "):]
	list := strings.ReplaceAll(line[strings.Index(line, "["):strings.Index(line, "]\n")+1], "<port>", "43210")
	if want := cc2Read(t, filepath.Join(inpSamples, "pass", m2.CC1CallsFile)); list+"\n" != want {
		t.Errorf("calls with port 43210\n%s\nwant the calls of the samples\n%s", list, want)
	}
	args := func(save string) map[string]any {
		at := slices.IndexFunc(calls, func(c map[string]any) bool { return c["save"] == save })
		if at < 0 {
			t.Fatalf("no %s in %v", save, calls)
		}
		return calls[at]["args"].(map[string]any)
	}
	if a := args("press"); len(a) != 3 || a["action"] != "click" || a["ref"] != "$read_press.page.items.0.ref" || a["tab_id"] == nil {
		t.Errorf("the click sends %v, want only tab_id, action, and a ref of read_page", a)
	}
	if a := args("chord"); a["action"] != "key" || a["key"] != "a" || !slices.Equal(a["modifiers"].([]any), []any{"Meta"}) {
		t.Errorf("the chord sends %v, want key a with the modifiers [Meta]", a)
	}
	lists := t.TempDir()
	cc2Write(t, filepath.Join(lists, "calls.json"), list, 0o600)
	m1WantListsRun(t, lists, 1)
}

// TestCC1DryRun runs --dry-run with and without M1_BIN, and GATE_DRY_RUN=1 with no
// argument or one empty argument, which m1_main reads as a real run. Each form prints
// the same lines and runs no stub, so it starts no Chrome. Bad usage prints no claim line.
func TestCC1DryRun(t *testing.T) {
	t.Parallel()
	script, dir := chainCopy(t, inpScript), cc2Stubs(t, nil)
	want := m1WantDryRun(t, "", script, dir, "", []string{"CC1", "END"}).out
	inpWantDry(t, want)
	chainWantSeedDry(t, want, "CC1")
	if r := m1WantDryRun(t, "", script, dir, dir, []string{"CC1", "END"}); r.out != want {
		t.Errorf("M1_BIN set: output\n%s\nwant\n%s", r.out, want)
	}
	for _, args := range []string{"", "''"} {
		r := m1RunScript(t, "", cc5GateDry(t, script, args), dir, "", dir)
		if r.code != 0 || r.out != want || r.log != nil {
			t.Errorf("GATE_DRY_RUN=1 with args %s: exit %d, log %q, output\n%s\nwant\n%s", args, r.code, r.log, r.out, want)
		}
	}
	r := m1RunScript(t, "", script, dir, "", dir, "--bogus")
	if r.code != 2 || len(claimLines(r.out, "CC1")) != 0 || r.log != nil || !strings.Contains(r.out, "usage: ") {
		t.Errorf("--bogus: exit %d, log %q\n%s", r.code, r.log, r.out)
	}
}

// inpStubs returns the stubs of cc2Stubs with a ready browser and the files of one
// sample for the list calls: its probe output, the lines that the probe adds to the
// server log, and the lines that the daemon adds to the audit log. A verdict path is
// copied in as cc1verdict.
func inpStubs(t *testing.T, verdict, sample string) string {
	t.Helper()
	dir := cc2Stubs(t, map[string][]string{"cc1-ready": {cc2Reply(1, cc1Status(t))}})
	for name, file := range map[string]string{"calls.lines": m2.CC1ProbeFile, "calls.requests": m2.CC1ServerFile, "calls.audit": m2.CC1AuditFile} {
		cc2Write(t, filepath.Join(dir, "canned", name), cc2Read(t, filepath.Join(inpSamples, sample, file)), 0o600)
	}
	if verdict != "" {
		cc2Write(t, filepath.Join(dir, "cc1verdict"), cc2Read(t, verdict), 0o700)
	}
	return dir
}

// TestCC1StubRun runs the real path of the script on the stubs with the real cc1verdict:
// a PASS run, each FAIL sample, and a missing verdict tool. Each run ends with one CC1
// line. The logs of an earlier step hold lines that would change the verdict, so the
// evidence must hold only the lines of this run.
func TestCC1StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc1verdict")
	if err != nil {
		t.Fatal(err)
	}
	// An earlier type in Password of the same client and ref with the text in clear and
	// no mask, and an untrusted key on the password field.
	earlierAudit := `{"event":"start","ts":1,"id":"OLD","client":"cc1-input","client_path":"/gate/bin/probe","tool":"act","url":"","args":{"action":"type","ref":"e8","tab_id":12,"text":"x"}}
{"event":"end","ts":2,"id":"OLD","client":"cc1-input","client_path":"/gate/bin/probe","tool":"act","url":"","ms":10,"code":"ok","method":"","masked":false,"cdp":null}
`
	earlierLog := `{"time":"2026-11-17T09:00:00Z","method":"GET","host":"127.0.0.1:43210","path":"/204?page=click&ev=keydown&id=password&trusted=false&key=x&mods=&n=3","sec_fetch_user":null,"sec_fetch_site":"same-origin","referer":null}
`
	for _, c := range []struct {
		name, sample string
		code         int
		last         string // The whole last line.
		noVerdict    bool
	}{
		{name: "pass", sample: "pass", code: 0, last: m2.CC1Pass},
		{name: "untrusted", sample: "untrusted", code: 1,
			last: "CC1 FAIL the server log has events with trusted other than true: mousedown of press, mouseup of press, click of press"},
		{name: "no event", sample: "no-event", code: 1, last: "CC1 FAIL the server log has no mousedown, mouseup, click from page=click for the button id press"},
		{name: "password key", sample: "password-key", code: 1,
			last: "CC1 FAIL the server log has events of the password field (id password): keydown, input, keyup"},
		{name: "no chord", sample: "no-chord", code: 1,
			last: "CC1 FAIL the server log has no page=click&ev=input&id=name&v=LBA-CHORD-1, so Meta+A did not select all of LBA-TYPED-1"},
		{name: "no verdict tool", sample: "pass", code: 1, noVerdict: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tool := verdict
			if c.noVerdict {
				tool = ""
			}
			dir := inpStubs(t, tool, c.sample)
			out, root := filepath.Join(dir, "gate", "out"), filepath.Join(dir, "gate", "root")
			cc2Write(t, filepath.Join(root, "state", "audit.jsonl"), earlierAudit, 0o600)
			cc2Write(t, filepath.Join(out, "server.log"), earlierLog, 0o600)
			r := m1RunScript(t, "", chainCopy(t, inpScript, "INP_POLL=0.25", "INP_POLL=0.01", "INP_TRIES=40", "INP_TRIES=3"), dir, "", dir)
			lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
			last := lines[len(lines)-1]
			if claims := claimLines(r.out, "CC1"); r.code != c.code || len(claims) != 1 || claims[0] != last {
				t.Fatalf("exit %d, claim lines %q, want %d and one claim line last\n%s", r.code, claims, c.code, r.out)
			}
			if c.noVerdict {
				want := "CC1 FAIL no tool " + dir + "/cc1verdict: run make gate-run-tools"
				if last != want || !strings.Contains(r.out, "\nFAIL prereq: ") || r.log != nil {
					t.Errorf("last line %q, want %q, log %q\n%s", last, want, r.log, r.out)
				}
				return
			}
			if last != c.last {
				t.Errorf("last line %q, want %q", last, c.last)
			}
			// The wait for the reports of the last type ends at once when they are in
			// the log, and only the sample with no input of LBA-CHORD-1 misses them.
			if missed := strings.Contains(r.out, "\nNOTE CC1: no input of LBA-CHORD-1 and its last keyup in the server log "); missed != (c.sample == "no-chord") {
				t.Errorf("a missed wait %t, want %t\n%s", missed, c.sample == "no-chord", r.out)
			}
			if !strings.Contains(r.out, "\nPASS END: ") {
				t.Errorf("END did not pass:\n%s", r.out)
			}
			inpWantRun(t, r, dir, c.code == 0)
			inpWantEvidence(t, dir, c.sample)
		})
	}
}

// inpWantRun checks the calls of a run that reached step CC1: one Chrome of Default, a
// ready check, the seed on that Chrome (#264), the one client with its name and no browser
// choice, no window action, and the stops: one for the step, one more for a failed step,
// and stop --pass for END.
func inpWantRun(t *testing.T, r cc2ScriptRun, dir string, pass bool) {
	t.Helper()
	pids, stops, presses := m1WantPidRule(t, r.log)
	starts := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "scratch start ") })
	if len(pids) != 1 || len(starts) != 1 || !strings.HasPrefix(starts[0], "scratch start --profile Default --owner ") {
		t.Errorf("pids %v and starts %q, want one Chrome of Default", pids, starts)
	}
	home := " @" + filepath.Join(dir, "gate", "home")
	wantStops := []string{"stop" + home, "stop" + home, "stop --pass" + home}
	if pass {
		wantStops = slices.Delete(wantStops, 1, 2)
	}
	if !slices.Equal(stops, wantStops) {
		t.Errorf("stops %q, want %q", stops, wantStops)
	}
	if ui := slices.DeleteFunc(cc2UILines(r.log), func(line string) bool { return line == "uidrive check" }); len(ui) != 0 || len(presses) != 0 {
		t.Errorf("window actions %q", ui)
	}
	out, lba := filepath.Join(dir, "gate", "out"), filepath.Join(dir, "lba")
	probes := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "probe ") })
	wantProbes := []string{
		"probe --calls " + filepath.Join(out, "cc1-ready.json") + " -- " + lba + " mcp",
		"probe --calls " + filepath.Join(out, "cc1", "calls.json") + " -- " + lba + " mcp --client-name " + m2.CC1Client,
	}
	if !slices.Equal(probes, wantProbes) {
		t.Errorf("probes:\n%q\nwant:\n%q", probes, wantProbes)
	}
	for pid := range pids {
		chainWantSeed(t, r, dir, pid, "--client-name "+m2.CC1Client)
	}
	if pass && !strings.Contains(r.out, "\nPASS CC1: The click on Press me gave trusted mousedown, mouseup, and click. ") {
		t.Errorf("no PASS CC1 line:\n%s", r.out)
	}
}

// inpWantEvidence checks the evidence folder: the list of the samples, the probe
// output, and of each log only the lines that this run added.
func inpWantEvidence(t *testing.T, dir, sample string) {
	t.Helper()
	ev := filepath.Join(dir, "gate", "out", "cc1")
	for _, name := range []string{m2.CC1CallsFile, m2.CC1ProbeFile, m2.CC1AuditFile, m2.CC1ServerFile} {
		if got, want := cc2Read(t, filepath.Join(ev, name)), cc2Read(t, filepath.Join(inpSamples, sample, name)); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
		}
	}
}
