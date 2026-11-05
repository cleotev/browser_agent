//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

func prepareBed(t *testing.T) (*fakeBed, string) {
	t.Helper()
	b := newFakeBed(t)
	dir := filepath.Dir(b.l.Home)
	if err := os.RemoveAll(b.l.Home); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(b.l.Root); err != nil {
		t.Fatal(err)
	}
	return b, filepath.Join(dir, "out")
}

func TestPrepareExportsEval(t *testing.T) {
	dir := t.TempDir()
	l := Layout{Home: filepath.Join(dir, "a b's"), Root: "/tmp/$root`x`"}
	out := filepath.Join(dir, `o"ut`)
	script := ExportLines(l, out) + `printf '%s\n' "$` + EnvHome + `" "$` + EnvRoot + `" "$` + EnvOut + `"`
	got, err := exec.Command("/bin/sh", "-c", script).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := l.Home + "\n" + l.Root + "\n" + out + "\n"
	if string(got) != want {
		t.Errorf("eval gave %q, want %q", got, want)
	}
}

func TestPrepareMakesFirstRunAndOut(t *testing.T) {
	b, out := prepareBed(t)
	b.real = []int{7, 9}
	if err := b.Prepare(out); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(b.l.Data(), "First Run"), out, b.l.homeMarker(), b.l.rootMarker()} {
		if !exists(path) {
			t.Errorf("no %s", path)
		}
	}
	info, err := os.Stat(b.l.Home)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("home mode = %04o", got)
	}
	data, err := os.ReadFile(b.l.realBefore())
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "7\n9\n" {
		t.Errorf("real-before = %q", data)
	}
}

func TestPrepareRootLength(t *testing.T) {
	base := gatetest.ShortDir(t)
	pad := func(n int) string {
		return filepath.Join(base, strings.Repeat("r", n-len(base)-1))
	}
	if root := pad(81); len(root) != 81 {
		t.Fatalf("root is %d bytes", len(root))
	}
	if err := checkRootLength(pad(81)); err != nil {
		t.Errorf("81 bytes: %v", err)
	}
	if err := checkRootLength(pad(82)); err == nil {
		t.Error("82 bytes passed")
	}

	b, out := prepareBed(t)
	b.l.Root = pad(82)
	if err := b.Prepare(out); err == nil {
		t.Fatal("Prepare took a long root")
	}
	if exists(b.l.Home) {
		t.Error("a refused Prepare made the home")
	}
}

func TestPrepareRootLengthKeepsEnv(t *testing.T) {
	t.Setenv(EnvRoot, "/before")
	if err := checkRootLength("/short"); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(EnvRoot); got != "/before" {
		t.Errorf("%s = %q", EnvRoot, got)
	}
}

func TestPrepareKeepsSetOut(t *testing.T) {
	t.Setenv(EnvOut, "/outside/out")
	o := PrepareOptions{}.Resolve()
	if o.Out != "/outside/out" {
		t.Errorf("Out = %q", o.Out)
	}
	if o = (PrepareOptions{Out: "/flag"}).Resolve(); o.Out != "/flag" {
		t.Errorf("Out = %q", o.Out)
	}
}

func TestPrepareDefaults(t *testing.T) {
	o := PrepareOptions{}.Resolve()
	for got, name := range map[string]string{o.Home: "home", o.Root: "root", o.Out: "out"} {
		if want := filepath.Join(baseDir(), name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestPrepareRefusesOutInsideHome(t *testing.T) {
	for _, in := range []string{"home", "root"} {
		b, out := prepareBed(t)
		bad := filepath.Join(filepath.Dir(out), in, "out")
		if err := b.Prepare(bad); err == nil {
			t.Errorf("out inside %s passed", in)
		}
	}
}

func TestPrepareRefusesOutInsideRepo(t *testing.T) {
	b, _ := prepareBed(t)
	if err := b.Prepare(filepath.Join(repoPath(t, "test"), "gate-out")); err == nil {
		t.Fatal("out inside the repository passed")
	}
	if exists(repoPath(t, "test/gate-out")) {
		t.Error("the folder was made")
	}
}

func TestPrepareRelativeOut(t *testing.T) {
	b, _ := prepareBed(t)
	if err := b.Prepare("out"); err == nil {
		t.Fatal("a relative out passed")
	}
}

func TestPrepareRefusesRealHome(t *testing.T) {
	b, out := prepareBed(t)
	real, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	b.l.Home = real
	if err := b.Prepare(out); err == nil {
		t.Fatal("Prepare took the real home")
	}
}

func TestPrepareRefusesUnmarkedHome(t *testing.T) {
	for _, name := range []string{"home", "root"} {
		b, out := prepareBed(t)
		file := filepath.Join(filepath.Dir(out), name, "keep")
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := b.Prepare(out); err == nil {
			t.Fatalf("an unmarked %s passed", name)
		}
		if !exists(file) {
			t.Errorf("the file in %s went away", name)
		}
	}
}

// The real pids must not hold a leftover of the old run.
func TestPrepareStopsLeftoverBeforeListing(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	setLock(t, b.l, 100)
	b.procs.onSignal = func(pid int, sig syscall.Signal) { b.procs.table[pid].dead = true }
	b.lister = func() ([]int, error) {
		if _, alive := b.procs.Info(100); alive {
			t.Error("the lister ran before the leftover stopped")
		}
		return nil, nil
	}
	if err := b.Prepare(filepath.Join(filepath.Dir(b.l.Home), "out")); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

func TestPrepareUnrecordedLiveLockRefuses(t *testing.T) {
	b := newFakeBed(t)
	b.procs.add(100, 1)
	setLock(t, b.l, 100)
	err := b.Prepare(filepath.Join(filepath.Dir(b.l.Home), "out"))
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(100)) {
		t.Fatalf("err = %v", err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
	if !exists(b.l.homeMarker()) {
		t.Error("the home moved")
	}
}

func TestPrepareMovesFailedHome(t *testing.T) {
	b := newFakeBed(t)
	dir := filepath.Dir(b.l.Home)
	evidence := filepath.Join(b.l.Gate(), "evidence")
	if err := os.WriteFile(evidence, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.Prepare(filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(dir, "failed-*", "home", gateDir, "evidence"))
	if err != nil || len(found) != 1 {
		t.Fatalf("moved evidence = %v, %v", found, err)
	}
	if roots, _ := filepath.Glob(filepath.Join(dir, "failed-*", "root")); len(roots) != 1 {
		t.Errorf("moved roots = %v", roots)
	}
	if exists(evidence) || !exists(b.l.homeMarker()) {
		t.Error("the new home is not clean")
	}

	// A second run in the same second needs a second folder.
	if err := b.Prepare(filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if dirs, _ := filepath.Glob(filepath.Join(dir, "failed-*")); len(dirs) != 2 {
		t.Errorf("failed folders = %v", dirs)
	}
}

// A live pid with no lock stays on record. Prepare must still finish, and the record
// goes aside with the old home.
func TestPrepareMovesKeptRecordAside(t *testing.T) {
	b := newFakeBed(t)
	dir := filepath.Dir(b.l.Home)
	b.addRecord(t, 100, 1)
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if err := b.Prepare(filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v, want none", b.procs.signals)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records of the new home = %+v", list)
	}
	moved, err := filepath.Glob(filepath.Join(dir, "failed-*", "home"))
	if err != nil || len(moved) != 1 {
		t.Fatalf("moved homes = %v, %v", moved, err)
	}
	list, err := ReadRecords(Layout{Home: moved[0]})
	if err != nil || len(list) != 1 || list[0].PID != 100 {
		t.Errorf("records of the old home = %+v, %v", list, err)
	}
}

func TestPrepareListerErrorFails(t *testing.T) {
	b, out := prepareBed(t)
	b.lister = func() ([]int, error) { return nil, errors.New("lister failed") }
	if err := b.Prepare(out); err == nil {
		t.Fatal("Prepare passed with a failed lister")
	}
	if exists(b.l.realBefore()) {
		t.Error("real-before was written")
	}
}

func TestShellQuote(t *testing.T) {
	for _, s := range []string{"", "plain", "a b", "it's", `"$HOME"`} {
		out, err := exec.Command("/bin/sh", "-c", "printf %s "+shellQuote(s)).Output()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, []byte(s)) {
			t.Errorf("%q came back as %q", s, out)
		}
	}
}
