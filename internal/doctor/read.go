package doctor

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/daemon"
	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/paths"
)

// samplePID is a pid with five digits, the longest that macOS gives (research TMS-25).
const samplePID = 99999

// errNoVersion means a file that gives no version: an Info.plist that is not XML or
// that has no CFBundleShortVersionString.
var errNoVersion = errors.New("doctor: no version in the file")

// Run checks the install of this user account and prints the lines on w. It returns
// the exit code of Report. A build with the tag lbatest reads the test root and the
// scratch home of the scratch variables.
func Run(w io.Writer) int {
	data, dataErr := paths.ChromeDataDir()
	return Report(Facts{
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		MacOS:      func() (string, error) { return unix.Sysctl("kern.osproductversion") },
		Executable: os.Executable,
		ChromeApp:  paths.ChromeAppPath(),
		ChromeVer:  chromeVersion,
		LocalState: paths.LocalStatePath,
		Profiles: func() ([]launch.Entry, error) {
			p, err := launch.ReadProfiles()
			if err != nil {
				return nil, err
			}
			return p.Entries(), nil
		},
		Extension: func(dir string) Install {
			if dataErr != nil { // Then Profiles fails too, and no profile reaches here.
				return Install{}
			}
			return readExtension(filepath.Join(data, dir))
		},
		RegistrationDir: paths.RegistrationDir,
		StateDir:        paths.StateDir,
		SocketDir:       paths.SocketDir,
		SocketPath:      socketPathLen,
		ConfigDir:       paths.ConfigDir,
		LBAHome:         os.Getenv("LBA_HOME"),
		Config:          loadConfig,
		Accounts:        paths.AccountsPath,
		UserPolicy:      paths.UserPolicyPath,
		OrgPolicy:       paths.OrgPolicyPath(),
		Tools:           daemon.Bannable(),
	}, w)
}

// socketPathLen returns the length of the socket path of samplePID, with
// paths.ErrSocketPathLong when it is over the limit.
func socketPathLen() (int, error) {
	dir, err := paths.SocketDir()
	if err != nil {
		return 0, err
	}
	// The name form of paths.SocketPath, which gives no path over the limit.
	n := len(filepath.Join(dir, strconv.Itoa(samplePID)+".sock"))
	_, err = paths.SocketPath(samplePID)
	return n, err
}

// loadConfig reads the config file as lba mcp does with no flag, and returns its
// warnings, one for each line.
func loadConfig() (config.Settings, []string) {
	var buf bytes.Buffer
	s, _ := config.Load(nil, &buf) // With no argument there is no flag fault.
	return s, strings.FieldsFunc(buf.String(), func(r rune) bool { return r == '\n' })
}

// chromeVersion returns CFBundleShortVersionString of Contents/Info.plist of the
// application folder app, an XML property list (row K12 of #482). A missing folder
// gives an error that wraps fs.ErrNotExist. A file that cannot be read, that is not
// XML, or that has no such key gives an error that does not. It does not start Chrome.
func chromeVersion(app string) (string, error) {
	if _, err := os.Stat(app); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		return "", fmt.Errorf("%w: %v", errNoVersion, err)
	}
	return plistString(data, "CFBundleShortVersionString")
}

// plistString returns the string of key in the top dict of an XML property list.
func plistString(data []byte, key string) (string, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	depth, found := 0, false // depth 2 is inside the top dict: plist, then dict.
	for {
		tok, err := d.Token()
		if err != nil {
			return "", errNoVersion
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth != 2 {
				depth++
				continue
			}
			// An item of the top dict: DecodeElement reads it to its end tag.
			var text string
			if err := d.DecodeElement(&text, &t); err != nil {
				return "", errNoVersion
			}
			switch {
			case found && t.Name.Local == "string" && text != "":
				return text, nil
			case found:
				return "", errNoVersion
			case t.Name.Local == "key" && text == key:
				found = true
			}
		case xml.EndElement:
			depth--
		}
	}
}

// readExtension finds the LBA extension in the profile folder profile (spec 17.6,
// "lba doctor", item 6, with the record of row K12 of #482):
//  1. A folder Extensions/<ID>/ is a store install. The version is the newest of its
//     sub-folders <version>_<n>.
//  2. Else an entry extensions.settings.<ID> with a path in Secure Preferences, then
//     in Preferences, is an install, as by "load unpacked". An entry with no path is
//     not: a removal leaves {} (K12). An absolute path gives the version of its
//     manifest.json, and a missing manifest.json gives Gone. A manifest.json that
//     cannot be read for another reason, or a path that is not absolute, gives
//     "unknown".
//  3. Else the profile has no extension.
func readExtension(profile string) Install {
	store := filepath.Join(profile, "Extensions", install.ExtensionID)
	if fi, err := os.Stat(store); err == nil && fi.IsDir() {
		return Install{Found: true, Version: newestVersion(store)}
	}
	for _, name := range []string{"Secure Preferences", "Preferences"} {
		path := entryPath(filepath.Join(profile, name))
		switch {
		case path == "":
			continue
		case !filepath.IsAbs(path):
			return Install{Found: true, Version: unknownVersion}
		}
		data, err := os.ReadFile(filepath.Join(path, "manifest.json"))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return Install{Found: true, Gone: path}
		case err != nil: // A folder that macOS keeps from this terminal is not gone.
			return Install{Found: true, Version: unknownVersion}
		}
		var m struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(data, &m) != nil || m.Version == "" {
			return Install{Found: true, Version: unknownVersion}
		}
		return Install{Found: true, Version: m.Version}
	}
	return Install{}
}

// entryPath returns the path of the entry extensions.settings.<ID> of the preference
// file at file, or "" for no file, no entry, or an entry with no path.
func entryPath(file string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var prefs struct {
		Extensions struct {
			Settings map[string]json.RawMessage `json:"settings"`
		} `json:"extensions"`
	}
	if json.Unmarshal(data, &prefs) != nil {
		return ""
	}
	var entry struct {
		Path string `json:"path"`
	}
	if raw, ok := prefs.Extensions.Settings[install.ExtensionID]; !ok || json.Unmarshal(raw, &entry) != nil {
		return ""
	}
	return entry.Path
}

// newestVersion returns the highest version of the sub-folders <version>_<n> of dir,
// or "unknown" when none has that form.
func newestVersion(dir string) string {
	entries, _ := os.ReadDir(dir)
	best, bestParts := unknownVersion, []int(nil)
	for _, e := range entries {
		v, _, ok := strings.Cut(e.Name(), "_")
		parts := versionParts(v)
		if e.IsDir() && ok && parts != nil && slices.Compare(parts, bestParts) > 0 {
			best, bestParts = v, parts
		}
	}
	return best
}

// versionParts returns the numbers of a dotted version, or nil when v is not one.
func versionParts(v string) []int {
	var parts []int
	for _, s := range strings.Split(v, ".") {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}
