// The one consumer table for frames from the host. The native port hands every
// frame here, and each request or control with an id gets exactly one response.

import { dialogMark, dialogOf } from "./dialog.js";
import { isLoopback, siteNotAllowedError } from "./guard.js";
import type {
  ControlName,
  Envelope,
  EventHelloDaemon,
  FailureDialog,
  FailurePage,
  ProtocolError,
  ResponseError,
  ResponseOk,
} from "./proto.js";
import { PROTOCOL_VERSION } from "./proto.js";
import type { ClientUpdate } from "./store.js";
import { getTabs, isStopped, markGone, upsertClient } from "./store.js";

export const CALL_LIMIT_MS = 30_000;
export const RETRY_FIX = "Call the tool again. If it fails again, tell the user.";
export const TIMEOUT_FIX = "Call the tool again. If it times out again, tell the user.";
// The fixes of dialog_open (spec 17.3, Dialogs, items 4, 6, and 7). act dialog answers
// on a local page. The person answers on a page that is not local (item 4). A mark
// (items 7 and 9) needs the person too, and the side panel names its tab (#223). A fix
// holds no page text, so it does not give the title. `navigate` is for a navigate that
// meets a beforeunload dialog.
interface DialogFixes {
  other: string;
  navigate: string;
}
const ACT_FIXES: DialogFixes = {
  other: "Call act with action dialog.",
  navigate: "Call act with action dialog, then call navigate again.",
};
const PERSON_FIXES: DialogFixes = {
  other: "Ask the user to answer the dialog in Chrome, then call again.",
  navigate: "Ask the user to answer the dialog in Chrome, then call navigate again.",
};
const MARK_FIXES: DialogFixes = {
  other: "Ask the user to answer the dialog in Chrome. The side panel names the tab. Then call again.",
  navigate: "Ask the user to answer the dialog in Chrome. The side panel names the tab. Then call navigate again.",
};

// The tools whose end time the new-tab rule reads (spec 17.3, New tabs).
const ACTION_TOOLS = ["act", "navigate"];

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
  // act type sets it when its target is a password field, and the response carries
  // it on every path (spec 17.3, Envelope, and Type and key, item 1).
  masked?: boolean;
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

// `page` holds page strings of a failure only, as the cover of `covered` (#131) or
// the dialog of `dialog_open` (#135) (spec 17.3, Failure page).
export class ToolError extends Error {
  error: ProtocolError;
  cdp?: string[];
  page?: FailurePage;

  constructor(error: ProtocolError, cdp?: string[], page?: FailurePage) {
    super(error.message);
    this.error = error;
    this.cdp = cdp;
    this.page = page;
  }
}

type Answer = ToolResult | { error: ProtocolError; page?: FailurePage; cdp?: string[] };

// One call in flight. `finish` answers once, and anything after that is dropped,
// because a handler that passed the limit cannot be cancelled. `done` settles at
// the answer, whatever gave it: the handler, the limit, a dialog, or an abort.
interface Flight {
  // A promise takes the flight at once, and its answer goes out when it settles.
  finish(answer: Answer | Promise<Answer>): void;
  finished(): boolean;
  done: Promise<void>;
}

// One open request in the flight registry, from its arrival to its answer.
// `ran` is true once the request passed the gate and reached its handler.
interface OpenRequest {
  tabId: number | null;
  flight: Flight;
  ran: boolean;
}

const tools = new Map<string, ToolHandler>();
const controls = new Map<string, ControlHandler>();
const goneHooks: ClientGoneHook[] = [];
const updateHooks: ClientUpdateHook[] = [];
const observers: CallObserver[] = [];

// A hello version belongs to a link, and the daemon sends hello on every link.
const helloVersions = new Map<string, number>();
const tabChains = new Map<number, Promise<unknown>>();
const openRequests = new Map<ToolCall, OpenRequest>();
const actionEnds = new Map<number, number>();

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

export function timeoutError(kind: "tool" | "control", name: string): ProtocolError {
  return {
    code: "timeout",
    message: `${kind} ${name} did not finish in ${CALL_LIMIT_MS / 1_000} seconds`,
    fix: TIMEOUT_FIX,
    source: "builtin",
  };
}

export function stoppedError(): ProtocolError {
  return {
    code: "stopped",
    message: "The user stopped the agent.",
    fix: "The user stopped the agent. Wait until the user resumes it in the side panel.",
    source: "builtin",
  };
}

const ABORT_ERRORS = { stopped: stoppedError } as const;

function thrownAnswer(thrown: unknown): Answer {
  if (thrown instanceof ToolError) return { error: thrown.error, page: thrown.page, cdp: thrown.cdp };
  const message = thrown instanceof Error ? thrown.message : String(thrown);
  return {
    error: {
      code: "cdp_error",
      message: message === "" ? "the handler failed with no message" : message,
      fix: RETRY_FIX,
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
  if (!("error" in answer)) return { ...head, ok: true, result: answer.result, ...cdp };
  const page = answer.page === undefined ? {} : { page: answer.page };
  return { ...head, ok: false, error: answer.error, ...page, ...cdp };
}

function withSentCdp(answer: Answer, call: ToolCall): Answer {
  if (answer.cdp !== undefined || call.cdp.length === 0) return answer;
  return { ...answer, cdp: [...call.cdp] };
}

function arm(respond: (answer: Answer) => void, timedOut: () => Answer): Flight {
  let answered = false;
  let settle!: () => void; // The executor runs at once, so this is set.
  const done = new Promise<void>((resolve) => {
    settle = resolve;
  });
  const finish = (answer: Answer | Promise<Answer>): void => {
    if (answered) return;
    answered = true;
    clearTimeout(timer);
    const send = (settled: Answer): void => {
      respond(settled);
      settle();
    };
    if (answer instanceof Promise) answer.then(send, (thrown: unknown) => send(thrownAnswer(thrown)));
    else send(answer);
  };
  const timer = setTimeout(() => finish(timedOut()), CALL_LIMIT_MS);
  return { finish, finished: () => answered, done };
}

export function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}

// The index `count` code points after `start`. A cut here cannot split a surrogate
// pair, so a cut text stays valid UTF-16.
export function advance(value: string, start: number, count: number): number {
  let index = start;
  for (let left = count; left > 0 && index < value.length; left--) {
    index += value.codePointAt(index)! > 0xffff ? 2 : 1;
  }
  return index;
}

export function objectOf(value: unknown): Record<string, unknown> {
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

export function runHook<A>(hook: (arg: A) => void | Promise<void>, arg: A): void {
  try {
    Promise.resolve(hook(arg)).catch(console.error);
  } catch (thrown) {
    console.error(thrown);
  }
}

function emit(event: CallEvent): void {
  for (const observer of observers) runHook(observer, event);
}

// A request's own `v` can show the mismatch alone. When it matches, the hello of
// that client still can (spec 17.1, Protocol mismatch).
function daemonVersion(frame: Record<string, unknown>, client: string): number {
  const v = versionOf(frame.v);
  return v === PROTOCOL_VERSION ? (helloVersions.get(client) ?? v) : v;
}

// One promise chain for each key. A failed step rejects for its caller and does
// not stop the steps after it.
export function onChain<K, T>(
  chains: Map<K, Promise<unknown>>,
  key: K,
  step: () => Promise<T>,
): Promise<T> {
  const run = (chains.get(key) ?? Promise.resolve()).then(step);
  const done = run.catch(() => undefined);
  chains.set(key, done);
  void done.then(() => {
    if (chains.get(key) === done) chains.delete(key);
  });
  return run;
}

function isDialogAct(call: ToolCall): boolean {
  return call.tool === "act" && call.args.action === "dialog";
}

type DialogFailure = { error: ProtocolError; page?: FailurePage };

// The page block carries the dialog, and the message only fixed text (spec 17.3,
// Failure page). `fixes` is ACT_FIXES or PERSON_FIXES by the top page (item 4), and
// MARK_FIXES for the dialog of a mark, which Chrome does not report (items 7 and 9).
// A mark with no event has no type and no message, so it has no page block.
function dialogAnswer(call: ToolCall, tabId: number, dialog: FailureDialog | null, fixes: DialogFixes): DialogFailure {
  const fix = call.tool === "navigate" && dialog?.type === "beforeunload" ? fixes.navigate : fixes.other;
  if (dialog === null) {
    const message = `Tab ${tabId} does not answer, so a dialog that Chrome did not report may be open.`;
    return { error: { code: "dialog_open", message, fix, source: "builtin" } };
  }
  const message = `A ${dialog.type} dialog is open on tab ${tabId}.`;
  return { error: { code: "dialog_open", message, fix, source: "builtin" }, page: { untrusted: true, dialog } };
}

// The fixes for a dialog that Chrome reported. act dialog answers only where it passes
// the guard of the top page.
async function fixesAt(tabId: number): Promise<DialogFixes> {
  return (await guardTop(tabId)) === null ? ACT_FIXES : PERSON_FIXES;
}

function failureError({ error, page }: DialogFailure): ToolError {
  return new ToolError(error, undefined, page);
}

// The same answer from a handler that saw the dialog itself, as wait_for does.
export async function dialogOpenError(call: ToolCall, tabId: number, dialog: FailureDialog): Promise<ToolError> {
  return failureError(dialogAnswer(call, tabId, dialog, await fixesAt(tabId)));
}

// The answer for a tab with a mark, which only the person can answer. The fix names the
// side panel, which names the tab (#223).
export function markedError(call: ToolCall, tabId: number): ToolError {
  return failureError(dialogAnswer(call, tabId, dialogMark(tabId), MARK_FIXES));
}

async function owns(client: string, tabId: number): Promise<boolean> {
  return (await getTabs(client)).includes(tabId);
}

// The top page of an act must be a local test page (spec 17.3, Guard, item 1). The
// frame of the target is the act handler's check, because only it knows the ref.
async function guardTop(tabId: number): Promise<Answer | null> {
  let url: string | undefined;
  try {
    url = (await chrome.tabs.get(tabId)).url;
  } catch {
    return { error: unknownTabError(tabId) };
  }
  return isLoopback(url) ? null : { error: siteNotAllowedError() };
}

// The tools that still answer while the agent is stopped (spec 17.3, Stop, item 3).
const STOP_FREE = ["browser_status", "tab_list"];

// The steps before a handler, in the order of spec 17.3 (Order in the extension):
// the owner check, the stop state, the dialog state, and the guard. A request with no
// tab, such as tab_open, meets the stop state only. The ref and the focus belong to the
// handler. `met` is a dialog that was open when the request came, and the request
// answers with it also if the dialog closed since.
async function gate(call: ToolCall, tabId: number | null, met: FailureDialog | null): Promise<Answer | null> {
  if (tabId !== null && !(await owns(call.client, tabId))) return { error: unknownTabError(tabId) };
  if (!STOP_FREE.includes(call.tool) && (await isStopped())) return { error: stoppedError() };
  if (tabId === null) return null;
  const dialog = met ?? dialogOf(tabId);
  if (dialog !== null && !isDialogAct(call)) return dialogAnswer(call, tabId, dialog, await fixesAt(tabId));
  return call.tool === "act" ? guardTop(tabId) : null;
}

async function runTool(
  call: ToolCall,
  tabId: number | null,
  flight: Flight,
  met: FailureDialog | null = null,
): Promise<void> {
  // A request that an abort or a dialog ended while it waited on the chain reads
  // no store and no tab.
  if (flight.finished()) return;
  try {
    const refused = await gate(call, tabId, met);
    if (refused !== null) {
      flight.finish(refused);
      return;
    }
    if (flight.finished()) return;
    const open = openRequests.get(call);
    if (open !== undefined) open.ran = true;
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

// Every open request, also one with no tab such as tab_open, ends at once with the
// error of `code`. A handler that runs on cannot add to the answer.
export function abort(code: keyof typeof ABORT_ERRORS): void {
  for (const { flight } of [...openRequests.values()]) flight.finish({ error: ABORT_ERRORS[code]() });
}

// The dialog signal (spec 17.3, Dialogs, item 8): each open request of the tab ends
// with dialog_open, except an act, which races the signal itself (#135), and act
// with action dialog, which answers it. Only requests of the client of the link
// end, so a request of another client keeps its own owner check.
export function endForDialog(tabId: number, client: string, dialog: FailureDialog): void {
  const ending = [...openRequests].filter(
    ([call, { tabId: on }]) => on === tabId && call.client === client && call.tool !== "act",
  );
  if (ending.length === 0) return;
  // One read of the top page for all of them. Each flight is taken now, so that no
  // answer of its handler comes first.
  const fixes = fixesAt(tabId);
  for (const [call, { flight }] of ending) flight.finish(fixes.then((set) => dialogAnswer(call, tabId, dialog, set)));
}

// The tools that a tab close (UC36) or a detach by Chrome (UC34) ends at once, also
// in a pause where no command is out (#131, #132). A later send of the handler
// refuses, because the call has its answer.
const LOSS_TOOLS = ["act", "wait_for"];

export function endForTab(tabId: number, error: ProtocolError): void {
  for (const [call, { tabId: on, flight }] of [...openRequests]) {
    if (on === tabId && LOSS_TOOLS.includes(call.tool)) flight.finish({ error });
  }
}

export function openCalls(tabId: number): ToolCall[] {
  return [...openRequests].filter(([, open]) => open.tabId === tabId).map(([call]) => call);
}

// The time at the answer of the last act or navigate on the tab, for the new-tab
// rule (spec 17.3, New tabs).
export function lastActionEnd(tabId: number): number | undefined {
  return actionEnds.get(tabId);
}

// A closed tab opens no tab.
export function forgetActionEnd(tabId: number): void {
  actionEnds.delete(tabId);
}

// The open acts and navigates on the tab that reached their handler, for the new-tab
// rule and `new_tab` (spec 17.3, New tabs).
export function openActions(tabId: number): ToolCall[] {
  return [...openRequests]
    .filter(([call, open]) => open.tabId === tabId && ranAction(call, open))
    .map(([call]) => call);
}

// Only an act or a navigate that reached its handler can have opened a tab.
function ranAction(call: ToolCall, open: OpenRequest | undefined): boolean {
  return open?.ran === true && ACTION_TOOLS.includes(call.tool);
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
  const tabId = args.tab_id ?? null;
  const onTab = isInteger(tabId) ? tabId : null;

  emit({ phase: "start", call });
  const flight = arm(
    (answer) => {
      if (onTab !== null && ranAction(call, openRequests.get(call))) {
        actionEnds.set(onTab, Date.now());
      }
      openRequests.delete(call);
      const response = responseTo(id, client, withSentCdp(answer, call));
      if (call.masked === true) response.masked = true;
      emit({ phase: "end", call, response });
      send(response);
    },
    () => ({ error: timeoutError("tool", call.tool) }),
  );
  openRequests.set(call, { tabId: onTab, flight, ran: false });

  const daemon = daemonVersion(frame, client);
  if (daemon !== PROTOCOL_VERSION) {
    flight.finish({ error: mismatchError(daemon, PROTOCOL_VERSION) });
    return;
  }

  if (tabId === null) {
    void runTool(call, null, flight);
    return;
  }
  if (!isInteger(tabId)) {
    flight.finish({ error: unknownTabError(tabId) }); // It cannot key a chain.
    return;
  }
  // Off the chain: act dialog, so that it does not wait behind the act (D6), and a
  // request that meets an open dialog (spec 17.3, Dialogs, item 4).
  const dialog = dialogOf(tabId);
  if (isDialogAct(call) || dialog !== null) {
    void runTool(call, tabId, flight, dialog);
  } else {
    // The race lets the chain move on from a hung or an ended handler.
    void onChain(tabChains, tabId, () => Promise.race([runTool(call, tabId, flight), flight.done]));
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
