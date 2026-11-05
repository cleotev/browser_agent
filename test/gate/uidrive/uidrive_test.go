//go:build lbatest

// Package uidrive tests the Swift tool in main.swift by its exit codes.
//
// These tests run on a live desktop with the user's real Chrome open. They must
// never run key, type, click, press or activate, not even to test a usage error,
// because a bug in the parser could turn that run into a real key or click.
package uidrive

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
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
