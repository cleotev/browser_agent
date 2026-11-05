//go:build lbatest

package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTestRootConfigFile shows the file that the gate harness writes.
func TestTestRootConfigFile(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, filepath.Join(root, "config"), `profile = "from-root"`)
	writeConfig(t, setHome(t), `profile = "from-home"`)
	t.Setenv("LBA_TEST_ROOT", root)

	s, stderr, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
	if s.Profile != "from-root" {
		t.Fatalf("Profile = %q, want from-root", s.Profile)
	}
}
