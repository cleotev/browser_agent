package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const badLine = "bad line, want key = true, false, an integer, or a double-quoted string"

// defaults is what Load returns with no file and no flags.
var defaults = Settings{Launch: true, QuietMS: 1500}

// setHome points the config folder at a new temp folder and returns it. make
// test also runs the tag lbatest, so LBA_TEST_ROOT must be empty.
func setHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LBA_HOME", dir)
	t.Setenv("LBA_TEST_ROOT", "")
	return dir
}

// writeConfig writes the config file in dir.
func writeConfig(t *testing.T, dir, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
}

// run calls Load and returns the settings, the stderr text, and the error.
func run(args ...string) (Settings, string, error) {
	var stderr strings.Builder
	s, err := Load(args, &stderr)
	return s, stderr.String(), err
}

// load writes file to a new config folder and calls Load.
func load(t *testing.T, file string, args ...string) (Settings, string, error) {
	t.Helper()
	writeConfig(t, setHome(t), file)
	return run(args...)
}

// wantSettings fails the test unless err is nil and s is want.
func wantSettings(t *testing.T, s Settings, err error, want Settings) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if s != want {
		t.Fatalf("got %+v, want %+v", s, want)
	}
}

// wantWarnings fails the test unless stderr has one line for each entry of want,
// and each line starts with the lba mcp prefix and ends with its entry.
func wantWarnings(t *testing.T, stderr string, want ...string) {
	t.Helper()
	var lines []string
	if stderr != "" {
		lines = strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d warnings, want %d: %q", len(lines), len(want), stderr)
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, "lba mcp: ") || !strings.HasSuffix(line, want[i]) {
			t.Errorf("warning %d = %q, want the end %q", i, line, want[i])
		}
	}
}

func TestDefaults(t *testing.T) {
	setHome(t)
	s, stderr, err := run()
	wantSettings(t, s, err, defaults)
	wantWarnings(t, stderr)
}

func TestKeyWinsOverDefault(t *testing.T) {
	tests := []struct {
		line string
		want Settings
	}{
		{`profile = "Profile 1"`, Settings{Profile: "Profile 1", Launch: true, QuietMS: 1500}},
		{`launch = false`, Settings{QuietMS: 1500}},
		{`screenshots = true`, Settings{Launch: true, Screenshots: true, QuietMS: 1500}},
		{`dev_tools = true`, Settings{Launch: true, DevTools: true, QuietMS: 1500}},
		{`eval_js = true`, Settings{Launch: true, EvalJS: true, QuietMS: 1500}},
		{`quiet_ms = 3000`, Settings{Launch: true, QuietMS: 3000}},
		{`secrets_file = "/x/accounts.md"`, Settings{Launch: true, QuietMS: 1500, SecretsFile: "/x/accounts.md"}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			s, stderr, err := load(t, tt.line+"\n")
			wantSettings(t, s, err, tt.want)
			wantWarnings(t, stderr)
		})
	}
}

func TestFlagWinsOverKey(t *testing.T) {
	const file = "profile = \"file\"\nquiet_ms = 3000\nscreenshots = false\ndev_tools = false\n"
	s, stderr, err := load(t, file, "--profile", "flag", "--quiet-ms", "4000", "--screenshots", "--dev-tools")
	wantSettings(t, s, err, Settings{Profile: "flag", Launch: true, Screenshots: true, DevTools: true, QuietMS: 4000})
	wantWarnings(t, stderr)
}

func TestFlagSetToZeroWinsOverKey(t *testing.T) {
	const file = "profile = \"file\"\nquiet_ms = 3000\nscreenshots = true\n"
	base := Settings{Profile: "file", Launch: true, Screenshots: true, QuietMS: 3000}
	tests := []struct {
		name string
		args []string
		edit func(*Settings)
	}{
		{"quiet two words", []string{"--quiet-ms", "0"}, func(s *Settings) { s.QuietMS = 0 }},
		{"quiet one word", []string{"--quiet-ms=0"}, func(s *Settings) { s.QuietMS = 0 }},
		{"screenshots", []string{"--screenshots=false"}, func(s *Settings) { s.Screenshots = false }},
		{"profile two words", []string{"--profile", ""}, func(s *Settings) { s.Profile = "" }},
		{"profile one word", []string{"--profile="}, func(s *Settings) { s.Profile = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, stderr, err := load(t, file, tt.args...)
			want := base
			tt.edit(&want)
			wantSettings(t, s, err, want)
			wantWarnings(t, stderr)
		})
	}
}

func TestUnsetFlagKeepsKey(t *testing.T) {
	s, stderr, err := load(t, "quiet_ms = 3000\nlaunch = false\n", "--profile", "x")
	wantSettings(t, s, err, Settings{Profile: "x", QuietMS: 3000})
	wantWarnings(t, stderr)
}

func TestClientNameFlag(t *testing.T) {
	t.Run("value", func(t *testing.T) {
		s, stderr, err := load(t, "", "--client-name", "demo")
		wantSettings(t, s, err, Settings{Launch: true, QuietMS: 1500, ClientName: "demo"})
		wantWarnings(t, stderr)
	})
	t.Run("empty", func(t *testing.T) {
		s, stderr, err := load(t, "", "--client-name", "")
		wantSettings(t, s, err, defaults)
		wantWarnings(t, stderr)
	})
	t.Run("key", func(t *testing.T) {
		s, stderr, err := load(t, `client_name = "x"`)
		wantSettings(t, s, err, defaults)
		wantWarnings(t, stderr, `unknown key "client_name"`)
	})
}

func TestGrammarAccepts(t *testing.T) {
	off := Settings{QuietMS: 1500}
	named := func(p string) Settings { return Settings{Profile: p, Launch: true, QuietMS: 1500} }
	tests := []struct {
		name string
		file string
		want Settings
	}{
		{"blank", "\n\n", defaults},
		{"spaces only", "  \t \n", defaults},
		{"comment", "# launch = false\n", defaults},
		{"bare hash", "#\n", defaults},
		{"indented comment", " \t# note\n", defaults},
		{"comment with a tab", "# a\tb\n", defaults},
		{"comment in UTF-8", "# Grüße\n", defaults},
		{"no spaces", "launch=false\n", off},
		{"tabs", "launch\t=\tfalse\n", off},
		{"indent", "  launch = false\n", off},
		{"trailing spaces", "launch = false  \t\n", off},
		{"trailing comment", "launch = false # off\n", off},
		{"comment against the value", "launch = false#off\n", off},
		{"hash in a string", `profile = "a#b"` + "\n", named("a#b")},
		{"empty string", `profile = ""` + "\n", defaults},
		{"UTF-8 string", `profile = "Профиль 1"` + "\n", named("Профиль 1")},
		{"tab in a string", "profile = \"a\tb\"\n", named("a\tb")},
		{"CRLF", "launch = false\r\n# note\r\n\r\n", off},
		{"no final newline", "launch = false", off},
		{"negative zero", "quiet_ms = -0\n", Settings{Launch: true}},
		{"zero", "quiet_ms = 0\n", Settings{Launch: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, stderr, err := load(t, tt.file)
			wantSettings(t, s, err, tt.want)
			wantWarnings(t, stderr)
		})
	}
}

func TestGrammarRejects(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		value string // Must not reach stderr. "" for a line with no value of its own.
	}{
		{"backslash", `profile = "zq\tx"`, "zq"},
		{"escaped quote", `profile = "zq\"x"`, "zq"},
		{"single quotes", `profile = 'zqx'`, "zqx"},
		{"triple quotes", `profile = """zqx"""`, "zqx"},
		{"plus sign", `quiet_ms = +5`, "+5"},
		{"underscore", `quiet_ms = 1_000`, "1_000"},
		{"hex", `quiet_ms = 0x10`, "0x10"},
		{"float", `quiet_ms = 1.5`, "1.5"},
		{"table", `[zqx]`, "zqx"},
		{"dotted key", `zq.x = 1`, "zq.x"},
		{"quoted key", `"zqx" = 1`, "zqx"},
		{"leading zero", `quiet_ms = 007`, "007"},
		{"upper-case bool", `launch = TRUE`, "TRUE"},
		{"word", `launch = yes`, "yes"},
		{"control in a string", "profile = \"zq\x01x\"", "zq"},
		{"control in a comment", "launch = false # zq\x01x", "zq"},
		{"delete in a comment", "# zq\x7fx", "zq"},
		{"NUL", "launch\x00 = false", ""},
		{"inner CR", "launch = false\rx", ""},
		{"invalid UTF-8 in a string", "profile = \"zq\xffx\"", "zq"},
		{"invalid UTF-8 in a comment", "# zq\xffx", "zq"},
		{"BOM", "\xef\xbb\xbflaunch = false", ""},
		{"unterminated", `profile = "zqx`, "zqx"},
		{"trailing text", `launch = false zqx`, "zqx"},
		{"no value", `launch =`, ""},
		{"no key", `= false`, ""},
		{"key only", `launch`, ""},
		{"text only", `sk-zqx`, "sk-zqx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setHome(t)
			writeConfig(t, dir, tt.line+"\n")
			s, stderr, err := run()
			wantSettings(t, s, err, defaults)
			path := filepath.Join(dir, "config")
			wantWarnings(t, stderr, fmt.Sprintf("config %s:1: %s", path, badLine))
			// The temp path can hold the test name, so take it out first.
			if text := strings.ReplaceAll(stderr, path, ""); tt.value != "" && strings.Contains(text, tt.value) {
				t.Fatalf("stderr %q holds the value %q", stderr, tt.value)
			}
		})
	}
}

func TestBareCRAtEndWarns(t *testing.T) {
	s, stderr, err := load(t, "launch = false\r")
	wantSettings(t, s, err, defaults)
	wantWarnings(t, stderr, badLine)
}

func TestBareStringWarns(t *testing.T) {
	s, stderr, err := load(t, "profile = Work\n")
	wantSettings(t, s, err, defaults)
	wantWarnings(t, stderr, badLine)
	if strings.Contains(stderr, "Work") {
		t.Fatalf("stderr %q holds the value", stderr)
	}
}

func TestUnknownKeyWarns(t *testing.T) {
	for _, key := range []string{"foo", "Launch"} {
		t.Run(key, func(t *testing.T) {
			s, stderr, err := load(t, key+" = true\n")
			wantSettings(t, s, err, defaults)
			wantWarnings(t, stderr, fmt.Sprintf("unknown key %q", key))
		})
	}
}

func TestWrongTypeWarns(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{`launch = 1`, "launch needs true or false"},
		{`launch = "true"`, "launch needs true or false"},
		{`screenshots = 0`, "screenshots needs true or false"},
		{`dev_tools = 0`, "dev_tools needs true or false"},
		{`eval_js = 1`, "eval_js needs true or false"},
		{`profile = 5`, "profile needs a double-quoted string"},
		{`secrets_file = false`, "secrets_file needs a double-quoted string"},
		{`quiet_ms = "5"`, "quiet_ms needs an integer"},
		{`quiet_ms = true`, "quiet_ms needs an integer"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			s, stderr, err := load(t, tt.line+"\n")
			wantSettings(t, s, err, defaults)
			wantWarnings(t, stderr, tt.want)
		})
	}
}

func TestRepeatKeyFirstWins(t *testing.T) {
	s, stderr, err := load(t, "profile = \"a\"\nprofile = \"b\"\nprofile = \"c\"\n")
	wantSettings(t, s, err, Settings{Profile: "a", Launch: true, QuietMS: 1500})
	const want = `repeat of key "profile", the first value stays`
	wantWarnings(t, stderr, want, want)
}

func TestBadLineDoesNotCountAsRepeat(t *testing.T) {
	s, stderr, err := load(t, "quiet_ms = -1\nquiet_ms = 500\n")
	wantSettings(t, s, err, Settings{Launch: true, QuietMS: 500})
	wantWarnings(t, stderr, "quiet_ms must not be negative")
}

func TestGoodLinesSurviveBadLines(t *testing.T) {
	dir := setHome(t)
	writeConfig(t, dir, strings.Join([]string{
		`# a note`,
		`profile = "Work"`,
		`nope`,
		``,
		`foo = 1`,
		`launch = 3`,
		`quiet_ms = 700`,
		`profile = "Other"`,
		`screenshots = true`,
	}, "\n"))
	s, stderr, err := run()
	wantSettings(t, s, err, Settings{Profile: "Work", Launch: true, Screenshots: true, QuietMS: 700})
	path := filepath.Join(dir, "config")
	wantWarnings(t, stderr,
		fmt.Sprintf("config %s:3: %s", path, badLine),
		fmt.Sprintf(`config %s:5: unknown key "foo"`, path),
		fmt.Sprintf("config %s:6: launch needs true or false", path),
		fmt.Sprintf(`config %s:8: repeat of key "profile", the first value stays`, path))
}

func TestSecretsFileKeepsTilde(t *testing.T) {
	s, _, err := load(t, `secrets_file = "~/x"`)
	if err != nil {
		t.Fatal(err)
	}
	if s.SecretsFile != "~/x" {
		t.Fatalf("SecretsFile = %q", s.SecretsFile)
	}
}

func TestQuietBounds(t *testing.T) {
	const capText = "quiet_ms is over the cap, using 10000"
	tests := []struct {
		value  string
		want   int
		capped bool
	}{
		{"0", 0, false},
		{"1", 1, false},
		{"9999", 9999, false},
		{"10000", 10000, false},
		{"10001", 10000, true},
		{"20000", 10000, true},
		{"9223372036854775807", 10000, true},
	}
	check := func(t *testing.T, s Settings, stderr string, err error, want int, capped bool) {
		t.Helper()
		wantSettings(t, s, err, Settings{Launch: true, QuietMS: want})
		if capped {
			wantWarnings(t, stderr, capText)
		} else {
			wantWarnings(t, stderr)
		}
	}
	for _, tt := range tests {
		t.Run("file "+tt.value, func(t *testing.T) {
			s, stderr, err := load(t, "quiet_ms = "+tt.value+"\n")
			check(t, s, stderr, err, tt.want, tt.capped)
		})
		t.Run("flag "+tt.value, func(t *testing.T) {
			s, stderr, err := load(t, "", "--quiet-ms", tt.value)
			check(t, s, stderr, err, tt.want, tt.capped)
		})
	}
}

func TestQuietNegativeInFile(t *testing.T) {
	for _, value := range []string{"-1", "-9223372036854775808"} {
		t.Run(value, func(t *testing.T) {
			s, stderr, err := load(t, "quiet_ms = "+value+"\n")
			wantSettings(t, s, err, defaults)
			wantWarnings(t, stderr, "quiet_ms must not be negative")
		})
	}
}

func TestQuietOverflowInFile(t *testing.T) {
	for _, value := range []string{
		"9223372036854775808",
		"-9223372036854775809",
		"123456789012345678901234567890",
	} {
		t.Run(value, func(t *testing.T) {
			dir := setHome(t)
			writeConfig(t, dir, "quiet_ms = "+value+"\n")
			s, stderr, err := run()
			wantSettings(t, s, err, defaults)
			wantWarnings(t, stderr, "quiet_ms is out of range")
			// The temp path holds the test name, so take it out first.
			if text := strings.ReplaceAll(stderr, dir, ""); strings.Contains(text, value) {
				t.Fatalf("stderr %q holds the value", stderr)
			}
		})
	}
}

func TestQuietFlagRejected(t *testing.T) {
	for _, value := range []string{"-1", "9223372036854775808", "abc", "1.5", ""} {
		t.Run("value "+value, func(t *testing.T) {
			_, stderr, err := load(t, "", "--quiet-ms", value)
			if err == nil {
				t.Fatal("got no error")
			}
			if stderr == "" {
				t.Fatal("stderr is empty")
			}
		})
	}
}

func TestCapAfterMerge(t *testing.T) {
	t.Run("low flag over a high key", func(t *testing.T) {
		s, stderr, err := load(t, "quiet_ms = 20000\n", "--quiet-ms", "500")
		wantSettings(t, s, err, Settings{Launch: true, QuietMS: 500})
		wantWarnings(t, stderr)
	})
	t.Run("high flag over a low key", func(t *testing.T) {
		s, stderr, err := load(t, "quiet_ms = 500\n", "--quiet-ms", "20000")
		wantSettings(t, s, err, Settings{Launch: true, QuietMS: 10000})
		wantWarnings(t, stderr, "quiet_ms is over the cap, using 10000")
	})
}

func TestCapQuietMS(t *testing.T) {
	for in, want := range map[int]int{0: 0, 9999: 9999, 10000: 10000, 10001: 10000} {
		if got := CapQuietMS(in); got != want {
			t.Errorf("CapQuietMS(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestEmptyFile(t *testing.T) {
	s, stderr, err := load(t, "")
	wantSettings(t, s, err, defaults)
	wantWarnings(t, stderr)
}

func TestMissingFileIsSilent(t *testing.T) {
	setHome(t)
	s, stderr, err := run("--profile", "x")
	wantSettings(t, s, err, Settings{Profile: "x", Launch: true, QuietMS: 1500})
	wantWarnings(t, stderr)
}

func TestMissingFolderNotCreated(t *testing.T) {
	dir := filepath.Join(setHome(t), "absent")
	t.Setenv("LBA_HOME", dir)
	s, stderr, err := run()
	wantSettings(t, s, err, defaults)
	wantWarnings(t, stderr)
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Stat = %v, want the folder absent", err)
	}
}

func TestUnreadableFileWarns(t *testing.T) {
	dir := setHome(t)
	if err := os.Mkdir(filepath.Join(dir, "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, stderr, err := run()
	wantSettings(t, s, err, defaults)
	wantWarnings(t, stderr, "is a directory")
	if !strings.HasPrefix(stderr, "lba mcp: config not read: ") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestRelativeLBAHomeWarns(t *testing.T) {
	setHome(t)
	t.Setenv("LBA_HOME", "rel/dir")
	s, stderr, err := run("--profile", "x")
	wantSettings(t, s, err, Settings{Profile: "x", Launch: true, QuietMS: 1500})
	wantWarnings(t, stderr, `LBA_HOME "rel/dir" is not an absolute path`)
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		text string
	}{
		{"unknown flag", []string{"--nope"}, "-nope"},
		{"positional", []string{"extra"}, `lba mcp: unexpected argument "extra"`},
		{"word after a bool flag", []string{"--screenshots", "false", "--profile", "x"},
			`lba mcp: unexpected argument "false"`},
		{"no launch flag", []string{"--launch=false"}, "-launch"},
		{"no eval_js flag", []string{"--eval-js"}, "-eval-js"},
		{"negative quiet", []string{"--quiet-ms=-1"}, "lba mcp: --quiet-ms must not be negative"},
		{"help", []string{"--help"}, "Usage of lba mcp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The bad line shows that a usage error does not read the file.
			_, stderr, err := load(t, "nope\n", tt.args...)
			if err == nil {
				t.Fatal("got no error")
			}
			if strings.Count(stderr, tt.text) != 1 {
				t.Fatalf("stderr %q does not hold %q once", stderr, tt.text)
			}
			if strings.Contains(stderr, "lba mcp: config") {
				t.Fatalf("stderr %q has a config warning", stderr)
			}
		})
	}
}

func TestHelpStatesRealDefaults(t *testing.T) {
	_, stderr, err := load(t, "", "--help")
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("got %v, want flag.ErrHelp", err)
	}
	if !strings.Contains(stderr, "(default: 1500)") {
		t.Fatalf("stderr = %q", stderr)
	}
	if strings.Contains(stderr, "-launch") {
		t.Fatalf("stderr %q names a launch flag", stderr)
	}
}

func TestOutputStaysOffStdout(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	old := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })

	_, warned, _ := load(t, "nope\n")
	_, usage, _ := load(t, "", "--nope")
	os.Stdout = old
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("stdout = %q", got)
	}
	if warned == "" || usage == "" {
		t.Fatalf("stderr is empty: %q, %q", warned, usage)
	}
}
