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
var fixtureBuckets = []string{"valid", "invalid", "valid/mcp", "invalid/mcp", "valid/results"}

// fixtureCase is one fixture and the schema that its path selects.
type fixtureCase struct {
	Rel    string // Slash path relative to fixtures/.
	Bucket string
	Schema string
	Def    string // Entry of $defs. Empty means the root of Schema.
	Valid  bool
}

// fixtureRule applies the routing table of schema/README.md to one path.
func fixtureRule(rel string) (fixtureCase, error) {
	dir, base := path.Split(rel)
	bucket := strings.TrimSuffix(dir, "/")
	tool, isJSON := strings.CutSuffix(base, ".json")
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
	case "valid/results":
		c.Schema, c.Def, c.Valid = messagesSchema, "result_"+tool, true
	default:
		return fixtureCase{}, fmt.Errorf("fixture %s: no rule for this directory", rel)
	}
	return c, nil
}

// walkFixtures routes every file under root. It skips names that start with a
// dot and returns one error for each other file with no rule.
func walkFixtures(root string) ([]fixtureCase, []error) {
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
		c, err := fixtureRule(filepath.ToSlash(rel))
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
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	return rs.Validate(v)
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
	cases, errs := walkFixtures(fixturesDir)
	for _, err := range errs {
		t.Error(err)
	}
	if len(cases) == 0 {
		t.Fatal("no fixtures found")
	}
	for _, c := range cases {
		t.Run(c.Rel, func(t *testing.T) {
			err := validateRaw(t, resolveSchema(t, c.Schema, c.Def), readFixture(t, c.Rel))
			if c.Valid && err != nil {
				t.Errorf("want pass: %v", err)
			}
			if !c.Valid && err == nil {
				t.Error("passed, want a validation failure")
			}
		})
	}
	t.Logf("ran %d fixtures", len(cases))
}

func TestFixtureBucketsNotEmpty(t *testing.T) {
	cases, errs := walkFixtures(fixturesDir)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	counts := map[string]int{}
	for _, c := range cases {
		counts[c.Bucket]++
	}
	for _, bucket := range fixtureBuckets {
		if counts[bucket] == 0 {
			t.Errorf("bucket %s has no fixtures", bucket)
		}
	}
}

func TestFixtureRule(t *testing.T) {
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
	}
	for _, tt := range tests {
		got, err := fixtureRule(tt.rel)
		if err != nil {
			t.Errorf("%s: %v", tt.rel, err)
		} else if got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.rel, got, tt.want)
		}
	}
	for _, rel := range []string{"valid/x.txt", "other/x.json", "invalid/results/x.json", "valid/mcp/sub/x.json"} {
		if got, err := fixtureRule(rel); err == nil {
			t.Errorf("%s: got %+v, want an error", rel, got)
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
	cases, errs := walkFixtures(root)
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
		EventHello, EventClientGone, EventBindResult, EventDebuggerDetached, EventGroupLost,
		EventCaptchaDetected, EventUserDone, EventDownloadPending, EventDownloadDone,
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
	sameSet(t, "answer", answers, []string{AnswerConfirmed, AnswerDeclined, AnswerAllowed})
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
	e, err := Decode(readFixture(t, "valid/event_hello_host.json"))
	if err != nil {
		t.Fatal(err)
	}
	if e.V != ProtocolVersion || e.ProtocolVersion != ProtocolVersion {
		t.Errorf("v = %d, protocol_version = %d, want %d", e.V, e.ProtocolVersion, ProtocolVersion)
	}
}
