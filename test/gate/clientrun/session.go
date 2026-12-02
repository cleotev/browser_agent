//go:build lbatest

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/test/gate/scratch"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// This file holds the session of a call: the scratch home with its extension, its
// pairing, its test server, and its seed (the order of test/acceptance/m1_chrome.sh),
// the restart of Chrome between two runs (ruling R8), the moves of the audit file
// (ruling R8, R20), the file session.json with the signal handler and the verb clean
// (ruling R13), and the one function that calls uidrive.

const (
	scratchLimit  = 5 * time.Minute  // The limit of one scratch call. A setup run is the long one.
	serverWait    = 10 * time.Second // The wait for the port line of the test server.
	readyLimit    = 90 * time.Second // The ready loop: a no_browser answer takes about 2 s.
	confirmWait   = 40 * time.Second // The wait for the Confirm button of the pairing.
	pairLimit     = 70 * time.Second // The wait for the reply of browser_launch after the click.
	pressSettle   = 600 * time.Millisecond
	seedLimit     = 5 * time.Minute
	uidriveLimit  = 30 * time.Second
	groupStopWait = 10 * time.Second // SIGTERM, then SIGKILL after this (step 5 of One run).
	stopCmdLimit  = 2 * time.Minute  // The limit of the stop command of a template.
	readyClient   = "clientrun-ready"
	pairClient    = "clientrun-pair"
)

// procRef is a process with its start time (test/gate/README.md, "Guards").
type procRef struct {
	Pid   int   `json:"pid"`
	Start int64 `json:"start"`
}

// stopRef is the stop command of the template of a client, with its working folder
// and the env of the template. It holds no value of pass_env.
type stopRef struct {
	Argv []string          `json:"argv"`
	Env  map[string]string `json:"env"`
	Dir  string            `json:"dir"`
}

// clientRef is one live client in session.json. The entry stays until the stop of
// its template ran, so a signal in that time still stops its daemon.
type clientRef struct {
	Pgid  int      `json:"pgid"`
	Pid   int      `json:"pid"`
	Start int64    `json:"start"`
	Home  string   `json:"home"`
	Cell  string   `json:"cell"`
	Stop  *stopRef `json:"stop,omitempty"`
}

// sessionFile is $LBA_GATE_OUT/m3/session.json (ruling R13, R22).
type sessionFile struct {
	Out       string      `json:"out"`
	Started   string      `json:"started"`
	Ended     bool        `json:"ended"`
	ChromePid int         `json:"chrome_pid"`
	Server    *procRef    `json:"server"`
	Clients   []clientRef `json:"clients"`
}

// session is the session of one call: one run, or all runs of a grid.
type session struct {
	r      *runner
	chrome bool // A scratch Chrome.
	real   bool // The real profile (#368): no scratch Chrome, no test root.
	guard  *realGuard
	vars   []string // LBA_TEST_CHROME_HOME, LBA_TEST_ROOT, and LBA_GATE_OUT, as NAME=value.
	home   string   // "" with no Chrome.
	root   string
	out    string
	m3     string // <out>/m3
	port   int
	server *exec.Cmd

	chromePid  int
	chromeUsed bool // A run ran on this Chrome since its start.
	log        *os.File

	mu      sync.Mutex
	state   sessionFile
	writeMu sync.Mutex // One writer of session.json at a time: the run and the signal handler.
}

// stamp is the UTC time form of the run ids and of the list file.
func stamp(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// outFolder returns the output folder of a call: --out, else LBA_GATE_OUT, else the
// default of scratch prepare.
func outFolder(o options) string {
	return scratch.PrepareOptions{Out: o.out}.Resolve().Out
}

// env returns the environment of a tool of the session: that of the runner, with the
// scratch variables of the session in the place of its own.
func (s *session) env() []string {
	return append(repo.EnvWithout(scratch.EnvHome, scratch.EnvRoot, scratch.EnvOut), s.vars...)
}

func (s *session) logf(format string, args ...any) {
	if s.log != nil {
		fmt.Fprintf(s.log, "%s "+format+"\n", append([]any{time.Now().UTC().Format(time.RFC3339)}, args...)...)
	}
}

// runTool runs one program of the session to its end, with a limit, and returns its
// stdout. It logs the call with its stderr.
func (s *session) runTool(limit time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = s.env()
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	s.logf("%s %s: %v\n%s%s", filepath.Base(name), strings.Join(args, " "), err, stdout.String(), stderr.String())
	if err != nil {
		why := strings.TrimSpace(stderr.String())
		if why == "" {
			why = err.Error()
		}
		return stdout.String(), fmt.Errorf("%s %s: %s", filepath.Base(name), firstWord(args), oneLine(why))
	}
	return stdout.String(), nil
}

func firstWord(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// scratchRun runs one verb of the scratch program.
func (s *session) scratchRun(args ...string) (string, error) {
	return s.runTool(scratchLimit, filepath.Join(s.r.bin, "scratch"), args...)
}

// openSession makes the session. With chrome it runs the steps 1 to 9 of "The session"
// (test/README.md); with no Chrome it takes LBA_TEST_ROOT and LBA_GATE_OUT of the
// environment and starts only the test server.
func (r *runner) openSession(chrome bool) (*session, error) {
	s := &session{r: r, chrome: chrome && !r.o.real, real: r.o.real}
	if s.real {
		// No scratch prepare and no test root (rule 2 of #368): only the output folder.
		s.out = outFolder(r.o)
		s.vars = []string{scratch.EnvOut + "=" + s.out}
	} else if chrome {
		args := []string{"prepare"}
		if r.o.out != "" {
			args = append(args, "--out", r.o.out)
		}
		// prepare runs before the folders exist, with the environment of the runner.
		out, err := r.prepare(args)
		if err != nil {
			return nil, err
		}
		vars, err := parseExports(out)
		if err != nil {
			return nil, err
		}
		s.home, s.root, s.out = vars[scratch.EnvHome], vars[scratch.EnvRoot], vars[scratch.EnvOut]
		for _, name := range []string{scratch.EnvHome, scratch.EnvRoot, scratch.EnvOut} {
			s.vars = append(s.vars, name+"="+vars[name])
		}
	} else {
		s.root = os.Getenv(scratch.EnvRoot)
		s.out = outFolder(r.o)
		s.vars = []string{scratch.EnvRoot + "=" + s.root, scratch.EnvOut + "=" + s.out}
		if h := os.Getenv(scratch.EnvHome); h != "" {
			s.vars = append(s.vars, scratch.EnvHome+"="+h)
		}
	}
	s.m3 = filepath.Join(s.out, "m3")
	if err := os.MkdirAll(s.m3, 0o700); err != nil {
		return nil, err
	}
	log, err := os.OpenFile(filepath.Join(s.m3, "clientrun.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	s.log = log
	s.logf("== session of clientrun %s, pid %d", r.o.verb, os.Getpid())
	switch {
	case s.real:
		r.printf("SESSION real profile: LBA_GATE_OUT=%s lba=%s %s", s.out, r.lba, buildLine(r.lba))
	case s.chrome:
		r.printf("SESSION scratch prepare: LBA_GATE_OUT=%s", s.out)
	default:
		r.printf("SESSION no Chrome: LBA_GATE_OUT=%s LBA_TEST_ROOT=%s", s.out, s.root)
	}
	s.state = sessionFile{Out: s.out, Started: stamp(time.Now()), Clients: []clientRef{}}
	if err := s.writeState(); err != nil {
		return nil, err
	}
	r.setSession(s)
	if err := s.setup(); err != nil {
		return s, err
	}
	return s, nil
}

// prepare runs scratch prepare with the environment of the runner.
func (r *runner) prepare(args []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), scratchLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(r.bin, "scratch"), args...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("scratch prepare: %s", oneLine(stderr.String()+" "+err.Error()))
	}
	return stdout.String(), nil
}

// parseExports reads the three lines export NAME='value' of scratch prepare.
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

// setup is the rest of the session after prepare.
func (s *session) setup() error {
	if s.real {
		return s.realSetup()
	}
	if !s.chrome {
		return s.startServer()
	}
	// 2. The copy of the extension, with no node_modules, and scratch setup.
	ext := filepath.Join(s.m3, "ext")
	if _, err := s.runTool(scratchLimit, "/usr/bin/rsync", "-a", "--delete", "--exclude=/node_modules",
		filepath.Join(s.r.repo, "extension")+"/", ext+"/"); err != nil {
		return fmt.Errorf("no copy of the extension in %s: %v", ext, err)
	}
	out, err := s.scratchRun("setup", "--ext", ext)
	if err != nil {
		return err
	}
	extID := strings.TrimSpace(out)
	if extID == "" {
		return errors.New("scratch setup gave no extension ID")
	}
	// 3. lba register, which writes the native messaging file of the scratch home.
	if _, err := s.runTool(time.Minute, s.r.lba, "register"); err != nil {
		return err
	}
	// 4. The test server.
	if err := s.startServer(); err != nil {
		return err
	}
	// 5. The pin of the toolbar button, with Chrome stopped, and no button of a saved
	// tab group in the bookmarks bar, so a later run sees no group of an earlier one.
	if err := scratch.PinExtension(s.home, scratch.DefaultProfile, extID); err != nil {
		return fmt.Errorf("pin: %v", err)
	}
	if err := scratch.HideSavedTabGroups(s.home, scratch.DefaultProfile); err != nil {
		return fmt.Errorf("preferences: %v", err)
	}
	// 6 and 7. The start and the ready loop.
	if err := s.startChrome(); err != nil {
		return err
	}
	// 8. The pairing.
	if err := s.pair(); err != nil {
		return err
	}
	if err := s.moveSetupAudit(); err != nil {
		return err
	}
	// 9. The seed.
	if err := s.seed(); err != nil {
		return err
	}
	return s.moveSetupAudit()
}

var listening = regexp.MustCompile(`(?m)^listening on http://127\.0\.0\.1:([0-9]+)$`)

// startServer starts the test server on a free port, with its log in the m3 folder.
// The real profile has the fixed address realAddr: the site answer of the person is
// for one host and port (#368).
func (s *session) startServer() error {
	addr := "127.0.0.1:0"
	if s.real {
		addr = realAddr
	}
	errFile := filepath.Join(s.m3, "server.err")
	stderr, err := os.OpenFile(errFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer stderr.Close()
	cmd := exec.Command(filepath.Join(s.r.bin, "server"), "--addr", addr,
		"--pages", filepath.Join(s.r.repo, "test", "pages"), "--log", s.serverLog())
	cmd.Stderr = stderr
	cmd.Env = s.env()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the test server: %w", err)
	}
	start, _ := scratch.RealProcs{}.Info(cmd.Process.Pid)
	s.mu.Lock()
	s.server = cmd
	s.state.Server = &procRef{Pid: cmd.Process.Pid, Start: start}
	s.mu.Unlock()
	if err := s.writeState(); err != nil {
		return err
	}
	for end := time.Now().Add(serverWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		data, _ := os.ReadFile(errFile)
		if m := listening.FindSubmatch(data); m != nil {
			s.port, _ = strconv.Atoi(string(m[1]))
			s.logf("server pid %d port %d", cmd.Process.Pid, s.port)
			return nil
		}
	}
	return fmt.Errorf("no port in %s after %s", errFile, serverWait)
}

func (s *session) serverLog() string { return filepath.Join(s.m3, "server.log") }

// stopServer ends the test server, a child of this process.
// The signal handler and end can both call it, so it takes the server under s.mu.
func (s *session) stopServer() {
	s.mu.Lock()
	server := s.server
	s.server = nil
	s.mu.Unlock()
	if server == nil {
		return
	}
	done := make(chan struct{})
	go func() { _ = server.Wait(); close(done) }()
	termThenKill(done, func(sig syscall.Signal) { _ = server.Process.Signal(sig) })
	s.mu.Lock()
	s.state.Server = nil
	s.mu.Unlock()
}

// termThenKill sends SIGTERM with sig, waits for done at most groupStopWait, and then
// sends SIGKILL and waits for done. done closes when the process is reaped.
func termThenKill(done <-chan struct{}, sig func(syscall.Signal)) {
	sig(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(groupStopWait):
		sig(syscall.SIGKILL)
		<-done
	}
}

// startChrome starts the scratch Chrome with --owner, waits for its host link with
// the ready loop, and moves the audit lines of the loop.
func (s *session) startChrome() error {
	out, err := s.scratchRun("start", "--profile", scratch.DefaultProfile, "--owner", strconv.Itoa(os.Getpid()))
	if err != nil {
		return err
	}
	pid, err := s.takePid(out)
	if err != nil {
		return err
	}
	s.chromePid, s.chromeUsed = pid, false
	s.mu.Lock()
	s.state.ChromePid = pid
	s.mu.Unlock()
	if err := s.writeState(); err != nil {
		return err
	}
	if err := s.ready(); err != nil {
		return err
	}
	return s.moveSetupAudit()
}

// restartChrome stops the scratch Chrome and starts it again, so the next run meets
// no tab group of an earlier run (ruling R8). The home keeps the extension, the
// pairing, and the site answers.
func (s *session) restartChrome() error {
	if _, err := s.scratchRun("stop"); err != nil {
		return err
	}
	s.chromePid = 0
	return s.startChrome()
}

var plainPid = regexp.MustCompile(`^[1-9][0-9]*$`)

// takePid reads the pid that scratch start printed. It refuses a pid that prepare
// recorded as a real Chrome.
func (s *session) takePid(text string) (int, error) {
	text = strings.TrimSpace(text)
	if !plainPid.MatchString(text) {
		return 0, fmt.Errorf("scratch gave no plain pid: %q", text)
	}
	pid, err := strconv.Atoi(text)
	if err != nil {
		return 0, err
	}
	if err := s.notReal(pid); err != nil {
		return 0, err
	}
	return pid, nil
}

// notReal refuses a pid that real-before of the home names, or a home with no such
// file.
func (s *session) notReal(pid int) error {
	data, err := os.ReadFile(filepath.Join(scratch.Layout{Home: s.home}.Gate(), "real-before"))
	if err != nil {
		return fmt.Errorf("cannot read the real pids of the home: %w", err)
	}
	if slices.Contains(strings.Fields(string(data)), strconv.Itoa(pid)) {
		return fmt.Errorf("the pid %d is a real Chrome", pid)
	}
	return nil
}

// chromeAlive reads the pid that holds the scratch lock. It is 0 with no live Chrome.
func (s *session) chromeAlive() int {
	out, err := s.scratchRun("pid")
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(out))
	return pid
}

// uidrive is the one function that calls uidrive. It takes the pid only from scratch
// start (takePid), and it refuses a pid of 0, and at each call a pid that is in
// real-before of the home, so a pid that went wrong after the start never reaches
// the real Chrome (#360).
func (s *session) uidrive(verb string, args ...string) (string, int, error) {
	if s.chromePid <= 0 {
		return "", 0, fmt.Errorf("uidrive %s with no pid of a scratch Chrome", verb)
	}
	if err := s.notReal(s.chromePid); err != nil {
		return "", 0, fmt.Errorf("uidrive %s: %v", verb, err)
	}
	argv := append([]string{verb, strconv.Itoa(s.chromePid)}, args...)
	ctx, cancel := context.WithTimeout(context.Background(), uidriveLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(s.r.bin, "uidrive"), argv...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code, err = exit.ExitCode(), nil
	}
	s.logf("uidrive %s: exit %d %v\n%s", strings.Join(argv, " "), code, err, stderr.String())
	return stdout.String(), code, err
}

// clickOn clicks a control with uidrive click-on. If the focus guard refuses (exit
// 3), it brings this Chrome to the front once and clicks again, as cc2_click does.
func (s *session) clickOn(args ...string) (int, error) {
	_, code, err := s.uidrive("click-on", args...)
	if err == nil && code == uidriveGuard {
		_, _, _ = s.uidrive("activate")
		_, code, err = s.uidrive("click-on", args...)
	}
	return code, err
}

// probeLine is one output line of test/probe.
type probeLine struct {
	Step   int    `json:"step"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Text   string `json:"text"`
	Raw    string `json:"raw"`
	Detail string `json:"detail"`
}

// probeText returns the text of the call of a step in the output of a probe.
func probeText(out string, step int) (string, bool) {
	for _, line := range strings.Split(out, "\n") {
		var l probeLine
		if json.Unmarshal([]byte(line), &l) == nil && l.Step == step && l.Kind == "call" && l.Status == "result" {
			return l.Text, true
		}
	}
	return "", false
}

// writeCalls writes a call list of the probe into the m3 folder.
func (s *session) writeCalls(name, list string) (string, error) {
	file := filepath.Join(s.m3, name)
	return file, os.WriteFile(file, []byte(list), 0o600)
}

// ready is the ready loop: browser_status until the result has no code and has
// browser.name (m1_chrome.sh, cc1_try_ready).
func (s *session) ready() error {
	calls, err := s.writeCalls("ready-calls.json", `[{"call": "browser_status", "timeout": "30s"}]`)
	if err != nil {
		return err
	}
	probe := filepath.Join(s.r.bin, "probe")
	end := time.Now().Add(readyLimit)
	last := ""
	for time.Now().Before(end) {
		out, _ := s.runTool(time.Minute, probe, "--calls", calls, "--", s.r.lba, "mcp", "--client-name", readyClient)
		if text, ok := probeText(out, 1); ok {
			var result struct {
				Code    *string `json:"code"`
				Browser struct {
					Name string `json:"name"`
				} `json:"browser"`
			}
			if json.Unmarshal([]byte(text), &result) == nil && result.Code == nil && result.Browser.Name != "" {
				return nil
			}
			last = text
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("no host link after %s: %s", readyLimit, clip(last, 200))
}

// pair pairs the browser of the profile Default, as a person does: browser_launch
// opens the prompt, and a click on Confirm answers it (m1_chrome.sh, cc1_bind).
func (s *session) pair() error {
	calls, err := s.writeCalls("pair-calls.json",
		`[{"call": "browser_status", "timeout": "30s"}, {"call": "browser_launch", "timeout": "60s"}]`)
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(s.r.bin, "probe"), "--calls", calls, "--",
		s.r.lba, "mcp", "--profile", scratch.DefaultProfile, "--client-name", pairClient)
	cmd.Env = s.env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("pairing: %v", err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	isDone := func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
	shown := false
	for end := time.Now().Add(confirmWait); !isDone() && time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		out, code, err := s.uidrive("list", "--role", "AXButton", "--name", "Confirm")
		if err == nil && code == 0 && strings.TrimSpace(out) != "" {
			shown = true
			break
		}
	}
	if shown && !isDone() {
		time.Sleep(pressSettle)
		code, err := s.clickOn("--role", "AXButton", "--name", "Confirm")
		if err != nil || code != 0 {
			_ = cmd.Process.Kill()
			<-done
			return fmt.Errorf("pairing: uidrive click-on Confirm exited with %d %v", code, err)
		}
	}
	select {
	case <-done:
	case <-time.After(pairLimit):
		_ = cmd.Process.Kill()
		<-done
		return fmt.Errorf("pairing: no reply of browser_launch after %s", pairLimit)
	}
	s.logf("pairing probe:\n%s%s", stdout.String(), stderr.String())
	if !shown {
		return fmt.Errorf("pairing: no Confirm button after %s", confirmWait)
	}
	text, ok := probeText(stdout.String(), 2)
	var result struct {
		Code   *string `json:"code"`
		Result struct {
			Paired bool `json:"paired"`
		} `json:"result"`
	}
	if !ok || json.Unmarshal([]byte(text), &result) != nil || result.Code != nil || !result.Result.Paired {
		return fmt.Errorf("pairing: browser_launch gave %s", clip(text, 300))
	}
	s.r.printf("NOTE session: paired the profile %s of scratch Chrome %d", scratch.DefaultProfile, s.chromePid)
	return nil
}

// seed runs gaterun seed on the Chrome of the session (#242, #264). It must print one
// SEED line for each loopback host with the port of the test server, and exit 0.
func (s *session) seed() error {
	out, err := s.runTool(seedLimit, filepath.Join(s.r.bin, "gaterun"), "seed", "--bin", s.r.bin,
		"--port", strconv.Itoa(s.port), "--pid", strconv.Itoa(s.chromePid))
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if line != "" {
			s.r.printf("%s", line)
		}
	}
	if err != nil {
		return fmt.Errorf("seed: %v", err)
	}
	for _, host := range []string{"127.0.0.1", "localhost", "[::1]"} {
		if !strings.Contains(out, fmt.Sprintf("SEED %s:%d ", host, s.port)) {
			return fmt.Errorf("seed: no SEED line for %s:%d", host, s.port)
		}
	}
	return nil
}

// auditFile returns the audit file of the session, built from LBA_TEST_ROOT. It
// refuses a root that is not set, not absolute, or a path that is not below it
// (ruling R20): the audit log of the user is never moved or removed.
func auditFile(root string) (string, error) {
	if root == "" || !filepath.IsAbs(root) {
		return "", fmt.Errorf("LBA_TEST_ROOT is not set to an absolute path, so the runner moves and removes no audit file")
	}
	path := filepath.Join(root, "state", "audit.jsonl")
	if rel, err := filepath.Rel(root, path); err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("the audit file %s is not below LBA_TEST_ROOT %s", path, root)
	}
	return path, nil
}

// moveSetupAudit appends the lines of the audit file to setup-audit.jsonl and
// removes the file. It runs after each session step that started an lba mcp, after
// the end of that lba mcp.
func (s *session) moveSetupAudit() error {
	return moveAudit(s.root, filepath.Join(s.m3, "setup-audit.jsonl"))
}

// moveAudit appends the audit file of the root to dest and removes it. With no audit
// file it makes dest, empty, if dest does not exist.
func moveAudit(root, dest string) error {
	src, err := auditFile(root)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if data == nil {
		return nil
	}
	return os.Remove(src)
}

// liveDaemons returns the pids of each socket in $LBA_TEST_ROOT/state/sock whose pid
// lives and runs the lba of the session. A process is an lba mcp of the run by the
// path of the lba program, never by the text "lba mcp" (fact K11). only, if not
// empty, keeps the daemons whose command has --client-name <only>: in a pair run two
// clients share the root (#360).
func liveDaemons(root, lba, only string) []int {
	return liveDaemonsIn(filepath.Join(root, "state", "sock"), lba, only, nil)
}

// liveDaemonsIn is liveDaemons on one socket folder, with no socket whose name is in
// skip.
func liveDaemonsIn(dir, lba, only string, skip map[string]bool) []int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var pids []int
	for _, e := range entries {
		pid, ok := paths.SocketPID(e.Name())
		if !ok || skip[e.Name()] {
			continue
		}
		if _, alive := (scratch.RealProcs{}).Info(pid); !alive {
			continue
		}
		out, err := exec.Command("/bin/ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
		command := strings.TrimSpace(string(out))
		if err != nil || !strings.HasPrefix(command, lba+" mcp") {
			continue
		}
		if only != "" && !hasClientName(command, only) {
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

// hasClientName reports whether a command has the arguments --client-name <name>.
func hasClientName(command, name string) bool {
	fields := strings.Fields(command)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "--client-name" && fields[i+1] == name {
			return true
		}
	}
	return false
}

// writeState writes session.json: a new file, then a rename. writeMu keeps two
// writers (the run and the signal handler) off the one temporary file.
func (s *session) writeState() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	data, err := json.MarshalIndent(s.state, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.m3, "session.json"), append(data, '\n'))
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *session) addClient(c clientRef) {
	s.mu.Lock()
	s.state.Clients = append(s.state.Clients, c)
	s.mu.Unlock()
	if err := s.writeState(); err != nil {
		s.logf("session.json: %v", err)
	}
}

func (s *session) dropClient(pid int) {
	s.mu.Lock()
	s.state.Clients = slices.DeleteFunc(s.state.Clients, func(c clientRef) bool { return c.Pid == pid })
	s.mu.Unlock()
	if err := s.writeState(); err != nil {
		s.logf("session.json: %v", err)
	}
}

// end is the end of the session: the test server, and with Chrome scratch stop
// --pass, which shows that the pids of the real Chrome did not change. It reports
// whether the end passed.
func (s *session) end() bool {
	s.stopServer()
	ok := !s.real || s.realAfter()
	if s.chrome {
		if _, err := s.scratchRun("stop", "--pass"); err != nil {
			ok = false
			s.r.printf("FAIL END: %v", err)
		} else {
			s.r.printf("PASS END: scratch stop --pass found the real Chrome pids unchanged")
		}
		s.chromePid = 0
	}
	s.mu.Lock()
	s.state.Ended, s.state.ChromePid = true, 0
	s.mu.Unlock()
	if err := s.writeState(); err != nil {
		s.logf("session.json: %v", err)
	}
	if s.log != nil {
		s.log.Close()
	}
	return ok
}

// stopGroups ends process groups at the same time: SIGTERM to each, then SIGKILL
// after groupStopWait to each that still lives, so two clients of a pair run end
// within one wait (#360). A group is that of a process that this runner started, or
// one that session.json names with the same start time.
func stopGroups(refs []clientRef) {
	var live []clientRef
	for _, c := range refs {
		if c.Pgid > 1 {
			_ = syscall.Kill(-c.Pgid, syscall.SIGTERM)
			live = append(live, c)
		}
	}
	for end := time.Now().Add(groupStopWait); len(live) > 0 && time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		live = slices.DeleteFunc(live, func(c clientRef) bool {
			_, alive := (scratch.RealProcs{}).Info(c.Pid)
			return !alive && !groupAlive(c.Pgid)
		})
	}
	for _, c := range live {
		_ = syscall.Kill(-c.Pgid, syscall.SIGKILL)
	}
}

// groupAlive reports whether a process of the group still lives: kill(-pgid, 0).
func groupAlive(pgid int) bool { return syscall.Kill(-pgid, 0) == nil }

// runStop runs the stop command of a template, with a limit. Its output goes to w.
func runStop(st *stopRef, w io.Writer) error {
	if st == nil || len(st.Argv) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopCmdLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, st.Argv[0], st.Argv[1:]...)
	cmd.Env = envOf(st.Env)
	if st.Dir != "" {
		if info, err := os.Stat(st.Dir); err == nil && info.IsDir() {
			cmd.Dir = st.Dir
		}
	}
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

// envOf is baseEnv and the variables of a template, in the order of their names.
// The client and the stop command of its template get it; the client also gets
// pass_env (launch.clientEnv).
func envOf(vars map[string]string) []string {
	env := baseEnv()
	for _, k := range slices.Sorted(maps.Keys(vars)) {
		env = append(env, k+"="+vars[k])
	}
	return env
}

// baseEnv is the part of the environment of the runner that each client gets.
func baseEnv() []string {
	var env []string
	for _, name := range []string{"PATH", "HOME", "TMPDIR"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// stopAll is the work of the signal handler: each live client group, the stop of
// each template, the test server, and the scratch Chrome.
func (s *session) stopAll() {
	s.mu.Lock()
	clients := slices.Clone(s.state.Clients)
	s.mu.Unlock()
	stopGroups(clients)
	for _, c := range clients {
		if err := runStop(c.Stop, s.logWriter()); err != nil {
			s.logf("stop of %s: %v", c.Cell, err)
		}
	}
	s.mu.Lock()
	s.state.Clients = []clientRef{}
	s.mu.Unlock()
	s.stopServer()
	if s.chrome {
		_, _ = s.scratchRun("stop")
	}
	if s.real {
		s.realAfter()
	}
	s.mu.Lock()
	s.state.Ended, s.state.ChromePid = true, 0
	s.mu.Unlock()
	_ = s.writeState()
}

func (s *session) logWriter() io.Writer {
	if s.log != nil {
		return s.log
	}
	return io.Discard
}

// cleanSession ends what a session of an earlier call left: each client group and
// the test server whose pid lives with the recorded start time, and the stop of each
// recorded home. It prints one line CLEAN <what> <pid> for each process that it
// ended, and marks the file ended. The scratch Chrome has its own cover: the watcher
// of scratch start --owner, and the next scratch prepare.
func cleanSession(m3 string, w io.Writer) error {
	file := filepath.Join(m3, "session.json")
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var st sessionFile
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("%s: %v", file, err)
	}
	if st.Ended {
		return nil
	}
	same := func(p procRef) bool {
		start, alive := (scratch.RealProcs{}).Info(p.Pid)
		return p.Pid > 1 && alive && start == p.Start
	}
	var live []clientRef
	for _, c := range st.Clients {
		if same(procRef{Pid: c.Pid, Start: c.Start}) {
			live = append(live, c)
		}
	}
	stopGroups(live)
	for _, c := range live {
		fmt.Fprintf(w, "CLEAN client %d\n", c.Pid)
	}
	for _, c := range st.Clients {
		var log bytes.Buffer
		if err := runStop(c.Stop, &log); err != nil {
			fmt.Fprintf(w, "NOTE clean: the stop of %s: %v\n", c.Cell, err)
		}
	}
	if st.Server != nil && same(*st.Server) {
		_ = syscall.Kill(st.Server.Pid, syscall.SIGTERM)
		for end := time.Now().Add(groupStopWait); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			if _, alive := (scratch.RealProcs{}).Info(st.Server.Pid); !alive {
				break
			}
		}
		if same(*st.Server) {
			_ = syscall.Kill(st.Server.Pid, syscall.SIGKILL)
		}
		fmt.Fprintf(w, "CLEAN server %d\n", st.Server.Pid)
	}
	st.Ended, st.Clients, st.Server, st.ChromePid = true, []clientRef{}, nil, 0
	out, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(file, append(out, '\n'))
}

// cleanVerb is clientrun clean <out folder>.
func cleanVerb(out string, stdout io.Writer) int {
	if !filepath.IsAbs(out) {
		fmt.Fprintln(stdout, "FAIL clean: the out folder must be an absolute path")
		return exitUsage
	}
	if err := cleanSession(filepath.Join(out, "m3"), stdout); err != nil {
		fmt.Fprintf(stdout, "FAIL clean: %v\n", err)
		return exitFail
	}
	return exitOK
}

// copyNewLines copies the whole lines of src after its first from bytes to dest. A
// src that is now shorter than from was written again, so all its lines count.
func copyNewLines(src string, from int64, dest string) error {
	var data []byte
	if src != "" {
		f, err := os.Open(src)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		default:
			defer f.Close()
			if info, err := f.Stat(); err == nil && info.Size() < from {
				from = 0
			}
			if _, err := f.Seek(from, io.SeekStart); err != nil {
				return err
			}
			if data, err = io.ReadAll(f); err != nil {
				return err
			}
			if end := bytes.LastIndexByte(data, '\n'); end >= 0 {
				data = data[:end+1]
			} else {
				data = nil
			}
		}
	}
	return os.WriteFile(dest, data, 0o600)
}

// fileSize returns the size of a file, and 0 for no file.
func fileSize(file string) int64 {
	info, err := os.Stat(file)
	if err != nil {
		return 0
	}
	return info.Size()
}

// readLines returns the lines of a file, with no empty line.
func readLines(file string) []string {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		if line := sc.Text(); strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return audit.CutText(s, n) + "..."
}
