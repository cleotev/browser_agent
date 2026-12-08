// The one consumer table for frames from the host. The native port hands every
// frame here, and each request or control with an id gets exactly one response.

import { dialogMark, dialogOf } from "./dialog.js";
import { endGrants, grantOf } from "./grants.js";
import { savedFor } from "./perm_store.js";
import type {
  ControlName,
  Envelope,
  EventHelloDaemon,
  FailureDialog,
  FailurePage,
  Grant,
  Prompt,
  ProtocolError,
  ResponseError,
  ResponseOk,
  ResponsePrompt,
} from "./proto.js";
import { PROTOCOL_VERSION } from "./proto.js";
import type { ClientUpdate, KeptAnswer } from "./store.js";
import { markGone, upsertClient } from "./store.js";

export const CALL_LIMIT_MS = 30_000;
export const RETRY_FIX = "Call the tool again. If it fails again, tell the user.";
export const TIMEOUT_FIX = "Call the tool again. If it times out again, tell the user.";
// The fixes of dialog_open (spec 17.3, Dialogs, items 4, 6, and 7). act dialog answers
// on a page whose site has a saved answer (D25). Else the person answers (item 4).
// A mark (items 7 and 9) needs the person too, and the side panel names its tab (#223). A fix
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

// The tools whose end time the new-tab rule reads (spec 17.3, New tabs). form_fill is not one:
// it sends no click and no Enter key, so it opens no tab, and a download that a page starts on
// its input comes as download_pending after the response (AM57).
const ACTION_TOOLS = ["act", "navigate"];

// The tools whose open call takes the prompt of a download of its tab, and whose end time the
// fallback signal of a download reads (spec 17.4, Downloads, items 1 and 5). tab_open has no
// tab_id, so its handler names its new tab (nameDownloadTab).
const DOWNLOAD_TOOLS = [...ACTION_TOOLS, "tab_open"];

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
  // The grants that the checks of the call used (spec 17.4, Grant and kept answer), absent
  // until the first one. The response carries the fields of the last one as `grant`, and a
  // response with no `prompt` ends them. #263 reads the pick of a tab_add grant here.
  grants?: KeptAnswer[];
  // A download of its tab that the extension held while the call was open (#260).
  download?: DownloadClaim;
}

// A held download of an open call (spec 17.4, Downloads, item 5). `prompt` settles with the
// prompt of the hold, or null when no prompt opened in its limit, and then the response goes
// out as it is. A success response carries a prompt when `carry` gives true. When it does not,
// as for an error response, which cannot carry it, `release` runs after the response, and the
// download goes out as download_pending and then download_done.
export interface DownloadClaim {
  prompt: Promise<Prompt | null>;
  carry(): boolean;
  release(): void;
}

// `prompt` is the form `ok: true` with a prompt: the action ran and an answer is owed.
// Only a download gives it (#260; spec 17.4, Response with a prompt, item 1).
export interface ToolResult {
  result: Record<string, unknown>;
  cdp?: string[];
  prompt?: Prompt;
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
// The typed `lists` of a daemon hello, as the frame has them: lists.ts checks their form.
export type HelloHook = (hello: { client: string; lists: unknown }) => void;

export type CallEvent =
  | { phase: "start"; call: ToolCall }
  | { phase: "end"; call: ToolCall; response: ResponseOk | ResponseError | ResponsePrompt };

export type CallObserver = (event: CallEvent) => void;

// `page` holds page strings of a failure only, as the cover of `covered` (#131) or
// the dialog of `dialog_open` (#135) (spec 17.3, Failure page). `grant` is on the error
// of a kept decline (spec 17.4, Grant and kept answer, item 7).
export class ToolError extends Error {
  error: ProtocolError;
  cdp?: string[];
  page?: FailurePage;
  grant?: Grant;

  constructor(error: ProtocolError, cdp?: string[], page?: FailurePage) {
    super(error.message);
    this.error = error;
    this.cdp = cdp;
    this.page = page;
  }
}

// A check inside a handler asked, and no kept answer decided (checks/pipeline.ts, need).
// The request ends with `prompt`, as when a check before the handler asks.
export class AskError extends Error {
  prompt: Prompt;

  constructor(prompt: Prompt) {
    super(`the request waits on prompt ${prompt.id}`);
    this.prompt = prompt;
  }
}

// What the checks give when the handler must not run: an error, an error of a kept
// decline with its `grant`, or a prompt (spec 17.4, Response with a prompt).
export type Refusal = { error: ProtocolError; page?: FailurePage; grant?: Grant } | { prompt: Prompt };

// The checks before a handler, in the order of spec 17.4 (checks/pipeline.ts). `met` is a
// dialog that was open when the request came. worker.ts registers them, so this module
// does not import the pipeline, which imports it.
export type Checks = (call: ToolCall, tabId: number | null, met: FailureDialog | null) => Promise<Refusal | null>;

type Answer = ToolResult | (Refusal & { cdp?: string[] });

// One call in flight. `finish` answers once, and anything after that is dropped,
// because a handler that passed the limit cannot be stopped. `done` settles at
// the answer, whatever gave it: the handler, the limit, a dialog, an abort, or a cancel.
interface Flight {
  // A promise takes the flight at once, and its answer goes out when it settles.
  finish(answer: Answer | Promise<Answer>): void;
  finished(): boolean;
  done: Promise<void>;
  deadline: number; // The time of the limit.
}

// One open request in the flight registry, from its arrival to its answer.
// `ran` is true once the request passed the checks and reached its handler. `chained` is true
// for a request that runs on the chain of its tab, and false for one that runs beside it, such
// as act dialog. `downloadTab` is
// the new tab of a tab_open for the download rules, and not `tabId`, which the dialog and the
// loss rules read. `decidedAt` is the end of the quiet limit of the quiet wait that ends the
// call (decideAt).
interface OpenRequest {
  tabId: number | null;
  flight: Flight;
  ran: boolean;
  chained: boolean;
  downloadTab?: number;
  decidedAt?: number;
}

// The end of a call whose handler ran (spec 17.5, record_gif, items 1 and 3; D26): a frame of a
// recording, before the answer goes. It gives undefined for a call that takes no frame, so such a
// call waits for nothing. worker.ts registers it, so this module does not import the recording,
// which imports it.
export type CallEndHook = (call: ToolCall) => Promise<void> | undefined;

// The release of the buttons of a tab before a cancel ends a call that ran there (spec 17.5,
// Cancel of a call). worker.ts registers it, so this module does not import cdp.ts, which
// imports it.
export type TabRelease = (tabId: number) => void;

const tools = new Map<string, ToolHandler>();
let checks: Checks | null = null;
let callEnd: CallEndHook | null = null;
let tabRelease: TabRelease | null = null;
const controls = new Map<string, ControlHandler>();
const goneHooks: ClientGoneHook[] = [];
const helloHooks: HelloHook[] = [];
const updateHooks: ClientUpdateHook[] = [];
const observers: CallObserver[] = [];

// A hello version belongs to a link, and the daemon sends hello on every link.
const helloVersions = new Map<string, { protocol: number; release: string }>();
const tabChains = new Map<number, Promise<unknown>>();
const openRequests = new Map<ToolCall, OpenRequest>();
const actionEnds = new Map<number, number>();
const downloadEnds = new Map<number, number>();
// The send of the response of each call: it settles right after answerCall sent it.
const responses = new WeakMap<ToolCall, { sent: Promise<void>; settle: () => void }>();

export function registerTool(name: string, handler: ToolHandler): void {
  tools.set(name, handler);
}

export function registerChecks(run: Checks): void {
  checks = run;
}

export function registerCallEnd(hook: CallEndHook): void {
  callEnd = hook;
}

export function registerRelease(release: TabRelease): void {
  tabRelease = release;
}

// True while the call has no answer. A recording writes nothing for a call after it ended (spec
// 17.5, record_gif; AM47). The flight is taken at once also for an answer that settles later, as
// the one of a dialog, so this is false from then on.
export function callOpen(call: ToolCall): boolean {
  return openRequests.get(call)?.flight.finished() === false;
}

export function registerControl(name: Exclude<ControlName, "ping" | "cancel">, handler: ControlHandler): void {
  controls.set(name, handler);
}

export function onClientGone(hook: ClientGoneHook): void {
  goneHooks.push(hook);
}

export function onClientUpdate(hook: ClientUpdateHook): void {
  updateHooks.push(hook);
}

// A hook of each daemon hello. It runs in the turn of the frame, before the store write, so
// the first request of the client meets what it keeps (spec 17.4, Policy files and block lists).
export function onDaemonHello(hook: HelloHook): void {
  helloHooks.push(hook);
}

export function onCall(observer: CallObserver): void {
  observers.push(observer);
}

export function resetLink(): void {
  helloVersions.clear();
}

// The fix of each older side, word for word as the daemon gives them (spec 17.6, Error codes;
// AM68). A stranger cannot rebuild a side, so each names the step of the person.
const EXTENSION_OLDER_FIX =
  "Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome.";
const DAEMON_OLDER_FIX = "Ask the user to run the LBA install command again, then to start the MCP client again.";

// The refusal of a daemon with another protocol (spec 17.6, protocol_mismatch). `release`
// is the lba_version of the daemon hello (daemonRelease of #480), or "" for a daemon that sent none (E9).
export function mismatchError(daemon: number, release: string, extension: number): ProtocolError {
  const mine = chrome.runtime.getManifest().version;
  return {
    code: "protocol_mismatch",
    message: `version mismatch: the extension ${mine} (protocol ${extension}), the daemon ${release || "unknown"} (protocol ${daemon})`,
    fix: daemon > extension ? EXTENSION_OLDER_FIX : DAEMON_OLDER_FIX,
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

// The error of a call that the client cancelled (spec 17.5, Cancel of a call): the texts of
// callCancelled of the daemon (internal/daemon/choice.go).
function cancelledError(): ProtocolError {
  return {
    code: "timeout",
    message: "the call was cancelled",
    fix: "Call the tool again if it is still needed.",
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
  if (thrown instanceof AskError) return { prompt: thrown.prompt };
  if (thrown instanceof ToolError) return { error: thrown.error, page: thrown.page, cdp: thrown.cdp, grant: thrown.grant };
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

// The form with `ok: false` and `prompt` has no error, no page, and no grant. Each other
// response of a call that used a grant has the fields of the last grant, and the error of
// a kept decline has its own (spec 17.4, Grant and kept answer, item 7).
function responseTo(
  id: string,
  client: string,
  answer: Answer,
  used: readonly KeptAnswer[] = [],
): ResponseOk | ResponseError | ResponsePrompt {
  const head = {
    v: PROTOCOL_VERSION,
    type: "response" as const,
    id,
    ...(client === "" ? {} : { client }),
  };
  const cdp = answer.cdp === undefined ? {} : { cdp: answer.cdp };
  if ("prompt" in answer && !("result" in answer)) return { ...head, ok: false, prompt: answer.prompt, ...cdp };
  const last = used.at(-1);
  const kept = "grant" in answer && answer.grant !== undefined ? answer.grant : last && grantOf(last);
  const grant = kept === undefined ? {} : { grant: kept };
  if ("result" in answer) {
    const prompt = answer.prompt === undefined ? {} : { prompt: answer.prompt as ResponseOk["prompt"] };
    return { ...head, ok: true, result: answer.result, ...cdp, ...prompt, ...grant };
  }
  const page = answer.page === undefined ? {} : { page: answer.page };
  return { ...head, ok: false, error: answer.error, ...page, ...cdp, ...grant };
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
  return { finish, finished: () => answered, done, deadline: Date.now() + CALL_LIMIT_MS };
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
  return v === PROTOCOL_VERSION ? (helloVersions.get(client)?.protocol ?? v) : v;
}

// The lba_version of the last daemon hello of this client: "" with no hello, or with
// none or no string in it, as from a build of protocol 4 or less (spec 17.6, S3 and E9).
export function daemonRelease(client: string): string {
  return helloVersions.get(client)?.release ?? "";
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

export function isDialogAct(call: ToolCall): boolean {
  return call.tool === "act" && call.args.action === "dialog";
}

type DialogFailure = { error: ProtocolError; page?: FailurePage };

// The page block carries the dialog, and the message only fixed text (spec 17.3,
// Failure page). `fixes` is ACT_FIXES or PERSON_FIXES by the top page (item 4), and
// MARK_FIXES for the dialog of a mark, which Chrome does not report (items 7 and 9).
// A mark with no event has no type and no message, so it has no page block.
export function dialogAnswer(
  call: ToolCall,
  tabId: number,
  dialog: FailureDialog | null,
  fixes: DialogFixes,
): DialogFailure {
  const fix = call.tool === "navigate" && dialog?.type === "beforeunload" ? fixes.navigate : fixes.other;
  if (dialog === null) {
    const message = `Tab ${tabId} does not answer, so a dialog that Chrome did not report may be open.`;
    return { error: { code: "dialog_open", message, fix, source: "builtin" } };
  }
  const message = `A ${dialog.type} dialog is open on tab ${tabId}.`;
  return { error: { code: "dialog_open", message, fix, source: "builtin" }, page: { untrusted: true, dialog } };
}

// The fixes for a dialog that Chrome reported. act dialog answers only where the top site
// has a saved answer, and that answer alone decides (spec 17.4, Site permission, item 8;
// D25). A once grant is for one call, so it does not count. A tab that the read cannot find
// gets the fixes of the person.
export async function fixesAt(tabId: number): Promise<DialogFixes> {
  let url: string | undefined;
  try {
    url = (await chrome.tabs.get(tabId)).url;
  } catch {
    return PERSON_FIXES;
  }
  return (await savedFor(url)) ? ACT_FIXES : PERSON_FIXES;
}

function failureError({ error, page }: DialogFailure): ToolError {
  return new ToolError(error, undefined, page);
}

// The same answer from a handler that saw the dialog itself, as wait_for does.
export async function dialogOpenError(call: ToolCall, tabId: number, dialog: FailureDialog): Promise<ToolError> {
  return failureError(dialogAnswer(call, tabId, dialog, await fixesAt(tabId)));
}

// The answer for a tab with a mark, which only the person can answer.
export function markedError(call: ToolCall, tabId: number): ToolError {
  return failureError(dialogAnswer(call, tabId, dialogMark(tabId), MARK_FIXES));
}

// The tools that still answer while the agent is stopped (spec 17.3, Stop, item 3).
export const STOP_FREE = ["browser_status", "tab_list"];

function noChecksError(): ProtocolError {
  return { code: "cdp_error", message: "no checks are registered", fix: RETRY_FIX, source: "builtin" };
}

// The end hook of a call whose flight is open, or undefined. A hook that throws is logged and
// changes nothing.
function endOf(call: ToolCall, flight: Flight): Promise<void> | undefined {
  if (callEnd === null || flight.finished()) return undefined;
  try {
    return callEnd(call);
  } catch (thrown) {
    console.error(thrown);
    return undefined;
  }
}

// After a hook that sent commands, an answer that carries its own cdp list gets a new copy, so
// the commands of the capture are on the response and on the audit end line (spec 17.5,
// record_gif, item 3; AM48). An answer with no list gets call.cdp in withSentCdp.
async function withEndCommands(call: ToolCall, answer: Answer, ending: Promise<void>): Promise<Answer> {
  const sent = call.cdp.length;
  await ending.catch(console.error);
  return call.cdp.length === sent || answer.cdp === undefined ? answer : { ...answer, cdp: [...call.cdp] };
}

async function runTool(
  call: ToolCall,
  tabId: number | null,
  flight: Flight,
  met: FailureDialog | null = null,
): Promise<void> {
  // A request that ended while it waited on the chain reads no store and no tab.
  if (flight.finished()) return;
  try {
    const refused = checks === null ? { error: noChecksError() } : await checks(call, tabId, met);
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
    // A handler that throws, also with an AskError, has an end too. The end hook runs before
    // finish, because finish takes a promise at once, and the hook would then find the call
    // ended. A call that takes no frame waits for nothing more.
    let answer: Answer;
    try {
      answer = await handler(call);
    } catch (thrown) {
      answer = thrownAnswer(thrown);
    }
    const ending = endOf(call, flight);
    if (ending !== undefined) answer = await withEndCommands(call, answer, ending);
    flight.finish(answer);
  } catch (thrown) {
    flight.finish(thrownAnswer(thrown));
  }
}

// Every open request, also one with no tab such as tab_open, ends at once with the
// error of `code`. A handler that runs on cannot add to the answer.
export function abort(code: keyof typeof ABORT_ERRORS): void {
  for (const { flight } of [...openRequests.values()]) flight.finish({ error: ABORT_ERRORS[code]() });
}

// The cancel of the client (spec 17.5, Cancel of a call): the open request `id` of `client`
// ends at once through the end path of the limit. A request that ran on the chain of its tab
// first releases the tab, as Stop does, so a press in its pause leaves no button down. A
// request that waits on the chain, and a request that runs beside it, such as an act dialog,
// release nothing: a button that is down belongs to the call that runs. The release does not
// hold the answer. A cancel that finds no open request ends nothing.
function cancelRequest(client: string, id: string): void {
  for (const [call, open] of openRequests) {
    if (call.id !== id || call.client !== client) continue;
    if (open.flight.finished()) return; // Its answer is on the way.
    if (open.ran && open.chained && open.tabId !== null) tabRelease?.(open.tabId);
    open.flight.finish({ error: cancelledError() });
    return;
  }
}

// The tools that race the dialog signal themselves: an act (#135), and a form_fill, which keeps
// the fields before the dialog in its result (spec 17.5, Rules for each P1 tool, item 3; AM33,
// AM50).
const RACES_DIALOG = ["act", "form_fill"];

// The dialog signal (spec 17.3, Dialogs, item 8): each open request of the tab ends
// with dialog_open, except a tool of RACES_DIALOG, which races the signal itself, and act
// with action dialog, which answers it. Only requests of the client of the link
// end, so a request of another client keeps its own owner check.
export function endForDialog(tabId: number, client: string, dialog: FailureDialog): void {
  const ending = [...openRequests].filter(
    ([call, { tabId: on }]) => on === tabId && call.client === client && !RACES_DIALOG.includes(call.tool),
  );
  if (ending.length === 0) return;
  // One read of the top page for all of them. Each flight is taken now, so that no
  // answer of its handler comes first.
  const chosen = fixesAt(tabId);
  for (const [call, { flight }] of ending) flight.finish(chosen.then((fixes) => dialogAnswer(call, tabId, dialog, fixes)));
}

// The tools that a tab close (UC36) or a detach by Chrome (UC34) ends at once, also
// in a pause where no command is out (#131, #132). A later send of the handler
// refuses, because the call has its answer. form_fill ends as an act (AM50).
const LOSS_TOOLS = ["act", "form_fill", "wait_for"];

export function endForTab(tabId: number, error: ProtocolError): void {
  for (const [call, { tabId: on, flight }] of [...openRequests]) {
    if (on === tabId && LOSS_TOOLS.includes(call.tool)) flight.finish({ error });
  }
}

// The tools that a blocked load of their tab ends (spec 17.4, Policy files and block lists,
// item 9): a navigation that a block rule stopped gives site_blocked to the open call. Only a
// call that reached its handler can have started the load, so a call that still waits on the
// chain runs its own checks later. navigate meets the same load as a Page.navigate reply with
// net::ERR_BLOCKED_BY_CLIENT, and it gives navigate_failed only after its settle wait, so
// site_blocked comes first. A wait_for with `until: user_done` waits on, because the person has
// control of the tab, as the step `block` lets it pass. A form_fill ends as an act (AM50).
const BLOCK_TOOLS = ["act", "form_fill", "navigate", "wait_for"];

export function endForBlock(tabId: number, error: ProtocolError): void {
  for (const [call, { tabId: on, flight, ran }] of [...openRequests]) {
    const ends = BLOCK_TOOLS.includes(call.tool) && call.args.until !== "user_done";
    if (on === tabId && ran && ends) flight.finish({ error });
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

// A closed tab opens no tab, and its downloads take no time from its calls.
export function forgetActionEnd(tabId: number): void {
  actionEnds.delete(tabId);
  downloadEnds.delete(tabId);
}

// The tab of a request for the download rules: its tab_id, or the new tab of a tab_open.
function downloadTabOf(open: OpenRequest): number | null {
  return open.tabId ?? open.downloadTab ?? null;
}

// tab_open names its new tab after the join, so a download of the load of that tab finds the
// call (spec 17.4, Downloads, item 6).
export function nameDownloadTab(call: ToolCall, tabId: number): void {
  const open = openRequests.get(call);
  if (open !== undefined) open.downloadTab = tabId;
}

// The open act, navigate, and tab_open requests of the client on the tab that reached their
// handler and have no answer yet, oldest first (spec 17.4, Downloads, item 5).
export function downloadCalls(tabId: number, client: string): ToolCall[] {
  return [...openRequests]
    .filter(
      ([call, open]) =>
        call.client === client &&
        open.ran &&
        !open.flight.finished() &&
        DOWNLOAD_TOOLS.includes(call.tool) &&
        downloadTabOf(open) === tabId,
    )
    .map(([call]) => call);
}

// The time left until the call limit of an open call, 0 for a call that is not open. A
// response that waits for the prompt of its download waits no longer than this, so it goes
// out within the call limit and before the request limit of the daemon (35 seconds).
export function callTimeLeft(call: ToolCall): number {
  const open = openRequests.get(call);
  return open === undefined ? 0 : Math.max(0, open.flight.deadline - Date.now());
}

// The time at the answer of the last act, navigate, or tab_open on the tab that reached its
// handler, for the fallback signal of a download (spec 17.4, Downloads, item 1).
export function lastDownloadEnd(tabId: number): number | undefined {
  return downloadEnds.get(tabId);
}

// The result of an act, a navigate, or a tab_open is decided at `at`, the end of the quiet
// limit of the quiet wait that ends it (quiet.ts, closingWait). From then on the call takes no
// download of its tab, also while it is still open (spec 17.4, Downloads, item 11; #333).
export function decideAt(call: ToolCall, at: number): void {
  const open = openRequests.get(call);
  if (open !== undefined) open.decidedAt = at;
}

// True for an open call whose result was decided at `at`, as the time of onCreated of a
// download.
export function isDecided(call: ToolCall, at: number): boolean {
  const decidedAt = openRequests.get(call)?.decidedAt;
  return decidedAt !== undefined && at >= decidedAt;
}

// The send of the response of a call: the events of a download that the call holds go out
// after it, so they come with the next result (spec 17.4, Downloads, item 11). A call that this
// worker does not know gives a settled promise.
export function responseSent(call: ToolCall): Promise<void> {
  return responses.get(call)?.sent ?? Promise.resolve();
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

// The response of a call. The prompt of a held download goes on a success response when its
// claim lets it, and after any other response the claim goes out as download_pending (spec
// 17.4, Downloads, item 5). A response with `ok: false` and `prompt` is the only one whose
// action did not run, so each other response ends the grants of the call: on the store chain
// before the send, so a request after this response finds no grant that it used (spec 17.4,
// Grant and kept answer, item 3).
function answerCall(call: ToolCall, answer: Answer, send: Send, held?: { claim: DownloadClaim; prompt: Prompt }): void {
  const carried = held !== undefined && "result" in answer && held.claim.carry();
  const given = carried && "result" in answer ? { ...answer, prompt: held.prompt } : answer;
  const response = responseTo(call.id, call.client, withSentCdp(given, call), call.grants);
  if (call.masked === true) response.masked = true;
  if (response.ok || !("prompt" in response)) endGrants(call.grants ?? []).catch(console.error);
  emit({ phase: "end", call, response });
  send(response);
  responses.get(call)?.settle();
  if (held !== undefined && !carried) held.claim.release();
}

// The end times that the new-tab rule and the download rules read, for a request that
// reached its handler.
function noteEnd(call: ToolCall, open: OpenRequest | undefined): void {
  if (open === undefined || !open.ran) return;
  const now = Date.now();
  if (open.tabId !== null && ACTION_TOOLS.includes(call.tool)) actionEnds.set(open.tabId, now);
  const tabId = downloadTabOf(open);
  if (tabId !== null && DOWNLOAD_TOOLS.includes(call.tool)) downloadEnds.set(tabId, now);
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
  let settle!: () => void; // The executor runs at once, so this is set.
  const sent = new Promise<void>((resolve) => {
    settle = resolve;
  });
  responses.set(call, { sent, settle });

  emit({ phase: "start", call });
  // A call with a held download answers when the prompt of the hold is there, so its
  // response can carry it.
  const flight = arm(
    (answer) => {
      noteEnd(call, openRequests.get(call));
      openRequests.delete(call);
      const claim = call.download;
      if (claim === undefined) {
        answerCall(call, answer, send);
        return;
      }
      void claim.prompt.then((prompt) => answerCall(call, answer, send, prompt === null ? undefined : { claim, prompt }));
    },
    () => ({ error: timeoutError("tool", call.tool) }),
  );
  const open: OpenRequest = { tabId: onTab, flight, ran: false, chained: false };
  openRequests.set(call, open);

  const daemon = daemonVersion(frame, client);
  if (daemon !== PROTOCOL_VERSION) {
    flight.finish({ error: mismatchError(daemon, daemonRelease(client), PROTOCOL_VERSION) });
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
    open.chained = true;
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
  // A missing id is "", which no request has (handleRequest drops it).
  if (name === "cancel") {
    cancelRequest(client, text(objectOf(frame.args).id));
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

// The versions are read first, before any other field of the hello, so a hello of a
// later build with a new or changed field still gives protocol_mismatch (spec 17.6, S3).
function handleHello(frame: Record<string, unknown>, client: string): void {
  const versions = { protocol: versionOf(frame.protocol_version), release: text(frame.lba_version) };
  helloVersions.set(client, versions);
  for (const hook of helloHooks) runHook(hook, { client, lists: frame.lists });
  // The record gets the versions of this one read, so the panel shows a skew for each
  // hello whose calls the check refuses, also one with a malformed protocol_version.
  const hello = { ...frame, protocol_version: versions.protocol, lba_version: versions.release };
  upsertClient(client, hello as unknown as EventHelloDaemon)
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
