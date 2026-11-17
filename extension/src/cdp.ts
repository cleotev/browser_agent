// The one owner of chrome.debugger. Tools send through a per-call session, so
// that each response lists what that call sent. Any detach ends the session for
// good as far as a running call knows, so a call that saw one never attaches again
// by itself: Cancel is a revocation by the user, and an own detach gave the tab up.
// Each attach turns on Page and auto-attach, and one router takes the events of the
// tab and of its frame sessions (spec 17.3, Frames, Dialogs, and CDP).

import { ToolError, objectOf, text, timeoutError, unknownTabError } from "./dispatch.js";
import type { CallEvent, ToolCall } from "./dispatch.js";
import { detachAccepted, detachedError, mapFailure, staleSessionError } from "./cdp_errors.js";
import { dialogClosed, dialogOf, dialogOpened, raceDialog, resetDialog } from "./dialog.js";
import { sendEvent } from "./native.js";
import type { OutboundEvent, TeardownReason } from "./native.js";
import type { DetachReason, DialogType, FailureDialog, ProtocolError } from "./proto.js";
import { DIALOG_TYPES } from "./proto.js";
import { isGone, ownerOf } from "./store.js";
import type { FrameSession, TabState } from "./tab_state.js";
import { createState, dropState, frameSession, stateOf } from "./tab_state.js";

const CDP_VERSION = "1.3";
export const DETACH_BATCH_MS = 100;
export const FOCUS_METHOD = "Emulation.setFocusEmulationEnabled";

// The commands of each attach, to the top session and to each frame session. Both
// stay on until the detach (spec 17.3, CDP).
const ATTACH_COMMANDS: ReadonlyArray<readonly [string, object | undefined]> = [
  ["Page.enable", undefined],
  ["Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true }],
];

export interface CdpSession {
  // With `sessionId`, the command goes to that frame session of the tab.
  send<R = Record<string, unknown>>(
    tabId: number,
    method: string,
    params?: object,
    sessionId?: string,
  ): Promise<R>;
  // Focus emulation on around `fn` (spec 17.3, Click, item 1).
  withFocus<T>(tabId: number, fn: () => Promise<T>): Promise<T>;
}

export type ResetHook = (tabId: number) => void;

type DetachEvent = Extract<OutboundEvent, { name: "debugger_detached" }>;
type Params = Record<string, unknown>;

// Pending means attaching, resolved means attached, absent means neither. The
// entry is the promise, so that callers on one tab share one attach.
const links = new Map<number, Promise<void>>();

// The detaches that wait for the flush.
const pending = new Map<number, DetachReason>();
let timer: ReturnType<typeof setTimeout> | null = null;

// The fence. A call takes `detaches` when it arrives, and a tab whose `cutAt` is
// above that value was detached since then. The arrival counts, so a call that
// waits on the tab chain sees a Cancel too, and the daemon's blocked set cannot
// stop it, because its envelope already left.
let detaches = 0;
const cutAt = new Map<number, number>();
const arrivals = new WeakMap<ToolCall, number>();

// The answered calls. The end event comes before the response in one turn, and
// a response is final, so a later command could reach no list.
const ended = new WeakSet<ToolCall>();
const endHooks = new WeakMap<ToolCall, Set<() => void>>();

// The last call that sent on each tab. The router lists its own commands there,
// because they belong to no call.
const current = new Map<number, ToolCall>();

// The call that last turned focus emulation on for each tab. Only that call turns
// it off, so the late off of a call past the limit cannot end the focus of the
// next call on the tab.
const focusHolders = new Map<number, ToolCall>();

const resetHooks: ResetHook[] = [];

function cut(tabId: number): void {
  cutAt.set(tabId, ++detaches);
}

// `pending` counts as well: a call that arrives in the batch window took `detaches`
// after the cut, and the daemon has no event yet.
function isCut(tabId: number, since: number): boolean {
  return pending.has(tabId) || (cutAt.get(tabId) ?? 0) > since;
}

export function stampCall(event: CallEvent): void {
  if (event.phase === "start") {
    arrivals.set(event.call, detaches);
    return;
  }
  ended.add(event.call);
  const hooks = endHooks.get(event.call);
  endHooks.delete(event.call);
  for (const hook of hooks ?? []) hook();
}

// `hook` runs once when the call has its answer, or at once if it has one.
function onEnd(call: ToolCall, hook: () => void): () => void {
  if (ended.has(call)) {
    hook();
    return () => {};
  }
  const hooks = endHooks.get(call) ?? new Set<() => void>();
  endHooks.set(call, hooks);
  hooks.add(hook);
  return () => hooks.delete(hook);
}

function listFor(call: ToolCall | undefined, method: string): void {
  if (call !== undefined && !ended.has(call)) call.cdp.push(method);
}

// The ref table (#129) and the input state (#131) add their hooks here.
export function onResetTab(hook: ResetHook): void {
  resetHooks.push(hook);
}

// Every detach path calls this (spec 17.3, Reset): the next attach sends the first
// commands again, and a command on an old frame session gives stale_ref.
export function resetTab(tabId: number): void {
  dropState(tabId);
  resetDialog(tabId);
  current.delete(tabId);
  focusHolders.delete(tabId);
  for (const hook of resetHooks) {
    try {
      hook(tabId);
    } catch (thrown) {
      console.error(thrown);
    }
  }
}

async function tabAlive(tabId: number): Promise<boolean> {
  try {
    await chrome.tabs.get(tabId);
    return true;
  } catch {
    return false;
  }
}

async function lostError(tabId: number): Promise<ProtocolError> {
  return (await tabAlive(tabId)) ? detachedError(tabId) : unknownTabError(tabId);
}

async function quietDetach(tabId: number): Promise<void> {
  try {
    await chrome.debugger.detach({ tabId });
  } catch (thrown) {
    if (!detachAccepted(thrown)) console.error(thrown);
  }
}

// Every failure is wrapped, and an unmapped one logs nothing, so Chrome's raw text
// reaches neither the response nor the console. A "retry" here is the second "not
// attached" of a command, so the tab counts as lost.
async function toolError(thrown: unknown, tabId: number, label: string): Promise<ToolError> {
  const failure = mapFailure(thrown, tabId, label);
  return new ToolError(typeof failure === "string" ? await lostError(tabId) : failure);
}

async function command<R>(
  tabId: number,
  method: string,
  params?: object,
  sessionId?: string,
): Promise<R> {
  const target = sessionId === undefined ? { tabId } : { tabId, sessionId };
  return ((await chrome.debugger.sendCommand(target, method, params)) ?? {}) as R;
}

// The first commands of a link. A failure ends the link as a failed attach does,
// and a link that a Cancel took is not detached again.
async function firstCommands(
  tabId: number,
  state: TabState,
  held: () => boolean,
  record: (method: string) => void,
): Promise<void> {
  for (const [method, params] of ATTACH_COMMANDS) {
    // A Cancel or a detach took the link: a command now would reach a newer session.
    if (!held()) throw new ToolError(await lostError(tabId));
    record(method);
    try {
      await command(tabId, method, params);
    } catch (thrown) {
      const error = await toolError(thrown, tabId, method);
      if (held()) {
        links.delete(tabId); // Before the detach, in case it fires onDetach.
        await quietDetach(tabId);
      }
      throw error;
    }
    state.on.add(method);
  }
}

// A client gone at either check gets no session (spec 17.1, Tabs and groups,
// item 7). `held` is false when a Cancel, a teardown, or detachTab took the link
// while the attach was running, and the session then ends here. A read that fails
// counts as gone, because a session with no link would stay until the worker stops.
async function open(
  client: string,
  tabId: number,
  state: TabState,
  held: () => boolean,
  record: (method: string) => void,
): Promise<void> {
  if (await isGone(client)) throw new ToolError(unknownTabError(tabId));
  try {
    await chrome.debugger.attach({ tabId }, CDP_VERSION);
  } catch (thrown) {
    throw await toolError(thrown, tabId, "attach");
  }
  const gone = await isGone(client).catch((thrown: unknown) => {
    console.error(thrown);
    return true;
  });
  if (!gone && held()) return firstCommands(tabId, state, held, record);
  if (held()) links.delete(tabId); // Before the detach, in case it fires onDetach.
  // A newer link means a newer session, and Chrome has one session for each tab.
  if (!links.has(tabId)) await quietDetach(tabId);
  throw new ToolError(gone ? unknownTabError(tabId) : await lostError(tabId));
}

// `record` lists the first commands in the list of the call that made the link.
export function attach(
  client: string,
  tabId: number,
  record: (method: string) => void = () => {},
): Promise<void> {
  const existing = links.get(tabId);
  if (existing !== undefined) return existing;
  const state = createState(tabId, client);
  const link: Promise<void> = open(client, tabId, state, () => links.get(tabId) === link, record);
  links.set(tabId, link);
  link.catch(() => {
    if (links.get(tabId) === link) links.delete(tabId); // A failure is not cached.
    if (stateOf(tabId) === state) resetTab(tabId);
  });
  return link;
}

// The raw send of the off command: it goes out also after the call has its answer,
// so a page never keeps the focus. A detach ends the emulation with the session.
async function focusOff(call: ToolCall, tabId: number): Promise<void> {
  if (focusHolders.get(tabId) !== call) return;
  focusHolders.delete(tabId);
  if (!links.has(tabId)) return;
  listFor(call, FOCUS_METHOD);
  try {
    await command(tabId, FOCUS_METHOD, { enabled: false });
  } catch {
    // The session ended, and the emulation with it.
  }
}

function sessionFor(call: ToolCall): CdpSession {
  const since = arrivals.get(call) ?? detaches;
  const refuseEnded = (): void => {
    if (ended.has(call)) throw new ToolError(timeoutError("tool", call.tool));
  };
  const record = (method: string): void => listFor(call, method);
  // A frame session that the tab no longer has is a stale ref, and no command goes.
  const ready = async (tabId: number, sessionId?: string): Promise<void> => {
    refuseEnded(); // First, so that an answered call opens no debugger session.
    if (isCut(tabId, since)) throw new ToolError(await lostError(tabId));
    current.set(tabId, call);
    await attach(call.client, tabId, record);
    if (sessionId !== undefined && frameSession(tabId, sessionId) === undefined) {
      throw new ToolError(staleSessionError());
    }
  };
  const send = async <R>(
    tabId: number,
    method: string,
    params?: object,
    sessionId?: string,
  ): Promise<R> => {
    for (let retried = false; ; retried = true) {
      await ready(tabId, sessionId);
      // Each pass, in the turn of the push, so a command is listed or not sent.
      refuseEnded();
      const used = links.get(tabId);
      // In the turn the command goes out, so a throw or the limit keeps it. A
      // retry adds nothing, because the list holds each command once.
      if (!retried) call.cdp.push(method);
      try {
        return await command<R>(tabId, method, params, sessionId);
      } catch (thrown) {
        // The link stays for any other failure: Chrome rejects a command before
        // it fires onDetach, and onDetach ignores a tab with no link.
        if (retried || mapFailure(thrown, tabId, method) !== "retry") {
          throw await toolError(thrown, tabId, method);
        }
        if (links.get(tabId) === used) {
          links.delete(tabId);
          resetTab(tabId);
        }
      }
    }
  };
  // The off command goes out when `fn` ends, or when the call ends first (the
  // limit, a Stop, a dialog). The extension does not wait for its reply while a
  // dialog is open, because the page may not answer then.
  const withFocus = async <T>(tabId: number, fn: () => Promise<T>): Promise<T> => {
    focusHolders.set(tabId, call);
    try {
      await send(tabId, FOCUS_METHOD, { enabled: true });
    } catch (thrown) {
      if (focusHolders.get(tabId) === call) focusHolders.delete(tabId);
      throw thrown;
    }
    // A reset in the send (a retry after "not attached") cleared the holder.
    if (!focusHolders.has(tabId)) focusHolders.set(tabId, call);
    let off: Promise<void> | undefined;
    const turnOff = (): Promise<void> => (off ??= focusOff(call, tabId));
    const unhook = onEnd(call, () => void turnOff());
    try {
      return await fn();
    } finally {
      unhook();
      const sent = turnOff();
      if (dialogOf(tabId) === null) await raceDialog(tabId, sent);
    }
  };
  return { send, withFocus };
}

// The list comes from `call.cdp`, because a handler past the limit can overlap
// the next call on its tab. A throw needs no handling here: `call.cdp` keeps what
// was sent, and dispatch copies it into the response.
export async function withCall<T>(
  call: ToolCall,
  fn: (session: CdpSession) => Promise<T>,
): Promise<{ result: T; cdp: string[] }> {
  const result = await fn(sessionFor(call));
  return { result, cdp: [...call.cdp] };
}

// The link goes first. If Chrome fires onDetach for this detach, which the docs do
// not say, the listener then ignores it.
export async function detachTab(tabId: number): Promise<void> {
  links.delete(tabId);
  resetTab(tabId);
  cut(tabId);
  await quietDetach(tabId);
}

// One event for each (client, reason), because `reason` is one value for each
// event. A tab with no owner gives nothing. A gone tab gives nothing either, and
// `chrome.tabs.onRemoved` owns its removal. The check stays, because
// `target_closed` does not always mean a closed tab.
async function flush(): Promise<void> {
  const batch = [...pending];
  pending.clear();
  timer = null;
  const events = new Map<string, DetachEvent>();
  for (const [tabId, reason] of batch) {
    const client = await ownerOf(tabId);
    if (client === null) continue;
    if (reason === "target_closed" && !(await tabAlive(tabId))) continue;
    const key = `${client} ${reason}`;
    const event = events.get(key);
    if (event === undefined) {
      events.set(key, { name: "debugger_detached", client, tab_ids: [tabId], reason });
    } else {
      event.tab_ids.push(tabId);
    }
  }
  for (const event of events.values()) sendEvent(event); // False means no port: drop it.
}

// The window runs from the first detach, so a stream of detaches cannot delay the
// flush. A tab with no link is not ours, or this code already let it go.
export function handleDetach(
  source: chrome.debugger.Debuggee,
  reason: `${chrome.debugger.DetachReason}`,
): void {
  const { tabId } = source;
  if (tabId === undefined || !links.delete(tabId)) return;
  resetTab(tabId);
  cut(tabId);
  pending.set(tabId, reason);
  timer ??= setTimeout(() => {
    flush().catch(console.error);
  }, DETACH_BATCH_MS);
}

// `links` is complete for this worker, so port loss needs no read of the tab sets.
// A stopped worker left no links, so its start asks Chrome (spec 17.1, Keep-alive
// and link loss). `attached` also covers a DevTools session on a user tab, and the
// detach is then expected to say "not attached" (from general knowledge, unverified).
export async function detachAll(reason: TeardownReason): Promise<void> {
  const tabs = new Set(links.keys());
  tabs.forEach(cut);
  tabs.forEach(resetTab);
  links.clear();
  pending.clear();
  if (timer !== null) clearTimeout(timer);
  timer = null;
  if (reason === "worker_start") {
    try {
      for (const { attached, tabId } of await chrome.debugger.getTargets()) {
        if (attached && tabId !== undefined) tabs.add(tabId);
      }
    } catch (thrown) {
      console.error(thrown);
    }
  }
  await Promise.all([...tabs].map((tabId) => quietDetach(tabId)));
}

// --- The event router

// Raw sends, because no call owns a frame session. The open call of the tab lists
// them. A session that goes away meanwhile stops the setup, and its detach event
// drops it.
async function setUpFrameSession(
  tabId: number,
  sessionId: string,
  session: FrameSession,
): Promise<void> {
  for (const [method, params] of ATTACH_COMMANDS) {
    if (frameSession(tabId, sessionId) !== session) return;
    listFor(current.get(tabId), method);
    try {
      await command(tabId, method, params, sessionId);
    } catch {
      return;
    }
    session.on.add(method);
  }
}

// An OOPIF target has the id of its frame (from general knowledge; item I3 of spec
// 17.3 checks it). Other target types, as workers, stay out of the maps.
function frameAttached(
  tabId: number,
  state: TabState,
  params: Params,
  parent: string | undefined,
): void {
  const sessionId = text(params.sessionId);
  const info = objectOf(params.targetInfo);
  if (sessionId === "" || info.type !== "iframe" || state.sessions.has(sessionId)) return;
  const targetId = text(info.targetId);
  const url = text(info.url);
  const session: FrameSession = { targetId, url, on: new Set(), parent };
  state.sessions.set(sessionId, session);
  state.frames.set(targetId, { url, parentId: state.frames.get(targetId)?.parentId, sessionId });
  void setUpFrameSession(tabId, sessionId, session);
}

// The child sessions go with their parent, because their own detach events come on
// the parent session, which the router then no longer takes.
function frameDetached(state: TabState, sessionId: string): void {
  if (!state.sessions.delete(sessionId)) return;
  for (const [frameId, frame] of state.frames) {
    if (frame.sessionId === sessionId) state.frames.delete(frameId);
  }
  for (const [childId, child] of state.sessions) {
    if (child.parent === sessionId) frameDetached(state, childId);
  }
}

// A removed frame leaves the map, also the frames of an old document. A swap keeps
// the entry, because Target.attachedToTarget takes it over for the new session.
function frameRemoved(state: TabState, params: Params): void {
  if (params.reason !== "swap") state.frames.delete(text(params.frameId));
}

function frameNavigated(state: TabState, params: Params, sessionId?: string): void {
  const frame = objectOf(params.frame);
  const id = text(frame.id);
  if (id === "") return;
  state.frames.set(id, {
    url: text(frame.url),
    loaderId: text(frame.loaderId) || undefined,
    parentId: text(frame.parentId) || undefined,
    sessionId,
  });
}

// The type values of CDP are the four of the contract. Another value still blocks
// the tab, so it counts as an alert rather than as no dialog.
function dialogFrom(params: Params): FailureDialog {
  const type = (DIALOG_TYPES as readonly string[]).includes(text(params.type))
    ? (params.type as DialogType)
    : "alert";
  const dialog: FailureDialog = { type, message: text(params.message) };
  if (type === "prompt") dialog.default_prompt = text(params.defaultPrompt);
  return dialog;
}

// One listener in the first turn of the worker. Only a tab with a link counts, and
// only the top session and the frame sessions of that link.
export function handleEvent(
  source: chrome.debugger.DebuggerSession,
  method: string,
  params?: Params,
): void {
  const { tabId, sessionId } = source;
  if (tabId === undefined) return;
  const state = stateOf(tabId);
  if (state === undefined) return;
  if (sessionId !== undefined && !state.sessions.has(sessionId)) return;
  const given = objectOf(params);
  switch (method) {
    case "Target.attachedToTarget":
      frameAttached(tabId, state, given, sessionId);
      return;
    case "Target.detachedFromTarget":
      frameDetached(state, text(given.sessionId));
      return;
    case "Page.frameDetached":
      frameRemoved(state, given);
      return;
    case "Page.frameNavigated":
      frameNavigated(state, given, sessionId);
      state.frameEvents++;
      return;
    case "Page.frameStartedLoading":
    case "Page.loadEventFired":
      state.frameEvents++;
      return;
    case "Page.javascriptDialogOpening":
      dialogOpened(tabId, state.client, dialogFrom(given));
      return;
    case "Page.javascriptDialogClosed":
      dialogClosed(tabId);
      return;
  }
}
