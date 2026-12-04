package daemon

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The texts of the fields of form_fill (#403, D-c). An item text names the index of
// the item, and no text holds a value of the call.
const (
	formWants    = "an array of 1 to 20 objects, each with ref and exactly one of value, option, or secret"
	formMessage  = "fields must be " + formWants
	formFix      = "Set fields to " + formWants + "."
	formRequired = "Add fields: " + formWants + "."
	formValue    = "Val-9q2w" // A value that no text may hold.
)

// formShape returns the message and the fix of a bad item i.
func formShape(i string) (message, fix string) {
	return "fields[" + i + "] must have ref and exactly one of value, option, or secret",
		"Set fields[" + i + `] to {"ref": "e5", "value": "text"}, {"ref": "e5", "option": "label"}, or {"ref": "e5", "secret": "Password"}.`
}

// formList returns a value of fields with n copies of item.
func formList(n int, item string) string {
	return "[" + strings.TrimSuffix(strings.Repeat(item+",", n), ",") + "]"
}

// formArgs returns the args of a form_fill on tab 12 with fields set to value.
func formArgs(value string) string { return `{"fields":` + value + `,"tab_id":12}` }

// TestFormFillRefusals is UC18 and AC21: each bad fields gets bad_args with its exact
// message and fix, through the raw tools/call path. A call past the checks would get
// no_browser, so bad_args shows that the handler did not run. No text holds a value.
func TestFormFillRefusals(t *testing.T) {
	_, fix0 := formShape("0")
	shape0, _ := formShape("0")
	shape1, fix1 := formShape("1")
	good := `{"ref":"e1","value":"` + formValue + `"}`
	for _, tt := range []struct{ name, args, message, fix string }{
		{"no item", formArgs(`[]`), formMessage, formFix},
		{"21 items", formArgs(formList(21, good)), formMessage, formFix},
		{"an object", formArgs(`{}`), formMessage, formFix},
		{"null", formArgs(`null`), formMessage, formFix},
		{"a string", formArgs(`"` + formValue + `"`), formMessage, formFix},
		{"no fields", `{"tab_id":12}`, "fields is required", formRequired},
		{"an item that is a number", formArgs(`[1]`), shape0, fix0},
		{"an item that is null", formArgs(`[null]`), shape0, fix0},
		{"value and secret", formArgs(`[{"ref":"e1","value":"` + formValue + `","secret":"Password"}]`), shape0, fix0},
		{"value and option", formArgs(`[{"ref":"e1","value":"` + formValue + `","option":"` + formValue + `"}]`), shape0, fix0},
		{"no ref", formArgs(`[{"value":"` + formValue + `"}]`), shape0, fix0},
		{"a key text", formArgs(`[{"ref":"e1","text":"` + formValue + `"}]`), shape0, fix0},
		{"only ref", formArgs(`[{"ref":"e1"}]`), shape0, fix0},
		{"a repeated key", formArgs(`[{"ref":"e1","value":"` + formValue + `","value":"b"}]`), shape0, fix0},
		{"a bad ref", formArgs(`[{"ref":"e0","value":"` + formValue + `"}]`), "fields[0].ref must be a ref such as e5 from read_page or find", refFix},
		{"a ref that is a number", formArgs(`[{"ref":5,"value":"` + formValue + `"}]`), "fields[0].ref must be a ref such as e5 from read_page or find", refFix},
		{"an empty value", formArgs(`[{"ref":"e1","value":""}]`), "fields[0].value must be a string of 1 to 10000 characters", fix0},
		{"a value of 10001", formArgs(`[{"ref":"e1","value":"` + strings.Repeat("v", maxActText+1) + `"}]`),
			"fields[0].value must be a string of 1 to 10000 characters", fix0},
		{"a value that is a number", formArgs(`[{"ref":"e1","value":5}]`), "fields[0].value must be a string of 1 to 10000 characters", fix0},
		{"an option of 501", formArgs(`[{"ref":"e1","option":"` + strings.Repeat("o", 501) + `"}]`),
			"fields[0].option must be a string of 1 to 500 characters", fix0},
		{"a secret of 41", formArgs(`[{"ref":"e1","secret":` + key41 + `}]`),
			"fields[0].secret must be a key name of 1 to 40 letters, digits, spaces, _ or -, such as Password", fix0},
		{"a secret object", formArgs(`[{"ref":"e1","secret":{"site":"` + formValue + `","value":"` + formValue + `"}}]`),
			"fields[0].secret must be a key name of 1 to 40 letters, digits, spaces, _ or -, such as Password", fix0},
		{"a bad second item", formArgs(`[` + good + `,{"ref":"e2","value":"` + formValue + `","secret":"Password"}]`), shape1, fix1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			block := callTool(t, fullChain(bareDaemon(t, Config{})), t.Context(), toolFormFill, tt.args)
			wantBlockText(t, block, tt.message, tt.fix)
			raw, err := json.Marshal(block)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), formValue) {
				t.Errorf("the block holds a value: %s", raw)
			}
		})
	}
}

// TestFormFillBounds: the bounds of fields and of each key of an item pass checkArgs,
// and so does each kind of item alone.
func TestFormFillBounds(t *testing.T) {
	def := toolNamed(t, toolFormFill)
	for name, value := range map[string]string{
		"1 item":             `[{"ref":"e1","value":"a"}]`,
		"20 items":           formList(maxFormFields, `{"ref":"e1","value":"a"}`),
		"a value of 10000":   `[{"ref":"e1","value":"` + strings.Repeat("v", maxActText) + `"}]`,
		"an option of 500":   `[{"ref":"e1","option":"` + strings.Repeat("o", 500) + `"}]`,
		"a secret of 40":     `[{"ref":"e1","secret":` + key40 + `}]`,
		"a ref of 7":         `[{"ref":"e999999","value":"a"}]`,
		"an option":          `[{"ref":"e1","option":"Blue"}]`,
		"a secret":           `[{"ref":"e1","secret":"User name"}]`,
		"each kind in order": `[{"ref":"e3","value":"Ada"},{"ref":"e4","option":"Blue"},{"ref":"e5","secret":"Password"}]`,
		"spaces":             ` [ { "value" : "a" , "ref" : "e1" } ] `,
	} {
		args, refusal := checkArgs(def, json.RawMessage(formArgs(value)))
		if refusal != nil {
			t.Errorf("%s: %+v", name, *refusal)
			continue
		}
		if args.TabID == nil || *args.TabID != 12 {
			t.Errorf("%s: tab = %v", name, args.TabID)
		}
	}
}

// TestFormFieldsCanonical: the canonical form of fields keeps the order of the list,
// and sorts the keys of each item, with no spaces.
func TestFormFieldsCanonical(t *testing.T) {
	f := toolNamed(t, toolFormFill).fields[1]
	got, ok := f.value([]byte(`[ {"value":"Ada", "ref":"e9"}, {"secret":"Password","ref":"e1"}, {"ref":"e5","option":"<Blue & red>"} ]`))
	const want = `[{"ref":"e9","value":"Ada"},{"ref":"e1","secret":"Password"},{"option":"<Blue & red>","ref":"e5"}]`
	if !ok || string(got) != want {
		t.Errorf("value = %s, %v, want %s", got, ok, want)
	}
}

// TestFormFieldsSchemaAgrees: for each sample, the schema of fields gives the verdict
// of the check, except the samples that only the rule "exactly one of value, option,
// or secret" refuses: the schema passes them, and the check refuses them.
func TestFormFieldsSchemaAgrees(t *testing.T) {
	f := toolNamed(t, toolFormFill).fields[1]
	raw, err := proto.EncodeValue(f.schema())
	if err != nil {
		t.Fatal(err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	both := []string{
		`[{"ref":"e1","value":"a"}]`, `[{"ref":"e1","option":"Blue"}]`, `[{"ref":"e1","secret":"Password"}]`,
		formList(maxFormFields, `{"ref":"e1","value":"a"}`), `[{"ref":"e1","secret":` + key40 + `}]`,
	}
	neither := []string{
		`[]`, formList(maxFormFields+1, `{"ref":"e1","value":"a"}`), `[1]`, `[null]`, `{}`, `null`, `"x"`, `[["e1"]]`,
		`[{"ref":"e0","value":"a"}]`, `[{"ref":"e1","value":""}]`, `[{"ref":"e1","text":"a"}]`, `[{"value":"a"}]`,
		`[{"ref":"e1","option":"` + strings.Repeat("o", 501) + `"}]`, `[{"ref":"e1","value":"` + strings.Repeat("v", maxActText+1) + `"}]`,
		`[{"ref":"e1","secret":` + key41 + `}]`, `[{"ref":"e1","secret":{"site":"a","value":"b"}}]`, `[{"ref":"e1","value":5}]`,
	}
	onlyCheck := []string{
		`[{"ref":"e1"}]`, `[{"ref":"e1","value":"a","secret":"Password"}]`, `[{"ref":"e1","value":"a","option":"b"}]`,
		`[{"ref":"e1","value":"a","value":"b"}]`,
	}
	for _, tt := range []struct {
		samples       []string
		check, schema bool
	}{{both, true, true}, {neither, false, false}, {onlyCheck, false, true}} {
		for _, value := range tt.samples {
			var v any
			if err := json.Unmarshal([]byte(value), &v); err != nil {
				t.Fatal(err)
			}
			schemaOK := rs.Validate(v) == nil
			checkOK := checkField(f, []byte(value), new(checkedArgs)) == nil
			if checkOK != tt.check || schemaOK != tt.schema {
				t.Errorf("%.80s: check %v, schema %v, want %v and %v", value, checkOK, schemaOK, tt.check, tt.schema)
			}
		}
	}
}

// TestFormFillLoopBreaker is UC18: the loop breaker counts a refused form_fill as any
// bad_args, so the fourth identical call gets repeated_failure.
func TestFormFillLoopBreaker(t *testing.T) {
	h := fullChain(bareDaemon(t, Config{}))
	args := formArgs(formList(maxFormFields+1, `{"ref":"e1","value":"x"}`))
	for range loopLimit {
		wantBlockText(t, callTool(t, h, t.Context(), toolFormFill, args), formMessage, formFix)
	}
	if block := callTool(t, h, t.Context(), toolFormFill, args); block["code"] != string(proto.CodeRepeatedFailure) {
		t.Errorf("fourth call: %v", block)
	}
}
