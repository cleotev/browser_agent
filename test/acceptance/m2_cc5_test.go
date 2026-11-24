//go:build lbatest

package acceptance

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// These tests run m2/cc5.sh with no Chrome: its syntax and rules, its dry runs, and its
// real path on testdata/cc5stub.sh with the real cc5verdict. G2 is the first real run, so
// each broken case of the claim and each failure of the route gets a stub run here.

const cc5Script = "m2/cc5.sh"

// chainCopy writes a copy of a chain script of m2 with the pairs applied next to a copy
// of the frame, and returns its path. Each old string of the pairs must be in the script.
func chainCopy(t *testing.T, script string, pairs ...string) string {
	t.Helper()
	frame := cc2Copy(t)
	body := cc2Read(t, script)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(body, pairs[i]) {
			t.Fatalf("%s has no %q", script, pairs[i])
		}
	}
	path := filepath.Join(filepath.Dir(frame), "m2", filepath.Base(script))
	cc2Write(t, path, strings.NewReplacer(pairs...).Replace(body), 0o700)
	return path
}

// claimLines returns the lines of an output that start with the claim id and a space.
func claimLines(out, id string) []string {
	var lines []string
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, id+" ") {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}
	return lines
}

// chainSeedDry is the SEED line of the dry run of a chain script that seeds (#264). A chain
// run has no record before its first call on a page, so its seed runs on the Chrome of the
// step with --pid, and the daemon of the verb gets no --profile (cc1_seed).
const chainSeedDry = "SEED gaterun seed --bin <bin> --port <port> --pid <pid>"

// chainWantSeedDry checks that a dry run has the one SEED line of the seed, right before the
// STEP line of the step that runs it.
func chainWantSeedDry(t *testing.T, out, step string) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if at := slices.Index(lines, chainSeedDry); at < 0 || at+1 >= len(lines) || !strings.HasPrefix(lines[at+1], "STEP "+step+": ") ||
		len(claimLines(out, "SEED")) != 1 {
		t.Errorf("want the one line %q right before the step %s:\n%s", chainSeedDry, step, out)
	}
}

// chainWantSeed checks the one seed of a stub run of a chain script: gaterun seed with the
// pid of the Chrome of the step, after its ready check and before the first probe whose
// line has next, and the lines of the verb in the output (#264).
func chainWantSeed(t *testing.T, r cc2ScriptRun, dir, pid, next string) {
	t.Helper()
	want := "gaterun seed --bin " + dir + " --port 43210 --pid " + pid
	if seeds := slices.DeleteFunc(slices.Clone(r.log), func(l string) bool { return !strings.HasPrefix(l, "gaterun ") }); !slices.Equal(seeds, []string{want}) {
		t.Errorf("seeds %q, want %q", seeds, want)
	}
	at := slices.Index(r.log, want)
	ready := slices.IndexFunc(r.log, func(l string) bool { return strings.HasPrefix(l, "probe ") && strings.Contains(l, "/cc1-ready.json ") })
	first := slices.IndexFunc(r.log, func(l string) bool { return strings.HasPrefix(l, "probe ") && strings.Contains(l, next) })
	if at < 0 || ready < 0 || first < 0 || ready > at || at > first {
		t.Errorf("the seed is not after the ready check and before %q: %q", next, r.log)
	}
	if !strings.Contains(r.out, "\nNOTE seed: uses Chrome "+pid+"\nSEED 127.0.0.1:43210 answered\n") {
		t.Errorf("no lines of the seed in the output:\n%s", r.out)
	}
}

// chainClaims returns the claim lines of a run of a chain script, which must be the last
// lines, one for each id in order.
func chainClaims(t *testing.T, out string, ids []string) []string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) < len(ids) {
		t.Fatalf("%d lines, want the %d claim lines last:\n%s", len(lines), len(ids), out)
	}
	claims := lines[len(lines)-len(ids):]
	for i, id := range ids {
		if !strings.HasPrefix(claims[i], id+" PASS") && !strings.HasPrefix(claims[i], id+" FAIL ") || len(claimLines(out, id)) != 1 {
			t.Fatalf("claim line %d is %q, want one line of %s:\n%s", i, claims[i], id, out)
		}
	}
	return claims
}

// cc5Copy writes a copy of cc5.sh with the pairs applied, as chainCopy. The copy polls
// faster and fewer times, because a stub takes no time.
func cc5Copy(t *testing.T, pairs ...string) string {
	t.Helper()
	return chainCopy(t, cc5Script, append([]string{"CC5_POLL=0.5", "CC5_POLL=0.1", "CC5_BATCH_WAIT=1", "CC5_BATCH_WAIT=0", "CC5_TRIES=20", "CC5_TRIES=5"}, pairs...)...)
}

// cc5Stubs returns the stubs of cc2Stubs with cc5stub.sh as uidrive and probe in front of
// m1stub.sh, and a window with rows. A verdict path is copied in as cc5verdict.
func cc5Stubs(t *testing.T, verdict string) string {
	t.Helper()
	dir := cc2Stubs(t, map[string][]string{"cc1-ready": {cc2Reply(1, cc1Status(t))}})
	stub, m1 := cc2Read(t, filepath.Join("testdata", "cc5stub.sh")), cc2Read(t, filepath.Join("testdata", "m1stub.sh"))
	for _, tool := range []string{"uidrive", "probe"} {
		cc2Write(t, filepath.Join(dir, tool), stub, 0o700)
		cc2Write(t, filepath.Join(dir, "m1", tool), m1, 0o700)
	}
	cc2Write(t, filepath.Join(dir, "canned", "ax"), `[1] role=AXWindow depth=1 AXTitle="LBA text"
[2] role=AXTabGroup depth=5 AXDescription=" group disconnected · cc5-bravo - 1 Tab" frame=10,20,30,40
[3] role=AXRadioButton depth=6 AXTitle="LBA text" frame=50,20,200,30
`, 0o600)
	if verdict != "" {
		cc2Write(t, filepath.Join(dir, "cc5verdict"), cc2Read(t, verdict), 0o700)
	}
	return dir
}

// cc5GateDry returns a wrapper that runs the script with GATE_DRY_RUN=1 and the shell
// words args, for example an empty pair of quotes for one empty argument. m1RunScript
// drops an outer GATE_DRY_RUN, so the wrapper sets it.
func cc5GateDry(t *testing.T, script, args string) string {
	t.Helper()
	wrapper := filepath.Join(t.TempDir(), "gate-dry.sh")
	cc2Write(t, wrapper, fmt.Sprintf("GATE_DRY_RUN=1 exec /bin/bash '%s' %s\n", script, args), 0o700)
	return wrapper
}

// cc5Calls returns the calls of one CALLS line of a dry run. The list starts at the first [.
func cc5Calls(t *testing.T, out, name string) []map[string]any {
	t.Helper()
	for line := range strings.Lines(out) {
		if !strings.HasPrefix(line, "CALLS "+name+": ") {
			continue
		}
		var calls []map[string]any
		if err := json.Unmarshal([]byte(line[strings.Index(line, "["):]), &calls); err != nil {
			t.Fatalf("CALLS %s: %v in %q", name, err, line)
		}
		return calls
	}
	t.Fatalf("no CALLS line for %s:\n%s", name, out)
	return nil
}

// cc5WantOpen fails unless a call is a tab_open of the page.
func cc5WantOpen(t *testing.T, call map[string]any, page string) {
	t.Helper()
	args, _ := call["args"].(map[string]any)
	if url, _ := args["url"].(string); call["call"] != "tab_open" || !strings.HasSuffix(url, "/"+page) || len(call) != 3 {
		t.Errorf("call %v, want a tab_open of %s", call, page)
	}
}

// cc5WantDry checks the parts of a dry run that m1WantDryRun does not: the calls of both
// clients, the tool line, and no claim line.
func cc5WantDry(t *testing.T, out string) {
	t.Helper()
	a := cc5Calls(t, out, "cc5-a")
	if len(a) != 4 {
		t.Fatalf("calls of A %v, want 4", a)
	}
	cc5WantOpen(t, a[0], "state.html")
	cc5WantOpen(t, a[1], "hidden.html")
	if a[2]["wait_file"] != "<out>/cc5-a.go" {
		t.Errorf("step 3 of A %v, want the wait on cc5-a.go", a[2])
	}
	// The minimal payload of the claim: tab_list with no args.
	if _, args := a[3]["args"]; a[3]["call"] != "tab_list" || args {
		t.Errorf("step 4 of A %v, want tab_list with no args", a[3])
	}
	if b := cc5Calls(t, out, "cc5-b"); len(b) != 1 {
		t.Errorf("calls of B %v, want one tab_open", b)
	} else {
		cc5WantOpen(t, b[0], "text.html")
	}
	if !strings.Contains(out, "\nPREREQ tool cc5verdict: ") {
		t.Errorf("no PREREQ line for cc5verdict:\n%s", out)
	}
	if lines := claimLines(out, "CC5"); len(lines) != 0 {
		t.Errorf("a dry run printed %q", lines)
	}
}

func TestCC5ScriptSyntax(t *testing.T) {
	for _, path := range []string{cc5Script, filepath.Join("testdata", "cc5stub.sh")} {
		if out, err := exec.Command("/bin/bash", "-n", path).CombinedOutput(); err != nil {
			t.Errorf("bash -n %s: %v\n%s", path, err, out)
		}
	}
	broken := cc5Copy(t, "cc5_steps() {", "cc5_steps() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

func TestCC5ScriptExecutable(t *testing.T) {
	info, err := os.Stat(cc5Script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
}

// TestCC5ScriptRule pins what a run cannot show: the script has no way to a pid, to
// Chrome, or to a file of Chrome but the ones of the frame, and it picks no row by index.
func TestCC5ScriptRule(t *testing.T) {
	code := lcShellCode(t, cc5Script)
	// Split words, so this file is no hit of the banned-line scan of test/gate.
	banned := []string{"CC2_PID=", `/uidrive"`, "scratch pid", "pg" + "rep", "/bin/ps", "osascript", "open -a", ".app/", "MacOS/",
		"CC2_CHROME", "LBA_TEST_CHROME_HOME", "Application Support", "m1_scratch_file", "--index"}
	presses, readers, verdicts := 0, 0, 0
	for _, l := range code {
		for _, word := range banned {
			if strings.Contains(l.text, word) {
				t.Errorf("%q in %s: %q", word, l.fn, l.text)
			}
		}
		if lcKillWord.MatchString(l.text) {
			t.Errorf("a signal in %s: %q", l.fn, l.text)
		}
		line := strings.TrimSpace(l.text)
		// The header press goes through cc5_header, which adds --outer (#205). Its verb
		// is a word of the call, so a call with another verb would hide an input here.
		if strings.HasPrefix(line, "cc2_ui press ") || strings.HasPrefix(line, "cc5_header press ") {
			presses++
		}
		if strings.HasPrefix(line, "cc5_header ") && !strings.HasPrefix(line, "cc5_header press ") && !strings.HasPrefix(line, "cc5_header list ") {
			t.Errorf("cc5_header with a verb other than press or list in %s: %q", l.fn, l.text)
		}
		// The same reader as ui_seen of G3, which a test of lifecycle_effect_test.go ties
		// to the text of uidrive.
		if line == lcNoMatchReader {
			readers++
		}
		if strings.Contains(line, `$("$M1_BIN/cc5verdict" `) {
			verdicts++
		}
	}
	if presses != 2 {
		t.Errorf("%d press lines, want the header and Close group", presses)
	}
	if readers != 1 {
		t.Errorf("%d readers of a no match, want the one in cc5_absent", readers)
	}
	if verdicts != 1 {
		t.Errorf("%d calls of cc5verdict, want 1", verdicts)
	}
}

func TestCC5DryRun(t *testing.T) {
	t.Parallel()
	script, dir := cc5Copy(t), cc5Stubs(t, "")
	for _, bin := range []string{"", dir} {
		out := m1WantDryRun(t, "", script, dir, bin, []string{"CC5", "END"}).out
		cc5WantDry(t, out)
		chainWantSeedDry(t, out, "CC5")
	}
}

// GATE_DRY_RUN=1 with no argument, or with one empty argument, which m1_main reads as a
// real run, is the same dry run. An outer GATE_DRY_RUN reaches no other test, because
// m1RunScript drops it.
func TestCC5GateDryRun(t *testing.T) {
	t.Parallel()
	script, dir := cc5Copy(t), cc5Stubs(t, "")
	want := m1RunScript(t, "", script, dir, "", dir, "--dry-run")
	for _, args := range []string{"", "''"} {
		r := m1RunScript(t, "", cc5GateDry(t, script, args), dir, "", dir)
		if r.code != 0 || r.out != want.out || r.log != nil {
			t.Errorf("args %s: exit %d, log %q, output\n%s\nwant\n%s", args, r.code, r.log, r.out, want.out)
		}
		cc5WantDry(t, r.out)
	}
}

// TestCC5StubRun runs the real path of the script on the stubs: the PASS run, the right
// click of the route, the two broken cases of the claim, three routes with no proof, and a
// missing verdict tool. Each run ends with one CC5 line. Each stub header has a copy
// inside it, as on Chrome 158, so only a press with --outer passes.
func TestCC5StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc5verdict")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, mode string
		code       int
		want       string // In the last line.
		noVerdict  bool
	}{
		{name: "pass", code: 0, want: "CC5 PASS"},
		{name: "menu by click", mode: "cc5-menu-by-click", code: 0, want: "CC5 PASS"},
		{name: "events empty", mode: "cc5-events-empty", code: 1, want: "events: []"},
		{name: "title stays", mode: "cc5-title-stays", code: 1, want: "agent · cc5-bravo"},
		{name: "route fails", mode: "cc5-route-fails", code: 1, want: "header route did not close the group of cc5-alpha (AXShowMenu exited 1)"},
		// A press that stops names its exit, so the reason is never empty (#205).
		{name: "the header press exits 5", mode: "cc5-press-many", code: 1, want: "header route did not close the group of cc5-alpha (AXShowMenu exited 5)"},
		// A closed strip read in 2 nodes does not count as gone.
		{name: "dark tree", mode: "cc5-dark", code: 1, want: "header route"},
		{name: "no verdict tool", code: 1, want: "CC5 FAIL no tool ", noVerdict: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tool := verdict
			if c.noVerdict {
				tool = ""
			}
			dir := cc5Stubs(t, tool)
			r := m1RunScript(t, "", cc5Copy(t), dir, c.mode, dir)
			lines := strings.Split(strings.TrimRight(r.out, "\n"), "\n")
			last := lines[len(lines)-1]
			if r.code != c.code || !strings.HasPrefix(last, "CC5 ") || !strings.Contains(last, c.want) {
				t.Fatalf("exit %d, last line %q, want %d and %q\n%s", r.code, last, c.code, c.want, r.out)
			}
			if got := claimLines(r.out, "CC5"); len(got) != 1 {
				t.Errorf("claim lines %q, want one", got)
			}
			if c.noVerdict {
				if !strings.Contains(last, "cc5verdict") || !strings.Contains(r.out, "FAIL prereq: ") || r.log != nil {
					t.Errorf("log %q\n%s", r.log, r.out)
				}
				return
			}
			cc5WantRun(t, r, dir, c.mode)
			cc5WantMode(t, c.mode, r, dir)
		})
	}
}

// cc5WantRun checks what each run that reached step CC5 shares: END passed, the last call
// is stop --pass, the pid rule holds with only the presses of the route: the outer node of
// the header, then Close group, which a header press that exits 5 never reaches, and the
// seed runs on the one Chrome before client A (#264).
func cc5WantRun(t *testing.T, r cc2ScriptRun, dir, mode string) {
	t.Helper()
	route := []string{"--role AXTabGroup --contains cc5-alpha --outer --action AXShowMenu", "--role AXButton --name Close group"}
	if mode == "cc5-press-many" {
		route = route[:1]
	}
	if !strings.Contains(r.out, "\nPASS END: ") {
		t.Errorf("END did not pass:\n%s", r.out)
	}
	if last := r.log[len(r.log)-1]; !strings.HasPrefix(last, "scratch stop --pass @"+filepath.Join(dir, "gate", "home")) {
		t.Errorf("last call %q, want stop --pass", last)
	}
	pids, _, presses := m1WantPidRule(t, r.log)
	if !slices.Equal(presses, route) {
		t.Errorf("presses %q, want %q", presses, route)
	}
	if len(pids) != 1 {
		t.Errorf("pids %v, want one Chrome", pids)
	}
	for pid := range pids {
		chainWantSeed(t, r, dir, pid, "--client-name cc5-alpha")
	}
}

// cc5WantMode checks what one mode of the stub shows.
func cc5WantMode(t *testing.T, mode string, r cc2ScriptRun, dir string) {
	t.Helper()
	out := filepath.Join(dir, "gate", "out")
	switch mode {
	case "":
		if !strings.Contains(r.out, "\nPASS CC5: ") {
			t.Errorf("no PASS CC5 line:\n%s", r.out)
		}
		for _, name := range []string{"uc29-agent-chip-before.png", "uc29-disconnected-chip.png"} {
			if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
				t.Errorf("image %s: %v", name, err)
			}
		}
		m1WantListsRun(t, out, 3)
	case "cc5-menu-by-click":
		// The centre of the header is 25,40 in the window at 0,0.
		activate := slices.IndexFunc(r.log, func(line string) bool { return strings.HasPrefix(line, "uidrive activate ") })
		click := slices.Index(r.log, "uidrive click 1000001 25 40 --right")
		if activate < 0 || click < activate {
			t.Errorf("no right click after the activate: %q", r.log)
		}
	case "cc5-route-fails":
		if _, err := os.Stat(filepath.Join(out, "cc5-route-fail.ax")); err != nil {
			t.Error(err)
		}
	}
}
