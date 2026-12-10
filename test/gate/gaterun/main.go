//go:build lbatest

// Command gaterun runs a gate table: the table of M2.2, the rows of M3, the table of
// M4, or the table of M5. The table is a folder of JSON files, and each row of it is
// data: the calls, the steps of a person, and the checks. Only a build with the tag
// lbatest has the command.
//
// Usage:
//
//	gaterun run  --table <folder> --step g1|g2 [--bin <dir>] [--record <file name>] [--evidence <folder name>] [--only <id>[,<id>...]] [--dry-run]
//	gaterun seed --bin <dir> --port <n> [--lba <path>] [--pid <chrome pid>] [--profile <name>] [--site <url>]... [--dry-run]
//
// Exit codes: 0 ok, 1 failure, 2 bad usage. test/README.md has the form of the table,
// and test/gate/README.md has the check gate binaries.
//
// With --dry-run the command checks the table and prints each row and each step. It
// starts no Chrome, no daemon, and no server, and it runs no preflight. With --only it
// runs or prints only the rows of the step with those ids, in run order.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

const usage = `usage: gaterun run  --table <folder> --step g1|g2 [--bin <dir>] [--record <file name>] [--evidence <folder name>] [--only <id>[,<id>...]] [--dry-run]
       gaterun seed --bin <dir> --port <n> [--lba <path>] [--pid <chrome pid>] [--profile <name>] [--site <url>]... [--dry-run]`

// runOptions are the flags of the verb run. record is the file name of the record in
// LBA_GATE_OUT, and evidence is the folder name of the evidence there. only holds the
// ids of --only, or nothing for each row of the step.
type runOptions struct {
	table, step, bin, record, evidence string
	only                               idList
	dry                                bool
}

// seedOptions are the flags of the verb seed. lba is empty when no --lba is given:
// lbaPath has the default.
type seedOptions struct {
	bin, lba, profile string
	port, pid         int
	sites             []string
	dry               bool
}

// lbaPath returns the lba program that the seed starts as lba mcp.
func (o seedOptions) lbaPath() string {
	if o.lba != "" {
		return o.lba
	}
	return filepath.Join(o.bin, "lba")
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "run":
		return runVerb(args[1:], stdout, stderr)
	case "seed":
		return seedVerb(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "gaterun: unknown verb %q\n%s\n", args[0], usage)
	return 2
}

// newFlags returns a flag set that prints the usage of the command.
func newFlags(verb string, stderr io.Writer) *flag.FlagSet {
	f := flag.NewFlagSet(verb, flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { fmt.Fprintln(stderr, usage) }
	return f
}

// badUsage prints one usage fault and returns the exit code 2.
func badUsage(stderr io.Writer, text string) int {
	fmt.Fprintf(stderr, "gaterun: %s\n%s\n", text, usage)
	return 2
}

// runVerb is the verb run: the flags, the table with the validator, the check gate
// binaries, and then the dry print or the live run.
func runVerb(args []string, stdout, stderr io.Writer) int {
	var o runOptions
	f := newFlags("run", stderr)
	f.StringVar(&o.table, "table", "", "folder of the gate table")
	f.StringVar(&o.step, "step", "", "gate step: g1 or g2")
	f.StringVar(&o.bin, "bin", "", "folder of the gate tools")
	f.StringVar(&o.record, "record", "M2.2.md", "file name of the record in LBA_GATE_OUT")
	f.StringVar(&o.evidence, "evidence", "m22", "folder name of the evidence in LBA_GATE_OUT")
	f.Var(&o.only, "only", "run only these rows of the step, ids split by commas")
	f.BoolVar(&o.dry, "dry-run", false, "check the table and print the rows, start nothing")
	if err := f.Parse(args); err != nil {
		return 2
	}
	switch {
	case f.NArg() > 0:
		return badUsage(stderr, "stray argument "+f.Arg(0))
	case o.table == "":
		return badUsage(stderr, "--table is required")
	case o.step != "g1" && o.step != "g2":
		return badUsage(stderr, "--step must be g1 or g2")
	case o.bin == "" && !o.dry:
		return badUsage(stderr, "--bin is required for a live run")
	case !rowIDForm.MatchString(o.record) || !rowIDForm.MatchString(o.evidence):
		// Each is one name in LBA_GATE_OUT, and the evidence is a part of each cell of
		// the record. A row starts with the removal of <evidence>/<row id>, so . and ..
		// must not pass.
		return badUsage(stderr, "--record and --evidence must each be one name of letters, digits, '.', '_', and '-'")
	case strings.EqualFold(o.record, o.evidence), strings.EqualFold(o.record, serverLogName), strings.EqualFold(o.evidence, serverLogName):
		// The file system of macOS has no case.
		return badUsage(stderr, "--record, --evidence, and "+serverLogName+" must be three names")
	}

	t, err := loadTable(o.table)
	if err == nil {
		err = validate(t)
	}
	if err != nil {
		fmt.Fprintf(stdout, "FAIL table: %v\n", err)
		return 1
	}
	rows, err := t.pick(o.step, o.only)
	if err != nil {
		return badUsage(stderr, err.Error())
	}
	// A dry run with no --bin skips the check.
	if o.bin != "" {
		if code := binariesStep(o.bin, needsOf(rows), stdout); code != 0 {
			return code
		}
	}
	if !o.dry {
		return runLive(o, rows, stdout)
	}
	if err := printDry(t, rows, o, stdout); err != nil {
		fmt.Fprintf(stdout, "FAIL table: %v\n", err)
		return 1
	}
	return 0
}

// binariesStep runs the check gate binaries from the repository root.
func binariesStep(bin string, need binNeed, stdout io.Writer) int {
	root, err := repo.Root()
	if err != nil {
		fmt.Fprintf(stdout, "FAIL gate binaries: %v\n", err)
		return 1
	}
	if checkBinaries(bin, root, need, stdout) != nil {
		return 1
	}
	return 0
}

// idList is the flag --only: row ids split by commas. The flag can repeat.
type idList []string

func (l *idList) String() string { return strings.Join(*l, ",") }

func (l *idList) Set(v string) error {
	for _, id := range strings.Split(v, ",") {
		if id == "" {
			return errors.New("an empty id")
		}
		*l = append(*l, id)
	}
	return nil
}

// siteList is the flag --site, which can repeat.
type siteList []string

func (s *siteList) String() string { return fmt.Sprint(*s) }

func (s *siteList) Set(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%q is no http or https URL", v)
	}
	*s = append(*s, v)
	return nil
}

// seedVerb is the verb seed: the flags, the check gate binaries, and then the dry
// print or the seed.
func seedVerb(args []string, stdout, stderr io.Writer) int {
	var o seedOptions
	f := newFlags("seed", stderr)
	f.StringVar(&o.bin, "bin", "", "folder of the gate tools")
	f.IntVar(&o.port, "port", 0, "port of the test server, which the script started")
	f.StringVar(&o.lba, "lba", "", "lba program of the seed, default <bin>/lba")
	f.IntVar(&o.pid, "pid", 0, "pid of a scratch Chrome that already runs")
	f.StringVar(&o.profile, "profile", defaultProfile, "profile directory of the Chrome that the verb starts")
	f.Var((*siteList)(&o.sites), "site", "one more site to answer for, can repeat")
	f.BoolVar(&o.dry, "dry-run", false, "print the SEED lines, start nothing")
	if err := f.Parse(args); err != nil {
		return 2
	}
	switch {
	case f.NArg() > 0:
		return badUsage(stderr, "stray argument "+f.Arg(0))
	case o.bin == "":
		return badUsage(stderr, "--bin is required")
	case o.port < 1 || o.port > 65535:
		return badUsage(stderr, "--port is required, from 1 to 65535")
	case o.pid < 0:
		return badUsage(stderr, "--pid must be a pid")
	case o.profile == "":
		return badUsage(stderr, "--profile must not be empty")
	}

	if code := binariesStep(o.bin, seedNeeds(o), stdout); code != 0 {
		return code
	}
	if o.dry {
		printSeedDry(o, stdout)
		return 0
	}
	return runSeed(o, stdout)
}
