package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// canonicalArgs returns raw with sorted keys and no spaces, so two forms of one
// call give the same bytes. Absent, empty, and null give {}. Numbers keep their
// text. Bytes that are not JSON come back as they are. So does an object with a
// repeated key: a decode keeps only the last value, and the refused call must not
// share its loop key with the corrected call.
func canonicalArgs(raw json.RawMessage) []byte {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		if len(bytes.TrimSpace(raw)) == 0 {
			return []byte("{}")
		}
		return raw
	}
	if v == nil {
		return []byte("{}")
	}
	if _, dup, _ := topFields(raw); dup != nil {
		return raw
	}
	out, _ := proto.EncodeValue(v) // These values always encode.
	return out
}

// checkArgs checks raw against def before anything leaves the daemon. It reports
// the first failure in a fixed order: not an object, a duplicate key, an extra key
// by sorted name, a missing key by table order, a field that the selector value
// does not use, a bad value by table order, then the rest of the variant rule of
// the tool. So one call always gives one text. A null value is bad for any field,
// because the spec rule for null covers only the whole argument block.
func checkArgs(def *toolDef, raw json.RawMessage) (checkedArgs, *proto.Error) {
	values, dup, ok := topFields(raw)
	switch {
	case !ok:
		return checkedArgs{}, new(notObject(def))
	case dup != nil:
		return checkedArgs{}, new(repeatedField(*dup))
	}
	// row is nil for a tool with no variant table, and for a selector value that is
	// absent or not a value of the table. The selector is a required enum of the row
	// values, so its own checks refuse such a value before the variant rule.
	var row *variantRow
	var s string
	if def.variants != nil {
		row, s = def.variants.pick(values)
	}
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if !slices.ContainsFunc(def.fields, func(f field) bool { return f.name == key }) {
			return checkedArgs{}, new(extraField(def, key, row, s))
		}
	}
	for _, f := range def.fields {
		if _, ok := values[f.name]; f.required && !ok {
			return checkedArgs{}, new(fieldRefusal(f.name+" is required", "Add "+f.name+": "+f.wants()+"."))
		}
	}
	if row != nil {
		if refusal := def.variants.unused(values, row, s); refusal != nil {
			return checkedArgs{}, refusal
		}
	}
	args := checkedArgs{Raw: canonicalArgs(raw)}
	for _, f := range def.fields {
		if value, ok := values[f.name]; ok {
			if refusal := checkField(f, bytes.TrimSpace(value), &args); refusal != nil {
				return checkedArgs{}, refusal
			}
		}
	}
	if row != nil {
		if refusal := def.variants.check(values, row, s); refusal != nil {
			return checkedArgs{}, refusal
		}
	}
	return args, nil
}

// topFields returns the top-level keys of raw. A plain map decode keeps the last
// duplicate, and a struct decode also folds case, so this walks the tokens and
// compares keys exactly. Absent and null give no keys. It stops at the first
// repeated key and returns that key in dup. ok is false if raw is not an object.
func topFields(raw json.RawMessage) (values map[string]json.RawMessage, dup *string, ok bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil, true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err == nil && tok == nil {
		return nil, nil, true
	}
	if err != nil || tok != json.Delim('{') {
		return nil, nil, false
	}
	values = make(map[string]json.RawMessage)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, false
		}
		key, _ := tok.(string) // At a key, Token gives a string or an error.
		if _, seen := values[key]; seen {
			return nil, &key, true
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil, false
		}
		values[key] = value
	}
	if _, err := dec.Token(); err != nil { // More is false at a bad closing byte.
		return nil, nil, false
	}
	return values, nil, true
}

// checkField checks the value of f and sets its slot in args.
func checkField(f field, value []byte, args *checkedArgs) *proto.Error {
	if string(value) == "null" && !f.required {
		return new(f.refusal(true))
	}
	if f.kind == kindFormFields {
		_, refusal := formItems(f, value) // The refusal names the index of a bad item.
		return refusal
	}
	if _, ok := f.value(value); !ok {
		return new(f.refusal(false))
	}
	switch f.kind {
	case kindTabID:
		n, _ := integerValue(value, f.low, f.high)
		args.TabID = &n
	case kindURL, kindHistoryURL:
		s, _ := jsonString(value)
		args.URL, args.History = &s, f.kind == kindHistoryURL
	}
	return nil
}

// jsonString reads a JSON string. The first-byte check is needed, because
// Unmarshal takes null with no error.
func jsonString(value []byte) (string, bool) {
	if !bytes.HasPrefix(value, []byte(`"`)) {
		return "", false
	}
	var s string
	return s, json.Unmarshal(value, &s) == nil
}

// plainKey is the form of an argument key that a refusal may repeat. A key comes
// from the model, and a page can steer the model, so this keeps prose and long text
// out of a block that is not marked untrusted (spec 17.1). The audit log uses the
// same form for an argument key, a query key, and a tool name, so a change here
// moves the log rule too.
var plainKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// fieldNames returns the field names of def, in table order.
func fieldNames(def *toolDef) string {
	names := make([]string, 0, len(def.fields))
	for _, f := range def.fields {
		names = append(names, f.name)
	}
	return strings.Join(names, ", ")
}

// notObject returns the refusal of arguments that are not an object.
func notObject(def *toolDef) proto.Error {
	fix := "Send {} or no arguments."
	if len(def.fields) > 0 {
		fix = "Send one JSON object with the fields: " + fieldNames(def) + "."
	}
	return fieldRefusal("arguments must be a JSON object", fix)
}

// extraField returns the refusal of a key that def does not have. row is the row of
// the selector value s, or nil. With a row, the fix names the fields of that row
// (spec 17.3, Tool inputs).
func extraField(def *toolDef, key string, row *variantRow, s string) proto.Error {
	message, remove := "unknown field with a long or unusual name", "Remove that field."
	if plainKey.MatchString(key) {
		message, remove = fmt.Sprintf("unknown field %q", key), fmt.Sprintf("Remove %q.", key)
	}
	fix := remove + " " + def.name + " takes no arguments."
	if len(def.fields) > 0 {
		fix = remove + " " + def.name + " takes only these fields: " + fieldNames(def) + "."
	}
	if row != nil {
		fix = remove + " " + def.variants.fix(row, s)
	}
	return fieldRefusal(message, fix)
}

// repeatedField returns the refusal of a key that appears more than once.
func repeatedField(key string) proto.Error {
	if plainKey.MatchString(key) {
		return fieldRefusal(fmt.Sprintf("field %q appears more than once", key),
			fmt.Sprintf("Send %q one time.", key))
	}
	return fieldRefusal("a field appears more than once", "Send each field one time.")
}

// fieldRefusal returns a bad_args refusal.
func fieldRefusal(message, fix string) proto.Error {
	return proto.MustError(proto.CodeBadArgs, message, fix, proto.SourceBuiltin)
}
