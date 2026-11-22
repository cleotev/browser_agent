//go:build lbatest

package scratch

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

func snippet(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func debugBed(t *testing.T, mode string) (*realBed, DebugOptions) {
	t.Helper()
	b := newRealBed(t, mode)
	t.Setenv("FAKECHROME_EXT_ID", "abc")
	return b, DebugOptions{ExtID: "abc", Owner: os.Getpid(), Timeout: 3 * time.Second}
}

// checkLines checks a line for each file whose value is its source text, which is
// what the fake Chrome gives.
func checkLines(t *testing.T, out string, files, sources []string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != len(files) {
		t.Fatalf("output = %q", out)
	}
	for i, want := range sources {
		var got struct {
			File      string  `json:"file"`
			Value     string  `json:"value"`
			Exception *string `json:"exception"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &got); err != nil {
			t.Fatal(err)
		}
		if got.File != files[i] || got.Value != want || got.Exception != nil {
			t.Errorf("line %d = %+v", i, got)
		}
	}
}

func TestDebugEvaluatesEachFile(t *testing.T) {
	b, o := debugBed(t, "ok")
	o.Files = []string{snippet(t, "a.js", "chrome.runtime.id"), snippet(t, "b.js", "1 + 1")}
	var out bytes.Buffer
	if err := b.Debug(o, &out); err != nil {
		t.Fatal(err)
	}
	checkLines(t, out.String(), o.Files, []string{"chrome.runtime.id", "1 + 1"})
	list := gatetest.ReadLog(t, b.log)
	want := []string{"Target.getTargets", "Target.attachToTarget", "Runtime.evaluate", "Runtime.evaluate",
		"Runtime.evaluate", "Browser.close"}
	if got := cdpMethods(list); !slices.Equal(got, want) {
		t.Errorf("methods = %q, want %q", got, want)
	}
	// The probe runs first, in the session of the files.
	calls := evaluates(list)
	if got, want := exprs(calls), []string{apiProbe, "chrome.runtime.id", "1 + 1"}; !slices.Equal(got, want) {
		t.Errorf("evaluates = %q, want %q", got, want)
	}
	for _, e := range calls {
		if e.Session != "session-worker-1" {
			t.Errorf("%q ran in session %q", e.Expr, e.Session)
		}
	}
	// A debug run writes the profile too, so it keeps the key of a normal start (#196).
	for _, flag := range []string{"--remote-debugging-pipe", sameKeyWant} {
		if !slices.Contains(list[0].Argv, flag) {
			t.Errorf("argv = %q, want %s", list[0].Argv, flag)
		}
	}
	if records, err := ReadRecords(b.l); err != nil || len(records) != 0 {
		t.Errorf("records = %+v, %v", records, err)
	}
}

func TestDebugExtIDFromFile(t *testing.T) {
	b, o := debugBed(t, "ok")
	o.ExtID = ""
	if err := writeExtInfo(b.l, extInfo{ID: "abc"}); err != nil {
		t.Fatal(err)
	}
	o.Files = []string{snippet(t, "a.js", "1")}
	if err := b.Debug(o, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

func TestDebugNoExtID(t *testing.T) {
	b, o := debugBed(t, "ok")
	o.ExtID = ""
	o.Files = []string{snippet(t, "a.js", "1")}
	if err := b.Debug(o, &bytes.Buffer{}); err == nil {
		t.Fatal("Debug passed")
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
	}
}

func TestDebugExceptionExitsOne(t *testing.T) {
	b, o := debugBed(t, "ok")
	o.Files = []string{snippet(t, "a.js", "FAKE_THROW"), snippet(t, "b.js", "2")}
	var out bytes.Buffer
	if err := b.Debug(o, &out); !errors.Is(err, errSnippetThrew) {
		t.Fatalf("err = %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("output = %q, want a line for each file", out.String())
	}
	var got struct {
		Exception *string `json:"exception"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatal(err)
	}
	if got.Exception == nil || *got.Exception != "Error: fake" {
		t.Errorf("line = %s", lines[0])
	}
}

// The search has its own limit, so a long snippet limit must not stretch it.
func TestDebugNoWorker(t *testing.T) {
	b, o := debugBed(t, "no-worker")
	b.timing.Ready = 100 * time.Millisecond
	o.Timeout = time.Hour
	o.Files = []string{snippet(t, "a.js", "1")}
	err := b.Debug(o, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no worker target") {
		t.Fatalf("err = %v", err)
	}
	checkChromeGone(t, b, gatetest.ReadLog(t, b.log))
}

// Chrome can take the attach before the worker has its API (#165). A failed probe
// and a probe that gives undefined both mean not yet, and no file runs before the
// probe gives object.
func TestDebugWaitsForAPI(t *testing.T) {
	b, o := debugBed(t, "late-api")
	o.Files = []string{snippet(t, "a.js", "chrome.runtime.id"), snippet(t, "b.js", "1 + 1")}
	var out bytes.Buffer
	if err := b.Debug(o, &out); err != nil {
		t.Fatal(err)
	}
	checkLines(t, out.String(), o.Files, []string{"chrome.runtime.id", "1 + 1"})
	want := []string{apiProbe, apiProbe, apiProbe, "chrome.runtime.id", "1 + 1"}
	if got := exprs(evaluates(gatetest.ReadLog(t, b.log))); !slices.Equal(got, want) {
		t.Errorf("evaluates = %q, want %q", got, want)
	}
}

// The wait has the limit of the search, so a long snippet limit must not stretch it.
// Each probe has the time that is left, but at least one poll step, so the probe at
// the limit has one step. Under load a 10 ms step ended that probe before the fake
// answered, and the last answer was the timeout (#179). So the step is the whole
// limit here.
func TestDebugNoAPI(t *testing.T) {
	b, o := debugBed(t, "no-api")
	b.timing.Ready = time.Second
	b.timing.Poll = time.Second
	o.Timeout = time.Hour
	o.Files = []string{snippet(t, "a.js", "1")}
	var out bytes.Buffer
	err := b.Debug(o, &out)
	if err == nil || !strings.HasSuffix(err.Error(), `no chrome.debugger in the worker of abc after 1s; last answer: "undefined"`) {
		t.Fatalf("err = %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("output = %q", out.String())
	}
	list := gatetest.ReadLog(t, b.log)
	got := exprs(evaluates(list))
	if len(got) == 0 || slices.ContainsFunc(got, func(e string) bool { return e != apiProbe }) {
		t.Errorf("evaluates = %q, want only probes", got)
	}
	checkChromeGone(t, b, list)
}

// A closed pipe ends the wait at once.
func TestDebugAPIWaitClosedPipe(t *testing.T) {
	b, o := debugBed(t, "api-close")
	b.timing.Ready = 10 * time.Second
	o.Files = []string{snippet(t, "a.js", "1")}
	if err := b.Debug(o, &bytes.Buffer{}); !errors.Is(err, errCDPClosed) {
		t.Fatalf("err = %v", err)
	}
	list := gatetest.ReadLog(t, b.log)
	if got := exprs(evaluates(list)); !slices.Equal(got, []string{apiProbe}) {
		t.Errorf("evaluates = %q, want one probe", got)
	}
	checkChromeGone(t, b, list)
}

func TestDebugMissingFile(t *testing.T) {
	b, o := debugBed(t, "ok")
	o.Files = []string{filepath.Join(t.TempDir(), "none.js")}
	if err := b.Debug(o, &bytes.Buffer{}); err == nil {
		t.Fatal("Debug passed")
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
	}
}
