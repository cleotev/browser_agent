package uninstall

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/cleotev/browser_agent/internal/install"
)

// Safety rule: each test works only on the paths of a folder that it makes. No test
// calls Main or realEnv: without a test root, their paths are the real folders of the
// user, and the command removes files. A test runs the command through mainWith with
// the Env of its own folder.

// staysHead is the first line of what stays, with the address of the guide as a
// literal text. So a change of version.DocsBase fails the test (plan AM54).
const staysHead = "These parts stay. The uninstall guide has the step for each (https://github.com/cleotev/browser_agent/blob/main/docs/user/UNINSTALL.md):\n"

const (
	exePath  = "/opt/lba/bin/lba"
	liveLine = "lba uninstall: 1 MCP client sessions use LBA now.\n"
	e4Line   = "LBA is not installed for this user.\n"
	askText  = "Remove the audit log and the recordings? [y/N] "

	// stoppedName is the folder that a stopped run leaves in the state folder (AM58).
	stoppedName = "sock.removed"
)

// home is the folder of one case, with the Env of its paths and the output of the
// last run.
type home struct {
	t           *testing.T
	env         Env
	reg         string            // the registration file
	out, errOut bytes.Buffer      // of the last run
	stays       map[string]string // each file that the command never removes, with its bytes
	seen        <-chan error      // the result of watchWrite
}

// newHome makes the folder of one case, with the layout of a test root of
// internal/paths, and the files of E5 in it. The path is short, as the rule of the
// socket path in internal/paths says. It writes no part of an install.
func newHome(t *testing.T) *home {
	t.Helper()
	root, err := os.MkdirTemp("", "lba")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	state := filepath.Join(root, "state")
	h := &home{t: t, env: Env{
		RegistrationDir: filepath.Join(root, "chrome", "NativeMessagingHosts"),
		StateDir:        state,
		SocketDir:       filepath.Join(state, "sock"),
		AuditPath:       filepath.Join(state, "audit.jsonl"),
		AuditOldPath:    filepath.Join(state, "audit.jsonl.1"),
		PairingPath:     filepath.Join(state, "pairing.json"),
		PairingLockPath: filepath.Join(state, "pairing.lock"),
		RecordingsDir:   filepath.Join(state, "recordings"),
		ConfigDir:       filepath.Join(root, "config"),
		OrgPolicyPath:   filepath.Join(root, "organization", "policy.md"),
		Executable:      exePath,
		Dial:            dialUnix,
	}}
	h.reg = install.File(h.env.RegistrationDir)
	h.stays = map[string]string{
		filepath.Join(h.env.ConfigDir, "config"):      "screenshots = off\n",
		filepath.Join(h.env.ConfigDir, "policy.md"):   "## Block sites\n",
		filepath.Join(h.env.ConfigDir, "accounts.md"): "## example.com\n- **Password:** hunter2\n",
		h.env.OrgPolicyPath:                           "## Protected actions\n",
	}
	for path, text := range h.stays {
		h.write(path, text)
	}
	return h
}

// state returns the path of a name in the state folder.
func (h *home) state(name string) string { return filepath.Join(h.env.StateDir, name) }

// mkdir makes the folder at path with mode 0700.
func (h *home) mkdir(path string) {
	h.t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		h.t.Fatal(err)
	}
}

// write writes text to path and makes the folder of path.
func (h *home) write(path, text string) {
	h.t.Helper()
	h.mkdir(filepath.Dir(path))
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

// link makes a symbolic link at path that points to target.
func (h *home) link(target, path string) {
	h.t.Helper()
	if err := os.Symlink(target, path); err != nil {
		h.t.Fatal(err)
	}
}

// noWrite takes the write bit from the folder at path until the test ends, so a
// removal in it fails.
func (h *home) noWrite(path string) { h.chmod(path, 0o500) }

// noRead takes each bit from the folder at path until the test ends, so the command
// cannot read the folder and cannot see a file in it.
func (h *home) noRead(path string) { h.chmod(path, 0) }

// chmod gives the folder at path the mode until the test ends. A run as root ignores
// the mode, so the case is skipped there.
func (h *home) chmod(path string, mode fs.FileMode) {
	h.t.Helper()
	if os.Geteuid() == 0 {
		h.t.Skip("root ignores the mode of a folder")
	}
	if err := os.Chmod(path, mode); err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { os.Chmod(path, 0o700) })
}

// wantFault checks the output of a run that ended with one fault and removed
// nothing: no stdout, and one line on stderr that starts with the mode.
func (h *home) wantFault() {
	h.t.Helper()
	if got := h.errOut.String(); !strings.HasPrefix(got, "lba uninstall: ") || strings.Count(got, "\n") != 1 {
		h.t.Errorf("stderr = %q, want one line that starts with lba uninstall:", got)
	}
	h.wantOutput("", h.errOut.String())
}

// install writes the full install: the registration file, the empty socket folder,
// the pairing files with one temporary file, the audit log, and one recording.
func (h *home) install() {
	h.t.Helper()
	h.write(h.reg, "{}\n")
	h.mkdir(h.env.SocketDir)
	h.write(h.env.PairingPath, "{}\n")
	h.write(h.env.PairingLockPath, "")
	h.write(h.state("pairing-1.tmp"), "{")
	h.write(h.env.AuditPath, "{}\n")
	h.write(filepath.Join(h.env.RecordingsDir, "a.gif"), "GIF89a")
}

// listen starts a real Unix listener at path, as a live daemon has one.
func (h *home) listen(path string) {
	h.t.Helper()
	l, err := net.Listen("unix", path)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { l.Close() })
}

// deadSocket leaves a socket file with no listener at path, as a daemon that ended
// with no cleanup leaves one.
func (h *home) deadSocket(path string) {
	h.t.Helper()
	l, err := net.Listen("unix", path)
	if err != nil {
		h.t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
}

// watchWrite watches dir as the host does (internal/host/watch.go): the folder stays
// open, and kqueue reports a write of it. h.seen gets nil when a write comes and a
// scan of the path scan then finds no folder, which is what ends a live host. scan is
// the path of the socket folder, which the host reads, and dir is that folder or the
// renamed folder of a stopped run. A rename of dir is no write of it, so the write
// that the watch sees came after the rename.
func (h *home) watchWrite(dir, scan string) {
	h.t.Helper()
	fd, err := unix.Open(dir, unix.O_EVTONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		h.t.Fatal(err)
	}
	kq, err := unix.Kqueue()
	if err != nil {
		h.t.Fatal(err)
	}
	change := []unix.Kevent_t{{
		Ident:  uint64(fd),
		Filter: unix.EVFILT_VNODE,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
		Fflags: unix.NOTE_WRITE,
	}}
	if _, err := unix.Kevent(kq, change, nil, nil); err != nil {
		h.t.Fatal(err)
	}
	seen := make(chan error, 1)
	h.seen = seen
	go func() {
		defer unix.Close(fd)
		defer unix.Close(kq)
		events := make([]unix.Kevent_t, 1)
		n, err := unix.Kevent(kq, nil, events, &unix.Timespec{Sec: 5})
		for errors.Is(err, unix.EINTR) {
			n, err = unix.Kevent(kq, nil, events, &unix.Timespec{Sec: 5})
		}
		switch {
		case err != nil:
			seen <- err
		case n == 0:
			seen <- errors.New("the watch saw no write of the folder in 5 s")
		default:
			if _, err := os.ReadDir(scan); !errors.Is(err, fs.ErrNotExist) {
				err = fmt.Errorf("at the write, a scan of %s gives %v, want not exist", scan, err)
				seen <- err
				return
			}
			seen <- nil
		}
	}()
}

// run runs the command with args on the folder of the case and returns the exit
// code. The output is in h.out and h.errOut.
func (h *home) run(args ...string) int {
	h.t.Helper()
	h.out.Reset()
	h.errOut.Reset()
	return mainWith(args, &h.out, &h.errOut, func() (Env, error) { return h.env, nil })
}

// wantRun runs the command and checks the exit code, stdout, and stderr.
func (h *home) wantRun(code int, stdout, stderr string, args ...string) {
	h.t.Helper()
	if got := h.run(args...); got != code {
		h.t.Errorf("lba uninstall %q = %d, want %d, stderr %q", args, got, code, h.errOut.String())
	}
	h.wantOutput(stdout, stderr)
}

// wantOutput checks stdout and stderr of the last run.
func (h *home) wantOutput(stdout, stderr string) {
	h.t.Helper()
	if got := h.out.String(); got != stdout {
		h.t.Errorf("stdout:\n%s\nwant:\n%s", got, stdout)
	}
	if got := h.errOut.String(); got != stderr {
		h.t.Errorf("stderr:\n%s\nwant:\n%s", got, stderr)
	}
}

// staysText returns the lines of what stays (E5) for this folder.
func (h *home) staysText() string {
	return staysHead +
		"  the LBA extension and its stored answers, in each Chrome profile\n" +
		"  the entry of LBA in each MCP client. A client with an entry starts LBA again.\n" +
		"  the program file: " + exePath + "\n" +
		"  the config folder: " + h.env.ConfigDir + " (config, policy.md, accounts.md)\n" +
		"  the organization policy file: " + h.env.OrgPolicyPath + "\n"
}

// wantGone fails the test if something is at one of the paths.
func (h *home) wantGone(list ...string) {
	h.t.Helper()
	for _, path := range list {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			h.t.Errorf("Lstat(%q) gives %v, want not exist", path, err)
		}
	}
}

// wantThere fails the test if nothing is at one of the paths.
func (h *home) wantThere(list ...string) {
	h.t.Helper()
	for _, path := range list {
		if _, err := os.Lstat(path); err != nil {
			h.t.Errorf("%s is gone, want it there: %v", path, err)
		}
	}
}

// wantStays fails the test if a file that the command never removes (E5) does not
// have its bytes.
func (h *home) wantStays() {
	h.t.Helper()
	for path, want := range h.stays {
		got, err := os.ReadFile(path)
		if err != nil {
			h.t.Errorf("a file of E5 is gone: %v", err)
		} else if string(got) != want {
			h.t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

// removed returns one removed line for each path.
func removed(list ...string) string {
	var b strings.Builder
	for _, path := range list {
		b.WriteString("removed " + path + "\n")
	}
	return b.String()
}

// runCase is one row of TestRun. make writes the state before the run, and nil is
// the full install. The run has args, and stdin as the input of the person when
// terminal is true. check reads the state after the run, and it can run the command
// again.
type runCase struct {
	name     string
	make     func(h *home)
	args     []string
	terminal bool
	stdin    string
	code     int
	check    func(h *home)
}

// The rules of lba uninstall (spec 17.6, S10 and E1 to E5; plan AM22, AM54, and AM58),
// each in a folder of its own.
func TestRun(t *testing.T) {
	cases := []runCase{
		{
			// Each line of a first run, in the order of E1. The state folder stays
			// with the logs, and the output says so. The flag asks no question.
			name:     "full install, keep logs",
			args:     []string{"--keep-logs"},
			terminal: true,
			stdin:    "y\n",
			check: func(h *home) {
				h.wantOutput(removed(h.reg)+
					"kept "+h.env.AuditPath+"\n"+
					"kept "+h.env.RecordingsDir+"\n"+
					removed(h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"))+
					"kept "+h.env.StateDir+": it is not empty\n"+
					h.staysText(), "")
				h.wantGone(h.reg, h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"), h.state(stoppedName))
				h.wantThere(h.env.AuditPath, filepath.Join(h.env.RecordingsDir, "a.gif"), h.env.RegistrationDir)
			},
		},
		{
			name: "remove logs",
			make: func(h *home) {
				h.install()
				h.write(h.env.AuditOldPath, "{}\n")
			},
			args:     []string{"--remove-logs"},
			terminal: true, // The flag asks no question.
			check: func(h *home) {
				h.wantOutput(removed(h.reg, h.env.AuditPath, h.env.AuditOldPath, h.env.RecordingsDir,
					h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"), h.env.StateDir)+
					h.staysText(), "")
				h.wantGone(h.env.StateDir)
			},
		},
		{
			name: "no terminal and no flag",
			check: func(h *home) {
				h.wantOutput(removed(h.reg)+
					"kept "+h.env.AuditPath+"\n"+
					"kept "+h.env.RecordingsDir+"\n"+
					removed(h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"))+
					"kept "+h.env.StateDir+": it is not empty\n"+
					h.staysText(), "")
			},
		},
		{
			// A recordings folder that is a symbolic link loses only the link.
			name: "recordings link",
			make: func(h *home) {
				h.write(h.reg, "{}\n")
				h.write(filepath.Join(h.env.ConfigDir, "gifs", "a.gif"), "GIF89a")
				h.mkdir(h.env.StateDir)
				h.link(filepath.Join(h.env.ConfigDir, "gifs"), h.env.RecordingsDir)
			},
			args: []string{"--remove-logs"},
			check: func(h *home) {
				h.wantOutput(removed(h.reg, h.env.RecordingsDir, h.env.StateDir)+h.staysText(), "")
				h.wantThere(filepath.Join(h.env.ConfigDir, "gifs", "a.gif"))
			},
		},
		{
			// E1: the registration file goes first. When it does not go, Chrome can
			// still start a host, so nothing else goes.
			name: "order",
			make: func(h *home) {
				h.install()
				h.noWrite(h.env.RegistrationDir)
			},
			args: []string{"--remove-logs"},
			code: 1,
			check: func(h *home) {
				h.wantFault()
				h.wantThere(h.reg, h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"),
					h.env.AuditPath, h.env.RecordingsDir)
			},
		},
		{
			// A registration file that the command cannot see is no "not installed":
			// the run goes to the registration step, which names the fault.
			name: "registration folder with no access",
			make: func(h *home) {
				h.write(h.reg, "{}\n")
				h.noRead(h.env.RegistrationDir)
			},
			code: 1,
			check: func(h *home) {
				h.wantFault()
				os.Chmod(h.env.RegistrationDir, 0o700)
				h.wantThere(h.reg)
			},
		},
		{
			// A removal that fails after the registration step: one line on stderr,
			// each later step still runs, and the exit code is 1.
			name: "a removal fails",
			make: func(h *home) {
				h.install()
				h.noWrite(h.env.RecordingsDir)
			},
			args: []string{"--remove-logs"},
			code: 1,
			check: func(h *home) {
				if got := h.errOut.String(); !strings.HasPrefix(got, "lba uninstall: ") || strings.Count(got, "\n") != 1 {
					h.t.Errorf("stderr = %q, want one line that starts with lba uninstall:", got)
				}
				h.wantOutput(removed(h.reg, h.env.AuditPath,
					h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"))+
					"kept "+h.env.StateDir+": it is not empty\n"+
					h.staysText(), h.errOut.String())
				h.wantThere(filepath.Join(h.env.RecordingsDir, "a.gif"))
			},
		},
		{
			// E2. The dial of the command is the real one, on a real listener. A dead
			// socket beside it does not count.
			name: "live daemon",
			make: func(h *home) {
				h.install()
				h.listen(filepath.Join(h.env.SocketDir, "123.sock"))
				h.deadSocket(filepath.Join(h.env.SocketDir, "456.sock"))
			},
			terminal: true,
			stdin:    "y\n",
			code:     1,
			check: func(h *home) {
				h.wantOutput("", liveLine+"Close each MCP client that uses LBA, then run `lba uninstall` again.\n")
				h.wantThere(h.reg, filepath.Join(h.env.SocketDir, "123.sock"), filepath.Join(h.env.SocketDir, "456.sock"),
					h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"),
					h.env.AuditPath, filepath.Join(h.env.RecordingsDir, "a.gif"))

				h.wantRun(0, removed(h.reg, h.env.AuditPath, h.env.RecordingsDir,
					h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"), h.env.StateDir)+
					h.staysText(), liveLine+"--force: the command continues.\n", "--force", "--remove-logs")
				h.wantGone(h.env.StateDir)
			},
		},
		{
			// E2. A dial that fails, but not as the dial of a dead socket, is no proof
			// of a dead daemon: it counts as live.
			name: "socket with no answer",
			make: func(h *home) {
				h.install()
				h.write(filepath.Join(h.env.SocketDir, "123.sock"), "")
				h.env.Dial = func(path string) error {
					return &net.OpError{Op: "dial", Net: "unix", Err: os.NewSyscallError("connect", unix.EPERM)}
				}
			},
			args: []string{"--remove-logs"},
			code: 1,
			check: func(h *home) {
				h.wantOutput("", liveLine+"Close each MCP client that uses LBA, then run `lba uninstall` again.\n")
				h.wantThere(h.reg, filepath.Join(h.env.SocketDir, "123.sock"), h.env.PairingPath, h.env.AuditPath)
			},
		},
		{
			// E2. With a socket folder that it cannot read, the command cannot look
			// for a live daemon, so it removes nothing.
			name: "socket folder with no access",
			make: func(h *home) {
				h.install()
				h.listen(filepath.Join(h.env.SocketDir, "123.sock"))
				h.noRead(h.env.SocketDir)
			},
			args: []string{"--remove-logs"},
			code: 1,
			check: func(h *home) {
				h.wantFault()
				h.wantThere(h.reg, h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.env.AuditPath)
			},
		},
		{
			// A dead socket and a file that is no socket are no daemon.
			name: "dead socket",
			make: func(h *home) {
				h.install()
				h.deadSocket(filepath.Join(h.env.SocketDir, "456.sock"))
				h.write(filepath.Join(h.env.SocketDir, "789.sock"), "")
			},
			args: []string{"--remove-logs"},
			check: func(h *home) {
				h.wantOutput(removed(h.reg, h.env.AuditPath, h.env.RecordingsDir,
					h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"), h.env.StateDir)+
					h.staysText(), "")
				h.wantGone(h.env.StateDir)
			},
		},
		{
			// AM22, the form of the record of K8. The folder is empty, which is the
			// case where a plain removal is no write: the watch then sees nothing.
			name: "socket folder, the watch of a host",
			make: func(h *home) {
				h.install()
				h.watchWrite(h.env.SocketDir, h.env.SocketDir)
			},
			args: []string{"--keep-logs"},
			check: func(h *home) {
				if err := <-h.seen; err != nil {
					h.t.Error(err)
				}
				h.wantGone(h.env.SocketDir, h.state(stoppedName))
			},
		},
		{
			// A socket folder that is a symbolic link loses only the link.
			name: "socket folder link",
			make: func(h *home) {
				h.write(filepath.Join(h.env.ConfigDir, "socks", "note"), "x")
				h.mkdir(h.env.StateDir)
				h.link(filepath.Join(h.env.ConfigDir, "socks"), h.env.SocketDir)
			},
			check: func(h *home) {
				h.wantOutput(removed(h.env.SocketDir, h.env.StateDir)+h.staysText(), "")
				h.wantThere(filepath.Join(h.env.ConfigDir, "socks", "note"))
			},
		},
		{
			// E4. The second run asks no question, also on a terminal.
			name:     "second run",
			args:     []string{"--keep-logs"},
			terminal: true,
			stdin:    "y\n",
			check: func(h *home) {
				h.wantRun(0, e4Line+"The audit log and the recordings stay in "+h.env.StateDir+
					". `lba uninstall --remove-logs` removes them.\n", "")
				h.wantThere(h.env.AuditPath, filepath.Join(h.env.RecordingsDir, "a.gif"))

				h.wantRun(0, removed(h.env.AuditPath, h.env.RecordingsDir, h.env.StateDir)+e4Line, "", "--remove-logs")
				h.wantGone(h.env.StateDir)
				h.wantRun(0, e4Line, "")
			},
		},
		{
			name: "empty folder",
			make: func(h *home) {},
			check: func(h *home) {
				h.wantOutput(e4Line, "")
				// The state folder goes only when it is empty, also in a second run.
				h.write(h.state("note"), "x")
				h.wantRun(0, "kept "+h.env.StateDir+": it is not empty\n"+e4Line, "", "--remove-logs")
				h.wantThere(h.state("note"))
			},
		},
		{
			name:     "minimal: only the registration file",
			make:     func(h *home) { h.write(h.reg, "{}\n") },
			terminal: true, // With no log, the command asks no question.
			check: func(h *home) {
				h.wantOutput(removed(h.reg)+h.staysText(), "")
				h.wantGone(h.reg)
			},
		},
		{
			// AM58: a run that was stopped between the rename and the removal.
			name: "stopped run: only sock.removed",
			make: func(h *home) { h.write(filepath.Join(h.state(stoppedName), "1.sock"), "") },
			check: func(h *home) {
				h.wantOutput(removed(h.state(stoppedName), h.env.StateDir)+h.staysText(), "")
				h.wantGone(h.env.StateDir)
			},
		},
		{
			// AM58: a run that was stopped after the rename and before the write. Its
			// host still watches the renamed folder, and a plain removal of the empty
			// folder is no write. So the folder goes with a write, as in a full run.
			name: "stopped run: the watch of a host",
			make: func(h *home) {
				h.mkdir(h.state(stoppedName))
				h.watchWrite(h.state(stoppedName), h.env.SocketDir)
			},
			check: func(h *home) {
				if err := <-h.seen; err != nil {
					h.t.Error(err)
				}
				h.wantOutput(removed(h.state(stoppedName), h.env.StateDir)+h.staysText(), "")
			},
		},
		{
			// AM58: a stopped run with a new install beside it. The old folder goes
			// before the rename.
			name: "stopped run beside an install",
			make: func(h *home) {
				h.install()
				h.write(filepath.Join(h.state(stoppedName), "1.sock"), "")
			},
			args: []string{"--remove-logs"},
			check: func(h *home) {
				h.wantOutput(removed(h.reg, h.env.AuditPath, h.env.RecordingsDir, h.state(stoppedName),
					h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath, h.state("pairing-1.tmp"), h.env.StateDir)+
					h.staysText(), "")
			},
		},
		{
			// AM58: the temporary file of a stopped lba register goes, and the file of
			// another program stays.
			name: "stale temp file",
			make: func(h *home) {
				h.write(h.reg, "{}\n")
				h.write(filepath.Join(h.env.RegistrationDir, "lba.host-1.tmp"), "{")
				h.write(filepath.Join(h.env.RegistrationDir, "com.example.other.json"), "other")
			},
			check: func(h *home) {
				h.wantOutput(removed(h.reg, filepath.Join(h.env.RegistrationDir, "lba.host-1.tmp"))+h.staysText(), "")
				if got, err := os.ReadFile(filepath.Join(h.env.RegistrationDir, "com.example.other.json")); err != nil || string(got) != "other" {
					h.t.Errorf("the file of another program = %q, %v, want it with its bytes", got, err)
				}
			},
		},
		{
			// A lone temporary file is no install (a recorded limit): it stays.
			name: "lone temp file",
			make: func(h *home) { h.write(filepath.Join(h.env.RegistrationDir, "lba.host-1.tmp"), "{") },
			check: func(h *home) {
				h.wantOutput(e4Line, "")
				h.wantThere(filepath.Join(h.env.RegistrationDir, "lba.host-1.tmp"))
			},
		},
	}

	// E3, the question. Only the four answers remove the logs.
	for answer, remove := range map[string]bool{
		"y\n": true, "Y\n": true, "yes\n": true, "Yes\n": true,
		"n\n": false, "\n": false, "": false, "YES\n": false, "y": true,
	} {
		cases = append(cases, runCase{
			name:     fmt.Sprintf("question, answer %q", answer),
			terminal: true,
			stdin:    answer,
			check: func(h *home) {
				out := h.out.String()
				if strings.Count(out, askText) != 1 || !strings.HasPrefix(out, removed(h.reg)+askText) {
					h.t.Errorf("stdout:\n%s\nwant the question one time, after the registration file", out)
				}
				logs := []string{h.env.AuditPath, h.env.RecordingsDir}
				if remove {
					h.wantGone(append(logs, h.env.StateDir)...)
				} else {
					h.wantThere(logs...)
					for _, path := range logs {
						if !strings.Contains(out, "kept "+path+"\n") {
							h.t.Errorf("stdout:\n%s\nwant the line kept %s", out, path)
						}
					}
				}
				h.wantGone(h.reg, h.env.SocketDir, h.env.PairingPath, h.env.PairingLockPath)
			},
		})
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHome(t)
			if c.make == nil {
				h.install()
			} else {
				c.make(h)
			}
			h.env.Terminal, h.env.Stdin = c.terminal, strings.NewReader(c.stdin)
			if got := h.run(c.args...); got != c.code {
				t.Errorf("lba uninstall %q = %d, want %d, stderr %q", c.args, got, c.code, h.errOut.String())
			}
			c.check(h)
			h.wantStays()
		})
	}

	// A usage fault prints one line and returns 2, and it reads no path.
	t.Run("usage faults", func(t *testing.T) {
		for _, c := range []struct {
			args []string
			want string
		}{
			{[]string{"--remove-logs", "--keep-logs"}, "lba uninstall: --remove-logs and --keep-logs do not go together\n"},
			{[]string{"x"}, "lba uninstall: unexpected argument \"x\"\n"},
			{[]string{"--force", "x"}, "lba uninstall: unexpected argument \"x\"\n"},
			{[]string{"--nope"}, "lba uninstall: flag provided but not defined: -nope\n"},
			{[]string{"-h"}, "lba uninstall: usage: lba uninstall [--remove-logs | --keep-logs] [--force]\n"},
		} {
			var out, errOut bytes.Buffer
			code := mainWith(c.args, &out, &errOut, func() (Env, error) {
				t.Errorf("lba uninstall %q read the paths", c.args)
				return Env{}, errors.New("no env")
			})
			if code != 2 || out.Len() != 0 || errOut.String() != c.want {
				t.Errorf("lba uninstall %q = %d, stdout %q, stderr %q, want 2, no stdout, and %q", c.args, code, out.String(), errOut.String(), c.want)
			}
		}
	})

	// A path that the command cannot find returns 1 before any removal.
	t.Run("path fault", func(t *testing.T) {
		h := newHome(t)
		h.install()
		code := mainWith(nil, &h.out, &h.errOut, func() (Env, error) {
			return Env{}, errors.New("paths: current user has no home folder")
		})
		if code != 1 {
			t.Errorf("a fault of a path = %d, want 1", code)
		}
		h.wantOutput("", "lba uninstall: paths: current user has no home folder\n")
		h.wantThere(h.reg, h.env.SocketDir, h.env.PairingPath)
		h.wantStays()
	})
}
