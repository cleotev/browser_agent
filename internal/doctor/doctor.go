// Package doctor is the mode lba doctor (spec 17.6, S9, and the part "lba doctor"). It
// checks each part of an LBA install and prints one line for each check, with a fix
// for each fault. It only reads: it makes no folder, writes no file, opens no socket,
// and starts no process, so a run changes nothing of the install that it checks.
//
// Report prints the lines from a Facts, so a test gives each fact. Only Run fills a
// Facts with the readers of this user account.
package doctor

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/launch"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/secrets"
	"github.com/cleotev/browser_agent/internal/version"
)

// MinMacOS is the oldest major version of macOS that LBA works on (plan D21). The test
// of install.sh reads it (#489, plan AM27).
const MinMacOS = 26

// MinChrome is the minimum_chrome_version of extension/manifest.json.
const MinChrome = 125

// The fixed texts. A gate row and the fault guide read them (spec 17.6, "lba doctor").
const (
	// guideLine ends a run with a fault: the fault guide below version.DocsBase (AM54).
	guideLine = "The fault guide has more steps: " + version.DocsBase + "FAULTS.md"

	unknownVersion = "unknown"

	registerFix  = "Run `lba register`."
	otherProgFix = "Run `lba register` with this program, or use the program that the file names."
	accessFix    = "Give Full Disk Access to this terminal app and to the app that starts your MCP client: " +
		"System Settings, Privacy & Security, Full Disk Access. Quit each of these apps and open it again. " +
		"Then start the MCP client again."
	installFix  = "Install the LBA extension in Chrome. The quick start has the steps: " + version.QuickStart
	goneFix     = "Put the folder of the LBA extension back and load it again in Chrome, or install the extension again. The quick start has the steps: " + version.QuickStart
	socketFix   = "The path of the home folder is too long for LBA. Use a user account with a shorter home folder path."
	homeFix     = "Run `lba doctor` as a user with a home folder."
	lbaHomeFix  = "Set LBA_HOME to an absolute path, or unset it."
	settingFix  = "Set secrets_file in the config to an absolute path, or to a path that starts with `~/`."
	userFix     = "Run `chmod go-w` on the file and on its folder."
	orgFix      = "The file and its folder need the owner root and no write bit for the group or for others."
	tooLargeFix = "Make the file smaller than 1 MB and 2,000 items."
	noConfig    = "the config folder cannot be found (see config folder)"
)

// Facts is each read of one doctor run. Run fills it with the real readers. Report
// also reads the files at the paths that these give: the registration file and the
// program that it names, the two LBA folders, the config folder, the secrets file,
// and the two policy files.
type Facts struct {
	GOOS, GOARCH string
	MacOS        func() (string, error) // "27.0.1", from the sysctl kern.osproductversion
	Executable   func() (string, error) // os.Executable

	// ChromeVer gives the CFBundleShortVersionString of Info.plist of paths.ChromeAppPath,
	// or an error that wraps fs.ErrNotExist when that folder is missing.
	ChromeVer func() (string, error)

	// Profiles gives the profiles of Local State, each Name the label of
	// launch.Profiles.Label: the display name, else the directory.
	LocalState func() (string, error) // paths.LocalStatePath
	Profiles   func() ([]launch.Entry, error)
	Extension  func(profileDir string) Install

	RegistrationDir func() (string, error)
	StateDir        func() (string, error)
	SocketDir       func() (string, error)
	SocketPath      func() (int, error) // the length of the socket path of a pid with five digits

	ConfigDir  func() (string, error)
	LBAHome    string                             // the variable LBA_HOME of the shell
	Config     func() (config.Settings, []string) // the settings and the warnings of the config reader
	UserPolicy func() (string, error)             // paths.UserPolicyPath
	OrgPolicy  string                             // paths.OrgPolicyPath
	Tools      map[string]bool                    // the names that "## Block tools" can ban
}

// Install is what one Chrome profile holds of the LBA extension. The zero value is
// no install.
type Install struct {
	Version string // "unknown" when the files of the profile give none
	Gone    string // The folder of a load-unpacked entry with no manifest.json.
}

// report prints the lines of one run and counts the faults.
type report struct {
	w      io.Writer
	faults int
}

func (r *report) ok(name, text string)   { fmt.Fprintf(r.w, "ok %s: %s\n", name, text) }
func (r *report) note(name, text string) { fmt.Fprintf(r.w, "note %s: %s\n", name, text) }

func (r *report) fault(name, text, fix string) {
	r.faults++
	fmt.Fprintf(r.w, "fault %s: %s\n  fix: %s\n", name, text, fix)
}

// Options control optional actions of lba doctor. The zero value is strictly read-only.
type Options struct {
	FixSecrets bool      // suggest and apply safe formatting fixes to the secrets file
	Yes        bool      // apply formatting fixes without prompting for confirmation
	Stdin      io.Reader // confirmation input when FixSecrets is true and Yes is false
	Terminal   bool      // stdin is a terminal
}

// parseArgs parses the flags of lba doctor.
func parseArgs(args []string) (Options, error) {
	const doctorUsage = "usage: lba doctor [--fix-secrets [--yes]]"
	var o Options
	flags := flag.NewFlagSet("lba doctor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&o.FixSecrets, "fix-secrets", false, "")
	flags.BoolVar(&o.Yes, "yes", false, "")
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return o, errors.New(doctorUsage)
	case err != nil:
		return o, err
	case flags.NArg() > 0:
		return o, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	case o.Yes && !o.FixSecrets:
		return o, errors.New("--yes requires --fix-secrets")
	}
	return o, nil
}

// Report prints one line for each of the thirteen checks, in their fixed order, and
// a fix line after each fault. It prints each check, also after a fault. After a run
// with a fault it prints the address of the fault guide. It returns the exit code:
// 0 with no fault, else 1.
func Report(f Facts, w io.Writer) int {
	return ReportWithOptions(f, w, Options{})
}

// ReportWithOptions is Report with optional flags such as FixSecrets.
func ReportWithOptions(f Facts, w io.Writer, o Options) int {
	r := &report{w: w}
	exe := r.program(f)
	r.platform(f)
	r.chrome(f)
	r.registration(f, exe)
	entries, listed := r.profiles(f)
	r.extension(f, entries, listed)
	r.folder("state folder", f.StateDir)
	r.folder("socket folder", f.SocketDir)
	r.socketPath(f)
	settings, configOK := r.config(f)
	r.secrets(f, settings, configOK, o)
	r.userPolicy(f, configOK)
	r.policy("organization policy", f.OrgPolicy, policy.ReadOrganization(f.OrgPolicy, f.Tools), orgFix)
	if r.faults == 0 {
		return 0
	}
	fmt.Fprintln(w, guideLine)
	return 1
}

// program is check 1. It returns the path of this program, or "" when macOS gives
// none.
func (r *report) program(f Facts) string {
	head := fmt.Sprintf("lba %s, protocol %d", version.Release, proto.ProtocolVersion)
	exe, err := f.Executable()
	if err != nil {
		r.note("program", head+", the path of this program cannot be read")
		return ""
	}
	r.ok("program", head+", "+exe)
	return exe
}

// platform is check 2: macOS on arm64, at least MinMacOS.
func (r *report) platform(f Facts) {
	fix := fmt.Sprintf("LBA works on macOS %d or later, on a Mac with Apple silicon.", MinMacOS)
	if f.GOOS != "darwin" || f.GOARCH != "arm64" {
		r.fault("platform", fmt.Sprintf("this system is %s on %s", f.GOOS, f.GOARCH), fix)
		return
	}
	v, err := f.MacOS()
	major, ok := majorOf(v)
	switch {
	case err != nil || !ok:
		r.note("platform", "arm64, and the macOS version cannot be read")
	case major < MinMacOS:
		r.fault("platform", fmt.Sprintf("macOS %s is older than macOS %d", v, MinMacOS), fix)
	default:
		r.ok("platform", "macOS "+v+", arm64")
	}
}

// chrome is check 3: Google Chrome in the Applications folder, at least MinChrome.
func (r *report) chrome(f Facts) {
	const unread = "Google Chrome is installed, and its version cannot be read"
	v, err := f.ChromeVer()
	major, ok := majorOf(v)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.fault("chrome", "Google Chrome is not in the Applications folder", "Install Google Chrome in the Applications folder.")
	case err != nil || !ok:
		r.note("chrome", unread)
	case major < MinChrome:
		r.fault("chrome", fmt.Sprintf("Google Chrome %s is older than %d", v, MinChrome), "Update Google Chrome.")
	default:
		r.ok("chrome", "Google Chrome "+v)
	}
}

// registration is check 4: the file exists and parses, its path exists and is this
// program, and its one origin is install.Origin. It prints the first fault in that
// order.
func (r *report) registration(f Facts, exe string) {
	const name = "registration"
	dir, err := f.RegistrationDir()
	if err != nil {
		r.fault(name, err.Error(), homeFix)
		return
	}
	file := install.File(dir)
	reg, err := install.Read(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.fault(name, "no file at "+file, registerFix)
		return
	case err != nil:
		r.fault(name, file+" is not a registration file", registerFix)
		return
	}
	target, err := os.Stat(reg.Path)
	if err != nil {
		r.fault(name, fmt.Sprintf("the program %s of the file does not exist", reg.Path), registerFix)
		return
	}
	// SameFile, so a symbolic link to this program passes. With no path of this
	// program (exe ""), the Stat fails and the check is skipped.
	if self, err := os.Stat(exe); err == nil && !os.SameFile(target, self) {
		r.fault(name, fmt.Sprintf("the file names %s, and this program is %s", reg.Path, exe), otherProgFix)
		return
	}
	if !slices.Equal(reg.AllowedOrigins, []string{install.Origin}) {
		r.fault(name, "the file allows another extension ID", registerFix)
		return
	}
	r.ok(name, file+", program "+reg.Path)
}

// profiles is check 5, the read of Local State (D29, AM63). It returns the profiles
// and true when the read gave a list.
func (r *report) profiles(f Facts) ([]launch.Entry, bool) {
	const name = "profiles"
	path, err := f.LocalState()
	if err != nil {
		r.fault(name, err.Error(), homeFix)
		return nil, false
	}
	entries, err := f.Profiles()
	switch {
	case launch.Refused(err):
		r.fault(name, "macOS refuses the read of "+path, accessFix)
	case errors.Is(err, fs.ErrNotExist):
		r.note(name, "no file at "+path+". Chrome makes it at its first start.")
	case err != nil:
		r.note(name, path+" has no profile data")
	default:
		r.ok(name, fmt.Sprintf("%d profiles in %s", len(entries), path))
		return entries, true
	}
	return nil, false
}

// extension is check 6: one line for each profile, and one fault when no profile has
// the extension.
func (r *report) extension(f Facts, entries []launch.Entry, listed bool) {
	const name = "extension"
	if !listed {
		r.note(name, "the profile list cannot be read (see profiles)")
		return
	}
	found := false
	for _, e := range entries {
		who := e.Name + " (" + e.Directory + ")"
		in := f.Extension(e.Directory)
		switch {
		case in.Gone != "":
			found = true
			r.fault(name, who+", the folder of the extension is gone: "+in.Gone, goneFix)
		case in.Version != "":
			found = true
			r.ok(name, who+", version "+in.Version)
			if in.Version != unknownVersion && in.Version != version.Release {
				r.note(name, fmt.Sprintf("the extension is %s and the program is %s", in.Version, version.Release))
			}
		default:
			r.note(name, who+", not installed")
		}
	}
	if !found {
		r.fault(name, "no Chrome profile has the LBA extension", installFix)
	}
}

// folder is checks 7 and 8: a folder of LBA has this owner and mode 0700, if it is
// there (paths.CheckDir).
func (r *report) folder(name string, dirFn func() (string, error)) {
	path, err := dirFn()
	if err != nil {
		r.fault(name, err.Error(), homeFix)
		return
	}
	err = paths.CheckDir(path)
	switch {
	case err == nil:
		r.ok(name, path+", mode 0700")
	case errors.Is(err, fs.ErrNotExist):
		r.note(name, path+" does not exist yet. The first MCP client session makes it.")
	case errors.Is(err, paths.ErrDirMode):
		r.fault(name, err.Error(), "Run `chmod 700 '"+quoted(path)+"'`.")
	default:
		r.fault(name, err.Error(), "Make `"+path+"` a real folder of this user with mode 0700.")
	}
}

// socketPath is check 9: the socket path of a pid with five digits fits in sun_path.
func (r *report) socketPath(f Facts) {
	const name = "socket path"
	n, err := f.SocketPath()
	switch {
	case errors.Is(err, paths.ErrSocketPathLong):
		r.fault(name, fmt.Sprintf("the socket path has %d bytes, and the limit is %d", n, paths.MaxSocketPath), socketFix)
	case err != nil:
		r.fault(name, err.Error(), homeFix)
	default:
		r.ok(name, fmt.Sprintf("%d of %d bytes", n, paths.MaxSocketPath))
	}
}

// config is check 10. It returns the settings, and false when the config folder has
// no path.
func (r *report) config(f Facts) (config.Settings, bool) {
	const name = "config folder"
	dir, err := f.ConfigDir()
	if err != nil {
		fix := homeFix
		if f.LBAHome != "" && !filepath.IsAbs(f.LBAHome) {
			fix = lbaHomeFix
		}
		r.fault(name, err.Error(), fix)
		return config.Settings{}, false
	}
	settings, warnings := f.Config()
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		r.note(name, dir+" does not exist. LBA uses its defaults.")
	} else {
		r.ok(name, dir)
	}
	for _, w := range warnings {
		r.note(name, w)
	}
	if f.LBAHome != "" {
		r.note(name, "LBA_HOME is set. An MCP client entry with another LBA_HOME uses another folder.")
	}
	return settings, true
}

// secrets is check 11: the file passes the safety checks of type_secret and is checked
// for likely formatting mistakes (secrets.Lint), if it is there. When o.FixSecrets is
// set, it also suggests masked fixes and optionally writes them to disk.
func (r *report) secrets(f Facts, s config.Settings, configOK bool, o Options) {
	const name = "secrets file"
	if !configOK {
		r.note(name, noConfig)
		return
	}
	// With no secrets_file, Path gives accounts.md of the config folder.
	path, err := secrets.Path(s.SecretsFile)
	if err != nil {
		r.fault(name, "secrets_file of the config is not an absolute path", settingFix)
		return
	}
	if !o.FixSecrets {
		issues, err := secrets.Lint(path)
		switch {
		case err == nil:
			r.ok(name, path)
			for _, issue := range issues {
				r.note(name, fmt.Sprintf("line %d: %s", issue.Line, issue.Message))
			}
		case errors.Is(err, secrets.ErrNotFound):
			r.note(name, "no file at "+path)
		default:
			r.fault(name, path+" or its folder lets other users read it",
				"Run `chmod 600 '"+quoted(path)+"'` and `chmod 700 '"+quoted(filepath.Dir(path))+"'`.")
		}
		return
	}

	plan, err := secrets.PlanFixes(path)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		r.note(name, "no file at "+path)
		return
	case err != nil:
		r.fault(name, path+" or its folder lets other users read it",
			"Run `chmod 600 '"+quoted(path)+"'` and `chmod 700 '"+quoted(filepath.Dir(path))+"'`.")
		return
	}

	r.ok(name, path)
	byLine := make(map[int]secrets.Fix, len(plan.Changes))
	for _, ch := range plan.Changes {
		byLine[ch.Line] = ch
	}
	shown := map[int]bool{}
	for _, issue := range plan.Issues {
		r.note(name, fmt.Sprintf("line %d: %s", issue.Line, issue.Message))
		if ch, ok := byLine[issue.Line]; ok && !shown[issue.Line] {
			fmt.Fprintf(r.w, "  suggest: %s  ->  %s\n", ch.Before, ch.After)
			shown[issue.Line] = true
		}
	}
	for _, ch := range plan.Changes {
		if !shown[ch.Line] {
			r.note(name, fmt.Sprintf("line %d: %s", ch.Line, ch.Reason))
			fmt.Fprintf(r.w, "  suggest: %s  ->  %s\n", ch.Before, ch.After)
		}
	}

	if len(plan.Changes) == 0 {
		if len(plan.Issues) > 0 {
			r.note(name, "no automatic fixes available; edit the lines above by hand")
		}
		return
	}

	apply := o.Yes
	if !apply {
		if !o.Terminal || o.Stdin == nil {
			r.note(name, "no changes written (run in a terminal to confirm, or pass --yes)")
			return
		}
		fmt.Fprintf(r.w, "Apply %s to %s? [y/N] ", plural(len(plan.Changes), "formatting fix", "formatting fixes"), path)
		line, readErr := bufio.NewReader(o.Stdin).ReadString('\n')
		if readErr != nil {
			fmt.Fprintln(r.w)
		}
		switch strings.TrimRight(line, "\r\n") {
		case "y", "Y", "yes", "Yes":
			apply = true
		}
	}
	if !apply {
		r.note(name, "no changes written")
		return
	}

	applied, err := secrets.ApplyFixes(path)
	if err != nil {
		r.fault(name, "could not write formatting fixes to "+path,
			"Check permissions on the file and its folder and try again.")
		return
	}
	r.ok(name, fmt.Sprintf("applied %s to %s", plural(len(applied.Changes), "formatting fix", "formatting fixes"), path))
	if len(applied.Remaining) > 0 {
		r.note(name, plural(len(applied.Remaining), "remaining issue still needs manual editing", "remaining issues still need manual editing"))
	}
}

func plural(n int, singular, pluralWord string) string {
	if n == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", n, pluralWord)
}

// userPolicy is check 12.
func (r *report) userPolicy(f Facts, configOK bool) {
	const name = "user policy"
	if !configOK {
		r.note(name, noConfig)
		return
	}
	path, err := f.UserPolicy()
	if err != nil {
		r.note(name, noConfig)
		return
	}
	r.policy(name, path, policy.ReadUser(path, f.Tools), userFix)
}

// policy prints the line of a policy file by its status: checks 12 and 13.
func (r *report) policy(name, path string, file policy.File, unsafeFix string) {
	switch file.Status {
	case policy.StatusNone:
		r.ok(name, "no file")
	case policy.StatusOK:
		r.ok(name, fmt.Sprintf("%s, %d rules", path, file.Rules))
		if file.Skipped > 0 {
			r.note(name, fmt.Sprintf("%d lines were left out", file.Skipped))
		}
	case policy.StatusTooLarge:
		r.fault(name, path+" is over the size limit", tooLargeFix)
	default:
		r.fault(name, path+" or its folder lets other users write it", unsafeFix)
	}
}

// quoted returns path for the inside of a single-quoted shell word: it ends the word
// before each single quote, adds an escaped quote, and starts a new word, so a fix
// line with a path that holds a quote is still one command. A path with no quote
// stays as it is.
func quoted(path string) string { return strings.ReplaceAll(path, "'", `'\''`) }

// majorOf returns the number before the first dot of a version.
func majorOf(v string) (int, bool) {
	parts := versionParts(v)
	if parts == nil {
		return 0, false
	}
	return parts[0], true
}
