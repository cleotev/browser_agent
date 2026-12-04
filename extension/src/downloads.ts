// Downloads (spec 17.4, Downloads; section 6, item 2.1; D37 to D40, A20, A22, A29, A31, R1,
// R16 to R18; #283). A DownloadItem names no tab, so a signal ties a download to its agent
// tab. The default signal joins Page.downloadWillBegin of an attached agent tab to the item by
// its url or finalUrl within JOIN_MS, in either order, and two tabs with the same url go by the
// referrer of the item (#283). An agent tab with no debugger link gets the fallback signal: the
// referrer or the url of the item has the origin of the tab, and a call of the tab is open or
// ended, or the tab joined its set, within FALLBACK_MS (ruling R16). It reads the sets only
// after the follow decisions of the origin of the item that run, so the new tab of a
// target=_blank download counts while it still joins its set (#334). A download with no
// signal is the person's: no chrome.downloads method, no prompt, and no event. So is an item
// that is not in progress at onCreated or that started before this worker (WORKER_START), as
// each old item of the history that Chrome sends at its start (#462; the record: part D5 of
// test/acceptance/M4.md).
//
// A held download is paused in onCreated and asked about with a `download` prompt that openFor
// opens. The prompt names the file by the name of the event, else by the local path, which
// can come after the prompt opened (onChanged, #321). The oldest open act, navigate, or
// tab_open of the tab whose result was not decided at onCreated takes the prompt on its
// success response (the claim of dispatch.ts). With no such call, or after an error response,
// download_pending goes out after the responses of the open calls of the tab (at once when
// there is none), and download_done follows at the answer (#333). An allow resumes the item.
// Each other answer, also a closed prompt window and Stop, cancels it and removes and erases
// a file that already landed
// (the J1 record). The record and the held_downloads entry outlive a client_gone, a closed
// source tab, a worker start, and a port loss. The memory of the signals does not outlive a
// worker stop, and an extension reload empties held_downloads while Chrome keeps the item
// paused (Recorded limits; R18): no code here ends such an item.
//
// download_log (#407; spec 17.5, downloads_list): each hold writes an entry in the list of its
// client id, newest first, LOG_MAX at most, before any outward sign of the hold. One search after
// the pause gives its state and its local path, an answer and Stop write the end state through
// endItem, and onChanged writes state and filename, each state by the rules of nextState.
// client_gone drops the list (dropClientLog); a worker start and a port loss keep it.

import { capText, capUrl } from "./caps.js";
import type { WillBegin } from "./cdp.js";
import { isLinked, withinLimit } from "./cdp.js";
import type { DownloadClaim, ToolCall } from "./dispatch.js";
import { ToolError, callTimeLeft, downloadCalls, isDecided, lastDownloadEnd, onChain, responseSent } from "./dispatch.js";
import { sendEvent } from "./native.js";
import type { DownloadState, Prompt } from "./proto.js";
import { openFor, routerStep } from "./prompt_router.js";
import { sameUrl } from "./nav_method.js";
import type { Ask, KindRules, PromptOutcome, PromptRecord } from "./prompts.js";
import { promptKey, ruleFields } from "./prompts.js";
import type { TabReplace } from "./replace.js";
import { promptSite, siteKey } from "./site_key.js";
import { pageHeader, readTab } from "./tab_read.js";
import type { DownloadLogEntry, HeldDownload, HeldDownloads } from "./store.js";
import {
  STORAGE_KEYS,
  UNKNOWN_CLIENT,
  changeLiveSession,
  changeSession,
  getClients,
  getPrompts,
  getTabSets,
  isGone,
  ownerOf,
} from "./store.js";

// The window of the default signal (D37). The J2 record had the event 0 to 1 ms before
// onCreated.
export const JOIN_MS = 2_000;
// The window of the fallback signal (D37, R16).
export const FALLBACK_MS = 10_000;
// How long the fallback signal waits for the follow decisions that run (#334).
export const FOLLOW_WAIT_MS = 1_000;
// How long navigate waits for the hold after a reply with net::ERR_ABORTED (ruling R1,
// #283): the J2 record had onCreated 1 ms after the reply. A 204 pays it before navigate_failed.
export const DOWNLOAD_WAIT_MS = 1_000;
// How long a response waits for the prompt of a download that its call holds. After it the
// download goes out as events.
export const CLAIM_LIMIT_MS = 5_000;
// The held downloads at most at one time. A page that starts more gets each one past this
// cancelled and erased as at a decline, with no prompt and no event, so the person meets no
// flood of prompts and the event queue of the daemon gets 2 events at most for each held item.
export const HELD_MAX = 10;
// The time that this worker loaded. A download of an agent tab starts after it: a call reaches
// its tab only through the native port of the running worker (#462).
export const WORKER_START = Date.now();

type DoneAnswer = "allowed" | "declined";
type Item = chrome.downloads.DownloadItem;

// The source tab of a download: the tab, its client, the url of the tab when the signal knows
// it, and the file name of the event. `owned` is true when the signal read the owner already.
interface Source {
  tabId: number;
  client: string;
  tabUrl?: string;
  file: string;
  owned: boolean;
}

interface Begun extends WillBegin {
  at: number;
}

interface Follow {
  client: string;
  url: string;
  at: number;
}

// The events of the default signal, the items that wait for a late event, and the joins of
// followed tabs, all in worker memory. Each step drops what is past its window.
let begun: Begun[] = [];
let unjoined: { item: Item; at: number }[] = [];
const follows = new Map<number, Follow>();
// The follow decisions of new tabs that run, with the url of the navigation target, by tab id
// (noteDeciding).
interface Deciding {
  url: string;
  decided: Promise<unknown>;
}
const deciding = new Map<number, Deciding>();
// The local path that onChanged gave each item, by download id, for a prompt that opens after
// it (#321) and for the download_log entry of its hold (#407). An entry stays FALLBACK_MS, more
// than an item waits for its event (JOIN_MS) and for its hold before the prompt opens.
const paths = new Map<number, { path: string; at: number }>();

// One chain for the steps that read and write the held entries with an event, so the events
// of one download keep their order.
const chains = new Map<string, Promise<unknown>>();

function inOrder<T>(step: () => Promise<T>): Promise<T> {
  return onChain(chains, "downloads", step);
}

// --- The claim of an open call

// The download of an open call (dispatch.ts, DownloadClaim). `give` settles the prompt once:
// with the prompt of the hold, with null when no hold happened, or with null at
// CLAIM_LIMIT_MS, or at the call limit when that comes first (`limitMs`). A hold that ends
// after that limit sends the download out as events. `held` settles true at the hold
// (`markHeld`), and false with no hold. `answer` is an answer that came before the response
// decided, and `events` is true once the download went out as events. `after` is the send of
// the response of the call, or of the calls of a late claim (lateClaim): the events go out
// only after it, so they come with the next result (spec 17.4, Downloads, item 11). A claim
// leaves `claims` when nothing more is owed for it.
class Claim implements DownloadClaim {
  readonly held: Promise<boolean>;
  readonly prompt: Promise<Prompt | null>;
  events = false;
  answer?: DoneAnswer;
  #hold!: (held: boolean) => void;
  #settle!: (prompt: Prompt | null) => void;
  #settled = false;
  readonly #timer: ReturnType<typeof setTimeout>;

  constructor(
    readonly id: number,
    public tabId: number,
    readonly client: string,
    limitMs: number,
    readonly after: Promise<void>,
  ) {
    this.held = new Promise((resolve) => {
      this.#hold = resolve;
    });
    this.prompt = new Promise((resolve) => {
      this.#settle = resolve;
    });
    this.#timer = setTimeout(() => this.give(null), limitMs);
  }

  // The item is paused and has its entry. A second settle of `held` changes nothing.
  markHeld(): void {
    this.#hold(true);
  }

  // False when the prompt was settled already.
  give(prompt: Prompt | null): boolean {
    if (this.#settled) return false;
    this.#settled = true;
    clearTimeout(this.#timer);
    this.#hold(prompt !== null);
    this.#settle(prompt);
    return true;
  }

  // No hold happened: the response goes out as it is.
  drop(): void {
    this.give(null);
    claims.delete(this.id);
  }

  // The response carries the prompt, so the answer owes no event.
  carry(): boolean {
    if (this.answer !== undefined || this.events) return false;
    claims.delete(this.id);
    return true;
  }

  release(): void {
    goOut(this);
  }
}

const claims = new Map<number, Claim>(); // By download id.
// The download ids whose hold runs in this worker, from the entry to its prompt id. An entry
// with no prompt id and no running hold lost its hold to a worker stop.
const holding = new Set<number>();
const callClaims = new WeakMap<ToolCall, Claim>();
const claimWaiters = new WeakMap<ToolCall, ((claim: Claim) => void)[]>();

// The oldest open call of the tab with no download of its own and with a result that was not
// decided at `at`, the time of onCreated, takes this one (spec 17.4, Downloads, items 5 and
// 11). With none, the open calls of the tab make a late claim (lateClaim).
function claimFor(item: Item, source: Source, at: number): Claim | undefined {
  const open = downloadCalls(source.tabId, source.client);
  const call = open.find((one) => one.download === undefined && !isDecided(one, at));
  if (call === undefined) return lateClaim(item, source, open);
  const claim = new Claim(item.id, source.tabId, source.client, Math.min(CLAIM_LIMIT_MS, callTimeLeft(call)), responseSent(call));
  call.download = claim;
  callClaims.set(call, claim);
  claims.set(item.id, claim);
  for (const waiter of claimWaiters.get(call) ?? []) waiter(claim);
  claimWaiters.delete(call);
  return claim;
}

// A download that no open call of its tab takes, as one after the result of each is decided
// while Chrome holds the last read of an act (#333), or a second download of a call: no
// response carries it, so its claim settles with no prompt at once, and the hold sends it out
// as events after the responses of those calls (goOut), so the events come with the next
// result. An answer before then goes out with the events. With no open call, the hold sends
// download_pending at once.
function lateClaim(item: Item, source: Source, open: ToolCall[]): Claim | undefined {
  if (open.length === 0) return undefined;
  const after = Promise.all(open.map(responseSent)).then(() => undefined);
  const claim = new Claim(item.id, source.tabId, source.client, 0, after);
  claim.give(null);
  claims.set(item.id, claim);
  return claim;
}

// The hold of a download that the call holds: the item is paused and has its entry, and its
// prompt may still open (the response waits for it). It never settles for a call with none, so
// a handler races it (navigate, tab_open).
export function heldIn(call: ToolCall): Promise<void> {
  return new Promise((resolve) => {
    const onClaim = (claim: Claim): void => {
      claim.held.then((held) => {
        if (held) resolve();
      }, console.error);
    };
    const claim = callClaims.get(call);
    if (claim !== undefined) onClaim(claim);
    else claimWaiters.set(call, [...(claimWaiters.get(call) ?? []), onClaim]);
  });
}

// True when a download of the call is held within `ms` (ruling R1).
export function heldWithin(call: ToolCall, ms: number): Promise<boolean> {
  return withinLimit(heldIn(call), ms);
}

// True when the call claimed a download and its hold happened, once the hold settles. False at
// once for a call with no claim.
export function holdOf(call: ToolCall): Promise<boolean> {
  return callClaims.get(call)?.held ?? Promise.resolve(false);
}

// --- Events and the held entries

// A gone client gets no event (D15).
async function sendPending(tabId: number, client: string): Promise<void> {
  if (await isGone(client)) return;
  sendEvent({ name: "download_pending", tab_id: tabId, client });
}

async function sendDone(tabId: number, client: string, answer: DoneAnswer): Promise<void> {
  if (await isGone(client)) return;
  sendEvent({ name: "download_done", tab_id: tabId, client, answer });
}

// The download of a claim goes out as events after the response of its call (`after`):
// download_pending, the mark on its entry for a worker start, and download_done when the
// answer came first. On the chain, as the answer, so download_done never comes before
// download_pending.
function goOut(claim: Claim): void {
  claim.after
    .then(() =>
      inOrder(async () => {
        if (claim.events) return;
        claim.events = true;
        await sendPending(claim.tabId, claim.client);
        await changeEntry(claim.id, (entry) => ({ ...entry, event: true }));
        if (claim.answer === undefined) return;
        claims.delete(claim.id);
        await sendDone(claim.tabId, claim.client, claim.answer);
      }),
    )
    .catch(console.error);
}

// A change of one entry that is there. An entry that an answer took stays gone.
async function changeEntry(id: number, change: (entry: HeldDownload) => HeldDownload): Promise<void> {
  const key = String(id);
  await changeSession(STORAGE_KEYS.heldDownloads, (current) =>
    current?.[key] === undefined ? current : { ...current, [key]: change(current[key]) },
  );
}

// The new entry, unless HELD_MAX entries are there. True when it was added.
async function addEntry(id: number, entry: HeldDownload): Promise<boolean> {
  const key = String(id);
  let added = false;
  await changeSession(STORAGE_KEYS.heldDownloads, (current) => {
    const held = current ?? {};
    if (key in held || Object.keys(held).length >= HELD_MAX) return current;
    added = true;
    return { ...held, [key]: entry };
  });
  return added;
}

// The entry goes. It gives the entry that went, or undefined.
async function takeEntry(id: number): Promise<HeldDownload | undefined> {
  const key = String(id);
  let taken: HeldDownload | undefined;
  await changeSession(STORAGE_KEYS.heldDownloads, (current) => {
    if (current?.[key] === undefined) return current;
    const { [key]: entry, ...rest } = current;
    taken = entry;
    return Object.keys(rest).length > 0 ? rest : undefined;
  });
  return taken;
}

function heldEntries(): Promise<HeldDownloads> {
  return changeSession(STORAGE_KEYS.heldDownloads, (current) => current).then((held) => held ?? {});
}

// --- download_log

// The entries of one client id at most (spec 17.5, downloads_list, item 1).
export const LOG_MAX = 50;

// `search` marks a state that a chrome.downloads.search read (nextState).
type LogChange = Partial<Pick<DownloadLogEntry, "state" | "name" | "path">> & { search?: true };

// The three states of Chrome, from the string of a delta. Another word is no state.
function chromeState(value: string | undefined): DownloadState | undefined {
  return value === "in_progress" || value === "interrupted" || value === "complete" ? value : undefined;
}

// The state of an entry after a change (spec 17.5, downloads_list, item 1; #407). A search (the
// read at the hold, the read after an allow) changes only a held entry: Chrome sends onChanged
// for each change of the state, so a state that onChanged wrote is at least as new as a search,
// whose snapshot can be older (a resume that is interrupted at once). Else declined never
// changes, and complete changes only to declined: Chrome's complete is the end state of an item,
// and an onChanged of an earlier change can come after the search at the hold read complete.
function nextState(from: DownloadState, to: DownloadState, search = false): DownloadState {
  if (search) return from === "held" ? to : from;
  if (from === "declined") return from;
  return from === "complete" && to !== "declined" ? from : to;
}

// A local path: its base name from the whole path, then the path cut to the cap.
function pathFields(path: string): { name: string; path: string } {
  return { name: baseName(path), path: capText(path) };
}

// The entry at the hold: the name that the prompt opens with (the name of the event, else the
// base name of a local path that onChanged gave before or that onCreated had, else the last part
// of the url), the cut url, the source tab, and the time.
function logged(item: Item, source: Source, state: "held" | "declined"): DownloadLogEntry {
  const path = paths.get(item.id)?.path || item.filename || "";
  return {
    id: item.id,
    name: fileNameOf({ ...item, filename: path }, source.file),
    ...(path === "" ? {} : { path: capText(path) }),
    url: capUrl(item.finalUrl || item.url),
    state,
    tab_id: source.tabId,
    at: Date.now(),
  };
}

// The change of the read at the hold: complete or interrupted (a file that landed before the
// pause, J1; AM49), and the local path when Chrome has one. in_progress keeps held: the item is
// paused.
function fromRead(read: Item | undefined): LogChange {
  if (read === undefined) return {};
  const state = read.state === "in_progress" ? undefined : read.state;
  return { ...(state === undefined ? {} : { state, search: true }), ...(read.filename ? pathFields(read.filename) : {}) };
}

// The entry goes to the front of the list of its client id, and the oldest past LOG_MAX go. A
// gone id gets no list, so a hold that ends after the client_gone of its client writes none
// (spec 17.5, downloads_list, item 2). A port loss marks each client gone until its next hello,
// so a hold that was past its owner check at the loss writes none either.
function logEntry(client: string, entry: DownloadLogEntry): Promise<void> {
  return changeLiveSession(client, STORAGE_KEYS.downloadLog, (log) => ({
    ...log,
    [client]: [entry, ...(log?.[client] ?? [])].slice(0, LOG_MAX),
  }));
}

// The change of the entry of the id. A download id has one entry in one list: one hold for each
// onCreated item. A change with no state and no field (the read at the hold can give {}) takes no
// store step, and no entry (a download of the person, a list that went) or no field that changes
// writes nothing.
async function logChange(id: number, { state, search, ...fields }: LogChange): Promise<void> {
  if (state === undefined && Object.keys(fields).length === 0) return;
  await changeSession(STORAGE_KEYS.downloadLog, (log) => {
    for (const [client, list] of Object.entries(log ?? {})) {
      const at = list.findIndex((entry) => entry.id === id);
      if (at === -1) continue;
      const entry = list[at];
      const next = state === undefined ? entry.state : nextState(entry.state, state, search);
      const after = { ...entry, ...fields, state: next };
      if (after.state === entry.state && after.name === entry.name && after.path === entry.path) return log;
      return { ...log, [client]: list.with(at, after) };
    }
    return log;
  });
}

// The list of the client id, newest first, for downloads_list.
export async function logOf(client: string): Promise<DownloadLogEntry[]> {
  return (await changeSession(STORAGE_KEYS.downloadLog, (log) => log))?.[client] ?? [];
}

// client_gone (spec 17.5, downloads_list, item 2): the list of the client id goes. After
// withdrawClient and downloadsGone, on the store chain after markGone, so no later add writes it
// again (logEntry).
export async function dropClientLog(client: string): Promise<void> {
  await changeSession(STORAGE_KEYS.downloadLog, (log) => {
    if (log?.[client] === undefined) return log;
    const { [client]: _gone, ...rest } = log;
    return Object.keys(rest).length > 0 ? rest : undefined;
  });
}

// --- The item

// A failure of an item that is gone is no error (spec 17.4, Teardown and failure, the row
// "Held download"), and Chrome names no other failure here.
async function quiet(step: () => Promise<unknown>): Promise<void> {
  try {
    await step();
  } catch {
    // The item is gone, or it is in a state that takes no such step.
  }
}

// An allow resumes the item, and one search gives its state in download_log (a file that is
// complete already reads complete; AM49). A decline writes declined first (spec 17.5,
// downloads_list, item 1), so no reader sees the interrupted of the cancel of a declined
// download, then cancels the item, and a file that landed before the pause goes from the folder
// and from the list (D38, the J1 record).
async function endItem(id: number, allow: boolean): Promise<void> {
  if (allow) {
    await quiet(() => chrome.downloads.resume(id));
    const state = (await itemNow(id))?.state;
    if (state !== undefined) await logChange(id, { state, search: true });
    return;
  }
  await logChange(id, { state: "declined" });
  await quiet(() => chrome.downloads.cancel(id));
  if ((await itemNow(id))?.state !== "complete") return;
  await quiet(() => chrome.downloads.removeFile(id));
  await quiet(() => chrome.downloads.erase({ id }));
}

// The item as Chrome has it now, or undefined for an item that is gone.
async function itemNow(id: number): Promise<Item | undefined> {
  try {
    return (await chrome.downloads.search({ id }))[0];
  } catch {
    return undefined;
  }
}

// --- The prompt

// The url of the tab, or undefined for a tab that is gone.
function tabUrlNow(tabId: number): Promise<string | undefined> {
  return readTab(tabId).then(
    (tab) => pageHeader(tab).url || undefined,
    () => undefined,
  );
}

function originOf(url: string | undefined): string | null {
  if (url === undefined || url === "") return null;
  try {
    const { origin } = new URL(url);
    return origin === "null" ? null : origin;
  } catch {
    return null;
  }
}

// The host of a url, also of a blob: url (its origin). "" for a url with no host.
function hostIn(url: string): string {
  const origin = originOf(url);
  return origin === null ? "" : new URL(origin).host;
}

function baseName(path: string): string {
  return path.split(/[\\/]/).at(-1) ?? "";
}

// A data: url has its content as its path, and so no file name.
function lastSegment(url: string): string {
  let segment: string;
  try {
    const parsed = new URL(url);
    if (parsed.protocol === "data:") return "";
    segment = parsed.pathname.split("/").at(-1) ?? "";
  } catch {
    return "";
  }
  try {
    return decodeURIComponent(segment);
  } catch {
    return segment;
  }
}

// The base name of the suggested name of the event, else of the local path, which can be empty
// at onCreated, or "" when only the url can name the file.
function localName(item: Pick<Item, "filename">, suggested = ""): string {
  return baseName(suggested) || baseName(item.filename ?? "");
}

// The file name of the view: the local name, else the last path segment of finalUrl.
export function fileNameOf(item: Pick<Item, "filename" | "finalUrl" | "url">, suggested = ""): string {
  return localName(item, suggested) || lastSegment(item.finalUrl || item.url);
}

// The file name of the prompt (spec 17.4, Downloads, item 10; #321). The fallback signal has
// no event, and the local path is empty at onCreated, so then the name comes from `read`, the
// one search of the hold after the pause (AM49), when Chrome often has the path. A name from the
// url gives way to the path when onChanged brings it (rename).
function nameOf(item: Item, source: Source, read: Item | undefined): string {
  const filename = localName(item, source.file) === "" ? (read?.filename ?? "") : item.filename;
  return fileNameOf({ ...item, filename }, source.file);
}

// The change of `show` of each download record that `matches`, on the router chain, with no
// write when none does.
function changeShows(matches: (record: PromptRecord) => boolean, change: Record<string, unknown>): Promise<void> {
  return routerStep(async () => {
    await changeSession(STORAGE_KEYS.prompts, (prompts) =>
      prompts === undefined || !Object.values(prompts).some(matches)
        ? prompts
        : Object.fromEntries(
            Object.entries(prompts).map(([key, record]) => [key, matches(record) ? { ...record, show: { ...record.show, ...change } } : record]),
          ),
    );
  });
}

// The open prompt of the item names the file by the base name of its local path (spec 17.4,
// Downloads, item 10). An empty path, an item with no open prompt, and a prompt with that
// name already change nothing. The view builds the block again, so its press delay starts
// again.
function rename(id: number, path: string): Promise<void> {
  const file_name = baseName(path);
  if (file_name === "") return Promise.resolve();
  const key = promptKey("download", String(id));
  return changeShows((record) => record.key === key && record.show.file_name !== file_name, { file_name });
}

// The listener of chrome.downloads.onChanged, in the first turn of the worker: the local path
// that Chrome gives the item after onCreated, and the state of the item. It calls no
// chrome.downloads method, so a download of the person stays untouched. The path also stays
// for a prompt that is not open yet (paths, openPrompt). The state and the path go into the
// download_log entry of the item, and an item with no entry writes nothing (#407). The store
// step starts in the turn of the event, so the events of one item change its entry in their
// order.
export function handleDownloadChanged({ id, filename, state }: chrome.downloads.DownloadDelta): void {
  const path = filename?.current ?? "";
  const next = chromeState(state?.current);
  if (path !== "") {
    const now = Date.now();
    prune(now);
    paths.set(id, { path, at: now });
    rename(id, path).catch(console.error);
  }
  logChange(id, { ...(next === undefined ? {} : { state: next }), ...(path === "" ? {} : pathFields(path)) }).catch(console.error);
}

// The ask of the prompt (#250, DownloadView): the client name, which the view needs after a
// client_gone, `exited`, the host of the tab, and the file name (nameOf). The site is the
// site key of the url of the tab, else of the download (a tab_open whose load became a
// download stays on about:blank), else the scheme of the tab. The part is the download id,
// so each item has its own prompt. `show` stays in the extension: no response and no event
// holds a page string.
async function askOf(item: Item, source: Source, file_name: string): Promise<Ask> {
  const tabUrl = (await tabUrlNow(source.tabId)) ?? source.tabUrl ?? "";
  const itemUrl = item.finalUrl || item.url;
  const known = (await getClients())[source.client];
  return {
    kind: "download",
    part: String(item.id),
    rules: ["download"],
    source: "builtin",
    site: siteKey(tabUrl) ?? siteKey(itemUrl) ?? promptSite(tabUrl),
    show: {
      client_name: known?.client_name ?? UNKNOWN_CLIENT,
      exited: await isGone(source.client),
      host: hostIn(tabUrl) || hostIn(itemUrl) || tabUrl,
      file_name,
    },
  };
}

// A hold that cannot open its prompt, as while the agent is stopped: the item ends as at a
// decline of Stop (D15), and the client learns it from download_pending and download_done. A
// claim settles with no prompt, so its response goes out as it is, and its download_pending
// goes out here, after that response. A hold with no claim sent download_pending already.
async function holdRefused(item: Item, source: Source, claim: Claim | undefined): Promise<void> {
  claim?.drop();
  await endItem(item.id, false);
  await takeEntry(item.id);
  await claim?.after;
  await inOrder(async () => {
    if (claim !== undefined) await sendPending(source.tabId, source.client);
    await sendDone(source.tabId, source.client, "declined");
  });
}

// The prompt of a hold, or null when it cannot open (holdRefused). `read` is the search of the
// hold after the pause.
async function openPrompt(item: Item, source: Source, claim: Claim | undefined, read: Item | undefined): Promise<Prompt | null> {
  try {
    const file_name = nameOf(item, source, read);
    const ask = await askOf(item, source, file_name);
    const prompt = { id: await openFor(source.client, ask), ...ruleFields(ask) } as Prompt;
    // An onChanged that came while the prompt opened found no record in rename.
    const late = paths.get(item.id)?.path;
    paths.delete(item.id);
    if (late !== undefined && baseName(late) !== file_name) rename(item.id, late).catch(console.error);
    return prompt;
  } catch (thrown) {
    if (!(thrown instanceof ToolError)) console.error(thrown); // A ToolError is stopped.
    await holdRefused(item, source, claim);
    return null;
  }
}

// The hold (D38): the owner check of the default signal, the pause, the entry, the
// download_log entry, the one search, the prompt, and then the claim decides, or
// download_pending goes out. A pause of an item that is complete gives no error (J1), and the
// decline removes the file then. The download_log entry comes before any outward sign of the
// hold, so a client that reads the list after the response or after download_pending finds it,
// and the search comes after the entry, so an onChanged before the search changes the entry and
// the search catches what came before it (#407).
async function hold(item: Item, source: Source, claim: Claim | undefined): Promise<void> {
  const { id } = item;
  if (!source.owned && (await ownerOf(source.tabId)) !== source.client) {
    claim?.drop();
    return;
  }
  try {
    await chrome.downloads.pause(id);
  } catch (thrown) {
    console.error(thrown); // The prompt still decides, and a decline cancels.
  }
  const event = claim === undefined;
  const entry: HeldDownload = { tab_id: source.tabId, client: source.client, prompt: "", ...(event ? { event: true } : {}) };
  holding.add(id);
  try {
    if (!(await addEntry(id, entry))) {
      claim?.drop();
      await logEntry(source.client, logged(item, source, "declined"));
      await endItem(id, false);
      await quiet(() => chrome.downloads.erase({ id })); // Past HELD_MAX: cancelled and erased.
      return;
    }
    await logEntry(source.client, logged(item, source, "held"));
    claim?.markHeld();
    if (event) await inOrder(() => sendPending(source.tabId, source.client));
    const read = await itemNow(id);
    await logChange(id, fromRead(read));
    const prompt = await openPrompt(item, source, claim, read);
    if (prompt === null) return;
    await changeEntry(id, (held) => ({ ...held, prompt: prompt.id }));
    // A claim that its limit settled first sent its response with no prompt.
    if (claim !== undefined && !claim.give(prompt)) goOut(claim);
  } finally {
    holding.delete(id);
  }
}

// `at` is the time of onCreated of the item, for the claim (claimFor).
function startHold(item: Item, source: Source, at: number): void {
  const claim = claimFor(item, source, at);
  hold(item, source, claim).catch(console.error);
}

// --- The source tab

function prune(now: number): void {
  begun = begun.filter(({ at }) => now - at < JOIN_MS);
  unjoined = unjoined.filter(({ at }) => now - at < JOIN_MS);
  for (const [tabId, { at }] of follows) {
    if (now - at >= FALLBACK_MS) follows.delete(tabId);
  }
  for (const [id, { at }] of paths) {
    if (now - at >= FALLBACK_MS) paths.delete(id);
  }
}

function urlFits(item: Item, url: string): boolean {
  return url !== "" && (url === item.url || url === item.finalUrl);
}

// A call of the tab is open, or the last one or the join of a followed tab is within the
// window (D37, R16).
function recentOn(tabId: number, client: string, now: number): number | null {
  if (downloadCalls(tabId, client).length > 0) return now;
  const ends = [lastDownloadEnd(tabId), follows.get(tabId)?.client === client ? follows.get(tabId)?.at : undefined];
  const recent = ends.filter((at): at is number => at !== undefined && now - at < FALLBACK_MS);
  return recent.length === 0 ? null : Math.max(...recent);
}

function originFits(item: Item, tabUrl: string | undefined): boolean {
  const origin = originOf(tabUrl);
  return origin !== null && (originOf(item.referrer) === origin || originOf(item.url) === origin);
}

function distinctTabs(events: Begun[]): number {
  return new Set(events.map(({ tabId }) => tabId)).size;
}

function sourceOfEvent(event: Begun): Source {
  return { tabId: event.tabId, client: event.client, tabUrl: event.tabUrl, file: event.suggestedFilename, owned: false };
}

// Two or more tabs started the url (#283): the event of the tab whose url is the referrer of
// the item, else the fallback among the tabs that it names (the origin and the time), else
// the first event.
async function pickEvent(item: Item, events: Begun[], now: number): Promise<Begun> {
  const urls = await Promise.all(events.map(async (event) => event.tabUrl ?? (await tabUrlNow(event.tabId))));
  const byReferrer = events.filter((_, i) => sameUrl(urls[i], item.referrer));
  const byFallback = events.filter(
    (event, i) => originFits(item, urls[i]) && recentOn(event.tabId, event.client, now) !== null,
  );
  if (byReferrer.length > 0 && distinctTabs(byReferrer) === 1) return byReferrer[0];
  if (byFallback.length > 0 && distinctTabs(byFallback) === 1) return byFallback[0];
  return events[0];
}

// The follow decisions that run for a new tab whose target has the origin of the item end
// first, FOLLOW_WAIT_MS at most (spec 17.4, Downloads, item 12; #334). Chrome starts the
// download of a target=_blank link while its new tab joins its set, and the tab is open until
// the download starts, so a read in that time finds the tab in no set and not gone. After its
// decision the tab is in its set, or it closed with its follow noted, or it is not followed,
// and the rules below decide. A decision of another origin cannot name the item, so the item
// does not wait for it.
async function followsDecided(item: Item): Promise<void> {
  const fits = [...deciding.values()].filter(({ url }) => originFits(item, url)).map(({ decided }) => decided);
  if (fits.length > 0) await withinLimit(Promise.allSettled(fits), FOLLOW_WAIT_MS);
}

// The fallback signal (R16): an agent tab with no debugger link whose origin fits and whose
// call or join is recent, and a followed tab that closed in the window, as the new tab of a
// target=_blank download (the J2 record: Chrome closes it at once, and no session gets the
// event). The tab of the most recent call or join wins.
async function fallbackSource(item: Item, now: number): Promise<Source | null> {
  await followsDecided(item);
  const sets = await getTabSets();
  const inSet = new Set(Object.values(sets).flat());
  const found: { source: Source; at: number }[] = [];
  const consider = async (tabId: number, client: string, alive: boolean): Promise<void> => {
    if (isLinked(tabId)) return;
    const at = recentOn(tabId, client, now);
    if (at === null) return;
    const follow = follows.get(tabId);
    const followUrl = follow?.client === client ? follow.url : undefined;
    const tabUrl = alive ? await tabUrlNow(tabId) : followUrl;
    if (originFits(item, tabUrl) || originFits(item, followUrl)) {
      found.push({ source: { tabId, client, tabUrl, file: "", owned: true }, at });
    }
  };
  for (const [client, tabs] of Object.entries(sets)) {
    for (const tabId of tabs) await consider(tabId, client, true);
  }
  for (const [tabId, follow] of follows) {
    if (!inSet.has(tabId) && (await tabUrlNow(tabId)) === undefined) await consider(tabId, follow.client, false);
  }
  if (found.length === 0) return null;
  found.sort((a, b) => b.at - a.at);
  return found[0].source;
}

// The events within JOIN_MS whose url fits the item. They leave the buffer.
function takeEvents(item: Item): Begun[] {
  const fits = begun.filter(({ url }) => urlFits(item, url));
  begun = begun.filter((event) => !fits.includes(event));
  return fits;
}

// The default signal for the events that fit the item: one tab decides in this turn, and two
// or more go by pickEvent. The events that do not join stay for the next item.
async function joinEvents(item: Item, events: Begun[], now: number): Promise<void> {
  const event = distinctTabs(events) === 1 ? events[0] : await pickEvent(item, events, now);
  for (const other of events) {
    if (other !== event) noteWillBegin(other, other.at);
  }
  startHold(item, sourceOfEvent(event), now);
}

async function decide(item: Item, now: number): Promise<void> {
  const events = takeEvents(item);
  if (events.length > 0) {
    await joinEvents(item, events, now);
    return;
  }
  const source = await fallbackSource(item, now);
  // An event that came during the read is the default signal of an attached tab, and it goes
  // before the fallback, which names only tabs with no link.
  const late = takeEvents(item);
  if (late.length > 0) await joinEvents(item, late, now);
  else if (source !== null) startHold(item, source, now);
  else unjoined.push({ item, at: now }); // An event can still come within JOIN_MS.
}

// A new download (spec 17.4, Downloads, item 1; #462): in progress, and not started before the
// worker. Chrome sends onCreated for each old item of its history at its start, complete and
// with its old startTime (part D5 of test/acceptance/M4.md). A startTime that is absent or does
// not parse counts as new, so a doubt asks. It reads the snapshot of onCreated, so a small file
// that lands before the pause is still in progress here.
function isNew(item: Item): boolean {
  return item.state === "in_progress" && !(Date.parse(item.startTime) < WORKER_START);
}

// The listener of chrome.downloads.onCreated, in the first turn of the worker. The join of a
// single event and the claim of the call happen in this turn, so the call cannot answer first.
// An item that is not new is the person's: it joins no event of the default signal, the
// fallback does not see it, and it does not wait in `unjoined`, so an event of its url stays
// for the next item.
export function handleDownloadCreated(item: Item): void {
  if (!isNew(item)) return;
  const now = Date.now();
  prune(now);
  decide(item, now).catch(console.error);
}

// The hook of cdp.ts for Page.downloadWillBegin. An item that waits for it joins at once.
export function noteWillBegin(event: WillBegin, at = Date.now()): void {
  prune(Date.now());
  const waiting = unjoined.find(({ item }) => urlFits(item, event.url));
  if (waiting === undefined) {
    begun.push({ ...event, at });
    return;
  }
  unjoined = unjoined.filter((entry) => entry !== waiting);
  startHold(waiting.item, sourceOfEvent({ ...event, at }), waiting.at);
}

// new_tab.ts: a tab that an agent tab opened and that the rule follows, with its navigation
// target, because the tab has no url until it commits (R16).
export function noteFollow(tabId: number, client: string, url: string): void {
  const now = Date.now();
  prune(now); // So the map holds only the follows of the window, also with no download.
  follows.set(tabId, { client, url, at: now });
}

// new_tab.ts: a noted tab that its decision left open in no set, as after a refused group,
// is not followed, so its later close makes it no source (spec 17.4, Downloads, item 12).
export function dropFollow(tabId: number): void {
  follows.delete(tabId);
}

// new_tab.ts: the follow decision of a new tab starts, in the turn of its navigation target
// `url`, so a download of that origin that starts before the decision ends waits for it
// (followsDecided). The entry goes when the decision settles.
export function noteDeciding(tabId: number, url: string, decided: Promise<unknown>): void {
  const entry = { url, decided };
  deciding.set(tabId, entry);
  const end = (): void => {
    if (deciding.get(tabId) === entry) deciding.delete(tabId);
  };
  decided.then(end, end);
}

// --- The kind

function downloadIdOf(record: PromptRecord): number | null {
  const part = record.key.slice(promptKey("download", "").length);
  return /^\d+$/.test(part) ? Number(part) : null;
}

// The answer (spec 17.4, Downloads, items 4 and 5; A29): the item first, then the entry goes.
// A download that went out as events gets download_done. A download that the response of an
// open call carries gets nothing more: the router sends prompt_result, and the daemon writes
// `download` into the held result. An answer before that response decides goes with the claim.
async function answerDownload(record: PromptRecord, outcome: PromptOutcome): Promise<void> {
  const id = downloadIdOf(record);
  if (id === null) return;
  const allow = outcome.answer === "allow";
  await endItem(id, allow);
  const entry = await takeEntry(id);
  const answer: DoneAnswer = allow ? "allowed" : "declined";
  await inOrder(async () => {
    const claim = claims.get(id);
    if (claim !== undefined && !claim.events) {
      claim.answer = answer;
      return;
    }
    claims.delete(id);
    const to = claim ?? (entry === undefined ? undefined : { tabId: entry.tab_id, client: entry.client });
    if (to !== undefined && (claim?.events === true || entry?.event === true)) await sendDone(to.tabId, to.client, answer);
  });
}

// The rules of the kind (prompts.ts, registerKind): no declined error, no grant, and the record
// stays for the person at client_gone, at a closed source tab, at a worker start, and at a
// port loss (D15, A20, A22, A31).
export const DOWNLOAD_KIND: KindRules = {
  grants: () => false,
  keepAtClientGone: true,
  onAnswer: answerDownload,
};

// --- The hooks

// client_gone (D15): withdrawClient took the one waiter of each download record of the
// client, and the record stays with `exited` (state R2 of board R). On the router chain,
// after withdrawClient.
export function downloadsGone(): Promise<void> {
  const gone = (record: PromptRecord): boolean =>
    record.kind === "download" && record.waiters.length === 0 && record.show.exited !== true;
  return changeShows(gone, { exited: true });
}

// A replaced tab (D78): the entries and the claims of the old id get the new id.
export async function moveDownloads({ added, removed }: TabReplace): Promise<void> {
  for (const claim of claims.values()) {
    if (claim.tabId === removed) claim.tabId = added;
  }
  await changeSession(STORAGE_KEYS.heldDownloads, (current) => {
    if (current === undefined || !Object.values(current).some(({ tab_id }) => tab_id === removed)) return current;
    return Object.fromEntries(
      Object.entries(current).map(([id, entry]) => [id, entry.tab_id === removed ? { ...entry, tab_id: added } : entry]),
    );
  });
}

// Stop (D15): stopPrompts ended each download record with `stopped`, and its answer cancelled
// the item. An entry whose record is gone ends here the same way, so held_downloads is empty
// after Stop. An entry with no prompt id yet belongs to a hold whose openFor refuses now,
// unless no hold of this worker runs for it: a worker stop cut that hold, and it ends here
// too. On the router chain, after stopPrompts.
export function stopDownloads(): Promise<void> {
  return routerStep(async () => {
    const open = new Set(Object.values(await getPrompts()).map(({ id }) => id));
    for (const [key, entry] of Object.entries(await heldEntries())) {
      const id = Number(key);
      if (entry.prompt === "" ? holding.has(id) : open.has(entry.prompt)) continue;
      await endItem(id, false);
      await takeEntry(id);
      claims.delete(id);
      if (entry.event === true) await inOrder(() => sendDone(entry.tab_id, entry.client, "declined"));
    }
  });
}

// A teardown empties the tab sets (A22, A31): the signals of the old sets go. The entries and
// the records stay.
export function forgetDownloads(): void {
  begun = [];
  unjoined = [];
  follows.clear();
}
