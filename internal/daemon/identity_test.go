//go:build darwin

package daemon

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/unix"
)

// childEnv selects what TestChildProcess does.
const childEnv = "LBA_DAEMON_CHILD"

// The modes of TestChildProcess.
const (
	childPath     = "path"
	childFallback = "fallback"
	childFlag     = "flag"
)

// TestChildProcess is not a test. It is the body of a child process, so the
// parent of the code under test is a process that this test file controls. It
// does nothing unless childEnv is set.
func TestChildProcess(t *testing.T) {
	mode := os.Getenv(childEnv)
	if mode == "" {
		return
	}
	out, err := child(mode)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
	os.Exit(0)
}

// child returns the text that the mode prints.
func child(mode string) (string, error) {
	switch mode {
	case childPath:
		return NewIdentity("", os.Stderr).Path() + "\n", nil
	case childFallback:
		calls := 0
		failing := func(int) (string, error) {
			calls++
			return "", errors.New("first call failed")
		}
		viaFallback, err := readPath(os.Getpid(), failing, procArgsPath, io.Discard)
		if err != nil {
			return "", err
		}
		if calls != 1 {
			return "", fmt.Errorf("first call ran %d times, want 1", calls)
		}
		kernel, err := procInfoPath(os.Getpid())
		if err != nil {
			return "", err
		}
		return viaFallback + "\n" + kernel + "\n", nil
	case childFlag:
		s, err := config.Load([]string{"--client-name", "demo-client"}, os.Stderr)
		if err != nil {
			return "", err
		}
		id := NewIdentity(s.ClientName, os.Stderr)
		return id.Name() + "\n" + id.Path() + "\n", nil
	}
	return "", fmt.Errorf("unknown mode %q", mode)
}

// runChild runs exe as a child in the given mode and returns its output lines.
func runChild(t *testing.T, exe, mode string) []string {
	t.Helper()
	cmd := exec.Command(exe, "-test.run=^TestChildProcess$")
	cmd.Env = append(os.Environ(), childEnv+"="+mode, "LBA_HOME="+t.TempDir(), "LBA_TEST_ROOT=")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("child %s: %v, stderr: %s", mode, err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("child %s stderr: %s", mode, stderr.String())
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}

// testBinary returns the path of the test binary as given and with symlinks
// resolved.
func testBinary(t *testing.T) (exe, resolved string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	resolved, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatalf("eval symlinks: %v", err)
	}
	return exe, resolved
}

func TestParentPath(t *testing.T) {
	exe, resolved := testBinary(t)
	lines := runChild(t, exe, childPath)
	if len(lines) != 1 || lines[0] != resolved {
		t.Fatalf("got %q, want %q", lines, resolved)
	}
}

// The fallback gives the exec string, not the kernel path, so a run through a
// symlink shows that the sysctl and the parser gave the result.
func TestFallbackRunsWhenFirstCallFails(t *testing.T) {
	exe, resolved := testBinary(t)
	link := filepath.Join(t.TempDir(), "via-link")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	lines := runChild(t, link, childFallback)
	if len(lines) != 2 {
		t.Fatalf("got %q, want two lines", lines)
	}
	if lines[0] != link {
		t.Errorf("fallback path %q, want %q", lines[0], link)
	}
	if lines[1] != resolved {
		t.Errorf("kernel path %q, want %q", lines[1], resolved)
	}
}

func TestReadersOnDeadPID(t *testing.T) {
	cmd := exec.Command("/usr/bin/true")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
	pid := cmd.Process.Pid
	if _, err := procInfoPath(pid); !errors.Is(err, unix.ESRCH) {
		t.Errorf("procInfoPath: got %v, want ESRCH", err)
	}
	if path, err := procArgsPath(pid); err == nil {
		t.Errorf("procArgsPath: got %q, want an error", path)
	}
}

func TestFlagAndPathReachReader(t *testing.T) {
	exe, resolved := testBinary(t)
	lines := runChild(t, exe, childFlag)
	if len(lines) != 2 || lines[0] != "demo-client" || lines[1] != resolved {
		t.Fatalf("got %q, want demo-client and %q", lines, resolved)
	}
}

// okReader is a reader that needs no real process.
func okReader(int) (string, error) { return "/bin/parent", nil }

// testIdentity returns an Identity with no real read.
func testIdentity(flagName string) *Identity {
	return newIdentity(flagName, 42, okReader, okReader, io.Discard)
}

// clientRequest returns a call that names its client in _meta.
func clientRequest(name string) *mcp.CallToolRequest {
	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
		Meta: mcp.Meta{mcp.MetaKeyClientInfo: &mcp.Implementation{Name: name}},
	}}
}

func TestFlagWinsOverClient(t *testing.T) {
	req := clientRequest("claude-code")

	id := testIdentity("from-flag")
	if id.Observe(req.ClientInfo()) {
		t.Error("Observe reported a change")
	}
	if got := id.Name(); got != "from-flag" {
		t.Errorf("Name %q, want from-flag", got)
	}

	// With no flag, the same request does set the name.
	id = testIdentity("")
	if !id.Observe(req.ClientInfo()) {
		t.Error("no flag: Observe reported no change")
	}
	if got := id.Name(); got != "claude-code" {
		t.Errorf("no flag: Name %q, want claude-code", got)
	}
}

func TestNameWithNeitherIsUnknown(t *testing.T) {
	id := testIdentity("")
	if got := id.Name(); got != "unknown" {
		t.Fatalf("Name %q, want unknown", got)
	}
	req := &mcp.CallToolRequest{}
	if info := req.ClientInfo(); info != nil {
		t.Fatalf("ClientInfo %v, want nil", info)
	}
	for _, info := range []*mcp.Implementation{req.ClientInfo(), {Name: ""}} {
		if id.Observe(info) {
			t.Errorf("Observe(%v) reported a change", info)
		}
		if got := id.Name(); got != "unknown" {
			t.Errorf("after Observe(%v): Name %q, want unknown", info, got)
		}
	}
}

func TestObserveReportsChange(t *testing.T) {
	id := testIdentity("")
	steps := []struct {
		info     *mcp.Implementation
		changed  bool
		wantName string
	}{
		{&mcp.Implementation{Name: "a"}, true, "a"},
		{&mcp.Implementation{Name: "a"}, false, "a"},
		{&mcp.Implementation{Name: "b"}, true, "b"},
		{nil, false, "b"},
		{&mcp.Implementation{Name: ""}, false, "b"},
	}
	for i, s := range steps {
		if got := id.Observe(s.info); got != s.changed {
			t.Errorf("step %d: changed %v, want %v", i, got, s.changed)
		}
		if got := id.Name(); got != s.wantName {
			t.Errorf("step %d: Name %q, want %q", i, got, s.wantName)
		}
	}
}

// A client that calls itself unknown does not change Name, so no repeat hello.
func TestObserveUnknownIsNoChange(t *testing.T) {
	id := testIdentity("")
	if id.Observe(&mcp.Implementation{Name: "unknown"}) {
		t.Fatal("Observe reported a change")
	}
}

func TestObserveConcurrentUse(t *testing.T) {
	id := testIdentity("")
	names := []string{"a", "b", "c", "d"}
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Go(func() {
			for range 100 {
				id.Observe(&mcp.Implementation{Name: name})
				id.Name()
				id.Path()
			}
		})
	}
	wg.Wait()
	got := id.Name()
	if !strings.Contains(strings.Join(names, ""), got) || len(got) != 1 {
		t.Fatalf("Name %q, want one of %q", got, names)
	}
}

func TestReadPathOrder(t *testing.T) {
	errFirst := errors.New("first failed")
	errSecond := errors.New("second failed")
	cases := []struct {
		name          string
		first, second error
		want          string
		wantSecond    int
	}{
		{"primary ok", nil, errSecond, "/from/first", 0},
		{"primary fails", errFirst, nil, "/from/second", 1},
		{"both fail", errFirst, errSecond, "", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			const pid = 42
			firstCalls, secondCalls := 0, 0
			read := func(calls *int, path string, err error) func(int) (string, error) {
				return func(got int) (string, error) {
					*calls++
					if got != pid {
						t.Errorf("pid %d, want %d", got, pid)
					}
					if err != nil {
						return "", err
					}
					return path, nil
				}
			}
			got, err := readPath(pid, read(&firstCalls, "/from/first", c.first), read(&secondCalls, "/from/second", c.second), io.Discard)
			if got != c.want {
				t.Errorf("path %q, want %q", got, c.want)
			}
			if firstCalls != 1 || secondCalls != c.wantSecond {
				t.Errorf("calls %d and %d, want 1 and %d", firstCalls, secondCalls, c.wantSecond)
			}
			if c.want != "" {
				if err != nil {
					t.Errorf("error %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, errFirst) || !errors.Is(err, errSecond) {
				t.Errorf("error %v, want both errors", err)
			}
		})
	}
}

func TestFallbackResultWarns(t *testing.T) {
	failing := func(int) (string, error) { return "", errors.New("first call failed") }
	var stderr bytes.Buffer
	id := newIdentity("", 42, failing, okReader, &stderr)
	if got := id.Path(); got != "/bin/parent" {
		t.Errorf("Path %q, want /bin/parent", got)
	}
	if text := stderr.String(); !strings.Contains(text, "first call failed") || strings.Count(text, "\n") != 1 {
		t.Errorf("stderr %q, want one line with the error", text)
	}
}

func TestOrphanHasNoPath(t *testing.T) {
	var stderr bytes.Buffer
	id := newIdentity("", launchdPID, okReader, okReader, &stderr)
	if got := id.Path(); got != "" {
		t.Errorf("Path %q, want empty", got)
	}
	if text := stderr.String(); !strings.Contains(text, "the parent process is gone") {
		t.Errorf("stderr %q", text)
	}
}

func TestBothReadsFailLeavePathEmpty(t *testing.T) {
	const ppid = 42
	var pids []int
	failing := func(pid int) (string, error) {
		pids = append(pids, pid)
		return "", fmt.Errorf("read %d failed", len(pids))
	}
	var stderr bytes.Buffer
	id := newIdentity("", ppid, failing, failing, &stderr)
	if got := id.Path(); got != "" {
		t.Errorf("Path %q, want empty", got)
	}
	if len(pids) != 2 || pids[0] != ppid || pids[1] != ppid {
		t.Errorf("pids %v, want the parent id twice", pids)
	}
	text := stderr.String()
	if strings.Count(text, "\n") != 1 || !strings.HasSuffix(text, "\n") {
		t.Errorf("stderr %q, want one line", text)
	}
	for _, want := range []string{"read 1 failed", "read 2 failed"} {
		if !strings.Contains(text, want) {
			t.Errorf("stderr %q, want %q", text, want)
		}
	}
	if got := id.Name(); got != "unknown" {
		t.Errorf("Name %q, want unknown", got)
	}
	if !id.Observe(&mcp.Implementation{Name: "a"}) {
		t.Error("Observe reported no change")
	}
}

func TestParseProcArgs(t *testing.T) {
	argc := []byte{1, 0, 0, 0}
	cases := []struct {
		name    string
		in      []byte
		want    string
		wantErr bool
	}{
		{"nil", nil, "", true},
		{"3 bytes", argc[:3], "", true},
		{"4 bytes", argc, "", true},
		{"no NUL", append(argc[:4:4], "/bin/x"...), "", true},
		{"empty path", append(argc[:4:4], 0, '/', 'x', 0), "", true},
		{"plain path", append(argc[:4:4], "/bin/x\x00"...), "/bin/x", false},
		{"padding and argv", append(argc[:4:4], "/bin/x\x00\x00\x00\x00x\x00--flag\x00"...), "/bin/x", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseProcArgs(c.in)
			if (err != nil) != c.wantErr {
				t.Fatalf("error %v, want error %v", err, c.wantErr)
			}
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestCapName(t *testing.T) {
	const rocket = "\U0001F680" // 4 bytes.
	cases := []struct {
		name, in, want string
	}{
		{"empty", "", ""},
		{"at the limit", strings.Repeat("a", 256), strings.Repeat("a", 256)},
		{"one over", strings.Repeat("a", 257), strings.Repeat("a", 256)},
		{"rune ends at the limit", strings.Repeat("a", 252) + rocket + "b", strings.Repeat("a", 252) + rocket},
		{"rune across the cut, 1 byte in", strings.Repeat("a", 255) + rocket, strings.Repeat("a", 255)},
		{"rune across the cut, 2 bytes in", strings.Repeat("a", 254) + rocket, strings.Repeat("a", 254)},
		{"rune across the cut, 3 bytes in", strings.Repeat("a", 253) + rocket, strings.Repeat("a", 253)},
		{"only continuation bytes", strings.Repeat("\x80", 300), strings.Repeat("\x80", 256)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := capName(c.in)
			if got != c.want {
				t.Errorf("capName gave %d bytes, want %d", len(got), len(c.want))
			}
			if len(got) > maxNameBytes {
				t.Errorf("capName gave %d bytes, over the limit", len(got))
			}
			if c.in != "" && got == "" {
				t.Error("capName gave an empty name")
			}
			if utf8.ValidString(c.in) && !utf8.ValidString(got) {
				t.Error("capName cut a rune")
			}
		})
	}
}

func TestFlagNameCapped(t *testing.T) {
	id := testIdentity(strings.Repeat("a", 300))
	if got := len(id.Name()); got != maxNameBytes {
		t.Errorf("name has %d bytes, want %d", got, maxNameBytes)
	}
}

func TestObserveCapped(t *testing.T) {
	id := testIdentity("")
	if !id.Observe(&mcp.Implementation{Name: strings.Repeat("b", 300)}) {
		t.Fatal("Observe reported no change for a new name")
	}
	if got, want := id.Name(), strings.Repeat("b", maxNameBytes); got != want {
		t.Errorf("name has %d bytes, want %d", len(got), len(want))
	}
}

func TestObserveLongNameRepeatNoChange(t *testing.T) {
	id := testIdentity("")
	info := &mcp.Implementation{Name: strings.Repeat("c", 300)}
	if !id.Observe(info) {
		t.Fatal("Observe reported no change for a new name")
	}
	for range 3 {
		if id.Observe(info) {
			t.Fatal("Observe reported a change for a repeat of a long name")
		}
	}
}
