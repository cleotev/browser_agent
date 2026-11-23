package proto

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

const (
	messagesSchema = "messages.schema.json"
	mcpSchema      = "mcp_result.schema.json"
)

var (
	schemaDir   = filepath.Join("..", "..", "schema")
	fixturesDir = filepath.Join(schemaDir, "fixtures")
)

// fixtureBuckets lists the directories of the routing table in schema/README.md.
var fixtureBuckets = []string{"valid", "invalid", "valid/mcp", "invalid/mcp", "valid/results", "invalid/results"}

// fixtureCase is one fixture and the schema that its path selects.
type fixtureCase struct {
	Rel    string // Slash path relative to fixtures/.
	Bucket string
	Schema string
	Def    string // Entry of $defs. Empty means the root of Schema.
	Valid  bool
}

// resultTool returns the longest prefix of stem that is stem itself or ends
// before an "_", and that is in tools. So results/act_select_script.json checks
// against result_act. It returns "" if no prefix is a tool.
func resultTool(stem string, tools []string) string {
	for end := len(stem); end > 0; end-- {
		if end < len(stem) && stem[end] != '_' {
			continue
		}
		if slices.Contains(tools, stem[:end]) {
			return stem[:end]
		}
	}
	return ""
}

// schemaResultTools returns the tools that have a result_<tool> entry in $defs.
func schemaResultTools() ([]string, error) {
	s, err := readSchema(messagesSchema)
	if err != nil {
		return nil, err
	}
	var tools []string
	for _, name := range slices.Sorted(maps.Keys(s.Defs)) {
		if tool, ok := strings.CutPrefix(name, "result_"); ok {
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		return nil, fmt.Errorf("no result_<tool> entry in $defs")
	}
	return tools, nil
}

// fixtureTree is the routed fixture tree. The files do not change during a run,
// so the tree is read once. Callers must not change the slice.
var fixtureTree = sync.OnceValues(func() ([]fixtureCase, []error) {
	tools, err := schemaResultTools()
	if err != nil {
		return nil, []error{err}
	}
	return walkFixtures(fixturesDir, tools)
})

// fixtureRule applies the routing table of schema/README.md to one path. tools
// are the names that a results fixture can check against.
func fixtureRule(rel string, tools []string) (fixtureCase, error) {
	dir, base := path.Split(rel)
	bucket := strings.TrimSuffix(dir, "/")
	stem, isJSON := strings.CutSuffix(base, ".json")
	if !isJSON {
		return fixtureCase{}, fmt.Errorf("fixture %s: no rule for this file", rel)
	}
	c := fixtureCase{Rel: rel, Bucket: bucket}
	switch bucket {
	case "valid":
		c.Schema, c.Valid = messagesSchema, true
	case "invalid":
		c.Schema = messagesSchema
	case "valid/mcp":
		c.Schema, c.Valid = mcpSchema, true
	case "invalid/mcp":
		c.Schema = mcpSchema
	case "valid/results", "invalid/results":
		tool := resultTool(stem, tools)
		if tool == "" {
			return fixtureCase{}, fmt.Errorf("fixture %s: no rule for this name: no result_<tool> entry matches", rel)
		}
		c.Schema, c.Def, c.Valid = messagesSchema, "result_"+tool, bucket == "valid/results"
	default:
		return fixtureCase{}, fmt.Errorf("fixture %s: no rule for this directory", rel)
	}
	return c, nil
}

// walkFixtures routes every file under root. It skips names that start with a
// dot and returns one error for each other file with no rule.
func walkFixtures(root string, tools []string) ([]fixtureCase, []error) {
	var cases []fixtureCase
	var errs []error
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		c, err := fixtureRule(filepath.ToSlash(rel), tools)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		cases = append(cases, c)
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return cases, errs
}

func readSchema(name string) (*jsonschema.Schema, error) {
	data, err := os.ReadFile(filepath.Join(schemaDir, name))
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	return &s, json.Unmarshal(data, &s)
}

func loadSchema(u *url.URL) (*jsonschema.Schema, error) {
	return readSchema(path.Base(u.Path))
}

// resolveSchema returns the root of file, or its $defs entry def if def is set.
func resolveSchema(t *testing.T, file, def string) *jsonschema.Resolved {
	t.Helper()
	s, err := readSchema(file)
	if err != nil {
		t.Fatal(err)
	}
	if def != "" {
		s = &jsonschema.Schema{Ref: s.ID + "#/$defs/" + def}
	}
	rs, err := s.Resolve(&jsonschema.ResolveOptions{Loader: loadSchema})
	if err != nil {
		t.Fatalf("resolve %s %s: %v", file, def, err)
	}
	return rs
}

// validateRaw returns the validation error of raw. Bad JSON fails the test, so
// that it cannot count as the expected failure of an invalid fixture.
func validateRaw(t *testing.T, rs *jsonschema.Resolved, raw []byte) error {
	t.Helper()
	return rs.Validate(decodeAny(t, raw))
}

// wantValid fails the test unless raw passes rs when valid is true and fails it
// when valid is false.
func wantValid(t *testing.T, rs *jsonschema.Resolved, raw []byte, valid bool) {
	t.Helper()
	err := validateRaw(t, rs, raw)
	if valid && err != nil {
		t.Errorf("want pass: %v", err)
	}
	if !valid && err == nil {
		t.Error("passed, want a validation failure")
	}
}

// schemaCache resolves each pair of schema file and $defs entry once.
type schemaCache map[[2]string]*jsonschema.Resolved

func (c schemaCache) get(t *testing.T, file, def string) *jsonschema.Resolved {
	t.Helper()
	key := [2]string{file, def}
	if c[key] == nil {
		c[key] = resolveSchema(t, file, def)
	}
	return c[key]
}

func readFixture(t *testing.T, rel string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixturesDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFixtures(t *testing.T) {
	cases, errs := fixtureTree()
	for _, err := range errs {
		t.Error(err)
	}
	if len(cases) == 0 {
		t.Fatal("no fixtures found")
	}
	resolved := schemaCache{}
	for _, c := range cases {
		t.Run(c.Rel, func(t *testing.T) {
			wantValid(t, resolved.get(t, c.Schema, c.Def), readFixture(t, c.Rel), c.Valid)
		})
	}
	t.Logf("ran %d fixtures", len(cases))
}

func TestFixtureBucketsNotEmpty(t *testing.T) {
	for _, b := range fixtureBuckets {
		t.Run(b, func(t *testing.T) { fixturesIn(t, b) })
	}
}

func TestFixtureRule(t *testing.T) {
	tools := []string{"navigate", "read_page", "act", "tab_open"}
	tests := []struct {
		rel  string
		want fixtureCase
	}{
		{"valid/a.json", fixtureCase{Rel: "valid/a.json", Bucket: "valid", Schema: messagesSchema, Valid: true}},
		{"invalid/a.json", fixtureCase{Rel: "invalid/a.json", Bucket: "invalid", Schema: messagesSchema}},
		{"valid/mcp/a.json", fixtureCase{Rel: "valid/mcp/a.json", Bucket: "valid/mcp", Schema: mcpSchema, Valid: true}},
		{"invalid/mcp/a.json", fixtureCase{Rel: "invalid/mcp/a.json", Bucket: "invalid/mcp", Schema: mcpSchema}},
		{"valid/results/navigate.json", fixtureCase{
			Rel: "valid/results/navigate.json", Bucket: "valid/results", Schema: messagesSchema,
			Def: "result_navigate", Valid: true,
		}},
		{"valid/results/read_page.json", fixtureCase{
			Rel: "valid/results/read_page.json", Bucket: "valid/results", Schema: messagesSchema,
			Def: "result_read_page", Valid: true,
		}},
		{"valid/results/act_select_script.json", fixtureCase{
			Rel: "valid/results/act_select_script.json", Bucket: "valid/results", Schema: messagesSchema,
			Def: "result_act", Valid: true,
		}},
		{"valid/results/navigate_link_click.json", fixtureCase{
			Rel: "valid/results/navigate_link_click.json", Bucket: "valid/results", Schema: messagesSchema,
			Def: "result_navigate", Valid: true,
		}},
		{"invalid/results/read_page_ref_number.json", fixtureCase{
			Rel: "invalid/results/read_page_ref_number.json", Bucket: "invalid/results", Schema: messagesSchema,
			Def: "result_read_page",
		}},
	}
	for _, tt := range tests {
		got, err := fixtureRule(tt.rel, tools)
		if err != nil {
			t.Errorf("%s: %v", tt.rel, err)
		} else if got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.rel, got, tt.want)
		}
	}
	for _, rel := range []string{
		"valid/x.txt", "other/x.json", "invalid/results/x.json", "valid/results/actx.json",
		"valid/results/nope.json", "valid/mcp/sub/x.json", "valid/results/sub/act.json",
	} {
		if got, err := fixtureRule(rel, tools); err == nil {
			t.Errorf("%s: got %+v, want an error", rel, got)
		}
	}
}

func TestResultTool(t *testing.T) {
	tests := []struct {
		stem  string
		tools []string
		want  string
	}{
		{"act", []string{"act"}, "act"},
		{"act_dialog", []string{"act"}, "act"},
		{"act_select_script", []string{"act", "act_select"}, "act_select"},
		{"read_page", []string{"read", "read_page"}, "read_page"},
		{"actx", []string{"act"}, ""},
		{"nope", []string{"act"}, ""},
		{"_act", []string{"act"}, ""},
	}
	for _, tt := range tests {
		if got := resultTool(tt.stem, tt.tools); got != tt.want {
			t.Errorf("resultTool(%q, %v) = %q, want %q", tt.stem, tt.tools, got, tt.want)
		}
	}
}

func TestWalkFixturesFailsOnUnknownPath(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		".DS_Store", ".hidden/x.json", "valid/.DS_Store", "valid/ok.json", "notes.txt", "weird/a.json",
	} {
		name := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cases, errs := walkFixtures(root, nil)
	if len(cases) != 1 || cases[0].Rel != "valid/ok.json" {
		t.Errorf("cases = %+v, want only valid/ok.json", cases)
	}
	if len(errs) != 2 {
		t.Fatalf("errs = %v, want 2", errs)
	}
	for i, want := range []string{"notes.txt", "weird/a.json"} {
		if !strings.Contains(errs[i].Error(), want) {
			t.Errorf("errs[%d] = %v, want %s", i, errs[i], want)
		}
	}
}

// messageForms returns the forms of the root oneOf of the messages schema.
func messageForms(t *testing.T) []*jsonschema.Schema {
	t.Helper()
	s, err := readSchema(messagesSchema)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.OneOf) == 0 {
		t.Fatal("root oneOf is empty")
	}
	forms := make([]*jsonschema.Schema, 0, len(s.OneOf))
	for _, branch := range s.OneOf {
		name, ok := strings.CutPrefix(branch.Ref, "#/$defs/")
		if !ok || s.Defs[name] == nil {
			t.Fatalf("root oneOf entry %q is not a $defs reference", branch.Ref)
		}
		forms = append(forms, s.Defs[name])
	}
	return forms
}

// schemaEnum returns the enum of one $defs entry, in schema order.
func schemaEnum(t *testing.T, def string) []string {
	t.Helper()
	s, err := readSchema(messagesSchema)
	if err != nil {
		t.Fatal(err)
	}
	entry := s.Defs[def]
	if entry == nil {
		t.Fatalf("no $defs entry %s", def)
	}
	return enumStrings(t, entry.Enum)
}

func enumStrings(t *testing.T, values []any) []string {
	t.Helper()
	out := make([]string, 0, len(values))
	for _, v := range values {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("enum value %v is not a string", v)
		}
		out = append(out, s)
	}
	return out
}

func propertyConst(form *jsonschema.Schema, prop string) (string, bool) {
	p := form.Properties[prop]
	if p == nil || p.Const == nil {
		return "", false
	}
	s, ok := (*p.Const).(string)
	return s, ok
}

// formConsts returns the const of prop over the forms whose type const is typ.
// An empty typ selects every form.
func formConsts(t *testing.T, typ, prop string) []string {
	t.Helper()
	var out []string
	for _, form := range messageForms(t) {
		if got, _ := propertyConst(form, "type"); typ != "" && got != typ {
			continue
		}
		if v, ok := propertyConst(form, prop); ok {
			out = append(out, v)
		}
	}
	return out
}

func stringsOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

// sameSet fails the test unless schema and code hold the same values, ignoring
// order and repeats. Several forms can share one value, such as hello.
func sameSet(t *testing.T, label string, schema, code []string) {
	t.Helper()
	inSchema := slices.Compact(slices.Sorted(slices.Values(schema)))
	inCode := slices.Compact(slices.Sorted(slices.Values(code)))
	if len(inSchema) == 0 {
		t.Errorf("%s: schema has no values", label)
	}
	if !slices.Equal(inSchema, inCode) {
		t.Errorf("%s:\nschema %v\ncode   %v", label, inSchema, inCode)
	}
}

func TestErrorCodesMatchSchema(t *testing.T) {
	want := schemaEnum(t, "error_code")
	if got := stringsOf(errorCodes); !slices.Equal(got, want) {
		t.Errorf("errorCodes:\ngot  %v\nwant %v", got, want)
	}
}

func TestErrorSourcesMatchSchema(t *testing.T) {
	want := schemaEnum(t, "error_source")
	if got := stringsOf(errorSources); !slices.Equal(got, want) {
		t.Errorf("errorSources:\ngot  %v\nwant %v", got, want)
	}
}

func TestEventNamesMatchSchema(t *testing.T) {
	sameSet(t, "event names", formConsts(t, TypeEvent, "name"), []string{
		EventHello, EventClientGone, EventBindResult, EventBindPick, EventDebuggerDetached, EventGroupLost,
		EventCaptchaDetected, EventUserDone, EventDownloadPending, EventDownloadDone, EventPromptResult,
	})
}

func TestDialogTypesMatchSchema(t *testing.T) {
	sameSet(t, "dialog types", schemaEnum(t, "dialog_type"), []string{
		DialogAlert, DialogConfirm, DialogPrompt, DialogBeforeUnload,
	})
}

func TestControlNamesMatchSchema(t *testing.T) {
	sameSet(t, "control names", formConsts(t, TypeControl, "name"), []string{
		ControlPing, ControlSetTabMode, ControlBindPrompt,
	})
}

func TestTypesAndFromMatchSchema(t *testing.T) {
	sameSet(t, "type", formConsts(t, "", "type"), []string{TypeRequest, TypeResponse, TypeControl, TypeEvent})
	sameSet(t, "from", formConsts(t, TypeEvent, "from"), []string{FromHost, FromDaemon, FromExtension})
}

func TestReasonAndAnswerEnumsMatchSchema(t *testing.T) {
	sameSet(t, "reason", schemaEnum(t, "detach_reason"), []string{ReasonCanceledByUser, ReasonTargetClosed})

	var answers []string
	for _, form := range messageForms(t) {
		if p := form.Properties["answer"]; p != nil {
			answers = append(answers, enumStrings(t, p.Enum)...)
		}
	}
	sameSet(t, "answer", answers, []string{
		AnswerConfirmed, AnswerDeclined, AnswerAllowed, AnswerAllow, AnswerDecline, AnswerStopped,
	})
	sameSet(t, "prompt kind", schemaEnum(t, "prompt_kind"), []string{
		PromptSite, PromptProtected, PromptDownload, PromptTabAdd,
	})
	sameSet(t, "prompt rule", schemaEnum(t, "prompt_rule"), []string{
		RuleSite, RulePattern, RuleSticky, RuleRForm, RuleRURL, RuleTargetPath, RuleDeclinedTarget, RuleNoFocus,
		RuleAskEach, RuleDownload, RuleTabAdd,
	})
	sameSet(t, "prompt choice", schemaEnum(t, "prompt_choice"), []string{ChoiceOnce, ChoiceSession, ChoiceAlways})
}

func TestEnvelopeFieldsMatchSchema(t *testing.T) {
	var inSchema []string
	for _, form := range messageForms(t) {
		inSchema = slices.AppendSeq(inSchema, maps.Keys(form.Properties))
	}
	typ := reflect.TypeFor[Envelope]()
	var inCode []string
	for i := range typ.NumField() {
		field := typ.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			t.Errorf("field %s has no JSON name", field.Name)
			continue
		}
		inCode = append(inCode, name)
	}
	sameSet(t, "envelope fields", inSchema, inCode)
}

func TestProtocolVersionMatchesFixture(t *testing.T) {
	e := mustDecode(t, readFixture(t, "valid/event_hello_host.json"))
	if e.V != ProtocolVersion || e.ProtocolVersion != ProtocolVersion {
		t.Errorf("v = %d, protocol_version = %d, want %d", e.V, e.ProtocolVersion, ProtocolVersion)
	}
}

// Every valid fixture holds the current version, so that no fixture names an
// older wire (schema/README.md, Versions).
func TestValidFixturesUseProtocolVersion(t *testing.T) {
	for _, c := range fixturesIn(t, "valid") {
		e := mustDecode(t, readFixture(t, c.Rel))
		if e.V != ProtocolVersion {
			t.Errorf("%s: v = %d, want %d", c.Rel, e.V, ProtocolVersion)
		}
		if e.Type == TypeEvent && e.Name == EventHello && e.ProtocolVersion != ProtocolVersion {
			t.Errorf("%s: protocol_version = %d, want %d", c.Rel, e.ProtocolVersion, ProtocolVersion)
		}
	}
	var found int
	for _, c := range fixturesIn(t, "valid/mcp") {
		result, _ := decodeObject(t, readFixture(t, c.Rel))["result"].(map[string]any)
		v, ok := result["protocol_version"]
		if !ok {
			continue
		}
		found++
		if v != float64(ProtocolVersion) {
			t.Errorf("%s: result.protocol_version = %v, want %d", c.Rel, v, ProtocolVersion)
		}
	}
	if found == 0 {
		t.Error("no valid/mcp fixture has result.protocol_version")
	}
}

// TestSchemaLimits checks the edges of the limits that spec 17.3 and 17.4 set on
// refs, frames, states, items, labels, match texts, and v.
func TestSchemaLimits(t *testing.T) {
	item := func(key string, value any) map[string]any {
		m := map[string]any{"ref": "e1", "role": "button", "name": "Press me"}
		m[key] = value
		return m
	}
	page := func(n int) map[string]any {
		items := make([]any, n)
		for i := range items {
			items[i] = item("ref", fmt.Sprintf("e%d", i+1))
		}
		return map[string]any{
			"untrusted": true, "url": "http://127.0.0.1:8765/m2/click.html", "title": "LBA click", "items": items,
		}
	}
	bindPick := func(label string) map[string]any {
		return map[string]any{
			"v": ProtocolVersion, "type": TypeEvent, "name": EventBindPick,
			"browser_id": "<uuid>", "profile_directory": "Profile 1", "label": label,
		}
	}
	groupLost := func(v int) map[string]any {
		return map[string]any{"v": v, "type": TypeEvent, "name": EventGroupLost, "client": "<pid>", "tab_ids": []int{12, 13}}
	}
	setTabMode := func(match string) map[string]any {
		return map[string]any{
			"v": ProtocolVersion, "id": "<uuid>", "type": TypeControl, "name": ControlSetTabMode,
			"args": map[string]any{"tab_id": 12, "mode": "ask_each", "reason": "injection", "match": match},
		}
	}
	pageMatch := func(match string) map[string]any {
		m := page(0)
		m["injection_match"] = match
		return m
	}
	const smile = "\U0001F600"
	tests := []struct {
		name  string
		def   string
		doc   any
		valid bool
	}{
		{"ref e0", "page_item", item("ref", "e0"), false},
		{"ref e1", "page_item", item("ref", "e1"), true},
		{"ref e999999", "page_item", item("ref", "e999999"), true},
		{"ref e1000000", "page_item", item("ref", "e1000000"), false},
		{"ref e01", "page_item", item("ref", "e01"), false},
		{"ref number", "page_item", item("ref", 5), false},
		{"ref selector", "page_item", item("ref", "button.buy"), false},
		{"frame f0", "page_item", item("frame", "f0"), false},
		{"frame f1", "page_item", item("frame", "f1"), true},
		{"frame f12", "page_item", item("frame", "f12"), true},
		{"state repeated", "page_item", item("state", []string{"focused", "focused"}), false},
		{"state hidden", "page_item", item("state", []string{"hidden"}), false},
		{"items 500", "page", page(500), true},
		{"items 501", "page", page(501), false},
		{"label empty", "event_bind_pick", bindPick(""), false},
		{"label 1", "event_bind_pick", bindPick("a"), true},
		{"label 40", "event_bind_pick", bindPick(strings.Repeat("a", 40)), true},
		{"label 41", "event_bind_pick", bindPick(strings.Repeat("a", 41)), false},
		{"label 40 emoji", "event_bind_pick", bindPick(strings.Repeat(smile, 40)), true},
		{"label 41 emoji", "event_bind_pick", bindPick(strings.Repeat(smile, 41)), false},
		{"match empty", "control_set_tab_mode", setTabMode(""), false},
		{"match 200 emoji", "control_set_tab_mode", setTabMode(strings.Repeat(smile, 200)), true},
		{"match 201 emoji", "control_set_tab_mode", setTabMode(strings.Repeat(smile, 201)), false},
		{"injection_match 200 emoji", "page", pageMatch(strings.Repeat(smile, 200)), true},
		{"injection_match 201 emoji", "page", pageMatch(strings.Repeat(smile, 201)), false},
		{"v 1", "event_group_lost", groupLost(1), false},
		{"v previous", "event_group_lost", groupLost(ProtocolVersion - 1), false},
		{"v current", "event_group_lost", groupLost(ProtocolVersion), true},
		{"v later", "event_group_lost", groupLost(ProtocolVersion + 1), true},
	}
	resolved := schemaCache{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(tt.doc)
			if err != nil {
				t.Fatal(err)
			}
			wantValid(t, resolved.get(t, messagesSchema, tt.def), raw, tt.valid)
		})
	}
}
