//go:build lbatest

// Package uidrive tests the Swift tool in main.swift by its exit codes.
//
// These tests run on a live desktop with the user's real Chrome open. They must
// never run key, type, click, drag, press or activate, not even to test a usage
// error, because a bug in the parser could turn that run into a real key or click.
// A usage test of such a verb goes through usage-check, which has no path to input.
package uidrive

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	exitUsage      = 2
	exitFocusGuard = 3
)

// toolDir holds the programs of make gate-tools. TestMain makes and removes it.
var toolDir string

func TestMain(m *testing.M) { os.Exit(testMain(m)) }

func testMain(m *testing.M) int {
	dir, err := os.MkdirTemp("", "uidrive-test-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	toolDir = dir
	return m.Run()
}

// gateTools runs make gate-tools once for all the tests, because swiftc is slow.
var gateTools = sync.OnceValues(func() (string, error) {
	root, err := repo.Root()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "make", "--no-print-directory", "gate-tools", "GATE_BIN="+toolDir)
	cmd.Dir = root
	cmd.Env = gatetest.MakeEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("make gate-tools: %w\n%s", err, out)
	}
	return filepath.Join(toolDir, "uidrive"), nil
})

func buildUidrive(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Skip("swiftc not found")
	}
	bin, err := gateTools()
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

func exitCode(t *testing.T, bin string, args ...string) int {
	t.Helper()
	err := exec.Command(bin, args...).Run()
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("run uidrive %q: %v", args, err)
	}
	return exit.ExitCode()
}

func TestGuardPidOneExitsThree(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	if got := exitCode(t, bin, "guard", "1"); got != exitFocusGuard {
		t.Errorf("guard 1: exit %d, want %d", got, exitFocusGuard)
	}
}

// A path that names a folder must never reach the code that clears the old file.
func TestShotRefusesFolder(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	dir := t.TempDir()
	keep := filepath.Join(dir, "keep")
	if err := os.WriteFile(keep, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, png := range []string{dir, dir + "/"} {
		if got := exitCode(t, bin, "shot", "1", png); got != exitUsage {
			t.Errorf("shot %q: exit %d, want %d", png, got, exitUsage)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("the folder lost its file: %v", err)
	}
}

func TestUsageExitsTwo(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, args := range [][]string{
		{},
		{"nosuch"},
		{"check", "extra"},
		{"front", "extra"},
		{"guard"},
		{"guard", "1", "2"},
		{"windows"},
		{"list"},
		{"list", "1", "--nosuch"},
		{"list", "1", "--name"},
		{"list", "1", "--index", "x"},
		{"list", "1", "--action", "AXPress"},
		{"read", "1"},
		{"shot", "1"},
		{"shot", "1", "-x.png"},
		{"shot", "1", "out.png", "0"},
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

func TestDragUsageExitsTwo(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	drag := []string{"usage-check", "drag", "1", "10", "10", "20", "20"}
	if got := exitCode(t, bin, drag...); got != 0 {
		t.Errorf("%q: exit %d, want 0", drag, got)
	}
	withFlags := func(flags ...string) []string { return slices.Concat(drag, flags) }
	for _, args := range [][]string{
		{"usage-check", "drag"},
		{"usage-check", "drag", "1"},
		{"usage-check", "drag", "1", "10"},
		{"usage-check", "drag", "1", "10", "10"},
		{"usage-check", "drag", "1", "10", "10", "20"},
		{"usage-check", "drag", "1", "x", "10", "20", "20"},
		{"usage-check", "drag", "1", "10", "10", "20", "x"},
		{"usage-check", "drag", "1", "-1", "10", "20", "20"},
		{"usage-check", "drag", "1", "10", "10", "20", "-1"},
		{"usage-check", "drag", "1", "nan", "10", "20", "20"},
		withFlags("--hold"),
		withFlags("--hold", "x"),
		withFlags("--hold", ""),
		withFlags("--hold", "1.5"),
		withFlags("--hold", "-5"),
		withFlags("--hold", "30001"),
		withFlags("--hold", "5", "extra"),
		withFlags("--nosuch"),
		withFlags("--nosuch", "5"),
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

func TestMakeGateToolsBuildsUidrive(t *testing.T) {
	t.Parallel()
	bin := filepath.Dir(buildUidrive(t))
	// A usage error proves that each program runs, and it does nothing else.
	for _, name := range []string{"uidrive", "scratch"} {
		if got := exitCode(t, filepath.Join(bin, name)); got != exitUsage {
			t.Errorf("%s with no arguments: exit %d, want %d", name, got, exitUsage)
		}
	}
}

// check only reads state. A make shell can have a short PATH, but a tool in PATH
// still counts.
func TestCheckFindsCliclickInPath(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cliclick"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "check")
	cmd.Env = append(os.Environ(), "PATH="+dir)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 4 || lines[3] != "cliclick=true" {
		t.Errorf("check = %q", lines)
	}
}

func TestBadPidExitsTwo(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, pid := range []string{"abc", "0", "-5", "1.5", "99999999999", ""} {
		for _, verb := range []string{"guard", "windows", "list"} {
			if got := exitCode(t, bin, verb, pid); got != exitUsage {
				t.Errorf("%s %q: exit %d, want %d", verb, pid, got, exitUsage)
			}
		}
	}
}
