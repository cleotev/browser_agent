//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// The built-in reference names. The four URL names have the scheme and no slash at
// the end. $repo is the repository root and $bin the folder of --bin, both absolute
// paths (AM35). A row can not save a value under one of these names.
var builtinNames = []string{"base", "local", "fresh", "fresh_local", "port", "fresh_port", "home", "root", "repo", "bin", "registration", "ext_id"}

// chromeNames are the built-in names that only a row with a Chrome has: the path of
// the registration file of the home of the row, and the id of its extension (#481).
var chromeNames = []string{"registration", "ext_id"}

// clientPrefix starts the name of the client id of a row client: $client_<key> is the
// pid of the lba mcp of that client (AM49). No saved name starts with it.
const clientPrefix = "client_"

// clientRef returns the reference name of the client id of one client key.
func clientRef(key string) string { return clientPrefix + key }

// freshNames are the names that make the runner start a second server for the row.
var freshNames = []string{"fresh", "fresh_local", "fresh_port"}

// serverNames are the names of the hosts of the page server of the run, the hosts that
// the seed answers for.
var serverNames = []string{"base", "local", "port"}

// scope holds the values of the reference names at one step of a row.
type scope struct {
	vals map[string]any // Saved names, and built-in names with a value.
	dry  bool           // A name with no value gives <name>, and no error.

	// allowed, when it is not nil, is the list of the names that have a source at this
	// step. Another name is an error. The validator sets it.
	allowed map[string]bool
	// used, when it is not nil, gets each name that an expand call met.
	used map[string]bool
}

// dryScope returns the scope of a dry run. The four URL names, $home, $root, $repo,
// $bin, $registration, and $ext_id are texts, the same on each computer. $port,
// $fresh_port, each $client_<key>, and each saved name have no value, so they print as
// <name>.
func dryScope() *scope {
	return &scope{dry: true, vals: map[string]any{
		"base":        "http://127.0.0.1:<port>",
		"local":       "http://localhost:<port>",
		"fresh":       "http://127.0.0.1:<fresh_port>",
		"fresh_local": "http://localhost:<fresh_port>",
		"home":        "<home>",
		"root":        "<root>",
		"repo":        "<repo>",
		"bin":         "<bin>",
		// Both are texts in a live run, so they print with quotes, as $home does.
		"registration": "<registration>",
		"ext_id":       "<ext_id>",
	}}
}

// liveScope returns the scope of a row of a live run. A port of 0 leaves its names
// with no value: freshPort is 0 for a row that names no $fresh host, and port is 0 in
// a run with no server. An empty home, repo, or bin leaves its name with no value.
// rowRun.start sets $registration and $ext_id, in a row with a Chrome.
func liveScope(port, freshPort int, home, root, repo, bin string) *scope {
	sc := &scope{vals: map[string]any{"root": root}}
	for name, v := range map[string]string{"home": home, "repo": repo, "bin": bin} {
		if v != "" {
			sc.vals[name] = v
		}
	}
	if port != 0 {
		sc.vals["base"] = "http://127.0.0.1:" + strconv.Itoa(port)
		sc.vals["local"] = "http://localhost:" + strconv.Itoa(port)
		sc.vals["port"] = float64(port)
	}
	if freshPort != 0 {
		sc.vals["fresh"] = "http://127.0.0.1:" + strconv.Itoa(freshPort)
		sc.vals["fresh_local"] = "http://localhost:" + strconv.Itoa(freshPort)
		sc.vals["fresh_port"] = float64(freshPort)
	}
	return sc
}

// set saves one value under a name. A number is a float64, as in a decoded JSON
// value.
func (sc *scope) set(name string, v any) { sc.vals[name] = v }

// placeholder stands for a value that a dry run does not have. It prints as <name>,
// with no quotes when it is a whole JSON value.
type placeholder string

func (p placeholder) String() string { return "<" + string(p) + ">" }

// refPart is one piece of a string: a text, or the name of a reference.
type refPart struct {
	text string
	name string
}

func isNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// validName reports whether s can be a saved name: letters, digits, and _ only.
func validName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isNameByte(s[i]) {
			return false
		}
	}
	return true
}

var errBareDollar = errors.New("a $ with no name, write $$")

// splitRefs cuts a string into texts and reference names. A name is the longest run
// of letters, digits, and _ after a $. $$ gives one $.
func splitRefs(s string) ([]refPart, error) {
	var parts []refPart
	var text strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			text.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == '$' {
			text.WriteByte('$')
			i++
			continue
		}
		end := i + 1
		for end < len(s) && isNameByte(s[end]) {
			end++
		}
		if end == i+1 {
			return nil, errBareDollar
		}
		if text.Len() > 0 {
			parts = append(parts, refPart{text: text.String()})
			text.Reset()
		}
		parts = append(parts, refPart{name: s[i+1 : end]})
		i = end - 1
	}
	if text.Len() > 0 {
		parts = append(parts, refPart{text: text.String()})
	}
	return parts, nil
}

// refNames returns the reference names of a string, in order.
func refNames(s string) ([]string, error) {
	parts, err := splitRefs(s)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range parts {
		if p.name != "" {
			names = append(names, p.name)
		}
	}
	return names, nil
}

// lookup returns the value of one name.
func (sc *scope) lookup(name string) (any, error) {
	if sc.used != nil {
		sc.used[name] = true
	}
	if sc.allowed != nil && !sc.allowed[name] {
		return nil, fmt.Errorf("reference $%s has no source", name)
	}
	if v, ok := sc.vals[name]; ok {
		return v, nil
	}
	if sc.dry {
		return placeholder(name), nil
	}
	return nil, fmt.Errorf("reference $%s has no value", name)
}

// expandString puts the values in the place of the references of s. A string that is
// one reference and no more gives the value with its JSON type. In a longer string
// each value goes in as text, and the result is a string.
func expandString(s string, sc *scope) (any, error) {
	if !strings.Contains(s, "$") {
		return s, nil
	}
	parts, err := splitRefs(s)
	if err != nil {
		return nil, err
	}
	if len(parts) == 1 && parts[0].name != "" {
		return sc.lookup(parts[0].name)
	}
	var out strings.Builder
	for _, p := range parts {
		if p.name == "" {
			out.WriteString(p.text)
			continue
		}
		v, err := sc.lookup(p.name)
		if err != nil {
			return nil, err
		}
		out.WriteString(textOf(v))
	}
	return out.String(), nil
}

// expandText is expandString for a field that is a text: a value of another type
// goes in as text.
func expandText(s string, sc *scope) (string, error) {
	v, err := expandString(s, sc)
	if err != nil {
		return "", err
	}
	return textOf(v), nil
}

// textOf is the text form of a value inside a longer string.
func textOf(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case placeholder:
		return v.String()
	case nil:
		return "null"
	}
	return string(encodeTree(nil, v))
}

// expandJSON decodes a JSON value and expands each string value of it. The keys of an
// object are not expanded. An empty raw value gives nil.
func expandJSON(raw json.RawMessage, sc *scope) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return expandValue(v, sc)
}

func expandValue(v any, sc *scope) (any, error) {
	switch v := v.(type) {
	case string:
		return expandString(v, sc)
	case []any:
		for i := range v {
			x, err := expandValue(v[i], sc)
			if err != nil {
				return nil, err
			}
			v[i] = x
		}
	case map[string]any:
		for k := range v {
			x, err := expandValue(v[k], sc)
			if err != nil {
				return nil, err
			}
			v[k] = x
		}
	}
	return v, nil
}

// expandFields returns a copy of one table struct (a step struct, a check struct, or
// a FileSpec) with the values in the place of the references. Only the fields with
// the tag ref change. A raw JSON field keeps the type of a lone reference, so
// "tab_id": "$tab_id" becomes a number. It is for the live run, where each name has a
// value.
func expandFields[T any](v *T, sc *scope) (*T, error) {
	tree, err := structTree(reflect.ValueOf(v).Elem(), sc)
	if err != nil {
		return nil, err
	}
	out := new(T)
	if err := json.Unmarshal(encodeTree(nil, tree), out); err != nil {
		return nil, err
	}
	return out, nil
}

// expanded puts the values in the place of the references of one step or check of
// the row, and runs it with the copy.
func expanded[T any](rr *rowRun, form *T, run func(*T) error) error {
	k, err := expandFields(form, rr.sc)
	if err != nil {
		return err
	}
	return run(k)
}

// rowParts returns a pointer to each file, each step, and each cleanup step of a row,
// the parts that hold references beside the clients.
func rowParts(r *Row) []any {
	var parts []any
	for i := range r.Files {
		parts = append(parts, &r.Files[i])
	}
	for _, s := range slices.Concat(r.Steps, r.Cleanup) {
		if in := s.inner(); in != nil {
			parts = append(parts, in)
		}
	}
	return parts
}

// usedNames returns each reference name that the files, the steps, and the cleanup
// steps of a row hold.
func usedNames(r *Row) map[string]bool {
	sc := dryScope()
	sc.used = map[string]bool{}
	for _, part := range rowParts(r) {
		_, _ = structTree(reflect.ValueOf(part).Elem(), sc)
	}
	return sc.used
}

// rowHas reports whether a client, a file, a step, or a cleanup step of the row has one
// of the texts, in the form of the dry run, where $bin prints as <bin>.
func rowHas(r *Row, texts ...string) bool {
	sc := dryScope()
	parts := rowParts(r)
	for _, key := range r.clientKeys() {
		c := r.Clients[key]
		parts = append(parts, &c)
	}
	return slices.ContainsFunc(parts, func(part any) bool {
		tree, err := structTree(reflect.ValueOf(part).Elem(), sc)
		if err != nil {
			return false
		}
		dry := encodeTree(nil, tree)
		return slices.ContainsFunc(texts, func(text string) bool { return bytes.Contains(dry, []byte(text)) })
	})
}

// missing returns the first name, in byte order, that one table struct names and that
// has no value in the scope, or "". The cleanup of a row reads it.
func (sc *scope) missing(inner any) string {
	probe := &scope{vals: sc.vals, dry: true, used: map[string]bool{}}
	_, _ = structTree(reflect.ValueOf(inner).Elem(), probe)
	for _, name := range slices.Sorted(maps.Keys(probe.used)) {
		if _, ok := sc.vals[name]; !ok {
			return name
		}
	}
	return ""
}

// usesFresh reports whether the row names a $fresh host, so that it needs a second
// server.
func usesFresh(r *Row) bool { return usesAny(r, freshNames) }

// usesServer reports whether the row names a host of the page server of the run, so
// that the first start of the row on an unpaired home runs the seed too.
func usesServer(r *Row) bool { return usesAny(r, serverNames) }

// usesAny reports whether the files or the steps of the row name one of the names.
func usesAny(r *Row, names []string) bool {
	used := usedNames(r)
	return slices.ContainsFunc(names, func(name string) bool { return used[name] })
}
