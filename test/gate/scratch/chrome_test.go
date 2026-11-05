//go:build lbatest

package scratch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

// TestMain points the default Chrome at a path with no file. This holds it to that.
func TestSpawnNeverUsesRealChrome(t *testing.T) {
	if got := ChromePath(); got != noChrome {
		t.Fatalf("ChromePath = %q, want %q", got, noChrome)
	}
	b := newRealBed(t, "ok")
	b.Chrome = ChromePath()
	pid, err := b.Start(DefaultProfile, os.Getpid())
	if err == nil {
		t.Fatalf("Start = %d, want an error", pid)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v", err)
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
	}
}

func TestLogHasOnePrefix(t *testing.T) {
	b := newFakeBed(t)
	b.logf("%v", errors.New("scratch: no reply"))
	b.logf("note: %s", "scratch: stays")
	if want := "scratch: no reply\nscratch: note: scratch: stays\n"; b.log.String() != want {
		t.Errorf("log = %q, want %q", b.log.String(), want)
	}
}

func TestStartArgvExact(t *testing.T) {
	b := newRealBed(t, "ok")
	pid, err := b.Start("Profile 2", os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	list := gatetest.ReadLog(t, b.log)
	if len(list) != 1 || list[0].PID != pid {
		t.Fatalf("log = %+v", list)
	}
	if want := []string{"--profile-directory=Profile 2"}; !slices.Equal(list[0].Argv, want) {
		t.Errorf("argv = %q, want %q", list[0].Argv, want)
	}
}

func TestStartEnvHasHomeAndRoot(t *testing.T) {
	b := newRealBed(t, "ok")
	t.Setenv("CFFIXED_USER_HOME", "/stale")
	t.Setenv(EnvRoot, "/stale")
	if _, err := b.Start(DefaultProfile, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	env := gatetest.ReadLog(t, b.log)[0].Env
	want := map[string]string{"CFFIXED_USER_HOME": b.l.Home, EnvHome: b.l.Home, EnvRoot: b.l.Root}
	for name, value := range want {
		if env[name] != value {
			t.Errorf("%s = %q, want %q", name, env[name], value)
		}
	}
}

func TestStartRecordsPidAndWatcher(t *testing.T) {
	b := newRealBed(t, "ok")
	pid, err := b.Start(DefaultProfile, os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	list, err := ReadRecords(b.l)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].PID != pid || list[0].Kind != kindStart || list[0].Owner != os.Getpid() {
		t.Fatalf("records = %+v", list)
	}
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	waitDeadPid(t, pid, 5*time.Second)
}

func TestStartStaleLockDoesNotCount(t *testing.T) {
	b := newRealBed(t, "stale-lock")
	b.LockWait = 300 * time.Millisecond
	if pid, err := b.Start(DefaultProfile, os.Getpid()); err == nil {
		t.Fatalf("Start = %d, want an error", pid)
	}
	pids := gatetest.StartedPids(gatetest.ReadLog(t, b.log))
	if len(pids) != 1 {
		t.Fatalf("pids = %v", pids)
	}
	waitDeadPid(t, pids[0], 5*time.Second)
}

func TestStartLockDeadlineBoundary(t *testing.T) {
	t.Run("lock in time", func(t *testing.T) {
		b := newRealBed(t, "ok")
		t.Setenv("FAKECHROME_LOCK_DELAY", "200ms")
		b.LockWait = 5 * time.Second
		if _, err := b.Start(DefaultProfile, os.Getpid()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("lock too late", func(t *testing.T) {
		b := newRealBed(t, "ok")
		t.Setenv("FAKECHROME_LOCK_DELAY", "10s")
		b.LockWait = 300 * time.Millisecond
		begin := time.Now()
		_, err := b.Start(DefaultProfile, os.Getpid())
		if err == nil || !strings.Contains(err.Error(), "no scratch lock") {
			t.Fatalf("err = %v", err)
		}
		if got := time.Since(begin); got < b.LockWait {
			t.Errorf("Start gave up after %s", got)
		}
		if list, err := ReadRecords(b.l); err != nil || len(list) != 0 {
			t.Errorf("records = %+v, %v", list, err)
		}
	})
}

func TestStartNoLockStopsChild(t *testing.T) {
	b := newRealBed(t, "nolock")
	b.LockWait = 200 * time.Millisecond
	if pid, err := b.Start(DefaultProfile, os.Getpid()); err == nil {
		t.Fatalf("Start = %d, want an error", pid)
	}
	list := gatetest.ReadLog(t, b.log)
	pids := gatetest.StartedPids(list)
	if len(pids) != 1 {
		t.Fatalf("pids = %v", pids)
	}
	if _, alive := b.procs.Info(pids[0]); alive {
		t.Errorf("pid %d is alive", pids[0])
	}
	if !slices.ContainsFunc(list, func(e gatetest.Entry) bool { return e.Event == "sigterm" }) {
		t.Errorf("no SIGTERM in the log: %+v", list)
	}
}

func TestStartChildExitsEarly(t *testing.T) {
	b := newRealBed(t, "exit-early")
	begin := time.Now()
	_, err := b.Start(DefaultProfile, os.Getpid())
	if err == nil || !strings.Contains(err.Error(), "CFFIXED_USER_HOME") {
		t.Fatalf("err = %v", err)
	}
	if got := time.Since(begin); got >= b.LockWait {
		t.Errorf("Start waited %s", got)
	}
	if list, err := ReadRecords(b.l); err != nil || len(list) != 0 {
		t.Errorf("records = %+v, %v", list, err)
	}
}

func TestStartRefusesLiveLock(t *testing.T) {
	b := newRealBed(t, "ok")
	setLock(t, b.l, os.Getpid())
	_, err := b.Start(DefaultProfile, os.Getpid())
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(os.Getpid())) {
		t.Fatalf("err = %v, want one that names the pid", err)
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
	}
}

func TestStartStopsDeadOwnerLeftover(t *testing.T) {
	b := newRealBed(t, "ignore-term") // Only SIGKILL ends it, and only a leftover pass sends one.
	b.StopWait = 200 * time.Millisecond
	old := exec.Command(fakeBin, "--profile-directory=Default")
	old.Env = b.chromeEnv()
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		old.Wait()
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if pid, ok := ReadLock(b.l.Data()); ok && pid == old.Process.Pid {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no lock from the old Chrome")
		}
		time.Sleep(5 * time.Millisecond)
	}
	started, _ := b.procs.Info(old.Process.Pid)
	r := Record{PID: old.Process.Pid, Started: started, Owner: 2147483646, Kind: kindStart, Spawned: time.Now()}
	if err := addRecord(b.l, r); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKECHROME_MODE", "ok")
	if _, err := b.Start(DefaultProfile, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the leftover is alive")
	}
}

// seenProcs is the real process table, and it keeps the pids that the harness asks
// about.
type seenProcs struct {
	RealProcs
	seen []int
}

func (p *seenProcs) Info(pid int) (int64, bool) {
	p.seen = append(p.seen, pid)
	return p.RealProcs.Info(pid)
}

// The stop comes at once, so the child can die before it writes its log line. The
// pid must come from the harness.
func TestStartWatcherSpawnFailureStopsChild(t *testing.T) {
	b := newRealBed(t, "ok")
	b.self = noChrome
	procs := &seenProcs{}
	b.procs = procs
	if pid, err := b.Start(DefaultProfile, os.Getpid()); err == nil {
		t.Fatalf("Start = %d, want an error", pid)
	}
	if len(procs.seen) == 0 || procs.seen[0] == os.Getpid() {
		t.Fatalf("pids asked about = %v, want the child first", procs.seen)
	}
	if _, alive := (RealProcs{}).Info(procs.seen[0]); alive {
		t.Errorf("pid %d is alive", procs.seen[0])
	}
	if list, err := ReadRecords(b.l); err != nil || len(list) != 0 {
		t.Errorf("records = %+v, %v", list, err)
	}
}

// A grandchild that holds stdout would block $(scratch start) for its whole life.
func TestChromeHoldsNoStdio(t *testing.T) {
	b := newRealBed(t, "ok")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c",
		`pid=$("$SCRATCH" start --owner $$) || exit 1; echo "$pid"; kill -9 $$`)
	cmd.Env = append(b.chromeEnv(), "SCRATCH="+scratchBin, EnvChrome+"="+fakeBin)
	out, _ := cmd.Output() // The shell ends by the signal, with its output written.
	if ctx.Err() != nil {
		t.Fatal("$(scratch start) did not return")
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("output %q: %v", out, err)
	}
	waitDeadPid(t, pid, 5*time.Second)
}

// A stale lock names a pid that a later process reuses. That process did not write
// the lock, so it gets no record and so no signal.
func TestLockOfReusedPidIsNotLive(t *testing.T) {
	b := newFakeBed(t)
	setLock(t, b.l, 100)
	b.procs.add(100, time.Now().Add(time.Hour).UnixMicro())
	if pid, err := b.LockPID(); err == nil {
		t.Errorf("LockPID = %d", pid)
	}
	if pid, err := b.Adopt(os.Getpid()); err == nil {
		t.Errorf("Adopt = %d", pid)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v", list)
	}
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Errorf("signals = %+v", b.procs.signals)
	}
}

// The two lock rules differ on a stale lock that names a reused pid. That process
// did not write the lock, so it gets no record, but start still refuses to run beside
// it, and it gets no signal.
func TestStartRefusesLockOfReusedPid(t *testing.T) {
	b := newFakeBed(t)
	setLock(t, b.l, 100)
	b.procs.add(100, time.Now().Add(time.Hour).UnixMicro())
	if pid, err := b.LockPID(); err == nil {
		t.Fatalf("LockPID = %d", pid)
	}
	// noChrome would end a start at the spawn, so this error came before it.
	_, err := b.Start(DefaultProfile, os.Getpid())
	if err == nil || !strings.Contains(err.Error(), "the lock names live pid 100") {
		t.Fatalf("err = %v", err)
	}
	if len(b.procs.signals) != 0 {
		t.Errorf("signals = %+v", b.procs.signals)
	}
}

func TestLaunchRefusesFolderWithoutMarker(t *testing.T) {
	for _, name := range []string{"home", "root"} {
		t.Run(name, func(t *testing.T) {
			b := newRealBed(t, "ok")
			marker := b.l.homeMarker()
			if name == "root" {
				marker = b.l.rootMarker()
			}
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			_, err := b.Start(DefaultProfile, os.Getpid())
			if !errors.Is(err, errNoChromeEnv) {
				t.Fatalf("err = %v", err)
			}
			if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
				t.Errorf("a Chrome ran: %+v", list)
			}
		})
	}
}

func TestProfileMustBeOneFolderName(t *testing.T) {
	for _, profile := range []string{"..", ".", "../..", "a/b", "/Users/x/Default", "../../../x"} {
		b := newRealBed(t, "ok")
		if _, err := b.Start(profile, os.Getpid()); err == nil {
			t.Errorf("Start with profile %q passed", profile)
		}
		if _, err := b.openPipe(kindDebug, profile, os.Getpid()); err == nil {
			t.Errorf("openPipe with profile %q passed", profile)
		}
		if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
			t.Errorf("a Chrome ran: %+v", list)
		}
	}
	for _, profile := range []string{"", "Default", "Profile 1", "a..b"} {
		if err := checkProfile(profile); err != nil {
			t.Errorf("profile %q: %v", profile, err)
		}
	}
}

// A pending leftover could take the lock from the new Chrome, so start waits.
func TestStartWaitsForPendingLeftover(t *testing.T) {
	b := newFakeBed(t)
	b.procs.add(100, 1)
	r := Record{PID: 100, Started: 1, Owner: 2147483646, Kind: kindStart, Spawned: b.clock.now}
	if err := addRecord(b.l, r); err != nil {
		t.Fatal(err)
	}
	b.procs.onSignal = func(pid int, sig syscall.Signal) { b.procs.table[pid].dead = true }
	b.clock.onTick = func(time.Time) {
		if b.clock.sleeps == 2 {
			setLock(t, b.l, 100)
		}
	}
	// noChrome ends the start at the spawn, after the leftover rule.
	if _, err := b.Start(DefaultProfile, os.Getpid()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
	if len(b.procs.signals) != 1 || b.procs.signals[0].pid != 100 {
		t.Errorf("signals = %+v", b.procs.signals)
	}
}

func TestAdoptKeepsKnownRecord(t *testing.T) {
	b := newRealBed(t, "ok")
	pid, err := b.Start(DefaultProfile, os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Adopt(os.Getpid())
	if err != nil || got != pid {
		t.Fatalf("Adopt = %d, %v", got, err)
	}
	list, err := ReadRecords(b.l)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Kind != kindStart {
		t.Errorf("records = %+v", list)
	}
}
