package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/doctor"
)

// securityDoc is the threat model. It is a list of claims, each with the test or the
// gate row that proves it, so a claim whose test was renamed or removed would be a false
// claim with no sign. TestSecurityCitesRealTestsAndRows is that sign.
const securityDoc = "docs/user/SECURITY.md"

var (
	codeSpan = regexp.MustCompile("`([^`\n]+)`")
	// A line reference after a path: ":12", ":12-30", or ":12, :40".
	lineRef    = regexp.MustCompile(`:[0-9][0-9,: -]*$`)
	lineOnly   = regexp.MustCompile(`^:[0-9][0-9,: -]*$`)
	lineNumber = regexp.MustCompile(`[0-9]+`)
	fileSuffix = regexp.MustCompile(`\.[A-Za-z0-9]+$`)
	// A file of the repository root is cited by its name alone, as README.md or
	// SPEC_SUMMARY.html.
	rootDoc  = regexp.MustCompile(`^[A-Z][A-Z0-9_]*\.[A-Za-z]+$`)
	testName = regexp.MustCompile(`^Test[A-Z][A-Za-z0-9_]*$`)
	testFunc = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)
	// A gate row: `<rows file>.json`, the row `<ID>`, or the rows `<ID>`, `<ID>`, and `<ID>`.
	rowCite = regexp.MustCompile("`([^`\n]+\\.json)`, the rows? ((?:`[^`\n]+`(?:,? and |, )?)+)")
)

// repoPath returns the path of a code span that names a file of the repository: a path
// from the repository root with a file suffix, with or without a line reference. A path
// below the home folder, a placeholder, a URL, and a bare file name of the computer (as
// audit.jsonl) are no repository path. A path with a folder is always a repository
// path, so a misspelled first folder fails as a missing file and is not passed unread.
func repoPath(span string) (string, bool) {
	p := strings.TrimSpace(lineRef.ReplaceAllString(span, ""))
	if p == "" || strings.ContainsAny(p, " \t<>*?{}()[]|=$~\"'") || strings.Contains(p, "://") ||
		strings.HasPrefix(p, "/") || strings.HasPrefix(p, ".") || !fileSuffix.MatchString(p) {
		return "", false
	}
	if !strings.Contains(p, "/") {
		return p, rootDoc.MatchString(p)
	}
	return p, true
}

// lineCount returns the count of lines of the repository file p, or -1 if it cannot be read.
func lineCount(p string) int {
	body, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(p)))
	if err != nil {
		return -1
	}
	n := strings.Count(string(body), "\n")
	if len(body) > 0 && body[len(body)-1] != '\n' {
		n++
	}
	return n
}

// citeProblems returns one line for each citation of doc that names nothing: a file
// that does not exist or that release/private.txt names, a test function that no
// _test.go file under cmd, internal, or test has, and a row id that its rows file does
// not have. It also returns the counts of the cited paths, tests, and rows.
func citeProblems(t *testing.T, doc string) (problems []string, paths, tests, rows int) {
	t.Helper()
	var private []string
	for line := range strings.Lines(readRepoFile(t, "release/private.txt")) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			private = append(private, line)
		}
	}
	funcs := map[string]bool{}
	for _, dir := range []string{"cmd", "internal", "test"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return err
			}
			body, err := os.ReadFile(path)
			for _, m := range testFunc.FindAllStringSubmatch(string(body), -1) {
				funcs[m[1]] = true
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// Each line number of a citation is a line of its file: `path:12-30`, and a span
	// `:40` right after a span of that path.
	last := ""
	for _, m := range codeSpan.FindAllStringSubmatch(doc, -1) {
		span := m[1]
		ref := ""
		if lineOnly.MatchString(span) {
			ref = span
		} else if p, ok := repoPath(span); ok {
			last = p
			ref = lineRef.FindString(span)
		} else {
			last = ""
		}
		if ref == "" || last == "" {
			continue
		}
		lines := lineCount(last)
		for _, s := range lineNumber.FindAllString(ref, -1) {
			if n, err := strconv.Atoi(s); lines >= 0 && (err != nil || n == 0 || n > lines) {
				problems = append(problems, last+" has no line "+s+": it has "+strconv.Itoa(lines)+" lines")
			}
		}
	}

	seen := map[string]bool{}
	for _, m := range codeSpan.FindAllStringSubmatch(doc, -1) {
		span := m[1]
		if seen[span] {
			continue
		}
		seen[span] = true
		if testName.MatchString(span) {
			tests++
			if !funcs[span] {
				problems = append(problems, "the test "+span+" is no function of a _test.go file under cmd, internal, or test")
			}
			continue
		}
		p, ok := repoPath(span)
		if !ok {
			continue
		}
		paths++
		if listed(t, private, p) {
			problems = append(problems, p+" is a private path of release/private.txt, which the public tree does not have")
		} else if info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(p))); err != nil || info.IsDir() {
			problems = append(problems, p+" is no file of the repository")
		}
	}

	for _, m := range rowCite.FindAllStringSubmatch(doc, -1) {
		file := m[1]
		body, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(file)))
		if err != nil {
			problems = append(problems, "the rows file "+file+" cannot be read")
			continue
		}
		var table []struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &table); err != nil {
			problems = append(problems, "the rows file "+file+" is no list of rows: "+err.Error())
			continue
		}
		ids := map[string]bool{}
		for _, row := range table {
			ids[row.ID] = true
		}
		for _, id := range codeSpan.FindAllStringSubmatch(m[2], -1) {
			rows++
			if !ids[id[1]] {
				problems = append(problems, "the rows file "+file+" has no row "+id[1])
			}
		}
	}
	return problems, paths, tests, rows
}

// The document is public, and gate step REL runs this test in the public tree, so a
// citation of a private path also fails here, before REL.
func TestSecurityCitesRealTestsAndRows(t *testing.T) {
	problems, paths, tests, rows := citeProblems(t, readRepoFile(t, securityDoc))
	t.Logf("%s cites %d files, %d tests, and %d gate rows", securityDoc, paths, tests, rows)
	for _, p := range problems {
		t.Errorf("%s: %s", securityDoc, p)
	}
	// A pattern that no longer matches the document would pass each citation unread.
	if paths == 0 || tests == 0 || rows == 0 {
		t.Errorf("%s: read %d paths, %d tests, and %d rows; each count must be above 0", securityDoc, paths, tests, rows)
	}

	t.Run("a false citation fails", func(t *testing.T) {
		doc := "`cmd/lba/no_such_file.go:12`, `TestNoSuchTestOfLBA`, `test/acceptance/m5/rows/a15.json`, the row `A15-no-such-row`, " +
			"`docs/M5_PROJECT_PLAN.md`, `SPEC_SUMMARY.html`, `interal/daemon/loop.go`, `cmd/lba/main.go:12`, `:99999`, " +
			"and `cmd/lba/docs_test.go:88888`."
		problems, _, _, _ := citeProblems(t, doc)
		for _, want := range []string{"no_such_file.go", "TestNoSuchTestOfLBA", "A15-no-such-row", "M5_PROJECT_PLAN",
			"SPEC_SUMMARY", "interal/daemon", "main.go has no line 99999", "docs_test.go has no line 88888"} {
			found := false
			for _, p := range problems {
				found = found || strings.Contains(p, want)
			}
			if !found {
				t.Errorf("no problem for %s in %q", want, problems)
			}
		}
	})
}

// modeDocs are the user documents whose commands run lba with a mode (#505).
var modeDocs = []string{"README.md"}

// lbaMode returns the second word of a command whose first word is lba or a path that
// ends in /lba, with no quotation marks. A first word in quotation marks runs to the
// closing mark, as "$(go env GOPATH)/bin/lba". A command with no second word, as the
// path of the program alone, has no mode.
func lbaMode(command string) (string, bool) {
	c := strings.TrimSpace(command)
	first, rest, _ := strings.Cut(c, " ")
	if len(c) > 1 && (c[0] == '"' || c[0] == '\'') {
		if word, after, ok := strings.Cut(c[1:], c[:1]); ok {
			first, rest = word, after
		}
	}
	words := strings.Fields(rest)
	if (first != "lba" && !strings.HasSuffix(first, "/lba")) || len(words) == 0 {
		return "", false
	}
	return strings.Trim(words[0], `"'`), true
}

// modeProblems returns one line for each command of text with a mode that is not one of
// modes, and the count of the commands with a mode. A command is an inline code span
// outside a fenced block, or a line of a fenced block with the info string sh. Another
// fenced block holds output, as the line lba 0.5.0 of lba version, so it is not read.
func modeProblems(text string, modes []string) (problems []string, checked int) {
	inFence, info, n := false, "", 0
	for line := range strings.Lines(text) {
		n++
		line = strings.TrimSuffix(line, "\n")
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "```"); ok {
			inFence, info = !inFence, strings.TrimSpace(rest)
			continue
		}
		var commands []string
		if !inFence {
			for _, m := range codeSpan.FindAllStringSubmatch(line, -1) {
				commands = append(commands, m[1])
			}
		} else if info == "sh" {
			commands = []string{line}
		}
		for _, c := range commands {
			mode, ok := lbaMode(c)
			if !ok {
				continue
			}
			checked++
			if !slices.Contains(modes, mode) {
				problems = append(problems, fmt.Sprintf("line %d: %q has the mode %s, which is none of %s",
					n, c, mode, strings.Join(modes, ", ")))
			}
		}
	}
	return problems, checked
}

// Each command of a user document runs a mode of the help text (spec 17.6, S7; #505).
// run with an unknown mode prints the help text and runs no mode.
func TestUserDocsNameRealModes(t *testing.T) {
	var help bytes.Buffer
	if code := run([]string{"no-such-mode"}, &help); code != 2 {
		t.Fatalf("run(no-such-mode) = %d, want 2", code)
	}
	modes := usageModes(help.String())
	for _, doc := range modeDocs {
		problems, checked := modeProblems(readRepoFile(t, doc), modes)
		for _, p := range problems {
			t.Errorf("%s: %s", doc, p)
		}
		// A scan that no longer finds the commands would pass each one unread.
		if checked == 0 {
			t.Errorf("%s: read no command of lba with a mode; want at least 1", doc)
		}
	}

	t.Run("a changed line fails", func(t *testing.T) {
		text := "```sh\nlba doctr\n\"$HOME/.local/bin/lba\" regster\n~/.local/bin/lba\n```\n\n" +
			"Run `lba versoin`, then `lba version`.\n\n```text\nlba 0.5.0\n```\n"
		problems, checked := modeProblems(text, modes)
		if checked != 4 || len(problems) != 3 {
			t.Errorf("checked %d commands with the problems %q, want 4 commands and 3 problems", checked, problems)
		}
		for i, want := range []string{"doctr", "regster", "versoin"} {
			if i < len(problems) && !strings.Contains(problems[i], want) {
				t.Errorf("problem %d is %q, want one with %s", i, problems[i], want)
			}
		}
	})
}

// supportDoc is the support list of the release (#505).
const supportDoc = "docs/user/SUPPORT.md"

// docVersion is a version in a document: digits and dots, with a digit at each end, so
// the dot that ends a sentence is no part of it.
const docVersion = `([0-9](?:[0-9.]*[0-9])?)`

var (
	goDirective = regexp.MustCompile(`(?m)^go (\S+)$`)
	listVersion = regexp.MustCompile(`(?m)^This list is for LBA ` + docVersion + `\.`)
	// readmeVersions are the places of the README that name the version of its release,
	// with the groups that hold it. The go install command and the zip address must be
	// there. The command of one given release has v<version>, with no digit, so no
	// pattern reads it.
	readmeVersions = []struct {
		name    string
		pattern *regexp.Regexp
		need    bool
	}{
		{"the go install command", regexp.MustCompile(`cmd/lba@v` + docVersion), true},
		{"the zip address", regexp.MustCompile(`releases/download/v([^/\s]+)/lba-extension-([^/\s]*?)\.zip`), true},
		{"the zip name", regexp.MustCompile(`lba-extension-([^/\s]*?)\.zip`), false},
		{"the release address", regexp.MustCompile(`releases/download/v` + docVersion), false},
		{"the program archive", regexp.MustCompile(`lba-` + docVersion + `-darwin-arm64`), false},
		{"the output line", regexp.MustCompile(`\blba ([0-9]+\.[0-9]+\.[0-9]+)\b`), false},
		{"the README line", regexp.MustCompile(`This README is for LBA ` + docVersion), false},
	}
)

// fixedValue returns the value of the one line "<label> `<value>`" of text.
func fixedValue(text, label string) (string, error) {
	var lines []string
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, label) {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}
	if len(lines) != 1 {
		return "", fmt.Errorf("want one line %q, got %d", label, len(lines))
	}
	m := regexp.MustCompile("^" + regexp.QuoteMeta(label) + " `([^`]+)`$").FindStringSubmatch(lines[0])
	if m == nil {
		return "", fmt.Errorf("bad line %q, want %s `<value>`", lines[0], label)
	}
	return m[1], nil
}

// readmeVersionProblems returns one line for each place of the README text with another
// version than version, one for each place that must be there and is not, and one for an
// address of the zip under releases/latest, which gives the zip of a later release.
func readmeVersionProblems(text, version string) []string {
	var problems []string
	for _, r := range readmeVersions {
		matches := r.pattern.FindAllStringSubmatch(text, -1)
		if r.need && len(matches) == 0 {
			problems = append(problems, fmt.Sprintf("%s is not there: no match of %s", r.name, r.pattern))
		}
		for _, m := range matches {
			for _, got := range m[1:] {
				if got != version {
					problems = append(problems, fmt.Sprintf("%s %q has %s, want %s, the text of VERSION", r.name, m[0], got, version))
				}
			}
		}
	}
	if strings.Contains(text, "releases/latest/download/lba-extension") {
		problems = append(problems, "an address of releases/latest/download/lba-extension gives the zip of the latest release, not of this one")
	}
	return problems
}

// otherVersion returns version, of the form MAJOR.MINOR.PATCH, with a patch number one
// higher.
func otherVersion(version string) string {
	m := versionForm.FindStringSubmatch(version)
	patch, _ := strconv.Atoi(m[3])
	return m[1] + "." + m[2] + "." + strconv.Itoa(patch+1)
}

// The support list states the versions of the build, and the README states the version
// of its release in each command and address that names one (#505). The extension test
// "SUPPORT.md records the minimum Chrome version of the manifest" reads the line
// Minimum Chrome version:.
func TestSupportListMatchesTheBuild(t *testing.T) {
	version := repoVersion(t)
	support := readRepoFile(t, supportDoc)
	goLine := goDirective.FindStringSubmatch(readRepoFile(t, "go.mod"))
	if goLine == nil {
		t.Fatal("go.mod has no go line")
	}
	for _, c := range []struct{ label, want, source string }{
		{"Go version for a build:", goLine[1], "the go line of go.mod"},
		{"Minimum macOS version:", strconv.Itoa(doctor.MinMacOS), "doctor.MinMacOS"},
	} {
		if got, err := fixedValue(support, c.label); err != nil {
			t.Errorf("%s: %v", supportDoc, err)
		} else if got != c.want {
			t.Errorf("%s: %s %s, want %s, %s", supportDoc, c.label, got, c.want, c.source)
		}
	}
	var listed []string
	for _, m := range listVersion.FindAllStringSubmatch(support, -1) {
		listed = append(listed, m[1])
	}
	if !slices.Equal(listed, []string{version}) {
		t.Errorf("%s: the lines This list is for LBA <version>. have %q, want one with %s, the text of VERSION", supportDoc, listed, version)
	}

	readme := readRepoFile(t, "README.md")
	for _, p := range readmeVersionProblems(readme, version) {
		t.Errorf("README.md: %s", p)
	}

	other := otherVersion(version)
	for _, c := range []struct{ name, from, to string }{
		{"another version in the tag segment fails", "download/v" + version + "/lba-extension", "download/v" + other + "/lba-extension"},
		{"another version in the zip name fails", "lba-extension-" + version + ".zip", "lba-extension-" + other + ".zip"},
	} {
		t.Run(c.name, func(t *testing.T) {
			problems := readmeVersionProblems(strings.Replace(readme, c.from, c.to, 1), version)
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, c.to) }) {
				t.Errorf("the problems are %q, want one with %s", problems, c.to)
			}
		})
	}
}
