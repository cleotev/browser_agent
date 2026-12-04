package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/secrets"
)

// form_fill (spec 17.5, form_fill; AM1, AM2, AM21, AM23, AM28, AM41, AM64). One call sets
// each field of a form with the refs of one read_page. An act type raises the generation
// of the tab, so the fields go in one inner request form_fill, and the generation goes up
// one time (AM1). For each secret field the daemon first sends the inner request
// secret_site, the first step of act type_secret, and reads the value from the secrets
// file. The model names only the key, and no result, log line, or error text of the
// daemon holds a value.

const toolFormFill = "form_fill"

func init() { toolOverrides[toolFormFill] = (*Daemon).formFill }

// formInput is one item of fields after checkArgs: ref and exactly one of the others.
type formInput struct {
	Ref    string  `json:"ref"`
	Value  *string `json:"value"`
	Option *string `json:"option"`
	Secret *string `json:"secret"`
}

// fillOutcome is one entry of result.fields (AM23, AM64): no fix and no source.
type fillOutcome struct {
	Index int        `json:"index"`
	Ref   string     `json:"ref"`
	OK    bool       `json:"ok"`
	Error *fillError `json:"error,omitempty"`
}

// fillError is the error of one field: the code and the message of its refusal.
type fillError struct {
	Code    proto.ErrorCode `json:"code"`
	Message string          `json:"message"`
}

// stepFieldCodes are the errors of a secret_site step that belong to its field (D-d): the
// ref or the node of the field (stale_ref of resolveRef and of a frame session with no URL,
// and secret_site_mismatch of a top page with no site key, extension/src/tools/secretSite.ts).
// Each other error of a step ends the call.
var stepFieldCodes = []proto.ErrorCode{proto.CodeStaleRef, proto.CodeSecretSiteMismatch}

// formFill is the handler of form_fill.
//
//  1. Each secret field, in order: the inner request secret_site with the tab, the ref,
//     and form_fill, through sendStep with the step name form_fill/<i>/secret_site, so each
//     step has its own loop key. An error of stepFieldCodes, and an error of
//     secrets.Lookup, is the outcome of that field, and the request leaves the field out
//     (D-d). Each other error ends the call as it is, with no form_fill request (AM2,
//     AM28). A client that dropped the call during a step gets no value typed.
//  2. One request form_fill through callTab, with each field that is left, each with its
//     index, and with field and secret (the top site of its step and the value) on each
//     secret field. It also goes with no field, so the result has the page header (AM23).
//  3. The result is the response, with the entries of step 1 in result.fields, in the
//     order of the client (withFieldErrors).
//
// Each request carries form_fill, the input of the client with no secret, field, or
// index, so the extension makes one grant hash of the steps and the request, also when
// the daemon leaves a field out (AM21, AM41). Each goes through callTab or callTabInner,
// so a tab in the blocked set sends nothing. The end line has site, the top site of the last step that
// passed, and the CDP lists of all requests, in order.
func (d *Daemon) formFill(ctx context.Context, args checkedArgs, req *mcp.CallToolRequest) toolOutcome {
	var call struct {
		Fields []formInput `json:"fields"`
	}
	_ = json.Unmarshal(args.Raw, &call) // checkArgs passed it.
	tab := *args.TabID
	input := make([]proto.FillInput, len(call.Fields))
	for i, it := range call.Fields {
		input[i] = proto.FillInput{Ref: it.Ref, Value: it.Value, Option: it.Option}
	}
	fields := make([]proto.FillField, 0, len(call.Fields)) // Never null on the wire (PR #520).
	var failed []fillOutcome
	var cdp []string // nil while no request has a known list, so a refusal of the daemon keeps null.
	rec := callFrom(ctx)
	stepped := false
	for i, it := range call.Fields {
		if it.Secret == nil {
			fields = append(fields, proto.FillField{Index: i, Ref: it.Ref, Value: it.Value, Option: it.Option})
			continue
		}
		stepped = true
		step := d.sendStep(ctx, req, toolFormFill+"/"+strconv.Itoa(i)+"/"+toolSecretSite, func(ctx context.Context) Reply {
			return d.callTabInner(ctx, tab, toolSecretSite, proto.SecretSiteArgs{TabID: tab, Ref: it.Ref, FormFill: input})
		})
		if more := step.Reply.Envelope.CDP; cdp != nil || more != nil {
			cdp = addCDP(cdp, more)
		}
		top, frame, end := readSites(step)
		if end != nil {
			if e := end.Reply.Envelope.Error; e != nil && slices.Contains(stepFieldCodes, e.Code) {
				failed = append(failed, fieldFailure(i, it.Ref, *e))
				continue
			}
			end.Reply.Envelope.CDP = cdp
			return *end
		}
		rec.Site = top
		if ctx.Err() != nil {
			r := errorReply(step.Reply, callCancelled())
			r.Envelope.CDP = cdp
			return toolOutcome{Reply: r}
		}
		value, err := secrets.Lookup(d.cfg.Settings.SecretsFile, top, frame, *it.Secret)
		if err != nil {
			failed = append(failed, fieldFailure(i, it.Ref, secretRefusal(err)))
			continue
		}
		// As in typeSecret: the form that the JSON of the request carries.
		value = string([]rune(value))
		d.keepSent(value)
		fields = append(fields, proto.FillField{Index: i, Ref: it.Ref, Field: *it.Secret, Secret: &proto.FillSecret{Site: top, Value: value}})
	}
	// A join of a step reads the file and sends its own request, so the call counts for
	// the loop breaker unless the request is a join too (sendStep sets NoCount again).
	if stepped {
		rec.NoCount = false
	}
	quiet := d.cfg.Settings.QuietMS // The client has no quiet_ms (AM59).
	fill := proto.FormFillArgs{TabID: tab, Fields: fields, FormFill: input, QuietMS: &quiet}
	out := d.sendWithPrompt(ctx, req, func(ctx context.Context) Reply { return d.callTab(ctx, tab, toolFormFill, fill) })
	if cdp != nil {
		out.Reply.Envelope.CDP = addCDP(slices.Clone(cdp), out.Reply.Envelope.CDP)
	}
	return withFieldErrors(out, failed)
}

// fieldFailure returns the entry of a field that failed in the daemon with e.
func fieldFailure(index int, ref string, e proto.Error) fillOutcome {
	return fillOutcome{Index: index, Ref: ref, Error: &fillError{Code: e.Code, Message: e.Message}}
}

// withFieldErrors returns o with the entries of the daemon in result.fields, beside the
// entries of the extension, in the order of the client (AM23, D-i). A failure, a held
// answer, and a prompt outcome pass as they are. A success with no list fields breaks the
// contract (fields_form_fill).
func withFieldErrors(o toolOutcome, failed []fillOutcome) toolOutcome {
	env := o.Reply.Envelope
	if env.OK == nil || !*env.OK || o.Result != nil {
		return o
	}
	var inner struct {
		Result map[string]json.RawMessage `json:"result"`
	}
	var entries []json.RawMessage
	if json.Unmarshal(env.Result, &inner) != nil || inner.Result == nil ||
		json.Unmarshal(inner.Result["fields"], &entries) != nil || entries == nil {
		return toolOutcome{Reply: badReply(o.Reply)}
	}
	for _, f := range failed {
		raw, _ := proto.EncodeValue(f) // These values always encode.
		entries = append(entries, raw)
	}
	slices.SortStableFunc(entries, func(a, b json.RawMessage) int { return cmp.Compare(entryIndex(a), entryIndex(b)) })
	inner.Result["fields"], _ = proto.EncodeValue(entries) // These values always encode.
	result, _ := proto.EncodeValue(inner.Result)           // These values always encode.
	return toolOutcome{Reply: o.Reply, Result: result}
}

// entryIndex returns the index of an entry of result.fields, and 0 for an entry with
// no integer index.
func entryIndex(raw json.RawMessage) int {
	var entry struct {
		Index int `json:"index"`
	}
	_ = json.Unmarshal(raw, &entry)
	return entry.Index
}
