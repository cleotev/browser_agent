package daemon

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

const statusInner = `{"browser_id":"secret-id","name":"Google Chrome","os":"macOS",` +
	`"chrome_version":"156.0.8078.80","extension_version":"0.1.0","group":[{"id":7,"tab_ids":[12]}]}`

// noPolicy is the policy values of a daemon with no policy file, and somePolicy is
// the sample of issue 248.
var (
	noPolicy   = policyStatus{User: policy.StatusNone, Organization: policy.StatusNone}
	somePolicy = policyStatus{User: policy.StatusOK, Organization: policy.StatusUnsafe, UserRules: 6, UserSkipped: 1}
)

// policyKeys is the eight policy keys of a browser_status result.
var policyKeys = []string{"user_policy", "organization_policy", "user_policy_rules", "user_policy_skipped",
	"organization_policy_rules", "organization_policy_skipped", "user_policy_tools", "organization_policy_tools"}

// statusBlock returns the checked block of a browser_status reply with inner on b.
func statusBlock(t *testing.T, inner string, b *Browser, started *bool) map[string]any {
	t.Helper()
	o := okOutcome(t, inner)
	o.Reply.Browser = b
	block, sum := compose(statusOutcome(o.Reply, started, noPolicy), nil, composeArgs{Host: "h"})
	if sum.Code != "" {
		t.Fatalf("failure: %s", block)
	}
	return checkBlock(t, block)
}

func TestStatusOutcomeFields(t *testing.T) {
	unpaired := someBrowser()
	unpaired.Label, unpaired.ProfileDirectory, unpaired.Paired = "", "", false
	for _, tt := range []struct {
		name  string
		inner string
		b     *Browser
		group []any
	}{
		{"paired", statusInner, someBrowser(), []any{
			map[string]any{"id": 7.0, "tab_ids": []any{12.0}},
		}},
		{"unpaired", strings.Replace(statusInner, `[{"id":7,"tab_ids":[12]}]`, `[]`, 1), unpaired, []any{}},
		{"two windows", strings.Replace(statusInner, `[{"id":7,"tab_ids":[12]}]`,
			`[{"id":7,"tab_ids":[12,13]},{"id":8,"tab_ids":[]}]`, 1), someBrowser(), []any{
			map[string]any{"id": 7.0, "tab_ids": []any{12.0, 13.0}},
			map[string]any{"id": 8.0, "tab_ids": []any{}},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := map[string]any{
				"paired":            tt.b.Paired,
				"protocol_version":  float64(proto.ProtocolVersion),
				"extension_version": "0.1.0",
				"lba_version":       version.Release,
				"host_version":      nil,
				"group":             tt.group,
				"permissions":       permissionsSite,

				"user_policy":                 "none",
				"organization_policy":         "none",
				"user_policy_rules":           0.0,
				"user_policy_skipped":         0.0,
				"organization_policy_rules":   0.0,
				"organization_policy_skipped": 0.0,
				"user_policy_tools":           0.0,
				"organization_policy_tools":   0.0,
			}
			if got := statusBlock(t, tt.inner, tt.b, nil)["result"]; !reflect.DeepEqual(got, want) {
				t.Errorf("result = %v, want %v", got, want)
			}
		})
	}
}

// TestStatusOutcomePolicy is spec 17.4 (Policy files, item 8): the eight policy
// values reach the result, for each status value, and the block
// passes the schema (checkBlock). A count is in the result also when it is 0.
func TestStatusOutcomePolicy(t *testing.T) {
	for _, p := range []policyStatus{
		noPolicy,
		somePolicy,
		{User: policy.StatusTooLarge, Organization: policy.StatusOK, OrganizationRules: 2000, OrganizationSkipped: 3},
		{User: policy.StatusUnsafe, Organization: policy.StatusTooLarge},
		{User: policy.StatusTooLarge, Organization: policy.StatusOK, UserTools: 1, OrganizationTools: 2},
	} {
		o := okOutcome(t, statusInner)
		o.Reply.Browser = someBrowser()
		block, sum := compose(statusOutcome(o.Reply, new(true), p), nil, composeArgs{Host: "h"})
		if sum.Code != "" {
			t.Fatalf("failure: %s", block)
		}
		result := checkBlock(t, block)["result"].(map[string]any)
		want := map[string]any{
			"user_policy": string(p.User), "organization_policy": string(p.Organization),
			"user_policy_rules": float64(p.UserRules), "user_policy_skipped": float64(p.UserSkipped),
			"organization_policy_rules":   float64(p.OrganizationRules),
			"organization_policy_skipped": float64(p.OrganizationSkipped),
			"user_policy_tools":           float64(p.UserTools),
			"organization_policy_tools":   float64(p.OrganizationTools),
		}
		for _, key := range policyKeys {
			if got, ok := result[key]; !ok || got != want[key] {
				t.Errorf("%s = %v (present %v), want %v", key, got, ok, want[key])
			}
		}
	}
}

func TestStatusOutcomeNoBrowserID(t *testing.T) {
	block, err := json.Marshal(statusBlock(t, statusInner, someBrowser(), nil))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(block), "browser_id") || strings.Contains(string(block), "secret-id") {
		t.Errorf("block = %s", block)
	}
}

func TestStatusOutcomeStartedOptional(t *testing.T) {
	result := func(started *bool) map[string]any {
		return statusBlock(t, statusInner, someBrowser(), started)["result"].(map[string]any)
	}
	if got, ok := result(nil)["started"]; ok {
		t.Errorf("started = %v, want no key", got)
	}
	for _, want := range []bool{true, false} {
		if got, ok := result(&want)["started"]; !ok || got != want {
			t.Errorf("started = %v, want %v", got, want)
		}
	}
}

func TestStatusOutcomeErrorPassesThrough(t *testing.T) {
	e := proto.MustError(proto.CodePolicyRestricted, "restricted", "Ask the user.", proto.SourceOrganization)
	for _, tt := range []struct {
		name  string
		reply Reply
	}{
		{"with a browser", Reply{Envelope: proto.NewResponseError("r1", e), Browser: someBrowser()}},
		{"with no browser", refused("r1", e)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			o := statusOutcome(tt.reply, nil, somePolicy)
			if o.Result != nil {
				t.Errorf("result = %s, want none", o.Result)
			}
			block, sum := compose(o, nil, composeArgs{Host: "h"})
			v := wantFailure(t, block, sum, e.Code)
			if v["message"] != e.Message || v["fix"] != e.Fix || v["source"] != string(e.Source) {
				t.Errorf("block = %s", block)
			}
			if _, has := v["browser"]; has != (tt.reply.Browser != nil) {
				t.Errorf("browser key %v: %s", has, block)
			}
		})
	}
}

func TestStatusOutcomeBadGroup(t *testing.T) {
	for _, tt := range []struct{ name, inner string }{
		{"no result", ``},
		{"result null", `null`},
		{"group absent", `{"name":"n"}`},
		{"group null", `{"group":null}`},
		{"group not a list", `{"group":{}}`},
		{"group of null", `{"group":[null]}`},
		{"no tab_ids", `{"group":[{"id":7}]}`},
		{"no id", `{"group":[{"tab_ids":[12]}]}`},
		{"id null", `{"group":[{"id":null,"tab_ids":[12]}]}`},
		{"negative id", `{"group":[{"id":-1,"tab_ids":[12]}]}`},
		{"negative tab", `{"group":[{"id":7,"tab_ids":[-1]}]}`},
		{"name not text", `{"name":1,"group":[]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			o := toolOutcome{Reply: Reply{Browser: someBrowser()}}
			o.Reply.Envelope = proto.Envelope{ID: "r1", OK: new(true), Result: json.RawMessage(tt.inner)}
			block, sum := compose(statusOutcome(o.Reply, nil, noPolicy), nil, composeArgs{Host: "h"})
			if _, has := wantFailure(t, block, sum, proto.CodeCDPError)["browser"]; !has {
				t.Errorf("the browser answered, so the block names it: %s", block)
			}
		})
	}
}

// TestStatusOutcomeNoBrowser is a success that names no browser, which compose
// refuses. It shows that statusOutcome leaves that to compose and does not panic.
func TestStatusOutcomeNoBrowser(t *testing.T) {
	reply := okOutcome(t, statusInner).Reply
	reply.Browser = nil
	block, sum := compose(statusOutcome(reply, nil, noPolicy), nil, composeArgs{Host: "h"})
	wantFailure(t, block, sum, proto.CodeCDPError)
}

func TestStatusOutcomeOverlaysHeader(t *testing.T) {
	block := statusBlock(t, statusInner, &Browser{}, nil)
	got := block["browser"].(map[string]any)
	wantFixtureBrowser(t, got)
}

func TestStatusOutcomeKeepsTableWhenOuterEmpty(t *testing.T) {
	b := someBrowser()
	b.ExtensionVersion = "0.2.0"
	block := statusBlock(t, `{"group":[]}`, b, nil)
	got := block["browser"].(map[string]any)
	wantFixtureBrowser(t, got)
	if v := block["result"].(map[string]any)["extension_version"]; v != "0.2.0" {
		t.Errorf("extension_version = %v", v)
	}
}

// wantFixtureBrowser fails unless got has the identity of the status fixture.
func wantFixtureBrowser(t *testing.T, got map[string]any) {
	t.Helper()
	if got["name"] != "Google Chrome" || got["os"] != "macOS" || got["chrome_version"] != "156.0.8078.80" {
		t.Errorf("browser = %v", got)
	}
}

// pinRelease sets version.Release for the run of t, for a test whose literals hold
// release. The stamp of a new release writes another default into version.Release,
// and such a test must not fail for it. No test of this package runs in parallel.
func pinRelease(t *testing.T, release string) {
	stamped := version.Release
	t.Cleanup(func() { version.Release = stamped })
	version.Release = release
}

// TestStatusStopped is spec 17.3 (Stop, item 3): an inner stopped reaches
// result.stopped, and the block passes the schema. With no key, the result has no
// stopped. The host version of the link reaches result.host_version (spec 17.6, S4).
func TestStatusStopped(t *testing.T) {
	pinRelease(t, "0.5.0") // The release of the fixture.
	stopped := strings.Replace(statusInner, `"group":`, `"stopped":true,"group":`, 1)
	b := someBrowser()
	b.HostVersion = "0.5.0"
	block := statusBlock(t, stopped, b, nil)
	wantMCPFixture(t, block, "success_browser_status_stopped")
	if result := block["result"].(map[string]any); result["stopped"] != true {
		t.Errorf("result = %v", result)
	}
	if result := statusBlock(t, statusInner, someBrowser(), nil)["result"].(map[string]any); result["stopped"] != nil {
		t.Errorf("no key gave %v", result)
	}
	resumed := strings.Replace(statusInner, `"group":`, `"stopped":false,"group":`, 1)
	if result := statusBlock(t, resumed, someBrowser(), nil)["result"].(map[string]any); result["stopped"] != false {
		t.Errorf("false gave %v", result)
	}
}
