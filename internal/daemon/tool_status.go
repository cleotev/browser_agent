package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/proto"
)

// permissionsNone is the only value of the permissions key in M1.
const permissionsNone = "none (M1)"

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
	Started          *bool       `json:"started,omitempty"`
}

// statusReply is the inner browser_status result. group is apart from statusResult,
// so a bad group cannot change the table.
type statusReply struct {
	statusResult
	Group []groupItem `json:"group"`
}

func init() { toolOverrides["browser_status"] = (*Daemon).browserStatus }

func (d *Daemon) browserStatus(ctx context.Context, args checkedArgs, _ *mcp.CallToolRequest) toolOutcome {
	return statusOutcome(d.Call(ctx, "browser_status", args.Raw), nil)
}

// statusOutcome composes a browser_status reply. A nil started leaves that key out.
// The outer answer can be newer than the table, because a failed inner status
// leaves the table empty, so its header fields win, also in the refusal of a bad
// answer. A reply that failed or that compose would refuse passes as it is.
func statusOutcome(reply Reply, started *bool) toolOutcome {
	env := reply.Envelope
	if env.OK == nil || !*env.OK || reply.Browser == nil {
		return toolOutcome{Reply: reply}
	}
	var s statusReply
	bad := json.Unmarshal(env.Result, &s) != nil || !goodGroup(s.Group)
	b := reply.Browser
	b.Name = cmp.Or(s.Name, b.Name)
	b.OS = cmp.Or(s.OS, b.OS)
	b.ChromeVersion = cmp.Or(s.ChromeVersion, b.ChromeVersion)
	if bad {
		r := refused(env.ID, badResponse())
		// The browser answered, so the list and the browser are known.
		r.Envelope.CDP, r.Browser = env.CDP, b
		return toolOutcome{Reply: r}
	}
	result, _ := proto.EncodeValue(statusFields{ // These values always encode.
		Paired:           b.Paired,
		ProtocolVersion:  proto.ProtocolVersion,
		ExtensionVersion: cmp.Or(s.ExtensionVersion, b.ExtensionVersion),
		Group:            s.Group,
		Permissions:      permissionsNone,
		Started:          started,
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
