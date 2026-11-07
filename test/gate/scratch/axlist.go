//go:build lbatest

package scratch

import (
	"fmt"
	"strings"
)

// The parse of a uidrive list. A line has the form
// `[n] role=<role> depth=<d> AXTitle="…" AXDescription="…" AXValue="…" AXHelp="…" frame=x,y,w,h`,
// with only the fields that the element has. The self-test and the bar study read
// Chrome's bars from it.

// debuggerBarText is in the text of the debugger bar, after the extension name.
const debuggerBarText = "started debugging this browser"

// rect is a frame in screen points. A zero rect holds no point.
type rect struct{ x, y, w, h int }

func (r rect) holds(o rect) bool {
	cx, cy := o.x+o.w/2, o.y+o.h/2
	return cx >= r.x && cx < r.x+r.w && cy >= r.y && cy < r.y+r.h
}

// bar is one infobar in a uidrive list.
type bar struct {
	texts    []string
	debugger bool // The text names the debugger bar.
	cancel   bool // It has a Cancel button.
	frame    rect
}

// lineDepth reads depth=N of a uidrive line, and -1 if the line has none.
func lineDepth(line string) int {
	depth := -1
	if _, rest, ok := strings.Cut(line, " depth="); ok {
		fmt.Sscan(rest, &depth)
	}
	return depth
}

// lineFrame reads the frame= field at the end of a uidrive line.
func lineFrame(line string) (rect, bool) {
	i := strings.LastIndex(line, " frame=")
	if i < 0 {
		return rect{}, false
	}
	var r rect
	_, err := fmt.Sscanf(line[i:], " frame=%d,%d,%d,%d", &r.x, &r.y, &r.w, &r.h)
	return r, err == nil
}

// lineValue returns the quoted AXValue of a uidrive line. AXHelp and frame are the
// only fields after it.
func lineValue(line string) (string, bool) {
	_, value, ok := strings.Cut(line, "AXValue=")
	if !ok {
		return "", false
	}
	value, _, _ = strings.Cut(value, " frame=")
	value, _, _ = strings.Cut(value, " AXHelp=")
	return value, true
}

// buttonNamed reports whether a line is a button with a text field that starts with
// name, as the --role AXButton --name select of uidrive matches.
func buttonNamed(line, name string) bool {
	return strings.Contains(line, "role=AXButton ") && strings.Contains(strings.ToLower(line), `="`+name)
}

// parseBars returns the infobars of a full uidrive list, in list order. A bar is the
// AXGroup with the title Infobar and each line below it.
func parseBars(list string) []bar {
	var bars []bar
	depth := -1
	for _, line := range strings.Split(list, "\n") {
		d := lineDepth(line)
		if depth >= 0 && d <= depth {
			depth = -1
		}
		if strings.Contains(line, `AXTitle="Infobar"`) {
			frame, _ := lineFrame(line)
			bars = append(bars, bar{frame: frame})
			depth = d
			continue
		}
		if depth < 0 {
			continue
		}
		b := &bars[len(bars)-1]
		if value, ok := lineValue(line); ok && strings.Contains(line, "role=AXStaticText") {
			b.texts = append(b.texts, value)
			b.debugger = b.debugger || strings.Contains(value, debuggerBarText)
		}
		if buttonNamed(line, "cancel") {
			b.cancel = true
		}
	}
	return bars
}

// barsText returns the text of each bar, "<n> with no text" if no bar has text, or
// "none" if there is no bar. So a line names a bar that shows in place of the
// debugger bar.
func barsText(bars []bar) string {
	var texts []string
	for _, b := range bars {
		texts = append(texts, b.texts...)
	}
	switch {
	case len(texts) > 0:
		return strings.Join(texts, ", ")
	case len(bars) > 0:
		return fmt.Sprintf("%d with no text", len(bars))
	}
	return "none"
}

// barTexts is barsText for the bars of a full uidrive list.
func barTexts(list string) string { return barsText(parseBars(list)) }

// closeIndex returns the --index of the first close button whose frame lies in the
// frame of a bar. It counts the close buttons of a full list in list order, which is
// the order of the matches of the select that pressAt uses, so it needs no second
// walk of the tree.
func closeIndex(list string, in rect) (int, error) {
	index := 0
	for _, line := range strings.Split(list, "\n") {
		if !buttonNamed(line, "close") {
			continue
		}
		if frame, ok := lineFrame(line); ok && in.holds(frame) {
			return index, nil
		}
		index++
	}
	return 0, fmt.Errorf("%w: no close button in the bar at %v", errNoMatch, in)
}
