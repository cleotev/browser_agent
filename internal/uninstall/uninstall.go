// Package uninstall is the mode lba uninstall (spec 17.6, S10, and the rules E1 to
// E5). It removes each LBA file that is not data of the person, in an order that
// leaves no host that makes the files again. It asks before it removes the logs, and
// it refuses while an MCP client uses LBA.
//
// Run gets each path and each outside part in an Env, so a test runs each rule in a
// folder of its own. Only Main fills an Env from internal/paths.
package uninstall

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/version"
)

const (
	// mode starts each fault line on stderr.
	mode = "lba uninstall"

	usage = "usage: lba uninstall [--remove-logs | --keep-logs] [--force]"

	// guide is the file of the uninstall guide below version.DocsBase (plan AM54).
	guide = "UNINSTALL.md"

	// removedName is the name of the renamed socket folder, beside the socket folder.
	// A run that was stopped between the rename and the removal leaves it (plan AM58).
	removedName = "sock.removed"

	// dialLimit is the time of one try of a socket.
	dialLimit = 300 * time.Millisecond

	question     = "Remove the audit log and the recordings? [y/N] "
	notInstalled = "LBA is not installed for this user."
)

// Env is the outside of one uninstall run. Main fills it from internal/paths.
type Env struct {
	RegistrationDir, StateDir, SocketDir                                 string
	AuditPath, AuditOldPath, PairingPath, PairingLockPath, RecordingsDir string
	ConfigDir, OrgPolicyPath, Executable                                 string

	Stdin          io.Reader
	Terminal       bool                    // stdin is a terminal
	Dial           func(path string) error // one try of a Unix socket, 300 ms at most
	Stdout, Stderr io.Writer
}

// Options are the three flags of the command (spec 17.6, S10). Main refuses
// RemoveLogs with KeepLogs.
type Options struct{ RemoveLogs, KeepLogs, Force bool }

// Main is the mode lba uninstall with the arguments after the mode word. It returns
// the exit code: 0, 1 with a line "lba uninstall: <error>" on stderr for each fault,
// or 2 with one such line for a bad flag, another argument, or --remove-logs with
// --keep-logs.
func Main(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	return mainWith(args, stdout, stderr, func() (Env, error) { return realEnv(stdin) })
}

// mainWith is Main with the source of the Env as an argument. It reads the flags
// first, so a usage fault reads no path. A test gives its own envFn, so that no test
// reaches the real folders.
func mainWith(args []string, stdout, stderr io.Writer, envFn func() (Env, error)) int {
	o, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", mode, err)
		return 2
	}
	env, err := envFn()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", mode, err)
		return 1
	}
	env.Stdout, env.Stderr = stdout, stderr
	return Run(env, o)
}

// parse reads the flags. The flag package prints nothing here: the caller prints the
// one line of the error.
func parse(args []string) (Options, error) {
	var o Options
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&o.RemoveLogs, "remove-logs", false, "")
	flags.BoolVar(&o.KeepLogs, "keep-logs", false, "")
	flags.BoolVar(&o.Force, "force", false, "")
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return o, errors.New(usage)
	case err != nil:
		return o, err
	case flags.NArg() > 0:
		return o, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	case o.RemoveLogs && o.KeepLogs:
		return o, errors.New("--remove-logs and --keep-logs do not go together")
	}
	return o, nil
}

// realEnv fills an Env from internal/paths, the path of this program, and stdin. It
// does no removal. No test calls it: without a test root, its paths are the real
// folders of the user.
func realEnv(stdin *os.File) (Env, error) {
	env := Env{OrgPolicyPath: paths.OrgPolicyPath(), Stdin: stdin, Dial: dialUnix}
	for _, p := range []struct {
		to   *string
		from func() (string, error)
	}{
		{&env.RegistrationDir, paths.RegistrationDir},
		{&env.StateDir, paths.StateDir},
		{&env.SocketDir, paths.SocketDir},
		{&env.AuditPath, paths.AuditPath},
		{&env.AuditOldPath, paths.AuditOldPath},
		{&env.PairingPath, paths.PairingPath},
		{&env.PairingLockPath, paths.PairingLockPath},
		{&env.RecordingsDir, paths.RecordingsDir},
		{&env.ConfigDir, paths.ConfigDir},
		{&env.Executable, os.Executable},
	} {
		v, err := p.from()
		if err != nil {
			return Env{}, err
		}
		*p.to = v
	}
	_, err := unix.IoctlGetTermios(int(stdin.Fd()), unix.TIOCGETA)
	env.Terminal = err == nil
	return env, nil
}

// dialUnix is one try of the socket at path. A dial that connects closes at once
// and sends no byte: the daemon sees a link that opens and closes with no hello,
// which changes no call (spec 17.6, Investigation records, K8, part 5).
func dialUnix(path string) error {
	c, err := net.DialTimeout("unix", path, dialLimit)
	if err != nil {
		return err
	}
	c.Close()
	return nil
}

// run is the state of one Run: the Env, and whether a removal failed.
type run struct {
	Env
	failed bool
}

// Run removes the install in the order of E1 and returns the exit code. Each thing
// that it removes gets a line "removed <path>" on stdout. A path that does not exist
// is no fault and gets no line.
//
// A live daemon with no Force, a socket folder that the command cannot read, and a
// registration file that does not go, return 1 with nothing removed. A removal that
// fails after the registration step prints one line on stderr, the run goes on with
// the next step, and the exit code is 1.
func Run(env Env, o Options) int {
	r := &run{Env: env}
	removedDir := filepath.Join(r.StateDir, removedName)
	logs := []string{r.AuditPath, r.AuditOldPath, r.RecordingsDir}

	// E4, the second run. A folder sock.removed of a stopped run counts as
	// installed, so that this run removes it (AM58). A lone lba.host-*.tmp file
	// does not count: Chrome ignores it.
	if !anyExists(install.File(r.RegistrationDir), r.SocketDir, r.PairingPath, r.PairingLockPath, removedDir) {
		if o.RemoveLogs {
			r.removeLogs(logs)
			r.removeStateDir()
		}
		fmt.Fprintln(r.Stdout, notInstalled)
		if anyExists(logs...) {
			fmt.Fprintf(r.Stdout, "The audit log and the recordings stay in %s. `lba uninstall --remove-logs` removes them.\n", r.StateDir)
		}
		return r.code()
	}

	// E2. A live daemon keeps its listener when its socket file goes, so the
	// command looks for one before it removes a file. With a socket folder that it
	// cannot read, it cannot look, so it removes nothing.
	n, err := r.liveDaemons()
	if err != nil {
		r.fail(err)
		return 1
	}
	if n > 0 {
		fmt.Fprintf(r.Stderr, "%s: %d MCP client sessions use LBA now.\n", mode, n)
		if !o.Force {
			fmt.Fprintln(r.Stderr, "Close each MCP client that uses LBA, then run `lba uninstall` again.")
			return 1
		}
		fmt.Fprintln(r.Stderr, "--force: the command continues.")
	}

	// E1, step 1. The registration file goes first: with no file, Chrome starts no
	// new host, and a host makes the socket folder again at each start. So no later
	// step runs when this one fails.
	removed, err := install.Unregister(r.RegistrationDir)
	if err != nil {
		r.fail(err)
		return 1
	}
	if removed {
		r.done(install.File(r.RegistrationDir), nil)
	}
	// A stopped lba register can leave a temporary file, which Chrome does not read
	// (AM58). The folder also holds the files of other programs, and they stay.
	r.removeMatches(r.RegistrationDir, install.HostName+"-*.tmp")

	// E1, step 2, and E3.
	r.logStep(logs, o)

	// E1, step 3. The folder of a stopped run goes first (AM58). The host of that
	// run can still watch it, so it goes with the write of removeWatched.
	r.removeWatched(removedDir, removedDir)
	r.removeSocketDir(removedDir)

	// E1, step 4. The command takes no lock. With no live daemon no writer exists.
	// With Force, no host can link to a live daemon after step 1, so no bind writes
	// the pairing file again.
	r.remove(r.PairingPath)
	r.remove(r.PairingLockPath)
	r.removeMatches(filepath.Dir(r.PairingPath), "pairing-*.tmp")

	// E1, step 5.
	r.removeStateDir()

	// E5. The address comes from version.DocsBase, and this package holds no second
	// copy of it (AM54).
	fmt.Fprintf(r.Stdout, "These parts stay. The uninstall guide has the step for each (%s):\n"+
		"  the LBA extension and its stored answers, in each Chrome profile\n"+
		"  the entry of LBA in each MCP client. A client with an entry starts LBA again.\n"+
		"  the program file: %s\n"+
		"  the config folder: %s (config, policy.md, accounts.md)\n"+
		"  the organization policy file: %s\n",
		version.DocsBase+guide, r.Executable, r.ConfigDir, r.OrgPolicyPath)
	return r.code()
}

// code returns the exit code at the end of a run.
func (r *run) code() int {
	if r.failed {
		return 1
	}
	return 0
}

// liveDaemons returns the count of the live daemons of the socket folder. A socket
// that accepts a connection is a live daemon. A refused dial, a missing file, and a
// file that is no socket are dead sockets, and no folder is no daemon. A dial that
// fails in another way (a time limit, a refused permission) counts as live, because
// the command cannot tell that the daemon is dead. It returns an error when it cannot
// read the folder: then it knows no socket.
func (r *run) liveDaemons() (int, error) {
	entries, err := os.ReadDir(r.SocketDir)
	if err != nil && !absent(err) {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if _, ok := paths.SocketPID(e.Name()); !ok {
			continue
		}
		switch err := r.Dial(filepath.Join(r.SocketDir, e.Name())); {
		case absent(err), errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ENOTSOCK):
			// A dead socket.
		default:
			n++
		}
	}
	return n, nil
}

// logStep is the step of the logs (E3): a flag decides, else the answer of the
// person on a terminal, and with no terminal the logs stay. It prints "kept <path>"
// for each log that stays. With no log it does nothing and asks no question.
func (r *run) logStep(logs []string, o Options) {
	if !anyExists(logs...) {
		return
	}
	switch {
	case o.RemoveLogs:
		r.removeLogs(logs)
		return
	case !o.KeepLogs && r.Terminal:
		fmt.Fprint(r.Stdout, question)
		line, err := bufio.NewReader(r.Stdin).ReadString('\n')
		if err != nil {
			fmt.Fprintln(r.Stdout) // The input ended with no line end, so the question line ends here.
		}
		switch strings.TrimRight(line, "\r\n") {
		case "y", "Y", "yes", "Yes":
			r.removeLogs(logs)
			return
		}
	}
	for _, path := range logs {
		if anyExists(path) {
			fmt.Fprintf(r.Stdout, "kept %s\n", path)
		}
	}
}

// removeLogs removes the audit files and the folder of the recordings.
func (r *run) removeLogs(logs []string) {
	for _, path := range logs {
		r.removeTree(path)
	}
}

// removeSocketDir is step 3 of E1 in the form that the record of row K8 gave (spec
// 17.6, Investigation records, K8; plan AM22): a rename to removedDir, one write, and
// a removal. A live host watches the folder for writes only (NOTE_WRITE,
// internal/host/watch.go), and its scan reads the folder by its path. So a plain
// rmdir of an empty folder left the host in its wait for 60 s. The new file is a
// write that the watch sees, the scan of the old path then fails, and the host ends.
// It cannot make the folder again, because the registration file went first and a
// host makes the folder only at its start. The removed line names the old path. A
// socket folder that is a symbolic link loses only the link.
func (r *run) removeSocketDir(removedDir string) {
	if info, err := os.Lstat(r.SocketDir); err != nil || !info.IsDir() {
		r.remove(r.SocketDir)
		return
	}
	if err := os.Rename(r.SocketDir, removedDir); err != nil {
		r.done(r.SocketDir, err)
		return
	}
	r.removeWatched(removedDir, r.SocketDir)
}

// removeWatched removes the renamed socket folder at dir with its files, and its
// removed line names path. First it makes one new file in dir, which is the write
// that the watch of a live host sees. CreateTemp makes a new name, so this is a write
// of the folder also when the folder holds files. A dir that is no folder loses only
// itself: a write through a symbolic link would be a write in its target.
func (r *run) removeWatched(dir, path string) {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		r.remove(dir)
		return
	}
	f, err := os.CreateTemp(dir, "removed-*")
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		r.fail(err)
	}
	r.done(path, os.RemoveAll(dir))
}

// removeStateDir removes the state folder only when it is empty, and says so when
// the folder stays.
func (r *run) removeStateDir() {
	err := os.Remove(r.StateDir)
	switch {
	case errors.Is(err, syscall.ENOTEMPTY), errors.Is(err, syscall.EEXIST):
		fmt.Fprintf(r.Stdout, "kept %s: it is not empty\n", r.StateDir)
	case !absent(err):
		r.done(r.StateDir, err)
	}
}

// remove removes the file, the symbolic link, or the empty folder at path, and
// prints its removed line. Nothing at path is no fault and no line.
func (r *run) remove(path string) {
	if err := os.Remove(path); !absent(err) {
		r.done(path, err)
	}
}

// removeTree is remove for a folder with all its files. A symbolic link loses only
// the link, and the files of its target stay.
func (r *run) removeTree(path string) {
	info, err := os.Lstat(path)
	if err == nil && info.IsDir() {
		r.done(path, os.RemoveAll(path))
		return
	}
	r.remove(path)
}

// removeMatches removes each file of dir whose name matches pattern. No folder is no
// fault, and a folder that the command cannot read is one.
func (r *run) removeMatches(dir, pattern string) {
	entries, err := os.ReadDir(dir)
	if err != nil && !absent(err) {
		r.fail(err)
	}
	for _, e := range entries {
		if ok, _ := filepath.Match(pattern, e.Name()); ok {
			r.remove(filepath.Join(dir, e.Name()))
		}
	}
}

// done prints the removed line of path, or for an error the fault.
func (r *run) done(path string, err error) {
	if err != nil {
		r.fail(err)
		return
	}
	fmt.Fprintf(r.Stdout, "removed %s\n", path)
}

// fail prints the one line of a fault on stderr, and the exit code of the run
// becomes 1.
func (r *run) fail(err error) {
	fmt.Fprintf(r.Stderr, "%s: %v\n", mode, err)
	r.failed = true
}

// anyExists reports whether a file, a folder, or a symbolic link is at one of the
// paths. A path that the command cannot read counts as there, so that the step of
// the path names the fault and the run does not say that nothing is there.
func anyExists(list ...string) bool {
	for _, path := range list {
		if _, err := os.Lstat(path); !absent(err) {
			return true
		}
	}
	return false
}

// absent reports whether err says that nothing is at a path: no such file, or a part
// of the path that is no folder.
func absent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
