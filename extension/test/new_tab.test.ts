// New tabs and popups (#136, #202; spec 17.3, New tabs; D19, D20, D45): the source rule
// of the navigation target, and the D20 fallback, driven by the tab events of the fake
// Chrome (fake_chrome.ts openFrom). The act and the navigate here are test tools that
// the test holds open or lets end, so a tab can come during a call or after it. Date is
// on the fake clock. act.test.ts drives the real act and its `new_tab`.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { FOLLOW_MS } from "../dist/new_tab.js";
import {
  bootWorker,
  CLIENT,
  type Env,
  errorsLogged,
  FIRST_WINDOW,
  flush,
  lostAfterBatch,
  NO_GROUP,
  openBlank,
  request,
  responseTo,
  sayHello,
  tabSets,
  tick,
} from "./fake_chrome.ts";

const PAGE = "http://127.0.0.1:8765/m2/popup_open.html";
const OTHER_CLIENT = "777";
const PERSON_TAB = 77;
// The text of a refusal is from general knowledge; I10 saw no refusal.
const REFUSED = "Grouping is not supported by tabs in this window.";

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
  env.chrome.tabs.state.set(agent, { ...env.chrome.tabs.state.get(agent)!, url: PAGE }); // The act guard.
  const end = async () => {
    held.shift()!();
    await flush();
  };
  return { env, agent, end };
}

async function start({ env, agent }: Run, id: string, tool = "act") {
  env.port.deliver(request(id, tool, { tab_id: agent, action: "click", ref: "e1" }));
  await flush();
}

// A tab that the person has, in no set.
function personTab(env: Env) {
  env.chrome.tabs.state.set(PERSON_TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE });
  return PERSON_TAB;
}

function followed(env: Env, tabId: number) {
  return (tabSets(env)[CLIENT] ?? []).includes(tabId);
}

function grouped(env: Env, tabId: number) {
  return env.chrome.tabs.groupCalls.some(({ tabIds }) => tabIds === tabId);
}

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

// The event case of the G1 run (the record of #202, Chrome 158.0.8127.36): the agent tab
// is in the back, so onCreated names the active tab of the person as the opener, and
// Chrome puts the new tab in the agent group. The rule of #136 read the opener and did
// not follow it.
test("UC18 a target=_blank tab whose openerTabId is the active tab of the person is followed by the source of its navigation target, and keeps the agent group with no second group call", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  const { groupId } = env.chrome.tabs.state.get(agent)!; // tab_open grouped it.
  assert.notEqual(groupId, NO_GROUP);
  const groupCalls = env.chrome.tabs.groupCalls.length;
  await start(run, "act");

  const tab = env.chrome.openFrom(agent, { opener: personTab(env), groupId });
  await flush();

  assert.equal(followed(env, tab), true);
  assert.equal(env.chrome.tabs.state.get(tab)!.groupId, groupId);
  assert.equal(env.chrome.tabs.groupCalls.length, groupCalls, "no tabs.group call for the new tab");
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

test("a tab with an agent tab as its opener and no navigation target (Cmd+T) is not followed", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");

  const tab = env.chrome.openFrom(agent, { target: false });
  await flush();
  await tick(env, FOLLOW_MS);

  assert.equal(followed(env, tab), false);
  assert.equal(grouped(env, tab), false);
});

test("the navigation target follows the tab before or after onCreated", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");

  const first = env.chrome.openFrom(agent, { targetFirst: true });
  const second = env.chrome.openFrom(agent);
  await flush();

  assert.equal(followed(env, first), true);
  assert.equal(followed(env, second), true);
});

test("a navigation target that names a tab of another client or of the person is not followed, even with an open act on the opener", async (t) => {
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
    assert.equal((tabSets(env)[OTHER_CLIENT] ?? []).includes(tab), false);
  }
});

test("a tab whose source is an agent tab of another client with an open act joins the set of that client, not the set of the client of its opener", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await sayHello(env, "codex", OTHER_CLIENT);
  const other = await openBlank(env, "open-other", OTHER_CLIENT);
  env.chrome.tabs.state.set(other, { ...env.chrome.tabs.state.get(other)!, url: PAGE }); // The act guard.
  await start(run, "act");
  env.port.deliver(request("act-other", "act", { tab_id: other, action: "click", ref: "e1" }, { client: OTHER_CLIENT }));
  await flush();

  const tab = env.chrome.openFrom(other, { opener: agent });
  await flush();

  assert.equal((tabSets(env)[OTHER_CLIENT] ?? []).includes(tab), true);
  assert.equal(followed(env, tab), false);
});

test("a tab with no openerTabId is followed when its navigation target names the agent tab (#202)", async (t) => {
  const run = await bootNewTabs(t);
  const { env, agent } = run;
  await start(run, "act");
  const tab = 4242;
  env.chrome.tabs.state.set(tab, { groupId: NO_GROUP, windowId: FIRST_WINDOW });

  env.chrome.tabs.onCreated.fire({ id: tab, groupId: NO_GROUP, windowId: FIRST_WINDOW });
  env.chrome.fireTarget(agent, tab);
  await flush();

  assert.equal(followed(env, tab), true);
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
  env.chrome.tabs.failNext("group", REFUSED);

  const popup = env.chrome.openFrom(agent, { popup: true });
  await flush();

  assert.equal(followed(env, popup), true);
  assert.equal(env.chrome.tabs.state.get(popup)!.groupId, NO_GROUP);
  assert.deepEqual(env.chrome.storage.session.data.popups, { [popup]: "127.0.0.1:8765" });
  assert.deepEqual(errorsLogged().map(({ message }: Error) => message), [REFUSED]);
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
    throw new Error(REFUSED);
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
  env.chrome.tabs.failNext("group", REFUSED); // The join of the known group.
  env.chrome.tabs.failNext("group", REFUSED); // The new group.

  const tab = env.chrome.openFrom(agent);
  await flush();

  assert.equal(followed(env, tab), false);
  assert.equal("popups" in env.chrome.storage.session.data, false);
});
