// Command investigate holds the two local steps of the M1 investigation kit.
// toolsize measures the tools/list reply of a test build of lba and projects the
// full P0 list. enable reads an audit log and shows the CDP commands of each M1
// tool. Neither needs Chrome, and test/investigate/run.sh calls both.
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
	"       investigate enable <audit.jsonl>\n"

// m1Tools is every tool of M1, and it is the one list that both steps use. The
// table in internal/daemon is not exported. toolsize fails if lba returns any
// other list, and TestToolsizeSevenTools runs that check on a real lba.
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
