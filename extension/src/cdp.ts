// The one owner of chrome.debugger. Tools send through a per-call session, so
// that each response lists what that call sent. Any detach ends the session for
// good as far as a running call knows, so a call that saw one never attaches again
// by itself: Cancel is a revocation by the user, and an own detach gave the tab up.
// Each attach turns on Page and auto-attach, and one router takes the events of the
// tab and of its frame sessions (spec 17.3, Frames, Dialogs, and CDP). The Network events go
// to the hooks of network.ts, the list of network_read (#414), the console events to the
// hook of a console_read call (#405), and the file chooser event to the hook of a file_upload
// call (#404).

import {
  ToolError,
  endForTab,
  markedError,
  objectOf,
  runHook,
  stoppedError,
  text,
  timeoutError,
  unknownTabError,
} from "./dispatch.js";
import type { CallEvent, ToolCall } from "./dispatch.js";
import { detachAccepted, detachedError, mapFailure, staleSessionError } from "./cdp_errors.js";
import {
  dialogClosed,
  dialogOpened,
  dropDialogMark,
  isMarked,
  markDialog,
  raceDialog,
  resetDialog,
} from "./dialog.js";
import { sendEvent } from "./native.js";
import type { OutboundEvent, TeardownReason } from "./native.js";
import type { DetachReason, FailureDialog, ProtocolError } from "./proto.js";
import { DIALOG_TYPES } from "./proto.js";
import { isGone, isStopped, ownerOf } from "./store.js";
import type { FrameSession, TabState } from "./tab_state.js";
import { createState, dropState, enabledIn, frameSession, stateOf } from "./tab_state.js";

const CDP_VERSION = "1.3";
export const DETACH_BATCH_MS = 100;
// Chrome does not answer the Page.enable of an attach while a dialog that it does not
// report is open (the I2 record, which waited 3 s). After this limit the tab has a mark
// (spec 17.3, Dialogs, items 7 and 9).
export const ENABLE_LIMIT_MS = 3_000;
const FOCUS_METHOD = "Emulation.setFocusEmulationEnabled";
const INTERCEPT_METHOD = "Page.setInterceptFileChooserDialog";

// The commands of each attach, to the top session and to each frame session. Both
// stay on until the detach (spec 17.3, CDP).
const ATTACH_COMMANDS: ReadonlyArray<readonly [string, object | undefined]> = [
  ["Page.enable", undefined],
  ["Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true }],
];

// The domains that a P1 tool turns on and off (spec 18.1, the rows of console_read and
// network_read). A new domain needs a new member, so withDomain turns on no domain that
// no 18.1 row names.
export type CdpDomain = "Runtime" | "Log" | "Network";

export interface CdpSession {
  // Attaches the tab with the mark rule of each tool, and refuses an ended call or a cut tab,
  // with no command of its own. With `sessionId`, a frame session that the tab no longer has
  // gives stale_ref.
  ready(tabId: number, sessionId?: string): Promise<void>;
  // With `sessionId`, the command goes to that frame session of the tab.
  send<R = Record<string, unknown>>(
    tabId: number,
    method: string,
    params?: object,
    sessionId?: string,
  ): Promise<R>;
  // Focus emulation on around `fn` (spec 17.3, Click, item 1). `waitOff` false: the off
  // command goes out, and no wait for its reply follows (#333).
  withFocus<T>(tabId: number, fn: () => Promise<T>, waitOff?: () => Promise<boolean>): Promise<T>;
  // The domain on around `fn` (spec 17.5, CDP; 18.1, rule 2). The enable goes through
  // send, so it is on the list of the call. The disable goes out once, when `fn` ends or
  // when the call ends first (the limit, a Stop, a dialog), and after the end it is not on
  // the list. Only the call that last turned the domain on in the session sends it. A
  // domain that is on with no holder, or that this call holds, gets neither.
  withDomain<T>(tabId: number, domain: CdpDomain, fn: () => Promise<T>, sessionId?: string): Promise<T>;
  // The file chooser intercept on around `fn` (spec 17.5, file_upload, item 4; #404), in the
  // session of the target node. The rules of withDomain: the on is on the list of the call, the off
  // goes out once, when `fn` ends or when the call ends first, and after the end it is not on the
  // list; only the call that last turned it on in the session sends it.
  withIntercept<T>(tabId: number, fn: () => Promise<T>, sessionId?: string): Promise<T>;
}

export type ResetHook = (tabId: number) => void;

// Page.downloadWillBegin of a tab with a link (#260; spec 17.4, Downloads, item 1): the tab,
// the client of the link, the url and the file name of the event, and the url of the top
// frame when a Page.frameNavigated of this link gave it.
export interface WillBegin {
  tabId: number;
  client: string;
  url: string;
  suggestedFilename: string;
  tabUrl?: string;
}
export type WillBeginHook = (event: WillBegin) => void;

// An event of a domain of a P1 tool (CdpDomain) of a tab with a link (spec 17.5): the tab, the
// state of its link, the method and the params of the event, and the frame session that sent it,
// absent for the top session. network.ts builds its list from the Network events (#414), and a
// console_read call its entries from the Runtime and Log events (#405).
export interface DomainEvent {
  tabId: number;
  state: TabState;
  method: string;
  params: Record<string, unknown>;
  sessionId?: string;
}
export type DomainHook = (event: DomainEvent) => void;

// A new frame session of a tab with a link, after the commands of its attach went out (#414,
// INV J5): network.ts turns Network on in it while the tab has a list.
export type FrameSessionHook = (frame: { tabId: number; sessionId: string }) => void;

// Page.fileChooserOpened of a tab with a link (spec 17.5, file_upload, item 4; INV J9): the tab,
// the session of the event (absent for the top session), the node of the chooser, and its mode.
// It comes only while a file_upload call holds the intercept in that session.
export interface FileChooser {
  tabId: number;
  sessionId?: string;
  backendNodeId: number;
  mode: string;
}
export type FileChooserHook = (event: FileChooser) => void;

// A first command that Chrome refused, with its method for the error label.
class AttachFailure {
  constructor(
    readonly method: string,
    readonly thrown: unknown,
  ) {}
}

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
const endHooks = new WeakMap<ToolCall, (() => void)[]>();

// The last call that sent on each tab. The commands of an attach and of a new frame
// session go into its list, because no handler asked for them.
const current = new Map<number, ToolCall>();

// The call that last turned focus emulation on for each tab. Only that call turns
// it off, so the late off of a call past the limit cannot end the focus of the
// next call on the tab. A detach ends the emulation, so a reset leaves this map.
const focusHolders = new Map<number, ToolCall>();

// The call that last turned each domain on, by tab, session, and domain (holderKey). As
// for focus, only that call turns the domain off. A detach ends each domain with the
// session, so resetTab drops the keys of the tab: an old call then sends no off on a new
// link, where send may have turned the domain on for another call. A retry of a call's own
// enable re-takes it (withDomain).
const domainHolders = new Map<string, ToolCall>();

function holderKey(tabId: number, domain: CdpDomain, sessionId?: string): string {
  return `${tabId}|${sessionId ?? ""}|${domain}`;
}

// The call that last turned the file chooser intercept on, by tab and session (interceptKey). As
// for focus and the domains, only that call turns it off, so the late off of a call past the limit
// cannot end the intercept of the next call on the tab, whose click would then open the file panel
// of macOS (Q9). A detach ends the intercept with the session, so resetTab drops the keys of the tab.
const interceptHolders = new Map<string, ToolCall>();

function interceptKey(tabId: number, sessionId?: string): string {
  return `${tabId}|${sessionId ?? ""}`;
}

const resetHooks: ResetHook[] = [];
const willBeginHooks: WillBeginHook[] = [];
const networkHooks: DomainHook[] = [];
const consoleHooks = new Set<DomainHook>();
const chooserHooks = new Set<FileChooserHook>();
const frameHooks: FrameSessionHook[] = [];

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
function onEnd(call: ToolCall, hook: () => void): void {
  if (ended.has(call)) {
    hook();
    return;
  }
  endHooks.set(call, [...(endHooks.get(call) ?? []), hook]);
}

function listFor(call: ToolCall | undefined, method: string): void {
  if (call !== undefined && !ended.has(call)) call.cdp.push(method);
}

// The input state (#131) adds its hook here. The ref table needs none, because it
// lives on the state of the link, which resetTab drops.
export function onResetTab(hook: ResetHook): void {
  resetHooks.push(hook);
}

// downloads.ts joins the event to its DownloadItem (#260).
export function onDownloadWillBegin(hook: WillBeginHook): void {
  willBeginHooks.push(hook);
}

// network.ts keeps the list of network_read from these events (#414).
export function onNetworkEvent(hook: DomainHook): void {
  networkHooks.push(hook);
}

// A console_read call keeps the console events of its tab while its hook is on, and removes it
// at its answer with the function that this returns (#405).
export function onConsoleEvent(hook: DomainHook): () => void {
  consoleHooks.add(hook);
  return () => void consoleHooks.delete(hook);
}

// A file_upload call waits for the chooser of its click while its hook is on, and removes it at the
// end of the wait with the function that this returns (#404).
export function onFileChooser(hook: FileChooserHook): () => void {
  chooserHooks.add(hook);
  return () => void chooserHooks.delete(hook);
}

// network.ts turns Network on in a frame session that attaches while the tab has a list (#414).
export function onFrameSession(hook: FrameSessionHook): void {
  frameHooks.push(hook);
}

// A tab that has a link or is attaching. An agent tab with none (after Cancel on the debugger
// bar, after Stop and Resume, a followed tab) gets the fallback signal of a download (spec
// 17.4, Downloads, item 2).
export function isLinked(tabId: number): boolean {
  return links.has(tabId);
}

// Every detach path calls this (spec 17.3, Reset): the next attach sends the first
// commands again, and a command on an old frame session gives stale_ref. The detach
// ended each domain and the file chooser intercept, so no call holds one.
export function resetTab(tabId: number): void {
  dropState(tabId);
  resetDialog(tabId);
  current.delete(tabId);
  for (const key of domainHolders.keys()) {
    if (key.startsWith(`${tabId}|`)) domainHolders.delete(key);
  }
  for (const key of interceptHolders.keys()) {
    if (key.startsWith(`${tabId}|`)) interceptHolders.delete(key);
  }
  for (const hook of resetHooks) runHook(hook, tabId);
}

// The one way a link goes. It gives false for a tab with no link.
function unlink(tabId: number): boolean {
  if (!links.delete(tabId)) return false;
  resetTab(tabId);
  return true;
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

// The commands of an attach, to the top session or to a frame session. Both go out
// in one turn, and Chrome runs the commands of one session in order.
async function turnOn(tabId: number, sessionId: string | undefined, on: Set<string>): Promise<void> {
  const call = current.get(tabId);
  await Promise.all(
    ATTACH_COMMANDS.map(async ([method, params]) => {
      listFor(call, method);
      try {
        await command(tabId, method, params, sessionId);
      } catch (thrown) {
        throw new AttachFailure(method, thrown);
      }
      on.add(method);
    }),
  );
}

// True when `work` ends within `ms`. A failure of `work` in that time throws.
export async function withinLimit(work: Promise<unknown>, ms: number): Promise<boolean> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const limit = new Promise<false>((resolve) => {
    timer = setTimeout(() => resolve(false), ms);
  });
  try {
    return await Promise.race([work.then(() => true), limit]);
  } finally {
    clearTimeout(timer);
  }
}

// A failure ends the link as a failed attach does, and a link that a Cancel took
// is not detached again. A reply shows that no dialog blocks the page, so it drops the
// mark, also when it comes after the limit. With no reply in time, the link stays and
// the tab gets a mark. A later failure ends the link too, so that a refused command
// does not leave a mark that no reply can drop; a detach already took the link.
async function firstCommands(tabId: number, state: TabState, held: () => boolean): Promise<void> {
  const replied = turnOn(tabId, undefined, state.on).then(() => {
    if (stateOf(tabId) === state) dropDialogMark(tabId);
  });
  const endLink = async (): Promise<void> => {
    if (!held()) return;
    unlink(tabId); // Before the detach, in case it fires onDetach.
    await quietDetach(tabId);
  };
  try {
    if (await withinLimit(replied, ENABLE_LIMIT_MS)) return;
  } catch (failure) {
    const { method, thrown } = failure as AttachFailure;
    const error = await toolError(thrown, tabId, method);
    await endLink();
    throw error;
  }
  if (!held() || stateOf(tabId) !== state) return; // A Cancel, or a closed tab.
  markDialog(tabId);
  replied.catch(() => endLink().catch(console.error));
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
): Promise<void> {
  if (await isGone(client)) throw new ToolError(unknownTabError(tabId));
  // No path attaches while the agent is stopped, so the debugger bar stays away until
  // Resume (spec 17.3, Stop, item 2). A Stop after this read takes the link (detachAll).
  if (await isStopped()) throw new ToolError(stoppedError());
  try {
    await chrome.debugger.attach({ tabId }, CDP_VERSION);
  } catch (thrown) {
    throw await toolError(thrown, tabId, "attach");
  }
  const gone = await isGone(client).catch((thrown: unknown) => {
    console.error(thrown);
    return true;
  });
  if (!gone && held()) return firstCommands(tabId, state, held);
  if (held()) unlink(tabId); // Before the detach, in case it fires onDetach.
  // A newer link means a newer session, and Chrome has one session for each tab.
  if (!links.has(tabId)) await quietDetach(tabId);
  throw new ToolError(gone ? unknownTabError(tabId) : await lostError(tabId));
}

export function attach(client: string, tabId: number): Promise<void> {
  const existing = links.get(tabId);
  if (existing !== undefined) return existing;
  const state = createState(tabId, client);
  const link: Promise<void> = open(client, tabId, state, () => links.get(tabId) === link);
  links.set(tabId, link);
  link.catch(() => {
    if (links.get(tabId) === link) unlink(tabId); // A failure is not cached.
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

// The raw disable of domainOffFor and domainOff, in the list of `listed` if it has no
// answer yet. A failure needs no handling.
async function rawDisable(listed: ToolCall | undefined, tabId: number, domain: CdpDomain, sessionId?: string): Promise<void> {
  const method = `${domain}.disable`;
  listFor(listed, method);
  try {
    await command(tabId, method, undefined, sessionId);
  } catch {
    // The session or the frame ended, and the domain with it.
  }
}

// The raw send of a domain off: it goes out also after the call has its answer, and then
// it is not on the list. Only the holder sends it, so the late off of a call past the
// limit cannot end the domain of the next call on the tab. The enable leaves the on set
// before the send, so the next enable goes out also when no reply comes (18.1, rule 3).
async function domainOffFor(call: ToolCall, tabId: number, domain: CdpDomain, sessionId?: string): Promise<void> {
  const key = holderKey(tabId, domain, sessionId);
  if (domainHolders.get(key) !== call) return;
  domainHolders.delete(key);
  if (!links.has(tabId)) return;
  enabledIn(tabId, sessionId)?.delete(`${domain}.enable`);
  await rawDisable(call, tabId, domain, sessionId);
}

// The raw send of the intercept off: it goes out also after the call has its answer, and then it is
// not on the list (listFor). Only the holder sends it, once: the first send drops the holder.
async function interceptOff(call: ToolCall, tabId: number, sessionId?: string): Promise<void> {
  const key = interceptKey(tabId, sessionId);
  if (interceptHolders.get(key) !== call) return;
  interceptHolders.delete(key);
  if (!links.has(tabId)) return;
  listFor(call, INTERCEPT_METHOD);
  try {
    await command(tabId, INTERCEPT_METHOD, { enabled: false }, sessionId);
  } catch {
    // The session or the frame ended, and the intercept with it.
  }
}

// `ready` attaches, and refuses a tab with a mark (spec 17.3, Dialogs, items 7 and 9).
function sessionFor(call: ToolCall): CdpSession {
  const since = arrivals.get(call) ?? detaches;
  const refuseEnded = (): void => {
    if (ended.has(call)) throw new ToolError(timeoutError("tool", call.tool));
  };
  // A frame session that the tab no longer has is a stale ref, and no command goes.
  const ready = async (tabId: number, sessionId?: string): Promise<void> => {
    refuseEnded(); // First, so that an answered call opens no debugger session.
    if (isCut(tabId, since)) throw new ToolError(await lostError(tabId));
    current.set(tabId, call);
    await attach(call.client, tabId);
    if (isMarked(tabId)) throw markedError(call, tabId);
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
      // A domain that is on stays on, and no enable goes twice (18.1, rule 3). A disable
      // that Chrome answered takes its enable out of the set, so the next enable goes out.
      const on = enabledIn(tabId, sessionId);
      const enable = method.endsWith(".enable");
      if (enable && on?.has(method)) return {} as R;
      const used = links.get(tabId);
      // In the turn the command goes out, so a throw or the limit keeps it. A
      // retry adds nothing, because the list holds each command once.
      if (!retried) call.cdp.push(method);
      try {
        const reply = await command<R>(tabId, method, params, sessionId);
        if (enable) on?.add(method);
        else if (method.endsWith(".disable")) on?.delete(`${method.slice(0, -".disable".length)}.enable`);
        return reply;
      } catch (thrown) {
        const failure = mapFailure(thrown, tabId, method);
        // A frame session that ends under its command is a gone frame, as an ad
        // frame that reloads (spec 17.3, Reset). Which text Chrome gives then is not
        // tested live. A detach of the whole tab still reaches the next send.
        if (sessionId !== undefined && failure === "lost") throw new ToolError(staleSessionError());
        // The link stays for any other failure: Chrome rejects a command before
        // it fires onDetach, and onDetach ignores a tab with no link.
        if (retried || failure !== "retry") throw await toolError(thrown, tabId, method);
        if (links.get(tabId) === used) unlink(tabId);
      }
    }
  };
  // The off command goes out when `fn` ends, or when the call ends first (the
  // limit, a Stop, a dialog). The extension does not wait for its reply while a
  // dialog is open, because the page may not answer then, nor when `waitOff` gives
  // false, as for an act while its tab loads: Chrome holds the reply until the load
  // ends (spec 17.4, Downloads, item 11). The commands after it still come after it.
  const withFocus = async <T>(tabId: number, fn: () => Promise<T>, waitOff?: () => Promise<boolean>): Promise<T> => {
    focusHolders.set(tabId, call);
    try {
      await send(tabId, FOCUS_METHOD, { enabled: true });
    } catch (thrown) {
      if (focusHolders.get(tabId) === call) focusHolders.delete(tabId);
      throw thrown;
    }
    // focusOff sends once: the first send drops the holder.
    onEnd(call, () => void focusOff(call, tabId));
    try {
      return await fn();
    } finally {
      const sent = focusOff(call, tabId);
      if (waitOff === undefined || (await waitOff())) await raceDialog(tabId, sent); // At once while a dialog is open.
    }
  };
  // The domain on around `fn`, with the holder rule of withFocus. An answered call takes
  // no holder, so a handler past the limit cannot drop the holder of the next call. The
  // off goes out once: domainOffFor drops the holder at the first send. As for focus, the
  // extension does not wait for its reply while a dialog is open.
  const withDomain = async <T>(tabId: number, domain: CdpDomain, fn: () => Promise<T>, sessionId?: string): Promise<T> => {
    await ready(tabId, sessionId);
    refuseEnded();
    const key = holderKey(tabId, domain, sessionId);
    const holder = domainHolders.get(key);
    // On with no holder (a domain that stays on across calls, D20), or held by this call (a
    // nested withDomain): this withDomain sends no enable, takes no holder, and sends no off.
    if (enabledIn(tabId, sessionId)?.has(`${domain}.enable`) && (holder === undefined || holder === call)) {
      return fn();
    }
    domainHolders.set(key, call);
    try {
      await send(tabId, `${domain}.enable`, undefined, sessionId);
    } catch (thrown) {
      if (domainHolders.get(key) === call) domainHolders.delete(key);
      throw thrown;
    }
    // The re-take of withIntercept (#404, #574): on a stale link send attaches again, and that reset
    // dropped the holder. The enable went out on the new link, so this call holds the domain again,
    // unless another call took it meanwhile; else no off would follow, and the next withDomain would
    // read the domain as one that stays on with no holder (D20) and send no enable, so its replay is lost.
    if (!domainHolders.has(key)) domainHolders.set(key, call);
    onEnd(call, () => void domainOffFor(call, tabId, domain, sessionId));
    try {
      return await fn();
    } finally {
      await raceDialog(tabId, domainOffFor(call, tabId, domain, sessionId)); // At once while a dialog is open.
    }
  };
  // The intercept on around `fn`, with the holder rule of withDomain: an answered call takes no
  // holder, the on goes through send and is on the list, and the off goes out once, when `fn` ends
  // or when the call ends first (the limit, a Stop, a dialog), at once while a dialog is open. The
  // off is the raw send of interceptOff also inside the call, as for focus, so no refusal of an
  // ended call can drop it.
  const withIntercept = async <T>(tabId: number, fn: () => Promise<T>, sessionId?: string): Promise<T> => {
    await ready(tabId, sessionId);
    refuseEnded();
    const key = interceptKey(tabId, sessionId);
    interceptHolders.set(key, call);
    try {
      await send(tabId, INTERCEPT_METHOD, { enabled: true }, sessionId);
    } catch (thrown) {
      if (interceptHolders.get(key) === call) interceptHolders.delete(key);
      throw thrown;
    }
    // On a stale link send attaches again, and that reset dropped the holder. The on went out on the
    // new link, so this call holds it again, unless another call took it meanwhile; else no off would
    // follow, and the chooser of the person would not open on the tab.
    if (!interceptHolders.has(key)) interceptHolders.set(key, call);
    onEnd(call, () => void interceptOff(call, tabId, sessionId));
    try {
      return await fn();
    } finally {
      await raceDialog(tabId, interceptOff(call, tabId, sessionId)); // At once while a dialog is open.
    }
  };
  return { send, withFocus, withDomain, withIntercept, ready };
}

// The send of a call for a command after its handler, as the frame of a recording (record_gif,
// D26). It refuses a tab with no link, with no command: the send of the session would attach it.
export function linkedSession(call: ToolCall): Pick<CdpSession, "send"> {
  const session = sessionFor(call);
  return {
    send: <R>(tabId: number, method: string, params?: object): Promise<R> =>
      isLinked(tabId) ? session.send<R>(tabId, method, params) : Promise.reject(new Error(`tab ${tabId} has no link`)),
  };
}

// The list comes from `call.cdp`, because a handler past the limit can overlap
// the next call on its tab. A throw needs no handling here: `call.cdp` keeps what
// was sent, and dispatch copies it into the response.
// A tab with a mark attaches before the handler, so that the mark comes before the
// ref and the steps, as the dialog state does (spec 17.3, Order in the extension).
export async function withCall<T>(
  call: ToolCall,
  fn: (session: CdpSession) => Promise<T>,
): Promise<{ result: T; cdp: string[] }> {
  const session = sessionFor(call);
  const tabId = call.args.tab_id;
  if (typeof tabId === "number" && isMarked(tabId)) await session.ready(tabId);
  const result = await fn(session);
  return { result, cdp: [...call.cdp] };
}

// The attach of the new tab of a tab_open with a url (D7), with its commands in the
// list of the call. A mark does not refuse it: about:blank shows no dialog, so the load
// goes on, and the late reply of Page.enable drops the mark (spec 17.3, Dialogs, item
// 18).
export async function attachFor(call: ToolCall, tabId: number): Promise<void> {
  current.set(tabId, call);
  await attach(call.client, tabId);
}

// A command that no handler sends, on the link of the tab, as the release of Stop. A
// tab with no link gets nothing. It goes into the list of the call that last sent on
// the tab, if that call has no answer yet.
export async function sendRaw(tabId: number, method: string, params?: object): Promise<void> {
  if (!links.has(tabId)) return;
  listFor(current.get(tabId), method);
  await command(tabId, method, params);
}

// A domain off with no call, for a domain that stays on across calls: Network of
// network_read at the ends of D20 that keep the link, a tab that leaves the agent set and
// client_gone (AM11, #414). As for sendRaw, it goes into the list of the call that last
// sent on the tab if that call has no answer yet, and a tab with no link gets nothing. It
// drops the holder, so no late off of a call follows it.
export async function domainOff(tabId: number, domain: CdpDomain, sessionId?: string): Promise<void> {
  if (!links.has(tabId)) return;
  domainHolders.delete(holderKey(tabId, domain, sessionId));
  enabledIn(tabId, sessionId)?.delete(`${domain}.enable`);
  await rawDisable(current.get(tabId), tabId, domain, sessionId);
}

// A domain on with no call, the counterpart of domainOff: Network of network_read in a frame
// session that attaches while the tab has a list (spec 17.5, network_read, item 1; INV J5; #414).
// As for the commands of an attach (turnOn), it goes into the list of the call that last sent on
// the tab if that call has no answer yet, and a tab with no link, a session that the tab no
// longer has, and a domain that is on get nothing. The enable goes into the on set when it goes
// out, and not after its reply as in send, so a send of a call in that session meanwhile sends
// no second one (18.1, rule 3). A failure takes it out again and needs no other handling: the
// session or the frame ended, and the domain with it.
export async function domainOn(tabId: number, domain: CdpDomain, params?: object, sessionId?: string): Promise<void> {
  const method = `${domain}.enable`;
  const on = enabledIn(tabId, sessionId);
  if (!links.has(tabId) || on === undefined || on.has(method)) return;
  on.add(method);
  listFor(current.get(tabId), method);
  try {
    await command(tabId, method, params, sessionId);
  } catch {
    on.delete(method);
  }
}

// A frame session that went during a call: stale_ref from ready, which reads the frame map, or from send
// for a refusal of its command (-32001 "Session with given id not found.", "No session with given id", or
// "Detached while handling command." on a frame session). Each other failure goes on. The code decides
// and not the frame map, because the detach event of a frame can come after the refusal of its command,
// or never (INV J4) (#405, #574).
function skipGone(thrown: unknown): void {
  if (!(thrown instanceof ToolError && thrown.error.code === "stale_ref")) throw thrown;
}

// `fn` in each frame session that the tab has now, and a frame session that went is skipped (skipGone):
// the one rule of console_read, network_read, and the Network off (#574). "serial" runs them one after
// the other. "parallel" starts each in this turn, so a held reply of one frame delays no other, and a raw
// command of `fn` goes out in this turn. The caller sends to its top session first, because an unlinked
// tab has no state before its attach, so a frame session that attaches later gets no call.
export async function eachFrameSession(
  tabId: number,
  fn: (sessionId: string) => Promise<unknown>,
  order: "serial" | "parallel",
): Promise<void> {
  const frames = [...(stateOf(tabId)?.sessions.keys() ?? [])];
  if (order === "parallel") {
    await Promise.all(frames.map((sessionId) => fn(sessionId).catch(skipGone)));
    return;
  }
  for (const sessionId of frames) await fn(sessionId).catch(skipGone);
}

// The link goes first. If Chrome fires onDetach for this detach, which the docs do
// not say, the listener then ignores it.
export async function detachTab(tabId: number): Promise<void> {
  unlink(tabId);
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
  if (tabId === undefined || !unlink(tabId)) return;
  cut(tabId);
  // An open act ends now, also in a pause of its quiet wait (UC34, UC36).
  lostError(tabId)
    .then((error) => endForTab(tabId, error))
    .catch(console.error);
  pending.set(tabId, reason);
  timer ??= setTimeout(() => {
    flush().catch(console.error);
  }, DETACH_BATCH_MS);
}

// `links` is complete for this worker, so port loss needs no read of the tab sets.
// A stopped worker left no links, so its start asks Chrome (spec 17.1, Keep-alive
// and link loss). `attached` also covers a DevTools session on a user tab, and the
// detach is then expected to say "not attached" (from general knowledge, unverified).
// A Stop keeps the port, so the detaches that Chrome gave before it or in its release
// wait still go out at the flush (spec 17.1, Debugger bar and detach; 17.3, Stop). Its
// own detaches unlink first, so they add none.
export async function detachAll(reason: TeardownReason): Promise<void> {
  const tabs = new Set(links.keys());
  tabs.forEach(cut);
  tabs.forEach(unlink);
  if (reason !== "stop") {
    pending.clear();
    if (timer !== null) clearTimeout(timer);
    timer = null;
  }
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
  const session: FrameSession = { on: new Set(), parent, frameId: targetId };
  state.sessions.set(sessionId, session);
  const parentId = state.frames.get(targetId)?.parentId;
  state.frames.set(targetId, { url: text(info.url), parentId, sessionId });
  // A session that goes away meanwhile refuses, and its detach event drops it.
  turnOn(tabId, sessionId, session.on).catch(() => {});
  // In the same turn, so the commands of a hook come after the two of the attach (#414).
  for (const hook of frameHooks) runHook(hook, { tabId, sessionId });
}

// The url of the root of a frame session has two writers: this event, from the session
// that auto-attached the target, and Page.frameNavigated of the frame session, which
// also gives the loaderId. A frame that attaches before its first navigation commits has
// an empty `targetInfo.url` at Target.attachedToTarget and no Page.frameNavigated for that
// commit, because its Page.enable comes after it, so only this event gives its url. The
// record of #201 shows it from the top session, with no Target.setDiscoverTargets; from a
// frame session for a nested frame is not tested live. A same-process frame is no target,
// so it keeps the url of its Page.frameNavigated.
function frameChanged(state: TabState, params: Params): void {
  const info = objectOf(params.targetInfo);
  if (info.type !== "iframe") return;
  const targetId = text(info.targetId);
  const frame = state.frames.get(targetId);
  if (frame?.sessionId === undefined) return;
  if (state.sessions.get(frame.sessionId)?.frameId !== targetId) return;
  state.frames.set(targetId, { ...frame, url: text(info.url) });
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

// A navigation replaces the document of a frame, so the frames of its session under it
// leave the map (#164), as Puppeteer drops the child frames of a navigated frame (from
// general knowledge). A new top document drops every frame of the top session with a
// parent, also under an old top frame id. The frames of the new document come back
// with their own Page.frameNavigated, and frame sessions go with their detach events.
// So a frame of an old document whose Page.frameDetached never came, as after a
// navigation to another process, is not read again.
function dropUnder(state: TabState, id: string, sessionId: string | undefined, top: boolean): void {
  for (const [frameId, frame] of state.frames) {
    if (frameId === id || frame.sessionId !== sessionId || frame.parentId === undefined) continue;
    if (!top && frame.parentId !== id) continue;
    state.frames.delete(frameId);
    if (!top) dropUnder(state, frameId, sessionId, false);
  }
}

function frameNavigated(state: TabState, params: Params, sessionId?: string): void {
  const frame = objectOf(params.frame);
  const id = text(frame.id);
  if (id === "") return;
  const parentId = text(frame.parentId) || undefined;
  const top = sessionId === undefined && parentId === undefined;
  dropUnder(state, id, sessionId, top);
  state.frames.set(id, {
    url: text(frame.url),
    loaderId: text(frame.loaderId) || undefined,
    parentId,
    sessionId,
  });
  if (top) {
    state.topFrameId = id;
    state.topCommittedAt = Date.now();
  }
}

// The type values of CDP are the four of the contract. Another value still blocks
// the tab, so it counts as an alert rather than as no dialog.
function dialogFrom(params: Params): FailureDialog {
  const type = DIALOG_TYPES.find((listed) => listed === params.type) ?? "alert";
  const dialog: FailureDialog = { type, message: text(params.message) };
  if (type === "prompt") dialog.default_prompt = text(params.defaultPrompt);
  return dialog;
}

// The event comes while Page is on, from the attach (spec 18.1, rule 2), on the session of
// the frame that starts the download, and no command asks for it.
function downloadWillBegin(tabId: number, state: TabState, params: Params): void {
  const tabUrl = state.topFrameId === undefined ? undefined : state.frames.get(state.topFrameId)?.url;
  const event: WillBegin = {
    tabId,
    client: state.client,
    url: text(params.url),
    suggestedFilename: text(params.suggestedFilename),
    ...(tabUrl === undefined || tabUrl === "" ? {} : { tabUrl }),
  };
  for (const hook of willBeginHooks) runHook(hook, event);
}

// Page is on from the attach, so the event needs no enable. An event with no node gives no node
// to set, so no hook gets it.
function fileChooserOpened(tabId: number, params: Params, sessionId?: string): void {
  const { backendNodeId } = params;
  if (typeof backendNodeId !== "number") return;
  const event: FileChooser = { tabId, ...(sessionId === undefined ? {} : { sessionId }), backendNodeId, mode: text(params.mode) };
  for (const hook of chooserHooks) runHook(hook, event);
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
    case "Target.targetInfoChanged":
      frameChanged(state, given);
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
    case "Page.downloadWillBegin":
      downloadWillBegin(tabId, state, given);
      return;
    // The chooser of a click while a file_upload call holds the intercept in the session (#404; INV J9).
    case "Page.fileChooserOpened":
      fileChooserOpened(tabId, given, sessionId);
      return;
    // The events of the list of network_read, which network.ts keeps (#414). It drops the event
    // of a tab with no list.
    case "Network.requestWillBeSent":
    case "Network.requestWillBeSentExtraInfo":
    case "Network.responseReceived":
    case "Network.responseReceivedExtraInfo":
    case "Network.loadingFailed":
      for (const hook of networkHooks) runHook(hook, { tabId, state, method, params: given, sessionId });
      return;
    // The events of the replay of console_read (#405; INV J1, J5). They come only while a call has
    // Runtime or Log on in the session, and the hook of the call drops the event of another tab. An
    // exceptionRevoked takes back an exceptionThrown, as for a rejected promise that the page handles
    // later.
    case "Runtime.consoleAPICalled":
    case "Runtime.exceptionThrown":
    case "Runtime.exceptionRevoked":
    case "Log.entryAdded":
      for (const hook of consoleHooks) runHook(hook, { tabId, state, method, params: given, sessionId });
      return;
  }
}
