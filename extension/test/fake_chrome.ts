// A fake of the Chrome APIs that the worker uses, and a way to start the built
// worker on it. The name has no .test suffix, so the test glob skips this file.
//
// A worker restart is a new module generation: `dist/worker.js?gen=N`. The resolve
// hook below copies `?gen=N` to the imports of that file, so a restart evaluates
// the whole graph again while the fake storage stays. That is what Chrome does.

import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { join } from "node:path";
import type { TestContext } from "node:test";
import { pathToFileURL } from "node:url";
import { EXT_DIR, FIXTURES_DIR, fixtureRule, loadValidators, readJson } from "./support.ts";

export const CLIENT = "4242";
export const NOT_FOUND = "Specified native messaging host not found.";

const DIST_URL = `${pathToFileURL(join(EXT_DIR, "dist")).href}/`;
const MANIFEST = readJson(join(EXT_DIR, "manifest.json"));
const TIMER_APIS = { apis: ["setTimeout"] } as const;

// The methods that no P0 tool may send (spec 18.1). bootWorker fails on one.
export const FORBIDDEN_METHODS = ["Runtime.enable", "Page.enable", "DOMSnapshot.disable"];

export const DETACHED_TEXT = "Detached while handling command.";

export function notAttachedText(tabId: number) {
  return `Debugger is not attached to the tab with id: ${tabId}.`;
}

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

export class FakeEvent {
  listeners: ((...args: any[]) => void)[] = [];

  addListener(listener: (...args: any[]) => void) {
    this.listeners.push(listener);
  }

  fire(...args: unknown[]) {
    for (const listener of [...this.listeners]) listener(...args);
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

// Reads and writes yield through a real setImmediate and clone their values, so an
// unchained read-modify-write really loses a write.
class FakeArea {
  data: Record<string, any>;
  writes = 0;
  failGets = 0;
  failSets = 0;
  gate: Promise<void> | null = null;
  onUse: () => void;

  constructor(data: Record<string, unknown> | undefined, onUse: () => void) {
    this.data = structuredClone(data ?? {});
    this.onUse = onUse;
  }

  async #turn() {
    this.onUse();
    await flush(1);
    await this.gate;
  }

  async get(keys: string | string[]) {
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
    Object.assign(this.data, structuredClone(items));
    this.writes++;
  }

  async remove(keys: string | string[]) {
    await this.#turn();
    for (const key of typeof keys === "string" ? [keys] : keys) delete this.data[key];
  }
}

type DebuggerOp = "attach" | "detach" | "sendCommand" | "getTargets";

// chrome.debugger rejects with a plain string or with the protocol error as JSON.
function chromeFailure(text: string, form: "plain" | "json") {
  return new Error(form === "json" ? JSON.stringify({ code: -32000, message: text }) : text);
}

// Every call takes one real turn of the loop, as a call into Chrome does. The
// sessions are on the fake chrome, so they outlive a restart of the worker.
function fakeDebugger() {
  const failures: Record<DebuggerOp, Error[]> = {
    attach: [],
    detach: [],
    sendCommand: [],
    getTargets: [],
  };
  const inFlight: { tabId: number; resolve: () => void; reject: (e: Error) => void }[] = [];

  const enter = async (op: DebuggerOp) => {
    await flush(1);
    const failure = failures[op].shift();
    if (failure !== undefined) throw failure;
  };

  const debug = {
    attached: new Set<number>(),
    log: [] as { op: DebuggerOp; tabId?: number; version?: string; method?: string; params?: any }[],
    forbidden: [] as string[],
    results: new Map<string, unknown>(),
    extraTargets: [] as { attached: boolean; tabId?: number }[],
    attachGate: null as Promise<void> | null,
    holdCommands: false,
    ownDetachFires: false, // Chromium's source says false. Tests run true as well.
    onDetach: new FakeEvent(),

    failNext(op: DebuggerOp, text: string, form: "plain" | "json" = "plain") {
      failures[op].push(chromeFailure(text, form));
    },

    logged(op: DebuggerOp) {
      return debug.log.filter((entry) => entry.op === op);
    },

    async attach({ tabId }: { tabId: number }, version: string) {
      debug.log.push({ op: "attach", tabId, version });
      await debug.attachGate;
      await enter("attach");
      if (debug.attached.has(tabId)) {
        throw new Error(`Another debugger is already attached to the tab with id: ${tabId}.`);
      }
      debug.attached.add(tabId);
    },

    async detach({ tabId }: { tabId: number }) {
      debug.log.push({ op: "detach", tabId });
      await enter("detach");
      if (!debug.attached.delete(tabId)) throw new Error(notAttachedText(tabId));
      if (debug.ownDetachFires) debug.onDetach.fire({ tabId }, "target_closed");
    },

    async sendCommand({ tabId }: { tabId: number }, method: string, params?: object) {
      debug.log.push({ op: "sendCommand", tabId, method, params });
      if (FORBIDDEN_METHODS.includes(method)) debug.forbidden.push(method);
      if (debug.holdCommands) {
        await new Promise<void>((resolve, reject) => inFlight.push({ tabId, resolve, reject }));
      }
      await enter("sendCommand");
      if (!debug.attached.has(tabId)) throw new Error(notAttachedText(tabId));
      return structuredClone(debug.results.get(method));
    },

    async getTargets() {
      debug.log.push({ op: "getTargets" });
      await enter("getTargets");
      const own = [...debug.attached].map((tabId) => ({ attached: true, tabId }));
      return [...own, ...debug.extraTargets];
    },

    releaseCommands() {
      debug.holdCommands = false;
      for (const { resolve } of inFlight.splice(0)) resolve();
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
    };
  };

  const chrome = {
    ports: [] as FakePort[],
    connects: [] as string[], // The host name of each connectNative call.
    badFrames: [] as unknown[],
    listenersAtFirstStorage: () => listenersAtFirstStorage,
    runtime: {
      lastError: undefined as { message: string } | undefined,
      onInstalled: new FakeEvent(),
      onStartup: new FakeEvent(),
      getManifest: () => MANIFEST,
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
    tabs: {
      closed: new Set<number>(),
      async get(tabId: number) {
        await flush(1);
        if (chrome.tabs.closed.has(tabId)) throw new Error(`No tab with id: ${tabId}.`);
        return { id: tabId };
      },
      async remove(tabId: number) {
        await flush(1);
        chrome.tabs.closed.add(tabId);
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
  };
  return chrome;
}

export type Modules = { cdp: any; dispatch: any; native: any; store: any };

export type Env = {
  t: TestContext;
  chrome: FakeChrome;
  mods: Modules;
  readonly port: FakePort; // The newest port.
};

type BootOptions = {
  chrome?: FakeChrome;
  before?: (mods: Modules) => void | Promise<void>; // Runs before worker.js evaluates.
  settle?: boolean; // False returns before the worker's first async work is done.
};

// flush lets the store chain and the fake storage finish. Each storage call takes
// one pass of the loop.
export async function flush(passes = 64) {
  for (let i = 0; i < passes; i++) await new Promise((resolve) => setImmediate(resolve));
}

let generation = 0;

async function startGeneration(env: Env, { before, settle = true }: BootOptions = {}) {
  const gen = ++generation;
  const load = (name: string) => import(`${DIST_URL}${name}.js?gen=${gen}`);
  const names = ["cdp", "dispatch", "native", "store"];
  const [cdp, dispatch, native, store] = await Promise.all(names.map(load));
  env.mods = { cdp, dispatch, native, store };
  await before?.(env.mods);
  await load("worker");
  if (settle) await flush();
}

// bootWorker starts a fresh worker with mock setTimeout. After the test it fails
// on any posted frame that broke the schema and on any forbidden CDP method.
export async function bootWorker(t: TestContext, options: BootOptions = {}): Promise<Env> {
  const chrome = options.chrome ?? fakeChrome();
  (globalThis as any).chrome = chrome;
  t.mock.timers.enable(TIMER_APIS);
  t.mock.method(console, "error", () => {}); // The source logs what these tests provoke.
  t.after(async () => {
    await flush();
    assert.deepEqual(chrome.badFrames, []);
    assert.deepEqual(chrome.debugger.forbidden, []);
  });
  const env = {
    t,
    chrome,
    mods: null as unknown as Modules,
    get port() {
      return chrome.ports.at(-1) as FakePort;
    },
  };
  await startGeneration(env, options);
  return env;
}

// restart stops the worker the way Chrome does. Ports close with no onDisconnect,
// pending timers die, and listeners go. Storage stays.
export async function restart(env: Env) {
  await flush();
  for (const port of env.chrome.ports) port.closed = true;
  env.t.mock.timers.reset();
  env.t.mock.timers.enable(TIMER_APIS);
  for (const event of [
    env.chrome.runtime.onInstalled,
    env.chrome.runtime.onStartup,
    env.chrome.alarms.onAlarm,
    env.chrome.debugger.onDetach,
  ]) {
    event.listeners = [];
  }
  await startGeneration(env);
}

export async function tick(env: Env, ms: number) {
  env.t.mock.timers.tick(ms);
  await flush();
}

export async function fireAlarm(env: Env, name = "lba-reconnect") {
  env.chrome.alarms.onAlarm.fire({ name });
  await flush();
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

export function clientGone(client = CLIENT) {
  return { ...readFixture("event_client_gone.json"), client };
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

export function hellos(port: FakePort) {
  return port.posted.filter((frame) => frame.type === "event" && frame.name === "hello");
}
