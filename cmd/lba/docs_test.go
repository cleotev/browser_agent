package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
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

// userDocs are the user documents whose commands TestUserDocsNameRealModes reads (#506).
// The quick start README.md joins the list with #505.
var userDocs = []string{"docs/user/FAULTS.md", "docs/user/UNINSTALL.md"}

var (
	// fenceLine opens or closes a fenced code block.
	fenceLine = regexp.MustCompile("^\\s*(```|~~~)")
	// lbaCommand is a command of the program: lba, or a path that ends in /lba, then a
	// space and the next word. A word of a stderr line such as "lba mcp: ..." ends at its colon.
	lbaCommand = regexp.MustCompile(`^(?:lba|\S*/lba) ([^\s:]+)`)
)

// docCommands returns the word after the program name of each code span and of each line of
// a fenced code block of doc that starts with lba or with a path that ends in /lba, with its
// line number.
func docCommands(doc string) (words []string, lines []int) {
	fence := false
	for n, line := range strings.Split(doc, "\n") {
		if fenceLine.MatchString(line) {
			fence = !fence
			continue
		}
		texts := []string{strings.TrimSpace(line)}
		if !fence {
			texts = nil
			for _, m := range codeSpan.FindAllStringSubmatch(line, -1) {
				texts = append(texts, m[1])
			}
		}
		for _, text := range texts {
			if m := lbaCommand.FindStringSubmatch(text); m != nil {
				words = append(words, m[1])
				lines = append(lines, n+1)
			}
		}
	}
	return words, lines
}

// A user document that names an lba command that is no mode sends a stranger to the usage
// text. The modes come from the help text of the program, which prints one line for each
// mode (spec 17.6, S7), so a new or renamed mode needs no change here. The test never runs a
// mode.
func TestUserDocsNameRealModes(t *testing.T) {
	var help bytes.Buffer
	if code := run([]string{"no-such-mode"}, &help); code != 2 {
		t.Fatalf("run(no-such-mode) = %d, want 2", code)
	}
	modes := map[string]bool{}
	for line := range strings.Lines(help.String()) {
		if f := strings.Fields(line); strings.HasPrefix(line, "  ") && len(f) > 0 {
			modes[f[0]] = true
		}
	}
	if len(modes) == 0 {
		t.Fatalf("the help text names no mode:\n%s", help.String())
	}
	for _, doc := range userDocs {
		words, lines := docCommands(readRepoFile(t, doc))
		t.Logf("%s names %d lba commands", doc, len(words))
		// A pattern that no longer matches the document would pass each command unread.
		if len(words) == 0 {
			t.Errorf("%s: no lba command found", doc)
		}
		for i, word := range words {
			if !modes[word] {
				t.Errorf("%s:%d: lba %s is no mode of lba", doc, lines[i], word)
			}
		}
	}

	t.Run("a command that is no mode fails", func(t *testing.T) {
		doc := "Run `lba regster`.\n\n```sh\n~/.local/bin/lba statuss\n```\n\n`lba mcp: a line` and `lba.host.json`.\n"
		words, _ := docCommands(doc)
		if !slices.Equal(words, []string{"regster", "statuss", "mcp"}) {
			t.Errorf("docCommands = %q, want [regster statuss mcp]", words)
		}
	})
}
