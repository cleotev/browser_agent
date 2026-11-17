// act click, double_click, right_click, and hover (#131; spec 17.3, Guard, Order in the
// extension, Click, Quiet wait, and Results, item 3), driven by the frames that reach
// the worker, on the fake layout of fake_page.ts. bootWorker mocks setTimeout, and `act`
// moves the fake clock in 5 ms steps until the answer, so the mouse path (5 moves over
// 75 ms, a press, 60 ms, a release) and the quiet wait run on it. Each test checks at
// its end that every command is in the click row of spec 17.3, CDP.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { FRAME_URL, PAGE_URL, buttons, node, prop, root, rootAt, type SessionTree, setTrees, TREE } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  FIRST_WINDOW,
  flush,
  groupLost,
  lostAfterBatch,
  NO_GROUP,
  type OpenOptions,
  request,
  responseTo,
  sayHello,
  tabSets,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { type FakeDoc, fakePage, type PageOptions } from "./fake_page.ts";

const TAB = 12;
const STEP = 5;
const FOCUS = "Emulation.setFocusEmulationEnabled";
const MOUSE = "Input.dispatchMouseEvent";
const AD_URL = "https://example.com/ad";
const CLICK_ROW = new Set([
  "DOM.getBoxModel",
  "DOM.getNodeForLocation",
  "DOM.describeNode",
  "DOM.scrollIntoViewIfNeeded",
  "Page.getLayoutMetrics",
  MOUSE,
  TREE,
  // The commands of each attach, and focus emulation inside an act (spec 17.3, CDP).
  "Page.enable",
  "Target.setAutoAttach",
  FOCUS,
]);
const GUARD = {
  code: "site_not_allowed",
  message: "act works only on local test pages in M2.1.",
  fix: "M2.1 acts only on local test pages.",
  source: "builtin",
};
const COVERED = {
  code: "covered",
  message: "Another element covers the target.",
  fix: "Another element covers the target. Scroll, close the cover, or call read_page again.",
  source: "builtin",
};

type Page = { docs: Record<string, FakeDoc>; trees: Record<string, SessionTree> };
type Mouse = { at: number; type: string; x: number; y: number; button: string; buttons: number; clickCount?: number; modifiers: number };
type Run = Env & { clock: { now: number }; mouse: Mouse[]; docs: Record<string, FakeDoc>; trees: Record<string, SessionTree> };

// The top document: a body, and the button "Press me" (e1) at (100, 100), 80 by 40, so
// its center is (140, 120), with a span inside it. The viewport is 1000 by 700.
function basePage(): Page {
  return {
    docs: {
      top: {
        width: 1000,
        height: 700,
        docHeight: 3000,
        nodes: [
          { backend: 2, box: [0, 0, 1000, 3000], name: "BODY" },
          { backend: 10, box: [100, 100, 80, 40], name: "BUTTON", kids: [11] },
          { backend: 11, box: [104, 104, 20, 20], name: "SPAN" },
        ],
      },
    },
    trees: { top: root(node("button", { name: "Press me", backend: 10 })) },
  };
}

// bootAct starts a worker that owns TAB on a loopback page with the fake layout. `extra`
// lists the commands that a test sends besides the click row.
async function bootAct(t: TestContext, page: Page, options: { url?: string; extra?: string[]; page?: PageOptions } = {}) {
  const env = await bootWorker(t);
  const run = env as Run;
  run.clock = { now: 0 };
  run.mouse = [];
  run.docs = page.docs;
  run.trees = page.trees;
  await env.mods.store.addTab(CLIENT, TAB);
  const url = options.url ?? PAGE_URL;
  env.chrome.tabs.state.set(TAB, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url, title: "LBA click" });
  setTrees(env.chrome, page.trees);
  fakePage(env.chrome, page.docs, {
    ...options.page,
    onMouse: (params) => {
      run.mouse.push({ at: run.clock.now, ...params });
      options.page?.onMouse?.(params);
    },
  });
  t.after(() => {
    const allowed = new Set([...CLICK_ROW, ...(options.extra ?? [])]);
    assert.deepEqual(commands(env.chrome).filter((method) => !allowed.has(method)), [], "each command is in the click row");
  });
  return run;
}

async function advance(run: Run, ms: number) {
  for (let done = 0; done < ms; done += STEP) {
    run.clock.now += STEP;
    await tick(run, STEP);
  }
}

async function call(run: Run, id: string, tool: string, args: object) {
  run.port.deliver(request(id, tool, { tab_id: TAB, ...args }));
  await flush();
  return responseTo(run.port, id);
}

// The refs of the page: e1, e2, ... in page order.
async function read(run: Run) {
  const response = await call(run, `read-${run.clock.now}`, "read_page", { filter: "all" });
  assert.equal(response.ok, true, JSON.stringify(response.error));
  return response;
}

function deliver(run: Run, id: string, args: object) {
  run.port.deliver(request(id, "act", { tab_id: TAB, quiet_ms: 0, ...args }));
}

// One act, with the clock moved until it answers.
async function act(run: Run, id: string, args: object, limit = 10_000) {
  deliver(run, id, args);
  await flush();
  const start = run.clock.now;
  while (!answered(run, id) && run.clock.now - start < limit) await advance(run, STEP);
  return responseTo(run.port, id);
}

// An out-of-process frame of TAB, with its session.
async function attachFrame(run: Run, sessionId: string, url: string) {
  await run.mods.cdp.attach(CLIENT, TAB);
  run.chrome.debugger.attachFrame(TAB, sessionId, { url });
  await flush();
}

function sent(run: Run, method?: string) {
  const all = run.chrome.debugger.logged("sendCommand");
  return method === undefined ? all : all.filter((entry) => entry.method === method);
}

function presses(run: Run) {
  return run.mouse.filter(({ type }) => type === "mousePressed" || type === "mouseReleased");
}

function pointOf({ x, y }: { x: number; y: number }) {
  return { x, y };
}

// --- The click (spec 17.3, Click, item 4, D12)

test("HOP a click on a ref sends 5 moves with button none, then a press and a release 60 ms apart at the center of the box, on the top session", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(
    run.mouse.map(({ type }) => type),
    ["mouseMoved", "mouseMoved", "mouseMoved", "mouseMoved", "mouseMoved", "mousePressed", "mouseReleased"],
  );
  const moves = run.mouse.slice(0, 5);
  assert.deepEqual(
    moves.map(pointOf),
    [
      { x: 28, y: 24 },
      { x: 56, y: 48 },
      { x: 84, y: 72 },
      { x: 112, y: 96 },
      { x: 140, y: 120 },
    ],
    "a straight path from the corner to the center",
  );
  for (const move of moves) {
    assert.equal(move.button, "none");
    assert.equal(move.buttons, 0);
  }
  const [press, release] = presses(run);
  assert.deepEqual(
    [press, release].map(({ type, x, y, button, buttons, clickCount, modifiers }) => ({ type, x, y, button, buttons, clickCount, modifiers })),
    [
      { type: "mousePressed", x: 140, y: 120, button: "left", buttons: 1, clickCount: 1, modifiers: 0 },
      { type: "mouseReleased", x: 140, y: 120, button: "left", buttons: 0, clickCount: 1, modifiers: 0 },
    ],
  );
  assert.equal(press.at - moves[0].at, 75, "the path takes 75 ms");
  assert.equal(release.at - press.at, 60);
  assert.deepEqual(sent(run, MOUSE).filter((entry) => entry.sessionId !== undefined), [], "all input on the top session");
  validateResult("act", response.result);
  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PAGE_URL, title: "LBA click" },
    result: { ok: true, page_changed: false, generation: 1 },
  });
});

test("a second act starts its path at the last pointer point of the tab, and modifiers become the CDP mask", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  await act(run, "first", { action: "hover", ref: "e1" });
  run.mouse.length = 0;

  await act(run, "second", { action: "click", ref: "e1", modifiers: ["Shift", "Meta"] });

  assert.deepEqual(pointOf(run.mouse[0]), { x: 140, y: 120 }, "the path starts at the last point");
  assert.ok(run.mouse.every(({ modifiers }) => modifiers === 12), "Meta 4 and Shift 8 on every event");
});

test("double_click sends clickCount 1 then 2, right_click sends button right, and hover sends no press", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  const pairs = () => presses(run).map(({ type, button, buttons, clickCount }) => [type, button, buttons, clickCount]);

  await act(run, "double", { action: "double_click", ref: "e1" });
  const double = pairs();
  run.mouse.length = 0;
  await act(run, "right", { action: "right_click", ref: "e1" });
  const right = pairs();
  run.mouse.length = 0;
  const hover = await act(run, "hover", { action: "hover", ref: "e1" });

  assert.deepEqual(double, [
    ["mousePressed", "left", 1, 1],
    ["mouseReleased", "left", 0, 1],
    ["mousePressed", "left", 1, 2],
    ["mouseReleased", "left", 0, 2],
  ]);
  assert.deepEqual(right, [
    ["mousePressed", "right", 2, 1],
    ["mouseReleased", "right", 0, 1],
  ]);
  assert.equal(hover.ok, true);
  assert.deepEqual(run.mouse.map(({ type }) => type), Array(5).fill("mouseMoved"), "hover sends only the moves");
});

test("the button counts as down from the press to the release, for the release of Stop (#138), and a reset clears it", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  const { buttonsDown } = run.mods.input;

  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  await advance(run, 80);
  assert.equal(presses(run).length, 1, "pressed");
  assert.deepEqual(buttonsDown(TAB), ["left"]);
  await advance(run, 60);
  assert.equal(presses(run).length, 2, "released");
  assert.deepEqual(buttonsDown(TAB), []);

  deliver(run, "again", { action: "click", ref: "e1" });
  await flush();
  await advance(run, 80);
  assert.deepEqual(buttonsDown(TAB), ["left"]);
  run.chrome.debugger.lose(TAB, "canceled_by_user");
  await flush();
  assert.deepEqual(buttonsDown(TAB), [], "resetTab drops the input state");
  await advance(run, 100);
  assert.deepEqual(buttonsDown(TAB), [], "the ended handler leaves no state");
  assert.deepEqual(run.mods.input.pointerAt(TAB), { x: 0, y: 0 });
});

// --- The hit test (spec 17.3, Click, item 2, D10)

test("a hit on another node gives covered with page.cover from the stored tree, and no mouse event is sent", async (t) => {
  const page = basePage();
  page.docs.top.nodes.push({ backend: 20, box: [0, 0, 1000, 700], name: "DIV" });
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("dialog", { name: "Promo", backend: 20 }));
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(response.page, { untrusted: true, cover: { role: "dialog", name: "Promo" } });
  assert.deepEqual(run.mouse, []);
  assert.deepEqual(sent(run, MOUSE), []);
});

test("a cover that came after the last read is named by its node name", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  run.docs.top.nodes.push({ backend: 30, box: [0, 0, 1000, 700], name: "SECTION" });

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(response.page, { untrusted: true, cover: { role: "section", name: "" } });
  assert.deepEqual(sent(run, MOUSE), []);
});

test("a hit on a descendant of the target gives no covered", async (t) => {
  const page = basePage();
  page.docs.top.nodes[2].box = [120, 110, 40, 20]; // The span under the center.
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const describe = sent(run, "DOM.describeNode").at(-1)!;
  assert.deepEqual(describe.params, { backendNodeId: 10, depth: -1, pierce: true }, "the subtree of the target");
  assert.deepEqual(pointOf(presses(run)[0]), { x: 140, y: 120 });
});

// A checkbox (e1) at (100, 300) under a label that covers it.
function labelPage(label: { attrs?: Record<string, string>; kids?: number[] }): Page {
  const page = basePage();
  page.docs.top.nodes.push(
    { backend: 40, box: [100, 300, 20, 20], name: "INPUT", attrs: { type: "checkbox", id: "agree" } },
    { backend: 41, box: [90, 290, 200, 40], name: "LABEL", ...label },
  );
  page.trees.top = root(node("checkbox", { name: "Agree", backend: 40 }), node("LabelText", { backend: 41 }));
  return page;
}

for (const [name, label] of [
  ["for", { attrs: { for: "agree" } }],
  ["holding the target", { kids: [40] }],
] as const) {
  test(`a hit on a <label> of the target (${name}) gives no covered`, async (t) => {
    const run = await bootAct(t, labelPage(label));
    await read(run);

    const response = await act(run, "click", { action: "click", ref: "e1" });

    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.deepEqual(pointOf(presses(run)[0]), { x: 110, y: 310 });
  });
}

test("a hit on a <label> of another node gives covered", async (t) => {
  const run = await bootAct(t, labelPage({ attrs: { for: "other" } }));
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(response.page.cover, { role: "LabelText", name: "" });
  assert.deepEqual(sent(run, MOUSE), []);
});

// --- Frames (spec 17.3, Frames, and the I3 record)

// An out-of-process frame s1 at FRAME_URL: its <iframe> (backend 50) at (200, 200) with a
// 10-px border, so its content starts at (210, 210), and in it the button "In frame"
// at (50, 40), 100 by 30, so its center is (100, 55) in the frame and (310, 265) on the page.
function framePage(): Page {
  const page = basePage();
  page.docs.top.nodes.push({ backend: 50, box: [200, 200, 400, 300], content: [210, 210, 380, 280], name: "IFRAME", frameId: "S1" });
  page.docs.s1 = { width: 380, height: 280, nodes: [{ backend: 60, box: [50, 40, 100, 30], name: "BUTTON" }] };
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("Iframe", { backend: 50 }));
  page.trees.s1 = rootAt(FRAME_URL, node("button", { name: "In frame", backend: 60 }));
  return page;
}

test("HOP a hit on an <iframe> repeats the hit test in the frame session, and the click goes to the top session at the page point", async (t) => {
  const run = await bootAct(t, framePage());
  await attachFrame(run, "s1", FRAME_URL);
  const items = (await read(run)).result.page.items;
  assert.deepEqual(items[1], { ref: "e2", role: "button", name: "In frame", frame: "f1" });

  const response = await act(run, "click", { action: "click", ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const hits = sent(run, "DOM.getNodeForLocation").map(({ sessionId, params }) => ({ sessionId, params }));
  assert.deepEqual(hits, [
    { sessionId: undefined, params: { x: 310, y: 265 } },
    { sessionId: "s1", params: { x: 100, y: 55 } },
  ]);
  assert.deepEqual(sent(run, "DOM.getBoxModel").find((entry) => entry.sessionId === "s1")?.params, { backendNodeId: 60 });
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 310, y: 265 },
    { x: 310, y: 265 },
  ]);
  assert.deepEqual(sent(run, MOUSE).filter((entry) => entry.sessionId !== undefined), []);
});

test("the owner of a frame is found among the <iframe> nodes of the stored tree, past one that left the page", async (t) => {
  const page = framePage();
  page.trees.top = root(node("Iframe", { backend: 49 }), node("button", { name: "Press me", backend: 10 }), node("Iframe", { backend: 50 }));
  const run = await bootAct(t, page);
  await attachFrame(run, "s1", FRAME_URL);
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(
    sent(run, "DOM.describeNode").slice(0, 2).map(({ params }) => params),
    [{ backendNodeId: 49 }, { backendNodeId: 50 }],
  );
  assert.deepEqual(pointOf(presses(run)[0]), { x: 310, y: 265 });
});

test("a point on an <iframe> hits the node in the frame session", async (t) => {
  const run = await bootAct(t, framePage());
  await attachFrame(run, "s1", FRAME_URL);

  const response = await act(run, "point", { action: "click", point: { x: 310, y: 265 } });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1), {
    op: "sendCommand",
    tabId: TAB,
    sessionId: "s1",
    method: "DOM.getNodeForLocation",
    params: { x: 100, y: 55 },
  });
  assert.deepEqual(pointOf(presses(run)[0]), { x: 310, y: 265 });
});

// --- The guard (spec 17.3, Guard, item 1)

test("an act on a top page on example.com gives site_not_allowed with source builtin, and no Input command is sent", async (t) => {
  const run = await bootAct(t, basePage(), { url: "https://example.com/" });

  const response = await act(run, "far", { action: "click", point: { x: 140, y: 120 } });

  assert.deepEqual(response.error, GUARD);
  assert.deepEqual(sent(run, MOUSE), []);
  assert.deepEqual(sent(run, FOCUS), []);
});

// The top page at 127.0.0.1, and the frame s2 on example.com with the button "Ad".
function adPage(): Page {
  const page = basePage();
  page.docs.top.nodes.push({ backend: 55, box: [600, 100, 300, 200], name: "IFRAME", frameId: "S2" });
  page.docs.s2 = { width: 300, height: 200, nodes: [{ backend: 70, box: [0, 0, 300, 200], name: "BUTTON" }] };
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("Iframe", { backend: 55 }));
  page.trees.s2 = rootAt(AD_URL, node("button", { name: "Ad", backend: 70 }));
  return page;
}

test("a ref in an example.com frame of a 127.0.0.1 page gives site_not_allowed, and no Input command is sent", async (t) => {
  const run = await bootAct(t, adPage());
  await attachFrame(run, "s2", AD_URL);
  assert.equal((await read(run)).result.page.items[1].name, "Ad");

  const response = await act(run, "ad", { action: "click", ref: "e2" });

  assert.deepEqual(response.error, GUARD);
  assert.deepEqual(sent(run, MOUSE), []);
  assert.deepEqual(sent(run, FOCUS), [], "the guard comes before focus emulation");
});

test("a point that hits an example.com frame of a 127.0.0.1 page gives site_not_allowed, and no Input command is sent", async (t) => {
  const run = await bootAct(t, adPage());
  await attachFrame(run, "s2", AD_URL);

  const response = await act(run, "ad", { action: "click", point: { x: 700, y: 150 } });

  assert.deepEqual(response.error, GUARD);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.sessionId, "s2");
  assert.deepEqual(sent(run, MOUSE), []);
});

// --- Focus emulation (spec 17.3, Click, item 1, D4)

test("focus emulation is on before the first input and off after the quiet wait", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  const before = sent(run).length;

  await act(run, "click", { action: "click", ref: "e1", quiet_ms: 600 });

  const log = sent(run).slice(before);
  const methods = log.map((entry) => entry.method);
  const on = log.findIndex((entry) => entry.method === FOCUS && entry.params.enabled === true);
  const off = log.findIndex((entry) => entry.method === FOCUS && entry.params.enabled === false);
  assert.equal(on, 0, "the first command of the act");
  assert.ok(on < methods.indexOf(MOUSE));
  assert.ok(off > methods.lastIndexOf(TREE), "off after the last read of the quiet wait");
  assert.equal(off, log.length - 1);
});

test("focus emulation goes off also on an error", async (t) => {
  const page = basePage();
  page.docs.top.nodes.push({ backend: 20, box: [0, 0, 1000, 700], name: "DIV" });
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.equal(response.error.code, "covered");
  assert.deepEqual(
    sent(run, FOCUS).map(({ params }) => params.enabled),
    [true, false],
  );
  assert.ok(sent(run).findIndex((entry) => entry.method === FOCUS && !entry.params.enabled) > sent(run).findIndex((entry) => entry.method === "DOM.getNodeForLocation"));
});

test("a stale ref gives stale_ref before focus emulation, and an action of another issue has no handler yet", async (t) => {
  const run = await bootAct(t, basePage());

  const stale = await act(run, "stale", { action: "click", ref: "e9" });
  const typed = await act(run, "typed", { action: "type", ref: "e1", text: "hi" });

  assert.equal(stale.error.code, "stale_ref");
  assert.deepEqual(sent(run), []);
  assert.deepEqual(typed.error, {
    code: "cdp_error",
    message: 'no handler for act action "type"',
    fix: "Use act with click, double_click, right_click, or hover.",
    source: "builtin",
  });
});

// --- Scroll into view (spec 18, item 8)

test("an off-screen node gets wheel steps before the click, and the click goes to its new place", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = [100, 2000, 80, 40]; // Center (140, 2020), under the viewport.
  page.docs.top.nodes[2].box = [104, 2004, 20, 20];
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const wheels = run.mouse.filter(({ type }) => type === "mouseWheel");
  assert.deepEqual(
    wheels.map((wheel: any) => [wheel.x, wheel.y, wheel.deltaX, wheel.deltaY]),
    [
      [140, 699, 0, 700],
      [140, 699, 0, 700],
    ],
    "one viewport for each step, at the edge nearest the node",
  );
  assert.ok(run.mouse.indexOf(wheels[1]) < run.mouse.findIndex(({ type }) => type === "mouseMoved"));
  assert.deepEqual(pointOf(presses(run)[0]), { x: 140, y: 620 });
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.params, { x: 140, y: 2020 }, "document coordinates (I4)");
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded"), []);
});

test("after 10 wheel steps that do not bring the node into view, DOM.scrollIntoViewIfNeeded scrolls it", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = [100, 2000, 80, 40];
  const run = await bootAct(t, page, { page: { wheel: false } });
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(run.mouse.filter(({ type }) => type === "mouseWheel").length, 10);
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  assert.deepEqual(pointOf(presses(run)[0]), { x: 140, y: 350 });
});

test("a center still outside the viewport after the scroll gives bad_args, and no click", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = [100, 2000, 80, 40];
  page.docs.top.docHeight = 700; // Nothing scrolls.
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "e1 is not visible.",
    fix: "e1 is not visible. Call read_page again.",
    source: "builtin",
  });
  assert.deepEqual(presses(run), []);
  assert.deepEqual(run.mouse.filter(({ type }) => type === "mouseMoved"), []);
});

// --- The action checks (spec 17.3, Click, item 5, D44)

const ACTION_CHECKS: [string, (page: Page) => void, object][] = [
  [
    "a disabled target",
    (page) => void (page.trees.top = root(node("button", { name: "Press me", backend: 10, props: [prop("disabled", true)] }))),
    { message: "e1 is disabled.", fix: "e1 is disabled. Call wait_for with until ref, then act again." },
  ],
  [
    "a target with an empty box",
    (page) => void (page.docs.top.nodes[1].box = [100, 100, 0, 0]),
    { message: "e1 is not visible.", fix: "e1 is not visible. Call read_page again." },
  ],
  [
    "a target with no layout",
    (page) => void (page.docs.top.nodes[1].box = null),
    { message: "e1 is not visible.", fix: "e1 is not visible. Call read_page again." },
  ],
];

for (const [name, change, error] of ACTION_CHECKS) {
  test(`${name} gives bad_args with the exact fix, and no Input command is sent`, async (t) => {
    const page = basePage();
    change(page);
    const run = await bootAct(t, page);
    await read(run);

    const response = await act(run, "checked", { action: "click", ref: "e1" });

    assert.deepEqual(response.error, { code: "bad_args", ...error, source: "builtin" });
    assert.deepEqual(sent(run, MOUSE), []);
  });
}

test("a node that is gone from the page gives stale_ref", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  run.docs.top.nodes.splice(1, 1);

  const response = await act(run, "gone", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, {
    code: "stale_ref",
    message: "The page changed since this ref was read.",
    fix: "Call read_page again.",
    source: "builtin",
  });
  assert.deepEqual(sent(run, MOUSE), []);
});

// --- Points (spec 17.3, Tool inputs, field rule 2, D42)

test("HOP after a screenshot with a kept s of 0.8, point (400, 200) sends input at CSS (500, 250)", async (t) => {
  const run = await bootAct(t, basePage(), { extra: ["Page.captureScreenshot"] });
  const shot = await call(run, "shot", "screenshot", { max_width: 800 });
  assert.deepEqual([shot.result.result.width, shot.result.result.height], [800, 560]);

  const response = await act(run, "point", { action: "click", point: { x: 400, y: 200 } });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 500, y: 250 },
    { x: 500, y: 250 },
  ]);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.params, { x: 500, y: 250 });
});

test("a point outside the image of the last screenshot gives bad_args, and no Input command is sent", async (t) => {
  const run = await bootAct(t, basePage(), { extra: ["Page.captureScreenshot"] });
  await call(run, "shot", "screenshot", { max_width: 800 });
  const before = sent(run).length;

  const response = await act(run, "outside", { action: "click", point: { x: 800, y: 10 } });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "The point is outside the last screenshot.",
    fix: "Use a point inside the screenshot of 800 by 560 pixels.",
    source: "builtin",
  });
  assert.deepEqual(sent(run).slice(before), [], "refused before focus emulation");
});

test("with no screenshot, a point is in CSS pixels, and one outside the viewport gives bad_args", async (t) => {
  const run = await bootAct(t, basePage());

  const inside = await act(run, "inside", { action: "click", point: { x: 140, y: 120 } });
  const outside = await act(run, "outside", { action: "click", point: { x: 10, y: 700 } });

  assert.equal(inside.ok, true, JSON.stringify(inside.error));
  assert.deepEqual(pointOf(presses(run)[0]), { x: 140, y: 120 });
  assert.deepEqual(outside.error, {
    code: "bad_args",
    message: "The point is outside the viewport.",
    fix: "Use a point inside the viewport of 1000 by 700 CSS pixels.",
    source: "builtin",
  });
  assert.equal(presses(run).length, 2, "only the first act clicked");
});

// --- The quiet wait and the result (spec 17.3, Quiet wait, and Results, item 3)

test("with a changed tree, the result has page_changed true, generation + 1, and the interactive items", async (t) => {
  const page = basePage();
  const run = await bootAct(t, page, {
    page: {
      onMouse: ({ type }) => {
        if (type === "mouseReleased") page.trees.top = root(...buttons("Press me", "Next"), node("heading", { name: "Done" }));
      },
    },
  });
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  validateResult("act", response.result);
  assert.deepEqual(response.result.result, { ok: true, page_changed: true, generation: 2 });
  assert.deepEqual(response.result.page.items, [
    { ref: "e2", role: "button", name: "Press me" },
    { ref: "e3", role: "button", name: "Next" },
    { ref: "e4", role: "heading", name: "Done" },
  ]);
});

test("with no change, the result has only ok, page_changed false, and generation, and the old refs stay valid", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });
  const again = await act(run, "again", { action: "click", ref: "e1" });

  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1 });
  assert.equal("items" in response.result.page, false);
  assert.equal(again.ok, true, "e1 still names the button");
});

test("with more than 20 items in the new generation, the result has 20 items and more_cursor", async (t) => {
  const page = basePage();
  const names = Array.from({ length: 25 }, (_, index) => `B${index + 1}`);
  const run = await bootAct(t, page, {
    page: {
      onMouse: ({ type }) => {
        if (type === "mouseReleased") page.trees.top = root(...buttons(...names));
      },
    },
  });
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  validateResult("act", response.result);
  assert.equal(response.result.page.items.length, 20);
  assert.deepEqual(response.result.page.items.at(-1), { ref: "e21", role: "button", name: "B20" });
  assert.deepEqual(response.result.result, { ok: true, page_changed: true, generation: 2, more_cursor: "g2:20" });
});

test("with quiet_ms 600 and a node count that changes on each read, the act returns 600 ms after its last input", async (t) => {
  const page = basePage();
  let count = 1;
  page.trees.top = () => root(...buttons(...Array.from({ length: count++ }, (_, index) => `B${index}`)));
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1", quiet_ms: 600 });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const release = presses(run).at(-1)!;
  assert.equal(run.clock.now - release.at, 600);
  assert.equal(response.result.result.page_changed, true);
});

// --- A closed tab and a Cancel (UC34, UC36)

async function holdInQuietWait(run: Run, id: string) {
  deliver(run, id, { action: "click", ref: "e1", quiet_ms: 1_500 });
  await flush();
  await advance(run, 200); // The release went at 135 ms, and the wait pauses for 300 ms.
  assert.equal(presses(run).length, 2);
  assert.equal(answered(run, id), false, "the act is in its quiet wait");
}

for (const [name, close] of [
  ["the tab close, then the detach", (run: Run) => {
    run.chrome.closeTab(TAB);
    run.chrome.debugger.closeTarget(TAB);
  }],
  ["the detach, then the tab close", (run: Run) => {
    run.chrome.debugger.closeTarget(TAB);
    run.chrome.closeTab(TAB);
  }],
] as const) {
  test(`a tab removed during the call ends it with unknown_tab in under 100 ms (${name})`, async (t) => {
    const run = await bootAct(t, basePage());
    await read(run);
    await holdInQuietWait(run, "click");

    close(run);
    await flush(); // The fake clock does not move.

    assert.equal(responseTo(run.port, "click").error.code, "unknown_tab");
  });
}

test("a Cancel during the mouse path ends the act with debugger_detached in under 100 ms, and no press goes out", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  await advance(run, 20);
  assert.equal(run.mouse.length, 2, "two moves out");

  run.chrome.debugger.lose(TAB, "canceled_by_user");
  await flush(); // The fake clock does not move.

  assert.equal(responseTo(run.port, "click").error.code, "debugger_detached");
  await advance(run, 300);
  assert.equal(run.mouse.length, 2, "the handler sends no more input");
});

test("a Cancel during the quiet wait ends the act with debugger_detached in under 100 ms", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  await holdInQuietWait(run, "click");

  run.chrome.debugger.lose(TAB, "canceled_by_user");
  await flush(); // The fake clock does not move.

  assert.equal(responseTo(run.port, "click").error.code, "debugger_detached");
});

// --- New tabs and popups (#136; spec 17.3, New tabs, D19, D20, D45). new_tab.test.ts
// has the rule cases with a test act.

// bootOpener boots TAB for the client "hermes", and the release of each click opens a
// tab from TAB with the events of Chrome (fake_chrome.ts openFrom), one for each
// options that `open` gives. `open` runs at the release, so it can name a group that
// the test made after the boot.
async function bootOpener(t: TestContext, open: () => OpenOptions | OpenOptions[]) {
  const opened: number[] = [];
  const onMouse = ({ type }: { type: string }) => {
    if (type !== "mouseReleased") return;
    for (const options of [open()].flat()) opened.push(run.chrome.openFrom(TAB, options));
  };
  const run = await bootAct(t, basePage(), { page: { onMouse } });
  await sayHello(run, "hermes");
  await read(run);
  return { run, opened };
}

// A quiet limit above the 300 ms pause, as the daemon sends (D18), so the wait reads twice.
const CLICK = { action: "click", ref: "e1", quiet_ms: 600 };

test("HOP T22P a click that opens a window.open popup: the popup joins the set and gets a group with the client title in its own popup window, and the act result names it in new_tab", async (t) => {
  const { run, opened } = await bootOpener(t, () => ({ popup: true }));

  const response = await act(run, "click", CLICK);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(opened.length, 1);
  const [popup] = opened;
  validateResult("act", response.result);
  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1, new_tab: popup });
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB, popup] });
  const { groupId, windowId } = run.chrome.tabs.state.get(popup)!;
  assert.equal(run.chrome.windows.list.find(({ id }) => id === windowId)?.type, "popup", "the popup keeps its window");
  assert.deepEqual(run.chrome.tabs.groupCalls, [{ tabIds: popup, createProperties: { windowId } }]);
  const group = run.chrome.tabGroups.groups.get(groupId)!;
  assert.deepEqual([group.title, group.windowId], ["agent · hermes", windowId]);
  assert.deepEqual(run.chrome.storage.session.data.groups, { [CLIENT]: { [windowId]: groupId } });

  // A login popup closes itself, and its group gives no group_lost (D47).
  run.chrome.closeTab(popup, { isWindowClosing: true });
  run.chrome.closeWindow(windowId);
  assert.deepEqual(await lostAfterBatch(run), []);
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB] });
});

test("UC18 a target=_blank tab that Chrome put in the group of the client gets no second tabs.group call, joins the set, and is new_tab", async (t) => {
  let groupId = NO_GROUP;
  const { run, opened } = await bootOpener(t, () => ({ groupId }));
  assert.equal(await run.mods.group.joinGroup(CLIENT, TAB, FIRST_WINDOW), true);
  groupId = run.chrome.tabs.state.get(TAB)!.groupId;
  const groupCalls = run.chrome.tabs.groupCalls.length;

  const response = await act(run, "click", CLICK);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const [tab] = opened;
  assert.equal(response.result.result.new_tab, tab);
  assert.equal(run.chrome.tabs.groupCalls.length, groupCalls, "no tabs.group call for the new tab");
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB, tab] });
  assert.equal(run.chrome.tabs.state.get(tab)!.groupId, groupId);

  // The new tab has its place, so the group_lost of the group names it too (#127).
  run.chrome.closeTab(tab);
  run.chrome.closeTab(TAB);
  run.chrome.debugger.closeTarget(TAB);
  assert.deepEqual(await lostAfterBatch(run), [groupLost([tab, TAB])]);
});

test("an act that opens no tab has no new_tab, and a later act on the tab does not get the tab of an earlier one", async (t) => {
  const { run, opened } = await bootOpener(t, () => ({ popup: true }));
  const first = await act(run, "first", CLICK);
  assert.equal(first.result.result.new_tab, opened[0]);

  const second = await act(run, "second", { ...CLICK, action: "hover" });

  assert.equal(second.ok, true, JSON.stringify(second.error));
  assert.equal("new_tab" in second.result.result, false);
});

test("a tab that is not followed leaves new_tab to the next tab that the act opens", async (t) => {
  const PERSON_TAB = 77;
  const { run, opened } = await bootOpener(t, () => [{ popup: true, source: PERSON_TAB }, { popup: true }]);

  const response = await act(run, "click", CLICK);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const [person, popup] = opened;
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB, popup] });
  assert.equal(response.result.result.new_tab, popup, `not ${person}`);
});
