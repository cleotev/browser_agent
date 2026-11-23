package policy

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/cleotev/browser_agent/internal/proto"
)

// groupOtherWrite is the mode bits that let a group or another user write.
const groupOtherWrite = 0o022

var (
	geteuid  = os.Geteuid // replaced in tests
	rootUID  = 0          // replaced in tests: the owner that an organization file needs
	uidOfDir = uidOf      // replaced in tests: the owner of the folder
)

// ReadUser reads the policy file of the user at path. The owner of the file must
// be the current user, and neither the file nor its folder can have a group or
// other write bit. It follows a symbolic link. A missing file gives StatusNone,
// and a failed check or a file that cannot be read gives StatusUnsafe.
func ReadUser(path string) File {
	return read(path, proto.SourceUser, false)
}

// ReadOrganization reads the policy file of the organization at path. The owner
// of the file and of its folder must be root, neither can have a group or other
// write bit, and the file cannot be a symbolic link. A missing file gives
// StatusNone, and a failed check or a file that cannot be read gives StatusUnsafe.
func ReadOrganization(path string) File {
	return read(path, proto.SourceOrganization, true)
}

// read opens path, checks the open file, and parses it. The check is on the open
// file, so the file that it checks is the file that it reads. organization picks
// the stricter checks. O_NONBLOCK keeps the open of a named pipe from a wait.
func read(path string, source proto.ErrorSource, organization bool) File {
	unsafe := File{Status: StatusUnsafe}
	path = filepath.Clean(path)
	owner, flags := geteuid(), os.O_RDONLY|syscall.O_NONBLOCK
	if organization {
		owner, flags = rootUID, flags|syscall.O_NOFOLLOW
		// Lstat tells a link from a missing file. O_NOFOLLOW then holds for the
		// open, if the file changes between the two.
		if fi, err := os.Lstat(path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return unsafe
		}
	}
	f, err := os.OpenFile(path, flags, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return File{Status: StatusNone}
	}
	if err != nil {
		return unsafe
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || !safe(fi, owner) {
		return unsafe
	}
	// The folder check follows a link for the user, as the file check does.
	stat := os.Stat
	if organization {
		stat = os.Lstat
	}
	dir, err := stat(filepath.Dir(path))
	if err != nil || !dir.IsDir() || dir.Mode()&groupOtherWrite != 0 || organization && uidOfDir(dir) != owner {
		return unsafe
	}
	if fi.Size() > MaxFileBytes {
		return File{Status: StatusTooLarge}
	}
	// One byte over the limit shows a file that grew after the Stat.
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return unsafe
	}
	return Parse(data, source)
}

// safe reports whether fi has this owner and no group or other write bit.
func safe(fi fs.FileInfo, owner int) bool {
	return uidOf(fi) == owner && fi.Mode()&groupOtherWrite == 0
}

// uidOf returns the owner of fi, or -1 if the system gives none.
func uidOf(fi fs.FileInfo) int {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return -1
	}
	return int(st.Uid)
}
