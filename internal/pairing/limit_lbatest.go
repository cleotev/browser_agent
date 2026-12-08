//go:build lbatest

package pairing

import "time"

// SetLockLimitForTest makes each wait for the write lock end after limit, until restore
// runs (#492). Only a build with the tag lbatest has it, so a release build always has
// the value of lockLimit. Call it before the code under test starts, and call restore
// after that code ends, because the swap is not synchronized.
func SetLockLimitForTest(limit time.Duration) (restore func()) {
	old := lockLimit
	lockLimit = limit
	return func() { lockLimit = old }
}
