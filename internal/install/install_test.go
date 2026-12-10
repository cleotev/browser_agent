package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// These tests use folders under t.TempDir only, so they never touch the real Chrome
// folder.

const exePath = "/opt/lba/bin/lba"

// idForm is the form of an extension ID: 32 letters a to p.
const idForm = `[a-p]{32}`

var devSetupLine = regexp.MustCompile("^Extension ID: `(" + idForm + ")`$")

// documentedID returns the ID from the single "Extension ID:" line of DEV_SETUP.
// extension/test/manifest.test.ts has the same parser.
func documentedID(text string) (string, error) {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "Extension ID:") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		return "", fmt.Errorf(`want one "Extension ID:" line, got %d`, len(lines))
	}
	m := devSetupLine.FindStringSubmatch(lines[0])
	if m == nil {
		return "", fmt.Errorf(`bad "Extension ID:" line: %s`, lines[0])
	}
	return m[1], nil
}

// readManifest decodes the registration file in dir.
func readManifest(t *testing.T, dir string) manifest {
	t.Helper()
	data, err := os.ReadFile(File(dir))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// mode returns the permission bits of path.
func mode(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// wantNames fails the test if dir does not hold exactly the sorted names in want.
// It is how a test finds a temporary file that was left behind.
func wantNames(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("folder holds %q, want %q", got, want)
	}
}

// wantMissing fails the test if path exists.
func wantMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Lstat(%q) gives %v, want not exist", path, err)
	}
}

// writeFile writes text to path.
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fullDirAtFile puts a non-empty directory at the registration file path of dir and
// returns the path of the file inside it.
func fullDirAtFile(t *testing.T, dir string) string {
	t.Helper()
	if err := os.Mkdir(File(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(File(dir), "inner")
	writeFile(t, inner, "x")
	return inner
}

// readOnlyDir gives a temporary folder with a registration file and mode 0500, and
// restores the mode for the cleanup of t.TempDir. It skips the test for root,
// because root ignores the mode.
func readOnlyDir(t *testing.T) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores the mode of a folder")
	}
	dir := t.TempDir()
	if err := Register(dir, exePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	return dir
}

func TestRegisterWritesFiveFields(t *testing.T) {
	dir := t.TempDir()
	if err := Register(dir, exePath); err != nil {
		t.Fatal(err)
	}
	wantNames(t, dir, "lba.host.json")

	data, err := os.ReadFile(filepath.Join(dir, "lba.host.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "}\n") {
		t.Fatalf("file %q has no final newline", data)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 5 {
		t.Fatalf("file has %d keys, want 5: %v", len(fields), fields)
	}
	want := map[string]string{
		"name":        "lba.host",
		"description": "Local Browser Agent native host",
		"path":        exePath,
		"type":        "stdio",
	}
	for key, value := range want {
		if fields[key] != value {
			t.Errorf("%s is %v, want %q", key, fields[key], value)
		}
	}
	origins, ok := fields["allowed_origins"].([]any)
	if !ok || len(origins) != 1 || origins[0] != Origin {
		t.Errorf("allowed_origins is %v, want [%q]", fields["allowed_origins"], Origin)
	}
	if got := mode(t, File(dir)); got != 0o644 {
		t.Errorf("file mode is %o, want 644", got)
	}
}

func TestRegisterMakesMissingFolder(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "a")
	dir := filepath.Join(parent, "b")
	if err := Register(dir, exePath); err != nil {
		t.Fatal(err)
	}
	wantNames(t, dir, "lba.host.json")
	for _, path := range []string{parent, dir} {
		if got := mode(t, path); got != 0o700 {
			t.Errorf("mode of %q is %o, want 700", path, got)
		}
	}
}

func TestRegisterKeepsFolderMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Register(dir, exePath); err != nil {
		t.Fatal(err)
	}
	if got := mode(t, dir); got != 0o755 {
		t.Fatalf("folder mode is %o, want 755", got)
	}
}

func TestRegisterReplacesOldFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, File(dir), "old")
	if err := Register(dir, exePath); err != nil {
		t.Fatal(err)
	}
	if got := readManifest(t, dir).Path; got != exePath {
		t.Fatalf("path is %q, want %q", got, exePath)
	}
	if got := mode(t, File(dir)); got != 0o644 {
		t.Fatalf("file mode is %o, want 644", got)
	}
	wantNames(t, dir, "lba.host.json")
}

func TestRegisterRelativePath(t *testing.T) {
	for _, exe := range []string{"", "lba", "./lba", "../lba"} {
		t.Run(exe, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "hosts")
			if err := Register(dir, exe); err == nil {
				t.Fatal("no error")
			}
			wantMissing(t, dir)
		})
	}
}

func TestRegisterWritesPathAsGiven(t *testing.T) {
	for _, exe := range []string{"/a/b/../lba", "/Applications/Tools & More/my lba"} {
		t.Run(exe, func(t *testing.T) {
			dir := t.TempDir()
			if err := Register(dir, exe); err != nil {
				t.Fatal(err)
			}
			if got := readManifest(t, dir).Path; got != exe {
				t.Fatalf("path is %q, want %q", got, exe)
			}
		})
	}
}

func TestRegisterKeepsSymlinkPath(t *testing.T) {
	tmp := t.TempDir()
	target, link := filepath.Join(tmp, "target"), filepath.Join(tmp, "link")
	writeFile(t, target, "x")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "hosts")
	if err := Register(dir, link); err != nil {
		t.Fatal(err)
	}
	if got := readManifest(t, dir).Path; got != link {
		t.Fatalf("path is %q, want the link %q", got, link)
	}
}

func TestRegisterDirectoryAtFile(t *testing.T) {
	dir := t.TempDir()
	inner := fullDirAtFile(t, dir)
	if err := Register(dir, exePath); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(inner); err != nil {
		t.Fatalf("the directory did not stay: %v", err)
	}
	wantNames(t, dir, "lba.host.json")
}

func TestRegisterUnwritableFolder(t *testing.T) {
	dir := readOnlyDir(t)
	if err := Register(dir, "/other/lba"); err == nil {
		t.Fatal("no error")
	}
	if got := readManifest(t, dir).Path; got != exePath {
		t.Fatalf("path is %q, want the old %q", got, exePath)
	}
	wantNames(t, dir, "lba.host.json")
}

func TestRegisterParentIsFile(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	writeFile(t, parent, "x")
	if err := Register(filepath.Join(parent, "hosts"), exePath); err == nil {
		t.Fatal("no error")
	}
}

func TestUnregisterRemovesFile(t *testing.T) {
	dir := t.TempDir()
	if err := Register(dir, exePath); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "other.host.json"), "{}")
	removed, err := Unregister(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Fatal("removed is false")
	}
	wantNames(t, dir, "other.host.json")
}

func TestUnregisterTwice(t *testing.T) {
	dir := t.TempDir()
	if err := Register(dir, exePath); err != nil {
		t.Fatal(err)
	}
	if _, err := Unregister(dir); err != nil {
		t.Fatal(err)
	}
	removed, err := Unregister(dir)
	if err != nil {
		t.Fatal(err)
	}
	if removed {
		t.Fatal("second call: removed is true")
	}
}

func TestUnregisterMissingFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hosts")
	removed, err := Unregister(dir)
	if err != nil {
		t.Fatal(err)
	}
	if removed {
		t.Fatal("removed is true")
	}
	wantMissing(t, dir)
}

func TestUnregisterDirectoryAtFile(t *testing.T) {
	dir := t.TempDir()
	inner := fullDirAtFile(t, dir)
	removed, err := Unregister(dir)
	if err == nil {
		t.Fatal("no error")
	}
	if removed {
		t.Fatal("removed is true")
	}
	if _, err := os.Stat(inner); err != nil {
		t.Fatalf("the directory did not stay: %v", err)
	}
}

func TestUnregisterUnwritableFolder(t *testing.T) {
	dir := readOnlyDir(t)
	removed, err := Unregister(dir)
	if err == nil {
		t.Fatal("no error")
	}
	if removed {
		t.Fatal("removed is true")
	}
	wantNames(t, dir, "lba.host.json")
}

func TestOrigin(t *testing.T) {
	if want := "chrome-extension://agmbedgicndepfbaimjnlidgbflgijio/"; Origin != want {
		t.Fatalf("Origin is %q, want %q", Origin, want)
	}
}

// Chrome gives the origin with the slash at its end (row K13 of the M5 investigation),
// so the form with no slash is not the allowed origin.
func TestAllowedOrigin(t *testing.T) {
	for _, tc := range []struct {
		name string
		arg  string
		want bool
	}{
		{"the origin", Origin, true},
		{"no slash at the end", strings.TrimSuffix(Origin, "/"), false},
		{"another extension ID", OriginPrefix + strings.Repeat("a", 32) + "/", false},
		{"the bare prefix", OriginPrefix, false},
		{"a letter after the origin", Origin + "x", false},
		{"a second slash", Origin + "/", false},
		{"upper case", strings.ToUpper(Origin), false},
		{"a letter before the origin", "x" + Origin, false},
		{"empty", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AllowedOrigin(tc.arg); got != tc.want {
				t.Errorf("AllowedOrigin(%q) = %v, want %v", tc.arg, got, tc.want)
			}
		})
	}
}

func TestDocumentedID(t *testing.T) {
	id := strings.Repeat("a", 32)
	good := "Extension ID: `" + id + "`"
	got, err := documentedID("# Title\n\n" + good + "\n\nMore text.\n")
	if err != nil {
		t.Fatal(err)
	}
	if got != id {
		t.Fatalf("got %q, want %q", got, id)
	}

	bad := []struct{ name, text, wantErr string }{
		{"no line", "no such line", "got 0"},
		{"two lines", good + "\n" + good, "got 2"},
		{"short", "Extension ID: `" + strings.Repeat("a", 31) + "`", "bad"},
		{"uppercase", "Extension ID: `" + strings.Repeat("A", 32) + "`", "bad"},
		{"letter q", "Extension ID: `" + strings.Repeat("q", 32) + "`", "bad"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := documentedID(tc.text); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error is %v, want one with %q", err, tc.wantErr)
			}
		})
	}
}

func TestExtensionIDMatchesDevSetup(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "DEV_SETUP.md"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := documentedID(string(data))
	if err != nil {
		t.Fatal(err)
	}
	if got != ExtensionID {
		t.Fatalf("DEV_SETUP has %q, want %q", got, ExtensionID)
	}
}

// idText is a text in the form of an extension ID.
var idText = regexp.MustCompile(`\b` + idForm + `\b`)

// idProblems returns one line for each text in the form of an extension ID that is not
// ExtensionID, or one line when text has none.
func idProblems(text string) []string {
	ids := idText.FindAllString(text, -1)
	if len(ids) == 0 {
		return []string{"no text of 32 letters a to p, the form of an extension ID"}
	}
	var problems []string
	for _, id := range ids {
		if id != ExtensionID {
			problems = append(problems, fmt.Sprintf("%s is not ExtensionID %s", id, ExtensionID))
		}
	}
	return problems
}

// The person compares the ID on the card of the extension with the ID of the README, so
// that ID is the one of allowed_origins (#505).
func TestReadmeNamesTheExtensionID(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range idProblems(string(data)) {
		t.Errorf("README.md: %s", p)
	}

	t.Run("another ID fails", func(t *testing.T) {
		other := strings.Repeat("a", 32)
		if got := idProblems("Compare the ID with `" + other + "`."); len(got) != 1 || !strings.Contains(got[0], other) {
			t.Errorf("the problems are %q, want one with %s", got, other)
		}
		if got := idProblems("No ID."); len(got) != 1 {
			t.Errorf("the problems of a text with no ID are %q, want one", got)
		}
	})
}
