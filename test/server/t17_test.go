package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// t17Driver runs the script of m2/t17.html in node with fakes of the page APIs that it
// uses. argv[3] is {"early": [...], "late": [...]}, entries as [type, name, startTime].
// It adds the early entries to the resource timeline, fires load, adds the late entries,
// fails the probe fetch as Chrome does, and fires the click. It prints the decoded query
// of each /204 report as a JSON list.
const t17Driver = `import { readFileSync } from "node:fs";
import vm from "node:vm";

const script = readFileSync(process.argv[2], "utf8");
const { early, late } = JSON.parse(process.argv[3]);
const entries = (list) => list.map(([initiatorType, name, startTime]) => ({ initiatorType, name, startTime }));
let failProbe = null;
const timeline = [];
const reports = [];
const on = {};
const press = { id: "press", listeners: {}, addEventListener(type, f) { this.listeners[type] = f; } };
const page = {
  location: { origin: "http://127.0.0.1:1", search: "?ext=abc" },
  URLSearchParams,
  PerformanceObserver: class { observe() {} takeRecords() { return timeline.splice(0); } },
  MutationObserver: class { observe() {} },
  setTimeout() {},
  document: { getElementById: () => press },
  window: { addEventListener(type, f) { on[type] = f; }, postMessage() {} },
  fetch(u) {
    if (u.startsWith("/204?")) {
      reports.push(Object.fromEntries(new URLSearchParams(u.slice(5))));
      return Promise.resolve();
    }
    return new Promise((ok, fail) => { failProbe = fail; });
  },
};
vm.createContext(page);
vm.runInContext(script, page);
timeline.push(...entries(early));
on.load();
timeline.push(...entries(late));
failProbe(new TypeError("Failed to fetch"));
await new Promise((done) => setImmediate(done));
press.listeners.click({ target: press, isTrusted: true, button: 0, buttons: 0, clientX: 1, clientY: 1 });
console.log(JSON.stringify(reports));
`

// TestT17Resources runs the resource rule of m2/t17.html (#198). The count leaves out the
// /204 reports of the page, one fetch entry of its probe, and one entry of type other of
// the fetch of /favicon.ico that Chrome makes for the page. Any other entry counts, also
// a second one of the same kind. The page cannot tell who caused the icon fetch, so the
// T17 verdict accepts that entry only with its request before the click report. The page
// before #198 counted the icon entry and had no list.
func TestT17Resources(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node not found: %v", err)
	}
	dir := t.TempDir()
	driver, script := filepath.Join(dir, "driver.mjs"), filepath.Join(dir, "t17.js")
	for file, text := range map[string]string{driver: t17Driver, script: scriptOf(t, m2Page(t, "t17"))} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const (
		favicon  = "http://127.0.0.1:1/favicon.ico"
		manifest = "chrome-extension://abc/manifest.json"
	)
	icon, probe := []any{"other", favicon, 26.9}, []any{"fetch", manifest, 16.3}
	iconLeft, probeLeft := "other "+favicon+" 26.9", "fetch "+manifest+" 16.3"
	for _, c := range []struct {
		name          string
		early, late   [][]any // entries before load and after it
		counted, left []string
	}{
		// The live runs of #198 on Chrome 158: the failed probe adds no entry, and the
		// favicon entry comes after the report at load.
		{"the favicon fetch of Chrome", nil, [][]any{icon}, nil, []string{iconLeft}},
		{"the favicon fetch of Chrome before load", [][]any{icon}, nil, nil, []string{iconLeft}},
		{"the probe entry", nil, [][]any{probe}, nil, []string{probeLeft}},
		{"both", nil, [][]any{probe, icon}, nil, []string{probeLeft, iconLeft}},
		{"no entry", nil, nil, nil, nil},
		{"a second favicon entry counts", nil, [][]any{icon, {"other", favicon, 900}}, []string{"other " + favicon + " 900.0"}, []string{iconLeft}},
		{"a fetch of the favicon counts", nil, [][]any{{"fetch", favicon, 900}}, []string{"fetch " + favicon + " 900.0"}, nil},
		{"a favicon of another origin counts", nil, [][]any{{"other", "http://localhost:1/favicon.ico", 26.9}}, []string{"other http://localhost:1/favicon.ico 26.9"}, nil},
		{"an entry of the URL of a blocked extension load counts", nil, [][]any{{"fetch", "chrome-extension://invalid/", 16.3}}, []string{"fetch chrome-extension://invalid/ 16.3"}, nil},
		{"another extension URL counts", nil, [][]any{{"script", "chrome-extension://abc/x.js", 30}}, []string{"script chrome-extension://abc/x.js 30.0"}, nil},
		{"the reports do not count", nil, [][]any{{"fetch", "http://127.0.0.1:1/204?page=t17&ev=load&n=1", 16.1}}, nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel() // Each case is its own node process.
			timeline, err := json.Marshal(map[string][][]any{"early": append([][]any{}, c.early...), "late": append([][]any{}, c.late...)})
			if err != nil {
				t.Fatal(err)
			}
			// A driver that never ends must not cost the whole timeout of the suite. Only
			// stdout is the JSON, because node can print a warning on stderr.
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			out, err := exec.CommandContext(ctx, node, driver, script, string(timeline)).Output()
			if err != nil {
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					out = append(out, exit.Stderr...)
				}
				t.Fatalf("node: %v\n%s", err, out)
			}
			var reports []map[string]string
			if err := json.Unmarshal(out, &reports); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			var got []map[string]string
			for _, r := range reports {
				if r["ev"] == "resources" || r["ev"] == "manifest" {
					got = append(got, r)
				}
			}
			atLoad := []string{}
			if c.early != nil {
				atLoad = c.left
			}
			want := []map[string]string{
				{"ev": "resources", "v": "0", "entries": "[]", "own": jsonList(t, atLoad)},
				{"ev": "manifest", "v": "failed"},
				{"ev": "resources", "v": strconv.Itoa(len(c.counted)), "entries": jsonList(t, c.counted), "own": jsonList(t, c.left)},
			}
			if len(got) != len(want) {
				t.Fatalf("reports %v, want the resources at load, the manifest, and the resources after the click", reports)
			}
			for i, w := range want {
				// Each report has exactly these keys, and page and n.
				w["page"], w["n"] = "t17", got[i]["n"]
				if !maps.Equal(got[i], w) {
					t.Errorf("report %d: %v, want %v", i, got[i], w)
				}
			}
		})
	}
}

func jsonList(t *testing.T, list []string) string {
	t.Helper()
	b, err := json.Marshal(append([]string{}, list...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
