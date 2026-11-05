package daemon

import (
	"context"
	"encoding/json"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// recordKey is the context key of a callRecord.
type recordKey struct{}

// callRecord holds the facts of one tools/call for the audit log of #13. The
// middleware makes it, and respond fills the end of it.
type callRecord struct {
	ID, Tool, Client, ClientPath, Method, URL string

	Args    json.RawMessage
	Start   time.Time
	CDP     []string // nil means null: the call ended in the daemon.
	Code    proto.ErrorCode
	NoCount bool // A handler sets it for a call that the loop breaker must skip.
}

// callFrom returns the record on ctx. With no record it returns a throwaway one,
// so a caller never checks for nil.
func callFrom(ctx context.Context) *callRecord {
	if rec, ok := ctx.Value(recordKey{}).(*callRecord); ok {
		return rec
	}
	return &callRecord{}
}
