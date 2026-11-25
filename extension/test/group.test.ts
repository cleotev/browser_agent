// The group behavior, driven from the listeners and the frames that reach the
// worker. tab_open here is a test tool around the real joinGroup, for fixed ids, a
// second window, and injected joins. tabs.test.ts drives the real one.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { LOST_BATCH_MS } from "../dist/group_lost.js";
import {
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  type Env,
  fakeChrome,
  type FakeChrome,
  flush,
  groupedTabOpen,
  NO_GROUP,
  okTool,
  request,
  responseTo,
  sayHello,
  tick,
  FIRST_WINDOW,
  errorsLogged,
  GROUP_REFUSED,
  groupLost,
  groupLostEvents,
  holdFirst,
  lostAfterBatch,
  POPUP_URL,
  restart,
  tabSets,
} from "./fake_chrome.ts";
import { TAB_STRIP_TEXT } from "./support.ts";

const OTHER_CLIENT = "777";
const NAME = "hermes";
const OTHER_NAME = "codex";
const TITLE = `agent · ${NAME}`;
const WINDOW_A = FIRST_WINDOW;
const WINDOW_B = 2;
const FIRST_TAB = 11;
const SECOND_TAB = 12;
const WINDOW_B_TAB = 31;
const LATE_TAB = 41;
const POPUP_WINDOW = 3;
const POPUP_TAB = 51;
const USER_GROUP = 500;
const STRIP_RETRY_MS = 500;
const METHOD = "Accessibility.getFullAXTree";

type Session = { send(tabId: number, method: string): Promise<unknown> };

// bootGroups starts a worker with test tools. `hello: false` leaves CLIENT with no
// record.
async function bootGroups(t: TestContext, { hello = true } = {}) {
  const chrome = fakeChrome();
  chrome.windows.addNormal(WINDOW_B); // A new group reads the type of its window.
  chrome.windows.list.push({ id: POPUP_WINDOW, type: "popup", focused: false });
  const env = await bootWorker(t, {
    chrome,
    after: ({ cdp, dispatch, group }) => {
      dispatch.registerTool("tab_open", groupedTabOpen(group, chrome, FIRST_TAB));
      dispatch.registerTool("tab_open_b", groupedTabOpen(group, chrome, WINDOW_B_TAB, WINDOW_B));
      dispatch.registerTool("tab_open_p", groupedTabOpen(group, chrome, POPUP_TAB, POPUP_WINDOW));
      dispatch.registerTool("act", okTool);
      dispatch.registerTool("probe", (call: any) =>
        cdp.withCall(call, async (session: Session) => {
          await session.send(call.args.tab_id, METHOD);
          return {};
        }),
      );
      // Attached first and joined after, as a handler that a client_gone overtakes.
      dispatch.registerTool("late_open", async (call: any) => {
        await cdp.withCall(call, (session: Session) => session.send(LATE_TAB, METHOD));
        return { result: { joined: await group.joinGroup(call.client, LATE_TAB, WINDOW_A) } };
      });
    },
  });
  if (hello) await sayHello(env, NAME);
  return env;
}

async function open(env: Env, id: string, client = CLIENT, tool = "tab_open") {
  env.port.deliver(request(id, tool, {}, { client }));
  await flush();
  return responseTo(env.port, id).result.tab_id as number;
}

async function probe(env: Env, tabId: number, client = CLIENT) {
  const id = `probe-${tabId}`;
  env.port.deliver(request(id, "probe", { tab_id: tabId }, { client }));
  await flush();
  assert.equal(responseTo(env.port, id).ok, true);
}

function session(env: Env) {
  return env.chrome.storage.session.data;
}

function groupOf(chrome: FakeChrome, tabId: number) {
  return chrome.tabs.state.get(tabId)?.groupId as number;
}

function groupRecord(chrome: FakeChrome, tabId: number) {
  return chrome.tabGroups.groups.get(groupOf(chrome, tabId))!;
}

// A group that no client knows.
function addGroup(chrome: FakeChrome, title: string, id = USER_GROUP, windowId = WINDOW_A) {
  chrome.tabGroups.groups.set(id, { id, title, color: "grey", windowId });
}

// The fake has no drag into another group, so this sets the truth and sends the hint.
function dragInto(chrome: FakeChrome, tabId: number, groupId: number, windowId = WINDOW_A) {
  chrome.tabs.state.set(tabId, { groupId, windowId });
  chrome.tabs.onUpdated.fire(tabId, { groupId });
}

const GONE_TITLE = `disconnected · ${NAME}`;

// --- Acceptance criteria

test("tabs.onRemoved removes the tab and a later tab_list omits it", async (t) => {
  const env = await bootGroups(t);
  await open(env, "open-1");
  await open(env, "open-2");

  env.chrome.closeTab(FIRST_TAB);
  await flush();

  env.port.deliver(request("list", "tab_list"));
  await flush();
  const { tabs } = responseTo(env.port, "list").result.result;
  assert.deepEqual(tabs.map((tab: any) => tab.tab_id), [SECOND_TAB]);
});

test("a pulled tab is detached and removed, and the next call returns unknown_tab", async (t) => {
  const env = await bootGroups(t);
  await open(env, "open-1");
  await open(env, "open-2");
  await probe(env, FIRST_TAB);
  await probe(env, SECOND_TAB);

  env.chrome.pullTab(FIRST_TAB);
  await flush();

  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [FIRST_TAB]);
  assert.deepEqual([...env.chrome.debugger.attached], [SECOND_TAB]);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [SECOND_TAB]);

  env.port.deliver(request("after", "act", { tab_id: FIRST_TAB }));
  await flush();
  assert.equal(responseTo(env.port, "after").error.code, "unknown_tab");
  assert.equal(env.chrome.tabs.closed.has(FIRST_TAB), false, "the user keeps the tab");
});

test("tabGroups.onRemoved with live tabs leaves the set unchanged", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const group = groupRecord(env.chrome, tab);

  env.chrome.tabGroups.onRemoved.fire(group);
  await flush();

  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
  assert.deepEqual(await env.mods.store.getGroups(), {}, "only the id is forgotten");
});

test("client_gone detaches and drops only that client", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);
  await probe(env, mine);
  await probe(env, theirs, OTHER_CLIENT);
  const kept = session(env).groups[OTHER_CLIENT];
  const colors = [mine, theirs].map((tab) => groupRecord(env.chrome, tab).color);

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(await env.mods.store.getTabSets(), { [OTHER_CLIENT]: [theirs] });
  assert.deepEqual(await env.mods.store.getGroups(), { [OTHER_CLIENT]: kept });
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [mine]);
  assert.deepEqual([...env.chrome.debugger.attached], [theirs]);
  assert.equal(env.chrome.tabs.closed.size, 0);
  assert.equal(env.chrome.tabGroups.groups.size, 2, "the tabs keep their groups");
  const after = [mine, theirs].map((tab) => groupRecord(env.chrome, tab));
  assert.deepEqual(after.map(({ title }) => title), [GONE_TITLE, `agent · ${OTHER_NAME}`]);
  assert.deepEqual(after.map(({ color }) => color), colors);
});

test("two clients get two groups with different colors", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);

  const { tabGroups } = env.chrome;
  const first = tabGroups.groups.get(groupOf(env.chrome, mine))!;
  const second = tabGroups.groups.get(groupOf(env.chrome, theirs))!;
  assert.notEqual(first.id, second.id);
  assert.notEqual(first.color, second.color);
  assert.equal(first.title, TITLE);
  assert.equal(second.title, `agent · ${OTHER_NAME}`);
});

test("a title longer than 18 characters keeps the client name first", async (t) => {
  const env = await bootGroups(t);
  const name = "a-client-with-a-very-long-name";
  await sayHello(env, name);
  const tab = await open(env, "open");

  const { title } = groupRecord(env.chrome, tab);
  assert.ok(title.length > 18);
  assert.equal(title, `agent · ${name}`);
});

test("a handler that finishes after client_gone leaves no set and no attached tab", async (t) => {
  const env = await bootGroups(t);
  const gate = holdFirst(env.chrome.tabs, "group");
  env.port.deliver(request("late", "late_open"));
  await flush();
  assert.deepEqual([...env.chrome.debugger.attached], [LATE_TAB]);

  env.port.deliver(clientGone());
  await flush();
  gate.resolve();
  await flush();

  assert.equal(responseTo(env.port, "late").result.joined, false);
  assert.deepEqual(await env.mods.store.getTabSets(), {});
  assert.deepEqual(await env.mods.store.getGroups(), {});
  assert.equal(env.chrome.debugger.attached.size, 0);
});

test("after all tabs close and tabGroups.onRemoved fires, the next tab_open makes a new group", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const old = groupOf(env.chrome, first);

  env.chrome.closeTab(first);
  await flush();
  const second = await open(env, "open-2");

  const made = groupOf(env.chrome, second);
  assert.notEqual(made, old);
  assert.equal(env.chrome.tabs.groupCalls.length, 2, "the id was already forgotten");
  assert.deepEqual(env.chrome.tabs.groupCalls.at(-1), {
    tabIds: second,
    createProperties: { windowId: WINDOW_A },
  });
  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_A]: made });
});

// The orders of Chromium's source (from source, not tested live). With onRemoved
// last the id stays forgotten until the next hint, so that row sends one.
const MOVES: [string, (group: number) => object, boolean][] = [
  ["source order, payload -1", () => ({}), false],
  ["payload G", (group) => ({ payload: group }), false],
  ["onRemoved never comes", () => ({ order: "no-removed" }), false],
  ["onRemoved after the updates", () => ({ order: "removed-last" }), true],
];

test("a group move keeps the tabs in the set", async (t) => {
  for (const [name, options, laterHint] of MOVES) {
    await t.test(name, async (st) => {
      const env = await bootGroups(st);
      const { chrome } = env;
      const first = await open(env, "open-1");
      const second = await open(env, "open-2");
      const group = groupOf(chrome, first);
      await probe(env, first);

      await chrome.moveGroup(group, WINDOW_B, options(group));
      await flush();
      if (laterHint) {
        assert.deepEqual(await env.mods.store.getGroups(), {}, "the late onRemoved forgot the id");
        chrome.tabs.onUpdated.fire(first, { groupId: group });
        await flush();
      }

      assert.deepEqual(await env.mods.store.getTabs(CLIENT), [first, second]);
      assert.deepEqual(chrome.debugger.loggedTabs("detach"), []);
      assert.deepEqual([...chrome.debugger.attached], [first]);
      assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_B]: group });
      assert.deepEqual(await lostAfterBatch(env), [], "a move gives no group_lost");
    });
  }
});

test("a hello from unknown to hermes gives agent · hermes on the existing group", async (t) => {
  const env = await bootGroups(t, { hello: false });
  const tab = await open(env, "open");
  const group = groupRecord(env.chrome, tab);
  assert.equal(group.title, "agent · unknown");

  await sayHello(env, NAME);

  assert.equal(group.title, TITLE);
  assert.equal(group.id, groupOf(env.chrome, tab));
});

// --- The chain from the frame to its results

test("a client_gone frame alone corrects the set, detaches the debugger, and clears the badge", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);
  await probe(env, mine);
  await probe(env, theirs, OTHER_CLIENT);
  assert.equal(env.chrome.action.text, "ON");

  env.port.deliver(clientGone(CLIENT));
  await flush();

  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
  assert.equal(CLIENT in session(env).groups, false);
  assert.equal(env.chrome.debugger.attached.has(mine), false);
  assert.equal(env.chrome.action.text, "ON", "the other client still has a tab");

  env.port.deliver(clientGone(OTHER_CLIENT));
  await flush();

  assert.deepEqual(await env.mods.store.getTabSets(), {});
  assert.equal(env.chrome.debugger.attached.size, 0);
  assert.equal(env.chrome.action.text, "");
});

// --- Happy path

test("tab_open puts the tab in a titled group and the badge shows ON", async (t) => {
  const env = await bootGroups(t);
  const { chrome } = env;
  assert.equal(chrome.action.text, "");

  const tab = await open(env, "open");

  const group = groupRecord(chrome, tab);
  assert.deepEqual(group, { id: group.id, title: TITLE, color: "blue", windowId: WINDOW_A });
  assert.deepEqual(session(env).tab_sets, { [CLIENT]: [tab] });
  assert.deepEqual(session(env).groups, { [CLIENT]: { [WINDOW_A]: group.id } });
  assert.equal(chrome.action.text, "ON");
  assert.equal(chrome.action.title, `${NAME}: /path/to/claude`);
});

test("two concurrent tab_opens in one window make one group", async (t) => {
  const env = await bootGroups(t);
  env.port.deliver(request("open-1", "tab_open"));
  env.port.deliver(request("open-2", "tab_open"));
  await flush();

  const { chrome } = env;
  assert.equal(chrome.tabGroups.groups.size, 1);
  assert.equal(groupOf(chrome, FIRST_TAB), groupOf(chrome, SECOND_TAB));
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [FIRST_TAB, SECOND_TAB]);
});

test("two concurrent tab_opens of two clients make one group each", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  env.port.deliver(request("open-1", "tab_open"));
  env.port.deliver(request("open-2", "tab_open", {}, { client: OTHER_CLIENT }));
  await flush();

  const { chrome } = env;
  assert.equal(chrome.tabGroups.groups.size, 2);
  assert.notEqual(groupOf(chrome, FIRST_TAB), groupOf(chrome, SECOND_TAB));
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [FIRST_TAB]);
  assert.deepEqual(await env.mods.store.getTabs(OTHER_CLIENT), [SECOND_TAB]);
});

test("two windows make two groups with one color", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2", CLIENT, "tab_open_b");

  const { groupCalls } = env.chrome.tabs;
  assert.deepEqual(groupCalls.map((call) => call.createProperties?.windowId), [WINDOW_A, WINDOW_B]);
  const { groups } = env.chrome.tabGroups;
  assert.notEqual(groupOf(env.chrome, first), groupOf(env.chrome, second));
  assert.equal(groups.get(groupOf(env.chrome, first))!.color, groups.get(groupOf(env.chrome, second))!.color);
  assert.deepEqual(session(env).groups[CLIENT], {
    [WINDOW_A]: groupOf(env.chrome, first),
    [WINDOW_B]: groupOf(env.chrome, second),
  });
});

test("a tab that moves inside its own group changes nothing", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  await probe(env, tab);
  const gets = t.mock.method(env.chrome.tabGroups, "get");
  const { writes } = env.chrome.storage.session;

  env.chrome.tabs.onUpdated.fire(tab, { groupId: groupOf(env.chrome, tab) });
  await flush();

  assert.equal(gets.mock.callCount(), 0);
  assert.equal(env.chrome.storage.session.writes, writes);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
});

test("a client keeps its color after client_gone and hello", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const { groups } = env.chrome.tabGroups;
  await open(env, "open-1");
  const first = await open(env, "open-2", OTHER_CLIENT);
  const color = groups.get(groupOf(env.chrome, first))!.color;

  env.port.deliver(clientGone(OTHER_CLIENT));
  await flush();
  await open(env, "open-3", "888"); // A newcomer takes the next color, not this one.
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const second = await open(env, "open-4", OTHER_CLIENT);

  assert.notEqual(groupOf(env.chrome, second), groupOf(env.chrome, first));
  assert.equal(groups.get(groupOf(env.chrome, second))!.color, color);
});

// --- Empty or missing

test("a client with no record gets agent · unknown", async (t) => {
  const env = await bootGroups(t, { hello: false });
  const tab = await open(env, "open");
  assert.equal(groupRecord(env.chrome, tab).title, "agent · unknown");
});

test("onUpdated with no groupId reads nothing", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const { chrome } = env;
  const { reads } = chrome.storage.session;
  const { gets } = chrome.tabs;

  chrome.tabs.onUpdated.fire(tab, { status: "loading" });
  await flush();

  assert.equal(chrome.storage.session.reads, reads);
  assert.equal(chrome.tabs.gets, gets);
});

test("onUpdated for a tab in no set stops at the owner check", async (t) => {
  const env = await bootGroups(t);
  const { gets } = env.chrome.tabs;

  env.chrome.tabs.onUpdated.fire(99, { groupId: NO_GROUP });
  await flush();

  assert.equal(env.chrome.tabs.gets, gets);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
});

test("tabs.onRemoved of an unknown tab changes nothing", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const { writes } = env.chrome.storage.session;

  env.chrome.tabs.onRemoved.fire(99, { windowId: WINDOW_A, isWindowClosing: false });
  await flush();

  assert.equal(env.chrome.storage.session.writes, writes);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(await lostAfterBatch(env), []);
});

test("tabGroups.onRemoved of an unknown id writes nothing", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const { writes } = env.chrome.storage.session;

  env.chrome.tabGroups.onRemoved.fire({ id: USER_GROUP });
  await flush();

  assert.equal(env.chrome.storage.session.writes, writes);
  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_A]: groupOf(env.chrome, tab) });
});

test("client_gone with an empty set calls no detach", async (t) => {
  const env = await bootGroups(t);

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
  assert.deepEqual(session(env).gone, [CLIENT]);
});

test("a first hello with no groups updates no group", async (t) => {
  const env = await bootGroups(t);
  assert.deepEqual(env.chrome.tabGroups.updateCalls, []);
});

// --- Failure

test("a tab-strip failure retries once after the delay", async (t) => {
  const env = await bootGroups(t);
  env.chrome.tabs.failNext("group", TAB_STRIP_TEXT);
  env.port.deliver(request("open", "tab_open"));
  await flush();
  assert.equal(env.chrome.tabs.groupCalls.length, 1);

  await tick(env, STRIP_RETRY_MS - 1);
  assert.equal(env.chrome.tabs.groupCalls.length, 1);

  await tick(env, 1);
  assert.equal(env.chrome.tabs.groupCalls.length, 2);
  assert.equal(responseTo(env.port, "open").result.tab_id, FIRST_TAB);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [FIRST_TAB]);
});

test("a second tab-strip failure gives cdp_error and the tab is not in the set", async (t) => {
  const env = await bootGroups(t);
  env.chrome.tabs.failNext("group", TAB_STRIP_TEXT);
  env.chrome.tabs.failNext("group", TAB_STRIP_TEXT, "json");
  env.port.deliver(request("open", "tab_open"));
  await flush();
  await tick(env, STRIP_RETRY_MS);

  assert.equal(responseTo(env.port, "open").error.code, "cdp_error");
  assert.equal(env.chrome.tabs.groupCalls.length, 2);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
});

test("a tab-strip failure on tabGroups.update retries once", async (t) => {
  const env = await bootGroups(t);
  env.chrome.tabGroups.failNext("update", TAB_STRIP_TEXT);
  env.port.deliver(request("open", "tab_open"));
  await flush();
  assert.equal(env.chrome.tabGroups.updateCalls.length, 1);

  await tick(env, STRIP_RETRY_MS);

  assert.equal(env.chrome.tabGroups.updateCalls.length, 2);
  assert.equal(groupRecord(env.chrome, FIRST_TAB).title, TITLE);
  assert.equal(responseTo(env.port, "open").ok, true);
});

test("a stale group id is forgotten and a new group is made", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const stale = groupOf(env.chrome, first);
  env.chrome.tabGroups.groups.delete(stale); // No event reached the worker.

  const second = await open(env, "open-2");

  const made = groupOf(env.chrome, second);
  assert.notEqual(made, stale);
  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_A]: made });
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [first, second]);
});

test("a stale group id stays forgotten when the new group fails", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const stale = groupOf(env.chrome, first);
  env.chrome.tabs.failNext("group", `No group with id: ${stale}.`);
  env.chrome.tabs.failNext("group", "refused");

  env.port.deliver(request("open-2", "tab_open"));
  await flush();

  assert.equal(responseTo(env.port, "open-2").error.code, "cdp_error");
  assert.deepEqual(await env.mods.store.getGroups(), {});
});

test("tabs.group on a closed tab returns unknown_tab", async (t) => {
  const env = await bootGroups(t);
  env.chrome.tabs.closed.add(FIRST_TAB);

  env.port.deliver(request("open", "tab_open"));
  await flush();

  assert.equal(responseTo(env.port, "open").error.code, "unknown_tab");
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
});

test("a closed tab keeps a known group id", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  env.chrome.tabs.closed.add(SECOND_TAB);

  env.port.deliver(request("open-2", "tab_open"));
  await flush();

  assert.equal(responseTo(env.port, "open-2").error.code, "unknown_tab");
  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_A]: groupOf(env.chrome, first) });
  assert.equal(env.chrome.tabGroups.groups.size, 1);
});

test("a closing tab shows -1, then onRemoved, with no detach call", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  await probe(env, tab);

  env.chrome.debugger.closeTarget(tab);
  env.chrome.closeTab(tab);
  await flush();

  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
  assert.deepEqual(errorsLogged(), []);
});

test("a failed tabGroups.get logs and leaves the set unchanged", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  addGroup(env.chrome, "mine");
  env.chrome.tabGroups.failNext("get", "refused");

  dragInto(env.chrome, tab, USER_GROUP);
  await flush();

  assert.equal(errorsLogged().length, 1);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
});

test("a failed tabs.get that is no close logs and leaves the set unchanged", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  env.chrome.tabs.failNext("get", "refused");

  dragInto(env.chrome, tab, NO_GROUP);
  await flush();

  assert.equal(errorsLogged().length, 1);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
});

test("a failed storage read in the update handler logs and changes nothing", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  env.chrome.storage.session.failGets = 1;

  dragInto(env.chrome, tab, NO_GROUP);
  await flush();

  assert.equal(errorsLogged().length, 1);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
});

test("one failed retitle is logged and the others update", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2", CLIENT, "tab_open_b");
  env.chrome.tabGroups.failNext("update", "refused");

  await sayHello(env, OTHER_NAME);

  const { groups } = env.chrome.tabGroups;
  const titles = [first, second].map((tab) => groups.get(groupOf(env.chrome, tab))!.title);
  assert.deepEqual(titles, [TITLE, `agent · ${OTHER_NAME}`]);
  assert.equal(errorsLogged().length, 1);
});

test("a repeat hello with the same name updates no group", async (t) => {
  const env = await bootGroups(t);
  await open(env, "open");
  const { updateCalls } = env.chrome.tabGroups;
  const before = updateCalls.length;

  await sayHello(env, NAME);

  assert.equal(updateCalls.length, before);
});

test("a retitle retries a tab-strip failure once", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const { updateCalls } = env.chrome.tabGroups;
  const before = updateCalls.length;
  env.chrome.tabGroups.failNext("update", TAB_STRIP_TEXT);

  await sayHello(env, OTHER_NAME);
  assert.equal(updateCalls.length, before + 1);
  await tick(env, STRIP_RETRY_MS);

  assert.equal(updateCalls.length, before + 2);
  const title = groupRecord(env.chrome, tab).title;
  assert.equal(title, `agent · ${OTHER_NAME}`);
  assert.deepEqual(errorsLogged(), []);
});

test("joinGroup for a gone client detaches, returns false, and writes nothing", async (t) => {
  const env = await bootGroups(t);
  env.port.deliver(clientGone());
  await flush();
  env.chrome.debugger.attached.add(FIRST_TAB);

  const joined = await env.mods.group.joinGroup(CLIENT, FIRST_TAB, WINDOW_A);

  assert.equal(joined, false);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [FIRST_TAB]);
  assert.equal(env.chrome.debugger.attached.size, 0);
  assert.equal("tab_sets" in session(env), false);
  assert.equal("groups" in session(env), false);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [FIRST_TAB], "the new group ends with the tab");
  assert.equal(groupOf(env.chrome, FIRST_TAB), NO_GROUP);
  assert.equal(env.chrome.tabGroups.groups.size, 0);
});

// --- Boundaries and races

// afterFirstTitle runs `step` in the turn after the join's title write, so the step
// lands before the set write.
function afterFirstTitle(chrome: FakeChrome, step: () => void) {
  const real = chrome.tabGroups.update;
  chrome.tabGroups.update = async (...args: Parameters<typeof real>) => {
    const group = await real(...args);
    chrome.tabGroups.update = real;
    step();
    return group;
  };
}

test("a tab closed during its join leaves no dead tab in the set", async (t) => {
  const env = await bootGroups(t);
  afterFirstTitle(env.chrome, () => env.chrome.closeTab(FIRST_TAB));

  await open(env, "open");

  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
  assert.equal(env.chrome.action.text, "");
});

test("a tab pulled during its join leaves the set with no session", async (t) => {
  const env = await bootGroups(t);
  afterFirstTitle(env.chrome, () => {
    dragInto(env.chrome, FIRST_TAB, NO_GROUP);
  });

  await open(env, "open");

  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [FIRST_TAB]);
});

test("ten clients wrap the colors", async (t) => {
  const env = await bootGroups(t);
  const colors: string[] = [];
  for (let i = 0; i < 10; i++) {
    const tab = await open(env, `open-${i}`, `${5000 + i}`);
    colors.push(groupRecord(env.chrome, tab).color);
  }
  assert.deepEqual(colors.slice(0, 9), env.mods.group.COLORS);
  assert.equal(new Set(colors.slice(0, 9)).size, 9);
  assert.equal(colors[9], colors[0]);
});

test("an unknown group with this client's title is adopted", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  addGroup(env.chrome, TITLE);

  dragInto(env.chrome, tab, USER_GROUP);
  await flush();

  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_A]: USER_GROUP });
});

test("an unknown group with another title counts as left", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const known = session(env).groups[CLIENT];
  addGroup(env.chrome, "my reading list");

  dragInto(env.chrome, tab, USER_GROUP);
  await flush();

  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [tab]);
  assert.deepEqual(session(env).groups[CLIENT], known);
});

test("a group of another client counts as left", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);
  const gets = t.mock.method(env.chrome.tabGroups, "get");

  dragInto(env.chrome, mine, groupOf(env.chrome, theirs));
  await flush();

  assert.equal(gets.mock.callCount(), 0);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
  assert.deepEqual(await env.mods.store.getTabs(OTHER_CLIENT), [theirs]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [mine]);
});

test("a known id wins over a same-name title", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);

  dragInto(env.chrome, mine, groupOf(env.chrome, theirs));
  await flush();

  assert.deepEqual(await env.mods.store.getTabs(CLIENT), []);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [mine]);
});

test("a stale window entry is corrected by adopt", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const group = groupOf(env.chrome, tab);
  await env.mods.store.adoptGroup(CLIENT, WINDOW_B, group); // A drag there, and back.

  env.chrome.tabs.onUpdated.fire(tab, { groupId: group });
  await flush();

  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_A]: group });
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
});

// Whether Chrome reads -1 for a window in the middle of a drag is not shown. Gate step
// G3 looks for it in PULLED-TAB.
test("a read with window -1 and a known group keeps the window of the group", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open-1");
  const group = groupOf(env.chrome, tab);

  dragInto(env.chrome, tab, group, -1);
  await flush();
  env.chrome.tabs.state.set(tab, { groupId: group, windowId: WINDOW_A });

  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_A]: group });
  const next = await open(env, "open-2");
  assert.equal(groupOf(env.chrome, next), group, "one group in the window");
});

test("a read with a real new window still adopts the group into that window", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const group = groupOf(env.chrome, tab);

  dragInto(env.chrome, tab, group, WINDOW_B);
  await flush();

  assert.deepEqual(session(env).groups[CLIENT], { [WINDOW_B]: group });
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);
});

test("a read with window -1 after a forgotten id writes no key, and a real read adopts", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const group = groupOf(env.chrome, tab);
  await env.mods.store.forgetGroup(group);

  dragInto(env.chrome, tab, group, -1);
  await flush();

  assert.deepEqual(await env.mods.store.getGroups(), {});
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), []);

  dragInto(env.chrome, tab, group, WINDOW_B);
  await flush();

  assert.deepEqual(await env.mods.store.getGroups(), { [CLIENT]: { [WINDOW_B]: group } });
});

test("a late onUpdated after client_gone writes no group id", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  addGroup(env.chrome, TITLE);
  const gate = holdFirst(env.chrome.tabGroups, "get");

  dragInto(env.chrome, tab, USER_GROUP);
  await flush();
  env.port.deliver(clientGone());
  await flush();
  gate.resolve();
  await flush();

  assert.deepEqual(await env.mods.store.getGroups(), {});
  assert.deepEqual(await env.mods.store.getTabSets(), {});
});

test("a hello right after client_gone leaves the client live", async (t) => {
  const env = await bootGroups(t);
  await open(env, "open-1");

  env.port.deliver(clientGone());
  env.port.deliver(daemonHello({ client_name: NAME }));
  await flush();

  assert.deepEqual(session(env).gone, []);
  const tab = await open(env, "open-2");
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [tab]);
});

test("a retitle during a create updates the new group", async (t) => {
  const env = await bootGroups(t);
  const gate = holdFirst(env.chrome.tabGroups, "update"); // The old title is read.
  env.port.deliver(request("open", "tab_open"));
  await flush();

  await sayHello(env, OTHER_NAME);
  gate.resolve();
  await flush();

  const { title } = groupRecord(env.chrome, FIRST_TAB);
  assert.equal(title, `agent · ${OTHER_NAME}`);
});

// --- group_lost and the orphan title (spec 17.3, Events and Orphans)

test("HOP tabs.onRemoved with windowId and isWindowClosing reaches the port as one group_lost frame", async (t) => {
  for (const isWindowClosing of [false, true]) {
    await t.test(`isWindowClosing ${isWindowClosing}`, async (st) => {
      const env = await bootGroups(st);
      const { tabs } = env.chrome;
      const first = await open(env, "open-1");
      const second = await open(env, "open-2");

      // Only the removal event, with no hint before it.
      for (const tabId of [first, second]) {
        tabs.state.delete(tabId);
        tabs.closed.add(tabId);
        tabs.onRemoved.fire(tabId, { windowId: WINDOW_A, isWindowClosing });
      }
      await flush();
      assert.deepEqual(groupLostEvents(env.port), [], "the window of the batch is open");

      await tick(env, LOST_BATCH_MS);
      assert.deepEqual(groupLostEvents(env.port), [groupLost([first, second])]);
    });
  }
});

test("HOP client_gone reaches the group title as disconnected · <name>, with the same color and the tabs open", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const group = groupRecord(env.chrome, tab);
  const { color } = group;

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(env.chrome.tabGroups.updateCalls.at(-1), {
    groupId: group.id,
    properties: { title: GONE_TITLE },
  });
  assert.equal(group.title, GONE_TITLE);
  assert.equal(group.color, color);
  assert.equal(env.chrome.tabs.closed.has(tab), false);
  assert.equal(groupOf(env.chrome, tab), group.id);
});

// As after tabGroups.onRemoved of a group move, before the reconcile adopts the id, or
// a second group of the client in one window: the store names no group, a set tab is in it.
for (const end of ["client_gone", "a port loss"] as const) {
  test(`${end} retitles a group of a set tab that the groups key no longer names`, async (t) => {
    const env = await bootGroups(t);
    const tab = await open(env, "open");
    const group = groupRecord(env.chrome, tab);
    await env.mods.store.forgetGroup(group.id);
    assert.deepEqual(await env.mods.store.getGroups(), {});

    if (end === "client_gone") env.port.deliver(clientGone());
    else env.port.close();
    await flush();

    assert.equal(group.title, GONE_TITLE);
    assert.equal(
      env.chrome.tabGroups.updateCalls.filter(({ groupId }) => groupId === group.id).length,
      2,
      "the make and one retitle",
    );
  });
}

test("the person's close of a group of two gives one group_lost with both tab ids and the client", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2");

  env.chrome.closeTab(first);
  env.chrome.closeTab(second);

  assert.deepEqual(await lostAfterBatch(env), [groupLost([first, second])]);
  assert.deepEqual(await env.mods.store.getTabSets(), {});
});

test("an ungroup of the last tab by the person gives one group_lost, and the tab stays open", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");

  await env.chrome.tabs.ungroup(tab);

  assert.deepEqual(await lostAfterBatch(env), [groupLost([tab])]);
  assert.equal(env.chrome.tabs.closed.has(tab), false);
  assert.deepEqual(await env.mods.store.getTabSets(), {});
});

test("a close of one tab of a group of two gives no group_lost, and the later close of the other gives one with only that tab", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2");

  env.chrome.closeTab(first);
  assert.deepEqual(await lostAfterBatch(env), []);

  env.chrome.closeTab(second);
  assert.deepEqual(await lostAfterBatch(env), [groupLost([second])]);
});

test("a close with no removeInfo still gives group_lost", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");

  env.chrome.closeTab(tab, null);

  assert.deepEqual(await lostAfterBatch(env), [groupLost([tab])]);
});

// A replaced tab keeps the two memory maps of the group code (R17, D78; #251): the group of
// a set tab (places) and the followed popups with no group (popupTabs).

test("R17 after a replace of a tab in a group, a close of the other tab gives no group_lost, and a close of the new id gives one with the new id", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2");
  const added = env.chrome.discardTab(first);
  await flush();

  env.chrome.closeTab(second);
  assert.deepEqual(await lostAfterBatch(env), [], "the group still holds the replaced tab");

  env.chrome.closeTab(added);
  assert.deepEqual(await lostAfterBatch(env), [groupLost([added])]);
});

test("R17 D20 a followed popup with no group stays in the set after a replace: a group event of the new id keeps it, and its URL change moves the host", async (t) => {
  const env = await bootGroups(t);
  const { chrome } = env;
  chrome.tabs.state.set(POPUP_TAB, { groupId: NO_GROUP, windowId: POPUP_WINDOW });
  chrome.tabs.failNext("group", GROUP_REFUSED);
  assert.equal(await env.mods.group.followTab(CLIENT, POPUP_TAB, POPUP_URL), "joined");

  const added = chrome.discardTab(POPUP_TAB);
  await flush();
  assert.deepEqual(tabSets(env)[CLIENT], [added]);
  assert.deepEqual(session(env).popups, { [added]: "127.0.0.1:8765" });

  chrome.tabs.onUpdated.fire(added, { groupId: NO_GROUP });
  chrome.tabs.onUpdated.fire(added, { url: "http://localhost:9000/next" });
  await flush();

  assert.deepEqual(tabSets(env)[CLIENT], [added]);
  assert.deepEqual(session(env).popups, { [added]: "localhost:9000" });
});

test("a port loss gives each group disconnected · <name> and queries no groups", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);
  const colors = [mine, theirs].map((tab) => groupRecord(env.chrome, tab).color);
  let queries = 0;
  const query = env.chrome.tabGroups.query;
  env.chrome.tabGroups.query = async (queryInfo: object) => {
    queries++;
    return query(queryInfo);
  };

  env.port.close();
  await flush();

  const after = [mine, theirs].map((tab) => groupRecord(env.chrome, tab));
  assert.deepEqual(
    after.map(({ title }) => title),
    [GONE_TITLE, `disconnected · ${OTHER_NAME}`],
  );
  assert.deepEqual(after.map(({ color }) => color), colors);
  assert.equal(queries, 0);
  assert.equal(env.chrome.tabs.closed.size, 0);
  assert.deepEqual(errorsLogged(), []);
});

test("a worker start gives each stored group disconnected · <name> once", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const group = groupRecord(env.chrome, tab);
  const before = env.chrome.tabGroups.updateCalls.length;

  await restart(env);

  assert.deepEqual(env.chrome.tabGroups.updateCalls.slice(before), [
    { groupId: group.id, properties: { title: GONE_TITLE } },
  ]);
  assert.equal(group.title, GONE_TITLE);
  assert.equal(env.chrome.tabs.closed.has(tab), false);
});

test("a new daemon with the same name gets a new group and does not adopt the disconnected group", async (t) => {
  const env = await bootGroups(t);
  const old = await open(env, "open-1");
  const orphan = groupRecord(env.chrome, old);
  env.port.deliver(clientGone());
  await flush();
  assert.equal(orphan.title, GONE_TITLE);

  await sayHello(env, NAME, OTHER_CLIENT);
  const fresh = await open(env, "open-2", OTHER_CLIENT);
  const made = groupRecord(env.chrome, fresh);
  assert.notEqual(made.id, orphan.id);
  assert.equal(made.title, TITLE);

  // The person drags the new tab into the orphan group: its title is not this client's.
  dragInto(env.chrome, fresh, orphan.id);
  await flush();

  assert.deepEqual(await env.mods.store.getTabSets(), {});
  assert.equal(orphan.title, GONE_TITLE);
  assert.deepEqual(await lostAfterBatch(env), [groupLost([fresh], OTHER_CLIENT)]);
});

test("a client named disconnected gets agent · disconnected, and after client_gone disconnected · disconnected", async (t) => {
  const env = await bootGroups(t, { hello: false });
  await sayHello(env, "disconnected");
  const tab = await open(env, "open");
  const group = groupRecord(env.chrome, tab);
  assert.equal(group.title, "agent · disconnected");

  env.port.deliver(clientGone());
  await flush();

  assert.equal(group.title, "disconnected · disconnected");
});

test("a hello after client_gone does not change the disconnected title", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  env.port.deliver(clientGone());
  await flush();

  await sayHello(env, OTHER_NAME);

  assert.equal(groupRecord(env.chrome, tab).title, GONE_TITLE);
});

test("client_gone with no client record gives disconnected · unknown", async (t) => {
  const env = await bootGroups(t, { hello: false });
  const tab = await open(env, "open");

  env.port.deliver(clientGone());
  await flush();

  assert.equal(groupRecord(env.chrome, tab).title, "disconnected · unknown");
});

test("client_gone with an empty set updates no group", async (t) => {
  const env = await bootGroups(t);
  const before = env.chrome.tabGroups.updateCalls.length;

  env.port.deliver(clientGone());
  await flush();

  assert.equal(env.chrome.tabGroups.updateCalls.length, before);
});

test("a popup window that closes itself gives no group_lost", async (t) => {
  for (const isWindowClosing of [false, true]) {
    await t.test(`isWindowClosing ${isWindowClosing}`, async (st) => {
      const env = await bootGroups(st);
      const tab = await open(env, "open-p", CLIENT, "tab_open_p");
      assert.equal(groupRecord(env.chrome, tab).windowId, POPUP_WINDOW);

      env.chrome.closeTab(tab, { isWindowClosing });
      env.chrome.closeWindow(POPUP_WINDOW);

      assert.deepEqual(await lostAfterBatch(env), []);
      assert.deepEqual(await env.mods.store.getTabSets(), {});
      env.port.deliver(request("after", "act", { tab_id: tab }));
      await flush();
      assert.equal(responseTo(env.port, "after").error.code, "unknown_tab");
      assert.deepEqual(errorsLogged(), []);
    });
  }
});

test("a popup group and a normal group closed in one window of time: only the normal group gives group_lost", async (t) => {
  const env = await bootGroups(t);
  const normal = await open(env, "open-1");
  const popup = await open(env, "open-p", CLIENT, "tab_open_p");

  env.chrome.closeTab(popup, { isWindowClosing: true });
  env.chrome.closeWindow(POPUP_WINDOW);
  env.chrome.closeTab(normal);

  assert.deepEqual(await lostAfterBatch(env), [groupLost([normal])]);
});

test("a client_gone during the join of a new group leaves no agent · title, and the tab is ungrouped and open", async (t) => {
  const env = await bootGroups(t);
  const gate = holdFirst(env.chrome.tabs, "group");
  env.port.deliver(request("late", "late_open"));
  await flush();

  env.port.deliver(clientGone());
  await flush();
  gate.resolve();
  await flush();

  assert.equal(responseTo(env.port, "late").result.joined, false);
  const titles = [...env.chrome.tabGroups.groups.values()].map(({ title }) => title);
  assert.equal(titles.includes(TITLE), false);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [LATE_TAB]);
  assert.equal(groupOf(env.chrome, LATE_TAB), NO_GROUP);
  assert.equal(env.chrome.tabs.closed.has(LATE_TAB), false);
  assert.deepEqual(await lostAfterBatch(env), []);
});

test("a client_gone during a join into a known group ungroups the tab, and the group shows disconnected", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open");
  const group = groupRecord(env.chrome, first);
  const gate = holdFirst(env.chrome.tabs, "group");
  env.port.deliver(request("late", "late_open"));
  await flush();

  env.port.deliver(clientGone());
  await flush();
  gate.resolve();
  await flush();

  assert.equal(responseTo(env.port, "late").result.joined, false);
  assert.equal(group.title, GONE_TITLE);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [LATE_TAB]);
  assert.equal(groupOf(env.chrome, LATE_TAB), NO_GROUP);
  assert.equal(groupOf(env.chrome, first), group.id);
  assert.equal(env.chrome.tabs.closed.has(LATE_TAB), false);
});

test("a pulled tab of a group of two gives no group_lost", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  await open(env, "open-2");

  env.chrome.pullTab(first);

  assert.deepEqual(await lostAfterBatch(env), []);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [SECOND_TAB]);
});

test("a drag of the last tab into a group of the user gives one group_lost", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  addGroup(env.chrome, "my list");

  dragInto(env.chrome, tab, USER_GROUP);

  assert.deepEqual(await lostAfterBatch(env), [groupLost([tab])]);
});

test("a drag of the last tab into a group of another client gives one group_lost", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);

  dragInto(env.chrome, mine, groupOf(env.chrome, theirs));

  assert.deepEqual(await lostAfterBatch(env), [groupLost([mine])]);
  assert.deepEqual(await env.mods.store.getTabSets(), { [OTHER_CLIENT]: [theirs] });
});

test("removals inside the window give one event, and a close of another group gives its own", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2");
  const other = await open(env, "open-b", CLIENT, "tab_open_b");

  env.chrome.closeTab(first);
  await flush();
  await tick(env, LOST_BATCH_MS / 2);
  env.chrome.closeTab(second);
  await flush();
  await tick(env, LOST_BATCH_MS / 2 - 1);
  assert.deepEqual(groupLostEvents(env.port), []);
  await tick(env, 1);
  assert.deepEqual(groupLostEvents(env.port), [groupLost([first, second])]);
  assert.deepEqual(await env.mods.store.getTabs(CLIENT), [other], "the group of window B stays");

  env.chrome.closeTab(other);
  assert.deepEqual(await lostAfterBatch(env), [groupLost([first, second]), groupLost([other])]);
});

test("a window close with groups of two clients gives one group_lost for each client", async (t) => {
  const env = await bootGroups(t);
  await sayHello(env, OTHER_NAME, OTHER_CLIENT);
  const mine = await open(env, "open-1");
  const theirs = await open(env, "open-2", OTHER_CLIENT);

  for (const tab of [mine, theirs]) env.chrome.closeTab(tab, { isWindowClosing: true });
  env.chrome.closeWindow(WINDOW_A);

  assert.deepEqual(await lostAfterBatch(env), [groupLost([mine]), groupLost([theirs], OTHER_CLIENT)]);
});

test("a group close just before client_gone sends no group_lost for that client", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");

  env.chrome.closeTab(tab);
  env.port.deliver(clientGone());

  assert.deepEqual(await lostAfterBatch(env), []);
});

test("a group close just before a port loss sends nothing, also on the next port", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  const old = env.port;

  env.chrome.closeTab(tab);
  await flush();
  old.close();
  await lostAfterBatch(env);
  await tick(env, 1_000); // The retry opens the next port.

  assert.notEqual(env.port, old);
  assert.deepEqual(groupLostEvents(old), []);
  assert.deepEqual(groupLostEvents(env.port), []);
});

test("a failed window read counts as a normal window and is logged", async (t) => {
  const env = await bootGroups(t);
  env.chrome.windows.failNext("get", "refused");
  const tab = await open(env, "open-p", CLIENT, "tab_open_p");
  assert.equal(errorsLogged().length, 1);

  env.chrome.closeTab(tab);

  assert.deepEqual(await lostAfterBatch(env), [groupLost([tab])], "a loss is still told");
});

test("a read of a gone window is not logged", async (t) => {
  const env = await bootGroups(t);
  env.chrome.windows.list = env.chrome.windows.list.filter(({ id }) => id !== WINDOW_B);

  await open(env, "open-b", CLIENT, "tab_open_b");

  assert.deepEqual(errorsLogged(), []);
});

test("a client_gone retitle retries a busy strip once", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  env.chrome.tabGroups.failNext("update", TAB_STRIP_TEXT);

  env.port.deliver(clientGone());
  await flush();
  assert.equal(groupRecord(env.chrome, tab).title, TITLE);
  await tick(env, STRIP_RETRY_MS);

  assert.equal(groupRecord(env.chrome, tab).title, GONE_TITLE);
  assert.deepEqual(errorsLogged(), []);
});

test("a group that is gone before client_gone logs nothing", async (t) => {
  const env = await bootGroups(t);
  const tab = await open(env, "open");
  env.chrome.tabGroups.groups.delete(groupOf(env.chrome, tab)); // No event came yet.

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(errorsLogged(), []);
});

test("a refused retitle is logged, and the other groups still change", async (t) => {
  const env = await bootGroups(t);
  const first = await open(env, "open-1");
  const other = await open(env, "open-b", CLIENT, "tab_open_b");
  env.chrome.tabGroups.failNext("update", "refused");

  env.port.deliver(clientGone());
  await flush();

  const titles = [first, other].map((tab) => groupRecord(env.chrome, tab).title);
  assert.deepEqual(titles.toSorted(), [TITLE, GONE_TITLE].toSorted());
  assert.equal(errorsLogged().length, 1);
});

// --- The hook of dropTab (#249; plan R17): a prompt and a handover end when their tab
// leaves its set, by a close or by a leave of reconcile.

test("an onTabDropped hook gets the tab id and the owner once, for a close and for a leave, and not for a tab with no owner", async (t) => {
  const env = await bootGroups(t);
  const drops: unknown[] = [];
  env.mods.groupLost.onTabDropped((drop: unknown) => void drops.push(drop));
  const closed = await open(env, "open-1");
  const left = await open(env, "open-2");

  env.chrome.closeTab(closed);
  await flush();
  assert.deepEqual(drops, [{ tabId: closed, owner: CLIENT }]);

  dragInto(env.chrome, left, NO_GROUP);
  await flush();
  assert.deepEqual(drops, [{ tabId: closed, owner: CLIENT }, { tabId: left, owner: CLIENT }]);
  assert.equal(env.chrome.tabs.state.has(left), true, "the tab stays open");

  env.chrome.closeTab(left); // No longer in a set.
  await flush();
  assert.equal(drops.length, 2);
});
