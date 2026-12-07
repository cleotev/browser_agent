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
	// shorter text would also change normal page text (ruling R7 (2)). A kept value
	// becomes maskMark.
	minSentRunes = 6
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
	siteArgs := secretSiteArgs{TabID: tab, Ref: a.Ref}
	first := d.sendStep(ctx, req, toolSecretSite, func(ctx context.Context) Reply {
		return d.callTabInner(ctx, tab, toolSecretSite, siteArgs)
	})
	top, frame, end := readSites(first)
	if end != nil {
		return *end
	}
	rec := callFrom(ctx)
	rec.Site = top
	// A client that dropped the call during step 1 gets no value typed: the file is
	// not read and step 2 is not sent.
	if ctx.Err() != nil {
		return toolOutcome{Reply: errorReply(first.Reply, callCancelled())}
	}
	// A join of step 1 reads the file and sends its own act, so its outcome counts
	// for the loop breaker unless step 2 is a join too (sendStep sets NoCount again).
	rec.NoCount = false

	value, err := d.lookupSent(top, frame, a.Field)
	if err != nil {
		return toolOutcome{Reply: errorReply(first.Reply, secretRefusal(err))}
	}
	secret, _ := proto.EncodeValue(secretArg{Site: top, Value: value}) // These values always encode.
	act := withArg(withQuietMS(raw, d.cfg.Settings.QuietMS), "secret", secret, false)
	second := d.sendWithPrompt(ctx, req, func(ctx context.Context) Reply { return d.callTab(ctx, tab, "act", act) })
	second.Reply.Envelope.CDP = addCDP(slices.Clone(first.Reply.Envelope.CDP), second.Reply.Envelope.CDP)
	return second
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

// lookupSent returns the value of the key name for the two site keys of a step, read
// from the secrets file, and keeps it in the sent values. The JSON of the request puts
// U+FFFD for each byte that is not UTF-8, so the value takes that form first: the
// memory holds what the extension types. type_secret and form_fill read each secret here.
func (d *Daemon) lookupSent(top, frame, key string) (string, error) {
	value, err := secrets.Lookup(d.cfg.Settings.SecretsFile, top, frame, key)
	if err != nil {
		return "", err
	}
	value = string([]rune(value))
	d.keepSent(value)
	return value, nil
}

// keepSent adds a value that the daemon sends to the extension to the sent values,
// in memory only, for the life of the daemon (ruling R7 (2)), and builds the mask of
// them again. A value of fewer than minSentRunes code points is not kept.
func (d *Daemon) keepSent(value string) {
	if utf8.RuneCountInString(value) < minSentRunes {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.sent[value]; ok {
		return
	}
	d.sent[value] = struct{}{}
	d.sentMask = maskStep(slices.Collect(maps.Keys(d.sent)))
}

// sentSteps returns the step of the walk that replaces each sent value, or nil if the
// daemon sent none. respond runs it on each result, before the detector, so neither
// a page string nor an injection_match holds a value. A second client has its own
// daemon, so only the mask by node of the extension covers its reads.
func (d *Daemon) sentSteps() []pageStep {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sentMask == nil {
		return nil
	}
	return []pageStep{d.sentMask}
}

// maskStep returns the step that replaces each of values with *** in a string. In a
// URL it also replaces the escaped forms of urlForms, as a form with the method GET,
// a script, or a link puts a typed value there. The longest form goes first, so a
// value that holds another value leaves no part of itself. The step only reads its
// lists, so calls can share it.
func maskStep(values []string) pageStep {
	forms := map[string]struct{}{}
	for _, v := range values {
		forms[v] = struct{}{}
		for _, form := range urlForms(v) {
			forms[form] = struct{}{}
		}
	}
	longestFirst := func(a, b string) int { return cmp.Compare(len(b), len(a)) }
	plain := slices.SortedFunc(slices.Values(values), longestFirst)
	inURL := slices.SortedFunc(maps.Keys(forms), longestFirst)
	return func(isURL bool, s string) string {
		list := plain
		if isURL {
			list = inURL
		}
		for _, form := range list {
			s = strings.ReplaceAll(s, form, maskMark)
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
		percentEncode(v, allBut("*-._"), true),
		percentEncode(v, allBut("-_.!~*'()"), false),
		percentEncode(v, notPrintableOr(" \"#<>'"), false),
		percentEncode(v, notPrintableOr(" \"#<>?^`{}"), false),
	}
}

// percentEncode returns v with each byte that escape picks written as %XX. spacePlus
// writes a space as +, as the form encoding does.
func percentEncode(v string, escape func(c byte) bool, spacePlus bool) string {
	const upperHex = "0123456789ABCDEF"
	var b strings.Builder
	for i := range len(v) {
		switch c := v[i]; {
		case c == ' ' && spacePlus:
			b.WriteByte('+')
		case escape(c):
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// allBut picks each byte but the ASCII letters, the digits, and the bytes of keep.
func allBut(keep string) func(byte) bool {
	return func(c byte) bool {
		return !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte(keep, c) >= 0)
	}
}

// notPrintableOr picks each control byte, each byte that is not ASCII, and each
// byte of set.
func notPrintableOr(set string) func(byte) bool {
	return func(c byte) bool { return c < 0x20 || c >= 0x7F || strings.IndexByte(set, c) >= 0 }
}
