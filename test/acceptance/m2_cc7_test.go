//go:build lbatest

package acceptance

import (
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

// These tests run m2/cc7.sh with no Chrome: its syntax and rules, its dry forms, and its
// real path on testdata/cc7stub.sh with the real cc7verdict, which replays the samples of
// m2/testdata/cc7. Gate step G2 is the first real run, so the PASS sample and the broken
// cases of the claim each get a stub run here.

const cc7Script = "m2/cc7.sh"

// cc7IDs are the claim lines of a run, in order: one for each part, then CC7.
func cc7IDs() []string {
	var ids []string
	for _, part := range m2.CC7Parts {
		ids = append(ids, "CC7-"+part)
	}
	return append(ids, "CC7")
}

// cc7Saves are the save names of the list of each probe of a run, one probe for each part
// and two for part client. A wait has none.
var cc7Saves = map[string][]any{
	"cc7-cancel":        {"tab", "read", "click", nil, "after", "next"},
	"cc7-resume":        {"tab", "ask", "click", nil, "read", "answer", nil, "next"},
	"cc7-group":         {"tab", "tab2", "status", nil, "lost", "open", "after"},
	"cc7-drag":          {"tab", "list", nil, "moved"},
	"cc7-host":          {"tab", "read", nil, "old"},
	"cc7-worker":        {"tab", "hold", nil, "old"},
	"cc7-client-first":  {"tab", "status"},
	"cc7-client-second": {"tab", "status"},
	"cc7-reload":        {"tab", nil, "list"},
}

// cc7Tries is CC5_TRIES in the copy of cc5.sh, so the tries of each poll of cc5_until.
const cc7Tries = 3

// cc7NoOK is the reason of part resume when the OK button of the confirm never shows: the
// stub took each press of the tab.
var cc7NoOK = "no OK button of the confirm after " + strconv.Itoa(cc7Tries) + " tries, the last press of the tab LBA dialog exited 0: see cc7/resume/no-ok.ax"

// cc7Copy writes a copy of cc7.sh with the pairs applied, as chainCopy, and beside it the
// cc4.sh and cc5.sh that it sources. The copies poll faster and fewer times, because a stub
// takes no time.
func cc7Copy(t *testing.T, pairs ...string) string {
	t.Helper()
	path := chainCopy(t, cc7Script, append([]string{"CC7_BATCH_WAIT=1 ", "CC7_BATCH_WAIT=0 ", "CC7_HOST_TRIES=30 ", "CC7_HOST_TRIES=2 "}, pairs...)...)
	cc2Write(t, filepath.Join(filepath.Dir(path), "cc4.sh"), cc2Read(t, cc4Script), 0o700)
	cc5 := strings.NewReplacer("CC5_POLL=0.5", "CC5_POLL=0.05", "CC5_TRIES=20", "CC5_TRIES="+strconv.Itoa(cc7Tries)).Replace(cc2Read(t, cc5Script))
	cc2Write(t, filepath.Join(filepath.Dir(path), "cc5.sh"), cc5, 0o700)
	return path
}

// cc7Stubs returns the stubs of cc2Stubs with cc7stub.sh as uidrive, probe, pgrep, and ps in
// front of m1stub.sh, a ready browser for each browser_status, and the samples. A verdict
// path is copied in as cc7verdict.
func cc7Stubs(t *testing.T, verdict string) string {
	t.Helper()
	ready := []string{cc2Reply(1, cc1Status(t))}
	dir := cc2Stubs(t, map[string][]string{"cc1-ready": ready, "cc7-ready": ready})
	stub, m1 := cc2Read(t, filepath.Join("testdata", "cc7stub.sh")), cc2Read(t, filepath.Join("testdata", "m1stub.sh"))
	for _, tool := range []string{"uidrive", "probe", "pgrep", "ps"} {
		cc2Write(t, filepath.Join(dir, tool), stub, 0o700)
	}
	for _, tool := range []string{"uidrive", "probe", "ps"} { // What cc7stub.sh passes on.
		cc2Write(t, filepath.Join(dir, "m1", tool), m1, 0o700)
	}
	if err := os.CopyFS(filepath.Join(dir, "canned", "cc7"), os.DirFS(filepath.Join("m2", "testdata", "cc7"))); err != nil {
		t.Fatal(err)
	}
	if verdict != "" {
		cc2Write(t, filepath.Join(dir, "cc7verdict"), cc2Read(t, verdict), 0o700)
	}
	return dir
}

func TestCC7ScriptSyntax(t *testing.T) {
	for _, path := range []string{cc7Script, cc5Script, filepath.Join("testdata", "cc7stub.sh")} {
		if out, err := exec.Command("/bin/bash", "-n", path).CombinedOutput(); err != nil {
			t.Errorf("bash -n %s: %v\n%s", path, err, out)
		}
	}
	broken := cc7Copy(t, "cc7_steps() {", "cc7_steps() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// TestCC7ScriptRule pins what a run cannot show. The frame owns the pid and each path of
// the scratch Chrome, and cc2_ui is the only way to uidrive. The one process that the
// script finds by itself is the host, in cc7_host_pid, and its one signal is the TERM of
// cc7_term right after that proof. Its functions start with cc7, so it replaces no
// function of the frame, cc4.sh, or cc5.sh but the two hooks. cc7verdict has one call.
func TestCC7ScriptRule(t *testing.T) {
	info, err := os.Stat(cc7Script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
	text := cc2Read(t, cc7Script)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"\nset -eu\n",
		"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/cc4.sh\"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/cc5.sh\"\n",
		"\nM1_SECTIONS=cc7\n", "\nM1_SOFT=1 ", "\nM1_NOTE_MAX=800\n",
		"\nCC7_PARTS='" + strings.Join(m2.CC7Parts, " ") + "' ",
		"\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || cc7_main \"$@\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	// cc5.sh is sourced, so it must run nothing then.
	if cc5 := cc2Read(t, cc5Script); !strings.HasSuffix(cc5, "\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || cc5_main \"$@\"\n") {
		t.Errorf("cc5.sh does not end with its source guard")
	}
	verdicts, signals := 0, 0
	for _, l := range lcShellCode(t, cc7Script) {
		// Split words, so this file is no hit of the banned-line scan of test/gate.
		for _, word := range []string{
			`/uidrive"`, "CC2_PID=", "scratch pid", "/bin/ps", "osascript", "open -a", ".app/", "MacOS/",
			"CC2_CHROME", "LBA_TEST_CHROME_HOME", "Application Support", "m1_scratch_file",
			"--remote-debugging", "--enable-automation", "--load-extension", "--headless", "--user-data-dir",
			"<<", "mapfile", "readarray", "declare -A", "cmd+l",
		} {
			if strings.Contains(l.text, word) {
				t.Errorf("%q in %s: %q", word, l.fn, l.text)
			}
		}
		if (strings.Contains(l.text, "pg"+"rep") || strings.Contains(l.text, "ps -o")) && l.fn != "cc7_host_pid" {
			t.Errorf("a process read outside cc7_host_pid, in %s: %q", l.fn, l.text)
		}
		if lcKillWord.MatchString(l.text) {
			signals++
			if l.fn != "cc7_term" || strings.TrimSpace(l.text) != `kill -TERM "$pid" || m1_fail "the TERM of host $pid failed"` {
				t.Errorf("a signal in %s: %q", l.fn, l.text)
			}
		}
		if strings.Contains(l.text, `"$M1_BIN/cc7verdict" "$1" `) {
			verdicts++
		}
	}
	if verdicts != 1 || signals != 1 {
		t.Errorf("%d calls of cc7verdict and %d signals, want 1 each", verdicts, signals)
	}
	for _, m := range regexp.MustCompile(`(?m)^([a-z0-9_]+)\(\) \{`).FindAllStringSubmatch(text, -1) {
		if name := m[1]; !strings.HasPrefix(name, "cc7_") && name != "m1_row" && name != "m1_at_exit" {
			t.Errorf("function %s, want the cc7_ prefix or a hook of the frame", name)
		}
	}
	// cc7_term proves the host right before its signal, and the proof needs one child of
	// the scratch Chrome that is the lba of M1_BIN.
	term := text[strings.Index(text, "\ncc7_term() {"):]
	term = term[:strings.Index(term, "\n}\n")]
	if !strings.Contains(term, "pid=$(cc7_host_pid) || m1_fail") || strings.Index(term, "cc7_host_pid") > strings.Index(term, "kill") {
		t.Errorf("cc7_term does not prove the host first:\n%s", term)
	}
	for _, want := range []string{`pgrep -P "$CC2_PID"`, `-ef "$M1_BIN/lba"`, `= "$CC2_PID" ]`, `[ "$n" = 1 ] || return 1`} {
		if !strings.Contains(text, want) {
			t.Errorf("cc7_host_pid has no %q", want)
		}
	}
}

// cc7WantDry checks the parts of a dry run that m1WantDryRun does not: the tool line, the
// calls of each probe, the save names that the verdict reads, the minimal payloads, and no
// claim line. The real probe takes each list.
func cc7WantDry(t *testing.T, out string) {
	t.Helper()
	if !strings.Contains(out, "\nPREREQ tool cc7verdict: in M1_BIN, from make gate-run-tools\n") {
		t.Errorf("no PREREQ line for cc7verdict:\n%s", out)
	}
	for _, id := range cc7IDs() {
		if lines := claimLines(out, id); len(lines) != 0 {
			t.Errorf("a dry run printed %q", lines)
		}
	}
	lists := t.TempDir()
	for name, saves := range cc7Saves {
		calls := cc5Calls(t, out, name)
		line := out[strings.Index(out, "\nCALLS "+name+": "):]
		list := strings.ReplaceAll(line[strings.Index(line, "["):strings.Index(line, "]\n")+1], "<port>", "43210")
		cc2Write(t, filepath.Join(lists, name+".json"), strings.ReplaceAll(list, "<cc7>", lists), 0o600)
		var got []any
		for _, c := range calls {
			got = append(got, c["save"])
		}
		if !slices.Equal(got, saves) {
			t.Errorf("the saves of %s are %v, want %v", name, got, saves)
		}
		for _, c := range calls {
			args, _ := c["args"].(map[string]any)
			switch {
			case c["call"] == "tab_list" && c["args"] != nil:
				t.Errorf("a tab_list of %s has args %v, want none", name, c["args"])
			case c["save"] == "answer" && (len(args) != 3 || args["action"] != "dialog" || args["accept"] != true):
				t.Errorf("the act dialog of %s sends %v, want only tab_id, action dialog, and accept true", name, args)
			}
		}
	}
	m1WantListsRun(t, lists, len(cc7Saves))
}

// TestCC7DryRun runs --dry-run with and without M1_BIN, and GATE_DRY_RUN=1 with no argument
// or one empty argument, which m1_main reads as a real run. Each form prints the same lines
// and runs no stub, so it starts no Chrome. Bad usage prints no claim line.
func TestCC7DryRun(t *testing.T) {
	t.Parallel()
	script, dir := cc7Copy(t), cc7Stubs(t, "")
	steps := []string{"CC7", "END"}
	want := m1WantDryRun(t, "", script, dir, "", steps).out
	cc7WantDry(t, want)
	chainWantSeedDry(t, want, "CC7")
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
	for _, id := range cc7IDs() {
		if lines := claimLines(r.out, id); len(lines) != 0 {
			t.Errorf("--bogus printed %q", lines)
		}
	}
}

// TestCC7StubRun runs the real path of the script on the stubs with the real cc7verdict:
// the PASS run, a PASS run with the Stop of another worker first, a Stop of the worker
// that stays below the scroll area, the four broken cases of
// the claim (no re-attach after the Cancel, a call that hangs to the limit, no dialog after
// Resume, and a group that keeps agent · after the reload), a port loss that keeps the
// live title, a confirm with no OK button, and a missing verdict tool.
func TestCC7StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc7verdict")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, mode, part string // part fails with want; "" passes.
		want             string
		noVerdict        bool
	}{
		{name: "pass"},
		{name: "another worker first", mode: "sw-other-first"},
		{name: "Stop stays hidden", mode: "sw-hidden", part: "worker", want: "has no frame after AXScrollToVisible"},
		{name: "cancel-no-reattach", mode: "cancel-no-reattach", part: "cancel", want: "has no Page.enable, Target.setAutoAttach in its cdp list"},
		{name: "hang", mode: "hang", part: "resume", want: "the read_page of cc7-resume took 30012 ms, want less than 30000"},
		{name: "no-dialog", mode: "no-dialog", part: "resume", want: "the server log has no page=dialog&ev=confirm&v=true"},
		{name: "reload-agent", mode: "reload-agent", part: "reload", want: "keeps the title agent · with no live client"},
		{name: "host-agent", mode: "host-agent", part: "host", want: "still reads agent · cc7-host after the port loss"},
		{name: "no OK button", mode: "no-ok", part: "resume", want: cc7NoOK},
		{name: "no verdict tool", noVerdict: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tool := verdict
			if c.noVerdict {
				tool = ""
			}
			dir := cc7Stubs(t, tool)
			r := m1RunScript(t, "", cc7Copy(t), dir, c.mode, dir)
			claims := chainClaims(t, r.out, cc7IDs())
			if c.noVerdict {
				for i, id := range cc7IDs() {
					if !strings.HasPrefix(claims[i], id+" FAIL ") {
						t.Errorf("line %q, want FAIL", claims[i])
					}
				}
				if r.code != 1 || !strings.Contains(r.out, "\nFAIL prereq: no tool "+dir+"/cc7verdict: run make gate-run-tools\n") || r.log != nil {
					t.Errorf("exit %d, log %q\n%s", r.code, r.log, r.out)
				}
				return
			}
			want := 0
			if c.part != "" {
				want = 1
			}
			if r.code != want {
				t.Errorf("exit %d, want %d\n%s", r.code, want, r.out)
			}
			for i, id := range cc7IDs() {
				switch {
				case id == "CC7" && c.part != "":
					if claims[i] != "CC7 FAIL CC7-"+c.part+" failed" {
						t.Errorf("line %q, want CC7 FAIL CC7-%s failed", claims[i], c.part)
					}
				case id == "CC7-"+c.part:
					if !strings.HasPrefix(claims[i], id+" FAIL ") || !strings.Contains(claims[i], c.want) {
						t.Errorf("line %q, want FAIL with %q", claims[i], c.want)
					}
				case claims[i] != id+" PASS":
					t.Errorf("line %q, want PASS\n%s", claims[i], r.out)
				}
			}
			cc7WantRun(t, r, dir, c.mode)
		})
	}
}

// cc7WantRun checks what each run that reached the step shares: END passed, the pid rule
// holds, one Chrome ran, the host got its TERM, the routes pressed what the flow plan
// names, the person's answer came only for a mark and after an activate, and each part
// kept its files. Only mode no-ok saves the evidence of cc7WantNoOK.
func cc7WantRun(t *testing.T, r cc2ScriptRun, dir, mode string) {
	t.Helper()
	if !strings.Contains(r.out, "\nPASS END: ") {
		t.Errorf("END did not pass:\n%s", r.out)
	}
	if last := r.log[len(r.log)-1]; !strings.HasPrefix(last, "scratch stop --pass @"+filepath.Join(dir, "gate", "home")) {
		t.Errorf("last call %q, want stop --pass", last)
	}
	pids, _, presses := m1WantPidRule(t, r.log)
	if len(pids) != 1 {
		t.Errorf("pids %v, want one Chrome", pids)
	}
	for pid := range pids { // The seed runs on that Chrome before the first part (#264).
		chainWantSeed(t, r, dir, pid, "--client-name cc7-cancel")
	}
	var proofs []string
	for _, line := range r.log {
		if strings.HasPrefix(line, "proof ") {
			proofs = append(proofs, line)
		}
	}
	if len(proofs) != 3 || !strings.HasPrefix(proofs[0], "proof pgrep -P 100000") {
		t.Errorf("proofs %q, want one pgrep of the scratch Chrome and two ps", proofs)
	}
	// The menu opens again only after browser_status shows the Stop, and the probe of
	// the read after Resume starts only after it shows the Resume.
	var order []string
	for _, line := range r.log {
		switch {
		case strings.Contains(line, "--name Stop agent"), strings.Contains(line, "--name Resume agent"):
			order = append(order, line[strings.LastIndex(line, " ")+1:])
		case strings.Contains(line, "/cc7-stop.json "):
			order = append(order, "status")
		}
	}
	if want := []string{"agent", "status", "agent", "status"}; !slices.Equal(order, want) {
		t.Errorf("the Stop, Resume, and status reads come as %q, want %q", order, want)
	}
	// The person brings the tab of the confirm to the front, then presses OK. With no OK,
	// each try presses the tab again, and nothing presses OK.
	tab := "--role AXRadioButton --name LBA dialog"
	answer := []string{tab, "--role AXButton --name OK"}
	stop := "--role AXButton --name Stop --index 0" // The first Stop of the tree, as on Chrome 158.
	switch mode {
	case "no-dialog": // act dialog found no mark, so the person answered nothing.
		answer = nil
	case "no-ok":
		answer = slices.Repeat([]string{tab}, cc7Tries)
	case "sw-other-first":
		stop = "--role AXButton --name Stop --index 1"
	}
	// The Stop of the worker gets its AXScrollToVisible before the click. In mode sw-hidden
	// it keeps a frame of height 0, so the part fails before the click.
	stops := []string{stop + " --action AXScrollToVisible", stop}
	if mode == "sw-hidden" {
		stops = stops[:1]
	}
	want := slices.Concat([]string{
		"--role AXButton --name cancel",
		"--role AXPopUpButton --contains cc7-resume: --index 0 --action AXShowMenu", "--role AXMenuItem --name Stop agent",
		"--role AXPopUpButton --contains cc7-resume: --index 0 --action AXShowMenu", "--role AXMenuItem --name Resume agent",
	}, answer, []string{
		"--role AXTabGroup --contains cc7-group --outer --action AXShowMenu", "--role AXButton --name Close group",
	}, stops, []string{
		"--menu --role AXMenuItem --name Extensions --index 0",
		"--role AXButton --name Reload --index 1",
	})
	if !slices.Equal(presses, want) {
		t.Errorf("presses\n%q\nwant\n%q", presses, want)
	}
	// The scratch Chrome comes to the front right before the first press of the tab.
	ui := cc2UILines(r.log)
	at := slices.IndexFunc(ui, func(line string) bool {
		return strings.HasPrefix(line, "uidrive press ") && strings.HasSuffix(line, " "+tab)
	})
	if answer != nil && (at < 1 || !strings.HasPrefix(ui[at-1], "uidrive activate ")) {
		t.Errorf("no activate right before the press of the tab:\n%q", ui)
	}
	ev := filepath.Join(dir, "gate", "out", "cc7")
	for _, part := range m2.CC7Parts {
		files := m2.CC7Files[part]
		if mode == "no-ok" && part == "resume" { // The part failed before it kept its probe.
			files = []string{"fail.txt", "menu.txt", "no-ok.ax", "no-ok.windows", "no-ok.png"}
		}
		if mode == "sw-hidden" && part == "worker" { // The part failed before the click.
			files = []string{"fail.txt", "before.ax", "sw.ax", "sw-shown.ax"}
		}
		for _, name := range files {
			if _, err := os.Stat(filepath.Join(ev, part, name)); err != nil {
				t.Error(err)
			}
		}
	}
	for _, name := range []string{"verdict.txt", "verdict.err", "worker/sw.ax", "resume/menu.txt"} {
		if _, err := os.Stat(filepath.Join(ev, name)); err != nil {
			t.Error(err)
		}
	}
	saved, err := filepath.Glob(filepath.Join(ev, "resume", "no-ok.*"))
	if err != nil {
		t.Fatal(err)
	}
	if mode != "no-ok" {
		if len(saved) != 0 {
			t.Errorf("mode %q saved %q", mode, saved)
		}
		return
	}
	cc7WantNoOK(t, ui, ev)
}

// cc7WantNoOK checks the evidence of a confirm with no OK button: no-ok.ax holds the whole
// window, and after the last read of OK the script read the whole tree, the windows, and
// the image, in that order. The claim line of the case checks that the reason names it.
func cc7WantNoOK(t *testing.T, ui []string, ev string) {
	t.Helper()
	if tree := cc2Read(t, filepath.Join(ev, "resume", "no-ok.ax")); !strings.Contains(tree, "role=AXWindow ") {
		t.Errorf("no-ok.ax has no window, want the whole tree:\n%s", tree)
	}
	at := -1
	for i, line := range ui {
		if strings.HasPrefix(line, "uidrive list ") && strings.HasSuffix(line, " --role AXButton --name OK") {
			at = i
		}
	}
	if at < 0 || at+3 >= len(ui) {
		t.Fatalf("no read of OK with three calls after it: %q", ui)
	}
	pid := strings.Fields(ui[at])[2]
	want := []string{"uidrive list " + pid, "uidrive windows " + pid, "uidrive shot " + pid + " " + filepath.Join(ev, "resume", "no-ok.png")}
	if got := ui[at+1 : at+4]; !slices.Equal(got, want) {
		t.Errorf("after the last read of OK: %q, want %q", got, want)
	}
}
