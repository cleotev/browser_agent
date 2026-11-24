// The handover (#254; spec 17.4, Hand over and CAPTCHA, and Teardown and failure; D57 to
// D61, D63 to D65; plan R3, R11, R17, A22, A26, A31): the state `user`, hand_over, the
// alert on the panel or in the window with one notification, Done, and each end. The
// worker runs on the fake clock with the real tools, and the frames go through dispatch.
// wait_for until user_done is in wait_for.test.ts, and the `!` rows in badge.test.ts.

import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { buttons, PAGE_URL, root, setTrees, TREE } from "./ax_trees.ts";
import {
  bindRecord,
  bootPage,
  bootWorker,
  CLIENT,
  clientGone,
  type Env,
  fakeChrome,
  FIRST_WINDOW,
  flush,
  openBlank,
  openPanel,
  openPromptPage,
  promptsOf,
  request,
  responseTo,
  restart,
  sayHello,
  tick,
  validateResult,
} from "./fake_chrome.ts";
import { find, type FakeDocument, textsOf } from "./fake_dom.ts";
import { OTHER_CLIENT, OTHER_TAB, own, send, TAB } from "./prompt_kit.ts";

const HOST = "127.0.0.1:8765";
const REASON = "Pick a seat";
const NOTE = `lba-handover-${TAB}`;
const USER_HAS_CONTROL = {
  code: "user_has_control",
  message: "The user has control of this tab.",
  fix: "Call `wait_for` with `until: user_done`.",
  source: "builtin",
};
// S2 and the help line of S4 (plan 6.2).
const S2 = [`hermes asks you to do a step on ${HOST}.`, `Reason: ${REASON}`, "Do the step in the tab, then click Done.", "Done"];
const S4_HELP = "You can close this window. The alert stays in the side panel until you click Done.";
const PROMPT_URL = "chrome-extension://lba-test-extension/prompt.html";
const WAKE_GRACE_MS = 2_000; // prompt_router.ts, the wait of a worker start for a panel.

// A worker on the fake clock with two clients that said hello, TAB of CLIENT and OTHER_TAB
// of OTHER_CLIENT on a loopback page with a saved site answer, and a tree for read_page.
async function bootHandover(t: TestContext): Promise<Env> {
  const env = await bootWorker(t, { clock: true });
  await sayHello(env, "hermes");
  await sayHello(env, "codex", OTHER_CLIENT);
  await own(env, CLIENT, TAB, PAGE_URL);
  await own(env, OTHER_CLIENT, OTHER_TAB, PAGE_URL);
  setTrees(env.chrome, { top: root(...buttons("Buy now", "Add")) });
  return env;
}

const handOver = (env: Env, tabId = TAB, reason = REASON, client = CLIENT) =>
  send(env, "hand_over", { tab_id: tabId, reason }, client);

const entryOf = (env: Env, tabId = TAB) => env.chrome.storage.session.data.tab_safety?.[tabId];
const recordOf = (env: Env, tabId = TAB) => entryOf(env, tabId)?.handover;
const noteIds = (env: Env) => [...env.chrome.notifications.shown];
const commandCount = (env: Env) => env.chrome.debugger.log.length;
const treeReads = (env: Env) => env.chrome.debugger.logged("sendCommand").filter(({ method }) => method === TREE).length;
const popups = (env: Env) => env.chrome.windows.list.filter(({ type }) => type === "popup");

// The two handover events on each port, the old ports of a restart too.
function handoverEvents(env: Env) {
  return env.chrome.ports.flatMap((port) =>
    port.posted.filter((frame) => frame.type === "event" && (frame.name === "user_done" || frame.name === "captcha_detected")),
  );
}

const event = (name: string, tabId = TAB, client = CLIENT) => ({ v: 3, type: "event", name, client, tab_id: tabId });

async function done(env: Env, tabId: number | unknown = TAB) {
  await env.chrome.runtime.sendMessage({ type: "handover_done", tab_id: tabId });
  await flush();
}

function press(doc: FakeDocument, text: string) {
  const found = find(doc.body, "button", text);
  assert.ok(found, `no button ${text}`);
  found.click();
}

// --- The HOP test (Chain: hand_over in, the state user out to checks/state.ts)

test("HOP after a hand_over through dispatch, act, navigate, and tab_close return user_has_control with no CDP command, and read_page works", async (t) => {
  const env = await bootHandover(t);
  const handed = await handOver(env);
  assert.equal(handed.ok, true, JSON.stringify(handed.error));
  assert.equal(entryOf(env).state, "user");

  const before = commandCount(env);
  const refusals = [
    ["act", { tab_id: TAB, action: "click", ref: "e1" }],
    ["navigate", { tab_id: TAB, url: PAGE_URL }],
    ["tab_close", { tab_id: TAB }],
  ] as const;
  for (const [tool, args] of refusals) {
    const response = await send(env, tool, args);
    assert.equal(response.ok, false, tool);
    assert.deepEqual(response.error, USER_HAS_CONTROL, tool);
  }
  assert.equal(commandCount(env), before, "the fake debugger got no command");
  assert.equal(env.chrome.tabs.closed.has(TAB), false);

  const read = await send(env, "read_page", { tab_id: TAB, filter: "all" });
  assert.equal(read.ok, true, JSON.stringify(read.error));
  assert.ok(treeReads(env) > 0);

  // The other tab of another client is not in the state user.
  const other = await send(env, "act", { tab_id: OTHER_TAB, action: "click", ref: "e1" }, OTHER_CLIENT);
  assert.notEqual(other.error?.code, "user_has_control");
});

// --- hand_over

test("hand_over returns state user with no CDP command and no captcha_detected, and makes the tab active; a second call returns the same and keeps the first record", async (t) => {
  const env = await bootHandover(t);
  const commands = commandCount(env);
  const first = await handOver(env);
  assert.equal(first.ok, true, JSON.stringify(first.error));
  validateResult("hand_over", first.result);
  assert.deepEqual(first.result, {
    tab_id: TAB,
    page: { untrusted: true, url: PAGE_URL, title: "" },
    result: { state: "user" },
  });
  assert.deepEqual(first.cdp, []);
  assert.equal(commandCount(env), commands, "the fake debugger got nothing");
  assert.deepEqual(handoverEvents(env), []);
  assert.deepEqual(env.chrome.tabs.updateCalls, [{ tabId: TAB, active: true }]);
  assert.deepEqual(env.chrome.windows.updates.at(0), { windowId: FIRST_WINDOW, properties: { focused: true } });
  const record = structuredClone(recordOf(env));
  assert.deepEqual(record, { kind: "request", client: CLIENT, host: HOST, reason: REASON, since: 0, surface: "window" });
  assert.equal(env.chrome.notifications.created.length, 1);

  await tick(env, 1_000);
  const second = await handOver(env, TAB, "Another step");
  assert.deepEqual(second.result, first.result);
  assert.deepEqual(recordOf(env), record, "the first record stays");
  assert.equal(env.chrome.notifications.created.length, 1, "no second notification");
  assert.equal(env.chrome.tabs.updateCalls.length, 1);
});

test("a hand_over on a tab of another client, or a stopped agent, starts no handover", async (t) => {
  const env = await bootHandover(t);
  const foreign = await handOver(env, OTHER_TAB);
  assert.equal(foreign.error.code, "unknown_tab");
  assert.equal(entryOf(env, OTHER_TAB), undefined);

  env.chrome.commands.press();
  await flush();
  const stopped = await handOver(env);
  assert.equal(stopped.error.code, "stopped");
  assert.equal(entryOf(env), undefined);
  assert.deepEqual(noteIds(env), []);
});

// --- The surface, the notification, and the window close (D59, D65, R3)

test("with an open panel in the window of the tab, the alert is on that panel and no notification exists", async (t) => {
  const env = await bootHandover(t);
  const doc = await openPanel(env, FIRST_WINDOW);
  await handOver(env);
  await flush();
  assert.deepEqual(recordOf(env), { kind: "request", client: CLIENT, host: HOST, reason: REASON, since: 0, surface: "panel", panel_window_id: FIRST_WINDOW });
  assert.deepEqual(await env.chrome.notifications.getAll(), {});
  assert.deepEqual(env.chrome.notifications.created, []);
  assert.deepEqual(popups(env), []);
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S2.slice(0, 3).concat("Done"));
});

test("with no panel, the extension window opens, getAll has the one id of the tab, and the create had the title LBA needs you", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await flush();
  assert.equal(popups(env).length, 1);
  assert.deepEqual(env.chrome.windows.createCalls.at(-1), { type: "popup", url: PROMPT_URL, width: 420, height: 320 });
  // The fake gives ids only, each with the value true, as Chrome does (R3).
  assert.deepEqual(await env.chrome.notifications.getAll(), { [NOTE]: true });
  assert.deepEqual(env.chrome.notifications.created, [
    {
      id: NOTE,
      options: {
        type: "basic",
        iconUrl: "chrome-extension://lba-test-extension/icon128.png",
        title: "LBA needs you",
        message: `hermes asks you to do a step on ${HOST}.`,
      },
    },
  ]);
});

test("a close of the extension window leaves the state user and the record with window_closed, sends no event, and the panel then shows the alert", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await flush();
  const [popup] = popups(env);
  env.chrome.closeWindow(popup.id);
  await flush();

  assert.equal(entryOf(env).state, "user");
  assert.deepEqual(recordOf(env), { kind: "request", client: CLIENT, host: HOST, reason: REASON, since: 0, surface: "window", window_closed: true });
  assert.deepEqual(handoverEvents(env), []);
  assert.deepEqual(popups(env), [], "no window opens again");
  assert.deepEqual(noteIds(env), [NOTE], "the notification stays");

  // S4: "The alert stays in the side panel until you click Done."
  const doc = await openPanel(env, FIRST_WINDOW);
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S2);
  press(doc, "Done");
  await flush();
  assert.deepEqual(handoverEvents(env), [event("user_done")]);
});

test("a panel that closes moves its alert to the window, and the notification shows then", async (t) => {
  const env = await bootHandover(t);
  await openPanel(env, FIRST_WINDOW);
  await handOver(env);
  await flush();
  assert.deepEqual(noteIds(env), []);

  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  assert.deepEqual(recordOf(env), { kind: "request", client: CLIENT, host: HOST, reason: REASON, since: 0, surface: "window" });
  assert.equal(popups(env).length, 1);
  assert.deepEqual(noteIds(env), [NOTE]);
  assert.equal(env.chrome.notifications.created.length, 1);
});

// --- The pages (R11)

const handoverRecord = (fields: object = {}) => ({ kind: "request", client: CLIENT, host: HOST, reason: REASON, since: 0, surface: "window", ...fields });
const userEntry = (handover: object) => ({ state: "user", mode: null, sticky: [], masked: [], handover });
const CLIENTS = { [CLIENT]: { client_name: "hermes", client_path: "/bin/hermes", label: null, profile_directory: null, paired: false } };

// A page with no worker on seeded storage, whose messages are recorded.
function recordedChrome(t: TestContext, session: object) {
  const env = bootPage(t, fakeChrome({ storage: { session } }), true);
  const sent: unknown[] = [];
  env.chrome.runtime.sendMessage = async (message: unknown) => void sent.push(message);
  return { ...env, sent };
}

test("the panel page shows the alert of its surface from tab_safety with no prompt, and Done sends handover_done", async (t) => {
  const panelSession = { clients: CLIENTS, tab_safety: { [TAB]: userEntry(handoverRecord({ surface: "panel", panel_window_id: FIRST_WINDOW })) } };
  const panel = recordedChrome(t, panelSession);
  const panelDoc = await openPanel(panel, FIRST_WINDOW);
  assert.deepEqual(textsOf(panelDoc.body).slice(0, 4), S2);
  press(panelDoc, "Done");
  assert.deepEqual(panel.sent, [{ type: "handover_done", tab_id: TAB }]);
});

test("the window page shows the alert of its surface from tab_safety with no prompt, with the help line of S4, and Done sends handover_done", async (t) => {
  const windowSession = { clients: CLIENTS, tab_safety: { [TAB]: userEntry(handoverRecord()) } };
  const window = recordedChrome(t, windowSession);
  const page = await openPromptPage(window);
  assert.deepEqual(textsOf(page.doc.body), ["LBA", ...S2, S4_HELP]);
  press(page.doc, "Done");
  assert.deepEqual(window.sent, [{ type: "handover_done", tab_id: TAB }]);
});

test("a page shows only the alerts of its surface: the window no closed-window record, a panel no record of another panel", async (t) => {
  const session = {
    clients: CLIENTS,
    tab_safety: {
      [TAB]: userEntry(handoverRecord({ surface: "panel", panel_window_id: 9 })),
      [OTHER_TAB]: userEntry(handoverRecord({ window_closed: true })),
    },
  };
  const env = recordedChrome(t, session);
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body), ["This request ended.", "Close"]);
  const doc = await openPanel(env, FIRST_WINDOW);
  assert.equal(textsOf(doc.body).filter((text) => text === "Done").length, 1, "only the closed-window record");
});

test("with one open prompt and one alert in the window, the page shows both, the alert first, and the prompt has no queue line", async (t) => {
  const prompts = promptsOf(bindRecord());
  const env = recordedChrome(t, { clients: CLIENTS, prompts, tab_safety: { [TAB]: userEntry(handoverRecord()) } });
  const page = await openPromptPage(env);
  const texts = textsOf(page.doc.body);
  assert.deepEqual(texts.slice(0, 6), ["LBA", ...S2, S4_HELP]);
  assert.equal(texts[6], "Record this browser as Work (Profile 1) for hermes?");
  assert.equal(texts.some((text) => text.startsWith("Request ")), false);
});

test("with one open prompt and one alert on the panel, the panel shows both, the alert first, and the prompt has no queue line", async (t) => {
  const panelPrompts = promptsOf(bindRecord({ surface: "panel", panel_window_id: FIRST_WINDOW }));
  const panelSession = {
    clients: CLIENTS,
    prompts: panelPrompts,
    tab_safety: { [TAB]: userEntry(handoverRecord({ surface: "panel", panel_window_id: FIRST_WINDOW })) },
  };
  const panel = recordedChrome(t, panelSession);
  const doc = await openPanel(panel, FIRST_WINDOW);
  const panelTexts = textsOf(doc.body);
  assert.deepEqual(panelTexts.slice(0, 5), [...S2, "Record this browser as Work (Profile 1) for hermes?"]);
  assert.equal(panelTexts.some((text) => text.startsWith("Request ")), false);
});

test("a write of a handover record repaints the open panel and the open window", async (t) => {
  const env = recordedChrome(t, { clients: CLIENTS });
  const doc = await openPanel(env, FIRST_WINDOW);
  const page = await openPromptPage(env);
  assert.equal(textsOf(doc.body).includes("Done"), false);

  await env.chrome.storage.session.set({
    tab_safety: {
      [TAB]: userEntry(handoverRecord({ surface: "panel", panel_window_id: FIRST_WINDOW })),
      [OTHER_TAB]: userEntry({ kind: "captcha", client: CLIENT, host: HOST, since: 1, surface: "window" }),
    },
  });
  await flush();
  assert.deepEqual(textsOf(doc.body).slice(0, 4), S2);
  assert.deepEqual(textsOf(page.doc.body), [
    "LBA",
    `A CAPTCHA appeared on ${HOST}. Solve it in the tab, then click Done.`,
    "Tab of hermes",
    "Done",
    S4_HELP,
  ]);
});

test("a press of Done in the panel and in the window ends the handover through the onMessage listener of the worker", async (t) => {
  const env = await bootHandover(t);
  const doc = await openPanel(env, FIRST_WINDOW);
  await handOver(env);
  await flush();
  press(doc, "Done");
  await flush();
  assert.deepEqual(handoverEvents(env), [event("user_done")]);
  assert.equal(entryOf(env), undefined);
  assert.equal(textsOf(doc.body).includes("Done"), false);

  env.chrome.closePanel(FIRST_WINDOW);
  await flush();
  await handOver(env);
  await flush();
  const page = await openPromptPage(env);
  assert.deepEqual(textsOf(page.doc.body), ["LBA", ...S2, S4_HELP]);
  press(page.doc, "Done");
  await flush();
  assert.deepEqual(handoverEvents(env), [event("user_done"), event("user_done")]);
  assert.deepEqual(popups(env), [], "the window shows nothing more and closes");
  assert.deepEqual(noteIds(env), []);
});

// --- Done

test("a handover_done with no tab_id, with a tab_id that is not an integer, or for a tab with no record changes nothing", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await flush();
  const entry = structuredClone(entryOf(env));
  for (const message of [{ type: "handover_done" }, { type: "handover_done", tab_id: "21" }, { type: "handover_done", tab_id: 21.5 }, { type: "handover_done", tab_id: OTHER_TAB }, { type: "handover_done", tab_id: 99 }]) {
    await env.chrome.runtime.sendMessage(message);
    await flush();
  }
  assert.deepEqual(entryOf(env), entry);
  assert.deepEqual(noteIds(env), [NOTE]);
  assert.deepEqual(handoverEvents(env), []);
});

test("Done sets state agent, removes the record and the notification, and sends one user_done with the client of the owner", async (t) => {
  const env = await bootHandover(t);
  await env.mods.tabSafety.maskNode(TAB, { node: 7 });
  await handOver(env);
  await flush();
  await done(env);
  assert.deepEqual(entryOf(env), { state: "agent", mode: null, sticky: [], masked: [{ node: 7 }] });
  assert.deepEqual(noteIds(env), []);
  assert.deepEqual(handoverEvents(env), [event("user_done")]); // The schema check runs after the test.
  assert.equal(env.chrome.action.text, "ON");

  await done(env);
  assert.equal(handoverEvents(env).length, 1, "a second Done sends nothing");
});

test("after Done the generation is one higher with no tree read, and a ref of before returns stale_ref", async (t) => {
  const env = await bootHandover(t);
  const read = await send(env, "read_page", { tab_id: TAB, filter: "all" });
  assert.equal(read.ok, true, JSON.stringify(read.error));
  const generation = env.mods.tree.generationOf(TAB);
  assert.ok(generation > 0);
  await handOver(env);
  const reads = treeReads(env);
  await done(env);
  assert.equal(env.mods.tree.generationOf(TAB), generation + 1);
  assert.equal(treeReads(env), reads, "no Accessibility.getFullAXTree went out");

  const act = await send(env, "act", { tab_id: TAB, action: "click", ref: "e1" });
  assert.equal(act.error?.code, "stale_ref", JSON.stringify(act));
});

// --- captcha_detected (D63; #257 starts it)

test("startHandover with captcha sends one captcha_detected with client and tab_id, and a second start sends none", async (t) => {
  const env = await bootHandover(t);
  await env.mods.handover.startHandover(TAB, CLIENT, "captcha");
  await flush();
  assert.deepEqual(handoverEvents(env), [event("captcha_detected")]);
  assert.deepEqual(recordOf(env), { kind: "captcha", client: CLIENT, host: HOST, since: 0, surface: "window" });
  assert.equal(env.chrome.notifications.created[0].options.message, `A CAPTCHA appeared on ${HOST}. Solve it in the tab, then click Done.`);

  await env.mods.handover.startHandover(TAB, CLIENT, "captcha");
  await handOver(env);
  await flush();
  assert.deepEqual(handoverEvents(env), [event("captcha_detected")]);
  assert.equal(recordOf(env).kind, "captcha");

  await env.mods.handover.endHandover(TAB, "widget_gone");
  await flush();
  assert.deepEqual(handoverEvents(env), [event("captcha_detected"), event("user_done")]);
});

// --- The ends with no event: Stop, client_gone, a tab close, a leave (UC44, R17)

test("Stop during a handover sets state agent with no record, no notification, and no user_done, the tab stays open, and an open wait_for user_done returns stopped", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await flush();
  env.port.deliver(request("wait-1", "wait_for", { tab_id: TAB, until: "user_done", quiet_ms: 1_500 }));
  await flush();

  env.chrome.commands.press();
  await flush();
  assert.equal(entryOf(env), undefined);
  assert.deepEqual(noteIds(env), []);
  assert.deepEqual(handoverEvents(env), []);
  assert.equal(env.chrome.tabs.closed.has(TAB), false);
  assert.deepEqual(popups(env), [], "the window shows nothing more and closes");
  const waited = responseTo(env.port, "wait-1");
  assert.equal(waited.error.code, "stopped");
  await tick(env, 30_000);
  assert.equal(env.port.posted.filter((frame) => frame.id === "wait-1").length, 1, "one answer");
});

test("client_gone ends the handover of the client only, with no event", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await handOver(env, OTHER_TAB, REASON, OTHER_CLIENT);
  await flush();
  env.port.deliver(clientGone(CLIENT));
  await flush();
  assert.equal(recordOf(env), undefined);
  assert.equal(recordOf(env, OTHER_TAB).client, OTHER_CLIENT);
  assert.deepEqual(noteIds(env), [`lba-handover-${OTHER_TAB}`]);
  assert.deepEqual(handoverEvents(env), []);
  assert.equal(env.chrome.tabs.closed.has(TAB), false);
});

test("a tab close ends the handover with no event, clears the notification, and closes the window that shows nothing more", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await flush();
  env.chrome.closeTab(TAB);
  await flush();
  assert.equal(entryOf(env), undefined);
  assert.deepEqual(noteIds(env), []);
  assert.deepEqual(popups(env), []);
  assert.deepEqual(handoverEvents(env), []);
});

test("R17 a tab that leaves its agent set and stays open ends its handover with no event, and keeps its mode, sticky ids, and masked nodes", async (t) => {
  const env = await bootHandover(t);
  const tab = await openBlank(env, "open");
  const handed = await handOver(env, tab);
  assert.equal(handed.ok, true, JSON.stringify(handed.error));
  const s = env.mods.tabSafety;
  const mode = { mode: "ask_each", reason: "injection", source: "builtin" };
  await s.setMode(tab, mode);
  await s.addSticky(tab, { node: 5 });
  await s.maskNode(tab, { node: 7 });
  await flush();
  assert.equal(env.chrome.action.text, "!");
  assert.deepEqual(noteIds(env), [`lba-handover-${tab}`]);

  await env.chrome.tabs.ungroup(tab); // The person drags the tab out of the agent group.
  await flush();
  assert.equal(env.chrome.tabs.closed.has(tab), false);
  assert.deepEqual(entryOf(env, tab), { state: "agent", mode, sticky: [{ node: 5 }], masked: [{ node: 7 }] });
  assert.deepEqual(noteIds(env), []);
  assert.notEqual(env.chrome.action.text, "!");
  await done(env, tab);
  assert.deepEqual(handoverEvents(env), []);
});

// --- A replaced tab and a detach (R17, A22)

test("R17 after onReplaced during a handover, the notification has the new id, and Done on the new id clears it and sends one user_done with the new id", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await flush();
  const added = env.chrome.discardTab(TAB);
  await flush();
  assert.deepEqual(await env.chrome.notifications.getAll(), { [`lba-handover-${added}`]: true });
  assert.equal(recordOf(env, added).reason, REASON);
  assert.equal(entryOf(env, TAB), undefined);

  await done(env, added);
  assert.deepEqual(await env.chrome.notifications.getAll(), {});
  assert.deepEqual(handoverEvents(env), [event("user_done", added)]);
});

test("a replaced tab with no notification, as an alert on the panel, makes none", async (t) => {
  const env = await bootHandover(t);
  await openPanel(env, FIRST_WINDOW);
  await handOver(env);
  await flush();
  const added = env.chrome.discardTab(TAB);
  await flush();
  assert.equal(recordOf(env, added).surface, "panel");
  assert.deepEqual(env.chrome.notifications.created, []);
});

test("A22 after a debugger detach the state user and the record stay, and act returns user_has_control", async (t) => {
  const env = await bootHandover(t);
  await env.mods.cdp.attach(CLIENT, TAB);
  await handOver(env);
  await flush();
  const record = structuredClone(recordOf(env));
  env.chrome.debugger.cancel();
  await flush();
  assert.equal(env.chrome.debugger.attached.size, 0);
  assert.equal(entryOf(env).state, "user");
  assert.deepEqual(recordOf(env), record);
  const act = await send(env, "act", { tab_id: TAB, action: "click", ref: "e1" });
  assert.deepEqual(act.error, USER_HAS_CONTROL);
});

// --- A worker start and a port loss (A22, A26, A31)

async function handedWithMask(env: Env) {
  await handOver(env);
  await env.mods.tabSafety.maskNode(TAB, { node: 7 });
  await flush();
  assert.equal(env.chrome.action.text, "!");
  assert.deepEqual(noteIds(env), [NOTE]);
}

test("A22 A26 after a worker start the old tab has no state user and no record, the notification is cleared, no window opens, no ! shows, no user_done goes out, and a masked node stays", async (t) => {
  const env = await bootHandover(t);
  await handedWithMask(env);
  const creates = env.chrome.windows.createCalls.length;

  await restart(env);
  await tick(env, WAKE_GRACE_MS);
  assert.deepEqual(entryOf(env), { state: "agent", mode: null, sticky: [], masked: [{ node: 7 }] });
  assert.deepEqual(noteIds(env), []);
  assert.equal(env.chrome.windows.createCalls.length, creates, "no window opens");
  assert.deepEqual(popups(env), [], "the window shows nothing more and closes");
  assert.notEqual(env.chrome.action.text, "!");
  assert.deepEqual(handoverEvents(env), []);

  await sayHello(env, "hermes");
  const act = await send(env, "act", { tab_id: TAB, action: "click", ref: "e1" });
  assert.equal(act.error.code, "unknown_tab");
});

test("A31 after a port loss the old tab has no state user and no record, the notification is cleared, no ! shows, no user_done goes out, and a masked node stays", async (t) => {
  const env = await bootHandover(t);
  await handedWithMask(env);
  env.port.close("Native host has exited.");
  await flush();
  assert.deepEqual(entryOf(env), { state: "agent", mode: null, sticky: [], masked: [{ node: 7 }] });
  assert.deepEqual(noteIds(env), []);
  assert.deepEqual(popups(env), []);
  assert.notEqual(env.chrome.action.text, "!");
  assert.deepEqual(handoverEvents(env), []);
});

test("teardownHandovers does nothing for stop", async (t) => {
  const env = await bootHandover(t);
  await handOver(env);
  await flush();
  await env.mods.handover.teardownHandovers("stop");
  await flush();
  assert.deepEqual(noteIds(env), [NOTE]);
  assert.equal(popups(env).length, 1);
});

// The badge shows ! while a tab is in state user, and ? wins over it (D64).
test("the badge shows ! during a handover, ? while a prompt is open too, and ON after Done", async (t) => {
  const env = await bootHandover(t);
  await flush();
  assert.equal(env.chrome.action.text, "ON");
  await handOver(env);
  await flush();
  assert.equal(env.chrome.action.text, "!");
  await env.mods.store.updatePrompts(() => promptsOf(bindRecord()));
  await flush();
  assert.equal(env.chrome.action.text, "?");
  await env.mods.store.updatePrompts(() => ({}));
  await flush();
  assert.equal(env.chrome.action.text, "!");
  await done(env);
  assert.equal(env.chrome.action.text, "ON");
});
