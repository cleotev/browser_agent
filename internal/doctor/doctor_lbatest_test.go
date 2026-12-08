//go:build lbatest

package doctor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shortRoot returns a new, empty test root with a short path (the short-root rule of
// paths.SocketPath), and sets the scratch variables to it.
func shortRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "lba")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("LBA_TEST_ROOT", root)
	t.Setenv("LBA_TEST_CHROME_HOME", "")
	t.Setenv("LBA_HOME", "")
	return root
}

// runLines runs Run and returns its output and its exit code.
func runLines(t *testing.T) (string, int) {
	t.Helper()
	var out bytes.Buffer
	code := Run(&out)
	return out.String(), code
}

// TestRunReadsOnly: a run under an empty test root prints the thirteen checks, finds
// no registration file, and leaves the root empty (spec 17.6, S9).
func TestRunReadsOnly(t *testing.T) {
	root := shortRoot(t)
	out, code := runLines(t)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	wantNames(t, strings.Split(strings.TrimSuffix(out, "\n"), "\n"))
	for _, line := range []string{
		"note chrome: Google Chrome is installed, and its version cannot be read\n",
		"fault registration: no file at " + filepath.Join(root, "chrome", "NativeMessagingHosts", "lba.host.json") + "\n  fix: Run `lba register`.\n",
		"note profiles: no file at " + filepath.Join(root, "chrome", "Local State") + ". Chrome makes it at its first start.\n",
		"note state folder: " + filepath.Join(root, "state") + " does not exist yet. The first MCP client session makes it.\n",
		"note config folder: " + filepath.Join(root, "config") + " does not exist. LBA uses its defaults.\n",
		"note secrets file: no file at " + filepath.Join(root, "config", "accounts.md") + "\n",
		"ok organization policy: no file\n",
		guideLine + "\n",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("output has no %q:\n%s", line, out)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Errorf("the root holds %v, %v after the run, want nothing", entries, err)
	}
}

// TestRunSocketPath: a root that makes the socket path of a pid with five digits 104
// bytes gives the fault, and 103 bytes passes. The root does not exist: the run makes
// nothing.
func TestRunSocketPath(t *testing.T) {
	base := shortRoot(t)
	for _, tt := range []struct {
		size int
		want string
	}{
		{104, "fault socket path: the socket path has 104 bytes, and the limit is 103\n  fix: The path of the home folder is too long for LBA. Use a user account with a shorter home folder path.\n"},
		{103, "ok socket path: 103 of 103 bytes\n"},
	} {
		// The socket path is <root>/state/sock/99999.sock: the root and 22 bytes.
		root := base + "/" + strings.Repeat("r", tt.size-22-len(base)-1)
		t.Setenv("LBA_TEST_ROOT", root)
		if out, _ := runLines(t); !strings.Contains(out, tt.want) {
			t.Errorf("%d bytes: output has no %q:\n%s", tt.size, tt.want, out)
		}
		if _, err := os.Lstat(root); !os.IsNotExist(err) {
			t.Errorf("%d bytes: the run made %s: %v", tt.size, root, err)
		}
	}
}
