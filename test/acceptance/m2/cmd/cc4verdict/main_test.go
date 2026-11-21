package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

// cc4Samples is the folder of the samples of the cc4 parts.
var cc4Samples = filepath.Join("..", "..", "testdata", "cc4")

// cc4CopyDir copies the sample folder src to dst.
func cc4CopyDir(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.CopyFS(dst, os.DirFS(filepath.Join(cc4Samples, src))); err != nil {
		t.Fatal(err)
	}
}

// cc4Folder writes a cc4 folder: the press sample of UC34 as try-1, and with the seed
// the control sample pass as each control part of the profile with the seed.
func cc4Folder(t *testing.T, press string, seed bool) string {
	t.Helper()
	dir := t.TempDir()
	cc4CopyDir(t, filepath.Join("press", press), filepath.Join(dir, "uc34", "try-1"))
	if seed {
		for _, control := range m2.CC4Controls {
			cc4CopyDir(t, filepath.Join("control", "pass"), filepath.Join(dir, "seed", control))
		}
	}
	return dir
}

// cc4WholeRun writes a cc4 folder of a whole PASS run of both profiles: on each the bind
// sample pass and the control sample pass as each control part. With no seed, before.ax
// of each control part has no Cancel row, so the bar of the session restore held the
// debugger bar back.
func cc4WholeRun(t *testing.T) string {
	t.Helper()
	const cancel = "[6] role=AXButton depth=9 AXTitle=\"Cancel\" frame=1178,153,60,24\n"
	dir := t.TempDir()
	for _, tag := range []string{m2.CC4Seed, m2.CC4NoSeed} {
		cc4CopyDir(t, filepath.Join("bind", "pass"), filepath.Join(dir, tag, "bind"))
		for _, control := range m2.CC4Controls {
			part := filepath.Join(dir, tag, control)
			cc4CopyDir(t, filepath.Join("control", "pass"), part)
			if tag != m2.CC4NoSeed {
				continue
			}
			path := filepath.Join(part, "before.ax")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(data, []byte(cancel)) {
				t.Fatalf("%s has no row %q", path, cancel)
			}
			if err := os.WriteFile(path, bytes.ReplaceAll(data, []byte(cancel), nil), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// cc4.sh reads the exit code: 0 when each line passes, 1 with a FAIL line, 3 for a UC34
// with no try during a press, and 2 with no line. seed prints T18, and noseed does not,
// because cc4.sh runs CC4-seed after CC4-noseed.
func TestCC4VerdictRun(t *testing.T) {
	pass, missed, whole := cc4Folder(t, "pass", true), cc4Folder(t, "missed", false), cc4WholeRun(t)
	seedNotes := "CC4-menu-seed: cc4-alpha 162 ms, cc4-bravo 190 ms\nCC4-key-seed: cc4-alpha 162 ms, cc4-bravo 190 ms\nCC4-panel-seed: cc4-alpha 162 ms, cc4-bravo 190 ms\n"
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
		{"seed", []string{"seed", pass}, 1, []string{"CC4-menu-seed PASS", "CC4-key-seed PASS", "CC4-panel-seed PASS",
			"T18 FAIL seed: no file prompt.ax; seed: no file bind.out; noseed: no file prompt.ax; noseed: no file bind.out; CC4-menu-noseed failed; CC4-key-noseed failed; CC4-panel-noseed failed"},
			seedNotes},
		{"noseed with no parts", []string{"noseed", pass}, 1,
			[]string{"CC4-menu-noseed FAIL no file a.json", "CC4-key-noseed FAIL ", "CC4-panel-noseed FAIL "}, ""},
		{"seed of a whole run", []string{"seed", whole}, 0, []string{"CC4-menu-seed PASS", "CC4-key-seed PASS", "CC4-panel-seed PASS", "T18 PASS"}, seedNotes},
		{"noseed of a whole run", []string{"noseed", whole}, 0, []string{"CC4-menu-noseed PASS", "CC4-key-noseed PASS", "CC4-panel-noseed PASS"},
			"CC4-menu-noseed: cc4-alpha 162 ms, cc4-bravo 190 ms\nCC4-key-noseed: cc4-alpha 162 ms, cc4-bravo 190 ms\nCC4-panel-noseed: cc4-alpha 162 ms, cc4-bravo 190 ms\n"},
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
