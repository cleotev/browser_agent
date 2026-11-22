package m2

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The tests of the shared readers of verdict.go, and the helpers that the tests of the
// verdicts share. The verdicts test the readers on samples too.

// callLine returns the probe line of one call step with its text block.
func callLine(step int, tool, block string) string {
	line, err := json.Marshal(map[string]any{"step": step, "kind": "call", "name": tool, "id": step + 1,
		"status": "result", "is_error": strings.Contains(block, `"code"`), "text": block})
	if err != nil {
		panic(err)
	}
	return string(line)
}

// swapStep returns out with the line of one call step replaced by line. An empty line
// drops the step.
func swapStep(t *testing.T, out []byte, step int, line string) []byte {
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

// wantOneReason fails unless there is exactly one reason and it has want. An empty want
// is a PASS.
func wantOneReason(t *testing.T, reasons []string, want string) {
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

func TestReadReports(t *testing.T) {
	log := []byte(`{"time":"t","method":"GET","host":"127.0.0.1:1","path":"/m2/dialog.html?page=dialog&ev=confirm&v=true"}
{"time":"t","method":"GET","host":"127.0.0.1:1","path":"/204?page=dialog&ev=prompt&v=LBA%20PROMPT&n=2"}
not json
{"time":"t","method":"GET","host":"127.0.0.1:1","path":"/204?page=nav_target&ev=load&v=&opener=false&n=1"}
{"time":"t","method":"GET","host":"127.0.0.1:1","path":"/204?page=dialog&ev=alert&n=3`)
	reports := readReports(log)
	// The page path and the cut last line are no report.
	if len(reports) != 2 {
		t.Fatalf("reports %v, want 2", reports)
	}
	for _, c := range []struct {
		query string
		want  bool
	}{
		{"page=dialog&ev=prompt&v=LBA%20PROMPT", true}, // The query is decoded.
		{"ev=prompt&page=dialog", true},                // In any order.
		{"page=dialog&ev=confirm", false},              // Only in a page path.
		{"page=nav_target&v=", true},                   // An empty value is a value.
		{"page=dialog&v=", false},                      // An absent key is not empty.
		{"page=dialog&ev=load", false},                 // Two reports do not make one.
		{"page=dialog&ev=%zz", false},                  // A query that does not parse.
		{"", true},
	} {
		if got := reported(reports, c.query); got != c.want {
			t.Errorf("reported %q = %t, want %t", c.query, got, c.want)
		}
	}
	if reported(nil, "") {
		t.Error("no report matched an empty query")
	}
}

func TestReadAudit(t *testing.T) {
	log := []byte(`{"event":"end","ts":1,"id":"X","client":"c","tool":"act","ms":9,"code":"ok"}
{"event":"start","ts":1,"id":"A","client":"c","tool":"act","url":"","args":{"action":"click","ref":"e2","tab_id":12}}
{"event":"start","ts":1,"id":"B","client":"c","tool":"act","url":"","args":"***"}
{"event":"end","ts":2,"id":"A","client":"c","tool":"act","url":"","ms":412,"code":"ok"}
{"event":"start","ts":3,"id":"C","client":"d","tool":"find","url":"","args":{"query":"***","tab_id":12}}
{"event":"end","ts":3,"id":"B","cli`)
	calls := readAudit(log)
	// The end of X has no start, and the end of B is cut.
	if len(calls) != 3 {
		t.Fatalf("calls %+v, want A, B, and C", calls)
	}
	a, b, c := calls[0], calls[1], calls[2]
	if a.ID != "A" || a.End == nil || a.End.MS != 412 || a.End.Code != "ok" || a.arg("action") != "click" || a.arg("ref") != "e2" || a.arg("tab_id") != "" {
		t.Errorf("A: %+v", a)
	}
	// Args that the daemon masked whole have no fields.
	if b.ID != "B" || b.End != nil || b.arg("action") != "" {
		t.Errorf("B: %+v", b)
	}
	if c.ID != "C" || c.Client != "d" || c.Tool != "find" || c.End != nil || c.arg("query") != "***" {
		t.Errorf("C: %+v", c)
	}
}

func TestClaimLine(t *testing.T) {
	for _, c := range []struct {
		reasons []string
		want    string
	}{
		{nil, "CC2 PASS"},
		{[]string{"one"}, "CC2 FAIL one"},
		{[]string{"one", "two"}, "CC2 FAIL one; two"},
		{[]string{"one\ntwo\r\nthree"}, "CC2 FAIL one two  three"},
	} {
		if got := claimLine("CC2", c.reasons); got != c.want {
			t.Errorf("claimLine(%q) = %q, want %q", c.reasons, got, c.want)
		}
	}
}

func TestProbeOutBlock(t *testing.T) {
	out := readProbeOut([]byte(`{"step":0,"kind":"initialize","id":1,"status":"result","raw":"..."}
{"step":1,"kind":"call","name":"find","id":2,"status":"result","is_error":false,"text":"{\"code\":\"stale_ref\"}"}
{"step":1,"kind":"call","name":"find","id":2,"status":"result","is_error":false,"text":"{\"code\":\"later\"}"}
{"step":2,"kind":"wait","name":"/out/go","status":"waiting"}
{"step":3,"kind":"call","name":"act","id":3,"status":"no_reply","detail":"timed out"}
{"step":4,"kind":"call","name":"act","id":4,"status":"result","is_error":false,"text":"not json"}
{"kind":"end","steps":4,"answered":3,"missing":1,"exit_code":1}
{"step":5,"kind":"call","na`))
	var b struct {
		Code string `json:"code"`
	}
	// The first line of a step counts.
	if why := out.block(1, &b); why != "" || b.Code != "stale_ref" {
		t.Errorf("step 1: %q, %+v", why, b)
	}
	for step, want := range map[int]string{2: "no line", 3: "status no_reply", 4: "a block that cannot be read", 5: "no line"} {
		if why := out.block(step, &b); why != want {
			t.Errorf("step %d: %q, want %q", step, why, want)
		}
	}
	if out.end == nil || out.end.ExitCode != 1 {
		t.Errorf("end %+v", out.end)
	}
}

func TestReadReportsAt(t *testing.T) {
	log := []byte(`{"time":"t","method":"GET","host":"127.0.0.1:1","path":"/204?page=frame_top&ev=load&n=1"}
{"time":"t","method":"GET","host":"localhost:1","path":"/204?page=frame_inner&ev=load&n=1"}
{"time":"t","method":"GET","path":"/204?page=other&ev=load&n=1"}
{"time":"t","method":"GET","host":"localhost:2","path":"/204?page=frame_inner&ev=input&n=2"}`)
	for _, c := range []struct {
		host string
		want []string // The page of each report, in order.
	}{
		{"", []string{"frame_top", "frame_inner", "other", "frame_inner"}},
		{"localhost:1", []string{"frame_inner"}}, // The port is part of the host.
		{"127.0.0.1:1", []string{"frame_top"}},
		{"[::1]:1", nil},
	} {
		var got []string
		for _, r := range readReportsAt(log, c.host) {
			got = append(got, r.Get("page"))
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("host %q: pages %q, want %q", c.host, got, c.want)
		}
	}
}
