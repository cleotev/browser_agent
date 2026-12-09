package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"iter"
	"maps"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"

	"github.com/cleotev/browser_agent/internal/doctor"
	"github.com/cleotev/browser_agent/internal/version"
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

// repoPrivateLines returns the patterns of release/private.txt (#484), for listed. The
// public tree has the file too, so a test that reads it passes in both trees.
func repoPrivateLines(t *testing.T) []string {
	t.Helper()
	var private []string
	for line := range strings.Lines(readRepoFile(t, "release/private.txt")) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			private = append(private, line)
		}
	}
	return private
}

// citeProblems returns one line for each citation of doc that names nothing: a file
// that does not exist or that release/private.txt names, a test function that no
// _test.go file under cmd, internal, or test has, and a row id that its rows file does
// not have. It also returns the counts of the cited paths, tests, and rows.
func citeProblems(t *testing.T, doc string) (problems []string, paths, tests, rows int) {
	t.Helper()
	private := repoPrivateLines(t)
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

// userDocNames are the eight files of docs/user/ of plan D20. The README links each, so
// no user document is an orphan.
var userDocNames = []string{"FAULTS.md", "UNINSTALL.md", "LIMITS.md", "PRIVACY.md", "SUPPORT.md", "SECURITY.md", "REFERENCE.md", "GUIDE.md"}

var (
	// mdLink is a Markdown link or image, [text](target), with a title after the target
	// or none. Group 1 is the text, and group 2 is the target.
	mdLink = regexp.MustCompile(`!?\[([^\]\n]*)\]\(<?([^)\s>]*)>?(?:\s+"[^"\n]*")?\)`)
	// urlScheme starts a target that is an address, as https: or mailto:.
	urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	// atxHeading is a heading line: one to six marks #, a space, the text, and closing
	// marks or none. Group 1 is the text.
	atxHeading = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
)

// docLink is the target of one Markdown link of a document, with the number of its line.
type docLink struct {
	target string
	line   int
}

// proseLines yields each line of doc that is outside a fenced code block, with its line
// number. A link or a heading in a fence is text, so the readers below skip those lines.
func proseLines(doc string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		fence := false
		for n, line := range strings.Split(doc, "\n") {
			if fenceLine.MatchString(line) {
				fence = !fence
			} else if !fence && !yield(n+1, line) {
				return
			}
		}
	}
}

// docLinks returns each Markdown link of doc. A link in a fenced code block or in a code
// span is text, and no link.
func docLinks(doc string) []docLink {
	var links []docLink
	for n, line := range proseLines(doc) {
		for _, m := range mdLink.FindAllStringSubmatch(codeSpan.ReplaceAllString(line, "``"), -1) {
			links = append(links, docLink{m[2], n})
		}
	}
	return links
}

// anchorOf is the anchor of a heading by the rule of GitHub (from general knowledge): the
// text in lower case, with each character that is no letter, digit, space, - or _ taken
// out, and each space changed to -. A link in the heading counts by its text.
func anchorOf(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(mdLink.ReplaceAllString(heading, "$1")) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// headingAnchors returns the anchor of each heading of doc. A second heading with the
// same text gets -1, a third -2, and so on.
func headingAnchors(doc string) map[string]bool {
	anchors, seen := map[string]bool{}, map[string]int{}
	for _, line := range proseLines(doc) {
		m := atxHeading.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		a := anchorOf(m[1])
		if n := seen[a]; n > 0 {
			anchors[a+"-"+strconv.Itoa(n)] = true
		} else {
			anchors[a] = true
		}
		seen[a]++
	}
	return anchors
}

// linkFile returns the file and the anchor of a relative target of a link of the
// document from: the path from the folder of from, and from itself for a target that is
// only an anchor. GitHub reads a target that starts with / from the root of the
// repository (from general knowledge). The file is a slash path from the root, and it
// starts with ../ when the target leaves the repository.
func linkFile(from, target string) (file, anchor string, err error) {
	target, anchor, _ = strings.Cut(target, "#")
	if target == "" {
		return from, anchor, nil
	}
	p, err := url.PathUnescape(target)
	if err != nil {
		return "", "", err
	}
	if after, ok := strings.CutPrefix(p, "/"); ok {
		return pathpkg.Clean(after), anchor, nil
	}
	return pathpkg.Join(pathpkg.Dir(from), p), anchor, nil
}

// targetProblem returns why the file and the anchor of a link name nothing, or "": the
// file leaves the repository, is a private path of private (the public tree does not have
// it), is no file, or has no heading with the anchor.
func targetProblem(t *testing.T, fsys fs.FS, private []string, file, anchor string) string {
	t.Helper()
	if file == ".." || strings.HasPrefix(file, "../") {
		return "leaves the repository"
	}
	if listed(t, private, file) {
		return "names the private path " + file + " of release/private.txt, which the public tree does not have"
	}
	// ReadFile also fails on a folder.
	doc, err := fs.ReadFile(fsys, file)
	if err != nil {
		return "names " + file + ", which is no file of the repository"
	}
	if anchor != "" && !headingAnchors(string(doc))[anchor] {
		return "names the anchor #" + anchor + ", which is no heading of " + file
	}
	return ""
}

// linkProblems returns one line, with the file, the line, and the target, for each
// relative link of the document name of fsys that names nothing (targetProblem), and the
// count of its links. A target with a scheme is an address, and the test does not open
// it. name and each path are slash paths from the root of fsys.
func linkProblems(t *testing.T, fsys fs.FS, private []string, name string) (problems []string, links int) {
	t.Helper()
	body, err := fs.ReadFile(fsys, name)
	if err != nil {
		return []string{fmt.Sprintf("%s cannot be read: %v", name, err)}, 0
	}
	all := docLinks(string(body))
	for _, l := range all {
		if urlScheme.MatchString(l.target) {
			continue
		}
		where := fmt.Sprintf("%s:%d: the link %s", name, l.line, l.target)
		if file, anchor, err := linkFile(name, l.target); err != nil {
			problems = append(problems, where+" has a bad escape: "+err.Error())
		} else if p := targetProblem(t, fsys, private, file, anchor); p != "" {
			problems = append(problems, where+" "+p)
		}
	}
	return problems, len(all)
}

// README.md links the files of docs/user/, which five issues write, so a renamed file or
// heading breaks a link with no sign, and the stranger of gate step S1 follows these links
// (#515; spec 10.1, rule 7). The test opens no address with a scheme, so it starts no
// network connection, and a link to a private path fails, so it passes in the public tree,
// where gate step REL runs make test (plan AM37).
func TestUserDocLinks(t *testing.T) {
	fsys, private := os.DirFS(repoRoot), repoPrivateLines(t)
	docs, err := fs.Glob(fsys, "docs/user/*.md")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, name := range append([]string{"README.md"}, docs...) {
		problems, links := linkProblems(t, fsys, private, name)
		count += links
		for _, p := range problems {
			t.Error(p)
		}
	}
	t.Logf("%d documents with %d links", len(docs)+1, count)
	// A pattern that no longer matches the documents would pass each link unread.
	if len(docs) == 0 || count == 0 {
		t.Errorf("read %d files of docs/user/ and %d links; each count must be above 0", len(docs), count)
	}

	linked := map[string]bool{}
	for _, l := range docLinks(readRepoFile(t, "README.md")) {
		if file, _, err := linkFile("README.md", l.target); err == nil && !urlScheme.MatchString(l.target) {
			linked[file] = true
		}
	}
	for _, name := range userDocNames {
		if !linked["docs/user/"+name] {
			t.Errorf("README.md has no link to docs/user/%s (plan D20)", name)
		}
	}

	t.Run("linkProblems finds each broken link", func(t *testing.T) {
		fsys := fstest.MapFS{
			"docs/user/GOOD.md":       {Data: []byte("# Good\n\n## A part\n\n## A part\n")},
			"docs/M5_PROJECT_PLAN.md": {Data: []byte("# A plan\n")},
			"docs/user/SAMPLE.md": {Data: []byte("[good](GOOD.md#a-part-1)\n[absent](ABSENT.md)\n" +
				"[no anchor](GOOD.md#no-such-part)\n[out](../../../outside.md)\n[private](../M5_PROJECT_PLAN.md)\n")},
		}
		problems, _ := linkProblems(t, fsys, private, "docs/user/SAMPLE.md")
		for _, want := range []string{
			"docs/user/SAMPLE.md:2: the link ABSENT.md names docs/user/ABSENT.md, which is no file",
			"docs/user/SAMPLE.md:3: the link GOOD.md#no-such-part names the anchor #no-such-part, which is no heading",
			"docs/user/SAMPLE.md:4: the link ../../../outside.md leaves the repository",
			"docs/user/SAMPLE.md:5: the link ../M5_PROJECT_PLAN.md names the private path docs/M5_PROJECT_PLAN.md",
		} {
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.HasPrefix(p, want) }) {
				t.Errorf("no problem %q in %q", want, problems)
			}
		}
		if len(problems) != 4 {
			t.Errorf("%d problems, want 4, one for each bad link and none for the good one: %q", len(problems), problems)
		}
	})
}

// addressesFile has each fixed address of the shipped files, one in each line (plan
// AM38). Gate step PUB reads each line with make check-addresses, after the push and
// before the release is made, and the recipe of gate step S1 reads the file too.
const addressesFile = "release/addresses.txt"

// repoBase is the address of the public repository. The public main is the release tree
// (plan AM37), so an address of a file on main opens after gate step PUB.
const repoBase = "https://github.com/cleotev/browser_agent"

// repoAddress is an address of the public repository in the text of a file.
var repoAddress = regexp.MustCompile(regexp.QuoteMeta(repoBase) + `[A-Za-z0-9_./#-]*`)

// stringLiterals returns the value of each string literal of the Go source src.
func stringLiterals(src []byte) []string {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), src, nil, 0)
	var lits []string
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return lits
		}
		if tok != token.STRING {
			continue
		}
		if v, err := strconv.Unquote(lit); err == nil {
			lits = append(lits, v)
		}
	}
}

// shippedAddresses returns each fixed address of the shipped files of fsys, with the
// files that hold it, in three steps. (1) Each match of repoAddress, with one dot at its
// end cut, in the text of each .ts file of extension/src/, each .go file of
// internal/version/ that is no test file, each file of .github/ (the fault form holds the
// address of SECURITY.md; Q8 of #515), install.sh, README.md, and each file
// docs/user/*.md. (2) Less a match with /releases/ (it opens only after its release, and
// TestSupportListMatchesTheBuild and the asset compare of PUB cover it), a match that ends
// with .git, and the match that equals version.DocsBase, a folder and no page. (3) And
// version.DocsBase with each string literal of a .go file of cmd/ or internal/ that is no
// test file and names version.DocsBase, when the literal is the name of a file of
// docs/user/.
func shippedAddresses(t *testing.T, fsys fs.FS) map[string][]string {
	t.Helper()
	found := map[string][]string{}
	add := func(address, file string) {
		if !slices.Contains(found[address], file) {
			found[address] = append(found[address], file)
		}
	}
	isGo := func(p string) bool { return strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") }
	var texts []string
	for dir, want := range map[string]func(string) bool{
		"extension/src":    func(p string) bool { return strings.HasSuffix(p, ".ts") },
		"internal/version": isGo,
		".github":          func(string) bool { return true },
	} {
		err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && want(p) {
				texts = append(texts, p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	docs, err := fs.Glob(fsys, "docs/user/*.md")
	if err != nil {
		t.Fatal(err)
	}
	texts = append(append(texts, "install.sh", "README.md"), docs...)
	slices.Sort(texts)
	for _, name := range texts {
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range repoAddress.FindAllString(string(body), -1) {
			a = strings.TrimSuffix(a, ".")
			if !strings.Contains(a, "/releases/") && !strings.HasSuffix(a, ".git") && a != version.DocsBase {
				add(a, name)
			}
		}
	}

	entries, err := fs.ReadDir(fsys, "docs/user")
	if err != nil {
		t.Fatal(err)
	}
	userFiles := map[string]bool{}
	for _, e := range entries {
		userFiles[e.Name()] = !e.IsDir()
	}
	for _, dir := range []string{"cmd", "internal"} {
		err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !isGo(p) {
				return err
			}
			body, err := fs.ReadFile(fsys, p)
			if err != nil || !bytes.Contains(body, []byte("version.DocsBase")) {
				return err
			}
			for _, lit := range stringLiterals(body) {
				if userFiles[lit] {
					add(version.DocsBase+lit, p)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return found
}

// addressProblems returns one line for each address of found (shippedAddresses) that is
// no line of addressesFile, with the files that hold it; one for each line that no
// shipped file holds, that is empty, that is a comment, or that has a space at an end;
// and one for each line whose file or anchor names nothing (targetProblem). The file of a
// line with /blob/main/<path> is <path>, and the file of the repository address is
// README.md, for its #<anchor>. It opens no address.
func addressProblems(t *testing.T, fsys fs.FS, private []string, found map[string][]string) []string {
	t.Helper()
	body, err := fs.ReadFile(fsys, addressesFile)
	if err != nil {
		return []string{addressesFile + " cannot be read: " + err.Error()}
	}
	var problems []string
	lines := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
	for n, line := range lines {
		where := fmt.Sprintf("%s:%d: %s", addressesFile, n+1, line)
		if line == "" || strings.HasPrefix(line, "#") || strings.TrimSpace(line) != line {
			problems = append(problems, where+": each line is one address, with no space, and the file has no empty line and no comment line")
			continue
		}
		if _, ok := found[line]; !ok {
			problems = append(problems, where+": no shipped file holds this address")
		}
		page, anchor, _ := strings.Cut(line, "#")
		target := ""
		if page == repoBase {
			target = "/README.md"
		} else if p, ok := strings.CutPrefix(page, repoBase+"/blob/main/"); ok {
			target = "/" + p
		}
		if target == "" {
			if anchor != "" {
				problems = append(problems, where+": an anchor of a page that is no file of the repository")
			}
			continue
		}
		if file, _, err := linkFile("", target); err != nil {
			problems = append(problems, where+": a bad escape: "+err.Error())
		} else if p := targetProblem(t, fsys, private, file, anchor); p != "" {
			problems = append(problems, where+": the line "+p)
		}
	}
	for _, address := range slices.Sorted(maps.Keys(found)) {
		if !slices.Contains(lines, address) {
			problems = append(problems, fmt.Sprintf("%s, in %s, is no line of %s", address, strings.Join(found[address], ", "), addressesFile))
		}
	}
	return problems
}

// overlayFS is fsys with the files of over in the place of its own.
type overlayFS struct {
	fs.FS
	over fstest.MapFS
}

func (o overlayFS) Open(name string) (fs.File, error) {
	if _, ok := o.over[name]; ok {
		return o.over.Open(name)
	}
	return o.FS.Open(name)
}

// Five issues put an address of the public repository in a shipped file, and a new
// address with no line in release/addresses.txt gets no read at gate step PUB (#515; plan
// AM38; spec 10.1, rule 7). The test opens no network connection, and it passes in the
// public tree. make check-addresses opens each line, and it is no part of make test.
func TestFixedAddresses(t *testing.T) {
	fsys, private := os.DirFS(repoRoot), repoPrivateLines(t)
	found := shippedAddresses(t, fsys)
	for _, address := range slices.Sorted(maps.Keys(found)) {
		t.Logf("%s: %s", address, strings.Join(found[address], ", "))
	}
	if len(found) == 0 {
		t.Error("the scan found no address: its pattern no longer matches the shipped files")
	}
	for _, p := range addressProblems(t, fsys, private, found) {
		t.Error(p)
	}

	addresses := readRepoFile(t, addressesFile)
	guideURL := `FAULT_GUIDE_URL = "` + version.DocsBase
	// Each want is a part of one problem line.
	for _, c := range []struct {
		name, file, from, to string
		want                 []string
	}{
		{"a line taken out fails with the address and the file", addressesFile,
			version.QuickStart + "\n", "", []string{version.QuickStart + ", in ", "internal/version/version.go", "is no line"}},
		{"a line that no shipped file holds fails", addressesFile,
			addresses, addresses + repoBase + "/wiki\n", []string{repoBase + "/wiki: no shipped file holds this address"}},
		{"FAULT_GUIDE_URL with another file name fails", "extension/src/program_view.ts",
			guideURL + `FAULTS.md"`, guideURL + `FAULT.md"`, []string{"docs/user/FAULT.md, in extension/src/program_view.ts, is no line"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := readRepoFile(t, c.file)
			if !strings.Contains(body, c.from) {
				t.Fatalf("%s has no %q to change", c.file, c.from)
			}
			changed := overlayFS{fsys, fstest.MapFS{c.file: {Data: []byte(strings.Replace(body, c.from, c.to, 1))}}}
			// The scan reads no line of addressesFile, so only a change of a shipped file
			// needs a new scan.
			found := found
			if c.file != addressesFile {
				found = shippedAddresses(t, changed)
			}
			problems := addressProblems(t, changed, private, found)
			hasAll := func(p string) bool {
				for _, w := range c.want {
					if !strings.Contains(p, w) {
						return false
					}
				}
				return true
			}
			if !slices.ContainsFunc(problems, hasAll) {
				t.Errorf("the problems are %q, want one with each of %q", problems, c.want)
			}
		})
	}
}
