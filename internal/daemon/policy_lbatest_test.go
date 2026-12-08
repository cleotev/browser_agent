//go:build darwin && lbatest

package daemon

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

// writeFileIn writes text at path with this mode, and makes the folder with mode
// 0700 if it is missing.
func writeFileIn(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil { // The umask narrows the mode of a new file.
		t.Fatal(err)
	}
}

// writeUserPolicy writes the policy file of the user in the current root.
func writeUserPolicy(t *testing.T, text string, mode os.FileMode) {
	t.Helper()
	path, err := paths.UserPolicyPath()
	if err != nil {
		t.Fatal(err)
	}
	writeFileIn(t, path, text, mode)
}

// withUserPolicy returns options that write the user file before the daemon starts.
func withUserPolicy(t *testing.T, text string) daemonOpts {
	return daemonOpts{before: func(string) { writeUserPolicy(t, text, 0o600) }}
}

// listsOf decodes the lists of a hello. It fails on a key that Lists does not have.
func listsOf(t *testing.T, e proto.Envelope) proto.Lists {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(string(e.Lists)))
	dec.DisallowUnknownFields()
	var lists proto.Lists
	if err := dec.Decode(&lists); err != nil {
		t.Fatalf("lists %s: %v", e.Lists, err)
	}
	return lists
}

// policyOf returns the eight policy values of a browser_status block, and fails
// unless each is there.
func policyOf(t *testing.T, block map[string]any) policyStatus {
	t.Helper()
	wantSuccess(t, block)
	result := block["result"].(map[string]any)
	count := func(key string) int {
		v, ok := result[key].(float64)
		if !ok {
			t.Errorf("result has no count %s: %v", key, result)
		}
		return int(v)
	}
	user, _ := result["user_policy"].(string)
	org, _ := result["organization_policy"].(string)
	return policyStatus{
		User: policy.Status(user), Organization: policy.Status(org),
		UserRules: count("user_policy_rules"), UserSkipped: count("user_policy_skipped"),
		OrganizationRules: count("organization_policy_rules"), OrganizationSkipped: count("organization_policy_skipped"),
		UserTools: count("user_policy_tools"), OrganizationTools: count("organization_policy_tools"),
	}
}

// wantEndPolicy fails unless an audit end line has the eight policy keys with the
// values of want.
func wantEndPolicy(t *testing.T, end map[string]any, want policyStatus) {
	t.Helper()
	for key, v := range map[string]any{
		"user_policy": string(want.User), "organization_policy": string(want.Organization),
		"user_policy_rules": float64(want.UserRules), "user_policy_skipped": float64(want.UserSkipped),
		"organization_policy_rules":   float64(want.OrganizationRules),
		"organization_policy_skipped": float64(want.OrganizationSkipped),
		"user_policy_tools":           float64(want.UserTools),
		"organization_policy_tools":   float64(want.OrganizationTools),
	} {
		if got, ok := end[key]; !ok || got != v {
			t.Errorf("end line: %s = %v (present %v), want %v", key, got, ok, v)
		}
	}
}

// wantNoFileText fails if text names a policy file, a path, or an item that the
// reader left out (spec 17, refusal text).
func wantNoFileText(t *testing.T, root, text string) {
	t.Helper()
	for _, bad := range slices.Concat([]string{"policy.md", "Library", root, "/config", "/organization"}, skippedTexts) {
		if strings.Contains(text, bad) {
			t.Errorf("the text has %q: %s", bad, text)
		}
	}
}

// TestHelloListsFromUserFile is the hand-on of the ## Chain of issue 248. The
// only input is the text of policy.md in the config folder. The first hello at
// the fake host has each item with source user, and each repeat hello has the
// same lists. nextHello checks each hello against schema/messages.schema.json.
func TestHelloListsFromUserFile(t *testing.T) {
	const text = "## Block\n- blocked.example\n- Example.com/Admin\n" +
		"## Ask names\n- confirm booking\n## Category financial\n- localhost:8765\n"
	h := startDaemon(t, withUserPolicy(t, text))
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	first := f.nextHello(t, "the first form")
	lists := listsOf(t, first)
	wantBlock := []proto.BlockItem{
		{Host: "blocked.example", Source: proto.SourceUser},
		{Host: "example.com", Path: "/Admin", Source: proto.SourceUser},
	}
	if !slices.Equal(lists.Block, wantBlock) {
		t.Errorf("block = %+v, want %+v", lists.Block, wantBlock)
	}
	if !slices.Equal(lists.Names, []proto.NameItem{{Text: "confirm booking", Source: proto.SourceUser}}) {
		t.Errorf("names = %+v", lists.Names)
	}
	wantSites := []proto.CategorySiteItem{{Category: "financial", Site: "localhost:8765", Source: proto.SourceUser}}
	if !slices.Equal(lists.CategorySites, wantSites) {
		t.Errorf("category_sites = %+v", lists.CategorySites)
	}
	const want = `{"block":[{"host":"blocked.example","source":"user"},{"host":"example.com","path":"/Admin","source":"user"}],` +
		`"names":[{"text":"confirm booking","source":"user"}],"autocomplete":[],"paths":[],"block_categories":[],` +
		`"category_sites":[{"category":"financial","site":"localhost:8765","source":"user"}]}`
	if string(first.Lists) != want {
		t.Errorf("lists = %s\nwant    %s", first.Lists, want)
	}
	f.answerStatus(t, "b1")
	if repeat := f.nextHello(t, "the repeat hello"); string(repeat.Lists) != want {
		t.Errorf("repeat lists = %s", repeat.Lists)
	}
}

// TestHelloUserThenOrganization gives the hello a user item and an organization
// item for each list, and reads both in the envelope: the user item first. The
// source organization has no gate row (A24), so this test and the tests of
// internal/policy are its proof. On a test root no organization file passes the
// owner check, so the test sets the state that loadPolicy would set.
func TestHelloUserThenOrganization(t *testing.T) {
	const text = "## Block\n- %[1]s.example\n## Ask names\n- %[1]s name\n## Ask autocomplete\n- %[1]s-token\n" +
		"## Ask paths\n- %[1]s-path\n## Block categories\n- adult\n## Category piracy\n- %[1]s-site.example\n"
	parse := func(who string, source proto.ErrorSource) policy.File {
		f := policy.Parse([]byte(strings.ReplaceAll(text, "%[1]s", who)), source, nil)
		if f.Status != policy.StatusOK || f.Rules != 6 {
			t.Fatalf("%s: status %s, rules %d", who, f.Status, f.Rules)
		}
		return f
	}
	h := startDaemon(t, daemonOpts{})
	h.mu.Lock()
	h.policy = newPolicyState(parse("mine", proto.SourceUser), parse("theirs", proto.SourceOrganization))
	h.mu.Unlock()
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	lists := listsOf(t, f.nextHello(t, "the first form"))
	const user, org = proto.SourceUser, proto.SourceOrganization
	if !slices.Equal(lists.Block, []proto.BlockItem{{Host: "mine.example", Source: user}, {Host: "theirs.example", Source: org}}) {
		t.Errorf("block = %+v", lists.Block)
	}
	if !slices.Equal(lists.Names, []proto.NameItem{{Text: "mine name", Source: user}, {Text: "theirs name", Source: org}}) {
		t.Errorf("names = %+v", lists.Names)
	}
	if !slices.Equal(lists.Autocomplete, []proto.AutocompleteItem{{Value: "mine-token", Source: user}, {Value: "theirs-token", Source: org}}) {
		t.Errorf("autocomplete = %+v", lists.Autocomplete)
	}
	if !slices.Equal(lists.Paths, []proto.PathItem{{Segment: "mine-path", Source: user}, {Segment: "theirs-path", Source: org}}) {
		t.Errorf("paths = %+v", lists.Paths)
	}
	if !slices.Equal(lists.BlockCategories, []proto.BlockCategoryItem{{Category: "adult", Source: user}, {Category: "adult", Source: org}}) {
		t.Errorf("block_categories = %+v", lists.BlockCategories)
	}
	if !slices.Equal(lists.CategorySites, []proto.CategorySiteItem{
		{Category: "piracy", Site: "mine-site.example", Source: user}, {Category: "piracy", Site: "theirs-site.example", Source: org},
	}) {
		t.Errorf("category_sites = %+v", lists.CategorySites)
	}
}

// quotesText is a policy file at both limits whose lists are the longest on the
// wire: 2,000 items of 100 quotes, which JSON writes as 2 bytes each
// (TestHelloAtLimitsSeals).
var quotesText = limitText("Ask names", `"`)

// longProfiles is a profile count of Local State, beside Default, with which a
// hello is too large for seal with the lists of quotesText, and fits with a short
// list. The limits of a file alone cannot make a hello too large
// (TestHelloAtLimitsSeals), so the profile list adds the rest.
const longProfiles = 5000

// writeProfiles writes a Local State with the profile Default and n more, each
// with a name of 100 bytes.
func writeProfiles(t *testing.T, n int) {
	t.Helper()
	var state strings.Builder
	state.WriteString(`{"profile":{"info_cache":{"Default":{"name":"Home"}`)
	name := strings.Repeat("n", 100)
	for i := range n {
		fmt.Fprintf(&state, `,"Profile %d":{"name":%q}`, i, name)
	}
	state.WriteString(`}}}`)
	writeLocalState(t, state.String())
}

// setPolicy sets the state that loadPolicy would set for these two texts. On a
// test root no organization file passes the owner check, so a test of the
// organization items sets the state after the start.
func setPolicy(h *testDaemon, user, organization string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.policy = newPolicyState(policy.Parse([]byte(user), proto.SourceUser, nil),
		policy.Parse([]byte(organization), proto.SourceOrganization, nil))
}

// TestHelloTooLargeSendsEmptyLists: a user file with the status ok and a long
// profile list of Local State make the hello too large for seal. The host still
// gets a hello, with empty lists and the profiles, and browser_status shows
// too_large with no count.
func TestHelloTooLargeSendsEmptyLists(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{before: func(string) {
		writeUserPolicy(t, quotesText, 0o600)
		writeProfiles(t, longProfiles)
	}})
	if got := h.policyNow().status; got.User != policy.StatusOK || got.UserRules != policy.MaxItems {
		t.Fatalf("before the hello: status = %+v", got)
	}
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	first := f.nextHello(t, "the first form")
	if string(first.Lists) != emptyLists {
		t.Errorf("lists has %d bytes, want the empty lists", len(first.Lists))
	}
	if len(first.Profiles) != longProfiles+1 {
		t.Errorf("the hello has %d profiles", len(first.Profiles))
	}
	f.answerStatus(t, "b1")
	if repeat := f.nextHello(t, "the repeat hello"); string(repeat.Lists) != emptyLists {
		t.Errorf("repeat lists has %d bytes", len(repeat.Lists))
	}
	f.extHello(t, "b1", proto.ProtocolVersion)
	f.answerStatus(t, "b1")
	h.waitStatus(t, f)

	want := policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusNone}
	if got := policyOf(t, callStatus(t, cs, f, "b1")); got != want {
		t.Errorf("status = %+v, want %+v", got, want)
	}
	if log := h.stderr.String(); strings.Count(log, "too large with the policy lists") != 1 {
		t.Errorf("log = %q", log)
	}
}

// TestHelloTooLargeDropsUserListsFirst is issue 306. With a long profile list the
// hello is too large with the lists of a file at the limits of quotes. The user
// items go first, so the hello carries the organization item, and the user file
// shows too_large. Only when the organization items alone make the hello too large
// do both lists go out empty. browser_status and its audit end line show the
// state.
func TestHelloTooLargeDropsUserListsFirst(t *testing.T) {
	const userLine, orgLine = "so the user lists go out empty", "so the organization lists go out empty"
	for _, tt := range []struct {
		name, user, org string
		lists           string // The lists of each hello.
		want            policyStatus
		logs            map[string]int // The count of each log line.
	}{
		{"the user lists are too large", quotesText, "## Block\n- org.example\n", orgBlockLists,
			policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusOK, OrganizationRules: 1},
			map[string]int{userLine: 1, orgLine: 0}},
		{"the organization lists alone are too large", "## Block\n- mine.example\n", quotesText, emptyLists,
			policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusTooLarge},
			map[string]int{userLine: 1, orgLine: 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{before: func(string) { writeProfiles(t, longProfiles) }})
			setPolicy(h, tt.user, tt.org)
			f := h.dial(t)
			f.hello(t, proto.ProtocolVersion)
			first := f.nextHello(t, "the first form")
			if string(first.Lists) != tt.lists {
				t.Errorf("lists has %d bytes, want %s", len(first.Lists), tt.lists)
			}
			if len(first.Profiles) != longProfiles+1 {
				t.Errorf("the hello has %d profiles", len(first.Profiles))
			}
			f.answerStatus(t, "b1")
			if repeat := f.nextHello(t, "the repeat hello"); string(repeat.Lists) != tt.lists {
				t.Errorf("repeat lists has %d bytes", len(repeat.Lists))
			}
			f.extHello(t, "b1", proto.ProtocolVersion)
			f.answerStatus(t, "b1")
			h.waitStatus(t, f)

			if got := policyOf(t, callStatus(t, cs, f, "b1")); got != tt.want {
				t.Errorf("status = %+v, want %+v", got, tt.want)
			}
			_, end := wantPair(t, "browser_status")
			wantEndPolicy(t, end, tt.want)
			log := h.stderr.String()
			for line, n := range tt.logs {
				if strings.Count(log, line) != n {
					t.Errorf("the log has %q %d times, want %d: %q", line, strings.Count(log, line), n, log)
				}
			}
		})
	}
}

// TestHelloTooLargeWithNoListDropsNothing: a profile list that makes the hello too
// large alone loses the hello, and no list drops, because a drop would not save
// it. So a user who makes Local State long for a moment does not switch off the
// organization rules: once Local State is short again, the next hello carries the
// items of both files, and the status is as it was read.
func TestHelloTooLargeWithNoListDropsNothing(t *testing.T) {
	h := startDaemon(t, daemonOpts{before: func(string) { writeProfiles(t, 9000) }}) // Over 1 MiB alone.
	setPolicy(h, "## Block\n- mine.example\n", "## Block\n- org.example\n")
	want := h.policyNow()
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	status := f.nextStatus(t) // The hello is lost, so the inner browser_status comes first.
	if got := h.policyNow(); string(got.lists) != string(want.lists) || got.status != want.status {
		t.Errorf("after the lost hello: lists = %s, status = %+v", got.lists, got.status)
	}

	writeProfiles(t, 0)
	f.sendStatus(t, status.ID, "b1") // The status answer sends the hello again.
	lists := listsOf(t, f.nextHello(t, "the hello after Local State is short"))
	wantBlock := []proto.BlockItem{{Host: "mine.example", Source: proto.SourceUser}, {Host: "org.example", Source: proto.SourceOrganization}}
	if !slices.Equal(lists.Block, wantBlock) {
		t.Errorf("block = %+v, want %+v", lists.Block, wantBlock)
	}
	if got := h.policyNow().status; got != want.status {
		t.Errorf("status = %+v, want %+v", got, want.status)
	}
	if log := h.stderr.String(); strings.Contains(log, "go out empty") || !strings.Contains(log, proto.ErrWriteTooLarge.Error()) {
		t.Errorf("log = %q", log)
	}
}

// TestBrowserStatusPolicy is the count sample of issue 248 with an organization
// file in the test root, which root does not own. It reads the result, the audit
// end line, and the log, and then shows that an edit after start changes nothing.
func TestBrowserStatusPolicy(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{before: func(string) {
		writeUserPolicy(t, countSample, 0o600)
		writeFileIn(t, paths.OrgPolicyPath(), "## Block\n- org.example\n", 0o644)
	}})
	if !strings.HasPrefix(paths.OrgPolicyPath(), h.root+"/organization/") {
		t.Fatalf("the organization file is at %s, outside the root", paths.OrgPolicyPath())
	}
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	first := f.nextHello(t, "the first form")
	lists := listsOf(t, first)
	if len(lists.Block) != 2 || lists.Block[0] != (proto.BlockItem{Host: "blocked.example", Source: proto.SourceUser}) {
		t.Errorf("block = %+v", lists.Block)
	}
	if text := string(first.Lists); strings.Contains(text, "org.example") || strings.Contains(text, "organization") {
		t.Errorf("an unsafe organization file gave an item: %s", text)
	}
	for _, bad := range skippedTexts {
		if strings.Contains(string(first.Lists), `"`+bad+`"`) {
			t.Errorf("the lists have the item %q that was left out", bad)
		}
	}
	f.answerStatus(t, "b1")
	f.nextHello(t, "the repeat hello")
	f.extHello(t, "b1", proto.ProtocolVersion)
	f.answerStatus(t, "b1")
	h.waitStatus(t, f)

	want := policyStatus{User: policy.StatusOK, Organization: policy.StatusUnsafe, UserRules: 6, UserSkipped: 4}
	status := func() string {
		t.Helper()
		block := callStatus(t, cs, f, "b1")
		if got := policyOf(t, block); got != want {
			t.Errorf("status = %+v, want %+v", got, want)
		}
		text, err := json.Marshal(block)
		if err != nil {
			t.Fatal(err)
		}
		wantNoFileText(t, h.root, string(text))
		return string(text)
	}
	before := status()
	_, end := wantPair(t, "browser_status")
	wantEndPolicy(t, end, want)

	log := h.stderr.String()
	for _, line := range []string{
		"user policy: left out 4 items, at lines 4, 5, 15, 17\n",
		"organization policy: the file is unsafe, so it gives no rule\n",
	} {
		if strings.Count(log, line) != 1 {
			t.Errorf("the log does not have %q once: %q", line, log)
		}
	}
	for _, bad := range slices.Concat(skippedTexts, []string{"blocked.example", "org.example"}) {
		if strings.Contains(log, bad) {
			t.Errorf("the log has the text %q of a file: %q", bad, log)
		}
	}

	// An edit after start: a new item, and a mode that would make the file unsafe.
	writeUserPolicy(t, "## Block\n- later.example\n", 0o666)
	if after := status(); after != before {
		t.Errorf("the result changed after an edit:\n%s\n%s", before, after)
	}
	h.wantNoHello(t, f)
}

// TestBrowserStatusPolicyStates: a file that is not ok gives no rule, no count,
// and empty lists.
func TestBrowserStatusPolicyStates(t *testing.T) {
	for _, tt := range []struct {
		name   string
		before func(t *testing.T, root string)
		want   policyStatus
	}{
		{"no file", func(*testing.T, string) {},
			policyStatus{User: policy.StatusNone, Organization: policy.StatusNone}},
		{"user file with mode 0664", func(t *testing.T, _ string) { writeUserPolicy(t, countSample, 0o664) },
			policyStatus{User: policy.StatusUnsafe, Organization: policy.StatusNone}},
		{"config folder with mode 0777", func(t *testing.T, root string) {
			writeUserPolicy(t, countSample, 0o600)
			if err := os.Chmod(filepath.Join(root, "config"), 0o777); err != nil {
				t.Fatal(err)
			}
		}, policyStatus{User: policy.StatusUnsafe, Organization: policy.StatusNone}},
		{"user file with 2,001 items", func(t *testing.T, _ string) {
			writeUserPolicy(t, "## Block\n"+strings.Repeat("- a.example\n", policy.MaxItems+1), 0o600)
		}, policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusNone}},
		{"organization file in the test root", func(t *testing.T, _ string) {
			writeFileIn(t, paths.OrgPolicyPath(), countSample, 0o644)
		}, policyStatus{User: policy.StatusNone, Organization: policy.StatusUnsafe}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{before: func(root string) { tt.before(t, root) }})
			f := h.dial(t)
			f.hello(t, proto.ProtocolVersion)
			if first := f.nextHello(t, "the first form"); string(first.Lists) != emptyLists {
				t.Errorf("lists = %s", first.Lists)
			}
			f.answerStatus(t, "b1")
			f.nextHello(t, "the repeat hello")
			f.extHello(t, "b1", proto.ProtocolVersion)
			f.answerStatus(t, "b1")
			h.waitStatus(t, f)
			block := callStatus(t, cs, f, "b1")
			if got := policyOf(t, block); got != tt.want {
				t.Errorf("status = %+v, want %+v", got, tt.want)
			}
			text, err := json.Marshal(block)
			if err != nil {
				t.Fatal(err)
			}
			wantNoFileText(t, h.root, string(text))
		})
	}
}

// TestBrowserLaunchResultHasPolicy: statusOf gives browser_launch the same eight
// values as browser_status.
func TestBrowserLaunchResultHasPolicy(t *testing.T) {
	h := startDaemon(t, withUserPolicy(t, countSample))
	f := h.connect(t, "b1")
	done := make(chan toolOutcome, 1)
	go func() { done <- h.statusOf(t.Context(), "b1", true) }()
	f.sendStatus(t, f.nextTool(t, "browser_status").ID, "b1")
	o := <-done
	var result map[string]any
	if err := json.Unmarshal(o.Result, &result); err != nil {
		t.Fatalf("result %s: %v", o.Result, err)
	}
	if result["user_policy"] != "ok" || result["user_policy_rules"] != 6.0 || result["user_policy_skipped"] != 4.0 ||
		result["organization_policy"] != "none" || result["user_policy_tools"] != 0.0 || result["started"] != true {
		t.Errorf("result = %v", result)
	}
}

// TestAuditStatusPolicyKeys reads the audit file. The end line of a
// browser_status call has the two status keys and the six counts, also for a
// call that returns no_browser, and each count is there when it is 0. The end
// line of a tab_list call has none of the eight.
func TestAuditStatusPolicyKeys(t *testing.T) {
	h, cs := startMCPDaemon(t, withUserPolicy(t, countSample))
	wantRefusal(t, mcpCall(t, cs, "browser_status", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
	_, end := wantPair(t, "browser_status")
	wantEnd(t, end, proto.CodeNoBrowser, nil)
	wantEndPolicy(t, end, policyStatus{User: policy.StatusOK, Organization: policy.StatusNone, UserRules: 6, UserSkipped: 4})
	wantKeys := slices.Sorted(slices.Values(slices.Concat(endKeys, policyKeys)))
	if got := slices.Sorted(maps.Keys(end)); !slices.Equal(got, wantKeys) {
		t.Errorf("end keys = %v, want %v", got, wantKeys)
	}

	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, "tab_list", "")
	f.answer(t, "tab_list")
	wantSuccess(t, mcpBlock(t, ch))
	lines := readAudit(t, auditPath(t))
	last := lines[len(lines)-1]
	if last["tool"] != "tab_list" || last["event"] != "end" {
		t.Fatalf("last line = %v", last)
	}
	if got := slices.Sorted(maps.Keys(last)); !slices.Equal(got, endKeys) {
		t.Errorf("tab_list end keys = %v, want %v", got, endKeys)
	}
}

// TestAuditStatusPolicyKeysOfRefusedCall: a browser_status call that ends before
// its handler has the eight keys on its end line too, for bad arguments and for
// the refusal of the loop breaker.
func TestAuditStatusPolicyKeysOfRefusedCall(t *testing.T) {
	_, cs := startMCPDaemon(t, withUserPolicy(t, countSample))
	want := policyStatus{User: policy.StatusOK, Organization: policy.StatusNone, UserRules: 6, UserSkipped: 4}
	lastEnd := func(code proto.ErrorCode) {
		t.Helper()
		lines := readAudit(t, auditPath(t))
		end := lines[len(lines)-1]
		if end["tool"] != "browser_status" || end["event"] != "end" {
			t.Fatalf("last line = %v", end)
		}
		wantEnd(t, end, code, nil)
		wantEndPolicy(t, end, want)
	}

	wantRefusal(t, mcpCall(t, cs, "browser_status", `{"x":1}`), proto.CodeBadArgs, proto.SourceBuiltin)
	lastEnd(proto.CodeBadArgs)
	for range loopLimit {
		wantRefusal(t, mcpCall(t, cs, "browser_status", ""), proto.CodeNoBrowser, proto.SourceBuiltin)
	}
	wantRefusal(t, mcpCall(t, cs, "browser_status", ""), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	lastEnd(proto.CodeRepeatedFailure)
}

// TestMCPToolBan is the hand-on of the ## Chain of issue 491. The only input is the
// text of policy.md in the config folder, with only the section "## Block tools".
// The tool list of a real session has no navigate, a call of it returns
// tool_blocked with the source user and no line reaches the fake host, and
// browser_status and its audit end line count the tool. The end line of the refused
// call has the code and no source key (AM46). A user file that is unsafe gives no
// ban.
func TestMCPToolBan(t *testing.T) {
	const text = "## Block tools\n- navigate\n"
	// listed returns the names of tools/list, sorted.
	listed := func(t *testing.T, cs *mcp.ClientSession) []string {
		t.Helper()
		list, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range list.Tools {
			names = append(names, tool.Name)
		}
		slices.Sort(names)
		return names
	}
	off := []string{"browser_launch", "screenshot", "record_gif", "network_read", "console_read", "eval_js"}

	t.Run("a safe user file", func(t *testing.T) {
		h, cs := startMCPDaemon(t, withUserPolicy(t, text))
		f := h.connect(t, "b1")
		if got, want := listed(t, cs), toolsWithout(append(off, "navigate")...); !slices.Equal(got, want) {
			t.Errorf("tools = %v, want %v", got, want)
		}
		block := mcpCall(t, cs, "navigate", `{"tab_id":12,"url":"http://127.0.0.1:8765/a"}`)
		wantRefusal(t, block, proto.CodeToolBlocked, proto.SourceUser)
		if block["message"] != "the tool navigate is blocked" || block["fix"] != "Ask the user. A policy blocks this tool." {
			t.Errorf("block = %v", block)
		}
		h.wantNoLines(t, f)
		_, end := wantLastPair(t, "navigate")
		wantEnd(t, end, proto.CodeToolBlocked, nil)
		if got := slices.Sorted(maps.Keys(end)); !slices.Equal(got, endKeys) {
			t.Errorf("end keys = %v, want %v", got, endKeys)
		}

		want := policyStatus{User: policy.StatusOK, Organization: policy.StatusNone, UserTools: 1}
		if got := policyOf(t, callStatus(t, cs, f, "b1")); got != want {
			t.Errorf("status = %+v, want %+v", got, want)
		}
		_, end = wantLastPair(t, "browser_status")
		wantEndPolicy(t, end, want)
	})
	t.Run("an unsafe user file", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{before: func(string) { writeUserPolicy(t, text, 0o664) }})
		f := h.connect(t, "b1")
		if got, want := listed(t, cs), toolsWithout(off...); !slices.Equal(got, want) {
			t.Errorf("tools = %v, want %v", got, want)
		}
		want := policyStatus{User: policy.StatusUnsafe, Organization: policy.StatusNone}
		if got := policyOf(t, callStatus(t, cs, f, "b1")); got != want {
			t.Errorf("status = %+v, want %+v", got, want)
		}
	})
}
