package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestParseExampleList(t *testing.T) { // T-L1
	data, err := os.ReadFile("testdata/example.json")
	if err != nil {
		t.Fatal(err)
	}
	steps, err := parseList(data, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind string
		name string
		id   int // 0 means none.
	}{
		{kindCall, "tab_open", 2},
		{kindCall, "navigate", 3},
		{kindWait, "/path/to/go-file", 0},
		{kindCall, "page_text", 4},
		{kindMethod, "tools/list", 5},
		{kindRaw, "", 900},
		{kindRaw, "", 0},
		{kindCall, "page_text", 901},
		{kindNotification, "notifications/cancelled", 0},
	}
	if len(steps) != len(want) {
		t.Fatalf("got %d steps, want %d", len(steps), len(want))
	}
	for i, w := range want {
		s := steps[i]
		if s.n != i+1 || s.kind != w.kind || s.name != w.name {
			t.Errorf("step %d: got n=%d %s %q, want %s %q", i+1, s.n, s.kind, s.name, w.kind, w.name)
		}
		got := 0
		if s.ID != nil {
			got = *s.ID
		}
		if got != w.id {
			t.Errorf("step %d: id %d, want %d", i+1, got, w.id)
		}
	}
	if !steps[7].NoWait {
		t.Error("step 8 lost no_wait")
	}
	if got := steps[3].timeout.String(); got != "50s" {
		t.Errorf("step 4 timeout %s", got)
	}
}

func TestParseListRejects(t *testing.T) { // T-L2
	for name, list := range map[string]string{
		"bad JSON":          `[{`,
		"empty file":        ``,
		"not an array":      `{"call":"echo"}`,
		"null":              `null`,
		"null step":         `[null]`,
		"data after":        `[] []`,
		"unknown key":       `[{"call":"echo","arg":{}}]`,
		"zero actions":      `[{"args":{}}]`,
		"two actions":       `[{"call":"echo","method":"tools/list"}]`,
		"duplicate id":      `[{"call":"echo","id":5},{"call":"echo","id":5}]`,
		"handshake id":      `[{"call":"echo","id":1}]`,
		"bad timeout":       `[{"call":"echo","timeout":"soon"}]`,
		"zero timeout":      `[{"call":"echo","timeout":"0s"}]`,
		"empty call":        `[{"call":""}]`,
		"args on method":    `[{"method":"tools/list","args":{}}]`,
		"params on call":    `[{"call":"echo","params":{}}]`,
		"id on wait":        `[{"wait_file":"/x","id":7}]`,
		"id on notify":      `[{"method":"notifications/x","id":7}]`,
		"save on raw":       `[{"raw":"x","id":7,"save":"a"}]`,
		"save with dot":     `[{"call":"echo","save":"a.b"}]`,
		"no_wait on raw":    `[{"raw":"x","no_wait":true}]`,
		"timeout on notify": `[{"method":"notifications/x","timeout":"1s"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseList([]byte(list), true); err == nil {
				t.Fatalf("list %s passed", list)
			}
		})
	}
}

func TestParseListIDs(t *testing.T) {
	steps, err := parseList([]byte(`[{"call":"a"},{"call":"b","id":2},{"raw":"x"},{"method":"m"}]`), false)
	if err != nil {
		t.Fatal(err)
	}
	if *steps[0].ID != 3 || *steps[1].ID != 2 || steps[2].ID != nil || *steps[3].ID != 4 {
		t.Errorf("ids do not skip the explicit one: %d %d %d", *steps[0].ID, *steps[1].ID, *steps[3].ID)
	}
	if _, err := parseList([]byte(`[{"call":"a","id":1}]`), false); err != nil {
		t.Errorf("id 1 with no handshake: %v", err)
	}
}

func saved(t *testing.T, text string) map[string]any {
	t.Helper()
	value, ok := parseSaved([]byte(text))
	if !ok {
		t.Fatalf("parseSaved(%s) failed", text)
	}
	return map[string]any{"s": value}
}

func TestResolveRefs(t *testing.T) { // T-L3
	vars := saved(t, `{"id":12,"big":12345678901234567890,"name":"tab","list":[{"b":true},"second"],"obj":{"k":null}}`)
	for _, c := range []struct{ name, in, want string }{
		{"number stays a number", `{"tab_id":"$s.id"}`, `{"tab_id":12}`},
		{"big number keeps its text", `{"a":"$s.big"}`, `{"a":12345678901234567890}`},
		{"string stays a string", `{"a":"$s.name"}`, `{"a":"tab"}`},
		{"array index", `{"a":"$s.list.1"}`, `{"a":"second"}`},
		{"index then key", `{"a":"$s.list.0.b"}`, `{"a":true}`},
		{"object", `{"a":"$s.obj"}`, `{"a":{"k":null}}`},
		{"whole saved value", `["$s.list"]`, `[[{"b":true},"second"]]`},
		{"escape", `{"a":"$$s.id"}`, `{"a":"$s.id"}`},
		{"inner dollar is plain", `{"a":"x$s.id"}`, `{"a":"x$s.id"}`},
		{"key is not replaced", `{"$s.id":1}`, `{"$s.id":1}`},
		{"key order", `{"z":1,"a":2.50,"m":[true,null,"<&>"]}`, `{"z":1,"a":2.50,"m":[true,null,"<&>"]}`},
		{"empty", `{}`, `{}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := resolve(json.RawMessage(c.in), vars)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestResolveRefMissing(t *testing.T) { // T-L4
	vars := saved(t, `{"id":12,"list":[1]}`)
	for _, in := range []string{
		`{"a":"$nope"}`,
		`{"a":"$nope.x"}`,
		`{"a":"$s.missing"}`,
		`{"a":"$s.list.1"}`,
		`{"a":"$s.list.x"}`,
		`{"a":"$s.id.deeper"}`,
		`{"a":"$"}`,
	} {
		t.Run(in, func(t *testing.T) {
			_, err := resolve(json.RawMessage(in), vars)
			if err == nil {
				t.Fatalf("resolve(%s) passed", in)
			}
			if !strings.Contains(err.Error(), "$") {
				t.Errorf("error %q does not name the reference", err)
			}
		})
	}
}
