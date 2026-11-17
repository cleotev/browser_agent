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

// These tests run m2/cc2.sh with no Chrome: its syntax and rules, its dry forms, and its
// real path on testdata/m1stub.sh with the real cc2verdict. Gate step G1 is the first
// real run. The names here start with dlg, as in the script, because the cc2 helpers of
// this package belong to the CC2 of M1.

const dlgScript = "m2/cc2.sh"

// dlgSamples is the folder of the samples of the CC2 verdict. The stub server listens
// on port 43210, the port of the samples, so a stub run writes their calls.json.
var dlgSamples = filepath.Join("m2", "testdata", "cc2")

// dlgCopy writes a copy of cc2.sh with the pairs applied next to a copy of the frame,
// and returns its path.
func dlgCopy(t *testing.T, pairs ...string) string {
	t.Helper()
	frame := cc2Copy(t)
	body := cc2Read(t, dlgScript)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(body, pairs[i]) {
			t.Fatalf("cc2.sh has no %q", pairs[i])
		}
	}
	path := filepath.Join(filepath.Dir(frame), "m2", "cc2.sh")
	cc2Write(t, path, strings.NewReplacer(pairs...).Replace(body), 0o700)
	return path
}

// dlgLines returns the claim lines of an output.
func dlgLines(out string) []string {
	var lines []string
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "CC2 ") {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}
	return lines
}

func TestCC2ScriptSyntax(t *testing.T) {
	if out, err := exec.Command("/bin/bash", "-n", dlgScript).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := dlgCopy(t, "dlg_steps() {", "dlg_steps() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// TestCC2ScriptRule pins what a run cannot show. The frame owns the pid, uidrive, and
// each path of the scratch Chrome, and CC2 needs no window, so the script has no way to
// any of them. Its own functions start with dlg, so it replaces no cc2 function of the
// frame, and only m1_row and m1_at_exit, the two hooks of the frame.
func TestCC2ScriptRule(t *testing.T) {
	info, err := os.Stat(dlgScript)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
	text := cc2Read(t, dlgScript)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"\nset -eu\n",
		"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/../m1_chrome.sh\"\n",
		"\nM1_SECTIONS=dlg\n", "\nM1_SOFT=1 ", "\nM1_NOTE_MAX=800\n",
		"\nDLG_CLIENT=" + m2.CC2Client + " ",
		"\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || dlg_main \"$@\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	verdicts := 0
	for _, l := range lcShellCode(t, dlgScript) {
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
		if strings.Contains(l.text, `$("$M1_BIN/cc2verdict" `) {
			verdicts++
		}
	}
	if verdicts != 1 {
		t.Errorf("%d calls of cc2verdict, want 1", verdicts)
	}
	for _, m := range regexp.MustCompile(`(?m)^([a-z0-9_]+)\(\) \{`).FindAllStringSubmatch(text, -1) {
		if name := m[1]; !strings.HasPrefix(name, "dlg_") && name != "m1_row" && name != "m1_at_exit" {
			t.Errorf("function %s, want the dlg_ prefix or a hook of the frame", name)
		}
	}
}

// dlgWantDry checks the parts of a dry run that m1WantDryRun does not: the tool line, the
// calls of the client, and no claim line. The calls are those of the samples of the
// verdict, so the verdict finds each of its steps by its save name, and the answer to the
// confirm is the minimal payload of the claim. The real probe takes the list.
func dlgWantDry(t *testing.T, out string) {
	t.Helper()
	if !strings.Contains(out, "\nPREREQ tool cc2verdict: in M1_BIN, from make gate-run-tools\n") {
		t.Errorf("no PREREQ line for cc2verdict:\n%s", out)
	}
	if lines := dlgLines(out); len(lines) != 0 {
		t.Errorf("a dry run printed %q", lines)
	}
	if !strings.Contains(out, "\nCALLS "+m2.CC2Client+": lba mcp --client-name "+m2.CC2Client+": [") {
		t.Errorf("no CALLS line for lba mcp --client-name %s:\n%s", m2.CC2Client, out)
	}
	calls := cc5Calls(t, out, m2.CC2Client)
	line := out[strings.Index(out, "\nCALLS "+m2.CC2Client+": "):]
	list := strings.ReplaceAll(line[strings.Index(line, "["):strings.Index(line, "]\n")+1], "<port>", "43210")
	if want := cc2Read(t, filepath.Join(dlgSamples, "pass", m2.CC2CallsFile)); list+"\n" != want {
		t.Errorf("calls with port 43210\n%s\nwant the calls of the samples\n%s", list, want)
	}
	at := slices.IndexFunc(calls, func(c map[string]any) bool { return c["save"] == "ask_answer" })
	if at < 0 {
		t.Fatalf("no ask_answer in %v", calls)
	}
	if args := calls[at]["args"].(map[string]any); len(args) != 3 || args["action"] != "dialog" || args["accept"] != true || args["tab_id"] == nil {
		t.Errorf("the answer to the confirm sends %v, want only tab_id, action, and accept", args)
	}
	lists := t.TempDir()
	cc2Write(t, filepath.Join(lists, "calls.json"), list, 0o600)
	m1WantListsRun(t, lists, 1)
}

// TestCC2DryRun runs --dry-run with and without M1_BIN, and GATE_DRY_RUN=1 with no
// argument or one empty argument, which m1_main reads as a real run. Each form prints
// the same lines and runs no stub, so it starts no Chrome. Bad usage prints no claim line.
func TestCC2DryRun(t *testing.T) {
	t.Parallel()
	script, dir := dlgCopy(t), cc2Stubs(t, nil)
	want := ""
	for _, bin := range []string{"", dir} {
		r := m1WantDryRun(t, "", script, dir, bin, []string{"CC2", "END"})
		dlgWantDry(t, r.out)
		if want == "" {
			want = r.out
		}
	}
	for _, args := range []string{"", "''"} {
		r := m1RunScript(t, "", cc5GateDry(t, script, args), dir, "", dir)
		if r.code != 0 || r.out != want || r.log != nil {
			t.Errorf("GATE_DRY_RUN=1 with args %s: exit %d, log %q, output\n%s\nwant\n%s", args, r.code, r.log, r.out, want)
		}
	}
	r := m1RunScript(t, "", script, dir, "", dir, "--bogus")
	if r.code != 2 || len(dlgLines(r.out)) != 0 || r.log != nil || !strings.Contains(r.out, "usage: ") {
		t.Errorf("--bogus: exit %d, log %q\n%s", r.code, r.log, r.out)
	}
}

// dlgStubs returns the stubs of cc2Stubs with a ready browser and the files of one
// sample for the list calls: its probe output, the lines that the probe adds to the
// server log, and the lines that the daemon adds to the audit log. A verdict path is
// copied in as cc2verdict.
func dlgStubs(t *testing.T, verdict, sample string) string {
	t.Helper()
	dir := cc2Stubs(t, map[string][]string{"cc1-ready": {cc2Reply(1, cc1Status(t))}})
	for name, file := range map[string]string{"calls.lines": m2.CC2ProbeFile, "calls.requests": m2.CC2ServerFile, "calls.audit": m2.CC2AuditFile} {
		cc2Write(t, filepath.Join(dir, "canned", name), cc2Read(t, filepath.Join(dlgSamples, sample, file)), 0o600)
	}
	if verdict != "" {
		cc2Write(t, filepath.Join(dir, "cc2verdict"), cc2Read(t, verdict), 0o700)
	}
	return dir
}

// TestCC2StubRun runs the real path of the script on the stubs with the real cc2verdict:
// a PASS run, two broken cases of the claim, and a missing verdict tool. Each run ends
// with one CC2 line. The logs of an earlier step hold lines that would change the
// verdict, so the evidence must hold only the lines of this run.
func TestCC2StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc2verdict")
	if err != nil {
		t.Fatal(err)
	}
	// A slow click on Ask of the same client and ref, and a report of the confirm.
	earlierAudit := `{"event":"start","ts":1,"id":"OLD","client":"cc2-dialog","client_path":"/gate/bin/probe","tool":"act","url":"","args":{"action":"click","ref":"e2","tab_id":12}}
{"event":"end","ts":6,"id":"OLD","client":"cc2-dialog","client_path":"/gate/bin/probe","tool":"act","url":"","ms":5000,"code":"ok","method":"","masked":false,"cdp":null}
`
	earlierLog := `{"time":"2026-11-17T09:00:00Z","method":"GET","host":"127.0.0.1:43210","path":"/204?page=dialog&ev=confirm&v=true&n=3","sec_fetch_user":null,"sec_fetch_site":"same-origin","referer":null}
`
	for _, c := range []struct {
		name, sample string
		code         int
		last         string // The whole last line.
		noVerdict    bool
	}{
		{name: "pass", sample: "pass", code: 0, last: m2.CC2Pass},
		{name: "click timeout", sample: "click-timeout", code: 1, last: "CC2 FAIL the click on Ask ended with timeout"},
		{name: "no report", sample: "no-report", code: 1, last: "CC2 FAIL the server log has no page=dialog&ev=confirm&v=true"},
		{name: "no verdict tool", sample: "pass", code: 1, noVerdict: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tool := verdict
			if c.noVerdict {
				tool = ""
			}
			dir := dlgStubs(t, tool, c.sample)
			out, root := filepath.Join(dir, "gate", "out"), filepath.Join(dir, "gate", "root")
			cc2Write(t, filepath.Join(root, "state", "audit.jsonl"), earlierAudit, 0o600)
			cc2Write(t, filepath.Join(out, "server.log"), earlierLog, 0o600)
			r := m1RunScript(t, "", dlgCopy(t), dir, "", dir)
			lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
			last := lines[len(lines)-1]
			if claims := dlgLines(r.out); r.code != c.code || len(claims) != 1 || claims[0] != last {
				t.Fatalf("exit %d, claim lines %q, want %d and one claim line last\n%s", r.code, claims, c.code, r.out)
			}
			if c.noVerdict {
				want := "CC2 FAIL no tool " + dir + "/cc2verdict: run make gate-run-tools"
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
			dlgWantRun(t, r, dir, c.code == 0)
			dlgWantEvidence(t, dir, c.sample)
		})
	}
}

// dlgWantRun checks the calls of a run that reached step CC2: one Chrome of Default, a
// ready check, the one client with its name and no browser choice, no window action,
// and the stops: one for the step, one more for a failed step, and stop --pass for END.
func dlgWantRun(t *testing.T, r cc2ScriptRun, dir string, pass bool) {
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
		"probe --calls " + filepath.Join(out, "cc2", "calls.json") + " -- " + lba + " mcp --client-name " + m2.CC2Client,
	}
	if !slices.Equal(probes, wantProbes) {
		t.Errorf("probes:\n%q\nwant:\n%q", probes, wantProbes)
	}
	if pass && !strings.Contains(r.out, "\nPASS CC2: The click on Ask returned the confirm LBA-CONFIRM-1 in 412 ms, ") {
		t.Errorf("no PASS CC2 line with the time of the click:\n%s", r.out)
	}
}

// dlgWantEvidence checks the evidence folder: the list of the samples, the probe output,
// and of each log only the lines that this run added.
func dlgWantEvidence(t *testing.T, dir, sample string) {
	t.Helper()
	ev := filepath.Join(dir, "gate", "out", "cc2")
	for _, name := range []string{m2.CC2CallsFile, m2.CC2ProbeFile, m2.CC2AuditFile, m2.CC2ServerFile} {
		if got, want := cc2Read(t, filepath.Join(ev, name)), cc2Read(t, filepath.Join(dlgSamples, sample, name)); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
		}
	}
}
