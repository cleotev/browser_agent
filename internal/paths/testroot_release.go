//go:build !lbatest

package paths

func testRoot() string        { return "" }
func testChromeHome() string  { return "" }
func testChromePath() string  { return "" }
func testChromeEnv() []string { return nil }
