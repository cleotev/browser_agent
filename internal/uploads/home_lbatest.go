//go:build lbatest

package uploads

// SetHomeForTest makes Check use dir as the home folder until restore runs (#404).
// Only a build with the tag lbatest has it, so a release build always reads
// paths.Home, as for the test root of internal/paths (testroot_lbatest.go). It does
// not move paths.Home, which browser_launch gives Chrome as HOME. Call it before the
// code under test starts, and call restore after that code ends, because the swap
// is not synchronized.
func SetHomeForTest(dir string) (restore func()) {
	old := home
	home = func() (string, error) { return dir, nil }
	return func() { home = old }
}
