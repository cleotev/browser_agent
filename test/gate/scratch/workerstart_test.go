//go:build lbatest

package scratch

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// startDriver runs a worker of the harness under node with a fake chrome. Its
// setTimeout only records, so each step says what fires: startup is runtime.onStartup,
// install and update are runtime.onInstalled with that reason, and timer fires the
// 2000 ms timers that have not fired. Other timers never fire. After each step it lets
// the promises settle. It prints what the worker said and what it called.
const startDriver = `
const timers = [];
globalThis.setTimeout = (fn, ms) => { timers.push({ fn, ms, fired: false }); return timers.length; };
const said = [];
const listeners = {};
const event = (name) => ({ addListener: (fn) => { listeners[name] = fn; } });
let create = 0;
let attach = 0;
globalThis.chrome = {
  runtime: {
    connectNative: () => ({ postMessage: ({ m }) => { said.push(m); } }),
    onStartup: event("onStartup"),
    onInstalled: event("onInstalled"),
  },
  debugger: {
    onDetach: event("onDetach"),
    attach: async () => { attach++; if (process.env.ATTACH_ERROR) throw new Error(process.env.ATTACH_ERROR); },
  },
  tabs: {
    create: async () => { create++; return { id: 7 }; },
    query: async () => [{ id: 1, height: 1133 }],
    group: async () => 3,
  },
  tabGroups: { update: async () => {} },
};
await import(process.argv[2]);
const loadTimers = timers.map((t) => t.ms);
for (const step of process.argv.slice(3)) {
  if (step === "startup") listeners.onStartup();
  else if (step === "install" || step === "update") listeners.onInstalled({ reason: step });
  else if (step === "timer") {
    for (const t of timers.slice()) if (t.ms === 2000 && !t.fired) { t.fired = true; t.fn(); }
  } else throw new Error("unknown step " + step);
  for (let i = 0; i < 5; i++) await new Promise((r) => setImmediate(r));
}
console.log(JSON.stringify({ said, loadTimers, create, attach }));
`

// workerRun is what the driver prints.
type workerRun struct {
	Said       []string `json:"said"`
	LoadTimers []int    `json:"loadTimers"`
	Create     int      `json:"create"`
	Attach     int      `json:"attach"`
}

func runWorker(t *testing.T, node, driver, worker, attachError string, steps ...string) workerRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	args := append([]string{driver, (&url.URL{Scheme: "file", Path: worker}).String()}, steps...)
	cmd := exec.CommandContext(ctx, node, args...)
	cmd.Env = append(os.Environ(), "ATTACH_ERROR="+attachError)
	// Only stdout is the JSON, because node can print a warning on stderr.
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v\n%s\n%s", err, out, stderr.String())
	}
	var r workerRun
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return r
}

// The start rules of #165, for both workers: one run for each worker, on
// runtime.onStartup or on the timer, and none after an install. The port log is built
// as Chrome writes it, so the real attachedLine reads it.
func TestWorkerStartRules(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	driver := filepath.Join(t.TempDir(), "driver.mjs")
	if err := os.WriteFile(driver, []byte(startDriver), 0o600); err != nil {
		t.Fatal(err)
	}
	const attachError = "Another debugger is already attached to the tab with id: 7."
	cases := []struct {
		name        string
		steps       []string
		attachError string
		starts      []string
		runs        int // The calls of tabs.create and of debugger.attach.
		attached    bool
	}{
		{"timer alone", []string{"timer"}, "", []string{"startup by timer"}, 1, true},
		{"onStartup then timer", []string{"startup", "timer"}, "", []string{"startup by onStartup"}, 1, true},
		{"timer then a late onStartup", []string{"timer", "startup"}, "", []string{"startup by timer"}, 1, true},
		{"two onStartup", []string{"startup", "startup"}, "", []string{"startup by onStartup"}, 1, true},
		{"install then timer", []string{"install", "timer"}, "", nil, 0, false},
		{"update then timer", []string{"update", "timer"}, "", []string{"startup by timer"}, 1, true},
		{"attach rejects", []string{"timer"}, attachError, []string{"startup by timer"}, 1, false},
	}
	for _, rel := range testExtensions {
		worker := filepath.Join(repoPath(t, rel), "worker.js")
		for _, c := range cases {
			t.Run(filepath.Base(rel)+"/"+c.name, func(t *testing.T) {
				r := runWorker(t, node, driver, worker, c.attachError, c.steps...)
				if !slices.Equal(r.LoadTimers, []int{2000}) {
					t.Errorf("timers at load = %v, want [2000]", r.LoadTimers)
				}
				var starts, runErrors []string
				var data []byte
				for _, m := range r.Said {
					if strings.HasPrefix(m, "startup") {
						starts = append(starts, m)
					}
					if strings.HasPrefix(m, "run error ") {
						runErrors = append(runErrors, m)
					}
					body, err := json.Marshal(map[string]string{"m": m})
					if err != nil {
						t.Fatal(err)
					}
					data = proto.AppendNative(data, body)
				}
				if !slices.Equal(starts, c.starts) {
					t.Errorf("start lines = %q, want %q", starts, c.starts)
				}
				if r.Create != c.runs || r.Attach != c.runs {
					t.Errorf("tabs.create %d, debugger.attach %d, want %d each", r.Create, r.Attach, c.runs)
				}
				if got := attachedLine(data); got != c.attached {
					t.Errorf("attachedLine = %v, want %v; said %q", got, c.attached, r.Said)
				}
				if c.attachError == "" {
					if len(runErrors) != 0 {
						t.Errorf("run errors %q", runErrors)
					}
					return
				}
				if len(runErrors) != 1 || !strings.Contains(runErrors[0], c.attachError) {
					t.Errorf("run errors %q, want one with %q", runErrors, c.attachError)
				}
				// The old match, a byte search for the word, would have passed this log.
				if !bytes.Contains(data, []byte("attached")) {
					t.Errorf("no word attached in %q", r.Said)
				}
			})
		}
	}
}
