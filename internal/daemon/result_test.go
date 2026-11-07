package daemon

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
)

const schemaDir = "../../schema"

// eventsFirst is the check of schema/README.md for the first key of a block.
var eventsFirst = regexp.MustCompile(`^\s*\{\s*"events"\s*:`)

// resolveSchema returns the root of one file in schemaDir.
func resolveSchema(file string) (*jsonschema.Resolved, error) {
	load := func(u *url.URL) (*jsonschema.Schema, error) {
		data, err := os.ReadFile(filepath.Join(schemaDir, path.Base(u.Path)))
		if err != nil {
			return nil, err
		}
		var s jsonschema.Schema
		return &s, json.Unmarshal(data, &s)
	}
	s, err := load(&url.URL{Path: file})
	if err != nil {
		return nil, err
	}
	return s.Resolve(&jsonschema.ResolveOptions{Loader: load})
}

// mcpSchema is the root of mcp_result.schema.json, resolved once.
var mcpSchema = sync.OnceValues(func() (*jsonschema.Resolved, error) { return resolveSchema("mcp_result.schema.json") })

// checkBlock fails the test unless raw passes the schema and has events first. It
// returns the decoded block.
func checkBlock(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	rs, err := mcpSchema()
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	if !eventsFirst.Match(raw) {
		t.Errorf("events is not the first key: %s", raw)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("block: %v", err)
	}
	if err := rs.Validate(v); err != nil {
		t.Errorf("block fails the schema: %s", raw)
	}
	return v
}

// someBrowser returns a paired browser.
func someBrowser() *Browser {
	return &Browser{
		Name:             "Google Chrome",
		OS:               "macOS",
		ChromeVersion:    "156.0.8078.80",
		Label:            "Work",
		ProfileDirectory: "Profile 1",
		Paired:           true,
	}
}

// okOutcome returns the outcome of a success with an inner result.
func okOutcome(t *testing.T, inner string) toolOutcome {
	t.Helper()
	e, err := proto.NewResponseOK("r1", json.RawMessage(inner))
	if err != nil {
		t.Fatal(err)
	}
	return toolOutcome{Reply: Reply{Envelope: e, Browser: someBrowser()}}
}

// wantFailure fails the test unless block is a failure with code.
func wantFailure(t *testing.T, block []byte, sum composed, code proto.ErrorCode) map[string]any {
	t.Helper()
	v := checkBlock(t, block)
	if sum.Code != code || v["code"] != string(code) {
		t.Errorf("got sum %+v, block %s, want %s", sum, block, code)
	}
	return v
}

func TestComposeEmptyEventsNotNull(t *testing.T) {
	for _, o := range []toolOutcome{okOutcome(t, `{}`), failed(asleep())} {
		block, _ := compose(o, nil, "h")
		if !strings.HasPrefix(string(block), `{"events":[],`) {
			t.Errorf("block = %s", block)
		}
		checkBlock(t, block)
	}
}

func TestComposeEventsFirst(t *testing.T) {
	events := []proto.Envelope{detachEvent(12), {Name: proto.EventGroupLost, Type: proto.TypeEvent}}
	navigate := `{"tab_id":12,"page":{"untrusted":true,"url":"http://a/","title":"t"},"result":{"status":"complete","method":"direct"}}`
	for _, o := range []toolOutcome{okOutcome(t, navigate), failed(detached())} {
		block, _ := compose(o, events, "h")
		got := checkBlock(t, block)["events"].([]any)
		if len(got) != 2 {
			t.Fatalf("events = %v, want 2", got)
		}
		first := got[0].(map[string]any)
		if first["name"] != "debugger_detached" || first["reason"] != "canceled_by_user" {
			t.Errorf("first event = %v", first)
		}
		if second := got[1].(map[string]any); len(second) != 1 {
			t.Errorf("group_lost = %v, want the name only", second)
		}
	}
}

func TestComposeResultDefault(t *testing.T) {
	for _, inner := range []string{`{}`, `{"result":null}`, `{"browser_id":"b","name":"n"}`} {
		block, sum := compose(okOutcome(t, inner), nil, "h")
		if sum.Code != "" {
			t.Errorf("%s: code %s", inner, sum.Code)
		}
		v := checkBlock(t, block)
		if r, ok := v["result"].(map[string]any); !ok || len(r) != 0 {
			t.Errorf("%s: result = %v, want {}", inner, v["result"])
		}
	}
}

func TestComposeBadInner(t *testing.T) {
	ok := func(raw string) proto.Envelope {
		return proto.Envelope{OK: new(true), Result: json.RawMessage(raw)}
	}
	unknownCode := proto.Error{Code: "not_a_code", Message: "m", Fix: "f", Source: proto.SourceBuiltin}
	unknownSource := proto.Error{Code: proto.CodeTimeout, Message: "m", Fix: "f", Source: "other"}
	noFix := proto.Error{Code: proto.CodeTimeout, Message: "m", Source: proto.SourceBuiltin}
	tests := []struct {
		name      string
		env       proto.Envelope
		noBrowser bool
	}{
		{name: "ok nil", env: proto.Envelope{}},
		{name: "ok false with no error", env: proto.Envelope{OK: new(false)}},
		{name: "unknown code", env: proto.NewResponseError("r", unknownCode)},
		{name: "unknown source", env: proto.NewResponseError("r", unknownSource)},
		{name: "no fix", env: proto.NewResponseError("r", noFix)},
		{name: "bad JSON", env: ok(`{`)},
		{name: "inner is an array", env: ok(`[]`)},
		{name: "result is an array", env: ok(`{"result":[]}`)},
		{name: "result is a number", env: ok(`{"result":5}`)},
		{name: "page with no tab_id", env: ok(`{"page":{"untrusted":true,"url":"u","title":"t"}}`)},
		{name: "untrusted false", env: ok(`{"tab_id":1,"page":{"untrusted":false,"url":"u","title":"t"}}`)},
		{name: "untrusted absent", env: ok(`{"tab_id":1,"page":{"url":"u","title":"t"}}`)},
		{name: "page of another type", env: ok(`{"tab_id":1,"page":{"untrusted":true,"url":5,"title":"t"}}`)},
		{name: "skipped_editable with text", env: ok(`{"tab_id":1,"page":{"untrusted":true,"url":"u","title":"t","skipped_editable":"LBA-DROP-CE","text":""}}`)},
		{name: "skipped_editable with a count", env: ok(`{"tab_id":1,"page":{"untrusted":true,"url":"u","title":"t","skipped_editable":2,"text":""}}`)},
		{name: "skipped_editable and no text", env: ok(`{"tab_id":1,"page":{"untrusted":true,"url":"u","title":"t","skipped_editable":true}}`)},
		{name: "skipped_editable and a null text", env: ok(`{"tab_id":1,"page":{"untrusted":true,"url":"u","title":"t","skipped_editable":true,"text":null}}`)},
		{name: "negative tab_id", env: ok(`{"tab_id":-1}`)},
		{name: "text tab_id", env: ok(`{"tab_id":"1"}`)},
		{name: "no browser", env: ok(`{}`), noBrowser: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := someBrowser()
			if tt.noBrowser {
				b = nil
			}
			block, sum := compose(toolOutcome{Reply: Reply{Envelope: tt.env, Browser: b}}, nil, "h")
			v := wantFailure(t, block, sum, proto.CodeCDPError)
			if v["fix"] != retryFix {
				t.Errorf("block %s", block)
			}
			if _, has := v["browser"]; has == tt.noBrowser {
				t.Errorf("browser key %v with no browser %v: %s", has, tt.noBrowser, block)
			}
		})
	}
}

// The daemon decodes the page into a struct, so a field with no struct field is lost
// here with no error. The block with the field must also pass the schema.
func TestComposeSkippedEditable(t *testing.T) {
	inner := func(field string) string {
		return `{"tab_id":1,"page":{"untrusted":true,"url":"u","title":"t",` + field + `"text":"kept"},"result":{}}`
	}
	for _, tt := range []struct {
		name, field string
		want        bool
	}{
		{name: "true", field: `"skipped_editable":true,`, want: true},
		{name: "absent", field: ``},
		{name: "false is left out", field: `"skipped_editable":false,`},
		{name: "null is left out", field: `"skipped_editable":null,`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			block, sum := compose(okOutcome(t, inner(tt.field)), nil, "h")
			if sum.Code != "" {
				t.Fatalf("code %s, block %s", sum.Code, block)
			}
			page := checkBlock(t, block)["page"].(map[string]any)
			got, ok := page["skipped_editable"]
			if ok != tt.want || (ok && got != true) {
				t.Errorf("skipped_editable = %v, %v, want %v: %s", got, ok, tt.want, block)
			}
			if page["text"] != "kept" {
				t.Errorf("text = %v", page["text"])
			}
			if tt.want && strings.Index(string(block), `"skipped_editable"`) > strings.Index(string(block), `"text"`) {
				t.Errorf("the field must come before the text: %s", block)
			}
		})
	}
}

func TestComposeKeepsBrowserError(t *testing.T) {
	e := proto.MustError(proto.CodePolicyRestricted, "blocked", "Ask the user.", proto.SourceOrganization)
	env := proto.NewResponseError("r", e)
	env.CDP = []string{"Page.navigate"}
	block, sum := compose(toolOutcome{Reply: Reply{Envelope: env, Browser: someBrowser()}}, nil, "h")
	v := wantFailure(t, block, sum, proto.CodePolicyRestricted)
	if v["source"] != "organization" || v["fix"] != "Ask the user." {
		t.Errorf("block = %s", block)
	}
	if !slices.Equal(sum.CDP, env.CDP) {
		t.Errorf("sum = %+v", sum)
	}
	if strings.Contains(string(block), "Page.navigate") {
		t.Errorf("cdp reached the text: %s", block)
	}
}

// codeForm is the keys of a failure with no browser (spec 17.1, Failure form).
var codeForm = []string{"code", "events", "fix", "message", "source"}

// failedOn returns the outcome of an unknown_tab answer from b.
func failedOn(b *Browser) toolOutcome {
	e := proto.MustError(proto.CodeUnknownTab, "tab 12 is not in this client's agent tab set",
		"Call tab_open to get a new tab.", proto.SourceBuiltin)
	return toolOutcome{Reply: Reply{Envelope: proto.NewResponseError("r", e), Browser: b}}
}

func TestComposeFailureNamesKnownBrowser(t *testing.T) {
	success, _ := compose(okOutcome(t, `{}`), nil, "h")
	block, sum := compose(failedOn(someBrowser()), nil, "h")
	v := wantFailure(t, block, sum, proto.CodeUnknownTab)
	if got, want := slices.Sorted(maps.Keys(v)), append([]string{"browser"}, codeForm...); !slices.Equal(got, want) {
		t.Errorf("keys = %v, want %v: a failure stays small", got, want)
	}
	if got, want := v["browser"], checkBlock(t, success)["browser"]; !reflect.DeepEqual(got, want) {
		t.Errorf("browser = %v, want the header of a success, %v", got, want)
	}
	if !strings.HasPrefix(string(block), `{"events":[],"code":"unknown_tab","message":`) {
		t.Errorf("the code form lost its start: %s", block)
	}
	if !regexp.MustCompile(`"source":"builtin","browser":\{[^{}]*\}\}$`).Match(block) {
		t.Errorf("browser is not the last key: %s", block)
	}
}

func TestComposeFailureKeepsCodeForm(t *testing.T) {
	for _, tt := range []struct {
		name string
		b    *Browser
	}{
		{"no browser", nil},
		{"no status and no record", &Browser{ID: "b1"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			block, sum := compose(failedOn(tt.b), nil, "h")
			v := wantFailure(t, block, sum, proto.CodeUnknownTab)
			if got := slices.Sorted(maps.Keys(v)); !slices.Equal(got, codeForm) {
				t.Errorf("keys = %v, want %v", got, codeForm)
			}
		})
	}
}

// TestComposeFailureNamesPairedBrowserWithNoStatus: a record names the browser, also
// before its status is answered.
func TestComposeFailureNamesPairedBrowserWithNoStatus(t *testing.T) {
	b := &Browser{ID: "b1", Label: "Work", ProfileDirectory: "Profile 1", Paired: true}
	block, sum := compose(failedOn(b), nil, "h")
	got := wantFailure(t, block, sum, proto.CodeUnknownTab)["browser"].(map[string]any)
	if got["label"] != "Work" || got["profile"] != "Profile 1" || got["name"] != "" {
		t.Errorf("browser = %v", got)
	}
}

func TestComposeStripsBrowserIDAndCDP(t *testing.T) {
	inner := `{"browser_id":"<uuid>","cdp":["Page.navigate"],"tab_id":12,` +
		`"result":{"ok":true,"browser_id":"<uuid>","cdp":["Page.navigate"]}}`
	o := okOutcome(t, inner)
	o.Reply.Envelope.CDP = []string{"Page.navigate"}
	block, sum := compose(o, nil, "h")
	if sum.Code != "" {
		t.Fatalf("failure: %s", block)
	}
	checkBlock(t, block)
	for _, word := range []string{"browser_id", "cdp", "uuid", "Page.navigate"} {
		if strings.Contains(string(block), word) {
			t.Errorf("block holds %s: %s", word, block)
		}
	}
	if !slices.Equal(sum.CDP, []string{"Page.navigate"}) {
		t.Errorf("sum.CDP = %v", sum.CDP)
	}
}

func TestComposeUnpairedNulls(t *testing.T) {
	o := okOutcome(t, `{}`)
	o.Reply.Browser = &Browser{Name: "Google Chrome", OS: "macOS", ChromeVersion: "1"}
	block, _ := compose(o, nil, "h")
	header := checkBlock(t, block)["browser"].(map[string]any)
	for _, key := range []string{"label", "profile"} {
		if value, ok := header[key]; !ok || value != nil {
			t.Errorf("%s = %v, want null", key, value)
		}
	}
	if header["host"] != "h" {
		t.Errorf("host = %v", header["host"])
	}
}

func TestComposeKeepsHTMLBytes(t *testing.T) {
	inner := `{"tab_id":1,"page":{"untrusted":true,"url":"http://a/?x=1&y=2","title":"<t>","text":"a & b <c> d"},"result":{}}`
	block, _ := compose(okOutcome(t, inner), nil, "h")
	for _, want := range []string{"a & b <c> d", "x=1&y=2", `"title":"<t>"`} {
		if !strings.Contains(string(block), want) {
			t.Errorf("block does not hold %q: %s", want, block)
		}
	}
	checkBlock(t, block)
}

func TestComposeResultOverride(t *testing.T) {
	o := okOutcome(t, `{"browser_id":"b"}`)
	o.Result = json.RawMessage(`{"paired":true,"protocol_version":1,"extension_version":"0.1.0","group":[],"permissions":"none (M1)"}`)
	block, sum := compose(o, nil, "h")
	if sum.Code != "" {
		t.Fatalf("failure: %s", block)
	}
	if got := checkBlock(t, block)["result"].(map[string]any); got["paired"] != true {
		t.Errorf("result = %v", got)
	}
}

func TestComposeSum(t *testing.T) {
	navigate := `{"tab_id":12,"page":{"untrusted":true,"url":"http://a/","title":"t"},"result":{"status":"complete","method":"history"}}`
	_, sum := compose(okOutcome(t, navigate), nil, "h")
	if sum.Code != "" || sum.Method != "history" || sum.URL != "http://a/" {
		t.Errorf("sum = %+v", sum)
	}
}

func TestComposeMatchesFixtures(t *testing.T) {
	for _, tool := range []string{"browser_status", "tab_open", "tab_close", "tab_list", "navigate", "page_text"} {
		t.Run(tool, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(schemaDir, "fixtures", "valid", "results", tool+".json"))
			if err != nil {
				t.Fatal(err)
			}
			block, sum := compose(okOutcome(t, string(raw)), []proto.Envelope{detachEvent(12)}, "h")
			if sum.Code != "" {
				t.Fatalf("failure: %s", block)
			}
			checkBlock(t, block)
		})
	}
}

func TestHostName(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"cleo-mac.local", "cleo-mac"},
		{"cleo-mac", "cleo-mac"},
		{"a.local.local", "a.local"},
		{"", ""},
	} {
		if got := trimHost(tt.in); got != tt.want {
			t.Errorf("trimHost(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	if strings.HasSuffix(hostName(), ".local") {
		t.Errorf("hostName() = %q", hostName())
	}
}

func TestRespondDrainsAndFillsRecord(t *testing.T) {
	d := bareDaemon(t, Config{})
	d.events.push(&link{}, detachEvent(12))
	rec := &callRecord{Head: audit.Head{URL: "http://from-args/"}}
	ctx := context.WithValue(t.Context(), recordKey{}, rec)
	res := d.respond(ctx, failed(detached()))
	if !res.IsError || len(res.Content) != 1 {
		t.Fatalf("result = %+v", res)
	}
	v := checkBlock(t, []byte(res.Content[0].(*mcp.TextContent).Text))
	if got := v["events"].([]any); len(got) != 1 {
		t.Errorf("events = %v, want 1", got)
	}
	if rec.Code != proto.CodeDebuggerDetached || rec.CDP != nil || rec.URL != "http://from-args/" {
		t.Errorf("record = %+v", rec)
	}
	if left := d.events.Drain(); len(left) != 0 {
		t.Errorf("queue holds %d events", len(left))
	}
}

func TestRespondKeepsEventsOfCancelledCall(t *testing.T) {
	d := bareDaemon(t, Config{})
	d.events.push(&link{}, detachEvent(12))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res := d.respond(ctx, failed(callCancelled()))
	v := checkBlock(t, []byte(res.Content[0].(*mcp.TextContent).Text))
	if got := v["events"].([]any); len(got) != 0 {
		t.Errorf("events = %v, want none", got)
	}
	if left := d.events.Drain(); len(left) != 1 {
		t.Errorf("queue holds %d events, want 1", len(left))
	}
}

// bannedWord matches the words that a refusal must not hold. tab_list is a tool
// and not a rule list, and the underscore keeps it out of the match.
var bannedWord = regexp.MustCompile(`\.md\b|\bconfig\b|\blist\b|/Users|/\.config|policy\.yaml|Local State`)

// daemonRefusals returns each refusal the daemon can build, with the given launch
// setting.
func daemonRefusals(t *testing.T, launch bool) []proto.Error {
	t.Helper()
	r := refusals{launch: launch}
	work := pairing.Record{BrowserID: "b1", Label: "Work", ProfileDirectory: "Profile 1"}
	list := []proto.Error{
		r.noBrowser(""),
		r.noBrowser("Profile 1"),
		r.ambiguous([]pairing.Record{work, work}, 0),
		r.ambiguous([]pairing.Record{work}, 1),
		r.ambiguous(nil, 2),
		r.ambiguousAs("more than one profile paired", []pairing.Record{work, work}, 0),
		unknownProfile([]string{"Default", "Profile 1"}),
		extensionMissing(),
		bindDeclined(),
		localStateFailed(),
		startFailed(),
		pairingWriteFailed(),
		asleep(),
		tooLarge(proto.TypeRequest),
		tooLarge(proto.TypeControl),
		waitEnded(),
		callCancelled(),
		detached(),
		badResponse(),
		*versionError(proto.FromHost, 2),
		*versionError(proto.FromExtension, 2),
	}
	if launch { // Only browser_launch can reach it, and its fix names that tool.
		list = append(list, otherDirOpen("Work", "Profile 1"))
	}
	raws := []string{`5`, `{"a":1,"a":2}`, `{"x":1}`, `{}`, `{"tab_id":"x","url":5,"max_chars":0,"cursor":"","profile":""}`,
		`{"tab_id":1,"url":null,"max_chars":null,"cursor":null,"profile":null}`}
	for _, def := range buildTools(launch) {
		for _, raw := range raws {
			if _, refusal := checkArgs(def, json.RawMessage(raw)); refusal != nil {
				list = append(list, *refusal)
			}
		}
	}
	for _, u := range []string{"", "data:x", "chrome://x", "about:x", "http://", "ftp://a/"} {
		for _, history := range []bool{false, true} {
			list = append(list, *checkURL(u, history))
		}
	}
	return list
}

func TestRefusalTextRules(t *testing.T) {
	for _, launch := range []bool{true, false} {
		for _, e := range daemonRefusals(t, launch) {
			if e.Fix == "" || e.Message == "" {
				t.Errorf("empty text: %+v", e)
			}
			text := e.Message + " " + e.Fix
			if m := bannedWord.FindString(text); m != "" {
				t.Errorf("text holds %q: %q", m, text)
			}
			if !launch && strings.Contains(text, "browser_launch") {
				t.Errorf("launch false, and text names browser_launch: %q", text)
			}
		}
	}
}
