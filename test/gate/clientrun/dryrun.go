//go:build lbatest

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// printDry is the dry run: it prints the SKIP lines, and for each planned run that a
// live call would run its RUN line, its argv, its working directory, its env, the
// names of pass_env, its files, its version and stop commands, and its limit. Then
// the ANSWER line of each answer of a task, and the ROW line of each chain row in
// the filter. It starts no Chrome, no server, no client, and no model call, runs no
// preflight, and writes no file.
func (r *runner) printDry(plan []*planned, skips []string) int {
	for _, line := range skips {
		r.printf("%s", line)
	}
	m3 := filepath.Join(outFolder(r.o), "m3")
	now := time.Now()
	var tasks []*Task
	for _, p := range open(plan) {
		r.printf("RUN %s %s %s r%d", p.cell.ID, p.task.ID, p.mode, p.n)
		vals := values{run: filepath.Join(m3, runID(now, p)), lba: r.lba, bin: r.bin,
			pages: filepath.Join(r.repo, "test", "pages")}
		l, err := r.t.buildLaunch(p, vals, true)
		if err != nil {
			r.printf("FAIL table: %v", err)
			return exitFail
		}
		r.printf("ARGV %s", jsonText(l.argv))
		r.printf("CWD %s", filepath.Join(vals.run, "work"))
		for _, k := range slices.Sorted(mapKeys(l.env)) {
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
		if refusal(p) != "" {
			r.printf("NOTE %s: a live run fails: %s", p.task.ID, refusal(p))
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
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSuffix(b.String(), "\n")
}
