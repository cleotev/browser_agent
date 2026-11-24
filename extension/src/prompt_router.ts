// The worker side of the prompts and of the profile pick. The record in storage is the
// prompt and the pages only show it, so a worker stop loses nothing (spec 17.1, Bind; 17.4,
// Response with a prompt). Only the map of panel ports is in memory, and a panel rebuilds
// it when it reconnects. Each kind has the one record form of prompts.ts, and each end of a
// record is here (spec 17.4, Stop, exit, and several prompts, and Teardown and failure): an
// answer, Stop, client_gone, a closed prompt window, a closed tab or a tab that left its
// set, a replaced tab, a worker start, and a port loss. The pick keeps no worker state: the
// panel owns its wait (spec 17.3, Profile pick, item 12).

import type { ControlCall } from "./dispatch.js";
import { ToolError, onChain, stoppedError, unknownTabError } from "./dispatch.js";
import { dropAllGrants, dropClientGrants, keepAnswers, keptFor } from "./grants.js";
import type { TabDrop } from "./group_lost.js";
import type { OutboundEvent, TeardownReason } from "./native.js";
import { sendEvent } from "./native.js";
import type { ControlBindPrompt, Prompt, PromptChoice, ProtocolError } from "./proto.js";
import { PROMPT_CHOICES } from "./proto.js";
import type {
  Ask,
  PromptAnswerMessage,
  PromptOutcome,
  PromptRecord,
  PromptWaiter,
  Prompts,
  RecordFields,
} from "./prompts.js";
import { askFields, bindBrowserId, kindRules, promptKey, recordById, withWaiter, wirePrompt } from "./prompts.js";
import type { TabReplace } from "./replace.js";
import { endPromptCalls, markClientLost } from "./ring.js";
import type { BindPickMessage, KeptAnswer } from "./store.js";
import {
  PANEL_PORT_PREFIX,
  UNKNOWN_CLIENT,
  ensureBrowserId,
  getClients,
  getPromptWindow,
  getPrompts,
  hasLiveClient,
  isStopped,
  labelOk,
  ownerOf,
  setPromptWindow,
  updatePrompts,
} from "./store.js";

const PROMPT_WIDTH = 420;
const PROMPT_HEIGHT = 320;
const WAKE_GRACE_MS = 2_000; // Longer than the 1 second panel reconnect.

const BIND_TEXT_ARGS = ["label", "profile_directory", "client_name", "client_path"] as const;

type BindArgs = ControlBindPrompt["args"];
type BindShow = Pick<BindArgs, "label" | "profile_directory">;
type ResultEvent = Extract<OutboundEvent, { name: "prompt_result" }>;

// The waiter of a request: the client, the hash of its call, and its tab. The router adds
// the name and the path of the client from its hello.
export type WaiterId = Pick<PromptWaiter, "client" | "call" | "tab_id">;

const STOPPED: PromptOutcome = { answer: "stopped" };
const DECLINE: PromptOutcome = { answer: "decline" };

// One chain, because a step mixes storage calls and window calls.
const chains = new Map<string, Promise<unknown>>();

// The listeners change this in their own turn, so a step always sees the truth.
const panelPorts = new Map<number, chrome.runtime.Port>();

function inOrder<T>(step: () => Promise<T>): Promise<T> {
  return onChain(chains, "prompts", step);
}

function idsWhere(prompts: Prompts, matches: (record: PromptRecord) => boolean): string[] {
  return Object.keys(prompts).filter((id) => matches(prompts[id]));
}

const onWindow = ({ surface }: PromptRecord): boolean => surface === "window";
const onPanel = ({ surface }: PromptRecord): boolean => surface === "panel";

function panelLost(record: PromptRecord): boolean {
  const id = record.panel_window_id;
  return onPanel(record) && (id === undefined || !panelPorts.has(id));
}

function removePrompts(ids: string[]): Promise<Prompts> {
  return updatePrompts((prompts) =>
    Object.fromEntries(Object.entries(prompts).filter(([id]) => !ids.includes(id))),
  );
}

async function panelOpen(): Promise<boolean> {
  const contexts = await chrome.runtime.getContexts({ contextTypes: ["SIDE_PANEL"] });
  return contexts.length > 0;
}

// The context check catches a panel that closed before its port did.
async function focusedPanel(): Promise<number | null> {
  try {
    const [open, focused] = await Promise.all([panelOpen(), chrome.windows.getLastFocused()]);
    const { id } = focused;
    return open && id !== undefined && panelPorts.has(id) ? id : null;
  } catch (thrown) {
    console.error(thrown);
    return null;
  }
}

async function liveWindow(): Promise<number | null> {
  const id = await getPromptWindow();
  if (id === null) return null;
  try {
    await chrome.windows.get(id);
    return id;
  } catch {
    return null;
  }
}

async function openWindow(): Promise<void> {
  const opened = await chrome.windows.create({
    type: "popup",
    url: chrome.runtime.getURL("prompt.html"),
    width: PROMPT_WIDTH,
    height: PROMPT_HEIGHT,
  });
  await setPromptWindow(opened?.id ?? null);
}

async function showWindow(): Promise<void> {
  const id = await liveWindow();
  if (id === null) await openWindow();
  else await chrome.windows.update(id, { focused: true });
}

async function moveLostPanels(): Promise<void> {
  const lost = idsWhere(await getPrompts(), panelLost);
  if (lost.length === 0) return;
  await updatePrompts((prompts) => {
    const moved = { ...prompts };
    for (const id of lost) {
      const { panel_window_id: _, ...record } = prompts[id];
      moved[id] = { ...record, surface: "window" };
    }
    return moved;
  });
  await showWindow();
}

// A new record of any kind, on the panel of the focused window or in the prompt window.
async function openPrompt(fields: RecordFields, waiter: PromptWaiter): Promise<PromptRecord> {
  const panel = await focusedPanel();
  const place: Pick<PromptRecord, "surface" | "panel_window_id"> =
    panel === null ? { surface: "window" } : { surface: "panel", panel_window_id: panel };
  const record: PromptRecord = {
    id: crypto.randomUUID(),
    ...fields,
    opened_at: Date.now(),
    waiters: [waiter],
    ...place,
  };
  await updatePrompts((prompts) => ({ ...prompts, [record.key]: record }));
  if (panel !== null) return record;
  try {
    await showWindow();
  } catch (thrown) {
    await removePrompts([record.key]);
    throw thrown;
  }
  return record;
}

// A join keeps the id, the key, and the place in the queue. A waiter that is there already
// writes nothing (R15).
async function joinPrompt(record: PromptRecord, waiter: PromptWaiter): Promise<PromptRecord> {
  const joined = withWaiter(record, waiter);
  if (joined !== record) await updatePrompts((prompts) => ({ ...prompts, [record.key]: joined }));
  if (onWindow(record)) await showWindow();
  return joined;
}

async function waiterOf({ client, call, tab_id }: WaiterId): Promise<PromptWaiter> {
  const known = (await getClients())[client];
  return {
    client,
    client_name: known?.client_name ?? UNKNOWN_CLIENT,
    client_path: known?.client_path ?? "",
    ...(call === undefined ? {} : { call }),
    ...(tab_id === undefined ? {} : { tab_id }),
  };
}

// An ask opens the record of its key or joins it. While the agent is stopped it opens
// nothing: Stop closed each record, and no request runs. The tab of the waiter must still
// be in the set of its client: a tab that left after the step owner ran its drop hook
// already, and the hook of a later drop comes after this step on the chain, so it finds
// the waiter.
async function openOrJoin(fields: RecordFields, id: WaiterId): Promise<PromptRecord> {
  if (await isStopped()) throw new ToolError(stoppedError());
  if (id.tab_id !== undefined && (await ownerOf(id.tab_id)) !== id.client) {
    throw new ToolError(unknownTabError(id.tab_id));
  }
  const waiter = await waiterOf(id);
  const existing = (await getPrompts())[fields.key];
  return existing === undefined ? openPrompt(fields, waiter) : joinPrompt(existing, waiter);
}

// The prompt of a check (checks/pipeline.ts): a request that meets an open key joins it and
// gets the same id (spec 17.4, The wait, item 3), and a second send of a waiter gets the
// same id and adds no waiter (R15). `kept` looks up the kept answer of the request again on
// this chain, so an answer that ended the record after the first lookup of the check gives
// its grant or its kept decline, and opens no new prompt.
export function askPrompt(
  ask: Ask,
  waiter: WaiterId,
  kept: () => Promise<KeptAnswer | null> = async () => null,
): Promise<Prompt | KeptAnswer> {
  return inOrder(async () => (await kept()) ?? wirePrompt(await openOrJoin(askFields(ask), waiter)));
}

// A prompt with no waiting request, as a download that starts after the checks of its
// call or after the call returned (#260). The waiter has the client and no call, so an
// answer keeps no grant for it. It gives the prompt id.
export function openFor(client: string, ask: Ask): Promise<string> {
  return inOrder(async () => (await openOrJoin(askFields(ask), { client })).id);
}

function badArgs(need: string): ToolError {
  return new ToolError({
    code: "bad_args",
    message: `bind_prompt needs ${need}`,
    fix: "Send bind_prompt with the args in the schema.",
    source: "builtin",
  });
}

function bindShow({ show }: PromptRecord): BindShow {
  return show as BindShow;
}

// A join would write a record for a directory that the prompt does not show (rule
// R1). otherDirOpen in the daemon is the same refusal for a run of its own.
function otherDirOpen(record: PromptRecord): ToolError {
  const { label, profile_directory } = bindShow(record);
  const dir = JSON.stringify(profile_directory);
  return new ToolError({
    code: "ambiguous_browser",
    message: `the browser has an open prompt for another profile: ${JSON.stringify(label)} in profile ${dir}`,
    fix: `Ask the user to answer the prompt for profile ${dir} in Chrome, then call browser_launch again.`,
    source: "builtin",
  });
}

function checkBind({ client, args }: ControlCall): void {
  if (client === "") throw badArgs("a client");
  if (typeof args.browser_id !== "string" || args.browser_id === "") {
    throw badArgs("a browser_id");
  }
  const bad = BIND_TEXT_ARGS.find((name) => typeof args[name] !== "string");
  if (bad !== undefined) throw badArgs(`text in ${bad}`);
}

// It ends when the prompt shows. The answer goes out later as a bind_result. The record
// is the kind `bind` with the key `bind:<browser_id>` (spec 17.4, Storage).
export async function handleBindPrompt(call: ControlCall): Promise<void> {
  checkBind(call);
  const { browser_id, label, profile_directory, client_name, client_path } = call.args as unknown as BindArgs;
  const waiter = { client: call.client, client_name, client_path };
  const fields: RecordFields = {
    kind: "bind",
    key: promptKey("bind", browser_id),
    rules: [],
    source: "builtin",
    show: { label, profile_directory },
  };
  await inOrder(async () => {
    const existing = (await getPrompts())[fields.key];
    if (existing === undefined) await openPrompt(fields, waiter);
    else if (bindShow(existing).profile_directory !== profile_directory) throw otherDirOpen(existing);
    else await joinPrompt(existing, waiter);
  });
}

// A record that loses its last waiter goes, unless its kind keeps it for the person.
function keeps(record: PromptRecord, waiters: PromptWaiter[]): boolean {
  return waiters.length > 0 || kindRules(record.kind).keepAtClientGone === true;
}

function withoutClient(prompts: Prompts, client: string): Prompts {
  const kept: Prompts = {};
  for (const [key, record] of Object.entries(prompts)) {
    const waiters = record.waiters.filter((waiter) => waiter.client !== client);
    if (keeps(record, waiters)) kept[key] = waiters.length === record.waiters.length ? record : { ...record, waiters };
  }
  return kept;
}

// client_gone: the grants, the kept declines, and the waiters of the client go, and a
// record with no waiter left goes with no event, unless its kind has keepAtClientGone. The
// waiting log rows of the client become lost, because no event ends them (R17).
// `prompt_window` stays, so the window shows the withdrawn state and a new prompt can
// reuse it.
export function withdrawClient(client: string): Promise<void> {
  return inOrder(async () => {
    await dropClientGrants(client);
    await markClientLost(client);
    const waiting = (record: PromptRecord): boolean =>
      record.waiters.some((waiter) => waiter.client === client);
    if (idsWhere(await getPrompts(), waiting).length === 0) return;
    await updatePrompts((prompts) => withoutClient(prompts, client));
  });
}

// The directory lets a daemon drop the answer to a prompt that it did not join.
function sendBindAnswer(record: PromptRecord, answer: "confirmed" | "declined"): boolean {
  const { profile_directory } = bindShow(record);
  return sendEvent({ name: "bind_result", browser_id: bindBrowserId(record), profile_directory, answer });
}

// The error of a person's decline, or none for an allow and for a kind with no declined.
function personError(record: PromptRecord, outcome: PromptOutcome): ProtocolError | undefined {
  return outcome.answer === "decline" ? kindRules(record.kind).declined?.(record) : undefined;
}

// A press, a close of the prompt window, or Stop, before the record goes. An allow that is
// good for one call writes one grant for each waiter with a call, and a decline with an
// error writes one kept decline for each (R14). Stop keeps nothing. The writes come before
// the event, so the second send of the daemon finds them, and onAnswer comes before it too.
async function beforeEnd(record: PromptRecord, outcome: PromptOutcome, error: ProtocolError | undefined): Promise<void> {
  const rules = kindRules(record.kind);
  const now = Date.now();
  if (outcome.answer === "allow" && rules.grants?.(outcome) === true) {
    await keepAnswers(keptFor(record, now, outcome.pick === undefined ? {} : { pick: outcome.pick }));
  } else if (outcome.answer === "decline" && error !== undefined) {
    await keepAnswers(keptFor(record, now, { error }));
  }
  try {
    await rules.onAnswer?.(record, outcome);
  } catch (thrown) {
    console.error(thrown);
  }
}

// One prompt_result with no client, so each daemon gets it (spec 17.4, The answer). Only
// the allow of a site record has `choice`.
function resultEvent(record: PromptRecord, outcome: PromptOutcome, error: ProtocolError | undefined): ResultEvent {
  const choice = record.kind === "site" && outcome.answer === "allow" ? outcome.choice : undefined;
  return {
    name: "prompt_result",
    prompt: record.id,
    answer: outcome.answer,
    ...(choice === undefined ? {} : { choice }),
    ...(error === undefined ? {} : { error }),
  } as ResultEvent;
}

// After the record went, so a request after the event meets no record of it. With no port
// the send fails, and each waiting call of a daemon ended with no_browser already.
async function afterEnd(record: PromptRecord, outcome: PromptOutcome, error: ProtocolError | undefined): Promise<void> {
  sendEvent(resultEvent(record, outcome, error));
  await endPromptCalls(record.id, outcome.answer, error);
}

// A closed window that shows a live prompt is a decline of the person, and so a kept
// decline for a kind with a declined error (spec 17.4, Prompt page, item 4). A bind sends
// bind_result declined, as in M1. With no port the send fails and the record still goes,
// because nothing shows it now.
export function handleWindowRemoved(windowId: number): Promise<void> {
  return inOrder(async () => {
    if ((await getPromptWindow()) !== windowId) return;
    await setPromptWindow(null);
    const declined = Object.values(await getPrompts()).filter(onWindow);
    if (declined.length === 0) return;
    const ends: [PromptRecord, ProtocolError | undefined][] = [];
    for (const record of declined) {
      if (record.kind === "bind") {
        sendBindAnswer(record, "declined");
        continue;
      }
      const error = personError(record, DECLINE);
      await beforeEnd(record, DECLINE, error);
      ends.push([record, error]);
    }
    await removePrompts(declined.map(({ key }) => key));
    for (const [record, error] of ends) await afterEnd(record, DECLINE, error);
  });
}

// Stop closes every open prompt (spec 17.4, Stop, exit, and several prompts, item 1): each
// kind but bind gets prompt_result stopped with the error of stoppedError, and bind gets
// bind_result declined, as in M2.1. Each grant and kept decline goes. With no port the send
// fails and the record still goes, because nothing shows it now.
export function stopPrompts(): Promise<void> {
  return inOrder(async () => {
    const records = Object.values(await getPrompts());
    const error = stoppedError();
    for (const record of records) {
      if (record.kind === "bind") sendBindAnswer(record, "declined");
      else await beforeEnd(record, STOPPED, error);
    }
    await dropAllGrants();
    if (records.length === 0) return;
    const rest = await removePrompts(records.map(({ key }) => key));
    for (const record of records) if (record.kind !== "bind") await afterEnd(record, STOPPED, error);
    await closeWindowIfDone(rest);
  });
}

function withoutTab(prompts: Prompts, tabId: number): { prompts: Prompts; ended: PromptRecord[] } {
  const next: Prompts = {};
  const ended: PromptRecord[] = [];
  for (const [key, record] of Object.entries(prompts)) {
    const waiters = record.waiters.filter((waiter) => waiter.tab_id !== tabId);
    if (waiters.length === record.waiters.length) next[key] = record;
    else if (keeps(record, waiters)) next[key] = { ...record, waiters };
    else ended.push(record);
  }
  return { prompts: next, ended };
}

// A tab that left its agent set: a close, a tab_close, or a leave of reconcile (R17; the
// hook onTabDropped of group_lost.ts). Each waiter of the tab goes. A record with no waiter
// left goes with prompt_result decline and unknown_tab, and its waiting calls end with it.
// A record that keeps another waiter sends nothing: the daemon of the removed waiter learns
// unknown_tab from the step owner at its next send (R15).
export function dropTabWaiters({ tabId }: Pick<TabDrop, "tabId">): Promise<void> {
  return inOrder(async () => {
    const onTab = (record: PromptRecord): boolean => record.waiters.some((waiter) => waiter.tab_id === tabId);
    if (idsWhere(await getPrompts(), onTab).length === 0) return;
    let ended: PromptRecord[] = [];
    await updatePrompts((prompts) => {
      const left = withoutTab(prompts, tabId);
      ended = left.ended;
      return left.prompts;
    });
    const error = unknownTabError(tabId);
    for (const record of ended) await afterEnd(record, DECLINE, error);
  });
}

// A replaced tab (R17, D78): each waiter of the old id gets the new id. The record, its id,
// and its place in the queue stay.
export function moveWaiters({ added, removed }: TabReplace): Promise<void> {
  return inOrder(async () => {
    const onTab = (record: PromptRecord): boolean => record.waiters.some((waiter) => waiter.tab_id === removed);
    if (idsWhere(await getPrompts(), onTab).length === 0) return;
    const moved = (waiter: PromptWaiter): PromptWaiter =>
      waiter.tab_id === removed ? { ...waiter, tab_id: added } : waiter;
    await updatePrompts((prompts) =>
      Object.fromEntries(
        Object.entries(prompts).map(([key, record]) => [
          key,
          onTab(record) ? { ...record, waiters: record.waiters.map(moved) } : record,
        ]),
      ),
    );
  });
}

// A worker start and a port loss empty the tab sets (A22, A31): each grant and kept decline
// goes, and each record but a bind and a kind with keepAtClientGone goes, with no
// prompt_result, because the host link dropped and each waiting call of a daemon ended
// with no_browser (A33). The records that stay keep their surface, and recheckPrompts
// shows them again after a worker start. markCallsLost ends the waiting log rows.
// runTeardown never passes `stop`; the check keeps this hook right if that changes.
export async function teardownPrompts(reason: TeardownReason): Promise<void> {
  if (reason === "stop") return;
  await inOrder(async () => {
    await dropAllGrants();
    const gone = idsWhere(
      await getPrompts(),
      (record) => record.kind !== "bind" && kindRules(record.kind).keepAtClientGone !== true,
    );
    if (gone.length > 0) await removePrompts(gone);
  });
}

function panelWindow(name: string): number | null {
  if (!name.startsWith(PANEL_PORT_PREFIX)) return null;
  const id = name.slice(PANEL_PORT_PREFIX.length);
  return /^\d+$/.test(id) ? Number(id) : null;
}

// A window with a newer port keeps its prompt when an older port closes.
export function handlePanelConnect(port: chrome.runtime.Port): void {
  const windowId = panelWindow(port.name);
  if (windowId === null) return;
  panelPorts.set(windowId, port);
  port.onDisconnect.addListener(() => {
    if (panelPorts.get(windowId) !== port) return;
    panelPorts.delete(windowId);
    inOrder(moveLostPanels).catch(console.error);
  });
}

// The id clears first, so a bind that lands before onRemoved opens a new window and
// does not attach to this closing one.
async function closeWindowIfDone(prompts: Prompts): Promise<void> {
  if (idsWhere(prompts, onWindow).length > 0) return;
  const id = await getPromptWindow();
  if (id === null) return;
  await setPromptWindow(null);
  chrome.windows.remove(id).catch(console.error);
}

// `choice` is there only for the allow of a site record, and `pick` only for the allow of
// a tab_add record (spec 17.4, Prompt page, item 3).
function fits({ kind }: PromptRecord, { answer, choice, pick }: PromptAnswerMessage): boolean {
  const allow = answer === "allow";
  return (choice !== undefined) === (allow && kind === "site") && (pick !== undefined) === (allow && kind === "tab_add");
}

// A bind keeps its record when the send fails with no port, so the user can answer again.
async function answerBind(record: PromptRecord, answer: PromptAnswerMessage["answer"]): Promise<void> {
  if (!sendBindAnswer(record, answer === "allow" ? "confirmed" : "declined")) return;
  const rest = await removePrompts([record.key]);
  if (onWindow(record)) await closeWindowIfDone(rest);
}

// A message for no open record, or with a field that its record does not take, changes
// nothing. The first answer wins, because it removes the record.
async function answerPrompt(message: PromptAnswerMessage): Promise<void> {
  const record = recordById(await getPrompts(), message.id);
  if (record === undefined || !fits(record, message)) return;
  if (record.kind === "bind") return answerBind(record, message.answer);
  const { answer, choice, pick } = message;
  const outcome: PromptOutcome = { answer, ...(choice === undefined ? {} : { choice }), ...(pick === undefined ? {} : { pick }) };
  const error = personError(record, outcome);
  await beforeEnd(record, outcome, error);
  const rest = await removePrompts([record.key]);
  await afterEnd(record, outcome, error);
  if (onWindow(record)) await closeWindowIfDone(rest);
}

function isAnswer(message: unknown): message is PromptAnswerMessage {
  const { type, id, answer, choice, pick } = (message ?? {}) as Partial<Record<keyof PromptAnswerMessage, unknown>>;
  return (
    type === "prompt_answer" &&
    typeof id === "string" &&
    id !== "" &&
    (answer === "allow" || answer === "decline") &&
    (choice === undefined || PROMPT_CHOICES.includes(choice as PromptChoice)) &&
    (pick === undefined || Number.isInteger(pick))
  );
}

function isPick(message: unknown): message is BindPickMessage {
  const { type, profile_directory, label } = (message ?? {}) as Partial<BindPickMessage>;
  return (
    type === "bind_pick" &&
    typeof profile_directory === "string" &&
    profile_directory !== "" &&
    typeof label === "string" &&
    labelOk(label)
  );
}

// With no live client no daemon reads the pick, so nothing goes out (spec 17.3,
// Profile pick, item 5). The event names only the three fields, so a message key
// such as client never reaches the host.
async function sendPick({ profile_directory, label }: BindPickMessage): Promise<void> {
  if (!(await hasLiveClient())) return;
  const browser_id = await ensureBrowserId();
  sendEvent({ name: "bind_pick", browser_id, profile_directory, label });
}

// The onMessage handler of the prompts: a prompt answer or a profile pick. It returns
// nothing, because a sendMessage waits on a listener that returns true.
export function handlePromptMessage(message: unknown): void {
  if (isAnswer(message)) inOrder(() => answerPrompt(message)).catch(console.error);
  else if (isPick(message)) sendPick(message).catch(console.error);
}

function afterGrace(step: () => Promise<void>): void {
  setTimeout(() => {
    inOrder(step).catch(console.error);
  }, WAKE_GRACE_MS);
}

// A live window is left alone, so a worker wake does not take the focus.
async function reopenWindow(): Promise<void> {
  if (idsWhere(await getPrompts(), onWindow).length === 0) return;
  if ((await liveWindow()) === null) await openWindow();
}

async function panelMayBeOpen(): Promise<boolean> {
  try {
    return await panelOpen();
  } catch (thrown) {
    console.error(thrown);
    return true;
  }
}

// A context cannot name its window, so an open panel gets time to reconnect. A close
// of the window can be what woke this worker, and its onRemoved comes after this
// start. The reopen waits for it, or a new window would take the stored id and the
// close would match nothing and decline nothing.
export async function recheckPrompts(): Promise<void> {
  if (Object.keys(await getPrompts()).length === 0) return;
  afterGrace(async () => {
    await moveLostPanels();
    await reopenWindow();
  });
  await inOrder(async () => {
    if (!(await panelMayBeOpen())) await moveLostPanels();
  });
}
