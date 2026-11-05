package launch

import (
	"fmt"
	"os"
	"os/exec"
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

// Command returns the command for Chrome with exactly one argument, and runs
// nothing (rule R9). dir stays one argument, whatever it holds. Chrome outlives
// the daemon, so the command has no context, starts its own session, and runs in
// the home folder, not in the folder of the client. Its stdio is nil. It passes the
// real home in HOME, because a client can pass a fake one. It returns the error of
// Home.
func Command(binary, dir string) (*exec.Cmd, error) {
	home, err := paths.Home()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(binary, "--profile-directory="+dir)
	cmd.Dir = home
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = append(os.Environ(), "HOME="+home) // The last value wins.
	cmd.Env = append(cmd.Env, paths.ChromeEnv()...)
	return cmd, nil
}

// Start starts Command. An error means the process did not start. An exit of any
// kind is data, read through ExitErr.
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

// ExitErr returns the error of Wait. It is valid after Done closes.
func (p *Process) ExitErr() error { return p.err }
