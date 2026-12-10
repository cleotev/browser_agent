package daemon

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
)

// The MCP methods that the middleware reads.
const (
	methodCall       = "tools/call"
	methodInitialize = "initialize"
)

// loopLimit is the count of identical failed calls before a refusal (rule R5).
const loopLimit = 3

// callKey is the key of one call in the loop counts.
type callKey = [sha256.Size]byte

// recordKey is the context key of a callRecord.
type recordKey struct{}

// callRecord holds the facts of one tools/call for the audit log. The middleware
// makes it and writes the start line, respond fills the end of it, and the
// middleware writes the end line from it. Head and Args hold raw values, and the loop
// key reads Args. start and end mask them, so a line must come from those two (spec
// section 6, item 8).
type callRecord struct {
	audit.Head // head sets Event and TS for each line, and masks Tool and URL.

	Method  string
	Args    json.RawMessage
	Start   time.Time
	CDP     []string // nil means null: no list is known. See route.
	Code    proto.ErrorCode
	Masked  bool // The masked of the response (spec 17.3, Envelope). respond sets it.
	NoCount bool // A handler sets it for a call that the loop breaker must skip.

	// The prompt keys of the end line (spec 17.4, Audit). sendStep sets prompts, each
	// prompt that the call met, in order, also over the two steps of type_secret, and
	// Answer, the answer of the last one. end gives the rules of each prompt, and the
	// source and the site of the last one. Joined is true for a call that took the
	// outcome of a wait that another call opened. Site, if a handler sets it, wins
	// over the site of a prompt: type_secret sets the site of its secret.
	prompts []proto.Grant
	Answer  string
	Joined  bool
	Site    string

	// Policy is the eight policy values. Only a browser_status call has it: newRecord
	// sets it, and the handler gives the same values in its result.
	Policy *policyStatus

	// pin is the link of the first send of the call, after a step of sendStep, or nil.
	// Each send of a later step goes to it (spec 17.4, The wait, item 7). It is in no
	// line. Each tools/call has a record (recordCall), so the pin lasts over the steps;
	// a handler run with no record gets a new record at each step.
	pin *link
}

// callOf returns the tools/call in req, and reports false for any other request.
func callOf(method string, req mcp.Request) (*mcp.CallToolRequest, bool) {
	call, ok := req.(*mcp.CallToolRequest)
	return call, ok && method == methodCall && call.Params != nil
}

// callFrom returns the record on ctx. With no record it returns a throwaway one,
// so a caller never checks for nil.
func callFrom(ctx context.Context) *callRecord {
	if rec, ok := ctx.Value(recordKey{}).(*callRecord); ok {
		return rec
	}
	return &callRecord{}
}

// recordCall reads the client name on every request. For each tools/call it puts a
// callRecord on the ctx and writes the audit lines around next, so a call that a
// later middleware refuses has both lines. A call that the SDK refuses before the
// middleware has none. It reads the name again after initialize, because the SDK
// sets the session params inside next.
func (d *Daemon) recordCall(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		d.observeClient(req)
		var rec *callRecord
		if call, ok := callOf(method, req); ok {
			rec = d.newRecord(call)
			ctx = context.WithValue(ctx, recordKey{}, rec)
			d.writeAudit(rec.start(d.tools[call.Params.Name]))
		}
		res, err := next(ctx, method, req)
		if rec != nil {
			d.writeAudit(rec.end(err))
		}
		if method == methodInitialize {
			d.observeClient(req)
		}
		return res, err
	}
}

// newRecord returns the record of call. It takes the URL from the arguments, so a
// call that ends before its handler has one on both lines. A tool with no URL field
// on its allow list has none.
func (d *Daemon) newRecord(call *mcp.CallToolRequest) *callRecord {
	args := canonicalArgs(call.Params.Arguments)
	rec := &callRecord{
		Head: audit.Head{
			ID:         newID(),
			Client:     d.cfg.Identity.Name(),
			ClientPath: d.cfg.Identity.Path(),
			Tool:       call.Params.Name,
			URL:        headURL(d.tools[call.Params.Name], args),
		},
		Args:  args,
		Start: time.Now(),
	}
	// The end line of each browser_status call has the policy values, also of a
	// call that ends before its handler (spec 17.4, Policy files, item 8).
	if call.Params.Name == toolStatus {
		p := d.policyNow().status
		rec.Policy = &p
	}
	return rec
}

// urlArg returns the url argument, or "" if args has no string url.
func urlArg(args json.RawMessage) string {
	values, _, _ := topFields(args)
	s, _ := jsonString(values["url"])
	return s
}

// head returns the keys that both audit lines of r have, as of now, with Tool and URL
// masked.
func (r *callRecord) head(event string) audit.Head {
	h := r.Head
	h.Event, h.TS = event, audit.Stamp(time.Now())
	h.Tool, h.URL = maskTool(h.Tool), maskURL(h.URL)
	return h
}

// start returns the start line of r. def is nil for a tool that the daemon does not
// have.
func (r *callRecord) start(def *toolDef) audit.Start {
	return audit.Start{Head: r.head(audit.EventStart), Args: maskArgs(def, r.Args)}
}

// end returns the end line of r. err is the Go error of next, which has no code of
// its own.
func (r *callRecord) end(err error) audit.End {
	code := string(r.Code)
	switch {
	case code != "":
	case err != nil:
		code = audit.CodeProtocolError
	default:
		code = audit.CodeOK
	}
	e := audit.End{
		Head:   r.head(audit.EventEnd),
		MS:     time.Since(r.Start).Milliseconds(),
		Code:   code,
		Method: r.Method,
		Masked: r.Masked,
		CDP:    r.CDP,
		Answer: r.Answer,
		Joined: r.Joined,
		Site:   r.Site,
	}
	for _, f := range r.prompts {
		e.Rules = append(e.Rules, f.Rules...)
	}
	if n := len(r.prompts); n > 0 {
		last := r.prompts[n-1]
		e.Source, e.Site = string(last.Source), cmp.Or(r.Site, last.Site)
	}
	e.Summary = r.Policy // Apart from the literal, so a new key of End does not move it.
	return e
}

// writeAudit adds line to the log. A failure warns once and the call goes on,
// because the log must not stop the agent.
func (d *Daemon) writeAudit(line audit.Line) {
	if err := d.audit.Write(line); err != nil {
		d.warnAudit(err)
	}
}

// warnAudit logs the first failure of the audit log.
func (d *Daemon) warnAudit(err error) {
	d.auditWarn.Do(func() { d.logf("audit log: %v", err) })
}

// observeClient gives the client name of req to the identity, and sends a repeat
// hello if the name changed.
func (d *Daemon) observeClient(req mcp.Request) {
	r, ok := req.(interface{ ClientInfo() *mcp.Implementation })
	if ok && d.cfg.Identity.Observe(r.ClientInfo()) {
		d.SendHello()
	}
}

// breakLoop refuses a call that failed loopLimit times, and answers an unknown tool
// with bad_args in place of the protocol error of the SDK. An unknown tool never
// reaches next, so it counts the same as a known one. The SDK gives a typed nil
// result for some failures, so the nil check comes after the type assertion. A
// cancelled handler still sends a normal result, so ctx.Err() tells which it was,
// and a cancelled call neither counts nor clears, because the client drops its
// result. Two identical calls in flight can pass together, because the count goes
// up at the end of a call. A stopped answer does not count, because the user ended
// the call and the same call passes after Resume (spec 17.3, Stop, item 5). A tool
// that a policy file bans gets tool_blocked, before the check for a known name and
// before the argument checks, so the ban holds for each call by name, also of a
// tool that a setting turned off (spec 17.6, S15 and E10).
func (d *Daemon) breakLoop(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		call, ok := callOf(method, req)
		if !ok {
			return next(ctx, method, req)
		}
		rec := callFrom(ctx)
		key := loopKey(call.Params.Name, rec.Args)
		if d.loop.stopped(key) {
			return d.respond(ctx, "", failed(repeatedFailure())), nil
		}

		var res mcp.Result
		var err error
		name := call.Params.Name
		if source, blocked := d.blockedTool(name); blocked {
			res = d.respond(ctx, "", failed(toolBlocked(name, source)))
		} else if _, known := d.tools[name]; known {
			res, err = next(ctx, method, req)
		} else {
			res = d.respond(ctx, "", failed(unknownTool(d.toolNames())))
		}

		cr, _ := res.(*mcp.CallToolResult)
		switch {
		case ctx.Err() != nil:
		case err == nil && cr != nil && !cr.IsError:
			d.loop.reset()
		case !rec.NoCount && rec.Code != proto.CodeBindDeclined && rec.Code != proto.CodeStopped:
			d.loop.add(key)
		}
		return res, err
	}
}

// loopKey returns the key of a call from its canonical arguments. The spec key also
// has the client and the tab id. A daemon serves one client, and the tab id is
// inside the arguments. The hash keeps a run of large failed calls from holding
// memory.
func loopKey(tool string, args json.RawMessage) callKey {
	return sha256.Sum256(append([]byte(tool+"\x00"), args...))
}

// loopCounts holds the failures of each call key. It is safe for concurrent use.
type loopCounts struct {
	mu    sync.Mutex
	fails map[callKey]int
}

// stopped reports whether key has reached the limit.
func (c *loopCounts) stopped(key callKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fails[key] >= loopLimit
}

// add counts one failure of key.
func (c *loopCounts) add(key callKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fails == nil {
		c.fails = make(map[callKey]int)
	}
	c.fails[key]++
}

// reset clears all counts. A success of any tool does this, so a good
// browser_launch does not leave a later navigate refused.
func (c *loopCounts) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.fails)
}

// repeatedFailure returns the refusal of every identical call after the third
// failure, until a success clears the counts.
func repeatedFailure() proto.Error {
	return proto.MustError(proto.CodeRepeatedFailure, "stop: repeated failure",
		"Do not repeat this call. Change the arguments, or ask the user.", proto.SourceBuiltin)
}

// unknownTool returns the refusal of a tool name that is not in names. It does not
// echo the name. With launch false, names has no browser_launch, and names has no
// tool that a policy file bans.
func unknownTool(names []string) proto.Error {
	return fieldRefusal("unknown tool", "Call one of these tools: "+strings.Join(names, ", ")+".")
}

// toolBlocked returns the refusal of a tool that a policy file bans (spec 17.6, S15).
// name is a name of the tool table, so the message can hold it.
func toolBlocked(name string, source proto.ErrorSource) proto.Error {
	return proto.MustError(proto.CodeToolBlocked, "the tool "+name+" is blocked",
		"Ask the user. A policy blocks this tool.", source)
}
