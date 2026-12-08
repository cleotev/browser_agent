// A fake of the Chrome APIs that the worker uses, and a way to start the built
// worker on it. The name has no .test suffix, so the test glob skips this file.
//
// A worker restart is a new module generation: `dist/worker.js?gen=N`. The resolve
// hook below copies `?gen=N` to the imports of that file, so a restart evaluates
// the whole graph again while the fake storage stays. That is what Chrome does.

import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { registerHooks } from "node:module";
import { join } from "node:path";
import type { TestContext } from "node:test";
import { pathToFileURL } from "node:url";
import { isDeepStrictEqual } from "node:util";
import { isOffscreenRead } from "../dist/clipboard_read.js";
import { RETRY_FIX, unknownTabError } from "../dist/dispatch.js";
import { LOST_BATCH_MS } from "../dist/group_lost.js";
import { PROTOCOL_VERSION } from "../dist/proto.js";
import { FakeDocument, FakePopup } from "./fake_dom.ts";
import {
  chromeFailure,
  DETACHED_TEXT,
  EXT_DIR,
  FIXTURES_DIR,
  fixtureRule,
  loadValidators,
  notAttachedText,
  readJson,
} from "./support.ts";

export const CLIENT = "4242";
export const NOT_FOUND = "Specified native messaging host not found.";
export const NO_GROUP = -1;
export const FIRST_WINDOW = 1;
export const NO_RECEIVER = "Could not establish connection. Receiving end does not exist.";
export const EXTENSION_ORIGIN = "chrome-extension://lba-test-extension";

const DIST_URL = `${pathToFileURL(join(EXT_DIR, "dist")).href}/`;
const MANIFEST = readJson(join(EXT_DIR, "manifest.json"));
export const EXTENSION_NAME: string = MANIFEST.name;
export const EXTENSION_VERSION: string = MANIFEST.version;
const TIMER_APIS = { apis: ["setTimeout"] } as const;
// With `clock`, Date runs on the fake clock as well, for a time in a result (waited_ms).
const CLOCK_APIS = { apis: ["setTimeout", "Date"] } as const;

// The methods that no P0 tool may send (spec 18.1). bootWorker fails on one. Page is
// on from each attach in M2.1 (spec 17.3, CDP), so Page.enable is not in the list.
export const FORBIDDEN_METHODS = ["Runtime.enable", "DOMSnapshot.disable"];

// The commands of each attach, in order (spec 17.3, Frames and CDP).
export const FIRST_ATTACH = ["Page.enable", "Target.setAutoAttach"];
export const AUTO_ATTACH = { autoAttach: true, waitForDebuggerOnStart: false, flatten: true };

// Chrome's text for a message to a gone frame session (devtools_session.cc).
export const SESSION_GONE_TEXT = "Session with given id not found.";

// An answer of Page.getLayoutMetrics, hand-written from the CDP docs (spec 17.3, Screenshots):
// `cssVisualViewport` in CSS pixels and the deprecated `visualViewport` in device pixels, so the
// ratio of the two widths is the dpr. screenshot.test.ts and record_gif.test.ts use it.
export function metrics(width: number, height: number, dpr: number, pageX = 0, pageY = 0) {
  const zoom = { offsetX: 0, offsetY: 0, scale: 1, zoom: 1 };
  return {
    cssVisualViewport: { ...zoom, pageX, pageY, clientWidth: width, clientHeight: height },
    visualViewport: { ...zoom, pageX, pageY, clientWidth: width * dpr, clientHeight: height * dpr },
  };
}

// A refusal of chrome.tabs.group in a window (D20). The text is from general knowledge;
// I10 saw no refusal.
export const GROUP_REFUSED = "Grouping is not supported by tabs in this window.";


registerHooks({
  resolve(specifier, context, nextResolve) {
    const resolved = nextResolve(specifier, context);
    const gen = /[?&]gen=\d+/.exec(context.parentURL ?? "");
    if (gen === null || !resolved.url.startsWith(DIST_URL)) return resolved;
    return { ...resolved, url: `${resolved.url}?${gen[0].slice(1)}` };
  },
});

const validators = loadValidators();
const envelope = validators(fixtureRule("valid/any.json"));

export function validateResult(tool: string, result: unknown) {
  const validate = validators(fixtureRule(`valid/results/${tool}.json`));
  assert.ok(validate(result), JSON.stringify(validate.errors));
}

export function readFixture(name: string) {
  return readJson(join(FIXTURES_DIR, "valid", name));
}

export const never = () => new Promise<never>(() => {});
export const okTool = async () => ({ result: {} });

// tabOpenTool gives a tab_open handler that numbers its tabs from first.
export function tabOpenTool(store: any, first: number) {
  let next = first;
  return async (call: any) => {
    const tab_id = next++;
    await store.addTab(call.client, tab_id);
    return { result: { tab_id } };
  };
}

// groupedTabOpen does what tabOpenTool does through the real joinGroup. False is
// unknown_tab and the tab stays open, because the client is gone. A throw closes
// the tab, because the tab is not in the set.
export function groupedTabOpen(group: any, chrome: FakeChrome, first: number, windowId = FIRST_WINDOW) {
  let next = first;
  return async (call: any) => {
    const tab_id = next++;
    chrome.tabs.state.set(tab_id, { groupId: NO_GROUP, windowId });
    try {
      if (await group.joinGroup(call.client, tab_id, windowId)) return { result: { tab_id } };
    } catch (thrown) {
      chrome.closeTab(tab_id);
      throw thrown;
    }
    return { error: unknownTabError(tab_id) };
  };
}

type Listener = (...args: any[]) => void;

export class FakeEvent {
  listeners: Listener[] = [];
  keep = new Set<Listener>(); // Listeners of an open page, which a worker stop leaves.

  addListener(listener: Listener) {
    this.listeners.push(listener);
  }

  removeListener(listener: (...args: any[]) => void) {
    this.listeners = this.listeners.filter((entry) => entry !== listener);
  }

  fire(...args: unknown[]) {
    for (const listener of [...this.listeners]) listener(...args);
  }

  dropWorkerListeners() {
    this.listeners = this.listeners.filter((listener) => this.keep.has(listener));
  }
}

export class FakePort {
  chrome: FakeChrome;
  onMessage = new FakeEvent();
  onDisconnect = new FakeEvent();
  posted: any[] = [];
  closed = false;
  failPosts = 0;

  constructor(chrome: FakeChrome) {
    this.chrome = chrome;
  }

  postMessage(frame: unknown) {
    if (this.closed) throw new Error("Attempting to use a disconnected port object");
    if (this.failPosts > 0) {
      this.failPosts--;
      throw new Error("postMessage failed");
    }
    const copy = JSON.parse(JSON.stringify(frame));
    if (!envelope(copy)) this.chrome.badFrames.push({ frame: copy, errors: envelope.errors });
    this.posted.push(copy);
  }

  deliver(frame: unknown) {
    this.onMessage.fire(JSON.parse(JSON.stringify(frame)));
  }

  // Chrome sets lastError only while the listeners run.
  close(lastErrorMessage?: string) {
    this.closed = true;
    const runtime = this.chrome.runtime;
    runtime.lastError = lastErrorMessage === undefined ? undefined : { message: lastErrorMessage };
    this.onDisconnect.fire();
    runtime.lastError = undefined;
  }
}

// One end of a chrome.runtime.connect port. Chrome tells only the far end of a
// disconnect.
export class RuntimePort extends FakePort {
  name: string;
  windowId: number; // The window of the page, for closePanel.
  peer!: RuntimePort;

  constructor(chrome: FakeChrome, name: string, windowId: number) {
    super(chrome);
    this.name = name;
    this.windowId = windowId;
  }

  disconnect() {
    if (this.closed) return;
    this.closed = true;
    this.peer.close();
  }
}

// Reads and writes yield through a real setImmediate and clone their values, so an
// unchained read-modify-write really loses a write.
class FakeArea {
  data: Record<string, any>;
  reads = 0;
  writes = 0;
  failGets = 0;
  failSets = 0;
  gate: Promise<void> | null = null;
  onUse: () => void;
  onChanged = new FakeEvent();

  constructor(data: Record<string, unknown> | undefined, onUse: () => void) {
    this.data = structuredClone(data ?? {});
    this.onUse = onUse;
  }

  async #turn() {
    this.onUse();
    await flush(1);
    await this.gate;
  }

  // Chrome skips an unchanged key and an absent key, and fires only with a
  // non-empty change list (from source, not tested live).
  #fireChanges(before: Record<string, unknown>, keys: string[]) {
    const changes: Record<string, { oldValue?: unknown; newValue?: unknown }> = {};
    for (const key of keys) {
      if (isDeepStrictEqual(before[key], this.data[key])) continue;
      changes[key] = {};
      if (key in before) changes[key].oldValue = before[key];
      if (key in this.data) changes[key].newValue = this.data[key];
    }
    if (Object.keys(changes).length > 0) this.onChanged.fire(structuredClone(changes));
  }

  async get(keys: string | string[]) {
    this.reads++;
    await this.#turn();
    if (this.failGets > 0) {
      this.failGets--;
      throw new Error("storage read failed");
    }
    const items: Record<string, unknown> = {};
    for (const key of typeof keys === "string" ? [keys] : keys) {
      if (key in this.data) items[key] = structuredClone(this.data[key]);
    }
    return items;
  }

  async set(items: Record<string, unknown>) {
    await this.#turn();
    if (this.failSets > 0) {
      this.failSets--;
      throw new Error("storage write failed");
    }
    const before = { ...this.data };
    Object.assign(this.data, structuredClone(items));
    this.writes++;
    this.#fireChanges(before, Object.keys(items));
  }

  async remove(keys: string | string[]) {
    await this.#turn();
    const before = { ...this.data };
    const removed = typeof keys === "string" ? [keys] : keys;
    for (const key of removed) delete this.data[key];
    this.#fireChanges(before, removed);
  }
}

export type DebuggerOp = "attach" | "detach" | "sendCommand" | "getTargets";

type DebuggerTarget = { tabId: number; sessionId?: string };
type LogEntry = {
  op: DebuggerOp;
  tabId?: number;
  sessionId?: string;
  version?: string;
  method?: string;
  params?: any;
};

// Every call takes one real turn of the loop, as a call into Chrome does. The
// sessions are on the fake chrome, so they outlive a restart of the worker. A
// frame session belongs to one tab and goes with its detach.
function fakeDebugger() {
  const failures = callFailures<DebuggerOp>();
  const inFlight: { tabId: number; reject: (e: Error) => void }[] = [];

  const dropFrames = (tabId: number) => {
    for (const [sessionId, owner] of debug.frames) {
      if (owner === tabId) debug.frames.delete(sessionId);
    }
  };

  const methodFailures = callFailures<string>();
  // The domains that are on in each session since the last attach of its tab, by
  // "tab/session": an enable adds, a disable deletes.
  const enabled = new Map<string, Set<string>>();
  const sessionKey = (tabId: number, sessionId?: string) => `${tabId}/${sessionId ?? ""}`;

  const debug = {
    attached: new Set<number>(),
    frames: new Map<string, number>(), // Frame session id to its tab.
    log: [] as LogEntry[],
    forbidden: [] as string[],
    // The reply of each method: a value, or a function of the target and the params
    // that gives the value or a promise of it. Each reply is a copy.
    results: new Map<string, unknown>(),
    extraTargets: [] as { attached: boolean; tabId?: number }[],
    attachGate: null as Promise<void> | null,
    holdCommands: false,
    holdMethods: new Set<string>(), // Commands of these methods wait like holdCommands.
    ownDetachFires: false, // Chromium's source says false. Tests run true as well.
    onDetach: new FakeEvent(),
    onEvent: new FakeEvent(),

    failNext: failures.failNext,

    // The next command of `method` fails, whatever comes before it, as the first
    // commands of an attach.
    failMethod: methodFailures.failNext,

    logged(op: DebuggerOp) {
      return debug.log.filter((entry) => entry.op === op);
    },

    loggedTabs(op: DebuggerOp) {
      return debug.logged(op).map((entry) => entry.tabId);
    },

    async attach({ tabId }: { tabId: number }, version: string) {
      debug.log.push({ op: "attach", tabId, version });
      await debug.attachGate;
      await failures.enter("attach");
      if (debug.attached.has(tabId)) {
        throw new Error(`Another debugger is already attached to the tab with id: ${tabId}.`);
      }
      debug.attached.add(tabId);
      for (const key of enabled.keys()) {
        if (key.startsWith(`${tabId}/`)) enabled.delete(key);
      }
    },

    async detach({ tabId }: { tabId: number }) {
      debug.log.push({ op: "detach", tabId });
      await failures.enter("detach");
      if (!debug.attached.delete(tabId)) throw new Error(notAttachedText(tabId));
      dropFrames(tabId);
      if (debug.ownDetachFires) debug.onDetach.fire({ tabId }, "target_closed");
    },

    // The log has `sessionId` only for a frame session, so a top-session entry
    // keeps the M1 form.
    async sendCommand({ tabId, sessionId }: DebuggerTarget, method: string, params?: object) {
      const target = sessionId === undefined ? { tabId } : { tabId, sessionId };
      debug.log.push({ op: "sendCommand", ...target, method, params });
      if (FORBIDDEN_METHODS.includes(method)) debug.forbidden.push(method);
      // Spec 18.1, rule 3: no domain is turned on twice in one session of an attach. A
      // disable turns it off, so the enable after it is not a second one.
      const key = sessionKey(tabId, sessionId);
      if (method.endsWith(".enable")) {
        const on = enabled.get(key) ?? new Set<string>();
        if (on.has(method)) debug.forbidden.push(`a second ${method}`);
        enabled.set(key, on.add(method));
      } else if (method.endsWith(".disable")) {
        enabled.get(key)?.delete(`${method.slice(0, -".disable".length)}.enable`);
      }
      if (debug.holdCommands || debug.holdMethods.has(method)) {
        await new Promise<void>((_, reject) => inFlight.push({ tabId, reject }));
      }
      await failures.enter("sendCommand");
      methodFailures.check(method);
      if (!debug.attached.has(tabId)) throw new Error(notAttachedText(tabId));
      if (sessionId !== undefined && debug.frames.get(sessionId) !== tabId) {
        throw chromeFailure(SESSION_GONE_TEXT, "json");
      }
      const canned = debug.results.get(method);
      return structuredClone(typeof canned === "function" ? await canned(target, params) : canned);
    },

    // An event of the tab, or of one of its frame sessions.
    emit(tabId: number, method: string, params: object = {}, sessionId?: string) {
      const source = sessionId === undefined ? { tabId } : { tabId, sessionId };
      debug.onEvent.fire(source, method, structuredClone(params));
    },

    // Chrome attaches a frame from another site under auto-attach. `parent` is the
    // session that reports it, absent for the top session.
    attachFrame(tabId: number, sessionId: string, targetInfo: object, parent?: string) {
      debug.frames.set(sessionId, tabId);
      const info = { targetId: sessionId.toUpperCase(), type: "iframe", url: "", ...targetInfo };
      const params = { sessionId, targetInfo: info, waitingForDebugger: false };
      debug.emit(tabId, "Target.attachedToTarget", params, parent);
    },

    detachFrame(tabId: number, sessionId: string, parent?: string) {
      debug.frames.delete(sessionId);
      const params = { sessionId, targetId: sessionId.toUpperCase() };
      debug.emit(tabId, "Target.detachedFromTarget", params, parent);
    },

    // The commands sent to one session: the top one with no sessionId.
    sentTo(sessionId?: string) {
      return debug.logged("sendCommand").filter((entry) => entry.sessionId === sessionId);
    },

    async getTargets() {
      debug.log.push({ op: "getTargets" });
      await failures.enter("getTargets");
      const own = [...debug.attached].map((tabId) => ({ attached: true, tabId }));
      return [...own, ...debug.extraTargets];
    },

    rejectInFlight(tabId: number, text = DETACHED_TEXT) {
      for (let i = inFlight.length - 1; i >= 0; i--) {
        if (inFlight[i].tabId !== tabId) continue;
        inFlight.splice(i, 1)[0].reject(new Error(text));
      }
    },

    // A detach that Chrome starts: the pending commands reject, then the event fires.
    lose(tabId: number, reason: string, text = DETACHED_TEXT) {
      debug.rejectInFlight(tabId, text);
      debug.attached.delete(tabId);
      dropFrames(tabId);
      debug.onDetach.fire({ tabId }, reason);
    },

    cancel() {
      for (const tabId of [...debug.attached]) debug.lose(tabId, "canceled_by_user");
    },

    // The tab may live on, so a test that wants it gone adds it to tabs.closed.
    closeTarget(tabId: number) {
      debug.lose(tabId, "target_closed");
    },
  };
  return debug;
}

export type DownloadOp = "pause" | "resume" | "cancel" | "search" | "removeFile" | "erase";

// The downloads of the profile (#260; D38, the J1 record). `items` has the state of each item,
// and `log` each call with its id, so a test reads the order of the steps. `start` makes an
// item and fires onCreated, as Chrome does when a download starts. A pause of a complete item
// gives no error (J1), and a cancel of one changes nothing. A step on an id that is gone fails
// with the text of Chrome (from general knowledge), and so does removeFile of a file that is
// gone. The items outlive a restart of the worker, as in Chrome.
function fakeDownloads() {
  let nextId = 1;
  const downloads = {
    items: new Map<number, any>(),
    log: [] as { op: DownloadOp; id: number }[],
    onCreated: new FakeEvent(),
    onChanged: new FakeEvent(),

    start(fields: object = {}) {
      const id = nextId++;
      const item = { id, url: "", finalUrl: "", referrer: "", filename: "", mime: "text/plain", state: "in_progress", paused: false, exists: true, ...fields };
      downloads.items.set(id, item);
      downloads.onCreated.fire(structuredClone(item));
      return id;
    },

    // Chrome gives the item its local path after onCreated, and onChanged brings it (#321).
    name(id: number, filename: string) {
      const item = downloads.items.get(id);
      const previous = item.filename;
      item.filename = filename;
      downloads.onChanged.fire({ id, filename: { previous, current: filename } });
    },

    // The calls of one op, by id.
    calls(op: DownloadOp) {
      return downloads.log.filter((entry) => entry.op === op).map(({ id }) => id);
    },

    async step(op: DownloadOp, id: number) {
      downloads.log.push({ op, id });
      await flush(1);
      const item = downloads.items.get(id);
      if (item === undefined) throw new Error(`Invalid download id ${id}`);
      return item;
    },

    async pause(id: number) {
      const item = await downloads.step("pause", id);
      if (item.state === "in_progress") item.paused = true;
    },
    async resume(id: number) {
      const item = await downloads.step("resume", id);
      if (item.state === "in_progress") item.paused = false;
    },
    async cancel(id: number) {
      const item = await downloads.step("cancel", id);
      if (item.state === "in_progress") Object.assign(item, { state: "interrupted", error: "USER_CANCELED", paused: false, exists: false });
    },
    async search({ id }: { id: number }) {
      downloads.log.push({ op: "search", id });
      await flush(1);
      const item = downloads.items.get(id);
      return item === undefined ? [] : [structuredClone(item)];
    },
    async removeFile(id: number) {
      const item = await downloads.step("removeFile", id);
      if (item.state !== "complete" || !item.exists) throw new Error("Download file already deleted");
      item.exists = false;
    },
    async erase({ id }: { id: number }) {
      downloads.log.push({ op: "erase", id });
      await flush(1);
      return downloads.items.delete(id) ? [id] : [];
    },
  };
  return downloads;
}

// One list of failures for each call name.
function callFailures<Op extends string>() {
  const queued = new Map<Op, Error[]>();
  return {
    failNext(op: Op, text: string, form: "plain" | "json" = "plain") {
      queued.set(op, [...(queued.get(op) ?? []), chromeFailure(text, form)]);
    },

    check(op: Op) {
      const failure = queued.get(op)?.shift();
      if (failure !== undefined) throw failure;
    },

    // Every fake call takes one real turn of the loop, then may fail.
    async enter(op: Op) {
      await flush(1);
      this.check(op);
    },
  };
}

type OffscreenOp = "createDocument" | "closeDocument";

// The offscreen document of a clipboard read (#416; clipboard_read.ts and offscreen.ts): one at
// most, as in Chrome. `log` holds each step in order: "create <url> <reasons>", "read", or
// "close", with a create or a close also when it fails. `reply` is the answer of the document to
// a read: a value, or a function that gives it or throws; each answer is a copy. Chrome rejects
// a create while a document is open and a close with none (both texts from general knowledge,
// not verified). The reason for this fake (spec 10.1, rule 7): the read handler and
// clipboard_read.ts need chrome.offscreen and a reply of the document, and no other fake has
// them.
function fakeOffscreen() {
  const failures = callFailures<OffscreenOp>();
  const offscreen = {
    Reason: { CLIPBOARD: "CLIPBOARD" },
    open: false,
    log: [] as string[],
    justification: undefined as string | undefined, // Of the last create.
    reply: { ok: true, text: "" } as unknown,
    failNext: failures.failNext,
    async createDocument({ url, reasons, justification }: { url: string; reasons: string[]; justification: string }) {
      offscreen.log.push(`create ${url} ${reasons.join(",")}`);
      await failures.enter("createDocument");
      if (offscreen.open) throw new Error("Only a single offscreen document may be created.");
      offscreen.open = true;
      offscreen.justification = justification;
    },
    async closeDocument() {
      offscreen.log.push("close");
      await failures.enter("closeDocument");
      if (!offscreen.open) throw new Error("No current offscreen document.");
      offscreen.open = false;
    },
    // A read message of runtime.sendMessage: with no document, no receiver.
    read(): unknown {
      if (!offscreen.open) throw new Error(NO_RECEIVER);
      offscreen.log.push("read");
      const { reply } = offscreen;
      return structuredClone(typeof reply === "function" ? reply() : reply);
    },
  };
  return offscreen;
}

type FakeTab = {
  groupId: number;
  windowId: number;
  url?: string;
  title?: string;
  status?: string;
  pendingUrl?: string;
  pinned?: boolean; // Absent is false.
  active?: boolean; // Absent: tabs.get gives no `active` (#554).
};
// A window has bounds and a state only when a test seeds them (addPopup, for the fit of
// #332) or an update sets them.
type FakeWindow = { id: number; type: string; focused: boolean; top?: number; height?: number; state?: string };
type WindowUpdate = { focused?: boolean; height?: number; top?: number };
type WindowOp = "getAll" | "create" | "get" | "update" | "remove" | "getLastFocused" | "getCurrent";
type CreateOptions = {
  url?: string;
  focused?: boolean;
  type?: string;
  width?: number;
  height?: number;
};
type FakeGroup = { id: number; title: string; color: string; windowId: number };
type GroupOptions = {
  tabIds: number | number[];
  groupId?: number;
  createProperties?: { windowId?: number };
};
export type OpenOptions = {
  url?: string;
  popup?: boolean;
  groupId?: number;
  opener?: number;
  source?: number;
  target?: boolean;
  targetFirst?: boolean; // The navigation target comes before onCreated.
};

export const POPUP_URL = "http://127.0.0.1:8765/m2/popup.html";

// Every call takes one real turn of the loop, as on the fake debugger. The tabs
// and groups are on the fake chrome, so they outlive a restart of the worker. A tab
// with no entry in `state` is in no group, in the first window.
function fakeTabStrip(closePanel: (windowId: number) => void) {
  const tabFailures = callFailures<"group" | "ungroup" | "query" | "get" | "create" | "update" | "remove">();
  const groupFailures = callFailures<"get" | "update" | "query">();
  const windowFailures = callFailures<WindowOp>();
  let nextGroup = 100;
  let nextWindow = 100;
  let nextTab = 1000;

  const tabOf = (tabId: number): FakeTab =>
    tabs.state.get(tabId) ?? { groupId: NO_GROUP, windowId: FIRST_WINDOW };

  const tabsIn = (groupId: number) =>
    [...tabs.state].filter(([, tab]) => tab.groupId === groupId).map(([tabId]) => tabId);

  const groupOf = (groupId: number) => {
    const group = tabGroups.groups.get(groupId);
    if (group === undefined) throw new Error(`No group with id: ${groupId}.`);
    return group;
  };

  // A new tab has no `url` until it commits (from the Chrome docs on `pendingUrl`).
  const addTab = (windowId: number, url?: string) => {
    const id = nextTab++;
    const tab = { groupId: NO_GROUP, windowId, status: "loading", url: "", pendingUrl: url };
    tabs.state.set(id, tab);
    return { id, ...tab };
  };

  // Call it after `state` has the tab out of the group: it fires the event, and it
  // drops the group if no tab is left, as a close or an ungroup does.
  const leaveGroup = (tabId: number, groupId: number) => {
    const group = tabGroups.groups.get(groupId);
    if (group === undefined) return;
    tabs.onUpdated.fire(tabId, { groupId: NO_GROUP });
    if (tabsIn(groupId).length === 0) {
      tabGroups.groups.delete(groupId);
      tabGroups.onRemoved.fire({ ...group });
    }
  };

  // chrome.debugger is not part of this. Call debugger.closeTarget for a tab with
  // a session. `info` is the removeInfo beside windowId, and null fires with none.
  const closeTab = (tabId: number, info: object | null = { isWindowClosing: false }) => {
    const { groupId, windowId } = tabOf(tabId);
    tabs.state.delete(tabId);
    tabs.closed.add(tabId);
    leaveGroup(tabId, groupId);
    if (info === null) tabs.onRemoved.fire(tabId);
    else tabs.onRemoved.fire(tabId, { windowId, ...info });
  };

  // The stored window itself, for a change. A call gets a copy (knownWindow).
  const windowEntry = (windowId: number) => {
    const window = windows.list.find(({ id }) => id === windowId);
    if (window === undefined) throw new Error(`No window with id: ${windowId}.`);
    return window;
  };
  const knownWindow = (windowId: number) => ({ ...windowEntry(windowId) });

  // Every call takes one real turn of the loop. The windows are on the fake chrome,
  // so they outlive a restart of the worker. Error texts are from general knowledge.
  const windows = {
    WINDOW_ID_NONE: -1,
    list: [{ id: FIRST_WINDOW, type: "normal", focused: true }] as FakeWindow[],
    createCalls: [] as CreateOptions[],
    updates: [] as { windowId: number; properties: WindowUpdate }[],
    lastFocused: FIRST_WINDOW,
    current: FIRST_WINDOW, // What the page that runs next gets from getCurrent.
    failNext: windowFailures.failNext,
    onRemoved: new FakeEvent(),

    has: (windowId: number) => windows.list.some(({ id }) => id === windowId),

    addNormal(windowId: number) {
      windows.list.push({ id: windowId, type: "normal", focused: false });
    },

    // The prompt window of the record of #332, opened at the top 30 and the height 320, as
    // the current window of the page that runs next. `fields` change it.
    addPopup(windowId: number, fields: Partial<FakeWindow> = {}) {
      windows.list.push({ id: windowId, type: "popup", focused: true, top: 30, height: 320, state: "normal", ...fields });
      windows.current = windowId;
    },

    entry: windowEntry,

    async getAll({ windowTypes = ["normal", "popup"] }: { windowTypes?: string[] } = {}) {
      await windowFailures.enter("getAll");
      return windows.list.filter(({ type }) => windowTypes.includes(type)).map((w) => ({ ...w }));
    },

    // Chrome focuses a new window by default (from general knowledge).
    async create(options: CreateOptions) {
      windows.createCalls.push(structuredClone(options));
      await windowFailures.enter("create");
      const { url, focused = true, type = "normal" } = options;
      const window = { id: nextWindow++, type, focused };
      windows.list.push(window);
      if (focused) windows.lastFocused = window.id;
      return { ...window, tabs: [addTab(window.id, url)] };
    },

    async get(windowId: number) {
      await windowFailures.enter("get");
      return knownWindow(windowId);
    },

    // The bounds go on the window, so the next getCurrent reads them.
    async update(windowId: number, properties: WindowUpdate) {
      windows.updates.push({ windowId, properties });
      await windowFailures.enter("update");
      const { focused, ...bounds } = properties;
      const window = Object.assign(windowEntry(windowId), bounds);
      if (focused) windows.lastFocused = windowId;
      return { ...window };
    },

    async remove(windowId: number) {
      await windowFailures.enter("remove");
      knownWindow(windowId);
      closeWindow(windowId);
    },

    async getLastFocused() {
      await windowFailures.enter("getLastFocused");
      return knownWindow(windows.lastFocused);
    },

    async getCurrent() {
      await windowFailures.enter("getCurrent");
      return knownWindow(windows.current);
    },
  };

  // Also the user's close. A window takes its side panel with it.
  const closeWindow = (windowId: number) => {
    windows.list = windows.list.filter(({ id }) => id !== windowId);
    if (windows.lastFocused === windowId) {
      windows.lastFocused = windows.list.at(-1)?.id ?? -1;
    }
    closePanel(windowId);
    windows.onRemoved.fire(windowId);
  };

  const tabs = {
    state: new Map<number, FakeTab>(),
    closed: new Set<number>(),
    gets: 0,
    groupCalls: [] as GroupOptions[],
    ungroupCalls: [] as number[],
    createCalls: [] as { windowId?: number; url?: string; active?: boolean }[],
    updateCalls: [] as { tabId: number; url?: string; active?: boolean }[],
    removeCalls: [] as number[],
    failNext: tabFailures.failNext,
    onRemoved: new FakeEvent(),
    onUpdated: new FakeEvent(),
    onDetached: new FakeEvent(),
    onAttached: new FakeEvent(),
    onCreated: new FakeEvent(),
    onReplaced: new FakeEvent(),

    async get(tabId: number) {
      tabs.gets++;
      await flush(1);
      tabFailures.check("get");
      if (tabs.closed.has(tabId)) throw new Error(`No tab with id: ${tabId}.`);
      return { id: tabId, ...tabOf(tabId) };
    },

    async create(options: { windowId?: number; url?: string; active?: boolean }) {
      tabs.createCalls.push(structuredClone(options));
      await flush(1);
      tabFailures.check("create");
      const { windowId = FIRST_WINDOW, url } = options;
      if (!windows.list.some(({ id }) => id === windowId)) {
        throw new Error(`No window with id: ${windowId}.`);
      }
      return addTab(windowId, url);
    },

    // A url starts a load, as Chrome does: the tab is loading until finishLoad. An update
    // with no url, as `active: true` of a handover (#254), starts no load.
    async update(tabId: number, properties: { url?: string; active?: boolean }) {
      tabs.updateCalls.push({ tabId, ...structuredClone(properties) });
      await flush(1);
      tabFailures.check("update");
      if (tabs.closed.has(tabId)) throw new Error(`No tab with id: ${tabId}.`);
      if (properties.url === undefined) return { id: tabId, ...tabOf(tabId) };
      const tab = { ...tabOf(tabId), status: "loading", pendingUrl: properties.url };
      tabs.state.set(tabId, tab);
      tabs.onUpdated.fire(tabId, { status: "loading" }, { id: tabId, ...tab });
      return { id: tabId, ...tab };
    },

    async remove(tabId: number) {
      tabs.removeCalls.push(tabId);
      await flush(1);
      tabFailures.check("remove");
      if (tabs.closed.has(tabId)) throw new Error(`No tab with id: ${tabId}.`);
      closeTab(tabId);
    },

    // A given group keeps its window, and Chrome moves the tabs there.
    async group(options: GroupOptions) {
      tabs.groupCalls.push(structuredClone(options));
      await flush(1);
      const { tabIds, groupId, createProperties } = options;
      if (groupId !== undefined && createProperties !== undefined) {
        throw new Error("group takes groupId or createProperties, not both");
      }
      tabFailures.check("group");
      const ids = [tabIds].flat();
      for (const tabId of ids) {
        if (tabs.closed.has(tabId)) throw new Error(`No tab with id: ${tabId}.`);
      }
      if (groupId !== undefined) groupOf(groupId);
      const id = groupId ?? nextGroup++;
      if (groupId === undefined) {
        const windowId = createProperties?.windowId ?? tabOf(ids[0]).windowId;
        tabGroups.groups.set(id, { id, title: "", color: "grey", windowId });
      }
      for (const tabId of ids) {
        tabs.state.set(tabId, { ...tabOf(tabId), groupId: id, windowId: groupOf(id).windowId });
        tabs.onUpdated.fire(tabId, { groupId: id });
      }
      return id;
    },

    // One id, as the extension sends. A tab in no group is no error, as in Chrome (from
    // general knowledge), and it keeps its entry as it is.
    async ungroup(tabId: number) {
      tabs.ungroupCalls.push(tabId);
      await flush(1);
      tabFailures.check("ungroup");
      if (tabs.closed.has(tabId)) throw new Error(`No tab with id: ${tabId}.`);
      const tab = tabOf(tabId);
      if (tab.groupId === NO_GROUP) return;
      tabs.state.set(tabId, { ...tab, groupId: NO_GROUP });
      leaveGroup(tabId, tab.groupId);
    },

    // The two filters that the extension uses: `groupId` (group.ts), or `windowType` with
    // `pinned` (the list of tab_add, #263). The second gives the tabs of `state` window by
    // window, in the order of the window list and then of `state`, as Chrome gives the order
    // of the windows and of the strip (from general knowledge).
    async query(info: { groupId?: number; windowType?: string; pinned?: boolean }) {
      await flush(1);
      tabFailures.check("query");
      const { groupId, ...strip } = info;
      if (groupId !== undefined) {
        assert.deepEqual(strip, {});
        return tabsIn(groupId).map((id) => ({ id, ...tabOf(id) }));
      }
      assert.deepEqual(Object.keys(strip).toSorted(), ["pinned", "windowType"]);
      return windows.list
        .filter(({ type }) => type === strip.windowType)
        .flatMap(({ id: windowId }) =>
          [...tabs.state]
            .filter(([, tab]) => tab.windowId === windowId && (tab.pinned ?? false) === strip.pinned)
            .map(([id, tab]) => ({ id, ...tab, pinned: tab.pinned ?? false })),
        );
    },
  };

  const tabGroups = {
    TAB_GROUP_ID_NONE: NO_GROUP,
    groups: new Map<number, FakeGroup>(),
    updateCalls: [] as { groupId: number; properties: Partial<FakeGroup> }[],
    failNext: groupFailures.failNext,
    onRemoved: new FakeEvent(),
    onCreated: new FakeEvent(),
    onUpdated: new FakeEvent(),

    async get(groupId: number) {
      await flush(1);
      groupFailures.check("get");
      return { ...groupOf(groupId) };
    },

    async update(groupId: number, properties: Partial<FakeGroup>) {
      tabGroups.updateCalls.push({ groupId, properties });
      await flush(1);
      groupFailures.check("update");
      return { ...Object.assign(groupOf(groupId), properties) };
    },

    // Only the empty filter, the one that the extension uses.
    async query(queryInfo: object) {
      assert.deepEqual(queryInfo, {});
      await groupFailures.enter("query");
      return [...tabGroups.groups.values()].map((group) => ({ ...group }));
    },
  };

  type MoveOptions = {
    payload?: number; // The groupId of step 2: -1 in the source, or the group id.
    order?: "source" | "removed-last" | "no-removed";
  };

  // These helpers replay the event orders in Chromium's source (from source, not
  // tested live). The tab model changes first, because the source runs each order
  // in one task.
  const webNavigation = {
    onCreatedNavigationTarget: new FakeEvent(),
    onCommitted: new FakeEvent(),
    onErrorOccurred: new FakeEvent(),
  };

  const strip = {
    tabs,
    tabGroups,
    windows,
    webNavigation,
    closeWindow,
    closeTab,

    // A tab that a page of `from` opens, with the events of Chrome (I10): in a new
    // window of type popup for `popup`, else in the window of `from`, and in the group
    // `groupId` when Chrome put it there. onCreated carries `opener` as `openerTabId`, and
    // the navigation target names `source`, both `from` by default (the opener of a
    // target=_blank tab: spec 17.3, New tabs, the record of #202). `target: false` fires no
    // navigation target, as for a Cmd+T of the person. It gives the id of the new tab.
    openFrom(from: number, options: OpenOptions = {}) {
      const { url = POPUP_URL, popup = false, groupId = NO_GROUP, opener = from, source = from, target = true, targetFirst = false } = options;
      let { windowId } = tabOf(from);
      if (popup) {
        windowId = nextWindow++;
        windows.list.push({ id: windowId, type: "popup", focused: true });
        windows.lastFocused = windowId;
      }
      const { id } = addTab(windowId, url);
      tabs.state.set(id, { ...tabOf(id), groupId });
      if (target && targetFirst) strip.fireTarget(source, id, url);
      tabs.onCreated.fire({ id, ...tabOf(id), openerTabId: opener, active: true });
      if (target && !targetFirst) strip.fireTarget(source, id, url);
      return id;
    },

    // The navigation target alone, as Chrome fires it for a tab that a page opens.
    fireTarget(sourceTabId: number, tabId: number, url = POPUP_URL) {
      webNavigation.onCreatedNavigationTarget.fire({
        sourceTabId,
        sourceFrameId: 0,
        sourceProcessId: 1,
        tabId,
        url,
        timeStamp: Date.now(),
      });
    },

    // A commit of a document in a frame of the tab (webNavigation.onCommitted). frameId 0 is
    // the top frame. `qualifiers` is transitionQualifiers, as ["forward_back"] for a history
    // move.
    fireCommitted(
      tabId: number,
      { frameId = 0, qualifiers = [] as string[], url = POPUP_URL } = {},
    ) {
      webNavigation.onCommitted.fire({
        tabId,
        frameId,
        parentFrameId: frameId === 0 ? -1 : 0,
        processId: 1,
        url,
        transitionType: "link",
        transitionQualifiers: [...qualifiers],
        documentId: `doc-${tabId}-${frameId}`,
        timeStamp: Date.now(),
      });
    },

    // A load of the top frame that fails (webNavigation.onErrorOccurred). A block rule gives
    // net::ERR_BLOCKED_BY_CLIENT and leaves the blocked URL on the tab, with the host as its
    // title (the J5 record of #244), so the tab gets that URL here too.
    fireBlocked(tabId: number, url: string, { frameId = 0, error = "net::ERR_BLOCKED_BY_CLIENT" } = {}) {
      if (frameId === 0) tabs.state.set(tabId, { ...tabOf(tabId), url, title: new URL(url).hostname });
      webNavigation.onErrorOccurred.fire({
        tabId,
        frameId,
        parentFrameId: frameId === 0 ? -1 : 0,
        processId: 1,
        url,
        error,
        documentId: `doc-${tabId}-${frameId}`,
        timeStamp: Date.now(),
      });
    },

    // Chrome gives a discarded tab a new id and fires onReplaced(added, removed) (the
    // tab-replaced row of the M1 record: old_id_alive=no). The tab keeps its window, group,
    // URL, and title here, and whether Chrome keeps the group is not recorded. It fires no
    // onRemoved for the old id. chrome.debugger is not part of this, as for closeTab. It
    // gives the new id.
    discardTab(tabId: number) {
      const added = nextTab++;
      tabs.state.set(added, { ...tabOf(tabId) });
      tabs.state.delete(tabId);
      tabs.closed.add(tabId);
      tabs.onReplaced.fire(added, tabId);
      return added;
    },

    // The load of a tab ends. `url` differs from `pendingUrl` after a redirect.
    finishLoad(tabId: number, { url, title }: { url?: string; title?: string } = {}) {
      const { pendingUrl, ...tab } = tabOf(tabId);
      const done = {
        ...tab,
        status: "complete",
        url: url ?? pendingUrl ?? tab.url,
        title: title ?? tab.title,
      };
      tabs.state.set(tabId, done);
      tabs.onUpdated.fire(tabId, { status: "complete" }, { id: tabId, ...done });
    },

    // A whole group goes to another window and keeps its id. "removed-last" waits
    // for the listeners, so a handler sees the old id before it is forgotten.
    async moveGroup(groupId: number, windowId: number, options: MoveOptions = {}) {
      const { payload = NO_GROUP, order = "source" } = options;
      const group = groupOf(groupId);
      const leaving = { ...group };
      const moved = tabsIn(groupId);
      group.windowId = windowId;
      for (const tabId of moved) tabs.state.set(tabId, { ...tabOf(tabId), groupId, windowId });

      if (order === "source") tabGroups.onRemoved.fire(leaving);
      for (const tabId of moved) {
        tabs.onUpdated.fire(tabId, { groupId: payload });
        tabs.onDetached.fire(tabId, { oldWindowId: leaving.windowId });
      }
      for (const tabId of moved) {
        tabs.onAttached.fire(tabId, { newWindowId: windowId });
        tabs.onUpdated.fire(tabId, { groupId });
      }
      if (order === "removed-last") {
        await flush();
        tabGroups.onRemoved.fire(leaving);
      }
      tabGroups.onCreated.fire({ ...group });
      tabGroups.onUpdated.fire({ ...group });
    },

    // One tab leaves a group whose other tabs stay. A one-tab group moves whole.
    pullTab(tabId: number, windowId = tabOf(tabId).windowId + 1) {
      const { groupId, windowId: oldWindowId } = tabOf(tabId);
      assert.ok(tabsIn(groupId).length > 1, "a one-tab group moves whole: use moveGroup");
      tabs.state.set(tabId, { ...tabOf(tabId), groupId: NO_GROUP, windowId });
      tabs.onUpdated.fire(tabId, { groupId: NO_GROUP });
      tabs.onDetached.fire(tabId, { oldWindowId });
      tabs.onAttached.fire(tabId, { newWindowId: windowId });
    },
  };
  return strip;
}

type BadgeOp = "setBadgeText" | "setTitle" | "setBadgeBackgroundColor" | "setBadgeTextColor";
type MenuItem = { title: string; contexts: string[] };

export const STOP_COMMAND = "stop-agent";
export const STOP_KEY = "⌃⇧S";

// The site keys that the M1, M2.1, and #249 tests act and read on (#252): the loopback pages,
// the frame host of ax_trees.ts, and the hosts of the pages of the tests that are not loopback.
// bootWorker stores them in site_always (storeSites).
export const TEST_SITES = ["127.0.0.1:8765", "localhost:8765", "localhost:8766", "a.example", "entry.example", "example.com"];

type FakeChromeOptions = {
  storage?: { local?: Record<string, unknown>; session?: Record<string, unknown> };
  hostMissing?: string; // connectNative gives a port that then closes with this text.
  connectThrows?: string;
  panelRejects?: boolean;
};

export type FakeChrome = ReturnType<typeof fakeChrome>;

export function fakeChrome(options: FakeChromeOptions = {}) {
  let listenersAtFirstStorage: Record<string, number> | null = null;
  const noteStorage = () => {
    listenersAtFirstStorage ??= {
      onInstalled: chrome.runtime.onInstalled.listeners.length,
      onStartup: chrome.runtime.onStartup.listeners.length,
      onAlarm: chrome.alarms.onAlarm.listeners.length,
      onDetach: chrome.debugger.onDetach.listeners.length,
      onEvent: chrome.debugger.onEvent.listeners.length,
      tabsOnRemoved: chrome.tabs.onRemoved.listeners.length,
      tabsOnUpdated: chrome.tabs.onUpdated.listeners.length,
      tabsOnCreated: chrome.tabs.onCreated.listeners.length,
      tabsOnReplaced: chrome.tabs.onReplaced.listeners.length,
      navigationTarget: chrome.webNavigation.onCreatedNavigationTarget.listeners.length,
      navigationCommitted: chrome.webNavigation.onCommitted.listeners.length,
      navigationError: chrome.webNavigation.onErrorOccurred.listeners.length,
      groupOnRemoved: chrome.tabGroups.onRemoved.listeners.length,
      storageOnChanged: chrome.storage.session.onChanged.listeners.length,
      windowsOnRemoved: chrome.windows.onRemoved.listeners.length,
      onConnect: chrome.runtime.onConnect.listeners.length,
      onMessage: chrome.runtime.onMessage.listeners.length,
      menuOnClicked: chrome.contextMenus.onClicked.listeners.length,
      onCommand: chrome.commands.onCommand.listeners.length,
      downloadsOnCreated: chrome.downloads.onCreated.listeners.length,
      downloadsOnChanged: chrome.downloads.onChanged.listeners.length,
    };
  };

  const contextFailures = callFailures<"getContexts">();

  const chrome = {
    ports: [] as FakePort[],
    pagePorts: [] as RuntimePort[], // The page end of each runtime.connect port.
    panels: new Set<number>(), // The windows with an open side panel.
    connects: [] as string[], // The host name of each connectNative call.
    badFrames: [] as unknown[],
    listenersAtFirstStorage: () => listenersAtFirstStorage,
    // "Allow access to file URLs" of the extension (#496), on as for an unpacked copy.
    extension: {
      fileAccess: true, // A test sets false for a copy with the switch off.
      async isAllowedFileSchemeAccess() {
        return chrome.extension.fileAccess;
      },
    },
    runtime: {
      lastError: undefined as { message: string } | undefined,
      onInstalled: new FakeEvent(),
      onStartup: new FakeEvent(),
      onConnect: new FakeEvent(),
      onMessage: new FakeEvent(),
      failNext: contextFailures.failNext,
      getManifest: () => MANIFEST,
      getURL: (path: string) => `${EXTENSION_ORIGIN}/${path}`,

      // A side-panel context has windowId -1 (Chromium's GetSidePanelContext test).
      async getContexts(filter: { contextTypes?: string[] }) {
        assert.deepEqual(filter, { contextTypes: ["SIDE_PANEL"] });
        await contextFailures.enter("getContexts");
        return [...chrome.panels].map(() => ({
          contextType: "SIDE_PANEL",
          windowId: -1,
          tabId: -1,
        }));
      },

      connect({ name }: { name: string }) {
        const windowId = chrome.windows.current;
        const page = new RuntimePort(chrome, name, windowId);
        const worker = new RuntimePort(chrome, name, windowId);
        page.peer = worker;
        worker.peer = page;
        chrome.pagePorts.push(page);
        setImmediate(() => {
          if (page.closed) return;
          if (chrome.runtime.onConnect.listeners.length === 0) page.close(NO_RECEIVER);
          else chrome.runtime.onConnect.fire(worker);
        });
        return page;
      },

      // The read message of the worker goes to the offscreen document only: Chrome does not
      // give a message to its sender. Each other message goes to the worker.
      async sendMessage(message: unknown) {
        const copy = structuredClone(message);
        await flush(1);
        if (isOffscreenRead(copy)) return chrome.offscreen.read();
        if (chrome.runtime.onMessage.listeners.length === 0) throw new Error(NO_RECEIVER);
        chrome.runtime.onMessage.fire(copy, {}, () => {});
      },

      connectNative(name: string) {
        chrome.connects.push(name);
        if (options.connectThrows !== undefined) throw new Error(options.connectThrows);
        const port = new FakePort(chrome);
        chrome.ports.push(port);
        const missing = options.hostMissing;
        if (missing !== undefined) setImmediate(() => port.close(missing));
        return port;
      },
    },
    offscreen: fakeOffscreen(),
    storage: {
      local: new FakeArea(options.storage?.local, noteStorage),
      session: new FakeArea(options.storage?.session, noteStorage),
    },
    alarms: {
      created: [] as { name: string; info: unknown }[],
      onAlarm: new FakeEvent(),
      create(name: string, info: unknown) {
        chrome.alarms.created.push({ name, info });
        return Promise.resolve();
      },
    },
    debugger: fakeDebugger(),
    ...fakeTabStrip((windowId) => chrome.closePanel(windowId)),

    // The page goes, so the worker end hears of it and the page end hears nothing.
    closePanel(windowId: number) {
      chrome.panels.delete(windowId);
      for (const port of chrome.pagePorts) {
        if (port.windowId === windowId) port.disconnect();
      }
    },

    // A stopped worker gets no onDisconnect, and an open page does.
    dropPagePorts() {
      for (const port of chrome.pagePorts.splice(0)) {
        port.peer.closed = true;
        if (!port.closed) port.close();
      }
    },

    // The manifest's action is empty, so Chrome's tooltip is the extension name. The
    // badge colors are null until the first set.
    action: {
      text: "",
      title: EXTENSION_NAME,
      background: null as unknown,
      textColor: null as unknown,
      log: [] as { op: BadgeOp; text?: string; title?: string; color?: unknown; tabId?: number }[],
      async setBadgeBackgroundColor(details: { color: unknown; tabId?: number }) {
        chrome.action.log.push({ op: "setBadgeBackgroundColor", ...details });
        await flush(1);
        chrome.action.background = details.color;
      },
      async setBadgeTextColor(details: { color: unknown; tabId?: number }) {
        chrome.action.log.push({ op: "setBadgeTextColor", ...details });
        await flush(1);
        chrome.action.textColor = details.color;
      },
      async setBadgeText(details: { text: string; tabId?: number }) {
        chrome.action.log.push({ op: "setBadgeText", ...details });
        await flush(1);
        chrome.action.text = details.text;
      },
      async setTitle(details: { title: string; tabId?: number }) {
        chrome.action.log.push({ op: "setTitle", ...details });
        await flush(1);
        chrome.action.title = details.title;
      },
    },
    sidePanel: {
      behaviors: [] as unknown[],
      setPanelBehavior(behavior: unknown) {
        chrome.sidePanel.behaviors.push(behavior);
        if (options.panelRejects) return Promise.reject(new Error("panel failed"));
        return Promise.resolve();
      },
    },
    // The items are on the fake chrome, so they outlive a restart of the worker, as in
    // Chrome. A second create of one id fails in its callback through lastError (the
    // text is from general knowledge).
    contextMenus: {
      items: new Map<string, MenuItem>(),
      log: [] as ("removeAll" | "create" | "update")[],
      onClicked: new FakeEvent(),
      async removeAll() {
        chrome.contextMenus.log.push("removeAll");
        await flush(1);
        chrome.contextMenus.items.clear();
      },
      create({ id, ...item }: MenuItem & { id: string }, callback?: () => void) {
        chrome.contextMenus.log.push("create");
        setImmediate(() => {
          const duplicate = chrome.contextMenus.items.has(id);
          if (!duplicate) chrome.contextMenus.items.set(id, structuredClone(item));
          const message = `Cannot create item with duplicate id ${id}`;
          chrome.runtime.lastError = duplicate ? { message } : undefined;
          callback?.();
          chrome.runtime.lastError = undefined;
        });
        return id;
      },
      async update(id: string, properties: Partial<MenuItem>) {
        chrome.contextMenus.log.push("update");
        await flush(1);
        const item = chrome.contextMenus.items.get(id);
        if (item === undefined) throw new Error(`Cannot find menu item with id ${id}`);
        Object.assign(item, properties);
      },
      // A press of an item in the menu of the toolbar button.
      click(menuItemId = STOP_COMMAND) {
        chrome.contextMenus.onClicked.fire({ menuItemId, editable: false });
      },
    },
    // The commands of the manifest with the shortcut that Chrome gave them (I11 of spec
    // 17.3: ⌃⇧S). An empty shortcut is a command with no key (UC40).
    commands: {
      list: [{ name: STOP_COMMAND, description: "Stop agent", shortcut: STOP_KEY }],
      failGets: 0,
      onCommand: new FakeEvent(),
      async getAll() {
        await flush(1);
        if (chrome.commands.failGets > 0) {
          chrome.commands.failGets--;
          throw new Error("commands read failed");
        }
        return structuredClone(chrome.commands.list);
      },
      // The person presses the shortcut.
      press(command = STOP_COMMAND) {
        chrome.commands.onCommand.fire(command, { id: 1 });
      },
    },
    // The session rules of the block lists (#253; D45). They are on the fake chrome, so they
    // outlive a restart of the worker, as session rules outlive a worker stop in Chrome. An
    // update changes all rules or none (the docs of updateSessionRules), and it fails on a
    // taken id, on too many rules, on an empty tabIds or requestDomains, and on a character
    // that is not ASCII in a domain or a filter ("The entries must consist of only ascii
    // characters"). A test makes the next updates fail with failUpdates.
    declarativeNetRequest: {
      MAX_NUMBER_OF_SESSION_RULES: 5000,
      rules: [] as any[],
      updates: [] as { removeRuleIds: number[]; addRules: any[] }[],
      failUpdates: 0,
      async getSessionRules() {
        await flush(1);
        return structuredClone(chrome.declarativeNetRequest.rules);
      },
      async updateSessionRules({ removeRuleIds = [], addRules = [] }: { removeRuleIds?: number[]; addRules?: any[] }) {
        const dnr = chrome.declarativeNetRequest;
        dnr.updates.push(structuredClone({ removeRuleIds, addRules }));
        await flush(1);
        if (dnr.failUpdates > 0) {
          dnr.failUpdates--;
          throw new Error("updateSessionRules failed");
        }
        const next = [...dnr.rules.filter(({ id }) => !removeRuleIds.includes(id)), ...structuredClone(addRules)];
        const ids = next.map(({ id }) => id);
        if (new Set(ids).size !== ids.length) throw new Error("Rule with a duplicate id.");
        if (next.length > dnr.MAX_NUMBER_OF_SESSION_RULES) throw new Error("Too many session rules.");
        for (const { condition } of addRules) {
          for (const key of ["tabIds", "requestDomains", "resourceTypes"]) {
            if (key in condition && condition[key].length === 0) throw new Error(`${key} is empty.`);
          }
          const texts = [...(condition.requestDomains ?? []), condition.urlFilter ?? ""];
          if (texts.some((text: string) => /[^\x00-\x7f]/.test(text))) {
            throw new Error("The entries must consist of only ascii characters.");
          }
        }
        dnr.rules = next;
      },
    },
    // The notifications of a handover (#254; D65). getAll gives the ids only, each with the
    // value true, as Chrome does (R3; notifications.getAll in @types/chrome), so it has no
    // title. `created` keeps the options of each create call, and a test reads the title
    // there. The person can dismiss one (`dismiss`). They outlive a restart of the worker,
    // as in Chrome.
    downloads: fakeDownloads(),
    notifications: {
      shown: new Set<string>(),
      created: [] as { id: string; options: any }[],
      async create(id: string, options: object) {
        chrome.notifications.created.push({ id, options: structuredClone(options) });
        await flush(1);
        chrome.notifications.shown.add(id);
        return id;
      },
      async clear(id: string) {
        await flush(1);
        return chrome.notifications.shown.delete(id);
      },
      async getAll() {
        await flush(1);
        return Object.fromEntries([...chrome.notifications.shown].map((id) => [id, true]));
      },
      dismiss(id: string) {
        chrome.notifications.shown.delete(id);
      },
    },
  };
  return chrome;
}

export type Modules = {
  blockRules: any;
  captcha: any;
  categories: any;
  cdp: any;
  clipboardRead: any; // clipboard_read.js (#416)
  dialog: any;
  dispatch: any;
  downloads: any;
  grants: any;
  group: any;
  groupLost: any;
  handover: any;
  input: any;
  keys: any;
  lists: any;
  native: any;
  network: any; // network.js (#414)
  permStore: any;
  pipeline: any;
  protect: any; // checks/protected.js
  promptRouter: any;
  prompts: any;
  quiet: any;
  recording: any; // recording.js (#415)
  replace: any;
  ring: any;
  rules: any;
  secrets: any; // secrets.js (#259)
  site: any;
  stop: any;
  store: any;
  tabMode: any; // tab_mode.js
  tabSafety: any;
  tabState: any;
  target: any;
  tree: any;
};

export type Env = {
  t: TestContext;
  chrome: FakeChrome;
  mods: Modules;
  clock: boolean; // Date is on the fake clock.
  readonly port: FakePort; // The newest port.
};

type BootOptions = {
  chrome?: FakeChrome;
  before?: (mods: Modules) => void | Promise<void>; // Runs before worker.js evaluates.
  after?: (mods: Modules) => void | Promise<void>; // Runs next, and can replace a real tool.
  settle?: boolean; // False returns before the worker's first async work is done.
  clock?: boolean; // Mock Date as well, from 0.
  // The saved site answers (#252): site_always and site_session. With none, site_always holds
  // the sites of the M1 and M2.1 tests.
  sites?: Sites;
};

export type Sites = { always?: string[]; session?: string[] };

// The sites of the M1 and M2.1 tests have an "Always allow" answer, so these tests keep their
// results (#252). A test of the site permission passes its own lists, and a page test with no
// worker starts with none.
function storeSites(chrome: FakeChrome, sites: Sites | undefined) {
  const { local, session } = chrome.storage;
  if (sites === undefined) {
    local.data.site_always ??= [...TEST_SITES];
    return;
  }
  local.data.site_always = [...(sites.always ?? [])];
  if (sites.session !== undefined) session.data.site_session = [...sites.session];
}

// flush lets the store chain and the fake storage finish. Each storage call takes
// one pass of the loop.
export async function flush(passes = 64) {
  for (let i = 0; i < passes; i++) await new Promise((resolve) => setImmediate(resolve));
}

let generation = 0;

async function startGeneration(env: Env, { before, after, settle = true }: BootOptions = {}) {
  const gen = ++generation;
  const load = (name: string) => import(`${DIST_URL}${name}.js?gen=${gen}`);
  const names = ["block_rules", "captcha", "categories", "cdp", "clipboard_read", "dialog", "dispatch", "downloads", "grants", "group", "group_lost", "handover", "input", "keys", "lists", "native", "network", "perm_store", "checks/pipeline", "checks/protected", "prompt_router", "prompts", "quiet", "recording", "replace", "ring", "rules", "secrets", "checks/site", "stop", "store", "tab_mode", "tab_safety", "tab_state", "target", "tree"];
  const [blockRules, captcha, categories, cdp, clipboardRead, dialog, dispatch, downloads, grants, group, groupLost, handover, input, keys, lists, native, network, permStore, pipeline, protect, promptRouter, prompts, quiet, recording, replace, ring, rules, secrets, site, stop, store, tabMode, tabSafety, tabState, target, tree] = await Promise.all(names.map(load));
  env.mods = { blockRules, captcha, categories, cdp, clipboardRead, dialog, dispatch, downloads, grants, group, groupLost, handover, input, keys, lists, native, network, permStore, pipeline, protect, promptRouter, prompts, quiet, recording, replace, ring, rules, secrets, site, stop, store, tabMode, tabSafety, tabState, target, tree };
  await before?.(env.mods);
  await load("worker");
  await after?.(env.mods);
  if (settle) await flush();
}

// The digest of crypto.subtle ends on a thread of its own. On a loaded machine that takes more
// passes of the loop than a flush runs, so a response that waits for the hash of its call was
// not out yet (#310, #313, #319). This one has the same bytes and ends in the turn of its call.
async function digestInTurn(algorithm: string, data: Uint8Array): Promise<ArrayBuffer> {
  assert.equal(algorithm, "SHA-256", "the one digest of the source (callHash)");
  return new Uint8Array(createHash("sha256").update(data).digest()).buffer;
}

// bootWorker starts a fresh worker with mock setTimeout. After the test it fails
// on any posted frame that broke the schema and on any forbidden CDP method.
function installChrome(t: TestContext, chrome: FakeChrome, clock = false) {
  (globalThis as any).chrome = chrome;
  t.mock.timers.enable(clock ? CLOCK_APIS : TIMER_APIS);
  t.mock.method(console, "error", () => {}); // The source logs what these tests provoke.
  t.mock.method(crypto.subtle, "digest", digestInTurn);
}

export async function bootWorker(t: TestContext, options: BootOptions = {}): Promise<Env> {
  const chrome = options.chrome ?? fakeChrome();
  storeSites(chrome, options.sites);
  const clock = options.clock === true;
  installChrome(t, chrome, clock);
  t.after(async () => {
    await flush();
    assert.deepEqual(chrome.badFrames, []);
    assert.deepEqual(chrome.debugger.forbidden, []);
  });
  const env = {
    t,
    chrome,
    mods: null as unknown as Modules,
    clock,
    get port() {
      return chrome.ports.at(-1) as FakePort;
    },
  };
  await startGeneration(env, options);
  return env;
}

// restart stops the worker the way Chrome does. Ports close with no onDisconnect,
// pending timers die, and listeners go. Storage stays. An open page keeps its
// listeners and sees its port close, after the timer reset so that it can set a timer.
// `options` runs on the new generation, as `before` that registers a prompt kind.
export async function restart(env: Env, options: Pick<BootOptions, "before" | "after"> = {}) {
  await flush();
  for (const port of env.chrome.ports) port.closed = true;
  env.t.mock.timers.reset();
  env.t.mock.timers.enable(env.clock ? CLOCK_APIS : TIMER_APIS);
  for (const event of [
    env.chrome.runtime.onInstalled,
    env.chrome.runtime.onStartup,
    env.chrome.alarms.onAlarm,
    env.chrome.debugger.onDetach,
    env.chrome.debugger.onEvent,
    env.chrome.tabs.onRemoved,
    env.chrome.tabs.onUpdated,
    env.chrome.tabs.onCreated,
    env.chrome.tabs.onReplaced,
    env.chrome.webNavigation.onCreatedNavigationTarget,
    env.chrome.webNavigation.onCommitted,
    env.chrome.webNavigation.onErrorOccurred,
    env.chrome.tabGroups.onRemoved,
    env.chrome.storage.session.onChanged,
    env.chrome.windows.onRemoved,
    env.chrome.runtime.onConnect,
    env.chrome.runtime.onMessage,
    env.chrome.contextMenus.onClicked,
    env.chrome.commands.onCommand,
    env.chrome.downloads.onCreated,
    env.chrome.downloads.onChanged,
  ]) {
    event.dropWorkerListeners();
  }
  env.chrome.dropPagePorts();
  await startGeneration(env, options);
}

type PageEnv = Pick<Env, "chrome">;

// bootPage readies a page test with seeded storage and no worker, because a worker
// start clears tab_sets. `clock` puts Date on the fake clock too, from 0, for the press
// delay of a prompt (plan R8).
export function bootPage(t: TestContext, chrome: FakeChrome, clock = false): PageEnv {
  installChrome(t, chrome, clock);
  return { chrome };
}

// A page on the fake clock with seeded session storage, whose messages are recorded in
// `sent` and reach no worker.
export function recordedPage(t: TestContext, session: object = {}) {
  const env = bootPage(t, fakeChrome({ storage: { session } }), true);
  const sent: unknown[] = [];
  env.chrome.runtime.sendMessage = async (message: unknown) => void sent.push(message);
  return { ...env, sent };
}

// connectPanel stands in for an open panel page when a test needs only its presence.
export async function connectPanel(chrome: FakeChrome, windowId = FIRST_WINDOW) {
  chrome.panels.add(windowId);
  chrome.windows.current = windowId;
  const port = chrome.runtime.connect({ name: `lba-panel:${windowId}` });
  await flush();
  return port;
}

// A page gets its own module generation, as a page has its own globals. What it
// adds to storage.session.onChanged stays through a worker stop.
async function onPage<M>(chrome: FakeChrome, name: string, boot: (module: M) => unknown) {
  const { onChanged } = chrome.storage.session;
  const before = new Set(onChanged.listeners);
  await boot(await import(`${DIST_URL}${name}.js?gen=${++generation}`));
  await flush();
  for (const listener of onChanged.listeners) {
    if (!before.has(listener)) onChanged.keep.add(listener);
  }
}

export async function openPanel({ chrome }: PageEnv, windowId = FIRST_WINDOW) {
  chrome.panels.add(windowId);
  chrome.windows.current = windowId;
  const doc = new FakeDocument();
  await onPage<any>(chrome, "panel_view", ({ bootPanel }) => bootPanel(doc));
  return doc;
}

// panelWith opens the panel with no worker, on session storage seeded with session.
export async function panelWith(t: TestContext, session: object) {
  const env = bootPage(t, fakeChrome({ storage: { session } }));
  return { ...env, doc: await openPanel(env) };
}

// The block "Categories" with each category in the state ask (plan section 6, state U1; #262).
// It comes after the block "Sites" in every state.
export const ASK_CATEGORIES = [
  "Categories",
  "Financial services · asks before each action",
  "Allow",
  "Adult content · asks before each action",
  "Allow",
  "Pirated content · asks before each action",
  "Allow",
];

// The help of the block Page scripts in both states (plan 8.2).
const PAGE_SCRIPTS_HELP =
  "When this is on, a client with eval_js can run scripts in the pages of its tabs. It turns off at Stop and when Chrome quits.";

// The block Page scripts in state W1, off, and W2, on (plan 8.2; #406). It comes after the block
// Categories in every state.
export const PAGE_SCRIPTS_OFF = ["Page scripts", "Page scripts · off", "Turn on", PAGE_SCRIPTS_HELP];
export const PAGE_SCRIPTS_ON = ["Page scripts", "Page scripts · on", "Turn off", PAGE_SCRIPTS_HELP];

// The block "This browser" comes first in the status: B2 with a live client and no
// record, B5 with no live client (spec 17.3, Profile pick).
export const B2 = ["This browser", "Profile", "not recorded", "Pick a profile"];
export const B5 = [
  "This browser",
  "Profile",
  "not recorded",
  "Start an MCP client, then pick again.",
  "Pick a profile",
];

export async function openPromptPage({ chrome }: PageEnv) {
  const page = { doc: new FakeDocument(), closes: 0 };
  const close = () => void page.closes++;
  await onPage<any>(chrome, "prompt_view", ({ bootPromptWindow }) => {
    return bootPromptWindow(page.doc, close);
  });
  return page;
}

// An entry file takes its page from the globals, as it does in Chrome. The window is a
// FakePopup, because the prompt entry fits its window (#332).
export async function openEntry(t: TestContext, { chrome }: PageEnv, name: "panel" | "prompt") {
  const page = { doc: new FakeDocument(), closes: 0, popup: new FakePopup() };
  const globals = globalThis as any;
  globals.document = page.doc;
  globals.window = Object.assign(page.popup, { close: () => void page.closes++ });
  t.after(() => {
    delete globals.document;
    delete globals.window;
  });
  await onPage(chrome, name, () => {});
  return page;
}

// A page test passes `{ t }`, because its env has no `t`.
export async function tick({ t }: Pick<Env, "t">, ms: number) {
  t.mock.timers.tick(ms);
  await flush();
}

// The quiet wait that ends the load of a navigate and of a tab_open with a url (#257; spec
// 17.4, Hand over and CAPTCHA, item 6): on a tree that does not change, two reads, one pause
// apart.
export const QUIET_PAUSE_MS = 300;
export const LOAD_READS = ["Accessibility.getFullAXTree", "Accessibility.getFullAXTree"];

// The load ends, and then that quiet wait.
export async function finishQuiet(env: Env, tabId: number, page?: { url?: string; title?: string }) {
  env.chrome.finishLoad(tabId, page);
  await flush();
  await tick(env, QUIET_PAUSE_MS);
}

export async function fireAlarm(env: Env, name = "lba-reconnect") {
  env.chrome.alarms.onAlarm.fire({ name });
  await flush();
}

// What the source passed to console.error. bootWorker mocks it.
export function errorsLogged() {
  return (console.error as any).mock.calls.map((entry: any) => entry.arguments[0]);
}

// holdFirst makes the first call of a method after `skip` calls wait for the returned gate.
export function holdFirst(target: any, method: string, skip = 0) {
  const gate = Promise.withResolvers<void>();
  const real = target[method];
  let calls = 0;
  target[method] = async (...args: unknown[]) => {
    if (calls++ === skip) await gate.promise;
    return real(...args);
  };
  return gate;
}

// A Page.enable that waits for `resolve`, as Chrome's while a dialog that it does not
// report is open (spec 17.3, the I2 record).
export function holdEnable(chrome: FakeChrome) {
  const held = Promise.withResolvers<void>();
  chrome.debugger.results.set("Page.enable", () => held.promise);
  return held;
}

export function stubNavigator(t: TestContext, userAgentData: unknown) {
  const original = Object.getOwnPropertyDescriptor(globalThis, "navigator");
  Object.defineProperty(globalThis, "navigator", {
    value: { userAgentData },
    configurable: true,
  });
  t.after(() => {
    if (original) Object.defineProperty(globalThis, "navigator", original);
  });
}

export function request(id: string, tool: string, args: object = {}, extra: object = {}) {
  return { ...readFixture("request_act.json"), id, client: CLIENT, tool, args, ...extra };
}

export function ping(id: string, extra: object = {}) {
  return { ...readFixture("control_ping.json"), id, client: CLIENT, ...extra };
}

export function innerStatus(id: string, extra: object = {}) {
  return { ...readFixture("request_inner_browser_status.json"), id, client: CLIENT, ...extra };
}

export function daemonHello(extra: object = {}) {
  return { ...readFixture("event_hello_daemon.json"), client: CLIENT, ...extra };
}

export const BROWSER = "browser-1";
export const BIND_ARGS = {
  browser_id: BROWSER,
  label: "Work",
  profile_directory: "Profile 1",
  client_name: "hermes",
  client_path: "/bin/hermes",
};
export const WAITER = { client: CLIENT, client_name: "hermes", client_path: "/bin/hermes" };

// A stored bind record (spec 17.4, Storage: the kind bind with the key bind:<browser_id>).
export function bindRecord(fields: object = {}, browser_id = BROWSER) {
  return {
    id: `prompt-${browser_id}`,
    kind: "bind",
    key: `bind:${browser_id}`,
    opened_at: 0,
    rules: [],
    source: "builtin",
    show: { label: BIND_ARGS.label, profile_directory: BIND_ARGS.profile_directory },
    waiters: [WAITER],
    surface: "window",
    ...fields,
  };
}

// The prompts key with one record under its key.
export function promptsOf(...records: { key: string }[]) {
  return Object.fromEntries(records.map((record) => [record.key, record]));
}

// The page message of a press (spec 17.4, Prompt page, item 3).
export function answerMessage(id: string, answer: "allow" | "decline", extra: object = {}) {
  return { type: "prompt_answer", id, answer, ...extra };
}

// The press delay of a prompt (plan R8), for a test on the fake clock.
export const PRESS_DELAY_MS = 500;

export function bindPrompt(id: string, client = CLIENT, args: object = {}) {
  const frame = readFixture("control_bind_prompt.json");
  return { ...frame, id, client, args: { ...BIND_ARGS, ...args } };
}

export const bindResults = (port: FakePort) =>
  port.posted.filter((frame) => frame.name === "bind_result");

export const bindPicks = (port: FakePort) =>
  port.posted.filter((frame) => frame.name === "bind_pick");

// bootPicker boots the worker with a stored browser_id, so a bind_pick carries BROWSER.
export function bootPicker(t: TestContext): Promise<Env> {
  return bootWorker(t, { chrome: fakeChrome({ storage: { local: { browser_id: BROWSER } } }) });
}

export function bindResult(answer: string, browser_id = BROWSER, profile_directory = BIND_ARGS.profile_directory) {
  return { v: PROTOCOL_VERSION, type: "event", name: "bind_result", browser_id, profile_directory, answer };
}

export function clientGone(client = CLIENT) {
  return { ...readFixture("event_client_gone.json"), client };
}

export function commands(chrome: FakeChrome) {
  return chrome.debugger.logged("sendCommand").map((entry) => entry.method);
}

export function responses(port: FakePort) {
  return port.posted.filter((frame) => frame.type === "response");
}

// responseTo returns the one response to id. A second one fails, because every
// request and control gets exactly one.
export function responseTo(port: FakePort, id: string) {
  const found = responses(port).filter((frame) => frame.id === id);
  assert.equal(found.length, 1, `want one response to ${id}, got ${found.length}`);
  return found[0];
}

export function answered(env: Env, id: string) {
  return responses(env.port).some((frame) => frame.id === id);
}

// What went out after `from` in the debugger log: the method of a command, or the op.
export function stepsAfter(env: Env, from: number) {
  return env.chrome.debugger.log.slice(from).map((entry) => (entry.op === "sendCommand" ? entry.method : entry.op));
}

// A port is closed: pass the 1-second retry, and the new port has no response.
export async function retryHasNoResponse(env: Env) {
  const before = env.chrome.ports.length;
  await tick(env, env.mods.native.RETRY_DELAY_MS);
  assert.equal(env.chrome.ports.length, before + 1);
  assert.deepEqual(responses(env.port), []);
}

export function tabSets(env: Env) {
  return env.chrome.storage.session.data.tab_sets ?? {};
}

// The fixed text of a chrome.tabs or chrome.debugger failure with no mapped row.
export function refused(what: string) {
  return { code: "cdp_error", message: `Chrome refused ${what}.`, fix: RETRY_FIX, source: "builtin" };
}

export function hellos(port: FakePort) {
  return port.posted.filter((frame) => frame.type === "event" && frame.name === "hello");
}

export function groupLostEvents(port: FakePort) {
  return port.posted.filter((frame) => frame.type === "event" && frame.name === "group_lost");
}

// The events of one name on a port, as captcha_detected and user_done (#257).
export function eventsNamed(port: FakePort, name: string) {
  return port.posted.filter((frame) => frame.type === "event" && frame.name === name);
}

export function groupLost(tab_ids: number[], client = CLIENT) {
  return { v: PROTOCOL_VERSION, type: "event", name: "group_lost", client, tab_ids };
}

// The removals end first, so that the window of the batch runs from them.
export async function lostAfterBatch(env: Env) {
  await flush();
  await tick(env, LOST_BATCH_MS);
  return groupLostEvents(env.port);
}

export async function sayHello(env: Env, client_name: string, client = CLIENT) {
  env.port.deliver(daemonHello({ client, client_name }));
  await flush();
}

// A daemon hello with the typed lists of the policy files (#253; spec 17.4, Policy files and
// block lists). It replaces the lists of the client.
export async function sayLists(env: Env, lists: object, client = CLIENT, client_name = "hermes") {
  env.port.deliver(daemonHello({ client, client_name, lists }));
  await flush();
}

export async function openBlank(env: Env, id: string, client = CLIENT): Promise<number> {
  env.port.deliver(request(id, "tab_open", {}, { client }));
  await flush();
  return responseTo(env.port, id).result.tab_id;
}

export function listenerCounts({ chrome }: Env) {
  return [chrome.tabs.onUpdated.listeners.length, chrome.tabs.onRemoved.listeners.length];
}
