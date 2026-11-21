package fakeext

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// firstTabID is the first id of tab_open, the id in the fixtures.
const firstTabID = 12

// groupID is the id of the one tab group in browser_status, the id in the
// fixture. A client has one group in M1.
const groupID = 7

// fixtureTools are the tools with a default answer. browser_launch is not one
// of them, so results/browser_launch.json is never loaded.
var fixtureTools = []string{"browser_status", "tab_open", "tab_close", "tab_list", "navigate", "page_text",
	"read_page", "find", "act", "screenshot", "wait_for"}

// pageTools read or act on the page of one tab and leave its header as it is. A
// default answer of one has the tab_id of the call and the url of that tab.
var pageTools = []string{"page_text", "read_page", "find", "act", "screenshot", "wait_for"}

func defaultResultsDir() (string, error) {
	root, err := repo.Root()
	if err != nil {
		return "", fmt.Errorf("fakeext: results dir: %w", err)
	}
	return filepath.Join(root, "schema", "fixtures", "valid", "results"), nil
}

// loadFixture reads results/<name>.json and fails unless it is a JSON object.
func loadFixture(dir, name string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return nil, fmt.Errorf("fakeext: fixture: %w", err)
	}
	if _, err := decodeObject(raw); err != nil {
		return nil, fmt.Errorf("fakeext: fixture %s: %w", name, err)
	}
	return raw, nil
}

// loadReplies loads each fixture that replies of tool need. The caller holds
// e.mu or owns e.
func (e *Ext) loadReplies(tool string, replies []Reply) error {
	for _, r := range replies {
		if r.Hold || r.Error != nil || len(r.Result) > 0 {
			continue
		}
		name := cmp.Or(r.Fixture, tool)
		if _, ok := e.fixtures[name]; ok {
			continue
		}
		raw, err := loadFixture(e.resultsDir, name)
		if err != nil {
			return err
		}
		e.fixtures[name] = raw
	}
	return nil
}

// decodeObject decodes raw into a map and keeps numbers exact.
func decodeObject(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := decodeAll(dec, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("value is null")
	}
	return m, nil
}

// mustObject decodes raw, which checkReply or loadFixture has accepted. It panics
// on anything else.
func mustObject(raw []byte) map[string]any {
	m, err := decodeObject(raw)
	if err != nil {
		panic(err)
	}
	return m
}

// mergePatch applies an RFC 7386 merge patch to target and returns the result.
// It can change target.
func mergePatch(target, patch any) any {
	p, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	t, ok := target.(map[string]any)
	if !ok {
		t = map[string]any{}
	}
	for k, v := range p {
		if v == nil {
			delete(t, k)
		} else {
			t[k] = mergePatch(t[k], v)
		}
	}
	return t
}

// toolArgs holds the args that the fake reads.
type toolArgs struct {
	tab     *int   // Nil with no tab_id. -1 if tab_id is not a non-negative integer.
	tabText string // The JSON text of tab_id.
	url     string
}

func readArgs(raw json.RawMessage) toolArgs {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return toolArgs{}
	}
	var a toolArgs
	if v, ok := fields["tab_id"]; ok && string(v) != "null" {
		a.tabText = string(v)
		a.tab = new(0)
		if json.Unmarshal(v, a.tab) != nil || *a.tab < 0 {
			*a.tab = -1
		}
	}
	if v, ok := fields["url"]; ok {
		_ = json.Unmarshal(v, &a.url) // A URL that is not a string stays unset.
	}
	return a
}

// tabKey names one tab of one client.
type tabKey struct {
	client string
	id     int
}

// page is the header of one tab.
type page struct {
	url, title string
}

func (p page) value() map[string]any {
	return map[string]any{"untrusted": true, "url": p.url, "title": p.title}
}

// pageOf reads the header in a result.
func pageOf(m map[string]any) (page, bool) {
	v, ok := m["page"].(map[string]any)
	if !ok {
		return page{}, false
	}
	url, _ := v["url"].(string)
	title, _ := v["title"].(string)
	return page{url, title}, true
}

func setPageURL(m map[string]any, url string) {
	if p, ok := m["page"].(map[string]any); ok {
		p["url"] = url
	}
}

// substitute applies the per-tool table to a fixture. The caller holds e.mu.
func (e *Ext) substitute(tool, client string, a toolArgs, m map[string]any) {
	onPage := slices.Contains(pageTools, tool)
	if a.tab != nil && (tool == "navigate" || tool == "tab_close" || onPage) {
		m["tab_id"] = *a.tab
	}
	if a.tab != nil && onPage {
		if p, ok := e.pages[tabKey{client, *a.tab}]; ok {
			setPageURL(m, p.url)
		}
	}
	switch tool {
	case "browser_status":
		m["browser_id"], m["extension_version"] = e.browserID, e.extensionVersion
		m["group"] = e.group(client)
	case "tab_open":
		m["tab_id"] = e.nextTab
		if a.url != "" {
			setPageURL(m, a.url)
		}
	case "navigate":
		if a.url != "" {
			setPageURL(m, a.url)
		}
	case "tab_list":
		tabs := []any{}
		for _, id := range e.sets[client] {
			tabs = append(tabs, map[string]any{"tab_id": id, "page": e.pages[tabKey{client, id}].value()})
		}
		m["result"] = map[string]any{"tabs": tabs}
	}
}

func (e *Ext) group(client string) []any {
	ids := e.sets[client]
	if len(ids) == 0 {
		return []any{}
	}
	return []any{map[string]any{"id": groupID, "tab_ids": ids}}
}

// applyResult records what a successful result changes. The caller holds e.mu.
func (e *Ext) applyResult(tool, client string, a toolArgs, m map[string]any) {
	switch tool {
	case "tab_open":
		id, ok := intOf(m["tab_id"])
		if !ok {
			return
		}
		if !slices.Contains(e.sets[client], id) {
			e.sets[client] = append(e.sets[client], id)
		}
		if p, ok := pageOf(m); ok {
			e.pages[tabKey{client, id}] = p
		}
		e.nextTab = max(e.nextTab, id+1)
	case "navigate":
		if p, ok := pageOf(m); ok && a.tab != nil {
			e.pages[tabKey{client, *a.tab}] = p
		}
	case "tab_close":
		if a.tab != nil {
			e.removeTabs(client, *a.tab)
		}
	}
}

// removeTabs removes ids from the set of client. The caller holds e.mu.
func (e *Ext) removeTabs(client string, ids ...int) {
	e.sets[client] = slices.DeleteFunc(e.sets[client], func(id int) bool { return slices.Contains(ids, id) })
	for _, id := range ids {
		delete(e.pages, tabKey{client, id})
	}
	if len(e.sets[client]) == 0 {
		delete(e.sets, client)
	}
}

func intOf(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

// buildResult returns the result of one tool call, or an error if it has no
// handler. The caller holds e.mu.
func (e *Ext) buildResult(tool, client string, a toolArgs, r Reply) (map[string]any, *proto.Error) {
	if len(r.Result) > 0 {
		return mustObject(r.Result), nil
	}
	raw, ok := e.fixtures[cmp.Or(r.Fixture, tool)]
	if !ok {
		return nil, new(proto.MustError(proto.CodeCDPError, fmt.Sprintf("no handler for tool %q", tool),
			"Call a tool that the extension has.", proto.SourceBuiltin))
	}
	return e.fixtureResult(tool, client, a, raw, r.Patch), nil
}

func (e *Ext) fixtureResult(tool, client string, a toolArgs, raw, patch []byte) map[string]any {
	m := mustObject(raw)
	e.substitute(tool, client, a, m)
	if len(patch) == 0 {
		return m
	}
	merged, _ := mergePatch(m, mustObject(patch)).(map[string]any)
	return merged
}

// The answers of spec 17.3 that a test can give with SetTool or in a Script.

// Covered returns the covered failure of a click on a ref under another element.
// The failure page names the cover (spec 17.3, Click, item 2).
func Covered(role, name string) Reply {
	return Reply{
		Error: new(proto.MustError(proto.CodeCovered, "Another element covers the target.",
			"Another element covers the target. Scroll, close the cover, or call read_page again.", proto.SourceBuiltin)),
		Page: &proto.FailurePage{Untrusted: true, Cover: &proto.PageCover{Role: role, Name: name}},
	}
}

// DialogOpen returns the dialog_open failure of a request on a tab with an open
// dialog. The failure page holds the dialog (spec 17.3, Dialogs, item 4). A nil
// defaultPrompt leaves that key out.
func DialogOpen(dialogType, message string, defaultPrompt *string) Reply {
	return Reply{
		Error: new(proto.MustError(proto.CodeDialogOpen, "A dialog is open on this tab.",
			"Call act with action dialog.", proto.SourceBuiltin)),
		Page: &proto.FailurePage{Untrusted: true, Dialog: &proto.FailureDialog{
			Type: dialogType, Message: message, DefaultPrompt: defaultPrompt,
		}},
	}
}

// Stopped returns the failure of a request while the user has stopped the agent
// (spec 17.3, Stop, item 3).
func Stopped() Reply {
	return Reply{Error: new(proto.MustError(proto.CodeStopped, "The user stopped the agent.",
		"The user stopped the agent. Wait until the user resumes it in the side panel.", proto.SourceBuiltin))}
}

// MaskedType returns the answer of act type on a password field: use_type_secret,
// with masked true, because the call had text that the audit line must not show
// (spec 17.3, Type and key, item 1).
func MaskedType() Reply {
	return Reply{
		Error: new(proto.MustError(proto.CodeUseTypeSecret, "The target is a password field.",
			"This is a password field. Ask the user to type the password.", proto.SourceBuiltin)),
		Masked: new(true),
	}
}

// GroupLost returns a group_lost event for Send or for the events of a Reply. With
// no ids it names every tab of the client. Its client is the client of the call or
// of Send.
func GroupLost(ids ...int) json.RawMessage {
	tabs := any("$tabs")
	if len(ids) > 0 {
		tabs = ids
	}
	raw, _ := json.Marshal(map[string]any{"name": proto.EventGroupLost, "client": "$client", "tab_ids": tabs}) // These values always encode.
	return raw
}
