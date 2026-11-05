import assert from "node:assert/strict";
import { test } from "node:test";
import {
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  flush,
  request,
  responseTo,
  tabOpenTool,
} from "./fake_chrome.ts";

const FIELDS = { client_name: "codex", client_path: "/bin/codex" };

test("two concurrent tab_open store writes keep both tabs", async (t) => {
  const ran: number[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch, store }) => {
      dispatch.registerTool("tab_open", tabOpenTool(store, 11));
      dispatch.registerTool("navigate", async (call: any) => {
        ran.push(call.args.tab_id);
        return { result: {} };
      });
    },
  });

  env.port.deliver(request("open-1", "tab_open"));
  env.port.deliver(request("open-2", "tab_open"));
  await flush();
  const first = responseTo(env.port, "open-1").result.tab_id;
  const second = responseTo(env.port, "open-2").result.tab_id;

  env.port.deliver(request("nav-1", "navigate", { tab_id: first }));
  env.port.deliver(request("nav-2", "navigate", { tab_id: second }));
  await flush();
  assert.equal(responseTo(env.port, "nav-1").ok, true);
  assert.equal(responseTo(env.port, "nav-2").ok, true);
  assert.deepEqual(ran.sort(), [first, second].sort());
});

test("100 concurrent mixed writes lose nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const writes: Promise<unknown>[] = [];
  for (let i = 0; i < 100; i++) {
    if (i % 4 === 0) writes.push(store.addTab(CLIENT, i));
    if (i % 4 === 1) writes.push(store.markGone(`gone-${i}`));
    if (i % 4 === 2) writes.push(store.upsertClient(`client-${i}`, FIELDS));
    if (i % 4 === 3) writes.push(store.updateSession("count", (n = 0) => n + 1));
  }
  await Promise.all(writes);

  const { tab_sets, gone, clients, count } = chrome.storage.session.data;
  assert.equal(tab_sets[CLIENT].length, 25);
  assert.equal(gone.length, 25);
  assert.equal(Object.keys(clients).length, 25);
  assert.equal(count, 25);
});

test("a failed write does not stop the chain", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  chrome.storage.session.failSets = 1;
  await assert.rejects(mods.store.addTab(CLIENT, 1), /storage write failed/);
  assert.equal(await mods.store.addTab(CLIENT, 2), true);
  assert.deepEqual(await mods.store.getTabs(CLIENT), [2]);
});

test("a daemon hello stores the name, path, and label", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ label: "Work", profile_directory: "Profile 1", paired: true }));
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.clients, {
    [CLIENT]: {
      client_name: "claude-code",
      client_path: "/path/to/claude",
      label: "Work",
      profile_directory: "Profile 1",
      paired: true,
    },
  });
});

test("a repeat hello updates them", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ label: "Work", profile_directory: "Profile 1", paired: true }));
  env.port.deliver(
    daemonHello({
      ...FIELDS,
      label: "Home",
      profile_directory: "Profile 2",
      paired: true,
    }),
  );
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.clients, {
    [CLIENT]: { ...FIELDS, label: "Home", profile_directory: "Profile 2", paired: true },
  });
});

test("an absent key keeps, null overwrites, paired is kept", async (t) => {
  const env = await bootWorker(t);
  const stored = () => env.chrome.storage.session.data.clients[CLIENT];

  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(
    [stored().label, stored().profile_directory, stored().paired],
    [null, null, false],
  );

  env.port.deliver(daemonHello({ label: "Work", profile_directory: "Profile 1", paired: true }));
  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(
    [stored().label, stored().profile_directory, stored().paired],
    ["Work", "Profile 1", true],
  );

  env.port.deliver(daemonHello({ label: null, profile_directory: null, paired: true }));
  await flush();
  assert.deepEqual(
    [stored().label, stored().profile_directory, stored().paired],
    [null, null, true],
  );

  env.port.deliver(daemonHello({ label: null, profile_directory: null, paired: false }));
  await flush();
  assert.equal(stored().paired, false);
});

test("an empty client_path is stored", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ client_path: "" }));
  await flush();
  assert.equal(env.chrome.storage.session.data.clients[CLIENT].client_path, "");
});

test("onClientUpdate gets previous and record", async (t) => {
  const updates: any[] = [];
  const env = await bootWorker(t, {
    before: ({ dispatch }) => dispatch.onClientUpdate((update: any) => void updates.push(update)),
  });
  env.port.deliver(daemonHello());
  await flush();
  env.port.deliver(daemonHello({ client_name: "codex" }));
  await flush();

  const first = { client_name: "claude-code", client_path: "/path/to/claude", label: null, profile_directory: null, paired: false };
  assert.deepEqual(updates, [
    { client: CLIENT, previous: null, record: first },
    { client: CLIENT, previous: first, record: { ...first, client_name: "codex" } },
  ]);
});

test("lists is not stored", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ lists: { allow: ["a.example"] } }));
  await flush();
  const record = env.chrome.storage.session.data.clients[CLIENT];
  assert.equal("lists" in record, false);
  assert.equal(JSON.stringify(env.chrome.storage.session.data).includes("a.example"), false);
});

test("gone, then hello, then not gone", async (t) => {
  const env = await bootWorker(t);
  const session = env.chrome.storage.session;
  env.port.deliver(clientGone());
  await flush();
  assert.deepEqual(session.data.gone, [CLIENT]);
  assert.equal(await env.mods.store.addTab(CLIENT, 12), false);

  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(session.data.gone, []);
  assert.equal(await env.mods.store.addTab(CLIENT, 12), true);
});

test("markAllGone keeps earlier entries and adds no duplicate", async (t) => {
  const env = await bootWorker(t);
  const { store } = env.mods;
  env.port.deliver(daemonHello());
  env.port.deliver(daemonHello({ client: "777" }));
  await flush();
  await store.markGone("888");
  await store.markGone(CLIENT);

  await store.markAllGone();
  assert.deepEqual(env.chrome.storage.session.data.gone, ["888", CLIENT, "777"]);
  await store.markAllGone();
  assert.deepEqual(env.chrome.storage.session.data.gone, ["888", CLIENT, "777"]);
});

test("a client record survives client_gone", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello());
  await flush();
  env.port.deliver(clientGone());
  await flush();
  assert.equal(env.chrome.storage.session.data.clients[CLIENT].client_name, "claude-code");
});

test("addTab returns false for a gone client and writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.markGone(CLIENT);
  const writes = chrome.storage.session.writes;
  assert.equal(await mods.store.addTab(CLIENT, 12), false);
  assert.equal(chrome.storage.session.writes, writes);
  assert.equal(chrome.storage.session.data.tab_sets, undefined);
});

test("addTab twice holds one entry", async (t) => {
  const { mods } = await bootWorker(t);
  assert.equal(await mods.store.addTab(CLIENT, 12), true);
  assert.equal(await mods.store.addTab(CLIENT, 12), true);
  assert.deepEqual(await mods.store.getTabs(CLIENT), [12]);
});

test("getTabs is oldest first, and an empty set loses its key", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 20);
  await mods.store.addTab(CLIENT, 10);
  assert.deepEqual(await mods.store.getTabs(CLIENT), [20, 10]);
  await mods.store.removeTab(20);
  await mods.store.removeTab(10);
  assert.deepEqual(chrome.storage.session.data.tab_sets, {});
});

test("removeTab returns the owner", async (t) => {
  const { mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 12);
  assert.equal(await mods.store.removeTab(12), CLIENT);
  assert.deepEqual(await mods.store.getTabs(CLIENT), []);
});

test("removeTab of an unknown tab returns null", async (t) => {
  const { mods } = await bootWorker(t);
  assert.equal(await mods.store.removeTab(12), null);
});

test("ownerOf finds the owner", async (t) => {
  const { mods } = await bootWorker(t);
  await mods.store.addTab("1", 11);
  await mods.store.addTab("2", 22);
  assert.equal(await mods.store.ownerOf(22), "2");
  assert.equal(await mods.store.ownerOf(33), null);
});

test("dropTabSet changes only that client", async (t) => {
  const { mods } = await bootWorker(t);
  await mods.store.addTab("1", 11);
  await mods.store.addTab("2", 22);
  await mods.store.dropTabSet("1");
  assert.deepEqual(await mods.store.getTabSets(), { 2: [22] });
});

test("updateSession shares the chain with set writes", async (t) => {
  const { mods } = await bootWorker(t);
  const { store } = mods;
  await Promise.all([
    store.addTab("1", 11),
    store.updateSession(store.STORAGE_KEYS.tabSets, (sets = {}) => ({ ...sets, 2: [22] })),
    store.addTab("3", 33),
  ]);
  assert.deepEqual(await store.getTabSets(), { 1: [11], 2: [22], 3: [33] });
});

test("ensureBrowserId returns one value and keeps it in local storage", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const id = await mods.store.ensureBrowserId();
  assert.equal(await mods.store.ensureBrowserId(), id);
  assert.equal(chrome.storage.local.data.browser_id, id);
});
