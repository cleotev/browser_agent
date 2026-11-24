// New tabs and popups (#136, #202, #227; spec 17.3, New tabs; D19, D20, D45): the source
// rule of the navigation target, the D20 fallback, and the ungroup of a tab that Chrome put
// in an agent group with no agent call, driven by the tab events of the fake Chrome
// (fake_chrome.ts openFrom). The act and the navigate here are test tools that the test
// holds open or lets end, so a tab can come during a call or after it. Date is on the fake
// clock. act.test.ts drives the real act and its `new_tab`.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { STRIP_RETRY_MS } from "../dist/group.js";
import { FOLLOW_MS, TARGET_WAIT_MS } from "../dist/new_tab.js";
import {
  bootWorker,
  CLIENT,
  clientGone,
  type Env,
  errorsLogged,
  FIRST_WINDOW,
  flush,
  GROUP_REFUSED,
  lostAfterBatch,
  NO_GROUP,
  openBlank,
  openPanel,
  request,
  responseTo,
  sayHello,
  sayLists,
  tabSets,
  tick,
} from "./fake_chrome.ts";
import { find, textsOf } from "./fake_dom.ts";
import { TAB_STRIP_TEXT } from "./support.ts";

const PAGE = "http://127.0.0.1:8765/m2/popup_open.html";
const OTHER_CLIENT = "777";
const PERSON_TAB = 77;

type Run = { env: Env; agent: number; end: () => Promise<void> };

// bootNewTabs gives an agent tab of "hermes" on a local page, in its group, and test
// act and navigate tools that answer only at `end`, in call order.
async function bootNewTabs(t: TestContext): Promise<Run> {
  const held: (() => void)[] = [];
  const hold = () => new Promise((resolve) => held.push(() => resolve({ result: {} })));
  const env = await bootWorker(t, {
    clock: true,
    after: ({ dispatch }) => {
      dispatch.registerTool("act", hold);
      dispatch.registerTool("navigate", hold);
    },
  });
  await sayHello(env, "hermes");
  const agent = await openBlank(env, "open-agent");
  onPage(env, agent);
  const end = async () => {
    held.shift()!();
    await flush();
  };
  return { env, agent, end };
}

// The tab is on PAGE, whose site has a saved answer (TEST_SITES), so an act passes the step site.
function onPage(env: Env, tabId: number) {
  env.chrome.tabs.state.set(tabId, { ...env.chrome.tabs.state.get(tabId)!, url: PAGE });
}

async function start({ env, agent }: Run, id: string, tool = "act", tabId = agent, client = CLIENT) {
  env.port.deliver(request(id, tool, { tab_id: tabId, action: "click", ref: "e1" }, { client }));
  await flush();
}

// A tab that the person has, in no set.
function personTab(env: Env) {
  env.chrome.tabs.state.set(PERSON_TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE });
  return PERSON_TAB;
}

function followed(env: Env, tabId: number, client = CLIENT) {
  return (tabSets(env)[client] ?? []).includes(tabId);
}

function grouped(env: Env, tabId: number) {
  return env.chrome.tabs.groupCalls.some(({ tabIds }) => tabIds === tabId);
}

// The group of the agent tab, which tab_open made.
function agentGroup({ env, agent }: Run) {
  const { groupId } = env.chrome.tabs.state.get(agent)!;
  assert.notEqual(groupId, NO_GROUP);
  return groupId;
}

function groupOf(env: Env, tabId: number) {
  return env.chrome.tabs.state.get(tabId)!.groupId;
}

// The tab of the panel line of each client (spec 17.3, New tabs, #227).
function leftGroup(env: Env) {
  return env.chrome.storage.session.data.left_group;
}

const leftNote = (tabId: number) => `Tab ${tabId} left the group: no agent call opened it.`;

// --- The rule (D19, D45)

test("a tab during an open act is followed and joins the group of the client in its window", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");

  const tab = env.chrome.openFrom(agent);
  await flush();

  assert.equal(followed(env, tab), true);
  assert.equal(env.chrome.tabs.state.get(tab)!.groupId, env.chrome.tabs.state.get(agent)!.groupId);
  await run.end();
  assert.equal(responseTo(env.port, "act").ok, true);
});

test("R13 a tab that an agent tab opens with a blocked first URL is not followed and is closed, and one with an allowed URL is followed", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await sayLists(env, { block: [{ host: "blocked.example", source: "user" }] });
  await start(run, "act");

  const refused = env.chrome.openFrom(agent, { url: "https://www.blocked.example/x" });
  const allowed = env.chrome.openFrom(agent);
  await flush();

  assert.deepEqual(env.chrome.tabs.removeCalls, [refused]);
  assert.equal(env.chrome.tabs.closed.has(refused), true);
  assert.equal(followed(env, refused), false);
  assert.equal(followed(env, allowed), true);
  await run.end();
  assert.equal(responseTo(env.port, "act").ok, true);
});

test("a tab during an open navigate is followed", async (t) => {
  const run = await bootNewTabs(t);
  await start(run, "nav", "navigate");

  const tab = run.env.chrome.openFrom(run.agent);
  await flush();

  assert.equal(followed(run.env, tab), true);
});

test("a tab 11 seconds after the last act on its source is not followed, and one 9 seconds after it is", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act-1");
  await run.end();
  await tick(env, FOLLOW_MS + 1_000);

  const late = env.chrome.openFrom(agent);
  await flush();

  assert.equal(followed(env, late), false);
  assert.equal(grouped(env, late), false);

  await start(run, "act-2");
  await run.end();
  await tick(env, FOLLOW_MS - 1_000);
  const soon = env.chrome.openFrom(agent);
  await flush();

  assert.equal(followed(env, soon), true);
});

// The event case of the G1 run (spec 17.3, New tabs, the record of #202). act.test.ts has
// it with the real act and new_tab.
test("UC18 a target=_blank tab whose openerTabId is the active tab of the person is followed by the source of its navigation target, and keeps the agent group with no second group call", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const { groupId } = env.chrome.tabs.state.get(agent)!; // tab_open grouped it.
  assert.notEqual(groupId, NO_GROUP);
  await start(run, "act");

  const tab = env.chrome.openFrom(agent, { opener: personTab(env), groupId });
  await flush();

  assert.equal(followed(env, tab), true);
  assert.equal(env.chrome.tabs.state.get(tab)!.groupId, groupId);
  assert.equal(grouped(env, tab), false, "no tabs.group call for the new tab");
});

test("a tab that a tab of the person opens is not followed, also during an act", async (t) => {
  const run = await bootNewTabs(t);
  const { env } = run;
  await start(run, "act");

  const tab = env.chrome.openFrom(personTab(env));
  await flush();

  assert.equal(followed(env, tab), false);
  assert.equal(grouped(env, tab), false);
});

// A guard: onCreated alone, as for a Cmd+T of the person with the agent tab in front (I10),
// follows nothing.
test("a tab with no navigation target (Cmd+T) is not followed", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");

  const tab = env.chrome.openFrom(agent, { target: false });
  await flush();

  assert.equal(followed(env, tab), false);
  assert.equal(grouped(env, tab), false);
});

test("a navigation target whose source is a tab of the person, or an agent tab of another client with no act, is not followed during an act on the agent tab", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await sayHello(env, "codex", OTHER_CLIENT);
  const other = await openBlank(env, "open-other", OTHER_CLIENT);
  await start(run, "act");

  const fromOther = env.chrome.openFrom(agent, { source: other });
  const fromPerson = env.chrome.openFrom(agent, { source: personTab(env) });
  await flush();

  for (const tab of [fromOther, fromPerson]) {
    assert.equal(followed(env, tab), false);
    assert.equal(followed(env, tab, OTHER_CLIENT), false);
  }
});

test("a tab whose source is an agent tab of another client with an open act joins the set of that client, not the set of the client of its opener", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await sayHello(env, "codex", OTHER_CLIENT);
  const other = await openBlank(env, "open-other", OTHER_CLIENT);
  onPage(env, other);
  await start(run, "act");
  await start(run, "act-other", "act", other, OTHER_CLIENT);

  const tab = env.chrome.openFrom(other, { opener: agent });
  await flush();

  assert.equal(followed(env, tab, OTHER_CLIENT), true);
  assert.equal(followed(env, tab), false);
});

test("a tab that closes before its join is not followed, and nothing is logged", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");

  const tab = env.chrome.openFrom(agent);
  env.chrome.closeTab(tab);
  await flush();

  assert.equal(followed(env, tab), false);
  assert.deepEqual(errorsLogged(), []);
});

// --- The popup fallback (D20)

test("D20 a refused group in a popup keeps the tab in the set with no group: tab_list lists it, the panel key has its host, and its close sends no group_lost", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");
  env.chrome.tabs.failNext("group", GROUP_REFUSED);

  const popup = env.chrome.openFrom(agent, { popup: true });
  await flush();

  assert.equal(followed(env, popup), true);
  assert.equal(env.chrome.tabs.state.get(popup)!.groupId, NO_GROUP);
  assert.deepEqual(env.chrome.storage.session.data.popups, { [popup]: "127.0.0.1:8765" });
  assert.deepEqual(errorsLogged().map(({ message }: Error) => message), [GROUP_REFUSED]);
  env.port.deliver(request("list", "tab_list"));
  await flush();
  const listed = responseTo(env.port, "list").result.result.tabs;
  assert.deepEqual(listed.map(({ tab_id }: { tab_id: number }) => tab_id), [agent, popup]);

  // A group event of the tab keeps it, and a URL change moves its host.
  env.chrome.tabs.onUpdated.fire(popup, { groupId: NO_GROUP });
  env.chrome.tabs.onUpdated.fire(popup, { url: "http://localhost:9000/next" });
  await flush();
  assert.equal(followed(env, popup), true);
  assert.deepEqual(env.chrome.storage.session.data.popups, { [popup]: "localhost:9000" });

  env.chrome.closeTab(popup, { isWindowClosing: true });
  assert.deepEqual(await lostAfterBatch(env), []);
  assert.equal(followed(env, popup), false);
  assert.deepEqual(env.chrome.storage.session.data.popups, {});
});

test("D20 a popup that closes while Chrome refuses its group does not stay in the set", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");
  env.chrome.tabs.group = async ({ tabIds }: { tabIds: number }) => {
    env.chrome.closeTab(tabIds);
    throw new Error(GROUP_REFUSED);
  };

  const popup = env.chrome.openFrom(agent, { popup: true });
  await flush();

  assert.equal(followed(env, popup), false);
  assert.deepEqual(env.chrome.storage.session.data.popups, {});
});

test("a refused group in a normal window does not follow the tab", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");
  env.chrome.tabs.failNext("group", GROUP_REFUSED); // The join of the known group.
  env.chrome.tabs.failNext("group", GROUP_REFUSED); // The new group.

  const tab = env.chrome.openFrom(agent);
  await flush();

  assert.equal(followed(env, tab), false);
  assert.equal("popups" in env.chrome.storage.session.data, false);
});

// --- A tab in an agent group that no set takes (#227; spec 17.3, New tabs, decision of
// 2026-11-21). Chrome puts a target=_blank tab in the group of its source tab, and a Cmd+T
// next to a grouped tab in that group (I10, the record of #202).

test("#227 a target=_blank tab that Chrome put in the agent group, from the agent tab 11 seconds after the last act, leaves the group with one tabs.ungroup, and the block of the client says so", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  await start(run, "act");
  await run.end();
  await tick(env, FOLLOW_MS + 1_000);

  const tab = env.chrome.openFrom(agent, { groupId });
  await flush();

  assert.equal(followed(env, tab), false);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [tab]);
  assert.equal(groupOf(env, tab), NO_GROUP);
  assert.equal(groupOf(env, agent), groupId, "the agent tab keeps its group");
  assert.deepEqual(leftGroup(env), { [CLIENT]: tab });
  const doc = await openPanel(env);
  const note = find(doc.body, "dd", leftNote(tab));
  assert.ok(note, `no panel line ${leftNote(tab)}:\n${textsOf(doc.body).join("\n")}`);
  assert.deepEqual(errorsLogged(), []);
});

test("#227 a tab that Chrome put in the agent group with no navigation target (Cmd+T) leaves the group after TARGET_WAIT_MS, also during an act", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  await start(run, "act");

  const tab = env.chrome.openFrom(agent, { groupId, target: false });
  await flush();
  await tick(env, TARGET_WAIT_MS - 1);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [], "no ungroup before the limit");
  assert.equal(leftGroup(env), undefined);
  await tick(env, 1);

  assert.equal(followed(env, tab), false);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [tab]);
  assert.equal(groupOf(env, tab), NO_GROUP);
  assert.deepEqual(leftGroup(env), { [CLIENT]: tab });
  const doc = await openPanel(env);
  assert.ok(find(doc.body, "dd", leftNote(tab)), textsOf(doc.body).join("\n"));
});

test("#227 a followed tab in the agent group gets no ungroup, and a tab of the same group that no call opened does", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  await start(run, "act");

  const kept = env.chrome.openFrom(agent, { groupId });
  const stray = env.chrome.openFrom(agent, { groupId, target: false });
  await flush();
  await tick(env, TARGET_WAIT_MS);

  assert.equal(followed(env, kept), true);
  assert.equal(groupOf(env, kept), groupId);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [stray], "only the tab that no call opened");
  assert.deepEqual(leftGroup(env), { [CLIENT]: stray });
  await run.end();
  assert.equal(responseTo(env.port, "act").ok, true);
});

test("#227 a navigation target that comes before onCreated decides: a followed tab keeps its group, and a tab that the rule does not take leaves it with no wait", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  await start(run, "act");

  const kept = env.chrome.openFrom(agent, { groupId, targetFirst: true });
  await flush();
  assert.equal(followed(env, kept), true);
  assert.equal(groupOf(env, kept), groupId);
  await run.end();
  await tick(env, FOLLOW_MS + 1_000);

  const stray = env.chrome.openFrom(agent, { groupId, targetFirst: true });
  await flush();

  assert.equal(followed(env, stray), false);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [stray], "the late tab leaves with no wait, the followed tab stays");
  assert.deepEqual(leftGroup(env), { [CLIENT]: stray });
  assert.deepEqual(errorsLogged(), []);
});

test("#227 a tab in a group of the person, or in no group, gets no ungroup, and a tab in the agent group that no call opened does", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  const person = personTab(env);
  const personGroup = await env.chrome.tabs.group({ tabIds: person, createProperties: { windowId: FIRST_WINDOW } });
  await flush();

  const inPersonGroup = env.chrome.openFrom(person, { groupId: personGroup });
  const inNoGroup = env.chrome.openFrom(agent);
  const stray = env.chrome.openFrom(agent, { groupId, target: false });
  await flush();
  await tick(env, TARGET_WAIT_MS);

  assert.equal(groupOf(env, inPersonGroup), personGroup);
  assert.equal(groupOf(env, inNoGroup), NO_GROUP);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [stray]);
  assert.deepEqual(leftGroup(env), { [CLIENT]: stray });
});

test("#227 a tab that closes or leaves the agent group before the limit gets no ungroup, and nothing is logged", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);

  const closed = env.chrome.openFrom(agent, { groupId, target: false });
  const moved = env.chrome.openFrom(agent, { groupId, target: false });
  const stray = env.chrome.openFrom(agent, { groupId, target: false });
  env.chrome.closeTab(closed);
  env.chrome.pullTab(moved);
  await flush();
  await tick(env, TARGET_WAIT_MS);

  assert.deepEqual(env.chrome.tabs.ungroupCalls, [stray], "only the tab that stayed in the group");
  assert.deepEqual(leftGroup(env), { [CLIENT]: stray });
  assert.deepEqual(errorsLogged(), []);
});

test("#227 a navigation target that the rule takes after the ungroup joins the group again", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  await start(run, "act");
  const tab = env.chrome.openFrom(agent, { groupId, target: false });
  await flush();
  await tick(env, TARGET_WAIT_MS);
  assert.deepEqual(env.chrome.tabs.ungroupCalls, [tab]);

  env.chrome.fireTarget(agent, tab);
  await flush();

  assert.equal(followed(env, tab), true);
  assert.equal(groupOf(env, tab), groupId);
});

test("#227 the ungroup retries a busy tab strip once", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  env.chrome.tabs.failNext("ungroup", TAB_STRIP_TEXT);

  const tab = env.chrome.openFrom(agent, { groupId, target: false });
  await flush();
  await tick(env, TARGET_WAIT_MS);
  assert.equal(groupOf(env, tab), groupId);
  await tick(env, STRIP_RETRY_MS);

  assert.deepEqual(env.chrome.tabs.ungroupCalls, [tab, tab]);
  assert.equal(groupOf(env, tab), NO_GROUP);
  assert.deepEqual(leftGroup(env), { [CLIENT]: tab });
  assert.deepEqual(errorsLogged(), []);
});

test("#227 a refused ungroup is logged and writes no panel line", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const groupId = agentGroup(run);
  env.chrome.tabs.failNext("ungroup", "Some other refusal.");

  const tab = env.chrome.openFrom(agent, { groupId, target: false });
  await flush();
  await tick(env, TARGET_WAIT_MS);

  assert.equal(groupOf(env, tab), groupId);
  assert.equal(leftGroup(env), undefined);
  assert.deepEqual(errorsLogged().map(({ message }: Error) => message), ["Some other refusal."]);
});

test("#227 the panel line of a client goes with its set at client_gone", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const tab = env.chrome.openFrom(agent, { groupId: agentGroup(run), target: false });
  await flush();
  await tick(env, TARGET_WAIT_MS);
  assert.deepEqual(leftGroup(env), { [CLIENT]: tab });

  env.port.deliver(clientGone());
  await flush();

  assert.deepEqual(leftGroup(env), {});
});
