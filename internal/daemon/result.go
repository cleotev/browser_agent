package daemon

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

// retryFix is the fix of a call that can pass on a second try.
const retryFix = "Call the tool again. If it fails again, ask the user to check Chrome."

// The hints of spec 17.3 (Results, item 7). They are tool texts, so they go in
// result and not in page.
const (
	hintCanvasOn  = "This page draws on a canvas. Use screenshot, then act with a point."
	hintCanvasOff = "This page draws on a canvas. Screenshots are off. The user can set screenshots = true in the config."
	hintNoItems   = "The page has no interactive items. Call page_text, or call wait_for with until idle, then read again."
	hintNoMatch   = "No match. Call read_page with filter all."
)

// dialogTypes are the values of the type of a dialog_open page.
var dialogTypes = []string{proto.DialogAlert, proto.DialogConfirm, proto.DialogPrompt, proto.DialogBeforeUnload}

// modelEvent is the part of an event that the model sees.
// TabID is a pointer, because tab 0 is valid.
type modelEvent struct {
	Name   string `json:"name"`
	TabID  *int   `json:"tab_id,omitempty"`
	TabIDs []int  `json:"tab_ids,omitempty"`
	Reason string `json:"reason,omitempty"`
	Answer string `json:"answer,omitempty"`
}

// browserHeader is the browser key of a success and of a failure that names its
// browser. Label and Profile are null for an unpaired browser.
type browserHeader struct {
	Name          string  `json:"name"`
	Label         *string `json:"label"`
	OS            string  `json:"os"`
	Host          string  `json:"host"`
	Profile       *string `json:"profile"`
	ChromeVersion string  `json:"chrome_version"`
}

// pageBlock is the only place for strings that a page controls. SkippedEditable comes
// before Text, because a model reads it before a long text. A false value is left out,
// and a value of another type fails the decode, so it cannot carry text. An empty
// Items or Matches stays [], because an empty read is an answer (UC38).
// InjectionMatch is the match of the detector, and only the daemon sets it (D67):
// scanPages clears the value of the browser before the scan. The six keys after
// Dialog are the page keys of the P1 tools (spec 17.5, D13, AM40). An empty list
// stays [] too, as the requests of the first network_read.
type pageBlock struct {
	Untrusted       bool           `json:"untrusted"`
	URL             string         `json:"url"`
	Title           string         `json:"title"`
	InjectionMatch  string         `json:"injection_match,omitempty"`
	SkippedEditable bool           `json:"skipped_editable,omitempty"`
	Text            *string        `json:"text,omitempty"`
	Items           []pageItem     `json:"items,omitzero"`
	Matches         []pageMatch    `json:"matches,omitzero"`
	Dialog          *pageDialog    `json:"dialog,omitempty"`
	Console         []pageConsole  `json:"console,omitzero"`
	Requests        []pageRequest  `json:"requests,omitzero"`
	Headers         *pageHeaders   `json:"headers,omitempty"`
	Script          *string        `json:"script,omitempty"`
	Clipboard       *string        `json:"clipboard,omitempty"`
	Downloads       []pageDownload `json:"downloads,omitzero"`
}

// pageConsole is one entry of console_read (spec 17.5, D19). URL is absent when the
// entry has none (AM64).
type pageConsole struct {
	Level  string `json:"level"`
	Source string `json:"source"`
	Text   string `json:"text"`
	URL    string `json:"url,omitempty"`
}

// pageRequest is one request of network_read (spec 17.5, D20). Status is a pointer,
// because 0 is a status, and it is absent while no response came. Error is the
// errorText of a failed load, and absent if not (AM46, AM64).
type pageRequest struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	URL    string `json:"url"`
	Status *int   `json:"status,omitempty"`
	Type   string `json:"type"`
	Error  string `json:"error,omitempty"`
}

// headerPair is one header of a request or of its response (spec 17.5, D20).
type headerPair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// pageHeaders are the headers of the network_read with an id (spec 17.5, D20, AM37).
// goodPage needs both lists.
type pageHeaders struct {
	Request  []headerPair `json:"request"`
	Response []headerPair `json:"response"`
}

// pageDownload is one download of downloads_list (spec 17.5, D29, D30). Path is
// absent while the file has none, as for a held download (AM64).
type pageDownload struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	URL   string `json:"url"`
	State string `json:"state"`
}

// pageItem is one item of read_page, or of an act that changed the page (spec 17.3,
// Results, item 1). Frame is absent for the top frame.
type pageItem struct {
	Ref   string   `json:"ref"`
	Role  string   `json:"role"`
	Name  string   `json:"name"`
	Value *string  `json:"value,omitempty"`
	State []string `json:"state,omitzero"`
	Frame string   `json:"frame,omitempty"`
}

// pageMatch is one match of find, in page order (spec 17.3, Results, item 2).
type pageMatch struct {
	Ref   string `json:"ref"`
	Role  string `json:"role"`
	Name  string `json:"name"`
	Frame string `json:"frame,omitempty"`
}

// pageDialog is the dialog that an act opened (spec 17.3, Dialogs, item 3). Its type
// is a tool field, so it is in result.
type pageDialog struct {
	Message       string  `json:"message"`
	DefaultPrompt *string `json:"default_prompt,omitempty"`
}

// successBlock is the text block of a success. Events is the first field, because
// a model reads it before the page. InjectionSuspected is a tool field beside the
// header, before the page, for the same reason, and false is left out (spec 17.4,
// Injection, modes, categories, item 1).
type successBlock struct {
	Events             []modelEvent    `json:"events"`
	Browser            browserHeader   `json:"browser"`
	TabID              *int            `json:"tab_id,omitempty"`
	InjectionSuspected bool            `json:"injection_suspected,omitempty"`
	Page               *pageBlock      `json:"page,omitempty"`
	Result             json.RawMessage `json:"result"`
}

// failureBlock is the text block of a failure. Events is the first field. Browser is
// the last field, so the code form keeps its start, and it is absent if the daemon
// does not know the browser (spec 17.1, Failure form). A failure stays small, so it
// has no tab_id, and its page holds only the cover or the dialog (spec 17.3, Failure
// page).
type failureBlock struct {
	Events  []modelEvent       `json:"events"`
	Code    proto.ErrorCode    `json:"code"`
	Message string             `json:"message"`
	Fix     string             `json:"fix"`
	Source  proto.ErrorSource  `json:"source"`
	Page    *proto.FailurePage `json:"page,omitempty"`
	Browser *browserHeader     `json:"browser,omitempty"`
}

// innerResult is the part of a successful Reply that the block uses. browser_id,
// the flat browser_status fields, and cdp have no field here, so they cannot pass.
// image is the PNG that readSuccess took out of a screenshot result, and hits are
// the pages with a tab that the detector marked. A marked page with no tab, the page
// of downloads_list, has its injection_match and no hit (spec 17.5, AM40).
type innerResult struct {
	TabID  *int            `json:"tab_id"`
	Page   *pageBlock      `json:"page"`
	Result json.RawMessage `json:"result"`
	image  []byte
	hits   []injectionHit
}

// composeArgs is what compose needs besides the outcome. Tool selects the hint, the
// image block, and the tabs of tab_list, and Screenshots selects the canvas hint.
// Steps run on each page string before the detector (see scanPages), and on each
// string of the page of a failure (eachFailureString).
type composeArgs struct {
	Tool        string
	Host        string
	Screenshots bool
	Steps       []pageStep
}

// composed is what the call record and the MCP result need from a result. Image is
// the PNG of a screenshot, for the image block after the text block. Hits are the
// tabs that get set_tab_mode before the result returns.
type composed struct {
	Code   proto.ErrorCode
	CDP    []string
	Method string
	URL    string
	Masked bool
	Image  []byte
	Hits   []injectionHit
}

// hostName is the host key of the browser header.
var hostName = sync.OnceValue(func() string {
	host, _ := os.Hostname() // An empty host is valid, and a call must not fail for it.
	return trimHost(host)
})

// trimHost removes the suffix that macOS adds to the name.
func trimHost(host string) string { return strings.TrimSuffix(host, ".local") }

// browserHeaderOf returns the header of b.
func browserHeaderOf(b *Browser, host string) browserHeader {
	h := browserHeader{Name: b.Name, OS: b.OS, Host: host, ChromeVersion: b.ChromeVersion}
	if b.Paired {
		h.Label, h.Profile = &b.Label, &b.ProfileDirectory
	}
	return h
}

// failureHeader returns the browser key of a failure, or nil if the daemon does not
// know the browser. A browser with no name in the table and no record has nothing to
// show, so a header would tell the model nothing.
func failureHeader(b *Browser, host string) *browserHeader {
	if b == nil || (b.Name == "" && !b.Paired) {
		return nil
	}
	return new(browserHeaderOf(b, host))
}

// respond returns the MCP result of o, an outcome of tool: the text block, and for
// a screenshot one image block after it (D28). tool is "" for a call that the daemon
// refused before any handler. It empties the event queue into the block, unless ctx
// ended, because the client drops that result and the events would be lost. It
// fills the call record, so a handler does not. A page that the detector marked
// gets set_tab_mode before the result returns, also for a cancelled call.
func (d *Daemon) respond(ctx context.Context, tool string, o toolOutcome) *mcp.CallToolResult {
	var events []proto.Envelope
	if ctx.Err() == nil {
		events = d.events.Drain()
	}
	rec := callFrom(ctx)
	block, sum := compose(o, events, composeArgs{Tool: tool, Host: hostName(), Screenshots: d.cfg.Settings.Screenshots, Steps: d.sentSteps()})
	if len(sum.Hits) > 0 {
		d.markTabs(o.Reply.Browser.ID, sum.Hits) // Only a success has hits, and it has a browser.
	}
	rec.Code, rec.CDP, rec.Method, rec.Masked = sum.Code, sum.CDP, sum.Method, sum.Masked
	if sum.URL != "" {
		rec.URL = sum.URL
	}
	content := []mcp.Content{&mcp.TextContent{Text: string(block)}}
	if sum.Image != nil {
		// The SDK encodes Data as base64, so it holds the PNG bytes.
		content = append(content, &mcp.ImageContent{Data: sum.Image, MIMEType: "image/png"})
	}
	return &mcp.CallToolResult{Content: content, IsError: sum.Code != ""}
}

// compose returns the text block of o. sum.Code is set only for a failure. A Reply
// that breaks the wire contract becomes cdp_error. Masked comes from the reply on
// every path, because a refused type still had text that the audit line must not
// show (D29).
func compose(o toolOutcome, events []proto.Envelope, v composeArgs) ([]byte, composed) {
	var sum composed
	list := modelEvents(events)
	env := o.Reply.Envelope
	sum.CDP = env.CDP
	sum.Masked = env.Masked != nil && *env.Masked
	inner, refusal, page := readReply(o, v)
	var value any
	if refusal != nil {
		sum.Code = refusal.Code
		value = failureBlock{
			Events:  list,
			Code:    refusal.Code,
			Message: refusal.Message,
			Fix:     refusal.Fix,
			Source:  refusal.Source,
			Page:    eachFailureString(page, v.Steps),
			Browser: failureHeader(o.Reply.Browser, v.Host),
		}
	} else {
		sum.Method = resultMethod(inner.Result)
		if inner.Page != nil {
			sum.URL = inner.Page.URL
		}
		sum.Image, sum.Hits = inner.image, inner.hits
		value = successBlock{
			Events:             list,
			Browser:            browserHeaderOf(o.Reply.Browser, v.Host),
			TabID:              inner.TabID,
			InjectionSuspected: len(inner.hits) > 0 || (inner.Page != nil && inner.Page.InjectionMatch != ""),
			Page:               inner.Page,
			Result:             inner.Result,
		}
	}
	// These values always encode. A result from the browser passed a decode with one
	// level more than the block has, and a handler builds a Result far under the
	// 10,000 levels of JSON.
	block, _ := proto.EncodeValue(value)
	return block, sum
}

// readReply returns the checked inner result of o, or the refusal that goes to the
// model with its page.
func readReply(o toolOutcome, v composeArgs) (innerResult, *proto.Error, *proto.FailurePage) {
	env := o.Reply.Envelope
	if env.OK != nil && !*env.OK {
		if e, ok := readFailure(env); ok {
			return innerResult{}, &e, env.Page
		}
	} else if inner, ok := readSuccess(o, v); ok {
		return inner, nil, nil
	}
	return innerResult{}, new(badResponse()), nil
}

// readFailure returns the error of a failed reply, which passes as it is if it has
// all its fields and its page, if any, fits the code. It reports false if not.
func readFailure(env proto.Envelope) (proto.Error, bool) {
	if env.Error == nil {
		return proto.Error{}, false
	}
	e, err := proto.NewError(env.Error.Code, env.Error.Message, env.Error.Fix, env.Error.Source)
	if err != nil || (env.Page != nil && !goodFailurePage(e.Code, *env.Page)) {
		return proto.Error{}, false
	}
	return e, true
}

// goodFailurePage reports whether p can go with a failure of code (spec 17.3,
// Failure page): untrusted, with a cover for covered or a dialog for dialog_open,
// and never both.
func goodFailurePage(code proto.ErrorCode, p proto.FailurePage) bool {
	switch {
	case !p.Untrusted:
		return false
	case p.Cover != nil && p.Dialog == nil:
		return code == proto.CodeCovered
	case p.Dialog != nil && p.Cover == nil:
		return code == proto.CodeDialogOpen && slices.Contains(dialogTypes, p.Dialog.Type)
	}
	return false
}

// goodPage reports whether p keeps the wire contract of a page: untrusted,
// skipped_editable only with a text, and headers only with both lists, so a list is
// never null in the block.
func goodPage(p *pageBlock) bool {
	return p.Untrusted && !(p.SkippedEditable && p.Text == nil) &&
		(p.Headers == nil || (p.Headers.Request != nil && p.Headers.Response != nil))
}

// readSuccess returns the checked inner result of o, with the hits of the detector
// (scanPages). It reports false if o breaks the wire contract.
func readSuccess(o toolOutcome, v composeArgs) (innerResult, bool) {
	env := o.Reply.Envelope
	if env.OK == nil || o.Reply.Browser == nil {
		return innerResult{}, false
	}
	var inner innerResult
	if len(env.Result) > 0 && json.Unmarshal(env.Result, &inner) != nil {
		return innerResult{}, false
	}
	if inner.TabID != nil && *inner.TabID < 0 {
		return innerResult{}, false
	}
	// A page with no tab passes only with downloads, the page of downloads_list
	// (AM6, AM40), as the MCP schema has it. downloads null is no list.
	if inner.Page != nil && (!goodPage(inner.Page) || (inner.TabID == nil && inner.Page.Downloads == nil)) {
		return innerResult{}, false
	}
	if o.Result != nil {
		inner.Result = o.Result
	}
	fields, ok := cleanResult(inner.Result)
	if !ok || !scanPages(&inner, fields, v) {
		return innerResult{}, false
	}
	if v.Tool == "screenshot" {
		if inner.image, ok = takeImage(fields); !ok {
			return innerResult{}, false
		}
	}
	if hint := hintOf(v, fields, inner.Page); hint != "" {
		fields["hint"], _ = proto.EncodeValue(hint) // A string always encodes.
	}
	inner.Result, _ = proto.EncodeValue(fields) // These values always encode.
	return inner, true
}

// cleanResult returns the keys of raw that the model may see. Absent and null give
// no keys. It reports false if raw is not an object. masked goes only to the audit
// line (D29), and hint and the two keys of the detector are keys of the daemon (D67),
// so the browser cannot set any of them.
func cleanResult(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if len(raw) > 0 && json.Unmarshal(raw, &fields) != nil {
		return nil, false
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	for _, key := range []string{"cdp", "browser_id", "masked", "hint", "injection_suspected", "injection_match"} {
		delete(fields, key)
	}
	return fields, true
}

// listTab is one tab of a tab_list result. Its page is a page block, so the walk
// reaches its strings.
type listTab struct {
	TabID *int       `json:"tab_id"`
	Page  *pageBlock `json:"page"`
}

// scanPages runs the walk on each page of a result: the page of inner, and for
// tab_list the page of each tab in fields, which it encodes again. A tab page is a
// page block, so a key that the schema does not name drops out, as it does for the
// top page. It clears the injection_match of each page first, so the browser cannot
// set it, and it keeps one hit for each marked page with a tab, with that tab. A
// marked page with no tab, the page of downloads_list, keeps only its
// injection_match, which sets injection_suspected, and no hit, so no tab gets a mode
// (spec 17.5, AM40). The detector is the last step, so a step of v.Steps, such as
// the secret step of #258, changes what it scans and what a match can hold (ruling
// R7 (2)). It reports false if the tabs of a tab_list break the wire contract, so no
// tab passes unscanned.
func scanPages(inner *innerResult, fields map[string]json.RawMessage, v composeArgs) bool {
	var tabs []listTab
	if raw, ok := fields["tabs"]; ok && v.Tool == "tab_list" {
		if json.Unmarshal(raw, &tabs) != nil {
			return false
		}
		for _, tab := range tabs {
			if tab.TabID == nil || *tab.TabID < 0 || tab.Page == nil || !goodPage(tab.Page) {
				return false
			}
		}
	}
	all := tabs
	if inner.Page != nil { // readSuccess checked that a page has a tab, or downloads.
		all = append([]listTab{{TabID: inner.TabID, Page: inner.Page}}, tabs...)
	}
	for _, tab := range all {
		tab.Page.InjectionMatch = ""
		eachPageString(tab.Page, append(slices.Clip(v.Steps), detectStep(tab.Page))...)
		if m := tab.Page.InjectionMatch; m != "" && tab.TabID != nil {
			inner.hits = append(inner.hits, injectionHit{TabID: *tab.TabID, Match: m})
		}
	}
	if tabs != nil { // An absent or null list stays as it came.
		fields["tabs"], _ = proto.EncodeValue(tabs) // These values always encode.
	}
	return true
}

// pageStep is one step of the walk over the strings of a page. It gets whether the
// string is a URL, and the string, and it returns the string to keep. A step that
// needs the page, as the detector does, is made for each page (detectStep).
type pageStep func(url bool, s string) string

// eachPageString is the one walk over the strings of a page (ruling R7 (2)), and
// scanPages runs it on each page of a result. It visits, in this order: url, title,
// text, the name and the value of each item, the name of each match, the message
// and the default prompt of the dialog, the text and the url of each console entry,
// the method, the url, the type, and the error of each request, the name and the
// value of each request header and then of each response header, script,
// clipboard, and the name, the path, and the url of each download (spec 17.5, D13,
// AM40). Each url and each header value goes as a URL. An absent optional string
// is "", which each step keeps "", so it stays absent. The request id and the enum
// words are not page text. It gives each string to each step in turn, and each
// step sees each string, also after a hit of the detector.
func eachPageString(p *pageBlock, steps ...pageStep) {
	visit := func(url bool, s *string) {
		for _, step := range steps {
			*s = step(url, *s)
		}
	}
	visit(true, &p.URL)
	visit(false, &p.Title)
	if p.Text != nil {
		visit(false, p.Text)
	}
	for i := range p.Items {
		visit(false, &p.Items[i].Name)
		if p.Items[i].Value != nil {
			visit(false, p.Items[i].Value)
		}
	}
	for i := range p.Matches {
		visit(false, &p.Matches[i].Name)
	}
	if p.Dialog != nil {
		visit(false, &p.Dialog.Message)
		if p.Dialog.DefaultPrompt != nil {
			visit(false, p.Dialog.DefaultPrompt)
		}
	}
	for i := range p.Console {
		visit(false, &p.Console[i].Text)
		visit(true, &p.Console[i].URL)
	}
	for i := range p.Requests {
		r := &p.Requests[i]
		visit(false, &r.Method)
		visit(true, &r.URL)
		visit(false, &r.Type)
		visit(false, &r.Error)
	}
	if p.Headers != nil {
		// A header value goes as a URL: Referer, Location, Origin, and the :path of
		// HTTP/2 hold a URL, and a sent value in their query is escaped there. The URL
		// form of each step also covers the plain form.
		for _, list := range [][]headerPair{p.Headers.Request, p.Headers.Response} {
			for i := range list {
				visit(false, &list[i].Name)
				visit(true, &list[i].Value)
			}
		}
	}
	if p.Script != nil {
		visit(false, p.Script)
	}
	if p.Clipboard != nil {
		visit(false, p.Clipboard)
	}
	for i := range p.Downloads {
		d := &p.Downloads[i]
		visit(false, &d.Name)
		visit(false, &d.Path)
		visit(true, &d.URL)
	}
}

// eachFailureString returns a copy of the page of a failure with each step run on
// each of its strings: the role and the name of the cover, and the message and the
// default prompt of the dialog. The type of the dialog is a fixed word. The detector
// does not scan this page, so steps has only the steps of composeArgs. A nil page,
// or no step, gives p as it is.
func eachFailureString(p *proto.FailurePage, steps []pageStep) *proto.FailurePage {
	if p == nil || len(steps) == 0 {
		return p
	}
	visit := func(s *string) {
		for _, step := range steps {
			*s = step(false, *s)
		}
	}
	out := *p
	if p.Cover != nil {
		cover := *p.Cover
		visit(&cover.Role)
		visit(&cover.Name)
		out.Cover = &cover
	}
	if p.Dialog != nil {
		dialog := *p.Dialog
		visit(&dialog.Message)
		if p.Dialog.DefaultPrompt != nil {
			dialog.DefaultPrompt = new(*p.Dialog.DefaultPrompt)
			visit(dialog.DefaultPrompt)
		}
		out.Dialog = &dialog
	}
	return &out
}

// detectStep returns the step of the detector for p. It keeps the first hit of p in
// the injection_match of p, and it changes no string.
func detectStep(p *pageBlock) pageStep {
	return func(url bool, s string) string {
		if p.InjectionMatch != "" {
			return s
		}
		find := detect
		if url {
			find = detectURL
		}
		if m, ok := find(s); ok {
			p.InjectionMatch = m
		}
		return s
	}
}

// takeImage removes data from the fields of a screenshot result and returns the PNG
// that it encodes (D28). It reports false if data is not a base64 string of at
// least one byte. encoding/json decodes a []byte from standard base64, so the PNG
// comes out of the JSON string with no copy of the base64 text.
func takeImage(fields map[string]json.RawMessage) ([]byte, bool) {
	var image []byte
	err := json.Unmarshal(fields["data"], &image)
	delete(fields, "data")
	return image, err == nil && len(image) > 0
}

// hintOf returns the hint of a result (spec 17.3, Results, item 7), or "". The
// canvas hint wins over the empty-read hint, because a canvas page with no items
// needs a screenshot or a point, not a second read.
func hintOf(v composeArgs, fields map[string]json.RawMessage, page *pageBlock) string {
	switch v.Tool {
	case "read_page":
		var canvas bool
		_ = json.Unmarshal(fields["canvas"], &canvas) // A canvas of another type is no canvas.
		switch {
		case canvas && v.Screenshots:
			return hintCanvasOn
		case canvas:
			return hintCanvasOff
		case page == nil || len(page.Items) == 0:
			return hintNoItems
		}
	case "find":
		if page == nil || len(page.Matches) == 0 {
			return hintNoMatch
		}
	}
	return ""
}

// resultMethod returns the method key of a clean result, or "".
func resultMethod(raw json.RawMessage) string {
	var r struct {
		Method string `json:"method"`
	}
	json.Unmarshal(raw, &r) // A method of another type is no method.
	return r.Method
}

// modelEvents returns the events for the block. It is never nil, because the
// schema needs an array. Only debugger_detached has a reason: the MCP group_lost
// has name and tab_ids (spec 17.3, Events, item 3). Each other event in the queue
// is one of the four new events, with name and tab_id, and only download_done has
// an answer (spec 17.4, Hand over and CAPTCHA, item 9).
func modelEvents(events []proto.Envelope) []modelEvent {
	list := make([]modelEvent, 0, len(events))
	for _, e := range events {
		m := modelEvent{Name: e.Name}
		switch e.Name {
		case proto.EventDebuggerDetached:
			m.TabIDs, m.Reason = e.TabIDs, e.Reason
		case proto.EventGroupLost:
			m.TabIDs = e.TabIDs
		default:
			m.TabID = e.TabID
			if e.Name == proto.EventDownloadDone {
				m.Answer = e.Answer
			}
		}
		list = append(list, m)
	}
	return list
}

// badResponse returns the refusal of a Reply that breaks the wire contract.
func badResponse() proto.Error {
	return proto.MustError(proto.CodeCDPError, "the browser sent a bad response", retryFix, proto.SourceBuiltin)
}
