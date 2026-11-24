// Package safefile opens a file of the user or of the organization for reading,
// only after the checks of its owner and its mode pass. The policy files and the
// secrets file use it (spec 17.4, Policy files, and Secrets, item 1).
//
// The checks are on the open file, so the file that they check is the file that the
// caller reads. No error names the path, so a caller can log one.
package safefile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// ErrUnsafe means a failed check, or a file that cannot be opened.
var ErrUnsafe = errors.New("safefile: the file failed its owner or mode check")

var uidOfDir = uidOf // replaced in tests: the owner of the folder

// Rule is the checks of one kind of file.
type Rule struct {
	Owner    int         // The uid that must own the file.
	Mask     fs.FileMode // The mode bits that neither the file nor its folder can have.
	DirOwner bool        // The folder must have Owner too.
	NoLink   bool        // The file cannot be a symbolic link, and the folder check does not follow one.
}

// Open opens path for reading, then checks the open file and its folder with r: a
// regular file of r.Owner with no bit of r.Mask, in a folder with no bit of r.Mask.
// It follows a symbolic link unless r.NoLink is set. A missing file or folder
// returns fs.ErrNotExist itself, and each other failure returns ErrUnsafe. The
// caller closes the file. O_NONBLOCK keeps the open of a named pipe from a wait.
func Open(path string, r Rule) (*os.File, fs.FileInfo, error) {
	path = filepath.Clean(path)
	flags := os.O_RDONLY | syscall.O_NONBLOCK
	if r.NoLink {
		flags |= syscall.O_NOFOLLOW
		// Lstat tells a link from a missing file. O_NOFOLLOW then holds for the
		// open, if the file changes between the two.
		if fi, err := os.Lstat(path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return nil, nil, ErrUnsafe
		}
	}
	f, err := os.OpenFile(path, flags, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fs.ErrNotExist
	}
	if err != nil {
		return nil, nil, ErrUnsafe
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || uidOf(fi) != r.Owner || fi.Mode()&r.Mask != 0 {
		f.Close()
		return nil, nil, ErrUnsafe
	}
	// The folder check follows a link when the file check does.
	stat := os.Stat
	if r.NoLink {
		stat = os.Lstat
	}
	dir, err := stat(filepath.Dir(path))
	if err != nil || !dir.IsDir() || dir.Mode()&r.Mask != 0 || r.DirOwner && uidOfDir(dir) != r.Owner {
		f.Close()
		return nil, nil, ErrUnsafe
	}
	return f, fi, nil
}

// uidOf returns the owner of fi, or -1 if the system gives none.
func uidOf(fi fs.FileInfo) int {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return -1
	}
	return int(st.Uid)
}
