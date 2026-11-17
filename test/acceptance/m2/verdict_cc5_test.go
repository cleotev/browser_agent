package m2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The parser test of the CC5 verdict: one PASS sample and the two FAIL samples of the
// claim in testdata/cc5, then one row for each other reason. Each row changes one part
// of the PASS sample, so each check can fail on its own.

const cc5NameB = "cc5-bravo"

// cc5Sample returns one file of a sample folder.
func cc5Sample(t *testing.T, sample, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cc5", sample, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// cc5CallLine returns the probe line of one call step with its text block.
func cc5CallLine(step int, tool, block string) string {
	line, err := json.Marshal(map[string]any{"step": step, "kind": "call", "name": tool, "id": step + 1,
		"status": "result", "is_error": strings.Contains(block, `"code"`), "text": block})
	if err != nil {
		panic(err)
	}
	return string(line)
}

// cc5ListBlock returns a tab_list block of A with these events.
func cc5ListBlock(events string) string {
	return `{"events":` + events + `,"result":{"tabs":[]}}`
}

// cc5SwapStep returns out with the line of one call step replaced by line. An empty line
// drops the step.
func cc5SwapStep(t *testing.T, out []byte, step int, line string) []byte {
	t.Helper()
	var b bytes.Buffer
	found := false
	for raw := range bytes.Lines(out) {
		var l struct {
			Step int    `json:"step"`
			Kind string `json:"kind"`
		}
		if json.Unmarshal(raw, &l) == nil && l.Kind == "call" && l.Step == step {
			found = true
			if line != "" {
				b.WriteString(line + "\n")
			}
			continue
		}
		b.Write(raw)
	}
	if !found {
		t.Fatalf("no line of step %d", step)
	}
	return b.Bytes()
}

// cc5WantOne fails unless there is exactly one reason and it has want. An empty want
// is a PASS.
func cc5WantOne(t *testing.T, reasons []string, want string) {
	t.Helper()
	if want == "" {
		if len(reasons) != 0 {
			t.Errorf("reasons %q, want none", reasons)
		}
		return
	}
	if len(reasons) != 1 || !strings.Contains(reasons[0], want) {
		t.Errorf("reasons %q, want one with %q", reasons, want)
	}
}

func TestCC5VerdictSamples(t *testing.T) {
	for _, c := range []struct{ sample, want string }{
		{"pass", ""},
		{"events-empty", "events: []"},
		{"title-agent", "agent · cc5-bravo"},
	} {
		t.Run(c.sample, func(t *testing.T) {
			line, pass := CC5Verdict(filepath.Join("testdata", "cc5", c.sample), cc5NameB)
			if c.want == "" {
				if line != "CC5 PASS" || !pass {
					t.Errorf("line %q, pass %t, want CC5 PASS", line, pass)
				}
				return
			}
			reason, ok := strings.CutPrefix(line, "CC5 FAIL ")
			if !ok || pass || strings.Contains(reason, "; ") || !strings.Contains(reason, c.want) {
				t.Errorf("line %q, pass %t, want one reason with %q", line, pass, c.want)
			}
		})
	}
}

func TestCC5LostReasons(t *testing.T) {
	list, out := cc5Sample(t, "pass", "cc5-a.json"), cc5Sample(t, "pass", "cc5-a.out")
	closed, reasons := CC5LostReasons(list, out)
	if len(reasons) != 0 || !slices.Equal(closed, []int{12, 13}) {
		t.Fatalf("the PASS sample: closed %v, reasons %q", closed, reasons)
	}
	tabList := `{"call":"tab_list","timeout":"30s"}`
	lost := func(ids string) string { return `{"name":"group_lost","tab_ids":` + ids + `}` }
	for _, c := range []struct {
		name     string
		old, new string // A change of the list.
		step     int    // The step whose line becomes line.
		line     string
		want     string
	}{
		{name: "tab_ids in another order", step: 4, line: cc5CallLine(4, "tab_list", cc5ListBlock(`[`+lost(`[13,12]`)+`]`))},
		{name: "tab_list with args", old: tabList, new: `{"call":"tab_list","args":{},"timeout":"30s"}`, want: "has args"},
		{name: "no tab_list call", old: `"call":"tab_list"`, new: `"call":"page_text"`, want: "no tab_list call"},
		{name: "no tab_open before the tab_list", old: `"call":"tab_open"`, new: `"call":"navigate"`, want: "no tab_open"},
		{name: "tab_open error", step: 1, line: cc5CallLine(1, "tab_open", `{"events":[],"code":"no_browser"}`), want: "tab_open of A at step 1"},
		{name: "tab_open with no tab_id", step: 2, line: cc5CallLine(2, "tab_open", `{"events":[],"result":{}}`), want: "no tab_id"},
		{name: "no line for the tab_list", step: 4, want: "no result of the tab_list"},
		{name: "tab_list failure", step: 4, line: cc5CallLine(4, "tab_list", `{"events":[`+lost(`[12,13]`)+`],"code":"no_browser"}`),
			want: "failed with no_browser"},
		{name: "no events key", step: 4, line: cc5CallLine(4, "tab_list", `{"result":{"tabs":[]}}`), want: "no events key"},
		{name: "no events", step: 4, line: cc5CallLine(4, "tab_list", cc5ListBlock(`[]`)), want: "events: []"},
		{name: "debugger_detached first", step: 4, line: cc5CallLine(4, "tab_list",
			cc5ListBlock(`[{"name":"debugger_detached","tab_ids":[12],"reason":"canceled_by_user"},`+lost(`[12,13]`)+`]`)), want: "events[0]"},
		{name: "one tab of two", step: 4, line: cc5CallLine(4, "tab_list", cc5ListBlock(`[`+lost(`[12]`)+`]`)), want: "tab_ids"},
		{name: "a tab too many", step: 4, line: cc5CallLine(4, "tab_list", cc5ListBlock(`[`+lost(`[12,13,99]`)+`]`)), want: "tab_ids"},
		{name: "two group_lost", step: 4, line: cc5CallLine(4, "tab_list", cc5ListBlock(`[`+lost(`[12,13]`)+`,`+lost(`[12,13]`)+`]`)),
			want: "2 times"},
		{name: "block that is not JSON", step: 4, line: cc5CallLine(4, "tab_list", "not json"), want: "cannot be read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, o := list, out
			if c.old != "" {
				if !bytes.Contains(l, []byte(c.old)) {
					t.Fatalf("the list has no %q", c.old)
				}
				l = bytes.ReplaceAll(l, []byte(c.old), []byte(c.new))
			}
			if c.step != 0 {
				o = cc5SwapStep(t, o, c.step, c.line)
			}
			_, reasons := CC5LostReasons(l, o)
			cc5WantOne(t, reasons, c.want)
		})
	}
}

func TestCC5OrphanReasons(t *testing.T) {
	agent := "[0] role=AXTabGroup depth=5 AXDescription=\" group agent · cc5-bravo - 1 Tab\" frame=10,20,30,40\n"
	end := `{"kind":"end","steps":2,"answered":2,"missing":0,"exit_code":0}`
	for _, c := range []struct {
		name, file string
		old, new   string // An empty old replaces the whole file.
		want       string
	}{
		{name: "the tab in the other role", file: cc5Tab, old: "role=AXRadioButton", new: "role=AXTab"},
		{name: "tab_open error", file: cc5OutB, old: `\"tab_id\":14,`, new: `\"code\":\"timeout\",`, want: "tab_open of B"},
		{name: "no end line", file: cc5OutB, old: end, new: "", want: "no end line"},
		{name: "killed", file: cc5OutB, old: end, new: strings.Replace(end, `"exit_code":0`, `"exit_code":-1,"signal":"killed"`, 1),
			want: "signal killed"},
		{name: "exit 1", file: cc5OutB, old: end, new: strings.Replace(end, `"exit_code":0`, `"exit_code":1`, 1), want: "exit 1"},
		{name: "no agent row before", file: cc5Before, want: "before B exited"},
		{name: "agent row after", file: cc5After, new: agent, want: "agent · cc5-bravo"},
		{name: "empty read after", file: cc5After, want: "no title disconnected"},
		{name: "the title of A only", file: cc5After, old: "cc5-bravo", new: "cc5-alpha", want: "disconnected · cc5-bravo"},
		// The button of a saved group in the bookmarks bar keeps the name.
		{name: "the title on a button", file: cc5After, old: "role=AXTabGroup", new: "role=AXButton", want: "no title disconnected"},
		{name: "empty tab read", file: cc5Tab, want: "not in the strip"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string][]byte{}
			for _, name := range []string{cc5ListB, cc5OutB, cc5Before, cc5After, cc5Tab} {
				files[name] = cc5Sample(t, "pass", name)
			}
			switch text := files[c.file]; {
			case c.old == "":
				files[c.file] = []byte(c.new)
			case !bytes.Contains(text, []byte(c.old)):
				t.Fatalf("%s has no %q", c.file, c.old)
			default:
				files[c.file] = bytes.Replace(text, []byte(c.old), []byte(c.new), 1)
			}
			cc5WantOne(t, CC5OrphanReasons(files[cc5ListB], files[cc5OutB], files[cc5Before], files[cc5After], files[cc5Tab], cc5NameB), c.want)
		})
	}
}

func TestCC5Line(t *testing.T) {
	for _, c := range []struct {
		reasons []string
		want    string
	}{
		{nil, "CC5 PASS"},
		{[]string{"one"}, "CC5 FAIL one"},
		{[]string{"one", "two"}, "CC5 FAIL one; two"},
		{[]string{"one\ntwo\r\nthree"}, "CC5 FAIL one two  three"},
	} {
		if got := CC5Line(c.reasons); got != c.want {
			t.Errorf("CC5Line(%q) = %q, want %q", c.reasons, got, c.want)
		}
	}
}

// A missing file names its base name only, and the reads of the content do not run.
func TestCC5VerdictMissingFile(t *testing.T) {
	dir := t.TempDir()
	for _, name := range cc5Files {
		if name == cc5Tab {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), cc5Sample(t, "events-empty", name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if line, pass := CC5Verdict(dir, cc5NameB); line != "CC5 FAIL no file cc5-b-tab.ax" || pass {
		t.Errorf("line %q, pass %t", line, pass)
	}
}
