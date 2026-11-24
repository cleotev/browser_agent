//go:build lbatest

package acceptance

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakeext"
)

// These tests prove the routes of claim CC1: a marker in a test page reaches an MCP
// client in an untrusted page block, and the audit log has both lines with the CDP
// list. The chain is the real lba mcp, the real lba host, the fakeext program, and
// the probe. Nothing binds readURL, because the fake gives the page text. So this
// file proves transport, routing, the audit relay, and that each check can fail. The
// real text, hidden fields, CDP list, group, badge, and panel are for gate step G1.

const (
	readURL    = "http://127.0.0.1:8765/text.html"
	readMarker = "LBA-TEXT-MARKER-7"
	readName   = "read-client"
	readAXList = "Accessibility.getFullAXTree"
	readNavCDP = "Page.navigate"
	readDrop   = "LBA-DROP-" // The prefix of each value that page_text must skip.
	readDelay  = 2 * time.Second

	// The values of schema/fixtures/valid/results/browser_status.json.
	readChromeName    = "Google Chrome"
	readChromeOS      = "macOS"
	readChromeVersion = "156.0.8078.80"
	readExtVersion    = "0.1.0"
	readPermissions   = "site permissions (M2.2)"

	readOpen    = `{"call":"tab_open","args":{},"save":"tab"}`
	readTabList = `{"call":"tab_list"}`
	readMaxCode = 100_000 // The cap of max_chars, in code points.

	// readQuietMS is the quiet_ms that the daemon adds to each navigate (spec 17.3,
	// field rule 7). A chain root has no config file, so it is the default of
	// config.Load.
	readQuietMS = "1500"
)

// readTools are the tools of the minimal payload, in order of the calls.
var readTools = []string{"tab_open", "navigate", "page_text"}

// readCalls returns the minimal payload for url.
func readCalls(url string) []string {
	return []string{
		readOpen,
		readNavigate(url),
		`{"call":"page_text","args":{"tab_id":"$tab.tab_id"}}`,
	}
}

// readNavigate returns a navigate call on the saved tab.
func readNavigate(url string) string {
	return fmt.Sprintf(`{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":%q}}`, url)
}

// readScript returns the default answers of the fixtures, with the CDP lists that
// the extension side sends.
func readScript() fakeext.Script {
	return fakeext.Script{Tools: map[string][]fakeext.Reply{
		"navigate":  {{CDP: []string{readNavCDP}}},
		"page_text": {{CDP: []string{readAXList}}},
	}}
}

// readServe starts the fake extension on a real host, and returns its record file.
func (c launchChainTools) readServe(t *testing.T, root string, script fakeext.Script) string {
	t.Helper()
	record := filepath.Join(root, "read.jsonl")
	c.launchChainServe(t, root, launchChainSaveScript(t, root, "read", script), record)
	return record
}

// readRun runs calls on one linked browser, and gathers the evidence.
func (c launchChainTools) readRun(t *testing.T, script fakeext.Script, calls []string) readFacts {
	t.Helper()
	root := launchChainRoot(t)
	record := c.readServe(t, root, script)
	blocks := c.launchChainLinked(t, root, []string{record}, calls, "--client-name", readName).blocks()
	data, err := os.ReadFile(filepath.Join(root, "state", "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return readFacts{
		Blocks:    blocks,
		Frames:    launchChainFrames(t, record),
		Audit:     readAudit(t, data),
		AuditText: string(data),
	}
}

// readWantAt returns what the minimal payload must show for a client at path.
func readWantAt(path string) readWant {
	return readWant{
		Marker: readMarker,
		URL:    readURL,
		Name:   readName,
		Path:   path,
		CDP:    map[string][]string{"tab_open": {}, "navigate": {readNavCDP}, "page_text": {readAXList}},
	}
}

// readWant returns what the minimal payload must show. The path is the probe, which
// is the parent of lba mcp. Its --client-name stays lba-probe, so the name proves the
// flag of lba mcp.
func (c launchChainTools) readWant(t *testing.T) readWant {
	t.Helper()
	path, err := filepath.EvalSymlinks(c.probe)
	if err != nil {
		t.Fatal(err)
	}
	return readWantAt(path)
}

// readCall is the two audit lines of one call. A line that is missing stays zero.
type readCall struct {
	Start audit.Start
	End   *audit.End
}

// tool returns the tool of whichever line exists.
func (r readCall) tool() string {
	if r.End != nil {
		return cmp.Or(r.Start.Tool, r.End.Tool)
	}
	return r.Start.Tool
}

// readAudit joins the lines of an audit file by id, in order of each first line. It
// uses the types of the audit package, so cdp null stays apart from cdp [].
func readAudit(t *testing.T, data []byte) []readCall {
	t.Helper()
	var calls []readCall
	index := map[string]int{}
	for line := range bytes.Lines(data) {
		var head audit.Head
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatalf("audit line %q: %v", line, err)
		}
		i, seen := index[head.ID]
		if !seen {
			i = len(calls)
			index[head.ID] = i
			calls = append(calls, readCall{})
		}
		var err error
		switch head.Event {
		case audit.EventStart:
			err = json.Unmarshal(line, &calls[i].Start)
		case audit.EventEnd:
			calls[i].End = new(audit.End)
			err = json.Unmarshal(line, calls[i].End)
		default:
			err = fmt.Errorf("event %q", head.Event)
		}
		if err != nil {
			t.Fatalf("audit line %q: %v", line, err)
		}
	}
	return calls
}

// readHost returns the host name as the daemon shows it.
func readHost(t *testing.T) string {
	t.Helper()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(host, ".local")
}

// readToolFrames returns the tool requests of tool, with no inner request.
func readToolFrames(frames []proto.Envelope, tool string) []proto.Envelope {
	var out []proto.Envelope
	for _, e := range frames {
		if e.Type == proto.TypeRequest && e.Tool == tool && (e.Inner == nil || !*e.Inner) {
			out = append(out, e)
		}
	}
	return out
}

// readWaitClients returns when n daemons have sent their inner browser_status.
func readWaitClients(t *testing.T, record string, n int) {
	t.Helper()
	launchChainPoll(t, fmt.Sprintf("inner browser_status of %d clients", n), func() bool {
		clients := map[string]bool{}
		for _, e := range launchChainFrames(t, record) {
			if e.Tool == "browser_status" && e.Inner != nil && *e.Inner {
				clients[e.Client] = true
			}
		}
		return len(clients) >= n
	})
}

// readWaitFrames returns when the extension side has n requests of tool.
func readWaitFrames(t *testing.T, record, tool string, n int) {
	t.Helper()
	launchChainPoll(t, fmt.Sprintf("%d frames of %s", n, tool), func() bool {
		return len(readToolFrames(launchChainFrames(t, record), tool)) >= n
	})
}

// readTimes returns the time of each frame of tool in a record file, in order.
func readTimes(t *testing.T, record, tool string) []time.Time {
	t.Helper()
	var times []time.Time
	for _, line := range launchChainLines(t, record) {
		if line.Frame.Tool == tool {
			times = append(times, line.Time)
		}
	}
	return times
}

// readSpy is a socket that the host links to as it links to a daemon: the name is a
// live pid, and the host checks no peer. A daemon drops a response with no waiter
// and no test can see that, so a response that went to every socket shows only here.
type readSpy struct {
	ln  *net.UnixListener
	wg  sync.WaitGroup
	mu  sync.Mutex
	got []proto.Envelope
}

// readSpyStart binds the socket of the test process in the socket folder of root.
// Start it before the host, so that its cleanup comes after the end of the host.
func readSpyStart(t *testing.T, root string) *readSpy {
	t.Helper()
	dir := filepath.Join(root, "state", "sock")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, strconv.Itoa(os.Getpid())+".sock")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	s := &readSpy{ln: ln}
	s.wg.Go(s.accept)
	t.Cleanup(func() {
		ln.Close()
		s.wg.Wait()
	})
	return s
}

// accept reads each link of a host until the listener closes.
func (s *readSpy) accept() {
	for {
		c, err := s.ln.AcceptUnix()
		if err != nil {
			return
		}
		s.wg.Go(func() {
			defer c.Close()
			s.read(c)
		})
	}
}

// read keeps each message of one link. A line that does not decode is kept out, and
// the positive control then fails if it was the hello.
func (s *readSpy) read(c net.Conn) {
	lines := proto.NewLineReader(c)
	for {
		line, err := lines.ReadLine()
		if err != nil {
			return
		}
		env, err := proto.Decode(line)
		if err != nil {
			continue
		}
		s.mu.Lock()
		s.got = append(s.got, env)
		s.mu.Unlock()
	}
}

// frames returns a copy of the messages so far. It is safe while the spy runs.
func (s *readSpy) frames() []proto.Envelope {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

// readHostHello reports whether frames hold the hello of the host.
func readHostHello(frames []proto.Envelope) bool {
	return slices.ContainsFunc(frames, func(e proto.Envelope) bool {
		return e.Name == proto.EventHello && e.From == proto.FromHost
	})
}

// readFacts is the evidence of one chain run.
type readFacts struct {
	Blocks    []map[string]any // One for each call.
	Frames    []proto.Envelope // What the extension side got.
	Audit     []readCall
	AuditText string
}

// readWant is the wanted end of the minimal payload.
type readWant struct {
	Marker, URL, Name, Path string
	CDP                     map[string][]string // The end cdp of each tool. Empty and nil differ.
}

// readPage returns the page of a block.
func readPage(block map[string]any) map[string]any {
	page, _ := block["page"].(map[string]any)
	return page
}

// readResult returns the result of a block.
func readResult(block map[string]any) map[string]any {
	result, _ := block["result"].(map[string]any)
	return result
}

// readTabIDs returns the ids of a tab_list block.
func readTabIDs(block map[string]any) []any {
	tabs, _ := readResult(block)["tabs"].([]any)
	ids := make([]any, 0, len(tabs))
	for _, tab := range tabs {
		item, _ := tab.(map[string]any)
		ids = append(ids, item["tab_id"])
	}
	return ids
}

// readListText returns a CDP list as text. Nil gives null, so it differs from [].
func readListText(list []string) string {
	if list == nil {
		return "null"
	}
	return fmt.Sprint(list)
}

// brokenReasons returns what in the facts does not fit w. The chain tests and the
// tests of the checks share it.
func (f readFacts) brokenReasons(w readWant) []string {
	return slices.Concat(f.brokenBlocks(w), f.brokenFrames(w), f.brokenAudit(w))
}

// brokenBlocks checks what the client got. A block with a code has no more checks,
// because it has no other field.
func (f readFacts) brokenBlocks(w readWant) []string {
	if len(f.Blocks) != len(readTools) {
		return []string{fmt.Sprintf("%d blocks, want %d", len(f.Blocks), len(readTools))}
	}
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	var tabs []any
	for i, tool := range readTools {
		block := f.Blocks[i]
		if code, has := block["code"]; has {
			add("%s: code %v", tool, code)
			continue
		}
		if _, ok := block["tab_id"].(float64); ok {
			tabs = append(tabs, block["tab_id"])
		} else {
			add("%s: tab_id %v", tool, block["tab_id"])
		}
		for _, key := range []string{"text", "cdp"} {
			if _, has := block[key]; has {
				add("%s: top-level key %s", tool, key)
			}
		}
		raw, _ := json.Marshal(block) // A decoded block always encodes.
		for _, name := range slices.Sorted(maps.Keys(w.CDP)) {
			for _, command := range w.CDP[name] {
				if bytes.Contains(raw, []byte(command)) {
					add("%s: block holds %s", tool, command)
				}
			}
		}
		switch tool {
		case "navigate":
			bad = append(bad, brokenNavigate(block, w)...)
		case "page_text":
			bad = append(bad, brokenPageText(block, w)...)
		}
	}
	if len(slices.Compact(tabs)) > 1 {
		add("tab ids %v", tabs)
	}
	return bad
}

// brokenNavigate checks a navigate block.
func brokenNavigate(block map[string]any, w readWant) []string {
	var bad []string
	result := readResult(block)
	if result["status"] != "complete" {
		bad = append(bad, fmt.Sprintf("navigate: status %v, want complete", result["status"]))
	}
	if result["method"] != "direct" {
		bad = append(bad, fmt.Sprintf("navigate: method %v, want direct", result["method"]))
	}
	if url := readPage(block)["url"]; url != w.URL {
		bad = append(bad, fmt.Sprintf("navigate: page.url %v, want %s", url, w.URL))
	}
	return bad
}

// brokenPageText checks a page_text block. Each fault of the text gives one reason.
func brokenPageText(block map[string]any, w readWant) []string {
	page := readPage(block)
	if page == nil {
		return []string{"page_text: no page"}
	}
	var bad []string
	if page["untrusted"] != true {
		bad = append(bad, fmt.Sprintf("page_text: untrusted %v", page["untrusted"]))
	}
	text, has := page["text"].(string)
	switch {
	case !has:
		bad = append(bad, "page_text: no page.text")
	case text == "":
		bad = append(bad, "page_text: page.text is empty")
	case !strings.Contains(text, w.Marker):
		bad = append(bad, "page_text: page.text has no "+w.Marker)
	}
	if strings.Contains(text, readDrop) {
		bad = append(bad, "page_text: page.text has "+readDrop)
	}
	return bad
}

// brokenFrames checks what reached the extension side.
func (f readFacts) brokenFrames(w readWant) []string {
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	keys := map[string][]string{"navigate": {"quiet_ms", "tab_id", "url"}, "page_text": {"tab_id"}}
	for _, tool := range readTools {
		frames := readToolFrames(f.Frames, tool)
		if len(frames) != 1 {
			add("%s: %d frames, want 1", tool, len(frames))
			continue
		}
		var args map[string]json.RawMessage
		err := json.Unmarshal(frames[0].Args, &args)
		if err != nil || args == nil || !slices.Equal(slices.Sorted(maps.Keys(args)), keys[tool]) {
			add("%s: args %s, want keys %q", tool, frames[0].Args, keys[tool])
		}
		if url := args["url"]; tool == "navigate" && string(url) != strconv.Quote(w.URL) {
			add("navigate: url %s, want %s", url, w.URL)
		}
		// A missing quiet_ms is a reason of the keys above.
		if quiet, has := args["quiet_ms"]; tool == "navigate" && has && string(quiet) != readQuietMS {
			add("navigate: quiet_ms %s, want %s", quiet, readQuietMS)
		}
	}
	hellos := 0
	for _, e := range f.Frames {
		if e.Name != proto.EventHello || e.From != proto.FromDaemon {
			continue
		}
		hellos++
		if e.ClientName != w.Name {
			add("hello client_name %q, want %q", e.ClientName, w.Name)
		}
		if e.ClientPath == nil || *e.ClientPath != w.Path {
			add("hello client_path differs, want %q", w.Path)
		}
	}
	if hellos == 0 {
		add("no daemon hello")
	}
	return bad
}

// brokenAudit checks the audit file.
func (f readFacts) brokenAudit(w readWant) []string {
	var bad []string
	tools := make([]string, 0, len(f.Audit))
	for _, call := range f.Audit {
		tools = append(tools, call.tool())
		bad = append(bad, call.brokenReasons(w)...)
	}
	if !slices.Equal(tools, readTools) {
		bad = append(bad, fmt.Sprintf("audit calls %q, want %q", tools, readTools))
	}
	if strings.Contains(f.AuditText, w.Marker) {
		bad = append(bad, "the audit file holds "+w.Marker)
	}
	return bad
}

// brokenReasons checks the two lines of one call.
func (r readCall) brokenReasons(w readWant) []string {
	var bad []string
	tool := r.tool()
	add := func(format string, args ...any) { bad = append(bad, tool+": "+fmt.Sprintf(format, args...)) }
	switch {
	case r.Start.Event != audit.EventStart:
		add("no start line")
	case r.Start.Client != w.Name || r.Start.ClientPath != w.Path:
		add("start client %q path %q", r.Start.Client, r.Start.ClientPath)
	}
	if r.End == nil {
		add("no end line")
		return bad
	}
	if r.End.Client != w.Name || r.End.ClientPath != w.Path {
		add("end client %q path %q", r.End.Client, r.End.ClientPath)
	}
	if r.End.Code != audit.CodeOK {
		add("end code %s", r.End.Code)
	}
	want := w.CDP[tool]
	if !reflect.DeepEqual(r.End.CDP, want) { // Nil differs from empty.
		add("cdp %s want %s", readListText(r.End.CDP), readListText(want))
	}
	return bad
}

// readStatusBroken returns what in a browser_status block of a late daemon does not
// fit. host is the host name of this computer.
func readStatusBroken(block map[string]any, host string) []string {
	if code, has := block["code"]; has {
		return []string{fmt.Sprintf("browser_status: code %v", code)}
	}
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	browser, _ := block["browser"].(map[string]any)
	result := readResult(block)
	for _, c := range []struct {
		key       string
		got, want any
	}{
		{"browser.host", browser["host"], host},
		{"browser.name", browser["name"], readChromeName},
		{"browser.os", browser["os"], readChromeOS},
		{"browser.chrome_version", browser["chrome_version"], readChromeVersion},
		{"result.extension_version", result["extension_version"], readExtVersion},
		{"result.protocol_version", result["protocol_version"], float64(proto.ProtocolVersion)},
		{"result.permissions", result["permissions"], readPermissions},
		{"result.paired", result["paired"], false},
	} {
		if c.got != c.want {
			add("%s %v, want %v", c.key, c.got, c.want)
		}
	}
	for _, key := range []string{"label", "profile"} {
		if value, has := browser[key]; !has || value != nil {
			add("browser.%s %v, want null", key, value)
		}
	}
	raw, _ := json.Marshal(block) // A decoded block always encodes.
	if bytes.Contains(raw, []byte("browser_id")) {
		add("the block has browser_id")
	}
	return bad
}

// readForeignBroken returns what in the refusal of a call on another client's tab
// does not fit. url is the page of that tab, and own is the tab of the caller.
func readForeignBroken(block map[string]any, url string, own any) []string {
	var bad []string
	if block["code"] != string(proto.CodeUnknownTab) {
		bad = append(bad, fmt.Sprintf("code %v, want %s", block["code"], proto.CodeUnknownTab))
	}
	if fix, _ := block["fix"].(string); !strings.Contains(fix, "tab_open") {
		bad = append(bad, fmt.Sprintf("fix %q names no tab_open", fix))
	}
	raw, _ := json.Marshal(block) // A decoded block always encodes.
	if bytes.Contains(raw, []byte(url)) {
		bad = append(bad, "the refusal names the URL of the other client")
	}
	if bytes.Contains(raw, fmt.Append(nil, own)) {
		bad = append(bad, fmt.Sprintf("the refusal names tab %v of the caller", own))
	}
	return bad
}

// readSide is the evidence of one of two clients. Blocks are tab_open, navigate,
// page_text, and tab_list.
type readSide struct {
	URL    string
	Blocks []map[string]any
}

// readPair is the evidence of two clients on one host. OvertookBy is the time from
// the page_text frame of the first client to the frame of the second one, which got
// its reply first.
type readPair struct {
	A, B       readSide
	Spy        []proto.Envelope
	OvertookBy time.Duration
}

// brokenReasons returns what in one side does not fit. A swapped reply is dropped,
// so its owner gets a timeout block, and that is a reason here.
func (s readSide) brokenReasons(name string) []string {
	tools := append(slices.Clone(readTools), "tab_list")
	if len(s.Blocks) != len(tools) {
		return []string{fmt.Sprintf("%s: %d blocks, want %d", name, len(s.Blocks), len(tools))}
	}
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, name+": "+fmt.Sprintf(format, args...)) }
	tab := s.tab()
	for i, tool := range tools {
		block := s.Blocks[i]
		if code, has := block["code"]; has {
			add("%s: code %v", tool, code)
			continue
		}
		switch tool {
		case "tab_open":
		case "tab_list":
			if ids := readTabIDs(block); !slices.Equal(ids, []any{tab}) {
				add("tab_list ids %v, want only %v", ids, tab)
			}
		default:
			if block["tab_id"] != tab {
				add("%s: tab_id %v, want %v", tool, block["tab_id"], tab)
			}
			if url := readPage(block)["url"]; url != s.URL {
				add("%s: page.url %v, want %s", tool, url, s.URL)
			}
		}
	}
	if text, _ := readPage(s.Blocks[2])["text"].(string); !strings.Contains(text, readMarker) {
		add("page_text: no %s", readMarker)
	}
	return bad
}

// tab returns the tab id of tab_open, or nil.
func (s readSide) tab() any {
	if len(s.Blocks) == 0 {
		return nil
	}
	return s.Blocks[0]["tab_id"]
}

// brokenReasons returns what in the evidence of two clients does not fit. delay is
// the scripted delay of the first page_text reply.
func (p readPair) brokenReasons(delay time.Duration) []string {
	bad := slices.Concat(p.A.brokenReasons("a"), p.B.brokenReasons("b"))
	if tab := p.A.tab(); tab == p.B.tab() {
		bad = append(bad, fmt.Sprintf("one tab id for both: %v", tab))
	}
	if p.OvertookBy <= 0 || p.OvertookBy >= delay {
		bad = append(bad, fmt.Sprintf("no overtake: second frame after %v, delay %v", p.OvertookBy, delay))
	}
	if !readHostHello(p.Spy) {
		bad = append(bad, "the spy has no host hello")
	}
	for _, e := range p.Spy {
		if e.Type == proto.TypeResponse {
			bad = append(bad, "a response on the spy: "+e.ID)
		}
	}
	return bad
}

// readBroken is one real chain with a scripted fault. Want holds a part of each
// reason, in order, and the chain must give those and no other.
type readBroken struct {
	name   string
	change func(s *fakeext.Script)
	want   []string
}

// readPatch returns the change that patches the first reply of tool.
func readPatch(tool, patch string) func(s *fakeext.Script) {
	return func(s *fakeext.Script) { s.Tools[tool][0].Patch = json.RawMessage(patch) }
}

// readBrokenCases holds the four cases of "Broken looks like" of the claim, then the
// other faults that a script can make.
func readBrokenCases() []readBroken {
	return []readBroken{
		{"empty_text", readPatch("page_text", `{"page":{"text":""}}`), []string{"page.text is empty"}},
		{"top_level_text", readPatch("page_text", `{"text":"`+readMarker+`","page":{"text":null}}`),
			[]string{"no page.text"}},
		{"hidden_value", readPatch("page_text", `{"page":{"text":"`+readMarker+`\nLBA-DROP-PASSWORD"}}`),
			[]string{"page.text has " + readDrop}},
		{"no_cdp", func(s *fakeext.Script) { s.Tools["page_text"][0].CDP = nil },
			[]string{"page_text: cdp [] want [" + readAXList + "]"}},
		{"not_untrusted", readPatch("page_text", `{"page":{"untrusted":false}}`),
			[]string{"page_text: code cdp_error", "page_text: end code cdp_error"}},
		{"no_status", readPatch("navigate", `{"result":{"status":null}}`), []string{"navigate: status"}},
		{"no_method", readPatch("navigate", `{"result":{"method":null}}`), []string{"navigate: method"}},
	}
}

// wantBroken fails the test unless reasons are exactly the parts of want.
func (b readBroken) wantBroken(t *testing.T, reasons []string) {
	t.Helper()
	if len(reasons) != len(b.want) {
		t.Fatalf("reasons %q, want %d with %q", reasons, len(b.want), b.want)
	}
	for i, part := range b.want {
		if !strings.Contains(reasons[i], part) {
			t.Errorf("reason %q, want %q in it", reasons[i], part)
		}
	}
}

// TestChainRead runs the read chain with no Chrome, at real timings.
func TestChainRead(t *testing.T) {
	t.Parallel()
	c := launchChainBuild(t)
	t.Run("minimal", func(t *testing.T) { readMinimal(t, c) })
	t.Run("late_daemon", func(t *testing.T) { readLateDaemon(t, c) })
	t.Run("two_clients", func(t *testing.T) { readTwoClients(t, c) })
	t.Run("other_tab", func(t *testing.T) { readOtherTab(t, c) })
	t.Run("errors", func(t *testing.T) { readErrors(t, c) })
	t.Run("large_text", func(t *testing.T) { readLargeText(t, c) })
	t.Run("broken", func(t *testing.T) {
		t.Parallel()
		for _, b := range readBrokenCases() {
			t.Run(b.name, func(t *testing.T) {
				t.Parallel()
				script := readScript()
				b.change(&script)
				f := c.readRun(t, script, readCalls(readURL))
				b.wantBroken(t, f.brokenReasons(c.readWant(t)))
			})
		}
	})
}

// readMinimal is the entry of the claim, with the minimal payload.
func readMinimal(t *testing.T, c launchChainTools) {
	t.Parallel()
	f := c.readRun(t, readScript(), readCalls(readURL))
	for _, reason := range f.brokenReasons(c.readWant(t)) {
		t.Error(reason)
	}
}

// readLateDaemon starts the daemon after the host and the extension. The extension
// sends no hello, so the inner browser_status is the only way to learn the browser,
// and no file holds the first call back.
func readLateDaemon(t *testing.T, c launchChainTools) {
	t.Parallel()
	root := launchChainRoot(t)
	script := readScript()
	script.NoHello = true
	record := c.readServe(t, root, script)
	dir := filepath.Join(root, "state", "sock")
	launchChainPoll(t, "the socket folder of the host", func() bool {
		_, err := os.Stat(dir)
		return err == nil
	})
	blocks := c.launchChainProbe(t, root, []string{launchChainStatus}).blocks()
	if len(blocks) != 1 {
		t.Fatalf("%d blocks, want 1", len(blocks))
	}
	for _, reason := range readStatusBroken(blocks[0], readHost(t)) {
		t.Error(reason)
	}
	frames := launchChainFrames(t, record)
	hello := slices.IndexFunc(frames, func(e proto.Envelope) bool {
		return e.Name == proto.EventHello && e.From == proto.FromDaemon
	})
	status := slices.IndexFunc(frames, func(e proto.Envelope) bool { return e.Tool == "browser_status" })
	if hello < 0 || status < 0 || hello > status {
		t.Errorf("daemon hello at frame %d, browser_status at frame %d, want hello first", hello, status)
	}
}

// readSideCalls returns the calls of one of two clients. Each file holds one part
// back, so the test sets the order of the frames.
func readSideCalls(root, read, url string) []string {
	calls := readCalls(url)
	return []string{
		launchChainWaitFile(filepath.Join(root, "go")),
		calls[0],
		calls[1],
		launchChainWaitFile(filepath.Join(root, read)),
		calls[2],
		readTabList,
	}
}

// readTwoClients has two daemons on one host. The first page_text reply waits, so
// the second client gets its reply first and each reply must find its way alone.
func readTwoClients(t *testing.T, c launchChainTools) {
	t.Parallel()
	root := launchChainRoot(t)
	spy := readSpyStart(t, root)
	script := readScript()
	script.Tools["page_text"] = []fakeext.Reply{
		{Delay: readDelay.String(), CDP: []string{readAXList}},
		{CDP: []string{readAXList}},
	}
	record := c.readServe(t, root, script)
	launchChainPoll(t, "the host hello on the spy", func() bool { return readHostHello(spy.frames()) })

	urlA, urlB := readURL+"?client=a", readURL+"?client=b"
	a := c.launchChainProbe(t, root, readSideCalls(root, "read-a", urlA))
	b := c.launchChainProbe(t, root, readSideCalls(root, "read-b", urlB))
	readWaitClients(t, record, 2)
	cc2Write(t, filepath.Join(root, "go"), "", 0o600)
	readWaitFrames(t, record, "navigate", 2)
	cc2Write(t, filepath.Join(root, "read-a"), "", 0o600)
	readWaitFrames(t, record, "page_text", 1)
	cc2Write(t, filepath.Join(root, "read-b"), "", 0o600)

	pair := readPair{A: readSide{urlA, a.blocks()}, B: readSide{urlB, b.blocks()}, Spy: spy.frames()}
	if times := readTimes(t, record, "page_text"); len(times) == 2 {
		pair.OvertookBy = times[1].Sub(times[0])
	}
	for _, reason := range pair.brokenReasons(readDelay) {
		t.Error(reason)
	}
}

// readOtherTab has a second client call on the tab of the first one.
func readOtherTab(t *testing.T, c launchChainTools) {
	t.Parallel()
	root := launchChainRoot(t)
	record := c.readServe(t, root, readScript())
	goFile, resume := filepath.Join(root, "go"), filepath.Join(root, "b-resume")
	calls := readCalls(readURL)
	a := c.launchChainLinked(t, root, []string{record}, []string{calls[0], calls[1], launchChainWaitFile(goFile), readTabList})
	readWaitFrames(t, record, "navigate", 1)

	b := c.launchChainProbe(t, root, []string{
		launchChainWaitFile(resume),
		readOpen,
		readTabList,
		`{"call":"page_text","args":{"tab_id":12}}`,
		`{"call":"tab_close","args":{"tab_id":12}}`,
		fmt.Sprintf(`{"call":"navigate","args":{"tab_id":12,"url":%q}}`, readURL+"?b"),
		`{"call":"tab_close","args":{"tab_id":"$tab.tab_id"}}`,
		readTabList,
	})
	readWaitClients(t, record, 2)
	cc2Write(t, resume, "", 0o600)
	theirs := b.blocks()
	cc2Write(t, goFile, "", 0o600)
	ours := a.blocks()

	if len(ours) != 3 || len(theirs) != 7 {
		t.Fatalf("%d and %d blocks, want 3 and 7", len(ours), len(theirs))
	}
	const held = float64(12) // The fixture id, which the calls above name.
	if got := ours[0]["tab_id"]; got != held {
		t.Fatalf("the first client has tab %v, want %v", got, held)
	}
	own := theirs[0]["tab_id"]
	if _, ok := own.(float64); !ok || own == any(held) {
		t.Fatalf("the second client has tab %v", own)
	}
	if ids := readTabIDs(theirs[1]); !slices.Equal(ids, []any{own}) {
		t.Errorf("second client tab_list %v, want only %v", ids, own)
	}
	for i, tool := range []string{"page_text", "tab_close", "navigate"} {
		for _, reason := range readForeignBroken(theirs[2+i], readURL, own) {
			t.Errorf("%s on the other tab: %s", tool, reason)
		}
	}
	if result := readResult(theirs[5]); result["ok"] != true {
		t.Errorf("tab_close of its own tab: %v", theirs[5])
	}
	if ids := readTabIDs(theirs[6]); len(ids) != 0 {
		t.Errorf("last tab_list %v, want none", ids)
	}
	if ids := readTabIDs(ours[2]); !slices.Equal(ids, []any{any(held)}) {
		t.Errorf("first client tab_list %v, want only %v", ids, held)
	}
}

// readErrors is one failure of the browser and two refusals of the daemon. The end
// cdp tells them apart: a failure has its list, and a refusal has null.
func readErrors(t *testing.T, c launchChainTools) {
	t.Parallel()
	failure := proto.MustError(proto.CodeNavigateFailed, "Chrome could not load the page: net::ERR_CONNECTION_REFUSED.",
		"Check that the site is up, then call navigate again.", proto.SourceBuiltin)
	script := readScript()
	script.Tools["navigate"] = []fakeext.Reply{{Error: &failure, CDP: []string{readNavCDP}}}
	calls := readCalls(readURL)
	f := c.readRun(t, script, []string{calls[0], calls[1], readNavigate("chrome://version"), readNavigate("data:text/html,x")})

	if len(f.Blocks) != 4 || len(f.Audit) != 4 {
		t.Fatalf("%d blocks and %d audit calls, want 4 of each", len(f.Blocks), len(f.Audit))
	}
	if got := f.Blocks[1]; got["code"] != string(failure.Code) || got["message"] != failure.Message ||
		got["fix"] != failure.Fix || got["source"] != string(failure.Source) {
		t.Errorf("navigate block %v, want the scripted %+v", got, failure)
	}
	for i, tt := range []struct {
		code proto.ErrorCode
		cdp  []string
	}{
		{proto.CodeNavigateFailed, []string{readNavCDP}},
		{proto.CodeNotAttachable, nil},
		{proto.CodeBadArgs, nil},
	} {
		block, call := f.Blocks[i+1], f.Audit[i+1]
		if block["code"] != string(tt.code) || block["fix"] == "" || block["fix"] == nil {
			t.Errorf("block %d: %v, want code %s with a fix", i+1, block, tt.code)
		}
		if call.End == nil {
			t.Fatalf("audit call %d has no end line", i+1)
		}
		if call.End.Code != string(tt.code) {
			t.Errorf("audit call %d: code %s, want %s", i+1, call.End.Code, tt.code)
		}
		if !reflect.DeepEqual(call.End.CDP, tt.cdp) { // Nil differs from empty.
			t.Errorf("audit call %d: cdp %s, want %s", i+1, readListText(call.End.CDP), readListText(tt.cdp))
		}
	}
	if frames := readToolFrames(f.Frames, "navigate"); len(frames) != 1 {
		t.Errorf("%d navigate frames, want 1: a refusal must not reach the extension", len(frames))
	}
}

// readLargeText sends the cap of page_text through the real host. The text has one,
// two, three, and four byte runes, and a four byte rune ends it, so a cut by bytes
// or by UTF-16 units changes it.
func readLargeText(t *testing.T, c launchChainTools) {
	t.Parallel()
	want := strings.Repeat("aé日😀😀😀😀😀😀😀", readMaxCode/10)
	patch, err := json.Marshal(map[string]any{
		"page":   map[string]any{"text": want},
		"result": map[string]any{"more_cursor": strconv.Itoa(readMaxCode)},
	})
	if err != nil {
		t.Fatal(err)
	}
	script := readScript()
	script.Tools["page_text"] = []fakeext.Reply{{Patch: patch, CDP: []string{readAXList}}, {CDP: []string{readAXList}}}
	f := c.readRun(t, script, []string{
		readOpen,
		fmt.Sprintf(`{"call":"page_text","args":{"tab_id":"$tab.tab_id","max_chars":%d},"save":"p1"}`, readMaxCode),
		fmt.Sprintf(`{"call":"page_text","args":{"tab_id":"$tab.tab_id","max_chars":%d,"cursor":"$p1.result.more_cursor"}}`, readMaxCode),
		fmt.Sprintf(`{"call":"page_text","args":{"tab_id":"$tab.tab_id","max_chars":%d}}`, readMaxCode+1),
	})
	if len(f.Blocks) != 4 {
		t.Fatalf("%d blocks, want 4", len(f.Blocks))
	}
	got, _ := readPage(f.Blocks[1])["text"].(string)
	if got != want {
		t.Errorf("text of %d bytes differs from the %d bytes sent", len(got), len(want))
	}
	if n := utf8.RuneCountInString(got); n != readMaxCode || !utf8.ValidString(got) {
		t.Errorf("text has %d code points, valid %v", n, utf8.ValidString(got))
	}
	if cursor := readResult(f.Blocks[1])["more_cursor"]; cursor != strconv.Itoa(readMaxCode) {
		t.Errorf("more_cursor %v", cursor)
	}
	if code := f.Blocks[3]["code"]; code != string(proto.CodeBadArgs) {
		t.Errorf("max_chars over the cap: code %v, want %s", code, proto.CodeBadArgs)
	}
	frames := readToolFrames(f.Frames, "page_text")
	if len(frames) != 2 {
		t.Fatalf("%d page_text frames, want 2: the call over the cap must not leave the daemon", len(frames))
	}
	for i, want := range []map[string]string{
		{"max_chars": strconv.Itoa(readMaxCode)},
		{"max_chars": strconv.Itoa(readMaxCode), "cursor": strconv.Quote(strconv.Itoa(readMaxCode))},
	} {
		var args map[string]json.RawMessage
		if err := json.Unmarshal(frames[i].Args, &args); err != nil {
			t.Fatal(err)
		}
		for key, value := range want {
			if string(args[key]) != value {
				t.Errorf("frame %d: %s is %s, want %s", i, key, args[key], value)
			}
		}
	}
}

// readGoodBlock returns the block of a good tab call.
func readGoodBlock(tab int, page, result map[string]any) map[string]any {
	return map[string]any{"events": []any{}, "tab_id": float64(tab), "page": page, "result": result}
}

// readGoodFacts returns the good evidence of the minimal payload, and what it must
// fit.
func readGoodFacts() (readFacts, readWant) {
	w := readWantAt("/bin/client")
	path := w.Path
	line := func(tool string, cdp []string) readCall {
		head := audit.Head{ID: tool, Client: w.Name, ClientPath: path, Tool: tool}
		start, end := head, head
		start.Event, end.Event = audit.EventStart, audit.EventEnd
		return readCall{Start: audit.Start{Head: start}, End: &audit.End{Head: end, Code: audit.CodeOK, CDP: cdp}}
	}
	return readFacts{
		Blocks: []map[string]any{
			readGoodBlock(12, map[string]any{"untrusted": true, "url": "about:blank"}, map[string]any{}),
			readGoodBlock(12, map[string]any{"untrusted": true, "url": readURL}, map[string]any{"status": "complete", "method": "direct"}),
			readGoodBlock(12, map[string]any{"untrusted": true, "url": readURL, "text": readMarker}, map[string]any{}),
		},
		Frames: []proto.Envelope{
			{Type: proto.TypeEvent, Name: proto.EventHello, From: proto.FromDaemon, ClientName: w.Name, ClientPath: &path},
			{Type: proto.TypeRequest, Tool: "browser_status", Inner: new(true), Args: json.RawMessage(`{}`)},
			{Type: proto.TypeRequest, Tool: "tab_open", Args: json.RawMessage(`{}`)},
			{Type: proto.TypeRequest, Tool: "navigate", Args: json.RawMessage(`{"quiet_ms":` + readQuietMS + `,"tab_id":12,"url":"` + readURL + `"}`)},
			{Type: proto.TypeRequest, Tool: "page_text", Args: json.RawMessage(`{"tab_id":12}`)},
		},
		Audit: []readCall{line("tab_open", []string{}), line("navigate", []string{readNavCDP}), line("page_text", []string{readAXList})},
	}, w
}

// readGoodStatus returns a good browser_status block, and the host it names.
func readGoodStatus() (map[string]any, string) {
	const host = "mac"
	return map[string]any{
		"events": []any{},
		"browser": map[string]any{
			"name": readChromeName, "label": nil, "os": readChromeOS, "host": host, "profile": nil,
			"chrome_version": readChromeVersion,
		},
		"result": map[string]any{
			"paired": false, "protocol_version": float64(proto.ProtocolVersion), "extension_version": readExtVersion,
			"group": []any{}, "permissions": readPermissions,
		},
	}, host
}

// readGoodPair returns the good evidence of two clients.
func readGoodPair() readPair {
	side := func(tab int, url string) readSide {
		page := map[string]any{"untrusted": true, "url": url}
		text := map[string]any{"untrusted": true, "url": url, "text": readMarker}
		item := map[string]any{"tab_id": float64(tab), "page": page}
		return readSide{URL: url, Blocks: []map[string]any{
			readGoodBlock(tab, map[string]any{"untrusted": true, "url": "about:blank"}, map[string]any{}),
			readGoodBlock(tab, page, map[string]any{"status": "complete", "method": "direct"}),
			readGoodBlock(tab, text, map[string]any{}),
			{"events": []any{}, "result": map[string]any{"tabs": []any{item}}},
		}}
	}
	return readPair{
		A:          side(12, readURL+"?client=a"),
		B:          side(13, readURL+"?client=b"),
		Spy:        []proto.Envelope{{Type: proto.TypeEvent, Name: proto.EventHello, From: proto.FromHost}},
		OvertookBy: time.Millisecond,
	}
}

// TestChainReadChecksCatchBroken shows that the checks of the chain tests can fail,
// for each fault that the fake extension cannot make.
func TestChainReadChecksCatchBroken(t *testing.T) {
	t.Run("facts", func(t *testing.T) {
		f, w := readGoodFacts()
		if reasons := f.brokenReasons(w); len(reasons) != 0 {
			t.Fatalf("good facts: %q", reasons)
		}
		for _, tt := range []struct {
			name   string
			change func(f *readFacts)
			reason string
		}{
			{"cdp null", func(f *readFacts) { f.Audit[2].End.CDP = nil }, "page_text: cdp null want [" + readAXList + "]"},
			{"cdp null for an empty list", func(f *readFacts) { f.Audit[0].End.CDP = nil }, "tab_open: cdp null want []"},
			{"another cdp list", func(f *readFacts) { f.Audit[1].End.CDP = []string{"Page.reload"} }, "navigate: cdp [Page.reload]"},
			{"cdp key in the block", func(f *readFacts) { f.Blocks[2]["cdp"] = []any{} }, "top-level key cdp"},
			{"top-level text with a good page.text", func(f *readFacts) { f.Blocks[2]["text"] = "x" }, "top-level key text"},
			{"CDP name in result", func(f *readFacts) {
				f.Blocks[2]["result"] = map[string]any{"debug": readAXList}
			}, "block holds " + readAXList},
			{"no marker", func(f *readFacts) { readPage(f.Blocks[2])["text"] = "other" }, "page.text has no " + readMarker},
			{"no page", func(f *readFacts) { delete(f.Blocks[2], "page") }, "page_text: no page"},
			{"two tabs", func(f *readFacts) { f.Blocks[1]["tab_id"] = float64(13) }, "tab ids"},
			{"no tab id", func(f *readFacts) { delete(f.Blocks[0], "tab_id") }, "tab_open: tab_id"},
			{"wrong page.url", func(f *readFacts) { readPage(f.Blocks[1])["url"] = "http://other/" }, "navigate: page.url"},
			{"a missing block", func(f *readFacts) { f.Blocks = f.Blocks[:2] }, "2 blocks"},
			{"no start line", func(f *readFacts) { f.Audit[2].Start = audit.Start{} }, "page_text: no start line"},
			{"no end line", func(f *readFacts) { f.Audit[2].End = nil }, "page_text: no end line"},
			{"end code not ok", func(f *readFacts) { f.Audit[1].End.Code = "timeout" }, "navigate: end code timeout"},
			{"end of another client", func(f *readFacts) { f.Audit[1].End.Client = "other" }, "navigate: end client"},
			{"start of another path", func(f *readFacts) { f.Audit[1].Start.ClientPath = "/x" }, "navigate: start client"},
			{"a missing call", func(f *readFacts) { f.Audit = f.Audit[:2] }, "audit calls"},
			{"marker in the audit file", func(f *readFacts) { f.AuditText = readMarker }, "the audit file holds"},
			{"extra arg", func(f *readFacts) { f.Frames[4].Args = json.RawMessage(`{"max_chars":5,"tab_id":12}`) }, "page_text: args"},
			{"args on tab_open", func(f *readFacts) { f.Frames[2].Args = json.RawMessage(`{"url":"about:blank"}`) }, "tab_open: args"},
			{"no args", func(f *readFacts) { f.Frames[2].Args = nil }, "tab_open: args"},
			{"other url", func(f *readFacts) {
				f.Frames[3].Args = json.RawMessage(`{"quiet_ms":` + readQuietMS + `,"tab_id":12,"url":"http://other/"}`)
			}, "navigate: url"},
			{"no quiet_ms", func(f *readFacts) {
				f.Frames[3].Args = json.RawMessage(`{"tab_id":12,"url":"` + readURL + `"}`)
			}, "navigate: args"},
			{"other quiet_ms", func(f *readFacts) {
				f.Frames[3].Args = json.RawMessage(`{"quiet_ms":0,"tab_id":12,"url":"` + readURL + `"}`)
			}, "navigate: quiet_ms 0"},
			{"quiet_ms on page_text", func(f *readFacts) {
				f.Frames[4].Args = json.RawMessage(`{"quiet_ms":` + readQuietMS + `,"tab_id":12}`)
			}, "page_text: args"},
			{"frame repeated", func(f *readFacts) { f.Frames = append(f.Frames, f.Frames[4]) }, "page_text: 2 frames"},
			{"name of the probe in hello", func(f *readFacts) { f.Frames[0].ClientName = "lba-probe" }, "hello client_name"},
			{"empty client_path", func(f *readFacts) { f.Frames[0].ClientPath = new("") }, "hello client_path"},
			{"no client_path", func(f *readFacts) { f.Frames[0].ClientPath = nil }, "hello client_path"},
			{"no daemon hello", func(f *readFacts) { f.Frames = f.Frames[1:] }, "no daemon hello"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				f, w := readGoodFacts()
				tt.change(&f)
				if reasons := f.brokenReasons(w); len(reasons) != 1 || !strings.Contains(reasons[0], tt.reason) {
					t.Errorf("reasons %q, want one with %q", reasons, tt.reason)
				}
			})
		}
	})
	t.Run("status", func(t *testing.T) {
		block, host := readGoodStatus()
		if reasons := readStatusBroken(block, host); len(reasons) != 0 {
			t.Fatalf("good block: %q", reasons)
		}
		browser := func(block map[string]any) map[string]any { return block["browser"].(map[string]any) }
		for _, tt := range []struct {
			name   string
			change func(block map[string]any)
			reason string
		}{
			{"no_browser", func(b map[string]any) {
				maps.DeleteFunc(b, func(string, any) bool { return true })
				b["code"] = "no_browser"
			}, "code no_browser"},
			{"no permissions", func(b map[string]any) { delete(readResult(b), "permissions") }, "result.permissions"},
			{"browser_id in the block", func(b map[string]any) { readResult(b)["browser_id"] = "x" }, "browser_id"},
			{"wrong host", func(b map[string]any) { browser(b)["host"] = "other" }, "browser.host"},
			{"no extension version", func(b map[string]any) { delete(readResult(b), "extension_version") }, "result.extension_version"},
			{"major version only", func(b map[string]any) { browser(b)["chrome_version"] = "156" }, "browser.chrome_version"},
			{"paired", func(b map[string]any) { readResult(b)["paired"] = true }, "result.paired"},
			{"a label", func(b map[string]any) { browser(b)["label"] = "Work" }, "browser.label"},
			{"no profile key", func(b map[string]any) { delete(browser(b), "profile") }, "browser.profile"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				block, host := readGoodStatus()
				tt.change(block)
				if reasons := readStatusBroken(block, host); len(reasons) != 1 || !strings.Contains(reasons[0], tt.reason) {
					t.Errorf("reasons %q, want one with %q", reasons, tt.reason)
				}
			})
		}
	})
	t.Run("foreign", func(t *testing.T) {
		const own = float64(13)
		good := func() map[string]any {
			return map[string]any{"code": "unknown_tab", "message": "tab 12 is not in this client's agent tab set", "fix": "Call tab_open to get a new tab."}
		}
		if reasons := readForeignBroken(good(), readURL, own); len(reasons) != 0 {
			t.Fatalf("good block: %q", reasons)
		}
		for _, tt := range []struct {
			name   string
			change func(block map[string]any)
			reason string
		}{
			{"a success", func(b map[string]any) { delete(b, "code") }, "code <nil>"},
			{"no fix", func(b map[string]any) { delete(b, "fix") }, "names no tab_open"},
			{"URL of the other client", func(b map[string]any) { b["message"] = "tab shows " + readURL }, "the URL of the other client"},
			{"tab of the caller", func(b map[string]any) { b["message"] = "you have tab 13" }, "tab 13 of the caller"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				block := good()
				tt.change(block)
				if reasons := readForeignBroken(block, readURL, own); len(reasons) != 1 || !strings.Contains(reasons[0], tt.reason) {
					t.Errorf("reasons %q, want one with %q", reasons, tt.reason)
				}
			})
		}
	})
	t.Run("pair", func(t *testing.T) {
		if reasons := readGoodPair().brokenReasons(readDelay); len(reasons) != 0 {
			t.Fatalf("good pair: %q", reasons)
		}
		for _, tt := range []struct {
			name   string
			change func(p *readPair)
			reason string
		}{
			{"swapped URLs", func(p *readPair) { p.A.URL, p.B.URL = p.B.URL, p.A.URL }, "page.url"},
			{"one tab id for both", func(p *readPair) {
				p.B.Blocks = readGoodPair().A.Blocks
				p.B.URL = p.A.URL
			}, "one tab id for both"},
			{"timeout on one side", func(p *readPair) {
				p.A.Blocks[2] = map[string]any{"code": string(proto.CodeTimeout)}
			}, "a: page_text: code timeout"},
			{"the tab of the other client listed", func(p *readPair) {
				tabs := readResult(p.B.Blocks[3])["tabs"].([]any)
				readResult(p.B.Blocks[3])["tabs"] = append(tabs, readResult(p.A.Blocks[3])["tabs"].([]any)...)
			}, "b: tab_list ids"},
			{"no marker", func(p *readPair) { delete(readPage(p.B.Blocks[2]), "text") }, "b: page_text: no " + readMarker},
			{"a missing block", func(p *readPair) { p.A.Blocks = p.A.Blocks[:3] }, "a: 3 blocks"},
			{"no overtake", func(p *readPair) { p.OvertookBy = readDelay }, "no overtake"},
			{"no second frame", func(p *readPair) { p.OvertookBy = 0 }, "no overtake"},
			{"a response on the spy", func(p *readPair) {
				p.Spy = append(p.Spy, proto.Envelope{Type: proto.TypeResponse, ID: "x"})
			}, "a response on the spy"},
			{"a spy with no host hello", func(p *readPair) { p.Spy = nil }, "the spy has no host hello"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				p := readGoodPair()
				tt.change(&p)
				reasons := p.brokenReasons(readDelay)
				if !slices.ContainsFunc(reasons, func(r string) bool { return strings.Contains(r, tt.reason) }) {
					t.Errorf("reasons %q, want one with %q", reasons, tt.reason)
				}
			})
		}
	})
}
