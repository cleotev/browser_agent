package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"syscall"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakeext"
)

// These tests read the audit log that the real lba mcp writes under the test root.
// The extension holds the navigate of a held call, so only the way that lba ends
// can end that call.

// heldNavigate is the call list of a held call: a tab, a navigate that stays open,
// and a pause until file exists. The stop flag of the probe acts at step 3.
func heldNavigate(file string) string {
	return listOf(
		`{"call":"tab_open","save":"tab"}`,
		`{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":"http://a/"},"no_wait":true}`,
		fmt.Sprintf(`{"wait_file":%q}`, file),
	)
}

// holdNavigate is a script whose navigate gets no response.
func holdNavigate() *fakeext.Script {
	return &fakeext.Script{Tools: map[string][]fakeext.Reply{"navigate": {{Hold: true}}}}
}

// auditLine is one decoded line of the log.
type auditLine = map[string]any

// auditCall is the lines of one call. end is nil if the call has no end line.
type auditCall struct{ start, end auditLine }

// auditCalls returns the calls in the log under root, in the order of their start
// lines. It fails on a line that is not JSON or an end line with no start line.
func auditCalls(t *testing.T, root string) []*auditCall {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "state", "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var calls []*auditCall
	for text := range bytes.Lines(raw) {
		var line auditLine
		if err := json.Unmarshal(text, &line); err != nil {
			t.Fatalf("line %q: %v", text, err)
		}
		if line["event"] == "start" {
			calls = append(calls, &auditCall{start: line})
			continue
		}
		i := slices.IndexFunc(calls, func(c *auditCall) bool { return c.start["id"] == line["id"] })
		if i < 0 || calls[i].end != nil {
			t.Fatalf("end line with no open start line: %s", text)
		}
		calls[i].end = line
	}
	return calls
}

// wantEnded fails unless c has an end line with this code and list. nil is null.
func (c *auditCall) wantEnded(t *testing.T, code string, cdp []any) {
	t.Helper()
	if c.end == nil {
		t.Fatalf("%v: no end line", c.start["tool"])
	}
	if c.end["code"] != code {
		t.Errorf("%v: code = %v, want %s", c.start["tool"], c.end["code"], code)
	}
	got, ok := c.end["cdp"]
	if !ok {
		t.Fatalf("%v: no cdp key", c.start["tool"])
	}
	list, _ := got.([]any)
	if (got == nil) != (cdp == nil) || !slices.Equal(list, cdp) {
		t.Errorf("%v: cdp = %v, want %v", c.start["tool"], got, cdp)
	}
}

// wantTools fails unless the calls are these tools in this order.
func wantTools(t *testing.T, calls []*auditCall, tools ...string) {
	t.Helper()
	var got []string
	for _, c := range calls {
		got = append(got, fmt.Sprint(c.start["tool"]))
	}
	if !slices.Equal(got, tools) {
		t.Fatalf("calls = %v, want %v", got, tools)
	}
}

// TestUC21AuditLog proves UC21: each call on the real pipes has a start line and an
// end line, and the end line has the commands that the extension reports.
func TestUC21AuditLog(t *testing.T) {
	root := newRoot(t)
	startExt(t, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"navigate": {{CDP: []string{"Page.navigate"}}}}})
	lines := runProbe(t, root, listOf(
		`{"call":"tab_open","save":"tab"}`,
		`{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":"http://a/"}}`,
		`{"call":"navigate","args":{"tab_id":"x","url":"http://a/"}}`,
	))
	lines.wantOK(t, 1)
	lines.wantOK(t, 2)
	lines.wantCode(t, 3, proto.CodeBadArgs)

	calls := auditCalls(t, root)
	wantTools(t, calls, "tab_open", "navigate", "navigate")
	calls[0].wantEnded(t, "ok", []any{})
	calls[1].wantEnded(t, "ok", []any{"Page.navigate"})
	calls[2].wantEnded(t, string(proto.CodeBadArgs), nil)
	for _, c := range calls {
		if c.start["client"] != "lba-probe" || c.end["client"] != "lba-probe" {
			t.Errorf("clients = %v, %v", c.start["client"], c.end["client"])
		}
		if path, _ := c.start["client_path"].(string); filepath.Base(path) != "probe" {
			t.Errorf("client_path = %q", path)
		}
	}
	if calls[1].end["method"] != "direct" || calls[1].end["url"] != "http://a/" {
		t.Errorf("end = %v", calls[1].end)
	}
}

// auditSecret finds a secret of TestUC21AuditMasksSecrets. A secret holds SECRET and
// the name of its route, so a match tells which route leaked. wantNoSecret of
// internal/daemon is in a test of that package, so this package has its own scan.
var auditSecret = regexp.MustCompile(`SECRET( name|[A-Za-z]*)`)

// TestUC21AuditMasksSecrets sends each kind of secret on the real pipes and reads the
// raw bytes of the log, so an escape or a key cannot hide a value. The extension and
// the blocks still get the raw URLs, so the mask is only on the file.
func TestUC21AuditMasksSecrets(t *testing.T) {
	const (
		openURL = "https://SECRETopenUser:SECRETopenPass@a.test/x?code=SECRETopenQuery#SECRETopenFragment"
		argURL  = "https://SECRETargUser:SECRETargPass@a.test/y?code=SECRETargQuery#SECRETargFragment"
		pageURL = "https://SECRETpageUser:SECRETpagePass@b.test/final?code=SECRETpageQuery#SECRETpageFragment"
	)
	root := newRoot(t)
	ext := startExt(t, root, &fakeext.Script{Tools: map[string][]fakeext.Reply{"navigate": {{
		Patch: json.RawMessage(fmt.Sprintf(`{"page":{"url":%q}}`, pageURL)),
	}}}})
	lines := runProbe(t, root, listOf(
		fmt.Sprintf(`{"call":"tab_open","args":{"url":%q},"save":"tab"}`, openURL),
		fmt.Sprintf(`{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":%q}}`, argURL),
		`{"call":"no_such_tool","args":{"text":"SECRETunknownText","url":"http://a/?x=SECRETunknownURL"}}`,
		`{"call":"page_text","args":{"tab_id":"$tab.tab_id","url":"http://a/?x=SECRETextraURL"}}`,
		rawCall(900, `{"name":"navigate","arguments":{"tab_id":12,"url":"http://a/?x=SECRETrepeatOne","url":"http://b/?x=SECRETrepeatTwo"}}`),
		rawCall(901, `{"name":"tab_list","arguments":"SECRETstring"}`),
		`{"call":"navigate","args":{"tab_id":"SECRETtabID","url":"http://a/"}}`,
		rawCall(902, `{"name":"SECRET name","arguments":{}}`),
	))

	for n, want := range map[int]string{1: openURL, 2: pageURL} {
		if page, _ := lines.wantOK(t, n)["page"].(map[string]any); page["url"] != want {
			t.Errorf("step %d: page = %v, want the url %s", n, page, want)
		}
	}
	for n := 3; n <= 8; n++ {
		lines.wantCode(t, n, proto.CodeBadArgs)
	}
	if want := `field "url" appears more than once`; lines.block(t, 5)["message"] != want {
		t.Errorf("repeated key: block = %v, want the message %s", lines.block(t, 5), want)
	}
	req := waitRecord(t, ext, func(e proto.Envelope) bool { return e.Tool == "navigate" })
	if !bytes.Contains(req.Args, []byte(argURL)) {
		t.Errorf("the extension got %s, want the url %s", req.Args, argURL)
	}

	raw, err := os.ReadFile(filepath.Join(root, "state", "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if found := auditSecret.FindAll(raw, -1); found != nil {
		t.Errorf("the log holds %q:\n%s", found, raw)
	}

	// Each route must reach the log, or the scan proves nothing.
	calls := auditCalls(t, root)
	wantTools(t, calls, "tab_open", "navigate", "no_such_tool", "page_text", "navigate", "tab_list", "navigate", "***")
	const maskedPage = "https://***@b.test/final?code=***#***"
	if calls[1].end["url"] != maskedPage {
		t.Errorf("end url = %v, want %s", calls[1].end["url"], maskedPage)
	}
	for _, n := range []int{4, 5} {
		if c := calls[n]; c.start["args"] != "***" || c.start["url"] != "" {
			t.Errorf("%v: args = %v, url = %v, want *** and empty", c.start["tool"], c.start["args"], c.start["url"])
		}
	}
}

// TestAuditKillLeavesStart ends lba with SIGKILL with a call open. The request at
// the extension proves that the start line is in the file, because recordCall
// writes it before the call goes on. So the test needs no wait for the line.
func TestAuditKillLeavesStart(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, holdNavigate())
	file := filepath.Join(root, "resume")
	p := startProbe(t, root, heldNavigate(file), "--kill-after", "3")
	waitRecord(t, ext, func(e proto.Envelope) bool { return e.Tool == "navigate" })
	resume(t, file)
	if _, end := p.finish(); end.Signal != "killed" {
		t.Errorf("end = %+v, want killed", end)
	}
	calls := auditCalls(t, root)
	wantTools(t, calls, "tab_open", "navigate")
	calls[0].wantEnded(t, "ok", []any{})
	if calls[1].end != nil {
		t.Errorf("end line after a kill: %v", calls[1].end)
	}
}

// TestAuditSIGTERMWritesEnd ends lba with a signal with a call open. Exit ends the
// wait of the call, and the handler writes its end line before lba exits.
func TestAuditSIGTERMWritesEnd(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, holdNavigate())
	p := startProbe(t, root, heldNavigate(filepath.Join(root, "never")))
	req := waitRecord(t, ext, func(e proto.Envelope) bool { return e.Tool == "navigate" })
	pid, err := strconv.Atoi(req.Client)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	wantHeldCallEnded(t, p, root)
}

// TestAuditStdinCloseWritesEnd ends lba the normal way with a call open. The SDK
// cancels the handler at the end of stdin, and the handler writes its end line.
func TestAuditStdinCloseWritesEnd(t *testing.T) {
	root := newRoot(t)
	ext := startExt(t, root, holdNavigate())
	file := filepath.Join(root, "resume")
	p := startProbe(t, root, heldNavigate(file), "--close-stdin-after", "3")
	waitRecord(t, ext, func(e proto.Envelope) bool { return e.Tool == "navigate" })
	resume(t, file)
	wantHeldCallEnded(t, p, root)
}

// wantHeldCallEnded checks that lba exits cleanly with its call open, and that the
// call has an end line with no list. wantCleanEnd does not fit, because the call
// has no reply.
func wantHeldCallEnded(t *testing.T, p *probeRun, root string) {
	t.Helper()
	if _, end := p.finish(); end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end = %+v, stderr %q", end, p.stderr.String())
	}
	if p.stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", p.stderr.String())
	}
	calls := auditCalls(t, root)
	wantTools(t, calls, "tab_open", "navigate")
	calls[1].wantEnded(t, string(proto.CodeTimeout), nil)
}
