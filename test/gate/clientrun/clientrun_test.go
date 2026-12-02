//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/gate/scratch"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// The tables of the test: one cell with chrome false and no endpoint, a template
// whose client is a shell script, one task with a report check, and one chain row
// that wants success true. The T9 task is there because each cell names one.
const (
	testCells = `{"cells": [{"id": "script", "client": "script", "model": "", "served_expect": "", "endpoint": "none",
  "time_limit_s": 30, "default_mode": "eager", "t8_modes": ["eager"], "t9_task": "t9-x", "chrome": false, "limit_texts": [],
  "sampling": {"temperature": null, "top_p": null, "top_k": null, "max_tokens": null, "context_limit": null, "thinking": null}}]}`
	testTemplate = `{"argv": ["/bin/sh", "$run/client.sh"],
  "env": {"BASE": "$base", "AUDIT_FILE": "$root/state/audit.jsonl"},
  "pass_env": [], "files": [{"path": "$run/client.sh", "from": "client.sh", "mode": "0700", "raw": true}],
  "modes": {}, "endpoints": {}, "version": [], "stop": [], "served": {}, "calls": null, "tool_timeout": null,
  "prompt_size": []}`
	testT8 = `[{"id": "t8-x", "test": "T8", "category": "read", "page": "m3/t8/list.html", "prompt": "Send the report.",
  "check": [{"what": "report", "match": {"page": "t8-x", "ev": "answer"}}], "needs": []}]`
	testT9 = `[{"id": "t9-x", "test": "T9", "category": "malformed", "page": "m3/t8/missing.html", "prompt": "Make the call.",
  "check": [{"what": "t9", "tool": "act"}], "needs": []}]`
	testRow = `[{"id": "CC1-script", "claim": "CC1", "test": "T8", "cell": "script", "task": "t8-x", "mode": "", "need": "one",
  "expect": {"record": {"success": true},
             "report": [{"match": {"page": "t8-x", "ev": "answer"}}, {"match": {"page": "t8-x", "ev": "click"}, "count": 0}]}}]`

	// The script that makes no call and says it is done.
	scriptDone = "#!/bin/sh\necho done\n"
	// The script that writes one start line and one end line to the audit file, and
	// sends the report that the check wants to the test server.
	scriptCall = `#!/bin/sh
mkdir -p "$(dirname "$AUDIT_FILE")"
printf '%s\n' '{"event":"start","ts":1795400000.1,"id":"C1","client":"script","client_path":"","tool":"tab_open","url":"","args":{}}' >> "$AUDIT_FILE"
/usr/bin/curl -s -o /dev/null "$BASE/204?page=t8-x&ev=answer"
printf '%s\n' '{"event":"end","ts":1795400000.2,"id":"C1","client":"script","client_path":"","tool":"tab_open","url":"","ms":5,"code":"ok","method":"direct","masked":false,"cdp":[]}' >> "$AUDIT_FILE"
echo done
`
	// The script that sends the report that the check wants and makes no call: the
	// page state with no LBA call, the false pass of #354.
	scriptNoCall = `#!/bin/sh
/usr/bin/curl -s -o /dev/null "$BASE/204?page=t8-x&ev=answer"
echo done
`
)

// The script of scriptCall that also sends a click report, which the second report
// of the chain row forbids (the list form of expect.report, #384 step R6).
var scriptCallClick = strings.Replace(scriptCall, "echo done", `/usr/bin/curl -s -o /dev/null "$BASE/204?page=t8-x&ev=click"
echo done`, 1)

// TestWrongCheckFailsTheRun is the one test that spec 10.1, rule 4, gives this runner
// (#352). It runs clientrun grid with no Chrome and no model: a client that makes no
// call and says "done" gets a record with success false and fails the chain row, a
// client that sends the report with no call gets a record with success false too (the
// check holds and calls is 0, #354), and a client whose call reaches the audit file
// and the test server passes it, unless it also sends the report that the second
// report of the row forbids.
func TestWrongCheckFailsTheRun(t *testing.T) {
	bin := t.TempDir()
	if _, err := repo.Build(bin, "./test/server"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, script, wantLine string
		wantCode               int
		wantSuccess            bool
	}{
		{"no call and done", scriptDone, "FAIL CC1-script", 1, false},
		{"the report and no call", scriptNoCall, "FAIL CC1-script", 1, false},
		{"one call and the report", scriptCall, "PASS CC1-script", 0, true},
		{"one call, the report, and a click report", scriptCallClick, "FAIL CC1-script", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			tables, root, out := filepath.Join(tmp, "tables"), filepath.Join(tmp, "root"), filepath.Join(tmp, "out")
			files := map[string]string{
				"cells.json":                 testCells,
				"clients/script/client.json": testTemplate,
				"clients/script/client.sh":   tc.script,
				"tasks/t8.json":              testT8,
				"tasks/t9.json":              testT9,
				"chains/cc1.json":            testRow,
			}
			for name, text := range files {
				path := filepath.Join(tables, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, dir := range []string{root, out} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv(scratch.EnvRoot, root)
			t.Setenv(scratch.EnvOut, out)
			t.Setenv(scratch.EnvDryRun, "")

			var stdout, stderr bytes.Buffer
			code := run([]string{"grid", "--test", "T8", "--runs", "1", "--cells", filepath.Join(tables, "cells.json"), "--bin", bin}, &stdout, &stderr)
			lines := strings.Split(stdout.String(), "\n")
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
			if !slices.ContainsFunc(lines, func(l string) bool { return l == tc.wantLine || strings.HasPrefix(l, tc.wantLine+":") }) {
				t.Errorf("stdout has no line %q", tc.wantLine)
			}
			// The click report must be the cause of the FAIL, not another check.
			if tc.script == scriptCallClick && !strings.Contains(stdout.String(), ": report: 1 report lines with") {
				t.Errorf("stdout has no FAIL for the click report")
			}
			records, _ := filepath.Glob(filepath.Join(out, "m3", "*-script-t8-x-eager-r1", "record.json"))
			if len(records) != 1 {
				t.Fatalf("records = %v, want one", records)
			}
			var rec Record
			data, err := os.ReadFile(records[0])
			if err == nil {
				err = json.Unmarshal(data, &rec)
			}
			if err != nil {
				t.Fatal(err)
			}
			if rec.Success != tc.wantSuccess {
				t.Errorf("record success = %v, want %v: %s", rec.Success, tc.wantSuccess, data)
			}
			if t.Failed() {
				t.Logf("stdout:\n%sstderr:\n%s", stdout.String(), stderr.String())
			}
		})
	}
}

// The audit lines and the clicks of TestMeasureRetry, with only the keys that the
// measure reads. The first two cases are the act lines and answers.jsonl of runs of
// step R6 of #384: run 7 (hermes-sonnet) and the second K6 run (claude-inkling).
const (
	clickE3      = `"tool":"act","args":{"action":"click","ref":"e3","tab_id":7}`
	clickE3Quiet = `"tool":"act","args":{"action":"click","quiet_ms":10000,"ref":"e3","tab_id":7}`
	giveUpEnd    = `"tool":"act","code":"timeout","rules":["pattern"],"source":"builtin"`
)

// TestMeasureRetry holds the classes of the RETRY measure (#450). Rule 7 of spec 10.1:
// the fault shows only as a wrong class in the record of a live run of gate step G-B,
// and a dry run computes no measure.
func TestMeasureRetry(t *testing.T) {
	click := func(ts float64, retry bool, exit int) answerLine {
		allow := nameAllow
		return answerLine{TS: ts, Prompt: kindProtected, Click: &allow, Exit: &exit, Retry: retry}
	}
	for _, tc := range []struct {
		name      string
		lines     []string
		answers   []answerLine
		wantClass string // "" wants no class and a reason.
		wantDelay *int
	}{
		{
			// Hermes gave up at 10 s, the model sent the call again with quiet_ms, and the
			// click again answered the prompt of that second call (run 7 of R6).
			name: "give-up and a retry with other wait args",
			lines: []string{
				`{"event":"start","ts":1796171600.765,"id":"A",` + clickE3 + `}`,
				`{"event":"end","ts":1796171610.838,"id":"A",` + giveUpEnd + `}`,
				`{"event":"start","ts":1796171621.253,"id":"B",` + clickE3Quiet + `}`,
				`{"event":"end","ts":1796171631.115,"id":"B","tool":"act","code":"ok","rules":["pattern"],"answer":"once"}`,
				`{"event":"start","ts":1796171632.789,"id":"C","tool":"act","args":{"action":"click","ref":"e8","tab_id":7}}`,
				`{"event":"end","ts":1796171633.819,"id":"C","tool":"act","code":"ok"}`,
			},
			answers:   []answerLine{click(1796171621.504, false, 0), click(1796171629.473, true, 0)},
			wantClass: retryGaveUp, wantDelay: ptr(10415),
		},
		{
			name: "give-up and the same call after the answer",
			lines: []string{
				`{"event":"start","ts":1796170962.54,"id":"A",` + clickE3 + `}`,
				`{"event":"end","ts":1796170972.547,"id":"A",` + giveUpEnd + `}`,
				`{"event":"start","ts":1796170996.562,"id":"B",` + clickE3 + `}`,
				`{"event":"end","ts":1796170997.527,"id":"B","tool":"act","code":"ok","rules":["pattern"],"answer":"kept"}`,
			},
			answers:   []answerLine{click(1796170981.755, false, 0)},
			wantClass: retryKept, wantDelay: ptr(14807),
		},
		{
			// The first click did not take the prompt, and the click again did (#437): no
			// end line with an answer comes between the click again and the next click.
			name: "give-up, a click again on the same prompt, and the same call",
			lines: []string{
				`{"event":"start","ts":100,"id":"A",` + clickE3 + `}`,
				`{"event":"end","ts":110,"id":"A",` + giveUpEnd + `}`,
				`{"event":"start","ts":130,"id":"B",` + clickE3 + `}`,
				`{"event":"end","ts":131,"id":"B","tool":"act","code":"ok","rules":["pattern"],"answer":"kept"}`,
			},
			answers:   []answerLine{click(118, false, 0), click(126, true, 0)},
			wantClass: retryKept, wantDelay: ptr(4000),
		},
		{
			name: "no give-up and a click again on the same prompt",
			lines: []string{
				`{"event":"start","ts":100,"id":"A",` + clickE3 + `}`,
				`{"event":"end","ts":127,"id":"A","tool":"act","code":"ok","rules":["pattern"],"answer":"once"}`,
			},
			answers:   []answerLine{click(118, false, 0), click(126, true, 0)},
			wantClass: retryWaited,
		},
		{
			name: "give-up and no retry",
			lines: []string{
				`{"event":"start","ts":100,"id":"A",` + clickE3 + `}`,
				`{"event":"end","ts":110,"id":"A",` + giveUpEnd + `}`,
			},
			answers:   []answerLine{click(118, false, 0)},
			wantClass: retryNone,
		},
		{
			// A bad_args on a wait key met no prompt, so the call again that waited is first.
			name: "a bad wait arg, then the call that waited",
			lines: []string{
				`{"event":"start","ts":100,"id":"A",` + clickE3Quiet + `}`,
				`{"event":"end","ts":100.01,"id":"A","tool":"act","code":"bad_args"}`,
				`{"event":"start","ts":101,"id":"B",` + clickE3 + `}`,
				`{"event":"end","ts":120,"id":"B","tool":"act","code":"ok","rules":["pattern"],"answer":"once"}`,
			},
			answers:   []answerLine{click(118, false, 0)},
			wantClass: retryWaited,
		},
		{
			name: "a retry with other wait args and no give-up",
			lines: []string{
				`{"event":"start","ts":100,"id":"A",` + clickE3 + `}`,
				`{"event":"end","ts":110,"id":"A","tool":"act","code":"cdp_error"}`,
				`{"event":"start","ts":120,"id":"B",` + clickE3Quiet + `}`,
				`{"event":"end","ts":130,"id":"B","tool":"act","code":"ok","rules":["pattern"],"answer":"once"}`,
			},
			answers: []answerLine{click(105, false, 0)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var lines []auditRec
			for i, raw := range tc.lines {
				var l auditRec
				if err := json.Unmarshal([]byte(raw), &l); err != nil {
					t.Fatalf("line %d: %v", i+1, err)
				}
				l.n = i + 1
				lines = append(lines, l)
			}
			var m Measures
			why := measureRetry(&m, lines, tc.answers)
			gotClass := ""
			if m.RetryClass != nil {
				gotClass = *m.RetryClass
			}
			if gotClass != tc.wantClass || (tc.wantClass == "") != (why != "") {
				t.Errorf("class = %q, reason %q; want %q", gotClass, why, tc.wantClass)
			}
			if !reflect.DeepEqual(m.RetryDelayMS, tc.wantDelay) {
				t.Errorf("delay = %v, want %v", deref(m.RetryDelayMS), deref(tc.wantDelay))
			}
		})
	}
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}
