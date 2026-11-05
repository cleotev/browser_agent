// The one owner of chrome.debugger. Tools send through a per-call session, so
// that each response lists what that call sent. Any detach ends the session for
// good as far as a running call knows, so a call that saw one never attaches again
// by itself: Cancel is a revocation by the user, and an own detach gave the tab up.

import { ToolError, timeoutError, unknownTabError } from "./dispatch.js";
import type { CallEvent, ToolCall } from "./dispatch.js";
import { detachAccepted, detachedError, mapFailure } from "./cdp_errors.js";
import { sendEvent } from "./native.js";
import type { OutboundEvent, TeardownReason } from "./native.js";
import type { DetachReason, ProtocolError } from "./proto.js";
import { isGone, ownerOf } from "./store.js";

const CDP_VERSION = "1.3";
export const DETACH_BATCH_MS = 100;

export interface CdpSession {
  send<R = Record<string, unknown>>(tabId: number, method: string, params?: object): Promise<R>;
}

type DetachEvent = Extract<OutboundEvent, { name: "debugger_detached" }>;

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

function cut(tabId: number): void {
  cutAt.set(tabId, ++detaches);
}

// `pending` counts as well: a call that arrives in the batch window took `detaches`
// after the cut, and the daemon has no event yet.
function isCut(tabId: number, since: number): boolean {
  return pending.has(tabId) || (cutAt.get(tabId) ?? 0) > since;
}

export function stampCall(event: CallEvent): void {
  if (event.phase === "start") arrivals.set(event.call, detaches);
  else ended.add(event.call);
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

// A client gone at either check gets no session (spec 17.1, Tabs and groups,
// item 7). `held` is false when a Cancel, a teardown, or detachTab took the link
// while the attach was running, and the session then ends here. A read that fails
// counts as gone, because a session with no link would stay until the worker stops.
async function open(client: string, tabId: number, held: () => boolean): Promise<void> {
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
  if (!gone && held()) return;
  if (held()) links.delete(tabId); // Before the detach, in case it fires onDetach.
  // A newer link means a newer session, and Chrome has one session for each tab.
  if (!links.has(tabId)) await quietDetach(tabId);
  throw new ToolError(gone ? unknownTabError(tabId) : await lostError(tabId));
}

export function attach(client: string, tabId: number): Promise<void> {
  const current = links.get(tabId);
  if (current !== undefined) return current;
  const link: Promise<void> = open(client, tabId, () => links.get(tabId) === link);
  links.set(tabId, link);
  link.catch(() => {
    if (links.get(tabId) === link) links.delete(tabId); // A failure is not cached.
  });
  return link;
}

async function command<R>(tabId: number, method: string, params?: object): Promise<R> {
  return ((await chrome.debugger.sendCommand({ tabId }, method, params)) ?? {}) as R;
}

function sessionFor(call: ToolCall): CdpSession {
  const since = arrivals.get(call) ?? detaches;
  const refuseEnded = (): void => {
    if (ended.has(call)) throw new ToolError(timeoutError("tool", call.tool));
  };
  const ready = async (tabId: number): Promise<void> => {
    refuseEnded(); // First, so that an answered call opens no debugger session.
    if (isCut(tabId, since)) throw new ToolError(await lostError(tabId));
    await attach(call.client, tabId);
  };
  return {
    async send<R>(tabId: number, method: string, params?: object): Promise<R> {
      for (let retried = false; ; retried = true) {
        await ready(tabId);
        // Each pass, in the turn of the push, so a command is listed or not sent.
        refuseEnded();
        const used = links.get(tabId);
        // In the turn the command goes out, so a throw or the limit keeps it. A
        // retry adds nothing, because the list holds each command once.
        if (!retried) call.cdp.push(method);
        try {
          return await command<R>(tabId, method, params);
        } catch (thrown) {
          // The link stays for any other failure: Chrome rejects a command before
          // it fires onDetach, and onDetach ignores a tab with no link.
          if (retried || mapFailure(thrown, tabId, method) !== "retry") {
            throw await toolError(thrown, tabId, method);
          }
          if (links.get(tabId) === used) links.delete(tabId);
        }
      }
    },
  };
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
