// The native port to the host. connect() runs on every wake and does nothing
// while a port is open, so a late retry or a repeat start cannot open a second.

import type { Envelope } from "./proto.js";
import { PROTOCOL_VERSION } from "./proto.js";
import { dispatch, resetLink } from "./dispatch.js";
import {
  clearHostError,
  clearTabSets,
  ensureBrowserId,
  markAllGone,
  setHostError,
  setHostTrying,
} from "./store.js";

export const HOST_NAME = "lba.host";
export const RETRY_ALARM = "lba-reconnect";
export const ALARM_PERIOD_MINUTES = 0.5;
export const RETRY_DELAY_MS = 1_000;
export const HOOK_LIMIT_MS = 2_000;
// The quiet time after a pressed try. Chrome has no signal that a port opened (see
// runTeardown), so a port that is still open after this time counts as connected.
export const TRY_WAIT_MS = 2_000;

// `stop` is the Stop of the person (spec 17.3, Stop). The stop of #138 calls
// detachAll with it, and runTeardown never passes it.
export type TeardownReason = "worker_start" | "port_lost" | "stop";
export type TeardownHook = (reason: TeardownReason) => void | Promise<void>;

type EventForm = Extract<Envelope, { type: "event" }>;
type WithoutEnvelope<E> = E extends EventForm ? Omit<E, "v" | "type"> : never;
export type OutboundEvent = WithoutEnvelope<EventForm>;

const teardownHooks: TeardownHook[] = [];

let port: chrome.runtime.Port | null = null;
let connecting: Promise<void> | null = null;
let settled: Promise<void> = Promise.resolve();
let retrySpent = false;
// The wait of the newest pressed try (retryNow).
let tryTimer: ReturnType<typeof setTimeout> | undefined;

export function onTeardown(hook: TeardownHook): void {
  teardownHooks.push(hook);
}

// Hooks start together, so a hung hook delays none of the others. They must be
// idempotent: a failed start and a lost port take the same path, because Chrome
// has no signal that a port opened. A hook that needs the agent tab sets reads
// them before its first await, because the clear is next on the store chain.
async function runTeardown(reason: TeardownReason): Promise<void> {
  const running = teardownHooks.map(async (hook) => {
    try {
      await hook(reason);
    } catch (thrown) {
      console.error(thrown);
    }
  });
  // In this turn, so that any owner check or addTab after the loss sees it. A
  // call queued on the old link then gets unknown_tab, and a handler that ends
  // later writes no set (spec 17.1, Tabs and groups, item 7).
  const cleared = Promise.all([markAllGone(), clearTabSets()]).catch(console.error);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const limit = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, HOOK_LIMIT_MS);
  });
  await Promise.race([Promise.all(running), limit]);
  clearTimeout(timer);
  await cleared;
}

function post(target: chrome.runtime.Port, frame: Envelope): boolean {
  if (port !== target) return false; // A response stays on the link of its request.
  try {
    target.postMessage(frame);
    return true;
  } catch (thrown) {
    console.error(thrown);
    return false;
  }
}

function linkLost(message: string): void {
  port = null;
  resetLink();
  setHostError(message).catch(console.error);
  settled = runTeardown("port_lost");
  if (retrySpent) return; // The alarm takes over (spec 17.1, Keep-alive and link loss).
  retrySpent = true;
  setTimeout(() => void connect(), RETRY_DELAY_MS);
}

async function open(): Promise<void> {
  try {
    await settled;
    // Read first, so that the hello is the first frame on the port.
    const browserId = await ensureBrowserId();
    const opened = chrome.runtime.connectNative(HOST_NAME);
    port = opened;
    opened.onMessage.addListener((frame: unknown) => {
      retrySpent = false;
      dispatch(frame, (out) => post(opened, out));
    });
    opened.onDisconnect.addListener(() => {
      linkLost(chrome.runtime.lastError?.message ?? "The native host closed.");
    });
    post(opened, {
      v: PROTOCOL_VERSION,
      type: "event",
      name: "hello",
      from: "extension",
      protocol_version: PROTOCOL_VERSION,
      browser_id: browserId,
      extension_version: chrome.runtime.getManifest().version,
    });
  } catch (thrown) {
    linkLost(thrown instanceof Error ? thrown.message : String(thrown));
  }
}

export function connect(): Promise<void> {
  if (port !== null) return Promise.resolve();
  connecting ??= open().finally(() => {
    connecting = null;
  });
  return connecting;
}

// Chrome runs no onDisconnect for a worker that stopped, so each start does the
// same cleanup first (spec 17.1, Keep-alive and link loss).
export function startLink(): Promise<void> {
  settled = runTeardown("worker_start");
  return connect();
}

export async function alarmTick(): Promise<void> {
  if (port === null) return connect();
  retrySpent = false;
  await clearHostError();
}

// The page message of the button "Try again". It is not on the wire, so the schema has no
// form for it.
export interface HostRetryMessage {
  type: "host_retry";
}

function isHostRetryMessage(message: unknown): message is HostRetryMessage {
  const { type } = (message ?? {}) as Partial<Record<keyof HostRetryMessage, unknown>>;
  return type === "host_retry";
}

// "Try again" of the block "LBA program" (plan 7.2, rule E11): one connect now, with no
// wait for the alarm. The mark `trying` is stored first, so the panel shows H4 while the
// try runs. A failed try needs no code here: linkLost stores the new text, which ends the
// mark. One timer handle, and a press ends the wait of an older press before its own
// first await, so the newest press owns the wait and the timer of an older press cannot
// end it. The timer clears the fault only when the port of its try is still the open
// port: a port that the alarm opened inside the wait has not stayed open for the wait,
// and the alarm tick has the rule for it. A recorded limit: a worker that stops inside
// the wait leaves `trying` stored until the next fault or the first alarm tick that
// finds the port open, 60 seconds at most: the alarm starts the worker within 30
// seconds, and the tick after it finds the port.
export async function retryNow(): Promise<void> {
  clearTimeout(tryTimer);
  await setHostTrying(true);
  await connect();
  const tried = port;
  clearTimeout(tryTimer); // The timer of a press that ran beside this one.
  tryTimer = setTimeout(() => {
    const ended = tried !== null && port === tried ? clearHostError() : setHostTrying(false);
    ended.catch(console.error);
  }, TRY_WAIT_MS);
}

// The onMessage handler of the button "Try again". A message of another form changes
// nothing. It returns nothing, because a sendMessage waits on a listener that returns true.
export function handleHostMessage(message: unknown): void {
  if (!isHostRetryMessage(message)) return;
  retryNow().catch(console.error);
}

export function sendEvent(event: OutboundEvent): boolean {
  if (port === null) return false;
  return post(port, { ...event, v: PROTOCOL_VERSION, type: "event" } as Envelope);
}
