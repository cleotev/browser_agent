package fakeext

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	frameWait = 10 * time.Second
	client    = "4242"
	other     = "4343"
	// otherVersion is a protocol version that this build does not speak.
	otherVersion = proto.ProtocolVersion + 1
	// unscriptedTool is a tool of the spec with no default answer in the fake.
	unscriptedTool = "hand_over"
)

func repoPath(t *testing.T, elem ...string) string {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(append([]string{root}, elem...)...)
}

func resultsDir(t *testing.T) string {
	t.Helper()
	return repoPath(t, "schema", "fixtures", "valid", "results")
}

// resolved holds each schema that schemaFor has built. Tests run one at a time and
// peers read on the test goroutine, so it needs no lock.
var resolved = map[string]*jsonschema.Resolved{}

// schemaFor returns the root of messages.schema.json, or its $defs entry def.
func schemaFor(t *testing.T, def string) *jsonschema.Resolved {
	t.Helper()
	if rs := resolved[def]; rs != nil {
		return rs
	}
	dir := repoPath(t, "schema")
	load := func(u *url.URL) (*jsonschema.Schema, error) {
		data, err := os.ReadFile(filepath.Join(dir, path.Base(u.Path)))
		if err != nil {
			return nil, err
		}
		var s jsonschema.Schema
		return &s, json.Unmarshal(data, &s)
	}
	file, err := load(&url.URL{Path: "messages.schema.json"})
	if err != nil {
		t.Fatal(err)
	}
	ref := file.ID
	if def != "" {
		ref += "#/$defs/" + def
	}
	rs, err := (&jsonschema.Schema{Ref: ref}).Resolve(&jsonschema.ResolveOptions{Loader: load})
	if err != nil {
		t.Fatalf("resolve %q: %v", def, err)
	}
	resolved[def] = rs
	return rs
}

func validate(rs *jsonschema.Resolved, raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	return rs.Validate(v)
}

func newExt(t *testing.T, s *Script) *Ext {
	t.Helper()
	e, err := New(Config{Script: s, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func parse(t *testing.T, script string) *Script {
	t.Helper()
	s, err := ParseScript([]byte(script))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// peer plays the host on one net.Pipe link. Every frame that it reads must pass
// the messages schema, so each test also proves T-E47 for the frames it sees.
type peer struct {
	t      *testing.T
	ext    *Ext
	conn   net.Conn
	cancel context.CancelFunc
	served chan error
	ids    int
}

// connect opens one link and reads no frame.
func connect(t *testing.T, e *Ext) *peer {
	t.Helper()
	near, far := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	p := &peer{t: t, ext: e, conn: near, cancel: cancel, served: make(chan error, 1)}
	go func() { p.served <- e.Serve(ctx, far, far) }()
	t.Cleanup(p.close)
	return p
}

// start returns a new Ext on one link, past its hello.
func start(t *testing.T, script string) *peer {
	t.Helper()
	var s *Script
	if script != "" {
		s = parse(t, script)
	}
	p := connect(t, newExt(t, s))
	if s == nil || !s.NoHello {
		p.next()
	}
	return p
}

func (p *peer) close() {
	p.conn.Close()
	p.cancel()
	select {
	case <-p.served:
		p.served <- nil
	case <-time.After(frameWait):
		p.t.Error("Serve did not return")
	}
}

// end waits for Serve to return and gives its result.
func (p *peer) end() error {
	p.t.Helper()
	select {
	case err := <-p.served:
		p.served <- nil
		return err
	case <-time.After(frameWait):
		p.t.Fatal("Serve did not return")
		return nil
	}
}

func (p *peer) write(frame []byte) {
	p.t.Helper()
	if err := p.conn.SetWriteDeadline(time.Now().Add(frameWait)); err != nil {
		p.t.Fatal(err)
	}
	if _, err := p.conn.Write(frame); err != nil {
		p.t.Fatal(err)
	}
}

func (p *peer) sendEnv(env proto.Envelope) {
	p.t.Helper()
	body, err := proto.Encode(env)
	if err != nil {
		p.t.Fatal(err)
	}
	p.write(proto.AppendNative(nil, body))
}

func (p *peer) sendText(body string) {
	p.t.Helper()
	p.write(proto.AppendNative(nil, []byte(body)))
}

func (p *peer) id() string {
	p.ids++
	return fmt.Sprintf("id-%d", p.ids)
}

// request sends a request and returns its id.
func (p *peer) request(from, tool, args string) string {
	p.t.Helper()
	id := p.id()
	env, err := proto.NewRequest(id, tool, json.RawMessage(args))
	if err != nil {
		p.t.Fatal(err)
	}
	env.Client = from
	p.sendEnv(env)
	return id
}

func (p *peer) control(from, name string) string {
	p.t.Helper()
	id := p.id()
	env, err := proto.NewControl(id, name, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	env.Client = from
	p.sendEnv(env)
	return id
}

// frame reads one frame and checks it against the schema.
func (p *peer) frame() ([]byte, proto.Envelope) {
	p.t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(frameWait)); err != nil {
		p.t.Fatal(err)
	}
	raw, err := proto.ReadNative(p.conn)
	if err != nil {
		p.t.Fatalf("read frame: %v", err)
	}
	if err := validate(schemaFor(p.t, ""), raw); err != nil {
		p.t.Errorf("frame fails the schema: %v\n%.2000s", err, raw)
	}
	env, err := proto.Decode(raw)
	if err != nil {
		p.t.Fatal(err)
	}
	return raw, env
}

func (p *peer) next() proto.Envelope {
	p.t.Helper()
	_, env := p.frame()
	return env
}

// reply reads one frame and fails unless it is the response to id.
func (p *peer) reply(id string) proto.Envelope {
	p.t.Helper()
	env := p.next()
	if env.Type != proto.TypeResponse || env.ID != id {
		p.t.Fatalf("got %+v, want the response to %s", env, id)
	}
	return env
}

// call sends a request and reads its response.
func (p *peer) call(from, tool, args string) proto.Envelope {
	p.t.Helper()
	return p.reply(p.request(from, tool, args))
}

// okResult reads the result of a good response.
func okResult(t *testing.T, env proto.Envelope) map[string]any {
	t.Helper()
	if env.OK == nil || !*env.OK {
		t.Fatalf("response failed: %+v", env.Error)
	}
	m, err := decodeObject(env.Result)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func wantCode(t *testing.T, env proto.Envelope, code proto.ErrorCode) {
	t.Helper()
	if env.OK == nil || *env.OK || env.Error == nil {
		t.Fatalf("got %+v, want error %s", env, code)
	}
	if env.Error.Code != code {
		t.Errorf("code = %s, want %s", env.Error.Code, code)
	}
}

// barrier proves that no earlier frame is pending. The read loop answers in
// order, so a frame owed before this call would arrive first.
func (p *peer) barrier() {
	p.t.Helper()
	p.call("barrier", "tab_list", "{}")
}

// openTab opens one tab and returns its id.
func (p *peer) openTab(from string) int {
	p.t.Helper()
	id, ok := intOf(okResult(p.t, p.call(from, "tab_open", "{}"))["tab_id"])
	if !ok {
		p.t.Fatal("tab_open has no tab_id")
	}
	return id
}

func tabArgs(id int) string { return fmt.Sprintf(`{"tab_id":%d}`, id) }

func countRecords(recs []Record, match func(Record) bool) int {
	n := 0
	for _, r := range recs {
		if match(r) {
			n++
		}
	}
	return n
}

// T-E1
func TestHelloAtPortOpen(t *testing.T) {
	p := connect(t, newExt(t, nil))
	env := p.next()
	if env.Type != proto.TypeEvent || env.Name != proto.EventHello || env.From != proto.FromExtension {
		t.Fatalf("first frame = %+v", env)
	}
	if env.V != proto.ProtocolVersion || env.ProtocolVersion != proto.ProtocolVersion {
		t.Errorf("v = %d, protocol_version = %d", env.V, env.ProtocolVersion)
	}
	if env.BrowserID != "<uuid>" {
		t.Errorf("browser_id = %q", env.BrowserID)
	}
	if env.ExtensionVersion == nil || *env.ExtensionVersion != "0.1.0" {
		t.Errorf("extension_version = %v", env.ExtensionVersion)
	}
}

// T-E2
func TestHelloAndStatusShareBrowserID(t *testing.T) {
	for _, script := range []*Script{nil, {BrowserID: "browser-a", ExtensionVersion: "9.9.9"}} {
		p := connect(t, newExt(t, script))
		hello := p.next()
		result := okResult(t, p.call(client, "browser_status", "{}"))
		if result["browser_id"] != hello.BrowserID {
			t.Errorf("status %v, hello %q", result["browser_id"], hello.BrowserID)
		}
		if result["extension_version"] != *hello.ExtensionVersion {
			t.Errorf("status %v, hello %q", result["extension_version"], *hello.ExtensionVersion)
		}
		if script != nil && hello.BrowserID != script.BrowserID {
			t.Errorf("hello %q, script %q", hello.BrowserID, script.BrowserID)
		}
	}
}

// T-E3
func TestNoHello(t *testing.T) {
	p := start(t, `{"no_hello":true}`)
	id := p.request(client, "tab_list", "{}")
	p.reply(id) // A hello would arrive first.
}

// T-E4
func TestOtherVersionHello(t *testing.T) {
	p := connect(t, newExt(t, parse(t, fmt.Sprintf(`{"protocol_version":%d}`, otherVersion))))
	env := p.next()
	if env.V != otherVersion || env.ProtocolVersion != otherVersion {
		t.Errorf("v = %d, protocol_version = %d, want %d", env.V, env.ProtocolVersion, otherVersion)
	}
}

// T-E5
func TestVersionMismatchHasBothNumbers(t *testing.T) {
	p := start(t, fmt.Sprintf(`{"protocol_version":%d,"tools":{"navigate":[{"hold":true},{}]}}`, otherVersion))

	// v is ProtocolVersion, not the script's, so the mismatch answers and the held
	// reply stays queued.
	env := p.call(client, "navigate", `{"tab_id":12}`)
	wantCode(t, env, proto.CodeProtocolMismatch)
	for _, want := range []string{fmt.Sprint(proto.ProtocolVersion), fmt.Sprint(otherVersion)} {
		if !strings.Contains(env.Error.Message, want) {
			t.Errorf("message %q does not have %s", env.Error.Message, want)
		}
	}
	if want := "Ask the user to run the LBA install command again, then to start the MCP client again."; env.Error.Fix != want {
		t.Errorf("fix = %q, want %q", env.Error.Fix, want)
	}
	if env.V != otherVersion || env.Client != client {
		t.Errorf("v = %d, client = %q", env.V, env.Client)
	}

	req, err := proto.NewRequest(p.id(), "tab_list", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.V = proto.ProtocolVersion + 2
	p.sendEnv(req)
	env = p.reply(req.ID)
	wantCode(t, env, proto.CodeProtocolMismatch)
	if !strings.Contains(env.Error.Fix, "extension") {
		t.Errorf("fix %q does not name the older side", env.Error.Fix)
	}
	if got := len(p.ext.tools["navigate"]); got != 2 {
		t.Errorf("a mismatch moved the queue: %d replies left, want 2", got)
	}
}

// T-E6
func TestDaemonHelloRecordedNoAnswer(t *testing.T) {
	p := start(t, "")
	hello := fmt.Sprintf(`{"v":%[1]d,"type":"event","name":"hello","from":"daemon","client":"4242","protocol_version":%[1]d,"lba_version":"0.5.0","client_name":"claude-code","client_path":"/path","lists":{}}`, proto.ProtocolVersion)
	repeat := fmt.Sprintf(`{"v":%[1]d,"type":"event","name":"hello","from":"daemon","client":"4242","protocol_version":%[1]d,"lba_version":"0.5.0","client_name":"claude-code","client_path":"/path","lists":{},"label":"Work","profile_directory":"Profile 1","paired":true}`, proto.ProtocolVersion)
	p.sendText(hello)
	p.sendText(repeat)
	p.barrier()
	got := countRecords(p.ext.Records(), func(r Record) bool {
		return r.Env.Name == proto.EventHello && r.Env.From == proto.FromDaemon && r.Env.Client == client
	})
	if got != 2 {
		t.Errorf("daemon hello records = %d, want 2", got)
	}
}

// T-E7
func TestPingDefaultReply(t *testing.T) {
	p := start(t, "")
	id := p.control(client, proto.ControlPing)
	env := p.reply(id)
	if m := okResult(t, env); len(m) != 0 {
		t.Errorf("result = %v, want {}", m)
	}
	if env.Client != client {
		t.Errorf("client = %q", env.Client)
	}
}

// T-E8
func TestPingStopsThenResumes(t *testing.T) {
	p := start(t, `{"controls":{"ping":[{"hold":true},{"hold":true},{}]}}`)
	p.control(client, proto.ControlPing)
	p.control(client, proto.ControlPing)
	p.barrier()
	p.reply(p.control(client, proto.ControlPing))

	if err := p.ext.SetControl(proto.ControlPing, Reply{Hold: true}); err != nil {
		t.Fatal(err)
	}
	p.control(client, proto.ControlPing)
	p.barrier()
	if err := p.ext.SetControl(proto.ControlPing); err != nil {
		t.Fatal(err)
	}
	p.reply(p.control(client, proto.ControlPing))
}

// T-E9
func TestBindPromptRecordedAndEventSent(t *testing.T) {
	p := start(t, `{"browser_id":"browser-a","controls":{"bind_prompt":[{"events":[{"name":"bind_result","browser_id":"$browser_id","answer":"confirmed"}]}]}}`)
	id := p.id()
	p.sendText(fmt.Sprintf(`{"v":%d,"id":%q,"client":"4242","type":"control","name":"bind_prompt","args":{"browser_id":"browser-a","label":"Work","profile_directory":"Profile 1","client_name":"claude-code","client_path":"/path"}}`, proto.ProtocolVersion, id))
	okResult(t, p.reply(id))
	ev := p.next()
	if ev.Type != proto.TypeEvent || ev.Name != proto.EventBindResult || ev.BrowserID != "browser-a" || ev.Answer != proto.AnswerConfirmed {
		t.Errorf("event = %+v", ev)
	}
	rec, err := p.ext.Wait(context.Background(), func(r Record) bool { return r.Env.Name == proto.ControlBindPrompt })
	if err != nil {
		t.Fatal(err)
	}
	var args proto.BindPromptArgs
	if err := json.Unmarshal(rec.Env.Args, &args); err != nil {
		t.Fatal(err)
	}
	if args.ClientName != "claude-code" || args.ProfileDirectory != "Profile 1" {
		t.Errorf("args = %+v", args)
	}
}

// T-E10
func TestSetTabModeDefault(t *testing.T) {
	p := start(t, "")
	id := p.id()
	p.sendText(fmt.Sprintf(`{"v":%d,"id":%q,"client":"4242","type":"control","name":"set_tab_mode","args":{"tab_id":12,"mode":"ask_each","reason":"injection","match":"x"}}`, proto.ProtocolVersion, id))
	okResult(t, p.reply(id))
}

// T-E11
func TestControlScriptedError(t *testing.T) {
	p := start(t, `{"controls":{"bind_prompt":[{"error":{"code":"bind_declined","message":"no","fix":"Ask the user.","source":"user"}}]}}`)
	env := p.reply(p.control(client, proto.ControlBindPrompt))
	wantCode(t, env, proto.CodeBindDeclined)
	if env.Error.Source != proto.SourceUser {
		t.Errorf("source = %s", env.Error.Source)
	}
}

// T-E12
func TestUnknownControl(t *testing.T) {
	p := start(t, "")
	wantCode(t, p.reply(p.control(client, "nope")), proto.CodeCDPError)
}

// T-E13
func TestControlNoIDNoReply(t *testing.T) {
	p := start(t, "")
	p.sendText(fmt.Sprintf(`{"v":%d,"client":"4242","type":"control","name":"ping"}`, proto.ProtocolVersion))
	p.sendText(fmt.Sprintf(`{"v":%d,"client":"4242","type":"request","tool":"tab_list","args":{}}`, proto.ProtocolVersion))
	p.barrier()
	got := countRecords(p.ext.Records(), func(r Record) bool { return r.Env.ID == "" })
	if got != 2 {
		t.Errorf("records with no id = %d, want 2", got)
	}
}

// T-E14
func TestEachFixtureServed(t *testing.T) {
	p := start(t, "")
	tab := p.openTab(client)
	for _, step := range []struct{ tool, args string }{
		{"browser_status", "{}"},
		{"tab_list", "{}"},
		{"navigate", fmt.Sprintf(`{"tab_id":%d,"url":"http://127.0.0.1:8765/text.html"}`, tab)},
		{"page_text", tabArgs(tab)},
		{"read_page", tabArgs(tab)},
		{"find", fmt.Sprintf(`{"tab_id":%d,"query":"Press"}`, tab)},
		{"act", fmt.Sprintf(`{"tab_id":%d,"action":"click","ref":"e1"}`, tab)},
		{"screenshot", tabArgs(tab)},
		{"wait_for", fmt.Sprintf(`{"tab_id":%d,"until":"idle"}`, tab)},
		{"tab_open", "{}"},
		{"tab_close", tabArgs(tab)},
	} {
		t.Run(step.tool, func(t *testing.T) {
			env := p.call(client, step.tool, step.args)
			okResult(t, env)
			if err := validate(schemaFor(t, "result_"+step.tool), env.Result); err != nil {
				t.Errorf("result fails the schema: %v\n%s", err, env.Result)
			}
		})
	}
}

// The five tools of M2.1 answer from their fixtures, on the tab of the call and
// with the url that the fake has for that tab. T-E14 checks their schema.
func TestDefaultAnswersM21Tools(t *testing.T) {
	p := start(t, "")
	p.openTab(client)
	const url = "http://127.0.0.1:8765/hidden.html"
	tab, ok := intOf(okResult(t, p.call(client, "tab_open", fmt.Sprintf(`{"url":%q}`, url)))["tab_id"])
	if !ok || tab == firstTabID {
		t.Fatalf("tab_id = %d, %v, want an id that is not the one of the fixtures", tab, ok)
	}
	for _, step := range []struct{ tool, args string }{
		{"read_page", tabArgs(tab)},
		{"find", fmt.Sprintf(`{"tab_id":%d,"query":"Press"}`, tab)},
		{"act", fmt.Sprintf(`{"tab_id":%d,"action":"click","ref":"e1"}`, tab)},
		{"screenshot", tabArgs(tab)},
		{"wait_for", fmt.Sprintf(`{"tab_id":%d,"until":"idle"}`, tab)},
	} {
		got := okResult(t, p.call(client, step.tool, step.args))
		if id, _ := intOf(got["tab_id"]); id != tab {
			t.Errorf("%s: tab_id = %v, want %d", step.tool, got["tab_id"], tab)
		}
		if header, _ := pageOf(got); header.url != url {
			t.Errorf("%s: page.url = %q, want %q", step.tool, header.url, url)
		}
		raw, err := loadFixture(resultsDir(t), step.tool)
		if err != nil {
			t.Fatal(err)
		}
		if want := mustObject(raw)["result"]; !reflect.DeepEqual(got["result"], want) {
			t.Errorf("%s: result = %v, want %v", step.tool, got["result"], want)
		}
	}
}

// T-E15
func TestInnerBrowserStatus(t *testing.T) {
	p := start(t, `{"browser_id":"browser-a"}`)
	id := p.id()
	p.sendText(fmt.Sprintf(`{"v":%d,"id":%q,"client":"4242","type":"request","tool":"browser_status","args":{},"inner":true}`, proto.ProtocolVersion, id))
	result := okResult(t, p.reply(id))
	for key, want := range map[string]string{"browser_id": "browser-a", "name": "Google Chrome", "os": "macOS", "chrome_version": "156.0.8078.80"} {
		if result[key] != want {
			t.Errorf("%s = %v, want %s", key, result[key], want)
		}
	}
}

// T-E16
func TestCDPListSent(t *testing.T) {
	p := start(t, `{"tools":{"tab_list":[{"cdp":["Page.navigate"]},{"cdp":[]}]}}`)
	if got := p.call(client, "tab_list", "{}").CDP; !slices.Equal(got, []string{"Page.navigate"}) {
		t.Errorf("cdp = %v", got)
	}
	p.request(client, "tab_list", "{}")
	if raw, _ := p.frame(); !strings.Contains(string(raw), `"cdp":[]`) {
		t.Errorf("scripted empty list is lost: %s", raw)
	}
}

// T-E17
func TestCDPAbsentByDefault(t *testing.T) {
	p := start(t, "")
	p.request(client, "tab_list", "{}")
	if raw, _ := p.frame(); strings.Contains(string(raw), `"cdp"`) {
		t.Errorf("frame has cdp: %s", raw)
	}
	p.request(client, unscriptedTool, "{}")
	if raw, _ := p.frame(); strings.Contains(string(raw), `"cdp"`) {
		t.Errorf("frame has cdp: %s", raw)
	}
}

// T-E18
func TestScriptedError(t *testing.T) {
	p := start(t, `{"tools":{"navigate":[{"cdp":["Page.navigate"],"error":{"code":"navigate_failed","message":"net::ERR_ABORTED","fix":"Check the URL.","source":"builtin"}}]}}`)
	tab := p.openTab(client)
	env := p.call(client, "navigate", tabArgs(tab))
	wantCode(t, env, proto.CodeNavigateFailed)
	want := proto.Error{Code: proto.CodeNavigateFailed, Message: "net::ERR_ABORTED", Fix: "Check the URL.", Source: proto.SourceBuiltin}
	if *env.Error != want {
		t.Errorf("error = %+v", *env.Error)
	}
	if !slices.Equal(env.CDP, []string{"Page.navigate"}) {
		t.Errorf("cdp = %v", env.CDP)
	}
}

// T-E19
func TestRepliesInOrderLastRepeats(t *testing.T) {
	p := start(t, `{"tools":{"tab_list":[{"result":{"n":1}},{"result":{"n":2}}]}}`)
	for i, want := range []string{"1", "2", "2", "2"} {
		if got := okResult(t, p.call(client, "tab_list", "{}"))["n"]; got != json.Number(want) {
			t.Errorf("call %d: n = %v, want %s", i, got, want)
		}
	}
	if err := p.ext.SetTool("tab_list"); err != nil {
		t.Fatal(err)
	}
	if got := okResult(t, p.call(client, "tab_list", "{}")); got["n"] != nil {
		t.Errorf("default not restored: %v", got)
	}
}

// T-E20
func TestInlineResult(t *testing.T) {
	want := `{"tab_id":99,"page":{"untrusted":true,"url":"http://a/<b>&","title":"T"},"result":{"status":"complete","method":"history"}}`
	p := start(t, `{"tools":{"navigate":[{"result":`+want+`}]}}`)
	tab := p.openTab(client)
	env := p.call(client, "navigate", tabArgs(tab))
	var got, exp any
	if err := json.Unmarshal(env.Result, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &exp); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, exp) {
		t.Errorf("result = %s", env.Result)
	}
	if !strings.Contains(string(env.Result), "<b>&") {
		t.Errorf("result has an HTML escape: %s", env.Result)
	}
}

// T-E21
func TestEmptyTextPatch(t *testing.T) {
	p := start(t, `{"tools":{"page_text":[{"patch":{"page":{"text":""}}}]}}`)
	tab := p.openTab(client)
	env := p.call(client, "page_text", tabArgs(tab))
	if err := validate(schemaFor(t, "result_page_text"), env.Result); err != nil {
		t.Errorf("result fails the schema: %v", err)
	}
	m := okResult(t, env)
	if text, ok := m["page"].(map[string]any)["text"]; !ok || text != "" {
		t.Errorf("text = %v, %v", text, ok)
	}
}

// T-E22
func TestDelayKeepsOrder(t *testing.T) {
	t.Run("one tab", func(t *testing.T) {
		const delay = 50 * time.Millisecond
		p := start(t, `{"tools":{"navigate":[{"delay":"50ms","events":[{"name":"group_lost","client":"$client","tab_ids":"$tabs"}]},{}]}}`)
		tab := p.openTab(client)
		begin := time.Now()
		first := p.request(client, "navigate", tabArgs(tab))
		second := p.request(client, "navigate", tabArgs(tab))
		p.reply(first)
		if d := time.Since(begin); d < delay {
			t.Errorf("reply came after %v, want at least %v", d, delay)
		}
		if ev := p.next(); ev.Name != proto.EventGroupLost {
			t.Errorf("after the reply: %+v", ev)
		}
		p.reply(second)
	})
	t.Run("reads go on", func(t *testing.T) {
		p := start(t, `{"tools":{"navigate":[{"delay":"1h"}]}}`)
		tab := p.openTab(client)
		p.request(client, "navigate", tabArgs(tab))
		p.reply(p.control(client, proto.ControlPing))
	})
}

// T-E23
func TestHoldNoReply(t *testing.T) {
	p := start(t, `{"tools":{"navigate":[{"hold":true},{}]}}`)
	tab := p.openTab(client)
	held := p.request(client, "navigate", tabArgs(tab))
	p.barrier()
	if _, err := p.ext.Wait(context.Background(), func(r Record) bool { return r.Env.ID == held }); err != nil {
		t.Error(err)
	}
	okResult(t, p.call(client, "navigate", tabArgs(tab)))
}

// T-E24
func TestResponseCopiesClient(t *testing.T) {
	p := start(t, `{"tools":{"navigate":[{"error":{"code":"timeout","message":"m","fix":"f","source":"builtin"}}]}}`)
	tab := p.openTab(client)
	for _, env := range []proto.Envelope{
		p.call(client, "tab_list", "{}"),
		p.call(client, "navigate", tabArgs(tab)),
		p.call(client, "navigate", tabArgs(tab+100)),
		p.reply(p.control(client, proto.ControlPing)),
	} {
		if env.Client != client {
			t.Errorf("client = %q in %+v", env.Client, env)
		}
	}
}

// T-E25
func TestUnscriptedTool(t *testing.T) {
	p := start(t, "")
	id := p.request(client, unscriptedTool, "{}")
	wantCode(t, p.reply(id), proto.CodeCDPError)
	got := countRecords(p.ext.Records(), func(r Record) bool { return r.Env.ID == id && r.Env.Tool == unscriptedTool })
	if got != 1 {
		t.Errorf("records = %d, want 1", got)
	}
}

// T-E26
func TestBrowserLaunchNeverAnswered(t *testing.T) {
	p := start(t, "")
	p.request(client, "browser_launch", "{}")
	raw, env := p.frame()
	wantCode(t, env, proto.CodeCDPError)
	if strings.Contains(string(raw), `"started"`) {
		t.Errorf("frame has a launch result: %s", raw)
	}
	if _, ok := p.ext.fixtures["browser_launch"]; ok {
		t.Error("browser_launch fixture is loaded")
	}
}

// T-E27
func TestTabOpenDistinctIDs(t *testing.T) {
	p := start(t, "")
	a, b, c := p.openTab(client), p.openTab(client), p.openTab(other)
	if a != 12 || b != 13 || c != 14 {
		t.Errorf("ids = %d %d %d", a, b, c)
	}
	if got := p.ext.Tabs(client); !slices.Equal(got, []int{12, 13}) {
		t.Errorf("Tabs = %v", got)
	}
	url := "http://127.0.0.1:8765/text.html"
	m := okResult(t, p.call(client, "tab_open", fmt.Sprintf(`{"url":%q}`, url)))
	if got := m["page"].(map[string]any)["url"]; got != url {
		t.Errorf("page.url = %v", got)
	}
}

// T-E28
func TestOtherClientsTabUnknown(t *testing.T) {
	p := start(t, "")
	tab := p.openTab(client)
	env := p.call(other, "page_text", tabArgs(tab))
	wantCode(t, env, proto.CodeUnknownTab)
	if env.Client != other {
		t.Errorf("client = %q", env.Client)
	}
	okResult(t, p.call(client, "page_text", tabArgs(tab)))
}

// T-E29
func TestLinkCloseClearsTabsKeepsRecords(t *testing.T) {
	p := start(t, "")
	tab := p.openTab(client)
	before := len(p.ext.Records())
	if before == 0 {
		t.Fatal("no records")
	}
	p.ext.CloseLink()
	if err := p.end(); err != nil {
		t.Fatal(err)
	}
	if got := p.ext.Tabs(client); len(got) != 0 {
		t.Errorf("Tabs = %v", got)
	}
	if got := len(p.ext.Records()); got != before {
		t.Errorf("records = %d, want %d", got, before)
	}

	q := connect(t, p.ext)
	q.next()
	env := q.call(client, "page_text", tabArgs(tab))
	wantCode(t, env, proto.CodeUnknownTab)
	if !strings.Contains(env.Error.Fix, "tab_open") {
		t.Errorf("fix = %q", env.Error.Fix)
	}
	if id := q.openTab(client); id <= tab {
		t.Errorf("new id %d reuses an old id, %d", id, tab)
	}
	recs := q.ext.Records()
	if last := recs[len(recs)-1]; last.Link != 2 || recs[0].Link != 1 {
		t.Errorf("links: first %d, last %d", recs[0].Link, last.Link)
	}
}

// T-E30
func TestClientGoneDropsOnlyThatSet(t *testing.T) {
	p := start(t, "")
	gone, kept := p.openTab(client), p.openTab(other)
	p.sendText(fmt.Sprintf(`{"v":%d,"type":"event","name":"client_gone","client":"4242"}`, proto.ProtocolVersion))
	p.barrier()
	if got := p.ext.Tabs(client); len(got) != 0 {
		t.Errorf("gone client Tabs = %v", got)
	}
	if got := p.ext.Tabs(other); !slices.Equal(got, []int{kept}) {
		t.Errorf("other Tabs = %v", got)
	}
	wantCode(t, p.call(client, "page_text", tabArgs(gone)), proto.CodeUnknownTab)
}

// T-E31
func TestTabCloseThenUnknown(t *testing.T) {
	p := start(t, "")
	tab := p.openTab(client)
	m := okResult(t, p.call(client, "tab_close", tabArgs(tab)))
	if id, _ := intOf(m["tab_id"]); id != tab {
		t.Errorf("tab_id = %v", m["tab_id"])
	}
	wantCode(t, p.call(client, "tab_close", tabArgs(tab)), proto.CodeUnknownTab)
	if got := p.ext.Tabs(client); len(got) != 0 {
		t.Errorf("Tabs = %v", got)
	}
}

// T-E32
func TestTabListFromSet(t *testing.T) {
	p := start(t, "")
	tabs := func(from string) []any {
		return okResult(t, p.call(from, "tab_list", "{}"))["result"].(map[string]any)["tabs"].([]any)
	}
	if got := tabs(client); len(got) != 0 {
		t.Errorf("empty set: %v", got)
	}
	a := p.openTab(client)
	url := "http://127.0.0.1:8765/text.html"
	if got := p.call(client, "tab_open", fmt.Sprintf(`{"url":%q}`, url)); got.OK == nil || !*got.OK {
		t.Fatal("tab_open failed")
	}
	p.openTab(other)
	got := tabs(client)
	if len(got) != 2 {
		t.Fatalf("tabs = %v", got)
	}
	first := got[0].(map[string]any)
	if id, _ := intOf(first["tab_id"]); id != a {
		t.Errorf("tab_id = %v", first["tab_id"])
	}
	if got := got[1].(map[string]any)["page"].(map[string]any)["url"]; got != url {
		t.Errorf("url = %v", got)
	}
	env := p.call(client, "tab_list", "{}")
	if err := validate(schemaFor(t, "result_tab_list"), env.Result); err != nil {
		t.Error(err)
	}
}

// T-E33
func TestNavigateUpdatesURL(t *testing.T) {
	p := start(t, `{"tools":{"navigate":[{"patch":{"page":{"title":"LBA hidden"}}}]}}`)
	tab := p.openTab(client)
	url := "http://127.0.0.1:8765/hidden.html"
	m := okResult(t, p.call(client, "navigate", fmt.Sprintf(`{"tab_id":%d,"url":%q}`, tab, url)))
	if id, _ := intOf(m["tab_id"]); id != tab {
		t.Errorf("tab_id = %v", m["tab_id"])
	}
	if got := m["page"].(map[string]any)["url"]; got != url {
		t.Errorf("navigate url = %v", got)
	}
	text := okResult(t, p.call(client, "page_text", tabArgs(tab)))
	if got := text["page"].(map[string]any)["url"]; got != url {
		t.Errorf("page_text url = %v", got)
	}
	list := okResult(t, p.call(client, "tab_list", "{}"))["result"].(map[string]any)["tabs"].([]any)
	page := list[0].(map[string]any)["page"].(map[string]any)
	if page["url"] != url || page["title"] != "LBA hidden" {
		t.Errorf("tab_list page = %v", page)
	}
}

// T-E34
func TestDropTabs(t *testing.T) {
	p := start(t, "")
	a, b, c := p.openTab(client), p.openTab(client), p.openTab(client)
	p.ext.DropTabs(client, b)
	if got := p.ext.Tabs(client); !slices.Equal(got, []int{a, c}) {
		t.Errorf("Tabs = %v", got)
	}
	wantCode(t, p.call(client, "navigate", tabArgs(b)), proto.CodeUnknownTab)
	p.ext.DropTabs(client)
	if got := p.ext.Tabs(client); len(got) != 0 {
		t.Errorf("Tabs = %v", got)
	}
}

func TestDropTabsLeavesOtherClientsHeader(t *testing.T) {
	p := start(t, "")
	tab := p.openTab(other)
	const url = "http://127.0.0.1:8765/hidden.html"
	p.call(other, "navigate", fmt.Sprintf(`{"tab_id":%d,"url":%q}`, tab, url))
	p.ext.DropTabs(client, tab)
	resp := p.call(other, "tab_list", "{}")
	if !strings.Contains(string(resp.Result), url) {
		t.Errorf("tab_list = %s", resp.Result)
	}
}

// T-E35
func TestEventPlaceholders(t *testing.T) {
	p := start(t, `{"browser_id":"browser-a","tools":{"page_text":[{"events":[
		{"name":"debugger_detached","client":"$client","tab_ids":"$tabs","reason":"canceled_by_user"},
		{"name":"captcha_detected","client":"$client","tab_id":"$tab"},
		{"name":"bind_result","browser_id":"$browser_id","answer":"declined"}
	]}]}}`)
	a, b := p.openTab(client), p.openTab(client)
	p.call(client, "page_text", tabArgs(a))

	ev := p.next()
	if ev.Client != client || !slices.Equal(ev.TabIDs, []int{a, b}) || ev.V != proto.ProtocolVersion {
		t.Errorf("debugger_detached = %+v", ev)
	}
	if ev = p.next(); ev.TabID == nil || *ev.TabID != b {
		t.Errorf("captcha_detected = %+v", ev)
	}
	if ev = p.next(); ev.BrowserID != "browser-a" || ev.Client != "" {
		t.Errorf("bind_result = %+v", ev)
	}

	if err := p.ext.Send(client, json.RawMessage(`{"name":"group_lost","tab_ids":[12]}`)); err != nil {
		t.Fatal(err)
	}
	if ev = p.next(); ev.Name != proto.EventGroupLost || ev.Client != client {
		t.Errorf("Send = %+v", ev)
	}
	if err := p.ext.Send("", json.RawMessage(`{"name":"bind_pick","browser_id":"$browser_id","profile_directory":"Profile 1","label":"Work"}`)); err != nil {
		t.Fatal(err)
	}
	if ev = p.next(); ev.Client != "" {
		t.Errorf("Send with no client = %+v", ev)
	}
	if err := p.ext.Send(other, json.RawMessage(`{"name":"debugger_detached","client":"$client","tab_ids":"$tabs","reason":"target_closed"}`)); err == nil {
		t.Error("Send with an empty set took $tabs")
	}
	if err := p.ext.Send(client, json.RawMessage(`{"client":"$client"}`)); err == nil {
		t.Error("Send took an event with no name")
	}
}

// TestSendBindPickHasNoClient shows that a bind_pick sent for a client gets no
// client key, because the schema forbids it and the host sends an event with no
// client to every daemon (spec 17.3, Profile pick, item 3). p.frame checks each
// frame against the schema.
func TestSendBindPickHasNoClient(t *testing.T) {
	p := start(t, `{"browser_id":"browser-a"}`)
	if err := p.ext.Send(client, json.RawMessage(`{"name":"bind_pick","browser_id":"$browser_id","profile_directory":"Profile 1","label":"Work-2"}`)); err != nil {
		t.Fatal(err)
	}
	raw, ev := p.frame()
	fields, err := decodeObject(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["client"]; ok {
		t.Errorf("bind_pick has a client key: %s", raw)
	}
	if ev.Name != proto.EventBindPick || ev.BrowserID != "browser-a" {
		t.Errorf("bind_pick = %s", raw)
	}
	if err := p.ext.Send(client, json.RawMessage(`{"name":"group_lost","tab_ids":[12]}`)); err != nil {
		t.Fatal(err)
	}
	if ev := p.next(); ev.Name != proto.EventGroupLost || ev.Client != client {
		t.Errorf("group_lost = %+v, want client %s", ev, client)
	}
}

// tab_ids [] fails the schema, so an event with no tabs must not go out.
func TestScriptEventWithNoTabsNotSent(t *testing.T) {
	p := start(t, `{"tools":{"tab_list":[{"events":[{"name":"debugger_detached","client":"$client","tab_ids":"$tabs","reason":"target_closed"}]}]}}`)
	p.call(client, "tab_list", "{}")
	if err := p.ext.SetTool("tab_list"); err != nil {
		t.Fatal(err)
	}
	p.barrier()
}

// T-E36
func TestSendNoLink(t *testing.T) {
	e := newExt(t, nil)
	if err := e.Send(client, json.RawMessage(`{"name":"group_lost","tab_ids":[12]}`)); !errors.Is(err, ErrNoLink) {
		t.Errorf("err = %v", err)
	}
}

// T-E37
func TestConcurrentSendNoInterleave(t *testing.T) {
	p := start(t, "")
	const senders, each = 8, 50
	sender := func(s int) string { return fmt.Sprint(s, strings.Repeat("x", 512)) } // Long, so a split write would show.
	var wg sync.WaitGroup
	for s := range senders {
		wg.Go(func() {
			for range each {
				if err := p.ext.Send(sender(s), json.RawMessage(`{"name":"group_lost","tab_ids":[12]}`)); err != nil {
					t.Error(err)
				}
			}
		})
	}
	counts := map[string]int{}
	for range senders * each {
		counts[p.next().Client]++
	}
	wg.Wait()
	for s := range senders {
		if got := counts[sender(s)]; got != each {
			t.Errorf("sender %d: %d frames", s, got)
		}
	}
}

// T-E38
func TestFrameTooLarge(t *testing.T) {
	p := start(t, "")
	p.write(binary.NativeEndian.AppendUint32(nil, proto.MaxNativeRead+1))
	if err := p.end(); !errors.Is(err, proto.ErrFrameTooLarge) {
		t.Errorf("err = %v", err)
	}
}

// T-E39
func TestTruncatedFrame(t *testing.T) {
	p := start(t, "")
	p.write(append(binary.NativeEndian.AppendUint32(nil, 100), "abc"...))
	p.conn.Close()
	if err := p.end(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("err = %v", err)
	}
}

// T-E40
func TestZeroLengthFrameKeepsSync(t *testing.T) {
	p := start(t, "")
	p.write(binary.NativeEndian.AppendUint32(nil, 0))
	p.reply(p.control(client, proto.ControlPing))
	got := countRecords(p.ext.Records(), func(r Record) bool { return errors.Is(r.Err, proto.ErrEmptyMessage) })
	if got != 1 {
		t.Errorf("empty frame records = %d, want 1", got)
	}
}

// T-E41
func TestBadJSONRecorded(t *testing.T) {
	p := start(t, "")
	p.sendText("not json")
	p.sendText("{}")
	p.reply(p.control(client, proto.ControlPing))
	recs := p.ext.Records()
	if recs[0].Err == nil || string(recs[0].Raw) != "not json" {
		t.Errorf("record 0 = %+v", recs[0])
	}
	if !errors.Is(recs[1].Err, proto.ErrBadEnvelope) {
		t.Errorf("record 1 = %+v", recs[1])
	}
}

// T-E42
func TestPeerClosed(t *testing.T) {
	p := start(t, "")
	p.openTab(client)
	p.conn.Close()
	if err := p.end(); err != nil {
		t.Errorf("err = %v", err)
	}
	if got := p.ext.Tabs(client); len(got) != 0 {
		t.Errorf("Tabs = %v", got)
	}
}

// T-E43
func TestSecondServeRefused(t *testing.T) {
	p := start(t, "")
	tab := p.openTab(client)
	near, far := net.Pipe()
	defer near.Close()
	defer far.Close()
	if err := p.ext.Serve(context.Background(), far, far); !errors.Is(err, ErrLinkOpen) {
		t.Fatalf("err = %v", err)
	}
	if err := p.ext.ServeHost(context.Background(), "/nonexistent"); !errors.Is(err, ErrLinkOpen) {
		t.Fatalf("ServeHost err = %v", err)
	}
	okResult(t, p.call(client, "page_text", tabArgs(tab))) // The first link and its set stay.
}

// T-E44
func TestContextEndsServe(t *testing.T) {
	p := start(t, "")
	p.cancel()
	if err := p.end(); err != nil {
		t.Errorf("err = %v", err)
	}
	if _, err := proto.ReadNative(p.conn); !errors.Is(err, io.EOF) {
		t.Errorf("read after the end: %v, want EOF: Serve must close the pipe", err)
	}
}

// T-E45
func TestDelayedReplyDroppedAfterLinkClose(t *testing.T) {
	p := start(t, `{"tools":{"tab_list":[{"delay":"100ms"}]}}`)
	p.request(client, "tab_list", "{}")
	p.ext.CloseLink()
	if err := p.end(); err != nil {
		t.Fatal(err)
	}
	if err := p.ext.SetTool("tab_list"); err != nil {
		t.Fatal(err)
	}

	q := connect(t, p.ext)
	q.next()
	q.barrier()
	// The negative needs a real wait: the delay of the old reply must pass.
	if err := q.conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var timeout net.Error
	if raw, err := proto.ReadNative(q.conn); !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Errorf("read = %s, %v, want a timeout", raw, err)
	}
}

// T-E46
func TestLargeInlineResult(t *testing.T) {
	const size = 3 << 19 // 1.5 MiB.
	text := strings.Repeat("a", size)
	result, err := json.Marshal(map[string]any{
		"tab_id": 12,
		"page":   map[string]any{"untrusted": true, "url": "u", "title": "t", "text": text},
		"result": map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := newExt(t, nil)
	if err := e.SetTool("page_text", Reply{Result: result}); err != nil {
		t.Fatal(err)
	}
	p := connect(t, e)
	p.next()
	tab := p.openTab(client)
	p.request(client, "page_text", tabArgs(tab))
	raw, env := p.frame()
	if len(raw) <= proto.MaxNativeWrite {
		t.Errorf("frame is %d bytes, want over %d", len(raw), proto.MaxNativeWrite)
	}
	got := okResult(t, env)["page"].(map[string]any)["text"]
	if got != text {
		t.Errorf("text changed, %d bytes", len(got.(string)))
	}
}

// T-E47
func TestAllFramesMatchSchema(t *testing.T) {
	rs := schemaFor(t, "")
	if err := validate(rs, []byte(`{"type":"event","name":"group_lost","client":"4242","tab_ids":[12]}`)); err == nil {
		t.Fatal("the validator took a frame with no v")
	}

	p := connect(t, newExt(t, parse(t, `{"browser_id":"browser-a","tools":{
		"navigate":[{"cdp":["Page.navigate"]},{"cdp":["Page.navigate"],"error":{"code":"navigate_failed","message":"m","fix":"f","source":"builtin"}}],
		"page_text":[{"cdp":["Accessibility.getFullAXTree"],"patch":{"page":{"text":""}},"events":[
			{"name":"debugger_detached","client":"$client","tab_ids":"$tabs","reason":"canceled_by_user"},
			{"name":"captcha_detected","client":"$client","tab_id":"$tab"},
			{"name":"user_done","client":"$client","tab_id":"$tab"},
			{"name":"download_pending","client":"$client","tab_id":"$tab"},
			{"name":"download_done","client":"$client","tab_id":"$tab","answer":"allowed"},
			{"name":"group_lost","client":"$client","tab_ids":"$tabs"}
		]}]},
		"controls":{"bind_prompt":[{"events":[{"name":"bind_result","browser_id":"$browser_id","answer":"confirmed"}]}]}}`)))
	frames := 0
	read := func() proto.Envelope { frames++; return p.next() }
	read() // hello
	tab := p.openTab(client)
	frames++
	for _, step := range []struct{ tool, args string }{
		{"browser_status", "{}"},
		{"tab_list", "{}"},
		{"navigate", tabArgs(tab)},
		{"navigate", tabArgs(tab)},
		{"tab_open", `{"url":"http://127.0.0.1:8765/slow.html"}`},
		{"tab_close", tabArgs(tab)},
		{"tab_close", tabArgs(tab)}, // unknown_tab
		{unscriptedTool, "{}"},      // cdp_error
		{"browser_launch", "{}"},    // cdp_error
	} {
		p.request(client, step.tool, step.args)
		read()
	}
	tab = p.ext.Tabs(client)[0]
	p.request(client, "page_text", tabArgs(tab))
	for range 7 {
		read()
	}
	for _, name := range []string{proto.ControlPing, proto.ControlBindPrompt, "nope"} {
		p.control(client, name)
		read()
	}
	read() // bind_result
	req, err := proto.NewRequest(p.id(), "tab_list", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.V = 9
	p.sendEnv(req)
	wantCode(t, read(), proto.CodeProtocolMismatch)
	t.Logf("%d frames checked", frames)
}

// The answers of spec 17.3 reach the wire with their page and masked. frame checks
// each one against the schema.
func TestSpecAnswers(t *testing.T) {
	prompt := "ada"
	for _, tt := range []struct {
		name  string
		reply Reply
		code  proto.ErrorCode
		want  func(proto.Envelope) bool
	}{
		{"covered", Covered("dialog", "Cookie banner"), proto.CodeCovered, func(e proto.Envelope) bool {
			return e.Page != nil && e.Page.Dialog == nil && e.Page.Cover != nil &&
				*e.Page.Cover == proto.PageCover{Role: "dialog", Name: "Cookie banner"} && e.Masked == nil
		}},
		{"dialog_open", DialogOpen(proto.DialogPrompt, "Your name?", &prompt), proto.CodeDialogOpen, func(e proto.Envelope) bool {
			d := e.Page.Dialog
			return e.Page.Cover == nil && d != nil && d.Type == proto.DialogPrompt && d.Message == "Your name?" &&
				d.DefaultPrompt != nil && *d.DefaultPrompt == prompt
		}},
		{"stopped", Stopped(), proto.CodeStopped, func(e proto.Envelope) bool {
			return e.Page == nil && e.Masked == nil && e.Error.Message == "The user stopped the agent." &&
				e.Error.Fix == "The user stopped the agent. Wait until the user resumes it in the side panel."
		}},
		{"masked type", MaskedType(), proto.CodeUseTypeSecret, func(e proto.Envelope) bool {
			return e.Page == nil && e.Masked != nil && *e.Masked
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := start(t, "")
			if err := p.ext.SetTool("act", tt.reply); err != nil {
				t.Fatal(err)
			}
			tab := p.openTab(client)
			p.request(client, "act", tabArgs(tab))
			raw, env := p.frame()
			wantCode(t, env, tt.code)
			if !tt.want(env) {
				t.Errorf("response = %s", raw)
			}
		})
	}
	t.Run("masked on a success", func(t *testing.T) {
		p := start(t, `{"tools":{"navigate":[{"masked":false}]}}`)
		tab := p.openTab(client)
		if env := p.call(client, "navigate", tabArgs(tab)); env.Masked == nil || *env.Masked {
			t.Errorf("masked = %v, want false", env.Masked)
		}
	})
}

// GroupLost names the tabs of the client, and the fake takes them out of its set,
// as the extension does, so a later call on one gets unknown_tab.
func TestGroupLostDropsTabs(t *testing.T) {
	p := start(t, "")
	a, b := p.openTab(client), p.openTab(client)
	o := p.openTab(other)
	if err := p.ext.Send(client, GroupLost(a)); err != nil {
		t.Fatal(err)
	}
	if ev := p.next(); ev.Name != proto.EventGroupLost || ev.Client != client || !slices.Equal(ev.TabIDs, []int{a}) {
		t.Errorf("group_lost = %+v", ev)
	}
	if got := p.ext.Tabs(client); !slices.Equal(got, []int{b}) {
		t.Errorf("tabs = %v, want [%d]", got, b)
	}
	wantCode(t, p.call(client, "navigate", tabArgs(a)), proto.CodeUnknownTab)

	if err := p.ext.Send(client, GroupLost()); err != nil {
		t.Fatal(err)
	}
	if ev := p.next(); !slices.Equal(ev.TabIDs, []int{b}) {
		t.Errorf("group_lost with no ids = %+v, want [%d]", ev, b)
	}
	if got := p.ext.Tabs(client); len(got) != 0 {
		t.Errorf("tabs = %v, want none", got)
	}
	if got := p.ext.Tabs(other); !slices.Equal(got, []int{o}) {
		t.Errorf("tabs of the other client = %v", got)
	}
}
