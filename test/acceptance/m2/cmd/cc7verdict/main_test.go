package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

// cc7.sh reads the exit code: 0 when each part passes, 1 with a FAIL line, and 2 with no
// line.
func TestCC7VerdictRun(t *testing.T) {
	pass := filepath.Join("..", "..", "testdata", "cc7", "pass")
	broken := t.TempDir()
	if err := os.CopyFS(broken, os.DirFS(pass)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "host", "fail.txt"), []byte("no proven host\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		args   []string
		code   int
		failed string // The part whose line fails, or "" when each passes.
	}{
		{"no args", nil, 2, ""},
		{"two args", []string{pass, pass}, 2, ""},
		{"pass", []string{pass}, 0, ""},
		{"fail", []string{broken}, 1, "host"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(c.args, &stdout, &stderr)
			if code != c.code {
				t.Errorf("exit %d, want %d\n%s%s", code, c.code, stdout.String(), stderr.String())
			}
			if code == 2 {
				if stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "usage: cc7verdict ") {
					t.Errorf("bad usage: stdout %q, stderr %q", stdout.String(), stderr.String())
				}
				return
			}
			lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
			if len(lines) != len(m2.CC7Parts) {
				t.Fatalf("lines %q, want one for each part", lines)
			}
			for i, part := range m2.CC7Parts {
				want := "CC7-" + part + " PASS"
				if part == c.failed {
					want = "CC7-" + part + " FAIL the script: no proven host"
				}
				if lines[i] != want {
					t.Errorf("line %q, want %q", lines[i], want)
				}
			}
			if code == 0 && !strings.Contains(stderr.String(), "CC7-cancel: cdp of the read_page after the refusal: ") {
				t.Errorf("stderr %q, want the facts", stderr.String())
			}
		})
	}
}
