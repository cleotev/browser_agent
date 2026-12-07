//go:build lbatest

// Command clientrun is the runner of M3 (#352, plan D2): it starts one real MCP client
// (Hermes, Claude Code, or the scripted probe of the baseline) on a scratch Chrome, with
// LBA as its only browser tool, gives it one task, stops it at the time limit, and
// writes one record that agrees with the test server log and the audit file of the run.
// gaterun is its own MCP client and cannot start a real client, so M3 has this second
// runner (spec 10.1, rule 7). Only a build with the tag lbatest has the command.
//
// Usage:
//
//	clientrun run  --cell <cell> --task <id> [--mode eager|deferred] [--out <dir>] [--bin <dir>] [--cells <file>] [--real-profile] [--dev-tools] [--dry-run]
//	clientrun grid --test <T8|T9|T23|HARD|T25|RETRY> [--cell <cell>]... [--task <id>]... [--mode eager|deferred] [--runs <n>] [--out <dir>] [--bin <dir>] [--cells <file>] [--real-profile] [--dev-tools] [--dry-run]
//	clientrun grid --resume <list file> [--out <dir>] [--bin <dir>] [--cells <file>] [--real-profile] [--dev-tools] [--dry-run]
//	clientrun clean <out folder>
//	clientrun cause <run folder> [--cells <file>]
//	clientrun measure <run folder>... [--cells <file>]
//
// test/README.md, "test/gate/clientrun", has the tables, the template keys, the lines,
// the record, the list file, and the exit codes.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/test/gate/scratch"
)

const usage = `usage: clientrun run  --cell <cell> --task <id> [--mode eager|deferred] [--out <dir>] [--bin <dir>] [--cells <file>] [--real-profile] [--dev-tools] [--dry-run]
       clientrun grid --test <T8|T9|T23|HARD|T25|RETRY> [--cell <cell>]... [--task <id>]... [--mode eager|deferred] [--runs <n>] [--out <dir>] [--bin <dir>] [--cells <file>] [--real-profile] [--dev-tools] [--dry-run]
       clientrun grid --resume <list file> [--out <dir>] [--bin <dir>] [--cells <file>] [--real-profile] [--dev-tools] [--dry-run]
       clientrun clean <out folder>
       clientrun cause <run folder> [--cells <file>]
       clientrun measure <run folder>... [--cells <file>]`

// Exit codes of run (test/README.md has the table). grid uses exitOK, exitFail, and
// exitUsage only.
const (
	exitOK      = 0 // run: a record with result pass. grid: each planned run has its record or a skip, no fault, no FAIL row.
	exitFail    = 1 // A chain fault, a failure of the harness, a daemon that stayed, an ignored SIGINT, or a table error.
	exitUsage   = 2
	exitResult  = 3 // run: a record with result fail or client_stopped.
	exitVoidRun = 4 // run: each other void record.
)

// defaultCells is the cell table, from the repository root.
const defaultCells = "test/acceptance/m3/cells.json"

// The tests of a grid, and the run count of each (plan 2.3, D22, #361).
var testRuns = map[string]int{"T8": 2, "T9": 2, "T23": 1, "HARD": 1, "T25": 1, testRetry: 3}

// testOrder is each test of testRuns, in the order of the rows of the verb measure.
var testOrder = []string{"T8", "T9", "T23", "HARD", "T25", testRetry}

// testRetry is the test of the retry measure (#361, UC16).
const testRetry = "RETRY"

// options are the flags of one call.
type options struct {
	verb     string
	cell     []string // run: one cell. grid: the --cell filter.
	task     []string // run: one task. grid: the --task filter.
	test     string
	mode     string
	runs     int
	out      string
	bin      string
	cells    string
	resume   string
	dry      bool
	real     bool   // --real-profile: the real Chrome profile and the release lba (#368).
	devTools bool   // --dev-tools: the tools/list helper lists the developer tools (#423).
	cleanAt  string // clean: the out folder.
}

// listFlag is a flag that can repeat.
type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(v string) error {
	if v == "" {
		return fmt.Errorf("an empty value")
	}
	*l = append(*l, v)
	return nil
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	o, code := parse(args, stderr)
	if code != exitOK {
		return code
	}
	switch o.verb {
	case "clean":
		return cleanVerb(o.cleanAt, stdout)
	case "cause":
		return causeVerb(args[1:], stdout, stderr)
	case "measure":
		return measureVerb(args[1:], stdout, stderr)
	}
	return start(o, stdout)
}

// badUsage prints one usage fault and returns the exit code 2.
func badUsage(stderr io.Writer, text string) (options, int) {
	fmt.Fprintf(stderr, "clientrun: %s\n%s\n", text, usage)
	return options{}, exitUsage
}

// parse reads the verb and its flags.
func parse(args []string, stderr io.Writer) (options, int) {
	o := options{verb: args[0]}
	switch o.verb {
	case "run", "grid":
	case "cause", "measure":
		return o, exitOK // causeVerb and measureVerb read their own flags.
	case "clean":
		if len(args) != 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			return badUsage(stderr, "clean takes one out folder")
		}
		o.cleanAt = args[1]
		return o, exitOK
	default:
		return badUsage(stderr, fmt.Sprintf("unknown verb %q", o.verb))
	}
	f := flag.NewFlagSet(o.verb, flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { fmt.Fprintln(stderr, usage) }
	f.Var((*listFlag)(&o.cell), "cell", "cell id; grid: can repeat")
	f.Var((*listFlag)(&o.task), "task", "task id; grid: can repeat")
	f.StringVar(&o.mode, "mode", "", "eager or deferred")
	f.StringVar(&o.out, "out", "", "output folder, outside the repository")
	f.StringVar(&o.bin, "bin", "", "folder of the gate tools, default the folder of clientrun")
	f.StringVar(&o.cells, "cells", "", "cell table, default "+defaultCells)
	f.BoolVar(&o.dry, "dry-run", false, "read the tables and print the planned runs, start nothing")
	f.BoolVar(&o.real, "real-profile", false, "run in the real Chrome profile with the release build <repo>/lba (#368)")
	f.BoolVar(&o.devTools, "dev-tools", false, "the tools/list helper starts lba mcp with --dev-tools, as the config of the person sets dev_tools (#423)")
	if o.verb == "grid" {
		f.StringVar(&o.test, "test", "", "T8, T9, T23, HARD, T25, or RETRY")
		f.IntVar(&o.runs, "runs", 0, "run count of each cell, task, and mode")
		f.StringVar(&o.resume, "resume", "", "list file of a grid to go on with")
	}
	if err := f.Parse(args[1:]); err != nil {
		return options{}, exitUsage
	}
	if f.NArg() > 0 {
		return badUsage(stderr, "stray argument "+f.Arg(0))
	}
	if os.Getenv(scratch.EnvDryRun) == "1" {
		o.dry = true
	}
	if o.mode != "" && o.mode != modeEager && o.mode != modeDeferred {
		return badUsage(stderr, "--mode must be eager or deferred")
	}
	if o.out != "" {
		abs, err := filepath.Abs(o.out)
		if err != nil {
			return badUsage(stderr, "--out: "+err.Error())
		}
		o.out = abs
	}
	switch {
	case o.devTools && !o.real:
		return badUsage(stderr, "--dev-tools needs --real-profile: the lba of a scratch run has no developer tools")
	case o.verb == "run" && (len(o.cell) != 1 || len(o.task) != 1):
		return badUsage(stderr, "run needs one --cell and one --task")
	case o.verb == "grid" && o.resume != "":
		if o.test != "" || len(o.cell) > 0 || len(o.task) > 0 || o.mode != "" || o.runs != 0 {
			return badUsage(stderr, "--resume takes the test and the filters from the list file")
		}
	case o.verb == "grid":
		if _, ok := testRuns[o.test]; !ok {
			return badUsage(stderr, "--test must be one of T8, T9, T23, HARD, T25, RETRY")
		}
		if o.runs < 0 {
			return badUsage(stderr, "--runs must be 1 or more")
		}
		if o.test == "T25" && (len(o.task) > 0 || o.mode != "") {
			return badUsage(stderr, "--task and --mode do not go with --test T25: a pair run runs both tasks of t25.json in the default mode of each cell")
		}
	}
	for _, list := range [][]string{o.cell, o.task} {
		for i, v := range list {
			if slices.Contains(list[:i], v) {
				return badUsage(stderr, "a --cell or --task value is given two times: "+v)
			}
		}
	}
	return o, exitOK
}
