package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

// These tests use files under t.TempDir, so they do not touch the real state
// folder.

const (
	roleEnv    = "LBA_AUDIT_TEST_ROLE"
	roleWriter = "writer"

	testStamp = 1762300000.123
	hugeSize  = 1 << 20

	perProcess   = 5000
	perGoroutine = 500
	goroutines   = 8
	padSize      = 3770 // Gives a line near 3.9 KB.
	nearLimit    = 3800 // The smallest line a writer makes.
	writerLimit  = 2 * time.Minute
)

// TestMain runs a writer in place of the tests when roleEnv is set.
func TestMain(m *testing.M) {
	if os.Getenv(roleEnv) == roleWriter {
		if err := runWriter(os.Args[1], os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runWriter is the work of one child process. It reports ready on stdout, and
// starts at the end of stdin, so two children start together.
func runWriter(path, name string) error {
	log, err := Open(path)
	if err != nil {
		return err
	}
	if _, err := os.Stdout.WriteString("r"); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return err
	}
	return writeLines(log, name, perProcess)
}

// writerArgs is the args object of a line from a writer.
type writerArgs struct {
	Writer string `json:"writer"`
	Seq    int    `json:"seq"`
	Pad    string `json:"pad"`
}

// writeLines writes count lines near the limit, in sequence.
func writeLines(log *Log, name string, count int) error {
	pad := strings.Repeat("x", padSize)
	for seq := range count {
		args, err := proto.EncodeValue(writerArgs{Writer: name, Seq: seq, Pad: pad})
		if err != nil {
			return err
		}
		line := Start{Head: Head{Event: EventStart, ID: name, Tool: "navigate"}, Args: args}
		if err := log.Write(line); err != nil {
			return err
		}
	}
	return nil
}

// checkWriters checks each line of data and each sequence, and returns the count
// of places where one writer follows another.
func checkWriters(t *testing.T, data []byte, names []string, perWriter int) int {
	t.Helper()
	if !bytes.HasSuffix(data, []byte("\n")) {
		t.Fatal("file does not end in a newline")
	}
	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	if want := len(names) * perWriter; len(lines) != want {
		t.Fatalf("got %d lines, want %d", len(lines), want)
	}
	next := make(map[string]int, len(names))
	for _, name := range names {
		next[name] = 0
	}
	pad := strings.Repeat("x", padSize)
	switches, last := 0, ""
	for i, line := range lines {
		if len(line)+1 >= limit || len(line) < nearLimit {
			t.Fatalf("line %d has %d bytes", i, len(line))
		}
		var got Start
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatalf("line %d: %v: %.200q", i, err, line)
		}
		var args writerArgs
		if err := json.Unmarshal(got.Args, &args); err != nil {
			t.Fatalf("line %d args: %v", i, err)
		}
		want, known := next[args.Writer]
		if !known || got.Truncated || args.Pad != pad || args.Seq != want {
			t.Fatalf("line %d: writer %q seq %d, want seq %d, truncated %v",
				i, args.Writer, args.Seq, want, got.Truncated)
		}
		next[args.Writer]++
		if last != "" && args.Writer != last {
			switches++
		}
		last = args.Writer
	}
	return switches
}

func testHead(event string) Head {
	return Head{
		Event:      event,
		TS:         testStamp,
		ID:         "ID1",
		Client:     "hermes",
		ClientPath: "/usr/local/bin/hermes",
		Tool:       "navigate",
		URL:        "http://a/",
	}
}

// encoded returns the line after the checks that hold for every line.
func encoded(t *testing.T, line Line) (string, map[string]json.RawMessage) {
	t.Helper()
	out, err := encode(line)
	if err != nil {
		t.Fatal(err)
	}
	if len(out)+1 >= limit {
		t.Fatalf("line has %d bytes with its newline", len(out)+1)
	}
	if bytes.IndexByte(out, '\n') >= 0 {
		t.Fatalf("more than one physical line: %.200q", out)
	}
	if !utf8.Valid(out) {
		t.Fatalf("not UTF-8: %.200q", out)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(out, &keys); err != nil {
		t.Fatalf("%v: %.200q", err, out)
	}
	return string(out), keys
}

func wantTruncated(t *testing.T, keys map[string]json.RawMessage) {
	t.Helper()
	if got := string(keys["truncated"]); got != "true" {
		t.Fatalf("truncated = %q, want true", got)
	}
}

// argsText returns the args of a cut line as a string.
func argsText(t *testing.T, keys map[string]json.RawMessage) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(keys["args"], &s); err != nil {
		t.Fatalf("args are not a string: %v: %.200q", err, keys["args"])
	}
	return s
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func wantMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("mode = %o, want %o", got, want)
	}
}

func TestStartLineKeys(t *testing.T) {
	line := Start{Head: testHead(EventStart), Args: json.RawMessage(`{"url":"http://a/"}`)}
	got, _ := encoded(t, line)
	want := `{"event":"start","ts":1762300000.123,"id":"ID1","client":"hermes",` +
		`"client_path":"/usr/local/bin/hermes","tool":"navigate","url":"http://a/",` +
		`"args":{"url":"http://a/"}}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestEndLineKeys(t *testing.T) {
	line := End{Head: testHead(EventEnd), MS: 12, Code: CodeOK, Method: "direct", CDP: []string{"Page.navigate"}}
	got, _ := encoded(t, line)
	want := `{"event":"end","ts":1762300000.123,"id":"ID1","client":"hermes",` +
		`"client_path":"/usr/local/bin/hermes","tool":"navigate","url":"http://a/",` +
		`"ms":12,"code":"ok","method":"direct","masked":false,"cdp":["Page.navigate"]}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// TestEndPolicyKeys: the eight policy keys come after cdp. A count that is set goes
// out also when it is 0, and a line with none set has none of the eight.
func TestEndPolicyKeys(t *testing.T) {
	line := End{Head: testHead(EventEnd), Code: string(proto.CodeNoBrowser),
		Summary: &policy.Summary{User: policy.StatusOK, Organization: policy.StatusNone, UserRules: 6, UserSkipped: 1, UserTools: 2}}
	got, _ := encoded(t, line)
	const want = `"cdp":null,"user_policy":"ok","organization_policy":"none","user_policy_rules":6,` +
		`"user_policy_skipped":1,"organization_policy_rules":0,"organization_policy_skipped":0,` +
		`"user_policy_tools":2,"organization_policy_tools":0}`
	if !strings.HasSuffix(got, want) {
		t.Fatalf("got %s\nwant the end %s", got, want)
	}
	got, _ = encoded(t, End{Head: testHead(EventEnd), Code: CodeOK})
	if strings.Contains(got, "policy") {
		t.Fatalf("a line with no policy value has a policy key: %s", got)
	}
}

// TestEndPromptKeys: the five prompt keys come after cdp and before the policy
// keys, in the order of spec 17.4 (Audit), and a line with no value has none.
func TestEndPromptKeys(t *testing.T) {
	line := End{Head: testHead(EventEnd), Code: CodeOK, CDP: []string{},
		Rules: []string{proto.RuleSite, proto.RulePattern}, Source: string(proto.SourceUser), Answer: "once",
		Joined: true, Site: "127.0.0.1:49555", Summary: &policy.Summary{}}
	got, _ := encoded(t, line)
	const want = `"cdp":[],"rules":["site","pattern"],"source":"user","answer":"once","joined":true,` +
		`"site":"127.0.0.1:49555","user_policy":`
	if !strings.Contains(got, want) {
		t.Fatalf("got %s\nwant the part %s", got, want)
	}
	_, keys := encoded(t, End{Head: testHead(EventEnd), Code: CodeOK, Rules: []string{}})
	for _, key := range []string{"rules", "source", "answer", "joined", "site"} {
		if _, ok := keys[key]; ok {
			t.Errorf("a line with no prompt has the key %s", key)
		}
	}
}

func TestEndCDPNullStaysNull(t *testing.T) {
	_, keys := encoded(t, End{Head: testHead(EventEnd), Code: string(proto.CodeNoBrowser)})
	if got := string(keys["cdp"]); got != "null" {
		t.Fatalf("cdp = %q, want null", got)
	}
}

func TestEndCDPEmptyStaysEmpty(t *testing.T) {
	_, keys := encoded(t, End{Head: testHead(EventEnd), Code: CodeOK, CDP: []string{}})
	if got := string(keys["cdp"]); got != "[]" {
		t.Fatalf("cdp = %q, want []", got)
	}
}

func TestNoTruncatedKeyWhenShort(t *testing.T) {
	for _, line := range []Line{
		Start{Head: testHead(EventStart), Args: json.RawMessage(`{}`)},
		End{Head: testHead(EventEnd), Code: CodeOK},
	} {
		if _, keys := encoded(t, line); keys["truncated"] != nil {
			t.Fatalf("%T has a truncated key", line)
		}
	}
}

func TestAmpersandAndAngleStayReadable(t *testing.T) {
	head := testHead(EventStart)
	head.URL = "http://a/?x=1&y=<2>"
	got, _ := encoded(t, Start{Head: head, Args: json.RawMessage(`{"q":"a&b<c>"}`)})
	for _, want := range []string{`"url":"http://a/?x=1&y=<2>"`, `"args":{"q":"a&b<c>"}`} {
		if !strings.Contains(got, want) {
			t.Fatalf("%s has no %s", got, want)
		}
	}
}

func TestStampThreeDecimals(t *testing.T) {
	stamp := Stamp(time.Unix(1762300000, 123_456_789))
	if stamp != testStamp {
		t.Fatalf("Stamp = %v, want %v", stamp, testStamp)
	}
	out, err := proto.EncodeValue(stamp)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "1762300000.123" {
		t.Fatalf("encoded stamp = %s", out)
	}
}

// fitted returns a line whose JSON has size bytes, with the room filled by build.
func fitted(t *testing.T, size int, build func(fill string) Line) Line {
	t.Helper()
	out, err := encode(build(""))
	if err != nil {
		t.Fatal(err)
	}
	line := build(strings.Repeat("a", size-len(out)))
	out, err = proto.EncodeValue(line.settle())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != size {
		t.Fatalf("built %d bytes, want %d", len(out), size)
	}
	return line
}

var boundaryLines = []struct {
	name  string
	build func(fill string) Line
}{
	{"start url", func(fill string) Line {
		head := testHead(EventStart)
		head.URL = fill
		return Start{Head: head, Args: json.RawMessage(`{}`)}
	}},
	{"start args", func(fill string) Line {
		return Start{Head: testHead(EventStart), Args: json.RawMessage(`{"a":"` + fill + `"}`)}
	}},
	{"end method", func(fill string) Line {
		return End{Head: testHead(EventEnd), Code: CodeOK, Method: fill}
	}},
	{"end cdp", func(fill string) Line {
		return End{Head: testHead(EventEnd), Code: CodeOK, CDP: []string{fill}}
	}},
}

func TestLineAtLimitPasses(t *testing.T) {
	for _, tc := range boundaryLines {
		t.Run(tc.name, func(t *testing.T) {
			line := fitted(t, limit-2, tc.build)
			whole, err := proto.EncodeValue(line.settle())
			if err != nil {
				t.Fatal(err)
			}
			got, keys := encoded(t, line)
			if got != string(whole) {
				t.Fatalf("line changed: %.200q", got)
			}
			if len(got)+1 != limit-1 {
				t.Fatalf("line has %d bytes with its newline, want %d", len(got)+1, limit-1)
			}
			if keys["truncated"] != nil {
				t.Fatal("line has a truncated key")
			}
		})
	}
}

func TestLineOverLimitCut(t *testing.T) {
	for _, tc := range boundaryLines {
		t.Run(tc.name, func(t *testing.T) {
			_, keys := encoded(t, fitted(t, limit-1, tc.build))
			wantTruncated(t, keys)
		})
	}
}

func TestLongArgsCutIsStringPrefix(t *testing.T) {
	args := `{"url":"http://a/` + strings.Repeat("a", 10_000) + `"}`
	_, keys := encoded(t, Start{Head: testHead(EventStart), Args: json.RawMessage(args)})
	wantTruncated(t, keys)
	got := argsText(t, keys)
	if !strings.HasPrefix(args, got) {
		t.Fatalf("args are not a prefix: %.100q", got)
	}
	if len(got) != limit/2 {
		t.Fatalf("args keep %d bytes, want %d", len(got), limit/2)
	}
}

// TestCutMultibyte puts the cut point on each byte of a rune in turn.
func TestCutMultibyte(t *testing.T) {
	for pad := range len("€") {
		args := `{"q":"` + strings.Repeat("a", pad) + strings.Repeat("€", 3000) + `"}`
		_, keys := encoded(t, Start{Head: testHead(EventStart), Args: json.RawMessage(args)})
		wantTruncated(t, keys)
		got := argsText(t, keys)
		if !strings.HasPrefix(args, got) || len(got) == 0 {
			t.Fatalf("pad %d: args are not a prefix: %.100q", pad, got)
		}
	}
}

func TestCutEscapeHeavy(t *testing.T) {
	text := strings.Repeat("\x00\x1f\"\\\n", 2000)
	head := testHead(EventStart)
	head.ClientPath = text
	value, err := proto.EncodeValue(text)
	if err != nil {
		t.Fatal(err)
	}
	args := append([]byte(`{"q":`), append(value, '}')...)
	_, keys := encoded(t, Start{Head: head, Args: args})
	wantTruncated(t, keys)
	var path string
	if err := json.Unmarshal(keys["client_path"], &path); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, path) || !strings.HasPrefix(string(args), argsText(t, keys)) {
		t.Fatal("a cut value is not a prefix")
	}
}

func TestCutHugeFields(t *testing.T) {
	huge := strings.Repeat("a", hugeSize)
	escapes := strings.Repeat("\x01\"\\\n", hugeSize/4)
	notText := strings.Repeat("\xff", hugeSize)
	head := func(change func(*Head)) Head {
		h := testHead(EventEnd)
		change(&h)
		return h
	}
	hugeURL := head(func(h *Head) { h.URL = huge })
	all := head(func(h *Head) {
		h.Event, h.ID, h.Client, h.ClientPath, h.Tool, h.URL = escapes, huge, notText, escapes, huge, escapes
	})
	ofEntry := func(entry string) []string {
		list := make([]string, 100_000)
		for i := range list {
			list[i] = entry
		}
		return list
	}

	cases := []struct {
		name string
		line Line
	}{
		{"url", End{Head: hugeURL, Code: CodeOK}},
		{"url with empty list", End{Head: hugeURL, Code: CodeOK, CDP: []string{}}},
		{"url with a short list", End{Head: hugeURL, Code: CodeOK, CDP: []string{"Page.navigate"}}},
		{"url of a start line", Start{Head: hugeURL, Args: json.RawMessage(`{}`)}},
		{"url and nil args", Start{Head: hugeURL}},
		{"tool", End{Head: head(func(h *Head) { h.Tool = huge })}},
		{"event", End{Head: head(func(h *Head) { h.Event = huge })}},
		{"id", End{Head: head(func(h *Head) { h.ID = huge })}},
		{"code", End{Head: testHead(EventEnd), Code: huge}},
		{"client path escapes", End{Head: head(func(h *Head) { h.ClientPath = escapes })}},
		{"client not UTF-8", End{Head: head(func(h *Head) { h.Client = notText })}},
		{"method", End{Head: testHead(EventEnd), Method: huge}},
		{"one huge entry", End{Head: testHead(EventEnd), CDP: []string{huge}}},
		{"100,000 short entries", End{Head: testHead(EventEnd), CDP: ofEntry("Page.navigate")}},
		{"100,000 empty entries", End{Head: testHead(EventEnd), CDP: ofEntry("")}},
		{"100,000 escaped entries", End{Head: testHead(EventEnd), CDP: ofEntry("\x01")}},
		{"prompt texts", End{Head: testHead(EventEnd), Source: huge, Answer: escapes, Site: notText}},
		{"100,000 rules", End{Head: testHead(EventEnd), Rules: ofEntry("site")}},
		{"all of an end line", End{Head: all, Code: escapes, Method: notText, CDP: []string{escapes, huge, notText}}},
		{"all of an end line, nil list", End{Head: all, Code: huge, Method: escapes}},
		{"all of a start line", Start{Head: all, Args: json.RawMessage(escapes)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, keys := encoded(t, tc.line)
			wantTruncated(t, keys)
			end, ok := tc.line.(End)
			if !ok {
				return
			}
			cdp := string(keys["cdp"])
			if end.CDP == nil && cdp != "null" {
				t.Fatalf("nil list came out as %.50q", cdp)
			}
			if end.CDP != nil && !strings.HasPrefix(cdp, "[") {
				t.Fatalf("list came out as %.50q", cdp)
			}
		})
	}
}

// TestCutKeepsShortKeys shows that the cut of ID and code does not cost a real
// value, even when every other text takes the most room that an escape can.
func TestCutKeepsShortKeys(t *testing.T) {
	const id, code = "01234567890123456789012345", string(proto.CodeProtectedActionDeclined)
	text := strings.Repeat("\x01", hugeSize)
	head := Head{Event: EventEnd, ID: id, Client: text, ClientPath: text, Tool: text, URL: text}
	_, keys := encoded(t, End{Head: head, Code: code, Method: text, CDP: []string{text, text}})
	wantTruncated(t, keys)
	for key, want := range map[string]string{"id": id, "code": code, "event": EventEnd} {
		var got string
		if err := json.Unmarshal(keys[key], &got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestCutAtZeroEndsAnyLine(t *testing.T) {
	huge := strings.Repeat("a", hugeSize)
	head := Head{Event: huge, ID: huge, Client: huge, ClientPath: huge, Tool: huge, URL: huge}
	end := End{Head: head, Code: huge, Method: huge, CDP: []string{huge}}
	got, err := proto.EncodeValue(end.cut(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got)+1 >= limit/2 {
		t.Fatalf("line at n=0 has %d bytes", len(got))
	}
	if !strings.Contains(string(got), `"cdp":[]`) {
		t.Fatalf("list stayed: %s", got)
	}
}

func TestCutText(t *testing.T) {
	cases := []struct {
		name, in string
		n        int
		want     string
	}{
		{"fits", "abc", 3, "abc"},
		{"plain", "abcd", 3, "abc"},
		{"zero", "abc", 0, ""},
		{"on a rune", "a€b", 4, "a€"},
		{"inside a rune", "a€b", 3, "a"},
		{"inside the first rune", "€b", 2, ""},
		{"inside a four-byte rune", "a😀b", 4, "a"},
		{"not text, short limit", "\x80\x80\x80\x80\x80\x80", 2, "\x80\x80"},
		{"not text, long limit", strings.Repeat("\x80", 9), 8, strings.Repeat("\x80", 8)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CutText(tc.in, tc.n); got != tc.want {
				t.Fatalf("CutText(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
			}
		})
	}
}

func TestArgsForms(t *testing.T) {
	deep := func(levels int) json.RawMessage {
		return json.RawMessage(strings.Repeat("[", levels) + strings.Repeat("]", levels))
	}
	cases := []struct {
		name string
		args json.RawMessage
		want string // The args value of the line. Empty means a cut line.
	}{
		{"object", json.RawMessage(`{"a":1}`), `{"a":1}`},
		{"array", json.RawMessage(`[1,2]`), `[1,2]`},
		{"string", json.RawMessage(`"x"`), `"x"`},
		{"number", json.RawMessage(`1.50`), `1.50`},
		{"true", json.RawMessage(`true`), `true`},
		{"null", json.RawMessage(`null`), `null`},
		{"nil", nil, `null`},
		{"empty", json.RawMessage{}, `null`},
		{"not JSON", json.RawMessage(`{nope`), `"{nope"`},
		{"trailing bytes", json.RawMessage(`{} x`), `"{} x"`},
		{"only spaces", json.RawMessage("  \n"), `"  \n"`},
		{"raw newline in a string", json.RawMessage("\"a\nb\""), `"\"a\nb\""`},
		{"repeated key", json.RawMessage(`{"a":1,"a":2}`), `{"a":1,"a":2}`},
		{"repeated key, not UTF-8", json.RawMessage("{\"a\":\"\xff\",\"a\":2}"), "\"{\\\"a\\\":\\\"�\\\",\\\"a\\\":2}\""},
		{"lone surrogate escape", json.RawMessage(`"\ud800"`), `"\ud800"`},
		{"newline whitespace", json.RawMessage("{\n  \"a\": 1\n}\n"), `{"a":1}`},
		{"line separator", json.RawMessage("\"a\u2028b\""), `"a\u2028b"`},
		{"nesting at 9,999", deep(9_999), ""},
		{"nesting at 10,000", deep(10_000), ""},
		{"nesting past 10,000", deep(10_001), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "audit.jsonl")
			log, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			if err := log.Write(Start{Head: testHead(EventStart), Args: tc.args}); err != nil {
				t.Fatal(err)
			}
			lines := readLines(t, path)
			if len(lines) != 1 {
				t.Fatalf("got %d physical lines, want 1", len(lines))
			}
			var keys map[string]json.RawMessage
			if err := json.Unmarshal([]byte(lines[0]), &keys); err != nil {
				t.Fatalf("%v: %.200q", err, lines[0])
			}
			if !utf8.ValidString(lines[0]) {
				t.Fatalf("not UTF-8: %.200q", lines[0])
			}
			if tc.want == "" {
				wantTruncated(t, keys)
				// Bytes that are not JSON are cut in their settled form.
				settled := Start{Args: tc.args}.settle().(Start).Args
				if !strings.HasPrefix(string(settled), argsText(t, keys)) {
					t.Fatal("args are not a prefix")
				}
				return
			}
			if got := string(keys["args"]); got != tc.want {
				t.Fatalf("args = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestEncodeFailureEnds covers a value that no cut can fix. The line is dropped
// with the error, so a caller can warn.
func TestEncodeFailureEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	head := testHead(EventEnd)
	head.TS = math.Inf(1)
	if err := log.Write(End{Head: head}); err == nil {
		t.Fatal("no error for an infinite stamp")
	}
	if data, err := os.ReadFile(path); err != nil || len(data) != 0 {
		t.Fatalf("file holds %q, error %v", data, err)
	}
}

func TestOpenMode0600(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	wantMode(t, path, 0o600)
}

func TestOpenFixesWiderMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	wantMode(t, path, 0o600)
}

func TestOpenAppendsNotTruncates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	for _, event := range []string{EventStart, EventEnd} {
		log, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := log.Write(End{Head: testHead(event), Code: CodeOK}); err != nil {
			t.Fatal(err)
		}
		if err := log.Close(); err != nil {
			t.Fatal(err)
		}
	}
	lines := readLines(t, path)
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2", len(lines))
	}
	if !strings.HasPrefix(lines[0], `{"event":"start"`) || !strings.HasPrefix(lines[1], `{"event":"end"`) {
		t.Fatalf("lines out of order: %q", lines)
	}
}

// sparseFile makes a file of size bytes with mode 0600. Truncate gives a sparse
// file, so a test of the cap writes no 50 MiB.
func sparseFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
}

// wantSize fails the test unless the file at path has size bytes.
func wantSize(t *testing.T, path string, size int64) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != size {
		t.Fatalf("%s has %d bytes, want %d", filepath.Base(path), info.Size(), size)
	}
}

// wantGone fails the test unless no file is at path.
func wantGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s: got %v, want no file", filepath.Base(path), err)
	}
}

// TestRotate shows the cap of the audit log (spec 17.6, Audit cap).
func TestRotate(t *testing.T) {
	// capPaths returns the two paths of the cap in a new folder.
	capPaths := func(t *testing.T) (path, old string) {
		dir := t.TempDir()
		return filepath.Join(dir, "audit.jsonl"), filepath.Join(dir, "audit.jsonl.1")
	}
	t.Run("the boundary", func(t *testing.T) {
		path, old := capPaths(t)
		sparseFile(t, path, MaxBytes)
		if MaxBytes != 52_428_800 {
			t.Fatalf("MaxBytes = %d, want 52428800", MaxBytes)
		}
		if Over(path, MaxBytes) {
			t.Fatal("Over is true at the cap")
		}
		if done, err := Rotate(path, old, MaxBytes); done || err != nil {
			t.Fatalf("Rotate at the cap = %v, %v, want false and no error", done, err)
		}
		wantSize(t, path, MaxBytes)
		wantGone(t, old)

		if err := os.Truncate(path, MaxBytes+1); err != nil {
			t.Fatal(err)
		}
		if !Over(path, MaxBytes) {
			t.Fatal("Over is false one byte over the cap")
		}
		if done, err := Rotate(path, old, MaxBytes); !done || err != nil {
			t.Fatalf("Rotate over the cap = %v, %v, want true and no error", done, err)
		}
		wantGone(t, path)
		wantSize(t, old, MaxBytes+1)
		wantMode(t, old, 0o600)
	})
	t.Run("no file", func(t *testing.T) {
		path, old := capPaths(t)
		if Over(path, MaxBytes) {
			t.Fatal("Over is true with no file")
		}
		if done, err := Rotate(path, old, MaxBytes); done || err != nil {
			t.Fatalf("Rotate = %v, %v, want false and no error", done, err)
		}
		wantGone(t, old)
	})
	t.Run("replaces the old file", func(t *testing.T) {
		path, old := capPaths(t)
		sparseFile(t, old, 7)
		sparseFile(t, path, MaxBytes+1)
		if done, err := Rotate(path, old, MaxBytes); !done || err != nil {
			t.Fatalf("Rotate = %v, %v, want true and no error", done, err)
		}
		entries, err := os.ReadDir(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "audit.jsonl.1" {
			t.Fatalf("the folder holds %v, want only audit.jsonl.1", entries)
		}
		wantSize(t, old, MaxBytes+1)
	})
	t.Run("narrows a wider mode", func(t *testing.T) {
		path, old := capPaths(t)
		sparseFile(t, path, MaxBytes+1)
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if done, err := Rotate(path, old, MaxBytes); !done || err != nil {
			t.Fatalf("Rotate = %v, %v, want true and no error", done, err)
		}
		wantMode(t, old, 0o600)
	})
	t.Run("an open log follows the file", func(t *testing.T) {
		path, old := capPaths(t)
		log, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer log.Close()
		if err := log.Write(Start{Head: testHead(EventStart)}); err != nil {
			t.Fatal(err)
		}
		if done, err := Rotate(path, old, 0); !done || err != nil {
			t.Fatalf("Rotate = %v, %v, want true and no error", done, err)
		}
		if err := log.Write(End{Head: testHead(EventEnd), Code: CodeOK}); err != nil {
			t.Fatal(err)
		}
		wantGone(t, path)
		lines := readLines(t, old)
		if len(lines) != 2 {
			t.Fatalf("got %d lines in the old file, want 2: %q", len(lines), lines)
		}
		for i, event := range []string{EventStart, EventEnd} {
			var head Head
			if err := json.Unmarshal([]byte(lines[i]), &head); err != nil {
				t.Fatalf("line %d is not whole: %v: %q", i, err, lines[i])
			}
			if head.Event != event {
				t.Fatalf("line %d has the event %q, want %q", i, head.Event, event)
			}
		}
	})
	t.Run("a failed rename", func(t *testing.T) {
		path, _ := capPaths(t)
		sparseFile(t, path, MaxBytes+1)
		old := filepath.Join(filepath.Dir(path), "gone", "audit.jsonl.1")
		done, err := Rotate(path, old, MaxBytes)
		if done || !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("Rotate = %v, %v, want false and not-exist", done, err)
		}
		wantSize(t, path, MaxBytes+1)
	})
}

func TestOpenMissingFolderFails(t *testing.T) {
	_, err := Open(filepath.Join(t.TempDir(), "gone", "audit.jsonl"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want not-exist", err)
	}
}

func TestWriteNilLog(t *testing.T) {
	var log *Log
	if err := log.Write(Start{Head: testHead(EventStart)}); err != nil {
		t.Fatal(err)
	}
}

func TestWriteAfterCloseFails(t *testing.T) {
	log, err := Open(filepath.Join(t.TempDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	err = log.Write(Start{Head: testHead(EventStart)})
	if !errors.Is(err, os.ErrClosed) {
		t.Fatalf("got %v, want closed", err)
	}
}

func TestGoroutinesNoMixedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	names := make([]string, goroutines)
	errs := make([]error, goroutines)
	var wg sync.WaitGroup
	for i := range goroutines {
		names[i] = fmt.Sprintf("g%d", i)
		wg.Go(func() { errs[i] = writeLines(log, names[i], perGoroutine) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	checkWriters(t, data, names, perGoroutine)
}

// TestTwoProcessesNoMixedLine is the only evidence for whole lines across
// processes on this OS, because no Apple document states it.
func TestTwoProcessesNoMixedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	ctx, cancel := context.WithTimeout(t.Context(), writerLimit)
	defer cancel()

	names := []string{"a", "b"}
	cmds := make([]*exec.Cmd, len(names))
	gates := make([]io.Closer, len(names))
	stderrs := make([]bytes.Buffer, len(names))
	for i, name := range names {
		cmd := exec.CommandContext(ctx, os.Args[0], path, name)
		cmd.Env = append(os.Environ(), roleEnv+"="+roleWriter)
		cmd.Stderr = &stderrs[i]
		gate, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		ready, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(ready, make([]byte, 1)); err != nil {
			t.Fatalf("writer %s not ready: %v: %s", name, err, stderrs[i].String())
		}
		cmds[i], gates[i] = cmd, gate
	}
	for _, gate := range gates {
		gate.Close()
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("writer %s: %v: %s", names[i], err, stderrs[i].String())
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	switches := checkWriters(t, data, names, perProcess)
	t.Logf("%d writer switches in %d lines", switches, perProcess*len(names))
	if switches == 0 {
		t.Fatal("the writers did not alternate, so the test proved nothing")
	}
}
