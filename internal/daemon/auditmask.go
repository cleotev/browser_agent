package daemon

import (
	"bytes"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// maskMark replaces a value in an audit line. It is not "masked", because that is
// a key of the line.
const maskMark = "***"

// maskedValue is maskMark as a JSON value.
var maskedValue = json.RawMessage(`"***"`)

// opaqueSchemes are the schemes that keep their name when the text after the colon
// is masked. That text can hold a whole page or another URL.
var opaqueSchemes = []string{"about", "blob", "data", "javascript", "view-source"}

// maskURL returns the form of raw that an audit line holds (spec section 6, item 8):
// the scheme, host, port, and path. Userinfo, each query value, and a fragment become
// maskMark. A URL that does not parse or has no scheme becomes maskMark, because a
// model can put a secret in this field. The parts are copied by hand, because net/url
// has no way to mask them in place.
func maskURL(raw string) string {
	switch raw {
	case "", "back", "forward", "about:blank":
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return maskMark
	}
	// This comes before the // check: Parse reads the "u:p@h" of view-source://https://u:p@h/
	// as a path.
	if slices.Contains(opaqueSchemes, u.Scheme) {
		return u.Scheme + ":" + maskMark
	}
	// No field of URL tells that the text had an authority: Opaque is empty for "user:".
	// With no host, Parse reads the "u:p@h" of https:///u:p@h/ as a path, and a browser
	// can skip the extra slash, so only file keeps an empty host.
	_, rest, _ := strings.Cut(raw, ":")
	if !strings.HasPrefix(rest, "//") || (u.Host == "" && u.Scheme != "file") {
		return maskMark
	}
	var b strings.Builder
	b.WriteString(u.Scheme + "://")
	if u.User != nil {
		b.WriteString(maskMark + "@")
	}
	b.WriteString(u.Host + u.EscapedPath())
	switch {
	case u.RawQuery != "":
		b.WriteString("?" + maskQuery(u.RawQuery))
	case u.ForceQuery:
		b.WriteByte('?')
	}
	if u.Fragment != "" {
		b.WriteString("#" + maskMark)
	}
	return b.String()
}

// maskQuery returns raw with each value masked. A plain key stays, because it tells
// which parameter was sent.
func maskQuery(raw string) string {
	items := strings.Split(raw, "&")
	for i, item := range items {
		key, value, found := strings.Cut(item, "=")
		switch {
		case !found, strings.Trim(value, "=") == "":
			items[i] = maskMark // A bare item can be a value, and base64 can end in =.
		case plainKey.MatchString(key):
			items[i] = key + "=" + maskMark
		default:
			items[i] = maskMark + "=" + maskMark
		}
	}
	return strings.Join(items, "&")
}

// maskTool returns the tool name of an audit line. It does not use capName, because
// a cut keeps a prefix of a secret.
func maskTool(name string) string {
	if plainKey.MatchString(name) {
		return name
	}
	return maskMark
}

// maskArgs returns the args of an audit line. def is nil for a tool that the daemon
// does not have. Arguments that are not an object or that repeat a key have no
// fields to allow, so they become maskedValue as a whole.
func maskArgs(def *toolDef, args json.RawMessage) json.RawMessage {
	values, dup, ok := topFields(args)
	if !ok || dup != nil {
		return maskedValue
	}
	out := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		name := key
		if !plainKey.MatchString(key) {
			name = maskMark // Such keys collapse into one.
		}
		out[name] = maskValue(def, key, bytes.TrimSpace(value))
	}
	raw, _ := proto.EncodeValue(out) // These values always encode.
	return raw
}

// maskValue returns the value of key on an audit line. A value stays only if the
// table of def allows its field and it has the form of the field's kind.
func maskValue(def *toolDef, key string, value []byte) json.RawMessage {
	if def == nil {
		return maskedValue
	}
	i := slices.IndexFunc(def.fields, func(f field) bool { return f.name == key })
	if i < 0 || !def.fields[i].log {
		return maskedValue
	}
	switch f := def.fields[i]; f.kind {
	case kindTabID, kindMaxChars:
		if checkField(f, value, new(checkedArgs)) == nil {
			return value
		}
	case kindURL, kindHistoryURL:
		if s, ok := jsonString(value); ok {
			out, _ := proto.EncodeValue(maskURL(s)) // A string always encodes.
			return out
		}
	}
	return maskedValue // A text kind, or a later kind, stays masked until a case names it.
}

// headURL returns the url argument only for a tool whose table allows a URL field.
func headURL(def *toolDef, args json.RawMessage) string {
	if def == nil || !slices.ContainsFunc(def.fields, func(f field) bool {
		return f.name == "url" && f.log && (f.kind == kindURL || f.kind == kindHistoryURL)
	}) {
		return ""
	}
	return urlArg(args)
}
