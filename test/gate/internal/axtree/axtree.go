//go:build lbatest

// Package axtree reads the window tree that uidrive list prints: the rows, the scope
// of each row, and the match of a control by its role and name. It also matches an
// AXWindow to a line of uidrive windows (WindowOf). It has no state and runs no
// program, so both gate runners use it: gaterun for the steps of a row, and clientrun
// for the answers of a person (#360). The code came from test/gate/gaterun/ui.go with
// no change of behavior, and WindowOf from test/gate/clientrun/answers.go (#579).
package axtree

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	PanelTitle  = "Local Browser Agent" // The title of extension/panel.html.
	PromptTitle = "LBA"                 // The window title of the extension window.
)

// Row is one line of a uidrive list.
type Row struct {
	Role  string
	Depth int
	Texts []string // AXTitle, AXDescription, AXValue, and AXHelp, those that the node has.
	Frame string   // "x,y,w,h", or "".
	Raw   string   // The line after its number.
}

// Box returns the frame of the row as x, y, w, h in screen points. ok is false for a row
// with no frame.
func (r Row) Box() (box [4]int, ok bool) {
	n, _ := fmt.Sscanf(r.Frame, "%d,%d,%d,%d", &box[0], &box[1], &box[2], &box[3])
	return box, n == 4
}

var (
	axLine  = regexp.MustCompile(`^\[\d+\] (role=(\S+) depth=(\d+)(.*))$`)
	axFrame = regexp.MustCompile(` frame=(-?\d+,-?\d+,-?\d+,-?\d+)$`)
	// The text fields of a line, in the order of uidrive.
	axFields = []string{` AXTitle="`, ` AXDescription="`, ` AXValue="`, ` AXHelp="`}
)

// ParseDump reads a uidrive list. A line has the form
// [n] role=<role> depth=<d> AXTitle="…" AXDescription="…" AXValue="…" AXHelp="…" frame=x,y,w,h,
// with only the fields that the node has. uidrive cuts each text at 200 characters.
func ParseDump(out string) []Row {
	var rows []Row
	for _, line := range strings.Split(out, "\n") {
		m := axLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		row := Row{Raw: m[1], Role: m[2]}
		row.Depth, _ = strconv.Atoi(m[3])
		rest := m[4]
		if f := axFrame.FindStringSubmatch(rest); f != nil {
			row.Frame = f[1]
			rest = strings.TrimSuffix(rest, f[0])
		}
		// Each field ends at the next field or at the end of the line. A quote
		// inside a text is not escaped, so the end is not the first quote.
		type span struct{ start, end int }
		var spans []span
		at := 0
		for _, field := range axFields {
			i := strings.Index(rest[at:], field)
			if i < 0 {
				continue
			}
			if len(spans) > 0 {
				spans[len(spans)-1].end = at + i
			}
			at += i + len(field)
			spans = append(spans, span{at, len(rest)})
		}
		for _, s := range spans {
			row.Texts = append(row.Texts, strings.TrimSuffix(rest[s.start:s.end], `"`))
		}
		rows = append(rows, row)
	}
	return rows
}

// isPromptWindow reports whether a row is the extension window. Chrome adds the
// profile name to its title: "LBA - Your Chrome".
func isPromptWindow(r Row) bool {
	if r.Role != "AXWindow" || len(r.Texts) == 0 {
		return false
	}
	return r.Texts[0] == PromptTitle || strings.HasPrefix(r.Texts[0], PromptTitle+" - ")
}

// Scopes returns the scope of each row: window for the extension window and all in
// it, panel for the web area of the side panel and all in it, page for any other web
// area and all in it, and chrome for the rest. The rows in a row are the rows that
// follow it with a greater depth.
func Scopes(rows []Row) []string {
	out := make([]string, len(rows))
	type holder struct {
		depth int
		scope string
	}
	var stack []holder
	for i, r := range rows {
		for len(stack) > 0 && stack[len(stack)-1].depth >= r.Depth {
			stack = stack[:len(stack)-1]
		}
		scope := "chrome"
		if len(stack) > 0 {
			scope = stack[len(stack)-1].scope
		}
		switch {
		case scope == "window":
		case isPromptWindow(r):
			scope = "window"
		case r.Role == "AXWebArea" && len(r.Texts) > 0 && r.Texts[0] == PanelTitle:
			scope = "panel"
		case r.Role == "AXWebArea" && scope == "chrome":
			scope = "page"
		}
		out[i] = scope
		stack = append(stack, holder{r.Depth, scope})
	}
	return out
}

// InScope returns the numbers of the rows of one scope.
func InScope(rows []Row, in string) []int {
	var list []int
	for i, scope := range Scopes(rows) {
		if scope == in {
			list = append(list, i)
		}
	}
	return list
}

// Named reports whether a row has the role and a text that starts with name, with no
// case, as the --role and --name select of uidrive matches.
func Named(r Row, role, name string) bool {
	if r.Role != role {
		return false
	}
	name = strings.ToLower(name)
	for _, text := range r.Texts {
		if strings.HasPrefix(strings.ToLower(text), name) {
			return true
		}
	}
	return false
}

// ErrNoControl means that the scope has no such control now. A wait goes on.
var ErrNoControl = errors.New("no such control")

// Find wants one row of the scope with the role and the name. It returns the place of
// that row among all rows of the list that match the role and the name. That number
// is the --index of a click or a press, because uidrive counts its matches in the
// order of the list.
func Find(rows []Row, in, role, name string) (index int, row Row, err error) {
	scope := Scopes(rows)
	count, found := 0, 0
	for i, r := range rows {
		if !Named(r, role, name) {
			continue
		}
		if scope[i] == in {
			found++
			index, row = count, r
		}
		count++
	}
	switch found {
	case 0:
		return 0, Row{}, fmt.Errorf("%w: no %s %q in %s", ErrNoControl, role, name, in)
	case 1:
		return index, row, nil
	}
	return 0, Row{}, fmt.Errorf("%d controls %s %q in %s", found, role, name, in)
}

// windowLine is one line of uidrive windows.
var windowLine = regexp.MustCompile(`^id=(\d+) x=(-?[\d.]+) y=(-?[\d.]+) w=(-?[\d.]+) h=(-?[\d.]+) `)

// WindowOf returns the id of the window of a uidrive windows list whose bounds are the
// frame "x,y,w,h" of an AXWindow, within 1 point, or "" with none.
func WindowOf(frame, list string) string {
	var want [4]float64
	if n, _ := fmt.Sscanf(frame, "%g,%g,%g,%g", &want[0], &want[1], &want[2], &want[3]); n != 4 {
		return ""
	}
	for _, line := range strings.Split(list, "\n") {
		m := windowLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		same := true
		for k := range want {
			v, _ := strconv.ParseFloat(m[k+2], 64)
			same = same && math.Abs(v-want[k]) <= 1
		}
		if same {
			return m[1]
		}
	}
	return ""
}
