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
	_, _, code := runOut(t, bin, args...)
	return code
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
		{"usage-check", "press", "1", "--role", "AXTabGroup", "--contains", "a", "--outer", "--action", "AXShowMenu"},
		{"usage-check", "list", "1", "--role", "AXTabGroup", "--outer"},
	} {
		if got := exitCode(t, bin, args...); got != 0 {
			t.Errorf("%q: exit %d, want 0", args, got)
		}
	}
}

// The tab strip of a scratch Chrome with the group of cc5-alpha, in the form of tree-parse.
// On Chrome 158.0.8127.36 the header is an AXTabGroup at depth 9 with a second one at
// depth 10 inside it, with the same title (G2 and the live check of #205, 2026-11-20). The
// strip is an AXTabGroup with no title. Chrome 156 and 157 showed the header as one node.
const (
	stripTop = `0 AXApplication Google Chrome
1 AXWindow LBA state - Google Chrome
2 AXGroup
3 AXTabGroup
4 AXRadioButton New Tab
5 AXButton Close
`
	headerTitle = " group agent · cc5-alpha - 2 Tabs, •  LBA state, •  LBA hidden - Expanded"
	headerOuter = "4 AXTabGroup " + headerTitle + "\n"
	headerInner = "5 AXTabGroup " + headerTitle + "\n"
	stripTabs   = `4 AXRadioButton LBA state - Part of group agent · cc5-alpha
5 AXButton Close
4 AXRadioButton LBA hidden - Part of group agent · cc5-alpha
5 AXButton Close
`
	tree157 = stripTop + headerOuter + stripTabs
	tree158 = stripTop + headerOuter + headerInner + stripTabs
)

// The press of a group header in the gate scripts is this select (cc5_header of
// test/acceptance/m2/cc5.sh and close_group of test/acceptance/m1_lifecycle.sh). With
// --outer it takes the outer node on Chrome 158 and the one node on Chrome 157. The old
// select, with no --outer, stopped with exit 5 on Chrome 158 (#205). Two headers side by
// side, or a header inside another match with other texts, still exit 5, so --outer drops
// only a copy and never picks between two controls.
func TestTreeParse(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	header := []string{"--role", "AXTabGroup", "--contains", "cc5-alpha"}
	press := slices.Concat(header, []string{"--outer", "--action", "AXShowMenu"})
	pressed := func(depth string) string {
		return fmt.Sprintf("AXShowMenu role=AXTabGroup depth=%s AXTitle=%q\n", depth, headerTitle)
	}
	apart := tree158 + "3 AXGroup\n" + headerOuter + headerInner
	// A strip whose own title names the client holds the header, which is no copy of it.
	named := strings.Replace(tree158, "3 AXTabGroup\n", "3 AXTabGroup tabs of cc5-alpha\n", 1)
	copies := stripTop + headerOuter + headerInner + "6 AXTabGroup " + headerTitle + "\n" + stripTabs
	for _, c := range []struct {
		name, tree string
		args       []string
		code       int
		out, err   string // out is all of stdout, err a part of stderr.
	}{
		{"one node, as on Chrome 157", tree157, press, 0, pressed("4"), ""},
		{"two nested nodes, as on Chrome 158", tree158, press, 0, pressed("4"), ""},
		{"the old select on Chrome 158", tree158, slices.Concat(header, []string{"--action", "AXShowMenu"}), 5, "", "uidrive: 2 matches, use --index"},
		{"the old select on Chrome 157", tree157, slices.Concat(header, []string{"--action", "AXShowMenu"}), 0, pressed("4"), ""},
		{"two headers side by side", apart, press, 5, "", "uidrive: 2 matches, use --index"},
		{"a header inside a match with other texts", named, press, 5, "", "uidrive: 2 matches, use --index"},
		{"a copy inside a copy", copies, press, 0, pressed("4"), ""},
		{"an index after the rule", apart, slices.Concat(press, []string{"--index", "1"}), 0, pressed("4"), ""},
		{"the inner node by index", tree158, slices.Concat(header, []string{"--index", "1", "--action", "AXShowMenu"}), 0, pressed("5"), ""},
		// The strip holds the header, but it has no title, so it is no match of the select.
		{"the strip is no outer match", tree158, slices.Concat(header, []string{"--outer"}), 0,
			fmt.Sprintf("AXPress role=AXTabGroup depth=4 AXTitle=%q\n", headerTitle), ""},
		{"no match", tree158, []string{"--role", "AXTabGroup", "--contains", "cc5-bravo", "--outer"}, 4, "", "uidrive: no match in 12 nodes"},
		// The menu bar is no part of the walk, as in a press of a pid.
		{"no match in the menu bar", stripTop + "1 AXMenuBar\n2 AXTabGroup " + headerTitle + "\n", press, 4, "", "no match in 7 nodes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out, errOut, code := runOut(t, bin, slices.Concat([]string{"tree-parse", c.tree}, c.args)...)
			if code != c.code || out != c.out || !strings.Contains(errOut, c.err) {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, %q, a part %q", code, out, errOut, c.code, c.out, c.err)
			}
		})
	}
	for _, args := range [][]string{
		{"tree-parse"},
		{"tree-parse", tree158},
		{"tree-parse", tree158, "--outer"}, // A select needs --role, --name or --contains.
		{"tree-parse", tree158, "--role", "AXTabGroup", "--menu"}, // The menu bar is not in a given tree.
		{"tree-parse", tree158, "--role", "AXTabGroup", "--nosuch"},
		{"tree-parse", "", "--role", "AXTabGroup"},
		{"tree-parse", "1 AXWindow", "--role", "AXTabGroup"},                  // The root is at depth 0.
		{"tree-parse", "0 AXApplication\n2 AXWindow", "--role", "AXTabGroup"}, // A line goes at most one deeper.
		{"tree-parse", "0 AXApplication\n0 AXApplication", "--role", "AXTabGroup"},
		{"tree-parse", "0 AXApplication\nx AXWindow", "--role", "AXTabGroup"},
		{"tree-parse", "0 AXApplication\n1", "--role", "AXTabGroup"},
		{"tree-parse", "0 AXApplication\n-1 AXWindow", "--role", "AXTabGroup"},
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
	for _, name := range []string{"uidrive", "scratch", "gaterun"} {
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
	if len(lines) != 6 || lines[3] != "cliclick=true" {
		t.Fatalf("check = %q", lines)
	}
	// The value is a bundle id or none. It depends on this computer.
	if value, ok := strings.CutPrefix(lines[5], "default_browser="); !ok || value == "" {
		t.Errorf("check = %q, want a last line default_browser=<value>", lines)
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

// key and type take one spec or one text, so an extra word is a usage error. A text can
// look like a flag.
func TestKeyUsage(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, args := range [][]string{
		{"usage-check", "key", "1", "cmd+shift+g"},
		{"usage-check", "type", "1", "chrome://extensions"},
		{"usage-check", "type", "1", "--tap"}, // A text can look like a flag.
	} {
		if got := exitCode(t, bin, args...); got != 0 {
			t.Errorf("%q: exit %d, want 0", args, got)
		}
	}
	for _, args := range [][]string{
		{"usage-check", "key", "1"},
		{"usage-check", "key", "1", "return", "--tap"},
		{"usage-check", "key", "1", "cmd+nosuch"},
		{"usage-check", "type", "1"},
		{"usage-check", "type", "1", "text", "--tap"},
		{"usage-check", "type", "1", "a\nb"},
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

// Rows of the window list, front to back, in the form of key-focus-parse. They come from
// the live run of 2026-11-07 (#73): the scratch Chrome is pid 476, the test panel is pid
// 900, and the display is 1920 by 1080 points.
const (
	rowDisplay  = "display 0 0 1920 1080"
	rowMenuBar  = "window 1 176 24 0 0 1920 30"
	rowDock     = "window 2 556 20 0 0 1920 1080"
	rowCursor   = "window 3 176 2147483630 399 803 42 61"
	rowChrome   = "window 10 476 0 22 52 1200 923"
	rowTerminal = "window 20 547 0 599 360 860 505"
	rowPanel    = "window 30 900 3 40 871 220 88"
	rowPanelL0  = "window 31 900 0 40 871 220 88"
	rowMenu     = "window 11 476 101 285 133 192 366" // A context menu of the pid.

	// The last word cursor marks the Cursor window of WindowServer (#110).
	rowCursorNamed = rowCursor + " cursor"
	rowMenuBarItem = "window 43 900 25 1500 0 30 30"
	rowSystemFull  = "window 46 176 2147483646 0 0 1920 1080"
	rowChromeFull  = "window 13 476 0 0 0 1920 1080" // Reaches the menu bar.
	rowSecond      = "display 1920 0 1280 800"
	rowChrome2     = "window 14 476 0 2000 100 800 600" // On the second display.
	rowOverFirst   = "window 47 900 3 0 0 2100 1080"    // Covers rowDisplay, reaches rowChrome2.
	rowMirror      = "display 0 0 1280 800"             // Inside rowDisplay.
	rowSmallPanel  = "window 33 900 3 0 0 1280 800"     // Covers rowMirror only.
)

func rows(lines ...string) string { return strings.Join(lines, "\n") }

// with puts the rows after the display, the menu bar, and the Dock.
func with(more ...string) string {
	return rows(slices.Concat([]string{rowDisplay, rowMenuBar, rowDock}, more)...)
}

// The check must refuse on any window of another pid above the top window of the pid,
// and pass the menu bar, the Dock, the cursor, and windows below. key-focus-parse has no
// path to input, so this runs the decision of every key with no key.
func TestKeyFocusParse(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, c := range []struct {
		name, rows string
		want       int
	}{
		{"Chrome on top", with(rowChrome, rowTerminal), 0},
		{"the cursor above", with(rowCursor, rowChrome), 0},
		{"the Cursor window above", with(rowCursorNamed, rowChrome), 0},
		{"a menu and a help tag of the pid above", with(rowMenu, "window 12 476 0 41 1016 260 22", rowChrome), 0},
		{"a floating panel above", with(rowPanel, rowChrome), exitFocusGuard},
		{"a panel in layer 0 above", with(rowPanelL0, rowChrome), exitFocusGuard},
		{"a panel between a menu of the pid and its window", with(rowMenu, rowPanel, rowChrome), exitFocusGuard},
		{"a strip in layer 0 at the top", with("window 40 900 0 0 0 1920 30", rowChrome), exitFocusGuard},
		{"a tall window in the menu layer", with("window 41 900 24 0 0 400 300", rowChrome), exitFocusGuard},
		{"a menu bar item off the top", with("window 42 900 25 100 40 30 30", rowChrome), exitFocusGuard},
		{"a menu bar item at the top", with(rowMenuBarItem, rowChrome), 0},
		{"a window of layer 0 over the display", with("window 44 900 0 0 0 1920 1080", rowChrome), exitFocusGuard},
		{"a system window over the display", with(rowSystemFull, rowChrome), 0},
		{"a menu bar on a second display", rows(rowDisplay, rowSecond, "window 45 176 24 1920 0 1280 30", rowChrome), 0},
		// A click refuses these two: see TestClickPointParse.
		{"a window over another display", rows(rowDisplay, rowSecond, rowOverFirst, rowChrome2), 0},
		{"a window over the smaller of two displays", rows(rowDisplay, rowMirror, rowSmallPanel, rowChrome), 0},
		{"a menu bar row with no display", rows(rowMenuBar, rowChrome), exitFocusGuard},
		{"no window of the pid", with(rowTerminal), 0},
		{"no window of the pid and a panel", with(rowPanel, rowTerminal), exitFocusGuard},
		{"no window of the pid and a panel in layer 0", with(rowPanelL0, rowTerminal), 0},
		{"no rows", rowDisplay, 0},
	} {
		if got := exitCode(t, bin, "key-focus-parse", "476", c.rows); got != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.want)
		}
	}
	for _, args := range [][]string{
		{"key-focus-parse"},
		{"key-focus-parse", "476"},
		{"key-focus-parse", "476", rowChrome, "extra"},
		{"key-focus-parse", "abc", rowChrome},
		{"key-focus-parse", "476", "window 1 2 3"},
		{"key-focus-parse", "476", "window 1 476 0 0 0 10 x"},
		{"key-focus-parse", "476", "window 1 476 0 0 0 10 10 9"},
		{"key-focus-parse", "476", "window -1 476 0 0 0 10 10"},
		{"key-focus-parse", "476", "window 0 476 0 0 0 10 10"},
		{"key-focus-parse", "476", "window 1 0 0 0 0 10 10"},
		{"key-focus-parse", "476", "display 0 0 10"},
		{"key-focus-parse", "476", "screen 0 0 10 10"},
		{"key-focus-parse", "476", "window 1 476 0 0 0 10 10 nosuch"},
		{"key-focus-parse", "476", "window 1 476 0 0 0 10 10 cursor extra"},
		{"key-focus-parse", "476", "window 1 476 0 0 0 10 cursor"},
		{"key-focus-parse", "476", "display 0 0 10 10 cursor"},
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

// The click check passes the Cursor window of WindowServer and a window that covers each
// display at the point, and it refuses every other window of another pid there, as before
// #110: any other window in the cursor layer, any other layer above 0, the menu bar, and a
// window that covers another display or only the smaller of two. The key check passes all of
// these but the other layers above 0, see TestKeyFocusParse. click-point-parse has no path to
// input, so this runs the decision of every click with no click. The point 410,820 is inside
// rowCursor and rowChrome.
func TestClickPointParse(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	for _, c := range []struct {
		name, x, y, rows string
		want             int
	}{
		{"Chrome on top", "410", "820", with(rowChrome, rowTerminal), 0},
		{"the Cursor window at the point", "410", "820", with(rowCursorNamed, rowChrome), 0},
		// G2 of #106: the click on Confirm of run 1 left the mouse at 115,215, and run 2
		// refused there. The Cursor window and the scratch window have their live sizes.
		{"the Cursor window left on the Confirm point", "115", "215", rows("display 0 0 2560 1440",
			"window 96 176 2147483630 107 209 42 61 cursor", "window 5646 176 24 0 0 2560 30",
			"window 7163 476 0 22 52 1200 1276"), 0},
		// Another window in that layer, such as StatusIndicator, a window of an app, or the
		// Cursor window read with no Screen Recording, so with no name.
		{"a window in the cursor layer with no Cursor name", "410", "820", with(rowCursor, rowChrome), exitFocusGuard},
		{"the Cursor name in the cursor layer plus 1", "410", "820", with("window 4 176 2147483631 399 803 42 61 cursor", rowChrome), exitFocusGuard},
		{"the Cursor name in the cursor layer minus 1", "410", "820", with("window 5 176 2147483629 399 803 42 61 cursor", rowChrome), exitFocusGuard},
		{"a panel under the Cursor window", "410", "820", with(rowCursorNamed, "window 32 900 3 399 803 42 61", rowChrome), exitFocusGuard},
		{"a floating panel at the point", "100", "900", with(rowPanel, rowChrome), exitFocusGuard},
		{"a floating panel off the point", "410", "820", with(rowPanel, rowChrome), 0},
		{"a panel in layer 0 on top", "100", "900", with(rowPanelL0, rowChrome), exitFocusGuard},
		{"a menu of the pid at the point", "300", "200", with(rowMenu, rowChrome), 0},
		{"a system window over the display", "410", "820", with(rowSystemFull, rowChrome), 0},
		{"the menu bar at the point", "100", "10", with(rowChromeFull), exitFocusGuard},
		{"a menu bar item at the point", "1510", "10", rows(rowDisplay, rowDock, rowMenuBarItem, rowChromeFull), exitFocusGuard},
		{"the Dock with no display row", "410", "820", rows(rowDock, rowChrome), exitFocusGuard},
		{"a window over the display of the point", "2050", "200", rows(rowDisplay, rowSecond, "window 48 900 3 1920 0 1280 800", rowChrome2), 0},
		{"a window over another display that reaches the point", "2050", "200", rows(rowDisplay, rowSecond, rowOverFirst, rowChrome2), exitFocusGuard},
		{"a window over the smaller of two displays at the point", "410", "300", rows(rowDisplay, rowMirror, rowSmallPanel, rowChrome), exitFocusGuard},
		{"a window over both displays at the point", "410", "300", rows(rowDisplay, rowMirror, "window 34 900 3 0 0 1920 1080", rowChrome), 0},
		{"no window at the point", "1500", "1000", with(rowChrome), exitFocusGuard},
		{"another pid on top in layer 0", "700", "400", with(rowTerminal, rowChrome), exitFocusGuard},
	} {
		if got := exitCode(t, bin, "click-point-parse", "476", c.x, c.y, c.rows); got != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.want)
		}
	}
	// With a match window, as from click-on, the top window at the point must also have the
	// frame of the window of the match, so a second window of the pid cannot take the click.
	// sameFrame passes a difference of up to 1 point in each part, and each row here fails
	// when sameFrame breaks (#114). The point 410,820 is inside rowChrome and rowChromeFull.
	const chromeFrame = "22 52 1200 923" // The frame of rowChrome.
	for _, c := range []struct {
		name, rows, match string
		want              int
	}{
		{"the frame of the match", with(rowChrome), chromeFrame, 0},
		{"a frame within a fraction of a point", with(rowChrome), "22.5 51.5 1200.25 923.75", 0},
		{"a frame 1 point off in each part", with(rowChrome), "23 51 1201 922", 0},
		{"a second window of the pid on top", with(rowChromeFull, rowChrome), chromeFrame, exitFocusGuard},
		{"the second window of the pid is the match", with(rowChromeFull, rowChrome), "0 0 1920 1080", 0},
		{"x more than 1 point off", with(rowChrome), "23.5 52 1200 923", exitFocusGuard},
		{"y more than 1 point off", with(rowChrome), "22 50.5 1200 923", exitFocusGuard},
		{"the width more than 1 point off", with(rowChrome), "22 52 1201.5 923", exitFocusGuard},
		{"the height more than 1 point off", with(rowChrome), "22 52 1200 921.5", exitFocusGuard},
		// The match is compared with the top window in layer 0, not with the Cursor window over
		// it, which a click still passes (#110).
		{"the Cursor window over the match", with(rowCursorNamed, rowChrome), chromeFrame, 0},
	} {
		if got := exitCode(t, bin, "click-point-parse", "476", "410", "820", c.rows, c.match); got != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.want)
		}
	}
	// A display left of the main display has negative screen points, so x and y of a match
	// can be negative.
	if got := exitCode(t, bin, "click-point-parse", "476", "-800", "400",
		rows(rowDisplay, "display -1280 0 1280 800", "window 16 476 0 -1200 100 800 600"),
		"-1200 100 800 600"); got != 0 {
		t.Errorf("a match left of the main display: exit %d, want 0", got)
	}
	for _, args := range [][]string{
		{"click-point-parse"},
		{"click-point-parse", "476"},
		{"click-point-parse", "476", "410", "820"},
		{"click-point-parse", "476", "410", "820", rowChrome, chromeFrame, "extra"},
		{"click-point-parse", "abc", "410", "820", rowChrome},
		{"click-point-parse", "476", "x", "820", rowChrome},
		{"click-point-parse", "476", "410", "nan", rowChrome},
		{"click-point-parse", "476", "410", "inf", rowChrome},
		{"click-point-parse", "476", "410", "820", "window 1 2 3"},
		{"click-point-parse", "476", "410", "820", rowChrome, ""},
		{"click-point-parse", "476", "410", "820", rowChrome, "22 52 1200"},
		{"click-point-parse", "476", "410", "820", rowChrome, chromeFrame + " 1"},
		{"click-point-parse", "476", "410", "820", rowChrome, "22 52 1200 x"},
		{"click-point-parse", "476", "410", "820", rowChrome, "nan 52 1200 923"},
		{"click-point-parse", "476", "410", "820", rowChrome, "22 inf 1200 923"},
		{"click-point-parse", "476", "410", "820", rowChrome, "22 52 -1 923"},
		{"click-point-parse", "476", "410", "820", rowChrome, "22 52 1200 -0.5"},
		{"click-point-parse", "476", "1500", "1000", rowChrome, "x"}, // No window is at 1500,1000: a bad match is a usage error, not a refusal.
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
}

// runOut runs uidrive and returns its stdout, its stderr, and its exit code.
func runOut(t *testing.T, bin string, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr strings.Builder
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run uidrive %q: %v", args, err)
		}
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

// focusRead is one read of activate-parse: the front pid, then the rows.
func focusRead(front, rows string) string { return "front " + front + "\n" + rows }

// The wait of activate (#113) ends at the first read where the front guard and the
// key-focus check of a key both pass, and at the limit of 30 reads it exits 3 with the last
// fault, which an AX error (exit 1) never gives. activate-parse runs that wait on given reads
// with no gap and no path to input, so this holds the rule with no activate.
func TestActivateParse(t *testing.T) {
	t.Parallel()
	bin := buildUidrive(t)
	const limit = 30
	front := focusRead("476", with(rowChrome, rowTerminal))
	panel := focusRead("476", with(rowPanel, rowChrome))
	for _, c := range []struct {
		name  string
		reads []string
		read  int // The read that passes, or 0 for the limit.
		fault string
	}{
		{"in front at once", []string{front}, 1, ""},
		{"the front comes late", []string{focusRead("unknown", with(rowChrome)), focusRead("547", with(rowTerminal, rowChrome)), front}, 3, ""},
		{"key focus comes late", []string{panel, panel, front}, 3, ""},
		{"the windows that take no key", []string{focusRead("476", with(rowCursor, rowCursorNamed, rowMenuBarItem, rowSystemFull, rowMenu, rowChrome))}, 1, ""},
		{"no window of the pid, as for cmd+n", []string{focusRead("476", with(rowTerminal))}, 1, ""},
		{"no window list, then a list", []string{focusRead("476", "windows unknown"), front}, 2, ""},
		{"no window list and a newline, then a list", []string{focusRead("476", "windows unknown\n"), front}, 2, ""},
		{"a pass at the last read", append(slices.Repeat([]string{panel}, limit-1), front), limit, ""},
		{"the front never comes", []string{focusRead("999", with(rowChrome))}, 0, "front pid is 999, not 476"},
		{"the front stays unknown", []string{focusRead("unknown", with(rowChrome))}, 0, "front unknown"},
		{"a panel stays above", []string{panel}, 0, "pid 900 has window 30 in layer 3 above pid 476"},
		{"a panel in layer 0 stays above", []string{focusRead("476", with(rowPanelL0, rowChrome))}, 0, "pid 900 has window 31 in layer 0 above pid 476"},
		{"no window list to the end", []string{focusRead("476", "windows unknown")}, 0, "no window list"},
		{"a pass one read past the limit", append(slices.Repeat([]string{panel}, limit), front), 0, "pid 900 has window 30 in layer 3 above pid 476"},
	} {
		stdout, stderr, code := runOut(t, bin, slices.Concat([]string{"activate-parse", "476"}, c.reads)...)
		if c.read > 0 {
			want := fmt.Sprintf("activate 476: in front with key focus at read %d, after ", c.read)
			if code != 0 || !strings.HasPrefix(stdout, want) || stderr != "" {
				t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 0 and %q", c.name, code, stdout, stderr, want)
			}
			continue
		}
		want := fmt.Sprintf("uidrive: activate: focus guard: %s, after %d reads in ", c.fault, limit)
		if code != exitFocusGuard || !strings.HasPrefix(stderr, want) || stdout != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit %d and %q", c.name, code, stdout, stderr, exitFocusGuard, want)
		}
	}
	for _, args := range [][]string{
		{"activate-parse"},
		{"activate-parse", "476"},
		{"activate-parse", "abc", front},
		{"activate-parse", "476", ""},
		{"activate-parse", "476", "fron 476"},
		{"activate-parse", "476", "front"},
		{"activate-parse", "476", "front  476"},
		{"activate-parse", "476", "front 476 extra"},
		{"activate-parse", "476", "front x"},
		{"activate-parse", "476", "front 0"},
		{"activate-parse", "476", "front 476\nwindows unknown\n" + rowChrome},
		{"activate-parse", "476", "front 476\nwindow 1 2 3"},
		{"activate-parse", "476", front, "front x"}, // All reads are parsed before the wait.
		{"usage-check", "activate"},
		{"usage-check", "activate", "x"},
		{"usage-check", "activate", "1", "2"},
	} {
		if got := exitCode(t, bin, args...); got != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, got, exitUsage)
		}
	}
	if got := exitCode(t, bin, "usage-check", "activate", "476"); got != 0 {
		t.Errorf("usage-check activate 476: exit %d, want 0", got)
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
