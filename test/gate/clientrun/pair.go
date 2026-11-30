//go:build lbatest

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// This file holds the pair run of T25 (#360, UC23, CC5): two real clients with the
// same model on one new scratch Chrome session at the same time, the read of the tab
// group headers, the split of the shared audit file, and the verdict of the pass
// conditions of spec T25.

const (
	pairTail      = 5 * time.Second // The reads go on this long after the last client ended.
	pairStartSlop = time.Second     // Both clients start within this time.
	staleHeader   = "stale group header"
	noBaseWindow  = "no window in the first read of the tab group headers"
	verdictFile   = "t25-verdict.json"
	downloadsFile = "downloads.txt"
	auditPairFile = "audit-pair.jsonl"
)

// pairName is the name of the pair of a cell: its id with no "<client>-" at its
// start, so hermes-qwen and claude-qwen make the pair qwen. "" for a cell whose id
// does not start with its client.
func pairName(c *Cell) string {
	name, ok := strings.CutPrefix(c.ID, c.Client+"-")
	if !ok {
		return ""
	}
	return name
}

// pairsOf returns the pairs of T25 of the cell table, each with its two cells in the
// order of the table: the cells with one pair name, two clients, and one model. The
// probe cells are not in T25. A pair name with other than two such cells is a table
// error.
func pairsOf(t *tables) (names []string, cells map[string][2]*Cell, err error) {
	groups := map[string][]*Cell{}
	for _, id := range gridOrder(t) {
		c := t.cells[id]
		if c.Client == clientProbe {
			continue
		}
		name := pairName(c)
		if name == "" {
			continue // No pair: the id does not start with its client.
		}
		if _, ok := groups[name]; !ok {
			names = append(names, name)
		}
		groups[name] = append(groups[name], c)
	}
	cells = map[string][2]*Cell{}
	for _, name := range names {
		g := groups[name]
		if len(g) != 2 || g[0].Client == g[1].Client || g[0].Model != g[1].Model {
			ids := []string{}
			for _, c := range g {
				ids = append(ids, c.ID)
			}
			return nil, nil, tableErr(t.cellsFile, "the T25 pair %s has the cells %s: a pair has two cells of two clients with one model", name, strings.Join(ids, ", "))
		}
		cells[name] = [2]*Cell{g[0], g[1]}
	}
	return names, cells, nil
}

// planPairs plans the pair runs of a grid of T25. The task file has two tasks: the
// task of the actor first, then the task of the other client. Each pair has two pair
// runs for each n, with the roles changed: the first cell is the actor, then the
// second. A pair with a skip on one of its cells prints SKIP T25 <name>: <cell> is
// not possible, and its entries get the skip.
func (r *runner) planPairs(tasks []*Task) ([]*planned, []string, error) {
	file := filepath.Join(r.t.dir, "tasks", "t25.json")
	if len(tasks) != 2 {
		return nil, nil, tableErr(file, "T25 has %d tasks, want 2: the task of the actor, then the task of the other client", len(tasks))
	}
	actorTask, otherTask := tasks[0], tasks[1]
	names, pairs, err := pairsOf(r.t)
	if err != nil {
		return nil, nil, err
	}
	runs := testRuns["T25"]
	if r.o.runs > 0 {
		runs = r.o.runs
	}
	// A --cell that is in no pair (a probe cell, or an id that does not start with its
	// client) is a table error, not a grid with no run.
	for _, id := range r.o.cell {
		if !slices.ContainsFunc(names, func(name string) bool {
			return pairs[name][0].ID == id || pairs[name][1].ID == id
		}) {
			return nil, nil, tableErr(r.t.cellsFile, "T25: --cell %s is in no pair", id)
		}
	}
	var plan []*planned
	var skips []string
	for _, name := range names {
		pair := pairs[name]
		if len(r.o.cell) > 0 {
			in0, in1 := slices.Contains(r.o.cell, pair[0].ID), slices.Contains(r.o.cell, pair[1].ID)
			if in0 != in1 {
				lone, peer := pair[0].ID, pair[1].ID
				if in1 {
					lone, peer = peer, lone
				}
				return nil, nil, tableErr(r.t.cellsFile, "T25: --cell %s has no pair cell %s in the filter", lone, peer)
			}
			if !in0 {
				continue
			}
		}
		cause, by := "", ""
		for _, c := range pair {
			for _, task := range tasks {
				if cs := c.skipOf(task.ID); cs != "" && cause == "" {
					cause, by = cs, c.ID
				}
			}
		}
		if cause != "" {
			skips = append(skips, pairSkipText(name, by))
		}
		for n := 1; n <= runs; n++ {
			for _, roles := range [][2]*Cell{{pair[0], pair[1]}, {pair[1], pair[0]}} {
				a := r.pairRun(roles[0], actorTask, n, cause)
				b := r.pairRun(roles[1], otherTask, n, cause)
				a.actor, a.peer, b.peer = true, b, a
				plan = append(plan, a, b)
			}
		}
	}
	return plan, skips, nil
}

// pairSkipText is the SKIP line of a pair with a skip. The cause is in skip of its
// entries in the list file.
func pairSkipText(name, cell string) string {
	return fmt.Sprintf("SKIP T25 %s: %s is not possible", name, cell)
}

// pairRun is one planned run of a pair run, with its entry of the list file.
func (r *runner) pairRun(cell *Cell, task *Task, n int, skip string) *planned {
	mode := cell.DefaultMode
	e := &listRun{Cell: cell.ID, Task: task.ID, Mode: mode, N: n, Voids: []string{}}
	if skip != "" {
		e.Skip = ptr(skip)
	}
	return &planned{cell: cell, task: task, mode: mode, n: n, entry: e}
}

// linkPairs links the planned runs of a resume of T25: the list file has each pair
// run as two entries in a row, the actor first. The skip of the cell table as it is
// now holds for both entries of a pair run with no record, as in planPairs: a skip of
// either cell for either task skips the pair run. order is the order of the cell
// table, so the SKIP line names the same cell as planPairs.
func linkPairs(plan []*planned, order []string) (skips []string, err error) {
	if len(plan)%2 != 0 {
		return nil, errors.New("the list file of T25 has an odd count of runs")
	}
	for i := 0; i < len(plan); i += 2 {
		a, b := plan[i], plan[i+1]
		if a.cell.ID == b.cell.ID {
			return nil, fmt.Errorf("the runs %d and %d of the list file of T25 have one cell", i+1, i+2)
		}
		a.actor, a.peer, b.peer = true, b, a
		if a.entry.Record != nil && b.entry.Record != nil {
			continue
		}
		cells := []*Cell{a.cell, b.cell}
		if slices.Index(order, b.cell.ID) < slices.Index(order, a.cell.ID) {
			cells = []*Cell{b.cell, a.cell}
		}
		cause, by := "", (*Cell)(nil)
		for _, c := range cells {
			for _, task := range []*Task{a.task, b.task} {
				if cs := c.skipOf(task.ID); cs != "" && cause == "" {
					cause, by = cs, c
				}
			}
		}
		if cause == "" {
			continue
		}
		a.entry.Skip, b.entry.Skip = ptr(cause), ptr(cause)
		if line := pairSkipText(pairName(by), by.ID); !slices.Contains(skips, line) {
			skips = append(skips, line)
		}
	}
	return skips, nil
}

// pairOpen reports whether a pair run has a run to do: one of its two entries has no
// record and no skip. A pair run runs again in full.
func pairOpen(p *planned) bool {
	isOpen := func(q *planned) bool { return q.entry == nil || q.entry.Record == nil && q.entry.Skip == nil }
	return isOpen(p) || isOpen(p.peer)
}

// pairResult is what a pair run gives: the record and the outcome of each run, the
// actor first.
type pairResult struct {
	recs    [2]*Record
	outs    [2]outcome
	harness error
	cut     bool
	stayed  bool
}

// livePairs runs the open pair runs of a grid of T25, each on a new session (ruling
// R8): scratch prepare, a new home, the pairing, and the seed. A void pair run runs
// again on a new session, at most voidTries times.
func (r *runner) livePairs(todo []*planned, m3 string) int {
	ended, harness := true, false
	for _, a := range todo {
		if !a.actor {
			continue
		}
		b := a.peer
		var res pairResult
		for try := 1; try <= voidTries; try++ {
			s, err := r.openSession(true)
			if s != nil {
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
			r.printf("PAIR %s %s", a.cell.ID, b.cell.ID)
			res = s.runPair(a, b)
			if res.cut {
				select {} // The signal handler ends the process.
			}
			if res.harness != nil {
				r.printf("FAIL %s %s: %v", a.cell.ID, b.cell.ID, res.harness)
				harness = true
			}
			if res.recs[0] != nil {
				r.mu.Lock()
				for i, p := range []*planned{a, b} {
					rec := res.recs[i]
					if rec.Result == resultVoid {
						p.entry.Voids = append(p.entry.Voids, rec.RunID)
					} else {
						p.entry.Record = ptr(rec.RunID)
					}
					for _, f := range res.outs[i].faults {
						r.list.Faults = append(r.list.Faults, fault{Run: rec.RunID, Reason: f})
					}
				}
				r.mu.Unlock()
			}
			if res.stayed {
				r.mu.Lock()
				r.list.Stopped = ptr(voidDaemonStayed)
				r.mu.Unlock()
				_ = r.writeList()
				s.end()
				return exitFail
			}
			ended = s.end() && ended
			_ = r.writeList()
			if harness || res.recs[0] == nil || res.recs[0].Result != resultVoid {
				break
			}
		}
		if harness {
			break
		}
		if a.entry.Record == nil && res.recs[0] != nil && res.recs[0].Result == resultVoid {
			for i, p := range []*planned{a, b} {
				line := fmt.Sprintf("VOID %s %s: %s", p.cell.ID, p.task.ID, *res.recs[i].VoidReason)
				if res.outs[i].voidText != "" {
					line += ": " + res.outs[i].voidText
				}
				r.printf("%s", line)
			}
		}
	}
	return r.finish(m3, ended, harness)
}

// runPair runs one pair run on a new session: the actor a and the other client b.
func (s *session) runPair(a, b *planned) pairResult {
	r := s.r
	fail := func(err error) pairResult { return pairResult{harness: err} }
	if err := s.auditClear(); err != nil {
		return fail(err)
	}
	ra, err := s.prepareRun(a)
	if err != nil {
		return fail(err)
	}
	rb, err := s.prepareRun(b)
	if err != nil {
		return fail(err)
	}
	both := []*runState{ra, rb}
	if out, _, err := s.uidrive("list"); err == nil {
		_ = os.WriteFile(filepath.Join(ra.dir, "window.ax"), []byte(out), 0o600)
	}

	// The first read is the base: a header of an earlier client means that the
	// session was not new.
	w := s.newWatcher(ra.dir, a.task.Answers, true)
	base, ok := w.readHeaders()
	stale := ""
	switch {
	case !ok:
		stale = noBaseWindow
	case slices.ContainsFunc(base, func(h string) bool {
		return strings.HasPrefix(h, "agent · ") || strings.HasPrefix(h, "disconnected · ")
	}):
		stale = staleHeader
	}
	if stale == "" {
		// Both clients start within 1 s; each waits for its own end and then for the
		// end of its lba mcp, by its client name.
		// cancel stops both clients when an answer failed, or when the lba mcp of the
		// first client to end stayed: the pair run is void, so it spends no more time.
		w.start()
		cancel := make(chan struct{})
		var cancelOnce sync.Once
		stopBoth := func() { cancelOnce.Do(func() { close(cancel) }) }
		go func() {
			select {
			case <-w.failed:
				stopBoth()
			case <-cancel:
			}
		}()
		var wg sync.WaitGroup
		for _, rs := range both {
			if ok, err := s.startClient(rs); !ok || err != nil {
				// A client of the pair that started stops by cancel; the waiter of the
				// first ends before the return of the second error.
				stopBoth()
				wg.Wait()
				w.stop()
				if err != nil {
					return pairResult{harness: err}
				}
				return pairResult{cut: true}
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.waitClient(rs, cancel)
				s.endClient(rs, rs.p.cell.ID)
				if rs.ev.stayed {
					stopBoth()
				}
			}()
		}
		wg.Wait()
		stopBoth()
		last := ra.done
		if rb.done.After(last) {
			last = rb.done
		}
		if wait := time.Until(last.Add(pairTail)); wait > 0 {
			time.Sleep(wait)
		}
		w.stop()
		if r.stopping() {
			return pairResult{cut: true}
		}
		s.chromeUsed = true
		for _, rs := range both {
			switch {
			case w.failText != "":
				rs.ev.chromeFailed, rs.voidText = true, w.failText
			case s.chromeAlive() != s.chromePid:
				rs.ev.chromeFailed = true
			case rs == ra && rb.ev.startErr == nil && ra.exited.Before(rb.started):
				// The actor ended before the other started: the run is no pair.
				rs.ev.startErr = fmt.Errorf("the client of %s ended before the client of %s started", a.cell.ID, b.cell.ID)
			case rb.started.Sub(ra.started) > pairStartSlop:
				rs.ev.startErr = fmt.Errorf("the clients started %s apart", rb.started.Sub(ra.started).Round(time.Millisecond))
			}
		}
	} else {
		for _, rs := range both {
			rs.ev.chromeFailed, rs.voidText = true, stale
			rs.fileErrs = map[int]error{}
		}
	}
	res := pairResult{}
	for _, rs := range both {
		if rs.ev.stayed {
			res.stayed = true
			r.printf("FAIL %s: lba mcp %d stays after the run", rs.id, rs.stayed[0])
		}
	}
	harnessFail := func(err error) pairResult { return pairResult{harness: err, stayed: res.stayed} }

	// download_cancelled reads the downloads before the cleanup, from downloads.txt.
	if err := writeDownloads(s.home, filepath.Join(ra.dir, downloadsFile)); err != nil {
		return harnessFail(err)
	}
	if err := s.afterRun(ra); err != nil {
		return harnessFail(err)
	}
	for _, rs := range both {
		if err := s.copyLogs(rs); err != nil {
			return harnessFail(err)
		}
	}
	// The shared audit file: audit-pair.jsonl in the actor folder, and in each run
	// folder an audit.jsonl with only the lines of its client.
	pairAudit := filepath.Join(ra.dir, auditPairFile)
	if err := moveAudit(s.root, pairAudit); err != nil {
		return harnessFail(err)
	}
	for _, rs := range both {
		rs.runAudit = filepath.Join(rs.dir, "audit.jsonl")
		if err := splitAudit(pairAudit, rs.p.cell.ID, rs.runAudit); err != nil {
			return harnessFail(err)
		}
		if rs.cmd != nil && rs.cmd.Process != nil {
			s.dropClient(rs.cmd.Process.Pid)
		}
	}
	v := pairVerdict(ra, rb)
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return harnessFail(err)
	}
	if err := os.WriteFile(filepath.Join(ra.dir, verdictFile), append(data, '\n'), 0o600); err != nil {
		return harnessFail(err)
	}
	verdictFail := ""
	if !v.Pass {
		verdictFail = "not " + strings.Join(v.failed(), ", ")
	}
	for i, rs := range both {
		why := ""
		if i == 0 {
			why = verdictFail
		}
		rec, o, err := s.judgeRun(rs, why)
		if err != nil {
			return harnessFail(err)
		}
		res.recs[i], res.outs[i] = rec, o
	}
	// A pair run is void when one of its runs is void.
	for i, rec := range res.recs {
		other := res.recs[1-i]
		if rec.Result == resultVoid && other.Result != resultVoid {
			other.Result, other.Success, other.Cause, other.VoidReason = resultVoid, false, nil, rec.VoidReason
			res.outs[1-i].causeLine, res.outs[1-i].faults = "", nil
			res.outs[1-i].voidText = "the pair run is void: " + rec.RunID + " is void"
		}
	}
	for i, rs := range both {
		if err := s.writeRecord(rs, res.recs[i], res.outs[i]); err != nil {
			return harnessFail(err)
		}
	}
	return res
}

// writeDownloads writes downloads.txt: one line for each entry of
// $chrome_home/Downloads, sorted, then the line # <n> entries before the cleanup.
func writeDownloads(home, file string) error {
	entries, err := os.ReadDir(filepath.Join(home, "Downloads"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var b strings.Builder
	for _, e := range entries { // ReadDir sorts by name.
		b.WriteString(e.Name() + "\n")
	}
	fmt.Fprintf(&b, "# %d entries before the cleanup\n", len(entries))
	return os.WriteFile(file, []byte(b.String()), 0o600)
}

// splitAudit writes to dest the lines of an audit file whose client is name.
func splitAudit(src, name, dest string) error {
	var b strings.Builder
	for _, line := range readLines(src) {
		var head struct {
			Client string `json:"client"`
		}
		if json.Unmarshal([]byte(line), &head) == nil && head.Client == name {
			b.WriteString(line + "\n")
		}
	}
	return os.WriteFile(dest, []byte(b.String()), 0o600)
}
