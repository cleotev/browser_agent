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

// DefaultDebugTimeout is the limit of the evaluate of one debug file.
const DefaultDebugTimeout = 30 * time.Second

// errSnippetThrew means at least one snippet threw. Its output line has the text.
var errSnippetThrew = errors.New("scratch: a snippet threw an exception")

// DebugOptions are the arguments of Debug.
type DebugOptions struct {
	ExtID   string // Empty takes the ID from gate/ext.json.
	Profile string
	Owner   int
	Timeout time.Duration // The evaluate of each file. The harness timing has the rest.
	Files   []string
}

// snippetLine is one output line of Debug. The field order is the output format.
type snippetLine struct {
	File      string          `json:"file"`
	Value     json.RawMessage `json:"value"`
	Exception *string         `json:"exception"`
}

// Debug runs a flagged Chrome, attaches to the worker target, waits until the worker
// has chrome.debugger, and evaluates each file with one JSON line on out. The pipe
// fds die with the process, so one Debug is one session, and it takes the whole list
// of files. It reads the files first, so a bad path starts no Chrome. It returns
// errSnippetThrew after all files ran.
func (h *Harness) Debug(o DebugOptions, out io.Writer) error {
	id := o.ExtID
	if id == "" {
		info, err := readExtInfo(h.l)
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

	p, err := h.openPipe(kindDebug, o.Profile, o.Owner)
	if err != nil {
		return err
	}
	threw, err := p.runSnippets(o, id, sources, out)
	if err != nil {
		p.abort()
		return err
	}
	p.finish()
	if threw {
		return errSnippetThrew
	}
	return nil
}

// runSnippets is the part of Debug with a Chrome running. It reports whether a
// snippet threw.
func (p *pipeRun) runSnippets(o DebugOptions, id string, sources []string, out io.Writer) (threw bool, err error) {
	target, err := p.findWorker(p.h.timing.Ready, id)
	if err != nil {
		return false, err
	}
	session, err := p.attach(p.h.timing.Reply, target)
	if err != nil {
		return false, err
	}
	// Chrome can take the attach before it adds the extension API to the worker (#165).
	if err := p.waitValue(session, "no chrome.debugger in the worker of "+id, apiProbe, "object"); err != nil {
		return false, err
	}
	for i, file := range o.Files {
		value, exception, err := p.evaluate(o.Timeout, session, sources[i])
		if err != nil {
			return threw, err
		}
		line := snippetLine{File: file, Value: value}
		if exception != "" {
			line.Exception, threw = &exception, true
		}
		data, err := json.Marshal(line)
		if err != nil {
			return threw, fmt.Errorf("scratch: encode line: %w", err)
		}
		fmt.Fprintf(out, "%s\n", data)
	}
	return threw, nil
}
