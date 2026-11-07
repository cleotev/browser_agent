//go:build lbatest

package scratch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

// prefsAt is the file time of a fixture, and prefsAtText is how a line shows it.
var prefsAt = time.Date(2026, 11, 6, 12, 4, 56, 123456789, time.UTC)

const (
	prefsAtText   = "2026-11-06T12:04:56.123456789Z"
	lastMovedText = "last moved " + prefsAtText + " (stat only, contents not read)"
	movedTail     = " (stat only, contents not read, a stat names no writer)"
	noFileText    = "no such file (stat only)"
)

func setFileTime(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// prefsFixture makes a file with the time prefsAt. No test stats a real file.
func prefsFixture(t *testing.T, label string) PrefsFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), label+".plist")
	if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	setFileTime(t, path, prefsAt)
	return PrefsFile{Label: label, Path: path}
}

// This test only computes the paths. It must never stamp them, because with an empty
// variable they are the real files. The names are split for TestPrefsNameInOneCodeFile.
func TestPrefsFilesUnderRealHome(t *testing.T) {
	t.Setenv(EnvPrefsHome, "")
	home, err := paths.Home()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "Library", "Preferences")
	want := []PrefsFile{
		{Label: "prefs-file", Path: filepath.Join(dir, "com.google"+".Chrome.plist")},
		{Label: "panel-file", Path: filepath.Join(dir, "com.apple.appkit.xpc.openAndSave"+"PanelService.plist")},
	}
	if got := PrefsFiles(); !slices.Equal(got, want) {
		t.Errorf("files = %+v, want %+v", got, want)
	}
}

func TestPrefsHomeVariableMovesThePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv(EnvPrefsHome, home)
	files := PrefsFiles()
	if len(files) != 2 {
		t.Fatalf("files = %+v", files)
	}
	for _, f := range files {
		if got, want := filepath.Dir(f.Path), filepath.Join(home, "Library", "Preferences"); got != want {
			t.Errorf("%s is in %s, want %s", f.Label, got, want)
		}
	}
}

// TestMain sets the variable. The check on the path comes first, so a lost variable
// fails here with no stat of a real file.
func TestPrefsTestsReachNoRealFile(t *testing.T) {
	files := PrefsFiles()
	if len(files) != 2 {
		t.Fatalf("files = %+v", files)
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Path, gatetest.NoPrefsHome+string(filepath.Separator)) {
			t.Fatalf("%s is at %s, outside the path of TestMain", f.Label, f.Path)
		}
		if got := f.stamp().note(); got != noFileText {
			t.Errorf("%s: note = %q", f.Label, got)
		}
	}
}

func TestPrefsStampReadsFileTime(t *testing.T) {
	s := prefsFixture(t, "x").stamp()
	if s.err != nil || !s.moved.Equal(prefsAt) {
		t.Fatalf("stamp = %+v, want %v", s, prefsAt)
	}
	if got := s.note(); got != lastMovedText {
		t.Errorf("note = %q, want %q", got, lastMovedText)
	}
}

func TestPrefsStampMissingFile(t *testing.T) {
	s := PrefsFile{Path: filepath.Join(t.TempDir(), "none")}.stamp()
	if s.err != nil {
		t.Fatalf("err = %v", s.err)
	}
	if got := s.note(); got != noFileText {
		t.Errorf("note = %q", got)
	}
}

func TestPrefsStampStatError(t *testing.T) {
	file := prefsFixture(t, "x")
	bad := PrefsFile{Path: filepath.Join(file.Path, "under")}.stamp()
	if bad.err == nil {
		t.Fatal("a path under a regular file gave no error")
	}
	want := "unknown, " + bad.err.Error() + " (stat only)"
	if got := bad.note(); got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
	// A stamp with an error cannot show a move, on either side.
	good := file.stamp()
	for _, pair := range [][2]prefsStamp{{bad, good}, {good, bad}, {bad, bad}} {
		if got := noteChange(pair[0], pair[1]); got != want {
			t.Errorf("noteChange(%+v, %+v) = %q, want %q", pair[0], pair[1], got, want)
		}
	}
}

// With no home there is no path to stat, even if the path names a file.
func TestPrefsStampUnknownHome(t *testing.T) {
	f := prefsFixture(t, "x")
	f.Err = errors.New("no home")
	if got, want := f.stamp().note(), "unknown, no home (stat only)"; got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
}

// A stat needs no read permission, so a time here shows the stamp reads no contents.
func TestPrefsStampUnreadableFile(t *testing.T) {
	f := prefsFixture(t, "x")
	if err := os.Chmod(f.Path, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(f.Path); err == nil {
		t.Fatal("mode 000 can still be read, so this test shows nothing")
	}
	if got := f.stamp().note(); got != lastMovedText {
		t.Errorf("note = %q, want %q", got, lastMovedText)
	}
}

func TestPrefsStampLeavesFileAlone(t *testing.T) {
	f := prefsFixture(t, "x")
	before, err := os.Stat(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	f.stamp()
	after, err := os.Stat(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) || after.Mode() != before.Mode() {
		t.Errorf("before %v %v, after %v %v", before.ModTime(), before.Mode(), after.ModTime(), after.Mode())
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fixture" {
		t.Errorf("contents = %q", data)
	}
	list, err := os.ReadDir(filepath.Dir(f.Path))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Errorf("the folder has %d entries: %v", len(list), list)
	}
}

// APFS keeps nanoseconds, so the fixture goes through the whole path of a real stat.
func TestPrefsMoveOneNanosecond(t *testing.T) {
	f := prefsFixture(t, "x")
	before := f.stamp()
	if got, want := noteChange(before, f.stamp()), "no move during the self-test, "+lastMovedText; got != want {
		t.Errorf("no move: note = %q, want %q", got, want)
	}
	for _, tc := range []struct {
		by   time.Duration
		text string
	}{
		{time.Nanosecond, "2026-11-06T12:04:56.123456790Z"},
		{-time.Nanosecond, "2026-11-06T12:04:56.123456788Z"},
	} {
		setFileTime(t, f.Path, prefsAt.Add(tc.by))
		want := "moved during the self-test, " + prefsAtText + " to " + tc.text + movedTail
		if got := noteChange(before, f.stamp()); got != want {
			t.Errorf("move by %v: note = %q, want %q", tc.by, got, want)
		}
	}
}

func TestPrefsFileAppearsOrGoes(t *testing.T) {
	f := PrefsFile{Path: filepath.Join(t.TempDir(), "x.plist")}
	missing := f.stamp()

	if err := os.WriteFile(f.Path, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	setFileTime(t, f.Path, prefsAt)
	present := f.stamp()
	if got, want := noteChange(missing, present), "moved during the self-test, no such file to "+prefsAtText+movedTail; got != want {
		t.Errorf("appears: note = %q, want %q", got, want)
	}

	if err := os.Remove(f.Path); err != nil {
		t.Fatal(err)
	}
	gone := f.stamp()
	if got, want := noteChange(present, gone), "moved during the self-test, "+prefsAtText+" to no such file"+movedTail; got != want {
		t.Errorf("goes: note = %q, want %q", got, want)
	}
	if got := noteChange(missing, gone); got != noFileText {
		t.Errorf("never there: note = %q, want %q", got, noFileText)
	}
}
