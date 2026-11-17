package daemon

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The exact fixes of the rows of spec 17.3 (the action table, and until of wait_for).
const (
	clickFix  = "act click takes tab_id, ref or point (only one), and optional modifiers and quiet_ms."
	typeFix   = "act type takes tab_id, ref or point (only one), text (1 to 10000 characters), and optional quiet_ms."
	keyFix    = "act key takes tab_id, key, and optional ref or point (only one), modifiers, and quiet_ms."
	scrollFix = "act scroll takes tab_id, ref or one or both of dx and dy, and optional point (only with dx or dy) and quiet_ms."
	selectFix = "act select takes tab_id, ref, option, and optional quiet_ms."
	dragFix   = "act drag takes tab_id, ref or point (only one), to_ref or to_point (only one), and optional quiet_ms."
	dialogFix = "act dialog takes tab_id, accept, and optional text and quiet_ms."
	textFix   = "wait_for until text takes tab_id, value (1 to 200 characters), and optional timeout_ms."
	untilRef  = "wait_for until ref takes tab_id, value (a ref such as e5), and optional timeout_ms."
	idleFix   = "wait_for until idle takes tab_id and optional timeout_ms."
)

// variantCase is one call that the variant rule refuses, with its exact texts.
type variantCase struct {
	name, tool, args, message, fix string
}

// variantCases are the cells of the action table (spec 17.3): a missing target, two
// targets, a missing field, and an unused field for each row, and the until rows.
// A cell that does not apply to a row is in TestActionTableRefusals. args leave out
// tab_id, which each call adds.
var variantCases = func() []variantCase {
	cases := []variantCase{
		{"type missing target", "act", `"action":"type","text":"a"`, "type needs ref or point", typeFix},
		{"type two targets", "act", `"action":"type","point":{"x":1,"y":2},"ref":"e1","text":"a"`, "type takes ref or point, not both", typeFix},
		{"type missing field", "act", `"action":"type","ref":"e1"`, "type needs text", typeFix},
		{"type unused field", "act", `"action":"type","modifiers":["Shift"],"ref":"e1","text":"a"`, "type does not use modifiers", typeFix},
		{"type empty text", "act", `"action":"type","ref":"e1","text":""`, "type needs text that is not empty", typeFix},
		{"key two targets", "act", `"action":"key","key":"a","point":{"x":1,"y":2},"ref":"e1"`, "key takes ref or point, not both", keyFix},
		{"key missing field", "act", `"action":"key"`, "key needs key", keyFix},
		{"key unused field", "act", `"action":"key","key":"a","text":"a"`, "key does not use text", keyFix},
		{"scroll missing target", "act", `"action":"scroll"`, "scroll needs ref, dx, or dy", scrollFix},
		{"scroll two targets", "act", `"action":"scroll","dy":5,"ref":"e1"`, "scroll takes ref or dy, not both", scrollFix},
		{"scroll unused field", "act", `"action":"scroll","modifiers":["Shift"],"ref":"e1"`, "scroll does not use modifiers", scrollFix},
		{"scroll ref and point", "act", `"action":"scroll","point":{"x":1,"y":2},"ref":"e1"`, "scroll uses point only with dx or dy", scrollFix},
		{"scroll point alone", "act", `"action":"scroll","point":{"x":1,"y":2}`, "scroll needs ref, dx, or dy", scrollFix},
		{"select missing target", "act", `"action":"select","option":"a"`, "select needs ref", selectFix},
		{"select two targets", "act", `"action":"select","option":"a","point":{"x":1,"y":2},"ref":"e1"`, "select does not use point", selectFix},
		{"select missing field", "act", `"action":"select","ref":"e1"`, "select needs option", selectFix},
		{"select unused field", "act", `"action":"select","modifiers":["Shift"],"option":"a","ref":"e1"`, "select does not use modifiers", selectFix},
		{"drag missing target", "act", `"action":"drag","to_ref":"e2"`, "drag needs ref or point", dragFix},
		{"drag two targets", "act", `"action":"drag","point":{"x":1,"y":2},"ref":"e1","to_ref":"e2"`, "drag takes ref or point, not both", dragFix},
		{"drag missing field", "act", `"action":"drag","ref":"e1"`, "drag needs to_ref or to_point", dragFix},
		{"drag unused field", "act", `"action":"drag","modifiers":["Shift"],"ref":"e1","to_ref":"e2"`, "drag does not use modifiers", dragFix},
		{"drag two ends", "act", `"action":"drag","ref":"e1","to_point":{"x":1,"y":2},"to_ref":"e2"`, "drag takes to_ref or to_point, not both", dragFix},
		{"dialog target", "act", `"accept":true,"action":"dialog","ref":"e1"`, "dialog does not use ref", dialogFix},
		{"dialog missing field", "act", `"action":"dialog"`, "dialog needs accept", dialogFix},
		{"dialog unused field", "act", `"accept":true,"action":"dialog","modifiers":["Shift"]`, "dialog does not use modifiers", dialogFix},
		{"until text no value", "wait_for", `"until":"text"`, "until text needs value", textFix},
		{"until ref no value", "wait_for", `"until":"ref"`, "until ref needs value", untilRef},
		{"until ref selector", "wait_for", `"until":"ref","value":"button.buy"`, "value must be a ref such as e5 from read_page or find", refFix},
		{"until idle value", "wait_for", `"until":"idle","value":"x"`, "until idle does not use value", idleFix},
	}
	for _, action := range []string{"click", "double_click", "right_click", "hover"} {
		fix := strings.Replace(clickFix, "click", action, 1)
		cases = append(cases,
			variantCase{action + " missing target", "act", `"action":"` + action + `"`, action + " needs ref or point", fix},
			variantCase{action + " two targets", "act", `"action":"` + action + `","point":{"x":1,"y":2},"ref":"e1"`, action + " takes ref or point, not both", fix},
			variantCase{action + " unused field", "act", `"action":"` + action + `","ref":"e1","text":"a"`, action + " does not use text", fix},
		)
	}
	return cases
}()

// callArgs returns the args of a call on tab 12 with the fields of body.
func callArgs(body string) string {
	if body == "" {
		return `{"tab_id":12}`
	}
	return `{` + body + `,"tab_id":12}`
}

// TestActionTableRefusals is UC25: each refused cell gets bad_args with its exact
// message and the fix of its row, through the raw tools/call path. The cells that
// do not apply: a key with no target acts on the focused node, click and scroll
// have no required field, select's second target is an unused point, and dialog
// has no target. Each good call passes the checks and gets no_browser.
func TestActionTableRefusals(t *testing.T) {
	for _, tt := range variantCases {
		t.Run(tt.name, func(t *testing.T) {
			block := callTool(t, fullChain(bareDaemon(t, Config{})), t.Context(), tt.tool, callArgs(tt.args))
			if block["code"] != "bad_args" || block["message"] != tt.message || block["fix"] != tt.fix {
				t.Errorf("block = %v\nwant message %q and fix %q", block, tt.message, tt.fix)
			}
		})
	}
	for _, body := range []string{
		`"action":"click","ref":"e1"`,
		`"action":"double_click","modifiers":["Alt"],"point":{"x":1,"y":2}`,
		`"action":"right_click","quiet_ms":0,"ref":"e1"`,
		`"action":"hover","point":{"x":0,"y":0}`,
		`"action":"type","point":{"x":1,"y":2},"text":"a"`,
		`"action":"key","key":"Enter"`,
		`"action":"key","key":"a","modifiers":["Meta"],"ref":"e1"`,
		`"action":"scroll","ref":"e1"`,
		`"action":"scroll","dx":-5`,
		`"action":"scroll","dx":0,"dy":5,"point":{"x":1,"y":2}`,
		`"action":"select","option":"Blood orange","ref":"e1"`,
		`"action":"drag","ref":"e1","to_point":{"x":1,"y":2}`,
		`"action":"drag","point":{"x":1,"y":2},"to_ref":"e2"`,
		`"accept":false,"action":"dialog"`,
		`"accept":true,"action":"dialog","quiet_ms":10000,"text":""`,
	} {
		if block := callTool(t, fullChain(bareDaemon(t, Config{})), t.Context(), "act", callArgs(body)); block["code"] != "no_browser" {
			t.Errorf("%s: block = %v, want it past the checks", body, block)
		}
	}
}

func TestWaitForUntilRefusals(t *testing.T) {
	for _, tt := range variantCases {
		if tt.tool != "wait_for" {
			continue
		}
		_, refusal := checkArgs(toolNamed(t, "wait_for"), json.RawMessage(callArgs(tt.args)))
		wantBadArgs(t, refusal)
		if refusal.Message != tt.message || refusal.Fix != tt.fix {
			t.Errorf("%s: got %q, fix %q", tt.name, refusal.Message, refusal.Fix)
		}
	}
	for _, body := range []string{`"until":"idle"`, `"until":"text","value":"Saved"`, `"until":"ref","value":"e5"`, `"timeout_ms":100,"until":"idle"`} {
		if _, refusal := checkArgs(toolNamed(t, "wait_for"), json.RawMessage(callArgs(body))); refusal != nil {
			t.Errorf("%s: %v", body, refusal)
		}
	}
}

// TestVariantFixNamesItsFields: the fix of each row names, as whole words, the fields
// of the row and the common fields, apart from the selector, and no other field of
// the tool.
func TestVariantFixNamesItsFields(t *testing.T) {
	word := regexp.MustCompile(`[a-z_0-9]+`)
	for _, vt := range []*variantTable{&actVariants, &untilVariants} {
		def := toolNamed(t, vt.tool)
		for i := range vt.rows {
			row := &vt.rows[i]
			for _, s := range row.values {
				fix := vt.fix(row, s)
				rest, ok := strings.CutPrefix(fix, vt.tool+" "+vt.label+s+" takes ")
				if !ok {
					t.Errorf("fix %q", fix)
					continue
				}
				words := word.FindAllString(rest, -1)
				for _, f := range def.fields {
					want := f.name != vt.selector && (slices.Contains(vt.common, f.name) || slices.Contains(row.fields(), f.name))
					if got := slices.Contains(words, f.name); got != want {
						t.Errorf("%s: names %s %v, want %v", fix, f.name, got, want)
					}
				}
			}
		}
	}
}

// TestVariantRowsMatchFields keeps each variant table on the fields of its tool.
func TestVariantRowsMatchFields(t *testing.T) {
	for _, vt := range []*variantTable{&actVariants, &untilVariants} {
		def := toolNamed(t, vt.tool)
		if def.variants != vt {
			t.Errorf("%s does not use its table", vt.tool)
		}
		names := make([]string, 0, len(def.fields))
		for _, f := range def.fields {
			names = append(names, f.name)
		}
		used := slices.Clone(vt.common)
		for i := range vt.rows {
			used = append(used, vt.rows[i].fields()...)
		}
		for _, name := range used {
			if !slices.Contains(names, name) {
				t.Errorf("%s: a row names %s, which is not a field", vt.tool, name)
			}
		}
		for _, name := range names {
			if !slices.Contains(used, name) {
				t.Errorf("%s: no row takes %s", vt.tool, name)
			}
		}
		i := slices.IndexFunc(def.fields, func(f field) bool { return f.name == vt.selector })
		if i < 0 || !def.fields[i].required || def.fields[i].kind != kindEnum || !slices.Equal(def.fields[i].words, vt.values()) {
			t.Errorf("%s: the selector %s is not a required enum of the row values", vt.tool, vt.selector)
		}
	}
	if want := []string{"click", "double_click", "right_click", "hover", "type", "key", "scroll", "select", "drag", "dialog"}; !slices.Equal(actVariants.values(), want) {
		t.Errorf("actions = %v, want %v", actVariants.values(), want)
	}
	if want := []string{"text", "ref", "idle"}; !slices.Equal(untilVariants.values(), want) {
		t.Errorf("until = %v, want %v", untilVariants.values(), want)
	}
}

// TestActRefForms is spec 17.3, field rule 1: a ref of any other form gets the one
// ref fix. The value of until ref gets it too, once it passes as text: a number, an
// empty string, and null get the text refusal of value, because rule 1 names only
// ref and to_ref.
func TestActRefForms(t *testing.T) {
	strs := []string{`"5"`, `"button.buy"`, `"text=Export"`, `"e0"`, `"e01"`, `"E1"`, `"e1234567"`}
	for _, value := range append(slices.Clone(strs), `5`, `""`, `null`) {
		for _, tt := range []struct{ name, body string }{
			{"ref", `"action":"click","ref":` + value},
			{"to_ref", `"action":"drag","ref":"e1","to_ref":` + value},
		} {
			_, refusal := checkArgs(toolNamed(t, "act"), json.RawMessage(callArgs(tt.body)))
			wantBadArgs(t, refusal)
			message := tt.name + " must be a ref such as e5 from read_page or find"
			if value == `null` {
				message = tt.name + " must not be null"
			}
			if refusal.Message != message || refusal.Fix != refFix {
				t.Errorf("%s %s: got %q, fix %q", tt.name, value, refusal.Message, refusal.Fix)
			}
		}
	}
	for _, value := range strs {
		_, refusal := checkArgs(toolNamed(t, "wait_for"), json.RawMessage(callArgs(`"until":"ref","value":`+value)))
		wantBadArgs(t, refusal)
		if refusal.Message != "value must be a ref such as e5 from read_page or find" || refusal.Fix != refFix {
			t.Errorf("value %s: got %q, fix %q", value, refusal.Message, refusal.Fix)
		}
	}
	for _, value := range []string{`5`, `""`, `null`} {
		_, refusal := checkArgs(toolNamed(t, "wait_for"), json.RawMessage(callArgs(`"until":"ref","value":`+value)))
		wantBadArgs(t, refusal)
		if !strings.HasPrefix(refusal.Message, "value must") || !strings.Contains(refusal.Fix, "a string of 1 to 200 characters") {
			t.Errorf("value %s: got %q, fix %q", value, refusal.Message, refusal.Fix)
		}
	}
}

// TestClipboardChord is spec 17.3, field rule 5.
func TestClipboardChord(t *testing.T) {
	for _, body := range []string{
		`"action":"key","key":"c","modifiers":["Meta"]`,
		`"action":"key","key":"x","modifiers":["Meta"]`,
		`"action":"key","key":"V","modifiers":["Meta"]`,
		`"action":"key","key":"c","modifiers":["Meta","Shift"]`,
		`"action":"key","key":"v","modifiers":["Shift","Meta"],"ref":"e1"`,
	} {
		_, refusal := checkArgs(toolNamed(t, "act"), json.RawMessage(callArgs(body)))
		wantBadArgs(t, refusal)
		if refusal.Message != "The clipboard is not in M2.1." || refusal.Fix != "Use act with action type to enter text." {
			t.Errorf("%s: got %q, fix %q", body, refusal.Message, refusal.Fix)
		}
	}
	for _, body := range []string{
		`"action":"key","key":"a","modifiers":["Meta"]`,
		`"action":"key","key":"c","modifiers":["Control"]`,
		`"action":"key","key":"v","modifiers":[]`,
		`"action":"key","key":"x"`,
	} {
		if _, refusal := checkArgs(toolNamed(t, "act"), json.RawMessage(callArgs(body))); refusal != nil {
			t.Errorf("%s: %v", body, refusal)
		}
	}
}

// TestM22ValuesRefused is spec 17.3, field rule 6: the fix names the values of M2.1.
func TestM22ValuesRefused(t *testing.T) {
	for _, tt := range []struct{ tool, body, message, fix string }{
		{"act", `"action":"type_secret","ref":"e1"`,
			"action must be one of click, double_click, right_click, hover, type, key, scroll, select, drag, dialog",
			"Set action to one of click, double_click, right_click, hover, type, key, scroll, select, drag, dialog."},
		{"wait_for", `"until":"user_done"`, "until must be one of text, ref, idle", "Set until to one of text, ref, idle."},
	} {
		_, refusal := checkArgs(toolNamed(t, tt.tool), json.RawMessage(callArgs(tt.body)))
		wantBadArgs(t, refusal)
		if refusal.Message != tt.message || refusal.Fix != tt.fix {
			t.Errorf("%s: got %q, fix %q", tt.tool, refusal.Message, refusal.Fix)
		}
	}
}

// TestExtraFieldOnActNamesActionFields: with a valid action, the fix of an unknown
// field names the fields of that action. Else it names every field of the tool.
func TestExtraFieldOnActNamesActionFields(t *testing.T) {
	const all = `Remove "selector". act takes only these fields: tab_id, action, ref, point, text, key, modifiers, dx, dy, option, to_ref, to_point, accept, quiet_ms.`
	for _, tt := range []struct{ tool, body, fix string }{
		{"act", `"action":"click","ref":"e1","selector":"#buy"`, `Remove "selector". ` + clickFix},
		{"act", `"action":"scroll","selector":"#buy"`, `Remove "selector". ` + scrollFix},
		{"act", `"action":"type_secret","selector":"#buy"`, all},
		{"act", `"action":5,"selector":"#buy"`, all},
		{"act", `"selector":"#buy"`, all},
		{"wait_for", `"selector":"#buy","until":"idle"`, `Remove "selector". ` + idleFix},
	} {
		_, refusal := checkArgs(toolNamed(t, tt.tool), json.RawMessage(callArgs(tt.body)))
		wantBadArgs(t, refusal)
		if refusal.Message != `unknown field "selector"` || refusal.Fix != tt.fix {
			t.Errorf("%s: got %q, fix %q", tt.body, refusal.Message, refusal.Fix)
		}
	}
}
