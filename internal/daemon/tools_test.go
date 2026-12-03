package daemon

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
)

// allTools are the seven names of spec 17.1, the five of spec 17.3, and the two of
// spec 17.4, sorted.
var allTools = []string{"act", "browser_launch", "browser_status", "find", "hand_over", "navigate", "page_text",
	"read_page", "screenshot", "tab_add", "tab_close", "tab_list", "tab_open", "wait_for"}

// contractOnly are the result_<tool> defs of spec 17.4 and 17.5 with no tool in the
// daemon: secret_site is an inner request, and each P1 name waits for its tool issue,
// which moves it to allTools in the same PR (AM41).
var contractOnly = []string{"secret_site", "clipboard", "console_read", "downloads_list", "eval_js", "file_upload", "form_fill", "network_read", "record_gif"}

// toolsWithout returns allTools without names.
func toolsWithout(names ...string) []string {
	return slices.DeleteFunc(slices.Clone(allTools), func(n string) bool { return slices.Contains(names, n) })
}

func TestToolNames(t *testing.T) {
	got := slices.Sorted(maps.Keys(buildTools(allOn)))
	if !slices.Equal(got, allTools) {
		t.Errorf("tools = %v, want %v", got, allTools)
	}
	files, err := filepath.Glob(filepath.Join(schemaDir, "fixtures", "valid", "results", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stems []string
	for _, f := range files {
		stems = append(stems, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	for _, name := range allTools {
		if !slices.Contains(stems, name) {
			t.Errorf("no results/%s.json", name)
		}
	}
	// The fixture runners of internal/proto fail a results file with no
	// result_<tool> def, so equal sets keep each results file on a known tool.
	data, err := os.ReadFile(filepath.Join(schemaDir, "messages.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var defs []string
	for name := range schema.Defs {
		if tool, ok := strings.CutPrefix(name, "result_"); ok {
			defs = append(defs, tool)
		}
	}
	slices.Sort(defs)
	if want := slices.Sorted(slices.Values(slices.Concat(allTools, contractOnly))); !slices.Equal(defs, want) {
		t.Errorf("result defs of the schema = %v, want allTools and contractOnly = %v", defs, want)
	}
}

// TestTabToolsUseForward keeps each tool with a tab_id on callTab, because the
// blocked set is read only there. The act override of #258 uses forward for each
// action but type_secret, and callTab for both steps of type_secret:
// TestTypeSecretBlockedTab proves it.
func TestTabToolsUseForward(t *testing.T) {
	for _, def := range toolTable {
		hasTab := slices.ContainsFunc(def.fields, func(f field) bool { return f.kind == kindTabID })
		if hasTab && toolOverrides[def.name] != nil && def.name != "act" {
			t.Errorf("%s has a tab_id and an override: the override must use callTab, and this test must then change", def.name)
		}
	}
}

func TestToolSchemas(t *testing.T) {
	for name, def := range buildTools(allOn) {
		t.Run(name, func(t *testing.T) {
			var s map[string]any
			if err := json.Unmarshal(def.schema, &s); err != nil {
				t.Fatal(err)
			}
			if s["type"] != "object" {
				t.Errorf("type = %v, want object", s["type"])
			}
			if s["additionalProperties"] != false {
				t.Errorf("additionalProperties = %v, want false", s["additionalProperties"])
			}
			if _, ok := s["outputSchema"]; ok {
				t.Error("the schema has outputSchema")
			}
			props, ok := s["properties"].(map[string]any)
			if !ok {
				t.Fatalf("properties = %v, want an object", s["properties"])
			}
			var required []any
			for _, f := range def.fields {
				p, ok := props[f.name].(map[string]any)
				if !ok {
					t.Errorf("field %s is not in properties", f.name)
					continue
				}
				if p["description"] != f.desc {
					t.Errorf("field %s has description %v", f.name, p["description"])
				}
				wantFieldSchema(t, f, p)
				if f.required {
					required = append(required, f.name)
				}
			}
			if len(props) != len(def.fields) {
				t.Errorf("properties has %d keys, want %d", len(props), len(def.fields))
			}
			got, present := s["required"].([]any)
			if present != (len(required) > 0) || !slices.Equal(got, required) {
				t.Errorf("required = %v, want %v", s["required"], required)
			}
		})
	}
}

// wantFieldSchema fails unless p, the decoded schema of f, has the type and the
// bounds of the kind and parameters of f.
func wantFieldSchema(t *testing.T, f field, p map[string]any) {
	t.Helper()
	words := func(v any) []string {
		var out []string
		for _, w := range v.([]any) {
			out = append(out, w.(string))
		}
		return out
	}
	bad := false
	switch f.kind {
	case kindTabID, kindInteger:
		bad = p["type"] != "integer" || p["minimum"] != float64(f.low) || p["maximum"] != float64(f.high)
	case kindText:
		_, hasMin := p["minLength"]
		_, hasMax := p["maxLength"]
		bad = p["type"] != "string" || hasMin != (f.low > 0) || hasMax != (f.high > 0) ||
			(hasMin && p["minLength"] != float64(f.low)) || (hasMax && p["maxLength"] != float64(f.high))
	case kindEnum:
		bad = p["type"] != "string" || !slices.Equal(words(p["enum"]), f.words)
	case kindEnumSet:
		items, _ := p["items"].(map[string]any)
		bad = p["type"] != "array" || p["uniqueItems"] != true || items["type"] != "string" || !slices.Equal(words(items["enum"]), f.words)
	case kindRef:
		bad = p["type"] != "string" || p["pattern"] != refPattern.String()
	case kindKeyName:
		bad = p["type"] != "string" || p["pattern"] != keyNamePattern.String() || len(p) != 3
	case kindPoint:
		props, _ := p["properties"].(map[string]any)
		number := map[string]any{"type": "number", "minimum": 0.0, "maximum": float64(maxPoint)}
		bad = p["type"] != "object" || p["additionalProperties"] != false || !reflect.DeepEqual(p["required"], []any{"x", "y"}) ||
			!reflect.DeepEqual(props, map[string]any{"x": number, "y": number})
	case kindKey:
		bad = p["type"] != "string" || p["minLength"] != 1.0
	case kindBoolean:
		bad = p["type"] != "boolean"
	case kindURL, kindHistoryURL:
		bad = p["type"] != "string" || len(p) != 2
	}
	if bad {
		t.Errorf("field %s has schema %v", f.name, p)
	}
}

// TestBuildToolsSettings is spec 17.3 (Screenshots) and the launch switch of M1:
// 14 tools with both on, 13 with one off, and 12 with both off.
func TestBuildToolsSettings(t *testing.T) {
	for _, tt := range []struct {
		launch, screenshots bool
		want                []string
	}{
		{true, true, allTools},
		{true, false, toolsWithout("screenshot")},
		{false, true, toolsWithout("browser_launch")},
		{false, false, toolsWithout("browser_launch", "screenshot")},
	} {
		got := slices.Sorted(maps.Keys(buildTools(config.Settings{Launch: tt.launch, Screenshots: tt.screenshots})))
		if !slices.Equal(got, tt.want) {
			t.Errorf("launch %v, screenshots %v: tools = %v, want %v", tt.launch, tt.screenshots, got, tt.want)
		}
	}
}

// TestToolListUnder3000Tokens uses the estimate of 4 characters for each token.
func TestToolListUnder3000Tokens(t *testing.T) {
	var list []map[string]any
	for name, def := range buildTools(allOn) {
		list = append(list, map[string]any{"name": name, "description": def.desc, "inputSchema": def.schema})
	}
	raw, err := proto.EncodeValue(list)
	if err != nil {
		t.Fatal(err)
	}
	if tokens := len(raw) / 4; tokens >= 3000 {
		t.Errorf("about %d tokens, want under 3000", tokens)
	}
}

// TestQuietTools is spec 17.3, field rule 7: act, navigate, and wait_for forward
// quiet_ms, and only act takes it in a call.
func TestQuietTools(t *testing.T) {
	var quiet, takes []string
	for _, def := range toolTable {
		if def.quiet {
			quiet = append(quiet, def.name)
		}
		if slices.ContainsFunc(def.fields, func(f field) bool { return f.name == "quiet_ms" }) {
			takes = append(takes, def.name)
		}
	}
	slices.Sort(quiet)
	if !slices.Equal(quiet, []string{"act", "navigate", "wait_for"}) {
		t.Errorf("quiet tools = %v", quiet)
	}
	if !slices.Equal(takes, []string{"act"}) {
		t.Errorf("tools with a quiet_ms field = %v", takes)
	}
}

func TestWithQuietMS(t *testing.T) {
	for _, tt := range []struct {
		raw  string
		ms   int
		want string
	}{
		{`{}`, 1500, `{"quiet_ms":1500}`},
		{`{"tab_id":1}`, 0, `{"quiet_ms":0,"tab_id":1}`},
		{`{"action":"click","quiet_ms":250,"ref":"e1","tab_id":1}`, 700, `{"action":"click","quiet_ms":250,"ref":"e1","tab_id":1}`},
		{`{"quiet_ms":0,"tab_id":1}`, 700, `{"quiet_ms":0,"tab_id":1}`},
		{`{"tab_id":9007199254740991,"url":"http://a/?x=<1>&y=2"}`, 700, `{"quiet_ms":700,"tab_id":9007199254740991,"url":"http://a/?x=<1>&y=2"}`},
		{`{"point":{"x":1.50,"y":2},"tab_id":1}`, 1, `{"point":{"x":1.50,"y":2},"quiet_ms":1,"tab_id":1}`},
	} {
		if got := withQuietMS(json.RawMessage(tt.raw), tt.ms); string(got) != tt.want {
			t.Errorf("withQuietMS(%s, %d) = %s, want %s", tt.raw, tt.ms, got, tt.want)
		}
	}
}

// TestSchemaAgreesWithCheck runs each field of the table on the samples: a value
// that the check passes passes the schema. The schema refuses exactly what the
// check refuses, apart from what a schema cannot say: the key of act, and the
// integer forms -0 and 1e2. A key name of type_secret has its pattern, so it is exact.
func TestSchemaAgreesWithCheck(t *testing.T) {
	for _, def := range buildTools(allOn) {
		for _, f := range def.fields {
			raw, err := proto.EncodeValue(f.schema())
			if err != nil {
				t.Fatal(err)
			}
			var s jsonschema.Schema
			if err := json.Unmarshal(raw, &s); err != nil {
				t.Fatal(err)
			}
			rs, err := s.Resolve(nil)
			if err != nil {
				t.Fatalf("%s.%s: %v", def.name, f.name, err)
			}
			for _, value := range auditSamples {
				var v any
				if err := json.Unmarshal([]byte(value), &v); err != nil {
					t.Fatal(err)
				}
				schemaOK := rs.Validate(v) == nil
				checkOK := checkField(f, []byte(value), new(checkedArgs)) == nil
				integer := f.kind == kindTabID || f.kind == kindInteger
				exact := f.kind != kindKey && !(integer && (value == "-0" || value == "1e2"))
				if checkOK && !schemaOK || exact && checkOK != schemaOK {
					t.Errorf("%s.%s %s: check %v, schema %v", def.name, f.name, value, checkOK, schemaOK)
				}
			}
		}
	}
}

func TestOverrideEntryWins(t *testing.T) {
	called := false
	toolOverrides["tab_list"] = func(*Daemon, context.Context, checkedArgs, *mcp.CallToolRequest) toolOutcome {
		called = true
		return toolOutcome{}
	}
	t.Cleanup(func() { delete(toolOverrides, "tab_list") })
	buildTools(allOn)["tab_list"].handler(nil, context.Background(), checkedArgs{}, nil)
	if !called {
		t.Error("the override did not run")
	}
}
