// Command cc7verdict prints the verdict of each part of chain claim CC7 from the folder
// that test/acceptance/m2/cc7.sh writes. The script builds nothing, so make
// gate-run-tools builds this tool into M1_BIN.
//
//	cc7verdict <dir>
//
// <dir> is the folder cc7 of the run. It prints one line for each part, in the order of
// the claim, CC7-<part> PASS or CC7-<part> FAIL <reason>. The script adds the line CC7,
// which needs END too. The exit is 0 when each line passes and 1 when one fails. Bad
// usage prints no line and exits 2. stderr has the facts that G2 records, such as the
// cdp list of the re-attach and the time of the read after Resume.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: cc7verdict <dir>")
		return 2
	}
	lines, notes, pass := m2.CC7Lines(args[0])
	for _, line := range lines {
		fmt.Fprintln(stdout, line)
	}
	for _, note := range notes {
		fmt.Fprintln(stderr, note)
	}
	if !pass {
		return 1
	}
	return 0
}
