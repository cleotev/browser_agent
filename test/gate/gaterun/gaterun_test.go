//go:build lbatest

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/gate/internal/axtree"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// The row ECHO has one call of the tool echo of test/fakeserver. %s is the value of n
// that the expect wants.
const echoRow = `[{"id": "ECHO", "step": "g1", "uc": ["UC2"], "title": "One call of the tool echo",
 "chrome": false, "clients": {"a": {"name": "gate-alpha", "flags": []}},
 "steps": [
   {"kind": "call", "client": "a", "tool": "echo", "args": {"n": 1}, "as": "e",
    "expect": {"has": {"client_info_name": "gate-alpha", "args": {"n": %s}}}, "events": []}
 ]}]`

// The row TIMES saves two times and compares them. The audit line comes in through
// files, with its ts in epoch seconds. The two tap lines come in through a cmd step,
// which adds them to the server log of the run, because a check reads only the lines
// that came after the row started. The ms of the tap line is 3,000 ms after the ts.
// %s is the limit of the check within_ms.
const timesRow = `[{"id": "TIMES", "step": "g1", "uc": ["UC2"], "title": "Two saved times, one from the audit log and one from the tap",
 "chrome": false,
 "files": [{"path": "$root/state/audit.jsonl", "mode": "0600",
   "text": "{\"event\":\"end\",\"ts\":1795400000.123,\"id\":\"A1\",\"client\":\"gate-alpha\",\"client_path\":\"\",\"tool\":\"navigate\",\"url\":\"\",\"ms\":5,\"code\":\"ok\",\"method\":\"direct\",\"masked\":false,\"cdp\":[]}\n"}],
 "steps": [
   {"kind": "cmd", "argv": ["/bin/sh", "-c", "printf '%%s\\n%%s\\n' \"$$1\" \"$$2\" >> \"$$LBA_GATE_OUT/server.log\"", "sh",
     "{\"time\":\"2026-11-23T00:00:00Z\",\"method\":\"GET\",\"host\":\"127.0.0.1:1\",\"path\":\"/gate-tap/start/seq=1/ms=1795400000000\",\"sec_fetch_user\":null,\"sec_fetch_site\":null,\"referer\":null}",
     "{\"time\":\"2026-11-23T00:00:03Z\",\"method\":\"GET\",\"host\":\"127.0.0.1:1\",\"path\":\"/gate-tap/notify_create/seq=2/ms=1795400003123/id=lba-alert-1/title=LBA%%20needs%%20you\",\"sec_fetch_user\":null,\"sec_fetch_site\":null,\"referer\":null}"]},
   {"kind": "save", "name": "t_end", "from": "audit", "match": {"event": "end", "tool": "navigate"}, "path": "ts"},
   {"kind": "save", "name": "t_note", "from": "tap", "match": {"kind": "notify_create"}, "path": "ms"},
   {"kind": "check", "what": "within_ms", "from": "t_end", "to": "t_note", "ms": %s}
 ]}]`

// axBare is a read of the window with only the own controls of Chrome and a page.
// axFull adds the side panel and the extension window. The browser window title
// starts with "LBA m22", not "LBA - ", so it is no extension window.
const (
	axBare = `[0] role=AXApplication depth=0 AXTitle="Google Chrome"
[1] role=AXWindow depth=1 AXTitle="LBA m22 counter - Google Chrome"
[2] role=AXButton depth=2 AXDescription="Reload"
[3] role=AXWebArea depth=2 AXTitle="LBA m22 counter"
[4] role=AXButton depth=3 AXTitle="Add one"
`
	axFull = axBare + `[5] role=AXWebArea depth=2 AXTitle="Local Browser Agent"
[6] role=AXStaticText depth=3 AXValue="Allow gate-alpha to use 127.0.0.1:8080?"
[7] role=AXButton depth=3 AXTitle="Allow once"
[8] role=AXWindow depth=1 AXTitle="LBA - Your Chrome"
[9] role=AXWebArea depth=2 AXTitle="LBA"
[10] role=AXButton depth=3 AXTitle="Allow download"
`
)

// TestWrongResultFailsTheRun is the one test that spec 10.1, rule 4, gives the runner
// (issue 242). It runs the live engine on rows with no Chrome: a row with the right
// expect passes the run, and one wrong value fails it and names the row. The same
// holds for the two saved times, which come in two units. It also gives the verdict
// of the check ax a read with no panel and no extension window, and one with both
// (#559).
func TestWrongResultFailsTheRun(t *testing.T) {
	// A row with chrome: false has no ax check, so these cases have no row.
	bare, full := axtree.ParseDump(axBare), axtree.ParseDump(axFull)
	for _, tc := range []struct {
		name string
		rows []axtree.Row
		k    CkAX
		want string // A part of the error, or "" for a pass.
	}{
		{"ax lacks, no window", bare, CkAX{In: "window", Lacks: "Allow download"},
			"the read has no scope window, so the check read nothing, see step-07.ax"},
		{"ax lacks, no panel", bare, CkAX{In: "panel", Lacks: "Allow once"}, "the read has no scope panel"},
		{"ax lacks, text in another scope", full, CkAX{In: "window", Lacks: "Allow once"}, ""},
		{"ax lacks, text there", full, CkAX{In: "window", Lacks: "Allow download"}, `the text "Allow download" is in window`},
		{"ax absent, no window", bare, CkAX{In: "window", Absent: true}, ""},
		{"ax absent, a window", full, CkAX{In: "window", Absent: true}, "the read has the scope window"},
		{"ax contains, no panel", bare, CkAX{In: "panel", Contains: "Allow once"}, "the read has no scope panel"},
		{"ax contains, text there", full, CkAX{In: "panel", Contains: "Allow gate-alpha"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := axVerdict(tc.rows, &tc.k, "step-07.ax")
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("axVerdict = %v, want a pass", err)
			case tc.want != "" && err == nil:
				t.Errorf("axVerdict passed, want an error with %q", tc.want)
			case tc.want != "" && !strings.Contains(err.Error(), tc.want):
				t.Errorf("axVerdict = %v, want an error with %q", err, tc.want)
			}
		})
	}

	fake, err := repo.Build(t.TempDir(), "./test/fakeserver")
	if err != nil {
		t.Fatal(err)
	}
	// The runner starts <bin>/lba mcp. The wrapper drops the word mcp, so the fake
	// server gets no argument. The runner refuses an lba with no tag lbatest, which it
	// knows by the name LBA_TEST_CHROME_HOME in the file, so the wrapper names it.
	bin := t.TempDir()
	wrapper := fmt.Sprintf("#!/bin/sh\n# A stand-in for a build that reads LBA_TEST_CHROME_HOME.\nshift\nexec \"%s\" \"$@\"\n", fake)
	if err := os.WriteFile(filepath.Join(bin, "lba"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		table    string
		wantCode int
		wantLine string
	}{
		{"right result", fmt.Sprintf(echoRow, "1"), 0, "PASS ECHO"},
		{"wrong result", fmt.Sprintf(echoRow, "2"), 1, "FAIL ECHO"},
		{"within 2000 ms", fmt.Sprintf(timesRow, "2000"), 1, "FAIL TIMES"},
		{"within 4000 ms", fmt.Sprintf(timesRow, "4000"), 0, "PASS TIMES"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			rows, root, out := filepath.Join(tmp, "rows"), filepath.Join(tmp, "root"), filepath.Join(tmp, "out")
			for _, dir := range []string{rows, root, out} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(rows, "t.json"), []byte(tc.table), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("LBA_TEST_ROOT", root)
			t.Setenv("LBA_GATE_OUT", out)

			var stdout, stderr bytes.Buffer
			code := run([]string{"run", "--table", rows, "--step", "g1", "--bin", bin}, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
			found := false
			for _, line := range strings.Split(stdout.String(), "\n") {
				found = found || line == tc.wantLine || strings.HasPrefix(line, tc.wantLine+":")
			}
			if !found {
				t.Errorf("stdout has no line %q", tc.wantLine)
			}
			if t.Failed() {
				t.Logf("stdout:\n%sstderr:\n%s", stdout.String(), stderr.String())
			}
		})
	}
}
