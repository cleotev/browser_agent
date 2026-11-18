package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// cc3.sh reads the exit code: 0 with CC3 PASS, 1 with CC3 FAIL, and 2 with no line.
func TestCC3VerdictRun(t *testing.T) {
	samples := filepath.Join("..", "..", "testdata", "cc3")
	const facts = "first tab 12, popup 13, new tab 14, browser_status groups 7 with tabs [12 14], 9 with tabs [13]\n"
	for _, c := range []struct {
		name string
		args []string
		code int
		line string // A line that starts the output.
		note string // All of stderr, but for bad usage.
	}{
		{"no args", nil, 2, "", ""},
		{"two args", []string{filepath.Join(samples, "pass"), "x"}, 2, "", ""},
		{"pass", []string{filepath.Join(samples, "pass")}, 0, "CC3 PASS\n", facts},
		{"fail", []string{filepath.Join(samples, "no-opener")}, 1, "CC3 FAIL the server log has no page=popup_open&ev=opener", facts},
		// The popup left the set, so its group item is gone too.
		{"fail with other groups", []string{filepath.Join(samples, "no-popup-tab")}, 1, "CC3 FAIL tab_list has no tab 13",
			"first tab 12, popup 13, new tab 14, browser_status groups 7 with tabs [12 14]\n"},
		{"no folder", []string{filepath.Join(samples, "missing")}, 1, "CC3 FAIL no file calls.json", ""},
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
			if code == 2 && !strings.HasPrefix(stderr.String(), "usage: cc3verdict ") || code != 2 && stderr.String() != c.note {
				t.Errorf("exit %d, stderr %q, want %q", code, stderr.String(), c.note)
			}
		})
	}
}
