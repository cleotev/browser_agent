// eval_js in the extension, and the switch "Page scripts" (#406, with #527; spec 17.5, eval_js, and
// Copy, item 1; plan D17, D18, AM5, AM9, AM44, AM47, AM57), driven by the frames, the page messages,
// and the kill switch that reach the worker. Runtime.evaluate answers from the fake debugger, and
// FORBIDDEN_METHODS of fake_chrome.ts fails a Runtime.enable. Each expected value is literal, so a
// dropped value fails. No test goes through test/fakeext or test/fakechrome (spec 10.1).
//
// The reasons for the tests past the Chain test (spec 10.1, rule 7), by section:
// - "The switch": the switch is new state that outlives a call; the gate rows reach only the panel
//   press and Stop, and no row can time a Turn off inside a held attach.
// - "Values" and "The time limit": the fake gives each reply form of Chrome on demand, which a
//   scratch Chrome gives only for some (the -32603 of J10 at a time on the fake clock, #527, a thrown
//   primitive, and a held attach that uses the time of the call).
// - "Secrets": AM44 and AM80 (#544) for this tool; no gate row can time a history move inside a held
//   attach.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { scriptWaitMs } from "../dist/tools/evalJs.js";
import {
  answered,
  bootWorker,
  CLIENT,
  clientGone,
  commands,
  type Env,
  FIRST_ATTACH,
  flush,
  openPanel,
  readFixture,
  request,
  responseTo,
  restart,
  sayHello,
  type Sites,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { findAll, textsOf } from "./fake_dom.ts";
import { chromeFailure } from "./support.ts";
import { answer, own, promptOf, records, SITE } from "./prompt_kit.ts";

const TAB = 12; // The tab of the fixtures.
const URL = "http://127.0.0.1:8765/m4/script.html";
const TITLE = "LBA m4 script";
const PAGE = { untrusted: true, url: URL, title: TITLE };
const EVALUATE = "Runtime.evaluate";
const TITLE_SCRIPT = { script: "document.title" };
const SCRIPT_OFF = readFixture("response_error_script_off.json").error;
const SECRET_VISIBLE = readFixture("response_error_secret_visible_eval_js.json").error;
const USER_HAS_CONTROL = readFixture("response_error_user_has_control.json").error;
// The numbers of spec 17.5, eval_js, item 3: the CDP timeout, the timer of the handler (the
// timeout and a grace of 500 ms), and the call limit.
const TIMEOUT_MS = 10_000;
const TIMER_MS = 10_500;
const CALL_LIMIT_MS = 30_000;
// The fixed texts of AM44.
const NOT_JSON = "The value is not JSON. Return JSON.stringify of a part of it.";
const NO_END = "The script did not end in 10 seconds.";
// Chrome's reply at the timeout (INV J10).
const INTERNAL = () => new Error(JSON.stringify({ code: -32603, message: "Internal error" }));
const EVALUATE_INTERNAL = "Chrome refused Runtime.evaluate with an internal error.";

// A worker with a tab of the client on m4/script.html, and a Runtime.evaluate that gives the title.
// With `on`, the panel message turns Page scripts on.
async function bootEval(t: TestContext, { sites, clock, on }: { sites?: Sites; clock?: boolean; on?: boolean } = {}) {
  const env = await bootWorker(t, { sites, clock });
  await sayHello(env, "hermes");
  await ownScript(env);
  env.chrome.debugger.results.set(EVALUATE, { result: { type: "string", value: TITLE } });
  if (on) await turn(env, true);
  return env;
}

// The tab of the client, with the title of m4/script.html as Chrome gives it after the load.
async function ownScript(env: Env) {
  await own(env, CLIENT, TAB, URL);
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), title: TITLE });
}

// The request with the args, and one pass.
async function deliver(env: Env, id: string, args: object = TITLE_SCRIPT) {
  env.port.deliver(request(id, "eval_js", { tab_id: TAB, ...args }));
  await flush();
}

// The one response to the request, after the passes that it needs.
async function responseOf(env: Env, id: string) {
  for (let pass = 0; pass < 20 && !answered(env, id); pass++) await flush();
  return responseTo(env.port, id);
}

// The one response to the request.
async function send(env: Env, id: string, args: object = TITLE_SCRIPT) {
  await deliver(env, id, args);
  return responseOf(env, id);
}

// The page message of the buttons Turn on and Turn off.
async function turn(env: Env, on: unknown) {
  await env.chrome.runtime.sendMessage({ type: "page_scripts", on });
  await flush();
}

const stored = (env: Env) => env.chrome.storage.session.data.page_scripts;
const evaluates = (env: Env) => commands(env.chrome).filter((method) => method === EVALUATE);

// No attach and no command went out. The worker start lists the targets, which is no command.
function noDebugger(env: Env, label: string) {
  assert.deepEqual(env.chrome.debugger.logged("attach"), [], label);
  assert.deepEqual(commands(env.chrome), [], label);
}

// The page.script of a reply of Runtime.evaluate, with Page scripts on.
async function scriptOf(env: Env, id: string, reply: unknown) {
  env.chrome.debugger.results.set(EVALUATE, reply);
  const response = await send(env, id);
  assert.equal(response.ok, true, `${id}: ${JSON.stringify(response.error)}`);
  validateResult("eval_js", response.result);
  return response.result.page.script;
}

// After Resume, eval_js gets script_off and sends no new command.
async function offAfterResume(env: Env) {
  const sent = commands(env.chrome).length;
  const after = await send(env, "after");
  assert.deepEqual(after.error, SCRIPT_OFF);
  assert.equal(commands(env.chrome).length, sent, "no new command");
}

// A request held at its attach, past the step stop and the header read, and the gate that lets the
// attach go on.
async function heldAtAttach(env: Env, id: string) {
  const gate = Promise.withResolvers<void>();
  env.chrome.debugger.attachGate = gate.promise;
  await deliver(env, id);
  assert.equal(env.chrome.debugger.logged("attach").length, 1, "held at the attach");
  assert.equal(answered(env, id), false, "no answer yet");
  return gate;
}

// The response after the held attach goes on.
async function released(env: Env, id: string, gate: PromiseWithResolvers<void>) {
  gate.resolve();
  return responseOf(env, id);
}

// --- Chain

test("Chain #406 with no page_scripts the request {tab_id, script: document.title} gets script_off with no attach and no CDP command; after the panel message {type: page_scripts, on: true} the same request sends one Runtime.evaluate with exactly {expression, returnByValue, awaitPromise, userGesture: false, timeout: 10000} and no Runtime.enable and answers {tab_id, page: {...PAGE, script: \"\\\"LBA m4 script\\\"\"}, result: {}}; after stop() the stored page_scripts is false and after resume() the next request gets script_off with no new command", async (t) => {
  const env = await bootEval(t);

  const off = await send(env, "off");
  assert.equal(off.ok, false);
  assert.deepEqual(off.error, SCRIPT_OFF);
  noDebugger(env, "script_off sends nothing");
  assert.equal(stored(env), undefined);

  await turn(env, true);
  assert.equal(stored(env), true);

  const on = await send(env, "on");
  assert.equal(on.ok, true, JSON.stringify(on.error));
  assert.deepEqual(on.result, { tab_id: TAB, page: { ...PAGE, script: '"LBA m4 script"' }, result: {} });
  validateResult("eval_js", on.result);
  assert.deepEqual(commands(env.chrome), [...FIRST_ATTACH, EVALUATE]);
  assert.deepEqual(on.cdp, [...FIRST_ATTACH, EVALUATE]);
  const [entry] = env.chrome.debugger.logged("sendCommand").filter(({ method }) => method === EVALUATE);
  assert.deepEqual(entry.params, { expression: "document.title", returnByValue: true, awaitPromise: true, userGesture: false, timeout: 10_000 });
  assert.equal("sessionId" in entry, false, "the top session");
  assert.equal(entry.tabId, TAB);

  await env.mods.stop.stop();
  await flush();
  assert.equal(stored(env), false);
  await env.mods.stop.resume();
  await flush();
  await offAfterResume(env);
  assert.equal(stored(env), false);
});

// --- The switch

test("with no page_scripts on a site with no answer (sites: {}) eval_js gets script_off with no prompt, no prompt record, and no CDP command (AM9)", async (t) => {
  const env = await bootEval(t, { sites: {} });

  const off = await send(env, "off");
  assert.equal(off.ok, false);
  assert.deepEqual(off.error, SCRIPT_OFF);
  assert.equal("prompt" in off, false, "no prompt");
  assert.deepEqual(records(env), [], "no prompt record");
  noDebugger(env, "no attach and no command");
});

test("UC12 with page_scripts on, on a site with no answer, eval_js opens the site prompt before any Runtime.evaluate, and after Allow the request sent again runs the script once", async (t) => {
  const env = await bootEval(t, { sites: {}, on: true });

  const asked = promptOf(await send(env, "ask"));
  assert.deepEqual({ kind: asked.kind, rules: asked.rules, source: asked.source, site: asked.site }, { kind: "site", rules: ["site"], source: "builtin", site: SITE });
  assert.deepEqual(evaluates(env), [], "the site prompt before any Runtime.evaluate");

  await answer(env, asked.id, "allow", { choice: "once" });
  const ran = await send(env, "ask-again");
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  assert.equal(ran.result.page.script, '"LBA m4 script"');
  assert.deepEqual(evaluates(env), [EVALUATE], "the script ran once");
});

test("T15 a Turn off while the attach of a call is held, after the step stop passed with page_scripts true, gives script_off with the attach commands and no Runtime.evaluate", async (t) => {
  const env = await bootEval(t, { on: true });

  const gate = await heldAtAttach(env, "late-off");
  await turn(env, false);
  assert.equal(stored(env), false);
  const off = await released(env, "late-off", gate);

  assert.equal(off.ok, false);
  assert.deepEqual(off.error, SCRIPT_OFF);
  assert.deepEqual(off.cdp, FIRST_ATTACH);
  assert.deepEqual(evaluates(env), [], "no Runtime.evaluate");
});

const CONTROLS: [string, (env: Env) => Promise<void>, (env: Env) => Promise<void>][] = [
  [
    "the panel message stop_agent",
    (env) => env.chrome.runtime.sendMessage({ type: "stop_agent" }),
    (env) => env.chrome.runtime.sendMessage({ type: "resume_agent" }),
  ],
  [
    "the menu item (handleMenuClick)",
    async (env) => env.chrome.contextMenus.click(),
    async (env) => env.chrome.contextMenus.click(),
  ],
  ["the shortcut command (handleCommand)", async (env) => env.chrome.commands.press(), (env) => env.mods.stop.resume()],
];

for (const [name, press, resume] of CONTROLS) {
  test(`each control of the kill switch: ${name} writes page_scripts false, and the next eval_js after Resume gets script_off`, async (t) => {
    const env = await bootEval(t, { on: true });
    assert.equal((await send(env, "before")).ok, true);

    await press(env);
    await flush();
    assert.notEqual(env.chrome.storage.session.data.stopped, undefined, "stopped");
    assert.equal(stored(env), false);

    await resume(env);
    await flush();
    assert.equal(env.chrome.storage.session.data.stopped, undefined, "resumed");
    await offAfterResume(env);
  });
}

test("client_gone and a worker restart keep page_scripts on (AM47): the next eval_js runs", async (t) => {
  const env = await bootEval(t, { on: true });

  env.port.deliver(clientGone());
  await flush();
  assert.equal(stored(env), true, "client_gone keeps it");
  await sayHello(env, "hermes");
  await ownScript(env);
  const gone = await send(env, "after-gone");
  assert.equal(gone.ok, true, JSON.stringify(gone.error));

  await restart(env);
  assert.equal(stored(env), true, "a worker start keeps it");
  await sayHello(env, "hermes");
  await ownScript(env);
  const restarted = await send(env, "after-restart");
  assert.equal(restarted.ok, true, JSON.stringify(restarted.error));
  assert.equal(restarted.result.page.script, '"LBA m4 script"');
});

test("the message page_scripts with on true writes true, on false writes false, and a message with no on, a non-boolean on, or another type writes nothing", async (t) => {
  const env = await bootEval(t);
  const session = env.chrome.storage.session;

  await turn(env, true);
  assert.equal(stored(env), true);
  let writes = session.writes;
  await turn(env, true);
  assert.equal(session.writes, writes, "the stored value writes nothing");

  await turn(env, false);
  assert.equal(stored(env), false);
  writes = session.writes;
  for (const message of [{ type: "page_scripts" }, { type: "page_scripts", on: "true" }, { type: "page_scripts", on: 1 }, { type: "category_allow", on: true }, null, "page_scripts"]) {
    await env.chrome.runtime.sendMessage(message);
    await flush();
    assert.equal(session.writes, writes, JSON.stringify(message));
  }
  assert.equal(stored(env), false);
});

test("Turn on in the panel reaches the worker, which writes page_scripts true, and the panel repaints W2; Turn off gives W1 again", async (t) => {
  const env = await bootEval(t);
  const panel = await openPanel(env);
  const buttonOf = (label: string) => findAll(panel.body, "button").find((button) => button.getAttribute("aria-label") === label);

  buttonOf("Turn on page scripts")!.click();
  await flush();
  assert.equal(stored(env), true);
  assert.ok(textsOf(panel.body).includes("Page scripts · on"), "W2");
  assert.equal(buttonOf("Turn on page scripts"), undefined);

  buttonOf("Turn off page scripts")!.click();
  await flush();
  assert.equal(stored(env), false);
  assert.ok(textsOf(panel.body).includes("Page scripts · off"), "W1");
  assert.ok(buttonOf("Turn on page scripts"));
});

test("a tab in state user returns user_has_control with no CDP command", async (t) => {
  const env = await bootEval(t, { on: true });
  env.chrome.storage.session.data.tab_safety = { [TAB]: { state: "user", mode: null, sticky: [], masked: [] } };

  const refused = await send(env, "user");
  assert.equal(refused.ok, false);
  assert.deepEqual(refused.error, USER_HAS_CONTROL);
  noDebugger(env, "no attach and no command");
});

test("C2 the call log entries of eval_js have the tool eval_js and no action, the panel row shows eval_js with ok and with script_off, and no stored value holds the script", async (t) => {
  const env = await bootEval(t);
  const mark = '"lba-a9-mark" && document.title';

  assert.deepEqual((await send(env, "off", { script: mark })).error, SCRIPT_OFF);
  await turn(env, true);
  const ran = await send(env, "on", { script: mark });
  assert.equal(ran.ok, true, JSON.stringify(ran.error));
  await flush();

  const ring = env.chrome.storage.session.data.call_ring.filter(({ tool }: any) => tool === "eval_js");
  assert.deepEqual(
    ring.map(({ tool, action, field, status, code }: any) => ({ tool, action, field, status, code })),
    [
      { tool: "eval_js", action: undefined, field: undefined, status: "error", code: "script_off" },
      { tool: "eval_js", action: undefined, field: undefined, status: "ok", code: null },
    ],
  );
  const panel = await openPanel(env);
  const rows = findAll(panel.body, "tr").map((row) => {
    const cells = findAll(row, "td");
    return [cells.find(({ className }) => className === "tool")?.textContent, cells.find(({ className }) => className === "status")?.textContent];
  });
  assert.deepEqual(rows, [
    ["eval_js", "ok"],
    ["eval_js", "script_off"],
  ]);
  assert.equal(JSON.stringify(env.chrome.storage.session.data).includes("lba-a9-mark"), false, "no session value");
  assert.equal(JSON.stringify(env.chrome.storage.local.data).includes("lba-a9-mark"), false, "no local value");
  assert.equal(textsOf(panel.body).join(" ").includes("lba-a9-mark"), false, "no panel text");
});

// --- Values (AM44, AM57)

test("the type undefined gives undefined, and null, a boolean, a number, an object, and a string give their JSON text", async (t) => {
  const env = await bootEval(t, { on: true });
  const cases: [unknown, string][] = [
    [{ result: { type: "undefined" } }, "undefined"],
    [{ result: { type: "object", subtype: "null", value: null } }, "null"],
    [{ result: { type: "boolean", value: true } }, "true"],
    [{ result: { type: "number", value: 42.5, description: "42.5" } }, "42.5"],
    [{ result: { type: "object", value: { a: [1, "b"], c: { d: null } } } }, '{"a":[1,"b"],"c":{"d":null}}'],
    [{ result: { type: "string", value: 'say "hi"\n' } }, '"say \\"hi\\"\\n"'],
  ];
  for (const [index, [reply, want]] of cases.entries()) {
    assert.equal(await scriptOf(env, `value-${index}`, reply), want, want);
  }
});

test("unserializableValue NaN, -0, and 12n give Chrome's text", async (t) => {
  const env = await bootEval(t, { on: true });
  const cases: [string, string][] = [
    ["number", "NaN"],
    ["number", "-0"],
    ["number", "-Infinity"],
    ["bigint", "12n"],
  ];
  for (const [type, value] of cases) {
    assert.equal(await scriptOf(env, `unserializable-${value}`, { result: { type, unserializableValue: value, description: value } }), value);
  }
});

test("exceptionDetails gives ok: true with exception.description, and its text when the exception has no description and no value (throw undefined)", async (t) => {
  const env = await bootEval(t, { on: true });
  const description = "Error: LBA-THROW-1\n    at <anonymous>:1:7";
  const thrown = {
    result: { type: "object", subtype: "error", className: "Error", description },
    exceptionDetails: { exceptionId: 1, text: "Uncaught", lineNumber: 0, columnNumber: 6, exception: { type: "object", subtype: "error", className: "Error", description } },
  };
  assert.equal(await scriptOf(env, "throw", thrown), description);

  const plain = {
    result: { type: "undefined" },
    exceptionDetails: { exceptionId: 2, text: "Uncaught", lineNumber: 0, columnNumber: 0, exception: { type: "undefined" } },
  };
  assert.equal(await scriptOf(env, "throw-plain", plain), "Uncaught");
});

// The RemoteObject of a thrown primitive (from general knowledge of the CDP RemoteObject, not verified
// live): a value, and for a number or a bigint also a description that restates it.
const PRIMITIVES: [string, string, object, string][] = [
  ['throw "boom"', "Uncaught", { type: "string", value: "boom" }, 'Uncaught "boom"'],
  ["throw 42", "Uncaught", { type: "number", value: 42, description: "42" }, "Uncaught 42"],
  ['Promise.reject("login failed")', "Uncaught (in promise)", { type: "string", value: "login failed" }, 'Uncaught (in promise) "login failed"'],
  ["throw NaN", "Uncaught", { type: "number", unserializableValue: "NaN", description: "NaN" }, "Uncaught NaN"],
  ["throw null", "Uncaught", { type: "object", subtype: "null", value: null }, "Uncaught null"],
];

test('a thrown primitive gives ok: true with the text of Chrome, one space, and its value: throw "boom" gives Uncaught "boom", throw 42 Uncaught 42, Promise.reject("login failed") Uncaught (in promise) "login failed", throw NaN Uncaught NaN, and throw null Uncaught null', async (t) => {
  const env = await bootEval(t, { on: true });
  for (const [index, [script, text, exception, want]] of PRIMITIVES.entries()) {
    const reply = { result: exception, exceptionDetails: { exceptionId: 1, text, lineNumber: 0, columnNumber: 0, exception } };
    assert.equal(await scriptOf(env, `primitive-${index}`, reply), want, script);
  }
});

test("page.script is cut at 20,000 code points: a string value of 30,000 characters gives 20,000, and a surrogate pair at the border stays whole", async (t) => {
  const env = await bootEval(t, { on: true });

  const long = await scriptOf(env, "long", { result: { type: "string", value: "a".repeat(30_000) } });
  assert.equal(long, `"${"a".repeat(19_999)}`);
  assert.equal(long.length, 20_000);

  // The JSON text is the quote, 19,998 a, the pair as the 20,000th code point, then b and a quote.
  const pair = await scriptOf(env, "pair", { result: { type: "string", value: `${"a".repeat(19_998)}😀b` } });
  assert.equal(pair, `"${"a".repeat(19_998)}😀`);
  assert.equal([...pair].length, 20_000);

  // One more a pushes the pair past the border: it goes whole, and no half stays.
  const past = await scriptOf(env, "past", { result: { type: "string", value: `${"a".repeat(19_999)}😀b` } });
  assert.equal(past, `"${"a".repeat(19_999)}`);
});

test("a by-value refusal (Object reference chain is too long; Object couldn't be returned by value, as -32000 JSON) gives ok: true and The value is not JSON. Return JSON.stringify of a part of it.", async (t) => {
  const env = await bootEval(t, { on: true });
  for (const text of ["Object reference chain is too long", "Object couldn't be returned by value"]) {
    const reply = () => Promise.reject(chromeFailure(text, "json"));
    assert.equal(await scriptOf(env, text, reply), NOT_JSON, text);
  }
  assert.deepEqual(evaluates(env), [EVALUATE, EVALUATE]);
});

// --- The time limit (#527, AM44)

// A Runtime.evaluate that Chrome refuses with -32603 `ms` after the send, on the fake clock.
function internalAt(env: Env, ms: number) {
  env.chrome.debugger.results.set(EVALUATE, () => new Promise((_, reject) => setTimeout(() => reject(INTERNAL()), ms)));
}

for (const ms of [TIMEOUT_MS, 10_007]) {
  test(`#527 a -32603 Internal error at ${ms} ms after the send gives ok: true and The script did not end in 10 seconds., with Runtime.evaluate on the list`, async (t) => {
    const env = await bootEval(t, { clock: true, on: true });
    internalAt(env, ms);

    await deliver(env, "loop", { script: "while (true) {}" });
    await tick(env, ms - 1);
    assert.equal(answered(env, "loop"), false, "no answer before the reply");
    await tick(env, 1);
    assert.ok(ms < TIMER_MS, "before the timer of the handler");

    const loop = responseTo(env.port, "loop");
    assert.equal(loop.ok, true, JSON.stringify(loop.error));
    assert.deepEqual(loop.result, { tab_id: TAB, page: { ...PAGE, script: NO_END }, result: {} });
    validateResult("eval_js", loop.result);
    assert.deepEqual(loop.cdp, [...FIRST_ATTACH, EVALUATE]);
  });
}

for (const ms of [5_000, 9_999]) {
  test(`#527 a -32603 at ${ms} ms gives cdp_error with the message Chrome refused Runtime.evaluate with an internal error., RETRY_FIX, and the source builtin`, async (t) => {
    const env = await bootEval(t, { clock: true, on: true });
    internalAt(env, ms);

    await deliver(env, "early", { script: "while (true) {}" });
    await tick(env, ms);

    const early = responseTo(env.port, "early");
    assert.equal(early.ok, false);
    assert.deepEqual(early.error, { code: "cdp_error", message: EVALUATE_INTERNAL, fix: env.mods.dispatch.RETRY_FIX, source: "builtin" });
    assert.deepEqual(early.cdp, [...FIRST_ATTACH, EVALUATE]);
  });
}

test("a promise with no reply gives The script did not end in 10 seconds. at 10,500 ms and not at 10,499 ms, as ok: true and not timeout, and the late reply changes nothing", async (t) => {
  const env = await bootEval(t, { clock: true, on: true });
  const held = Promise.withResolvers<unknown>();
  env.chrome.debugger.results.set(EVALUATE, () => held.promise);

  await deliver(env, "held", { script: "new Promise(() => {})" });
  await tick(env, TIMER_MS - 1);
  assert.equal(answered(env, "held"), false, "not at 10,499 ms");
  await tick(env, 1);

  const ended = responseTo(env.port, "held");
  assert.equal(ended.ok, true, JSON.stringify(ended.error));
  assert.deepEqual(ended.result, { tab_id: TAB, page: { ...PAGE, script: NO_END }, result: {} });

  held.resolve({ result: { type: "string", value: "late" } });
  await flush();
  await tick(env, CALL_LIMIT_MS);
  responseTo(env.port, "held"); // Still exactly one response.
});

test("scriptWaitMs is 10,500 with 30,000 ms left, 10,000 with 11,000 left, and 0 with 1,000 left", () => {
  assert.equal(scriptWaitMs(CALL_LIMIT_MS), TIMER_MS);
  assert.equal(scriptWaitMs(11_000), 10_000);
  assert.equal(scriptWaitMs(1_000), 0);
});

// 1,000 ms left gives a wait of 0, and 500 ms left a wait under 0.
for (const left of [1_000, 500]) {
  test(`with ${left} ms of the call left after a held attach, eval_js sends no Runtime.evaluate and gets timeout with the attach commands`, async (t) => {
    const env = await bootEval(t, { clock: true, on: true });

    const gate = await heldAtAttach(env, "late");
    await tick(env, CALL_LIMIT_MS - left);
    const late = await released(env, "late", gate);

    assert.equal(late.ok, false);
    assert.deepEqual(late.error, { code: "timeout", message: "tool eval_js did not finish in 30 seconds", fix: env.mods.dispatch.TIMEOUT_FIX, source: "builtin" });
    assert.deepEqual(late.cdp, FIRST_ATTACH);
    assert.deepEqual(evaluates(env), [], "no Runtime.evaluate");
  });
}

// --- Secrets (AM44, AM80)

// The entry of a tab whose document got a type_secret, with no masked node left (#544).
const SECRET_IN_PAGE = { state: "agent", mode: null, sticky: [], masked: [], secret_typed: true, secret_in_page: true };

const MASKS: [string, object][] = [
  ["a masked node on the tab", { state: "agent", mode: null, sticky: [], masked: [{ node: 30 }] }],
  ["after a history move of a tab that got a type_secret (R7 (4))", { state: "agent", mode: null, sticky: [], masked: [], secret_typed: true, history_move: true }],
  ["after a type_secret in this document, also with no masked node (#544)", SECRET_IN_PAGE],
];

for (const [name, entry] of MASKS) {
  test(`${name} gives secret_visible with the fix A page script works again after the page changes., and no attach and no Runtime.evaluate`, async (t) => {
    const env = await bootEval(t, { on: true });
    env.chrome.storage.session.data.tab_safety = { [TAB]: entry };

    const refused = await send(env, "secret");
    assert.equal(refused.ok, false);
    assert.deepEqual(refused.error, SECRET_VISIBLE);
    noDebugger(env, "no attach and no command");
  });
}

test("#544 a history move of a tab that got a type_secret, while the attach of a call is held after the first check passed, gives secret_visible with the attach commands and no Runtime.evaluate", async (t) => {
  const env = await bootEval(t, { on: true });
  // A type_secret, then a commit that is no history move: no mask and no secret_in_page.
  env.chrome.storage.session.data.tab_safety = { [TAB]: { state: "agent", mode: null, sticky: [], masked: [], secret_typed: true } };

  const gate = await heldAtAttach(env, "late-move");
  env.chrome.fireCommitted(TAB, { qualifiers: ["forward_back"] });
  await flush();
  const late = await released(env, "late-move", gate);

  assert.equal(late.ok, false);
  assert.deepEqual(late.error, SECRET_VISIBLE);
  assert.deepEqual(late.cdp, FIRST_ATTACH);
  assert.deepEqual(evaluates(env), [], "no Runtime.evaluate");
});
