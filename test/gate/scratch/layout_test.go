//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/paths"
)

func TestDataDirMatchesPaths(t *testing.T) {
	l := newLayout(t)
	t.Setenv(EnvHome, l.Home)
	t.Setenv(EnvRoot, l.Root)
	got, err := paths.LocalStatePath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(l.Data(), "Local State"); got != want {
		t.Errorf("LocalStatePath = %q, want %q", got, want)
	}
}

func TestVerbsRefuseWithoutChromeEnv(t *testing.T) {
	l := newLayout(t)
	verbs := [][]string{
		{"setup", "--ext", "x"}, {"start"}, {"stop"}, {"debug", "x.js"}, {"adopt"}, {"pid"},
	}
	envs := map[string][]string{
		"neither": nil,
		"no root": {EnvHome + "=" + l.Home},
		"no home": {EnvRoot + "=" + l.Root},
	}
	for _, verb := range verbs {
		for name, extra := range envs {
			t.Run(verb[0]+" "+name, func(t *testing.T) {
				cmd := exec.Command(scratchBin, verb...)
				cmd.Env = append(cleanEnv(), extra...)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				err := cmd.Run()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 {
					t.Fatalf("err = %v, want exit 1", err)
				}
				if !strings.Contains(stderr.String(), "must both be set") {
					t.Errorf("stderr = %q", stderr.String())
				}
			})
		}
	}
}

// cleanEnv returns the environment with no scratch variable. LBA_GATE_CHROME stays.
func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != EnvHome && name != EnvRoot {
			env = append(env, kv)
		}
	}
	return env
}

func TestRefuseRealHome(t *testing.T) {
	real, err := paths.Home()
	if err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{real, real + "/", real + "/."} {
		if err := CheckHome(home); err == nil {
			t.Errorf("CheckHome(%q) passed", home)
		}
	}
	t.Setenv(EnvHome, real)
	t.Setenv(EnvRoot, "/nonexistent/root")
	if _, err := LayoutFromEnv(); err == nil {
		t.Error("LayoutFromEnv took the real home")
	}
}

func TestRefuseLinkToRealHome(t *testing.T) {
	real, err := paths.Home()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := CheckHome(link); err == nil {
		t.Errorf("CheckHome(%q) passed", link)
	}
}

// A compare of two strings passes both spellings, and each one is the real home.
func TestRefuseOtherSpellingOfRealHome(t *testing.T) {
	real, err := paths.Home()
	if err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{strings.ToUpper(real), "/System/Volumes/Data" + real} {
		info, err := os.Stat(home)
		want, werr := os.Stat(real)
		if err != nil || werr != nil || !os.SameFile(info, want) {
			t.Logf("%s is not the real home on this computer", home)
			continue
		}
		if err := CheckHome(home); err == nil {
			t.Errorf("CheckHome(%q) passed", home)
		}
	}
}

func TestRefuseRelativeHome(t *testing.T) {
	if err := CheckHome("scratch/home"); err == nil {
		t.Error("CheckHome passed a relative path")
	}
}

func TestInside(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		path string
		want bool
	}{
		{dir, true},
		{filepath.Join(dir, "a", "b"), true},
		{dir + "-sibling", false},
		{filepath.Dir(dir), false},
		{filepath.Join(strings.ToUpper(dir), "a"), sameFolder(t, strings.ToUpper(dir), dir)},
	}
	for _, c := range cases {
		if got := inside(c.path, dir); got != c.want {
			t.Errorf("inside(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func sameFolder(t *testing.T, a, b string) bool {
	t.Helper()
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	return aerr == nil && berr == nil && os.SameFile(ai, bi)
}
