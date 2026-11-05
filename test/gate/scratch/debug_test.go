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

func TestDebugEvaluatesEachFile(t *testing.T) {
	b, o := debugBed(t, "ok")
	o.Files = []string{snippet(t, "a.js", "chrome.runtime.id"), snippet(t, "b.js", "1 + 1")}
	var out bytes.Buffer
	if err := b.Debug(o, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("output = %q", out.String())
	}
	for i, want := range []string{"chrome.runtime.id", "1 + 1"} {
		var got struct {
			File      string  `json:"file"`
			Value     string  `json:"value"`
			Exception *string `json:"exception"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &got); err != nil {
			t.Fatal(err)
		}
		if got.File != o.Files[i] || got.Value != want || got.Exception != nil {
			t.Errorf("line %d = %+v", i, got)
		}
	}
	list := gatetest.ReadLog(t, b.log)
	want := []string{"Target.getTargets", "Target.attachToTarget", "Runtime.evaluate", "Runtime.evaluate", "Browser.close"}
	if got := cdpMethods(list); !slices.Equal(got, want) {
		t.Errorf("methods = %q, want %q", got, want)
	}
	if !slices.Contains(list[0].Argv, "--remote-debugging-pipe") {
		t.Errorf("argv = %q", list[0].Argv)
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
	pids := gatetest.StartedPids(gatetest.ReadLog(t, b.log))
	if len(pids) != 1 {
		t.Fatalf("pids = %v", pids)
	}
	if _, alive := b.procs.Info(pids[0]); alive {
		t.Errorf("pid %d is alive", pids[0])
	}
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
