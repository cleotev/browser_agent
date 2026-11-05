// The one consumer table for frames from the host. The native port hands every
// frame here, and each request or control gets exactly one response.

import type {
  ControlName,
  Envelope,
  EventHelloDaemon,
  ProtocolError,
  ResponseError,
  ResponseOk,
} from "./proto.js";
import { PROTOCOL_VERSION } from "./proto.js";
import type { ClientUpdate } from "./store.js";
import { getTabs, markGone, upsertClient } from "./store.js";

export const CALL_LIMIT_MS = 30_000;

export type Send = (frame: Envelope) => boolean;

export interface ToolCall {
  id: string;
  client: string;
  tool: string;
  args: Record<string, unknown>;
  inner: boolean;
  // Handlers add each CDP command as they send it. A response with no list of
  // its own carries this one, so a throw or the time limit keeps what was sent.
  cdp: string[];
}

export interface ToolResult {
  result: Record<string, unknown>;
  cdp?: string[];
}

export type ToolHandler = (call: ToolCall) => Promise<ToolResult>;

export interface ControlCall {
  id: string;
  client: string;
  name: string;
  args: Record<string, unknown>;
}

export type ControlHandler = (call: ControlCall) => void | Promise<void>;
export type ClientGoneHook = (client: string) => void | Promise<void>;
export type ClientUpdateHook = (update: ClientUpdate) => void | Promise<void>;

export type CallEvent =
  | { phase: "start"; call: ToolCall }
  | { phase: "end"; call: ToolCall; response: ResponseOk | ResponseError };

export type CallObserver = (event: CallEvent) => void;

export class ToolError extends Error {
  error: ProtocolError;
  cdp?: string[];

  constructor(error: ProtocolError, cdp?: string[]) {
    super(error.message);
    this.error = error;
    this.cdp = cdp;
  }
}

type Answer = ToolResult | { error: ProtocolError; cdp?: string[] };

// One call in flight. `finish` answers once, and anything after that is dropped,
// because a handler that passed the limit cannot be cancelled.
interface Flight {
  finish(answer: Answer): void;
  finished(): boolean;
  limit: Promise<void>;
}

const tools = new Map<string, ToolHandler>();
const controls = new Map<string, ControlHandler>();
const goneHooks: ClientGoneHook[] = [];
const updateHooks: ClientUpdateHook[] = [];
const observers: CallObserver[] = [];

// A hello version belongs to a link, and the daemon sends hello on every link.
const helloVersions = new Map<string, number>();
const tabChains = new Map<number, Promise<void>>();
// Counts lost links, so a call queued on a lost link does not start.
let lostLinks = 0;

export function registerTool(name: string, handler: ToolHandler): void {
  tools.set(name, handler);
}

export function registerControl(name: Exclude<ControlName, "ping">, handler: ControlHandler): void {
  controls.set(name, handler);
}

export function onClientGone(hook: ClientGoneHook): void {
  goneHooks.push(hook);
}

export function onClientUpdate(hook: ClientUpdateHook): void {
  updateHooks.push(hook);
}

export function onCall(observer: CallObserver): void {
  observers.push(observer);
}

export function resetLink(): void {
  lostLinks++;
  helloVersions.clear();
}

export function mismatchError(daemon: number, extension: number): ProtocolError {
  const older = daemon > extension ? "the extension" : "lba";
  return {
    code: "protocol_mismatch",
    message: `daemon protocol ${daemon}, extension protocol ${extension}`,
    fix: `Rebuild ${older}, then restart the client.`,
    source: "builtin",
  };
}

export function unknownTabError(tab: unknown): ProtocolError {
  return {
    code: "unknown_tab",
    message: `tab ${JSON.stringify(tab)} is not in this client's agent tab set`,
    fix: "Call tab_open to get a new tab.",
    source: "builtin",
  };
}

function noHandlerError(kind: "tool" | "control", name: string, fix: string): ProtocolError {
  return {
    code: "cdp_error",
    message: `no handler for ${kind} ${JSON.stringify(name)}`,
    fix,
    source: "builtin",
  };
}

function timeoutError(kind: "tool" | "control", name: string): ProtocolError {
  return {
    code: "timeout",
    message: `${kind} ${name} did not finish in 30 seconds`,
    fix: "Call the tool again. If it times out again, tell the user.",
    source: "builtin",
  };
}

function thrownAnswer(thrown: unknown): Answer {
  if (thrown instanceof ToolError) return { error: thrown.error, cdp: thrown.cdp };
  const message = thrown instanceof Error ? thrown.message : String(thrown);
  return {
    error: {
      code: "cdp_error",
      message: message === "" ? "the handler failed with no message" : message,
      fix: "Call the tool again. If it fails again, tell the user.",
      source: "builtin",
    },
  };
}

function responseTo(id: string, client: string, answer: Answer): ResponseOk | ResponseError {
  const head = {
    v: PROTOCOL_VERSION,
    type: "response" as const,
    id,
    ...(client === "" ? {} : { client }),
  };
  const cdp = answer.cdp === undefined ? {} : { cdp: answer.cdp };
  return "error" in answer
    ? { ...head, ok: false, error: answer.error, ...cdp }
    : { ...head, ok: true, result: answer.result, ...cdp };
}

function withSentCdp(answer: Answer, call: ToolCall): Answer {
  if (answer.cdp !== undefined || call.cdp.length === 0) return answer;
  return { ...answer, cdp: [...call.cdp] };
}

function arm(respond: (answer: Answer) => void, timedOut: () => Answer): Flight {
  let done = false;
  let timer: ReturnType<typeof setTimeout>;
  const finish = (answer: Answer): void => {
    if (done) return;
    done = true;
    clearTimeout(timer);
    respond(answer);
  };
  const limit = new Promise<void>((resolve) => {
    timer = setTimeout(() => {
      finish(timedOut());
      resolve();
    }, CALL_LIMIT_MS);
  });
  return { finish, finished: () => done, limit };
}

function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function objectOf(value: unknown): Record<string, unknown> {
  return isObject(value) ? value : {};
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isInteger(value: unknown): value is number {
  return Number.isInteger(value);
}

function versionOf(value: unknown): number {
  return typeof value === "number" ? value : 0;
}

function emit(event: CallEvent): void {
  for (const observer of observers) {
    try {
      observer(event);
    } catch (thrown) {
      console.error(thrown);
    }
  }
}

function runHook<A>(hook: (arg: A) => void | Promise<void>, arg: A): void {
  try {
    Promise.resolve(hook(arg)).catch(console.error);
  } catch (thrown) {
    console.error(thrown);
  }
}

// A request's own `v` can show the mismatch alone. When it matches, the hello of
// that client still can (spec 17.1, Protocol mismatch).
function daemonVersion(frame: Record<string, unknown>, client: string): number {
  const v = versionOf(frame.v);
  return v === PROTOCOL_VERSION ? (helloVersions.get(client) ?? v) : v;
}

function enterTab(tabId: number, step: () => Promise<void>): void {
  const next = (tabChains.get(tabId) ?? Promise.resolve()).then(step);
  tabChains.set(tabId, next);
  void next.then(() => {
    if (tabChains.get(tabId) === next) tabChains.delete(tabId);
  });
}

async function runTool(
  call: ToolCall,
  tabId: number | null,
  flight: Flight,
  link: number,
): Promise<void> {
  try {
    if (flight.finished()) return;
    if (tabId !== null && !(await getTabs(call.client)).includes(tabId)) {
      flight.finish({ error: unknownTabError(tabId) });
      return;
    }
    // After a link loss the sets stay until the teardown hooks end, so the owner
    // check can pass. A handler here could attach after the detach. Nothing can
    // read an answer on that link, so the limit ends the flight.
    if (flight.finished() || link !== lostLinks) return;
    const handler = tools.get(call.tool);
    if (handler === undefined) {
      flight.finish({
        error: noHandlerError("tool", call.tool, "Call a tool that the extension has."),
      });
      return;
    }
    flight.finish(await handler(call));
  } catch (thrown) {
    flight.finish(thrownAnswer(thrown));
  }
}

function handleRequest(frame: Record<string, unknown>, send: Send): void {
  const id = text(frame.id);
  if (id === "") return; // No caller can match a response.
  const client = text(frame.client);
  const args = objectOf(frame.args);
  const call: ToolCall = {
    id,
    client,
    tool: text(frame.tool),
    args,
    inner: frame.inner === true,
    cdp: [],
  };

  emit({ phase: "start", call });
  const flight = arm(
    (answer) => {
      const response = responseTo(id, client, withSentCdp(answer, call));
      emit({ phase: "end", call, response });
      send(response);
    },
    () => ({ error: timeoutError("tool", call.tool) }),
  );

  const daemon = daemonVersion(frame, client);
  if (daemon !== PROTOCOL_VERSION) {
    flight.finish({ error: mismatchError(daemon, PROTOCOL_VERSION) });
    return;
  }

  const link = lostLinks;
  const tabId = args.tab_id ?? null;
  if (tabId === null) {
    void runTool(call, null, flight, link);
  } else if (isInteger(tabId)) {
    // The race lets the chain move on from a hung handler.
    enterTab(tabId, () => Promise.race([runTool(call, tabId, flight, link), flight.limit]));
  } else {
    flight.finish({ error: unknownTabError(tabId) }); // It cannot key a chain.
  }
}

async function runControl(call: ControlCall, handler: ControlHandler, flight: Flight): Promise<void> {
  try {
    await handler(call);
    flight.finish({ result: {} });
  } catch (thrown) {
    flight.finish(thrownAnswer(thrown));
  }
}

function handleControl(frame: Record<string, unknown>, send: Send): void {
  const id = text(frame.id);
  if (id === "") return; // No caller can match a response.
  const client = text(frame.client);
  const name = text(frame.name);
  const respond = (answer: Answer): void => {
    send(responseTo(id, client, answer));
  };

  if (name === "ping") {
    respond({ result: {} });
    return;
  }
  const handler = controls.get(name);
  if (handler === undefined) {
    respond({
      error: noHandlerError("control", name, "Send a control that the extension has."),
    });
    return;
  }
  const flight = arm(respond, () => ({ error: timeoutError("control", name) }));
  void runControl({ id, client, name, args: objectOf(frame.args) }, handler, flight);
}

function handleHello(frame: Record<string, unknown>, client: string): void {
  helloVersions.set(client, versionOf(frame.protocol_version));
  upsertClient(client, frame as unknown as EventHelloDaemon)
    .then((update) => {
      for (const hook of updateHooks) runHook(hook, update);
    })
    .catch(console.error);
}

// The add goes on the store chain in this turn, so it lands before the write of a
// hello that follows, and every hook already finds the client on the gone list.
function handleClientGone(client: string): void {
  markGone(client).catch(console.error);
  for (const hook of goneHooks) runHook(hook, client);
  helloVersions.delete(client);
}

function handleEvent(frame: Record<string, unknown>): void {
  const client = text(frame.client);
  if (client === "") return;
  if (frame.name === "hello" && frame.from === "daemon") handleHello(frame, client);
  else if (frame.name === "client_gone") handleClientGone(client);
}

export function dispatch(frame: unknown, send: Send): void {
  if (!isObject(frame)) return;
  if (frame.type === "request") handleRequest(frame, send);
  else if (frame.type === "control") handleControl(frame, send);
  else if (frame.type === "event") handleEvent(frame);
}
