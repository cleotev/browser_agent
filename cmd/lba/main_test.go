package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
	"github.com/cleotev/browser_agent/test/fakeext"
)

// Safety rule: this package has no build tag, so an in-process run with register,
// unregister, uninstall, host, or an origin reaches the real Chrome folder or the
// real socket folder, and uninstall removes the real install of the person. This
// also holds for a case that must fail: run(["register", "extra"]) writes the real
// folder if the argument check ever breaks, and a near-miss origin does the same to
// the socket folder if the prefix check breaks. In-process run is only for no
// arguments, nope, and mcp. Every other case runs the lbatest binary through lbaCmd.
// Never run a release lba register, lba unregister, or lba uninstall from a test.

// binDir holds the lbatest binary, if a test built it.
var binDir string

// TestMain removes binDir, which outlives every test that uses the binary.
func TestMain(m *testing.M) {
	code := m.Run()
	os.RemoveAll(binDir)
	os.Exit(code)
}

// hostBin builds the lbatest binary on the first call and returns its path. A
// failed build fails every test that calls it.
var hostBin = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "lba")
	if err != nil {
		return "", err
	}
	binDir = dir
	bin := filepath.Join(dir, "lba")
	cmd := exec.Command("go", "build", "-tags", "lbatest", "-o", bin, "./cmd/lba")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %v\n%s", err, out)
	}
	return bin, nil
})

// wantUsage checks that args exit with 2 and print the usage.
func wantUsage(t *testing.T, args []string) {
	t.Helper()
	var stderr bytes.Buffer
	if got := run(args, &stderr); got != 2 {
		t.Errorf("run(%q) = %d, want 2", args, got)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Errorf("stderr = %q, want usage", stderr.String())
	}
}

func TestRunNoArgs(t *testing.T) { wantUsage(t, nil) }

func TestRunUnknownMode(t *testing.T) { wantUsage(t, []string{"nope"}) }

// usageModes returns the first word of each line of the help text after its first line:
// the modes, in their order.
func usageModes() []string {
	var modes []string
	for _, line := range strings.Split(strings.TrimSuffix(usage, "\n"), "\n")[1:] {
		modes = append(modes, strings.Fields(line)[0])
	}
	return modes
}

// The help text has one line for each mode (spec 17.6, S7).
func TestUsageNamesEachMode(t *testing.T) {
	if want := []string{"mcp", "register", "unregister", "version", "uninstall", "doctor", "host"}; !strings.HasPrefix(usage, "usage: lba <mode>\n") || !slices.Equal(usageModes(), want) {
		t.Errorf("usage = %q, want the line usage: lba <mode> and one line for each of %q", usage, want)
	}
}

// lba version prints four lines on stdout (spec 17.6, S8), and it takes no other
// argument. TestVersionStamp has the values of a build with a stamp.
func TestVersionCommand(t *testing.T) {
	root := newRoot(t)
	if got, want := wantOK(t, lbaCmd(t, root, "version")), versionText(version.Release, "none"); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	wantCmdUsage(t, lbaCmd(t, root, "version", "x"))
}

// lba uninstall is wired into run, and it fills its paths from internal/paths: under a
// test root, a register and then an uninstall leave no registration file, and the
// output has the first line of what stays (spec 17.6, S10 and E5). A usage error is
// one line and the exit code 2. The rules of the command have their table test in
// internal/uninstall. This test is here for the exit code of the program and for the
// two parts that the table test cannot reach (spec 10.1, rule 7).
func TestUninstallCommand(t *testing.T) {
	root := chromeRoot(t)
	for _, args := range [][]string{{"uninstall", "x"}, {"uninstall", "--remove-logs", "--keep-logs"}} {
		code, stdout, stderr := runLba(t, lbaCmd(t, root, args...))
		if code != 2 || stdout != "" {
			t.Errorf("lba %q: exit code = %d, stdout = %q, want 2 and no stdout", args, code, stdout)
		}
		wantOneLine(t, stderr, "uninstall")
	}

	file := regFile(root)
	wantOK(t, lbaCmd(t, root, "register"))
	stdout := wantOK(t, lbaCmd(t, root, "uninstall", "--keep-logs"))
	wantMissing(t, file)
	const head = "These parts stay. The uninstall guide has the step for each (" + version.DocsBase + "UNINSTALL.md):\n"
	if !strings.HasPrefix(stdout, "removed "+file+"\n") || !strings.Contains(stdout, head) {
		t.Errorf("stdout = %q, want the removed line of %s and the line %q", stdout, file, head)
	}
	if got, want := wantOK(t, lbaCmd(t, root, "uninstall")), "LBA is not installed for this user.\n"; got != want {
		t.Errorf("second run: stdout = %q, want %q", got, want)
	}
}

// lba doctor runs its checks as the mode doctor of the program, with the exit code of
// a fault, and bad doctor flags/arguments exit with 2 and a one-line stderr error.
// An empty root gives the fault of the registration file, and a plain run leaves the
// root empty. internal/doctor has the table test of each line.
func TestDoctorCommand(t *testing.T) {
	root := newRoot(t)
	for _, args := range [][]string{{"doctor", "x"}, {"doctor", "--yes"}} {
		code, stdout, stderr := runLba(t, lbaCmd(t, root, args...))
		if code != 2 || stdout != "" {
			t.Errorf("lba %q: exit code = %d, stdout = %q, want 2 and no stdout", args, code, stdout)
		}
		wantOneLine(t, stderr, "doctor")
	}
	code, stdout, stderr := runLba(t, lbaCmd(t, root, "doctor"))
	if code != 1 || stderr != "" {
		t.Errorf("exit code = %d, stderr = %q, want 1 and no stderr", code, stderr)
	}
	for _, part := range []string{"ok program: lba " + version.Release + ", protocol ", "\nfault registration: no file at " + regFile(root) + "\n",
		"\nThe fault guide has more steps: " + version.DocsBase + "FAULTS.md\n"} {
		if !strings.Contains(stdout, part) {
			t.Errorf("stdout = %q, want %q", stdout, part)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("the root holds %v, %v after lba doctor, want nothing", entries, err)
	}

	// --fix-secrets suggests without modifying in non-TTY, and --fix-secrets --yes rewrites.
	cfgDir := filepath.Join(root, "config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	accounts := filepath.Join(cfgDir, "accounts.md")
	writeFile(t, accounts, "## example.com\n- **Password**: CLI-Secret-123\n", 0o600)
	_, stdout, stderr = runLba(t, lbaCmd(t, root, "doctor", "--fix-secrets"))
	if stderr != "" || !strings.Contains(stdout, "  suggest: - **Password**: ***  ->  - **Password:** ***\n") {
		t.Errorf("doctor --fix-secrets: stderr = %q, stdout =\n%s", stderr, stdout)
	}
	if strings.Contains(stdout, "CLI-Secret-123") {
		t.Errorf("doctor --fix-secrets leaked secret value:\n%s", stdout)
	}
	_, stdout, stderr = runLba(t, lbaCmd(t, root, "doctor", "--fix-secrets", "--yes"))
	if stderr != "" || !strings.Contains(stdout, "ok secrets file: applied 1 formatting fix to "+accounts+"\n") {
		t.Errorf("doctor --fix-secrets --yes: stderr = %q, stdout =\n%s", stderr, stdout)
	}
	raw, err := os.ReadFile(accounts)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "## example.com\n- **Password:** CLI-Secret-123\n" {
		t.Errorf("accounts.md after --fix-secrets --yes = %q", string(raw))
	}
}

// versionText is what lba version prints for a release version and a commit. The
// program under test is a build of the toolchain that runs this test.
func versionText(release, commit string) string {
	return fmt.Sprintf("lba %s\ncommit %s\nprotocol %d\ngo %s\n",
		release, commit, proto.ProtocolVersion, strings.TrimPrefix(runtime.Version(), "go"))
}

// lbaBin returns the path of the lbatest binary.
func lbaBin(t *testing.T) string {
	t.Helper()
	needTool(t, "go")
	bin, err := hostBin()
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

// newRoot makes a test root. It is short, as the rule in internal/paths says.
func newRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "lba")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	return root
}

// chromeRoot makes a test root with a fake Chrome program at <root>/bin/chrome, the path
// that paths.ChromePath gives there, so lba register prints no warning. newRoot stays a
// root with no Chrome program.
func chromeRoot(t *testing.T) string {
	t.Helper()
	root := newRoot(t)
	writeFile(t, chromePath(root), "", 0o755)
	return root
}

// lbaCmd returns a command of the lbatest binary with args. All of its paths are
// under root. It clears LBA_TEST_CHROME_HOME because that value wins over the root,
// so a value from an outer gate run would otherwise leak in.
func lbaCmd(t *testing.T, root string, args ...string) *exec.Cmd {
	t.Helper()
	bin := lbaBin(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "LBA_TEST_ROOT="+root, "LBA_TEST_CHROME_HOME=")
	return cmd
}

// hostCmd returns a command of the lbatest binary with args and its new test root.
// An untagged run(["host"]) or run(["mcp"]) would touch the real socket folder.
func hostCmd(t *testing.T, args ...string) (*exec.Cmd, string) {
	t.Helper()
	root := newRoot(t)
	return lbaCmd(t, root, args...), root
}

// runLba runs cmd and returns its exit code, stdout, and stderr. It fails the test
// if cmd cannot start.
func runLba(t *testing.T, cmd *exec.Cmd) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

// wantOK runs cmd, checks that it exits with 0 and prints nothing on stderr, and
// returns its stdout.
func wantOK(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	code, stdout, stderr := runLba(t, cmd)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0, stderr %q", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	return stdout
}

// wantOneLine checks that stderr is one line that starts with lba and the mode.
func wantOneLine(t *testing.T, stderr, mode string) {
	t.Helper()
	if !strings.HasPrefix(stderr, "lba "+mode+": ") || strings.Count(stderr, "\n") != 1 ||
		!strings.HasSuffix(stderr, "\n") {
		t.Errorf("stderr = %q, want one line that starts with lba %s:", stderr, mode)
	}
}

// wantCmdUsage runs cmd and checks that it exits with 2 and prints only the usage.
func wantCmdUsage(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	code, stdout, stderr := runLba(t, cmd)
	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if stderr != usage {
		t.Errorf("stderr = %q, want %q", stderr, usage)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
}

// wantMissing checks that nothing exists at path.
func wantMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: got %v, want no such file", path, err)
	}
}

// regFile returns the registration file under a test root.
func regFile(root string) string {
	return install.File(filepath.Join(root, "chrome", "NativeMessagingHosts"))
}

// hostFile is the part of the registration file that these tests read. The
// install package exports no type for it. Decode the file to compare a path,
// because the encoder escapes some characters.
type hostFile struct {
	Path           string   `json:"path"`
	AllowedOrigins []string `json:"allowed_origins"`
}

func readHostFile(t *testing.T, file string) hostFile {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var m hostFile
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return m
}

func TestHostModeExitsOnStdinClose(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"host word", []string{"host"}},
		{"origin", []string{install.Origin}},
		{"origin with a trailing argument", []string{install.Origin, "--parent-window=0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd, root := hostCmd(t, tc.args...)
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if err := stdin.Close(); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err != nil {
				t.Fatalf("wait: %v, stderr %q", err, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			fi, err := os.Stat(filepath.Join(root, "state", "sock"))
			if err != nil {
				t.Fatal(err)
			}
			if got := fi.Mode().Perm(); got != 0o700 {
				t.Errorf("socket folder mode = %04o, want 0700", got)
			}
		})
	}
}

// An argument close to an origin has no origin prefix. So it is a usage error with the
// code 2, not a refused origin, and it must not start the host.
func TestNearOriginIsUsage(t *testing.T) {
	for _, arg := range []string{"chrome-extension:/abc/", "Chrome-Extension://abc/", "xchrome-extension://abc/", ""} {
		t.Run(arg, func(t *testing.T) {
			cmd, root := hostCmd(t, arg)
			wantCmdUsage(t, cmd)
			wantMissing(t, filepath.Join(root, "state"))
		})
	}
}

// An origin that is not the origin of the LBA extension must not start the host: one
// line on stderr, the code 1, and no folder (spec 17.6, S7).
func TestOtherOriginIsRefused(t *testing.T) {
	for _, arg := range []string{
		"chrome-extension://abc/",
		"chrome-extension://",
		install.OriginPrefix + "fakeext/", // The origin of test/fakeext before #494.
		install.OriginPrefix + strings.Repeat("a", 32) + "/",
		strings.TrimSuffix(install.Origin, "/"), // Chrome gives the slash (row K13).
	} {
		t.Run(arg, func(t *testing.T) {
			cmd, root := hostCmd(t, arg)
			code, stdout, stderr := runLba(t, cmd)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if want := "lba host: this origin is not the LBA extension\n"; stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			wantMissing(t, filepath.Join(root, "state"))
		})
	}
}

func TestRegisterCommand(t *testing.T) {
	root := chromeRoot(t)
	file := regFile(root)
	stdout := wantOK(t, lbaCmd(t, root, "register"))
	bin := lbaBin(t)
	if want := fmt.Sprintf("registered %s in %s\n", bin, file); stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if got := readHostFile(t, file).Path; got != bin {
		t.Errorf("path = %q, want %q", got, bin)
	}
}

// With no Chrome program, lba register still writes the file and exits 0, and it prints
// the warning of spec 17.6, S7, on stderr. The text is the contract, so the test has it
// and not the constant.
func TestRegisterWarnsWithoutChrome(t *testing.T) {
	for _, tc := range []struct {
		name       string
		root       func(*testing.T) string
		wantStderr string
	}{
		{"no Chrome", newRoot, "lba register: warning: Google Chrome is not in /Applications. Install Google Chrome, then start it.\n"},
		{"Chrome", chromeRoot, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := tc.root(t)
			bin := lbaBin(t)
			code, stdout, stderr := runLba(t, lbaCmd(t, root, "register"))
			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if want := fmt.Sprintf("registered %s in %s\n", bin, regFile(root)); stdout != want {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
			if stderr != tc.wantStderr {
				t.Errorf("stderr = %q, want %q", stderr, tc.wantStderr)
			}
			if got := readHostFile(t, regFile(root)).Path; got != bin {
				t.Errorf("path = %q, want %q", got, bin)
			}
		})
	}
}

// The child can report the /private form of the temp folder, because exec.Cmd does
// not set PWD when Env is set. So the test compares files, not strings.
func TestRegisterFromRelativePath(t *testing.T) {
	root := chromeRoot(t)
	bin := lbaBin(t)
	dir := filepath.Dir(bin)
	cmd := lbaCmd(t, root, "register")
	// filepath.Join would clean this path, and the test needs the "..".
	rel := "../" + filepath.Base(dir) + "/lba"
	cmd.Path, cmd.Args[0], cmd.Dir = rel, rel, dir
	stdout := wantOK(t, cmd)

	file := regFile(root)
	got := readHostFile(t, file).Path
	if !filepath.IsAbs(got) {
		t.Errorf("path = %q, want an absolute path", got)
	}
	if want := fmt.Sprintf("registered %s in %s\n", got, file); stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	wantSameFile(t, got, bin)
}

// A lexical clean of link/../lba gives a path beside the link, not beside the link
// target. The registered path must still name the program that ran. Go takes the
// working folder from PWD if it is valid, so PWD must name the link to show this.
func TestRegisterFromLinkedFolder(t *testing.T) {
	root := chromeRoot(t)
	sub := filepath.Join(root, "data", "sub")
	home := filepath.Join(root, "home")
	for _, dir := range []string{sub, home} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, "link")
	if err := os.Symlink(sub, link); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "data", "lba")
	if err := os.Symlink(lbaBin(t), bin); err != nil {
		t.Fatal(err)
	}
	cmd := lbaCmd(t, root, "register")
	cmd.Path, cmd.Args[0], cmd.Dir = "../lba", "../lba", link
	cmd.Env = append(cmd.Env, "PWD="+link)
	wantOK(t, cmd)
	wantSameFile(t, readHostFile(t, regFile(root)).Path, bin)
}

// wantSameFile checks that the two paths name one file.
func wantSameFile(t *testing.T, got, want string) {
	t.Helper()
	gotInfo, err := os.Stat(got)
	if err != nil {
		t.Fatal(err)
	}
	wantInfo, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(gotInfo, wantInfo) {
		t.Errorf("path %q is not the file %q", got, want)
	}
}

// A run through a link must register the link. An upgrade behind a stable link then
// keeps working. TestRegisterKeepsSymlinkPath in internal/install does not run
// os.Executable, so only this test covers the path that Chrome really gets.
func TestRegisterFromSymlink(t *testing.T) {
	root := chromeRoot(t)
	link := filepath.Join(root, "lba")
	if err := os.Symlink(lbaBin(t), link); err != nil {
		t.Fatal(err)
	}
	cmd := lbaCmd(t, root, "register")
	cmd.Path, cmd.Args[0] = link, link
	wantOK(t, cmd)
	if got := readHostFile(t, regFile(root)).Path; got != link {
		t.Errorf("path = %q, want the link %q", got, link)
	}
}

// A scratch home runs the real Chrome, so a computer with no Chrome gets the warning.
func TestRegisterScratchHome(t *testing.T) {
	root := newRoot(t)
	home := newRoot(t)
	cmd := lbaCmd(t, root, "register")
	cmd.Env = append(cmd.Env, "LBA_TEST_CHROME_HOME="+home) // The last value wins.
	if code, _, stderr := runLba(t, cmd); code != 0 || (stderr != "" && stderr != registerNoChrome) {
		t.Fatalf("exit code = %d, stderr = %q, want 0 and no stderr or the warning %q", code, stderr, registerNoChrome)
	}

	dir := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "NativeMessagingHosts")
	if got, bin := readHostFile(t, install.File(dir)).Path, lbaBin(t); got != bin {
		t.Errorf("path = %q, want %q", got, bin)
	}
	wantMissing(t, filepath.Join(root, "chrome"))
}

func TestUnregisterCommandTwice(t *testing.T) {
	root := chromeRoot(t)
	file := regFile(root)
	wantOK(t, lbaCmd(t, root, "register"))
	for _, want := range []string{"removed " + file + "\n", "not registered: " + file + "\n"} {
		if stdout := wantOK(t, lbaCmd(t, root, "unregister")); stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
		wantMissing(t, file)
	}
}

func TestRegistrationExtraArg(t *testing.T) {
	for _, mode := range []string{"register", "unregister"} {
		t.Run(mode, func(t *testing.T) {
			root := newRoot(t)
			file := regFile(root)
			wantCmdUsage(t, lbaCmd(t, root, mode, "extra"))
			wantMissing(t, filepath.Join(root, "chrome"))

			const old = "old content\n"
			writeFile(t, file, old, 0o644)
			wantCmdUsage(t, lbaCmd(t, root, mode, "extra"))
			got, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != old {
				t.Errorf("file = %q, want %q", got, old)
			}
		})
	}
}

// A regular file at root/chrome stops both commands: a folder cannot go under it.
func TestRegistrationFailureExitsOne(t *testing.T) {
	for _, mode := range []string{"register", "unregister"} {
		t.Run(mode, func(t *testing.T) {
			root := newRoot(t)
			writeFile(t, filepath.Join(root, "chrome"), "", 0o644)
			code, stdout, stderr := runLba(t, lbaCmd(t, root, mode))
			if code != 1 {
				t.Errorf("exit code = %d, want 1, stderr %q", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			wantOneLine(t, stderr, mode)
		})
	}
}

// The host takes path and allowed_origins from the file that register wrote, and
// runs as Chrome runs it. A usage exit would fail here as an exit error.
func TestRegisteredHostStartsLikeChrome(t *testing.T) {
	root := chromeRoot(t)
	wantOK(t, lbaCmd(t, root, "register"))
	m := readHostFile(t, regFile(root))

	// ServeHost sets no environment, so the host inherits these.
	t.Setenv("LBA_TEST_ROOT", root)
	t.Setenv("LBA_TEST_CHROME_HOME", "")

	ext, err := fakeext.New(fakeext.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- ext.ServeHost(ctx, m.Path, m.AllowedOrigins...) }()

	// CloseLink with no open link does nothing, so the host must be up first. Any
	// end of the host here is a failure, even a clean one.
	sock := filepath.Join(root, "state", "sock")
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	limit := time.After(5 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("host ended before it made %s: %v", sock, err)
		case <-limit:
			t.Fatalf("host did not make %s in 5 s", sock)
		case <-tick.C:
		}
	}

	ext.CloseLink()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("host end: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ServeHost did not return 5 s after CloseLink")
	}
}

func TestHostModeBadFrameExitsOne(t *testing.T) {
	cmd, _ := hostCmd(t, "host")
	cmd.Stdin = bytes.NewReader([]byte{1, 0}) // A header cut short.
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Run()
	if got := cmd.ProcessState.ExitCode(); got != 1 {
		t.Errorf("exit code = %d, want 1, stderr %q", got, stderr.String())
	}
	wantOneLine(t, stderr.String(), "host")
}

// A full stderr pipe must not hold the host past Chrome's limit of 2 seconds.
func TestHostModeFullStderrStillExits(t *testing.T) {
	cmd, _ := hostCmd(t, "host")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	for _, size := range []int{4096, 1} { // Single bytes fill what a partial write left.
		w.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
		for err == nil {
			_, err = w.Write(make([]byte, size))
		}
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal(err)
		}
		err = nil
	}
	w.SetWriteDeadline(time.Time{})

	cmd.Stdin = bytes.NewReader([]byte{1, 0}) // A header cut short.
	cmd.Stderr = w
	start := time.Now()
	cmd.Run()
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("host took %v to exit, want at most 2 s", took)
	}
	if got := cmd.ProcessState.ExitCode(); got != 1 {
		t.Errorf("exit code = %d, want 1", got)
	}
}

// A flag error returns before any path is read, so these two run in this process.
func TestRunMCPBadFlag(t *testing.T) {
	var stderr bytes.Buffer
	if got := run([]string{"mcp", "--nope"}, &stderr); got != 2 {
		t.Errorf("run = %d, want 2", got)
	}
	if !strings.Contains(stderr.String(), "-nope") {
		t.Errorf("stderr = %q, want the flag name", stderr.String())
	}
}

func TestRunMCPHelp(t *testing.T) {
	var stderr bytes.Buffer
	if got := run([]string{"mcp", "--help"}, &stderr); got != 0 {
		t.Errorf("run = %d, want 0", got)
	}
	if !strings.Contains(stderr.String(), "-client-name") {
		t.Errorf("stderr = %q, want the flags", stderr.String())
	}
}

// fileGone reports whether path does not exist.
func fileGone(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err != nil
}

// waitFor polls cond up to limit.
func waitFor(t *testing.T, limit time.Duration, want string, cond func() bool) {
	t.Helper()
	end := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(end) {
			t.Fatalf("want %s: not within %v", want, limit)
		}
		time.Sleep(time.Millisecond)
	}
}

// startMCP starts the mcp mode and waits for its socket file. The stdin pipe stays
// open until the test closes it, because EOF ends the daemon.
func startMCP(t *testing.T) (cmd *exec.Cmd, stdin io.WriteCloser, sock string, stderr *bytes.Buffer) {
	t.Helper()
	cmd, root := hostCmd(t, "mcp")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close() })
	stderr = &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	sock = filepath.Join(root, "state", "sock", strconv.Itoa(cmd.Process.Pid)+".sock")
	waitFor(t, 5*time.Second, "the socket file", func() bool { return !fileGone(t, sock) })
	return cmd, stdin, sock, stderr
}

func TestMCPModeExitsOnStdinClose(t *testing.T) {
	cmd, stdin, sock, stderr := startMCP(t)
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait: %v, stderr %q", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	if !fileGone(t, sock) {
		t.Error("socket file is still there")
	}
}

func TestMCPModeSignalRemovesSocket(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			cmd, _, sock, stderr := startMCP(t)
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			waitFor(t, 500*time.Millisecond, "no socket file", func() bool { return fileGone(t, sock) })
			if err := cmd.Wait(); err != nil {
				t.Fatalf("wait: %v, stderr %q", err, stderr.String())
			}
		})
	}
}

func TestMCPModeBadRootExitsOne(t *testing.T) {
	cmd, root := hostCmd(t, "mcp")
	cmd.Env = append(cmd.Env, "LBA_TEST_ROOT="+filepath.Join(root, strings.Repeat("x", 100)))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Run()
	if got := cmd.ProcessState.ExitCode(); got != 1 {
		t.Errorf("exit code = %d, want 1, stderr %q", got, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "lba mcp:") {
		t.Errorf("stderr = %q, want one line that starts with lba mcp:", stderr.String())
	}
}
