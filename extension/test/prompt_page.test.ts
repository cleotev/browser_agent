import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { renderAlert } from "../dist/alert_view.js";
import {
  renderDownloadPrompt,
  renderProtectedPrompt,
  renderSitePrompt,
  renderTabPicker,
} from "../dist/prompt_kinds_view.js";
import { FIT_SETTLE_MS } from "../dist/prompt_size.js";
import { ALERT_VIEWS, PROMPT_VIEWS, promptPainter, renderAlertRecord, renderPrompt } from "../dist/prompt_view.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  bindPrompt,
  bindRecord,
  bindResult,
  bindResults,
  bootPage,
  bootWorker,
  CLIENT,
  clientGone,
  type Env,
  errorsLogged,
  fakeChrome,
  FIRST_WINDOW,
  flush,
  NO_RECEIVER,
  openEntry,
  openPanel,
  openPromptPage,
  PRESS_DELAY_MS,
  promptsOf,
  readFixture,
  recordedPage,
  responseTo,
  tick,
  WAITER,
} from "./fake_chrome.ts";
import { allTags, FakeDocument, type FakeElement, find, findAll, shape, textsOf } from "./fake_dom.ts";

const OTHER_CLIENT = "777";
const RECORD = bindRecord();
const WINDOW_PROMPT = [
  "LBA",
  "Record this browser as Work (Profile 1) for hermes?",
  "/bin/hermes",
  "This records a name. It does not start or stop the agent.",
  "Confirm",
  "Decline",
];
const WITHDRAWN = ["This request ended.", "Close"];

// The page on the fake clock, so a test passes the press delay of plan R8 with pass().
async function pageWith(t: TestContext, session: object) {
  const env = bootPage(t, fakeChrome({ storage: { session } }), true);
  return { ...env, page: await openPromptPage(env) };
}

const pass = (t: TestContext) => t.mock.timers.tick(PRESS_DELAY_MS);

// A worker on the fake clock, for a press after the delay.
const bootTimed = (t: TestContext) => bootWorker(t, { clock: true });

function button(root: FakeElement, text: string) {
  const found = find(root, "button", text);
  assert.ok(found, `no button ${text}`);
  return found;
}

const results = (env: Env) => bindResults(env.port);

async function bound(env: Env) {
  env.port.deliver(bindPrompt("bind"));
  await flush();
  return responseTo(env.port, "bind");
}

test("renders the bind prompt in the window with heading LBA", async (t) => {
  const { page } = await pageWith(t, { prompts: promptsOf(RECORD) });
  assert.deepEqual(textsOf(page.doc.body), [
    "LBA",
    "Record this browser as Work (Profile 1) for hermes?",
    "/bin/hermes",
    "This records a name. It does not start or stop the agent.",
    "Confirm",
    "Decline",
  ]);
});

test("renders withdrawn", async (t) => {
  const { page } = await pageWith(t, {});
  assert.deepEqual(textsOf(page.doc.body), ["This request ended.", "Close"]);
});

test("a record with panel surface renders withdrawn", async (t) => {
  const prompts = promptsOf(bindRecord({ surface: "panel", panel_window_id: 1 }));
  const { page } = await pageWith(t, { prompts });
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);
});

test("the second waiter names the prompt after the first leaves", async (t) => {
  const waiters = [{ client: "777", client_name: "codex", client_path: "/bin/codex" }];
  const { page } = await pageWith(t, { prompts: promptsOf(bindRecord({ waiters })) });
  assert.deepEqual(textsOf(page.doc.body).slice(1, 3), [
    "Record this browser as Work (Profile 1) for codex?",
    "/bin/codex",
  ]);
});

test("the withdrawn page shows a reused prompt on a storage change", async (t) => {
  const { chrome, page } = await pageWith(t, { prompts: {} });
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);

  await chrome.storage.session.set({ prompts: promptsOf(RECORD) });
  await flush();

  assert.deepEqual(textsOf(page.doc.body), WINDOW_PROMPT);
});

test("a removed prompt turns the page withdrawn", async (t) => {
  const { chrome, page } = await pageWith(t, { prompts: promptsOf(RECORD) });

  await chrome.storage.session.set({ prompts: {} });
  await flush();

  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);
});

test("a change to another key reads nothing", async (t) => {
  const { chrome } = await pageWith(t, {});
  const { reads } = chrome.storage.session;
  await chrome.storage.session.set({ call_ring: [] });
  await flush();
  assert.equal(chrome.storage.session.reads, reads);
});

test("markup in a record renders as text", async (t) => {
  const markup = "<img src=x onerror=boom>";
  const waiters = [{ ...WAITER, client_name: markup, client_path: markup }];
  const prompts = promptsOf(bindRecord({ show: { label: markup, profile_directory: markup }, waiters }));
  const { page } = await pageWith(t, { prompts });
  assert.equal(allTags(page.doc.body).includes("img"), false);
  assert.deepEqual(textsOf(page.doc.body).slice(1, 3), [
    `Record this browser as ${markup} (${markup}) for ${markup}?`,
    markup,
  ]);
});

test("Close calls the close callback", async (t) => {
  const { page } = await pageWith(t, {});
  assert.equal(page.closes, 0);
  button(page.doc.body, "Close").click();
  assert.equal(page.closes, 1);
});

test("the window entry boots on document", async (t) => {
  const env = bootPage(t, fakeChrome());
  const page = await openEntry(t, env, "prompt");
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);
  button(page.doc.body, "Close").click();
  assert.equal(page.closes, 1);
});

// The spec 17.4, Prompt page, item 7: 311 px of body and 88 px of furniture give 399.
test("the window entry fits its window to the body of the page", async (t) => {
  const env = bootPage(t, fakeChrome(), true);
  const windowId = 300;
  env.chrome.windows.addPopup(windowId);
  const page = await openEntry(t, env, "prompt");
  assert.deepEqual(page.popup.observed, [page.doc.body]);
  page.doc.body.boxHeight = 311;
  page.popup.bodyResized();
  await tick({ t }, FIT_SETTLE_MS);
  assert.deepEqual(env.chrome.windows.updates.at(-1), { windowId, properties: { height: 399 } });
});

test("Confirm in the panel sends confirmed", async (t) => {
  const env = await bootTimed(t);
  const doc = await openPanel(env);
  await bound(env);
  assert.deepEqual(env.chrome.windows.createCalls, []);
  await tick(env, PRESS_DELAY_MS);

  button(doc.body, "Confirm").click();
  await flush();

  assert.deepEqual(results(env), [bindResult("confirmed")]);
  assert.deepEqual(env.chrome.storage.session.data.prompts, {});
  assert.equal(find(doc.body, "button", "Confirm"), undefined);
});

test("Decline in the panel sends declined", async (t) => {
  const env = await bootTimed(t);
  const doc = await openPanel(env);
  await bound(env);
  await tick(env, PRESS_DELAY_MS);

  button(doc.body, "Decline").click();
  await flush();

  assert.deepEqual(results(env), [bindResult("declined")]);
  assert.equal(find(doc.body, "button", "Decline"), undefined);
});

test("Decline in the window sends declined", async (t) => {
  const env = await bootTimed(t);
  await bound(env);
  const { prompt_window } = env.chrome.storage.session.data;
  const { doc } = await openPromptPage(env);
  await tick(env, PRESS_DELAY_MS);

  button(doc.body, "Decline").click();
  await flush();

  assert.deepEqual(results(env), [bindResult("declined")]);
  assert.equal(env.chrome.windows.has(prompt_window), false);
});

test("a click with no worker keeps the prompt and logs the failure", async (t) => {
  const { page } = await pageWith(t, { prompts: promptsOf(RECORD) });
  pass(t);
  button(page.doc.body, "Confirm").click();
  await flush();
  assert.deepEqual(textsOf(page.doc.body), WINDOW_PROMPT);
  assert.deepEqual(errorsLogged().map(String), [`Error: ${NO_RECEIVER}`]);
});

test("closing the panel moves the prompt, and the window page answers it", async (t) => {
  const env = await bootTimed(t);
  await openPanel(env);
  await bound(env);

  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  const { doc } = await openPromptPage(env);
  assert.deepEqual(textsOf(doc.body), WINDOW_PROMPT);
  await tick(env, PRESS_DELAY_MS);

  button(doc.body, "Confirm").click();
  await flush();

  assert.deepEqual(results(env), [bindResult("confirmed")]);
  assert.deepEqual(env.chrome.storage.session.data.prompts, {});
});

test("client_gone turns an open window page withdrawn, and Close sends nothing", async (t) => {
  const env = await bootWorker(t);
  await bound(env);
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body), WINDOW_PROMPT);

  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(textsOf(page.doc.body), WITHDRAWN);

  button(page.doc.body, "Close").click();
  env.chrome.closeWindow(env.chrome.storage.session.data.prompt_window);
  await flush();
  assert.equal(page.closes, 1);
  assert.deepEqual(results(env), []);
});

test("a withdrawn page shows the next prompt when the window is reused", async (t) => {
  const env = await bootWorker(t);
  await bound(env);
  const page = await openPromptPage(env);
  env.port.deliver(clientGone());
  await flush();

  const args = { client_name: "codex", client_path: "/bin/codex" };
  env.port.deliver(bindPrompt("two", OTHER_CLIENT, args));
  await flush();

  assert.deepEqual(textsOf(page.doc.body).slice(1, 3), [
    "Record this browser as Work (Profile 1) for codex?",
    "/bin/codex",
  ]);
  assert.equal(env.chrome.windows.createCalls.length, 1);
});

test("HOP bind_prompt control to bind_result frame through a Confirm click", async (t) => {
  const env = await bootTimed(t);
  const fixture = readFixture("control_bind_prompt.json");
  const args = {
    browser_id: "browser-hop",
    label: "Hop label",
    profile_directory: "Profile 7",
    client_name: "hop-client",
    client_path: "/opt/hop/client",
  };
  assert.deepEqual(Object.keys(args), Object.keys(fixture.args));

  env.port.deliver({ ...fixture, id: "hop", client: CLIENT, args });
  await flush();
  assert.deepEqual(responseTo(env.port, "hop"), {
    v: PROTOCOL_VERSION,
    type: "response",
    ok: true,
    id: "hop",
    client: CLIENT,
    result: {},
  });

  const { doc } = await openPromptPage(env);
  assert.deepEqual(textsOf(doc.body), [
    "LBA",
    "Record this browser as Hop label (Profile 7) for hop-client?",
    "/opt/hop/client",
    "This records a name. It does not start or stop the agent.",
    "Confirm",
    "Decline",
  ]);

  await tick(env, PRESS_DELAY_MS);
  button(doc.body, "Confirm").click();
  await flush();

  assert.deepEqual(results(env), [bindResult("confirmed", args.browser_id, args.profile_directory)]);
});

// --- The table of views (#249; spec 17.4, Prompt page; plan 7.1, measure 4; R8, R11)

const HERMES = { client_name: "hermes", client_path: "/bin/hermes" };
const CODEX = { client_name: "codex", client_path: "/bin/codex" };
const CODEX_WAITER = { client: OTHER_CLIENT, ...CODEX, call: "hash-2", tab_id: 13 };
const SITE = "127.0.0.1:8765";
const QUEUE = { position: 1, count: 2 };
const PICKER_TABS = [{ tab_id: 12, title: "Inbox", host: "mail.example" }];
const NOOP = { answer() {}, pick() {}, decline() {}, done() {}, clear() {} };

// A stored record of `kind` on the window, with the fields of a site prompt by default.
function kindRecord(kind: string, fields: object = {}) {
  return bindRecord({ id: `prompt-${kind}`, kind, key: `${kind}:x`, site: SITE, ...fields });
}

// #373: the press delay of a shown block holds across a new file name of its download record,
// and starts again for each other change of the record or of its place (R8).
const DOWNLOAD_SHOW = { client_name: "hermes", exited: false, host: SITE, file_name: "download" };
const downloadShown = (show: object = {}, queue: object | null = null) => ({
  record: kindRecord("download", { rules: ["download"], show: { ...DOWNLOAD_SHOW, ...show } }),
  queue,
});

for (const [name, next, held] of [
  ["a new file name keeps the press delay of the block that shows", downloadShown({ file_name: "report-blob.txt" }), true],
  ["exited starts the press delay again", downloadShown({ exited: true }), false],
  ["another place in the queue starts the press delay again", downloadShown({}, QUEUE), false],
] as const) {
  test(`promptPainter: ${name}`, async (t) => {
    const { sent } = recordedPage(t);
    const doc = new FakeDocument();
    const area = doc.createElement("div");
    const paint = promptPainter(doc, area);
    paint(downloadShown());
    t.mock.timers.tick(300);
    paint(next);
    t.mock.timers.tick(PRESS_DELAY_MS - 300);

    button(area, "Allow download").click();
    await flush();
    assert.equal(sent.length, held ? 1 : 0, "a press 500 ms after the first block");
    if (held) return;
    t.mock.timers.tick(300);
    button(area, "Allow download").click();
    await flush();
    assert.equal(sent.length, 1, "a press 500 ms after the new block");
  });
}

const CASES: [string, object, (doc: FakeDocument, queue: object) => FakeElement][] = [
  [
    "bind",
    bindRecord(),
    (doc) => {
      const element = doc.createElement("section");
      for (const text of ["Request 1 of 2", ...WINDOW_PROMPT.slice(1)]) element.append(text);
      return element;
    },
  ],
  [
    "site",
    kindRecord("site", { rules: ["site"], show: { top_site: "example.com" }, waiters: [WAITER, CODEX_WAITER] }),
    (doc, queue) =>
      renderSitePrompt(doc, { ...HERMES, site: SITE, top_site: "example.com", clients: [HERMES, CODEX] }, queue, NOOP),
  ],
  [
    "protected",
    kindRecord("protected", {
      rules: ["pattern", "ask_each"],
      show: { action: "click", name: "Buy now", ask_each_reason: "injection" },
    }),
    (doc, queue) =>
      renderProtectedPrompt(
        doc,
        { ...HERMES, site: SITE, action: "click", name: "Buy now", rules: ["pattern", "ask_each"], source: "builtin", ask_each_reason: "injection" },
        queue,
        NOOP,
      ),
  ],
  [
    "download",
    // A field of show wins over the field of the waiter (the name of an exited client).
    kindRecord("download", { rules: ["download"], show: { client_name: "codex", exited: true, host: "files.example", file_name: "a.txt" } }),
    (doc, queue) => renderDownloadPrompt(doc, { client_name: "codex", exited: true, host: "files.example", file_name: "a.txt" }, queue, NOOP),
  ],
  [
    "tab_add",
    bindRecord({ id: "prompt-tab_add", kind: "tab_add", key: "tab_add:x", rules: ["tab_add"], show: { tabs: PICKER_TABS } }),
    (doc, queue) => renderTabPicker(doc, { ...HERMES, tabs: PICKER_TABS }, queue, NOOP),
  ],
];

test("the table has one entry for each prompt kind and each alert kind", () => {
  assert.deepEqual(Object.keys(PROMPT_VIEWS).toSorted(), ["bind", "download", "protected", "site", "tab_add"]);
  assert.deepEqual(Object.keys(ALERT_VIEWS).toSorted(), ["captcha", "injection", "request"]);
});

for (const [kind, record, expected] of CASES) {
  test(`the entry of ${kind} gives the element of its render function for the record`, () => {
    const doc = new FakeDocument();
    const element = renderPrompt(doc, record, QUEUE);
    const want = expected(doc, QUEUE);
    assert.deepEqual(textsOf(element), textsOf(want));
    if (kind !== "bind") assert.deepEqual(shape(element), shape(want));
  });
}

const HANDOVER = { kind: "captcha", client: CLIENT, host: "shop.example", since: 0, surface: "panel" };
const MODE = { mode: "ask_each", reason: "injection", match: "ignore previous instructions", host: "shop.example", source: "builtin" };
const ALERTS: [string, object, object, string][] = [
  ["captcha", { tab_id: 12, handover: HANDOVER, client_name: "hermes" }, { kind: "captcha", host: "shop.example", client_name: "hermes" }, "panel"],
  [
    "request",
    { tab_id: 12, handover: { ...HANDOVER, kind: "request", reason: "Pick a seat" }, client_name: "hermes" },
    { kind: "request", host: "shop.example", client_name: "hermes", reason: "Pick a seat" },
    "window",
  ],
  ["injection", { tab_id: 12, mode: MODE }, { kind: "injection", host: "shop.example", match: "ignore previous instructions" }, "window"],
];

const texts = (elements: FakeElement[]) => elements.flatMap((element) => textsOf(element));

for (const [kind, record, view, surface] of ALERTS) {
  test(`the entry of the alert ${kind} gives the element of renderAlert for the record`, () => {
    const doc = new FakeDocument();
    assert.deepEqual(texts(renderAlertRecord(doc, record, surface)), texts(renderAlert(doc, view, surface, NOOP)));
  });
}

function mounted(doc: FakeDocument, element: FakeElement | FakeElement[]) {
  doc.body.append(...[element].flat());
  return doc.body;
}

// The views of #250 send no message: pages.test.ts reads their source for sendMessage.
test("a press in each entry sends its page message", (t) => {
  const { sent } = recordedPage(t);
  const doc = new FakeDocument();
  const site = renderPrompt(doc, kindRecord("site", { rules: ["site"] }), null);
  const bind = renderPrompt(doc, bindRecord(), null);
  const guarded = renderPrompt(doc, kindRecord("protected", { rules: ["pattern"], show: { action: "click" } }), null);
  const picker = renderPrompt(doc, bindRecord({ id: "prompt-tab_add", kind: "tab_add", key: "tab_add:x", rules: ["tab_add"], show: { tabs: PICKER_TABS } }), null);
  mounted(doc, picker);
  pass(t);

  find(site, "button", "Allow for this session")!.click();
  find(site, "button", "Decline")!.click();
  find(bind, "button", "Confirm")!.click();
  find(guarded, "button", "Decline")!.click();
  findAll(picker, "input")[0].click();
  find(picker, "button", "Add tab")!.click();
  find(mounted(doc, renderAlertRecord(doc, ALERTS[0][1], "panel")), "button", "Done")!.click();
  find(mounted(doc, renderAlertRecord(doc, ALERTS[2][1], "window")), "button", "Clear")!.click();

  assert.deepEqual(sent, [
    { type: "prompt_answer", id: "prompt-site", answer: "allow", choice: "session" },
    { type: "prompt_answer", id: "prompt-site", answer: "decline" },
    { type: "prompt_answer", id: bindRecord().id, answer: "allow" },
    { type: "prompt_answer", id: "prompt-protected", answer: "decline" },
    { type: "prompt_answer", id: "prompt-tab_add", answer: "allow", pick: 12 },
    { type: "handover_done", tab_id: 12 },
    { type: "mode_clear", tab_id: 12 },
  ]);
});

test("a prompt button takes no press for 500 ms after the build, and Done of an alert has no delay", (t) => {
  const { sent } = recordedPage(t);
  const doc = new FakeDocument();
  const guarded = renderPrompt(doc, kindRecord("protected", { rules: ["pattern"], show: { action: "click" } }), null);
  const alert = mounted(doc, renderAlertRecord(doc, ALERTS[0][1], "panel"));

  find(alert, "button", "Done")!.click();
  t.mock.timers.tick(100);
  find(guarded, "button", "Allow")!.click();
  assert.deepEqual(sent, [{ type: "handover_done", tab_id: 12 }]);

  t.mock.timers.tick(500);
  find(guarded, "button", "Allow")!.click();
  assert.deepEqual(sent.at(-1), { type: "prompt_answer", id: "prompt-protected", answer: "allow" });
});

// Two window records: the newer one comes first in the key order, so only opened_at
// makes the older one the oldest.
const OLDER = kindRecord("protected", { id: "older", key: "protected:older", opened_at: 3, rules: ["pattern"], show: { action: "click" } });
const NEWER = kindRecord("protected", { id: "newer", key: "protected:newer", opened_at: 5, rules: ["pattern"], show: { action: "scroll" } });

test("with two window prompts the window shows the oldest, and the next one after the answer, with a new delay", async (t) => {
  const { chrome, sent } = recordedPage(t, { prompts: promptsOf(NEWER, OLDER) });
  const page = await openPromptPage({ chrome });
  assert.deepEqual(textsOf(page.doc.body).slice(0, 3), ["LBA", "Request 1 of 2", "hermes wants to click on 127.0.0.1:8765."]);

  pass(t);
  button(page.doc.body, "Allow").click();
  assert.deepEqual(sent, [{ type: "prompt_answer", id: "older", answer: "allow" }]);
  await chrome.storage.session.set({ prompts: promptsOf(NEWER) }); // What the worker does.
  await flush();
  assert.deepEqual(textsOf(page.doc.body).slice(0, 2), ["LBA", "hermes wants to scroll on 127.0.0.1:8765."]);

  t.mock.timers.tick(100);
  button(page.doc.body, "Allow").click();
  assert.equal(sent.length, 1, "the next record takes the place with a new delay");
  t.mock.timers.tick(500);
  button(page.doc.body, "Allow").click();
  assert.deepEqual(sent.at(-1), { type: "prompt_answer", id: "newer", answer: "allow" });
});

// Q5w (#404): the window shows the block of a file_upload under the heading, with the file line, and
// a press in the first 500 ms does nothing.
test("Q5w the window shows the file_upload block after the heading LBA, and a press before the delay does nothing", async (t) => {
  const FILE_LINE = "~/Documents/note.txt \u00b7 42 bytes";
  const upload = kindRecord("protected", {
    id: "upload",
    key: "protected:12:file_upload:/Users/u/Documents/note.txt",
    rules: ["file_upload"],
    show: { action: "file_upload", file_name: "note.txt", file_line: FILE_LINE },
  });
  const { chrome, sent } = recordedPage(t, { prompts: promptsOf(upload) });
  const page = await openPromptPage({ chrome });
  assert.deepEqual(textsOf(page.doc.body), [
    "LBA",
    "hermes wants to upload note.txt to 127.0.0.1:8765.",
    "/bin/hermes",
    FILE_LINE,
    "The file leaves this computer.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
  button(page.doc.body, "Decline").click();
  assert.deepEqual(sent, [], "no answer inside the press delay");
  pass(t);
  button(page.doc.body, "Decline").click();
  assert.deepEqual(sent, [{ type: "prompt_answer", id: "upload", answer: "decline" }]);
});

test("a repaint of the window with the same record and place does not start the delay again", async (t) => {
  const { chrome, sent } = recordedPage(t, { prompts: promptsOf(OLDER) });
  const page = await openPromptPage({ chrome });
  t.mock.timers.tick(300);
  // A panel record and a write of the same window record leave the shown record and its
  // count as they are.
  const panel = kindRecord("protected", { id: "panel", key: "protected:panel", surface: "panel", panel_window_id: FIRST_WINDOW });
  await chrome.storage.session.set({ prompts: promptsOf(OLDER, panel) });
  await flush();
  t.mock.timers.tick(300);
  button(page.doc.body, "Allow").click();
  assert.deepEqual(sent, [{ type: "prompt_answer", id: "older", answer: "allow" }]);
});

test("the panel shows its oldest prompt, the next after the answer, and a repaint keeps the delay", async (t) => {
  const onPanel = (record: object) => ({ ...record, surface: "panel", panel_window_id: FIRST_WINDOW });
  const { chrome, sent } = recordedPage(t, { prompts: promptsOf(onPanel(NEWER), onPanel(OLDER)) });
  const doc = await openPanel({ chrome });
  assert.ok(find(doc.body, "p", "Request 1 of 2"));
  assert.ok(find(doc.body, "p", "hermes wants to click on 127.0.0.1:8765."));

  t.mock.timers.tick(300);
  await chrome.storage.session.set({ call_ring: [] }); // A repaint with the same prompt.
  await flush();
  t.mock.timers.tick(300);
  button(doc.body, "Allow").click();
  assert.deepEqual(sent, [{ type: "prompt_answer", id: "older", answer: "allow" }]);

  await chrome.storage.session.set({ prompts: promptsOf(onPanel(NEWER)) });
  await flush();
  assert.equal(find(doc.body, "p", "Request 1 of 2"), undefined);
  assert.ok(find(doc.body, "p", "hermes wants to scroll on 127.0.0.1:8765."));
  t.mock.timers.tick(100);
  button(doc.body, "Allow").click();
  assert.equal(sent.length, 1);
});
