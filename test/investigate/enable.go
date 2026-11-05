package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
)

// noRowTool has no row in spec section 18.1.
const noRowTool = "browser_launch"

// toolCounts sums the end lines of one tool. Each line adds to exactly one of
// known, unknown, and truncated, so they add up to calls.
type toolCounts struct {
	calls, known, unknown, truncated int
	cdp                              map[string]bool
}

// add counts one end line. A null list is not "no command", on any line. A cut
// list can have lost entries, so it proves no absence, but each entry it keeps
// is whole, because audit.cutList drops the entry that does not fit.
func (c *toolCounts) add(line audit.End) {
	c.calls++
	switch {
	case line.CDP == nil:
		c.unknown++
	case line.Truncated:
		c.truncated++
	default:
		c.known++
	}
	if c.cdp == nil {
		c.cdp = map[string]bool{}
	}
	for _, command := range line.CDP {
		c.cdp[command] = true
	}
}

// enable returns the enable commands that were seen, "none" if at least one
// call has a whole list and none has such a command, and "unknown" in all
// other cases.
func (c *toolCounts) enable() string {
	var seen []string
	for _, command := range slices.Sorted(maps.Keys(c.cdp)) {
		if strings.HasSuffix(command, ".enable") {
			seen = append(seen, command)
		}
	}
	switch {
	case len(seen) > 0:
		return strings.Join(seen, ",")
	case c.known > 0:
		return "none"
	default:
		return "unknown"
	}
}

func runEnable(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return usageExit(stderr)
	}
	counts, other, err := readAudit(args[0])
	if err != nil {
		return fail(stderr, "enable", err)
	}
	for _, name := range m1Tools {
		c := counts[name]
		if c == nil {
			c = &toolCounts{}
		}
		row := "yes"
		if name == noRowTool {
			row = "no"
		}
		fmt.Fprintf(stdout, "tool=%s calls=%d known=%d unknown=%d truncated=%d cdp=%s enable=%s row=%s\n",
			name, c.calls, c.known, c.unknown, c.truncated,
			strings.Join(slices.Sorted(maps.Keys(c.cdp)), ","), c.enable(), row)
	}
	if other > 0 {
		fmt.Fprintf(stdout, "other calls=%d\n", other)
	}
	return 0
}

// readAudit returns the counts of each M1 tool in the log at path, and the
// number of end lines of other tools. The daemon logs a call to a name it does
// not have, so such a line is valid. A bad line is an error with its number, and so
// is a log with no end line. Start lines count for nothing.
func readAudit(path string) (map[string]*toolCounts, int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	counts := map[string]*toolCounts{}
	number, ends, other := 0, 0, 0
	for line := range bytes.Lines(data) {
		number++
		var entry audit.End
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, 0, fmt.Errorf("%s: line %d: %w", path, number, err)
		}
		switch entry.Event {
		case audit.EventStart:
			continue
		case audit.EventEnd:
		default:
			return nil, 0, fmt.Errorf("%s: line %d: event %q is not start or end", path, number, entry.Event)
		}
		ends++
		if !slices.Contains(m1Tools, entry.Tool) {
			other++
			continue
		}
		if counts[entry.Tool] == nil {
			counts[entry.Tool] = &toolCounts{}
		}
		counts[entry.Tool].add(entry)
	}
	if ends == 0 {
		return nil, 0, errors.New(path + ": no end line")
	}
	return counts, other, nil
}
