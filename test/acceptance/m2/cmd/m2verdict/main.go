// Command m2verdict prints the verdict of one row of the M2.1 gate scripts
// test/acceptance/m2_chrome.sh (G1) and m2_lifecycle.sh (G2), from the evidence folder of
// the script. The scripts build nothing, so make gate-run-tools builds this tool into
// M1_BIN.
//
//	m2verdict <id> <dir>   the line <id> PASS <facts> or <id> FAIL <reasons>
//	m2verdict point <dir>  the point of the click of UC21, as {"x":N,"y":N}
//
// <dir> is $LBA_GATE_OUT/g1 or $LBA_GATE_OUT/g2. A row exits 0 for PASS and 1 for FAIL.
// point exits 0 with the point and 1 with the reason on stderr. Bad usage, also an id
// with no verdict, prints no line and exits 2. G2 stamps its presses with cc4verdict
// --now, the clock of the ts of the audit lines.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "point" {
		point, err := m2.UC21Point(args[1])
		if err != nil {
			fmt.Fprintln(stderr, "m2verdict point:", err)
			return 1
		}
		fmt.Fprintln(stdout, point)
		return 0
	}
	if len(args) == 2 {
		if line, pass, known := m2.RowLine(args[0], args[1]); known {
			fmt.Fprintln(stdout, line)
			if !pass {
				return 1
			}
			return 0
		}
	}
	fmt.Fprintln(stderr, "usage: m2verdict <id> <dir>\n       m2verdict point <dir>")
	return 2
}
