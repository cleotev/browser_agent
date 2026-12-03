// The real tab_open, tab_close, and tab_list, driven by the frames that reach the
// worker. A tab starts in `loading` and stays there until a test calls finishLoad.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { tabStripError } from "../dist/cdp_errors.js";
import { CALL_LIMIT_MS, unknownTabError } from "../dist/dispatch.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import {
  answered,
  bootWorker,
  CLIENT,
  clientGone,
  commands,
  type Env,
  errorsLogged,
  eventsNamed,
  finishQuiet,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  groupLost,
  holdEnable,
  holdFirst,
  lostAfterBatch,
  listenerCounts,
  LOAD_READS,
  NO_GROUP,
  openBlank,
  QUIET_PAUSE_MS,
  refused,
  request,
  responseTo,
  retryHasNoResponse,
  sayHello,
  sayLists,
  tabSets,
  TEST_SITES,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { answer, promptOf, records, responded } from "./prompt_kit.ts";
import { TAB_STRIP_TEXT } from "./support.ts";
import { buttons, node, root, rootAt, setTrees, TREE } from "./ax_trees.ts";

const OTHER_CLIENT = "777";
const NAME = "hermes";
const OTHER_NAME = "codex";
const WINDOW_B = 2;
const SLOW_URL = "http://127.0.0.1:8765/slow.html";
const FINAL_URL = "http://127.0.0.1:8765/landed.html";
const TITLE = "LBA slow";
const NEVER_TAB = 5555;
const STRIP_RETRY_MS = 500;

// bootTabs starts a worker with the real tools and a recording `navigate`, the tool
// that the owner check guards here. `sites` is the list site_always (#252); with none,
// bootWorker stores the sites of the M1 and M2.1 tests.
async function bootTabs(t: TestContext, { sites }: { sites?: string[] } = {}) {
  const navigated: number[] = [];
  const env = await bootWorker(t, {
    sites: sites === undefined ? undefined : { always: sites },
    after: ({ dispatch }) => {
      dispatch.registerTool("navigate", async (call: any) => {
        navigated.push(call.args.tab_id);
        return { result: {} };
      });
    },
  });
  await sayHello(env, NAME);
  return { env, chrome: env.chrome, navigated };
}

function send(env: Env, id: string, tool: string, args: object = {}, client = CLIENT) {
  env.port.deliver(request(id, tool, args, { client }));
}

async function call(env: Env, id: string, tool: string, args: object = {}, client = CLIENT) {
  send(env, id, tool, args, client);
  await flush();
  return responseTo(env.port, id);
}

function newestTab({ chrome }: Env) {
  return [...chrome.tabs.state.keys()].at(-1) as number;
}

const captchaEvents = (env: Env) => eventsNamed(env.port, "captcha_detected");

// The session rules at each load of a url through tabs.update.
function rulesAtEachLoad(chrome: Env["chrome"]): any[][] {
  const atLoad: any[][] = [];
  const update = chrome.tabs.update;
  chrome.tabs.update = async (tabId: number, properties: { url?: string }) => {
    if (properties.url !== undefined) atLoad.push(structuredClone(chrome.declarativeNetRequest.rules));
    return update(tabId, properties);
  };
  return atLoad;
}

// startSlow sends a tab_open that stays in the wait, and returns the new tab.
async function startSlow(env: Env, id: string) {
  send(env, id, "tab_open", { url: SLOW_URL });
  await flush();
  assert.equal(answered(env, id), false);
  return newestTab(env);
}

function setWindows(env: Env, windows: { id: number; type?: string; focused?: boolean }[]) {
  env.chrome.windows.list = windows.map(({ id, type = "normal", focused = false }) => ({
    id,
    type,
    focused,
  }));
}

async function listedIds(env: Env, id: string, client = CLIENT): Promise<number[]> {
  const { tabs } = (await call(env, id, "tab_list", {}, client)).result.result;
  return tabs.map((tab: any) => tab.tab_id);
}

// --- Happy and empty input

test("HOP tab_open with only client: tab_id lands in that set and passes the owner check", async (t) => {
  const { env, navigated } = await bootTabs(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);

  const response = await call(env, "open", "tab_open", {}, OTHER_CLIENT);
  const tabId = response.result.tab_id;

  assert.equal(response.client, OTHER_CLIENT);
  assert.deepEqual(tabSets(env)[OTHER_CLIENT], [tabId]);
  assert.equal(CLIENT in tabSets(env), false);

  assert.equal((await call(env, "nav", "navigate", { tab_id: tabId }, OTHER_CLIENT)).ok, true);
  assert.deepEqual(navigated, [tabId]);

  const refusal = await call(env, "nav-other", "navigate", { tab_id: tabId });
  assert.deepEqual(refusal.error, unknownTabError(tabId));
  assert.deepEqual(navigated, [tabId]);
});

test("tab_open with no url opens about:blank in the client group and does not wait", async (t) => {
  const { env, chrome } = await bootTabs(t);

  const { result } = await call(env, "open", "tab_open");

  assert.equal(chrome.tabs.createCalls[0].url, "about:blank");
  assert.deepEqual(result.page, { untrusted: true, url: "about:blank", title: "" });
  const { groupId } = chrome.tabs.state.get(result.tab_id)!;
  assert.equal(chrome.tabGroups.groups.get(groupId)!.title, `agent · ${NAME}`);
});

test("explicit about:blank does not wait", async (t) => {
  const { env } = await bootTabs(t);
  const { ok } = await call(env, "open", "tab_open", { url: "about:blank" });
  assert.equal(ok, true);
});

test("results pass the schema", async (t) => {
  const { env, chrome } = await bootTabs(t);

  const tabId = await startSlow(env, "open");
  await finishQuiet(env, tabId, { title: TITLE });
  validateResult("tab_open", responseTo(env.port, "open").result);

  validateResult("tab_list", (await call(env, "list", "tab_list")).result);
  validateResult("tab_close", (await call(env, "close", "tab_close", { tab_id: tabId })).result);
});

// --- Slow page and races

test("tab_open waits for the slow page and returns the final url and title", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await startSlow(env, "open");

  await finishQuiet(env, tabId, { url: FINAL_URL, title: TITLE });

  const { result } = responseTo(env.port, "open");
  assert.equal(result.tab_id, tabId);
  assert.deepEqual(result.page, { untrusted: true, url: FINAL_URL, title: TITLE });
  assert.deepEqual(result.result, {});
});

test("a complete of about:blank before the update does not end the wait for the url", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const gate = holdFirst(chrome.tabs, "group");
  send(env, "open", "tab_open", { url: SLOW_URL });
  await flush();
  const tabId = newestTab(env);

  chrome.finishLoad(tabId);
  gate.resolve();
  await flush();
  assert.equal(answered(env, "open"), false);
  await finishQuiet(env, tabId, { title: TITLE });

  assert.deepEqual(responseTo(env.port, "open").result.page, { untrusted: true, url: SLOW_URL, title: TITLE });
});

// --- The block lists (#253; spec 17.4, Policy files and block lists, item 9)

test("tab_open writes the session rules with its new tab after the join and before its load", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await sayLists(env, { block: [{ host: "blocked.example", source: "user" }] });
  const atLoad = rulesAtEachLoad(chrome);

  const tabId = await startSlow(env, "open");

  assert.equal(atLoad.length, 1);
  assert.deepEqual(atLoad[0].map(({ condition }: any) => [condition.tabIds, condition.requestDomains]), [
    [[tabId], ["passwords.google.com", "blocked.example"]],
  ]);
  await finishQuiet(env, tabId, { title: TITLE });
  assert.equal(responseTo(env.port, "open").ok, true);
});

test("a blocked load of the tab of a tab_open, as after a redirect, gives site_blocked with the source of the entry, and the tab stays in the set", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await sayLists(env, { block: [{ host: "localhost:9001", source: "user" }] });
  // A page with a widget, so a check after the block answer would start a handover (#257).
  setTrees(chrome, { top: root(node("checkbox", { name: "I'm not a robot" })) });
  const rulesAtLoad = rulesAtEachLoad(chrome);
  const tabId = await startSlow(env, "open");
  assert.equal(rulesAtLoad.length, 1);
  assert.ok(rulesAtLoad[0].length > 0, "the rule rebuild ran before the load");
  assert.ok(rulesAtLoad[0].every(({ condition }: any) => condition.tabIds.includes(tabId)), "its rules hold the new tab");

  // A rule stops the redirect, and the tab shows the blocked URL (J5).
  const target = "http://localhost:9001/m22/plain-a.html";
  chrome.fireBlocked(tabId, target);
  await finishQuiet(env, tabId, { url: target });

  const response = responseTo(env.port, "open");
  assert.deepEqual(response.error, {
    code: "site_blocked",
    message: "This site is blocked (source: user).",
    fix: "Do not open this site. Tell the user that it is blocked.",
    source: "user",
  });
  assert.deepEqual(tabSets(env)[CLIENT], [tabId]);
  // The block answer comes before the quiet wait: no tree read and no CAPTCHA check.
  assert.deepEqual(response.cdp, FIRST_ATTACH);
  assert.equal(commands(chrome).includes(TREE), false);
  assert.deepEqual(captchaEvents(env), []);
});

// --- The declined target (#256; spec 17.4, Protected actions, items 8 and 15 (6); plan D33). The
// step `protected` of the pipeline asks for the url of a tab_open whose key is in
// declined_targets, before the handler, so no tab opens before the answer. The site of the
// target has an answer, so the step `site` passes first.

const DECLINED = "https://shop.example/item/7";

test("UC21 tab_open with a declined target gives declined_target and makes no tab, and after an allow opens it with the grant", async (t) => {
  const { env, chrome } = await bootTabs(t, { sites: [...TEST_SITES, "shop.example"] });
  chrome.storage.session.data.declined_targets = [DECLINED];
  const url = `${DECLINED}?ref=1`;
  const ask = { kind: "protected", rules: ["declined_target"], source: "builtin", site: "shop.example" };

  send(env, "open-1", "tab_open", { url });
  const prompt = promptOf(await responded(env, "open-1"));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...ask });
  assert.deepEqual(chrome.tabs.createCalls, [], "no tab before the answer");
  assert.equal(CLIENT in tabSets(env), false, "no tab in the set of the client");
  assert.deepEqual(
    records(env).map(({ key, show }) => [key, show]),
    [[`protected:${DECLINED}`, { action: "tab_open", target: "shop.example/item/7", target_key: DECLINED }]],
  );

  await answer(env, prompt.id, "allow");
  send(env, "open-2", "tab_open", { url });
  for (let round = 0; round < 50 && chrome.tabs.updateCalls.length === 0; round++) await flush();
  const [{ tabId }] = chrome.tabs.updateCalls;
  assert.deepEqual(chrome.tabs.updateCalls, [{ tabId, url }]);
  await finishQuiet(env, tabId, { url, title: TITLE });

  const ran = responseTo(env.port, "open-2");
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, ask);
  assert.deepEqual(ran.result, { tab_id: tabId, page: { untrusted: true, url, title: TITLE }, result: {} });
  assert.deepEqual(chrome.tabs.createCalls.map(({ url }) => url), ["about:blank"], "one tab, after the allow");
  assert.deepEqual(tabSets(env)[CLIENT], [tabId]);
});

// --- D7 (spec 17.3, Dialogs, item 9): Page is on before the load

test("tab_open with a url opens about:blank, and the attach sends Page.enable before tabs.update loads the url", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const enable = holdEnable(chrome);
  send(env, "open", "tab_open", { url: SLOW_URL });
  await flush();
  const tabId = newestTab(env);

  assert.deepEqual(chrome.tabs.createCalls.map(({ url }) => url), ["about:blank"]);
  assert.deepEqual(chrome.debugger.loggedTabs("attach"), [tabId]);
  assert.deepEqual(chrome.debugger.sentTo().map(({ method }) => method), FIRST_ATTACH);
  assert.deepEqual(chrome.tabs.updateCalls, [], "no load before the reply of Page.enable");
  enable.resolve();
  await flush();
  assert.deepEqual(chrome.tabs.updateCalls, [{ tabId, url: SLOW_URL }]);
  await finishQuiet(env, tabId, { title: TITLE });

  const response = responseTo(env.port, "open");
  assert.equal(response.result.tab_id, tabId);
  assert.deepEqual(response.result.page, { untrusted: true, url: SLOW_URL, title: TITLE });
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, ...LOAD_READS], "the attach sent Page.enable once, then the reads of the quiet wait");
});

test("a Page.enable on about:blank with no reply in the limit does not stop tab_open, and its late reply drops the mark", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const enable = holdEnable(chrome);
  send(env, "open", "tab_open", { url: SLOW_URL });
  await flush();
  const tabId = newestTab(env);

  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  assert.deepEqual(chrome.tabs.updateCalls, [{ tabId, url: SLOW_URL }]);
  assert.equal(env.mods.dialog.isMarked(tabId), true);
  chrome.finishLoad(tabId, { title: TITLE });
  await flush();
  enable.resolve();
  await flush();

  assert.equal(responseTo(env.port, "open").result.tab_id, tabId);
  assert.equal(env.mods.dialog.isMarked(tabId), false);
});

test("a dialog of the load ends the wait: tab_open returns the tab with no tree read and no handover, and the next request gets dialog_open", async (t) => {
  const { env, chrome, navigated } = await bootTabs(t);
  setTrees(chrome, { top: root(node("checkbox", { name: "Verify you are human" })) });
  const tabId = await startSlow(env, "open");
  chrome.tabs.state.set(tabId, { ...chrome.tabs.state.get(tabId)!, url: SLOW_URL }); // The page committed.

  const params = { url: SLOW_URL, message: "LBA-ONLOAD-1", type: "alert", hasBrowserHandler: false };
  chrome.debugger.emit(tabId, "Page.javascriptDialogOpening", params);
  await flush();
  const opened = responseTo(env.port, "open");
  const next = await call(env, "nav", "navigate", { tab_id: tabId, url: FINAL_URL });

  assert.equal(opened.result.tab_id, tabId);
  assert.deepEqual(opened.cdp, FIRST_ATTACH, "no Accessibility.getFullAXTree");
  assert.deepEqual(captchaEvents(env), []);
  assert.deepEqual(next.error, {
    code: "dialog_open",
    message: `A alert dialog is open on tab ${tabId}.`,
    fix: "Call act with action dialog.",
    source: "builtin",
  });
  assert.deepEqual(next.page, { untrusted: true, dialog: { type: "alert", message: "LBA-ONLOAD-1" } });
  assert.deepEqual(navigated, []);
});

test("a failed tabs.update gives cdp_error with fixed text, and the tab stays in the set", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.tabs.failNext("update", "hunter2");

  const { error } = await call(env, "open", "tab_open", { url: SLOW_URL });

  assert.deepEqual(error, refused("the page load"));
  assert.deepEqual(tabSets(env)[CLIENT], [newestTab(env)]);
});

test("pendingUrl is the url while the tab has none", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await startSlow(env, "open");

  const { tabs } = (await call(env, "list", "tab_list")).result.result;

  assert.deepEqual(tabs, [{ tab_id: tabId, page: { untrusted: true, url: SLOW_URL, title: "" } }]);
  chrome.finishLoad(tabId);
  await flush();
});

test("timeout answers once at 30 seconds, the tab stays in the set and in tab_list, and listeners are gone", async (t) => {
  const { env } = await bootTabs(t);
  const baseline = listenerCounts(env);
  const tabId = await startSlow(env, "open");

  await tick(env, CALL_LIMIT_MS - 1);
  assert.equal(answered(env, "open"), false);
  await tick(env, 1);

  assert.equal(responseTo(env.port, "open").error.code, "timeout");
  assert.deepEqual(tabSets(env)[CLIENT], [tabId]);
  assert.deepEqual(await listedIds(env, "list"), [tabId]);
  assert.deepEqual(listenerCounts(env), baseline);
});

test("tab_close during the wait gives tab_open unknown_tab", async (t) => {
  const { env } = await bootTabs(t);
  const tabId = await startSlow(env, "open");

  const closed = await call(env, "close", "tab_close", { tab_id: tabId });

  assert.equal(closed.ok, true);
  assert.deepEqual(responseTo(env.port, "open").error, unknownTabError(tabId));
});

test("client_gone during the wait gives unknown_tab and the tab stays open", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await startSlow(env, "open");

  env.port.deliver(clientGone());
  await flush();
  assert.equal(answered(env, "open"), false);
  chrome.finishLoad(tabId);
  await flush();

  assert.deepEqual(responseTo(env.port, "open").error, unknownTabError(tabId));
  assert.equal(chrome.tabs.closed.has(tabId), false);
  assert.deepEqual(chrome.tabs.removeCalls, []);
});

test("a tab pulled during the wait gives unknown_tab", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const kept = await openBlank(env, "open-1");
  const tabId = await startSlow(env, "open-2");

  chrome.pullTab(tabId);
  await flush();
  chrome.finishLoad(tabId);
  await flush();

  assert.deepEqual(responseTo(env.port, "open-2").error, unknownTabError(tabId));
  assert.deepEqual(tabSets(env)[CLIENT], [kept]);
});

test("the tab gone at the final read gives unknown_tab", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await startSlow(env, "open");

  chrome.tabs.failNext("get", `No tab with id: ${tabId}.`);
  chrome.finishLoad(tabId);
  await flush();

  assert.deepEqual(responseTo(env.port, "open").error, unknownTabError(tabId));
});

test("tab_open with a url: a tab close, then a port close, answers once", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const old = env.port;
  const tabId = await startSlow(env, "open");

  chrome.closeTab(tabId);
  await flush();
  assert.deepEqual(responseTo(old, "open").error, unknownTabError(tabId));

  old.close();
  await flush();
  await retryHasNoResponse(env);
  assert.deepEqual(responseTo(old, "open").error, unknownTabError(tabId));
});

// --- Windows

test("the last window closes with the port open: unknown_tab at once, and tab_open opens a window", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await startSlow(env, "open");

  chrome.closeTab(tabId, { isWindowClosing: true });
  chrome.closeWindow(FIRST_WINDOW);
  await flush();

  assert.deepEqual(responseTo(env.port, "open").error, unknownTabError(tabId));
  assert.equal(env.port.closed, false);
  assert.deepEqual(tabSets(env), {});

  const { result } = await call(env, "open-2", "tab_open");

  assert.deepEqual(chrome.windows.createCalls, [
    { url: "about:blank", focused: false, type: "normal" },
  ]);
  assert.equal(chrome.tabs.createCalls.length, 1); // Only the first tab_open.
  assert.deepEqual(tabSets(env)[CLIENT], [result.tab_id]);
  assert.equal(chrome.tabs.state.get(result.tab_id)!.windowId, chrome.windows.list[0].id);
});

test("no normal window: windows.create is used with focused false and a tab_id returns", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setWindows(env, []);

  const { result } = await call(env, "open", "tab_open");

  assert.deepEqual(chrome.windows.createCalls, [
    { url: "about:blank", focused: false, type: "normal" },
  ]);
  assert.deepEqual(chrome.tabs.createCalls, []);
  assert.deepEqual(tabSets(env)[CLIENT], [result.tab_id]);
  assert.equal(chrome.tabs.state.get(result.tab_id)!.windowId, chrome.windows.list[0].id);
});

test("a popup alone counts as no window", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setWindows(env, [{ id: WINDOW_B, type: "popup", focused: true }]);

  await call(env, "open", "tab_open");

  assert.equal(chrome.windows.createCalls.length, 1);
  assert.deepEqual(chrome.tabs.createCalls, []);
});

test("the window with the client group wins over the focused one", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await openBlank(env, "open-1");
  setWindows(env, [{ id: WINDOW_B, focused: true }, { id: FIRST_WINDOW }]);

  await openBlank(env, "open-2");

  assert.equal(chrome.tabs.createCalls[1].windowId, FIRST_WINDOW);
});

test("focused wins over first", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setWindows(env, [{ id: FIRST_WINDOW }, { id: WINDOW_B, focused: true }]);
  await openBlank(env, "open");
  assert.equal(chrome.tabs.createCalls[0].windowId, WINDOW_B);
});

test("first is used with none focused", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setWindows(env, [{ id: WINDOW_B }, { id: FIRST_WINDOW }]);
  await openBlank(env, "open");
  assert.equal(chrome.tabs.createCalls[0].windowId, WINDOW_B);
});

test("two windows and two clients stay apart", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  setWindows(env, [{ id: FIRST_WINDOW, focused: true }, { id: WINDOW_B }]);
  const first = await openBlank(env, "open-1");
  setWindows(env, [{ id: FIRST_WINDOW }, { id: WINDOW_B, focused: true }]);
  const second = await openBlank(env, "open-2", OTHER_CLIENT);

  const [one, two] = [first, second].map((tabId) => chrome.tabs.state.get(tabId)!);
  assert.deepEqual([one.windowId, two.windowId], [FIRST_WINDOW, WINDOW_B]);
  assert.notEqual(one.groupId, two.groupId);
  assert.deepEqual(env.chrome.storage.session.data.groups, {
    [CLIENT]: { [FIRST_WINDOW]: one.groupId },
    [OTHER_CLIENT]: { [WINDOW_B]: two.groupId },
  });
});

test("tabs.create gets active false and the windowId", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await openBlank(env, "open");
  assert.deepEqual(chrome.tabs.createCalls, [
    { windowId: FIRST_WINDOW, url: "about:blank", active: false },
  ]);
});

// --- Failures

test("tabs.create failure gives cdp_error with fixed text", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.tabs.failNext("create", "hunter2");
  const { error } = await call(env, "open", "tab_open");
  assert.deepEqual(error, refused("the new tab"));
});

test("busy strip retries after 500 ms, then gives the drag error", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.tabs.failNext("create", TAB_STRIP_TEXT);
  chrome.tabs.failNext("create", TAB_STRIP_TEXT);

  send(env, "open", "tab_open");
  await flush();
  assert.equal(answered(env, "open"), false);
  await tick(env, STRIP_RETRY_MS);

  assert.deepEqual(responseTo(env.port, "open").error, tabStripError());
  assert.equal(chrome.tabs.createCalls.length, 2);
});

test("a busy strip that clears lets the retry open the tab", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.tabs.failNext("create", TAB_STRIP_TEXT);

  send(env, "open", "tab_open");
  await flush();
  await tick(env, STRIP_RETRY_MS);

  assert.equal(responseTo(env.port, "open").ok, true);
});

test("windows.getAll failure gives cdp_error", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.windows.failNext("getAll", "hunter2");
  const { error } = await call(env, "open", "tab_open");
  assert.deepEqual(error, refused("the new tab"));
});

test("windows.create failure gives cdp_error", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setWindows(env, []);
  chrome.windows.failNext("create", "hunter2");
  const { error } = await call(env, "open", "tab_open");
  assert.deepEqual(error, refused("the new tab"));
});

test("a window with no tab gives cdp_error", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setWindows(env, []);
  chrome.windows.create = (async () => ({ id: WINDOW_B, tabs: [] })) as any;
  const { error } = await call(env, "open", "tab_open");
  assert.deepEqual(error, refused("the new tab"));
});

test("joinGroup false gives unknown_tab and leaves the tab", async (t) => {
  const { env, chrome } = await bootTabs(t);
  env.port.deliver(clientGone());
  await flush();

  const { error } = await call(env, "open", "tab_open");

  const tabId = newestTab(env);
  assert.deepEqual(error, unknownTabError(tabId));
  assert.equal(chrome.tabs.closed.has(tabId), false);
  assert.deepEqual(tabSets(env), {});
  assert.deepEqual(chrome.tabs.ungroupCalls, [tabId], "a gone client leaves no group");
  assert.equal(chrome.tabs.state.get(tabId)!.groupId, NO_GROUP);
  const titles = [...chrome.tabGroups.groups.values()].map(({ title }) => title);
  assert.equal(titles.includes(`agent · ${NAME}`), false);
});

test("joinGroup throw closes the tab and rethrows", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.tabs.failNext("group", "hunter2");

  const { error } = await call(env, "open", "tab_open");

  assert.deepEqual(error, refused("the tab group change"));
  assert.equal(chrome.tabs.closed.size, 1);
  assert.deepEqual(tabSets(env), {});
});

test("a failed cleanup close keeps the first error", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.tabs.failNext("group", "hunter2");
  chrome.tabs.failNext("remove", "close failed");

  const { error } = await call(env, "open", "tab_open");

  assert.deepEqual(error, refused("the tab group change"));
  assert.equal(chrome.tabs.removeCalls.length, 1);
  assert.equal(errorsLogged().at(-1).message, "close failed");
});

// The join made the group, so Chrome saved it, and the cleanup closes the tab (spec
// 17.1, Tabs and groups, item 9).
test("a join that fails at the title ungroups its new group, and the tab closes", async (t) => {
  const { env, chrome } = await bootTabs(t);
  chrome.tabGroups.failNext("update", "hunter2");

  const { error } = await call(env, "open", "tab_open");

  const [tabId] = chrome.tabs.removeCalls;
  assert.deepEqual(error, refused("the tab group change"));
  assert.deepEqual(chrome.tabs.ungroupCalls, [tabId]);
  assert.equal(chrome.tabs.closed.has(tabId), true);
});

// --- tab_close

test("tab_close closes and removes before the answer", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  // Only the tool can write now, so the check cannot pass on the event's removal.
  chrome.tabs.onRemoved.listeners = [];
  const port = env.port;
  const post = port.postMessage.bind(port);
  let setAtAnswer: unknown;
  port.postMessage = (frame: any) => {
    if (frame.id === "close") setAtAnswer = structuredClone(tabSets(env));
    post(frame);
  };

  const { result } = await call(env, "close", "tab_close", { tab_id: tabId });

  assert.deepEqual(result, { tab_id: tabId, result: { ok: true } });
  assert.equal(chrome.tabs.closed.has(tabId), true);
  assert.deepEqual(setAtAnswer, {});
});

test("tab_close on a tab already gone gives unknown_tab and clears the set", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  chrome.tabs.closed.add(tabId);
  const logged = errorsLogged().length;

  const { error } = await call(env, "close", "tab_close", { tab_id: tabId });

  assert.deepEqual(error, unknownTabError(tabId));
  assert.deepEqual(tabSets(env), {});
  assert.deepEqual(chrome.tabs.ungroupCalls, []);
  assert.equal(errorsLogged().length, logged);
  assert.deepEqual(await lostAfterBatch(env), []);
});

test("tab_close ungroups the last tab of its group before the remove", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  const remove = chrome.tabs.remove;
  let groupAtRemove: number | undefined;
  chrome.tabs.remove = async (id: number) => {
    groupAtRemove = chrome.tabs.state.get(id)?.groupId;
    return remove(id);
  };

  const { result } = await call(env, "close", "tab_close", { tab_id: tabId });

  assert.deepEqual(result, { tab_id: tabId, result: { ok: true } });
  assert.deepEqual(chrome.tabs.ungroupCalls, [tabId]);
  assert.equal(groupAtRemove, NO_GROUP);
});

test("tab_close of a tab with another tab in its group does not ungroup", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const first = await openBlank(env, "open-1");
  const second = await openBlank(env, "open-2");
  const { groupId } = chrome.tabs.state.get(first)!;

  const { result } = await call(env, "close", "tab_close", { tab_id: first });

  assert.deepEqual(result, { tab_id: first, result: { ok: true } });
  assert.deepEqual(chrome.tabs.ungroupCalls, []);
  assert.equal(chrome.tabs.state.get(second)!.groupId, groupId);
  assert.deepEqual(tabSets(env)[CLIENT], [second]);
});

for (const op of ["query", "ungroup"] as const) {
  test(`a failed ${op} is logged and the close goes on`, async (t) => {
    const { env, chrome } = await bootTabs(t);
    const tabId = await openBlank(env, "open");
    chrome.tabs.failNext(op, `${op} failed`);

    const { result } = await call(env, "close", "tab_close", { tab_id: tabId });

    assert.deepEqual(result, { tab_id: tabId, result: { ok: true } });
    assert.equal(errorsLogged().at(-1).message, `${op} failed`);
    assert.equal(chrome.tabs.closed.has(tabId), true);
    assert.deepEqual(tabSets(env), {});
  });
}

// The user moved the tab to a new group of the user's own, and reconcile has not run
// yet, so the tab is still in the set.
test("tab_close of the one tab of a group that is not the client's does not ungroup", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  const userGroup = 999;
  chrome.tabGroups.groups.set(userGroup, { id: userGroup, title: "mine", color: "red", windowId: FIRST_WINDOW });
  chrome.tabs.state.set(tabId, { ...chrome.tabs.state.get(tabId)!, groupId: userGroup });

  const { result } = await call(env, "close", "tab_close", { tab_id: tabId });

  assert.deepEqual(result, { tab_id: tabId, result: { ok: true } });
  assert.deepEqual(chrome.tabs.ungroupCalls, []);
  assert.equal(chrome.tabs.closed.has(tabId), true);
});

test("tab_close on a tab of another client gives unknown_tab and names no other tab", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const foreign = await openBlank(env, "open-other", OTHER_CLIENT);
  const own = await openBlank(env, "open-own");

  const { error } = await call(env, "close", "tab_close", { tab_id: foreign });
  const never = await call(env, "close-never", "tab_close", { tab_id: NEVER_TAB });

  const blank = (id: number, text: string) => text.replaceAll(String(id), "N");
  assert.equal(blank(foreign, error.message), blank(NEVER_TAB, never.error.message));
  assert.deepEqual({ ...error, message: "" }, { ...never.error, message: "" });
  assert.equal(JSON.stringify(error).includes(String(own)), false);
  assert.deepEqual(chrome.tabs.removeCalls, []);
  assert.deepEqual(tabSets(env)[OTHER_CLIENT], [foreign]);
});

test("a queued navigate after a real tab_close gets unknown_tab", async (t) => {
  const { env, navigated } = await bootTabs(t);
  const tabId = await openBlank(env, "open");

  send(env, "close", "tab_close", { tab_id: tabId });
  send(env, "nav", "navigate", { tab_id: tabId });
  await flush();

  assert.equal(responseTo(env.port, "close").ok, true);
  assert.deepEqual(responseTo(env.port, "nav").error, unknownTabError(tabId));
  assert.deepEqual(navigated, []);
});

test("busy strip on remove retries once", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  chrome.tabs.failNext("remove", TAB_STRIP_TEXT);

  send(env, "close", "tab_close", { tab_id: tabId });
  await flush();
  assert.equal(answered(env, "close"), false);
  await tick(env, STRIP_RETRY_MS);

  assert.equal(responseTo(env.port, "close").ok, true);
  assert.equal(chrome.tabs.removeCalls.length, 2);
});

// A drag blocks every change of the tab strip, so it blocks the ungroup too.
test("a drag through both ungroups and both removes gives the drag error and keeps the tab", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  const { groupId } = chrome.tabs.state.get(tabId)!;
  for (const op of ["ungroup", "ungroup", "remove", "remove"] as const) {
    chrome.tabs.failNext(op, TAB_STRIP_TEXT);
  }
  const logged = errorsLogged().length;

  send(env, "close", "tab_close", { tab_id: tabId });
  await flush();
  await tick(env, STRIP_RETRY_MS);
  assert.equal(answered(env, "close"), false);
  await tick(env, STRIP_RETRY_MS);

  assert.deepEqual(responseTo(env.port, "close").error, tabStripError());
  assert.equal(chrome.tabs.state.get(tabId)!.groupId, groupId);
  assert.deepEqual(tabSets(env)[CLIENT], [tabId]);
  assert.equal(errorsLogged().length, logged);

  // The close failed and the tab stays, so a later close by the person is a loss.
  chrome.closeTab(tabId);
  assert.deepEqual(await lostAfterBatch(env), [groupLost([tabId])]);
});

test("an ungroup, then a busy strip on both removes, leaves the tab in no group and no set", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  chrome.tabs.failNext("remove", TAB_STRIP_TEXT);
  chrome.tabs.failNext("remove", TAB_STRIP_TEXT);

  send(env, "close", "tab_close", { tab_id: tabId });
  await flush();
  await tick(env, STRIP_RETRY_MS);

  assert.deepEqual(responseTo(env.port, "close").error, tabStripError());
  assert.equal(chrome.tabs.closed.has(tabId), false);
  assert.equal(chrome.tabs.state.get(tabId)!.groupId, NO_GROUP);
  assert.deepEqual(tabSets(env), {});
  assert.deepEqual(await lostAfterBatch(env), [], "the agent took the tab out");
});

test("tab_close of the last tab of a group gives no group_lost", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");

  const { result } = await call(env, "close", "tab_close", { tab_id: tabId });

  assert.deepEqual(result, { tab_id: tabId, result: { ok: true } });
  assert.deepEqual(chrome.tabs.ungroupCalls, [tabId]);
  assert.deepEqual(await lostAfterBatch(env), []);
});

test("tab_close of one tab of two gives no group_lost, and the person's close of the other gives one", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const first = await openBlank(env, "open-1");
  const second = await openBlank(env, "open-2");

  await call(env, "close", "tab_close", { tab_id: first });
  assert.deepEqual(chrome.tabs.ungroupCalls, []);
  assert.deepEqual(await lostAfterBatch(env), []);

  chrome.closeTab(second);
  assert.deepEqual(await lostAfterBatch(env), [groupLost([second])]);
});

// The ungroup worked, so reconcile takes the tab out after the answer. The mark must
// still be there then.
test("a refused remove after the ungroup gives no group_lost", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tabId = await openBlank(env, "open");
  chrome.tabs.failNext("remove", "refused");
  const gate = Promise.withResolvers<void>();
  const { get, ungroup } = chrome.tabs;
  let armed = false;
  chrome.tabs.ungroup = async (id: number) => {
    await ungroup(id);
    armed = true;
  };
  chrome.tabs.get = async (id: number) => {
    if (armed) {
      armed = false;
      await gate.promise; // The read of reconcile waits for the answer.
    }
    return get(id);
  };

  const { error } = await call(env, "close", "tab_close", { tab_id: tabId });
  assert.deepEqual(error, refused("the tab close"));
  assert.deepEqual(tabSets(env)[CLIENT], [tabId], "reconcile has not run yet");
  gate.resolve();

  assert.deepEqual(await lostAfterBatch(env), []);
  assert.deepEqual(tabSets(env), {});
  assert.equal(chrome.tabs.state.get(tabId)!.groupId, NO_GROUP);
  assert.equal(chrome.tabs.closed.has(tabId), false);
});

// --- tab_list

test("tab_list shows only this client's tabs", async (t) => {
  const { env } = await bootTabs(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const own = await openBlank(env, "open-own");
  const foreign = await openBlank(env, "open-other", OTHER_CLIENT);

  assert.deepEqual(await listedIds(env, "list-own"), [own]);
  assert.deepEqual(await listedIds(env, "list-other", OTHER_CLIENT), [foreign]);
});

test("tab_list with 0 tabs gives an empty list", async (t) => {
  const { env } = await bootTabs(t);
  assert.deepEqual((await call(env, "list", "tab_list")).result, { result: { tabs: [] } });
});

test("tab_list skips a tab whose read fails", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await openBlank(env, "open-1");
  const second = await openBlank(env, "open-2");
  chrome.tabs.failNext("get", "read failed");

  assert.deepEqual(await listedIds(env, "list"), [second]);
  assert.equal(errorsLogged().at(-1).message, "read failed");
});

test("tab_list skips a closed tab and logs nothing", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const first = await openBlank(env, "open-1");
  const second = await openBlank(env, "open-2");
  chrome.tabs.closed.add(first);
  const logged = errorsLogged().length;

  assert.deepEqual(await listedIds(env, "list"), [second]);
  assert.equal(errorsLogged().length, logged);
});

test("tab_open with no url, tab_list, and tab_close send no CDP", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const sent = chrome.debugger.log.length; // The worker start asks for its targets.
  const tabId = await openBlank(env, "open");
  const list = await call(env, "list", "tab_list");
  const close = await call(env, "close", "tab_close", { tab_id: tabId });

  for (const response of [responseTo(env.port, "open"), list, close]) {
    assert.deepEqual(response.cdp, []);
  }
  assert.deepEqual(chrome.debugger.log.slice(sent), []);
});

test("after all tabs close the next real tab_open makes a new group", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const first = await openBlank(env, "open-1");
  const { groupId } = chrome.tabs.state.get(first)!;
  await call(env, "close", "tab_close", { tab_id: first });
  await flush();

  const second = await openBlank(env, "open-2");

  const next = chrome.tabs.state.get(second)!.groupId;
  assert.notEqual(next, NO_GROUP);
  assert.notEqual(next, groupId);
  assert.equal(chrome.tabGroups.groups.get(next)!.title, `agent · ${NAME}`);
});

// --- A replaced tab (D78, A16; spec 17.4, Storage, item 3; #251)

const MODE = { mode: "ask_each", reason: "injection", source: "builtin", surface: "panel" };
const DEFAULT_SAFETY = { state: "agent", mode: null, sticky: [], masked: [] };

test("D78 A16 a replaced tab moves to the new id: its set and its tab_safety entry move, tab_list shows the new id, the old id returns unknown_tab, and a hook gets both ids after the moves", async (t) => {
  const { env, chrome, navigated } = await bootTabs(t);
  const tab = await openBlank(env, "open");
  await env.mods.tabSafety.setMode(tab, MODE);
  const seen: unknown[] = [];
  env.mods.replace.onTabReplaced(async (replace: { added: number; removed: number }) => {
    const owner = await env.mods.store.ownerOf(replace.added);
    const { mode } = await env.mods.tabSafety.safetyOf(replace.added);
    seen.push({ ...replace, owner, mode });
  });

  const added = chrome.discardTab(tab);
  await flush();

  assert.deepEqual(tabSets(env)[CLIENT], [added]);
  assert.deepEqual(chrome.storage.session.data.tab_safety, { [added]: { ...DEFAULT_SAFETY, mode: MODE } });
  assert.deepEqual(await listedIds(env, "list"), [added]);
  const old = await call(env, "nav-old", "navigate", { tab_id: tab });
  assert.deepEqual(old.error, unknownTabError(tab));
  assert.equal((await call(env, "nav-new", "navigate", { tab_id: added })).ok, true);
  assert.deepEqual(navigated, [added]);
  assert.deepEqual(seen, [{ added, removed: tab, owner: CLIENT, mode: MODE }]);
});

// Whether Chrome also fires onRemoved for the old id is not recorded, so the handler must
// be safe either way.
test("D78 a tabs.onRemoved of the old id after a replace changes nothing", async (t) => {
  const { env, chrome } = await bootTabs(t);
  const tab = await openBlank(env, "open");
  await env.mods.tabSafety.setMode(tab, MODE);
  const added = chrome.discardTab(tab);
  await flush();
  const { writes } = chrome.storage.session;

  chrome.tabs.onRemoved.fire(tab, { windowId: FIRST_WINDOW, isWindowClosing: false });
  await flush();

  assert.equal(chrome.storage.session.writes, writes);
  assert.deepEqual(tabSets(env)[CLIENT], [added]);
  assert.deepEqual(chrome.storage.session.data.tab_safety, { [added]: { ...DEFAULT_SAFETY, mode: MODE } });
  assert.deepEqual(await lostAfterBatch(env), []);
});

test("D78 a replace of a tab in no set writes nothing", async (t) => {
  const { env, chrome } = await bootTabs(t);
  await openBlank(env, "open");
  chrome.tabs.state.set(77, { groupId: NO_GROUP, windowId: FIRST_WINDOW });
  const before = structuredClone(chrome.storage.session.data);
  const { writes } = chrome.storage.session;

  const added = chrome.discardTab(77);
  await flush();

  assert.equal(chrome.storage.session.writes, writes);
  assert.deepEqual(chrome.storage.session.data, before);
  assert.equal(await env.mods.store.ownerOf(added), null);
});

// --- The tree read after the load and the CAPTCHA check (#257; spec 17.4, Hand over and
// CAPTCHA, item 6; D62). The daemon sends no quiet_ms on tab_open, so the limit is 1,500 ms.

const RENAME_URL = "http://127.0.0.1:8765/m22/rename.html";
const TURNSTILE_PAGE = "http://127.0.0.1:8765/m22/captcha-turnstile.html?key=3x00000000000000000000FF";

test("CC2-sticky after tab_open with the url of a page with a Buy now button, the stored tree of the tab has that name with no read_page call, and the hook onTreeStored of #255 wrote its sticky id", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setTrees(chrome, { top: rootAt(RENAME_URL, ...buttons("Buy now")) });
  send(env, "open", "tab_open", { url: RENAME_URL });
  await flush();
  const tabId = newestTab(env);
  await finishQuiet(env, tabId, { title: "LBA m22 rename" });

  const response = responseTo(env.port, "open");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, ...LOAD_READS]);
  const table = env.mods.tree.tableOf(tabId);
  assert.deepEqual(table.rows.map(({ role, name }: any) => [role, name]), [["button", "Buy now"]]);
  assert.equal(table.generation, 1, "the first stored tree of the tab");
  await flush();
  assert.deepEqual(chrome.storage.session.data.tab_safety?.[tabId]?.sticky, [{ node: table.rows[0].backendNodeId }]);
});

test("with a tree that changes on each read, the wait after the load of tab_open ends at the default quiet limit of 1,500 ms", async (t) => {
  const { env, chrome } = await bootTabs(t);
  let count = 0;
  setTrees(chrome, { top: () => root(...buttons(...Array.from({ length: ++count }, (_, index) => `B${index}`))) });
  const tabId = await startSlow(env, "open");
  chrome.finishLoad(tabId, { title: TITLE });
  await flush();
  for (let at = QUIET_PAUSE_MS; at < 1_500; at += QUIET_PAUSE_MS) await tick(env, QUIET_PAUSE_MS);
  assert.equal(answered(env, "open"), false);
  await tick(env, QUIET_PAUSE_MS);
  assert.equal(responseTo(env.port, "open").ok, true);
  assert.deepEqual(responseTo(env.port, "open").cdp, [...FIRST_ATTACH, TREE, TREE, TREE, TREE, TREE]);
});

test("UC40 tab_open with the url of a page with a Turnstile widget starts the handover inside the call: one captcha_detected before the answer, and the state user", async (t) => {
  const { env, chrome } = await bootTabs(t);
  setTrees(chrome, { top: rootAt(TURNSTILE_PAGE, node("Iframe", { name: "Widget containing a Cloudflare security challenge" })) });
  const tabId = await startSlow(env, "open");
  await finishQuiet(env, tabId, { title: "LBA m22 captcha-turnstile" });

  const response = responseTo(env.port, "open");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, {});
  assert.deepEqual(captchaEvents(env), [{ v: PROTOCOL_VERSION, type: "event", name: "captcha_detected", client: CLIENT, tab_id: tabId }]);
  assert.ok(env.port.posted.indexOf(captchaEvents(env)[0]) < env.port.posted.indexOf(response), "the event goes out before the answer");
  assert.equal(chrome.storage.session.data.tab_safety[tabId].state, "user");
  assert.equal(commands(chrome).includes("Page.getFrameTree"), false);
});
