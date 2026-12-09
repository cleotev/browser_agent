package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/doctor"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/version"
)

// These tests run from cmd/lba, so the repository root is two levels up.
var repoRoot = filepath.Join("..", "..")

const (
	skipTsc = "skip: extension/package.json not found, no tsc step"
	skipNpm = "skip: extension/package.json not found, no npm test"

	// bedVersion is the text of VERSION in a make bed. A bed is in no git tree, so its
	// commit is none.
	bedVersion = "9.8.7"

	goBuildCall = "go CGO_ENABLED=0 build -ldflags -X github.com/cleotev/browser_agent/internal/version.Release=" +
		bedVersion + " -X github.com/cleotev/browser_agent/internal/version.Commit=none -o lba ./cmd/lba"
	// setVersionCall is the stamp step of build, in a bed with the extension.
	setVersionCall = "node extension/scripts/set_version.mjs " + bedVersion

	goTestCall    = "go CGO_ENABLED=0 test -count=1 ./..."
	goTagTestCall = "go CGO_ENABLED=0 test -count=1 -tags lbatest ./internal/... ./test/gate/... ./test/acceptance/..."
	goVetCall     = "go CGO_ENABLED=0 vet ./..."
	goTagVetCall  = "go CGO_ENABLED=0 vet -tags lbatest ./..."
	npmCiCall     = "npm in extension: ci --include=dev"
	npmTestCall   = "npm in extension: test"
	tscCall       = "local tsc in extension: -p ."

	npmLabel = `npm in ${PWD##*/}:`

	packagePath = "extension/package.json"
	lockPath    = "extension/package-lock.json"
	stampPath   = "extension/node_modules/.stamp"
)

func needTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not found: %v", name, err)
	}
}

// needGitTree skips the test when the repository root is not in a git tree. In
// a worktree .git is a file, so it asks git instead of looking for a directory.
func needGitTree(t *testing.T) {
	t.Helper()
	needTool(t, "git")
	check := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	check.Dir = repoRoot
	if err := check.Run(); err != nil {
		t.Skipf("not in a git tree: %v", err)
	}
}

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// trackedFiles returns the tracked files of the repository, or those below the paths.
func trackedFiles(t *testing.T, paths ...string) []string {
	t.Helper()
	out := runInRoot(t, "git", append([]string{"ls-files", "-z", "--"}, paths...)...)
	if out == "" {
		return nil
	}
	return strings.Split(strings.TrimRight(out, "\x00"), "\x00")
}

// runInRoot runs a tool from the repository root with cgo off, as make does.
func runInRoot(t *testing.T, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func TestGoModPins(t *testing.T) {
	needTool(t, "go")
	var mod struct {
		Module    struct{ Path string }
		Go        string
		Toolchain string
		Require   []struct{ Path, Version string }
	}
	if err := json.Unmarshal([]byte(runInRoot(t, "go", "mod", "edit", "-json")), &mod); err != nil {
		t.Fatal(err)
	}
	if want := "github.com/cleotev/browser_agent"; mod.Module.Path != want {
		t.Errorf("module = %q, want %q", mod.Module.Path, want)
	}
	if want := "1.27"; mod.Go != want {
		t.Errorf("go = %q, want %q", mod.Go, want)
	}
	// make release builds with this toolchain by name (spec 17.6, D3).
	if want := "go1.27."; !strings.HasPrefix(mod.Toolchain, want) {
		t.Errorf("toolchain = %q, want a line that starts with %s", mod.Toolchain, want)
	}
	pinned := map[string]string{}
	for _, r := range mod.Require {
		pinned[r.Path] = r.Version
	}
	for path, want := range map[string]string{
		"github.com/modelcontextprotocol/go-sdk": "v1.8.0",
		"golang.org/x/sys":                       "v0.41.0",
	} {
		if pinned[path] != want {
			t.Errorf("go.mod pins %s at %q, want %s", path, pinned[path], want)
		}
	}
}

func TestSpikeOutOfBuild(t *testing.T) {
	needTool(t, "go")
	out := runInRoot(t, "go", "list", "./...")
	if !strings.Contains(out, "github.com/cleotev/browser_agent/cmd/lba") {
		t.Errorf("go list has no cmd/lba:\n%s", out)
	}
	if strings.Contains(out, "research") {
		t.Errorf("go list has a research package:\n%s", out)
	}
	// The public tree has no research/ (release/private.txt), so the spike is read only
	// where it exists.
	spike, err := os.ReadFile(filepath.Join(repoRoot, "research/go_middleware_spike.go"))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if first, _, _ := strings.Cut(string(spike), "\n"); first != "//go:build ignore" {
		t.Errorf("spike first line = %q, want the ignore tag", first)
	}
}

func TestBinaryLinksOnlySystemLibraries(t *testing.T) {
	needTool(t, "go")
	needTool(t, "otool")
	bin := filepath.Join(t.TempDir(), "lba")
	runInRoot(t, "go", "build", "-o", bin, "./cmd/lba")
	out := runInRoot(t, "otool", "-L", bin)

	// The first line names the binary. Each other line is one library.
	lines := strings.Split(strings.TrimSpace(out), "\n")[1:]
	if len(lines) == 0 {
		t.Fatalf("otool lists no libraries:\n%s", out)
	}
	for _, line := range lines {
		lib := strings.Fields(line)[0]
		if !strings.HasPrefix(lib, "/usr/lib/") && !strings.HasPrefix(lib, "/System/Library/") {
			t.Errorf("linked library %s is not a system library", lib)
		}
	}
}

// noticeEntries reads the "<prefix> <name> <version>" lines of a NOTICE text. It
// returns each entry as "<name> <version>", with one problem for each bad line
// and each repeat.
func noticeEntries(notice, prefix string) (map[string]bool, []string) {
	entries := map[string]bool{}
	var problems []string
	for line := range strings.Lines(notice) {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			problems = append(problems, fmt.Sprintf("bad NOTICE line %q, want %s <name> <version>", line, prefix))
			continue
		}
		entry := fields[1] + " " + fields[2]
		if entries[entry] {
			problems = append(problems, "NOTICE lists "+entry+" twice")
		}
		entries[entry] = true
	}
	return entries, problems
}

func TestNoticeEntries(t *testing.T) {
	for _, tc := range []struct {
		name, notice string
		wantEntries  []string
		wantProblems int
	}{
		{"good lines", "Package: a 1.0.0\nother text\nPackage: @b/c 2.0.0\n", []string{"@b/c 2.0.0", "a 1.0.0"}, 0},
		{"other prefix", "Module: a v1.0.0\n", nil, 0},
		{"too few fields", "Package: a\n", nil, 1},
		{"too many fields", "Package: a 1.0.0 extra\n", nil, 1},
		{"duplicate", "Package: a 1.0.0\nPackage: a 1.0.0\n", []string{"a 1.0.0"}, 1},
		{"prefix not at line start", "see Package: a 1.0.0\n", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, problems := noticeEntries(tc.notice, "Package:")
			if got := slices.Sorted(maps.Keys(entries)); !slices.Equal(got, tc.wantEntries) {
				t.Errorf("entries = %q, want %q", got, tc.wantEntries)
			}
			if len(problems) != tc.wantProblems {
				t.Errorf("problems = %q, want %d", problems, tc.wantProblems)
			}
		})
	}
}

func TestNoticeMatchesLinkedModules(t *testing.T) {
	needTool(t, "go")
	const format = `{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}`
	linked := map[string]bool{}
	for line := range strings.Lines(runInRoot(t, "go", "list", "-deps", "-f", format, "./cmd/lba")) {
		if m := strings.TrimSpace(line); m != "" {
			linked[m] = true
		}
	}
	if len(linked) == 0 {
		t.Fatal("go list found no linked modules")
	}

	notice := readRepoFile(t, "NOTICE")
	listed, problems := noticeEntries(notice, "Module:")
	for _, p := range problems {
		t.Error(p)
	}

	for m := range linked {
		if !listed[m] {
			t.Errorf("%s is linked but not in NOTICE", m)
		}
	}
	for m := range listed {
		if !linked[m] {
			t.Errorf("NOTICE lists %s, which is not linked", m)
		}
	}
	if !strings.Contains(notice, "Go standard library") {
		t.Error("NOTICE has no Go standard library entry")
	}
}

// lockedPackage is one entry of the packages map in package-lock.json.
type lockedPackage struct {
	Version  string
	Optional bool
}

// lockfileProblems compares the NOTICE entries with the lockfile packages, which
// are keyed by install path. Every non-optional package must have an entry, and
// every entry must name a package. npm installs only the optional binary of the
// platform, so an optional package may have an entry or not.
func lockfileProblems(listed map[string]bool, packages map[string]lockedPackage) []string {
	const prefix = "node_modules/"
	var problems []string
	locked := map[string]bool{}
	for path, p := range packages {
		if path == "" { // the root project itself
			continue
		}
		i := strings.LastIndex(path, prefix)
		if i < 0 { // a workspace or a linked folder
			problems = append(problems, "lockfile path "+path+" is not under node_modules")
			continue
		}
		entry := path[i+len(prefix):] + " " + p.Version
		locked[entry] = true
		if !listed[entry] && !p.Optional {
			problems = append(problems, entry+" is in the lockfile but not in NOTICE")
		}
	}
	for entry := range listed {
		if !locked[entry] {
			problems = append(problems, "NOTICE lists "+entry+", which is not in the lockfile")
		}
	}
	slices.Sort(problems)
	return problems
}

func TestLockfileProblems(t *testing.T) {
	packages := map[string]lockedPackage{
		"":                              {Version: "0.1.0"},
		"node_modules/a":                {Version: "1.0.0"},
		"node_modules/@b/c":             {Version: "2.0.0"},
		"node_modules/@b/opt":           {Version: "3.0.0", Optional: true},
		"node_modules/@b/other":         {Version: "3.0.0", Optional: true},
		"node_modules/a/node_modules/d": {Version: "4.0.0"},
	}
	all := []string{"a 1.0.0", "@b/c 2.0.0", "d 4.0.0"}
	for _, tc := range []struct {
		name   string
		listed []string
		want   []string
	}{
		{"every required package", all, nil},
		{"an optional package too", append(slices.Clone(all), "@b/opt 3.0.0"), nil},
		{"a package is missing", all[1:], []string{"a 1.0.0 is in the lockfile but not in NOTICE"}},
		{"a nested package is missing", all[:2], []string{"d 4.0.0 is in the lockfile but not in NOTICE"}},
		{"a line names no package", append(slices.Clone(all), "e 1.0.0"),
			[]string{"NOTICE lists e 1.0.0, which is not in the lockfile"}},
		{"a line has an old version", []string{"a 0.9.0", "@b/c 2.0.0", "d 4.0.0"}, []string{
			"NOTICE lists a 0.9.0, which is not in the lockfile",
			"a 1.0.0 is in the lockfile but not in NOTICE",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listed := map[string]bool{}
			for _, entry := range tc.listed {
				listed[entry] = true
			}
			if got := lockfileProblems(listed, packages); !slices.Equal(got, tc.want) {
				t.Errorf("problems:\n got %q\nwant %q", got, tc.want)
			}
		})
	}
	t.Run("a path outside node_modules", func(t *testing.T) {
		got := lockfileProblems(nil, map[string]lockedPackage{"libs/x": {Version: "1.0.0"}})
		want := []string{"lockfile path libs/x is not under node_modules"}
		if !slices.Equal(got, want) {
			t.Errorf("problems:\n got %q\nwant %q", got, want)
		}
	})
}

func TestNoticeMatchesLockfile(t *testing.T) {
	var lock struct {
		Packages map[string]lockedPackage
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, lockPath)), &lock); err != nil {
		t.Fatal(err)
	}
	if len(lock.Packages) == 0 {
		t.Fatal("the lockfile has no packages")
	}
	listed, problems := noticeEntries(readRepoFile(t, "NOTICE"), "Package:")
	for _, p := range problems {
		t.Error(p)
	}
	for _, p := range lockfileProblems(listed, lock.Packages) {
		t.Error(p)
	}
}

// noticeSeparator is the line between two parts of NOTICE.
var noticeSeparator = strings.Repeat("-", 70)

// noticeBlocks returns the entries of a NOTICE text, each as its lines. An entry starts at
// a line Module:, Package:, or Component:, and it ends before the next line of 70 -, or
// before the next entry line, so two entries with no separator between them are still two
// (#490).
func noticeBlocks(notice string) [][]string {
	var blocks [][]string
	var block []string
	for line := range strings.Lines(notice) {
		line = strings.TrimSuffix(line, "\n")
		entry := strings.HasPrefix(line, "Module: ") || strings.HasPrefix(line, "Package: ") ||
			strings.HasPrefix(line, "Component: ")
		if line == noticeSeparator || entry {
			if block != nil {
				blocks = append(blocks, block)
			}
			block = nil
		}
		if entry || block != nil {
			block = append(block, line)
		}
	}
	if block != nil {
		blocks = append(blocks, block)
	}
	return blocks
}

// noticeBlock returns the one entry of NOTICE whose first line is first, or a problem.
func noticeBlock(notice, first string) ([]string, string) {
	var found [][]string
	for _, b := range noticeBlocks(notice) {
		if b[0] == first {
			found = append(found, b)
		}
	}
	if len(found) != 1 {
		return nil, fmt.Sprintf("NOTICE has %d entries %q, want 1", len(found), first)
	}
	return found[0], ""
}

// foldSpace turns each run of white space into one space, as the tie of the public suffix
// list does (extension/test/site_key.test.ts).
func foldSpace(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

const goStdlibEntry = "Component: Go standard library and runtime, embedded in every lba program"

// goVersionProblem checks the line Version: of the NOTICE entry of the Go standard library,
// which each lba program holds, against the toolchain of go.mod, which make release builds
// with (spec 17.6, D3). It returns "" when they agree.
func goVersionProblem(notice, toolchain string) string {
	block, problem := noticeBlock(notice, goStdlibEntry)
	if problem != "" {
		return problem
	}
	var versions []string
	for _, line := range block {
		if v, ok := strings.CutPrefix(line, "Version: "); ok {
			versions = append(versions, v)
		}
	}
	if !slices.Equal(versions, []string{toolchain}) {
		return fmt.Sprintf("the NOTICE entry of the Go standard library has the Version: lines %q, want one line Version: %s, the toolchain of go.mod",
			versions, toolchain)
	}
	return ""
}

// Hole 1 of PNN-17 (#490): a change of the pinned toolchain fails this test until NOTICE
// names the new version.
func TestNoticeNamesGoVersion(t *testing.T) {
	needTool(t, "go")
	var mod struct{ Toolchain string }
	if err := json.Unmarshal([]byte(runInRoot(t, "go", "mod", "edit", "-json")), &mod); err != nil {
		t.Fatal(err)
	}
	if mod.Toolchain == "" {
		t.Fatal("go.mod has no toolchain line")
	}
	if p := goVersionProblem(readRepoFile(t, "NOTICE"), mod.Toolchain); p != "" {
		t.Error(p)
	}
	head := goStdlibEntry + "\nLicense: BSD-3-Clause\n"
	for name, notice := range map[string]string{
		"no entry":        "Component: other\nLicense: BSD-3-Clause\nVersion: " + mod.Toolchain + "\n",
		"no Version line": head,
		"another version": head + "Version: go1.0.0\n",
		"two lines":       head + "Version: " + mod.Toolchain + "\nVersion: " + mod.Toolchain + "\n",
	} {
		if goVersionProblem(notice, mod.Toolchain) == "" {
			t.Errorf("%s: goVersionProblem found no problem", name)
		}
	}
}

const (
	keyTablesFile  = "extension/src/keys.ts"
	keyTablesEntry = "Component: key tables of the extension, in " + keyTablesFile
)

// keyTablesProblems checks that NOTICE has one entry of the key tables, and that it names
// the two projects and the two files that the tables come from.
func keyTablesProblems(notice string) []string {
	block, problem := noticeBlock(notice, keyTablesEntry)
	if problem != "" {
		return []string{problem}
	}
	text := foldSpace(strings.Join(block, "\n"))
	var problems []string
	for _, want := range []string{"Puppeteer", "Playwright", "USKeyboardLayout.ts", "macEditingCommands.ts"} {
		if !strings.Contains(text, want) {
			problems = append(problems, "the NOTICE entry of the key tables does not name "+want)
		}
	}
	return problems
}

// Hole 2 of PNN-17 (#490): the key tables of the extension are code of Puppeteer and
// Playwright, so their NOTICE entry and the header of the file name each other. The model
// is the tie of the public suffix list (extension/test/site_key.test.ts).
func TestNoticeKeyTables(t *testing.T) {
	notice := readRepoFile(t, "NOTICE")
	for _, p := range keyTablesProblems(notice) {
		t.Error(p)
	}
	var lines []string
	for line := range strings.Lines(readRepoFile(t, keyTablesFile)) {
		if !strings.HasPrefix(line, "//") {
			break
		}
		lines = append(lines, strings.TrimPrefix(line, "//"))
	}
	header := foldSpace(strings.Join(lines, " "))
	for _, want := range []string{"USKeyboardLayout.ts", "macEditingCommands.ts", "See NOTICE"} {
		if !strings.Contains(header, want) {
			t.Errorf("the header of %s does not name %s", keyTablesFile, want)
		}
	}
	if len(keyTablesProblems(strings.Replace(notice, keyTablesEntry, "Component: other", 1))) == 0 {
		t.Error("keyTablesProblems found no problem in a NOTICE with no entry of the key tables")
	}
}

// licenseTexts gives, for the first license of a License: line, the texts of which an
// entry must hold one (white space folded). A license with no row fails, so a new license
// needs a row here. The Apache-2.0 terms are the file LICENSE of this repository, or the
// entry above (the last entry of NOTICE, the tsc program of typescript).
var licenseTexts = map[string][]string{
	"MIT":          {"Permission is hereby granted"},
	"BSD-3-Clause": {"Redistribution and use in source and binary forms"},
	"MPL-2.0":      {"Mozilla Public License"},
	"Apache-2.0":   {"file LICENSE of this repository", "entry above applies"},
}

// licenseTextProblems checks that the line after each entry line is License: <license>,
// and that the entry holds the text of the first license of that line.
func licenseTextProblems(notice string) []string {
	blocks := noticeBlocks(notice)
	if len(blocks) == 0 {
		return []string{"NOTICE has no entry"}
	}
	var problems []string
	for _, b := range blocks {
		var first string
		if len(b) > 1 {
			if rest, ok := strings.CutPrefix(b[1], "License: "); ok {
				if fields := strings.Fields(rest); len(fields) > 0 {
					first = strings.TrimRight(fields[0], ",;")
				}
			}
		}
		texts, ok := licenseTexts[first]
		body := foldSpace(strings.Join(b[2:], "\n"))
		switch {
		case first == "":
			problems = append(problems, b[0]+": the next line is not License: <license>")
		case !ok:
			problems = append(problems, fmt.Sprintf("%s: the license %s has no row in licenseTexts", b[0], first))
		case !slices.ContainsFunc(texts, func(s string) bool { return strings.Contains(body, s) }):
			problems = append(problems, fmt.Sprintf("%s: the entry holds none of the texts %q of %s", b[0], texts, first))
		}
	}
	return problems
}

// Hole 3 of PNN-17 (#490): each entry of NOTICE has its license line and its license text.
func TestNoticeEntriesHaveLicenseText(t *testing.T) {
	const mit = "Package: a 1.0.0\nLicense: MIT\nPermission is hereby granted\n"
	for _, tc := range []struct {
		name, notice string
		problems     int
	}{
		{"NOTICE", readRepoFile(t, "NOTICE"), 0},
		{"a good entry", mit, 0},
		{"folded text and a second license", "Package: a 1.0.0\nLicense: MIT, and ISC\nPermission is\n  hereby granted\n", 0},
		{"no entry", "Third-party software\n", 1},
		{"no License line", "Package: a 1.0.0\nPermission is hereby granted\n", 1},
		{"an empty License line", "Package: a 1.0.0\nLicense: \nPermission is hereby granted\n", 1},
		{"a license with no row", "Package: a 1.0.0\nLicense: ISC\nPermission to use\n", 1},
		{"no license text", "Package: a 1.0.0\nLicense: MIT\nCopyright\n", 1},
		{"the text past the separator", "Package: a 1.0.0\nLicense: MIT\n" + noticeSeparator + "\nPermission is hereby granted\n", 1},
		{"a second entry with no separator", mit + "Module: b v1.0.0\nCopyright\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			problems := licenseTextProblems(tc.notice)
			if len(problems) != tc.problems {
				t.Errorf("problems = %q, want %d", problems, tc.problems)
			}
		})
	}
}

// privateKeyMarker is split so that this file does not match its own check.
const privateKeyMarker = "PRIVATE " + "KEY-----"

// privateKeyMark says why a file looks like a private key, or returns "".
func privateKeyMark(name string, body []byte) string {
	if ext := strings.ToLower(filepath.Ext(name)); ext == ".pem" || ext == ".key" {
		return "a key file name"
	}
	if bytes.Contains(body, []byte(privateKeyMarker)) {
		return "a PEM private key marker"
	}
	return ""
}

func TestPrivateKeyMark(t *testing.T) {
	marked := []byte("text\n-----BEGIN RSA " + privateKeyMarker + "\nabc\n")
	for _, tc := range []struct {
		name, file string
		body       []byte
		want       string
	}{
		{"pem name", "dir/extension-key.pem", nil, "a key file name"},
		{"upper-case pem name", "X.PEM", nil, "a key file name"},
		{"key name", "server.key", nil, "a key file name"},
		{"marker in the body", "notes.txt", marked, "a PEM private key marker"},
		{"public key", "notes.txt", []byte("-----BEGIN PUBLIC KEY-----\n"), ""},
		{"key in the middle of a name", "x.key.txt", nil, ""},
		{"clean file", "main.go", []byte("package main\n"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := privateKeyMark(tc.file, tc.body); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNoPrivateKeyTracked(t *testing.T) {
	needGitTree(t)
	names := trackedFiles(t)
	if len(names) < 2 {
		t.Fatalf("git ls-files found %d files", len(names))
	}
	for _, name := range names {
		// A file deleted from the work tree still counts for its name.
		body, err := os.ReadFile(filepath.Join(repoRoot, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if mark := privateKeyMark(name, body); mark != "" {
			t.Errorf("%s has %s", name, mark)
		}
	}
}

func TestMakefileHasNoOsusergo(t *testing.T) {
	makefile := readRepoFile(t, "Makefile")
	if strings.Contains(makefile, "osusergo") {
		t.Error("Makefile mentions osusergo")
	}
	if !strings.Contains(makefile, "CGO_ENABLED := 0") {
		t.Error("Makefile does not set CGO_ENABLED := 0")
	}
}

// scriptValues returns the value of each line of a shell script that starts with
// name=, in the order of the lines.
func scriptValues(text, name string) []string {
	var values []string
	for line := range strings.Lines(text) {
		if v, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), name+"="); ok {
			values = append(values, v)
		}
	}
	return values
}

// install.sh holds copies of values of VERSION and of the Go code, and a shell script has
// no unit test layer here (spec 10.1, rule 7). So this test reads the script and compares
// each copy with its source, and the rows of test/acceptance/m5/rows/a10.json run it.
func TestInstallScript(t *testing.T) {
	// make test runs this package with no tag, and there paths.ChromePath is the
	// constant. A run by hand with -tags lbatest gives the fake Chrome of LBA_TEST_ROOT,
	// so the test clears it, and paths.ChromePath is the constant there too.
	t.Setenv("LBA_TEST_ROOT", "")
	script := readRepoFile(t, "install.sh")
	for _, tc := range []struct{ name, want string }{
		{"LBA_VERSION", fmt.Sprintf("%q", repoVersion(t))},
		{"MIN_MACOS", fmt.Sprint(doctor.MinMacOS)},              // plan AM27
		{"ARCHIVE", `"lba-${LBA_VERSION}-darwin-arm64.tar.gz"`}, // spec 17.6, S12
		{"CHROME", fmt.Sprintf("%q", paths.ChromePath())},
		{"GUIDE", fmt.Sprintf("%q", version.QuickStart)}, // plan AM38
		{"DEFAULT_BASE", `"https://github.com/cleotev/browser_agent/releases/download/v${LBA_VERSION}"`},
	} {
		if got := scriptValues(script, tc.name); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("install.sh has the lines %s=%q, want one line %s=%s", tc.name, got, tc.name, tc.want)
		}
	}
	if strings.Contains(script, "sudo") {
		t.Error("install.sh names sudo")
	}
	// curl | sh runs each line that it has read, so a download cut short must run no step.
	body := strings.TrimSpace(script)
	if last := body[strings.LastIndex(body, "\n")+1:]; last != `main "$@"` {
		t.Errorf("the last line of install.sh is %q, want main \"$@\"", last)
	}
	// The script changes no shell file (plan AM8). It prints one line for zsh, which names
	// ~/.zprofile (plan AM49).
	shellFile := regexp.MustCompile(`\.(zshrc|zprofile|zshenv|zlogin|bash_profile|bashrc|profile)\b`)
	var named []string
	for line := range strings.Lines(script) {
		if shellFile.MatchString(line) {
			named = append(named, strings.TrimSpace(line))
		}
	}
	const pathLine = `echo "  echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.zprofile"`
	if !slices.Equal(named, []string{pathLine}) {
		t.Errorf("the lines of install.sh that name a shell file are %q, want only %q", named, pathLine)
	}
	for _, sh := range []string{"sh", "dash"} {
		t.Run(sh+" -n", func(t *testing.T) {
			needTool(t, sh)
			runInRoot(t, sh, "-n", "install.sh")
		})
	}
}

func TestGitignoreRules(t *testing.T) {
	needGitTree(t)

	for path, want := range map[string]bool{
		"lba":                          true,
		"x.pem":                        true,
		"extension/node_modules/a":     true,
		stampPath:                      true,
		"extension/dist/a":             true,
		"extension/dist/worker.js":     true,
		"cmd/lba/main.go":              false,
		"extension/manifest.json":      false,
		lockPath:                       false,
		"extension/src/worker.ts":      false,
		"test/gate/bin/uidrive":        true,
		"test/gate/bin/scratch":        true,
		"test/gate/uidrive/main.swift": false,
		// The folder release/ holds the built files of make release beside its tracked
		// text files.
		"release/lba-0.5.0-darwin-arm64.tar.gz": true,
		"release/lba":                           true,
		"release/lba-extension-0.5.0.zip":       true,
		"release/private.txt":                   false,
	} {
		// --no-index applies the rules to tracked files too. Without it,
		// an unanchored "lba" rule would pass on cmd/lba/main.go.
		cmd := exec.Command("git", "check-ignore", "--no-index", "-q", path)
		cmd.Dir = repoRoot
		err := cmd.Run()
		var exit *exec.ExitError
		switch {
		case err == nil:
			if !want {
				t.Errorf("%s is ignored", path)
			}
		case errors.As(err, &exit) && exit.ExitCode() == 1:
			if want {
				t.Errorf("%s is not ignored", path)
			}
		default:
			t.Errorf("git check-ignore %s: %v", path, err)
		}
	}
}

// stubFail makes a stub exit with code when its arguments start with arg.
type stubFail struct {
	arg  string
	code int
}

// awakePath is the display hold of the live gate targets (issue 91), and awakeCall is
// the log line of its stub. test/gate/awake_test.go runs the real one.
const (
	awakePath = "test/gate/awake.sh"
	awakeCall = "awake"
)

// makeBed is a temp dir with a copy of the Makefile and stub tools. The stubs
// log each call, so a test can read what make ran and in what order.
type makeBed struct {
	dir string // holds the Makefile
	bin string // holds the stubs, first on PATH
	log string
}

// bedOptions selects the tree and the stub failures of a makeBed.
type bedOptions struct {
	extension   bool // write extension/package.json and package-lock.json
	noLockfile  bool // leave package-lock.json out
	nodeModules bool // install the local tsc and the stamp before make runs
	goFail      stubFail
	npmFail     stubFail // on arg ci, npm stops before it clears anything
	tscFail     stubFail
	tscAfter    string // the shell text that the local tsc runs after its log line
	swiftFail   stubFail
}

func newMakeBed(t *testing.T, opts bedOptions) *makeBed {
	t.Helper()
	needTool(t, "make")
	b := &makeBed{dir: t.TempDir(), bin: t.TempDir()}
	b.log = filepath.Join(b.bin, "calls.log")
	writeFile(t, filepath.Join(b.dir, "Makefile"), readRepoFile(t, "Makefile"), 0o644)
	writeFile(t, b.path("VERSION"), bedVersion+"\n", 0o644)

	writeStub(t, filepath.Join(b.bin, "go"), `go CGO_ENABLED=$CGO_ENABLED`, opts.goFail, "")
	// npm ci empties node_modules, as real npm does, so no stamp from before
	// survives it. It is what brings the local tsc in a real tree.
	writeStub(t, filepath.Join(b.bin, "npm"), npmLabel, opts.npmFail,
		"if [ \"$1\" = ci ]; then\n\trm -rf node_modules\n\tmkdir -p node_modules/.bin\n"+
			"\tcp \"$STUB_BIN/local-tsc\" node_modules/.bin/tsc\nfi\n")
	// A tsc from PATH is the wrong compiler, so it stays in the log as a bad call.
	writeStub(t, filepath.Join(b.bin, "tsc"), `tsc from PATH:`, stubFail{}, "")
	const localTsc = `local tsc in ${PWD##*/}:`
	writeStub(t, filepath.Join(b.bin, "local-tsc"), localTsc, opts.tscFail, opts.tscAfter)
	writeStub(t, filepath.Join(b.bin, "swiftc"), "swiftc", opts.swiftFail, "")
	// The stamp step of build. The stub writes no file.
	writeStub(t, filepath.Join(b.bin, "node"), "node", stubFail{}, "")
	// A test reaches this stub with GATE_BIN=<b.bin> on the make line.
	writeStub(t, filepath.Join(b.bin, "scratch"), "scratch", stubFail{}, "")
	// The display hold of a live gate target. The stub starts no caffeinate, and it leaves
	// out the pid of make, which differs in each run.
	writeFile(t, b.path(awakePath), "#!/bin/sh\necho "+awakeCall+" >> \"$STUB_LOG\"\n", 0o755)

	if opts.extension {
		// Explicit times, so that no test depends on how fast the clock moves.
		inputs := time.Now().Add(-time.Hour)
		writeFile(t, b.path(packagePath), "{}\n", 0o644)
		b.setTime(t, packagePath, inputs)
		if !opts.noLockfile {
			writeFile(t, b.path(lockPath), "{}\n", 0o644)
			b.setTime(t, lockPath, inputs)
		}
		if opts.nodeModules {
			writeStub(t, b.path("extension/node_modules/.bin/tsc"), localTsc, opts.tscFail, opts.tscAfter)
			writeFile(t, b.path(stampPath), "", 0o644)
			b.setTime(t, stampPath, inputs.Add(30*time.Minute))
		}
	}
	return b
}

// path turns a slash path from the repository root into a path in the bed.
func (b *makeBed) path(rel string) string {
	return filepath.Join(b.dir, filepath.FromSlash(rel))
}

// touch makes a bed file newer than the stamp that newMakeBed writes.
func (b *makeBed) touch(t *testing.T, rel string) {
	t.Helper()
	b.setTime(t, rel, time.Now().Add(-time.Minute))
}

// setTime sets the modification time of a bed file.
func (b *makeBed) setTime(t *testing.T, rel string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(b.path(rel), when, when); err != nil {
		t.Fatal(err)
	}
}

// hasStamp reports whether the install stamp exists.
func (b *makeBed) hasStamp(t *testing.T) bool {
	t.Helper()
	_, err := os.Stat(b.path(stampPath))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// writeFile writes body to path and makes the parent directory.
func writeFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// writeStub writes a shell script that logs label and its arguments, exits as
// fail says, and then runs after.
func writeStub(t *testing.T, path, label string, fail stubFail, after string) {
	t.Helper()
	script := "#!/bin/sh\necho \"" + label + " $*\" >> \"$STUB_LOG\"\n"
	if fail.code != 0 {
		script += fmt.Sprintf("case \"$*\" in %q*) exit %d;; esac\n", fail.arg, fail.code)
	}
	writeFile(t, path, script+after, 0o755)
}

// makeEnv is the environment with no make variable, so that an outer make test does
// not leak flags into a make that a test runs.
func makeEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "MAKEFLAGS" && name != "MFLAGS" && name != "MAKELEVEL" {
			env = append(env, kv)
		}
	}
	return env
}

// make runs the targets. The stubs come first on PATH, and the rest of PATH stays
// for make and sh. CGO_ENABLED=1 shows that the Makefile value wins, and the
// make variables are dropped so that an outer make test does not leak flags in. git
// does not look above the bed for a tree, so the commit of each bed is none.
func (b *makeBed) make(t *testing.T, targets ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("make", targets...)
	cmd.Dir = b.dir
	cmd.Env = append(makeEnv(),
		"PATH="+b.bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CGO_ENABLED=1",
		"STUB_BIN="+b.bin,
		"STUB_LOG="+b.log,
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(b.dir),
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// wantCalls checks the stub calls so far, in order.
func (b *makeBed) wantCalls(t *testing.T, want ...string) {
	t.Helper()
	var got []string
	body, err := os.ReadFile(b.log)
	switch {
	case err == nil:
		got = strings.Split(strings.TrimSpace(string(body)), "\n")
	case !errors.Is(err, os.ErrNotExist):
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls:\n got %q\nwant %q", got, want)
	}
}

// wantFails runs target with any make variables and returns the make output. The
// exit must be non-zero and come from a recipe ending with code, so a Makefile
// syntax error cannot pass as the expected failure.
func (b *makeBed) wantFails(t *testing.T, target string, code int, vars ...string) string {
	t.Helper()
	out, err := b.make(t, append([]string{target}, vars...)...)
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("make: got %v, want a non-zero exit\n%s", err, out)
	}
	if want := fmt.Sprintf("Error %d", code); !strings.Contains(out, want) {
		t.Errorf("make output has no %q:\n%s", want, out)
	}
	return out
}

// wantMakeFails runs target in a new bed and returns the make output. The make
// exit must be as wantFails says. The stubs must have seen calls.
func wantMakeFails(t *testing.T, opts bedOptions, target string, code int, calls ...string) string {
	t.Helper()
	b := newMakeBed(t, opts)
	out := b.wantFails(t, target, code)
	b.wantCalls(t, calls...)
	return out
}

func TestMakeSkipsWithoutExtension(t *testing.T) {
	for _, tc := range []struct {
		target, wantOut string
		wantCalls       []string
	}{
		{"build", skipTsc, []string{goBuildCall}},
		{"test", skipNpm, []string{goTestCall, goTagTestCall}},
		{"vet", "go vet ./...", []string{goVetCall, goTagVetCall}},
	} {
		t.Run(tc.target, func(t *testing.T) {
			b := newMakeBed(t, bedOptions{})
			out, err := b.make(t, tc.target)
			if err != nil {
				t.Fatalf("make %s: %v\n%s", tc.target, err, out)
			}
			if !strings.Contains(out, tc.wantOut) {
				t.Errorf("output has no %q:\n%s", tc.wantOut, out)
			}
			b.wantCalls(t, tc.wantCalls...)
		})
	}
}

// A bare make must stay a build: the stamp rule must not become the first target.
func TestMakeDefaultGoalIsBuild(t *testing.T) {
	for _, tc := range []struct {
		name      string
		extension bool
		want      []string
	}{
		{"no extension", false, []string{goBuildCall}},
		{"extension", true, []string{goBuildCall, setVersionCall, tscCall}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newMakeBed(t, bedOptions{extension: tc.extension, nodeModules: tc.extension})
			if out, err := b.make(t); err != nil {
				t.Fatalf("make: %v\n%s", err, out)
			}
			b.wantCalls(t, tc.want...)
		})
	}
}

func TestMakeRunsExtensionSteps(t *testing.T) {
	// changed makes a file newer than the stamp and leaves the other input older.
	changed := func(rel string) func(*testing.T, *makeBed) {
		return func(t *testing.T, b *makeBed) { b.touch(t, rel) }
	}
	noStamp := func(t *testing.T, b *makeBed) {
		if err := os.Remove(b.path(stampPath)); err != nil {
			t.Fatal(err)
		}
	}
	sameTime := func(t *testing.T, b *makeBed) {
		when := time.Now().Add(-time.Minute)
		for _, rel := range []string{packagePath, lockPath, stampPath} {
			b.setTime(t, rel, when)
		}
	}
	for _, tc := range []struct {
		name, target string
		nodeModules  bool
		prepare      func(*testing.T, *makeBed)
		want         []string
	}{
		{"build runs npm ci", "build", false, nil, []string{goBuildCall, setVersionCall, npmCiCall, tscCall}},
		{"build keeps node_modules", "build", true, nil, []string{goBuildCall, setVersionCall, tscCall}},
		{"test runs npm ci", "test", false, nil, []string{goTestCall, goTagTestCall, npmCiCall, npmTestCall}},
		{"test keeps node_modules", "test", true, nil, []string{goTestCall, goTagTestCall, npmTestCall}},
		{"build reinstalls after a lockfile change", "build", true, changed(lockPath),
			[]string{goBuildCall, setVersionCall, npmCiCall, tscCall}},
		{"test reinstalls after a lockfile change", "test", true, changed(lockPath),
			[]string{goTestCall, goTagTestCall, npmCiCall, npmTestCall}},
		{"build reinstalls after a package.json change", "build", true, changed(packagePath),
			[]string{goBuildCall, setVersionCall, npmCiCall, tscCall}},
		{"build repairs a cut-off install", "build", true, noStamp,
			[]string{goBuildCall, setVersionCall, npmCiCall, tscCall}},
		{"test repairs a cut-off install", "test", true, noStamp,
			[]string{goTestCall, goTagTestCall, npmCiCall, npmTestCall}},
		{"build keeps a stamp as old as the lockfile", "build", true, sameTime,
			[]string{goBuildCall, setVersionCall, tscCall}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newMakeBed(t, bedOptions{extension: true, nodeModules: tc.nodeModules})
			if tc.prepare != nil {
				tc.prepare(t, b)
			}
			out, err := b.make(t, tc.target)
			if err != nil {
				t.Fatalf("make %s: %v\n%s", tc.target, err, out)
			}
			b.wantCalls(t, tc.want...)
			if strings.Contains(out, "skip:") {
				t.Errorf("output has a skip line:\n%s", out)
			}
			if !b.hasStamp(t) {
				t.Error("no stamp after a good run")
			}
		})
	}
}

func TestMakeInstallsOnce(t *testing.T) {
	b := newMakeBed(t, bedOptions{extension: true})
	for range 2 {
		if out, err := b.make(t, "build"); err != nil {
			t.Fatalf("make build: %v\n%s", err, out)
		}
	}
	b.wantCalls(t, goBuildCall, setVersionCall, npmCiCall, tscCall, goBuildCall, setVersionCall, tscCall)
}

// Under -j, two targets must share one install, in the order they were named.
func TestMakeParallelTargetsInstallOnce(t *testing.T) {
	b := newMakeBed(t, bedOptions{extension: true})
	if out, err := b.make(t, "-j2", "build", "test"); err != nil {
		t.Fatalf("make: %v\n%s", err, out)
	}
	b.wantCalls(t, goBuildCall, setVersionCall, npmCiCall, tscCall, goTestCall, goTagTestCall, npmTestCall)
}

func TestMakeFailedInstallLeavesNoStamp(t *testing.T) {
	for _, tc := range []struct {
		target  string
		goCalls []string
	}{
		{"build", []string{goBuildCall, setVersionCall}},
		{"test", []string{goTestCall, goTagTestCall}},
	} {
		t.Run(tc.target, func(t *testing.T) {
			b := newMakeBed(t, bedOptions{extension: true})
			// The stub stops after it empties node_modules, like a cut-off install.
			writeStub(t, filepath.Join(b.bin, "npm"), npmLabel, stubFail{},
				"if [ \"$1\" = ci ]; then\n\trm -rf node_modules\n\texit 3\nfi\n")
			for range 2 {
				b.wantFails(t, tc.target, 3)
				if b.hasStamp(t) {
					t.Fatal("a failed install left a stamp")
				}
			}
			b.wantCalls(t, slices.Concat(tc.goCalls, []string{npmCiCall}, tc.goCalls, []string{npmCiCall})...)
		})
	}
}

// A lockfile out of sync stops npm ci before it clears anything, so the old stamp
// stays. The lockfile is still newer, so the next run must try again.
func TestMakeRetriesAfterFailedUpdate(t *testing.T) {
	opts := bedOptions{extension: true, nodeModules: true, npmFail: stubFail{"ci", 3}}
	b := newMakeBed(t, opts)
	b.touch(t, lockPath)
	for range 2 {
		b.wantFails(t, "build", 3)
		if !b.hasStamp(t) {
			t.Fatal("the failed update removed the old stamp")
		}
	}
	b.wantCalls(t, goBuildCall, setVersionCall, npmCiCall, goBuildCall, setVersionCall, npmCiCall)
}

func TestMakeFailsWithoutLockfile(t *testing.T) {
	for _, tc := range []struct {
		target      string
		goCalls     []string
		nodeModules bool
	}{
		{"build", []string{goBuildCall, setVersionCall}, false},
		{"build", []string{goBuildCall, setVersionCall}, true}, // a stamp must not hide the loss
		{"test", []string{goTestCall, goTagTestCall}, false},
		{"test", []string{goTestCall, goTagTestCall}, true},
	} {
		t.Run(fmt.Sprintf("%s stamp=%t", tc.target, tc.nodeModules), func(t *testing.T) {
			opts := bedOptions{extension: true, noLockfile: true, nodeModules: tc.nodeModules}
			out := wantMakeFails(t, opts, tc.target, 2, tc.goCalls...)
			if !strings.Contains(out, "package-lock.json") {
				t.Errorf("output does not name the lockfile:\n%s", out)
			}
		})
	}
}

func TestMakeTestFailsOnNpmFailure(t *testing.T) {
	t.Run("npm test fails", func(t *testing.T) {
		opts := bedOptions{extension: true, nodeModules: true, npmFail: stubFail{"test", 3}}
		wantMakeFails(t, opts, "test", 3, goTestCall, goTagTestCall, npmTestCall)
	})
	t.Run("npm ci fails", func(t *testing.T) {
		opts := bedOptions{extension: true, npmFail: stubFail{"ci", 3}}
		wantMakeFails(t, opts, "test", 3, goTestCall, goTagTestCall, npmCiCall)
	})
}

func TestMakeTestFailsOnGoFailure(t *testing.T) {
	t.Run("no extension", func(t *testing.T) {
		out := wantMakeFails(t, bedOptions{goFail: stubFail{"test", 1}}, "test", 1, goTestCall)
		if strings.Contains(out, skipNpm) {
			t.Errorf("make went on after go failed:\n%s", out)
		}
	})
	t.Run("with extension", func(t *testing.T) {
		opts := bedOptions{extension: true, nodeModules: true, goFail: stubFail{"test", 1}}
		wantMakeFails(t, opts, "test", 1, goTestCall)
	})
	t.Run("tagged run fails", func(t *testing.T) {
		out := wantMakeFails(t, bedOptions{goFail: stubFail{"test -count=1 -tags", 6}}, "test", 6, goTestCall, goTagTestCall)
		if strings.Contains(out, skipNpm) {
			t.Errorf("make went on after the tagged run failed:\n%s", out)
		}
		opts := bedOptions{extension: true, nodeModules: true, goFail: stubFail{"test -count=1 -tags", 6}}
		wantMakeFails(t, opts, "test", 6, goTestCall, goTagTestCall)
	})
}

func TestMakeBuildFailsOnTscFailure(t *testing.T) {
	t.Run("tsc fails", func(t *testing.T) {
		opts := bedOptions{extension: true, nodeModules: true, tscFail: stubFail{"-p", 5}}
		wantMakeFails(t, opts, "build", 5, goBuildCall, setVersionCall, tscCall)
	})
	t.Run("npm ci fails", func(t *testing.T) {
		opts := bedOptions{extension: true, npmFail: stubFail{"ci", 4}}
		wantMakeFails(t, opts, "build", 4, goBuildCall, setVersionCall, npmCiCall)
	})
}

// gateToolCalls is what make gate-tools runs for a tools folder.
func gateToolCalls(bin string) []string {
	return []string{
		"swiftc -O -o " + bin + "/uidrive test/gate/uidrive/main.swift",
		"go CGO_ENABLED=0 build -tags lbatest -o " + bin + "/scratch ./test/gate/scratch/cmd/scratch",
		"go CGO_ENABLED=0 build -tags lbatest -o " + bin + "/gaterun ./test/gate/gaterun",
		"go CGO_ENABLED=0 build -tags lbatest -o " + bin + "/auditcount ./test/gate/auditcount/cmd/auditcount",
		"go CGO_ENABLED=0 build -tags lbatest -o " + bin + "/clientrun ./test/gate/clientrun",
	}
}

func TestMakeGateTools(t *testing.T) {
	t.Run("GATE_BIN on the make line", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		bin := filepath.Join(b.dir, "tools")
		if out, err := b.make(t, "gate-tools", "GATE_BIN="+bin); err != nil {
			t.Fatalf("make: %v\n%s", err, out)
		}
		b.wantCalls(t, gateToolCalls(bin)...)
		if info, err := os.Stat(bin); err != nil || !info.IsDir() {
			t.Errorf("no tools folder: %v", err)
		}
	})
	t.Run("default folder", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		if out, err := b.make(t, "gate-tools"); err != nil {
			t.Fatalf("make: %v\n%s", err, out)
		}
		// make reports its folder with the links resolved, and on macOS the temp
		// dir is under a link.
		dir, err := filepath.EvalSymlinks(b.dir)
		if err != nil {
			t.Fatal(err)
		}
		b.wantCalls(t, gateToolCalls(dir+"/test/gate/bin")...)
	})
}

// preflightCalls are the calls of make gate-preflight: the hold, the tools, the preflight.
func preflightCalls(bin string) []string {
	return slices.Concat([]string{awakeCall}, gateToolCalls(bin), []string{"scratch preflight"})
}

func TestMakeGatePreflightRunsTools(t *testing.T) {
	t.Run("tools then preflight", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		if out, err := b.make(t, "gate-preflight", "GATE_BIN="+b.bin); err != nil {
			t.Fatalf("make: %v\n%s", err, out)
		}
		b.wantCalls(t, preflightCalls(b.bin)...)
	})
	t.Run("a failed go build stops the run", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{goFail: stubFail{"build -tags", 8}})
		b.wantFails(t, "gate-preflight", 8, "GATE_BIN="+b.bin)
		b.wantCalls(t, preflightCalls(b.bin)[:3]...)
	})
	t.Run("a failed check fails make", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		writeStub(t, filepath.Join(b.bin, "scratch"), "scratch", stubFail{"preflight", 1}, "")
		b.wantFails(t, "gate-preflight", 1, "GATE_BIN="+b.bin)
		b.wantCalls(t, preflightCalls(b.bin)...)
	})
	// The hold ends with make, so a dry run holds too, and no target can skip it by mistake.
	t.Run("a dry run holds too", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		if out, err := b.make(t, "gate-preflight", "GATE_BIN="+b.bin, "GATE_DRY_RUN=1"); err != nil {
			t.Fatalf("make: %v\n%s", err, out)
		}
		b.wantCalls(t, preflightCalls(b.bin)...)
	})
	t.Run("a failed hold stops before the tools", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		writeFile(t, b.path(awakePath), "#!/bin/sh\nexit 6\n", 0o755)
		b.wantFails(t, "gate-preflight", 6, "GATE_BIN="+b.bin)
		b.wantCalls(t)
	})
}

// The bed holds only the Makefile and the stubs, and make runs in it. So the relative
// path of the recipe finds the stub script, and swiftc is a stub: nothing here builds
// a real tool or starts a browser.
func TestMakeAcceptanceChrome(t *testing.T) {
	const script = "test/acceptance/m1_chrome.sh"
	label := "m1_chrome M1_BIN=$M1_BIN"
	calls := func(bin string) []string {
		return slices.Concat([]string{awakeCall, goBuildCall}, gateToolCalls(bin), []string{tagLbaCall(bin), gateProbeServerCall(bin), gateVerdictCall(bin)})
	}
	t.Run("the tagged lba comes before the script", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		writeStub(t, b.path(script), label, stubFail{}, "")
		if out, err := b.make(t, "acceptance-chrome", "GATE_BIN="+b.bin); err != nil {
			t.Fatalf("make: %v\n%s", err, out)
		}
		b.wantCalls(t, append(calls(b.bin), "m1_chrome M1_BIN="+b.bin)...)
	})
	t.Run("a failed script fails make", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		writeStub(t, b.path(script), label, stubFail{"", 3}, "")
		b.wantFails(t, "acceptance-chrome", 3, "GATE_BIN="+b.bin)
		b.wantCalls(t, append(calls(b.bin), "m1_chrome M1_BIN="+b.bin)...)
	})
	t.Run("a failed lba build stops before the script", func(t *testing.T) {
		b := newMakeBed(t, bedOptions{})
		writeStub(t, b.path(script), label, stubFail{}, "")
		writeStub(t, filepath.Join(b.bin, "go"), `go CGO_ENABLED=$CGO_ENABLED`, stubFail{"build -tags lbatest -o " + b.bin + "/lba", 9}, "")
		b.wantFails(t, "acceptance-chrome", 9, "GATE_BIN="+b.bin)
		want := calls(b.bin)
		b.wantCalls(t, want[:slices.Index(want, tagLbaCall(b.bin))+1]...)
	})
}

// tagLbaCall is the build of the lba that a gate runs.
func tagLbaCall(bin string) string {
	return "go CGO_ENABLED=0 build -tags lbatest -o " + bin + "/lba ./cmd/lba"
}

// gateProbeServerCall builds the two other programs of a gate run.
func gateProbeServerCall(bin string) string {
	return "go CGO_ENABLED=0 build -o " + bin + "/ ./test/probe ./test/server"
}

// gateVerdictCall builds the verdict tools of the chain scripts.
func gateVerdictCall(bin string) string {
	return "go CGO_ENABLED=0 build -o " + bin + "/ ./test/acceptance/m2/cmd/..."
}

// investigateToolCall builds the investigate program.
func investigateToolCall(bin string) string {
	return "go CGO_ENABLED=0 build -o " + bin + "/investigate ./test/investigate"
}

// Like the test above, this runs no real tool: the bed has stubs only, so the target
// starts no browser. An outer GATE_DRY_RUN=1 must not turn the real case into a dry one.
func TestMakeInvestigate(t *testing.T) {
	const (
		script   = "test/investigate/run.sh"
		scriptIs = "run.sh M1_BIN=$M1_BIN"
	)
	t.Setenv("GATE_DRY_RUN", "")
	tools := func(bin string) []string {
		return slices.Concat(preflightCalls(bin), []string{
			goBuildCall,
			tagLbaCall(bin),
			gateProbeServerCall(bin),
			gateVerdictCall(bin),
			investigateToolCall(bin),
		})
	}
	// bed adds the script stub to a new bed.
	bed := func(t *testing.T, fail stubFail) *makeBed {
		b := newMakeBed(t, bedOptions{})
		writeStub(t, b.path(script), scriptIs, fail, "")
		return b
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"preflight, tools, script", nil},
		{"the order holds under -j", []string{"-j2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := bed(t, stubFail{})
			args := append([]string{"investigate", "GATE_BIN=" + b.bin}, tc.args...)
			if out, err := b.make(t, args...); err != nil {
				t.Fatalf("make: %v\n%s", err, out)
			}
			b.wantCalls(t, append(tools(b.bin), "run.sh M1_BIN="+b.bin)...)
		})
	}
	t.Run("a failed preflight stops before the script", func(t *testing.T) {
		b := bed(t, stubFail{})
		writeStub(t, filepath.Join(b.bin, "scratch"), "scratch", stubFail{"preflight", 4}, "")
		b.wantFails(t, "investigate", 4, "GATE_BIN="+b.bin)
		b.wantCalls(t, preflightCalls(b.bin)...)
	})
	t.Run("a failed tool build stops before the script", func(t *testing.T) {
		b := bed(t, stubFail{})
		writeStub(t, filepath.Join(b.bin, "go"), `go CGO_ENABLED=$CGO_ENABLED`,
			stubFail{"build -o " + b.bin + "/investigate", 9}, "")
		b.wantFails(t, "investigate", 9, "GATE_BIN="+b.bin)
		b.wantCalls(t, tools(b.bin)...)
	})
	t.Run("a failed script fails make", func(t *testing.T) {
		b := bed(t, stubFail{"", 3})
		b.wantFails(t, "investigate", 3, "GATE_BIN="+b.bin)
		b.wantCalls(t, append(tools(b.bin), "run.sh M1_BIN="+b.bin)...)
	})
	// Each case must give scratch and the script the same answer, or a dry preflight
	// comes before a real run.
	for _, tc := range []struct {
		name, env, line  string
		wantDry, wantArg string
	}{
		{"dry in the environment", "1", "", "1", "--dry-run"},
		{"dry on the make line", "", "GATE_DRY_RUN=1", "1", "--dry-run"},
		{"another value is a real run", "true", "", "true", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GATE_DRY_RUN", tc.env)
			b := bed(t, stubFail{})
			writeStub(t, filepath.Join(b.bin, "scratch"), "scratch dry=$GATE_DRY_RUN", stubFail{}, "")
			args := []string{"investigate", "GATE_BIN=" + b.bin}
			if tc.line != "" {
				args = append(args, tc.line)
			}
			if out, err := b.make(t, args...); err != nil {
				t.Fatalf("make: %v\n%s", err, out)
			}
			want := tools(b.bin)
			want[slices.Index(want, "scratch preflight")] = "scratch dry=" + tc.wantDry + " preflight"
			b.wantCalls(t, append(want, strings.TrimSpace("run.sh M1_BIN="+b.bin+" "+tc.wantArg))...)
		})
	}
}

// The M2.1 kit (#123), as the test above with no investigate tool: stubs only, so the
// target starts no browser, and an outer GATE_DRY_RUN=1 must not make the real case dry.
func TestMakeInvestigateM2(t *testing.T) {
	const (
		script   = "test/investigate/m2/run.sh"
		scriptIs = "m2 run.sh M1_BIN=$M1_BIN"
	)
	t.Setenv("GATE_DRY_RUN", "")
	tools := func(bin string) []string {
		return slices.Concat(preflightCalls(bin), []string{goBuildCall, tagLbaCall(bin), gateProbeServerCall(bin), gateVerdictCall(bin)})
	}
	bed := func(t *testing.T, fail stubFail) *makeBed {
		b := newMakeBed(t, bedOptions{})
		writeStub(t, b.path(script), scriptIs, fail, "")
		return b
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"preflight, tools, script", nil},
		{"the order holds under -j", []string{"-j2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := bed(t, stubFail{})
			args := append([]string{"investigate-m2", "GATE_BIN=" + b.bin}, tc.args...)
			if out, err := b.make(t, args...); err != nil {
				t.Fatalf("make: %v\n%s", err, out)
			}
			b.wantCalls(t, append(tools(b.bin), "m2 run.sh M1_BIN="+b.bin)...)
		})
	}
	t.Run("a failed preflight stops before the script", func(t *testing.T) {
		b := bed(t, stubFail{})
		writeStub(t, filepath.Join(b.bin, "scratch"), "scratch", stubFail{"preflight", 4}, "")
		b.wantFails(t, "investigate-m2", 4, "GATE_BIN="+b.bin)
		b.wantCalls(t, preflightCalls(b.bin)...)
	})
	t.Run("a failed script fails make", func(t *testing.T) {
		b := bed(t, stubFail{"", 3})
		b.wantFails(t, "investigate-m2", 3, "GATE_BIN="+b.bin)
		b.wantCalls(t, append(tools(b.bin), "m2 run.sh M1_BIN="+b.bin)...)
	})
	for _, tc := range []struct {
		name, env, line  string
		wantDry, wantArg string
	}{
		{"dry in the environment", "1", "", "1", "--dry-run"},
		{"dry on the make line", "", "GATE_DRY_RUN=1", "1", "--dry-run"},
		{"another value is a real run", "true", "", "true", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GATE_DRY_RUN", tc.env)
			b := bed(t, stubFail{})
			writeStub(t, filepath.Join(b.bin, "scratch"), "scratch dry=$GATE_DRY_RUN", stubFail{}, "")
			args := []string{"investigate-m2", "GATE_BIN=" + b.bin}
			if tc.line != "" {
				args = append(args, tc.line)
			}
			if out, err := b.make(t, args...); err != nil {
				t.Fatalf("make: %v\n%s", err, out)
			}
			want := tools(b.bin)
			want[slices.Index(want, "scratch preflight")] = "scratch dry=" + tc.wantDry + " preflight"
			b.wantCalls(t, append(want, strings.TrimSpace("m2 run.sh M1_BIN="+b.bin+" "+tc.wantArg))...)
		})
	}
}

// The M2.1 gates of #146, as the tests above: stubs only, so the targets start no browser.
// G1 runs the preflight, the tools of the chains, and investigate for row UC32. G2 runs
// after G1, so it holds the display and builds the tools with no preflight. A dry make
// line gives the script --dry-run, and another value of GATE_DRY_RUN is a real run.
// TestMakeInvestigateM2 has the -j2 order and the dry value in the environment, which the
// same recipe text gives here.
func TestMakeAcceptanceM2(t *testing.T) {
	t.Setenv("GATE_DRY_RUN", "")
	for _, target := range []struct {
		name, script, label string
		tools               func(bin string) []string
		preflight           bool
	}{
		{"acceptance-m2", "test/acceptance/m2_chrome.sh", "m2_chrome M1_BIN=$M1_BIN", func(bin string) []string {
			return slices.Concat(preflightCalls(bin), []string{goBuildCall, tagLbaCall(bin), gateProbeServerCall(bin), gateVerdictCall(bin), investigateToolCall(bin)})
		}, true},
		{"acceptance-m2-lifecycle", "test/acceptance/m2_lifecycle.sh", "m2_lifecycle M1_BIN=$M1_BIN", func(bin string) []string {
			return slices.Concat([]string{awakeCall, goBuildCall}, gateToolCalls(bin), []string{tagLbaCall(bin), gateProbeServerCall(bin), gateVerdictCall(bin)})
		}, false},
	} {
		run := strings.Fields(target.label)[0] + " M1_BIN="
		bed := func(t *testing.T, fail stubFail) *makeBed {
			b := newMakeBed(t, bedOptions{})
			writeStub(t, b.path(target.script), target.label, fail, "")
			return b
		}
		t.Run(target.name, func(t *testing.T) {
			b := bed(t, stubFail{})
			if out, err := b.make(t, target.name, "GATE_BIN="+b.bin); err != nil {
				t.Fatalf("make: %v\n%s", err, out)
			}
			b.wantCalls(t, append(target.tools(b.bin), run+b.bin)...)
			b = bed(t, stubFail{"", 3})
			b.wantFails(t, target.name, 3, "GATE_BIN="+b.bin)
			b.wantCalls(t, append(target.tools(b.bin), run+b.bin)...)
			if target.preflight {
				b := bed(t, stubFail{})
				writeStub(t, filepath.Join(b.bin, "scratch"), "scratch", stubFail{"preflight", 4}, "")
				b.wantFails(t, target.name, 4, "GATE_BIN="+b.bin)
				b.wantCalls(t, preflightCalls(b.bin)...)
			}
			for _, tc := range []struct{ env, line, wantDry, wantArg string }{
				{"", "GATE_DRY_RUN=1", "1", "--dry-run"},
				{"true", "", "true", ""},
			} {
				t.Setenv("GATE_DRY_RUN", tc.env)
				b := bed(t, stubFail{})
				writeStub(t, filepath.Join(b.bin, "scratch"), "scratch dry=$GATE_DRY_RUN", stubFail{}, "")
				args := []string{target.name, "GATE_BIN=" + b.bin}
				if tc.line != "" {
					args = append(args, tc.line)
				}
				if out, err := b.make(t, args...); err != nil {
					t.Fatalf("make %v: %v\n%s", args, err, out)
				}
				want := target.tools(b.bin)
				if target.preflight {
					want[slices.Index(want, "scratch preflight")] = "scratch dry=" + tc.wantDry + " preflight"
				}
				b.wantCalls(t, append(want, strings.TrimSpace(run+b.bin+" "+tc.wantArg))...)
			}
		})
	}
}

// The calls are exact, so this also shows that no swiftc, no scratch, and no npm run:
// the target works where the gate tools cannot.
func TestMakeToolsize(t *testing.T) {
	calls := func(bin string) []string {
		return []string{
			investigateToolCall(bin),
			tagLbaCall(bin),
			"go CGO_ENABLED=0 build -o " + bin + "/probe ./test/probe",
			"investigate toolsize --lba " + bin + "/lba --probe " + bin + "/probe",
		}
	}
	bed := func(t *testing.T, opts bedOptions, fail stubFail) *makeBed {
		b := newMakeBed(t, opts)
		writeStub(t, filepath.Join(b.bin, "investigate"), "investigate", fail, "")
		return b
	}
	t.Run("the tagged lba comes before the report", func(t *testing.T) {
		b := bed(t, bedOptions{extension: true}, stubFail{})
		if out, err := b.make(t, "toolsize", "GATE_BIN="+b.bin); err != nil {
			t.Fatalf("make: %v\n%s", err, out)
		}
		b.wantCalls(t, calls(b.bin)...)
	})
	t.Run("a failed report fails make", func(t *testing.T) {
		b := bed(t, bedOptions{}, stubFail{"toolsize", 5})
		b.wantFails(t, "toolsize", 5, "GATE_BIN="+b.bin)
		b.wantCalls(t, calls(b.bin)...)
	})
	t.Run("a failed lba build stops before the report", func(t *testing.T) {
		b := bed(t, bedOptions{goFail: stubFail{"build -tags", 9}}, stubFail{})
		b.wantFails(t, "toolsize", 9, "GATE_BIN="+b.bin)
		b.wantCalls(t, calls(b.bin)[:2]...)
	})
}

func TestMakeGateToolsSwiftFailureStops(t *testing.T) {
	for _, target := range []string{"gate-tools", "gate-preflight"} {
		t.Run(target, func(t *testing.T) {
			b := newMakeBed(t, bedOptions{swiftFail: stubFail{"-O", 7}})
			b.wantFails(t, target, 7, "GATE_BIN="+b.bin)
			want := []string{gateToolCalls(b.bin)[0]}
			if target == "gate-preflight" {
				want = append([]string{awakeCall}, want...)
			}
			b.wantCalls(t, want...)
		})
	}
}

func TestMakeTestRunsGatePackages(t *testing.T) {
	b := newMakeBed(t, bedOptions{})
	if out, err := b.make(t, "test"); err != nil {
		t.Fatalf("make test: %v\n%s", err, out)
	}
	b.wantCalls(t, goTestCall, goTagTestCall)
}

// The skip branch must not be able to fire in the real repository, and npm ci
// needs the lockfile. Each file of the extension zip is tracked, and each other tracked
// file of extension/ is a source, a test, a script, or a build file, so no file that
// Chrome loads stays out of the zip (#490: offscreen.html came after the first list).
func TestExtensionFilesTracked(t *testing.T) {
	needGitTree(t)
	tracked := trackedFiles(t, "extension")
	for _, name := range []string{packagePath, lockPath} {
		if !slices.Contains(tracked, name) {
			t.Errorf("%s is not tracked", name)
		}
	}
	build := []string{"package.json", "package-lock.json", "tsconfig.json"}
	var loaded []string
	for _, path := range tracked {
		rel := strings.TrimPrefix(path, "extension/")
		if top, _, _ := strings.Cut(rel, "/"); top != "src" && top != "test" && top != "scripts" && !slices.Contains(build, rel) {
			loaded = append(loaded, rel)
		}
	}
	if want := slices.Sorted(slices.Values(packageFiles)); !slices.Equal(loaded, want) {
		t.Errorf("the tracked files of extension/ but the sources, the tests, the scripts, and the build files:\n got %q\nwant %q, the files of the zip (packageFiles)", loaded, want)
	}
}

// versionForm is MAJOR.MINOR.PATCH (spec 17.6, S1).
var versionForm = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// repoVersion returns the one line of the file VERSION, which must have the form
// MAJOR.MINOR.PATCH and a newline at its end.
func repoVersion(t *testing.T) string {
	t.Helper()
	text := readRepoFile(t, "VERSION")
	v, ok := strings.CutSuffix(text, "\n")
	if !ok || !versionForm.MatchString(v) {
		t.Fatalf("VERSION = %q, want one line MAJOR.MINOR.PATCH", text)
	}
	return v
}

// VERSION is the one source of the version (spec 17.6, S1). The stamp step of make build
// writes it into the three extension files, into the default of version.Release, and into
// the line LBA_VERSION= of install.sh (#489), so after a change of VERSION with no make
// build this test fails. This test program has no stamp, so version.Release is the
// default here.
func TestVersionFiles(t *testing.T) {
	want := repoVersion(t)
	var manifest, pkg struct{ Version string }
	var lock struct {
		Version  string
		Packages map[string]lockedPackage
	}
	for name, v := range map[string]any{"extension/manifest.json": &manifest, packagePath: &pkg, lockPath: &lock} {
		if err := json.Unmarshal([]byte(readRepoFile(t, name)), v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for place, got := range map[string]string{
		"extension/manifest.json":             manifest.Version,
		packagePath:                           pkg.Version,
		lockPath:                              lock.Version,
		lockPath + `, packages[""]`:           lock.Packages[""].Version,
		"version.Release of internal/version": version.Release,
	} {
		if got != want {
			t.Errorf("%s has the version %q, VERSION has %q: run make build", place, got, want)
		}
	}
	if got := scriptValues(readRepoFile(t, "install.sh"), "LBA_VERSION"); !slices.Equal(got, []string{fmt.Sprintf("%q", want)}) {
		t.Errorf("install.sh has the lines LBA_VERSION=%q, VERSION has %q: run make build", got, want)
	}

	// The two fixed addresses of the program (plan AM38).
	if want := "https://github.com/cleotev/browser_agent/blob/main/docs/user/"; version.DocsBase != want {
		t.Errorf("version.DocsBase = %q, want %q", version.DocsBase, want)
	}
	if want := "https://github.com/cleotev/browser_agent#quick-start"; version.QuickStart != want {
		t.Errorf("version.QuickStart = %q, want %q", version.QuickStart, want)
	}
}

// Each version has its entry in the changelog (docs/RELEASE.md, "Before a release"). No
// build step writes it, so it is not a part of TestVersionFiles, which make build alone
// must make pass.
func TestChangelogHasTheVersion(t *testing.T) {
	want := repoVersion(t)
	for line := range strings.Lines(readRepoFile(t, "CHANGELOG.md")) {
		if rest, ok := strings.CutPrefix(line, "## "+want); ok && (rest == "\n" || strings.HasPrefix(rest, " ")) {
			return
		}
	}
	t.Errorf("CHANGELOG.md has no line that starts with ## %s", want)
}

// makefileVar returns the value of a := variable of the Makefile.
func makefileVar(t *testing.T, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + name + ` := (\S+)$`).FindStringSubmatch(readRepoFile(t, "Makefile"))
	if m == nil {
		t.Fatalf("the Makefile has no line %s := <value>", name)
	}
	return m[1]
}

// The stamp must reach the program: the test reads the variable names from the
// Makefile and the values from the output of the built program. The program has no tag,
// and lba version reads and writes no file, so this run touches nothing of the user.
func TestVersionStamp(t *testing.T) {
	needTool(t, "go")
	dir := t.TempDir()
	// printed builds ./cmd/lba with the flags and returns what lba version prints.
	printed := func(name string, flags ...string) string {
		bin := filepath.Join(dir, name)
		runInRoot(t, "go", slices.Concat([]string{"build"}, flags, []string{"-o", bin, "./cmd/lba"})...)
		return wantOK(t, exec.Command(bin, "version"))
	}

	stamp := "-X " + makefileVar(t, "VERSION_VAR") + "=9.8.7 -X " + makefileVar(t, "COMMIT_VAR") + "=abc123"
	if got, want := printed("stamped", "-ldflags", stamp), versionText("9.8.7", "abc123"); got != want {
		t.Errorf("with the stamp %q: lba version printed %q, want %q", stamp, got, want)
	}
	if got, want := printed("plain"), versionText(repoVersion(t), "none"); got != want {
		t.Errorf("with no stamp: lba version printed %q, want %q", got, want)
	}
}

// The form of the release archive and of its checksum file (spec 17.6, S12; plan AM55),
// which install.sh and the gate archives use, and the copy of install.sh (#489). The bed
// has the real tar, shasum, cp, chmod, and touch behind its stubs. Two beds whose files
// have other times must give the same archive bytes.
func TestMakeReleaseArchive(t *testing.T) {
	needTool(t, "tar")
	needTool(t, "shasum")
	const archive = "lba-" + bedVersion + "-darwin-arm64.tar.gz"
	// pack runs the target in a new bed, whose three files have the time when, and
	// returns the release folder.
	pack := func(t *testing.T, when time.Time) string {
		t.Helper()
		b := newMakeBed(t, bedOptions{})
		dir := t.TempDir()
		// The modes are not those of the archive, so the recipe must set them.
		for path, mode := range map[string]os.FileMode{
			filepath.Join(dir, "lba"): 0o700, b.path("LICENSE"): 0o600, b.path("NOTICE"): 0o664,
		} {
			writeFile(t, path, "the file "+filepath.Base(path)+"\n", mode)
			if err := os.Chtimes(path, when, when); err != nil {
				t.Fatal(err)
			}
		}
		// install.sh is no member of the archive: the recipe copies it beside it.
		writeFile(t, b.path("install.sh"), "the file install.sh\n", 0o755)
		if out, err := b.make(t, "release-archive", "RELEASE_DIR="+dir); err != nil {
			t.Fatalf("make release-archive: %v\n%s", err, out)
		}
		b.wantCalls(t)
		return dir
	}
	dir := pack(t, time.Now().Add(-time.Hour))

	var names []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"install.sh", "lba", archive, archive + ".sha256"}; !slices.Equal(names, want) {
		t.Errorf("the release folder holds %q, want %q", names, want)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "install.sh")); err != nil || string(got) != "the file install.sh\n" {
		t.Errorf("the release folder has install.sh %q, %v, want the file of the bed", got, err)
	}

	data, err := os.ReadFile(filepath.Join(dir, archive))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !zr.ModTime.IsZero() {
		t.Errorf("the gzip header has the time %v, want none", zr.ModTime)
	}
	// The bytes of each member are those of the file of the bed, so the archive holds the
	// LICENSE and NOTICE of the tree that made it (#490).
	type member struct {
		name, owner, group string
		uid, gid           int
		mode               int64
		when               time.Time
		body               string
	}
	var got []member
	for tr := tar.NewReader(zr); ; {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, member{h.Name, h.Uname, h.Gname, h.Uid, h.Gid, h.Mode, h.ModTime.UTC(), string(body)})
	}
	fixed := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	want := []member{
		{"lba", "root", "wheel", 0, 0, 0o755, fixed, "the file lba\n"},
		{"LICENSE", "root", "wheel", 0, 0, 0o644, fixed, "the file LICENSE\n"},
		{"NOTICE", "root", "wheel", 0, 0, 0o644, fixed, "the file NOTICE\n"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("the archive members:\n got %v\nwant %v", got, want)
	}

	// One line: the 64 hex digits, two spaces, and the name with no folder, as
	// shasum -a 256 -c reads it.
	sum, err := os.ReadFile(filepath.Join(dir, archive+".sha256"))
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("%x  %s\n", sha256.Sum256(data), archive); string(sum) != want {
		t.Errorf("the checksum file = %q, want %q", sum, want)
	}

	other, err := os.ReadFile(filepath.Join(pack(t, time.Now().Add(-48*time.Hour)), archive))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, other) {
		t.Error("two beds with other file times gave other archive bytes")
	}
}

// packageFiles are the files of the extension zip beside dist/, LICENSE, and NOTICE (spec
// 17.6, Extension package): PACKAGE_FILES of the Makefile, with the files of its folder
// icons.
var packageFiles = []string{
	"manifest.json", "panel.html", "prompt.html", "offscreen.html", "lba.css", "icon128.png",
	"icons/icon16.png", "icons/icon48.png", "icons/icon128.png",
}

// bedManifest is the manifest of a package bed, with a key and the icons key.
const bedManifest = `{
  "name": "the bed",
  "key": "the key of the bed",
  "icons": { "16": "icons/icon16.png", "48": "icons/icon48.png", "128": "icons/icon128.png" }
}
`

// packageBed runs make package in a new bed and returns the bed and the release folder.
// The bed files have the time when and the mode mode. The bed has the LICENSE and NOTICE of
// the repository, bedManifest, one line for each other package file, and the stale file
// dist/guard.js of a module that is gone (research PNN-18). Its local tsc writes
// dist/worker.js. The bed has the real zip, unzip, cmp, find, and touch behind its stubs.
func packageBed(t *testing.T, when time.Time, mode os.FileMode) (*makeBed, string) {
	t.Helper()
	needTool(t, "zip")
	needTool(t, "unzip")
	b := newMakeBed(t, bedOptions{extension: true, nodeModules: true,
		tscAfter: "mkdir -p dist && echo 'the worker' > dist/worker.js\n"})
	files := map[string]string{
		"LICENSE":                 readRepoFile(t, "LICENSE"),
		"NOTICE":                  readRepoFile(t, "NOTICE"),
		"extension/dist/guard.js": "the module that is gone\n",
	}
	for _, name := range packageFiles {
		files["extension/"+name] = "the file " + name + "\n"
	}
	files["extension/manifest.json"] = bedManifest
	for rel, body := range files {
		writeFile(t, b.path(rel), body, mode)
		b.setTime(t, rel, when)
	}
	dir := t.TempDir()
	out, err := b.make(t, "package", "RELEASE_DIR="+dir)
	if err != nil {
		t.Fatalf("make package: %v\n%s", err, out)
	}
	if strings.Contains(out, "skip:") {
		t.Errorf("output has a skip line:\n%s", out)
	}
	b.wantCalls(t, goBuildCall, setVersionCall, tscCall)
	return b, dir
}

// readZip opens a zip until the end of the test. The reader is an fs.FS, so fs.ReadFile
// reads a member.
func readZip(t *testing.T, path string) *zip.ReadCloser {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { zr.Close() })
	return zr
}

// The extension zip of spec 17.6, S14 (plan AM7 as AM67 has it). The chain hop of #490:
// the zip hands on the manifest with its key, so an unpacked copy has the extension ID that
// the registration file accepts (AM66). Two beds whose files have other times and modes
// must give the same zip bytes.
func TestMakePackage(t *testing.T) {
	const name = "lba-extension-" + bedVersion + ".zip"
	b, dir := packageBed(t, time.Now().Add(-time.Hour), 0o644)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{name}) {
		t.Errorf("the release folder holds %q, want only %s", names, name)
	}

	zr := readZip(t, filepath.Join(dir, name))
	var members []string
	fixed := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, f := range zr.File {
		members = append(members, f.Name)
		if f.Mode() != 0o644 || !f.Modified.Equal(fixed) || len(f.Extra) != 0 {
			t.Errorf("%s has the mode %v, the time %v, and %d bytes of extra fields, want 0644, %v, and none",
				f.Name, f.Mode(), f.Modified, len(f.Extra), fixed)
		}
	}
	// dist/guard.js is not there: make package removes dist/ before tsc.
	want := slices.Sorted(slices.Values(append([]string{"LICENSE", "NOTICE", "dist/worker.js"}, packageFiles...)))
	if !slices.Equal(members, want) {
		t.Errorf("the zip lists:\n got %q\nwant %q", members, want)
	}

	manifest, err := fs.ReadFile(zr, "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(manifest) != bedManifest {
		t.Errorf("the manifest of the zip is\n%s\nwant the manifest of the bed\n%s", manifest, bedManifest)
	}
	var parsed struct{ Key string }
	if err := json.Unmarshal(manifest, &parsed); err != nil || parsed.Key != "the key of the bed" {
		t.Errorf("the manifest of the zip has the key %q (%v), want the key of the bed", parsed.Key, err)
	}
	if got, err := os.ReadFile(b.path("extension/manifest.json")); err != nil || string(got) != bedManifest {
		t.Errorf("after make package the bed manifest is %q (%v), want it unchanged", got, err)
	}

	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	// The files of the second bed have an execute bit, which the zip must not keep.
	_, other := packageBed(t, time.Now().Add(-48*time.Hour), 0o755)
	if again, err := os.ReadFile(filepath.Join(other, name)); err != nil || !bytes.Equal(data, again) {
		t.Errorf("two beds with other file times and modes gave other zip bytes (%v)", err)
	}

	// A failed build prints the line of the target and leaves no zip of an earlier run.
	failed := newMakeBed(t, bedOptions{extension: true, nodeModules: true, tscFail: stubFail{"-p", 5}})
	writeFile(t, filepath.Join(other, name), "the zip of an earlier run\n", 0o644)
	if out := failed.wantFails(t, "package", 1, "RELEASE_DIR="+other); !strings.Contains(out, "make package: the build failed") {
		t.Errorf("make package with a failed build printed no line make package: the build failed\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(other, name)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("after a failed build the release folder still holds %s (%v)", name, err)
	}
}

// Hole 4 of PNN-17 (#490; plan UC18): each shipped artifact, the extension zip and the
// release archive, holds LICENSE and NOTICE of the tree that made it, and its recipe
// checks them. The zip of a package bed holds the files of the repository
// (TestMakeReleaseArchive reads the bytes of the archive). Then a cmp that finds each file
// different stands for an artifact with other notices: make package and release-archive
// each print the line of the check, exit 1, and leave no artifact. make release runs
// release-archive, and gate step REL runs make release itself.
func TestArtifactsHoldNotices(t *testing.T) {
	needTool(t, "tar")
	b, dir := packageBed(t, time.Now().Add(-time.Hour), 0o644)
	zr := readZip(t, filepath.Join(dir, "lba-extension-"+bedVersion+".zip"))
	for _, name := range []string{"LICENSE", "NOTICE"} {
		if got, err := fs.ReadFile(zr, name); err != nil || string(got) != readRepoFile(t, name) {
			t.Errorf("%s of the zip differs from the file of the repository (%v)", name, err)
		}
	}

	writeFile(t, filepath.Join(b.bin, "cmp"), "#!/bin/sh\nexit 1\n", 0o755)
	writeFile(t, filepath.Join(dir, "lba"), "the program\n", 0o755)
	writeFile(t, b.path("install.sh"), "the file install.sh\n", 0o755)
	for target, artifact := range map[string]string{
		"package":         "lba-extension-" + bedVersion + ".zip",
		"release-archive": "lba-" + bedVersion + "-darwin-arm64.tar.gz",
	} {
		out := b.wantFails(t, target, 1, "RELEASE_DIR="+dir)
		if want := "make " + target + ": " + filepath.Join(dir, artifact) + " has no LICENSE of this tree"; !strings.Contains(out, want) {
			t.Errorf("make %s printed no line %q:\n%s", target, want, out)
		}
		if _, err := os.Stat(filepath.Join(dir, artifact)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("after the failed check of make %s the release folder still holds %s (%v)", target, artifact, err)
		}
	}
	if !strings.Contains(readRepoFile(t, "Makefile"), "\n\t@$(MAKE) -s --no-print-directory release-archive ") {
		t.Error("the recipe of release does not run release-archive")
	}
}

// make vulncheck runs one exact version of govulncheck, never latest (plan AM43). The
// stub go runs nothing: the real run sends module names to vuln.go.dev, so no test makes
// it. TestMakeTestRunsGatePackages pins the calls of make test, which has no such call.
func TestMakeVulncheck(t *testing.T) {
	b := newMakeBed(t, bedOptions{})
	if out, err := b.make(t, "vulncheck"); err != nil {
		t.Fatalf("make vulncheck: %v\n%s", err, out)
	}
	pin := makefileVar(t, "GOVULNCHECK_VERSION")
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(pin) {
		t.Errorf("GOVULNCHECK_VERSION = %q, want an exact version v<digits>.<digits>.<digits>", pin)
	}
	b.wantCalls(t, "go CGO_ENABLED=0 run golang.org/x/vuln/cmd/govulncheck@"+pin+" ./cmd/lba")
}

// privateLines is the private list of the public tree (plan AM37). release/private.txt
// must have the same lines.
var privateLines = []string{
	"research/",
	"prototypes/",
	"SPEC_SUMMARY.html",
	"docs/M*_PROJECT_PLAN.md",
	"docs/M*_ISSUE_DRAFTS.md",
	"docs/M*_RESEARCH_NOTES.md",
	"docs/M*_REVIEW_NOTES.md",
	"docs/M*_CONTRACT_APPENDIX.md",
}

// publicDocs is the public list for the folder docs/. A tracked path of docs/ that is in
// neither list needs a decision before it can go out.
var publicDocs = []string{"docs/DEV_SETUP.md", "docs/RELEASE.md", "docs/user/*"}

// listed reports whether a line of the list matches the slash path. A line that ends
// with / is a folder with each file below it, and a * is each run of characters with
// no /, also in a folder line. This is the match code of the test, which is not the one
// of the recipe.
func listed(t *testing.T, list []string, path string) bool {
	t.Helper()
	for _, line := range list {
		// A folder line matches one of the folders above the file.
		name, folder := strings.CutSuffix(line, "/")
		target := path
		if folder {
			target = pathpkg.Dir(path)
		}
		for ; target != "."; target = pathpkg.Dir(target) {
			ok, err := pathpkg.Match(name, target)
			if err != nil {
				t.Fatalf("bad line %q: %v", line, err)
			}
			if ok {
				return true
			}
			if !folder {
				break
			}
		}
	}
	return false
}

// treeFiles returns each file and each link below dir as a slash path, with its bytes
// (the target of a link). It leaves out the folder .git.
func treeFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		switch {
		case d.IsDir() && rel == ".git":
			return filepath.SkipDir
		case d.IsDir():
			return nil
		case d.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			files[filepath.ToSlash(rel)] = []byte(target)
			return err
		}
		body, err := os.ReadFile(path)
		files[filepath.ToSlash(rel)] = body
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// shareFolder is the folder of the shares of a tart guest. The VM of the agents mounts
// the folder of the author there, under the account name of the author. The constant has
// no slash at its end, so this file does not hold the form that the test looks for.
const shareFolder = "/Volumes/My Shared Files"

// shareName is the name after shareFolder and a slash: the run of the characters that a
// macOS account name can have. So the mark <account> (the answer of the person of
// 2026-12-08, #515) gives an empty name, and a quotation mark or a comma ends a name.
var shareName = regexp.MustCompile(`^[A-Za-z0-9_.-]*`)

// shareNames are the shares stage and out that the guest kits of gate steps S1 and INV-G
// mount (#511, #512). They are no account name, so a public file may name them.
var shareNames = []string{"stage", "out"}

// sharePathProblems returns the file and the line of each line of tree that has
// shareFolder, a slash, and then a name that is not one of shareNames and does not start
// with an ellipsis.
func sharePathProblems(tree map[string][]byte) []string {
	var problems []string
	prefix := shareFolder + "/"
	for _, path := range slices.Sorted(maps.Keys(tree)) {
		if !bytes.Contains(tree[path], []byte(prefix)) {
			continue
		}
		for n, line := range strings.Split(string(tree[path]), "\n") {
			for _, part := range strings.Split(line, prefix)[1:] {
				name := shareName.FindString(part)
				if name != "" && !slices.Contains(shareNames, name) && !strings.HasPrefix(name, "...") {
					problems = append(problems, fmt.Sprintf("%s:%d: the path of the share names %q, which can be an account name: write <account> in its place", path, n+1, name))
				}
			}
		}
	}
	return problems
}

// publicTree runs the real make public-tree of the repository root with vars.
func publicTree(t *testing.T, vars ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("make", append([]string{"public-tree"}, vars...)...)
	cmd.Dir = repoRoot
	cmd.Env = makeEnv()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// The public tree is what gate step PUB pushes, and a push cannot be undone (plan AM37).
// The target reads HEAD, so this test sees a change only after its commit. It also passes
// in the public tree itself: there the recipe finds no private path, and git ls-files
// docs has only public paths.
func TestPublicTree(t *testing.T) {
	needGitTree(t)
	needTool(t, "make")
	needTool(t, "tar")
	dir := t.TempDir()
	if out, err := publicTree(t, "PUBLIC_DIR="+dir); err != nil {
		t.Fatalf("make public-tree: %v\n%s", err, out)
	}
	tree := treeFiles(t, dir)
	for _, name := range []string{"Makefile", "go.mod", "VERSION", "LICENSE", "docs/DEV_SETUP.md", "release/private.txt"} {
		if _, ok := tree[name]; !ok {
			t.Errorf("the public tree has no %s", name)
		}
	}

	// (1) No private path, and the file of the tree has the private list of this test.
	var lines []string
	for line := range strings.Lines(string(tree["release/private.txt"])) {
		if line = strings.TrimSuffix(line, "\n"); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	for _, line := range privateLines {
		if !slices.Contains(lines, line) {
			t.Errorf("release/private.txt has no line %s", line)
		}
	}
	for _, line := range lines {
		if !slices.Contains(privateLines, line) {
			t.Errorf("release/private.txt has the line %s, which the private list of this test does not have", line)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(tree)) {
		if listed(t, privateLines, path) {
			t.Errorf("the public tree has the private path %s", path)
		}
	}

	// (2) No file with the home path. Gate step REL runs on the computer of the author,
	// so there this is the home path of the author. The path comes from the system, so
	// this file holds no account name.
	if home, err := os.UserHomeDir(); err != nil || len(home) < 2 {
		t.Errorf("no home path to look for: %q, %v", home, err)
	} else {
		for _, path := range slices.Sorted(maps.Keys(tree)) {
			if bytes.Contains(tree[path], []byte(home)) {
				t.Errorf("%s holds the home path %s: write ~ in its place", path, home)
			}
		}
	}

	// (3) Each tracked path of docs/ is in one of the two lists.
	for _, path := range trackedFiles(t, "docs") {
		if !listed(t, privateLines, path) && !listed(t, publicDocs, path) {
			t.Errorf("%s is in neither list. decide: public or private", path)
		}
	}

	// (4) No path of the share with the account name of the author: the rule of (2) for
	// the form that the VM of the agents mounts (the answer of the person of 2026-12-08,
	// #515). The search by hand of the part "PUB" of docs/RELEASE.md stays.
	for _, p := range sharePathProblems(tree) {
		t.Error(p)
	}
	t.Run("a path of the share with an account name fails", func(t *testing.T) {
		sample := map[string][]byte{
			"ok.md":  []byte(shareFolder + "/<account>/repo, " + shareFolder + "/..., and '" + shareFolder + "/stage', " + shareFolder + "/<account>;\n"),
			"bad.md": []byte("one line\nthe repository is in `" + shareFolder + "/someone/repo`\n"),
		}
		got := sharePathProblems(sample)
		if len(got) != 1 || !strings.HasPrefix(got[0], `bad.md:2: the path of the share names "someone"`) {
			t.Errorf("sharePathProblems = %q, want one problem for bad.md:2", got)
		}
	})

	// A document commit (plan AM48): only the four names change, and only when VERSION of
	// the folder is the one of HEAD.
	docs := func(path string) bool {
		return path == "README.md" || path == "SECURITY.md" || path == "CHANGELOG.md" || strings.HasPrefix(path, "docs/user/")
	}
	t.Run("DOCS_ONLY", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "VERSION"), string(tree["VERSION"]), 0o644)
		writeFile(t, filepath.Join(dir, "other/kept.txt"), "kept\n", 0o644)
		writeFile(t, filepath.Join(dir, "docs/user/OLD.md"), "a document that HEAD does not have\n", 0o644)
		if out, err := publicTree(t, "PUBLIC_DIR="+dir, "DOCS_ONLY=1"); err != nil {
			t.Fatalf("make public-tree DOCS_ONLY=1: %v\n%s", err, out)
		}
		// What the folder must hold: its two other files as they were, and each
		// document of HEAD. docs/user/OLD.md must be gone.
		want := map[string][]byte{"VERSION": tree["VERSION"], "other/kept.txt": []byte("kept\n")}
		for path, body := range tree {
			if docs(path) {
				want[path] = body
			}
		}
		if _, ok := want["CHANGELOG.md"]; !ok {
			t.Error("HEAD has no CHANGELOG.md")
		}
		got := treeFiles(t, dir)
		for _, path := range slices.Sorted(maps.Keys(got)) {
			if body, ok := want[path]; !ok {
				t.Errorf("the folder has %s after the document commit", path)
			} else if !bytes.Equal(got[path], body) {
				t.Errorf("%s is not as it must be after the document commit", path)
			}
		}
		for path := range want {
			if _, ok := got[path]; !ok {
				t.Errorf("no %s after the document commit", path)
			}
		}
	})
	t.Run("DOCS_ONLY with another VERSION", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "VERSION"), "0.0.1\n", 0o644)
		writeFile(t, filepath.Join(dir, "CHANGELOG.md"), "old\n", 0o644)
		before := treeFiles(t, dir)
		out, err := publicTree(t, "PUBLIC_DIR="+dir, "DOCS_ONLY=1")
		var exit *exec.ExitError
		if !errors.As(err, &exit) || !strings.Contains(out, "VERSION of HEAD differs") {
			t.Errorf("make public-tree DOCS_ONLY=1: %v, want a failure that names VERSION\n%s", err, out)
		}
		if after := treeFiles(t, dir); !maps.EqualFunc(before, after, bytes.Equal) {
			t.Errorf("the failed run changed the folder: %q", slices.Sorted(maps.Keys(after)))
		}
	})
}
