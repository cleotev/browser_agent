//go:build lbatest

package launch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// These are the only tests that call ReadProfiles. Each sets LBA_TEST_ROOT first,
// so no test reads the real file.

// testRoot moves the paths under a temporary folder.
func testRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("LBA_TEST_ROOT", root)
	t.Setenv("LBA_TEST_CHROME_HOME", "") // This value wins over the root.
	return root
}

func TestReadProfilesUsesTestRoot(t *testing.T) {
	root := testRoot(t)
	path := filepath.Join(root, "chrome", "Local State")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(twoProfiles), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := ReadProfiles()
	if err != nil {
		t.Fatalf("ReadProfiles: %v", err)
	}
	if got, ok := p.LastUsed(); got != "Profile 1" || !ok {
		t.Errorf("last used %q, %v", got, ok)
	}
}

func TestReadProfilesMissingFile(t *testing.T) {
	testRoot(t)
	if _, err := ReadProfiles(); !errors.Is(err, ErrLocalState) {
		t.Fatalf("got %v, want ErrLocalState", err)
	}
}
