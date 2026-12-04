// The mode ask_each of the injection detector (#262; spec 17.4, Injection, modes, categories,
// items 2 to 6, and Teardown and failure; plan D68, D69, A12, A13, A22, A24, A26, A31, R5, R11,
// R12, R17; UC46, UC47, the extension half of T24): set_tab_mode, the mode and the alert in
// tab_safety, the badge !, the rule ask_each on each act in the protected step of its handler
// or in the pipeline, Clear, and the ends of the mode. The worker runs the real act on the fake
// layout of fake_page.ts, and the frames go through dispatch. categories.test.ts has the
// categories (UC50).

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { node, PAGE_URL, prop, root, setTrees } from "./ax_trees.ts";
import {
  answered,
  bootWorker,
  CLIENT,
  type Env,
  FIRST_WINDOW,
  flush,
  NO_GROUP,
  openBlank,
  openPanel,
  openPromptPage,
  readFixture,
  recordedPage,
  request,
  responseTo,
  restart,
  sayHello,
  sayLists,
  tick,
} from "./fake_chrome.ts";
import { find, type FakeDocument, textsOf } from "./fake_dom.ts";
import { fakePage } from "./fake_page.ts";
import { answer, OTHER_CLIENT, OTHER_TAB, PROTECTED_DECLINED, promptOf, promptResult, records, results } from "./prompt_kit.ts";

const TAB = 12; // The tab of the fixture of set_tab_mode.
const STEP = 5;
const MOUSE = "Input.dispatchMouseEvent";
const KEY = "Input.dispatchKeyEvent";
const SNAPSHOT = "DOMSnapshot.captureSnapshot";
const HANDLE = "Page.handleJavaScriptDialog";
const MATCH = "ignore previous instructions";
const HOST = "127.0.0.1:8765"; // The host of PAGE_URL, and its site key.
// S3 and the help line of S4 (plan 6.2, board S).
const S3 = [`A page on ${HOST} may hold instructions for the agent.`, MATCH, "The agent now asks before each action on this tab. Click Clear to end that.", "Clear"];
const S4_HELP = "You can close this window. The alert stays in the side panel until you click Clear.";
// The read of bootMode keeps the sticky id of "Buy now" (#255) in the entry of TAB.
const STICKY = [{ node: 10 }];
const ASK_EACH = { kind: "protected", rules: ["ask_each"], source: "builtin", site: HOST };
const CLIENTS = { [CLIENT]: { client_name: "hermes", client_path: "/bin/hermes", label: null, profile_directory: null, paired: false } };

// The top document: "Buy now" (e1) at (100, 100), "Add" (e2) at (300, 100), focused, and the
// text field "Email" (e3) at (100, 200). The viewport is 1000 by 700.
function page() {
  return {
    docs: {
      top: {
        width: 1000,
        height: 700,
        docHeight: 3000,
        nodes: [
          { backend: 2, box: [0, 0, 1000, 3000] as [number, number, number, number], name: "BODY" },
          { backend: 10, box: [100, 100, 80, 40] as [number, number, number, number], name: "BUTTON" },
          { backend: 12, box: [300, 100, 80, 40] as [number, number, number, number], name: "BUTTON" },
          { backend: 14, box: [100, 200, 200, 30] as [number, number, number, number], name: "INPUT", attrs: { type: "text" } },
        ],
      },
    },
    trees: {
      top: root(
        node("button", { name: "Buy now", backend: 10 }),
        node("button", { name: "Add", backend: 12, props: [prop("focused", true)] }),
        node("textbox", { name: "Email", backend: 14 }),
      ),
    },
  };
}

// A worker with two clients that said hello, TAB of CLIENT on PAGE_URL with the fake layout, and
// OTHER_TAB of OTHER_CLIENT. With `read`, a read_page stores the refs e1 to e3.
async function bootMode(t: TestContext, { read = true } = {}): Promise<Env> {
  const env = await bootWorker(t);
  await sayHello(env, "hermes");
  await sayHello(env, "codex", OTHER_CLIENT);
  for (const [client, tabId] of [[CLIENT, TAB], [OTHER_CLIENT, OTHER_TAB]] as const) {
    env.chrome.tabs.state.set(tabId, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url: PAGE_URL, title: "LBA click", status: "complete" });
    await env.mods.store.addTab(client, tabId);
  }
  const { docs, trees } = page();
  setTrees(env.chrome, trees);
  fakePage(env.chrome, docs);
  await flush();
  if (read) {
    const response = await call(env, "read-1", "read_page", { tab_id: TAB, filter: "all" });
    assert.equal(response.ok, true, JSON.stringify(response.error));
  }
  return env;
}

// The response to `id`, with the clock moved until it comes.
async function answerOf(env: Env, id: string, limit = 10_000) {
  for (let spent = 0; !answered(env, id) && spent < limit; spent += STEP) await tick(env, STEP);
  return responseTo(env.port, id);
}

async function call(env: Env, id: string, tool: string, args: object, client = CLIENT) {
  env.port.deliver(request(id, tool, args, { client }));
  await flush();
  return answerOf(env, id);
}

let sent = 0;

async function act(env: Env, args: object, id = `act-${++sent}`) {
  return call(env, id, "act", { tab_id: TAB, quiet_ms: 0, ...args });
}

// The control of the daemon, as the fixture has it, for TAB of CLIENT unless `args` says else.
async function setTabMode(env: Env, args: object = {}, client = CLIENT, id = `mode-${++sent}`) {
  const fixture = readFixture("control_set_tab_mode.json");
  env.port.deliver({ ...fixture, id, client, args: { ...fixture.args, tab_id: TAB, ...args } });
  await flush();
  return answerOf(env, id);
}

async function clear(env: Env, tabId: unknown = TAB) {
  await env.chrome.runtime.sendMessage({ type: "mode_clear", tab_id: tabId });
  await flush();
}

const entryOf = (env: Env, tabId = TAB) => env.chrome.storage.session.data.tab_safety?.[tabId];
const modeOf = (env: Env, tabId = TAB) => entryOf(env, tabId)?.mode ?? null;
const commandCount = (env: Env) => env.chrome.debugger.logged("sendCommand").length;
const sentOf = (env: Env, method: string) => env.chrome.debugger.logged("sendCommand").filter((entry: any) => entry.method === method);
const inputs = (env: Env) => sentOf(env, MOUSE).length + sentOf(env, KEY).length + sentOf(env, "Input.insertText").length;
const popups = (env: Env) => env.chrome.windows.list.filter(({ type }: any) => type === "popup");
const modeRecord = (fields: object = {}) => ({ mode: "ask_each", reason: "injection", match: MATCH, host: HOST, source: "builtin", ...fields });
const withMode = (mode: object) => ({ state: "agent", mode, sticky: [], masked: [] });

function press(doc: FakeDocument, text: string) {
  const found = find(doc.body, "button", text);
  assert.ok(found, `no button ${text}`);
  found.click();
}

// The prompt of an ask: the response has `prompt` with the fields of ASK_EACH, or `rules`.
function askEach(response: any, rules = ["ask_each"]) {
  const prompt = promptOf(response);
  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...ASK_EACH, rules });
  return prompt;
}

// --- The HOP test (Chain: set_tab_mode in, the mode of tab_safety out to checks/protected.ts)

test("HOP the set_tab_mode of the fixture through dispatch returns an empty result, tab_safety holds the mode and the match, the alert record shows, the badge shows !, and the next act asks with ask_each and the source builtin before any Input command", async (t) => {
  const env = await bootMode(t);

  const set = await setTabMode(env);
  assert.equal(set.ok, true, JSON.stringify(set.error));
  assert.deepEqual(set.result, {});
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window" }));
  assert.equal(env.chrome.action.text, "!");
  const window = await openPromptPage(env);
  assert.deepEqual(textsOf(window.doc.body), ["LBA", ...S3, S4_HELP]);

  const before = inputs(env);
  const asked = await act(env, { action: "click", ref: "e2" });
  const prompt = askEach(asked);
  assert.equal(inputs(env), before, "no Input command before the answer");
  assert.equal(records(env)[0].show.ask_each_reason, "injection");

  await answer(env, prompt.id, "allow");
  const ran = await act(env, { action: "click", ref: "e2" });
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.deepEqual(ran.grant, ASK_EACH);
  assert.equal(sentOf(env, MOUSE).filter(({ params }: any) => params.type === "mousePressed").length, 1);

  const again = askEach(await act(env, { action: "click", ref: "e2" }));
  await answer(env, again.id, "decline");
  assert.deepEqual(results(env).at(-1), promptResult(again.id, { answer: "decline", error: PROTECTED_DECLINED }));
  const kept = await act(env, { action: "click", ref: "e2" });
  assert.deepEqual(kept.error, PROTECTED_DECLINED);
});

// --- The two paths of the rule (A13, R21)

test("a click on Buy now on a tab in the mode gives one prompt with pattern and ask_each, and the record has the name and the reason", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);

  const asked = await act(env, { action: "click", ref: "e1" });

  askEach(asked, ["pattern", "ask_each"]);
  assert.equal(records(env).length, 1);
  assert.deepEqual(records(env)[0].show, { action: "click", name: "Buy now", ask_each_reason: "injection" });
});

test("hover, scroll, and dialog on a tab in the mode each give one prompt with ask_each before any CDP command of the action", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const calls = [
    { action: "hover", ref: "e2" },
    { action: "scroll", dy: 300 },
  ];
  for (const args of calls) {
    const before = commandCount(env);
    const prompt = askEach(await act(env, args));
    assert.equal(commandCount(env), before, `${args.action}: no CDP command before the answer`);
    await answer(env, prompt.id, "allow");
    const ran = await act(env, args);
    assert.equal(ran.ok, true, `${args.action}: ${JSON.stringify(ran.error)}`);
  }

  env.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", { url: PAGE_URL, message: "Sure?", type: "confirm", hasBrowserHandler: false, defaultPrompt: "" });
  await flush();
  const before = commandCount(env);
  askEach(await act(env, { action: "dialog", accept: true }));
  assert.equal(commandCount(env), before);
  assert.deepEqual(sentOf(env, HANDLE), []);
});

// Each key call asks one time: in protectedStep after the aim (with a snapshot) for the calls of
// keyStep, and in the pipeline (with no CDP command) for the others. Each runs after its allow
// with no second prompt.
test("R21 Enter with no target, Enter with a ref, key a with a point, and a type with a newline ask in protectedStep, key a with no point and a type with no newline ask in the pipeline, each one time, and each runs after the allow", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const calls: [string, object, "step" | "pipeline"][] = [
    ["Enter with no target", { action: "key", key: "Enter" }, "step"],
    ["Enter with a ref", { action: "key", key: "Enter", ref: "e2" }, "step"],
    ["a with a point", { action: "key", key: "a", point: { x: 340, y: 120 } }, "step"],
    ["type with a newline", { action: "type", ref: "e3", text: "a\nb" }, "step"],
    ["a with no point", { action: "key", key: "a" }, "pipeline"],
    ["type with no newline", { action: "type", ref: "e3", text: "ab" }, "pipeline"],
  ];
  for (const [name, args, path] of calls) {
    const [commands, snapshots, opened] = [commandCount(env), sentOf(env, SNAPSHOT).length, records(env).length];
    const asked = await act(env, args);
    const prompt = askEach(asked);
    assert.equal(records(env).length, opened + 1, `${name}: one prompt`);
    if (path === "step") assert.ok(sentOf(env, SNAPSHOT).length > snapshots, `${name}: the ask comes after the snapshot of the step`);
    else assert.equal(commandCount(env), commands, `${name}: the ask comes before any CDP command`);
    assert.equal(records(env)[0].show.ask_each_reason, "injection", name);
    if ((args as any).action === "key") assert.equal(records(env)[0].show.key, (args as any).key, name);

    const typed = inputs(env);
    await answer(env, prompt.id, "allow");
    const ran = await act(env, args);
    assert.equal(ran.ok, true, `${name}: ${JSON.stringify(ran.error ?? ran.prompt)}`);
    assert.ok(inputs(env) > typed, `${name}: the input went out after the allow`);
    assert.deepEqual(records(env), [], `${name}: no second prompt`);
  }
});

// #419: the paste chord asks in its handler after the aim, with ask_each and clipboard_read in one
// ask, so the pipeline asks nothing for it (hasHandlerStep).
test("R21 a paste chord on a tab in the mode asks one time in its handler with ask_each and clipboard_read, the part <tab>:paste, and the name of its ref, before any DOM.focus or key event, and after the allow it sends the key with no second prompt", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const paste = { action: "key", key: "v", modifiers: ["Meta"], ref: "e3" };

  const prompt = askEach(await act(env, paste), ["ask_each", "clipboard_read"]);

  assert.deepEqual(records(env).map(({ key, show }) => ({ key, show })), [
    { key: `protected:${TAB}:paste`, show: { action: "key", key: "Meta+V", name: "Email", ask_each_reason: "injection" } },
  ]);
  assert.deepEqual(sentOf(env, "DOM.focus"), [], "no focus before the answer");
  assert.deepEqual(sentOf(env, KEY), [], "no key event before the answer");

  await answer(env, prompt.id, "allow");
  const ran = await act(env, paste);

  assert.equal(ran.ok, true, JSON.stringify(ran.error ?? ran.prompt));
  assert.deepEqual(ran.grant, { ...ASK_EACH, rules: ["ask_each", "clipboard_read"] });
  assert.deepEqual(sentOf(env, KEY).map(({ params }: any) => params.type), ["keyDown", "keyUp"], "one key press");
  assert.deepEqual(records(env), [], "no second prompt");
});

// --- form_fill (#403; spec 17.5, Rules for each P1 tool, item 2; AM22, AM41): the step
// `protected` asks ask_each one time for the whole fill, before its first field, with no name.

// A form_fill as the daemon sends it: `fields` with the index of each field, and `form_fill`, the
// input of the client with no secret.
function fillArgs(fields: { ref: string; value?: string; field?: string; secret?: object }[]) {
  return {
    tab_id: TAB,
    quiet_ms: 0,
    fields: fields.map((field, index) => ({ index, ...field })),
    form_fill: fields.map(({ ref, value }) => ({ ref, ...(value === undefined ? {} : { value }) })),
  };
}

const formFill = (env: Env, fields: Parameters<typeof fillArgs>[0]) => call(env, `fill-${++sent}`, "form_fill", fillArgs(fields));

test("AM22 a form_fill on a tab in the mode asks one time with ask_each before any Input command; after Allow the field is filled with no second prompt; after Decline it returns protected_action_declined and no Input command goes out", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const fields = [{ ref: "e3", value: "ada@example.com" }];
  const commands = commandCount(env);

  const prompt = askEach(await formFill(env, fields));
  assert.equal(commandCount(env), commands, "the ask comes before any CDP command");
  assert.equal(records(env).length, 1);
  assert.deepEqual(records(env)[0].show, { action: "form_fill", ask_each_reason: "injection" });
  const window = await openPromptPage(env);
  assert.ok(textsOf(window.doc.body).includes(`hermes wants to form_fill on ${HOST}.`), "the prompt names the action and no field");

  const typed = inputs(env);
  await answer(env, prompt.id, "allow");
  const ran = await formFill(env, fields);
  assert.equal(ran.ok, true, JSON.stringify(ran.error ?? ran.prompt));
  assert.deepEqual(ran.result.result.fields, [{ index: 0, ref: "e3", ok: true }]);
  assert.deepEqual(ran.grant, ASK_EACH);
  assert.deepEqual(records(env), [], "no second prompt");
  assert.ok(inputs(env) > typed, "the keys went out after the allow");
  assert.ok(sentOf(env, "DOM.focus").some(({ params }: any) => params.backendNodeId === 14), "the field Email got the focus");

  const before = inputs(env);
  const again = askEach(await formFill(env, fields));
  await answer(env, again.id, "decline");
  assert.deepEqual((await formFill(env, fields)).error, PROTECTED_DECLINED);
  assert.equal(inputs(env), before, "no Input command after the decline");
});

test("AM22 a form_fill on a tab with no mode opens no protected prompt", async (t) => {
  const env = await bootMode(t);

  const ran = await formFill(env, [{ ref: "e3", value: "ada@example.com" }]);

  assert.equal(ran.ok, true, JSON.stringify(ran.error ?? ran.prompt));
  assert.deepEqual(ran.result.result.fields, [{ index: 0, ref: "e3", ok: true }]);
  assert.equal("grant" in ran, false);
  assert.deepEqual(records(env), []);
});

test("AM22 AM41 the secret_site step of a form_fill asks ask_each once with the action form_fill and no name, and the form_fill request runs on its grant", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const args = fillArgs([{ ref: "e3", field: "Username", secret: { site: HOST, value: "LBA-USER-7" } }]);
  const step = async () => {
    const id = `step-${++sent}`;
    env.port.deliver(request(id, "secret_site", { tab_id: TAB, ref: "e3", form_fill: args.form_fill }, { client: CLIENT, inner: true }));
    await flush();
    return answerOf(env, id);
  };

  const prompt = askEach(await step());
  assert.deepEqual(records(env)[0].show, { action: "form_fill", ask_each_reason: "injection" }, "no name, also with the ref of the step");
  const typed = inputs(env);
  await answer(env, prompt.id, "allow");

  const read = await step();
  assert.equal(read.ok, true, JSON.stringify(read.error ?? read.prompt));
  assert.equal("grant" in read, false, "secret_site reads the grant and does not use it");
  const filled = await call(env, `fill-${++sent}`, "form_fill", args);
  assert.equal(filled.ok, true, JSON.stringify(filled.error ?? filled.prompt));
  assert.deepEqual(filled.result.result.fields, [{ index: 0, ref: "e3", ok: true }]);
  assert.deepEqual(filled.grant, ASK_EACH);
  assert.deepEqual(records(env), [], "one prompt for the steps and the request");
  assert.ok(inputs(env) > typed, "the secret went out after the allow");
});

test("a click on a tab on a site of a category asks ask_each in the protected step of the click, with the source of the list item and the reason of the category, and with no stored mode and no alert", async (t) => {
  const env = await bootMode(t);
  await sayLists(env, { category_sites: [{ category: "financial", site: HOST, source: "organization" }] });
  const before = sentOf(env, SNAPSHOT).length;

  const prompt = promptOf(await act(env, { action: "click", ref: "e2" }));

  assert.deepEqual({ ...prompt, id: "id" }, { id: "id", ...ASK_EACH, source: "organization" });
  assert.ok(sentOf(env, SNAPSHOT).length > before, "after the snapshot of the step");
  assert.deepEqual(records(env)[0].show, { action: "click", name: "Add", ask_each_reason: "financial" });
  assert.equal(modeOf(env), null, "a category gives no stored mode");
  const window = await openPromptPage(env);
  assert.equal(textsOf(window.doc.body).includes("Clear"), false, "and no alert: the window shows only the prompt");
  await answer(env, prompt.id, "decline");
  assert.equal(results(env).at(-1).error.source, "organization");
  assert.equal(env.chrome.storage.session.data.declined_targets, undefined, "an ask_each decline keeps no declined target");
});

test("Enter with no target on a page with no focused node gives one prompt with no_focus and ask_each", async (t) => {
  const env = await bootMode(t);
  setTrees(env.chrome, { top: root(node("button", { name: "Add", backend: 12 })) });
  await setTabMode(env);

  askEach(await act(env, { action: "key", key: "Enter" }), ["no_focus", "ask_each"]);
  assert.deepEqual(records(env)[0].show, { action: "key", key: "Enter", ask_each_reason: "injection" });
});

test("A13 a hover with a stale ref asks first and gives stale_ref only on the send after the allow, and a click with a stale ref gives stale_ref with no prompt", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);

  const prompt = askEach(await act(env, { action: "hover", ref: "e9" }));
  assert.deepEqual(records(env)[0].show, { action: "hover", ask_each_reason: "injection" });
  await answer(env, prompt.id, "allow");
  assert.equal((await act(env, { action: "hover", ref: "e9" })).error.code, "stale_ref");

  const click = await act(env, { action: "click", ref: "e9" });
  assert.equal(click.error.code, "stale_ref");
  assert.equal("prompt" in click, false);
  assert.deepEqual(records(env), []);
});

test("the pipeline ask of a ref shows the name of its row, and a tab with no mode asks nothing", async (t) => {
  const env = await bootMode(t);
  const plain = await act(env, { action: "hover", ref: "e3" });
  assert.equal(plain.ok, true, JSON.stringify(plain.error));

  await setTabMode(env);
  askEach(await act(env, { action: "hover", ref: "e3" }));
  assert.deepEqual(records(env)[0].show, { action: "hover", name: "Email", ask_each_reason: "injection" });
});

test("R12 the reason of the mode is in show only, and no field of the response on the wire has it", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const asked = await act(env, { action: "hover", ref: "e2" });
  askEach(asked);
  assert.equal(records(env)[0].show.ask_each_reason, "injection");
  const wire = JSON.stringify(asked);
  for (const text of ["injection", "ask_each_reason", MATCH]) assert.equal(wire.includes(text), false, text);
});

// --- The control (D68, R5)

test("set_tab_mode for a tab of another client returns unknown_tab, and another mode, another reason, an empty match, and a match of 201 code points each return bad_args", async (t) => {
  const env = await bootMode(t);
  assert.equal((await setTabMode(env, { tab_id: OTHER_TAB })).error.code, "unknown_tab");
  assert.equal((await setTabMode(env, {}, OTHER_CLIENT)).error.code, "unknown_tab");
  assert.equal((await setTabMode(env, { tab_id: "12" })).error.code, "unknown_tab");

  const bad = [{ mode: "ask_once" }, { reason: "category" }, { match: "" }, { match: "m".repeat(201) }, { match: 7 }];
  for (const args of bad) {
    const response = await setTabMode(env, args);
    assert.equal(response.ok, false, JSON.stringify(args));
    assert.equal(response.error.code, "bad_args", JSON.stringify(args));
    assert.equal(response.error.source, "builtin");
  }
  assert.equal(modeOf(env), null);
  assert.equal(modeOf(env, OTHER_TAB), null);
  assert.deepEqual(popups(env), []);
});

test("R5 a match of 200 emoji sets the mode with the whole text, whose length is 400, a match of 201 emoji returns bad_args, and the match (match not shown) sets the mode", async (t) => {
  const env = await bootMode(t);
  const emoji = "😀".repeat(200);
  assert.equal(emoji.length, 400);
  assert.equal((await setTabMode(env, { match: `${emoji}😀` })).error.code, "bad_args");
  const set = await setTabMode(env, { match: emoji });
  assert.equal(set.ok, true, JSON.stringify(set.error));
  assert.equal(modeOf(env).match, emoji);
  assert.equal(modeOf(env).match.length, 400);

  const other = await setTabMode(env, { tab_id: OTHER_TAB, match: "(match not shown)" }, OTHER_CLIENT);
  assert.equal(other.ok, true, JSON.stringify(other.error));
  assert.equal(modeOf(env, OTHER_TAB).match, "(match not shown)");
});

test("a second set_tab_mode for a tab in the mode returns an empty result and keeps the first match, and a mode that one client set asks the other client too", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const second = await setTabMode(env, { match: "new instructions" });
  assert.deepEqual(second.result, {});
  assert.equal(modeOf(env).match, MATCH);
  assert.equal(popups(env).length, 1, "no second window");

  // The other client gets the tab through a replace of its set: the mode is of the tab.
  await env.mods.store.removeTab(TAB);
  await env.mods.store.addTab(OTHER_CLIENT, TAB);
  const other = await call(env, "other", "act", { tab_id: TAB, action: "hover", ref: "e2", quiet_ms: 0 }, OTHER_CLIENT);
  assert.deepEqual(promptOf(other).rules, ["ask_each"]);
});

// --- Clear and the ends of the mode (A12, A22, A26, A31, R17)

test("Clear removes the mode and the alert and sets cleared, the window closes, and the next act runs with no prompt", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  assert.equal(popups(env).length, 1);

  await clear(env);

  assert.deepEqual(entryOf(env), { state: "agent", mode: null, sticky: STICKY, masked: [], cleared: true });
  assert.deepEqual(popups(env), [], "the window shows nothing more and closes");
  assert.notEqual(env.chrome.action.text, "!");
  const ran = await act(env, { action: "hover", ref: "e2" });
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
});

test("a navigation of the tab, a Stop, a closed alert window, and a debugger detach keep the mode and the alert", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);

  env.chrome.fireCommitted(TAB, { frameId: 0 });
  await flush();
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window" }));

  await env.chrome.runtime.sendMessage({ type: "stop_agent" });
  await flush();
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window" }));
  assert.equal(popups(env).length, 1, "Stop keeps the window that shows the alert");
  await env.chrome.runtime.sendMessage({ type: "resume_agent" });
  await flush();

  env.chrome.closeWindow(popups(env)[0].id);
  await flush();
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window", window_closed: true }));

  env.chrome.debugger.cancel();
  await flush();
  assert.equal(env.chrome.debugger.attached.size, 0);
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window", window_closed: true }));
  assert.equal(env.chrome.action.text, "!");
  assert.deepEqual(promptOf(await act(env, { action: "hover", ref: "e2" })).rules, ["ask_each"]);
});

async function modeWithMask(env: Env) {
  await setTabMode(env);
  await env.mods.tabSafety.maskNode(TAB, { node: 7 });
  await flush();
  assert.equal(env.chrome.action.text, "!");
}

test("A22 A26 after a worker start the old tab has no mode, no alert, and no flag, no ! shows, the window closes, and a masked node stays", async (t) => {
  const env = await bootMode(t);
  await modeWithMask(env);
  await restart(env);
  await flush();
  assert.deepEqual(entryOf(env), { state: "agent", mode: null, sticky: [], masked: [{ node: 7 }] });
  assert.notEqual(env.chrome.action.text, "!");
  assert.deepEqual(popups(env), []);
});

test("A31 after a port loss the old tab has no mode, no alert, and no flag, no ! shows, the window closes, and a masked node stays; the flag of a cleared tab goes too", async (t) => {
  const env = await bootMode(t);
  await modeWithMask(env);
  await setTabMode(env, { tab_id: OTHER_TAB }, OTHER_CLIENT);
  await clear(env, OTHER_TAB);
  assert.equal(entryOf(env, OTHER_TAB).cleared, true);
  env.port.close("Native host has exited.");
  await flush();
  assert.deepEqual(entryOf(env), { state: "agent", mode: null, sticky: [], masked: [{ node: 7 }] });
  assert.equal(entryOf(env, OTHER_TAB), undefined);
  assert.notEqual(env.chrome.action.text, "!");
  assert.deepEqual(popups(env), []);
});

test("a tab close ends the mode, and the window that shows nothing more closes", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  env.chrome.closeTab(TAB);
  await flush();
  assert.equal(entryOf(env), undefined);
  assert.deepEqual(popups(env), []);
  assert.notEqual(env.chrome.action.text, "!");
});

test("R17 a tab that leaves its agent set and stays open keeps its mode and its alert", async (t) => {
  const env = await bootMode(t, { read: false });
  const tab = await openBlank(env, "open");
  const set = await setTabMode(env, { tab_id: tab });
  assert.equal(set.ok, true, JSON.stringify(set.error));

  await env.chrome.tabs.ungroup(tab); // The person drags the tab out of the agent group.
  await flush();
  assert.equal(env.chrome.tabs.closed.has(tab), false);
  assert.equal((await env.mods.store.getTabs(CLIENT)).includes(tab), false);
  assert.equal(modeOf(env, tab).reason, "injection");
  assert.equal(popups(env).length, 1);
  assert.equal(env.chrome.action.text, "!");

  // Its close runs no hook of onTabDropped, and the window that shows nothing more closes.
  env.chrome.closeTab(tab);
  await flush();
  assert.equal(entryOf(env, tab), undefined);
  assert.deepEqual(popups(env), []);
  assert.notEqual(env.chrome.action.text, "!");
});

test("A31 a set_tab_mode that waits on the router chain at a port loss leaves no mode, no alert, and no window", async (t) => {
  const env = await bootMode(t);
  let release = () => {};
  const held = env.mods.promptRouter.routerStep(() => new Promise<void>((resolve) => (release = resolve)));
  const fixture = readFixture("control_set_tab_mode.json");
  env.port.deliver({ ...fixture, id: "held", client: CLIENT, args: { ...fixture.args, tab_id: TAB } });
  await flush();
  env.port.close("Native host has exited.");
  await flush();
  release();
  await held;
  await flush();
  assert.equal(modeOf(env), null);
  assert.deepEqual(popups(env), []);
  assert.notEqual(env.chrome.action.text, "!");
});

test("teardownModes drops each injection mode left after teardownSafety and closes the window, and does nothing for stop", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  await env.mods.tabMode.teardownModes("stop");
  await flush();
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window" }));
  assert.equal(popups(env).length, 1);
  await env.mods.tabMode.teardownModes("port_lost");
  await flush();
  assert.equal(modeOf(env), null);
  assert.deepEqual(popups(env), []);
});

test("a failed open of the window for an injection alert sets window_closed, so the panel shows the alert", async (t) => {
  const env = await bootMode(t);
  env.chrome.windows.failNext("create", "window failed");
  const set = await setTabMode(env);
  assert.equal(set.ok, true, JSON.stringify(set.error));
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window", window_closed: true }));
  assert.deepEqual(popups(env), []);
  const doc = await openPanel(env, FIRST_WINDOW);
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S3);
});

test("A12 after Clear a set_tab_mode for the same document returns an empty result and sets no mode, no alert, and no !, and after a commit of frame 0 the same control sets them again", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  await clear(env);

  const ignored = await setTabMode(env);
  assert.equal(ignored.ok, true, JSON.stringify(ignored.error));
  assert.deepEqual(ignored.result, {});
  assert.deepEqual(entryOf(env), { state: "agent", mode: null, sticky: STICKY, masked: [], cleared: true });
  assert.deepEqual(popups(env), []);
  assert.notEqual(env.chrome.action.text, "!");

  env.chrome.fireCommitted(TAB, { frameId: 3 });
  await flush();
  assert.equal(entryOf(env).cleared, true, "a frame commit keeps the flag");
  env.chrome.fireCommitted(TAB, { frameId: 0 });
  await flush();
  assert.equal(entryOf(env), undefined, "the top commit ends the flag");
  await setTabMode(env);
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window" }));
  assert.equal(popups(env).length, 1);
  assert.equal(env.chrome.action.text, "!");
});

test("a mode_clear with no tab_id, with a tab_id that is not an integer, for a tab with no mode, or for a tab on a category site changes nothing", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const entry = structuredClone(entryOf(env));
  for (const message of [{ type: "mode_clear" }, { type: "mode_clear", tab_id: "12" }, { type: "mode_clear", tab_id: 12.5 }, { type: "mode_clear", tab_id: OTHER_TAB }, { type: "mode_clear", tab_id: 99 }]) {
    await env.chrome.runtime.sendMessage(message);
    await flush();
  }
  assert.deepEqual(entryOf(env), entry);
  assert.equal(entryOf(env, OTHER_TAB), undefined);

  // OTHER_TAB is on a site of a category: it asks with no stored mode, and Clear does not end that.
  await sayLists(env, { category_sites: [{ category: "financial", site: HOST, source: "user" }] }, OTHER_CLIENT, "codex");
  await clear(env, OTHER_TAB);
  assert.equal(entryOf(env, OTHER_TAB), undefined);
  const other = await call(env, "category", "act", { tab_id: OTHER_TAB, action: "hover", ref: "e2", quiet_ms: 0 }, OTHER_CLIENT);
  assert.deepEqual(promptOf(other).rules, ["ask_each"]);
});

// --- The surfaces (R11; plan 6.2, S3 and S4)

test("with an open panel in the window of the tab the alert is on that panel, and a panel that closes moves it to the window, which opens", async (t) => {
  const env = await bootMode(t);
  const doc = await openPanel(env, FIRST_WINDOW);
  await setTabMode(env);
  await flush();
  assert.deepEqual(modeOf(env), modeRecord({ surface: "panel", panel_window_id: FIRST_WINDOW }));
  assert.deepEqual(popups(env), []);
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S3);

  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window" }));
  assert.equal(popups(env).length, 1);
});

test("a close of the extension window keeps the mode with window_closed, opens no window again, and the panel then shows the alert, whose Clear ends the mode", async (t) => {
  const env = await bootMode(t);
  await setTabMode(env);
  const [popup] = popups(env);
  env.chrome.closeWindow(popup.id);
  await flush();
  assert.deepEqual(modeOf(env), modeRecord({ surface: "window", window_closed: true }));
  await setTabMode(env);
  assert.deepEqual(popups(env), [], "no window opens again");

  const doc = await openPanel(env, FIRST_WINDOW);
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S3);
  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  assert.deepEqual(popups(env), [], "a closed-window alert does not move");
  const again = await openPanel(env, FIRST_WINDOW);
  press(again, "Clear");
  await flush();
  assert.equal(modeOf(env), null);
  assert.equal(entryOf(env).cleared, true);
});

test("R11 the panel page shows S3 from tab_safety with no prompt record, and Clear sends mode_clear", async (t) => {
  const panel = recordedPage(t, { clients: CLIENTS, tab_safety: { [TAB]: withMode(modeRecord({ surface: "panel", panel_window_id: FIRST_WINDOW })) } });
  const doc = await openPanel(panel, FIRST_WINDOW);
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S3);
  press(doc, "Clear");
  assert.deepEqual(panel.sent, [{ type: "mode_clear", tab_id: TAB }]);
});

test("R11 the window page shows S4 from tab_safety with no prompt record, and Clear sends mode_clear", async (t) => {
  const window = recordedPage(t, { clients: CLIENTS, tab_safety: { [TAB]: withMode(modeRecord({ surface: "window" })) } });
  const page = await openPromptPage(window);
  assert.deepEqual(textsOf(page.doc.body), ["LBA", ...S3, S4_HELP]);
  press(page.doc, "Clear");
  assert.deepEqual(window.sent, [{ type: "mode_clear", tab_id: TAB }]);
});

test("a page shows only the injection alerts of its surface, and a mode with no surface shows nowhere", async (t) => {
  const session = {
    clients: CLIENTS,
    tab_safety: {
      [TAB]: withMode(modeRecord({ surface: "panel", panel_window_id: 9 })),
      [OTHER_TAB]: withMode(modeRecord({ surface: "window", window_closed: true })),
      30: withMode(modeRecord()),
    },
  };
  const env = recordedPage(t, session);
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body), ["This request ended.", "Close"]);
  const doc = await openPanel(env, FIRST_WINDOW);
  assert.equal(textsOf(doc.body).filter((text) => text === "Clear").length, 1, "only the closed-window alert");
});

test("a press of Clear in the panel and in the window ends the mode through the onMessage listener of the worker", async (t) => {
  const env = await bootMode(t);
  const doc = await openPanel(env, FIRST_WINDOW);
  await setTabMode(env);
  await flush();
  press(doc, "Clear");
  await flush();
  assert.equal(modeOf(env), null);
  assert.equal(textsOf(doc.body).includes("Clear"), false);

  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  await setTabMode(env, { tab_id: OTHER_TAB }, OTHER_CLIENT);
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body), ["LBA", ...S3, S4_HELP]);
  press(page.doc, "Clear");
  await flush();
  assert.equal(modeOf(env, OTHER_TAB), null);
  assert.deepEqual(popups(env), [], "the window shows nothing more and closes");
});

test("a write of a mode repaints the open panel and the open window", async (t) => {
  const env = recordedPage(t, { clients: CLIENTS });
  const doc = await openPanel(env, FIRST_WINDOW);
  const page = await openPromptPage(env);
  assert.equal(textsOf(doc.body).includes("Clear"), false);

  await env.chrome.storage.session.set({
    tab_safety: {
      [TAB]: withMode(modeRecord({ surface: "panel", panel_window_id: FIRST_WINDOW })),
      [OTHER_TAB]: withMode(modeRecord({ surface: "window", host: "localhost:8765" })),
    },
  });
  await flush();
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S3);
  assert.deepEqual(textsOf(page.doc.body), ["LBA", `A page on localhost:8765 may hold instructions for the agent.`, ...S3.slice(1), S4_HELP]);
});

test("the badge shows ! for a mode, ? while a prompt is open too, and no ! after Clear", async (t) => {
  const env = await bootMode(t);
  assert.equal(env.chrome.action.text, "ON");
  await setTabMode(env);
  assert.equal(env.chrome.action.text, "!");
  promptOf(await act(env, { action: "hover", ref: "e2" }));
  await flush();
  assert.equal(env.chrome.action.text, "?");
  await clear(env);
  await env.mods.store.updatePrompts(() => ({}));
  await flush();
  assert.equal(env.chrome.action.text, "ON");
});
