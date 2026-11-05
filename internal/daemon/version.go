package daemon

import (
	"fmt"

	"github.com/cleotev/browser_agent/internal/proto"
)

// versionError returns the mismatch refusal for side at version got, or nil if got
// is this build's version.
func versionError(side string, got int) *proto.Error {
	if got == proto.ProtocolVersion {
		return nil
	}
	message := fmt.Sprintf("protocol mismatch: the %s has version %d, the daemon has version %d",
		side, got, proto.ProtocolVersion)
	return new(proto.MustError(proto.CodeProtocolMismatch, message,
		"Ask the user to rebuild the older side, then restart it.", proto.SourceBuiltin))
}

// markMismatch makes every call refuse with e while l is open. The first mark
// stays. The link stays open, so a rebuild of the other side is the only way out.
func (d *Daemon) markMismatch(l *link, e proto.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if l.mismatch != nil {
		return
	}
	l.mismatch = &e
	d.broadcastLocked()
}
