package repo

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeGoMod(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// T-R1
func TestRootFindsGoMod(t *testing.T) {
	t.Run("from this package", func(t *testing.T) {
		// These tests run from test/internal/repo.
		want, err := filepath.Abs(filepath.Join("..", "..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Root()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("Root = %q, want %q", got, want)
		}
	})
	t.Run("nearest go.mod wins", func(t *testing.T) {
		outer := t.TempDir()
		inner := filepath.Join(outer, "a")
		deep := filepath.Join(inner, "b", "c")
		if err := os.MkdirAll(deep, 0o755); err != nil {
			t.Fatal(err)
		}
		writeGoMod(t, outer)
		writeGoMod(t, inner)
		t.Chdir(deep)

		got, err := Root()
		if err != nil {
			t.Fatal(err)
		}
		if got != inner {
			t.Errorf("Root = %q, want %q", got, inner)
		}
	})
	t.Run("a directory named go.mod does not count", func(t *testing.T) {
		outer := t.TempDir()
		inner := filepath.Join(outer, "a")
		if err := os.MkdirAll(filepath.Join(inner, "go.mod"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeGoMod(t, outer)
		t.Chdir(inner)

		got, err := Root()
		if err != nil {
			t.Fatal(err)
		}
		if got != outer {
			t.Errorf("Root = %q, want %q", got, outer)
		}
	})
}

// T-R2
func TestRootOutsideRepoFails(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	got, err := Root()
	if err == nil {
		t.Fatalf("Root = %q, want an error", got)
	}
	if got != "" {
		t.Errorf("Root returned %q with the error", got)
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("error %q does not name %s", err, dir)
	}
}

func TestEnvWithout(t *testing.T) {
	t.Setenv("LBA_REPO_DROP", "a")
	t.Setenv("LBA_REPO_DROP_2", "b")
	t.Setenv("LBA_REPO_DROP_NOT", "c")
	t.Setenv("LBA_REPO_KEEP", "LBA_REPO_DROP=d")
	env := EnvWithout("LBA_REPO_DROP", "LBA_REPO_DROP_2")
	for _, kv := range []string{"LBA_REPO_DROP=a", "LBA_REPO_DROP_2=b"} {
		if slices.Contains(env, kv) {
			t.Errorf("env has %s", kv)
		}
	}
	for _, kv := range []string{"LBA_REPO_DROP_NOT=c", "LBA_REPO_KEEP=LBA_REPO_DROP=d"} {
		if !slices.Contains(env, kv) {
			t.Errorf("env lost %s", kv)
		}
	}
	if got := len(EnvWithout()); got != len(os.Environ()) {
		t.Errorf("with no names: %d variables, want %d", got, len(os.Environ()))
	}
}

// T-R3
func TestBuildBadPackageFails(t *testing.T) {
	dir := t.TempDir()
	const pkg = "./test/no_such_package"

	got, err := Build(dir, pkg)
	if err == nil {
		t.Fatalf("Build = %q, want an error", got)
	}
	if got != "" {
		t.Errorf("Build returned %q with the error", got)
	}
	// "directory not found" comes from the go output, not from this package.
	if !strings.Contains(err.Error(), "directory not found") {
		t.Errorf("error has no go output: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("failed build left %d entries in %s", len(entries), dir)
	}
}

func TestBuildMakesBinary(t *testing.T) {
	// The caller's value must lose to the fixed one.
	t.Setenv("CGO_ENABLED", "1")

	// A relative dir means the caller's working directory, not the root.
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(cwd, dir)
	if err != nil {
		t.Fatal(err)
	}

	bin, err := Build(rel, "./cmd/lba")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "lba"); bin != want {
		t.Errorf("Build = %q, want %q", bin, want)
	}
	info, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o100 == 0 {
		t.Errorf("%s has mode %v, want executable", bin, info.Mode())
	}
	out, err := exec.Command("go", "version", "-m", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("go version -m: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "CGO_ENABLED=0") {
		t.Errorf("build settings have no CGO_ENABLED=0:\n%s", out)
	}
}

// writeTagModule makes a module with one program that prints which tag file it
// was built from, and moves into it. GOFLAGS is cleared, so a -tags value from
// the caller cannot change the result.
func writeTagModule(t *testing.T) {
	t.Helper()
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	writeGoMod(t, dir)
	prog := filepath.Join(dir, "prog")
	if err := os.Mkdir(prog, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{
		"tagged.go": "//go:build lbatest\n\npackage main\n\nfunc main() { println(\"tagged\") }\n",
		"plain.go":  "//go:build !lbatest\n\npackage main\n\nfunc main() { println(\"plain\") }\n",
	} {
		if err := os.WriteFile(filepath.Join(prog, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
}

func runBuilt(t *testing.T, bin string) string {
	t.Helper()
	out, err := exec.Command(bin).CombinedOutput() // println writes to stderr.
	if err != nil {
		t.Fatalf("%s: %v\n%s", bin, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestBuildWithTag(t *testing.T) {
	writeTagModule(t)
	bin, err := Build(t.TempDir(), "./prog", "lbatest")
	if err != nil {
		t.Fatal(err)
	}
	if got := runBuilt(t, bin); got != "tagged" {
		t.Errorf("program printed %q, want tagged", got)
	}
}

func TestBuildManyTags(t *testing.T) {
	writeTagModule(t)
	bin, err := Build(t.TempDir(), "./prog", "other", "lbatest")
	if err != nil {
		t.Fatal(err)
	}
	if got := runBuilt(t, bin); got != "tagged" {
		t.Errorf("program printed %q, want tagged", got)
	}
}

func TestBuildNoTagUnchanged(t *testing.T) {
	writeTagModule(t)
	bin, err := Build(t.TempDir(), "./prog")
	if err != nil {
		t.Fatal(err)
	}
	if got := runBuilt(t, bin); got != "plain" {
		t.Errorf("program printed %q, want plain", got)
	}
}

// A package with only tagged files fails with no tag and builds with the tag.
func TestBuildTaggedOnlyPackage(t *testing.T) {
	writeTagModule(t)
	if err := os.Remove(filepath.Join("prog", "plain.go")); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if got, err := Build(dir, "./prog"); err == nil {
		t.Fatalf("Build with no tag = %q, want an error", got)
	}
	if _, err := Build(dir, "./prog", "lbatest"); err != nil {
		t.Fatal(err)
	}
}
