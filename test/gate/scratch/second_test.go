//go:build lbatest

package scratch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

const handoffLine = "Opening in existing browser session.\n"

// stayLimit gives a child the time to reach what the test needs, such as a signal
// handler, before the limit stops it. A busy test run needs this margin.
const stayLimit = time.Second

// secondBed is a realBed with a recorded Chrome that holds the lock. The next spawn
// runs in the mode of the caller.
func secondBed(t *testing.T, mode string) (*realBed, int) {
	t.Helper()
	b := newRealBed(t, "ok")
	pid, err := b.Start(DefaultProfile, os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKECHROME_MODE", mode)
	return b, pid
}

// wantSpawns fails unless the fake log has this many starts.
func wantSpawns(t *testing.T, b *realBed, n int) {
	t.Helper()
	if pids := gatetest.StartedPids(gatetest.ReadLog(t, b.log)); len(pids) != n {
		t.Errorf("%d starts in the log, want %d: %v", len(pids), n, pids)
	}
}

// wantHolderUntouched fails unless the recorded Chrome lives, holds the lock, and is
// the only record.
func wantHolderUntouched(t *testing.T, b *realBed, pid int) {
	t.Helper()
	if _, alive := (RealProcs{}).Info(pid); !alive {
		t.Errorf("the recorded pid %d died", pid)
	}
	if got, ok := ReadLock(b.l.Data()); !ok || got != pid {
		t.Errorf("lock names %d (%t), want %d", got, ok, pid)
	}
	if list, err := ReadRecords(b.l); err != nil || len(list) != 1 || list[0].PID != pid {
		t.Errorf("records = %+v, %v", list, err)
	}
}

func TestSecondRunsWithScratchEnv(t *testing.T) {
	b, pid := secondBed(t, "handoff")
	t.Setenv("CFFIXED_USER_HOME", "/stale")
	t.Setenv(EnvRoot, "/stale")
	r, err := b.Second("Profile 1", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if r.ExitCode != 7 || r.Signal != "" || r.Output != handoffLine || r.Stayed || !r.LockKept {
		t.Errorf("result %+v", r)
	}
	list := gatetest.ReadLog(t, b.log)
	if len(list) != 2 {
		t.Fatalf("log = %+v", list)
	}
	if want := []string{"--profile-directory=Profile 1"}; !slices.Equal(list[1].Argv, want) {
		t.Errorf("argv = %q, want %q", list[1].Argv, want)
	}
	want := map[string]string{"CFFIXED_USER_HOME": b.l.Home, EnvHome: b.l.Home, EnvRoot: b.l.Root}
	for name, value := range want {
		if got := list[1].Env[name]; got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	wantHolderUntouched(t, b, pid)
}

func TestSecondRefusesNoLock(t *testing.T) {
	t.Run("no lock", func(t *testing.T) {
		b := newRealBed(t, "handoff")
		if _, err := b.Second(DefaultProfile, time.Second); err == nil || !strings.Contains(err.Error(), "no live scratch lock") {
			t.Errorf("err = %v", err)
		}
		wantSpawns(t, b, 0)
	})
	t.Run("stale lock", func(t *testing.T) {
		b := newRealBed(t, "handoff")
		setLock(t, b.l, 2147483646)
		if _, err := b.Second(DefaultProfile, time.Second); err == nil || !strings.Contains(err.Error(), "no live scratch lock") {
			t.Errorf("err = %v", err)
		}
		wantSpawns(t, b, 0)
	})
}

// holderWithRecord runs a Chrome that holds the lock, with the record that write
// makes of it, and returns the bed. No harness call starts it, so a cleanup of its
// own stops it: a record with a wrong start time gets no signal.
func holderWithRecord(t *testing.T, write func(pid int, started int64) []Record) *realBed {
	t.Helper()
	b := newRealBed(t, "ok")
	cmd := exec.Command(fakeBin, "--profile-directory=Default")
	cmd.Env = b.chromeEnv()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go cmd.Wait()
	t.Cleanup(func() { cmd.Process.Kill() })
	pid := cmd.Process.Pid
	if !b.waitUntil(5*time.Second, func() bool { return b.lockNames(pid) }) {
		t.Fatal("no lock")
	}
	started, alive := b.procs.Info(pid)
	if !alive {
		t.Fatal("the fake Chrome died")
	}
	if err := updateRecords(b.l, func([]Record) []Record { return write(pid, started) }); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKECHROME_MODE", "handoff")
	return b
}

// A Chrome that browser_launch started counts, once adopt has recorded it.
func TestSecondAcceptsAdopted(t *testing.T) {
	b := holderWithRecord(t, func(pid int, started int64) []Record {
		return []Record{{PID: pid, Started: started, Kind: KindAdopt}}
	})
	if r, err := b.Second(DefaultProfile, 5*time.Second); err != nil || r.ExitCode != 7 {
		t.Errorf("result %+v, %v", r, err)
	}
}

func TestSecondRefusesUnrecordedHolder(t *testing.T) {
	for _, tt := range []struct {
		name  string
		write func(pid int, started int64) []Record
		want  string
	}{
		{"no record", func(int, int64) []Record { return nil }, "no record names it"},
		{"another pid", func(pid int, started int64) []Record {
			return []Record{{PID: pid + 1, Started: started, Kind: kindStart}}
		}, "no record names it"},
		{"another start time", func(pid int, started int64) []Record {
			return []Record{{PID: pid, Started: started - 1, Kind: kindStart}}
		}, "no record names it"},
		{"a flagged debug Chrome", func(pid int, started int64) []Record {
			return []Record{{PID: pid, Started: started, Kind: kindDebug}}
		}, "shows nothing about"},
		{"a flagged setup Chrome", func(pid int, started int64) []Record {
			return []Record{{PID: pid, Started: started, Kind: kindSetup}}
		}, "shows nothing about"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := holderWithRecord(t, tt.write)
			_, err := b.Second(DefaultProfile, time.Second)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
			wantSpawns(t, b, 1)
		})
	}
}

func TestSecondRefusesCorruptRecords(t *testing.T) {
	b, _ := secondBed(t, "handoff")
	good, err := os.ReadFile(b.l.recordPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.l.recordPath(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Second(DefaultProfile, time.Second); !errors.Is(err, errCorruptRecords) {
		t.Errorf("err = %v", err)
	}
	wantSpawns(t, b, 1)
	if err := os.WriteFile(b.l.recordPath(), good, 0o600); err != nil { // For the cleanup.
		t.Fatal(err)
	}
}

func TestSecondRefusesBadProfile(t *testing.T) {
	b, pid := secondBed(t, "handoff")
	for _, profile := range []string{"a/b", "/abs", ".", ".."} {
		if _, err := b.Second(profile, time.Second); err == nil || !strings.Contains(err.Error(), "not a folder name") {
			t.Errorf("profile %q: err = %v", profile, err)
		}
	}
	wantSpawns(t, b, 1)
	wantHolderUntouched(t, b, pid)
}

func TestSecondRefusesUnprepared(t *testing.T) {
	t.Run("no folders", func(t *testing.T) {
		b := newRealBed(t, "handoff")
		h := New(newLayout(t), fakeBin, testWriter{t})
		if _, err := h.Second(DefaultProfile, time.Second); !errors.Is(err, errNoChromeEnv) {
			t.Errorf("err = %v", err)
		}
		wantSpawns(t, b, 0)
	})
	for name, marker := range map[string]func(Layout) string{
		"no home marker": Layout.homeMarker,
		"no root marker": Layout.rootMarker,
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := secondBed(t, "handoff")
			path := marker(b.l)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if _, err := b.Second(DefaultProfile, time.Second); !errors.Is(err, errNoChromeEnv) {
				t.Errorf("err = %v", err)
			}
			wantSpawns(t, b, 1)
			if err := writeMarker(path); err != nil { // For the cleanup.
				t.Fatal(err)
			}
		})
	}
}

func TestSecondMissingChrome(t *testing.T) {
	b, pid := secondBed(t, "handoff")
	b.Chrome = noChrome
	if _, err := b.Second(DefaultProfile, time.Second); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v", err)
	}
	wantHolderUntouched(t, b, pid)
}

// The fake has no lock in the mode nolock, and it exits at SIGTERM. Only the child
// goes: the recorded Chrome stays and keeps the lock.
func TestSecondStayedGetsStopped(t *testing.T) {
	b, pid := secondBed(t, "nolock")
	r, err := b.Second(DefaultProfile, stayLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Stayed || !r.LockKept {
		t.Errorf("result %+v", r)
	}
	if r.MS < stayLimit.Milliseconds() {
		t.Errorf("ended after %d ms, before the limit", r.MS)
	}
	list := gatetest.ReadLog(t, b.log)
	if pids := gatetest.StartedPids(list); len(pids) != 2 || !slices.ContainsFunc(list, func(e gatetest.Entry) bool {
		return e.Event == "sigterm" && e.PID == pids[1]
	}) {
		t.Errorf("no SIGTERM for the child: %+v", list)
	} else {
		waitDeadPid(t, pids[1], 5*time.Second)
	}
	wantHolderUntouched(t, b, pid)
}

// writeChrome writes a shell stand-in. The modes of the fake Chrome all take the lock
// or leave at SIGTERM, and these tests need a process that does neither.
func writeChrome(t *testing.T, body string) (path, pidFile string) {
	t.Helper()
	dir := t.TempDir()
	pidFile = filepath.Join(dir, "pid")
	path = filepath.Join(dir, "chrome")
	text := fmt.Sprintf("#!/bin/sh\necho $$ > '%s'\n%s\n", pidFile, body)
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	return path, pidFile
}

func TestSecondIgnoresTermGetsKilled(t *testing.T) {
	b, pid := secondBed(t, "handoff")
	var pidFile string
	b.Chrome, pidFile = writeChrome(t, "trap '' TERM\nexec /bin/sleep 30")
	b.StopWait = 200 * time.Millisecond
	r, err := b.Second(DefaultProfile, stayLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Stayed || r.ExitCode != -1 || r.Signal != "killed" || !r.LockKept {
		t.Errorf("result %+v", r)
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	waitDeadPid(t, child, 5*time.Second)
	wantHolderUntouched(t, b, pid)
}

// A helper that keeps the pipe must not read as a Chrome that stayed, and must not
// hold the call open.
func TestSecondHelperHoldsOutput(t *testing.T) {
	b, pid := secondBed(t, "handoff")
	b.Chrome, _ = writeChrome(t, "echo first\n/bin/sleep 3 &\nexit 3")
	b.StopWait = 200 * time.Millisecond
	begin := time.Now()
	r, err := b.Second(DefaultProfile, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if r.ExitCode != 3 || r.Stayed || r.Output != "first\n" || !r.LockKept {
		t.Errorf("result %+v", r)
	}
	if got := time.Since(begin); got > 2*time.Second {
		t.Errorf("Second took %s", got)
	}
	wantHolderUntouched(t, b, pid)
}

func TestSecondLockKept(t *testing.T) {
	t.Run("the lock stays", func(t *testing.T) {
		b, _ := secondBed(t, "handoff")
		if r, err := b.Second(DefaultProfile, 5*time.Second); err != nil || !r.LockKept {
			t.Errorf("result %+v, %v", r, err)
		}
	})
	// In the mode ok the child takes over the lock and removes it at SIGTERM.
	t.Run("the child took the lock", func(t *testing.T) {
		b, pid := secondBed(t, "ok")
		r, err := b.Second(DefaultProfile, stayLimit)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Stayed || r.LockKept {
			t.Errorf("result %+v", r)
		}
		setLock(t, b.l, pid) // So the cleanup can stop the recorded Chrome.
	})
}
