// file_upload in the extension (#404; spec 17.5, file_upload, items 4 to 7; plan D23 to D25, AM4,
// AM25; INV J7, J9), driven by the frames that reach the worker. The real worker runs on the fake
// layout of fake_page.ts, the fake debugger, and the fake clock. The fake page holds a visible
// <input type="file"> and a "Choose file" button over a hidden one. A mouseReleased opens the chooser
// of the test only while the intercept of its session is on, as Chrome gives Page.fileChooserOpened
// only then (INV J9). The size forms of the prompt are pure tests at the end. No test goes through
// test/fakeext or test/fakechrome (spec 10.1).
//
// Spec 10.1, rule 7, for the late off: the off path after the limit is the T20 rule of spec 18.1 and
// 17.5 (Rules for each P1 tool, item 9), and no gate row can drive a call to its limit (research,
// gate-harness gaps). The bound of the chooser wait and the refusal of Chrome are conditions that a
// scratch Chrome cannot give on demand either.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { fileLine, sizeText } from "../dist/checks/protected.js";
import { TIMEOUT_FIX } from "../dist/dispatch.js";
import { node, prop, rootAt, type SessionTree, setTrees, type Shape, TREE } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  FORBIDDEN_METHODS,
  flush,
  readFixture,
  request,
  responseTo,
  sayHello,
  type Sites,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { type FakeDoc, type FakeNode, fakePage } from "./fake_page.ts";
import { answer, own, PROTECTED_DECLINED, promptOf, records, SITE } from "./prompt_kit.ts";

const TAB = 12; // The tab of the fixtures.
const URL = "http://127.0.0.1:8765/m4/upload.html";
const FRAME_URL = "http://127.0.0.1:8765/m4/frame.html";
const TITLE = "LBA m4 upload";
const STEP = 5;
const LIMIT_MS = 30_000;
const DESCRIBE = "DOM.describeNode";
const SET_FILES = "DOM.setFileInputFiles";
const INTERCEPT = "Page.setInterceptFileChooserDialog";
const MOUSE = "Input.dispatchMouseEvent";
const FOCUS = "Emulation.setFocusEmulationEnabled";
const SNAPSHOT = "DOMSnapshot.captureSnapshot";
// The 18.1 rows of file_upload: DOM.describeNode, DOM.setFileInputFiles, the intercept, and the
// commands of the act click row, with the commands of an attach and focus emulation.
const ALLOWED = new Set([
  DESCRIBE,
  SET_FILES,
  INTERCEPT,
  "DOM.getBoxModel",
  "DOM.getNodeForLocation",
  "DOM.scrollIntoViewIfNeeded",
  "Page.getLayoutMetrics",
  MOUSE,
  TREE,
  SNAPSHOT,
  "Page.enable",
  "Target.setAutoAttach",
  FOCUS,
]);

const FIXTURE = readFixture("request_file_upload.json");
const PATH: string = FIXTURE.args.path;
const ARGS = { tab_id: TAB, ref: "e4", path: PATH, shown: FIXTURE.args.shown, size: FIXTURE.args.size, quiet_ms: 0 };
// The fields of the prompt of a file_upload and of its grant, with no id.
const UPLOAD_GRANT = { kind: "protected", rules: ["file_upload"], source: "builtin", site: SITE };
const NO_CHOOSER = {
  code: "bad_args",
  message: "The ref did not open a file chooser.",
  fix: "Use read_page with filter all to find the file input.",
  source: "builtin",
};
// No chooser in a tab that Chrome gives with `active: false` (#554).
const NOT_SHOWN = { ...NO_CHOOSER, fix: "The tab is not shown, so Chrome opened no file chooser. Ask the user to show the tab, or use hand_over." };
const STALE = { code: "stale_ref", message: "The page changed since this ref was read.", fix: "Call read_page again.", source: "builtin" };
const TIMEOUT = { code: "timeout", message: "tool file_upload did not finish in 30 seconds", fix: TIMEOUT_FIX, source: "builtin" };
const USER_HAS_CONTROL = readFixture("response_error_user_has_control.json").error;

// The chooser that a mouseReleased opens while the intercept of its session is on: the session
// (absent for the top one) and the node of the event, absent for an event with no node.
type Opener = { sessionId?: string; backend?: number };

type Run = Env & {
  docs: Record<string, FakeDoc>;
  trees: Record<string, SessionTree>;
  intercept: Map<string, boolean>; // The intercept of each session, "top" for the top session.
  opener?: Opener;
  mouse: { at: number; type: string }[];
  disabled: boolean; // The visible input has the AX state disabled.
  framed: boolean; // The top tree has the <iframe> of the frame s1.
};

// The page: the button "Choose file" (e1, 20) over the hidden <input type="FILE"> (16, no AX node
// and no box), the button "Send" (e2, 10), a static text (e3), and the visible <input type="file">
// "Plain file" (e4, 15), so the ref of the fixture is the input. The page has no form and the
// hidden input is not inside the button, so the lookup of #554 finds no input for Choose file and
// the button keeps the click path (on m4/upload.html the form gives it the hidden input).
function topTree(run: Run): Shape {
  const state = run.disabled ? { props: [prop("disabled", true)] } : {};
  return rootAt(
    URL,
    node("button", { name: "Choose file", backend: 20 }),
    node("button", { name: "Send", backend: 10 }),
    node("StaticText", { name: "Or give a note to this field", backend: 30 }),
    node("button", { name: "Plain file", backend: 15, ...state }),
    ...(run.framed ? [node("Iframe", { backend: 50 })] : []),
  );
}

function topDoc(): FakeDoc {
  return {
    width: 1000,
    height: 700,
    nodes: [
      { backend: 2, box: [0, 0, 1000, 700], name: "BODY" },
      { backend: 20, box: [100, 100, 120, 40], name: "BUTTON" },
      { backend: 10, box: [100, 300, 80, 40], name: "BUTTON" },
      { backend: 15, box: [100, 200, 200, 30], name: "INPUT", attrs: { type: "file" } },
      { backend: 16, name: "INPUT", attrs: { type: "FILE" } },
    ],
  };
}

// A worker on the fake clock that owns TAB on the upload page. `sites` is the saved site answers;
// with none, bootWorker stores the sites of the M1 and M2.1 tests, which hold SITE.
async function bootUpload(t: TestContext, { sites }: { sites?: Sites } = {}): Promise<Run> {
  const env = await bootWorker(t, { clock: true, sites });
  const run = Object.assign(env, {
    docs: { top: topDoc() },
    trees: {} as Record<string, SessionTree>,
    intercept: new Map<string, boolean>(),
    mouse: [] as { at: number; type: string }[],
    disabled: false,
    framed: false,
  }) as Run;
  run.trees.top = () => topTree(run);
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, URL);
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), title: TITLE });
  setTrees(env.chrome, run.trees);
  fakePage(env.chrome, run.docs, {
    onMouse: (params) => {
      run.mouse.push({ at: Date.now(), type: params.type });
      const { opener } = run;
      if (params.type !== "mouseReleased" || opener === undefined || run.intercept.get(opener.sessionId ?? "top") !== true) return;
      const node = opener.backend === undefined ? {} : { backendNodeId: opener.backend };
      run.chrome.debugger.emit(TAB, "Page.fileChooserOpened", { frameId: "FRAME", mode: "selectSingle", ...node }, opener.sessionId);
    },
  });
  const { results } = env.chrome.debugger;
  results.set(SET_FILES, {});
  results.set(INTERCEPT, (target: { sessionId?: string }, params: { enabled: boolean }) => {
    run.intercept.set(target.sessionId ?? "top", params.enabled);
    return {};
  });
  t.after(() => {
    assert.deepEqual(commands(run.chrome).filter((method) => !ALLOWED.has(method)), [], "each command is in the 18.1 rows of file_upload");
    assert.deepEqual(commands(run.chrome).filter((method) => FORBIDDEN_METHODS.includes(method)), [], "no Runtime.enable");
  });
  return run;
}

let sent = 0;

// A frame, with the clock moved in STEP until its response is out.
async function send(run: Run, frame: Record<string, unknown>) {
  run.port.deliver(frame);
  await flush();
  for (let spent = 0; !answered(run, frame.id as string) && spent < LIMIT_MS; spent += STEP) await tick(run, STEP);
  return responseTo(run.port, frame.id as string);
}

function call(run: Run, tool: string, args: object) {
  return send(run, request(`${tool}-${++sent}`, tool, { tab_id: TAB, ...args }));
}

function upload(run: Run, args: object = {}) {
  return call(run, "file_upload", { ...ARGS, ...args });
}

// A call, the allow of its prompt, and the second send of the daemon with a new id.
async function allowed(run: Run, args: object = {}) {
  const prompt = promptOf(await upload(run, args));
  await answer(run, prompt.id, "allow");
  return upload(run, args);
}

// The refs of the page, by name, from a read that stores the tree.
async function read(run: Run) {
  const response = await call(run, "read_page", { filter: "all" });
  assert.equal(response.ok, true, JSON.stringify(response.error ?? response.prompt));
  return Object.fromEntries((response.result.page.items as any[]).map(({ name, ref }) => [name, ref as string]));
}

const logged = (run: Run) => run.chrome.debugger.logged("sendCommand");
const named = (run: Run, method: string) => logged(run).filter((entry) => entry.method === method);
// The index of the first command of `method` in `sent`, with `params` when they are given.
const indexIn = (sent: any[], method: string, params?: object) =>
  sent.findIndex((entry) => entry.method === method && (params === undefined || JSON.stringify(entry.params) === JSON.stringify(params)));
const promptFields = ({ kind, rules, source, site }: any) => ({ kind, rules, source, site });

// The out-of-process frame s1 at FRAME_URL: its <iframe> (50) at (200, 400) with a 10-px border,
// and in it the button "Frame choose" (60) over the hidden input 62, and the visible input "Frame
// file" (61).
async function attachFrame(run: Run) {
  run.framed = true;
  run.docs.top.nodes.push({ backend: 50, box: [200, 400, 400, 250], content: [210, 410, 380, 230], name: "IFRAME", frameId: "S1" });
  run.docs.s1 = {
    width: 380,
    height: 230,
    nodes: [
      { backend: 60, box: [50, 40, 100, 30], name: "BUTTON" },
      { backend: 61, box: [50, 100, 200, 30], name: "INPUT", attrs: { type: "file" } },
      { backend: 62, name: "INPUT", attrs: { type: "file" } },
    ],
  };
  run.trees.s1 = rootAt(FRAME_URL, node("button", { name: "Frame choose", backend: 60 }), node("button", { name: "Frame file", backend: 61 }));
  await run.mods.cdp.attach(CLIENT, TAB);
  run.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
}

// The next command of `method` waits for the returned gate.
function holdNext(run: Run, method: string) {
  const gate = Promise.withResolvers<void>();
  const { results } = run.chrome.debugger;
  const base = results.get(method) as (target: unknown, params: unknown) => unknown;
  let held = false;
  results.set(method, async (target: unknown, params: unknown) => {
    if (!held) {
      held = true;
      await gate.promise;
    }
    return base(target, params);
  });
  return gate;
}

// The clock moves in `step` until `at`. A larger step is for a time in which no step of the worker
// waits on a timer, as while a command is held.
async function until(run: Run, at: number, step = STEP) {
  while (Date.now() < at) await tick(run, Math.min(step, at - Date.now()));
}

// --- Chain

test("Chain #404 a request with only {tab_id, ref, path, shown, size, quiet_ms} on an <input type=file> asks the protected prompt file_upload with the file name and the file line before any command that changes the page, and after an allow sends one DOM.setFileInputFiles with the path to the node of the input in its session and answers the act result with file", async (t) => {
  const run = await bootUpload(t);
  const refs = await read(run);
  assert.equal(refs["Plain file"], FIXTURE.args.ref, "the ref of the fixture is the input");
  const before = logged(run).length;

  const asked = await send(run, { ...FIXTURE, id: "hop", client: CLIENT });

  const prompt = promptOf(asked);
  assert.deepEqual(promptFields(prompt), UPLOAD_GRANT);
  const [record] = records(run);
  assert.equal(record.key, `protected:${TAB}:file_upload:/Users/u/Documents/note.txt`);
  assert.deepEqual(record.show, { action: "file_upload", file_name: "note.txt", file_line: "~/Documents/note.txt · 42 bytes" });
  assert.deepEqual(commands(run.chrome).slice(before), [DESCRIBE], "only the describe of the ref before the answer");

  await answer(run, prompt.id, "allow");
  const done = await send(run, { ...FIXTURE, id: "hop-again", client: CLIENT });

  assert.equal(done.ok, true, JSON.stringify(done.error));
  const files = named(run, SET_FILES);
  assert.equal(files.length, 1);
  assert.deepEqual(files[0].params, { files: ["/Users/u/Documents/note.txt"], backendNodeId: 15 });
  assert.equal(files[0].sessionId, undefined, "the top session of the node");
  assert.deepEqual(named(run, INTERCEPT), [], "an input needs no intercept");
  assert.deepEqual(named(run, MOUSE), [], "an input gets no click");
  assert.deepEqual(done.result.result.file, { name: "note.txt", size: 42 });
  assert.deepEqual(done.result.page, { untrusted: true, url: URL, title: TITLE });
  assert.equal(done.result.tab_id, TAB);
  validateResult("file_upload", done.result);
  assert.deepEqual(done.grant, UPLOAD_GRANT);
  assert.ok(done.cdp.includes(DESCRIBE) && done.cdp.includes(SET_FILES));
});

// --- The control path (spec 17.5, file_upload, item 4; D23)

test("a ref of a button: after the allow the focus goes on, then the intercept, the aim, the click, DOM.setFileInputFiles to the node of the chooser event, and the intercept off before the quiet wait, the focus off, and the response", async (t) => {
  const run = await bootUpload(t);
  run.opener = { backend: 16 };
  const { "Choose file": choose } = await read(run);
  const prompt = promptOf(await upload(run, { ref: choose }));
  await answer(run, prompt.id, "allow");
  const before = logged(run).length;

  const done = await upload(run, { ref: choose });

  assert.equal(done.ok, true, JSON.stringify(done.error));
  validateResult("file_upload", done.result);
  assert.deepEqual(done.result.result.file, { name: "note.txt", size: 42 });
  const sentNow = logged(run).slice(before);
  assert.deepEqual({ method: sentNow[0].method, params: sentNow[0].params }, { method: DESCRIBE, params: { backendNodeId: 20 } });
  const at = (method: string, params?: object) => indexIn(sentNow, method, params);
  const focusOn = at(FOCUS, { enabled: true });
  const on = at(INTERCEPT, { enabled: true });
  const aim = at("DOM.getBoxModel");
  const firstMouse = at(MOUSE);
  const files = at(SET_FILES);
  const off = at(INTERCEPT, { enabled: false });
  const focusOff = sentNow.findLastIndex((entry) => entry.method === FOCUS);
  assert.ok(0 < focusOn && focusOn < on && on < aim && aim < firstMouse && firstMouse < files && files < off, JSON.stringify(sentNow.map(({ method }) => method)));
  assert.ok(sentNow.slice(off + 1, focusOff).some(({ method }) => method === TREE), "the quiet wait after the intercept off");
  assert.deepEqual(sentNow[focusOff].params, { enabled: false });
  assert.deepEqual(sentNow.filter(({ method }) => method === MOUSE).map(({ params }) => params.type), [
    ...Array(5).fill("mouseMoved"),
    "mousePressed",
    "mouseReleased",
  ]);
  assert.deepEqual(sentNow[files].params, { files: [PATH], backendNodeId: 16 });
  assert.equal(sentNow[files].sessionId, undefined, "the session of the event");
  assert.deepEqual(named(run, INTERCEPT).map(({ sessionId }) => sessionId), [undefined, undefined], "the session of the node");
  assert.equal(done.cdp.filter((method: string) => method === INTERCEPT).length, 2, "the off went out before the response, so it is on the list");
  assert.equal(run.intercept.get("top"), false);
});

test("no chooser event in 2 s: at 1,999 ms after the click no answer, at 2,000 ms bad_args with the fix to find the file input, the intercept off before the response, and no DOM.setFileInputFiles; an event with no node does not end the wait", async (t) => {
  const run = await bootUpload(t);
  run.opener = {}; // The event has no backendNodeId.
  const { "Choose file": choose } = await read(run);
  const prompt = promptOf(await upload(run, { ref: choose }));
  await answer(run, prompt.id, "allow");

  run.port.deliver(request("late", "file_upload", { ...ARGS, ref: choose }));
  await flush();
  while (run.mouse.length === 0) await tick(run, STEP);
  const armed = run.mouse[0].at; // The wait is armed in the turn of the first move of the click.
  await until(run, armed + 1_999);
  assert.ok(run.mouse.some(({ type }) => type === "mouseReleased"), "the click went out");
  assert.equal(answered(run, "late"), false, "no answer at 1,999 ms");
  await tick(run, 1);
  await flush();

  const late = responseTo(run.port, "late");
  assert.deepEqual(late.error, NO_CHOOSER);
  assert.equal(late.cdp.filter((method: string) => method === INTERCEPT).length, 2, "the intercept off before the response");
  assert.deepEqual(named(run, INTERCEPT).at(-1)?.params, { enabled: false });
  assert.deepEqual(named(run, SET_FILES), []);
});

test("the chooser wait ends 1 s before the call limit: a click at 27,500 ms gives bad_args at 29,000 ms, not timeout, and with 1 s left at the aim the call ends with timeout before any mouse event, with the intercept off", async (t) => {
  const run = await bootUpload(t);
  const { "Choose file": choose } = await read(run);

  for (const [index, heldTo] of [27_500, 29_000].entries()) {
    const prompt = promptOf(await upload(run, { ref: choose }));
    await answer(run, prompt.id, "allow");
    const gate = holdNext(run, DESCRIBE);
    const mice = named(run, MOUSE).length;
    const offs = named(run, INTERCEPT).length;
    const id = `bound-${index}`;
    const start = Date.now();
    run.port.deliver(request(id, "file_upload", { ...ARGS, ref: choose }));
    await flush();
    await until(run, start + heldTo, 500);
    assert.equal(answered(run, id), false, `${heldTo}: no answer while the describe is held`);
    gate.resolve();
    while (!answered(run, id) && Date.now() - start < LIMIT_MS) await tick(run, STEP);

    const response = responseTo(run.port, id);
    assert.ok(Date.now() - start < LIMIT_MS, `${heldTo}: the answer comes before the limit`);
    if (heldTo === 27_500) {
      assert.deepEqual(response.error, NO_CHOOSER);
      assert.equal(Date.now() - start, 29_000, "the wait is the time left less 1 s");
      assert.ok(named(run, MOUSE).length > mice, "the click went out");
    } else {
      assert.deepEqual(response.error, TIMEOUT);
      assert.equal(named(run, MOUSE).length, mice, "no mouse event");
    }
    assert.deepEqual(named(run, INTERCEPT).slice(offs).map(({ params }) => params), [{ enabled: true }, { enabled: false }], `${heldTo}: the intercept on and off`);
    assert.equal(response.cdp.filter((method: string) => method === INTERCEPT).length, 2, `${heldTo}: the off is on the list`);
  }
});

test("rule 7 a call past the limit in its click gets timeout with the intercept on once on its list, and the end hook sends the intercept off after the response, not on the list", async (t) => {
  const run = await bootUpload(t);
  const { "Choose file": choose } = await read(run);
  const prompt = promptOf(await upload(run, { ref: choose }));
  await answer(run, prompt.id, "allow");
  run.chrome.debugger.holdMethods.add(MOUSE);

  run.port.deliver(request("past", "file_upload", { ...ARGS, ref: choose }));
  await flush();
  const start = Date.now();
  while (named(run, MOUSE).length === 0) await tick(run, STEP);
  await until(run, start + LIMIT_MS, 1_000); // The first move of the click is held.

  const past = responseTo(run.port, "past");
  assert.deepEqual(past.error, TIMEOUT);
  assert.deepEqual(past.cdp.filter((method: string) => method === INTERCEPT), [INTERCEPT], "only the on is on the list");
  assert.deepEqual(named(run, INTERCEPT).map(({ params }) => params), [{ enabled: true }, { enabled: false }], "the off went out at the end, raw");
  assert.equal(run.intercept.get("top"), false);
  assert.equal(named(run, MOUSE).length, 1, "the first move is still held, so the end of the handler did not send the off");
});

// --- The file input of a control (spec 17.5, file_upload, item 4; #554)

// More nodes in the fake document of the top session, and more items in its tree after those of
// topTree. A node that no node holds is a child of the document in the snapshot.
function addPage(run: Run, nodes: FakeNode[], ...items: Shape[]) {
  run.docs.top.nodes.push(...nodes);
  const base = run.trees.top as () => Shape;
  run.trees.top = () => {
    const top = base();
    return { ...top, kids: [...(top.kids ?? []), ...items] };
  };
}

// The found-input path: one snapshot with no styles in the top session, then one
// DOM.setFileInputFiles to the found input there, with no intercept, no aim, and no click.
function assertFound(run: Run, done: any, backend: number) {
  assert.equal(done.ok, true, JSON.stringify(done.error));
  const cdp: string[] = done.cdp;
  assert.deepEqual(cdp.filter((method) => method === SNAPSHOT), [SNAPSHOT], "one snapshot");
  assert.deepEqual(cdp.filter((method) => method === SET_FILES), [SET_FILES], "one DOM.setFileInputFiles");
  assert.ok(cdp.indexOf(SNAPSHOT) < cdp.indexOf(SET_FILES), JSON.stringify(cdp));
  for (const method of [INTERCEPT, MOUSE, "DOM.getBoxModel"]) assert.equal(cdp.includes(method), false, `no ${method}: ${JSON.stringify(cdp)}`);
  const snapshot = named(run, SNAPSHOT).at(-1);
  assert.deepEqual({ sessionId: snapshot?.sessionId, params: snapshot?.params }, { sessionId: undefined, params: { computedStyles: [] } });
  const files = named(run, SET_FILES).at(-1);
  assert.deepEqual({ sessionId: files?.sessionId, params: files?.params }, { sessionId: undefined, params: { files: [PATH], backendNodeId: backend } });
  assert.deepEqual(done.result.result.file, { name: "note.txt", size: 42 });
  validateResult("file_upload", done.result);
}

test("#554 a control that is not a file input: after the allow one DOMSnapshot.captureSnapshot finds the file input it stands for (a <label for>, an input inside it, the one input of its form) and gives it the file with no click and no intercept; two inputs keep the click; no chooser in a tab that is not shown gives the fix that names the tab", async (t) => {
  await t.test("(a) a <label for> gives the first element with that id in its own tree, not the earlier input with that id in a shadow root", async (t) => {
    const run = await bootUpload(t);
    addPage(
      run,
      [
        { backend: 44, name: "DIV", shadow: 45 },
        { backend: 45, name: "#document-fragment", kids: [46] },
        { backend: 46, name: "INPUT", attrs: { id: "photo", type: "file" } },
        { backend: 41, name: "LABEL", attrs: { for: "photo" } },
        { backend: 42, name: "INPUT", attrs: { id: "photo", type: "file" } },
      ],
      node("LabelText", { name: "Photo", backend: 41 }),
    );
    const { Photo: photo } = await read(run);
    assert.equal(typeof photo, "string", "the label has a ref");
    const before = logged(run).length;

    const prompt = promptOf(await upload(run, { ref: photo }));
    assert.deepEqual(commands(run.chrome).slice(before), [DESCRIBE], "only the describe of the ref before the answer");
    await answer(run, prompt.id, "allow");

    assertFound(run, await upload(run, { ref: photo }), 42);
  });

  await t.test("(b) an input inside the control, in its shadow root", async (t) => {
    const run = await bootUpload(t);
    addPage(
      run,
      [
        { backend: 70, name: "DIV", shadow: 71 },
        { backend: 71, name: "#document-fragment", kids: [72] },
        { backend: 72, name: "INPUT", attrs: { type: "file" } },
      ],
      node("button", { name: "Drop file", backend: 70 }),
    );
    const { "Drop file": drop } = await read(run);

    assertFound(run, await allowed(run, { ref: drop }), 72);
  });

  await t.test("(c) the one input of the form of a button: the disabled input, the inputs under a disabled fieldset (also in its legend), and the inputs outside the form do not count; a label whose for names a text input stands for no input, so its call takes the click path", async (t) => {
    const run = await bootUpload(t);
    addPage(
      run,
      [
        { backend: 80, name: "FORM", kids: [81, 82, 83, 84, 85, 86] },
        { backend: 81, name: "BUTTON" },
        { backend: 82, name: "INPUT", attrs: { type: "file" } },
        { backend: 83, name: "INPUT", attrs: { type: "file", disabled: "" } },
        { backend: 84, name: "LABEL", attrs: { for: "caption" }, box: [500, 200, 120, 30] },
        { backend: 85, name: "INPUT", attrs: { id: "caption", type: "text" } },
        { backend: 86, name: "FIELDSET", attrs: { disabled: "" }, kids: [87, 89] },
        { backend: 87, name: "LEGEND", kids: [88] },
        { backend: 88, name: "INPUT", attrs: { type: "file" } },
        { backend: 89, name: "INPUT", attrs: { type: "file" } },
      ],
      node("button", { name: "Attach", backend: 81 }),
      node("LabelText", { name: "Caption", backend: 84 }),
      node("textbox", { name: "Caption field", backend: 85 }),
    );
    const refs = await read(run);

    assertFound(run, await allowed(run, { ref: refs.Attach }), 82);

    const before = logged(run).length;
    const caption = await allowed(run, { ref: refs.Caption });
    assert.deepEqual(caption.error, NO_CHOOSER, "no input, so the click of the label opens no chooser");
    const sentNow = logged(run).slice(before);
    assert.deepEqual(sentNow.filter(({ method }) => method === INTERCEPT).map(({ params }) => params), [{ enabled: true }, { enabled: false }], "the intercept on and off");
    assert.ok(sentNow.some(({ method }) => method === MOUSE), "the click went out");
    assert.equal(sentNow.some(({ method }) => method === SET_FILES), false, "no DOM.setFileInputFiles");
  });

  await t.test("(d) two inputs in the form keep the click: the snapshot, then the intercept on, the click, DOM.setFileInputFiles to the node of the chooser event, and the intercept off", async (t) => {
    const run = await bootUpload(t);
    addPage(
      run,
      [
        { backend: 90, name: "FORM", kids: [91, 92, 93] },
        { backend: 91, name: "BUTTON", box: [500, 100, 120, 40] },
        { backend: 92, name: "INPUT", attrs: { type: "file" } },
        { backend: 93, name: "INPUT", attrs: { type: "file" } },
      ],
      node("button", { name: "Attach two", backend: 91 }),
    );
    run.opener = { backend: 93 };
    const { "Attach two": two } = await read(run);
    const prompt = promptOf(await upload(run, { ref: two }));
    await answer(run, prompt.id, "allow");
    const before = logged(run).length;

    const done = await upload(run, { ref: two });

    assert.equal(done.ok, true, JSON.stringify(done.error));
    validateResult("file_upload", done.result);
    const sentNow = logged(run).slice(before);
    const at = (method: string, params?: object) => indexIn(sentNow, method, params);
    const snapshot = at(SNAPSHOT);
    const on = at(INTERCEPT, { enabled: true });
    const firstMouse = at(MOUSE);
    const files = at(SET_FILES);
    const off = at(INTERCEPT, { enabled: false });
    assert.ok(0 <= snapshot && snapshot < on && on < firstMouse && firstMouse < files && files < off, JSON.stringify(sentNow.map(({ method }) => method)));
    assert.equal(sentNow.filter(({ method }) => method === SNAPSHOT).length, 2, "the read of the input, then the protected step of the click");
    assert.deepEqual(sentNow[files].params, { files: [PATH], backendNodeId: 93 });
  });

  await t.test("(e) no chooser in a tab with active false gives bad_args with the fix that names the tab, and with active true the fix to find the file input", async (t) => {
    const run = await bootUpload(t);
    const { "Choose file": choose } = await read(run);
    const { state } = run.chrome.tabs;
    state.set(TAB, { ...state.get(TAB), active: false });

    const hidden = await allowed(run, { ref: choose });

    assert.deepEqual(hidden.error, NOT_SHOWN);
    assert.deepEqual(named(run, INTERCEPT).map(({ params }) => params), [{ enabled: true }, { enabled: false }], "the intercept on and off");
    assert.deepEqual(named(run, SET_FILES), []);

    state.set(TAB, { ...state.get(TAB), active: true });
    const shown = await allowed(run, { ref: choose });
    assert.deepEqual(shown.error, NO_CHOOSER);
  });
});

// --- The prompt (spec 17.5, file_upload, item 6; D25, UC29)

test("a decline gives protected_action_declined with the source builtin and keeps no declined target; the same call within 120 s gets the kept decline with no new prompt, another file asks its own prompt, and no DOM.setFileInputFiles, intercept, or mouse event ever goes out", async (t) => {
  const run = await bootUpload(t);
  run.opener = { backend: 16 };
  const { "Choose file": choose } = await read(run);
  const prompt = promptOf(await upload(run, { ref: choose }));

  await answer(run, prompt.id, "decline");
  const declined = await upload(run, { ref: choose });

  assert.equal(declined.ok, false);
  assert.deepEqual(declined.error, PROTECTED_DECLINED);
  assert.deepEqual(declined.grant, UPLOAD_GRANT);
  assert.deepEqual(records(run), [], "no new prompt");
  assert.equal(run.chrome.storage.session.data.declined_targets, undefined, "no declined target");

  // UC29: the part holds the path, so the kept decline of one file is not the answer for another.
  promptOf(await upload(run, { ref: choose, path: "/Users/u/Documents/other.txt", shown: "~/Documents/other.txt", size: 3_100 }));
  assert.deepEqual(records(run).map(({ key, show }) => ({ key, line: show.file_line })), [
    { key: `protected:${TAB}:file_upload:/Users/u/Documents/other.txt`, line: "~/Documents/other.txt · 3.1 KB" },
  ]);
  assert.deepEqual(named(run, SET_FILES), []);
  assert.deepEqual(named(run, INTERCEPT), []);
  assert.deepEqual(named(run, MOUSE), []);
});

// --- Failure 2 (plan 7.2; spec 17.5, Teardown and failures, item 2)

test("a refusal of DOM.setFileInputFiles gives bad_args with the mapped message and the fix to check the file, and a stale node keeps stale_ref", async (t) => {
  const run = await bootUpload(t);
  await read(run);

  const prompt = promptOf(await upload(run));
  await answer(run, prompt.id, "allow");
  run.chrome.debugger.failMethod(SET_FILES, "Not allowed");
  const refused = await upload(run);
  assert.deepEqual(refused.error, {
    code: "bad_args",
    message: "Chrome refused DOM.setFileInputFiles.",
    fix: "Check that the file exists, then call file_upload again.",
    source: "builtin",
  });
  assert.equal(JSON.stringify(refused).includes("Not allowed"), false, "Chrome's own text does not go out");

  run.chrome.debugger.failMethod(SET_FILES, "No node found for given backend id", "json");
  const stale = await allowed(run);
  assert.deepEqual(stale.error, STALE);
});

// --- The checks before the prompt (UC12, D12, D24, D44)

test("UC12 a tab in state user gives user_has_control with no CDP command and no prompt", async (t) => {
  const run = await bootUpload(t);
  run.chrome.storage.session.data.tab_safety = { [TAB]: { state: "user", mode: null, sticky: [], masked: [] } };
  const refused = await upload(run);
  assert.deepEqual(refused.error, USER_HAS_CONTROL);
  assert.deepEqual(commands(run.chrome), [], "no CDP command");
  assert.deepEqual(records(run), [], "no prompt");
});

// UC19 (spec 17.6, S16; #496): "Allow access to file URLs" is off for the extension.
test("file_upload with no file access returns file_access_off before the prompt", async (t) => {
  const run = await bootUpload(t);
  const refs = await read(run);
  assert.equal(refs["Plain file"], ARGS.ref, "the ref is the <input type=file>");
  const before = logged(run).length;

  run.chrome.extension.fileAccess = false;
  const refused = await upload(run);

  assert.equal(refused.ok, false);
  assert.deepEqual(refused.error, {
    code: "file_access_off",
    message: "the LBA extension has no access to file URLs",
    fix: 'Ask the user to turn on "Allow access to file URLs" for the LBA extension on the Extensions page of Chrome.',
    source: "builtin",
  });
  assert.deepEqual(refused.error, readFixture("response_error_file_access_off.json").error, "the texts of the fixture of #480");
  assert.deepEqual(records(run), [], "no prompt");
  assert.deepEqual(logged(run).slice(before), [], "no DOM.describeNode, no DOM.setFileInputFiles, no intercept: no CDP command");
  assert.deepEqual(refused.cdp ?? [], []);

  // With the switch on again, the same call takes the M4 path.
  run.chrome.extension.fileAccess = true;
  const asked = promptOf(await upload(run));
  assert.deepEqual(promptFields(asked), UPLOAD_GRANT);
  assert.deepEqual(commands(run.chrome).slice(before), [DESCRIBE], "only the describe of the ref before the answer");
});

test("D12 a top site with no saved answer gives the site prompt first, with no DOM command", async (t) => {
  const run = await bootUpload(t, { sites: { always: [] } });
  const asked = promptOf(await upload(run));
  assert.deepEqual(promptFields(asked), { kind: "site", rules: ["site"], source: "builtin", site: SITE });
  assert.deepEqual(commands(run.chrome).filter((method) => method.startsWith("DOM.")), [], "no DOM command");
});

test("a ref that is not in the stored tree gives stale_ref, and a disabled input gives bad_args, each with no prompt and no DOM.describeNode", async (t) => {
  const run = await bootUpload(t);
  await read(run);
  const before = logged(run).length;
  const stale = await upload(run, { ref: "e99" });
  assert.equal(stale.ok, false);
  assert.equal(stale.error.code, "stale_ref");

  run.disabled = true;
  await read(run);
  const after = logged(run).length;
  const disabled = await upload(run);
  assert.deepEqual(disabled.error, { code: "bad_args", message: "e4 is disabled.", fix: "e4 is disabled. Call wait_for with until ref, then act again.", source: "builtin" });

  assert.deepEqual(records(run), [], "no prompt");
  assert.deepEqual(logged(run).slice(before).map(({ method }) => method).filter((method) => method !== TREE), [], "no command but the second read");
  assert.deepEqual(logged(run).slice(after), [], "no command after the second read");
});

test("a button in the frame s1 gets the intercept on and off in s1, the chooser of s1, and DOM.setFileInputFiles in s1, and nothing of the intercept goes to the top session; an input in s1 gets DOM.setFileInputFiles in s1", async (t) => {
  const run = await bootUpload(t);
  await attachFrame(run);
  run.opener = { sessionId: "s1", backend: 62 };
  const refs = await read(run);

  const viaButton = await allowed(run, { ref: refs["Frame choose"] });
  assert.equal(viaButton.ok, true, JSON.stringify(viaButton.error));
  validateResult("file_upload", viaButton.result);
  assert.deepEqual(run.chrome.debugger.sentTo("s1").filter(({ method }) => method === INTERCEPT).map(({ params }) => params), [{ enabled: true }, { enabled: false }]);
  assert.deepEqual(run.chrome.debugger.sentTo().filter(({ method }) => method === INTERCEPT), [], "no intercept in the top session");
  assert.deepEqual(named(run, SET_FILES).map(({ sessionId, params }) => ({ sessionId, params })), [{ sessionId: "s1", params: { files: [PATH], backendNodeId: 62 } }]);
  assert.equal(named(run, MOUSE).every(({ sessionId }) => sessionId === undefined), true, "the click on the top session");

  const viaInput = await allowed(run, { ref: refs["Frame file"] });
  assert.equal(viaInput.ok, true, JSON.stringify(viaInput.error));
  assert.deepEqual(named(run, SET_FILES).at(-1), { op: "sendCommand", tabId: TAB, sessionId: "s1", method: SET_FILES, params: { files: [PATH], backendNodeId: 61 } });
});

// --- ask_each (spec 17.4, Injection, modes, categories, item 5)

test("on a tab in the injection mode the one prompt has the rules file_upload and ask_each, and the record has the reason injection", async (t) => {
  const run = await bootUpload(t);
  await read(run);
  run.chrome.storage.session.data.tab_safety = {
    [TAB]: { state: "agent", mode: { mode: "ask_each", reason: "injection", source: "builtin" }, sticky: [], masked: [] },
  };

  const asked = promptOf(await upload(run));

  // In the fixed order of PROMPT_RULES (ruleOrder of rules.ts), as for clipboard_read.
  assert.deepEqual(asked.rules, ["ask_each", "file_upload"]);
  assert.equal(records(run).length, 1);
  assert.deepEqual(records(run)[0].show, {
    action: "file_upload",
    file_name: "note.txt",
    file_line: "~/Documents/note.txt · 42 bytes",
    ask_each_reason: "injection",
  });
});

// --- The size forms of Q5 (AM4; DESIGN_SPECS_404 2.2)

test("sizeText gives bytes under 1,000, KB under 1,000,000, and MB, with 1 KB = 1,000 and one decimal cut, not rounded; fileLine joins the shown path and the size with a middle dot", () => {
  const cases: [number, string][] = [
    [0, "0 bytes"],
    [1, "1 bytes"],
    [42, "42 bytes"],
    [999, "999 bytes"],
    [1_000, "1.0 KB"],
    [3_100, "3.1 KB"],
    [3_199, "3.1 KB"],
    [999_999, "999.9 KB"],
    [1_000_000, "1.0 MB"],
    [12_400_000, "12.4 MB"],
    [999_999_999, "999.9 MB"],
  ];
  for (const [bytes, shown] of cases) assert.equal(sizeText(bytes), shown, String(bytes));
  assert.equal(fileLine("~/a.txt", 42), "~/a.txt · 42 bytes");
  assert.equal(fileLine("/tmp/b.bin", 12_400_000), "/tmp/b.bin · 12.4 MB");
});
