//go:build lbatest

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/test/gate/scratch"
)

// This file makes a scratch home ready for rows: prepare, the copy of the extension,
// setup, register, the pin of the toolbar button, the pairing, and the seed. It keeps
// the order of cc2_prepare, cc1_pin, and cc1_bind of test/acceptance/m1_chrome.sh. A
// row of M5 can leave the register out, or take the copy ext-next (homeSpec, #481), or
// put each host of its home under a sandbox profile (sandbox.go, #493).

const (
	confirmWait = 40 * time.Second // The wait for the Confirm button of the pairing.
	pairLimit   = 60 * time.Second // The limit of the reply of browser_launch.
)

// home is one scratch home with its root. A run has the home main, and it can have
// the home tap and a home for each row with own_home.
type home struct {
	key  string   // "main", "tap", "own:<row id>", or "none" for a run with no Chrome.
	env  []string // LBA_TEST_CHROME_HOME, LBA_TEST_ROOT, and LBA_GATE_OUT, as NAME=value.
	home string   // "" for no Chrome.
	root string
	ext  string // The copy of the extension that the home loads.
	id   string // The id of the extension.
	tap  bool
	gone bool // scratch stop --pass ran, so the folders are gone.
	// unpaired: the home has no pairing yet, so the first start of its row pairs it
	// (firstRuns). Only the home of a row with profile_seed false has it. A bare row
	// (ChromeSpec.bare) starts such a home with no pairing (rowRun.chromeStart).
	unpaired bool
}

// homeSpec is what the setup of a home takes from the row that makes it.
type homeSpec struct {
	tap        bool   // The tap copy of the extension.
	next       bool   // The copy ext-next, with the next protocol number.
	noSeed     bool   // scratch setup --no-seed, and no Chrome start before the row.
	noRegister bool   // No lba register: the first start has no registration file.
	sandbox    string // The row field sandbox: each host of the home runs under this profile (#493).
}

// chromeActs are the acts on the scratch Chrome of a home: its start and its stop,
// the wait for its host link, the pairing, and the seed. The engine is the one of a
// live run. A test puts a recorder in its place, to see the order of the starts.
type chromeActs interface {
	startChrome(h *home, profile string, u *ui) error
	waitReady(h *home, flags []string, errFile string) error
	pair(h *home, profile string, u *ui, errFile string) error
	seedSites(h *home, profile string, u *ui, errFile string) error
	stopChrome(h *home) error
}

// chrome reports whether the home can run a Chrome.
func (h *home) chrome() bool { return h.home != "" }

// auditFile returns the audit log of the daemons of the home.
func (h *home) auditFile() string { return filepath.Join(h.root, "state", "audit.jsonl") }

// registration returns the native messaging registration file of the home, the value
// of $registration: paths.RegistrationDir of an lbatest build with this scratch home.
func (h *home) registration() string {
	return install.File(filepath.Join(scratch.Layout{Home: h.home}.Data(), "NativeMessagingHosts"))
}

// realBefore returns the file with the real Chrome pids that prepare wrote.
func (h *home) realBefore() string {
	return filepath.Join(scratch.Layout{Home: h.home}.Gate(), "real-before")
}

// fileKey is the key of the home in a file name, with no colon.
func (h *home) fileKey() string { return strings.ReplaceAll(h.key, ":", "-") }

// parseExports reads the three lines export NAME='value' of scratch prepare, and
// undoes the quoting of the shell.
func parseExports(out string) (map[string]string, error) {
	vars := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		rest, ok := strings.CutPrefix(line, "export ")
		name, value, cut := strings.Cut(rest, "=")
		if !ok || !cut || len(value) < 2 || value[0] != '\'' || value[len(value)-1] != '\'' {
			return nil, fmt.Errorf("scratch prepare printed the line %q", line)
		}
		vars[name] = strings.ReplaceAll(value[1:len(value)-1], `'\''`, "'")
	}
	for _, name := range []string{scratch.EnvHome, scratch.EnvRoot, scratch.EnvOut} {
		if vars[name] == "" {
			return nil, fmt.Errorf("scratch prepare printed no %s", name)
		}
	}
	return vars, nil
}

// ensureHome returns the home with this key, and makes it ready first if the run does
// not have it yet. s is what the setup takes from the row (homeSpec). profiles are the
// profiles that its rows use.
func (e *engine) ensureHome(key string, s homeSpec, profiles []string) (*home, error) {
	if h, ok := e.homes[key]; ok {
		return h, nil
	}

	// 1. scratch prepare. Another home than main lies beside the main home.
	env := os.Environ()
	args := []string{"prepare"}
	if key != homeMain {
		parent := filepath.Dir(e.homes[homeMain].home)
		n := strconv.Itoa(e.nextHome)
		e.nextHome++
		args = append(args, "--home", filepath.Join(parent, "home-"+n), "--root", filepath.Join(parent, "root-"+n))
		env = e.envOf(&home{env: []string{scratch.EnvOut + "=" + e.out}})
	}
	out, err := e.scratchRun(env, args...)
	if err != nil {
		return nil, prereq("%v", err)
	}
	vars, err := parseExports(out)
	if err != nil {
		return nil, prereq("%v", err)
	}
	h := &home{key: key, home: vars[scratch.EnvHome], root: vars[scratch.EnvRoot], tap: s.tap}
	for _, name := range []string{scratch.EnvHome, scratch.EnvRoot, scratch.EnvOut} {
		h.env = append(h.env, name+"="+vars[name])
	}
	e.homes[key] = h
	e.order = append(e.order, h)
	if key == homeMain {
		e.out = vars[scratch.EnvOut]
		if err := e.openOut(); err != nil {
			return nil, prereq("%v", err)
		}
	}
	if err := e.setupHome(h, s, profiles); err != nil {
		// A home that is not ready must not serve a later row.
		_ = e.acts.stopChrome(h)
		delete(e.homes, key)
		return nil, err
	}
	return h, nil
}

// setupHome is the rest of ensureHome, on a prepared home.
func (e *engine) setupHome(h *home, s homeSpec, profiles []string) error {
	// 2. The copy of the extension. A tap copy needs the port, so the server of the
	// main home runs before any tap home is set up. The validator refuses a row with
	// the tap and the copy ext-next.
	h.ext = filepath.Join(e.m22, "ext")
	switch {
	case h.tap:
		h.ext = filepath.Join(e.m22, "ext-tap")
	case s.next:
		h.ext = filepath.Join(e.m22, "ext-next")
	}
	if err := copyExtension(e.repo, h.ext); err != nil {
		return prereq("no copy of the extension in %s: %v", h.ext, err)
	}
	switch {
	case h.tap:
		if err := installTap(e.repo, h.ext, e.port); err != nil {
			return prereq("the tap copy: %v", err)
		}
	case s.next:
		if err := installNext(h.ext); err != nil {
			return prereq("the copy ext-next: %v", err)
		}
	}

	// 3. scratch setup for each profile. The id comes from the key of the manifest,
	// so it is the same for each.
	for _, profile := range profiles {
		args := []string{"setup", "--ext", h.ext}
		if profile != defaultProfile {
			args = append(args, "--profile", profile)
		}
		if s.noSeed {
			args = append(args, "--no-seed")
		}
		out, err := e.scratch(h, args...)
		id := strings.TrimSpace(out)
		switch {
		case err != nil:
			return prereq("%v", err)
		case id == "":
			return prereq("scratch setup gave no extension ID")
		case h.id != "" && id != h.id:
			return prereq("extension ID %s in the profile %s, want %s", id, profile, h.id)
		}
		h.id = id
	}

	// 4. lba register, which writes the native messaging file of the scratch home. A
	// row with registered: false starts its Chrome with no such file (AM14), and
	// writes one by its own steps.
	if !s.noRegister {
		if out, err := runTool(e.envOf(h), e.launch.lba, "register"); err != nil {
			return prereq("lba register failed: %v: %s", err, oneLine(out))
		}
		// A home of a row with sandbox (#493): the registration file names a wrapper, so
		// each host of this home runs under the profile, from the first Chrome start on.
		if s.sandbox != "" {
			if err := e.sandboxHost(h, s.sandbox); err != nil {
				return prereq("the sandbox wrapper of the host: %v", err)
			}
		}
	}

	// 5. The page server, one for the run.
	if h.key == homeMain {
		_, port, err := e.startServer("server")
		if err != nil {
			return prereq("%v", err)
		}
		e.port = port
	}

	// 6. The pin of the toolbar button, with no Chrome running.
	for _, profile := range profiles {
		if err := scratch.PinExtension(h.home, profile, h.id); err != nil {
			return prereq("pin: %v", err)
		}
	}

	// 7. The first run of each profile.
	return e.firstRuns(h, s.noSeed, profiles)
}

// firstRuns is the first run of each profile of a new home: the pairing and the
// seed. A home with noSeed gets no Chrome start here. It is the home of one row,
// with one profile, and on Chrome 158 only the first normal start of a home shows the
// bar of the session restore, which holds the debugger bar back (spec 12.1, items 3
// and 6). So the first start of that row pairs the home (rowRun.chromeStart), as
// CC4-noseed of test/acceptance/m2/cc4.sh does. A bare row never pairs it.
func (e *engine) firstRuns(h *home, noSeed bool, profiles []string) error {
	if noSeed {
		h.unpaired = true
		return nil
	}
	for _, profile := range profiles {
		if err := e.firstRun(h, profile); err != nil {
			return err
		}
	}
	return nil
}

// runTool runs one program to its end and returns its output.
func runTool(env []string, name string, args ...string) (string, error) {
	cmd := newCommand(env, name, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// startChrome starts the scratch Chrome of a home with one profile, and gives its pid
// to the ui. The owner is this process, so the watcher of scratch stops the Chrome if
// the runner dies.
func (e *engine) startChrome(h *home, profile string, u *ui) error {
	out, err := e.scratch(h, "start", "--profile", profile, "--owner", strconv.Itoa(os.Getpid()))
	if err != nil {
		return err
	}
	return u.takePid(out)
}

// newUI returns the ui of one home. It has no pid yet.
func (e *engine) newUI(h *home) *ui {
	return &ui{bin: e.bin, log: e.logWriter(), realBefore: h.realBefore(), extID: h.id}
}

// waitReady is the ready loop on a home: it waits for the host link.
func (e *engine) waitReady(h *home, flags []string, errFile string) error {
	return e.launch.ready(e.envOf(h), flags, errFile)
}

// stopChrome stops the scratch Chrome of a home with scratch stop, which keeps the
// home.
func (e *engine) stopChrome(h *home) error {
	_, err := e.scratch(h, "stop")
	return err
}

// firstRun is the first normal start of one profile of a home: the pairing, and then
// the seed. It stops its Chrome in each case.
func (e *engine) firstRun(h *home, profile string) error {
	u := e.newUI(h)
	if err := e.acts.startChrome(h, profile, u); err != nil {
		return prereq("%v", err)
	}
	defer func() { _ = e.acts.stopChrome(h) }()
	return e.pairHome(h, profile, u, true)
}

// pairHome pairs the browser of one profile of a home that has no record yet, on a
// Chrome that runs, and then runs the seed if seed is true. The first start of a row
// on an unpaired home seeds only for a row that needs it.
func (e *engine) pairHome(h *home, profile string, u *ui, seed bool) error {
	errFile := filepath.Join(e.m22, "setup-"+h.fileKey()+".err")
	// The home has no record yet, so this ready loop names no profile (cc1_bind).
	if err := e.acts.waitReady(h, nil, errFile); err != nil {
		return prereq("%v", err)
	}
	if err := e.acts.pair(h, profile, u, errFile); err != nil {
		e.failShot(u, "pair-"+h.fileKey())
		return prereq("pairing of the profile %s: %v", profile, err)
	}
	if !seed {
		return nil
	}
	if err := e.acts.seedSites(h, profile, u, errFile); err != nil {
		e.failShot(u, "seed-"+h.fileKey())
		return &stageError{"seed", err}
	}
	return nil
}

// seedSites runs the seed step on the Chrome of one profile of a home.
func (e *engine) seedSites(h *home, profile string, u *ui, errFile string) error {
	s := &seeder{
		launch: e.launch, env: e.envOf(h), flags: []string{"--profile", profile},
		ui: u, out: e.stdout, errFile: errFile,
	}
	switch {
	case h.key != homeMain:
		s.suffix = " [home " + h.key + "]"
	case profile != defaultProfile:
		s.suffix = " [profile " + profile + "]"
	}
	return s.run(seedTargets(e.port, nil))
}

// failShot keeps what uidrive sees when a step before the rows failed. It is best
// effort.
func (e *engine) failShot(u *ui, name string) {
	if u.pid == 0 {
		return
	}
	if res, err := u.run("list"); err == nil {
		_ = os.WriteFile(filepath.Join(e.m22, name+".ax"), []byte(res.out), 0o600)
	}
	_, _ = u.run("shot", filepath.Join(e.m22, name+".png"))
}

// pair pairs the browser of one profile with the root of the home, as a person does:
// browser_launch opens the prompt, and a click on Confirm answers it. It is cc1_bind
// of m1_chrome.sh. The status call ends only after the hold of the daemon, so
// browser_launch finds the host link done.
func (e *engine) pair(h *home, profile string, u *ui, errFile string) error {
	d, err := e.launch.start("", Client{Name: "gate-pair", Flags: []string{"--profile", profile}}, e.envOf(h), errFile)
	if err != nil {
		return err
	}
	defer e.launch.stop(d)
	status, err := d.send("browser_status", nil, "")
	if err != nil {
		return err
	}
	if err := status.wait(readyLimit); err != nil {
		return fmt.Errorf("browser_status: %w", err)
	}
	launch, err := d.send("browser_launch", nil, "")
	if err != nil {
		return err
	}
	shown, err := until(confirmWait, func() (bool, error) {
		if launch.isDone() {
			return true, nil // The reply below says why no prompt came.
		}
		return u.shows("--role", roleButton, "--name", "Confirm")
	})
	if err != nil {
		return err
	}
	if !launch.isDone() {
		if !shown {
			return fmt.Errorf("no Confirm button after %s", Duration(confirmWait))
		}
		time.Sleep(pressSettle)
		if err := u.clickFirst(roleButton, "Confirm"); err != nil {
			return err
		}
	}
	if err := launch.wait(pairLimit); err != nil {
		return fmt.Errorf("browser_launch: %w", err)
	}
	_, hasCode := pick(launch.block, "code")
	if paired, _ := pick(launch.block, "result.paired"); hasCode || paired != true {
		return errors.New("browser_launch gave " + clip(launch.text, 300))
	}
	return nil
}
