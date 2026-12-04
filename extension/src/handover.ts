// The handover (spec 17.4, Hand over and CAPTCHA, and Teardown and failure; D57 to D61,
// D63; plan 5.2, R11, R17, A22, A26, A31): the state `user` of a tab and its record in
// tab_safety, its alert in the side panel or in the prompt window with one notification,
// and each of its ends. It keeps nothing in worker memory. Each step runs on the chain of
// the prompt router, which owns the surfaces, so a handover and a prompt never open and
// close the prompt window at the same time. checks/state.ts reads the state for each act,
// navigate, tab_close, and secret_site, and wait_for reads it for `until: user_done`. #257
// starts a CAPTCHA handover and ends one whose widget went away, and #262 uses the same
// surfaces for the injection alert.

import { documentWidget } from "./captcha_match.js";
import { hostOf } from "./group.js";
import type { TabDrop } from "./group_lost.js";
import type { TeardownReason } from "./native.js";
import { sendEvent } from "./native.js";
import { clearAllHandoverNotes, clearHandoverNote, moveHandoverNote, notifyHandover } from "./notification.js";
import { closeWindowIfDone, newPlace, routerStep, showWindow } from "./prompt_router.js";
import type { HandoverDoneMessage } from "./prompts.js";
import type { TabReplace } from "./replace.js";
import type { Handover } from "./store.js";
import { readTab } from "./tab_read.js";
import { beginHandover, safetyEntries, safetyOf, takeHandover } from "./tab_safety.js";
import { bumpGeneration } from "./tree.js";

export type HandoverKind = Handover["kind"];
// `done` and `widget_gone` give the tab back to the agent (D60, D61). Each other end sends
// no event: Stop and client_gone, and a tab that closed or left its agent set (R17).
export type HandoverEnd = "done" | "widget_gone" | "stopped" | "client_gone" | "tab_closed";
const GIVES_BACK: readonly HandoverEnd[] = ["done", "widget_gone"];

// The tab comes to the front, in a window with the focus (D59). A failure is only logged,
// because the alert still shows.
async function toFront(tabId: number, windowId: number): Promise<void> {
  try {
    await Promise.all([chrome.tabs.update(tabId, { active: true }), chrome.windows.update(windowId, { focused: true })]);
  } catch (thrown) {
    console.error(thrown);
  }
}

// The focus comes first, so the alert goes to the panel of the window of the tab when that
// panel is open (the routing of a new prompt record). An alert in the window gets its
// notification now, the first time that it shows there, also when the window does not open.
async function startStep(tabId: number, client: string, kind: HandoverKind, reason?: string): Promise<void> {
  const { state, captcha_done } = await safetyOf(tabId);
  if (state === "user" || (kind === "captcha" && captcha_done === true)) return;
  const tab = await readTab(tabId);
  await toFront(tabId, tab.windowId);
  const handover: Handover = {
    kind,
    client,
    host: hostOf(tab.url || tab.pendingUrl || ""),
    ...(reason === undefined ? {} : { reason }),
    since: Date.now(),
    ...(await newPlace()),
  };
  if (!(await beginHandover(tabId, handover))) return;
  if (handover.surface === "window") {
    // A failed open is only logged, as for a new prompt record: the state is `user` now,
    // so the call gives its result and the event goes out.
    try {
      await showWindow();
    } catch (thrown) {
      console.error(thrown);
    }
    await notifyHandover(tabId, handover);
  }
  if (kind === "captcha") sendEvent({ name: "captcha_detected", client, tab_id: tabId });
}

// A tab in state `user` changes nothing, so a second hand_over keeps the first record, and a
// second CAPTCHA start sends no second captcha_detected. A CAPTCHA start on a document that
// has `captcha_done` changes nothing either (captcha.ts says why). `reason` is only for
// `request`.
export function startHandover(tabId: number, client: string, kind: HandoverKind, reason?: string): Promise<void> {
  return routerStep(() => startStep(tabId, client, kind, reason));
}

// State `agent`, no record, and no notification. The window closes when it shows nothing
// more (plan 6.3). A closed tab can lose its entry before this step (dropSafety in the
// onRemoved listener). Then this step cannot tell where its alert was, so it checks the
// window too. An end by the person also raises the generation with no read, so a ref of
// before returns stale_ref, and sends user_done to the client of the record (D61, D63).
// Done on a CAPTCHA record also sets `captcha_done` (#257), and so does Done on a request
// record whose stored tree shows a sign then (#468): a solved widget keeps its names, so with
// no flag the next read of the same document would start a CAPTCHA handover on the widget
// that the person just handled. The match reads the stored tree before takeHandover, and
// before bumpGeneration drops it, and only a stored tree of the document that the tab shows
// at Done counts (documentWidget), so a sign of a page that the person left sets no flag.
// `widget_gone` ends only a CAPTCHA record, so a record that came after the reads of
// wait_for stays.
async function endStep(tabId: number, how: HandoverEnd): Promise<void> {
  if (how === "widget_gone" && (await safetyOf(tabId)).handover?.kind !== "captcha") return;
  const done = how === "done";
  const ended = await takeHandover(tabId, done, done && documentWidget(tabId));
  await clearHandoverNote(tabId);
  if (ended === null || ended.surface === "window") await closeWindowIfDone();
  if (ended === null || !GIVES_BACK.includes(how)) return;
  bumpGeneration(tabId);
  sendEvent({ name: "user_done", client: ended.client, tab_id: tabId });
}

export function endHandover(tabId: number, how: HandoverEnd): Promise<void> {
  return routerStep(() => endStep(tabId, how));
}

async function handoverTabs(matches: (handover: Handover) => boolean): Promise<number[]> {
  const entries = Object.entries(await safetyEntries());
  return entries.flatMap(([tabId, { handover }]) => (handover !== undefined && matches(handover) ? [Number(tabId)] : []));
}

// Stop ends each handover with no event, and the tabs stay open (UC44).
export function stopHandovers(): Promise<void> {
  return routerStep(async () => {
    for (const tabId of await handoverTabs(() => true)) await endStep(tabId, "stopped");
  });
}

// client_gone ends each handover of the client with no event (D61, UC44).
export function endClientHandovers(client: string): Promise<void> {
  return routerStep(async () => {
    for (const tabId of await handoverTabs((handover) => handover.client === client)) {
      await endStep(tabId, "client_gone");
    }
  });
}

// The hook of onTabDropped: a tab that closed, or that left its agent set and stays open,
// ends its handover with no event (R17). Its mode, sticky ids, and masked nodes stay.
export function dropTabHandover({ tabId }: Pick<TabDrop, "tabId">): Promise<void> {
  return endHandover(tabId, "tab_closed");
}

// The hook of onTabReplaced: moveSafety moved the record to the new id before the hooks,
// and the notification follows it (R17).
export function moveHandoverTab({ added, removed }: TabReplace): Promise<void> {
  return routerStep(async () => {
    const { handover } = await safetyOf(added);
    if (handover !== undefined) await moveHandoverNote(removed, added, handover);
  });
}

// A worker start and a port loss empty each tab set, and teardownSafety drops the state and
// the record of each tab (A22, A26, A31). Here each handover notification goes, and the
// window closes when it shows nothing more. No user_done goes out, and no window opens.
// The step runs on the chain, after a start that was on its way at the teardown: that
// start can write its record after teardownSafety, so each record left goes here too.
// runTeardown never passes `stop`; the check keeps this hook right if that changes.
export async function teardownHandovers(reason: TeardownReason): Promise<void> {
  if (reason === "stop") return;
  await routerStep(async () => {
    for (const tabId of await handoverTabs(() => true)) await takeHandover(tabId);
    await clearAllHandoverNotes();
    await closeWindowIfDone();
  });
}

function isHandoverDone(message: unknown): message is HandoverDoneMessage {
  const { type, tab_id } = (message ?? {}) as Partial<Record<keyof HandoverDoneMessage, unknown>>;
  return type === "handover_done" && Number.isInteger(tab_id);
}

// The page message of Done (R11). A message with no integer tab id, or for a tab with no
// handover record, changes nothing and sends no event. It returns nothing, because a
// sendMessage waits on a listener that returns true.
export function handleHandoverMessage(message: unknown): void {
  if (!isHandoverDone(message)) return;
  const tabId = message.tab_id;
  routerStep(async () => {
    if ((await safetyOf(tabId)).handover !== undefined) await endStep(tabId, "done");
  }).catch(console.error);
}
