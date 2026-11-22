// The kill switch (#138; spec 17.3, Stop, D16, D23 to D25), driven by the fake events of
// its three controls: the Stop button of the panel (runtime.sendMessage), the toolbar
// menu item (contextMenus.onClicked), and the shortcut (commands.onCommand). bootStop
// mocks setTimeout and Date from 0, so an answer that comes with no tick comes in 0 ms
// of the fake clock. act.test.ts has the release of a press and of a drag (UC34).

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { buttons, PAGE_URL, root, setTrees } from "./ax_trees.ts";
import {
  answered,
  bindPrompt,
  bindResult,
  bindResults,
  bootWorker,
  CLIENT,
  type Env,
  errorsLogged,
  fakeChrome,
  FIRST_WINDOW,
  flush,
  holdEnable,
  never,
  NO_GROUP,
  openPanel,
  request,
  responseTo,
  restart,
  sayHello,
  STOP_KEY,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { type FakeDocument, find, findAll, textsOf } from "./fake_dom.ts";

const OTHER = "5151";
const TAB = 12;
const OTHER_TAB = 13;
const STOPPED = {
  code: "stopped",
  message: "The user stopped the agent.",
  fix: "The user stopped the agent. Wait until the user resumes it in the side panel.",
  source: "builtin",
};
// The fix of the mark of a dialog open at a Stop (spec 17.3, Dialogs, item 7, #223).
const MARK_FIX = "Ask the user to answer the dialog in Chrome. The side panel names the tab. Then call again.";
const STOP_COLORS = ["#b3261e", "#ffffff"];
const CHROME_COLORS = [
  [0, 0, 0, 0],
  [0, 0, 0, 0],
];

// bootStop starts a worker on the fake clock with two clients, each with a tab on a
// loopback page.
async function bootStop(t: TestContext, options: Parameters<typeof bootWorker>[1] = {}) {
  const env = await bootWorker(t, { clock: true, ...options });
  await sayHello(env, "hermes");
  await sayHello(env, "codex", OTHER);
  for (const [client, tab] of [
    [CLIENT, TAB],
    [OTHER, OTHER_TAB],
  ] as const) {
    await env.mods.store.addTab(client, tab);
    env.chrome.tabs.state.set(tab, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE_URL, title: "LBA stop" });
  }
  setTrees(env.chrome, { top: root(...buttons("Go")) });
  return env;
}

// A wait_for that waits for text that never comes.
function waitOn(env: Env, id: string, tab: number, client = CLIENT) {
  const args = { tab_id: tab, quiet_ms: 1_500, until: "text", value: "LBA-NEVER" };
  env.port.deliver(request(id, "wait_for", args, { client }));
}

async function pressShortcut(env: Env) {
  env.chrome.commands.press();
  await flush();
}

function detachedEvents(env: Env) {
  return env.port.posted.filter((frame) => frame.type === "event" && frame.name === "debugger_detached");
}

const menuTitle = (env: Env) => env.chrome.contextMenus.items.get("stop-agent")?.title;
const badgeColors = (env: Env) => [env.chrome.action.background, env.chrome.action.textColor];

// The three controls, as the person uses them (spec 17.3, Stop, item 1).
const CONTROLS: [string, (env: Env) => Promise<void>][] = [
  [
    "the Stop button of the panel",
    async (env) => {
      const doc = await openPanel(env);
      find(doc.body, "button", "Stop agent")!.click();
      await flush();
    },
  ],
  [
    "the toolbar menu item",
    async (env) => {
      env.chrome.contextMenus.click();
      await flush();
    },
  ],
  ["the shortcut", pressShortcut],
];

// --- Chain: each control hands on the stopped answers, the key, the detach, and the badge

for (const [name, press] of CONTROLS) {
  test(`HOP ${name} calls stop: the open wait_for of each client ends with stopped at once, every tab is detached, and the key and the STOP badge are set`, async (t) => {
    const env = await bootStop(t);
    waitOn(env, "a", TAB);
    waitOn(env, "b", OTHER_TAB, OTHER);
    await flush();
    assert.deepEqual([...env.chrome.debugger.attached].sort(), [TAB, OTHER_TAB]);
    assert.equal(answered(env, "a"), false);

    await press(env); // The fake clock does not move, so each answer comes in under 50 ms.

    assert.deepEqual(responseTo(env.port, "a").error, STOPPED);
    assert.deepEqual(responseTo(env.port, "b").error, STOPPED, "the call of the other client too");
    assert.equal(env.chrome.debugger.attached.size, 0, "every tab is detached");
    assert.deepEqual(env.chrome.storage.session.data.stopped, { at: 0 });
    assert.equal(env.chrome.action.text, "STOP");
    assert.deepEqual(badgeColors(env), STOP_COLORS);
    assert.equal(menuTitle(env), "Resume agent");
    assert.deepEqual(detachedEvents(env), []);
  });
}

test("a Stop sends no debugger_detached, also when Chrome fires onDetach for the detach", async (t) => {
  const env = await bootStop(t);
  env.chrome.debugger.ownDetachFires = true;
  waitOn(env, "a", TAB);
  await flush();

  await pressShortcut(env);
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);

  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [TAB]);
  assert.deepEqual(detachedEvents(env), []);
});

test("UC34 a Cancel less than 100 ms before a Stop still sends its debugger_detached at the flush, and the detach of Stop sends none", async (t) => {
  const env = await bootStop(t);
  env.chrome.debugger.ownDetachFires = true;
  waitOn(env, "a", TAB);
  waitOn(env, "b", OTHER_TAB, OTHER);
  await flush();

  env.chrome.debugger.lose(TAB, "canceled_by_user"); // The person cancels on one tab.
  await tick(env, env.mods.cdp.DETACH_BATCH_MS - 1);
  await pressShortcut(env);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [OTHER_TAB], "Stop detaches the tab it still had");
  await tick(env, 1);

  assert.deepEqual(detachedEvents(env), [
    { v: 2, type: "event", name: "debugger_detached", client: CLIENT, tab_ids: [TAB], reason: "canceled_by_user" },
  ]);
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);
  assert.equal(detachedEvents(env).length, 1, "one event, and none for the tab of the other client");
});

// --- While stopped (spec 17.3, Stop, items 2 and 3)

test("a tab_open in flight at Stop returns stopped, and while the key is set no request and no direct attach calls chrome.debugger.attach", async (t) => {
  const env = await bootStop(t, { after: ({ dispatch }) => dispatch.registerTool("tab_open", () => never()) });
  env.port.deliver(request("open", "tab_open", {}));
  await flush();
  assert.equal(answered(env, "open"), false);

  await pressShortcut(env);
  assert.deepEqual(responseTo(env.port, "open").error, STOPPED);

  env.port.deliver(request("read", "read_page", { tab_id: TAB, filter: "all" }));
  env.port.deliver(request("again", "tab_open", {}));
  env.port.deliver(request("act", "act", { tab_id: TAB, action: "click", ref: "e1" }));
  env.port.deliver(request("foreign", "read_page", { tab_id: 99, filter: "all" }));
  await flush();
  for (const id of ["read", "again", "act"]) assert.deepEqual(responseTo(env.port, id).error, STOPPED, id);
  assert.equal(responseTo(env.port, "foreign").error.code, "unknown_tab", "the owner check comes first");
  await assert.rejects(env.mods.cdp.attach(CLIENT, TAB), (thrown: any) => thrown.error.code === "stopped");
  assert.deepEqual(env.chrome.debugger.logged("attach"), [], "no attach while stopped");
});

test("while stopped read_page returns stopped with the exact message and fix, browser_status has stopped: true, and tab_list still answers", async (t) => {
  const env = await bootStop(t);
  await pressShortcut(env);

  env.port.deliver(request("read", "read_page", { tab_id: TAB, filter: "all" }));
  env.port.deliver(request("status", "browser_status"));
  env.port.deliver(request("list", "tab_list"));
  await flush();

  const read = responseTo(env.port, "read");
  assert.equal(read.ok, false);
  assert.deepEqual(read.error, STOPPED);
  const status = responseTo(env.port, "status");
  assert.equal(status.ok, true, JSON.stringify(status.error));
  assert.equal(status.result.stopped, true);
  validateResult("browser_status", status.result);
  const list = responseTo(env.port, "list");
  assert.equal(list.ok, true, JSON.stringify(list.error));
});

test("a Stop closes an open bind prompt as a decline, and STOP wins over ? for a prompt that opens while stopped", async (t) => {
  const env = await bootStop(t);
  env.port.deliver(bindPrompt("bind-1"));
  await flush();
  assert.equal(env.chrome.action.text, "?");
  const promptWindow = env.chrome.storage.session.data.prompt_window;
  assert.equal(env.chrome.windows.has(promptWindow), true);

  await pressShortcut(env);

  assert.deepEqual(bindResults(env.port), [bindResult("declined")]);
  assert.deepEqual(env.chrome.storage.session.data.prompts, {});
  assert.equal(env.chrome.windows.has(promptWindow), false, "the prompt window closes");
  assert.equal(env.chrome.action.text, "STOP");

  env.port.deliver(bindPrompt("bind-2"));
  await flush();
  assert.equal(Object.keys(env.chrome.storage.session.data.prompts).length, 1, "a prompt is open");
  assert.equal(env.chrome.action.text, "STOP", "STOP wins over ?");
  assert.deepEqual(badgeColors(env), STOP_COLORS);
});

// --- Resume (spec 17.3, Stop, item 4, D24)

test("the menu item reads Resume agent while stopped, and its press resumes: the key goes, the title is Stop agent again, and read_page attaches again", async (t) => {
  const env = await bootStop(t);
  assert.equal(menuTitle(env), "Stop agent");
  await pressShortcut(env);
  assert.equal(menuTitle(env), "Resume agent");

  env.chrome.contextMenus.click();
  await flush();

  assert.equal("stopped" in env.chrome.storage.session.data, false);
  assert.equal(menuTitle(env), "Stop agent");
  assert.equal(env.chrome.action.text, "ON");
  assert.deepEqual(badgeColors(env), CHROME_COLORS, "the colors of Chrome, as in M1");
  env.port.deliver(request("read", "read_page", { tab_id: TAB, filter: "all" }));
  env.port.deliver(request("status", "browser_status"));
  await flush();
  const read = responseTo(env.port, "read");
  assert.equal(read.ok, true, JSON.stringify(read.error));
  assert.deepEqual(env.chrome.debugger.loggedTabs("attach"), [TAB], "the next call attaches again");
  assert.equal("stopped" in responseTo(env.port, "status").result, false);
});

test("the shortcut only stops: a second press keeps the time of the Stop, and the Resume button of the panel resumes", async (t) => {
  const env = await bootStop(t);
  const doc = await openPanel(env);
  await pressShortcut(env);
  assert.ok(find(doc.body, "p", "The agent is stopped."), "A3");
  await tick(env, 5_000);

  await pressShortcut(env);

  assert.deepEqual(env.chrome.storage.session.data.stopped, { at: 0 });
  assert.equal(menuTitle(env), "Resume agent");
  assert.equal(find(doc.body, "button", "Stop agent"), undefined);

  find(doc.body, "button", "Resume agent")!.click();
  await flush();

  assert.equal("stopped" in env.chrome.storage.session.data, false);
  assert.ok(find(doc.body, "button", "Stop agent"), "A1 again");
  assert.equal(menuTitle(env), "Stop agent");
});

// --- The worker start (spec 17.3, Stop, items 1 and 7)

test("each worker start makes the menu item again with the title of the stored state, and stores the shortcut", async (t) => {
  const env = await bootStop(t);
  const { contextMenus } = env.chrome;
  assert.deepEqual([...contextMenus.items], [["stop-agent", { title: "Stop agent", contexts: ["action"] }]]);
  assert.deepEqual(contextMenus.log, ["removeAll", "create"]);
  assert.equal(env.chrome.storage.session.data.shortcut, STOP_KEY);

  await pressShortcut(env);
  await restart(env);

  assert.deepEqual([...contextMenus.items], [["stop-agent", { title: "Resume agent", contexts: ["action"] }]]);
  assert.deepEqual(contextMenus.log.slice(-2), ["removeAll", "create"]);
  assert.deepEqual(errorsLogged().filter((logged: unknown) => String(logged).includes("duplicate")), []);
  assert.equal(env.chrome.action.text, "STOP", "a new worker paints the stored stop");
  env.port.deliver(request("open", "tab_open", {}));
  await flush();
  assert.deepEqual(responseTo(env.port, "open").error, STOPPED, "the stop outlives the worker");
});

test("UC40 a stop-agent command with no key is stored as an empty shortcut at the worker start", async (t) => {
  const chrome = fakeChrome();
  chrome.commands.list[0].shortcut = "";
  await bootWorker(t, { chrome });
  assert.equal(chrome.storage.session.data.shortcut, "");
});

test("another menu item and another command do nothing", async (t) => {
  const env = await bootStop(t);
  env.chrome.contextMenus.click("other");
  env.chrome.commands.press("_execute_action");
  await env.chrome.runtime.sendMessage({ type: "stop" });
  await flush();
  assert.equal("stopped" in env.chrome.storage.session.data, false);
  assert.equal(env.chrome.action.text, "ON");
});

// --- A dialog open at a Stop (#163; spec 17.3, Dialogs, item 7)

test("a dialog open at a Stop: no request attaches while stopped, and after Resume each request gets dialog_open with the fix of the mark until Page.enable answers", async (t) => {
  const env = await bootStop(t);
  const read = (id: string) => env.port.deliver(request(id, "read_page", { tab_id: TAB, filter: "all" }));
  read("before");
  await flush();
  assert.equal(responseTo(env.port, "before").ok, true);
  const opening = { url: PAGE_URL, message: "Sure?", type: "confirm", hasBrowserHandler: false };
  env.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", opening);
  await flush();

  await pressShortcut(env);
  read("stopped");
  await flush();
  assert.deepEqual(responseTo(env.port, "stopped").error, STOPPED);
  assert.deepEqual(env.mods.dialog.dialogMark(TAB), { type: "confirm", message: "Sure?" });
  assert.deepEqual(env.chrome.debugger.loggedTabs("attach"), [TAB], "no attach while stopped");

  env.chrome.contextMenus.click(); // Resume.
  await flush();
  const enable = holdEnable(env.chrome); // Chrome does not report the dialog (I2).
  read("resumed");
  await flush();
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  const resumed = responseTo(env.port, "resumed");
  assert.deepEqual(resumed.error, {
    code: "dialog_open",
    message: `A confirm dialog is open on tab ${TAB}.`,
    fix: MARK_FIX,
    source: "builtin",
  });
  assert.deepEqual(resumed.page, { untrusted: true, dialog: { type: "confirm", message: "Sure?" } });

  enable.resolve(); // The person answered the dialog.
  await flush();
  read("after");
  await flush();
  assert.equal(responseTo(env.port, "after").ok, true);
  assert.equal(env.mods.dialog.dialogMark(TAB), null);
});

// The block of a client in the side panel, by the name of the client.
function blockOf(doc: FakeDocument, name: string) {
  return findAll(doc.body, "dl").find((dl) => dl.className === "block" && find(dl, "dd", name) !== undefined)!;
}

test("#223 a dialog open at a Stop: the block of its client names the tab in a Dialog open row from the Stop until Page.enable answers, and the block of the other client has none", async (t) => {
  const env = await bootStop(t);
  const doc = await openPanel(env);
  const read = (id: string) => env.port.deliver(request(id, "read_page", { tab_id: TAB, filter: "all" }));
  read("before");
  await flush();
  const opening = { url: PAGE_URL, message: "Sure?", type: "confirm", hasBrowserHandler: false };
  env.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", opening);
  await flush();
  assert.equal(find(doc.body, "dt", "Dialog open"), undefined, "act dialog answers an open dialog, so it has no row");

  await pressShortcut(env);
  assert.deepEqual(textsOf(blockOf(doc, "hermes")).slice(-2), ["Dialog open", "LBA stop"]);
  assert.equal(find(blockOf(doc, "codex"), "dt", "Dialog open"), undefined);

  env.chrome.contextMenus.click(); // Resume.
  await flush();
  const enable = holdEnable(env.chrome);
  read("resumed");
  await flush();
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  assert.equal(responseTo(env.port, "resumed").error.fix, MARK_FIX);
  assert.ok(find(blockOf(doc, "hermes"), "dt", "Dialog open"), "the row stays with the mark");

  enable.resolve(); // The person answered the dialog.
  await flush();
  assert.equal(find(doc.body, "dt", "Dialog open"), undefined);
  read("after");
  await flush();
  assert.equal(responseTo(env.port, "after").ok, true);
});
