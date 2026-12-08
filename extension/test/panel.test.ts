import assert from "node:assert/strict";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { FAULT_ANCHORS, FAULT_GUIDE_URL } from "../dist/program_view.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { RING_SIZE } from "../dist/ring.js";
import { MATCH_MAX, TEXT_MAX } from "../dist/view_parts.js";
import {
  ASK_CATEGORIES,
  B2,
  B5,
  bindRecord,
  bootPage,
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  type Env,
  EXTENSION_VERSION,
  fakeChrome,
  FIRST_WINDOW,
  flush,
  NO_GROUP,
  openEntry,
  openPanel,
  PAGE_SCRIPTS_OFF,
  PAGE_SCRIPTS_ON,
  panelWith,
  readFixture,
  recordedPage,
  request,
  responseTo,
  restart,
  tick,
} from "./fake_chrome.ts";
import { allTags, type FakeDocument, type FakeElement, find, findAll, shape, textsOf } from "./fake_dom.ts";
import { FIXTURES_DIR, readJson } from "./support.ts";

const OTHER_CLIENT = "777";
const OTHER_WINDOW = 2;
const STARTED = new Date(2026, 10, 5, 9, 7, 3).getTime();
const HOST_ERROR = { message: "Specified native messaging host not found.", at: 1 };
// The no-client note has two lines (plan 6.2, U; #264).
const NO_CLIENT = ["LBA", "No client is connected."];
// The block "Sites" with no saved site (plan section 6, state U2; #252). It comes after the
// client blocks in every state.
const NO_SITES = ["Sites", "No saved site."];
// The stop area (spec 17.3, UI states A1 to A4) is the last area of the panel in every
// state. A4 is the no-client state with the area as A1.
const A1 = ["Stop agent", "Stop ends all agent calls in this browser.", "Shortcut: ⌃⇧S"];
const NO_KEY = "The stop shortcut has no key. Set one in chrome://extensions/shortcuts.";
const A2 = ["Stop agent", "Stop ends all agent calls in this browser.", "Shortcut: none", NO_KEY];
const A3 = [
  "The agent is stopped.",
  "Calls return stopped until you resume.",
  "Stopped at 09:07:03",
  "Resume agent",
  "Shortcut: ⌃⇧S (stops only)",
];
const PROMPT_TEXTS = [
  "Record this browser as Work (Profile 1) for hermes?",
  "/bin/hermes",
  "This records a name. It does not start or stop the agent.",
  "Confirm",
  "Decline",
];
// The block "LBA program" in the state H1, which is the state of HOST_ERROR (plan section 8,
// board H; #486). It is the first block of the status area.
const H1 = [
  "LBA program",
  "Chrome cannot find the LBA program.",
  "Install LBA with the command from the quick start. If LBA is installed, run this command in Terminal:",
  "lba register",
  "Try again",
  "Open the fault guide",
  "Chrome says: Specified native messaging host not found.",
  "LBA tries again every 30 seconds.",
];

const client = (client_name: string, client_path: string, label: string | null = null) => ({
  client_name,
  client_path,
  label,
  profile_directory: null,
  paired: false,
});

const call = (id: string, extra: object = {}) => ({
  id,
  client: CLIENT,
  client_name: "hermes",
  tool: "navigate",
  site: "a.example",
  started_at: STARTED,
  ended_at: STARTED,
  status: "ok",
  code: null,
  ...extra,
});

// A bind record on the panel of the first window (spec 17.4, Storage). `label` and
// `profile_directory` go into `show`.
const panelPrompt = ({ label = "Work", profile_directory = "Profile 1", ...extra }: Record<string, unknown> = {}) =>
  bindRecord({ show: { label, profile_directory }, surface: "panel", panel_window_id: FIRST_WINDOW, ...extra });

const HERMES = { [CLIENT]: client("hermes", "/bin/hermes", "Work") };

async function shown(t: TestContext, session: object) {
  return textsOf((await panelWith(t, session)).doc.body);
}

// Each row by cell, because textsOf skips an empty cell.
function rows(doc: FakeDocument) {
  return findAll(doc.body, "tr").map((row) => findAll(row, "td").map((cell) => cell.textContent));
}

test("renders host not connected", async (t) => {
  assert.deepEqual(await shown(t, { host_error: HOST_ERROR }), [...B5, ...H1, ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
});

test("A4 renders no client with the M2.1 line and the stop area as A1", async (t) => {
  assert.deepEqual(await shown(t, {}), [...B5, ...NO_CLIENT, ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
});

test("renders client connected", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    tab_sets: { [CLIENT]: [12, 13] },
    call_ring: [call("one")],
  });
  assert.deepEqual(textsOf(doc.body), [
    ...B2,
    "Client",
    "hermes",
    "Path",
    "/bin/hermes",
    "Browser",
    "Work",
    "Tabs",
    "2",
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    "09:07:03",
    "hermes",
    "navigate",
    "a.example",
    "ok",
    ...A1,
  ]);
  assert.deepEqual(rows(doc), [["09:07:03", "hermes", "navigate", "a.example", "ok"]]);
});

test("renders not recorded for a null label", async (t) => {
  const texts = await shown(t, { clients: { [CLIENT]: client("hermes", "/bin/hermes") } });
  assert.deepEqual(texts, [
    ...B2,
    "Client",
    "hermes",
    "Path",
    "/bin/hermes",
    "Browser",
    "not recorded",
    "Tabs",
    "0",
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    ...A1,
  ]);
});

test("D20 each agent tab with no group renders a Popup row with its host after Tabs, in the block of its client", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    tab_sets: { [CLIENT]: [12, 13], [OTHER_CLIENT]: [14] },
    popups: { 13: "127.0.0.1:8765", 14: "localhost:9000", 99: "gone.example" },
  });
  assert.deepEqual(textsOf(doc.body), [
    ...B2,
    "Client",
    "hermes",
    "Path",
    "/bin/hermes",
    "Browser",
    "Work",
    "Tabs",
    "2",
    "Popup",
    "127.0.0.1:8765",
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    ...A1,
  ]);
  const block = findAll(doc.body, "dl").find((dl) => find(dl, "dt", "Popup") !== undefined)!;
  assert.equal(block.className, "block", "the client block");
  assert.deepEqual(textsOf(rowOf(block, "Popup")), ["Popup", "127.0.0.1:8765"], "one dl > div row");
  assert.equal(rowOf(block, "Popup").tag, "div");
});

test("#227 the last tab that left the group of a client renders one Note row after Popup, in the live block of that client only", async (t) => {
  const { doc } = await panelWith(t, {
    clients: { ...HERMES, [OTHER_CLIENT]: client("codex", "/bin/codex") },
    gone: [OTHER_CLIENT],
    tab_sets: { [CLIENT]: [12, 13], [OTHER_CLIENT]: [14] },
    popups: { 13: "127.0.0.1:8765" },
    left_group: { [CLIENT]: 15, [OTHER_CLIENT]: 16 },
  });
  assert.deepEqual(textsOf(doc.body), [
    ...B2,
    "Client",
    "codex (exited)",
    "Client",
    "hermes",
    "Path",
    "/bin/hermes",
    "Browser",
    "Work",
    "Tabs",
    "2",
    "Popup",
    "127.0.0.1:8765",
    "Note",
    "Tab 15 left the group: no agent call opened it.",
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    ...A1,
  ]);
  const block = clientBlocks(doc.body).find((dl) => find(dl, "dt", "Note") !== undefined)!;
  assert.equal(rowOf(block, "Note").tag, "div", "one dl > div row");
});

test("renders client gone", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    gone: [CLIENT],
    call_ring: [call("one")],
  });
  assert.deepEqual(textsOf(doc.body), [
    ...B5,
    "Client",
    "hermes (exited)",
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    "09:07:03",
    "hermes",
    "navigate",
    "a.example",
    "ok",
    ...A1,
  ]);
});

test("a gone client with a set shows with no call", async (t) => {
  assert.deepEqual(await shown(t, { clients: HERMES, gone: [CLIENT], tab_sets: { [CLIENT]: [12] } }), [
    ...B5,
    "Client",
    "hermes (exited)",
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    ...A1,
  ]);
});

// A tab with a dialog mark (#223; spec 17.3, Dialogs, item 7): the title is page text, so
// it shows only here, as text.
test("#223 each marked tab of a live client renders one Dialog open row with its title after Tabs, in the block of its client only, and an empty title names the tab", async (t) => {
  const { doc } = await panelWith(t, {
    clients: { ...HERMES, [OTHER_CLIENT]: client("codex", "/bin/codex") },
    tab_sets: { [CLIENT]: [12, 13], [OTHER_CLIENT]: [14] },
    popups: { 13: "127.0.0.1:8765" },
    dialog_tabs: { 12: "LBA dialog", 13: "", 99: "Gone tab" },
  });
  assert.deepEqual(clientBlocks(doc.body).map((block) => textsOf(block)), [
    ["Client", "codex", "Path", "/bin/codex", "Browser", "not recorded", "Tabs", "1"],
    [
      "Client",
      "hermes",
      "Path",
      "/bin/hermes",
      "Browser",
      "Work",
      "Tabs",
      "2",
      "Dialog open",
      "LBA dialog",
      "Dialog open",
      "Tab 13 (no title)",
      "Popup",
      "127.0.0.1:8765",
    ],
  ]);
  const hermes = clientBlocks(doc.body)[1];
  assert.equal(rowOf(hermes, "Dialog open").tag, "div", "one dl > div row");
  assert.equal(textsOf(doc.body).includes("Gone tab"), false, "a tab in no set shows nowhere");
});

// Board X of #415 (spec 17.5, Copy, item 2): one row "Recording" for each recording tab of a
// client, with "Tab <id> · <n> frames" and "1 frame" for one. The dot is U+00B7 with a space on
// each side. The rows come after Tabs, Dialog open, and Popup, and the Note stays the last row.
// The row "Network" of #414 comes before them (X2); this tree has no such row, and the X2 test
// below has both.
const recordingRow = (tab: number, frames: string) => `Tab ${tab} · ${frames}`;

test("X1 X3 each recording tab of a client renders one Recording row with Tab <id> · <n> frames after Popup and before Note, 1 frame for one, in the block of its client only, and the row follows recording_tabs", async (t) => {
  const { chrome, doc } = await panelWith(t, {
    clients: { ...HERMES, [OTHER_CLIENT]: client("codex", "/bin/codex") },
    tab_sets: { [CLIENT]: [12, 13, 15], [OTHER_CLIENT]: [14] },
    dialog_tabs: { 13: "LBA dialog" },
    popups: { 15: "127.0.0.1:8765" },
    left_group: { [CLIENT]: 16 },
    recording_tabs: {
      13: { client: CLIENT, frames: 1, skipped: 0 },
      12: { client: CLIENT, frames: 3, skipped: 2 },
      14: { client: OTHER_CLIENT, frames: 0, skipped: 1 },
    },
  });
  assert.deepEqual(clientBlocks(doc.body).map((block) => textsOf(block)), [
    ["Client", "codex", "Path", "/bin/codex", "Browser", "not recorded", "Tabs", "1", "Recording", recordingRow(14, "0 frames")],
    [
      "Client",
      "hermes",
      "Path",
      "/bin/hermes",
      "Browser",
      "Work",
      "Tabs",
      "3",
      "Dialog open",
      "LBA dialog",
      "Popup",
      "127.0.0.1:8765",
      "Recording",
      recordingRow(12, "3 frames"),
      "Recording",
      recordingRow(13, "1 frame"),
      "Note",
      "Tab 16 left the group: no agent call opened it.",
    ],
  ]);
  const hermes = () => clientBlocks(doc.body)[1];
  assert.equal(rowOf(hermes(), "Recording").tag, "div", "one dl > div row");
  assert.equal(textsOf(doc.body).join(" ").includes("skipped"), false, "the skipped count does not show");

  await chrome.storage.session.set({ recording_tabs: { 12: { client: CLIENT, frames: 4, skipped: 2 } } });
  await flush();
  assert.deepEqual(textsOf(rowOf(hermes(), "Recording")), ["Recording", recordingRow(12, "4 frames")], "X1 with the new count");
  assert.equal(findAll(doc.body, "dt").filter((term) => term.textContent === "Recording").length, 1);

  await chrome.storage.session.set({ recording_tabs: {} });
  await flush();
  assert.equal(find(doc.body, "dt", "Recording"), undefined, "X3: no row");
  assert.ok(find(doc.body, "dd", "hermes"), "the block stays");
});

// Board X of #414 (spec 17.5, Copy, item 2; AM43): one row "Network" for each listening tab of a
// client, with "Tab <id> · listening", by tab id, from network_tabs. The rows come before the rows
// "Recording", and the Note stays the last row.
const networkRow = (tab: number) => `Tab ${tab} · listening`;

test("X2 X3 each listening tab of a client renders one Network row with Tab <id> · listening after Tabs, Dialog open, and Popup and before Recording and Note, in the block of its client only, the row follows network_tabs, and an empty key leaves no row", async (t) => {
  const { chrome, doc } = await panelWith(t, {
    clients: { ...HERMES, [OTHER_CLIENT]: client("codex", "/bin/codex") },
    tab_sets: { [CLIENT]: [12, 13, 15], [OTHER_CLIENT]: [14] },
    dialog_tabs: { 13: "LBA dialog" },
    popups: { 15: "127.0.0.1:8765" },
    left_group: { [CLIENT]: 16 },
    network_tabs: { 13: CLIENT, 12: CLIENT, 14: OTHER_CLIENT },
    recording_tabs: { 12: { client: CLIENT, frames: 3, skipped: 0 } },
  });
  assert.deepEqual(clientBlocks(doc.body).map((block) => textsOf(block)), [
    ["Client", "codex", "Path", "/bin/codex", "Browser", "not recorded", "Tabs", "1", "Network", networkRow(14)],
    [
      "Client",
      "hermes",
      "Path",
      "/bin/hermes",
      "Browser",
      "Work",
      "Tabs",
      "3",
      "Dialog open",
      "LBA dialog",
      "Popup",
      "127.0.0.1:8765",
      "Network",
      networkRow(12),
      "Network",
      networkRow(13),
      "Recording",
      recordingRow(12, "3 frames"),
      "Note",
      "Tab 16 left the group: no agent call opened it.",
    ],
  ]);
  const hermes = () => clientBlocks(doc.body)[1];
  assert.equal(rowOf(hermes(), "Network").tag, "div", "one dl > div row");

  await chrome.storage.session.set({ network_tabs: { 13: CLIENT } });
  await flush();
  assert.deepEqual(textsOf(rowOf(hermes(), "Network")), ["Network", networkRow(13)], "X2 follows the key");
  assert.equal(findAll(doc.body, "dt").filter((term) => term.textContent === "Network").length, 1);

  await chrome.storage.session.set({ network_tabs: {} });
  await flush();
  assert.equal(find(doc.body, "dt", "Network"), undefined, "X3: no row");
  assert.deepEqual(textsOf(rowOf(hermes(), "Recording")), ["Recording", recordingRow(12, "3 frames")], "the row Recording stays");
});

// Board W of #406 (spec 17.5, Copy, item 1; plan 8.2): the block "Page scripts" after the block
// Categories, in the form of the block Sites: a title, one line with the state and one button, and
// the help. W1 is off (no page_scripts, or false), and W2 is on.

// The section of the block whose h2 is title: Page scripts here, and Sites below.
function blockTitled(doc: FakeDocument, title: string) {
  return findAll(doc.body, "section").find((section) => find(section, "h2", title) !== undefined)!;
}

// The shape of the block in both states: section.block > h2, div.line > (span, button), p.help.
function assertPageScripts(doc: FakeDocument, on: boolean) {
  const texts = on ? PAGE_SCRIPTS_ON : PAGE_SCRIPTS_OFF;
  const block = blockTitled(doc, "Page scripts");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["h2", "div.line", "p.help"]);
  assert.deepEqual(textsOf(block), texts);
  const line = findAll(block, "div").find(({ className }) => className === "line")!;
  assert.deepEqual(shape(line), ["span", "button"]);
  assert.deepEqual(textsOf(line), texts.slice(1, 3));
  const buttons = findAll(block, "button");
  assert.equal(buttons.length, 1);
  assert.equal(buttons[0].textContent, texts[2]);
  assert.equal(buttons[0].getAttribute("aria-label"), `${texts[2]} page scripts`);
}

test("W1 with no page_scripts the block Page scripts comes after Categories and before the stop area, in a section with the class block, with the line Page scripts · off in a div with the class line, the button Turn on with aria-label Turn on page scripts, and the help in a p with the class help", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES });
  assertPageScripts(doc, false);
  const texts = textsOf(doc.body);
  assert.deepEqual(texts.slice(-ASK_CATEGORIES.length - PAGE_SCRIPTS_OFF.length - A1.length), [...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
  assert.ok(texts.indexOf("Page scripts") > texts.indexOf("/bin/hermes"), "after the client block");
  assert.equal(find(stopArea(doc), "h2", "Page scripts"), undefined, "outside the stop area");
});

test("W2 with page_scripts true the line reads Page scripts · on and the button Turn off has aria-label Turn off page scripts, with the same help, and page_scripts false reads W1", async (t) => {
  const { chrome, doc } = await panelWith(t, { page_scripts: true });
  assertPageScripts(doc, true);
  assert.deepEqual(textsOf(doc.body).slice(-PAGE_SCRIPTS_ON.length - A1.length), [...PAGE_SCRIPTS_ON, ...A1]);

  await chrome.storage.session.set({ page_scripts: false });
  await flush();
  assertPageScripts(doc, false);

  await chrome.storage.session.set({ page_scripts: true });
  await flush();
  assertPageScripts(doc, true);
  await chrome.storage.session.remove("page_scripts");
  await flush();
  assertPageScripts(doc, false);
});

test("the press of Turn on sends {type: page_scripts, on: true}, and the press of Turn off sends on: false, and the panel writes no storage", async (t) => {
  const page = recordedPage(t, {});
  const doc = await openPanel(page);
  const writes = page.chrome.storage.session.writes;
  find(blockTitled(doc, "Page scripts"), "button", "Turn on")!.click();
  await flush();
  assert.deepEqual(page.sent, [{ type: "page_scripts", on: true }]);
  assert.equal(page.chrome.storage.session.writes, writes, "the panel writes no storage");
  assertPageScripts(doc, false);

  // The worker owns the state: W2 comes with its write.
  await page.chrome.storage.session.set({ page_scripts: true });
  await flush();
  find(blockTitled(doc, "Page scripts"), "button", "Turn off")!.click();
  await flush();
  assert.deepEqual(page.sent, [{ type: "page_scripts", on: true }, { type: "page_scripts", on: false }]);
  assertPageScripts(doc, true);
});

test("#223 an exited client renders no Dialog open row, and a live client renders its own", async (t) => {
  const { doc } = await panelWith(t, {
    clients: { ...HERMES, [OTHER_CLIENT]: client("codex", "/bin/codex") },
    gone: [OTHER_CLIENT],
    tab_sets: { [CLIENT]: [12], [OTHER_CLIENT]: [14] },
    dialog_tabs: { 12: "LBA dialog", 14: "Codex dialog" },
  });
  assert.deepEqual(clientBlocks(doc.body).map((block) => textsOf(block)), [
    ["Client", "codex (exited)"],
    ["Client", "hermes", "Path", "/bin/hermes", "Browser", "Work", "Tabs", "1", "Dialog open", "LBA dialog"],
  ]);
});

test("#223 the Dialog open row goes when its tab leaves dialog_tabs", async (t) => {
  const { chrome, doc } = await panelWith(t, {
    clients: HERMES,
    tab_sets: { [CLIENT]: [12] },
    dialog_tabs: { 12: "LBA dialog" },
  });
  assert.ok(find(doc.body, "dt", "Dialog open"));

  await chrome.storage.session.set({ dialog_tabs: {} });
  await flush();

  assert.equal(find(doc.body, "dt", "Dialog open"), undefined);
  assert.ok(find(doc.body, "dd", "hermes"), "the block stays");
});

test("a gone client with no set and no call does not render", async (t) => {
  assert.deepEqual(await shown(t, { clients: HERMES, gone: [CLIENT], tab_sets: { [CLIENT]: [] } }), [
    ...B5,
    ...NO_CLIENT,
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    ...A1,
  ]);
});

test("the call log stays after the client is gone", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ client_name: "hermes" }));
  await flush();
  env.port.deliver(request("r", "navigate", { url: "https://a.example/" }, { v: 99 }));
  await flush();
  const doc = await openPanel(env);
  assert.equal(rows(doc).length, 1);

  env.port.deliver(clientGone());
  await flush();

  assert.equal(rows(doc).length, 1);
  assert.ok(find(doc.body, "dd", "hermes (exited)"));
  assert.ok(find(doc.body, "button", "Stop agent"), "the stop area stays");
});

test("renders the bind prompt", async (t) => {
  assert.deepEqual(await shown(t, { prompts: { browser: panelPrompt() } }), [
    "Record this browser as Work (Profile 1) for hermes?",
    "/bin/hermes",
    "This records a name. It does not start or stop the agent.",
    "Confirm",
    "Decline",
    ...B5,
    ...NO_CLIENT,
    ...NO_SITES,
    ...ASK_CATEGORIES,
    ...PAGE_SCRIPTS_OFF,
    ...A1,
  ]);
});

test("renders two clients and each row has the client name", async (t) => {
  const { doc } = await panelWith(t, {
    clients: { [CLIENT]: client("hermes", "/bin/hermes"), [OTHER_CLIENT]: client("codex", "/bin/codex") },
    call_ring: [call("a"), call("b", { client: OTHER_CLIENT, client_name: "codex" })],
  });
  assert.deepEqual(clientBlocks(doc.body).map((block) => textsOf(block).slice(0, 4)), [
    ["Client", "codex", "Path", "/bin/codex"],
    ["Client", "hermes", "Path", "/bin/hermes"],
  ]);
  assert.deepEqual(rows(doc).map((row) => row[1]), ["codex", "hermes"]);
});

test("running rows come first, then newest first", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [
      call("oldest", { tool: "tab_open" }),
      call("running", { tool: "navigate", status: "running", ended_at: null }),
      call("failed", { tool: "page_text", status: "error", code: "stale_ref" }),
      call("dropped", { tool: "tab_close", status: "lost" }),
    ],
  });
  assert.deepEqual(rows(doc).map((row) => [row[2], row[4]]), [
    ["navigate", "running"],
    ["tab_close", "lost"],
    ["page_text", "stale_ref"],
    ["tab_open", "ok"],
  ]);
});

// The log has no child node, not even an empty text, so :empty in lba.css hides its
// frame (#224).
test("an empty ring renders no call log", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, call_ring: [] });
  assert.deepEqual(classed(doc.body, "div", "log")!.nodes, []);
});

test("a call with no site renders an empty cell", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, call_ring: [call("one", { site: "" })] });
  assert.deepEqual(rows(doc), [["09:07:03", "hermes", "navigate", "", "ok"]]);
});

// #224: the class of a cell gives its place on the two lines of the row (lba.css), and
// the title holds the full value of a cell that ends in an ellipsis. Each cell keeps one
// text, so the gates still read each cell as one AX text, as AXValue="act click".
test("#224 each log cell has the class of its place and a title with its full text", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [call("one", { tool: "act", action: "double_click", status: "error", code: "site_not_allowed" })],
  });
  const cells = findAll(doc.body, "td");
  const texts = ["09:07:03", "hermes", "act double_click", "a.example", "site_not_allowed"];
  assert.deepEqual(cells.map(({ className }) => className), ["time", "client", "tool", "site", "status"]);
  assert.deepEqual(cells.map((cell) => cell.getAttribute("title")), texts);
  assert.deepEqual(cells.map(({ nodes }) => nodes), texts.map((text) => [text]));
});

// Plan section 6, state V2: the row of a type_secret names the key in its site cell, and
// keeps the five cells of #224. The entry holds the key name and never the value.
test("V2 a log row with a field shows the site and the key name in the site cell and its title", async (t) => {
  const { doc } = await panelWith(t, {
    clients: { [CLIENT]: client("Claude Code", "/opt/homebrew/bin/claude", "Work") },
    call_ring: [call("one", { client_name: "Claude Code", tool: "act", site: "example.com", field: "Password" })],
  });
  const cells = findAll(doc.body, "td");
  const texts = ["09:07:03", "Claude Code", "act", "example.com · Password", "ok"];
  assert.deepEqual(cells.map(({ className }) => className), ["time", "client", "tool", "site", "status"]);
  assert.deepEqual(cells.map((cell) => cell.textContent), texts);
  assert.deepEqual(cells.map((cell) => cell.getAttribute("title")), texts);
  assert.deepEqual(cells.map(({ nodes }) => nodes), texts.map((text) => [text]));
});

// Plan 8.2, state C2 (AM3; #403): one row `form_fill` for the call, with no op word, whose site
// cell names the key of each secret field, the site alone with no secret field, and the status
// ok also when a field failed.
test("C2 a form_fill row with two secret fields shows the tool cell form_fill and the site cell 127.0.0.1:8371 · Username, Password, and with no secret field the site cell 127.0.0.1:8371", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [
      call("two", { tool: "form_fill", site: "127.0.0.1:8371", field: "Username, Password" }),
      call("none", { tool: "form_fill", site: "127.0.0.1:8371" }),
      call("one", { tool: "form_fill", site: "127.0.0.1:8371", field: "Password" }),
      call("ended", { tool: "form_fill", site: "127.0.0.1:8371", status: "error", code: "user_has_control" }),
    ],
  });
  assert.deepEqual(rows(doc), [
    ["09:07:03", "hermes", "form_fill", "127.0.0.1:8371", "user_has_control"],
    ["09:07:03", "hermes", "form_fill", "127.0.0.1:8371 · Password", "ok"],
    ["09:07:03", "hermes", "form_fill", "127.0.0.1:8371", "ok"],
    ["09:07:03", "hermes", "form_fill", "127.0.0.1:8371 · Username, Password", "ok"],
  ]);
  const cells = findAll(findAll(doc.body, "tr").at(-1)!, "td").map((cell) => cell.getAttribute("title"));
  assert.deepEqual(cells, ["09:07:03", "hermes", "form_fill", "127.0.0.1:8371 · Username, Password", "ok"], "the title holds the full value of each cell");
});

// Plan 8.2, state C2 (#415; spec 17.5, Copy, item 4): the tool cell of a record_gif row names its
// op, "record_gif start" or "record_gif stop", as "act click", and the row keeps its five cells.
test("C2 a record_gif row shows record_gif start or record_gif stop in the tool cell and its title, with the site and the status", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [
      call("start", { tool: "record_gif", action: "start", site: "127.0.0.1:8765" }),
      call("stop", { tool: "record_gif", action: "stop", site: "127.0.0.1:8765" }),
      call("none", { tool: "record_gif", action: "stop", site: "", status: "error", code: "not_recording" }),
      call("bare", { tool: "record_gif", site: "127.0.0.1:8765" }),
    ],
  });
  assert.deepEqual(rows(doc), [
    ["09:07:03", "hermes", "record_gif", "127.0.0.1:8765", "ok"],
    ["09:07:03", "hermes", "record_gif stop", "", "not_recording"],
    ["09:07:03", "hermes", "record_gif stop", "127.0.0.1:8765", "ok"],
    ["09:07:03", "hermes", "record_gif start", "127.0.0.1:8765", "ok"],
  ]);
  const tools = findAll(doc.body, "td").filter(({ className }) => className === "tool");
  assert.deepEqual(tools.map((cell) => cell.getAttribute("title")), ["record_gif", "record_gif stop", "record_gif stop", "record_gif start"]);
});

// Plan 8.2, state C2 (#416): the tool cell of a clipboard row names its op, "clipboard read" or
// "clipboard write", as "record_gif start", and the row keeps its five cells.
test("C2 a clipboard row shows clipboard read or clipboard write in the tool cell and its title, with the site and the status", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [
      call("write", { tool: "clipboard", action: "write", site: "127.0.0.1:8765" }),
      call("read", { tool: "clipboard", action: "read", site: "127.0.0.1:8765" }),
      call("declined", { tool: "clipboard", action: "read", site: "", status: "error", code: "protected_action_declined" }),
    ],
  });
  assert.deepEqual(rows(doc), [
    ["09:07:03", "hermes", "clipboard read", "", "protected_action_declined"],
    ["09:07:03", "hermes", "clipboard read", "127.0.0.1:8765", "ok"],
    ["09:07:03", "hermes", "clipboard write", "127.0.0.1:8765", "ok"],
  ]);
  const tools = findAll(doc.body, "td").filter(({ className }) => className === "tool");
  assert.deepEqual(tools.map((cell) => cell.getAttribute("title")), ["clipboard read", "clipboard read", "clipboard write"]);
});

// Plan 8.2, state C2 (AM25; #404; spec 17.5, Copy, item 4): the tool cell of a file_upload row has
// no op word, and its site cell names the file, as "127.0.0.1:8765 · note.txt". A row with no
// site yet, while it waits on its prompt or after a decline, shows the file name alone.
test("C2 a file_upload row shows the tool cell file_upload and the site cell 127.0.0.1:8765 · note.txt, and the file name alone while it has no site", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [
      call("ok", { tool: "file_upload", site: "127.0.0.1:8765", file: "note.txt" }),
      call("waiting", { tool: "file_upload", site: "", file: "note.txt", status: "waiting", ended_at: null }),
      call("declined", { tool: "file_upload", site: "", file: "note.txt", status: "error", code: "protected_action_declined" }),
      call("blank", { tool: "file_upload", site: "127.0.0.1:8765", file: "" }),
    ],
  });
  assert.deepEqual(rows(doc), [
    ["09:07:03", "hermes", "file_upload", "note.txt", "waiting"],
    ["09:07:03", "hermes", "file_upload", "127.0.0.1:8765", "ok"],
    ["09:07:03", "hermes", "file_upload", "note.txt", "protected_action_declined"],
    ["09:07:03", "hermes", "file_upload", "127.0.0.1:8765 · note.txt", "ok"],
  ]);
  const sites = findAll(doc.body, "td").filter(({ className }) => className === "site");
  assert.deepEqual(
    sites.map((cell) => cell.getAttribute("title")),
    ["note.txt", "127.0.0.1:8765", "note.txt", "127.0.0.1:8765 · note.txt"],
    "the title holds the full value of each site cell",
  );
});

test("V2 a log row with no field or an empty field shows only the site", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, call_ring: [call("one"), call("two", { field: "" })] });
  assert.deepEqual(rows(doc), [
    ["09:07:03", "hermes", "navigate", "a.example", "ok"],
    ["09:07:03", "hermes", "navigate", "a.example", "ok"],
  ]);
});

// The ring gets the status `waiting` in #249. The status cell shows the status of an
// entry with no code as it is, so it needs no change for it.
test("V2 a log row with the status waiting shows waiting in the status cell", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [call("one", { status: "waiting", ended_at: null })],
  });
  assert.deepEqual(rows(doc), [["09:07:03", "hermes", "navigate", "a.example", "waiting"]]);
});

test("V2 the status cell shows each new code of M2.2", async (t) => {
  const codes = ["site_not_allowed", "site_blocked", "protected_action_declined", "user_has_control", "declined"];
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: codes.map((code) => call(code, { status: "error", code })),
  });
  assert.deepEqual(rows(doc).map((row) => row[4]), codes.toReversed());
});

test("#224 the client path is one text in a bdi, with the class cut-start and the full path as title", async (t) => {
  const path = "/Users/someone/a/long/folder/name/that/does/not/fit/bin/hermes";
  const { doc } = await panelWith(t, { clients: { [CLIENT]: client("hermes", path, "Work") }, tab_sets: { [CLIENT]: [12] } });
  const [block] = clientBlocks(doc.body);
  const value = find(rowOf(block, "Path"), "dd", path)!;
  assert.equal(value.className, "cut-start");
  assert.equal(value.getAttribute("title"), path);
  assert.deepEqual(value.nodes.map((node) => (node as FakeElement).tag), ["bdi"]);
  assert.deepEqual(textsOf(value), [path]);
});

test("the host state hides when a client is live", async (t) => {
  const texts = await shown(t, { host_error: HOST_ERROR, clients: HERMES, gone: [] });
  assert.deepEqual(texts.filter((text) => H1.includes(text)), []);
  assert.equal(texts[B2.length], "Client");
});

test("the host state stays with a gone client and keeps its log", async (t) => {
  const texts = await shown(t, {
    host_error: HOST_ERROR,
    clients: HERMES,
    gone: [CLIENT],
    call_ring: [call("one")],
  });
  assert.deepEqual(texts.slice(0, B5.length + H1.length + 2), [...B5, ...H1, "Client", "hermes (exited)"]);
  assert.deepEqual(texts.slice(-A1.length - 1), ["ok", ...A1]);
});

test("the stop area needs no live client, and it is the last area", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, gone: [CLIENT], call_ring: [call("one")] });
  const last = doc.body.nodes.at(-1) as FakeElement;
  assert.equal(last.className, "stop-area");
  assert.deepEqual(textsOf(last), A1);
  assert.equal(doc.body.className, "panel", "the body is the column that puts the area at the bottom");
});

const PROMPT_STATES: [string, object, string[]][] = [
  ["host not connected", { host_error: HOST_ERROR }, [...B5, ...H1]],
  ["no client", {}, [...B5, ...NO_CLIENT]],
  ["client connected", { clients: HERMES }, [...B2, "Client"]],
  ["client gone", { clients: HERMES, gone: [CLIENT], tab_sets: { [CLIENT]: [12] } }, [...B5, "Client"]],
];

for (const [name, session, next] of PROMPT_STATES) {
  test(`a prompt renders first in the state ${name}`, async (t) => {
    const texts = await shown(t, { ...session, prompts: { browser: panelPrompt() } });
    assert.deepEqual(texts.slice(0, PROMPT_TEXTS.length + next.length), [...PROMPT_TEXTS, ...next]);
  });
}

test("a prompt for another window does not render", async (t) => {
  const prompts = { browser: panelPrompt({ panel_window_id: OTHER_WINDOW }) };
  assert.deepEqual(await shown(t, { prompts }), [...B5, ...NO_CLIENT, ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
});

test("a window surface prompt renders in no panel", async (t) => {
  const prompts = { browser: panelPrompt({ surface: "window", panel_window_id: undefined }) };
  assert.deepEqual(await shown(t, { prompts }), [...B5, ...NO_CLIENT, ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
});

test("a title with img markup renders as text", async (t) => {
  const markup = (part: string) => `<img src=x onerror=${part}>`;
  const { doc } = await panelWith(t, {
    clients: { [CLIENT]: client(markup("name"), markup("path"), markup("label")) },
    tab_sets: { [CLIENT]: [13] },
    popups: { 13: markup("host") },
    dialog_tabs: { 13: markup("title") },
    prompts: {
      browser: panelPrompt({
        label: markup("prompt-label"),
        profile_directory: markup("directory"),
        waiters: [{ client: CLIENT, client_name: markup("waiter"), client_path: markup("waiter-path") }],
      }),
    },
    call_ring: [
      call("one", { client_name: markup("row"), tool: markup("tool"), site: markup("site") }),
      call("two", { status: "error", code: markup("code") }),
    ],
  });

  assert.equal(allTags(doc.body).includes("img"), false);
  assert.deepEqual(new Set(allTags(doc.body)), new Set([
    "body", "section", "h2", "p", "div", "button", "dl", "dt", "dd", "bdi", "table", "tr", "td", "span",
  ]));
  const texts = textsOf(doc.body);
  assert.ok(texts.includes(markup("name")));
  assert.ok(texts.includes(markup("path")));
  assert.ok(texts.includes(markup("label")));
  assert.ok(texts.includes(markup("row")));
  assert.ok(texts.includes(markup("tool")));
  assert.ok(texts.includes(markup("site")));
  assert.ok(texts.includes(markup("code")));
  assert.ok(texts.includes(markup("waiter-path")));
  assert.ok(texts.includes(markup("host")));
  assert.ok(texts.includes(markup("title")));
  assert.ok(
    texts.includes(
      `Record this browser as ${markup("prompt-label")} (${markup("directory")}) for ${markup("waiter")}?`,
    ),
  );
});

test("the panel repaints on a storage change", async (t) => {
  const { chrome, doc } = await panelWith(t, {});
  assert.deepEqual(textsOf(doc.body), [...B5, ...NO_CLIENT, ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);

  await chrome.storage.session.set({ clients: HERMES });
  await flush();

  assert.ok(find(doc.body, "dd", "hermes"));
});

test("a ring change keeps the prompt buttons, so a press is not lost", async (t) => {
  const { chrome, doc } = await panelWith(t, { prompts: { browser: panelPrompt() } });
  const confirm = find(doc.body, "button", "Confirm");
  assert.ok(confirm);

  await chrome.storage.session.set({ call_ring: [call("one")] });
  await flush();

  assert.equal(rows(doc).length, 1);
  assert.equal(find(doc.body, "button", "Confirm"), confirm);
});

test("a prompt change repaints the prompt", async (t) => {
  const { chrome, doc } = await panelWith(t, { prompts: { browser: panelPrompt() } });

  await chrome.storage.session.set({ prompts: { browser: panelPrompt({ label: "Home" }) } });
  await flush();

  assert.ok(find(doc.body, "p", "Record this browser as Home (Profile 1) for hermes?"));
  await chrome.storage.session.set({ prompts: {} });
  await flush();
  assert.equal(find(doc.body, "button", "Confirm"), undefined);
});

test("a ring change keeps the scroll of the log", async (t) => {
  const { chrome, doc } = await panelWith(t, { call_ring: [call("one")] });
  const logOf = () => findAll(doc.body, "div").find(({ className }) => className === "log");
  logOf()!.scrollTop = 40;

  await chrome.storage.session.set({ call_ring: [call("one"), call("two")] });
  await flush();

  assert.equal(rows(doc).length, 2);
  assert.equal(logOf()!.scrollTop, 40);
});

test("a change outside the panel keys reads nothing", async (t) => {
  const { chrome } = await panelWith(t, {});
  const { reads } = chrome.storage.session;

  await chrome.storage.session.set({ groups: { [CLIENT]: { 1: 7 } } });
  await flush();

  assert.equal(chrome.storage.session.reads, reads);
});

test("a burst of changes ends on the final state", async (t) => {
  const { chrome, doc } = await panelWith(t, {});
  const first = chrome.storage.session.set({ clients: HERMES });
  const second = chrome.storage.session.set({ gone: [CLIENT], tab_sets: { [CLIENT]: [12] } });
  await Promise.all([first, second]);
  await flush();
  assert.deepEqual(textsOf(doc.body), [...B5, "Client", "hermes (exited)", ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
});

test("the panel holds a port that names its window", async (t) => {
  const chrome = fakeChrome();
  const env = await bootWorker(t, { chrome });
  chrome.windows.addNormal(OTHER_WINDOW);
  await openPanel(env, OTHER_WINDOW);
  assert.deepEqual(chrome.pagePorts.map(({ name }) => name), [`lba-panel:${OTHER_WINDOW}`]);
});

test("a getCurrent failure opens no port and shows no prompt", async (t) => {
  const chrome = fakeChrome({
    storage: { session: { clients: HERMES, prompts: { browser: panelPrompt() } } },
  });
  chrome.windows.failNext("getCurrent", "no window");
  const env = bootPage(t, chrome);
  const doc = await openPanel(env);

  assert.deepEqual(chrome.pagePorts, []);
  assert.equal(textsOf(doc.body).includes("Confirm"), false);
  assert.equal(textsOf(doc.body)[B2.length], "Client");
});

test("a disconnect with no worker reads the error and tries again", async (t) => {
  const { chrome } = await panelWith(t, {});
  assert.equal(chrome.pagePorts.length, 1);
  assert.equal(chrome.pagePorts[0].closed, true);

  t.mock.timers.tick(999);
  assert.equal(chrome.pagePorts.length, 1);
  t.mock.timers.tick(1);
  assert.equal(chrome.pagePorts.length, 2);
});

test("the panel reconnects 1 second after a disconnect", async (t) => {
  const env = await bootWorker(t);
  const doc = await openPanel(env);
  env.port.deliver(readFixture("control_bind_prompt.json"));
  await flush();
  assert.equal(env.chrome.windows.createCalls.length, 0);
  assert.ok(find(doc.body, "button", "Confirm"));

  await restart(env);
  assert.deepEqual(env.chrome.pagePorts, []);
  await tick(env, 999);
  assert.deepEqual(env.chrome.pagePorts, []);
  await tick(env, 1);
  assert.equal(env.chrome.pagePorts.length, 1);

  await tick(env, 2_000);
  assert.equal(env.chrome.windows.createCalls.length, 0, "the prompt stays on the panel");
  assert.ok(find(doc.body, "button", "Confirm"));
});

test("C1 an act row shows act and its action in the tool cell, and other rows the tool", async (t) => {
  const { doc } = await panelWith(t, {
    clients: HERMES,
    call_ring: [
      call("nav", { tool: "navigate", site: "127.0.0.1:8765" }),
      call("click", { tool: "act", action: "click", site: "127.0.0.1:8765" }),
      call("typed", { tool: "act", action: "type", site: "", status: "error", code: "use_type_secret" }),
      call("dialog", { tool: "act", action: "dialog", site: "", status: "running", ended_at: null }),
    ],
  });
  assert.deepEqual(rows(doc).map(([, ...rest]) => rest), [
    ["hermes", "act dialog", "", "running"],
    ["hermes", "act type", "", "use_type_secret"],
    ["hermes", "act click", "127.0.0.1:8765", "ok"],
    ["hermes", "navigate", "127.0.0.1:8765", "ok"],
  ]);
});

test("UC42 an act click call shows as act click in the panel, with no args", async (t) => {
  const gate = Promise.withResolvers<{ result: object }>();
  const env = await bootWorker(t, {
    after: ({ dispatch }) => dispatch.registerTool("act", () => gate.promise),
  });
  env.port.deliver(daemonHello({ client_name: "hermes" }));
  await flush();
  await env.mods.store.addTab(CLIENT, 12);
  env.chrome.tabs.state.set(12, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: "http://127.0.0.1:8765/" });
  const doc = await openPanel(env);
  const cells = () => rows(doc).map(([, ...rest]) => rest);

  env.port.deliver(request("r", "act", { tab_id: 12, action: "click", ref: "e17" }));
  await flush();
  assert.deepEqual(cells(), [["hermes", "act click", "", "running"]]);

  gate.resolve({ result: {} });
  await flush();
  assert.equal(responseTo(env.port, "r").ok, true);
  assert.deepEqual(cells(), [["hermes", "act click", "", "ok"]]);
  assert.equal(textsOf(doc.body).join(" ").includes("e17"), false);
});

test("the panel entry boots on document", async (t) => {
  const env = bootPage(t, fakeChrome());
  const { doc } = await openEntry(t, env, "panel");
  assert.deepEqual(textsOf(doc.body), [...B5, ...NO_CLIENT, ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
});

test("T1 a navigate call shows in the panel as running, then ok", async (t) => {
  const gate = Promise.withResolvers<{ result: object }>();
  const env = await bootWorker(t, {
    after: ({ dispatch }) => dispatch.registerTool("navigate", () => gate.promise),
  });
  env.port.deliver(daemonHello({ client_name: "hermes" }));
  await flush();
  const doc = await openPanel(env);
  const fixture = readJson(join(FIXTURES_DIR, "valid", "results", "navigate.json"));
  const site = "127.0.0.1:8765";
  const cells = () => rows(doc).map(([, ...rest]) => rest);

  env.port.deliver(request("r", "navigate", { url: fixture.page.url }));
  await flush();
  assert.deepEqual(cells(), [["hermes", "navigate", site, "running"]]);
  assert.match(rows(doc)[0][0], /^\d\d:\d\d:\d\d$/);

  gate.resolve({ result: fixture });
  await flush();
  assert.equal(responseTo(env.port, "r").ok, true);
  assert.deepEqual(cells(), [["hermes", "navigate", site, "ok"]]);
});

// --- The stop area (#138; spec 17.3, Stop, UI states A1 to A4)

function stopArea(doc: FakeDocument) {
  return doc.body.nodes.at(-1) as FakeElement;
}

function classed(root: FakeElement, tag: string, className: string) {
  return findAll(root, tag).find((element) => element.className === className);
}

test("A1 a running agent shows the wide Stop button, its note, and the shortcut that Chrome gave", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, tab_sets: { [CLIENT]: [12] } });
  const area = stopArea(doc);
  assert.equal(area.className, "stop-area");
  assert.deepEqual(textsOf(area), A1);
  assert.equal(classed(area, "button", "stop")?.textContent, "Stop agent");
});

test("A2 UC40 an empty stop-agent shortcut from commands.getAll shows Shortcut: none and the exact warning with a hidden 16 px icon", async (t) => {
  const chrome = fakeChrome({ storage: { session: { clients: HERMES } } });
  chrome.commands.list[0].shortcut = "";
  const doc = await openPanel(bootPage(t, chrome));

  const area = stopArea(doc);
  assert.deepEqual(textsOf(area), A2);
  const warning = classed(area, "div", "warn")!;
  assert.deepEqual(textsOf(warning), [NO_KEY]);
  const icon = warning.nodes[0] as FakeElement;
  assert.equal(icon.tag, "svg");
  assert.equal(icon.namespaceURI, "http://www.w3.org/2000/svg");
  assert.deepEqual(
    ["aria-hidden", "width", "height", "fill", "stroke"].map((name) => icon.getAttribute(name)),
    ["true", "16", "16", "none", "currentColor"],
  );
});

test("A3 a stopped agent shows the notice with the time of the Stop, the Resume button, and the shortcut that only stops", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, stopped: { at: STARTED } });
  const area = stopArea(doc);
  assert.deepEqual(textsOf(area), A3);
  assert.deepEqual(textsOf(classed(area, "div", "notice")!), A3.slice(0, 3));
  assert.equal(classed(area, "button", "resume")?.textContent, "Resume agent");
  assert.equal(find(area, "button", "Stop agent"), undefined);
});

test("A3 with no key shows Shortcut: none and the warning", async (t) => {
  const chrome = fakeChrome({ storage: { session: { stopped: { at: STARTED } } } });
  chrome.commands.list[0].shortcut = "";
  const doc = await openPanel(bootPage(t, chrome));
  assertLayout(doc, [...A3.slice(0, 4), "Shortcut: none", NO_KEY]);
});

test("A4 the Stop button shows also with no client", async (t) => {
  const { doc } = await panelWith(t, {});
  assert.deepEqual(textsOf(doc.body).slice(-NO_CLIENT.length - NO_SITES.length - ASK_CATEGORIES.length - PAGE_SCRIPTS_OFF.length - A1.length), [...NO_CLIENT, ...NO_SITES, ...ASK_CATEGORIES, ...PAGE_SCRIPTS_OFF, ...A1]);
  assert.ok(classed(stopArea(doc), "button", "stop"));
});

test("the Stop and the Resume button send their message to the worker, and the panel follows the stored state", async (t) => {
  const { chrome, doc } = await panelWith(t, { clients: HERMES });
  const sent: unknown[] = [];
  chrome.runtime.onMessage.addListener((message: unknown) => sent.push(message));

  find(doc.body, "button", "Stop agent")!.click();
  await flush();
  assert.deepEqual(sent, [{ type: "stop_agent" }]);
  assert.deepEqual(textsOf(stopArea(doc)), A1, "the worker owns the state");

  await chrome.storage.session.set({ stopped: { at: STARTED } });
  await flush();
  assert.deepEqual(textsOf(stopArea(doc)), A3);
  find(doc.body, "button", "Resume agent")!.click();
  await flush();
  assert.deepEqual(sent, [{ type: "stop_agent" }, { type: "resume_agent" }]);

  await chrome.storage.session.remove("stopped");
  await flush();
  assert.deepEqual(textsOf(stopArea(doc)), A1);
});

test("the read of the panel open wins over an older stored shortcut, and a later worker read replaces it", async (t) => {
  const { chrome, doc } = await panelWith(t, { clients: HERMES, shortcut: "⌥⇧S" });
  assert.deepEqual(textsOf(stopArea(doc)), A1);

  await chrome.storage.session.set({ shortcut: "" });
  await flush();

  assert.deepEqual(textsOf(stopArea(doc)), A2);
});

test("with no read of its own, the panel shows the stored shortcut", async (t) => {
  const chrome = fakeChrome({ storage: { session: { clients: HERMES, shortcut: "⌥⇧S" } } });
  chrome.commands.failGets = 1;
  const doc = await openPanel(bootPage(t, chrome));
  assert.equal(textsOf(stopArea(doc)).at(-1), "Shortcut: ⌥⇧S");
});

// --- The stop area stays in view (#204; spec 17.3, Stop, decision of 2026-11-20)

function scrollArea(doc: FakeDocument) {
  return doc.body.nodes[0] as FakeElement;
}

function clientBlocks(root: FakeElement) {
  return findAll(root, "dl").filter(({ className }) => className === "block");
}

// The row of a client block whose term is term.
function rowOf(block: FakeElement, term: string) {
  return block.nodes.find((row) => typeof row !== "string" && find(row, "dt", term)) as FakeElement;
}

// The body holds the scroll area, with the other four areas, and then the stop area,
// so no Stop or Resume button is in the part that scrolls.
function assertLayout(doc: FakeDocument, stopTexts: string[]) {
  assert.equal(doc.body.className, "panel");
  assert.deepEqual(doc.body.nodes.map((node) => (node as FakeElement).className), ["scroll-area", "stop-area"]);
  const areas = scrollArea(doc).nodes as FakeElement[];
  assert.equal(areas.length, 4);
  // The log is in its frame, which takes the free height of the scroll area (#224).
  assert.equal(areas[3].className, "log-frame");
  assert.deepEqual(areas[3].nodes.map((node) => (node as FakeElement).className), ["log"]);
  assert.deepEqual(textsOf(stopArea(doc)), stopTexts);
  assert.equal(find(scrollArea(doc), "button", "Stop agent"), undefined);
  assert.equal(find(scrollArea(doc), "button", "Resume agent"), undefined);
}

// As in the G2 run that found #204: many client blocks, most of them exited, and a full
// ring. Each client has calls in the ring, so each exited client shows. Since #225 the
// worker keeps at most 3 exited records, but the panel shows what the keys hold, so these
// tests write more.
function manyClients(blocks: number, exited: number) {
  const ids = Array.from({ length: blocks }, (_, i) => String(1000 + i));
  return {
    clients: Object.fromEntries(ids.map((id, i) => [id, client(`client-${i}`, `/bin/client-${i}`)])),
    gone: ids.slice(0, exited),
    call_ring: Array.from({ length: RING_SIZE }, (_, i) =>
      call(`call-${i}`, { client: ids[i % blocks], client_name: `client-${i % blocks}` }),
    ),
    tab_sets: { [ids[blocks - 1]]: [12] },
    prompts: { browser: panelPrompt() },
  };
}

// The second text of each client block: the name, with " (exited)" for an exited client.
const blockNames = (root: FakeElement) => clientBlocks(root).map((block) => textsOf(block)[1]);

const exitedCount = (root: FakeElement) => blockNames(root).filter((name) => name.endsWith(" (exited)")).length;

// Issue #204 names 6 client blocks with 5 exited, and a full log.
test("#204 with 6 client blocks, 5 exited, a full ring, and a prompt, the stop area is outside the scroll area, in A1 and then A3", async (t) => {
  const { chrome, doc } = await panelWith(t, manyClients(6, 5));
  assertLayout(doc, A1);
  const [promptArea, browserArea, statusArea, logFrame] = scrollArea(doc).nodes as FakeElement[];
  assert.deepEqual(textsOf(promptArea), PROMPT_TEXTS);
  assert.deepEqual(textsOf(browserArea), B2);
  assert.equal(clientBlocks(statusArea).length, 6);
  assert.equal(exitedCount(statusArea), 5);
  assert.equal(findAll(logFrame, "tr").length, RING_SIZE);

  await chrome.storage.session.set({ stopped: { at: STARTED } });
  await flush();

  assertLayout(doc, A3);
});

const LAYOUT_STATES: [string, object, string[]][] = [
  ["A4 no client and no ring", {}, A1],
  ["host not connected", { host_error: HOST_ERROR }, A1],
  ["one client and one call", { clients: HERMES, call_ring: [call("one")] }, A1],
  ["A3 stopped with no client", { stopped: { at: STARTED } }, A3],
];

for (const [name, session, stopTexts] of LAYOUT_STATES) {
  test(`#204 the body holds the scroll area, then the stop area, in the state ${name}`, async (t) => {
    const { doc } = await panelWith(t, session);
    assertLayout(doc, stopTexts);
  });
}

test("#204 a repaint keeps the scroll area and the stop area", async (t) => {
  const session = manyClients(8, 6);
  const { chrome, doc } = await panelWith(t, session);
  const [scroller, stop] = doc.body.nodes;
  const frame = scrollArea(doc).nodes[3] as FakeElement;
  const log = frame.nodes[0];

  const ids = Object.keys(session.clients);
  const last = ids.at(-1)!;
  const running = call("next", {
    client: last,
    client_name: session.clients[last].client_name,
    status: "running",
    ended_at: null,
  });
  await chrome.storage.session.set({
    call_ring: [...session.call_ring.slice(1), running],
    gone: ids.slice(0, 7),
    stopped: { at: STARTED },
  });
  await flush();

  assert.equal(doc.body.nodes[0], scroller);
  assert.equal(doc.body.nodes[1], stop);
  // The log frame and the log scroller stay too, so the log keeps its scroll place (#224).
  assert.equal(scrollArea(doc).nodes[3], frame);
  assert.equal(frame.nodes[0], log);
  assertLayout(doc, A3);
  assert.equal(exitedCount(scrollArea(doc)), 7, "the status repainted");
  assert.equal(rows(doc)[0].at(-1), "running", "the log repainted");
});

// --- Exited clients (#225; spec 17.3, Exited clients, decision of 2026-11-21)

// startClient sends the hello of one client and one call, so that its block shows also
// after its exit.
async function startClient(env: Env, client: string, client_name: string) {
  env.port.deliver(daemonHello({ client, client_name, client_path: `/bin/${client_name}` }));
  env.port.deliver(request(`call-${client}`, "navigate", { url: "https://a.example/" }, { client, v: 99 }));
  await flush();
}

// runClient starts one client, and then sends its client_gone.
async function runClient(env: Env, client: string, client_name: string) {
  await startClient(env, client, client_name);
  env.port.deliver(clientGone(client));
  await flush();
}

test("#225 three starts and exits of one client give one exited entry, the newest, and the log keeps each call", async (t) => {
  const env = await bootWorker(t);
  const doc = await openPanel(env);
  for (const client of ["101", "102", "103"]) await runClient(env, client, "cc4-alpha");

  assert.deepEqual(blockNames(doc.body), ["cc4-alpha (exited)"]);
  assert.deepEqual(Object.keys(env.chrome.storage.session.data.clients), ["103"], "the store keeps one record");
  assert.equal(rows(doc).length, 3);
});

test("#225 five exited clients of five identities give three exited entries, the newest", async (t) => {
  const env = await bootWorker(t);
  const runs = [["101", "one"], ["102", "two"], ["103", "three"], ["104", "four"], ["105", "five"]];
  for (const [client, name] of runs) await runClient(env, client, name);
  const doc = await openPanel(env);

  assert.deepEqual(blockNames(doc.body), ["three (exited)", "four (exited)", "five (exited)"]);
  assert.equal(rows(doc).length, 5);
});

test("#225 a live client stays, also as the oldest start and with an exited client of its identity, next to the three newest exited entries", async (t) => {
  const env = await bootWorker(t);
  await startClient(env, "101", "hermes");
  for (const [client, name] of [["102", "hermes"], ["103", "two"], ["104", "three"], ["105", "four"]]) {
    await runClient(env, client, name);
  }
  const doc = await openPanel(env);

  assert.deepEqual(blockNames(doc.body), ["hermes", "two (exited)", "three (exited)", "four (exited)"]);
  assert.deepEqual(textsOf(rowOf(clientBlocks(doc.body)[0], "Path")), ["Path", "/bin/hermes"], "the live block is whole");
});

// --- The block "Sites" (#252; spec 17.4, Site permission, item 7; plan section 6, board U)

function sitesPanel(t: TestContext, always: string[], session: string[], extra: object = {}) {
  const chrome = fakeChrome({ storage: { local: { site_always: always }, session: { site_session: session, ...extra } } });
  return openPanel(bootPage(t, chrome)).then((doc) => ({ chrome, doc }));
}

test("U1 the block Sites lists always first, then this session, each by name, after the client blocks, with a labeled Remove on each line", async (t) => {
  const { doc } = await sitesPanel(t, ["shop.example", "example.com"], ["localhost:8765", "127.0.0.1:8765"], { clients: HERMES });

  assert.deepEqual(textsOf(blockTitled(doc, "Sites")), [
    "Sites",
    "example.com · always",
    "Remove",
    "shop.example · always",
    "Remove",
    "127.0.0.1:8765 · this session",
    "Remove",
    "localhost:8765 · this session",
    "Remove",
  ]);
  const texts = textsOf(doc.body);
  assert.ok(texts.indexOf("Sites") > texts.indexOf("/bin/hermes"), "after the client block");
  assert.deepEqual(findAll(blockTitled(doc, "Sites"), "button").map((button) => button.getAttribute("aria-label")), [
    "Remove example.com",
    "Remove shop.example",
    "Remove 127.0.0.1:8765",
    "Remove localhost:8765",
  ]);
});

test("U2 with no saved site the block Sites says No saved site., also with no client", async (t) => {
  const { doc } = await sitesPanel(t, [], []);
  assert.deepEqual(textsOf(blockTitled(doc, "Sites")), ["Sites", "No saved site."]);
});

test("a press of Remove sends remove_site with the site of its line, and the panel writes no storage", async (t) => {
  const { chrome, doc } = await sitesPanel(t, ["example.com"], ["127.0.0.1:8765"]);
  const sent: unknown[] = [];
  chrome.runtime.onMessage.addListener((message: unknown) => sent.push(message));
  const writes = [chrome.storage.local.writes, chrome.storage.session.writes];

  for (const button of findAll(blockTitled(doc, "Sites"), "button")) button.click();
  await flush();

  assert.deepEqual(sent, [
    { type: "remove_site", site: "example.com" },
    { type: "remove_site", site: "127.0.0.1:8765" },
  ]);
  assert.deepEqual([chrome.storage.local.writes, chrome.storage.session.writes], writes);
});

test("the block Sites paints again when site_always of the local area or site_session of the session area changes", async (t) => {
  const { chrome, doc } = await sitesPanel(t, ["example.com"], []);

  await chrome.storage.local.set({ site_always: ["a.example", "example.com"] });
  await flush();
  assert.deepEqual(textsOf(blockTitled(doc, "Sites")).filter((text) => text !== "Remove"), ["Sites", "a.example · always", "example.com · always"]);

  await chrome.storage.session.set({ site_session: ["b.example"] });
  await flush();
  assert.deepEqual(textsOf(blockTitled(doc, "Sites")).filter((text) => text !== "Remove"), [
    "Sites",
    "a.example · always",
    "example.com · always",
    "b.example · this session",
  ]);

  await chrome.storage.local.remove("site_always");
  await chrome.storage.session.remove("site_session");
  await flush();
  assert.deepEqual(textsOf(blockTitled(doc, "Sites")), ["Sites", "No saved site."]);
});

// --- The block "LBA program" (plan section 8, board H; #486)

// The states H2 and H3 by the fault text of Chrome: the reason, the step, the command, and the
// anchor of the fault guide. Row K4 of test/investigate/m5/records-m5.md has the texts of Chrome
// 158, and "The native host closed." is the fallback text of native.ts.
const H1_COPY = H1.slice(1, 4); // The reason, the step, and the command of H1.
const H2_COPY = [
  "The LBA program does not accept this extension.",
  "The registration is from another version of LBA. Run this command in Terminal:",
  "lba register",
];
const H3_COPY = [
  "The LBA program stopped.",
  "Run this command in Terminal. It finds the fault and gives the fix:",
  "lba doctor",
];
const FAULT_STATES: [string, string, string[], string][] = [
  ["H2", "Access to the specified native messaging host is forbidden.", H2_COPY, "the-lba-program-does-not-accept-this-extension"],
  ["H3", "Native host has exited.", H3_COPY, "the-lba-program-stopped"],
  ["H3", "Failed to start native messaging host.", H3_COPY, "the-lba-program-stopped"],
  ["H3", "The native host closed.", H3_COPY, "the-lba-program-stopped"],
];

// The texts of the block for a fault text of Chrome. A try that runs has the button "Trying…"
// and no note of the 30 seconds.
function programTexts(copy: string[], chromeText: string, trying = false) {
  const end = trying ? [] : ["LBA tries again every 30 seconds."];
  return ["LBA program", ...copy, trying ? "Trying…" : "Try again", "Open the fault guide", `Chrome says: ${chromeText}`, ...end];
}

// The status area is the third area of the scroll area, after the prompt and "This browser".
function firstStatusBlock(doc: FakeDocument) {
  return (scrollArea(doc).nodes[2] as FakeElement).nodes[0] as FakeElement;
}

// The shape of the block: section.block > h2, p.error, p, p.path, div.buttons > (button, a),
// p.help, and the second p.help only when no try runs. The link opens the fault guide in a new
// tab at the anchor of the fault.
function assertProgram(doc: FakeDocument, texts: string[], anchor: string, trying = false) {
  const block = firstStatusBlock(doc);
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(shape(block), ["h2", "p.error", "p", "p.path", "div.buttons", "p.help", ...(trying ? [] : ["p.help"])]);
  assert.deepEqual(textsOf(block), texts);
  const row = classed(block, "div", "buttons") as FakeElement;
  assert.deepEqual(shape(row), ["button", "a"]);
  const [retry, link] = row.nodes as FakeElement[];
  assert.equal(retry.disabled, trying);
  assert.equal(link.getAttribute("href"), `https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md#${anchor}`);
  assert.equal(link.getAttribute("target"), "_blank");
  assert.equal(link.getAttribute("rel"), "noopener noreferrer");
}

test("H1 the fault text Specified native messaging host not found. with no live client gives the first block of the status area: the title, the reason in a p with the class error, the step, the command in a p with the class path, the button Try again, the link to the fault guide in a new tab, and the two notes in a p with the class help", async (t) => {
  const { doc } = await panelWith(t, { host_error: HOST_ERROR });
  assertProgram(doc, H1, "chrome-cannot-find-the-lba-program");
  assert.deepEqual(programTexts(H1_COPY, HOST_ERROR.message), H1);
});

for (const [state, message, copy, anchor] of FAULT_STATES) {
  test(`${state} the fault text ${message} gives the reason ${copy[0]}, its step, the command ${copy[2]}, and the anchor ${anchor}`, async (t) => {
    const { doc } = await panelWith(t, { host_error: { message, at: 1 } });
    assertProgram(doc, programTexts(copy, message), anchor);
  });
}

test("H4 with trying the button is disabled and reads Trying…, the block has the note of Chrome and no note of the 30 seconds, and the reason, the step, the command, and the anchor are those of the stored fault", async (t) => {
  const { chrome, doc } = await panelWith(t, { host_error: { ...HOST_ERROR, trying: true } });
  assertProgram(doc, programTexts(H1_COPY, HOST_ERROR.message, true), "chrome-cannot-find-the-lba-program", true);

  const exited = FAULT_STATES[1][1];
  await chrome.storage.session.set({ host_error: { message: exited, at: 2, trying: true } });
  await flush();
  assertProgram(doc, programTexts(H3_COPY, exited, true), "the-lba-program-stopped", true);

  // The fault write of the worker has no `trying`, which ends H4.
  await chrome.storage.session.set({ host_error: { message: exited, at: 3 } });
  await flush();
  assertProgram(doc, programTexts(H3_COPY, exited), "the-lba-program-stopped");
});

test("a press of Try again sends {type: host_retry} and the panel writes no storage, and the disabled button of a try sends nothing", async (t) => {
  const page = recordedPage(t, { host_error: HOST_ERROR });
  const doc = await openPanel(page);
  const writes = page.chrome.storage.session.writes;
  find(firstStatusBlock(doc), "button", "Try again")!.click();
  await flush();
  assert.deepEqual(page.sent, [{ type: "host_retry" }]);
  assert.equal(page.chrome.storage.session.writes, writes, "the panel writes no storage");
  assertProgram(doc, H1, "chrome-cannot-find-the-lba-program");

  // The worker owns the state: H4 comes with its write.
  await page.chrome.storage.session.set({ host_error: { ...HOST_ERROR, trying: true } });
  await flush();
  find(firstStatusBlock(doc), "button", "Trying…")!.click();
  await flush();
  assert.deepEqual(page.sent, [{ type: "host_retry" }]);
});

test("with no stored host_error the status area has no block LBA program, with no client and with a live client", async (t) => {
  const { chrome, doc } = await panelWith(t, {});
  const absent = () => {
    assert.equal(blockTitled(doc, "LBA program"), undefined);
    assert.equal(textsOf(doc.body).includes("Try again"), false);
  };
  absent();
  await chrome.storage.session.set({ clients: HERMES });
  await flush();
  assert.equal(firstStatusBlock(doc).tag, "dl", "the client block is the first");
  absent();
});

test("FAULT_GUIDE_URL is the fixed address of the fault guide on main, and FAULT_ANCHORS has the anchor of each state", () => {
  assert.equal(FAULT_GUIDE_URL, "https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md");
  assert.deepEqual(FAULT_ANCHORS, {
    h1: "chrome-cannot-find-the-lba-program",
    h2: "the-lba-program-does-not-accept-this-extension",
    h3: "the-lba-program-stopped",
    v1: "the-lba-program-is-older-than-this-extension",
    v2: "this-extension-is-older-than-the-lba-program",
  });
});

test("a text of Chrome over MATCH_MAX code points is cut in the note, with … after the cut", async (t) => {
  const message = "x".repeat(MATCH_MAX + 50);
  const { doc } = await panelWith(t, { host_error: { message, at: 1 } });
  assertProgram(doc, programTexts(H3_COPY, `${"x".repeat(MATCH_MAX)}…`), "the-lba-program-stopped");
});

// --- The block "LBA program", V1 and V2 (plan section 8, board V; #485)

// The copy of a skew (plan 8.2 with AM68), and the anchor of each state in the fault guide.
const V1_REASON = "The LBA program is older than this extension.";
const V1_STEP = "Run the LBA install command again. Then start your MCP client again.";
const V2_REASON = "This extension is older than the LBA program.";
const V2_STEP =
  "Get the extension of the new LBA release and put it in place of the extension folder. Then press the reload control of LBA on the Extensions page.";
const V2_PATH = "chrome://extensions";
const V2_HELP = 'The reload ends a Stop and each answer "for this session".';
const V_ANCHORS = {
  v1: "the-lba-program-is-older-than-this-extension",
  v2: "this-extension-is-older-than-the-lba-program",
};

// The texts of the block in order: the title, the reason, the two rows, the step, then for V2
// the address of the Extensions page, the link, and the note.
function versionTexts(kind: "v1" | "v2", program: string) {
  const rows = ["Extension", EXTENSION_VERSION, "Program", program];
  if (kind === "v1") return ["LBA program", V1_REASON, ...rows, V1_STEP, "Open the fault guide"];
  return ["LBA program", V2_REASON, ...rows, V2_STEP, V2_PATH, "Open the fault guide", V2_HELP];
}

// One live client whose last daemon hello had protocol_version, and lba_version when given.
function skewed(protocol_version: number, lba_version?: string) {
  const lba = lba_version === undefined ? {} : { lba_version };
  return { [CLIENT]: { ...client("hermes", "/bin/hermes"), protocol_version, ...lba } };
}

// The shape of the block: section.block > h2, p.error, dl > two (div > dt, dd), p, the p.path
// of V2, div.buttons > a, and the p.help of V2. There is no button: a try cannot end a skew.
function assertVersion(doc: FakeDocument, kind: "v1" | "v2", program: string) {
  const block = firstStatusBlock(doc);
  assert.equal(block.tag, "section");
  assert.equal(block.className, "block");
  assert.deepEqual(
    shape(block),
    kind === "v1"
      ? ["h2", "p.error", "dl", "p", "div.buttons"]
      : ["h2", "p.error", "dl", "p", "p.path", "div.buttons", "p.help"],
  );
  const rows = block.nodes[2] as FakeElement;
  assert.deepEqual(shape(rows), ["div", "div"]);
  for (const row of rows.nodes as FakeElement[]) assert.deepEqual(shape(row), ["dt", "dd"]);
  assert.deepEqual(textsOf(block), versionTexts(kind, program));
  const buttons = classed(block, "div", "buttons") as FakeElement;
  assert.deepEqual(shape(buttons), ["a"]);
  assert.deepEqual(findAll(block, "button"), []);
  const [link] = buttons.nodes as FakeElement[];
  assert.equal(link.getAttribute("href"), `https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md#${V_ANCHORS[kind]}`);
  assert.equal(link.getAttribute("target"), "_blank");
  assert.equal(link.getAttribute("rel"), "noopener noreferrer");
  assert.equal(textsOf(doc.body).includes("Try again"), false);
}

test("V1 a live client record with protocol_version one lower and lba_version 0.5.0 gives the first block of the status area, in order: LBA program, the reason, Extension, the manifest version, Program, 0.5.0, the step, and the link Open the fault guide, with no button", async (t) => {
  const { doc } = await panelWith(t, { clients: skewed(PROTOCOL_VERSION - 1, "0.5.0") });
  assertVersion(doc, "v1", "0.5.0");
  assert.deepEqual(versionTexts("v1", "0.5.0"), [
    "LBA program",
    "The LBA program is older than this extension.",
    "Extension",
    EXTENSION_VERSION,
    "Program",
    "0.5.0",
    "Run the LBA install command again. Then start your MCP client again.",
    "Open the fault guide",
  ]);
  // The client block of the skewed client stays as it is.
  assert.deepEqual(textsOf(clientBlocks(doc.body)[0]).slice(0, 2), ["Client", "hermes"]);
});

test("V2 a higher protocol_version gives the reason, the step, p.path chrome://extensions, the link, and the help line after it", async (t) => {
  const { doc } = await panelWith(t, { clients: skewed(PROTOCOL_VERSION + 1, "0.6.0") });
  assertVersion(doc, "v2", "0.6.0");
});

// Spec 17.6, S3: the worker stores the versions of a hello of a later build, also with a field
// that this build does not know.
test("S3: a daemon hello with protocol_version one higher, lba_version 0.6.0, and a field this build does not know gives V2 with 0.6.0 in the row Program", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ protocol_version: PROTOCOL_VERSION + 1, lba_version: "0.6.0", future: true }));
  await flush();
  assertVersion(await openPanel(env), "v2", "0.6.0");
});

test("V paths: a hello one higher gives V2, a hello of the protocol of the extension removes the block, a hello one lower with no lba_version gives V1 with unknown, and client_gone removes the block", async (t) => {
  const env = await bootWorker(t);
  const doc = await openPanel(env);
  const deliver = async (frame: object) => {
    env.port.deliver(frame);
    await flush();
  };
  const absent = () => assert.equal(blockTitled(doc, "LBA program"), undefined);

  await deliver(daemonHello({ protocol_version: PROTOCOL_VERSION + 1, lba_version: "0.6.0" }));
  assertVersion(doc, "v2", "0.6.0");
  await deliver(daemonHello());
  absent();

  const { lba_version: _, ...old } = daemonHello({ protocol_version: PROTOCOL_VERSION - 1 });
  await deliver(old);
  assertVersion(doc, "v1", "unknown");
  await deliver(clientGone());
  absent();
});

test("a record with no lba_version or an empty one shows unknown in the row Program, a gone client with another protocol gives no block, and a live client with the protocol of the extension gives no block", async (t) => {
  const { chrome, doc } = await panelWith(t, { clients: skewed(PROTOCOL_VERSION - 1) });
  const absent = () => assert.equal(blockTitled(doc, "LBA program"), undefined);
  assertVersion(doc, "v1", "unknown");

  await chrome.storage.session.set({ clients: skewed(PROTOCOL_VERSION - 1, "") });
  await flush();
  assertVersion(doc, "v1", "unknown");

  await chrome.storage.session.set({ gone: [CLIENT] });
  await flush();
  absent();

  await chrome.storage.session.set({ gone: [], clients: skewed(PROTOCOL_VERSION, "0.5.0") });
  await flush();
  absent();
});

test("a release over TEXT_MAX code points is cut in the row Program, with … after the cut", async (t) => {
  const release = "9".repeat(TEXT_MAX + 20);
  const { doc } = await panelWith(t, { clients: skewed(PROTOCOL_VERSION + 1, release) });
  assertVersion(doc, "v2", `${"9".repeat(TEXT_MAX)}…`);
});
