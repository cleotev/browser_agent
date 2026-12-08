import assert from "node:assert/strict";
import { test } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { labelOk, shownChange } from "../dist/store.js";
import {
  bootWorker,
  CLIENT,
  clientGone,
  daemonHello,
  flush,
  readFixture,
  request,
  responseTo,
  sayHello,
  tabOpenTool,
} from "./fake_chrome.ts";

const FIELDS = { client_name: "codex", client_path: "/bin/codex" };
// The versions of the fixture hello, which a record keeps (#485).
const HELLO = readFixture("event_hello_daemon.json");
const VERSIONS = { protocol_version: HELLO.protocol_version, lba_version: HELLO.lba_version };
const GROUP = 7;
const PLACE = { windowId: 1, groupId: GROUP };

test("two concurrent tab_open store writes keep both tabs", async (t) => {
  const ran: number[] = [];
  const env = await bootWorker(t, {
    after: ({ dispatch, store }) => {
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
      ...VERSIONS,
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
    [CLIENT]: { ...FIELDS, label: "Home", profile_directory: "Profile 2", paired: true, ...VERSIONS },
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

  const first = {
    client_name: "claude-code",
    client_path: "/path/to/claude",
    label: null,
    profile_directory: null,
    paired: false,
    ...VERSIONS,
  };
  assert.deepEqual(updates, [
    { client: CLIENT, previous: null, record: first },
    { client: CLIENT, previous: first, record: { ...first, client_name: "codex" } },
  ]);
});

// The panel reads both to show V1 or V2 (spec 17.6, S5; #485). They are the values of the
// version check, so a value is not kept from the hello before, and a release that is gone
// shows "unknown" (E9).
test("a daemon hello stores the protocol_version and the lba_version of the version check, a later hello replaces them, and a value that is absent or of another type is stored as the check reads it", async (t) => {
  const env = await bootWorker(t);
  const stored = () => env.chrome.storage.session.data.clients[CLIENT];
  const versions = () => [stored().protocol_version, stored().lba_version];

  env.port.deliver(daemonHello({ protocol_version: PROTOCOL_VERSION + 1, lba_version: "0.6.0" }));
  await flush();
  assert.deepEqual(versions(), [PROTOCOL_VERSION + 1, "0.6.0"]);

  const { lba_version: _, ...old } = daemonHello({ protocol_version: PROTOCOL_VERSION - 1 });
  env.port.deliver(old);
  await flush();
  assert.deepEqual(versions(), [PROTOCOL_VERSION - 1, ""]);

  // The check reads a protocol that is no number as 0, and it refuses each call.
  env.port.deliver(daemonHello({ protocol_version: "6", lba_version: 7 }));
  await flush();
  assert.deepEqual(versions(), [0, ""]);
});

test("lists is not stored", async (t) => {
  const env = await bootWorker(t);
  env.port.deliver(daemonHello({ lists: { allow: ["a.example"] } }));
  await flush();
  const record = env.chrome.storage.session.data.clients[CLIENT];
  assert.equal("lists" in record, false);
  assert.equal(JSON.stringify(env.chrome.storage.session.data).includes("a.example"), false);
});

test("a daemon hello stores its profiles, a hello with none keeps them, and [] replaces them", async (t) => {
  const env = await bootWorker(t);
  const stored = () => env.chrome.storage.session.data.clients[CLIENT];
  const withProfiles = readFixture("event_hello_daemon_profiles.json");

  env.port.deliver({ ...withProfiles, client: CLIENT });
  await flush();
  assert.deepEqual(stored().profiles, withProfiles.profiles);

  env.port.deliver(daemonHello());
  await flush();
  assert.deepEqual(stored().profiles, withProfiles.profiles);

  env.port.deliver({ ...readFixture("event_hello_daemon_profiles_empty.json"), client: CLIENT });
  await flush();
  assert.deepEqual(stored().profiles, []);
});

test("a profiles entry that is not a directory and a name is dropped", async (t) => {
  const env = await bootWorker(t);
  const profiles = [
    { directory: "A", name: "a" },
    { directory: 7, name: "x" },
    "y",
    null,
    { directory: "B" },
  ];
  env.port.deliver(daemonHello({ profiles }));
  await flush();
  assert.deepEqual(env.chrome.storage.session.data.clients[CLIENT].profiles, [
    { directory: "A", name: "a" },
  ]);
});

test("labelOk counts code points", () => {
  const family = "👨‍👩‍👧"; // 5 code points, 8 UTF-16 units.
  assert.equal(labelOk(""), false);
  assert.equal(labelOk("x"), true);
  assert.equal(labelOk("a".repeat(40)), true);
  assert.equal(labelOk("a".repeat(41)), false);
  assert.equal(labelOk(family.repeat(8)), true);
  assert.equal(family.repeat(8).length, 64);
  assert.equal(labelOk(`${family.repeat(8)}a`), false);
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

// Exited clients (#225; spec 17.3, Exited clients): the newest exit of each identity keeps
// its record, up to three, and the gone list keeps each id.
test("#225 the three newest exits keep their records, by exit order and not by key, and an id with no record does not count", async (t) => {
  const env = await bootWorker(t);
  const { store } = env.mods;
  for (const client of ["101", "102", "103", "104"]) await sayHello(env, `client-${client}`, client);
  for (const client of ["104", "103", "102", "101", "999"]) await store.markGone(client);

  const { clients, gone } = env.chrome.storage.session.data;
  assert.deepEqual(Object.keys(clients), ["101", "102", "103"]);
  assert.deepEqual(gone, ["104", "103", "102", "101", "999"]);
  assert.equal(await store.addTab("104", 12), false, "a dropped id still stops a late write");
});

// Three exits, so the cap drops nothing: only the identity rule drops 101.
test("#225 an identity is the name and the path: an older exit of the same identity goes, and a different path stays", async (t) => {
  const env = await bootWorker(t);
  const { store } = env.mods;
  const hellos = [
    ["101", "alpha", "/bin/alpha"],
    ["102", "alpha", "/opt/alpha"],
    ["103", "alpha", "/bin/alpha"],
  ];
  for (const [client, client_name, client_path] of hellos) {
    env.port.deliver(daemonHello({ client, client_name, client_path }));
  }
  await flush();
  for (const [client] of hellos) await store.markGone(client);

  const { clients, gone } = env.chrome.storage.session.data;
  assert.deepEqual(Object.keys(clients), ["102", "103"]);
  assert.deepEqual(gone, ["101", "102", "103"]);
});

test("#225 a port loss keeps the records of the three newest exits, and a hello brings a record back", async (t) => {
  const env = await bootWorker(t);
  const ids = ["101", "102", "103", "104", "105"];
  for (const client of ids) await sayHello(env, `client-${client}`, client);
  await env.mods.store.markAllGone();
  const session = env.chrome.storage.session;
  assert.deepEqual(Object.keys(session.data.clients), ["103", "104", "105"]);
  assert.deepEqual(session.data.gone, ids);

  await sayHello(env, "client-101", "101");
  assert.deepEqual(Object.keys(session.data.clients), ["101", "103", "104", "105"]);
  assert.deepEqual(session.data.gone, ["102", "103", "104", "105"]);
});

// Four identities, so the cap of three drops the oldest exit, 101, at the port loss.
test("#407 AM62: a port loss keeps the download_log lists, and the list of an id whose record droppedExits drops goes in the same write", async (t) => {
  const env = await bootWorker(t);
  for (const client of ["101", "102", "103", "104"]) await sayHello(env, `client-${client}`, client);
  const session = env.chrome.storage.session;
  const entry = (id: number) => ({ id, name: `f-${id}.txt`, url: `http://127.0.0.1:8765/files/f-${id}.txt`, state: "held", tab_id: 12, at: 1 });
  session.data.download_log = { "101": [entry(1)], "104": [entry(2)] };
  const changes: Record<string, unknown>[] = [];
  session.onChanged.addListener((change: Record<string, unknown>) => changes.push(change));

  await env.mods.store.markAllGone();
  assert.deepEqual(Object.keys(session.data.clients), ["102", "103", "104"]);
  assert.deepEqual(session.data.download_log, { "104": [entry(2)] });
  const withClients = changes.filter((change) => "clients" in change);
  assert.equal(withClients.length, 1);
  assert.ok("download_log" in withClients[0], "one write");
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

test("takeTabSet returns the set and changes only that client", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  await store.addTab("1", 11, PLACE);
  await store.addTab("1", 12, PLACE);
  await store.addTab("2", 22, { windowId: 1, groupId: 8 });
  const writes = chrome.storage.session.writes;

  assert.deepEqual(await store.takeTabSet("1"), { tabs: [11, 12], groupIds: [GROUP] });

  assert.equal(chrome.storage.session.writes, writes + 1);
  assert.deepEqual(await store.getTabSets(), { 2: [22] });
  assert.deepEqual(await store.getGroups(), { 2: { 1: 8 } });
});

test("takeTabSet of an empty client writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.addTab("2", 22);
  const writes = chrome.storage.session.writes;
  assert.deepEqual(await mods.store.takeTabSet("1"), { tabs: [], groupIds: [] });
  assert.equal(chrome.storage.session.writes, writes);
});

test("takeTabSet with only a group entry drops it and returns no tabs", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.updateSession("groups", () => ({ 1: { 1: GROUP } }));
  assert.deepEqual(await mods.store.takeTabSet("1"), { tabs: [], groupIds: [GROUP] });
  assert.deepEqual(chrome.storage.session.data.groups, {});
});

test("takeTabSet returns the group id of each window of the client", async (t) => {
  const { mods } = await bootWorker(t);
  const { store } = mods;
  await store.addTab("1", 11, PLACE);
  await store.addTab("1", 12, { windowId: 2, groupId: 9 });
  await store.addTab("2", 22, { windowId: 2, groupId: 8 });

  assert.deepEqual(await store.takeTabSet("1"), { tabs: [11, 12], groupIds: [GROUP, 9] });
  assert.deepEqual(await store.getGroups(), { 2: { 2: 8 } });
});

test("addTab with a place writes the set and the group in one write", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const writes = chrome.storage.session.writes;
  assert.equal(await mods.store.addTab(CLIENT, 12, PLACE), true);
  assert.equal(chrome.storage.session.writes, writes + 1);
  assert.deepEqual(chrome.storage.session.data.tab_sets, { [CLIENT]: [12] });
  assert.deepEqual(chrome.storage.session.data.groups, { [CLIENT]: { 1: GROUP } });
});

test("addTab with a place for a gone client writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.markGone(CLIENT);
  const writes = chrome.storage.session.writes;
  assert.equal(await mods.store.addTab(CLIENT, 12, PLACE), false);
  assert.equal(chrome.storage.session.writes, writes);
  assert.equal(chrome.storage.session.data.groups, undefined);
});

test("addTab with a place for a tab in the set still writes the place", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 12);
  await mods.store.addTab(CLIENT, 12, PLACE);
  assert.deepEqual(chrome.storage.session.data.tab_sets, { [CLIENT]: [12] });
  assert.deepEqual(chrome.storage.session.data.groups, { [CLIENT]: { 1: GROUP } });
});

test("addTab with a second window keeps the first", async (t) => {
  const { mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 12, PLACE);
  await mods.store.addTab(CLIENT, 13, { windowId: 2, groupId: 8 });
  assert.deepEqual(await mods.store.getGroups(), { [CLIENT]: { 1: GROUP, 2: 8 } });
});

test("addTab with no place and a tab in the set writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 12);
  const writes = chrome.storage.session.writes;
  await mods.store.addTab(CLIENT, 12);
  assert.equal(chrome.storage.session.writes, writes);
});

test("forgetGroup removes the id under every client", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  await store.updateSession("groups", () => ({ 1: { 1: GROUP, 2: 8 }, 2: { 3: GROUP } }));
  await store.forgetGroup(GROUP);
  assert.deepEqual(chrome.storage.session.data.groups, { 1: { 2: 8 } });
});

test("forgetGroup of an unknown id writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 12, PLACE);
  const writes = chrome.storage.session.writes;
  await mods.store.forgetGroup(GROUP + 1);
  assert.equal(chrome.storage.session.writes, writes);
});

test("adoptGroup moves an id to the new window", async (t) => {
  const { mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 12, PLACE);
  await mods.store.addTab(CLIENT, 13, { windowId: 3, groupId: 8 });
  await mods.store.adoptGroup(CLIENT, 2, GROUP);
  assert.deepEqual(await mods.store.getGroups(), { [CLIENT]: { 2: GROUP, 3: 8 } });
});

test("adoptGroup with no entry for the client adds one", async (t) => {
  const { mods } = await bootWorker(t);
  await mods.store.adoptGroup(CLIENT, 2, GROUP);
  assert.deepEqual(await mods.store.getGroups(), { [CLIENT]: { 2: GROUP } });
});

test("adoptGroup for a gone client writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.markGone(CLIENT);
  const writes = chrome.storage.session.writes;
  await mods.store.adoptGroup(CLIENT, 2, GROUP);
  assert.equal(chrome.storage.session.writes, writes);
  assert.deepEqual(await mods.store.getGroups(), {});
});

test("adoptGroup with window -1 writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.addTab(CLIENT, 12, PLACE);
  await mods.store.addTab(CLIENT, 13, { windowId: 3, groupId: 8 });
  const writes = chrome.storage.session.writes;
  await mods.store.adoptGroup(CLIENT, -1, GROUP);
  assert.equal(chrome.storage.session.writes, writes);
  assert.deepEqual(await mods.store.getGroups(), { [CLIENT]: { 1: GROUP, 3: 8 } });
});

test("clearTabSets removes groups and keeps client_colors", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  await store.addTab(CLIENT, 12, PLACE);
  await store.colorIndex(CLIENT);
  await store.clearTabSets();
  const { data } = chrome.storage.session;
  assert.equal("tab_sets" in data, false);
  assert.equal("groups" in data, false);
  assert.deepEqual(data.client_colors, [CLIENT]);
});

// A tab with no group (spec 17.3, New tabs, D20) keeps its host only while it is in a set.
test("addTab with a host lists the tab in popups and writes no group, and each way out of a set drops the host", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const { data } = chrome.storage.session;
  await store.addTab(CLIENT, 12, { host: "127.0.0.1:8765" });
  await store.addTab(CLIENT, 13, { host: "localhost:9000" });
  await store.addTab("777", 14, { host: "[::1]:8765" });
  assert.deepEqual(await store.getTabSets(), { [CLIENT]: [12, 13], 777: [14] });
  assert.deepEqual(await store.getGroups(), {});
  assert.deepEqual(data.popups, { 12: "127.0.0.1:8765", 13: "localhost:9000", 14: "[::1]:8765" });

  assert.equal(await store.removeTab(12), CLIENT);
  assert.deepEqual(data.popups, { 13: "localhost:9000", 14: "[::1]:8765" });
  assert.deepEqual((await store.takeTabSet(CLIENT)).tabs, [13]);
  assert.deepEqual(data.popups, { 14: "[::1]:8765" });
  await store.clearTabSets();
  assert.equal("popups" in chrome.storage.session.data, false);
});

test("removeTab of a grouped tab leaves the hosts of others alone", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  await store.addTab(CLIENT, 12, PLACE);
  await store.addTab(CLIENT, 13, { host: "127.0.0.1:8765" });
  await store.removeTab(12);
  assert.deepEqual(chrome.storage.session.data.popups, { 13: "127.0.0.1:8765" });
});

test("setPopupHost changes a stored host, and writes nothing for a tab with no host or the same host", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  await store.addTab(CLIENT, 13, { host: "127.0.0.1:8765" });
  await store.setPopupHost(13, "localhost:9000");
  assert.deepEqual(chrome.storage.session.data.popups, { 13: "localhost:9000" });
  const { writes } = chrome.storage.session;
  await store.setPopupHost(13, "localhost:9000");
  await store.setPopupHost(12, "other.example");
  assert.equal(chrome.storage.session.writes, writes);
  assert.deepEqual(chrome.storage.session.data.popups, { 13: "localhost:9000" });
});

// The title of a tab with a dialog mark (#223; spec 17.3, Dialogs, item 7) shows only for a
// tab in a set.
test("#223 setDialogTab keeps the title of a set tab only, a write with no change writes nothing, dropDialogTab drops it, and clearTabSets clears the key", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const { data } = chrome.storage.session;
  await store.addTab(CLIENT, 12, PLACE);
  await store.setDialogTab(12, "LBA dialog");
  await store.setDialogTab(99, "Gone tab");
  assert.deepEqual(data.dialog_tabs, { 12: "LBA dialog" });

  const { writes } = chrome.storage.session;
  await store.setDialogTab(12, "LBA dialog");
  await store.dropDialogTab(13);
  assert.equal(chrome.storage.session.writes, writes);
  await store.dropDialogTab(12);
  assert.deepEqual(data.dialog_tabs, {});

  await store.setDialogTab(12, "");
  assert.deepEqual(data.dialog_tabs, { 12: "" });
  await store.clearTabSets();
  assert.equal("dialog_tabs" in data, false);
});

// A tab that leaves its set loses its dialog title with it, also while its mark stays in
// the worker, so no stale entry stays (#223, follow-up in #227).
test("#223 removeTab and takeTabSet drop the dialog title of each tab that leaves the set, and keep the other titles", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const { data } = chrome.storage.session;
  for (const [client, tabId] of [[CLIENT, 12], [CLIENT, 13], ["777", 14]] as const) {
    await store.addTab(client, tabId, PLACE);
    await store.setDialogTab(tabId, `LBA dialog ${tabId}`);
  }
  assert.deepEqual(data.dialog_tabs, { 12: "LBA dialog 12", 13: "LBA dialog 13", 14: "LBA dialog 14" });

  assert.equal(await store.removeTab(12), CLIENT);
  assert.deepEqual(data.dialog_tabs, { 13: "LBA dialog 13", 14: "LBA dialog 14" });
  assert.deepEqual((await store.takeTabSet(CLIENT)).tabs, [13]);
  assert.deepEqual(data.dialog_tabs, { 14: "LBA dialog 14" });

  // The mark of a tab in no set writes no new entry.
  await store.setDialogTab(13, "LBA dialog 13");
  assert.deepEqual(data.dialog_tabs, { 14: "LBA dialog 14" });
});

// A replaced tab (D78, A16; spec 17.4, Storage, item 3): the new id takes the place of the
// old one in one step.
test("#251 replaceTab moves the id in its place in the set, the host, and the left-group note in one write, drops the dialog title of the old id, and gives the owner", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const { session } = chrome.storage;
  const { data } = session;
  await store.addTab(CLIENT, 11, PLACE);
  await store.addTab(CLIENT, 12, { host: "127.0.0.1:8765" });
  await store.addTab(CLIENT, 14, PLACE);
  await store.setDialogTab(12, "LBA dialog");
  await store.setDialogTab(11, "Other");
  await store.noteLeftGroup("777", 13);
  const writes = session.writes;

  assert.equal(await store.replaceTab(40, 12), CLIENT);

  assert.equal(session.writes, writes + 1);
  assert.deepEqual(data.tab_sets, { [CLIENT]: [11, 40, 14] });
  assert.deepEqual(data.popups, { 40: "127.0.0.1:8765" });
  assert.deepEqual(data.dialog_tabs, { 11: "Other" }, "the title of the old id goes and does not move (#251: the dialog went with the old page)");
  assert.deepEqual(data.groups, { [CLIENT]: { 1: GROUP } });
  assert.deepEqual(data.left_group, { 777: 13 });
  assert.equal(await store.ownerOf(40), CLIENT);
  assert.equal(await store.ownerOf(12), null);

  assert.equal(await store.replaceTab(41, 13), null);
  assert.equal(session.writes, writes + 2);
  assert.deepEqual(data.left_group, { 777: 41 });
  assert.deepEqual(data.tab_sets, { [CLIENT]: [11, 40, 14] });
});

test("#251 replaceTab of a tab that no key names writes nothing and gives null", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const { session } = chrome.storage;
  await store.addTab(CLIENT, 11, PLACE);
  await store.addTab(CLIENT, 12, { host: "127.0.0.1:8765" });
  await store.setDialogTab(11, "LBA dialog");
  await store.noteLeftGroup("777", 13);
  const before = structuredClone(session.data);
  const writes = session.writes;

  assert.equal(await store.replaceTab(40, 99), null);

  assert.equal(session.writes, writes);
  assert.deepEqual(session.data, before);
});

test("colorIndex follows arrival and not the number order of pids", async (t) => {
  const { mods } = await bootWorker(t);
  const { store } = mods;
  assert.equal(await store.colorIndex("900"), 0);
  assert.equal(await store.colorIndex("100"), 1);
  assert.equal(await store.colorIndex("900"), 0);
  assert.equal(await store.colorIndex("500"), 2);
});

test("colorIndex for a known client writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.colorIndex(CLIENT);
  const writes = chrome.storage.session.writes;
  await mods.store.colorIndex(CLIENT);
  assert.equal(chrome.storage.session.writes, writes);
});

test("two concurrent colorIndex calls get two indexes", async (t) => {
  const { mods } = await bootWorker(t);
  const { store } = mods;
  assert.deepEqual(await Promise.all([store.colorIndex("1"), store.colorIndex("2")]), [0, 1]);
});

test("readBadgeInputs gives empty defaults", async (t) => {
  const { mods } = await bootWorker(t);
  assert.deepEqual(await mods.store.readBadgeInputs(), {
    sets: {},
    gone: [],
    clients: {},
    prompts: {},
    stopped: false,
    alert: false,
  });
});

test("readBadgeInputs reads all four keys in one get", async (t) => {
  const env = await bootWorker(t);
  const { store } = env.mods;
  const { session } = env.chrome.storage;
  env.port.deliver(daemonHello());
  await flush();
  await store.addTab(CLIENT, 12);
  await store.markGone("777");
  await store.updateSession("prompts", () => ({ "a-browser": { id: "p" } }));
  await flush(); // The badge reads after each of these writes.
  const reads = session.reads;

  const inputs = await store.readBadgeInputs();

  assert.equal(session.reads, reads + 1);
  assert.deepEqual(inputs.sets, { [CLIENT]: [12] });
  assert.deepEqual(inputs.gone, ["777"]);
  assert.equal(inputs.clients[CLIENT].client_name, "claude-code");
  assert.deepEqual(inputs.prompts, { "a-browser": { id: "p" } });
});

test("call_ring and prompt_window are outside BADGE_KEYS", async (t) => {
  const { mods } = await bootWorker(t);
  const { BADGE_KEYS, STORAGE_KEYS } = mods.store;
  assert.equal(BADGE_KEYS.includes(STORAGE_KEYS.callRing), false);
  assert.equal(BADGE_KEYS.includes(STORAGE_KEYS.promptWindow), false);
});

test("updateRing reads both keys in one get", async (t) => {
  const env = await bootWorker(t);
  const { session } = env.chrome.storage;
  env.port.deliver(daemonHello());
  await flush();
  await env.mods.store.updateSession("call_ring", () => [{ id: "a" }]);
  const reads = session.reads;

  const seen: unknown[] = [];
  await env.mods.store.updateRing((ring: unknown[], clients: Record<string, any>) => {
    seen.push(ring, clients[CLIENT].client_name);
    return ring;
  });

  assert.equal(session.reads, reads + 1);
  assert.deepEqual(seen, [[{ id: "a" }], "claude-code"]);
});

test("updateRing with no change writes nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const writes = chrome.storage.session.writes;
  await mods.store.updateRing((ring: unknown[]) => ring);
  assert.equal(chrome.storage.session.writes, writes);
  assert.equal("call_ring" in chrome.storage.session.data, false);
});

test("updateRing writes a new ring", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  await mods.store.updateRing((ring: unknown[]) => [...ring, { id: "a" }]);
  assert.deepEqual(chrome.storage.session.data.call_ring, [{ id: "a" }]);
});

test("the prompt window id is set, read, and cleared", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  assert.equal(await store.getPromptWindow(), null);
  await store.setPromptWindow(9);
  assert.equal(await store.getPromptWindow(), 9);
  await store.setPromptWindow(null);
  assert.equal(await store.getPromptWindow(), null);
  assert.equal("prompt_window" in chrome.storage.session.data, false);
});

test("updatePrompts starts from empty and getPrompts reads the result", async (t) => {
  const { mods } = await bootWorker(t);
  const { store } = mods;
  assert.deepEqual(await store.getPrompts(), {});
  await store.updatePrompts((prompts: object) => ({ ...prompts, a: { surface: "window" } }));
  assert.deepEqual(await store.getPrompts(), { a: { surface: "window" } });
});

test("group writes share the chain and lose nothing", async (t) => {
  const { mods } = await bootWorker(t);
  const { store } = mods;
  await Promise.all([
    store.addTab("1", 11, { windowId: 1, groupId: 7 }),
    store.adoptGroup("2", 1, 8),
    store.addTab("3", 33, { windowId: 2, groupId: 9 }),
    store.forgetGroup(7),
    store.addTab("1", 12, { windowId: 2, groupId: 10 }),
  ]);
  assert.deepEqual(await store.getGroups(), { 1: { 2: 10 }, 2: { 1: 8 }, 3: { 2: 9 } });
  assert.deepEqual(await store.getTabSets(), { 1: [11, 12], 3: [33] });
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

// The step of tab_safety.ts (#251): it writes only a change.
test("#251 changeSession writes nothing for its input, removes the key for undefined, writes a new value once, and gives the value after the step", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const { session } = chrome.storage;
  const key = store.STORAGE_KEYS.tabSafety;
  const remove = t.mock.method(session, "remove");
  const writes = session.writes;
  const same = (current: unknown) => current;

  assert.equal(await store.changeSession(key, same), undefined, "an absent key, unchanged");
  assert.equal(session.writes, writes);
  assert.equal(remove.mock.callCount(), 0);
  assert.equal(key in session.data, false);

  const value = { 21: { state: "user", mode: null, sticky: [], masked: [] } };
  assert.deepEqual(await store.changeSession(key, () => value), value);
  assert.equal(session.writes, writes + 1);
  assert.deepEqual(session.data[key], value);

  assert.deepEqual(await store.changeSession(key, same), value, "a stored key, unchanged");
  assert.equal(session.writes, writes + 1);
  assert.equal(remove.mock.callCount(), 0);

  assert.equal(await store.changeSession(key, () => undefined), undefined);
  assert.equal(remove.mock.callCount(), 1);
  assert.deepEqual(remove.mock.calls[0].arguments, [key]);
  assert.equal(key in session.data, false);
  assert.equal(session.writes, writes + 1);
});

test("#251 changeSession shares the chain: 50 concurrent increments lose nothing", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const { store } = mods;
  const writes: Promise<unknown>[] = [];
  for (let i = 0; i < 100; i++) {
    if (i % 2 === 0) writes.push(store.changeSession("count", (n = 0) => n + 1));
    else writes.push(store.addTab(CLIENT, i));
  }
  await Promise.all(writes);

  const { tab_sets, count } = chrome.storage.session.data;
  assert.equal(count, 50);
  assert.equal(tab_sets[CLIENT].length, 50);
});

test("ensureBrowserId returns one value and keeps it in local storage", async (t) => {
  const { chrome, mods } = await bootWorker(t);
  const id = await mods.store.ensureBrowserId();
  assert.equal(await mods.store.ensureBrowserId(), id);
  assert.equal(chrome.storage.local.data.browser_id, id);
});

// #255: a write of sticky ids only shows nothing, so the badge and the pages skip its repaint
// (#254). The masked nodes and the flags of a type_secret show nothing either (#259, #544). Each
// other change of a watched key shows.
test("shownChange skips a tab_safety change of sticky ids, masked nodes, or type_secret flags only, and shows each other change of a watched key", () => {
  const entry = (fields: object = {}) => ({ state: "agent", mode: null, sticky: [], masked: [], ...fields });
  const change = (oldValue: unknown, newValue: unknown) => ({ tab_safety: { oldValue, newValue } });
  const KEYS = ["tab_safety", "prompts"];
  const hidden: [string, object][] = [
    ["a first sticky id", change(undefined, { 12: entry({ sticky: [{ node: 10 }] }) })],
    ["one more sticky id", change({ 12: entry({ sticky: [{ node: 10 }] }) }, { 12: entry({ sticky: [{ node: 10 }, { node: 11 }] }) })],
    ["the last sticky id goes", change({ 12: entry({ sticky: [{ node: 10 }] }) }, undefined)],
    ["sticky ids beside a state", change({ 12: entry({ state: "user" }) }, { 12: entry({ state: "user", sticky: [{ node: 10 }] }) })],
    ["a masked node", change(undefined, { 12: entry({ masked: [{ node: 3 }] }) })],
    ["the last masked node goes", change({ 12: entry({ masked: [{ frame: "F1", node: 3 }] }) }, { 12: entry() })],
    ["the mark of a password field on a masked node (#309)", change({ 12: entry({ masked: [{ node: 3 }] }) }, { 12: entry({ masked: [{ node: 3, password: true }] }) })],
    ["secret_typed and secret_in_page", change(undefined, { 12: entry({ secret_typed: true, secret_in_page: true }) })],
    ["secret_in_page goes at a commit (#544)", change({ 12: entry({ secret_typed: true, secret_in_page: true }) }, { 12: entry({ secret_typed: true }) })],
    ["history_move", change({ 12: entry({ secret_typed: true }) }, { 12: entry({ secret_typed: true, history_move: true }) })],
    ["a mask beside a mode", change({ 12: entry({ mode: { mode: "ask_each" } }) }, { 12: entry({ mode: { mode: "ask_each" }, masked: [{ node: 3 }] }) })],
  ];
  for (const [name, changes] of hidden) assert.equal(shownChange(changes, KEYS), false, name);
  const shown: [string, object][] = [
    ["a state", change(undefined, { 12: entry({ state: "user" }) })],
    ["a handover", change({ 12: entry() }, { 12: entry({ handover: { kind: "request" } }) })],
    ["a mode", change(undefined, { 12: entry({ mode: { mode: "ask_each" } }) })],
    ["a state beside a masked node", change({ 12: entry({ masked: [{ node: 3 }] }) }, { 12: entry({ state: "user", masked: [{ node: 3 }] }) })],
    ["a field of a later issue", change(undefined, { 12: entry({ cleared: true }) })],
    ["a prompt", { prompts: { newValue: {} } }],
  ];
  for (const [name, changes] of shown) assert.equal(shownChange(changes, KEYS), true, name);
  assert.equal(shownChange({ call_ring: { newValue: [] } }, KEYS), false, "a key that the surface does not watch");
});
