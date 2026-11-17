//go:build lbatest

package scratch

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

const noChrome = gatetest.NoChrome

var (
	fakeBin    string
	scratchBin string
)

func TestMain(m *testing.M) {
	os.Exit(gatetest.Run(m, EnvChrome, EnvUIDrive, EnvPrefsHome,
		[]string{EnvHome, EnvRoot, EnvOut, EnvDryRun}, &fakeBin, &scratchBin))
}

func newLayout(t *testing.T) Layout {
	t.Helper()
	dir := gatetest.ShortDir(t)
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

func (p *fakeProcs) signal(pid int, sig syscall.Signal) error {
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
// layout. The lister gives the pids in real.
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
		l:        markedLayout(t),
		procs:    procs,
		clock:    clock,
		Chrome:   noChrome,
		self:     noChrome,
		LockWait: DefaultLockWait,
		StopWait: DefaultStopWait,
		log:      b.log,
		timing:   defaultTiming,
	}
	b.lister = func() ([]int, error) { return b.real, nil }
	return b
}

// addRecord adds a record for a live process of the table, spawned long ago.
func (b *fakeBed) addRecord(t *testing.T, pid int, started int64) Record {
	t.Helper()
	b.procs.add(pid, started)
	r := Record{PID: pid, Started: started, Owner: 1, OwnerStarted: 1, Kind: kindStart,
		Spawned: b.clock.now.Add(-time.Hour)}
	if err := addRecord(b.l, r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (b *fakeBed) records(t *testing.T) []Record {
	t.Helper()
	list, err := ReadRecords(b.l)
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
	h.self = scratchBin
	h.LockWait = 5 * time.Second
	h.StopWait = 3 * time.Second
	h.lister = func() ([]int, error) { return nil, nil }
	h.timing = timing{Reply: 3 * time.Second, Ready: 3 * time.Second, Load: 3 * time.Second,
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

func cdpMethods(list []gatetest.Entry) []string {
	var methods []string
	for _, e := range list {
		if e.Event == "cdp" {
			methods = append(methods, e.Method)
		}
	}
	return methods
}

// evaluates returns the Runtime.evaluate calls in a fake Chrome log.
func evaluates(list []gatetest.Entry) []gatetest.Entry {
	var calls []gatetest.Entry
	for _, e := range list {
		if e.Event == "cdp" && e.Method == "Runtime.evaluate" {
			calls = append(calls, e)
		}
	}
	return calls
}

// exprs returns the expression of each call.
func exprs(calls []gatetest.Entry) []string {
	var list []string
	for _, e := range calls {
		list = append(list, e.Expr)
	}
	return list
}

// nativeLog writes each body as the stub host logs it: a native frame for each message.
func nativeLog(bodies ...string) []byte {
	var data []byte
	for _, body := range bodies {
		data = proto.AppendNative(data, []byte(body))
	}
	return data
}

// checkChromeGone checks that the run started one Chrome and that it is dead.
func checkChromeGone(t *testing.T, b *realBed, list []gatetest.Entry) {
	t.Helper()
	pids := gatetest.StartedPids(list)
	if len(pids) != 1 {
		t.Fatalf("pids = %v", pids)
	}
	if _, alive := b.procs.Info(pids[0]); alive {
		t.Errorf("pid %d is alive", pids[0])
	}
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

// fakeDriver records calls. With listFn set, list returns its text, for the bar
// study.
type fakeDriver struct {
	mu        sync.Mutex
	calls     []string
	onPress   func() error
	onPressAt func(index int) error
	shotErr   error
	listErr   error
	listFn    func() string
}

func (d *fakeDriver) record(call string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, call)
}

func (d *fakeDriver) press(pid int, role, name string) error {
	d.record("press " + role + " " + name)
	if d.onPress != nil {
		return d.onPress()
	}
	return nil
}

func (d *fakeDriver) list(pid int) (string, error) {
	d.record(fmt.Sprintf("list %d", pid))
	if d.listErr != nil {
		return "", d.listErr
	}
	if d.listFn != nil {
		return d.listFn(), nil
	}
	return "the list\n", nil
}

func (d *fakeDriver) pressAt(pid int, role, name string, index int) error {
	d.record(fmt.Sprintf("pressAt %d %s %s %d", pid, role, name, index))
	if d.onPressAt != nil {
		return d.onPressAt(index)
	}
	return nil
}

func (d *fakeDriver) windows(pid int) (string, error) {
	d.record(fmt.Sprintf("windows %d", pid))
	return "the windows\n", nil
}

func (d *fakeDriver) shot(pid int, png string) error {
	d.record(fmt.Sprintf("shot %d", pid))
	if d.shotErr != nil {
		return d.shotErr
	}
	return os.WriteFile(png, []byte("image"), 0o600)
}
