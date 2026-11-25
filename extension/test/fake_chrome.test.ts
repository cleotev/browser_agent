// The fake holds the Chromium facts that the group and tab tests stand on, so these
// tests pin its event orders, its storage events, and its tab and window calls.

import assert from "node:assert/strict";
import { test } from "node:test";
import {
  bootWorker,
  CLIENT,
  SESSION_GONE_TEXT,
  connectPanel,
  EXTENSION_ORIGIN,
  fakeChrome,
  flush,
  groupedTabOpen,
  NO_GROUP,
  NO_RECEIVER,
  POPUP_URL,
  request,
  responseTo,
  restart,
  tick,
  EXTENSION_NAME,
  FIRST_WINDOW,
} from "./fake_chrome.ts";
import { allTags, FakeDocument, find, findAll, textsOf, typeInto } from "./fake_dom.ts";
import { chromeFailure, TAB_STRIP_TEXT } from "./support.ts";

const WINDOW_A = FIRST_WINDOW;
const WINDOW_B = 2;
const GROUP = 7;
const TAB = 12;
const OTHER_TAB = 13;

test("bootWorker gives crypto.subtle a digest with the same bytes that ends with no pass of the loop", async (t) => {
  const data = new TextEncoder().encode('{"tool":"read_page","args":{}}');
  const real = new Uint8Array(await crypto.subtle.digest("SHA-256", data));
  await bootWorker(t);

  let bytes: Uint8Array | undefined;
  crypto.subtle.digest("SHA-256", data).then((digest) => (bytes = new Uint8Array(digest)));
  for (let turn = 0; turn < 8; turn++) await null; // Microtasks only: a thread cannot end here.

  assert.deepEqual(bytes, real);
});

// A group with the tabs in window A, and a journal of the events that fire.
function stripWith(...tabIds: number[]) {
  const chrome = fakeChrome();
  const { tabs, tabGroups } = chrome;
  tabGroups.groups.set(GROUP, { id: GROUP, title: "agent", color: "blue", windowId: WINDOW_A });
  for (const tabId of tabIds) tabs.state.set(tabId, { groupId: GROUP, windowId: WINDOW_A });

  const journal: string[] = [];
  const note = (name: string, event: any, show: (...args: any[]) => string) =>
    event.addListener((...args: any[]) => journal.push(`${name} ${show(...args)}`));
  const groupId = (group: { id: number }) => `${group.id}`;
  const updated = (tabId: number, info: { groupId: number }) => `${tabId} ${info.groupId}`;
  note("group.removed", tabGroups.onRemoved, groupId);
  note("group.created", tabGroups.onCreated, groupId);
  note("group.updated", tabGroups.onUpdated, groupId);
  note("tab.updated", tabs.onUpdated, updated);
  note("tab.detached", tabs.onDetached, String);
  note("tab.attached", tabs.onAttached, String);
  note("tab.removed", tabs.onRemoved, String);
  return { chrome, journal };
}

const MOVE_REMOVED = `group.removed ${GROUP}`;
const moveDetach = (payload: number) => [
  `tab.updated ${TAB} ${payload}`,
  `tab.detached ${TAB}`,
  `tab.updated ${OTHER_TAB} ${payload}`,
  `tab.detached ${OTHER_TAB}`,
];
const MOVE_ATTACH = [
  `tab.attached ${TAB}`,
  `tab.updated ${TAB} ${GROUP}`,
  `tab.attached ${OTHER_TAB}`,
  `tab.updated ${OTHER_TAB} ${GROUP}`,
];
const MOVE_END = [`group.created ${GROUP}`, `group.updated ${GROUP}`];

const MOVES: [string, object, string[]][] = [
  ["source order", {}, [MOVE_REMOVED, ...moveDetach(NO_GROUP), ...MOVE_ATTACH, ...MOVE_END]],
  ["payload G", { payload: GROUP }, [MOVE_REMOVED, ...moveDetach(GROUP), ...MOVE_ATTACH, ...MOVE_END]],
  ["no onRemoved", { order: "no-removed" }, [...moveDetach(NO_GROUP), ...MOVE_ATTACH, ...MOVE_END]],
  [
    "onRemoved after the updates",
    { order: "removed-last" },
    [...moveDetach(NO_GROUP), ...MOVE_ATTACH, MOVE_REMOVED, ...MOVE_END],
  ],
];

for (const [name, options, want] of MOVES) {
  test(`moveGroup replays ${name} and fires no tabs.onRemoved`, async () => {
    const { chrome, journal } = stripWith(TAB, OTHER_TAB);
    await chrome.moveGroup(GROUP, WINDOW_B, options);
    assert.deepEqual(journal, want);
    assert.deepEqual(await chrome.tabs.get(TAB), { id: TAB, groupId: GROUP, windowId: WINDOW_B });
    assert.equal((await chrome.tabGroups.get(GROUP)).windowId, WINDOW_B);
  });
}

test("moveGroup has the new truth before the first event", async () => {
  const { chrome } = stripWith(TAB);
  const seen: number[] = [];
  chrome.tabGroups.onRemoved.addListener(() => seen.push(chrome.tabs.state.get(TAB)!.windowId));
  await chrome.moveGroup(GROUP, WINDOW_B);
  assert.deepEqual(seen, [WINDOW_B]);
});

test("pullTab shows -1 first and the group stays for the other tab", async () => {
  const { chrome, journal } = stripWith(TAB, OTHER_TAB);
  chrome.pullTab(TAB, WINDOW_B);
  assert.deepEqual(journal, [`tab.updated ${TAB} ${NO_GROUP}`, `tab.detached ${TAB}`, `tab.attached ${TAB}`]);
  assert.deepEqual(await chrome.tabs.get(TAB), { id: TAB, groupId: NO_GROUP, windowId: WINDOW_B });
  assert.equal((await chrome.tabs.get(OTHER_TAB)).groupId, GROUP);
  assert.equal(chrome.tabGroups.groups.has(GROUP), true);
});

test("pullTab refuses a one-tab group, because that moves whole", () => {
  const { chrome } = stripWith(TAB);
  assert.throws(() => chrome.pullTab(TAB), /use moveGroup/);
});

test("closeTab of the last tab shows -1, then the group, then the tab", async () => {
  const { chrome, journal } = stripWith(TAB);
  chrome.closeTab(TAB);
  assert.deepEqual(journal, [`tab.updated ${TAB} ${NO_GROUP}`, `group.removed ${GROUP}`, `tab.removed ${TAB}`]);
  assert.equal(chrome.tabGroups.groups.has(GROUP), false);
  await assert.rejects(chrome.tabs.get(TAB), /No tab with id: 12\./);
});

test("closeTab of one of two tabs keeps the group", () => {
  const { chrome, journal } = stripWith(TAB, OTHER_TAB);
  chrome.closeTab(TAB);
  assert.deepEqual(journal, [`tab.updated ${TAB} ${NO_GROUP}`, `tab.removed ${TAB}`]);
  assert.equal(chrome.tabGroups.groups.has(GROUP), true);
});

test("closeTab of a tab in no group fires only tabs.onRemoved", () => {
  const { chrome, journal } = stripWith();
  chrome.closeTab(TAB);
  assert.deepEqual(journal, [`tab.removed ${TAB}`]);
});

test("tabs.ungroup of the last tab shows -1, then the group, and the tab stays", async () => {
  const { chrome, journal } = stripWith(TAB);
  await chrome.tabs.ungroup(TAB);
  assert.deepEqual(journal, [`tab.updated ${TAB} ${NO_GROUP}`, `group.removed ${GROUP}`]);
  assert.deepEqual(await chrome.tabs.get(TAB), { id: TAB, groupId: NO_GROUP, windowId: WINDOW_A });
  assert.deepEqual(chrome.tabs.ungroupCalls, [TAB]);
});

test("tabs.ungroup of one of two tabs keeps the group, and one in no group does nothing", async () => {
  const { chrome, journal } = stripWith(TAB, OTHER_TAB);
  await chrome.tabs.ungroup(TAB);
  await chrome.tabs.ungroup(TAB);
  assert.deepEqual(journal, [`tab.updated ${TAB} ${NO_GROUP}`]);
  assert.deepEqual(await chrome.tabs.query({ groupId: GROUP }), [
    { id: OTHER_TAB, groupId: GROUP, windowId: WINDOW_A },
  ]);
});

test("tabs.ungroup and tabs.query reject a closed tab and failNext", async () => {
  const { chrome } = stripWith(TAB);
  const { tabs } = chrome;
  tabs.failNext("ungroup", TAB_STRIP_TEXT);
  await assert.rejects(tabs.ungroup(TAB), new Error(TAB_STRIP_TEXT));
  tabs.failNext("query", "refused");
  await assert.rejects(tabs.query({ groupId: GROUP }), /refused/);
  tabs.closed.add(OTHER_TAB);
  await assert.rejects(tabs.ungroup(OTHER_TAB), /No tab with id: 13\./);
  assert.equal(tabs.state.get(TAB)?.groupId, GROUP);
});

test("tabs.query with windowType and pinned gives the unpinned tabs of the windows of that type, window by window", async () => {
  const chrome = fakeChrome();
  const { tabs, windows } = chrome;
  windows.addNormal(WINDOW_B);
  windows.list.push({ id: 3, type: "popup", focused: false });
  tabs.state.set(20, { groupId: NO_GROUP, windowId: WINDOW_B });
  tabs.state.set(21, { groupId: NO_GROUP, windowId: WINDOW_A, pinned: true });
  tabs.state.set(22, { groupId: NO_GROUP, windowId: 3 });
  tabs.state.set(23, { groupId: GROUP, windowId: WINDOW_A });

  const listed = await tabs.query({ windowType: "normal", pinned: false });
  assert.deepEqual(listed, [
    { id: 23, groupId: GROUP, windowId: WINDOW_A, pinned: false },
    { id: 20, groupId: NO_GROUP, windowId: WINDOW_B, pinned: false },
  ]);
  assert.deepEqual((await tabs.query({ windowType: "normal", pinned: true })).map(({ id }) => id), [21]);
  assert.deepEqual((await tabs.query({ windowType: "popup", pinned: false })).map(({ id }) => id), [22]);
  await assert.rejects(tabs.query({ windowType: "normal" } as any), { name: "AssertionError" });
});

test("tabs.get defaults to no group in the first window", async () => {
  assert.deepEqual(await fakeChrome().tabs.get(TAB), { id: TAB, groupId: NO_GROUP, windowId: WINDOW_A });
});

// The events of a new tab (I10): onCreated with the opener, and the navigation target.
function openJournal() {
  const chrome = fakeChrome();
  const journal: string[] = [];
  chrome.tabs.onCreated.addListener((tab: any) => journal.push(`created ${tab.id} opener ${tab.openerTabId}`));
  chrome.webNavigation.onCreatedNavigationTarget.addListener(({ tabId, sourceTabId, url }: any) =>
    journal.push(`target ${tabId} source ${sourceTabId} ${url}`),
  );
  chrome.tabs.state.set(TAB, { groupId: GROUP, windowId: WINDOW_A });
  return { chrome, journal };
}

test("openFrom fires onCreated with the opener, then the navigation target, in the window of the tab that opened it", async () => {
  const { chrome, journal } = openJournal();
  const tab = chrome.openFrom(TAB, { groupId: GROUP });
  assert.deepEqual(journal, [`created ${tab} opener ${TAB}`, `target ${tab} source ${TAB} ${POPUP_URL}`]);
  assert.deepEqual(await chrome.tabs.get(tab), {
    id: tab,
    groupId: GROUP,
    windowId: WINDOW_A,
    status: "loading",
    url: "",
    pendingUrl: POPUP_URL,
  });
});

test("openFrom with an opener fires onCreated with that opener, and the navigation target and the window of the tab that opened it (#202)", async () => {
  const { chrome, journal } = openJournal();
  const tab = chrome.openFrom(TAB, { opener: OTHER_TAB });
  assert.deepEqual(journal, [`created ${tab} opener ${OTHER_TAB}`, `target ${tab} source ${TAB} ${POPUP_URL}`]);
  assert.equal((await chrome.tabs.get(tab)).windowId, WINDOW_A);
});

test("openFrom with popup makes a focused popup window, and source and target change the events", async () => {
  const { chrome, journal } = openJournal();
  const popup = chrome.openFrom(TAB, { popup: true, source: OTHER_TAB });
  const { windowId } = await chrome.tabs.get(popup);
  assert.deepEqual(await chrome.windows.get(windowId), { id: windowId, type: "popup", focused: true });
  assert.equal(chrome.windows.lastFocused, windowId);
  const cmdT = chrome.openFrom(TAB, { target: false });
  assert.deepEqual(journal, [
    `created ${popup} opener ${TAB}`,
    `target ${popup} source ${OTHER_TAB} ${POPUP_URL}`,
    `created ${cmdT} opener ${TAB}`,
  ]);
});

// The two events of #251: a commit of a document, and a tab that Chrome replaces.

test("fireCommitted fires onCommitted with the tab, the frame, and the qualifiers", () => {
  const chrome = fakeChrome();
  const seen: unknown[] = [];
  chrome.webNavigation.onCommitted.addListener(({ tabId, frameId, transitionQualifiers }: any) =>
    seen.push({ tabId, frameId, transitionQualifiers }),
  );
  chrome.fireCommitted(TAB);
  chrome.fireCommitted(TAB, { frameId: 4, qualifiers: ["forward_back"] });
  assert.deepEqual(seen, [
    { tabId: TAB, frameId: 0, transitionQualifiers: [] },
    { tabId: TAB, frameId: 4, transitionQualifiers: ["forward_back"] },
  ]);
});

test("discardTab gives a new id with the state of the tab, closes the old id, and fires onReplaced with the new id first", async () => {
  const { chrome, journal } = stripWith(TAB);
  const replaced: number[][] = [];
  chrome.tabs.onReplaced.addListener((added: number, removed: number) => replaced.push([added, removed]));

  const added = chrome.discardTab(TAB);

  assert.notEqual(added, TAB);
  assert.deepEqual(replaced, [[added, TAB]]);
  assert.deepEqual(journal, [], "no tabs.onRemoved and no group event");
  await assert.rejects(chrome.tabs.get(TAB), /No tab with id: 12\./);
  assert.deepEqual(await chrome.tabs.get(added), { id: added, groupId: GROUP, windowId: WINDOW_A });
  assert.equal(chrome.tabGroups.groups.has(GROUP), true);
});

test("tabs.group creates a group in the given window and fires onUpdated", async () => {
  const { chrome, journal } = stripWith();
  const id = await chrome.tabs.group({ tabIds: TAB, createProperties: { windowId: WINDOW_B } });
  assert.deepEqual(chrome.tabGroups.groups.get(id)?.windowId, WINDOW_B);
  assert.deepEqual(await chrome.tabs.get(TAB), { id: TAB, groupId: id, windowId: WINDOW_B });
  assert.deepEqual(journal, [`tab.updated ${TAB} ${id}`]);
  assert.deepEqual(chrome.tabs.groupCalls, [{ tabIds: TAB, createProperties: { windowId: WINDOW_B } }]);
});

test("tabs.group into a group moves the tab to the group's window", async () => {
  const { chrome } = stripWith();
  chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: WINDOW_B });
  assert.equal(await chrome.tabs.group({ tabIds: [TAB], groupId: GROUP }), GROUP);
  assert.equal((await chrome.tabs.get(TAB)).windowId, WINDOW_A);
});

test("tabs.group rejects both forms, an unknown group, a closed tab, and failNext", async () => {
  const { chrome } = stripWith();
  const { tabs } = chrome;
  await assert.rejects(tabs.group({ tabIds: TAB, groupId: GROUP, createProperties: {} }), /not both/);
  await assert.rejects(tabs.group({ tabIds: TAB, groupId: 9 }), /^Error: No group with id: 9\.$/);
  tabs.closed.add(OTHER_TAB);
  await assert.rejects(tabs.group({ tabIds: OTHER_TAB, groupId: GROUP }), /No tab with id: 13\./);
  tabs.failNext("group", TAB_STRIP_TEXT, "json");
  await assert.rejects(tabs.group({ tabIds: TAB, groupId: GROUP }), chromeFailure(TAB_STRIP_TEXT, "json"));
  assert.equal(await tabs.group({ tabIds: TAB, groupId: GROUP }), GROUP);
});

test("tabGroups.update merges and logs, and failNext takes one call", async () => {
  const { chrome } = stripWith();
  const { tabGroups } = chrome;
  tabGroups.failNext("update", TAB_STRIP_TEXT);
  await assert.rejects(tabGroups.update(GROUP, { title: "x" }), new Error(TAB_STRIP_TEXT));
  assert.equal((await tabGroups.update(GROUP, { title: "x" })).title, "x");
  assert.equal(tabGroups.updateCalls.length, 2);
  await assert.rejects(tabGroups.update(9, { title: "x" }), /No group with id: 9\./);
});

test("tabGroups.get rejects an unknown id and failNext", async () => {
  const { tabGroups } = stripWith().chrome;
  await assert.rejects(tabGroups.get(9), /No group with id: 9\./);
  tabGroups.failNext("get", "refused");
  await assert.rejects(tabGroups.get(GROUP), /refused/);
  assert.equal((await tabGroups.get(GROUP)).id, GROUP);
});

test("tabGroups.query gives every group, rejects a filter, and takes failNext", async () => {
  const { tabGroups } = stripWith().chrome;
  const other = { id: 8, title: "mine", color: "red", windowId: WINDOW_B };
  tabGroups.groups.set(other.id, other);

  const found = await tabGroups.query({});
  assert.deepEqual(found, [
    { id: GROUP, title: "agent", color: "blue", windowId: WINDOW_A },
    other,
  ]);
  found[1].title = "changed";
  assert.equal(other.title, "mine", "the result is a copy");

  await assert.rejects(tabGroups.query({ title: "agent" }), assert.AssertionError);
  tabGroups.failNext("query", "refused");
  await assert.rejects(tabGroups.query({}), /refused/);
  assert.equal((await tabGroups.query({})).length, 2);
});

test("action keeps the text, the title, and a log with no added tabId", async () => {
  const { action } = fakeChrome();
  assert.deepEqual([action.text, action.title], ["", EXTENSION_NAME]);
  await action.setBadgeText({ text: "ON" });
  await action.setTitle({ title: "x" });
  assert.deepEqual([action.text, action.title], ["ON", "x"]);
  assert.deepEqual(action.log, [
    { op: "setBadgeText", text: "ON" },
    { op: "setTitle", title: "x" },
  ]);
});

test("action keeps the badge colors and logs them", async () => {
  const { action } = fakeChrome();
  assert.deepEqual([action.background, action.textColor], [null, null]);
  await action.setBadgeBackgroundColor({ color: "#b3261e" });
  await action.setBadgeTextColor({ color: [0, 0, 0, 0] });
  assert.deepEqual([action.background, action.textColor], ["#b3261e", [0, 0, 0, 0]]);
  assert.deepEqual(action.log.map(({ op }) => op), ["setBadgeBackgroundColor", "setBadgeTextColor"]);
});

test("contextMenus keeps its items, a second create of one id fails through lastError in its callback, and update needs the item", async () => {
  const chrome = fakeChrome();
  const { contextMenus } = chrome;
  const seen: (string | undefined)[] = [];
  const create = (title: string) =>
    new Promise<void>((resolve) => {
      contextMenus.create({ id: "a", title, contexts: ["action"] }, () => {
        seen.push(chrome.runtime.lastError?.message);
        resolve();
      });
    });
  await create("A");
  await create("B");
  assert.deepEqual(seen, [undefined, "Cannot create item with duplicate id a"]);
  assert.equal(chrome.runtime.lastError, undefined, "only while the callback runs");
  await contextMenus.update("a", { title: "C" });
  assert.deepEqual([...contextMenus.items], [["a", { title: "C", contexts: ["action"] }]]);
  await assert.rejects(contextMenus.update("b", { title: "D" }), /Cannot find menu item with id b/);
  await contextMenus.removeAll();
  assert.equal(contextMenus.items.size, 0);
  assert.deepEqual(contextMenus.log, ["create", "create", "update", "update", "removeAll"]);
});

test("commands gives a copy of its list with the shortcut of I11, and a failed read throws once", async () => {
  const { commands } = fakeChrome();
  const list = await commands.getAll();
  assert.deepEqual(list, [{ name: "stop-agent", description: "Stop agent", shortcut: "⌃⇧S" }]);
  list[0].shortcut = "";
  assert.equal(commands.list[0].shortcut, "⌃⇧S", "a copy");
  commands.failGets = 1;
  await assert.rejects(commands.getAll(), /commands read failed/);
  assert.equal((await commands.getAll()).length, 1);
});

function storageChanges(area: { onChanged: { addListener: (fn: (changes: any) => void) => void } }) {
  const fired: any[] = [];
  area.onChanged.addListener((changes) => fired.push(changes));
  return fired;
}

test("set fires the changed keys with their old and new values", async () => {
  const { session } = fakeChrome({ storage: { session: { a: [1], b: 2 } } }).storage;
  const fired = storageChanges(session);
  await session.set({ a: [1], b: 3, c: 4 });
  assert.deepEqual(fired, [{ b: { oldValue: 2, newValue: 3 }, c: { newValue: 4 } }]);
});

test("set with no change fires nothing", async () => {
  const { session } = fakeChrome({ storage: { session: { a: { b: [1] } } } }).storage;
  const fired = storageChanges(session);
  await session.set({ a: { b: [1] } });
  assert.deepEqual(fired, []);
});

test("remove fires the old value of a present key", async () => {
  const { session } = fakeChrome({ storage: { session: { a: 1, b: 2 } } }).storage;
  const fired = storageChanges(session);
  await session.remove(["a", "absent"]);
  assert.deepEqual(fired, [{ a: { oldValue: 1 } }]);
});

test("remove of an absent key fires nothing", async () => {
  const { session } = fakeChrome().storage;
  const fired = storageChanges(session);
  await session.remove("absent");
  assert.deepEqual(fired, []);
});

test("restart leaves only the new worker's listener on the ten new lists", async (t) => {
  const env = await bootWorker(t);
  const { chrome } = env;
  const events = [
    chrome.debugger.onEvent,
    chrome.tabs.onRemoved,
    chrome.tabs.onUpdated,
    chrome.tabs.onReplaced,
    chrome.webNavigation.onCommitted,
    chrome.tabGroups.onRemoved,
    chrome.storage.session.onChanged,
    chrome.windows.onRemoved,
    chrome.runtime.onConnect,
    chrome.runtime.onMessage,
  ];
  for (const event of events) event.addListener(() => {});
  await restart(env);
  assert.deepEqual(events.map((event) => event.listeners.length), [1, 1, 1, 1, 1, 1, 1, 1, 1, 1]);
});

// --- The debugger: frame sessions and events (spec 17.3, Frames)

test("sendCommand logs a sessionId only for a frame session, and a gone session rejects with Chrome's JSON text", async () => {
  const chrome = fakeChrome();
  const debug = chrome.debugger;
  await debug.attach({ tabId: TAB }, "1.3");
  debug.attachFrame(TAB, "s1", { url: "http://localhost:1/" });

  await debug.sendCommand({ tabId: TAB }, "Page.enable");
  await debug.sendCommand({ tabId: TAB, sessionId: "s1" }, "Page.enable");
  await assert.rejects(debug.sendCommand({ tabId: TAB, sessionId: "s2" }, "Page.enable"), {
    message: chromeFailure(SESSION_GONE_TEXT, "json").message,
  });
  await assert.rejects(debug.sendCommand({ tabId: OTHER_TAB, sessionId: "s1" }, "Page.enable"));

  assert.deepEqual(debug.logged("sendCommand").slice(0, 2), [
    { op: "sendCommand", tabId: TAB, method: "Page.enable", params: undefined },
    { op: "sendCommand", tabId: TAB, sessionId: "s1", method: "Page.enable", params: undefined },
  ]);
  assert.deepEqual(debug.sentTo("s1").map((entry) => entry.tabId), [TAB, OTHER_TAB], "a refused command is logged too");
});

test("a detach, a lose, and detachFrame drop the frame sessions of their tab", async () => {
  const chrome = fakeChrome();
  const debug = chrome.debugger;
  await debug.attach({ tabId: TAB }, "1.3");
  await debug.attach({ tabId: OTHER_TAB }, "1.3");
  debug.attachFrame(TAB, "s1", {});
  debug.attachFrame(TAB, "s2", {});
  debug.attachFrame(OTHER_TAB, "s3", {});

  debug.detachFrame(TAB, "s2");
  assert.deepEqual([...debug.frames.keys()], ["s1", "s3"]);
  await debug.detach({ tabId: TAB });
  assert.deepEqual([...debug.frames.keys()], ["s3"]);
  debug.lose(OTHER_TAB, "canceled_by_user");
  assert.deepEqual([...debug.frames.keys()], []);
});

test("emit, attachFrame, and detachFrame fire onEvent with the source and a copy of the params", () => {
  const chrome = fakeChrome();
  const fired: unknown[][] = [];
  chrome.debugger.onEvent.addListener((...args: unknown[]) => fired.push(args));
  const params = { frameId: "F" };

  chrome.debugger.emit(TAB, "Page.frameStartedLoading", params);
  chrome.debugger.attachFrame(TAB, "s1", { url: "u" }, "s0");
  chrome.debugger.detachFrame(TAB, "s1");

  assert.deepEqual(fired, [
    [{ tabId: TAB }, "Page.frameStartedLoading", { frameId: "F" }],
    [
      { tabId: TAB, sessionId: "s0" },
      "Target.attachedToTarget",
      { sessionId: "s1", targetInfo: { targetId: "S1", type: "iframe", url: "u" }, waitingForDebugger: false },
    ],
    [{ tabId: TAB }, "Target.detachedFromTarget", { sessionId: "s1", targetId: "S1" }],
  ]);
  assert.notEqual(fired[0][2], params);
});

test("a second enable of one session in one attach is collected, and a new attach starts again", async () => {
  const chrome = fakeChrome();
  const debug = chrome.debugger;
  await debug.attach({ tabId: TAB }, "1.3");
  debug.attachFrame(TAB, "s1", {});

  await debug.sendCommand({ tabId: TAB }, "Page.enable");
  await debug.sendCommand({ tabId: TAB, sessionId: "s1" }, "Page.enable");
  assert.deepEqual(debug.forbidden, []);
  await debug.sendCommand({ tabId: TAB }, "Page.enable");
  assert.deepEqual(debug.forbidden, ["a second Page.enable"]);

  await debug.detach({ tabId: TAB });
  await debug.attach({ tabId: TAB }, "1.3");
  await debug.sendCommand({ tabId: TAB }, "Page.enable");
  assert.deepEqual(debug.forbidden, ["a second Page.enable"]);
});

test("failMethod fails the next command of its method only, and holdMethods holds only its methods", async () => {
  const chrome = fakeChrome();
  const debug = chrome.debugger;
  await debug.attach({ tabId: TAB }, "1.3");
  debug.failMethod("B", "hunter2");
  debug.holdMethods.add("C");

  await debug.sendCommand({ tabId: TAB }, "A");
  await assert.rejects(debug.sendCommand({ tabId: TAB }, "B"), { message: "hunter2" });
  await debug.sendCommand({ tabId: TAB }, "B");
  const held = debug.sendCommand({ tabId: TAB }, "C");
  debug.rejectInFlight(TAB);
  await assert.rejects(held);
});

test("a function result answers each session and each call, and may wait", async () => {
  const chrome = fakeChrome();
  const debug = chrome.debugger;
  await debug.attach({ tabId: TAB }, "1.3");
  debug.attachFrame(TAB, "s1", {});
  const gate = Promise.withResolvers<void>();
  const seen: unknown[] = [];
  let calls = 0;
  const reply = { nodes: [] as string[] };
  debug.results.set("A", (target: unknown, params: unknown) => {
    seen.push([target, params]);
    calls++;
    if (calls === 3) return gate.promise.then(() => ({ call: calls }));
    reply.nodes.push(`call ${calls}`);
    return reply;
  });
  debug.results.set("B", { plain: true });

  const top = await debug.sendCommand({ tabId: TAB }, "A", { depth: 1 });
  const frame = await debug.sendCommand({ tabId: TAB, sessionId: "s1" }, "A");
  const held = debug.sendCommand({ tabId: TAB }, "A");
  let settled = false;
  void held.then(() => (settled = true));
  await flush();
  assert.equal(settled, false);
  gate.resolve();

  assert.deepEqual(await held, { call: 3 });
  assert.deepEqual(top, { nodes: ["call 1"] });
  assert.deepEqual(frame, { nodes: ["call 1", "call 2"] });
  assert.notEqual(frame, reply, "each reply is a copy");
  assert.deepEqual(await debug.sendCommand({ tabId: TAB }, "B"), { plain: true });
  assert.deepEqual(seen, [
    [{ tabId: TAB }, { depth: 1 }],
    [{ tabId: TAB, sessionId: "s1" }, undefined],
    [{ tabId: TAB }, undefined],
  ]);
});

const PANEL_FILTER = { contextTypes: ["SIDE_PANEL"] };

function removals(chrome: ReturnType<typeof fakeChrome>) {
  const fired: number[] = [];
  chrome.windows.onRemoved.addListener((id: number) => fired.push(id));
  return fired;
}

test("windows.remove fires onRemoved", async () => {
  const chrome = fakeChrome();
  const fired = removals(chrome);
  const { id } = await chrome.windows.create({ type: "popup" });
  await chrome.windows.remove(id);
  assert.deepEqual(fired, [id]);
  await assert.rejects(chrome.windows.get(id), new RegExp(`No window with id: ${id}\\.`));
});

test("windows.remove of an unknown window rejects and fires nothing", async () => {
  const chrome = fakeChrome();
  const fired = removals(chrome);
  await assert.rejects(chrome.windows.remove(9), /No window with id: 9\./);
  assert.deepEqual(fired, []);
});

test("closeWindow fires onRemoved and takes the window's panel", async () => {
  const chrome = fakeChrome();
  const fired = removals(chrome);
  const closed: string[] = [];
  chrome.windows.addNormal(WINDOW_B);
  chrome.runtime.onConnect.addListener((port: any) => {
    port.onDisconnect.addListener(() => closed.push(port.name));
  });
  await connectPanel(chrome, WINDOW_B);

  chrome.closeWindow(WINDOW_B);

  assert.deepEqual(fired, [WINDOW_B]);
  assert.deepEqual(closed, [`lba-panel:${WINDOW_B}`]);
  assert.deepEqual(await chrome.runtime.getContexts(PANEL_FILTER), []);
});

test("a new window takes the focus, and closing it gives the focus back", async () => {
  const { windows, closeWindow } = fakeChrome();
  const { id } = await windows.create({ type: "popup", width: 420, height: 320 });
  assert.equal((await windows.getLastFocused()).id, id);
  closeWindow(id);
  assert.equal((await windows.getLastFocused()).id, WINDOW_A);
});

test("windows.update logs, focuses, and rejects an unknown window", async () => {
  const { windows } = fakeChrome();
  windows.addNormal(WINDOW_B);
  await windows.update(WINDOW_B, { focused: true });
  assert.equal((await windows.getLastFocused()).id, WINDOW_B);
  await assert.rejects(windows.update(9, { focused: true }), /No window with id: 9\./);
  assert.equal(windows.updates.length, 2);
});

test("failNext takes one windows call", async () => {
  const { windows } = fakeChrome();
  windows.failNext("create", "no window for you");
  await assert.rejects(windows.create({ type: "popup" }), /no window for you/);
  assert.equal(windows.list.length, 1);
  assert.equal(windows.createCalls.length, 1);
  await windows.create({ type: "popup" });
  assert.equal(windows.list.length, 2);
});

test("getCurrent gives the page's window", async () => {
  const { windows } = fakeChrome();
  windows.addNormal(WINDOW_B);
  windows.current = WINDOW_B;
  assert.equal((await windows.getCurrent()).id, WINDOW_B);
});

test("getContexts gives windowId -1 and checks its filter", async () => {
  const chrome = fakeChrome();
  chrome.panels.add(WINDOW_A);
  assert.deepEqual(await chrome.runtime.getContexts(PANEL_FILTER), [
    { contextType: "SIDE_PANEL", windowId: -1, tabId: -1 },
  ]);
  await assert.rejects(chrome.runtime.getContexts({}));
  chrome.runtime.failNext("getContexts", "refused");
  await assert.rejects(chrome.runtime.getContexts(PANEL_FILTER), /refused/);
  assert.equal((await chrome.runtime.getContexts(PANEL_FILTER)).length, 1);
});

test("runtime.connect fires onConnect a turn later", async () => {
  const chrome = fakeChrome();
  const seen: any[] = [];
  chrome.runtime.onConnect.addListener((port: any) => seen.push(port));
  chrome.runtime.connect({ name: "lba-panel:1" });
  assert.deepEqual(seen, []);
  await flush();
  assert.equal(seen[0].name, "lba-panel:1");
});

test("runtime.connect with no listener closes the page end with lastError", async () => {
  const chrome = fakeChrome();
  const page = chrome.runtime.connect({ name: "lba-panel:1" });
  const errors: unknown[] = [];
  page.onDisconnect.addListener(() => errors.push(chrome.runtime.lastError?.message));
  await flush();
  assert.deepEqual(errors, [NO_RECEIVER]);
  assert.equal(chrome.runtime.lastError, undefined);
});

test("closePanel tells the worker end only and removes the context", async () => {
  const chrome = fakeChrome();
  const heard: string[] = [];
  chrome.runtime.onConnect.addListener((port: any) => {
    port.onDisconnect.addListener(() => heard.push("worker"));
  });
  const page = await connectPanel(chrome);
  page.onDisconnect.addListener(() => heard.push("page"));

  chrome.closePanel(WINDOW_A);

  assert.deepEqual(heard, ["worker"]);
  assert.deepEqual(await chrome.runtime.getContexts(PANEL_FILTER), []);
});

test("port.disconnect tells only the far end, once", async () => {
  const chrome = fakeChrome();
  const heard: string[] = [];
  chrome.runtime.onConnect.addListener((port: any) => {
    port.onDisconnect.addListener(() => heard.push("worker"));
  });
  const page = await connectPanel(chrome);
  page.onDisconnect.addListener(() => heard.push("page"));
  page.disconnect();
  page.disconnect();
  assert.deepEqual(heard, ["worker"]);
});

test("sendMessage clones, takes a turn, and gives the listener the message", async () => {
  const chrome = fakeChrome();
  const seen: unknown[] = [];
  chrome.runtime.onMessage.addListener((message: unknown) => seen.push(message));
  const message = { type: "prompt_answer" };
  const sent = chrome.runtime.sendMessage(message);
  assert.deepEqual(seen, []);
  await sent;
  assert.deepEqual(seen, [message]);
  assert.notEqual(seen[0], message);
});

test("sendMessage with no listener rejects", async () => {
  await assert.rejects(fakeChrome().runtime.sendMessage({}), new Error(NO_RECEIVER));
});

test("getURL gives the extension url", () => {
  assert.equal(fakeChrome().runtime.getURL("prompt.html"), `${EXTENSION_ORIGIN}/prompt.html`);
});

test("restart closes page ports and keeps page listeners", async (t) => {
  const env = await bootWorker(t);
  const { chrome } = env;
  const kept = () => {};
  chrome.storage.session.onChanged.addListener(kept);
  chrome.storage.session.onChanged.keep.add(kept);
  const heard: string[] = [];
  chrome.runtime.onConnect.addListener((port: any) => {
    port.onDisconnect.addListener(() => heard.push("worker"));
  });
  const page = await connectPanel(chrome);
  page.onDisconnect.addListener(() => heard.push("page"));

  await restart(env);

  assert.deepEqual(heard, ["page"]);
  assert.equal(page.closed, true);
  assert.equal(page.peer.closed, true);
  assert.equal(chrome.pagePorts.length, 0);
  assert.equal(chrome.panels.has(FIRST_WINDOW), true, "the panel stays open");
  assert.equal(chrome.storage.session.onChanged.listeners.includes(kept), true);
  assert.equal(chrome.storage.session.onChanged.listeners.length, 2);
});

test("a page's timer set in onDisconnect survives a restart", async (t) => {
  const env = await bootWorker(t);
  const { chrome } = env;
  const page = await connectPanel(chrome);
  let fired = 0;
  page.onDisconnect.addListener(() => setTimeout(() => fired++, 1_000));
  await restart(env);
  await tick(env, 1_000);
  assert.equal(fired, 1);
});

test("the fake DOM keeps markup as text and refuses innerHTML", () => {
  const doc = new FakeDocument();
  const button = doc.createElement("button");
  button.textContent = "<img src=x>";
  const row = doc.createElement("div");
  row.append("a", button);
  doc.body.replaceChildren(row);

  assert.equal(doc.body.textContent, "a<img src=x>");
  assert.deepEqual(textsOf(doc.body), ["a", "<img src=x>"]);
  assert.deepEqual(allTags(doc.body), ["body", "div", "button"]);
  assert.equal(find(doc.body, "button", "<img src=x>"), button);
  assert.deepEqual(findAll(doc.body, "button"), [button]);
  assert.throws(() => (button.innerHTML = "x"), /not allowed/);
  assert.throws(() => (button.outerHTML = "x"), /not allowed/);
});

test("click runs each listener", () => {
  const button = new FakeDocument().createElement("button");
  let clicks = 0;
  button.addEventListener("click", () => clicks++);
  button.addEventListener("click", () => clicks++);
  button.click();
  assert.equal(clicks, 2);
});

test("the fake DOM form controls", () => {
  const doc = new FakeDocument();
  const field = doc.createElement("input");
  assert.deepEqual([field.value, field.checked, field.disabled], ["", false, false]);
  assert.equal(field.ownerDocument, doc);
  assert.equal(field.getAttribute("aria-invalid"), null);
  field.setAttribute("aria-invalid", "true");
  assert.equal(field.getAttribute("aria-invalid"), "true");

  const typed: string[] = [];
  field.addEventListener("input", ({ target }) => void typed.push(target.value));
  typeInto(field, "Work");
  assert.deepEqual(typed, ["Work"]);
  field.disabled = true;
  typeInto(field, "Home");
  assert.equal(field.value, "Work", "a disabled field takes no typing");

  const events: string[] = [];
  const radio = (name: string, directory: string) => {
    const input = doc.createElement("input");
    input.type = "radio";
    input.name = name;
    for (const type of ["click", "input", "change"]) {
      input.addEventListener(type, () => void events.push(`${directory} ${type}`));
    }
    const row = doc.createElement("label");
    row.append(input, directory);
    doc.body.append(row);
    return { input, row };
  };
  const first = radio("group", "Default");
  const second = radio("group", "Profile 1");
  const elsewhere = radio("other", "Profile 2");
  elsewhere.input.checked = true;

  first.input.click();
  assert.deepEqual(events, ["Default click", "Default input", "Default change"]);
  first.input.click();
  assert.deepEqual(events.slice(3), ["Default click"], "a checked radio fires no change");

  second.row.click();
  assert.deepEqual(events.slice(4), ["Profile 1 click", "Profile 1 input", "Profile 1 change"]);
  assert.deepEqual([first.input.checked, second.input.checked, elsewhere.input.checked], [false, true, true]);

  // After a cancel and a reopen, the dropped field of the old form has the same id.
  const dropped = doc.createElement("input");
  dropped.id = "lba-label";
  const labelled = doc.createElement("label");
  labelled.htmlFor = "lba-label";
  const target = doc.createElement("input");
  target.id = "lba-label";
  doc.body.append(labelled, target);
  const reached = { target: 0, dropped: 0 };
  target.addEventListener("click", () => reached.target++);
  dropped.addEventListener("click", () => reached.dropped++);
  labelled.click();
  assert.deepEqual(reached, { target: 1, dropped: 0 }, "a label with htmlFor clicks its attached control");

  const button = doc.createElement("button");
  let clicks = 0;
  button.addEventListener("click", () => clicks++);
  button.disabled = true;
  button.click();
  assert.equal(clicks, 0);
  second.input.disabled = true;
  first.row.click();
  assert.equal(first.input.checked, true, "a label of an enabled radio still works");
  second.row.click();
  assert.equal(second.input.checked, false, "a disabled radio takes no click");
});

test("groupedTabOpen gives the tab on true and unknown_tab on false", async (t) => {
  const answers = [true, false];
  const joins: unknown[][] = [];
  const group = {
    joinGroup: async (...args: unknown[]) => {
      joins.push(args);
      return answers.shift();
    },
  };
  const chrome = fakeChrome();
  const env = await bootWorker(t, {
    chrome,
    after: ({ dispatch }) => {
      dispatch.registerTool("tab_open", groupedTabOpen(group, chrome, TAB, WINDOW_B));
    },
  });

  env.port.deliver(request("open-1", "tab_open"));
  await flush();
  env.port.deliver(request("open-2", "tab_open"));
  await flush();

  assert.equal(responseTo(env.port, "open-1").result.tab_id, TAB);
  assert.equal(responseTo(env.port, "open-2").error.code, "unknown_tab");
  assert.deepEqual(joins, [[CLIENT, TAB, WINDOW_B], [CLIENT, OTHER_TAB, WINDOW_B]]);
  assert.equal(chrome.tabs.closed.has(OTHER_TAB), false, "the tab stays open");
});

test("groupedTabOpen closes the tab when joinGroup throws, and rethrows", async (t) => {
  const group = { joinGroup: () => Promise.reject(new Error("join failed")) };
  const chrome = fakeChrome();
  const env = await bootWorker(t, {
    chrome,
    after: ({ dispatch }) => {
      dispatch.registerTool("tab_open", groupedTabOpen(group, chrome, TAB));
    },
  });

  env.port.deliver(request("open", "tab_open"));
  await flush();

  assert.equal(responseTo(env.port, "open").error.message, "join failed");
  assert.equal(chrome.tabs.closed.has(TAB), true);
});

test("tabs.group keeps url and title", async () => {
  const { chrome } = stripWith();
  const { id } = await chrome.tabs.create({ url: "http://a.test/" });
  chrome.finishLoad(id, { title: "A" });

  await chrome.tabs.group({ tabIds: id });

  const { url, title, status } = await chrome.tabs.get(id);
  assert.deepEqual({ url, title, status }, { url: "http://a.test/", title: "A", status: "complete" });
});

test("moveGroup and pullTab keep url and title", async () => {
  const { chrome } = stripWith();
  const moved = await chrome.tabs.create({ url: "http://a.test/" });
  const pulled = await chrome.tabs.create({ url: "http://b.test/" });
  chrome.finishLoad(moved.id, { title: "A" });
  chrome.finishLoad(pulled.id, { title: "B" });
  await chrome.tabs.group({ tabIds: moved.id, groupId: GROUP });
  await chrome.tabs.group({ tabIds: pulled.id, groupId: GROUP });

  chrome.pullTab(pulled.id, WINDOW_B);
  await chrome.moveGroup(GROUP, WINDOW_B);

  assert.equal((await chrome.tabs.get(moved.id)).title, "A");
  assert.equal((await chrome.tabs.get(pulled.id)).title, "B");
});

test("getAll filters by type, and its default gives normal and popup", async () => {
  const chrome = fakeChrome();
  chrome.windows.list.push(
    { id: WINDOW_B, type: "popup", focused: false },
    { id: 3, type: "app", focused: false },
  );

  const ids = (list: { id: number }[]) => list.map(({ id }) => id);
  assert.deepEqual(ids(await chrome.windows.getAll()), [WINDOW_A, WINDOW_B]);
  assert.deepEqual(ids(await chrome.windows.getAll({ windowTypes: ["normal"] })), [WINDOW_A]);
});

test("create and remove failures", async () => {
  const chrome = fakeChrome();
  await assert.rejects(chrome.tabs.create({ windowId: 99 }), /No window with id: 99\./);

  chrome.tabs.failNext("create", "create failed");
  await assert.rejects(chrome.tabs.create({}), /create failed/);
  chrome.windows.failNext("create", "window failed");
  await assert.rejects(chrome.windows.create({}), /window failed/);

  const { id } = await chrome.tabs.create({});
  chrome.tabs.failNext("remove", "remove failed");
  await assert.rejects(chrome.tabs.remove(id), /remove failed/);
  assert.equal(chrome.tabs.closed.has(id), false);

  await chrome.tabs.remove(id);
  assert.equal(chrome.tabs.closed.has(id), true);
  await assert.rejects(chrome.tabs.remove(id), new RegExp(`No tab with id: ${id}\\.`));
});
