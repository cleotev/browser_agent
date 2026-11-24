package safefile

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// writeFile writes text as f.md in a new folder with these modes, and returns the
// path.
func writeFile(t *testing.T, text string, dirMode, fileMode os.FileMode) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "lba")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "f.md")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	// Chmod, because the umask narrows the mode of a new file.
	if err := os.Chmod(path, fileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) }) // So TempDir can remove it.
	return path
}

// wantOpen fails unless Open gives want, and checks that a good open reads text.
func wantOpen(t *testing.T, path string, r Rule, want error) {
	t.Helper()
	f, fi, err := Open(path, r)
	if want == nil {
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil || string(data) != "text" || fi.Size() != 4 {
			t.Errorf("read %q, size %d, err %v", data, fi.Size(), err)
		}
		return
	}
	if err != want || f != nil || fi != nil {
		t.Errorf("open = %v, %v, %v, want %v", f, fi, err, want)
	}
}

func TestOpenModes(t *testing.T) {
	me := os.Geteuid()
	secrets := Rule{Owner: me, Mask: 0o077, DirOwner: true}
	policy := Rule{Owner: me, Mask: 0o022}
	for _, tt := range []struct {
		name              string
		rule              Rule
		dirMode, fileMode os.FileMode
		want              error
	}{
		{"0600 in 0700", secrets, 0o700, 0o600, nil},
		{"0400 in 0700", secrets, 0o700, 0o400, nil},
		{"0644 file", secrets, 0o700, 0o644, ErrUnsafe},
		{"0640 file", secrets, 0o700, 0o640, ErrUnsafe},
		{"0604 file", secrets, 0o700, 0o604, ErrUnsafe},
		{"0755 folder", secrets, 0o755, 0o600, ErrUnsafe},
		{"0710 folder", secrets, 0o710, 0o600, ErrUnsafe},
		{"0701 folder", secrets, 0o701, 0o600, ErrUnsafe},
		{"another owner", Rule{Owner: me + 1, Mask: 0o077}, 0o700, 0o600, ErrUnsafe},
		{"the policy rule takes 0644 in 0755", policy, 0o755, 0o644, nil},
		{"the policy rule refuses 0664", policy, 0o700, 0o664, ErrUnsafe},
		{"the policy rule refuses a 0770 folder", policy, 0o770, 0o600, ErrUnsafe},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wantOpen(t, writeFile(t, "text", tt.dirMode, tt.fileMode), tt.rule, tt.want)
		})
	}
}

func TestOpenNoRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with no mode bit")
	}
	wantOpen(t, writeFile(t, "text", 0o700, 0o000), Rule{Owner: os.Geteuid(), Mask: 0o077}, ErrUnsafe)
}

// TestOpenMissing: a missing file and a missing folder give fs.ErrNotExist, and the
// error names no path.
func TestOpenMissing(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{filepath.Join(dir, "f.md"), filepath.Join(dir, "no-folder", "f.md")} {
		for _, r := range []Rule{{Owner: os.Geteuid()}, {Owner: os.Geteuid(), NoLink: true}} {
			if _, _, err := Open(path, r); err != fs.ErrNotExist {
				t.Errorf("open %s with %+v: %v, want fs.ErrNotExist itself", path, r, err)
			}
		}
	}
}

func TestOpenNotAFile(t *testing.T) {
	dir := filepath.Dir(writeFile(t, "", 0o700, 0o600))
	wantOpen(t, dir, Rule{Owner: os.Geteuid()}, ErrUnsafe)
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	wantOpen(t, pipe, Rule{Owner: os.Geteuid()}, ErrUnsafe) // O_NONBLOCK: no wait for a writer.
}

// TestOpenLink: a link is followed, and the checks are on the file that it names.
// With NoLink a link is unsafe, also a link to a good file and a link to no file.
func TestOpenLink(t *testing.T) {
	me := os.Geteuid()
	target := writeFile(t, "text", 0o700, 0o600)
	dir := filepath.Dir(writeFile(t, "", 0o700, 0o600))
	link := filepath.Join(dir, "link.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	wantOpen(t, link, Rule{Owner: me, Mask: 0o077, DirOwner: true}, nil)
	wantOpen(t, link, Rule{Owner: me, Mask: 0o077, NoLink: true}, ErrUnsafe)
	dangling := filepath.Join(dir, "dangling.md")
	if err := os.Symlink(filepath.Join(dir, "no-file"), dangling); err != nil {
		t.Fatal(err)
	}
	wantOpen(t, dangling, Rule{Owner: me, NoLink: true}, ErrUnsafe)
	if err := os.Chmod(target, 0o644); err != nil {
		t.Fatal(err)
	}
	wantOpen(t, link, Rule{Owner: me, Mask: 0o077}, ErrUnsafe)
}

// TestOpenFolderOwner: with DirOwner the folder needs the owner too. The file passes
// here and the folder does not, because the folder check reads the faked owner.
// Without DirOwner the owner of the folder does not count.
func TestOpenFolderOwner(t *testing.T) {
	me := os.Geteuid()
	path := writeFile(t, "text", 0o700, 0o600)
	old := uidOfDir
	uidOfDir = func(fs.FileInfo) int { return me + 1 }
	t.Cleanup(func() { uidOfDir = old })
	wantOpen(t, path, Rule{Owner: me, Mask: 0o077, DirOwner: true}, ErrUnsafe)
	wantOpen(t, path, Rule{Owner: me, Mask: 0o077}, nil)
}
