package main

import (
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

// userDocs are the user documents whose commands TestUserDocsNameRealModes reads (#505,
// #506).
var userDocs = []string{"README.md", "docs/user/FAULTS.md", "docs/user/UNINSTALL.md"}

var (
	// fenceLine opens or closes a fenced code block, with the info string after the marks.
	fenceLine = regexp.MustCompile("^\\s*(```|~~~)(.*)$")
	// lbaCommand is a command of the program: lba, or a path that ends in /lba, also in
	// quotation marks as "$(go env GOPATH)/bin/lba", then a space and the next word. A
	// word of a stderr line such as "lba mcp: ..." ends at its colon.
	lbaCommand = regexp.MustCompile(`^(?:lba|\S*/lba|"[^"]*/lba") ([^\s:]+)`)
)

// docCommand is the word after the program name of one lba command of a document, with
// the number of its line.
type docCommand struct {
	word string
	line int
}

// docCommands returns each lba command of doc: each code span, and each line of a fenced
// code block, that starts with lba or with a path that ends in /lba. A block with the
// info string text holds the output of a command, as the line "lba 0.5.0" that lba
// version prints, so its lines are no commands.
func docCommands(doc string) []docCommand {
	var cmds []docCommand
	fence, output := false, false
	for n, line := range strings.Split(doc, "\n") {
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			fence = !fence
			output = fence && strings.TrimSpace(m[2]) == "text"
			continue
		}
		var texts []string
		if fence && !output {
			texts = []string{strings.TrimSpace(line)}
		} else if !fence {
			for _, m := range codeSpan.FindAllStringSubmatch(line, -1) {
				texts = append(texts, m[1])
			}
		}
		for _, text := range texts {
			if m := lbaCommand.FindStringSubmatch(text); m != nil {
				cmds = append(cmds, docCommand{m[1], n + 1})
			}
		}
	}
	return cmds
}

// A user document that names an lba command that is no mode sends a stranger to the usage
// text. The modes come from the help text (usageModes), so a new or renamed mode needs no
// change here.
func TestUserDocsNameRealModes(t *testing.T) {
	modes := usageModes()
	for _, doc := range userDocs {
		cmds := docCommands(readRepoFile(t, doc))
		t.Logf("%s names %d lba commands", doc, len(cmds))
		// A pattern that no longer matches the document would pass each command unread.
		if len(cmds) == 0 {
			t.Errorf("%s: no lba command found", doc)
		}
		for _, c := range cmds {
			if !slices.Contains(modes, c.word) {
				t.Errorf("%s:%d: lba %s is no mode of lba", doc, c.line, c.word)
			}
		}
	}

	t.Run("docCommands reads the code spans and the lines of a fence", func(t *testing.T) {
		doc := "Run `lba regster`.\n\n```sh\n~/.local/bin/lba statuss\n\"$(go env GOPATH)/bin/lba\" registr\n```\n\n" +
			"`lba mcp: a line` and `lba.host.json`.\n\n```text\nlba 0.5.0\n```\n"
		want := []docCommand{{"regster", 1}, {"statuss", 4}, {"registr", 5}, {"mcp", 8}}
		if got := docCommands(doc); !slices.Equal(got, want) {
			t.Errorf("docCommands = %v, want %v", got, want)
		}
	})
}

// supportDoc is the support list of the release (#505).
const supportDoc = "docs/user/SUPPORT.md"

// docVersion is a version in a document: digits and dots, with a digit at each end, so
// the dot that ends a sentence is no part of it.
const docVersion = `([0-9](?:[0-9.]*[0-9])?)`

// versionPlace is a place of a document that names the version of its release, with the
// groups that hold the version. Each place must be in the document, so a pattern that no
// longer matches fails and does not pass unread.
type versionPlace struct {
	name    string
	pattern *regexp.Regexp
}

var (
	goDirective = regexp.MustCompile(`(?m)^go (\S+)$`)
	// programVersion is the program and its version, as "This list is for LBA 0.5.0." and
	// the line "lba 0.5.0" that lba version prints.
	programVersion = versionPlace{"the program and its version", regexp.MustCompile(`(?i)\blba ` + docVersion)}
	// readmePlaces are the places of the README. The zip name and the release address
	// leave out the zip address, so one wrong version gives one problem. The command of
	// one given release has v<version>, with no digit, so no pattern reads it.
	readmePlaces = []versionPlace{
		{"the go install command", regexp.MustCompile(`cmd/lba@v` + docVersion)},
		{"the zip address", regexp.MustCompile(`releases/download/v([^/\s]+)/lba-extension-([^/\s]*?)\.zip`)},
		{"the zip name", regexp.MustCompile(`(?m)(?:^|[^/])lba-extension-([^/\s]*?)\.zip`)},
		{"the release address", regexp.MustCompile(`(?m)releases/download/v` + docVersion + `$`)},
		{"the program archive", regexp.MustCompile(`lba-` + docVersion + `-darwin-arm64`)},
		programVersion,
	}
)

// fixedValues returns the value of each line "<label> `<value>`" of text, the form of the
// line Extension ID: of docs/DEV_SETUP.md.
func fixedValues(text, label string) []string {
	var values []string
	for _, m := range regexp.MustCompile("(?m)^"+regexp.QuoteMeta(label)+" `([^`]*)`$").FindAllStringSubmatch(text, -1) {
		values = append(values, m[1])
	}
	return values
}

// versionProblems returns one line for each place of text that is not there, and one for
// each version of a place that is not version.
func versionProblems(text, version string, places []versionPlace) []string {
	var problems []string
	for _, p := range places {
		matches := p.pattern.FindAllStringSubmatch(text, -1)
		if len(matches) == 0 {
			problems = append(problems, fmt.Sprintf("%s is not there: no match of %s", p.name, p.pattern))
		}
		for _, m := range matches {
			for _, got := range m[1:] {
				if got != version {
					problems = append(problems, fmt.Sprintf("%s %q has %s, want %s, the text of VERSION",
						p.name, strings.TrimSpace(m[0]), got, version))
				}
			}
		}
	}
	return problems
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
		if got := fixedValues(support, c.label); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: the lines %s have %q, want one with %s, %s", supportDoc, c.label, got, c.want, c.source)
		}
	}
	for _, p := range versionProblems(support, version, []versionPlace{programVersion}) {
		t.Errorf("%s: %s", supportDoc, p)
	}

	readme := readRepoFile(t, "README.md")
	for _, p := range versionProblems(readme, version, readmePlaces) {
		t.Errorf("README.md: %s", p)
	}
	// The name of the zip holds the version, so the address under releases/latest gives
	// a 404 after the next release.
	if strings.Contains(readme, "releases/latest/download/lba-extension") {
		t.Error("README.md: an address of the zip has releases/latest/download, want releases/download/v<VERSION>")
	}

	other := version + ".1"
	for _, c := range []struct{ name, form string }{
		{"another version in the tag segment fails", "download/v%s/lba-extension"},
		{"another version in the zip name fails", "lba-extension-%s.zip"},
	} {
		t.Run(c.name, func(t *testing.T) {
			from, to := fmt.Sprintf(c.form, version), fmt.Sprintf(c.form, other)
			if !strings.Contains(readme, from) {
				t.Fatalf("README.md has no %s to change", from)
			}
			problems := versionProblems(strings.Replace(readme, from, to, 1), version, readmePlaces)
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, other) }) {
				t.Errorf("the problems are %q, want one with %s", problems, other)
			}
		})
	}
}
