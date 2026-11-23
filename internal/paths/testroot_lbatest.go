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

// testChromeEnv returns the test entries of the Chrome environment. Chrome gets no
// other variable of the client (launch.Command), and it starts the native host with
// its own environment. So LBA_TEST_ROOT goes with it, for a scratch Chrome and for
// a fake Chrome, or that host would look for the sockets in the real state folder.
// CFFIXED_USER_HOME moves only a scratch Chrome.
func testChromeEnv() []string {
	var env []string
	if h := testChromeHome(); h != "" {
		env = append(env, "CFFIXED_USER_HOME="+h)
	}
	if r := testRoot(); r != "" {
		env = append(env, "LBA_TEST_ROOT="+r)
	}
	return env
}
