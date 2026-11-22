package m2

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The parser test of the CC7 verdict. testdata/cc7/pass is the PASS sample of each part.
// Each other folder there is a FAIL sample: it holds only the files that differ from pass,
// and cc7Sample lays them over a copy of pass. Each FAIL sample fails its own part, with
// the broken case of the claim or of a criterion, and leaves the other parts passing.

// cc7Sample returns a copy of the pass sample with the files of a FAIL sample over it.
func cc7Sample(t *testing.T, sample string) string {
	t.Helper()
	dir := t.TempDir()
	for _, sample := range slices.Compact([]string{"pass", sample}) {
		from := filepath.Join("testdata", "cc7", sample)
		err := filepath.WalkDir(from, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(from, path)
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(rel)), 0o700); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dir, rel), data, 0o600)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// cc7Edit changes one file of a sample copy.
func cc7Edit(t *testing.T, dir, part, name string, edit func(*testing.T, string) string) {
	t.Helper()
	path := filepath.Join(dir, part, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := edit(t, string(data))
	if changed == string(data) {
		t.Fatalf("the edit of %s/%s changed nothing", part, name)
	}
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
}

// cc7Swap returns an edit that puts a block in the place of one call step.
func cc7Swap(step int, tool, block string) func(*testing.T, string) string {
	return func(t *testing.T, out string) string {
		return string(swapStep(t, []byte(out), step, callLine(step, tool, block)))
	}
}

// cc7Replace returns an edit that replaces the first from with to.
func cc7Replace(from, to string) func(*testing.T, string) string {
	return func(_ *testing.T, s string) string { return strings.Replace(s, from, to, 1) }
}

// cc7WantLines checks the lines of a verdict: each part passes, but the part that must
// fail, whose line has each text of want.
func cc7WantLines(t *testing.T, dir, part string, want ...string) {
	t.Helper()
	lines, _, pass := CC7Lines(dir)
	if len(lines) != len(CC7Parts) {
		t.Fatalf("lines %q, want one for each of %v", lines, CC7Parts)
	}
	if pass != (part == "") {
		t.Errorf("pass %t with the failing part %q", pass, part)
	}
	for i, p := range CC7Parts {
		id := "CC7-" + p
		if p != part {
			if lines[i] != id+" PASS" {
				t.Errorf("line %q, want %s PASS", lines[i], id)
			}
			continue
		}
		if !strings.HasPrefix(lines[i], id+" FAIL ") {
			t.Errorf("line %q, want %s FAIL", lines[i], id)
		}
		for _, w := range want {
			if !strings.Contains(lines[i], w) {
				t.Errorf("line %q, want %q in it", lines[i], w)
			}
		}
	}
}

// One PASS sample and the FAIL samples. The first four are the broken cases of the
// claim: no re-attach after the Cancel, a call that hangs to the limit, no dialog result
// after Resume, and a group that keeps agent · after its client is gone. The others fail
// one criterion each.
func TestCC7VerdictSamples(t *testing.T) {
	for _, c := range []struct {
		sample, part string
		want         []string
	}{
		{"pass", "", nil},
		{"cancel-no-reattach", "cancel", []string{"the read_page after the refusal has no Page.enable, Target.setAutoAttach in its cdp list [Accessibility.getFullAXTree], so it did not attach again in full"}},
		{"hang", "resume", []string{"the read_page of cc7-resume took 30012 ms, want less than 30000", "the read_page after Resume returned timeout"}},
		{"no-dialog", "resume", []string{"the act dialog after Resume returned bad_args", "the server log has no page=dialog&ev=confirm&v=true"}},
		{"reload-agent", "reload", []string{`the group "group agent · cc7-reload - 1 Tab" keeps the title agent · with no live client`, "no header disconnected · cc7-reload after the reload"}},
		{"group-no-lost", "group", []string{"the tab_list of cc7-group returned events: []"}},
		{"drag-lost", "drag", []string{"the calls of the part have group_lost 1 times, want none", "the tab_list after the drag lists [], want [35] as before it"}},
		{"host-agent", "host", []string{"returned a result, want unknown_tab", "the group of cc7-host still reads agent · cc7-host after the port loss"}},
		{"worker-acted", "worker", []string{"returned a result, want unknown_tab", "buttons.html reported mousedown after the worker restart"}},
		{"client-same-group", "client", []string{"the new daemon got group 511 of the first, want a new group"}},
	} {
		t.Run(c.sample, func(t *testing.T) {
			cc7WantLines(t, cc7Sample(t, c.sample), c.part, c.want...)
		})
	}
}

// The facts of a PASS name what G2 records: the cdp list of the re-attach, the times and
// the branch after Resume, the group ids, and the windows of the drag.
func TestCC7Notes(t *testing.T) {
	_, notes, _ := CC7Lines(cc7Sample(t, "pass"))
	text := strings.Join(notes, "\n")
	for _, want := range []string{
		"CC7-cancel: cdp of the read_page after the refusal: [Page.enable Target.setAutoAttach Accessibility.getFullAXTree]",
		"the read_page after Resume: dialog_open in 3012 ms",
		"act dialog returned dialog_open with the fix of the mark, and uidrive answered the confirm",
		"the act dialog after Resume: dialog_open in 3 ms",
		"CC7-group: group [501], then 502",
		"CC7-drag: windows 1, then 2",
		"CC7-client: group 511, then 512",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("notes\n%s\nwant %q", text, want)
		}
	}
}

// A part folder that the script could not finish, or that misses a file, fails with that
// reason only.
func TestCC7PartFolder(t *testing.T) {
	dir := cc7Sample(t, "pass")
	if err := os.WriteFile(filepath.Join(dir, "drag", "fail.txt"), []byte("uidrive drag exited with 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cc7WantLines(t, dir, "drag", "CC7-drag FAIL the script: uidrive drag exited with 1")
	dir = cc7Sample(t, "pass")
	if err := os.Remove(filepath.Join(dir, "client", "gone.ax")); err != nil {
		t.Fatal(err)
	}
	cc7WantLines(t, dir, "client", "CC7-client FAIL no file gone.ax")
	if lines, _, pass := CC7Lines(t.TempDir()); pass || lines[0] != "CC7-cancel FAIL no file probe.json; no file probe.out; no file audit.jsonl" {
		t.Errorf("an empty folder: %q, pass %t", lines, pass)
	}
}

// The other reasons of each part, one row each, on the pass sample.
func TestCC7Reasons(t *testing.T) {
	const (
		detached = `{"events":[{"name":"debugger_detached","tab_ids":[21],"reason":"canceled_by_user"}],"tab_id":21,"page":{"items":[{}]},"result":{}}`
		items    = `{"events":[],"tab_id":23,"page":{"untrusted":true,"items":[{"ref":"e1","role":"button","name":"Ask"}]},"result":{"generation":2}}`
		answered = `{"events":[],"tab_id":23,"page":{"untrusted":true},"result":{"ok":true,"page_changed":false,"generation":1}}`
		otherFix = `{"events":[],"code":"dialog_open","message":"m","fix":"Call act with action dialog.","source":"builtin"}`
	)
	// audit returns an edit of the end lines of a tool in an audit log.
	audit := func(tool, from, to string) func(*testing.T, string) string {
		re := regexp.MustCompile(`("event":"end"[^\n]*"tool":"` + tool + `"[^\n]*)` + regexp.QuoteMeta(from))
		return func(_ *testing.T, s string) string { return re.ReplaceAllString(s, "${1}"+to) }
	}
	dropLast := func(_ *testing.T, s string) string {
		return s[:strings.LastIndex(strings.TrimSuffix(s, "\n"), "\n")+1]
	}
	for _, c := range []struct {
		name, part, file string
		edit             func(*testing.T, string) string
		want             []string // Empty: the part passes.
	}{
		{"detached twice", "cancel", "probe.out", cc7Swap(6, "read_page", detached),
			[]string{"the calls of the part have debugger_detached 2 times, want once after the Cancel"}},
		{"no refusal", "cancel", "probe.out", cc7Swap(5, "act", `{"events":[],"tab_id":21,"result":{"ok":true}}`),
			[]string{"the act after the Cancel returned a result, want debugger_detached", "debugger_detached 0 times"}},
		{"one attach command", "cancel", "audit.jsonl", audit("read_page", `"cdp":["Page.enable","Target.setAutoAttach",`, `"cdp":["Page.enable",`),
			[]string{"the read_page after the refusal has no Target.setAutoAttach in its cdp list"}},
		{"act dialog answers", "resume", "probe.out", cc7Swap(6, "act", answered), nil},
		{"read with items late", "resume", "probe.out", cc7Swap(5, "read_page", items),
			[]string{"the read_page after Resume returned a result in 3012 ms, want less than 2000"}},
		{"dialog_open too late", "resume", "audit.jsonl", audit("read_page", `"ms":3012,`, `"ms":5000,`),
			[]string{"the read_page after Resume returned dialog_open in 5000 ms, want less than 5000"}},
		{"mark answer late", "resume", "audit.jsonl", audit("act", `"ms":3,`, `"ms":2000,`),
			[]string{"the act dialog after Resume returned dialog_open in 2000 ms, want less than 2000"}},
		{"other fix", "resume", "probe.out", cc7Swap(6, "act", otherFix),
			[]string{`returned dialog_open with the fix "Call act with action dialog."`}},
		{"no window came", "drag", "windows-after.txt", cc7Replace("onscreen=true", "onscreen=false"),
			[]string{"windows-after.txt has 1 big windows and windows-before.txt 1, so the drag moved the group to no other window"}},
		{"no title before", "worker", "before.ax", cc7Replace("agent", "disconnected"),
			[]string{"no header agent · cc7-worker in before.ax, so the reads are no evidence"}},
		{"first daemon killed", "client", "first.out", cc7Replace(`"exit_code":0}`, `"exit_code":-1,"signal":"terminated"}`),
			[]string{"the first daemon ended with exit -1 and signal terminated, want exit 0 from its stdin close"}},
		{"no new agent group", "client", "after.ax", cc7Replace("agent · cc7-client", "other"),
			[]string{"after.ax does not have both a header agent · cc7-client for the new daemon and disconnected · cc7-client for the first"}},
		{"no end line", "host", "audit.jsonl", dropLast, []string{"the read_page of cc7-host has no audit end line, so it did not end"}},
		{"no audit line", "reload", "audit.jsonl", func(_ *testing.T, s string) string {
			return strings.ReplaceAll(s, `"client":"cc7-reload"`, `"client":"other"`)
		}, []string{"no audit line of cc7-reload"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := cc7Sample(t, "pass")
			cc7Edit(t, dir, c.part, c.file, c.edit)
			if c.want == nil {
				cc7WantLines(t, dir, "")
				return
			}
			cc7WantLines(t, dir, c.part, c.want...)
		})
	}
}

// On Chrome 158 a group header is an AXTabGroup with a copy inside it, with the same
// AXTitle and AXDescription (test/gate/README.md, The group header on Chrome 158). The
// reload part reads the pair as one header, so an agent pair gives one reason, not four.
func TestCC7ReloadOneReasonPerHeader(t *testing.T) {
	// row is the one header row of the samples, and pair the outer row and its copy.
	row := func(title string) string {
		return `[7] role=AXTabGroup depth=5 AXDescription=" group ` + title + ` - 1 Tab" frame=1010,40,120,28`
	}
	pair := func(title string) string {
		text := `" group ` + title + ` - 1 Tab, •  LBA text - Expanded"`
		return `[7] role=AXTabGroup depth=9 AXTitle=` + text + ` AXDescription=` + text + ` frame=321,52,144,41` + "\n" +
			`[8] role=AXTabGroup depth=10 AXTitle=` + text + ` AXDescription=` + text + ` frame=337,62,112,20`
	}
	dir := cc7Sample(t, "pass")
	cc7Edit(t, dir, "reload", cc7AfterAX, cc7Replace(row("disconnected · cc7-reload"), pair("disconnected · cc7-reload")))
	cc7WantLines(t, dir, "")

	dir = cc7Sample(t, "reload-agent")
	cc7Edit(t, dir, "reload", cc7AfterAX, cc7Replace(row("agent · cc7-reload"), pair("agent · cc7-reload")))
	cc7WantLines(t, dir, "reload",
		`the group "group agent · cc7-reload - 1 Tab, •  LBA text - Expanded" keeps the title agent · with no live client after the reload`,
		"no header disconnected · cc7-reload after the reload")
	lines, _, _ := CC7Lines(dir)
	if line := lines[slices.Index(CC7Parts, "reload")]; strings.Count(line, "keeps the title") != 1 {
		t.Errorf("line %q has %d reasons keeps the title, want 1", line, strings.Count(line, "keeps the title"))
	}
}

func TestCC7BigWindows(t *testing.T) {
	rows := "id=1 x=0 y=0 w=800 h=600 scale=2 layer=0 onscreen=true\n" +
		"id=2 x=0 y=0 w=800 h=199 scale=2 layer=0 onscreen=true\n" + // A popup or a hover card.
		"id=3 x=0 y=0 w=800 h=600 scale=2 layer=3 onscreen=true\n" + // Not a normal window.
		"id=4 x=0 y=0 w=800 h=600 scale=2 layer=0 onscreen=false\n" +
		"id=5 x=0 y=0 w=800 h=200.0 scale=2 layer=0 onscreen=true\n" +
		"uidrive: a message\n"
	if n := cc7BigWindows([]byte(rows)); n != 2 {
		t.Errorf("%d big windows, want 2", n)
	}
}

// The limits, the first-attach commands, and the fix of the mark of the verdict are those
// of the extension, so a change there fails here first.
func TestCC7ExtensionPins(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "extension", "src", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	src := read("cdp.ts")
	m := regexp.MustCompile(`export const ENABLE_LIMIT_MS = ([0-9_]+);`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("no ENABLE_LIMIT_MS in cdp.ts")
	}
	if n, _ := strconv.Atoi(strings.ReplaceAll(m[1], "_", "")); n != cc7EnableLimitMS {
		t.Errorf("ENABLE_LIMIT_MS is %d, cc7EnableLimitMS %d", n, cc7EnableLimitMS)
	}
	block := src[strings.Index(src, "const ATTACH_COMMANDS"):]
	block = block[:strings.Index(block, "];")]
	var names []string
	for _, m := range regexp.MustCompile(`\["([A-Za-z.]+)"`).FindAllStringSubmatch(block, -1) {
		names = append(names, m[1])
	}
	if !slices.Equal(names, cc7FirstAttach) {
		t.Errorf("ATTACH_COMMANDS %v, cc7FirstAttach %v", names, cc7FirstAttach)
	}
	// The old fix of the mark stays in PERSON_FIXES for item 4, so the pin reads the block
	// of MARK_FIXES only (#223).
	src = read("dispatch.ts")
	i := strings.Index(src, "const MARK_FIXES")
	if i < 0 {
		t.Fatal("no MARK_FIXES in dispatch.ts")
	}
	block, _, _ = strings.Cut(src[i:], "};")
	if !strings.Contains(block, `other: "`+cc7AskFix+`"`) {
		t.Errorf("the fix of the mark %q is not MARK_FIXES.other in dispatch.ts", cc7AskFix)
	}
}
