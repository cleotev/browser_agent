package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/paths"
)

// The test value and the sample file of issue 258. No real secret is in a test.
const (
	testValue  = "S3cret-7f3a"
	sampleFile = "## www.example.com\n- **Password:** " + testValue + "\n- **User name:** alice\n"
)

// writeSecrets writes text as accounts.md in a new folder with these modes, and
// returns the path.
func writeSecrets(t *testing.T, text string, dirMode, fileMode os.FileMode) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "lba")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "accounts.md")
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

// wantLookup fails unless the lookup gives value and err.
func wantLookup(t *testing.T, path, top, frame, field, value string, err error) {
	t.Helper()
	got, gotErr := Lookup(path, top, frame, field)
	if got != value || gotErr != err {
		t.Errorf("Lookup(%s, %s, %s) = %q, %v, want %q, %v", top, frame, field, got, gotErr, value, err)
	}
}

func TestLookupSample(t *testing.T) {
	path := writeSecrets(t, sampleFile, 0o700, 0o600)
	wantLookup(t, path, "example.com", "example.com", "Password", testValue, nil)
	wantLookup(t, path, "example.com", "example.com", "PASSWORD", testValue, nil)
	wantLookup(t, path, "example.com", "example.com", "user name", "alice", nil)
}

// TestLookupRules has one case for each rule of A7, and the case of a section that
// matches the site with no such key while another section has the key.
func TestLookupRules(t *testing.T) {
	const file = "## a.example\n- **Password:** value-a\n" +
		"## b.example\n- **User name:** bob\n" +
		"## c.example\n- **Pin:** 123456\n"
	path := writeSecrets(t, file, 0o700, 0o600)
	for _, tt := range []struct {
		name, top, frame, field, value string
		err                            error
	}{
		{"the frame on another site", "a.example", "evil.example", "Password", "", ErrMismatch},
		{"the value", "a.example", "a.example", "Password", "value-a", nil},
		{"a site with no section while another section has the key", "evil.example", "evil.example", "Password", "", ErrMismatch},
		{"a key that no section has", "a.example", "a.example", "Token", "", ErrNotFound},
		{"a site with no section and a key that no section has", "evil.example", "evil.example", "Token", "", ErrNotFound},
		{"a section of the site with no such key while another section has it", "b.example", "b.example", "Password", "", ErrNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wantLookup(t, path, tt.top, tt.frame, tt.field, tt.value, tt.err)
		})
	}
}

// TestLookupFirstMatch: the first section of the site with a value wins, an empty
// value is no value, and the first entry of a key in a section wins.
func TestLookupFirstMatch(t *testing.T) {
	const file = "## example.com\n- **Password:**\n- **Password:** late\n" +
		"## www.example.com\n- **Password:** first\n" +
		"## login.example.com\n- **Password:** second\n"
	wantLookup(t, writeSecrets(t, file, 0o700, 0o600), "example.com", "example.com", "Password", "first", nil)

	const empty = "## example.com\n- **Password:**\n## other.example\n- **Password:** x\n"
	wantLookup(t, writeSecrets(t, empty, 0o700, 0o600), "example.com", "example.com", "Password", "", ErrNotFound)
}

// TestLookupFieldSpaces: a field with spaces at its ends matches the key of the file,
// which loses them too.
func TestLookupFieldSpaces(t *testing.T) {
	path := writeSecrets(t, sampleFile, 0o700, 0o600)
	wantLookup(t, path, "example.com", "example.com", " Password ", testValue, nil)
}

// TestLookupNotASCIIHeading: a heading that is not ASCII matches no site, also not
// its xn-- form, and it counts as another section for the mismatch (ruling R4).
func TestLookupNotASCIIHeading(t *testing.T) {
	path := writeSecrets(t, "## bücher.example\n- **Password:** x-value\n", 0o700, 0o600)
	wantLookup(t, path, "xn--bcher-kva.example", "xn--bcher-kva.example", "Password", "", ErrMismatch)
	path = writeSecrets(t, "## xn--bcher-kva.example\n- **Password:** x-value\n", 0o700, 0o600)
	wantLookup(t, path, "xn--bcher-kva.example", "xn--bcher-kva.example", "Password", "x-value", nil)
}

// TestLookupChecks: a loose file or folder, or a file of another owner, gives
// ErrUnsafe, and a missing file gives ErrNotFound.
func TestLookupChecks(t *testing.T) {
	me := os.Geteuid()
	for _, tt := range []struct {
		name              string
		dirMode, fileMode os.FileMode
		uid               int
		err               error
	}{
		{"mode 0600 in 0700", 0o700, 0o600, me, nil},
		{"mode 0644", 0o700, 0o644, me, ErrUnsafe},
		{"mode 0640", 0o700, 0o640, me, ErrUnsafe},
		{"mode 0604", 0o700, 0o604, me, ErrUnsafe},
		{"a folder with mode 0755", 0o755, 0o600, me, ErrUnsafe},
		{"a folder with mode 0750", 0o750, 0o600, me, ErrUnsafe},
		{"a file of another owner", 0o700, 0o600, me + 1, ErrUnsafe},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setUID(t, tt.uid)
			value := ""
			if tt.err == nil {
				value = testValue
			}
			wantLookup(t, writeSecrets(t, sampleFile, tt.dirMode, tt.fileMode), "example.com", "example.com", "Password", value, tt.err)
		})
	}
	wantLookup(t, filepath.Join(t.TempDir(), "accounts.md"), "example.com", "example.com", "Password", "", ErrNotFound)
	wantLookup(t, filepath.Join(t.TempDir(), "no-folder", "accounts.md"), "example.com", "example.com", "Password", "", ErrNotFound)
}

// TestLookupFrameFirst: the frame rule comes before the path and the file, so a
// frame on another site gets the mismatch with no file, with a loose file, and with
// a relative setting (spec 17.4, Secrets, item 5: "Else a missing file ... gives
// secret_not_found").
func TestLookupFrameFirst(t *testing.T) {
	wantLookup(t, filepath.Join(t.TempDir(), "accounts.md"), "example.com", "evil.example", "Password", "", ErrMismatch)
	wantLookup(t, writeSecrets(t, sampleFile, 0o700, 0o644), "example.com", "evil.example", "Password", "", ErrMismatch)
	wantLookup(t, "lba/accounts.md", "example.com", "evil.example", "Password", "", ErrMismatch)
	wantLookup(t, "lba/accounts.md", "example.com", "example.com", "Password", "", ErrUnsafe)
}

// TestLookupEachCall: the file is read at each call, so a chmod between two calls
// counts for the second.
func TestLookupEachCall(t *testing.T) {
	path := writeSecrets(t, sampleFile, 0o700, 0o600)
	wantLookup(t, path, "example.com", "example.com", "Password", testValue, nil)
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	wantLookup(t, path, "example.com", "example.com", "Password", "", ErrUnsafe)
}

// TestLookupFollowsLink: the file can be a link, and the checks are on the file that
// it names.
func TestLookupFollowsLink(t *testing.T) {
	target := writeSecrets(t, sampleFile, 0o700, 0o600)
	link := filepath.Join(filepath.Dir(writeSecrets(t, "", 0o700, 0o600)), "link.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	wantLookup(t, link, "example.com", "example.com", "Password", testValue, nil)
	if err := os.Chmod(target, 0o640); err != nil {
		t.Fatal(err)
	}
	wantLookup(t, link, "example.com", "example.com", "Password", "", ErrUnsafe)
}

// TestErrorsHoldNoFileText: no error names a path, a file name, a heading, or a value.
func TestErrorsHoldNoFileText(t *testing.T) {
	for _, err := range []error{ErrUnsafe, ErrNotFound, ErrMismatch} {
		for _, bad := range []string{"/", "accounts", ".md", "example", testValue} {
			if strings.Contains(err.Error(), bad) {
				t.Errorf("%q holds %q", err, bad)
			}
		}
	}
}

func TestPath(t *testing.T) {
	const fakeHome = "/lba-fake-home"
	setHome(t, fakeHome, nil)
	t.Setenv("LBA_TEST_ROOT", "") // A test build moves the config folder into a test root.
	t.Setenv("LBA_HOME", "/lba-config")
	for _, tt := range []struct {
		setting, want string
		err           error
	}{
		{"", "/lba-config/accounts.md", nil},
		{"/x/accounts.md", "/x/accounts.md", nil},
		{"/x/../y/accounts.md", "/y/accounts.md", nil},
		{"~/x/accounts.md", fakeHome + "/x/accounts.md", nil},
		{"x/accounts.md", "", ErrUnsafe},
		{"./accounts.md", "", ErrUnsafe},
		{"~", "", ErrUnsafe},
		{"~x/accounts.md", "", ErrUnsafe},
		{"~user/accounts.md", "", ErrUnsafe},
	} {
		got, err := Path(tt.setting)
		if got != tt.want || err != tt.err {
			t.Errorf("Path(%q) = %q, %v, want %q, %v", tt.setting, got, err, tt.want, tt.err)
		}
	}
}

func TestPathErrors(t *testing.T) {
	setHome(t, "", errors.New("no user"))
	if _, err := Path("~/accounts.md"); err != ErrUnsafe {
		t.Errorf("a failed home gave %v", err)
	}
	t.Setenv("LBA_TEST_ROOT", "")
	t.Setenv("LBA_HOME", "relative")
	if _, err := Path(""); err != ErrUnsafe {
		t.Errorf("a relative LBA_HOME gave %v", err)
	}
}

// TestPathTilde: "~/x/accounts.md" reads the file under the home of paths.Home.
func TestPathTilde(t *testing.T) {
	path := writeSecrets(t, sampleFile, 0o700, 0o600)
	h := filepath.Dir(filepath.Dir(path))
	setHome(t, h, nil)
	got, err := Path("~/lba/accounts.md")
	if err != nil || got != path {
		t.Fatalf("Path = %q, %v, want %q", got, err, path)
	}
	wantLookup(t, "~/lba/accounts.md", "example.com", "example.com", "Password", testValue, nil)
}

// TestPathTildeNotHOME: with the real seam, "~/" is the home of paths.Home, never
// $HOME, which a client can set.
func TestPathTildeNotHOME(t *testing.T) {
	real, err := paths.Home()
	if err != nil {
		t.Skip(err)
	}
	t.Setenv("HOME", "/lba-fake-home")
	got, err := Path("~/x/accounts.md")
	if err != nil || got != filepath.Join(real, "x", "accounts.md") {
		t.Errorf("Path = %q, %v, want under %q", got, err, real)
	}
}

// setUID sets the owner seam for one test.
func setUID(t *testing.T, uid int) {
	t.Helper()
	old := geteuid
	geteuid = func() int { return uid }
	t.Cleanup(func() { geteuid = old })
}

// setHome sets the home seam for one test.
func setHome(t *testing.T, dir string, err error) {
	t.Helper()
	old := home
	home = func() (string, error) { return dir, err }
	t.Cleanup(func() { home = old })
}
