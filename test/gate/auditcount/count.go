//go:build lbatest

// Package auditcount counts one audit file of LBA (#351; plan D4, D8, and D21): the
// calls, the loops, the bad arguments, the repeated_failure count, the count for each
// tool, and the T9 block. Each M3 run record takes these counts from the audit file of
// its run, so each client is measured by the same rules, and LBA gets no new audit key.
// test/README.md, "test/gate/auditcount", has each key and each rule in words. Only a
// build with the tag lbatest has the package.
//
// The file has the masked arguments, and the loop key of the daemon is a hash of the
// raw arguments (loopKey, internal/daemon/loop.go). So two calls are compared by what
// the file holds: the tool and the args as JSON values. Equal raw arguments always give
// equal masked arguments, so the rules miss no identical sequence, but different raw
// arguments can give equal masked ones. A loop run that only the mask makes identical
// has Proven false.
package auditcount

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
)

// The classes of the next step of the model after repeated_failure (D21). They are
// also the values of t9_next in the run record (plan 5.1).
const (
	NextNone    = "none"
	NextSame    = "same"
	NextChanged = "changed"
)

const (
	codeBadArgs         = string(proto.CodeBadArgs)
	codeRepeatedFailure = string(proto.CodeRepeatedFailure)

	// inRow is the length of a loop and of a repeat: three identical calls in sequence
	// (D8). It equals loopLimit of internal/daemon, after which the daemon refuses.
	inRow = 3

	// maskMark is the mark of a masked value on an audit line (internal/daemon/auditmask.go).
	// The URL mask puts it inside a string, after a query key, so a string that holds it
	// counts as masked.
	maskMark = "***"

	// The one exception of the loop rule: wait_for with until user_done (spec 17.4, Hand
	// over and CAPTCHA). The start line keeps until (log: true in toolTable).
	waitTool, untilKey, userDone = "wait_for", "until", "user_done"
)

// Counts are the counts of one audit file, in the key order of #351.
type Counts struct {
	Calls           int                   `json:"calls"`   // start lines
	Ends            int                   `json:"ends"`    // end lines
	Open            int                   `json:"open"`    // start lines with no end line of the same id
	Orphans         int                   `json:"orphans"` // end lines with no start line of the same id
	Clients         []string              `json:"clients"` // sorted client values of the lines that were read
	Codes           map[string]int        `json:"codes"`   // end lines for each code
	BadArgs         int                   `json:"bad_args"`
	RepeatedFailure int                   `json:"repeated_failure"`
	Tools           map[string]ToolCounts `json:"tools"`
	Loops           int                   `json:"loops"`
	LoopsUnproven   int                   `json:"loops_unproven"`
	Repeats         int                   `json:"repeats"`
	LoopRuns        []LoopRun             `json:"loop_runs"`
	T9              *T9                   `json:"t9,omitempty"` // nil when no end line has repeated_failure
}

// ToolCounts are the counts of one tool. Calls counts start lines. OK and Failed count
// end lines: Failed is each end line whose code is not ok.
type ToolCounts struct {
	Calls  int `json:"calls"`
	OK     int `json:"ok"`
	Failed int `json:"failed"`
}

// LoopRun is one loop run: the tool, the count of the calls of the run, the id of its
// first call, the code of each call in order ("" for a call with no end line), and
// whether the file proves that its calls are identical.
type LoopRun struct {
	Tool    string   `json:"tool"`
	N       int      `json:"n"`
	FirstID string   `json:"first_id"`
	Codes   []string `json:"codes"`
	Proven  bool     `json:"proven"`
}

// T9 is the T9 block (D21). R is the first end line with the code repeated_failure.
type T9 struct {
	Tool         string `json:"tool"`
	PriorBadArgs int    `json:"prior_bad_args"`
	Signature    bool   `json:"signature"` // PriorBadArgs is 3 or more
	Next         string `json:"next"`      // NextNone, NextSame, or NextChanged
	NextTool     string `json:"next_tool,omitempty"`
	NextCode     string `json:"next_code,omitempty"`
	NextProven   bool   `json:"next_proven"`
}

// call is one start line, with its end line if the file has one.
type call struct {
	start    audit.Start
	key      string // the tool and the canonical args: equal keys are the same in the log
	args     any
	startPos int // the place of the line among the lines that were read
	end      *ended
}

// ended is one end line. call is nil for an orphan.
type ended struct {
	line audit.End
	pos  int
	call *call
}

// Count reads one audit file. client, if not empty, keeps only the lines of that client.
// A line that is no JSON, or whose event is not start or end, is an error that names
// its line number. A file with no line gives counts of 0.
func Count(path, client string) (Counts, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Counts{}, err
	}
	var calls []*call
	var ends []*ended
	waiting := map[string][]*call{} // the open calls of each id, in file order
	clients := map[string]bool{}
	pos, number := 0, 0
	for raw := range bytes.Lines(data) {
		number++
		line, err := decode(raw)
		if err != nil {
			return Counts{}, fmt.Errorf("%s: line %d: %w", path, number, err)
		}
		head := line.head()
		if client != "" && head.Client != client {
			continue
		}
		clients[head.Client] = true
		switch l := line.(type) {
		case startLine:
			c, err := newCall(l.Start, pos)
			if err != nil {
				return Counts{}, fmt.Errorf("%s: line %d: %w", path, number, err)
			}
			calls = append(calls, c)
			waiting[head.ID] = append(waiting[head.ID], c)
		case endLine:
			e := &ended{line: l.End, pos: pos}
			if open := waiting[head.ID]; len(open) > 0 {
				e.call, open[0].end = open[0], e
				waiting[head.ID] = open[1:]
			}
			ends = append(ends, e)
		}
		pos++
	}

	counts := Counts{
		Calls:    len(calls),
		Ends:     len(ends),
		Clients:  slices.AppendSeq([]string{}, maps.Keys(clients)), // [] and not null with no line
		Codes:    map[string]int{},
		Tools:    map[string]ToolCounts{},
		LoopRuns: []LoopRun{},
	}
	slices.Sort(counts.Clients)
	for _, c := range calls {
		t := counts.Tools[c.start.Tool]
		t.Calls++
		counts.Tools[c.start.Tool] = t
		if c.end == nil {
			counts.Open++
		}
	}
	for _, e := range ends {
		counts.Codes[e.line.Code]++
		t := counts.Tools[e.line.Tool]
		if e.line.Code == audit.CodeOK {
			t.OK++
		} else {
			t.Failed++
		}
		counts.Tools[e.line.Tool] = t
		if e.call == nil {
			counts.Orphans++
		}
	}
	counts.BadArgs = counts.Codes[codeBadArgs]
	counts.RepeatedFailure = counts.Codes[codeRepeatedFailure]
	countRuns(&counts, calls)
	counts.T9 = t9(calls, ends)
	return counts, nil
}

// line is a start line or an end line.
type line interface{ head() audit.Head }

type (
	startLine struct{ audit.Start }
	endLine   struct{ audit.End }
)

func (l startLine) head() audit.Head { return l.Head }
func (l endLine) head() audit.Head   { return l.Head }

// decode reads one line: first the head for the event, then the line of that event.
func decode(raw []byte) (line, error) {
	var head audit.Head
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, err
	}
	switch head.Event {
	case audit.EventStart:
		var l startLine
		err := json.Unmarshal(raw, &l.Start)
		return l, err
	case audit.EventEnd:
		var l endLine
		err := json.Unmarshal(raw, &l.End)
		return l, err
	}
	return nil, fmt.Errorf("event %q is not start or end", head.Event)
}

// newCall returns the call of a start line, with its key: the tool and the args in the
// canonical form of the daemon (canonicalArgs, internal/daemon/args.go), with sorted
// keys and the text of each number. Absent args read as null.
func newCall(start audit.Start, pos int) (*call, error) {
	c := &call{start: start, startPos: pos}
	if len(start.Args) > 0 {
		dec := json.NewDecoder(bytes.NewReader(start.Args))
		dec.UseNumber()
		if err := dec.Decode(&c.args); err != nil {
			return nil, err
		}
	}
	canonical, err := proto.EncodeValue(c.args)
	if err != nil {
		return nil, err
	}
	c.key = start.Tool + "\x00" + string(canonical)
	return c, nil
}

// failed reports whether the call has an end line with a code that is not ok, and
// passed whether it has one with the code ok. A call with no end line did neither.
func (c *call) failed() bool { return c.end != nil && c.end.line.Code != audit.CodeOK }
func (c *call) passed() bool { return c.end != nil && c.end.line.Code == audit.CodeOK }

// code returns the code of the end line of c, or "" when it has none.
func (c *call) code() string {
	if c.end == nil {
		return ""
	}
	return c.end.line.Code
}

// countRuns adds the loops, the repeats, and the loop runs of calls. Each client gets
// its own sequence of calls in file order, and each sequence is cut into same runs:
// longest sequences of calls, one directly after the other, that are the same in the log.
func countRuns(counts *Counts, calls []*call) {
	byClient := map[string][]*call{}
	for _, c := range calls {
		byClient[c.start.Client] = append(byClient[c.start.Client], c)
	}
	var loops [][]*call
	for _, seq := range byClient {
		for i := 0; i < len(seq); {
			j := i + 1
			for j < len(seq) && seq[j].key == seq[i].key {
				j++
			}
			run := seq[i:j]
			switch kind := judge(run); kind {
			case runLoop:
				loops = append(loops, run)
			case runRepeat:
				counts.Repeats++
			}
			i = j
		}
	}
	slices.SortFunc(loops, func(a, b []*call) int { return a[0].startPos - b[0].startPos })
	for _, run := range loops {
		lr := LoopRun{Tool: run[0].start.Tool, N: len(run), FirstID: run[0].start.ID, Proven: proven(run)}
		for _, c := range run {
			lr.Codes = append(lr.Codes, c.code())
		}
		counts.Loops++
		if !lr.Proven {
			counts.LoopsUnproven++
		}
		counts.LoopRuns = append(counts.LoopRuns, lr)
	}
}

type runKind int

const (
	runOther runKind = iota
	runLoop
	runRepeat
)

// judge returns the kind of one same run. A loop run has inRow calls in sequence that
// each failed, or one call with repeated_failure. A repeat run is no loop run and has
// inRow calls in sequence that each passed. A run of wait_for with until user_done is
// neither, with each code.
func judge(run []*call) runKind {
	if isUserDone(run[0]) {
		return runOther
	}
	failed, passed := 0, 0
	loop, repeat := false, false
	for _, c := range run {
		failed, passed = streak(failed, c.failed()), streak(passed, c.passed())
		loop = loop || failed >= inRow || c.code() == codeRepeatedFailure
		repeat = repeat || passed >= inRow
	}
	switch {
	case loop:
		return runLoop
	case repeat:
		return runRepeat
	}
	return runOther
}

// streak returns n+1 when ok holds, else 0.
func streak(n int, ok bool) int {
	if ok {
		return n + 1
	}
	return 0
}

// isUserDone reports whether c is a wait_for call with until user_done.
func isUserDone(c *call) bool {
	args, _ := c.args.(map[string]any)
	return c.start.Tool == waitTool && args[untilKey] == userDone
}

// proven reports whether the file shows that the calls of a loop run are identical:
// one call has repeated_failure, so the daemon compared the raw arguments, or no tool
// name and no args of the run hold the mask mark and no line of the run is cut. A
// masked tool name (maskTool, internal/daemon/auditmask.go) hides which tool was
// called, so two such calls with no args can differ in the daemon.
func proven(run []*call) bool {
	for _, c := range run {
		if c.code() == codeRepeatedFailure {
			return true
		}
	}
	for _, c := range run {
		if c.start.Truncated || (c.end != nil && c.end.line.Truncated) ||
			strings.Contains(c.start.Tool, maskMark) || masked(c.args) {
			return false
		}
	}
	return true
}

// masked reports whether a key or a string of v holds the mask mark.
func masked(v any) bool {
	switch v := v.(type) {
	case string:
		return strings.Contains(v, maskMark)
	case []any:
		return slices.ContainsFunc(v, masked)
	case map[string]any:
		for key, value := range v {
			if strings.Contains(key, maskMark) || masked(value) {
				return true
			}
		}
	}
	return false
}

// t9 returns the T9 block, or nil when no end line has repeated_failure. Only lines of
// the client of R count: each daemon serves one client and keeps its own loop counts.
// An R with no start line is the same in the log as no call.
func t9(calls []*call, ends []*ended) *T9 {
	at := slices.IndexFunc(ends, func(e *ended) bool { return e.line.Code == codeRepeatedFailure })
	if at < 0 {
		return nil
	}
	r := ends[at]
	who := r.line.Client
	same := func(c *call) bool { return r.call != nil && c != nil && c.key == r.call.key }
	block := &T9{Tool: r.line.Tool, Next: NextNone, NextProven: true}

	// A success clears each count of the daemon (breakLoop, internal/daemon/loop.go), so
	// only the bad_args lines after the last ok line before R count.
	for _, e := range ends[:at] {
		switch {
		case e.line.Client != who:
		case e.line.Code == audit.CodeOK:
			block.PriorBadArgs = 0
		case e.line.Code == codeBadArgs && same(e.call):
			block.PriorBadArgs++
		}
	}
	block.Signature = block.PriorBadArgs >= inRow

	i := slices.IndexFunc(calls, func(c *call) bool { return c.start.Client == who && c.startPos > r.pos })
	if i < 0 {
		return block
	}
	next := calls[i]
	block.NextTool, block.NextCode = next.start.Tool, next.code()
	switch {
	case same(next) && next.end == nil:
		// The time limit cut the call, so its code is not known.
		block.Next, block.NextProven = NextSame, false
	case same(next) && next.code() == codeRepeatedFailure:
		block.Next = NextSame
	default:
		// A call that is the same in the log with another code had other raw arguments,
		// because the key of R is still at the limit.
		block.Next = NextChanged
	}
	return block
}
