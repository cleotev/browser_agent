// The safety state of each tab (#251; spec 17.4, Storage, and Teardown and failure; plan
// 5.1, 5.2, A22, A26, A31, R7, R17). The store is the session key tab_safety, so these
// tests write it through the module, fire the fake events, and restart the worker on the
// same fake storage.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  bootWorker,
  CLIENT,
  type Env,
  FIRST_WINDOW,
  flush,
  NO_GROUP,
  openBlank,
  restart,
  sayHello,
  tabSets,
} from "./fake_chrome.ts";

const TAB = 21;
const OTHER_TAB = 22;
const THIRD_TAB = 23;

const MODE = { mode: "ask_each", reason: "injection", source: "builtin", surface: "panel" };
const CATEGORY_MODE = {
  mode: "ask_each",
  reason: "category",
  match: "financial",
  host: "bank.example",
  source: "user",
};
const HANDOVER = {
  kind: "captcha",
  client: CLIENT,
  host: "127.0.0.1:8765",
  since: 1_000,
  surface: "window",
  panel_window_id: 3,
};
const TOP = { node: 5 };
const IN_FRAME = { frame: "F1", node: 9 };
const FIELD = { node: 7 };
const DEFAULT = { state: "agent", mode: null, sticky: [], masked: [] };
// What fillTab writes.
const FILLED = {
  state: "user",
  mode: MODE,
  sticky: [TOP, IN_FRAME],
  masked: [FIELD],
  handover: HANDOVER,
  cleared: true,
};

// bootSafety starts a worker and puts TAB and OTHER_TAB in the set of CLIENT.
async function bootSafety(t: TestContext): Promise<Env> {
  const env = await bootWorker(t);
  await sayHello(env, "hermes");
  for (const tab of [TAB, OTHER_TAB]) {
    await env.mods.store.addTab(CLIENT, tab);
    env.chrome.tabs.state.set(tab, { groupId: NO_GROUP, windowId: FIRST_WINDOW });
  }
  return env;
}

// The module of the worker that runs now, so a restart gives the new one.
const safety = (env: Env) => env.mods.tabSafety;
const session = (env: Env) => env.chrome.storage.session.data;
const stored = (env: Env) => session(env).tab_safety;
const writes = (env: Env) => env.chrome.storage.session.writes;

// The debugger of the tab is attached, as in a call (core.test.ts, attached).
const attach = (env: Env, tabId: number) => env.mods.cdp.attach(CLIENT, tabId);

async function fillTab(env: Env, tab: number, { masked = true } = {}) {
  const s = safety(env);
  await s.setState(tab, "user");
  await s.setMode(tab, MODE);
  await s.setHandover(tab, HANDOVER);
  await s.addSticky(tab, TOP, IN_FRAME);
  await s.setCleared(tab, true);
  if (masked) await s.maskNode(tab, FIELD);
}

// The two teardowns that run dropAllSafety (A22, A31).
const TEARDOWNS: [string, (env: Env) => Promise<void>][] = [
  ["a worker start", (env) => restart(env)],
  [
    "a port loss",
    async (env) => {
      env.port.close();
      await flush();
    },
  ],
];

// --- The default

test("a tab with no entry reads the default, and the read writes nothing", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  const count = writes(env);
  assert.deepEqual(await s.safetyOf(99), DEFAULT);
  assert.equal(await s.masksAllText(99), false);
  assert.equal(await s.isSticky(99, TOP), false);
  assert.equal(writes(env), count);
  assert.equal("tab_safety" in session(env), false);
});

// --- What keeps an entry: a detach, a Stop, and a leave (A22, R17)

test("A22 a state, a mode with its source, a handover record, two sticky ids, and one masked node live through a debugger detach", async (t) => {
  const env = await bootSafety(t);
  await attach(env, TAB);
  await attach(env, OTHER_TAB);
  assert.deepEqual([...env.chrome.debugger.attached].sort(), [TAB, OTHER_TAB]);
  await fillTab(env, TAB);
  // A mode with the source of a policy file (A24).
  await fillTab(env, OTHER_TAB);
  await safety(env).setMode(OTHER_TAB, CATEGORY_MODE);

  env.chrome.debugger.cancel(); // The person presses Cancel on the debugger bar.
  await flush();

  assert.equal(env.chrome.debugger.attached.size, 0);
  assert.deepEqual(await safety(env).safetyOf(TAB), FILLED);
  assert.deepEqual(await safety(env).safetyOf(OTHER_TAB), { ...FILLED, mode: CATEGORY_MODE });
});

// A Stop ends the handover of a tab (#254; UC44): state agent and no record. Each other
// field stays.
function withoutHandover(entry: any) {
  const { handover: _, ...rest } = entry;
  return { ...rest, state: "agent" };
}

test("A22 a Stop keeps each entry but its handover", async (t) => {
  const env = await bootSafety(t);
  await attach(env, TAB);
  await fillTab(env, TAB);
  await fillTab(env, OTHER_TAB, { masked: false });
  await safety(env).markSecretTyped(OTHER_TAB);
  const before = structuredClone(stored(env));

  env.chrome.commands.press();
  await flush();

  assert.ok(session(env).stopped, "the Stop ran");
  assert.equal(env.chrome.debugger.attached.size, 0, "the Stop detached the tab");
  const kept = Object.fromEntries(Object.entries(before).map(([tab, entry]) => [tab, withoutHandover(entry)]));
  assert.deepEqual(stored(env), kept);
});

test("R17 a tab that leaves its agent set and stays open keeps its entry but its handover", async (t) => {
  const env = await bootSafety(t);
  const tab = await openBlank(env, "open");
  await attach(env, tab);
  assert.equal(env.chrome.debugger.attached.has(tab), true);
  await fillTab(env, tab);
  await safety(env).markSecretTyped(tab);
  const before = structuredClone(stored(env)[tab]);

  await env.chrome.tabs.ungroup(tab); // The person drags the tab out of the agent group.
  await flush();

  assert.equal(Object.values(tabSets(env)).flat().includes(tab), false, "the tab left its set");
  assert.equal(env.chrome.tabs.closed.has(tab), false);
  assert.equal(env.chrome.debugger.attached.has(tab), false);
  assert.deepEqual(stored(env)[tab], withoutHandover(before));
  assert.deepEqual(before, { ...FILLED, secret_typed: true, secret_in_page: true });
});

// --- A worker start and a port loss (A22, A26, A31)

test("teardownSafety drops for worker_start and port_lost, and does nothing for stop", async (t) => {
  const env = await bootSafety(t);
  for (const reason of ["worker_start", "port_lost"]) {
    await fillTab(env, TAB);
    await safety(env).teardownSafety(reason);
    assert.deepEqual(stored(env), { [TAB]: { ...DEFAULT, masked: [FIELD] } }, reason);
  }
  await fillTab(env, TAB);
  const before = structuredClone(stored(env));
  const count = writes(env);
  await safety(env).teardownSafety("stop");
  assert.equal(writes(env), count);
  assert.deepEqual(stored(env), before);
});

for (const [name, teardown] of TEARDOWNS) {
  test(`A22 A26 A31 ${name} keeps only the masked nodes of each tab, and a tab with no masked node leaves the key`, async (t) => {
    const env = await bootSafety(t);
    await fillTab(env, TAB);
    await fillTab(env, OTHER_TAB, { masked: false });

    await teardown(env);

    assert.deepEqual(tabSets(env), {}, "the teardown emptied the sets");
    assert.deepEqual(stored(env), { [TAB]: { ...DEFAULT, masked: [FIELD] } });
    assert.deepEqual(await safety(env).safetyOf(TAB), { ...DEFAULT, masked: [FIELD] });
    assert.deepEqual(await safety(env).safetyOf(OTHER_TAB), DEFAULT);
  });
}

test("a teardown with no tab_safety key, or with each entry in the teardown form, writes nothing, and a default entry goes", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  const remove = t.mock.method(env.chrome.storage.session, "remove");
  const count = writes(env);
  await s.teardownSafety("port_lost");
  assert.equal(writes(env), count);
  assert.equal(remove.mock.callCount(), 0);
  assert.equal("tab_safety" in session(env), false);

  await s.maskNode(TAB, FIELD);
  await s.markSecretTyped(OTHER_TAB);
  const kept = structuredClone(stored(env));
  await s.teardownSafety("port_lost");
  assert.equal(writes(env), count + 2, "only the two writes before the teardown");
  assert.deepEqual(stored(env), kept);

  // A default entry that some writer left goes at a teardown.
  await env.mods.store.changeSession("tab_safety", () => ({ [THIRD_TAB]: DEFAULT }));
  await s.teardownSafety("worker_start");
  assert.equal("tab_safety" in session(env), false);
});

test("A26 after a worker start, a top-frame commit ends the masked node that the start kept, and so does a tab close", async (t) => {
  const env = await bootSafety(t);
  await safety(env).maskNode(TAB, FIELD);
  await safety(env).maskNode(OTHER_TAB, FIELD);
  await restart(env);
  const kept = { ...DEFAULT, masked: [FIELD] };
  assert.deepEqual(stored(env), { [TAB]: kept, [OTHER_TAB]: kept });

  env.chrome.fireCommitted(TAB);
  await flush();
  assert.deepEqual(stored(env), { [OTHER_TAB]: kept });

  env.chrome.closeTab(OTHER_TAB);
  await flush();
  assert.equal("tab_safety" in session(env), false);
});

// --- A new document and a tab close (A12, D32, D52)

test("A12 D52 a top-frame commit clears the sticky ids, the masked nodes, and cleared, and keeps the state, the mode, and the handover", async (t) => {
  const env = await bootSafety(t);
  await fillTab(env, TAB);

  env.chrome.fireCommitted(TAB);
  await flush();

  assert.deepEqual(stored(env)[TAB], {
    state: "user",
    mode: MODE,
    sticky: [],
    masked: [],
    handover: HANDOVER,
  });
});

test("a commit in a frame that is not the top frame, and a top-frame commit of another tab, change nothing", async (t) => {
  const env = await bootSafety(t);
  await fillTab(env, TAB);
  const before = structuredClone(stored(env));
  const count = writes(env);

  env.chrome.fireCommitted(TAB, { frameId: 4 });
  env.chrome.fireCommitted(THIRD_TAB);
  await flush();

  assert.equal(writes(env), count);
  assert.deepEqual(stored(env), before);

  // A commit of a tab with an entry ends only that entry's document state.
  await fillTab(env, OTHER_TAB);
  env.chrome.fireCommitted(OTHER_TAB);
  await flush();
  assert.deepEqual(stored(env)[TAB], before[TAB]);
  assert.deepEqual(stored(env)[OTHER_TAB].sticky, []);
});

test("a tab close removes the entry, with its secret_typed", async (t) => {
  const env = await bootSafety(t);
  await safety(env).markSecretTyped(TAB);
  await safety(env).maskNode(TAB, FIELD);
  await safety(env).setMode(OTHER_TAB, MODE);

  env.chrome.closeTab(TAB);
  await flush();

  assert.deepEqual(stored(env), { [OTHER_TAB]: { ...DEFAULT, mode: MODE } });
  assert.deepEqual(await safety(env).safetyOf(TAB), DEFAULT);
  env.chrome.closeTab(OTHER_TAB);
  await flush();
  assert.equal("tab_safety" in session(env), false);
});

// --- The two fields of R7 (4): a type_secret, then a history move

test("R7 (4) after a type_secret, a history move masks all text until the next top-frame commit that is no history move, and secret_typed stays", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await s.markSecretTyped(TAB);
  assert.equal(await s.masksAllText(TAB), false);

  env.chrome.fireCommitted(TAB, { qualifiers: ["forward_back"] });
  await flush();
  assert.equal(await s.masksAllText(TAB), true);
  assert.deepEqual(stored(env)[TAB], { ...DEFAULT, secret_typed: true, history_move: true });

  const count = writes(env);
  env.chrome.fireCommitted(TAB, { frameId: 4 });
  await flush();
  assert.equal(writes(env), count, "a frame commit changes nothing");
  assert.equal(await s.masksAllText(TAB), true);

  env.chrome.fireCommitted(TAB, { qualifiers: ["client_redirect"] });
  await flush();
  assert.equal(await s.masksAllText(TAB), false);
  const entry = stored(env)[TAB];
  assert.equal(entry.secret_typed, true);
  assert.equal("history_move" in entry, false);
});

test("R7 (4) a history move on a tab with no secret_typed writes nothing", async (t) => {
  const env = await bootSafety(t);
  const count = writes(env);
  env.chrome.fireCommitted(OTHER_TAB, { qualifiers: ["forward_back"] });
  await flush();
  assert.equal(writes(env), count);
  assert.equal("tab_safety" in session(env), false);
  assert.equal(await safety(env).masksAllText(OTHER_TAB), false);

  // An entry with no secret_typed gets no history_move either.
  await safety(env).setMode(OTHER_TAB, MODE);
  const after = writes(env);
  env.chrome.fireCommitted(OTHER_TAB, { qualifiers: ["forward_back"] });
  await flush();
  assert.equal(writes(env), after);
  assert.deepEqual(stored(env), { [OTHER_TAB]: { ...DEFAULT, mode: MODE } });
});

for (const [name, teardown] of TEARDOWNS) {
  test(`R7 (4) ${name} keeps secret_typed, history_move, and secret_in_page with the masked nodes`, async (t) => {
    const env = await bootSafety(t);
    await safety(env).markSecretTyped(TAB);
    env.chrome.fireCommitted(TAB, { qualifiers: ["forward_back"] });
    await flush();
    await safety(env).maskNode(TAB, FIELD);
    await safety(env).addSticky(TAB, TOP);
    await safety(env).setMode(TAB, MODE);
    await safety(env).markSecretTyped(OTHER_TAB);
    await safety(env).setState(OTHER_TAB, "user");

    await teardown(env);

    assert.deepEqual(stored(env), {
      [TAB]: { ...DEFAULT, masked: [FIELD], secret_typed: true, history_move: true },
      [OTHER_TAB]: { ...DEFAULT, secret_typed: true, secret_in_page: true },
    });
    assert.equal(await safety(env).masksAllText(TAB), true);
  });
}

// --- The rules of an entry

test("a node key of the top document is stored with no frame property, and a frame key keeps its frame", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await s.addSticky(TAB, { node: 5 }, { frame: undefined, node: 6 });
  await s.maskNode(TAB, { node: 8, extra: 1 });
  await s.maskNode(TAB, IN_FRAME);

  const { sticky, masked } = stored(env)[TAB];
  assert.equal(Object.hasOwn(sticky[0], "frame"), false);
  assert.equal(Object.hasOwn(sticky[1], "frame"), false);
  assert.deepEqual(sticky, [{ node: 5 }, { node: 6 }]);
  assert.deepEqual(masked, [{ node: 8 }, IN_FRAME]);
  assert.equal(await s.isSticky(TAB, { node: 6 }), true);
});

// #309: the mark `password` of a masked node says that it was a password field at a type_secret.
test("maskNode of a password field stores the mark password, a record keeps it at a later mask of a text field with no write, and a record with none gets it in one write with its other properties", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await s.maskNode(TAB, { node: 8, extra: 1 }, true);
  await s.maskNode(TAB, IN_FRAME, true);
  assert.deepEqual(stored(env)[TAB].masked, [{ node: 8, password: true }, { ...IN_FRAME, password: true }]);

  const count = writes(env);
  await s.maskNode(TAB, { node: 8 });
  await s.maskNode(TAB, IN_FRAME, true);
  assert.equal(writes(env), count, "a mask of a text field keeps the mark, and a second mark writes nothing");
  assert.deepEqual(stored(env)[TAB].masked, [{ node: 8, password: true }, { ...IN_FRAME, password: true }]);

  // A record with no mark, and a property of a later issue.
  await env.mods.store.changeSession("tab_safety", () => ({ [OTHER_TAB]: { ...DEFAULT, masked: [{ node: 3, later: 1 }, FIELD] } }));
  const before = writes(env);
  await s.maskNode(OTHER_TAB, FIELD, true);
  assert.equal(writes(env), before + 1);
  assert.deepEqual(stored(env)[OTHER_TAB].masked, [{ node: 3, later: 1 }, { ...FIELD, password: true }], "only that record changes, in its place");
  await s.maskNode(OTHER_TAB, { node: 3 }, true);
  assert.deepEqual(stored(env)[OTHER_TAB].masked[0], { node: 3, later: 1, password: true }, "the other property stays");
});

// #419 (AM45): the kind `field` of a masked node, which the copy check of a chord reads.
test("#419 maskNode stores the kind field, a stored record with none or another kind gets it in one write with its mark and its other properties, and a mask of the same kind or with no kind writes nothing", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await s.maskNode(TAB, { node: 8, extra: 1 }, false, "other");
  await s.maskNode(TAB, IN_FRAME, true, "input");
  assert.deepEqual(stored(env)[TAB].masked, [{ node: 8, field: "other" }, { ...IN_FRAME, password: true, field: "input" }]);

  const count = writes(env);
  await s.maskNode(TAB, { node: 8 }, false, "other");
  await s.maskNode(TAB, IN_FRAME);
  await s.maskNode(TAB, IN_FRAME, true, "input");
  assert.equal(writes(env), count, "a mask of the same kind, or with no kind, writes nothing");

  // A record of a worker before #419 (no field), with a property of a later issue.
  await env.mods.store.changeSession("tab_safety", () => ({ [OTHER_TAB]: { ...DEFAULT, masked: [{ node: 3, later: 1 }, FIELD] } }));
  const before = writes(env);
  await s.maskNode(OTHER_TAB, { node: 3 }, true, "textarea");
  assert.equal(writes(env), before + 1, "the mark and the kind in one write");
  assert.deepEqual(stored(env)[OTHER_TAB].masked, [{ node: 3, later: 1, password: true, field: "textarea" }, FIELD], "only that record changes, in its place");
  await s.maskNode(OTHER_TAB, { node: 3 }, false, "other");
  assert.equal(writes(env), before + 2, "another kind in one write");
  assert.deepEqual(stored(env)[OTHER_TAB].masked[0], { node: 3, later: 1, password: true, field: "other" }, "the mark and the other property stay");
});

test("an entry that returns to the default leaves the key, and the key goes with its last entry", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  const pairs: [string, () => Promise<void>, () => Promise<void>][] = [
    ["setState", () => s.setState(TAB, "user"), () => s.setState(TAB, "agent")],
    ["setMode", () => s.setMode(TAB, MODE), () => s.setMode(TAB, null)],
    ["setHandover", () => s.setHandover(TAB, HANDOVER), () => s.setHandover(TAB, null)],
    ["setCleared", () => s.setCleared(TAB, true), () => s.setCleared(TAB, false)],
    ["addSticky and clearDocument", () => s.addSticky(TAB, TOP), () => s.clearDocument(TAB)],
    ["maskNode and unmaskNode", () => s.maskNode(TAB, FIELD), () => s.unmaskNode(TAB, FIELD)],
  ];
  for (const [name, set, unset] of pairs) {
    await set();
    assert.equal(TAB in stored(env), true, name);
    await unset();
    assert.equal("tab_safety" in session(env), false, name);
  }

  await s.setMode(OTHER_TAB, MODE);
  for (const [name, set, unset] of pairs) {
    await set();
    await unset();
    assert.deepEqual(stored(env), { [OTHER_TAB]: { ...DEFAULT, mode: MODE } }, name);
  }
});

test("a second addSticky of the same key, a second maskNode, an unmask of an absent node, a set of the same value, a dropSafety, a clearDocument, and a commit of a tab with no entry write nothing", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await fillTab(env, TAB);
  await s.markSecretTyped(TAB);
  const before = structuredClone(stored(env));
  const remove = t.mock.method(env.chrome.storage.session, "remove");
  const count = writes(env);
  const calls: [string, () => Promise<unknown>][] = [
    ["addSticky of stored keys", () => s.addSticky(TAB, { node: 5 }, { frame: "F1", node: 9 })],
    ["addSticky of no key", () => s.addSticky(TAB)],
    ["maskNode of a stored key", () => s.maskNode(TAB, { node: 7 })],
    ["unmaskNode of an absent key", () => s.unmaskNode(TAB, { frame: "F1", node: 7 })],
    ["setState of the same state", () => s.setState(TAB, "user")],
    ["setMode of an equal mode", () => s.setMode(TAB, { ...MODE })],
    ["setHandover of an equal record", () => s.setHandover(TAB, { ...HANDOVER })],
    ["setCleared of the same flag", () => s.setCleared(TAB, true)],
    ["markSecretTyped of a marked tab", () => s.markSecretTyped(TAB)],
    ["dropSafety of a tab with no entry", () => s.dropSafety(THIRD_TAB)],
    ["clearDocument of a tab with no entry", () => s.clearDocument(THIRD_TAB)],
    ["setState agent of a tab with no entry", () => s.setState(THIRD_TAB, "agent")],
    ["setMode null of a tab with no entry", () => s.setMode(THIRD_TAB, null)],
    ["setHandover null of a tab with no entry", () => s.setHandover(THIRD_TAB, null)],
    ["setCleared false of a tab with no entry", () => s.setCleared(THIRD_TAB, false)],
    ["unmaskNode of a tab with no entry", () => s.unmaskNode(THIRD_TAB, FIELD)],
    ["unmaskWhere that takes no key", () => s.unmaskWhere(TAB, () => false)],
    ["unmaskWhere of a tab with no entry", () => s.unmaskWhere(THIRD_TAB, () => true)],
    [
      "a history-move commit of a tab with no entry",
      async () => {
        env.chrome.fireCommitted(THIRD_TAB, { qualifiers: ["forward_back"] });
        await flush();
      },
    ],
    ["moveSafety of a tab with no entry", () => s.moveSafety(THIRD_TAB, 31)],
    ["moveSafety of a tab to itself", () => s.moveSafety(TAB, TAB)],
  ];
  for (const [name, call] of calls) {
    await call();
    assert.equal(writes(env), count, name);
  }
  assert.equal(remove.mock.callCount(), 0);
  assert.deepEqual(stored(env), before);
});

// #259 ends a masked node that a stored tree finds empty or gone with one step that tests each
// stored key, so a mask written between a read and a write cannot be lost.
test("unmaskWhere removes the masked nodes that its test takes, in one write, and keeps the others and each other field", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await s.maskNode(TAB, FIELD);
  await s.maskNode(TAB, IN_FRAME);
  await s.markSecretTyped(TAB);
  const seen: unknown[] = [];
  const count = writes(env);
  await s.unmaskWhere(TAB, (key: any) => (seen.push(key), key.frame === "F1"));
  assert.equal(writes(env), count + 1);
  assert.deepEqual(seen, [FIELD, IN_FRAME], "the test reads each stored key");
  assert.deepEqual(stored(env)[TAB], { ...DEFAULT, masked: [FIELD], secret_typed: true, secret_in_page: true });

  await s.unmaskWhere(TAB, () => true);
  assert.deepEqual(stored(env)[TAB], { ...DEFAULT, secret_typed: true, secret_in_page: true }, "secret_typed and secret_in_page stay");
});

test("isSticky matches the frame and the node", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await s.addSticky(TAB, IN_FRAME, TOP);
  assert.equal(await s.isSticky(TAB, IN_FRAME), true);
  assert.equal(await s.isSticky(TAB, { node: 9 }), false);
  assert.equal(await s.isSticky(TAB, { frame: "F2", node: 9 }), false);
  assert.equal(await s.isSticky(TAB, { node: 5 }), true);
  assert.equal(await s.isSticky(TAB, { frame: "F1", node: 5 }), false);
  assert.equal(await s.isSticky(OTHER_TAB, IN_FRAME), false);
});

test("moveSafety moves the whole entry, and from a tab with no entry it writes nothing", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  const entry = { ...DEFAULT, state: "user", masked: [FIELD], secret_typed: true, future: 1 };
  await env.mods.store.changeSession("tab_safety", () => ({ [TAB]: entry }));
  await s.setMode(30, MODE); // The entry of the new id is replaced.

  await s.moveSafety(TAB, 30);

  assert.deepEqual(stored(env), { 30: entry });
  assert.deepEqual(await s.safetyOf(TAB), DEFAULT);
  const count = writes(env);
  await s.moveSafety(99, 31);
  assert.equal(writes(env), count);
  assert.deepEqual(stored(env), { 30: entry });
});

test("a field that this module does not know stays through each change and clearDocument, and goes at a teardown", async (t) => {
  const env = await bootSafety(t);
  const s = safety(env);
  await env.mods.store.changeSession("tab_safety", () => ({
    [TAB]: { ...DEFAULT, state: "user", future: 1 },
  }));

  await s.setMode(TAB, MODE);
  assert.equal(stored(env)[TAB].future, 1);
  await s.addSticky(TAB, TOP);
  await s.setState(TAB, "agent");
  await s.setMode(TAB, null);
  await s.clearDocument(TAB);
  assert.deepEqual(stored(env)[TAB], { ...DEFAULT, future: 1 }, "an unknown field keeps the entry");
  assert.equal((await s.safetyOf(TAB)).future, 1);

  await s.dropAllSafety();
  assert.equal("tab_safety" in session(env), false);
});

// --- captcha_done (#257): Done on a CAPTCHA handover marks the document

test("takeHandover with done on a CAPTCHA record sets captcha_done in the same step, and a top-frame commit clears it", async (t) => {
  const env = await bootSafety(t);
  await safety(env).beginHandover(TAB, HANDOVER);
  const count = writes(env);

  assert.deepEqual(await safety(env).takeHandover(TAB, true), HANDOVER);
  assert.equal(writes(env), count + 1, "one write");
  assert.deepEqual(stored(env)[TAB], { ...DEFAULT, captcha_done: true });

  env.chrome.fireCommitted(TAB);
  await flush();
  assert.equal("tab_safety" in session(env), false, "the default entry goes");
});

test("takeHandover with done and a sign on a request record sets captcha_done in the same step, and a sign with no done sets none (#468)", async (t) => {
  const env = await bootSafety(t);
  const request = { ...HANDOVER, kind: "request", reason: "Pick a seat" };
  await safety(env).beginHandover(TAB, request);
  const count = writes(env);

  assert.deepEqual(await safety(env).takeHandover(TAB, true, true), request);
  assert.equal(writes(env), count + 1, "one write");
  assert.deepEqual(stored(env)[TAB], { ...DEFAULT, captcha_done: true });

  await safety(env).beginHandover(OTHER_TAB, request);
  await safety(env).takeHandover(OTHER_TAB, false, true);
  assert.equal(OTHER_TAB in stored(env), false, "the default entry goes");
});

test("takeHandover sets no captcha_done for a request record with done and no sign, or for a CAPTCHA record with no done", async (t) => {
  const env = await bootSafety(t);
  await safety(env).beginHandover(TAB, { ...HANDOVER, kind: "request", reason: "Pick a seat" });
  await safety(env).takeHandover(TAB, true);
  await safety(env).beginHandover(OTHER_TAB, HANDOVER);
  await safety(env).takeHandover(OTHER_TAB);
  assert.equal("tab_safety" in session(env), false);
});
