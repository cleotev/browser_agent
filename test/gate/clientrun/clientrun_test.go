//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
