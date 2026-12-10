// act click, double_click, right_click, and hover (#131; spec 17.3, Order in the
// extension, Click, Quiet wait, and Results, item 3), dialogs with act dialog (#135;
// spec 17.3, Dialogs, and the I2 record), type and key (#133), and scroll, select, and
// drag (#134; spec 17.3, Select and Drag, and spec 18, item 8), and the link_click path
// of navigate, which uses the same click (#137; spec 18, item 9.2), driven by the frames
// that reach the worker, on the fake layout of fake_page.ts. bootWorker mocks
// setTimeout, and `act` moves the fake clock in 5 ms steps until the answer, so the
// mouse path (5 moves over 75 ms, a press, 60 ms, a release) and the quiet wait run on
// it. Each test checks at its end that every command is in the row of its action in
// spec 17.3, CDP.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { buttons, byFrame, FRAME_URL, node, PAGE_URL, prop, root, rootAt, SAME_URL, type SessionTree, setTrees, type Shape, TREE } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  errorsLogged,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  GROUP_REFUSED,
  groupLost,
  lostAfterBatch,
  NO_GROUP,
  type OpenOptions,
  readFixture,
  request,
  responseTo,
  sayHello,
  sayLists,
  stepsAfter,
  tabSets,
  TEST_SITES,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { type Box, type FakeDoc, type FakeNode, fakePage, type PageOptions } from "./fake_page.ts";
import { chromeFailure } from "./support.ts";
import { eventsNamed, holdFirst, LOAD_READS, openPromptPage } from "./fake_chrome.ts";
import { textsOf } from "./fake_dom.ts";
import { answer, askOf, PROTECTED_DECLINED, promptOf, records, SITE_DECLINED, siteGrant } from "./prompt_kit.ts";

const TAB = 12;
const STEP = 5;
const FOCUS = "Emulation.setFocusEmulationEnabled";
const MOUSE = "Input.dispatchMouseEvent";
const AD_URL = "https://example.com/ad";
// The site keys of PAGE_URL, of FRAME_URL, and of AD_URL. TEST_SITES holds all three, so an act
// with the default store runs on each, and a test with its own `sites` leaves one out.
const TOP_SITE = "127.0.0.1:8765";
const FRAME_SITE = "localhost:8766";
const AD_SITE = "example.com";
const SNAPSHOT = "DOMSnapshot.captureSnapshot";
const CLICK_ROW = new Set([
  "DOM.getBoxModel",
  "DOM.getNodeForLocation",
  "DOM.describeNode",
  "DOM.scrollIntoViewIfNeeded",
  "Page.getLayoutMetrics",
  MOUSE,
  TREE,
  SNAPSHOT, // The form read of the protected check (spec 18.1, act click; #255).
  // The commands of each attach, and focus emulation inside an act (spec 17.3, CDP).
  "Page.enable",
  "Target.setAutoAttach",
  FOCUS,
]);
// The stale_ref of a frame session that is gone, or whose URL is not known yet (#264).
const FRAME_GONE = {
  code: "stale_ref",
  message: "The frame of this ref is gone.",
  fix: "Call read_page again.",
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

// bootAct starts a worker that owns TAB on a loopback page with the fake layout. `row`
// is the row of spec 17.3, CDP, of the action (the click row by default), and `extra`
// lists the commands that a test sends besides it. With `clock`, Date is on the fake
// clock too, from 0, as run.clock.now. `sites` is the list site_always (#252); with
// none, bootWorker stores the sites of the M1 and M2.1 tests.
async function bootAct(
  t: TestContext,
  page: Page,
  options: { url?: string; extra?: string[]; page?: PageOptions; row?: Iterable<string>; clock?: boolean; sites?: string[] } = {},
) {
  const sites = options.sites === undefined ? undefined : { always: options.sites };
  const env = await bootWorker(t, { clock: options.clock, sites });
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
    const allowed = new Set([...(options.row ?? CLICK_ROW), ...(options.extra ?? [])]);
    assert.deepEqual(commands(env.chrome).filter((method) => !allowed.has(method)), [], "each command is in the row of the action");
  });
  return run;
}

async function advance(run: Run, ms: number) {
  for (let done = 0; done < ms; done += STEP) {
    run.clock.now += STEP;
    await tick(run, STEP);
  }
}

// One move of the clock, for a time in which no step of the worker waits on a timer.
async function jump(run: Run, ms: number) {
  run.clock.now += ms;
  await tick(run, ms);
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

// The answer to `id`, with the clock moved until it comes.
async function answerOf(run: Run, id: string, limit = 10_000) {
  const start = run.clock.now;
  while (!answered(run, id) && run.clock.now - start < limit) await advance(run, STEP);
  return responseTo(run.port, id);
}

// One act, with the clock moved until it answers.
async function act(run: Run, id: string, args: object, limit = 10_000) {
  deliver(run, id, args);
  await flush();
  return answerOf(run, id, limit);
}

// An out-of-process frame of TAB, with its session, reported by the session `parent`
// (the top session when absent).
async function attachFrame(run: Run, sessionId: string, url: string, parent?: string) {
  await run.mods.cdp.attach(CLIENT, TAB);
  run.chrome.debugger.attachFrame(TAB, sessionId, { url }, parent);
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

test("a hit on another node gives covered with page.cover from the stored tree, after one DOM.scrollIntoViewIfNeeded that does not move the node, and no mouse event is sent", async (t) => {
  const page = basePage();
  page.docs.top.nodes.push({ backend: 20, box: [0, 0, 1000, 700], name: "DIV" });
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("dialog", { name: "Promo", backend: 20 }));
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(response.page, { untrusted: true, cover: { role: "dialog", name: "Promo" } });
  // The scroll-box rule (Click, record item 13): the node is in view, so nothing scrolls,
  // and the second hit test finds the same cover.
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  assert.equal(run.docs.top.scrollY ?? 0, 0);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [
    { x: 140, y: 120 },
    { x: 140, y: 120 },
  ]);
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

// m2/shadow.html (#164, the I3 record): the button "Slotted label" (e2, backend 92) at
// (100, 300), 120 by 30, in the open shadow root (91) of the host <lba-slot> (90). Its
// <slot> (94) holds the text node "Slotted label" (93), a child of the host, so
// DOM.getNodeForLocation at its center gives the host, the parent of the hit text: the
// host comes after the button, so it paints over it in the fake.
function slotPage(): Page {
  const page = basePage();
  page.docs.top.nodes.push(
    { backend: 92, box: [100, 300, 120, 30], name: "BUTTON", attrs: { id: "slot-button" }, kids: [94] },
    { backend: 94, name: "SLOT", slotted: [93] },
    { backend: 93, name: "#text", text: "Slotted label" },
    { backend: 91, name: "#document-fragment", kids: [92] },
    { backend: 90, box: [100, 300, 120, 30], name: "LBA-SLOT", attrs: { id: "slot-host" }, kids: [93], shadow: 91 },
  );
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("button", { name: "Slotted label", backend: 92 }));
  return page;
}

function describes(run: Run) {
  return sent(run, "DOM.describeNode").map(({ params }) => params);
}

// A node of the top document of a page, by its backend id.
function nodeAt(page: Page, backend: number): FakeNode {
  return page.docs.top.nodes.find((entry) => entry.backend === backend)!;
}

test("HOP the slotted button of m2/shadow.html: a hit on the host of its slotted text gives no covered, and the click goes to the center of the button", async (t) => {
  const run = await bootAct(t, slotPage());
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(pointOf(presses(run)[0]), { x: 160, y: 315 });
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [{ x: 160, y: 315 }]);
  assert.deepEqual(
    describes(run),
    [{ backendNodeId: 92, depth: -1, pierce: true }, { backendNodeId: 90, depth: 1 }],
    "the subtree of the target and the hit, whose children come at depth 1; a slotted text node needs no describe",
  );
});

test("a hit on a node inside an element that a <slot> of the target holds gives no covered, after one describe of that element and none of the hit", async (t) => {
  const page = slotPage();
  nodeAt(page, 90).kids = [95];
  nodeAt(page, 94).slotted = [95];
  page.docs.top.nodes.push(
    { backend: 95, name: "SPAN", attrs: { slot: "" }, kids: [96] },
    { backend: 96, box: [120, 305, 80, 20], name: "B" },
  );
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(pointOf(presses(run)[0]), { x: 160, y: 315 });
  assert.deepEqual(describes(run), [
    { backendNodeId: 92, depth: -1, pierce: true },
    { backendNodeId: 95, depth: -1, pierce: true },
  ]);
});

test("a hit on a host whose text a <slot> outside the target holds gives covered, with the host as the cover", async (t) => {
  const page = slotPage();
  // The shadow root holds the button, with an empty <slot>, and a cover <div> (97) whose
  // <slot> (98) holds the text of the host.
  nodeAt(page, 91).kids = [92, 97];
  nodeAt(page, 94).slotted = [];
  page.docs.top.nodes.push({ backend: 97, name: "DIV", kids: [98] }, { backend: 98, name: "SLOT", slotted: [93] });
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e2" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(response.page, { untrusted: true, cover: { role: "lba-slot", name: "" } });
  assert.deepEqual(sent(run, MOUSE), []);
});

// m3/hard/date.html (#466): the field "Start date" (e2), an <input type="date"> (50) at
// (100, 300), 200 by 30, whose user agent shadow root (51) holds a <div> (53) with the parts
// Month (e3, 54), Day (e4, 56), and Year (e5, 58), each a spinbutton. DOM.getNodeForLocation
// gives the host of a hit in a user agent shadow tree, so the INPUT comes after its parts and
// paints over them in the fake. The center of Month is (119, 315).
function datePage(): Page {
  const page = basePage();
  page.docs.top.nodes.push(
    { backend: 54, box: [104, 305, 30, 20], name: "SPAN" },
    { backend: 56, box: [140, 305, 30, 20], name: "SPAN" },
    { backend: 58, box: [176, 305, 50, 20], name: "SPAN" },
    { backend: 53, name: "DIV", kids: [54, 56, 58] },
    { backend: 51, name: "#document-fragment", rootType: "user-agent", kids: [53] },
    { backend: 50, box: [100, 300, 200, 30], name: "INPUT", attrs: { id: "native", type: "date" }, shadow: 51 },
  );
  page.trees.top = root(
    node("button", { name: "Press me", backend: 10 }),
    node("Date", {
      name: "Start date",
      backend: 50,
      kids: [node("spinbutton", { name: "Month", backend: 54 }), node("spinbutton", { name: "Day", backend: 56 }), node("spinbutton", { name: "Year", backend: 58 })],
    }),
  );
  return page;
}

test("HOP UC32 #466 a click on the ref of the month part of a date INPUT, whose hit is the INPUT, gives no covered and presses at the center of the part", async (t) => {
  const run = await bootAct(t, datePage());
  const items = (await read(run)).result.page.items;
  assert.deepEqual(items, [
    { ref: "e1", role: "button", name: "Press me" },
    { ref: "e2", role: "Date", name: "Start date" },
    { ref: "e3", role: "spinbutton", name: "Month" },
    { ref: "e4", role: "spinbutton", name: "Day" },
    { ref: "e5", role: "spinbutton", name: "Year" },
  ]);

  const response = await act(run, "click", { action: "click", ref: "e3" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [{ x: 119, y: 315 }]);
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 119, y: 315 },
    { x: 119, y: 315 },
  ]);
  assert.deepEqual(
    describes(run),
    [
      { backendNodeId: 54, depth: -1, pierce: true },
      { backendNodeId: 50, depth: 1 },
      { backendNodeId: 50, depth: -1, pierce: true },
    ],
    "the subtree of the target, the hit at depth 1 with its user agent root, and the hit with its subtree",
  );
});

// A real cover of a date part still gives covered (spec 17.3, Click, item 2): the INPUT 70
// with its user agent root 71 comes after the field, and the field itself is the hit when its
// type or its root does not match.
function coverInput(page: Page, type: string) {
  page.docs.top.nodes.push(
    { backend: 72, name: "DIV" },
    { backend: 71, name: "#document-fragment", rootType: "user-agent", kids: [72] },
    { backend: 70, box: [100, 300, 200, 30], name: "INPUT", attrs: { type }, shadow: 71 },
  );
}

for (const [name, cover, role, coverName] of [
  ["a <div> over the field", (page: Page) => void page.docs.top.nodes.push({ backend: 70, box: [100, 300, 200, 30], name: "DIV" }), "div", ""],
  ["a text INPUT over the field whose user agent root holds no target", (page: Page) => coverInput(page, "text"), "input", ""],
  ["a date INPUT over the field whose user agent root holds no target", (page: Page) => coverInput(page, "date"), "input", ""],
  ["the field with type text", (page: Page) => void (nodeAt(page, 50).attrs = { id: "native", type: "text" }), "Date", "Start date"],
  ["the field with an open shadow root", (page: Page) => void (nodeAt(page, 51).rootType = "open"), "Date", "Start date"],
] as const) {
  test(`#466 ${name} gives covered for the ref of a date part, and no mouse event goes out`, async (t) => {
    const page = datePage();
    cover(page);
    const run = await bootAct(t, page);
    await read(run);

    const response = await act(run, "covered", { action: "click", ref: "e3" });

    assert.deepEqual(response.error, COVERED);
    assert.deepEqual(response.page, { untrusted: true, cover: { role, name: coverName } });
    assert.deepEqual(run.mouse, []);
  });
}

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

test("a hit on a host with one text node in a <slot> of the target and one in a <slot> of a cover gives covered", async (t) => {
  const page = slotPage();
  // The host holds "Slotted label" (93), which the <slot> of the button holds, and "Ad"
  // (99), which the <slot> (98) of a cover <div> (97) in the same shadow root holds.
  nodeAt(page, 91).kids = [92, 97];
  nodeAt(page, 90).kids = [93, 99];
  page.docs.top.nodes.push(
    { backend: 97, name: "DIV", kids: [98] },
    { backend: 98, name: "SLOT", attrs: { name: "ad" }, slotted: [99] },
    { backend: 99, name: "#text", text: "Ad" },
  );
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e2" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(response.page.cover, { role: "lba-slot", name: "" });
  assert.deepEqual(sent(run, MOUSE), []);
});

// A frame of the top process (#164) at SAME_URL: its <iframe> (backend 75) at (200, 350),
// and in it the button "In same" (76) at (250, 400), 100 by 30. DOM.getBoxModel of a
// node of a same-process frame gives the top viewport (from general knowledge), so its
// fake box is in top coordinates, and the hit test of the top session reaches it. The
// top session answers the tree of the frame for its frameId.
function samePage(frame = rootAt(SAME_URL, node("button", { name: "In same", backend: 76 }))): Page {
  const page = basePage();
  page.docs.top.nodes.push(
    { backend: 75, box: [200, 350, 400, 200], content: [210, 360, 380, 180], name: "IFRAME", frameId: "SAME" },
    { backend: 76, box: [250, 400, 100, 30], name: "BUTTON" },
  );
  const top = root(node("button", { name: "Press me", backend: 10 }), node("Iframe", { backend: 75 }));
  page.trees.top = byFrame(top, { SAME: frame });
  return page;
}

// The Page.frameNavigated of the same-process frame, which puts it in the frame map.
async function sameFrame(run: Run, url = SAME_URL) {
  await run.mods.cdp.attach(CLIENT, TAB);
  run.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "SAME", parentId: "TOP", loaderId: "L2", url }, type: "Navigation" });
  await flush();
}

test("HOP a click on a ref of a same-process frame aims at its box in the top session with no frame offset, and the hit test of the top session reaches it", async (t) => {
  const run = await bootAct(t, samePage());
  await sameFrame(run);
  const items = (await read(run)).result.page.items;
  assert.deepEqual(items[1], { ref: "e2", role: "button", name: "In same", frame: "f1" });

  const response = await act(run, "click", { action: "click", ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(new Set(sent(run, "DOM.getBoxModel").map(({ sessionId, params }) => [sessionId, params.backendNodeId].join())), new Set([",76"]));
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: undefined, params: { x: 300, y: 415 } },
  ]);
  assert.deepEqual(describes(run), [], "no owner and no cover check");
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 300, y: 415 },
    { x: 300, y: 415 },
  ]);
});

// The frame map puts the same-process frame on example.com, so its frame site is example.com
// (D22), and the loopback guard of M2.1 no longer refuses it (#264).
test("a ref in a same-process frame on example.com of a 127.0.0.1 page runs when both sites have a saved answer, and with none for example.com it asks for example.com before any input", async (t) => {
  for (const [sites, runs] of [
    [[TOP_SITE, AD_SITE], true],
    [[TOP_SITE], false],
  ] as const) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await bootAct(t, samePage(), { sites: [...sites] });
      await sameFrame(run, AD_URL);
      await read(run);

      const response = await act(run, "same", { action: "click", ref: "e2" });

      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.equal(presses(run).length, 2);
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
        assert.deepEqual(records(run).map(({ show }) => show), [{ top_site: TOP_SITE }]);
        assert.deepEqual(sent(run, MOUSE), []);
      }
    });
  }
});

// A3 and D22 through act (#264): the same-process frame SAME has no URL in the frame map, or a
// URL with no site key, and its parent MID is a same-process frame on 127.0.0.1:8767, which
// Chrome keeps in the top process because it counts no port in its site (spec 17.4, Site
// permission, item 11 (8)). SAME takes the site of MID, its nearest parent with a network URL.
// MID has no tree of its own, so the read leaves it out (#164). The guard of M2.1 refused each of
// these frames.
const MID_URL = "http://127.0.0.1:8767/m2/frame.html";
const MID_SITE = "127.0.0.1:8767";
const NO_SITE_URLS = ["", "about:blank", "about:srcdoc", "data:text/html,a", "blob:http://127.0.0.1:8767/1"];
const PARENT_CASES = NO_SITE_URLS.flatMap((url) => [
  { url, sites: [TOP_SITE, MID_SITE], runs: true },
  { url, sites: [TOP_SITE], runs: false },
]);

test("A3 D22 an act on a ref in a same-process frame with no URL in the frame map, or at about:blank, about:srcdoc, data:, or blob:, runs when the site of its nearest parent with a network URL has a saved answer, and asks for that site when it has none", async (t) => {
  for (const { url, sites, runs } of PARENT_CASES) {
    await t.test(`${JSON.stringify(url)}, ${runs ? "parent site saved" : "parent site unsaved"}`, async (t) => {
      const run = await bootAct(t, samePage(), { sites });
      await run.mods.cdp.attach(CLIENT, TAB);
      const { emit } = run.chrome.debugger;
      emit(TAB, "Page.frameNavigated", { frame: { id: "MID", parentId: "TOP", loaderId: "L3", url: MID_URL }, type: "Navigation" });
      emit(TAB, "Page.frameNavigated", { frame: { id: "SAME", parentId: "MID", loaderId: "L2", url }, type: "Navigation" });
      await flush();
      assert.equal(run.mods.tabState.frameOf(TAB, "SAME").url, url, "the URL of the frame map");
      assert.equal(run.mods.tabState.frameOf(TAB, "SAME").sessionId, undefined, "a frame of the top process");
      assert.equal((await read(run)).result.page.items[1].name, "In same");

      const response = await act(run, "same", { action: "click", ref: "e2" });

      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.equal(presses(run).length, 2);
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(MID_SITE) });
        assert.deepEqual(records(run).map(({ show }) => show), [{ top_site: TOP_SITE }]);
        assert.deepEqual(sent(run, MOUSE), []);
      }
    });
  }
});

test("an out-of-process frame inside a same-process frame finds its owner in the tree of that frame, and the click goes to the page point", async (t) => {
  // The <iframe> (77) of s1 at FRAME_URL in the same-process frame, at (220, 370) with its
  // content at (230, 380), and in it the button "Deep" (60) at (20, 30), 100 by 30, so
  // its center is (70, 45) in s1 and (300, 425) on the page.
  const page = samePage(rootAt(SAME_URL, node("Iframe", { backend: 77 })));
  page.docs.top.nodes.push({ backend: 77, box: [220, 370, 300, 150], content: [230, 380, 280, 130], name: "IFRAME", frameId: "S1" });
  page.docs.s1 = { width: 280, height: 130, nodes: [{ backend: 60, box: [20, 30, 100, 30], name: "BUTTON" }] };
  page.trees.s1 = rootAt(FRAME_URL, node("button", { name: "Deep", backend: 60 }));
  const run = await bootAct(t, page);
  await sameFrame(run);
  await attachFrame(run, "s1", FRAME_URL);
  const items = (await read(run)).result.page.items;
  assert.deepEqual(items[1], { ref: "e2", role: "button", name: "Deep", frame: "f1" });

  const response = await act(run, "click", { action: "click", ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(describes(run).slice(0, 2), [{ backendNodeId: 75 }, { backendNodeId: 77 }], "the owner is in the unit of the same-process frame");
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: undefined, params: { x: 300, y: 425 } },
    { sessionId: "s1", params: { x: 70, y: 45 } },
  ]);
  assert.deepEqual(pointOf(presses(run)[0]), { x: 300, y: 425 });
});

// --- No guard (#264): the site permission of the top site and of the frame site decides on a
// page and in a frame that are not on a loopback host (the table "Behavioral equivalence" of
// #264; spec 17.4, Site permission, items 5 and 9)

const EXAMPLE_URL = "https://example.com/";

test("UC53 an act click on https://example.com/ with a saved answer runs, with the commands of the same click on a 127.0.0.1 page in the same order", async (t) => {
  const runs: string[][] = [];
  for (const url of [PAGE_URL, EXAMPLE_URL]) {
    await t.test(url, async (t) => {
      const run = await bootAct(t, basePage(), { url });

      const response = await act(run, "far", { action: "click", point: { x: 140, y: 120 } });

      assert.equal(response.ok, true, JSON.stringify(response.error));
      assert.equal(response.result.page.url, url);
      assert.equal(presses(run).length, 2);
      runs.push(commands(run.chrome));
    });
  }
  assert.deepEqual(runs[1], runs[0], "the same commands in the same order");
});

test("an act click on https://example.com/ with no saved answer asks for example.com before any command, and after a decline gives site_not_allowed with the source user", async (t) => {
  const run = await bootAct(t, basePage(), { url: EXAMPLE_URL, sites: [TOP_SITE] });
  const click = { action: "click", point: { x: 140, y: 120 } };

  const asked = promptOf(await act(run, "far-1", click));
  assert.deepEqual({ ...asked, id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
  assert.deepEqual(sent(run), [], "no command before the answer");
  await answer(run, asked.id, "decline");
  const declined = await act(run, "far-2", click);

  assert.deepEqual(declined.error, SITE_DECLINED);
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

// The sites of the cases of an example.com frame of a 127.0.0.1 page: both saved, or the frame
// site with no answer.
const AD_CASES = [
  [[TOP_SITE, AD_SITE], true],
  [[TOP_SITE], false],
] as const;

test("a ref in an example.com frame of a 127.0.0.1 page runs when both sites have a saved answer, and with none for example.com it asks for the frame site before focus emulation and any input", async (t) => {
  for (const [sites, runs] of AD_CASES) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await bootAct(t, adPage(), { sites: [...sites] });
      await attachFrame(run, "s2", AD_URL);
      assert.equal((await read(run)).result.page.items[1].name, "Ad");

      const response = await act(run, "ad", { action: "click", ref: "e2" });

      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.equal(presses(run).length, 2);
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
        assert.deepEqual(records(run).map(({ show }) => show), [{ top_site: TOP_SITE }]);
        assert.deepEqual(sent(run, MOUSE), []);
        assert.deepEqual(sent(run, FOCUS), [], "the frame site comes before focus emulation");
      }
    });
  }
});

test("a point that hits an example.com frame of a 127.0.0.1 page runs when both sites have a saved answer, and with none for example.com it asks for the frame site before any input", async (t) => {
  for (const [sites, runs] of AD_CASES) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await bootAct(t, adPage(), { sites: [...sites] });
      await attachFrame(run, "s2", AD_URL);

      const response = await act(run, "ad", { action: "click", point: { x: 700, y: 150 } });

      assert.ok(sent(run, "DOM.getNodeForLocation").some(({ sessionId }) => sessionId === "s2"), "the hit test reaches the frame session");
      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.deepEqual(presses(run).map(pointOf), [
          { x: 700, y: 150 },
          { x: 700, y: 150 },
        ]);
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
        assert.deepEqual(sent(run, MOUSE), []);
      }
    });
  }
});

// The rule for a frame whose site is not known yet (#264, unknownFrame of act.ts): framePage with
// s1 attached as in the live run of #201, before its first navigation committed, so its URL in the
// frame map is "" until a Target.targetInfoChanged. The frame is in another process, so A3 does
// not hold for it.
test("an act on a ref in a frame session whose URL is still empty gives stale_ref with the frame text before focus emulation, and sends no Input command", async (t) => {
  const run = await bootAct(t, framePage(), { sites: [TOP_SITE, FRAME_SITE] });
  await attachFrame(run, "s1", "");
  assert.equal(run.mods.tabState.frameOf(TAB, "S1").url, "");
  assert.equal((await read(run)).result.page.items[1].name, "In frame");

  const response = await act(run, "frame", { action: "click", ref: "e2" });

  assert.deepEqual(response.error, FRAME_GONE);
  assert.deepEqual(sent(run, FOCUS), []);
  assert.deepEqual(sent(run).filter(({ method }) => method.startsWith("Input.")), []);
  assert.deepEqual(records(run), [], "no site prompt for the parent of the frame");
});

test("a point that hits a frame session whose URL is still empty gives stale_ref with the frame text, and sends no Input command", async (t) => {
  const run = await bootAct(t, framePage(), { sites: [TOP_SITE, FRAME_SITE] });
  await attachFrame(run, "s1", "");

  const response = await act(run, "frame", { action: "click", point: { x: 310, y: 265 } });

  assert.deepEqual(response.error, FRAME_GONE);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.sessionId, "s1");
  assert.deepEqual(sent(run).filter(({ method }) => method.startsWith("Input.")), []);
});

// --- The site permission (spec 17.4, Site permission, items 2 and 5; D22, A2, A3, R6)

const LANDED_URL = "http://localhost:8765/m22/plain-b.html";
const LANDED_SITE = "localhost:8765";

const allowOnce = (run: Run, id: string) => answer(run, id, "allow", { choice: "once" });

// A read_page, with the clock moved until it answers: an ask hashes its call off the loop.
function readAsk(run: Run, id: string) {
  run.port.deliver(request(id, "read_page", { tab_id: TAB, filter: "all" }));
  return answerOf(run, id);
}

test("HOP an act on a ref in a frame of another loopback site asks for the top site, then for the frame site with top_site, and the third send sends its input", async (t) => {
  const run = await bootAct(t, framePage(), { sites: [] });
  await sayHello(run, "hermes");
  await attachFrame(run, "s1", FRAME_URL);
  await allowOnce(run, promptOf(await readAsk(run, "read-ask")).id);
  assert.equal((await read(run)).result.page.items[1].name, "In frame");
  const click = { action: "click", ref: "e2" };

  const top = promptOf(await act(run, "click-1", click));
  assert.equal(top.site, TOP_SITE);
  await allowOnce(run, top.id);
  const frame = promptOf(await act(run, "click-2", click));
  assert.equal(frame.site, FRAME_SITE);
  assert.deepEqual(records(run).map(({ show }) => show), [{ top_site: TOP_SITE }]);
  assert.deepEqual(sent(run, MOUSE), [], "no input before the answers");
  const window = await openPromptPage(run);
  assert.equal(textsOf(window.doc.body)[1], `Allow hermes to use ${FRAME_SITE} in a frame of ${TOP_SITE}?`, "P3");
  await allowOnce(run, frame.id);

  const ran = await act(run, "click-3", click);
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, siteGrant(FRAME_SITE));
  assert.equal(presses(run).length, 2);
  assert.deepEqual(run.chrome.storage.session.data.grants, undefined, "the response ends both grants");

  assert.equal(promptOf(await act(run, "click-4", click)).site, TOP_SITE, "a fourth identical request asks again");
  assert.equal(presses(run).length, 2);
});

test("an act on a ref in a frame of another loopback site with an answer for the top site only asks for the frame site, and with both answers it runs", async (t) => {
  const run = await bootAct(t, framePage(), { sites: [TOP_SITE] });
  await attachFrame(run, "s1", FRAME_URL);
  await read(run);

  const frame = promptOf(await act(run, "click-1", { action: "click", ref: "e2" }));
  assert.equal(frame.site, FRAME_SITE);
  assert.deepEqual(sent(run, MOUSE), []);

  await run.mods.permStore.saveSite(FRAME_SITE, "always");
  const ran = await act(run, "click-2", { action: "click", ref: "e2" });
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.equal("grant" in ran, false);
  assert.equal(presses(run).length, 2);
});

test("a point that hits a frame of another loopback site asks for the frame site before any input", async (t) => {
  const run = await bootAct(t, framePage(), { sites: [TOP_SITE] });
  await attachFrame(run, "s1", FRAME_URL);

  const frame = promptOf(await act(run, "point", { action: "click", point: { x: 310, y: 265 } }));

  assert.equal(frame.site, FRAME_SITE);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.sessionId, "s1");
  assert.deepEqual(sent(run, MOUSE), []);
});

test("a point on a node of a same-process frame on another site key asks for that frame site, from the frame that the hit test names", async (t) => {
  // 127.0.0.1 on another port is the same Chrome site, so the frame is in the top process.
  const page = samePage();
  nodeAt(page, 76).inFrame = "SAME";
  const run = await bootAct(t, page, { sites: [TOP_SITE] });
  await sameFrame(run, "http://127.0.0.1:8767/m2/frame_inner.html");

  const asked = promptOf(await act(run, "point-1", { action: "click", point: { x: 300, y: 415 } }));
  assert.equal(asked.site, "127.0.0.1:8767");
  assert.deepEqual(sent(run, MOUSE), []);

  await run.mods.permStore.saveSite("127.0.0.1:8767", "always");
  assert.equal((await act(run, "point-2", { action: "click", point: { x: 300, y: 415 } })).ok, true);
  assert.equal(presses(run).length, 2);
});

test("a read needs the top site only: read_page lists the items of a frame whose site has no answer", async (t) => {
  const run = await bootAct(t, framePage(), { sites: [TOP_SITE] });
  await attachFrame(run, "s1", FRAME_URL);
  assert.deepEqual((await read(run)).result.page.items[1], { ref: "e2", role: "button", name: "In frame", frame: "f1" });
});

test("A3 siteOfFrame gives a frame with no URL, about:srcdoc, about:blank, data:, or blob: the site of its nearest parent with a network URL, and frameSite asks only for a frame site that is not the top site", async (t) => {
  const run = await bootAct(t, basePage(), { sites: [] });
  await run.mods.cdp.attach(CLIENT, TAB);
  const { frames } = run.mods.tabState.stateOf(TAB);
  frames.set("TOP", { url: PAGE_URL });
  frames.set("NET", { url: FRAME_URL, parentId: "TOP", sessionId: "s1" });
  frames.set("EMPTY", { url: "", parentId: "NET" });
  frames.set("BLANK", { url: "about:blank", parentId: "EMPTY" });
  frames.set("DATA", { url: "data:text/html,a", parentId: "NET" });
  frames.set("SRCDOC", { url: "about:srcdoc", parentId: "TOP" });
  frames.set("BLOB", { url: "blob:http://127.0.0.1:8765/1", parentId: "TOP" });
  const { siteOfFrame, frameSite } = run.mods.site;

  for (const id of ["NET", "EMPTY", "BLANK", "DATA"]) assert.equal(siteOfFrame(TAB, id), FRAME_SITE, id);
  for (const id of ["TOP", "SRCDOC", "BLOB"]) assert.equal(siteOfFrame(TAB, id), TOP_SITE, id);
  assert.equal(siteOfFrame(TAB, "GONE"), null, "a frame that is not in the map");

  assert.deepEqual(await frameSite(TAB, "EMPTY"), { ask: askOf("site", FRAME_SITE, { show: { top_site: TOP_SITE } }) });
  assert.equal(await frameSite(TAB, "SRCDOC"), null, "an about:srcdoc frame asks for no site of its own");
  assert.equal(await frameSite(TAB, "GONE"), null);
  await run.mods.permStore.saveSite(FRAME_SITE, "session");
  assert.equal(await frameSite(TAB, "BLANK"), null, "a saved answer for the frame site");
});

// R6: the act lands on another site. The click changes the tree, and the tab is then on
// LANDED_URL, with 25 buttons.
function landOnClick(page: Page, run: () => Run) {
  return {
    onMouse: ({ type }: { type: string }) => {
      if (type !== "mouseReleased") return;
      page.trees.top = rootAt(LANDED_URL, ...buttons(...Array.from({ length: 25 }, (_, index) => `B${index + 1}`)));
      const tab = run().chrome.tabs.state.get(TAB)!;
      run().chrome.tabs.state.set(TAB, { ...tab, url: LANDED_URL, title: "LBA plain b" });
    },
  };
}

test("R6 a click on a 127.0.0.1 page that lands on localhost with no answer gives page_changed and the URL and title of the new page, with no items and no more_cursor, and the next read asks for that site", async (t) => {
  const page = basePage();
  let run: Run;
  run = await bootAct(t, page, { sites: [TOP_SITE], page: landOnClick(page, () => run) });
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  validateResult("act", response.result);
  assert.deepEqual(response.result.page, { untrusted: true, url: LANDED_URL, title: "LBA plain b" });
  assert.deepEqual(response.result.result, { ok: true, page_changed: true, generation: 2 });
  const next = promptOf(await readAsk(run, "read-next"));
  assert.equal(next.site, LANDED_SITE);
});

test("R6 with a saved answer for the site where it lands, the same click returns its items and more_cursor", async (t) => {
  const page = basePage();
  let run: Run;
  run = await bootAct(t, page, { sites: [TOP_SITE, LANDED_SITE], page: landOnClick(page, () => run) });
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.result.page.url, LANDED_URL);
  assert.equal(response.result.page.items.length, 20);
  assert.equal(response.result.result.more_cursor, "g2:20");
});

test("R6 an act that used a once grant for the site where it lands returns its items, and an act with page_changed false is not changed", async (t) => {
  const page = basePage();
  const run = await bootAct(t, page, {
    sites: [],
    page: {
      onMouse: ({ type }) => {
        if (type === "mouseReleased") page.trees.top = root(...buttons("Press me", "Next"));
      },
    },
  });
  const point = { action: "click", point: { x: 140, y: 120 } };
  await allowOnce(run, promptOf(await act(run, "click-1", point)).id);

  const changed = await act(run, "click-2", point);
  assert.deepEqual(changed.result.page.items, [
    { ref: "e1", role: "button", name: "Press me" },
    { ref: "e2", role: "button", name: "Next" },
  ]);
  assert.equal(changed.grant.site, TOP_SITE);

  await allowOnce(run, promptOf(await act(run, "click-3", point)).id);
  const same = await act(run, "click-4", point);
  assert.deepEqual(same.result.result, { ok: true, page_changed: false, generation: 1 });
  assert.equal("items" in same.result.page, false);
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

test("a stale ref gives stale_ref before focus emulation, and an action that the extension does not have has no handler", async (t) => {
  const run = await bootAct(t, basePage());

  const stale = await act(run, "stale", { action: "click", ref: "e9" });
  const pasted = await act(run, "paste", { action: "paste", ref: "e1" });

  assert.equal(stale.error.code, "stale_ref");
  assert.deepEqual(sent(run), []);
  assert.deepEqual(pasted.error, {
    code: "cdp_error",
    message: 'no handler for act action "paste"',
    fix: "Use act with click, double_click, right_click, hover, type, type_secret, key, scroll, select, drag, or dialog.",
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

// --- A scroll box that clips the target (spec 17.3, Click, record item 13, #180)

// The button e1 at the end of a scroll box, as #box-end of m2/offscreen.html: the box
// (backend 40) at (8, 8), 302 by 152, holds 1000 px, then the button at (9, 1009), 80 by
// 40, so its center (49, 1029) is under the viewport and out of the box. The wheel step
// brings the center into the viewport, where the page under the box is. The fallback
// scrolls the box as far as it goes, 889 px (the bottom of the button, 1049, less the
// bottom of the box, 160), and the page back to 0, so the center is then (49, 140).
function boxPage(page = basePage()): Page {
  const [, button, span] = page.docs.top.nodes;
  button.box = [9, 1009, 80, 40];
  span.box = [13, 1013, 20, 20];
  return clipIn(page, 40, button, span);
}

// The scroll box `backend` at (8, 8), 302 by 152, clips `nodes`. It goes before them in
// the node list, so they paint over it.
function clipIn(page: Page, backend: number, ...nodes: FakeNode[]): Page {
  for (const clipped of nodes) clipped.scroller = backend;
  page.docs.top.nodes.splice(1, 0, { backend, box: [8, 8, 302, 152], name: "DIV" });
  return page;
}

test("UC10 a click on a ref that a scroll box clips, as #box-end, runs DOM.scrollIntoViewIfNeeded after the hit test misses, and clicks the new center with no covered", async (t) => {
  const run = await bootAct(t, boxPage());
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(wheels(run), [[49, 699, 0, 679]], "the wheel step brought the center into the viewport");
  assert.deepEqual(
    sent(run, "DOM.getNodeForLocation").map(({ params }) => params),
    [
      { x: 49, y: 1029 },
      { x: 49, y: 140 },
    ],
    "a miss on the page under the box, then the button at its new place",
  );
  const methods = sent(run).map(({ method }) => method);
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  assert.ok(methods.indexOf("DOM.scrollIntoViewIfNeeded") > methods.indexOf("DOM.getNodeForLocation"), "after the first hit test");
  assert.equal(run.docs.top.nodes[1].scrollTop, 889, "the scroll box scrolled");
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 49, y: 140 },
    { x: 49, y: 140 },
  ]);
  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1 }, "no method");
});

test("UC10 hover on a ref that a scroll box clips gets the same rule: the moves end at the new center, and no press goes out", async (t) => {
  const run = await bootAct(t, boxPage());
  await read(run);

  const response = await act(run, "hover", { action: "hover", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  const moves = run.mouse.filter(({ type }) => type === "mouseMoved");
  assert.equal(moves.length, 5);
  assert.deepEqual(pointOf(moves.at(-1)!), { x: 49, y: 140 });
  assert.deepEqual(presses(run), []);
});

test("a ref that a scroll box clips and whose new place is under a cover gives covered with that cover, and no mouse event but the wheel", async (t) => {
  const page = boxPage();
  page.docs.top.nodes.push({ backend: 20, box: [0, 0, 1000, 200], name: "DIV" }); // Over the box at scroll 0.
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("banner", { name: "Cookies", backend: 20 }));
  const run = await bootAct(t, page);
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(response.page, { untrusted: true, cover: { role: "banner", name: "Cookies" } });
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.params, { x: 49, y: 140 }, "the hit test of the new place");
  assert.deepEqual(run.mouse.map(({ type }) => type), ["mouseWheel"]);
});

test("a hit on another node after the fallback of the 10 wheel steps gives covered at once, with no second DOM.scrollIntoViewIfNeeded", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = [100, 2000, 80, 40];
  page.docs.top.nodes[2].box = [104, 2004, 20, 20];
  page.docs.top.nodes.push({ backend: 20, box: [0, 1900, 1000, 300], name: "DIV" }); // Over the button.
  const run = await bootAct(t, page, { page: { wheel: false } });
  await read(run);

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, COVERED);
  assert.equal(wheels(run).length, 10);
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [{ x: 140, y: 2020 }]);
  assert.deepEqual(presses(run), []);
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

// --- Dialogs (spec 17.3, Dialogs, D5 to D7, and the I2 record)

const HANDLE = "Page.handleJavaScriptDialog";
const NO_DIALOG = {
  code: "bad_args",
  message: "No dialog is open.",
  fix: "No dialog is open. Call read_page.",
  source: "builtin",
};

type Dialogs = {
  open(type: string, message: string, defaultPrompt?: string): void;
  release(): void; // The held mouseReleased replies come.
};

// JavaScript dialogs as in the I2 record: while a dialog is open, the tree reads and
// focus emulation get no answer, and Page.handleJavaScriptDialog closes it and reports
// Page.javascriptDialogClosed, or fails as Chrome does when no dialog shows. With
// `holdRelease`, each mouseReleased reply waits for `release`, as the reply of the
// input that opens a dialog waits until the dialog closes.
function dialogs(run: Run, { holdRelease = false } = {}): Dialogs {
  const { results } = run.chrome.debugger;
  let shown = false;
  const closes: (() => void)[] = [];
  const releases: (() => void)[] = [];
  const blockWhileShown = (method: string) => {
    const base = results.get(method) as any;
    results.set(method, async (target: any, params: any) => {
      if (shown) await new Promise<void>((resolve) => closes.push(resolve));
      return typeof base === "function" ? base(target, params) : base;
    });
  };
  blockWhileShown(TREE);
  blockWhileShown(FOCUS);
  if (holdRelease) {
    const base = results.get(MOUSE) as any;
    results.set(MOUSE, async (target: any, params: any) => {
      const reply = base(target, params);
      if (params.type === "mouseReleased") await new Promise<void>((resolve) => releases.push(resolve));
      return reply;
    });
  }
  results.set(HANDLE, (_target: any, params: any) => {
    if (!shown) throw chromeFailure("No dialog is showing", "json");
    shown = false;
    run.chrome.debugger.emit(TAB, "Page.javascriptDialogClosed", { result: params.accept, userInput: params.promptText ?? "" });
    for (const resolve of closes.splice(0)) resolve();
    return {};
  });
  return {
    open(type, message, defaultPrompt = "") {
      shown = true;
      const params = { url: PAGE_URL, message, type, hasBrowserHandler: false, defaultPrompt };
      run.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", params);
    },
    release() {
      for (const resolve of releases.splice(0)) resolve();
    },
  };
}

// A click whose release is out, with the clock at the release.
async function clickToRelease(run: Run, id: string, args: object = {}) {
  deliver(run, id, { action: "click", ref: "e1", ...args });
  await flush();
  while (presses(run).length < 2) await advance(run, STEP);
  return presses(run)[1];
}

test("HOP act dialog answers the prompt of a click: Page.handleJavaScriptDialog with accept and promptText and no Emulation command, then the kept release reply, then read_page works again", async (t) => {
  const run = await bootAct(t, basePage(), { extra: [HANDLE] });
  const dialog = dialogs(run, { holdRelease: true });
  await read(run);
  await clickToRelease(run, "click");
  dialog.open("prompt", "Your name?", "ada");
  await flush();
  const click = responseTo(run.port, "click");
  assert.equal(click.result.result.dialog, "prompt");
  assert.deepEqual(click.result.page.dialog, { message: "Your name?", default_prompt: "ada" });
  const before = sent(run).length;

  deliver(run, "answer", { action: "dialog", accept: true, text: "ok" });
  await flush();
  assert.deepEqual(sent(run, HANDLE).map(({ params }) => params), [{ accept: true, promptText: "ok" }]);
  assert.equal(run.mods.dialog.dialogOf(TAB), null, "the dialog state is clear");
  await advance(run, 100);
  assert.equal(answered(run, "answer"), false, "act dialog waits for the release reply of the click");

  dialog.release();
  const answer = await answerOf(run, "answer");

  validateResult("act", answer.result);
  assert.deepEqual(answer.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PAGE_URL, title: "LBA click" },
    result: { ok: true, page_changed: false, generation: 1 },
  });
  const methods = sent(run).slice(before).map(({ method }) => method);
  assert.deepEqual(methods, [HANDLE, TREE], "the answer and the quiet wait, and no Emulation command");
  await read(run);
});

test("a click whose mouseReleased reply never comes returns with dialog confirm when the confirm opens 50 ms later, in under 100 ms", async (t) => {
  const run = await bootAct(t, basePage());
  const dialog = dialogs(run, { holdRelease: true });
  await read(run);
  const release = await clickToRelease(run, "click");
  await advance(run, 50);
  assert.equal(answered(run, "click"), false, "the release reply waits");

  dialog.open("confirm", "Delete the file?");
  await flush(); // The fake clock does not move.

  assert.equal(run.clock.now - release.at, 50);
  const response = responseTo(run.port, "click");
  validateResult("act", response.result);
  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PAGE_URL, title: "LBA click", dialog: { message: "Delete the file?" } },
    result: { ok: true, page_changed: false, generation: 1, dialog: "confirm" },
  });
  assert.deepEqual(
    sent(run, FOCUS).map(({ params }) => params.enabled),
    [true, false],
    "the off command went out, and its reply, which the dialog holds, is not awaited",
  );
});

test("a dialog after the second of the 5 moves ends the act at once, and no mousePressed goes out", async (t) => {
  const run = await bootAct(t, basePage());
  const dialog = dialogs(run);
  await read(run);
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  await advance(run, 20);
  assert.equal(run.mouse.length, 2, "two moves out");

  dialog.open("alert", "Hi");
  await flush(); // The fake clock does not move.

  const response = responseTo(run.port, "click");
  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1, dialog: "alert" });
  await advance(run, 300);
  assert.deepEqual(run.mouse.map(({ type }) => type), ["mouseMoved", "mouseMoved"], "the action sends no more input");
});

test("an alert 500 ms after the click, in the quiet wait, returns the act with dialog alert", async (t) => {
  const page = basePage();
  let count = 1;
  page.trees.top = () => root(...buttons(...Array.from({ length: count++ }, (_, index) => `B${index}`)));
  const run = await bootAct(t, page);
  const dialog = dialogs(run);
  await read(run);
  deliver(run, "click", { action: "click", ref: "e1", quiet_ms: 1_500 });
  await flush();
  await advance(run, 500);
  assert.equal(presses(run).length, 2);
  assert.equal(answered(run, "click"), false, "the act is in its quiet wait");

  dialog.open("alert", "Saved");
  await flush(); // The fake clock does not move.

  const response = responseTo(run.port, "click");
  validateResult("act", response.result);
  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1, dialog: "alert" });
  assert.deepEqual(response.result.page.dialog, { message: "Saved" });
});

test("a dialog in the pause after the press ends the act, no release goes out, and the button stays down for Stop", async (t) => {
  const run = await bootAct(t, basePage());
  const dialog = dialogs(run);
  await read(run);
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  while (presses(run).length < 1) await advance(run, STEP);

  dialog.open("alert", "Hi"); // As from a timer that the mousedown handler set.
  await flush();

  assert.equal(responseTo(run.port, "click").result.result.dialog, "alert");
  await advance(run, 100);
  assert.deepEqual(presses(run).map(({ type }) => type), ["mousePressed"], "no release goes out");
  assert.deepEqual(run.mods.input.buttonsDown(TAB), ["left"], "the button that went down stays down for Stop (#138)");
});

test("a dialog that opens after the dialog check of dispatch returns the act with the dialog, and no focus emulation goes out", async (t) => {
  const run = await bootAct(t, basePage());
  const dialog = dialogs(run);
  await read(run);
  // The read of the top page URL for the steps block and site, the first read since the guard
  // of M2.1 is gone (#264).
  const checks = holdFirst(run.chrome.tabs, "get");
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();

  dialog.open("alert", "Hi");
  await flush();
  assert.equal(answered(run, "click"), false, "the act waits for its checks");
  checks.resolve();
  await flush();

  assert.deepEqual(responseTo(run.port, "click").result.result, { ok: true, page_changed: false, generation: 1, dialog: "alert" });
  assert.deepEqual(sent(run, FOCUS), []);
  assert.deepEqual(run.mouse, []);
});

test("a dialog during the aim of an act ends it at once with the dialog, and no input goes out", async (t) => {
  const run = await bootAct(t, basePage());
  const dialog = dialogs(run);
  await read(run);
  run.chrome.debugger.holdMethods.add("DOM.getBoxModel"); // As while a dialog is open.
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  assert.equal(answered(run, "click"), false);

  dialog.open("alert", "Hi");
  await flush();

  assert.equal(responseTo(run.port, "click").result.result.dialog, "alert");
  assert.deepEqual(run.mouse, []);
});

test("act dialog with accept false and no text sends no promptText, and a dialog in its quiet wait returns that dialog", async (t) => {
  const page = basePage();
  let count = 1;
  page.trees.top = () => root(...buttons(...Array.from({ length: count++ }, (_, index) => `B${index}`)));
  const run = await bootAct(t, page, { extra: [HANDLE] });
  const dialog = dialogs(run);
  await read(run);
  dialog.open("confirm", "Leave?"); // As from a timer of the page.
  await flush();

  deliver(run, "answer", { action: "dialog", accept: false, quiet_ms: 1_500 });
  await flush();
  await advance(run, 400);
  assert.equal(answered(run, "answer"), false, "act dialog is in its quiet wait");
  dialog.open("alert", "Next");
  await flush();

  assert.deepEqual(sent(run, HANDLE).map(({ params }) => params), [{ accept: false }]);
  const answer = responseTo(run.port, "answer");
  validateResult("act", answer.result);
  assert.equal(answer.result.result.dialog, "alert");
  assert.deepEqual(answer.result.page.dialog, { message: "Next" });
  assert.deepEqual(sent(run, FOCUS), [], "act dialog sends no Emulation command");
});

test("a dialog that the person answers: Page.javascriptDialogClosed clears the state, and read_page works again", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  const opening = { url: PAGE_URL, message: "Hi", type: "alert", hasBrowserHandler: false };
  run.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", opening);
  await flush();

  const blocked = await call(run, "blocked", "read_page", { filter: "all" });
  assert.deepEqual(blocked.error, {
    code: "dialog_open",
    message: `A alert dialog is open on tab ${TAB}.`,
    fix: "Call act with action dialog.",
    source: "builtin",
  });
  assert.deepEqual(blocked.page, { untrusted: true, dialog: { type: "alert", message: "Hi" } });

  run.chrome.debugger.emit(TAB, "Page.javascriptDialogClosed", { result: true, userInput: "" });
  await flush();

  assert.equal(run.mods.dialog.dialogOf(TAB), null);
  assert.equal((await call(run, "again", "read_page", { filter: "all" })).ok, true);
});

test("act dialog with no open dialog gives bad_args with the exact fix, and Chrome's No dialog is showing gives the same and clears the state", async (t) => {
  const run = await bootAct(t, basePage(), { extra: [HANDLE] });
  dialogs(run);
  await read(run);

  const none = await act(run, "none", { action: "dialog", accept: true });

  assert.deepEqual(none.error, NO_DIALOG);
  assert.deepEqual(sent(run, HANDLE), [], "no command with no dialog");

  // A dialog that closed before the answer reached Chrome, as one the person answered.
  const opening = { url: PAGE_URL, message: "Hi", type: "alert", hasBrowserHandler: false };
  run.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", opening);
  await flush();
  const late = await act(run, "late", { action: "dialog", accept: true });

  assert.deepEqual(late.error, NO_DIALOG);
  assert.equal(sent(run, HANDLE).length, 1);
  assert.equal(run.mods.dialog.dialogOf(TAB), null, "the state clears");
  assert.equal((await call(run, "again", "read_page", { filter: "all" })).ok, true);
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

// --- A Stop during a press (#138; spec 17.3, Stop, item 2, D16, UC34). The shortcut
// calls stop() (stop.test.ts has the three controls). The Stop during a drag is with
// the drag tests of #134.

// An act click with its button down: the press went at 75 ms, the release goes at 135.
async function pressed(run: Run) {
  await read(run);
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  await advance(run, 80);
  assert.deepEqual(run.mods.input.buttonsDown(TAB), ["left"], "pressed");
  return run.chrome.debugger.log.length;
}

test("UC34 a Stop during a press sends mouseReleased at the pointer before the detach, the act ends with stopped, and no second release goes out", async (t) => {
  const run = await bootAct(t, basePage());
  const from = await pressed(run);

  run.chrome.commands.press();
  await flush(); // The fake clock does not move.

  assert.equal(responseTo(run.port, "click").error.code, "stopped");
  assert.deepEqual(stepsAfter(run, from), [MOUSE, FOCUS, "detach"], "the release, the focus off of the end, the detach");
  const release = run.mouse.at(-1)!;
  assert.deepEqual(
    [release.type, release.button, release.buttons, pointOf(release)],
    ["mouseReleased", "left", 0, { x: 140, y: 120 }],
  );
  assert.equal(run.chrome.debugger.attached.size, 0);
  assert.deepEqual(run.mods.input.buttonsDown(TAB), []);
  await advance(run, 200);
  assert.deepEqual(presses(run).map(({ type }) => type), ["mousePressed", "mouseReleased"], "the handler sends no second release");
});

test("a Stop with no button down sends no release and no Input.cancelDragging", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  await holdInQuietWait(run, "click");
  const from = run.chrome.debugger.log.length;

  run.chrome.commands.press();
  await flush();

  assert.equal(responseTo(run.port, "click").error.code, "stopped");
  assert.deepEqual(stepsAfter(run, from), [FOCUS, "detach"]);
});

test("a Stop in the pause before the press leaves no button down for the next act after Resume", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  await advance(run, 65); // The last move went at 60 ms, and the press goes at 75.
  assert.equal(presses(run).length, 0);

  run.chrome.commands.press();
  await flush();
  await advance(run, 100); // The ended handler reaches its press.

  assert.equal(responseTo(run.port, "click").error.code, "stopped");
  assert.equal(presses(run).length, 0, "no press goes out");
  assert.deepEqual(run.mods.input.buttonsDown(TAB), [], "an ended press holds no button");
  run.chrome.contextMenus.click(); // Resume.
  await flush();
  const [{ ref }] = (await read(run)).result.page.items; // The detach dropped the refs.
  const moves = run.mouse.length;
  const again = await act(run, "again", { action: "click", ref });
  assert.equal(again.ok, true, JSON.stringify(again.error));
  assert.deepEqual(
    run.mouse.slice(moves).filter(({ type }) => type === "mouseMoved").map(({ buttons }) => buttons),
    [0, 0, 0, 0, 0],
    "the moves of the next act hold no button",
  );
});

test("a Stop after a press that opened a dialog still releases the button before the detach", async (t) => {
  const run = await bootAct(t, basePage());
  const dialog = dialogs(run);
  await read(run);
  const { results } = run.chrome.debugger;
  const base = results.get(MOUSE) as any;
  results.set(MOUSE, async (target: any, params: any) => {
    const reply = base(target, params);
    if (params.type !== "mousePressed") return reply;
    dialog.open("alert", "Hi"); // The mousedown handler opens it, and Chrome holds the press reply (I2).
    return new Promise(() => {});
  });
  deliver(run, "click", { action: "click", ref: "e1" });
  await flush();
  await advance(run, 80);
  assert.equal(responseTo(run.port, "click").result.result.dialog, "alert");
  assert.deepEqual(run.mods.input.buttonsDown(TAB), ["left"], "the press went out, so the button is down");
  const from = run.chrome.debugger.log.length;

  run.chrome.commands.press();
  await flush();

  const steps = run.chrome.debugger.log.slice(from);
  const release = steps.findIndex((entry) => entry.method === MOUSE && entry.params.type === "mouseReleased");
  assert.ok(release !== -1 && release < steps.findIndex((entry) => entry.op === "detach"), JSON.stringify(steps));
  assert.deepEqual(run.mods.input.buttonsDown(TAB), []);
});

test("a release with no reply, as during a dialog (I2), holds the detach for at most 500 ms, the act still ends with stopped at once, and the refused release of the handler leaves the button up", async (t) => {
  const run = await bootAct(t, basePage());
  await pressed(run);
  run.chrome.debugger.holdMethods.add(MOUSE);
  const { PRESS_MS, buttonsDown } = run.mods.input;

  run.chrome.commands.press();
  await flush();

  assert.equal(responseTo(run.port, "click").error.code, "stopped");
  assert.equal(run.chrome.debugger.attached.size, 1, "the detach waits for the release");
  await tick(run, PRESS_MS); // The ended handler reaches its release, and the session refuses it.
  assert.deepEqual(buttonsDown(TAB), [], "the button that Stop released does not come back");
  await tick(run, run.mods.stop.RELEASE_LIMIT_MS - PRESS_MS - 1);
  assert.equal(run.chrome.debugger.attached.size, 1);
  await tick(run, 1);
  assert.equal(run.chrome.debugger.attached.size, 0);
});

// An act click that the limit ends in the pause after its press: the page answers the
// press 30 ms before the limit, so the release would go 30 ms past it. Chrome refuses
// each later press.
async function limitInPressPause(run: Run) {
  const { results } = run.chrome.debugger;
  const base = results.get(MOUSE) as any;
  let answerPress = () => {};
  let pressCount = 0;
  results.set(MOUSE, (target: any, params: any) => {
    if (params.type !== "mousePressed") return base(target, params);
    if (pressCount++ > 0) throw new Error("Input refused");
    const reply = base(target, params);
    return new Promise((resolve) => {
      answerPress = () => resolve(reply);
    });
  });
  await pressed(run); // The clock is at 80 ms.
  await tick(run, run.mods.dispatch.CALL_LIMIT_MS - 80 - 30);
  answerPress();
  await flush();
  await advance(run, 100);
  assert.equal(responseTo(run.port, "click").error.code, "timeout");
}

test("UC34 the limit in the pause after the press ends the click with no release, the button stays down, and a later Stop releases it before the detach", async (t) => {
  const run = await bootAct(t, basePage());
  await limitInPressPause(run);

  assert.deepEqual(presses(run).map(({ type }) => type), ["mousePressed"], "the ended call sends no release");
  assert.deepEqual(run.mods.input.buttonsDown(TAB), ["left"], "the button whose release never went out stays down");
  const from = run.chrome.debugger.log.length;

  run.chrome.commands.press();
  await flush();

  assert.deepEqual(stepsAfter(run, from), [MOUSE, "detach"], "the release of Stop, then the detach");
  const release = run.mouse.at(-1)!;
  assert.deepEqual(
    [release.type, release.button, release.buttons, pointOf(release)],
    ["mouseReleased", "left", 0, { x: 140, y: 120 }],
  );
  assert.deepEqual(run.mods.input.buttonsDown(TAB), []);
});

test("UC34 a refused press on a button that is still down leaves it down, so a later Stop releases it", async (t) => {
  const run = await bootAct(t, basePage());
  await limitInPressPause(run);

  const again = await act(run, "again", { action: "click", ref: "e1" });

  assert.equal(again.ok, false);
  assert.deepEqual(run.mods.input.buttonsDown(TAB), ["left"], "the press did not put the button down, so its failure does not lift it");
  run.chrome.commands.press();
  await flush();
  assert.deepEqual(presses(run).map(({ type }) => type), ["mousePressed", "mouseReleased"], "the release of Stop");
  assert.deepEqual(run.mods.input.buttonsDown(TAB), []);
});

test("UC34 a Cancel in the release wait of a Stop still sends its debugger_detached at the flush", async (t) => {
  const run = await bootAct(t, basePage());
  await pressed(run);
  run.chrome.debugger.holdMethods.add(MOUSE);
  run.chrome.commands.press();
  await flush();
  assert.equal(run.chrome.debugger.attached.size, 1, "the detach waits for the release");

  run.chrome.debugger.cancel(); // The person clicks Cancel on the debugger bar.
  await flush(); // The release fails, and the Stop goes on to its detach before the flush.
  assert.equal(run.chrome.contextMenus.items.get("stop-agent")?.title, "Resume agent", "the Stop has ended");
  await tick(run, run.mods.cdp.DETACH_BATCH_MS);

  const detached = run.port.posted.filter((frame) => frame.type === "event" && frame.name === "debugger_detached");
  assert.deepEqual(detached, [
    { v: PROTOCOL_VERSION, type: "event", name: "debugger_detached", client: CLIENT, tab_ids: [TAB], reason: "canceled_by_user" },
  ]);
  assert.deepEqual(run.chrome.debugger.loggedTabs("detach"), [], "Stop found no link to detach");
});

// --- A cancel of the client (#467; spec 17.5, Cancel of a call, UC33).

// The control cancel of `client` for the request `target`.
function cancelFrame(id: string, target: string, client = CLIENT) {
  return { ...readFixture("control_cancel.json"), id, client, args: { id: target } };
}

test("UC33 a cancel of its client ends a click in the pause after its press at once with timeout, after one mouseReleased at the pointer, and the next request of the tab answers with no tick of the limit; a request that waits on the chain releases nothing, and a cancel of another client or with an unknown id ends nothing", async (t) => {
  const run = await bootAct(t, basePage());
  const from = await pressed(run);
  // The fake logs a command in the turn of its send, so the log length at the post of the answer
  // shows what went out before it.
  let logAtAnswer = -1;
  const post = run.port.postMessage.bind(run.port);
  run.port.postMessage = (frame: any) => {
    if (frame.type === "response" && frame.id === "click") logAtAnswer = run.chrome.debugger.log.length;
    post(frame);
  };
  const cancelled = {
    code: "timeout",
    message: "the call was cancelled",
    fix: "Call the tool again if it is still needed.",
    source: "builtin",
  };

  deliver(run, "queued", { action: "click", ref: "e1" }); // It waits on the chain.
  run.port.deliver(cancelFrame("c-other", "click", "777"));
  run.port.deliver(cancelFrame("c-queued", "queued"));
  await flush(); // The fake clock does not move.

  assert.deepEqual(responseTo(run.port, "c-other"), { v: PROTOCOL_VERSION, type: "response", id: "c-other", client: "777", ok: true, result: {} });
  assert.equal(answered(run, "click"), false, "a cancel of another client ends nothing");
  assert.deepEqual(responseTo(run.port, "queued").error, cancelled);
  assert.deepEqual(run.mods.input.buttonsDown(TAB), ["left"], "a request that waits on the chain releases nothing");
  assert.deepEqual(stepsAfter(run, from), []);

  run.port.deliver(cancelFrame("c-click", "click"));
  await flush();

  assert.deepEqual(responseTo(run.port, "click").error, cancelled);
  assert.deepEqual(responseTo(run.port, "c-click"), { v: PROTOCOL_VERSION, type: "response", id: "c-click", client: CLIENT, ok: true, result: {} });
  assert.deepEqual(stepsAfter(run, from), [MOUSE, FOCUS], "the release, then the focus off of the end");
  assert.ok(logAtAnswer > from, "the release went out before the answer");
  const release = run.mouse.at(-1)!;
  assert.deepEqual(
    [release.type, release.button, release.buttons, pointOf(release)],
    ["mouseReleased", "left", 0, { x: 140, y: 120 }],
  );
  assert.deepEqual(run.mods.input.buttonsDown(TAB), []);

  const after = await call(run, "after", "read_page", { filter: "all" }); // The fake clock does not move.
  assert.equal(after.ok, true, JSON.stringify(after.error));

  run.port.deliver(cancelFrame("c-unknown", "nope"));
  await flush();
  assert.deepEqual(responseTo(run.port, "c-unknown").result, {});

  await advance(run, 200); // The ended handler reaches its release, and the session refuses it.
  assert.deepEqual(presses(run).map(({ type }) => type), ["mousePressed", "mouseReleased"], "the handler sends no second release");
  assert.deepEqual(run.mods.input.buttonsDown(TAB), []);
});

// --- New tabs and popups (#136, #202; spec 17.3, New tabs, D19, D20, D45). new_tab.test.ts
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
const PERSON_TAB = 77; // A tab of the person, in no set.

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

// The events of the G1 run (the record of #202, Chrome 158.0.8127.36): the agent tab is
// in the back, so onCreated names the active tab of the person as the opener, and only
// the navigation target names the agent tab.
test("UC18 a target=_blank tab that Chrome put in the group of the client, with the active tab of the person as its opener, gets no second tabs.group call, joins the set, and is new_tab", async (t) => {
  let groupId = NO_GROUP;
  const { run, opened } = await bootOpener(t, () => ({ groupId, opener: PERSON_TAB }));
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
  const { run, opened } = await bootOpener(t, () => [{ popup: true, source: PERSON_TAB }, { popup: true }]);

  const response = await act(run, "click", CLICK);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const [person, popup] = opened;
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB, popup] });
  assert.equal(response.result.result.new_tab, popup, `not ${person}`);
});

// A click whose load lands on a blocked site, with no blocked load (a rule that did not stop
// it), gives site_blocked and no items (spec 17.4, Policy files and block lists, item 13 (5)).
test("a click that lands its tab on a blocked site gives site_blocked and no items", async (t) => {
  const onMouse = ({ type }: { type: string }) => {
    if (type !== "mouseReleased") return;
    run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB)!, url: "http://localhost:9001/m22/plain-a.html" });
  };
  const run = await bootAct(t, basePage(), { page: { onMouse } });
  await sayHello(run, "hermes");
  await read(run);
  await sayLists(run, { block: [{ host: "localhost:9001", source: "organization" }] });

  const response = await act(run, "click", CLICK);

  assert.deepEqual(response.error, {
    code: "site_blocked",
    message: "This site is blocked (source: organization).",
    fix: "Do not open this site. Tell the user that it is blocked.",
    source: "organization",
  });
  assert.equal("page" in response, false);
});

// R13 (spec 17.4, Policy files and block lists, item 11): a tab whose first URL is blocked is
// not followed, and it closes.
test("R13 a click that opens a tab with a blocked first URL: the tab closes, it is in no set, and the act result has no new_tab", async (t) => {
  const { run, opened } = await bootOpener(t, () => ({ url: "https://www.blocked.example/x" }));
  await sayLists(run, { block: [{ host: "blocked.example", source: "user" }] });

  const response = await act(run, "click", CLICK);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const [tab] = opened;
  assert.equal("new_tab" in response.result.result, false);
  assert.deepEqual(run.chrome.tabs.removeCalls, [tab]);
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB] });
});

// A tab that the rule takes but whose join fails in a normal window is in no set, so the
// new_tab of the act waits for the next tab that joins (spec 17.3, New tabs).
test("a tab whose join fails leaves new_tab to the next tab that the act opens", async (t) => {
  const { run, opened } = await bootOpener(t, () => [{}, { popup: true }]);
  run.chrome.tabs.failNext("group", GROUP_REFUSED);

  const response = await act(run, "click", CLICK);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const [refused, popup] = opened;
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB, popup] });
  assert.equal(response.result.result.new_tab, popup, `not ${refused}`);
  assert.deepEqual(errorsLogged().map(({ message }: Error) => message), [GROUP_REFUSED]);
});

// --- type and key (#133; spec 17.3, Type and key, the I6 and I9 records, and section
// 18.1, the act type row). The key commands come from the US layout table of keys.ts.

import { stubNavigator } from "./fake_chrome.ts";

const KEY = "Input.dispatchKeyEvent";
const INSERT = "Input.insertText";
const FOCUS_NODE = "DOM.focus";
const TYPE_ROW = [FOCUS_NODE, KEY, INSERT]; // The click row and these (spec 18.1).
// The texts of spec 17.4, Secrets, item 14 (A10; #259), as the fixture of #241 has them.
const USE_TYPE_SECRET = {
  code: "use_type_secret",
  message: "This is a password field.",
  fix: "Call `act` with `action: type_secret` and `field` set to the key name, for example `Password`.",
  source: "builtin",
};

// basePage with the field "Name" (e2), an <input> with `attrs` at (100, 300), 200 by
// 30, and the editor "Notes" (e3), a <div> with contenteditable at (100, 400). `props`
// are the AX properties of "Name".
function fieldPage(attrs: Record<string, string> = {}, props?: ReturnType<typeof prop>[]): Page {
  const page = basePage();
  page.docs.top.nodes.push(
    { backend: 30, box: [100, 300, 200, 30], name: "INPUT", attrs },
    { backend: 40, box: [100, 400, 300, 100], name: "DIV", attrs: { contenteditable: "true" } },
  );
  page.trees.top = root(
    node("button", { name: "Press me", backend: 10 }),
    node("textbox", { name: "Name", backend: 30, ...(props === undefined ? {} : { props }) }),
    node("textbox", { name: "Notes", backend: 40 }),
  );
  return page;
}

function bootType(t: TestContext, page: Page, extra: string[] = [], options: { sites?: string[] } = {}) {
  return bootAct(t, page, { extra: [...TYPE_ROW, ...extra], ...options });
}

// The key events and insertText commands of the run, in order, with their session.
function keyInput(run: Run) {
  return sent(run).filter(({ method }) => method === KEY || method === INSERT);
}

// The keyDown and the keyUp of one key of the table with no Meta and no Control.
function pressOf(key: string, code: string, windowsVirtualKeyCode: number, modifiers = 0, text = key) {
  const base = { key, code, windowsVirtualKeyCode, modifiers };
  return [
    { type: "keyDown", ...base, text, unmodifiedText: text },
    { type: "keyUp", ...base },
  ];
}

test("HOP UC12 type LBA-TYPED-1 on a text field sends DOM.focus, then 11 keyDown and 11 keyUp from the table on the top session, with Shift on the capitals", async (t) => {
  const run = await bootType(t, fieldPage({ type: "text" }));
  await read(run);

  const response = await act(run, "typed", { action: "type", ref: "e2", text: "LBA-TYPED-1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("act", response.result);
  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1 });
  assert.equal("masked" in response, false, "masked is absent for a text field");
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: undefined, params: { backendNodeId: 30 } },
  ]);
  const input = keyInput(run);
  assert.equal(input.every(({ method, sessionId }) => method === KEY && sessionId === undefined), true, "key events only, on the top session");
  assert.deepEqual(input.map(({ params }) => params), [
    ...pressOf("L", "KeyL", 76, 8),
    ...pressOf("B", "KeyB", 66, 8),
    ...pressOf("A", "KeyA", 65, 8),
    ...pressOf("-", "Minus", 189),
    ...pressOf("T", "KeyT", 84, 8),
    ...pressOf("Y", "KeyY", 89, 8),
    ...pressOf("P", "KeyP", 80, 8),
    ...pressOf("E", "KeyE", 69, 8),
    ...pressOf("D", "KeyD", 68, 8),
    ...pressOf("-", "Minus", 189),
    ...pressOf("1", "Digit1", 49),
  ]);
  const methods = sent(run).map(({ method }) => method);
  assert.ok(methods.indexOf("DOM.describeNode") < methods.indexOf(FOCUS_NODE), "the field check before the focus");
  assert.ok(methods.indexOf(FOCUS_NODE) < methods.indexOf(KEY), "the focus before the first key");
});

// #374 and #375 (spec 17.3, Type and key, items 15 and 16): a new top document drops a key
// that comes before its first frame, and Chrome still answers it, so the keys of an act wait
// until INPUT_READY_MS after the commit of the top document. A click does not wait: its moves
// go first, and Chrome answers a move after a frame.
async function commitTop(run: Run, loaderId: string) {
  await run.mods.cdp.attach(CLIENT, TAB);
  run.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "TOP", loaderId, url: PAGE_URL }, type: "Navigation" });
  await flush();
  assert.equal(run.mods.tabState.stateOf(TAB)?.topCommittedAt, Date.now(), "the commit time of the top document");
}

test("#374 the keys of a type in the first second after the commit of the top document go out 1 s after it, and a type after that second waits for nothing", async (t) => {
  const run = await bootAct(t, fieldPage({ type: "text" }), { extra: TYPE_ROW, clock: true });
  await commitTop(run, "L5");
  await read(run);

  deliver(run, "early", { action: "type", ref: "e2", text: "ab" });
  await flush();
  await advance(run, 900);
  assert.equal(sent(run, FOCUS_NODE).length, 1, "the checks and the focus do not wait");
  assert.deepEqual(keyInput(run), [], "no key in the first 900 ms");
  const early = await answerOf(run, "early");
  assert.equal(early.ok, true, JSON.stringify(early.error));
  assert.equal(keyInput(run).length, 4);
  assert.ok(run.clock.now >= 1_000 && run.clock.now < 1_100, `the act answered at ${run.clock.now} ms`);

  const before = run.clock.now;
  const later = await act(run, "later", { action: "type", ref: "e2", text: "c" });
  assert.equal(later.ok, true, JSON.stringify(later.error));
  assert.equal(keyInput(run).length, 6);
  assert.ok(run.clock.now - before < 100, "no wait for a document of more than 1 s");
});

test("#374 a click right after the commit of the top document sends its moves and its press with no wait", async (t) => {
  const run = await bootAct(t, fieldPage({ type: "text" }), { clock: true });
  await commitTop(run, "L6");
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const press = run.mouse.find(({ type }) => type === "mousePressed");
  assert.ok(press !== undefined && press.at < 500, `the press went out at ${press?.at} ms`);
});

// The scroll-box rule holds for type with a ref (spec 17.3, Click, record item 13): the
// field "Name" at the end of a scroll box (backend 50), as boxPage. The fallback scrolls
// the box as far as it goes, 879 px, and the page back to 0, so the center is (109, 145).
test("type on a ref that a scroll box clips runs DOM.scrollIntoViewIfNeeded after the hit test misses, then focuses the field, with no covered", async (t) => {
  const page = fieldPage({ type: "text" });
  const field = page.docs.top.nodes[3];
  field.box = [9, 1009, 200, 30];
  clipIn(page, 50, field);
  const run = await bootType(t, page);
  await read(run);

  const response = await act(run, "typed", { action: "type", ref: "e2", text: "a" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 30 }]);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.params, { x: 109, y: 145 }, "the hit test of the new place");
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 30 }]);
  assert.deepEqual(keyInput(run).map(({ params }) => params), pressOf("a", "KeyA", 65));
});

test("type a\\nb sends Enter with text \\r for the \\n, and é goes with Input.insertText", async (t) => {
  const run = await bootType(t, fieldPage());
  await read(run);

  const response = await act(run, "typed", { action: "type", ref: "e3", text: "a\nbé" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(keyInput(run).map(({ method, params }) => ({ method, params })), [
    ...pressOf("a", "KeyA", 65).map((params) => ({ method: KEY, params })),
    ...pressOf("Enter", "Enter", 13, 0, "\r").map((params) => ({ method: KEY, params })),
    ...pressOf("b", "KeyB", 66).map((params) => ({ method: KEY, params })),
    { method: INSERT, params: { text: "é" } },
  ]);
});

test("type with 201 characters sends one Input.insertText and no keyDown, and 200 characters go as keys", async (t) => {
  const run = await bootType(t, fieldPage());
  await read(run);
  const long = "x".repeat(201);

  const response = await act(run, "long", { action: "type", ref: "e2", text: long });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(keyInput(run).map(({ method, params }) => ({ method, params })), [{ method: INSERT, params: { text: long } }]);

  const edge = await act(run, "edge", { action: "type", ref: "e2", text: "x".repeat(200) });

  assert.equal(edge.ok, true, JSON.stringify(edge.error));
  assert.equal(sent(run, INSERT).length, 1, "no second insertText");
  assert.equal(sent(run, KEY).filter(({ params }) => params.type === "keyDown").length, 200);
});

test("focus emulation is on from before the first key event to after the last read of the quiet wait", async (t) => {
  const run = await bootType(t, fieldPage());
  await read(run);
  const before = sent(run).length;

  await act(run, "typed", { action: "type", ref: "e2", text: "hi", quiet_ms: 600 });

  const methods = sent(run).slice(before).map(({ method }) => method);
  assert.equal(methods[0], FOCUS, "the first command of the act");
  assert.equal(methods.at(-1), FOCUS, "the last command of the act");
  assert.ok(methods.lastIndexOf(KEY) < methods.lastIndexOf(TREE), "the quiet wait reads after the last key");
  assert.deepEqual(
    sent(run, FOCUS).map(({ params }) => params.enabled),
    [true, false],
  );
});

const READ_ONLY: [string, () => Page][] = [
  ["the tree", () => fieldPage({}, [prop("readonly", true)])],
  ["the DOM attribute", () => fieldPage({ readonly: "" })],
];

for (const [name, page] of READ_ONLY) {
  test(`UC37 a field that is read only by ${name} gives bad_args with the exact fix, and no key event`, async (t) => {
    const run = await bootType(t, page());
    await read(run);

    const response = await act(run, "typed", { action: "type", ref: "e2", text: "hi" });

    assert.deepEqual(response.error, {
      code: "bad_args",
      message: "e2 is read only.",
      fix: "e2 is read only. Call find to get another field.",
      source: "builtin",
    });
    assert.deepEqual(keyInput(run), []);
    assert.deepEqual(sent(run, FOCUS_NODE), []);
  });
}

const PASSWORDS: [string, (run: Run) => Promise<object>][] = [
  ["type password", async () => ({ ref: "e2" })],
  ["type PASSWORD as a script wrote it", async (run) => ((run.docs.top.nodes[3].attrs = { type: "PASSWORD" }), { ref: "e2" })],
  ["a type that a script changed to password after the read", async (run) => ((run.docs.top.nodes[3].attrs = { type: "password" }), { ref: "e2" })],
  ["a point on a password field", async (run) => ((run.docs.top.nodes[3].attrs = { type: "password" }), { point: { x: 200, y: 315 } })],
  // A namespaced `type` with no prefix comes under the plain name (the record of #175).
  ["a namespaced type text before type password", async (run) => ((run.docs.top.nodes[3].attrList = ["type", "text", "type", "password"]), { ref: "e2" })],
  [
    "type PASSWORD before a namespaced type text, at a point",
    async (run) => ((run.docs.top.nodes[3].attrList = ["type", "PASSWORD", "type", "text"]), { point: { x: 200, y: 315 } }),
  ],
];

for (const [name, target] of PASSWORDS) {
  test(`UC26 UC37 a password field (${name}) gives use_type_secret with the exact fix, masked true, and no key event`, async (t) => {
    const run = await bootType(t, fieldPage({ type: name === "type password" ? "password" : "text" }));
    await read(run);

    const response = await act(run, "secret", { action: "type", text: "hunter2", ...(await target(run)) });

    assert.deepEqual(response.error, USE_TYPE_SECRET);
    assert.deepEqual(response.error, readFixture("response_error_use_type_secret.json").error, "the texts of the fixture");
    assert.equal(response.masked, true);
    assert.deepEqual(keyInput(run), []);
    assert.deepEqual(sent(run, FOCUS_NODE), []);
    assert.deepEqual(presses(run), [], "a point is not clicked");
    assert.equal(JSON.stringify(sent(run)).includes("hunter2"), false, "the text is in no command");
  });
}

test("UC37 a button gives bad_args that names button and find, for a ref and for a point, and a contenteditable node takes the text", async (t) => {
  const run = await bootType(t, fieldPage());
  await read(run);

  const byRef = await act(run, "button", { action: "type", ref: "e1", text: "hi" });
  const byPoint = await act(run, "point", { action: "type", point: { x: 140, y: 120 }, text: "hi" });

  assert.deepEqual(byRef.error, {
    code: "bad_args",
    message: "e1 is a button.",
    fix: "e1 is a button. type needs a textbox. Call find to get one.",
    source: "builtin",
  });
  assert.deepEqual(byPoint.error, {
    code: "bad_args",
    message: "The node at the point is a button.",
    fix: "The node at the point is a button. type needs a textbox. Call find to get one.",
    source: "builtin",
  });
  assert.deepEqual(keyInput(run), []);
  assert.deepEqual(presses(run), []);

  const editor = await act(run, "editor", { action: "type", ref: "e3", text: "hi" });

  assert.equal(editor.ok, true, JSON.stringify(editor.error));
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 40 }]);
  assert.deepEqual(keyInput(run).map(({ params }) => params), [...pressOf("h", "KeyH", 72), ...pressOf("i", "KeyI", 73)]);
});

test("type with a point clicks the point, and the keys go to the focused node with no DOM.focus", async (t) => {
  const run = await bootType(t, fieldPage());

  const response = await act(run, "point", { action: "type", point: { x: 200, y: 315 }, text: "ok" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 200, y: 315 },
    { x: 200, y: 315 },
  ]);
  assert.deepEqual(sent(run, FOCUS_NODE), []);
  const methods = sent(run).map(({ method }) => method);
  assert.ok(methods.lastIndexOf(MOUSE) < methods.indexOf(KEY), "the click before the keys");
  assert.equal(sent(run, KEY).length, 4);
});

// framePage with the field "Frame name" (e3, backend 61) in the frame s1.
function fieldFramePage(): Page {
  const page = framePage();
  page.docs.s1.nodes.push({ backend: 61, box: [50, 100, 200, 30], name: "INPUT" });
  page.trees.s1 = rootAt(FRAME_URL, node("button", { name: "In frame", backend: 60 }), node("textbox", { name: "Frame name", backend: 61 }));
  return page;
}

async function readFieldFrame(run: Run) {
  assert.deepEqual((await read(run)).result.page.items[2], { ref: "e3", role: "textbox", name: "Frame name", frame: "f1" });
}

test("HOP a field in a frame gets DOM.describeNode and DOM.focus in the frame session, and its key events go to the top session", async (t) => {
  const run = await bootType(t, fieldFramePage());
  await attachFrame(run, "s1", FRAME_URL);
  await readFieldFrame(run);

  const response = await act(run, "typed", { action: "type", ref: "e3", text: "ok" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(
    sent(run).filter(({ method, params }) => (method === "DOM.describeNode" || method === FOCUS_NODE) && params.backendNodeId === 61).map(({ method, sessionId }) => ({ method, sessionId })),
    [
      { method: "DOM.describeNode", sessionId: "s1" },
      { method: FOCUS_NODE, sessionId: "s1" },
    ],
  );
  assert.equal(sent(run, KEY).length, 4);
  assert.deepEqual(sent(run, KEY).filter(({ sessionId }) => sessionId !== undefined), [], "no key event on the frame session");
});

// fieldFramePage with s1 attached as in the live run of #201 (gate step G1, CC3, Chrome
// 158.0.8127.36): before its first navigation committed, so Target.attachedToTarget has
// an empty url and its session sends no Page.frameNavigated. The top session then
// reports `url` with Target.targetInfoChanged; with no `url` it has not come yet. `sites` is
// the list site_always, as in bootAct.
async function lateFieldFrame(t: TestContext, url?: string, sites?: string[]) {
  const run = await bootType(t, fieldFramePage(), [], { sites });
  await attachFrame(run, "s1", "");
  if (url !== undefined) {
    run.chrome.debugger.emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "S1", type: "iframe", url, title: "", attached: true } });
  }
  await flush();
  await readFieldFrame(run);
  return run;
}

test("HOP UC17 a frame that attached with an empty url takes the url of Target.targetInfoChanged, so type passes the site check of its frame and the keys go out", async (t) => {
  const run = await lateFieldFrame(t, FRAME_URL);

  const response = await act(run, "typed", { action: "type", ref: "e3", text: "ok" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ sessionId, params }) => ({ sessionId, params })), [{ sessionId: "s1", params: { backendNodeId: 61 } }]);
  assert.equal(sent(run, KEY).length, 4);
});

test("a frame that Target.targetInfoChanged puts on example.com takes the keys when example.com has a saved answer, and with none asks for example.com before focus emulation and any Input command", async (t) => {
  for (const [sites, runs] of AD_CASES) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await lateFieldFrame(t, AD_URL, [...sites]);

      const response = await act(run, "typed", { action: "type", ref: "e3", text: "ok" });

      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.equal(sent(run, KEY).length, 4);
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
        assert.deepEqual(sent(run, FOCUS), [], "the frame site comes before focus emulation");
        assert.deepEqual(sent(run, FOCUS_NODE), []);
        assert.deepEqual(sent(run).filter(({ method }) => method.startsWith("Input.")), []);
      }
    });
  }
});

test("a frame that attached with an empty url and has no Target.targetInfoChanged yet gives stale_ref with the frame text to type, and no Input command is sent", async (t) => {
  const run = await lateFieldFrame(t);

  const response = await act(run, "typed", { action: "type", ref: "e3", text: "ok" });

  assert.deepEqual(response.error, FRAME_GONE);
  assert.deepEqual(sent(run, FOCUS), [], "before focus emulation");
  assert.deepEqual(sent(run, FOCUS_NODE), []);
  assert.deepEqual(sent(run).filter(({ method }) => method.startsWith("Input.")), []);
});

test("a dialog that the first keyDown opens ends the type with the dialog, and no more key goes out", async (t) => {
  const run = await bootType(t, fieldPage());
  const dialog = dialogs(run);
  run.chrome.debugger.results.set(KEY, () => {
    if (sent(run, KEY).length === 1) dialog.open("alert", "LBA-ALERT-1");
    return {};
  });
  await read(run);

  const response = await act(run, "typed", { action: "type", ref: "e2", text: "abc" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.dialog, "alert");
  assert.deepEqual(sent(run, KEY).map(({ params }) => params.type), ["keyDown"]);
});

test("HOP UC12 key a with Meta on macOS sends commands selectAll and no text, z with Meta sends undo, and ArrowLeft with Alt and Shift sends moveWordLeftAndModifySelection", async (t) => {
  stubNavigator(t, { platform: "macOS" });
  const run = await bootType(t, fieldPage());
  await read(run);

  const response = await act(run, "all", { action: "key", ref: "e2", key: "a", modifiers: ["Meta"] });
  await act(run, "undo", { action: "key", key: "z", modifiers: ["Meta"] });
  await act(run, "word", { action: "key", key: "ArrowLeft", modifiers: ["Alt", "Shift"] });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const downs = sent(run, KEY).filter(({ params }) => params.type === "keyDown").map(({ params }) => params);
  assert.deepEqual(downs[0], { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 4, commands: ["selectAll"] });
  assert.deepEqual(
    downs.map(({ commands }) => commands),
    [["selectAll"], ["undo"], ["moveWordLeftAndModifySelection"]],
  );
});

test("key with Meta sends no commands when the platform is not macOS", async (t) => {
  stubNavigator(t, { platform: "Windows" });
  const run = await bootType(t, fieldPage());

  const response = await act(run, "all", { action: "key", key: "a", modifiers: ["Meta"] });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(sent(run, KEY).some(({ params }) => "commands" in params), false);
});

test("UC12 key Enter with no target goes to the focused node with text \\r, key a has text a, Space has a space, and key a with Meta or Control has no text", async (t) => {
  // "Name" has the focus, so the walk of Enter and Space finds it: a field in no form (#256).
  const run = await bootType(t, fieldPage({}, [prop("focused", true)]));

  for (const [id, args] of [
    ["enter", { key: "Enter" }],
    ["a", { key: "a" }],
    ["space", { key: "Space" }],
    ["tab", { key: "Tab", modifiers: ["Shift"] }],
    ["meta", { key: "a", modifiers: ["Meta"] }],
    ["control", { key: "a", modifiers: ["Control"] }],
  ] as const) {
    const response = await act(run, id, { action: "key", ...args });
    assert.equal(response.ok, true, JSON.stringify(response.error));
  }

  assert.deepEqual(sent(run, FOCUS_NODE), [], "no target, no focus");
  assert.deepEqual(run.mouse, [], "no target, no click");
  assert.deepEqual(
    sent(run, KEY).map(({ params }) => params),
    [
      ...pressOf("Enter", "Enter", 13, 0, "\r"),
      ...pressOf("a", "KeyA", 65),
      ...pressOf(" ", "Space", 32),
      { type: "keyDown", key: "Tab", code: "Tab", windowsVirtualKeyCode: 9, modifiers: 8 },
      { type: "keyUp", key: "Tab", code: "Tab", windowsVirtualKeyCode: 9, modifiers: 8 },
      { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 4 },
      { type: "keyUp", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 4 },
      { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 2 },
      { type: "keyUp", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 2 },
    ],
  );
});

test("key with a ref focuses it first, and key with a point clicks it first with no modifiers", async (t) => {
  const run = await bootType(t, fieldPage());
  await read(run);

  const byRef = await act(run, "ref", { action: "key", ref: "e2", key: "Backspace" });
  const byPoint = await act(run, "point", { action: "key", point: { x: 200, y: 315 }, key: "é", modifiers: ["Shift"] });

  assert.equal(byRef.ok, true, JSON.stringify(byRef.error));
  assert.equal(byPoint.ok, true, JSON.stringify(byPoint.error));
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 30 }]);
  assert.deepEqual(presses(run).map(({ modifiers }) => modifiers), [0, 0]);
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), [
    { type: "keyDown", key: "Backspace", code: "Backspace", windowsVirtualKeyCode: 8, modifiers: 0 },
    { type: "keyUp", key: "Backspace", code: "Backspace", windowsVirtualKeyCode: 8, modifiers: 0 },
    ...pressOf("é", "", 0, 8),
  ]);
});

test("a point on a node that is not in the stored tree gives bad_args with no page text in the fix", async (t) => {
  const run = await bootType(t, fieldPage());
  await read(run);

  const response = await act(run, "span", { action: "type", point: { x: 110, y: 110 }, text: "hi" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "The node at the point is not a text field.",
    fix: "The node at the point is not a text field. type needs a textbox. Call find to get one.",
    source: "builtin",
  });
  assert.deepEqual(keyInput(run), []);
});

// --- The fixes of the review of PR #173 (#175; spec 17.3, Type and key, the record of
// #175): the checks of the focused frame for key with no target (since #264 its frame site,
// and stale_ref for a frame session with no URL yet), the D44 checks of a point, and an INPUT
// type that HTML does not know. The namespaced `type` is in PASSWORDS.

const FOCUSED = { props: [prop("focused", true)] };
const FOCUS_UNKNOWN = {
  code: "bad_args",
  message: "LBA cannot find the focused node.",
  fix: "LBA cannot find the focused node. Use key with a ref or a point.",
  source: "builtin",
};

// adPage, with the <iframe> "Ad frame" (e2), and the AX state `focused` on each of
// `focus`: the top button, the top document, or the <iframe> of example.com and the
// button "Ad" in it. With no `focus`, no node has it.
type FocusSpot = "button" | "root" | "frame";
function focusPage(...focus: FocusSpot[]): Page {
  const page = adPage();
  const on = (where: FocusSpot) => (focus.includes(where) ? FOCUSED : {});
  const top = root(node("button", { name: "Press me", backend: 10, ...on("button") }), node("Iframe", { name: "Ad frame", backend: 55, ...on("frame") }));
  page.trees.top = focus.includes("root") ? { ...top, props: [...top.props!, ...FOCUSED.props] } : top;
  page.trees.s2 = rootAt(AD_URL, node("button", { name: "Ad", backend: 70, ...on("frame") }));
  return page;
}

test("HOP key with no target after a Tab that moved the focus into an example.com frame sends the key to the focused node there when both sites have a saved answer, and with none for example.com it asks for the frame site and no key event goes out", async (t) => {
  for (const [sites, runs] of AD_CASES) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await bootType(t, focusPage("button"), [], { sites: [...sites] });
      await attachFrame(run, "s2", AD_URL);
      await read(run);
      const tab = await act(run, "tab", { action: "key", ref: "e1", key: "Tab" });
      assert.equal(tab.ok, true, JSON.stringify(tab.error));
      Object.assign(run.trees, focusPage("frame").trees); // The Tab moved the focus to "Ad".
      const keys = sent(run, KEY).length;

      const response = await act(run, "enter", { action: "key", key: "Enter" });

      const described = sent(run, "DOM.describeNode").map(({ sessionId, params }) => ({ sessionId, backendNodeId: params.backendNodeId }));
      assert.ok(described.some(({ sessionId, backendNodeId }) => sessionId === undefined && backendNodeId === 55), "the focused <iframe> names the frame");
      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.deepEqual(sent(run, KEY).slice(keys).map(({ params }) => params), pressOf("Enter", "Enter", 13, 0, "\r"));
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
        assert.equal(sent(run, KEY).length, keys, "no key event after the Tab");
        assert.deepEqual(described.at(-1), { sessionId: undefined, backendNodeId: 55 }, "the walk ends at the frame site");
      }
    });
  }
});

// A focus on the top button checks "Press me" for Enter. A focus only on the top document passes
// for a key that does not submit, and Enter there gives no_focus (#256). The frame site of
// example.com has no answer, so the key `a` does not take the early return of the focus check.
for (const [focus, key, press] of [
  ["button", "Enter", pressOf("Enter", "Enter", 13, 0, "\r")],
  ["root", "a", pressOf("a", "KeyA", 65)],
] as const) {
  test(`key ${key} with no target and the focus on the top ${focus === "root" ? "document" : "button"} reads the tree, then sends the key, with an example.com frame with no saved answer on the page`, async (t) => {
    const run = await bootType(t, focusPage(focus), [], { sites: [TOP_SITE] });
    await attachFrame(run, "s2", AD_URL);
    const before = sent(run).length;

    const response = await act(run, "key", { action: "key", key });

    assert.equal(response.ok, true, JSON.stringify(response.error));
    const methods = sent(run).slice(before).map(({ method }) => method);
    assert.ok(methods.indexOf(TREE) < methods.indexOf(KEY), "the tree read before the key");
    assert.deepEqual(sent(run, KEY).map(({ params }) => params), press);
  });
}

test("key with no target and the focus in an example.com frame with no saved answer inside a localhost frame asks for example.com after the checks of each frame, and no key event goes out", async (t) => {
  const page = framePage();
  page.docs.s1.nodes.push({ backend: 65, box: [0, 100, 300, 150], name: "IFRAME", frameId: "S3" });
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("Iframe", { backend: 50, ...FOCUSED }));
  page.trees.s1 = rootAt(FRAME_URL, node("button", { name: "In frame", backend: 60 }), node("Iframe", { backend: 65, ...FOCUSED }));
  page.trees.s3 = rootAt(AD_URL, node("button", { name: "Ad", backend: 80, ...FOCUSED }));
  const run = await bootType(t, page, [], { sites: [TOP_SITE, FRAME_SITE] });
  await attachFrame(run, "s1", FRAME_URL);
  await attachFrame(run, "s3", AD_URL, "s1");

  const response = await act(run, "enter", { action: "key", key: "Enter" });

  assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
  assert.deepEqual(records(run).map(({ show }) => show), [{ top_site: TOP_SITE }]);
  assert.deepEqual(sent(run, KEY), []);
  assert.deepEqual(sent(run, "DOM.describeNode").map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: undefined, params: { backendNodeId: 50 } },
    { sessionId: "s1", params: { backendNodeId: 65 } },
  ]);
});

test("key with a ref on an <iframe> of example.com sends the key after the DOM.focus when both sites have a saved answer, and with none for example.com it asks for the frame site after the DOM.focus and no key event goes out", async (t) => {
  for (const [sites, runs] of AD_CASES) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await bootType(t, focusPage("frame"), [], { sites: [...sites] });
      await attachFrame(run, "s2", AD_URL);
      assert.equal((await read(run)).result.page.items[1].name, "Ad frame");

      const response = await act(run, "frame", { action: "key", ref: "e2", key: "Enter" });

      assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 55 }], "the focus moved into the frame");
      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("Enter", "Enter", 13, 0, "\r"));
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
        assert.deepEqual(sent(run, KEY), []);
      }
    });
  }
});

test("key with no target and a focused node before the focused <iframe> of example.com in one tree asks for the frame site when it has no saved answer, and no key event goes out", async (t) => {
  const run = await bootType(t, focusPage("button", "frame"), [], { sites: [TOP_SITE] });
  await attachFrame(run, "s2", AD_URL);

  const response = await act(run, "enter", { action: "key", key: "Enter" });

  assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
  assert.deepEqual(sent(run, KEY), []);
});

// framePage with the AX state `focused` on the <iframe> of s1 and on its button, or on the
// top button: the focus is in the localhost frame, or on the top page.
function focusLocal(inFrame: boolean): Page {
  const page = framePage();
  const on = (here: boolean) => (here ? FOCUSED : {});
  page.trees.top = root(node("button", { name: "Press me", backend: 10, ...on(!inFrame) }), node("Iframe", { backend: 50, ...on(inFrame) }));
  page.trees.s1 = rootAt(FRAME_URL, node("button", { name: "In frame", backend: 60, ...on(inFrame) }));
  return page;
}

test("key with no target and the focus in a localhost frame of a 127.0.0.1 page asks for the frame site, and no key event goes out", async (t) => {
  const run = await bootType(t, focusLocal(true), [], { sites: [TOP_SITE] });
  await attachFrame(run, "s1", FRAME_URL);

  const response = await act(run, "enter", { action: "key", key: "Enter" });

  assert.equal(response.ok, false);
  assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(FRAME_SITE) });
  assert.deepEqual(sent(run, KEY), []);
});

// The key is `a`, because Enter and Space always walk (#256).
test("key with no target and the focus on the top page sends the key after the walk when a frame site has no answer, and with no walk when it has one", async (t) => {
  for (const [sites, walks] of [
    [[TOP_SITE], true],
    [[TOP_SITE, FRAME_SITE], false],
  ] as const) {
    await t.test(walks ? "walk" : "no walk", async (t) => {
      const run = await bootType(t, focusLocal(false), [], { sites: [...sites] });
      await attachFrame(run, "s1", FRAME_URL);
      const before = sent(run).length;

      const response = await act(run, "a", { action: "key", key: "a" });

      assert.equal(response.ok, true, JSON.stringify(response.error));
      const methods = sent(run).slice(before).map(({ method }) => method);
      const keyAt = methods.indexOf(KEY);
      assert.equal(methods.slice(0, keyAt).includes(TREE), walks, "the tree read of the walk");
      assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("a", "KeyA", 65));
    });
  }
});

// The rule of unknownFrame (#264): s1 attached with an empty url and has no
// Target.targetInfoChanged yet, so its site is not known, also with an answer for each site.
test("key with no target on a tab with a frame session whose URL is still empty walks before the key, and the key goes out when the focus is on the top page", async (t) => {
  const run = await bootType(t, focusLocal(false), [], { sites: [TOP_SITE, FRAME_SITE] });
  await attachFrame(run, "s1", "");
  assert.equal(run.mods.tabState.frameOf(TAB, "S1").url, "");
  const before = sent(run).length;

  const response = await act(run, "a", { action: "key", key: "a" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const methods = sent(run).slice(before).map(({ method }) => method);
  assert.ok(methods.slice(0, methods.indexOf(KEY)).includes(TREE), "no early return: the tree read of the walk");
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("a", "KeyA", 65));
});

test("key with no target and the focus in a frame session whose URL is still empty gives stale_ref with the frame text, and no key event goes out", async (t) => {
  const run = await bootType(t, focusLocal(true), [], { sites: [TOP_SITE, FRAME_SITE] });
  await attachFrame(run, "s1", "");

  const response = await act(run, "a", { action: "key", key: "a" });

  assert.deepEqual(response.error, FRAME_GONE);
  assert.deepEqual(sent(run, KEY), []);
  assert.deepEqual(records(run), [], "no site prompt");
});

// A focused <iframe> (56) of a frame of the top process, SAME, at PAGE_URL, which has a
// tree of its own (#164) once Page.frameNavigated puts it in the frame map. With no
// `frame`, Chrome refuses the read of that tree.
function focusSame(run: Run, frame?: Shape) {
  run.docs.top.nodes.push({ backend: 56, box: [600, 400, 300, 200], name: "IFRAME", frameId: "SAME" });
  const top = root(node("button", { name: "Press me", backend: 10 }), node("Iframe", { backend: 55 }), node("Iframe", { backend: 56, ...FOCUSED }));
  run.trees.top = byFrame(top, frame === undefined ? {} : { SAME: frame });
  run.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "SAME", parentId: "TOP", loaderId: "L9", url: PAGE_URL } });
}

const UNKNOWN_FOCUS: [string, (run: Run) => void][] = [
  ["no focused node", () => {}],
  // A same-process frame whose read Chrome refuses is left out, so it has no tree of its
  // own (spec 17.3, Type and key, item 11).
  ["a focused frame of the top process whose tree Chrome refuses", (run) => focusSame(run)],
];

test("key with no target walks into a focused same-process frame and its focused field, then sends the key, with an example.com frame on the page", async (t) => {
  const run = await bootType(t, focusPage());
  await attachFrame(run, "s2", AD_URL);
  focusSame(run, rootAt(PAGE_URL, node("textbox", { name: "Same field", backend: 57, ...FOCUSED })));
  run.docs.top.nodes.push({ backend: 57, box: [610, 410, 100, 30], name: "INPUT" });
  await flush();

  const response = await act(run, "enter", { action: "key", key: "Enter" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(sent(run, "DOM.describeNode").map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: undefined, params: { backendNodeId: 56 } },
    { sessionId: undefined, params: { backendNodeId: 57 } },
  ]);
  assert.deepEqual(
    sent(run, TREE).map(({ sessionId, params }) => ({ sessionId, params })).slice(-3),
    [
      { sessionId: undefined, params: undefined },
      { sessionId: "s2", params: undefined },
      { sessionId: undefined, params: { frameId: "SAME" } },
    ],
  );
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("Enter", "Enter", 13, 0, "\r"));
});

// The prompt of no_focus on the top site (#256), with no id.
const NO_FOCUS = { kind: "protected", rules: ["no_focus"], source: "builtin", site: TOP_SITE };

// The frame site of example.com has no answer, so the key `a` walks too.
for (const [name, change] of UNKNOWN_FOCUS) {
  test(`key with no target and ${name}, with an example.com frame with no saved answer on the page: Enter and Space give no_focus, key a gives bad_args with the exact fix, and no key event goes out`, async (t) => {
    const run = await bootType(t, focusPage(), [], { sites: [TOP_SITE] });
    await attachFrame(run, "s2", AD_URL);
    change(run);
    await flush();

    const enter = promptOf(await act(run, "enter", { action: "key", key: "Enter" }));
    const space = promptOf(await act(run, "space", { action: "key", key: "Space" }));
    const other = await act(run, "a", { action: "key", key: "a" });

    assert.deepEqual({ ...enter, id: "id" }, { id: "id", ...NO_FOCUS });
    assert.equal(space.id, enter.id, "Enter and Space join one prompt");
    assert.deepEqual(other.error, FOCUS_UNKNOWN);
    assert.deepEqual(sent(run, KEY), []);
  });
}

test("UC17 A4 with no focused node and with only a focused root on a page whose frames all have a saved answer, Enter and Space give no_focus and no key event, and key a and Tab send what they sent before with no tree read", async (t) => {
  for (const focus of ["none", "root"] as const) {
    await t.test(focus === "none" ? "no focused node" : "only a focused root", async (t) => {
      const page = framePage();
      const top = page.trees.top as Shape;
      if (focus === "root") page.trees.top = { ...top, props: [...top.props!, prop("focused", true)] };
      const run = await bootType(t, page);
      await attachFrame(run, "s1", FRAME_URL);
      const before = sent(run).length;

      const enter = promptOf(await act(run, "enter", { action: "key", key: "Enter" }));
      const walked = sent(run).slice(before).map(({ method }) => method);
      const space = promptOf(await act(run, "space", { action: "key", key: "Space" }));

      assert.ok(walked.includes(TREE), "Enter walks also when each frame has a saved answer");
      assert.deepEqual({ ...enter, id: "id" }, { id: "id", ...NO_FOCUS });
      assert.deepEqual({ ...space, id: "id" }, { id: "id", ...NO_FOCUS });
      assert.equal(space.id, enter.id, "Enter and Space join one prompt");
      assert.deepEqual(records(run).map(({ key }) => key), [`protected:${TAB}:no_focus`]);
      assert.deepEqual(sent(run, KEY), [], "no key event");

      for (const key of ["a", "Tab"]) {
        const start = sent(run).length;
        const response = await act(run, key, { action: "key", key });
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.deepEqual(beforeKey(run, start), [FOCUS], `${key}: focus emulation, then the key`);
      }
      assert.deepEqual(sent(run, KEY).map(({ params }) => params), [
        ...pressOf("a", "KeyA", 65),
        { type: "keyDown", key: "Tab", code: "Tab", windowsVirtualKeyCode: 9, modifiers: 0 },
        { type: "keyUp", key: "Tab", code: "Tab", windowsVirtualKeyCode: 9, modifiers: 0 },
      ], "the key events of M2.1");
    });
  }
});

// The field "Name" in a <fieldset disabled>, with no disabled attribute of its own. The
// tree marks it disabled, as Chrome does (from general knowledge).
function fieldsetPage(): Page {
  const page = fieldPage();
  page.docs.top.nodes.splice(3, 0, { backend: 29, box: [90, 290, 300, 50], name: "FIELDSET", attrs: { disabled: "" }, kids: [30] });
  page.trees.top = root(
    node("button", { name: "Press me", backend: 10 }),
    node("group", { backend: 29, kids: [node("textbox", { name: "Name", backend: 30, props: [prop("disabled", true)] })] }),
    node("textbox", { name: "Notes", backend: 40 }),
  );
  return page;
}

// The bad_args of D44 for a type target that is disabled or read only (spec 17.3,
// Click, item 5).
function fieldError(name: string, state: "disabled" | "read only") {
  const fix = state === "disabled" ? "Call wait_for with until ref, then act again." : "Call find to get another field.";
  return { code: "bad_args", message: `${name} is ${state}.`, fix: `${name} is ${state}. ${fix}`, source: "builtin" };
}

// type with a point on "Name": the tree state of the hit node, or for a node that came
// after the last read (no read), its DOM attribute (D44).
const POINT_CHECKS: [string, () => Page, boolean, "disabled" | "read only"][] = [
  ["a field that the tree marks disabled", () => fieldPage({}, [prop("disabled", true)]), true, "disabled"],
  ["a field in a disabled fieldset", fieldsetPage, true, "disabled"],
  ["a field with the disabled attribute that came after the last read", () => fieldPage({ disabled: "" }), false, "disabled"],
  ["a field that the tree marks read only", () => fieldPage({}, [prop("readonly", true)]), true, "read only"],
];

for (const [name, page, readFirst, state] of POINT_CHECKS) {
  test(`D44 type with a point on ${name} gives bad_args with the exact fix, and no click and no key event`, async (t) => {
    const run = await bootType(t, page());
    if (readFirst) await read(run);

    const response = await act(run, "point", { action: "type", point: { x: 200, y: 315 }, text: "hi" });

    assert.deepEqual(response.error, fieldError("The node at the point", state));
    assert.deepEqual(presses(run), []);
    assert.deepEqual(keyInput(run), []);
  });
}

test("UC26 type with a ref on a password field that the tree marks disabled gives use_type_secret with masked true, and no key event", async (t) => {
  const run = await bootType(t, fieldPage({ type: "password" }, [prop("disabled", true)]));
  await read(run);

  const response = await act(run, "secret", { action: "type", ref: "e2", text: "hunter2" });

  assert.deepEqual(response.error, USE_TYPE_SECRET);
  assert.equal(response.masked, true);
  assert.deepEqual(keyInput(run), []);
  assert.equal(JSON.stringify(sent(run)).includes("hunter2"), false, "the text is in no command");
});

// type with a ref on "Name" that the tree marks disabled, or that has the disabled
// attribute after the last read (D44, after the password check).
const DISABLED_REFS: [string, () => Page, (run: Run) => void][] = [
  ["that the tree marks disabled", () => fieldPage({}, [prop("disabled", true)]), () => {}],
  ["on a field with the disabled attribute that the tree does not show", () => fieldPage(), (run) => void (run.docs.top.nodes[3].attrs = { disabled: "" })],
];

for (const [name, page, change] of DISABLED_REFS) {
  test(`D44 type with a ref ${name} gives the disabled bad_args, and no DOM.focus and no key event`, async (t) => {
    const run = await bootType(t, page());
    await read(run);
    change(run);

    const response = await act(run, "ref", { action: "type", ref: "e2", text: "hi" });

    assert.deepEqual(response.error, fieldError("e2", "disabled"));
    assert.deepEqual(keyInput(run), []);
    assert.deepEqual(sent(run, FOCUS_NODE), []);
  });
}

test("type on an INPUT with a type that HTML does not know (datetime, TXT) types the text into it", async (t) => {
  const run = await bootType(t, fieldPage({ type: "datetime" }));
  await read(run);

  const datetime = await act(run, "datetime", { action: "type", ref: "e2", text: "ok" });
  run.docs.top.nodes[3].attrs = { type: "TXT" };
  const txt = await act(run, "txt", { action: "type", ref: "e2", text: "ok" });

  assert.equal(datetime.ok, true, JSON.stringify(datetime.error));
  assert.equal(txt.ok, true, JSON.stringify(txt.error));
  const ok = [...pressOf("o", "KeyO", 79), ...pressOf("k", "KeyK", 75)];
  assert.deepEqual(keyInput(run).map(({ params }) => params), [...ok, ...ok]);
});

test("type on an INPUT of type checkbox gives bad_args that names checkbox and find, and no key event", async (t) => {
  const page = fieldPage({ type: "checkbox" });
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("checkbox", { name: "Name", backend: 30 }), node("textbox", { name: "Notes", backend: 40 }));
  const run = await bootType(t, page);
  await read(run);

  const response = await act(run, "box", { action: "type", ref: "e2", text: "hi" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "e2 is a checkbox.",
    fix: "e2 is a checkbox. type needs a textbox. Call find to get one.",
    source: "builtin",
  });
  assert.deepEqual(keyInput(run), []);
});

// The bad_args of type on a date or time field, or on a spinbutton that is no text field (#466).
function spinError(name: string, what: string) {
  const path = "type cannot fill a date, time, or spin field. Click the first spinbutton of the field from read_page, then send each digit with act action key.";
  return { code: "bad_args", message: `${name} is ${what}.`, fix: `${name} is ${what}. ${path}`, source: "builtin" };
}

test("UC32 #466 type on the ref of a Date field, on the ref of its month spinbutton, and on a point of the field gives bad_args with the fix of the spin path, and no key event", async (t) => {
  const run = await bootType(t, datePage());
  await read(run);

  const field = await act(run, "field", { action: "type", ref: "e2", text: "2027-03-14" });
  const month = await act(run, "month", { action: "type", ref: "e3", text: "03" });
  const point = await act(run, "point", { action: "type", point: { x: 200, y: 315 }, text: "2027-03-14" });

  assert.deepEqual(field.error, spinError("e2", "a Date"));
  assert.deepEqual(month.error, spinError("e3", "a spinbutton"));
  assert.deepEqual(point.error, spinError("The node at the point", "a Date"));
  assert.deepEqual(keyInput(run), []);
  assert.deepEqual(presses(run), []);
  assert.deepEqual(sent(run, FOCUS_NODE), []);
});

test("#466 type on a time INPUT gives the fix of the spin path, and an INPUT of type number, a spinbutton that is a text field, takes the text", async (t) => {
  const page = fieldPage({ type: "TIME" });
  page.docs.top.nodes.push({ backend: 50, box: [100, 550, 100, 30], name: "INPUT", attrs: { type: "number" } });
  page.trees.top = root(
    node("button", { name: "Press me", backend: 10 }),
    node("InputTime", { name: "Name", backend: 30 }),
    node("textbox", { name: "Notes", backend: 40 }),
    node("spinbutton", { name: "Count", backend: 50 }),
  );
  const run = await bootType(t, page);
  await read(run);

  const time = await act(run, "time", { action: "type", ref: "e2", text: "0930" });
  const count = await act(run, "count", { action: "type", ref: "e4", text: "42" });

  assert.deepEqual(time.error, spinError("e2", "an InputTime"));
  assert.equal(count.ok, true, JSON.stringify(count.error));
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 50 }]);
  assert.deepEqual(keyInput(run).map(({ params }) => params), [...pressOf("4", "Digit4", 52), ...pressOf("2", "Digit2", 50)]);
});

// --- scroll, select, and drag (#134; spec 17.3, Select, Drag, and CDP, and spec 18,
// items 8 and 10, with the I7 and I8 records)

// The rows of spec 17.3, CDP, with the commands of each attach and focus emulation. The
// scroll row has the hit test of the record of #134.
const ATTACH = [...FIRST_ATTACH, FOCUS];
const SCROLL_ROW = [MOUSE, "DOM.getBoxModel", "DOM.scrollIntoViewIfNeeded", "Page.getLayoutMetrics", TREE, "DOM.getNodeForLocation", "DOM.describeNode", ...ATTACH];
const SELECT_ROW = ["DOM.describeNode", FOCUS_NODE, KEY, TREE, ...ATTACH];
const DRAG_ROW = [...CLICK_ROW, "Input.cancelDragging"];

function wheels(run: Run) {
  return run.mouse.filter(({ type }) => type === "mouseWheel").map((wheel: any) => [wheel.x, wheel.y, wheel.deltaX, wheel.deltaY]);
}

test("HOP UC13 scroll with dy 600 sends 5 mouseWheel events of 120 px at the center of the viewport, and no other mouse event", async (t) => {
  const run = await bootAct(t, basePage(), { row: SCROLL_ROW });

  const response = await act(run, "scroll", { action: "scroll", dy: 600 });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(wheels(run), Array(5).fill([500, 350, 0, 120]));
  assert.equal(run.mouse.length, 5, "no move, press, or release");
  assert.equal(run.docs.top.scrollY, 600);
  assert.equal(response.result.result.method, undefined);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [{ x: 500, y: 350 }], "the wheel point is hit tested");
});

test("scroll with dx -300 and dy 250 at a point sends steps of at most 120 px on each axis, with the rest last, at the point", async (t) => {
  const run = await bootAct(t, basePage(), { row: SCROLL_ROW });

  const response = await act(run, "scroll", { action: "scroll", dx: -300, dy: 250, point: { x: 100, y: 200 } });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(wheels(run), [
    [100, 200, -120, 120],
    [100, 200, -120, 120],
    [100, 200, -60, 10],
  ]);
});

test("scroll with a wheel point on an example.com frame sends its wheel when both sites have a saved answer, and with none for example.com it asks for the frame site and no wheel goes out", async (t) => {
  for (const [sites, runs] of AD_CASES) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await bootAct(t, adPage(), { row: SCROLL_ROW, sites: [...sites] });
      await attachFrame(run, "s2", AD_URL);

      const response = await act(run, "ad", { action: "scroll", dy: 120, point: { x: 700, y: 150 } });

      assert.equal(sent(run, "DOM.getNodeForLocation").at(0)?.sessionId, undefined);
      assert.ok(sent(run, "DOM.getNodeForLocation").some(({ sessionId }) => sessionId === "s2"), "the hit test reaches the frame session");
      if (runs) {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.deepEqual(wheels(run), [[700, 150, 0, 120]]);
      } else {
        assert.deepEqual({ ...promptOf(response), id: "id" }, { id: "id", ...siteGrant(AD_SITE) });
        assert.deepEqual(sent(run, MOUSE), []);
      }
    });
  }
});

test("a wheel step that brings an example.com frame under the wheel point goes on when both sites have a saved answer, and with none for example.com the scroll ends before that step with no prompt", async (t) => {
  for (const [sites, runs] of AD_CASES) {
    await t.test(runs ? "both saved" : "frame site unsaved", async (t) => {
      const run = await bootAct(t, adPage(), { row: SCROLL_ROW, sites: [...sites] });
      await attachFrame(run, "s2", AD_URL);

      // The frame is at y 100 to 300, so after the first step of 120 px it is under (700, 50).
      const response = await act(run, "ad", { action: "scroll", dy: 360, point: { x: 700, y: 50 } });

      assert.equal(response.ok, true, JSON.stringify(response.error));
      assert.deepEqual(wheels(run), Array(runs ? 3 : 1).fill([700, 50, 0, 120]));
      assert.ok(sent(run, "DOM.getNodeForLocation").some(({ sessionId }) => sessionId === "s2"), "a later step hit tests the frame");
      assert.deepEqual(records(run), [], "no prompt after a wheel went out (item 11 (9))");
    });
  }
});

test("a wheel step after the first that brings a frame of a site with no answer under the point ends the scroll there with no prompt, and with an answer the scroll goes on", async (t) => {
  for (const [sites, steps] of [
    [[TOP_SITE], 1],
    [[TOP_SITE, FRAME_SITE], 3],
  ] as const) {
    await t.test(`${steps} steps`, async (t) => {
      const page = framePage();
      page.docs.s1.nodes.unshift({ backend: 59, box: [0, 0, 380, 280], name: "BODY" }); // A hit anywhere in the frame.
      const run = await bootAct(t, page, { sites: [...sites], row: SCROLL_ROW });
      await attachFrame(run, "s1", FRAME_URL);

      // The frame is at y 200 to 500, so after the first step of 120 px it is under (300, 150).
      const response = await act(run, "scroll", { action: "scroll", dy: 360, point: { x: 300, y: 150 } });

      assert.equal(response.ok, true, JSON.stringify(response.error));
      assert.equal(wheels(run).length, steps);
      assert.deepEqual(records(run), [], "no prompt after a wheel went out");
    });
  }
});

test("HOP UC13 scroll with a ref that stays off screen sends 10 wheel steps, then DOM.scrollIntoViewIfNeeded, and the result has method fallback", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = [100, 2000, 80, 40];
  page.docs.top.nodes[2].box = [104, 2004, 20, 20];
  const run = await bootAct(t, page, { row: SCROLL_ROW, page: { wheel: false } });
  await read(run);

  const response = await act(run, "scroll", { action: "scroll", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.method, "fallback");
  assert.deepEqual(wheels(run), Array(10).fill([140, 699, 0, 700]));
  const methods = sent(run).map(({ method }) => method);
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  assert.ok(methods.indexOf("DOM.scrollIntoViewIfNeeded") > methods.lastIndexOf(MOUSE), "the fallback comes after the 10th step");
  assert.equal(run.docs.top.scrollY, 1670, "the fallback brought the node into view");
  assert.equal(run.mouse.length, 10, "no move, press, or release");
});

test("scroll with a ref brings it into view with wheel steps and no method, a ref in view sends nothing, and a disabled ref scrolls too", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = [100, 2000, 80, 40];
  page.trees.top = root(node("button", { name: "Press me", backend: 10, props: [prop("disabled", true)] }));
  const run = await bootAct(t, page, { row: SCROLL_ROW });
  await read(run);

  const first = await act(run, "first", { action: "scroll", ref: "e1" });
  const again = await act(run, "again", { action: "scroll", ref: "e1" });

  assert.equal(first.ok, true, JSON.stringify(first.error));
  assert.equal(again.ok, true, JSON.stringify(again.error));
  assert.equal(first.result.result.method, undefined);
  assert.deepEqual(wheels(run), [
    [140, 699, 0, 700],
    [140, 699, 0, 700],
  ]);
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded"), []);
});

test("scroll with a ref whose center is in view under another node, as in a scroll box that clips it, runs DOM.scrollIntoViewIfNeeded with method fallback", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = [100, 2000, 80, 40];
  page.docs.top.nodes.push({ backend: 20, box: [0, 1500, 1000, 1000], name: "DIV" }); // Paints over the button.
  const run = await bootAct(t, page, { row: SCROLL_ROW });
  await read(run);

  const response = await act(run, "scroll", { action: "scroll", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.method, "fallback");
  assert.equal(wheels(run).length, 2, "the wheel steps brought the center into the viewport");
  const methods = sent(run).map(({ method }) => method);
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }]);
  assert.ok(methods.indexOf("DOM.scrollIntoViewIfNeeded") > methods.lastIndexOf("DOM.getNodeForLocation"), "after the hit test");
});

test("scroll with a ref that has no box gives the not-visible bad_args, and no wheel goes out", async (t) => {
  const page = basePage();
  page.docs.top.nodes[1].box = null;
  const run = await bootAct(t, page, { row: SCROLL_ROW });
  await read(run);

  const response = await act(run, "scroll", { action: "scroll", ref: "e1" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "e1 is not visible.",
    fix: "e1 is not visible. Call read_page again.",
    source: "builtin",
  });
  assert.deepEqual(run.mouse, []);
});

// The options of m2/select.html, by value and label.
const FRUIT = [
  { value: "apple", label: "Apple" },
  { value: "banana", label: "Banana" },
  { value: "blood-orange", label: "Blood orange" },
  { value: "cherry", label: "Cherry" },
];

// `pressed` has the clock time of each key press (a keyDown with text).
type SelectPage = Page & { chosen: string; pressed: number[] };

// basePage with the list "Fruit" (e2): a <select> at (100, 300) with the options of
// FRUIT, "Banana" with white space around its text, "Blood orange" in an <optgroup>,
// and "Cherry" by its label attribute over the text "Red cherry". The tree shows the
// label of the chosen option as the value of the combobox, "Apple" at first.
function selectPage(): SelectPage {
  const page = basePage() as SelectPage;
  page.chosen = "Apple";
  page.docs.top.nodes.push(
    { backend: 80, box: [100, 300, 200, 30], name: "SELECT", kids: [81, 83, 85, 88] },
    { backend: 81, name: "OPTION", attrs: { value: "apple" }, kids: [82] },
    { backend: 82, name: "#text", text: "Apple" },
    { backend: 83, name: "OPTION", attrs: { value: "banana" }, kids: [84] },
    { backend: 84, name: "#text", text: "\n  Banana  " },
    { backend: 85, name: "OPTGROUP", attrs: { label: "Citrus" }, kids: [86] },
    { backend: 86, name: "OPTION", attrs: { value: "blood-orange" }, kids: [87] },
    { backend: 87, name: "#text", text: "Blood orange" },
    { backend: 88, name: "OPTION", attrs: { value: "cherry", label: "Cherry" }, kids: [89] },
    { backend: 89, name: "#text", text: "Red cherry" },
  );
  page.trees.top = () =>
    root(node("button", { name: "Press me", backend: 10 }), node("combobox", { name: "Fruit", backend: 80, value: page.chosen }));
  return page;
}

// The type-ahead pause of Chrome: a key press more than this after the one before starts
// a new text. Chrome 158 went on with the text at a gap of 935 ms and started a new one
// at each gap from 1009 ms (the record of #199), so the fake takes 1010 ms, just above
// the upper bound.
const CHROME_PAUSE_MS = 1010;

// A fake type-ahead, on the fake clock: each keyDown with text adds to the typed text, and
// the first option whose label starts with it, in any case, is chosen (the I8 record).
// As in Chrome, only a pause of more than CHROME_PAUSE_MS since the last key press
// starts a new text, and DOM.focus on the focused <select> does not (the record of
// #199). It keeps the time of each key press in `page.pressed`.
async function bootSelect(t: TestContext, page = selectPage()) {
  page.pressed = [];
  const run = await bootAct(t, page, { row: SELECT_ROW, clock: true });
  const { results } = run.chrome.debugger;
  let typed = "";
  results.set(KEY, (_target: any, params: any) => {
    if (params.type !== "keyDown" || params.text === undefined) return {};
    const now = Date.now();
    if (page.pressed.length === 0 || now - page.pressed.at(-1)! > CHROME_PAUSE_MS) typed = "";
    page.pressed.push(now);
    typed += params.text;
    const found = FRUIT.find(({ label }) => label.toLowerCase().startsWith(typed.toLowerCase()));
    if (found !== undefined) page.chosen = found.label;
    return {};
  });
  return run;
}

function keyDowns(run: Run) {
  return keyInput(run).filter(({ params }) => params.type === "keyDown");
}

test("HOP UC14 select Banana sends DOM.focus on the <select>, then a keyDown and a keyUp for each character of Banana on the top session, and the result has method keys", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  await read(run);

  const response = await act(run, "select", { action: "select", ref: "e2", option: "Banana" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.method, "keys");
  assert.equal(page.chosen, "Banana");
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: undefined, params: { backendNodeId: 80 } },
  ]);
  assert.deepEqual(keyInput(run).map(({ params }) => params), [
    ...pressOf("B", "KeyB", 66, 8),
    ...pressOf("a", "KeyA", 65),
    ...pressOf("n", "KeyN", 78),
    ...pressOf("a", "KeyA", 65),
    ...pressOf("n", "KeyN", 78),
    ...pressOf("a", "KeyA", 65),
  ]);
  assert.ok(keyInput(run).every(({ sessionId }) => sessionId === undefined), "the keys go to the top session");
  const methods = sent(run).map(({ method }) => method);
  assert.ok(methods.indexOf("DOM.describeNode") < methods.indexOf(FOCUS_NODE));
  assert.ok(methods.indexOf(FOCUS_NODE) < methods.indexOf(KEY));
  assert.deepEqual(run.mouse, [], "no mouse event, box, or hit test");
});

test("UC14 select Blood orange sends the key events of the whole label, with its space, and the value of an option types its label", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  await read(run);

  const blood = await act(run, "blood", { action: "select", ref: "e2", option: "Blood orange" });
  const typed = keyDowns(run).map(({ params }) => params.key);
  const space = keyDowns(run)[5].params;
  const before = keyInput(run).length;
  const cherry = await act(run, "cherry", { action: "select", ref: "e2", option: "cherry" });

  assert.equal(blood.ok, true, JSON.stringify(blood.error));
  assert.deepEqual(typed, [..."Blood orange"]);
  assert.deepEqual(space, { type: "keyDown", key: " ", code: "Space", windowsVirtualKeyCode: 32, modifiers: 0, text: " ", unmodifiedText: " " });
  assert.equal(blood.result.result.method, "keys");
  assert.equal(cherry.ok, true, JSON.stringify(cherry.error));
  assert.deepEqual(
    keyInput(run).slice(before).filter(({ params }) => params.type === "keyDown").map(({ params }) => params.key),
    [..."Cherry"],
    "the label attribute, not the text",
  );
});

test("HOP UC14 two selects with no time between them choose Banana, then Blood orange, because the second waits out the type-ahead pause since the last key press (#199)", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  const { TYPE_AHEAD_MS } = run.mods.keys;
  await read(run);

  const banana = await act(run, "banana", { action: "select", ref: "e2", option: "Banana" });
  assert.equal(page.chosen, "Banana");
  const lastBanana = page.pressed.at(-1)!;
  const next = run.clock.now;
  const before = sent(run).length;
  const blood = await act(run, "blood", { action: "select", ref: "e2", option: "Blood orange" });

  assert.equal(banana.ok, true, JSON.stringify(banana.error));
  assert.equal(blood.ok, true, JSON.stringify(blood.error));
  assert.equal(blood.result.result.method, "keys");
  assert.equal(page.chosen, "Blood orange");
  assert.ok(next - lastBanana < CHROME_PAUSE_MS, "the second act comes inside the pause of Chrome");
  assert.equal(page.pressed.length, 6 + 12);
  assert.equal(page.pressed[6] - lastBanana, TYPE_AHEAD_MS, "the first key of the second act");
  assert.deepEqual(
    sent(run).slice(before).map(({ method }) => method).filter((method) => method !== KEY && method !== TREE),
    [FOCUS, "DOM.describeNode", FOCUS_NODE, FOCUS],
    "the wait sends no command",
  );
});

test("a select after a key press of act key on the tab waits out the pause, and an act key with Meta makes no key press", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  const { TYPE_AHEAD_MS } = run.mods.keys;
  await read(run);

  const meta = await act(run, "meta", { action: "key", key: "a", modifiers: ["Meta"] });
  const start = run.clock.now;
  const cherry = await act(run, "cherry", { action: "select", ref: "e2", option: "Cherry" });
  assert.equal(page.pressed[0], start, "a key with Meta types nothing, so the select sends at once");
  const z = await act(run, "z", { action: "key", key: "z" });
  const pressedZ = page.pressed.at(-1)!;
  const banana = await act(run, "banana", { action: "select", ref: "e2", option: "Banana" });

  for (const response of [meta, cherry, z, banana]) assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(page.pressed.length, 6 + 1 + 6);
  assert.equal(page.pressed[7] - pressedZ, TYPE_AHEAD_MS);
  assert.equal(page.chosen, "Banana", "the keys did not continue the text z");
});

test("a first select of a tab, and a select after the pause, send the keys at once", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  const { TYPE_AHEAD_MS } = run.mods.keys;
  await read(run);

  const first = run.clock.now;
  const banana = await act(run, "banana", { action: "select", ref: "e2", option: "Banana" });
  await jump(run, TYPE_AHEAD_MS);
  const later = run.clock.now;
  const cherry = await act(run, "cherry", { action: "select", ref: "e2", option: "Cherry" });

  assert.equal(banana.ok, true, JSON.stringify(banana.error));
  assert.equal(cherry.ok, true, JSON.stringify(cherry.error));
  assert.equal(page.pressed[0], first);
  assert.equal(page.pressed[6], later);
  assert.equal(page.chosen, "Cherry");
});

test("a key press whose keyDown fails still counts, so the select after it waits out the pause", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  const { TYPE_AHEAD_MS } = run.mods.keys;
  const { results } = run.chrome.debugger;
  const typeAhead = results.get(KEY) as any;
  results.set(KEY, (target: any, params: any) => {
    typeAhead(target, params);
    if (params.text === "z") throw chromeFailure("Internal error", "json");
    return {};
  });
  await read(run);

  const z = await act(run, "z", { action: "key", key: "z" });
  const pressedZ = page.pressed.at(-1)!;
  const banana = await act(run, "banana", { action: "select", ref: "e2", option: "Banana" });

  assert.equal(z.ok, false);
  assert.equal(banana.ok, true, JSON.stringify(banana.error));
  assert.equal(page.pressed[1] - pressedZ, TYPE_AHEAD_MS);
  assert.equal(page.chosen, "Banana");
});

test("the reset of a tab drops the time of its last key press", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  await read(run);

  await act(run, "banana", { action: "select", ref: "e2", option: "Banana" });
  assert.ok(run.mods.keys.typeAheadLeft(TAB) > 0);
  run.mods.cdp.resetTab(TAB);

  assert.equal(run.mods.keys.typeAheadLeft(TAB), 0);
});

test("a clock set back after a key press leaves at most the whole type-ahead pause", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  const { TYPE_AHEAD_MS, typeAheadLeft } = run.mods.keys;
  await read(run);
  await jump(run, 500);

  await act(run, "banana", { action: "select", ref: "e2", option: "Banana" });
  const now = Date.now();
  assert.ok(page.pressed.at(-1)! >= 500);
  t.mock.timers.setTime(0); // The clock goes back 500 ms or more.
  const left = typeAheadLeft(TAB);
  t.mock.timers.setTime(now); // And forward again, so the timers of the worker keep their times.

  assert.equal(left, TYPE_AHEAD_MS);
});

test("HOP select on a <select> in a frame sends DOM.describeNode and DOM.focus in the frame session, and the keys go to the top session", async (t) => {
  const page = framePage() as SelectPage;
  page.chosen = "Apple";
  page.docs.s1.nodes.push(
    { backend: 65, box: [50, 100, 200, 30], name: "SELECT", kids: [66, 68] },
    { backend: 66, name: "OPTION", attrs: { value: "apple" }, kids: [67] },
    { backend: 67, name: "#text", text: "Apple" },
    { backend: 68, name: "OPTION", attrs: { value: "banana" }, kids: [69] },
    { backend: 69, name: "#text", text: "Banana" },
  );
  page.trees.s1 = () =>
    rootAt(FRAME_URL, node("button", { name: "In frame", backend: 60 }), node("combobox", { name: "Fruit", backend: 65, value: page.chosen }));
  const run = await bootSelect(t, page);
  await attachFrame(run, "s1", FRAME_URL);
  assert.deepEqual((await read(run)).result.page.items[2], { ref: "e3", role: "combobox", name: "Fruit", value: "Apple", frame: "f1" });

  const response = await act(run, "select", { action: "select", ref: "e3", option: "Banana" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.method, "keys");
  assert.equal(page.chosen, "Banana");
  assert.deepEqual(sent(run, "DOM.describeNode").map(({ sessionId }) => sessionId), ["s1"]);
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: "s1", params: { backendNodeId: 65 } },
  ]);
  assert.equal(keyDowns(run).length, 6);
  assert.ok(keyInput(run).every(({ sessionId }) => sessionId === undefined), "the keys go to the top session");
});

test("select of the option that the tree shows already sends DOM.focus and no key, because type-ahead moves off it at the first key", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  await read(run);

  const response = await act(run, "apple", { action: "select", ref: "e2", option: "apple" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.result.result.method, "keys");
  assert.equal(sent(run, FOCUS_NODE).length, 1);
  assert.deepEqual(keyInput(run), []);
  assert.equal(page.chosen, "Apple");
});

test("select refuses an option that type-ahead cannot single out: a label that another option has in another case, no label, and the same first 200 code points", async (t) => {
  const page = selectPage();
  const legal = "Terms ".repeat(40); // 240 code points, the same for both options up to their ends.
  page.docs.top.nodes[3].kids!.push(90, 92, 93, 95);
  page.docs.top.nodes.push(
    { backend: 90, name: "OPTION", attrs: { value: "apple-2" }, kids: [91] },
    { backend: 91, name: "#text", text: "APPLE" },
    { backend: 92, name: "OPTION", attrs: { value: "none" } },
    { backend: 93, name: "OPTION", attrs: { value: "terms-a" }, kids: [94] },
    { backend: 94, name: "#text", text: `${legal}A` },
    { backend: 95, name: "OPTION", attrs: { value: "terms-b" }, kids: [96] },
    { backend: 96, name: "#text", text: `${legal}B` },
  );
  const run = await bootSelect(t, page);
  await read(run);

  const twin = await act(run, "twin", { action: "select", ref: "e2", option: "apple-2" });
  const empty = await act(run, "empty", { action: "select", ref: "e2", option: "none" });
  const long = await act(run, "long", { action: "select", ref: "e2", option: "terms-b" });

  const untypable = {
    code: "bad_args",
    message: "Type-ahead cannot choose that option.",
    fix: "That option of e2 has no label, or another option has the same label. Tell the user.",
    source: "builtin",
  };
  assert.deepEqual(twin.error, untypable);
  assert.deepEqual(empty.error, untypable);
  assert.deepEqual(long.error, untypable);
  assert.deepEqual(sent(run, FOCUS_NODE), []);
  assert.deepEqual(keyInput(run), []);
});

test("a label over 200 code points matches the value of the tree, which is cut at 200 code points before its white space collapses", async (t) => {
  const page = selectPage();
  const tail = "a".repeat(300);
  page.docs.top.nodes[3].kids!.push(90);
  page.docs.top.nodes.push(
    { backend: 90, name: "OPTION", attrs: { value: "long" }, kids: [91] },
    { backend: 91, name: "#text", text: `Long   ${tail}` },
  );
  const run = await bootSelect(t, page);
  run.chrome.debugger.results.set(KEY, () => {
    page.chosen = `Long   ${tail}`; // The tree keeps the white space of the text.
    return {};
  });
  await read(run);

  const response = await act(run, "long", { action: "select", ref: "e2", option: "long" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(keyDowns(run).length, 305, "the collapsed label");
});

test("UC37 select on a button gives bad_args that names button and find, and no key goes out", async (t) => {
  const run = await bootSelect(t);
  await read(run);

  const response = await act(run, "button", { action: "select", ref: "e1", option: "Banana" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "e1 is a button.",
    fix: "e1 is a button. select needs a <select> list. Call find to get one.",
    source: "builtin",
  });
  assert.deepEqual(sent(run, FOCUS_NODE), []);
  assert.deepEqual(keyInput(run), []);
});

test("select with an option that no label or value matches gives bad_args with the exact fix, and no key goes out", async (t) => {
  const run = await bootSelect(t);
  await read(run);

  const response = await act(run, "kiwi", { action: "select", ref: "e2", option: "Kiwi" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "No option has that label.",
    fix: "No option has that label. Call read_page with filter all.",
    source: "builtin",
  });
  assert.deepEqual(sent(run, FOCUS_NODE), []);
  assert.deepEqual(keyInput(run), []);
});

test("a select whose tree shows another option after the keys gives bad_args", async (t) => {
  const run = await bootSelect(t);
  run.chrome.debugger.results.set(KEY, () => ({})); // The type-ahead chooses nothing.
  await read(run);

  const response = await act(run, "select", { action: "select", ref: "e2", option: "Banana" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "e2 shows another option.",
    fix: "e2 did not take that option. Call read_page with filter all.",
    source: "builtin",
  });
  assert.equal(keyDowns(run).length, 6, "the keys went out");
});

// basePage with the drop zone "Drop zone" (e2), a <div> at (500, 400), 200 by 100, so
// its center is (600, 450).
function dragPage(): Page {
  const page = basePage();
  page.docs.top.nodes.push({ backend: 90, box: [500, 400, 200, 100], name: "DIV" });
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("generic", { name: "Drop zone", backend: 90 }));
  return page;
}

function mouseSteps(run: Run) {
  return run.mouse.map(({ type, button, buttons, x, y }) => [type, button, buttons, x, y]);
}

test("HOP UC15 drag from a ref to a ref hit tests both ends, then sends the path, a press, 10 moves with button left and buttons 1, and a release at the target", async (t) => {
  const run = await bootAct(t, dragPage(), { row: DRAG_ROW });
  await read(run);

  const response = await act(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const path = [1, 2, 3, 4, 5].map((step) => ["mouseMoved", "none", 0, 28 * step, 24 * step]);
  const drag = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map((step) => ["mouseMoved", "left", 1, 140 + 46 * step, 120 + 33 * step]);
  assert.deepEqual(mouseSteps(run), [
    ...path,
    ["mousePressed", "left", 1, 140, 120],
    ...drag,
    ["mouseReleased", "left", 0, 600, 450],
  ]);
  const moves = run.mouse.slice(6, 16).map(({ at }) => at);
  assert.deepEqual(moves.slice(1).map((at, index) => at - moves[index]), Array(9).fill(15), "15 ms apart");
  const methods = sent(run).map(({ method }) => method);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [
    { x: 140, y: 120 },
    { x: 600, y: 450 },
  ]);
  assert.ok(methods.lastIndexOf("DOM.getNodeForLocation") < methods.indexOf(MOUSE), "both hit tests come before any input");
  assert.equal(run.mods.input.isDragging(TAB), false);
  assert.deepEqual(run.mods.input.buttonsDown(TAB), []);
});

test("drag from a point to a to_point presses at the point and releases at the to_point", async (t) => {
  const run = await bootAct(t, dragPage(), { row: DRAG_ROW });

  const response = await act(run, "drag", { action: "drag", point: { x: 140, y: 120 }, to_point: { x: 600, y: 450 } });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 140, y: 120 },
    { x: 600, y: 450 },
  ]);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [
    { x: 140, y: 120 },
    { x: 600, y: 450 },
  ]);
});

test("drag onto a covered target gives covered, and no mouse event goes out", async (t) => {
  const page = dragPage();
  page.docs.top.nodes.push({ backend: 95, box: [450, 350, 300, 200], name: "DIV" });
  const run = await bootAct(t, page, { row: DRAG_ROW });
  await read(run);

  const response = await act(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.equal(response.error.code, "covered");
  assert.deepEqual(run.mouse, []);
  assert.equal(run.mods.input.isDragging(TAB), false);
});

// m2/drag.html (#458): the StaticText "Drag item" (e1, the text node 81) in the <div> 80,
// and the StaticText "Drop zone" (e2, the text node 83) in the <div> 82, whose role is group.
// DOM.getNodeForLocation gives the parent of a hit text node, so each <div> comes after its
// text and paints over it in the fake. The <div> 82 holds a second text node (84), as a
// <div> with text around a <b> does.
function textDragPage(): Page {
  const page = basePage();
  page.docs.top.nodes.push(
    { backend: 81, box: [110, 300, 60, 20], name: "#text", text: "Drag item" },
    { backend: 80, box: [100, 290, 140, 40], name: "DIV", attrs: { id: "item", draggable: "true" }, kids: [81] },
    { backend: 83, box: [510, 410, 60, 20], name: "#text", text: "Drop zone" },
    { backend: 84, box: [580, 410, 60, 20], name: "#text", text: "here" },
    { backend: 82, box: [500, 400, 200, 120], name: "DIV", attrs: { id: "zone" }, kids: [83, 84] },
  );
  page.trees.top = root(
    node("generic", { backend: 80, kids: [node("StaticText", { name: "Drag item", backend: 81 })] }),
    node("group", { backend: 82, kids: [node("StaticText", { name: "Drop zone", backend: 83 }), node("StaticText", { name: "here", backend: 84 })] }),
  );
  return page;
}

test("HOP #458 a drag between two StaticText refs of m2/drag.html, whose hits are the parents of the text nodes, gives no covered and releases at the center of the target text", async (t) => {
  const run = await bootAct(t, textDragPage(), { row: DRAG_ROW });
  const items = (await read(run)).result.page.items;
  assert.deepEqual(items.slice(0, 2), [
    { ref: "e1", role: "StaticText", name: "Drag item" },
    { ref: "e2", role: "StaticText", name: "Drop zone" },
  ]);

  const response = await act(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").map(({ params }) => params), [
    { x: 140, y: 310 },
    { x: 540, y: 420 },
  ]);
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 140, y: 310 },
    { x: 540, y: 420 },
  ]);
});

// A real cover of a StaticText ref still gives covered (spec 17.3, Click, item 2): a <div> with
// its own text over the text, and a shadow host whose second text node a <slot> of a cover holds.
for (const [name, cover, role] of [
  ["a <div> with its own text over the text", (page: Page) => {
    page.docs.top.nodes.push(
      { backend: 86, box: [100, 295, 200, 30], name: "#text", text: "Ad" },
      { backend: 85, box: [100, 290, 200, 40], name: "DIV", kids: [86] },
    );
  }, "div"],
  ["a host of the text whose other text node a <slot> of a cover holds", (page: Page) => {
    nodeAt(page, 80).kids = [81, 86];
    nodeAt(page, 80).shadow = 87;
    page.docs.top.nodes.push(
      { backend: 86, name: "#text", text: "Ad" },
      { backend: 87, name: "#document-fragment", kids: [88, 89] },
      { backend: 88, name: "SLOT", slotted: [81] },
      { backend: 89, name: "DIV", kids: [79] },
      { backend: 79, name: "SLOT", attrs: { name: "ad" }, slotted: [86] },
    );
  }, "generic"],
] as const) {
  test(`#458 ${name} gives covered for a StaticText ref, and no mouse event goes out`, async (t) => {
    const page = textDragPage();
    cover(page);
    const run = await bootAct(t, page, { row: DRAG_ROW });
    await read(run);

    const response = await act(run, "covered", { action: "drag", ref: "e1", to_ref: "e2" });

    assert.deepEqual(response.error, COVERED);
    assert.equal(response.page.cover.role, role);
    assert.deepEqual(run.mouse, []);
  });
}

test("a scroll for the target of a drag aims the source again, and the press goes to its new place", async (t) => {
  const page = dragPage();
  page.docs.top.nodes[1].box = [100, 600, 80, 40]; // Center (140, 620).
  page.docs.top.nodes[2].box = [104, 604, 20, 20];
  page.docs.top.nodes[3].box = [500, 880, 200, 40]; // Center (600, 900), under the viewport.
  const run = await bootAct(t, page, { row: DRAG_ROW });
  await read(run);

  const response = await act(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(wheels(run), [[600, 699, 0, 550]]);
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 140, y: 70 },
    { x: 600, y: 350 },
  ]);
});

test("a drag whose ends are not in view together gives bad_args, and no press goes out", async (t) => {
  const page = dragPage();
  page.docs.top.nodes[3].box = [500, 1880, 200, 40]; // Center (600, 1900).
  const run = await bootAct(t, page, { row: DRAG_ROW });
  await read(run);

  const ref = await act(run, "ref", { action: "drag", ref: "e1", to_ref: "e2" });
  const scrolled = wheels(run);
  run.docs.top.scrollY = 0;
  const point = await act(run, "point", { action: "drag", point: { x: 140, y: 120 }, to_ref: "e2" });

  const apart = {
    code: "bad_args",
    message: "The two ends of the drag are not in view together.",
    fix: "The two ends of the drag are not in view together. Drag to a target that is in view with the source.",
    source: "builtin",
  };
  assert.deepEqual(ref.error, apart);
  assert.deepEqual(scrolled, Array(2).fill([600, 699, 0, 700]), "the scroll for the target, and none back to the source");
  assert.deepEqual(point.error, apart);
  assert.deepEqual(presses(run), []);
  assert.deepEqual(run.mouse.filter(({ type }) => type === "mouseMoved"), []);
});

test("a source that loses its box at the scroll for the target gives the not-visible bad_args, and no press goes out", async (t) => {
  const page = dragPage();
  page.docs.top.nodes[1].box = [100, 600, 80, 40];
  page.docs.top.nodes[3].box = [500, 880, 200, 40];
  const run = await bootAct(t, page, {
    row: DRAG_ROW,
    page: { onMouse: ({ type }) => void (type === "mouseWheel" && (page.docs.top.nodes[1].box = null)) },
  });
  await read(run);

  const response = await act(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.deepEqual(response.error, {
    code: "bad_args",
    message: "e1 is not visible.",
    fix: "e1 is not visible. Call read_page again.",
    source: "builtin",
  });
  assert.deepEqual(presses(run), []);
});

test("a source that a cover hides at the scroll for the target gives covered, with no DOM.scrollIntoViewIfNeeded, because the source gets no scroll then", async (t) => {
  const page = dragPage();
  page.docs.top.nodes[1].box = [100, 600, 80, 40];
  page.docs.top.nodes[2].box = [104, 604, 20, 20];
  page.docs.top.nodes[3].box = [500, 880, 200, 40];
  const cover: FakeNode = { backend: 95, box: [0, 550, 1000, 100], name: "DIV" };
  const run = await bootAct(t, page, {
    row: DRAG_ROW,
    page: { onMouse: ({ type }) => void (type === "mouseWheel" && page.docs.top.nodes.push(cover)) },
  });
  await read(run);

  const response = await act(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(wheels(run), [[600, 699, 0, 550]]);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.params, { x: 140, y: 620 }, "the source aimed again");
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded"), []);
  assert.deepEqual(presses(run), []);
});

test("drag gets the scroll-box rule at each end: a to_ref and then a ref that a scroll box clips get DOM.scrollIntoViewIfNeeded, and the drag goes between the new places", async (t) => {
  const run = await bootAct(t, boxPage(dragPage()), { row: DRAG_ROW });
  await read(run);

  const into = await act(run, "into", { action: "drag", ref: "e2", to_ref: "e1" });
  const intoSteps = { wheels: wheels(run), presses: presses(run).map(pointOf) };
  run.mouse.length = 0;
  run.docs.top.nodes[1].scrollTop = 0;
  const out = await act(run, "out", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.equal(into.ok, true, JSON.stringify(into.error));
  assert.deepEqual(intoSteps, {
    wheels: [[49, 699, 0, 679]],
    presses: [
      { x: 600, y: 450 },
      { x: 49, y: 140 },
    ],
  });
  assert.equal(out.ok, true, JSON.stringify(out.error));
  assert.deepEqual(wheels(run), [[49, 699, 0, 679]]);
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 49, y: 140 },
    { x: 600, y: 450 },
  ]);
  assert.deepEqual(sent(run, "DOM.scrollIntoViewIfNeeded").map(({ params }) => params), [{ backendNodeId: 10 }, { backendNodeId: 10 }]);
});

test("the drag state is on from the press, a Cancel during the drag clears it, and the act ends with debugger_detached", async (t) => {
  const run = await bootAct(t, dragPage(), { row: DRAG_ROW });
  await read(run);
  const { isDragging } = run.mods.input;

  deliver(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });
  await flush();
  await advance(run, 60); // The path to the source.
  assert.equal(isDragging(TAB), false, "not before the press");
  await advance(run, 50); // The press at 75 ms, then two moves.
  assert.equal(isDragging(TAB), true);
  run.chrome.debugger.lose(TAB, "canceled_by_user");
  await flush();

  assert.equal(responseTo(run.port, "drag").error.code, "debugger_detached");
  assert.equal(isDragging(TAB), false);
  await advance(run, 200);
  assert.equal(isDragging(TAB), false, "the ended handler leaves no drag state");
});

test("a dialog during the moves of a drag ends the act with the dialog, and the drag state goes off with the button still down", async (t) => {
  const run = await bootAct(t, dragPage(), { row: DRAG_ROW });
  const dialog = dialogs(run);
  await read(run);
  const { results } = run.chrome.debugger;
  const base = results.get(MOUSE) as any;
  let moves = 0;
  results.set(MOUSE, (target: any, params: any) => {
    if (params.type === "mouseMoved" && params.buttons === 1 && ++moves === 3) dialog.open("alert", "Hi");
    return base(target, params);
  });

  const response = await act(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });

  assert.equal(response.result.result.dialog, "alert");
  assert.equal(run.mouse.filter(({ type, buttons }) => type === "mouseMoved" && buttons === 1).length, 3, "no move after the dialog");
  assert.equal(run.mods.input.isDragging(TAB), false);
  assert.deepEqual(run.mods.input.buttonsDown(TAB), ["left"], "Stop still releases it");
});

test("UC34 a Stop during an act drag sends mouseReleased, then Input.cancelDragging, before the detach, and the drag ends with stopped", async (t) => {
  const run = await bootAct(t, dragPage(), { row: DRAG_ROW });
  await read(run);
  deliver(run, "drag", { action: "drag", ref: "e1", to_ref: "e2" });
  await flush();
  await advance(run, 110); // The press at 75 ms, then two moves.
  assert.equal(run.mods.input.isDragging(TAB), true);
  const from = run.chrome.debugger.log.length;
  const pointer = run.mods.input.pointerAt(TAB);

  run.chrome.commands.press();
  await flush();

  assert.equal(responseTo(run.port, "drag").error.code, "stopped");
  assert.deepEqual(stepsAfter(run, from), [MOUSE, "Input.cancelDragging", FOCUS, "detach"]);
  const release = run.mouse.at(-1)!;
  assert.deepEqual([release.type, release.button, release.buttons, pointOf(release)], ["mouseReleased", "left", 0, pointer]);
  assert.equal(run.mods.input.isDragging(TAB), false);
  const sentBefore = run.mouse.length;
  await advance(run, 200);
  assert.equal(run.mouse.length, sentBefore, "the handler sends no more input");
});

// --- navigate link_click (#137; spec 18, item 9.2, and spec 17.3, Guard, item 2, and
// its record of #137, with A17 of #264: the site of the page needs a saved answer). The fake
// page is the top document of m2/nav.html, and each navigate carries quiet_ms as the daemon
// sends it (D18). Each test checks that every command is in the row `navigate link_click` of
// spec 17.3, CDP.

const NAVIGATE = "Page.navigate";
const NAV_URL = "http://127.0.0.1:8765/m2/nav.html";
const viaUrl = (via: string) => `http://127.0.0.1:8765/m2/nav_target.html?via=${via}`;
const PLAIN_URL = viaUrl("plain");
const BLANK_URL = viaUrl("nav-blank");
const COVERED_URL = viaUrl("covered");
const TARGET_TITLE = "LBA nav_target";
// The click commands and the M1 navigate commands.
const NAV_ROW = [...CLICK_ROW, NAVIGATE, "Page.getNavigationHistory", "Page.navigateToHistoryEntry"];

function link(name: string, backend: number, url: string): Shape {
  return node("link", { name, backend, props: [prop("url", url)] });
}

// The links of m2/nav.html: "Plain link" (e1) at (8, 16), 70 by 18, so its center is
// (43, 25), with the attributes `attrs`; "New tab link" (e2) with target=_blank; and
// "Covered link" (e3) at (40, 240), under the band link-cover (0, 200, 1000 by 100).
function navPage(attrs: Record<string, string> = {}): Page {
  return {
    docs: {
      top: {
        width: 1000,
        height: 700,
        nodes: [
          { backend: 2, box: [0, 0, 1000, 700], name: "BODY" },
          { backend: 10, box: [8, 16, 70, 18], name: "A", attrs },
          { backend: 12, box: [8, 50, 100, 18], name: "A", attrs: { target: "_blank" } },
          { backend: 14, box: [40, 240, 90, 18], name: "A" },
          { backend: 16, box: [0, 200, 1000, 100], name: "DIV" },
        ],
      },
    },
    trees: {
      top: rootAt(NAV_URL, link("Plain link", 10, PLAIN_URL), link("New tab link", 12, BLANK_URL), link("Covered link", 14, COVERED_URL)),
    },
  };
}

// bootLink boots TAB at `url`, complete, with its tree read. Page.navigate loads its
// url as Chrome would (the fake never moves a tab on a command), and `onMouse` runs at
// each mouse event, as a script of the page. `sites` is the list site_always, as in bootAct.
async function bootLink(
  t: TestContext,
  page = navPage(),
  { url = NAV_URL, onMouse, sites }: { url?: string; onMouse?: (params: any) => void; sites?: string[] } = {},
) {
  const run = await bootAct(t, page, { url, row: NAV_ROW, page: { onMouse }, sites });
  run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB)!, status: "complete", title: "LBA nav" });
  run.chrome.debugger.results.set(NAVIGATE, (_target: unknown, params: any) => {
    run.chrome.finishLoad(TAB, { url: params.url, title: TARGET_TITLE });
    return {};
  });
  await read(run);
  return run;
}

function onRelease(fn: () => void) {
  return ({ type }: { type: string }) => {
    if (type === "mouseReleased") fn();
  };
}

// The load that a link click starts: the tab ends at `url`, with the tree of the target.
function land(run: Run, page: Page, url: string) {
  run.chrome.finishLoad(TAB, { url, title: TARGET_TITLE });
  page.trees.top = rootAt(url, node("StaticText", { name: "LBA-NAV-TARGET" }));
}

// A navigate, as the daemon sends it, up to the release of its click.
async function navigateToRelease(run: Run, id: string, url: string, quiet_ms = 600) {
  run.port.deliver(request(id, "navigate", { tab_id: TAB, url, quiet_ms }));
  await flush();
  while (presses(run).length < 2) await advance(run, STEP);
}

// One navigate, with the clock moved until it answers.
async function go(run: Run, id: string, url: string, quiet_ms = 600) {
  run.port.deliver(request(id, "navigate", { tab_id: TAB, url, quiet_ms }));
  await flush();
  return answerOf(run, id);
}

function loads(run: Run) {
  return sent(run, NAVIGATE).map(({ params }) => params);
}

test("HOP UC20 navigate to the href of a link of a loopback page clicks it with the click steps inside focus emulation, sends no Page.navigate, and returns method link_click", async (t) => {
  const page = navPage();
  const run: Run = await bootLink(t, page, { onMouse: onRelease(() => land(run, page, PLAIN_URL)) });
  const from = sent(run).length;

  const response = await go(run, "nav", PLAIN_URL);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("navigate", response.result);
  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PLAIN_URL, title: TARGET_TITLE },
    result: { status: "complete", method: "link_click" },
  });
  const log = sent(run).slice(from);
  assert.deepEqual([log[0].method, log[0].params], ["DOM.describeNode", { backendNodeId: 10 }], "the target check comes first");
  assert.deepEqual([log[1].method, log[1].params], [FOCUS, { enabled: true }]);
  assert.deepEqual([log.at(-1)!.method, log.at(-1)!.params], [FOCUS, { enabled: false }]);
  assert.deepEqual(
    run.mouse.map(({ type }) => type),
    ["mouseMoved", "mouseMoved", "mouseMoved", "mouseMoved", "mouseMoved", "mousePressed", "mouseReleased"],
  );
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 43, y: 25 },
    { x: 43, y: 25 },
  ]);
  const methods = log.map(({ method }) => method);
  assert.ok(methods.lastIndexOf(TREE) > methods.lastIndexOf(MOUSE), "the quiet wait after the release");
  assert.deepEqual(loads(run), []);
  assert.equal(response.cdp.includes(MOUSE), true);
  assert.equal(response.cdp.includes(NAVIGATE), false);
});

for (const target of ["", "_self", "_TOP", "_parent"]) {
  test(`a link with target ${JSON.stringify(target)} loads in its tab, so navigate clicks it with method link_click`, async (t) => {
    const page = navPage({ target });
    const run: Run = await bootLink(t, page, { onMouse: onRelease(() => land(run, page, PLAIN_URL)) });

    const response = await go(run, "nav", PLAIN_URL);

    assert.deepEqual(response.result.result, { status: "complete", method: "link_click" });
    assert.equal(presses(run).length, 2);
    assert.deepEqual(loads(run), []);
  });
}

test("a covered link gives method direct in the same call: no press goes out, focus emulation goes off, then Page.navigate loads the target once", async (t) => {
  const run = await bootLink(t);

  const response = await go(run, "nav", COVERED_URL);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("navigate", response.result);
  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: { untrusted: true, url: COVERED_URL, title: TARGET_TITLE },
    result: { status: "complete", method: "direct" },
  });
  assert.deepEqual(presses(run), []);
  assert.deepEqual(loads(run), [{ url: COVERED_URL, transitionType: "typed" }]);
  const methods = response.cdp as string[];
  assert.ok(methods.includes("DOM.getNodeForLocation"), "the hit test found the cover");
  assert.deepEqual(
    sent(run, FOCUS).map(({ params }) => params.enabled),
    [true, false],
  );
  assert.ok(methods.lastIndexOf(FOCUS) < methods.indexOf(NAVIGATE), "focus emulation is off before the load");
});

for (const [label, lands] of [
  ["another url", viaUrl("script")],
  ["the same page", undefined],
] as const) {
  test(`a link click whose quiet wait ends on ${label} gives method direct in the same call, with Page.navigate after the click`, async (t) => {
    const page = navPage();
    const run: Run = await bootLink(t, page, { onMouse: onRelease(() => lands !== undefined && land(run, page, lands)) });

    const response = await go(run, "nav", PLAIN_URL);

    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
    assert.equal(response.result.page.url, PLAIN_URL);
    assert.equal(presses(run).length, 2, "the click went out");
    assert.deepEqual(loads(run), [{ url: PLAIN_URL, transitionType: "typed" }]);
    const methods = response.cdp as string[];
    assert.ok(methods.lastIndexOf(MOUSE) < methods.indexOf(NAVIGATE));
  });
}

test("the target=_blank link of nav.html gives method direct with no Input command and no focus emulation, so the target loads once", async (t) => {
  const run = await bootLink(t);
  const from = sent(run).length;

  const response = await go(run, "nav", BLANK_URL);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
  assert.deepEqual(commands(run.chrome).slice(from), ["DOM.describeNode", NAVIGATE, ...LOAD_READS]);
  assert.deepEqual(sent(run, "DOM.describeNode").at(-1)?.params, { backendNodeId: 12 });
  assert.deepEqual(run.mouse, []);
  assert.deepEqual(loads(run), [{ url: BLANK_URL, transitionType: "typed" }]);
});

for (const [label, attrs] of [
  ["target _BLANK", { target: "_BLANK" }],
  ["target side", { target: "side" }],
  ["a download attribute, so the file is not saved twice,", { download: "" }],
] as const) {
  test(`a link with ${label} gives method direct with no Input command`, async (t) => {
    const run = await bootLink(t, navPage(attrs));
    const from = sent(run).length;

    const response = await go(run, "nav", PLAIN_URL);

    assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
    assert.deepEqual(commands(run.chrome).slice(from), ["DOM.describeNode", NAVIGATE, ...LOAD_READS]);
    assert.deepEqual(run.mouse, []);
  });
}

for (const quiet of [600, 1_200]) {
  test(`with quiet_ms ${quiet} and a tree that changes on each read, the link_click wait ends ${quiet} ms after the release`, async (t) => {
    const page = navPage();
    let count = 1;
    const run: Run = await bootLink(t, page, {
      onMouse: onRelease(() => {
        run.chrome.finishLoad(TAB, { url: PLAIN_URL, title: TARGET_TITLE });
        page.trees.top = () => rootAt(PLAIN_URL, ...buttons(...Array.from({ length: count++ }, (_, index) => `B${index}`)));
      }),
    });

    const response = await go(run, "nav", PLAIN_URL, quiet);

    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.deepEqual(response.result.result, { status: "complete", method: "link_click" });
    assert.equal(run.clock.now - presses(run).at(-1)!.at, quiet);
    assert.deepEqual(loads(run), []);
  });
}

test("a link click whose page is still loading the target after the quiet wait waits for its complete, and returns method link_click, with the quiet wait again after the load", async (t) => {
  const page = navPage();
  const run: Run = await bootLink(t, page, {
    onMouse: onRelease(() => {
      run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB)!, status: "loading", pendingUrl: PLAIN_URL });
    }),
  });

  await navigateToRelease(run, "nav", PLAIN_URL);
  await advance(run, 1_000);
  assert.equal(answered(run, "nav"), false, "the load is not complete");
  land(run, page, PLAIN_URL);
  const response = await answerOf(run, "nav");

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, { status: "complete", method: "link_click" });
  assert.equal(response.result.page.url, PLAIN_URL);
  assert.deepEqual(loads(run), []);
  // The quiet wait of the click stored a tree of before the load, so the load ends with the
  // quiet wait of #257, with no focus emulation, and its last read is the stored tree.
  assert.deepEqual(response.cdp.slice(-3), [FOCUS, TREE, TREE]);
  assert.deepEqual(run.mods.tree.tableOf(TAB).rows.map(({ name }: any) => name), ["LBA-NAV-TARGET"]);
});

test("UC20 after a navigate to a loopback page, a navigate to the href of a link of that page returns method link_click with no read_page between them (#257)", async (t) => {
  const page = navPage();
  const run: Run = await bootAct(t, page, { url: "http://127.0.0.1:8765/m2/click.html", row: NAV_ROW, page: { onMouse: onRelease(() => land(run, page, PLAIN_URL)) } });
  run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB)!, status: "complete" });
  run.chrome.debugger.results.set(NAVIGATE, (_target: unknown, params: any) => {
    run.chrome.finishLoad(TAB, { url: params.url, title: "LBA nav" });
    return {};
  });

  const first = await go(run, "first", NAV_URL);
  assert.deepEqual(first.result.result, { status: "complete", method: "direct" });
  assert.deepEqual(first.cdp, [...FIRST_ATTACH, NAVIGATE, ...LOAD_READS]);
  const second = await go(run, "second", PLAIN_URL);

  assert.equal(second.ok, true, JSON.stringify(second.error));
  assert.deepEqual(second.result.result, { status: "complete", method: "link_click" });
  assert.deepEqual(loads(run), [{ url: NAV_URL, transitionType: "typed" }], "only the first navigate loaded through Page.navigate");
  assert.equal(presses(run).length, 2);
});

// UC39 with A17 (#264): the page is on example.com, which is not on a loopback host.
const NEXT_URL = "https://example.com/next";

test("HOP UC39 UC53 on an example.com page whose site has a saved answer, navigate to the href of a matching link clicks it with Input commands, sends no Page.navigate, and returns method link_click", async (t) => {
  const page = navPage();
  page.trees.top = rootAt(EXAMPLE_URL, link("Next", 10, NEXT_URL));
  const run: Run = await bootLink(t, page, { url: EXAMPLE_URL, onMouse: onRelease(() => land(run, page, NEXT_URL)) });

  const response = await go(run, "nav", NEXT_URL);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("navigate", response.result);
  assert.deepEqual(response.result.result, { status: "complete", method: "link_click" });
  assert.equal(response.result.page.url, NEXT_URL);
  assert.equal(response.cdp.includes(MOUSE), true, "the click sends Input commands");
  assert.equal(presses(run).length, 2);
  assert.deepEqual(loads(run), []);
});

// A link to another site, so that the target has a saved answer and the step site lets the
// navigate pass, while the site of the page has none (the person removed it after the read).
test("A17 on an example.com page whose site has no saved answer, navigate to the href of a matching link goes direct with no Input command and no DOM command", async (t) => {
  const OTHER = "https://a.example/next";
  const page = navPage();
  page.trees.top = rootAt(EXAMPLE_URL, link("Other", 10, OTHER));
  const run = await bootLink(t, page, { url: EXAMPLE_URL });
  await run.mods.permStore.removeSite(AD_SITE);
  const from = sent(run).length;

  const response = await go(run, "nav", OTHER);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
  assert.deepEqual(commands(run.chrome).slice(from), [NAVIGATE, ...LOAD_READS]);
  assert.deepEqual(run.mouse, []);
  assert.deepEqual(loads(run), [{ url: OTHER, transitionType: "typed" }]);
});

test("a link click that also opens a tab from a script gives method direct in the same call, and the new tab joins the set", async (t) => {
  const page = navPage();
  let opened = 0;
  const run: Run = await bootLink(t, page, {
    onMouse: onRelease(() => {
      land(run, page, PLAIN_URL);
      opened = run.chrome.openFrom(TAB, { url: viaUrl("script") });
    }),
  });
  await sayHello(run, "hermes");

  const response = await go(run, "nav", PLAIN_URL);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
  assert.deepEqual(loads(run), [{ url: PLAIN_URL, transitionType: "typed" }]);
  assert.deepEqual(tabSets(run), { [CLIENT]: [TAB, opened] });
});

test("a link that left the page since the read gives method direct with no Input command", async (t) => {
  const run = await bootLink(t);
  run.docs.top.nodes.splice(1, 1);

  const response = await go(run, "nav", PLAIN_URL);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
  assert.deepEqual(run.mouse, []);
  assert.deepEqual(loads(run), [{ url: PLAIN_URL, transitionType: "typed" }]);
});

test("a stored link of an older document, a url with no stored link, and back give method direct or history with no DOM command", async (t) => {
  const run = await bootLink(t);
  run.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "TOP", loaderId: "L7", url: NAV_URL }, type: "Navigation" });
  await flush();
  run.chrome.debugger.results.set("Page.getNavigationHistory", { currentIndex: 1, entries: [{ id: 41 }, { id: 52 }] });
  run.chrome.debugger.results.set("Page.navigateToHistoryEntry", () => {
    run.chrome.finishLoad(TAB, { url: NAV_URL });
    return {};
  });
  const from = sent(run).length;

  const old = await go(run, "old", PLAIN_URL);
  const none = await go(run, "none", viaUrl("none"));
  const back = await go(run, "back", "back");

  assert.equal(old.result.result.method, "direct");
  assert.equal(none.result.result.method, "direct");
  assert.equal(back.result.result.method, "history");
  assert.deepEqual(commands(run.chrome).slice(from), [
    NAVIGATE,
    ...LOAD_READS,
    NAVIGATE,
    ...LOAD_READS,
    "Page.getNavigationHistory",
    "Page.navigateToHistoryEntry",
    ...LOAD_READS,
  ]);
});

test("a link in a same-process frame loads its frame, so navigate to its href gives method direct with no DOM command", async (t) => {
  const FRAME_LINK = viaUrl("frame");
  const run = await bootLink(t, samePage(rootAt(SAME_URL, link("In frame", 76, FRAME_LINK))), { url: PAGE_URL });
  await sameFrame(run);
  await advance(run, STEP); // A new id for the second read.
  const items = (await read(run)).result.page.items;
  assert.deepEqual(items.at(-1), { ref: "e3", role: "link", name: "In frame", frame: "f1" });
  const from = sent(run).length;

  const response = await go(run, "nav", FRAME_LINK);

  assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
  // Each read of the quiet wait reads the top document and the frame.
  assert.deepEqual(commands(run.chrome).slice(from), [NAVIGATE, ...LOAD_READS, ...LOAD_READS]);
});

test("a dialog that the link click opens ends navigate with dialog_open, focus emulation goes off, and no Page.navigate goes out", async (t) => {
  const page = navPage();
  let dialog: Dialogs | undefined;
  const run: Run = await bootLink(t, page, { onMouse: onRelease(() => dialog!.open("alert", "LBA-ALERT-1")) });
  dialog = dialogs(run);

  const response = await go(run, "nav", PLAIN_URL);
  await advance(run, 2_000);

  assert.equal(response.error.code, "dialog_open");
  assert.deepEqual(response.page, { untrusted: true, dialog: { type: "alert", message: "LBA-ALERT-1" } });
  assert.deepEqual(
    sent(run, FOCUS).map(({ params }) => params.enabled),
    [true, false],
  );
  assert.deepEqual(loads(run), []);
});

test("a Stop during the link_click wait ends navigate with stopped, and no Page.navigate goes out after it", async (t) => {
  const run = await bootLink(t);
  await navigateToRelease(run, "nav", PLAIN_URL, 1_500);

  run.chrome.commands.press();
  await flush();
  await advance(run, 2_000);

  assert.equal(responseTo(run.port, "nav").error.code, "stopped");
  assert.deepEqual(loads(run), []);
});

// Also on an example.com page whose site has a saved answer (A17, #264).
for (const url of [NAV_URL, EXAMPLE_URL]) {
  test(`a link to the page url itself on ${url} gives method direct with no DOM command, because the url check could not see a click that loads nothing`, async (t) => {
    const page = navPage();
    page.trees.top = rootAt(url, link("Again", 10, url));
    const run = await bootLink(t, page, { url });
    const from = sent(run).length;

    const response = await go(run, "nav", url);

    assert.deepEqual(response.result.result, { status: "complete", method: "direct" });
    assert.deepEqual(commands(run.chrome).slice(from), [NAVIGATE, ...LOAD_READS]);
    assert.deepEqual(run.mouse, []);
  });
}

test("a stale_ref of the quiet wait after the press fails navigate, and the target does not load a second time", async (t) => {
  const page = navPage();
  const run: Run = await bootLink(t, page, {
    onMouse: onRelease(() => {
      run.chrome.debugger.results.set(TREE, () => {
        throw chromeFailure("No node found for given backend id", "json");
      });
    }),
  });

  const response = await go(run, "nav", PLAIN_URL);

  assert.equal(response.error.code, "stale_ref");
  assert.equal(presses(run).length, 2, "the click went out");
  assert.deepEqual(loads(run), []);
});

// --- Protected actions in the click path (#255; spec 17.4, Protected actions, Order of the
// checks, step 9, and Policy files and block lists, item 9 (1); plan D27 to D33, D35, A2, A5,
// A25, R19). The fake page holds the targets of the m22 pages, and the fake snapshot of
// fake_page.ts gives their forms and links. Each test checks that every command is in the row
// of its action in spec 18.1, which has DOMSnapshot.captureSnapshot for a click and a drag.

const SIGNUP_URL = "http://127.0.0.1:8765/m22/signup.html";
const SHOP_CART = "https://shop.example/cart?x=1#y";
const SHOP_CHECKOUT = "https://shop.example/checkout";
const WORDS = "The name is a purchase or sign-up word.";
const PROTECTED_GRANT = { kind: "protected", rules: ["pattern"], source: "builtin", site: TOP_SITE };

// The targets, each 80 by 40 unless named: "Buy now" (10, e1) with a span (11) at (104, 104);
// "Continue" (12, e2); a div with no name (14) at (500, 100); the link "Sign up" (16, e3); a
// form (20) with a submit button with no name (21, e4), a field with `section-a cc-number` (22),
// and "Clear" with the type button (23, e5); a "Buy now" (30, e6) below the visible part; the
// links "Cart" (32, e7) and "Checkout" (34, e8) to shop.example; and the links "Blocked" (40,
// e9) and "Dot blocked" (42, e10), and a form (50) that posts to blocked.example with "Send"
// (51, e11) and "Reset form" with the type button (52, e12).
function protectedPage(url = PAGE_URL): Page {
  const box = (x: number, y: number): Box => [x, y, 80, 40];
  return {
    docs: {
      top: {
        width: 1000,
        height: 700,
        docHeight: 3000,
        url,
        nodes: [
          { backend: 2, box: [0, 0, 1000, 3000], name: "BODY", kids: [10, 12, 14, 16, 20, 30, 32, 34, 40, 42, 50] },
          { backend: 10, box: box(100, 100), name: "BUTTON", kids: [11] },
          { backend: 11, box: [104, 104, 20, 20], name: "SPAN" },
          { backend: 12, box: box(300, 100), name: "BUTTON" },
          { backend: 14, box: box(500, 100), name: "DIV" },
          { backend: 16, box: box(100, 200), name: "A", attrs: { href: "/m22/signup.html" } },
          { backend: 20, box: [0, 280, 1000, 100], name: "FORM", attrs: { action: "/m22/pay" }, kids: [21, 22, 23] },
          { backend: 21, box: box(100, 300), name: "BUTTON" },
          { backend: 22, box: box(300, 300), name: "INPUT", attrs: { autocomplete: "section-a cc-number" }, inputValue: "4111 1111 1111 1111" },
          { backend: 23, box: box(500, 300), name: "BUTTON", attrs: { type: "button" } },
          { backend: 30, box: box(100, 2000), name: "BUTTON" },
          { backend: 32, box: box(100, 400), name: "A", attrs: { href: SHOP_CART } },
          { backend: 34, box: box(300, 400), name: "A", attrs: { href: SHOP_CHECKOUT } },
          { backend: 40, box: box(100, 500), name: "A", attrs: { href: "https://blocked.example/x" } },
          { backend: 42, box: box(300, 500), name: "A", attrs: { href: "https://www.blocked.example./x" } },
          { backend: 50, box: [0, 580, 1000, 100], name: "FORM", attrs: { action: "https://blocked.example/post" }, kids: [51, 52] },
          { backend: 51, box: box(100, 600), name: "BUTTON" },
          { backend: 52, box: box(300, 600), name: "BUTTON", attrs: { type: "button" } },
        ],
      },
    },
    trees: {
      top: rootAt(
        url,
        node("button", { name: "Buy now", backend: 10 }),
        node("button", { name: "Continue", backend: 12 }),
        link("Sign up", 16, SIGNUP_URL),
        node("button", { backend: 21 }),
        node("button", { name: "Clear", backend: 23 }),
        node("button", { name: "Buy now", backend: 30 }),
        link("Cart", 32, SHOP_CART),
        link("Checkout", 34, SHOP_CHECKOUT),
        link("Blocked", 40, "https://blocked.example/x"),
        link("Dot blocked", 42, "https://www.blocked.example./x"),
        node("button", { name: "Send", backend: 51 }),
        node("button", { name: "Reset form", backend: 52 }),
      ),
    },
  };
}

async function bootProtected(t: TestContext, options: Parameters<typeof bootAct>[2] = {}, page = protectedPage(options.url)) {
  const run = await bootAct(t, page, options);
  await sayHello(run, "hermes");
  await read(run);
  return run;
}

function moves(run: Run) {
  return run.mouse.filter(({ type }) => type === "mouseMoved" || type === "mousePressed" || type === "mouseReleased");
}

function declinedTargets(run: Run) {
  return run.chrome.storage.session.data.declined_targets;
}

test("HOP a click on Buy now gives the protected prompt with the rule pattern and the source builtin, after DOM.getBoxModel and with no move or press, and after an allow the same request presses and has the grant", async (t) => {
  const run = await bootProtected(t);
  const click = { action: "click", ref: "e1" };

  const asked = await act(run, "click-1", click);

  const prompt = promptOf(asked);
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT });
  assert.ok(sent(run, "DOM.getBoxModel").length > 0, "the aim ran");
  assert.equal(sent(run, SNAPSHOT).length, 1);
  assert.deepEqual(moves(run), [], "no mouseMoved and no mousePressed before an allow");
  assert.deepEqual(sent(run, FOCUS).map(({ params }) => params).at(-1), { enabled: false }, "focus emulation is off at the prompt");

  await answer(run, prompt.id, "allow");
  const ran = await act(run, "click-2", click);

  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, PROTECTED_GRANT);
  assert.equal(presses(run).length, 2);
  validateResult("act", ran.result);
});

test("the record shows the action, the name, and the target, and the panel and the window draw it with the reason and the source lines", async (t) => {
  const run = await bootProtected(t);

  promptOf(await act(run, "button", { action: "click", ref: "e1" }));
  promptOf(await act(run, "link", { action: "double_click", ref: "e3" }));

  assert.deepEqual(
    records(run).map(({ show }) => show),
    [
      { action: "click", name: "Buy now" },
      { action: "double_click", name: "Sign up", target: "127.0.0.1:8765/m22/signup.html", target_key: SIGNUP_URL },
    ],
  );
  const window = await openPromptPage(run);
  const texts = textsOf(window.doc.body);
  assert.ok(texts.includes(`hermes wants to click "Buy now" on ${TOP_SITE}.`), texts.join(" | "));
  assert.ok(texts.includes(WORDS));
  assert.ok(texts.includes("Source: built-in rule"));
  assert.ok(texts.includes("Request 1 of 2"));
});

test("UC20 after a stored tree with Buy now, a new tree that names the same node Continue gives sticky, and another Continue clicks", async (t) => {
  const page = protectedPage();
  const run = await bootProtected(t, {}, page);
  const stored = [{ node: 10 }, { node: 16 }, { node: 30 }, { node: 34 }]; // Buy now, Sign up, Buy now, Checkout.
  assert.deepEqual(run.chrome.storage.session.data.tab_safety[TAB].sticky, stored);
  page.trees.top = rootAt(PAGE_URL, node("button", { name: "Continue", backend: 10 }), node("button", { name: "Continue", backend: 12 }));
  const renamed = await call(run, "read-renamed", "read_page", { filter: "all" });
  const [first, second] = renamed.result.page.items;
  assert.deepEqual([first.name, second.name], ["Continue", "Continue"]);
  assert.deepEqual(run.chrome.storage.session.data.tab_safety[TAB].sticky, stored, "a tree with no match writes no id");

  const sticky = promptOf(await act(run, "renamed", { action: "click", ref: first.ref }));
  assert.deepEqual(sticky.rules, ["sticky"]);
  assert.equal(sticky.source, "builtin");

  const other = await act(run, "other", { action: "click", ref: second.ref });
  assert.equal(other.ok, true, JSON.stringify(other.error));
  assert.equal(presses(run).length, 2);
});

test("UC18 a submit button with no name in a form with a cc-number field gives r_form, and the BUTTON with the type button in that form clicks", async (t) => {
  const run = await bootProtected(t);

  assert.deepEqual(promptOf(await act(run, "submit", { action: "click", ref: "e4" })).rules, ["r_form"]);

  const clear = await act(run, "clear", { action: "click", ref: "e5" });
  assert.equal(clear.ok, true, JSON.stringify(clear.error));
  assert.equal(presses(run).length, 2);
});

test("UC19 Continue on /checkout/step2 gives r_url, the link Cart gives target_path, and with two rules and an organization name one prompt has both in order with the source organization and no page string", async (t) => {
  const run = await bootProtected(t, { url: "http://127.0.0.1:8765/checkout/step2" });

  assert.deepEqual(promptOf(await act(run, "continue", { action: "click", ref: "e2" })).rules, ["r_url"]);
  assert.deepEqual(promptOf(await act(run, "cart", { action: "right_click", ref: "e7" })).rules, ["r_url", "target_path"]);
  await sayLists(run, { names: [{ text: "buy now", source: "organization" }] });

  const both = await act(run, "buy", { action: "click", ref: "e1" });

  const prompt = promptOf(both);
  assert.deepEqual(prompt.rules, ["pattern", "r_url"]);
  assert.equal(prompt.source, "organization");
  const wire = JSON.stringify(both);
  for (const text of ["Buy now", "checkout/step2", "shop.example"]) assert.equal(wire.includes(text), false, text);
  assert.deepEqual(moves(run), []);
});

test("UC19 a link to /cart on /shop gives target_path, and a link to /cartoon gives no prompt", async (t) => {
  const page = protectedPage("http://127.0.0.1:8765/shop");
  page.docs.top.nodes.push({ backend: 60, box: [500, 400, 80, 40], name: "A", attrs: { href: "/cartoon" } });
  page.docs.top.nodes[0].kids!.push(60);
  page.trees.top = rootAt("http://127.0.0.1:8765/shop", link("Continue", 32, SHOP_CART), link("Continue", 60, "http://127.0.0.1:8765/cartoon"));
  const run = await bootProtected(t, { url: "http://127.0.0.1:8765/shop" }, page);

  assert.deepEqual(promptOf(await act(run, "cart", { action: "click", ref: "e1" })).rules, ["target_path"]);
  const cartoon = await act(run, "cartoon", { action: "click", ref: "e2" });
  assert.equal(cartoon.ok, true, JSON.stringify(cartoon.error));
});

test("D35 a point on the span inside Buy now gives pattern, and a point on a node with no name and no other signal clicks", async (t) => {
  const run = await bootProtected(t);

  const span = promptOf(await act(run, "span", { action: "click", point: { x: 110, y: 110 } }));
  assert.deepEqual(span.rules, ["pattern"]);
  assert.deepEqual(sent(run, "DOM.getNodeForLocation").at(-1)?.params, { x: 110, y: 110 });
  assert.equal(records(run)[0].show.name, "Buy now");

  const plain = await act(run, "plain", { action: "click", point: { x: 540, y: 120 } });
  assert.equal(plain.ok, true, JSON.stringify(plain.error));
  assert.equal(presses(run).length, 2);
});

test("D35 a point on an icon with its own name inside Buy now gives pattern and shows Buy now", async (t) => {
  const page = protectedPage();
  page.docs.top.nodes.push({ backend: 13, box: [150, 104, 20, 20], name: "IMG" });
  page.docs.top.nodes[1].kids!.push(13);
  (page.trees.top as Shape).kids!.push(node("img", { name: "cart icon", backend: 13 }));
  const run = await bootProtected(t, {}, page);

  const icon = promptOf(await act(run, "icon", { action: "click", point: { x: 155, y: 110 } }));

  assert.deepEqual(icon.rules, ["pattern"]);
  assert.equal(records(run)[0].show.name, "Buy now");
  assert.deepEqual(moves(run), []);
});

// #620 (spec 17.4, Protected actions, item 16): a type with a point clicks the point, so the click
// rules run on the hit node and its nearest named parent before the click, as for a key with a
// point (A4). The span inside "Buy now" (11) has contenteditable, so it passes the field checks.
test("#620 a type with a point on a contenteditable span inside Buy now gives the protected prompt with pattern and no Input command before the answer, and after a decline no click and no key go out", async (t) => {
  const page = protectedPage();
  page.docs.top.nodes[2].attrs = { contenteditable: "true" };
  const run = await bootProtected(t, { extra: TYPE_ROW }, page);
  const typed = { action: "type", point: { x: 110, y: 110 }, text: "hi" };
  const input = () => sent(run).filter(({ method }) => method.startsWith("Input."));

  const prompt = promptOf(await act(run, "type-1", typed));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT });
  assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::11`, show: { action: "type", name: "Buy now" } }]);
  assert.deepEqual(input(), [], "no Input command before the answer");
  assert.deepEqual(sent(run, FOCUS).map(({ params }) => params).at(-1), { enabled: false }, "focus emulation is off at the prompt");

  await answer(run, prompt.id, "decline");
  const again = await act(run, "type-2", typed);

  assert.deepEqual(again.error, PROTECTED_DECLINED);
  assert.deepEqual(records(run), [], "the kept decline, with no new prompt");
  assert.deepEqual(input(), [], "no click and no key");
});

test("drag asks for a match at either end, and hover sends no DOMSnapshot.captureSnapshot and asks nothing", async (t) => {
  const run = await bootProtected(t, { row: DRAG_ROW });

  assert.deepEqual(promptOf(await act(run, "to-buy", { action: "drag", ref: "e2", to_ref: "e1" })).rules, ["pattern"]);
  assert.deepEqual(promptOf(await act(run, "from-buy", { action: "drag", ref: "e1", to_point: { x: 540, y: 120 } })).rules, ["pattern"]);
  assert.equal(records(run).length, 1, "the first node that matched is Buy now in both, so both calls meet one prompt");
  assert.deepEqual(moves(run), []);
  const snapshots = sent(run, SNAPSHOT).length;
  assert.equal(snapshots, 4, "one for each end");

  const hover = await act(run, "hover", { action: "hover", ref: "e1" });

  assert.equal(hover.ok, true, JSON.stringify(hover.error));
  assert.equal(sent(run, SNAPSHOT).length, snapshots);
  assert.equal(records(run).length, 1);
  assert.ok(run.mouse.some(({ type }) => type === "mouseMoved"), "the path of the hover");
});

test("a covered Buy now returns covered, opens no prompt, and writes no declined target", async (t) => {
  const page = protectedPage();
  page.docs.top.nodes.push({ backend: 70, box: [90, 90, 100, 60], name: "DIV" });
  const run = await bootProtected(t, {}, page);

  const response = await act(run, "covered", { action: "click", ref: "e1" });

  assert.deepEqual(response.error, COVERED);
  assert.deepEqual(records(run), []);
  assert.equal(sent(run, SNAPSHOT).length, 0);
  assert.equal(declinedTargets(run), undefined);
});

test("A5 a Buy now below the visible part: the aim sends its mouseWheel events, then the protected prompt comes, and no move or press went out", async (t) => {
  const run = await bootProtected(t);

  const response = await act(run, "below", { action: "click", ref: "e6" });

  assert.deepEqual(promptOf(response).rules, ["pattern"]);
  assert.ok(run.mouse.length > 0 && run.mouse.every(({ type }) => type === "mouseWheel"), run.mouse.map(({ type }) => type).join(","));
  const methods = sent(run).map(({ method }) => method);
  assert.ok(methods.indexOf(SNAPSHOT) > methods.lastIndexOf(MOUSE), "the check after the wheel");
});

test("A2 a request that ran on a site grant and ends with the protected prompt keeps the site grant, and after the allow its next send passes both checks and presses", async (t) => {
  const run = await bootAct(t, protectedPage(), { sites: [] });
  await sayHello(run, "hermes");
  await allowOnce(run, promptOf(await readAsk(run, "read-ask")).id);
  await read(run);
  const click = { action: "click", ref: "e1" };

  const site = promptOf(await act(run, "click-1", click));
  assert.equal(site.kind, "site");
  await allowOnce(run, site.id);
  const guarded = promptOf(await act(run, "click-2", click));
  assert.equal(guarded.kind, "protected");
  assert.deepEqual(run.chrome.storage.session.data.grants.map(({ kind }: { kind: string }) => kind), ["site"], "the site grant stays");
  await answer(run, guarded.id, "allow");

  const ran = await act(run, "click-3", click);

  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, PROTECTED_GRANT);
  assert.equal(presses(run).length, 2);
  assert.equal(run.chrome.storage.session.data.grants, undefined, "the response ends both grants");
});

test("UC29 a click on a link to a blocked site, also with a dot at the end of its host, returns site_blocked with the source of the entry, and no prompt and no press", async (t) => {
  const run = await bootProtected(t);
  await sayLists(run, { block: [{ host: "blocked.example", source: "user" }] });

  for (const ref of ["e9", "e10"]) {
    const response = await act(run, ref, { action: "click", ref });
    assert.deepEqual(response.error, {
      code: "site_blocked",
      message: "This site is blocked (source: user).",
      fix: "Do not open this site. Tell the user that it is blocked.",
      source: "user",
    }, ref);
  }
  assert.deepEqual(records(run), []);
  assert.deepEqual(moves(run), []);
});

test("UC29 R19 a click on the submit button of a form that posts to a blocked site returns site_blocked, and the button with the type button in that form clicks", async (t) => {
  const run = await bootProtected(t);
  await sayLists(run, { block: [{ host: "blocked.example", path: "/post", source: "organization" }] });

  const send = await act(run, "send", { action: "click", ref: "e11" });
  assert.equal(send.error.code, "site_blocked");
  assert.equal(send.error.source, "organization");
  assert.deepEqual(records(run), []);
  assert.deepEqual(moves(run), []);

  const reset = await act(run, "reset", { action: "click", ref: "e12" });
  assert.equal(reset.ok, true, JSON.stringify(reset.error));
  assert.equal(presses(run).length, 2);
});

test("D33 a decline on a link keeps its scheme, host, port, and path in declined_targets, a stopped answer keeps nothing, and the kept decline is protected_action_declined", async (t) => {
  const run = await bootProtected(t);
  const cart = { action: "click", ref: "e7" };

  const asked = promptOf(await act(run, "cart-1", cart));
  assert.deepEqual(asked.rules, ["target_path"]);
  await answer(run, asked.id, "decline");

  assert.deepEqual(declinedTargets(run), ["https://shop.example/cart"]);
  const again = await act(run, "cart-2", cart);
  assert.deepEqual(again.error, PROTECTED_DECLINED);
  assert.deepEqual(again.grant, { ...PROTECTED_GRANT, rules: ["target_path"] });

  promptOf(await act(run, "checkout", { action: "click", ref: "e8" }));
  await run.mods.promptRouter.stopPrompts();
  await flush();

  assert.deepEqual(declinedTargets(run), ["https://shop.example/cart"]);
  assert.deepEqual(moves(run), []);
});

test("a click with no match sends the mouse events of M2.1, with one DOMSnapshot.captureSnapshot before them and no DOMSnapshot.enable", async (t) => {
  const run = await bootAct(t, basePage());
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(run.mouse.map(({ type }) => type), ["mouseMoved", "mouseMoved", "mouseMoved", "mouseMoved", "mouseMoved", "mousePressed", "mouseReleased"]);
  const methods = sent(run).map(({ method }) => method);
  assert.deepEqual(methods.filter((method) => method.startsWith("DOMSnapshot.")), [SNAPSHOT]);
  assert.ok(methods.indexOf(SNAPSHOT) < methods.indexOf(MOUSE), "the read before the first mouse event");
  assert.deepEqual(sent(run, SNAPSHOT)[0].params, { computedStyles: [] });
  assert.equal(response.cdp.includes(SNAPSHOT), true, "the audit names the command");
});

test("HOP UC16 navigate to the href of a Sign up link of the page gives the protected prompt, with no press and no Page.navigate", async (t) => {
  const page = navPage();
  page.trees.top = rootAt(NAV_URL, link("Sign up", 10, SIGNUP_URL));
  const run = await bootLink(t, page);

  const response = await go(run, "nav", SIGNUP_URL);

  const prompt = promptOf(response);
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT });
  assert.deepEqual(records(run)[0].show, { action: "navigate", name: "Sign up", target: "127.0.0.1:8765/m22/signup.html", target_key: SIGNUP_URL });
  assert.deepEqual(moves(run), []);
  assert.deepEqual(loads(run), []);
  assert.deepEqual(sent(run, FOCUS).map(({ params }) => params).at(-1), { enabled: false });
});

test("a link_click to a blocked site that the pipeline let pass, as an href that the page changed, gives site_blocked and loads nothing direct", async (t) => {
  const page = navPage({ href: "https://blocked.example/x" });
  const run = await bootLink(t, page);
  await sayLists(run, { block: [{ host: "blocked.example", source: "organization" }] });

  const response = await go(run, "nav", PLAIN_URL);

  assert.equal(response.error.code, "site_blocked");
  assert.equal(response.error.source, "organization");
  assert.deepEqual(moves(run), []);
  assert.deepEqual(loads(run), []);
});

test("A25 protectedStep with keys reads a field as a submit of its form and adds its default button in one prompt, and without keys the same field passes", async (t) => {
  const run = await bootProtected(t);
  const { cdp, pipeline } = run.mods;
  run.mods.dispatch.registerTool("act", (call: any) =>
    cdp.withCall(call, async (session: unknown) => {
      await pipeline.protectedStep(session, call, [{ backendNodeId: call.args.node }], call.args.keys === true ? { keys: true } : {});
      return { tab_id: TAB, page: { untrusted: true, url: PAGE_URL, title: "LBA click" }, result: { ok: true, page_changed: false, generation: 1 } };
    }),
  );
  // The submit button with no name (21) is the default button of the card form, and only it is
  // in the sticky ids, so `sticky` can come only from the second target.
  await run.mods.tabSafety.addSticky(TAB, { node: 21 });
  await flush();
  const snapshots = sent(run, SNAPSHOT).length;

  const field = promptOf(await act(run, "field", { action: "key", key: "Enter", node: 22, keys: true }));

  assert.deepEqual(field.rules, ["sticky", "r_form"]);
  assert.equal(sent(run, SNAPSHOT).length, snapshots + 1, "one snapshot for the field and its default button");
  assert.deepEqual(
    promptRecords(run),
    [{ key: `protected:${TAB}::22`, show: { action: "key", name: "", key: "Enter", target: "127.0.0.1:8765/m22/pay", target_key: "http://127.0.0.1:8765/m22/pay" } }],
    "the field is the first target, with the action of its form",
  );

  const plain = await act(run, "plain", { action: "key", key: "Enter", node: 22 });
  assert.equal(plain.ok, true, JSON.stringify(plain.error));
  const button = await act(run, "continue", { action: "key", key: "Enter", node: 12, keys: true });
  assert.equal(button.ok, true, JSON.stringify(button.error));
  assert.equal(records(run).length, 1);
});

// --- Protected actions for keys, and the declined target (#256; spec 17.4, Protected actions,
// item 15, and 17.3, Type and key, item 11; plan D17, D33, D34, A4, A25). The key commands are
// in the rows of act type and key (spec 18.1).

const CHECKOUT_URL = "http://127.0.0.1:8765/checkout";

// The forms and the targets of the keys, on the top document at PAGE_URL, each 80 by 30: the form
// /m22/account (60) with the text field "Email" (61, e1), the new-password field "Password" (62,
// e2), and "Save" (63, e3); the form /m22/order (70) with the text field "Note" (71, e4) and
// "Place order" (72, e5); the form /m22/find (80) with the search field "Search" (81, e6) and
// "Go" (82, e7); the link "Next step" (90, e8) to /checkout; and "Buy now" (95, e9). No path
// segment of the actions is protected. `focus` is the node with the AX state focused, and `names`
// renames nodes in the tree.
function keyPage(focus?: number, names: Record<number, string> = {}): Page {
  const box = (x: number, y: number): Box => [x, y, 80, 30];
  const row = (y: number): Box => [0, y - 10, 1000, 50];
  const shape = (role: string, name: string, backend: number, props: ReturnType<typeof prop>[] = []) =>
    node(role, { name: names[backend] ?? name, backend, props: [...props, ...(backend === focus ? FOCUSED.props : [])] });
  return {
    docs: {
      top: {
        width: 1000,
        height: 700,
        url: PAGE_URL,
        nodes: [
          { backend: 2, box: [0, 0, 1000, 700], name: "BODY", kids: [60, 70, 80, 90, 95] },
          { backend: 60, box: row(100), name: "FORM", attrs: { action: "/m22/account" }, kids: [61, 62, 63] },
          { backend: 61, box: box(100, 100), name: "INPUT", attrs: { type: "text" } },
          { backend: 62, box: box(300, 100), name: "INPUT", attrs: { type: "password", autocomplete: "new-password" } },
          { backend: 63, box: box(500, 100), name: "BUTTON" },
          { backend: 70, box: row(200), name: "FORM", attrs: { action: "/m22/order" }, kids: [71, 72] },
          { backend: 71, box: box(100, 200), name: "INPUT", attrs: { type: "text" } },
          { backend: 72, box: box(300, 200), name: "BUTTON" },
          { backend: 80, box: row(300), name: "FORM", attrs: { action: "/m22/find" }, kids: [81, 82] },
          { backend: 81, box: box(100, 300), name: "INPUT", attrs: { type: "search" } },
          { backend: 82, box: box(300, 300), name: "BUTTON" },
          { backend: 90, box: box(100, 400), name: "A", attrs: { href: "/checkout" } },
          { backend: 95, box: box(100, 500), name: "BUTTON" },
        ],
      },
    },
    trees: {
      top: root(
        shape("textbox", "Email", 61),
        shape("textbox", "Password", 62),
        shape("button", "Save", 63),
        shape("textbox", "Note", 71),
        shape("button", "Place order", 72),
        shape("searchbox", "Search", 81),
        shape("button", "Go", 82),
        shape("link", "Next step", 90, [prop("url", CHECKOUT_URL)]),
        shape("button", "Buy now", 95),
      ),
    },
  };
}

// --- The acceptance tests of #256 (spec 17.4, Protected actions, items 9 to 11 and 15; plan D17,
// D33, D34, A4, A25, R10). A send after an allow has a new request id, and the quiet wait reads
// the tree after the key, so a check of the reads looks at the commands before the first key event.

const ENTER = { action: "key", key: "Enter" };
const DECLINED_URL = "https://shop.example/item/7";
const ORDER_SHOW = { action: "key", name: "Place order", key: "Enter", target: "127.0.0.1:8765/m22/order", target_key: "http://127.0.0.1:8765/m22/order" };
const ACCOUNT_TARGET = { target: "127.0.0.1:8765/m22/account", target_key: "http://127.0.0.1:8765/m22/account" };

// A link of the top document of `page`, 80 by 30 at (x, y), with the same `href` in the DOM and
// `url` in the tree. The ref comes after the refs of the page.
function addLink(page: Page, name: string, backend: number, [x, y]: [number, number], href: string) {
  page.docs.top.nodes.push({ backend, box: [x, y, 80, 30], name: "A", attrs: { href } });
  page.docs.top.nodes[0].kids?.push(backend);
  (page.trees.top as Shape).kids!.push(link(name, backend, href));
}

// The methods of the run from `start` to the first key event, or to the end with none.
function beforeKey(run: Run, start: number) {
  const methods = sent(run).slice(start).map(({ method }) => method);
  const at = methods.indexOf(KEY);
  return at < 0 ? methods : methods.slice(0, at);
}

// The key and the view fields of each stored prompt record.
function promptRecords(run: Run) {
  return records(run).map(({ key, show }) => ({ key, show }));
}

test("HOP UC17 act key Enter with no target on a focused Place order gives the protected prompt with pattern and no Input.dispatchKeyEvent, and after an allow the same request sends the keyDown with text \\r and has grant pattern", async (t) => {
  const run = await bootType(t, keyPage(72));

  const asked = await act(run, "enter-1", ENTER);

  const prompt = promptOf(asked);
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT });
  assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::72`, show: ORDER_SHOW }]);
  assert.deepEqual(sent(run, KEY), [], "no key event before an allow");

  await answer(run, prompt.id, "allow");
  const ran = await act(run, "enter-2", ENTER);

  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, PROTECTED_GRANT);
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("Enter", "Enter", 13, 0, "\r"), "the keyDown with text \\r, then the keyUp");
  validateResult("act", ran.result);
});

test("UC17 D34 Enter in a text field of a form with a new-password field gives r_form, Enter in a field of a form whose submit button is Place order gives pattern, and that button renamed Continue in the sticky ids gives sticky", async (t) => {
  await t.test("Email, in the form with a new-password field", async (t) => {
    const run = await bootType(t, keyPage(61));

    assert.deepEqual(promptOf(await act(run, "enter", ENTER)).rules, ["r_form"]);
    assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::61`, show: { action: "key", name: "Email", key: "Enter", ...ACCOUNT_TARGET } }], "the field is the first target");
    assert.deepEqual(sent(run, KEY), []);
  });

  await t.test("Note, in the form of Place order", async (t) => {
    const run = await bootType(t, keyPage(71));

    assert.deepEqual(promptOf(await act(run, "enter", ENTER)).rules, ["pattern"]);
    assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::72`, show: ORDER_SHOW }], "the default button matched");
    assert.deepEqual(sent(run, KEY), []);
  });

  await t.test("Note, with Place order in the sticky ids and named Continue in the tree now", async (t) => {
    const run = await bootType(t, keyPage(71));
    await read(run);
    assert.deepEqual(run.chrome.storage.session.data.tab_safety[TAB].sticky, [{ node: 72 }, { node: 95 }]);
    Object.assign(run.trees, keyPage(71, { 72: "Continue" }).trees); // With no read: the stored tree keeps Place order.

    assert.deepEqual(promptOf(await act(run, "enter", ENTER)).rules, ["sticky"], "the names of the walk, not of the stored tree");
    assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::72`, show: { ...ORDER_SHOW, name: "Continue" } }]);
    assert.deepEqual(sent(run, KEY), []);
  });
});

test("UC17 Space on a focused Buy now asks with pattern, and Enter on a focused link to /checkout gives target_path", async (t) => {
  const run = await bootType(t, keyPage(95));

  assert.deepEqual(promptOf(await act(run, "space", { action: "key", key: "Space" })).rules, ["pattern"]);
  Object.assign(run.trees, keyPage(90).trees); // The focus moved to "Next step".
  assert.deepEqual(promptOf(await act(run, "enter", ENTER)).rules, ["target_path"]);

  assert.deepEqual(promptRecords(run), [
    { key: `protected:${TAB}::95`, show: { action: "key", name: "Buy now", key: "Space" } },
    { key: `protected:${TAB}::90`, show: { action: "key", name: "Next step", key: "Enter", target: "127.0.0.1:8765/checkout", target_key: CHECKOUT_URL } },
  ]);
  assert.deepEqual(sent(run, KEY), []);
});

test("Enter in a search field of a form with no signal sends the key after exactly one Accessibility.getFullAXTree and no prompt", async (t) => {
  const run = await bootType(t, keyPage(81));
  const start = sent(run).length;

  const response = await act(run, "enter", ENTER);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  const methods = beforeKey(run, start);
  assert.equal(methods.filter((method) => method === TREE).length, 1, "the walk read, and no read of names");
  assert.equal(methods.filter((method) => method === SNAPSHOT).length, 1, "one snapshot for the field and Go");
  assert.ok(methods.indexOf(TREE) < methods.indexOf(SNAPSHOT), "the walk before the check");
  assert.deepEqual(records(run), []);
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("Enter", "Enter", 13, 0, "\r"));
});

test("the walk of Enter goes into a focused frame session and reads the form there: the snapshot goes to that session and the new-password form gives r_form", async (t) => {
  // In s1 at FRAME_URL: the form /m22/join (64) with the focused text field "Login" (65) and a
  // new-password field (66). The <iframe> of s1 has the focus in the top tree.
  const page = framePage();
  page.docs.s1.url = FRAME_URL;
  page.docs.s1.nodes.push(
    { backend: 64, box: [0, 100, 380, 60], name: "FORM", attrs: { action: "/m22/join" }, kids: [65, 66] },
    { backend: 65, box: [10, 110, 100, 30], name: "INPUT", attrs: { type: "text" } },
    { backend: 66, box: [150, 110, 100, 30], name: "INPUT", attrs: { type: "password", autocomplete: "new-password" } },
  );
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("Iframe", { backend: 50, ...FOCUSED }));
  page.trees.s1 = rootAt(
    FRAME_URL,
    node("button", { name: "In frame", backend: 60 }),
    node("textbox", { name: "Login", backend: 65, ...FOCUSED }),
    node("textbox", { name: "New password", backend: 66 }),
  );
  const run = await bootType(t, page, [], { sites: [TOP_SITE, FRAME_SITE] });
  await attachFrame(run, "s1", FRAME_URL);

  const prompt = promptOf(await act(run, "enter", ENTER));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT, rules: ["r_form"] });
  assert.deepEqual(sent(run, "DOM.describeNode").map(({ sessionId, params }) => ({ sessionId, params })), [
    { sessionId: undefined, params: { backendNodeId: 50 } },
    { sessionId: "s1", params: { backendNodeId: 65 } },
  ]);
  assert.deepEqual(sent(run, SNAPSHOT).map(({ sessionId }) => sessionId), ["s1"]);
  assert.deepEqual(promptRecords(run), [
    {
      key: `protected:${TAB}:S1:65`,
      show: { action: "key", name: "Login", key: "Enter", target: "localhost:8766/m22/join", target_key: "http://localhost:8766/m22/join" },
    },
  ]);
  assert.deepEqual(sent(run, KEY), []);
});

test("A4 type a\\nb into a field of the new-password form asks before any keyDown or Input.insertText, after an allow types a, the newline, and b once each, and type ab sends no DOMSnapshot.captureSnapshot", async (t) => {
  const run = await bootType(t, keyPage());
  await read(run);
  const typed = { action: "type", ref: "e1", text: "a\nb" };

  const prompt = promptOf(await act(run, "type-1", typed));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT, rules: ["r_form"] });
  assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::61`, show: { action: "type", name: "Email", ...ACCOUNT_TARGET } }]);
  assert.deepEqual(keyInput(run), [], "no keyDown and no insertText before an allow");
  assert.deepEqual(sent(run, FOCUS_NODE), [], "no focus before an allow");

  await answer(run, prompt.id, "allow");
  const ran = await act(run, "type-2", typed);

  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, { ...PROTECTED_GRANT, rules: ["r_form"] });
  assert.deepEqual(keyInput(run).map(({ method, params }) => ({ method, params })), [
    ...pressOf("a", "KeyA", 65).map((params) => ({ method: KEY, params })),
    ...pressOf("Enter", "Enter", 13, 0, "\r").map((params) => ({ method: KEY, params })),
    ...pressOf("b", "KeyB", 66).map((params) => ({ method: KEY, params })),
  ]);
  const snapshots = sent(run, SNAPSHOT).length;

  const plain = await act(run, "type-ab", { action: "type", ref: "e1", text: "ab" });

  assert.equal(plain.ok, true, JSON.stringify(plain.error));
  assert.equal(sent(run, SNAPSHOT).length, snapshots, "no snapshot for a text with no newline");
  assert.equal("grant" in plain, false);
});

test("A4 key a with a point on Buy now gives the protected prompt with no mousePressed and no key event, and after an allow sends the click and then the key", async (t) => {
  const run = await bootType(t, keyPage());
  await read(run);
  const key = { action: "key", key: "a", point: { x: 140, y: 515 } };

  const prompt = promptOf(await act(run, "point-1", key));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT });
  assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::95`, show: { action: "key", name: "Buy now", key: "a" } }]);
  assert.deepEqual(moves(run), [], "no mouseMoved and no mousePressed");
  assert.deepEqual(sent(run, KEY), []);

  await answer(run, prompt.id, "allow");
  const ran = await act(run, "point-2", key);

  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, PROTECTED_GRANT);
  assert.deepEqual(presses(run).map(pointOf), [
    { x: 140, y: 515 },
    { x: 140, y: 515 },
  ]);
  const methods = sent(run).map(({ method }) => method);
  assert.ok(methods.lastIndexOf(MOUSE) < methods.indexOf(KEY), "the click, then the key");
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("a", "KeyA", 65));
});

test("A25 key Enter with a ref and with a point on a text field of the new-password form gives one r_form prompt before any focus, click, or key event, with no tree read, and after an allow focuses or clicks, then sends the key with no second prompt", async (t) => {
  for (const [name, target, input] of [
    ["ref", { ref: "e1" }, FOCUS_NODE],
    ["point", { point: { x: 140, y: 115 } }, MOUSE],
  ] as const) {
    await t.test(name, async (t) => {
      const run = await bootType(t, keyPage());
      await read(run);
      const enter = { ...ENTER, ...target };
      const start = sent(run).length;

      const prompt = promptOf(await act(run, "enter-1", enter));

      assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT, rules: ["r_form"] });
      assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::61`, show: { action: "key", name: "Email", key: "Enter", ...ACCOUNT_TARGET } }]);
      const asked = sent(run).slice(start).map(({ method }) => method);
      assert.equal(asked.filter((method) => method === SNAPSHOT).length, 1, "the check ran");
      for (const method of [FOCUS_NODE, MOUSE, KEY, TREE]) assert.equal(asked.includes(method), false, `no ${method} before the prompt`);

      await answer(run, prompt.id, "allow");
      const from = sent(run).length;
      const ran = await act(run, "enter-2", enter);

      assert.equal(ran.ok, true, JSON.stringify(ran.error));
      assert.deepEqual(ran.grant, { ...PROTECTED_GRANT, rules: ["r_form"] });
      assert.deepEqual(records(run), [], "no second prompt");
      const methods = beforeKey(run, from);
      assert.ok(methods.includes(input), `the ${name} goes before the key`);
      assert.equal(methods.includes(TREE), false, "no tree read for the focus");
      if (name === "ref") assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 61 }]);
      else assert.deepEqual(presses(run).map(pointOf), [
        { x: 140, y: 115 },
        { x: 140, y: 115 },
      ]);
      assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("Enter", "Enter", 13, 0, "\r"));
    });
  }
});

test("UC21 a click on a link whose href is a declined target gives declined_target with no move or press, and a link to another path of that host clicks", async (t) => {
  const page = protectedPage();
  addLink(page, "Item", 36, [500, 400], `${DECLINED_URL}?ref=2`); // e13
  addLink(page, "Other item", 38, [700, 400], "https://shop.example/item/8"); // e14
  const run = await bootProtected(t, {}, page);
  run.chrome.storage.session.data.declined_targets = [DECLINED_URL];

  const prompt = promptOf(await act(run, "item", { action: "click", ref: "e13" }));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT, rules: ["declined_target"] });
  assert.deepEqual(promptRecords(run), [
    { key: `protected:${TAB}::36`, show: { action: "click", name: "Item", target: "shop.example/item/7", target_key: DECLINED_URL } },
  ]);
  assert.deepEqual(moves(run), []);

  const other = await act(run, "other", { action: "click", ref: "e14" });

  assert.equal(other.ok, true, JSON.stringify(other.error));
  assert.equal(presses(run).length, 2);
  assert.equal(records(run).length, 1);
});

test("R10 act key Enter with a ref and act type with a newline each send one DOMSnapshot.captureSnapshot before the input, inside the rows of act", async (t) => {
  const run = await bootType(t, keyPage());
  await read(run);
  const row = new Set([...CLICK_ROW, ...TYPE_ROW]);

  for (const [id, args] of [
    ["key", { action: "key", ref: "e6", key: "Enter" }],
    ["type", { action: "type", ref: "e6", text: "x\ny" }],
  ] as const) {
    const start = sent(run).length;

    const response = await act(run, id, args);

    assert.equal(response.ok, true, JSON.stringify(response.error));
    const methods = sent(run).slice(start).map(({ method }) => method);
    assert.equal(methods.filter((method) => method === SNAPSHOT).length, 1, id);
    assert.ok(methods.indexOf(SNAPSHOT) < methods.indexOf(FOCUS_NODE), `${id}: the snapshot before the focus`);
    assert.ok(methods.indexOf(FOCUS_NODE) < methods.indexOf(KEY), `${id}: the focus before the first key`);
    assert.deepEqual(methods.filter((method) => !row.has(method)), [], `${id}: each command is in the row`);
    assert.equal(response.cdp.includes(SNAPSHOT), true, `${id}: the audit names the command`);
  }
});

test("no message, no fix, and no prompt or grant field on the wire holds a page string for the key, newline, no_focus, and declined prompts", async (t) => {
  const page = keyPage(72);
  addLink(page, "Item", 96, [300, 500], `${DECLINED_URL}?ref=2`); // e10
  const run = await bootType(t, page);
  await read(run);
  run.chrome.storage.session.data.declined_targets = [DECLINED_URL];
  const wire: object[] = [];
  // The prompt response, then the response of the send after the answer: the kept decline, or the
  // result with the grant. The page block of a result is the untrusted page (spec 17.3, Results,
  // item 3), so it stays out.
  const ask = async (id: string, args: object, word: "allow" | "decline") => {
    const asked = await act(run, `${id}-1`, args);
    const prompt = promptOf(asked);
    await answer(run, prompt.id, word);
    const after = await act(run, `${id}-2`, args);
    if (word === "allow") assert.equal(after.ok, true, `${id}: ${JSON.stringify(after.error)}`);
    else assert.deepEqual(after.error, PROTECTED_DECLINED, id);
    wire.push(asked, after.result === undefined ? after : { ...after, result: { ...after.result, page: undefined } });
    return prompt.rules;
  };

  assert.deepEqual(await ask("declined", { action: "click", ref: "e10" }, "decline"), ["declined_target"]);
  assert.deepEqual(await ask("key", ENTER, "allow"), ["pattern"]);
  assert.deepEqual(await ask("newline", { action: "type", ref: "e1", text: "a\nb" }, "decline"), ["r_form"]);
  Object.assign(run.trees, keyPage().trees); // No node has the focus.
  assert.deepEqual(await ask("no-focus", ENTER, "allow"), ["no_focus"]);

  const text = JSON.stringify(wire);
  for (const shown of ["Place order", "Email", "Item", "item/7", "shop.example", "m22/account", "m22/order"]) {
    assert.equal(text.includes(shown), false, shown);
  }
});

test("Chain UC17 an act key Enter request alone on a page with no focused node gives a protected prompt with no_focus and no key event, and after an allow the same request sends the key events with grant no_focus", async (t) => {
  const run = await bootType(t, keyPage());

  const asked = await act(run, "chain-1", { action: "key", key: "Enter" });

  const prompt = promptOf(asked);
  assert.equal(typeof prompt.id, "string");
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...NO_FOCUS });
  assert.deepEqual(sent(run, KEY), []);

  await answer(run, prompt.id, "allow");
  const ran = await act(run, "chain-2", { action: "key", key: "Enter" });

  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), pressOf("Enter", "Enter", 13, 0, "\r"));
  assert.deepEqual(ran.grant, NO_FOCUS);
  validateResult("act", ran.result);
});

test("D17 navigate to a declined target that a link of the page has asks once in the step protected, and after an allow loads direct with method direct, one prompt, and no click", async (t) => {
  const page = navPage({ href: DECLINED_URL });
  page.trees.top = rootAt(NAV_URL, link("Item", 10, DECLINED_URL));
  const run = await bootLink(t, page, { sites: [...TEST_SITES, "shop.example"] });
  run.chrome.storage.session.data.declined_targets = [DECLINED_URL];
  const grant = { kind: "protected", rules: ["declined_target"], source: "builtin", site: "shop.example" };

  const prompt = promptOf(await go(run, "nav-1", DECLINED_URL));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...grant });
  assert.deepEqual(promptRecords(run), [
    { key: `protected:${DECLINED_URL}`, show: { action: "navigate", target: "shop.example/item/7", target_key: DECLINED_URL } },
  ]);
  assert.deepEqual(sent(run, SNAPSHOT), [], "the step asks before the handler");
  assert.deepEqual(loads(run), []);

  await answer(run, prompt.id, "allow");
  const ran = await go(run, "nav-2", DECLINED_URL);

  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, grant);
  assert.equal(ran.result.result.method, "direct");
  assert.deepEqual(loads(run).map(({ url }) => url), [DECLINED_URL]);
  assert.deepEqual(run.mouse, [], "no click on the link");
  assert.deepEqual(sent(run, SNAPSHOT), [], "no protected step of a link click");
  assert.deepEqual(records(run), [], "one prompt");
});

test("UC21 a link_click whose href the page changed to a declined target asks with declined_target in the protected step of the click, with no press and no load", async (t) => {
  const run = await bootLink(t, navPage({ href: DECLINED_URL }));
  run.chrome.storage.session.data.declined_targets = [DECLINED_URL];

  const prompt = promptOf(await go(run, "nav", PLAIN_URL));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...PROTECTED_GRANT, rules: ["declined_target"] });
  assert.deepEqual(promptRecords(run), [
    { key: `protected:${TAB}::10`, show: { action: "navigate", name: "Plain link", target: "shop.example/item/7", target_key: DECLINED_URL } },
  ]);
  assert.equal(sent(run, SNAPSHOT).length, 1, "the check of the click");
  assert.deepEqual(moves(run), []);
  assert.deepEqual(loads(run), []);
});

test("the key calls that reach the protected step are Enter and Space with any modifiers, each key with a point, and a type with a newline, and no other key or type sends DOMSnapshot.captureSnapshot", async (t) => {
  const run = await bootType(t, keyPage(81));
  await read(run);
  const calls: [string, object][] = [
    ["Backspace by ref", { action: "key", ref: "e6", key: "Backspace" }],
    ["Tab", { action: "key", key: "Tab" }],
    ["a", { action: "key", key: "a" }],
    ["type ab", { action: "type", ref: "e6", text: "ab" }],
    ["Enter with Shift by ref", { action: "key", ref: "e6", key: "Enter", modifiers: ["Shift"] }],
    ["the key space", { action: "key", key: " " }],
    ["Space with Control", { action: "key", key: "Space", modifiers: ["Control"] }],
    ["type a\\r", { action: "type", ref: "e6", text: "a\r" }],
    ["a with a point on Go", { action: "key", key: "a", point: { x: 340, y: 315 } }],
  ];
  const snapshots: Record<string, number> = {};

  for (const [at, [name, args]] of calls.entries()) {
    const before = sent(run, SNAPSHOT).length;
    const response = await act(run, `call-${at}`, args);
    assert.equal(response.ok, true, `${name}: ${JSON.stringify(response.error)}`);
    snapshots[name] = sent(run, SNAPSHOT).length - before;
  }

  assert.deepEqual(snapshots, {
    "Backspace by ref": 0,
    Tab: 0,
    a: 0,
    "type ab": 0,
    "Enter with Shift by ref": 1,
    "the key space": 1,
    "Space with Control": 1,
    "type a\\r": 1,
    "a with a point on Go": 1,
  });
  assert.deepEqual(records(run), []);
});

test("the prompt window draws press Enter on \"Place order\" on the site, press Enter on the site for no_focus, type into \"Email\", and press Meta+V on \"Note\" for a paste chord (Q7), with the reason lines", async (t) => {
  for (const [name, focus, args, lines] of [
    ["Place order", 72, ENTER, [`hermes wants to press Enter on "Place order" on ${TOP_SITE}.`, WORDS]],
    ["no_focus", undefined, ENTER, [`hermes wants to press Enter on ${TOP_SITE}.`, "LBA cannot see which control gets the key."]],
    ["Email", undefined, { action: "type", ref: "e1", text: "a\nb" }, [`hermes wants to type into "Email" on ${TOP_SITE}.`, "The form asks for a new password or for card data."]],
    ["paste", undefined, { action: "key", key: "v", modifiers: ["Meta"], ref: "e4" }, [`hermes wants to press Meta+V on "Note" on ${TOP_SITE}.`, "The clipboard can hold data from outside the browser."]],
  ] as const) {
    await t.test(name, async (t) => {
      const run = await bootType(t, keyPage(focus));
      await sayHello(run, "hermes");
      await read(run);

      promptOf(await act(run, "ask", args));
      const window = await openPromptPage(run);

      const texts = textsOf(window.doc.body);
      for (const line of [...lines, "Source: built-in rule"]) assert.ok(texts.includes(line), `${line} in ${texts.join(" | ")}`);
      assert.equal(texts.includes("You declined this before."), false);
    });
  }
});

test("a point on a Place order that came after the stored tree reads the names of its document with one Accessibility.getFullAXTree after the snapshot and asks by pattern, with no move or press", async (t) => {
  const page = protectedPage();
  const run = await bootProtected(t, {}, page);
  // With no read: the stored tree has no node 76.
  page.docs.top.nodes.push({ backend: 76, box: [600, 600, 80, 40], name: "BUTTON" });
  (page.trees.top as Shape).kids!.push(node("button", { name: "Place order", backend: 76 }));
  const start = sent(run).length;

  const prompt = promptOf(await act(run, "late", { action: "click", point: { x: 640, y: 620 } }));

  assert.deepEqual(prompt.rules, ["pattern"]);
  assert.deepEqual(
    sent(run).slice(start).filter(({ method }) => method === SNAPSHOT || method === TREE).map(({ method, sessionId, params }) => ({ method, sessionId, params })),
    [
      { method: SNAPSHOT, sessionId: undefined, params: { computedStyles: [] } },
      { method: TREE, sessionId: undefined, params: undefined },
    ],
  );
  assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::76`, show: { action: "click", name: "Place order" } }]);
  assert.deepEqual(moves(run), []);
});

test("recorded limit 7: a ref of the stored tree that the page renamed to Buy now after the read clicks with the stored name and reads no tree before the press", async (t) => {
  const page = protectedPage();
  const run = await bootProtected(t, {}, page);
  (page.trees.top as Shape).kids![1].name = "Buy now"; // Continue (12, e2), in the tree only.
  const start = sent(run).length;

  const response = await act(run, "renamed", { action: "click", ref: "e2" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(records(run), []);
  const methods = sent(run).slice(start).map(({ method }) => method);
  assert.equal(methods.slice(0, methods.indexOf(MOUSE)).includes(TREE), false, "no tree read before the press");
  assert.equal(presses(run).length, 2);
});

test("a key with no target reads the names of its walk: a focused Continue that the page renamed to Place order after the stored tree asks by pattern", async (t) => {
  const run = await bootType(t, keyPage(72, { 72: "Continue" }));
  await read(run);
  Object.assign(run.trees, keyPage(72).trees); // With no read: the stored tree keeps Continue.
  const start = sent(run).length;

  const prompt = promptOf(await act(run, "enter", ENTER));

  assert.deepEqual(prompt.rules, ["pattern"]);
  assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}::72`, show: ORDER_SHOW }]);
  assert.equal(sent(run).slice(start).filter(({ method }) => method === TREE).length, 1, "the read of the walk only");
  assert.deepEqual(sent(run, KEY), []);
});

// --- The clipboard chords of act key (#419; spec 17.5, clipboard and the chords, item 4; plan D34,
// AM16, AM45, Q7, and row 2 of the Field Migration Table of plan 7.4): the rows
// Meta+KeyC, Meta+KeyX, and Meta+KeyV of the key map, the paste prompt with the rule
// clipboard_read, and secret_visible for a copy or a cut on a secret. A masked record here is the
// record that a type_secret writes (maskNode with the kind of the node), and a read keeps it,
// because "Name" and "Notes" of chordPage hold a value (D52). The fake trees do not move the AX
// state focused on a click or a focus, so a test puts it where the page would have it.

const [ALT, CONTROL, META, SHIFT] = [1, 2, 4, 8]; // The CDP modifier bits.
// The copy or the cut chord on a secret (plan 7.1), as the fixture of the schema has it.
const COPY_SECRET = readFixture("response_error_secret_visible_chord.json").error;
// The prompt of a paste chord on the top site and its grant, with no id.
const CLIP_PROMPT = { kind: "protected", rules: ["clipboard_read"], source: "builtin", site: TOP_SITE };
// The keyDown and the keyUp of v with Meta on macOS.
const PASTE_DOWN = { type: "keyDown", key: "v", code: "KeyV", windowsVirtualKeyCode: 86, modifiers: META, commands: ["paste"] };
const PASTE_UP = { type: "keyUp", key: "v", code: "KeyV", windowsVirtualKeyCode: 86, modifiers: META };

// commandsOf of each row of MAC_COMMANDS before #419, by chord: computed on 965ad5e, the base of
// #419, from the map of that commit (111 rows). A row whose command inserts text gives [].
const COMMANDS_BEFORE_419: Readonly<Record<string, readonly string[]>> = {
  Backspace: ["deleteBackward"], Enter: [], NumpadEnter: [], Escape: ["cancelOperation"],
  ArrowUp: ["moveUp"], ArrowDown: ["moveDown"], ArrowLeft: ["moveLeft"], ArrowRight: ["moveRight"],
  F5: ["complete"], Delete: ["deleteForward"], Home: ["scrollToBeginningOfDocument"],
  End: ["scrollToEndOfDocument"], PageUp: ["scrollPageUp"], PageDown: ["scrollPageDown"],
  "Shift+Backspace": ["deleteBackward"], "Shift+Enter": [], "Shift+NumpadEnter": [],
  "Shift+Escape": ["cancelOperation"], "Shift+ArrowUp": ["moveUpAndModifySelection"],
  "Shift+ArrowDown": ["moveDownAndModifySelection"], "Shift+ArrowLeft": ["moveLeftAndModifySelection"],
  "Shift+ArrowRight": ["moveRightAndModifySelection"], "Shift+F5": ["complete"],
  "Shift+Delete": ["deleteForward"], "Shift+Home": ["moveToBeginningOfDocumentAndModifySelection"],
  "Shift+End": ["moveToEndOfDocumentAndModifySelection"], "Shift+PageUp": ["pageUpAndModifySelection"],
  "Shift+PageDown": ["pageDownAndModifySelection"], "Shift+Numpad5": ["delete"],
  "Control+Tab": ["selectNextKeyView"], "Control+Enter": [], "Control+NumpadEnter": [], "Control+Quote": [],
  "Control+KeyA": ["moveToBeginningOfParagraph"], "Control+KeyB": ["moveBackward"],
  "Control+KeyD": ["deleteForward"], "Control+KeyE": ["moveToEndOfParagraph"],
  "Control+KeyF": ["moveForward"], "Control+KeyH": ["deleteBackward"],
  "Control+KeyK": ["deleteToEndOfParagraph"], "Control+KeyL": ["centerSelectionInVisibleArea"],
  "Control+KeyN": ["moveDown"], "Control+KeyO": ["moveBackward"], "Control+KeyP": ["moveUp"],
  "Control+KeyT": ["transpose"], "Control+KeyV": ["pageDown"], "Control+KeyY": ["yank"],
  "Control+Backspace": ["deleteBackwardByDecomposingPreviousCharacter"], "Control+ArrowUp": ["scrollPageUp"],
  "Control+ArrowDown": ["scrollPageDown"], "Control+ArrowLeft": ["moveToLeftEndOfLine"],
  "Control+ArrowRight": ["moveToRightEndOfLine"], "Shift+Control+Enter": [], "Shift+Control+NumpadEnter": [],
  "Shift+Control+Tab": ["selectPreviousKeyView"], "Shift+Control+Quote": [],
  "Shift+Control+KeyA": ["moveToBeginningOfParagraphAndModifySelection"],
  "Shift+Control+KeyB": ["moveBackwardAndModifySelection"],
  "Shift+Control+KeyE": ["moveToEndOfParagraphAndModifySelection"],
  "Shift+Control+KeyF": ["moveForwardAndModifySelection"],
  "Shift+Control+KeyN": ["moveDownAndModifySelection"], "Shift+Control+KeyP": ["moveUpAndModifySelection"],
  "Shift+Control+KeyV": ["pageDownAndModifySelection"],
  "Shift+Control+Backspace": ["deleteBackwardByDecomposingPreviousCharacter"],
  "Shift+Control+ArrowUp": ["scrollPageUp"], "Shift+Control+ArrowDown": ["scrollPageDown"],
  "Shift+Control+ArrowLeft": ["moveToLeftEndOfLineAndModifySelection"],
  "Shift+Control+ArrowRight": ["moveToRightEndOfLineAndModifySelection"],
  "Alt+Backspace": ["deleteWordBackward"], "Alt+Enter": [], "Alt+NumpadEnter": [],
  "Alt+Escape": ["complete"], "Alt+ArrowUp": ["moveBackward", "moveToBeginningOfParagraph"],
  "Alt+ArrowDown": ["moveForward", "moveToEndOfParagraph"], "Alt+ArrowLeft": ["moveWordLeft"],
  "Alt+ArrowRight": ["moveWordRight"], "Alt+Delete": ["deleteWordForward"], "Alt+PageUp": ["pageUp"],
  "Alt+PageDown": ["pageDown"], "Shift+Alt+Backspace": ["deleteWordBackward"], "Shift+Alt+Enter": [],
  "Shift+Alt+NumpadEnter": [], "Shift+Alt+Escape": ["complete"],
  "Shift+Alt+ArrowUp": ["moveParagraphBackwardAndModifySelection"],
  "Shift+Alt+ArrowDown": ["moveParagraphForwardAndModifySelection"],
  "Shift+Alt+ArrowLeft": ["moveWordLeftAndModifySelection"],
  "Shift+Alt+ArrowRight": ["moveWordRightAndModifySelection"], "Shift+Alt+Delete": ["deleteWordForward"],
  "Shift+Alt+PageUp": ["pageUp"], "Shift+Alt+PageDown": ["pageDown"],
  "Control+Alt+KeyB": ["moveWordBackward"], "Control+Alt+KeyF": ["moveWordForward"],
  "Control+Alt+Backspace": ["deleteWordBackward"],
  "Shift+Control+Alt+KeyB": ["moveWordBackwardAndModifySelection"],
  "Shift+Control+Alt+KeyF": ["moveWordForwardAndModifySelection"],
  "Shift+Control+Alt+Backspace": ["deleteWordBackward"], "Meta+NumpadSubtract": ["cancel"],
  "Meta+Backspace": ["deleteToBeginningOfLine"], "Meta+ArrowUp": ["moveToBeginningOfDocument"],
  "Meta+ArrowDown": ["moveToEndOfDocument"], "Meta+ArrowLeft": ["moveToLeftEndOfLine"],
  "Meta+ArrowRight": ["moveToRightEndOfLine"], "Shift+Meta+NumpadSubtract": ["cancel"],
  "Shift+Meta+Backspace": ["deleteToBeginningOfLine"],
  "Shift+Meta+ArrowUp": ["moveToBeginningOfDocumentAndModifySelection"],
  "Shift+Meta+ArrowDown": ["moveToEndOfDocumentAndModifySelection"],
  "Shift+Meta+ArrowLeft": ["moveToLeftEndOfLineAndModifySelection"],
  "Shift+Meta+ArrowRight": ["moveToRightEndOfLineAndModifySelection"], "Meta+KeyA": ["selectAll"],
  "Meta+KeyZ": ["undo"], "Shift+Meta+KeyZ": ["redo"],
};

// fieldPage with a value in "Name" (30, e2) and in "Notes" (40, e3), and the AX state focused on
// `focus`: "Press me" (10, e1), "Name", "Notes", or the root of the document. With no `focus`, no
// node has it.
function chordPage(focus?: 10 | 30 | 40 | "root"): Page {
  const page = fieldPage();
  const on = (backend: number) => (focus === backend ? FOCUSED : {});
  const top = root(
    node("button", { name: "Press me", backend: 10, ...on(10) }),
    node("textbox", { name: "Name", backend: 30, value: "lba-name", ...on(30) }),
    node("textbox", { name: "Notes", backend: 40, value: "lba-notes", ...on(40) }),
  );
  page.trees.top = focus === "root" ? { ...top, props: [...top.props!, ...FOCUSED.props] } : top;
  return page;
}

// A worker on chordPage on macOS, after a read that stores the refs e1 to e3.
async function bootChord(t: TestContext, focus?: 10 | 30 | 40 | "root") {
  stubNavigator(t, { platform: "macOS" });
  const run = await bootType(t, chordPage(focus));
  await read(run);
  return run;
}

// The masked record that a type_secret into the node writes, with the kind of the node; with no
// kind, as a worker before #419 wrote it.
function maskField(run: Run, backend: number, field?: "input" | "textarea" | "other") {
  return run.mods.tabSafety.maskNode(TAB, { node: backend }, false, field);
}

const chordDowns = (run: Run) => keyDowns(run).map(({ params }) => params);
const copies = (run: Run) => chordDowns(run).filter(({ commands }) => commands?.includes("copy") || commands?.includes("cut"));
const metaKey = (key: string, extra: Record<string, unknown> = {}) => ({ action: "key", key, modifiers: ["Meta"], ...extra });

test("#419 row 2 of the Field Migration Table: commandsOf gives copy, cut, and paste for KeyC, KeyX, and KeyV with Meta, and each other row of MAC_COMMANDS gives what it gave before #419", async (t) => {
  const { keys, input } = (await bootWorker(t)).mods;

  assert.deepEqual(["KeyC", "KeyX", "KeyV"].map((code) => keys.commandsOf(code, META)), [["copy"], ["cut"], ["paste"]]);
  const chords: string[] = Object.keys(keys.MAC_COMMANDS);
  const at = chords.indexOf("Meta+KeyA");
  assert.deepEqual(chords.slice(at, at + 5), ["Meta+KeyA", "Meta+KeyC", "Meta+KeyX", "Meta+KeyV", "Meta+KeyZ"], "the rows in the order of Playwright");
  const added = ["Meta+KeyC", "Meta+KeyX", "Meta+KeyV"];
  const others = chords.filter((chord) => !added.includes(chord)).map((chord) => {
    const parts = chord.split("+");
    const code = parts.pop()!;
    return [chord, keys.commandsOf(code, input.modifierMask(parts))];
  });
  assert.deepEqual(Object.fromEntries(others), COMMANDS_BEFORE_419);
});

test("#419 clipboardOp is copy, cut, or paste only for Meta alone with c, x, or v in any case", async (t) => {
  const { keys } = (await bootWorker(t)).mods;
  const cases: [unknown, number, string | null][] = [
    ["c", META, "copy"],
    ["C", META, "copy"],
    ["x", META, "cut"],
    ["X", META, "cut"],
    ["v", META, "paste"],
    ["V", META, "paste"],
    ["c", SHIFT | META, null],
    ["v", SHIFT | META, null],
    ["x", ALT | META, null],
    ["v", CONTROL | META, null],
    ["v", CONTROL, null],
    ["c", 0, null],
    ["a", META, null],
    ["z", META, null],
    [42, META, null],
    [undefined, META, null],
    ["", META, null],
  ];
  for (const [key, mask, op] of cases) assert.equal(keys.clipboardOp(key, mask), op, `${JSON.stringify(key)} with the mask ${mask}`);
});

// Playwright has no row for Shift and Meta with c or v, so clipboardOp gives null, and the chord takes
// the path of any other key: no command, no copy check, and no prompt.
test("#419 intentional divergence: Shift with Meta and c or v passes the daemon now, and on macOS the extension sends one keyDown with no commands and opens no prompt", async (t) => {
  const run = await bootChord(t);

  for (const [key, code, keyCode] of [["c", "KeyC", 67], ["v", "KeyV", 86]] as const) {
    const start = sent(run, KEY).length;
    const response = await act(run, `shift-${key}`, { action: "key", ref: "e2", key, modifiers: ["Shift", "Meta"] });
    assert.equal(response.ok, true, JSON.stringify(response.error ?? response.prompt));
    assert.deepEqual(sent(run, KEY).slice(start).map(({ params }) => params), [
      { type: "keyDown", key, code, windowsVirtualKeyCode: keyCode, modifiers: SHIFT | META },
      { type: "keyUp", key, code, windowsVirtualKeyCode: keyCode, modifiers: SHIFT | META },
    ], `${key}: one key press with no commands`);
  }
  assert.deepEqual(records(run), [], "no prompt");
});

test("UC11 key c with Meta on the ref of a plain field sends one keyDown with commands copy and x sends cut, no prompt opens, and the copy sends the same CDP methods as a select-all with that ref, also with no target", async (t) => {
  const run = await bootChord(t, 30);
  const methodsOf = async (id: string, args: object) => {
    const start = sent(run).length;
    const response = await act(run, id, args);
    assert.equal(response.ok, true, `${id}: ${JSON.stringify(response.error ?? response.prompt)}`);
    return sent(run).slice(start).map(({ method }) => method);
  };

  const all = await methodsOf("all", metaKey("a", { ref: "e2" }));
  const copy = await methodsOf("copy", metaKey("c", { ref: "e2" }));
  const cut = await methodsOf("cut", metaKey("x", { ref: "e2" }));
  // With no target, a tab with no mask: the path of key a, with no walk.
  const allFocused = await methodsOf("all-focused", metaKey("a"));
  const start = sent(run).length;
  const copyFocused = await methodsOf("copy-focused", metaKey("c"));

  assert.deepEqual(copy, all, "the copy sends no new command");
  assert.deepEqual(cut, all, "the cut sends no new command");
  assert.deepEqual(copyFocused, allFocused, "the copy with no target sends no new command");
  assert.equal(beforeKey(run, start).includes(TREE), false, "no tree read before the key");
  assert.deepEqual(chordDowns(run), [
    { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: META, commands: ["selectAll"] },
    { type: "keyDown", key: "c", code: "KeyC", windowsVirtualKeyCode: 67, modifiers: META, commands: ["copy"] },
    { type: "keyDown", key: "x", code: "KeyX", windowsVirtualKeyCode: 88, modifiers: META, commands: ["cut"] },
    { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: META, commands: ["selectAll"] },
    { type: "keyDown", key: "c", code: "KeyC", windowsVirtualKeyCode: 67, modifiers: META, commands: ["copy"] },
  ]);
  assert.deepEqual(records(run), [], "no prompt");
});

test("Chain #419 a paste chord with only {tab_id, action: key, key: v, modifiers: [Meta], ref} asks one protected prompt clipboard_read with the part <tab>:paste and show.key Meta+V before any DOM.focus or key event, and after an allow the second send hands on one keyDown with commands [paste]", async (t) => {
  const run = await bootChord(t);
  const send = async (id: string) => {
    run.port.deliver(request(id, "act", { tab_id: TAB, action: "key", key: "v", modifiers: ["Meta"], ref: "e3" }));
    await flush();
    return answerOf(run, id);
  };

  const prompt = promptOf(await send("paste-1"));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...CLIP_PROMPT });
  assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}:paste`, show: { action: "key", key: "Meta+V", name: "Notes" } }]);
  assert.deepEqual(sent(run, FOCUS_NODE), [], "no focus before the answer");
  assert.deepEqual(sent(run, KEY), [], "no key event before the answer");

  await answer(run, prompt.id, "allow");
  const ran = await send("paste-2");

  assert.equal(ran.ok, true, JSON.stringify(ran.error ?? ran.prompt));
  assert.deepEqual(ran.grant, CLIP_PROMPT);
  assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 40 }]);
  assert.deepEqual(sent(run, KEY).map(({ params }) => params), [PASTE_DOWN, PASTE_UP], "one keyDown with the command paste, then the keyUp");
  assert.deepEqual(records(run), [], "one prompt");
  validateResult("act", ran.result);
});

test("#419 a declined paste chord gives protected_action_declined with the source builtin, keeps no declined target, and sends no key event, and the same chord within 120 s gets the kept decline with no new prompt", async (t) => {
  const run = await bootChord(t);

  const prompt = promptOf(await act(run, "paste-1", metaKey("v", { ref: "e3" })));
  await answer(run, prompt.id, "decline");
  const declined = await act(run, "paste-2", metaKey("v", { ref: "e3" }));

  assert.deepEqual(declined.error, PROTECTED_DECLINED);
  assert.deepEqual(declined.grant, CLIP_PROMPT);
  assert.equal(run.chrome.storage.session.data.declined_targets, undefined, "no declined target");
  const kept = await act(run, "paste-3", metaKey("v", { ref: "e3" }));
  assert.deepEqual(kept.error, PROTECTED_DECLINED);
  assert.deepEqual(records(run), [], "no new prompt");
  assert.deepEqual(sent(run, FOCUS_NODE), [], "no focus");
  assert.deepEqual(sent(run, KEY), [], "no key event");
});

test("UC11 a paste chord with no target asks with the name of the focused node of the walk, and with only a focused root it asks with no name", async (t) => {
  for (const [focus, show] of [
    [30, { action: "key", key: "Meta+V", name: "Name" }],
    ["root", { action: "key", key: "Meta+V" }],
  ] as const) {
    await t.test(focus === "root" ? "only a focused root" : "a focused Name", async (t) => {
      const run = await bootChord(t, focus);
      const start = sent(run).length;

      const prompt = promptOf(await act(run, "paste", metaKey("v")));

      assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...CLIP_PROMPT });
      assert.deepEqual(promptRecords(run), [{ key: `protected:${TAB}:paste`, show }]);
      assert.ok(beforeKey(run, start).includes(TREE), "the walk read the tree");
      assert.deepEqual(sent(run, KEY), [], "no key event before the answer");
    });
  }
});

test("AM45 after a type_secret into the contenteditable Notes, a click on Press me, a with Meta, and c with Meta with the focus on the button give secret_visible and no copy, and c with Meta on the ref of the plain Name copies after one DOM.describeNode of it; with only an INPUT record the copy with the focus on the button passes with no DOM.describeNode for its kind", async (t) => {
  for (const [name, field] of [
    ["a record of the kind other", "other"],
    ["a record of a worker before #419, with no kind", undefined],
  ] as const) {
    await t.test(name, async (t) => {
      const run = await bootChord(t, 10);
      await maskField(run, 40, field);

      const click = await act(run, "click", { action: "click", ref: "e1" });
      const all = await act(run, "all", metaKey("a"));
      const start = describes(run).length;
      const copy = await act(run, "copy", metaKey("c"));

      assert.equal(click.ok, true, JSON.stringify(click.error));
      assert.equal(all.ok, true, JSON.stringify(all.error));
      assert.deepEqual(copy.error, COPY_SECRET);
      assert.deepEqual(describes(run).slice(start), [{ backendNodeId: 10 }, { backendNodeId: 10 }], "the walk, then the kind of the focused button");
      assert.deepEqual(copies(run), [], "no key event with copy");

      const before = sent(run).length;
      const described = describes(run).length;
      const byRef = await act(run, "copy-name", metaKey("c", { ref: "e2" }));

      assert.equal(byRef.ok, true, JSON.stringify(byRef.error));
      const methods = beforeKey(run, before);
      assert.deepEqual(describes(run).slice(described, described + 1), [{ backendNodeId: 30 }], "the kind of Name");
      assert.ok(methods.indexOf("DOM.describeNode") < methods.indexOf(FOCUS_NODE), "the check before the focus");
      assert.deepEqual(copies(run).map(({ key, commands }) => ({ key, commands })), [{ key: "c", commands: ["copy"] }]);
    });
  }

  await t.test("only a record of the kind input", async (t) => {
    const run = await bootChord(t, 10);
    await maskField(run, 30, "input");
    const start = sent(run).length;
    const described = describes(run).length;

    const copy = await act(run, "copy", metaKey("c"));

    assert.equal(copy.ok, true, JSON.stringify(copy.error));
    assert.deepEqual(describes(run).slice(described, described + 1), [{ backendNodeId: 10 }], "the walk only");
    assert.equal(beforeKey(run, start).filter((method) => method === "DOM.describeNode").length, 1, "no DOM.describeNode for the kind");
    assert.deepEqual(copies(run).map(({ commands }) => commands), [["copy"]]);
  });
});

test("UC13 c and x with Meta on the ref of the masked Name give secret_visible with the fix of plan 7.1 and no DOM.focus or key event, and with no ref and the focus on Name the walk finds it and gives the same", async (t) => {
  const run = await bootChord(t, 30);
  await maskField(run, 30, "input");

  for (const key of ["c", "x"]) {
    const response = await act(run, `ref-${key}`, metaKey(key, { ref: "e2" }));
    assert.deepEqual(response.error, COPY_SECRET, key);
  }
  const start = sent(run).length;
  const walked = await act(run, "walk", metaKey("c"));

  assert.deepEqual(walked.error, COPY_SECRET);
  assert.deepEqual(COPY_SECRET, {
    code: "secret_visible",
    message: "A secret is visible on this page.",
    fix: "Do not copy a secret. Use act with action type_secret to enter it.",
    source: "builtin",
  });
  assert.ok(sent(run).slice(start).some(({ method }) => method === TREE), "the walk read the tree");
  assert.deepEqual(sent(run, FOCUS_NODE), [], "no focus");
  assert.deepEqual(sent(run, KEY), [], "no key event");
});

test("R7 (4) after a history move of a tab that got a type_secret, c with Meta on Name, on Notes, and with no target gives secret_visible and no key event", async (t) => {
  const run = await bootChord(t, 30);
  run.chrome.storage.session.data.tab_safety = { [TAB]: { state: "agent", mode: null, sticky: [], masked: [], secret_typed: true, history_move: true } };

  for (const [id, target] of [
    ["name", { ref: "e2" }],
    ["notes", { ref: "e3" }],
    ["focus", {}],
  ] as const) {
    const response = await act(run, id, metaKey("c", target));
    assert.deepEqual(response.error, COPY_SECRET, id);
  }
  assert.deepEqual(sent(run, FOCUS_NODE), [], "no focus");
  assert.deepEqual(sent(run, KEY), [], "no key event");
});

test("AM16 keyText gives Meta+V for v with Meta, Shift+Enter for Enter with Shift, and Enter with no modifier or an empty list, with the modifiers in the order of the call", async (t) => {
  const { protect } = (await bootWorker(t)).mods;

  assert.equal(protect.keyText("v", ["Meta"]), "Meta+V");
  assert.equal(protect.keyText("Enter", ["Shift"]), "Shift+Enter");
  assert.equal(protect.keyText("Enter", undefined), "Enter");
  assert.equal(protect.keyText("Enter", []), "Enter");
  assert.equal(protect.keyText("a", ["Shift", "Meta"]), "Shift+Meta+A");
  assert.equal(protect.keyText("a", ["Meta", "Shift"]), "Meta+Shift+A");
});

// Decisions 2 and 3 of #419: a copy whose node is not known, and a copy with a point, whose click
// can move the focus elsewhere (a <label> into its field), refuse on a tab with any masked node,
// unless the hit node is a plain INPUT or TEXTAREA with no mask.
test("#419 a copy with no target whose walk finds no focused node gives secret_visible on a tab with a masked INPUT and copies on a tab with no mask, and a copy with a point gives secret_visible on a button while the tab has only a masked INPUT and copies on the plain Name while Notes is masked", async (t) => {
  await t.test("no focused node", async (t) => {
    const run = await bootChord(t);

    const plain = await act(run, "plain", metaKey("c"));
    await maskField(run, 30, "input");
    const masked = await act(run, "masked", metaKey("c"));

    assert.equal(plain.ok, true, JSON.stringify(plain.error));
    assert.deepEqual(masked.error, COPY_SECRET);
    assert.equal(copies(run).length, 1, "only the copy on the tab with no mask");
  });

  await t.test("a point on Press me with a masked INPUT", async (t) => {
    const run = await bootChord(t);
    await maskField(run, 30, "input");

    const response = await act(run, "point", metaKey("c", { point: { x: 140, y: 120 } }));

    assert.deepEqual(response.error, COPY_SECRET);
    assert.deepEqual(presses(run), [], "no click");
    assert.deepEqual(sent(run, KEY), [], "no key event");
  });

  await t.test("a point on the plain Name with a masked Notes", async (t) => {
    const run = await bootChord(t);
    await maskField(run, 40, "other");

    const response = await act(run, "point", metaKey("c", { point: { x: 200, y: 315 } }));

    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.equal(presses(run).length, 2, "the click");
    assert.deepEqual(copies(run).map(({ commands }) => commands), [["copy"]]);
  });
});

// The DOM.focus of the ref of an <iframe> moves the focus into its frame, to a node that the chord
// does not name, so that ref counts as a point: on a tab with only a masked INPUT, the kind of the
// <iframe> (`other`) refuses. adPage with the <iframe> "Ad frame" (e2) of example.com, both sites
// saved, and the plain INPUT "Name" (30).
test("#419 a copy chord on the ref of an iframe counts as a point: with a masked input on the tab it gives secret_visible and sends no DOM.focus or key event, and with no mask it copies", async (t) => {
  for (const masked of [true, false]) {
    await t.test(masked ? "a masked input" : "no mask", async (t) => {
      stubNavigator(t, { platform: "macOS" });
      const page = adPage();
      page.docs.top.nodes.push({ backend: 30, box: [100, 300, 200, 30], name: "INPUT", attrs: {} });
      page.trees.top = root(
        node("button", { name: "Press me", backend: 10 }),
        node("Iframe", { name: "Ad frame", backend: 55 }),
        node("textbox", { name: "Name", backend: 30, value: "lba-name" }),
      );
      const run = await bootType(t, page, [], { sites: [TOP_SITE, AD_SITE] });
      await attachFrame(run, "s2", AD_URL);
      assert.equal((await read(run)).result.page.items[1].name, "Ad frame");
      if (masked) await maskField(run, 30, "input");

      const response = await act(run, "copy", metaKey("c", { ref: "e2" }));

      if (masked) {
        assert.deepEqual(response.error, COPY_SECRET);
        assert.deepEqual(sent(run, FOCUS_NODE), [], "no focus");
        assert.deepEqual(sent(run, KEY), [], "no key event");
      } else {
        assert.equal(response.ok, true, JSON.stringify(response.error));
        assert.deepEqual(sent(run, FOCUS_NODE).map(({ params }) => params), [{ backendNodeId: 55 }], "the focus moved into the frame");
        assert.deepEqual(copies(run).map(({ commands }) => commands), [["copy"]]);
      }
    });
  }
});

// --- The CAPTCHA check after an act (#257; spec 17.4, Hand over and CAPTCHA, item 6; D62).
// The check runs on the stored tree of an act with page_changed true, and the result of the
// act does not change.

const captchaEvents = (run: Run) => eventsNamed(run.port, "captcha_detected");
const safetyState = (run: Run) => run.chrome.storage.session.data.tab_safety?.[TAB]?.state ?? "agent";

test("UC40 an act with page_changed true onto a page with a widget returns its normal result, and the handover starts inside the call", async (t) => {
  const page = basePage();
  const run = await bootAct(t, page, {
    page: {
      onMouse: ({ type }) => {
        if (type === "mouseReleased") page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("checkbox", { name: "I'm not a robot" }));
      },
    },
  });
  await read(run);

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("act", response.result);
  assert.deepEqual(response.result.result, { ok: true, page_changed: true, generation: 2 });
  assert.deepEqual(response.result.page.items, [
    { ref: "e2", role: "button", name: "Press me" },
    { ref: "e3", role: "checkbox", name: "I'm not a robot" },
  ]);
  assert.deepEqual(captchaEvents(run), [{ v: PROTOCOL_VERSION, type: "event", name: "captcha_detected", client: CLIENT, tab_id: TAB }]);
  assert.ok(run.port.posted.indexOf(captchaEvents(run)[0]) < run.port.posted.indexOf(response), "the event goes out before the answer");
  assert.equal(safetyState(run), "user");
  assert.equal(commands(run.chrome).includes("Page.getFrameTree"), false);

  const next = await act(run, "again", { action: "click", ref: "e2" });
  assert.equal(next.error.code, "user_has_control");
});

// The read_page runs the check on its stored tree (#468). Stop ends that handover and sets no
// flag, so the widget stays in the stored tree with no flag over it.
test("an act with page_changed false runs no CAPTCHA check, also with a widget in the stored tree that no flag covers", async (t) => {
  const page = basePage();
  page.trees.top = root(node("button", { name: "Press me", backend: 10 }), node("checkbox", { name: "Verify you are human" }));
  const run = await bootAct(t, page);
  await read(run);
  assert.equal(captchaEvents(run).length, 1, "the check of the read");
  await run.mods.handover.endHandover(TAB, "stopped");
  await flush();
  assert.equal(safetyState(run), "agent");

  const response = await act(run, "click", { action: "click", ref: "e1" });

  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1 });
  assert.equal(captchaEvents(run).length, 1, "no second captcha_detected");
  assert.equal(safetyState(run), "agent");
});

// --- A download after the result of an act is decided (#333; spec 17.4, Downloads, item 11).
// The G1 and G2 runs of 2026-11-25: a click on a link whose server waits 3 to 8 s and then
// sends an attachment. Chrome gives no reply to a tree read or to focus emulation of the tab
// until that navigation ends (from general knowledge; the act of the run stayed open for the
// whole wait), and the navigation then becomes a download.

const QUIET_MS = 1_500;
const LINK_URL = "http://127.0.0.1:8765/redirect?delay=8s&to=%2Fdownload%3Fname%3Dreport-redirect.txt";
const FILE_URL = "http://127.0.0.1:8765/download?name=report-redirect.txt";

// The worker on the fake clock, with the client known for the prompt. From the release of a
// click, the replies of the tree read and of focus emulation of TAB wait for `end`, and with
// `loading` the tab shows the load of the link, as Chrome does for a navigation that waits for
// its server. `download` is the start of the download that the navigation becomes: the event of
// the top session, then onCreated (the J2 order). `end` is the end of the navigation: the tab is
// complete on its page again, and the held replies come.
async function bootHeld(t: TestContext, { loading = true } = {}) {
  let held: Promise<void> = Promise.resolve();
  let open = () => {};
  const run: Run = await bootAct(t, basePage(), {
    clock: true,
    page: {
      onMouse: ({ type }) => {
        if (type !== "mouseReleased") return;
        held = new Promise((resolve) => {
          open = resolve;
        });
        if (loading) run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB), status: "loading", pendingUrl: LINK_URL });
      },
    },
  });
  for (const method of [TREE, FOCUS]) {
    const reply = run.chrome.debugger.results.get(method);
    run.chrome.debugger.results.set(method, async (target: unknown, params: unknown) => {
      await held;
      return typeof reply === "function" ? reply(target, params) : reply;
    });
  }
  await sayHello(run, "hermes");
  await read(run);
  const download = async () => {
    run.chrome.debugger.emit(TAB, "Page.downloadWillBegin", { frameId: "MAIN", guid: "g-1", url: FILE_URL, suggestedFilename: "report-redirect.txt" });
    const id = run.chrome.downloads.start({ url: FILE_URL, finalUrl: FILE_URL, referrer: PAGE_URL });
    await settled();
    return id;
  };
  const end = async () => {
    const { pendingUrl: _, ...tab } = run.chrome.tabs.state.get(TAB);
    run.chrome.tabs.state.set(TAB, { ...tab, status: "complete" });
    open();
    await settled();
  };
  return Object.assign(run, { download, end });
}

// The flushes until a hold has its prompt: the store chain, the router chain, and a window.
async function settled() {
  for (let round = 0; round < 4; round++) await flush();
}

const downloadPending = (run: Run) => eventsNamed(run.port, "download_pending");
const downloadDone = (run: Run) => eventsNamed(run.port, "download_done");
const downloadRecord = (run: Run) => records(run).find(({ kind }: any) => kind === "download");
const pendingOf = { v: PROTOCOL_VERSION, type: "event", name: "download_pending", tab_id: TAB, client: CLIENT };
const declinedOf = { ...pendingOf, name: "download_done", answer: "declined" };

test("#333 a click whose navigation waits 3 s or 8 s for its server answers at its quiet limit with no prompt, and the download that the navigation becomes goes out as download_pending after the response", async (t) => {
  for (const delay of [3_000, 8_000]) {
    await t.test(`the download ${delay} ms after the click`, async (t) => {
      const run = await bootHeld(t);
      deliver(run, "click", { action: "click", ref: "e1", quiet_ms: QUIET_MS });
      await flush();
      const response = await answerOf(run, "click");

      assert.equal(response.ok, true, JSON.stringify(response.error));
      assert.equal("prompt" in response, false);
      assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1 }, "no read: the stored tree stays");
      const waited = run.clock.now - presses(run).at(-1)!.at;
      assert.ok(waited <= QUIET_MS + 50, `the act answers at its quiet limit, ${waited} ms after the release`);
      assert.deepEqual(
        sent(run, FOCUS).map(({ params }) => params),
        [{ enabled: true }, { enabled: false }],
        "focus emulation off goes out, and the act does not wait for its reply",
      );

      await jump(run, delay - run.clock.now);
      const id = await run.download();
      await run.end();

      assert.deepEqual(run.chrome.downloads.calls("pause"), [id]);
      const record = downloadRecord(run);
      assert.ok(record, "the download prompt is open");
      assert.deepEqual(downloadPending(run), [pendingOf]);
      assert.ok(run.port.posted.indexOf(response) < run.port.posted.indexOf(downloadPending(run)[0]));

      await answer(run, record.id, "decline");
      await settled();
      assert.deepEqual(run.chrome.downloads.calls("cancel"), [id]);
      assert.deepEqual(downloadDone(run), [declinedOf]);
    });
  }
});

test("#333 a download inside the quiet limit of a click whose read Chrome holds still ends the act with the download prompt", async (t) => {
  const run = await bootHeld(t);
  deliver(run, "click", { action: "click", ref: "e1", quiet_ms: QUIET_MS });
  await flush();
  await advance(run, 1_000);
  assert.equal(answered(run, "click"), false);

  await run.download();
  await run.end();
  const response = await answerOf(run, "click");

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.prompt.kind, "download");
  assert.deepEqual(response.prompt.rules, ["download"]);
  assert.deepEqual(downloadPending(run), [], "the response carries the download");
});

test("#333 a download after the quiet limit of an act that is still open is no claim: the response has no prompt, and download_pending and download_done go out after it", async (t) => {
  for (const first of [false, true]) {
    await t.test(first ? "with the answer before the response" : "with the answer after the response", async (t) => {
      // The tab does not load, so the act waits for its first read (spec 17.3, Refs, item 9).
      const run = await bootHeld(t, { loading: false });
      deliver(run, "click", { action: "click", ref: "e1", quiet_ms: QUIET_MS });
      await flush();
      await advance(run, 3_000);
      assert.equal(answered(run, "click"), false, "the first read has no reply yet");

      const id = await run.download();
      const record = downloadRecord(run);
      assert.ok(record, "the download is held and asked about");
      assert.deepEqual(run.chrome.downloads.calls("pause"), [id]);
      if (first) {
        await answer(run, record.id, "decline");
        await settled();
      }
      assert.deepEqual([...downloadPending(run), ...downloadDone(run)], [], "no event before the response");

      await run.end();
      const response = await answerOf(run, "click");
      await settled();

      assert.equal(response.ok, true, JSON.stringify(response.error));
      assert.equal("prompt" in response, false, "the response does not carry the download");
      assert.deepEqual(downloadPending(run), [pendingOf]);
      const at = (frame: object) => run.port.posted.indexOf(frame);
      assert.ok(at(response) < at(downloadPending(run)[0]));
      if (!first) {
        assert.deepEqual(downloadDone(run), []);
        await answer(run, record.id, "decline");
        await settled();
      }
      assert.deepEqual(downloadDone(run), [declinedOf]);
      assert.ok(at(downloadPending(run)[0]) < at(downloadDone(run)[0]));
      assert.deepEqual(run.chrome.downloads.calls("cancel"), [id]);
    });
  }
});

test("#333 the time of onCreated decides the claim: an item inside the quiet limit whose event comes after the limit still ends the act with the prompt", async (t) => {
  const run = await bootHeld(t, { loading: false });
  deliver(run, "click", { action: "click", ref: "e1", quiet_ms: QUIET_MS });
  await flush();
  await advance(run, 1_200);
  const id = run.chrome.downloads.start({ url: FILE_URL, finalUrl: FILE_URL, referrer: PAGE_URL });
  await settled();
  assert.deepEqual(run.chrome.downloads.calls("pause"), [], "the item waits for its event");

  await advance(run, 600); // Past the quiet limit, inside the join window of 2 s.
  run.chrome.debugger.emit(TAB, "Page.downloadWillBegin", { frameId: "MAIN", guid: "g-1", url: FILE_URL, suggestedFilename: "report-redirect.txt" });
  await settled();
  assert.deepEqual(run.chrome.downloads.calls("pause"), [id]);
  await run.end();
  const response = await answerOf(run, "click");

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(response.prompt.kind, "download");
  assert.deepEqual(downloadPending(run), []);
});

test("#333 with quiet_ms 0 on a loading tab, a first read whose reply comes inside 1 s still counts, and one with no reply ends the act at 1 s", async (t) => {
  await t.test("the reply comes after 500 ms", async (t) => {
    const run = await bootHeld(t);
    deliver(run, "click", { action: "click", ref: "e1", quiet_ms: 0 });
    await flush();
    await advance(run, 300); // The release of the click, at 135 ms, starts the hold.
    run.trees.top = root(...buttons("Press me", "Next"));
    await advance(run, 200);
    await run.end();
    const response = await answerOf(run, "click");

    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.deepEqual(response.result.result, { ok: true, page_changed: true, generation: 2 }, "the one read of quiet_ms 0");
  });
  await t.test("no reply", async (t) => {
    const run = await bootHeld(t);
    deliver(run, "click", { action: "click", ref: "e1", quiet_ms: 0 });
    await flush();
    const response = await answerOf(run, "click");

    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1 });
    const waited = run.clock.now - presses(run).at(-1)!.at;
    assert.ok(waited >= 1_000 && waited <= 1_050, `the cut waits 1 s for the first read, ${waited} ms`);
  });
});

test("#333 act select on a tab that starts to load gives ok with no read when Chrome holds its first read, not not_chosen from the tree of before the keys", async (t) => {
  const page = selectPage();
  const run = await bootSelect(t, page);
  await read(run);
  // The first key press changes the list, and its change handler starts a navigation to a
  // server that waits: Chrome holds the tree read and focus emulation from then on.
  let held: Promise<void> = Promise.resolve();
  let open = () => {};
  const { results } = run.chrome.debugger;
  const typed = results.get(KEY) as (target: unknown, params: any) => object;
  results.set(KEY, (target: unknown, params: any) => {
    if (params.type === "keyDown" && params.text !== undefined && page.pressed.length === 0) {
      held = new Promise((resolve) => {
        open = resolve;
      });
      run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB), status: "loading", pendingUrl: LINK_URL });
    }
    return typed(target, params);
  });
  for (const method of [TREE, FOCUS]) {
    const reply = results.get(method);
    results.set(method, async (target: unknown, params: unknown) => {
      await held;
      return typeof reply === "function" ? reply(target, params) : reply;
    });
  }

  const response = await act(run, "select", { action: "select", ref: "e2", option: "Banana", quiet_ms: QUIET_MS });
  open();

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.equal(page.chosen, "Banana");
  assert.deepEqual(response.result.result, { ok: true, page_changed: false, generation: 1, method: "keys" });
});
