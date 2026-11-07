//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
)

// The real preferences files belong to the user. This is the one code file that
// names them, and it only takes their file time, with a stat. A static test holds
// both. A label has no space, so a line fits the NOTE <id>: <text> of the scripts.
var prefsFileNames = []struct{ label, name string }{
	{"prefs-file", "com.google.Chrome.plist"},
	{"panel-file", "com.apple.appkit.xpc.openAndSavePanelService.plist"},
}

// prefsTimeForm is always UTC with nine digits, so a person can compare two NOTE
// lines as text, and a move of 1 ns shows.
const prefsTimeForm = "2006-01-02T15:04:05.000000000Z"

// PrefsFile is one file that preflight reports.
type PrefsFile struct {
	Label string
	Path  string
	Err   error // The home is unknown, so the path is too.
}

// PrefsFiles returns the files that preflight reports. It touches no file. The home
// comes from EnvPrefsHome, which only a test sets, or from paths.Home. An error of
// paths.Home stays in each file, because it must not fail the gate.
func PrefsFiles() []PrefsFile {
	home := os.Getenv(EnvPrefsHome)
	var err error
	if home == "" {
		home, err = paths.Home()
	}
	files := make([]PrefsFile, len(prefsFileNames))
	for i, f := range prefsFileNames {
		files[i] = PrefsFile{
			Label: f.label,
			Path:  filepath.Join(home, "Library", "Preferences", f.name),
			Err:   err,
		}
	}
	return files
}

// prefsStamp is one stat of a file. A zero time with no error means no such file.
type prefsStamp struct {
	moved time.Time
	err   error
}

// stamp takes the file time. os.Stat is the only file call of this file.
func (f PrefsFile) stamp() prefsStamp {
	if f.Err != nil {
		return prefsStamp{err: f.Err}
	}
	info, err := os.Stat(f.Path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return prefsStamp{}
	case err != nil:
		return prefsStamp{err: err}
	}
	return prefsStamp{moved: info.ModTime()}
}

// when returns the time as a line shows it.
func (s prefsStamp) when() string {
	if s.moved.IsZero() {
		return "no such file"
	}
	return s.moved.UTC().Format(prefsTimeForm)
}

// note returns the text of a line for a run with no self-test.
func (s prefsStamp) note() string {
	switch {
	case s.err != nil:
		return fmt.Sprintf("unknown, %v (stat only)", s.err)
	case s.moved.IsZero():
		return "no such file (stat only)"
	}
	return "last moved " + s.when() + " (stat only, contents not read)"
}

// noteChange returns the text of a line after the self-test. A stamp with an error
// cannot show a move, and a file that comes or goes is a move.
func noteChange(before, after prefsStamp) string {
	switch {
	case before.err != nil:
		return before.note()
	case after.err != nil:
		return after.note()
	case !before.moved.Equal(after.moved):
		return fmt.Sprintf("moved during the preflight, %s to %s (stat only, contents not read, a stat names no writer)",
			before.when(), after.when())
	case after.moved.IsZero():
		return after.note()
	}
	return "no move during the preflight, " + after.note()
}

// stampPrefs takes the first stamp of each file.
func stampPrefs(files []PrefsFile) []prefsStamp {
	stamps := make([]prefsStamp, len(files))
	for i, f := range files {
		stamps[i] = f.stamp()
	}
	return stamps
}

// notePrefs prints one line for each file. selfTestRan makes it stamp each file
// again and compare. A line never fails the gate, because the real Chrome can move
// these files too.
func notePrefs(w io.Writer, files []PrefsFile, before []prefsStamp, selfTestRan bool) {
	for i, f := range files {
		text := before[i].note()
		if selfTestRan {
			text = noteChange(before[i], f.stamp())
		}
		fmt.Fprintf(w, "NOTE %s: %s\n", f.Label, text)
	}
}
