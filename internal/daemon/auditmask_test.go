package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/config"
)

func TestMaskURL(t *testing.T) {
	// Host is decoded, so this output has a bad escape, and a second pass hides it.
	// Every other output stays the same on a second pass.
	const zoneOutput = "http://[fe80::1%en0]:80/"
	key64, key65 := strings.Repeat("k", 64), strings.Repeat("k", 65)
	for _, tt := range []struct{ in, want string }{
		// Words and URLs with nothing to mask.
		{"", ""},
		{"back", "back"},
		{"forward", "forward"},
		{"about:blank", "about:blank"},
		{"http://a/", "http://a/"},
		{"chrome://x", "chrome://x"},
		{"http://b/final", "http://b/final"},
		{"http://a/%41", "http://a/%41"},
		{"HTTP://A/x", "http://A/x"},
		{"http://a/b c?x=1", "http://a/b%20c?x=***"},

		// Userinfo.
		{"https://u:p@h/x?a=1&b=2#t", "https://***@h/x?a=***&b=***#***"},
		{"http://u@h/", "http://***@h/"},
		{"user://pw@h/", "user://***@h/"},

		// Host and port.
		{"http://[::1]:8080/x?t=1", "http://[::1]:8080/x?t=***"},
		{"http://[fe80::1%25en0]:80/", zoneOutput},
		{"http://h:8080/?a=1", "http://h:8080/?a=***"},
		{"http://h?c=1", "http://h?c=***"},
		{"file:///etc/x?y=1", "file:///etc/x?y=***"},

		// Query.
		{"http://a/?abc123", "http://a/?***"},
		{"http://a/?a%20b=1", "http://a/?***=***"},
		{"http://a/?=1", "http://a/?***=***"},
		{"http://a/?a=", "http://a/?***"},
		{"http://a/?dG9rZW4=", "http://a/?***"},
		{"http://a/?dG9rZW4==", "http://a/?***"},
		{"http://a/?x=1&dG9rZW4=", "http://a/?x=***&***"},
		{"http://a/?", "http://a/?"},
		{"http://a/?a=1&&b=2", "http://a/?a=***&***&b=***"},
		{"http://a/?a=1;b=2", "http://a/?a=***"},
		{"http://a/?" + key64 + "=1", "http://a/?" + key64 + "=***"},
		{"http://a/?" + key65 + "=1", "http://a/?***=***"},
		{"http://a/?q=100%", "http://a/?q=***"},

		// Fragment.
		{"http://a/#anything", "http://a/#***"},
		{"http://a/?x=1#y?z=2", "http://a/?x=***#***"},
		{"http://a/#", "http://a/"},

		// A scheme that keeps its name.
		{"data:text/html,<b>x</b>", "data:***"},
		{"about:srcdoc", "about:***"},
		{"about:blank#x", "about:***"},
		{"javascript:alert(1)", "javascript:***"},
		{"blob:https://h/u", "blob:***"},
		{"view-source:https://u:p@h/?c=1", "view-source:***"},
		{"view-source://https://u:p@h/?c=1", "view-source:***"},
		{"data://text/plain,S", "data:***"},
		{"javascript://x/S", "javascript:***"},
		{"blob://https://u:p@h/u", "blob:***"},
		{"about://S", "about:***"},

		// An empty host on any scheme but file.
		{"https:///u:p@h/x?c=1", "***"},
		{"https:////u:p@h/x", "***"},
		{"http:///x", "***"},
		{"http://?x=1", "***"},
		{"http://", "***"},
		{"user:///x", "***"},
		{"file:///", "file:///"},

		// Any other scheme with no // after the colon.
		{"user:pw@host/x?y=1", "***"},
		{"localhost:8080", "***"},
		{"mailto:a@b", "***"},
		{"http:foo", "***"},
		{"user:", "***"},
		{"user:?a=1", "***"},
		{"user:/pw", "***"},

		// No scheme.
		{"x", "***"},
		{"hunter2", "***"},
		{"example.com", "***"},
		{"//h/p", "***"},
		{"/p", "***"},
		{"?abc", "***"},
		{"#frag", "***"},
		{"*", "***"},

		// Does not parse.
		{"http://user:pa/ss@host/", "***"},
		{"http://a/\n", "***"},
		{"http://[::1", "***"},
		{"%zz", "***"},
		{":x", "***"},
		{`http://h\x@y/?c=1`, "***"},
		{"http://a/100%", "***"},
		{"http://a/#100%", "***"},
	} {
		got := maskURL(tt.in)
		if got != tt.want {
			t.Errorf("maskURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
		stable := tt.want
		if tt.want == zoneOutput {
			stable = maskMark
		}
		if again := maskURL(tt.want); again != stable {
			t.Errorf("maskURL(%q) = %q on its own output, want %q", tt.want, again, stable)
		}
	}
}

func TestMaskArgsEachTool(t *testing.T) {
	tools := buildTools(allOn)
	for _, tt := range []struct{ tool, args, want string }{
		{"browser_status", `{}`, `{}`},
		{"browser_status", `{"x":"S"}`, `{"x":"***"}`},
		{"browser_launch", `{"profile":"Work"}`, `{"profile":"***"}`},
		{"tab_open", `{}`, `{}`},
		{"tab_open", `{"url":"https://u:p@a/x?t=S#f"}`, `{"url":"https://***@a/x?t=***#***"}`},
		{"tab_open", `{"url":5}`, `{"url":"***"}`},
		{"tab_open", `{"url":null}`, `{"url":"***"}`},
		{"tab_close", `{"tab_id":12}`, `{"tab_id":12}`},
		{"tab_close", `{"tab_id":"x"}`, `{"tab_id":"***"}`},
		{"tab_list", `{"extra":1}`, `{"extra":"***"}`},
		{"navigate", `{"tab_id":12,"url":"back"}`, `{"tab_id":12,"url":"back"}`},
		{"navigate", `{"tab_id":12,"url":"hunter2"}`, `{"tab_id":12,"url":"***"}`},
		{"page_text", `{"cursor":"100","max_chars":50,"tab_id":12}`, `{"cursor":"***","max_chars":50,"tab_id":12}`},
		{"page_text", `{"tab_id":12,"url":"http://a/"}`, `{"tab_id":12,"url":"***"}`},
		{"act", `{"action":"type","ref":"e1","tab_id":12,"text":"hunter2"}`, `{"action":"type","ref":"e1","tab_id":12,"text":"***"}`},
		{"act", `{"action":"type_secret","ref":"button.buy","tab_id":12}`, `{"action":"type_secret","ref":"***","tab_id":12}`},
		{"act", `{"action":"type_secret","field":"Password","ref":"e1","secret":{"site":"a","value":"b"},"tab_id":12}`,
			`{"action":"type_secret","field":"Password","ref":"e1","secret":"***","tab_id":12}`},
		{"act", `{"action":"type_secret","field":"a/b","ref":"e1","tab_id":12}`, `{"action":"type_secret","field":"***","ref":"e1","tab_id":12}`},
		{"hand_over", `{"reason":"Solve the puzzle","tab_id":12}`, `{"reason":"***","tab_id":12}`},
		{"tab_add", `{}`, `{}`},
		{"tab_add", `{"x":"S"}`, `{"x":"***"}`},
		{"read_page", `{"cursor":"g4:100","filter":"all","max_items":50,"tab_id":12}`, `{"cursor":"***","filter":"all","max_items":50,"tab_id":12}`},
		{"find", `{"max_results":5,"query":"Pay","tab_id":12}`, `{"max_results":5,"query":"***","tab_id":12}`},
		{"screenshot", `{"max_width":800,"tab_id":12}`, `{"max_width":800,"tab_id":12}`},
		{"wait_for", `{"tab_id":12,"timeout_ms":500,"until":"text","value":"Saved"}`, `{"tab_id":12,"timeout_ms":500,"until":"text","value":"***"}`},
		{"wait_for", `{"tab_id":12,"until":"user_done"}`, `{"tab_id":12,"until":"user_done"}`},
		{"form_fill", `{"fields":[{"ref":"e3","value":"Ada"},{"option":"Blue","ref":"e4"},{"ref":"e5","secret":"Password"}],"tab_id":12}`,
			`{"fields":[{"ref":"e3","value":"***"},{"option":"***","ref":"e4"},{"ref":"e5","secret":"Password"}],"tab_id":12}`},
		{"form_fill", `{"fields":[],"tab_id":12}`, `{"fields":"***","tab_id":12}`},
		{"record_gif", `{"op":"stop","tab_id":12}`, `{"op":"stop","tab_id":12}`},
		{"clipboard", `{"op":"write","tab_id":12,"text":"lba-clip-test"}`, `{"op":"write","tab_id":12,"text":"***"}`},
		{"clipboard", `{"op":"read","tab_id":12}`, `{"op":"read","tab_id":12}`},
		{"downloads_list", `{"max":5}`, `{"max":5}`},
		{"network_read", `{"id":"1000.12","max":5,"tab_id":12}`, `{"id":"***","max":5,"tab_id":12}`},
		{"console_read", `{"level":"error","max":20,"tab_id":12}`, `{"level":"error","max":20,"tab_id":12}`},
		{"eval_js", `{"script":"document.title","tab_id":12}`, `{"script":"***","tab_id":12}`},
		{"file_upload", `{"path":"~/docs/note.txt","ref":"e7","tab_id":12}`, `{"path":"~/docs/note.txt","ref":"e7","tab_id":12}`},
	} {
		if got := maskArgs(tools[tt.tool], json.RawMessage(tt.args)); string(got) != tt.want {
			t.Errorf("%s %s: got %s, want %s", tt.tool, tt.args, got, tt.want)
		}
	}
}

func TestMaskArgsNotObject(t *testing.T) {
	for _, def := range []*toolDef{nil, buildTools(allOn)["tab_open"]} {
		for _, args := range []string{`[1]`, `"x"`, `5`, `true`, `{"a":1,"a":2}`, `{"a":`} {
			if got := maskArgs(def, json.RawMessage(args)); string(got) != `"***"` {
				t.Errorf("%s: got %s", args, got)
			}
		}
		for _, args := range []json.RawMessage{nil, {}, json.RawMessage(`null`), json.RawMessage(`{}`), json.RawMessage(` { } `)} {
			if got := maskArgs(def, args); string(got) != `{}` {
				t.Errorf("%q: got %s", args, got)
			}
		}
	}
}

func TestMaskArgsKeyForm(t *testing.T) {
	key64, key65 := strings.Repeat("k", 64), strings.Repeat("k", 65)
	for args, want := range map[string]string{
		`{"` + key64 + `":1}`:   `{"` + key64 + `":"***"}`,
		`{"` + key65 + `":1}`:   `{"***":"***"}`,
		`{"a b":1}`:             `{"***":"***"}`,
		`{"a b":1,"c d":2}`:     `{"***":"***"}`,
		`{"a b":1,"plain":2}`:   `{"***":"***","plain":"***"}`,
		"{\"\xff\":1}":          `{"***":"***"}`,
		`{"":1}`:                `{"***":"***"}`,
		`{"tab_id ":1,"url":2}`: `{"***":"***","url":"***"}`,
	} {
		if got := maskArgs(buildTools(allOn)["navigate"], json.RawMessage(args)); string(got) != want {
			t.Errorf("%q: got %s, want %s", args, got, want)
		}
	}
}

func TestMaskArgsBounds(t *testing.T) {
	tools := buildTools(allOn)
	for _, tt := range []struct {
		tool, key string
		kept      []string
		masked    []string
	}{
		{
			"tab_close", "tab_id",
			[]string{"0", strconv.Itoa(maxTabID)},
			[]string{strconv.Itoa(maxTabID + 1), "-1", "1.5", "1e2", `"12"`, "null"},
		},
		{
			"page_text", "max_chars",
			[]string{"1", strconv.Itoa(maxCharsCap)},
			[]string{"0", strconv.Itoa(maxCharsCap + 1)},
		},
	} {
		line := func(value string) string { return `{"` + tt.key + `":` + value + `}` }
		for _, value := range tt.kept {
			if got := maskArgs(tools[tt.tool], json.RawMessage(line(value))); string(got) != line(value) {
				t.Errorf("%s %s: got %s, want it kept", tt.tool, value, got)
			}
		}
		for _, value := range tt.masked {
			if got := maskArgs(tools[tt.tool], json.RawMessage(line(value))); string(got) != line(`"***"`) {
				t.Errorf("%s %s: got %s, want it masked", tt.tool, value, got)
			}
		}
	}
}

func TestMaskArgsLaunchOff(t *testing.T) {
	got := maskArgs(buildTools(config.Settings{})["browser_launch"], json.RawMessage(`{"profile":"Work"}`))
	if string(got) != `{"profile":"***"}` {
		t.Errorf("got %s", got)
	}
}

// TestLogAllowList pins the allow list, so a new allow shows in a diff.
func TestLogAllowList(t *testing.T) {
	var rows []string
	for _, def := range toolTable {
		var allowed []string
		for _, f := range def.fields {
			if f.log {
				allowed = append(allowed, f.name)
			}
		}
		rows = append(rows, fmt.Sprintf("%s:%v", def.name, allowed))
	}
	slices.Sort(rows)
	const want = "act:[tab_id action ref point key modifiers dx dy to_ref to_point accept field quiet_ms] browser_launch:[] browser_status:[] clipboard:[tab_id op] " +
		"console_read:[tab_id level max] downloads_list:[max] eval_js:[tab_id] file_upload:[tab_id ref path] find:[tab_id max_results] " +
		"form_fill:[tab_id fields] hand_over:[tab_id] navigate:[tab_id url] network_read:[tab_id max] page_text:[tab_id max_chars] " +
		"read_page:[tab_id filter max_items] record_gif:[tab_id op] screenshot:[tab_id max_width] tab_add:[] tab_close:[tab_id] tab_list:[] " +
		"tab_open:[url] wait_for:[tab_id until timeout_ms]"
	if got := strings.Join(rows, " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestLogKeyLeavesSchema(t *testing.T) {
	for _, def := range toolTable {
		fields := slices.Clone(def.fields)
		for i := range fields {
			fields[i].log = false
		}
		if got, want := inputSchema(fields), inputSchema(def.fields); !bytes.Equal(got, want) {
			t.Errorf("%s: got %s, want %s", def.name, got, want)
		}
	}
}

// TestToolNamesArePlain keeps each name of the table readable on a line.
func TestToolNamesArePlain(t *testing.T) {
	for _, def := range toolTable {
		if !plainKey.MatchString(def.name) {
			t.Errorf("tool %q is not plain", def.name)
		}
		for _, f := range def.fields {
			if !plainKey.MatchString(f.name) {
				t.Errorf("field %q of %s is not plain", f.name, def.name)
			}
		}
	}
}

func TestMaskTool(t *testing.T) {
	name64, name65 := strings.Repeat("n", 64), strings.Repeat("n", 65)
	for name, want := range map[string]string{
		"navigate":     "navigate",
		"no_such_tool": "no_such_tool",
		name64:         name64,
		name65:         "***",
		"a b":          "***",
		"":             "***",
	} {
		if got := maskTool(name); got != want {
			t.Errorf("maskTool(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestHeadMasksAndKeepsRecord(t *testing.T) {
	const rawURL, rawTool = "https://u:p@a/?c=1#f", "a b"
	rec := &callRecord{Head: audit.Head{ID: "ID1", Tool: rawTool, URL: rawURL}}
	h := rec.head(audit.EventStart)
	if h.Event != audit.EventStart || h.TS == 0 || h.ID != "ID1" {
		t.Errorf("head = %+v", h)
	}
	if h.Tool != "***" || h.URL != "https://***@a/?c=***#***" {
		t.Errorf("head = %+v, want masked values", h)
	}
	if rec.Tool != rawTool || rec.URL != rawURL {
		t.Errorf("record = %+v, want raw values", rec)
	}
}

func TestNewRecordURLField(t *testing.T) {
	const rawURL = "http://a/?c=1"
	args := `{"url":"` + rawURL + `"}`
	d := bareDaemon(t, Config{})
	for _, tt := range []struct{ name, tool, args, want string }{
		{"a tool that the daemon does not have", "no_such_tool", args, ""},
		{"an extra url", "page_text", `{"tab_id":12,"url":"` + rawURL + `"}`, ""},
		{"a tool that launch false leaves out", "browser_launch", args, ""},
		{"a url field", "tab_open", args, rawURL},
	} {
		if got := d.newRecord(toolCall(tt.tool, tt.args)).URL; got != tt.want {
			t.Errorf("%s: URL = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestLoopKeyReadsRawArgs has pairs of calls that differ only in a value that the
// log masks. Each pair has one form in the file and two loop keys. It fails if the
// key reads masked args.
func TestLoopKeyReadsRawArgs(t *testing.T) {
	for _, tt := range []struct{ name, tool, a, b string }{
		{"query value", "navigate", `{"tab_id":1,"url":"http://a/?code=1"}`, `{"tab_id":1,"url":"http://a/?code=2"}`},
		{"cursor", "page_text", `{"cursor":"1","tab_id":1}`, `{"cursor":"2","tab_id":1}`},
		{"bad tab id", "navigate", `{"tab_id":"a","url":"http://a/"}`, `{"tab_id":"b","url":"http://a/"}`},
		{"unknown tool", "no_such_tool", `{"x":"a"}`, `{"x":"b"}`},
		{"act text", "act", `{"action":"type","ref":"e1","tab_id":1,"text":"a"}`, `{"action":"type","ref":"e1","tab_id":1,"text":"b"}`},
		{"form_fill value", "form_fill", `{"fields":[{"ref":"e1","value":"a"}],"tab_id":1}`, `{"fields":[{"ref":"e1","value":"b"}],"tab_id":1}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := bareDaemon(t, Config{})
			path := openTestAudit(t, d)
			h := fullChain(d)
			for i := range loopLimit {
				if block := callTool(t, h, t.Context(), tt.tool, tt.a); block["code"] == "repeated_failure" {
					t.Fatalf("call %d of A: %v", i, block)
				}
			}
			if block := callTool(t, h, t.Context(), tt.tool, tt.b); block["code"] == "repeated_failure" {
				t.Errorf("B has the key of A: %v", block)
			}
			if block := callTool(t, h, t.Context(), tt.tool, tt.a); block["code"] != "repeated_failure" {
				t.Errorf("fourth call of A: %v", block)
			}
			var list []any
			for _, line := range readAudit(t, path) {
				if line["event"] == audit.EventStart {
					list = append(list, line["args"])
				}
			}
			if len(list) != loopLimit+2 {
				t.Fatalf("start lines = %v, want %d", list, loopLimit+2)
			}
			if !reflect.DeepEqual(list[0], list[loopLimit]) {
				t.Errorf("args in the file differ: %v and %v, so this pair does not test the mask", list[0], list[loopLimit])
			}
		})
	}
}

// TestMaskArgsAllowList is spec 17.3 (Audit): the start line of each tool keeps the
// fields of the allow list, and has *** for text, option, value, query, and cursor.
func TestMaskArgsAllowList(t *testing.T) {
	tools := buildTools(allOn)
	for _, tt := range []struct{ tool, args, want string }{
		{"act", `{"action":"key","key":"Enter","modifiers":["Shift","Meta"],"point":{"x":10,"y":20.5},"quiet_ms":0,"tab_id":12}`,
			`{"action":"key","key":"Enter","modifiers":["Shift","Meta"],"point":{"x":10,"y":20.5},"quiet_ms":0,"tab_id":12}`},
		{"act", `{"action":"type","ref":"e5","tab_id":12,"text":"hunter2"}`, `{"action":"type","ref":"e5","tab_id":12,"text":"***"}`},
		{"act", `{"action":"select","option":"Blood orange","ref":"e5","tab_id":12}`, `{"action":"select","option":"***","ref":"e5","tab_id":12}`},
		{"act", `{"accept":true,"action":"dialog","tab_id":12,"text":"hunter2"}`, `{"accept":true,"action":"dialog","tab_id":12,"text":"***"}`},
		{"act", `{"action":"scroll","dx":-5,"dy":10,"tab_id":12}`, `{"action":"scroll","dx":-5,"dy":10,"tab_id":12}`},
		{"act", `{"action":"drag","ref":"e1","tab_id":12,"to_point":{"x":3.5,"y":4}}`, `{"action":"drag","ref":"e1","tab_id":12,"to_point":{"x":3.5,"y":4}}`},
		{"find", `{"query":"Pay","tab_id":12}`, `{"query":"***","tab_id":12}`},
		{"read_page", `{"cursor":"g4:100","filter":"interactive","tab_id":12}`, `{"cursor":"***","filter":"interactive","tab_id":12}`},
		{"wait_for", `{"tab_id":12,"until":"ref","value":"e5"}`, `{"tab_id":12,"until":"ref","value":"***"}`},
	} {
		if got := maskArgs(tools[tt.tool], json.RawMessage(tt.args)); string(got) != tt.want {
			t.Errorf("%s: got  %s\nwant %s", tt.tool, got, tt.want)
		}
	}
	// With log false on every field but tab_id, only tab_id stays.
	off := *tools["act"]
	off.fields = slices.Clone(off.fields)
	for i := range off.fields {
		off.fields[i].log = off.fields[i].name == "tab_id"
	}
	const args = `{"action":"key","key":"Enter","modifiers":["Meta"],"ref":"e5","tab_id":12}`
	if got := maskArgs(&off, json.RawMessage(args)); string(got) != `{"action":"***","key":"***","modifiers":"***","ref":"***","tab_id":12}` {
		t.Errorf("no log: got %s", got)
	}
	if got := maskArgs(nil, json.RawMessage(args)); bytes.Contains(got, []byte("Enter")) || bytes.Contains(got, []byte("e5")) {
		t.Errorf("unknown tool: got %s", got)
	}
}

// key40 and key41 are key names at the bound of the field of type_secret and past it.
var (
	key40 = `"` + strings.Repeat("k", 40) + `"`
	key41 = `"` + strings.Repeat("k", 41) + `"`
)

// formItems21 is a value of fields of form_fill with one item past maxFormFields.
var formItems21 = "[" + strings.TrimSuffix(strings.Repeat(`{"ref":"e1","value":"x"},`, maxFormFields+1), ",") + "]"

// path1024 and path1025 are paths of file_upload at the bound of maxUploadPath and past it.
var (
	path1024 = `"/` + strings.Repeat("p", maxUploadPath-1) + `"`
	path1025 = `"/` + strings.Repeat("p", maxUploadPath) + `"`
)

// TestAuditFormsKeepOnlyTheirForm checks each name of spec 17.3 (Audit), on the row
// of a real tool, with a value of its form and with values that are not. A kept
// value is canonical.
func TestAuditFormsKeepOnlyTheirForm(t *testing.T) {
	tools := buildTools(allOn)
	for _, tt := range []struct {
		tool, key string
		kept      map[string]string // Value to its form on the line.
		masked    []string
	}{
		{"act", "action", map[string]string{`"click"`: `"click"`, `"dialog"`: `"dialog"`, `"type_secret"`: `"type_secret"`},
			[]string{`"type_password"`, `"hunter2"`, `"Click"`, `1`, `null`}},
		{"read_page", "filter", map[string]string{`"interactive"`: `"interactive"`, `"all"`: `"all"`}, []string{`"some"`, `true`}},
		{"wait_for", "until", map[string]string{`"idle"`: `"idle"`, `"text"`: `"text"`, `"user_done"`: `"user_done"`}, []string{`"done"`, `"x"`}},
		{"act", "field", map[string]string{`"Password"`: `"Password"`, `"My key_2-x"`: `"My key_2-x"`, `"\u0050in"`: `"Pin"`, key40: key40},
			[]string{key41, `"a/b"`, `""`, `"é"`, `"a\nb"`, `5`, `null`, `["Password"]`}},
		{"act", "ref", map[string]string{`"e1"`: `"e1"`, `"e999999"`: `"e999999"`}, []string{`"e0"`, `"e1234567"`, `"E1"`, `5`, `"#id"`}},
		{"act", "to_ref", map[string]string{`"e12"`: `"e12"`}, []string{`"e01"`}},
		{"act", "point", map[string]string{`{ "y" : 2, "x" : 1 }`: `{"x":1,"y":2}`, `{"x":0,"y":100000}`: `{"x":0,"y":100000}`},
			[]string{`{"x":1}`, `{"x":1,"y":2,"z":3}`, `{"x":-1,"y":2}`, `{"x":100001,"y":2}`, `{"x":"1","y":2}`, `[1,2]`, `{"x":1,"x":2}`}},
		{"act", "to_point", map[string]string{`{"x":3.5,"y":4}`: `{"x":3.5,"y":4}`}, []string{`{"x":null,"y":4}`}},
		{"act", "dx", map[string]string{`-100000`: `-100000`, `0`: `0`, `-0`: `0`, `100000`: `100000`}, []string{`100001`, `1.5`, `1e2`, `"5"`}},
		{"act", "dy", map[string]string{`-5`: `-5`}, []string{`-100001`}},
		{"act", "key", map[string]string{`"a"`: `"a"`, `"é"`: `"é"`, `"PageDown"`: `"PageDown"`},
			[]string{`"ab"`, `""`, `"\n"`, `"enter"`, `"F1"`, `5`}},
		{"act", "modifiers", map[string]string{`["Alt","Shift"]`: `["Alt","Shift"]`, `[]`: `[]`},
			[]string{`["Alt","Alt"]`, `["Cmd"]`, `"Shift"`, `null`, `[1]`}},
		{"act", "accept", map[string]string{`true`: `true`, `false`: `false`}, []string{`"true"`, `1`, `null`}},
		{"act", "quiet_ms", map[string]string{`0`: `0`, `10000`: `10000`}, []string{`-1`, `-0`, `10001`}},
		{"read_page", "max_items", map[string]string{`1`: `1`, `500`: `500`}, []string{`0`, `501`}},
		{"find", "max_results", map[string]string{`20`: `20`}, []string{`21`}},
		{"screenshot", "max_width", map[string]string{`320`: `320`, `2560`: `2560`}, []string{`319`, `2561`}},
		{"wait_for", "timeout_ms", map[string]string{`100`: `100`, `20000`: `20000`}, []string{`99`, `20001`}},
		{"form_fill", "fields", map[string]string{
			`[{"ref":"e3","value":"Ada"},{"ref":"e4","option":"Blue"},{"ref":"e5","secret":"Password"}]`: `[{"ref":"e3","value":"***"},{"option":"***","ref":"e4"},{"ref":"e5","secret":"Password"}]`,
			` [ { "secret" : "Pin" , "ref" : "e1" } ] `:                                                  `[{"ref":"e1","secret":"Pin"}]`,
			`[{"ref":"e1","secret":` + key40 + `}]`:                                                      `[{"ref":"e1","secret":` + key40 + `}]`,
		}, []string{`[]`, formItems21, `[{"ref":"e1","value":"a","secret":"Password"}]`, `[1]`, `"x"`, `null`,
			`[{"ref":"e1","secret":` + key41 + `}]`, `[{"ref":"e1"}]`, `[{"ref":"e0","value":"a"}]`, `{"ref":"e1","value":"a"}`}},
		{"file_upload", "path", map[string]string{
			`"/Users/u/Documents/note.txt"`: `"/Users/u/Documents/note.txt"`, `"~/Documents/note.txt"`: `"~/Documents/note.txt"`,
			path1024: path1024, `"/a"`: `"/a"`,
		}, []string{`""`, path1025, `"/a\u0000b"`, `5`, `null`, `["/a"]`}},
	} {
		def := tools[tt.tool]
		line := func(value string) string { return `{"` + tt.key + `":` + value + `}` }
		for value, form := range tt.kept {
			if got := maskArgs(def, json.RawMessage(line(value))); string(got) != line(form) {
				t.Errorf("%s.%s %s: got %s, want %s", tt.tool, tt.key, value, got, line(form))
			}
		}
		for _, value := range tt.masked {
			if got := maskArgs(def, json.RawMessage(line(value))); string(got) != line(`"***"`) {
				t.Errorf("%s.%s %s: got %s, want it masked", tt.tool, tt.key, value, got)
			}
		}
	}
}

// auditSamples are values of each kind, of the form and not. TestAuditFormEqualsCheck
// and TestSchemaAgreesWithCheck run each field of the table on all of them.
var auditSamples = []string{
	`0`, `-0`, `1`, `-1`, `5`, `1.5`, `1e2`, `20`, `21`, `99`, `100`, `319`, `320`, `500`, `501`, `2560`, `2561`,
	`10000`, `10001`, `20000`, `20001`, `100000`, `100001`, `-100000`, `-100001`, `9007199254740991`, `9007199254740992`,
	`""`, `"5"`, `"a"`, `"é"`, `"ab"`, `"Enter"`, `"enter"`, `"F1"`, `"e0"`, `"e1"`, `"e01"`, `"E1"`, `"e999999"`, `"e1234567"`,
	`"button.buy"`, `"click"`, `"type_secret"`, `"all"`, `"some"`, `"idle"`, `"user_done"`, `"http://a/"`, `"back"`,
	`"Password"`, `"My key_2-x"`, `"a/b"`, `" "`, `"a\tb"`, key40, key41,
	`true`, `false`, `"true"`, `null`, `[]`, `["Alt","Shift"]`, `["Alt","Alt"]`, `["Cmd"]`, `[1]`, `[1,2]`,
	`{}`, `{"x":1,"y":2}`, `{"x":1.5,"y":2.5}`, `{"x":100001,"y":2}`, `{"x":-1,"y":2}`, `{"x":1}`, `{"x":1,"y":2,"z":3}`, `{"x":"1","y":2}`,
	`[{"ref":"e1","value":"a"}]`, `[{"ref":"e1"}]`, `[{"ref":"e1","value":"a","secret":"Password"}]`, `[{"ref":"e1","value":""}]`,
	`"/a"`, `"~/a"`, `"/a\u0000b"`, path1024, path1025,
}

// TestAuditFormEqualsCheck: for each field on the allow list, the log keeps a value
// exactly when the check passes it. A URL is the exception: the log keeps any
// string, masked.
func TestAuditFormEqualsCheck(t *testing.T) {
	for _, def := range buildTools(allOn) {
		for _, f := range def.fields {
			if !f.log || f.kind == kindURL || f.kind == kindHistoryURL {
				continue
			}
			for _, value := range auditSamples {
				kept := !bytes.Equal(maskValue(def, f.name, []byte(value)), maskedValue)
				passed := checkField(f, []byte(value), new(checkedArgs)) == nil
				if kept != passed {
					t.Errorf("%s.%s %s: kept %v, check passed %v", def.name, f.name, value, kept, passed)
				}
			}
		}
	}
}
