package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

// permissionsSite is the only value of the permissions key: the site permission
// check of the extension decides each page call (D76; spec 17.4 and 17.6, S4).
const permissionsSite = "site permissions"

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
	LBAVersion       string      `json:"lba_version"`
	HostVersion      *string     `json:"host_version"` // The lba_version of the host hello of the link, null with none (spec 17.6, S4; #485).
	Group            []groupItem `json:"group"`
	Permissions      string      `json:"permissions"`

	// The eight policy values, each always sent (spec 17.4, Policy files, item 8, and
	// spec 17.6, S15).
	policy.Summary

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

// browserStatus gives the policy values that newRecord put on the call record, so
// the result and the audit end line of one call cannot differ. A call with no
// record, as in a test of the handler alone, reads them from the daemon.
func (d *Daemon) browserStatus(ctx context.Context, args checkedArgs, _ *mcp.CallToolRequest) toolOutcome {
	p := callFrom(ctx).Policy
	if p == nil {
		p = new(d.policyNow().status)
	}
	return statusOutcome(d.Call(ctx, toolStatus, args.Raw), nil, *p)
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
	var host *string // null for a link whose host sent no lba_version (E9).
	if b.HostVersion != "" {
		host = new(b.HostVersion)
	}
	result, _ := proto.EncodeValue(statusFields{ // These values always encode.
		Paired:           b.Paired,
		ProtocolVersion:  proto.ProtocolVersion,
		ExtensionVersion: cmp.Or(s.ExtensionVersion, b.ExtensionVersion),
		LBAVersion:       version.Release,
		HostVersion:      host,
		Group:            s.Group,
		Permissions:      permissionsSite,

		Summary: p,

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
