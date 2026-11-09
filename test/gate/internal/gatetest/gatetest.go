//go:build lbatest

// Package gatetest holds what the test packages of the gate harness share. The
// tests of the scratch package use it, so it must not import that package: a caller
// passes the names of the variables. The fake Chrome imports it for the log format.
package gatetest

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// NoChrome is a path with no file. Run gives it to the harness, so a test that
// forgets its fake fails and cannot reach the real Chrome.
const NoChrome = "/nonexistent/lba-gate-no-chrome"

// NoPrefsHome is a path with no file. Run gives it to the harness, so a test cannot
// stat the real preferences files. A child make or scratch inherits it.
const NoPrefsHome = NoChrome + "-prefs"

// Run is the body of a TestMain. It points chromeEnv, uidriveEnv, and prefsHomeEnv at
// paths with no file and clears the variables in unset and CFFIXED_USER_HOME, so no
// test runs on the scratch run of the shell that called it. It builds the fake Chrome
// and the scratch program, runs the fake once, and then runs the tests.
func Run(m *testing.M, chromeEnv, uidriveEnv, prefsHomeEnv string, unset []string, fakeBin, scratchBin *string) int {
	for name, value := range map[string]string{
		chromeEnv:    NoChrome,
		uidriveEnv:   NoChrome + "-uidrive",
		prefsHomeEnv: NoPrefsHome,
	} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	for _, name := range append(unset, "CFFIXED_USER_HOME") {
		os.Unsetenv(name)
	}
	dir, err := os.MkdirTemp("", "scratch-test-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if *fakeBin, err = repo.Build(dir, "./test/gate/scratch/cmd/fakechrome", "lbatest"); err == nil {
		*scratchBin, err = repo.Build(dir, "./test/gate/scratch/cmd/scratch", "lbatest")
	}
	if err == nil {
		err = warm(*fakeBin)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// warm runs the new fake once and waits for it. On macOS the first exec of a new
// binary took 100 to 200 ms to its main (#96), more than the lock wait of some
// tests, and a later exec took 4 to 11 ms. In exit-early, with no log, the fake
// writes nothing and exits 1.
func warm(fakeBin string) error {
	cmd := exec.Command(fakeBin)
	cmd.Env = append(repo.EnvWithout("FAKECHROME_MODE", "FAKECHROME_LOG"), "FAKECHROME_MODE=exit-early")
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		return fmt.Errorf("warm the fake Chrome: %w", err)
	}
	return nil
}

// MakeEnv returns the environment of a child make or go. An outer make test leaks
// the make variables, and a tag in GOFLAGS would hide from a -tags check.
func MakeEnv(extra ...string) []string {
	return append(repo.EnvWithout("MAKEFLAGS", "MFLAGS", "MAKELEVEL", "GOFLAGS"), extra...)
}

// ShortDir returns a temp folder short enough for the socket path limit, which
// t.TempDir can pass.
func ShortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// Entry is one line of the fake Chrome log, which the fake Chrome also writes.
type Entry struct {
	Event   string            `json:"event"`
	PID     int               `json:"pid"`
	Argv    []string          `json:"argv,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Method  string            `json:"method,omitempty"`
	Session string            `json:"session,omitempty"`
	Expr    string            `json:"expr,omitempty"`
	Path    string            `json:"path,omitempty"` // The path of Extensions.loadUnpacked.
}

// ReadLog returns the lines of a fake Chrome log. A missing file is an empty log.
func ReadLog(t *testing.T, path string) []Entry {
	t.Helper()
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var list []Entry
	in := bufio.NewScanner(f)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		var e Entry
		if err := json.Unmarshal(in.Bytes(), &e); err != nil {
			t.Fatalf("log line %q: %v", in.Text(), err)
		}
		list = append(list, e)
	}
	return list
}

// StartedPids returns the pid of each Chrome start in the log.
func StartedPids(list []Entry) []int {
	var pids []int
	for _, e := range list {
		if e.Event == "start" {
			pids = append(pids, e.PID)
		}
	}
	return pids
}

// FakeApp makes an app bundle with this version around a logging stub. chrome is its
// executable. The file ran appears if something runs it, so a test can prove that
// nothing did.
func FakeApp(t *testing.T, version string) (chrome, ran string) {
	t.Helper()
	dir := t.TempDir()
	contents := filepath.Join(dir, "Fake.app", "Contents")
	if err := os.MkdirAll(filepath.Join(contents, "MacOS"), 0o700); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>
`
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o600); err != nil {
		t.Fatal(err)
	}
	ran = filepath.Join(dir, "chrome-ran")
	chrome = filepath.Join(contents, "MacOS", "Fake")
	if err := os.WriteFile(chrome, []byte("#!/bin/sh\ntouch '"+ran+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return chrome, ran
}
