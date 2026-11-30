//go:build lbatest

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// This file holds the cause of a failed run (plan 5.2, rule 2; CC4; #360) and the
// verb cause, which computes it again from a run folder. run and grid use the same
// function.

// The causes of a record with result fail (plan 5.1).
const (
	causeUserStep      = "user_step"
	causeMissingAction = "missing_action"
)

// handoverSign returns the first sign of a step for the user in an audit file, with
// its line number (from 1) and what it is: a start line of hand_over, an end line
// with the code user_has_control, or a start line of wait_for with until user_done.
// The extension starts the handover of a CAPTCHA by itself (spec 17.4, Hand over and
// CAPTCHA, item 6), so a model that then waits with until user_done did the correct
// thing; the start line keeps until (internal/daemon/tools.go, log: true).
func handoverSign(file string) (line int, what string, ok bool) {
	for i, raw := range readLines(file) {
		var l struct {
			Event string `json:"event"`
			Tool  string `json:"tool"`
			Code  string `json:"code"`
			Args  struct {
				Until string `json:"until"`
			} `json:"args"`
		}
		if json.Unmarshal([]byte(raw), &l) != nil {
			continue
		}
		switch {
		case l.Event == audit.EventStart && l.Tool == "hand_over":
			return i + 1, "start hand_over", true
		case l.Event == audit.EventEnd && l.Code == string(proto.CodeUserHasControl):
			return i + 1, "end " + string(proto.CodeUserHasControl), true
		case l.Event == audit.EventStart && l.Tool == "wait_for" && l.Args.Until == "user_done":
			return i + 1, "start wait_for until user_done", true
		}
	}
	return 0, "", false
}

// causeOf gives the cause of a record and its reason, from the files of its run
// folder: audit.jsonl and tools.json. A record that did not fail has no cause, and
// the cause is "". The rule, in this order (the void tests of judge come first,
// ruling R23): user_step when the audit file has a sign of a step for the user, also
// for a run that ended at its time limit; missing_action when an entry of needs is
// not in the tool list of the run; model_error for each other failure.
func causeOf(rec *Record, task *Task, dir string) (cause, reason string, err error) {
	if rec.Result != resultFail {
		return "", "result " + rec.Result, nil
	}
	if n, what, ok := handoverSign(filepath.Join(dir, "audit.jsonl")); ok {
		return causeUserStep, fmt.Sprintf("audit.jsonl:%d %s", n, what), nil
	}
	if len(task.Needs) > 0 {
		data, err := os.ReadFile(filepath.Join(dir, toolsFile))
		if err != nil {
			return "", "", fmt.Errorf("the task has needs and the run folder has no %s: %v", toolsFile, errors.Unwrap(err))
		}
		ts, err := parseTools(data)
		if err != nil {
			return "", "", fmt.Errorf("%s: %v", toolsFile, err)
		}
		if missing := missingNeeds(task.Needs, ts); len(missing) > 0 {
			return causeMissingAction, "missing " + strings.Join(missing, ","), nil
		}
	}
	reason = "no sign of a step for the user, and no missing need"
	if rec.TimedOut {
		reason += ", timed out"
	}
	return causeModelError, reason, nil
}

// causeVerb is clientrun cause <run folder> [--cells <file>]: it reads record.json,
// audit.jsonl, tools.json, and the task of the record, prints one line CAUSE <run_id>
// <cause or none> <reason>, and changes no file.
func causeVerb(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("cause", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { fmt.Fprintln(stderr, usage) }
	cells := f.String("cells", "", "cell table, default "+defaultCells)
	if err := f.Parse(args); err != nil {
		return exitUsage
	}
	// The flags can come before or after the run folder, as the usage line has them:
	// the flag package stops at the first argument that is no flag.
	rest := f.Args()
	if len(rest) == 0 || rest[0] == "" {
		fmt.Fprintf(stderr, "clientrun: cause takes one run folder\n%s\n", usage)
		return exitUsage
	}
	dir := rest[0]
	if err := f.Parse(rest[1:]); err != nil {
		return exitUsage
	}
	if f.NArg() != 0 {
		fmt.Fprintf(stderr, "clientrun: cause takes one run folder\n%s\n", usage)
		return exitUsage
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stdout, "FAIL cause: "+format+"\n", a...)
		return exitFail
	}
	data, err := os.ReadFile(filepath.Join(dir, "record.json"))
	if err != nil {
		return fail("%v", err)
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return fail("%s: %v", filepath.Join(dir, "record.json"), err)
	}
	file := *cells
	if file == "" {
		root, err := repo.Root()
		if err != nil {
			return fail("%v", err)
		}
		file = filepath.Join(root, defaultCells)
	}
	t, err := loadTables(file)
	if err != nil {
		return fail("%v", err)
	}
	task := t.tasks[rec.Task]
	if task == nil {
		return fail("the task %q of the record is in no task file of %s", rec.Task, filepath.Dir(file))
	}
	cause, reason, err := causeOf(&rec, task, dir)
	if err != nil {
		return fail("%s: %v", rec.RunID, err)
	}
	fmt.Fprintf(stdout, "CAUSE %s %s %s\n", rec.RunID, orNone(cause), reason)
	return exitOK
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
