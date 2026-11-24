//go:build lbatest

package acceptance

import (
	"bufio"
	"encoding/json"
	"fmt"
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

// These tests run the M2.1 gate scripts m2_chrome.sh (G1) and m2_lifecycle.sh (G2) of #146
// with no Chrome: their syntax and rules, their dry runs, and their real path on
// testdata/m1stub.sh (and testdata/g2stub.sh for the route of UC36) with the real
// m2verdict. The canned answers of the stubs are the samples of the row verdicts in
// m2/testdata/g1/pass and g2/pass, with the files of m2/testdata/g1/m22/pass over them
// (m2Sample, #264), so each step of a list sits where its verdict reads it.
// The chain scripts are stubs here: their own tests run them. G1 and G2 are the first
// real runs.

const (
	m2Chrome    = "m2_chrome.sh"
	m2Lifecycle = "m2_lifecycle.sh"
)

var (
	m2G1Samples = filepath.Join("m2", "testdata", "g1")
	m2G2Samples = filepath.Join("m2", "testdata", "g2")
	// The steps of each script, in order: the rows, END, then the chains.
	m2G1Steps = []string{"T4", "BIND", "T17", "UC8", "UC9", "UC10", "UC11", "UC12", "UC13", "UC14", "UC15", "UC19", "UC20",
		"UC21", "UC22", "UC23", "UC24", "UC27", "UC37", "UC38", "UC39", "UC42", "UC25", "UC32", "T20", "UC31", "T10",
		"END", "CC1", "CC2", "CC3", "CC6"}
	m2G2Steps = []string{"BIND", "UC36", "UC40", "T10-kill", "END", "CC4", "CC5", "CC7"}
	// The parts of each script that a probe runs in the background, through cc2_probe:
	// their lists hold the waits of the frame.
	m2Background = []string{"t4", "uc42", "uc36", "uc40"}
)

// m2Tree writes a copy of both scripts next to a copy of the frame, cc4.sh, and cc5.sh, with
// the pairs applied to each, and returns the folder of the scripts. Each old string of the
// pairs must be in one of the files. The copies poll faster, because a stub takes no time,
// and run the chain scripts of the folder chains.
func m2Tree(t *testing.T, chains string, pairs ...string) string {
	t.Helper()
	dir := filepath.Dir(cc2Copy(t))
	all := append([]string{
		"M2_POLL=0.5", "M2_POLL=0.01", "M2_TRIES=20", "M2_TRIES=3",
		"M2_CHAINS=$M1_ROOT/test/acceptance/m2", "M2_CHAINS=" + chains,
		"CC5_POLL=0.5", "CC5_POLL=0.05", "CC5_TRIES=20", "CC5_TRIES=4",
	}, pairs...)
	used := make([]bool, len(all))
	for _, file := range []string{m2Chrome, m2Lifecycle, cc4Script, cc5Script} {
		body := cc2Read(t, file)
		for i := 0; i < len(all); i += 2 {
			used[i] = used[i] || strings.Contains(body, all[i])
			body = strings.ReplaceAll(body, all[i], all[i+1])
		}
		cc2Write(t, filepath.Join(dir, file), body, 0o700)
	}
	for i := 0; i < len(all); i += 2 {
		if !used[i] {
			t.Fatalf("no script has %q", all[i])
		}
	}
	cc2Write(t, filepath.Join(dir, "..", "gate", "keystub", "manifest.json"), "{}\n", 0o600)
	return dir
}

// m2ChainStubs writes a stub of each chain script that logs its run and prints its last
// line, CCn PASS, or the line of lines with exit 1.
func m2ChainStubs(t *testing.T, lines map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		line, code := "CC"+n+" PASS", 0
		if l, ok := lines["CC"+n]; ok {
			line, code = l, 1
		}
		body := fmt.Sprintf("#!/bin/bash\nprintf 'chain cc%s dry=%%s bin=%%s\\n' \"${GATE_DRY_RUN-unset}\" \"$M1_BIN\" >> \"$M1STUB_DIR/log\"\n"+
			"echo 'PASS END: the stub chain'\necho '%s'\nexit %d\n", n, line, code)
		cc2Write(t, filepath.Join(dir, "cc"+n+".sh"), body, 0o700)
	}
	return dir
}

// m2Tools builds the real m2verdict, and cc4verdict for the clock of G2, into one folder.
func m2Tools(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, pkg := range []string{"./test/acceptance/m2/cmd/m2verdict", "./test/acceptance/m2/cmd/cc4verdict"} {
		if _, err := repo.Build(dir, pkg); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// m2Stubs returns the stubs of cc2Stubs with the tools of the gate scripts, the tools of
// m2Tools, and the canned answers of one sample folder: the probe output of each part,
// the lines that it adds to the server log and to the audit log, and the outputs of go,
// investigate, and the full uidrive list. The press counter starts past the quirks
// of the M1 presses.
func m2Stubs(t *testing.T, tools, samples string, parts []string, files map[string]string) string {
	t.Helper()
	dir := cc2Stubs(t, map[string][]string{
		"cc1-ready": {cc2Reply(1, cc1Status(t))},
		"cc1-bind":  {cc2Reply(2, cc2Launch("Default", false))},
	})
	stub := cc2Read(t, filepath.Join("testdata", "m1stub.sh"))
	for _, tool := range []string{"go", "investigate"} {
		cc2Write(t, filepath.Join(dir, tool), stub, 0o700)
	}
	for _, tool := range []string{"cc1verdict", "cc2verdict", "cc3verdict", "cc5verdict", "cc6verdict", "cc7verdict"} {
		cc2Write(t, filepath.Join(dir, tool), "#!/bin/sh\nexit 9\n", 0o700)
	}
	for _, tool := range []string{"m2verdict", "cc4verdict"} {
		cc2Write(t, filepath.Join(dir, tool), cc2Read(t, filepath.Join(tools, tool)), 0o700)
	}
	for _, part := range parts {
		for ext, canned := range map[string]string{m2.PartOut: ".lines", m2.PartServer: ".requests", m2.PartAudit: ".audit"} {
			cc2Write(t, filepath.Join(dir, "canned", part+canned), cc2Read(t, m2Sample(samples, part+ext)), 0o600)
		}
	}
	for name, body := range files {
		cc2Write(t, filepath.Join(dir, "canned", name), body, 0o600)
	}
	cc2Write(t, filepath.Join(dir, "press"), "3\n", 0o600)
	return dir
}

// m2Sample returns the path of one file of a sample folder of the rows, such as
// m2/testdata/g1/pass. A file of the same name in m22/<the name of that folder> beside it
// replaces it: the hand-made M2.2 answers of UC27 and UC39 (#264). The captured files stay
// as they are, and G3 gives the real ones. With no such file, or no such folder, the file of
// the sample folder counts.
func m2Sample(samples, name string) string {
	over := filepath.Join(filepath.Dir(samples), "m22", filepath.Base(samples), name)
	if _, err := os.Stat(over); err == nil {
		return over
	}
	return filepath.Join(samples, name)
}

// m2Parts returns the parts of a sample folder: the base names of its call lists.
func m2Parts(t *testing.T, dir string) []string {
	t.Helper()
	lists, err := filepath.Glob(filepath.Join(dir, "*"+m2.PartCalls))
	if err != nil || len(lists) == 0 {
		t.Fatalf("no lists in %s: %v", dir, err)
	}
	var parts []string
	for _, l := range lists {
		parts = append(parts, strings.TrimSuffix(filepath.Base(l), m2.PartCalls))
	}
	return parts
}

// m2NoFirst drops the first line of a full uidrive list, which the stub prints itself.
func m2NoFirst(t *testing.T, path string) string {
	t.Helper()
	_, rest, _ := strings.Cut(cc2Read(t, path), "\n")
	return rest
}

// m2KillWord is the kill command, and not a name such as T10-kill or --kill-after.
var m2KillWord = regexp.MustCompile(`(^|[^-\w])kill\s`)

func TestM2ScriptsSyntax(t *testing.T) {
	for _, script := range []string{m2Chrome, m2Lifecycle} {
		if out, err := exec.Command("/bin/bash", "-n", script).CombinedOutput(); err != nil {
			t.Errorf("%s: bash -n: %v\n%s", script, err, out)
		}
		dir := m2Tree(t, t.TempDir(), "g1_steps() {", "g1_steps() { if", "g2_steps() {", "g2_steps() { if")
		if out, err := exec.Command("/bin/bash", "-n", filepath.Join(dir, script)).CombinedOutput(); err == nil {
			t.Errorf("%s: bash -n passed a broken copy:\n%s", script, out)
		}
	}
}

// TestM2ScriptsRule pins what a run cannot show. The frame owns the pid, uidrive, each
// path of the scratch Chrome, and END, so neither script may use them in its own way, and
// neither sends a signal: the probe kills its own child in T10-kill. Each function has
// the prefix of its script, or is a hook of the frame. No script uses curl, and G1_HREF
// is the href that the verdict of UC39 wants (#200).
func TestM2ScriptsRule(t *testing.T) {
	for _, s := range []struct {
		script   string
		prefixes []string
		sources  []string
		uidrive  int // The calls of cc2_ui: the press of Close group in UC36.
	}{
		{m2Chrome, []string{"m2_", "g1_"}, []string{`. "$(dirname "${BASH_SOURCE[0]}")/m1_chrome.sh"`}, 0},
		{m2Lifecycle, []string{"g2_"}, []string{`. "$(dirname "${BASH_SOURCE[0]}")/m2/cc4.sh"
. "$(dirname "${BASH_SOURCE[0]}")/m2/cc5.sh"
. "$(dirname "${BASH_SOURCE[0]}")/m2_chrome.sh"`}, 1},
	} {
		info, err := os.Stat(s.script)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Errorf("%s: mode %v, want 0755", s.script, info.Mode().Perm())
		}
		text := cc2Read(t, s.script)
		if first, _, _ := strings.Cut(text, "\n"); first != "#!/bin/bash" {
			t.Errorf("%s: first line %q", s.script, first)
		}
		for _, want := range append([]string{"\nset -eu\n", "\nM1_NOTE_MAX=800\n", "\n[ \"${BASH_SOURCE[0]}\" != \"$0\" ] || m2_main \"$@\"\n"}, s.sources...) {
			if !strings.Contains(text, want) {
				t.Errorf("%s has no %q", s.script, want)
			}
		}
		ui := 0
		for _, l := range lcShellCode(t, s.script) {
			for _, word := range []string{
				`/uidrive"`, "CC2_PID=", "scratch pid", "pg" + "rep", "/bin/ps", "osascript", "open -a", ".app/", "MacOS/",
				"CC2_CHROME", "LBA_TEST_CHROME_HOME", "Application Support", "m1_scratch_file",
				"--remote-debugging", "--enable-automation", "--load-extension", "--headless", "--user-data-dir",
				"<<", "mapfile", "readarray", "declare -A",
				"curl",
			} {
				if strings.Contains(l.text, word) {
					t.Errorf("%s: %q in %s: %q", s.script, word, l.fn, l.text)
				}
			}
			if m2KillWord.MatchString(l.text) {
				t.Errorf("%s: a signal in %s: %q", s.script, l.fn, l.text)
			}
			if strings.Contains(l.text, "cc2_ui ") {
				ui++
			}
		}
		if ui != s.uidrive {
			t.Errorf("%s: %d calls of cc2_ui, want %d", s.script, ui, s.uidrive)
		}
		for _, m := range regexp.MustCompile(`(?m)^([a-z0-9_]+)\(\) \{`).FindAllStringSubmatch(text, -1) {
			name := m[1]
			if name != "m1_row" && !slices.ContainsFunc(s.prefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
				t.Errorf("%s: function %s, want the prefix %v or m1_row", s.script, name, s.prefixes)
			}
		}
	}
	// Each verdict call goes through m2_verdict, and the tests of UC25 and the href of UC39
	// are those of m2.
	text := cc2Read(t, m2Chrome)
	if n := strings.Count(text, `"$M1_BIN/m2verdict" "$id"`); n != 1 {
		t.Errorf("%d row calls of m2verdict, want the one in m2_verdict", n)
	}
	if !strings.Contains(text, "\nG1_UC25='"+strings.Join(m2.UC25Tests, "|")+"'\n") {
		t.Errorf("G1_UC25 is not the list m2.UC25Tests %v", m2.UC25Tests)
	}
	if !strings.Contains(text, "\nG1_HREF='"+m2.UC39Href+"'\n") {
		t.Errorf("G1_HREF is not m2.UC39Href %s", m2.UC39Href)
	}
}

// m2WantDry checks a dry run of one script: the steps in order, the CALLS line of each
// part, no stub run, and each line for a subagent.
func m2WantDry(t *testing.T, out string, steps []string, parts int) {
	t.Helper()
	got := m1Steps(out)
	if len(got) != len(steps) {
		t.Fatalf("%d steps, want %d:\n%s", len(got), len(steps), out)
	}
	for i, id := range steps {
		if !strings.HasPrefix(got[i], "STEP "+id+": ") {
			t.Errorf("step %d = %q, want %s", i, got[i], id)
		}
	}
	if calls := claimLines(out, "CALLS"); len(calls) != parts {
		t.Errorf("%d CALLS lines, want %d", len(calls), parts)
	}
	if n := len(claimLines(out, "PASS")) + len(claimLines(out, "FAIL")); n != 0 {
		t.Errorf("a dry run printed %d PASS or FAIL lines", n)
	}
}

// TestM2DryRun runs --dry-run with and without M1_BIN, and GATE_DRY_RUN=1 with no argument
// or one empty argument, which m1_main reads as a real run. Each form prints the same
// lines and runs no stub, so it starts no Chrome. Each row of the two tables of #146 is a
// step, and so is each chain script. Bad usage exits 2.
func TestM2DryRun(t *testing.T) {
	t.Parallel()
	dir := m2Tree(t, t.TempDir())
	stubs := cc2Stubs(t, nil)
	for _, s := range []struct {
		script string
		steps  []string
		rows   []string
		parts  int
		seed   string // The SEED line, right after the step BIND (#264, R9).
	}{
		{m2Chrome, m2G1Steps, m2.G1Rows, 27, m2SeedDry + " --site https://example.com/ --site " + m2.UC39Href},
		{m2Lifecycle, m2G2Steps, m2.G2Rows, 3, m2SeedDry},
	} {
		script := filepath.Join(dir, s.script)
		for _, id := range s.rows {
			if !slices.Contains(s.steps, id) {
				t.Errorf("%s: row %s is no step", s.script, id)
			}
		}
		want := m1WantDryRun(t, "", script, stubs, "", s.steps)
		m2WantDry(t, want.out, s.steps, s.parts)
		lines := strings.Split(want.out, "\n")
		if at := slices.Index(lines, s.seed); at < 1 || !strings.HasPrefix(lines[at-1], "STEP BIND: ") || len(claimLines(want.out, "SEED")) != 1 {
			t.Errorf("%s: want the one line %q right after the step BIND:\n%s", s.script, s.seed, want.out)
		}
		if r := m1WantDryRun(t, "", script, stubs, stubs, s.steps); r.out != want.out {
			t.Errorf("%s with M1_BIN: output\n%s\nwant\n%s", s.script, r.out, want.out)
		}
		for _, args := range []string{"", "''"} {
			r := m1RunScript(t, "", cc5GateDry(t, script, args), stubs, "", stubs)
			if r.code != 0 || r.out != want.out || r.log != nil {
				t.Errorf("%s GATE_DRY_RUN=1 %s: exit %d, log %q, output\n%s", s.script, args, r.code, r.log, r.out)
			}
		}
		if r := m1RunScript(t, "", script, stubs, "", stubs, "--bogus"); r.code != 2 || r.log != nil || !strings.Contains(r.out, "usage: ") {
			t.Errorf("%s --bogus: exit %d, log %q\n%s", s.script, r.code, r.log, r.out)
		}
	}
}

// m2SeedDry is the start of the SEED line of a dry run of both scripts: the seed after BIND,
// with no --pid and no --lba, because the record of Default exists and no Chrome runs then.
const m2SeedDry = "SEED gaterun seed --bin <bin> --port <port> --profile Default"

// m2WantSeed checks the one seed of a stub run of a gate script: its flags, and its place
// after the stop of BIND, the starts of Chrome before it. Its lines stay in the output.
func m2WantSeed(t *testing.T, r cc2ScriptRun, dir string, sites []string, starts int) {
	t.Helper()
	want := "gaterun seed --bin " + dir + " --port 43210 --profile Default"
	for _, site := range sites {
		want += " --site " + site
	}
	if seeds := slices.DeleteFunc(slices.Clone(r.log), func(l string) bool { return !strings.HasPrefix(l, "gaterun ") }); !slices.Equal(seeds, []string{want}) {
		t.Errorf("seeds %q, want %q", seeds, want)
	}
	if at := slices.Index(r.log, want); at < 0 || cc4Count(r.log[:at], "scratch start ") != starts || cc4Count(r.log[:at], "scratch stop @") != starts {
		t.Errorf("the seed does not come after %d Chromes: %q", starts, r.log)
	}
	if !strings.Contains(r.out, "\nPASS BIND: ") || !strings.Contains(r.out, "\nSEED 127.0.0.1:43210 answered\n") {
		t.Errorf("no PASS BIND and no SEED line of the seed:\n%s", r.out)
	}
}

// The dry run of UC40 names the setup of the key stub, before the setup of LBA in the same
// profile.
func TestM2DryRunUC40Setup(t *testing.T) {
	dir := m2Tree(t, t.TempDir())
	stubs := cc2Stubs(t, nil)
	r := m1WantDryRun(t, "", filepath.Join(dir, m2Lifecycle), stubs, "", m2G2Steps)
	want := `SETUP UC40: scratch setup --ext test/gate/keystub --profile "Profile 2", then scratch setup --ext <ext-a> --profile "Profile 2"`
	if lines := claimLines(r.out, "SETUP"); !slices.Equal(lines, []string{want}) {
		t.Errorf("SETUP lines %q, want %q", lines, want)
	}
	if !strings.Contains(r.out, "\nSTEP UC40: scratch setup --ext test/gate/keystub first, then LBA: ") {
		t.Errorf("the step of UC40 names no setup of keystub:\n%s", r.out)
	}
}

// m2DryLists returns the lists of the CALLS lines of a dry run with the values of a stub
// run in place of the marks: the port of the stub server, its extension ID, the point of
// the samples, and the evidence folder of G2.
func m2DryLists(t *testing.T, out string) map[string][]json.RawMessage {
	t.Helper()
	lists := map[string][]json.RawMessage{}
	marks := strings.NewReplacer("<port>", "43210", "<ext>", "aaaa", "<point>", `{"x":22,"y":13}`, "<g2>", "/gate/out/g2")
	for _, line := range claimLines(out, "CALLS") {
		name := line[len("CALLS "):strings.Index(line, ":")]
		var list []json.RawMessage
		if err := json.Unmarshal([]byte(marks.Replace(line[strings.Index(line, "["):])), &list); err != nil {
			t.Fatalf("CALLS %s: %v", name, err)
		}
		lists[name] = list
	}
	return lists
}

// m2SampleList reads the list of a sample part. A background part has the waits of the
// frame around it, which a dry run does not print.
func m2SampleList(t *testing.T, path, part string) []json.RawMessage {
	t.Helper()
	var list []json.RawMessage
	if err := json.Unmarshal([]byte(cc2Read(t, path)), &list); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(m2Background, part) {
		list = slices.DeleteFunc(list, func(e json.RawMessage) bool { return strings.HasPrefix(string(e), `{"wait_file":"/gate/out/`) })
	}
	return list
}

// TestM2DryListsAreTheSamples ties each list of the scripts to the samples of its verdict:
// a save name that moves to another step would make the verdict read another call.
func TestM2DryListsAreTheSamples(t *testing.T) {
	dir := m2Tree(t, t.TempDir())
	stubs := cc2Stubs(t, nil)
	for _, s := range []struct {
		script, samples string
		steps           []string
	}{{m2Chrome, m2G1Samples, m2G1Steps}, {m2Lifecycle, m2G2Samples, m2G2Steps}} {
		r := m1WantDryRun(t, "", filepath.Join(dir, s.script), stubs, "", s.steps)
		lists := m2DryLists(t, r.out)
		for name, list := range lists {
			sample := m2SampleList(t, m2Sample(filepath.Join(s.samples, "pass"), name+m2.PartCalls), name)
			a, _ := json.Marshal(list)
			b, _ := json.Marshal(sample)
			if string(a) != string(b) {
				t.Errorf("%s: the list of %s\n%s\nis not the sample\n%s", s.script, name, a, b)
			}
		}
		m1WantListsRun(t, filepath.Join(s.samples, "pass"), len(m2Parts(t, filepath.Join(s.samples, "pass"))))
	}
}

// TestM2RecordForm ties the record form to the scripts: each table has the steps of its
// script, in order, each not run, and each image of the steps is in the image table.
func TestM2RecordForm(t *testing.T) {
	text := cc2Read(t, "M2.1.md")
	for _, table := range []struct {
		heading string
		steps   []string
	}{{"## G1: `make acceptance-m2`", m2G1Steps}, {"## G2: `make acceptance-m2-lifecycle`", m2G2Steps}} {
		at := strings.Index(text, "\n"+table.heading+"\n")
		if at < 0 {
			t.Fatalf("no heading %s", table.heading)
		}
		var ids []string
		scan := bufio.NewScanner(strings.NewReader(text[at+len(table.heading)+2:]))
		for scan.Scan() {
			line := scan.Text()
			if strings.HasPrefix(line, "## ") {
				break
			}
			if f := m2Cells(line); len(f) == 5 && f[2] != "ID" && f[2] != "---" {
				ids = append(ids, f[2])
				if f[3] != "not run" {
					t.Errorf("%s: row %q, want not run", table.heading, line)
				}
			}
		}
		if !slices.Equal(ids, table.steps) {
			t.Errorf("%s: rows %v, want %v", table.heading, ids, table.steps)
		}
	}
	for _, image := range []string{"a1-ready.png", "cc3-popup-group.png", "b1-bound.png", "a2-warning.png", "a3-stopped.png", "uc29-disconnected-chip.png",
		"cc4-seed-menu-stopped.png", "cc4-seed-key-stopped.png", "cc4-noseed-menu-stopped.png", "cc4-noseed-key-stopped.png", "cc4-noseed-panel-stopped.png",
		"t18-prompt-seed.png", "t18-prompt-noseed.png"} {
		if !strings.Contains(text, "`"+image+"`") {
			t.Errorf("the record form has no image %s", image)
		}
	}
}

// m2Cells returns the cells of a row of a markdown table, trimmed, or nil for another line.
func m2Cells(line string) []string {
	f := strings.Split(line, "|")
	if len(f) < 3 || f[0] != "" || f[len(f)-1] != "" {
		return nil
	}
	cells := f[1 : len(f)-1]
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// m2Table returns the rows of the last table of $LBA_GATE_OUT/M2.1.md of a stub run.
func m2Table(t *testing.T, dir, heading string) [][]string {
	t.Helper()
	text := cc2Read(t, filepath.Join(dir, "gate", "out", "M2.1.md"))
	at := strings.LastIndex(text, "\n### "+heading+", ")
	if at < 0 {
		t.Fatalf("no heading %s in M2.1.md:\n%s", heading, text)
	}
	var rows [][]string
	for line := range strings.Lines(text[at+1:]) {
		if f := m2Cells(strings.TrimSuffix(line, "\n")); len(f) == 5 && strings.HasPrefix(f[0], "20") {
			rows = append(rows, f)
		}
	}
	return rows
}

// m2WantRun checks a stub run: one PASS or FAIL line for each step, the M1 table form with
// evidence, the chains after END, and the lists of the evidence equal the samples.
func m2WantRun(t *testing.T, r cc2ScriptRun, dir, heading string, steps, failed []string, samples string, parts []string) {
	t.Helper()
	switch {
	case len(failed) == 0 && r.code != 0:
		t.Fatalf("exit %d, want 0:\n%s", r.code, r.out)
	case len(failed) > 0 && (r.code != 1 || !strings.HasSuffix(r.out, fmt.Sprintf("FAIL run: %d steps failed\n", len(failed)))):
		t.Fatalf("exit %d, want 1 and FAIL run: %d steps failed:\n%s", r.code, len(failed), r.out)
	}
	rows := m2Table(t, dir, heading)
	if len(rows) != len(steps) {
		t.Fatalf("%d table rows, want %d:\n%v\n%s", len(rows), len(steps), rows, r.out)
	}
	for i, id := range steps {
		result := "PASS"
		if slices.Contains(failed, id) {
			result = "FAIL"
		}
		if n := len(claimLines(r.out, result+" "+id+":")); n != 1 {
			t.Errorf("%d lines %s %s, want 1:\n%s", n, result, id, r.out)
		}
		row := rows[i]
		evidence := row[4]
		if row[1] != "1.2.3.4" || row[2] != id || row[3] != result || len(evidence) < 10 {
			t.Errorf("row %d %q, want %s %s with evidence", i, row, id, result)
		}
		if slices.Contains(append(slices.Clone(m2.G1Rows), m2.G2Rows...), id) && result == "PASS" && !strings.Contains(evidence, ". Evidence: g") {
			t.Errorf("row %s names no evidence: %q", id, evidence)
		}
	}
	out := filepath.Join(dir, "gate", "out")
	for _, part := range parts {
		got := strings.ReplaceAll(cc2Read(t, filepath.Join(out, filepath.Base(filepath.Dir(samples)), part+m2.PartCalls)), out, "/gate/out")
		if want := cc2Read(t, m2Sample(samples, part+m2.PartCalls)); got != want {
			t.Errorf("the list of %s\n%s\nis not the sample\n%s", part, got, want)
		}
	}
	var chains []string
	for _, line := range r.log {
		if strings.HasPrefix(line, "chain ") {
			chains = append(chains, line)
		}
	}
	var want []string
	for _, id := range steps[slices.Index(steps, "END")+1:] {
		want = append(want, "chain "+strings.ToLower(id)+" dry= bin="+dir)
	}
	if !slices.Equal(chains, want) {
		t.Errorf("chains %q, want %q", chains, want)
	}
	m1WantPidRule(t, r.log)
}

// TestM2ChromeStubRun runs the real path of m2_chrome.sh on the stubs: each row passes on
// the samples of a good run, then one row fails on its broken sample and one chain fails,
// and both runs go on to the last step.
func TestM2ChromeStubRun(t *testing.T) {
	t.Parallel()
	pass := filepath.Join(m2G1Samples, "pass")
	parts := m2Parts(t, pass)
	tools := m2Tools(t)
	files := map[string]string{
		"ax": m2NoFirst(t, m2Sample(pass, "uc42-panel.ax")), "go.txt": cc2Read(t, m2Sample(pass, "uc25.txt")),
		"toolsize.txt": cc2Read(t, m2Sample(pass, "uc32.txt")),
	}
	for _, c := range []struct {
		name   string
		broken string // A row with its broken sample in place of its part.
		chains map[string]string
		failed []string
	}{
		{name: "pass"},
		{name: "a broken row and a failed chain", broken: "UC23", chains: map[string]string{"CC2": "CC2 FAIL the stub fails"}, failed: []string{"UC23", "CC2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := m2Stubs(t, tools, pass, parts, files)
			if c.broken != "" { // The broken case of UC23 changes only the server log of its part.
				logs, err := filepath.Glob(filepath.Join(m2G1Samples, "broken", c.broken, "*"+m2.PartServer))
				if err != nil || len(logs) == 0 {
					t.Fatalf("no server log in broken/%s: %v", c.broken, err)
				}
				for _, log := range logs {
					cc2Write(t, filepath.Join(dir, "canned", strings.TrimSuffix(filepath.Base(log), m2.PartServer)+".requests"), cc2Read(t, log), 0o600)
				}
			}
			script := filepath.Join(m2Tree(t, m2ChainStubs(t, c.chains)), m2Chrome)
			r := m1RunScript(t, "", script, dir, "", dir)
			m2WantRun(t, r, dir, "G1: `make acceptance-m2`", m2G1Steps, c.failed, pass, parts)
			// T4 and BIND each start a Chrome first. UC27 and UC39 open example.com and the
			// host of UC39Href (A1).
			m2WantSeed(t, r, dir, []string{"https://example.com/", m2.UC39Href}, 2)
			if !strings.Contains(r.out, "\nSEED example.com answered\nSEED iana.org answered\n") {
				t.Errorf("no SEED lines of the two sites:\n%s", r.out)
			}
			if !strings.Contains(r.out, "\nPASS UC42: the panel has the rows act click and act type; no typed text in the window; image a1-ready.png. Evidence: g1/uc42.*, uc42-panel.ax. Image for the second subagent: a1-ready.png (A1 Ready, step UC42)\n") {
				t.Errorf("no PASS UC42 line with its image:\n%s", r.out)
			}
			for _, line := range r.log {
				if strings.HasPrefix(line, "go ") && line != "go test -count=1 -tags lbatest -v -run ^("+strings.Join(m2.UC25Tests, "|")+")$ ./internal/daemon/" {
					t.Errorf("go call %q", line)
				}
			}
		})
	}
}

// m2G2Stubs returns the stubs of a G2 run: g2stub.sh as uidrive in front of m1stub.sh. The
// probe of UC36 adds the start line of its wait to the audit log, and the press of Close
// group adds the end line, as the extension does at the close.
func m2G2Stubs(t *testing.T, tools string) string {
	t.Helper()
	pass := filepath.Join(m2G2Samples, "pass")
	dir := m2Stubs(t, tools, pass, m2Parts(t, pass), map[string]string{"ax": m2NoFirst(t, m2Sample(pass, "uc40-panel.ax"))})
	cc2Write(t, filepath.Join(dir, "m1", "uidrive"), cc2Read(t, filepath.Join("testdata", "m1stub.sh")), 0o700)
	cc2Write(t, filepath.Join(dir, "uidrive"), cc2Read(t, filepath.Join("testdata", "g2stub.sh")), 0o700)
	var starts []string
	for line := range strings.Lines(cc2Read(t, m2Sample(pass, "uc36"+m2.PartAudit))) {
		if !strings.Contains(line, `"event":"end"`) || !strings.Contains(line, `"tool":"wait_for"`) {
			starts = append(starts, line)
		}
	}
	cc2Write(t, filepath.Join(dir, "canned", "uc36.audit"), strings.Join(starts, ""), 0o600)
	return dir
}

// TestM2LifecycleStubRun runs the real path of m2_lifecycle.sh on the stubs: each row
// passes, then the route of UC36 fails in two ways and the run goes on to the chains. The
// stub header has a copy inside it, as on Chrome 158, so the pass needs --outer.
func TestM2LifecycleStubRun(t *testing.T) {
	t.Parallel()
	pass := filepath.Join(m2G2Samples, "pass")
	tools := m2Tools(t)
	for _, c := range []struct {
		name, mode string
		failed     []string
		fail       string // The FAIL UC36 line starts with it.
	}{
		{name: "pass"},
		{name: "a close with no effect", mode: "g2-route-fails", failed: []string{"UC36"},
			fail: "FAIL UC36: the tab LBA empty stayed in the strip after Close group (AXShowMenu exited 1)"},
		// The reason names the exit of the press, so it is never empty (#205).
		{name: "the header press exits 5", mode: "g2-press-many", failed: []string{"UC36"},
			fail: "FAIL UC36: the bubble of the group g2-uc36 did not open (AXShowMenu exited 5)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := m2G2Stubs(t, tools)
			script := filepath.Join(m2Tree(t, m2ChainStubs(t, nil)), m2Lifecycle)
			r := m1RunScript(t, "", script, dir, c.mode, dir)
			m2WantRun(t, r, dir, "G2: `make acceptance-m2-lifecycle`", m2G2Steps, c.failed, pass, m2Parts(t, pass))
			m2WantSeed(t, r, dir, nil, 1) // No row of G2 opens a site that is not loopback.
			setups := slices.DeleteFunc(slices.Clone(r.log), func(l string) bool { return !strings.HasPrefix(l, "scratch setup ") })
			if len(setups) != 4 || !strings.HasPrefix(setups[2], "scratch setup --ext "+filepath.Dir(filepath.Dir(script))+"/gate/keystub --profile Profile 2 ") ||
				!strings.HasPrefix(setups[3], "scratch setup --ext "+filepath.Join(dir, "gate", "out", "ext-a")+" --profile Profile 2 ") {
				t.Errorf("setups %q, want Default, Profile 1, then keystub before LBA in Profile 2", setups)
			}
			if c.mode == "" && !regexp.MustCompile(`\nPASS UC36: wait_for ended with unknown_tab -?\d+ ms after the start of the press of Close group, which took \d+ ms\. `).MatchString(r.out) {
				t.Errorf("no PASS UC36 line:\n%s", r.out)
			}
			if c.mode != "" && !strings.Contains(r.out, "\n"+c.fail) {
				t.Errorf("no line %q:\n%s", c.fail, r.out)
			}
		})
	}
}
