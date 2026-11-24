package policy

import (
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/safefile"
)

// groupOtherWrite is the mode bits that let a group or another user write.
const groupOtherWrite = 0o022

var (
	geteuid = os.Geteuid // replaced in tests
	rootUID = 0          // replaced in tests: the owner that an organization file needs
)

// ReadUser reads the policy file of the user at path. The owner of the file must
// be the current user, and neither the file nor its folder can have a group or
// other write bit. It follows a symbolic link. A missing file gives StatusNone,
// and a failed check or a file that cannot be read gives StatusUnsafe.
func ReadUser(path string) File { return read(path, proto.SourceUser, userRule()) }

// ReadOrganization reads the policy file of the organization at path. The owner
// of the file and of its folder must be root, neither can have a group or other
// write bit, and the file cannot be a symbolic link. A missing file gives
// StatusNone, and a failed check or a file that cannot be read gives StatusUnsafe.
func ReadOrganization(path string) File { return read(path, proto.SourceOrganization, orgRule()) }

// userRule is the checks of the policy file of the user.
func userRule() safefile.Rule { return safefile.Rule{Owner: geteuid(), Mask: groupOtherWrite} }

// orgRule is the checks of the policy file of the organization: its folder needs the
// root owner too, and the file cannot be a link.
func orgRule() safefile.Rule {
	return safefile.Rule{Owner: rootUID, Mask: groupOtherWrite, DirOwner: true, NoLink: true}
}

// read opens path with the checks of rule (safefile.Open), and parses it.
func read(path string, source proto.ErrorSource, rule safefile.Rule) File {
	unsafe := File{Status: StatusUnsafe}
	f, fi, err := safefile.Open(path, rule)
	if errors.Is(err, fs.ErrNotExist) {
		return File{Status: StatusNone}
	}
	if err != nil {
		return unsafe
	}
	defer f.Close()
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
