//go:build lbatest

package scratch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const ownerPid = 500

// watchBed has a live owner and one record of that owner, with a lock on it.
func watchBed(t *testing.T) (*fakeBed, Record) {
	t.Helper()
	b := newFakeBed(t)
	b.procs.add(ownerPid, 50)
	r := Record{PID: 100, Started: 1, Owner: ownerPid, OwnerStarted: 50, Kind: kindStart,
		Spawned: b.clock.now.Add(-time.Hour)}
	b.procs.add(100, 1)
	if err := addRecord(b.l, r); err != nil {
		t.Fatal(err)
	}
	setLock(t, b.l, 100)
	b.procs.onSignal = func(pid int, sig syscall.Signal) { b.procs.table[pid].dead = true }
	return b, r
}

func TestWatchStopsOnOwnerGone(t *testing.T) {
	b, _ := watchBed(t)
	b.clock.onTick = func(now time.Time) {
		if b.clock.sleeps == 3 {
			b.procs.table[ownerPid].dead = true
		}
	}
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 || b.procs.signals[0].pid != 100 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
	if list := b.records(t); len(list) != 0 {
		t.Errorf("records = %+v", list)
	}
}

func TestWatchPidReuseOfOwnerFires(t *testing.T) {
	b, _ := watchBed(t)
	b.clock.onTick = func(now time.Time) { b.procs.table[ownerPid].started = 51 }
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

// The owner pid can be reused before the watcher starts. The record has the start
// time of the real owner.
func TestWatchOwnerReusedBeforeLaunch(t *testing.T) {
	b, _ := watchBed(t)
	b.procs.table[ownerPid].started = 51
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

// zombieOwner is a process table where the owner comes from the real table.
type zombieOwner struct {
	*fakeProcs
	owner int
}

func (p zombieOwner) Info(pid int) (int64, bool) {
	if pid == p.owner {
		return RealProcs{}.Info(pid)
	}
	return p.fakeProcs.Info(pid)
}

// A real zombie that nobody reaps counts as dead.
func TestWatchZombieOwnerCounts(t *testing.T) {
	cmd := exec.Command("/usr/bin/true")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	owner := cmd.Process.Pid
	waitDeadPid(t, owner, 5*time.Second)

	b, _ := watchBed(t)
	b.Harness.procs = zombieOwner{b.procs, owner}
	if err := updateRecords(b.l, func(list []Record) []Record {
		list[0].Owner = owner
		return list
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.Watch(owner); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

func TestWatchOnlyOwnRecords(t *testing.T) {
	b, _ := watchBed(t)
	b.procs.add(200, 2)
	other := Record{PID: 200, Started: 2, Owner: 600, Kind: kindStart, Spawned: b.clock.now.Add(-time.Hour)}
	if err := addRecord(b.l, other); err != nil {
		t.Fatal(err)
	}
	b.procs.table[ownerPid].dead = true
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 || b.procs.signals[0].pid != 100 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
	if list := b.records(t); len(list) != 1 || list[0].PID != 200 {
		t.Errorf("records = %+v", list)
	}
}

func TestWatchExitsWhenEmpty(t *testing.T) {
	b, r := watchBed(t)
	b.clock.onTick = func(now time.Time) {
		if err := dropRecord(b.l, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

func TestWatchExitsWhenHomeRemoved(t *testing.T) {
	b, _ := watchBed(t)
	b.clock.onTick = func(now time.Time) {
		if err := os.RemoveAll(b.l.Home); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if exists(b.l.Home) {
		t.Error("the watcher rebuilt the home")
	}
}

func TestWatchOwnerDeadAtLaunch(t *testing.T) {
	b, _ := watchBed(t)
	b.procs.table[ownerPid].dead = true
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

// A pending record stays until its deadline, and the watcher keeps trying.
func TestWatchRetriesPending(t *testing.T) {
	b, r := watchBed(t)
	if err := os.Remove(b.l.Data() + "/" + singletonLock); err != nil {
		t.Fatal(err)
	}
	if err := updateRecords(b.l, func([]Record) []Record {
		r.Spawned = b.clock.now
		return []Record{r}
	}); err != nil {
		t.Fatal(err)
	}
	b.procs.table[ownerPid].dead = true
	b.clock.onTick = func(now time.Time) {
		if b.clock.sleeps == 4 {
			setLock(t, b.l, 100)
		}
	}
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
}

// watchLines returns the lines of the watcher log.
func watchLines(t *testing.T, b *fakeBed) []string {
	t.Helper()
	data, err := os.ReadFile(b.l.watchLog())
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// A stop leaves a live pid that no lock names on record. The watcher must not poll
// it for the life of that pid, or watch.log would fill.
func TestWatchExitsWithLiveUnlockedRecord(t *testing.T) {
	b, r := watchBed(t)
	if err := os.Remove(filepath.Join(b.l.Data(), singletonLock)); err != nil {
		t.Fatal(err)
	}
	b.procs.table[ownerPid].dead = true
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v, want none", b.procs.signals)
	}
	if list := b.records(t); len(list) != 1 || !list[0].same(r) {
		t.Errorf("records = %+v, want the record kept", list)
	}
	if lines := watchLines(t, b); len(lines) != 1 {
		t.Errorf("watch.log = %q, want one line", lines)
	}
}

// A pid that outlives SIGKILL also stays on record, and the watcher still ends.
func TestWatchExitsAfterFailedStop(t *testing.T) {
	b, _ := watchBed(t)
	b.procs.onSignal = nil
	b.procs.table[ownerPid].dead = true
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 2 {
		t.Fatalf("signals = %+v, want one stop", b.procs.signals)
	}
	if lines := watchLines(t, b); len(lines) != 2 {
		t.Errorf("watch.log = %q, want the start and the failure", lines)
	}
}

// A new owner can reuse the pid of a dead one in the same home. The kept record of
// the dead owner must not end the watch on the live owner, or fill the log.
func TestWatchKeptRecordLeavesLiveOwnerWatched(t *testing.T) {
	b, _ := watchBed(t)
	old := Record{PID: 200, Started: 2, Owner: ownerPid, OwnerStarted: 49, Kind: kindStart,
		Spawned: b.clock.now.Add(-time.Hour)}
	b.procs.add(200, 2)
	if err := addRecord(b.l, old); err != nil {
		t.Fatal(err)
	}
	b.clock.onTick = func(now time.Time) {
		if b.clock.sleeps == 5 {
			b.procs.table[ownerPid].dead = true
		}
	}
	if err := b.Watch(ownerPid); err != nil {
		t.Fatal(err)
	}
	if len(b.procs.signals) != 1 || b.procs.signals[0].pid != 100 {
		t.Fatalf("signals = %+v, want one signal to the live owner's pid", b.procs.signals)
	}
	if list := b.records(t); len(list) != 1 || !list[0].same(old) {
		t.Errorf("records = %+v, want only the kept record", list)
	}
	if lines := watchLines(t, b); len(lines) != 2 {
		t.Errorf("watch.log = %q, want one line for each owner", lines)
	}
}

func TestWatchCorruptListSendsNoSignal(t *testing.T) {
	b, _ := watchBed(t)
	if err := os.WriteFile(b.l.recordPath(), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.procs.table[ownerPid].dead = true
	if err := b.Watch(ownerPid); err == nil {
		t.Fatal("Watch passed on a corrupt list")
	}
	if len(b.procs.signals) != 0 {
		t.Fatalf("signals = %+v", b.procs.signals)
	}
	if !exists(b.l.watchLog()) {
		t.Error("no watch log")
	}
}
