package daemon

import (
	"context"
	"io"
	"testing"
)

// bareDaemon returns a daemon with no socket and no waits, which is enough for
// the code before the first host. cfg gets an identity if it has none.
func bareDaemon(t *testing.T, cfg Config) *Daemon {
	t.Helper()
	if cfg.Identity == nil {
		cfg.Identity = testIdentity("")
	}
	if cfg.Stderr == nil {
		cfg.Stderr = io.Discard
	}
	d := newDaemon(context.Background(), cfg, timings{})
	t.Cleanup(d.cancel)
	return d
}
