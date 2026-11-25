//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/gate/scratch"
)

// This file makes a scratch home ready for rows: prepare, the copy of the extension,
// setup, register, the pin of the toolbar button, the pairing, and the seed. It keeps
// the order of cc2_prepare, cc1_pin, and cc1_bind of test/acceptance/m1_chrome.sh.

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
	// (firstRuns). Only the home of a row with profile_seed false has it.
	unpaired bool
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
// not have it yet. tap gives it the tap copy of the extension. noSeed adds --no-seed
// to its setup and leaves the pairing to the first start of its row (firstRuns).
// profiles are the profiles that its rows use.
func (e *engine) ensureHome(key string, tap, noSeed bool, profiles []string) (*home, error) {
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
	h := &home{key: key, home: vars[scratch.EnvHome], root: vars[scratch.EnvRoot], tap: tap}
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
	err = e.setupHome(h, noSeed, profiles)
	if err == nil {
		err = e.firstRuns(h, noSeed, profiles)
	}
	if err != nil {
		// A home that is not ready must not serve a later row.
		_ = e.acts.stopChrome(h)
		delete(e.homes, key)
		return nil, err
	}
	return h, nil
}

// setupHome is steps 2 to 6 of ensureHome, on a prepared home. It starts no Chrome.
func (e *engine) setupHome(h *home, noSeed bool, profiles []string) error {
	// 2. The copy of the extension. A tap copy needs the port, so the server of the
	// main home runs before any tap home is set up.
	h.ext = filepath.Join(e.m22, "ext")
	if h.tap {
		h.ext = filepath.Join(e.m22, "ext-tap")
	}
	if err := copyExtension(e.repo, h.ext); err != nil {
		return prereq("no copy of the extension in %s: %v", h.ext, err)
	}
	if h.tap {
		if err := installTap(e.repo, h.ext, e.port); err != nil {
			return prereq("the tap copy: %v", err)
		}
	}

	// 3. scratch setup for each profile. The id comes from the key of the manifest,
	// so it is the same for each.
	for _, profile := range profiles {
		args := []string{"setup", "--ext", h.ext}
		if profile != defaultProfile {
			args = append(args, "--profile", profile)
		}
		if noSeed {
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

	// 4. lba register, which writes the native messaging file of the scratch home.
	if out, err := runTool(e.envOf(h), e.launch.lba, "register"); err != nil {
		return prereq("lba register failed: %v: %s", err, oneLine(out))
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
		if err := pinButton(h, profile); err != nil {
			return prereq("pin: %v", err)
		}
	}
	return nil
}

// firstRuns is step 7 of ensureHome: the first run of each profile, the pairing and
// the seed. A home with noSeed gets no Chrome start here. It is the home of one row,
// with one profile, and on Chrome 158 only the first normal start of a home shows the
// bar of the session restore, which holds the debugger bar back (spec 12.1, items 3
// and 6). So the first start of that row pairs the home (rowRun.startChrome), as
// CC4-noseed of test/acceptance/m2/cc4.sh does.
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

// pinButton pins the toolbar button of the extension in the Preferences of one
// profile, because a manifest with "action": {} can leave it in the Extensions menu.
// It is cc1_pin of m1_chrome.sh. Chrome is stopped here. It refuses any home but a
// marked scratch home, before it reads or writes a file there.
func pinButton(h *home, profile string) error {
	if err := scratch.CheckHome(h.home); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(scratch.Layout{Home: h.home}.Gate(), "home-marker")); err != nil {
		return fmt.Errorf("%s has no scratch marker", h.home)
	}
	path := filepath.Join(scratch.Layout{Home: h.home}.Data(), profile, "Preferences")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("no file %s", path)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // A large integer keeps its digits.
	var prefs map[string]any
	if err := dec.Decode(&prefs); err != nil || prefs == nil {
		return fmt.Errorf("%s is no JSON object", path)
	}
	extensions, ok := prefs["extensions"].(map[string]any)
	if !ok {
		extensions = map[string]any{}
		prefs["extensions"] = extensions
	}
	pinned, _ := extensions["pinned_extensions"].([]any)
	for _, id := range pinned {
		if id == h.id {
			return nil
		}
	}
	extensions["pinned_extensions"] = append(pinned, h.id)
	data, err = proto.EncodeValue(prefs) // It keeps &, <, and > as Chrome wrote them.
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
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
// Chrome that runs, and then runs the seed if seed is true. firstRun and the first
// start of a row on an unpaired home use it.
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
