package secrets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanFixesClean(t *testing.T) {
	const valid = "# LBA accounts\n\n## example.com\n- **Username:** ada\n- **Password:** S3cret-7f3a\n"
	plan := planFixes([]byte(valid))
	if len(plan.Changes) != 0 || len(plan.Issues) != 0 || len(plan.Remaining) != 0 {
		t.Fatalf("planFixes(valid) = %+v, want clean", plan)
	}
	if string(plan.Fixed) != valid {
		t.Errorf("Fixed changed clean content:\ngot:  %q\nwant: %q", plan.Fixed, valid)
	}
}

func TestPlanFixesRewritesAndMasksSecrets(t *testing.T) {
	const broken = "\xef\xbb\xbf# LBA accounts\r\n" +
		"##example.com\r\n" +
		"- **Password**: S3cret-One\r\n" +
		"  - **Username:** alice-two\r\n" +
		"-**PIN:** 9988\r\n" +
		"* **Token:** tok-four\r\n" +
		"- API Key: key-five\r\n" +
		"- *Recovery:* rec-six\r\n" +
		"- **Code** code-seven\r\n" +
		"  ## sub.example.com\r\n" +
		"  * **Password**: S3cret-Eight\r\n" +
		"## bücher.example\r\n" +
		"- **Empty:**\r\n"

	plan := planFixes([]byte(broken))
	if len(plan.Changes) != 10 {
		t.Fatalf("got %d changes, want 10:\n%+v", len(plan.Changes), plan.Changes)
	}
	// Remaining issues should only be the 2 manual-only ones (non-ASCII heading, empty value).
	if len(plan.Remaining) != 2 || plan.Remaining[0].Line != 12 || plan.Remaining[1].Line != 13 {
		t.Fatalf("Remaining = %+v, want lines 12 and 13", plan.Remaining)
	}

	// Security invariant: NO secret value appears in any Before, After, Reason, or Issue.
	secretValues := []string{
		"S3cret-One", "alice-two", "9988", "tok-four", "key-five", "rec-six", "code-seven", "S3cret-Eight",
	}
	for _, ch := range plan.Changes {
		for _, v := range secretValues {
			if strings.Contains(ch.Before, v) || strings.Contains(ch.After, v) || strings.Contains(ch.Reason, v) {
				t.Errorf("fix on line %d leaked %q: %+v", ch.Line, v, ch)
			}
		}
	}

	// BOM and CRLF preserved.
	if !strings.HasPrefix(string(plan.Fixed), byteOrderMark) {
		t.Errorf("BOM lost in Fixed")
	}
	if !strings.Contains(string(plan.Fixed), "\r\n") {
		t.Errorf("CRLF lost in Fixed")
	}

	// Fixed content parses cleanly and resolves every fixed secret via Lookup.
	path := writeSecrets(t, string(plan.Fixed), 0o700, 0o600)
	wantLookup(t, path, "example.com", "example.com", "Password", "S3cret-One", nil)
	wantLookup(t, path, "example.com", "example.com", "Username", "alice-two", nil)
	wantLookup(t, path, "example.com", "example.com", "PIN", "9988", nil)
	wantLookup(t, path, "example.com", "example.com", "Token", "tok-four", nil)
	wantLookup(t, path, "example.com", "example.com", "API Key", "key-five", nil)
	wantLookup(t, path, "example.com", "example.com", "Recovery", "rec-six", nil)
	wantLookup(t, path, "example.com", "example.com", "Code", "code-seven", nil)
	wantLookup(t, path, "sub.example.com", "sub.example.com", "Password", "S3cret-Eight", nil)

	// Idempotent: planning fixes a second time finds 0 changes.
	second := planFixes(plan.Fixed)
	if len(second.Changes) != 0 {
		t.Errorf("second planFixes had %d changes: %+v", len(second.Changes), second.Changes)
	}
}

func TestApplyFixesAtomicModeAndSymlink(t *testing.T) {
	// Regular file: rewrites atomically, preserves mode 0600.
	path := writeSecrets(t, "## example.com\n- **Password**: MyPass-123\n", 0o700, 0o600)
	plan, err := ApplyFixes(path)
	if err != nil {
		t.Fatalf("ApplyFixes: %v", err)
	}
	if len(plan.Changes) != 1 {
		t.Fatalf("changes = %+v, want 1", plan.Changes)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %04o, want 0600", info.Mode().Perm())
	}
	wantLookup(t, path, "example.com", "example.com", "Password", "MyPass-123", nil)

	// Symlink: rewrites target and keeps the symlink intact.
	target := writeSecrets(t, "## example.com\n- **Password**: LinkPass-456\n", 0o700, 0o600)
	linkDir := filepath.Join(t.TempDir(), "cfg")
	if err := os.Mkdir(linkDir, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(linkDir, "accounts.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyFixes(link); err != nil {
		t.Fatalf("ApplyFixes(link): %v", err)
	}
	linfo, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if linfo.Mode()&os.ModeSymlink == 0 {
		t.Errorf("symlink was replaced with a regular file")
	}
	wantLookup(t, link, "example.com", "example.com", "Password", "LinkPass-456", nil)

	// Unsafe file: refused with ErrUnsafe and untouched.
	unsafe := writeSecrets(t, "## example.com\n- **Password**: Nope\n", 0o700, 0o644)
	if _, err := ApplyFixes(unsafe); err != ErrUnsafe {
		t.Errorf("ApplyFixes(0644) = %v, want ErrUnsafe", err)
	}
}
