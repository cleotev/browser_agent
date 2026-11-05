//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cleotev/browser_agent/internal/paths"
)

// BaseDir returns the folder of all scratch runs. Its length matters: the socket
// path limit applies below it.
func BaseDir() string { return filepath.Join(os.TempDir(), "lba-gate") }

// PrepareOptions are the folders of a run. An empty value takes the default under
// BaseDir. Out also takes LBA_GATE_OUT.
type PrepareOptions struct {
	Home, Root, Out string
}

// Resolve fills the defaults of o.
func (o PrepareOptions) Resolve() PrepareOptions {
	base := BaseDir()
	if o.Home == "" {
		o.Home = filepath.Join(base, "home")
	}
	if o.Root == "" {
		o.Root = filepath.Join(base, "root")
	}
	if o.Out == "" {
		o.Out = os.Getenv(EnvOut)
	}
	if o.Out == "" {
		o.Out = filepath.Join(base, "out")
	}
	return o
}

// Prepare makes a clean scratch run with the output folder out. It stops what an
// old run left before it lists the real pids, or a leftover would land in that
// list and later look like a real Chrome that went away.
func (h *Harness) Prepare(out string) error {
	if err := h.checkPrepare(out); err != nil {
		return err
	}
	if err := h.clearLeftovers(); err != nil {
		return err
	}
	if err := h.moveAside(); err != nil {
		return err
	}
	if err := h.makeFolders(out); err != nil {
		return err
	}
	pids, err := h.Lister()
	if err != nil {
		return err
	}
	return writePids(h.L.RealBefore(), pids)
}

// checkPrepare refuses bad paths before anything changes.
func (h *Harness) checkPrepare(out string) error {
	if err := CheckHome(h.L.Home); err != nil {
		return err
	}
	if !filepath.IsAbs(h.L.Root) {
		return fmt.Errorf("scratch: root %q is not an absolute path", h.L.Root)
	}
	if err := checkRootLength(h.L.Root); err != nil {
		return err
	}
	if !filepath.IsAbs(out) {
		return fmt.Errorf("scratch: out %q is not an absolute path", out)
	}
	if inside(out, h.L.Home) {
		return fmt.Errorf("scratch: out %s is inside the scratch home, which a pass removes", out)
	}
	if inside(out, h.L.Root) {
		return fmt.Errorf("scratch: out %s is inside the scratch root, which a pass removes", out)
	}
	if repo := repoAbove(out); repo != "" {
		return fmt.Errorf("scratch: out %s is inside the repository %s", out, repo)
	}
	for _, dir := range []struct{ path, marker string }{
		{h.L.Home, h.L.homeMarker()}, {h.L.Root, h.L.rootMarker()},
	} {
		if !isEmptyOrMissing(dir.path) && !isMarked(dir.marker) {
			return fmt.Errorf("scratch: %s is not empty and has no marker, it stays", dir.path)
		}
	}
	return nil
}

// checkRootLength applies the socket path limit of internal/paths, which reads the
// root from the environment.
func checkRootLength(root string) error {
	old, had := os.LookupEnv(EnvRoot)
	defer func() {
		if had {
			os.Setenv(EnvRoot, old)
		} else {
			os.Unsetenv(EnvRoot)
		}
	}()
	if err := os.Setenv(EnvRoot, root); err != nil {
		return fmt.Errorf("scratch: set %s: %w", EnvRoot, err)
	}
	if _, err := paths.SocketPath(99999); err != nil {
		if errors.Is(err, paths.ErrSocketPathLong) {
			return fmt.Errorf("scratch: root %s is too long for the daemon sockets: %w", root, err)
		}
		return err
	}
	return nil
}

// repoAbove returns the nearest folder at or above path with go.mod or .git, or "".
// The search starts from path, so it also holds when the working folder is elsewhere.
func repoAbove(path string) string {
	for dir := canonical(path); ; {
		for _, name := range []string{"go.mod", ".git"} {
			if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func isEmptyOrMissing(dir string) bool {
	entries, err := os.ReadDir(dir)
	return errors.Is(err, fs.ErrNotExist) || (err == nil && len(entries) == 0)
}

// clearLeftovers stops the recorded pids of an old run and refuses a live lock that
// no record names.
func (h *Harness) clearLeftovers() error {
	if err := h.stopSettled(everyRecord); err != nil {
		return err
	}
	if pid, err := h.LockPID(); err == nil {
		return fmt.Errorf("scratch: pid %d holds the scratch lock and has no record, stop it by pid", pid)
	}
	return nil
}

// moveAside moves an old marked home and root to failed-<stamp>, so the run starts
// clean and the evidence stays.
func (h *Harness) moveAside() error {
	var failed string
	for _, dir := range []struct{ path, name, marker string }{
		{h.L.Home, "home", h.L.homeMarker()}, {h.L.Root, "root", h.L.rootMarker()},
	} {
		if !isMarked(dir.marker) {
			continue
		}
		if failed == "" {
			var err error
			if failed, err = h.failedDir(); err != nil {
				return err
			}
		}
		if err := os.Rename(dir.path, filepath.Join(failed, dir.name)); err != nil {
			return fmt.Errorf("scratch: move %s aside: %w", dir.path, err)
		}
		h.logf("moved %s to %s", dir.path, failed)
	}
	return nil
}

// failedDir makes a new failed-<stamp> folder beside the home.
func (h *Harness) failedDir() (string, error) {
	base := filepath.Join(filepath.Dir(h.L.Home), "failed-"+h.Clock.Now().UTC().Format("20060102T150405Z"))
	dir := base
	for i := 2; ; i++ {
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("scratch: make %s: %w", dir, err)
		}
		dir = fmt.Sprintf("%s-%d", base, i)
	}
}

// makeFolders makes the scratch folders. The output folder may come from outside,
// so it gets no mode check.
func (h *Harness) makeFolders(out string) error {
	for _, dir := range []string{h.L.Home, h.L.Gate(), h.L.Root} {
		if err := paths.EnsureDir(dir); err != nil {
			return err
		}
	}
	if err := writeMarker(h.L.homeMarker()); err != nil {
		return fmt.Errorf("scratch: home marker: %w", err)
	}
	if err := writeMarker(h.L.rootMarker()); err != nil {
		return fmt.Errorf("scratch: root marker: %w", err)
	}
	if err := os.MkdirAll(h.L.Data(), 0o700); err != nil {
		return fmt.Errorf("scratch: data folder: %w", err)
	}
	// With this file Chrome shows no first-run dialog, and it needs no flag.
	if err := os.WriteFile(filepath.Join(h.L.Data(), "First Run"), nil, 0o600); err != nil {
		return fmt.Errorf("scratch: first-run file: %w", err)
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		return fmt.Errorf("scratch: out folder: %w", err)
	}
	return nil
}

// ExportLines returns the lines for eval "$(scratch prepare)". Each value is
// single-quoted, so a space or a quote in a path stays literal.
func ExportLines(l Layout, out string) string {
	var b strings.Builder
	for _, kv := range [][2]string{{EnvHome, l.Home}, {EnvRoot, l.Root}, {EnvOut, out}} {
		fmt.Fprintf(&b, "export %s=%s\n", kv[0], shellQuote(kv[1]))
	}
	return b.String()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
