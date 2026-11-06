//go:build lbatest

package scratch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

func repoPath(t *testing.T, rel string) string {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, rel)
}

func TestExtensionIDMatchesProduct(t *testing.T) {
	got, err := manifestID(repoPath(t, "extension"))
	if err != nil {
		t.Fatal(err)
	}
	if got != install.ExtensionID {
		t.Errorf("ID = %q, want %q", got, install.ExtensionID)
	}
}

func TestExtensionIDBadKey(t *testing.T) {
	for _, key := range []string{"", "!!!", "aGVsbG8="} {
		if id, err := extensionID(key); err == nil {
			t.Errorf("extensionID(%q) = %q, want an error", key, id)
		}
	}
}

func TestManifestWithoutKey(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"name":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if id, err := manifestID(dir); err == nil {
		t.Errorf("manifestID = %q, want an error", id)
	}
}
