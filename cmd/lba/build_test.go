package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests run from cmd/lba, so the repository root is two levels up.
var repoRoot = filepath.Join("..", "..")

const (
	skipTsc = "skip: extension/package.json not found, no tsc step"
	skipNpm = "skip: extension/package.json not found, no npm test"

	goBuildCall = "go CGO_ENABLED=0 build -o lba ./cmd/lba"
	goTestCall  = "go CGO_ENABLED=0 test ./..."
	goVetCall   = "go CGO_ENABLED=0 vet ./..."
	npmCiCall   = "npm in extension: ci"
	npmTestCall = "npm in extension: test"
	tscCall     = "local tsc in extension: -p ."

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
		Module  struct{ Path string }
		Go      string
		Require []struct{ Path, Version string }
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
	first, _, _ := strings.Cut(readRepoFile(t, "research/go_middleware_spike.go"), "\n")
	if first != "//go:build ignore" {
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
	listed := map[string]bool{}
	for line := range strings.Lines(notice) {
		if !strings.HasPrefix(line, "Module:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			t.Errorf("bad NOTICE line %q, want Module: <path> <version>", line)
			continue
		}
		m := fields[1] + " " + fields[2]
		if listed[m] {
			t.Errorf("NOTICE lists %s twice", m)
		}
		listed[m] = true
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

func TestMakefileHasNoOsusergo(t *testing.T) {
	makefile := readRepoFile(t, "Makefile")
	if strings.Contains(makefile, "osusergo") {
		t.Error("Makefile mentions osusergo")
	}
	if !strings.Contains(makefile, "CGO_ENABLED := 0") {
		t.Error("Makefile does not set CGO_ENABLED := 0")
	}
}

func TestGitignoreRules(t *testing.T) {
	needGitTree(t)

	for path, want := range map[string]bool{
		"lba":                           true,
		"x.pem":                         true,
		"extension/node_modules/a":      true,
		"extension/node_modules/.stamp": true,
		"extension/dist/a":              true,
		"extension/dist/worker.js":      true,
		"cmd/lba/main.go":               false,
		"extension/manifest.json":       false,
		"extension/package-lock.json":   false,
		"extension/src/worker.ts":       false,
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

// stubFail makes a stub exit with code when its first argument is arg.
type stubFail struct {
	arg  string
	code int
}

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
	ciCutOff    int      // npm ci exits with this code after it empties node_modules
	tscFail     stubFail
}

func newMakeBed(t *testing.T, opts bedOptions) *makeBed {
	t.Helper()
	needTool(t, "make")
	b := &makeBed{dir: t.TempDir(), bin: t.TempDir()}
	b.log = filepath.Join(b.bin, "calls.log")
	writeFile(t, filepath.Join(b.dir, "Makefile"), readRepoFile(t, "Makefile"), 0o644)

	writeStub(t, filepath.Join(b.bin, "go"), `go CGO_ENABLED=$CGO_ENABLED`, opts.goFail, "")
	// npm ci empties node_modules, as real npm does, so no stamp from before
	// survives it. It is what brings the local tsc in a real tree.
	ci := "\trm -rf node_modules\n\tmkdir -p node_modules/.bin\n"
	if opts.ciCutOff != 0 {
		ci += fmt.Sprintf("\texit %d\n", opts.ciCutOff)
	}
	ci += "\tcp \"$STUB_BIN/local-tsc\" node_modules/.bin/tsc\n"
	writeStub(t, filepath.Join(b.bin, "npm"), `npm in ${PWD##*/}:`, opts.npmFail,
		"if [ \"$1\" = ci ]; then\n"+ci+"fi\n")
	// A tsc from PATH is the wrong compiler, so it stays in the log as a bad call.
	writeStub(t, filepath.Join(b.bin, "tsc"), `tsc from PATH:`, stubFail{}, "")
	const localTsc = `local tsc in ${PWD##*/}:`
	writeStub(t, filepath.Join(b.bin, "local-tsc"), localTsc, opts.tscFail, "")

	if opts.extension {
		// Fixed times, so that no test depends on how fast the clock moves.
		inputs := time.Now().Add(-time.Hour)
		writeFile(t, b.path(packagePath), "{}\n", 0o644)
		b.setTime(t, packagePath, inputs)
		if !opts.noLockfile {
			writeFile(t, b.path(lockPath), "{}\n", 0o644)
			b.setTime(t, lockPath, inputs)
		}
		if opts.nodeModules {
			writeStub(t, b.path("extension/node_modules/.bin/tsc"), localTsc, opts.tscFail, "")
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
		script += fmt.Sprintf("if [ \"$1\" = %q ]; then exit %d; fi\n", fail.arg, fail.code)
	}
	writeFile(t, path, script+after, 0o755)
}

// make runs the targets. The stubs come first on PATH, and the rest of PATH stays
// for make and sh. CGO_ENABLED=1 shows that the Makefile value wins, and the
// make variables are dropped so that an outer make test does not leak flags in.
func (b *makeBed) make(t *testing.T, targets ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("make", targets...)
	cmd.Dir = b.dir
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "MAKEFLAGS" && name != "MFLAGS" && name != "MAKELEVEL" {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env,
		"PATH="+b.bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CGO_ENABLED=1",
		"STUB_BIN="+b.bin,
		"STUB_LOG="+b.log,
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

// wantFails runs target and returns the make output. The exit must be non-zero
// and come from a recipe ending with code, so a Makefile syntax error cannot pass
// as the expected failure.
func (b *makeBed) wantFails(t *testing.T, target string, code int) string {
	t.Helper()
	out, err := b.make(t, target)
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
		target, wantOut, wantCall string
	}{
		{"build", skipTsc, goBuildCall},
		{"test", skipNpm, goTestCall},
		{"vet", "go vet ./...", goVetCall},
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
			b.wantCalls(t, tc.wantCall)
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
		{"extension", true, []string{goBuildCall, tscCall}},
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
		return func(t *testing.T, b *makeBed) {
			b.setTime(t, rel, time.Now().Add(-time.Minute))
		}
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
		{"build runs npm ci", "build", false, nil, []string{goBuildCall, npmCiCall, tscCall}},
		{"build keeps node_modules", "build", true, nil, []string{goBuildCall, tscCall}},
		{"test runs npm ci", "test", false, nil, []string{goTestCall, npmCiCall, npmTestCall}},
		{"test keeps node_modules", "test", true, nil, []string{goTestCall, npmTestCall}},
		{"build reinstalls after a lockfile change", "build", true, changed(lockPath),
			[]string{goBuildCall, npmCiCall, tscCall}},
		{"test reinstalls after a lockfile change", "test", true, changed(lockPath),
			[]string{goTestCall, npmCiCall, npmTestCall}},
		{"build reinstalls after a package.json change", "build", true, changed(packagePath),
			[]string{goBuildCall, npmCiCall, tscCall}},
		{"build repairs a cut-off install", "build", true, noStamp,
			[]string{goBuildCall, npmCiCall, tscCall}},
		{"test repairs a cut-off install", "test", true, noStamp,
			[]string{goTestCall, npmCiCall, npmTestCall}},
		{"build keeps a stamp as old as the lockfile", "build", true, sameTime,
			[]string{goBuildCall, tscCall}},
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
	b.wantCalls(t, goBuildCall, npmCiCall, tscCall, goBuildCall, tscCall)
	if !b.hasStamp(t) {
		t.Error("no stamp after the install")
	}
}

func TestMakeFailedInstallLeavesNoStamp(t *testing.T) {
	for _, tc := range []struct{ target, goCall string }{
		{"build", goBuildCall},
		{"test", goTestCall},
	} {
		t.Run(tc.target, func(t *testing.T) {
			b := newMakeBed(t, bedOptions{extension: true, ciCutOff: 3})
			for range 2 {
				b.wantFails(t, tc.target, 3)
				if b.hasStamp(t) {
					t.Fatal("a failed install left a stamp")
				}
			}
			b.wantCalls(t, tc.goCall, npmCiCall, tc.goCall, npmCiCall)
		})
	}
}

// A lockfile out of sync stops npm ci before it clears anything, so the old stamp
// stays. The lockfile is still newer, so the next run must try again.
func TestMakeRetriesAfterFailedUpdate(t *testing.T) {
	opts := bedOptions{extension: true, nodeModules: true, npmFail: stubFail{"ci", 3}}
	b := newMakeBed(t, opts)
	b.setTime(t, lockPath, time.Now().Add(-time.Minute))
	for range 2 {
		b.wantFails(t, "build", 3)
		if !b.hasStamp(t) {
			t.Fatal("the failed update removed the old stamp")
		}
	}
	b.wantCalls(t, goBuildCall, npmCiCall, goBuildCall, npmCiCall)
}

func TestMakeFailsWithoutLockfile(t *testing.T) {
	for _, tc := range []struct {
		target, goCall string
		nodeModules    bool
	}{
		{"build", goBuildCall, false},
		{"build", goBuildCall, true}, // a stamp must not hide the loss
		{"test", goTestCall, false},
		{"test", goTestCall, true},
	} {
		t.Run(fmt.Sprintf("%s stamp=%t", tc.target, tc.nodeModules), func(t *testing.T) {
			opts := bedOptions{extension: true, noLockfile: true, nodeModules: tc.nodeModules}
			out := wantMakeFails(t, opts, tc.target, 2, tc.goCall)
			if !strings.Contains(out, "package-lock.json") {
				t.Errorf("output does not name the lockfile:\n%s", out)
			}
		})
	}
}

func TestMakeTestFailsOnNpmFailure(t *testing.T) {
	t.Run("npm test fails", func(t *testing.T) {
		opts := bedOptions{extension: true, nodeModules: true, npmFail: stubFail{"test", 3}}
		wantMakeFails(t, opts, "test", 3, goTestCall, npmTestCall)
	})
	t.Run("npm ci fails", func(t *testing.T) {
		opts := bedOptions{extension: true, npmFail: stubFail{"ci", 3}}
		wantMakeFails(t, opts, "test", 3, goTestCall, npmCiCall)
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
}

func TestMakeBuildFailsOnTscFailure(t *testing.T) {
	t.Run("tsc fails", func(t *testing.T) {
		opts := bedOptions{extension: true, nodeModules: true, tscFail: stubFail{"-p", 5}}
		wantMakeFails(t, opts, "build", 5, goBuildCall, tscCall)
	})
	t.Run("npm ci fails", func(t *testing.T) {
		opts := bedOptions{extension: true, npmFail: stubFail{"ci", 4}}
		wantMakeFails(t, opts, "build", 4, goBuildCall, npmCiCall)
	})
}

// The skip branch must not be able to fire in the real repository, and npm ci
// needs the lockfile.
func TestExtensionFilesTracked(t *testing.T) {
	needGitTree(t)
	for _, name := range []string{packagePath, lockPath, "extension/manifest.json"} {
		runInRoot(t, "git", "ls-files", "--error-unmatch", name)
	}
}
