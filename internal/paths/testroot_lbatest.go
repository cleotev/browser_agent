//go:build lbatest

package paths

import (
	"os"
	"path/filepath"
)

// testRoot returns the folder that LBA_TEST_ROOT names, or "".
func testRoot() string { return os.Getenv("LBA_TEST_ROOT") }

// testChromeHome returns the scratch home that LBA_TEST_CHROME_HOME names, or "".
func testChromeHome() string { return os.Getenv("LBA_TEST_CHROME_HOME") }

// testChromePath returns the fake Chrome under LBA_TEST_ROOT, or "". A scratch
// home runs the real Chrome.
func testChromePath() string {
	if r := testRoot(); r != "" && testChromeHome() == "" {
		return filepath.Join(r, "bin", "chrome")
	}
	return ""
}

// testChromeEnv returns the Chrome environment for a scratch home.
func testChromeEnv() []string {
	if h := testChromeHome(); h != "" {
		return []string{"CFFIXED_USER_HOME=" + h}
	}
	return nil
}
