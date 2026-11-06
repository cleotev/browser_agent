//go:build lbatest

package pairing

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cleotev/browser_agent/internal/paths"
)

// Only these tests call Open, and each sets LBA_TEST_ROOT first, so no test writes
// the real state folder.

func TestOpenUsesStateDir(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LBA_TEST_ROOT", root)
	s, err := Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s.Upsert(t.Context(), recA); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	state := filepath.Join(root, "state")
	for _, name := range []string{"pairing.json", "pairing.lock"} {
		if _, err := os.Stat(filepath.Join(state, name)); err != nil {
			t.Errorf("stat: %v", err)
		}
	}
	wantMode(t, state, 0o700)
}

func TestOpenBadStateDir(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LBA_TEST_ROOT", root)
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Chmod(state, 0o755); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	_, err := Open()
	wantError(t, err, paths.ErrBadDir, state)
}
