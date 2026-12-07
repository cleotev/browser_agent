import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { badgeText, badgeTitle } from "../dist/badge.js";
import {
  bindRecord,
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  type Env,
  flush,
  restart,
  EXTENSION_NAME,
  holdFirst,
  promptsOf,
} from "./fake_chrome.ts";

const OTHER_CLIENT = "777";
const TAB = 12;
const OTHER_TAB = 13;
// A bind record: a worker start keeps it (spec 17.4, Teardown and failure, item 3).
const PROMPT = promptsOf(bindRecord());

const record = (client_name: string, client_path: string) => ({
  client_name,
  client_path,
  label: null,
  profile_directory: null,
  paired: false,
});
const CLIENTS = {
  [CLIENT]: record("hermes", "/bin/hermes"),
  [OTHER_CLIENT]: record("codex", ""),
};
const NONE = { sets: {}, gone: [], clients: CLIENTS, prompts: {}, stopped: false, alert: false };
const LIVE = { ...NONE, sets: { [CLIENT]: [TAB] } };

const TEXTS: [string, object, string][] = [
  ["no client", NONE, ""],
  ["a live client with a tab", { ...NONE, sets: { [CLIENT]: [TAB] } }, "ON"],
  ["a live client with an empty list", { ...NONE, sets: { [CLIENT]: [] } }, ""],
  ["a gone client", { ...NONE, sets: { [CLIENT]: [TAB] }, gone: [CLIENT] }, ""],
  ["a prompt", { ...NONE, prompts: PROMPT }, "?"],
  ["a prompt and a tab", { ...NONE, sets: { [CLIENT]: [TAB] }, prompts: PROMPT }, "?"],
  // STOP wins over ?, and ? wins over ON (spec 17.3, Stop, item 6).
  ["the stop", { ...NONE, stopped: true }, "STOP"],
  ["the stop, a prompt, and a tab", { ...NONE, sets: { [CLIENT]: [TAB] }, prompts: PROMPT, stopped: true }, "STOP"],
  // STOP, then ?, then !, then ON (spec 17.4, Hand over and CAPTCHA, item 10; D64). ! is a
  // tab in state user (#254) or a tab with an injection mode (#262, tab_mode.test.ts).
  ["a tab in state user", { ...LIVE, alert: true }, "!"],
  ["a tab in state user and no live client", { ...NONE, alert: true }, "!"],
  ["a tab in state user and a prompt", { ...LIVE, prompts: PROMPT, alert: true }, "?"],
  ["the stop and a tab in state user", { ...LIVE, stopped: true, alert: true }, "STOP"],
  ["a live tab and no tab in state user", LIVE, "ON"],
];

for (const [name, inputs, want] of TEXTS) {
  test(`badgeText with ${name}`, () => {
    assert.equal(badgeText(inputs as any), want);
  });
}

// The rule of `?` holds for a record of each kind (spec 17.4, Storage; #249).
for (const kind of ["bind", "site", "protected", "download", "tab_add"]) {
  test(`badgeText is ? for a record of the kind ${kind}, and STOP wins`, () => {
    const prompts = promptsOf(bindRecord({ kind, key: `${kind}:x` }));
    assert.equal(badgeText({ ...NONE, prompts } as any), "?");
    assert.equal(badgeText({ ...NONE, sets: { [CLIENT]: [TAB] }, prompts } as any), "?");
    assert.equal(badgeText({ ...NONE, prompts, stopped: true } as any), "STOP");
  });
}

const TITLES: [string, object, string][] = [
  ["no client", NONE, EXTENSION_NAME],
  ["one client", { ...NONE, sets: { [CLIENT]: [TAB] } }, "hermes: /bin/hermes"],
  ["an empty path", { ...NONE, sets: { [OTHER_CLIENT]: [TAB] } }, "codex"],
  [
    "several clients, oldest pid first",
    { ...NONE, sets: { [CLIENT]: [TAB], [OTHER_CLIENT]: [OTHER_TAB] } },
    "codex\nhermes: /bin/hermes",
  ],
  ["a client with no record", { ...NONE, sets: { 9: [TAB] } }, "unknown"],
  ["a gone client", { ...NONE, sets: { [CLIENT]: [TAB] }, gone: [CLIENT] }, EXTENSION_NAME],
];

for (const [name, inputs, want] of TITLES) {
  test(`badgeTitle with ${name}`, () => {
    assert.equal(badgeTitle(inputs as any, EXTENSION_NAME), want);
  });
}

async function bootBadge(t: TestContext) {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ client_name: "hermes" }));
  env.port.deliver(daemonHello({ client: OTHER_CLIENT, client_name: "codex" }));
  await flush();
  return env;
}

function setPrompts(env: Env, prompts: object) {
  return env.mods.store.updateSession("prompts", () => prompts);
}

test("ON goes to empty with the last client, and ? wins over ON", async (t) => {
  const env = await bootBadge(t);
  const { store } = env.mods;
  const { action } = env.chrome;
  assert.equal(action.text, "");

  await store.addTab(CLIENT, TAB);
  await store.addTab(OTHER_CLIENT, OTHER_TAB);
  await flush();
  assert.equal(action.text, "ON");

  await setPrompts(env, PROMPT);
  await flush();
  assert.equal(action.text, "?");

  await setPrompts(env, {});
  await flush();
  assert.equal(action.text, "ON");

  env.port.deliver(clientGone(CLIENT));
  await flush();
  assert.equal(action.text, "ON", "the other client still has a tab");
  assert.match(action.title, /^codex: /);

  env.port.deliver(clientGone(OTHER_CLIENT));
  await flush();
  assert.equal(action.text, "");
  assert.equal(action.title, EXTENSION_NAME);
});

test("port loss detaches every tab, empties all sets, keeps the tabs, and recomputes the badge", async (t) => {
  const env = await bootBadge(t);
  const { cdp, store } = env.mods;
  const { chrome } = env;
  await store.addTab(CLIENT, TAB);
  await store.addTab(OTHER_CLIENT, OTHER_TAB);
  await Promise.all([cdp.attach(CLIENT, TAB), cdp.attach(OTHER_CLIENT, OTHER_TAB)]);
  await flush();
  assert.equal(chrome.action.text, "ON");

  env.port.close("Native host has exited.");
  await flush();

  assert.equal(chrome.debugger.attached.size, 0);
  assert.equal("tab_sets" in chrome.storage.session.data, false);
  assert.equal(chrome.tabs.closed.size, 0);
  assert.equal(chrome.action.text, "");
  assert.equal(chrome.action.title, EXTENSION_NAME);
});

test("a stored prompt survives a restart and the badge shows ?", async (t) => {
  const env = await bootBadge(t);
  await setPrompts(env, PROMPT);

  await restart(env);

  assert.deepEqual(env.chrome.storage.session.data.prompts, PROMPT);
  assert.equal(env.chrome.action.text, "?");
});

test("a gone client's tabs do not show ON", async (t) => {
  const env = await bootBadge(t);
  const { store } = env.mods;
  await store.addTab(CLIENT, TAB);
  await flush();
  assert.equal(env.chrome.action.text, "ON");

  await store.markGone(CLIENT); // The list alone, with the set still in storage.
  await flush();

  assert.deepEqual(await store.getTabs(CLIENT), [TAB]);
  assert.equal(env.chrome.action.text, "");
});

test("a ring key write does not repaint", async (t) => {
  const env = await bootBadge(t);
  const { log } = env.chrome.action;
  const painted = log.length;

  await env.mods.store.updateSession("call_ring", () => [{ id: "1" }]);
  await flush();

  assert.equal(log.length, painted);
});

// #255 writes the sticky ids at each stored tree, and no surface reads them, so such a write
// does not repaint, while a write of the state of a tab does (#254).
test("a tab_safety write of sticky ids only does not repaint, and a write of the state of a tab does", async (t) => {
  const env = await bootBadge(t);
  const { log } = env.chrome.action;
  const painted = log.length;

  await env.mods.tabSafety.addSticky(TAB, { node: 10 });
  await env.mods.tabSafety.addSticky(TAB, { frame: "F1", node: 11 });
  await flush();
  assert.ok("tab_safety" in env.chrome.storage.session.data, "the sticky ids were written");
  assert.equal(log.length, painted);

  await env.mods.tabSafety.setState(TAB, "user");
  await flush();
  assert.ok(log.length > painted);
  assert.equal(env.chrome.action.text, "!");
});

test("a failed read logs and the next change paints", async (t) => {
  const env = await bootBadge(t);
  const { chrome } = env;
  const painted = chrome.action.log.length;
  chrome.storage.session.failGets = 1;

  chrome.storage.session.onChanged.fire({ tab_sets: {} });
  await flush();
  assert.equal((console.error as any).mock.callCount(), 1);
  assert.equal(chrome.action.log.length, painted);

  await env.mods.store.addTab(CLIENT, TAB);
  await flush();
  assert.equal(chrome.action.text, "ON");
});

test("a burst of writes queues one paint and ends on the final state", async (t) => {
  const env = await bootBadge(t);
  const { store } = env.mods;
  const { action } = env.chrome;
  const gate = holdFirst(action, "setBadgeText");
  await store.addTab(CLIENT, TAB);
  await flush();
  const painted = action.log.length;

  await Promise.all([store.addTab(CLIENT, OTHER_TAB), store.removeTab(OTHER_TAB)]);
  await store.removeTab(TAB);
  await flush();
  gate.resolve();
  await flush();

  assert.equal(action.text, "");
  const texts = action.log.slice(painted).filter((entry) => entry.op === "setBadgeText");
  assert.equal(texts.length, 2, "the held paint, then one for the whole burst");
});

test("two quick changes paint in order", async (t) => {
  const env = await bootBadge(t);
  const { store } = env.mods;
  const { action } = env.chrome;
  const gate = holdFirst(action, "setBadgeText"); // The older paint is the slow one.

  await store.addTab(CLIENT, TAB);
  await flush();
  await store.removeTab(TAB);
  await flush();
  gate.resolve();
  await flush();

  assert.equal(action.text, "");
});

test("the badge uses no tabId", async (t) => {
  const env = await bootBadge(t);
  await env.mods.store.addTab(CLIENT, TAB);
  await setPrompts(env, PROMPT);
  await flush();

  const { log } = env.chrome.action;
  assert.ok(log.length > 0);
  assert.deepEqual(log.filter((entry) => "tabId" in entry), []);
});

// The STOP colors are color arrays, the form that the real Chrome accepts (a hex string gave
// "The color specification could not be parsed" on the extensions page, 2026-12-06).
test("STOP sets the badge colors as color arrays, and the other states give the colors back", async (t) => {
  const env = await bootBadge(t);
  const { store } = env.mods;
  const { action } = env.chrome;
  await store.setStopped(1);
  await flush();
  assert.deepEqual(action.background, [179, 38, 30, 255]);
  assert.deepEqual(action.textColor, [255, 255, 255, 255]);

  await store.clearStopped();
  await flush();
  assert.deepEqual(action.background, [0, 0, 0, 0]);
  assert.deepEqual(action.textColor, [255, 255, 255, 255]);
});
