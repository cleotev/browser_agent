//go:build lbatest

package scratch

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStopSignalsOnlyRecordedPid(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	b.procs.add(200, 2) // Not recorded.
	setLock(t, b.L, 100)
	b.procs.onSignal = func(pid int, sig syscall.Signal) { b.procs.table[pid].dead = true }
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 || b.procs.signals[0].pid != 100 || b.procs.signals[0].sig != syscall.SIGTERM {
		t.Fatalf("signals = %+v, want one SIGTERM to 100", b.procs.signals)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v", list)
	}
}

func TestLeftoverNoLockNoSignal(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v, want none", b.procs.signals)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v, want the record dropped", list)
	}
}

func TestStopLockNamesAnotherPidNoSignal(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	b.procs.add(200, 2)
	setLock(t, b.L, 200)
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v, want none", b.procs.signals)
	}
}

func TestStopPidReusedNoSignal(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	b.procs.table[100].started = 2 // Another process took the pid.
	setLock(t, b.L, 100)
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v, want none", b.procs.signals)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v", list)
	}
}

func TestStopStaleLockDeadPid(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	b.procs.table[100].dead = true
	setLock(t, b.L, 100)
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v, want none", b.procs.signals)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v", list)
	}
}

func TestStopTermThenKillAtDeadline(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	setLock(t, b.L, 100)
	b.procs.onSignal = func(pid int, sig syscall.Signal) {
		if sig == syscall.SIGKILL {
			b.procs.table[pid].dead = true
		}
	}
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	s := b.procs.signals
	if len(s) != 2 || s[0].sig != syscall.SIGTERM || s[1].sig != syscall.SIGKILL {
		t.Fatalf("signals = %+v", s)
	}
	if got := s[1].at.Sub(s[0].at); got != DefaultStopWait {
		t.Errorf("KILL came %s after TERM, want %s", got, DefaultStopWait)
	}
}

func TestStopNoKillBeforeDeadline(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	setLock(t, b.L, 100)
	dieAt := b.clock.now.Add(DefaultStopWait - 100*time.Millisecond)
	b.clock.onTick = func(now time.Time) {
		if !now.Before(dieAt) {
			b.procs.table[100].dead = true
		}
	}
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v, want only SIGTERM", b.procs.signals)
	}
}

func TestStopAliveAfterKillIsError(t *testing.T) {
	b := newFakeBed(t)
	b.addRecord(t, 100, 1)
	setLock(t, b.L, 100)
	if err := b.Stop(false); err == nil {
		t.Fatal("Stop passed with a live pid")
	}
	if list := b.records(t); len(list) != 1 {
		t.Errorf("records = %+v, want the record kept", list)
	}
}

// Chrome removes its lock during a SIGTERM exit, so SIGKILL cannot need the lock.
func TestStopSigkillChecksIdentityNotLock(t *testing.T) {
	t.Run("lock gone, same process", func(t *testing.T) {
		b := newFakeBed(t)
		b.addRecord(t, 100, 1)
		setLock(t, b.L, 100)
		b.procs.onSignal = func(pid int, sig syscall.Signal) {
			if sig == syscall.SIGTERM {
				os.Remove(b.L.Data() + "/" + singletonLock)
				return
			}
			b.procs.table[pid].dead = true
		}
		if err := b.Stop(false); err != nil {
			t.Fatal(err)
		}
		if n := len(b.procs.signals); n != 2 || b.procs.signals[1].sig != syscall.SIGKILL {
			t.Fatalf("signals = %+v", b.procs.signals)
		}
	})
	t.Run("pid reused", func(t *testing.T) {
		b := newFakeBed(t)
		b.addRecord(t, 100, 1)
		setLock(t, b.L, 100)
		b.procs.onSignal = func(pid int, sig syscall.Signal) { b.procs.table[pid].started = 2 }
		if err := b.Stop(false); err != nil {
			t.Fatal(err)
		}
		if n := len(b.procs.signals); n != 1 {
			t.Fatalf("signals = %+v, want only SIGTERM", b.procs.signals)
		}
	})
}

func TestStopPendingKeptBeforeDeadline(t *testing.T) {
	b := newFakeBed(t)
	r := b.addRecord(t, 100, 1)
	if err := UpdateRecords(b.L, func([]Record) []Record {
		r.Spawned = b.clock.now.Add(-DefaultLockWait + time.Second)
		return []Record{r}
	}); err != nil {
		t.Fatal(err)
	}
	kept, err := b.stopRecords(everyRecord)
	if err != nil {
		t.Fatal(err)
	}
	if kept != 1 || len(b.records(t)) != 1 {
		t.Fatalf("kept = %d, records = %+v", kept, b.records(t))
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

func TestStopPendingDroppedAfterDeadline(t *testing.T) {
	b := newFakeBed(t)
	r := b.addRecord(t, 100, 1)
	if err := UpdateRecords(b.L, func([]Record) []Record {
		r.Spawned = b.clock.now.Add(-DefaultLockWait)
		return []Record{r}
	}); err != nil {
		t.Fatal(err)
	}
	kept, err := b.stopRecords(everyRecord)
	if err != nil {
		t.Fatal(err)
	}
	if kept != 0 || len(b.records(t)) != 0 {
		t.Fatalf("kept = %d, records = %+v", kept, b.records(t))
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

// Stop waits out a pending record, so a lock that comes late still gets a signal.
func TestStopPendingLockArrives(t *testing.T) {
	b := newFakeBed(t)
	r := b.addRecord(t, 100, 1)
	if err := UpdateRecords(b.L, func([]Record) []Record {
		r.Spawned = b.clock.now
		return []Record{r}
	}); err != nil {
		t.Fatal(err)
	}
	lockAt := b.clock.now.Add(2 * time.Second)
	b.clock.onTick = func(now time.Time) {
		if !now.Before(lockAt) {
			setLock(t, b.L, 100)
			b.clock.onTick = nil
		}
	}
	b.procs.onSignal = func(pid int, sig syscall.Signal) { b.procs.table[pid].dead = true }
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

func TestStopNoRecordsIsOK(t *testing.T) {
	b := newFakeBed(t)
	for range 2 {
		if err := b.Stop(false); err != nil {
			t.Fatal(err)
		}
	}
}

func writeBefore(t *testing.T, b *fakeBed, pids ...int) {
	t.Helper()
	if err := writePids(b.L.RealBefore(), pids); err != nil {
		t.Fatal(err)
	}
}

func TestStopPassSubsetAndNewPid(t *testing.T) {
	b := newFakeBed(t)
	writeBefore(t, b, 1, 2)
	b.real = []int{1, 2, 3}
	if err := b.Stop(true); err != nil {
		t.Fatal(err)
	}
	if exists(b.L.Home) || exists(b.L.Root) {
		t.Error("a pass kept the home or the root")
	}
	if !strings.Contains(b.log.String(), "[3]") {
		t.Errorf("no note of the new pid in %q", b.log.String())
	}
	if err := b.Stop(true); err != nil {
		t.Errorf("a second pass: %v", err)
	}
}

func TestStopPassVanishedRealPidKeepsHome(t *testing.T) {
	b := newFakeBed(t)
	writeBefore(t, b, 1, 2)
	b.real = []int{1}
	err := b.Stop(true)
	if err == nil || !strings.Contains(err.Error(), "[2]") {
		t.Fatalf("err = %v, want one that names pid 2", err)
	}
	if !exists(b.L.homeMarker()) || !exists(b.L.Root) {
		t.Error("a failed pass removed something")
	}
}

func TestStopPassNoBeforeFileFails(t *testing.T) {
	b := newFakeBed(t)
	if err := b.Stop(true); err == nil {
		t.Fatal("a pass with no list worked")
	}
	if !exists(b.L.homeMarker()) {
		t.Error("the home was removed")
	}
}

func TestStopPassListerErrorFails(t *testing.T) {
	b := newFakeBed(t)
	writeBefore(t, b, 1)
	b.Lister = func() ([]int, error) { return nil, errors.New("lister failed") }
	if err := b.Stop(true); err == nil {
		t.Fatal("a pass with a failed lister worked")
	}
	if !exists(b.L.homeMarker()) {
		t.Error("the home was removed")
	}
}

func TestStopPassRefusesUnmarkedHome(t *testing.T) {
	b := newFakeBed(t)
	writeBefore(t, b)
	if err := os.Remove(b.L.homeMarker()); err != nil {
		t.Fatal(err)
	}
	if err := b.Stop(true); err == nil {
		t.Fatal("a pass removed an unmarked home")
	}
	if !exists(b.L.Gate()) {
		t.Error("the home was removed")
	}
}

// A live Chrome that stop left alone must not read as a pass, and its home is the
// evidence.
func TestStopPassLiveUnlockedPidKeepsHome(t *testing.T) {
	b := newFakeBed(t)
	writeBefore(t, b)
	b.addRecord(t, 100, 1)
	if err := b.Stop(true); err == nil || !strings.Contains(err.Error(), "100") {
		t.Fatalf("err = %v, want a failure that names the pid", err)
	}
	if len(b.procs.signals) != 0 {
		t.Errorf("signals = %+v, want none", b.procs.signals)
	}
	if !exists(b.L.Gate()) {
		t.Error("the home was removed")
	}
}

func TestStopPassKeepsUnmarkedRoot(t *testing.T) {
	b := newFakeBed(t)
	writeBefore(t, b)
	if err := os.Remove(b.L.rootMarker()); err != nil {
		t.Fatal(err)
	}
	if err := b.Stop(true); err != nil {
		t.Fatal(err)
	}
	if !exists(b.L.Root) {
		t.Error("the unmarked root was removed")
	}
}

func TestStopWithoutPassKeepsHome(t *testing.T) {
	b := newFakeBed(t)
	writeBefore(t, b, 1)
	if err := b.Stop(false); err != nil {
		t.Fatal(err)
	}
	if !exists(b.L.homeMarker()) || !exists(b.L.Root) {
		t.Error("a stop with no pass removed something")
	}
	if !strings.Contains(b.log.String(), "went away [1]") {
		t.Errorf("no note in %q", b.log.String())
	}
}

func TestStopCorruptRecordNoSignal(t *testing.T) {
	b := newFakeBed(t)
	b.procs.add(100, 1)
	setLock(t, b.L, 100)
	if err := os.WriteFile(b.L.recordPath(), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.Stop(false); !errors.Is(err, ErrCorruptRecords) {
		t.Fatalf("err = %v", err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}
