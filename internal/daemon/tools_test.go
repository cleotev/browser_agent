package daemon

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

// allTools are the seven names of spec 17.1, sorted.
var allTools = []string{"browser_launch", "browser_status", "navigate", "page_text", "tab_close", "tab_list", "tab_open"}

// m21Tools are the tools of spec 17.3. They have result fixtures before the
// daemon has their rows. #124 adds the rows and moves them into allTools.
var m21Tools = []string{"act", "find", "read_page", "screenshot", "wait_for"}

func TestToolNames(t *testing.T) {
	got := slices.Sorted(maps.Keys(buildTools(true)))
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
	known := slices.Sorted(slices.Values(slices.Concat(allTools, m21Tools)))
	for _, name := range known {
		if !slices.Contains(stems, name) {
			t.Errorf("no results/%s.json", name)
		}
	}
	// The fixture runners of internal/proto fail a results file with no
	// result_<tool> def, so equal sets keep each results file on a known tool.
	// After #124 the check is allTools against the result tools of the schema.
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
	if !slices.Equal(defs, known) {
		t.Errorf("result defs of the schema = %v, want %v", defs, known)
	}
}

// TestTabToolsUseForward keeps each tool with a tab_id on callTab, because the
// blocked set is read only there.
func TestTabToolsUseForward(t *testing.T) {
	for _, def := range toolTable {
		hasTab := slices.ContainsFunc(def.fields, func(f field) bool { return f.kind == kindTabID })
		if hasTab && toolOverrides[def.name] != nil {
			t.Errorf("%s has a tab_id and an override: the override must use callTab, and this test must then change", def.name)
		}
	}
}

func TestToolSchemas(t *testing.T) {
	for name, def := range buildTools(true) {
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
				}
				low, high := f.kind.bounds()
				if p["type"] == "integer" && (p["minimum"] != float64(low) || p["maximum"] != float64(high)) {
					t.Errorf("field %s has bounds %v to %v, want %d to %d", f.name, p["minimum"], p["maximum"], low, high)
				}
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

func TestLaunchFalseDropsTool(t *testing.T) {
	tools := buildTools(false)
	if len(tools) != 6 {
		t.Errorf("got %d tools, want 6", len(tools))
	}
	if _, ok := tools["browser_launch"]; ok {
		t.Error("browser_launch is in the tools with launch false")
	}
}

// TestToolListUnder3000Tokens uses the estimate of 4 characters for each token.
func TestToolListUnder3000Tokens(t *testing.T) {
	var list []map[string]any
	for name, def := range buildTools(true) {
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

func TestOverrideEntryWins(t *testing.T) {
	called := false
	toolOverrides["tab_list"] = func(*Daemon, context.Context, checkedArgs, *mcp.CallToolRequest) toolOutcome {
		called = true
		return toolOutcome{}
	}
	t.Cleanup(func() { delete(toolOverrides, "tab_list") })
	buildTools(true)["tab_list"].handler(nil, context.Background(), checkedArgs{}, nil)
	if !called {
		t.Error("the override did not run")
	}
}
