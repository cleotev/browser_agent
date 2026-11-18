package m2

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The parser test of the CC2 verdict: one PASS sample and the three FAIL samples of the
// claim in testdata/cc2, then one row for each other reason. Each row changes one part
// of the PASS sample, so each check can fail on its own.

// cc2Sample reads the four files of a sample folder.
func cc2Sample(t *testing.T, sample string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range cc2Files {
		data, err := os.ReadFile(filepath.Join("testdata", "cc2", sample, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	return files
}

// cc2Reasons runs CC2Reasons on the files of a sample.
func cc2Reasons(files map[string][]byte) []string {
	return CC2Reasons(files[CC2CallsFile], files[CC2ProbeFile], files[CC2AuditFile], files[CC2ServerFile])
}

// The blocks that the rows put in place of a step.
const (
	cc2Browser  = `"browser":{"name":"Google Chrome","label":null,"os":"macOS","host":"[host]","profile":null,"chrome_version":"157.0.0.0"}`
	cc2Page     = `"page":{"untrusted":true,"url":"http://127.0.0.1:43210/m2/dialog.html","title":"LBA dialog"}`
	cc2Answered = `{"events":[],` + cc2Browser + `,"tab_id":12,` + cc2Page + `,"result":{"ok":true,"page_changed":false,"generation":1}}`
)

// cc2Failure returns a failure block with a code and a fix. A dialog type adds the
// failure page of dialog_open.
func cc2Failure(code, fix, dialog string) string {
	page := ""
	if dialog != "" {
		page = `"page":{"untrusted":true,"dialog":{"type":"` + dialog + `","message":""}},`
	}
	return `{"events":[],"code":"` + code + `","message":"...","fix":"` + fix + `","source":"builtin",` + page + cc2Browser + `}`
}

// cc2Clicked returns the block of a click that opened a dialog.
func cc2Clicked(dialog, message string) string {
	return `{"events":[],` + cc2Browser + `,"tab_id":12,"page":{"untrusted":true,"url":"http://127.0.0.1:43210/m2/dialog.html",` +
		`"title":"LBA dialog","dialog":{"message":"` + message + `"}},"result":{"ok":true,"page_changed":false,"generation":1,"dialog":"` + dialog + `"}}`
}

func TestCC2VerdictSamples(t *testing.T) {
	for _, c := range []struct{ sample, want string }{
		{"pass", ""},
		{"click-timeout", "the click on Ask ended with timeout"},
		{"dialog-stays", "dialog_open stays after the answer"},
		{"no-report", "no page=dialog&ev=confirm&v=true"},
	} {
		t.Run(c.sample, func(t *testing.T) {
			line, pass := CC2Verdict(filepath.Join("testdata", "cc2", c.sample))
			if c.want == "" {
				if line != CC2Pass || !pass {
					t.Errorf("line %q, pass %t, want %s", line, pass, CC2Pass)
				}
				return
			}
			reason, ok := strings.CutPrefix(line, "CC2 FAIL ")
			if !ok || pass || strings.Contains(reason, "; ") || !strings.Contains(reason, c.want) {
				t.Errorf("line %q, pass %t, want one reason with %q", line, pass, c.want)
			}
		})
	}
}

func TestCC2Reasons(t *testing.T) {
	const (
		clickEnd = `"tool":"act","url":"","ms":412,`
		askRef   = `"ref":"e2"`
	)
	const confirmed = `"path":"/204?page=dialog&ev=confirm&v=true&n=3"`
	for _, c := range []struct {
		name     string
		file     string // The file that the row changes: each old becomes new.
		old, new string
		drop     string // Else each line of file with this text goes.
		step     int    // Else the probe line of this step becomes line.
		line     string
		want     string // In the one reason. Empty is a PASS.
	}{
		// The click on Ask: at once, with the confirm.
		{name: "click at 1999 ms", file: CC2AuditFile, old: clickEnd, new: strings.Replace(clickEnd, "412", "1999", 1)},
		{name: "click at 2000 ms", file: CC2AuditFile, old: clickEnd, new: strings.Replace(clickEnd, "412", "2000", 1),
			want: "the click on Ask took 2000 ms, want less than 2000"},
		{name: "no audit lines", file: CC2AuditFile, drop: `"event"`, want: "no audit line of the click on Ask (e2)"},
		{name: "audit of another client", file: CC2AuditFile, old: `"client":"cc2-dialog"`, new: `"client":"cc1-ready"`,
			want: "no audit line of the click on Ask"},
		{name: "audit of another ref", file: CC2AuditFile, old: askRef, new: `"ref":"e9"`, want: "no audit line of the click on Ask"},
		{name: "no audit end line", file: CC2AuditFile, drop: clickEnd, want: "no audit end line of the click on Ask"},
		{name: "find of Ask with no match", step: 2, line: callLine(2, "find", `{"events":[],"page":{"matches":[]},"result":{"generation":1}}`),
			want: "no ref from the find of Ask"},
		{name: "click with no dialog", step: 3, line: callLine(3, "act", cc2Answered), want: `the click on Ask returned dialog ""`},
		{name: "click with another message", step: 3, line: callLine(3, "act", cc2Clicked("confirm", "LBA-CONFIRM-2")),
			want: `with page.dialog.message "LBA-CONFIRM-2", want confirm with LBA-CONFIRM-1`},
		{name: "click with no line", step: 3, want: "the click on Ask: no line at step 3"},
		{name: "click with no reply", step: 3, line: `{"step":3,"kind":"call","name":"act","id":4,"status":"no_reply","detail":"timed out"}`,
			want: "the click on Ask: status no_reply at step 3"},
		{name: "click block that is not JSON", step: 3, line: callLine(3, "act", "not json"), want: "a block that cannot be read at step 3"},
		// The read_page between the click and the answer.
		{name: "read before with a result", step: 4, line: callLine(4, "read_page", cc2Answered),
			want: "the read_page before the answer returned a result, want dialog_open"},
		{name: "read before with a timeout", step: 4, line: callLine(4, "read_page", cc2Failure("timeout", "", "")),
			want: "returned timeout, want dialog_open"},
		// A mark with no dialog, which Chrome did not report, gives dialog_open with no page.
		{name: "read before on a mark", step: 4, line: callLine(4, "read_page",
			cc2Failure("dialog_open", "Ask the user to answer the dialog in Chrome, then call again.", "")),
			want: `the read_page before the answer returned dialog_open with dialog "", want confirm`},
		// The answer: the minimal payload, and a success.
		{name: "answer with text", file: CC2CallsFile, old: `"dialog","accept":true},"timeout":"40s","save":"ask_answer"`,
			new: `"dialog","accept":true,"text":""},"timeout":"40s","save":"ask_answer"`, want: "the answer to the confirm sends act"},
		{name: "answer with quiet_ms", file: CC2CallsFile, old: `"dialog","accept":true},"timeout":"40s","save":"ask_answer"`,
			new: `"dialog","accept":true,"quiet_ms":0},"timeout":"40s","save":"ask_answer"`, want: "want act with only tab_id, action dialog, and accept true"},
		{name: "answer with accept false", file: CC2CallsFile, old: `"dialog","accept":true},"timeout":"40s","save":"ask_answer"`,
			new: `"dialog","accept":false},"timeout":"40s","save":"ask_answer"`, want: "the answer to the confirm sends"},
		{name: "answer failed", step: 5, line: callLine(5, "act", cc2Failure("bad_args", "No dialog is open. Call read_page.", "")),
			want: "the answer to the confirm failed with bad_args"},
		{name: "no answer in the list", file: CC2CallsFile, old: `"save":"ask_answer"`, new: `"save":"answer"`,
			want: "the answer to the confirm: no step ask_answer in the call list"},
		// The read_page after the answer.
		{name: "read after with a timeout", step: 6, line: callLine(6, "read_page", cc2Failure("timeout", "", "")),
			want: "the read_page after the answer failed with timeout"},
		// Prompt and Alert.
		{name: "prompt click with an alert", step: 8, line: callLine(8, "act", cc2Clicked("alert", "LBA-PROMPT-ASK")),
			want: `the click on Prompt returned dialog "alert"`},
		{name: "prompt answer failed", step: 9, line: callLine(9, "act", cc2Failure("timeout", "", "")),
			want: "the answer to the prompt failed with timeout"},
		{name: "no alert answer in the list", file: CC2CallsFile, old: `"save":"alert_answer"`, new: `"save":"answer"`,
			want: "the answer to the alert: no step alert_answer in the call list"},
		{name: "alert click failed", step: 11, line: callLine(11, "act", cc2Failure("covered", "", "")), want: "the click on Alert ended with covered"},
		// The server log.
		{name: "confirm answered false", file: CC2ServerFile, old: "ev=confirm&v=true", new: "ev=confirm&v=false",
			want: "the server log has no page=dialog&ev=confirm&v=true"},
		{name: "confirm only in a page path", file: CC2ServerFile, old: confirmed,
			new: `"path":"/m2/dialog.html?page=dialog&ev=confirm&v=true"`, want: "ev=confirm&v=true"},
		{name: "confirm of another page", file: CC2ServerFile, old: "page=dialog&ev=confirm", new: "page=nav_target&ev=confirm",
			want: "ev=confirm&v=true"},
		{name: "confirm in another order", file: CC2ServerFile, old: confirmed, new: `"path":"/204?v=true&n=3&ev=confirm&page=dialog"`},
		{name: "prompt with the default", file: CC2ServerFile, old: "v=LBA-PROMPT-1", new: "v=LBA-PROMPT-DEFAULT",
			want: "the server log has no page=dialog&ev=prompt&v=LBA-PROMPT-1"},
		{name: "no alert", file: CC2ServerFile, old: "ev=alert&", new: "ev=shown&", want: "the server log has no page=dialog&ev=alert"},
		// The navigate after Arm leave.
		{name: "navigate went on", step: 15, line: callLine(15, "navigate", cc2Answered),
			want: "the navigate after Arm leave returned a result, want dialog_open"},
		{name: "navigate on the confirm", step: 15, line: callLine(15, "navigate", cc2Failure("dialog_open", CC2NavigateFix, "confirm")),
			want: `returned dialog_open with dialog "confirm", want beforeunload`},
		{name: "navigate with the act fix", step: 15, line: callLine(15, "navigate", cc2Failure("dialog_open", "Call act with action dialog.", "beforeunload")),
			want: `has the fix "Call act with action dialog."`},
		{name: "navigate with the person fix", step: 15,
			line: callLine(15, "navigate", cc2Failure("dialog_open", "Ask the user to answer the dialog in Chrome, then call navigate again.", "beforeunload")),
			want: "want \"" + CC2NavigateFix + "\""},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := cc2Sample(t, "pass")
			switch {
			case c.drop != "":
				var kept []byte
				for line := range bytes.Lines(files[c.file]) {
					if !bytes.Contains(line, []byte(c.drop)) {
						kept = append(kept, line...)
					}
				}
				if len(kept) == len(files[c.file]) {
					t.Fatalf("%s has no line with %q", c.file, c.drop)
				}
				files[c.file] = kept
			case c.file != "":
				if !bytes.Contains(files[c.file], []byte(c.old)) {
					t.Fatalf("%s has no %q", c.file, c.old)
				}
				files[c.file] = bytes.ReplaceAll(files[c.file], []byte(c.old), []byte(c.new))
			default:
				files[CC2ProbeFile] = swapStep(t, files[CC2ProbeFile], c.step, c.line)
			}
			wantOneReason(t, cc2Reasons(files), c.want)
		})
	}
}

// A list that does not parse is one reason, and the other reads do not run.
func TestCC2ReasonsBadList(t *testing.T) {
	files := cc2Sample(t, "pass")
	files[CC2CallsFile] = []byte("[{")
	reasons := cc2Reasons(files)
	if len(reasons) != 1 || !strings.HasPrefix(reasons[0], "the call list cannot be read: ") {
		t.Errorf("reasons %q", reasons)
	}
}

func TestCC2Line(t *testing.T) {
	for _, c := range []struct {
		reasons []string
		want    string
	}{
		{nil, "CC2 PASS"},
		{[]string{"one"}, "CC2 FAIL one"},
		{[]string{"one", "two"}, "CC2 FAIL one; two"},
		{[]string{"one\ntwo\r\nthree"}, "CC2 FAIL one two  three"},
	} {
		if got := CC2Line(c.reasons); got != c.want {
			t.Errorf("CC2Line(%q) = %q, want %q", c.reasons, got, c.want)
		}
	}
}

// A missing file names its base name only, and the reads of the content do not run.
func TestCC2VerdictMissingFile(t *testing.T) {
	dir := t.TempDir()
	for name, data := range cc2Sample(t, "click-timeout") {
		if name == CC2AuditFile {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if line, pass := CC2Verdict(dir); line != "CC2 FAIL no file audit.jsonl" || pass {
		t.Errorf("line %q, pass %t", line, pass)
	}
}
