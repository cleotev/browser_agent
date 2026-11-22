// The worker side of the bind prompt and of the profile pick. The record in storage
// is the prompt and the pages only show it, so a worker stop loses nothing (spec
// 17.1, Bind). Only the map of panel ports is in memory, and a panel rebuilds it
// when it reconnects. The pick keeps no worker state: the panel owns its wait (spec
// 17.3, Profile pick, item 12).

import type { ControlCall } from "./dispatch.js";
import { ToolError, onChain } from "./dispatch.js";
import { sendEvent } from "./native.js";
import type { ControlBindPrompt } from "./proto.js";
import type {
  BindPickMessage,
  PromptAnswerMessage,
  PromptRecord,
  PromptWaiter,
  Prompts,
} from "./store.js";
import {
  PANEL_PORT_PREFIX,
  ensureBrowserId,
  getPromptWindow,
  getPrompts,
  hasLiveClient,
  labelOk,
  setPromptWindow,
  updatePrompts,
} from "./store.js";

const PROMPT_WIDTH = 420;
const PROMPT_HEIGHT = 320;
const WAKE_GRACE_MS = 2_000; // Longer than the 1 second panel reconnect.

const BIND_TEXT_ARGS = ["label", "profile_directory", "client_name", "client_path"] as const;

type BindArgs = ControlBindPrompt["args"];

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

async function openPrompt(args: BindArgs, waiter: PromptWaiter): Promise<void> {
  const { browser_id, label, profile_directory } = args;
  const panel = await focusedPanel();
  const place: Pick<PromptRecord, "surface" | "panel_window_id"> =
    panel === null ? { surface: "window" } : { surface: "panel", panel_window_id: panel };
  const record: PromptRecord = { label, profile_directory, waiters: [waiter], ...place };
  await updatePrompts((prompts) => ({ ...prompts, [browser_id]: record }));
  if (panel !== null) return;
  try {
    await showWindow();
  } catch (thrown) {
    await removePrompts([browser_id]);
    throw thrown;
  }
}

async function joinPrompt(id: string, record: PromptRecord, waiter: PromptWaiter): Promise<void> {
  if (!record.waiters.some(({ client }) => client === waiter.client)) {
    const waiters = [...record.waiters, waiter];
    await updatePrompts((prompts) => ({ ...prompts, [id]: { ...record, waiters } }));
  }
  if (onWindow(record)) await showWindow();
}

function badArgs(need: string): ToolError {
  return new ToolError({
    code: "bad_args",
    message: `bind_prompt needs ${need}`,
    fix: "Send bind_prompt with the args in the schema.",
    source: "builtin",
  });
}

// A join would write a record for a directory that the prompt does not show (rule
// R1). otherDirOpen in the daemon is the same refusal for a run of its own.
function otherDirOpen({ label, profile_directory }: PromptRecord): ToolError {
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

// It ends when the prompt shows. The answer goes out later as a bind_result.
export async function handleBindPrompt(call: ControlCall): Promise<void> {
  checkBind(call);
  const args = call.args as unknown as BindArgs;
  const { client_name, client_path } = args;
  const waiter = { client: call.client, client_name, client_path };
  await inOrder(async () => {
    const existing = (await getPrompts())[args.browser_id];
    if (existing === undefined) await openPrompt(args, waiter);
    else if (existing.profile_directory !== args.profile_directory) throw otherDirOpen(existing);
    else await joinPrompt(args.browser_id, existing, waiter);
  });
}

function withoutClient(prompts: Prompts, client: string): Prompts {
  const kept: Prompts = {};
  for (const [id, record] of Object.entries(prompts)) {
    const waiters = record.waiters.filter((waiter) => waiter.client !== client);
    if (waiters.length > 0) kept[id] = { ...record, waiters };
  }
  return kept;
}

// `prompt_window` stays, so the window shows the withdrawn state and a new prompt
// can reuse it.
export function withdrawClient(client: string): Promise<void> {
  return inOrder(async () => {
    const waiting = (record: PromptRecord): boolean =>
      record.waiters.some((waiter) => waiter.client === client);
    if (idsWhere(await getPrompts(), waiting).length === 0) return;
    await updatePrompts((prompts) => withoutClient(prompts, client));
  });
}

// The directory lets a daemon drop the answer to a prompt that it did not join.
function sendAnswer(browser_id: string, record: PromptRecord, answer: "confirmed" | "declined"): boolean {
  const { profile_directory } = record;
  return sendEvent({ name: "bind_result", browser_id, profile_directory, answer });
}

// A closed window that shows a live prompt is a decline. With no port the send
// fails and the record still goes, because nothing shows it now.
export function handleWindowRemoved(windowId: number): Promise<void> {
  return inOrder(async () => {
    if ((await getPromptWindow()) !== windowId) return;
    await setPromptWindow(null);
    const prompts = await getPrompts();
    const declined = idsWhere(prompts, onWindow);
    if (declined.length === 0) return;
    for (const browser_id of declined) sendAnswer(browser_id, prompts[browser_id], "declined");
    await removePrompts(declined);
  });
}

// Stop closes every open prompt as a decline (spec 17.3, Stop, item 2). With no port
// the send fails and the record still goes, because nothing shows it now.
export function declineAll(): Promise<void> {
  return inOrder(async () => {
    const prompts = await getPrompts();
    const declined = Object.keys(prompts);
    if (declined.length === 0) return;
    for (const browser_id of declined) sendAnswer(browser_id, prompts[browser_id], "declined");
    await closeWindowIfDone(await removePrompts(declined));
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

// With no port the send fails and the record stays, so the user can answer again.
async function answerPrompt({ browser_id, answer }: PromptAnswerMessage): Promise<void> {
  const record = (await getPrompts())[browser_id];
  if (record === undefined) return; // The first answer won.
  if (!sendAnswer(browser_id, record, answer)) return;
  const rest = await removePrompts([browser_id]);
  if (onWindow(record)) await closeWindowIfDone(rest);
}

function isAnswer(message: unknown): message is PromptAnswerMessage {
  const { type, browser_id, answer } = (message ?? {}) as Partial<PromptAnswerMessage>;
  return (
    type === "prompt_answer" &&
    typeof browser_id === "string" &&
    browser_id !== "" &&
    (answer === "confirmed" || answer === "declined")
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
