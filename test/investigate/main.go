// Command investigate holds the local steps of the investigation kits. toolsize
// measures the tools/list replies of a test build of lba for the eight lists of D7
// (screenshots, dev_tools, and eval_js), and the two lists with dev_tools and eval_js
// off keep the line forms of M2.2. It projects each list with the drafts of the P1
// tools whose switch is on in it. enable reads an audit log and shows the CDP
// commands of each M1 tool. clientsize measures a tool list that a client sent to
// the model, as a capture of M3 holds it (#353). None needs Chrome, and
// test/investigate/run.sh calls the first two.
//
// Exit codes: 0 if the step ran, 1 for a failure, and 2 for bad usage. A report
// is not a failure, so a list over budget exits with 0.
package main

import (
	"fmt"
	"io"
	"os"
)

const usage = "usage: investigate toolsize --lba <path> --probe <path>\n" +
	"       investigate enable <audit.jsonl>\n" +
	"       investigate clientsize --tools <file> --prefix <name prefix>\n"

// m1Tools is every tool of M1. Only enable uses it: it shows a row for each of
// these tools, the ones that the G2 run calls. toolsize checks the list of lba
// against realTools.
var m1Tools = []string{
	"browser_status", "browser_launch", "tab_open", "tab_close", "tab_list", "navigate", "page_text",
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run returns the exit code for args.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "toolsize":
			return runToolsize(args[1:], stdout, stderr)
		case "enable":
			return runEnable(args[1:], stdout, stderr)
		case "clientsize":
			return runClientsize(args[1:], stdout, stderr)
		}
	}
	return usageExit(stderr)
}

// usageExit prints the usage and returns its exit code.
func usageExit(stderr io.Writer) int {
	fmt.Fprint(stderr, usage)
	return 2
}

// fail prints one line for a failed step and returns its exit code.
func fail(stderr io.Writer, step string, err error) int {
	fmt.Fprintf(stderr, "investigate %s: %v\n", step, err)
	return 1
}
