package m2

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The verdict of chain claim CC1: a ref from read_page makes a trusted click and trusted
// key events on a local test page, and a password field gets no key (UC8, UC10, UC12,
// UC26, and the audit half of UC4). It also checks the chord of spec 17.3, Type and
// key, record item 9: Meta+A selects all of the text in Name, so the type after it
// replaces the whole value. cc1.sh writes the evidence folder $LBA_GATE_OUT/cc1,
// and testdata/cc1/<case> holds the same files:
//
//	calls.json   the call list of the client, as the probe read it
//	probe.out    the probe output of the client
//	audit.jsonl  the lines that the run added to the audit log of the daemon
//	server.log   the lines that the run added to the log of the test server
const (
	CC1Pass   = "CC1 PASS"
	CC1Client = "cc1-input" // The client name of cc1.sh. Its audit lines carry it.

	CC1CallsFile  = "calls.json"
	CC1ProbeFile  = "probe.out"
	CC1AuditFile  = "audit.jsonl"
	CC1ServerFile = "server.log"

	cc1Typed   = "LBA-TYPED-1" // The text of the type in Name.
	cc1Chorded = "LBA-CHORD-1" // The text of the type after the chord, in place of cc1Typed.
)

// The save names of the steps that the verdict judges. cc1.sh gives each of these steps
// its name in the save key of the call list, and the verdict finds the step by it, so
// the two cannot drift. Each act takes its ref from the items of the read_page before
// it, because a type that changes the page makes the refs of an earlier read stale.
const (
	cc1Read         = "read"  // read_page before the click.
	cc1Press        = "press" // The click, the minimal payload: tab_id, action, ref.
	cc1ReadName     = "read_name"
	cc1Name         = "name" // type LBA-TYPED-1 in Name.
	cc1ReadPassword = "read_password"
	cc1Password     = "password" // type x in Password.
	cc1ReadChord    = "read_chord"
	cc1Chord        = "chord" // key a with Meta in Name.
	cc1ReadReplace  = "read_replace"
	cc1Replace      = "replace" // type LBA-CHORD-1 in Name.
)

// cc1Files are the evidence files that CC1Verdict reads.
var cc1Files = []string{CC1CallsFile, CC1ProbeFile, CC1AuditFile, CC1ServerFile}

// cc1Target is one act of the list: its save name, what the reasons call it, the name
// of its item in the read_page before it, and the id of that node on
// test/pages/m2/click.html.
type cc1Target struct{ save, what, name, id string }

var (
	cc1Button   = cc1Target{cc1Press, "the click on Press me", "Press me", "press"}
	cc1NameBox  = cc1Target{cc1Name, "the type in Name", "Name", "name"}
	cc1Secret   = cc1Target{cc1Password, "the type in Password", "Password", "password"}
	cc1ChordBox = cc1Target{cc1Chord, "the chord in Name", "Name", "name"}
	cc1Retyped  = cc1Target{cc1Replace, "the type after the chord", "Name", "name"}
	cc1Pressed  = []string{"mousedown", "mouseup", "click"} // The events of the click.
)

// CC1Verdict reads the evidence folder dir and returns the one line of the claim and
// whether it passed.
func CC1Verdict(dir string) (line string, pass bool) {
	files, reasons := readEvidence(dir, cc1Files)
	if len(reasons) == 0 {
		reasons = cc1Reasons(files)
	}
	return claimLine("CC1", reasons), len(reasons) == 0
}

// cc1Block is the part of a text block that the verdict reads: the code of a failure,
// the ok of an act, and the items of a read_page.
type cc1Block struct {
	Code   string `json:"code"`
	Result struct {
		OK bool `json:"ok"`
	} `json:"result"`
	Page struct {
		Items []struct {
			Ref  string `json:"ref"`
			Name string `json:"name"`
		} `json:"items"`
	} `json:"page"`
}

// cc1Reasons returns the reasons of a CC1 FAIL from the evidence files, in the order of
// the claim. No reasons is CC1 PASS.
func cc1Reasons(files map[string][]byte) []string {
	l, err := readCallList(files[CC1CallsFile], files[CC1ProbeFile])
	if err != nil {
		return []string{"the call list cannot be read: " + err.Error()}
	}
	reports := readReports(files[CC1ServerFile])
	var reasons []string
	add := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	keep := func(why string) {
		if why != "" {
			reasons = append(reasons, why)
		}
	}

	// The click: a ref from read_page, the minimal payload, a success, and the three
	// trusted events of the button. Each event report carries id and trusted, so no
	// report with trusted other than true is the trusted half of each event.
	_, why := cc1Ref(l, cc1Button)
	keep(why)
	keep(cc1Payload(l))
	keep(cc1Done(l, cc1Button))
	var missing []string
	for _, ev := range cc1Pressed {
		if !reported(reports, "page=click&ev="+ev+"&id="+cc1Button.id) {
			missing = append(missing, ev)
		}
	}
	if len(missing) > 0 {
		add("the server log has no %s from page=click for the button id %s", strings.Join(missing, ", "), cc1Button.id)
	}
	if untrusted := cc1Untrusted(reports); len(untrusted) > 0 {
		add("the server log has events with trusted other than true: %s", strings.Join(untrusted, ", "))
	}

	// The type in Name: one keydown and one keyup for each character, in the order of
	// the page, and the input of the whole text. The type after the chord adds the keys
	// of its own text.
	_, why = cc1Ref(l, cc1NameBox)
	keep(why)
	keep(cc1Done(l, cc1NameBox))
	down, up := cc1Keys(reports, "keydown", cc1NameBox.id), cc1Keys(reports, "keyup", cc1NameBox.id)
	if want := cc1Typed + cc1Chorded; down != want || up != want {
		add("the key events of the Name field (id %s) with no meta have the keydown keys %q and the keyup keys %q, want %s then %s in each",
			cc1NameBox.id, down, up, cc1Typed, cc1Chorded)
	}
	if query := "page=click&ev=input&id=" + cc1NameBox.id + "&v=" + cc1Typed; !reported(reports, query) {
		add("the server log has no %s", query)
	}

	// The type in Password: no event of the field, use_type_secret, and the mask of its
	// audit lines.
	if events := cc1Events(reports, cc1Secret.id); len(events) > 0 {
		add("the server log has events of the password field (id %s): %s", cc1Secret.id, strings.Join(events, ", "))
	}
	ref, why := cc1Ref(l, cc1Secret)
	keep(why)
	var b cc1Block
	switch why := l.block(cc1Secret.save, &b); {
	case why != "":
		add("%s: %s", cc1Secret.what, why)
	case b.Code != string(proto.CodeUseTypeSecret):
		add("%s returned %s, want %s", cc1Secret.what, answerOf(b.Code), proto.CodeUseTypeSecret)
	}
	if ref != "" {
		keep(cc1Masked(readAudit(files[CC1AuditFile]), ref))
	}

	// The chord (spec 17.3, Type and key, record item 9): Meta+A on Name succeeds, and
	// the type after it leaves only its own text, so the chord selected all of
	// LBA-TYPED-1. No test page reports a selection, so the value is the evidence.
	for _, t := range []cc1Target{cc1ChordBox, cc1Retyped} {
		_, why = cc1Ref(l, t)
		keep(why)
	}
	keep(cc1ChordKeys(l))
	keep(cc1Done(l, cc1ChordBox))
	keep(cc1Done(l, cc1Retyped))
	if !reported(reports, "page=click&ev=keydown&id="+cc1ChordBox.id+"&key=a&mods=meta") {
		add("the server log has no keydown of a with mods meta in Name, so the chord did not reach the page")
	}
	if query := "page=click&ev=input&id=" + cc1Retyped.id + "&v=" + cc1Chorded; !reported(reports, query) {
		add("the server log has no %s, so Meta+A did not select all of %s", query, cc1Typed)
	}
	return reasons
}

// cc1Ref returns the ref of the act of a target and why it fails, or "". The act must
// take its ref from the items of a read_page, and the item must have the name of the
// target, so the ref names that node. A step that is not in the list gives no reason
// here, because the check of its result names it.
func cc1Ref(l callList, t cc1Target) (string, string) {
	if _, ok := l.steps[t.save]; !ok {
		return "", ""
	}
	path := l.args(t.save).text("ref")
	read, n, ok := cc1ItemPath(path)
	if step, found := l.steps[read]; !ok || !found || l.entries[step-1].call() != "read_page" {
		return "", fmt.Sprintf("%s takes the ref %q, want $<save>.page.items.<n>.ref of a read_page", t.what, path)
	}
	var b cc1Block
	switch why := l.block(read, &b); {
	case why != "":
		return "", fmt.Sprintf("the read_page before %s: %s", t.what, why)
	case b.Code != "":
		return "", fmt.Sprintf("the read_page before %s failed with %s", t.what, b.Code)
	case n < 0 || n >= len(b.Page.Items):
		return "", fmt.Sprintf("the read_page before %s has %d items, so no item %d", t.what, len(b.Page.Items), n)
	case b.Page.Items[n].Name != t.name:
		return "", fmt.Sprintf("item %d of the read_page before %s is %q, want %s", n, t.what, b.Page.Items[n].Name, t.name)
	}
	return b.Page.Items[n].Ref, ""
}

// cc1ItemPath splits a probe path $<save>.page.items.<n>.ref (test/probe, expand) into
// the save name and n. It reports false for any other string.
func cc1ItemPath(path string) (string, int, bool) {
	rest, ok := strings.CutPrefix(path, "$")
	parts := strings.Split(rest, ".")
	if !ok || len(parts) != 5 || parts[1] != "page" || parts[2] != "items" || parts[4] != "ref" {
		return "", 0, false
	}
	n, err := strconv.Atoi(parts[3])
	return parts[0], n, err == nil
}

// cc1Payload checks the minimal payload of the claim: the click sends tab_id, action
// click, and ref, and nothing else.
func cc1Payload(l callList) string {
	step, ok := l.steps[cc1Press]
	if !ok {
		return "" // cc1Done names the missing step.
	}
	e, args := l.entries[step-1], l.args(cc1Press)
	if e.call() != "act" || !slices.Equal(slices.Sorted(maps.Keys(args)), []string{"action", "ref", "tab_id"}) || args.text("action") != "click" {
		return fmt.Sprintf("the click on Press me sends %s %s, want act with only tab_id, action click, and ref", e.call(), e["args"])
	}
	return ""
}

// cc1ChordKeys checks the chord of the list: act key a with the modifiers [Meta].
func cc1ChordKeys(l callList) string {
	step, ok := l.steps[cc1Chord]
	if !ok {
		return "" // cc1Done names the missing step.
	}
	e, args := l.entries[step-1], l.args(cc1Chord)
	var mods []string
	if e.call() != "act" || args.text("action") != "key" || args.text("key") != "a" ||
		json.Unmarshal(args["modifiers"], &mods) != nil || !slices.Equal(mods, []string{"Meta"}) {
		return fmt.Sprintf("the chord sends %s %s, want act key a with the modifiers [\"Meta\"]", e.call(), e["args"])
	}
	return ""
}

// cc1Done checks that the act of a target succeeded with ok: true. The server log shows
// what reached the page.
func cc1Done(l callList, t cc1Target) string {
	var b cc1Block
	switch why := l.block(t.save, &b); {
	case why != "":
		return fmt.Sprintf("%s: %s", t.what, why)
	case b.Code != "":
		return fmt.Sprintf("%s ended with %s", t.what, b.Code)
	case !b.Result.OK:
		return fmt.Sprintf("%s returned no ok: true", t.what)
	}
	return ""
}

// cc1Masked checks the audit lines of the type in Password: the call of this client
// with the ref of the field. Its start line has the text ***, and its end line has
// masked true.
func cc1Masked(audit []auditCall, ref string) string {
	i := slices.IndexFunc(audit, func(c auditCall) bool {
		return c.Client == CC1Client && c.Tool == "act" && c.arg("action") == "type" && c.arg("ref") == ref
	})
	switch {
	case i < 0:
		return "no audit line of the type in Password (" + ref + ")"
	case audit[i].arg("text") != "***":
		return fmt.Sprintf("the audit start line of the type in Password has the text %q, want ***", audit[i].arg("text"))
	case audit[i].End == nil:
		return "no audit end line of the type in Password"
	case !audit[i].End.Masked:
		return "the audit end line of the type in Password has masked false, want true"
	}
	return ""
}

// cc1Untrusted returns "<ev> of <id>" for each event report whose trusted is not true,
// once each, in the order of the log. An event report is one with an id (test/README.md).
func cc1Untrusted(reports []url.Values) []string {
	var events []string
	for _, r := range reports {
		if r.Has("id") && r.Get("trusted") != "true" {
			if event := r.Get("ev") + " of " + r.Get("id"); !slices.Contains(events, event) {
				events = append(events, event)
			}
		}
	}
	return events
}

// cc1Events returns the event types of the reports of one id, once each.
func cc1Events(reports []url.Values, id string) []string {
	var events []string
	for _, r := range reports {
		if r.Get("page") == "click" && r.Has("id") && r.Get("id") == id && !slices.Contains(events, r.Get("ev")) {
			events = append(events, r.Get("ev"))
		}
	}
	return events
}

// cc1Keys returns the keys of the reports of one key event type and id, in the order of
// n, joined. The log has the order in which the requests arrived, and the page numbers
// its reports. A report with meta in its mods is the chord, and it is left out: the
// chord is judged by the value after it, and that macOS gives the page the keyup of a
// key pressed with Meta is from general knowledge, not tested live.
func cc1Keys(reports []url.Values, ev, id string) string {
	var keyed []url.Values
	for _, r := range reports {
		meta := slices.Contains(strings.Split(r.Get("mods"), ","), "meta")
		if r.Get("page") == "click" && r.Get("ev") == ev && r.Has("id") && r.Get("id") == id && !meta {
			keyed = append(keyed, r)
		}
	}
	n := func(r url.Values) int { v, _ := strconv.Atoi(r.Get("n")); return v }
	slices.SortStableFunc(keyed, func(a, b url.Values) int { return n(a) - n(b) })
	var keys strings.Builder
	for _, r := range keyed {
		keys.WriteString(r.Get("key"))
	}
	return keys.String()
}
