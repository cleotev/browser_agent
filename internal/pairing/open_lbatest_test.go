//go:build lbatest

package pairing

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	if err := s.Upsert(recA); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	state := filepath.Join(root, "state")
	for _, name := range []string{"pairing.json", "pairing.lock"} {
		if _, err := os.Stat(filepath.Join(state, name)); err != nil {
			t.Errorf("stat: %v", err)
		}
	}
	fi, err := os.Stat(state)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := fi.Mode().Perm(); got != 0o700 {
		t.Errorf("state folder mode %04o, want 0700", got)
	}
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
	if !errors.Is(err, paths.ErrBadDir) {
		t.Fatalf("got %v, want ErrBadDir", err)
	}
	if !strings.Contains(err.Error(), state) {
		t.Errorf("error %q does not name %s", err, state)
	}
}
