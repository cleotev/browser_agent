package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// cc5.sh reads the exit code: 0 with CC5 PASS, 1 with CC5 FAIL, and 2 with no line.
func TestCC5VerdictRun(t *testing.T) {
	samples := filepath.Join("..", "..", "testdata", "cc5")
	for _, c := range []struct {
		name string
		args []string
		code int
		line string // A line that starts the output.
	}{
		{"no args", nil, 2, ""},
		{"one arg", []string{filepath.Join(samples, "pass")}, 2, ""},
		{"pass", []string{filepath.Join(samples, "pass"), "cc5-bravo"}, 0, "CC5 PASS\n"},
		{"fail", []string{filepath.Join(samples, "events-empty"), "cc5-bravo"}, 1, "CC5 FAIL "},
	} {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(c.args, &stdout, &stderr)
			out := stdout.String()
			if code != c.code || !strings.HasPrefix(out, c.line) {
				t.Errorf("exit %d, stdout %q, want %d and %q", code, out, c.code, c.line)
			}
			if lines := strings.Count(out, "\n"); (c.line == "" && out != "") || (c.line != "" && lines != 1) {
				t.Errorf("stdout %q, want one line, or none with bad usage", out)
			}
			if (code == 2) != strings.HasPrefix(stderr.String(), "usage: cc5verdict ") {
				t.Errorf("exit %d, stderr %q", code, stderr.String())
			}
		})
	}
}
