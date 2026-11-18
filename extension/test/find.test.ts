// The real find, driven by the frames that reach the worker (spec 17.3, Results, item 2,
// and Refs, record items 7 and 10). It searches the stored tree of read_page and of
// the quiet wait, and reads the tree once when there is none or it is old.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { unknownTabError } from "../dist/dispatch.js";
import { buttons, FRAME_URL, node, PAGE_URL, root, rootAt, type SessionTree, setTrees, TREE } from "./ax_trees.ts";
import {
  bootWorker,
  CLIENT,
  type Env,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  NO_GROUP,
  request,
  responseTo,
  restart,
  sayHello,
  tick,
  validateResult,
} from "./fake_chrome.ts";

const NAME = "hermes";
const TAB = 12;
const TITLE = "LBA click";

// bootFind starts a worker that owns TAB on a loopback page, with the trees of each
// session by session id and "top". A test changes an entry between calls.
async function bootFind(t: TestContext, trees: Record<string, SessionTree>) {
  const env = await bootWorker(t);
  await sayHello(env, NAME);
  await env.mods.store.addTab(CLIENT, TAB);
  env.chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE_URL, title: TITLE });
  setTrees(env.chrome, trees);
  return env;
}

async function call(env: Env, id: string, tool: string, args: object) {
  env.port.deliver(request(id, tool, { tab_id: TAB, ...args }));
  await flush();
  return responseTo(env.port, id);
}

function find(env: Env, id: string, query: string, args: object = {}) {
  return call(env, id, "find", { query, ...args });
}

function readPage(env: Env, id: string) {
  return call(env, id, "read_page", { filter: "all" });
}

function names(response: any) {
  return response.result.page.matches.map((match: any) => match.name);
}

function debuggerCalls(env: Env) {
  return env.chrome.debugger.log.length;
}

test("find returns at most 5 matches by default, in page order", async (t) => {
  const items = ["Item 1", "Item 2", "Item 3", "Item 4", "Item 5", "Item 6", "Item 7"];
  // The first item is deep, so the node list is not in page order.
  const env = await bootFind(t, {
    top: root(node("generic", { kids: [node("generic", { kids: buttons(items[0]) })] }), ...buttons(...items.slice(1))),
  });

  const response = await find(env, "find", "item");

  assert.equal(response.ok, true);
  assert.deepEqual(response.result.page.matches, [
    { ref: "e1", role: "button", name: "Item 1" },
    { ref: "e2", role: "button", name: "Item 2" },
    { ref: "e3", role: "button", name: "Item 3" },
    { ref: "e4", role: "button", name: "Item 4" },
    { ref: "e5", role: "button", name: "Item 5" },
  ]);
});

test("max_results limits the matches", async (t) => {
  const env = await bootFind(t, { top: root(...buttons("Pay 1", "Pay 2", "Pay 3")) });

  assert.deepEqual(names(await find(env, "two", "pay", { max_results: 2 })), ["Pay 1", "Pay 2"]);
  assert.deepEqual(names(await find(env, "twenty", "pay", { max_results: 20 })), ["Pay 1", "Pay 2", "Pay 3"]);
});

test("find matches a case-insensitive part of the name", async (t) => {
  const env = await bootFind(t, {
    top: root(
      ...buttons("Log In", "Sign up"),
      node("link", { name: "Forgot your LOGIN?" }),
      node("StaticText", { name: "blog post" }),
      node("textbox", { name: "Name", value: "login" }),
    ),
  });

  const response = await find(env, "find", "LoG");

  assert.deepEqual(names(response), ["Log In", "Forgot your LOGIN?", "blog post"], "a value is not a name");
});

test("with no stored tree find sends one Accessibility.getFullAXTree", async (t) => {
  const env = await bootFind(t, { top: root(...buttons("Pay")) });

  const response = await find(env, "find", "pay");

  assert.deepEqual(names(response), ["Pay"]);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, TREE]);
  assert.equal(env.chrome.debugger.logged("sendCommand").filter((entry) => entry.method === TREE).length, 1);
});

test("with a stored tree find sends no CDP command and no attach", async (t) => {
  const env = await bootFind(t, { top: root(...buttons("Pay", "Cancel")) });
  await readPage(env, "read");
  const before = debuggerCalls(env);

  const response = await find(env, "find", "pay");

  assert.equal(response.ok, true);
  assert.deepEqual(response.cdp, []);
  assert.equal(debuggerCalls(env), before, "no attach and no sendCommand");
  assert.deepEqual(response.result.page.matches, [{ ref: "e1", role: "button", name: "Pay" }]);
});

test("a second find searches the tree that the first one read", async (t) => {
  const trees = { top: root(...buttons("Pay")) } as Record<string, SessionTree>;
  const env = await bootFind(t, trees);
  const first = await find(env, "first", "pay");

  trees.top = root(...buttons("Pay", "Pay later")); // No event came, so find does not see it.
  const second = await find(env, "second", "pay");

  assert.deepEqual(first.cdp, [...FIRST_ATTACH, TREE]);
  assert.deepEqual(second.cdp, []);
  assert.deepEqual(names(second), ["Pay"]);
});

test("after a frame event, or after a reset, find reads the tree once", async (t) => {
  const trees = { top: root(...buttons("Pay")) } as Record<string, SessionTree>;
  const env = await bootFind(t, trees);
  await readPage(env, "read");

  trees.top = root(...buttons("Pay", "Pay later"));
  env.chrome.debugger.emit(TAB, "Page.loadEventFired", { timestamp: 1 });
  const afterEvent = await find(env, "after-event", "pay");
  const again = await find(env, "again", "pay");

  env.chrome.debugger.lose(TAB, "canceled_by_user");
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);
  const afterReset = await find(env, "after-reset", "pay");
  const last = await find(env, "last", "pay");

  assert.deepEqual(afterEvent.cdp, [TREE]);
  assert.deepEqual(names(afterEvent), ["Pay", "Pay later"]);
  assert.deepEqual(again.cdp, []);
  assert.deepEqual(afterReset.cdp, [...FIRST_ATTACH, TREE]);
  assert.deepEqual(last.cdp, []);
  assert.deepEqual(names(last), ["Pay", "Pay later"]);
});

test("after a frame session attaches or detaches, find reads the tree once", async (t) => {
  const env = await bootFind(t, {
    top: root(...buttons("Pay")),
    s1: rootAt(FRAME_URL, ...buttons("Pay in frame")),
  });
  await readPage(env, "read");

  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  const attached = await find(env, "attached", "pay");
  env.chrome.debugger.detachFrame(TAB, "s1");
  await flush();
  const detached = await find(env, "detached", "pay");
  const again = await find(env, "again", "pay");

  assert.deepEqual(attached.cdp, [TREE, TREE]);
  assert.deepEqual(names(attached), ["Pay", "Pay in frame"]);
  assert.deepEqual(detached.cdp, [TREE]);
  assert.deepEqual(names(detached), ["Pay"]);
  assert.deepEqual(again.cdp, []);
});

// A frame of the top process at FRAME_URL (#164): the frame map gives it, and it reads
// with its frameId in the top session.
function sameProcess(top: SessionTree, frame: SessionTree): SessionTree {
  return (params: any) => (params?.frameId === "SAME" ? frame : top);
}

function frameNavigated(env: Env, id: string, loaderId: string) {
  env.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id, parentId: "TOP", loaderId, url: FRAME_URL }, type: "Navigation" });
}

test("a match in a same-process frame has its frame id, and after that frame leaves the page find reads the tree once", async (t) => {
  const env = await bootFind(t, {
    top: sameProcess(root(...buttons("Pay")), rootAt(FRAME_URL, node("textbox", { name: "Pay amount" }))),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  frameNavigated(env, "SAME", "L2");

  const first = await find(env, "first", "pay");
  assert.equal(env.mods.tree.resolveRef(TAB, "e2").frameId, "SAME");
  const again = await find(env, "again", "pay");
  env.chrome.debugger.emit(TAB, "Page.frameDetached", { frameId: "SAME", reason: "remove" });
  const removed = await find(env, "removed", "pay");
  const last = await find(env, "last", "pay");

  assert.deepEqual(first.result.page.matches, [
    { ref: "e1", role: "button", name: "Pay" },
    { ref: "e2", role: "textbox", name: "Pay amount", frame: "f1" },
  ]);
  assert.deepEqual(first.cdp, [TREE, TREE]);
  assert.deepEqual(again.cdp, []);
  assert.deepEqual(removed.cdp, [TREE], "no frame event came, and the frame left the frame map");
  assert.deepEqual(names(removed), ["Pay"]);
  assert.deepEqual(last.cdp, []);
});

test("find gives the refs of read_page for the same nodes, and its refs resolve", async (t) => {
  const env = await bootFind(t, {
    top: root(node("StaticText", { name: "Pay with card" }), ...buttons("Cancel", "Pay now")),
  });
  const read = await readPage(env, "read");

  const response = await find(env, "find", "pay");

  assert.deepEqual(response.result.page.matches, [
    { ref: "e1", role: "StaticText", name: "Pay with card" },
    { ref: "e3", role: "button", name: "Pay now" },
  ]);
  assert.equal(response.result.result.generation, read.result.result.generation);
  for (const { ref, name } of response.result.page.matches) {
    assert.ok(read.result.page.items.some((item: any) => item.ref === ref && item.name === name), ref);
    assert.equal(env.mods.tree.resolveRef(TAB, ref).name, name);
  }
});

test("read_page after find gives the refs of find", async (t) => {
  const env = await bootFind(t, { top: root(...buttons("Cancel", "Pay now")) });

  const found = await find(env, "find", "pay");
  const read = await readPage(env, "read");

  assert.deepEqual(found.result.page.matches, [{ ref: "e2", role: "button", name: "Pay now" }]);
  assert.equal(read.result.result.generation, found.result.result.generation);
  assert.deepEqual(read.result.page.items[1], { ref: "e2", role: "button", name: "Pay now" });
});

test("a button and its text give one match", async (t) => {
  const env = await bootFind(t, {
    top: root(node("button", { name: "Save", kids: [node("StaticText", { name: "Save" })] })),
  });

  const response = await find(env, "find", "save");

  assert.deepEqual(response.result.page.matches, [{ ref: "e1", role: "button", name: "Save" }]);
});

test("a match in a frame session has its frame id", async (t) => {
  const env = await bootFind(t, {
    top: root(...buttons("Pay")),
    s1: rootAt(FRAME_URL, node("textbox", { name: "Pay amount" })),
  });
  await env.mods.cdp.attach(CLIENT, TAB);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();

  const response = await find(env, "find", "pay");

  assert.deepEqual(response.result.page.matches, [
    { ref: "e1", role: "button", name: "Pay" },
    { ref: "e2", role: "textbox", name: "Pay amount", frame: "f1" },
  ]);
  assert.deepEqual(response.cdp, [TREE, TREE]);
  assert.equal(env.mods.tree.resolveRef(TAB, "e2").sessionId, "s1");
  validateResult("find", response.result);
});

test("find with no match gives matches [] and passes the schema", async (t) => {
  const env = await bootFind(t, { top: root(...buttons("Pay")) });

  const response = await find(env, "find", "refund");

  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PAGE_URL, title: TITLE, matches: [] },
    result: { generation: 1 },
  });
  validateResult("find", response.result);
});

test("the result passes the schema", async (t) => {
  const env = await bootFind(t, { top: root(node("heading", { name: "Checkout" }), ...buttons("Check out")) });

  const response = await find(env, "find", "check");

  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: {
      untrusted: true,
      url: PAGE_URL,
      title: TITLE,
      matches: [
        { ref: "e1", role: "heading", name: "Checkout" },
        { ref: "e2", role: "button", name: "Check out" },
      ],
    },
    result: { generation: 1 },
  });
  validateResult("find", response.result);
});

test("after a worker start an old tab id gives unknown_tab", async (t) => {
  const env = await bootFind(t, { top: root(...buttons("Pay")) });
  await find(env, "first", "pay");

  await restart(env);
  await sayHello(env, NAME);
  const gone = await find(env, "gone", "pay");

  assert.deepEqual(gone.error, unknownTabError(TAB));
  assert.equal("cdp" in gone, false);
});
