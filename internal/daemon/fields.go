package daemon

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/proto"
)

// fieldKind selects the check of a field, its schema, its form in a fix, and its
// form on an audit line. low, high, and words of the field are its parameters.
type fieldKind int

const (
	kindTabID      fieldKind = iota // An integer from low to high. checkArgs keeps it in TabID.
	kindInteger                     // An integer from low to high.
	kindText                        // A string of low to high characters. high 0 has no upper bound.
	kindURL                         // A string. checkURL reads its value.
	kindHistoryURL                  // A kindURL that also admits back and forward.
	kindEnum                        // One of words.
	kindEnumSet                     // An array of distinct words.
	kindRef                         // A string that matches refPattern.
	kindPoint                       // An object of exactly the numbers x and y, each from 0 to maxPoint.
	kindKey                         // One printable character, or one of words.
	kindBoolean                     // true or false.
	kindKeyName                     // A string that matches keyNamePattern.
	kindFormFields                  // A list of low to high objects, each with ref and exactly one of value, option, and secret (formItemFields).
	kindFilePath                    // A string of low to high characters with no NUL byte: the path of file_upload (AM64).
)

// maxFormFields is the most fields of one form_fill (spec 17.5, form_fill, item 1).
const maxFormFields = 20

// maxUploadPath is the most characters of the path of file_upload (spec 17.5, file_upload,
// item 1; AM64).
const maxUploadPath = 1024

// formItemFields are the keys of one item of fields of form_fill, with the bounds and the
// texts of the draft of #398 (AM42, AM64). ref has no description in the draft. The rule
// "exactly one of value, option, or secret" is in formItem and in the desc of fields, not
// in the schema (no oneOf). log is the audit rule of each key: the ref and the key name of
// a secret stay, a value and an option are masked (AM3, D55 of M2.2).
var formItemFields = []field{
	{name: "ref", kind: kindRef, log: true},
	{name: "value", kind: kindText, low: 1, high: maxActText, desc: "The text for a text field."},
	{name: "option", kind: kindText, low: 1, high: 500, desc: "select: the label or value."}, // As the option of act.
	{name: "secret", kind: kindKeyName, desc: "Key name of a secret, for example Password.", log: true},
}

// field is one argument of a tool. One table gives the schema, the check, the fix,
// and the audit form. They share the type and the bounds of a kind, but only the
// check holds the rules that the schema cannot say, such as the URL schemes. low
// and high are the bounds of an integer or the character count of a text. form is
// a hand form for a fix, and "" derives it from the kind. desc goes in the schema.
// log is true if the audit log may hold the value, in the form of audit. False
// masks it.
type field struct {
	name      string
	kind      fieldKind
	required  bool
	low, high int
	words     []string
	form      string
	desc      string
	log       bool
}

// namedKeys are the key names of act, besides one printable character (spec 17.3,
// Tool inputs, field rule 4).
var namedKeys = []string{"Enter", "Tab", "Escape", "Backspace", "Delete", "Space", "ArrowUp", "ArrowDown",
	"ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown"}

// modifierNames are the values of modifiers (spec 17.3, Tool inputs, field rule 4).
var modifierNames = []string{"Alt", "Control", "Meta", "Shift"}

// refPattern is the form of ref and to_ref (spec 17.3, Tool inputs, field rule 1).
var refPattern = regexp.MustCompile(`^e[1-9][0-9]{0,5}$`)

// keyNamePattern is the form of a key name of the secrets file, such as the field of
// act type_secret: letters, digits, space, _, and -, 40 characters at most (spec
// 17.4, Secrets, item 15).
var keyNamePattern = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,40}$`)

// maxPoint is the limit of x and y of a point (spec 17.3, Tool inputs, field rule 2).
const maxPoint = 100_000

// refFix is the fix of a bad ref, for any other value (spec 17.3, field rule 1).
const refFix = "ref is a string such as e5 from read_page or find. Call find to get a ref."

const (
	urlForm     = "an http or https URL, or about:blank"
	historyForm = "an http or https URL, about:blank, back, or forward"
)

// value checks raw, a JSON value with no spaces around it, and returns its
// canonical form. This is the one check of a value: checkField and audit use it.
func (f field) value(raw []byte) (json.RawMessage, bool) {
	switch f.kind {
	case kindTabID, kindInteger:
		n, ok := integerValue(raw, f.low, f.high)
		return encodeIf(n, ok)
	case kindText:
		s, ok := jsonString(raw)
		n := utf8.RuneCountInString(s) // As minLength and maxLength count.
		return encodeIf(s, ok && n >= f.low && (f.high == 0 || n <= f.high))
	case kindURL, kindHistoryURL:
		s, ok := jsonString(raw)
		return encodeIf(s, ok)
	case kindEnum:
		s, ok := jsonString(raw)
		return encodeIf(s, ok && slices.Contains(f.words, s))
	case kindEnumSet:
		var set []string
		if json.Unmarshal(raw, &set) != nil || set == nil {
			return nil, false
		}
		for i, s := range set {
			if !slices.Contains(f.words, s) || slices.Contains(set[:i], s) {
				return nil, false
			}
		}
		return encodeIf(set, true)
	case kindRef:
		s, ok := jsonString(raw)
		return encodeIf(s, ok && refPattern.MatchString(s))
	case kindPoint:
		return pointValue(raw)
	case kindKey:
		s, ok := jsonString(raw)
		r, size := utf8.DecodeRuneInString(s)
		single := size == len(s) && r != utf8.RuneError && unicode.IsPrint(r)
		return encodeIf(s, ok && (single || slices.Contains(f.words, s)))
	case kindBoolean:
		s := string(raw)
		return raw, s == "true" || s == "false"
	case kindKeyName:
		s, ok := jsonString(raw)
		return encodeIf(s, ok && keyNamePattern.MatchString(s))
	case kindFormFields:
		items, refusal := formItems(f, raw)
		return encodeIf(items, refusal == nil) // The order of the list, and sorted keys in each item.
	case kindFilePath:
		s, ok := jsonString(raw)
		n := utf8.RuneCountInString(s) // As kindText counts.
		return encodeIf(s, ok && n >= f.low && n <= f.high && !strings.ContainsRune(s, 0))
	}
	return nil, false
}

// formItems checks raw, a value of kindFormFields, and returns each item with the
// canonical value of each of its keys, in the order of the list. A value that is no list,
// or a list of the wrong length, gets the refusal of f. A bad item gets a refusal that
// names its index (formItem). No text holds a value or a key of an item.
func formItems(f field, raw []byte) ([]map[string]json.RawMessage, *proto.Error) {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil || list == nil || len(list) < f.low || len(list) > f.high {
		return nil, new(f.refusal(false))
	}
	items := make([]map[string]json.RawMessage, 0, len(list))
	for i, raw := range list {
		item, refusal := formItem(f, i, bytes.TrimSpace(raw))
		if refusal != nil {
			return nil, refusal
		}
		items = append(items, item)
	}
	return items, nil
}

// formItem checks item i in a fixed order: an object with no repeated key, only keys of
// formItemFields, ref, and exactly one of value, option, and secret (the shape refusal);
// then each key by table order (ref first) with the check of its kind.
func formItem(f field, i int, raw []byte) (map[string]json.RawMessage, *proto.Error) {
	name := f.name + "[" + strconv.Itoa(i) + "]"
	fix := "Set " + name + ` to {"ref": "e5", "value": "text"}, {"ref": "e5", "option": "label"}, or {"ref": "e5", "secret": "Password"}.`
	shape := fieldRefusal(name+" must have ref and exactly one of value, option, or secret", fix)
	values, dup, ok := topFields(raw)
	if !ok || dup != nil || values == nil { // values is nil for null.
		return nil, &shape
	}
	kinds := 0
	for key := range values {
		if !slices.ContainsFunc(formItemFields, func(sub field) bool { return sub.name == key }) {
			return nil, &shape
		}
		if key != "ref" {
			kinds++
		}
	}
	if _, has := values["ref"]; !has || kinds != 1 {
		return nil, &shape
	}
	item := make(map[string]json.RawMessage, 2)
	for _, sub := range formItemFields {
		value, has := values[sub.name]
		if !has {
			continue
		}
		out, ok := sub.value(bytes.TrimSpace(value))
		if !ok {
			itemFix := fix
			if sub.kind == kindRef {
				itemFix = refFix
			}
			return nil, new(fieldRefusal(name+"."+sub.name+" must be "+sub.wants(), itemFix))
		}
		item[sub.name] = out
	}
	return item, nil
}

// integerValue reads a JSON integer from low to high. ParseUint refuses 1.0, 1e2,
// a quoted number, null, and overflow. A sign is allowed only when low < 0, so -0
// fails where no value is negative.
func integerValue(raw []byte, low, high int) (int, bool) {
	digits, negative := bytes.CutPrefix(raw, []byte("-"))
	if negative && low >= 0 {
		return 0, false
	}
	u, err := strconv.ParseUint(string(digits), 10, 63)
	if err != nil {
		return 0, false
	}
	n := int(u)
	if negative {
		n = -n
	}
	return n, low <= n && n <= high
}

// pointValue reads an object of exactly the numbers x and y, each from 0 to
// maxPoint.
func pointValue(raw []byte) (json.RawMessage, bool) {
	values, dup, ok := topFields(raw)
	if !ok || dup != nil || len(values) != 2 {
		return nil, false
	}
	p := make(map[string]float64, 2) // A map encodes its keys in order: x, then y.
	for _, key := range []string{"x", "y"} {
		n, err := strconv.ParseFloat(string(bytes.TrimSpace(values[key])), 64) // An absent key fails.
		if err != nil || n < 0 || n > maxPoint {
			return nil, false
		}
		p[key] = n
	}
	return encodeIf(p, true)
}

// encodeIf returns the JSON of v if ok.
func encodeIf(v any, ok bool) (json.RawMessage, bool) {
	if !ok {
		return nil, false
	}
	out, _ := proto.EncodeValue(v) // These values always encode.
	return out, true
}

// schema returns the schema of f, with no description.
func (f field) schema() map[string]any {
	switch f.kind {
	case kindTabID, kindInteger:
		return map[string]any{"type": "integer", "minimum": f.low, "maximum": f.high}
	case kindText:
		s := map[string]any{"type": "string"}
		if f.low > 0 {
			s["minLength"] = f.low
		}
		if f.high > 0 {
			s["maxLength"] = f.high
		}
		return s
	case kindEnum:
		return map[string]any{"type": "string", "enum": f.words}
	case kindEnumSet:
		return map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": f.words}, "uniqueItems": true}
	case kindRef:
		return map[string]any{"type": "string", "pattern": refPattern.String()}
	case kindKeyName:
		return map[string]any{"type": "string", "pattern": keyNamePattern.String()}
	case kindPoint:
		number := map[string]any{"type": "number", "minimum": 0, "maximum": maxPoint}
		return map[string]any{"type": "object", "properties": map[string]any{"x": number, "y": number},
			"required": []string{"x", "y"}, "additionalProperties": false}
	case kindKey:
		return map[string]any{"type": "string", "minLength": 1}
	case kindBoolean:
		return map[string]any{"type": "boolean"}
	case kindFormFields:
		props := make(map[string]any, len(formItemFields))
		for _, sub := range formItemFields {
			p := sub.schema()
			if sub.desc != "" {
				p["description"] = sub.desc
			}
			props[sub.name] = p
		}
		return map[string]any{"type": "array", "minItems": f.low, "maxItems": f.high, "items": map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"ref"}, "properties": props}}
	case kindFilePath:
		// No pattern: the NUL rule is in the check only, to keep the margin of the tool list
		// (spec 17.5, file_upload, item 1).
		return map[string]any{"type": "string", "minLength": f.low, "maxLength": f.high}
	default:
		return map[string]any{"type": "string"}
	}
}

// wants returns the allowed form of f in a fix: the hand form, else the form of
// its kind.
func (f field) wants() string {
	if f.form != "" {
		return f.form
	}
	low, high := strconv.Itoa(f.low), strconv.Itoa(f.high)
	switch f.kind {
	case kindTabID, kindInteger:
		return "an integer from " + low + " to " + high
	case kindText:
		switch {
		case f.high == 0:
			return "a string of at least " + low + " characters"
		case f.low == 0:
			return "a string of at most " + high + " characters"
		}
		return "a string of " + low + " to " + high + " characters"
	case kindURL:
		return urlForm
	case kindHistoryURL:
		return historyForm
	case kindEnum:
		return "one of " + strings.Join(f.words, ", ")
	case kindEnumSet:
		return "an array of distinct names from " + strings.Join(f.words, ", ")
	case kindRef:
		return "a ref such as e5 from read_page or find"
	case kindPoint:
		return "an object with the numbers x and y, each from 0 to " + strconv.Itoa(maxPoint)
	case kindKey:
		return "one printable character, or one of " + strings.Join(f.words, ", ")
	case kindBoolean:
		return "true or false"
	case kindKeyName:
		return "a key name of 1 to 40 letters, digits, spaces, _ or -, such as Password"
	case kindFormFields:
		// "array", not "list": no refusal names a list (section 17, Refusal text).
		return "an array of " + low + " to " + high + " objects, each with ref and exactly one of value, option, or secret"
	case kindFilePath:
		return "an absolute path of " + low + " to " + high + " characters, or a path that starts with ~/"
	}
	return ""
}

// refusal returns the refusal of a bad value of f. null is true for a null value of
// an optional field.
func (f field) refusal(null bool) proto.Error {
	message, fix := f.name+" must be "+f.wants(), "Set "+f.name+" to "+f.wants()+"."
	if null {
		message, fix = f.name+" must not be null", "Remove "+f.name+", or set it to "+f.wants()+"."
	}
	if f.kind == kindRef {
		fix = refFix // Spec 17.3, field rule 1: one fix for any other value, also null.
	}
	return fieldRefusal(message, fix)
}

// audit returns the form of value on an audit line, for a field whose table row
// allows it. A value of the wrong form is maskMark.
func (f field) audit(value []byte) json.RawMessage {
	switch f.kind {
	case kindTabID, kindInteger, kindEnum, kindEnumSet, kindRef, kindPoint, kindKey, kindBoolean, kindKeyName, kindFilePath:
		if out, ok := f.value(value); ok {
			return out
		}
	case kindURL, kindHistoryURL:
		if s, ok := jsonString(value); ok {
			out, _ := proto.EncodeValue(maskURL(s)) // A string always encodes.
			return out
		}
	case kindFormFields:
		// Each item keeps ref and the key name of a secret, and each value and option is
		// maskedValue (AM3). A value of the wrong form is masked as a whole.
		if items, refusal := formItems(f, value); refusal == nil {
			for _, item := range items {
				for _, sub := range formItemFields {
					if _, has := item[sub.name]; has && !sub.log {
						item[sub.name] = maskedValue
					}
				}
			}
			out, _ := proto.EncodeValue(items) // These values always encode.
			return out
		}
	}
	return maskedValue // Text is never kept. A later kind stays masked until a case names it.
}

// orWords joins words as "a, b, or c", and two as "a or b".
func orWords(words []string) string {
	if len(words) < 3 {
		return strings.Join(words, " or ")
	}
	return strings.Join(words[:len(words)-1], ", ") + ", or " + words[len(words)-1]
}
