//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scriptDriver returns a UIDrive on a shell script.
func scriptDriver(t *testing.T, body string) UIDrive {
	t.Helper()
	path := filepath.Join(t.TempDir(), "uidrive")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return UIDrive{Bin: path}
}

func TestUIDriveExitCodes(t *testing.T) {
	// Only 4 is no match. uidrive exits 3 only for a key or a click, which this
	// driver never sends, and 5 is more than one match, with the list on stderr.
	for _, c := range []struct {
		code    int
		noMatch bool
	}{{1, false}, {3, false}, {4, true}, {5, false}} {
		err := scriptDriver(t, fmt.Sprintf("echo why >&2; exit %d", c.code)).press(1, "AXButton", "cancel")
		if err == nil || errors.Is(err, errNoMatch) != c.noMatch || !strings.Contains(err.Error(), "why") {
			t.Errorf("exit %d: err = %v", c.code, err)
		}
	}
}

func TestUIDriveArgs(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args")
	d := scriptDriver(t, `printf '%s|' "$@" >> '`+log+`'; echo >> '`+log+`'`)
	calls := []error{d.press(7, "AXButton", "cancel"), d.shot(7, "/a.png")}
	_, listErr := d.list(7)
	_, windowsErr := d.windows(7)
	for _, err := range append(calls, listErr, windowsErr) {
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := "press|7|--role|AXButton|--name|cancel|\nshot|7|/a.png|\nlist|7|\nwindows|7|\n"
	if string(data) != want {
		t.Errorf("args = %q, want %q", data, want)
	}
}

func TestUIDriveCheck(t *testing.T) {
	const five = `accessibility=true\nscreen_recording=false\nscreen_locked=true\ncliclick=true\nfront_known=true\n`
	want := Grants{accessibility: true, screenLocked: true, cliclick: true, frontKnown: true}
	// The output of an older uidrive has five lines. It parses, and the preflight
	// fails on the empty value.
	for browser, line := range map[string]string{
		"":                 "",
		"none":             `default_browser=none\n`,
		"com.apple.Safari": `default_browser=com.apple.Safari\n`,
	} {
		g, err := scriptDriver(t, `printf '`+five+line+`'`).Check()
		if err != nil {
			t.Fatal(err)
		}
		want.defaultBrowser = browser
		if g != want {
			t.Errorf("grants = %+v, want %+v", g, want)
		}
	}
}

func TestParseCheckBadOutput(t *testing.T) {
	for _, out := range []string{
		"",
		"accessibility=true\nscreen_recording=true\n",
		"accessibility=true\nscreen_recording=true\nscreen_locked=false\n",
		"accessibility=true\nscreen_recording=true\nscreen_locked=false\ncliclick=true\n",
		"accessibility=1\nscreen_recording=true\nscreen_locked=false\ncliclick=true\nfront_known=true\n",
		"accessibility=true\nscreen_recording=true\nscreen_locked=false\ncliclick=yes\nfront_known=true\n",
		"accessibility=true\nscreen_recording=true\nscreen_locked=false\ncliclick=true\nfront_known=unknown\n",
		"nonsense\n",
		"default_browser=com.apple.Safari\n",
		"accessibility=true\nscreen_recording=true\nscreen_locked=false\ncliclick=true\nfront_known=true\ndefault_browser=\n",
	} {
		if g, err := parseCheck(out); err == nil {
			t.Errorf("parseCheck(%q) = %+v, want an error", out, g)
		}
	}
}

func TestFindUIDrive(t *testing.T) {
	file := filepath.Join(t.TempDir(), "uidrive")
	if err := os.WriteFile(file, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvUIDrive, file)
	if got, err := FindUIDrive(); err != nil || got != file {
		t.Errorf("env: %q, %v", got, err)
	}
	t.Setenv(EnvUIDrive, noChrome)
	if got, err := FindUIDrive(); err == nil {
		t.Errorf("missing: %q", got)
	}
	t.Setenv(EnvUIDrive, filepath.Dir(file))
	if got, err := FindUIDrive(); err == nil {
		t.Errorf("directory: %q", got)
	}
}
