package m2

import (
	"testing"
)

// The tests of the shared readers of verdict.go. The verdicts test them on samples too.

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
		pairs []string
		want  bool
	}{
		{[]string{"page", "dialog", "ev", "prompt", "v", "LBA PROMPT"}, true}, // The query is decoded.
		{[]string{"ev", "prompt", "page", "dialog"}, true},                    // In any order.
		{[]string{"page", "dialog", "ev", "confirm"}, false},                  // Only in a page path.
		{[]string{"page", "nav_target", "v", ""}, true},                       // An empty value is a value.
		{[]string{"page", "dialog", "v", ""}, false},                          // An absent key is not empty.
		{[]string{"page", "dialog", "ev", "load"}, false},                     // Two reports do not make one.
		{nil, true},
	} {
		if got := reported(reports, c.pairs...); got != c.want {
			t.Errorf("reported %q = %t, want %t", c.pairs, got, c.want)
		}
	}
	if reported(nil) {
		t.Error("no report matched no pairs")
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
	if a.ID != "A" || !a.Ended || a.MS != 412 || a.Code != "ok" || a.arg("action") != "click" || a.arg("ref") != "e2" || a.arg("tab_id") != "" {
		t.Errorf("A: %+v", a)
	}
	// Args that the daemon masked whole have no fields.
	if b.ID != "B" || b.Ended || b.arg("action") != "" {
		t.Errorf("B: %+v", b)
	}
	if c.ID != "C" || c.Client != "d" || c.Tool != "find" || c.Ended || c.arg("query") != "***" {
		t.Errorf("C: %+v", c)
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
