//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakechrome"
)

// recordCall writes the end line before the SDK sends the reply, so a test that
// has the reply needs no wait for the line.

var (
	startKeys = []string{"args", "client", "client_path", "event", "id", "tool", "ts", "url"}
	endKeys   = []string{"cdp", "client", "client_path", "code", "event", "id", "masked", "method", "ms", "tool", "ts", "url"}
)

// auditPath returns the log of the current root.
func auditPath(t *testing.T) string {
	t.Helper()
	path, err := paths.AuditPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// wantPair fails unless the log is one start line and then one end line with one
// id. It returns the two lines.
func wantPair(t *testing.T, tool string) (start, end map[string]any) {
	t.Helper()
	if lines := readAudit(t, auditPath(t)); len(lines) != 2 {
		t.Fatalf("lines = %v, want 2", lines)
	}
	return wantLastPair(t, tool)
}

// wantLastPair fails unless the last two lines of the log are a start line and then
// an end line of tool with one id. It returns the two lines.
func wantLastPair(t *testing.T, tool string) (start, end map[string]any) {
	t.Helper()
	lines := readAudit(t, auditPath(t))
	if len(lines) < 2 {
		t.Fatalf("lines = %v, want 2 or more", lines)
	}
	start, end = lines[len(lines)-2], lines[len(lines)-1]
	if start["event"] != audit.EventStart || end["event"] != audit.EventEnd {
		t.Errorf("events = %v, %v", start["event"], end["event"])
	}
	if id, _ := start["id"].(string); id == "" || end["id"] != id {
		t.Errorf("ids = %v, %v", start["id"], end["id"])
	}
	if start["tool"] != tool || end["tool"] != tool {
		t.Errorf("tools = %v, %v, want %s", start["tool"], end["tool"], tool)
	}
	return start, end
}

// wantEnd fails unless end has this code and list, where nil means null.
func wantEnd(t *testing.T, end map[string]any, code proto.ErrorCode, cdp []string) {
	t.Helper()
	if end["code"] != string(code) {
		t.Errorf("code = %v, want %s", end["code"], code)
	}
	got, ok := end["cdp"]
	if !ok {
		t.Fatalf("no cdp key in %v", end)
	}
	if cdp == nil {
		if got != nil {
			t.Errorf("cdp = %v, want null", got)
		}
		return
	}
	list, ok := got.([]any)
	if !ok {
		t.Fatalf("cdp = %v, want a list", got)
	}
	var names []string
	for _, v := range list {
		names = append(names, v.(string))
	}
	if !slices.Equal(names, cdp) {
		t.Errorf("cdp = %v, want %v", names, cdp)
	}
}

// sendPage answers id with the inner result of a navigate to url, and with cdp in
// the response.
func (f *fakeHost) sendPage(t *testing.T, id, url string, cdp []string) {
	t.Helper()
	e, err := proto.NewResponseOK(id, map[string]any{
		"tab_id": 12,
		"page":   map[string]any{"untrusted": true, "url": url, "title": "T"},
		"result": map[string]any{"status": "complete", "method": "direct"},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.CDP = cdp
	f.send(t, e)
}

func TestAuditOneCallTwoLines(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "tab_list", "")
	f.answer(t, "tab_list")
	wantSuccess(t, mcpBlock(t, ch))

	start, end := wantPair(t, "tab_list")
	if got := slices.Sorted(maps.Keys(start)); !slices.Equal(got, startKeys) {
		t.Errorf("start keys = %v, want %v", got, startKeys)
	}
	if got := slices.Sorted(maps.Keys(end)); !slices.Equal(got, endKeys) {
		t.Errorf("end keys = %v, want %v", got, endKeys)
	}
	for _, line := range []map[string]any{start, end} {
		if line["client"] != "test-client" || line["client_path"] != h.cfg.Identity.Path() {
			t.Errorf("client = %v, path = %v", line["client"], line["client_path"])
		}
	}
	if start["ts"].(float64) > end["ts"].(float64) || end["ms"].(float64) < 0 {
		t.Errorf("ts = %v, %v, ms = %v", start["ts"], end["ts"], end["ms"])
	}
	if args, ok := start["args"].(map[string]any); !ok || len(args) != 0 {
		t.Errorf("args = %v, want {}", start["args"])
	}
	if end["code"] != audit.CodeOK || end["masked"] != false {
		t.Errorf("end = %v", end)
	}
	cs.Close()
	h.stop()
	if got := h.stderr.String(); got != "" {
		t.Errorf("stderr = %q, want empty", got)
	}
}

func TestAuditBadArgsBothLines(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	wantRefusal(t, mcpCall(t, cs, "navigate", `{"tab_id":"x","url":"http://a/"}`), proto.CodeBadArgs, proto.SourceBuiltin)
	h.wantNoLines(t, f)

	start, end := wantPair(t, "navigate")
	wantEnd(t, end, proto.CodeBadArgs, nil)
	if start["url"] != "http://a/" || end["url"] != "http://a/" {
		t.Errorf("urls = %v, %v", start["url"], end["url"])
	}
	args, _ := start["args"].(map[string]any)
	if args["tab_id"] != "***" || args["url"] != "http://a/" {
		t.Errorf("args = %v", start["args"])
	}
}

func TestAuditUnknownToolBothLines(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	wantRefusal(t, mcpCall(t, cs, "no_such_tool", `{"url":"http://a/"}`), proto.CodeBadArgs, proto.SourceBuiltin)
	_, end := wantPair(t, "no_such_tool")
	wantEnd(t, end, proto.CodeBadArgs, nil)
}

func TestAuditRepeatedFailureBothLines(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	for range loopLimit {
		wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeNoBrowser, proto.SourceBuiltin)
	}
	wantRefusal(t, mcpCall(t, cs, "navigate", goodNavigate), proto.CodeRepeatedFailure, proto.SourceBuiltin)

	lines := readAudit(t, auditPath(t))
	if want := 2 * (loopLimit + 1); len(lines) != want {
		t.Fatalf("%d lines, want %d: %v", len(lines), want, lines)
	}
	start, end := lines[len(lines)-2], lines[len(lines)-1]
	if start["event"] != audit.EventStart || start["id"] != end["id"] {
		t.Errorf("start = %v, end = %v", start, end)
	}
	wantEnd(t, end, proto.CodeRepeatedFailure, nil)
	if start["url"] != "http://a/" || end["url"] != "http://a/" {
		t.Errorf("urls = %v, %v", start["url"], end["url"])
	}
}

// TestChainRecordReachesAuditEndLine is the hop test of the ## Chain of #13. The
// response holds a list, a method, and a URL that the arguments do not, so the end
// line can have them only from the record that respond filled. It fails if a value
// is dropped.
func TestChainRecordReachesAuditEndLine(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.sendPage(t, f.nextTool(t, "navigate").ID, "http://b/final", []string{"Page.navigate"})
	wantSuccess(t, mcpBlock(t, ch))

	start, end := wantPair(t, "navigate")
	if start["url"] != "http://a/" {
		t.Errorf("start url = %v, want the url of the arguments", start["url"])
	}
	wantEnd(t, end, audit.CodeOK, []string{"Page.navigate"})
	if end["method"] != "direct" {
		t.Errorf("method = %v", end["method"])
	}
	if end["url"] != "http://b/final" {
		t.Errorf("end url = %v, want the url of the page", end["url"])
	}
}

func TestAuditEndCDPEqualsFakeResponse(t *testing.T) {
	list := []string{"Page.navigate", "Accessibility.getFullAXTree", "Page.navigate"}
	t.Run("success", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		f.sendPage(t, f.nextTool(t, "navigate").ID, "http://a/", list)
		wantSuccess(t, mcpBlock(t, ch))
		_, end := wantPair(t, "navigate")
		wantEnd(t, end, audit.CodeOK, list)
	})
	t.Run("failure", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		e := proto.NewResponseError(f.nextTool(t, "navigate").ID, navigateFailed())
		e.CDP = list
		f.send(t, e)
		wantRefusal(t, mcpBlock(t, ch), proto.CodeNavigateFailed, proto.SourceBuiltin)
		_, end := wantPair(t, "navigate")
		wantEnd(t, end, proto.CodeNavigateFailed, list)
	})
}

// TestAuditCDPNotInMCPText has a list in the response and one in the inner result.
// Neither reaches the client, and the log has the first.
func TestAuditCDPNotInMCPText(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	e, err := proto.NewResponseOK(f.nextTool(t, "navigate").ID, map[string]any{
		"tab_id": 12,
		"page":   map[string]any{"untrusted": true, "url": "http://a/", "title": "T"},
		"result": map[string]any{"status": "complete", "method": "direct", "cdp": []string{"Page.reload"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.CDP = []string{"Page.navigate"}
	f.send(t, e)
	r := mcpWait(t, ch)
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantSuccess(t, blockOf(t, r.res))
	text := r.res.Content[0].(*mcp.TextContent).Text
	for _, word := range []string{"cdp", "Page.navigate", "Page.reload"} {
		if strings.Contains(text, word) {
			t.Errorf("the text holds %s: %s", word, text)
		}
	}
	_, end := wantPair(t, "navigate")
	wantEnd(t, end, audit.CodeOK, []string{"Page.navigate"})
}

// TestAuditNoListLogsEmpty has an answer with no list. The browser answered, so the
// line has [] and not null.
func TestAuditNoListLogsEmpty(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.refuse(t, "navigate", navigateFailed())
	wantRefusal(t, mcpBlock(t, ch), proto.CodeNavigateFailed, proto.SourceBuiltin)
	_, end := wantPair(t, "navigate")
	wantEnd(t, end, proto.CodeNavigateFailed, []string{})
}

// TestAuditHeldAnswerThenLinkClose keeps the list of the answer that the extension
// sent, on the end line of a call that ends with no_browser.
func TestAuditHeldAnswerThenLinkClose(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{settings: settingsWithLaunch(), tune: holdTune})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.sendWithCDP(t, unknownTab())
	f.close()
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeNoBrowser, proto.SourceBuiltin)
	if fix, _ := block["fix"].(string); !strings.Contains(fix, "browser_launch") {
		t.Errorf("fix = %q", fix)
	}
	_, end := wantPair(t, "navigate")
	wantEnd(t, end, proto.CodeNoBrowser, []string{"Page.navigate"})
}

func TestAuditHeldAnswerStandsMs(t *testing.T) {
	const grace = 30 * time.Millisecond
	h, cs := startMCPDaemon(t, daemonOpts{tune: func(tm *timings) { tm.linkGrace = grace }})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
	f.sendWithCDP(t, unknownTab())
	wantRefusal(t, mcpBlock(t, ch), proto.CodeUnknownTab, proto.SourceBuiltin)
	_, end := wantPair(t, "navigate")
	wantEnd(t, end, proto.CodeUnknownTab, []string{"Page.navigate"})
	if ms := end["ms"].(float64); ms < float64(grace.Milliseconds()) {
		t.Errorf("ms = %v, want at least %d", ms, grace.Milliseconds())
	}
}

func TestAuditDaemonRefusalLogsNull(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	wantRefusal(t, mcpCall(t, cs, "tab_list", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
	_, end := wantPair(t, "tab_list")
	wantEnd(t, end, proto.CodeNoBrowser, nil)
}

// TestAuditInnerStatusNoLine runs the inner status of the link first, which leaves
// the log empty, and then one call of the same tool.
func TestAuditInnerStatusNoLine(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	if lines := readAudit(t, auditPath(t)); len(lines) != 0 {
		t.Fatalf("the inner status wrote %v", lines)
	}
	ch := mcpSend(t.Context(), cs, "browser_status", "")
	f.sendStatus(t, f.nextTool(t, "browser_status").ID, "b1")
	wantSuccess(t, mcpBlock(t, ch))
	_, end := wantPair(t, "browser_status")
	wantEnd(t, end, audit.CodeOK, []string{})
}

// TestAuditBadStatusKeepsList has a browser_status reply with no group. The daemon
// refuses it, but the browser answered, so the list is known.
func TestAuditBadStatusKeepsList(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_status", "")
	e, err := proto.NewResponseOK(f.nextTool(t, "browser_status").ID, map[string]any{"browser_id": "b1"})
	if err != nil {
		t.Fatal(err)
	}
	f.send(t, e)
	block := mcpBlock(t, ch)
	wantRefusal(t, block, badResponse().Code, badResponse().Source)
	_, end := wantPair(t, "browser_status")
	wantEnd(t, end, badResponse().Code, []string{})
}

// TestAuditBrowserLaunchTwoLines has the browser_status of statusOf inside the
// call, which adds no line.
func TestAuditBrowserLaunchTwoLines(t *testing.T) {
	h, cs := startMCPDaemon(t, launchOpts(t, fakechrome.Hold, ""))
	h.pair(t, "b1", "Work", "Profile 1")
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "browser_launch", "")
	f.finishStatus(t, "b1")
	wantStarted(t, mcpBlock(t, ch), false)
	_, end := wantPair(t, "browser_launch")
	wantEnd(t, end, audit.CodeOK, []string{})
}

func TestAuditLongArgument(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	long := "http://a/" + strings.Repeat("x", 2*4096)
	args := fmt.Sprintf(`{"url":%q}`, long)
	wantRefusal(t, mcpCall(t, cs, "tab_open", args), proto.CodeNoBrowser, proto.SourceBuiltin)

	wantLinesFit(t)
	start, end := wantPair(t, "tab_open")
	if start["truncated"] != true || end["truncated"] != true {
		t.Errorf("truncated = %v, %v", start["truncated"], end["truncated"])
	}
	text, ok := start["args"].(string)
	if !ok || text == "" || !strings.HasPrefix(args, text) {
		t.Errorf("args = %v, want a prefix of %.40s", start["args"], args)
	}
	if url, _ := end["url"].(string); url == "" || !strings.HasPrefix(long, url) {
		t.Errorf("url = %v", end["url"])
	}
	wantEnd(t, end, proto.CodeNoBrowser, nil)
}

// wantLinesFit fails if a line of the log has 4096 bytes or more with its newline.
func wantLinesFit(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(auditPath(t))
	if err != nil {
		t.Fatal(err)
	}
	for line := range bytes.Lines(raw) {
		if len(line) >= 4096 {
			t.Errorf("a line has %d bytes, want under %d", len(line), 4096)
		}
	}
}

// secretMark is in each value that the log must not hold.
const secretMark = "SECRET"

// wantNoSecret fails if the raw bytes of the log hold secretMark. It reads the file
// and not the decoded lines, so an escape or a key cannot hide a value.
func wantNoSecret(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(auditPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("the log is empty, so the scan proves nothing")
	}
	if bytes.Contains(raw, []byte(secretMark)) {
		t.Errorf("the log holds %s:\n%s", secretMark, raw)
	}
}

// TestAuditNoSecretInFile has one route for each way that a value reaches a line.
func TestAuditNoSecretInFile(t *testing.T) {
	const tokenURL = "https://SECRETu:SECRETp@a/x?code=SECRETq#SECRETf"
	longName := secretMark + strings.Repeat("x", 64) // Plain, and over 64 bytes.
	for _, tt := range []struct {
		name, tool, args string
		wantTool         string
		code             proto.ErrorCode
		message          string // Part of the refusal, if the route depends on it.
	}{
		{name: "arg URL on tab_open", tool: "tab_open", args: `{"url":"` + tokenURL + `"}`, wantTool: "tab_open", code: proto.CodeNoBrowser},
		{name: "arg URL on navigate", tool: "navigate", args: `{"tab_id":12,"url":"` + tokenURL + `"}`, wantTool: "navigate", code: proto.CodeNoBrowser},
		{name: "unknown tool", tool: "no_such_tool", args: `{"text":"SECRET","url":"http://a/?x=SECRET"}`, wantTool: "no_such_tool", code: proto.CodeBadArgs},
		{name: "extra url", tool: "page_text", args: `{"tab_id":12,"url":"http://SECRET/"}`, wantTool: "page_text", code: proto.CodeBadArgs},
		{
			name: "repeated key", tool: "navigate", args: `{"tab_id":12,"url":"http://a/?x=SECRET","url":"http://b/?x=SECRET"}`,
			wantTool: "navigate", code: proto.CodeBadArgs, message: "appears more than once",
		},
		{name: "args a string", tool: "navigate", args: `"SECRET"`, wantTool: "navigate", code: proto.CodeBadArgs, message: "must be a JSON object"},
		{name: "args an array", tool: "navigate", args: `["SECRET"]`, wantTool: "navigate", code: proto.CodeBadArgs, message: "must be a JSON object"},
		{name: "tab_id a string", tool: "navigate", args: `{"tab_id":"SECRET","url":"http://a/"}`, wantTool: "navigate", code: proto.CodeBadArgs},
		{name: "url an object", tool: "tab_open", args: `{"url":{"u":"SECRET"}}`, wantTool: "tab_open", code: proto.CodeBadArgs},
		{name: "no scheme", tool: "tab_open", args: `{"url":"SECRET"}`, wantTool: "tab_open", code: proto.CodeBadArgs},
		{name: "does not parse", tool: "tab_open", args: `{"url":"http://user:SECRET/ss@host/"}`, wantTool: "tab_open", code: proto.CodeBadArgs},
		{name: "data URL", tool: "tab_open", args: `{"url":"data:text/plain,SECRET"}`, wantTool: "tab_open", code: proto.CodeBadArgs},
		{name: "view-source URL", tool: "tab_open", args: `{"url":"view-source:https://SECRET:p@h/"}`, wantTool: "tab_open", code: proto.CodeNotAttachable},
		{name: "chrome URL", tool: "tab_open", args: `{"url":"chrome://x/?t=SECRET"}`, wantTool: "tab_open", code: proto.CodeNotAttachable},
		{name: "tool name with a space", tool: "SECRET name", args: `{}`, wantTool: maskMark, code: proto.CodeBadArgs},
		{name: "long plain tool name", tool: longName, args: `{}`, wantTool: maskMark, code: proto.CodeBadArgs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, cs := startMCPDaemon(t, daemonOpts{})
			block := mcpCall(t, cs, tt.tool, tt.args)
			wantRefusal(t, block, tt.code, proto.SourceBuiltin)
			if message, _ := block["message"].(string); !strings.Contains(message, tt.message) {
				t.Errorf("message = %q, want %q in it", message, tt.message)
			}
			wantPair(t, tt.wantTool)
			wantNoSecret(t)
		})
	}

	t.Run("redirect result", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, "navigate", goodNavigate)
		f.sendPage(t, f.nextTool(t, "navigate").ID, "https://SECRETu:SECRETp@b/final?code=SECRETq#SECRETf", []string{"Page.navigate"})
		wantSuccess(t, mcpBlock(t, ch))
		wantPair(t, "navigate")
		wantNoSecret(t)
	})
}

// TestAuditSecretFromClient is spec 17.4 (Secrets, item 2): only the daemon adds
// secret, so a type_secret with a secret from the client gets bad_args, no line
// reaches the host, and no line of the log holds the value.
func TestAuditSecretFromClient(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	block := mcpCall(t, cs, "act", `{"tab_id":12,"action":"type_secret","ref":"e1","field":"Password","secret":{"site":"a","value":"b"}}`)
	wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
	if block["message"] != `unknown field "secret"` {
		t.Errorf("block = %v", block)
	}
	h.wantNoLines(t, f)
	start, _ := wantPair(t, "act")
	args, _ := start["args"].(map[string]any)
	if args["secret"] != maskMark || args["field"] != "Password" || args["action"] != "type_secret" || args["ref"] != "e1" {
		t.Errorf("args = %v", start["args"])
	}
	raw, err := os.ReadFile(auditPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"b"`)) || bytes.Contains(raw, []byte(`"value"`)) {
		t.Errorf("the log holds the secret: %s", raw)
	}
}

// TestAuditMaskLeavesCall shows that the mask is only on the file: the browser and
// the block get the raw URLs.
func TestAuditMaskLeavesCall(t *testing.T) {
	const (
		argURL  = "https://u:p@a/x?code=SECRET#t"
		pageURL = "https://u:p@b/final?code=SECRET#f"
	)
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "navigate", `{"tab_id":12,"url":"`+argURL+`"}`)
	req := f.nextTool(t, "navigate")
	var sent struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(req.Args, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.URL != argURL {
		t.Errorf("the browser got %q, want %q", sent.URL, argURL)
	}
	f.sendPage(t, req.ID, pageURL, []string{"Page.navigate"})
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	page, _ := block["page"].(map[string]any)
	if page["url"] != pageURL {
		t.Errorf("page = %v, want the url %q", page, pageURL)
	}

	start, end := wantPair(t, "navigate")
	const maskedArg, maskedPage = "https://***@a/x?code=***#***", "https://***@b/final?code=***#***"
	if start["url"] != maskedArg {
		t.Errorf("start url = %v, want %s", start["url"], maskedArg)
	}
	if end["url"] != maskedPage {
		t.Errorf("end url = %v, want %s", end["url"], maskedPage)
	}
	args, _ := start["args"].(map[string]any)
	if args["url"] != maskedArg || args["tab_id"] != float64(12) || len(args) != 2 {
		t.Errorf("args = %v", start["args"])
	}
	wantNoSecret(t)
}

func TestAuditUnknownToolNoValue(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	wantRefusal(t, mcpCall(t, cs, "no_such_tool", `{"text":"SECRET","url":"http://a/?x=SECRET"}`), proto.CodeBadArgs, proto.SourceBuiltin)
	start, end := wantPair(t, "no_such_tool")
	if start["url"] != "" || end["url"] != "" {
		t.Errorf("urls = %q, %q, want empty", start["url"], end["url"])
	}
	want := map[string]any{"text": maskMark, "url": maskMark}
	if args, _ := start["args"].(map[string]any); !maps.Equal(args, want) {
		t.Errorf("args = %v, want %v", start["args"], want)
	}
}

func TestAuditLongURLMasked(t *testing.T) {
	call := func(t *testing.T, url string) (start, end map[string]any) {
		t.Helper()
		_, cs := startMCPDaemon(t, daemonOpts{})
		wantRefusal(t, mcpCall(t, cs, "tab_open", fmt.Sprintf(`{"url":%q}`, url)), proto.CodeNoBrowser, proto.SourceBuiltin)
		wantNoSecret(t)
		return wantPair(t, "tab_open")
	}

	t.Run("a long path is cut", func(t *testing.T) {
		start, end := call(t, "http://a/"+strings.Repeat("x", 5000)+"?code=SECRET")
		wantLinesFit(t)
		if start["truncated"] != true || end["truncated"] != true {
			t.Errorf("truncated = %v, %v", start["truncated"], end["truncated"])
		}
	})

	// A cut before the mask would leave a prefix of the value and a truncated key.
	t.Run("the mask comes before the cut", func(t *testing.T) {
		start, end := call(t, "http://a/?code="+strings.Repeat("S", 8000))
		const want = "http://a/?code=***"
		if start["url"] != want || end["url"] != want {
			t.Errorf("urls = %v, %v, want %s", start["url"], end["url"], want)
		}
		if args, _ := start["args"].(map[string]any); args["url"] != want {
			t.Errorf("args = %v", start["args"])
		}
		if start["truncated"] != nil || end["truncated"] != nil {
			t.Errorf("truncated = %v, %v, want no key", start["truncated"], end["truncated"])
		}
	})
}

// TestAuditCancelledCall has the end line after the client stopped waiting, so the
// test waits for it.
func TestAuditCancelledCall(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := mcpSend(ctx, cs, "navigate", goodNavigate)
	f.nextTool(t, "navigate")
	cancel()
	if r := mcpWait(t, ch); r.err == nil {
		t.Fatalf("a cancelled call ended with a result: %+v", r.res)
	}
	waitUntil(t, "the end line", func() bool { return len(readAudit(t, auditPath(t))) == 2 })
	_, end := wantPair(t, "navigate")
	wantEnd(t, end, proto.CodeTimeout, nil)
}

func TestAuditFileMode(t *testing.T) {
	_, cs := startMCPDaemon(t, daemonOpts{})
	wantRefusal(t, mcpCall(t, cs, "tab_list", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
	wantMode(t, auditPath(t), 0o600)
}

// TestAuditConcurrentCallsKeepPairs ends the calls in any order, so the lines of
// the calls mix. Each call still has its one start line before its one end line.
func TestAuditConcurrentCallsKeepPairs(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	const n = 16
	var replies []<-chan mcpReply
	for i := range n {
		replies = append(replies,
			mcpSend(t.Context(), cs, "tab_close", fmt.Sprintf(`{"tab_id":%d}`, i)),
			mcpSend(t.Context(), cs, "tab_close", fmt.Sprintf(`{"tab_id":"%d"}`, i)))
	}
	for range n {
		f.ok(t, f.next(t, "a request").ID)
	}
	for _, ch := range replies {
		mcpWait(t, ch)
	}
	events := make(map[string][]any)
	for _, line := range readAudit(t, auditPath(t)) {
		id := line["id"].(string)
		events[id] = append(events[id], line["event"])
	}
	if len(events) != 2*n {
		t.Errorf("%d ids, want %d", len(events), 2*n)
	}
	for id, got := range events {
		if !slices.Equal(got, []any{audit.EventStart, audit.EventEnd}) {
			t.Errorf("id %s has events %v", id, got)
		}
	}
}

// TestAuditOpenFailureWarnsCallRuns has a folder at the path of the log.
func TestAuditOpenFailureWarnsCallRuns(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{before: func(root string) {
		if err := os.MkdirAll(auditPath(t), 0o700); err != nil {
			t.Fatal(err)
		}
	}})
	wantRefusal(t, mcpCall(t, cs, "tab_list", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
	cs.Close()
	h.wantOneWarning(t, "audit log:")
}

// auditOldPath returns the old log of the current root.
func auditOldPath(t *testing.T) string {
	t.Helper()
	path, err := paths.AuditOldPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// wantFileSize fails unless the file at path has size bytes.
func wantFileSize(t *testing.T, path string, size int64) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != size {
		t.Errorf("%s has %d bytes, want %d", filepath.Base(path), info.Size(), size)
	}
}

// sameRoot returns the options of a daemon that runs in root, the root of an earlier
// daemon of the test. startDaemon makes a new root first, and before points the
// paths back at root. So the root field of the new daemon names an empty folder, and
// the test reads each path from the environment.
func sameRoot(t *testing.T, root string) daemonOpts {
	t.Helper()
	return daemonOpts{before: func(string) { t.Setenv("LBA_TEST_ROOT", root) }}
}

// holdPairingLock takes the pairing lock of the current root on its own open file,
// as another daemon does, and keeps it until the test ends.
func holdPairingLock(t *testing.T) {
	t.Helper()
	path, err := paths.PairingLockPath()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close() })
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
}

// wantOwnPair fails unless lines are one start line and then one end line of a
// browser_status call of client, with one id.
func wantOwnPair(t *testing.T, lines []map[string]any, client string) {
	t.Helper()
	if len(lines) != 2 {
		t.Fatalf("lines = %v, want 2", lines)
	}
	start, end := lines[0], lines[1]
	if start["event"] != audit.EventStart || end["event"] != audit.EventEnd {
		t.Errorf("events = %v, %v", start["event"], end["event"])
	}
	if id, _ := start["id"].(string); id == "" || end["id"] != id {
		t.Errorf("ids = %v, %v", start["id"], end["id"])
	}
	for _, line := range lines {
		if line["tool"] != "browser_status" || line["client"] != client {
			t.Errorf("tool = %v, client = %v, want browser_status of %s", line["tool"], line["client"], client)
		}
	}
}

// TestAuditCap is the cap of the audit log at a daemon start (spec 17.6, Audit cap).
// The large file is sparse: Truncate makes it, so the test writes no 50 MiB. Its
// hole is no line, so no step reads the large file from its start.
func TestAuditCap(t *testing.T) {
	const large = audit.MaxBytes + 1

	// Three daemons share the root of the first: one that is live at the rename, one
	// that makes the rename, and one that starts after it.
	t.Run("rename", func(t *testing.T) {
		const oldClient = "old-client"
		first, transport := startMCPServer(t, daemonOpts{})
		oldCS := connectClient(t, transport, oldClient)
		path, old := auditPath(t), auditOldPath(t)
		if err := os.Truncate(path, large); err != nil {
			t.Fatal(err)
		}

		_, cs := startMCPDaemon(t, sameRoot(t, first.root))
		wantFileSize(t, old, large)
		wantMode(t, old, 0o600)
		wantFileSize(t, path, 0)
		wantMode(t, path, 0o600)
		wantRefusal(t, mcpCall(t, cs, "browser_status", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
		wantOwnPair(t, readAudit(t, path), "test-client")

		// The third daemon comes before the call of the first, which makes the old
		// file longer.
		startMCPDaemon(t, sameRoot(t, first.root))
		wantFileSize(t, old, large)
		wantOwnPair(t, readAudit(t, path), "test-client")

		wantRefusal(t, mcpCall(t, oldCS, "browser_status", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
		wantOwnPair(t, readAuditFrom(t, old, large), oldClient)
		wantOwnPair(t, readAudit(t, path), "test-client")
	})

	t.Run("busy lock", func(t *testing.T) {
		const warning = "audit log: no rename at the cap"
		// The restore runs after the stop of the daemon, because the cleanup of
		// startDaemon comes later in the list.
		const limit = 50 * time.Millisecond
		t.Cleanup(pairing.SetLockLimitForTest(limit))
		before := time.Now()
		h, cs := startMCPDaemon(t, daemonOpts{before: func(root string) {
			if err := paths.EnsureDir(filepath.Dir(auditPath(t))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(auditPath(t), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(auditPath(t), large); err != nil {
				t.Fatal(err)
			}
			holdPairingLock(t)
		}})
		path, old := auditPath(t), auditOldPath(t)
		if !fileGone(t, old) {
			t.Error("the daemon made the old file with a busy lock")
		}
		// The start window of settle starts after the wait for the lock.
		if got := h.started.Sub(before); got < limit {
			t.Errorf("the start window began %v after the test, want %v or more", got, limit)
		}
		wantRefusal(t, mcpCall(t, cs, "browser_status", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
		wantOwnPair(t, readAuditFrom(t, path, large), "test-client")
		if !fileGone(t, old) {
			t.Error("the old file is there after the call")
		}

		cs.Close()
		h.wantOneWarning(t, warning)
		stderr := h.stderr.String()
		if n := strings.Count(stderr, "audit log:"); n != 1 {
			t.Errorf("%d audit log lines, want 1: %s", n, stderr)
		}
		for line := range strings.Lines(stderr) {
			if !strings.Contains(line, warning) {
				continue
			}
			if !strings.HasPrefix(line, "lba mcp: "+warning+": ") || !strings.Contains(line, pairing.ErrLockBusy.Error()) {
				t.Errorf("line = %q, want the prefix and %q", line, pairing.ErrLockBusy)
			}
		}
	})

	t.Run("under the cap", func(t *testing.T) {
		startDaemon(t, daemonOpts{})
		lock, err := paths.PairingLockPath()
		if err != nil {
			t.Fatal(err)
		}
		if !fileGone(t, lock) {
			t.Error("a start under the cap made the lock file")
		}
		if !fileGone(t, auditOldPath(t)) {
			t.Error("a start under the cap made the old file")
		}
		wantFileSize(t, auditPath(t), 0)
	})
}

// TestAuditWriteFailureWarnsOnce closes the file under the daemon. Each of the two
// calls has two failed writes, and they give one warning.
func TestAuditWriteFailureWarnsOnce(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	if err := h.audit.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		wantRefusal(t, mcpCall(t, cs, "tab_list", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
	}
	cs.Close()
	h.wantOneWarning(t, "audit log:")
}
