package daemon

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The exact fixes of the rows of the action table and of until of wait_for (spec
// 17.3, and type_secret and user_done of spec 17.4), the refusal of a bad key name,
// and the clipboard refusal, which names no milestone (spec 17.4, Secrets, item 13).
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

	typeSecretFix = "act type_secret takes tab_id, ref, field (the key name, for example Password), and optional quiet_ms."
	userDoneFix   = "wait_for until user_done takes tab_id and optional timeout_ms."
	keyNameForm   = "a key name of 1 to 40 letters, digits, spaces, _ or -, such as Password"
	fieldMessage  = "field must be " + keyNameForm
	fieldFix      = "Set field to " + keyNameForm + "."

	clipboardMessage = "LBA has no clipboard."
	clipboardFix     = "Do not copy or paste. Use act with action type, or type_secret for a secret."

	clipReadFix  = "clipboard read takes tab_id."
	clipWriteFix = "clipboard write takes tab_id and text (1 to 10000 characters)."
	clipTextBad  = "text must be a string of 1 to 10000 characters"
	clipTextFix  = "Set text to a string of 1 to 10000 characters."
)

// variantCase is one call that the variant rule refuses, with its exact texts.
type variantCase struct {
	name, tool, args, message, fix string
}

// variantCases are the cells of the action table (spec 17.3): a missing target, two
// targets, a missing field, and an unused field for each row, the until rows, and the
// op rows of clipboard (spec 17.5, clipboard, items 1 and 2).
// A cell that does not apply to a row is in TestActionTableRefusals. The rows of
// type_secret and until user_done are in m22Cases. args leave out tab_id, which each
// call adds.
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
		{"clipboard read with text", "clipboard", `"op":"read","text":"a"`, "read does not use text", clipReadFix},
		{"clipboard write no text", "clipboard", `"op":"write"`, "write needs text", clipWriteFix},
		{"clipboard write empty text", "clipboard", `"op":"write","text":""`, clipTextBad, clipTextFix},
		{"clipboard write long text", "clipboard", `"op":"write","text":"` + strings.Repeat("a", maxClipboardText+1) + `"`, clipTextBad, clipTextFix},
		{"clipboard read unknown field", "clipboard", `"op":"read","x":1`, `unknown field "x"`, `Remove "x". ` + clipReadFix},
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

// m22Cases are the refusals of the M2.2 arguments (#247): hand_over, tab_add, act
// type_secret with field, until user_done, secret from a client, and the clipboard
// text (spec 17.4, Secrets, item 13). args are whole, because tab_add takes no tab_id.
var m22Cases = []variantCase{
	{"hand_over no reason", "hand_over", `{"tab_id":12}`, "reason is required", "Add reason: a string of 1 to 200 characters."},
	{"hand_over empty reason", "hand_over", `{"reason":"","tab_id":12}`,
		"reason must be a string of 1 to 200 characters", "Set reason to a string of 1 to 200 characters."},
	{"hand_over long reason", "hand_over", `{"reason":"` + strings.Repeat("r", 201) + `","tab_id":12}`,
		"reason must be a string of 1 to 200 characters", "Set reason to a string of 1 to 200 characters."},
	{"tab_add field", "tab_add", `{"x":1}`, `unknown field "x"`, `Remove "x". tab_add takes no arguments.`},
	{"type_secret no ref", "act", `{"action":"type_secret","field":"Password","tab_id":12}`, "type_secret needs ref", typeSecretFix},
	{"type_secret no field", "act", `{"action":"type_secret","ref":"e1","tab_id":12}`, "type_secret needs field", typeSecretFix},
	{"type_secret text", "act", `{"action":"type_secret","field":"Password","ref":"e1","tab_id":12,"text":"hunter2"}`,
		"type_secret does not use text", typeSecretFix},
	{"type_secret point", "act", `{"action":"type_secret","field":"Password","point":{"x":1,"y":2},"tab_id":12}`,
		"type_secret does not use point", typeSecretFix},
	{"click field", "act", `{"action":"click","field":"Password","ref":"e1","tab_id":12}`, "click does not use field", clickFix},
	{"field slash", "act", `{"action":"type_secret","field":"a/b","ref":"e1","tab_id":12}`, fieldMessage, fieldFix},
	{"field 41 characters", "act", `{"action":"type_secret","field":` + key41 + `,"ref":"e1","tab_id":12}`, fieldMessage, fieldFix},
	{"field number", "act", `{"action":"type_secret","field":5,"ref":"e1","tab_id":12}`, fieldMessage, fieldFix},
	{"type_secret secret", "act", `{"action":"type_secret","field":"Password","ref":"e1","secret":{"site":"a","value":"b"},"tab_id":12}`,
		`unknown field "secret"`, `Remove "secret". ` + typeSecretFix},
	{"user_done value", "wait_for", `{"tab_id":12,"until":"user_done","value":"x"}`, "until user_done does not use value", userDoneFix},
	{"clipboard chord", "act", `{"action":"key","key":"c","modifiers":["Meta"],"tab_id":12}`, clipboardMessage, clipboardFix},
}

// TestM22Refusals is UC57: each M2.2 argument has a bad_args check with its exact
// message and fix, through the raw tools/call path. A call past the checks would get
// no_browser, so bad_args shows that the handler did not run.
func TestM22Refusals(t *testing.T) {
	for _, tt := range m22Cases {
		t.Run(tt.name, func(t *testing.T) {
			wantBlockText(t, callTool(t, fullChain(bareDaemon(t, Config{})), t.Context(), tt.tool, tt.args), tt.message, tt.fix)
		})
	}
}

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
			wantBlockText(t, callTool(t, fullChain(bareDaemon(t, Config{})), t.Context(), tt.tool, callArgs(tt.args)), tt.message, tt.fix)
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
		`"action":"type_secret","field":"Password","ref":"e1"`,
		`"action":"type_secret","field":` + key40 + `,"quiet_ms":0,"ref":"e5"`,
		`"action":"type_secret","field":"My key_2-x","ref":"e999999"`,
	} {
		if block := callTool(t, fullChain(bareDaemon(t, Config{})), t.Context(), "act", callArgs(body)); block["code"] != "no_browser" {
			t.Errorf("%s: block = %v, want it past the checks", body, block)
		}
	}
}

// TestWaitForUntilRefusals keeps the good forms of until. Its refusals are rows of
// variantCases and m22Cases, which TestActionTableRefusals and TestM22Refusals run
// with their exact texts.
func TestWaitForUntilRefusals(t *testing.T) {
	for _, body := range []string{`"until":"idle"`, `"until":"text","value":"Saved"`, `"until":"ref","value":"e5"`, `"timeout_ms":100,"until":"idle"`,
		`"until":"user_done"`, `"timeout_ms":20000,"until":"user_done"`} {
		if _, refusal := checkArgs(toolNamed(t, "wait_for"), json.RawMessage(callArgs(body))); refusal != nil {
			t.Errorf("%s: %v", body, refusal)
		}
	}
}

// TestClipboardOpForms keeps the good forms of op, with text at both bounds. Its
// refusals are rows of variantCases, which TestActionTableRefusals runs.
func TestClipboardOpForms(t *testing.T) {
	for _, body := range []string{`"op":"read"`, `"op":"write","text":"a"`, `"op":"write","text":"` + strings.Repeat("a", maxClipboardText) + `"`} {
		if _, refusal := checkArgs(toolNamed(t, "clipboard"), json.RawMessage(callArgs(body))); refusal != nil {
			t.Errorf("%.40s: %v", body, refusal)
		}
	}
}

// TestVariantFixNamesItsFields: the fix of each row names, as whole words, the fields
// of the row and the common fields, apart from the selector, and no other field of
// the tool. Only the note of type_secret is left out, because it says "the key name",
// and key is a field of act. Every other note still counts, so a field that a note
// names wrongly still fails.
func TestVariantFixNamesItsFields(t *testing.T) {
	word := regexp.MustCompile(`[a-z_0-9]+`)
	note := regexp.MustCompile(`\(the key name[^)]*\)`)
	for _, vt := range []*variantTable{&actVariants, &untilVariants, &clipboardVariants} {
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
				words := word.FindAllString(note.ReplaceAllString(rest, ""), -1)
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
	for _, vt := range []*variantTable{&actVariants, &untilVariants, &clipboardVariants} {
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
	if want := []string{"click", "double_click", "right_click", "hover", "type", "key", "scroll", "select", "drag", "dialog", "type_secret"}; !slices.Equal(actVariants.values(), want) {
		t.Errorf("actions = %v, want %v", actVariants.values(), want)
	}
	if want := []string{"text", "ref", "idle", "user_done"}; !slices.Equal(untilVariants.values(), want) {
		t.Errorf("until = %v, want %v", untilVariants.values(), want)
	}
	if want := []string{"read", "write"}; !slices.Equal(clipboardVariants.values(), want) {
		t.Errorf("clipboard ops = %v, want %v", clipboardVariants.values(), want)
	}
}

// TestModifiersText keeps the modifiers text, which takers derives from the action
// table, byte for byte: make toolsize records the size of the tool list.
func TestModifiersText(t *testing.T) {
	def := toolNamed(t, "act")
	i := slices.IndexFunc(def.fields, func(f field) bool { return f.name == "modifiers" })
	if i < 0 {
		t.Fatal("act has no modifiers field")
	}
	if want := "Keys to hold during a click, double_click, right_click, hover, or key."; def.fields[i].desc != want {
		t.Errorf("modifiers desc = %q, want %q", def.fields[i].desc, want)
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
			message := tt.name + " must be a ref such as e5 from read_page or find"
			if value == `null` {
				message = tt.name + " must not be null"
			}
			wantRefusalText(t, "act", callArgs(tt.body), message, refFix)
		}
	}
	for _, value := range strs {
		wantRefusalText(t, "wait_for", callArgs(`"until":"ref","value":`+value), "value must be a ref such as e5 from read_page or find", refFix)
	}
	for _, value := range []string{`5`, `""`, `null`} {
		_, refusal := checkArgs(toolNamed(t, "wait_for"), json.RawMessage(callArgs(`"until":"ref","value":`+value)))
		wantBadArgs(t, refusal)
		if !strings.HasPrefix(refusal.Message, "value must") || !strings.Contains(refusal.Fix, "a string of 1 to 200 characters") {
			t.Errorf("value %s: got %q, fix %q", value, refusal.Message, refusal.Fix)
		}
	}
}

// TestClipboardChord is spec 17.3, field rule 5, with the text of spec 17.4 (Secrets,
// item 13).
func TestClipboardChord(t *testing.T) {
	for _, body := range []string{
		`"action":"key","key":"c","modifiers":["Meta"]`,
		`"action":"key","key":"x","modifiers":["Meta"]`,
		`"action":"key","key":"V","modifiers":["Meta"]`,
		`"action":"key","key":"c","modifiers":["Meta","Shift"]`,
		`"action":"key","key":"v","modifiers":["Shift","Meta"],"ref":"e1"`,
	} {
		wantRefusalText(t, "act", callArgs(body), clipboardMessage, clipboardFix)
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

// TestM22ValuesRefused keeps the name that row UC25 of the M2.1 gate runs. Spec 17.3,
// field rule 6 ends with M2.2 (plan A1): type_secret with ref and field passes, and so
// does user_done. An unknown value gets the fix that names the values of M2.2.
func TestM22ValuesRefused(t *testing.T) {
	for _, tt := range []struct{ tool, body string }{
		{"act", `"action":"type_secret","field":"Password","ref":"e1"`},
		{"wait_for", `"until":"user_done"`},
	} {
		if _, refusal := checkArgs(toolNamed(t, tt.tool), json.RawMessage(callArgs(tt.body))); refusal != nil {
			t.Errorf("%s %s: %v", tt.tool, tt.body, refusal)
		}
	}
	for _, tt := range []struct{ tool, body, message, fix string }{
		{"act", `"action":"type_password","ref":"e1"`,
			"action must be one of click, double_click, right_click, hover, type, key, scroll, select, drag, dialog, type_secret",
			"Set action to one of click, double_click, right_click, hover, type, key, scroll, select, drag, dialog, type_secret."},
		{"wait_for", `"until":"done"`, "until must be one of text, ref, idle, user_done", "Set until to one of text, ref, idle, user_done."},
	} {
		wantRefusalText(t, tt.tool, callArgs(tt.body), tt.message, tt.fix)
	}
}

// TestExtraFieldOnActNamesActionFields: with a valid action, the fix of an unknown
// field names the fields of that action. Else it names every field of the tool.
func TestExtraFieldOnActNamesActionFields(t *testing.T) {
	const all = `Remove "selector". act takes only these fields: tab_id, action, ref, point, text, key, modifiers, dx, dy, option, to_ref, to_point, accept, field, quiet_ms.`
	for _, tt := range []struct{ tool, body, fix string }{
		{"act", `"action":"click","ref":"e1","selector":"#buy"`, `Remove "selector". ` + clickFix},
		{"act", `"action":"scroll","selector":"#buy"`, `Remove "selector". ` + scrollFix},
		{"act", `"action":"type_secret","selector":"#buy"`, `Remove "selector". ` + typeSecretFix},
		{"act", `"action":"type_password","selector":"#buy"`, all},
		{"act", `"action":5,"selector":"#buy"`, all},
		{"act", `"selector":"#buy"`, all},
		{"wait_for", `"selector":"#buy","until":"idle"`, `Remove "selector". ` + idleFix},
		{"wait_for", `"selector":"#buy","until":"user_done"`, `Remove "selector". ` + userDoneFix},
	} {
		wantRefusalText(t, tt.tool, callArgs(tt.body), `unknown field "selector"`, tt.fix)
	}
}
