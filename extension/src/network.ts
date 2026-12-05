// The list of network_read (spec 17.5, network_read; plan D20, AM11, AM32, AM39, AM43, AM46, AM47,
// AM63; #414, #526): the last 200 requests of each listening tab, in worker memory only. The first
// call on a tab writes the list and turns Network on in each session of the tab (tools/
// networkRead.ts), and the list then takes the Network events of cdp.ts (onNetworkEvent) and
// turns Network on in each frame session that attaches later (onFrameSession, domainOn). The
// session key network_tabs holds the client of each list for the panel, and the entries stay here
// (AM10, AM43).
//
// The mask is at capture (#526, INV J6): an entry is built field by field, and the value of
// Authorization, Proxy-Authorization, Cookie, and Set-Cookie is *** before the entry keeps a
// header. An entry never reads associatedCookies, blockedCookies, exemptedCookies, headersText,
// requestHeadersText, redirectResponse, postData, or postDataEntries, where Chrome 158 also puts
// the cookie values, so no list, response, or store holds them.
//
// The ends (spec 17.5, End and failure rules): each unlink of the tab through resetTab (a detach,
// each detachAll reason with Stop and the kill switch, a port loss, the retry unlink, and forgetTab
// at a close and a replace) ends the list with no command, because the detach ends the domain.
// client_gone of its client and a tab that leaves its set send Network.disable through domainOff
// in each session first (AM11, AM32). A teardown ends each list.

import type { DomainEvent } from "./cdp.js";
import { domainOff, domainOn, eachFrameSession } from "./cdp.js";
import { capText, capUrl, cutTo } from "./caps.js";
import { objectOf, text } from "./dispatch.js";
import type { TabDrop } from "./group_lost.js";
import type { HeaderPair, RequestEntry } from "./proto.js";
import { siteKey } from "./site_key.js";
import type { NetworkTabs } from "./store.js";
import { STORAGE_KEYS, changeSession } from "./store.js";
import { isUserTab } from "./tab_safety.js";
import type { TabState } from "./tab_state.js";
import { MASK } from "./tree.js";

const MAX_ENTRIES = 200; // D20.
const ERROR_CHARS = 200; // The cut of error, in code points (schema page_request).
export const DEFAULT_MAX = 20; // AM41: the extension applies the default of max.
// The list keeps no body, so Chrome keeps none either (AM46).
export const NETWORK_PARAMS = { maxTotalBufferSize: 0, maxResourceBufferSize: 0, maxPostDataSize: 0 };
// The longest wait of the first call for the replies of its enables (#414). Chrome holds the
// commands of a tab while its navigation waits for its server (spec 17.4, Downloads, item 11), so
// a reply can come only when the load ends. The values are those of FRAME_WAIT_MS and
// FRAME_MARGIN_MS of recording.ts, with no measure of a held Network.enable.
export const NETWORK_WAIT_MS = 3_000;
export const NETWORK_MARGIN_MS = 1_000;
// The header names whose value is *** in each of the five header maps, in any case (D20, Q27).
const MASKED_HEADERS: ReadonlySet<string> = new Set(["authorization", "proxy-authorization", "cookie", "set-cookie"]);

// One request. `site` is the site key of its top frame (item 5), and `sent` says that its
// requestWillBeSent came: a call lists only such an entry, because before it the entry has no
// method and no URL. Neither goes in an answer (pageEntry).
export interface NetworkEntry {
  id: string;
  site: string | null;
  sent: boolean;
  method: string;
  url: string;
  type: string;
  status?: number;
  error?: string;
  request: HeaderPair[];
  response: HeaderPair[];
}

// The list of a tab: the client that started it, the site of the first call, and the entries by
// request id, oldest first (the insertion order of the Map).
export interface NetworkList {
  client: string;
  site: string | null;
  entries: Map<string, NetworkEntry>;
}

const lists = new Map<number, NetworkList>();

export function listOf(tabId: number): NetworkList | undefined {
  return lists.get(tabId);
}

// The key as the memory holds it, or undefined with no list, so that the key goes.
function storedTabs(): NetworkTabs | undefined {
  if (lists.size === 0) return undefined;
  const tabs: NetworkTabs = {};
  for (const [tabId, { client }] of lists) tabs[tabId] = client;
  return tabs;
}

// The memory is the one truth, so each write is a copy of it, on the store chain. It never
// rejects, so a failed write changes no answer.
function writeTabs(): Promise<void> {
  return changeSession(STORAGE_KEYS.networkTabs, () => storedTabs()).then(() => undefined, console.error);
}

// A new list of the client on the tab, in the memory and then in the key, before the first
// command of the call (AM47). `site` is the top site at the first call (item 5).
export async function beginList(client: string, tabId: number, site: string | null): Promise<NetworkList> {
  const list: NetworkList = { client, site, entries: new Map() };
  lists.set(tabId, list);
  await writeTabs();
  return list;
}

// The list that the retry unlink of the first Network.enable ended goes back, the same object, so
// the identity checks of its call still hold (AM63). No event reached it while it was out of the
// map.
export function restoreList(tabId: number, list: NetworkList): void {
  lists.set(tabId, list);
  void writeTabs();
}

// `list` leaves the memory and the key, if the tab still has it, with no command. Another list of
// the tab stays as it is.
export function endList(tabId: number, list: NetworkList): void {
  if (lists.get(tabId) !== list) return;
  lists.delete(tabId);
  void writeTabs();
}

// The pairs of a CDP header map with the mask: *** for the value of each name of MASKED_HEADERS,
// in any case, else the value cut at 2,000 code points. The names stay as Chrome gives them. A
// value that is not a string is no header.
function maskHeaders(headers: unknown): HeaderPair[] {
  return Object.entries(objectOf(headers)).flatMap(([name, value]) =>
    typeof value !== "string" ? [] : [{ name, value: MASKED_HEADERS.has(name.toLowerCase()) ? MASK : capText(value) }],
  );
}

// A pair shows one time: one with the same name, in any case, and the same value after the mask
// is not kept again, and the first form of the name stays (item 3).
function merge(into: HeaderPair[], headers: unknown): void {
  for (const pair of maskHeaders(headers)) {
    const name = pair.name.toLowerCase();
    if (!into.some((kept) => kept.name.toLowerCase() === name && kept.value === pair.value)) into.push(pair);
  }
}

// The site of the list now: the site key of the URL of the last top Page.frameNavigated of the
// link, else the site of the first call (item 5; AM63). The frame map writes that URL at each such
// event, so this needs no hook of its own.
function siteOfList(list: NetworkList, state: TabState): string | null {
  return state.topFrameId !== undefined ? siteKey(state.frames.get(state.topFrameId)?.url ?? "") : list.site;
}

// A requestWillBeSent of the Document of the top frame (#414): on the top session, of type
// Document, and of the frame of the last top Page.frameNavigated. Before any such event since the
// attach, of a frame that the frame map does not know: each frame that it knows then is a child
// or the root of a frame session. Known limit, from reasoning: until the first top commit since the attach, a frame of the
// top session whose Document request comes before its own Page.frameNavigated (a frame from before
// the attach that navigates, or a new same-process frame) counts as the top frame.
function topDocument(state: TabState, sessionId: string | undefined, params: Record<string, unknown>): boolean {
  if (sessionId !== undefined || params.type !== "Document") return false;
  const frameId = text(params.frameId);
  if (state.topFrameId !== undefined) return frameId === state.topFrameId;
  return !state.frames.has(frameId);
}

// The text of a loadingFailed: errorText, then the blocked reason and canceled when present, cut
// at 200 code points (AM46).
function errorOf(params: Record<string, unknown>): string {
  const blocked = text(params.blockedReason);
  const parts = [text(params.errorText), blocked === "" ? "" : `blocked: ${blocked}`, params.canceled === true ? "canceled" : ""];
  return cutTo(parts.filter((part) => part !== "").join("; "), ERROR_CHARS);
}

// The hook of the Network events (onNetworkEvent). Each event makes the entry of its request when
// none exists, so the order of the events does not matter (item 3), except while the person has
// the tab (state user): then an event makes no entry, and an entry from before still takes it
// (AM47). isUserTab reads the state in the turn of the event, so the entries keep its order. Over
// 200 entries, the oldest goes.
export function noteNetwork({ tabId, state, method, params, sessionId }: DomainEvent): void {
  const list = lists.get(tabId);
  const id = text(params.requestId);
  if (list === undefined || id === "") return;
  let entry = list.entries.get(id);
  if (entry === undefined) {
    if (isUserTab(tabId)) return;
    entry = { id, site: siteOfList(list, state), sent: false, method: "", url: "", type: "Other", request: [], response: [] };
    list.entries.set(id, entry);
    if (list.entries.size > MAX_ENTRIES) list.entries.delete(list.entries.keys().next().value!);
  }
  switch (method) {
    case "Network.requestWillBeSent": {
      // A redirect comes as one more requestWillBeSent of the same id, with the new URL.
      const request = objectOf(params.request);
      const url = text(request.url);
      entry.sent = true;
      entry.method = text(request.method);
      entry.url = capUrl(url);
      entry.type = text(params.type) || "Other";
      if (topDocument(state, sessionId, params)) entry.site = siteKey(url);
      merge(entry.request, request.headers);
      return;
    }
    case "Network.requestWillBeSentExtraInfo":
      merge(entry.request, params.headers);
      return;
    case "Network.responseReceived": {
      const response = objectOf(params.response);
      const status = response.status;
      if (typeof status === "number" && Number.isInteger(status) && status >= 0 && status <= 999) entry.status = status;
      merge(entry.response, response.headers);
      merge(entry.request, response.requestHeaders);
      return;
    }
    case "Network.responseReceivedExtraInfo":
      merge(entry.response, params.headers);
      return;
    case "Network.loadingFailed":
      entry.error = errorOf(params);
      return;
  }
}

// The entries that a call lists on the top site `top`: each after its requestWillBeSent, of that
// site, oldest first (item 5; AM47).
export function listed(list: NetworkList, top: string | null): NetworkEntry[] {
  return [...list.entries.values()].filter((entry) => entry.sent && entry.site === top);
}

// The page form of an entry: no site, no sent, and status and error only when they are set.
export function pageEntry({ id, method, url, type, status, error }: NetworkEntry): RequestEntry {
  return {
    id,
    method,
    url,
    ...(status === undefined ? {} : { status }),
    type,
    ...(error === undefined ? {} : { error }),
  };
}

// The hook of a new frame session (onFrameSession): Network on in it, with the parameters of the
// first call, while the tab has a list (INV J5).
export function enableInFrame({ tabId, sessionId }: { tabId: number; sessionId: string }): void {
  if (lists.has(tabId)) void domainOn(tabId, "Network", NETWORK_PARAMS, sessionId);
}

// Network.disable in the top session and in each frame session of the tab, through the raw path.
// domainOff reaches chrome.debugger.sendCommand before its first await, and eachFrameSession starts each
// in this turn when parallel, so each command goes out in this turn. Neither throws: domainOff takes the
// refusal of a frame session that is gone (J4), so the skip meets none.
function networkOff(tabId: number): void {
  void domainOff(tabId, "Network");
  void eachFrameSession(tabId, (sessionId) => domainOff(tabId, "Network", sessionId), "parallel");
}

// The hook of each unlink (onResetTab): the detach ended the domain, so no command goes.
export function dropNetwork(tabId: number): void {
  if (lists.delete(tabId)) void writeTabs();
}

// Each list that `ends` picks ends with Network.disable in each session of its tab, in this turn,
// and the key is written once when one ended.
function endWhere(ends: (tabId: number, list: NetworkList) => boolean): Promise<void> {
  let ended = false;
  for (const [tabId, list] of lists) {
    if (!ends(tabId, list)) continue;
    networkOff(tabId);
    lists.delete(tabId);
    ended = true;
  }
  return ended ? writeTabs() : Promise.resolve();
}

// client_gone of the client id (AM11, AM32): its lists end in the turn of the event, so the
// commands go out before the detach of dropClient, which comes after its store read. The lists of
// other clients stay.
export function networkGone(client: string): Promise<void> {
  return endWhere((_, list) => list.client === client);
}

// A tab that left its set (onTabDropped), only while the list is still there. A close (forgetTab of
// onRemoved) and a leave of reconcile (detachTab) end the list before this hook through resetTab,
// so no command goes to a closed tab or after the detach.
export function dropNetworkTab({ tabId }: TabDrop): Promise<void> {
  return endWhere((id) => id === tabId);
}

// Each teardown, port_lost and worker_start: each list ends, and a new worker has none, so the
// write drops the key that a stopped worker left.
export function teardownNetwork(): Promise<void> {
  lists.clear();
  return writeTabs();
}
