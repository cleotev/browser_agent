//go:build lbatest

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/test/gate/scratch"
)

// This file holds the seed: the client gate-seed opens one page of each site, and
// when the site prompt shows, the runner answers "Always allow". So no row of a run
// meets a prompt for a loopback host of the page server. A run does it after the
// pairing, and the verb seed does it on a home that a script prepared.

const (
	seedLimit   = 60 * time.Second // The limit of one tab_open of the seed, with its prompt.
	seedControl = "Always allow"   // The control of the site prompt (plan 6.2).
)

// newCommand returns a command with one environment.
func newCommand(env []string, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	return cmd
}

// seeder runs the seed on one scratch Chrome that runs and has a host link.
type seeder struct {
	launch  *launcher
	env     []string
	flags   []string // The flags of the daemon gate-seed.
	ui      *ui
	out     io.Writer
	errFile string // The stderr of the daemon.
	suffix  string // The end of each SEED line: empty for the main home.
}

// run opens each target with tab_open, answers the prompt if one shows, and closes
// the tab. Each call must return a success. It prints one SEED line for each target.
func (s *seeder) run(targets []seedTarget) error {
	d, err := s.launch.start("", Client{Name: "gate-seed", Flags: s.flags}, s.env, s.errFile)
	if err != nil {
		return err
	}
	defer s.launch.stop(d)
	time.Sleep(settleTime)
	for _, t := range targets {
		answered, err := s.one(d, t)
		if err != nil {
			return fmt.Errorf("%s: %w", t.label, err)
		}
		word := "no prompt"
		if answered {
			word = "answered"
		}
		fmt.Fprintf(s.out, "SEED %s %s%s\n", t.label, word, s.suffix)
	}
	return nil
}

// one seeds one target. It reports whether a prompt showed and got its answer.
func (s *seeder) one(d *daemon, t seedTarget) (answered bool, err error) {
	open, err := d.send("tab_open", map[string]any{"url": t.url}, "")
	if err != nil {
		return false, err
	}
	// A call that returns with no prompt needs no answer: that is the case while the
	// extension has no site prompt, and behind the loopback guard.
	shown, err := until(seedLimit, func() (bool, error) {
		if open.isDone() {
			return true, nil
		}
		return s.ui.shows("--role", roleButton, "--name", seedControl)
	})
	if err != nil {
		return false, err
	}
	if !open.isDone() {
		if !shown {
			return false, fmt.Errorf("tab_open gave no reply and no prompt after %s", Duration(seedLimit))
		}
		time.Sleep(pressSettle)
		if err := s.ui.clickFirst(roleButton, seedControl); err != nil {
			return false, err
		}
		answered = true
	}
	if err := open.wait(seedLimit); err != nil {
		return false, fmt.Errorf("tab_open: %w", err)
	}
	if err := success(open); err != nil {
		return false, fmt.Errorf("tab_open: %w", err)
	}
	tab, ok := pick(open.block, "tab_id")
	if !ok {
		return false, errors.New("tab_open gave no tab_id: " + clip(open.text, 300))
	}
	closed, err := d.send("tab_close", map[string]any{"tab_id": tab}, "")
	if err != nil {
		return false, err
	}
	if err := closed.wait(seedLimit); err != nil {
		return false, fmt.Errorf("tab_close: %w", err)
	}
	if err := success(closed); err != nil {
		return false, fmt.Errorf("tab_close: %w", err)
	}
	return answered, nil
}

// success wants a tool result that is no error and has no code.
func success(c *call) error {
	_, hasCode := pick(c.block, "code")
	switch {
	case len(c.rpcError) > 0:
		return fmt.Errorf("the reply is a JSON-RPC error: %s", clip(string(c.rpcError), 300))
	case c.isError || hasCode || c.block == nil:
		return fmt.Errorf("the result is no success: %s", clip(c.text, 300))
	}
	return nil
}

// runSeed is the live part of the verb seed, on the prepared home of the environment.
// run calls it after the check gate binaries, and only with no --dry-run. With --pid
// it uses that Chrome and starts none. With no --pid it starts one scratch Chrome and
// stops it at its end. The verb does not pair: the script did.
func runSeed(o seedOptions, stdout, stderr io.Writer) int {
	err := seedLive(o, stdout)
	if err != nil {
		fmt.Fprintf(stdout, "FAIL seed: %s\n", oneLine(err.Error()))
		return 1
	}
	return 0
}

func seedLive(o seedOptions, stdout io.Writer) error {
	homeDir, root := os.Getenv(scratch.EnvHome), os.Getenv(scratch.EnvRoot)
	if homeDir == "" || root == "" {
		return errors.New(`run eval "$(scratch prepare)" first`)
	}
	if err := scratch.CheckHome(homeDir); err != nil {
		return err
	}
	bin, err := filepath.Abs(o.bin)
	if err != nil {
		return err
	}
	lba := o.lbaPath()
	if err := needTag(lba); err != nil {
		return err
	}
	h := &home{key: homeMain, home: homeDir, root: root}

	// The log and the stderr of the daemons go to the output folder of the script.
	log, errFile := io.Discard, os.DevNull
	if out := os.Getenv(scratch.EnvOut); out != "" && filepath.IsAbs(out) {
		if f, err := os.OpenFile(filepath.Join(out, "gaterun-seed.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			defer f.Close()
			log = f
			errFile = filepath.Join(out, "gaterun-seed.err")
		}
	}
	u := &ui{bin: bin, log: log, realBefore: h.realBefore()}
	launch := newLauncher(lba)
	env := os.Environ()

	var flags []string
	stop := func() {}
	if o.pid != 0 {
		// uidrive gets only this pid, and the verb starts and stops no Chrome.
		if err := u.takePid(strconv.Itoa(o.pid)); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "NOTE seed: uses Chrome %d\n", u.pid)
	} else {
		scratchBin := filepath.Join(bin, "scratch")
		out, err := newCommand(env, scratchBin, "start", "--profile", o.profile, "--owner", strconv.Itoa(os.Getpid())).Output()
		if err != nil {
			return fmt.Errorf("scratch start: %s", exitText(err))
		}
		if err := u.takePid(string(out)); err != nil {
			_ = newCommand(env, scratchBin, "stop").Run()
			return err
		}
		pid := u.pid
		fmt.Fprintf(stdout, "NOTE seed: started scratch Chrome %d\n", pid)
		stop = func() {
			_ = newCommand(env, scratchBin, "stop").Run()
			fmt.Fprintf(stdout, "NOTE seed: stopped scratch Chrome %d\n", pid)
		}
		flags = []string{"--profile", o.profile}
	}
	defer stop()

	// A signal ends the daemons of the verb and the Chrome that it started.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() {
		if sig, ok := <-signals; ok {
			fmt.Fprintf(stdout, "FAIL seed: stopped by the signal %v\n", sig)
			launch.stopAll()
			stop()
			os.Exit(1)
		}
	}()

	if err := launch.ready(env, flags, errFile); err != nil {
		return err
	}
	s := &seeder{launch: launch, env: env, flags: flags, ui: u, out: stdout, errFile: errFile}
	return s.run(seedTargets(o.port, o.sites))
}

// exitText returns the stderr of a failed command, or its error.
func exitText(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return strings.TrimSpace(string(exit.Stderr))
	}
	return err.Error()
}
