package launch

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"

	"github.com/cleotev/browser_agent/internal/paths"
)

// Process is one started Chrome process. A non-zero exit is normal: a running
// Chrome takes over the start through its process singleton, and the new process
// exits (spec 7.6.1).
type Process struct {
	done chan struct{}
	err  error // Set before done closes.
}

// keptEnv lists the variables of the client that Chrome gets. No other variable
// passes, because a variable can do the work of a flag that rule R9 forbids: one
// variable of Core Foundation moves the home folder that Chrome sees, as
// --user-data-dir does (spec 17.1, Chrome environment). HOME is not in the list,
// because chromeEnv sets it.
var keptEnv = []string{"PATH", "USER", "LOGNAME", "TMPDIR", "LANG", "__CF_USER_TEXT_ENCODING"}

// keptEnvPrefix is the prefix of the locale variables, which also pass.
const keptEnvPrefix = "LC_"

// chromeEnv returns the environment of Chrome: the real home in HOME, the kept
// variables of parent, and then the entries of paths.ChromeEnv, which a test build
// adds. A parent with a fake HOME cannot move Chrome, and a new variable of the
// client cannot reach Chrome until this file names it.
func chromeEnv(parent []string, home string) []string {
	env := []string{"HOME=" + home}
	for _, kv := range parent {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(keptEnv, name) || strings.HasPrefix(name, keptEnvPrefix) {
			env = append(env, kv)
		}
	}
	return append(env, paths.ChromeEnv()...)
}

// Command returns the command for Chrome with exactly one argument, and runs
// nothing (rule R9). dir stays one argument, whatever it holds. Chrome outlives
// the daemon, so the command has no context, starts its own session, and runs in
// the home folder, not in the folder of the client. Its stdio is nil. Its
// environment is chromeEnv, not the environment of the client. It returns the
// error of Home.
func Command(binary, dir string) (*exec.Cmd, error) {
	home, err := paths.Home()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(binary, "--profile-directory="+dir)
	cmd.Dir = home
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = chromeEnv(os.Environ(), home)
	return cmd, nil
}

// Start starts Command. An error means the process did not start. An exit of any
// kind is no error, so a caller only watches Running or Done.
func Start(binary, dir string) (*Process, error) {
	cmd, err := Command(binary, dir)
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("launch: start: %w", err)
	}
	p := &Process{done: make(chan struct{})}
	go func() { // Not a daemon worker: Chrome outlives the daemon.
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

// Running reports whether the process has not been seen to exit.
func (p *Process) Running() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// Done returns a channel that closes when the process exits.
func (p *Process) Done() <-chan struct{} { return p.done }
