package daemon

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The reference of the user documents, from this package.
const referenceFile = "docs/user/REFERENCE.md"

// The forms that the test reads. referenceName is a heading of the parts "Tools" and
// "Error codes", and referenceCell is the first cell of a table row that is one code
// span. configCase is a case line of setKey as gofmt writes it, and quotedName is each
// key of it, so a later `case "a", "b":` gives both. configFlag reads only
// flags.String, flags.Int, and flags.Bool: a flag of another kind needs its name here.
var (
	referenceName = regexp.MustCompile("^### `([^`]+)`$")
	referenceCell = regexp.MustCompile("^\\| *`([^`]+)` *\\|")
	configCase    = regexp.MustCompile(`(?m)^\s*case (.+):$`)
	configFlag    = regexp.MustCompile(`\bflags\.(?:String|Int|Bool)\("([^"]+)"`)
	quotedName    = regexp.MustCompile(`"([^"]+)"`)
)

// repoText returns the text of a file of the repository, by its path from the root.
func repoText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// referenceLines returns the lines of the reference with no space at the end and with
// each fenced block left out, so a "## " line of a sample is no heading.
func referenceLines(t *testing.T) []string {
	t.Helper()
	var lines []string
	fenced := false
	for line := range strings.SplitSeq(repoText(t, referenceFile), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if !fenced {
			lines = append(lines, strings.TrimRight(line, " \t\r"))
		}
	}
	return lines
}

// headingLevel returns the count of the # of a heading line, and 0 for another line.
func headingLevel(line string) int {
	marks, rest, found := strings.Cut(line, " ")
	if !found || marks == "" || strings.Trim(marks, "#") != "" || rest == "" {
		return 0
	}
	return len(marks)
}

// partEnd returns the index in lines of the first heading of level or higher, or
// len(lines).
func partEnd(lines []string, level int) int {
	for i, line := range lines {
		if l := headingLevel(line); l > 0 && l <= level {
			return i
		}
	}
	return len(lines)
}

// referencePart returns the lines under heading, up to the next heading of the same
// or a higher level. The reference must have the heading exactly one time.
func referencePart(t *testing.T, lines []string, heading string) []string {
	t.Helper()
	at, count := -1, 0
	for i, line := range lines {
		if line == heading {
			at = i
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%s has the line %q %d times, want 1", referenceFile, heading, count)
	}
	rest := lines[at+1:]
	return rest[:partEnd(rest, headingLevel(heading))]
}

// referenceHeadings returns the text under each "### `name`" heading of part, by
// name. A "### " line of another form and a name that comes two times are errors.
// label names the part in an error.
func referenceHeadings(t *testing.T, part []string, label string) map[string]string {
	t.Helper()
	parts := map[string]string{}
	for i, line := range part {
		if !strings.HasPrefix(line, "### ") {
			continue
		}
		m := referenceName.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("%s, part %q: the heading %q is not of the form \"### `name`\"", referenceFile, label, line)
			continue
		}
		if _, seen := parts[m[1]]; seen {
			t.Errorf("%s, part %q: the heading %q comes two times", referenceFile, label, line)
			continue
		}
		rest := part[i+1:]
		parts[m[1]] = strings.Join(rest[:partEnd(rest, 3)], "\n")
	}
	return parts
}

// referenceCells returns the first cell of each table row of part whose first cell is
// one code span.
func referenceCells(part []string) []string {
	var cells []string
	for _, line := range part {
		if m := referenceCell.FindStringSubmatch(line); m != nil {
			cells = append(cells, m[1])
		}
	}
	return cells
}

// sameNames fails for each name that only one side has, and for a name that the
// document side has two times. An empty build side fails too: then the test no longer
// reads its source.
func sameNames(t *testing.T, kind, buildSide, docSide string, build, doc []string) {
	t.Helper()
	if len(build) == 0 {
		t.Errorf("no %s found in %s, so the test no longer reads it", kind, buildSide)
	}
	for _, name := range build {
		if !slices.Contains(doc, name) {
			t.Errorf("%s %q is in %s, and not in %s", kind, name, buildSide, docSide)
		}
	}
	for i, name := range doc {
		if slices.Contains(doc[:i], name) {
			t.Errorf("%s %q comes two times in %s", kind, name, docSide)
			continue
		}
		if !slices.Contains(build, name) {
			t.Errorf("%s %q is in %s, and not in %s", kind, name, docSide, buildSide)
		}
	}
}

// TestReferenceMatchesTheBuild holds docs/user/REFERENCE.md equal to the build, in
// both directions: the tools of toolTable, the error codes of the schema, the config
// keys of setKey, and the flags of lba mcp. The fields of a tool are checked in one
// direction only: each field of toolTable is in a code span of the part of its tool. An
// issue that adds one of these adds the name to the reference. The counts are logged
// and not fixed, so such an issue changes no number here.
func TestReferenceMatchesTheBuild(t *testing.T) {
	lines := referenceLines(t)
	part := func(heading string) string { return referenceFile + `, part "` + heading + `"` }

	// The tools, and each field of a tool in a code span under the heading of the tool.
	toolParts := referenceHeadings(t, referencePart(t, lines, "## Tools"), "Tools")
	var tools []string
	for _, def := range toolTable {
		tools = append(tools, def.name)
		text, ok := toolParts[def.name]
		if !ok {
			continue // sameNames reports the tool.
		}
		for _, f := range def.fields {
			if !strings.Contains(text, "`"+f.name+"`") {
				t.Errorf("tool %q: the field %q of toolTable is in no code span of its part of %s", def.name, f.name, referenceFile)
			}
		}
	}
	sameNames(t, "tool", "toolTable of internal/daemon/tools.go", part("Tools"), tools, slices.Sorted(maps.Keys(toolParts)))

	// The error codes. Tests of internal/proto and of the extension hold the schema list
	// equal to the two code lists.
	var defs map[string]json.RawMessage
	if err := json.Unmarshal([]byte(repoText(t, "schema/messages.schema.json")), &defs); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(defs["$defs"], &defs); err != nil {
		t.Fatalf("$defs of the schema: %v", err)
	}
	var codes struct{ Enum []string }
	if err := json.Unmarshal(defs["error_code"], &codes); err != nil {
		t.Fatalf("$defs.error_code of the schema: %v", err)
	}
	codeParts := referenceHeadings(t, referencePart(t, lines, "## Error codes"), "Error codes")
	sameNames(t, "error code", "$defs.error_code of schema/messages.schema.json", part("Error codes"),
		codes.Enum, slices.Sorted(maps.Keys(codeParts)))

	// The config keys: only the body of setKey, because Load has a switch over the flag
	// names. gofmt puts the closing brace of a function in column 0.
	src := repoText(t, "internal/config/config.go")
	var keys []string
	if start := strings.Index(src, "\nfunc setKey("); start >= 0 {
		body := src[start:]
		if end := strings.Index(body, "\n}\n"); end >= 0 {
			body = body[:end]
		}
		for _, m := range configCase.FindAllStringSubmatch(body, -1) {
			for _, q := range quotedName.FindAllStringSubmatch(m[1], -1) {
				keys = append(keys, q[1])
			}
		}
	}
	sameNames(t, "config key", "setKey of internal/config/config.go", part("Config file"),
		keys, referenceCells(referencePart(t, lines, "## Config file")))

	// The flags, with the -- that the reference writes.
	var flags []string
	for _, m := range configFlag.FindAllStringSubmatch(src, -1) {
		flags = append(flags, "--"+m[1])
	}
	sameNames(t, "flag", "the flags of internal/config/config.go", part("Flags of lba mcp"),
		flags, referenceCells(referencePart(t, lines, "### Flags of lba mcp")))

	t.Logf("%d tools, %d config keys, %d flags, %d error codes", len(tools), len(keys), len(flags), len(codes.Enum))
}
