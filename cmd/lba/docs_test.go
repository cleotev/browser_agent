package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
	fileSuffix = regexp.MustCompile(`\.[A-Za-z0-9]+$`)
	// A file of the repository root is cited by its name alone, as README.md.
	rootDoc  = regexp.MustCompile(`^[A-Z][A-Z0-9_]*\.md$`)
	testName = regexp.MustCompile(`^Test[A-Z][A-Za-z0-9_]*$`)
	testFunc = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)
	// A gate row: `<rows file>.json`, the row `<ID>`, or the rows `<ID>`, `<ID>`, and `<ID>`.
	rowCite = regexp.MustCompile("`([^`\n]+\\.json)`, the rows? ((?:`[^`\n]+`(?:,? and |, )?)+)")
)

// repoPath returns the path of a code span that names a file of the repository: a path
// from the repository root with a file suffix, with or without a line reference. A path
// below the home folder, a placeholder, a URL, and a bare file name of the computer (as
// audit.jsonl) are no repository path.
func repoPath(span string, topDirs map[string]bool) (string, bool) {
	p := strings.TrimSpace(lineRef.ReplaceAllString(span, ""))
	if p == "" || strings.ContainsAny(p, " \t<>*?{}()[]|=$~\"'") || strings.Contains(p, "://") ||
		strings.HasPrefix(p, "/") || strings.HasPrefix(p, ".") || !fileSuffix.MatchString(p) {
		return "", false
	}
	first, _, nested := strings.Cut(p, "/")
	if !nested {
		return p, rootDoc.MatchString(p)
	}
	return p, topDirs[first]
}

// citeProblems returns one line for each citation of doc that names nothing: a file
// that does not exist or that release/private.txt names, a test function that no
// _test.go file under cmd, internal, or test has, and a row id that its rows file does
// not have. It also returns the counts of the cited paths, tests, and rows.
func citeProblems(t *testing.T, doc string) (problems []string, paths, tests, rows int) {
	t.Helper()
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	topDirs := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			topDirs[e.Name()] = true
		}
	}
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
		p, ok := repoPath(span, topDirs)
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
			"and `docs/M5_PROJECT_PLAN.md`."
		problems, _, _, _ := citeProblems(t, doc)
		for _, want := range []string{"no_such_file.go", "TestNoSuchTestOfLBA", "A15-no-such-row", "M5_PROJECT_PLAN"} {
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
