//go:build lbatest

package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/test/gate/scratch"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// This file holds the live run: the run order, and the rules of the frame of
// test/acceptance/m1_chrome.sh. Each row starts and stops its own scratch Chrome. A
// failed row stops its Chrome and reads the screen lock, and the run goes on. END runs
// scratch stop --pass, which is the proof that the real Chrome stayed as it was.

const (
	scratchLimit = 5 * time.Minute  // The limit of one scratch call. A setup run is the long one.
	serverWait   = 10 * time.Second // The wait for the port line of the page server.
	homeMain     = "main"
	homeTap      = "tap"
	homePlain    = "none" // The stand-in of a home for a row with no Chrome, in a run with no Chrome.
)

// engine is one live run of the rows of one gate step.
type engine struct {
	o      runOptions
	rows   []*Row
	repo   string // The repository root.
	bin    string // The folder of the gate tools, as an absolute path.
	stdout io.Writer
	launch *launcher
	acts   chromeActs // The acts on a Chrome: the engine itself, or the recorder of a test.

	out     string   // LBA_GATE_OUT.
	m22     string   // <out>/<evidence>, the evidence folder: <out>/m22 by default.
	log     *os.File // <out>/<evidence>/gaterun.log: each scratch and uidrive call.
	version string   // The Chrome version of the record lines, or "-".

	homes    map[string]*home
	order    []*home  // The homes in the order of their start.
	nextHome int      // The number of the next home after main.
	audits   []string // The copies of the audit logs of the homes that are gone.
	port     int      // The port of the page server. 0: no server.

	mu      sync.Mutex
	servers map[*exec.Cmd]bool

	ctx    context.Context // It ends at a signal, and the command of a cmd step ends with it.
	cancel context.CancelFunc

	locked bool // A row found the screen locked, so only END runs after it.
	failed int
}

// stageError is a failure before the first row: of a prerequisite, or of the seed.
type stageError struct {
	stage string // "prereq" or "seed"
	err   error
}

func (s *stageError) Error() string { return s.err.Error() }
func (s *stageError) Unwrap() error { return s.err }

func prereq(format string, args ...any) error {
	return &stageError{"prereq", fmt.Errorf(format, args...)}
}

// runLive runs the rows of one gate step, those of Table.pick. run calls it after the
// table passed the validator and after the check gate binaries.
func runLive(o runOptions, rows []*Row, stdout io.Writer) int {
	if len(rows) == 0 {
		fmt.Fprintf(stdout, "FAIL table: no row of step %s\n", o.step)
		return 1
	}
	root, err := repo.Root()
	if err != nil {
		fmt.Fprintf(stdout, "FAIL prereq: %v\n", err)
		return 1
	}
	bin, err := filepath.Abs(o.bin)
	if err != nil {
		fmt.Fprintf(stdout, "FAIL prereq: %v\n", err)
		return 1
	}
	e := &engine{
		o: o, rows: rows, repo: root, bin: bin, stdout: stdout,
		launch: newLauncher(filepath.Join(bin, "lba")),
		homes:  map[string]*home{}, servers: map[*exec.Cmd]bool{}, nextHome: 2, version: "-",
	}
	e.acts = e
	e.ctx, e.cancel = context.WithCancel(context.Background())
	defer e.cancel()
	return e.run()
}

func (e *engine) logf(format string, args ...any) {
	if e.log != nil {
		fmt.Fprintf(e.log, format+"\n", args...)
	}
}

// logWriter returns the log of the run, or a writer that drops the text.
func (e *engine) logWriter() io.Writer {
	if e.log != nil {
		return e.log
	}
	return io.Discard
}

func (e *engine) run() int {
	// A signal ends the daemons, the servers, and each scratch Chrome of the run. The
	// watcher of scratch stops the Chrome too when this process is gone.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer func() {
		signal.Stop(signals)
		close(signals)
	}()
	go func() {
		sig, ok := <-signals
		if !ok {
			return
		}
		fmt.Fprintf(e.stdout, "FAIL run: stopped by the signal %v\n", sig)
		e.cleanup()
		os.Exit(1)
	}()

	if err := e.setup(); err != nil {
		stage := "prereq"
		var staged *stageError
		if errors.As(err, &staged) {
			stage = staged.stage
		}
		fmt.Fprintf(e.stdout, "FAIL %s: %v\n", stage, err)
		e.cleanup()
		return 1
	}
	defer e.stopServers()
	if e.log != nil {
		defer e.log.Close()
	}

	for _, r := range e.rows {
		e.runRow(r)
	}
	if anyChrome(e.rows) && !e.end() {
		e.failed++
	}
	if e.failed > 0 {
		fmt.Fprintf(e.stdout, "FAIL run: %d rows failed\n", e.failed)
		return 1
	}
	return 0
}

// setup makes the environment of the run: the main home with its server, its pairing,
// and its seed, or with no Chrome only the two folders. Either way it makes the
// evidence folder and the log of the run. Then it drops the lines of this step, or
// with --only those of its rows, from images.md.
func (e *engine) setup() error {
	if anyChrome(e.rows) {
		worker := filepath.Join(e.repo, "extension", "dist", "worker.js")
		if _, err := os.Stat(worker); err != nil {
			return prereq("no extension/dist/worker.js: run make build")
		}
		if err := needTag(e.launch.lba); err != nil {
			return prereq("%v", err)
		}
		if v, err := scratch.ChromeVersion(scratch.ChromePath()); err == nil {
			e.version = v
		} else {
			return prereq("no Chrome version: %v", err)
		}
		if _, err := e.ensureHome(homeMain, homeSpec{}, e.profilesOf(homeMain)); err != nil {
			return err
		}
	} else {
		// No scratch tool, no server, and no seed. A call step still starts lba mcp,
		// and a build with no tag would use the real state folder of the person.
		if anyCall(e.rows) {
			if err := needTag(e.launch.lba); err != nil {
				return prereq("%v", err)
			}
		}
		root, err := envFolder(scratch.EnvRoot, "gaterun-root-")
		if err != nil {
			return prereq("%v", err)
		}
		out, err := envFolder(scratch.EnvOut, "gaterun-out-")
		if err != nil {
			return prereq("%v", err)
		}
		e.out = out
		h := &home{key: homePlain, root: root, env: []string{scratch.EnvRoot + "=" + root, scratch.EnvOut + "=" + out}}
		e.homes[homePlain] = h
		if err := e.openOut(); err != nil {
			return prereq("%v", err)
		}
	}
	if err := cleanImages(e.imagesFile(), e.o.step, e.o.only); err != nil {
		return prereq("%v", err)
	}
	return nil
}

// needTag refuses an lba with no tag lbatest. A build with no tag ignores the scratch
// variables, so its browser_launch and its register would reach the real Chrome. Only
// a tagged build holds this name (m1_prereqs of m1_chrome.sh).
func needTag(lba string) error {
	data, err := os.ReadFile(lba)
	if err != nil {
		return fmt.Errorf("cannot read %s: %v", lba, errors.Unwrap(err))
	}
	if !bytes.Contains(data, []byte(scratch.EnvHome)) {
		return fmt.Errorf("%s has no tag lbatest", lba)
	}
	return nil
}

// releaseDir is the folder of the gate archives in --bin, which make gate-archive
// writes.
const releaseDir = "release"

// isDir reports whether the path is a folder.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// envFolder returns the folder that a variable names, and makes it. With no value it
// makes a new temporary folder.
func envFolder(name, pattern string) (string, error) {
	if dir := os.Getenv(name); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("%s %q is not an absolute path", name, dir)
		}
		return dir, os.MkdirAll(dir, 0o700)
	}
	return os.MkdirTemp("", pattern)
}

// serverLogName is the file name of the log of each page server of the run in
// LBA_GATE_OUT. --record and --evidence can not have it.
const serverLogName = "server.log"

// serverLog is the log of each page server of the run.
func (e *engine) serverLog() string { return filepath.Join(e.out, serverLogName) }

// openOut makes the evidence folder <out>/<evidence> and opens the log of the run.
// e.out is set.
func (e *engine) openOut() error {
	e.m22 = filepath.Join(e.out, e.o.evidence)
	if err := os.MkdirAll(e.m22, 0o700); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(e.m22, "gaterun.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	e.log = log
	e.logf("== run of step %s, %s", e.o.step, time.Now().UTC().Format(time.RFC3339))
	return nil
}

// envOf returns the environment of a tool on a home: that of the runner, with the
// scratch variables of the home in the place of its own.
func (e *engine) envOf(h *home) []string {
	return append(repo.EnvWithout(scratch.EnvHome, scratch.EnvRoot, scratch.EnvOut), h.env...)
}

// scratchRun runs the scratch program with one environment and returns its stdout.
// The runner uses the program and not the library, so the check gate binaries covers
// what the run starts.
func (e *engine) scratchRun(env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), scratchLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(e.bin, "scratch"), args...)
	cmd.Env = env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	e.logf("scratch %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	if err != nil {
		why := cmp.Or(strings.TrimSpace(stderr.String()), err.Error())
		return stdout.String(), fmt.Errorf("scratch %s: %s", args[0], oneLine(why))
	}
	return stdout.String(), nil
}

// scratch runs one scratch verb on a home.
func (e *engine) scratch(h *home, args ...string) (string, error) {
	return e.scratchRun(e.envOf(h), args...)
}

// oneLine puts a text of some lines on one line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

var listening = regexp.MustCompile(`(?m)^listening on http://127\.0\.0\.1:([0-9]+)$`)

// startServer starts one page server on a free port, with the log of the run, and
// returns it with its port. The server opens the log with append, so two servers can
// share it. When make gate-archive made the folder <bin>/release, the server gets it
// as --assets, so a row can load a gate archive from $base/release/ (#481).
func (e *engine) startServer(name string) (*exec.Cmd, int, error) {
	errFile := filepath.Join(e.m22, name+".err")
	// The child opens the file, and a read can come first. An old file could give
	// the port of an earlier run (#179).
	stderr, err := os.OpenFile(errFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, 0, err
	}
	defer stderr.Close()
	args := []string{"--addr", "127.0.0.1:0", "--pages", filepath.Join(e.repo, "test", "pages"), "--log", e.serverLog()}
	if release := filepath.Join(e.bin, releaseDir); isDir(release) {
		args = append(args, "--assets", release)
	}
	cmd := exec.Command(filepath.Join(e.bin, "server"), args...)
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, 0, fmt.Errorf("start the page server: %w", err)
	}
	e.mu.Lock()
	e.servers[cmd] = true
	e.mu.Unlock()
	for end := time.Now().Add(serverWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		data, _ := os.ReadFile(errFile)
		if m := listening.FindSubmatch(data); m != nil {
			port, _ := strconv.Atoi(string(m[1]))
			return cmd, port, nil
		}
	}
	e.stopServer(cmd)
	return nil, 0, fmt.Errorf("no port in %s after %s", errFile, Duration(serverWait))
}

// stopServer ends one page server. It is a child of this process.
func (e *engine) stopServer(cmd *exec.Cmd) {
	e.mu.Lock()
	known := e.servers[cmd]
	delete(e.servers, cmd)
	e.mu.Unlock()
	if !known {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	_ = cmd.Wait()
}

func (e *engine) stopServers() {
	e.mu.Lock()
	var all []*exec.Cmd
	for cmd := range e.servers {
		all = append(all, cmd)
	}
	e.mu.Unlock()
	for _, cmd := range all {
		e.stopServer(cmd)
	}
}

// cleanup ends all that the run started: the command of a cmd step, its daemons, its
// servers, and each scratch Chrome, with a stop that keeps the homes as evidence.
func (e *engine) cleanup() {
	e.cancel()
	e.launch.stopAll()
	e.stopServers()
	for _, h := range e.order {
		if h.chrome() && !h.gone {
			_ = e.acts.stopChrome(h)
		}
	}
}

// end is the last step of a run with a Chrome: scratch stop --pass for each home that
// still exists. It compares the real Chrome pids with those from before the run, and
// then it removes the home and the root.
func (e *engine) end() bool {
	ok := true
	var notes []string
	for _, h := range e.order {
		if !h.chrome() || h.gone {
			continue
		}
		note, err := e.pass(h)
		if err != nil {
			ok = false
			note = err.Error()
		}
		if h.key != homeMain {
			note = "[home " + h.key + "] " + note
		}
		notes = append(notes, note)
	}
	text := strings.Join(notes, " ")
	result := "PASS"
	if !ok {
		result = "FAIL"
	}
	fmt.Fprintf(e.stdout, "%s END: %s\n", result, text)
	e.rowLine("END", result, scrubCell(text))
	return ok
}

// pass keeps the audit log of a home as audit-<step>-<home>.jsonl, and then runs
// scratch stop --pass on it. The name has the step, so a run of g2 keeps the copy of
// the run of g1 in the same output folder.
func (e *engine) pass(h *home) (string, error) {
	keep := filepath.Join(e.m22, "audit-"+e.o.step+"-"+h.fileKey()+".jsonl")
	if err := copyFile(h.auditFile(), keep, 0o600); err == nil {
		e.audits = append(e.audits, keep)
	}
	h.gone = true
	out, err := e.scratch(h, "stop", "--pass")
	if err != nil {
		return "", err
	}
	return oneLine("scratch stop --pass found the real Chrome pids unchanged. " + out), nil
}

// profilesOf returns the profiles of the rows that run on one shared home, in the
// order of the rows. The main home has the profile Default when no row names one.
func (e *engine) profilesOf(key string) []string {
	var list []string
	for _, r := range e.rows {
		if homeKey(r) == key && !slices.Contains(list, r.Chrome.Profile) {
			list = append(list, r.Chrome.Profile)
		}
	}
	if len(list) == 0 {
		list = []string{defaultProfile}
	}
	return list
}

// homeKey names the home of a row: main, tap, or a home of its own.
func homeKey(r *Row) string {
	switch {
	case r.Chrome.Off:
		return homePlain
	case r.Chrome.OwnHome:
		return "own:" + r.ID
	case r.Chrome.Tap:
		return homeTap
	}
	return homeMain
}

// runRow runs one row and writes its verdict.
func (e *engine) runRow(r *Row) {
	if e.locked {
		e.failed++
		fmt.Fprintf(e.stdout, "FAIL %s: not run, the screen locked\n", r.ID)
		e.rowLine(r.ID, "FAIL", "not run, the screen locked")
		return
	}
	rr := newRowRun(e, r)
	reason := rr.run()
	evidence := e.o.evidence + "/" + r.ID + "/"
	if reason == "" {
		fmt.Fprintf(e.stdout, "PASS %s\n", r.ID)
		e.rowLine(r.ID, "PASS", evidence)
		rr.verdict("PASS")
		return
	}
	e.failed++
	// A locked screen reads as no window, no match, and no image, so the reason would
	// name a fault that the row never saw. The lock read names no pid.
	line, cell := reason, reason
	if !r.Chrome.Off && (&ui{bin: e.bin, log: e.logWriter()}).locked() {
		e.locked = true
		line = "the screen locked"
		cell = "the screen locked. The step saw: " + reason
	}
	fmt.Fprintf(e.stdout, "FAIL %s: %s\n", r.ID, line)
	if e.locked {
		fmt.Fprintf(e.stdout, "NOTE %s: the step saw: %s\n", r.ID, reason)
	}
	e.rowLine(r.ID, "FAIL", scrubCell(cell)+"; "+evidence)
	rr.verdict("FAIL: " + cell)
}
