// The real wait_for, driven by the frames that reach the worker (spec 17.3, Results,
// item 5, and section 16). bootWait mocks setTimeout and Date, so `tick` moves the
// 300 ms pauses, the limit, and `waited_ms`, and each fake command takes one real
// turn, so a flush ends a read.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { detachedError } from "../dist/cdp_errors.js";
import { unknownTabError } from "../dist/dispatch.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { buttons, byFrame, FRAME_URL, NO_FRAME_TEXT, node, PAGE_URL, prop, root, rootAt, type SessionTree, setTrees, TREE } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  type Env,
  eventsNamed,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  holdFirst,
  listenerCounts,
  NO_GROUP,
  request,
  responseTo,
  sayHello,
  tick,
  validateResult,
} from "./fake_chrome.ts";

const NAME = "hermes";
const OTHER = "5151";
const TAB = 12;
const TITLE = "LBA delayed";
const PAUSE = 300;
const FOCUS = "Emulation.setFocusEmulationEnabled";
const BOX = "DOM.getBoxModel";
const NO_BOX_TEXT = "Could not compute box model.";
const DIALOG = { type: "alert", message: "Hi" };
const NO_NODE_TEXT = "No node found for given backend id";

// A DOM.getBoxModel reply whose border box is `width` by `height` at (10, 10).
function boxModel(width: number, height: number) {
  const quad = [10, 10, 10 + width, 10, 10 + width, 10 + height, 10, 10 + height];
  return { model: { content: quad, padding: quad, border: quad, margin: quad, width, height } };
}

const SHOWN = boxModel(80, 20);
const EMPTY = boxModel(0, 20);
const STALE_REF = {
  code: "stale_ref",
  message: "The page changed since this ref was read.",
  fix: "Call read_page again.",
  source: "builtin",
};

// bootWait starts a worker on the fake clock that owns TAB on a loopback page, with
// the trees of each session by session id and "top". A test changes an entry between
// reads.
async function bootWait(t: TestContext, trees: Record<string, SessionTree>) {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, NAME);
  await env.mods.store.addTab(CLIENT, TAB);
  env.chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE_URL, title: TITLE });
  setTrees(env.chrome, trees);
  return env;
}

// One wait_for in flight. The daemon always forwards quiet_ms (D18), and wait_for does
// not use it.
async function startWait(env: Env, id: string, args: object, extra: object = {}) {
  env.port.deliver(request(id, "wait_for", { tab_id: TAB, quiet_ms: 1_500, ...args }, extra));
  await flush();
}

async function readPage(env: Env, id: string) {
  env.port.deliver(request(id, "read_page", { tab_id: TAB, filter: "all" }));
  await flush();
  const response = responseTo(env.port, id);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  return response.result;
}

// Ticks of 300 ms until `id` has its answer, and the answer.
async function untilAnswered(env: Env, id: string, maxTicks = 70) {
  for (let ticks = 0; !answered(env, id); ticks++) {
    assert.ok(ticks < maxTicks, `no answer to ${id}`);
    await tick(env, PAUSE);
  }
  return responseTo(env.port, id);
}

function sent(env: Env, method: string) {
  return env.chrome.debugger.logged("sendCommand").filter((entry) => entry.method === method);
}

function reads(env: Env) {
  return sent(env, TREE).length;
}

function focusValues(env: Env) {
  return sent(env, FOCUS).map((entry) => entry.params.enabled);
}

function openDialog(env: Env) {
  const params = { url: PAGE_URL, message: DIALOG.message, type: DIALOG.type, hasBrowserHandler: false };
  env.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", params);
}

function navigated(env: Env, frame: object, sessionId?: string) {
  const url = sessionId === undefined ? PAGE_URL : FRAME_URL;
  env.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { url, ...frame }, type: "Navigation" }, sessionId);
}

// A tree that is new at each read, so no two reads have the same node count.
function growing() {
  let count = 0;
  return () => root(...buttons(...Array.from({ length: ++count }, (_, index) => `B${index}`)));
}

// The disabled button of delayed.html, and the text that comes with its enable.
function later(disabled: boolean, text = false) {
  const kids = [node("button", { name: "Later", backend: 31, props: disabled ? [prop("disabled", true)] : [] })];
  return root(...(text ? [node("StaticText", { name: "LBA-LATER", backend: 30 })] : []), ...kids);
}

// The replies of DOM.getBoxModel, in order. The last one stays.
function boxes(env: Env, ...replies: object[]) {
  env.chrome.debugger.results.set(BOX, () => (replies.length > 1 ? replies.shift() : replies[0]));
}

// --- Chain

test("HOP a wait_for request is an open request that Stop ends, and it hands on the met result", async (t) => {
  let count = 0;
  const env = await bootWait(t, { top: () => (++count >= 2 ? later(false, true) : later(true)) });

  await startWait(env, "stop", { until: "text", value: "LBA-NEVER" });
  assert.deepEqual(
    env.mods.dispatch.openCalls(TAB).map((call: any) => call.id),
    ["stop"],
    "the wait is an open request of the flight registry",
  );
  env.mods.dispatch.abort("stopped");
  await flush();
  assert.equal(responseTo(env.port, "stop").error.code, "stopped");

  await startWait(env, "met", { until: "text", value: "LBA-LATER" });
  const response = await untilAnswered(env, "met");

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.met, true);
  validateResult("wait_for", response.result);
});

// --- text

test("until text with the text in the third read returns met true with waited_ms 600", async (t) => {
  let count = 0;
  const env = await bootWait(t, { top: () => (++count >= 3 ? later(false, true) : later(true)) });

  await startWait(env, "wait", { until: "text", value: "LBA-LATER" });
  assert.equal(reads(env), 1);
  await tick(env, PAUSE);
  assert.equal(reads(env), 2);
  assert.equal(answered(env, "wait"), false, "no answer before the text is in the tree");
  await tick(env, PAUSE);

  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PAGE_URL, title: TITLE },
    result: { met: true, waited_ms: 600, generation: 1 },
  });
  validateResult("wait_for", response.result);
  assert.equal(reads(env), 3);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, FOCUS, TREE, TREE, TREE, FOCUS]);
  assert.deepEqual(focusValues(env), [true, false], "focus emulation is on around the wait");
  await tick(env, PAUSE);
  assert.equal(reads(env), 3, "no read after the answer");
});

test("until text is met at once by a text that is already there, also in a name, and only with case", async (t) => {
  const env = await bootWait(t, { top: root(...buttons("Pay now")) });

  await startWait(env, "name", { until: "text", value: "Pay" });
  const name = responseTo(env.port, "name");
  assert.deepEqual(name.result.result, { met: true, waited_ms: 0, generation: 1 });

  await startWait(env, "case", { until: "text", value: "pay", timeout_ms: 300 });
  const lower = await untilAnswered(env, "case");
  assert.deepEqual(lower.result.result, { met: false, waited_ms: 300, generation: 1 });
});

test("until text does not match an ignored node", async (t) => {
  const env = await bootWait(t, { top: root(node("StaticText", { name: "LBA-HIDDEN", ignored: true })) });

  await startWait(env, "wait", { until: "text", value: "LBA-HIDDEN", timeout_ms: 300 });
  const response = await untilAnswered(env, "wait");

  assert.equal(response.result.result.met, false);
});

test("until text does not match the title, the name of the root", async (t) => {
  const env = await bootWait(t, { top: root(...buttons("A")) }); // The root is named "LBA page".

  await startWait(env, "wait", { until: "text", value: "LBA page", timeout_ms: 300 });
  const response = await untilAnswered(env, "wait");

  assert.equal(response.result.result.met, false);
});

test("until text in a frame session is met", async (t) => {
  const env = await bootWait(t, { top: root(...buttons("A")), s1: rootAt(FRAME_URL, ...buttons("In the frame")) });
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();

  await startWait(env, "wait", { until: "text", value: "the frame" });

  assert.equal(responseTo(env.port, "wait").result.result.met, true);
});

// --- The limit

test("timeout_ms 1000 with no match returns met false at 1000 ms, and no read starts at the limit", async (t) => {
  const env = await bootWait(t, { top: later(true) });

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER", timeout_ms: 1_000 });
  for (const at of [300, 600, 900]) {
    await tick(env, PAUSE);
    assert.equal(answered(env, "wait"), false, `no answer at ${at} ms`);
  }
  assert.equal(reads(env), 4, "reads at 0, 300, 600, and 900 ms");
  await tick(env, 100);

  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.result.result, { met: false, waited_ms: 1_000, generation: 1 });
  assert.equal(reads(env), 4);
  assert.deepEqual(focusValues(env), [true, false]);
  await tick(env, PAUSE);
  assert.equal(reads(env), 4);
});

test("timeout_ms defaults to 20000", async (t) => {
  const env = await bootWait(t, { top: later(true) });

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
  await tick(env, 19_999);
  assert.equal(answered(env, "wait"), false);
  await tick(env, 1);

  assert.deepEqual(responseTo(env.port, "wait").result.result, { met: false, waited_ms: 20_000, generation: 1 });
});

// --- ref

test("until ref returns met true only after the box is not empty and the node is not disabled", async (t) => {
  const trees: Record<string, SessionTree> = { top: later(true) };
  const env = await bootWait(t, trees);
  const before = await readPage(env, "read");
  assert.deepEqual(before.page.items, [{ ref: "e1", role: "button", name: "Later", state: ["disabled"] }]);
  let count = 0;
  // Read 1 is disabled, and reads 2 to 4 have the text and the enable. The box of read
  // 2 is refused, the box of read 3 is empty, and the box of read 4 is shown.
  trees.top = () => (++count === 1 ? later(true) : later(false, true));
  env.chrome.debugger.failMethod(BOX, NO_BOX_TEXT);
  boxes(env, EMPTY, SHOWN);

  await startWait(env, "wait", { until: "ref", value: "e1" });
  for (const at of [300, 600]) {
    await tick(env, PAUSE);
    assert.equal(answered(env, "wait"), false, `no answer at ${at} ms`);
  }
  await tick(env, PAUSE);

  const response = responseTo(env.port, "wait");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, { met: true, waited_ms: 900, generation: 2 }, "the text changed the tree");
  validateResult("wait_for", response.result);
  assert.equal(sent(env, BOX).length, 3, "no box read while the node is disabled");
  assert.deepEqual(
    sent(env, BOX).map((entry) => entry.params),
    [{ backendNodeId: 31 }, { backendNodeId: 31 }, { backendNodeId: 31 }],
  );
  assert.deepEqual(response.cdp, [FOCUS, TREE, TREE, BOX, TREE, BOX, TREE, BOX, FOCUS]);
});

test("until ref counts another refusal of the box read as no box, and a gone node gives stale_ref", async (t) => {
  const env = await bootWait(t, { top: later(false) });
  await readPage(env, "read");
  env.chrome.debugger.failMethod(BOX, "Some other refusal.");
  env.chrome.debugger.failMethod(BOX, NO_NODE_TEXT);

  await startWait(env, "wait", { until: "ref", value: "e1" });
  assert.equal(answered(env, "wait"), false, "the refused box read is no box");
  await tick(env, PAUSE);

  assert.deepEqual(responseTo(env.port, "wait").error, STALE_REF);
  assert.equal(sent(env, BOX).length, 2);
});

test("until ref sends no box read for a read that ends after the limit", async (t) => {
  const trees: Record<string, SessionTree> = { top: later(true) };
  const env = await bootWait(t, trees);
  await readPage(env, "read");
  const held = Promise.withResolvers<void>();
  let count = 0;
  trees.top = async () => {
    if (++count === 1) return later(true);
    await held.promise;
    return later(false);
  };
  boxes(env, SHOWN);

  await startWait(env, "wait", { until: "ref", value: "e1", timeout_ms: 400 });
  await tick(env, PAUSE);
  assert.equal(reads(env), 3, "the second read of the wait is out");
  const tabRead = holdFirst(env.chrome.tabs, "get");
  await tick(env, 100);
  assert.equal(answered(env, "wait"), false, "the answer waits on the tab read");
  held.resolve();
  await flush();
  tabRead.resolve();
  await flush();

  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.result.result, { met: false, waited_ms: 400, generation: 1 });
  assert.deepEqual(sent(env, BOX), [], "the read that ended after the limit checks nothing");
  assert.deepEqual(response.cdp, [FOCUS, TREE, TREE, FOCUS]);
});

test("until ref of a stale ref returns stale_ref before focus emulation, and sends nothing", async (t) => {
  const env = await bootWait(t, { top: later(true) });
  await readPage(env, "read");
  const before = env.chrome.debugger.log.length;

  await startWait(env, "wait", { until: "ref", value: "e9" });

  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.error, STALE_REF);
  assert.equal(env.chrome.debugger.log.length, before);
});

test("until ref returns stale_ref when the document of the ref changes during the wait", async (t) => {
  const env = await bootWait(t, { top: later(true) });
  await env.mods.cdp.attach(CLIENT, TAB);
  navigated(env, { id: "TOP", loaderId: "L1" });
  await readPage(env, "read");

  await startWait(env, "wait", { until: "ref", value: "e1" });
  navigated(env, { id: "TOP", loaderId: "L2" });
  const response = await untilAnswered(env, "wait");

  assert.deepEqual(response.error, STALE_REF);
  assert.deepEqual(focusValues(env), [true, false]);
});

test("until ref returns stale_ref when the frame of the ref goes during the wait", async (t) => {
  const env = await bootWait(t, {
    top: root(...buttons("A")),
    s1: rootAt(FRAME_URL, node("button", { name: "Later", backend: 21, props: [prop("disabled", true)] })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  const read = await readPage(env, "read");
  assert.deepEqual(read.page.items[1], { ref: "e2", role: "button", name: "Later", state: ["disabled"], frame: "f1" });

  await startWait(env, "wait", { until: "ref", value: "e2" });
  env.chrome.debugger.detachFrame(TAB, "s1");
  const response = await untilAnswered(env, "wait");

  assert.deepEqual(response.error, { ...STALE_REF, message: "The frame of this ref is gone." });
});

test("until ref in a frame session reads the box in that session", async (t) => {
  const env = await bootWait(t, {
    top: root(...buttons("A")),
    s1: rootAt(FRAME_URL, node("button", { name: "Go", backend: 21 })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  await readPage(env, "read");
  boxes(env, SHOWN);

  await startWait(env, "wait", { until: "ref", value: "e2" });

  assert.equal(responseTo(env.port, "wait").result.result.met, true);
  assert.deepEqual(
    sent(env, BOX).map(({ sessionId, params }) => ({ sessionId, params })),
    [{ sessionId: "s1", params: { backendNodeId: 21 } }],
  );
});

// A frame of the top process (#164): the frame map gives it, and it reads with its
// frameId in the top session. The top document has a node with the backend id of the
// frame node too, so a read of the wrong unit cannot meet the wait.
test("until ref and until text in a same-process frame are met, and the box is read in the top session", async (t) => {
  const env = await bootWait(t, {
    top: byFrame(root(node("button", { name: "A", backend: 21, props: [prop("disabled", true)] })), {
      SAME: rootAt(FRAME_URL, node("button", { name: "Same go", backend: 21 })),
    }),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  navigated(env, { id: "TOP", loaderId: "L1" });
  navigated(env, { id: "SAME", parentId: "TOP", loaderId: "L2", url: FRAME_URL });
  const read = await readPage(env, "read");
  assert.deepEqual(read.page.items[1], { ref: "e2", role: "button", name: "Same go", frame: "f1" });
  boxes(env, SHOWN);

  await startWait(env, "ref", { until: "ref", value: "e2" });
  await startWait(env, "text", { until: "text", value: "Same go" });

  const ref = responseTo(env.port, "ref");
  assert.equal(ref.ok, true, JSON.stringify(ref.error));
  assert.equal(ref.result.result.met, true);
  assert.deepEqual(
    sent(env, BOX).map(({ sessionId, params }) => ({ sessionId, params })),
    [{ sessionId: undefined, params: { backendNodeId: 21 } }],
  );
  assert.equal(responseTo(env.port, "text").result.result.met, true);
});

test("until ref in a same-process frame reads again after a read that Chrome refuses for that frame, and is met", async (t) => {
  let refuse = false;
  const env = await bootWait(t, {
    top: byFrame(root(...buttons("A")), {
      SAME: () => {
        if (refuse) {
          refuse = false;
          throw new Error(NO_FRAME_TEXT);
        }
        return rootAt(FRAME_URL, node("button", { name: "Same go", backend: 21 }));
      },
    }),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  navigated(env, { id: "SAME", parentId: "TOP", loaderId: "L2", url: FRAME_URL });
  await readPage(env, "read");
  boxes(env, SHOWN);
  refuse = true;

  await startWait(env, "wait", { until: "ref", value: "e2" });
  const response = await untilAnswered(env, "wait");

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.met, true);
  assert.equal(response.result.result.waited_ms, 300, "met by the second read");
});

test("until ref in a same-process frame returns stale_ref when that frame loads a new document", async (t) => {
  const env = await bootWait(t, {
    top: byFrame(root(...buttons("A")), { SAME: rootAt(FRAME_URL, node("button", { name: "Same go", backend: 21 })) }),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  navigated(env, { id: "SAME", parentId: "TOP", loaderId: "L2", url: FRAME_URL });
  await readPage(env, "read");
  boxes(env, EMPTY);

  await startWait(env, "wait", { until: "ref", value: "e2" });
  navigated(env, { id: "SAME", parentId: "TOP", loaderId: "L3", url: FRAME_URL });
  const response = await untilAnswered(env, "wait");

  assert.deepEqual(response.error, STALE_REF);
});

// --- idle

test("until idle returns met true after two equal node counts", async (t) => {
  const env = await bootWait(t, { top: later(false, true) });

  await startWait(env, "wait", { until: "idle" });
  assert.equal(answered(env, "wait"), false, "one read is not idle");
  await tick(env, PAUSE);

  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.result.result, { met: true, waited_ms: 300, generation: 1 });
  assert.equal(reads(env), 2);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, FOCUS, TREE, TREE, FOCUS]);
});

test("until idle with a frame event between two equal reads is not met until the next equal read", async (t) => {
  const env = await bootWait(t, { top: later(false, true) });

  await startWait(env, "wait", { until: "idle" });
  env.chrome.debugger.emit(TAB, "Page.frameStartedLoading", { frameId: "TOP" });
  await tick(env, PAUSE);
  assert.equal(answered(env, "wait"), false);
  await tick(env, PAUSE);

  assert.deepEqual(responseTo(env.port, "wait").result.result, { met: true, waited_ms: 600, generation: 1 });
});

test("until idle with quiet_ms 0 on a page that turns quiet at about 2000 ms returns met true then", async (t) => {
  let count = 0;
  // The node count changes on each read up to the read at 1800 ms, and then stays.
  const env = await bootWait(t, {
    top: () => root(...buttons(...Array.from({ length: Math.min(++count, 7) }, (_, index) => `B${index}`))),
  });

  await startWait(env, "wait", { until: "idle", quiet_ms: 0, timeout_ms: 5_000 });
  for (let at = PAUSE; at <= 1_800; at += PAUSE) {
    await tick(env, PAUSE);
    assert.equal(answered(env, "wait"), false, `no answer at ${at} ms`);
  }
  await tick(env, PAUSE);

  assert.deepEqual(responseTo(env.port, "wait").result.result, { met: true, waited_ms: 2_100, generation: 1 });
  assert.equal(reads(env), 8);
});

test("until idle with quiet_ms 1500 on a page that never turns quiet returns met false at timeout_ms", async (t) => {
  const env = await bootWait(t, { top: growing() });

  await startWait(env, "wait", { until: "idle", quiet_ms: 1_500, timeout_ms: 5_000 });
  for (let at = PAUSE; at <= 4_800; at += PAUSE) {
    await tick(env, PAUSE);
    assert.equal(answered(env, "wait"), false, `no answer at ${at} ms`);
  }
  await tick(env, 200);

  assert.deepEqual(responseTo(env.port, "wait").result.result, { met: false, waited_ms: 5_000, generation: 1 });
  assert.equal(reads(env), 17, "reads at 0 to 4800 ms, and none at the limit");
});

test("until idle stops at timeout_ms when it is below quiet_ms", async (t) => {
  const env = await bootWait(t, { top: growing() });

  await startWait(env, "wait", { until: "idle", quiet_ms: 5_000, timeout_ms: 400 });
  await tick(env, 400);

  assert.deepEqual(responseTo(env.port, "wait").result.result, { met: false, waited_ms: 400, generation: 1 });
});

// --- The generation (spec 17.3, Results, item 5, and Refs, record item 8)

test("a changed tree gives generation + 1, and the same tree keeps the generation", async (t) => {
  const trees: Record<string, SessionTree> = { top: later(true) };
  const env = await bootWait(t, trees);
  assert.equal((await readPage(env, "read")).result.generation, 1);

  await startWait(env, "same", { until: "idle" });
  assert.equal((await untilAnswered(env, "same")).result.result.generation, 1);

  trees.top = later(false, true);
  await startWait(env, "changed", { until: "text", value: "LBA-LATER" });
  assert.equal(responseTo(env.port, "changed").result.result.generation, 2);
  const after = await readPage(env, "after");
  assert.equal(after.result.generation, 2, "the tree of the result is the stored tree");
  assert.deepEqual(
    after.page.items.map((item: any) => item.ref),
    ["e2", "e3"],
  );
});

test("only the tree of the result is stored, so the reads of a wait use up no ref numbers", async (t) => {
  const trees: Record<string, SessionTree> = { top: root(...buttons("A")) };
  const env = await bootWait(t, trees);
  await readPage(env, "read");
  trees.top = growing();

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER", timeout_ms: 1_000 });
  for (const step of [PAUSE, PAUSE, PAUSE, 100]) await tick(env, step);
  const response = responseTo(env.port, "wait");

  assert.deepEqual(response.result.result, { met: false, waited_ms: 1_000, generation: 2 });
  assert.equal(reads(env), 5);
  const refs = env.mods.tree.tableOf(TAB).rows.map((row: any) => row.ref);
  assert.deepEqual(refs, ["e2", "e3", "e4", "e5"], "the fourth read of the wait, numbered after e1");
});

// --- The end by the flight registry, a tab close, and a dialog

test("an abort(\"stopped\") during the wait returns stopped at once, and the wait reads no more", async (t) => {
  const env = await bootWait(t, { top: later(true) });

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
  await tick(env, PAUSE);
  assert.equal(reads(env), 2);
  env.mods.dispatch.abort("stopped");
  await flush();

  const response = responseTo(env.port, "wait");
  assert.equal(response.error.code, "stopped", "under 50 ms: no tick since the abort");
  assert.deepEqual(focusValues(env), [true, false], "focus emulation goes off at the end of the call");
  await tick(env, PAUSE);
  assert.equal(reads(env), 2, "the next read is refused");
  assert.deepEqual(env.mods.dispatch.openCalls(TAB), []);
});

test("a tab close between two reads returns unknown_tab at once", async (t) => {
  const env = await bootWait(t, { top: later(true) });
  const counts = listenerCounts(env);

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
  env.chrome.closeTab(TAB);
  await flush();

  assert.deepEqual(responseTo(env.port, "wait").error, unknownTabError(TAB));
  await tick(env, PAUSE);
  assert.equal(reads(env), 1);
  assert.deepEqual(listenerCounts(env), counts, "the wait leaves no listener");
});

test("a tab close during a read returns unknown_tab at once", async (t) => {
  const env = await bootWait(t, { top: later(true) });

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
  env.chrome.debugger.holdMethods.add(TREE);
  await tick(env, PAUSE);
  assert.equal(reads(env), 2, "the second read is out");
  env.chrome.debugger.closeTarget(TAB);
  env.chrome.closeTab(TAB);
  await flush();

  assert.deepEqual(responseTo(env.port, "wait").error, unknownTabError(TAB));
});

test("a detach by Chrome (a Cancel) between two reads returns debugger_detached at once", async (t) => {
  const env = await bootWait(t, { top: later(true) });

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await flush();

  assert.deepEqual(responseTo(env.port, "wait").error, detachedError(TAB));
  await tick(env, PAUSE);
  assert.equal(reads(env), 1, "the next read is refused");
});

test("a dialog during the wait returns dialog_open at once, and the wait reads no more", async (t) => {
  const env = await bootWait(t, { top: later(true) });

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
  openDialog(env);
  await flush();

  const response = responseTo(env.port, "wait");
  assert.equal(response.error.code, "dialog_open", "under 50 ms: no tick since the dialog");
  assert.deepEqual(response.page, { untrusted: true, dialog: DIALOG });
  await tick(env, PAUSE);
  assert.equal(reads(env), 1);
  assert.deepEqual(focusValues(env), [true, false]);
});

test("a dialog during a read returns dialog_open at once, and the late read stores nothing", async (t) => {
  const trees: Record<string, SessionTree> = { top: later(true) };
  const env = await bootWait(t, trees);
  await readPage(env, "read");
  const stored = env.mods.tree.tableOf(TAB);
  const held = Promise.withResolvers<void>();
  trees.top = async () => {
    await held.promise;
    return later(false, true);
  };

  await startWait(env, "wait", { until: "text", value: "LBA-LATER" });
  openDialog(env);
  await flush();

  assert.equal(responseTo(env.port, "wait").error.code, "dialog_open");
  held.resolve();
  await flush();
  assert.equal(env.mods.tree.tableOf(TAB), stored);
});

test("a dialog that the registry leaves to the handler still ends the wait with dialog_open", async (t) => {
  const env = await bootWait(t, { top: later(true) });
  // The link is of another client, so the registry does not end this client's request
  // (spec 17.3, Dialogs, item 8), and the poll sees the dialog itself.
  await env.mods.cdp.attach(OTHER, TAB);

  await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
  openDialog(env);
  await flush();

  const response = responseTo(env.port, "wait");
  assert.equal(response.error.code, "dialog_open");
  assert.equal(response.error.fix, "Call act with action dialog.");
  assert.deepEqual(response.page, { untrusted: true, dialog: DIALOG });
});

// D25 with no guard (#264): the saved answer of the top site alone decides the fix, also on a
// page that is not on a loopback host. The person removes the answer of example.com during the
// wait in the second case.
for (const [name, removed, fix] of [
  ["with a saved answer, the dialog_open of the handler offers act dialog", false, "Call act with action dialog."],
  ["with no saved answer, the dialog_open of the handler asks the person (#163)", true, "Ask the user to answer the dialog in Chrome, then call again."],
] as const) {
  test(`on example.com ${name}`, async (t) => {
    const env = await bootWait(t, { top: later(true) });
    env.chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: "https://example.com/", title: TITLE });
    await env.mods.cdp.attach(OTHER, TAB); // The registry leaves the request to the poll, as above.

    await startWait(env, "wait", { until: "text", value: "LBA-NEVER" });
    if (removed) await env.mods.permStore.removeSite("example.com");
    openDialog(env);
    await flush();

    const response = responseTo(env.port, "wait");
    assert.equal(response.error.code, "dialog_open");
    assert.equal(response.error.fix, fix);
    assert.deepEqual(response.page, { untrusted: true, dialog: DIALOG });
  });
}

// --- until: user_done (#254; spec 17.4, Hand over and CAPTCHA, item 4; D60). It reads the
// state of the tab in tab_safety each 300 ms, with no session and no CDP command.

async function handedOver(env: Env) {
  env.port.deliver(request("hand", "hand_over", { tab_id: TAB, reason: "Pick a seat" }));
  await flush();
  assert.equal(responseTo(env.port, "hand").ok, true);
}

async function userDone(env: Env) {
  await env.chrome.runtime.sendMessage({ type: "handover_done", tab_id: TAB });
  await flush();
}

test("wait_for user_done on a tab in state agent returns met true at once with waited_ms 0 and sends no CDP command", async (t) => {
  const env = await bootWait(t, { top: root() });
  const commands = env.chrome.debugger.log.length;
  await startWait(env, "wait", { until: "user_done" });
  const response = responseTo(env.port, "wait");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("wait_for", response.result);
  assert.deepEqual(response.result.result, { met: true, waited_ms: 0, generation: 0 });
  assert.deepEqual(response.result.page, { untrusted: true, url: PAGE_URL, title: TITLE });
  assert.deepEqual(response.cdp, []);
  assert.equal(env.chrome.debugger.log.length, commands);
});

test("wait_for user_done in state user with timeout_ms 1000 returns met false at 1000 ms on the fake clock", async (t) => {
  const env = await bootWait(t, { top: root() });
  await handedOver(env);
  const commands = env.chrome.debugger.log.length;
  await startWait(env, "wait", { until: "user_done", timeout_ms: 1_000 });
  for (let ticks = 0; ticks < 3; ticks++) await tick(env, PAUSE);
  assert.equal(answered(env, "wait"), false, "no answer before the limit");
  await tick(env, 100);
  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.result.result, { met: false, waited_ms: 1_000, generation: 0 });
  assert.equal(env.chrome.debugger.log.length, commands, "no CDP command");
});

test("wait_for user_done with Done at 5000 ms returns met true with waited_ms from 5000 to 5300 and the generation of Done", async (t) => {
  const env = await bootWait(t, { top: root() });
  await handedOver(env);
  const commands = env.chrome.debugger.log.length;
  await startWait(env, "wait", { until: "user_done" });
  for (let at = PAUSE; at <= 4_800; at += PAUSE) await tick(env, PAUSE);
  await tick(env, 200);
  assert.equal(answered(env, "wait"), false);
  await userDone(env);
  await tick(env, PAUSE);
  const response = responseTo(env.port, "wait");
  validateResult("wait_for", response.result);
  const { met, waited_ms, generation } = response.result.result;
  assert.equal(met, true);
  assert.ok(waited_ms >= 5_000 && waited_ms <= 5_300, `waited_ms ${waited_ms}`);
  assert.equal(generation, 1, "Done raised the generation with no read");
  assert.equal(env.chrome.debugger.log.length, commands, "no CDP command");
});

test("wait_for user_done ends with unknown_tab when the tab closes during the wait", async (t) => {
  const env = await bootWait(t, { top: root() });
  await handedOver(env);
  await startWait(env, "wait", { until: "user_done" });
  env.chrome.closeTab(TAB);
  await flush();
  assert.deepEqual(responseTo(env.port, "wait").error, unknownTabError(TAB));
});

// --- until: user_done in a CAPTCHA handover (#257; spec 17.4, Hand over and CAPTCHA, item 4;
// D60). Each 1,000 ms from the start of the wait it reads the tree, with no focus emulation
// and no store, and two reads in a row with no widget end the handover.

const WIDGET = node("checkbox", { name: "I'm not a robot" });
const userDoneEvents = (env: Env) => eventsNamed(env.port, "user_done");

async function captchaHandover(env: Env) {
  await env.mods.handover.startHandover(TAB, CLIENT, "captcha");
  await flush();
  assert.equal(env.chrome.storage.session.data.tab_safety[TAB].handover.kind, "captcha");
}

// Ticks of 100 ms up to `at` ms after the start of the wait.
async function tickTo(env: Env, from: number, at: number) {
  for (let now = from; now < at; now += 100) await tick(env, 100);
}

test("UC42 in a CAPTCHA handover, with the widget gone from the tree at 2,500 ms, wait_for user_done returns met true at 4,000 ms, with one user_done and the generation one higher", async (t) => {
  const trees: Record<string, SessionTree> = { top: root(WIDGET) };
  const env = await bootWait(t, trees);
  await readPage(env, "read");
  const before = env.mods.tree.generationOf(TAB);
  await captchaHandover(env);
  const commands = env.chrome.debugger.logged("sendCommand").length;

  await startWait(env, "wait", { until: "user_done" });
  await tickTo(env, 0, 2_500);
  assert.equal(answered(env, "wait"), false);
  trees.top = root(...buttons("Next"));
  await tickTo(env, 2_500, 3_900);
  assert.equal(answered(env, "wait"), false, "one read with no widget is not enough");
  await tickTo(env, 3_900, 4_000);

  const response = responseTo(env.port, "wait");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("wait_for", response.result);
  assert.deepEqual(response.result.result, { met: true, waited_ms: 4_000, generation: before + 1 });
  assert.deepEqual(userDoneEvents(env), [{ v: PROTOCOL_VERSION, type: "event", name: "user_done", client: CLIENT, tab_id: TAB }]);
  assert.equal(env.chrome.storage.session.data.tab_safety?.[TAB]?.state ?? "agent", "agent");
  // Reads at 0, 1,000, 2,000, 3,000, and 4,000 ms, each in the list of the call.
  assert.deepEqual(response.cdp, [TREE, TREE, TREE, TREE, TREE]);
  assert.deepEqual(env.chrome.debugger.logged("sendCommand").slice(commands).map(({ method }) => method), response.cdp);
  assert.equal(env.mods.tree.tableOf(TAB), undefined, "the end raised the generation with no read, and the reads stored nothing");
});

test("in a CAPTCHA handover, one read with no widget and a next read with it keep the handover, and the wait ends met false at its limit", async (t) => {
  // The reads: read_page, then the wait at 0, 1,000, and 2,000 ms. Only the one at 1,000 ms
  // has no widget.
  const shown = [true, true, false, true];
  let read = 0;
  const env = await bootWait(t, { top: () => (shown[read++] === false ? root(...buttons("Next")) : root(WIDGET)) });
  await readPage(env, "read");
  await captchaHandover(env);

  await startWait(env, "wait", { until: "user_done", timeout_ms: 3_000 });
  await tickTo(env, 0, 3_000);

  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.result.result, { met: false, waited_ms: 3_000, generation: 1 });
  assert.deepEqual(response.cdp, [TREE, TREE, TREE], "reads at 0, 1,000, and 2,000 ms");
  assert.deepEqual(userDoneEvents(env), []);
  assert.equal(env.chrome.storage.session.data.tab_safety[TAB].handover.kind, "captcha");
});

test("in a CAPTCHA handover with the widget still shown, Done ends wait_for user_done, and focus emulation never goes on", async (t) => {
  const env = await bootWait(t, { top: root(WIDGET) });
  await readPage(env, "read");
  await captchaHandover(env);

  await startWait(env, "wait", { until: "user_done" });
  await tickTo(env, 0, 1_500);
  await userDone(env);
  await tick(env, PAUSE);

  const response = responseTo(env.port, "wait");
  assert.equal(response.result.result.met, true);
  assert.ok(response.result.result.waited_ms >= 1_500 && response.result.result.waited_ms <= 1_800);
  assert.equal(userDoneEvents(env).length, 1);
  assert.deepEqual(focusValues(env), []);
  assert.deepEqual(response.cdp, [TREE, TREE]);
});

test("in a CAPTCHA handover, a widget read that fails counts as one with the widget: the wait goes on, and Done ends it with met true", async (t) => {
  const env = await bootWait(t, { top: root(WIDGET) });
  await readPage(env, "read");
  await captchaHandover(env);
  env.chrome.debugger.results.set(TREE, () => {
    throw new Error("hunter2");
  });

  await startWait(env, "wait", { until: "user_done" });
  await tickTo(env, 0, 2_500);
  assert.equal(answered(env, "wait"), false, "two failed reads end nothing");
  await userDone(env);
  await tick(env, PAUSE);

  const response = responseTo(env.port, "wait");
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.met, true);
  assert.equal(JSON.stringify(response).includes("hunter2"), false);
});

test("in a CAPTCHA handover, a widget read that does not answer ends the wait at its timeout_ms with met false", async (t) => {
  const env = await bootWait(t, { top: root(WIDGET) });
  await readPage(env, "read");
  await captchaHandover(env);
  env.chrome.debugger.results.set(TREE, () => new Promise(() => {}));

  await startWait(env, "wait", { until: "user_done", timeout_ms: 1_000 });
  await tickTo(env, 0, 1_000);

  const response = responseTo(env.port, "wait");
  assert.deepEqual(response.result.result, { met: false, waited_ms: 1_000, generation: 1 });
  assert.equal(env.chrome.storage.session.data.tab_safety[TAB].handover.kind, "captcha");
});
