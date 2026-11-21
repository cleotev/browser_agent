package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// cc1.sh reads the exit code: 0 with CC1 PASS, 1 with CC1 FAIL, and 2 with no line.
func TestCC1VerdictRun(t *testing.T) {
	samples := filepath.Join("..", "..", "testdata", "cc1")
	for _, c := range []struct {
		name string
		args []string
		code int
		line string // A line that starts the output.
	}{
		{"no args", nil, 2, ""},
		{"two args", []string{filepath.Join(samples, "pass"), "x"}, 2, ""},
		{"pass", []string{filepath.Join(samples, "pass")}, 0, "CC1 PASS\n"},
		{"untrusted", []string{filepath.Join(samples, "untrusted")}, 1, "CC1 FAIL the server log has events with trusted other than true: "},
		{"no event", []string{filepath.Join(samples, "no-event")}, 1, "CC1 FAIL the server log has no mousedown, mouseup, click "},
		{"password key", []string{filepath.Join(samples, "password-key")}, 1, "CC1 FAIL the server log has events of the password field "},
		{"no chord", []string{filepath.Join(samples, "no-chord")}, 1, "CC1 FAIL the server log has no page=click&ev=input&id=name&v=LBA-CHORD-1"},
		{"no folder", []string{filepath.Join(samples, "missing")}, 1, "CC1 FAIL no file calls.json"},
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
			if code == 2 && !strings.HasPrefix(stderr.String(), "usage: cc1verdict ") || code != 2 && stderr.Len() != 0 {
				t.Errorf("exit %d, stderr %q", code, stderr.String())
			}
		})
	}
}
