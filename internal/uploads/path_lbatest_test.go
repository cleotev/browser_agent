//go:build lbatest

package uploads

import (
	"path/filepath"
	"testing"

	"github.com/cleotev/browser_agent/internal/paths"
)

// TestCheckBlocksTheTestRoot: a test build moves the config, state, and Chrome data
// folders, and each moved folder is refused, so a daemon test meets the same rule as a
// release build.
func TestCheckBlocksTheTestRoot(t *testing.T) {
	t.Cleanup(SetHomeForTest(t.TempDir()))
	t.Setenv("LBA_HOME", "")
	root, chromeHome := t.TempDir(), t.TempDir()
	t.Setenv("LBA_TEST_ROOT", root)
	t.Setenv("LBA_TEST_CHROME_HOME", chromeHome)
	for _, path := range []string{
		filepath.Join(root, "config", "x"),
		filepath.Join(root, "state", "audit.jsonl"),
		filepath.Join(chromeHome, "Library", "Application Support", "Google", "Chrome", "Default", "x"),
	} {
		wantErr(t, path, "", ErrBlocked)
	}

	t.Setenv("LBA_TEST_CHROME_HOME", "")
	wantErr(t, filepath.Join(root, "chrome", "x"), "", ErrBlocked)

	// The default secrets file, by its path and by a link outside the root.
	accounts := write(t, filepath.Join(root, "config", "accounts.md"), "## example.com\n")
	wantErr(t, accounts, "", ErrBlocked)
	wantErr(t, symlink(t, accounts, "alias.md"), "", ErrBlocked)
}

func TestSetHomeForTest(t *testing.T) {
	t.Setenv("LBA_HOME", "")
	t.Setenv("LBA_TEST_ROOT", t.TempDir())
	t.Setenv("LBA_TEST_CHROME_HOME", "")
	dir := t.TempDir()
	note := write(t, filepath.Join(dir, "note.txt"), noteText)
	restore := SetHomeForTest(dir)
	got, err := Check("~/note.txt", "")
	restore()
	if want := resolve(t, note); err != nil || got.Path != want || got.Shown != "~/note.txt" {
		t.Errorf("Check(~/note.txt) = %+v, %v, want the path %q shown as ~/note.txt", got, err, want)
	}
	h, err := home()
	real, realErr := paths.Home()
	if h != real || (err == nil) != (realErr == nil) {
		t.Errorf("after restore, home() = %q, %v, want paths.Home() = %q, %v", h, err, real, realErr)
	}
}
