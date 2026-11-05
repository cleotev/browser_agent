//go:build lbatest

package paths

import (
	"errors"
	"fmt"
	"os/user"
	"slices"
	"testing"
)

const (
	testRootDir  = "/lba-test-root"
	chromeHome   = "/lba-chrome-home"
	mirroredData = chromeHome + "/Library/Application Support/Google/Chrome"
)

// rootLayout returns the value of every path under testRootDir.
func rootLayout(t *testing.T) map[string]string {
	t.Helper()
	state := testRootDir + "/state"
	return map[string]string{
		"Home":            realHome(t), // Never moved.
		"StateDir":        state,
		"SocketDir":       testRootDir + "/sock",
		"ConfigDir":       testRootDir + "/config",
		"AuditPath":       state + "/audit.jsonl",
		"PairingPath":     state + "/pairing.json",
		"PairingLockPath": state + "/pairing.lock",
		"LocalStatePath":  testRootDir + "/chrome/Local State",
		"RegistrationDir": testRootDir + "/chrome/NativeMessagingHosts",
		"SocketPath":      fmt.Sprintf("%s/sock/%d.sock", testRootDir, samplePID),
		"ChromePath":      testRootDir + "/bin/chrome",
	}
}

func TestRootMovesPaths(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_TEST_ROOT", testRootDir)
	wantPaths(t, allPaths(t), rootLayout(t))
}

// TestRootNeedsNoUser shows that a root run does not depend on the user lookup.
func TestRootNeedsNoUser(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_TEST_ROOT", testRootDir)
	want := rootLayout(t)
	setUser(t, func() (*user.User, error) { return nil, errors.New("no such user") })
	for name, fn := range errorPaths {
		if name == "Home" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			got, err := fn()
			if err != nil {
				t.Fatal(err)
			}
			if got != want[name] {
				t.Fatalf("got %q, want %q", got, want[name])
			}
		})
	}
}

func TestRootWinsOverLBAHome(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_TEST_ROOT", testRootDir)
	t.Setenv("LBA_HOME", "/lba-home-test")
	wantPaths(t, allPaths(t), rootLayout(t))
}

// TestEmptyRootIsUnset relies on clearEnv, which sets both variables to empty.
func TestEmptyRootIsUnset(t *testing.T) {
	clearEnv(t)
	wantPaths(t, allPaths(t), realLayout(t))
	if got := ChromeEnv(); len(got) != 0 {
		t.Fatalf("ChromeEnv = %q, want empty", got)
	}
}

func TestChromeHomeMovesChromePaths(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_TEST_CHROME_HOME", chromeHome)
	want := realLayout(t)
	want["LocalStatePath"] = mirroredData + "/Local State"
	want["RegistrationDir"] = mirroredData + "/NativeMessagingHosts"
	wantPaths(t, allPaths(t), want)
	if got, want := ChromeEnv(), []string{"CFFIXED_USER_HOME=" + chromeHome}; !slices.Equal(got, want) {
		t.Fatalf("ChromeEnv = %q, want %q", got, want)
	}
}

func TestChromeHomeWinsOverRoot(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_TEST_ROOT", testRootDir)
	t.Setenv("LBA_TEST_CHROME_HOME", chromeHome)
	want := rootLayout(t)
	want["LocalStatePath"] = mirroredData + "/Local State"
	want["RegistrationDir"] = mirroredData + "/NativeMessagingHosts"
	want["ChromePath"] = realLayout(t)["ChromePath"]
	wantPaths(t, allPaths(t), want)
}

func TestChromeEnvEmptyWithoutChromeHome(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_TEST_ROOT", testRootDir)
	if got := ChromeEnv(); len(got) != 0 {
		t.Fatalf("ChromeEnv = %q, want empty", got)
	}
}

func TestLongRootClearError(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_TEST_ROOT", pathOfLen(t, 88))
	_, err := SocketPath(99999)
	wantLongPath(t, err)
	t.Setenv("LBA_TEST_ROOT", pathOfLen(t, 87))
	if _, err := SocketPath(99999); err != nil {
		t.Fatal(err)
	}
}
