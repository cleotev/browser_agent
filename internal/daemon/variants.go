package daemon

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// choice is a choice of fields: a group is present when any of its fields is. At
// most one group may be present, and with need exactly one.
type choice struct {
	groups [][]string
	need   bool
}

// variantRow is the rule of one or more values of the selector field (spec 17.3,
// the action table). rule is a value rule, or nil. takes names the fields of the
// row for the fix.
type variantRow struct {
	values   []string
	choices  []choice
	required []string
	optional []string
	rule     func(values map[string]json.RawMessage, fix string) *proto.Error
	takes    string
}

// variantTable is the per-value rule of a tool. label goes before the selector
// value in a text. common are the fields that every row takes.
type variantTable struct {
	tool, selector, label string
	common                []string
	rows                  []variantRow
}

// maxActText and maxWaitValue are the character limits of act text and wait_for
// value (spec 17.3, Tool inputs), and maxClipboardText of clipboard text (spec 17.5,
// clipboard, item 1). The field rows and the row fixes both use them.
const (
	maxActText       = 10_000
	maxWaitValue     = 200
	maxClipboardText = 10_000
)

// refOrPoint is the target of most actions.
var refOrPoint = choice{groups: [][]string{{"ref"}, {"point"}}, need: true}

// actVariants is the action table of spec 17.3 (Tool inputs), with type_secret of
// spec 17.4 (Requests and results).
var actVariants = variantTable{
	tool:     "act",
	selector: "action",
	common:   []string{"tab_id", "action", "quiet_ms"},
	rows: []variantRow{
		{
			values:   []string{"click", "double_click", "right_click", "hover"},
			choices:  []choice{refOrPoint},
			optional: []string{"modifiers"},
			takes:    "tab_id, ref or point (only one), and optional modifiers and quiet_ms",
		},
		{
			values:   []string{"type"},
			choices:  []choice{refOrPoint},
			required: []string{"text"},
			rule:     textNotEmpty,
			takes:    "tab_id, ref or point (only one), text (1 to " + strconv.Itoa(maxActText) + " characters), and optional quiet_ms",
		},
		{
			values:   []string{"key"},
			choices:  []choice{{groups: refOrPoint.groups}}, // None targets the focused node.
			required: []string{"key"},
			optional: []string{"modifiers"},
			rule:     clipboardChord,
			takes:    "tab_id, key, and optional ref or point (only one), modifiers, and quiet_ms",
		},
		{
			// dx and dy are one target together.
			values:   []string{"scroll"},
			choices:  []choice{{groups: [][]string{{"ref"}, {"dx", "dy"}}, need: true}},
			optional: []string{"point"},
			rule:     pointNeedsDelta,
			takes:    "tab_id, ref or one or both of dx and dy, and optional point (only with dx or dy) and quiet_ms",
		},
		{
			values:   []string{"select"},
			required: []string{"ref", "option"},
			takes:    "tab_id, ref, option, and optional quiet_ms",
		},
		{
			values:  []string{"drag"},
			choices: []choice{refOrPoint, {groups: [][]string{{"to_ref"}, {"to_point"}}, need: true}},
			takes:   "tab_id, ref or point (only one), to_ref or to_point (only one), and optional quiet_ms",
		},
		{
			values:   []string{"dialog"},
			required: []string{"accept"},
			optional: []string{"text"},
			takes:    "tab_id, accept, and optional text and quiet_ms",
		},
		{
			// The daemon adds secret on the second step (#258), so a secret from the
			// client is an unknown field (spec 17.4, Secrets, item 2).
			values:   []string{"type_secret"},
			required: []string{"ref", "field"},
			takes:    "tab_id, ref, field (the key name, for example Password), and optional quiet_ms",
		},
	},
}

// untilVariants is the until rule of wait_for (spec 17.3, Tool inputs), with
// user_done of spec 17.4 (Requests and results).
var untilVariants = variantTable{
	tool:     "wait_for",
	selector: "until",
	label:    "until ",
	common:   []string{"tab_id", "until", "timeout_ms"},
	rows: []variantRow{
		{values: []string{"text"}, required: []string{"value"}, takes: "tab_id, value (1 to " + strconv.Itoa(maxWaitValue) + " characters), and optional timeout_ms"},
		{values: []string{"ref"}, required: []string{"value"}, rule: valueIsRef, takes: "tab_id, value (a ref such as e5), and optional timeout_ms"},
		{values: []string{"idle"}, takes: "tab_id and optional timeout_ms"},
		{values: []string{"user_done"}, takes: "tab_id and optional timeout_ms"},
	},
}

// clipboardVariants is the op rule of clipboard (spec 17.5, clipboard, items 1 and 2;
// AM64). op is in common, as action is for actVariants, because unused refuses each
// key that is not in common or in the fields of the row. The rows are in the order
// of the draft enum, read then write, so values() equals it. No fix names op: the
// selector is no field of a row (TestVariantFixNamesItsFields).
var clipboardVariants = variantTable{
	tool:     "clipboard",
	selector: "op",
	common:   []string{"tab_id", "op"},
	rows: []variantRow{
		{values: []string{"read"}, takes: "tab_id"},
		{values: []string{"write"}, required: []string{"text"}, takes: "tab_id and text (1 to " + strconv.Itoa(maxClipboardText) + " characters)"},
	},
}

// values returns the selector values of every row, in table order.
func (vt *variantTable) values() []string {
	var all []string
	for _, row := range vt.rows {
		all = append(all, row.values...)
	}
	return all
}

// takers returns the selector values of the rows that take the field name, in
// table order.
func (vt *variantTable) takers(name string) []string {
	var all []string
	for _, row := range vt.rows {
		if slices.Contains(row.fields(), name) {
			all = append(all, row.values...)
		}
	}
	return all
}

// pick returns the row of the selector value in values, and that value. The row is
// nil if the value is absent or not a value of the table.
func (vt *variantTable) pick(values map[string]json.RawMessage) (*variantRow, string) {
	s, _ := jsonString(bytes.TrimSpace(values[vt.selector]))
	for i, row := range vt.rows {
		if slices.Contains(row.values, s) {
			return &vt.rows[i], s
		}
	}
	return nil, ""
}

// fix returns the fix of row for the selector value s: the fields that it takes.
func (vt *variantTable) fix(row *variantRow, s string) string {
	return vt.tool + " " + vt.label + s + " takes " + row.takes + "."
}

// fields returns every field that row names, apart from common.
func (row *variantRow) fields() []string {
	all := slices.Concat(row.required, row.optional)
	for _, c := range row.choices {
		all = slices.Concat(all, slices.Concat(c.groups...))
	}
	return all
}

// unused refuses the first field, by sorted name, that row does not use. row is the
// row of the selector value s, and is not nil. It runs before the value checks, so
// a model removes such a field before it fixes the value of it (spec 17.3: the fix
// names the fields of the action).
func (vt *variantTable) unused(values map[string]json.RawMessage, row *variantRow, s string) *proto.Error {
	takes := slices.Concat(vt.common, row.fields())
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if !slices.Contains(takes, key) {
			return new(fieldRefusal(vt.label+s+" does not use "+key, vt.fix(row, s)))
		}
	}
	return nil
}

// check applies row, the row of the selector value s, after unused and the field
// checks, so each present field is one of the row and has its form: each choice,
// then the required fields, then the value rule. row is not nil.
func (vt *variantTable) check(values map[string]json.RawMessage, row *variantRow, s string) *proto.Error {
	subject, fix := vt.label+s, vt.fix(row, s)
	has := func(name string) bool { _, ok := values[name]; return ok }
	for _, c := range row.choices {
		var present []string // The first present field of each group.
		for _, g := range c.groups {
			if i := slices.IndexFunc(g, has); i >= 0 {
				present = append(present, g[i])
			}
		}
		switch {
		case len(present) > 1:
			return new(fieldRefusal(subject+" takes "+present[0]+" or "+present[1]+", not both", fix))
		case len(present) == 0 && c.need:
			return new(fieldRefusal(subject+" needs "+orWords(slices.Concat(c.groups...)), fix))
		}
	}
	for _, name := range row.required {
		if !has(name) {
			return new(fieldRefusal(subject+" needs "+name, fix))
		}
	}
	if row.rule != nil {
		return row.rule(values, fix)
	}
	return nil
}

// textNotEmpty is the lower bound of text for type. The field allows "" for the
// answer to a prompt.
func textNotEmpty(values map[string]json.RawMessage, fix string) *proto.Error {
	if s, _ := jsonString(bytes.TrimSpace(values["text"])); s == "" {
		return new(fieldRefusal("type needs text that is not empty", fix))
	}
	return nil
}

// clipboardChord refuses Meta with c, x, or v, in any case and with any other
// modifier (spec 17.3, field rule 5). The tool clipboard (#416) does not cover the
// chords: #419 moves them into MAC_COMMANDS and drops this refusal (spec 17.5,
// clipboard and the chords, item 4). The text names no milestone (spec 17.4,
// Secrets, item 13).
func clipboardChord(values map[string]json.RawMessage, _ string) *proto.Error {
	key, _ := jsonString(bytes.TrimSpace(values["key"]))
	var modifiers []string
	_ = json.Unmarshal(values["modifiers"], &modifiers) // Absent leaves it empty.
	if slices.Contains(modifiers, "Meta") && slices.Contains([]string{"c", "x", "v"}, strings.ToLower(key)) {
		return new(fieldRefusal("LBA has no clipboard.", "Do not copy or paste. Use act with action type, or type_secret for a secret."))
	}
	return nil
}

// pointNeedsDelta allows the wheel point of scroll only with dx or dy.
func pointNeedsDelta(values map[string]json.RawMessage, fix string) *proto.Error {
	_, point := values["point"]
	_, dx := values["dx"]
	_, dy := values["dy"]
	if point && !dx && !dy {
		return new(fieldRefusal("scroll uses point only with dx or dy", fix))
	}
	return nil
}

// valueIsRef checks the value of until ref with the ref check, so it gets the ref
// fix.
func valueIsRef(values map[string]json.RawMessage, _ string) *proto.Error {
	f := field{name: "value", kind: kindRef}
	if _, ok := f.value(bytes.TrimSpace(values["value"])); !ok {
		return new(f.refusal(false))
	}
	return nil
}
