package proto

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fixturesIn returns the fixtures of the named buckets.
func fixturesIn(t *testing.T, buckets ...string) []fixtureCase {
	t.Helper()
	all, errs := fixtureTree()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	var cases []fixtureCase
	for _, c := range all {
		if slices.Contains(buckets, c.Bucket) {
			cases = append(cases, c)
		}
	}
	if len(cases) == 0 {
		t.Fatalf("no fixtures in %v", buckets)
	}
	return cases
}

func decodeAny(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return v
}

func decodeObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	m, ok := decodeAny(t, raw).(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object", raw)
	}
	return m
}

func sameJSON(t *testing.T, got, want []byte) {
	t.Helper()
	if !reflect.DeepEqual(decodeAny(t, got), decodeAny(t, want)) {
		t.Errorf("JSON differs:\ngot  %s\nwant %s", got, want)
	}
}

func mustEncode(t *testing.T, e Envelope) []byte {
	t.Helper()
	return mustEncodeValue(t, e)
}

func mustEncodeValue(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := EncodeValue(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mustDecode(t *testing.T, raw []byte) Envelope {
	t.Helper()
	e, err := Decode(raw)
	if err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return e
}

// decodeStrict is Decode with unknown fields refused, so a schema field with no
// struct field shows up as an error.
func decodeStrict(t *testing.T, raw []byte) Envelope {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var e Envelope
	if err := dec.Decode(&e); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return e
}

func mustSetClient(t *testing.T, raw []byte, client string) []byte {
	t.Helper()
	got, err := SetClient(raw, client)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// rejectCase is one bad input. A nil want means any error, as the encoding/json
// errors are unwrapped.
type rejectCase struct {
	name string
	raw  string
	want error
}

// wantRejects runs call on each case and checks the error.
func wantRejects(t *testing.T, tests []rejectCase, call func(raw []byte) error) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := call([]byte(tt.raw))
			if err == nil {
				t.Fatal("got no error")
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestEnvelopeRoundTripValidFixtures(t *testing.T) {
	for _, c := range fixturesIn(t, "valid") {
		t.Run(c.Rel, func(t *testing.T) {
			raw := readFixture(t, c.Rel)
			e := decodeStrict(t, raw)
			if decoded := mustDecode(t, raw); !reflect.DeepEqual(decoded, e) {
				t.Errorf("Decode = %+v, strict decode = %+v", decoded, e)
			}
			sameJSON(t, mustEncode(t, e), raw)
		})
	}
}

// TestRawFieldsOnValidFixtures keeps the types of the two raw fields on the
// fixtures: Lists decodes each lists object with no lost key, and each form of
// the prompt key has one reader, which refuses the other form.
func TestRawFieldsOnValidFixtures(t *testing.T) {
	for _, c := range fixturesIn(t, "valid") {
		t.Run(c.Rel, func(t *testing.T) {
			e := mustDecode(t, readFixture(t, c.Rel))
			if len(e.Lists) > 0 {
				dec := json.NewDecoder(bytes.NewReader(e.Lists))
				dec.DisallowUnknownFields()
				var lists Lists
				if err := dec.Decode(&lists); err != nil {
					t.Fatalf("lists: %v", err)
				}
				sameJSON(t, mustEncodeValue(t, lists), e.Lists)
			}
			if len(e.Prompt) == 0 {
				return
			}
			prompt, promptErr := e.ResponsePrompt()
			id, idErr := e.PromptID()
			switch e.Type {
			case TypeResponse:
				if promptErr != nil || idErr == nil {
					t.Fatalf("ResponsePrompt err = %v, PromptID err = %v, want only the second", promptErr, idErr)
				}
				sameJSON(t, mustEncodeValue(t, prompt), e.Prompt)
			case TypeEvent:
				if idErr != nil || id == "" || promptErr == nil {
					t.Errorf("PromptID = %q, %v, ResponsePrompt err = %v, want an id and only the second error", id, idErr, promptErr)
				}
			default:
				t.Errorf("a %s has a prompt", e.Type)
			}
		})
	}
}

func TestEnvelopeRoundTripEdgeValues(t *testing.T) {
	root := resolveSchema(t, messagesSchema, "")
	// $V stands for ProtocolVersion, so a version bump needs no edit here.
	tests := []struct{ name, raw string }{
		{"tab_id 0", `{"v":$V,"type":"event","name":"user_done","client":"c","tab_id":0}`},
		{"host_pid 0", `{"v":$V,"type":"event","name":"hello","from":"host","protocol_version":$V,"lba_version":"0.5.0","host_pid":0}`},
		{"client_path empty", `{"v":$V,"type":"event","name":"hello","from":"daemon","protocol_version":$V,"lba_version":"0.5.0",` +
			`"client_name":"c","client_path":"","lists":{}}`},
		{"extension_version empty", `{"v":$V,"type":"event","name":"hello","from":"extension","protocol_version":$V,` +
			`"browser_id":"b","extension_version":""}`},
		{"cdp empty", `{"v":$V,"id":"a","type":"response","ok":true,"result":{},"cdp":[]}`},
		{"inner false", `{"v":$V,"id":"a","type":"request","tool":"act","args":{},"inner":false}`},
		{"label null", `{"v":$V,"type":"event","name":"hello","from":"daemon","protocol_version":$V,"lba_version":"0.5.0",` +
			`"client_name":"c","client_path":"/p","lists":{},"label":null,"profile_directory":null,"paired":false}`},
		{"masked false", `{"v":$V,"id":"a","type":"response","ok":true,"result":{},"masked":false}`},
		{"profiles empty", `{"v":$V,"type":"event","name":"hello","from":"daemon","protocol_version":$V,"lba_version":"0.5.0",` +
			`"client_name":"c","client_path":"/p","lists":{},"profiles":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := []byte(strings.ReplaceAll(tt.raw, "$V", strconv.Itoa(ProtocolVersion)))
			if err := validateRaw(t, root, raw); err != nil {
				t.Fatalf("case is not schema-valid: %v", err)
			}
			sameJSON(t, mustEncode(t, mustDecode(t, raw)), raw)
		})
	}
}

func TestAbsentAndEmptyStayDistinct(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		key     string
		field   func(Envelope) json.RawMessage
		want    string // Empty means the key is absent.
	}{
		{"ping has no args", "valid/control_ping.json", "args", func(e Envelope) json.RawMessage { return e.Args }, ""},
		{"request has empty args", "valid/request_act.json", "args", func(e Envelope) json.RawMessage { return e.Args }, "{}"},
		{"hello has no label", "valid/event_hello_daemon.json", "label", func(e Envelope) json.RawMessage { return e.Label }, ""},
		{"hello has null label", "valid/event_hello_daemon_unpaired.json", "label", func(e Envelope) json.RawMessage { return e.Label }, "null"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := mustDecode(t, readFixture(t, tt.fixture))
			if got := string(tt.field(e)); got != tt.want {
				t.Errorf("decoded %s = %q, want %q", tt.key, got, tt.want)
			}
			if _, present := decodeObject(t, mustEncode(t, e))[tt.key]; present != (tt.want != "") {
				t.Errorf("encoded key %s present = %v, want %v", tt.key, present, tt.want != "")
			}
		})
	}
}

func TestRawFixturesRoundTrip(t *testing.T) {
	for _, c := range fixturesIn(t, "valid/mcp", "valid/results") {
		t.Run(c.Rel, func(t *testing.T) {
			raw := readFixture(t, c.Rel)
			var held json.RawMessage
			if err := json.Unmarshal(raw, &held); err != nil {
				t.Fatal(err)
			}
			got, err := encodeJSON(held)
			if err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, raw)
		})
	}
}

func TestDecodeRejects(t *testing.T) {
	wantRejects(t, []rejectCase{
		{"null", `null`, ErrBadEnvelope},
		{"empty object", `{}`, ErrBadEnvelope},
		{"array", `[]`, nil},
		{"bad JSON", `{"v":`, nil},
		{"wrong field type", `{"v":"1","type":"event"}`, nil},
	}, func(raw []byte) error {
		_, err := Decode(raw)
		return err
	})
}

func TestDecodeKeepsUnknownCode(t *testing.T) {
	raw := []byte(`{"v":1,"id":"a","type":"response","ok":false,` +
		`"error":{"code":"from_a_later_build","message":"m","fix":"f","source":"builtin"}}`)
	e := mustDecode(t, raw)
	if e.Error == nil || e.Error.Code != "from_a_later_build" {
		t.Fatalf("error = %+v", e.Error)
	}
	sameJSON(t, mustEncode(t, e), raw)
}

func TestEncodeDoesNotEscapeHTML(t *testing.T) {
	got := mustEncode(t, Envelope{
		V: ProtocolVersion, ID: "<uuid>", Client: "<pid>", Type: TypeResponse, OK: new(true),
		Result: json.RawMessage(`{"text":"<pid>"}`),
	})
	if n := bytes.Count(got, []byte("<pid>")); n != 2 {
		t.Errorf("found <pid> %d times in %s, want 2", n, got)
	}
	if !bytes.Contains(got, []byte("<uuid>")) {
		t.Errorf("no <uuid> in %s", got)
	}
	if bytes.HasSuffix(got, []byte("\n")) {
		t.Error("output ends in a newline")
	}
}

func TestNewError(t *testing.T) {
	tests := []struct {
		name    string
		code    ErrorCode
		message string
		fix     string
		source  ErrorSource
		want    string // Word that the error must name.
	}{
		{"no code", "", "m", "f", SourceBuiltin, "code"},
		{"no message", CodeTimeout, "", "f", SourceBuiltin, "message"},
		{"no fix", CodeTimeout, "m", "", SourceBuiltin, "fix"},
		{"no source", CodeTimeout, "m", "f", "", "source"},
		{"unknown code", "not_a_code", "m", "f", SourceBuiltin, "code"},
		{"unknown source", CodeTimeout, "m", "f", "nobody", "source"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewError(tt.code, tt.message, tt.fix, tt.source)
			if err == nil {
				t.Fatal("got no error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to name %s", err, tt.want)
			}
		})
	}

	got, err := NewError(CodeStaleRef, "m", "f", SourceUser)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Error{Code: CodeStaleRef, Message: "m", Fix: "f", Source: SourceUser}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestMustErrorPanics(t *testing.T) {
	panicked := func(message string) (p bool) {
		defer func() { p = recover() != nil }()
		MustError(CodeTimeout, message, "f", SourceBuiltin)
		return false
	}
	if !panicked("") {
		t.Error("no panic on an empty message")
	}
	if panicked("m") {
		t.Error("panic on valid values")
	}
}

func TestErrorImplementsError(t *testing.T) {
	wrapped := fmt.Errorf("call failed: %w", MustError(CodeTimeout, "too slow", "f", SourceBuiltin))
	var got Error
	if !errors.As(wrapped, &got) {
		t.Fatalf("errors.As found no Error in %v", wrapped)
	}
	if got.Code != CodeTimeout {
		t.Errorf("code = %s", got.Code)
	}
	if got.Error() != "timeout: too slow" {
		t.Errorf("Error() = %q", got.Error())
	}
}

func TestConstructorsMatchSchema(t *testing.T) {
	root := resolveSchema(t, messagesSchema, "")
	failure := MustError(CodeStaleRef, "m", "f", SourceBuiltin)
	tests := []struct {
		name  string
		build func() (Envelope, error)
	}{
		{"request nil args", func() (Envelope, error) { return NewRequest("a", "act", nil) }},
		{"request args", func() (Envelope, error) { return NewRequest("a", "act", map[string]any{"ref": "e1"}) }},
		{"inner request", func() (Envelope, error) {
			e, err := NewRequest("a", "browser_status", nil)
			e.Inner = new(true)
			return e, err
		}},
		{"response nil result", func() (Envelope, error) { return NewResponseOK("a", nil) }},
		{"response result", func() (Envelope, error) { return NewResponseOK("a", map[string]any{"tab_id": 1}) }},
		{"response error", func() (Envelope, error) { return NewResponseError("a", failure), nil }},
		{"ping", func() (Envelope, error) { return NewControl("a", ControlPing, nil) }},
		{"set_tab_mode", func() (Envelope, error) {
			return NewControl("a", ControlSetTabMode, SetTabModeArgs{TabID: 0, Mode: "ask_each", Reason: "injection", Match: "x"})
		}},
		{"bind_prompt", func() (Envelope, error) {
			return NewControl("a", ControlBindPrompt, BindPromptArgs{
				BrowserID: "b", Label: "Work", ProfileDirectory: "Profile 1", ClientName: "c", ClientPath: "/p",
			})
		}},
		{"cancel", func() (Envelope, error) { return NewControl("a", ControlCancel, CancelArgs{ID: "r"}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := tt.build()
			if err != nil {
				t.Fatal(err)
			}
			if e.V != ProtocolVersion {
				t.Errorf("v = %d, want %d", e.V, ProtocolVersion)
			}
			raw := mustEncode(t, e)
			if err := validateRaw(t, root, raw); err != nil {
				t.Errorf("%s: %v", raw, err)
			}
		})
	}
}

func TestConstructorsRejectNonObject(t *testing.T) {
	constructors := []struct {
		name  string
		build func(any) error
	}{
		{"NewRequest", func(v any) error { _, err := NewRequest("a", "act", v); return err }},
		{"NewResponseOK", func(v any) error { _, err := NewResponseOK("a", v); return err }},
		{"NewControl", func(v any) error { _, err := NewControl("a", ControlSetTabMode, v); return err }},
	}
	values := []struct {
		name string
		v    any
	}{
		{"array", []int{1}},
		{"raw array", json.RawMessage(`[1]`)},
		{"string", "x"},
		{"number", 1},
		{"bool", true},
		// Only an untyped nil means no value. A typed nil encodes to null.
		{"typed nil pointer", (*SetTabModeArgs)(nil)},
		{"typed nil map", map[string]any(nil)},
	}
	for _, c := range constructors {
		for _, v := range values {
			t.Run(c.name+"/"+v.name, func(t *testing.T) {
				if c.build(v.v) == nil {
					t.Error("got no error")
				}
			})
		}
	}
}

func TestConstructorsRejectEmptyIdentity(t *testing.T) {
	tests := []struct {
		name  string
		build func() (Envelope, error)
	}{
		{"request no id", func() (Envelope, error) { return NewRequest("", "act", nil) }},
		{"request no tool", func() (Envelope, error) { return NewRequest("a", "", nil) }},
		{"response no id", func() (Envelope, error) { return NewResponseOK("", nil) }},
		{"control no id", func() (Envelope, error) { return NewControl("", ControlPing, nil) }},
		{"control no name", func() (Envelope, error) { return NewControl("a", "", nil) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.build(); err == nil {
				t.Error("got no error")
			}
		})
	}
}

func TestPeekRoute(t *testing.T) {
	for _, c := range fixturesIn(t, "valid") {
		t.Run(c.Rel, func(t *testing.T) {
			raw := readFixture(t, c.Rel)
			got, err := PeekRoute(raw)
			if err != nil {
				t.Fatal(err)
			}
			fields := decodeObject(t, raw)
			client, _ := fields["client"].(string)
			if want := (Route{Type: fields["type"].(string), Client: client}); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}

	got, err := PeekRoute([]byte(`{"v":1,"type":"event","name":"group_lost"}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Route{Type: TypeEvent}); got != want {
		t.Errorf("untagged message: got %+v, want %+v", got, want)
	}

	wantRejects(t, []rejectCase{
		{"null", `null`, ErrBadEnvelope},
		{"empty object", `{}`, ErrBadEnvelope},
		{"array", `[]`, nil},
		{"bad JSON", `{"type":`, nil},
		{"wrong field type", `{"type":1}`, nil},
	}, func(raw []byte) error {
		_, err := PeekRoute(raw)
		return err
	})
}

func TestPeekHello(t *testing.T) {
	hellos := 0
	for _, c := range fixturesIn(t, "valid") {
		if !strings.HasPrefix(c.Rel, "valid/event_hello_") {
			continue
		}
		hellos++
		t.Run(c.Rel, func(t *testing.T) {
			raw := readFixture(t, c.Rel)
			got, ok := PeekHello(raw)
			if !ok {
				t.Fatal("not a hello")
			}
			fields := decodeObject(t, raw)
			lba, _ := fields["lba_version"].(string)
			extension, _ := fields["extension_version"].(string)
			want := HelloVersions{From: fields["from"].(string), Protocol: int(fields["protocol_version"].(float64)),
				LBA: lba, Extension: extension}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
	if hellos == 0 {
		t.Fatal("no hello fixture")
	}

	tests := []struct {
		name, raw string
		want      HelloVersions
		ok        bool
	}{
		{"protocol from v", `{"v":3,"type":"event","name":"hello","from":"host","host_pid":7}`,
			HelloVersions{From: FromHost, Protocol: 3}, true},
		{"protocol_version first", `{"v":3,"type":"event","name":"hello","from":"host","protocol_version":6,"lba_version":"0.6.0"}`,
			HelloVersions{From: FromHost, Protocol: 6, LBA: "0.6.0"}, true},
		{"unknown field and other types", `{"v":6,"type":"event","name":"hello","from":"extension","protocol_version":6,` +
			`"future":{"a":[1]},"host_pid":"7","browser_id":7,"extension_version":"0.6.0"}`,
			HelloVersions{From: FromExtension, Protocol: 6, Extension: "0.6.0"}, true},
		{"malformed versions", `{"v":"6","type":"event","name":"hello","from":7,"protocol_version":"6","lba_version":7,"extension_version":null}`,
			HelloVersions{}, true},
		{"client_gone", string(readFixture(t, "valid/event_client_gone.json")), HelloVersions{}, false},
		{"request", string(readFixture(t, "valid/request_act.json")), HelloVersions{}, false},
		{"type of another JSON type", `{"v":5,"type":1,"name":"hello","from":"host"}`, HelloVersions{}, false},
		{"null", `null`, HelloVersions{}, false},
		{"array", `[]`, HelloVersions{}, false},
		{"bad JSON", `not json`, HelloVersions{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := PeekHello([]byte(tt.raw))
			if got != tt.want || ok != tt.ok {
				t.Errorf("got %+v, %v, want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestSetClientPreservesEveryField(t *testing.T) {
	const host = "4242"
	for _, c := range fixturesIn(t, "valid") {
		t.Run(c.Rel, func(t *testing.T) {
			raw := readFixture(t, c.Rel)
			got := mustSetClient(t, raw, host)
			want := decodeObject(t, raw)
			want["client"] = host
			if !reflect.DeepEqual(decodeAny(t, got), any(want)) {
				t.Errorf("got %s, want %v", got, want)
			}
		})
	}
}

func TestSetClientReplacesDaemonValue(t *testing.T) {
	got := mustSetClient(t, []byte(`{"v":1,"client":"daemon","type":"event","name":"group_lost"}`), "host")
	route, err := PeekRoute(got)
	if err != nil {
		t.Fatal(err)
	}
	if route.Client != "host" {
		t.Errorf("client = %q, want host", route.Client)
	}
}

func TestSetClientDuplicateKey(t *testing.T) {
	got := mustSetClient(t, []byte(`{"client":"a","client":"b","v":1}`), "host")
	if n := bytes.Count(got, []byte(`"client"`)); n != 1 {
		t.Errorf("%s has %d client keys, want 1", got, n)
	}
	sameJSON(t, got, []byte(`{"client":"host","v":1}`))
}

func TestSetClientCaseVariantKey(t *testing.T) {
	for _, key := range []string{"Client", "CLIENT", "cLiEnT"} {
		t.Run(key, func(t *testing.T) {
			raw := fmt.Sprintf(`{"v":1,%q:"spoof","type":"event","name":"group_lost"}`, key)
			got := mustSetClient(t, []byte(raw), "host")
			route, err := PeekRoute(got)
			if err != nil {
				t.Fatal(err)
			}
			if route.Client != "host" {
				t.Errorf("client = %q in %s, want host", route.Client, got)
			}
			var keys []string
			for k := range decodeObject(t, got) {
				if strings.EqualFold(k, "client") {
					keys = append(keys, k)
				}
			}
			if !slices.Equal(keys, []string{"client"}) {
				t.Errorf("client keys %q in %s, want only client", keys, got)
			}
		})
	}
}

// The doc of CheckWriteSize relies on this: a daemon that sets Client measures
// the same size as the host does after SetClient.
func TestClientFieldMatchesSetClientSize(t *testing.T) {
	const pid = "4242"
	e, err := NewRequest("a", "act", map[string]any{"ref": "e1"})
	if err != nil {
		t.Fatal(err)
	}
	tagged := mustSetClient(t, mustEncode(t, e), pid)
	e.Client = pid
	if got, want := len(mustEncode(t, e)), len(tagged); got != want {
		t.Errorf("encoded size %d, tagged size %d", got, want)
	}
}

func TestSetClientRejectsNonObject(t *testing.T) {
	wantRejects(t, []rejectCase{
		{"null", `null`, ErrBadEnvelope},
		{"array", `[]`, nil},
		{"number", `1`, nil},
		{"bad JSON", `{"v":`, nil},
	}, func(raw []byte) error {
		_, err := SetClient(raw, "host")
		return err
	})
}

func TestSetClientKeepsValues(t *testing.T) {
	const text = "<a&b>\u2028"
	raw := []byte(`{"v":1,"type":"response","result":{"text":"` + text + `","big":12345678901234567890}}`)
	got := mustSetClient(t, raw, "host")
	for _, want := range []string{"<a&b>", "12345678901234567890"} {
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	// Go 1.27 encoding/json writes U+2028 as its six-character escape, even
	// inside a RawMessage, so this one is compared by decoded value.
	result, ok := decodeObject(t, got)["result"].(map[string]any)
	if !ok || result["text"] != text {
		t.Errorf("result = %v, want text %q", result, text)
	}
}

func TestEncodeValueKeepsHTMLBytes(t *testing.T) {
	got, err := EncodeValue(map[string]any{"text": "a & b <c> d"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"text":"a & b <c> d"}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestEncodeValueRefusesAChannel(t *testing.T) {
	if _, err := EncodeValue(make(chan int)); err == nil {
		t.Error("got no error for a value that does not encode")
	}
}

// A FailurePage built with no Untrusted still reaches the wire as untrusted, and
// its page strings keep their HTML bytes.
func TestFailurePageAlwaysUntrusted(t *testing.T) {
	e := NewResponseError("a", MustError(CodeCovered, "m", "f", SourceBuiltin))
	e.Page = &FailurePage{Cover: &PageCover{Role: "dialog", Name: "a & <b>"}}
	want := fmt.Sprintf(`{"v":%d,"id":"a","type":"response","ok":false,`+
		`"error":{"code":"covered","message":"m","fix":"f","source":"builtin"},`+
		`"page":{"untrusted":true,"cover":{"role":"dialog","name":"a & <b>"}}}`, ProtocolVersion)
	if got := mustEncode(t, e); string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestPromptAndGrantValid reads the prompt or the grant of each fixture that has
// one. Valid agrees with the schema on each form that Go can see: the decode drops
// an id of a grant, so grant_with_id has no case here.
func TestPromptAndGrantValid(t *testing.T) {
	prompts := map[string]bool{
		"valid/response_prompt_site.json":           true,
		"valid/response_prompt_tab_add.json":        true,
		"valid/response_ok_prompt_download.json":    true,
		"valid/response_prompt_file_upload.json":    true,
		"valid/response_prompt_clipboard_read.json": true,
		"invalid/prompt_site_no_site.json":          false,
		"invalid/prompt_tab_add_with_site.json":     false,
		"invalid/prompt_unknown_kind.json":          false,
		"invalid/prompt_unknown_rule.json":          false,
		"invalid/prompt_unknown_rule_m4.json":       false,
		"invalid/response_error_and_prompt.json":    true, // The prompt is good. The envelope has both keys.
	}
	for rel, want := range prompts {
		p, err := mustDecode(t, readFixture(t, rel)).ResponsePrompt()
		if err != nil || p == nil {
			t.Fatalf("%s: prompt = %v, %v", rel, p, err)
		}
		if got := p.Valid(); got != want {
			t.Errorf("%s: Valid = %v, want %v", rel, got, want)
		}
	}
	for _, rel := range []string{"valid/response_error_grant.json", "valid/response_ok_grant.json"} {
		if g := mustDecode(t, readFixture(t, rel)).Grant; g == nil || !g.Valid() {
			t.Errorf("%s: grant %+v is not valid", rel, g)
		}
	}

	good := Grant{Kind: PromptProtected, Rules: []string{RulePattern, RuleRForm}, Source: SourceUser, Site: "a.com"}
	bad := map[string]func(*Grant){
		"no rules":               func(g *Grant) { g.Rules = nil },
		"a repeat":               func(g *Grant) { g.Rules = []string{RulePattern, RulePattern} },
		"unknown source":         func(g *Grant) { g.Source = "page" },
		"no site":                func(g *Grant) { g.Site = "" },
		"a rule of no milestone": func(g *Grant) { g.Rules = []string{"clipboard_write"} },
	}
	if !good.Valid() || (Prompt{Grant: good}).Valid() || !(Prompt{ID: "p1", Grant: good}).Valid() {
		t.Error("the good grant, or the prompt with and without an id, has the wrong answer")
	}
	for name, change := range bad {
		g := good
		g.Rules = slices.Clone(good.Rules)
		change(&g)
		if g.Valid() {
			t.Errorf("%s: Valid is true", name)
		}
	}
}
