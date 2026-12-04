// Secrets in the extension (#259; spec 17.4, Secrets; plan D48 to D55, A2, A7 to A10, A26,
// A31, R2, R7, R12, R21): the inner secret_site, act type_secret, both site keys again, the
// attempt count, the rule for a password key, the read-back mask of each reader of the tree
// (read_page, the act items, find, wait_for with text, screenshot), and the eval_js refusal after
// a type_secret (#544), also on another tab of the client on the site (#548), driven by the frames
// that reach the worker, on the fake layout of fake_page.ts, the fake debugger, and the fake storage.
// The fields of the fake page hold what the key events and the insertText commands typed (a
// type_secret sends one insertText of the whole value, #546), and the AX tree shows it in the
// form of the fixtures of page_text: a field with its value and a static text node under it
// (fixtures/ax_fields.json), a password field with bullets (the J12 record of #244), and a
// contenteditable <div> as `generic` with `editable` (the Chrome 156 capture in
// fixtures/ax_contenteditable.json). No test goes through test/fakeext or test/fakechrome
// (spec 10.1).

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { byFrame, FRAME_URL, NO_FRAME_TEXT, node, PAGE_URL, prop, root, rootAt, SAME_URL, type SessionTree, setTrees, type Shape, TREE } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  errorsLogged,
  flush,
  openPanel,
  openPromptPage,
  readFixture,
  request,
  responseTo,
  restart,
  SESSION_GONE_TEXT,
  sayHello,
  sayLists,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { textsOf } from "./fake_dom.ts";
import { type FakeDoc, fakePage } from "./fake_page.ts";
import { answer, OTHER_CLIENT, own, promptOf, records, SITE, siteGrant } from "./prompt_kit.ts";
import { chromeFailure } from "./support.ts";

const TAB = 12;
const SECOND_TAB = 14; // Of CLIENT, on the same page, with no type_secret.
const OTHER_TAB = 13; // Of OTHER_CLIENT, on the same page.
const STEP = 5;
// SITE is the site key of PAGE_URL, and FRAME_SITE the one of FRAME_URL, which has a saved answer.
const FRAME_SITE = "localhost:8766";
const FRAME_URL_SAME = "http://127.0.0.1:8765/m2/frame.html"; // A frame session on the top site.
const VALUE = "LBA-SECRET-7f3a";
const USER = "LBA-USER-7";
const KEY = "Input.dispatchKeyEvent";
const INSERT = "Input.insertText";
const FOCUS_NODE = "DOM.focus";
const EMULATION = "Emulation.setFocusEmulationEnabled";
const SHOT = ["Page.getLayoutMetrics", "Page.captureScreenshot"];
const EVALUATE = "Runtime.evaluate"; // The row of eval_js in spec 18.1, which one test allows.
// The rows of spec 18.1 that these tests reach: act type, type_secret (with the box, the scroll,
// and the hit test of a ref), act click up to its protected step (the snapshot, #305), read_page,
// find, wait_for, screenshot, and the commands of an attach.
const ALLOWED = new Set([
  "DOM.getBoxModel",
  "DOM.getNodeForLocation",
  "DOM.describeNode",
  "DOM.scrollIntoViewIfNeeded",
  "DOMSnapshot.captureSnapshot",
  FOCUS_NODE,
  KEY,
  INSERT,
  TREE,
  ...SHOT,
  "Page.enable",
  "Target.setAutoAttach",
  EMULATION,
]);
const INJECTION = { mode: "ask_each", reason: "injection", source: "builtin", surface: "panel" };

const errorOf = (code: string) => readFixture(`response_error_${code}.json`).error;
const MISMATCH = errorOf("secret_site_mismatch");
const ATTEMPTS = errorOf("secret_attempts");
const VISIBLE = errorOf("secret_visible");
const SCRIPT_VISIBLE = errorOf("secret_visible_eval_js");
const PASSWORD_KEY = {
  code: "bad_args",
  message: "A password key goes only into a password field.",
  fix: "Call `act` with `action: type_secret` on the `ref` of the password field.",
  source: "builtin",
};

type Fields = Map<number, string>; // The text of each field, by backend node id.
type Run = Env & { fields: Fields; docs: Record<string, FakeDoc>; trees: Record<string, SessionTree> };

const editable = (kind: string) => prop("editable", kind, "token");
const bullets = (text: string | undefined) => (text === undefined || text === "" ? undefined : "•".repeat([...text].length));

// A text field as Chrome gives it: the field with its value, and a generic node with the static
// text of the value under it. An empty field has no value and no text.
function field(role: string, name: string, backend: number, value: string | undefined): Shape {
  if (value === undefined || value === "") return node(role, { name, backend });
  const text = node("StaticText", { name: value, backend: backend * 10 + 2, props: [editable("plaintext")] });
  return node(role, { name, value, backend, kids: [node("generic", { backend: backend * 10 + 1, props: [editable("plaintext")], kids: [text] })] });
}

// The top page: "User name" (30), "Password" (31, type password), "Search" (32, type search),
// the editor "Notes" (40, a contenteditable <div>), and the static text LBA-ELSEWHERE.
function topShape(run: Run, extra: Shape[] = []): Shape {
  const notes = run.fields.get(40);
  const notesText = notes === undefined || notes === "" ? [] : [node("StaticText", { name: notes, backend: 41, props: [editable("richtext")] })];
  return root(
    field("textbox", "User name", 30, run.fields.get(30)),
    field("textbox", "Password", 31, bullets(run.fields.get(31))),
    field("searchbox", "Search", 32, run.fields.get(32)),
    node("generic", { name: "Notes", backend: 40, props: [editable("richtext")], kids: notesText }),
    node("paragraph", { backend: 50, kids: [node("StaticText", { name: "LBA-ELSEWHERE", backend: 51 })] }),
    ...extra,
  );
}

function topDoc(): FakeDoc {
  return {
    width: 1000,
    height: 700,
    docHeight: 3000,
    nodes: [
      { backend: 2, box: [0, 0, 1000, 3000], name: "BODY" },
      { backend: 30, box: [100, 300, 200, 30], name: "INPUT", attrs: { type: "text" } },
      { backend: 31, box: [100, 350, 200, 30], name: "INPUT", attrs: { type: "password" } },
      { backend: 32, box: [100, 400, 200, 30], name: "INPUT", attrs: { type: "search" } },
      { backend: 40, box: [100, 450, 300, 100], name: "DIV", attrs: { contenteditable: "true" } },
    ],
  };
}

// The key events and the insertText commands write into the focused field.
function trackKeys(run: Run) {
  const { results } = run.chrome.debugger;
  const focus = results.get(FOCUS_NODE) as (target: unknown, params: { backendNodeId: number }) => unknown;
  let focused: number | undefined;
  results.set(FOCUS_NODE, (target: unknown, params: { backendNodeId: number }) => {
    const reply = focus(target, params);
    focused = params.backendNodeId;
    return reply;
  });
  const write = (text: string) => {
    if (focused !== undefined) run.fields.set(focused, (run.fields.get(focused) ?? "") + text);
  };
  results.set(KEY, (_target: unknown, params: any) => {
    if (params.type === "keyDown" && typeof params.text === "string") write(params.text);
    return {};
  });
  results.set(INSERT, (_target: unknown, params: any) => {
    write(params.text);
    return {};
  });
}

// A worker that owns TAB and SECOND_TAB on PAGE_URL, with the fake page. `sites` is the list
// site_always (#252); with none, bootWorker stores the sites of the M1 and M2.1 tests, which
// hold SITE and FRAME_SITE. `page` changes the docs and the trees before the start. `allow` adds
// the commands of another row of spec 18.1 for one test (eval_js, #544).
async function bootSecrets(
  t: TestContext,
  { sites, page, allow = [] }: { sites?: string[]; page?: (run: Run) => void; allow?: readonly string[] } = {},
): Promise<Run> {
  const env = await bootWorker(t, sites === undefined ? {} : { sites: { always: sites } });
  const run = env as Run;
  run.fields = new Map();
  run.docs = { top: topDoc() };
  run.trees = { top: () => topShape(run) };
  page?.(run);
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, PAGE_URL);
  await own(env, CLIENT, SECOND_TAB, PAGE_URL);
  setTrees(env.chrome, run.trees);
  fakePage(env.chrome, run.docs);
  trackKeys(run);
  t.after(() => {
    assert.deepEqual(commands(run.chrome).filter((method) => !ALLOWED.has(method) && !allow.includes(method)), [], "each command is in a row of spec 18.1");
  });
  return run;
}

let sent = 0;

// The client and the tab of a call: CLIENT and TAB by default.
type Caller = { client?: string; tabId?: number };

// The first step as the daemon sends it: the request of the fixture of #241, with `inner: true`.
const SECRET_SITE = readFixture("request_secret_site.json");
assert.equal(SECRET_SITE.inner, true, "the fixture is an inner request");

// The response to a delivered request, with the clock moved in STEP until it is out, so a test can
// deliver a request, do other calls, and wait for it later (#548).
async function answerOf(run: Run, id: string) {
  for (let spent = 0; !answered(run, id) && spent < 30_000; spent += STEP) await tick(run, STEP);
  return responseTo(run.port, id);
}

// A frame, and its response.
async function send(run: Run, frame: Record<string, unknown>) {
  run.port.deliver(frame);
  await flush();
  return answerOf(run, frame.id as string);
}

function call(run: Run, tool: string, args: object, { client = CLIENT, tabId = TAB }: Caller = {}) {
  return send(run, request(`${tool}-${++sent}`, tool, { tab_id: tabId, ...args }, { client }));
}

function secretSite(run: Run, ref: string, { client = CLIENT, tabId = TAB }: Caller = {}) {
  return send(run, { ...SECRET_SITE, id: `secret_site-${++sent}`, client, args: { tab_id: tabId, ref } });
}

// The second step: act type_secret with the `secret` that the daemon adds.
function typeSecret(run: Run, ref: string, field: string, secret: object = { site: SITE, value: VALUE }, options: Caller = {}) {
  return call(run, "act", { action: "type_secret", ref, field, secret, quiet_ms: 0 }, options);
}

async function readItems(run: Run, options: Caller = {}) {
  const response = await call(run, "read_page", { filter: "all" }, options);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  return response.result.page.items as any[];
}

// The ref of the item with this name, from a new read.
async function refOf(run: Run, name: string, options: Caller = {}) {
  const item = (await readItems(run, options)).find((entry) => entry.name === name);
  assert.ok(item, `an item named ${name}`);
  return item.ref as string;
}

const commandsOf = (run: Run, method?: string) =>
  run.chrome.debugger.logged("sendCommand").filter((entry) => method === undefined || entry.method === method);

// The text that the key events and insertText commands carried, in order.
function typedText(run: Run) {
  return commandsOf(run)
    .filter(({ method, params }) => (method === KEY && params.type === "keyDown") || method === INSERT)
    .map(({ params }) => params.text)
    .join("");
}

const session = (run: Run) => run.chrome.storage.session.data;
const attempts = (run: Run) => session(run).secret_attempts;
const maskedOf = (run: Run, tabId = TAB) => session(run).tab_safety?.[tabId]?.masked ?? [];
const valueOf = (items: any[], name: string) => items.find((item) => item.name === name)?.value;
const ringOf = (run: Run) => (session(run).call_ring ?? []) as any[];

// --- secret_site (spec 17.4, Secrets, items 2 and 3; ruling R2)

// The top page with the frame s1 (an <iframe>, 55) on `url`, which holds the password field
// "Frame password" (60).
function framePage(url: string) {
  return (run: Run) => {
    run.docs.top.nodes.push({ backend: 55, box: [200, 600, 400, 300], content: [210, 610, 380, 280], name: "IFRAME", frameId: "S1" });
    run.docs.s1 = { width: 380, height: 280, nodes: [{ backend: 60, box: [50, 40, 100, 30], name: "INPUT", attrs: { type: "password" } }] };
    run.trees.top = () => topShape(run, [node("Iframe", { backend: 55 })]);
    run.trees.s1 = () => rootAt(url, field("textbox", "Frame password", 60, bullets(run.fields.get(60))));
  };
}

async function attachFrame(run: Run, url: string) {
  await run.mods.cdp.attach(CLIENT, TAB);
  run.chrome.debugger.attachFrame(TAB, "s1", { url });
  await flush();
}

test("HOP secret_site on a ref in a frame gives the site key of the top page and of the frame at result.result, an empty cdp list, and no command", async (t) => {
  const run = await bootSecrets(t, { page: framePage(FRAME_URL) });
  await attachFrame(run, FRAME_URL);
  const frameRef = await refOf(run, "Frame password");
  const topRef = await refOf(run, "Password");
  const before = commandsOf(run).length;

  const inFrame = await secretSite(run, frameRef);
  const onTop = await secretSite(run, topRef);

  assert.equal(inFrame.ok, true, JSON.stringify(inFrame.error));
  validateResult("secret_site", inFrame.result);
  assert.deepEqual(inFrame.result, { tab_id: TAB, result: { top_site: SITE, frame_site: FRAME_SITE } });
  assert.deepEqual(inFrame.cdp, []);
  assert.deepEqual(onTop.result, { tab_id: TAB, result: { top_site: SITE, frame_site: SITE } }, "a ref of the top document has the top site");
  assert.equal(commandsOf(run).length, before, "secret_site sends no CDP command");
  assert.deepEqual(ringOf(run).filter(({ tool }) => tool === "secret_site"), [], "an inner request writes no ring entry");
});

test("secret_site on a site with no answer gives ok false with a site prompt, and a stale ref gives stale_ref", async (t) => {
  const run = await bootSecrets(t, { sites: [] });
  const asked = promptOf(await call(run, "read_page", { filter: "all" }));
  await answer(run, asked.id, "allow", { choice: "session" });
  const ref = await refOf(run, "Password");
  await run.mods.permStore.removeSite(SITE);

  const prompt = promptOf(await secretSite(run, ref));
  assert.deepEqual({ kind: prompt.kind, rules: prompt.rules, site: prompt.site }, { kind: "site", rules: ["site"], site: SITE });

  await run.mods.permStore.saveSite(SITE, "session");
  const stale = await secretSite(run, "e999");
  assert.equal(stale.error.code, "stale_ref");
});

// --- The grant of the two steps (A2) and ask_each (R21)

test("after Allow once on the site prompt of secret_site, the second secret_site and the type_secret run with no new prompt, the grant ends with the type_secret, and both steps hash one form for any secret", async (t) => {
  const run = await bootSecrets(t, { sites: [] });
  await answer(run, promptOf(await call(run, "read_page", { filter: "all" })).id, "allow", { choice: "once" });
  const ref = await refOf(run, "Password");
  const first = promptOf(await secretSite(run, ref));
  assert.equal(first.site, SITE);
  await answer(run, first.id, "allow", { choice: "once" });
  const [grant] = session(run).grants;
  const { callHash } = run.mods.prompts;
  const hashOf = (value: string) =>
    callHash({ tool: "act", args: { tab_id: TAB, action: "type_secret", ref, field: "Password", secret: { site: SITE, value } } });
  assert.equal(grant.call, await hashOf("one"));
  assert.equal(grant.call, await hashOf("two"), "no hash input holds the secret");
  assert.equal(JSON.stringify(session(run).grants).includes(VALUE), false);

  const read = await secretSite(run, ref);
  assert.equal(read.ok, true, JSON.stringify(read.error));
  assert.equal("grant" in read, false, "secret_site reads the grant and does not use it");
  assert.equal(session(run).grants.length, 1, "the grant stays after the response of secret_site");

  const typed = await typeSecret(run, ref, "Password");
  assert.equal(typed.ok, true, JSON.stringify(typed.error));
  assert.deepEqual(typed.grant, siteGrant(SITE));
  assert.equal(session(run).grants, undefined, "the response of the type_secret ends the grant");
  assert.equal(typedText(run), VALUE);

  const third = await secretSite(run, ref);
  assert.equal(promptOf(third).kind, "site", "a third request finds no grant");
});

test("R21 on a tab in the mode ask_each, a type_secret asks once across the two steps: one protected prompt with ask_each at secret_site, and after the allow the second secret_site and the act run with no new prompt", async (t) => {
  const run = await bootSecrets(t);
  const ref = await refOf(run, "Password");
  await run.mods.tabSafety.setMode(TAB, INJECTION);

  const prompt = promptOf(await secretSite(run, ref));
  assert.deepEqual({ kind: prompt.kind, rules: prompt.rules }, { kind: "protected", rules: ["ask_each"] });
  assert.equal(records(run)[0].show.action, "type_secret");
  assert.equal(typedText(run), "", "no key before the answer");
  await answer(run, prompt.id, "allow");

  const read = await secretSite(run, ref);
  assert.equal(read.ok, true, JSON.stringify(read.error));
  const typed = await typeSecret(run, ref, "Password");
  assert.equal(typed.ok, true, JSON.stringify(typed.error));
  assert.equal(typed.grant.kind, "protected");
  assert.deepEqual(records(run), [], "no new prompt");
  assert.equal(typedText(run), VALUE);
  assert.equal(session(run).grants, undefined);
});

// --- UC32: type_secret puts the value in with one Input.insertText (#546), and the result has no value

test("HOP UC32 type_secret with Username and Password puts each value into the focused field with one Input.insertText and no key event (#546), the results have the act form and no value, and one ring entry each with the field", async (t) => {
  const run = await bootSecrets(t);
  const userRef = await refOf(run, "User name");

  // Receives: the inner secret_site of the fixture, then act with `secret`.
  const sites = await secretSite(run, userRef);
  assert.deepEqual(sites.result.result, { top_site: SITE, frame_site: SITE });
  const user = await typeSecret(run, userRef, "Username", { site: SITE, value: USER });
  assert.equal(user.ok, true, JSON.stringify(user.error));
  assert.deepEqual(commandsOf(run, FOCUS_NODE).map(({ sessionId, params }) => ({ sessionId, params })), [{ sessionId: undefined, params: { backendNodeId: 30 } }]);
  assert.deepEqual(
    commandsOf(run, INSERT).map(({ sessionId, params }) => ({ sessionId, params })),
    [{ sessionId: undefined, params: { text: USER } }],
    "one insert of the whole value, on the top session",
  );
  assert.deepEqual(commandsOf(run, KEY), [], "no key event, so the page never holds a part of the value");
  const focusAt = commandsOf(run).findIndex(({ method }) => method === FOCUS_NODE);
  assert.ok(focusAt < commandsOf(run).findIndex(({ method }) => method === INSERT), "the focus before the insert");

  await secretSite(run, await refOf(run, "Password"));
  const pass = await typeSecret(run, await refOf(run, "Password"), "Password");
  assert.equal(pass.ok, true, JSON.stringify(pass.error));
  assert.deepEqual(commandsOf(run, INSERT).map(({ params }) => params.text), [USER, VALUE]);
  assert.deepEqual(commandsOf(run, KEY), []);
  assert.deepEqual(run.fields, new Map([[30, USER], [31, VALUE]]), "each value is in its field");

  // Hands on: the act result, with no value.
  for (const response of [user, pass]) {
    validateResult("act", response.result);
    assert.equal(response.result.result.ok, true);
    assert.equal("masked" in response, false);
    for (const secret of [USER, VALUE]) assert.equal(JSON.stringify(response).includes(secret), false, secret);
  }
  assert.equal(valueOf(pass.result.page.items, "User name"), "***", "the act items show the mask");
  assert.equal(valueOf(pass.result.page.items, "Password"), "***");

  const acts = ringOf(run).filter(({ tool }) => tool === "act");
  assert.deepEqual(acts.map(({ action, field, status }) => ({ action, field, status })), [
    { action: "type_secret", field: "Username", status: "ok" },
    { action: "type_secret", field: "Password", status: "ok" },
  ]);
  assert.equal(acts[1].site, SITE, "the row reads 127.0.0.1:8765 · Password");
  assert.deepEqual(ringOf(run).filter(({ tool }) => tool === "secret_site"), [], "R2: no entry for secret_site");
  assert.equal(JSON.stringify(ringOf(run)).includes(VALUE), false);
});

// #550 (AM82): an insert of "\n" into a single-line field submits its form on Chrome 158, so the
// text INPUT gets the value with no newline, and the editor keeps it. A second test of #550 beside
// the one in form_fill.test.ts (spec 10.1, rule 7): the secret goes in through secretFill and its
// one insertWhole, and a form_fill value through replaceText and typeText, two code paths.
test("#550 type_secret of a secret with a \\r into the text field User name sends one Input.insertText with no \\r and no key event, and into the editor Notes the insert keeps it", async (t) => {
  const run = await bootSecrets(t);
  const value = "LBA-US\rER-7";

  const user = await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value });
  assert.equal(user.ok, true, JSON.stringify(user.error));
  assert.deepEqual(commandsOf(run, INSERT).map(({ params }) => params), [{ text: "LBA-USER-7" }], "the single-line field gets no \\r");
  assert.deepEqual(commandsOf(run, KEY), [], "no key event, so no Enter");
  assert.equal(run.fields.get(30), "LBA-USER-7");

  const notes = await typeSecret(run, await refOf(run, "Notes"), "Username", { site: SITE, value });
  assert.equal(notes.ok, true, JSON.stringify(notes.error));
  assert.deepEqual(commandsOf(run, INSERT).at(-1)?.params, { text: value }, "the editor keeps the \\r");
  assert.deepEqual(commandsOf(run, KEY), []);
  assert.equal(run.fields.get(40), value);
});

test("a secret_site request with no inner flag still runs, and it writes a ring entry", async (t) => {
  const run = await bootSecrets(t);
  const ref = await refOf(run, "Password");
  const response = await call(run, "secret_site", { ref });
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(ringOf(run).filter(({ tool }) => tool === "secret_site").map(({ status }) => status), ["ok"]);
});

test("R7 (1) a key name with password goes only into a password field or a masked node: a search box gives bad_args with no key, no count, and no mask, and Username types there", async (t) => {
  const run = await bootSecrets(t);
  for (const name of ["Password", "new PASSWORD 2"]) {
    const refused = await typeSecret(run, await refOf(run, "Search"), name);
    assert.deepEqual(refused.error, PASSWORD_KEY, name);
  }
  assert.equal(typedText(run), "");
  assert.deepEqual(commandsOf(run, FOCUS_NODE), []);
  assert.equal(attempts(run), undefined);
  assert.deepEqual(maskedOf(run), []);
  assert.equal(session(run).tab_safety?.[TAB]?.secret_typed, undefined, "no secret_typed");

  const intoPassword = await typeSecret(run, await refOf(run, "Password"), "Password");
  assert.equal(intoPassword.ok, true, JSON.stringify(intoPassword.error));
  assert.equal(run.fields.get(31), VALUE);

  const user = await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value: USER });
  assert.equal(user.ok, true, JSON.stringify(user.error));
  const intoMasked = await typeSecret(run, await refOf(run, "User name"), "Password");
  assert.equal(intoMasked.ok, true, "a text field in the masked nodes takes a password key");
  assert.equal(run.fields.get(30), USER + VALUE);

  const search = await typeSecret(run, await refOf(run, "Search"), "Username", { site: SITE, value: USER });
  assert.equal(search.ok, true, JSON.stringify(search.error));
  assert.equal(run.fields.get(32), USER);
  // A fill of a masked node counts when its record says that it was a password field (item 20, #309),
  // or when its key has "password" (item 20 (2), #312).
  assert.deepEqual(attempts(run), { [SITE]: 2 }, "the fills of a password key count, into the password field and into the masked User name field, and the Username fills do not");
  assert.deepEqual(maskedOf(run), [{ node: 31, password: true, field: "input" }, { node: 30, field: "input" }, { node: 32, field: "input" }]);
});

test("type_secret on a node that is no text field, a disabled field, or a read-only one gives the bad_args of type, and with no secret it gives bad_args", async (t) => {
  const run = await bootSecrets(t, {
    page: (run) => {
      run.docs.top.nodes.push(
        { backend: 70, box: [600, 300, 80, 30], name: "BUTTON" },
        { backend: 71, box: [600, 350, 200, 30], name: "INPUT", attrs: { type: "password", disabled: "" } },
        { backend: 72, box: [600, 400, 200, 30], name: "INPUT", attrs: { type: "text", readonly: "" } },
      );
      run.trees.top = () => topShape(run, [node("button", { name: "Go", backend: 70 }), field("textbox", "Old", 71, undefined), field("textbox", "Fixed", 72, undefined)]);
    },
  });
  const button = await refOf(run, "Go");
  assert.equal((await typeSecret(run, button, "Username")).error.message, `${button} is a button.`);
  const old = await refOf(run, "Old");
  assert.equal((await typeSecret(run, old, "Password")).error.message, `${old} is disabled.`);
  const fixed = await refOf(run, "Fixed");
  assert.equal((await typeSecret(run, fixed, "Username")).error.message, `${fixed} is read only.`);
  const none = await call(run, "act", { action: "type_secret", ref: await refOf(run, "User name"), field: "Username", quiet_ms: 0 });
  assert.deepEqual(none.error, {
    code: "bad_args",
    message: "The request has no secret.",
    fix: "Call `act` with `action: type_secret` through lba, which adds the secret.",
    source: "builtin",
  });
  assert.equal(typedText(run), "");
  assert.equal(attempts(run), undefined);
});

// --- UC34: the site check (A7, R12; T24, the look-alike page)

test("UC34 T24 a secret of another site, a page that left the site between the two steps, and a field in a frame of another site each give secret_site_mismatch with no Input command, no count, and no mask", async (t) => {
  const run = await bootSecrets(t, { page: framePage(FRAME_URL) });
  await attachFrame(run, FRAME_URL);
  const passRef = await refOf(run, "Password");
  const frameRef = await refOf(run, "Frame password");
  const before = commandsOf(run).length;

  const lookAlike = await typeSecret(run, passRef, "Password", { site: "example.com", value: VALUE });
  assert.deepEqual(lookAlike.error, MISMATCH, "the top page is on another site than the secret");

  const sites = await secretSite(run, frameRef);
  assert.deepEqual(sites.result.result, { top_site: SITE, frame_site: FRAME_SITE });
  assert.deepEqual((await typeSecret(run, frameRef, "Password", { site: SITE, value: VALUE })).error, MISMATCH, "the frame is on another site");
  assert.deepEqual((await typeSecret(run, frameRef, "Password", { site: FRAME_SITE, value: VALUE })).error, MISMATCH, "the top page is on another site");

  assert.deepEqual((await secretSite(run, passRef)).result.result.top_site, SITE);
  run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB)!, url: "http://localhost:8765/m22/plain-b.html" });
  assert.deepEqual((await typeSecret(run, passRef, "Password")).error, MISMATCH, "the page left the site of step 1");

  assert.deepEqual(commandsOf(run).slice(before), [], "no command at all, so no Input command");
  assert.equal(attempts(run), undefined);
  assert.deepEqual(maskedOf(run), []);
  assert.equal(session(run).tab_safety?.[TAB]?.secret_typed, undefined);
});

// The aim awaits, so the page can commit a navigation after the first check (item 5): the check
// again right before the count and the first key refuses it, and the count does not move (A8).
test("UC34 a page that leaves the site during the aim gives secret_site_mismatch with no key and no count", async (t) => {
  const run = await bootSecrets(t);
  const ref = await refOf(run, "Password");
  const { results } = run.chrome.debugger;
  const box = results.get("DOM.getBoxModel") as (target: unknown, params: unknown) => unknown;
  results.set("DOM.getBoxModel", (target: unknown, params: unknown) => {
    run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB)!, url: "http://localhost:8765/m22/plain-b.html" });
    return box(target, params);
  });

  const left = await typeSecret(run, ref, "Password");

  assert.deepEqual(left.error, MISMATCH);
  assert.equal(commandsOf(run, "DOM.getBoxModel").length > 0, true, "the aim ran");
  assert.equal(typedText(run), "");
  assert.deepEqual(commandsOf(run, FOCUS_NODE), []);
  assert.equal(attempts(run), undefined, "a refused fill does not count");
});

// The top page is about:blank, which has no site key, so the step site lets it pass, and the
// read of the handler finds no site.
test("secret_site on a top page with no site key gives secret_site_mismatch", async (t) => {
  const run = await bootSecrets(t);
  const ref = await refOf(run, "Password");
  run.chrome.tabs.state.set(TAB, { ...run.chrome.tabs.state.get(TAB)!, url: "about:blank" });

  assert.deepEqual((await secretSite(run, ref)).error, MISMATCH);
  assert.deepEqual((await typeSecret(run, ref, "Password")).error, MISMATCH);
  assert.equal(typedText(run), "");
});

// --- UC36: the attempt count (D51, A8)

test("UC36 the third password fill of one site gives secret_attempts, also from another client, and a text field, a prompt, a mismatch, and a bad_args do not count", async (t) => {
  const run = await bootSecrets(t);
  await sayHello(run, "codex", OTHER_CLIENT);
  await own(run, OTHER_CLIENT, OTHER_TAB, PAGE_URL);

  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  assert.deepEqual(attempts(run), { [SITE]: 1 });
  assert.equal((await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value: USER })).ok, true);
  assert.deepEqual(attempts(run), { [SITE]: 1 }, "a text field does not count");
  assert.equal((await typeSecret(run, await refOf(run, "Search"), "Password")).error.code, "bad_args");
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password", { site: "example.com", value: VALUE })).error.code, "secret_site_mismatch");
  const passRef = await refOf(run, "Password");
  await run.mods.tabSafety.setMode(TAB, INJECTION);
  promptOf(await typeSecret(run, passRef, "Password"));
  await run.mods.tabSafety.setMode(TAB, null);
  assert.deepEqual(attempts(run), { [SITE]: 1 }, "a bad_args, a mismatch, and a prompt do not count");

  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  assert.deepEqual(attempts(run), { [SITE]: 2 });
  const keys = typedText(run);

  const other = { client: OTHER_CLIENT, tabId: OTHER_TAB };
  const third = await typeSecret(run, await refOf(run, "Password", other), "Password", undefined, other);
  assert.deepEqual(third.error, ATTEMPTS);
  assert.equal(typedText(run), keys, "no key of the third fill");
  assert.deepEqual(attempts(run), { [SITE]: 2 });
  assert.equal((await typeSecret(run, await refOf(run, "User name", other), "Username", { site: SITE, value: USER }, other)).ok, true, "a text field still takes a secret");
});

// --- UC33: the read-back mask (D52, A9, A26, A31, R7 (3), R7 (4))

test("UC33 after a type_secret, read_page and the act items give *** for the field, also after the generation went up and after a detach and a new attach, and an empty field ends the record", async (t) => {
  const run = await bootSecrets(t);
  const typed = await typeSecret(run, await refOf(run, "User name"), "Username");
  assert.equal(typed.ok, true, JSON.stringify(typed.error));
  assert.equal(typed.result.result.page_changed, true);
  assert.equal(valueOf(typed.result.page.items, "User name"), "***");
  assert.deepEqual(maskedOf(run), [{ node: 30, field: "input" }]);
  assert.equal(session(run).tab_safety[TAB].secret_typed, true);
  assert.equal(valueOf(await readItems(run), "User name"), "***");

  const generation = (await call(run, "read_page", {})).result.result.generation;
  run.trees.top = () => topShape(run, [node("button", { name: "New", backend: 80 })]);
  const raised = await call(run, "read_page", { filter: "all" });
  assert.ok(raised.result.result.generation > generation, "the generation went up");
  assert.equal(valueOf(raised.result.page.items, "User name"), "***");

  await run.mods.cdp.detachTab(TAB);
  assert.equal(run.chrome.debugger.attached.has(TAB), false);
  assert.equal(valueOf(await readItems(run), "User name"), "***", "a new attach keeps the record");

  run.fields.set(30, "");
  const items = await readItems(run);
  assert.equal("value" in items.find((item) => item.name === "User name"), false);
  assert.deepEqual(maskedOf(run), [], "the read that found the field empty ended the record");
  run.fields.set(30, USER);
  assert.equal(valueOf(await readItems(run), "User name"), USER, "a value typed after the end shows");
});

test("UC33 A9 while a record holds, find and wait_for text read *** for the typed text, the label still matches, other text still meets, and screenshot gives secret_visible with no Page command", async (t) => {
  const run = await bootSecrets(t);
  const notes = await refOf(run, "Notes");
  assert.equal((await typeSecret(run, notes, "Username")).ok, true);
  assert.equal((await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value: USER })).ok, true);
  assert.deepEqual(maskedOf(run), [{ node: 40, field: "other" }, { node: 30, field: "input" }]);

  const items = await readItems(run);
  const texts = items.filter((item) => item.role === "StaticText").map(({ name }) => name);
  assert.deepEqual(texts, ["***", "LBA-ELSEWHERE"], "the text inside the editor reads ***");
  assert.equal(JSON.stringify(items).includes(VALUE), false);

  for (const query of [VALUE, "SECRET", USER]) {
    const found = await call(run, "find", { query });
    assert.deepEqual(found.result.page.matches, [], query);
  }
  const label = await call(run, "find", { query: "Notes" });
  assert.deepEqual(label.result.page.matches.map(({ role, name }: any) => [role, name]), [["generic", "Notes"]], "the row of the field by its own name");
  assert.deepEqual((await call(run, "find", { query: "User name" })).result.page.matches.map(({ name }: any) => name), ["User name"]);

  for (const value of [VALUE, USER]) {
    const waited = await call(run, "wait_for", { until: "text", value, timeout_ms: 600 });
    assert.equal(waited.ok, true, JSON.stringify(waited.error));
    assert.equal(waited.result.result.met, false, value);
  }
  const elsewhere = await call(run, "wait_for", { until: "text", value: "LBA-ELSEWHERE", timeout_ms: 600 });
  assert.equal(elsewhere.result.result.met, true);

  const before = commandsOf(run).length;
  const shot = await call(run, "screenshot", {});
  assert.deepEqual(shot.error, VISIBLE);
  assert.deepEqual(commandsOf(run).slice(before), [], "no Page command goes out");
});

test("R7 (3) a field that leaves the tree with no navigation ends the record at the next read_page, and the screenshot after it works, and a failed read ends nothing", async (t) => {
  const run = await bootSecrets(t);
  assert.equal((await typeSecret(run, await refOf(run, "User name"), "Username")).ok, true);

  run.chrome.debugger.failMethod(TREE, "Internal error");
  assert.equal((await call(run, "read_page", {})).ok, false);
  assert.deepEqual(maskedOf(run), [{ node: 30, field: "input" }], "a failed read ends nothing");
  run.trees.top = () => root(node("heading", { name: "Signed in", backend: 90 }));
  assert.deepEqual((await call(run, "screenshot", {})).error, VISIBLE, "the mask holds until a read");

  await readItems(run);
  assert.deepEqual(maskedOf(run), [], "the read with no node of the id ended the record");
  const shot = await call(run, "screenshot", {});
  assert.equal(shot.ok, true, JSON.stringify(shot.error));
  assert.ok(commandsOf(run).some(({ method }) => method === "Page.captureScreenshot"));
});

test("#544 AM80 after a type_secret whose masked node a full tree read ended, screenshot works but eval_js gives secret_visible with the fix of a page script and sends no command; after a top-frame commit that is no history move it sends one Runtime.evaluate, and after a history move it gives secret_visible again", async (t) => {
  const run = await bootSecrets(t, { allow: [EVALUATE] });
  run.chrome.debugger.results.set(EVALUATE, { result: { type: "string", value: "LBA-SCRIPT" } });
  await run.chrome.runtime.sendMessage({ type: "page_scripts", on: true });
  await flush();
  const peek = { script: "btoa(document.querySelector('input[type=password]').value)" };
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);

  // The field leaves the tree and its value stays in the page (display: none, or a one-page app).
  run.trees.top = () => root(node("heading", { name: "Signed in", backend: 90 }));
  await readItems(run);
  assert.deepEqual(maskedOf(run), [], "the read with no node of the id ended the record");
  const shot = await call(run, "screenshot", {});
  assert.equal(shot.ok, true, JSON.stringify(shot.error));

  const before = commandsOf(run).length;
  const refused = await call(run, "eval_js", peek);
  assert.deepEqual(refused.error, SCRIPT_VISIBLE);
  assert.deepEqual(commandsOf(run).slice(before), [], "no command goes out");

  run.chrome.fireCommitted(TAB);
  await flush();
  const ran = await call(run, "eval_js", peek);
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.equal(ran.result.page.script, '"LBA-SCRIPT"');
  assert.equal(commandsOf(run, EVALUATE).length, 1);

  run.chrome.fireCommitted(TAB, { qualifiers: ["forward_back"] });
  await flush();
  assert.deepEqual((await call(run, "eval_js", peek)).error, SCRIPT_VISIBLE, "the history move of R7 (4)");
  assert.equal(commandsOf(run, EVALUATE).length, 1, "no second Runtime.evaluate");
});

test("#548 UC13 after a type_secret in TAB, eval_js on SECOND_TAB of the same client and site gives secret_visible with no Runtime.evaluate, also when the type_secret ends while its attach is held, and on about:blank; it runs on a tab of another client on the site, on a tab of another site, and when TAB is gone", async (t) => {
  const run = await bootSecrets(t, { allow: [EVALUATE] });
  run.chrome.debugger.results.set(EVALUATE, { result: { type: "string", value: "LBA-SCRIPT" } });
  await run.chrome.runtime.sendMessage({ type: "page_scripts", on: true });
  await flush();
  await sayHello(run, "codex", OTHER_CLIENT);
  await own(run, OTHER_CLIENT, OTHER_TAB, PAGE_URL);
  // A popup reads the field of its opener, and an opener the field of its popup through the handle.
  const peek = { script: "btoa(opener.document.querySelector('input[type=password]').value)" };
  const second = { tabId: SECOND_TAB };
  const moveSecond = (url: string) => run.chrome.tabs.state.set(SECOND_TAB, { ...run.chrome.tabs.state.get(SECOND_TAB)!, url });
  const passRef = await refOf(run, "Password"); // TAB attaches here, before the gate.

  // The second check: the first one passed, and the type_secret in TAB ends while the attach of
  // SECOND_TAB is held.
  const gate = Promise.withResolvers<void>();
  run.chrome.debugger.attachGate = gate.promise;
  run.port.deliver(request("held", "eval_js", { tab_id: SECOND_TAB, ...peek }, { client: CLIENT }));
  await flush();
  assert.deepEqual(run.chrome.debugger.loggedTabs("attach"), [TAB, SECOND_TAB], "held at the attach");
  assert.equal(answered(run, "held"), false, "no answer yet");
  assert.equal((await typeSecret(run, passRef, "Password")).ok, true);
  assert.equal(session(run).tab_safety[TAB].secret_in_page, true);
  gate.resolve();
  assert.deepEqual((await answerOf(run, "held")).error, SCRIPT_VISIBLE);
  assert.deepEqual(commandsOf(run, EVALUATE), [], "no Runtime.evaluate");

  // The first check: with no link to SECOND_TAB, nothing goes to the debugger, also no attach.
  await run.mods.cdp.detachTab(SECOND_TAB);
  assert.equal(run.chrome.debugger.attached.has(SECOND_TAB), false);
  const before = run.chrome.debugger.log.length;
  assert.deepEqual((await call(run, "eval_js", peek, second)).error, SCRIPT_VISIBLE);
  assert.deepEqual(run.chrome.debugger.log.slice(before), [], "no attach and no command");

  // A called tab with no site key counts as on the site of TAB.
  moveSecond("about:blank");
  assert.deepEqual((await call(run, "eval_js", peek, second)).error, SCRIPT_VISIBLE, "about:blank");

  // A tab of another client on the site runs.
  const other = await call(run, "eval_js", peek, { client: OTHER_CLIENT, tabId: OTHER_TAB });
  assert.equal(other.ok, true, JSON.stringify(other.error));
  assert.equal(other.result.page.script, '"LBA-SCRIPT"');

  // A tab of another site runs (localhost:8765 has a saved answer).
  moveSecond("http://localhost:8765/m22/plain-b.html");
  const elsewhere = await call(run, "eval_js", peek, second);
  assert.equal(elsewhere.ok, true, JSON.stringify(elsewhere.error));

  // TAB is gone before its onRemoved: its entry and its place in the set are still there, and the
  // read of the tab fails.
  moveSecond(PAGE_URL);
  run.chrome.tabs.closed.add(TAB);
  assert.equal(session(run).tab_safety[TAB].secret_in_page, true);
  assert.deepEqual(session(run).tab_sets[CLIENT], [TAB, SECOND_TAB]);
  const gone = await call(run, "eval_js", peek, second);
  assert.equal(gone.ok, true, JSON.stringify(gone.error));
  assert.equal(commandsOf(run, EVALUATE).length, 3);
});

test("R7 (3) a masked field of a frame session ends only at a read that holds that frame: a read that left the frame out ends nothing", async (t) => {
  const run = await bootSecrets(t, { page: framePage(FRAME_URL_SAME) });
  await attachFrame(run, FRAME_URL_SAME);
  const ref = await refOf(run, "Frame password");
  assert.deepEqual((await secretSite(run, ref)).result.result, { top_site: SITE, frame_site: SITE });
  assert.equal((await typeSecret(run, ref, "Password")).ok, true);
  assert.deepEqual(maskedOf(run), [{ frame: "S1", node: 60, password: true, field: "input" }]);
  assert.equal(valueOf(await readItems(run), "Frame password"), "***");

  // The frame now holds another document, and its read fails (a gone session): the read has no
  // unit of the frame.
  const next = rootAt(FRAME_URL_SAME, node("heading", { name: "Welcome", backend: 61 }));
  run.trees.s1 = () => {
    throw chromeFailure(SESSION_GONE_TEXT, "json");
  };
  await readItems(run);
  assert.deepEqual(maskedOf(run), [{ frame: "S1", node: 60, password: true, field: "input" }], "a read with no unit of the frame ends nothing");
  assert.deepEqual((await call(run, "screenshot", {})).error, VISIBLE);

  run.trees.s1 = next;
  await readItems(run);
  assert.deepEqual(maskedOf(run), [], "the read of the frame with no node of the id");
  assert.equal((await call(run, "screenshot", {})).ok, true);
});

// The Page.frameNavigated of the same-process frame SAME, which puts it in the frame map (#164).
function sameNavigated(run: Run, loaderId: string) {
  run.chrome.debugger.emit(TAB, "Page.frameNavigated", { frame: { id: "SAME", parentId: "TOP", loaderId, url: SAME_URL }, type: "Navigation" });
  return flush();
}

test("R7 (3) a masked field of a same-process frame ends when the document of the frame reloads", async (t) => {
  // The tree of SAME by its frameId, in the top session; a test changes the entry.
  const frames: Record<string, SessionTree> = {};
  const run = await bootSecrets(t, {
    page: (run) => {
      run.docs.top.nodes.push(
        { backend: 75, box: [200, 600, 400, 200], content: [210, 610, 380, 180], name: "IFRAME", frameId: "SAME" },
        { backend: 76, box: [250, 650, 100, 30], name: "INPUT", attrs: { type: "password" } },
      );
      frames.SAME = () => rootAt(SAME_URL, field("textbox", "Inner password", 76, bullets(run.fields.get(76))));
      run.trees.top = byFrame(() => topShape(run, [node("Iframe", { backend: 75 })]), frames);
    },
  });
  await run.mods.cdp.attach(CLIENT, TAB);
  await sameNavigated(run, "L2");
  const ref = await refOf(run, "Inner password");
  assert.equal((await typeSecret(run, ref, "Password")).ok, true);
  assert.deepEqual(maskedOf(run), [{ node: 76, password: true, field: "input" }], "a same-process frame is in the top session");
  assert.equal(valueOf(await readItems(run), "Inner password"), "***");

  // Chrome refuses the read of the frame, so the read leaves it out (#164): the top unit of the
  // same session has no node 76, and that ends nothing, because the read is not of each frame.
  frames.SAME = () => {
    throw new Error(NO_FRAME_TEXT);
  };
  await readItems(run);
  assert.deepEqual(maskedOf(run), [{ node: 76, password: true, field: "input" }], "a read that left out the frame ends nothing");

  frames.SAME = rootAt(SAME_URL, node("heading", { name: "Welcome", backend: 77 }));
  await sameNavigated(run, "L3");
  await readItems(run);
  assert.deepEqual(maskedOf(run), []);
  assert.equal((await call(run, "screenshot", {})).ok, true);
});

test("R7 (4) after a type_secret, a history move masks each text field: read_page gives ***, find gives no match, and screenshot gives secret_visible, until a navigation that is no history move, and a tab with no type_secret is not masked", async (t) => {
  const run = await bootSecrets(t);
  assert.equal((await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value: USER })).ok, true);
  assert.equal(session(run).tab_safety[TAB].secret_typed, true);

  run.chrome.fireCommitted(TAB);
  await flush();
  assert.deepEqual(maskedOf(run), [], "the navigation ended the record");
  run.chrome.fireCommitted(TAB, { qualifiers: ["forward_back"] });
  await flush();
  run.fields.set(32, "LBA-QUERY"); // Chrome put the text back, and the search box holds text too.
  run.fields.set(40, "LBA-NOTE");

  const items = await readItems(run);
  assert.equal(valueOf(items, "User name"), "***");
  assert.equal(valueOf(items, "Search"), "***", "each text field");
  assert.equal(JSON.stringify(items).includes("LBA-NOTE"), false, "the text of the editor reads ***");
  for (const query of [USER, "LBA-NOTE"]) assert.deepEqual((await call(run, "find", { query })).result.page.matches, [], query);
  assert.equal((await call(run, "wait_for", { until: "text", value: USER, timeout_ms: 300 })).result.result.met, false);
  assert.deepEqual((await call(run, "screenshot", {})).error, VISIBLE);

  run.chrome.fireCommitted(TAB, { qualifiers: ["client_redirect"] });
  await flush();
  const after = await readItems(run);
  assert.equal(valueOf(after, "User name"), USER, "the values read as they are");
  assert.equal(valueOf(after, "Search"), "LBA-QUERY");
  assert.equal((await call(run, "screenshot", {})).ok, true);

  run.chrome.fireCommitted(SECOND_TAB, { qualifiers: ["forward_back"] });
  await flush();
  const second = { tabId: SECOND_TAB };
  assert.equal(valueOf(await readItems(run, second), "User name"), USER, "a tab with no type_secret");
  assert.equal((await call(run, "screenshot", {}, second)).ok, true);
});

const TEARDOWNS: [string, (run: Run) => Promise<void>][] = [
  ["a worker start", (run) => restart(run)],
  [
    "a port loss",
    async (run) => {
      run.port.close("Native host has exited.");
      await flush();
      await tick(run, 1_000); // The first retry of the link.
    },
  ],
];

for (const [name, teardown] of TEARDOWNS) {
  test(`A26 A31 after ${name}, the masked node stays in tab_safety, and after the tab joins again read_page gives *** and screenshot gives secret_visible`, async (t) => {
    const run = await bootSecrets(t);
    assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);

    await teardown(run);
    assert.deepEqual(session(run).tab_sets ?? {}, {}, "the teardown emptied the sets");
    assert.deepEqual(maskedOf(run), [{ node: 31, password: true, field: "input" }], "the mark of a password field stays too");
    await sayHello(run, "hermes");
    await run.mods.store.addTab(CLIENT, TAB); // As tab_add does.

    assert.equal(valueOf(await readItems(run), "Password"), "***");
    assert.deepEqual((await call(run, "screenshot", {})).error, VISIBLE);
  });
}

// --- T7: the value is in no output of the extension

test("type_secret takes secret out of the args before its other steps, so the end of each call holds none, and a secret with no site or no value is none", async (t) => {
  const run = await bootSecrets(t);
  const ended: object[] = [];
  run.mods.dispatch.onCall((event: any) => {
    if (event.phase === "end" && event.call.tool === "act") ended.push(structuredClone(event.call.args));
  });
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  assert.equal((await typeSecret(run, await refOf(run, "Search"), "Password")).error.code, "bad_args");
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password", { site: "example.com", value: VALUE })).error.code, "secret_site_mismatch");
  assert.deepEqual(ended.map((args) => "secret" in args), [false, false, false]);

  const { takeSecret } = run.mods.secrets;
  for (const secret of [undefined, null, "x", { site: SITE }, { value: VALUE }, { site: SITE, value: "" }, { site: 1, value: VALUE }]) {
    const args: Record<string, unknown> = { secret };
    assert.equal(takeSecret({ args }), null, JSON.stringify(secret));
    assert.equal("secret" in args, false);
  }
  assert.deepEqual(takeSecret({ args: { secret: { site: SITE, value: VALUE } } }), { site: SITE, value: VALUE });
});

// form_fill (#403; spec 17.5, form_fill, item 7; AM50): the secret of each field leaves the args
// at the start of the handler, by index.
test("takeFieldSecrets takes the secret of each field by index and leaves no field with secret; a field with no site or an empty value has no entry", async (t) => {
  const run = await bootWorker(t);
  const { takeFieldSecrets } = run.mods.secrets;
  const fields: Record<string, unknown>[] = [
    { index: 0, ref: "e2", value: "Ada" },
    { index: 1, ref: "e3", option: "Blue" },
    { index: 2, ref: "e5", field: "Password", secret: { site: SITE, value: VALUE } },
    { index: 4, ref: "e6", field: "Username", secret: { site: SITE, value: USER } },
    { index: 5, ref: "e7", field: "PIN", secret: { site: SITE, value: "" } },
    { index: 6, ref: "e8", field: "PIN", secret: { value: VALUE } },
    { index: 7, ref: "e9", field: "PIN", secret: { site: 1, value: VALUE } },
    { index: 8, ref: "e10", field: "PIN", secret: "x" },
    { ref: "e11", field: "PIN", secret: { site: SITE, value: VALUE } },
  ];
  const args = { tab_id: TAB, fields, form_fill: [{ ref: "e2", value: "Ada" }] };

  const taken = takeFieldSecrets({ args });

  assert.deepEqual(taken, new Map([[2, { site: SITE, value: VALUE }], [4, { site: SITE, value: USER }]]));
  assert.deepEqual(fields.filter((field) => "secret" in field), [], "no field keeps secret");
  assert.deepEqual(fields[2], { index: 2, ref: "e5", field: "Password" }, "the key name and the ref stay");
  assert.deepEqual(fields[0], { index: 0, ref: "e2", value: "Ada" });
  for (const secret of [VALUE, USER]) assert.equal(JSON.stringify(args).includes(secret), false, secret);
  for (const other of [{}, { fields: "x" }, { fields: null }, { fields: [null, 1, "a", []] }]) {
    assert.deepEqual(takeFieldSecrets({ args: other }), new Map(), JSON.stringify(other));
  }
});

test("T7 the value of a type_secret, also of one that ended with a protected prompt, is in no stored value, no frame on the native port, and no console line", async (t) => {
  const run = await bootSecrets(t);
  const logged: unknown[] = [];
  for (const method of ["log", "warn", "info", "debug"] as const) t.mock.method(console, method, (...args: unknown[]) => void logged.push(args));
  const ref = await refOf(run, "Password");

  await run.mods.tabSafety.setMode(TAB, INJECTION);
  const asked = promptOf(await typeSecret(run, ref, "Password"));
  assert.equal(asked.kind, "protected");
  await run.mods.tabSafety.setMode(TAB, null);
  await secretSite(run, await refOf(run, "Password"));
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  assert.equal((await typeSecret(run, await refOf(run, "Notes"), "Username")).ok, true);
  assert.equal((await typeSecret(run, await refOf(run, "User name"), "Username")).ok, true);
  await readItems(run);
  await call(run, "find", { query: VALUE });
  await call(run, "wait_for", { until: "text", value: "LBA-ELSEWHERE", timeout_ms: 300 });
  await call(run, "screenshot", {});
  assert.equal(typedText(run), VALUE.repeat(3), "the value went out only in the insertText commands");
  assert.deepEqual(commandsOf(run, KEY), [], "no key event carried a part of it (#546)");

  const holds = (value: unknown) => JSON.stringify(value).includes(VALUE);
  assert.equal(holds(run.chrome.storage.session.data), false, "chrome.storage.session");
  assert.equal(holds(run.chrome.storage.local.data), false, "chrome.storage.local");
  assert.equal(holds(run.chrome.ports.map((port) => port.posted)), false, "the frames on the native port");
  const errors = errorsLogged().map((entry: unknown) => (entry instanceof Error ? `${entry.message} ${entry.stack}` : entry));
  assert.equal(holds(errors), false, "console.error");
  assert.equal(holds(logged), false, "the other console lines");
});

// --- #305: the count after a type change of the field (item 19 (1))

const docNode = (run: Run, backend: number) => run.docs.top.nodes.find((entry) => entry.backend === backend)!;

// The script of a show-password toggle: the password field (31) is a text field now.
const toText = (run: Run) => void (docNode(run, 31).attrs = { type: "text" });

test("#305 UC36 after two password fills, a page script turns the field into type=text and empties it, and a third fill into the same field gives secret_attempts for any key, with no key event, and the field stays empty", async (t) => {
  const run = await bootSecrets(t);
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  const second = await typeSecret(run, await refOf(run, "Password"), "Password");
  assert.equal(second.ok, true, JSON.stringify(second.error));
  assert.deepEqual(attempts(run), { [SITE]: 2 });
  // The ref from a read before the script, so no read sees the field after it: a read of the empty
  // field would end its mask (item 11).
  const ref = await refOf(run, "Password");

  // The toggle, after a sign-in that failed and emptied the field.
  toText(run);
  run.fields.set(31, "");
  const keys = typedText(run);

  for (const field of ["Password", "PIN"]) {
    const third = await typeSecret(run, ref, field);
    assert.deepEqual(third.error, ATTEMPTS, field);
  }
  assert.equal(typedText(run), keys, "no key of the third fill");
  assert.equal(run.fields.get(31), "", "the field stays empty");
  assert.deepEqual(attempts(run), { [SITE]: 2 });
  assert.deepEqual(maskedOf(run), [{ node: 31, password: true, field: "input" }], "the record keeps the mark of a password field (#309)");
});

// --- #309: a masked node counts only when it was a password field (item 20)

// A one-page app that keeps the user name after a sign-in that failed and empties the password
// field: the retry fills both fields again in the same document, so the user name field is still
// masked at its second fill.
test("#309 UC36 a username fill, a password fill, then a username fill and a password fill again in one document: the second password fill types and the count is 2, and a third password fill gives secret_attempts", async (t) => {
  const run = await bootSecrets(t);
  for (let round = 1; round <= 2; round++) {
    const user = await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value: USER });
    assert.equal(user.ok, true, JSON.stringify(user.error));
    if (round === 2) assert.deepEqual(maskedOf(run)[0], { node: 30, field: "input" }, "the second user name fill went into a masked node");
    const pass = await typeSecret(run, await refOf(run, "Password"), "Password");
    assert.equal(pass.ok, true, `password fill ${round}: ${JSON.stringify(pass.error)}`);
    assert.deepEqual(attempts(run), { [SITE]: round }, `only the password fills count, round ${round}`);
    if (round === 1) run.fields.set(31, ""); // The sign-in failed, and the page emptied the password field.
  }
  assert.equal(typedText(run), USER + VALUE + USER + VALUE, "each fill typed");
  assert.deepEqual(maskedOf(run), [{ node: 30, field: "input" }, { node: 31, password: true, field: "input" }], "the user name field has no mark");

  const keys = typedText(run);
  assert.deepEqual((await typeSecret(run, await refOf(run, "Password"), "Password")).error, ATTEMPTS, "the limit of D51 still holds");
  assert.equal(typedText(run), keys, "no key of the refused fill");
  assert.equal((await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value: USER })).ok, true, "a text field still takes a secret");
  assert.deepEqual(attempts(run), { [SITE]: 2 });
});

// A record of a worker from before #309 has no mark. It reads as a node that was no password
// field, and only a password field now counts and gets the mark.
test("#309 a masked record with no password mark is no password field: a fill of the node as a text field with a key of another name does not count, a fill of it as a password field counts and marks the record, and then a fill after a toggle counts", async (t) => {
  const run = await bootSecrets(t);
  // The ref from a read before the record, because a read of the empty field would end it (item 11).
  const ref = await refOf(run, "Password");
  await run.mods.store.changeSession("tab_safety", () => ({ [TAB]: { state: "agent", mode: null, sticky: [], masked: [{ node: 31 }] } }));
  toText(run);

  // PIN has no "password", so only the record can count it (a password key counts, #312).
  const asText = await typeSecret(run, ref, "PIN");
  assert.equal(asText.ok, true, JSON.stringify(asText.error));
  assert.equal(run.fields.get(31), VALUE, "the masked node takes the fill");
  assert.equal(attempts(run), undefined, "the old record is of no password field");
  assert.deepEqual(maskedOf(run), [{ node: 31, field: "input" }], "a fill of a text field adds no mark");

  // The field holds text now, so a read keeps its record.
  docNode(run, 31).attrs = { type: "password" };
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  assert.deepEqual(attempts(run), { [SITE]: 1 }, "a password field now counts");
  assert.deepEqual(maskedOf(run), [{ node: 31, password: true, field: "input" }], "and its record gets the mark");

  toText(run);
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "PIN")).ok, true);
  assert.deepEqual(attempts(run), { [SITE]: 2 }, "the mark counts a fill after the toggle, for any key");
  assert.deepEqual((await typeSecret(run, await refOf(run, "Password"), "Password")).error, ATTEMPTS);
});

// A read during the aim can end the marked record (an empty field). The record that the fill writes
// in its place keeps the mark, so a later fill after the toggle still counts.
test("#309 a marked record that ends during the aim of a fill comes back with the mark", async (t) => {
  const run = await bootSecrets(t);
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  const ref = await refOf(run, "Password");
  toText(run);

  const { results } = run.chrome.debugger;
  const box = results.get("DOM.getBoxModel") as (target: unknown, params: unknown) => unknown;
  let ended = false;
  results.set("DOM.getBoxModel", (target: unknown, params: unknown) => {
    if (!ended) {
      ended = true;
      void run.mods.tabSafety.unmaskWhere(TAB, () => true); // As endMasks does for an empty field.
    }
    return box(target, params);
  });
  assert.equal((await typeSecret(run, ref, "PIN")).ok, true);
  assert.equal(ended, true, "the aim ran");
  assert.deepEqual(attempts(run), { [SITE]: 2 });
  assert.deepEqual(maskedOf(run), [{ node: 31, password: true, field: "input" }], "the new record has the mark");
  assert.deepEqual((await typeSecret(run, ref, "PIN")).error, ATTEMPTS, "the next fill after the toggle counts");
});

// --- #312: a key with "password" counts on any masked node (item 20 (2))

// The show-password toggle was pressed before the first fill, so the password field is a text field
// at each fill: a Username fill masks it with no mark, and each Password fill after it counts by its key.
test("#312 UC36 a field toggled to type=text before any fill: a Username fill, then two Password fills count, and a third Password fill gives secret_attempts with no key event, and the field stays empty", async (t) => {
  const run = await bootSecrets(t);
  toText(run);
  const user = await typeSecret(run, await refOf(run, "Password"), "Username", { site: SITE, value: USER });
  assert.equal(user.ok, true, JSON.stringify(user.error));
  assert.equal(attempts(run), undefined, "the Username fill of a text field does not count");
  for (let fill = 1; fill <= 2; fill++) {
    const pass = await typeSecret(run, await refOf(run, "Password"), "Password");
    assert.equal(pass.ok, true, `password fill ${fill}: ${JSON.stringify(pass.error)}`);
    assert.deepEqual(attempts(run), { [SITE]: fill }, `password fill ${fill} counts`);
  }
  assert.equal(run.fields.get(31), USER + VALUE + VALUE, "each fill typed");
  // The ref from a read before the page empties the field: a read of the empty field would end its mask (item 11).
  const ref = await refOf(run, "Password");
  run.fields.set(31, "");
  const keys = typedText(run);

  assert.deepEqual((await typeSecret(run, ref, "Password")).error, ATTEMPTS);
  assert.equal(typedText(run), keys, "no key of the third fill");
  assert.equal(run.fields.get(31), "", "the field stays empty");
  assert.deepEqual(attempts(run), { [SITE]: 2 });
  assert.deepEqual(maskedOf(run), [{ node: 31, field: "input" }], "the record has no mark, so the key counted");
});

// A read ends the marked record of a toggled field that the page emptied (item 11). A Password fill
// there gives the bad_args of item 7; a Username fill masks the field again with no mark and no
// count, and each Password fill after it counts by its key.
test("#312 UC36 after a read ends the marked record of a toggled field that the page emptied, a Username fill masks it with no count, and the Password fills after it still count up to secret_attempts", async (t) => {
  const run = await bootSecrets(t);
  assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  assert.deepEqual(attempts(run), { [SITE]: 1 });
  assert.deepEqual(maskedOf(run), [{ node: 31, password: true, field: "input" }]);

  // The toggle, after a sign-in that failed and emptied the field, and then a read.
  toText(run);
  run.fields.set(31, "");
  const ref = await refOf(run, "Password");
  assert.deepEqual(maskedOf(run), [], "the read of the empty field ended the marked record");
  assert.deepEqual((await typeSecret(run, ref, "Password")).error, PASSWORD_KEY, "a password key goes into no text field that is not masked (item 7)");

  const user = await typeSecret(run, ref, "Username", { site: SITE, value: USER });
  assert.equal(user.ok, true, JSON.stringify(user.error));
  assert.deepEqual(attempts(run), { [SITE]: 1 }, "the Username fill does not count");
  assert.deepEqual(maskedOf(run), [{ node: 31, field: "input" }], "the new record has no mark");
  const pass = await typeSecret(run, await refOf(run, "Password"), "Password");
  assert.equal(pass.ok, true, JSON.stringify(pass.error));
  assert.deepEqual(attempts(run), { [SITE]: 2 }, "the Password fill counts by its key");
  const keys = typedText(run);

  assert.deepEqual((await typeSecret(run, await refOf(run, "Password"), "Password")).error, ATTEMPTS, "the limit of D51 holds");
  assert.equal(typedText(run), keys, "no key of the refused fill");
  const again = await typeSecret(run, await refOf(run, "Password"), "Username", { site: SITE, value: USER });
  assert.equal(again.ok, true, "a Username refill still types, with no count");
  assert.deepEqual(attempts(run), { [SITE]: 2 });
  assert.deepEqual(maskedOf(run), [{ node: 31, field: "input" }]);
});

// --- #305: the cover of covered and the name of a prompt pass through the mask (item 19 (2))

// The editor "Notes" (40) holds its text in a heading (42), whose name is that text, as Chrome
// names a heading by its content, and the box of the heading covers the button "Go" (70). The
// heading is a child of the editor in the DOM too.
function coverPage(run: Run) {
  docNode(run, 40).kids = [42];
  run.docs.top.nodes.push({ backend: 70, box: [600, 300, 80, 30], name: "BUTTON" }, { backend: 42, box: [550, 280, 300, 80], name: "H1" });
  run.trees.top = () => {
    const notes = run.fields.get(40) ?? "";
    const text = node("StaticText", { name: notes, backend: 41, props: [editable("richtext")] });
    const heading = notes === "" ? [] : [node("heading", { name: notes, backend: 42, props: [editable("richtext")], kids: [text] })];
    return root(
      field("textbox", "User name", 30, run.fields.get(30)),
      field("textbox", "Password", 31, bullets(run.fields.get(31))),
      node("generic", { name: "Notes", backend: 40, props: [editable("richtext")], kids: heading }),
      node("button", { name: "Go", backend: 70 }),
    );
  };
}

const click = (run: Run, ref: string) => call(run, "act", { action: "click", ref, quiet_ms: 0 });

// A type_secret of VALUE into the editor, then a read: the item of the heading that holds it.
async function fillNotes(run: Run) {
  assert.equal((await typeSecret(run, await refOf(run, "Notes"), "Username")).ok, true);
  const heading = (await readItems(run)).find((item) => item.role === "heading");
  assert.ok(heading, "the heading of the editor");
  return heading;
}

test("#305 a click whose target is covered by a node in a masked field gives covered with the cover name ***, and the same cover in no masked field keeps its name", async (t) => {
  const run = await bootSecrets(t, { page: coverPage });
  run.fields.set(40, "LBA-NOTE");
  const plain = await click(run, await refOf(run, "Go"));
  assert.equal(plain.error.code, "covered");
  assert.deepEqual(plain.page, { untrusted: true, cover: { role: "heading", name: "LBA-NOTE" } }, "no mask holds");

  run.fields.set(40, "");
  assert.equal((await typeSecret(run, await refOf(run, "Notes"), "Username")).ok, true);
  assert.equal(run.fields.get(40), VALUE);
  assert.deepEqual(maskedOf(run), [{ node: 40, field: "other" }]);

  const covered = await click(run, await refOf(run, "Go"));
  assert.equal(covered.error.code, "covered");
  assert.deepEqual(covered.page, { untrusted: true, cover: { role: "heading", name: "***" } });
  assert.equal(JSON.stringify(covered).includes(VALUE), false);
  assert.deepEqual(commandsOf(run, "Input.dispatchMouseEvent"), [], "no mouse event");
});

// The hover asks in the pipeline with no panel open, so its prompt shows in the window. The click
// asks in its protected step after the aim and the snapshot, with the panel open, so its prompt
// shows in the panel. Both decline, so no input goes out.
async function askOnHeading(run: Run, heading: string) {
  await run.mods.tabSafety.setMode(TAB, INJECTION);
  const hover = promptOf(await call(run, "act", { action: "hover", ref: heading, quiet_ms: 0 }));
  const hoverShow = records(run)[0].show;
  const window = await openPromptPage(run);
  const windowTexts = textsOf(window.doc.body);
  await answer(run, hover.id, "decline");

  const panel = await openPanel(run);
  const clicked = promptOf(await click(run, heading));
  const clickShow = records(run)[0].show;
  await flush();
  const panelTexts = textsOf(panel.body);
  await answer(run, clicked.id, "decline");
  return { hoverShow, clickShow, windowTexts, panelTexts };
}

test("#305 an ask_each prompt on a node in a masked field shows *** as its name in the record, the window, and the panel, for the pipeline ask of a hover and the step ask of a click, and a node in no masked field keeps its name", async (t) => {
  const run = await bootSecrets(t, { page: coverPage });
  const heading = await fillNotes(run);
  assert.equal(heading.name, "***", "read_page shows the heading in the field as ***");

  const { hoverShow, clickShow, windowTexts, panelTexts } = await askOnHeading(run, heading.ref);

  assert.deepEqual(hoverShow, { action: "hover", name: "***", ask_each_reason: "injection" });
  assert.deepEqual(clickShow, { action: "click", name: "***", ask_each_reason: "injection" });
  assert.ok(windowTexts.some((line) => line.includes('"***"')), windowTexts.join("\n"));
  assert.ok(panelTexts.some((line) => line.includes('"***"')), panelTexts.join("\n"));
  for (const texts of [windowTexts, panelTexts]) assert.equal(texts.join("\n").includes(VALUE), false);
  assert.deepEqual(commandsOf(run, "Input.dispatchMouseEvent"), [], "no mouse event before an allow");

  promptOf(await call(run, "act", { action: "hover", ref: await refOf(run, "Go"), quiet_ms: 0 }));
  assert.deepEqual(records(run)[0].show, { action: "hover", name: "Go", ask_each_reason: "injection" }, "the name of a node in no field");
});

test("#305 a pattern that matches the name of a node in a masked field asks with the rule pattern, and the prompt shows *** as the name that matched", async (t) => {
  const run = await bootSecrets(t, { page: coverPage });
  const heading = await fillNotes(run);
  await sayLists(run, { names: [{ text: VALUE.toLowerCase(), source: "organization" }] });

  const clicked = promptOf(await click(run, heading.ref));
  assert.deepEqual(clicked.rules, ["pattern"], "the rule matches the name as the page gives it");
  assert.deepEqual(records(run)[0].show, { action: "click", name: "***" });
  assert.equal(JSON.stringify(records(run)).includes(VALUE), false);
  assert.deepEqual(commandsOf(run, "Input.dispatchMouseEvent"), [], "no mouse event before an allow");
});

test("#305 the names of a read of the page now carry the text fields above each node by its parent ids, nearest last, with no field for the root, and a parent loop ends", async (t) => {
  const run = await bootSecrets(t);
  const { fieldsOf, namesIn } = run.mods.tree;
  const props = [editable("richtext")];
  const nodes = [
    { nodeId: "1", role: { value: "RootWebArea" }, properties: props, childIds: ["2"], backendDOMNodeId: 1 },
    { nodeId: "2", parentId: "1", role: { value: "textbox" }, name: { value: "Field" }, childIds: ["3"], backendDOMNodeId: 2 },
    { nodeId: "3", parentId: "2", role: { value: "generic" }, properties: props, childIds: ["4"], backendDOMNodeId: 3 },
    { nodeId: "4", parentId: "3", role: { value: "StaticText" }, name: { value: "typed" }, backendDOMNodeId: 4 },
    { nodeId: "5", parentId: "6", role: { value: "textbox" }, backendDOMNodeId: 5 },
    { nodeId: "6", parentId: "5", role: { value: "textbox" }, backendDOMNodeId: 6 },
  ];
  const above = fieldsOf(nodes);
  assert.deepEqual(above(nodes[3]), [2, 3]);
  assert.deepEqual(above(nodes[2]), [2]);
  assert.deepEqual(above(nodes[1]), [], "the root is no field, also a root in design mode");
  assert.deepEqual(above(nodes[0]), []);
  assert.ok(Array.isArray(above(nodes[4])), "a parent loop ends");
  const names = namesIn([{ nodes }]);
  assert.deepEqual(names(undefined, 4), { role: "StaticText", name: "typed", fields: [2, 3] });
  assert.deepEqual(names(undefined, 2), { role: "textbox", name: "Field" }, "a node with no field above has no fields");
  assert.equal(names("other", 4), undefined);
});

test("#305 CC5 after a fill of a toggled field, a cover in a masked field, and the ask_each prompts, no test value is in a frame on the native port, the window, the panel, a stored value, or a console line", async (t) => {
  const run = await bootSecrets(t, { page: coverPage });
  for (let fill = 0; fill < 2; fill++) assert.equal((await typeSecret(run, await refOf(run, "Password"), "Password")).ok, true);
  const ref = await refOf(run, "Password");
  toText(run);
  assert.deepEqual((await typeSecret(run, ref, "Password")).error, ATTEMPTS);
  assert.equal((await typeSecret(run, await refOf(run, "User name"), "Username", { site: SITE, value: USER })).ok, true);
  const heading = await fillNotes(run);
  assert.equal((await click(run, await refOf(run, "Go"))).error.code, "covered");
  const { windowTexts, panelTexts } = await askOnHeading(run, heading.ref);

  const holds = (value: unknown) => [VALUE, USER].some((secret) => JSON.stringify(value).includes(secret));
  // Each response goes out on the native port, and the daemon writes its audit line from it.
  assert.equal(holds(run.chrome.ports.map((port) => port.posted)), false, "the frames on the native port");
  assert.equal(holds(windowTexts), false, "the window");
  assert.equal(holds(panelTexts), false, "the panel");
  assert.equal(holds(run.chrome.storage.session.data), false, "chrome.storage.session");
  assert.equal(holds(run.chrome.storage.local.data), false, "chrome.storage.local");
  assert.equal(holds(errorsLogged()), false, "console.error");
});
