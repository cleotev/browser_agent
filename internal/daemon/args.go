package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// canonicalArgs returns raw with sorted keys and no spaces, so two forms of one
// call give the same bytes. Absent, empty, and null give {}. Numbers keep their
// text. Bytes that are not JSON come back as they are.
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

// argFields returns the top-level keys of raw. A plain map decode keeps the last
// duplicate, and a struct decode also folds case, so this walks the tokens and
// compares keys exactly. Absent and null give no keys.
func argFields(def *toolDef, raw json.RawMessage) (map[string]json.RawMessage, *proto.Error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err == nil && tok == nil {
		return nil, nil
	}
	if err != nil || tok != json.Delim('{') {
		return nil, new(notObject(def))
	}
	values := make(map[string]json.RawMessage)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, new(notObject(def))
		}
		key, ok := tok.(string)
		if !ok {
			return nil, new(notObject(def))
		}
		if _, dup := values[key]; dup {
			return nil, new(fieldRefusal(fmt.Sprintf("field %q appears more than once", key),
				fmt.Sprintf("Send %q one time.", key)))
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, new(notObject(def))
		}
		values[key] = value
	}
	return values, nil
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
	fix := fmt.Sprintf("Remove %q. %s takes no arguments.", key, def.name)
	if len(def.fields) > 0 {
		fix = fmt.Sprintf("Remove %q. %s takes only these fields: %s.", key, def.name, fieldNames(def))
	}
	return fieldRefusal(fmt.Sprintf("unknown field %q", key), fix)
}

// fieldRefusal returns a bad_args refusal.
func fieldRefusal(message, fix string) proto.Error {
	return proto.MustError(proto.CodeBadArgs, message, fix, proto.SourceBuiltin)
}
