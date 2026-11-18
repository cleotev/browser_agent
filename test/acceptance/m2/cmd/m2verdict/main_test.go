package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// m2_chrome.sh and m2_lifecycle.sh read the exit code: 0 with a PASS line, 1 with a FAIL
// line, and 2 with no line.
func TestM2VerdictRun(t *testing.T) {
	samples := filepath.Join("..", "..", "testdata")
	pass := filepath.Join(samples, "g1", "pass")
	clock := func() time.Time { return time.UnixMilli(1763400100123) }
	for _, c := range []struct {
		name string
		args []string
		code int
		line string // A line that starts the output, or "" for none.
	}{
		{"no args", nil, 2, ""},
		{"one arg", []string{"T4"}, 2, ""},
		{"three args", []string{"T4", pass, "x"}, 2, ""},
		{"an id with no verdict", []string{"BIND", pass}, 2, ""},
		{"pass", []string{"T4", pass}, 0, "T4 PASS navigate with two browsers and no choice gave ambiguous_browser"},
		{"fail", []string{"T4", filepath.Join(samples, "g1", "broken", "T4")}, 1, "T4 FAIL navigate with two browsers"},
		{"G2", []string{"UC40", filepath.Join(samples, "g2", "pass")}, 0, "UC40 PASS "},
		{"no folder", []string{"UC9", filepath.Join(samples, "missing")}, 1, "UC9 FAIL no file uc9.json"},
		{"point", []string{"point", pass}, 0, `{"x":22,"y":13}`},
		{"no point", []string{"point", filepath.Join(samples, "missing")}, 1, ""},
		{"now", []string{"--now"}, 0, "1763400100123\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(c.args, &stdout, &stderr, clock)
			out := stdout.String()
			if code != c.code || !strings.HasPrefix(out, c.line) {
				t.Errorf("exit %d, stdout %q, want %d and %q", code, out, c.code, c.line)
			}
			if lines := strings.Count(out, "\n"); (c.line == "" && out != "") || (c.line != "" && lines != 1) {
				t.Errorf("stdout %q, want one line, or none", out)
			}
			switch {
			case code == 2 && !strings.HasPrefix(stderr.String(), "usage: m2verdict "):
				t.Errorf("exit 2, stderr %q", stderr.String())
			case c.name == "no point" && !strings.HasPrefix(stderr.String(), "m2verdict point: no file uc21-measure.json"):
				t.Errorf("stderr %q", stderr.String())
			case code != 2 && c.name != "no point" && stderr.Len() != 0:
				t.Errorf("exit %d, stderr %q", code, stderr.String())
			}
		})
	}
}
