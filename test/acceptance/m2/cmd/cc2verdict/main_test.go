package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// cc2.sh reads the exit code: 0 with CC2 PASS, 1 with CC2 FAIL, and 2 with no line.
func TestCC2VerdictRun(t *testing.T) {
	samples := filepath.Join("..", "..", "testdata", "cc2")
	for _, c := range []struct {
		name string
		args []string
		code int
		line string // A line that starts the output.
		note string // All of stderr, but for bad usage.
	}{
		{"no args", nil, 2, "", ""},
		{"two args", []string{filepath.Join(samples, "pass"), "x"}, 2, "", ""},
		{"pass", []string{filepath.Join(samples, "pass")}, 0, "CC2 PASS\n", "the click on Ask took 412 ms\n"},
		// The click ended with timeout, so the verdict judged no time.
		{"fail", []string{filepath.Join(samples, "click-timeout")}, 1, "CC2 FAIL ", ""},
		{"fail with a time", []string{filepath.Join(samples, "no-report")}, 1, "CC2 FAIL ", "the click on Ask took 412 ms\n"},
		{"no folder", []string{filepath.Join(samples, "missing")}, 1, "CC2 FAIL no file calls.json", ""},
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
			if code == 2 && !strings.HasPrefix(stderr.String(), "usage: cc2verdict ") || code != 2 && stderr.String() != c.note {
				t.Errorf("exit %d, stderr %q, want %q", code, stderr.String(), c.note)
			}
		})
	}
}
