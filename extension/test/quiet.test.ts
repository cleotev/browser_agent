// The quiet wait of quiet.ts (spec 17.3, Quiet wait, D17, and Refs, record item 9),
// run in a withCall as act runs it (#131). bootWorker mocks setTimeout, so `tick` moves
// the 300 ms pauses and the limit, and each fake command takes one real turn, so a
// flush ends a read.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { detachedError } from "../dist/cdp_errors.js";
import { buttons, node, PAGE_URL, prop, root, rootAt, type SessionTree, type Shape, setTrees, TREE } from "./ax_trees.ts";
import {
  bootWorker,
  CLIENT,
  type Env,
  FIRST_WINDOW,
  flush,
  NO_GROUP,
  request,
  responseTo,
  tick,
} from "./fake_chrome.ts";

const TAB = 12;
const LIMIT = 1_500;
const PAUSE = 300;
const DIALOG = { type: "alert", message: "Hi" };

// bootQuiet starts a worker that owns TAB on a loopback page, attached, with the trees
// of each session by session id and "top". A test changes an entry between reads.
async function bootQuiet(t: TestContext, trees: Record<string, SessionTree>) {
  const env = await bootWorker(t);
  await env.mods.store.addTab(CLIENT, TAB);
  env.chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE_URL, title: "LBA click" });
  setTrees(env.chrome, trees);
  await env.mods.cdp.attach(CLIENT, TAB);
  return env;
}

// One wait in a call of its own. `done` turns true when the wait settles.
function startWait(env: Env, limit = LIMIT, mark?: unknown) {
  const call = { id: "act", client: CLIENT, tool: "act", args: { tab_id: TAB }, inner: false, cdp: [] as string[] };
  const run = env.mods.cdp.withCall(call, (session: unknown) => env.mods.quiet.quietWait(session, TAB, limit, mark));
  const wait = { run, done: false };
  run.then(
    () => (wait.done = true),
    () => (wait.done = true),
  );
  return wait;
}

// A wait on a page that stays the same ends after two reads.
async function quietWait(env: Env, limit = LIMIT, mark?: unknown) {
  const wait = startWait(env, limit, mark);
  await flush();
  await tick(env, PAUSE);
  assert.equal(wait.done, true, "the wait ended after two reads");
  return (await wait.run).result;
}

function reads(env: Env) {
  return env.chrome.debugger.logged("sendCommand").filter((entry) => entry.method === TREE).length;
}

function openDialog(env: Env) {
  const params = { url: PAGE_URL, message: DIALOG.message, type: DIALOG.type, hasBrowserHandler: false };
  env.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", params);
}

function frameEvent(env: Env) {
  env.chrome.debugger.emit(TAB, "Page.frameStartedLoading", { frameId: "TOP" });
}

function table(env: Env) {
  return env.mods.tree.tableOf(TAB);
}

// --- The quiet rule and the limit

test("quietWait returns after two reads with the same node count", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("A")) });

  const wait = startWait(env);
  await flush();
  assert.equal(reads(env), 1);
  assert.equal(wait.done, false, "one read is not quiet");
  await tick(env, PAUSE);

  assert.equal(wait.done, true);
  assert.equal(reads(env), 2);
  assert.deepEqual((await wait.run).result, { pageChanged: true, generation: 1 });
});

test("quietWait returns at the limit when the count changes on each read", async (t) => {
  let count = 0;
  const env = await bootQuiet(t, {
    top: () => root(...buttons(...Array.from({ length: ++count }, (_, index) => `B${index}`))),
  });

  const wait = startWait(env, LIMIT);
  await flush();
  for (const at of [300, 600, 900, 1_200]) {
    await tick(env, PAUSE);
    assert.equal(wait.done, false, `no answer at ${at} ms`);
  }
  assert.equal(reads(env), 5, "reads at 0, 300, 600, 900, and 1200 ms");
  await tick(env, PAUSE);

  assert.equal(wait.done, true, "an answer at 1500 ms");
  assert.equal(reads(env), 5, "no read starts at the limit");
  assert.deepEqual((await wait.run).result, { pageChanged: true, generation: 1 });
  assert.equal(table(env).rows.length, 5, "the last read is the stored tree");
});

test("quietWait returns at the limit when a name changes on each read with the same count", async (t) => {
  let count = 0;
  const env = await bootQuiet(t, { top: () => root(node("button", { name: `B${++count}`, backend: 11 })) });

  const wait = startWait(env, LIMIT);
  await flush();
  for (const at of [300, 600, 900, 1_200]) {
    await tick(env, PAUSE);
    assert.equal(wait.done, false, `no answer at ${at} ms`);
  }
  assert.equal(reads(env), 5, "reads at 0, 300, 600, 900, and 1200 ms");
  await tick(env, PAUSE);

  assert.equal(wait.done, true, "an answer at 1500 ms");
  assert.equal(reads(env), 5, "no read starts at the limit");
  assert.deepEqual((await wait.run).result, { pageChanged: true, generation: 1 });
  assert.equal(env.mods.tree.resolveRef(TAB, "e1").name, "B5", "the last read is the stored tree");
});

test("quiet_ms 0 gives one read", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("A")) });

  const wait = startWait(env, 0);
  await flush();
  await tick(env, 0);

  assert.equal(wait.done, true);
  assert.equal(reads(env), 1);
  assert.deepEqual((await wait.run).result, { pageChanged: true, generation: 1 });
});

test("a frame event between two equal reads is not quiet", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("A")) });

  const wait = startWait(env);
  await flush();
  frameEvent(env);
  await tick(env, PAUSE);
  assert.equal(wait.done, false, "the same count with an event between the reads");
  await tick(env, PAUSE);

  assert.equal(wait.done, true);
  assert.equal(reads(env), 3);
});

test("the first read completes past the limit, and a later read in flight at the limit is not waited for", async (t) => {
  const trees: Record<string, SessionTree> = {};
  const env = await bootQuiet(t, trees);
  const slow = Promise.withResolvers<void>();
  trees.top = async () => {
    await slow.promise;
    return root(...buttons("A"));
  };

  const first = startWait(env, 500);
  await flush();
  await tick(env, 500);
  assert.equal(first.done, false, "the first read is the page after the action");
  slow.resolve();
  await flush();
  assert.equal(first.done, true);
  assert.equal(reads(env), 1);
  assert.equal((await first.run).result.generation, 1);

  const held = Promise.withResolvers<void>();
  let calls = 0;
  trees.top = async () => {
    if (++calls === 1) return root(...buttons("A", "B"));
    await held.promise;
    return root(...buttons("A", "B", "C"));
  };
  const second = startWait(env, 500);
  await flush();
  await tick(env, PAUSE);
  assert.equal(reads(env), 3, "the second read of the wait is out");
  await tick(env, 200);

  assert.equal(second.done, true, "the limit ends the wait while the read is out");
  assert.deepEqual((await second.run).result, { pageChanged: true, generation: 2 });
  const stored = table(env);
  assert.deepEqual(
    stored.rows.map((row: any) => row.name),
    ["A", "B"],
    "the last completed read is stored",
  );
  held.resolve();
  await flush();
  assert.equal(table(env), stored, "the late read stores nothing");
});

// --- Dialogs (spec 17.3, Dialogs, item 8, and Refs, record item 9)

test("a dialog open at the start returns at once with the dialog and sends nothing", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("A")) });
  await quietWait(env);
  const stored = table(env);
  openDialog(env);
  const before = env.chrome.debugger.log.length;

  const wait = startWait(env);
  await flush();

  assert.equal(wait.done, true);
  assert.deepEqual(await wait.run, { result: { pageChanged: false, generation: 1, dialog: DIALOG }, cdp: [] });
  assert.equal(env.chrome.debugger.log.length, before);
  assert.equal(table(env), stored);
});

test("a dialog that opens during a read returns at once and stores nothing", async (t) => {
  const trees: Record<string, SessionTree> = { top: root(...buttons("A")) };
  const env = await bootQuiet(t, trees);
  await quietWait(env);
  const stored = table(env);
  const gate = Promise.withResolvers<void>();
  trees.top = async () => {
    await gate.promise;
    return root(...buttons("A", "B"));
  };

  const wait = startWait(env);
  await flush();
  assert.equal(wait.done, false);
  openDialog(env);
  await flush();

  assert.equal(wait.done, true);
  assert.deepEqual((await wait.run).result, { pageChanged: false, generation: 1, dialog: DIALOG });
  assert.equal(table(env), stored);
  gate.resolve();
  await flush();
  assert.equal(table(env), stored, "the read that the dialog left stores nothing");
  assert.equal(env.mods.tree.generationOf(TAB), 1);
});

test("a dialog that opens during a pause returns at once and stores nothing", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("A")) });

  const wait = startWait(env);
  await flush();
  openDialog(env);
  await flush();

  assert.equal(wait.done, true);
  assert.deepEqual((await wait.run).result, { pageChanged: false, generation: 0, dialog: DIALOG });
  assert.equal(reads(env), 1);
  assert.equal(table(env), undefined);
});

// --- page_changed and the generation (spec 17.3, Quiet wait, and Refs, record item 9)

test("nothing changed since the mark gives page_changed false and the same generation", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("A", "B")) });
  await quietWait(env);
  const mark = env.mods.quiet.quietMark(TAB);

  const result = await quietWait(env, LIMIT, mark);

  assert.deepEqual(result, { pageChanged: false, generation: 1 });
  assert.equal(env.mods.tree.resolveRef(TAB, "e2").name, "B", "the refs stay valid");
});

const CHANGES: [string, (env: Env, trees: Record<string, SessionTree>) => void, number][] = [
  ["a new node count since the mark", (_env, trees) => void (trees.top = root(...buttons("A", "B", "C"))), 2],
  ["a new url since the mark", (_env, trees) => void (trees.top = rootAt(`${PAGE_URL}#next`, ...buttons("A", "B"))), 2],
  ["a frame event since the mark", (env) => frameEvent(env), 2],
  ["a mark with no stored tree", () => {}, 1],
];

for (const [name, change, generation] of CHANGES) {
  test(`${name} gives page_changed true and generation + 1`, async (t) => {
    const trees: Record<string, SessionTree> = { top: root(...buttons("A", "B")) };
    const env = await bootQuiet(t, trees);
    if (generation === 2) await quietWait(env);
    const mark = env.mods.quiet.quietMark(TAB);
    change(env, trees);

    const result = await quietWait(env, LIMIT, mark);

    assert.deepEqual(result, { pageChanged: true, generation });
    if (generation === 2) assert.equal(env.mods.tree.resolveRef(TAB, "e3").name, "A");
  });
}

// The same nodes in each read (spec 17.3, Quiet wait, decision of 2026-12-04): a button, a text
// field, and an ignored node, by fixed backend ids. The focus is on the button unless `focus`
// moves it to the field.
type Same = { name: string; value: string; disabled: boolean; focus: "button" | "field"; hidden: string };
const SAME: Same = { name: "A", value: "x", disabled: false, focus: "button", hidden: "H" };

function sameNodes({ name, value, disabled, focus, hidden }: Same): Shape {
  return root(
    node("button", { name, backend: 11, props: [prop("focused", focus === "button"), prop("disabled", disabled)] }),
    node("textbox", { name: "Name", value, backend: 12, props: [prop("focused", focus === "field")] }),
    node("generic", { name: hidden, backend: 13, ignored: true }),
  );
}

const SAME_NODES: [string, Partial<Same>, boolean][] = [
  ["a new name", { name: "B" }, true],
  ["a new value", { value: "y" }, true],
  ["a new state disabled", { disabled: true }, true],
  ["only the focus moved", { focus: "field" }, false],
  ["a new name of an ignored node", { hidden: "I" }, false],
];

for (const [name, after, changed] of SAME_NODES) {
  test(`the same nodes with ${name} give page_changed ${changed} and the same generation`, async (t) => {
    const want = { ...SAME, ...after };
    const trees: Record<string, SessionTree> = { top: sameNodes(SAME) };
    const env = await bootQuiet(t, trees);
    await quietWait(env);
    const mark = env.mods.quiet.quietMark(TAB);
    trees.top = sameNodes(want);

    const result = await quietWait(env, LIMIT, mark);

    assert.deepEqual(result, { pageChanged: changed, generation: 1 });
    const button = env.mods.tree.resolveRef(TAB, "e1");
    assert.equal(button.name, want.name, "the old ref gives the name of the last read");
    assert.equal(button.state.includes("disabled"), want.disabled);
    assert.equal(table(env).byRef.get("e2").value, want.value);
  });
}

test("the same count with other nodes gives page_changed true and generation + 1", async (t) => {
  const trees: Record<string, SessionTree> = {
    top: root(node("button", { name: "A", backend: 11 }), node("button", { name: "B", backend: 12 })),
  };
  const env = await bootQuiet(t, trees);
  await quietWait(env);
  const mark = env.mods.quiet.quietMark(TAB);
  trees.top = root(node("button", { name: "A", backend: 11 }), node("button", { name: "C", backend: 13 }));

  const result = await quietWait(env, LIMIT, mark);

  assert.deepEqual(result, { pageChanged: true, generation: 2 });
  assert.equal(env.mods.tree.resolveRef(TAB, "e4").name, "C");
});

test("the mark taken before the action is compared, not the first read of the wait", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("A")) });
  await quietWait(env);

  const mark = env.mods.quiet.quietMark(TAB);
  frameEvent(env); // The action, with the same tree after it.
  const marked = await quietWait(env, LIMIT, mark);

  frameEvent(env);
  const unmarked = await quietWait(env); // The mark is taken at the start of the wait.

  assert.deepEqual(marked, { pageChanged: true, generation: 2 });
  assert.deepEqual(unmarked, { pageChanged: false, generation: 2 });
});

// --- The stored tree

test("the last tree is stored, so find after it sends no command", async (t) => {
  const env = await bootQuiet(t, { top: root(...buttons("Pay", "Cancel")) });
  await quietWait(env);
  const before = env.chrome.debugger.log.length;

  env.port.deliver(request("find", "find", { tab_id: TAB, query: "pay" }));
  await flush();
  const response = responseTo(env.port, "find");

  assert.deepEqual(response.cdp, []);
  assert.equal(env.chrome.debugger.log.length, before);
  assert.deepEqual(response.result.page.matches, [{ ref: "e1", role: "button", name: "Pay" }]);
  assert.equal(response.result.result.generation, 1);
});

test("a quietWait that outlives a reset fails and stores nothing in the new link", async (t) => {
  const trees: Record<string, SessionTree> = {};
  const env = await bootQuiet(t, trees);
  const gate = Promise.withResolvers<void>();
  trees.top = async () => {
    await gate.promise;
    return root(...buttons("A"));
  };

  const wait = startWait(env, 0);
  await flush();
  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await env.mods.cdp.attach(CLIENT, TAB);
  await tick(env, 0);
  gate.resolve();
  await flush();

  assert.equal(wait.done, true);
  await assert.rejects(wait.run, (thrown: any) => {
    assert.deepEqual(thrown.error, detachedError(TAB));
    return true;
  });
  assert.notEqual(env.mods.tabState.stateOf(TAB), undefined, "the new link");
  assert.equal(table(env), undefined);
  assert.equal(env.mods.tree.generationOf(TAB), 0);
});
