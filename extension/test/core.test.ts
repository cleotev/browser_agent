// The M2.1 extension core (issue 126): the commands of each attach, the event router,
// frame sessions, the dialog state and signal, focus emulation, the flight registry,
// and, since the guard is gone (#264), the step site in front of an act. The tools here are
// probes, because the M2.1 handlers come later.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import {
  AUTO_ATTACH,
  bootWorker,
  CLIENT,
  commands,
  type Env,
  FIRST_ATTACH,
  FIRST_WINDOW,
  flush,
  holdEnable,
  NO_GROUP,
  never,
  refused,
  request,
  responseTo,
  answered,
  tick,
} from "./fake_chrome.ts";
import { answer, promptOf, send, SITE_DECLINED } from "./prompt_kit.ts";

const TAB = 12;
const OTHER_TAB = 13;
const OTHER_CLIENT = "777";
const METHOD = "Accessibility.getFullAXTree";
const FOCUS = "Emulation.setFocusEmulationEnabled";
const LIMIT_MS = 30_000;
const LOCAL_URL = "http://127.0.0.1:8765/m2/click.html";
const FRAME_URL = "http://localhost:8766/m2/frame.html";
const DIALOG_FIX = "Call act with action dialog.";
// The fix of item 4, on a page whose site has no saved answer (D25).
const PERSON_FIX = "Ask the user to answer the dialog in Chrome, then call again.";
// The fixes of a mark (items 7 and 9): the side panel names the tab (#223).
const MARK_FIX = "Ask the user to answer the dialog in Chrome. The side panel names the tab. Then call again.";
const MARK_NAVIGATE_FIX =
  "Ask the user to answer the dialog in Chrome. The side panel names the tab. Then call navigate again.";
const OTHER_SITE = "https://example.com/";
const NO_ANSWER_URL = "https://b.example/"; // A site that TEST_SITES does not hold.

type Session = {
  send(tabId: number, method: string, params?: object, sessionId?: string): Promise<any>;
  withFocus<T>(tabId: number, fn: () => Promise<T>): Promise<T>;
};
type Probe = (session: Session, call: any) => Promise<any>;
type Tools = Record<string, Probe>;

const sendOne: Probe = (session) => session.send(TAB, METHOD);

// bootCore starts a worker that owns TAB and OTHER_TAB on a loopback page. Each probe
// is a tool in a withCall. `send` is the default tool. A probe named as a real tool
// replaces it.
async function bootCore(t: TestContext, tools: Tools = {}) {
  const env = await bootWorker(t, {
    after: ({ cdp, dispatch }) => {
      for (const [name, probe] of Object.entries({ send: sendOne, ...tools })) {
        dispatch.registerTool(name, (call: any) =>
          cdp.withCall(call, (session: Session) => probe(session, call)),
        );
      }
    },
  });
  for (const tabId of [TAB, OTHER_TAB]) {
    await env.mods.store.addTab(CLIENT, tabId);
    setUrl(env, tabId, LOCAL_URL);
  }
  return env;
}

function setUrl(env: Env, tabId: number, url: string) {
  env.chrome.tabs.state.set(tabId, { groupId: NO_GROUP, windowId: FIRST_WINDOW, url });
}

function setTitle(env: Env, tabId: number, title: string) {
  env.chrome.tabs.state.set(tabId, { ...env.chrome.tabs.state.get(tabId)!, title });
}

async function deliver(env: Env, id: string, tool: string, args: object = {}, extra: object = {}) {
  env.port.deliver(request(id, tool, { tab_id: TAB, ...args }, extra));
  await flush();
}

async function call(env: Env, id: string, tool = "send", args: object = {}) {
  await deliver(env, id, tool, args);
  return responseTo(env.port, id);
}

async function attached(env: Env, tabId = TAB) {
  await env.mods.cdp.attach(CLIENT, tabId);
}

function sent(env: Env, method: string) {
  return env.chrome.debugger.logged("sendCommand").filter((entry) => entry.method === method);
}

function openDialog(env: Env, type: string, message: string, extra: object = {}, tabId = TAB) {
  const params = { url: LOCAL_URL, message, type, hasBrowserHandler: false, ...extra };
  env.chrome.debugger.emit(tabId, "Page.javascriptDialogOpening", params);
}

function dialogOpen(tabId: number, type: string, fix = DIALOG_FIX) {
  return {
    code: "dialog_open",
    message: `A ${type} dialog is open on tab ${tabId}.`,
    fix,
    source: "builtin",
  };
}

// The dialog_open of a mark with no event: no type and no message (#163).
function unreported(tabId: number) {
  return {
    code: "dialog_open",
    message: `Tab ${tabId} does not answer, so a dialog that Chrome did not report may be open.`,
    fix: MARK_FIX,
    source: "builtin",
  };
}

// A detach with a dialog open, as a Stop: the tab keeps the mark of item 7.
async function detachWithDialog(env: Env, type = "confirm", message = "Sure?") {
  await call(env, "first");
  openDialog(env, type, message);
  await flush();
  env.chrome.debugger.cancel();
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);
}

function stopped() {
  return {
    code: "stopped",
    message: "The user stopped the agent.",
    fix: "The user stopped the agent. Wait until the user resumes it in the side panel.",
    source: "builtin",
  };
}

function recorder() {
  const calls: any[] = [];
  const probe: Probe = async (_session, call) => {
    calls.push(call);
    return { result: { ran: call.id } };
  };
  return { calls, probe };
}

// --- Chain

test("HOP a request and the debugger events reach a CDP command on a frame session, the dialog state, the frame map, and the end time", async (t) => {
  const env = await bootCore(t, {
    frame: (session) => session.send(TAB, "DOM.describeNode", { backendNodeId: 7 }, "s1"),
    act: async () => ({ result: {} }),
  });
  await call(env, "first");
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  env.chrome.debugger.emit(TAB, "Page.frameNavigated", {
    frame: { id: "S1", parentId: "TOP", loaderId: "L2", url: FRAME_URL },
  }, "s1");
  await flush();

  const framed = await call(env, "framed", "frame");
  await call(env, "acted", "act", { action: "click" });
  openDialog(env, "alert", "Hello");

  assert.equal(framed.ok, true);
  assert.deepEqual(env.chrome.debugger.sentTo("s1").at(-1), {
    op: "sendCommand",
    tabId: TAB,
    sessionId: "s1",
    method: "DOM.describeNode",
    params: { backendNodeId: 7 },
  });
  assert.deepEqual(env.mods.dialog.dialogOf(TAB), { type: "alert", message: "Hello" });
  assert.deepEqual(env.mods.tabState.frameOf(TAB, "S1"), {
    url: FRAME_URL,
    loaderId: "L2",
    parentId: "TOP",
    sessionId: "s1",
  });
  assert.equal(typeof env.mods.dispatch.lastActionEnd(TAB), "number");
});

// --- The commands of each attach (spec 17.3, CDP)

test("the first call on a tab sends Page.enable and Target.setAutoAttach once, and a second call sends neither", async (t) => {
  const env = await bootCore(t);
  const first = await call(env, "one");
  const second = await call(env, "two");

  assert.deepEqual(commands(env.chrome), [...FIRST_ATTACH, METHOD, METHOD]);
  assert.deepEqual(sent(env, "Target.setAutoAttach")[0].params, AUTO_ATTACH);
  assert.equal(sent(env, "Page.enable")[0].params, undefined);
  assert.deepEqual(first.cdp, [...FIRST_ATTACH, METHOD]);
  assert.deepEqual(second.cdp, [METHOD]);
  assert.deepEqual(env.mods.tabState.stateOf(TAB).on, new Set(FIRST_ATTACH));
});

test("a Page.enable on a session where Page is on is not sent and not listed", async (t) => {
  const env = await bootCore(t, { enable: (session) => session.send(TAB, "Page.enable") });

  const response = await call(env, "enable", "enable");

  assert.equal(response.ok, true);
  assert.deepEqual(response.cdp, FIRST_ATTACH);
  assert.equal(sent(env, "Page.enable").length, 1);
});

const DETACH_PATHS: [string, (env: Env) => Promise<void>][] = [
  [
    "a Cancel (canceled_by_user)",
    async (env) => {
      env.chrome.debugger.lose(TAB, "canceled_by_user");
      await tick(env, env.mods.cdp.DETACH_BATCH_MS);
    },
  ],
  ["detachAll(\"stop\")", (env) => env.mods.cdp.detachAll("stop")],
  ["detachTab", (env) => env.mods.cdp.detachTab(TAB)],
];

for (const [name, detach] of DETACH_PATHS) {
  test(`after ${name}, the next call sends Page.enable and Target.setAutoAttach again`, async (t) => {
    const env = await bootCore(t);
    await call(env, "before");
    assert.equal(env.mods.tabState.stateOf(TAB).client, CLIENT);

    await detach(env);
    assert.equal(env.mods.tabState.stateOf(TAB), undefined, "resetTab dropped the state");
    const after = await call(env, "after");

    assert.equal(after.ok, true);
    assert.deepEqual(after.cdp, [...FIRST_ATTACH, METHOD]);
    assert.deepEqual(commands(env.chrome), [...FIRST_ATTACH, METHOD, ...FIRST_ATTACH, METHOD]);
  });
}

test("a failed first command fails the call, detaches, and the next call attaches again", async (t) => {
  const env = await bootCore(t);
  env.chrome.debugger.failMethod("Target.setAutoAttach", "hunter2");

  const failed = await call(env, "failed");

  assert.deepEqual(failed.error, refused("Target.setAutoAttach"));
  assert.deepEqual(failed.cdp, FIRST_ATTACH);
  assert.equal(env.chrome.debugger.attached.has(TAB), false);
  assert.equal(env.mods.tabState.stateOf(TAB), undefined);

  const next = await call(env, "next");
  assert.deepEqual(next.cdp, [...FIRST_ATTACH, METHOD]);
  assert.equal(env.chrome.debugger.logged("attach").length, 2);
});

test("resetTab runs each reset hook with the tab id, at each detach path", async (t) => {
  const env = await bootCore(t);
  const reset: number[] = [];
  env.mods.cdp.onResetTab((tabId: number) => reset.push(tabId));
  await call(env, "one");

  await env.mods.cdp.detachTab(TAB);
  await call(env, "two");
  env.chrome.closeTab(TAB);
  await flush();

  assert.deepEqual(reset, [TAB, TAB]);
});

// --- Frame sessions (spec 17.3, Frames)

test("Target.attachedToTarget of type iframe adds a child session and its url, and sends Target.setAutoAttach and Page.enable with that sessionId", async (t) => {
  const env = await bootCore(t);
  await attached(env);

  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();

  assert.deepEqual(env.chrome.debugger.sentTo("s1"), [
    { op: "sendCommand", tabId: TAB, sessionId: "s1", method: "Page.enable", params: undefined },
    { op: "sendCommand", tabId: TAB, sessionId: "s1", method: "Target.setAutoAttach", params: AUTO_ATTACH },
  ]);
  assert.deepEqual(env.mods.tabState.frameSession(TAB, "s1"), {
    on: new Set(FIRST_ATTACH),
    parent: undefined,
    frameId: "S1",
  });
  assert.deepEqual(env.mods.tabState.frameOf(TAB, "S1"), {
    url: FRAME_URL,
    parentId: undefined,
    sessionId: "s1",
  });
});

test("a nested frame attaches through its parent session, and a repeated event sends nothing twice", async (t) => {
  const env = await bootCore(t);
  await attached(env);

  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  env.chrome.debugger.attachFrame(TAB, "s2", { url: `${FRAME_URL}?inner` }, "s1");
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();

  assert.equal(env.chrome.debugger.sentTo("s1").length, 2);
  assert.equal(env.chrome.debugger.sentTo("s2").length, 2);
  assert.equal(env.mods.tabState.frameOf(TAB, "S2").url, `${FRAME_URL}?inner`);
  assert.equal(env.mods.tabState.frameSession(TAB, "s2").frameId, "S2");
  assert.equal(env.mods.tabState.frameSession(TAB, "s2").parent, "s1");
});

test("a target that is not an iframe, an unknown parent session, and a tab with no link change nothing", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  const before = env.chrome.debugger.log.length;

  env.chrome.debugger.attachFrame(TAB, "w1", { type: "worker" });
  env.chrome.debugger.attachFrame(TAB, "s9", { url: FRAME_URL }, "unknown-session");
  env.chrome.debugger.attachFrame(OTHER_TAB, "s1", { url: FRAME_URL });
  openDialog(env, "alert", "no link", {}, OTHER_TAB);
  await flush();

  assert.equal(env.chrome.debugger.log.length, before);
  assert.equal(env.mods.tabState.stateOf(TAB).sessions.size, 0);
  assert.equal(env.mods.tabState.stateOf(OTHER_TAB), undefined);
  assert.equal(env.mods.dialog.dialogOf(OTHER_TAB), null);
});

test("frame events of the top and of each child session count, and frameNavigated writes the url and the loaderId", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  const { emit } = env.chrome.debugger;

  emit(TAB, "Page.frameStartedLoading", { frameId: "TOP" });
  emit(TAB, "Page.frameNavigated", { frame: { id: "TOP", loaderId: "L1", url: LOCAL_URL }, type: "Navigation" });
  emit(TAB, "Page.loadEventFired", { timestamp: 1 });
  emit(TAB, "Page.frameNavigated", { frame: { id: "S1", parentId: "TOP", loaderId: "L2", url: `${FRAME_URL}#b` } }, "s1");
  emit(TAB, "Page.loadEventFired", { timestamp: 2 }, "unknown-session");
  await flush();

  assert.equal(env.mods.tabState.frameEventCount(TAB), 4);
  assert.deepEqual(env.mods.tabState.frameOf(TAB, "TOP"), {
    url: LOCAL_URL,
    loaderId: "L1",
    parentId: undefined,
    sessionId: undefined,
  });
  assert.deepEqual(env.mods.tabState.frameOf(TAB, "S1"), {
    url: `${FRAME_URL}#b`,
    loaderId: "L2",
    parentId: "TOP",
    sessionId: "s1",
  });
});

// The live case of #201 (gate step G1, CC3, Chrome 158.0.8127.36): the frame attached
// before its first navigation committed, with an empty url, its session sent no
// Page.frameNavigated, and the top session reported the url 7 ms later.
test("Target.targetInfoChanged of type iframe writes the url of the frame of a held frame session, and is no frame event", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  const { emit } = env.chrome.debugger;
  emit(TAB, "Page.frameNavigated", { frame: { id: "S1", parentId: "TOP", loaderId: "L0", url: "about:blank" } });
  env.chrome.debugger.attachFrame(TAB, "s1", { url: "" });
  env.chrome.debugger.attachFrame(TAB, "s2", { url: FRAME_URL }, "s1");
  await flush();
  assert.deepEqual(env.mods.tabState.frameOf(TAB, "S1"), { url: "", parentId: "TOP", sessionId: "s1" });
  const before = env.mods.tabState.frameEventCount(TAB);

  emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "S1", type: "iframe", url: FRAME_URL, title: "", attached: true } });
  emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "S2", type: "iframe", url: OTHER_SITE, attached: true } }, "s1");

  assert.deepEqual(env.mods.tabState.frameOf(TAB, "S1"), { url: FRAME_URL, parentId: "TOP", sessionId: "s1" });
  assert.equal(env.mods.tabState.frameOf(TAB, "S2").url, OTHER_SITE, "the event of a frame session writes the url of its child frame session");
  assert.equal(env.mods.tabState.frameEventCount(TAB), before);
});

test("Target.targetInfoChanged changes nothing for another type, a frame with no frame session, an unknown target or session, or a tab with no link", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  const { emit } = env.chrome.debugger;
  emit(TAB, "Page.frameNavigated", { frame: { id: "SAME", parentId: "TOP", loaderId: "L1", url: LOCAL_URL } });
  env.chrome.debugger.attachFrame(TAB, "s1", { url: "" });
  await flush();
  // A same-process frame in the frame session s1: it has the session, but is not its root.
  emit(TAB, "Page.frameNavigated", { frame: { id: "IN_S1", parentId: "S1", loaderId: "L2", url: FRAME_URL } }, "s1");
  const before = structuredClone([...env.mods.tabState.stateOf(TAB).frames]);

  emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "S1", type: "page", url: FRAME_URL } });
  emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "SAME", type: "iframe", url: OTHER_SITE } });
  emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "IN_S1", type: "iframe", url: OTHER_SITE } }, "s1");
  emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "S9", type: "iframe", url: FRAME_URL } });
  emit(TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "S1", type: "iframe", url: FRAME_URL } }, "unknown-session");
  emit(OTHER_TAB, "Target.targetInfoChanged", { targetInfo: { targetId: "S1", type: "iframe", url: FRAME_URL } });

  assert.deepEqual([...env.mods.tabState.stateOf(TAB).frames], before);
  assert.equal(env.mods.tabState.stateOf(OTHER_TAB), undefined);
});

const STALE = {
  code: "stale_ref",
  message: "The frame of this ref is gone.",
  fix: "Call read_page again.",
  source: "builtin",
};

test("a command on a child session that detached gives stale_ref and sends nothing", async (t) => {
  const env = await bootCore(t, { frame: (session) => session.send(TAB, METHOD, {}, "s1") });
  await attached(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  assert.equal((await call(env, "live", "frame")).ok, true);

  env.chrome.debugger.detachFrame(TAB, "s1");
  await flush();
  const response = await call(env, "gone", "frame");

  assert.deepEqual(response.error, STALE);
  assert.equal("cdp" in response, false);
  assert.equal(env.mods.tabState.frameOf(TAB, "S1"), undefined);
  assert.equal(env.chrome.debugger.sentTo("s1").filter((entry) => entry.method === METHOD).length, 1);
});

// The last text is a frame that goes during its command; on the top session it means a
// lost tab (cdp.test.ts).
for (const text of ["Session with given id not found.", "No session with given id", "Detached while handling command."]) {
  test(`Chrome's text for a gone session gives stale_ref: ${text}`, async (t) => {
    const env = await bootCore(t, { frame: (session) => session.send(TAB, METHOD, {}, "s1") });
    await attached(env);
    env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
    await flush();
    env.chrome.debugger.failMethod(METHOD, text, "json");

    const response = await call(env, "gone", "frame");

    assert.deepEqual(response.error, STALE);
    assert.deepEqual(response.cdp, [METHOD]);
  });
}

test("a child session that Chrome dropped with no event gives stale_ref", async (t) => {
  const env = await bootCore(t, { frame: (session) => session.send(TAB, METHOD, {}, "s1") });
  await attached(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();
  env.chrome.debugger.frames.delete("s1");

  assert.deepEqual((await call(env, "gone", "frame")).error, STALE);
});

test("a Cancel drops the child sessions and the frame map, so an old sessionId gives stale_ref", async (t) => {
  const env = await bootCore(t, { frame: (session) => session.send(TAB, METHOD, {}, "s1") });
  await call(env, "first");
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  await flush();

  env.chrome.debugger.cancel();
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);
  const response = await call(env, "after", "frame");

  assert.deepEqual(response.error, STALE);
  assert.deepEqual(response.cdp, FIRST_ATTACH, "the new link sent its own commands");
  assert.equal(env.mods.tabState.frameOf(TAB, "S1"), undefined);
});

// --- The dialog state and the signal (spec 17.3, Dialogs)

test("a dialog ends an open read_page of its tab with dialog_open at once (under 50 ms)", async (t) => {
  const env = await bootCore(t, { read_page: () => never() });
  await attached(env);
  await deliver(env, "read", "read_page", { filter: "interactive" });
  assert.equal(answered(env, "read"), false);

  openDialog(env, "confirm", "Leave this page?");
  await flush(); // The fake clock does not move: the answer comes at 0 ms.

  const response = responseTo(env.port, "read");
  assert.deepEqual(response.error, dialogOpen(TAB, "confirm"));
  assert.deepEqual(response.page, {
    untrusted: true,
    dialog: { type: "confirm", message: "Leave this page?" },
  });
});

test("the signal leaves an act, a request of another tab, and a request of another client open", async (t) => {
  const env = await bootCore(t, { act: () => never(), read_page: () => never() });
  await env.mods.store.addTab(OTHER_CLIENT, 20);
  await attached(env);
  await deliver(env, "act", "act", { action: "click" });
  await deliver(env, "other-tab", "read_page", { tab_id: OTHER_TAB });
  env.port.deliver(request("other-client", "read_page", { tab_id: TAB }, { client: OTHER_CLIENT }));
  await flush();

  openDialog(env, "alert", "Hi");
  await flush();

  assert.equal(answered(env, "act"), false);
  assert.equal(answered(env, "other-tab"), false);
  // The act still holds the chain, and the signal does not show the dialog to the
  // other client. Its owner check comes when the chain reaches it.
  assert.equal(answered(env, "other-client"), false);
});

test("with a dialog open, read_page returns dialog_open while an earlier act is in the chain, and act dialog reaches its handler", async (t) => {
  const { calls, probe } = recorder();
  const env = await bootCore(t, {
    act: (session, call) => (call.args.action === "dialog" ? probe(session, call) : never()),
    read_page: () => never(),
  });
  await attached(env);
  await deliver(env, "click", "act", { action: "click", ref: "e1" });
  openDialog(env, "prompt", "Your name?", { defaultPrompt: "ada" });
  await flush();

  const read = await call(env, "read", "read_page", { filter: "interactive" });
  const answer = await call(env, "answer", "act", { action: "dialog", accept: true });

  assert.deepEqual(read.error, dialogOpen(TAB, "prompt"));
  assert.deepEqual(read.page.dialog, { type: "prompt", message: "Your name?", default_prompt: "ada" });
  assert.equal(answered(env, "click"), false, "the click is still in the chain");
  assert.deepEqual(calls.map((given) => given.id), ["answer"]);
  assert.equal(answer.ok, true);
});

test("with a dialog open, an act other than dialog and a request of another client are refused before the chain", async (t) => {
  const env = await bootCore(t, { act: () => never() });
  await attached(env);
  openDialog(env, "alert", "Hi");
  await flush();

  const act = await call(env, "act", "act", { action: "click" });
  env.port.deliver(request("other", "send", { tab_id: TAB }, { client: OTHER_CLIENT }));
  await flush();

  assert.deepEqual(act.error, dialogOpen(TAB, "alert"));
  assert.deepEqual(responseTo(env.port, "other").error.code, "unknown_tab");
  assert.equal("page" in responseTo(env.port, "other"), false);
});

test("a navigate that meets a beforeunload dialog names navigate in the fix", async (t) => {
  const env = await bootCore(t, { navigate: () => never() });
  await attached(env);
  await deliver(env, "nav", "navigate", { url: LOCAL_URL });

  openDialog(env, "beforeunload", "");
  await flush();
  const again = await call(env, "again", "navigate", { url: LOCAL_URL });

  const fix = "Call act with action dialog, then call navigate again.";
  assert.deepEqual(responseTo(env.port, "nav").error, dialogOpen(TAB, "beforeunload", fix));
  assert.deepEqual(again.error, dialogOpen(TAB, "beforeunload", fix));
});

test("Page.javascriptDialogClosed clears the state, and requests run again", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  openDialog(env, "alert", "Hi");
  await flush();
  assert.equal((await call(env, "blocked")).error.code, "dialog_open");

  env.chrome.debugger.emit(TAB, "Page.javascriptDialogClosed", { result: true, userInput: "" });
  await flush();

  assert.equal(env.mods.dialog.dialogOf(TAB), null);
  assert.equal((await call(env, "free")).ok, true);
});

test("a detach clears the dialog state and keeps the mark, and a tab close drops the mark", async (t) => {
  const env = await bootCore(t);
  await detachWithDialog(env);
  assert.equal(env.mods.dialog.dialogOf(TAB), null);
  assert.deepEqual(env.mods.dialog.dialogMark(TAB), { type: "confirm", message: "Sure?" });

  env.chrome.closeTab(TAB);
  await flush();
  assert.equal(env.mods.dialog.dialogMark(TAB), null);
});

// --- Dialogs that Chrome does not report (#163, spec 17.3, Dialogs, items 7 and 9)

test("a dialog that opened before Page.enable (no event, enable pending) gives dialog_open with the fix of the mark at ENABLE_LIMIT_MS, then at once", async (t) => {
  const env = await bootCore(t);
  holdEnable(env.chrome);
  const { ENABLE_LIMIT_MS } = env.mods.cdp;

  await deliver(env, "first", "send");
  await tick(env, ENABLE_LIMIT_MS - 1);
  assert.equal(answered(env, "first"), false);
  await tick(env, 1);
  const first = responseTo(env.port, "first");
  const again = await call(env, "again");

  assert.deepEqual(first.error, unreported(TAB));
  assert.equal("page" in first, false, "no event: no type and no message");
  assert.deepEqual(first.cdp, FIRST_ATTACH);
  assert.deepEqual(again.error, unreported(TAB), "the link stays, so the next request answers at once");
  assert.equal(again.cdp, undefined, "no command and no second attach");
  assert.deepEqual(sent(env, METHOD), [], "no command reaches the blocked page");
  assert.deepEqual(env.chrome.debugger.loggedTabs("attach"), [TAB]);
});

test("the late reply of Page.enable drops the mark, and requests run again with no second enable", async (t) => {
  const env = await bootCore(t);
  const held = holdEnable(env.chrome);
  await deliver(env, "first", "send");
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  assert.equal(responseTo(env.port, "first").error.code, "dialog_open");
  assert.equal(env.mods.dialog.isMarked(TAB), true);

  held.resolve(); // The person answered the dialog.
  await flush();
  const after = await call(env, "after");

  assert.equal(env.mods.dialog.isMarked(TAB), false);
  assert.equal(after.ok, true);
  assert.deepEqual(after.cdp, [METHOD]);
  assert.deepEqual(env.chrome.debugger.forbidden, [], "no Page.enable goes twice");
});

test("a late failure of Page.enable ends the link, so the mark does not stay for good", async (t) => {
  const env = await bootCore(t);
  const held = holdEnable(env.chrome);
  await deliver(env, "first", "send");
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  assert.equal(responseTo(env.port, "first").error.code, "dialog_open");

  env.chrome.debugger.results.set("Page.enable", () => undefined);
  held.reject(new Error("Page.enable refused"));
  await flush();
  const after = await call(env, "after");

  assert.equal(after.ok, true, "a new attach answers, and its reply drops the mark");
  assert.equal(env.mods.dialog.isMarked(TAB), false);
  assert.deepEqual(env.chrome.debugger.loggedTabs("attach"), [TAB, TAB]);
});

test("a tab that closes while its Page.enable waits keeps no mark", async (t) => {
  const env = await bootCore(t);
  holdEnable(env.chrome);
  await deliver(env, "first", "send");

  env.chrome.closeTab(TAB);
  await flush();
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);

  assert.equal(env.mods.dialog.isMarked(TAB), false);
});

test("a tab with the mark of item 7 returns dialog_open with its dialog, also for act dialog, until a navigation closes the dialog and Page.enable answers", async (t) => {
  const { calls, probe } = recorder();
  const env = await bootCore(t, { act: probe });
  await detachWithDialog(env);
  assert.deepEqual(env.mods.dialog.dialogMark(TAB), { type: "confirm", message: "Sure?" });
  const held = holdEnable(env.chrome);

  await deliver(env, "resume", "send");
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  const resumed = responseTo(env.port, "resume");
  const answer = await call(env, "answer", "act", { action: "dialog", accept: true });
  const click = await call(env, "click", "act", { action: "click", ref: "e1" });

  for (const response of [resumed, answer, click]) {
    assert.deepEqual(response.error, dialogOpen(TAB, "confirm", MARK_FIX));
    assert.deepEqual(response.page, { untrusted: true, dialog: { type: "confirm", message: "Sure?" } });
  }
  assert.deepEqual(calls, [], "no handler step runs: the mark comes before the ref");

  held.resolve(); // A navigation closed the dialog, and Chrome answers.
  await flush();
  const after = await call(env, "after");

  assert.equal(after.ok, true);
  assert.equal(env.mods.dialog.dialogMark(TAB), null);
});

test("the mark of a detach goes when the next attach gets the reply of Page.enable in time", async (t) => {
  const env = await bootCore(t);
  await detachWithDialog(env); // The person answers the dialog during the Stop.

  const after = await call(env, "after");

  assert.equal(after.ok, true);
  assert.deepEqual(after.cdp, [...FIRST_ATTACH, METHOD]);
  assert.equal(env.mods.dialog.isMarked(TAB), false);
});

test("a mark with no event keeps no dialog, and a mark of a detach keeps its dialog through an enable limit", async (t) => {
  const env = await bootCore(t);
  await detachWithDialog(env);
  holdEnable(env.chrome);

  await deliver(env, "resume", "send");
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);

  assert.deepEqual(responseTo(env.port, "resume").error, dialogOpen(TAB, "confirm", MARK_FIX));
  assert.deepEqual(env.mods.dialog.dialogMark(TAB), { type: "confirm", message: "Sure?" });
});

test("the signal takes the request at the dialog event, so a handler reply in the same turn does not answer first", async (t) => {
  const reply = Promise.withResolvers<object>();
  const env = await bootCore(t, { read_page: () => reply.promise });
  await attached(env);
  await deliver(env, "read", "read_page", { filter: "interactive" });

  openDialog(env, "alert", "Hi");
  reply.resolve({ ran: true }); // The tree read answered just before the dialog.
  await flush();

  assert.deepEqual(responseTo(env.port, "read").error, dialogOpen(TAB, "alert"));
});

// D25 with no guard (#264): on a page that is not on a loopback host the saved answer of the top
// site alone decides the fix. The read and the navigate pass the step site with the default
// answer of example.com, and in the second case the person removes it before the dialog.
for (const [name, removed, fix, navigateFix] of [
  ["with a saved answer, dialog_open offers act dialog, from the gate and from the signal, and act dialog runs", false, DIALOG_FIX, "Call act with action dialog, then call navigate again."],
  ["with no saved answer, dialog_open asks the person, from the gate and from the signal, and act dialog asks for the site", true, PERSON_FIX, "Ask the user to answer the dialog in Chrome, then call navigate again."],
] as const) {
  test(`on example.com ${name}`, async (t) => {
    const { calls, probe } = recorder();
    const env = await bootCore(t, { read_page: () => never(), navigate: () => never(), act: probe });
    setUrl(env, TAB, OTHER_SITE);
    await attached(env);
    await deliver(env, "read", "read_page", { filter: "interactive" });
    await deliver(env, "nav", "navigate", { url: OTHER_SITE });
    if (removed) await env.mods.permStore.removeSite("example.com");

    openDialog(env, "beforeunload", "");
    await flush();
    const gated = await call(env, "send");
    const answer = await call(env, "answer", "act", { action: "dialog", accept: true });

    assert.deepEqual(responseTo(env.port, "read").error, dialogOpen(TAB, "beforeunload", fix));
    assert.deepEqual(responseTo(env.port, "nav").error, dialogOpen(TAB, "beforeunload", navigateFix));
    assert.deepEqual(gated.error, dialogOpen(TAB, "beforeunload", fix));
    assert.deepEqual(gated.page, { untrusted: true, dialog: { type: "beforeunload", message: "" } });
    if (removed) {
      assert.equal(answer.ok, false);
      assert.deepEqual([answer.prompt?.kind, answer.prompt?.site], ["site", "example.com"], "the step site asks, as for any act");
      assert.deepEqual(calls, []);
    } else {
      assert.equal(answer.ok, true, JSON.stringify(answer.error));
      assert.deepEqual(calls.map((given) => given.id), ["answer"]);
    }
  });
}

test("raceDialog gives the dialog of its tab, and drops its listener when the work ends", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  await attached(env, OTHER_TAB);
  const { raceDialog } = env.mods.dialog;

  const done = await raceDialog(TAB, Promise.resolve("value"));
  const raced = raceDialog(TAB, never());
  openDialog(env, "alert", "elsewhere", {}, OTHER_TAB);
  openDialog(env, "alert", "here");

  assert.deepEqual(done, { value: "value" });
  assert.deepEqual(await raced, { dialog: { type: "alert", message: "here" } });
});

test("raceDialog gives a dialog that is already open at once (#135)", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  openDialog(env, "confirm", "open");

  const raced = await env.mods.dialog.raceDialog(TAB, Promise.reject(new Error("no one hears this")));

  assert.deepEqual(raced, { dialog: { type: "confirm", message: "open" } });
});

// --- The mark fix and the panel row (#223, spec 17.3, Dialogs, item 7)

function dialogTabs(env: Env) {
  return env.chrome.storage.session.data.dialog_tabs ?? {};
}

test("#223 a navigate on a tab with the mark of a beforeunload dialog gets the navigate form of the mark fix, and another request the other form", async (t) => {
  const env = await bootCore(t, { navigate: sendOne });
  await detachWithDialog(env, "beforeunload", "");
  holdEnable(env.chrome);

  await deliver(env, "nav", "navigate", { url: LOCAL_URL });
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  const nav = responseTo(env.port, "nav");
  const read = await call(env, "read");

  assert.deepEqual(nav.error, dialogOpen(TAB, "beforeunload", MARK_NAVIGATE_FIX));
  assert.deepEqual(nav.page, { untrusted: true, dialog: { type: "beforeunload", message: "" } });
  assert.deepEqual(read.error, dialogOpen(TAB, "beforeunload", MARK_FIX), "at once, because the link stays");
});

test("#223 a mark on an example.com page gets the fix of the mark, not the fix of item 4", async (t) => {
  const env = await bootCore(t);
  setUrl(env, TAB, OTHER_SITE);
  await detachWithDialog(env);
  holdEnable(env.chrome);

  await deliver(env, "resume", "send");
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);

  assert.deepEqual(responseTo(env.port, "resume").error, dialogOpen(TAB, "confirm", MARK_FIX));
});

test("#223 a mark of a detach writes the title of its tab to dialog_tabs, and the reply of the next Page.enable drops it", async (t) => {
  const env = await bootCore(t);
  setTitle(env, TAB, "LBA click");
  await detachWithDialog(env);
  assert.deepEqual(dialogTabs(env), { [TAB]: "LBA click" });

  const after = await call(env, "after"); // The person answered the dialog.

  assert.equal(after.ok, true);
  assert.deepEqual(dialogTabs(env), {});
});

test("#223 a mark with no event (item 9) writes its row too, with an empty title for a tab with none, and the late reply drops it", async (t) => {
  const env = await bootCore(t);
  const held = holdEnable(env.chrome);
  await deliver(env, "first", "send");
  await tick(env, env.mods.cdp.ENABLE_LIMIT_MS);
  assert.deepEqual(dialogTabs(env), { [TAB]: "" }, "the panel names the tab by its id");

  held.resolve();
  await flush();

  assert.deepEqual(dialogTabs(env), {});
});

test("#223 a mark that goes before its title read returns leaves no row, and a mark that stays writes one", async (t) => {
  const env = await bootCore(t);
  const { dropDialogMark, markDialog } = env.mods.dialog;

  markDialog(TAB);
  dropDialogMark(TAB);
  await flush();
  assert.deepEqual(dialogTabs(env), {});

  markDialog(TAB);
  await flush();
  assert.deepEqual(dialogTabs(env), { [TAB]: "" });
});

test("#223 a tab that closes at its detach leaves no row, and another tab of the same detach keeps its row", async (t) => {
  const env = await bootCore(t);
  setTitle(env, TAB, "LBA click");
  setTitle(env, OTHER_TAB, "LBA other");
  await attached(env);
  await attached(env, OTHER_TAB);
  openDialog(env, "confirm", "Sure?");
  openDialog(env, "alert", "Hi", {}, OTHER_TAB);
  await flush();

  env.chrome.debugger.cancel();
  env.chrome.closeTab(TAB); // The title read of TAB fails.
  await tick(env, env.mods.cdp.DETACH_BATCH_MS);

  assert.deepEqual(dialogTabs(env), { [OTHER_TAB]: "LBA other" });
});

// --- Focus emulation (spec 17.3, Click, item 1)

function focusLog(env: Env) {
  return sent(env, FOCUS).map((entry) => entry.params.enabled);
}

test("withFocus sends true before fn and false after it", async (t) => {
  const env = await bootCore(t, {
    focus: (session) => session.withFocus(TAB, () => session.send(TAB, METHOD)),
  });

  const response = await call(env, "focus", "focus");

  assert.equal(response.ok, true);
  assert.deepEqual(commands(env.chrome), [...FIRST_ATTACH, FOCUS, METHOD, FOCUS]);
  assert.deepEqual(focusLog(env), [true, false]);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, FOCUS, METHOD, FOCUS]);
});

test("withFocus sends false also when fn throws", async (t) => {
  const env = await bootCore(t, {
    focus: (session) =>
      session.withFocus(TAB, async () => {
        throw new Error("boom");
      }),
  });

  const response = await call(env, "focus", "focus");

  assert.equal(response.error.message, "boom");
  assert.deepEqual(focusLog(env), [true, false]);
  assert.deepEqual(response.cdp, [...FIRST_ATTACH, FOCUS, FOCUS]);
});

test("a call that ends at the 30-second limit still sends focus off", async (t) => {
  const env = await bootCore(t, { focus: (session) => session.withFocus(TAB, never) });
  await deliver(env, "focus", "focus");
  assert.deepEqual(focusLog(env), [true]);

  await tick(env, LIMIT_MS);

  assert.equal(responseTo(env.port, "focus").error.code, "timeout");
  assert.deepEqual(focusLog(env), [true, false]);
  assert.deepEqual(responseTo(env.port, "focus").cdp, [...FIRST_ATTACH, FOCUS], "the off is after the answer");
});

test("a call that ends by abort still sends focus off", async (t) => {
  const env = await bootCore(t, { focus: (session) => session.withFocus(TAB, never) });
  await deliver(env, "focus", "focus");

  env.mods.dispatch.abort("stopped");
  await flush();

  assert.deepEqual(responseTo(env.port, "focus").error, stopped());
  assert.deepEqual(focusLog(env), [true, false]);
});

// The first focus command with `enabled` gets its reply only when `until` settles.
// The command is in the log at once.
function holdFocus(env: Env, enabled: boolean, until: Promise<unknown>) {
  const real = env.chrome.debugger.sendCommand;
  let held = false;
  env.chrome.debugger.sendCommand = async (target: any, method: string, params?: any) => {
    const reply = real(target, method, params);
    if (held || method !== FOCUS || params?.enabled !== enabled) return reply;
    held = true;
    reply.catch(() => {});
    await until;
    return reply;
  };
}

test("the off reply is not awaited while a dialog is open", async (t) => {
  const env = await bootCore(t, {
    act: (session) =>
      session.withFocus(TAB, async () => {
        openDialog(env, "alert", "Hi");
        return { result: { ok: true } };
      }),
  });
  await attached(env);
  holdFocus(env, false, never()); // A wait for the off reply would hold the act.

  const response = await call(env, "act", "act", { action: "click" });

  assert.equal(response.ok, true);
  assert.deepEqual(focusLog(env), [true, false]);
});

test("a dialog that opens while the off reply is out ends the wait", async (t) => {
  const env = await bootCore(t, {
    act: (session) => session.withFocus(TAB, async () => ({ result: { ok: true } })),
  });
  await attached(env);
  holdFocus(env, false, never()); // A wait for the off reply would hold the act.

  await deliver(env, "act", "act", { action: "click" });
  assert.equal(answered(env, "act"), false, "the act waits for the off reply");
  openDialog(env, "alert", "Hi");
  await flush();

  assert.equal(responseTo(env.port, "act").ok, true);
});

// --- The flight registry

test("abort(\"stopped\") ends an open tab_open and an open tab request with stopped at once (under 50 ms)", async (t) => {
  const { calls, probe } = recorder();
  const env = await bootCore(t, { tab_open: () => never(), read_page: () => never(), next: probe });
  env.port.deliver(request("open", "tab_open", {}));
  await deliver(env, "read", "read_page", { filter: "all" });
  assert.deepEqual(env.mods.dispatch.openCalls(TAB).map((given: any) => given.id), ["read"]);

  env.mods.dispatch.abort("stopped");
  await flush(); // The fake clock does not move.

  assert.deepEqual(responseTo(env.port, "open").error, stopped());
  assert.deepEqual(responseTo(env.port, "read").error, stopped());
  assert.deepEqual(env.mods.dispatch.openCalls(TAB), []);

  const next = await call(env, "next", "next");
  assert.equal(next.ok, true, "the chain moved on from the hung handler");
  assert.deepEqual(calls.map((given) => given.id), ["next"]);
});

test("abort with nothing open does nothing", async (t) => {
  const env = await bootCore(t);
  env.mods.dispatch.abort("stopped");
  await flush();
  assert.deepEqual(env.port.posted.filter((frame) => frame.type === "response"), []);
});

test("the end time of the last act or navigate that ran on a tab is kept, and other tools and refused calls leave it", async (t) => {
  const env = await bootCore(t, {
    act: async () => ({ result: {} }),
    navigate: async () => ({ result: {} }),
    read_page: async () => ({ result: {} }),
  });
  const before = Date.now();

  await call(env, "read", "read_page", { filter: "all" });
  setUrl(env, TAB, NO_ANSWER_URL);
  promptOf(await send(env, "act", { tab_id: TAB, action: "hover", ref: "e1" })); // A site prompt.
  await call(env, "not-owned", "act", { action: "hover", ref: "e1", tab_id: 99 });
  assert.equal(env.mods.dispatch.lastActionEnd(TAB), undefined, "a refused act ran nothing");
  assert.equal(env.mods.dispatch.lastActionEnd(99), undefined);
  setUrl(env, TAB, LOCAL_URL);
  await call(env, "act", "act", { action: "hover", ref: "e1" });
  const acted = env.mods.dispatch.lastActionEnd(TAB);
  await call(env, "nav", "navigate", { url: LOCAL_URL, tab_id: OTHER_TAB });

  assert.ok(acted >= before);
  assert.ok(env.mods.dispatch.lastActionEnd(OTHER_TAB) >= acted);
});

// --- No guard (#264): the step site is the only site rule of an act (spec 17.4, Site
// permission; the table "Behavioral equivalence" of #264)

test("an act and act dialog on an example.com page with a saved answer run, as on a loopback page, and read_page too", async (t) => {
  const { calls, probe } = recorder();
  const env = await bootCore(t, { act: probe, read_page: probe });

  setUrl(env, TAB, OTHER_SITE);
  const far = await call(env, "far", "act", { action: "click", ref: "e1" });
  const dialog = await call(env, "far-dialog", "act", { action: "dialog", accept: true });
  const read = await call(env, "read", "read_page", { filter: "all" });
  setUrl(env, TAB, LOCAL_URL);
  const local = await call(env, "local", "act", { action: "click", ref: "e1" });

  for (const response of [far, dialog, read, local]) assert.equal(response.ok, true, JSON.stringify(response.error));
  assert.deepEqual(calls.map((given) => given.id), ["far", "far-dialog", "read", "local"]);
});

test("an act and act dialog on an example.com page with no saved answer get one site prompt for example.com and no handler runs, and after a decline each gives site_not_allowed of the source user", async (t) => {
  const { calls, probe } = recorder();
  const env = await bootCore(t, { act: probe });
  await env.mods.permStore.removeSite("example.com");
  setUrl(env, TAB, OTHER_SITE);
  const click = { tab_id: TAB, action: "click", ref: "e1" };
  const dialog = { tab_id: TAB, action: "dialog", accept: true };

  const asked = promptOf(await send(env, "act", click));
  const joined = promptOf(await send(env, "act", dialog));
  assert.deepEqual([asked.kind, asked.site], ["site", "example.com"]);
  assert.equal(joined.id, asked.id);
  await answer(env, asked.id, "decline");

  assert.deepEqual((await send(env, "act", click)).error, SITE_DECLINED);
  assert.deepEqual((await send(env, "act", dialog)).error, SITE_DECLINED);
  assert.deepEqual(calls, []);
});

test("the owner check comes before the step site", async (t) => {
  const env = await bootCore(t, { act: async () => ({ result: {} }) });
  setUrl(env, 99, NO_ANSWER_URL);
  const response = await call(env, "act", "act", { action: "click", tab_id: 99 });
  assert.equal(response.error.code, "unknown_tab");
});

test("a tab that closes before the checks read its url gives unknown_tab", async (t) => {
  const env = await bootCore(t, { act: async () => ({ result: {} }) });
  env.chrome.tabs.closed.add(TAB);
  const response = await call(env, "act", "act", { action: "click" });
  assert.equal(response.error.code, "unknown_tab");
});

// --- The focus holder, nested frame sessions, and removed frames

test("the late off of a call past the limit does not end the focus of the next call", async (t) => {
  const inner = Promise.withResolvers<void>();
  const env = await bootCore(t, {
    focus: (session) => session.withFocus(TAB, async () => {
      await inner.promise;
      return { result: {} };
    }),
  });
  await attached(env);
  const gate = Promise.withResolvers<void>();
  holdFocus(env, true, gate.promise);

  await deliver(env, "a", "focus");
  await tick(env, LIMIT_MS);
  assert.equal(responseTo(env.port, "a").error.code, "timeout");
  await deliver(env, "b", "focus");
  gate.resolve();
  await flush();

  assert.deepEqual(focusLog(env), [true, true], "the on of a is late, and b holds the focus");
  inner.resolve();
  await flush();
  assert.equal(responseTo(env.port, "b").ok, true);
  assert.deepEqual(focusLog(env), [true, true, false]);
});

test("a frame session that detaches takes its child sessions with it", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  env.chrome.debugger.attachFrame(TAB, "s1", { url: FRAME_URL });
  env.chrome.debugger.attachFrame(TAB, "s2", { url: `${FRAME_URL}?inner` }, "s1");
  await flush();

  env.chrome.debugger.detachFrame(TAB, "s1");
  await flush();

  assert.equal(env.mods.tabState.frameSession(TAB, "s2"), undefined);
  assert.equal(env.mods.tabState.frameOf(TAB, "S2"), undefined);
});

test("Page.frameDetached drops a removed frame from the map and keeps a swapped one", async (t) => {
  const env = await bootCore(t);
  await attached(env);
  const { emit } = env.chrome.debugger;
  for (const id of ["C1", "C2"]) {
    emit(TAB, "Page.frameNavigated", { frame: { id, parentId: "TOP", loaderId: "L", url: LOCAL_URL } });
  }

  emit(TAB, "Page.frameDetached", { frameId: "C1", reason: "remove" });
  emit(TAB, "Page.frameDetached", { frameId: "C2", reason: "swap" });

  assert.equal(env.mods.tabState.frameOf(TAB, "C1"), undefined);
  assert.equal(env.mods.tabState.frameOf(TAB, "C2").url, LOCAL_URL);
});
