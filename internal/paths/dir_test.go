package paths

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Every test that makes a folder works under t.TempDir. Its leaf folder is 0755 under a normal
// umask, so a test uses a child of it.

// wantMode fails the test unless path has these permission bits.
func wantMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Fatalf("%s has mode %04o, want %04o", path, got, want)
	}
}

// wantBadDir fails the test unless err wraps ErrBadDir and names path.
func wantBadDir(t *testing.T, err error, path string) {
	t.Helper()
	if !errors.Is(err, ErrBadDir) {
		t.Fatalf("got %v, want ErrBadDir", err)
	}
	wantNames(t, err, path)
}

// makeDir makes a child of a temporary folder with exactly this mode.
func makeDir(t *testing.T, mode fs.FileMode) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "x")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, mode); err != nil { // Chmod ignores the umask.
		t.Fatal(err)
	}
	return dir
}

func TestEnsureDirCreates(t *testing.T) {
	outer := filepath.Join(t.TempDir(), "x")
	inner := filepath.Join(outer, "y")
	if err := EnsureDir(inner); err != nil {
		t.Fatal(err)
	}
	wantMode(t, outer, 0o700)
	wantMode(t, inner, 0o700)
}

func TestEnsureDirExisting(t *testing.T) {
	dir := makeDir(t, 0o700)
	before, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureDir(dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("folder changed: %v, then %v", before, after)
	}
	wantMode(t, dir, 0o700)
}

func TestEnsureDirWrongMode(t *testing.T) {
	for _, mode := range []fs.FileMode{0o755, 0o750, 0o600} {
		t.Run(fmt.Sprintf("%04o", mode), func(t *testing.T) {
			dir := makeDir(t, mode)
			wantBadDir(t, EnsureDir(dir), dir)
			wantMode(t, dir, mode)
		})
	}
}

func TestEnsureDirOtherOwner(t *testing.T) {
	dir := makeDir(t, 0o700)
	other := os.Geteuid() + 1
	old := geteuid
	geteuid = func() int { return other }
	t.Cleanup(func() { geteuid = old })
	err := EnsureDir(dir)
	wantBadDir(t, err, dir)
	wantNames(t, err, fmt.Sprint(other))
}

func TestEnsureDirSymlink(t *testing.T) {
	target := makeDir(t, 0o700)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, link + "/"} {
		t.Run(path, func(t *testing.T) {
			wantBadDir(t, EnsureDir(path), path)
		})
	}
}

func TestEnsureDirDanglingSymlink(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(root, "missing"), link); err != nil {
		t.Fatal(err)
	}
	wantNames(t, EnsureDir(link), link)
	if _, err := os.Lstat(filepath.Join(root, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the link target exists: %v", err)
	}
}

func TestEnsureDirIsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wantNames(t, EnsureDir(path), path)
}

func TestEnsureDirEmptyPath(t *testing.T) {
	if err := EnsureDir(""); err == nil {
		t.Fatal("got no error for an empty path")
	}
}
