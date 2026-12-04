// Package uploads checks the path of a file_upload call (spec 17.5, file_upload,
// items 1 to 3; D22, AM4). Chrome checks no folder (INV J7), so the daemon refuses a
// path in a folder of keys, passwords, or LBA before any request leaves it.
//
// No error of this package holds a path, as in internal/secrets, so a caller can log
// one.
package uploads

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/secrets"
)

// The errors of Check, one for each refusal of the daemon.
var (
	ErrBlocked = errors.New("uploads: blocked folder")     // path_blocked, source builtin
	ErrBadPath = errors.New("uploads: bad path")           // bad_args
	ErrNotFile = errors.New("uploads: not a regular file") // bad_args
)

var home = paths.Home // replaced in tests

// homeRoots are the refused folders under the home folder (D22). The last three
// repeat the defaults of paths.ConfigDir, paths.StateDir, and paths.ChromeDataDir,
// because LBA_HOME and a test build can move those, and both places stay refused.
// TestHomeRootsMatchPaths ties them to package paths.
var homeRoots = []string{
	".ssh",
	".aws",
	".gnupg",
	filepath.Join("Library", "Keychains"),
	filepath.Join(".config", "lba"),
	filepath.Join("Library", "Application Support", "lba"),
	filepath.Join("Library", "Application Support", "Google", "Chrome"),
}

// Checked is a path that the check passed: the resolved path, the same path with ~
// for the home folder, its base name, and its size in bytes.
type Checked struct {
	Path  string
	Shown string
	Name  string
	Size  int64
}

// Check runs the check of D22 on arg, the path of a file_upload call. secretsSetting
// is the secrets_file of the config. In order:
//  1. A path that is neither absolute nor starts with "~/" gives ErrBadPath. A
//     leading "~/" becomes the home of paths.Home, never $HOME, because a client can
//     pass a fake HOME. Then the path is cleaned.
//  2. The text of the path in a refused folder, or equal to a refused file, with no
//     case (APFS has no case by default), gives ErrBlocked. So a refused path that
//     does not exist is refused too.
//  3. A path whose symbolic links do not resolve gives ErrNotFile. The resolved path
//     gets the check of step 2 again.
//  4. A resolved path that is not a regular file gives ErrNotFile.
//  5. A second name of a refused file that exists (a hard link), or a file under a
//     second name of a refused folder that exists (a firmlink), gives ErrBlocked.
//
// Each refused folder and file counts in its text form and, when it resolves, in its
// resolved form. Check fails closed: when it cannot name the home folder, or a folder
// or file of package paths, it gives ErrBlocked. A secrets_file that names no file
// leaves only that file out, because type_secret reads no file there either.
func Check(arg, secretsSetting string) (Checked, error) {
	rest, tilde := strings.CutPrefix(arg, "~/")
	if !tilde && !filepath.IsAbs(arg) {
		return Checked{}, ErrBadPath
	}
	h, err := home()
	if err != nil || !filepath.IsAbs(h) {
		return Checked{}, ErrBlocked
	}
	h = filepath.Clean(h)
	p := arg
	if tilde {
		p = filepath.Join(h, rest)
	}
	p = filepath.Clean(p)
	homes := forms(h)
	refused, err := refusedPaths(homes, secretsSetting)
	if err != nil {
		return Checked{}, err
	}
	if refused.holds(p) {
		return Checked{}, ErrBlocked
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return Checked{}, ErrNotFile
	}
	if refused.holds(resolved) {
		return Checked{}, ErrBlocked
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return Checked{}, ErrNotFile
	}
	if refused.sameFile(info) || refused.inRootByID(resolved) {
		return Checked{}, ErrBlocked
	}
	return Checked{Path: resolved, Shown: shown(resolved, homes), Name: filepath.Base(resolved), Size: info.Size()}, nil
}

// refused is the set of the refused folders (roots) and files, each in its text form
// and in its resolved form.
type refused struct {
	roots []string
	files []string
}

// refusedPaths returns the refused set for the forms of the home folder (forms). An
// error of package paths gives ErrBlocked, and an error of secrets.Path leaves the
// secrets_file out.
func refusedPaths(homes []string, secretsSetting string) (refused, error) {
	var r refused
	for _, h := range homes {
		for _, root := range homeRoots {
			r.roots = append(r.roots, filepath.Join(h, root))
		}
	}
	for _, dir := range []func() (string, error){paths.ConfigDir, paths.StateDir, paths.ChromeDataDir} {
		root, err := dir()
		if err != nil {
			return refused{}, ErrBlocked
		}
		r.roots = append(r.roots, root)
	}
	accounts, err := paths.AccountsPath()
	if err != nil {
		return refused{}, ErrBlocked
	}
	r.files = append(r.files, accounts)
	if file, err := secrets.Path(secretsSetting); err == nil {
		r.files = append(r.files, file)
	}
	r.roots = withResolved(r.roots)
	r.files = withResolved(r.files)
	return r, nil
}

// holds reports whether p, a clean absolute path, is in a refused folder or is a
// refused file, with no case.
func (r refused) holds(p string) bool {
	lp := strings.ToLower(p)
	for _, root := range r.roots {
		if within(lp, strings.ToLower(root)) {
			return true
		}
	}
	for _, file := range r.files {
		if lp == strings.ToLower(file) {
			return true
		}
	}
	return false
}

// sameFile reports whether info is a refused file that exists, by any name.
func (r refused) sameFile(info fs.FileInfo) bool {
	for _, file := range r.files {
		if fi, err := os.Stat(file); err == nil && os.SameFile(info, fi) {
			return true
		}
	}
	return false
}

// inRootByID reports whether a folder above p, a resolved path, is a refused folder that
// exists, by any name. The text check cannot see a second name of a folder that is no
// symbolic link, as the firmlink /System/Volumes/Data/Users/<u> of /Users/<u> on macOS, or
// another Unicode form of the same name, so this compares the folders themselves
// (os.SameFile).
func (r refused) inRootByID(p string) bool {
	var roots []fs.FileInfo
	for _, root := range r.roots {
		if fi, err := os.Stat(root); err == nil && fi.IsDir() {
			roots = append(roots, fi)
		}
	}
	if len(roots) == 0 {
		return false
	}
	for dir := filepath.Dir(p); ; dir = filepath.Dir(dir) {
		if fi, err := os.Stat(dir); err == nil {
			for _, root := range roots {
				if os.SameFile(fi, root) {
					return true
				}
			}
		}
		if filepath.Dir(dir) == dir {
			return false
		}
	}
}

// within reports whether p is root or a path in it. Both are clean.
func within(p, root string) bool {
	return p == root || strings.HasPrefix(p, strings.TrimSuffix(root, "/")+"/")
}

// forms returns p and, when its symbolic links resolve to another path, that path.
func forms(p string) []string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != p {
		return []string{p, resolved}
	}
	return []string{p}
}

// withResolved returns list with the resolved form of each entry that has one.
func withResolved(list []string) []string {
	var out []string
	for _, p := range list {
		out = append(out, forms(p)...)
	}
	return out
}

// shown returns p with ~ for the home folder in any of its forms (homes), else p
// (AM4). It is for the eyes of the person only, so it keeps the case.
func shown(p string, homes []string) string {
	for _, h := range homes {
		if rest, ok := strings.CutPrefix(p, strings.TrimSuffix(h, "/")+"/"); ok {
			return "~/" + rest
		}
	}
	return p
}
