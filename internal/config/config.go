// Package config merges the flags of lba mcp, the config file, and the defaults.
// The file holds only a short form of TOML, and the package reads it line by
// line, so one bad line gives one warning and the other lines still apply. A
// warning about a line never holds the value on that line: stderr can reach a
// client's log, and a bad line can be a stray secret. An unknown key is named,
// because the user needs the name to fix the line.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/paths"
)

const defaultQuietMS = 1500

// MaxQuietMS is the cap of quiet_ms from every source (spec 17.1, Config): a flag,
// the config file, and a call. The quiet_ms row of act uses it as its upper bound
// (spec 17.3, Tool inputs).
const MaxQuietMS = 10000

// A line of the file. Every line that skipRE and lineRE accept is valid TOML with
// the same value. controls is all the control characters but the tab, for a
// negated class.
const (
	controls = `\x00-\x08\x0a-\x1f\x7f`
	lineEnd  = `(?:#[^` + controls + `]*)?$`
)

var (
	skipRE = regexp.MustCompile(`^[ \t]*` + lineEnd)
	lineRE = regexp.MustCompile(`^[ \t]*([A-Za-z0-9_-]+)[ \t]*=[ \t]*` +
		`(true|false|-?(?:0|[1-9][0-9]*)|"[^"\\` + controls + `]*")[ \t]*` + lineEnd)
)

// errBadLine is the warning for a line of the wrong shape.
var errBadLine = errors.New("bad line, want key = true, false, an integer, or a double-quoted string")

// Settings holds the merged flag, config, and default values.
type Settings struct {
	Profile     string // "" means no choice.
	Launch      bool   // Default true. false removes browser_launch.
	Screenshots bool
	DevTools    bool   // Default false. true adds console_read, network_read, and record_gif (D8).
	EvalJS      bool   // Default false, and no flag (D17). true adds eval_js.
	QuietMS     int    // 0 to 10000. Default 1500.
	SecretsFile string // Verbatim. secrets.Path expands a leading "~/" at each type_secret.
	ClientName  string // From --client-name only. "" means not set.
}

// Load parses args (the words after "mcp"), reads the config file, and merges.
// A file problem gives a stderr warning and no error. A flag problem prints to
// stderr once and returns an error, so the caller only exits with 2.
// --help returns flag.ErrHelp.
func Load(args []string, stderr io.Writer) (Settings, error) {
	// The flags have zero defaults, because Visit and not the value tells if a
	// flag overrides the file. The usage text states the real defaults.
	flags := flag.NewFlagSet("lba mcp", flag.ContinueOnError)
	flags.SetOutput(stderr)
	profile := flags.String("profile", "", "Chrome profile folder (default: no choice)")
	quietMS := flags.Int("quiet-ms", 0, fmt.Sprintf("quiet limit in ms, 0 to %d (default: %d)", MaxQuietMS, defaultQuietMS))
	screenshots := flags.Bool("screenshots", false, "turn screenshots on (default: off)")
	devTools := flags.Bool("dev-tools", false, "turn the developer tools on (default: off)")
	clientName := flags.String("client-name", "", "client name (default: the name the client reports)")

	if err := flags.Parse(args); err != nil {
		return Settings{}, err
	}
	// A bool flag takes no next word, so "--screenshots false --profile x" stops
	// at "false". Without this check, --profile is lost with no warning.
	if flags.NArg() > 0 {
		return Settings{}, usageError(stderr, "lba mcp: unexpected argument %q", flags.Arg(0))
	}
	if *quietMS < 0 {
		return Settings{}, usageError(stderr, "lba mcp: --quiet-ms must not be negative")
	}

	s := Settings{Launch: true, QuietMS: defaultQuietMS}
	readFile(&s, stderr)
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "profile":
			s.Profile = *profile
		case "quiet-ms":
			s.QuietMS = *quietMS
		case "screenshots":
			s.Screenshots = *screenshots
		case "dev-tools":
			s.DevTools = *devTools
		case "client-name":
			s.ClientName = *clientName
		}
	})

	if capped := CapQuietMS(s.QuietMS); capped != s.QuietMS {
		fmt.Fprintf(stderr, "lba mcp: quiet_ms is over the cap, using %d\n", capped)
		s.QuietMS = capped
	}
	return s, nil
}

// CapQuietMS applies the cap of 10000. The caller checks for a negative value.
func CapQuietMS(ms int) int { return min(ms, MaxQuietMS) }

// usageError prints the text to stderr and returns it as an error.
func usageError(stderr io.Writer, format string, args ...any) error {
	err := fmt.Errorf(format, args...)
	fmt.Fprintln(stderr, err)
	return err
}

// readFile applies the config file to s. A missing file is the normal first run,
// so it is silent. Any other failure gives a warning and leaves s as it was. This
// function never makes the folder: a reader has no need to write, and EnsureDir
// fails on a folder that is not 0700.
func readFile(s *Settings, stderr io.Writer) {
	path, err := paths.ConfigPath()
	if err != nil {
		fmt.Fprintf(stderr, "lba mcp: config not read: %v\n", err)
		return
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		fmt.Fprintf(stderr, "lba mcp: config not read: %v\n", err)
		return
	}

	seen := map[string]bool{}
	// A CR counts only before an LF, so a bare CR at the end of the file is a bad
	// line, as it is in TOML.
	for i, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if err := applyLine(s, seen, line); err != nil {
			fmt.Fprintf(stderr, "lba mcp: config %s:%d: %v\n", path, i+1, err)
		}
	}
}

// applyLine applies one line to s. Its error text is the warning. A line that
// gets a warning sets nothing and does not count as a repeat. Go regexp reads an
// invalid byte as U+FFFD, which the negated classes accept, so the UTF-8 check
// comes first.
func applyLine(s *Settings, seen map[string]bool, line string) error {
	if !utf8.ValidString(line) {
		return errBadLine
	}
	if skipRE.MatchString(line) {
		return nil
	}
	m := lineRE.FindStringSubmatch(line)
	if m == nil {
		return errBadLine
	}
	key, val := m[1], m[2]
	if seen[key] {
		return fmt.Errorf("repeat of key %q, the first value stays", key)
	}
	if err := setKey(s, key, val); err != nil {
		return err
	}
	seen[key] = true
	return nil
}

// setKey sets the setting of key. val is the raw value that lineRE matched. An
// error text must not hold val, so it must not wrap a strconv error.
func setKey(s *Settings, key, val string) error {
	switch key {
	case "profile":
		return setString(&s.Profile, key, val)
	case "launch":
		return setBool(&s.Launch, key, val)
	case "screenshots":
		return setBool(&s.Screenshots, key, val)
	case "dev_tools":
		return setBool(&s.DevTools, key, val)
	case "eval_js":
		return setBool(&s.EvalJS, key, val)
	case "quiet_ms":
		v, err := strconv.Atoi(val)
		if errors.Is(err, strconv.ErrRange) {
			return errors.New("quiet_ms is out of range")
		}
		if err != nil {
			return errors.New("quiet_ms needs an integer")
		}
		if v < 0 {
			return errors.New("quiet_ms must not be negative")
		}
		s.QuietMS = v
	case "secrets_file":
		return setString(&s.SecretsFile, key, val)
	default:
		return fmt.Errorf("unknown key %q", key)
	}
	return nil
}

// setBool sets dst from a true or false in val.
func setBool(dst *bool, key, val string) error {
	if val != "true" && val != "false" {
		return errors.New(key + " needs true or false")
	}
	*dst = val == "true"
	return nil
}

// setString sets dst to the text inside the quotes of val.
func setString(dst *string, key, val string) error {
	if !strings.HasPrefix(val, `"`) {
		return errors.New(key + " needs a double-quoted string")
	}
	*dst = val[1 : len(val)-1]
	return nil
}
