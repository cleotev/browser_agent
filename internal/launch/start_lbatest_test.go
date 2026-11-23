//go:build lbatest

package launch

import (
	"os/user"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/test/fakechrome"
)

// TestStartScratchHomeEnv passes a fake path to Start. LBA_TEST_CHROME_HOME makes
// paths.ChromePath the real Chrome, so this test must never call it. The fake gets
// LBA_TEST_ROOT, as the native host of a scratch Chrome must, and no other variable
// of the client.
func TestStartScratchHomeEnv(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	scratch, root := t.TempDir(), t.TempDir()
	t.Setenv("LBA_TEST_CHROME_HOME", scratch)
	t.Setenv("LBA_TEST_ROOT", root)
	if got, want := paths.ChromeEnv(), []string{"CFFIXED_USER_HOME=" + scratch, "LBA_TEST_ROOT=" + root}; !slices.Equal(got, want) {
		t.Fatalf("Chrome env %q, want %q", got, want)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "chrome")
	fakechrome.Write(t, path, fakechrome.Exit(0))
	p, err := Start(path, "Default")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitDone(t, p)
	r := waitRun(t, dir)
	if r.CFHome != scratch || r.Home != u.HomeDir || r.Root != root {
		t.Errorf("CF home %q, home %q, root %q, want %q, %q, %q", r.CFHome, r.Home, r.Root, scratch, u.HomeDir, root)
	}
	if want := []string{"--profile-directory=Default"}; !slices.Equal(r.Args, want) {
		t.Errorf("args %q, want %q", r.Args, want)
	}
}
