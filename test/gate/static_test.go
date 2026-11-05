//go:build lbatest

// Package gate holds the static checks of the gate harness. They read the tree and
// the built lba, and they start no Chrome.
package gate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// The markers are split, so this file does not match its own scan. All are lower
// case, because the scan folds case.
const (
	byNameWord    = "kill" + "all"
	byPatternWord = "pk" + "ill"
	quitWord      = "qu" + "it"
	chromeWord    = "google" + " chrome"
	tellWord      = "tell" + " app" // Also the short form of AppleScript.
	bundleWord    = "com.google" + ".chrome"
	listWord      = "pg" + "rep"
	signalWord    = "ki" + "ll"
)

// seamString is in every tagged lba, because the paths package reads it. A release
// build must not have it. CFFIXED_USER_HOME cannot do this job yet: the linker drops
// it from a tagged lba until a tool calls paths.ChromeEnv.
const seamString = "LBA_TEST_CHROME_HOME"

// harnessStrings must stay out of a release lba.
var harnessStrings = []string{
	"CFFIXED_USER_HOME", "--remote-debugging", "--enable-unsafe-extension-debugging", seamString,
}

// bannedLine reports why a line can stop a program by name, or returns "".
func bannedLine(line string) string {
	line = strings.ToLower(line)
	hasChrome := strings.Contains(line, chromeWord) || strings.Contains(line, bundleWord)
	switch {
	case strings.Contains(line, byNameWord):
		return byNameWord
	case strings.Contains(line, byPatternWord):
		return byPatternWord
	case hasChrome && strings.Contains(line, quitWord):
		return quitWord + " with the Chrome name"
	case hasChrome && strings.Contains(line, tellWord):
		return "a script aimed at the Chrome name"
	case strings.Contains(line, listWord) && strings.Contains(line, signalWord):
		return "a signal to the pids of a name"
	}
	return ""
}

// scan returns one entry for each banned line under test/ and cmd/ and in the
// Makefile. It walks the file system, so a file that is not committed counts.
func scan(root string) ([]string, error) {
	var hits []string
	check := func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for i, line := range bytes.Split(data, []byte("\n")) {
			if why := bannedLine(string(line)); why != "" {
				hits = append(hits, fmt.Sprintf("%s:%d: %s", filepath.ToSlash(rel), i+1, why))
			}
		}
		return nil
	}
	skip := filepath.Join(root, "test", "gate", "bin")
	for _, top := range []string{"test", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case path == skip:
				return filepath.SkipDir
			case !d.Type().IsRegular():
				return nil
			}
			return check(path)
		})
		if err != nil {
			return nil, err
		}
	}
	if err := check(filepath.Join(root, "Makefile")); err != nil {
		return nil, err
	}
	return hits, nil
}

func TestBannedLine(t *testing.T) {
	chrome := `"Google` + ` Chrome"`
	for _, tc := range []struct {
		line   string
		banned bool
	}{
		{byNameWord + " Chrome", true},
		{strings.ToUpper(byNameWord) + " -9 Chrome", true},
		{"/usr/bin/" + byNameWord + " x", true},
		{byPatternWord + " -f chrome", true},
		{"sudo PK" + "ILL lba", true},
		{"osascript -e '" + quitWord + " app " + chrome + "'", true},
		{"osascript -e 'tell application " + chrome + " to " + quitWord + "'", true},
		{"osascript " + quitWord + " " + chrome, true},
		{strings.ToUpper(quitWord) + " " + strings.ToUpper(chrome), true},
		{`  tell application ` + chrome, true},
		{`TELL APPLICATION ` + strings.ToLower(chrome), true},
		{`tell app ` + chrome, true},
		{"osascript -e '" + quitWord + " app id \"com.google" + ".Chrome\"'", true},
		{signalWord + " -TERM $(" + listWord + " -x " + chrome + ")", true},
		{listWord + " -x x | xargs " + signalWord, true},

		{"", false},
		{"kill -TERM 123", false},
		{`kill -9 "$pid"`, false},
		{"pgrep -x " + chrome, false},
		{`/Applications/Google` + ` Chrome.app/Contents/MacOS/Google` + ` Chrome`, false},
		{"press <pid> --menu --name " + strings.ToUpper(quitWord[:1]) + quitWord[1:], false},
		{"Stop Chrome only by pid. Never signal or " + quitWord + " a program by its name.", false},
		{`tell application "Finder"`, false},
	} {
		t.Run(tc.line, func(t *testing.T) {
			if got := bannedLine(tc.line) != ""; got != tc.banned {
				t.Errorf("banned = %t, want %t", got, tc.banned)
			}
		})
	}
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanFindsPlantedWord(t *testing.T) {
	script := "osascript <<EOF\nok\n  tell application \"Google" + " Chrome\"\n    " + quitWord + "\n  end tell\nEOF\n"
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Makefile":              "all:\n\t" + byNameWord + " x\n",
		"cmd/lba/a.go":          "// clean\n" + byPatternWord + "\n",
		"test/deep/er/b.md":     "clean\n\nUse " + strings.ToUpper(byNameWord) + "\n",
		"test/gate/run.sh":      script,
		"test/gate/bin/uidrive": byNameWord + "\n", // A built program is not source.
		"test/gate/clean.sh":    "kill -TERM \"$pid\"\n",
		"internal/x.go":         byNameWord + "\n", // Outside the walk.
	})
	got, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Makefile:2: " + byNameWord,
		"cmd/lba/a.go:2: " + byPatternWord,
		"test/deep/er/b.md:3: " + byNameWord,
		"test/gate/run.sh:3: a script aimed at the Chrome name",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("hits:\n got %q\nwant %q", got, want)
	}
}

// A wrong root must fail, or the scan of the repository could pass with no files.
func TestScanFailsWithoutItsFiles(t *testing.T) {
	root := t.TempDir()
	if _, err := scan(root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("empty folder: err = %v", err)
	}
	writeTree(t, root, map[string]string{"test/a": "", "cmd/b": ""})
	if _, err := scan(root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no Makefile: err = %v", err)
	}
}

func TestRepoHasNoBannedLine(t *testing.T) {
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	hits, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, hit := range hits {
		t.Error(hit)
	}
}

// buildLine is the root and the words of the one go build line of make build.
type buildLine struct {
	root  string
	words []string
}

// readBuildLine asks make once for all the tests below.
var readBuildLine = sync.OnceValues(func() (buildLine, error) {
	root, err := repo.Root()
	if err != nil {
		return buildLine{}, err
	}
	cmd := exec.Command("make", "--no-print-directory", "-n", "build")
	cmd.Dir = root
	cmd.Env = gatetest.MakeEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return buildLine{}, fmt.Errorf("make -n build: %w\n%s", err, out)
	}
	var lines [][]string
	for line := range strings.Lines(string(out)) {
		if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "go" && fields[1] == "build" {
			lines = append(lines, fields)
		}
	}
	if len(lines) != 1 {
		return buildLine{}, fmt.Errorf("make -n build has %d go build lines, want 1:\n%s", len(lines), out)
	}
	return buildLine{root, lines[0]}, nil
})

// releaseBuild returns the root and the words of the go build line.
func releaseBuild(t *testing.T) (string, []string) {
	t.Helper()
	line, err := readBuildLine()
	if err != nil {
		t.Fatal(err)
	}
	return line.root, line.words
}

func TestMakeBuildLineHasNoTags(t *testing.T) {
	_, line := releaseBuild(t)
	for _, word := range line {
		if strings.HasPrefix(strings.TrimLeft(word, "-"), "tags") {
			t.Errorf("the go build line has a tag flag: %q", line)
		}
	}
}

// buildLba runs args with the output replaced by a temp path and returns the program.
func buildLba(t *testing.T, root string, args []string) []byte {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "lba")
	args = slices.Clone(args)
	at := slices.Index(args, "-o")
	if at < 0 || at+1 >= len(args) {
		t.Fatalf("no -o value in %q", args)
	}
	args[at+1] = bin
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = root
	cmd.Env = gatetest.MakeEnv("CGO_ENABLED=0") // The Makefile exports this.
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%q: %v\n%s", args, err, out)
	}
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReleaseBinaryHasNoHarnessStrings(t *testing.T) {
	root, line := releaseBuild(t)
	data := buildLba(t, root, line)
	for _, s := range harnessStrings {
		if bytes.Contains(data, []byte(s)) {
			t.Errorf("the release binary has %q", s)
		}
	}
}

// This is the control of the test above: the search finds the seam string when the
// tag puts it in.
func TestTaggedBinaryHasSeamString(t *testing.T) {
	root, line := releaseBuild(t)
	args := slices.Insert(slices.Clone(line), 2, "-tags", "lbatest")
	if !bytes.Contains(buildLba(t, root, args), []byte(seamString)) {
		t.Errorf("a %q build has no %q", args, seamString)
	}
}
