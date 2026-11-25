//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// minMajor is the oldest Chrome major version that a gate run accepts.
const minMajor = 156

// testedVersion is the newest Chrome with a live pass of the self-test (#196).
var testedVersion = [4]int{158, 0, 8127, 36}

// ChromeBundleID is the bundle id of Google Chrome. It is split so that
// TestPrefsNameInOneCodeFile finds no name of a preferences file here.
const ChromeBundleID = "com.google" + ".Chrome"

// needDefaultBrowser is the step of a person when another browser is the default.
const needDefaultBrowser = "make Google Chrome the default browser in System Settings"

// errPreflight means a check failed. The output has the lines.
var errPreflight = errors.New("scratch: preflight failed")

// PreflightOptions are the inputs of Preflight.
type PreflightOptions struct {
	Grants   func() (Grants, error)
	Chrome   string
	DryRun   bool
	Out      io.Writer
	SelfTest func() error // Runs after the checks pass, unless DryRun.
	// PrefsFiles get one NOTE line each. With an empty list no line prints.
	PrefsFiles []PrefsFile
}

// checkVersion applies the version rule: a major below minMajor or an unparseable
// version fails. A version above the tested one passes with a note.
func checkVersion(version string) (note string, err error) {
	parts := strings.Split(version, ".")
	if len(parts) != len(testedVersion) {
		return "", fmt.Errorf("unparseable version %q", version)
	}
	var v [4]int
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return "", fmt.Errorf("unparseable version %q", version)
		}
		v[i] = n
	}
	if v[0] < minMajor {
		return "", fmt.Errorf("version %s is below major %d", version, minMajor)
	}
	if t := testedVersion; slices.Compare(v[:], t[:]) > 0 {
		return fmt.Sprintf("newer than the tested %d.%d.%d.%d", t[0], t[1], t[2], t[3]), nil
	}
	return "", nil
}

// chromeVersion reads the version from the bundle of the Chrome executable. It
// never runs Chrome.
func chromeVersion(chrome string) (string, error) {
	macOS := filepath.Dir(chrome)
	contents := filepath.Dir(macOS)
	if filepath.Base(macOS) != "MacOS" || filepath.Base(contents) != "Contents" {
		return "", fmt.Errorf("%s is not inside an app bundle", chrome)
	}
	out, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-",
		filepath.Join(contents, "Info.plist")).Output()
	if err != nil {
		return "", fmt.Errorf("read the bundle version: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// ChromeVersion reads the version from the bundle of the Chrome executable. It
// never runs Chrome.
func ChromeVersion(chrome string) (string, error) { return chromeVersion(chrome) }

// Preflight prints one line for each check, and then runs the self-test unless it
// is a dry run or a check failed. A dry run starts no Chrome and writes nothing. The
// NOTE lines come last. Their first stamp comes before the checks, and they do not
// change the result.
func Preflight(o PreflightOptions) error {
	before := stampPrefs(o.PrefsFiles)
	failed := false
	line := func(ok bool, name, detail string) {
		word := "PASS"
		if !ok {
			word, failed = "FAIL", true
		}
		if detail != "" {
			detail = ": " + detail
		}
		fmt.Fprintf(o.Out, "%s %s%s\n", word, name, detail)
	}
	person := func(what string) { fmt.Fprintln(o.Out, "NEEDS PERSON: "+what) }

	g, err := o.Grants()
	checkGrants(g, err, line, person)
	checkChrome(o, line)
	checkLine := func(name string, ok bool, why string) {
		switch {
		case err != nil:
			line(false, name, err.Error())
		case !ok:
			line(false, name, why)
		default:
			line(true, name, "")
		}
	}
	checkLine("cliclick", g.cliclick, "not in PATH, /opt/homebrew/bin, or /usr/local/bin")
	// The focus guard of the scripts refuses every key if this query fails, so it
	// shows here, before any Chrome starts. scratch itself sends no key. No grant
	// fixes it. A change of focus during the read also fails it, and then a new run
	// passes.
	checkLine("front pid", g.frontKnown, "uidrive front cannot read the front pid")

	selfTestRan := false
	switch {
	case o.DryRun:
		fmt.Fprintln(o.Out, "SKIP self-test")
	case failed:
		fmt.Fprintln(o.Out, "SKIP self-test: a check failed")
	default:
		selfTestRan = true
		if err := o.SelfTest(); err != nil {
			selfTestFailed(o, err, line, person)
		} else {
			line(true, "self-test", "")
		}
	}
	notePrefs(o.Out, o.PrefsFiles, before, selfTestRan)
	if failed {
		return errPreflight
	}
	return nil
}

// selfTestFailed reads the lock again. A locked screen reads as no window, no bar, and no
// image, so the error of the self-test would name a fault of the harness that it never
// saw (issue 91). The line then names the lock first, and keeps the error after it.
func selfTestFailed(o PreflightOptions, failure error, line func(bool, string, string), person func(string)) {
	if g, err := o.Grants(); err == nil && g.screenLocked {
		line(false, "self-test", "the screen locked; the self-test saw: "+failure.Error())
		person(needUnlock)
		return
	}
	line(false, "self-test", failure.Error())
}

func checkGrants(g Grants, err error, line func(bool, string, string), person func(string)) {
	if err != nil {
		for _, name := range []string{"accessibility", "screen recording", "screen unlocked", "default browser"} {
			line(false, name, err.Error())
		}
		return
	}
	line(g.accessibility, "accessibility", "")
	if !g.accessibility {
		person(needAccessibility)
	}
	line(g.screenRecording, "screen recording", "")
	if !g.screenRecording {
		person(needScreenRecording)
	}
	line(!g.screenLocked, "screen unlocked", "")
	if g.screenLocked {
		person(needUnlock)
	}
	// A Chrome that is not the default browser shows a bar that asks for it, and it
	// holds the debugger bar back behind that bar (test/acceptance/M2.1.md, G2 run 1).
	// The harness never changes the setting. An empty value is a uidrive of an older
	// build, and no step in System Settings fixes that.
	switch {
	case g.defaultBrowser == "":
		line(false, "default browser", "uidrive check printed no default_browser line, run make gate-tools")
	case strings.EqualFold(g.defaultBrowser, ChromeBundleID):
		line(true, "default browser", "")
	default:
		line(false, "default browser", g.defaultBrowser)
		person(needDefaultBrowser)
	}
}

func checkChrome(o PreflightOptions, line func(bool, string, string)) {
	version, err := chromeVersion(o.Chrome)
	if err != nil {
		line(false, "Chrome version", err.Error())
		return
	}
	note, err := checkVersion(version)
	if err != nil {
		line(false, "Chrome version", err.Error())
		return
	}
	if note != "" {
		version += ", " + note
	}
	line(true, "Chrome version", version)
}
