//go:build lbatest

package main

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
)

// This file holds the compares of the checks: the subset compare of has and match,
// the path pick of save and lacks, and the text search of no_text and page_only.

// subset reports whether got has all of want. An object compares key by key, so got
// can have more keys. A list must have the same length, and it compares item by item.
// Any other value must be equal.
func subset(want, got any) bool {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return false
		}
		for key, value := range w {
			have, ok := g[key]
			if !ok || !subset(value, have) {
				return false
			}
		}
		return true
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !subset(w[i], g[i]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(want, got)
}

// pick returns the value at a path such as "page.items.0.ref". A part that is a
// number is the index of a list. The second result is false when the path is not
// there.
func pick(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, part := range strings.Split(path, ".") {
		switch node := v.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(node) {
				return nil, false
			}
			v = node[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// textPlaces walks a JSON value and calls visit for each string that has the text: a
// string value, or a key of an object. underPage says whether the string lies under a
// key page.
func textPlaces(v any, text string, underPage bool, visit func(underPage bool)) {
	switch node := v.(type) {
	case string:
		if strings.Contains(node, text) {
			visit(underPage)
		}
	case []any:
		for _, item := range node {
			textPlaces(item, text, underPage, visit)
		}
	case map[string]any:
		for key, value := range node {
			if strings.Contains(key, text) {
				visit(underPage)
			}
			textPlaces(value, text, underPage || key == "page", visit)
		}
	}
}

// inValue reports whether a decoded JSON value has the text in a string or in a key.
// The JSON text of a value writes a quote, a backslash, and some other characters in
// another form, so a search of that text alone does not find each text.
func inValue(v any, text string) bool {
	found := false
	textPlaces(v, text, false, func(bool) { found = true })
	return found
}

// inJSON is inValue for a JSON text. A text that is no JSON has no value.
func inJSON(raw []byte, text string) bool {
	var v any
	return json.Unmarshal(raw, &v) == nil && inValue(v, text)
}

// asNumber returns a saved value as a number.
func asNumber(v any) (float64, bool) {
	n, ok := v.(float64)
	return n, ok
}
