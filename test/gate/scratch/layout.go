//go:build lbatest

// Package scratch runs a scratch Chrome beside the user's real Chrome for the
// gate runs of spec 17.1. It starts Chrome, records each pid, and stops only a
// recorded pid that the scratch lock names. All of it is test code: a release
// build holds none of it.
package scratch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cleotev/browser_agent/internal/paths"
)

// Environment variables of the harness.
const (
	EnvHome      = "LBA_TEST_CHROME_HOME"
	EnvRoot      = "LBA_TEST_ROOT"
	EnvOut       = "LBA_GATE_OUT"
	EnvChrome    = "LBA_GATE_CHROME"
	EnvUIDrive   = "LBA_GATE_UIDRIVE"
	EnvDryRun    = "GATE_DRY_RUN"
	EnvPrefsHome = "LBA_GATE_PREFS_HOME"
)

// dataRel is Chrome's data folder relative to a home folder. It repeats the
// unexported chromeDataRel of internal/paths, and a test ties the two.
var dataRel = filepath.Join("Library", "Application Support", "Google", "Chrome")

const (
	gateDir    = "gate"
	homeMarker = "home-marker"
	rootMarker = "root-marker"
)

// errNoChromeEnv means a verb ran with no scratch environment.
var errNoChromeEnv = errors.New("scratch: run eval \"$(scratch prepare)\" first")

// Layout names the folders of one scratch run.
type Layout struct {
	Home string // LBA_TEST_CHROME_HOME.
	Root string // LBA_TEST_ROOT.
}

// Data returns Chrome's data folder in the scratch home.
func (l Layout) Data() string { return filepath.Join(l.Home, dataRel) }

// Gate returns the folder of the harness files in the scratch home.
func (l Layout) Gate() string { return filepath.Join(l.Home, gateDir) }

// realBefore returns the file with the real Chrome pids from before the run.
func (l Layout) realBefore() string { return filepath.Join(l.Gate(), "real-before") }

// extFile returns the file that setup writes for debug.
func (l Layout) extFile() string { return filepath.Join(l.Gate(), "ext.json") }

// watchLog returns the log of the watchers.
func (l Layout) watchLog() string { return filepath.Join(l.Gate(), "watch.log") }

// startLog returns the stdout and stderr of the Chrome of the last start.
func (l Layout) startLog() string { return filepath.Join(l.Gate(), "start.log") }

func (l Layout) homeMarker() string { return filepath.Join(l.Gate(), homeMarker) }
func (l Layout) rootMarker() string { return filepath.Join(l.Root, rootMarker) }

// LayoutFromEnv returns the layout from the environment. Both variables must be
// set, because a Chrome with only one of them uses a real folder for the other.
// It also returns the errors of CheckHome.
func LayoutFromEnv() (Layout, error) {
	l := Layout{Home: os.Getenv(EnvHome), Root: os.Getenv(EnvRoot)}
	if l.Home == "" || l.Root == "" {
		return Layout{}, fmt.Errorf("%w: %s and %s must both be set", errNoChromeEnv, EnvHome, EnvRoot)
	}
	if !filepath.IsAbs(l.Root) {
		return Layout{}, fmt.Errorf("scratch: %s %q is not an absolute path", EnvRoot, l.Root)
	}
	if err := CheckHome(l.Home); err != nil {
		return Layout{}, err
	}
	return l, nil
}

// CheckHome refuses a relative home and the home of the user. A mis-set home must
// never reach Chrome or a removal.
func CheckHome(home string) error {
	if !filepath.IsAbs(home) {
		return fmt.Errorf("scratch: home %q is not an absolute path", home)
	}
	real, err := paths.Home()
	if err != nil {
		return fmt.Errorf("scratch: cannot check home: %w", err)
	}
	if samePath(home, real) {
		return fmt.Errorf("scratch: refusing the real home %s", home)
	}
	return nil
}

// samePath reports whether a and b name one folder. os.SameFile sees what a compare
// of two strings cannot: on macOS, /USERS/x and /System/Volumes/Data/Users/x are
// also /Users/x. A path that does not exist falls back to the compare.
func samePath(a, b string) bool {
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	if aerr == nil && berr == nil {
		return os.SameFile(ai, bi)
	}
	return canonical(a) == canonical(b)
}

// canonical resolves the symbolic links in the part of path that exists. /var is
// a link on macOS, so a lexical compare of two paths is not enough.
func canonical(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for dir := path; ; {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return path
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
	}
}

// inside reports whether path is dir or lies below it.
func inside(path, dir string) bool {
	for p := canonical(path); ; p = filepath.Dir(p) {
		if samePath(p, dir) {
			return true
		}
		if p == filepath.Dir(p) {
			return false
		}
	}
}

// isMarked reports whether file is a regular file.
func isMarked(file string) bool {
	info, err := os.Lstat(file)
	return err == nil && info.Mode().IsRegular()
}

// writeMarker writes file. Only a marked folder is ever moved or removed.
func writeMarker(file string) error {
	return os.WriteFile(file, []byte("lba gate scratch folder\n"), 0o600)
}
