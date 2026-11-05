import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { pickBrowser } from "../dist/tools/status.js";
import {
  bootWorker,
  CLIENT,
  daemonHello,
  type Env,
  flush,
  hellos,
  innerStatus,
  NO_GROUP,
  request,
  responseTo,
  stubNavigator,
  validateResult,
} from "./fake_chrome.ts";

const CHROME = { brand: "Google Chrome", version: "147.0.7727.101" };
const CHROMIUM = { brand: "Chromium", version: "147.0.7727.101" };
const GREASE = { brand: "Not.A/Brand", version: "99.0.0.0" };
const OTHER_CLIENT = "777";
const WINDOW_B = 2;
const OTHER_GROUP = 900;

function userAgentData(extra: object = {}) {
  return {
    platform: "macOS",
    brands: [
      { brand: "Not.A/Brand", version: "99" },
      { brand: "Chromium", version: "147" },
      { brand: "Google Chrome", version: "147" },
    ],
    getHighEntropyValues: async () => ({ fullVersionList: [GREASE, CHROMIUM, CHROME] }),
    ...extra,
  };
}

test("inner browser_status before any daemon hello returns all six fields", async (t) => {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  const { ok, result } = responseTo(env.port, "r");
  assert.equal(ok, true);
  validateResult("browser_status", result);
  assert.deepEqual(result, {
    browser_id: hellos(env.port)[0].browser_id,
    name: "Google Chrome",
    os: "macOS",
    chrome_version: CHROME.version,
    extension_version: env.chrome.runtime.getManifest().version,
    group: [],
  });
});

test("browser_status with and without inner match", async (t) => {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("inner"));
  env.port.deliver(request("outer", "browser_status"));
  await flush();
  assert.deepEqual(responseTo(env.port, "inner").result, responseTo(env.port, "outer").result);
});

test("browser_status returns cdp as an empty list", async (t) => {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  assert.deepEqual(responseTo(env.port, "r").cdp, []);
});

test("pickBrowser table", () => {
  const edge = { brand: "Microsoft Edge", version: "147.0.1" };
  const rows = [
    { name: "Chrome", brands: [GREASE, CHROMIUM, CHROME], want: CHROME },
    { name: "Chrome first", brands: [CHROME, CHROMIUM, GREASE], want: CHROME },
    { name: "Chromium only", brands: [GREASE, CHROMIUM], want: CHROMIUM },
    { name: "Edge", brands: [GREASE, CHROMIUM, edge], want: edge },
    { name: "empty list", brands: [], want: { brand: "Google Chrome", version: "" } },
    { name: "grease only", brands: [GREASE], want: { brand: "Google Chrome", version: "" } },
  ];
  for (const { name, brands, want } of rows) assert.deepEqual(pickBrowser(brands), want, name);

  const grease = [
    "Not.A/Brand",
    "Not A Brand",
    " Not A;Brand",
    "Not)A;Brand",
    "(Not(A:Brand",
    "Not/A)Brand",
    "not a brand",
    "Not_A Brand",
    "Not?A_Brand",
    "_Not_A_Brand_",
  ];
  for (const brand of grease) {
    assert.deepEqual(pickBrowser([{ brand, version: "8" }, CHROMIUM, CHROME]), CHROME, brand);
    assert.deepEqual(pickBrowser([{ brand, version: "8" }, CHROMIUM]), CHROMIUM, brand);
  }
});

test("pickBrowser keeps a brand that only looks like grease", () => {
  const brand = { brand: "Not A Brand Browser", version: "1" };
  assert.deepEqual(pickBrowser([brand]), brand);
});

const NO_FULL_LIST = [
  { name: "an empty fullVersionList", values: async () => ({ fullVersionList: [] }) },
  {
    name: "a rejected getHighEntropyValues",
    values: async () => {
      throw new Error("denied");
    },
  },
  { name: "a getHighEntropyValues with no list", values: async () => ({}) },
];

for (const { name, values } of NO_FULL_LIST) {
  test(`${name} falls back to brands`, async (t) => {
    stubNavigator(t, userAgentData({ getHighEntropyValues: values }));
    const env = await bootWorker(t);
    env.port.deliver(innerStatus("r"));
    await flush();
    const { ok, result } = responseTo(env.port, "r");
    assert.equal(ok, true);
    validateResult("browser_status", result);
    assert.equal(result.name, "Google Chrome");
    assert.equal(result.chrome_version, "147");
  });
}

test("no userAgentData still gives a valid result", async (t) => {
  stubNavigator(t, undefined);
  const env = await bootWorker(t);
  env.port.deliver(innerStatus("r"));
  await flush();
  const { ok, result } = responseTo(env.port, "r");
  assert.equal(ok, true);
  validateResult("browser_status", result);
  assert.equal(result.name, "Google Chrome");
  assert.equal(result.os, "");
  assert.equal(result.chrome_version, "");
});

// bootGroup starts a worker with two clients and two windows.
async function bootGroup(t: TestContext) {
  stubNavigator(t, userAgentData());
  const env = await bootWorker(t);
  env.port.deliver(daemonHello());
  env.port.deliver(daemonHello({ client: OTHER_CLIENT, client_name: "codex" }));
  env.chrome.windows.list.push({ id: WINDOW_B, type: "normal", focused: false });
  await flush();
  return env;
}

async function open(env: Env, id: string, client = CLIENT): Promise<number> {
  env.port.deliver(request(id, "tab_open", {}, { client }));
  await flush();
  return responseTo(env.port, id).result.tab_id;
}

async function groupOf(env: Env, id: string, client = CLIENT) {
  env.port.deliver(innerStatus(id, { client }));
  await flush();
  const { ok, result } = responseTo(env.port, id);
  assert.equal(ok, true);
  validateResult("browser_status", result);
  return result.group;
}

test("group has one item for each window", async (t) => {
  const env = await bootGroup(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2");
  // A window with this client's group wins the pick, so the first must not be listed.
  env.chrome.windows.list.shift();
  const third = await open(env, "open-3");
  const { state } = env.chrome.tabs;

  assert.deepEqual(await groupOf(env, "status"), [
    { id: state.get(first)!.groupId, tab_ids: [first, second] },
    { id: state.get(third)!.groupId, tab_ids: [third] },
  ]);
});

test("group lists no tab of another client", async (t) => {
  const env = await bootGroup(t);
  await open(env, "open-other", OTHER_CLIENT);

  assert.deepEqual(await groupOf(env, "status"), []);
});

test("a closed tab is skipped", async (t) => {
  const env = await bootGroup(t);
  const first = await open(env, "open-1");
  const second = await open(env, "open-2");
  env.chrome.tabs.closed.add(first);

  const [item] = await groupOf(env, "status");
  assert.deepEqual(item.tab_ids, [second]);
});

test("a -1 tab stays under a known window id and is skipped with none", async (t) => {
  const env = await bootGroup(t);
  const { state } = env.chrome.tabs;
  const tab = await open(env, "open");
  const groupId = state.get(tab)!.groupId;
  state.set(tab, { ...state.get(tab)!, groupId: NO_GROUP });
  const stray = 70;
  await env.mods.store.addTab(CLIENT, stray);
  state.set(stray, { groupId: NO_GROUP, windowId: WINDOW_B });

  assert.deepEqual(await groupOf(env, "status"), [{ id: groupId, tab_ids: [tab] }]);
});

test("a tab in a window with no stored group gives its own group id", async (t) => {
  const env = await bootGroup(t);
  const tab = 70;
  await env.mods.store.addTab(CLIENT, tab);
  env.chrome.tabs.state.set(tab, { groupId: OTHER_GROUP, windowId: WINDOW_B });

  assert.deepEqual(await groupOf(env, "status"), [{ id: OTHER_GROUP, tab_ids: [tab] }]);
});

test("two groups in one window give one item", async (t) => {
  const env = await bootGroup(t);
  const { state } = env.chrome.tabs;
  const first = await open(env, "open-1");
  const second = await open(env, "open-2");
  const groupId = state.get(first)!.groupId;
  state.set(second, { ...state.get(second)!, groupId: OTHER_GROUP });

  assert.deepEqual(await groupOf(env, "status"), [{ id: groupId, tab_ids: [first, second] }]);
});

test("a failed session read gives group [] and still answers", async (t) => {
  const env = await bootGroup(t);
  await open(env, "open");
  env.chrome.storage.session.failGets = 1;

  assert.deepEqual(await groupOf(env, "status"), []);
});

test("inner and outer match with tabs open", async (t) => {
  const env = await bootGroup(t);
  await open(env, "open");
  env.port.deliver(innerStatus("inner"));
  env.port.deliver(request("outer", "browser_status"));
  await flush();

  const inner = responseTo(env.port, "inner").result;
  assert.equal(inner.group.length, 1);
  assert.deepEqual(inner, responseTo(env.port, "outer").result);
});
