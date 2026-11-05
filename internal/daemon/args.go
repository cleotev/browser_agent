package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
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
	out, err := proto.EncodeValue(v)
	if err != nil {
		return raw
	}
	return out
}

// checkArgs checks raw against def before anything leaves the daemon. It reports
// the first failure in a fixed order: not an object, a duplicate key, an extra key
// by sorted name, a missing key by table order, then a bad value by table order.
// So one call always gives one text. A null value is bad for any field, because
// the spec rule for null covers only the whole argument block.
func checkArgs(def *toolDef, raw json.RawMessage) (checkedArgs, *proto.Error) {
	values, refusal := argFields(def, raw)
	if refusal != nil {
		return checkedArgs{}, refusal
	}
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if !slices.ContainsFunc(def.fields, func(f field) bool { return f.name == key }) {
			return checkedArgs{}, new(extraField(def, key))
		}
	}
	for _, f := range def.fields {
		if _, ok := values[f.name]; f.required && !ok {
			return checkedArgs{}, new(fieldRefusal(f.name+" is required", "Add "+f.name+": "+f.form+"."))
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
	return args, nil
}

// argFields returns the top-level keys of raw, or the refusal of a form that has
// no such keys.
func argFields(def *toolDef, raw json.RawMessage) (map[string]json.RawMessage, *proto.Error) {
	values, dup, ok := topFields(raw)
	switch {
	case !ok:
		return nil, new(notObject(def))
	case dup != nil:
		return nil, new(repeatedField(*dup))
	}
	return values, nil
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
		key, isKey := tok.(string)
		if !isKey {
			return nil, nil, false
		}
		if _, seen := values[key]; seen {
			return nil, &key, true
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil, false
		}
		values[key] = value
	}
	return values, nil, true
}

// checkField checks the value of f and sets its slot in args.
func checkField(f field, value []byte, args *checkedArgs) *proto.Error {
	if string(value) == "null" && !f.required {
		return new(fieldRefusal(f.name+" must not be null", "Remove "+f.name+", or set it to "+f.form+"."))
	}
	bad := new(fieldRefusal(f.name+" must be "+f.form, "Set "+f.name+" to "+f.form+"."))
	switch f.kind {
	case kindTabID:
		n, ok := wholeNumber(value)
		if !ok || n > maxTabID {
			return bad
		}
		args.TabID = &n
	case kindMaxChars:
		n, ok := wholeNumber(value)
		if !ok || n < 1 || n > maxCharsCap {
			return bad
		}
	case kindText:
		if s, ok := jsonString(value); !ok || s == "" {
			return bad
		}
	case kindURL:
		s, ok := jsonString(value)
		if !ok {
			return bad
		}
		args.URL = &s
	}
	return nil
}

// wholeNumber reads a JSON number with digits only. Atoi refuses 1.0, 1e2, a
// quoted number, null, and overflow. A minus sign fails, also on -0.
func wholeNumber(value []byte) (int, bool) {
	if bytes.HasPrefix(value, []byte("-")) {
		return 0, false
	}
	n, err := strconv.Atoi(string(value))
	return n, err == nil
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
// out of a block that is not marked untrusted (spec 17.1).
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

// extraField returns the refusal of a key that def does not have.
func extraField(def *toolDef, key string) proto.Error {
	message, remove := "unknown field with a long or unusual name", "Remove that field."
	if plainKey.MatchString(key) {
		message, remove = fmt.Sprintf("unknown field %q", key), fmt.Sprintf("Remove %q.", key)
	}
	fix := remove + " " + def.name + " takes no arguments."
	if len(def.fields) > 0 {
		fix = remove + " " + def.name + " takes only these fields: " + fieldNames(def) + "."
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
