// console_read in the extension (#405; spec 17.5, console_read; plan D12, D14, D19, AM8, AM32, AM37,
// AM41), driven by the frames and the CDP events that reach the worker. The fake answers each enable
// after it emitted the replay of that session in the turn of the command, as Chrome does (INV J1). A
// stub act links the tab, as in network_read.test.ts. FORBIDDEN_METHODS of fake_chrome.ts lists
// Runtime.enable, and only console_read may send it (spec 18.1, rule 1; D19), so each test that sends
// it takes the count and clears it. Each expected value is literal, so a dropped value fails. No test
// goes through test/fakeext or test/fakechrome (spec 10.1).
//
// The reasons for the tests past the Chain test (spec 10.1, rule 7), by section:
// - "The entries": the fake gives each event form on demand (each console type, an exception with no
//   description, the Log sources, a text over 500 code points, a url over 2,000, a data: url), which
//   the test page gives only in part.
// - "The sessions": a frame session that ends during the call, or that attaches during the top pass,
//   needs a timing that a scratch Chrome does not give on demand.
// - "The retry unlink" (#574): a stale link, where Chrome says "not attached" to the first enable, is a
//   condition that a scratch Chrome cannot give on demand (as the #404 test of cdp.test.ts).
// - "The bound": no gate row can drive a call to its limit or make Chrome hold an enable (the reason
//   of #404). The late off after the answer is the D14 safety net that the extension unit test proves
//   (spec 17.5, Rules for each P1 tool, item 9).
// - "The checks": D12 for this tool.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  answered,
  AUTO_ATTACH,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  FIRST_ATTACH,
  flush,
  request,
  responseTo,
  sayHello,
  SESSION_GONE_TEXT,
  type Sites,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { own } from "./prompt_kit.ts";
import { chromeFailure } from "./support.ts";

const TAB = 12;
const ORIGIN = "http://127.0.0.1:8765";
const URL = `${ORIGIN}/m4/console.html`;
const TITLE = "LBA m4 console";
const PAGE = { untrusted: true, url: URL, title: TITLE };
const FRAME_URL = "http://localhost:8765/m4/console-frame.html";
const RUNTIME_ENABLE = "Runtime.enable";
const LOG_ENABLE = "Log.enable";
// The four commands of each session, in the order of spec 17.5, console_read, item 2.
const PAIRS = ["Runtime.enable", "Runtime.disable", "Log.enable", "Log.disable"];
const FOCUS = "DOM.focus";
const CLICK = { action: "click", ref: "e1" };
const ACT_RESULT = { ok: true, page_changed: false, generation: 1 };
const CALL_LIMIT_MS = 30_000;
const TOP = "top"; // The key of the top session in a replay table.

type Event = [method: string, params: object];
type Target = { tabId: number; sessionId?: string };

// A string arg of a console call, as a RemoteObject.
const str = (value: string) => ({ type: "string", value });

// A Runtime.consoleAPICalled as Chrome gives it, with a stack frame of `url` when one is given.
function logged(type: string, args: object[], timestamp: number, url?: string): Event {
  const stack = url === undefined ? {} : { stackTrace: { callFrames: [{ functionName: "", scriptId: "3", url, lineNumber: 30, columnNumber: 16 }] } };
  return ["Runtime.consoleAPICalled", { type, args, executionContextId: 1, timestamp, ...stack }];
}

// A Runtime.exceptionThrown, with `exception` when one is given.
function thrown(timestamp: number, exception?: object, url = URL, exceptionId = 1): Event {
  const details = { exceptionId, text: "Uncaught", lineNumber: 45, columnNumber: 43, scriptId: "3", url, executionContextId: 1 };
  return ["Runtime.exceptionThrown", { timestamp, exceptionDetails: exception === undefined ? details : { ...details, exception } }];
}

// A Runtime.exceptionRevoked of the exception `exceptionId`, as for a rejected promise that the page
// handled later.
const revoked = (exceptionId: number): Event => ["Runtime.exceptionRevoked", { reason: "Handler added to rejected promise", exceptionId }];

// A Log.entryAdded, with `url` when one is given.
function added(source: string, level: string, text: string, timestamp: number, url?: string): Event {
  return ["Log.entryAdded", { entry: { source, level, text, timestamp, ...(url === undefined ? {} : { url }) } }];
}

// The messages of m4/console.html and of its frame (INV J1, J5).
const THROW = "Error: lba-console-throw\n    at http://127.0.0.1:8765/m4/console.html:46:44";
const MISSING = "Failed to load resource: the server responded with a status of 404 (Not Found)";
const FAVICON = `${ORIGIN}/favicon.ico`;
const LOAD_ERROR = logged("error", [str("lba-console-load-error")], 1_000.5, URL);
const INFO = logged("log", [str("lba-console-info")], 1_000.7, URL);
const EXCEPTION = thrown(1_003, { type: "object", subtype: "error", className: "Error", description: THROW });
const NOT_FOUND = added("network", "error", MISSING, 1_004, FAVICON);
const FRAME_ERROR = logged("error", [str("lba-console-frame-error")], 1_001, FRAME_URL);
const LOAD_ENTRY = { level: "error", source: "console", text: "lba-console-load-error", url: URL };
const FRAME_ENTRY = { level: "error", source: "console", text: "lba-console-frame-error", url: FRAME_URL };
const EXCEPTION_ENTRY = { level: "error", source: "exception", text: THROW, url: URL };
const NOT_FOUND_ENTRY = { level: "error", source: "network", text: MISSING, url: FAVICON };

// The stub act: one command, then the answer of a handler with its own cdp list.
function stubAct(env: Env) {
  env.mods.dispatch.registerTool("act", (call: any) =>
    env.mods.cdp.withCall(call, async (session: any) => {
      await session.send(call.args.tab_id, FOCUS);
      return { tab_id: call.args.tab_id, page: PAGE, result: ACT_RESULT };
    }),
  );
}

// A worker with the stub act and a tab of the client on m4/console.html, with its title, that no
// call attached.
async function bootConsole(t: TestContext, { sites, clock }: { sites?: Sites; clock?: boolean } = {}) {
  const env = await bootWorker(t, { sites, clock });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, URL);
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), title: TITLE });
  stubAct(env);
  return env;
}

let sent = 0;

// The one response to the request, after the passes that it needs.
async function responseOf(env: Env, id: string) {
  for (let pass = 0; pass < 20 && !answered(env, id); pass++) await flush();
  return responseTo(env.port, id);
}

async function send(env: Env, tool: string, args: object = {}) {
  const id = `req-${++sent}`;
  env.port.deliver(request(id, tool, { tab_id: TAB, ...args }));
  return responseOf(env, id);
}

const read = (env: Env, args: object = {}) => send(env, "console_read", args);

// An act that links the tab, as a call before console_read.
async function link(env: Env) {
  const acted = await send(env, "act", CLICK);
  assert.equal(acted.ok, true, JSON.stringify(acted.error));
}

// A frame session of the tab, from another site.
async function frame(env: Env, sessionId: string, url = FRAME_URL) {
  env.chrome.debugger.attachFrame(TAB, sessionId, { url });
  await flush();
}

function emit(env: Env, [method, params]: Event, sessionId?: string, tabId = TAB) {
  env.chrome.debugger.emit(tabId, method, params, sessionId);
}

// The replay of each session (TOP, or a frame session id): the enable of Runtime emits the Runtime
// events of its session, and the enable of Log its Log events, in the turn of the command and before
// the reply {} (INV J1).
function replays(env: Env, events: Record<string, Event[]>) {
  for (const domain of ["Runtime", "Log"]) {
    env.chrome.debugger.results.set(`${domain}.enable`, (target: Target) => {
      for (const event of events[target.sessionId ?? TOP] ?? []) {
        if (event[0].startsWith(`${domain}.`)) emit(env, event, target.sessionId, target.tabId);
      }
      return {};
    });
  }
}

// The log entry of a command to the top session (no sessionId) or to a frame session.
function sentEntry(method: string, params?: object, sessionId?: string) {
  return { op: "sendCommand", tabId: TAB, ...(sessionId === undefined ? {} : { sessionId }), method, params };
}

// The four commands of a session in the log, with no params.
const pairsTo = (sessionId?: string) => PAIRS.map((method) => sentEntry(method, undefined, sessionId));

// The answer of a call with `console` and `dropped`.
function answer(entries: object[], dropped = 0) {
  return { tab_id: TAB, page: { ...PAGE, console: entries }, result: { dropped } };
}

// `count` Runtime.enable went out, which FORBIDDEN_METHODS collects, and the list starts again empty,
// so the check of bootWorker after the test passes.
function runtimeEnables(env: Env, count: number) {
  assert.deepEqual(env.chrome.debugger.forbidden, Array(count).fill(RUNTIME_ENABLE));
  env.chrome.debugger.forbidden.length = 0;
}

// The console of a call with each level, after a replay of the top session.
async function consoleOf(env: Env, top: Event[], args: object = { level: "all" }) {
  replays(env, { [TOP]: top });
  const response = await read(env, args);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  validateResult("console_read", response.result);
  return response.result.page.console;
}

// --- Chain

test("Chain #405: the request {tab_id, level: error, max: 20} on a tab with one frame session gets the load error, the frame error, the exception, and the 404 of the Log replay, oldest first across the sessions with their level, source, and url, no info line, and result {dropped: 0}; the cdp list is Runtime.enable, Runtime.disable, Log.enable, Log.disable for the top session and then for the frame session, neither enable stays in the on set of a session, and a second call sends both enables again and gets the replay again", async (t) => {
  const env = await bootConsole(t);
  await link(env);
  await frame(env, "s1");
  replays(env, { [TOP]: [LOAD_ERROR, INFO, EXCEPTION, NOT_FOUND], s1: [FRAME_ERROR] });

  const response = await read(env, { level: "error", max: 20 });
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result, answer([LOAD_ENTRY, FRAME_ENTRY, EXCEPTION_ENTRY, NOT_FOUND_ENTRY]));
  validateResult("console_read", response.result);
  assert.deepEqual(response.cdp, [...PAIRS, ...PAIRS]);
  assert.deepEqual(env.chrome.debugger.sentTo(undefined), [
    sentEntry("Page.enable"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH),
    sentEntry(FOCUS),
    ...pairsTo(),
  ]);
  assert.deepEqual(env.chrome.debugger.sentTo("s1"), [
    sentEntry("Page.enable", undefined, "s1"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH, "s1"),
    ...pairsTo("s1"),
  ]);
  for (const sessionId of [undefined, "s1"]) {
    const on = env.mods.tabState.enabledIn(TAB, sessionId);
    assert.deepEqual([on.has(RUNTIME_ENABLE), on.has(LOG_ENABLE)], [false, false], `${sessionId ?? TOP}: no enable stays on`);
  }

  const again = await read(env, { level: "error", max: 20 });
  assert.equal(again.ok, true, JSON.stringify(again.error));
  assert.deepEqual(again.result, answer([LOAD_ENTRY, FRAME_ENTRY, EXCEPTION_ENTRY, NOT_FOUND_ENTRY]));
  assert.deepEqual(again.cdp, [...PAIRS, ...PAIRS]);
  assert.deepEqual(env.chrome.debugger.sentTo("s1").slice(2), [...pairsTo("s1"), ...pairsTo("s1")]);
  runtimeEnables(env, 4);
});

// --- The hook (cdp.ts)

test("onConsoleEvent gives each console event of a linked tab to the hook, with the state of its link and the frame session, until its remover runs; a Network event, an event of a session that the tab does not have, and an event of a tab with no link never reach it", async (t) => {
  const env = await bootConsole(t);
  await link(env);
  await frame(env, "s1");
  const got: any[] = [];
  const remove = env.mods.cdp.onConsoleEvent((event: any) => {
    got.push(event);
  });
  const fire = () => {
    emit(env, LOAD_ERROR);
    emit(env, EXCEPTION, "s1");
    emit(env, revoked(1), "s1");
    emit(env, NOT_FOUND);
    emit(env, ["Network.requestWillBeSent", { requestId: "r1" }]);
    emit(env, LOAD_ERROR, "s9");
    emit(env, LOAD_ERROR, undefined, 13);
  };

  fire();
  assert.deepEqual(
    got.map(({ tabId, method, params, sessionId }) => [tabId, method, params, sessionId]),
    [
      [TAB, LOAD_ERROR[0], LOAD_ERROR[1], undefined],
      [TAB, EXCEPTION[0], EXCEPTION[1], "s1"],
      [TAB, "Runtime.exceptionRevoked", revoked(1)[1], "s1"],
      [TAB, NOT_FOUND[0], NOT_FOUND[1], undefined],
    ],
  );
  assert.ok(got.every(({ state }) => state === env.mods.tabState.stateOf(TAB)), "the state of the link");

  remove();
  fire();
  assert.equal(got.length, 4, "no event after the remover");
});

// --- The entries (D19, AM8, AM41, AM46). Rule 7: see the file header.

test("D19 AM8 consoleAPICalled: error and assert give error, warning gives warning, and log, info, debug, table, and trace give info; the text joins the args with one space, each its value (a string as it is, another value as JSON), else its description, else its type; the url is the first stack frame, and no stack frame leaves out the key", async (t) => {
  const env = await bootConsole(t);
  const second = `${ORIGIN}/m4/second.js`;
  const twoFrames = ["Runtime.consoleAPICalled", {
    type: "trace",
    args: [str("t")],
    timestamp: 9,
    stackTrace: { callFrames: [{ functionName: "f", scriptId: "4", url: second, lineNumber: 1, columnNumber: 1 }, { functionName: "", scriptId: "3", url: URL, lineNumber: 2, columnNumber: 2 }] },
  }] as Event;

  const entries = await consoleOf(env, [
    logged("error", [str("e"), { type: "number", value: 42, description: "42" }], 1, URL),
    logged("assert", [str("console.assert")], 2, URL),
    logged("warning", [str("w")], 3, URL),
    logged("log", [{ type: "object", subtype: "null", value: null }, { type: "boolean", value: true }], 4, URL),
    logged("info", [{ type: "object", className: "Object", description: "Object", objectId: "1" }], 5),
    logged("debug", [{ type: "undefined" }], 6, URL),
    logged("table", [{ type: "object", value: { a: [1, "b"] } }, { type: "bigint", unserializableValue: "12n", description: "12n" }], 7, URL),
    logged("log", [str("two"), str(""), str("words")], 8, URL),
    twoFrames,
  ]);

  assert.deepEqual(entries, [
    { level: "error", source: "console", text: "e 42", url: URL },
    { level: "error", source: "console", text: "console.assert", url: URL },
    { level: "warning", source: "console", text: "w", url: URL },
    { level: "info", source: "console", text: "null true", url: URL },
    { level: "info", source: "console", text: "Object" },
    { level: "info", source: "console", text: "undefined", url: URL },
    { level: "info", source: "console", text: '{"a":[1,"b"]} 12n', url: URL },
    { level: "info", source: "console", text: "two  words", url: URL },
    { level: "info", source: "console", text: "t", url: second },
  ]);
  runtimeEnables(env, 1);
});

test("D19 exceptionThrown gives error and exception with the description of the exception, else the text of exceptionDetails, and its url, and an exceptionRevoked takes back the exception of its id; Log.entryAdded gives error, warning, or info (for verbose and info), and network, or other (for javascript, violation, and other), with its text and url", async (t) => {
  const env = await bootConsole(t);

  const entries = await consoleOf(env, [
    EXCEPTION,
    thrown(2, { type: "string", value: "boom" }), // A thrown primitive has no description.
    thrown(3, undefined, ""),
    thrown(3.5, { type: "object", description: "Error: lba-handled" }, URL, 9),
    revoked(9), // Takes back the exception 9 only.
    revoked(99), // No exception has this id.
    added("network", "error", MISSING, 4, FAVICON),
    added("javascript", "warning", "lba-log-warning", 5, URL),
    added("violation", "verbose", "lba-log-verbose", 6),
    added("other", "info", "lba-log-info", 7, URL),
  ]);

  assert.deepEqual(entries, [
    { level: "error", source: "exception", text: "Uncaught", url: URL },
    { level: "error", source: "exception", text: "Uncaught" },
    { level: "error", source: "network", text: MISSING, url: FAVICON },
    { level: "warning", source: "other", text: "lba-log-warning", url: URL },
    { level: "info", source: "other", text: "lba-log-verbose" },
    { level: "info", source: "other", text: "lba-log-info", url: URL },
    { level: "error", source: "exception", text: THROW, url: URL },
  ]);
  runtimeEnables(env, 1);
});

test("D19 level error keeps the error entries only, warning keeps error and warning, and all keeps each entry, each with dropped 0", async (t) => {
  const env = await bootConsole(t);
  const top = [logged("error", [str("lba-e")], 1, URL), logged("warning", [str("lba-w")], 2, URL), logged("log", [str("lba-i")], 3, URL), added("network", "warning", "lba-net-w", 4)];
  const error = { level: "error", source: "console", text: "lba-e", url: URL };
  const warning = { level: "warning", source: "console", text: "lba-w", url: URL };
  const info = { level: "info", source: "console", text: "lba-i", url: URL };
  const network = { level: "warning", source: "network", text: "lba-net-w" };
  replays(env, { [TOP]: top });

  const errors = await read(env, { level: "error" });
  assert.deepEqual(errors.result, answer([error]));
  const warnings = await read(env, { level: "warning" });
  assert.deepEqual(warnings.result, answer([error, warning, network]));
  const all = await read(env, { level: "all" });
  assert.deepEqual(all.result, answer([error, warning, info, network]));
  runtimeEnables(env, 3);
});

test("AM41 with no level and no max a call keeps each level and the newest 20 of 25 entries, newest last, with dropped 5; max 1 with three entries keeps the newest with dropped 2", async (t) => {
  const env = await bootConsole(t);
  const types = ["error", "warning", "log"];
  const levels = ["error", "warning", "info"];
  // Newest first in the replay, so only the sort by timestamp gives the order.
  const top = Array.from({ length: 25 }, (_, i) => logged(types[(25 - i) % 3], [str(`lba-${25 - i}`)], 25 - i));
  const entry = (n: number) => ({ level: levels[n % 3], source: "console", text: `lba-${n}` });
  replays(env, { [TOP]: top });

  const bare = await read(env);
  assert.equal(bare.ok, true, JSON.stringify(bare.error));
  assert.deepEqual(bare.result, answer(Array.from({ length: 20 }, (_, i) => entry(i + 6)), 5));
  validateResult("console_read", bare.result);

  replays(env, { [TOP]: [logged("error", [str("lba-1")], 1), logged("log", [str("lba-2")], 2), logged("warning", [str("lba-3")], 3)] });
  const one = await read(env, { max: 1 });
  assert.deepEqual(one.result, answer([{ level: "warning", source: "console", text: "lba-3" }], 2));
  runtimeEnables(env, 2);
});

test("D19 AM46 a text of 600 code points comes back with 500, and a surrogate pair at the border stays whole or goes whole; a url of 3,000 characters is cut at 2,000, a data: url keeps data:text/plain, and an empty url leaves out the key", async (t) => {
  const env = await bootConsole(t);
  const longUrl = `${ORIGIN}/${"a".repeat(3_000)}`;

  const entries = await consoleOf(env, [
    logged("error", [str("x".repeat(600))], 1, URL),
    logged("error", [str(`${"a".repeat(499)}😀${"b".repeat(100)}`)], 2, URL),
    logged("error", [str(`${"a".repeat(500)}😀`)], 3, URL),
    logged("error", [str("lba-long-url")], 4, longUrl),
    thrown(5, { type: "object", description: "lba-data" }, "data:text/plain;base64,bGJhLWRhdGE="),
    added("network", "error", "lba-empty-url", 6, ""),
  ]);

  assert.deepEqual(entries, [
    { level: "error", source: "console", text: "x".repeat(500), url: URL },
    { level: "error", source: "console", text: `${"a".repeat(499)}😀`, url: URL },
    { level: "error", source: "console", text: "a".repeat(500), url: URL },
    { level: "error", source: "console", text: "lba-long-url", url: longUrl.slice(0, 2_000) },
    { level: "error", source: "exception", text: "lba-data", url: "data:text/plain" },
    { level: "error", source: "network", text: "lba-empty-url" },
  ]);
  runtimeEnables(env, 1);
});

test("no console event: page.console [] and dropped 0, with the four commands of each session", async (t) => {
  const env = await bootConsole(t);
  await link(env);
  await frame(env, "s1");

  const response = await read(env);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result, answer([]));
  validateResult("console_read", response.result);
  assert.deepEqual(response.cdp, [...PAIRS, ...PAIRS]);
  runtimeEnables(env, 2);
});

// --- The sessions (INV J5). Rule 7: see the file header.

test("INV J5 on a tab with no link the call attaches, and a frame session that attaches during the top pass gets its own pass after it", async (t) => {
  const env = await bootConsole(t);
  replays(env, { [TOP]: [LOAD_ERROR], s1: [FRAME_ERROR] });
  const replay = env.chrome.debugger.results.get(RUNTIME_ENABLE) as (target: Target) => object;
  env.chrome.debugger.results.set(RUNTIME_ENABLE, (target: Target) => {
    const reply = replay(target);
    // The frame attaches before the reply of the top enable.
    if (target.sessionId === undefined) env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
    return reply;
  });

  const response = await read(env);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result, answer([LOAD_ENTRY, FRAME_ENTRY]));
  assert.deepEqual(response.cdp, [
    ...FIRST_ATTACH,
    "Runtime.enable",
    ...FIRST_ATTACH, // The attach of the frame session.
    "Runtime.disable",
    "Log.enable",
    "Log.disable",
    ...PAIRS,
  ]);
  assert.deepEqual(env.chrome.debugger.sentTo("s1"), [
    sentEntry("Page.enable", undefined, "s1"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH, "s1"),
    ...pairsTo("s1"),
  ]);
  runtimeEnables(env, 2);
});

test("a frame session that ends under its Runtime.enable (-32001 Session with given id not found.) and one that ended before its pass give no error, and the next frame session still gets its pass", async (t) => {
  const env = await bootConsole(t);
  await link(env);
  for (const sessionId of ["s1", "s2", "s3"]) await frame(env, sessionId, `http://localhost:8765/m4/${sessionId}.html`);
  replays(env, { [TOP]: [LOAD_ERROR], s3: [logged("error", [str("lba-s3")], 1_002, "http://localhost:8765/m4/s3.html")] });
  const replay = env.chrome.debugger.results.get(RUNTIME_ENABLE) as (target: Target) => object;
  env.chrome.debugger.results.set(RUNTIME_ENABLE, (target: Target) => {
    if (target.sessionId !== "s1") return replay(target);
    // The frames of s1 and s2 go, and Chrome refuses the command of the gone session.
    env.chrome.debugger.detachFrame(TAB, "s1");
    env.chrome.debugger.detachFrame(TAB, "s2");
    throw chromeFailure(SESSION_GONE_TEXT, "json");
  });

  const response = await read(env);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result, answer([LOAD_ENTRY, { level: "error", source: "console", text: "lba-s3", url: "http://localhost:8765/m4/s3.html" }]));
  assert.deepEqual(response.cdp, [...PAIRS, "Runtime.enable", ...PAIRS]);
  assert.deepEqual(env.chrome.debugger.sentTo("s1").map(({ method }) => method), [...FIRST_ATTACH, "Runtime.enable"], "no disable to s1");
  assert.deepEqual(env.chrome.debugger.sentTo("s2").map(({ method }) => method), FIRST_ATTACH, "no command to s2");
  assert.deepEqual(env.chrome.debugger.sentTo("s3"), [
    sentEntry("Page.enable", undefined, "s3"),
    sentEntry("Target.setAutoAttach", AUTO_ATTACH, "s3"),
    ...pairsTo("s3"),
  ]);
  runtimeEnables(env, 3);
});

// --- The retry unlink (#574). Rule 7: see the file header.

test("#574 a Runtime.enable that gets Debugger is not attached retries on a new link and still sends Runtime.disable at the end of its pass, so Runtime is not left on with no holder; the next console_read sends Runtime.enable again and gets the replay", async (t) => {
  const env = await bootConsole(t);
  await link(env);
  replays(env, { [TOP]: [LOAD_ERROR, NOT_FOUND] });
  env.chrome.debugger.attached.delete(TAB); // The first Runtime.enable then gets "not attached".

  const response = await read(env);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result, answer([LOAD_ENTRY, NOT_FOUND_ENTRY]));
  assert.deepEqual(response.cdp, ["Runtime.enable", ...FIRST_ATTACH, "Runtime.disable", "Log.enable", "Log.disable"]);
  assert.deepEqual(env.chrome.debugger.loggedTabs("attach"), [TAB, TAB]);
  assert.deepEqual(env.chrome.debugger.sentTo(undefined).map(({ method }) => method), [
    ...FIRST_ATTACH,
    FOCUS,
    "Runtime.enable", // Chrome says not attached.
    ...FIRST_ATTACH,
    ...PAIRS,
  ]);
  assert.equal(env.mods.tabState.enabledIn(TAB).has(RUNTIME_ENABLE), false, "Runtime is not left on with no holder");

  const next = await read(env);
  assert.equal(next.ok, true, JSON.stringify(next.error));
  assert.deepEqual(next.result, answer([LOAD_ENTRY, NOT_FOUND_ENTRY]), "the Runtime replay comes again");
  assert.deepEqual(next.cdp, PAIRS);
  runtimeEnables(env, 3); // The refused one, the retry, and the next call.
});

// --- The bound (D14). Rule 7: see the file header.

test("#405 D14 a frame Runtime.enable that Chrome holds ends the wait at the time left of the call less 1 s, not the call: ok with the entries of the top session, the held enable last on the cdp list and no Log.enable to the frame; after the late reply the raw Runtime.disable goes to the frame session and is not on the list, and the next call sends both enables in each session again", async (t) => {
  const env = await bootConsole(t, { clock: true });
  await link(env);
  await frame(env, "s1");
  replays(env, { [TOP]: [LOAD_ERROR, NOT_FOUND], s1: [FRAME_ERROR] });
  const replay = env.chrome.debugger.results.get(RUNTIME_ENABLE) as (target: Target) => object;
  const held = Promise.withResolvers<object>();
  env.chrome.debugger.results.set(RUNTIME_ENABLE, (target: Target) => (target.sessionId === "s1" ? held.promise : replay(target)));

  env.port.deliver(request("held", "console_read", { tab_id: TAB }));
  await flush();
  await tick(env, CALL_LIMIT_MS - 1_001);
  assert.equal(answered(env, "held"), false, "no answer at 28,999 ms");
  await tick(env, 1);

  const bound = responseTo(env.port, "held");
  assert.equal(bound.ok, true, JSON.stringify(bound.error));
  assert.deepEqual(bound.result, answer([LOAD_ENTRY, NOT_FOUND_ENTRY]));
  validateResult("console_read", bound.result);
  assert.deepEqual(bound.cdp, [...PAIRS, "Runtime.enable"]);
  assert.deepEqual(env.chrome.debugger.sentTo("s1").map(({ method }) => method), [...FIRST_ATTACH, "Runtime.enable"], "no Log.enable to s1");

  // The late reply: the hook is gone, and the off goes through the raw path.
  emit(env, FRAME_ERROR, "s1");
  held.resolve({});
  await flush();
  assert.deepEqual(env.chrome.debugger.sentTo("s1").at(-1), sentEntry("Runtime.disable", undefined, "s1"));
  assert.deepEqual(env.chrome.debugger.sentTo("s1").map(({ method }) => method), [...FIRST_ATTACH, "Runtime.enable", "Runtime.disable"], "no Log.enable after the late reply");
  assert.equal(env.mods.tabState.enabledIn(TAB, "s1").has(RUNTIME_ENABLE), false);
  await tick(env, CALL_LIMIT_MS);
  const late = responseTo(env.port, "held"); // Still exactly one response.
  assert.deepEqual(late.cdp, [...PAIRS, "Runtime.enable"], "the late off is not on the list");

  env.chrome.debugger.results.set(RUNTIME_ENABLE, replay);
  const next = await read(env);
  assert.equal(next.ok, true, JSON.stringify(next.error));
  assert.deepEqual(next.result, answer([LOAD_ENTRY, FRAME_ENTRY, NOT_FOUND_ENTRY]));
  assert.deepEqual(next.cdp, [...PAIRS, ...PAIRS]);
  runtimeEnables(env, 4);
});

test("with 1 s or less left after the header read and the attach, console_read sends no enable and ends with timeout", async (t) => {
  const env = await bootConsole(t, { clock: true });
  const gate = Promise.withResolvers<void>();
  env.chrome.debugger.attachGate = gate.promise;
  env.port.deliver(request("late", "console_read", { tab_id: TAB }));
  await flush();
  assert.equal(env.chrome.debugger.logged("attach").length, 1, "held at the attach");
  assert.equal(answered(env, "late"), false, "no answer yet");

  await tick(env, CALL_LIMIT_MS - 1_000);
  gate.resolve();
  const late = await responseOf(env, "late");

  assert.equal(late.ok, false);
  assert.deepEqual(late.error, { code: "timeout", message: "tool console_read did not finish in 30 seconds", fix: env.mods.dispatch.TIMEOUT_FIX, source: "builtin" });
  assert.deepEqual(late.cdp, FIRST_ATTACH);
  assert.deepEqual(commands(env.chrome), FIRST_ATTACH, "no Runtime or Log command");
});

// --- The checks (D12). Rule 7: see the file header.

test("D12 a tab in state user runs console_read (no user_has_control)", async (t) => {
  const env = await bootConsole(t);
  env.chrome.storage.session.data.tab_safety = { [TAB]: { state: "user", mode: null, sticky: [], masked: [] } };
  replays(env, { [TOP]: [LOAD_ERROR] });

  const response = await read(env);
  assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(response.result, answer([LOAD_ENTRY]));
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, ...PAIRS]);
  runtimeEnables(env, 1);
});

test("D12 console_read on a site with no saved answer opens the site prompt with no handler and no command", async (t) => {
  const env = await bootConsole(t, { sites: {} });

  const asked = await read(env);
  assert.equal(asked.ok, false);
  assert.deepEqual([asked.prompt.kind, asked.prompt.site], ["site", "127.0.0.1:8765"]);
  assert.deepEqual(env.chrome.debugger.logged("attach"), [], "no attach");
  assert.deepEqual(commands(env.chrome), [], "no command");
});
