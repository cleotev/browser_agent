//go:build lbatest

package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// printDry is the dry run: it prints the SKIP lines, and for each planned run that a
// live call would run its RUN line, its argv, its working directory, its env, the
// names of pass_env, its files, its version and stop commands, its limit, and its
// NEEDS line. Then the ANSWER line of each answer of a task, and the ROW line of each
// chain row in the filter. A grid of T25 prints a PAIR line before the two runs of
// each pair run. It starts no Chrome, no server, no client, and no model call, runs
// no preflight, and writes no file of the output folder. When a planned task has
// needs, it runs one tools/list through probe and the lba mcp, in a temporary root
// of its own that it removes after (#360, ruling R20).
func (r *runner) printDry(plan []*planned, skips []string) int {
	for _, line := range skips {
		r.printf("%s", line)
	}
	ts, err := r.planTools(open(plan))
	if err != nil {
		r.printf("FAIL tools: %v", err)
		return exitFail
	}
	if r.o.real {
		r.printf("REAL lba=%s %s tools/list from %s in a temporary root", r.lba, buildLine(r.lba), r.toolsLba)
	}
	m3 := filepath.Join(outFolder(r.o), "m3")
	now := time.Now()
	var tasks []*Task
	for _, p := range open(plan) {
		if p.actor {
			r.printf("PAIR %s %s", p.cell.ID, p.peer.cell.ID)
		}
		r.printf("RUN %s %s %s r%d", p.cell.ID, p.task.ID, p.mode, p.n)
		vals := values{run: filepath.Join(m3, runID(now, p)), lba: r.lba, bin: r.bin,
			pages: filepath.Join(r.repo, "test", "pages"), real: r.o.real}
		if r.o.real {
			vals.port = realPort // The fixed address of the real profile, so $base shows it.
		}
		l, err := r.t.buildLaunch(p, vals, true)
		if err != nil {
			r.printf("FAIL table: %v", err)
			return exitFail
		}
		r.printf("ARGV %s", jsonText(l.argv))
		r.printf("CWD %s", filepath.Join(vals.run, "work"))
		for _, k := range slices.Sorted(maps.Keys(l.env)) {
			r.printf("ENV %s=%s", k, l.env[k])
		}
		for _, name := range l.passEnv {
			state := "not set"
			if _, ok := os.LookupEnv(name); ok {
				state = "set"
			}
			r.printf("PASS_ENV %s %s", name, state) // Never the value (ruling R16).
		}
		for _, f := range l.files {
			if f.raw {
				r.printf("FILE %s %04o raw from %s", f.path, f.mode, strings.Join(f.from, ", "))
				continue
			}
			r.printf("FILE %s %04o from %s", f.path, f.mode, strings.Join(f.from, ", "))
			for _, line := range strings.Split(strings.TrimRight(string(f.data), "\n"), "\n") {
				r.printf("  %s", line)
			}
		}
		r.printf("VERSION %s", jsonText(nonNil(l.version)))
		r.printf("STOP %s", jsonText(nonNil(l.stop)))
		r.printf("LIMIT %d", l.limit)
		r.printf("NEEDS %s missing=%s", p.task.ID, orNone(strings.Join(missingNeeds(p.task.Needs, ts), ",")))
		if why := r.refusal(p); why != "" {
			r.printf("NOTE %s: a live run fails: %s", p.task.ID, why)
		}
		if !slices.Contains(tasks, p.task) {
			tasks = append(tasks, p.task)
		}
	}
	for _, task := range tasks {
		for _, a := range task.Answers {
			r.printf("ANSWER %s %s %s after_ms=%d times=%d", task.ID, a.Prompt, a.Click, a.afterMS(), a.times())
		}
	}
	if r.o.verb == "grid" {
		f := listFilter{Cell: r.o.cell, Task: r.o.task}
		for _, row := range r.rowsOf(r.o.test, f) {
			r.printf("ROW %s", row.ID)
		}
	}
	return exitOK
}

// nonNil prints an empty command as [], not null.
func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// jsonText is a value as compact JSON with no HTML escapes.
func jsonText(v any) string {
	data, err := proto.EncodeValue(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}
