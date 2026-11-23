package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

// permissionsLoopback is the only value of the permissions key in M2.1 (spec 17.3, Guard, item 4).
const permissionsLoopback = "loopback only (M2.1)"

// groupItem is the agent tabs of a client in one window.
type groupItem struct {
	ID     *uint  `json:"id"` // A pointer, because 0 must differ from no id.
	TabIDs []uint `json:"tab_ids"`
}

// statusFields is the result key of browser_status and browser_launch. Its fixed
// shape keeps the result far under the nesting limit of proto.EncodeValue.
type statusFields struct {
	Paired           bool        `json:"paired"`
	ProtocolVersion  int         `json:"protocol_version"`
	ExtensionVersion string      `json:"extension_version"`
	Group            []groupItem `json:"group"`
	Permissions      string      `json:"permissions"`

	// The six policy values, each always sent (spec 17.4, Policy files, item 8).
	UserPolicy                policy.Status `json:"user_policy"`
	OrganizationPolicy        policy.Status `json:"organization_policy"`
	UserPolicyRules           int           `json:"user_policy_rules"`
	UserPolicySkipped         int           `json:"user_policy_skipped"`
	OrganizationPolicyRules   int           `json:"organization_policy_rules"`
	OrganizationPolicySkipped int           `json:"organization_policy_skipped"`

	Started *bool `json:"started,omitempty"`
	Stopped *bool `json:"stopped,omitempty"`
}

// statusReply is the inner browser_status result. group is apart from statusResult,
// so a bad group cannot change the table.
type statusReply struct {
	statusResult
	Group   []groupItem `json:"group"`
	Stopped *bool       `json:"stopped"` // Set while the user has stopped the agent (spec 17.3, Stop, item 3).
}

// toolStatus is the name of the browser_status tool.
const toolStatus = "browser_status"

func init() { toolOverrides[toolStatus] = (*Daemon).browserStatus }

// browserStatus puts the policy values of its result on the call record, so the
// audit end line and the result have the same values. newRecord put values there
// at the start of the call, for a call that ends before this handler. No other
// tool sets them.
func (d *Daemon) browserStatus(ctx context.Context, args checkedArgs, _ *mcp.CallToolRequest) toolOutcome {
	p := d.policyNow().status
	callFrom(ctx).Policy = &p
	return statusOutcome(d.Call(ctx, toolStatus, args.Raw), nil, p)
}

// statusOutcome composes a browser_status reply. A nil started leaves that key out,
// and so does a reply with no stopped. p is the policy values of the daemon.
// The outer answer can be newer than the table, because a failed inner status
// leaves the table empty, so its header fields win. A reply that failed or that
// compose would refuse passes as it is.
func statusOutcome(reply Reply, started *bool, p policyStatus) toolOutcome {
	env := reply.Envelope
	if env.OK == nil || !*env.OK || reply.Browser == nil {
		return toolOutcome{Reply: reply}
	}
	var s statusReply
	if json.Unmarshal(env.Result, &s) != nil || !goodGroup(s.Group) {
		bad := refused(env.ID, badResponse())
		// The browser answered, so the list and the browser are known.
		bad.Envelope.CDP, bad.Browser = env.CDP, reply.Browser
		return toolOutcome{Reply: bad}
	}
	b := reply.Browser
	b.Name = cmp.Or(s.Name, b.Name)
	b.OS = cmp.Or(s.OS, b.OS)
	b.ChromeVersion = cmp.Or(s.ChromeVersion, b.ChromeVersion)
	result, _ := proto.EncodeValue(statusFields{ // These values always encode.
		Paired:           b.Paired,
		ProtocolVersion:  proto.ProtocolVersion,
		ExtensionVersion: cmp.Or(s.ExtensionVersion, b.ExtensionVersion),
		Group:            s.Group,
		Permissions:      permissionsLoopback,

		UserPolicy:                p.User,
		OrganizationPolicy:        p.Organization,
		UserPolicyRules:           p.UserRules,
		UserPolicySkipped:         p.UserSkipped,
		OrganizationPolicyRules:   p.OrganizationRules,
		OrganizationPolicySkipped: p.OrganizationSkipped,

		Started: started,
		Stopped: s.Stopped,
	})
	return toolOutcome{Reply: reply, Result: result}
}

// goodGroup reports whether group can go in a block. nil means the key was absent
// or null. The schema also refuses a negative id, but uint already fails to decode.
func goodGroup(group []groupItem) bool {
	return group != nil && !slices.ContainsFunc(group, func(item groupItem) bool {
		return item.ID == nil || item.TabIDs == nil
	})
}
