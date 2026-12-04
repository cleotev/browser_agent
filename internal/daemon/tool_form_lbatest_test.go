//go:build darwin && lbatest

package daemon

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
)

// The secrets file and the form_fill call of the ## Chain of issue 403: a value, an
// option, and a secret field. No real secret is in a test, and each file is in a test
// folder with mode 0700.
const (
	fillSecret   = "F0rm-S3cret-9q"
	fillSite     = "127.0.0.1:8765"
	fillFile     = "## " + fillSite + "\n- **Password:** " + fillSecret + "\n"
	fillCallArgs = `{"tab_id":12,"fields":[{"ref":"e3","value":"Ada"},{"ref":"e4","option":"Blue"},{"ref":"e5","secret":"Password"}]}`
	fillInput    = `[{"ref":"e3","value":"Ada"},{"ref":"e4","option":"Blue"},{"ref":"e5"}]` // The form_fill of each request (AM41).
)

// fillOpts returns options whose secrets_file has text, and whose quiet_ms is 1500.
func fillOpts(t *testing.T, text string) daemonOpts {
	return daemonOpts{settings: config.Settings{SecretsFile: writeSecretsIn(t, t.TempDir(), text), QuietMS: 1500}}
}

// decodeJSON returns the decoded form of a JSON text of a test.
func decodeJSON(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return v
}

// nextFormSite reads a secret_site request and fails unless it is inner and has exactly
// the tab, ref, and the form_fill list input (AM21, AM41).
func (f *fakeHost) nextFormSite(t *testing.T, ref, input string) proto.Envelope {
	t.Helper()
	req := f.nextTool(t, toolSecretSite)
	if req.Inner == nil || !*req.Inner {
		t.Errorf("secret_site has no inner true: %+v", req)
	}
	if want := `{"tab_id":12,"ref":"` + ref + `","form_fill":` + input + `}`; string(req.Args) != want {
		t.Errorf("secret_site args = %s, want %s", req.Args, want)
	}
	return req
}

// sendFormSites answers the secret_site request id with these site keys and cdp.
func (f *fakeHost) sendFormSites(t *testing.T, id, top, frame string, cdp []string) {
	t.Helper()
	f.sendInnerCDP(t, id, `{"tab_id":12,"result":{"top_site":"`+top+`","frame_site":"`+frame+`"}}`, cdp)
}

// nextFormFill reads the form_fill request, which must not be inner, and returns it
// with its args.
func (f *fakeHost) nextFormFill(t *testing.T) (proto.Envelope, map[string]any) {
	t.Helper()
	req := f.nextTool(t, toolFormFill)
	if req.Inner != nil {
		t.Errorf("the form_fill request has inner: %+v", req)
	}
	var args map[string]any
	if err := json.Unmarshal(req.Args, &args); err != nil {
		t.Fatal(err)
	}
	return req, args
}

// formFillOf returns the raw form_fill list of the args of a request.
func formFillOf(t *testing.T, req proto.Envelope) json.RawMessage {
	t.Helper()
	var args struct {
		FormFill json.RawMessage `json:"form_fill"`
	}
	if err := json.Unmarshal(req.Args, &args); err != nil || args.FormFill == nil {
		t.Fatalf("args %s: no form_fill, %v", req.Args, err)
	}
	return args.FormFill
}

// formResult returns the inner result of a form_fill with these entries of fields.
func formResult(entries string) string {
	return `{"tab_id":12,"page":{"untrusted":true,"url":"http://127.0.0.1:8765/m4/form.html","title":"LBA m4 form"},` +
		`"result":{"ok":true,"page_changed":true,"generation":6,"fields":` + entries + `}}`
}

// wantFields fails unless block is a success whose result.fields is entries, and whose
// page is the page of formResult.
func wantFields(t *testing.T, block map[string]any, entries string) {
	t.Helper()
	wantSuccess(t, block)
	result, _ := block["result"].(map[string]any)
	if !reflect.DeepEqual(result["fields"], decodeJSON(t, entries)) {
		t.Errorf("result.fields = %v, want %s", result["fields"], entries)
	}
	if page, _ := block["page"].(map[string]any); page["url"] != "http://127.0.0.1:8765/m4/form.html" || page["title"] != "LBA m4 form" {
		t.Errorf("page = %v", block["page"])
	}
}

// staleRef is a stale_ref of the extension.
var staleRef = proto.MustError(proto.CodeStaleRef, "The page changed since this ref was read.", "Call read_page again.", proto.SourceBuiltin)

// TestChainFormFillReachesHost is the hop test of the ## Chain of issue 403, with AC2,
// AC4, and AC7. An MCP form_fill with a value, an option, and a secret field sends one
// secret_site with inner true, the tab, the ref of the secret field, and form_fill, and
// after its answer one form_fill request with quiet_ms, the same form_fill, and each
// field with its index, the secret field with its key name and the site of the step and
// the value of the file. A daemon that drops a value, an option, or the secret fails the
// DeepEqual. No other request leaves. The result has the fields in the order of the
// client, the start line masks each value and option, the end line has the site and the
// CDP lists of both requests, and no output holds the value or the text.
func TestChainFormFillReachesHost(t *testing.T) {
	h, cs := startMCPDaemon(t, fillOpts(t, fillFile))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, toolFormFill, fillCallArgs)
	site := f.nextFormSite(t, "e5", fillInput)
	f.sendFormSites(t, site.ID, fillSite, fillSite, []string{"DOM.describeNode"})
	req, args := f.nextFormFill(t)
	want := decodeJSON(t, `{"tab_id":12,"quiet_ms":1500,"form_fill":`+fillInput+`,"fields":[`+
		`{"index":0,"ref":"e3","value":"Ada"},{"index":1,"ref":"e4","option":"Blue"},`+
		`{"index":2,"ref":"e5","field":"Password","secret":{"site":"`+fillSite+`","value":"`+fillSecret+`"}}]}`)
	if !reflect.DeepEqual(args, want) {
		t.Errorf("form_fill args = %v\nwant %v", args, want)
	}
	if a, b := formFillOf(t, site), formFillOf(t, req); !bytes.Equal(a, b) {
		t.Errorf("form_fill of the step %s and of the request %s differ (AM41)", a, b)
	}
	const entries = `[{"index":0,"ref":"e3","ok":true},{"index":1,"ref":"e4","ok":true},{"index":2,"ref":"e5","ok":true}]`
	f.sendInnerCDP(t, req.ID, formResult(entries), []string{"DOM.focus", "Input.dispatchKeyEvent"})
	r := mcpWait(t, ch)
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantFields(t, blockOf(t, r.res), entries)
	h.wantNoLines(t, f)

	start, end := wantPair(t, toolFormFill)
	startArgs, _ := start["args"].(map[string]any)
	wantStart := decodeJSON(t, `{"tab_id":12,"fields":[{"ref":"e3","value":"***"},{"ref":"e4","option":"***"},{"ref":"e5","secret":"Password"}]}`)
	if !reflect.DeepEqual(startArgs, wantStart) {
		t.Errorf("start args = %v, want %v", startArgs, wantStart)
	}
	if end["site"] != fillSite {
		t.Errorf("end site = %v, want the top site of the step", end["site"])
	}
	wantEnd(t, end, "ok", []string{"DOM.describeNode", "DOM.focus", "Input.dispatchKeyEvent"})
	wantNone(t, h, []string{fillSecret, "Ada"}, textOf(r))
}

// TestFormFillStaleSecretField is AC3, AC4, and AC13: a secret_site answer with
// stale_ref is the outcome of that field, with exactly index, ref, ok, and error, and
// error with exactly code and message (AM64). The request has the other fields and the
// form_fill of the step, byte for byte, and the result has the fields in the order of
// the client, also when the entry of the daemon comes first.
func TestFormFillStaleSecretField(t *testing.T) {
	for _, tt := range []struct {
		name, args, input, sent, answer, want string
		index                                 float64
	}{
		{"the secret field last", fillCallArgs, fillInput,
			`[{"index":0,"ref":"e3","value":"Ada"},{"index":1,"ref":"e4","option":"Blue"}]`,
			`[{"index":0,"ref":"e3","ok":true},{"index":1,"ref":"e4","ok":true}]`,
			`[{"index":0,"ref":"e3","ok":true},{"index":1,"ref":"e4","ok":true},` +
				`{"index":2,"ref":"e5","ok":false,"error":{"code":"stale_ref","message":"` + staleRef.Message + `"}}]`, 2},
		{"the secret field first", `{"tab_id":12,"fields":[{"ref":"e5","secret":"Password"},{"ref":"e3","value":"Ada"}]}`,
			`[{"ref":"e5"},{"ref":"e3","value":"Ada"}]`,
			`[{"index":1,"ref":"e3","value":"Ada"}]`,
			`[{"index":1,"ref":"e3","ok":true}]`,
			`[{"index":0,"ref":"e5","ok":false,"error":{"code":"stale_ref","message":"` + staleRef.Message + `"}},` +
				`{"index":1,"ref":"e3","ok":true}]`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, fillOpts(t, fillFile))
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, toolFormFill, tt.args)
			site := f.nextFormSite(t, "e5", tt.input)
			f.send(t, proto.NewResponseError(site.ID, staleRef))
			req, args := f.nextFormFill(t)
			if !reflect.DeepEqual(args["fields"], decodeJSON(t, tt.sent)) {
				t.Errorf("fields of the request = %v, want %s", args["fields"], tt.sent)
			}
			if a, b := formFillOf(t, site), formFillOf(t, req); !bytes.Equal(a, b) {
				t.Errorf("form_fill of the step %s and of the request %s differ (AM41)", a, b)
			}
			f.sendInner(t, req.ID, formResult(tt.answer))
			block := mcpBlock(t, ch)
			wantFields(t, block, tt.want)
			h.wantNoLines(t, f)
			for _, raw := range block["result"].(map[string]any)["fields"].([]any) {
				entry := raw.(map[string]any)
				if entry["index"] != tt.index {
					continue
				}
				if keys := slices.Sorted(maps.Keys(entry)); !slices.Equal(keys, []string{"error", "index", "ok", "ref"}) {
					t.Errorf("entry keys = %v", keys)
				}
				if keys := slices.Sorted(maps.Keys(entry["error"].(map[string]any))); !slices.Equal(keys, []string{"code", "message"}) {
					t.Errorf("error keys = %v", keys)
				}
			}
		})
	}
}

// TestFormFillStepEndsCall is AC3: an error of a secret_site step that is not of its
// field ends the call in the failure form with that code and no fields, and no
// form_fill request leaves (AM2, AM28).
func TestFormFillStepEndsCall(t *testing.T) {
	dialog := proto.NewResponseError("", proto.MustError(proto.CodeDialogOpen, "A dialog is open.", "Call act with action dialog.", proto.SourceBuiltin))
	dialog.Page = &proto.FailurePage{Untrusted: true, Dialog: &proto.FailureDialog{Type: "alert", Message: "Hi"}}
	for _, tt := range []struct {
		name   string
		answer func(t *testing.T, f *fakeHost, id string)
		code   proto.ErrorCode
	}{
		{"user_has_control", refusalOf(proto.MustError(proto.CodeUserHasControl, "The user has control of this tab.",
			"Call wait_for with until user_done.", proto.SourceUser)), proto.CodeUserHasControl},
		{"site_not_allowed", refusalOf(proto.MustError(proto.CodeSiteNotAllowed, "The user did not allow this site.",
			"Ask the user to allow the site.", proto.SourceUser)), proto.CodeSiteNotAllowed},
		{"protected_action_declined", refusalOf(proto.MustError(proto.CodeProtectedActionDeclined, "The user declined this action.",
			"Ask the user what to do.", proto.SourceUser)), proto.CodeProtectedActionDeclined},
		{"dialog_open", func(t *testing.T, f *fakeHost, id string) {
			e := dialog
			e.ID = id
			f.send(t, e)
		}, proto.CodeDialogOpen},
		{"stopped", refusalOf(stoppedError()), proto.CodeStopped},
		{"unknown_tab", refusalOf(proto.MustError(proto.CodeUnknownTab, "No tab has this id.", "Call tab_list.", proto.SourceBuiltin)),
			proto.CodeUnknownTab},
		{"a flat top_site", func(t *testing.T, f *fakeHost, id string) {
			f.sendInner(t, id, `{"tab_id":12,"top_site":"`+fillSite+`","frame_site":"`+fillSite+`"}`)
		}, proto.CodeCDPError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, fillOpts(t, fillFile))
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, toolFormFill, fillCallArgs)
			tt.answer(t, f, f.nextFormSite(t, "e5", fillInput).ID)
			r := mcpWait(t, ch)
			if r.err != nil {
				t.Fatal(r.err)
			}
			block := blockOf(t, r.res)
			if block["code"] != string(tt.code) {
				t.Errorf("block = %v, want %s", block, tt.code)
			}
			if _, has := block["result"]; has || strings.Contains(textOf(r), `"fields"`) {
				t.Errorf("the failure has fields: %s", textOf(r))
			}
			h.wantNoLines(t, f)
		})
	}
}

// refusalOf returns an answer of a request with e.
func refusalOf(e proto.Error) func(t *testing.T, f *fakeHost, id string) {
	return func(t *testing.T, f *fakeHost, id string) {
		t.Helper()
		f.send(t, proto.NewResponseError(id, e))
	}
}

// TestFormFillEachSecretFails is AC5: when each field fails in the daemon, the request
// still leaves with fields [] (not null; the schema check of next refuses null too),
// and the result is ok true with the page header and the entry of the daemon.
func TestFormFillEachSecretFails(t *testing.T) {
	h, cs := startMCPDaemon(t, fillOpts(t, fillFile))
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, toolFormFill, `{"tab_id":12,"fields":[{"ref":"e5","secret":"Token"}]}`)
	site := f.nextFormSite(t, "e5", `[{"ref":"e5"}]`)
	f.sendFormSites(t, site.ID, fillSite, fillSite, []string{"DOM.describeNode"})
	req, _ := f.nextFormFill(t)
	if !bytes.Contains(req.Args, []byte(`"fields":[]`)) {
		t.Errorf("args = %s, want fields []", req.Args)
	}
	if a, b := formFillOf(t, site), formFillOf(t, req); !bytes.Equal(a, b) {
		t.Errorf("form_fill of the step %s and of the request %s differ (AM41)", a, b)
	}
	f.sendInner(t, req.ID, formResult(`[]`))
	wantFields(t, mcpBlock(t, ch), `[{"index":0,"ref":"e5","ok":false,"error":{"code":"secret_not_found",`+
		`"message":"The secrets of the user have no entry for this site and key."}}]`)
	h.wantNoLines(t, f)
}

// TestFormFillNoValue is AC6: on the success path and on the secret_site_mismatch path,
// no MCP result, no audit line, and no line of the stderr holds the secret or the text
// value. After the success, a later read_page with the secret in its title gives ***.
func TestFormFillNoValue(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, cs := startMCPDaemon(t, fillOpts(t, fillFile))
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, toolFormFill, fillCallArgs)
		f.sendFormSites(t, f.nextFormSite(t, "e5", fillInput).ID, fillSite, fillSite, []string{"DOM.describeNode"})
		req, _ := f.nextFormFill(t)
		f.sendInner(t, req.ID, formResult(`[{"index":0,"ref":"e3","ok":true},{"index":1,"ref":"e4","ok":true},{"index":2,"ref":"e5","ok":true}]`))
		r := mcpWait(t, ch)
		wantSuccess(t, blockOf(t, r.res))
		texts := []string{textOf(r)}

		ch = mcpSend(t.Context(), cs, "read_page", `{"tab_id":12,"filter":"all"}`)
		f.sendInner(t, f.nextTool(t, "read_page").ID, innerWith(t, "read_page", func(p map[string]any) { p["title"] = "Title " + fillSecret }))
		r = mcpWait(t, ch)
		wantSuccess(t, blockOf(t, r.res))
		if !strings.Contains(textOf(r), "Title ***") {
			t.Errorf("read_page = %s, want the title masked", textOf(r))
		}
		wantNone(t, h, []string{fillSecret, "Ada"}, append(texts, textOf(r))...)
	})
	t.Run("secret_site_mismatch", func(t *testing.T) {
		h, cs := startMCPDaemon(t, fillOpts(t, "## other.example\n- **Password:** "+fillSecret+"\n"))
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, toolFormFill, fillCallArgs)
		f.sendFormSites(t, f.nextFormSite(t, "e5", fillInput).ID, fillSite, fillSite, []string{"DOM.describeNode"})
		req, args := f.nextFormFill(t)
		if bytes.Contains(req.Args, []byte(fillSecret)) || len(args["fields"].([]any)) != 2 {
			t.Errorf("args = %s, want the two other fields", req.Args)
		}
		f.sendInner(t, req.ID, formResult(`[{"index":0,"ref":"e3","ok":true},{"index":1,"ref":"e4","ok":true}]`))
		r := mcpWait(t, ch)
		mismatch := secretSiteMismatch()
		wantFields(t, blockOf(t, r.res), `[{"index":0,"ref":"e3","ok":true},{"index":1,"ref":"e4","ok":true},`+
			`{"index":2,"ref":"e5","ok":false,"error":{"code":"secret_site_mismatch","message":"`+mismatch.Message+`"}}]`)
		wantNone(t, h, []string{fillSecret, "Ada"}, textOf(r))
	})
}

// TestFormFillBlockedTab: each request of form_fill uses callTab or callTabInner. A tab
// in the blocked set gets debugger_detached and sends nothing, for a call with no secret
// field, and for a call whose secret_site step answers after the detach: no form_fill
// request leaves.
func TestFormFillBlockedTab(t *testing.T) {
	h, cs := startMCPDaemon(t, fillOpts(t, fillFile))
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	wantRefusal(t, mcpCall(t, cs, toolFormFill, `{"tab_id":12,"fields":[{"ref":"e3","value":"Ada"}]}`), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)

	ch := mcpSend(t.Context(), cs, toolFormFill, fillCallArgs)
	site := f.nextFormSite(t, "e5", fillInput)
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	f.sendFormSites(t, site.ID, fillSite, fillSite, []string{"DOM.describeNode"})
	wantRefusal(t, mcpBlock(t, ch), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)
	_, end := wantLastPair(t, toolFormFill)
	if end["site"] != fillSite {
		t.Errorf("end line = %v", end)
	}
}

// TestFormFillBadArgsNoEnvelope is AC21 on a linked host: each bad fields gets bad_args,
// and no line leaves the daemon.
func TestFormFillBadArgsNoEnvelope(t *testing.T) {
	h, cs := startMCPDaemon(t, fillOpts(t, fillFile))
	f := h.connect(t, "b1")
	for _, args := range []string{
		`{"tab_id":12,"fields":` + formList(maxFormFields+1, `{"ref":"e1","value":"x"}`) + `}`,
		`{"tab_id":12,"fields":[{"ref":"e1","value":"x","secret":"Password"}]}`,
		`{"tab_id":12,"fields":[{"ref":"e1","secret":` + key41 + `}]}`,
	} {
		wantRefusal(t, mcpCall(t, cs, toolFormFill, args), proto.CodeBadArgs, proto.SourceBuiltin)
		h.wantNoLines(t, f)
	}
}
