//go:build lbatest

// Command auditcount counts one audit file of LBA (#351): the calls, the loops, the bad
// arguments, the repeated_failure count, the count for each tool, and the T9 block. It
// prints the counts of package auditcount as one JSON object on one line.
// test/README.md, "test/gate/auditcount", has each key and each rule. Only a build with
// the tag lbatest has the command.
//
// Usage:
//
//	auditcount [--client <name>] <audit file>
//
// --client keeps only the lines of that client.
//
// Exit codes: 0 the counts are printed, also for a file with no line; 1 the file does
// not open, a line is no JSON, or an event is not start or end, and stderr has one line
// that names the line number; 2 bad usage.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/gate/auditcount"
)

const usage = "usage: auditcount [--client <name>] <audit file>"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("auditcount", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { fmt.Fprintln(stderr, usage) }
	client := f.String("client", "", "keep only the lines of this client")
	if err := f.Parse(args); err != nil {
		return 2
	}
	if f.NArg() != 1 {
		fmt.Fprintf(stderr, "auditcount: want one audit file, got %d arguments\n%s\n", f.NArg(), usage)
		return 2
	}
	counts, err := auditcount.Count(f.Arg(0), *client)
	if err != nil {
		fmt.Fprintf(stderr, "auditcount: %v\n", err)
		return 1
	}
	out, _ := proto.EncodeValue(counts) // Counts hold only ints, strings, and bools, so they always encode.
	fmt.Fprintf(stdout, "%s\n", out)
	return 0
}
