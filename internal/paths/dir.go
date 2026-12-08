package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ErrBadDir means a folder failed the check in EnsureDir or CheckDir.
var ErrBadDir = errors.New("paths: bad directory")

// ErrDirMode means a real folder of this user whose permission bits are not 0700. It
// wraps ErrBadDir and has the same text, so lba doctor can name the chmod fix.
var ErrDirMode = fmt.Errorf("%w", ErrBadDir)

var geteuid = os.Geteuid // replaced in tests

// EnsureDir makes path with mode 0700 if it is missing. Then it checks the folder
// with CheckDir. Any failure returns an error that names path and wraps ErrBadDir or
// the os error. It never changes an existing folder. Use it only on folders that lba
// owns: Chrome's NativeMessagingHosts is not one. Call it before any Umask(0o177),
// or a new folder gets 0600 and cannot be entered.
func EnsureDir(path string) error {
	if err := os.MkdirAll(path, dirMode); err != nil {
		return fmt.Errorf("paths: make %q: %w", path, err)
	}
	return CheckDir(path)
}

// CheckDir checks that path is a real directory, not a symlink, that this user owns
// it, and that its permission bits are exactly 0700. It makes nothing. A missing
// folder returns an error that wraps fs.ErrNotExist. Each other failure returns an
// error that names path and wraps ErrBadDir, ErrDirMode for the mode, or the os error.
func CheckDir(path string) error {
	// Clean, because Lstat follows a symlink when the path ends in a slash.
	fi, err := os.Lstat(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("paths: check %q: %w", path, err)
	}
	if !fi.IsDir() { // A symlink is not a directory to Lstat.
		return fmt.Errorf("%w: %q is not a real directory", ErrBadDir, path)
	}
	if got, want := int(fi.Sys().(*syscall.Stat_t).Uid), geteuid(); got != want {
		return fmt.Errorf("%w: %q has owner uid %d, want %d", ErrBadDir, path, got, want)
	}
	if got := fi.Mode().Perm(); got != dirMode {
		return fmt.Errorf("%w: %q has mode %04o, want %04o", ErrDirMode, path, got, dirMode)
	}
	return nil
}
