// Command cc3verdict prints the verdict of chain claim CC3 from the evidence folder that
// test/acceptance/m2/cc3.sh writes. The script builds nothing, so make gate-run-tools
// builds this tool into M1_BIN.
//
//	cc3verdict <dir>
//
// It prints one line, CC3 PASS or CC3 FAIL <reason>, and exits 0 for PASS and 1 for
// FAIL. Bad usage prints no line and exits 2. When the verdict read the three tabs,
// stderr has one line with their ids and the groups of browser_status, which the PASS
// note of cc3.sh prints, so the note shows the tabs that the verdict judged.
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
		fmt.Fprintln(stderr, "usage: cc3verdict <dir>")
		return 2
	}
	line, pass, facts := m2.CC3Verdict(args[0])
	fmt.Fprintln(stdout, line)
	if facts != "" {
		fmt.Fprintln(stderr, facts)
	}
	if !pass {
		return 1
	}
	return 0
}
