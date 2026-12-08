// Package audit writes the audit log of spec 17.1: a start line and an end line
// for each tools/call. Each daemon appends to one file that all daemons share.
//
// Each line goes out in one write on an O_APPEND file, so a line does not mix
// with one from another goroutine or process. O_APPEND places each write at the
// end of the file. That a whole line stays in one piece across processes is from
// general knowledge, and TestTwoProcessesNoMixedLine covers it on this OS.
//
// This package writes each value as it gets it, and the daemon masks first (spec
// section 6, item 8).
//
// The file has a cap. When a daemon starts, it renames a file over MaxBytes to one
// old file (Rotate in cap.go; spec 17.6, Audit cap). A daemon that had the file open
// before the rename writes to the old file until it ends.
package audit

import (
	"encoding/json"
	"os"
	"time"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/proto"
)

const (
	EventStart, EventEnd = "start", "end"

	CodeOK            = "ok"             // The call succeeded.
	CodeProtocolError = "protocol_error" // Log only, not in the schema list.

	limit = 4096 // A line with its newline stays under this.
)

// Head holds the keys of both lines.
type Head struct {
	Event      string  `json:"event"`
	TS         float64 `json:"ts"` // Epoch seconds, see Stamp.
	ID         string  `json:"id"`
	Client     string  `json:"client"`
	ClientPath string  `json:"client_path"`
	Tool       string  `json:"tool"`
	URL        string  `json:"url"`
	Truncated  bool    `json:"truncated,omitzero"`
}

// Start is the line written before a call runs.
type Start struct {
	Head
	Args json.RawMessage `json:"args"`
}

// End is the line written after a call ends.
type End struct {
	Head
	MS     int64    `json:"ms"`
	Code   string   `json:"code"`
	Method string   `json:"method"`
	Masked bool     `json:"masked"`
	CDP    []string `json:"cdp"` // nil gives null, empty gives [].

	// The five prompt keys (spec 17.4, Audit). A call that met no prompt and got no
	// grant has none of them, and each is left out when it has no value.
	Rules  []string `json:"rules,omitempty"`
	Source string   `json:"source,omitempty"`
	Answer string   `json:"answer,omitempty"` // once, session, always, decline, or kept.
	Joined bool     `json:"joined,omitempty"`
	Site   string   `json:"site,omitempty"`

	// The eight policy keys (spec 17.4, Policy files, item 8, and spec 17.6, S15).
	// Only the line of a browser_status call has them. The pointer is nil on the line
	// of another tool, which then has none of the eight. A set pointer writes each
	// count, also when it is 0. cut leaves them: each value is short and of a fixed
	// set.
	*policy.Summary
}

// Line is a Start or an End.
type Line interface {
	settle() Line
	cut(n int) Line
}

// Log is an open audit file. It is safe for concurrent use, because os.File
// serializes writes. A nil Log writes nothing, so a daemon with no log runs on.
type Log struct{ f *os.File }

// Open opens path for appending, and creates it with mode 0600. O_CREATE leaves
// the mode of a file that exists, so the Chmod narrows a wider one.
func Open(path string) (*Log, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return nil, err
	}
	return &Log{f: f}, nil
}

// Write adds line to the file in one write. It returns the error of encode or
// of the write.
func (l *Log) Write(line Line) error {
	if l == nil {
		return nil
	}
	out, err := encode(line)
	if err != nil {
		return err
	}
	_, err = l.f.Write(append(out, '\n'))
	return err
}

// Close closes the file. Only tests call it. A daemon leaves the file open at
// exit, because a late handler can still write its end line.
func (l *Log) Close() error { return l.f.Close() }

// Stamp returns t as epoch seconds with millisecond precision.
func Stamp(t time.Time) float64 { return float64(t.UnixMilli()) / 1000 }

// encode returns the JSON of line with no newline, under limit with one. Each
// pass cuts from the whole line, with half the room of the pass before. A failed
// encode gets the cut too: json.Valid passes args at the depth limit, and the
// object of the line takes them past it. Such args are too long to stay, so a cut
// turns them into a string. At n=0 every string is empty and the list has no
// entries, so the last pass always fits.
func encode(line Line) ([]byte, error) {
	line = line.settle()
	out, err := proto.EncodeValue(line)
	for n := limit; (err != nil || len(out)+1 >= limit) && n > 0; n /= 2 {
		out, err = proto.EncodeValue(line.cut(n / 2))
	}
	return out, err
}

// settle makes args safe to embed. Empty and non-nil args do not encode. Bytes
// that are not JSON become a JSON string, and json.Valid does not check UTF-8. A
// caller can pass such bytes, and the daemon masks such args first.
func (s Start) settle() Line {
	switch {
	case len(s.Args) == 0:
		s.Args = nil
	case !json.Valid(s.Args) || !utf8.Valid(s.Args):
		s.Args = quoted(string(s.Args))
	}
	return s
}

// cut returns s with each text at most n bytes long. Args over n become a string
// that holds a prefix of the JSON text.
func (s Start) cut(n int) Line {
	s.Head = s.Head.cut(n)
	if len(s.Args) > n {
		s.Args = quoted(CutText(string(s.Args[:n+1]), n)) // CutText reads the byte at n.
	}
	return s
}

// settle returns e as it is. It has no raw value.
func (e End) settle() Line { return e }

// cut returns e with each text and the list at most n bytes long.
func (e End) cut(n int) Line {
	e.Head = e.Head.cut(n)
	e.Code = CutText(e.Code, n)
	e.Method = CutText(e.Method, n)
	e.CDP = cutList(e.CDP, n)
	e.Rules = cutList(e.Rules, n)
	e.Source = CutText(e.Source, n)
	e.Answer = CutText(e.Answer, n)
	e.Site = CutText(e.Site, n)
	return e
}

// cut returns h marked as cut, with each text at most n bytes long. Event and ID
// are cut too, because the limit holds for any line. The values that a daemon gives
// them are short, and so is a code, and each stays whole at any n that a line
// reaches.
func (h Head) cut(n int) Head {
	h.Truncated = true
	h.Event = CutText(h.Event, n)
	h.ID = CutText(h.ID, n)
	h.Client = CutText(h.Client, n)
	h.ClientPath = CutText(h.ClientPath, n)
	h.Tool = CutText(h.Tool, n)
	h.URL = CutText(h.URL, n)
	return h
}

// cutList returns the entries of list that fit in n bytes, each at most n bytes
// long. An entry costs one byte more than its text, so a list of empty entries
// ends too. It keeps nil as nil and empty as empty, because null and [] differ on
// an end line.
func cutList(list []string, n int) []string {
	out := list[:0:0]
	for _, s := range list {
		s = CutText(s, n)
		n -= len(s) + 1
		if n < 0 {
			break
		}
		out = append(out, s)
	}
	return out
}

// CutText cuts s to at most n bytes, at a rune start if one is within 3 bytes of
// the cut. Bytes that are not UTF-8 get a plain cut. n can be 0, so the walk back
// stops at the start of s.
func CutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for i := n; i >= 0 && i > n-utf8.UTFMax; i-- {
		if utf8.RuneStart(s[i]) {
			return s[:i]
		}
	}
	return s[:n]
}

// quoted returns s as a JSON string. A string always encodes.
func quoted(s string) json.RawMessage {
	out, _ := proto.EncodeValue(s)
	return out
}
