//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// minMajor is the oldest Chrome major version that a gate run accepts.
const minMajor = 156

// testedVersion is the Chrome of the spike (spec 17.1).
var testedVersion = [4]int{156, 0, 8078, 80}

// cliclickDirs are searched after PATH, because a make shell can have a short PATH.
var cliclickDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// ErrPreflight means a check failed. The output has the lines.
var ErrPreflight = errors.New("scratch: preflight failed")

// PreflightOptions are the inputs of Preflight.
type PreflightOptions struct {
	Driver    Driver // Nil if DriverErr says why.
	DriverErr error
	Chrome    string
	Stubext   string
	DryRun    bool
	Out       io.Writer
	Cliclick  func() (string, error) // Nil means FindCliclick.
	SelfTest  func() error           // Runs after the checks pass, unless DryRun.
}

// CheckVersion applies the version rule: a major below minMajor or an unparseable
// version fails. A version above the tested one passes with a note.
func CheckVersion(version string) (note string, err error) {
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
	for i := range v {
		if v[i] != testedVersion[i] {
			if v[i] > testedVersion[i] {
				return "newer than the tested 156.0.8078.80", nil
			}
			break
		}
	}
	return "", nil
}

// ChromeVersion reads the version from the bundle of the Chrome executable. It
// never runs Chrome.
func ChromeVersion(chrome string) (string, error) {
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

// FindCliclick searches PATH and then cliclickDirs.
func FindCliclick() (string, error) {
	if path, err := exec.LookPath("cliclick"); err == nil {
		return path, nil
	}
	for _, dir := range cliclickDirs {
		path := filepath.Join(dir, "cliclick")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("cliclick is not in PATH, /opt/homebrew/bin, or /usr/local/bin")
}

// Preflight prints one line for each check, and then runs the self-test unless it
// is a dry run or a check failed. A dry run starts no Chrome and writes nothing.
func Preflight(o PreflightOptions) error {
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

	checkGrants(o, line, person)
	checkChrome(o, line)
	find := o.Cliclick
	if find == nil {
		find = FindCliclick
	}
	if path, err := find(); err != nil {
		line(false, "cliclick", err.Error())
	} else {
		line(true, "cliclick", path)
	}

	switch {
	case o.DryRun:
		fmt.Fprintln(o.Out, "SKIP self-test")
	case failed:
		fmt.Fprintln(o.Out, "SKIP self-test: a check failed")
	default:
		if err := o.SelfTest(); err != nil {
			line(false, "self-test", err.Error())
		} else {
			line(true, "self-test", "")
		}
	}
	if failed {
		return ErrPreflight
	}
	return nil
}

func checkGrants(o PreflightOptions, line func(bool, string, string), person func(string)) {
	var g Grants
	err := o.DriverErr
	if err == nil {
		g, err = o.Driver.Check()
	}
	if err != nil {
		for _, name := range []string{"accessibility", "screen recording", "screen unlocked"} {
			line(false, name, err.Error())
		}
		return
	}
	line(g.Accessibility, "accessibility", "")
	if !g.Accessibility {
		person("grant Accessibility to the terminal in System Settings, Privacy & Security")
	}
	line(g.ScreenRecording, "screen recording", "")
	if !g.ScreenRecording {
		person("grant Screen Recording to the terminal in System Settings, Privacy & Security")
	}
	line(!g.ScreenLocked, "screen unlocked", "")
	if g.ScreenLocked {
		person("unlock the screen")
	}
}

func checkChrome(o PreflightOptions, line func(bool, string, string)) {
	version, err := ChromeVersion(o.Chrome)
	if err != nil {
		line(false, "Chrome version", err.Error())
		return
	}
	note, err := CheckVersion(version)
	if err != nil {
		line(false, "Chrome version", err.Error())
		return
	}
	if note != "" {
		version += ", " + note
	}
	line(true, "Chrome version", version)
}
