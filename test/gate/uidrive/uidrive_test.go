//go:build lbatest

// Package uidrive tests the Swift tool in main.swift by its exit codes.
//
// These tests run on a live desktop with the user's real Chrome open. They must
// never run key, type, click, click-on, drag, press or activate, not even to test a usage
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
	"strconv"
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
		{"front-parse"},
		{"front-parse", "a", "b"},
		{"front-parse", "a", "b", "abc"},
		{"front-parse", "a", "b", "1", "extra"},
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

func TestClickOnUsage(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	good := []string{"usage-check", "click-on", "1", "--role", "AXButton", "--name", "Confirm", "--index", "0"}
	if got := exitCode(t, bin, good...); got != 0 {
		t.Errorf("%q: exit %d, want 0", good, got)
	}
	for _, args := range [][]string{
		{"usage-check", "click-on"},
		{"usage-check", "click-on", "1"},                                       // A click needs a selector.
		{"usage-check", "click-on", "x", "--name", "Confirm"},                  // A pid only.
		{"usage-check", "click-on", "1", "--index", "0"},                       // An index alone selects nothing.
		{"usage-check", "click-on", "1", "--name", "a", "--action", "AXPress"}, // --action is for press only.
		{"usage-check", "click-on", "1", "--name", "a", "--menu"},              // A closed menu has no point to click.
		{"usage-check", "click-on", "1", "--name", "a", "--nosuch"},
		{"usage-check", "click-on", "1", "--contains"}, // The flag needs its text.
		{"usage-check", "press", "1", "--contains", ""},
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

// --contains selects on its own, and with the other flags.
func TestContainsUsage(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, args := range [][]string{
		{"usage-check", "press", "1", "--contains", "lba-uc15"},
		{"usage-check", "read", "1", "--contains", "lba-uc15"},
		{"usage-check", "click-on", "1", "--contains", "lba-uc15"},
		{"usage-check", "list", "1", "--contains", "a", "--role", "AXTab", "--name", "b", "--index", "0"},
		{"usage-check", "press", "1", "--contains", "a", "--action", "AXShowMenu"},
	} {
		if got := exitCode(t, bin, args...); got != 0 {
			t.Errorf("%q: exit %d, want 0", args, got)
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
	if len(lines) != 5 || lines[3] != "cliclick=true" {
		t.Errorf("check = %q", lines)
	}
}

// frontInfo is a block of lsappinfo info on this macOS, cut to its load-bearing lines.
const frontInfo = `"Terminal" ASN:0x0-0xd00d: (in front) 
    bundleID="com.apple.Terminal"
    pid = 476 token=[sess=100002 pid=476 uid:501,501,501 g:20,20 pV:1161] type="Foreground"
    coalition: 538  { 476 580 }
`

// The guard must pass only on text that shows the pid in front. front-parse has no
// path to input, so this runs the decision of every guard with no key.
func TestFrontParse(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	const front = "ASN:0x0-0xd00d:\n"
	for _, c := range []struct {
		name, front, info, pid string
		want                   int
	}{
		{"front is the pid", front, frontInfo, "476", 0},
		{"front is another pid", front, frontInfo, "999", exitFocusGuard},
		{"empty front", "", frontInfo, "476", exitFocusGuard},
		{"no front app", "[ NULL ]\n", frontInfo, "476", exitFocusGuard},
		{"front with extra text", "ASN:0x0-0xd00d: x\n", frontInfo, "476", exitFocusGuard},
		{"front with no number", "ASN:0x-0xd00d:\n", frontInfo, "476", exitFocusGuard},
		{"empty info", front, "", "476", exitFocusGuard},
		{"focus moved between the calls", front,
			strings.Replace(frontInfo, " (in front)", "", 1), "476", exitFocusGuard},
		{"info of another app", "ASN:0x0-0xe00e:\n", frontInfo, "476", exitFocusGuard},
		{"mark inside the name of another app", front,
			"\"ASN:0x0-0xd00d: (in front)\" ASN:0x0-0xe00e: \n  pid = 476 x\n", "476", exitFocusGuard},
		{"no pid field", front, "\"T\" ASN:0x0-0xd00d: (in front)\n", "476", exitFocusGuard},
		{"null pid field", front, "\"T\" ASN:0x0-0xd00d: (in front)\n  pid = [ NULL ]\n", "476", exitFocusGuard},
		{"two pid fields", front, frontInfo + "    pid = 476\n", "476", exitFocusGuard},
		{"pid zero", front, "\"T\" ASN:0x0-0xd00d: (in front)\n  pid = 0 x\n", "1", exitFocusGuard},
		{"negative pid", front, "\"T\" ASN:0x0-0xd00d: (in front)\n  pid = -5 x\n", "1", exitFocusGuard},
		{"pid with a tail", front, "\"T\" ASN:0x0-0xd00d: (in front)\n  pid = 476x\n", "476", exitFocusGuard},
	} {
		if got := exitCode(t, bin, "front-parse", c.front, c.info, c.pid); got != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.want)
		}
	}
}

// The route of a key: by pid unless the caller names the tap. A text can be the flag.
func TestKeyRouteUsage(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"key", "1", "return"}, "route=pid"},
		{[]string{"key", "1", "cmd+l", "--tap"}, "route=tap"},
		{[]string{"type", "1", "chrome://extensions"}, "route=pid"},
		{[]string{"type", "1", "/a b", "--tap"}, "route=tap"},
		{[]string{"type", "1", "--tap"}, "route=pid"},
	} {
		out, err := exec.Command(bin, append([]string{"usage-check"}, c.args...)...).Output()
		if err != nil || strings.TrimSpace(string(out)) != c.want {
			t.Errorf("%q: %q, %v, want %s", c.args, out, err, c.want)
		}
	}
	for _, args := range [][]string{
		{"usage-check", "key", "1"},
		{"usage-check", "key", "1", "return", "--pid"},
		{"usage-check", "key", "1", "return", "--tap", "extra"},
		{"usage-check", "key", "1", "--tap", "return"},
		{"usage-check", "type", "1"},
		{"usage-check", "type", "1", "text", "--nosuch"},
		{"usage-check", "type", "1", "a\nb", "--tap"},
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

// The AXError values of the reads.
const (
	axSuccess      = "0"
	axFailure      = "-25200"
	axCannot       = "-25204"
	axAPIDisabled  = "-25211"
	axNoValue      = "-25212"
	axNotSupported = "-25205"
)

// The check must pass only on reads that show the pid holds key focus. key-focus-parse
// has no path to input, so this runs the decision of every key with no key.
func TestKeyFocusParse(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, c := range []struct {
		name, route, window, focused, count string
		want                                int
	}{
		{"focused by pid", "pid", axSuccess, "true", "none", 0},
		{"focused by tap", "tap", axSuccess, "true", "none", 0},
		{"another window holds focus, by pid", "pid", axSuccess, "false", "none", exitFocusGuard},
		{"another window holds focus, by tap", "tap", axSuccess, "false", "none", exitFocusGuard},
		{"a window with no read of AXFocused", "tap", axSuccess, "none", "none", exitFocusGuard},
		{"no focused window among others, by pid", "pid", axNoValue, "none", "2", exitFocusGuard},
		{"no focused window among others, by tap", "tap", axNoValue, "none", "2", exitFocusGuard},
		{"no window at all, by pid", "pid", axNoValue, "none", "0", 0},
		{"no window at all, by tap", "tap", axNoValue, "none", "0", exitFocusGuard},
		{"no read of AXWindows, by pid", "pid", axNoValue, "none", "none", exitFocusGuard},
		{"no read of AXWindows, by tap", "tap", axNoValue, "none", "none", exitFocusGuard},
		{"a failed read", "pid", axFailure, "none", "none", exitFocusGuard},
		{"a read that cannot complete", "pid", axCannot, "none", "none", exitFocusGuard},
		{"no such attribute", "pid", axNotSupported, "none", "none", exitFocusGuard},
		{"no grant", "tap", axAPIDisabled, "none", "none", exitFocusGuard},
		{"a failed read with a stale true", "pid", axCannot, "true", "none", exitFocusGuard},
		{"a status with no name", "pid", "1", "true", "none", exitFocusGuard},
	} {
		got := exitCode(t, bin, "key-focus-parse", "476", c.route, c.window, c.focused, c.count)
		if got != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.want)
		}
	}
	for _, args := range [][]string{
		{"key-focus-parse"},
		{"key-focus-parse", "476", "pid", axSuccess, "true"},
		{"key-focus-parse", "476", "pid", axSuccess, "true", "none", "extra"},
		{"key-focus-parse", "476", "both", axSuccess, "true", "none"},
		{"key-focus-parse", "476", "pid", "x", "true", "none"},
		{"key-focus-parse", "abc", "pid", axSuccess, "true", "none"},
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

// The live query reads one of two ways, and neither may pass as pid 1.
func TestFrontPrintsPidOrFailsClosed(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	out, err := exec.Command(bin, "front").Output()
	if err != nil {
		// This reads the exit of the same run. A new run can pass after a change of focus.
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != exitFocusGuard {
			t.Errorf("front: %v, want exit 0 or %d", err, exitFocusGuard)
		}
		return
	}
	if pid, err := strconv.Atoi(strings.TrimSpace(string(out))); err != nil || pid <= 1 {
		t.Errorf("front printed %q", out)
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
