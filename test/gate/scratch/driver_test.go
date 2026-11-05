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
	}{{3, ErrFocus}, {4, ErrNoMatch}, {5, ErrManyHits}}
	for _, c := range cases {
		d := scriptDriver(t, fmt.Sprintf("echo why >&2; exit %d", c.code))
		err := d.Press(1, "AXButton", "cancel")
		if !errors.Is(err, c.want) || !strings.Contains(err.Error(), "why") {
			t.Errorf("exit %d: err = %v", c.code, err)
		}
	}
	if err := scriptDriver(t, "exit 1").Guard(1); err == nil || errors.Is(err, ErrFocus) {
		t.Errorf("exit 1: err = %v", err)
	}
}

func TestUIDriveArgs(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args")
	d := scriptDriver(t, `printf '%s|' "$@" >> '`+log+`'; echo >> '`+log+`'`)
	calls := []error{d.Activate(7), d.Guard(7), d.Key(7, "cmd+shift+g"), d.Type(7, "/a b"),
		d.Press(7, "AXButton", "cancel")}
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
	d := scriptDriver(t, `printf 'accessibility=true\nscreen_recording=false\nscreen_locked=true\n'`)
	g, err := d.Check()
	if err != nil {
		t.Fatal(err)
	}
	if want := (Grants{Accessibility: true, ScreenLocked: true}); g != want {
		t.Errorf("grants = %+v", g)
	}
}

func TestParseCheckBadOutput(t *testing.T) {
	for _, out := range []string{
		"",
		"accessibility=true\nscreen_recording=true\n",
		"accessibility=1\nscreen_recording=true\nscreen_locked=false\n",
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
	if got, err := FindUIDrive(file); err != nil || got != file {
		t.Errorf("flag: %q, %v", got, err)
	}
	t.Setenv(EnvUIDrive, file)
	if got, err := FindUIDrive(""); err != nil || got != file {
		t.Errorf("env: %q, %v", got, err)
	}
	t.Setenv(EnvUIDrive, noChrome)
	if got, err := FindUIDrive(""); err == nil {
		t.Errorf("missing: %q", got)
	}
	if got, err := FindUIDrive(filepath.Dir(file)); err == nil {
		t.Errorf("directory: %q", got)
	}
}
