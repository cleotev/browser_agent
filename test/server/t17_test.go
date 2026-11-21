package main

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// t17Driver runs the script of m2/t17.html in node with fakes of the page APIs that it
// uses. It fires load at 100 ms, so the probe starts then. At 103 ms it adds the entries
// of argv[3] to the resource timeline and fails the probe fetch. It fires the click at
// 900 ms, then prints the decoded query of each /204 report as a JSON list.
const t17Driver = `import { readFileSync } from "node:fs";
import vm from "node:vm";

const script = readFileSync(process.argv[2], "utf8");
const added = JSON.parse(process.argv[3]);
let clock = 0;
let failProbe = null;
const timeline = [];
const reports = [];
const on = {};
const press = { id: "press", listeners: {}, addEventListener(type, f) { this.listeners[type] = f; } };
const page = {
  location: { origin: "http://127.0.0.1:1", search: "?ext=abc" },
  URLSearchParams,
  JSON,
  performance: { now: () => clock },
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
clock = 100;
on.load();
clock = 103;
timeline.push(...added.map(([initiatorType, name, startTime]) => ({ initiatorType, name, startTime })));
failProbe(new TypeError("Failed to fetch"));
await new Promise((done) => setImmediate(done));
clock = 900;
press.listeners.click({ target: press, isTrusted: true, button: 0, buttons: 0, clientX: 1, clientY: 1 });
console.log(JSON.stringify(reports));
`

// TestT17Resources runs the resource rule of m2/t17.html (#198): the page leaves out only
// its /204 reports and one entry of its own probe, a fetch of the probe URL or of the URL
// that Chrome puts in place of a blocked extension URL that started while the probe ran.
// Any other entry counts, so the rule cannot hide a load that LBA causes. The page before
// #198 counted the probe entry under chrome-extension://invalid/ and had no list.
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
		invalid  = "chrome-extension://invalid/"
		manifest = "chrome-extension://abc/manifest.json"
	)
	probe := []any{"fetch", invalid, 100.2}
	for _, c := range []struct {
		name    string
		added   [][]any
		count   string
		counted []string
		left    string
	}{
		{"the probe entry under the URL that Chrome puts in place", [][]any{probe}, "0", nil, "fetch chrome-extension://invalid/ 100.2"},
		{"the probe entry under the probe URL", [][]any{{"fetch", manifest, 100.2}}, "0", nil, "fetch chrome-extension://abc/manifest.json 100.2"},
		{"no probe entry", nil, "0", nil, "none"},
		{"a fetch of the same name after the probe counts", [][]any{probe, {"fetch", invalid, 500}}, "1", []string{"fetch chrome-extension://invalid/ 500.0"}, "fetch chrome-extension://invalid/ 100.2"},
		{"a fetch of the same name before the probe counts", [][]any{{"fetch", invalid, 99.5}}, "1", []string{"fetch chrome-extension://invalid/ 99.5"}, "none"},
		{"only one entry is left out", [][]any{probe, {"fetch", invalid, 100.4}}, "1", []string{"fetch chrome-extension://invalid/ 100.4"}, "fetch chrome-extension://invalid/ 100.2"},
		{"an entry of another type counts", [][]any{{"script", invalid, 100.2}}, "1", []string{"script chrome-extension://invalid/ 100.2"}, "none"},
		{"an entry of another name counts", [][]any{{"fetch", "chrome-extension://abc/x.js", 100.2}}, "1", []string{"fetch chrome-extension://abc/x.js 100.2"}, "none"},
		{"the reports do not count", [][]any{{"fetch", "http://127.0.0.1:1/204?page=t17&ev=load&n=1", 100.1}}, "0", nil, "none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			added, err := json.Marshal(append([][]any{}, c.added...))
			if err != nil {
				t.Fatal(err)
			}
			// Only stdout is the JSON, because node can print a warning on stderr.
			out, err := exec.Command(node, driver, script, string(added)).Output()
			if err != nil {
				var stderr []byte
				if exit, ok := err.(*exec.ExitError); ok {
					stderr = exit.Stderr
				}
				t.Fatalf("node: %v\n%s\n%s", err, out, stderr)
			}
			var reports []map[string]string
			if err := json.Unmarshal(out, &reports); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			counted, err := json.Marshal(append([]string{}, c.counted...))
			if err != nil {
				t.Fatal(err)
			}
			want := []url.Values{
				{"ev": {"resources"}, "v": {"0"}, "entries": {"[]"}, "probe": {"none"}},
				{"ev": {"manifest"}, "v": {"failed"}, "from": {"100.0"}, "to": {"103.0"}},
				{"ev": {"resources"}, "v": {c.count}, "entries": {string(counted)}, "probe": {c.left}},
			}
			var got []map[string]string
			for _, r := range reports {
				if r["ev"] == "resources" || r["ev"] == "manifest" {
					got = append(got, r)
				}
			}
			if len(got) != len(want) {
				t.Fatalf("reports %v, want the resources at load, the manifest, and the resources after the click", reports)
			}
			for i, w := range want {
				for key := range w {
					if got[i][key] != w.Get(key) {
						t.Errorf("report %d (%s): %s=%q, want %q", i, w.Get("ev"), key, got[i][key], w.Get(key))
					}
				}
			}
		})
	}
}
