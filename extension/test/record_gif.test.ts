// record_gif in the extension (#415; spec 17.5, record_gif; plan D26 to D28, AM15, AM47, AM48,
// AM63), driven by the frames that reach the worker. A stub act sends one command and answers
// with its own copy of the cdp list, as every real handler does (withCall), so a test sees the
// copy that the end of a call makes. The layout metrics are those of screenshot.test.ts: a
// 1600 x 1000 CSS px view at dpr 2, so a frame of at most 800 px has the clip scale 0.25.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  answered,
  bootWorker,
  CLIENT,
  clientGone,
  commands,
  type Env,
  FIRST_ATTACH,
  flush,
  NOT_FOUND,
  openBlank,
  request,
  responseTo,
  restart,
  sayHello,
  type Sites,
  tabSets,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { OTHER_CLIENT, own } from "./prompt_kit.ts";

const TAB = 12;
const URL = "http://127.0.0.1:8765/m4/steps.html";
const PAGE = { untrusted: true, url: URL, title: "LBA m4 steps" };
const METRICS = "Page.getLayoutMetrics";
const CAPTURE = "Page.captureScreenshot";
const FOCUS = "DOM.focus";
const CLICK = { action: "click", ref: "e1" };
const ACT_RESULT = { ok: true, page_changed: false, generation: 1 };
const FRAME_PARAMS = { format: "jpeg", quality: 60, fromSurface: true, clip: { x: 0, y: 0, width: 1600, height: 1000, scale: 0.25 } };
const NOT_RECORDING = {
  code: "not_recording",
  message: "No recording is on for this tab.",
  fix: "Call record_gif with op start.",
  source: "builtin",
};

function metrics(width: number, height: number, dpr: number) {
  const zoom = { offsetX: 0, offsetY: 0, scale: 1, zoom: 1 };
  return {
    cssVisualViewport: { ...zoom, pageX: 0, pageY: 0, clientWidth: width, clientHeight: height },
    visualViewport: { ...zoom, pageX: 0, pageY: 0, clientWidth: width * dpr, clientHeight: height * dpr },
  };
}

// The stub act: one command, then, `waitMs` later, the answer of a handler with its own cdp list.
function stubAct(env: Env, waitMs = 0) {
  env.mods.dispatch.registerTool("act", (call: any) =>
    env.mods.cdp.withCall(call, async (session: any) => {
      await session.send(call.args.tab_id, FOCUS);
      if (waitMs > 0) await new Promise((resolve) => setTimeout(resolve, waitMs));
      return { tab_id: call.args.tab_id, page: PAGE, result: ACT_RESULT };
    }),
  );
}

// A worker with the stub act, a tab of the client on m4/steps.html, and the frame commands. The
// n-th capture gives "/9j/<n>". With `clock`, Date is on the fake clock too.
async function bootRecording(t: TestContext, sites?: Sites, clock = false) {
  const env = await bootWorker(t, { sites, clock });
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, URL);
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), title: PAGE.title });
  env.chrome.debugger.results.set(METRICS, metrics(1600, 1000, 2));
  let shots = 0;
  env.chrome.debugger.results.set(CAPTURE, () => ({ data: `/9j/${++shots}` }));
  stubAct(env);
  return env;
}

// The one response to the request, after the steps of the call and of its frame.
async function send(env: Env, id: string, tool: string, args: object = {}, client = CLIENT) {
  env.port.deliver(request(id, tool, { tab_id: TAB, ...args }, { client }));
  for (let pass = 0; pass < 20 && !answered(env, id); pass++) await flush();
  return responseTo(env.port, id);
}

// An act that attaches the tab, then record_gif start with its frame: the recording has 1 frame.
async function recording(env: Env) {
  assert.equal((await send(env, "attach", "act", CLICK)).ok, true);
  const started = await send(env, "start", "record_gif", { op: "start" });
  assert.equal(started.ok, true, JSON.stringify(started.error));
}

function captures(env: Env) {
  return env.chrome.debugger.logged("sendCommand").filter((entry) => entry.method === CAPTURE);
}

function recordingTabs(env: Env) {
  return env.chrome.storage.session.data.recording_tabs;
}

// A masked node on the tab (spec 17.4, Secrets, items 10 and 12), as a type_secret leaves it.
function mask(env: Env, tabId: number) {
  env.chrome.storage.session.data.tab_safety = { [tabId]: { state: "agent", mode: null, sticky: [], masked: [{ node: 30 }] } };
}

async function stopsWithNoRecording(env: Env, id: string, client = CLIENT) {
  const stopped = await send(env, id, "record_gif", { op: "stop" }, client);
  assert.equal(stopped.ok, false, id);
  assert.deepEqual(stopped.error, NOT_RECORDING, id);
}

// --- Chain

test("Chain #415: start, two act calls, and stop give 4 JPEG frames in step order, each act response lists the capture commands, and recording_tabs follows the count", async (t) => {
  const env = await bootRecording(t);
  const before = await send(env, "attach", "act", CLICK);
  assert.deepEqual(before.cdp, [...FIRST_ATTACH, FOCUS], "no recording: no capture");

  const started = await send(env, "start", "record_gif", { op: "start" });
  assert.equal(started.ok, true, JSON.stringify(started.error));
  assert.deepEqual(started.result, { tab_id: TAB, page: PAGE, result: { recording: true } });
  validateResult("record_gif", started.result);
  assert.deepEqual(started.cdp, [METRICS, CAPTURE]);
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 0 } });

  for (const id of ["one", "two"]) {
    const acted = await send(env, id, "act", CLICK);
    assert.deepEqual(acted.result, { tab_id: TAB, page: PAGE, result: ACT_RESULT }, `${id}: the answer of the handler`);
    assert.deepEqual(acted.cdp, [FOCUS, METRICS, CAPTURE], `${id}: the response lists the capture`);
  }
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 3, skipped: 0 } });

  const stopped = await send(env, "stop", "record_gif", { op: "stop" });
  assert.deepEqual(stopped.result, { tab_id: TAB, page: PAGE, result: { frames: ["/9j/1", "/9j/2", "/9j/3", "/9j/4"], skipped: 0 } });
  validateResult("record_gif", stopped.result);
  assert.deepEqual(stopped.cdp, [METRICS, CAPTURE]);
  assert.deepEqual(captures(env).map((entry) => entry.params), Array(4).fill(FRAME_PARAMS));
  assert.equal("recording_tabs" in env.chrome.storage.session.data, false, "the key went with the recording");
  await stopsWithNoRecording(env, "again");
  const logged = env.chrome.storage.session.data.call_ring.filter((entry: any) => entry.tool === "record_gif");
  assert.deepEqual(
    logged.map(({ id, action, code }: any) => [id, action, code]),
    [["start", "start", null], ["stop", "stop", null], ["again", "stop", "not_recording"]],
    "the call log names the op of each call (C2)",
  );
});

// --- Skipped frames (spec 17.5, record_gif, item 3)

test("UC13 with a masked node on the tab a call takes no frame and sends no Page.captureScreenshot, and skipped goes up by 1", async (t) => {
  const env = await bootRecording(t);
  await recording(env);
  mask(env, TAB);
  const sent = captures(env).length;

  const acted = await send(env, "masked", "act", CLICK);

  assert.deepEqual(acted.result, { tab_id: TAB, page: PAGE, result: ACT_RESULT });
  assert.deepEqual(acted.cdp, [FOCUS]);
  assert.equal(captures(env).length, sent);
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 1 } });
});

test("an act that opens a dialog on a recording tab gives its dialog result with no capture command, and skipped goes up by 1", async (t) => {
  const env = await bootRecording(t);
  await recording(env);
  const dialog = { type: "alert", message: "LBA alert" };
  env.mods.dispatch.registerTool("act", (call: any) =>
    env.mods.cdp.withCall(call, async (session: any) => {
      await session.send(TAB, FOCUS);
      env.chrome.debugger.emit(TAB, "Page.javascriptDialogOpening", dialog);
      throw await env.mods.dispatch.dialogOpenError(call, TAB, dialog);
    }),
  );
  const sent = commands(env.chrome).length;

  const acted = await send(env, "dialog", "act", CLICK);

  assert.equal(acted.ok, false);
  assert.equal(acted.error.code, "dialog_open");
  assert.deepEqual(acted.page, { untrusted: true, dialog });
  assert.deepEqual(acted.cdp, [FOCUS]);
  assert.deepEqual(commands(env.chrome).slice(sent), [FOCUS]);
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 1 } });
});

test("a tab with no link and a tab_close take no frame: start and stop on a tab that no call attached send no command, and a tab_close of a recording tab captures nothing and ends the recording", async (t) => {
  const env = await bootRecording(t);
  const blank = await openBlank(env, "open");
  const sent = env.chrome.debugger.log.length;
  assert.equal((await send(env, "blank-start", "record_gif", { tab_id: blank, op: "start" })).ok, true);
  assert.deepEqual(recordingTabs(env), { [blank]: { client: CLIENT, frames: 0, skipped: 1 } });
  const stopped = await send(env, "blank-stop", "record_gif", { tab_id: blank, op: "stop" });
  assert.deepEqual(stopped.result.result, { frames: [], skipped: 2 });
  validateResult("record_gif", stopped.result);
  assert.deepEqual(env.chrome.debugger.log.slice(sent), [], "no attach and no command");

  await recording(env);
  const shots = captures(env).length;
  const closed = await send(env, "close", "tab_close");
  assert.equal(closed.ok, true, JSON.stringify(closed.error));
  assert.deepEqual(closed.cdp, []);
  assert.equal(captures(env).length, shots);
  assert.equal(env.mods.recording.recordingOf(TAB), undefined);
  assert.equal("recording_tabs" in env.chrome.storage.session.data, false);
  await own(env, CLIENT, TAB, URL); // The id again in the set, as a tab_add would put it.
  await stopsWithNoRecording(env, "stop");
});

test("AM48 a capture that throws leaves the answer of the call as it was, lists what went, and adds 1 to skipped", async (t) => {
  const env = await bootRecording(t);
  await recording(env);
  env.chrome.debugger.failMethod(CAPTURE, "Internal error");

  const acted = await send(env, "failed", "act", CLICK);

  assert.equal(acted.ok, true);
  assert.deepEqual(acted.result, { tab_id: TAB, page: PAGE, result: ACT_RESULT });
  assert.deepEqual(acted.cdp, [FOCUS, METRICS, CAPTURE]);
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 1 } });
  const stopped = await send(env, "stop", "record_gif", { op: "stop" });
  assert.deepEqual(stopped.result.result, { frames: ["/9j/1", "/9j/2"], skipped: 1 });
});

test("AM47 after the tab commits a site with no saved answer, a gated call is refused with no frame, and the stop that runs takes no frame and adds 1 to skipped", async (t) => {
  const env = await bootRecording(t);
  await recording(env);
  env.chrome.tabs.state.set(TAB, { ...env.chrome.tabs.state.get(TAB), url: "https://other.example/", title: "Other" });
  const shots = captures(env).length;

  const acted = await send(env, "refused", "act", CLICK);
  assert.equal(acted.ok, false);
  assert.equal(acted.prompt.site, "other.example", "the checks refused it, so no handler ran");
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 0 } }, "a refused call takes no frame");

  const stopped = await send(env, "stop", "record_gif", { op: "stop" });
  assert.equal("prompt" in stopped, false, "a stop opens no site prompt");
  assert.deepEqual(stopped.result.result, { frames: ["/9j/1"], skipped: 1 });
  assert.equal(captures(env).length, shots);
});

// --- The cap and the budget (D26, AM48)

test("keepFrame: at 201 frames the recording holds 200, the first 199 and the newest", async (t) => {
  const { keepFrame, MAX_FRAMES } = (await bootWorker(t)).mods.recording;
  assert.equal(MAX_FRAMES, 200);
  const rec = { client: CLIENT, frames: [] as string[], skipped: 0, bytes: 0 };
  const frame = (n: number) => `/9j/${n}`;
  for (let n = 1; n <= 200; n++) keepFrame(rec, frame(n));
  assert.equal(rec.frames.length, 200, "200 fit");
  keepFrame(rec, frame(201));
  assert.deepEqual(rec.frames, [...Array.from({ length: 199 }, (_, i) => frame(i + 1)), frame(201)]);
  assert.equal(rec.bytes, rec.frames.join("").length);
});

test("keepFrame: past 40 MB of base64 the recording keeps the first frames under the budget and the newest in the last place", async (t) => {
  const { keepFrame, MAX_FRAME_BYTES } = (await bootWorker(t)).mods.recording;
  assert.equal(MAX_FRAME_BYTES, 40_000_000);
  const rec = { client: CLIENT, frames: [] as string[], skipped: 0, bytes: 0 };
  const frame = (n: number) => String(n).repeat(10_000_000);
  const kept = () => rec.frames.map((data) => Number(data[0]));
  for (let n = 1; n <= 4; n++) keepFrame(rec, frame(n));
  assert.deepEqual(kept(), [1, 2, 3, 4], "four frames of 10,000,000 characters fill the budget exactly");
  keepFrame(rec, frame(5));
  keepFrame(rec, frame(6));
  assert.deepEqual(kept(), [1, 2, 3, 6]);
  assert.equal(rec.bytes, MAX_FRAME_BYTES);
});

// --- Start and stop

test("AM15 a second start on a recording tab gives recording true, takes no frame, and keeps the frames", async (t) => {
  const env = await bootRecording(t);
  await recording(env);
  await send(env, "one", "act", CLICK);
  const shots = captures(env).length;

  const again = await send(env, "again", "record_gif", { op: "start" });

  assert.deepEqual(again.result, { tab_id: TAB, page: PAGE, result: { recording: true } });
  assert.deepEqual(again.cdp, []);
  assert.equal(captures(env).length, shots);
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 2, skipped: 0 } });
  const stopped = await send(env, "stop", "record_gif", { op: "stop" });
  assert.deepEqual(stopped.result.result, { frames: ["/9j/1", "/9j/2", "/9j/3"], skipped: 0 });
});

test("D12 record_gif stop on a site with no saved answer opens no site prompt, and start does, with no handler and no command", async (t) => {
  const env = await bootRecording(t, {});
  await stopsWithNoRecording(env, "stop");
  assert.deepEqual(env.chrome.storage.session.data.prompts ?? {}, {});

  env.port.deliver(request("start", "record_gif", { tab_id: TAB, op: "start" }));
  await flush();

  const started = responseTo(env.port, "start");
  assert.equal(started.ok, false);
  assert.deepEqual([started.prompt.kind, started.prompt.site], ["site", "127.0.0.1:8765"]);
  assert.equal(env.mods.recording.recordingOf(TAB), undefined, "no handler ran");
  assert.equal("recording_tabs" in env.chrome.storage.session.data, false);
  assert.deepEqual(commands(env.chrome), []);
});

// --- The ends (spec 17.5, record_gif, item 5; D28, AM47, AM63)

const ENDS: [string, (env: Env) => Promise<void>][] = [
  [
    "Stop, then Resume",
    async (env) => {
      await env.mods.stop.stop();
      await env.mods.stop.resume();
      await flush();
    },
  ],
  [
    "a tab close",
    async (env) => {
      env.chrome.closeTab(TAB);
      await flush();
    },
  ],
  [
    "a tab that leaves the set (dropTab of an open tab)",
    async (env) => {
      await env.mods.groupLost.dropTab(TAB);
      await flush();
    },
  ],
  [
    "client_gone of the client id, after dropClient took the set",
    async (env) => {
      env.port.deliver(clientGone());
      await flush();
      assert.equal(tabSets(env)[CLIENT], undefined, "dropClient took the set");
    },
  ],
  ["a worker restart (worker_start)", (env) => restart(env)],
];

for (const [name, end] of ENDS) {
  test(`AM47 ${name} ends the recording and its key, and a later stop gives not_recording with its message and fix`, async (t) => {
    const env = await bootRecording(t);
    await recording(env);
    assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 0 } });

    await end(env);

    assert.equal(env.mods.recording.recordingOf(TAB), undefined);
    assert.equal("recording_tabs" in env.chrome.storage.session.data, false);
    await sayHello(env, "hermes");
    await own(env, CLIENT, TAB, URL);
    await stopsWithNoRecording(env, "stop");
  });
}

test("AM63 a port loss with the worker memory kept ends the recording: the tab again for the same client gives not_recording, and recording_tabs is empty", async (t) => {
  const env = await bootRecording(t);
  await recording(env);

  env.port.close(NOT_FOUND);
  await flush();
  assert.equal(env.mods.recording.recordingOf(TAB), undefined);
  assert.equal("recording_tabs" in env.chrome.storage.session.data, false);

  await tick(env, env.mods.native.RETRY_DELAY_MS); // A new port.
  await sayHello(env, "hermes");
  await own(env, CLIENT, TAB, URL);
  await stopsWithNoRecording(env, "stop");
  assert.equal("recording_tabs" in env.chrome.storage.session.data, false);
});

test("AM47 a replaced tab moves the recording and its key to the new id, and stop on the new id returns the frames", async (t) => {
  const env = await bootRecording(t);
  await recording(env);

  const added = env.chrome.discardTab(TAB);
  await flush();

  assert.equal(env.mods.recording.recordingOf(TAB), undefined);
  assert.deepEqual(recordingTabs(env), { [added]: { client: CLIENT, frames: 1, skipped: 0 } });
  const stopped = await send(env, "stop", "record_gif", { tab_id: added, op: "stop" });
  assert.deepEqual(stopped.result, { tab_id: added, page: PAGE, result: { frames: ["/9j/1"], skipped: 1 } }, "the new id has no link, so its last frame is skipped");
});

test("AM47 a recording of another client is absent: after a dropTab and the tab in the set of another client, its stop gives not_recording, and so it does with no dropTab", async (t) => {
  const env = await bootRecording(t);
  await sayHello(env, "codex", OTHER_CLIENT);
  await recording(env);
  await env.mods.groupLost.dropTab(TAB);
  await own(env, OTHER_CLIENT, TAB, URL);
  await stopsWithNoRecording(env, "other-stop", OTHER_CLIENT);

  await env.mods.store.removeTab(TAB); // No hook: the recording of CLIENT stays.
  await own(env, CLIENT, TAB, URL);
  const started = await send(env, "start-2", "record_gif", { op: "start" });
  assert.equal(started.ok, true);
  await env.mods.store.removeTab(TAB);
  await own(env, OTHER_CLIENT, TAB, URL);
  await stopsWithNoRecording(env, "other-stop-2", OTHER_CLIENT);
  assert.equal(env.mods.recording.recordingOf(TAB), undefined, "the stop of the other client ended it");
  assert.equal("recording_tabs" in env.chrome.storage.session.data, false);
});

test("#415 AM47 a capture with no reply within FRAME_WAIT_MS is a skipped frame: the act gives its own answer before its time limit, and the late reply writes no frame", async (t) => {
  const env = await bootRecording(t);
  await recording(env);
  const held = Promise.withResolvers<{ data: string }>();
  env.chrome.debugger.results.set(CAPTURE, () => held.promise); // As Chrome holds it during a load.
  env.port.deliver(request("late", "act", { tab_id: TAB, ...CLICK }));
  await flush();
  assert.equal(answered(env, "late"), false, "the capture waits");

  await tick(env, env.mods.recording.FRAME_WAIT_MS);
  const acted = responseTo(env.port, "late");
  assert.equal(acted.ok, true, JSON.stringify(acted.error));
  assert.deepEqual(acted.result, { tab_id: TAB, page: PAGE, result: ACT_RESULT });
  assert.deepEqual(acted.cdp, [FOCUS, METRICS, CAPTURE], "the commands of the capture went inside the call");
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 1 } });

  held.resolve({ data: "/9j/late" });
  await tick(env, env.mods.dispatch.CALL_LIMIT_MS);
  assert.equal(responseTo(env.port, "late").ok, true, "one response, and no timeout at the limit");
  assert.deepEqual(env.mods.recording.recordingOf(TAB).frames, ["/9j/1"], "the late reply writes no frame");
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 1 } });
});

test("#415 a call with FRAME_MARGIN_MS of its time left at its end sends no capture command, gives its own answer, and adds 1 to skipped", async (t) => {
  const env = await bootRecording(t, undefined, true);
  await recording(env);
  const waitMs = env.mods.dispatch.CALL_LIMIT_MS - env.mods.recording.FRAME_MARGIN_MS;
  stubAct(env, waitMs);
  const shots = captures(env).length;
  env.port.deliver(request("late", "act", { tab_id: TAB, ...CLICK }));
  await flush();
  await tick(env, waitMs);

  const acted = responseTo(env.port, "late");
  assert.deepEqual([acted.result, acted.cdp], [{ tab_id: TAB, page: PAGE, result: ACT_RESULT }, [FOCUS]]);
  assert.equal(captures(env).length, shots, "a bound of 0: no capture command");
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 1, skipped: 1 } });
});

test("Stop while the first capture of start is pending leaves no recording and no key", async (t) => {
  const env = await bootRecording(t);
  assert.equal((await send(env, "attach", "act", CLICK)).ok, true);
  env.chrome.debugger.holdMethods.add(CAPTURE);

  env.port.deliver(request("start", "record_gif", { tab_id: TAB, op: "start" }));
  await flush();
  assert.equal(answered(env, "start"), false, "the capture waits");
  assert.equal(captures(env).length, 1);
  assert.deepEqual(recordingTabs(env), { [TAB]: { client: CLIENT, frames: 0, skipped: 0 } }, "the key went before the first command");

  await env.mods.stop.stop();
  await flush();

  assert.equal(responseTo(env.port, "start").error.code, "stopped");
  assert.equal(env.mods.recording.recordingOf(TAB), undefined);
  assert.equal("recording_tabs" in env.chrome.storage.session.data, false);
});
