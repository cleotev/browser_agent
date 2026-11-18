package m2

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
)

// The readers that the verdicts of the chain scripts share: the call list and the
// output of a probe, the log of the test server, and the audit log of the daemon. A
// line that does not parse is skipped in each, because only the last line of a file
// that a process still writes can be cut. Each chain adds its own verdict_ccN.go.

// claimLine returns "<id> PASS" with no reasons, else "<id> FAIL" and the reasons split
// by "; ". It is always one line, because the gate reads the last line.
func claimLine(id string, reasons []string) string {
	if len(reasons) == 0 {
		return id + " PASS"
	}
	return id + " FAIL " + strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.Join(reasons, "; "))
}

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

// probeLine is one line of the probe output (test/probe: stepLine and endLine).
type probeLine struct {
	Step     int     `json:"step"`
	Kind     string  `json:"kind"`
	Status   string  `json:"status"`
	Text     *string `json:"text"`
	ExitCode int     `json:"exit_code"`
	Signal   string  `json:"signal"`
}

// probeOut is the probe output of one client: the line of each call step, and the end
// line.
type probeOut struct {
	steps map[int]probeLine
	end   *probeLine
}

// readProbeOut reads the probe output. The line of a step is its first call line, and
// a wait has kind wait.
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
		case l.Kind == "call":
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
func readReports(log []byte) []url.Values {
	var reports []url.Values
	for raw := range bytes.Lines(log) {
		var l struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(raw, &l) != nil {
			continue
		}
		if u, err := url.Parse(l.Path); err == nil && u.Path == "/204" {
			reports = append(reports, u.Query())
		}
	}
	return reports
}

// reported reports whether one report has each key and value of pairs, which go key,
// value, key, value.
func reported(reports []url.Values, pairs ...string) bool {
	for _, r := range reports {
		match := true
		for i := 0; i+1 < len(pairs) && match; i += 2 {
			match = r.Has(pairs[i]) && r.Get(pairs[i]) == pairs[i+1]
		}
		if match {
			return true
		}
	}
	return false
}

// auditCall is one tools/call of the audit log of the daemon (internal/audit): its
// start line, and its end line once the call ended.
type auditCall struct {
	ID, Client, Tool string
	args             listEntry // nil when the daemon masked the args whole.
	Ended            bool
	MS               int64
	Code             string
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
		var l struct {
			Event  string          `json:"event"`
			ID     string          `json:"id"`
			Client string          `json:"client"`
			Tool   string          `json:"tool"`
			Args   json.RawMessage `json:"args"`
			MS     int64           `json:"ms"`
			Code   string          `json:"code"`
		}
		if json.Unmarshal(raw, &l) != nil {
			continue
		}
		switch l.Event {
		case audit.EventStart:
			var args listEntry
			_ = json.Unmarshal(l.Args, &args)
			at[l.ID] = len(calls)
			calls = append(calls, auditCall{ID: l.ID, Client: l.Client, Tool: l.Tool, args: args})
		case audit.EventEnd:
			if i, ok := at[l.ID]; ok {
				calls[i].Ended, calls[i].MS, calls[i].Code = true, l.MS, l.Code
			}
		}
	}
	return calls
}
