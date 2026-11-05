// The fake holds the Chromium facts that the group and tab tests stand on, so these
// tests pin its event orders, its storage events, and its tab and window calls.

import assert from "node:assert/strict";
import { test } from "node:test";
import {
  bootWorker,
  CLIENT,
  fakeChrome,
  flush,
  groupedTabOpen,
  NO_GROUP,
  request,
  responseTo,
  restart,
  EXTENSION_NAME,
  FIRST_WINDOW,
} from "./fake_chrome.ts";
import { chromeFailure, TAB_STRIP_TEXT } from "./support.ts";

const WINDOW_A = FIRST_WINDOW;
const WINDOW_B = 2;
const GROUP = 7;
const TAB = 12;
const OTHER_TAB = 13;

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

test("tabs.get defaults to no group in the first window", async () => {
  assert.deepEqual(await fakeChrome().tabs.get(TAB), { id: TAB, groupId: NO_GROUP, windowId: WINDOW_A });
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

test("restart leaves only the new worker's listener on the four new lists", async (t) => {
  const env = await bootWorker(t);
  const { chrome } = env;
  const events = [
    chrome.tabs.onRemoved,
    chrome.tabs.onUpdated,
    chrome.tabGroups.onRemoved,
    chrome.storage.session.onChanged,
  ];
  for (const event of events) event.addListener(() => {});
  await restart(env);
  assert.deepEqual(events.map((event) => event.listeners.length), [1, 1, 1, 1]);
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
