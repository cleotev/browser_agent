// form_fill in the extension (#403; spec 17.5, form_fill; plan D16 with AM1, AM2, AM22 to AM24,
// AM28, AM33, AM41, AM50, AM64): the refs of each field at the start, the checks of each field
// before any input, the fill of each field by its backend node id in one runSteps (one generation
// step), the outcome of each field, the dialog and tab-close rules, and the one grant of the
// secret_site steps and the request. The real worker runs on the fake layout of fake_page.ts, the
// fake debugger, and the fake clock. The fields of the fake page hold what the key events and
// insertText typed, a keyDown with the command selectAll empties the focused field, and the
// <select> has a fake type-ahead, as bootSelect of act.test.ts. No test goes through test/fakeext
// or test/fakechrome (spec 10.1).

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { node, PAGE_URL, root, type SessionTree, setTrees, type Shape, TREE } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  errorsLogged,
  flush,
  readFixture,
  request,
  responseTo,
  sayHello,
  stubNavigator,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { type FakeDoc, fakePage } from "./fake_page.ts";
import { answer, own, promptOf, records, SITE, siteGrant } from "./prompt_kit.ts";

const TAB = 12; // The tab of the fixtures.
const STEP = 5;
const KEY = "Input.dispatchKeyEvent";
const INSERT = "Input.insertText";
const FOCUS_NODE = "DOM.focus";
const DESCRIBE = "DOM.describeNode";
const MOUSE = "Input.dispatchMouseEvent";
const EMULATION = "Emulation.setFocusEmulationEnabled";
// The rows of act type and act select in spec 18.1 that a form_fill sends (with no mouse event and
// no snapshot: no click and no protected step), and the commands of an attach.
const ALLOWED = new Set([
  "DOM.getBoxModel",
  "DOM.getNodeForLocation",
  DESCRIBE,
  "DOM.scrollIntoViewIfNeeded",
  "Page.getLayoutMetrics",
  TREE,
  FOCUS_NODE,
  KEY,
  INSERT,
  "Page.enable",
  "Target.setAutoAttach",
  EMULATION,
]);
const TYPE_AHEAD_MS = 1100; // keys.ts: the type-ahead pause with its margin (spec 17.3, Select).
const CHROME_PAUSE_MS = 1010; // The type-ahead pause of Chrome, as in act.test.ts.
const SELECT = 80;
const OPTIONS = ["Red", "Blue"];

// The request of the fixture of #398, and its secret.
const FIXTURE = readFixture("request_form_fill.json");
const FIXTURE_SECRET: string = FIXTURE.args.fields[2].secret.value;
const SITE_STEP = readFixture("request_secret_site_form_fill.json");
assert.equal(FIXTURE.args.fields[2].secret.site, SITE, "the secret of the fixture is for the site of PAGE_URL");
assert.equal(SITE_STEP.inner, true, "the step of the fixture is an inner request");
const SECRET = "LBA-FORM-SECRET-9q";

const STALE = { code: "stale_ref", message: "The page changed since this ref was read." };
const USER_HAS_CONTROL = readFixture("response_error_user_has_control.json").error;

type Run = Env & {
  fields: Map<number, string>; // The text of each field, by backend node id.
  chosen: string; // The option that the <select> shows.
  typeAhead: boolean; // False: a key press on the <select> chooses nothing.
  keys: { at: number; backend: number | undefined; text: string }[]; // Each keyDown with text.
  focused: number | undefined;
  docs: Record<string, FakeDoc>;
  trees: Record<string, SessionTree>;
};

const bullets = (text: string | undefined) => (text === undefined || text === "" ? undefined : "•".repeat([...text].length));

// A text field as Chrome gives it: the field with its value, and a generic node with the static
// text of the value under it (as in secrets.test.ts). An empty field has no value and no text.
function field(role: string, name: string, backend: number, value: string | undefined): Shape {
  if (value === undefined || value === "") return node(role, { name, backend });
  const text = node("StaticText", { name: value, backend: backend * 10 + 2 });
  return node(role, { name, value, backend, kids: [node("generic", { backend: backend * 10 + 1, kids: [text] })] });
}

// The page: the button "Help" (e1), the text field "Name" (e2, 30), the <select> "Color" (e3, 80)
// with Red and Blue, the button "Submit" (e4, 10), the password field "Password" (e5, 31), and the
// textarea "Notes" (e6, 33). So the refs of the fixture (e2, e3, e5) fit.
function topShape(run: Run): Shape {
  return root(
    node("button", { name: "Help", backend: 20 }),
    field("textbox", "Name", 30, run.fields.get(30)),
    node("combobox", { name: "Color", backend: SELECT, value: run.chosen }),
    node("button", { name: "Submit", backend: 10 }),
    field("textbox", "Password", 31, bullets(run.fields.get(31))),
    field("textbox", "Notes", 33, run.fields.get(33)),
  );
}

function topDoc(): FakeDoc {
  return {
    width: 1000,
    height: 700,
    docHeight: 3000,
    nodes: [
      { backend: 2, box: [0, 0, 1000, 3000], name: "BODY" },
      { backend: 20, box: [100, 100, 80, 40], name: "BUTTON" },
      { backend: 30, box: [100, 200, 200, 30], name: "INPUT", attrs: { type: "text" } },
      { backend: SELECT, box: [100, 250, 200, 30], name: "SELECT", kids: [81, 83] },
      { backend: 81, name: "OPTION", attrs: { value: "red" }, kids: [82] },
      { backend: 82, name: "#text", text: "Red" },
      { backend: 83, name: "OPTION", attrs: { value: "blue" }, kids: [84] },
      { backend: 84, name: "#text", text: "Blue" },
      { backend: 10, box: [100, 300, 80, 40], name: "BUTTON" },
      { backend: 31, box: [100, 400, 200, 30], name: "INPUT", attrs: { type: "password" } },
      { backend: 33, box: [100, 450, 300, 100], name: "TEXTAREA" },
    ],
  };
}

// The input of the fake page: DOM.focus names the focused node, a keyDown with the command
// selectAll empties a focused field, and each keyDown with text and each insertText types into
// it. On the <select>, a key press is type-ahead: as in Chrome, only a pause of more than
// CHROME_PAUSE_MS since its last key press starts a new text, and the first option whose label
// starts with the text is chosen.
function trackInput(run: Run) {
  const { results } = run.chrome.debugger;
  const focus = results.get(FOCUS_NODE) as (target: unknown, params: { backendNodeId: number }) => unknown;
  results.set(FOCUS_NODE, (target: unknown, params: { backendNodeId: number }) => {
    const reply = focus(target, params);
    run.focused = params.backendNodeId;
    return reply;
  });
  const write = (text: string) => {
    if (run.focused !== undefined && run.focused !== SELECT) run.fields.set(run.focused, (run.fields.get(run.focused) ?? "") + text);
  };
  let typed = "";
  let lastSelectKey: number | undefined;
  results.set(KEY, (_target: unknown, params: any) => {
    if (params.type !== "keyDown") return {};
    if (params.commands?.includes("selectAll")) {
      if (run.focused !== undefined && run.focused !== SELECT) run.fields.set(run.focused, "");
      return {};
    }
    if (typeof params.text !== "string") return {};
    const now = Date.now();
    run.keys.push({ at: now, backend: run.focused, text: params.text });
    if (run.focused !== SELECT) {
      write(params.text);
      return {};
    }
    if (lastSelectKey === undefined || now - lastSelectKey > CHROME_PAUSE_MS) typed = "";
    lastSelectKey = now;
    typed += params.text;
    const found = OPTIONS.find((label) => label.toLowerCase().startsWith(typed.toLowerCase()));
    if (run.typeAhead && found !== undefined) run.chosen = found;
    return {};
  });
  results.set(INSERT, (_target: unknown, params: any) => {
    write(params.text);
    return {};
  });
}

// A worker on the fake clock with the platform macOS, so a select-all has the command selectAll,
// that owns TAB on PAGE_URL with the fake page. `sites` is the list site_always (#252); with none,
// bootWorker stores the sites of the M1 and M2.1 tests, which hold SITE.
async function bootFill(t: TestContext, { sites }: { sites?: string[] } = {}): Promise<Run> {
  stubNavigator(t, { platform: "macOS" });
  const env = await bootWorker(t, { clock: true, ...(sites === undefined ? {} : { sites: { always: sites } }) });
  const run = env as Run;
  run.fields = new Map([[30, "old"]]);
  run.chosen = "Red";
  run.typeAhead = true;
  run.keys = [];
  run.focused = undefined;
  run.docs = { top: topDoc() };
  run.trees = { top: () => topShape(run) };
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, PAGE_URL);
  setTrees(env.chrome, run.trees);
  fakePage(env.chrome, run.docs);
  trackInput(run);
  t.after(() => {
    assert.deepEqual(commands(run.chrome).filter((method) => !ALLOWED.has(method)), [], "each command is in the rows of act type and select");
    assert.equal(commands(run.chrome).includes(MOUSE), false, "no mouse event");
  });
  return run;
}

let sent = 0;

// A frame, with the clock moved in STEP until its response is out.
async function send(run: Run, frame: Record<string, unknown>) {
  run.port.deliver(frame);
  await flush();
  for (let spent = 0; !answered(run, frame.id as string) && spent < 30_000; spent += STEP) await tick(run, STEP);
  return responseTo(run.port, frame.id as string);
}

function call(run: Run, tool: string, args: object, extra: object = {}) {
  return send(run, request(`${tool}-${++sent}`, tool, { tab_id: TAB, ...args }, extra));
}

// A field of the client: a ref and one of value, option, or a secret field (`field` and the
// `secret` that the daemon adds).
type Item = { ref: string; value?: string; option?: string; field?: string; secret?: object };

// The args of the inner request as the daemon sends them: `fields` with the index of each field,
// with the fields of `omit` left out (they failed in the daemon), and `form_fill`, the input of the
// client with no secret (AM41).
function fillArgs(items: Item[], omit: number[] = []) {
  const form_fill = items.map(({ ref, value, option }) => ({ ref, ...(value === undefined ? {} : { value }), ...(option === undefined ? {} : { option }) }));
  const fields = items.flatMap((item, index) => (omit.includes(index) ? [] : [{ index, ...item }]));
  return { tab_id: TAB, quiet_ms: 0, fields, form_fill };
}

function fill(run: Run, items: Item[], omit: number[] = []) {
  return call(run, "form_fill", fillArgs(items, omit));
}

async function read(run: Run) {
  const response = await call(run, "read_page", { filter: "all" });
  assert.equal(response.ok, true, JSON.stringify(response.error ?? response.prompt));
  return response.result.page.items as any[];
}

// The ref of the item with this name, from a new read: each generation numbers its refs anew.
async function refOf(run: Run, name: string) {
  const item = (await read(run)).find((entry) => entry.name === name);
  assert.ok(item, `an item named ${name}`);
  return item.ref as string;
}

const commandsOf = (run: Run) => run.chrome.debugger.logged("sendCommand");
const inputs = (run: Run) => commandsOf(run).filter(({ method }) => method === KEY || method === INSERT || method === FOCUS_NODE);
const okEntry = (index: number, ref: string) => ({ index, ref, ok: true });
const failedEntry = (index: number, ref: string, error: { code: string; message: string }) => ({ index, ref, ok: false, error });
const ringOf = (run: Run) => (run.chrome.storage.session.data.call_ring ?? []) as any[];
const secretOf = (value = SECRET) => ({ site: SITE, value });

// --- The fill of the fixture (the Hands-on of the extension; AC8, AC9)

test("HOP AM1 the form_fill request of the fixture resolves the three refs before the first input command and fills each node by its backend id", async (t) => {
  const run = await bootFill(t);
  const items = await read(run);
  assert.deepEqual(
    items.filter(({ ref }) => ["e2", "e3", "e5"].includes(ref)).map(({ ref, name }) => [ref, name]),
    [["e2", "Name"], ["e3", "Color"], ["e5", "Password"]],
    "the refs of the fixture fit the page",
  );
  const generation = run.mods.tree.generationOf(TAB);
  const before = commandsOf(run).length;

  const response = await send(run, { ...FIXTURE, id: "fill-hop", client: CLIENT, args: { ...FIXTURE.args, quiet_ms: 0 } });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("form_fill", response.result);
  // The text that each node got: a field with only its value (the select-all of "old"), the
  // option, and the secret.
  assert.deepEqual(run.fields, new Map([[30, "Ada"], [31, FIXTURE_SECRET]]));
  assert.equal(run.chosen, "Blue");
  assert.deepEqual(response.result.result.fields, [okEntry(0, "e2"), okEntry(1, "e3"), okEntry(2, "e5")]);

  const sentNow = commandsOf(run).slice(before);
  const at = (method: string) => sentNow.findIndex((entry) => entry.method === method);
  const describes = sentNow.flatMap((entry, index) => (entry.method === DESCRIBE ? [{ index, backend: entry.params.backendNodeId }] : []));
  assert.deepEqual(describes.slice(0, 3).map(({ backend }) => backend), [30, SELECT, 31], "the checks of each field, in order");
  const firstFocus = at(FOCUS_NODE);
  assert.ok(describes[2].index < firstFocus, "the checks of the three fields before the first input command");
  assert.ok(firstFocus < at(KEY), "no key before the first focus");
  const focuses = sentNow.flatMap((entry, index) => (entry.method === FOCUS_NODE ? [{ index, backend: entry.params.backendNodeId, sessionId: entry.sessionId }] : []));
  assert.deepEqual(focuses.map(({ backend, sessionId }) => [backend, sessionId]), [[30, undefined], [SELECT, undefined], [31, undefined]], "each field by its backend node id, in order");
  const selectAlls = sentNow.flatMap((entry, index) => (entry.method === KEY && entry.params.commands !== undefined ? [{ index, params: entry.params }] : []));
  assert.deepEqual(selectAlls.map(({ params }) => params), [
    { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 4, commands: ["selectAll"] },
    { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 4, commands: ["selectAll"] },
  ]);
  assert.ok(focuses[0].index < selectAlls[0].index && selectAlls[0].index < focuses[1].index, "the select-all of Name after its focus");
  assert.ok(focuses[2].index < selectAlls[1].index, "the select-all of Password after its focus");
  assert.ok(sentNow.every(({ method, sessionId }) => method !== KEY || sessionId === undefined), "the keys go to the top session");
  // The secret goes in with one Input.insertText of the whole value after its select-all, and no
  // key press carries a part of it (#546).
  assert.deepEqual(
    sentNow.filter(({ method }) => method === INSERT).map(({ params, sessionId }) => ({ params, sessionId })),
    [{ params: { text: FIXTURE_SECRET }, sessionId: undefined }],
    "one insert of the secret, on the top session",
  );
  assert.deepEqual(run.keys.filter(({ backend }) => backend === 31), [], "no key press on Password");
  assert.ok(selectAlls[1].index < at(INSERT), "the insert of the secret after the select-all of Password");

  // One runSteps: one pair of focus emulation, and one generation step after the last field.
  assert.deepEqual(sentNow.filter(({ method }) => method === EMULATION).map(({ params }) => params), [{ enabled: true }, { enabled: false }]);
  assert.equal(run.mods.tree.generationOf(TAB), generation + 1);
  assert.equal(response.result.result.page_changed, true);
  assert.equal(response.result.result.generation, generation + 1);
  assert.equal("method" in response.result.result, false);

  // Spec 17.3, Select: the keys of the option start a new type-ahead text after the keys of Name.
  const nameKeys = run.keys.filter(({ backend }) => backend === 30);
  const colorKeys = run.keys.filter(({ backend }) => backend === SELECT);
  assert.deepEqual(nameKeys.map(({ text }) => text).join(""), "Ada");
  assert.deepEqual(colorKeys.map(({ text }) => text).join(""), "Blue");
  assert.ok(colorKeys[0].at - nameKeys.at(-1)!.at >= TYPE_AHEAD_MS, "the type-ahead pause before the option");
  assert.equal(sentNow.some(({ method, params }) => method === KEY && params.code === "Enter"), false, "no Enter");
  assert.equal("masked" in response, false, "a secret field sets no masked");
  assert.equal(JSON.stringify(response).includes(FIXTURE_SECRET), false);
});

// --- The outcome of each field (UC2; AM2, AM64)

test("UC2 a ref of field 1 that is not in the stored tree gives stale_ref for field 1, and fields 2 and 3 are filled", async (t) => {
  const run = await bootFill(t);
  await read(run);

  const response = await fill(run, [
    { ref: "e99", value: "Zed" },
    { ref: "e3", option: "Blue" },
    { ref: "e5", field: "Password", secret: secretOf() },
  ]);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("form_fill", response.result);
  assert.deepEqual(response.result.result.fields, [failedEntry(0, "e99", STALE), okEntry(1, "e3"), okEntry(2, "e5")]);
  assert.equal(run.chosen, "Blue");
  assert.equal(run.fields.get(31), SECRET);
  assert.equal(run.fields.get(30), "old", "the field of the stale ref gets no input");
});

test("UC2 a value on a password field gives use_type_secret for that field and masked true on the response, and the next field runs", async (t) => {
  const run = await bootFill(t);
  await read(run);

  const response = await fill(run, [
    { ref: "e5", value: "x" },
    { ref: "e2", value: "Ada" },
  ]);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("form_fill", response.result);
  assert.deepEqual(response.result.result.fields, [
    failedEntry(0, "e5", { code: "use_type_secret", message: "This is a password field." }),
    okEntry(1, "e2"),
  ]);
  assert.equal(response.masked, true);
  assert.equal(run.fields.get(31), undefined, "nothing went into the password field");
  assert.equal(run.fields.get(30), "Ada");
});

test("UC2 a covered field gets covered, and the next field runs", async (t) => {
  const run = await bootFill(t);
  await read(run);
  run.docs.top.nodes.push({ backend: 90, box: [100, 200, 200, 30], name: "DIV" }); // Over Name, after the read.

  const response = await fill(run, [
    { ref: "e2", value: "Ada" },
    { ref: "e6", value: "Hi" },
  ]);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("form_fill", response.result);
  assert.deepEqual(response.result.result.fields, [
    failedEntry(0, "e2", { code: "covered", message: "Another element covers the target." }),
    okEntry(1, "e6"),
  ]);
  assert.equal("cover" in response.result.page, false, "the cover of a field is no page of the response");
  assert.equal(run.fields.get(30), "old");
  assert.equal(run.fields.get(33), "Hi");
});

test("UC2 a CDP command of a field that Chrome refuses gives cdp_error for that field, and the next field runs", async (t) => {
  const run = await bootFill(t);
  await read(run);
  run.chrome.debugger.failMethod("DOM.focus", "Input refused"); // The focus of the first field.

  const response = await fill(run, [
    { ref: "e2", value: "Ada" },
    { ref: "e6", value: "Hi" },
  ]);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("form_fill", response.result);
  const [first, second] = response.result.result.fields;
  assert.deepEqual(Object.keys(first).sort(), ["error", "index", "ok", "ref"]);
  assert.equal(first.ok, false);
  assert.equal(first.error.code, "cdp_error");
  assert.deepEqual(second, okEntry(1, "e6"));
  assert.equal(run.fields.get(30), "old");
  assert.equal(run.fields.get(33), "Hi");
});

test("AM2 AM64 each field fails: ok true with three errors, and each entry has exactly index, ref, ok, and error, and error has exactly code and message", async (t) => {
  const run = await bootFill(t);
  await read(run);
  const before = inputs(run).length;

  const response = await fill(run, [
    { ref: "e99", value: "x" },
    { ref: "e1", value: "Ada" },
    { ref: "e3", option: "Green" },
  ]);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("form_fill", response.result);
  const { fields } = response.result.result;
  assert.deepEqual(fields, [
    failedEntry(0, "e99", STALE),
    failedEntry(1, "e1", { code: "bad_args", message: "e1 is a button." }),
    failedEntry(2, "e3", { code: "bad_args", message: "No option has that label." }),
  ]);
  for (const entry of fields) {
    assert.deepEqual(Object.keys(entry).sort(), ["error", "index", "ok", "ref"]);
    assert.deepEqual(Object.keys(entry.error).sort(), ["code", "message"]);
  }
  assert.equal(inputs(run).length, before, "no focus and no key");
  assert.equal(run.chosen, "Red");
});

test("AM23 a request with 0 fields sends no input command and runs no quiet wait", async (t) => {
  const run = await bootFill(t);
  await read(run);
  const generation = run.mods.tree.generationOf(TAB);
  const before = commandsOf(run).length;
  const empty = readFixture("request_form_fill_empty.json");

  const response = await send(run, { ...empty, id: "fill-empty", client: CLIENT });

  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("form_fill", response.result);
  assert.deepEqual(response.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PAGE_URL, title: "" },
    result: { ok: true, page_changed: false, generation, fields: [] },
  });
  assert.deepEqual(commandsOf(run).slice(before).map(({ method }) => method), [], "no Input, Emulation, or tree read command");
});

test("AM24 a value with a newline into the textarea Notes sends Input.insertText for the newline and no Enter key event", async (t) => {
  const run = await bootFill(t);
  await read(run);
  const before = commandsOf(run).length;

  const response = await fill(run, [{ ref: "e6", value: "a\nb" }]);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result.fields, [okEntry(0, "e6")]);
  assert.equal(run.fields.get(33), "a\nb");
  const input = commandsOf(run).slice(before).filter(({ method }) => method === KEY || method === INSERT);
  assert.deepEqual(input.filter(({ method }) => method === INSERT).map(({ params }) => params), [{ text: "\n" }]);
  assert.equal(input.some(({ params }) => params.key === "Enter" || params.code === "Enter" || params.text === "\r"), false, "no Enter key");
  assert.deepEqual(input.filter(({ params }) => params.type === "keyDown" && params.text !== undefined).map(({ params }) => params.text), ["a", "b"]);
});

// #550 (AM82): an insert of "\n" into a single-line field submits its form on Chrome 158, so the
// text INPUT gets the value with no "\n" and no "\r", on the key path and in the one insert of a
// value over 200 code points (LONG_TEXT counts the text after the drop). The fake does not submit:
// these checks say only that no command carried a newline (the row CC1-newline checks Chrome).
test("#550 AM24 a value with \\n or \\r into the text field Name goes in with no newline and no Enter, also over 200 code points, and the textarea Notes keeps the newline in its one insertText", async (t) => {
  const run = await bootFill(t);
  const long = `${"x".repeat(150)}\n${"y".repeat(150)}`;
  const longOneLine = "x".repeat(150) + "y".repeat(150);
  const cases: [value: string, want: string, inserts: { text: string }[]][] = [
    ["Ada\nLovelace", "AdaLovelace", []],
    ["Ada\rLove\r\nlace", "AdaLovelace", []],
    [long, longOneLine, [{ text: longOneLine }]],
  ];
  const inputOf = (before: number) => commandsOf(run).slice(before).filter(({ method }) => method === KEY || method === INSERT);

  for (const [value, want, inserts] of cases) {
    const ref = await refOf(run, "Name");
    const before = commandsOf(run).length;
    const response = await fill(run, [{ ref, value }]);
    assert.equal(response.ok, true, JSON.stringify(response.error));
    assert.deepEqual(response.result.result.fields, [okEntry(0, ref)]);
    const input = inputOf(before);
    const sentInserts = input.filter(({ method }) => method === INSERT).map(({ params }) => params);
    assert.equal(sentInserts.some(({ text }) => /[\r\n]/.test(text)), false, `no insert with a newline: ${JSON.stringify(value)}`);
    assert.equal(
      input.some(({ params }) => params.key === "Enter" || params.code === "Enter" || params.text === "\r" || params.text === "\n"),
      false,
      `no Enter key: ${JSON.stringify(value)}`,
    );
    assert.deepEqual(sentInserts, inserts, JSON.stringify(value));
    assert.equal(run.fields.get(30), want);
  }

  const ref = await refOf(run, "Notes");
  const before = commandsOf(run).length;
  const notes = await fill(run, [{ ref, value: long }]);
  assert.equal(notes.ok, true, JSON.stringify(notes.error));
  assert.deepEqual(inputOf(before).filter(({ method }) => method === INSERT).map(({ params }) => params), [{ text: long }], "the textarea keeps the newline");
  assert.equal(run.fields.get(33), long);
});

// --- Dialogs and the end of a tab (AM28, AM33, AM50; spec 17.5, form_fill, item 6)

const DIALOG = { url: PAGE_URL, message: "Leave?", type: "confirm", hasBrowserHandler: false, defaultPrompt: "" };
const DIALOG_ERROR = { code: "dialog_open", message: `A confirm dialog is open on tab ${TAB}.` };

// The command `method` on `backend` opens the dialog, and its reply waits until the end of the test.
function dialogAt(run: Run, method: string, backend: number) {
  const { results } = run.chrome.debugger;
  const base = results.get(method) as (target: unknown, params: any) => unknown;
  results.set(method, (target: unknown, params: any) => {
    if (params.backendNodeId !== backend) return base(target, params);
    run.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", DIALOG);
    return new Promise(() => {});
  });
}

test("AM33 AM50 a dialog after field 1 of a fill of two fields gives ok true, field 1 ok, field 2 dialog_open, and result.dialog", async (t) => {
  const run = await bootFill(t);
  await read(run);
  dialogAt(run, FOCUS_NODE, 33);

  const response = await fill(run, [
    { ref: "e2", value: "Ada" },
    { ref: "e6", value: "Hi" },
  ]);

  assert.equal(response.ok, true, "endForDialog did not end the flight, and the handler answered");
  validateResult("form_fill", response.result);
  assert.deepEqual(response.result.result.fields, [okEntry(0, "e2"), failedEntry(1, "e6", DIALOG_ERROR)]);
  assert.equal(response.result.result.dialog, "confirm");
  assert.equal(response.result.result.page_changed, false);
  assert.deepEqual(response.result.page.dialog, { message: "Leave?" });
  assert.equal(run.fields.get(30), "Ada", "the field before the dialog keeps its text");
  assert.equal(run.fields.get(33), undefined);
});

test("a dialog during the checks gives the failure form dialog_open with page.dialog and no fields", async (t) => {
  const run = await bootFill(t);
  await read(run);
  dialogAt(run, DESCRIBE, 30);
  const before = inputs(run).length;

  const response = await fill(run, [
    { ref: "e2", value: "Ada" },
    { ref: "e6", value: "Hi" },
  ]);

  assert.equal(response.ok, false);
  assert.equal("result" in response, false, "no fields");
  assert.deepEqual(response.error, { ...DIALOG_ERROR, fix: "Call act with action dialog.", source: "builtin" });
  assert.deepEqual(response.page, { untrusted: true, dialog: { type: "confirm", message: "Leave?" } });
  assert.equal(inputs(run).length, before, "no input");
});

test("an option that the stored tree does not show after the wait gets the not-chosen bad_args", async (t) => {
  const run = await bootFill(t);
  await read(run);
  run.typeAhead = false; // The page keeps Red.

  const response = await fill(run, [
    { ref: "e3", option: "Blue" },
    { ref: "e2", value: "Ada" },
  ]);

  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result.result.fields, [
    failedEntry(0, "e3", { code: "bad_args", message: "e3 shows another option." }),
    okEntry(1, "e2"),
  ]);
  assert.equal(run.chosen, "Red");
});

test("a tab close during the fill ends the call at once", async (t) => {
  const run = await bootFill(t);
  await read(run);
  const { results } = run.chrome.debugger;
  const focus = results.get(FOCUS_NODE) as (target: unknown, params: any) => unknown;
  let held = false;
  results.set(FOCUS_NODE, (target: unknown, params: any) => {
    held = true;
    focus(target, params);
    return new Promise(() => {});
  });
  run.port.deliver(request("fill-close", "form_fill", fillArgs([{ ref: "e2", value: "Ada" }, { ref: "e6", value: "Hi" }])));
  await flush();
  for (let spent = 0; !held && spent < 5_000; spent += STEP) await tick(run, STEP);
  assert.equal(held, true, "the focus of field 1 is out");
  assert.equal(answered(run, "fill-close"), false);

  run.chrome.closeTab(TAB);
  run.chrome.debugger.closeTarget(TAB);
  await flush(); // The fake clock does not move.

  assert.equal(responseTo(run.port, "fill-close").error.code, "unknown_tab");
});

// --- The checks of the pipeline (UC12; AC19)

test("a tab in state user returns user_has_control with no CDP command, and a top site with no answer opens the site prompt before any input", async (t) => {
  const run = await bootFill(t, { sites: [] });
  let before = commandsOf(run).length;

  const asked = promptOf(await fill(run, [{ ref: "e2", value: "Ada" }]));
  assert.deepEqual({ kind: asked.kind, rules: asked.rules, site: asked.site }, { kind: "site", rules: ["site"], site: SITE });
  assert.equal(commandsOf(run).length, before, "the site prompt before any command");

  const handed = await call(run, "hand_over", { reason: "Pick a seat" });
  assert.equal(handed.ok, true, JSON.stringify(handed.error));
  before = commandsOf(run).length;
  const refused = await fill(run, [{ ref: "e2", value: "Ada" }]);
  assert.deepEqual(refused.error, USER_HAS_CONTROL);
  assert.equal(commandsOf(run).length, before, "no CDP command");
  assert.equal(run.fields.get(30), "old");
});

// --- The one grant of the steps and the request (AM21, AM41; AC14)

test("AM41 one Allow once of the site prompt of the secret_site step lets the form_fill request of the same call pass with no second prompt, also when the request leaves out a failed field", async (t) => {
  const run = await bootFill(t, { sites: [] });
  await answer(run, promptOf(await call(run, "read_page", { filter: "all" })).id, "allow", { choice: "once" });
  await read(run);
  const items: Item[] = [
    { ref: "e2", value: "Ada" },
    { ref: "e3", option: "Blue" },
    { ref: "e5", field: "Password", secret: secretOf() },
  ];
  const { form_fill } = fillArgs(items);
  const step = () => send(run, { ...SITE_STEP, id: `secret_site-${++sent}`, client: CLIENT, args: { tab_id: TAB, ref: "e5", form_fill } });

  const first = promptOf(await step());
  assert.deepEqual({ kind: first.kind, site: first.site }, { kind: "site", site: SITE });
  await answer(run, first.id, "allow", { choice: "once" });
  const second = await step();
  assert.equal(second.ok, true, JSON.stringify(second.error));
  assert.deepEqual(second.result.result, { top_site: SITE, frame_site: SITE });

  // The option field failed in the daemon, so the request leaves it out, and its form_fill stays.
  const filled = await fill(run, items, [1]);
  assert.equal(filled.ok, true, JSON.stringify(filled.error ?? filled.prompt));
  assert.deepEqual(records(run), [], "no second prompt");
  assert.deepEqual(filled.grant, siteGrant(SITE));
  assert.deepEqual(filled.result.result.fields, [okEntry(0, "e2"), okEntry(2, "e5")]);
  assert.equal(run.fields.get(31), SECRET);
  assert.equal(run.chosen, "Red", "the field that the request left out gets no input");
  assert.equal(run.chrome.storage.session.data.grants, undefined, "the response of the form_fill ends the grant");

  assert.equal(promptOf(await step()).kind, "site", "the next step asks again");
  const ring = ringOf(run);
  assert.deepEqual(ring.filter(({ tool }) => tool === "form_fill").map(({ field, status, site }) => ({ field, status, site })), [
    { field: "Password", status: "ok", site: SITE },
  ]);
  assert.deepEqual(ring.filter(({ tool }) => tool === "act" || tool === "secret_site"), [], "no act row and no row of a step");
});

// --- T7 (AC15)

test("T7 the value of a secret field is in no response, stored value, or console line", async (t) => {
  const run = await bootFill(t);
  const logged: unknown[] = [];
  for (const method of ["log", "warn", "info", "debug"] as const) t.mock.method(console, method, (...args: unknown[]) => void logged.push(args));
  await read(run);
  const seen: object[] = [];
  run.mods.dispatch.onCall((event: any) => {
    if (event.phase === "end" && event.call.tool === "form_fill") seen.push(structuredClone(event.call.args));
  });

  const filled = await fill(run, [
    { ref: "e2", value: "Ada" },
    { ref: "e5", field: "Password", secret: secretOf() },
  ]);
  assert.equal(filled.ok, true, JSON.stringify(filled.error));
  assert.equal(run.fields.get(31), SECRET);
  const password = await refOf(run, "Password");
  const mismatch = await fill(run, [{ ref: password, field: "Password", secret: { site: "example.com", value: SECRET } }]);
  assert.deepEqual(mismatch.result.result.fields, [failedEntry(0, password, { code: "secret_site_mismatch", message: "The user has this secret for another site, not for this page." })]);
  await read(run);

  assert.equal(seen.length, 2, "the end of each form_fill");
  assert.deepEqual(seen.flatMap((args: any) => args.fields.filter((item: any) => "secret" in item)), [], "after takeFieldSecrets no field has secret");
  const frames = JSON.stringify(run.chrome.ports.flatMap((port) => port.posted));
  assert.equal(frames.includes(SECRET), false, "no frame on the native port");
  const stored = JSON.stringify([run.chrome.storage.session.data, run.chrome.storage.local.data]);
  assert.equal(stored.includes(SECRET), false, "no stored value");
  assert.equal(JSON.stringify([...errorsLogged(), ...logged]).includes(SECRET), false, "no console line");
});
