// Package secrets reads the secrets file of the user for act type_secret (spec
// section 6, item 5, and spec 17.4, Secrets). The file is Markdown: a "## <host>"
// line starts a section, and a "- **<Key>:** <value>" line in a section is an entry.
// Only the daemon reads it, and only the extension computes a site key: a heading
// matches a site key as a host, so Go needs no public suffix list (D49).
//
// No error of this package holds a path, a line, or a value of the file, so a caller
// can log one. The value goes only to the extension.
package secrets

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/safefile"
)

// The errors of a lookup, one for each refusal of the daemon.
var (
	ErrUnsafe   = errors.New("secrets: the file is not protected")          // secrets_unsafe
	ErrNotFound = errors.New("secrets: no entry for this site and key")     // secret_not_found
	ErrMismatch = errors.New("secrets: the entry is for another site only") // secret_site_mismatch
)

// privateBits is the mode bits that neither the file nor its folder can have: each
// bit of the group and of others (D47).
const privateBits = 0o077

var (
	geteuid = os.Geteuid // replaced in tests
	home    = paths.Home // replaced in tests
)

// Path returns the secrets file: setting, the secrets_file of the config, if it is
// set, else accounts.md in the config folder (D47). A leading "~/" in setting
// becomes the home of paths.Home, never $HOME, because a client can pass a fake
// HOME. A path that is still relative, or a folder that cannot be found, gives
// ErrUnsafe, because a daemon's working folder depends on its client.
func Path(setting string) (string, error) {
	if setting == "" {
		path, err := paths.AccountsPath()
		if err != nil {
			return "", ErrUnsafe
		}
		return path, nil
	}
	if rest, ok := strings.CutPrefix(setting, "~/"); ok {
		h, err := home()
		if err != nil {
			return "", ErrUnsafe
		}
		setting = filepath.Join(h, rest)
	}
	if !filepath.IsAbs(setting) {
		return "", ErrUnsafe
	}
	return filepath.Clean(setting), nil
}

// Lookup returns the value of the key field for a field whose top page is on
// topSite and whose frame is on frameSite, from the secrets file of setting (Path).
// These are the rules, in order (A7):
//  1. frameSite differs from topSite: ErrMismatch. No path is resolved and no file
//     is opened, so this holds for each state of the file.
//  2. A path that Path refuses, or a file that fails a check: ErrUnsafe. A missing
//     file: ErrNotFound.
//  3. The first section in file order that matches topSite and has the key with a
//     value that is not empty: that value.
//  4. No section matches topSite, and another section has the key: ErrMismatch.
//     So the same page on another host gets the mismatch (T7, T24).
//  5. Else ErrNotFound, also when a section matches topSite with no such key.
//
// The case of the key name does not count. It opens and reads the file at each
// call, so a change of the file or its mode counts at once (D47).
func Lookup(setting, topSite, frameSite, field string) (string, error) {
	if frameSite != topSite {
		return "", ErrMismatch
	}
	path, err := Path(setting)
	if err != nil {
		return "", err
	}
	data, err := read(path)
	if err != nil {
		return "", err
	}
	return find(parse(data), topSite, field)
}

// Check runs the checks of Lookup on the secrets file of setting, with no read of its
// content: the path rule of Path and the checks of the open. It returns nil,
// ErrNotFound for a missing file, or ErrUnsafe. So lba doctor and type_secret cannot
// disagree on one file.
func Check(setting string) error {
	path, err := Path(setting)
	if err != nil {
		return err
	}
	f, err := open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

// open opens the file at path after the checks of D47: the current user owns the
// file, and neither it nor its folder has a group or other bit. The folder must have
// the same owner. It follows a symbolic link. A missing file gives ErrNotFound, and
// each other failure ErrUnsafe.
func open(path string) (*os.File, error) {
	f, _, err := safefile.Open(path, safefile.Rule{Owner: geteuid(), Mask: privateBits, DirOwner: true})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, ErrUnsafe
	}
	return f, nil
}

// read returns the bytes of the file at path, after the checks of open.
func read(path string) ([]byte, error) {
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, ErrUnsafe
	}
	return data, nil
}

// find runs the rules 3 to 5 of Lookup on the sections of a file. field loses the
// spaces at its two ends, as a key of the file does.
func find(sections []section, site, field string) (string, error) {
	site, key := lowerASCII(site), lowerASCII(trim(field))
	matched, elsewhere := false, false
	for _, s := range sections {
		value, ok := s.values[key]
		switch {
		case !matches(s.host, site):
			elsewhere = elsewhere || ok
		case value != "":
			return value, nil
		default:
			matched = true
		}
	}
	if !matched && elsewhere {
		return "", ErrMismatch
	}
	return "", ErrNotFound
}
