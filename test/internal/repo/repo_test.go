package repo

import (
	"os"
	"os/exec"
	"path/filepath"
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
