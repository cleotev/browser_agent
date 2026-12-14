package secrets

import (
	"slices"
	"strings"
	"testing"
)

func TestLintClean(t *testing.T) {
	const valid = "\xef\xbb\xbf# LBA accounts\n" +
		"\n" +
		"Notes or plain prose lines are allowed.\n" +
		"\n" +
		"## example.com\r\n" +
		"- **Username:** ada\r\n" +
		"- **Password:** S3cret-7f3a\r\n" +
		"- **User_Code-2:** 123456\n" +
		"\n" +
		"## https://sub.example.com/login\n" +
		"- **Password:** other:value **ok**\n" +
		"\n" +
		"## localhost:8765\n" +
		"- **Token:** abcdef\n" +
		"\n" +
		"## xn--bcher-kva.example\n" +
		"- **Password:** punycode-ok\n"
	if got := lint([]byte(valid)); len(got) != 0 {
		t.Errorf("lint(valid) = %+v, want no issues", got)
	}
}

func TestLintIssues(t *testing.T) {
	const broken = "- **Early:** val-early\n" + // line 1: before section
		"## \n" + // line 2: empty heading
		"## https://\n" + // line 3: empty heading after scheme
		"## bücher.example\n" + // line 4: non-ASCII heading
		"## example.com login\n" + // line 5: space in heading
		"## ftp://example.com\n" + // line 6: unsupported scheme
		"  ## indented.example\n" + // line 7: indented heading
		"##nospace.example\n" + // line 8: missing space after ##
		"### third.example\n" + // line 9: h3 heading
		"## good.example\n" + // line 10: valid section
		"- **Password:** first-secret\n" + // line 11: valid
		"- **password:** second-secret\n" + // line 12: duplicate key
		"- **Empty:**\n" + // line 13: empty value
		"- **Bad/Key:** val-badkey\n" + // line 14: invalid key name
		"- **ColonOut**: val-colon\n" + // line 15: colon outside **
		"- **:** val-nokey\n" + // line 16: empty key
		"- **NoColon** val-nocolon\n" + // line 17: missing :**
		"-**NoSpace:** val-nospace\n" + // line 18: missing space after -
		"  - **Indented:** val-indented\n" + // line 19: indented entry
		"* **Star:** val-star\n" + // line 20: asterisk bullet
		"- Password: val-unbolded\n" // line 21: unbolded key

	got := lint([]byte(broken))
	want := []Issue{
		{Line: 1, Message: `entry appears before any "## <host>" section and is ignored`},
		{Line: 2, Message: `empty section heading; use "## example.com"`},
		{Line: 3, Message: `empty section heading; use "## example.com"`},
		{Line: 4, Message: `section heading has a non-ASCII or control character; use punycode (xn--...)`},
		{Line: 5, Message: `section heading contains a space; use only the host (for example "## example.com")`},
		{Line: 6, Message: `section heading is not a valid host (only http:// and https:// prefixes are stripped)`},
		{Line: 7, Message: `indented heading is ignored; remove leading spaces`},
		{Line: 8, Message: `missing space after "##"; use "## example.com"`},
		{Line: 9, Message: `only "## " headings start a site section; "###" is ignored`},
		{Line: 12, Message: `duplicate key in this section (only the first entry is used)`},
		{Line: 13, Message: `empty value counts as missing`},
		{Line: 14, Message: `key name can only use ASCII letters, digits, spaces, "_" and "-" (max 40 characters)`},
		{Line: 15, Message: `colon must be inside the bold markers: use "- **Key:** value"`},
		{Line: 16, Message: `entry has an empty key name; use "- **Key:** value"`},
		{Line: 17, Message: `entry is missing ":**"; use "- **Key:** value"`},
		{Line: 18, Message: `missing space after "-"; use "- **Key:** value"`},
		{Line: 19, Message: `indented list item is ignored; remove leading spaces`},
		{Line: 20, Message: `use "-" instead of "*" for entries: "- **Key:** value"`},
		{Line: 21, Message: `entry must bold the key and colon: use "- **Key:** value"`},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("lint(broken):\ngot:  %+v\nwant: %+v", got, want)
	}

	// Security invariant: no secret value, key name, or host from the file appears in any message.
	for _, issue := range got {
		for _, leaked := range []string{
			"val-", "first-secret", "second-secret", "bücher", "good.example",
			"indented.example", "nospace.example", "third.example", "ColonOut", "Bad/Key", "Early",
		} {
			if strings.Contains(issue.Message, leaked) {
				t.Errorf("issue on line %d leaked %q: %s", issue.Line, leaked, issue.Message)
			}
		}
	}
}

func TestLintFileChecks(t *testing.T) {
	path := writeSecrets(t, "## example.com\n- **Password**: bad\n", 0o700, 0o600)
	issues, err := Lint(path)
	if err != nil {
		t.Fatalf("Lint(0600) err = %v", err)
	}
	if len(issues) != 1 || issues[0].Line != 2 {
		t.Errorf("Lint(0600) issues = %+v, want 1 issue on line 2", issues)
	}

	if _, err := Lint(writeSecrets(t, sampleFile, 0o700, 0o644)); err != ErrUnsafe {
		t.Errorf("Lint(0644) = %v, want ErrUnsafe", err)
	}
	if _, err := Lint("relative/accounts.md"); err != ErrUnsafe {
		t.Errorf("Lint(relative) = %v, want ErrUnsafe", err)
	}
	if _, err := Lint(t.TempDir() + "/missing.md"); err != ErrNotFound {
		t.Errorf("Lint(missing) = %v, want ErrNotFound", err)
	}
}
