//go:build lbatest

package m2

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/pairing"
)

// The CC6 verdict reads the evidence folder that test/acceptance/m2/cc6.sh writes in
// $LBA_GATE_OUT/cc6, and testdata/cc6/<case> holds the same files:
//
//	pairing-before.json  the pairing file just before the first click; absent with no file
//	pairing-after.json   the pairing file after the save wait; absent with no file
//	pairing-after.mode   the text of /usr/bin/stat -f %Lp on it, such as 600, because git
//	                     does not keep the mode 0600
//	probe.out            the raw output of the probe of the client, one JSON object a line
//	panel.ax             the uidrive list of the window after Save
const (
	CC6Pass    = "CC6 PASS"
	CC6Profile = "Profile 1"
	CC6Label   = "LBA-LABEL-1"

	CC6BeforeFile = "pairing-before.json"
	CC6AfterFile  = "pairing-after.json"
	CC6ModeFile   = "pairing-after.mode"
	CC6ProbeFile  = "probe.out"
	CC6PanelFile  = "panel.ax"

	// cc6StatusStep is the step of the browser_status call after the pick in the
	// probe list of cc6.sh: browser_status, a wait, browser_status, the last wait.
	cc6StatusStep = 3
	cc6StatusTool = "browser_status"
)

// CC6Facts is the evidence of one CC6 run.
type CC6Facts struct {
	Before, After []byte // nil: no file. A present empty file is a non-nil empty slice.
	Mode          string // The stat text with no space around it. "" with no file.
	Probe, Panel  []byte
}

// ReadCC6Facts reads the evidence folder dir. A missing folder is an error. A missing
// file gives a nil field, and any other read error is an error.
func ReadCC6Facts(dir string) (CC6Facts, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return CC6Facts{}, err
	}
	if !info.IsDir() {
		return CC6Facts{}, fmt.Errorf("%s is not a folder", dir)
	}
	var f CC6Facts
	var mode []byte
	for _, file := range []struct {
		name string
		data *[]byte
	}{
		{CC6BeforeFile, &f.Before}, {CC6AfterFile, &f.After}, {CC6ModeFile, &mode},
		{CC6ProbeFile, &f.Probe}, {CC6PanelFile, &f.Panel},
	} {
		data, err := os.ReadFile(filepath.Join(dir, file.name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return CC6Facts{}, err
		case data == nil:
			data = []byte{}
		}
		*file.data = data
	}
	f.Mode = strings.TrimSpace(string(mode))
	return f, nil
}

// CC6Verdict returns CC6 PASS, or CC6 FAIL and the reasons split by "; ". It is always
// one line.
func CC6Verdict(f CC6Facts) string {
	reasons := f.cc6Reasons()
	if len(reasons) == 0 {
		return CC6Pass
	}
	return cc6OneLine("CC6 FAIL " + strings.Join(reasons, "; "))
}

// CC6VerdictDir returns the verdict of the evidence folder dir. A read error is a
// CC6 FAIL with the error.
func CC6VerdictDir(dir string) string {
	f, err := ReadCC6Facts(dir)
	if err != nil {
		return cc6OneLine("CC6 FAIL " + err.Error())
	}
	return CC6Verdict(f)
}

// cc6OneLine keeps the verdict on one line, because the gate reads the last line.
func cc6OneLine(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }

// cc6JSON returns v as compact JSON, so a value in a reason holds no newline and shows
// null for no value.
func cc6JSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprintf("%q", fmt.Sprint(v))
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// cc6Raw returns a raw JSON value in compact form, and null for an absent value.
func cc6Raw(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "null"
	}
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return cc6JSON(string(raw))
	}
	return buf.String()
}

// cc6Reasons returns the reasons of a CC6 FAIL: the pairing file first, then the
// browser_status reply. No reasons is CC6 PASS.
func (f CC6Facts) cc6Reasons() []string {
	panel := bytes.Contains(f.Panel, []byte(CC6Label))
	reasons := f.cc6PairingReasons(panel)
	return append(reasons, f.cc6StatusReasons(panel)...)
}

// cc6PairingReasons checks that the pick changed the pairing file, and that the file
// holds exactly one 0600 record of Profile 1 with the label and a browser_id.
func (f CC6Facts) cc6PairingReasons(panel bool) []string {
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	inPanel := ""
	if panel {
		inPanel = ", and the panel shows " + CC6Label
	}
	switch {
	case f.Before == nil && f.After == nil:
		add("the pairing file did not change: no file before or after the pick%s", inPanel)
	case f.After == nil:
		add("no pairing file after the pick")
	case f.Before != nil && bytes.Equal(f.Before, f.After):
		add("the pairing file did not change%s", inPanel)
	}
	if f.After == nil {
		return reasons
	}
	if f.Mode == "" {
		add("no mode of the pairing file")
	} else if mode, err := strconv.ParseUint(f.Mode, 8, 32); err != nil {
		add("pairing mode %s is not an octal mode", cc6JSON(f.Mode))
	} else if mode != 0o600 {
		add("pairing mode %04o, want 0600", mode)
	}
	var records []pairing.Record
	if err := json.Unmarshal(f.After, &records); err != nil {
		add("the pairing file is not a JSON list of records: %v", err)
		return reasons
	}
	if len(records) != 1 {
		add("%d records, want 1", len(records))
		return reasons
	}
	r := records[0]
	if r.BrowserID == "" {
		add("the record has an empty browser_id")
	}
	if r.ProfileDirectory != CC6Profile {
		add("record profile_directory %s, want %s", cc6JSON(r.ProfileDirectory), cc6JSON(CC6Profile))
	}
	if r.Label != CC6Label {
		add("record label %s, want %s", cc6JSON(r.Label), cc6JSON(CC6Label))
	}
	return reasons
}

// cc6Line is the part of a probe output line that the verdict reads. The probe prints
// one JSON object a line (test/probe, stepLine): a call line has step, kind "call",
// name, status, and for a result is_error and text, the first text block.
type cc6Line struct {
	Step    *int    `json:"step"`
	Kind    string  `json:"kind"`
	Name    string  `json:"name"`
	Status  string  `json:"status"`
	IsError *bool   `json:"is_error"`
	Text    *string `json:"text"`
}

// cc6StatusLine returns the last call line of step in probe. A line that does not
// parse is skipped, as the jq readers of the M1 scripts skip it: only the last line can
// be cut, by a probe that has not finished it.
func cc6StatusLine(probe []byte, step int) (cc6Line, bool) {
	var found cc6Line
	ok := false
	for _, raw := range bytes.Split(probe, []byte("\n")) {
		var line cc6Line
		if json.Unmarshal(raw, &line) != nil || line.Kind != "call" || line.Step == nil || *line.Step != step {
			continue
		}
		found, ok = line, true
	}
	return found, ok
}

// cc6Block is the part of the text block of browser_status that the verdict reads
// (internal/daemon/result.go: successBlock, failureBlock, browserHeader). A failure
// has a code, and label and profile are null for an unpaired browser.
type cc6Block struct {
	Code    json.RawMessage `json:"code"`
	Browser struct {
		Label   json.RawMessage `json:"label"`
		Profile json.RawMessage `json:"profile"`
	} `json:"browser"`
	Result struct {
		Paired json.RawMessage `json:"paired"`
	} `json:"result"`
}

// cc6StatusReasons checks the browser_status reply after the pick.
//
// No MCP result shows a browser_id (spec 17.1, "The MCP result does not show
// browser_id"), and a direct read would cost another flagged Chrome run. The daemon
// fills label and profile of a browser from the pairing file by that browser's id at
// every call: browserOf and Browsers call addPairing (internal/daemon/browsers.go),
// which takes the record of byBrowserID (choice.go), and the pairing Store reads the
// file at every call. The CC6 client has no --profile, the gate writes no config, the
// client calls no browser_launch, and a pick sets no choice (pick.go), so the call has
// no choice (the daemon choice comes only from those). With no choice, a
// browser_status that succeeds has exactly one connected browser: decide in choice.go
// returns no_browser for none and ambiguous_browser for more than one. So a success
// from the client that was connected for the pick, showing paired, Profile 1 and
// LBA-LABEL-1, while the file holds exactly one record with a non-empty browser_id and
// those values, proves that this record's browser_id is the id of that browser.
func (f CC6Facts) cc6StatusReasons(panel bool) []string {
	at := fmt.Sprintf("step %d of the probe", cc6StatusStep)
	line, ok := cc6StatusLine(f.Probe, cc6StatusStep)
	switch {
	case !ok:
		return []string{fmt.Sprintf("no %s reply at %s", cc6StatusTool, at)}
	case line.Name != cc6StatusTool:
		return []string{fmt.Sprintf("%s is %s, want %s", at, cc6JSON(line.Name), cc6StatusTool)}
	case line.Status != "result":
		return []string{fmt.Sprintf("%s at step %d: probe status %s", cc6StatusTool, cc6StatusStep, cc6JSON(line.Status))}
	}
	text := ""
	if line.Text != nil {
		text = *line.Text
	}
	var block cc6Block
	if err := json.Unmarshal([]byte(text), &block); err != nil {
		return []string{fmt.Sprintf("%s at step %d: text is not JSON: %v", cc6StatusTool, cc6StatusStep, err)}
	}
	if code := cc6Raw(block.Code); code != "null" || (line.IsError != nil && *line.IsError) {
		return []string{fmt.Sprintf("%s failed: code %s", cc6StatusTool, code)}
	}
	var reasons []string
	if paired := cc6Raw(block.Result.Paired); paired != "true" {
		reasons = append(reasons, fmt.Sprintf("%s result.paired %s, want true", cc6StatusTool, paired))
	}
	if !cc6IsString(block.Browser.Profile, CC6Profile) {
		reasons = append(reasons, fmt.Sprintf("%s browser.profile %s, want %s",
			cc6StatusTool, cc6Raw(block.Browser.Profile), cc6JSON(CC6Profile)))
	}
	if !cc6IsString(block.Browser.Label, CC6Label) {
		reason := fmt.Sprintf("%s browser.label %s, want %s", cc6StatusTool, cc6Raw(block.Browser.Label), cc6JSON(CC6Label))
		if panel {
			reason = "the label is only in the panel: " + reason
		}
		reasons = append(reasons, reason)
	}
	return reasons
}

// cc6IsString reports whether raw is the JSON string want.
func cc6IsString(raw json.RawMessage, want string) bool {
	var s *string
	return json.Unmarshal(raw, &s) == nil && s != nil && *s == want
}
