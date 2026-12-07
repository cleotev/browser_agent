//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/test/gate/auditcount"
	"github.com/cleotev/browser_agent/test/gate/scratch"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// This file holds the runner of one call: the plan of a run or of a grid, the void
// repeats, the list file with --resume (ruling R6, R21, R24), the chain rows with
// their filter and the key accepted, and the signal handler (ruling R13).

const voidTries = 3 // A grid repeats a void run at most 2 times.

// listRun is one planned run in the list file.
type listRun struct {
	Cell   string   `json:"cell"`
	Task   string   `json:"task"`
	Mode   string   `json:"mode"`
	N      int      `json:"n"`
	Record *string  `json:"record"`
	Voids  []string `json:"voids"`
	Skip   *string  `json:"skip"`
}

// listFilter is the filter of a grid, so that a resume runs the same grid.
type listFilter struct {
	Cell []string `json:"cell"`
	Task []string `json:"task"`
	Mode string   `json:"mode"`
	Runs int      `json:"runs"`
}

// rowResult is the last result of one chain row.
type rowResult struct {
	ID     string `json:"id"`
	Result string `json:"result"`
	Reason string `json:"reason"`
}

// fault is one count fault of "Chain faults".
type fault struct {
	Run    string `json:"run"`
	Reason string `json:"reason"`
}

// listFile is $LBA_GATE_OUT/m3/grid-<UTC>-<test>.json.
type listFile struct {
	Test    string      `json:"test"`
	Started string      `json:"started"`
	Commit  string      `json:"commit"`
	Stopped *string     `json:"stopped"`
	Filter  listFilter  `json:"filter"`
	Runs    []*listRun  `json:"runs"`
	Rows    []rowResult `json:"rows"`
	Faults  []fault     `json:"faults"`
	// RealProfile marks a grid of --real-profile (#368), so a resume takes the same kind.
	RealProfile bool `json:"real_profile,omitempty"`
	// DevTools marks a grid of --dev-tools (#423), so a resume lists the tools as the grid did.
	DevTools bool `json:"dev_tools,omitempty"`
}

// runner is one call of clientrun.
type runner struct {
	o      options
	t      *tables
	repo   string
	bin    string
	lba    string // The lba of the clients: <bin>/lba, or <repo>/lba with --real-profile.
	stdout io.Writer
	// toolsLba is the tagged lba of the tools/list helper (#360), <bin>/lba. With
	// --real-profile no client config names it (rule 8 of #368).
	toolsLba string

	outMu sync.Mutex
	mu    sync.Mutex
	stop  bool
	s     *session

	list     *listFile
	listPath string
}

func (r *runner) printf(format string, args ...any) {
	r.outMu.Lock()
	defer r.outMu.Unlock()
	fmt.Fprintf(r.stdout, format+"\n", args...)
}

func (r *runner) stopping() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stop
}

func (r *runner) setSession(s *session) {
	r.mu.Lock()
	r.s = s
	r.mu.Unlock()
}

// writeList writes the list file, if the call has one.
func (r *runner) writeList() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.list == nil || r.listPath == "" {
		return nil
	}
	data, err := json.MarshalIndent(r.list, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(r.listPath, append(data, '\n'))
}

// start runs a verb run or grid after the parse of its flags.
func start(o options, stdout io.Writer) int {
	r := &runner{o: o, stdout: stdout}
	root, err := repo.Root()
	if err != nil {
		r.printf("FAIL prereq: %v", err)
		return exitFail
	}
	r.repo = root
	bin := o.bin
	if bin == "" {
		exe, err := os.Executable()
		if err != nil {
			r.printf("FAIL prereq: %v", err)
			return exitFail
		}
		bin = filepath.Dir(exe)
	}
	if r.bin, err = filepath.Abs(bin); err != nil {
		r.printf("FAIL prereq: %v", err)
		return exitFail
	}
	r.lba = filepath.Join(r.bin, "lba")
	r.toolsLba = r.lba
	if o.real {
		r.lba = filepath.Join(root, "lba") // The release build of make build (rule 3 of #368).
	}
	cells := o.cells
	if cells == "" {
		cells = filepath.Join(root, defaultCells)
	}
	if o.resume != "" {
		// The test and the filters of the grid come from its list file, into r.o.
		if code := r.readResume(); code != exitOK {
			return code
		}
	}
	if r.t, err = loadTables(cells); err != nil {
		r.printf("FAIL table: %v", err)
		return exitFail
	}
	var plan []*planned
	var skips []string
	if r.o.verb == "run" {
		p, err := r.planRun()
		if err != nil {
			r.printf("FAIL table: %v", err)
			return exitFail
		}
		plan = []*planned{p}
	} else if plan, skips, err = r.planGrid(); err != nil {
		r.printf("FAIL table: %v", err)
		return exitFail
	}
	if r.o.real {
		// The rules of the real profile, before any program starts, also in a dry run.
		if line := r.realRefusal(open(plan)); line != "" {
			r.printf("%s", line)
			return exitFail
		}
	}
	if r.o.dry {
		return r.printDry(plan, skips)
	}
	for _, line := range skips {
		r.printf("%s", line)
	}
	return r.live(plan)
}

// planRun is the one run of the verb run.
func (r *runner) planRun() (*planned, error) {
	cell := r.t.cells[r.o.cell[0]]
	if cell == nil {
		return nil, tableErr(r.t.cellsFile, "unknown cell %q", r.o.cell[0])
	}
	task := r.t.tasks[r.o.task[0]]
	if task == nil {
		return nil, tableErr(filepath.Join(r.t.dir, "tasks"), "unknown task id %q", r.o.task[0])
	}
	mode := r.o.mode
	if mode == "" {
		mode = cell.DefaultMode
	}
	if cause := cell.skipOf(task.ID); cause != "" {
		r.printf("NOTE %s %s: the cell table has the skip %q, and run runs it", cell.ID, task.ID, cause)
	}
	if task.Test == "T25" {
		r.printf("NOTE %s %s: a task of T25 runs alone here, with no pair and no verdict", cell.ID, task.ID)
	}
	return &planned{cell: cell, task: task, mode: mode, n: 1}, nil
}

// planGrid plans the runs of a grid, or takes them from the list file of a resume.
// It returns the SKIP lines of the cells and tasks with a skip.
func (r *runner) planGrid() ([]*planned, []string, error) {
	test := r.o.test
	var skips []string
	skipLine := func(line string) {
		if !slices.Contains(skips, line) {
			skips = append(skips, line)
		}
	}
	if r.list != nil {
		// A resume: the planned runs of the list file.
		var plan []*planned
		for _, e := range r.list.Runs {
			cell, task := r.t.cells[e.Cell], r.t.tasks[e.Task]
			if cell == nil {
				return nil, nil, tableErr(r.t.cellsFile, "the list file names the unknown cell %q", e.Cell)
			}
			if task == nil {
				return nil, nil, tableErr(filepath.Join(r.t.dir, "tasks"), "the list file names the unknown task id %q", e.Task)
			}
			if e.Record == nil {
				// The skip of the cell table as it is now takes effect: a new skip or
				// skip_tasks value, and a skip that the table no longer has.
				e.Skip = nil
				if cause := cell.skipOf(task.ID); cause != "" {
					e.Skip = ptr(cause)
					skipLine(skipText(cell, task.ID, cause))
				}
			}
			plan = append(plan, &planned{cell: cell, task: task, mode: e.Mode, n: e.N, entry: e})
		}
		if test == "T25" {
			pairSkips, err := linkPairs(plan, gridOrder(r.t))
			if err != nil {
				return nil, nil, tableErr(r.listPath, "%v", err)
			}
			// The SKIP lines of a pair run name the pair, not one cell and task.
			skips = pairSkips
		}
		return plan, skips, nil
	}

	for _, id := range r.o.cell {
		if r.t.cells[id] == nil {
			return nil, nil, tableErr(r.t.cellsFile, "unknown cell %q", id)
		}
	}
	var fileTasks []*Task
	if test != "T9" || len(r.o.task) > 0 {
		var err error
		if fileTasks, err = r.t.testTasks(test); err != nil {
			return nil, nil, err
		}
	}
	for _, id := range r.o.task {
		if !slices.ContainsFunc(fileTasks, func(t *Task) bool { return t.ID == id }) {
			return nil, nil, tableErr(filepath.Join(r.t.dir, "tasks", strings.ToLower(test)+".json"), "unknown task id %q", id)
		}
	}
	if test == "T25" {
		return r.planPairs(fileTasks)
	}
	var plan []*planned
	for _, id := range gridOrder(r.t) {
		cell := r.t.cells[id]
		if len(r.o.cell) > 0 && !slices.Contains(r.o.cell, id) {
			continue
		}
		if cell.Client == clientProbe && test != "T9" {
			continue // The baseline is in a T9 grid only.
		}
		var tasks []*Task
		switch {
		case test == "T9" && len(r.o.task) == 0:
			tasks = []*Task{r.t.tasks[cell.T9Task]}
		case len(r.o.task) == 0:
			tasks = fileTasks
		default:
			for _, t := range fileTasks {
				if slices.Contains(r.o.task, t.ID) {
					tasks = append(tasks, t)
				}
			}
		}
		modes := []string{cell.DefaultMode}
		switch {
		case r.o.mode != "":
			modes = []string{r.o.mode}
		case test == "T8" && !r.o.real: // The real profile: the default mode only (#368).
			modes = cell.T8Modes
		}
		runs := testRuns[test]
		if r.o.runs > 0 {
			runs = r.o.runs
		}
		if cell.Client == clientProbe {
			runs = 1
		}
		for _, task := range tasks {
			cause := cell.skipOf(task.ID)
			if cause != "" {
				skipLine(skipText(cell, task.ID, cause))
			}
			for _, mode := range modes {
				for n := 1; n <= runs; n++ {
					e := &listRun{Cell: cell.ID, Task: task.ID, Mode: mode, N: n, Voids: []string{}}
					if cause != "" {
						e.Skip = ptr(cause)
					}
					plan = append(plan, &planned{cell: cell, task: task, mode: mode, n: n, entry: e})
				}
			}
		}
	}
	return plan, skips, nil
}

// gridOrder is the order in which a grid plans its cells: each probe cell (a scripted
// cell with no model, such as the baseline of T9) first, then the other cells, each
// group in the order of the cell table. So the baseline shows the loop breaker before
// a model run starts, and an edit of the order of cells.json cannot move it (#396).
func gridOrder(t *tables) []string {
	var probes, others []string
	for _, id := range t.order {
		if t.cells[id].Client == clientProbe {
			probes = append(probes, id)
		} else {
			others = append(others, id)
		}
	}
	return append(probes, others...)
}

// skipText is the SKIP line of a cell with skip, or of a task in its skip_tasks.
func skipText(cell *Cell, task, cause string) string {
	if cell.Skip != "" {
		return fmt.Sprintf("SKIP %s: %s", cell.ID, cause)
	}
	return fmt.Sprintf("SKIP %s %s: %s", cell.ID, task, cause)
}

// readResume reads the list file of --resume: the test and the filters.
func (r *runner) readResume() int {
	path, err := filepath.Abs(r.o.resume)
	if err != nil {
		r.printf("FAIL resume: %v", err)
		return exitFail
	}
	data, err := os.ReadFile(path)
	if err != nil {
		r.printf("FAIL resume: %v", err)
		return exitFail
	}
	list := &listFile{}
	if err := json.Unmarshal(data, list); err != nil || testRuns[list.Test] == 0 {
		r.printf("FAIL resume: %s is no list file of a grid", path)
		return exitFail
	}
	out := filepath.Dir(filepath.Dir(path))
	if filepath.Base(filepath.Dir(path)) != "m3" {
		r.printf("FAIL resume: %s is not in the folder m3 of an output folder", path)
		return exitFail
	}
	if r.o.out != "" && filepath.Clean(r.o.out) != out {
		r.printf("FAIL resume: the list file is in the output folder %s, not in --out %s", out, r.o.out)
		return exitUsage
	}
	if list.RealProfile != r.o.real {
		r.printf("FAIL resume: %s has real_profile %v, and the call has --real-profile %v", path, list.RealProfile, r.o.real)
		return exitUsage
	}
	if list.DevTools != r.o.devTools {
		r.printf("FAIL resume: %s has dev_tools %v, and the call has --dev-tools %v", path, list.DevTools, r.o.devTools)
		return exitUsage
	}
	r.o.out, r.o.test = out, list.Test
	r.o.cell, r.o.task, r.o.mode, r.o.runs = list.Filter.Cell, list.Filter.Task, list.Filter.Mode, list.Filter.Runs
	r.list, r.listPath = list, path
	return exitOK
}

// open returns the planned runs that have no record and no skip. The two runs of a
// pair run of T25 are open together: the pair run runs again in full.
func open(plan []*planned) []*planned {
	var list []*planned
	for _, p := range plan {
		if entryOpen(p) || p.peer != nil && entryOpen(p.peer) {
			list = append(list, p)
		}
	}
	return list
}

// entryOpen reports whether a planned run has no record and no skip.
func entryOpen(p *planned) bool {
	return p.entry == nil || p.entry.Record == nil && p.entry.Skip == nil
}

// refusal is the line of a planned run that this runner cannot run: a task with
// answers on a cell with no Chrome (no window to answer in), and a task with
// tool_timeout_s on a template whose tool_timeout is null.
func (r *runner) refusal(p *planned) string {
	switch {
	case len(p.task.Answers) > 0 && !p.cell.Chrome:
		return "the task has answers, and the cell has no Chrome to answer in"
	case p.peer != nil && !p.cell.Chrome:
		return "a pair run of T25 needs a cell with Chrome"
	case p.task.ToolTimeoutS != nil:
		if tpl, err := r.t.template(p.cell.Client); err == nil && tpl.ToolTimeout == nil {
			return "the task has tool_timeout_s, and the template " + p.cell.Client + " has no tool_timeout"
		}
	}
	return ""
}

// needTag refuses an lba with no tag lbatest: a build with no tag ignores the scratch
// variables, so a client that starts it drives the real Chrome. Only a tagged build
// holds the name LBA_TEST_CHROME_HOME (needTag of gaterun).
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

// usesLba reports whether a template of the plan names $lba, in client.json or in a
// file that it writes with references.
func (r *runner) usesLba(plan []*planned) bool {
	return slices.ContainsFunc(plan, func(p *planned) bool {
		tpl, err := r.t.template(p.cell.Client)
		return err == nil && tpl.refs["lba"]
	})
}

// live runs the planned runs of a call on one session.
func (r *runner) live(plan []*planned) int {
	todo := open(plan)
	m3 := filepath.Join(outFolder(r.o), "m3")
	if r.o.verb == "grid" && r.list == nil {
		r.list = &listFile{Test: r.o.test, Started: stamp(time.Now()), Commit: gitHead(r.repo), RealProfile: r.o.real,
			DevTools: r.o.devTools, Filter: listFilter{Cell: r.o.cell, Task: r.o.task, Mode: r.o.mode, Runs: r.o.runs},
			Rows: []rowResult{}, Faults: []fault{}}
		for _, p := range plan {
			r.list.Runs = append(r.list.Runs, p.entry)
		}
		r.listPath = filepath.Join(m3, fmt.Sprintf("grid-%s-%s.json", r.list.Started, r.o.test))
	}
	if r.list != nil {
		r.list.Stopped = nil // A resume sets it again only if it stops (ruling R21).
	}
	if len(todo) == 0 {
		// No open run: no session, no Chrome, no client (ruling R24).
		return r.finish(m3, true, false)
	}

	// The checks before any program starts: the refusals of a planned run, one kind
	// of session, a tagged lba and the probe of the tools/list call, the built
	// extension, and the root of a session with no Chrome.
	for _, p := range todo {
		if why := r.refusal(p); why != "" {
			r.printf("FAIL %s: %s", runID(time.Now(), p), why)
			return exitFail
		}
	}
	chrome := slices.ContainsFunc(todo, func(p *planned) bool { return p.cell.Chrome })
	if chrome && slices.ContainsFunc(todo, func(p *planned) bool { return !p.cell.Chrome }) {
		r.printf("FAIL prereq: the call has cells with and without chrome")
		return exitFail
	}
	// With --real-profile, rule 3 of #368 (in start) replaces the tag check of the lba of
	// the clients; the tools/list helper still needs the tagged lba.
	if !r.o.real && (chrome || r.usesLba(todo)) || hasNeeds(todo) {
		if err := needTag(r.toolsLba); err != nil {
			r.printf("FAIL prereq: %v", err)
			return exitFail
		}
	}
	if hasNeeds(todo) {
		if _, err := os.Stat(filepath.Join(r.bin, "probe")); err != nil {
			r.printf("FAIL prereq: tools/list: no probe in %s: run make gate-run-tools", r.bin)
			return exitFail
		}
	}
	if r.o.real {
		if err := r.realOut(m3); err != nil {
			r.printf("FAIL prereq: %v", err)
			return exitFail
		}
	} else if chrome {
		if _, err := os.Stat(filepath.Join(r.repo, "extension", "dist", "worker.js")); err != nil {
			r.printf("FAIL prereq: no extension/dist/worker.js: run make build")
			return exitFail
		}
	} else if _, err := auditFile(os.Getenv(scratch.EnvRoot)); err != nil {
		r.printf("FAIL prereq: a cell with chrome false needs LBA_TEST_ROOT: %v", err)
		return exitFail
	}
	// The session of an earlier call that did not end (ruling R13).
	if err := cleanSession(m3, r.stdout); err != nil {
		r.printf("FAIL prereq: %v", err)
		return exitFail
	}

	defer r.handleSignals()()
	if todo[0].peer != nil {
		return r.livePairs(todo, m3)
	}
	s, err := r.openSession(chrome)
	if s != nil {
		// The list file is written once the output folder passed scratch prepare.
		m3 = s.m3
		if werr := r.writeList(); err == nil {
			err = werr
		}
	}
	if err != nil {
		r.printf("FAIL session: %v", err)
		if s != nil {
			s.end()
		}
		return exitFail
	}

	var last *Record
	harness := false
	for _, p := range todo {
		var rec *Record
		var o outcome
		for try := 1; try <= voidTries; try++ {
			rec, o = s.runOne(p)
			if o.cut {
				select {} // The signal handler ends the process.
			}
			if o.harness != nil {
				r.printf("FAIL %s %s: %v", p.cell.ID, p.task.ID, o.harness)
				harness = true
			}
			if p.entry != nil && rec != nil {
				r.noteRun(p, rec, o)
			} else if len(o.faults) > 0 {
				harness = true // run: a chain fault gives the exit code 1.
			}
			if o.stayed {
				return r.stopStayed(s)
			}
			if harness && rec == nil {
				break
			}
			_ = r.writeList()
			if rec.Result != resultVoid || p.entry == nil {
				break
			}
		}
		last = rec
		if harness {
			break
		}
		if p.entry != nil && p.entry.Record == nil && rec != nil && rec.Result == resultVoid {
			r.printf("VOID %s %s: %s", p.cell.ID, p.task.ID, voidText(rec, o))
		}
	}
	ended := s.end()
	if r.o.verb == "run" {
		switch {
		case harness || !ended || last == nil:
			return exitFail
		case last.Result == resultPass:
			return exitOK
		case last.Result == resultVoid:
			return exitVoidRun
		}
		return exitResult
	}
	return r.finish(m3, ended, harness)
}

// noteRun writes a record into the entry of its planned run in the list file: a void
// run into voids, else as the record of record, and each count fault. r.mu: the
// signal handler writes the list file at any time.
func (r *runner) noteRun(p *planned, rec *Record, o outcome) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec.Result == resultVoid {
		p.entry.Voids = append(p.entry.Voids, rec.RunID)
	} else {
		p.entry.Record = ptr(rec.RunID)
	}
	for _, f := range o.faults {
		r.list.Faults = append(r.list.Faults, fault{Run: rec.RunID, Reason: f})
	}
}

// stopStayed stops the call after an lba mcp that stayed: the next run would not
// have a new daemon (rule 1).
func (r *runner) stopStayed(s *session) int {
	r.mu.Lock()
	if r.list != nil {
		r.list.Stopped = ptr(voidDaemonStayed)
	}
	r.mu.Unlock()
	_ = r.writeList()
	s.end()
	return exitFail
}

// voidText is the void reason of a record, with the text of the void when it has one.
func voidText(rec *Record, o outcome) string {
	if o.voidText == "" {
		return *rec.VoidReason
	}
	return *rec.VoidReason + ": " + o.voidText
}

// finish evaluates the chain rows of a grid, writes the list file, and gives the exit
// code of the grid.
func (r *runner) finish(m3 string, ended, harness bool) int {
	if r.list == nil {
		return exitOK
	}
	failed := r.evalRows(m3)
	// A grid with no open run starts no session, so the m3 folder can be new here.
	if err := os.MkdirAll(filepath.Dir(r.listPath), 0o700); err != nil {
		r.printf("FAIL list file: %v", err)
		return exitFail
	}
	if err := r.writeList(); err != nil {
		r.printf("FAIL list file: %v", err)
		return exitFail
	}
	r.printf("LIST %s", r.listPath)
	complete := !slices.ContainsFunc(r.list.Runs, func(e *listRun) bool { return e.Record == nil && e.Skip == nil })
	if !complete || failed || harness || !ended || len(r.list.Faults) > 0 {
		return exitFail
	}
	return exitOK
}

// gitHead is the commit of the checkout at root, or "" when git cannot read it.
func gitHead(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// inFilter reports whether a chain row is inside the --cell and --task filter.
func inFilter(row *Row, f listFilter) bool {
	if len(f.Cell) > 0 && !slices.Contains(f.Cell, row.Cell) {
		return false
	}
	if row.Task != "" && len(f.Task) > 0 && !slices.Contains(f.Task, row.Task) {
		return false
	}
	return true
}

// rowsOf returns the chain rows of a test inside the filter.
func (r *runner) rowsOf(test string, f listFilter) []*Row {
	var rows []*Row
	for _, row := range r.t.rows {
		if row.Test == test && inFilter(row, f) {
			rows = append(rows, row)
		}
	}
	return rows
}

// evalRows evaluates each chain row of the test of the list file on its runs of
// record, prints one line for each, and writes the key rows. It reports whether a
// row printed FAIL.
func (r *runner) evalRows(m3 string) bool {
	failed := false
	r.mu.Lock()
	list := r.list
	r.mu.Unlock()
	var results []rowResult
	for _, row := range r.rowsOf(list.Test, list.Filter) {
		var selected []string
		for _, e := range list.Runs {
			if e.Record != nil && e.Cell == row.Cell && (row.Task == "" || e.Task == row.Task) && (row.Mode == "" || e.Mode == row.Mode) {
				selected = append(selected, *e.Record)
			}
		}
		res := rowResult{ID: row.ID}
		reason := ""
		pass := false
		if len(selected) == 0 {
			reason = "no run"
			if cause := r.t.cells[row.Cell].skipOf(row.Task); cause != "" {
				res.Result, res.Reason = "SKIP", cause
			}
		} else {
			met := 0
			for _, id := range selected {
				if why := r.meets(row, filepath.Join(m3, id)); why == "" {
					met++
				} else if reason == "" {
					reason = "run " + id + ": " + why
				}
			}
			pass = row.Need == "one" && met > 0 || row.Need == "each" && met == len(selected)
		}
		switch {
		case res.Result == "SKIP":
		case pass:
			res.Result = "PASS"
		case row.Accepted != "":
			res.Result, res.Reason = "SKIP", "accepted "+row.Accepted
		default:
			res.Result, res.Reason = "FAIL", reason
			failed = true
		}
		if res.Reason == "" {
			r.printf("%s %s", res.Result, res.ID)
		} else {
			r.printf("%s %s: %s", res.Result, res.ID, res.Reason)
		}
		results = append(results, res)
	}
	r.mu.Lock()
	list.Rows = results
	if list.Rows == nil {
		list.Rows = []rowResult{}
	}
	r.mu.Unlock()
	return failed
}

// meets checks the expect of a chain row on one run folder. It returns "" when the
// run meets it, and else the first reason.
func (r *runner) meets(row *Row, dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "record.json"))
	if err != nil {
		return "no record.json"
	}
	var rec map[string]any
	if err := json.Unmarshal(data, &rec); err != nil {
		return "record.json is no JSON object"
	}
	for _, key := range slices.Sorted(maps.Keys(row.Expect.Record)) {
		want := row.Expect.Record[key]
		if !reflect.DeepEqual(rec[key], want) {
			got, _ := json.Marshal(rec[key])
			w, _ := json.Marshal(want)
			return fmt.Sprintf("record %s is %s, want %s", key, got, w)
		}
	}
	if row.Expect.Served {
		cell := r.t.cells[row.Cell]
		served, _ := rec["model_served"].(string)
		if cell.ServedExpect == nil || served == "" || served != *cell.ServedExpect {
			return fmt.Sprintf("model_served %q is not served_expect of the cell", served)
		}
	}
	for _, rep := range row.Expect.Report {
		if err := checkReport(filepath.Join(dir, "server.log"), rep.Match, rep.Count); err != nil {
			return "report: " + err.Error()
		}
	}
	if t9 := row.Expect.T9; t9 != nil {
		counts, err := auditcount.Count(filepath.Join(dir, "audit.jsonl"), "")
		if err != nil {
			return "t9: " + err.Error()
		}
		if err := checkT9(counts, t9.Tool); err != nil {
			return "t9: " + err.Error()
		}
	}
	if n := row.Expect.MinCalls; n != nil {
		if calls, _ := rec["calls"].(float64); int(calls) < *n {
			return fmt.Sprintf("calls is %d, want %d or more", int(calls), *n)
		}
	}
	return ""
}

// handleSignals installs the signal handler of the call (ruling R13): it stops each
// client group, runs the stop of each template, stops the test server and the
// scratch Chrome, writes the list file with stopped signal, and then ends the
// process by the same signal (dieBySignal). The run that it cut gets no record.
func (r *runner) handleSignals() (release func()) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig, ok := <-sigs
		if !ok {
			return
		}
		r.mu.Lock()
		r.stop = true
		s := r.s
		r.mu.Unlock()
		r.printf("FAIL run: stopped by the signal %v", sig)
		if s != nil {
			s.stopAll()
		}
		r.mu.Lock()
		if r.list != nil {
			r.list.Stopped = ptr("signal")
		}
		r.mu.Unlock()
		if err := r.writeList(); err != nil {
			r.printf("FAIL list file: %v", err)
		}
		dieBySignal(sig)
	}()
	return func() {
		signal.Stop(sigs)
		if r.stopping() {
			select {} // The handler has a signal: it ends the process.
		}
		close(sigs)
	}
}

// dieBySignal ends the process by sig, so that the parent sees a death by the signal
// and not exit 1: a shell that got the same SIGINT then stops its script, and a
// recipe that tests for a status above 128 starts no next grid (#439). It exits 1
// when the process still lives a second later: a SIGINT that was ignored at the
// start of the process (a background job of a shell with no job control) is ignored
// again after the reset.
func dieBySignal(sig os.Signal) {
	if s, ok := sig.(syscall.Signal); ok {
		signal.Reset(s)
		if syscall.Kill(os.Getpid(), s) == nil {
			time.Sleep(time.Second)
		}
	}
	os.Exit(exitFail)
}
