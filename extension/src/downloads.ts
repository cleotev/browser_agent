// Downloads (spec 17.4, Downloads; section 6, item 2.1; D37 to D40, A20, A22, A29, A31, R1,
// R16 to R18; #283). A DownloadItem names no tab, so a signal ties a download to its agent
// tab. The default signal joins Page.downloadWillBegin of an attached agent tab to the item by
// its url or finalUrl within JOIN_MS, in either order, and two tabs with the same url go by the
// referrer of the item (#283). An agent tab with no debugger link gets the fallback signal: the
// referrer or the url of the item has the origin of the tab, and a call of the tab is open or
// ended, or the tab joined its set, within FALLBACK_MS (ruling R16). A download with no signal
// is the person's: no chrome.downloads method, no prompt, and no event.
//
// A held download is paused in onCreated and asked about with a `download` prompt that openFor
// opens. The oldest open act, navigate, or tab_open of the tab takes the prompt on its success
// response (the claim of dispatch.ts). With no such call, or after an error response,
// download_pending goes out, and download_done follows at the answer. An allow resumes the
// item. Each other answer, also a closed prompt window and Stop, cancels it and removes and
// erases a file that already landed (the J1 record). The record and the held_downloads entry
// outlive a client_gone, a closed source tab, a worker start, and a port loss. The memory of
// the signals does not outlive a worker stop, and an extension reload empties held_downloads
// while Chrome keeps the item paused (Recorded limits; R18): no code here ends such an item.

import type { WillBegin } from "./cdp.js";
import { isLinked } from "./cdp.js";
import type { DownloadClaim, ToolCall } from "./dispatch.js";
import { ToolError, callTimeLeft, downloadCalls, lastDownloadEnd, onChain } from "./dispatch.js";
import { sendEvent } from "./native.js";
import type { Prompt } from "./proto.js";
import { openFor, routerStep } from "./prompt_router.js";
import type { Ask, KindRules, PromptOutcome, PromptRecord } from "./prompts.js";
import { promptKey } from "./prompts.js";
import type { TabReplace } from "./replace.js";
import { promptSite, siteKey } from "./site_key.js";
import type { HeldDownload, HeldDownloads } from "./store.js";
import {
  STORAGE_KEYS,
  UNKNOWN_CLIENT,
  changeSession,
  getClients,
  getPrompts,
  getTabSets,
  isGone,
  ownerOf,
  updatePrompts,
} from "./store.js";

// The window of the default signal (D37). The J2 record had the event 0 to 1 ms before
// onCreated.
export const JOIN_MS = 2_000;
// The window of the fallback signal (D37, R16).
export const FALLBACK_MS = 10_000;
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

// One chain for the steps that read and write the held entries with an event, so the events
// of one download keep their order.
const chains = new Map<string, Promise<unknown>>();

function inOrder<T>(step: () => Promise<T>): Promise<T> {
  return onChain(chains, "downloads", step);
}

// --- The claim of an open call

// The download of an open call (dispatch.ts, DownloadClaim). `give` settles the prompt once:
// with the prompt of the hold, with null when no hold happened, or with null at
// CLAIM_LIMIT_MS, or at the call limit when that comes first (`limitMs`), and then `late` sends
// the download out as events when its hold ends. `held` settles at the hold (`markHeld`), or
// with the prompt. `answer` is an answer that came before the response decided.
class Claim implements DownloadClaim {
  readonly held: Promise<boolean>;
  readonly prompt: Promise<Prompt | null>;
  carried = false;
  events = false;
  late = false;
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
  ) {
    this.held = new Promise((resolve) => {
      this.#hold = resolve;
    });
    this.prompt = new Promise((resolve) => {
      this.#settle = resolve;
    });
    this.#timer = setTimeout(() => {
      if (this.give(null)) this.late = true;
    }, limitMs);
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

  carry(): boolean {
    if (this.answer !== undefined || this.events) return false;
    this.carried = true;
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
const claimWaiters = new WeakMap<ToolCall, ((claim: Claim) => void)[]>();

// The oldest open call of the tab with no download of its own takes this one.
function claimFor(item: Item, source: Source): Claim | undefined {
  const call = downloadCalls(source.tabId, source.client).find((open) => open.download === undefined);
  if (call === undefined) return undefined;
  const claim = new Claim(item.id, source.tabId, source.client, Math.min(CLAIM_LIMIT_MS, callTimeLeft(call)));
  call.download = claim;
  claims.set(item.id, claim);
  for (const waiter of claimWaiters.get(call) ?? []) waiter(claim);
  claimWaiters.delete(call);
  return claim;
}

// The hold of a download that the call holds: the item is paused and has its entry, and its
// prompt may still open (the response waits for it). It never settles for a call with none, so
// a handler races it (navigate, tab_open).
export function heldIn(call: ToolCall): Promise<void> {
  return new Promise((resolve) => {
    const onClaim = (claim: DownloadClaim): void => {
      claim.held.then((held) => {
        if (held) resolve();
      }, console.error);
    };
    if (call.download !== undefined) onClaim(call.download);
    else claimWaiters.set(call, [...(claimWaiters.get(call) ?? []), onClaim]);
  });
}

// True when a download of the call is held within `ms` (ruling R1).
export function heldWithin(call: ToolCall, ms: number): Promise<boolean> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const limit = new Promise<false>((resolve) => {
    timer = setTimeout(() => resolve(false), ms);
  });
  return Promise.race([heldIn(call).then(() => true), limit]).finally(() => clearTimeout(timer));
}

// --- Events and the held entries

function sendPending(tabId: number, client: string): void {
  sendEvent({ name: "download_pending", tab_id: tabId, client });
}

// A gone client gets no event (D15).
async function sendDone(tabId: number, client: string, answer: DoneAnswer): Promise<void> {
  if (await isGone(client)) return;
  sendEvent({ name: "download_done", tab_id: tabId, client, answer });
}

// The download of a claim goes out as events: download_pending, the mark on its entry for a
// worker start, and download_done when the answer came first. On the chain, as the answer,
// so download_done never comes before download_pending.
function goOut(claim: Claim): void {
  inOrder(async () => {
    if (claim.events) return;
    claim.events = true;
    if (!(await isGone(claim.client))) sendPending(claim.tabId, claim.client);
    await changeEntry(claim.id, (entry) => ({ ...entry, event: true }));
    if (claim.answer === undefined) return;
    claims.delete(claim.id);
    await sendDone(claim.tabId, claim.client, claim.answer);
  }).catch(console.error);
}

// A change of one entry that is there. It gives the entry after the change, or undefined.
async function changeEntry(id: number, change: (entry: HeldDownload) => HeldDownload): Promise<HeldDownload | undefined> {
  const key = String(id);
  const held = await changeSession(STORAGE_KEYS.heldDownloads, (current) =>
    current?.[key] === undefined ? current : { ...current, [key]: change(current[key]) },
  );
  return held?.[key];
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

// An allow resumes the item. A decline cancels it, and a file that landed before the pause
// goes from the folder and from the list (D38, the J1 record).
async function endItem(id: number, allow: boolean): Promise<void> {
  if (allow) {
    await quiet(() => chrome.downloads.resume(id));
    return;
  }
  await quiet(() => chrome.downloads.cancel(id));
  let found: Item[] = [];
  try {
    found = await chrome.downloads.search({ id });
  } catch {
    return;
  }
  if (found[0]?.state !== "complete") return;
  await quiet(() => chrome.downloads.removeFile(id));
  await quiet(() => chrome.downloads.erase({ id }));
}

// --- The prompt

async function tabUrlNow(tabId: number): Promise<string | undefined> {
  try {
    const tab = await chrome.tabs.get(tabId);
    return tab.url || tab.pendingUrl || undefined;
  } catch {
    return undefined;
  }
}

// The host of a url, also of a blob: url (its origin). "" for a url with no host.
function hostIn(url: string): string {
  try {
    const { origin } = new URL(url);
    return origin === "null" ? "" : new URL(origin).host;
  } catch {
    return "";
  }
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

// The file name of the view: the base name of the suggested name of the event, else of the
// local path, which can be empty at onCreated, else the last path segment of finalUrl.
export function fileNameOf(item: Pick<Item, "filename" | "finalUrl" | "url">, suggested = ""): string {
  return baseName(suggested) || baseName(item.filename ?? "") || lastSegment(item.finalUrl || item.url);
}

// The ask of the prompt (#250, DownloadView): the client name, which the view needs after a
// client_gone, `exited`, the host of the tab, and the file name. The site is the site key of
// the url of the tab, else of the download (a tab_open whose load became a download stays on
// about:blank), else the scheme of the tab. The part is the download id, so each item has
// its own prompt. `show` stays in the extension: no response holds a page string.
async function askOf(item: Item, source: Source): Promise<Ask> {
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
      file_name: fileNameOf(item, source.file),
    },
  };
}

function wireOf(id: string, ask: Ask): Prompt {
  return { id, kind: "download", rules: ["download"], source: "builtin", site: ask.site } as Prompt;
}

// A hold that cannot open its prompt, as while the agent is stopped: the item ends as at a
// decline of Stop (D15), and the client learns it from download_pending and download_done. A
// claim settles with no prompt, so its response goes out as it is, and its download_pending
// goes out here. A hold with no claim sent download_pending already.
async function holdRefused(item: Item, source: Source, claim: Claim | undefined): Promise<void> {
  claim?.give(null);
  claims.delete(item.id);
  await endItem(item.id, false);
  await takeEntry(item.id);
  await inOrder(async () => {
    if (await isGone(source.client)) return;
    if (claim !== undefined) sendPending(source.tabId, source.client);
    await sendDone(source.tabId, source.client, "declined");
  });
}

// The hold (D38): the owner check of the default signal, the pause, the entry, the prompt,
// and then the claim decides, or download_pending goes out. A pause of an item that is complete
// gives no error (J1), and the decline removes the file then.
async function hold(item: Item, source: Source, claim: Claim | undefined): Promise<void> {
  const { id } = item;
  if (!source.owned && (await ownerOf(source.tabId)) !== source.client) {
    claim?.give(null);
    claims.delete(id);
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
  if (!(await addEntry(id, entry))) {
    holding.delete(id);
    claim?.give(null);
    claims.delete(id);
    await endItem(id, false);
    await quiet(() => chrome.downloads.erase({ id })); // Past HELD_MAX: cancelled and erased.
    return;
  }
  try {
    claim?.markHeld();
    if (event) {
      await inOrder(async () => {
        if (!(await isGone(source.client))) sendPending(source.tabId, source.client);
      });
    }
    let ask: Ask;
    let promptId: string;
    try {
      ask = await askOf(item, source);
      promptId = await openFor(source.client, ask);
    } catch (thrown) {
      if (!(thrown instanceof ToolError)) console.error(thrown); // A ToolError is stopped.
      await holdRefused(item, source, claim);
      return;
    }
    await changeEntry(id, (held) => ({ ...held, prompt: promptId }));
    if (claim === undefined || claim.give(wireOf(promptId, ask))) return;
    if (claim.late) goOut(claim);
  } finally {
    holding.delete(id);
  }
}

function startHold(item: Item, source: Source): void {
  const claim = claimFor(item, source);
  hold(item, source, claim).catch(console.error);
}

// --- The source tab

function prune(now: number): void {
  begun = begun.filter(({ at }) => now - at < JOIN_MS);
  unjoined = unjoined.filter(({ at }) => now - at < JOIN_MS);
  for (const [tabId, { at }] of follows) {
    if (now - at >= FALLBACK_MS) follows.delete(tabId);
  }
}

function sameUrl(a: string | undefined, b: string): boolean {
  if (a === undefined || b === "") return false;
  try {
    return new URL(a).href === new URL(b).href;
  } catch {
    return false;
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
// the first event. The others go back, for an item that comes next.
async function pickEvent(item: Item, events: Begun[], now: number): Promise<Begun> {
  const urls = await Promise.all(events.map(async (event) => event.tabUrl ?? (await tabUrlNow(event.tabId))));
  const byReferrer = events.filter((_, i) => sameUrl(urls[i], item.referrer));
  const byFallback = events.filter(
    (event, i) => originFits(item, urls[i]) && recentOn(event.tabId, event.client, now) !== null,
  );
  const picked =
    byReferrer.length > 0 && distinctTabs(byReferrer) === 1
      ? byReferrer[0]
      : byFallback.length > 0 && distinctTabs(byFallback) === 1
        ? byFallback[0]
        : events[0];
  for (const event of events) {
    if (event !== picked) noteWillBegin(event, event.at);
  }
  return picked;
}

// The fallback signal (R16): an agent tab with no debugger link whose origin fits and whose
// call or join is recent, and a followed tab that closed in the window, as the new tab of a
// target=_blank download (the J2 record: Chrome closes it at once, and no session gets the
// event). The tab of the most recent call or join wins.
async function fallbackSource(item: Item, now: number): Promise<Source | null> {
  const sets = await getTabSets();
  const inSet = new Set(Object.values(sets).flat());
  const found: { source: Source; at: number }[] = [];
  const consider = async (tabId: number, client: string, alive: boolean): Promise<void> => {
    if (isLinked(tabId)) return;
    const at = recentOn(tabId, client, now);
    if (at === null) return;
    const tabUrl = (await tabUrlNow(tabId)) ?? (alive ? undefined : follows.get(tabId)?.url);
    const follow = follows.get(tabId);
    const fits = originFits(item, tabUrl) || (follow?.client === client && originFits(item, follow.url));
    if (fits) found.push({ source: { tabId, client, tabUrl, file: "", owned: true }, at });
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
  let event: Begun;
  if (distinctTabs(events) === 1) {
    [event] = events;
    for (const other of events.slice(1)) noteWillBegin(other, other.at);
  } else {
    event = await pickEvent(item, events, now);
  }
  startHold(item, sourceOfEvent(event));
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
  else if (source !== null) startHold(item, source);
  else unjoined.push({ item, at: now }); // An event can still come within JOIN_MS.
}

// The listener of chrome.downloads.onCreated, in the first turn of the worker. The join of a
// single event and the claim of the call happen in this turn, so the call cannot answer first.
export function handleDownloadCreated(item: Item): void {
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
  startHold(waiting.item, sourceOfEvent({ ...event, at }));
}

// new_tab.ts: a tab that an agent tab opened and that the rule follows, with its navigation
// target, because the tab has no url until it commits (R16).
export function noteFollow(tabId: number, client: string, url: string): void {
  const now = Date.now();
  prune(now); // So the map holds only the follows of the window, also with no download.
  follows.set(tabId, { client, url, at: now });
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
    if (claim !== undefined && !claim.carried && !claim.events) {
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
  return routerStep(async () => {
    const gone = (record: PromptRecord): boolean =>
      record.kind === "download" && record.waiters.length === 0 && record.show.exited !== true;
    if (!Object.values(await getPrompts()).some(gone)) return;
    await updatePrompts((prompts) =>
      Object.fromEntries(
        Object.entries(prompts).map(([key, record]) => [key, gone(record) ? { ...record, show: { ...record.show, exited: true } } : record]),
      ),
    );
  });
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
