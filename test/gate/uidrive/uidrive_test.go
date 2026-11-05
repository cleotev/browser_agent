//go:build lbatest

// Package uidrive tests the Swift tool in main.swift by its exit codes.
//
// These tests run on a live desktop with the user's real Chrome open. They must
// never run key, type, click, press or activate, not even to test a usage error,
// because a bug in the parser could turn that run into a real key or click.
package uidrive

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	exitUsage      = 2
	exitFocusGuard = 3
)

func buildUidrive(t *testing.T) string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Skip("swiftc not found")
	}
	bin := filepath.Join(t.TempDir(), "uidrive")
	if out, err := exec.Command(swiftc, "-O", "-o", bin, "main.swift").CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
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

// makeEnv drops what an outer make test would leak into a child make.
func makeEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "MAKEFLAGS" && name != "MFLAGS" && name != "MAKELEVEL" {
			env = append(env, kv)
		}
	}
	return env
}

func TestMakeGateToolsBuildsUidrive(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Skip("swiftc not found")
	}
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "make", "--no-print-directory", "gate-tools", "GATE_BIN="+bin)
	cmd.Dir = root
	cmd.Env = makeEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make gate-tools: %v\n%s", err, out)
	}
	// A usage error proves that each program runs, and it does nothing else.
	for _, name := range []string{"uidrive", "scratch"} {
		if got := exitCode(t, filepath.Join(bin, name)); got != exitUsage {
			t.Errorf("%s with no arguments: exit %d, want %d", name, got, exitUsage)
		}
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
