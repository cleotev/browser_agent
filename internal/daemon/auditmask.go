package daemon

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
// table of def allows its field and it has the form of its name on auditForms, or
// else of the field's kind. The name comes first, so the limits of spec 17.3 hold
// whatever kind a tool row gives the field.
func maskValue(def *toolDef, key string, value []byte) json.RawMessage {
	if def == nil {
		return maskedValue
	}
	i := slices.IndexFunc(def.fields, func(f field) bool { return f.name == key })
	if i < 0 || !def.fields[i].log {
		return maskedValue
	}
	if form, ok := auditForms[key]; ok {
		if out, ok := form(value); ok {
			return out
		}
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

// auditForm returns the form of value that an audit line keeps, and reports false
// if value does not have the form. The kept form is canonical, so no extra key or
// space of the call reaches the line.
type auditForm func(value []byte) (json.RawMessage, bool)

// auditForms are the fields that spec 17.3 (Audit) adds to the allow list, each with
// its form (spec 17.3, Tool inputs). The forms go by field name, because the spec
// fixes the names for every tool. A field also needs log in the table of its tool.
// text, option, value, query, and cursor are not here, so they stay maskMark: they
// can hold typed text.
var auditForms = map[string]auditForm{
	"action":      wordForm(actActions...),
	"filter":      wordForm("interactive", "all"),
	"until":       wordForm("text", "ref", "idle"),
	"ref":         refForm,
	"to_ref":      refForm,
	"point":       pointForm,
	"to_point":    pointForm,
	"dx":          rangeForm(-100_000, 100_000),
	"dy":          rangeForm(-100_000, 100_000),
	"key":         keyForm,
	"modifiers":   modifiersForm,
	"accept":      booleanForm,
	"max_items":   rangeForm(1, 500),
	"max_results": rangeForm(1, 20),
	"max_width":   rangeForm(320, 2560),
	"timeout_ms":  rangeForm(100, 20_000),
	"quiet_ms":    rangeForm(0, 10_000),
}

// actActions are the actions of act in M2.1 (spec 17.3, Tool inputs).
var actActions = []string{"click", "double_click", "right_click", "hover", "type", "key", "scroll", "select", "drag", "dialog"}

// namedKeys are the key names of act, besides one printable character (spec 17.3,
// Tool inputs, field rule 4).
var namedKeys = []string{"Enter", "Tab", "Escape", "Backspace", "Delete", "Space", "ArrowUp", "ArrowDown",
	"ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown"}

// modifierNames are the values of modifiers (spec 17.3, Tool inputs, field rule 4).
var modifierNames = []string{"Alt", "Control", "Meta", "Shift"}

// refPattern is the form of ref and to_ref (spec 17.3, Tool inputs, field rule 1).
var refPattern = regexp.MustCompile(`^e[1-9][0-9]{0,5}$`)

// maxPoint is the limit of x and y of a point (spec 17.3, Tool inputs, field rule 2).
const maxPoint = 100_000

// wordForm keeps a string that is one of words.
func wordForm(words ...string) auditForm {
	return func(value []byte) (json.RawMessage, bool) {
		s, ok := jsonString(value)
		return encodeIf(s, ok && slices.Contains(words, s))
	}
}

// rangeForm keeps an integer from low to high. A number with a fraction or an
// exponent is not one.
func rangeForm(low, high int64) auditForm {
	return func(value []byte) (json.RawMessage, bool) {
		n, err := strconv.ParseInt(string(value), 10, 64)
		return encodeIf(n, err == nil && low <= n && n <= high)
	}
}

func refForm(value []byte) (json.RawMessage, bool) {
	s, ok := jsonString(value)
	return encodeIf(s, ok && refPattern.MatchString(s))
}

// pointForm keeps an object of exactly the numbers x and y, each from 0 to maxPoint.
func pointForm(value []byte) (json.RawMessage, bool) {
	values, dup, ok := topFields(value)
	if !ok || dup != nil || len(values) != 2 {
		return nil, false
	}
	type point struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	var p point
	for key, raw := range values {
		n, err := strconv.ParseFloat(string(bytes.TrimSpace(raw)), 64)
		if err != nil || n < 0 || n > maxPoint {
			return nil, false
		}
		switch key {
		case "x":
			p.X = n
		case "y":
			p.Y = n
		default:
			return nil, false
		}
	}
	return encodeIf(p, true)
}

// keyForm keeps one printable character or a name of namedKeys.
func keyForm(value []byte) (json.RawMessage, bool) {
	s, ok := jsonString(value)
	r, size := utf8.DecodeRuneInString(s)
	single := size == len(s) && r != utf8.RuneError && unicode.IsPrint(r)
	return encodeIf(s, ok && (single || slices.Contains(namedKeys, s)))
}

// modifiersForm keeps a list of distinct names of modifierNames.
func modifiersForm(value []byte) (json.RawMessage, bool) {
	var list []string
	if json.Unmarshal(value, &list) != nil || list == nil {
		return nil, false
	}
	for i, m := range list {
		if !slices.Contains(modifierNames, m) || slices.Contains(list[:i], m) {
			return nil, false
		}
	}
	return encodeIf(list, true)
}

func booleanForm(value []byte) (json.RawMessage, bool) {
	s := string(value)
	return encodeIf(s == "true", s == "true" || s == "false")
}

// encodeIf returns the JSON of v if ok.
func encodeIf(v any, ok bool) (json.RawMessage, bool) {
	if !ok {
		return nil, false
	}
	out, _ := proto.EncodeValue(v) // These values always encode.
	return out, true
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
