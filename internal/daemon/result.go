package daemon

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

// retryFix is the fix of a call that can pass on a second try.
const retryFix = "Call the tool again. If it fails again, ask the user to check Chrome."

// modelEvent is the part of an event that the model sees.
type modelEvent struct {
	Name   string `json:"name"`
	TabIDs []int  `json:"tab_ids,omitempty"`
	Reason string `json:"reason,omitempty"`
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
// and a value of another type fails the decode, so it cannot carry text.
type pageBlock struct {
	Untrusted       bool    `json:"untrusted"`
	URL             string  `json:"url"`
	Title           string  `json:"title"`
	SkippedEditable bool    `json:"skipped_editable,omitempty"`
	Text            *string `json:"text,omitempty"`
}

// successBlock is the text block of a success. Events is the first field, because
// a model reads it before the page.
type successBlock struct {
	Events  []modelEvent    `json:"events"`
	Browser browserHeader   `json:"browser"`
	TabID   *int            `json:"tab_id,omitempty"`
	Page    *pageBlock      `json:"page,omitempty"`
	Result  json.RawMessage `json:"result"`
}

// failureBlock is the text block of a failure. Events is the first field. Browser is
// the last field, so the code form keeps its start, and it is absent if the daemon
// does not know the browser (spec 17.1, Failure form). A failure stays small, so it
// has no tab_id and no page.
type failureBlock struct {
	Events  []modelEvent      `json:"events"`
	Code    proto.ErrorCode   `json:"code"`
	Message string            `json:"message"`
	Fix     string            `json:"fix"`
	Source  proto.ErrorSource `json:"source"`
	Browser *browserHeader    `json:"browser,omitempty"`
}

// innerResult is the part of a successful Reply that the block uses. browser_id,
// the flat browser_status fields, and cdp have no field here, so they cannot pass.
type innerResult struct {
	TabID  *int            `json:"tab_id"`
	Page   *pageBlock      `json:"page"`
	Result json.RawMessage `json:"result"`
}

// composed is what the call record needs from a result.
type composed struct {
	Code   proto.ErrorCode
	CDP    []string
	Method string
	URL    string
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

// respond returns the MCP result of o. It empties the event queue into the block,
// unless ctx ended, because the client drops that result and the events would be
// lost. It fills the call record, so a handler does not.
func (d *Daemon) respond(ctx context.Context, o toolOutcome) *mcp.CallToolResult {
	var events []proto.Envelope
	if ctx.Err() == nil {
		events = d.events.Drain()
	}
	block, sum := compose(o, events, hostName())
	rec := callFrom(ctx)
	rec.Code, rec.CDP, rec.Method = sum.Code, sum.CDP, sum.Method
	if sum.URL != "" {
		rec.URL = sum.URL
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(block)}},
		IsError: sum.Code != "",
	}
}

// compose returns the text block of o. sum.Code is set only for a failure. A Reply
// that breaks the wire contract becomes cdp_error.
func compose(o toolOutcome, events []proto.Envelope, host string) ([]byte, composed) {
	var sum composed
	list := modelEvents(events)
	sum.CDP = o.Reply.Envelope.CDP
	inner, refusal := readReply(o)
	var value any
	if refusal != nil {
		sum.Code = refusal.Code
		value = failureBlock{
			Events:  list,
			Code:    refusal.Code,
			Message: refusal.Message,
			Fix:     refusal.Fix,
			Source:  refusal.Source,
			Browser: failureHeader(o.Reply.Browser, host),
		}
	} else {
		sum.Method = resultMethod(inner.Result)
		if inner.Page != nil {
			sum.URL = inner.Page.URL
		}
		value = successBlock{
			Events:  list,
			Browser: browserHeaderOf(o.Reply.Browser, host),
			TabID:   inner.TabID,
			Page:    inner.Page,
			Result:  inner.Result,
		}
	}
	// These values always encode. A result from the browser passed a decode with one
	// level more than the block has, and a handler builds a Result far under the
	// 10,000 levels of JSON.
	block, _ := proto.EncodeValue(value)
	return block, sum
}

// readReply returns the checked inner result of o, or the refusal that goes to the
// model.
func readReply(o toolOutcome) (innerResult, *proto.Error) {
	env := o.Reply.Envelope
	if env.OK != nil && !*env.OK {
		if e := readFailure(env); e != nil {
			return innerResult{}, e
		}
	} else if inner, ok := readSuccess(o); ok {
		return inner, nil
	}
	return innerResult{}, new(badResponse())
}

// readFailure returns the error of a failed reply, which passes as it is if it has
// all its fields. It returns nil if it does not.
func readFailure(env proto.Envelope) *proto.Error {
	if env.Error == nil {
		return nil
	}
	e, err := proto.NewError(env.Error.Code, env.Error.Message, env.Error.Fix, env.Error.Source)
	if err != nil {
		return nil
	}
	return &e
}

// readSuccess returns the checked inner result of o. It reports false if o breaks
// the wire contract.
func readSuccess(o toolOutcome) (innerResult, bool) {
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
	if inner.Page != nil && (inner.TabID == nil || !inner.Page.Untrusted) {
		return innerResult{}, false
	}
	if inner.Page != nil && inner.Page.SkippedEditable && inner.Page.Text == nil {
		return innerResult{}, false
	}
	if o.Result != nil {
		inner.Result = o.Result
	}
	result, ok := cleanResult(inner.Result)
	if !ok {
		return innerResult{}, false
	}
	inner.Result = result
	return inner, true
}

// cleanResult removes the keys that the model must not see. Absent and null give
// {}. It reports false if raw is not an object.
func cleanResult(raw json.RawMessage) (json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if len(raw) > 0 && json.Unmarshal(raw, &fields) != nil {
		return nil, false
	}
	if fields == nil {
		return json.RawMessage("{}"), true
	}
	delete(fields, "cdp")
	delete(fields, "browser_id")
	out, _ := proto.EncodeValue(fields) // These values always encode.
	return out, true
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
// schema needs an array.
func modelEvents(events []proto.Envelope) []modelEvent {
	list := make([]modelEvent, 0, len(events))
	for _, e := range events {
		list = append(list, modelEvent{Name: e.Name, TabIDs: e.TabIDs, Reason: e.Reason})
	}
	return list
}

// badResponse returns the refusal of a Reply that breaks the wire contract.
func badResponse() proto.Error {
	return proto.MustError(proto.CodeCDPError, "the browser sent a bad response", retryFix, proto.SourceBuiltin)
}
