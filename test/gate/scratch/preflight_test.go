//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionRule(t *testing.T) {
	cases := []struct {
		version string
		pass    bool
		note    bool
	}{
		{"155.9.0.0", false, false},
		{"156.0.0.0", true, false},
		{"156.0.8078.79", true, false},
		{"156.0.8078.80", true, false},
		{"156.0.8078.81", true, true},
		{"156.1.0.0", true, true},
		{"157.0.0.0", true, true},
		{"", false, false},
		{"garbage", false, false},
		{"156.0.8078", false, false},
		{"156.0.8078.x", false, false},
		{"156.0.8078.-1", false, false},
	}
	for _, c := range cases {
		note, err := CheckVersion(c.version)
		if (err == nil) != c.pass || (note != "") != c.note {
			t.Errorf("CheckVersion(%q) = %q, %v", c.version, note, err)
		}
	}
}

// fakeApp makes an app bundle with a version and returns its executable path. It
// is never run.
func fakeApp(t *testing.T, version string) string {
	t.Helper()
	contents := filepath.Join(t.TempDir(), "Fake.app", "Contents")
	if err := os.MkdirAll(filepath.Join(contents, "MacOS"), 0o700); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>
`
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(contents, "MacOS", "Fake")
}

func TestChromeVersion(t *testing.T) {
	got, err := ChromeVersion(fakeApp(t, "156.0.8078.80"))
	if err != nil || got != "156.0.8078.80" {
		t.Fatalf("ChromeVersion = %q, %v", got, err)
	}
	if got, err := ChromeVersion("/bin/ls"); err == nil {
		t.Errorf("ChromeVersion outside a bundle = %q", got)
	}
}

// preflightBed passes every check unless a test changes it.
func preflightBed(t *testing.T) (PreflightOptions, *bytes.Buffer, *bool) {
	t.Helper()
	var out bytes.Buffer
	selfTest := false
	return PreflightOptions{
		Driver:   &fakeDriver{grants: Grants{Accessibility: true, ScreenRecording: true}},
		Chrome:   fakeApp(t, "156.0.8078.80"),
		Out:      &out,
		Cliclick: func() (string, error) { return "/x/cliclick", nil },
		SelfTest: func() error { selfTest = true; return nil },
	}, &out, &selfTest
}

func TestPreflightAllPass(t *testing.T) {
	o, out, selfTest := preflightBed(t)
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	if !*selfTest {
		t.Error("no self-test")
	}
	for _, want := range []string{"PASS accessibility", "PASS screen recording", "PASS screen unlocked",
		"PASS Chrome version: 156.0.8078.80", "PASS cliclick: /x/cliclick", "PASS self-test"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

func TestPreflightMissingGrantNeedsPerson(t *testing.T) {
	o, out, selfTest := preflightBed(t)
	o.Driver = &fakeDriver{grants: Grants{ScreenRecording: true}}
	if err := Preflight(o); !errors.Is(err, ErrPreflight) {
		t.Fatalf("err = %v", err)
	}
	if *selfTest {
		t.Error("the self-test ran")
	}
	for _, want := range []string{"FAIL accessibility", "NEEDS PERSON: grant Accessibility"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

func TestPreflightLockedScreen(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Driver = &fakeDriver{grants: Grants{Accessibility: true, ScreenRecording: true, ScreenLocked: true}}
	if err := Preflight(o); !errors.Is(err, ErrPreflight) {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{"FAIL screen unlocked", "NEEDS PERSON: unlock the screen"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

func TestPreflightNoCliclick(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Cliclick = func() (string, error) { return "", errors.New("not found") }
	if err := Preflight(o); !errors.Is(err, ErrPreflight) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "FAIL cliclick: not found") {
		t.Errorf("output = %q", out.String())
	}
}

func TestPreflightUidriveMissing(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Driver, o.DriverErr = nil, errors.New("no uidrive")
	if err := Preflight(o); !errors.Is(err, ErrPreflight) {
		t.Fatalf("err = %v", err)
	}
	for _, name := range []string{"accessibility", "screen recording", "screen unlocked"} {
		if want := "FAIL " + name + ": no uidrive"; !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

func TestPreflightOldChrome(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Chrome = fakeApp(t, "155.0.0.0")
	if err := Preflight(o); !errors.Is(err, ErrPreflight) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "FAIL Chrome version") {
		t.Errorf("output = %q", out.String())
	}
}

func TestPreflightNewerChromeNotes(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Chrome = fakeApp(t, "157.0.0.0")
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "PASS Chrome version: 157.0.0.0, newer than the tested") {
		t.Errorf("output = %q", out.String())
	}
}

func TestPreflightDryRunFailureNonZero(t *testing.T) {
	o, out, selfTest := preflightBed(t)
	o.DryRun = true
	o.Driver = &fakeDriver{checkErr: errors.New("check failed")}
	if err := Preflight(o); !errors.Is(err, ErrPreflight) {
		t.Fatalf("err = %v", err)
	}
	if *selfTest {
		t.Error("the self-test ran")
	}
	if !strings.Contains(out.String(), "SKIP self-test") {
		t.Errorf("output = %q", out.String())
	}
}

func TestPreflightDryRunPassSkips(t *testing.T) {
	o, out, selfTest := preflightBed(t)
	o.DryRun = true
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	if *selfTest || !strings.Contains(out.String(), "SKIP self-test\n") {
		t.Errorf("self-test %v, output %q", *selfTest, out.String())
	}
}

func TestPreflightSelfTestFailure(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.SelfTest = func() error { return errors.New("broke") }
	if err := Preflight(o); !errors.Is(err, ErrPreflight) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "FAIL self-test: broke") {
		t.Errorf("output = %q", out.String())
	}
}

func TestFindCliclickSearchesDirs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "cliclick")
	if err := os.WriteFile(file, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	old := cliclickDirs
	t.Cleanup(func() { cliclickDirs = old })

	cliclickDirs = []string{dir}
	if got, err := FindCliclick(); err != nil || got != file {
		t.Errorf("FindCliclick = %q, %v", got, err)
	}
	cliclickDirs = nil
	if got, err := FindCliclick(); err == nil {
		t.Errorf("FindCliclick = %q, want an error", got)
	}
}
