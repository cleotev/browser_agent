package fakeext

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// T-X1
func TestParseExampleScript(t *testing.T) {
	s, err := LoadScript(filepath.Join("testdata", "example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.BrowserID != "browser-a" {
		t.Errorf("browser_id = %q", s.BrowserID)
	}
	if got := len(s.Tools["navigate"]); got != 2 {
		t.Errorf("navigate replies = %d, want 2", got)
	}
	if got := len(s.Tools["page_text"]); got != 3 {
		t.Errorf("page_text replies = %d, want 3", got)
	}
	if !s.Controls["ping"][0].Hold {
		t.Error("ping reply 0 is not a hold")
	}
	if got := len(s.Controls["bind_prompt"][0].Events); got != 1 {
		t.Errorf("bind_prompt events = %d, want 1", got)
	}
	if _, err := New(Config{Script: s}); err != nil {
		t.Errorf("New: %v", err)
	}
}

// T-X2
func TestParseScriptRejects(t *testing.T) {
	const goodError = `{"code":"timeout","message":"m","fix":"f","source":"builtin"}`
	tests := []struct {
		name, script string
	}{
		{"empty", ``},
		{"blank", "  \n"},
		{"bad json", `{"tools":`},
		{"null", `null`},
		{"array", `[]`},
		{"trailing data", `{} {}`},
		{"unknown key", `{"tool":{}}`},
		{"unknown reply key", `{"tools":{"navigate":[{"delays":"1s"}]}}`},
		{"negative version", `{"protocol_version":-1}`},
		{"browser_launch tool", `{"tools":{"browser_launch":[{}]}}`},
		{"browser_launch tool, case", `{"tools":{"Browser_Launch":[{}]}}`},
		{"browser_launch fixture", `{"tools":{"navigate":[{"fixture":"browser_launch"}]}}`},
		{"browser_launch fixture on a tool, case", `{"tools":{"navigate":[{"fixture":"BROWSER_LAUNCH"}]}}`},
		{"browser_launch fixture on a control", `{"controls":{"ping":[{"fixture":"browser_launch"}]}}`},
		{"fixture path", `{"tools":{"navigate":[{"fixture":"../results/browser_launch"}]}}`},
		{"tool path", `{"tools":{"../results/browser_launch":[{}]}}`},
		{"unknown error code", `{"tools":{"navigate":[{"error":{"code":"nope","message":"m","fix":"f","source":"builtin"}}]}}`},
		{"error no message", `{"tools":{"navigate":[{"error":{"code":"timeout","fix":"f","source":"builtin"}}]}}`},
		{"error no fix", `{"tools":{"navigate":[{"error":{"code":"timeout","message":"m","source":"builtin"}}]}}`},
		{"error bad source", `{"tools":{"navigate":[{"error":{"code":"timeout","message":"m","fix":"f","source":"nope"}}]}}`},
		{"result with error", `{"tools":{"navigate":[{"result":{},"error":` + goodError + `}]}}`},
		{"patch with result", `{"tools":{"navigate":[{"result":{},"patch":{}}]}}`},
		{"patch with error", `{"tools":{"navigate":[{"patch":{},"error":` + goodError + `}]}}`},
		{"fixture with result", `{"tools":{"navigate":[{"fixture":"navigate","result":{}}]}}`},
		{"hold with result", `{"tools":{"navigate":[{"hold":true,"result":{}}]}}`},
		{"hold with error", `{"tools":{"navigate":[{"hold":true,"error":` + goodError + `}]}}`},
		{"result not an object", `{"tools":{"navigate":[{"result":[]}]}}`},
		{"result null", `{"tools":{"navigate":[{"result":null}]}}`},
		{"patch not an object", `{"tools":{"navigate":[{"patch":3}]}}`},
		{"bad delay", `{"tools":{"navigate":[{"delay":"soon"}]}}`},
		{"negative delay", `{"tools":{"navigate":[{"delay":"-1s"}]}}`},
		{"fixture on a control", `{"controls":{"ping":[{"fixture":"navigate"}]}}`},
		{"patch on a control", `{"controls":{"ping":[{"patch":{}}]}}`},
		{"bad delay on a control", `{"controls":{"ping":[{"delay":"soon"}]}}`},
		{"event no name", `{"tools":{"navigate":[{"events":[{"client":"$client"}]}]}}`},
		{"event not an object", `{"controls":{"ping":[{"events":[3]}]}}`},
		{"page with no error", `{"tools":{"act":[{"page":{"untrusted":true,"cover":{"role":"r","name":"n"}}}]}}`},
		{"page with a result", `{"tools":{"act":[{"result":{},"page":{"untrusted":true,"cover":{"role":"r","name":"n"}}}]}}`},
		{"page on a control", `{"controls":{"ping":[{"error":` + goodError + `,"page":{"untrusted":true,"cover":{"role":"r","name":"n"}}}]}}`},
		{"masked on a control", `{"controls":{"ping":[{"masked":true}]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if s, err := ParseScript([]byte(tt.script)); err == nil {
				t.Errorf("got %+v, want an error", s)
			}
		})
	}
}

func TestSetChecksMatchParse(t *testing.T) {
	e := newExt(t, nil)
	if err := e.SetTool("navigate", Reply{Delay: "soon"}); err == nil {
		t.Error("SetTool took a bad delay")
	}
	if err := e.SetTool("browser_launch", Reply{}); err == nil {
		t.Error("SetTool took browser_launch")
	}
	if err := e.SetTool("navigate", Reply{Fixture: "browser_launch"}); err == nil {
		t.Error("SetTool took the browser_launch fixture")
	}
	if err := e.SetTool("no_such_tool", Reply{}); err == nil {
		t.Error("SetTool took a tool with no fixture and no answer")
	}
	if err := e.SetControl("ping", Reply{Patch: json.RawMessage(`{}`)}); err == nil {
		t.Error("SetControl took a patch")
	}
}

// T-X3
func TestMergePatch(t *testing.T) {
	tests := []struct {
		name, target, patch, want string
	}{
		{"replace", `{"a":1,"b":2}`, `{"a":3}`, `{"a":3,"b":2}`},
		{"add", `{"a":1}`, `{"b":2}`, `{"a":1,"b":2}`},
		{"nested", `{"page":{"url":"u","title":"t"}}`, `{"page":{"title":"x"}}`, `{"page":{"url":"u","title":"x"}}`},
		{"null deletes", `{"a":1,"b":2}`, `{"a":null}`, `{"b":2}`},
		{"nested null deletes", `{"a":{"b":1,"c":2}}`, `{"a":{"b":null}}`, `{"a":{"c":2}}`},
		{"null on absent key", `{"a":1}`, `{"b":null}`, `{"a":1}`},
		{"object over scalar", `{"a":1}`, `{"a":{"b":null,"c":2}}`, `{"a":{"c":2}}`},
		{"array replaces", `{"a":[1,2]}`, `{"a":[3]}`, `{"a":[3]}`},
		{"empty string stays", `{"a":"x"}`, `{"a":""}`, `{"a":""}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, err := decodeObject([]byte(tt.target))
			if err != nil {
				t.Fatal(err)
			}
			patch, err := decodeObject([]byte(tt.patch))
			if err != nil {
				t.Fatal(err)
			}
			want, err := decodeObject([]byte(tt.want))
			if err != nil {
				t.Fatal(err)
			}
			if got := mergePatch(target, patch); !reflect.DeepEqual(got, any(want)) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

// T-X4
func TestNewMissingResultsDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	if _, err := New(Config{ResultsDir: dir}); err == nil || !strings.Contains(err.Error(), "absent") {
		t.Errorf("err = %v, want one that names the directory", err)
	}
}

// copyResults returns a copy of the results directory without browser_launch.
func copyResults(t *testing.T) string {
	t.Helper()
	src := resultsDir(t)
	dst := t.TempDir()
	for _, tool := range fixtureTools {
		data, err := os.ReadFile(filepath.Join(src, tool+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, tool+".json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// T-X5
func TestNewMissingFixture(t *testing.T) {
	dir := copyResults(t)
	if _, err := New(Config{ResultsDir: dir}); err != nil {
		t.Fatalf("New without browser_launch.json: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "tab_list.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{ResultsDir: dir}); err == nil || !strings.Contains(err.Error(), "tab_list") {
		t.Errorf("err = %v, want one that names tab_list", err)
	}
}

// T-X6
func TestNewFixtureNotObject(t *testing.T) {
	for _, body := range []string{`[1]`, `null`, `"text"`, `{`} {
		dir := copyResults(t)
		if err := os.WriteFile(filepath.Join(dir, "navigate.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(Config{ResultsDir: dir}); err == nil || !strings.Contains(err.Error(), "navigate") {
			t.Errorf("%s: err = %v, want one that names navigate", body, err)
		}
	}
}

// T-X7
func TestDefaultResultsDir(t *testing.T) {
	got, err := defaultResultsDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != resultsDir(t) {
		t.Errorf("got %s, want %s", got, resultsDir(t))
	}
	if _, err := os.Stat(filepath.Join(got, "navigate.json")); err != nil {
		t.Error(err)
	}
}

func TestScriptNamesAFixtureThatIsMissing(t *testing.T) {
	s, err := ParseScript([]byte(`{"tools":{"navigate":[{"fixture":"absent"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{Script: s}); err == nil || !strings.Contains(err.Error(), "absent") {
		t.Errorf("err = %v, want one that names the fixture", err)
	}
}
