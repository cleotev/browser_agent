package uploads

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/cleotev/browser_agent/internal/paths"
)

// The text of note.txt: 20 bytes, as test/pages/m4/files/note.txt.
const noteText = "LBA-UPLOAD note.txt\n"

// fixture is a home folder that is a symbolic link, so the text form and the resolved
// form of each path under it differ on every machine (D22, both forms), and a config
// folder that LBA_HOME names.
type fixture struct {
	home    string // The home folder that Check reads: a symbolic link to real.
	real    string // The resolved home folder.
	config  string // LBA_HOME.
	secrets string // The secrets_file of the config, an absolute path under home.
}

// newFixture replaces home with a new home folder until the test ends, and sets a fake
// $HOME that holds its own docs/note.txt of 5 bytes, so a result that comes from
// $HOME fails. The test root of a tagged build is cleared, so this file runs in both
// builds. Each refused folder under the home is absent until a test makes it.
func newFixture(t *testing.T) fixture {
	t.Helper()
	real := resolve(t, t.TempDir())
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	setHome(t, func() (string, error) { return link, nil })
	config := t.TempDir()
	t.Setenv("LBA_HOME", config)
	t.Setenv("LBA_TEST_ROOT", "")
	t.Setenv("LBA_TEST_CHROME_HOME", "")
	fake := t.TempDir()
	t.Setenv("HOME", fake)
	write(t, filepath.Join(fake, "docs", "note.txt"), "fake\n")
	return fixture{home: link, real: real, config: config, secrets: filepath.Join(link, "keys", "accounts.md")}
}

// setHome replaces home until the test ends.
func setHome(t *testing.T, fn func() (string, error)) {
	t.Helper()
	old := home
	home = fn
	t.Cleanup(func() { home = old })
}

// resolve returns path with its symbolic links resolved.
func resolve(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// write makes the folders of path and writes text to it.
func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// symlink makes a symbolic link to target in a new folder and returns its path.
func symlink(t *testing.T, target, name string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), name)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link
}

// wantErr fails unless Check of path gives exactly want, and its text holds no part of
// the path: no folder mark and not the base name.
func wantErr(t *testing.T, path, setting string, want error) {
	t.Helper()
	got, err := Check(path, setting)
	if err != want {
		t.Errorf("Check(%q) = %+v, %v, want %v", path, got, err, want)
		return
	}
	if text := err.Error(); strings.ContainsAny(text, "/~") || strings.Contains(text, filepath.Base(path)) {
		t.Errorf("Check(%q): error %q holds a part of the path", path, text)
	}
}

// wantChecked fails unless Check of path passes with want.
func wantChecked(t *testing.T, path, setting string, want Checked) {
	t.Helper()
	got, err := Check(path, setting)
	if err != nil || got != want {
		t.Errorf("Check(%q) = %+v, %v, want %+v, nil", path, got, err, want)
	}
}

func TestCheckBlocksEachRefusedPath(t *testing.T) {
	f := newFixture(t)
	secretsFile := write(t, f.secrets, "## example.com\n")
	key := write(t, filepath.Join(f.home, ".aws", "key"), "key\n")
	hard := filepath.Join(t.TempDir(), "hard.md")
	if err := os.Link(secretsFile, hard); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"case":                       filepath.Join(f.home, ".SSH", "id"),
		"cleaned":                    f.home + "/x/../.ssh/id",
		"tilde":                      "~/.ssh/lba-gate-absent",
		"resolved form":              filepath.Join(f.real, ".aws", "key"),
		"resolved form, absent":      filepath.Join(f.real, ".gnupg", "lba-absent"),
		"link into a refused folder": symlink(t, key, "link"),
		"config root of LBA_HOME":    filepath.Join(f.config, "lba-absent"),
		"accounts.md of LBA_HOME":    filepath.Join(f.config, "accounts.md"),
		"secrets_file":               f.secrets,
		"secrets_file resolved":      filepath.Join(f.real, "keys", "accounts.md"),
		"link to the secrets_file":   symlink(t, secretsFile, "alias.md"),
		"hard link":                  hard,
	}
	for _, root := range homeRoots {
		cases[root] = filepath.Join(f.home, root, "lba-absent")
	}
	// macOS names each folder of the data volume a second time under /System/Volumes/Data
	// (a firmlink, no symbolic link), so only the folder itself shows the refused folder.
	if data := "/System/Volumes/Data" + filepath.Join(f.real, ".aws", "key"); func() bool { _, err := os.Stat(data); return err == nil }() {
		cases["firmlink"] = data
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) { wantErr(t, path, f.secrets, ErrBlocked) })
	}
}

func TestCheckGoodFile(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.home, "docs", "note.txt"), noteText)
	note := Checked{Path: filepath.Join(f.real, "docs", "note.txt"), Shown: "~/docs/note.txt", Name: "note.txt", Size: 20}
	wantChecked(t, filepath.Join(f.home, "docs", "note.txt"), f.secrets, note)
	wantChecked(t, "~/docs/note.txt", f.secrets, note) // From home, not from $HOME.
	wantChecked(t, filepath.Join(f.real, "docs", "note.txt"), f.secrets, note)

	outside := resolve(t, write(t, filepath.Join(t.TempDir(), "report.pdf"), "%PDF"))
	wantChecked(t, outside, f.secrets, Checked{Path: outside, Shown: outside, Name: "report.pdf", Size: 4})

	link := symlink(t, outside, "alias.txt") // A link outside the roots gives its target.
	wantChecked(t, link, f.secrets, Checked{Path: outside, Shown: outside, Name: "report.pdf", Size: 4})

	write(t, filepath.Join(f.home, "empty.txt"), "")
	wantChecked(t, "~/empty.txt", f.secrets,
		Checked{Path: filepath.Join(f.real, "empty.txt"), Shown: "~/empty.txt", Name: "empty.txt", Size: 0})
}

func TestCheckBadArgs(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"rel/note.txt", "~", "~user/x", "", "./note.txt"} {
		wantErr(t, path, f.secrets, ErrBadPath)
	}
	if err := os.Mkdir(filepath.Join(f.home, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		f.home, "~/", "~/docs", filepath.Join(t.TempDir(), "lba-absent.txt"), fifo,
	} {
		wantErr(t, path, f.secrets, ErrNotFile)
	}
}

func TestCheckFailsClosed(t *testing.T) {
	f := newFixture(t)
	good := write(t, filepath.Join(t.TempDir(), "note.txt"), noteText)

	// A secrets_file that names no file leaves only that file out.
	if _, err := Check(good, "keys/accounts.md"); err != nil {
		t.Errorf("Check of a good file with a relative secrets_file: %v", err)
	}
	wantErr(t, filepath.Join(f.config, "accounts.md"), "keys/accounts.md", ErrBlocked)

	t.Run("relative LBA_HOME", func(t *testing.T) {
		t.Setenv("LBA_HOME", "lba")
		wantErr(t, good, f.secrets, ErrBlocked)
	})
	t.Run("home error", func(t *testing.T) {
		setHome(t, func() (string, error) { return "", errors.New("no such user") })
		wantErr(t, good, f.secrets, ErrBlocked)
		wantErr(t, "~/x", f.secrets, ErrBlocked)
	})
	t.Run("relative home", func(t *testing.T) {
		setHome(t, func() (string, error) { return "home", nil })
		wantErr(t, good, f.secrets, ErrBlocked)
	})
}

// TestHomeRootsMatchPaths ties the last three homeRoots to the defaults of package
// paths. It computes strings only and reads no file.
func TestHomeRootsMatchPaths(t *testing.T) {
	t.Setenv("LBA_HOME", "")
	t.Setenv("LBA_TEST_ROOT", "")
	t.Setenv("LBA_TEST_CHROME_HOME", "")
	h, err := paths.Home()
	if err != nil {
		t.Fatal(err)
	}
	dirs := []func() (string, error){paths.ConfigDir, paths.StateDir, paths.ChromeDataDir}
	last := homeRoots[len(homeRoots)-len(dirs):]
	for i, dir := range dirs {
		got, err := dir()
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(h, last[i]); got != want {
			t.Errorf("homeRoots entry %q gives %q, paths gives %q", last[i], want, got)
		}
	}
}
