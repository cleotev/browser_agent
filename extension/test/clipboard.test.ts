// clipboard in the extension (#416; spec 17.5, clipboard and the chords, items 1 and 2; plan D31,
// D32, D36, AM64; #528), driven by the frames that reach the worker. A write runs in focus
// emulation on the fake debugger. A read asks the protected prompt clipboard_read first, and after
// an allow the fake offscreen document of fake_chrome.ts answers it (clipboard_read.ts). The unit
// tests of clipboard_read.ts are at the end. No test goes through test/fakeext or test/fakechrome
// (spec 10.1).

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  answered,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  FIRST_ATTACH,
  flush,
  NO_RECEIVER,
  openPromptPage,
  readFixture,
  request,
  responseTo,
  sayHello,
  type Sites,
  validateResult,
} from "./fake_chrome.ts";
import { textsOf } from "./fake_dom.ts";
import { answer, own, PROTECTED_DECLINED, promptOf, records, SITE } from "./prompt_kit.ts";

const TAB = 12; // The tab of the fixtures.
const URL = "http://127.0.0.1:8765/m4/clipboard.html";
const PAGE = { untrusted: true, url: URL, title: "LBA m4 clipboard" };
const FOCUS = "Emulation.setFocusEmulationEnabled";
const EVALUATE = "Runtime.evaluate";
const CLIP_TEXT = "lba-clip-test";
const DENIED = readFixture("response_error_clipboard_denied.json").error;
const USER_HAS_CONTROL = readFixture("response_error_user_has_control.json").error;
// The fields of the prompt of a read and of its grant, with no id.
const CLIP_GRANT = { kind: "protected", rules: ["clipboard_read"], source: "builtin", site: SITE };
// The steps of one read of clipboard_read.ts with no document left before it.
const ONE_READ = ["close", "create offscreen.html CLIPBOARD", "read", "close"];

// A worker with a tab of the client on m4/clipboard.html, a Runtime.evaluate that resolves, and a
// clipboard that holds CLIP_TEXT.
async function bootClipboard(t: TestContext, sites?: Sites) {
  const env = await bootWorker(t, { sites });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, URL);
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), title: PAGE.title });
  env.chrome.debugger.results.set(EVALUATE, { result: { type: "undefined" } });
  env.chrome.offscreen.reply = { ok: true, text: CLIP_TEXT };
  return env;
}

// The one response to the request.
async function send(env: Env, id: string, args: object) {
  env.port.deliver(request(id, "clipboard", { tab_id: TAB, ...args }));
  for (let pass = 0; pass < 20 && !answered(env, id); pass++) await flush();
  return responseTo(env.port, id);
}

// A read, the allow of its prompt, and the second send of the daemon with a new id.
async function readAllowed(env: Env, id: string) {
  const prompt = promptOf(await send(env, id, { op: "read" }));
  await answer(env, prompt.id, "allow");
  return send(env, `${id}-again`, { op: "read" });
}

const promptFields = ({ kind, rules, source, site }: any) => ({ kind, rules, source, site });

// No attach and no command went out. The worker start lists the targets, which is no command.
function noDebugger(env: Env, label: string) {
  assert.deepEqual(env.chrome.debugger.logged("attach"), [], label);
  assert.deepEqual(commands(env.chrome), [], label);
}

// --- Chain

test("Chain #416 a write with only {tab_id, op, text} sends the focus on, Runtime.evaluate with navigator.clipboard.writeText of the JSON text and userGesture, awaitPromise, and returnByValue, and the focus off, opens no prompt, and answers {tab_id, page, result: {ok: true}}", async (t) => {
  const env = await bootClipboard(t);
  const text = 'a"b\\c\n☃';

  const written = await send(env, "write", { op: "write", text });

  assert.equal(written.ok, true, JSON.stringify(written.error));
  assert.deepEqual(written.result, { tab_id: TAB, page: PAGE, result: { ok: true } });
  validateResult("clipboard", written.result);
  const sent = [...FIRST_ATTACH, FOCUS, EVALUATE, FOCUS];
  assert.deepEqual(commands(env.chrome), sent);
  assert.deepEqual(written.cdp, sent);
  assert.deepEqual(env.chrome.debugger.logged("sendCommand").slice(FIRST_ATTACH.length).map(({ params }) => params), [
    { enabled: true },
    { expression: `navigator.clipboard.writeText(${JSON.stringify(text)})`, awaitPromise: true, userGesture: true, returnByValue: true },
    { enabled: false },
  ]);
  assert.deepEqual(records(env), [], "no prompt");
  assert.equal("grant" in written, false);
  assert.deepEqual(env.chrome.offscreen.log, [], "a write reads nothing");
});

test("Chain #416 a read with only {tab_id, op} asks one protected prompt clipboard_read with the part <tab>:clipboard_read and no CDP command, and after an allow page.clipboard is the text of the offscreen reply, with no CDP command and no attach", async (t) => {
  const env = await bootClipboard(t);

  const asked = await send(env, "read", { op: "read" });
  const prompt = promptOf(asked);
  assert.deepEqual(promptFields(prompt), CLIP_GRANT);
  const [record] = records(env);
  assert.equal(record.key, `protected:${TAB}:clipboard_read`);
  assert.deepEqual(record.show, { action: "clipboard_read" });
  assert.deepEqual(env.chrome.offscreen.log, [], "no read before the answer");
  noDebugger(env, "no attach and no command before the answer");

  await answer(env, prompt.id, "allow");
  const read = await send(env, "read-again", { op: "read" });

  assert.equal(read.ok, true, JSON.stringify(read.error));
  assert.deepEqual(read.result, { tab_id: TAB, page: { ...PAGE, clipboard: CLIP_TEXT }, result: { ok: true } });
  validateResult("clipboard", read.result);
  assert.deepEqual(read.grant, CLIP_GRANT);
  assert.deepEqual(read.cdp, []);
  assert.deepEqual(env.chrome.offscreen.log, ONE_READ);
  assert.equal(env.chrome.offscreen.open, false);
  noDebugger(env, "no attach and no command");
});

// --- Boundary

test("a read cuts page.clipboard at 20,000 code points: 20,000 stays whole, 20,001 loses the last one, and a surrogate pair at the border is kept whole", async (t) => {
  const env = await bootClipboard(t);
  const cases = [
    ["a".repeat(20_000), "a".repeat(20_000)],
    ["a".repeat(19_999) + "😀" + "b", "a".repeat(19_999) + "😀"],
  ];
  for (const [index, [held, shown]] of cases.entries()) {
    env.chrome.offscreen.reply = { ok: true, text: held };
    const read = await readAllowed(env, `cut-${index}`);
    assert.equal(read.ok, true, JSON.stringify(read.error));
    assert.equal(read.result.page.clipboard, shown, `case ${index}`);
    validateResult("clipboard", read.result);
  }
});

// --- Errors (spec 10.1, rule 7: a fake that always answers passes while Chrome can refuse)

test("a write whose Runtime.evaluate reply has exceptionDetails (NotAllowedError) gives clipboard_denied with the texts of spec 17.5, and the focus off still goes out", async (t) => {
  const env = await bootClipboard(t);
  // The form of a rejected promise under awaitPromise; the texts are from general knowledge.
  env.chrome.debugger.results.set(EVALUATE, {
    result: { type: "object", subtype: "error", className: "DOMException", description: "NotAllowedError: Write permission denied." },
    exceptionDetails: { exceptionId: 1, text: "Uncaught (in promise)", lineNumber: 0, columnNumber: 0 },
  });

  const denied = await send(env, "denied", { op: "write", text: CLIP_TEXT });

  assert.equal(denied.ok, false);
  assert.deepEqual(denied.error, DENIED);
  assert.deepEqual(commands(env.chrome), [...FIRST_ATTACH, FOCUS, EVALUATE, FOCUS]);
  assert.deepEqual(env.chrome.debugger.log.at(-1)?.params, { enabled: false }, "the focus off");
  assert.deepEqual(denied.cdp, [...FIRST_ATTACH, FOCUS, EVALUATE, FOCUS]);
});

test("a read whose offscreen reply has ok false gives clipboard_denied, and the offscreen document closes", async (t) => {
  const env = await bootClipboard(t);
  env.chrome.offscreen.reply = { ok: false, text: "" }; // The control run of INV J11.

  const denied = await readAllowed(env, "denied");

  assert.equal(denied.ok, false);
  assert.deepEqual(denied.error, DENIED);
  assert.equal("page" in denied, false);
  assert.deepEqual(env.chrome.offscreen.log, ONE_READ);
  assert.equal(env.chrome.offscreen.open, false);
});

const REJECTS: [string, string, (env: Env) => void][] = [
  ["create", "Only a single offscreen document may be created.", (env) =>
    env.chrome.offscreen.failNext("createDocument", "Only a single offscreen document may be created.")],
  ["send", NO_RECEIVER, (env) => {
    env.chrome.offscreen.reply = () => {
      throw new Error(NO_RECEIVER);
    };
  }],
];

for (const [step, message, fail] of REJECTS) {
  test(`a read whose offscreen ${step} fails gives cdp_error with the message of Chrome and the fix to call again, not clipboard_denied, and no document is left`, async (t) => {
    const env = await bootClipboard(t);
    fail(env);

    const failed = await readAllowed(env, "failed");

    assert.equal(failed.ok, false);
    assert.deepEqual(failed.error, { code: "cdp_error", message, fix: env.mods.dispatch.RETRY_FIX, source: "builtin" });
    assert.equal(env.chrome.offscreen.open, false);
    assert.equal(env.chrome.offscreen.log.at(-1), "close");
  });
}

// --- Prompt, decline, order, state

test("a decline gives protected_action_declined with the source builtin, keeps no declined target, and runs no read; the same read within 120 s gets the kept decline with no new prompt", async (t) => {
  const env = await bootClipboard(t);
  const prompt = promptOf(await send(env, "read", { op: "read" }));

  await answer(env, prompt.id, "decline");
  const declined = await send(env, "read-again", { op: "read" });
  assert.equal(declined.ok, false);
  assert.deepEqual(declined.error, PROTECTED_DECLINED);
  assert.deepEqual(declined.grant, CLIP_GRANT);
  assert.equal(env.chrome.storage.session.data.declined_targets, undefined, "no declined target");

  const kept = await send(env, "read-kept", { op: "read" });
  assert.deepEqual(kept.error, PROTECTED_DECLINED);
  assert.deepEqual(records(env), [], "no new prompt");
  assert.deepEqual(env.chrome.offscreen.log, [], "no read");
  noDebugger(env, "no attach and no command");
});

test("on a site with no saved answer the site prompt comes first, then the clipboard prompt, and after both allows the read runs once", async (t) => {
  const env = await bootClipboard(t, {});

  const site = promptOf(await send(env, "read", { op: "read" }));
  assert.deepEqual(promptFields(site), { kind: "site", rules: ["site"], source: "builtin", site: SITE });
  await answer(env, site.id, "allow", { choice: "once" });
  const clip = promptOf(await send(env, "read-2", { op: "read" }));
  assert.deepEqual(promptFields(clip), CLIP_GRANT);
  assert.deepEqual(env.chrome.offscreen.log, [], "no read before the second answer");
  await answer(env, clip.id, "allow");

  const read = await send(env, "read-3", { op: "read" });
  assert.equal(read.ok, true, JSON.stringify(read.error));
  assert.equal(read.result.page.clipboard, CLIP_TEXT);
  assert.deepEqual(env.chrome.offscreen.log, ONE_READ, "one read");
});

test("a tab in state user gives user_has_control for write and for read, with no prompt, no CDP command, and no read", async (t) => {
  const env = await bootClipboard(t);
  env.chrome.storage.session.data.tab_safety = { [TAB]: { state: "user", mode: null, sticky: [], masked: [] } };

  for (const args of [{ op: "write", text: CLIP_TEXT }, { op: "read" }]) {
    const refused = await send(env, args.op, args);
    assert.equal(refused.ok, false, args.op);
    assert.deepEqual(refused.error, USER_HAS_CONTROL, args.op);
  }
  assert.deepEqual(records(env), [], "no prompt");
  noDebugger(env, "no attach and no command");
  assert.deepEqual(env.chrome.offscreen.log, [], "no read");
});

// --- Prompt window (Q6; spec 10.1, rule 7: the copy is new UI text)

test("the prompt window of a read draws the Q6 text and reason, and no line holds the text of the clipboard", async (t) => {
  const env = await bootClipboard(t);
  const marker = "lba-clip-marker-q6";
  env.chrome.offscreen.reply = { ok: true, text: marker };
  promptOf(await send(env, "read", { op: "read" }));

  const page = await openPromptPage(env);
  const texts = textsOf(page.doc.body);

  assert.deepEqual(texts.slice(1), [
    "hermes wants to read the clipboard on 127.0.0.1:8765.",
    "/path/to/claude",
    "The clipboard can hold data from outside the browser.",
    "Source: built-in rule",
    "Allow",
    "Decline",
  ]);
  assert.equal(texts.some((line) => line.includes(marker)), false);
});

// --- Call log (plan 8.2, C2)

test("the call ring has clipboard write and clipboard read with the site 127.0.0.1:8765, and no stored key holds the text of the write or of the clipboard", async (t) => {
  const env = await bootClipboard(t);
  const written = "lba-clip-ring-write";
  const held = "lba-clip-ring-read";
  env.chrome.offscreen.reply = { ok: true, text: held };

  assert.equal((await send(env, "write", { op: "write", text: written })).ok, true);
  assert.equal((await readAllowed(env, "read")).result.page.clipboard, held);
  await flush();

  const ring = env.chrome.storage.session.data.call_ring.filter((entry: any) => entry.tool === "clipboard");
  assert.deepEqual(ring.map(({ id, action, site, status }: any) => ({ id, action, site, status })), [
    { id: "write", action: "write", site: SITE, status: "ok" },
    { id: "read-again", action: "read", site: SITE, status: "ok" },
  ]);
  const stored = JSON.stringify([env.chrome.storage.session.data, env.chrome.storage.local.data]);
  assert.equal(stored.includes(written), false, "the text of the write");
  assert.equal(stored.includes(held), false, "the text of the clipboard");
});

// --- clipboard_read.ts (spec 10.1, rule 7: the serialization of the one offscreen document, the
// leftover close, the shape check, and the close after a failed create or send; a scratch Chrome
// cannot make a create fail on demand)

test("readClipboard closes a leftover document, creates offscreen.html with the reason CLIPBOARD and a justification, sends one read, and closes the document, in that order", async (t) => {
  const env = await bootWorker(t);
  const { offscreen } = env.chrome;
  offscreen.open = true; // A stopped worker left it.
  offscreen.reply = { ok: true, text: CLIP_TEXT };

  assert.deepEqual(await env.mods.clipboardRead.readClipboard(), { ok: true, text: CLIP_TEXT });
  assert.deepEqual(offscreen.log, ONE_READ);
  assert.equal(offscreen.justification, "Read the clipboard once after the person allows it.");
  assert.equal(offscreen.open, false);
});

test("two reads at once take turns: the second create comes after the first close, and each gets its own reply", async (t) => {
  const env = await bootWorker(t);
  const { offscreen } = env.chrome;
  let count = 0;
  offscreen.reply = () => ({ ok: true, text: `t${++count}` });

  const { readClipboard } = env.mods.clipboardRead;
  const [one, two] = await Promise.all([readClipboard(), readClipboard()]);

  assert.deepEqual([one, two], [{ ok: true, text: "t1" }, { ok: true, text: "t2" }]);
  assert.deepEqual(offscreen.log, [...ONE_READ, ...ONE_READ]);
  assert.equal(offscreen.open, false);
});

test("a reply of another shape gives ok false and an empty text", async (t) => {
  const env = await bootWorker(t);
  for (const reply of [undefined, null, { ok: "yes", text: "" }, { ok: true }, "x"]) {
    env.chrome.offscreen.reply = reply;
    assert.deepEqual(await env.mods.clipboardRead.readClipboard(), { ok: false, text: "" }, JSON.stringify(reply));
    assert.equal(env.chrome.offscreen.open, false);
  }
});

test("a failed create or a failed send rejects the read, closes the document, and the next read runs", async (t) => {
  const env = await bootWorker(t);
  const { offscreen } = env.chrome;
  const { readClipboard } = env.mods.clipboardRead;

  offscreen.failNext("createDocument", "create failed");
  await assert.rejects(readClipboard(), new Error("create failed"));
  assert.equal(offscreen.open, false);

  offscreen.reply = () => {
    throw new Error(NO_RECEIVER);
  };
  await assert.rejects(readClipboard(), new Error(NO_RECEIVER));
  assert.equal(offscreen.open, false, "the document of the failed send closed");

  offscreen.reply = { ok: true, text: "after" };
  offscreen.log.length = 0;
  assert.deepEqual(await readClipboard(), { ok: true, text: "after" });
  assert.deepEqual(offscreen.log, ONE_READ);
});
