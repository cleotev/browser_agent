//go:build lbatest

package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func cc6Sample(name string) string { return filepath.Join("..", "..", "testdata", "cc6", name) }

func TestRun(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "missing")
	for _, tc := range []struct {
		name   string
		args   []string
		code   int
		stdout func(string) bool // nil wants an empty stdout.
		stderr string            // "" wants an empty stderr.
	}{
		{"pass", []string{cc6Sample("pass")}, 0, func(s string) bool { return s == "CC6 PASS\n" }, ""},
		{"no change", []string{cc6Sample("no-change")}, 1, cc6OneFail, ""},
		{"label only in the panel", []string{cc6Sample("label-only-in-panel")}, 1, cc6OneFail, ""},
		{"missing folder", []string{missing}, 1, func(s string) bool {
			return cc6OneFail(s) && strings.Contains(s, missing) && strings.Contains(s, "no such file or directory")
		}, ""},
		{"no argument", nil, 2, nil, usage + "\n"},
		{"two arguments", []string{cc6Sample("pass"), cc6Sample("pass")}, 2, nil, usage + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.code {
				t.Errorf("exit %d, want %d", code, tc.code)
			}
			if tc.stdout == nil && stdout.Len() != 0 || tc.stdout != nil && !tc.stdout(stdout.String()) {
				t.Errorf("stdout %q", stdout.String())
			}
			if got := stderr.String(); got != tc.stderr {
				t.Errorf("stderr %q, want %q", got, tc.stderr)
			}
		})
	}
}

// cc6OneFail reports whether s is one CC6 FAIL line.
func cc6OneFail(s string) bool {
	return strings.HasPrefix(s, "CC6 FAIL ") && strings.Count(s, "\n") == 1 && strings.HasSuffix(s, "\n")
}
