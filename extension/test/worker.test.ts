import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import {
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  errorsLogged,
  fakeChrome,
  type FakeChrome,
  flush,
  hellos,
  restart,
  tick,
  EXTENSION_NAME,
} from "./fake_chrome.ts";
import { EXT_DIR, TAB_STRIP_TEXT } from "./support.ts";

test("browser_id survives a module restart", async (t) => {
  const env = await bootWorker(t);
  const first = hellos(env.port)[0].browser_id;
  const oldStore = env.mods.store;
  await restart(env);
  assert.notEqual(env.mods.store, oldStore, "a restart evaluates the modules again");
  assert.equal(env.chrome.ports.length, 2);
  assert.equal(hellos(env.port)[0].browser_id, first);
  assert.equal(env.chrome.storage.local.data.browser_id, first);
});

test("teardown hooks run at start, before connect", async (t) => {
  const chrome = fakeChrome();
  const gate = Promise.withResolvers<void>();
  const seen: unknown[] = [];
  await bootWorker(t, {
    chrome,
    before: ({ native }) => {
      native.onTeardown(async (reason: string) => {
        seen.push([reason, "start", chrome.connects.length]);
        await gate.promise;
        seen.push([reason, "end", chrome.connects.length]);
      });
    },
  });
  assert.deepEqual(seen, [["worker_start", "start", 0]]);
  assert.equal(chrome.connects.length, 0, "connect waits for the hook");

  gate.resolve();
  await flush();
  assert.deepEqual(seen, [
    ["worker_start", "start", 0],
    ["worker_start", "end", 0],
  ]);
  assert.equal(chrome.connects.length, 1);
});

test("a restart keeps browser_id, gone, and clients, and clears sets", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello());
  env.port.deliver(clientGone("777"));
  await flush();
  await env.mods.store.addTab(CLIENT, 12, { windowId: 1, groupId: 7 });
  await env.mods.store.colorIndex(CLIENT);
  const { browser_id } = env.chrome.storage.local.data;
  const { clients, gone } = env.chrome.storage.session.data;
  assert.ok(clients);
  assert.deepEqual(gone, ["777"]);

  await restart(env);
  assert.equal(env.chrome.storage.local.data.browser_id, browser_id);
  assert.deepEqual(env.chrome.storage.session.data.clients, clients);
  assert.deepEqual(env.chrome.storage.session.data.gone, [...gone, CLIENT]);
  assert.equal("tab_sets" in env.chrome.storage.session.data, false);
  assert.equal("groups" in env.chrome.storage.session.data, false);
  assert.deepEqual(env.chrome.storage.session.data.client_colors, [CLIENT]);

  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.gone, gone);
});

test("at worker start the sets and groups are clear, no debugger stays, and the badge is empty", async (t) => {
  const chrome = fakeChrome({
    storage: {
      session: {
        tab_sets: { [CLIENT]: [12] },
        groups: { [CLIENT]: { 1: 7 } },
        client_colors: [CLIENT],
        dialog_tabs: { 12: "LBA dialog" },
      },
    },
  });
  chrome.debugger.attached.add(12);
  chrome.action.text = "ON";
  chrome.action.title = "hermes: /bin/hermes";

  await bootWorker(t, { chrome });

  const { data } = chrome.storage.session;
  assert.equal("tab_sets" in data, false);
  assert.equal("groups" in data, false);
  assert.equal("dialog_tabs" in data, false, "the marks of the old worker are gone (#223)");
  assert.deepEqual(data.client_colors, [CLIENT]);
  assert.equal(chrome.debugger.attached.size, 0);
  assert.equal(chrome.tabs.closed.size, 0);
  assert.equal(chrome.action.text, "");
  assert.equal(chrome.action.title, EXTENSION_NAME);
});

test("a start that changes no storage still paints over a stale badge", async (t) => {
  // category_state holds what a start writes (#262), so the start changes no storage.
  const category_state = { financial: "ask", adult: "ask", piracy: "ask" };
  const chrome = fakeChrome({ storage: { session: { gone: [], category_state } } });
  chrome.action.text = "ON";
  await bootWorker(t, { chrome });
  assert.equal(chrome.storage.session.writes, 2, "a set with no change, and the shortcut of Stop");
  assert.equal(chrome.storage.session.data.shortcut, "⌃⇧S");
  assert.equal(chrome.action.text, "");
  assert.deepEqual(chrome.tabGroups.updateCalls, [], "no group to retitle");
});

// --- The orphan title at a start (spec 17.3, Orphans)

const STRIP_RETRY_MS = 500;
const HERMES = { client_name: "hermes", client_path: "/bin/hermes", label: null, profile_directory: null, paired: false };

function addGroups(chrome: FakeChrome, groups: { id: number; title: string; color: string }[]) {
  for (const group of groups) chrome.tabGroups.groups.set(group.id, { ...group, windowId: 1 });
}

test("at worker start a group titled agent · X that the store does not know gets disconnected · X, and other titles stay", async (t) => {
  const chrome = fakeChrome();
  addGroups(chrome, [
    { id: 900, title: "agent · X", color: "red" },
    { id: 901, title: "my list", color: "blue" },
    { id: 902, title: "disconnected · Y", color: "green" },
  ]);

  await bootWorker(t, { chrome });

  assert.deepEqual(chrome.tabGroups.updateCalls, [
    { groupId: 900, properties: { title: "disconnected · X" } },
  ]);
  const groups = [...chrome.tabGroups.groups.values()];
  assert.deepEqual(
    groups.map(({ title, color }) => [title, color]),
    [
      ["disconnected · X", "red"],
      ["my list", "blue"],
      ["disconnected · Y", "green"],
    ],
  );
  assert.deepEqual(errorsLogged(), []);
});

test("at worker start a stored group gets the stored name once, also when the query finds it", async (t) => {
  const chrome = fakeChrome({
    storage: { session: { groups: { [CLIENT]: { 1: 900 } }, clients: { [CLIENT]: HERMES } } },
  });
  addGroups(chrome, [{ id: 900, title: "agent · old", color: "red" }]);

  await bootWorker(t, { chrome });

  assert.deepEqual(chrome.tabGroups.updateCalls, [
    { groupId: 900, properties: { title: "disconnected · hermes" } },
  ]);
  assert.equal("groups" in chrome.storage.session.data, false, "the clear still runs");
});

test("a failed tabGroups.query at worker start is logged, and the stored groups still change", async (t) => {
  const chrome = fakeChrome({ storage: { session: { groups: { [CLIENT]: { 1: 900 } } } } });
  addGroups(chrome, [{ id: 900, title: "agent · old", color: "red" }]);
  chrome.tabGroups.failNext("query", "refused");

  await bootWorker(t, { chrome });

  assert.equal(chrome.tabGroups.groups.get(900)!.title, "disconnected · unknown");
  assert.equal(errorsLogged().length, 1);
});

test("a busy strip at worker start retries once, and connect waits for it", async (t) => {
  const chrome = fakeChrome();
  addGroups(chrome, [{ id: 900, title: "agent · X", color: "red" }]);
  chrome.tabGroups.failNext("update", TAB_STRIP_TEXT);

  const env = await bootWorker(t, { chrome });
  assert.equal(chrome.connects.length, 0, "connect waits for the hook");
  await tick(env, STRIP_RETRY_MS);

  assert.equal(chrome.tabGroups.groups.get(900)!.title, "disconnected · X");
  assert.equal(chrome.connects.length, 1);
  assert.deepEqual(errorsLogged(), []);
});

test("a retry timer of a stopped worker does not run after a restart", async (t) => {
  const env = await bootWorker(t);
  env.port.close();
  await flush();
  await restart(env);
  assert.equal(env.chrome.connects.length, 2);
  await tick(env, 1_000);
  assert.equal(env.chrome.connects.length, 2);
});

test("concurrent start and onInstalled make one browser_id", async (t) => {
  const chrome = fakeChrome();
  const env = await bootWorker(t, { chrome, settle: false });
  chrome.runtime.onInstalled.fire({ reason: "install" });
  chrome.runtime.onInstalled.fire({ reason: "install" });
  await flush();
  assert.equal(chrome.storage.local.writes, 1);
  assert.equal(hellos(env.port)[0].browser_id, chrome.storage.local.data.browser_id);
});

test("all listeners exist before any await", async (t) => {
  const { chrome } = await bootWorker(t);
  assert.deepEqual(chrome.listenersAtFirstStorage(), {
    onInstalled: 1,
    onStartup: 1,
    onAlarm: 1,
    onDetach: 1,
    onEvent: 1,
    tabsOnRemoved: 1,
    tabsOnUpdated: 1,
    tabsOnCreated: 1,
    tabsOnReplaced: 1,
    navigationTarget: 1,
    navigationCommitted: 1,
    navigationError: 1,
    groupOnRemoved: 1,
    storageOnChanged: 1,
    windowsOnRemoved: 1,
    onConnect: 1,
    onMessage: 1,
    menuOnClicked: 1,
    onCommand: 1,
    downloadsOnCreated: 1,
    downloadsOnChanged: 1,
  });
});

test("the alarm is created with period 0.5 at each start", async (t) => {
  const env = await bootWorker(t);
  const created = { name: "lba-reconnect", info: { periodInMinutes: 0.5 } };
  assert.deepEqual(env.chrome.alarms.created, [created]);
  await restart(env);
  assert.deepEqual(env.chrome.alarms.created, [created, created]);
});

test("a failed setPanelBehavior does not stop connect", async (t) => {
  const chrome = fakeChrome({ panelRejects: true });
  const env = await bootWorker(t, { chrome });
  assert.deepEqual(chrome.sidePanel.behaviors, [{ openPanelOnActionClick: true }]);
  assert.equal(hellos(env.port).length, 1);
});

test("dist modules have relative imports that exist and no top-level await", () => {
  const dist = join(EXT_DIR, "dist");
  const files = readdirSync(dist, { recursive: true, encoding: "utf8" }).filter((f) => f.endsWith(".js"));
  assert.ok(files.includes("worker.js"));
  let imports = 0;
  for (const file of files) {
    const text = readFileSync(join(dist, file), "utf8");
    for (const [, from, bare] of text.matchAll(/\bfrom\s+"([^"]+)"|^import\s+"([^"]+)"/gm)) {
      const target = from ?? bare;
      imports++;
      assert.match(target, /^\.\.?\/.+\.js$/, `${file}: import ${target}`);
      assert.ok(existsSync(join(dist, dirname(file), target)), `${file}: import ${target}`);
    }
    assert.doesNotMatch(text, /\bimport\(/, `${file}: dynamic import`);
    const topLevel = text.split("\n").filter((line) => !/^\s|^\/\//.test(line));
    assert.deepEqual(topLevel.filter((line) => /\bawait\b/.test(line)), [], `${file}: top-level await`);
  }
  assert.ok(imports >= 4, "the scan found the imports of worker.js");
});

// The prompt core (#249) adds no storage key: #241 added each key of spec 17.4, Storage,
// once (plan 7.1, measure 3). Its end of a closed tab comes through the onTabDropped hook,
// so the tabs.onRemoved listener of worker.ts keeps the four lines of #251, with the window
// check of #262 after dropSafety.
test("the prompt core adds no storage key and no line to the tabs.onRemoved listener", async () => {
  const { STORAGE_KEYS } = await import("../dist/store.js");
  assert.deepEqual(Object.values(STORAGE_KEYS), [
    "browser_id",
    "clients",
    "tab_sets",
    "gone",
    "host_error",
    "groups",
    "client_colors",
    "prompts",
    "prompt_window",
    "call_ring",
    "popups",
    "left_group",
    "stopped",
    "shortcut",
    "dialog_tabs",
    "site_always",
    "category_allow",
    "site_session",
    "grants",
    "tab_safety",
    "declined_targets",
    "secret_attempts",
    "held_downloads",
    "category_state",
    // The four session keys of spec 17.5 (AM7, AM10; #398). One has no reader yet (page_scripts,
    // #406); #407 reads and writes download_log, #414 network_tabs, and #415 recording_tabs.
    "download_log",
    "page_scripts",
    "network_tabs",
    "recording_tabs",
  ]);
  const worker = readFileSync(join(EXT_DIR, "src", "worker.ts"), "utf8");
  const listener = /chrome\.tabs\.onRemoved\.addListener\(\(tabId\) => \{\n([\s\S]*?)\n\}\);/.exec(worker);
  assert.ok(listener, "the listener is there");
  assert.deepEqual(listener[1].split("\n").map((line) => line.trim()), [
    "endForTab(tabId, unknownTabError(tabId));",
    "forgetTab(tabId);",
    "dropSafety(tabId).catch(console.error);",
    "routerStep(closeWindowIfDone).catch(console.error);",
    "dropTab(tabId).catch(console.error);",
  ]);
});
