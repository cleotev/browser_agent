package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/secrets"
)

// The secrets of act type_secret (spec 17.4, Secrets). The model never sees a value:
// it names a key with field, the daemon reads the value from the secrets file of the
// user, and only the extension gets it. No result, log line, audit line, or error
// text of the daemon holds a value, a line of the file, or its path.

const (
	actionTypeSecret = "type_secret"
	toolSecretSite   = "secret_site" // The inner request of the first step. It is in no tool list.

	// minSentRunes is the shortest value that the daemon keeps, in code points. A
	// shorter text would also change normal page text (ruling R7 (2)).
	minSentRunes = 6
	sentMark     = "***"
)

func init() { toolOverrides["act"] = (*Daemon).act }

// actTarget is the part of the act arguments that the handler reads. checkArgs
// checked them, so type_secret has ref and field.
type actTarget struct {
	Action string `json:"action"`
	Ref    string `json:"ref"`
	Field  string `json:"field"`
}

// secretSiteArgs is the args of secret_site: only the tab and the ref of the call.
type secretSiteArgs struct {
	TabID int    `json:"tab_id"`
	Ref   string `json:"ref"`
}

// secretArg is the secret of the second step. Only the daemon adds it.
type secretArg struct {
	Site  string `json:"site"`
	Value string `json:"value"`
}

// act is the handler of act. Each action but type_secret goes to forward as it is.
func (d *Daemon) act(ctx context.Context, args checkedArgs, req *mcp.CallToolRequest) toolOutcome {
	var a actTarget
	if json.Unmarshal(args.Raw, &a) != nil || a.Action != actionTypeSecret {
		return d.forward(ctx, args, req)
	}
	return d.typeSecret(ctx, *args.TabID, a, args.Raw, req)
}

// typeSecret runs the two steps of type_secret (D48). (1) The inner request
// secret_site with the tab and the ref: the extension runs the checks of an act,
// which can ask for the site, and names the site key of the top page and of the
// frame of the field. A failure ends the call as it is, and the file is not opened.
// (2) The daemon reads the file (secrets.Lookup), keeps the value, and sends act with
// the arguments of the call, quiet_ms, and secret: the site of step 1 and the value.
// The extension computes both site keys again before it types (#259). Its result is
// the normal act result (D50).
//
// Both steps go through callTab, so a tab in the blocked set sends nothing. Both have
// the same tab_id and ref, so the extension makes one grant hash of the two and one
// "Allow once" serves both (A2). Each step has its own loop key, so a join of an
// identical call takes the outcome of the same step. The end line has site, the
// site key of step 1, and the CDP list of both steps.
func (d *Daemon) typeSecret(ctx context.Context, tab int, a actTarget, raw json.RawMessage, req *mcp.CallToolRequest) toolOutcome {
	rec := callFrom(ctx)
	siteArgs := secretSiteArgs{TabID: tab, Ref: a.Ref}
	first := d.sendStep(ctx, req, secretSiteKey(rec, req), func(ctx context.Context) Reply {
		return d.callTabInner(ctx, tab, toolSecretSite, siteArgs)
	})
	top, frame, end := readSites(first)
	if end != nil {
		return *end
	}
	rec.Site = top
	cdp := first.Reply.Envelope.CDP
	stepEnd := func(e proto.Error) toolOutcome {
		r := Reply{Envelope: proto.NewResponseError(first.Reply.Envelope.ID, e), Browser: first.Reply.Browser}
		r.Envelope.CDP = cdp
		return toolOutcome{Reply: r}
	}
	// A client that dropped the call during step 1 gets no value typed: the file is
	// not read and step 2 is not sent.
	if ctx.Err() != nil {
		return stepEnd(callCancelled())
	}
	// A join of step 1 reads the file and sends its own act, so its outcome counts
	// for the loop breaker unless step 2 is a join too (sendStep sets NoCount again).
	rec.NoCount = false

	value, err := lookupSecret(d.cfg.Settings.SecretsFile, top, frame, a.Field)
	if err != nil {
		return stepEnd(secretRefusal(err))
	}
	d.keepSent(value)
	act := withSecret(withQuietMS(raw, d.cfg.Settings.QuietMS), secretArg{Site: top, Value: value})
	second := d.sendWithPrompt(ctx, req, func(ctx context.Context) Reply { return d.callTab(ctx, tab, "act", act) })
	rec.Site = top // A prompt of step 2 sets the site of the prompt.
	second.Reply.Envelope.CDP = addCDP(slices.Clone(cdp), second.Reply.Envelope.CDP)
	return second
}

// secretSiteKey is the loop key of the secret_site step: the key of the call under
// the name of that step. So it differs from the key of the act step, and a join of it
// is a join of the same step of an identical call.
func secretSiteKey(rec *callRecord, req *mcp.CallToolRequest) callKey {
	key := promptKeyOf(rec, req)
	return loopKey(toolSecretSite, key[:])
}

// readSites returns the two site keys of o, the outcome of secret_site, at
// result.result.top_site and result.result.frame_site (ruling R2). end is the outcome
// that ends the call in place of step 2: o itself for a failure, and the bad response,
// with the list and the browser of o, for a success of another form, such as a flat
// result.top_site or a held answer.
func readSites(o toolOutcome) (top, frame string, end *toolOutcome) {
	env := o.Reply.Envelope
	if env.OK != nil && !*env.OK {
		return "", "", &o
	}
	var inner struct {
		Result struct {
			TopSite   string `json:"top_site"`
			FrameSite string `json:"frame_site"`
		} `json:"result"`
	}
	if env.OK == nil || o.Result != nil || json.Unmarshal(env.Result, &inner) != nil ||
		inner.Result.TopSite == "" || inner.Result.FrameSite == "" {
		return "", "", &toolOutcome{Reply: badReply(o.Reply)}
	}
	return inner.Result.TopSite, inner.Result.FrameSite, nil
}

// lookupSecret returns the value of field from the secrets file of setting, for a
// field on top and frame. A relative path is unsafe before the sites count (D47).
func lookupSecret(setting, top, frame, field string) (string, error) {
	path, err := secrets.Path(setting)
	if err != nil {
		return "", err
	}
	return secrets.Lookup(path, top, frame, field)
}

// withSecret returns raw, the checked arguments of the call, with secret added. The
// keys stay sorted, and the other values keep their text.
func withSecret(raw json.RawMessage, s secretArg) json.RawMessage {
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return raw
	}
	values["secret"], _ = proto.EncodeValue(s) // These values always encode.
	out, _ := proto.EncodeValue(values)        // These values always encode.
	return out
}

// secretRefusal returns the refusal of an error of secrets.Lookup. No text names a
// file, a path, or a heading (section 17, Refusal text).
func secretRefusal(err error) proto.Error {
	switch err {
	case secrets.ErrNotFound:
		return proto.MustError(proto.CodeSecretNotFound, "The secrets of the user have no entry for this site and key.",
			"Ask the user to add the entry. Do not ask for the value.", proto.SourceUser)
	case secrets.ErrMismatch:
		return secretSiteMismatch()
	}
	return proto.MustError(proto.CodeSecretsUnsafe, "The secrets of the user are not protected.",
		"Ask the user to fix the access mode of the secrets.", proto.SourceBuiltin)
}

// secretSiteMismatch is the refusal of a secret for another site. Its text holds for
// a look-alike page and for a site that the user did not add yet, and the extension
// has the same text (ruling R12).
func secretSiteMismatch() proto.Error {
	return proto.MustError(proto.CodeSecretSiteMismatch, "The user has this secret for another site, not for this page.",
		"Do not type it here. Tell the user. If this site is right, the user must add an entry for it.", proto.SourceBuiltin)
}

// keepSent adds a value that the daemon sends to the extension to the sent values,
// in memory only, for the life of the daemon (ruling R7 (2)). A value of fewer than
// minSentRunes code points is not kept.
func (d *Daemon) keepSent(value string) {
	if utf8.RuneCountInString(value) < minSentRunes {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sent[value] = struct{}{}
}

// sentSteps returns the step of the walk that replaces each sent value, or nil if the
// daemon sent none. respond runs it on each result, before the detector, so neither
// a page string nor an injection_match holds a value. A second client has its own
// daemon, so only the mask by node of the extension covers its reads.
func (d *Daemon) sentSteps() []pageStep {
	d.mu.Lock()
	values := slices.Collect(maps.Keys(d.sent))
	d.mu.Unlock()
	if len(values) == 0 {
		return nil
	}
	return []pageStep{maskStep(values)}
}

// maskStep returns the step that replaces each of values with *** in a string. In a
// URL it also replaces the escaped forms of urlForms, as a form with the method GET,
// a script, or a link puts a typed value there. The longest form goes first, so a
// value that holds another value leaves no part of itself.
func maskStep(values []string) pageStep {
	inURL := slices.Clone(values)
	for _, v := range values {
		for _, form := range urlForms(v) {
			if form != v && !slices.Contains(inURL, form) {
				inURL = append(inURL, form)
			}
		}
	}
	longestFirst := func(a, b string) int { return cmp.Compare(len(b), len(a)) }
	slices.SortFunc(values, longestFirst)
	slices.SortFunc(inURL, longestFirst)
	return func(_ *pageBlock, isURL bool, s string) string {
		forms := values
		if isURL {
			forms = inURL
		}
		for _, form := range forms {
			s = strings.ReplaceAll(s, form, sentMark)
		}
		return s
	}
}

// urlForms returns the escaped forms of v that a URL can hold. Go and a browser
// escape different bytes: a form with the method GET keeps * and escapes ~, and
// encodeURIComponent keeps ! ~ * ' ( ). So the list has url.QueryEscape and
// url.PathEscape, the form encoding (application/x-www-form-urlencoded), the form of
// encodeURIComponent, and the forms of the URL parser in a query and in a path (from
// general knowledge of the WHATWG URL standard, not tested live).
func urlForms(v string) []string {
	return []string{
		url.QueryEscape(v),
		url.PathEscape(v),
		escapeExcept(v, "*-._", true),
		escapeExcept(v, "-_.!~*'()", false),
		escapeOnly(v, " \"#<>'"),
		escapeOnly(v, " \"#<>?^`{}"),
	}
}

const upperHex = "0123456789ABCDEF"

// escapeExcept returns v with each byte escaped as %XX but the ASCII letters, the
// digits, and the bytes of keep. spacePlus writes a space as +.
func escapeExcept(v, keep string, spacePlus bool) string {
	var b strings.Builder
	for i := range len(v) {
		c := v[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', strings.IndexByte(keep, c) >= 0:
			b.WriteByte(c)
		case c == ' ' && spacePlus:
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
		}
	}
	return b.String()
}

// escapeOnly returns v with each control byte, each byte that is not ASCII, and each
// byte of set escaped as %XX.
func escapeOnly(v, set string) string {
	var b strings.Builder
	for i := range len(v) {
		c := v[i]
		if c < 0x20 || c >= 0x7F || strings.IndexByte(set, c) >= 0 {
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
