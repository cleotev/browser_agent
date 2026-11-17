import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import {
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  fakeChrome,
  flush,
  hellos,
  restart,
  tick,
  EXTENSION_NAME,
} from "./fake_chrome.ts";
import { EXT_DIR } from "./support.ts";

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
  assert.deepEqual(data.client_colors, [CLIENT]);
  assert.equal(chrome.debugger.attached.size, 0);
  assert.equal(chrome.tabs.closed.size, 0);
  assert.equal(chrome.action.text, "");
  assert.equal(chrome.action.title, EXTENSION_NAME);
});

test("a start that changes no storage still paints over a stale badge", async (t) => {
  const chrome = fakeChrome({ storage: { session: { gone: [] } } });
  chrome.action.text = "ON";
  await bootWorker(t, { chrome });
  assert.equal(chrome.storage.session.writes, 1, "a set with no change");
  assert.equal(chrome.action.text, "");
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
    groupOnRemoved: 1,
    storageOnChanged: 1,
    windowsOnRemoved: 1,
    onConnect: 1,
    onMessage: 1,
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
