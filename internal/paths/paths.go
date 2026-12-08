// Package paths names every file and folder that LBA uses, and the mode of the
// folders it owns. The one exception is the registration file: this package names
// its folder, and internal/install names the file, because Chrome ties that file
// name to the host name. The functions in this file do no filesystem work.
// EnsureDir makes and checks a folder, and CheckDir only checks one.
//
// The home folder comes from user.Current, never from $HOME, because an MCP
// client can pass a fake HOME. Do not build with the tag osusergo: with that tag,
// user.Current can read $HOME.
//
// A build with the tag lbatest can move these paths for a test. A release build
// holds none of that code.
package paths

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
)

// MaxSocketPath is the longest socket path in bytes: sun_path holds 104 bytes with the
// NUL. lba doctor prints it.
const MaxSocketPath = 103

const (
	chromeBinary  = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	maxSocketPath = MaxSocketPath
	socketSuffix  = ".sock"
	dirMode       = 0o700
	orgPolicyFile = "/Library/Application Support/lba/policy.md"
)

// chromeDataRel is Chrome's data folder, relative to a home folder.
var chromeDataRel = filepath.Join("Library", "Application Support", "Google", "Chrome")

// ErrSocketPathLong means a socket path does not fit in sun_path. Without this
// check, Listen fails with a bare "invalid argument".
var ErrSocketPathLong = errors.New("paths: socket path over limit")

var currentUser = user.Current // replaced in tests

// Home returns the home folder of the current user. A test build never moves it,
// because browser_launch passes it to Chrome as HOME. It returns an error if the
// user lookup fails or gives an empty folder.
func Home() (string, error) {
	u, err := currentUser()
	if err != nil {
		return "", fmt.Errorf("paths: current user: %w", err)
	}
	if u.HomeDir == "" {
		return "", errors.New("paths: current user has no home folder")
	}
	return u.HomeDir, nil
}

// StateDir returns the folder of the state files. It returns the error of Home.
func StateDir() (string, error) {
	if r := testRoot(); r != "" {
		return filepath.Join(r, "state"), nil
	}
	return child(Home, filepath.Join("Library", "Application Support", "lba"))
}

// SocketDir returns the folder of the daemon sockets. It returns the error of
// Home.
func SocketDir() (string, error) { return child(StateDir, "sock") }

// ConfigDir returns the folder of config, policy.md, and accounts.md. LBA_HOME
// moves it, and an empty LBA_HOME counts as unset. A relative LBA_HOME returns an
// error that names it, because a daemon's working folder depends on the client.
// It also returns the error of Home.
func ConfigDir() (string, error) {
	if r := testRoot(); r != "" {
		return filepath.Join(r, "config"), nil
	}
	if v := os.Getenv("LBA_HOME"); v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("paths: LBA_HOME %q is not an absolute path", v)
		}
		return filepath.Clean(v), nil
	}
	return child(Home, filepath.Join(".config", "lba"))
}

// ConfigPath returns the config file. It returns the error of ConfigDir.
func ConfigPath() (string, error) { return child(ConfigDir, "config") }

// UserPolicyPath returns the policy file of the user. It returns the error of
// ConfigDir.
func UserPolicyPath() (string, error) { return child(ConfigDir, "policy.md") }

// OrgPolicyPath returns the policy file of the organization. A release build has
// one fixed path (spec section 6, item 3). A test build with a test root moves it
// into the root, where no file is owned by root (spec 17.4, Policy files, item 12).
func OrgPolicyPath() string {
	if r := testRoot(); r != "" {
		return filepath.Join(r, "organization", "policy.md")
	}
	return orgPolicyFile
}

// AccountsPath returns the secrets file of the user, which the daemon reads when the
// config has no secrets_file (spec 17.4, Secrets, item 1). It returns the error of
// ConfigDir.
func AccountsPath() (string, error) { return child(ConfigDir, "accounts.md") }

// AuditPath returns the audit log file. It returns the error of Home.
func AuditPath() (string, error) { return child(StateDir, "audit.jsonl") }

// AuditOldPath returns the one old audit log file, which the cap of spec 17.6 (S17)
// makes. It returns the error of Home.
func AuditOldPath() (string, error) { return child(StateDir, "audit.jsonl.1") }

// PairingPath returns the pairing file. It returns the error of Home.
func PairingPath() (string, error) { return child(StateDir, "pairing.json") }

// PairingLockPath returns the lock file of the pairing file. It returns the error
// of Home.
func PairingLockPath() (string, error) { return child(StateDir, "pairing.lock") }

// RecordingsDir returns the folder of the GIF files of record_gif (spec 17.5,
// record_gif; D27). It returns the error of Home.
func RecordingsDir() (string, error) { return child(StateDir, "recordings") }

// ChromeDataDir returns Chrome's data folder. A build with the tag lbatest can move
// it, to a scratch home or into the test root. It returns the error of Home.
func ChromeDataDir() (string, error) {
	if h := testChromeHome(); h != "" {
		return filepath.Join(h, chromeDataRel), nil
	}
	if r := testRoot(); r != "" {
		return filepath.Join(r, "chrome"), nil
	}
	return child(Home, chromeDataRel)
}

// LocalStatePath returns Chrome's Local State file. It returns the error of Home.
func LocalStatePath() (string, error) { return child(ChromeDataDir, "Local State") }

// RegistrationDir returns the folder of the native messaging registration file.
// It returns the error of Home. Do not call EnsureDir on it: Chrome owns this
// folder, not LBA.
func RegistrationDir() (string, error) { return child(ChromeDataDir, "NativeMessagingHosts") }

// SocketPath returns the socket of the daemon with this pid. One pid always gives
// the same path. A path over 103 bytes comes back with ErrSocketPathLong, so lba
// doctor can print its length. It also returns the error of Home.
//
// Short-root rule: a test root must be at most 81 bytes, because
// /state/sock/99999.sock is 22 bytes. t.TempDir passes for a short test name and
// fails for a long one. os.MkdirTemp("", "lba") fits.
func SocketPath(pid int) (string, error) {
	dir, err := SocketDir()
	if err != nil {
		return "", err
	}
	return socketPathIn(dir, pid)
}

// SocketPID returns the pid in a socket file name. ok is false unless name is
// exactly the canonical form that socketName writes, with 0 < pid <= MaxInt32.
// The bound matters: libc takes a 32-bit pid_t, so a larger value would wrap to
// the pid of another process.
func SocketPID(name string) (pid int, ok bool) {
	digits, found := strings.CutSuffix(name, socketSuffix)
	if !found {
		return 0, false
	}
	n, err := strconv.ParseInt(digits, 10, 32)
	if err != nil || n <= 0 || socketName(int(n)) != name {
		return 0, false
	}
	return int(n), true
}

// ChromePath returns the Chrome executable.
func ChromePath() string {
	if p := testChromePath(); p != "" {
		return p
	}
	return chromeBinary
}

// ChromeAppPath returns the application folder of ChromePath, three levels up from
// the executable: /Applications/Google Chrome.app. A scratch home runs the real
// Chrome, so it gives the same folder. The fake Chrome of a test root has no
// application folder, and it gives "".
func ChromeAppPath() string {
	if testChromePath() != "" {
		return ""
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(chromeBinary)))
}

// ChromeEnv returns the extra environment entries for Chrome. It is empty in a
// release build.
func ChromeEnv() []string { return testChromeEnv() }

// child joins name to the folder that base returns. It returns the error of base.
func child(base func() (string, error), name string) (string, error) {
	dir, err := base()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// socketName returns the socket file name of the daemon with this pid.
func socketName(pid int) string { return strconv.Itoa(pid) + socketSuffix }

// socketPathIn is SocketPath for a named folder.
func socketPathIn(dir string, pid int) (string, error) {
	p := filepath.Join(dir, socketName(pid))
	if len(p) > maxSocketPath {
		return p, fmt.Errorf("%w: %s is %d bytes, the limit is %d",
			ErrSocketPathLong, p, len(p), maxSocketPath)
	}
	return p, nil
}
