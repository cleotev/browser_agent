//go:build lbatest

package scratch

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A zombie passes kill(pid, 0), so the record must say it is dead.
func TestRealProcsZombieIsDead(t *testing.T) {
	cmd := exec.Command("/usr/bin/true")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	pid := cmd.Process.Pid
	waitDeadPid(t, pid, 5*time.Second)
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("kill 0 on the zombie: %v", err)
	}
	if started, alive := (RealProcs{}).Info(pid); alive || started == 0 {
		t.Errorf("Info = %d, %v, want a start time and not alive", started, alive)
	}
}

func TestRealProcsMissingPid(t *testing.T) {
	if _, alive := (RealProcs{}).Info(2147483646); alive {
		t.Error("a pid above the limit is alive")
	}
}

func TestRealProcsStartTimeStable(t *testing.T) {
	a, aliveA := RealProcs{}.Info(os.Getpid())
	time.Sleep(10 * time.Millisecond)
	b, aliveB := RealProcs{}.Info(os.Getpid())
	if !aliveA || !aliveB || a == 0 || a != b {
		t.Errorf("Info = %d %v, then %d %v", a, aliveA, b, aliveB)
	}
}

func TestRealProcsRefusesGroupPids(t *testing.T) {
	for _, pid := range []int{0, -1} {
		if err := (RealProcs{}).Signal(pid, 0); err == nil {
			t.Errorf("Signal(%d) worked", pid)
		}
	}
}

func TestListerNoMatchIsEmpty(t *testing.T) {
	pids, err := pgrep(pgrepPath, "lba-no-such-program")
	if err != nil || len(pids) != 0 {
		t.Fatalf("pgrep = %v, %v", pids, err)
	}
}

func TestListerFailureIsError(t *testing.T) {
	script := filepath.Join(t.TempDir(), "pgrep")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 2\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if pids, err := pgrep(script, "x"); err == nil {
		t.Errorf("pgrep = %v, want an error", pids)
	}
	if pids, err := pgrep(noChrome, "x"); err == nil {
		t.Errorf("missing pgrep = %v, want an error", pids)
	}
}

func TestListerParsesPids(t *testing.T) {
	script := filepath.Join(t.TempDir(), "pgrep")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 9\necho 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	pids, err := pgrep(script, "x")
	if err != nil || len(pids) != 2 || pids[0] != 3 || pids[1] != 9 {
		t.Fatalf("pgrep = %v, %v", pids, err)
	}
}
