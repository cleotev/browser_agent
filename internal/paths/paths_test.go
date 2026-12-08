package paths

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/cleotev/browser_agent/internal/install"
)

// These tests compute paths as strings only. No test opens, makes, or lists a
// path under the real home or the real Chrome folder. realHome comes from
// user.Current and only builds expected values.

const (
	childEnv  = "LBA_PATHS_CHILD"
	samplePID = 4242
	fakeHome  = "/tmp/fake" // Never made. Only the child sees it, as HOME.

	testRootDir = "/lba-test-root"
	chromeHome  = "/lba-chrome-home"
)

// errorPaths lists every function that can return an error, by name.
var errorPaths = map[string]func() (string, error){
	"Home":            Home,
	"StateDir":        StateDir,
	"SocketDir":       SocketDir,
	"ConfigDir":       ConfigDir,
	"ConfigPath":      ConfigPath,
	"UserPolicyPath":  UserPolicyPath,
	"AccountsPath":    AccountsPath,
	"AuditPath":       AuditPath,
	"AuditOldPath":    AuditOldPath,
	"PairingPath":     PairingPath,
	"PairingLockPath": PairingLockPath,
	"RecordingsDir":   RecordingsDir,
	"LocalStatePath":  LocalStatePath,
	"RegistrationDir": RegistrationDir,
	"SocketPath":      func() (string, error) { return SocketPath(samplePID) },
}

// pathValues returns the value of every path function, by name.
func pathValues() (map[string]string, error) {
	values := map[string]string{"ChromePath": ChromePath(), "OrgPolicyPath": OrgPolicyPath()}
	for name, fn := range errorPaths {
		v, err := fn()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		values[name] = v
	}
	return values, nil
}

// TestMain prints the path values and exits in a child process, because
// user.Current is cached and only a new process can show the effect of HOME.
func TestMain(m *testing.M) {
	if os.Getenv(childEnv) != "1" {
		os.Exit(m.Run())
	}
	values, err := pathValues()
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(values)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// clearEnv sets the three variables to empty, which means unset.
func clearEnv(t *testing.T) {
	t.Helper()
	t.Setenv("LBA_HOME", "")
	t.Setenv("LBA_TEST_ROOT", "")
	t.Setenv("LBA_TEST_CHROME_HOME", "")
}

// allPaths returns all path values in a map.
func allPaths(t *testing.T) map[string]string {
	t.Helper()
	values, err := pathValues()
	if err != nil {
		t.Fatal(err)
	}
	return values
}

// realHome returns the real home of the test user, for expected values only.
func realHome(t *testing.T) string {
	t.Helper()
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	return u.HomeDir
}

// realLayout returns the value of every path with the environment cleared.
func realLayout(t *testing.T) map[string]string {
	t.Helper()
	home := realHome(t)
	state := home + "/Library/Application Support/lba"
	chrome := home + "/Library/Application Support/Google/Chrome"
	return map[string]string{
		"Home":            home,
		"StateDir":        state,
		"SocketDir":       state + "/sock",
		"ConfigDir":       home + "/.config/lba",
		"ConfigPath":      home + "/.config/lba/config",
		"UserPolicyPath":  home + "/.config/lba/policy.md",
		"AccountsPath":    home + "/.config/lba/accounts.md",
		"OrgPolicyPath":   "/Library/Application Support/lba/policy.md",
		"AuditPath":       state + "/audit.jsonl",
		"AuditOldPath":    state + "/audit.jsonl.1",
		"PairingPath":     state + "/pairing.json",
		"PairingLockPath": state + "/pairing.lock",
		"RecordingsDir":   state + "/recordings",
		"LocalStatePath":  chrome + "/Local State",
		"RegistrationDir": chrome + "/NativeMessagingHosts",
		"SocketPath":      fmt.Sprintf("%s/sock/%d.sock", state, samplePID),
		"ChromePath":      "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	}
}

// wantPaths fails the test once for each name whose value differs.
func wantPaths(t *testing.T, got, want map[string]string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if got[name] != want[name] {
			t.Errorf("%s = %q, want %q", name, got[name], want[name])
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d values, want %d", len(got), len(want))
	}
}

// wantNames fails the test unless err is set and its text holds s.
func wantNames(t *testing.T, err error, s string) {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error, want one that names %q", s)
	}
	if !strings.Contains(err.Error(), s) {
		t.Fatalf("error %q does not name %q", err, s)
	}
}

// setUser replaces currentUser until the test ends.
func setUser(t *testing.T, fn func() (*user.User, error)) {
	t.Helper()
	old := currentUser
	currentUser = fn
	t.Cleanup(func() { currentUser = old })
}

// wantLongPath fails the test unless err is ErrSocketPathLong.
func wantNoChromeEnv(t *testing.T) {
	t.Helper()
	if got := ChromeEnv(); len(got) != 0 {
		t.Fatalf("ChromeEnv = %q, want empty", got)
	}
}

func wantLongPath(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrSocketPathLong) {
		t.Fatalf("got %v, want ErrSocketPathLong", err)
	}
}

// pathOfLen returns a path of exactly n bytes.
func pathOfLen(n int) string {
	return "/" + strings.Repeat("r", n-1)
}

func TestPathsIgnoreFakeHOME(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "HOME="+fakeHome, childEnv+"=1",
		"LBA_HOME=", "LBA_TEST_ROOT=", "LBA_TEST_CHROME_HOME=")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("child: %v: %s", err, stderr.String())
	}
	var got map[string]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("child output %q: %v", out, err)
	}
	if realHome(t) == fakeHome {
		t.Fatalf("the real home is %s, so this test proves nothing", fakeHome)
	}
	wantPaths(t, got, realLayout(t))
}

func TestRealLayout(t *testing.T) {
	clearEnv(t)
	wantPaths(t, allPaths(t), realLayout(t))
}

func TestLBAHomeMovesConfigOnly(t *testing.T) {
	clearEnv(t)
	const dir = "/lba-home-test"
	t.Setenv("LBA_HOME", dir)
	want := realLayout(t)
	want["ConfigDir"] = dir
	want["ConfigPath"] = dir + "/config"
	want["UserPolicyPath"] = dir + "/policy.md"
	want["AccountsPath"] = dir + "/accounts.md"
	wantPaths(t, allPaths(t), want)
}

func TestLBAHomeEmptyIsUnset(t *testing.T) {
	clearEnv(t)
	got, err := ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := realHome(t) + "/.config/lba"; got != want {
		t.Fatalf("ConfigDir = %q, want %q", got, want)
	}
}

func TestLBAHomeTrailingSlash(t *testing.T) {
	clearEnv(t)
	t.Setenv("LBA_HOME", "/lba-home-test//sub/")
	got, err := ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := "/lba-home-test/sub"; got != want {
		t.Fatalf("ConfigDir = %q, want %q", got, want)
	}
}

func TestLBAHomeRelativeIsError(t *testing.T) {
	for _, value := range []string{"rel/dir", ".", "~/lba"} {
		t.Run(value, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("LBA_HOME", value)
			got, err := ConfigDir()
			wantNames(t, err, value)
			if got != "" {
				t.Fatalf("ConfigDir = %q with an error", got)
			}
			got, err = ConfigPath()
			wantNames(t, err, value)
			if got != "" {
				t.Fatalf("ConfigPath = %q with an error", got)
			}
		})
	}
}

func TestHomeUserError(t *testing.T) {
	clearEnv(t)
	sentinel := errors.New("no such user")
	setUser(t, func() (*user.User, error) { return nil, sentinel })
	for name, fn := range errorPaths {
		t.Run(name, func(t *testing.T) {
			got, err := fn()
			if !errors.Is(err, sentinel) {
				t.Fatalf("got %q, %v, want the user error", got, err)
			}
		})
	}
}

func TestHomeEmptyDir(t *testing.T) {
	clearEnv(t)
	setUser(t, func() (*user.User, error) { return &user.User{}, nil })
	for name, fn := range errorPaths {
		t.Run(name, func(t *testing.T) {
			got, err := fn()
			wantNames(t, err, "no home folder")
			if got != "" {
				t.Fatalf("got %q with an error", got)
			}
		})
	}
}

func TestSocketPathBoundary(t *testing.T) {
	const name = "/12345.sock"
	tests := []struct {
		size int
		long bool
	}{
		{102, false},
		{103, false},
		{104, true},
		{300, true},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.size), func(t *testing.T) {
			dir := pathOfLen(tt.size - len(name))
			got, err := socketPathIn(dir, 12345)
			if !tt.long {
				if err != nil {
					t.Fatal(err)
				}
				if len(got) != tt.size {
					t.Fatalf("path is %d bytes, want %d", len(got), tt.size)
				}
				return
			}
			wantLongPath(t, err)
			wantNames(t, err, dir+name)
			if strings.Contains(err.Error(), "invalid argument") {
				t.Fatalf("error %q has the bare kernel text", err)
			}
		})
	}
}

func TestSocketLimitMatchesKernel(t *testing.T) {
	t.Chdir(t.TempDir())
	fits := strings.Repeat("s", maxSocketPath)
	l, err := net.Listen("unix", fits)
	if err != nil {
		t.Fatalf("%d bytes: %v", len(fits), err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	over := strings.Repeat("s", maxSocketPath+1)
	l, err = net.Listen("unix", over)
	if err == nil {
		l.Close()
		t.Fatalf("%d bytes bound, want EINVAL", len(over))
	}
	if !errors.Is(err, syscall.EINVAL) {
		t.Fatalf("%d bytes: got %v, want EINVAL", len(over), err)
	}
}

func TestSocketPathPerPID(t *testing.T) {
	clearEnv(t)
	first, err := SocketPath(100)
	if err != nil {
		t.Fatal(err)
	}
	second, err := SocketPath(200)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("two pids gave one path: %s", first)
	}
	if filepath.Dir(first) != filepath.Dir(second) {
		t.Fatalf("two folders: %s and %s", first, second)
	}
	again, err := SocketPath(100)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("one pid gave %s and %s", first, again)
	}
}

func TestShortRootRule(t *testing.T) {
	const pid = 99999 // The longest pid on macOS.
	longTempDir := "/var/folders/zz/zyxvpxvq6csfxvn_n0000000000000/T/" +
		"TestHostConnectsToEverySocket1234567890/001"
	tests := []struct {
		name string
		root string
		long bool
	}{
		{"81 bytes", pathOfLen(81), false},
		{"82 bytes", pathOfLen(82), true},
		{"long test name in TempDir", longTempDir, true},
		{"short root", "/tmp/lba", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := socketPathIn(filepath.Join(tt.root, "state", "sock"), pid)
			if tt.long {
				wantLongPath(t, err)
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSocketPID(t *testing.T) {
	for _, tc := range []struct {
		name string
		pid  int
		ok   bool
	}{
		{"1.sock", 1, true},
		{"99999.sock", 99999, true},
		{"2147483647.sock", 2147483647, true},
		{"2147483648.sock", 0, false},
		{"4294967296.sock", 0, false},
		{"0.sock", 0, false},
		{"-1.sock", 0, false},
		{"+1.sock", 0, false},
		{"007.sock", 0, false},
		{".sock", 0, false},
		{"abc.sock", 0, false},
		{"1.sock.bak", 0, false},
		{"1", 0, false},
		{"", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pid, ok := SocketPID(tc.name)
			if pid != tc.pid || ok != tc.ok {
				t.Errorf("SocketPID(%q) = %d, %v, want %d, %v", tc.name, pid, ok, tc.pid, tc.ok)
			}
		})
	}
}

func TestSocketPIDMatchesSocketPath(t *testing.T) {
	clearEnv(t)
	for _, want := range []int{1, samplePID, 99999} {
		p, err := SocketPath(want)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := SocketPID(filepath.Base(p)); got != want || !ok {
			t.Errorf("SocketPID(Base(%q)) = %d, %v, want %d, true", p, got, ok, want)
		}
	}
}

// TestSeamStringsStayInTaggedFile keeps the harness strings out of a release
// build. Comments count too, so a plain text check is enough.
func TestSeamStringsStayInTaggedFile(t *testing.T) {
	const tagged = "testroot_lbatest.go"
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		found = found || name == tagged
		for _, s := range []string{"LBA_TEST_", "CFFIXED_USER_HOME"} {
			if has := strings.Contains(string(data), s); has != (name == tagged) {
				t.Errorf("%s: has %s = %v, want %v", name, s, has, name == tagged)
			}
		}
	}
	if !found {
		t.Fatalf("%s was not checked", tagged)
	}
}

// TestPrivacyNamesEachFile reads the privacy statement (#507). Each path of this package is a
// file or a folder that LBA writes or reads, so a new path fails this test until
// docs/user/PRIVACY.md names it. Home is the home of the user and ChromePath is the Chrome
// program: neither is a file of LBA. A socket name holds the pid of its daemon.
func TestPrivacyNamesEachFile(t *testing.T) {
	clearEnv(t)
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "user", "PRIVACY.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"the registration file":  filepath.Base(install.File(".")),
		"the full OrgPolicyPath": OrgPolicyPath(),
	}
	for name, path := range allPaths(t) {
		switch name {
		case "Home", "ChromePath":
		case "SocketPath":
			want[name] = "<pid>" + socketSuffix
		default:
			want[name] = filepath.Base(path)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if !namesPath(string(data), want[name]) {
			t.Errorf("docs/user/PRIVACY.md does not name %s (%q)", name, want[name])
		}
	}
}

// namesPath reports whether doc names the path part part as a whole: after a slash or a
// backtick, and before a slash or a backtick. A plain substring match would pass "sock" on
// the word "socket", "config" on "config folder", and "audit.jsonl" on "audit.jsonl.1".
func namesPath(doc, part string) bool {
	return regexp.MustCompile("[/`]" + regexp.QuoteMeta(part) + "[/`]").MatchString(doc)
}

// TestUninstallGuideNamesEachFile reads the uninstall guide (#506). Each file and folder of
// LBA must have its step in docs/user/UNINSTALL.md, so a new path of this package fails here
// until the guide names it, or until skip below lists it. The registration file is named by
// internal/install, in the folder of RegistrationDir. The organization file is outside the
// home folder, so the guide names its full path.
func TestUninstallGuideNamesEachFile(t *testing.T) {
	clearEnv(t)
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "user", "UNINSTALL.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Home, ChromePath, and LocalStatePath are no files of LBA. A socket goes with its
	// folder, and the guide names the three folders StateDir, ConfigDir, and RegistrationDir
	// by their full paths, whose last part "lba" or "NativeMessagingHosts" says nothing.
	skip := map[string]bool{"Home": true, "ChromePath": true, "LocalStatePath": true, "SocketPath": true,
		"StateDir": true, "ConfigDir": true, "RegistrationDir": true}
	paths := allPaths(t)
	want := map[string]string{
		"the registration file":  filepath.Base(install.File(paths["RegistrationDir"])),
		"the full OrgPolicyPath": OrgPolicyPath(),
	}
	for name, path := range paths {
		if !skip[name] {
			want[name] = filepath.Base(path)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if !namesPath(string(data), want[name]) {
			t.Errorf("docs/user/UNINSTALL.md does not name %s (%q)", name, want[name])
		}
	}

	t.Run("a word that holds the name is no name", func(t *testing.T) {
		if namesPath("the socket folder, `audit.jsonl.1`, the config folder", "sock") ||
			namesPath("`audit.jsonl.1`", "audit.jsonl") || namesPath("the config folder", "config") {
			t.Error("namesPath passed a longer word")
		}
		if !namesPath("`~/Library/Application Support/lba/sock`", "sock") || !namesPath("`config`", "config") {
			t.Error("namesPath missed a path part")
		}
	})
}
