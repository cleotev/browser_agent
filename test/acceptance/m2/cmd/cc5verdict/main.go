// Command cc5verdict prints the verdict of chain claim CC5 from the evidence that
// test/acceptance/m2/cc5.sh saves. The script builds nothing, so make gate-run-tools
// builds this tool into M1_BIN.
//
//	cc5verdict <dir> <name of B>
//
// It prints one line, CC5 PASS or CC5 FAIL <reason>, and exits 0 for PASS and 1 for
// FAIL. Bad usage prints no line and exits 2.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: cc5verdict <dir> <name of B>")
		return 2
	}
	line, pass := m2.CC5Verdict(args[0], args[1])
	fmt.Fprintln(stdout, line)
	if !pass {
		return 1
	}
	return 0
}
