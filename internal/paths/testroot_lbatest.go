//go:build lbatest

package paths

import "os"

// testRoot returns the folder that LBA_TEST_ROOT names, or "".
func testRoot() string { return os.Getenv("LBA_TEST_ROOT") }

// testChromeHome returns the scratch home that LBA_TEST_CHROME_HOME names, or "".
func testChromeHome() string { return os.Getenv("LBA_TEST_CHROME_HOME") }

// testChromeEnv returns the Chrome environment for a scratch home.
func testChromeEnv() []string {
	if h := testChromeHome(); h != "" {
		return []string{"CFFIXED_USER_HOME=" + h}
	}
	return nil
}
