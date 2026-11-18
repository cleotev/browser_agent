package m2

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
)

// The readers that the verdicts of the chain scripts share: the evidence files, the
// call list and the output of a probe, the log of the test server, and the audit log of
// the daemon. A line that does not parse is skipped in each, because only the last line
// of a file that a process still writes can be cut. Each chain adds its own
// verdict_ccN.go.

// readEvidence reads the evidence files of a verdict from dir. A file that is missing
// or that cannot be read gives a reason with its base name only, because the line of
// the claim can reach a committed table.
func readEvidence(dir string, names []string) (map[string][]byte, []string) {
	files := map[string][]byte{}
	var reasons []string
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			reasons = append(reasons, "no file "+name)
		case err != nil:
			reasons = append(reasons, "cannot read the file "+name)
		}
		files[name] = data
	}
	return files, reasons
}

// claimLine returns "<id> PASS" with no reasons, else "<id> FAIL" and the reasons split
// by "; ". It is always one line, because the gate reads the last line.
func claimLine(id string, reasons []string) string {
	if len(reasons) == 0 {
		return id + " PASS"
	}
	return id + " FAIL " + oneLine(strings.Join(reasons, "; "))
}

// oneLine puts a text on one line.
func oneLine(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }

// listEntry is one entry of a call list. A map keeps the difference between no args
// and empty args.
type listEntry map[string]json.RawMessage

// call returns the tool of a call entry. A wait has none.
func (e listEntry) call() string { return e.text("call") }

// text returns the string value of key, or "" for none.
func (e listEntry) text(key string) string {
	var s string
	_ = json.Unmarshal(e[key], &s)
	return s
}

func readList(list []byte) ([]listEntry, error) {
	var entries []listEntry
	err := json.Unmarshal(list, &entries)
	return entries, err
}

// callList is the call list and the probe output of one client, with the step of each
// save name, so a verdict finds a step by its save name and cannot drift from the list.
type callList struct {
	entries []listEntry
	steps   map[string]int // Step numbers, from 1, by save name.
	out     probeOut
}

func readCallList(list, out []byte) (callList, error) {
	entries, err := readList(list)
	l := callList{entries: entries, steps: map[string]int{}, out: readProbeOut(out)}
	for i, e := range entries {
		if save := e.text("save"); save != "" {
			l.steps[save] = i + 1
		}
	}
	return l, err
}

// block reads the text block of the step with a save name into v. It returns "" for a
// result, else why the step has none (probeOut.block, with the step number).
func (l callList) block(save string, v any) string {
	step, ok := l.steps[save]
	if !ok {
		return "no step " + save + " in the call list"
	}
	if why := l.out.block(step, v); why != "" {
		return fmt.Sprintf("%s at step %d", why, step)
	}
	return ""
}

// args returns the arguments of the step with a save name.
func (l callList) args(save string) listEntry {
	var args listEntry
	if step, ok := l.steps[save]; ok {
		_ = json.Unmarshal(l.entries[step-1]["args"], &args)
	}
	return args
}

// answerOf names the answer of a block by its code: the code, or a result for none.
func answerOf(code string) string {
	if code == "" {
		return "a result"
	}
	return code
}

// probeLine is one line of the probe output (test/probe: stepLine and endLine). Raw is the
// whole reply of a call or a method step.
type probeLine struct {
	Step     int     `json:"step"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Text     *string `json:"text"`
	Raw      string  `json:"raw"`
	ExitCode int     `json:"exit_code"`
	Signal   string  `json:"signal"`
}

// probeOut is the probe output of one client: the line of each call step, and the end
// line.
type probeOut struct {
	steps map[int]probeLine
	end   *probeLine
}

// readProbeOut reads the probe output. The line of a step is its first call or method
// line, and a wait has kind wait.
func readProbeOut(out []byte) probeOut {
	o := probeOut{steps: map[int]probeLine{}}
	for raw := range bytes.Lines(out) {
		var l probeLine
		if json.Unmarshal(raw, &l) != nil {
			continue
		}
		switch {
		case l.Kind == "end" && o.end == nil:
			o.end = &l
		case l.Kind == "call" || l.Kind == "method":
			if _, seen := o.steps[l.Step]; !seen {
				o.steps[l.Step] = l
			}
		}
	}
	return o
}

// block reads the text block of one step into v. It returns "" for a result, else
// what the step has: no line, the status of its line, or a block that cannot be read.
func (o probeOut) block(step int, v any) string {
	l, ok := o.steps[step]
	switch {
	case !ok:
		return "no line"
	case l.Status != "result" || l.Text == nil:
		return "status " + l.Status
	}
	if json.Unmarshal([]byte(*l.Text), v) != nil {
		return "a block that cannot be read"
	}
	return ""
}

// readReports returns the query of each /204 request in a log of the test server, in
// order. A test page sends one such request for each event (test/README.md), and the
// query is parsed as a URL query, never searched as a substring.
func readReports(log []byte) []url.Values { return readReportsAt(log, "") }

// readReportsAt is readReports for the requests that reached one host, the log key host
// (host:port), so a frame on localhost:P is told apart from its parent on 127.0.0.1:P.
// An empty host takes every request.
func readReportsAt(log []byte, host string) []url.Values {
	var reports []url.Values
	for raw := range bytes.Lines(log) {
		var l struct {
			Host string `json:"host"`
			Path string `json:"path"`
		}
		if json.Unmarshal(raw, &l) != nil || host != "" && l.Host != host {
			continue
		}
		if u, err := url.Parse(l.Path); err == nil && u.Path == "/204" {
			reports = append(reports, u.Query())
		}
	}
	return reports
}

// reported reports whether one report has each key and value of query, in any order
// and with any other keys.
func reported(reports []url.Values, query string) bool {
	want, err := url.ParseQuery(query)
	if err != nil {
		return false
	}
	for _, r := range reports {
		match := true
		for key := range want {
			match = match && r.Has(key) && r.Get(key) == want.Get(key)
		}
		if match {
			return true
		}
	}
	return false
}

// auditCall is one tools/call of the audit log of the daemon, in the types of
// internal/audit: its start line, and its end line once the call ended.
type auditCall struct {
	audit.Start
	End  *audit.End // nil until the call ended.
	args listEntry  // nil when the daemon masked the args whole.
}

// arg returns the string value of one argument, or "" for none. A masked value is the
// string "***".
func (c auditCall) arg(name string) string { return c.args.text(name) }

// readAudit returns the calls of an audit log in the order of their start lines. An
// end line with no start line is skipped.
func readAudit(log []byte) []auditCall {
	var calls []auditCall
	at := map[string]int{}
	for raw := range bytes.Lines(log) {
		var head audit.Head
		if json.Unmarshal(raw, &head) != nil {
			continue
		}
		switch head.Event {
		case audit.EventStart:
			var c auditCall
			if json.Unmarshal(raw, &c.Start) != nil {
				continue
			}
			_ = json.Unmarshal(c.Args, &c.args)
			at[head.ID] = len(calls)
			calls = append(calls, c)
		case audit.EventEnd:
			end := new(audit.End)
			if i, ok := at[head.ID]; ok && json.Unmarshal(raw, end) == nil {
				calls[i].End = end
			}
		}
	}
	return calls
}
