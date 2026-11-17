//go:build lbatest

package m2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/pairing"
)

// The browser header values of the samples. The name stays on its own line, because
// the scan of test/gate/static_test.go reads each line.
const (
	cc6ChromeName = "Google Chrome"
	cc6OutDir     = "/var/folders/ab/cdefgh/T/lba-gate/out"
)

// cc6Case returns the folder of one sample under testdata/cc6.
func cc6Case(name string) string { return filepath.Join("testdata", "cc6", name) }

// cc6Load reads one sample.
func cc6Load(t *testing.T, name string) CC6Facts {
	t.Helper()
	f, err := ReadCC6Facts(cc6Case(name))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// cc6Step is one line of a step, with the fields and the order of the probe
// (test/probe, stepLine).
type cc6Step struct {
	Step    int     `json:"step"`
	Kind    string  `json:"kind"`
	Name    string  `json:"name,omitempty"`
	ID      *int    `json:"id,omitempty"`
	Status  string  `json:"status"`
	IsError *bool   `json:"is_error,omitempty"`
	Text    *string `json:"text,omitempty"`
	Detail  string  `json:"detail,omitempty"`
}

// cc6Call returns the result line of a browser_status call at step n. The probe gives
// the handshake id 1, and the calls of the cc6.sh list take 2 and 3.
func cc6Call(n int, text string, isError bool) cc6Step {
	id := map[int]int{1: 2, 3: 3}[n]
	return cc6Step{Step: n, Kind: "call", Name: cc6StatusTool, ID: &id, Status: "result", IsError: &isError, Text: &text}
}

// cc6Wait returns the line of a wait step that has resumed.
func cc6Wait(n int, file string) cc6Step {
	path := cc6OutDir + "/" + file
	return cc6Step{Step: n, Kind: "wait", Name: path, Status: "resumed", Detail: path}
}

// cc6Status returns a browser_status text block in the form of the daemon
// (internal/daemon/result.go). A nil profile or label is null.
func cc6Status(t *testing.T, paired bool, profile, label *string) string {
	t.Helper()
	browser := map[string]any{"label": label, "os": "macOS", "host": "mac", "profile": profile, "chrome_version": "1.2.3.4"}
	browser["name"] = cc6ChromeName
	return cc6Encode(t, map[string]any{
		"events":  []any{},
		"browser": browser,
		"result": map[string]any{
			"paired": paired, "protocol_version": 2, "extension_version": "0.1.0", "group": []any{},
			"permissions": "loopback only (M2.1)",
		},
	})
}

// cc6Good is the browser_status text of a good pick.
func cc6Good(t *testing.T) string {
	t.Helper()
	return cc6Status(t, true, new(CC6Profile), new(CC6Label))
}

func cc6Encode(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// cc6Probe returns the probe output of the cc6.sh list: the handshake, step 1 with an
// unpaired browser, the wait of step 2, the given lines of step 3, the wait of step 4,
// and the end line. Each line comes from json.Marshal.
func cc6Probe(t *testing.T, step3 ...cc6Step) []byte {
	t.Helper()
	lines := []any{
		cc6Step{Step: 0, Kind: "initialize", ID: new(1), Status: "result"},
		cc6Call(1, cc6Status(t, false, nil, nil), false),
		cc6Wait(2, "cc6.go"),
	}
	for _, line := range step3 {
		lines = append(lines, line)
	}
	lines = append(lines, cc6Wait(4, "cc6.done"),
		map[string]any{"kind": "end", "steps": 4, "answered": 4, "missing": 0, "exit_code": 0})
	var out bytes.Buffer
	for _, line := range lines {
		out.WriteString(cc6Encode(t, line) + "\n")
	}
	return out.Bytes()
}

// cc6Records returns a pairing file in the form of the pairing Store.
func cc6Records(t *testing.T, records ...pairing.Record) []byte {
	t.Helper()
	if records == nil {
		records = []pairing.Record{}
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(data, '\n')
}

// cc6Record is the record of a good pick.
func cc6Record() pairing.Record {
	return pairing.Record{BrowserID: "pick-browser", Label: CC6Label, ProfileDirectory: CC6Profile}
}

func TestCC6VerdictPass(t *testing.T) {
	t.Parallel()
	if got := CC6VerdictDir(cc6Case("pass")); got != CC6Pass {
		t.Errorf("pass: %q, want %q", got, CC6Pass)
	}
	f := cc6Load(t, "pass")
	if f.Before != nil || f.Mode != "600" {
		t.Errorf("pass: before %q, mode %q, want no file and 600", f.Before, f.Mode)
	}
	// The helpers of the tests below give a PASS too, so each mutation changes one fact.
	f.After, f.Probe = cc6Records(t, cc6Record()), cc6Probe(t, cc6Call(3, cc6Good(t), false))
	if got := CC6Verdict(f); got != CC6Pass {
		t.Errorf("the helpers: %q, want %q", got, CC6Pass)
	}
}

// The two FAIL samples of issue 144.
func TestCC6VerdictIssueSamples(t *testing.T) {
	t.Parallel()
	got := CC6VerdictDir(cc6Case("no-change"))
	if !strings.HasPrefix(got, "CC6 FAIL ") {
		t.Errorf("no-change: %q, want a CC6 FAIL", got)
	}
	for _, want := range []string{"the pairing file did not change", "the panel shows " + CC6Label} {
		if !strings.Contains(got, want) {
			t.Errorf("no-change: %q, want %q", got, want)
		}
	}
	got = CC6VerdictDir(cc6Case("label-only-in-panel"))
	if !strings.HasPrefix(got, "CC6 FAIL ") || !strings.Contains(got, "the label is only in the panel") {
		t.Errorf("label-only-in-panel: %q, want the label only in the panel", got)
	}
	if strings.Contains(got, "did not change") {
		t.Errorf("label-only-in-panel: %q, the file changed", got)
	}
}

// Each mutation of the pass sample breaks one fact, so it must give exactly one reason.
func TestCC6VerdictEachCheck(t *testing.T) {
	t.Parallel()
	// Each change holds its bytes, so no helper runs on the parent t in a subtest.
	probe := func(step3 ...cc6Step) func(*CC6Facts) {
		data := cc6Probe(t, step3...)
		return func(f *CC6Facts) { f.Probe = data }
	}
	after := func(data []byte) func(*CC6Facts) { return func(f *CC6Facts) { f.After = data } }
	record := func(change func(*pairing.Record)) func(*CC6Facts) {
		r := cc6Record()
		change(&r)
		return after(cc6Records(t, r))
	}
	mode := func(m string) func(*CC6Facts) { return func(f *CC6Facts) { f.Mode = m } }
	status := func(paired bool, profile, label *string) func(*CC6Facts) {
		return probe(cc6Call(3, cc6Status(t, paired, profile, label), false))
	}
	failed := cc6Encode(t, map[string]any{
		"events": []any{}, "code": "ambiguous_browser", "message": "two browsers", "fix": "Call browser_launch.",
		"source": "builtin",
	})
	tabList := cc6Call(3, cc6Good(t), false)
	tabList.Name = "tab_list"
	noReply := cc6Step{Step: 3, Kind: "call", Name: cc6StatusTool, ID: new(3), Status: "no_reply", Detail: "timed out"}
	labelNull := status(true, new(CC6Profile), nil)
	for _, tc := range []struct {
		name   string
		change func(*CC6Facts)
		want   string
	}{
		{"same bytes", func(f *CC6Facts) { f.Before = bytes.Clone(f.After) },
			"the pairing file did not change, and the panel shows " + CC6Label},
		{"a file before and none after", func(f *CC6Facts) { f.Before, f.After = f.After, nil },
			"no pairing file after the pick"},
		{"no mode", mode(""), "no mode of the pairing file"},
		{"mode 6x0", mode("6x0"), `pairing mode "6x0" is not an octal mode`},
		{"mode 644", mode("644"), "pairing mode 0644, want 0600"},
		{"a cut file", after([]byte("[{")), "the pairing file is not a JSON list of records: "},
		{"an object", after([]byte("{}")), "the pairing file is not a JSON list of records: "},
		{"no record", after([]byte("[]")), "0 records, want 1"},
		{"two records", after(cc6Records(t, cc6Record(), pairing.Record{BrowserID: "b", Label: "x", ProfileDirectory: "Default"})),
			"2 records, want 1"},
		{"empty browser_id", record(func(r *pairing.Record) { r.BrowserID = "" }), "the record has an empty browser_id"},
		{"record profile Default", record(func(r *pairing.Record) { r.ProfileDirectory = "Default" }),
			`record profile_directory "Default", want "Profile 1"`},
		{"record label Work", record(func(r *pairing.Record) { r.Label = "Work" }),
			`record label "Work", want "LBA-LABEL-1"`},
		{"no step 3", probe(), "no browser_status reply at step 3 of the probe"},
		{"step 3 is tab_list", probe(tabList), `step 3 of the probe is "tab_list", want browser_status`},
		{"no reply", probe(noReply), `browser_status at step 3: probe status "no_reply"`},
		{"text oops", probe(cc6Call(3, "oops", false)), "browser_status at step 3: text is not JSON: "},
		{"ambiguous_browser", probe(cc6Call(3, failed, true)), `browser_status failed: code "ambiguous_browser"`},
		{"paired false", status(false, new(CC6Profile), new(CC6Label)), "browser_status result.paired false, want true"},
		{"status profile Default", status(true, new("Default"), new(CC6Label)),
			`browser_status browser.profile "Default", want "Profile 1"`},
		{"status label null, the label in the panel", labelNull,
			`the label is only in the panel: browser_status browser.label null, want "LBA-LABEL-1"`},
		{"status label null, no label in the panel", func(f *CC6Facts) {
			labelNull(f)
			f.Panel = bytes.ReplaceAll(f.Panel, []byte(CC6Label), []byte("LBA-OTHER"))
		}, `browser_status browser.label null, want "LBA-LABEL-1"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cc6Load(t, "pass")
			tc.change(&f)
			reasons := f.cc6Reasons()
			if len(reasons) != 1 || !strings.Contains(reasons[0], tc.want) {
				t.Fatalf("reasons %q, want one with %q", reasons, tc.want)
			}
			if got, want := CC6Verdict(f), "CC6 FAIL "+reasons[0]; got != want {
				t.Errorf("verdict %q, want %q", got, want)
			}
			if !bytes.Contains(f.Panel, []byte(CC6Label)) && strings.Contains(reasons[0], "only in the panel") {
				t.Errorf("reason %q names the panel, which has no label", reasons[0])
			}
		})
	}
}

func TestCC6VerdictBadInput(t *testing.T) {
	t.Parallel()
	f := cc6Load(t, "pass")
	f.Probe = []byte{}
	if got := CC6Verdict(f); !strings.Contains(got, "no browser_status reply at step 3") {
		t.Errorf("empty probe: %q", got)
	}

	// A line that is not JSON can come before step 3, and only the last line can be cut.
	f = cc6Load(t, "pass")
	at := bytes.Index(f.Probe, []byte(`{"step":3,`))
	if at < 0 {
		t.Fatal("the pass sample has no step 3 line")
	}
	end := bytes.IndexByte(f.Probe[at:], '\n')
	cut := f.Probe[at : at+end/2]
	f.Probe = slices.Concat(f.Probe[:at], []byte("not json\n{\"step\":\n"), f.Probe[at:], cut)
	if got := CC6Verdict(f); got != CC6Pass {
		t.Errorf("garbage and a cut last line: %q, want %q", got, CC6Pass)
	}

	f = cc6Load(t, "pass")
	f.After = []byte{}
	if got := CC6Verdict(f); !strings.Contains(got, "the pairing file is not a JSON list of records") {
		t.Errorf("empty pairing file: %q", got)
	}

	// A value with a newline must not split the line that the gate reads.
	f = cc6Load(t, "pass")
	r := cc6Record()
	r.Label = "LBA\nLABEL-1\r"
	f.After = cc6Records(t, r)
	f.Probe = cc6Probe(t, cc6Call(3, cc6Status(t, true, new(CC6Profile), new("LBA\nLABEL-1")), false))
	got := CC6Verdict(f)
	if strings.ContainsAny(got, "\r\n") {
		t.Errorf("the verdict has a line break: %q", got)
	}
	for _, want := range []string{`record label "LBA\nLABEL-1\r"`, `browser.label "LBA\nLABEL-1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("verdict %q, want %q", got, want)
		}
	}
	// An error text with a line break stays on one line too.
	if got := cc6OneLine("CC6 FAIL a\nb\r"); got != "CC6 FAIL a b " {
		t.Errorf("cc6OneLine: %q", got)
	}
}

func TestReadCC6Facts(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := ReadCC6Facts(missing); err == nil {
		t.Error("a missing folder gave no error")
	}
	if got := CC6VerdictDir(missing); !strings.HasPrefix(got, "CC6 FAIL ") || !strings.Contains(got, missing) {
		t.Errorf("missing folder: %q", got)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCC6Facts(file); err == nil {
		t.Error("a file in place of the folder gave no error")
	}

	empty := t.TempDir()
	f, err := ReadCC6Facts(empty)
	if err != nil {
		t.Fatal(err)
	}
	if f.Before != nil || f.After != nil || f.Probe != nil || f.Panel != nil || f.Mode != "" {
		t.Errorf("empty folder: %+v, want nil fields and no mode", f)
	}

	dir := t.TempDir()
	for _, name := range []string{CC6BeforeFile, CC6AfterFile, CC6ModeFile, CC6ProbeFile, CC6PanelFile} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if f, err = ReadCC6Facts(dir); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{CC6BeforeFile: f.Before, CC6AfterFile: f.After, CC6ProbeFile: f.Probe, CC6PanelFile: f.Panel} {
		if data == nil || len(data) != 0 {
			t.Errorf("%s: %q, want a non-nil empty slice", name, data)
		}
	}
	if f.Mode != "" {
		t.Errorf("empty mode file: %q", f.Mode)
	}

	if err := os.WriteFile(filepath.Join(dir, CC6ModeFile), []byte("600\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f, err = ReadCC6Facts(dir); err != nil || f.Mode != "600" {
		t.Errorf("mode %q, err %v, want 600", f.Mode, err)
	}

	// A file that cannot be read is an error, not a missing file.
	bad := t.TempDir()
	if err := os.Mkdir(filepath.Join(bad, CC6ProbeFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCC6Facts(bad); err == nil {
		t.Error("a folder in place of probe.out gave no error")
	}
}
