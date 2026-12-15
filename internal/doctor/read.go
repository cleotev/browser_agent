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

// errNoVersion means an Info.plist that gives no version: it cannot be read, it is not
// XML, or it has no CFBundleShortVersionString.
var errNoVersion = errors.New("doctor: no version in the file")

// Main is the mode lba doctor with the arguments after the mode word. It parses
// flags, checks the install, and returns the exit code: 0, 1 on a fault, or 2 with
// one line on stderr for a usage error.
func Main(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	o, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "lba doctor: %v\n", err)
		return 2
	}
	o.Stdin = stdin
	if stdin != nil {
		_, ttyErr := unix.IoctlGetTermios(int(stdin.Fd()), unix.TIOCGETA)
		o.Terminal = ttyErr == nil
	}
	return RunWithOptions(stdout, o)
}

// Run checks the install of this user account and prints the lines on w. It returns
// the exit code of Report. A build with the tag lbatest reads the test root and the
// scratch home of the scratch variables.
func Run(w io.Writer) int {
	return RunWithOptions(w, Options{})
}

// RunWithOptions checks the install of this user account with the given Options.
func RunWithOptions(w io.Writer, o Options) int {
	data, dataErr := paths.ChromeDataDir()
	return ReportWithOptions(Facts{
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		MacOS:      func() (string, error) { return unix.Sysctl("kern.osproductversion") },
		Executable: os.Executable,
		ChromeVer:  func() (string, error) { return chromeVersion(paths.ChromeAppPath()) },
		LocalState: paths.LocalStatePath,
		Profiles: func() ([]launch.Entry, error) {
			p, err := launch.ReadProfiles()
			if err != nil {
				return nil, err
			}
			entries := p.Entries()
			for i := range entries {
				entries[i].Name = p.Label(entries[i].Directory)
			}
			return entries, nil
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
		UserPolicy:      paths.UserPolicyPath,
		OrgPolicy:       paths.OrgPolicyPath(),
		Tools:           daemon.Bannable(),
	}, w, o)
}

// socketPathLen returns the length of the socket path of samplePID, with
// paths.ErrSocketPathLong when it is over the limit.
func socketPathLen() (int, error) {
	p, err := paths.SocketPath(samplePID)
	return len(p), err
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
// gives an error that wraps fs.ErrNotExist, and each other failure errNoVersion. The
// fake Chrome of a test root has no folder (app ""): errNoVersion. It does not start
// Chrome.
func chromeVersion(app string) (string, error) {
	if app == "" {
		return "", errNoVersion
	}
	if _, err := os.Stat(app); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		return "", errNoVersion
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
// "lba doctor", item 8.5, with the record of row K12 of #482):
//  1. A folder Extensions/<ID>/ is a store install. The version is the newest of its
//     sub-folders <version>_<n>.
//  2. Else an entry extensions.settings.<ID> with a path in Secure Preferences, else
//     in Preferences, is an install, as by "load unpacked". An entry with no path is
//     not: a removal leaves {} (K12). An absolute path gives the version of its
//     manifest.json, and a missing manifest.json gives Gone. A manifest.json that
//     cannot be read for another reason, that is not JSON, or that has no version,
//     and a path that is not absolute, give "unknown".
//  3. Else the profile has no extension.
func readExtension(profile string) Install {
	store := filepath.Join(profile, "Extensions", install.ExtensionID)
	if fi, err := os.Stat(store); err == nil && fi.IsDir() {
		return Install{Version: newestVersion(store)}
	}
	path := entryPath(filepath.Join(profile, "Secure Preferences"))
	if path == "" {
		path = entryPath(filepath.Join(profile, "Preferences"))
	}
	if path == "" {
		return Install{}
	}
	if !filepath.IsAbs(path) {
		return Install{Version: unknownVersion}
	}
	// Only a missing file is a gone folder: a folder that macOS keeps from this
	// terminal (EPERM) is still there, and Chrome can load it.
	data, err := os.ReadFile(filepath.Join(path, "manifest.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Install{Gone: path}
	}
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &m) != nil || m.Version == "" { // Also after another read error: no data.
		return Install{Version: unknownVersion}
	}
	return Install{Version: m.Version}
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
