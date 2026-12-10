package daemon

import (
	"cmp"
	"fmt"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

// The four fixes of protocol_mismatch, by the older side (spec 17.6, Error codes).
const (
	fixExtensionOlder           = "Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome."
	fixDaemonOlderThanExtension = "Ask the user to run the LBA install command again, then to start the MCP client again."
	fixHostOlder                = "Ask the user to quit Chrome and to start it again."
	fixDaemonOlderThanHost      = "Ask the user to start the MCP client again."
)

// versionError returns the mismatch refusal for side at protocol got and release
// version release, or nil if got is the protocol of this build (spec 17.6,
// protocol_mismatch). An empty release shows as "unknown" (rule E9).
func versionError(side string, got int, release string) *proto.Error {
	if got == proto.ProtocolVersion {
		return nil
	}
	message := fmt.Sprintf("version mismatch: the %s %s (protocol %d), the daemon %s (protocol %d)",
		side, cmp.Or(release, "unknown"), got, version.Release, proto.ProtocolVersion)
	return new(proto.MustError(proto.CodeProtocolMismatch, message, skewFix(side, got), proto.SourceBuiltin))
}

// skewFix returns the fix that names the older of side at protocol got and the
// daemon. side is "host" or "extension": the callers pass no other.
func skewFix(side string, got int) string {
	older := got < proto.ProtocolVersion
	switch {
	case side == proto.FromExtension && older:
		return fixExtensionOlder
	case side == proto.FromExtension:
		return fixDaemonOlderThanExtension
	case side == proto.FromHost && older:
		return fixHostOlder
	default:
		return fixDaemonOlderThanHost
	}
}

// markMismatch makes every call refuse with e while l is open. The first mark
// stays. The link stays open, so an update of the older side is the only way out.
func (d *Daemon) markMismatch(l *link, e proto.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if l.mismatch != nil {
		return
	}
	l.mismatch = &e
	d.broadcastLocked()
}
