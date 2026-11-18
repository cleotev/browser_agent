// Command cc2verdict prints the verdict of chain claim CC2 from the evidence folder that
// test/acceptance/m2/cc2.sh writes. The script builds nothing, so make gate-run-tools
// builds this tool into M1_BIN.
//
//	cc2verdict <dir>
//
// It prints one line, CC2 PASS or CC2 FAIL <reason>, and exits 0 for PASS and 1 for
// FAIL. Bad usage prints no line and exits 2. When the verdict found the click on Ask in
// the audit log, stderr has the line "the click on Ask took <ms> ms", which the PASS
// note of cc2.sh prints, so the note shows the time that the verdict judged.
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
		fmt.Fprintln(stderr, "usage: cc2verdict <dir>")
		return 2
	}
	line, pass, clickMS := m2.CC2Verdict(args[0])
	fmt.Fprintln(stdout, line)
	if clickMS >= 0 {
		fmt.Fprintf(stderr, "the click on Ask took %d ms\n", clickMS)
	}
	if !pass {
		return 1
	}
	return 0
}
