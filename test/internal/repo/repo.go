// Package repo finds the repository root and builds its programs for the tools
// under test/. The server binary links this package, so it must not import
// testing.
package repo

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Root walks up from the working directory to the first directory with a go.mod
// file, the same search that the go command makes. It returns an error if no
// directory on the way has one.
func Root() (string, error) {
	start, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("repo: working directory: %w", err)
	}
	for dir := start; ; {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !info.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("repo: no go.mod in %s or above it", start)
		}
		dir = parent
	}
}

// EnvWithout returns the environment of this process with no variable in names.
func EnvWithout(names ...string) []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(names, name)
	})
}

// Build compiles pkg ("./test/fakeserver") from the root into dir with
// CGO_ENABLED=0 and returns the absolute binary path. The binary takes the last
// element of pkg as its name. pkg must be a main package: for any other package,
// go build writes an archive and reports success. tags are build tags, such as
// "lbatest". With no tags the go command gets no -tags flag. A failed build
// returns the go output in the error.
func Build(dir, pkg string, tags ...string) (string, error) {
	root, err := Root()
	if err != nil {
		return "", err
	}
	// The go command runs in root, so a relative dir must not reach it.
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("repo: build %s: %w", pkg, err)
	}
	bin := filepath.Join(dir, path.Base(pkg))

	args := []string{"build"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	cmd := exec.Command("go", append(args, "-o", bin, pkg)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("repo: build %s: %w\n%s", pkg, err, out)
	}
	return bin, nil
}
