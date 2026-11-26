package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// noName stands in the report for a tool with no name.
const noName = "-"

// capture is the measured tool list of one model request: each tool, the whole
// list, and the list of its LBA tools alone.
type capture struct {
	tools    []toolEntry
	all, lba projection
}

// runClientsize returns the exit code of the step clientsize for args.
func runClientsize(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("clientsize", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	tools := flags.String("tools", "", "")
	prefix := flags.String("prefix", "", "")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *tools == "" || *prefix == "" {
		return usageExit(stderr)
	}
	data, err := os.ReadFile(*tools)
	if err != nil {
		return fail(stderr, "clientsize", err)
	}
	c, err := measureCapture(data, *prefix)
	if err != nil {
		return fail(stderr, "clientsize", fmt.Errorf("%s: %w", *tools, err))
	}
	writeCapture(stdout, c)
	return 0
}

// measureCapture measures data, a JSON array of tool objects that a client sent to
// the model. Each size is the byte length in compact form, as toolsize counts its
// drafts, because a capture is written again by the client or by jq and is not the
// bytes on the wire. An LBA tool is one whose name starts with prefix; prefix is
// never empty, so a tool with no name is never one. The LBA part is the array of the
// LBA tools in list order, and it has no bytes when it has no tool, because then the
// model gets no LBA text.
func measureCapture(data []byte, prefix string) (capture, error) {
	all, err := compactSize(data)
	if err != nil {
		return capture{}, fmt.Errorf("the tool list is not valid JSON: %w", err)
	}
	var raws []json.RawMessage
	if json.Unmarshal(data, &raws) != nil || raws == nil {
		return capture{}, errors.New("the tool list is not a JSON array")
	}
	c := capture{all: projection{label: "all", tools: len(raws), size: all}, lba: projection{label: "lba"}}
	for i, raw := range raws {
		var object map[string]json.RawMessage
		if json.Unmarshal(raw, &object) != nil || object == nil {
			return capture{}, fmt.Errorf("tool %d is not a JSON object", i+1)
		}
		size, _ := compactSize(raw) // raw is an element of an array that is valid JSON.
		name := toolName(object)
		c.tools = append(c.tools, toolEntry{name, size})
		if strings.HasPrefix(name, prefix) {
			c.lba.tools++
			c.lba.size += size
		}
	}
	if c.lba.tools > 0 {
		c.lba.size += 2 + c.lba.tools - 1 // The brackets, and a comma between two tools.
	}
	return c, nil
}

// toolName returns the name of a tool object: its "name" if that is a string that
// is not empty, else the "name" of its "function", the form of the chat completions
// API, else "". It looks the keys up in a map, because encoding/json would match a
// struct field to a key in another case.
func toolName(object map[string]json.RawMessage) string {
	if name := stringValue(object, "name"); name != "" {
		return name
	}
	var function map[string]json.RawMessage
	_ = json.Unmarshal(object["function"], &function) // A function that is no object gives "" below.
	return stringValue(function, "name")
}

// stringValue returns the value of key in object if it is a string, else "".
func stringValue(object map[string]json.RawMessage, key string) string {
	var value string
	if json.Unmarshal(object[key], &value) != nil {
		return ""
	}
	return value
}

// oddRune reports a rune that would split a report line or not show in it.
func oddRune(r rune) bool { return r == ' ' || !unicode.IsPrint(r) }

// writeCapture writes the report of c. A list over the budget is a report, not a
// failure.
func writeCapture(w io.Writer, c capture) {
	fmt.Fprintln(w, "method", tokenMethod)
	for _, t := range c.tools {
		name := t.name
		switch {
		case name == "":
			name = noName
		case name == noName || strings.ContainsFunc(name, oddRune):
			// Quoted, so that the line stays one line and does not read as no name.
			name = strconv.Quote(name)
		}
		fmt.Fprintf(w, "tool %s bytes=%d tokens=%d\n", name, t.size, tokens(t.size))
	}
	for _, p := range []projection{c.all, c.lba} {
		fmt.Fprintf(w, "measured list=%s tools=%d bytes=%d tokens=%d over_budget=%t\n",
			p.label, p.tools, p.size, p.tokens(), p.over())
	}
}
