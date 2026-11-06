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
	cases := []struct {
		code int
		want error
	}{{3, ErrFocus}, {4, errNoMatch}}
	for _, c := range cases {
		d := scriptDriver(t, fmt.Sprintf("echo why >&2; exit %d", c.code))
		err := d.press(1, "AXButton", "cancel")
		if !errors.Is(err, c.want) || !strings.Contains(err.Error(), "why") {
			t.Errorf("exit %d: err = %v", c.code, err)
		}
	}
	if err := scriptDriver(t, "exit 1").guard(1); err == nil || errors.Is(err, ErrFocus) {
		t.Errorf("exit 1: err = %v", err)
	}
	// More than one match is a plain failure, with the list from stderr.
	err := scriptDriver(t, "echo why >&2; exit 5").press(1, "AXButton", "cancel")
	if err == nil || errors.Is(err, errNoMatch) || !strings.Contains(err.Error(), "why") {
		t.Errorf("exit 5: err = %v", err)
	}
}

func TestUIDriveArgs(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args")
	d := scriptDriver(t, `printf '%s|' "$@" >> '`+log+`'; echo >> '`+log+`'`)
	calls := []error{d.activate(7), d.guard(7), d.key(7, "cmd+shift+g"), d.typeText(7, "/a b"),
		d.press(7, "AXButton", "cancel")}
	for _, err := range calls {
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := "activate|7|\nguard|7|\nkey|7|cmd+shift+g|\ntype|7|/a b|\npress|7|--role|AXButton|--name|cancel|\n"
	if string(data) != want {
		t.Errorf("args = %q, want %q", data, want)
	}
}

func TestUIDriveCheck(t *testing.T) {
	d := scriptDriver(t, `printf 'accessibility=true\nscreen_recording=false\nscreen_locked=true\ncliclick=true\nfront_known=false\n'`)
	g, err := d.Check()
	if err != nil {
		t.Fatal(err)
	}
	if want := (Grants{accessibility: true, screenLocked: true, cliclick: true}); g != want {
		t.Errorf("grants = %+v", g)
	}
}

func TestParseCheckFrontKnown(t *testing.T) {
	g, err := parseCheck("accessibility=true\nscreen_recording=true\nscreen_locked=false\ncliclick=true\nfront_known=true\n")
	if err != nil {
		t.Fatal(err)
	}
	if !g.frontKnown {
		t.Errorf("grants = %+v", g)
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
