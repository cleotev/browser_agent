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

// The text of a bad response.
const (
	badResponseMessage = "the browser sent a bad response"
	badResponseFix     = "Call the tool again. If it fails again, ask the user to check Chrome."
)

// encodeFailed is the block for a result that does not encode.
const encodeFailed = `{"events":[],"code":"cdp_error","message":"` + badResponseMessage +
	`","fix":"` + badResponseFix + `","source":"builtin"}`

// modelEvent is the part of an event that the model sees.
type modelEvent struct {
	Name   string `json:"name"`
	TabIDs []int  `json:"tab_ids,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// browserHeader is the browser key of a success. Label and Profile are null for
// an unpaired browser.
type browserHeader struct {
	Name          string  `json:"name"`
	Label         *string `json:"label"`
	OS            string  `json:"os"`
	Host          string  `json:"host"`
	Profile       *string `json:"profile"`
	ChromeVersion string  `json:"chrome_version"`
}

// pageBlock is the only place for strings that a page controls.
type pageBlock struct {
	Untrusted bool    `json:"untrusted"`
	URL       string  `json:"url"`
	Title     string  `json:"title"`
	Text      *string `json:"text,omitempty"`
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

// failureBlock is the text block of a failure. Events is the first field.
type failureBlock struct {
	Events  []modelEvent      `json:"events"`
	Code    proto.ErrorCode   `json:"code"`
	Message string            `json:"message"`
	Fix     string            `json:"fix"`
	Source  proto.ErrorSource `json:"source"`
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

// browserHeaderOf returns the header of b. #16 uses it too.
func browserHeaderOf(b *Browser, host string) browserHeader {
	h := browserHeader{Name: b.Name, OS: b.OS, Host: host, ChromeVersion: b.ChromeVersion}
	if b.Paired {
		h.Label, h.Profile = &b.Label, &b.ProfileDirectory
	}
	return h
}

// respond returns the MCP result of o. It empties the event queue into the block,
// unless ctx ended, because the client drops that result and the events would be
// lost. It fills the call record, so a handler does not.
func (d *Daemon) respond(ctx context.Context, o toolOutcome) *mcp.CallToolResult {
	var events []proto.Envelope
	if ctx.Err() == nil {
		events = d.events.Drain()
	}
	block, isError, sum := compose(o, events, hostName())
	if block == nil {
		d.logf("result does not encode")
		block = []byte(encodeFailed)
	}
	rec := callFrom(ctx)
	rec.Code, rec.CDP, rec.Method = sum.Code, sum.CDP, sum.Method
	if sum.URL != "" {
		rec.URL = sum.URL
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(block)}},
		IsError: isError,
	}
}

// compose returns the text block of o and reports whether it is a failure. A Reply
// that breaks the wire contract becomes cdp_error. block is nil if it does not
// encode.
func compose(o toolOutcome, events []proto.Envelope, host string) (block []byte, isError bool, sum composed) {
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
	block, err := proto.EncodeValue(value)
	if err != nil {
		return nil, true, composed{Code: proto.CodeCDPError}
	}
	return block, refusal != nil, sum
}

// readReply returns the checked inner result of o, or the refusal that goes to the
// model. A failure from the browser passes as it is if it has all its fields.
func readReply(o toolOutcome) (innerResult, *proto.Error) {
	env := o.Reply.Envelope
	switch {
	case env.OK == nil:
		return innerResult{}, new(badResponse())
	case !*env.OK:
		if env.Error == nil {
			return innerResult{}, new(badResponse())
		}
		e, err := proto.NewError(env.Error.Code, env.Error.Message, env.Error.Fix, env.Error.Source)
		if err != nil {
			return innerResult{}, new(badResponse())
		}
		return innerResult{}, &e
	case o.Reply.Browser == nil:
		return innerResult{}, new(badResponse())
	}
	var inner innerResult
	if len(env.Result) > 0 && json.Unmarshal(env.Result, &inner) != nil {
		return innerResult{}, new(badResponse())
	}
	if inner.TabID != nil && *inner.TabID < 0 {
		return innerResult{}, new(badResponse())
	}
	if inner.Page != nil && (inner.TabID == nil || !inner.Page.Untrusted) {
		return innerResult{}, new(badResponse())
	}
	if o.Result != nil {
		inner.Result = o.Result
	}
	result, ok := cleanResult(inner.Result)
	if !ok {
		return innerResult{}, new(badResponse())
	}
	inner.Result = result
	return inner, nil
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
	out, err := proto.EncodeValue(fields)
	return out, err == nil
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
	return proto.MustError(proto.CodeCDPError, badResponseMessage, badResponseFix, proto.SourceBuiltin)
}
