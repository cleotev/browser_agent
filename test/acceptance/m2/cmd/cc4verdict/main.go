// Command cc4verdict prints the verdicts of chain claim CC4, of T18, and of UC34 from the
// folder that test/acceptance/m2/cc4.sh writes. The script builds nothing, so make
// gate-run-tools builds this tool into M1_BIN.
//
//	cc4verdict seed <dir>     the lines CC4-<control>-seed
//	cc4verdict noseed <dir>   the lines CC4-<control>-noseed
//	cc4verdict t18 <dir>      the line T18, from the folders of both profiles
//	cc4verdict uc34 <dir>     the line UC34
//	cc4verdict --now          the time of this computer in ms since the epoch
//
// <dir> is the folder cc4 of the run. Each line is <id> PASS or <id> FAIL <reason>. The
// exit is 0 when each line passes and 1 when one fails. uc34 exits 3 while no try shows
// a Stop during a press, so the script can try again. Bad usage prints no line and exits
// 2. stderr has the facts that G2 records, such as the ms of each stopped answer after
// the press. The script stamps each press with --now, which is the clock of the ts of the
// audit lines of the daemon, so a press and its answers are on one clock.
package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now)) }

func run(args []string, stdout, stderr io.Writer, now func() time.Time) int {
	switch {
	case len(args) == 1 && args[0] == "--now":
		fmt.Fprintln(stdout, now().UnixMilli())
		return 0
	case len(args) == 2 && (args[0] == m2.CC4Seed || args[0] == m2.CC4NoSeed):
		lines, notes, pass := m2.CC4ProfileLines(args[1], args[0])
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
	case len(args) == 2 && args[0] == m2.CC4T18:
		line, pass := m2.CC4T18Line(args[1])
		fmt.Fprintln(stdout, line)
		if !pass {
			return 1
		}
		return 0
	case len(args) == 2 && args[0] == m2.CC4UC34:
		line, code, note := m2.CC4PressLine(args[1])
		fmt.Fprintln(stdout, line)
		if note != "" {
			fmt.Fprintln(stderr, note)
		}
		return code
	}
	fmt.Fprintln(stderr, "usage: cc4verdict seed|noseed|t18|uc34 <dir>\n       cc4verdict --now")
	return 2
}
