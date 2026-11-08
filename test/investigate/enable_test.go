package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/audit"
)

const samplePath = "testdata/audit-sample.jsonl"

// endLine returns one end line of tool with this raw cdp value. It writes the
// form that audit writes, without the keys that this step does not read.
func endLine(tool, cdp string) string {
	return `{"event":"end","ts":1.5,"id":"X","tool":"` + tool + `","cdp":` + cdp + "}\n"
}

// cutLine is endLine for a line that the audit log cut.
func cutLine(tool, cdp string) string {
	return `{"event":"end","ts":1.5,"id":"X","tool":"` + tool + `","truncated":true,"cdp":` + cdp + "}\n"
}

// runLog writes text to a file and runs enable on it.
func runLog(t *testing.T, text string) (code int, stdout, stderr string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return runMain("enable", path)
}

// rowsOf runs enable and returns its output by tool.
func rowsOf(t *testing.T, text string) map[string]string {
	t.Helper()
	code, stdout, stderr := runLog(t, text)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	rows := map[string]string{}
	for line := range strings.Lines(stdout) {
		fields := strings.Fields(line)
		rows[strings.TrimPrefix(fields[0], "tool=")] = strings.TrimSuffix(line, "\n")
	}
	return rows
}

// wantRow checks the row of a tool.
func wantRow(t *testing.T, rows map[string]string, tool, want string) {
	t.Helper()
	if got := rows[tool]; got != want {
		t.Errorf("row of %s:\n got %s\nwant %s", tool, got, want)
	}
}

func TestEnableSampleLog(t *testing.T) {
	code, stdout, stderr := runMain("enable", samplePath)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	want := `tool=browser_status calls=2 known=1 unknown=1 truncated=0 cdp= enable=none row=yes
tool=browser_launch calls=1 known=1 unknown=0 truncated=0 cdp= enable=none row=no
tool=tab_open calls=1 known=1 unknown=0 truncated=0 cdp= enable=none row=yes
tool=tab_close calls=1 known=0 unknown=1 truncated=0 cdp= enable=unknown row=yes
tool=tab_list calls=1 known=1 unknown=0 truncated=0 cdp= enable=none row=yes
tool=navigate calls=3 known=2 unknown=1 truncated=0 cdp=Page.getNavigationHistory,Page.navigate,Page.navigateToHistoryEntry enable=none row=yes
tool=page_text calls=2 known=1 unknown=0 truncated=1 cdp=Accessibility.getFullAXTree,Page.enable enable=Page.enable row=yes
`
	if stdout != want {
		t.Errorf("output:\n%s\nwant:\n%s", stdout, want)
	}
}

// TestEnableSampleForm keeps the sample in the form of the real log: every key is
// a key of audit.Start or audit.End, so it holds no joined or rules key, and each id
// is a string.
func TestEnableSampleForm(t *testing.T) {
	data, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatal(err)
	}
	number := 0
	for line := range bytes.Lines(data) {
		number++
		var head audit.Head
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatalf("line %d: %v", number, err)
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		if head.Event == audit.EventStart {
			err = dec.Decode(new(audit.Start))
		} else {
			err = dec.Decode(new(audit.End))
		}
		if err != nil {
			t.Errorf("line %d: %v", number, err)
		}
	}
}

func TestEnableAllToolsShown(t *testing.T) {
	rows := rowsOf(t, endLine("navigate", `["Page.navigate"]`))
	for _, tool := range m1Tools {
		if tool == "navigate" {
			continue
		}
		row := "yes"
		if tool == noRowTool {
			row = "no"
		}
		wantRow(t, rows, tool, "tool="+tool+" calls=0 known=0 unknown=0 truncated=0 cdp= enable=unknown row="+row)
	}
	wantRow(t, rows, "navigate", "tool=navigate calls=1 known=1 unknown=0 truncated=0 cdp=Page.navigate enable=none row=yes")
	if len(rows) != len(m1Tools) {
		t.Errorf("rows = %d, want %d", len(rows), len(m1Tools))
	}
}

func TestEnableOnlyNull(t *testing.T) {
	rows := rowsOf(t, endLine("tab_list", "null")+endLine("tab_list", "null"))
	wantRow(t, rows, "tab_list", "tool=tab_list calls=2 known=0 unknown=2 truncated=0 cdp= enable=unknown row=yes")
}

// TestEnableMissingKey reads a line with no cdp key as a null list.
func TestEnableMissingKey(t *testing.T) {
	rows := rowsOf(t, `{"event":"end","id":"X","tool":"tab_list"}`+"\n")
	wantRow(t, rows, "tab_list", "tool=tab_list calls=1 known=0 unknown=1 truncated=0 cdp= enable=unknown row=yes")
}

func TestEnableEmptyList(t *testing.T) {
	rows := rowsOf(t, endLine("tab_list", "[]"))
	wantRow(t, rows, "tab_list", "tool=tab_list calls=1 known=1 unknown=0 truncated=0 cdp= enable=none row=yes")
}

func TestEnableTruncated(t *testing.T) {
	cases := []struct{ name, log, want string }{
		{"empty list proves nothing", cutLine("tab_list", "[]"),
			"calls=1 known=0 unknown=0 truncated=1 cdp= enable=unknown"},
		{"cut list proves nothing", cutLine("tab_list", `["Page.navigate"]`),
			"calls=1 known=0 unknown=0 truncated=1 cdp=Page.navigate enable=unknown"},
		{"an enable on a cut list counts", cutLine("tab_list", `["Page.enable"]`),
			"calls=1 known=0 unknown=0 truncated=1 cdp=Page.enable enable=Page.enable"},
		{"null stays unknown", cutLine("tab_list", "null"),
			"calls=1 known=0 unknown=1 truncated=0 cdp= enable=unknown"},
		{"a whole list decides", cutLine("tab_list", "[]") + endLine("tab_list", "[]"),
			"calls=2 known=1 unknown=0 truncated=1 cdp= enable=none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := rowsOf(t, tc.log)
			wantRow(t, rows, "tab_list", "tool=tab_list "+tc.want+" row=yes")
		})
	}
}

func TestEnableIgnoresStart(t *testing.T) {
	start := `{"event":"start","ts":1.5,"id":"X","tool":"tab_list","args":{"cdp":["Page.enable"]},"cdp":["Page.enable"]}` + "\n"
	rows := rowsOf(t, start+endLine("tab_list", "[]")+start)
	wantRow(t, rows, "tab_list", "tool=tab_list calls=1 known=1 unknown=0 truncated=0 cdp= enable=none row=yes")
}

func TestEnableSorted(t *testing.T) {
	rows := rowsOf(t, endLine("navigate", `["Runtime.enable","Page.navigate","Page.enable"]`)+
		endLine("navigate", `["Page.navigate","Accessibility.getFullAXTree"]`))
	wantRow(t, rows, "navigate", "tool=navigate calls=2 known=2 unknown=0 truncated=0 "+
		"cdp=Accessibility.getFullAXTree,Page.enable,Page.navigate,Runtime.enable enable=Page.enable,Runtime.enable row=yes")
}

// TestEnableOtherTool counts a call to a name that M1 does not have. The daemon logs
// such a call, and the line is valid.
func TestEnableOtherTool(t *testing.T) {
	code, stdout, stderr := runLog(t, endLine("nope", "null")+endLine("nope", "null"))
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.HasSuffix(stdout, "\nother calls=2\n") {
		t.Errorf("output:\n%s", stdout)
	}
	if strings.Contains(stdout, "nope") {
		t.Errorf("output names the tool:\n%s", stdout)
	}
}

// TestEnableMaskedForms reads the forms that the audit mask writes (spec section 6,
// item 8). Masked args and a masked url change no row, and a masked tool name counts
// as another tool.
func TestEnableMaskedForms(t *testing.T) {
	start := `{"event":"start","ts":1.5,"id":"X","tool":"tab_list","url":"***","args":"***"}` + "\n"
	end := endLine("tab_list", "[]")
	want := rowsOf(t, end)
	want["other"] = "other calls=1"
	if got := rowsOf(t, start+end+endLine("***", "null")); !maps.Equal(got, want) {
		t.Errorf("rows:\n got %v\nwant %v", got, want)
	}
}

func TestEnableEmpty(t *testing.T) {
	start := `{"event":"start","id":"X","tool":"tab_list","args":{}}` + "\n"
	for name, text := range map[string]string{"no line": "", "only a start line": start} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runLog(t, text)
			if code != 1 || stdout != "" {
				t.Errorf("exit code = %d, stdout %q", code, stdout)
			}
			if !strings.Contains(stderr, "no end line") {
				t.Errorf("stderr = %q", stderr)
			}
		})
	}
}

func TestEnableMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	code, stdout, stderr := runMain("enable", path)
	if code != 1 || stdout != "" {
		t.Errorf("exit code = %d, stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, path) {
		t.Errorf("stderr = %q, want the path", stderr)
	}
}

func TestEnableBadLine(t *testing.T) {
	good := endLine("tab_list", "[]")
	for name, bad := range map[string]string{
		"not JSON":        "nope\n",
		"blank":           "\n",
		"null":            "null\n",
		"array":           "[]\n",
		"number id":       `{"event":"end","id":5,"tool":"tab_list","cdp":[]}` + "\n",
		"unknown event":   `{"event":"other","tool":"tab_list","cdp":[]}` + "\n",
		"no event":        `{"tool":"tab_list","cdp":[]}` + "\n",
		"cdp not a list":  `{"event":"end","tool":"tab_list","cdp":"Page.navigate"}` + "\n",
		"cdp of a number": `{"event":"end","tool":"tab_list","cdp":[1]}` + "\n",
		"cut line":        `{"event":"end","tool":"tab_li`,
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runLog(t, good+good+bad+good)
			if code != 1 || stdout != "" {
				t.Errorf("exit code = %d, stdout %q", code, stdout)
			}
			if !strings.Contains(stderr, ": line 3: ") {
				t.Errorf("stderr = %q, want line 3", stderr)
			}
		})
	}
}
