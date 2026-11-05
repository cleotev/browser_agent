//go:build !lbatest

package paths

import "testing"

func TestNoTagIgnoresTestRoot(t *testing.T) {
	clearEnv(t)
	before := allPaths(t)
	t.Setenv("LBA_TEST_ROOT", "/lba-test-root")
	wantPaths(t, allPaths(t), before)
}

func TestNoTagIgnoresChromeHome(t *testing.T) {
	clearEnv(t)
	before := allPaths(t)
	t.Setenv("LBA_TEST_CHROME_HOME", "/lba-chrome-home")
	wantPaths(t, allPaths(t), before)
}

func TestNoTagChromeEnvEmpty(t *testing.T) {
	clearEnv(t)
	if got := ChromeEnv(); len(got) != 0 {
		t.Fatalf("ChromeEnv = %q, want empty", got)
	}
	t.Setenv("LBA_TEST_CHROME_HOME", "/lba-chrome-home")
	if got := ChromeEnv(); len(got) != 0 {
		t.Fatalf("with the variable, ChromeEnv = %q, want empty", got)
	}
}
