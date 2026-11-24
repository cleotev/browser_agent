// tab_add (#263; spec 6, item 6.1, and 17.4, tab_add; D72 to D75, A2, A15, A27, A34; T26,
// UC51, UC52): the list of the picker, the prompt, the pick as a grant, the attach, and the
// join to the set and to the group of the window of the tab. The worker runs on the fake clock
// with the real tools and kinds, and the frames go through dispatch. The gate rows of CC8 are
// in #274.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  bootWorker,
  CLIENT,
  clientGone,
  commands,
  type Env,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  GROUP_REFUSED,
  NO_GROUP,
  openBlank,
  openPanel,
  openPromptPage,
  PRESS_DELAY_MS,
  refused,
  request,
  responseTo,
  sayHello,
  sayLists,
  tabSets,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { type FakeDocument, find, findAll, textsOf } from "./fake_dom.ts";
import {
  answer,
  grants,
  LOCAL_URL,
  OTHER_CLIENT,
  OTHER_TAB,
  own,
  promptOf,
  promptResult,
  records,
  results,
  savedLists,
  send,
  TAB_DECLINED,
} from "./prompt_kit.ts";

const SECOND_WINDOW = 2;
const POPUP_WINDOW = 3;

type PersonTab = { id: number; windowId: number; url: string; title: string; pinned?: boolean };

// The three tabs of the person that the picker offers, in two normal windows. The sites have
// no saved answer (D75).
const MAIL: PersonTab = { id: 31, windowId: FIRST_WINDOW, url: "https://mail.person.example/inbox", title: "Inbox (3)" };
const SHOP: PersonTab = { id: 32, windowId: SECOND_WINDOW, url: "https://shop.person.example/cart", title: "Cart" };
const NEWS: PersonTab = { id: 33, windowId: SECOND_WINDOW, url: "https://news.person.example:8443/today", title: "Today" };
const OFFERED = [MAIL, SHOP, NEWS];
// The tabs that it leaves out (A15): a chrome:// page, a tab of a popup window, a pinned tab,
// and the two Chrome Web Store hosts.
const LEFT_OUT: PersonTab[] = [
  { id: 41, windowId: FIRST_WINDOW, url: "chrome://settings/", title: "Settings" },
  { id: 42, windowId: POPUP_WINDOW, url: "https://login.person.example/popup", title: "Sign in" },
  { id: 43, windowId: FIRST_WINDOW, url: "https://pinned.person.example/", title: "Pinned mail", pinned: true },
  { id: 44, windowId: FIRST_WINDOW, url: "https://chromewebstore.google.com/", title: "Chrome Web Store" },
  { id: 45, windowId: SECOND_WINDOW, url: "https://chrome.google.com/webstore/detail/abc", title: "Old store" },
];
const PERSON_TABS = [...OFFERED, ...LEFT_OUT];

// The two errors of a failed attach (cdp_errors.ts, with the fix of tabAdd.ts for a restricted
// page), and the grant fields of a response.
const NOT_ATTACHABLE = {
  code: "not_attachable",
  message: "Chrome does not allow the debugger on this page.",
  fix: "Ask the user to pick another tab, then call tab_add again.",
  source: "builtin",
};
const OTHER_DEBUGGER = {
  code: "not_attachable",
  message: "Another debugger is attached to this tab.",
  fix: "Tell the user to close DevTools or the other debugger on this tab, then call again.",
  source: "builtin",
};
const TAB_GRANT = { kind: "tab_add", rules: ["tab_add"], source: "builtin" };

const shown = ({ id, title, url }: PersonTab) => ({ tab_id: id, title, host: new URL(url).host });

function putTab(env: Env, { id, ...tab }: PersonTab) {
  env.chrome.tabs.state.set(id, { groupId: NO_GROUP, status: "complete", ...tab });
}

type Boot = { env: Env; agentTab: number };

// A worker with two clients that said hello. The agent tab of CLIENT is a tab_open in the
// first window, in a group of the client, on an http page; the agent tab of OTHER_CLIENT is on
// an http page too. The second window is normal and has no group of the client. `tabs` are the
// tabs of the person.
async function bootTabAdd(t: TestContext, tabs: PersonTab[] = PERSON_TABS): Promise<Boot> {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  await sayHello(env, "codex", OTHER_CLIENT);
  env.chrome.windows.addNormal(SECOND_WINDOW);
  env.chrome.windows.list.push({ id: POPUP_WINDOW, type: "popup", focused: false });
  const agentTab = await openBlank(env, "open-agent");
  env.chrome.finishLoad(agentTab, { url: LOCAL_URL, title: "Agent page" });
  await own(env, OTHER_CLIENT, OTHER_TAB);
  for (const tab of tabs) putTab(env, tab);
  await flush();
  return { env, agentTab };
}

const tabAdd = (env: Env, client = CLIENT) => send(env, "tab_add", {}, client);

// The texts that the frames must not hold for a tab of the person (D73).
function assertNoTabText(frames: unknown, tabs: PersonTab[], label: string) {
  const wire = JSON.stringify(frames);
  for (const { url, title } of tabs) {
    for (const text of [url, new URL(url).host, title]) assert.equal(wire.includes(text), false, `${label}: ${text}`);
  }
}

const attaches = (env: Env) => env.chrome.debugger.loggedTabs("attach");
const groupOf = (env: Env, tabId: number) => env.chrome.tabs.state.get(tabId)?.groupId;
const promptWindow = (env: Env) => env.chrome.storage.session.data.prompt_window;

// --- UC51 and T26: the list, the prompt, the pick, and the join (the CC8 shape)

test("HOP UC51 tab_add offers exactly the three tabs of the person, a pick of the second joins only it to the set and to a new group of its window, and another tab of the person stays unknown_tab", async (t) => {
  const { env, agentTab } = await bootTabAdd(t);
  const setsBefore = structuredClone(tabSets(env));
  const logBefore = env.chrome.debugger.log.length;

  // The first send: the prompt, with the list in the record only.
  const first = await tabAdd(env);
  const prompt = promptOf(first);
  assert.deepEqual(prompt, { id: prompt.id, ...TAB_GRANT });
  assert.equal("cdp" in first, false, "the first send sends no CDP command");
  assert.equal(env.chrome.debugger.log.length, logBefore, "no attach and no command");
  const [record] = records(env);
  assert.deepEqual(record.show, { tabs: OFFERED.map(shown) });
  assert.equal(record.key, `tab_add:${CLIENT}`);
  assert.equal("site" in record, false);
  assert.equal(record.surface, "window", "the panel is closed");
  assert.equal(typeof promptWindow(env), "number", "the extension window opened");
  assert.deepEqual(tabSets(env), setsBefore, "no tab set changed");
  assertNoTabText(env.port.posted, PERSON_TABS, "after the first send");

  // A second tab_add of the client joins the open picker.
  const again = promptOf(await tabAdd(env));
  assert.equal(again.id, prompt.id);
  assert.equal(records(env).length, 1);
  assert.equal(records(env)[0].waiters.length, 1, "the same call adds no waiter");

  // The pick of the second tab is the grant of the call.
  await answer(env, prompt.id, "allow", { pick: SHOP.id });
  assert.deepEqual(results(env), [promptResult(prompt.id, { answer: "allow" })]);
  assert.equal(grants(env).length, 1);
  assert.equal(grants(env)[0].pick, SHOP.id);
  assertNoTabText(env.port.posted, PERSON_TABS, "after the answer");

  // The second send: the attach, then the join.
  const joined = await tabAdd(env);
  assert.equal(joined.ok, true, JSON.stringify(joined.error));
  validateResult("tab_add", joined.result);
  assert.deepEqual(joined.result, {
    tab_id: SHOP.id,
    page: { untrusted: true, url: SHOP.url, title: SHOP.title },
    result: {},
  });
  // Only the commands of the attach, the row of tab_add in spec 18.1 (A27).
  assert.deepEqual(joined.cdp, FIRST_ATTACH);
  assert.deepEqual(joined.grant, TAB_GRANT);
  assert.deepEqual(attaches(env), [SHOP.id], "one attach, for the picked tab only");
  assert.deepEqual(commands(env.chrome), FIRST_ATTACH);
  assert.deepEqual(grants(env), [], "the response ends the grant");

  // The title and the URL of the picked tab are only in the page block.
  const { page: _page, ...rest } = joined.result;
  assertNoTabText({ ...joined, result: rest }, [SHOP], "outside the page block");
  assertNoTabText(env.port.posted, PERSON_TABS.filter(({ id }) => id !== SHOP.id), "the other tabs after the join");

  // The set and the group of the window of the tab, which had no group of the client.
  assert.deepEqual(tabSets(env)[CLIENT], [agentTab, SHOP.id]);
  assert.deepEqual(tabSets(env)[OTHER_CLIENT], [OTHER_TAB]);
  const group = groupOf(env, SHOP.id)!;
  assert.notEqual(group, NO_GROUP);
  assert.notEqual(group, groupOf(env, agentTab));
  assert.equal(env.chrome.tabGroups.groups.get(group)?.windowId, SECOND_WINDOW);
  assert.equal(env.chrome.tabGroups.groups.get(group)?.title, "agent · hermes");
  assert.equal(env.chrome.storage.session.data.groups[CLIENT][SECOND_WINDOW], group);

  const listed = await send(env, "tab_list", {});
  assert.deepEqual(listed.result.result.tabs.map(({ tab_id }: { tab_id: number }) => tab_id), [agentTab, SHOP.id]);
  const other = await send(env, "read_page", { tab_id: MAIL.id });
  assert.equal(other.error.code, "unknown_tab");

  // D75: the join gives no site permission.
  const stored = JSON.stringify({ ...savedLists(env), grants: grants(env) });
  assert.equal(stored.includes("person.example"), false, stored);
  assert.deepEqual(env.chrome.tabs.removeCalls, []);
});

test("a pick of a tab in a window with a group of the client joins that group", async (t) => {
  const { env, agentTab } = await bootTabAdd(t);
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: MAIL.id });
  const joined = await tabAdd(env);
  assert.equal(joined.ok, true, JSON.stringify(joined.error));
  assert.equal(groupOf(env, MAIL.id), groupOf(env, agentTab));
  assert.deepEqual(tabSets(env)[CLIENT], [agentTab, MAIL.id]);
});

test("a picked tab that the person drags to another window during the attach joins the group of the window where it is now", async (t) => {
  const { env, agentTab } = await bootTabAdd(t);
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: SHOP.id });
  const attach = env.chrome.debugger.attach;
  env.chrome.debugger.attach = async (target, version) => {
    env.chrome.tabs.state.set(SHOP.id, { ...env.chrome.tabs.state.get(SHOP.id)!, windowId: FIRST_WINDOW });
    return attach(target, version);
  };
  const joined = await tabAdd(env);
  assert.equal(joined.ok, true, JSON.stringify(joined.error));
  assert.equal(env.chrome.tabs.state.get(SHOP.id)?.windowId, FIRST_WINDOW, "the tab stays in the window of the drag");
  assert.equal(groupOf(env, SHOP.id), groupOf(env, agentTab));
  assert.equal(env.chrome.storage.session.data.groups[CLIENT][SECOND_WINDOW], undefined, "no group in the window of the list");
});

const SITE_BLOCKED = {
  code: "site_blocked",
  message: "This site is blocked (source: user).",
  fix: "Do not open this site. Tell the user that it is blocked.",
  source: "user",
};

test("a pick on a blocked site gives site_blocked with no page before the attach, and nothing joins", async (t) => {
  const { env, agentTab } = await bootTabAdd(t);
  await sayLists(env, { block: [{ host: "shop.person.example", source: "user" }] });
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: SHOP.id });
  const blocked = await tabAdd(env);
  assert.equal(blocked.ok, false);
  assert.deepEqual(blocked.error, SITE_BLOCKED);
  assertNoTabText(blocked, [SHOP], "the blocked response");
  assert.deepEqual(tabSets(env)[CLIENT], [agentTab]);
  assert.deepEqual(attaches(env), []);
  assert.equal(groupOf(env, SHOP.id), NO_GROUP);
});

test("a picked tab that goes to a blocked site during the attach joins the set and gives site_blocked with no page, as a tab_open that lands there", async (t) => {
  const { env, agentTab } = await bootTabAdd(t);
  await sayLists(env, { block: [{ host: "blocked.person.example", source: "user" }] });
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: SHOP.id });
  const attach = env.chrome.debugger.attach;
  env.chrome.debugger.attach = async (target, version) => {
    env.chrome.tabs.state.set(SHOP.id, { ...env.chrome.tabs.state.get(SHOP.id)!, url: "https://blocked.person.example/" });
    return attach(target, version);
  };
  const blocked = await tabAdd(env);
  assert.deepEqual(blocked.error, SITE_BLOCKED);
  assertNoTabText(blocked, [SHOP, { ...SHOP, url: "https://blocked.person.example/" }], "the blocked response");
  assert.deepEqual(tabSets(env)[CLIENT], [agentTab, SHOP.id]);
});

// --- UC52: what the picker leaves out, the window, the decline, and the failed attach

test("UC52 with no tab to offer the picker opens with an empty list, and the window shows that state", async (t) => {
  const { env } = await bootTabAdd(t, LEFT_OUT);
  const prompt = promptOf(await tabAdd(env));
  assert.deepEqual(records(env)[0].show, { tabs: [] });
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body).slice(1), [
    "hermes asks for one of your tabs.",
    "/path/to/claude",
    "You have no tab that the agent can use.",
    "Decline",
  ]);
  assert.equal(records(env)[0].id, prompt.id);
});

for (const end of ["a press of Decline", "a close of the prompt window"] as const) {
  test(`UC52 ${end} gives prompt_result declined from the user, the second send gets declined, and no tab set changes`, async (t) => {
    const { env } = await bootTabAdd(t);
    const sets = structuredClone(tabSets(env));
    const prompt = promptOf(await tabAdd(env));
    if (end === "a press of Decline") await answer(env, prompt.id, "decline");
    else {
      env.chrome.closeWindow(promptWindow(env));
      await flush();
    }
    assert.deepEqual(results(env), [promptResult(prompt.id, { answer: "decline", error: TAB_DECLINED })]);
    assert.deepEqual(records(env), []);

    const second = await tabAdd(env);
    assert.equal(second.ok, false);
    assert.deepEqual(second.error, TAB_DECLINED);
    assert.deepEqual(second.grant, TAB_GRANT);
    assert.deepEqual(tabSets(env), sets);
    assert.deepEqual(attaches(env), []);
  });
}

// The press of the person on the page of each surface (R11: the view of #250 and the page
// message of #249). The press delay of the page counts from the build of the block.
async function pickOnPage(env: Env, doc: FakeDocument, index: number) {
  const picker = findAll(doc.body, "fieldset").find((fieldset) => textsOf(fieldset)[0] === "Your tabs");
  assert.ok(picker, "the page draws the picker");
  const rows = findAll(picker, "label");
  assert.deepEqual(
    rows.map((row) => row.textContent),
    OFFERED.map(({ title, url }) => `${title} · ${new URL(url).host}`),
  );
  await tick(env, PRESS_DELAY_MS);
  findAll(rows[index], "input")[0].click();
  find(doc.body, "button", "Add tab")!.click();
  await flush();
}

test("UC52 with the panel closed the picker shows in the extension window, and a press of a radio and Add tab gives the grant its pick", async (t) => {
  const { env, agentTab } = await bootTabAdd(t);
  const prompt = promptOf(await tabAdd(env));
  assert.equal(records(env)[0].surface, "window");
  const page = await openPromptPage(env);
  await pickOnPage(env, page.doc, 0);
  assert.deepEqual(results(env), [promptResult(prompt.id, { answer: "allow" })]);
  assert.equal(grants(env)[0].pick, MAIL.id);
  assert.equal((await tabAdd(env)).result.tab_id, MAIL.id);
  assert.deepEqual(tabSets(env)[CLIENT], [agentTab, MAIL.id]);
});

test("with the panel open in the focused window the picker shows on the panel, and a press there gives the grant its pick", async (t) => {
  const { env } = await bootTabAdd(t);
  const doc = await openPanel(env, FIRST_WINDOW);
  promptOf(await tabAdd(env));
  assert.equal(records(env)[0].surface, "panel");
  assert.equal(records(env)[0].panel_window_id, FIRST_WINDOW);
  assert.equal(promptWindow(env) ?? null, null, "no extension window");
  await flush();
  await pickOnPage(env, doc, 1);
  assert.equal(grants(env)[0].pick, SHOP.id);
});

test("a pick of a tab id that the picker did not offer is a decline", async (t) => {
  const { env } = await bootTabAdd(t);
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: LEFT_OUT[2].id });
  assert.deepEqual(results(env), [promptResult(prompt.id, { answer: "decline", error: TAB_DECLINED })]);
  assert.equal(grants(env)[0].error.code, "declined");
  assert.equal("pick" in grants(env)[0], false);
  assert.deepEqual((await tabAdd(env)).error, TAB_DECLINED);
  assert.deepEqual(attaches(env), []);
});

test("a picked tab that closed before the second send gives a new prompt with the list of now, and nothing joins", async (t) => {
  const { env } = await bootTabAdd(t);
  const sets = structuredClone(tabSets(env));
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: SHOP.id });
  env.chrome.closeTab(SHOP.id);
  await flush();

  const asked = promptOf(await tabAdd(env));
  assert.notEqual(asked.id, prompt.id);
  assert.deepEqual(records(env).map(({ id }) => id), [asked.id]);
  assert.deepEqual(records(env)[0].show, { tabs: [MAIL, NEWS].map(shown) });
  assert.deepEqual(grants(env), [], "the stale grant ended");
  assert.deepEqual(tabSets(env), sets);
  assert.deepEqual(attaches(env), []);
});

for (const change of ["is pinned", "is in the set of another client"] as const) {
  test(`a picked tab that ${change} at the second send gives a new prompt without it, and nothing joins`, async (t) => {
    const { env } = await bootTabAdd(t);
    const prompt = promptOf(await tabAdd(env));
    await answer(env, prompt.id, "allow", { pick: SHOP.id });
    if (change === "is pinned") env.chrome.tabs.state.set(SHOP.id, { ...env.chrome.tabs.state.get(SHOP.id)!, pinned: true });
    else await env.mods.store.addTab(OTHER_CLIENT, SHOP.id);

    const asked = promptOf(await tabAdd(env));
    assert.notEqual(asked.id, prompt.id);
    assert.deepEqual(records(env)[0].show, { tabs: [MAIL, NEWS].map(shown) });
    assert.deepEqual(grants(env), []);
    assert.equal(tabSets(env)[CLIENT].includes(SHOP.id), false);
    assert.deepEqual(attaches(env), []);
  });
}

test("a refused chrome.tabs.group returns the error, closes no tab, joins nothing, and detaches the debugger again", async (t) => {
  const { env } = await bootTabAdd(t);
  const sets = structuredClone(tabSets(env));
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: SHOP.id });
  env.chrome.tabs.failNext("group", GROUP_REFUSED);

  const failed = await tabAdd(env);
  assert.equal(failed.ok, false);
  assert.deepEqual(failed.error, refused("the tab group change"));
  assert.deepEqual(failed.cdp, FIRST_ATTACH);
  assert.deepEqual(env.chrome.tabs.removeCalls, []);
  assert.equal(env.chrome.tabs.closed.has(SHOP.id), false, "the tab stays open");
  assert.deepEqual(tabSets(env), sets);
  assert.equal(groupOf(env, SHOP.id), NO_GROUP);
  assert.deepEqual(attaches(env), [SHOP.id]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("detach"), [SHOP.id]);
  assert.equal(env.chrome.debugger.attached.has(SHOP.id), false);
  assert.deepEqual(grants(env), [], "the error response ends the grant");
});

test("a client that goes gone during the join gives unknown_tab, and the tab stays open in no set with no debugger", async (t) => {
  const { env } = await bootTabAdd(t);
  const prompt = promptOf(await tabAdd(env));
  await answer(env, prompt.id, "allow", { pick: SHOP.id });
  // The group call of the join waits until the client is gone.
  const gate = Promise.withResolvers<void>();
  const group = env.chrome.tabs.group;
  let entered = false;
  env.chrome.tabs.group = async (options) => {
    entered = true;
    await gate.promise;
    return group(options);
  };

  env.port.deliver(request("join", "tab_add"));
  for (let round = 0; round < 20 && !entered; round++) await flush();
  assert.ok(entered, "the join is in chrome.tabs.group");
  env.port.deliver(clientGone());
  await flush();
  gate.resolve();
  await flush();

  assert.equal(responseTo(env.port, "join").error.code, "unknown_tab");
  assert.equal(env.chrome.tabs.closed.has(SHOP.id), false);
  assert.equal(groupOf(env, SHOP.id), NO_GROUP);
  assert.equal(tabSets(env)[CLIENT]?.includes(SHOP.id) ?? false, false);
  assert.equal(env.chrome.debugger.attached.has(SHOP.id), false);
  assert.deepEqual(env.chrome.tabs.removeCalls, []);
});

for (const [text, error] of [
  ["Cannot attach to this target.", NOT_ATTACHABLE],
  ["Another debugger is already attached to the tab with id: 32.", OTHER_DEBUGGER],
] as const) {
  test(`A15 a failed chrome.debugger.attach (${error.message}) returns not_attachable, and nothing joins, groups, or closes`, async (t) => {
    const { env } = await bootTabAdd(t);
    const sets = structuredClone(tabSets(env));
    const groups = structuredClone(env.chrome.storage.session.data.groups);
    const prompt = promptOf(await tabAdd(env));
    await answer(env, prompt.id, "allow", { pick: SHOP.id });
    const groupCalls = env.chrome.tabs.groupCalls.length;
    env.chrome.debugger.failNext("attach", text);

    const failed = await tabAdd(env);
    assert.equal(failed.ok, false);
    assert.deepEqual(failed.error, error);
    assert.deepEqual(attaches(env), [SHOP.id]);
    assert.deepEqual(commands(env.chrome), [], "no command after a failed attach");
    assert.deepEqual(tabSets(env), sets);
    assert.deepEqual(env.chrome.storage.session.data.groups, groups);
    assert.equal(env.chrome.tabs.groupCalls.length, groupCalls, "no chrome.tabs.group");
    assert.deepEqual(env.chrome.tabs.removeCalls, []);
    assert.equal(env.chrome.tabs.closed.has(SHOP.id), false, "the tab stays open");
    assert.equal(groupOf(env, SHOP.id), NO_GROUP);
    assert.deepEqual(grants(env), []);
  });
}

test("a stopped agent refuses tab_add with stopped and opens no picker", async (t) => {
  const { env } = await bootTabAdd(t);
  env.chrome.contextMenus.click();
  await flush();
  const stopped = await tabAdd(env);
  assert.equal(stopped.error.code, "stopped");
  assert.deepEqual(records(env), []);
});
