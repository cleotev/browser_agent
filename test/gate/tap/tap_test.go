//go:build lbatest

// Package tap tests the seam gate_tap.js. It runs the file under node with a fake
// chrome, so the rule that it only records holds with no Chrome.
package tap

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// driver is the fake. A value of the fake tabs.get comes back by identity, and so does
// its rejection. It prints what the caller got and what the tap posted. NO_NOTIFY=1
// leaves chrome.notifications out, as a manifest with no such permission does.
const driver = `
const posts = [];
globalThis.fetch = (url, options) => { posts.push({url, mode: options.mode}); return Promise.reject(new Error("no server")); };
const listeners = {};
const event = (name) => ({ addListener: (fn) => { listeners[name] = fn; } });
const tabValue = { id: 12, windowId: -1, groupId: 7 };
const gone = new Error("No tab with id");
let getArgs = [];
let badge = null;
const notes = new Set();
const cleared = Promise.resolve(true);
const tabs = {
  get(...args) { getArgs = args; return args[0] === 12 ? Promise.resolve(tabValue) : Promise.reject(gone); },
  onRemoved: event("removed"), onUpdated: event("updated"), onCreated: event("created"),
  onAttached: event("attached"), onDetached: event("detached"),
};
if (process.env.FROZEN === "1") Object.defineProperty(tabs, "get", { value: tabs.get, writable: false, configurable: false });
globalThis.chrome = {
  tabs,
  debugger: { onDetach: event("onDetach") },
  windows: {
    onCreated: event("winCreated"), onRemoved: event("winRemoved"),
    getAll: async () => [{ tabs: [{ id: 12, windowId: 5, groupId: -1, splitViewId: 3 }, { id: 13, windowId: 5, groupId: 7 }] }],
  },
  action: { setBadgeText: async ({ text }) => { badge = text; }, getBadgeText: async () => badge },
  storage: { onChanged: event("storageChanged") },
};
if (process.env.NO_NOTIFY !== "1") {
  chrome.notifications = {
    create: async (id) => { notes.add(id); return id; },
    getAll: async () => Object.fromEntries([...notes].map((id) => [id, true])),
    clear(id) { notes.delete(id); return cleared; },
    onClosed: event("noteClosed"),
  };
}
await import(process.argv[2]);
const out = { frozen: process.env.FROZEN === "1" };
if (!out.frozen) {
  out.same = (await chrome.tabs.get(12)) === tabValue;
  out.rejected = await chrome.tabs.get(99).then(() => "no", (e) => e === gone);
  chrome.tabs.get(12, "extra");
  out.extra = getArgs.length;
  listeners.onDetach({ tabId: 12 }, "canceled_by_user");
  listeners.removed(13);
  listeners.updated(12, { title: "no group change" });
  listeners.updated(12, { groupId: -1 });
  const painted = chrome.action.setBadgeText({ text: process.env.BADGE ?? "ON" });
  out.painted = (await painted) === undefined && badge === (process.env.BADGE ?? "ON");
  if (chrome.notifications !== undefined) {
    out.noteId = await chrome.notifications.create("lba-alert-7", { type: "basic", title: "LBA needs you", message: "m", iconUrl: "x" });
    // The list of the create must come before the clear, so the test can see both.
    await new Promise((r) => setTimeout(r, 50));
    out.clearSame = chrome.notifications.clear("lba-alert-7") === cleared;
  }
  listeners.storageChanged({ site_always: { newValue: ["127.0.0.1:1"] } }, "local");
  listeners.storageChanged({ old: { oldValue: 1 }, long: { newValue: "x".repeat(2000) } }, "session");
  // The cut at 1,500 lands inside the surrogate pair of this value.
  listeners.storageChanged({ pair: { newValue: "x".repeat(1498) + "\u{1F600}" + "y".repeat(600) }, after: { newValue: 1 } }, "session");
  listeners.created({ id: 14, windowId: 5 });
  await new Promise((r) => setTimeout(r, 400));
}
out.posts = posts;
console.log(JSON.stringify(out));
process.exit(0);
`

type result struct {
	Same     bool `json:"same"`
	Rejected bool `json:"rejected"`
	Extra    int  `json:"extra"`
	Painted  bool `json:"painted"`
	// NoteID is what the caller of notifications.create got.
	NoteID    string `json:"noteId"`
	ClearSame bool   `json:"clearSame"`
	Posts     []struct {
		URL  string `json:"url"`
		Mode string `json:"mode"`
	} `json:"posts"`
}

func runTap(t *testing.T, env ...string) result {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	tap, err := filepath.Abs("gate_tap.js")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "driver.mjs")
	if err := os.WriteFile(file, []byte(driver), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, file, "file://"+tap)
	cmd.Env = append(os.Environ(), env...)
	// Only stdout is the JSON, because node can print a warning on stderr.
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v\n%s\n%s", err, out, stderr.String())
	}
	var r result
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return r
}

// rows returns the path after the prefix of each post, with its seq and ms cut.
func (r result) rows(t *testing.T) []string {
	t.Helper()
	var rows []string
	for _, post := range r.Posts {
		rest, ok := strings.CutPrefix(post.URL, "http://127.0.0.1:8765/gate-tap/")
		if !ok || post.Mode != "no-cors" {
			t.Errorf("post %+v", post)
		}
		parts := strings.Split(rest, "/")
		if len(parts) < 3 || !strings.HasPrefix(parts[1], "seq=") || !strings.HasPrefix(parts[2], "ms=") {
			t.Fatalf("row %q", rest)
		}
		rows = append(rows, strings.Join(append(parts[:1:1], parts[3:]...), "/"))
	}
	return rows
}

func TestTapOnlyRecords(t *testing.T) {
	t.Parallel()
	r := runTap(t)
	if !r.Same || !r.Rejected {
		t.Errorf("the caller got another value or error: %+v", r)
	}
	if !r.Painted {
		t.Error("the badge did not reach Chrome")
	}
	if r.Extra != 2 {
		t.Errorf("a form with two arguments reached Chrome with %d", r.Extra)
	}
	rows := r.rows(t)
	for _, want := range []string{
		"start",
		"tabs_get/tab=12/window=-1/group=7",
		"tabs_get/tab=99/gone=1",
		"detach/tab=12/reason=canceled_by_user",
		"removed/tab=13",
		"updated/tab=12/group=-1",
		"sample/tab=12/window=-1/group=7",
		"windows/n=1",
		"snap/tab=12/window=5/group=-1/split=3",
		"snap/tab=13/window=5/group=7/split=none",
		"badge/text=ON",
		"notify_create/id=lba-alert-7/title=LBA%20needs%20you",
		"notify_ids/n=1/ids=%5B%22lba-alert-7%22%5D",
		"notify_ids/n=0/ids=%5B%5D",
		"stored/area=local/key=site_always/value=%5B%22127.0.0.1%3A1%22%5D",
		"stored/area=session/key=old/gone=1",
		// A cut value is 1,500 characters: the quote and 1,499 times x.
		"stored/area=session/key=long/value=%22" + strings.Repeat("x", 1499) + "/clipped=1",
		// A cut inside a surrogate pair drops the half character, and the key after
		// it still gets its line.
		"stored/area=session/key=pair/value=%22" + strings.Repeat("x", 1498) + "/clipped=1",
		"stored/area=session/key=after/value=1",
		"created/tab=14/window=5",
	} {
		if !slices.Contains(rows, want) {
			t.Errorf("no row %q in %q", want, rows)
		}
	}
	if r.NoteID != "lba-alert-7" || !r.ClearSame {
		t.Errorf("the caller of the notifications got another value: %+v", r)
	}
	// The posts are in seq order, so the list of a create comes after its line.
	made := slices.Index(rows, "notify_create/id=lba-alert-7/title=LBA%20needs%20you")
	listed := slices.IndexFunc(rows, func(row string) bool { return strings.HasPrefix(row, "notify_ids") })
	if made < 0 || listed < made {
		t.Errorf("notify_create at %d, the first notify_ids at %d", made, listed)
	}
	for _, row := range rows {
		if strings.HasPrefix(row, "wrap_failed") {
			t.Errorf("row %q", row)
		}
		if strings.Contains(row, "no group change") {
			t.Errorf("row %q", row)
		}
	}
}

func TestTapEmptyBadgeHasAWord(t *testing.T) {
	t.Parallel()
	rows := strings.Join(runTap(t, "BADGE=").rows(t), "\n")
	if !strings.Contains(rows, "badge/text=none") {
		t.Errorf("rows %q", rows)
	}
}

// With no chrome.notifications the tap must load, keep its other lines, and say nothing
// of a notification. A wrap_failed line here would fail the need of G3 in the M1 script.
func TestTapWithNoNotifications(t *testing.T) {
	t.Parallel()
	r := runTap(t, "NO_NOTIFY=1")
	rows := r.rows(t)
	for _, row := range rows {
		if strings.HasPrefix(row, "wrap_failed") || strings.HasPrefix(row, "notify_") {
			t.Errorf("row %q", row)
		}
	}
	for _, want := range []string{"start", "badge/text=ON", "created/tab=14/window=5"} {
		if !slices.Contains(rows, want) {
			t.Errorf("no row %q in %q", want, rows)
		}
	}
	if r.NoteID != "" {
		t.Errorf("the fake had notifications: %+v", r)
	}
}

// A get that cannot be replaced must say so, because a silent seam reads as no -1.
func TestTapReportsAFailedWrap(t *testing.T) {
	t.Parallel()
	rows := strings.Join(runTap(t, "FROZEN=1").rows(t), "\n")
	if !strings.Contains(rows, "wrap_failed") {
		t.Errorf("rows %q", rows)
	}
}
