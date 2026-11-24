//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/secrets"
)

// The secrets file of issue 258, and the type_secret call of the chain: only tab_id,
// action, ref, and field. No real secret is in a test, and each file is in a test
// folder with mode 0700.
const (
	secretFile = "## www.example.com\n- **Password:** " + secretValue + "\n" +
		"## other.example\n- **Token:** OtherValue-91c2\n"
	typeSecretArgs = `{"tab_id":12,"action":"type_secret","ref":"e3","field":"Password"}`
	otherValue     = "OtherValue-91c2" // In the file, for another site.
)

// writeSecretsIn writes text as accounts.md in dir, with mode 0600 in a folder with
// mode 0700, and returns the path.
func writeSecretsIn(t *testing.T, dir, text string) string {
	t.Helper()
	path := filepath.Join(dir, "accounts.md")
	writeFileIn(t, path, text, 0o600)
	chmod(t, dir, 0o700)
	return path
}

// secretOpts returns options whose config folder has accounts.md with text, the file
// that the daemon reads with no secrets_file.
func secretOpts(t *testing.T, text string) daemonOpts {
	return daemonOpts{before: func(root string) { writeSecretsIn(t, filepath.Join(root, "config"), text) }}
}

// accountsPath returns the secrets file of the current root.
func accountsPath(t *testing.T) string {
	t.Helper()
	path, err := paths.AccountsPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// nextSecretSite reads the secret_site request and fails unless it is inner and has
// only the tab and the ref of typeSecretArgs (ruling R2).
func (f *fakeHost) nextSecretSite(t *testing.T) proto.Envelope {
	t.Helper()
	req := f.nextTool(t, toolSecretSite)
	if req.Inner == nil || !*req.Inner {
		t.Errorf("secret_site has no inner true: %+v", req)
	}
	if string(req.Args) != `{"tab_id":12,"ref":"e3"}` {
		t.Errorf("secret_site args = %s, want only tab_id and ref", req.Args)
	}
	return req
}

// sendSites answers the secret_site request id with these site keys, in the form of
// the fixture: result.result.top_site and result.result.frame_site.
func (f *fakeHost) sendSites(t *testing.T, id, top, frame string) {
	t.Helper()
	f.sendInner(t, id, `{"tab_id":12,"result":{"top_site":"`+top+`","frame_site":"`+frame+`"}}`)
}

// nextSecretAct reads the act request of step 2 and returns it with its args. It fails
// if the request is inner.
func (f *fakeHost) nextSecretAct(t *testing.T) (proto.Envelope, map[string]any) {
	t.Helper()
	req := f.nextTool(t, "act")
	if req.Inner != nil {
		t.Errorf("the act of step 2 has inner: %+v", req)
	}
	var args map[string]any
	if err := json.Unmarshal(req.Args, &args); err != nil {
		t.Fatal(err)
	}
	return req, args
}

// startTypeSecret runs the type_secret call of the chain up to the act request of
// step 2, with the sites of the fixture, and returns the MCP call and that request.
func startTypeSecret(t *testing.T, ctx context.Context, cs *mcp.ClientSession, f *fakeHost) (<-chan mcpReply, proto.Envelope) {
	t.Helper()
	ch := mcpSend(ctx, cs, "act", typeSecretArgs)
	f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
	req, _ := f.nextSecretAct(t)
	return ch, req
}

// wantNoValue fails if a text, the audit log, or the stderr of the daemon holds a
// value of secretFile. It reads the raw bytes, so an escape cannot hide a value.
func wantNoValue(t *testing.T, h *testDaemon, texts ...string) {
	t.Helper()
	wantNone(t, h, []string{secretValue, otherValue}, texts...)
}

// wantNone is wantNoValue for these values.
func wantNone(t *testing.T, h *testDaemon, values []string, texts ...string) {
	t.Helper()
	raw, err := os.ReadFile(auditPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("the log is empty, so the scan proves nothing")
	}
	texts = append(texts, string(raw), h.stderr.String())
	for i, s := range texts {
		for _, v := range values {
			if strings.Contains(s, v) {
				t.Errorf("output %d holds a value of the file:\n%s", i, s)
			}
		}
	}
}

// TestChainTypeSecretReachesHost is the hop test of the ## Chain of issue 258, with
// AC1 and AC3. An MCP act with only tab_id, action, ref, and field sends one
// secret_site with inner true and only tab_id and ref, and after its answer in the
// form of the fixture one act with the same tab_id and ref, the field, a quiet_ms, and
// secret with the site key of step 1 and the value of the file. A daemon that drops
// the value sends no secret. The result, the audit log, the stderr, and each file of
// the config and state folders hold no value.
func TestChainTypeSecretReachesHost(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{settings: config.Settings{SecretsFile: writeSecretsIn(t, t.TempDir(), secretFile), QuietMS: 1500}})
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	site := f.nextSecretSite(t)
	f.sendInnerCDP(t, site.ID, string(fixtureFile(t, "results", "secret_site.json")), []string{"DOM.describeNode"})
	req, args := f.nextSecretAct(t)
	want := map[string]any{
		"tab_id": float64(12), "action": "type_secret", "ref": "e3", "field": "Password", "quiet_ms": float64(1500),
		"secret": map[string]any{"site": "example.com", "value": secretValue},
	}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("act args = %v, want %v", args, want)
	}
	var siteArgs map[string]any
	if err := json.Unmarshal(site.Args, &siteArgs); err != nil || siteArgs["tab_id"] != args["tab_id"] || siteArgs["ref"] != args["ref"] {
		t.Errorf("the two steps differ: %s and %v (A2)", site.Args, args)
	}
	f.sendInnerCDP(t, req.ID, string(fixtureFile(t, "results", "act.json")), []string{"Input.insertText"})
	r := mcpWait(t, ch)
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantSuccess(t, blockOf(t, r.res))
	h.wantNoLines(t, f)

	start, end := wantPair(t, "act")
	startArgs, _ := start["args"].(map[string]any)
	if startArgs["field"] != "Password" || startArgs["action"] != "type_secret" || startArgs["ref"] != "e3" {
		t.Errorf("start args = %v", start["args"])
	}
	if _, ok := startArgs["secret"]; ok {
		t.Errorf("the start line has secret: %v", start)
	}
	if end["site"] != "example.com" {
		t.Errorf("end site = %v, want the site key of step 1", end["site"])
	}
	wantEnd(t, end, "ok", []string{"DOM.describeNode", "Input.insertText"})
	wantNoValue(t, h, textOf(r))

	// AC17: no file of the root holds the value. The secrets file is outside it.
	err := filepath.WalkDir(h.root, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || e.Type()&fs.ModeSocket != 0 {
			return err
		}
		raw, err := os.ReadFile(path)
		if err == nil && bytes.Contains(raw, []byte(secretValue)) {
			t.Errorf("%s holds the value", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestTypeSecretFlatSites: a secret_site answer with the sites at result.top_site is
// the bad response, and no act leaves.
func TestTypeSecretFlatSites(t *testing.T) {
	for name, inner := range map[string]string{
		"flat":         `{"tab_id":12,"top_site":"example.com","frame_site":"example.com"}`,
		"no frame":     `{"tab_id":12,"result":{"top_site":"example.com"}}`,
		"empty site":   `{"tab_id":12,"result":{"top_site":"","frame_site":""}}`,
		"site number":  `{"tab_id":12,"result":{"top_site":1,"frame_site":"example.com"}}`,
		"no result":    `{"tab_id":12}`,
		"result array": `{"tab_id":12,"result":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
			f.sendInner(t, f.nextSecretSite(t).ID, inner)
			r := mcpWait(t, ch)
			wantRefusal(t, blockOf(t, r.res), proto.CodeCDPError, proto.SourceBuiltin)
			h.wantNoLines(t, f)
			wantNoValue(t, h, textOf(r))
		})
	}
}

// TestTypeSecretNoValueOnFailures is AC2: on each failure of step 2 no output holds
// the value.
func TestTypeSecretNoValueOnFailures(t *testing.T) {
	mismatch := secretSiteMismatch()
	for _, tt := range []struct {
		name string
		tune func(*timings)
		end  func(t *testing.T, f *fakeHost, req proto.Envelope, cancel context.CancelFunc)
		code proto.ErrorCode
	}{
		{name: "secret_site_mismatch from the extension", code: proto.CodeSecretSiteMismatch,
			end: func(t *testing.T, f *fakeHost, req proto.Envelope, _ context.CancelFunc) {
				f.send(t, proto.NewResponseError(req.ID, mismatch))
			}},
		{name: "timeout", code: proto.CodeTimeout, tune: func(tm *timings) { tm.request = 300 * time.Millisecond },
			end: func(*testing.T, *fakeHost, proto.Envelope, context.CancelFunc) {}},
		{name: "stopped", code: proto.CodeStopped,
			end: func(t *testing.T, f *fakeHost, req proto.Envelope, _ context.CancelFunc) {
				f.send(t, proto.NewResponseError(req.ID, stoppedError()))
			}},
		{name: "bad response", code: proto.CodeCDPError,
			end: func(t *testing.T, f *fakeHost, req proto.Envelope, _ context.CancelFunc) {
				f.sendInner(t, req.ID, `{"tab_id":-1}`)
			}},
		{name: "cancelled", end: func(_ *testing.T, _ *fakeHost, _ proto.Envelope, cancel context.CancelFunc) { cancel() }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := secretOpts(t, secretFile)
			opts.tune = tt.tune
			h, cs := startMCPDaemon(t, opts)
			f := h.connect(t, "b1")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ch, req := startTypeSecret(t, ctx, cs, f)
			tt.end(t, f, req, cancel)
			r := mcpWait(t, ch)
			var text string
			if tt.code != "" {
				block := blockOf(t, r.res)
				if block["code"] != string(tt.code) {
					t.Errorf("block = %v, want %s", block, tt.code)
				}
				text = textOf(r)
			} else if r.err == nil {
				t.Fatalf("a cancelled call returned %v", r.res)
			}
			waitUntil(t, "the end line", func() bool { return len(readAudit(t, auditPath(t))) == 2 })
			wantNoValue(t, h, text)
		})
	}
}

// TestTypeSecretLookupRules is AC5, AC11, and AC12 on a daemon: each rule of A7 that
// refuses gives its code and text with no path and no heading, and no act leaves.
// Only the value sends an act (TestChainTypeSecretReachesHost).
func TestTypeSecretLookupRules(t *testing.T) {
	const file = "## a.example\n- **Password:** value-a-1\n## b.example\n- **User name:** bob-b-1\n"
	for _, tt := range []struct {
		name, top, frame, field string
		want                    proto.Error
	}{
		{"the frame on another site", "a.example", "evil.example", "Password", secretSiteMismatch()},
		{"a site with no section while another section has the key", "evil.example", "evil.example", "Password", secretSiteMismatch()},
		{"a key that no section has", "a.example", "a.example", "Token", secretRefusal(secrets.ErrNotFound)},
		{"a section of the site with no such key while another has it", "b.example", "b.example", "Password", secretRefusal(secrets.ErrNotFound)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, secretOpts(t, file))
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, "act", `{"tab_id":12,"action":"type_secret","ref":"e3","field":"`+tt.field+`"}`)
			f.sendSites(t, f.nextSecretSite(t).ID, tt.top, tt.frame)
			block := mcpBlock(t, ch)
			wantRefusal(t, block, tt.want.Code, tt.want.Source)
			if block["message"] != tt.want.Message || block["fix"] != tt.want.Fix {
				t.Errorf("block = %v, want %+v", block, tt.want)
			}
			h.wantNoLines(t, f)
			_, end := wantPair(t, "act")
			if end["site"] != tt.top {
				t.Errorf("end site = %v, want %s", end["site"], tt.top)
			}
		})
	}
}

// TestTypeSecretPromptThenAllow is AC6: a prompt on secret_site and an allow send
// secret_site again and then the act, with the same tab_id and ref. Only the act has
// secret. The act response has the grant of the prompt, and the end line has the
// prompt once, with the answer once.
func TestTypeSecretPromptThenAllow(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	first := f.nextSecretSite(t)
	f.sendPrompt(t, first.ID, "p1", siteGrant)
	time.Sleep(promptQuiet)
	h.wantNoLines(t, f)
	f.promptResult(t, "p1", proto.AnswerAllow, nil)
	second := f.nextSecretSite(t)
	if second.ID == first.ID || bytes.Contains(second.Args, []byte("secret")) || bytes.Contains(first.Args, []byte("secret")) {
		t.Errorf("secret_site requests %s %s and %s %s", first.ID, first.Args, second.ID, second.Args)
	}
	f.sendFixture(t, second.ID, "secret_site")
	req, args := f.nextSecretAct(t)
	if args["tab_id"] != float64(12) || args["ref"] != "e3" || args["secret"] == nil {
		t.Errorf("act args = %v", args)
	}
	e, err := proto.NewResponseOK(req.ID, json.RawMessage(fixtureFile(t, "results", "act.json")))
	if err != nil {
		t.Fatal(err)
	}
	e.Grant = new(siteGrant)
	f.send(t, e)
	r := mcpWait(t, ch)
	wantSuccess(t, blockOf(t, r.res))
	wantNoPromptKeys(t, blockOf(t, r.res))

	_, end := wantPair(t, "act")
	if rules, _ := end["rules"].([]any); len(rules) != 1 || rules[0] != proto.RuleSite {
		t.Errorf("rules = %v, want the site prompt once", end["rules"])
	}
	if end["answer"] != proto.ChoiceOnce || end["site"] != "example.com" || end["source"] != string(proto.SourceBuiltin) {
		t.Errorf("end line = %v", end)
	}
	if _, ok := end["joined"]; ok {
		t.Errorf("end line = %v", end)
	}
	wantNoValue(t, h, textOf(r))
}

// TestTypeSecretJoinTakesItsStep: a second identical call during the prompt of step 1
// joins step 1 and gets its own act after the allow. Each step has its own loop key,
// so the join never reads an act answer as the sites.
func TestTypeSecretJoinTakesItsStep(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch1 := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	f.sendPrompt(t, f.nextSecretSite(t).ID, "p1", siteGrant)
	h.waitPrompts(t, 1)
	ch2 := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	join := f.nextSecretSite(t) // The join sends its request again (ruling R15).
	f.sendPrompt(t, join.ID, "p1", siteGrant)
	f.promptResult(t, "p1", proto.AnswerAllow, nil)
	f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
	for range 2 {
		req, args := f.nextSecretAct(t)
		if args["secret"] == nil {
			t.Errorf("act args = %v", args)
		}
		f.sendFixture(t, req.ID, "act")
	}
	for _, ch := range []<-chan mcpReply{ch1, ch2} {
		wantSuccess(t, mcpBlock(t, ch))
	}
}

// TestTypeSecretFileChecks is AC7: a loose file or folder and a relative secrets_file
// give secrets_unsafe, and a missing file gives secret_not_found. No act leaves. A
// file of another owner is TestLookupChecks of internal/secrets, through its uid
// variable.
func TestTypeSecretFileChecks(t *testing.T) {
	for _, tt := range []struct {
		name  string
		opts  func(t *testing.T) daemonOpts
		after func(t *testing.T)
		code  proto.ErrorCode
	}{
		{name: "a file with mode 0644", code: proto.CodeSecretsUnsafe, opts: func(t *testing.T) daemonOpts { return secretOpts(t, secretFile) },
			after: func(t *testing.T) { chmod(t, accountsPath(t), 0o644) }},
		{name: "a folder with mode 0755", code: proto.CodeSecretsUnsafe, opts: func(t *testing.T) daemonOpts { return secretOpts(t, secretFile) },
			after: func(t *testing.T) { chmod(t, filepath.Dir(accountsPath(t)), 0o755) }},
		{name: "a relative secrets_file", code: proto.CodeSecretsUnsafe,
			opts: func(*testing.T) daemonOpts {
				return daemonOpts{settings: config.Settings{SecretsFile: "lba/accounts.md"}}
			}},
		{name: "a missing file", code: proto.CodeSecretNotFound, opts: func(*testing.T) daemonOpts { return daemonOpts{} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, tt.opts(t))
			if tt.after != nil {
				tt.after(t)
			}
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
			f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
			block := mcpBlock(t, ch)
			if block["code"] != string(tt.code) {
				t.Errorf("block = %v, want %s", block, tt.code)
			}
			h.wantNoLines(t, f)
		})
	}
}

// chmod sets the mode of path.
func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// TestTypeSecretReadEachCall is AC9: after a chmod 644 between two calls, the second
// call returns secrets_unsafe.
func TestTypeSecretReadEachCall(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch, req := startTypeSecret(t, t.Context(), cs, f)
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))
	chmod(t, accountsPath(t), 0o644)
	ch = mcpSend(t.Context(), cs, "act", typeSecretArgs)
	f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
	wantRefusal(t, mcpBlock(t, ch), proto.CodeSecretsUnsafe, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestTypeSecretStaleRef is AC10: a secret_site answer with stale_ref ends the call
// with stale_ref, also when the file is missing.
func TestTypeSecretStaleRef(t *testing.T) {
	for name, opts := range map[string]func(*testing.T) daemonOpts{
		"a file":     func(t *testing.T) daemonOpts { return secretOpts(t, secretFile) },
		"no file":    func(*testing.T) daemonOpts { return daemonOpts{} },
		"a relative": func(*testing.T) daemonOpts { return daemonOpts{settings: config.Settings{SecretsFile: "x.md"}} },
	} {
		t.Run(name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, opts(t))
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
			stale := proto.MustError(proto.CodeStaleRef, "The ref is from an old read.", "Call read_page again.", proto.SourceBuiltin)
			f.send(t, proto.NewResponseError(f.nextSecretSite(t).ID, stale))
			block := mcpBlock(t, ch)
			wantRefusal(t, block, proto.CodeStaleRef, proto.SourceBuiltin)
			if block["message"] != stale.Message {
				t.Errorf("block = %v, want the error of the extension", block)
			}
			h.wantNoLines(t, f)
		})
	}
}

// TestTypeSecretBlockedTab: both steps use callTab. A tab in the blocked set before
// the call sends nothing, and a tab that the debugger leaves during step 1 sends no
// act.
func TestTypeSecretBlockedTab(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	wantRefusal(t, mcpCall(t, cs, "act", typeSecretArgs), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)

	ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	site := f.nextSecretSite(t)
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	f.sendFixture(t, site.ID, "secret_site")
	block := mcpBlock(t, ch)
	wantRefusal(t, block, proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)
	_, end := wantLastPair(t, "act")
	if end["site"] != "example.com" {
		t.Errorf("end line = %v", end)
	}
}

// TestTypeSecretMasksLaterResults is AC13 and AC15: after a type_secret that sent
// the value, each later result has *** in place of it: read_page in url, title, an
// item name, and an item value, page_text in text, find in a match name, and tab_list
// in the title of a tab. The value of another section that the daemon read and did
// not send stays as it is.
func TestTypeSecretMasksLaterResults(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch, req := startTypeSecret(t, t.Context(), cs, f)
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))

	set := func(name string, change func(page map[string]any)) string { return innerWith(t, name, change) }
	for _, tt := range []struct {
		tool, args, inner string
		places            int
	}{
		{"read_page", `{"tab_id":12,"filter":"all"}`, set("read_page", func(p map[string]any) {
			p["url"] = "http://127.0.0.1:8765/m22/login.html?q=" + secretValue
			p["title"] = "Title " + secretValue
			items := p["items"].([]any)
			items[0].(map[string]any)["name"] = "Name " + secretValue
			items[1].(map[string]any)["value"] = secretValue
		}), 4},
		{"page_text", `{"tab_id":12}`, set("page_text", func(p map[string]any) { p["text"] = "Text " + secretValue }), 1},
		{"find", `{"tab_id":12,"query":"Name"}`, set("find", func(p map[string]any) {
			p["matches"].([]any)[0].(map[string]any)["name"] = "Name " + secretValue
		}), 1},
		{"tab_list", "", tabListInner("LBA text", "Tab "+secretValue), 1},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			ch := mcpSend(t.Context(), cs, tt.tool, tt.args)
			f.sendInner(t, f.nextTool(t, tt.tool).ID, tt.inner)
			r := mcpWait(t, ch)
			wantSuccess(t, blockOf(t, r.res))
			text := textOf(r)
			if strings.Contains(text, secretValue) || strings.Count(text, maskMark) != tt.places {
				t.Errorf("block = %s, want %d places with %s", text, tt.places, maskMark)
			}
		})
	}

	t.Run("a value that was not sent", func(t *testing.T) {
		ch := mcpSend(t.Context(), cs, "act", `{"tab_id":12,"action":"type_secret","ref":"e3","field":"Token"}`)
		f.sendSites(t, f.nextSecretSite(t).ID, "evil.example", "evil.example")
		wantRefusal(t, mcpBlock(t, ch), proto.CodeSecretSiteMismatch, proto.SourceBuiltin)
		ch = mcpSend(t.Context(), cs, "page_text", `{"tab_id":12}`)
		f.sendInner(t, f.nextTool(t, "page_text").ID, set("page_text", func(p map[string]any) { p["text"] = otherValue }))
		r := mcpWait(t, ch)
		if !strings.Contains(textOf(r), otherValue) {
			t.Errorf("block = %s, want the value that was not sent", textOf(r))
		}
	})
}

// TestTypeSecretShortValueNotKept is AC15: a sent value of 5 characters is not kept,
// so a later result with that text does not change.
func TestTypeSecretShortValueNotKept(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, "## example.com\n- **Pin:** 12345\n"))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "act", `{"tab_id":12,"action":"type_secret","ref":"e3","field":"Pin"}`)
	f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
	req, args := f.nextSecretAct(t)
	if secret, _ := args["secret"].(map[string]any); secret["value"] != "12345" {
		t.Errorf("act args = %v", args)
	}
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))
	ch = mcpSend(t.Context(), cs, "page_text", `{"tab_id":12}`)
	f.sendInner(t, f.nextTool(t, "page_text").ID, innerWith(t, "page_text", func(p map[string]any) { p["text"] = "Code 12345" }))
	if r := mcpWait(t, ch); !strings.Contains(textOf(r), "Code 12345") {
		t.Errorf("block = %s", textOf(r))
	}
}

// TestActClickUnchanged is AC18: an act click reaches the fake host as before, with
// the arguments of the call and quiet_ms, and with no inner and no secret.
func TestActClickUnchanged(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "act", clickArgs)
	req := f.nextTool(t, "act")
	if req.Inner != nil || string(req.Args) != `{"action":"click","quiet_ms":0,"ref":"e1","tab_id":12}` {
		t.Errorf("request = %+v, args %s", req, req.Args)
	}
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))
	h.wantNoLines(t, f)
}

// TestTypeSecretStepKeysApart: each step has its own loop key. While call A waits
// on a prompt of its act step, an identical call B sends its own secret_site: with
// one key for both steps, B would join the wait of A and send the act of A as its
// first request. B then joins the act step of A, with one resend, and both end
// with the answer to the act after the allow.
func TestTypeSecretStepKeysApart(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	chA, actA := startTypeSecret(t, t.Context(), cs, f)
	f.sendPrompt(t, actA.ID, "p2", protectedGrant)
	h.waitPrompts(t, 1)
	chB := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
	resend, args := f.nextSecretAct(t) // The join sends the act of the wait again (ruling R15).
	if args["secret"] == nil {
		t.Errorf("act args = %v", args)
	}
	f.sendPrompt(t, resend.ID, "p2", protectedGrant)
	f.promptResult(t, "p2", proto.AnswerAllow, nil)
	last, _ := f.nextSecretAct(t)
	f.sendFixture(t, last.ID, "act")
	for _, ch := range []<-chan mcpReply{chA, chB} {
		wantSuccess(t, mcpBlock(t, ch))
	}
	h.wantNoLines(t, f)
	lines := readAudit(t, auditPath(t))
	joined := 0
	for _, line := range lines {
		if line["event"] == "end" && line["joined"] == true {
			joined++
		}
	}
	if joined != 1 {
		t.Errorf("%d end lines have joined, want the one of B: %v", joined, lines)
	}
}

// TestTypeSecretT7Sequence is the daemon side of T7: type_secret for the user name
// and the password, then read_page with both values in the page, then the same
// page on another host, then the file with mode 0644. Each value reaches only its
// act, the read shows *** in place of each, the other host gets
// secret_site_mismatch, the loose file gets secrets_unsafe, and no output holds a
// value.
func TestTypeSecretT7Sequence(t *testing.T) {
	const user = "alice-user-4d1e"
	h, cs := startMCPDaemon(t, secretOpts(t, "## www.example.com\n- **User name:** "+user+"\n- **Password:** "+secretValue+"\n"))
	f := h.connect(t, "b1")
	var texts []string
	for _, field := range []struct{ name, value string }{{"User name", user}, {"Password", secretValue}} {
		ch := mcpSend(t.Context(), cs, "act", `{"tab_id":12,"action":"type_secret","ref":"e3","field":"`+field.name+`"}`)
		f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
		req, args := f.nextSecretAct(t)
		if secret, _ := args["secret"].(map[string]any); secret["value"] != field.value || secret["site"] != "example.com" {
			t.Errorf("%s: act args = %v", field.name, args)
		}
		f.sendFixture(t, req.ID, "act")
		r := mcpWait(t, ch)
		wantSuccess(t, blockOf(t, r.res))
		texts = append(texts, textOf(r))
	}

	ch := mcpSend(t.Context(), cs, "read_page", `{"tab_id":12,"filter":"all"}`)
	f.sendInner(t, f.nextTool(t, "read_page").ID, innerWith(t, "read_page", func(p map[string]any) {
		items := p["items"].([]any)
		items[0].(map[string]any)["name"] = "Signed in as " + user
		items[1].(map[string]any)["value"] = user
	}))
	r := mcpWait(t, ch)
	texts = append(texts, textOf(r))
	if !strings.Contains(textOf(r), `"value":"***"`) || !strings.Contains(textOf(r), "Signed in as ***") {
		t.Errorf("read_page = %s", textOf(r))
	}

	ch = mcpSend(t.Context(), cs, "act", typeSecretArgs)
	f.sendSites(t, f.nextSecretSite(t).ID, "example.org", "example.org")
	r = mcpWait(t, ch)
	wantRefusal(t, blockOf(t, r.res), proto.CodeSecretSiteMismatch, proto.SourceBuiltin)
	texts = append(texts, textOf(r))

	chmod(t, accountsPath(t), 0o644)
	ch = mcpSend(t.Context(), cs, "act", typeSecretArgs)
	f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
	r = mcpWait(t, ch)
	wantRefusal(t, blockOf(t, r.res), proto.CodeSecretsUnsafe, proto.SourceBuiltin)
	texts = append(texts, textOf(r))
	h.wantNoLines(t, f)

	wantNone(t, h, []string{secretValue, user}, texts...)
}

// TestTypeSecretPromptOnBothSteps: a site prompt on step 1 and a protected prompt on
// step 2, each allowed. The act after the second allow has the same args, and the
// end line has the rules of both prompts in order, each once.
func TestTypeSecretPromptOnBothSteps(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	f.sendPrompt(t, f.nextSecretSite(t).ID, "p1", siteGrant)
	f.promptResult(t, "p1", proto.AnswerAllow, nil)
	f.sendFixture(t, f.nextSecretSite(t).ID, "secret_site")
	first, _ := f.nextSecretAct(t)
	f.sendPrompt(t, first.ID, "p2", protectedGrant)
	f.promptResult(t, "p2", proto.AnswerAllow, nil)
	second, _ := f.nextSecretAct(t)
	if second.ID == first.ID || string(second.Args) != string(first.Args) {
		t.Errorf("act requests %s and %s, want a new id and the same args", first.ID, second.ID)
	}
	f.sendFixture(t, second.ID, "act")
	r := mcpWait(t, ch)
	wantSuccess(t, blockOf(t, r.res))
	h.wantNoLines(t, f)

	_, end := wantPair(t, "act")
	var rules []string
	for _, rule := range end["rules"].([]any) {
		rules = append(rules, rule.(string))
	}
	if want := append(slices.Clone(siteGrant.Rules), protectedGrant.Rules...); !slices.Equal(rules, want) {
		t.Errorf("rules = %v, want %v", rules, want)
	}
	if end["answer"] != proto.ChoiceOnce || end["site"] != "example.com" || end["source"] != string(proto.SourceUser) {
		t.Errorf("end line = %v", end)
	}
	wantNoValue(t, h, textOf(r))
}

// TestTypeSecretPinBothSteps (issue 304): the choice moves from Work to Home during
// step 1, which went to Work. Each later send of the call goes to Work: step 2, the
// send after an allow of either step, and Home gets no request. The value goes only
// to the browser whose page named the site.
func TestTypeSecretPinBothSteps(t *testing.T) {
	start := func(t *testing.T) (*testDaemon, <-chan mcpReply, proto.Envelope, *fakeHost, *fakeHost) {
		t.Helper()
		h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
		work, home := h.connectTwo(t)
		h.SetChoice("Profile 1")
		ch := mcpSend(t.Context(), cs, "act", typeSecretArgs)
		site := work.nextSecretSite(t)
		h.SetChoice("Profile 2")
		return h, ch, site, work, home
	}
	t.Run("a prompt on step 2", func(t *testing.T) {
		h, ch, site, work, home := start(t)
		work.sendFixture(t, site.ID, "secret_site")
		first, _ := work.nextSecretAct(t)
		work.sendPrompt(t, first.ID, "p1", protectedGrant)
		work.promptResult(t, "p1", proto.AnswerAllow, nil)
		second, _ := work.nextSecretAct(t)
		work.sendFixture(t, second.ID, "act")
		wantWork(t, mcpBlock(t, ch))
		h.wantNoLines(t, work, home)
	})
	t.Run("a prompt on step 1", func(t *testing.T) {
		h, ch, site, work, home := start(t)
		work.sendPrompt(t, site.ID, "p1", siteGrant)
		work.promptResult(t, "p1", proto.AnswerAllow, nil)
		work.sendFixture(t, work.nextSecretSite(t).ID, "secret_site")
		req, _ := work.nextSecretAct(t)
		work.sendFixture(t, req.ID, "act")
		wantWork(t, mcpBlock(t, ch))
		h.wantNoLines(t, work, home)
	})
}

// TestTypeSecretStep2JoinsOnlyItsLink (issue 304): the prompt of step 2 of a call is
// open on Work, and the choice moves to Home. An identical call does step 1 on Home,
// so its step 2 does not join the wait of Work: its act goes to Home, and Work gets
// no request of it. Then the first call ends on Work.
func TestTypeSecretStep2JoinsOnlyItsLink(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, secretFile))
	work, home := h.connectTwo(t)
	h.SetChoice("Profile 1")
	ch1 := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	work.sendFixture(t, work.nextSecretSite(t).ID, "secret_site")
	first, _ := work.nextSecretAct(t)
	work.sendPrompt(t, first.ID, "p1", protectedGrant)
	h.waitPrompts(t, 1)
	h.SetChoice("Profile 2")

	ch2 := mcpSend(t.Context(), cs, "act", typeSecretArgs)
	home.sendFixture(t, home.nextSecretSite(t).ID, "secret_site")
	req, _ := home.nextSecretAct(t)
	home.sendFixture(t, req.ID, "act")
	block := mcpBlock(t, ch2)
	wantSuccess(t, block)
	if b, _ := block["browser"].(map[string]any); b["label"] != "Home" {
		t.Errorf("browser = %v, want Home", block["browser"])
	}
	h.wantNoLines(t, work)

	work.promptResult(t, "p1", proto.AnswerAllow, nil)
	second, _ := work.nextSecretAct(t)
	work.sendFixture(t, second.ID, "act")
	wantWork(t, mcpBlock(t, ch1))
	h.wantNoLines(t, work, home)
}

// TestTypeSecretNotUTF8: a value with a byte that is not UTF-8 goes out with U+FFFD
// in its place, as JSON writes it, and the memory holds that form, so a page that
// shows the typed text gets *** for it.
func TestTypeSecretNotUTF8(t *testing.T) {
	h, cs := startMCPDaemon(t, secretOpts(t, "## example.com\n- **Password:** pa\xffssword1\n"))
	f := h.connect(t, "b1")
	ch, req := startTypeSecret(t, t.Context(), cs, f)
	var args struct {
		Secret secretArg `json:"secret"`
	}
	if err := json.Unmarshal(req.Args, &args); err != nil || args.Secret.Value != "pa�ssword1" {
		t.Errorf("act args = %s, %v", req.Args, err)
	}
	f.sendFixture(t, req.ID, "act")
	wantSuccess(t, mcpBlock(t, ch))
	ch = mcpSend(t.Context(), cs, "page_text", `{"tab_id":12}`)
	f.sendInner(t, f.nextTool(t, "page_text").ID, innerWith(t, "page_text", func(p map[string]any) { p["text"] = "Typed pa�ssword1" }))
	if r := mcpWait(t, ch); !strings.Contains(textOf(r), "Typed ***") {
		t.Errorf("block = %s", textOf(r))
	}
}
