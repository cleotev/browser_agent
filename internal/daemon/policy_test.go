package daemon

import (
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

// emptyLists is the lists object of a daemon with no rule: all six keys, each [].
const emptyLists = `{"block":[],"names":[],"autocomplete":[],"paths":[],"block_categories":[],"category_sites":[]}`

// countSample is the count sample of issue 248: 6 good items, 3 items that do not
// fit their section, and 1 item under an unknown section. skippedTexts holds a
// text of each item that is left out.
const countSample = `# LBA policy
## Block
- blocked.example
- *.example.com
- a b.example
- localhost:8080
## Ask names
- confirm booking
## Ask autocomplete
- cc-exp
## Ask paths
- subscribe
## Block categories
- financial
- news
## Blocked
- other.example
`

var skippedTexts = []string{"*.example.com", "a b.example", "news", "other.example"}

// limitText returns the text of a file at both limits: 2,000 items of 100 bytes,
// each this byte, under this section.
func limitText(section, char string) string {
	return "## " + section + "\n" + strings.Repeat("- "+strings.Repeat(char, policy.MaxItemBytes)+"\n", policy.MaxItems)
}

// limitFile returns the file of limitText.
func limitFile(t *testing.T, section, char string, source proto.ErrorSource) policy.File {
	t.Helper()
	f := policy.Parse([]byte(limitText(section, char)), source, nil)
	if f.Status != policy.StatusOK || f.Rules != policy.MaxItems {
		t.Fatalf("status %s, rules %d", f.Status, f.Rules)
	}
	return f
}

// TestNewDaemonHasEmptyLists: a daemon that read no file sends all six keys.
func TestNewDaemonHasEmptyLists(t *testing.T) {
	d := bareDaemon(t, Config{})
	p := d.policyNow()
	if string(p.lists) != emptyLists || p.status != noPolicy {
		t.Errorf("lists = %s, status = %+v", p.lists, p.status)
	}
	if e := helloEnvelope(helloFields{name: "c", lists: p.lists}); string(e.Lists) != emptyLists {
		t.Errorf("hello lists = %s", e.Lists)
	}
}

// TestHelloAtLimitsSeals: two files at the limits seal a hello under 1 MiB, with
// a paired browser and a long client path. The first case is 100 ASCII letters in
// the longest item form. The second is the longest text on the wire: JSON writes a
// quote as 2 bytes, and the reader leaves out what would take more.
func TestHelloAtLimitsSeals(t *testing.T) {
	for _, tt := range []struct{ name, section, char string }{
		{"letters", "Category financial", "a"},
		{"quotes", "Ask names", `"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := bareDaemon(t, Config{})
			p := newPolicyState(limitFile(t, tt.section, tt.char, proto.SourceUser),
				limitFile(t, tt.section, tt.char, proto.SourceOrganization))
			m, err := d.seal(helloEnvelope(helloFields{
				name: strings.Repeat("n", 200), path: strings.Repeat("/p", 512),
				known: true, label: strings.Repeat("l", 200), dir: "Profile 1", paired: true,
				profiles: []proto.Profile{{Directory: "Default", Name: "Home"}},
				lists:    p.lists,
			}))
			if err != nil {
				t.Fatalf("seal: %v", err)
			}
			if len(m.raw) >= proto.MaxNativeWrite || len(m.raw) < 2*policy.MaxItems*policy.MaxItemBytes {
				t.Errorf("the hello has %d bytes", len(m.raw))
			}
			if p.status.UserRules != policy.MaxItems || p.status.OrganizationRules != policy.MaxItems {
				t.Errorf("status = %+v", p.status)
			}
		})
	}
}

// orgBlockLists is the lists object with one organization item, org.example.
const orgBlockLists = `{"block":[{"host":"org.example","source":"organization"}],"names":[],"autocomplete":[],"paths":[],"block_categories":[],"category_sites":[]}`

// wantDrop calls dropLists with tried and fails unless it gives these lists, this
// file, and this status.
func wantDrop(t *testing.T, d *Daemon, tried, lists, dropped string, status policyStatus) {
	t.Helper()
	got, file := d.dropLists([]byte(tried))
	if string(got) != lists || file != dropped {
		t.Errorf("dropLists = %s, %q, want %s, %q", got, file, lists, dropped)
	}
	if p := d.policyNow(); string(p.lists) != lists || p.status != status {
		t.Errorf("state: lists = %s, status = %+v, want %s, %+v", p.lists, p.status, lists, status)
	}
}

// TestDropLists: the user items go first and the organization items stay. Only
// lists with no user item drop the organization items. The file whose items go
// gets too_large with no count, and the other file keeps its values. A stale
// tried, from a link that another link dropped items for, drops nothing.
func TestDropLists(t *testing.T) {
	d := bareDaemon(t, Config{})
	wantDrop(t, d, emptyLists, emptyLists, "", noPolicy)

	user := policy.Parse([]byte(countSample), proto.SourceUser, nil)
	org := policy.Parse([]byte("## Block\n- org.example\n## Blocked\n- a.example\n"), proto.SourceOrganization, nil)
	d.policy = newPolicyState(user, org)
	full := string(d.policyNow().lists)
	if got := d.policyNow().status; got != (policyStatus{User: policy.StatusOK, Organization: policy.StatusOK,
		UserRules: 6, UserSkipped: 4, OrganizationRules: 1, OrganizationSkipped: 1}) {
		t.Fatalf("status = %+v", got)
	}
	userGone := policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusOK, OrganizationRules: 1, OrganizationSkipped: 1}
	wantDrop(t, d, full, orgBlockLists, "user", userGone)
	wantDrop(t, d, full, orgBlockLists, "", userGone)
	bothGone := policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusTooLarge}
	wantDrop(t, d, orgBlockLists, emptyLists, "organization", bothGone)
	wantDrop(t, d, orgBlockLists, emptyLists, "", bothGone)
	wantDrop(t, d, emptyLists, emptyLists, "", bothGone)

	// A user file with no rule keeps its values, and the organization items go at
	// the first drop.
	d.policy = newPolicyState(policy.Parse([]byte("## Blocked\n- a.example\n"), proto.SourceUser, nil), org)
	wantDrop(t, d, orgBlockLists, emptyLists, "organization",
		policyStatus{User: policy.StatusOK, Organization: policy.StatusTooLarge, UserSkipped: 1})

	// A drop of the user lists keeps the tool bans and the tool count of the user file
	// (AM10).
	d.policy = newPolicyState(policy.Parse([]byte(countSample+"## Block tools\n- navigate\n"), proto.SourceUser, bannable()), org)
	full = string(d.policyNow().lists)
	wantDrop(t, d, full, orgBlockLists, "user", policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusOK,
		OrganizationRules: 1, OrganizationSkipped: 1, UserTools: 1})
	h := d.recordCall(d.breakLoop((&spy{f: failing}).next))
	if block := callTool(t, h, t.Context(), "navigate", ""); block["code"] != "tool_blocked" || block["source"] != "user" {
		t.Errorf("after the drop: %v", block)
	}
}

// TestRecordEndPolicy: the end line of a record with policy values has all eight,
// each count also when it is 0, and a record with none has none.
func TestRecordEndPolicy(t *testing.T) {
	rec := &callRecord{Policy: &policyStatus{User: policy.StatusOK, Organization: policy.StatusNone, UserRules: 6, UserSkipped: 1}}
	want := policyStatus{User: policy.StatusOK, Organization: policy.StatusNone, UserRules: 6, UserSkipped: 1}
	if e := rec.end(nil); e.Summary == nil || *e.Summary != want {
		t.Errorf("summary = %+v, want %+v", e.Summary, want)
	}
	if e := (&callRecord{}).end(nil); e.Summary != nil {
		t.Errorf("a record with no policy value gave %+v", e.Summary)
	}
}
