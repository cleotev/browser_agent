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

// limitFile returns a file at both limits: 2,000 items of 100 bytes, each this
// byte, under this section.
func limitFile(t *testing.T, section, char string, source proto.ErrorSource) policy.File {
	t.Helper()
	text := "## " + section + "\n" + strings.Repeat("- "+strings.Repeat(char, policy.MaxItemBytes)+"\n", policy.MaxItems)
	f := policy.Parse([]byte(text), source)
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

// TestDropLists: each file that had rules gets too_large with no count, a file
// with no rule keeps its values, and the lists are empty after it.
func TestDropLists(t *testing.T) {
	d := bareDaemon(t, Config{})
	if d.dropLists() {
		t.Error("a daemon with no rule dropped its lists")
	}
	user := policy.Parse([]byte(countSample), proto.SourceUser)
	org := policy.Parse([]byte("## Blocked\n- a.example\n- b.example\n"), proto.SourceOrganization)
	d.policy = newPolicyState(user, org)
	if got := d.policyNow().status; got != (policyStatus{User: policy.StatusOK, Organization: policy.StatusOK,
		UserRules: 6, UserSkipped: 4, OrganizationSkipped: 2}) {
		t.Fatalf("status = %+v", got)
	}
	if !d.dropLists() {
		t.Fatal("dropLists = false")
	}
	p := d.policyNow()
	if p.status != (policyStatus{User: policy.StatusTooLarge, Organization: policy.StatusOK, OrganizationSkipped: 2}) {
		t.Errorf("status = %+v", p.status)
	}
	if string(p.lists) != emptyLists {
		t.Errorf("lists = %s", p.lists)
	}
	if d.dropLists() {
		t.Error("the second dropLists = true")
	}
}

// TestRecordEndPolicy: the end line of a record with policy values has all six,
// each count also when it is 0, and a record with none has none.
func TestRecordEndPolicy(t *testing.T) {
	rec := &callRecord{Policy: &policyStatus{User: policy.StatusOK, Organization: policy.StatusNone, UserRules: 6, UserSkipped: 1}}
	e := rec.end(nil)
	if e.UserPolicy != "ok" || e.OrganizationPolicy != "none" {
		t.Errorf("status = %q, %q", e.UserPolicy, e.OrganizationPolicy)
	}
	for name, tt := range map[string]struct {
		got  *int
		want int
	}{
		"user_policy_rules":           {e.UserPolicyRules, 6},
		"user_policy_skipped":         {e.UserPolicySkipped, 1},
		"organization_policy_rules":   {e.OrganizationPolicyRules, 0},
		"organization_policy_skipped": {e.OrganizationPolicySkipped, 0},
	} {
		if tt.got == nil || *tt.got != tt.want {
			t.Errorf("%s = %v, want %d", name, tt.got, tt.want)
		}
	}
	e = (&callRecord{}).end(nil)
	if e.UserPolicy != "" || e.OrganizationPolicy != "" || e.UserPolicyRules != nil || e.UserPolicySkipped != nil ||
		e.OrganizationPolicyRules != nil || e.OrganizationPolicySkipped != nil {
		t.Errorf("a record with no policy value gave %+v", e)
	}
}
