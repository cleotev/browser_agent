package doctor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

// The two addresses as literal texts, so a change of version.QuickStart or
// version.DocsBase fails this test (plan AM54).
const (
	quickStart = "https://github.com/cleotev/browser_agent#quick-start"
	wantGuide  = "The fault guide has more steps: https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md"
)

// names is the print order of the thirteen checks.
var names = []string{"program", "platform", "chrome", "registration", "profiles", "extension",
	"state folder", "socket folder", "socket path", "config folder", "secrets file", "user policy",
	"organization policy"}

// fixture is one install in a temporary folder, with each check ok.
type fixture struct {
	dir, exe, reg, state, sock, config, accounts, policy, org, localState string
}

// str returns a fact that gives s.
func str(s string) func() (string, error) { return func() (string, error) { return s, nil } }

// mkdir makes a folder with exactly this mode.
func mkdir(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// write writes a file with exactly this mode.
func write(t *testing.T, path, text string, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// newFixture returns a fixture and the facts of it, each check ok.
func newFixture(t *testing.T) (*fixture, *Facts) {
	t.Helper()
	dir := t.TempDir()
	fx := &fixture{
		dir:    dir,
		exe:    filepath.Join(dir, "bin", "lba"),
		reg:    filepath.Join(dir, "reg"),
		state:  filepath.Join(dir, "state"),
		sock:   filepath.Join(dir, "state", "sock"),
		config: filepath.Join(dir, "config"),
		org:    filepath.Join(dir, "org", "policy.md"),

		localState: filepath.Join(dir, "chrome", "Local State"),
	}
	fx.accounts = filepath.Join(fx.config, "accounts.md")
	fx.policy = filepath.Join(fx.config, "policy.md")
	mkdir(t, filepath.Dir(fx.exe), 0o700)
	write(t, fx.exe, "program", 0o700)
	if err := install.Register(fx.reg, fx.exe); err != nil {
		t.Fatal(err)
	}
	mkdir(t, fx.sock, 0o700)
	mkdir(t, fx.state, 0o700)
	mkdir(t, fx.config, 0o700)
	write(t, fx.accounts, "## example.com\n- **Password:** x\n", 0o600)
	write(t, fx.policy, "## Block\n- example.com\n", 0o600)
	f := &Facts{
		GOOS: "darwin", GOARCH: "arm64",
		MacOS:      str("26.6.2"),
		Executable: str(fx.exe),
		ChromeVer:  str("158.0.8127.108"),
		LocalState: str(fx.localState),
		Profiles: func() ([]launch.Entry, error) {
			return []launch.Entry{{Directory: "Default", Name: "Person 1"}}, nil
		},
		Extension:       func(string) Install { return Install{Version: version.Release} },
		RegistrationDir: str(fx.reg),
		StateDir:        str(fx.state),
		SocketDir:       str(fx.sock),
		SocketPath:      func() (int, error) { return 60, nil },
		ConfigDir:       str(fx.config),
		Config:          func() (config.Settings, []string) { return config.Settings{SecretsFile: fx.accounts}, nil },
		UserPolicy:      str(fx.policy),
		OrgPolicy:       fx.org,
		Tools:           map[string]bool{"navigate": true},
	}
	return fx, f
}

// run runs Report and returns its lines and its exit code.
func run(f *Facts) ([]string, int) {
	var out bytes.Buffer
	code := Report(*f, &out)
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"), code
}

// wantNames fails unless the lines name the thirteen checks in their order, each
// line of the form <status> <name>: <text>, and a fix line only after a fault.
func wantNames(t *testing.T, lines []string) {
	t.Helper()
	var got []string
	for i, line := range lines {
		if fix, ok := strings.CutPrefix(line, "  fix: "); ok {
			if i == 0 || !strings.HasPrefix(lines[i-1], "fault ") || fix == "" {
				t.Errorf("line %d: a fix line with no fault before it: %q", i+1, line)
			}
			continue
		}
		if line == wantGuide {
			continue
		}
		status, rest, _ := strings.Cut(line, " ")
		name, text, ok := strings.Cut(rest, ": ")
		if !slices.Contains([]string{"ok", "fault", "note"}, status) || !ok || text == "" {
			t.Errorf("line %d: %q is not <status> <name>: <text>", i+1, line)
			continue
		}
		if len(got) == 0 || got[len(got)-1] != name {
			got = append(got, name)
		}
	}
	if !slices.Equal(got, names) {
		t.Errorf("names = %q, want %q", got, names)
	}
}

func TestReportAllOK(t *testing.T) {
	fx, f := newFixture(t)
	lines, code := run(f)
	want := []string{
		fmt.Sprintf("ok program: lba %s, protocol %d, %s", version.Release, proto.ProtocolVersion, fx.exe),
		"ok platform: macOS 26.6.2, arm64",
		"ok chrome: Google Chrome 158.0.8127.108",
		"ok registration: " + install.File(fx.reg) + ", program " + fx.exe,
		"ok profiles: 1 profiles in " + fx.localState,
		"ok extension: Person 1 (Default), version " + version.Release,
		"ok state folder: " + fx.state + ", mode 0700",
		"ok socket folder: " + fx.sock + ", mode 0700",
		"ok socket path: 60 of 103 bytes",
		"ok config folder: " + fx.config,
		"ok secrets file: " + fx.accounts,
		"ok user policy: " + fx.policy + ", 1 rules",
		"ok organization policy: no file",
	}
	if code != 0 || !slices.Equal(lines, want) {
		t.Errorf("exit %d, lines\n%s\nwant exit 0, lines\n%s", code, strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	wantNames(t, lines)
}

// TestReport has one case for each fault and each note of the table of the spec part
// "lba doctor": the exact lines, the exit code, and the guide line after a fault.
func TestReport(t *testing.T) {
	// readFails gives the error of launch.ReadProfiles for an open that fails with errno.
	readFails := func(fx *fixture, errno syscall.Errno) func() ([]launch.Entry, error) {
		return func() ([]launch.Entry, error) {
			return nil, fmt.Errorf("%w: %w", launch.ErrLocalState, &fs.PathError{Op: "open", Path: fx.localState, Err: errno})
		}
	}
	twoProfiles := func() ([]launch.Entry, error) {
		return []launch.Entry{{Directory: "Default", Name: "Person 1"}, {Directory: "Profile 1", Name: "Work"}}, nil
	}
	fails := func(text string) func() (string, error) {
		return func() (string, error) { return "", errors.New(text) }
	}
	for _, tt := range []struct {
		name string
		edit func(t *testing.T, fx *fixture, f *Facts)
		want func(fx *fixture) []string
		code int
	}{
		// 1, program
		{"program path", func(_ *testing.T, _ *fixture, f *Facts) { f.Executable = fails("no path") },
			func(*fixture) []string {
				return []string{fmt.Sprintf("note program: lba %s, protocol %d, the path of this program cannot be read", version.Release, proto.ProtocolVersion)}
			}, 0},
		// 2, platform (UC5)
		{"amd64", func(_ *testing.T, _ *fixture, f *Facts) { f.GOARCH = "amd64" },
			func(*fixture) []string {
				return []string{"fault platform: this system is darwin on amd64", "  fix: LBA works on macOS 26 or later, on a Mac with Apple silicon."}
			}, 1},
		{"linux", func(_ *testing.T, _ *fixture, f *Facts) { f.GOOS = "linux" },
			func(*fixture) []string {
				return []string{"fault platform: this system is linux on arm64", "  fix: LBA works on macOS 26 or later, on a Mac with Apple silicon."}
			}, 1},
		{"old macOS", func(_ *testing.T, _ *fixture, f *Facts) { f.MacOS = func() (string, error) { return "15.7", nil } },
			func(*fixture) []string {
				return []string{"fault platform: macOS 15.7 is older than macOS 26", "  fix: LBA works on macOS 26 or later, on a Mac with Apple silicon."}
			}, 1},
		{"macOS 26.0", func(_ *testing.T, _ *fixture, f *Facts) { f.MacOS = func() (string, error) { return "26.0", nil } },
			func(*fixture) []string { return []string{"ok platform: macOS 26.0, arm64"} }, 0},
		{"no macOS version", func(_ *testing.T, _ *fixture, f *Facts) { f.MacOS = fails("sysctl") },
			func(*fixture) []string { return []string{"note platform: arm64, and the macOS version cannot be read"} }, 0},
		// 3, chrome (UC5)
		{"no Chrome", func(_ *testing.T, _ *fixture, f *Facts) {
			f.ChromeVer = func() (string, error) {
				return "", &fs.PathError{Op: "stat", Path: "/Applications/Google Chrome.app", Err: fs.ErrNotExist}
			}
		}, func(*fixture) []string {
			return []string{"fault chrome: Google Chrome is not in the Applications folder", "  fix: Install Google Chrome in the Applications folder."}
		}, 1},
		{"old Chrome", func(_ *testing.T, _ *fixture, f *Facts) {
			f.ChromeVer = str("124.0.6367.207")
		}, func(*fixture) []string {
			return []string{"fault chrome: Google Chrome 124.0.6367.207 is older than 125", "  fix: Update Google Chrome."}
		}, 1},
		{"Chrome 125", func(_ *testing.T, _ *fixture, f *Facts) {
			f.ChromeVer = str("125.0.1")
		}, func(*fixture) []string { return []string{"ok chrome: Google Chrome 125.0.1"} }, 0},
		{"no Chrome version", func(_ *testing.T, _ *fixture, f *Facts) {
			f.ChromeVer = func() (string, error) { return "", errNoVersion }
		}, func(*fixture) []string {
			return []string{"note chrome: Google Chrome is installed, and its version cannot be read"}
		}, 0},
		// 4, registration
		{"no registration", func(t *testing.T, fx *fixture, _ *Facts) { os.Remove(install.File(fx.reg)) },
			func(fx *fixture) []string {
				return []string{"fault registration: no file at " + install.File(fx.reg), "  fix: Run `lba register`."}
			}, 1},
		{"registration not JSON", func(t *testing.T, fx *fixture, _ *Facts) { write(t, install.File(fx.reg), "{", 0o644) },
			func(fx *fixture) []string {
				return []string{"fault registration: " + install.File(fx.reg) + " is not a registration file", "  fix: Run `lba register`."}
			}, 1},
		{"registration of another host", func(t *testing.T, fx *fixture, _ *Facts) {
			write(t, install.File(fx.reg), `{"name":"other.host","type":"stdio","path":"`+fx.exe+`"}`, 0o644)
		}, func(fx *fixture) []string {
			return []string{"fault registration: " + install.File(fx.reg) + " is not a registration file", "  fix: Run `lba register`."}
		}, 1},
		{"program gone", func(t *testing.T, fx *fixture, _ *Facts) {
			if err := install.Register(fx.reg, filepath.Join(fx.dir, "bin", "gone")); err != nil {
				t.Fatal(err)
			}
		}, func(fx *fixture) []string {
			return []string{"fault registration: the program " + filepath.Join(fx.dir, "bin", "gone") + " of the file does not exist", "  fix: Run `lba register`."}
		}, 1},
		{"another program", func(t *testing.T, fx *fixture, _ *Facts) {
			other := filepath.Join(fx.dir, "bin", "other")
			write(t, other, "program", 0o700)
			if err := install.Register(fx.reg, other); err != nil {
				t.Fatal(err)
			}
		}, func(fx *fixture) []string {
			return []string{
				"fault registration: the file names " + filepath.Join(fx.dir, "bin", "other") + ", and this program is " + fx.exe,
				"  fix: Run `lba register` with this program, or use the program that the file names.",
			}
		}, 1},
		{"another origin", func(t *testing.T, fx *fixture, _ *Facts) {
			data, err := json.Marshal(map[string]any{"name": install.HostName, "description": "x", "path": fx.exe, "type": "stdio",
				"allowed_origins": []string{install.OriginPrefix + strings.Repeat("a", 32) + "/"}})
			if err != nil {
				t.Fatal(err)
			}
			write(t, install.File(fx.reg), string(data), 0o644)
		}, func(*fixture) []string {
			return []string{"fault registration: the file allows another extension ID", "  fix: Run `lba register`."}
		}, 1},
		{"a link to this program", func(t *testing.T, fx *fixture, _ *Facts) {
			link := filepath.Join(fx.dir, "link-lba")
			if err := os.Symlink(fx.exe, link); err != nil {
				t.Fatal(err)
			}
			if err := install.Register(fx.reg, link); err != nil {
				t.Fatal(err)
			}
		}, func(fx *fixture) []string {
			return []string{"ok registration: " + install.File(fx.reg) + ", program " + filepath.Join(fx.dir, "link-lba")}
		}, 0},
		{"no home", func(_ *testing.T, _ *fixture, f *Facts) {
			f.RegistrationDir = fails("paths: current user has no home folder")
		},
			func(*fixture) []string {
				return []string{"fault registration: paths: current user has no home folder", "  fix: Run `lba doctor` as a user with a home folder."}
			}, 1},
		// 5 and 6, profiles and extension
		{"refused Local State", func(_ *testing.T, fx *fixture, f *Facts) { f.Profiles = readFails(fx, syscall.EPERM) }, func(fx *fixture) []string {
			return []string{
				"fault profiles: macOS refuses the read of " + fx.localState,
				"  fix: Give Full Disk Access to this terminal app and to the app that starts your MCP client: System Settings, Privacy & Security, Full Disk Access. Quit each of these apps and open it again. Then start the MCP client again.",
				"note extension: the profile list cannot be read (see profiles)",
			}
		}, 1},
		{"no Local State", func(_ *testing.T, fx *fixture, f *Facts) { f.Profiles = readFails(fx, syscall.ENOENT) }, func(fx *fixture) []string {
			return []string{
				"note profiles: no file at " + fx.localState + ". Chrome makes it at its first start.",
				"note extension: the profile list cannot be read (see profiles)",
			}
		}, 0},
		{"no profile data", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Profiles = func() ([]launch.Entry, error) {
				return nil, fmt.Errorf("%w: no profile in info_cache", launch.ErrLocalState)
			}
		}, func(fx *fixture) []string {
			return []string{
				"note profiles: " + fx.localState + " has no profile data",
				"note extension: the profile list cannot be read (see profiles)",
			}
		}, 0},
		{"a profile with no extension", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Profiles = twoProfiles
			f.Extension = func(dir string) Install {
				if dir != "Default" {
					return Install{}
				}
				return Install{Version: version.Release}
			}
		}, func(*fixture) []string {
			return []string{
				"ok extension: Person 1 (Default), version " + version.Release,
				"note extension: Work (Profile 1), not installed",
			}
		}, 0},
		{"no profile has the extension", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Profiles = twoProfiles
			f.Extension = func(string) Install { return Install{} }
		}, func(*fixture) []string {
			return []string{
				"note extension: Person 1 (Default), not installed",
				"note extension: Work (Profile 1), not installed",
				"fault extension: no Chrome profile has the LBA extension",
				"  fix: Install the LBA extension in Chrome. The quick start has the steps: " + quickStart,
			}
		}, 1},
		{"the folder is gone", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Extension = func(string) Install { return Install{Gone: "/Users/sam/lba-extension"} }
		}, func(*fixture) []string {
			return []string{
				"fault extension: Person 1 (Default), the folder of the extension is gone: /Users/sam/lba-extension",
				"  fix: Put the folder of the LBA extension back and load it again in Chrome, or install the extension again. The quick start has the steps: " + quickStart,
			}
		}, 1},
		{"another extension version", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Extension = func(string) Install { return Install{Version: "0.4.0"} }
		}, func(*fixture) []string {
			return []string{
				"ok extension: Person 1 (Default), version 0.4.0",
				"note extension: the extension is 0.4.0 and the program is " + version.Release,
			}
		}, 0},
		{"unknown extension version", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Extension = func(string) Install { return Install{Version: "unknown"} }
		}, func(fx *fixture) []string {
			return []string{"ok extension: Person 1 (Default), version unknown", "ok state folder: " + fx.state + ", mode 0700"}
		}, 0},
		// 7 and 8, the folders
		{"state folder 0755", func(t *testing.T, fx *fixture, _ *Facts) { mkdir(t, fx.state, 0o755) },
			func(fx *fixture) []string {
				return []string{
					fmt.Sprintf("fault state folder: paths: bad directory: %q has mode 0755, want 0700", fx.state),
					"  fix: Run `chmod 700 '" + fx.state + "'`.",
				}
			}, 1},
		{"no state folder", func(_ *testing.T, fx *fixture, f *Facts) {
			f.StateDir = func() (string, error) { return filepath.Join(fx.dir, "none"), nil }
			f.SocketDir = func() (string, error) { return filepath.Join(fx.dir, "none", "sock"), nil }
		}, func(fx *fixture) []string {
			return []string{
				"note state folder: " + filepath.Join(fx.dir, "none") + " does not exist yet. The first MCP client session makes it.",
				"note socket folder: " + filepath.Join(fx.dir, "none", "sock") + " does not exist yet. The first MCP client session makes it.",
			}
		}, 0},
		{"socket folder link", func(t *testing.T, fx *fixture, f *Facts) {
			link := filepath.Join(fx.dir, "sock-link")
			if err := os.Symlink(fx.sock, link); err != nil {
				t.Fatal(err)
			}
			f.SocketDir = func() (string, error) { return link, nil }
		}, func(fx *fixture) []string {
			link := filepath.Join(fx.dir, "sock-link")
			return []string{
				fmt.Sprintf("fault socket folder: paths: bad directory: %q is not a real directory", link),
				"  fix: Make `" + link + "` a real folder of this user with mode 0700.",
			}
		}, 1},
		// 9, socket path
		{"socket path 104", func(_ *testing.T, _ *fixture, f *Facts) {
			f.SocketPath = func() (int, error) { return 104, paths.ErrSocketPathLong }
		}, func(*fixture) []string {
			return []string{
				"fault socket path: the socket path has 104 bytes, and the limit is 103",
				"  fix: The path of the home folder is too long for LBA. Use a user account with a shorter home folder path.",
			}
		}, 1},
		// 10, config folder
		{"no config folder", func(_ *testing.T, fx *fixture, f *Facts) {
			none := filepath.Join(fx.dir, "none")
			f.ConfigDir = func() (string, error) { return none, nil }
			f.Config = func() (config.Settings, []string) {
				return config.Settings{SecretsFile: filepath.Join(none, "accounts.md")}, nil
			}
			f.UserPolicy = func() (string, error) { return filepath.Join(none, "policy.md"), nil }
		}, func(fx *fixture) []string {
			none := filepath.Join(fx.dir, "none")
			return []string{
				"note config folder: " + none + " does not exist. LBA uses its defaults.",
				"note secrets file: no file at " + filepath.Join(none, "accounts.md"),
				"ok user policy: no file",
			}
		}, 0},
		{"config warning", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Config = func() (config.Settings, []string) {
				return config.Settings{}, []string{`lba mcp: config /Users/sam/.config/lba/config:2: unknown key "color"`}
			}
		}, func(fx *fixture) []string {
			return []string{"ok config folder: " + fx.config, `note config folder: lba mcp: config /Users/sam/.config/lba/config:2: unknown key "color"`}
		}, 0},
		{"LBA_HOME set", func(_ *testing.T, _ *fixture, f *Facts) { f.LBAHome = "/Users/sam/lba-home" },
			func(fx *fixture) []string {
				return []string{"ok config folder: " + fx.config, "note config folder: LBA_HOME is set. An MCP client entry with another LBA_HOME uses another folder."}
			}, 0},
		{"LBA_HOME relative", func(_ *testing.T, _ *fixture, f *Facts) {
			f.LBAHome = "lba"
			f.ConfigDir = fails(`paths: LBA_HOME "lba" is not an absolute path`)
		}, func(*fixture) []string {
			return []string{
				`fault config folder: paths: LBA_HOME "lba" is not an absolute path`,
				"  fix: Set LBA_HOME to an absolute path, or unset it.",
				"note secrets file: the config folder cannot be found (see config folder)",
				"note user policy: the config folder cannot be found (see config folder)",
			}
		}, 1},
		// 11, secrets file
		{"no secrets file", func(_ *testing.T, fx *fixture, _ *Facts) { os.Remove(fx.accounts) },
			func(fx *fixture) []string { return []string{"note secrets file: no file at " + fx.accounts} }, 0},
		{"secrets file 0644", func(t *testing.T, fx *fixture, _ *Facts) { write(t, fx.accounts, "x", 0o644) },
			func(fx *fixture) []string {
				return []string{
					"fault secrets file: " + fx.accounts + " or its folder lets other users read it",
					"  fix: Run `chmod 600 '" + fx.accounts + "'` and `chmod 700 '" + fx.config + "'`.",
				}
			}, 1},
		{"secrets file with a quote in its path", func(t *testing.T, fx *fixture, f *Facts) {
			other := filepath.Join(fx.dir, "o'keys", "keys.md")
			mkdir(t, filepath.Dir(other), 0o700)
			write(t, other, "x", 0o644)
			f.Config = func() (config.Settings, []string) { return config.Settings{SecretsFile: other}, nil }
		}, func(fx *fixture) []string {
			dir := filepath.Join(fx.dir, "o'\\''keys")
			return []string{
				"fault secrets file: " + filepath.Join(fx.dir, "o'keys", "keys.md") + " or its folder lets other users read it",
				"  fix: Run `chmod 600 '" + dir + "/keys.md'` and `chmod 700 '" + dir + "'`.",
			}
		}, 1},
		{"secrets_file", func(t *testing.T, fx *fixture, f *Facts) {
			other := filepath.Join(fx.dir, "keys", "keys.md")
			mkdir(t, filepath.Dir(other), 0o700)
			write(t, other, "x", 0o600)
			f.Config = func() (config.Settings, []string) { return config.Settings{SecretsFile: other}, nil }
		}, func(fx *fixture) []string {
			return []string{"ok secrets file: " + filepath.Join(fx.dir, "keys", "keys.md")}
		}, 0},
		{"secrets file format warnings", func(t *testing.T, fx *fixture, _ *Facts) {
			write(t, fx.accounts, "## example.com\n- **Password**: s3cret-never-printed\n  - **Username:** ada\n", 0o600)
		}, func(fx *fixture) []string {
			return []string{
				"ok secrets file: " + fx.accounts,
				`note secrets file: line 2: colon must be inside the bold markers: use "- **Key:** value"`,
				"note secrets file: line 3: indented list item is ignored; remove leading spaces",
			}
		}, 0},
		{"secrets_file not absolute", func(_ *testing.T, _ *fixture, f *Facts) {
			f.Config = func() (config.Settings, []string) { return config.Settings{SecretsFile: "keys.md"}, nil }
		}, func(*fixture) []string {
			return []string{
				"fault secrets file: secrets_file of the config is not an absolute path",
				"  fix: Set secrets_file in the config to an absolute path, or to a path that starts with `~/`.",
			}
		}, 1},
		// 12 and 13, the policy files
		{"no user policy", func(_ *testing.T, fx *fixture, _ *Facts) { os.Remove(fx.policy) },
			func(*fixture) []string { return []string{"ok user policy: no file"} }, 0},
		{"left out lines", func(t *testing.T, fx *fixture, _ *Facts) {
			write(t, fx.policy, "## Block\n- example.com\n\n## Block tools\n- navigate\n- no_such_tool\n", 0o600)
		}, func(fx *fixture) []string {
			return []string{"ok user policy: " + fx.policy + ", 1 rules", "note user policy: 1 lines were left out"}
		}, 0},
		{"user policy 0666", func(t *testing.T, fx *fixture, _ *Facts) { write(t, fx.policy, "## Block\n", 0o666) },
			func(fx *fixture) []string {
				return []string{
					"fault user policy: " + fx.policy + " or its folder lets other users write it",
					"  fix: Run `chmod go-w` on the file and on its folder.",
				}
			}, 1},
		{"user policy too large", func(t *testing.T, fx *fixture, _ *Facts) {
			write(t, fx.policy, strings.Repeat("#", policy.MaxFileBytes+1), 0o600)
		}, func(fx *fixture) []string {
			return []string{
				"fault user policy: " + fx.policy + " is over the size limit",
				"  fix: Make the file smaller than 1 MB and 2,000 items.",
			}
		}, 1},
		{"organization policy of this user", func(t *testing.T, fx *fixture, _ *Facts) {
			mkdir(t, filepath.Dir(fx.org), 0o755)
			write(t, fx.org, "## Block\n", 0o644)
		}, func(fx *fixture) []string {
			return []string{
				"fault organization policy: " + fx.org + " or its folder lets other users write it",
				"  fix: The file and its folder need the owner root and no write bit for the group or for others.",
			}
		}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fx, f := newFixture(t)
			tt.edit(t, fx, f)
			lines, code := run(f)
			text := strings.Join(lines, "\n")
			if code != tt.code {
				t.Errorf("exit %d, want %d, lines\n%s", code, tt.code, text)
			}
			if want := tt.want(fx); !strings.Contains("\n"+text+"\n", "\n"+strings.Join(want, "\n")+"\n") {
				t.Errorf("lines\n%s\nwant these lines in a row\n%s", text, strings.Join(want, "\n"))
			}
			wantNames(t, lines)
			hasFault := slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "fault ") })
			if hasFault != (tt.code == 1) {
				t.Errorf("a fault line: %v, want %v", hasFault, tt.code == 1)
			}
			last := lines[len(lines)-1]
			if tt.code == 1 && last != wantGuide {
				t.Errorf("last line %q, want %q", last, wantGuide)
			}
			if tt.code == 0 && strings.Contains(text, "FAULTS.md") {
				t.Errorf("a run with no fault names the fault guide:\n%s", text)
			}
		})
	}
}

// TestMinChrome: MinChrome is the minimum_chrome_version of the manifest (plan D21).
func TestMinChrome(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "extension", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Min string `json:"minimum_chrome_version"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Min != strconv.Itoa(MinChrome) {
		t.Errorf("minimum_chrome_version = %q, MinChrome = %d", m.Min, MinChrome)
	}
}

// plist is the form of Contents/Info.plist of Google Chrome (row K12 of #482), with a
// nested dict that has the same key.
const plist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDocumentTypes</key>
	<array><dict><key>CFBundleShortVersionString</key><string>1.0</string></dict></array>
	<key>CFBundleExecutable</key>
	<string>Google Chrome</string>
	<key>CFBundleShortVersionString</key>
	<string>158.0.8127.108</string>
</dict>
</plist>
`

// TestChromeVersion reads the version from Info.plist files in a temporary folder.
func TestChromeVersion(t *testing.T) {
	app := func(t *testing.T, text string) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "Google Chrome.app")
		mkdir(t, filepath.Join(dir, "Contents"), 0o755)
		if text != "" {
			write(t, filepath.Join(dir, "Contents", "Info.plist"), text, 0o644)
		}
		return dir
	}
	if v, err := chromeVersion(app(t, plist)); v != "158.0.8127.108" || err != nil {
		t.Errorf("XML plist: %q, %v", v, err)
	}
	for name, text := range map[string]string{
		"binary plist": "bplist00\xd1\x01\x02",
		"no key":       strings.Replace(plist, "<key>CFBundleShortVersionString</key>\n\t<string>158", "<key>Other</key>\n\t<string>158", 1),
		"no file":      "",
	} {
		if v, err := chromeVersion(app(t, text)); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %q, %v, want an error that is not fs.ErrNotExist", name, v, err)
		}
	}
	if v, err := chromeVersion(""); err != errNoVersion {
		t.Errorf("no folder name (the fake Chrome of a test root): %q, %v, want errNoVersion", v, err)
	}
	if _, err := chromeVersion(filepath.Join(t.TempDir(), "Google Chrome.app")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no folder: %v, want fs.ErrNotExist", err)
	}
}

// TestReadExtension reads profile folders in a temporary folder: the three cases of
// the spec part "lba doctor", item 8.5, with the record of row K12.
func TestReadExtension(t *testing.T) {
	dir := t.TempDir()
	ext := filepath.Join(dir, "ext")
	mkdir(t, ext, 0o755)
	write(t, filepath.Join(ext, "manifest.json"), `{"name":"LBA","version":"0.5.0"}`, 0o644)
	// A manifest.json that this user cannot read, as in a folder that macOS keeps from
	// the terminal: the folder is not gone.
	locked := filepath.Join(dir, "locked")
	mkdir(t, locked, 0o755)
	write(t, filepath.Join(locked, "manifest.json"), `{"version":"0.5.0"}`, 0o000)
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with no mode bit")
	}
	prefs := func(entry string) string {
		return `{"extensions":{"settings":{"nmmhkkegccagdldgiimedpiccmgmieda":{"path":"x/1.0.0.6_0"},"` +
			install.ExtensionID + `":` + entry + `}},"profile":{"name":"Person 1"}}`
	}
	for _, tt := range []struct {
		name  string
		files map[string]string // a name ending in "/" is a folder
		want  Install
	}{
		{"store folder", map[string]string{
			"Extensions/" + install.ExtensionID + "/0.4.9_0/": "",
			"Extensions/" + install.ExtensionID + "/0.5.0_0/": "",
			"Extensions/" + install.ExtensionID + "/Temp/":    "",
		}, Install{Version: "0.5.0"}},
		{"store folder, no version", map[string]string{"Extensions/" + install.ExtensionID + "/": ""},
			Install{Version: "unknown"}},
		{"Secure Preferences", map[string]string{"Secure Preferences": prefs(`{"path":"` + ext + `","location":4}`)},
			Install{Version: "0.5.0"}},
		{"Preferences", map[string]string{"Secure Preferences": "{}", "Preferences": prefs(`{"path":"` + ext + `"}`)},
			Install{Version: "0.5.0"}},
		{"folder gone", map[string]string{"Secure Preferences": prefs(`{"path":"` + filepath.Join(dir, "gone") + `"}`)},
			Install{Gone: filepath.Join(dir, "gone")}},
		{"manifest not readable", map[string]string{"Secure Preferences": prefs(`{"path":"` + locked + `"}`)},
			Install{Version: "unknown"}},
		{"relative path", map[string]string{"Secure Preferences": prefs(`{"path":"` + install.ExtensionID + `/0.5.0_0"}`)},
			Install{Version: "unknown"}},
		{"removed", map[string]string{"Secure Preferences": prefs(`{}`)}, Install{}},
		{"not JSON", map[string]string{"Secure Preferences": "{"}, Install{}},
		{"neither", map[string]string{"Preferences": `{"extensions":{"settings":{}}}`}, Install{}},
		{"no files", nil, Install{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			profile := filepath.Join(t.TempDir(), "Default")
			mkdir(t, profile, 0o700)
			for name, text := range tt.files {
				path := filepath.Join(profile, name)
				if strings.HasSuffix(name, "/") {
					mkdir(t, path, 0o700)
					continue
				}
				mkdir(t, filepath.Dir(path), 0o700)
				write(t, path, text, 0o600)
			}
			if got := readExtension(profile); got != tt.want {
				t.Errorf("readExtension = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	if o, err := parseArgs(nil); err != nil || o.FixSecrets || o.Yes {
		t.Errorf("parseArgs(nil) = %+v, %v", o, err)
	}
	if o, err := parseArgs([]string{"--fix-secrets"}); err != nil || !o.FixSecrets || o.Yes {
		t.Errorf("parseArgs(--fix-secrets) = %+v, %v", o, err)
	}
	if o, err := parseArgs([]string{"--fix-secrets", "--yes"}); err != nil || !o.FixSecrets || !o.Yes {
		t.Errorf("parseArgs(--fix-secrets --yes) = %+v, %v", o, err)
	}
	for _, bad := range [][]string{{"x"}, {"--yes"}, {"--nope"}, {"--help"}} {
		if _, err := parseArgs(bad); err == nil {
			t.Errorf("parseArgs(%q) succeeded, want error", bad)
		}
	}
}

func TestFixSecrets(t *testing.T) {
	const broken = "## example.com\n- **Password**: TopSecret-999\n  - **Username:** ada-secret\n## bücher.example\n"
	const wantFixed = "## example.com\n- **Password:** TopSecret-999\n- **Username:** ada-secret\n## bücher.example\n"

	t.Run("non-terminal suggests without writing", func(t *testing.T) {
		fx, f := newFixture(t)
		write(t, fx.accounts, broken, 0o600)
		var out bytes.Buffer
		code := ReportWithOptions(*f, &out, Options{FixSecrets: true})
		text := out.String()
		if code != 0 {
			t.Fatalf("exit = %d, want 0\n%s", code, text)
		}
		for _, want := range []string{
			"  suggest: - **Password**: ***  ->  - **Password:** ***\n",
			"  suggest:   - **Username:** ***  ->  - **Username:** ***\n",
			"note secrets file: no changes written (run in a terminal to confirm, or pass --yes)\n",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("output missing %q:\n%s", want, text)
			}
		}
		if strings.Contains(text, "TopSecret-999") || strings.Contains(text, "ada-secret") {
			t.Errorf("output leaked secret value:\n%s", text)
		}
		raw, _ := os.ReadFile(fx.accounts)
		if string(raw) != broken {
			t.Errorf("file changed on non-terminal dry suggestion")
		}
	})

	t.Run("terminal decline leaves file untouched", func(t *testing.T) {
		fx, f := newFixture(t)
		write(t, fx.accounts, broken, 0o600)
		var out bytes.Buffer
		code := ReportWithOptions(*f, &out, Options{FixSecrets: true, Terminal: true, Stdin: strings.NewReader("n\n")})
		if code != 0 || !strings.Contains(out.String(), "note secrets file: no changes written\n") {
			t.Fatalf("exit %d, output:\n%s", code, out.String())
		}
		raw, _ := os.ReadFile(fx.accounts)
		if string(raw) != broken {
			t.Errorf("file changed after decline")
		}
	})

	t.Run("terminal confirm applies fixes and reports remaining manual issues", func(t *testing.T) {
		fx, f := newFixture(t)
		write(t, fx.accounts, broken, 0o600)
		var out bytes.Buffer
		code := ReportWithOptions(*f, &out, Options{FixSecrets: true, Terminal: true, Stdin: strings.NewReader("y\n")})
		text := out.String()
		if code != 0 {
			t.Fatalf("exit %d, output:\n%s", code, text)
		}
		for _, want := range []string{
			"Apply 2 formatting fixes to " + fx.accounts + "? [y/N] ",
			"ok secrets file: applied 2 formatting fixes to " + fx.accounts + "\n",
			"note secrets file: 1 remaining issue still needs manual editing\n",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("output missing %q:\n%s", want, text)
			}
		}
		if strings.Contains(text, "TopSecret-999") || strings.Contains(text, "ada-secret") {
			t.Errorf("output leaked secret value:\n%s", text)
		}
		raw, _ := os.ReadFile(fx.accounts)
		if string(raw) != wantFixed {
			t.Errorf("file content =\n%q\nwant:\n%q", string(raw), wantFixed)
		}
	})

	t.Run("yes applies without prompting", func(t *testing.T) {
		fx, f := newFixture(t)
		write(t, fx.accounts, broken, 0o600)
		var out bytes.Buffer
		code := ReportWithOptions(*f, &out, Options{FixSecrets: true, Yes: true})
		text := out.String()
		if code != 0 || !strings.Contains(text, "ok secrets file: applied 2 formatting fixes to "+fx.accounts+"\n") {
			t.Fatalf("exit %d, output:\n%s", code, text)
		}
		if strings.Contains(text, "[y/N]") {
			t.Errorf("prompted despite --yes:\n%s", text)
		}
		raw, _ := os.ReadFile(fx.accounts)
		if string(raw) != wantFixed {
			t.Errorf("file content =\n%q\nwant:\n%q", string(raw), wantFixed)
		}
	})
}
