//go:build lbatest

package acceptance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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

// These tests run m2/cc6.sh with no Chrome: its syntax and rules, its dry forms, and its
// real form on testdata/m1stub.sh with the real cc6verdict. Only gate step G1 runs the
// real form on Chrome.

const cc6Script = "m2/cc6.sh"

// cc6Flow is the run order of the parts of the CC6 step: the ids of CC6_FLOW.
var cc6Flow = []string{"unpair", "pin", "chrome", "client", "panel", "pick", "label", "save", "evidence", "status", "verdict"}

// cc6AX is each uidrive list of a stub run: the form, the typed label, and state B1, so
// no panel read misses.
const cc6AX = `[1] role=AXStaticText depth=16 AXValue="Pick the profile of this browser"
[2] role=AXStaticText depth=17 AXValue="LBA-LABEL-1"
[3] role=AXButton depth=16 AXTitle="Change"
`

// cc6Copy writes a copy of cc6.sh with the pairs applied next to a copy of the frame, and
// returns its path. The copy waits 1 s for the pairing file, because a stub takes no time.
func cc6Copy(t *testing.T, pairs ...string) string {
	t.Helper()
	frame := cc2Copy(t)
	body := cc2Read(t, cc6Script)
	pairs = append([]string{"CC6_SAVE_WAIT=${CC6_SAVE_WAIT:-12}", "CC6_SAVE_WAIT=1"}, pairs...)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(body, pairs[i]) {
			t.Fatalf("cc6.sh has no %q", pairs[i])
		}
	}
	path := filepath.Join(filepath.Dir(frame), "m2", "cc6.sh")
	cc2Write(t, path, strings.NewReplacer(pairs...).Replace(body), 0o700)
	return path
}

// cc6Lines returns the claim lines of an output.
func cc6Lines(out string) []string {
	var lines []string
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "CC6 ") {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}
	return lines
}

func TestCC6ScriptSyntax(t *testing.T) {
	if out, err := exec.Command("/bin/bash", "-n", cc6Script).CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v\n%s", err, out)
	}
	broken := cc6Copy(t, "cc6_main() {", "cc6_main() { if")
	if out, err := exec.Command("/bin/bash", "-n", broken).CombinedOutput(); err == nil {
		t.Errorf("bash -n passed a broken copy:\n%s", out)
	}
}

// TestCC6ScriptRule pins what a run cannot show. The frame owns the pid, uidrive, and
// each path of the scratch Chrome, a gate script starts Chrome with no flag (R9), and a
// tool from PATH can be the GNU one.
func TestCC6ScriptRule(t *testing.T) {
	info, err := os.Stat(cc6Script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
	text := cc2Read(t, cc6Script)
	if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"\nset -eu\n",
		"\n. \"$(dirname \"${BASH_SOURCE[0]}\")/../m1_chrome.sh\"\n",
		"\nM1_SECTIONS=cc6\n", "\nM1_SOFT=1 ", "\nM1_NOTE_MAX=800\n",
		"\nCC6_PROFILE='" + m2.CC6Profile + "'\n", "\nCC6_LABEL=" + m2.CC6Label + "\n",
		"\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || cc6_main \"$@\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	for _, id := range cc6Flow {
		if n := strings.Count(text, "\ncc6_"+id+"() {"); n != 1 {
			t.Errorf("%d functions cc6_%s, want 1", n, id)
		}
	}
	bare := regexp.MustCompile(`(^|[\s;|&(!])(stat|cmp|jq)\s`)
	for _, l := range lcShellCode(t, cc6Script) {
		for _, word := range []string{
			`/uidrive"`, "CC2_PID=", "scratch pid", "Application Support", "$LBA_TEST_CHROME_HOME/",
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
		if bare.MatchString(l.text) {
			t.Errorf("a tool with no /usr/bin path in %s: %q", l.fn, l.text)
		}
	}
}

// cc6WantDry checks the parts of a dry run that m1WantDryRun does not: the PREREQ lines
// first, a PLAN line for each part in flow order between STEP CC6 and STEP END, the names
// of the run, and no claim line.
func cc6WantDry(t *testing.T, out string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	n := slices.IndexFunc(lines, func(line string) bool { return !strings.HasPrefix(line, "PREREQ ") })
	if n < 1 {
		t.Fatalf("the PREREQ lines must come first:\n%s", out)
	}
	rest := lines[n:]
	if len(rest) != len(cc6Flow)+2 || !strings.HasPrefix(rest[0], "STEP CC6: ") || !strings.HasPrefix(rest[len(rest)-1], "STEP END: ") {
		t.Fatalf("want STEP CC6, %d PLAN lines, and STEP END after the PREREQ lines:\n%s", len(cc6Flow), out)
	}
	for i, id := range cc6Flow {
		if !strings.HasPrefix(rest[i+1], "PLAN "+id+": ") {
			t.Errorf("line %q, want PLAN %s", rest[i+1], id)
		}
	}
	for _, want := range []string{"\nPREREQ tool cc6verdict: in M1_BIN, from make gate-run-tools\n", m2.CC6Profile, m2.CC6Label, "b1-bound.png"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q:\n%s", want, out)
		}
	}
	if lines := cc6Lines(out); len(lines) != 0 {
		t.Errorf("a dry run printed %q", lines)
	}
	if m := lcPersonWord.FindString(out); m != "" {
		t.Errorf("a step for a person, %q:\n%s", m, out)
	}
}

// cc6From runs the shell line start from the folder cwd with the exact environment env,
// and returns stdout, stderr, and the exit code. lcRunScriptAt runs a wrapper, so start
// can run the copy directly.
func cc6From(t *testing.T, cwd, start string, env []string) (string, string, int) {
	t.Helper()
	wrapper := filepath.Join(t.TempDir(), "from.sh")
	cc2Write(t, wrapper, fmt.Sprintf("cd '%s' || exit 9\n%s\n", cwd, start), 0o700)
	return lcRunScriptAt(t, wrapper, env)
}

// cc6Files returns each path under root with its size, mode, and time.
func cc6Files(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, fmt.Sprintf("%s %d %v %v", path, info.Size(), info.Mode(), info.ModTime()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestCC6DryRun runs the dry forms with an exact environment from an empty folder. PATH
// holds only dirname, which the source lines need, so a tool that a dry form reaches by
// PATH fails on stderr. M1_BIN holds the logging stubs, or is empty.
func TestCC6DryRun(t *testing.T) {
	t.Parallel()
	script, dir := cc6Copy(t), cc2Stubs(t, nil)
	tree := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(script))))
	before := cc6Files(t, tree)
	path, home, tmp, cwd := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Symlink("/usr/bin/dirname", filepath.Join(path, "dirname")); err != nil {
		t.Fatal(err)
	}
	env := func(bin string, extra ...string) []string {
		return append([]string{
			"PATH=" + path, "HOME=" + home, "TMPDIR=" + tmp, "M1_BIN=" + bin, "M1STUB_DIR=" + dir,
			"M1_CHROME_PLIST=" + filepath.Join(path, "missing", "Info.plist"),
		}, extra...)
	}
	direct := "exec '" + script + "'"

	// (a) and (b): GATE_DRY_RUN=1 on a direct exec, and --dry-run, give one output.
	first := ""
	for _, bin := range []string{"", dir} {
		cc6WantDry(t, m1WantDryRun(t, "", script, dir, bin, []string{"CC6", "END"}).out)
		for _, form := range []struct {
			start string
			env   []string
		}{
			{direct, env(bin, "GATE_DRY_RUN=1")},
			{"exec /bin/bash '" + script + "' --dry-run", env(bin)},
		} {
			stdout, stderr, code := cc6From(t, cwd, form.start, form.env)
			if code != 0 || stderr != "" {
				t.Fatalf("%s, M1_BIN %q: exit %d, stderr %q\n%s", form.start, bin, code, stderr, stdout)
			}
			if first == "" {
				first = stdout
				cc6WantDry(t, stdout)
			} else if stdout != first {
				t.Errorf("%s, M1_BIN %q: output\n%s\nwant\n%s", form.start, bin, stdout, first)
			}
		}
	}

	// (c) Bad usage.
	for _, extra := range [][]string{nil, {"GATE_DRY_RUN=1"}} {
		stdout, stderr, code := cc6From(t, cwd, "exec /bin/bash '"+script+"' --bogus", env(dir, extra...))
		if code != 2 || !strings.HasPrefix(stderr, "usage: ") || len(cc6Lines(stdout)) != 0 {
			t.Errorf("--bogus with %q: exit %d, stderr %q\n%s", extra, code, stderr, stdout)
		}
	}

	// (d) Only the value 1 selects the dry form. The real form stops at a prerequisite,
	// and its last line is the one claim line.
	for _, c := range []struct{ value, bin, fail string }{
		{"0", "", "FAIL prereq: M1_BIN is not set"},
		{"true", "", "FAIL prereq: M1_BIN is not set"},
		{"0", dir, "FAIL prereq: no tool " + dir + "/cc6verdict: run make gate-run-tools\n"},
	} {
		stdout, stderr, code := cc6From(t, cwd, direct, env(c.bin, "GATE_DRY_RUN="+c.value))
		lines := cc6Lines(stdout)
		if code != 1 || stderr != "" || !strings.Contains(stdout, "\n"+c.fail) || len(lines) != 1 ||
			!strings.HasPrefix(lines[0], "CC6 FAIL ") || !strings.HasSuffix(stdout, "\n"+lines[0]+"\n") {
			t.Errorf("GATE_DRY_RUN=%s, M1_BIN %q: exit %d, stderr %q\n%s", c.value, c.bin, code, stderr, stdout)
		}
	}

	// (e) A part with no function stops the dry form.
	broken := cc6Copy(t, "cc6_pick() {", "cc6_gone() {")
	if r := m1RunScript(t, "", broken, dir, "", dir, "--dry-run"); r.code != 1 || !strings.Contains(r.out, "FAIL CC6: no function cc6_pick") {
		t.Errorf("a part with no function: exit %d\n%s", r.code, r.out)
	}

	if data, err := os.ReadFile(filepath.Join(dir, "log")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a stub ran: %s", data)
	}
	for _, d := range []string{home, tmp, cwd} {
		lcWantEmptyDir(t, d)
	}
	if after := cc6Files(t, tree); !slices.Equal(after, before) {
		t.Errorf("the tree changed:\n%q\nwant:\n%q", after, before)
	}
}

// cc6Pairing is the pairing file of a good pick, as the daemon writes it.
var cc6Pairing = filepath.Join("m2", "testdata", "cc6", "pass", m2.CC6AfterFile)

// cc6Stubs returns the stubs of cc2Stubs with the real cc6verdict and the canned answers
// of one run: a ready browser, the probe output of the client from the sample of
// m2/testdata/cc6, and cc6AX for each panel read. With save, the click-on of Save writes
// cc6Pairing, and with no save it writes nothing.
func cc6Stubs(t *testing.T, verdict, sample string, save bool) string {
	t.Helper()
	dir := cc2Stubs(t, map[string][]string{"cc1-ready": {cc2Reply(1, cc1Status(t))}})
	cc2Write(t, filepath.Join(dir, "canned", "cc6.lines"), cc2Read(t, filepath.Join("m2", "testdata", "cc6", sample, m2.CC6ProbeFile)), 0o600)
	cc2Write(t, filepath.Join(dir, "canned", "ax"), cc6AX, 0o600)
	if save {
		cc2Write(t, filepath.Join(dir, "canned", "save-pairing.json"), cc2Read(t, cc6Pairing), 0o600)
	}
	cc2Write(t, filepath.Join(dir, "cc6verdict"), cc2Read(t, verdict), 0o700)
	// In m1stub.sh, press number 1 exits 5 ([ "$n" != 1 ] || exit 5) and press number 3
	// exits 4 ([ "$n" != 3 ] || exit 4). The CC6 controls have one match each and show at
	// once, so the counter starts past both.
	cc2Write(t, filepath.Join(dir, "press"), "3", 0o600)
	return dir
}

// cc6WantList checks the probe list of the client: browser_status, the wait for cc6.go,
// browser_status, and the wait that cc2_probe adds.
func cc6WantList(t *testing.T, out string) {
	t.Helper()
	var list []struct {
		Call     string `json:"call"`
		WaitFile string `json:"wait_file"`
		Timeout  string `json:"timeout"`
	}
	if err := json.Unmarshal([]byte(cc2Read(t, filepath.Join(out, "cc6.json"))), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 || list[0].Call != "browser_status" || list[2].Call != "browser_status" ||
		list[1].WaitFile != filepath.Join(out, "cc6.go") || list[1].Timeout != "300s" ||
		list[3].WaitFile != filepath.Join(out, "cc6.done") {
		t.Errorf("cc6.json: %+v", list)
	}
}

// TestCC6StubRun runs the real form of the script on the stubs with the real cc6verdict:
// a pick that saves the record, and a pick that saves nothing. Each run ends with one
// claim line.
func TestCC6StubRun(t *testing.T) {
	t.Parallel()
	verdict, err := repo.Build(t.TempDir(), "./test/acceptance/m2/cmd/cc6verdict")
	if err != nil {
		t.Fatal(err)
	}
	const noFile = "CC6 FAIL the pairing file did not change: no pairing file after the pick, and the panel shows " + m2.CC6Label + "; "
	for _, c := range []struct {
		name   string
		sample string   // The probe output of the client: a case of m2/testdata/cc6.
		saved  bool     // Save writes the pairing file, and the evidence holds it and its mode 600.
		code   int      // The exit code.
		last   string   // The start of the last line, or the whole line with its \n.
		lines  []string // Each starts a line of the output.
		absent []string // None in the output.
		stops  []string // Each stop, with @<home> after it.
		kept   string   // The start of verdict.txt.
	}{
		{
			name: "pass", sample: "pass", saved: true, code: 0, last: m2.CC6Pass + "\n", lines: []string{"PASS CC6: "},
			absent: []string{"FAIL ", "NOTE "}, stops: []string{"stop", "stop --pass"}, kept: m2.CC6Pass + "\n",
		},
		// The failed step stops its Chrome once more, and END still runs.
		{
			name: "no save", sample: "no-change", code: 1, last: noFile,
			lines: []string{"FAIL CC6: ", "NOTE CC6: the pairing file did not change in 1 s\n", "FAIL run: 1 steps failed\n"},
			stops: []string{"stop", "stop", "stop --pass"}, kept: noFile,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := cc6Stubs(t, verdict, c.sample, c.saved)
			out, home := filepath.Join(dir, "gate", "out"), filepath.Join(dir, "gate", "home")
			r := m1RunScript(t, "", cc6Copy(t), dir, "", dir)
			if r.code != c.code {
				t.Fatalf("exit %d, want %d\n%s", r.code, c.code, r.out)
			}

			// One claim line, and it is the last line, after the evidence folder.
			lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
			last := lines[len(lines)-1]
			if claims := cc6Lines(r.out); len(claims) != 1 || claims[0] != last {
				t.Errorf("claim lines %q, want one, the last line:\n%s", claims, r.out)
			}
			if len(lines) < 2 || lines[len(lines)-2] != "EVIDENCE "+out {
				t.Errorf("no EVIDENCE %s before the claim line:\n%s", out, r.out)
			}
			if !strings.HasPrefix(last+"\n", c.last) {
				t.Errorf("last line %q, want the start %q", last, c.last)
			}
			for _, want := range append([]string{"PASS END: "}, c.lines...) {
				if !strings.Contains("\n"+r.out, "\n"+want) {
					t.Errorf("no line %q:\n%s", want, r.out)
				}
			}
			for _, word := range c.absent {
				if strings.Contains(r.out, word) {
					t.Errorf("%q in the output:\n%s", word, r.out)
				}
			}

			// The pid rule, one Chrome of Profile 1, and the actions on its window in order.
			pids, stops, _ := m1WantPidRule(t, r.log)
			pid := ""
			for p := range pids {
				pid = p
			}
			starts := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "scratch start ") })
			if len(pids) != 1 || len(starts) != 1 || !strings.HasPrefix(starts[0], "scratch start --profile "+m2.CC6Profile+" --owner ") {
				t.Errorf("pids %v and starts %q, want one Chrome of %s", pids, starts, m2.CC6Profile)
			}
			var wantStops []string
			for _, stop := range c.stops {
				wantStops = append(wantStops, stop+" @"+home)
			}
			if !slices.Equal(stops, wantStops) {
				t.Errorf("stops %q, want %q", stops, wantStops)
			}
			acts := slices.DeleteFunc(cc2UILines(r.log), func(line string) bool {
				return !slices.Contains([]string{"press", "click-on", "click", "activate", "type", "key", "shot"}, strings.Fields(line)[1])
			})
			wantActs := []string{
				"uidrive press " + pid + " --name cc6:",
				"uidrive click-on " + pid + " --role AXButton --name Pick a profile",
				"uidrive click-on " + pid + " --role AXRadioButton --name " + m2.CC6Profile,
				"uidrive click-on " + pid + " --role AXTextField --name Label",
				"uidrive activate " + pid,
				"uidrive type " + pid + " " + m2.CC6Label,
				"uidrive click-on " + pid + " --role AXButton --name Save",
				"uidrive shot " + pid + " " + filepath.Join(out, "b1-bound.png"),
			}
			if !slices.Equal(acts, wantActs) {
				t.Errorf("uidrive actions:\n%q\nwant:\n%q", acts, wantActs)
			}

			// The client has no --profile, so its daemon has no browser choice.
			lba := filepath.Join(dir, "lba")
			probes := slices.DeleteFunc(slices.Clone(r.log), func(line string) bool { return !strings.HasPrefix(line, "probe ") })
			wantProbes := []string{
				"probe --calls " + filepath.Join(out, "cc1-ready.json") + " -- " + lba + " mcp",
				"probe --calls " + filepath.Join(out, "cc6.json") + " -- " + lba + " mcp --client-name cc6",
			}
			if !slices.Equal(probes, wantProbes) {
				t.Errorf("probes:\n%q\nwant:\n%q", probes, wantProbes)
			}
			cc6WantList(t, out)
			m1WantListsRun(t, out, len(wantProbes))

			// The pin went to Profile 1 only.
			var prefs struct {
				Extensions struct {
					Pinned []string `json:"pinned_extensions"`
				} `json:"extensions"`
			}
			if err := json.Unmarshal([]byte(cc2Read(t, filepath.Join(dir, invChrome, m2.CC6Profile, "Preferences"))), &prefs); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(prefs.Extensions.Pinned, []string{"aaaa"}) {
				t.Errorf("pinned %q in %s, want the one extension", prefs.Extensions.Pinned, m2.CC6Profile)
			}
			if got := strings.TrimSpace(cc1Prefs(t, home)); got != "{}" {
				t.Errorf("Default/Preferences %q, want no pin", got)
			}

			// The evidence of cc6verdict.
			ev := filepath.Join(out, "cc6")
			if got, want := cc2Read(t, filepath.Join(ev, m2.CC6ProbeFile)), cc2Read(t, filepath.Join(dir, "canned", "cc6.lines")); got != want {
				t.Errorf("%s:\n%s\nwant:\n%s", m2.CC6ProbeFile, got, want)
			}
			if panel := cc2Read(t, filepath.Join(ev, m2.CC6PanelFile)); !strings.Contains(panel, `AXTitle="Change"`) {
				t.Errorf("%s has no state B1:\n%s", m2.CC6PanelFile, panel)
			}
			for _, name := range []string{"cc6-form-panel.ax", "b1-bound.png"} {
				if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
					t.Errorf("%s: %v", name, err)
				}
			}
			if kept := cc2Read(t, filepath.Join(ev, "verdict.txt")); !strings.HasPrefix(kept, c.kept) {
				t.Errorf("verdict.txt %q, want the start %q", kept, c.kept)
			}
			mode, err := os.ReadFile(filepath.Join(ev, m2.CC6ModeFile))
			after, errAfter := os.ReadFile(filepath.Join(ev, m2.CC6AfterFile))
			switch {
			case c.saved && (err != nil || string(mode) != "600\n" || errAfter != nil || string(after) != cc2Read(t, cc6Pairing)):
				t.Errorf("%s %q (%v), %s %q (%v), want 600 and the saved file", m2.CC6ModeFile, mode, err, m2.CC6AfterFile, after, errAfter)
			case !c.saved && (!errors.Is(err, fs.ErrNotExist) || !errors.Is(errAfter, fs.ErrNotExist)):
				t.Errorf("%s: %v, %s: %v, want no files", m2.CC6ModeFile, err, m2.CC6AfterFile, errAfter)
			}
		})
	}
}
