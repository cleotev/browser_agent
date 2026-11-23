//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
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
		{"157.0.8103.79", true, false},
		{"158.0.8127.36", true, false},
		{"158.0.8127.37", true, true},
		{"158.1.0.0", true, true},
		{"159.0.0.0", true, true},
		{"", false, false},
		{"garbage", false, false},
		{"156.0.8078", false, false},
		{"156.0.8078.x", false, false},
		{"156.0.8078.-1", false, false},
	}
	for _, c := range cases {
		note, err := checkVersion(c.version)
		if (err == nil) != c.pass || (note != "") != c.note {
			t.Errorf("checkVersion(%q) = %q, %v", c.version, note, err)
		}
	}
}

func TestChromeVersion(t *testing.T) {
	chrome, _ := gatetest.FakeApp(t, "156.0.8078.80")
	got, err := chromeVersion(chrome)
	if err != nil || got != "156.0.8078.80" {
		t.Fatalf("chromeVersion = %q, %v", got, err)
	}
	if got, err := chromeVersion("/bin/ls"); err == nil {
		t.Errorf("chromeVersion outside a bundle = %q", got)
	}
}

func grantsOf(g Grants) func() (Grants, error) {
	return func() (Grants, error) { return g, nil }
}

// preflightBed passes every check unless a test changes it.
func preflightBed(t *testing.T) (PreflightOptions, *bytes.Buffer, *bool) {
	t.Helper()
	var out bytes.Buffer
	selfTest := false
	chrome, _ := gatetest.FakeApp(t, "156.0.8078.80")
	return PreflightOptions{
		Grants:   grantsOf(Grants{accessibility: true, screenRecording: true, cliclick: true, frontKnown: true, defaultBrowser: ChromeBundleID}),
		Chrome:   chrome,
		Out:      &out,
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
	for _, want := range []string{"PASS accessibility", "PASS screen recording", "PASS screen unlocked", "PASS default browser\n",
		"PASS Chrome version: 156.0.8078.80", "PASS cliclick\n", "PASS front pid\n", "PASS self-test"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

func TestPreflightMissingGrantNeedsPerson(t *testing.T) {
	o, out, selfTest := preflightBed(t)
	o.Grants = grantsOf(Grants{screenRecording: true, cliclick: true, frontKnown: true, defaultBrowser: ChromeBundleID})
	if err := Preflight(o); !errors.Is(err, errPreflight) {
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
	o.Grants = grantsOf(Grants{accessibility: true, screenRecording: true, screenLocked: true, cliclick: true, frontKnown: true, defaultBrowser: ChromeBundleID})
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{"FAIL screen unlocked", "NEEDS PERSON: unlock the screen"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

// Only a person can change the default browser, so another id or none asks a person.
// An output with no line is an old uidrive, which a person in System Settings
// cannot fix. No case starts a Chrome. The id of Chrome passes in any letter case.
func TestPreflightDefaultBrowser(t *testing.T) {
	for _, c := range []struct {
		browser string
		want    string
		person  bool
	}{
		{ChromeBundleID, "PASS default browser\n", false},
		{strings.ToLower(ChromeBundleID), "PASS default browser\n", false},
		{"com.apple.Safari", "FAIL default browser: com.apple.Safari\n", true},
		{"none", "FAIL default browser: none\n", true},
		{"", "FAIL default browser: uidrive check printed no default_browser line, run make gate-tools\n", false},
	} {
		t.Run(c.browser, func(t *testing.T) {
			o, out, selfTest := preflightBed(t)
			o.Grants = grantsOf(Grants{accessibility: true, screenRecording: true, cliclick: true, frontKnown: true, defaultBrowser: c.browser})
			pass := strings.HasPrefix(c.want, "PASS")
			if err := Preflight(o); pass != (err == nil) || (!pass && !errors.Is(err, errPreflight)) {
				t.Fatalf("err = %v", err)
			}
			if *selfTest != pass {
				t.Errorf("the self-test ran: %v, want %v", *selfTest, pass)
			}
			wantLines(t, out.String(), "PASS screen unlocked\n"+c.want)
			if !pass {
				wantLines(t, out.String(), "SKIP self-test: a check failed\n")
			}
			if got := strings.Contains(out.String(), "NEEDS PERSON: "+needDefaultBrowser+"\n"); got != c.person {
				t.Errorf("a person asked %v, want %v: %q", got, c.person, out.String())
			}
			if !c.person && strings.Contains(out.String(), "NEEDS PERSON") {
				t.Errorf("the output asks a person: %q", out.String())
			}
		})
	}
}

func TestPreflightNoCliclick(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Grants = grantsOf(Grants{accessibility: true, screenRecording: true, defaultBrowser: ChromeBundleID})
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "FAIL cliclick") {
		t.Errorf("output = %q", out.String())
	}
}

// A guard refuses every key if the front pid is unknown, so no Chrome may start.
func TestPreflightFrontUnknownStopsBeforeChrome(t *testing.T) {
	o, out, ran := preflightBed(t)
	o.Grants = grantsOf(Grants{accessibility: true, screenRecording: true, cliclick: true, defaultBrowser: ChromeBundleID})
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	if *ran {
		t.Error("the self-test ran")
	}
	for _, want := range []string{"FAIL front pid: uidrive front cannot read the front pid", "SKIP self-test: a check failed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
	if strings.Contains(out.String(), "NEEDS PERSON") {
		t.Errorf("no grant fixes this, but the output asks a person: %q", out.String())
	}
}

func TestPreflightUidriveMissing(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Grants = func() (Grants, error) { return Grants{}, errors.New("no uidrive") }
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	for _, name := range []string{"accessibility", "screen recording", "screen unlocked", "default browser", "cliclick", "front pid"} {
		if want := "FAIL " + name + ": no uidrive"; !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

func TestPreflightOldChrome(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Chrome, _ = gatetest.FakeApp(t, "155.0.0.0")
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "FAIL Chrome version") {
		t.Errorf("output = %q", out.String())
	}
}

func TestPreflightNewerChromeNotes(t *testing.T) {
	o, out, _ := preflightBed(t)
	o.Chrome, _ = gatetest.FakeApp(t, "159.0.0.0")
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "PASS Chrome version: 159.0.0.0, newer than the tested 158.0.8127.36") {
		t.Errorf("output = %q", out.String())
	}
}

func TestPreflightDryRunFailureNonZero(t *testing.T) {
	o, out, selfTest := preflightBed(t)
	o.DryRun = true
	o.Grants = func() (Grants, error) { return Grants{}, errors.New("check failed") }
	if err := Preflight(o); !errors.Is(err, errPreflight) {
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
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "FAIL self-test: broke") {
		t.Errorf("output = %q", out.String())
	}
}

// A self-test that fails while the screen locked names the lock first, and asks a person
// to unlock, as the lock check before it does (issue 91). A lock read that fails, or an
// open screen, keeps the plain error.
func TestPreflightSelfTestFailureWithLock(t *testing.T) {
	for _, c := range []struct {
		name   string
		locked bool
		err    error
		want   string
		person bool
	}{
		{"the screen locked", true, nil, "FAIL self-test: the screen locked; the self-test saw: no Cancel button\n", true},
		{"the screen is open", false, nil, "FAIL self-test: no Cancel button\n", false},
		{"no lock read", true, errors.New("no uidrive"), "FAIL self-test: no Cancel button\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			o, out, _ := preflightBed(t)
			first, reads := o.Grants, 0
			o.Grants = func() (Grants, error) {
				reads++
				if reads == 1 {
					return first()
				}
				g, _ := first()
				g.screenLocked = c.locked
				return g, c.err
			}
			o.SelfTest = func() error { return errors.New("no Cancel button") }
			if err := Preflight(o); !errors.Is(err, errPreflight) {
				t.Fatalf("err = %v", err)
			}
			if reads != 2 {
				t.Errorf("%d reads of the grants, want 2", reads)
			}
			wantLines(t, out.String(), c.want)
			if got := strings.Contains(out.String(), "NEEDS PERSON: "+needUnlock); got != c.person {
				t.Errorf("unlock asked %v, want %v: %q", got, c.person, out.String())
			}
		})
	}
}

// prefsBed adds two fixture files to a bed. A test moves the first one.
func prefsBed(t *testing.T) (PreflightOptions, *bytes.Buffer, *bool, PrefsFile) {
	t.Helper()
	o, out, selfTest := preflightBed(t)
	moved := prefsFixture(t, "prefs-file")
	o.PrefsFiles = []PrefsFile{moved, prefsFixture(t, "panel-file")}
	return o, out, selfTest, moved
}

// movedLine and stillLine are the lines of a bed with the first file moved to later.
var (
	later     = prefsAt.Add(time.Second)
	movedLine = "NOTE prefs-file: moved during the preflight, " + prefsAtText +
		" to 2026-11-06T12:04:57.123456789Z" + movedTail + "\n"
	stillLine = "NOTE panel-file: no move during the preflight, " + lastMovedText + "\n"
)

func wantLines(t *testing.T, out string, lines ...string) {
	t.Helper()
	for _, want := range lines {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %q", want, out)
		}
	}
}

func TestPreflightDryRunNotesPrefsFile(t *testing.T) {
	o, out, selfTest, _ := prefsBed(t)
	o.DryRun = true
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	if *selfTest {
		t.Error("the self-test ran")
	}
	wantLines(t, out.String(), "SKIP self-test\n", "NOTE prefs-file: "+lastMovedText+"\n", "NOTE panel-file: "+lastMovedText+"\n")
}

func TestPreflightNoMoveNote(t *testing.T) {
	o, out, selfTest, _ := prefsBed(t)
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	if !*selfTest {
		t.Error("no self-test")
	}
	wantLines(t, out.String(), "PASS self-test\n", "NOTE prefs-file: no move during the preflight, "+lastMovedText+"\n", stillLine)
}

// The real Chrome can move this file, so a move must not make the gate depend on it.
func TestPreflightMoveIsNoFailure(t *testing.T) {
	o, out, _, moved := prefsBed(t)
	o.SelfTest = func() error { setFileTime(t, moved.Path, later); return nil }
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	wantLines(t, out.String(), "PASS self-test\n", movedLine, stillLine)
}

func TestPreflightFailedCheckStillNotes(t *testing.T) {
	o, out, selfTest, _ := prefsBed(t)
	o.Grants = grantsOf(Grants{screenRecording: true, cliclick: true, frontKnown: true, defaultBrowser: ChromeBundleID})
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	if *selfTest {
		t.Error("the self-test ran")
	}
	wantLines(t, out.String(), "SKIP self-test: a check failed\n", "NOTE prefs-file: "+lastMovedText+"\n", "NOTE panel-file: "+lastMovedText+"\n")
}

func TestPreflightSelfTestFailureNotesMove(t *testing.T) {
	o, out, _, moved := prefsBed(t)
	o.SelfTest = func() error { setFileTime(t, moved.Path, later); return errors.New("broke") }
	if err := Preflight(o); !errors.Is(err, errPreflight) {
		t.Fatalf("err = %v", err)
	}
	wantLines(t, out.String(), "FAIL self-test: broke\n", movedLine, stillLine)
}

// The first stamp comes before the checks, so a move during a check shows.
func TestPreflightFirstStampBeforeChecks(t *testing.T) {
	o, out, _, moved := prefsBed(t)
	grants := o.Grants
	o.Grants = func() (Grants, error) { setFileTime(t, moved.Path, later); return grants() }
	if err := Preflight(o); err != nil {
		t.Fatal(err)
	}
	wantLines(t, out.String(), movedLine, stillLine)
}

func TestPreflightMissingPrefsFile(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		o, out, _ := preflightBed(t)
		o.DryRun = dryRun
		o.PrefsFiles = []PrefsFile{{Label: "prefs-file", Path: filepath.Join(t.TempDir(), "none")}}
		if err := Preflight(o); err != nil {
			t.Fatalf("dry run %t: %v", dryRun, err)
		}
		wantLines(t, out.String(), "NOTE prefs-file: "+noFileText+"\n")
	}
}

func TestPreflightNoFileListNoLine(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		o, out, _ := preflightBed(t)
		o.DryRun = dryRun
		if err := Preflight(o); err != nil {
			t.Fatalf("dry run %t: %v", dryRun, err)
		}
		if strings.Contains(out.String(), "NOTE") {
			t.Errorf("dry run %t: output = %q", dryRun, out.String())
		}
	}
}
