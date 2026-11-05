//go:build !lbatest

package paths

import "testing"

func TestNoTagIgnoresTestRoot(t *testing.T) {
	clearEnv(t)
	before := allPaths(t)
	t.Setenv("LBA_TEST_ROOT", testRootDir)
	wantPaths(t, allPaths(t), before)
}

func TestNoTagIgnoresChromeHome(t *testing.T) {
	clearEnv(t)
	before := allPaths(t)
	t.Setenv("LBA_TEST_CHROME_HOME", chromeHome)
	wantPaths(t, allPaths(t), before)
}

func TestNoTagChromeEnvEmpty(t *testing.T) {
	clearEnv(t)
	wantNoChromeEnv(t)
	t.Setenv("LBA_TEST_CHROME_HOME", chromeHome)
	wantNoChromeEnv(t)
}
