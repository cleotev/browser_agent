//go:build lbatest

package scratch

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// noChrome is a path with no file. TestMain gives it to the harness, so a test that
// forgets its fake fails and cannot reach the real Chrome.
const noChrome = "/nonexistent/lba-gate-no-chrome"

var (
	fakeBin    string
	scratchBin string
)

func TestMain(m *testing.M) { os.Exit(testMain(m)) }

func testMain(m *testing.M) int {
	for name, value := range map[string]string{EnvChrome: noChrome, EnvUIDrive: noChrome + "-uidrive"} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	for _, name := range []string{EnvHome, EnvRoot, EnvOut, EnvDryRun, "CFFIXED_USER_HOME"} {
		os.Unsetenv(name)
	}
	dir, err := os.MkdirTemp("", "scratch-test-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if fakeBin, err = repo.Build(dir, "./test/gate/scratch/cmd/fakechrome", "lbatest"); err == nil {
		scratchBin, err = repo.Build(dir, "./test/gate/scratch/cmd/scratch", "lbatest")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// shortDir returns a temp folder short enough for the socket path limit.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func newLayout(t *testing.T) Layout {
	t.Helper()
	dir := shortDir(t)
	return Layout{Home: filepath.Join(dir, "home"), Root: filepath.Join(dir, "root")}
}

// markedLayout returns a layout in the state that prepare leaves.
func markedLayout(t *testing.T) Layout {
	t.Helper()
	l := newLayout(t)
	for _, dir := range []string{l.Gate(), l.Data(), l.Root} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeMarker(l.homeMarker()); err != nil {
		t.Fatal(err)
	}
	if err := writeMarker(l.rootMarker()); err != nil {
		t.Fatal(err)
	}
	return l
}

func setLock(t *testing.T, l Layout, pid int) {
	t.Helper()
	path := filepath.Join(l.Data(), singletonLock)
	os.Remove(path)
	if err := os.Symlink(fmt.Sprintf("host-%d", pid), path); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// fakeProc is one row of the fake process table.
type fakeProc struct {
	started int64
	dead    bool
}

type sent struct {
	pid int
	sig syscall.Signal
	at  time.Time
}

// fakeProcs is a process table with no real process.
type fakeProcs struct {
	table    map[int]*fakeProc
	signals  []sent
	clock    *fakeClock
	onSignal func(pid int, sig syscall.Signal)
}

func (p *fakeProcs) Info(pid int) (int64, bool) {
	row, ok := p.table[pid]
	if !ok {
		return 0, false
	}
	return row.started, !row.dead
}

func (p *fakeProcs) Signal(pid int, sig syscall.Signal) error {
	p.signals = append(p.signals, sent{pid, sig, p.clock.now})
	if _, ok := p.table[pid]; !ok {
		return syscall.ESRCH
	}
	if p.onSignal != nil {
		p.onSignal(pid, sig)
	}
	return nil
}

func (p *fakeProcs) add(pid int, started int64) { p.table[pid] = &fakeProc{started: started} }

// fakeClock moves only when the code sleeps.
type fakeClock struct {
	now    time.Time
	sleeps int
	onTick func(now time.Time)
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Sleep(d time.Duration) {
	c.sleeps++
	if c.sleeps > 1_000_000 {
		panic("fakeClock: the code under test does not end")
	}
	c.now = c.now.Add(d)
	if c.onTick != nil {
		c.onTick(c.now)
	}
}

// fakeHarness returns a harness with fake processes and a fake clock, on a marked
// layout. The Lister gives the pids in real.
type fakeBed struct {
	*Harness
	procs *fakeProcs
	clock *fakeClock
	real  []int
	log   *strings.Builder
}

func newFakeBed(t *testing.T) *fakeBed {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)}
	procs := &fakeProcs{table: map[int]*fakeProc{}, clock: clock}
	b := &fakeBed{procs: procs, clock: clock, log: &strings.Builder{}}
	b.Harness = &Harness{
		L:        markedLayout(t),
		Procs:    procs,
		Clock:    clock,
		Chrome:   noChrome,
		Self:     noChrome,
		LockWait: DefaultLockWait,
		StopWait: DefaultStopWait,
		Log:      b.log,
		Timing:   DefaultTiming,
	}
	b.Lister = func() ([]int, error) { return b.real, nil }
	return b
}

// addRecord adds a record for a live process of the table, spawned long ago.
func (b *fakeBed) addRecord(t *testing.T, pid int, started int64) Record {
	t.Helper()
	b.procs.add(pid, started)
	r := Record{PID: pid, Started: started, Owner: 1, OwnerStarted: 1, Kind: KindStart,
		Spawned: b.clock.now.Add(-time.Hour)}
	if err := addRecord(b.L, r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (b *fakeBed) records(t *testing.T) []Record {
	t.Helper()
	list, err := ReadRecords(b.L)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// realBed is a harness with the real process table, the fake Chrome, and the real
// watcher.
type realBed struct {
	*Harness
	log string
}

func newRealBed(t *testing.T, mode string) *realBed {
	t.Helper()
	l := markedLayout(t)
	logPath := filepath.Join(filepath.Dir(l.Home), "chrome.log")
	t.Setenv("FAKECHROME_MODE", mode)
	t.Setenv("FAKECHROME_LOG", logPath)
	t.Setenv("FAKECHROME_TTL", "30s")
	t.Setenv("FAKECHROME_LOCK_DELAY", "")
	h := New(l, fakeBin, testWriter{t})
	h.Self = scratchBin
	h.LockWait = 5 * time.Second
	h.StopWait = 3 * time.Second
	h.Lister = func() ([]int, error) { return nil, nil }
	h.Timing = Timing{Reply: 3 * time.Second, Ready: 3 * time.Second, Load: 3 * time.Second,
		Close: 3 * time.Second, Poll: 10 * time.Millisecond}
	t.Cleanup(func() {
		if err := h.stopSettled(everyRecord); err != nil {
			t.Logf("cleanup: %v", err)
		}
	})
	return &realBed{h, logPath}
}

// testWriter sends harness diagnostics to the test log. It must not outlive the
// test, and a realBed ends all its work in cleanup.
type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Helper()
	w.t.Log(strings.TrimSpace(string(p)))
	return len(p), nil
}

var _ io.Writer = testWriter{}

// chromeEntry is one line of the fake Chrome log.
type chromeEntry struct {
	Event  string            `json:"event"`
	PID    int               `json:"pid"`
	Argv   []string          `json:"argv"`
	Env    map[string]string `json:"env"`
	Method string            `json:"method"`
	Expr   string            `json:"expr"`
}

func readChromeLog(t *testing.T, path string) []chromeEntry {
	t.Helper()
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var list []chromeEntry
	in := bufio.NewScanner(f)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		var e chromeEntry
		if err := json.Unmarshal(in.Bytes(), &e); err != nil {
			t.Fatalf("log line %q: %v", in.Text(), err)
		}
		list = append(list, e)
	}
	return list
}

func cdpMethods(list []chromeEntry) []string {
	var methods []string
	for _, e := range list {
		if e.Event == "cdp" {
			methods = append(methods, e.Method)
		}
	}
	return methods
}

// startedPids returns the pid of each Chrome start in the log.
func startedPids(list []chromeEntry) []int {
	var pids []int
	for _, e := range list {
		if e.Event == "start" {
			pids = append(pids, e.PID)
		}
	}
	return pids
}

// waitDeadPid polls until a real pid is dead.
func waitDeadPid(t *testing.T, pid int, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		if _, alive := (RealProcs{}).Info(pid); !alive {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d is alive after %s", pid, limit)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// fakeDriver records calls. Guard follows the front value: 0 means every pid is
// front. moveAfter moves the front pid after that many keys.
type fakeDriver struct {
	mu        sync.Mutex
	calls     []string
	front     int
	guardErr  error
	moveAfter int
	keys      int
	grants    Grants
	checkErr  error
	onPress   func() error
}

func (d *fakeDriver) record(call string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, call)
}

func (d *fakeDriver) sendKey(call string) error {
	d.record(call)
	d.keys++
	if d.moveAfter > 0 && d.keys >= d.moveAfter {
		d.front = -1
	}
	return nil
}

func (d *fakeDriver) Check() (Grants, error) { return d.grants, d.checkErr }
func (d *fakeDriver) Activate(pid int) error { d.record("activate"); return nil }

func (d *fakeDriver) Guard(pid int) error {
	d.record("guard")
	if d.guardErr != nil {
		return d.guardErr
	}
	if d.front != 0 && d.front != pid {
		return ErrFocus
	}
	return nil
}

func (d *fakeDriver) Key(pid int, spec string) error  { return d.sendKey("key " + spec) }
func (d *fakeDriver) Type(pid int, text string) error { return d.sendKey("type " + text) }

func (d *fakeDriver) Press(pid int, role, name string) error {
	d.record("press " + role + " " + name)
	if d.onPress != nil {
		return d.onPress()
	}
	return nil
}

func (d *fakeDriver) keyCalls() []string {
	return slices.DeleteFunc(slices.Clone(d.calls), func(c string) bool {
		return !strings.HasPrefix(c, "key ") && !strings.HasPrefix(c, "type ")
	})
}
