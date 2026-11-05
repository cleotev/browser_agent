//go:build lbatest

package scratch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// DefaultDebugTimeout is the limit of one debug step.
const DefaultDebugTimeout = 30 * time.Second

// ErrSnippetThrew means at least one snippet threw. Its output line has the text.
var ErrSnippetThrew = errors.New("scratch: a snippet threw an exception")

// DebugOptions are the arguments of Debug.
type DebugOptions struct {
	ExtID   string // Empty takes the ID from gate/ext.json.
	Profile string
	Owner   int
	Timeout time.Duration
	Files   []string
}

// snippetLine is one output line of Debug. The field order is the output format.
type snippetLine struct {
	File      string          `json:"file"`
	Value     json.RawMessage `json:"value"`
	Exception *string         `json:"exception"`
}

// Debug runs a flagged Chrome, attaches to the worker target, and evaluates each
// file with one JSON line on out. The pipe fds die with the process, so one Debug
// is one session, and it takes the whole list of files. It reads the files first,
// so a bad path starts no Chrome. It returns ErrSnippetThrew after all files ran.
func (h *Harness) Debug(o DebugOptions, out io.Writer) error {
	id := o.ExtID
	if id == "" {
		info, err := readExtInfo(h.L)
		if err != nil {
			return err
		}
		id = info.ID
	}
	sources := make([]string, len(o.Files))
	for i, file := range o.Files {
		data, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("scratch: snippet: %w", err)
		}
		sources[i] = string(data)
	}

	p, err := h.openPipe(KindDebug, o.Profile, o.Owner)
	if err != nil {
		return err
	}
	target, err := p.findWorker(o.Timeout, id)
	if err != nil {
		p.abort()
		return err
	}
	session, err := p.attach(o.Timeout, target)
	if err != nil {
		p.abort()
		return err
	}
	threw := false
	for i, file := range o.Files {
		value, exception, err := p.evaluate(o.Timeout, session, sources[i], false)
		if err != nil {
			p.abort()
			return err
		}
		line := snippetLine{File: file, Value: value}
		if exception != "" {
			line.Exception, threw = &exception, true
		}
		data, err := json.Marshal(line)
		if err != nil {
			p.abort()
			return fmt.Errorf("scratch: encode line: %w", err)
		}
		fmt.Fprintf(out, "%s\n", data)
	}
	p.finish()
	if threw {
		return ErrSnippetThrew
	}
	return nil
}
