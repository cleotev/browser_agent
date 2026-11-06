package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/test/fakechrome"
)

// errChromeGuard is the end of a start outside the test root.
var errChromeGuard = errors.New("daemon test: the Chrome binary is outside the test root")

// The guard state. guardProcs holds each process that the guard let start.
var (
	guardHits  atomic.Int64
	guardMu    sync.Mutex
	guardProcs []*launch.Process
)

// init wraps startChrome, so no test of this package can run the real Chrome,
// tagged or not, whatever it does later. A start outside the root returns an error
// and runs nothing. The tagged TestMain fails the run on any such start.
func init() {
	start := startChrome
	startChrome = func(binary, dir string) (*launch.Process, error) {
		if !underTestRoot(binary) {
			guardHits.Add(1)
			fmt.Fprintf(os.Stderr, "the Chrome guard refused %q\n", binary)
			return nil, errChromeGuard
		}
		p, err := start(binary, dir)
		if err == nil {
			guardMu.Lock()
			guardProcs = append(guardProcs, p)
			guardMu.Unlock()
		}
		return p, err
	}
}

// guardCount returns the number of processes that the guard let start.
func guardCount() int {
	guardMu.Lock()
	defer guardMu.Unlock()
	return len(guardProcs)
}

// underTestRoot reports whether path is below the current LBA_TEST_ROOT.
func underTestRoot(path string) bool {
	root := os.Getenv("LBA_TEST_ROOT")
	return root != "" && strings.HasPrefix(filepath.Clean(path), filepath.Clean(root)+"/")
}

// TestChromeGuardRefusesOutsideRoot starts a missing path and a script outside the
// root. It never passes the real path. The script logs a run if it starts, so a
// refusal shows as no log.
func TestChromeGuardRefusesOutsideRoot(t *testing.T) {
	outside := t.TempDir()
	script := filepath.Join(outside, "bin", "chrome")
	fakechrome.Write(t, script, fakechrome.Exit(0))
	t.Setenv("LBA_TEST_ROOT", t.TempDir())
	t.Setenv("LBA_TEST_CHROME_HOME", "")

	before := guardHits.Load()
	t.Cleanup(func() { guardHits.Store(before) }) // These two refusals are expected.
	for _, path := range []string{filepath.Join(outside, "missing"), script} {
		if p, err := startChrome(path, "Default"); !errors.Is(err, errChromeGuard) || p != nil {
			t.Errorf("start %q: process %v, error %v", path, p, err)
		}
	}
	if got := guardHits.Load() - before; got != 2 {
		t.Errorf("%d refusals, want 2", got)
	}
	if runs := fakechrome.Runs(t, filepath.Dir(script)); len(runs) != 0 {
		t.Errorf("runs %+v, want none", runs)
	}
}

// TestChromeGuardNoRoot refuses everything when no test root is set.
func TestChromeGuardNoRoot(t *testing.T) {
	t.Setenv("LBA_TEST_ROOT", "")
	if underTestRoot("/tmp/x/chrome") {
		t.Error("a path passed with no root")
	}
}
