import assert from "node:assert/strict";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import {
  B2,
  B5,
  bootPage,
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  fakeChrome,
  FIRST_WINDOW,
  flush,
  NO_GROUP,
  openEntry,
  openPanel,
  panelWith,
  readFixture,
  request,
  responseTo,
  restart,
  tick,
} from "./fake_chrome.ts";
import { allTags, type FakeDocument, type FakeElement, find, findAll, textsOf } from "./fake_dom.ts";
import { FIXTURES_DIR, readJson } from "./support.ts";

const OTHER_CLIENT = "777";
const OTHER_WINDOW = 2;
const STARTED = new Date(2026, 10, 5, 9, 7, 3).getTime();
const HOST_ERROR = { message: "Specified native messaging host not found.", at: 1 };
const STOP = "To stop: quit the client or quit Chrome. Closing the tab group ends only these tabs.";
const NO_CLIENT = [
  "LBA",
  "No client is connected.",
  "This build has no site permissions. Use test pages.",
];
const PROMPT_TEXTS = [
  "Record this browser as Work (Profile 1) for hermes?",
  "/bin/hermes",
  "This records a name. It does not start or stop the agent.",
  "Confirm",
  "Decline",
];
const HOST_TEXT = "The LBA host is not set up. Run lba register, then restart Chrome.";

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

const panelPrompt = (extra: object = {}) => ({
  label: "Work",
  profile_directory: "Profile 1",
  waiters: [{ client: CLIENT, client_name: "hermes", client_path: "/bin/hermes" }],
  surface: "panel",
  panel_window_id: FIRST_WINDOW,
  ...extra,
});

const HERMES = { [CLIENT]: client("hermes", "/bin/hermes", "Work") };

async function shown(t: TestContext, session: object) {
  return textsOf((await panelWith(t, session)).doc.body);
}

// Each row by cell, because textsOf skips an empty cell.
function rows(doc: FakeDocument) {
  return findAll(doc.body, "tr").map((row) => findAll(row, "td").map((cell) => cell.textContent));
}

test("renders host not connected", async (t) => {
  assert.deepEqual(await shown(t, { host_error: HOST_ERROR }), [...B5, HOST_TEXT]);
});

test("renders no client", async (t) => {
  assert.deepEqual(await shown(t, {}), [...B5, ...NO_CLIENT]);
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
    "09:07:03",
    "hermes",
    "navigate",
    "a.example",
    "ok",
    "To stop: quit the client or quit Chrome. Closing the tab group ends only these tabs.",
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
    STOP,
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
    STOP,
  ]);
  const block = findAll(doc.body, "dl").find((dl) => find(dl, "dt", "Popup") !== undefined)!;
  const rowOf = (term: string) => block.nodes.find((row) => typeof row !== "string" && find(row, "dt", term));
  assert.equal(block.className, "block", "the client block");
  assert.deepEqual(textsOf(rowOf("Popup") as FakeElement), ["Popup", "127.0.0.1:8765"], "one dl > div row");
  assert.equal((rowOf("Popup") as FakeElement).tag, "div");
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
    "09:07:03",
    "hermes",
    "navigate",
    "a.example",
    "ok",
  ]);
});

test("a gone client with a set shows with no call", async (t) => {
  assert.deepEqual(await shown(t, { clients: HERMES, gone: [CLIENT], tab_sets: { [CLIENT]: [12] } }), [
    ...B5,
    "Client",
    "hermes (exited)",
  ]);
});

test("a gone client with no set and no call does not render", async (t) => {
  assert.deepEqual(await shown(t, { clients: HERMES, gone: [CLIENT], tab_sets: { [CLIENT]: [] } }), [
    ...B5,
    ...NO_CLIENT,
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
  assert.equal(find(doc.body, "p", STOP), undefined);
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
  ]);
});

test("renders two clients and each row has the client name", async (t) => {
  const { doc } = await panelWith(t, {
    clients: { [CLIENT]: client("hermes", "/bin/hermes"), [OTHER_CLIENT]: client("codex", "/bin/codex") },
    call_ring: [call("a"), call("b", { client: OTHER_CLIENT, client_name: "codex" })],
  });
  const clientBlocks = findAll(doc.body, "dl").filter(({ className }) => className === "block");
  assert.deepEqual(clientBlocks.map((block) => textsOf(block).slice(0, 4)), [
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

test("an empty ring renders no call log", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, call_ring: [] });
  assert.deepEqual(findAll(doc.body, "table"), []);
});

test("a call with no site renders an empty cell", async (t) => {
  const { doc } = await panelWith(t, { clients: HERMES, call_ring: [call("one", { site: "" })] });
  assert.deepEqual(rows(doc), [["09:07:03", "hermes", "navigate", "", "ok"]]);
});

test("the host state hides when a client is live", async (t) => {
  const texts = await shown(t, { host_error: HOST_ERROR, clients: HERMES, gone: [] });
  assert.equal(texts.includes(HOST_TEXT), false);
  assert.equal(texts[B2.length], "Client");
});

test("the host state stays with a gone client and keeps its log", async (t) => {
  const texts = await shown(t, {
    host_error: HOST_ERROR,
    clients: HERMES,
    gone: [CLIENT],
    call_ring: [call("one")],
  });
  assert.deepEqual(texts.slice(0, B5.length + 3), [...B5, HOST_TEXT, "Client", "hermes (exited)"]);
  assert.equal(texts.at(-1), "ok");
});

test("the stop note needs a live client", async (t) => {
  const texts = await shown(t, { clients: HERMES, gone: [CLIENT], call_ring: [call("one")] });
  assert.equal(texts.includes(STOP), false);
});

const PROMPT_STATES: [string, object, string[]][] = [
  ["host not connected", { host_error: HOST_ERROR }, [...B5, HOST_TEXT]],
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
  assert.deepEqual(await shown(t, { prompts }), [...B5, ...NO_CLIENT]);
});

test("a window surface prompt renders in no panel", async (t) => {
  const prompts = { browser: panelPrompt({ surface: "window", panel_window_id: undefined }) };
  assert.deepEqual(await shown(t, { prompts }), [...B5, ...NO_CLIENT]);
});

test("a title with img markup renders as text", async (t) => {
  const markup = (part: string) => `<img src=x onerror=${part}>`;
  const { doc } = await panelWith(t, {
    clients: { [CLIENT]: client(markup("name"), markup("path"), markup("label")) },
    tab_sets: { [CLIENT]: [13] },
    popups: { 13: markup("host") },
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
    "body", "section", "h2", "p", "div", "button", "dl", "dt", "dd", "table", "tr", "td",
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
  assert.ok(
    texts.includes(
      `Record this browser as ${markup("prompt-label")} (${markup("directory")}) for ${markup("waiter")}?`,
    ),
  );
});

test("the panel repaints on a storage change", async (t) => {
  const { chrome, doc } = await panelWith(t, {});
  assert.deepEqual(textsOf(doc.body), [...B5, ...NO_CLIENT]);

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
  assert.deepEqual(textsOf(doc.body), [...B5, "Client", "hermes (exited)"]);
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
  assert.deepEqual(textsOf(doc.body), [...B5, ...NO_CLIENT]);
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
