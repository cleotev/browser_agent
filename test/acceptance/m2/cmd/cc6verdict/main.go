// Command cc6verdict prints the verdict of chain claim CC6 from the evidence folder cc6
// that test/acceptance/m2/cc6.sh saves under LBA_GATE_OUT. The script builds nothing, so
// make gate-run-tools builds this tool into M1_BIN.
//
//	cc6verdict <evidence folder>
//
// It prints one line, CC6 PASS or CC6 FAIL <reasons>, and exits 0 for PASS and 1 for
// FAIL. Bad usage prints no line and exits 2.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

const usage = "usage: cc6verdict <evidence folder>"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	line := m2.CC6VerdictDir(args[0])
	fmt.Fprintln(stdout, line)
	if line == m2.CC6Pass {
		return 0
	}
	return 1
}
