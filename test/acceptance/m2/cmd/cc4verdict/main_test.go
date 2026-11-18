package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cc4Folder writes a cc4 folder: the press sample of UC34 as try-1, and with the seed
// the control sample pass as each control part of the profile with the seed.
func cc4Folder(t *testing.T, press string, seed bool) string {
	t.Helper()
	dir := t.TempDir()
	samples := filepath.Join("..", "..", "testdata", "cc4")
	copyDir := func(src, dst string) {
		entries, err := os.ReadDir(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dst, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(src, e.Name()))
			if err == nil {
				err = os.WriteFile(filepath.Join(dst, e.Name()), data, 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	copyDir(filepath.Join(samples, "press", press), filepath.Join(dir, "uc34", "try-1"))
	if seed {
		for _, control := range []string{"menu", "key", "panel"} {
			copyDir(filepath.Join(samples, "control", "pass"), filepath.Join(dir, "seed", control))
		}
	}
	return dir
}

// cc4.sh reads the exit code: 0 when each line passes, 1 with a FAIL line, 3 for a UC34
// with no try during a press, and 2 with no line.
func TestCC4VerdictRun(t *testing.T) {
	pass, missed := cc4Folder(t, "pass", true), cc4Folder(t, "missed", false)
	for _, c := range []struct {
		name  string
		args  []string
		code  int
		lines []string // The prefixes of the lines of stdout.
		note  string   // All of stderr, but for bad usage.
	}{
		{"no args", nil, 2, nil, ""},
		{"unknown part", []string{"cc4", pass}, 2, nil, ""},
		{"now with a folder", []string{"--now", pass}, 2, nil, ""},
		{"seed", []string{"seed", pass}, 0, []string{"CC4-menu-seed PASS", "CC4-key-seed PASS", "CC4-panel-seed PASS"},
			"CC4-menu-seed: cc4-alpha 162 ms, cc4-bravo 190 ms\nCC4-key-seed: cc4-alpha 162 ms, cc4-bravo 190 ms\nCC4-panel-seed: cc4-alpha 162 ms, cc4-bravo 190 ms\n"},
		{"noseed with no parts", []string{"noseed", pass}, 1,
			[]string{"CC4-menu-noseed FAIL no file a.json", "CC4-key-noseed FAIL ", "CC4-panel-noseed FAIL ", "T18 FAIL seed: no file prompt.ax; seed: no file bind.out; noseed: no file prompt.ax"}, ""},
		{"uc34", []string{"uc34", pass}, 0, []string{"UC34 PASS"}, "try-1: the mouseup with buttons=0 came at 116,96, before the end point 340,240\n"},
		{"uc34 missed", []string{"uc34", missed}, 3, []string{"UC34 FAIL no Stop came during the press of a drag in 1 tries"}, ""},
		{"now", []string{"--now"}, 0, []string{"1794909610350"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(c.args, &stdout, &stderr, func() time.Time { return time.UnixMilli(1794909610350) })
			lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
			if stdout.Len() == 0 {
				lines = nil
			}
			ok := code == c.code && len(lines) == len(c.lines)
			for i := 0; ok && i < len(lines); i++ {
				ok = strings.HasPrefix(lines[i], c.lines[i])
			}
			if !ok {
				t.Errorf("exit %d, stdout\n%s\nwant %d and %q", code, stdout.String(), c.code, c.lines)
			}
			if code == 2 && !strings.HasPrefix(stderr.String(), "usage: cc4verdict ") || code != 2 && stderr.String() != c.note {
				t.Errorf("exit %d, stderr %q, want %q", code, stderr.String(), c.note)
			}
		})
	}
}
