// The safety state of each tab, in the session key tab_safety (spec 17.4, Storage, and
// Teardown and failure; plan 5.1, 5.2, A22, A26, R7, R17). It lives through a debugger
// detach, a Stop, and a tab that leaves its agent set. The features write it: the state
// and the handover (#254), the mode and `cleared` (#262), the sticky ids (#255), and the
// masked nodes and `secret_typed` (#259). Each access is one step on the store chain, so
// a read sees the writes before it.
//
// The rules of an entry (#251): a tab with no entry reads the default, and a change whose
// result is the default removes the entry, and the key goes with the last one. A field
// that this module does not know stays through each change. An optional field is present
// or absent, never undefined or false. A step with no change writes nothing.

import type { TeardownReason } from "./native.js";
import type { Handover, NodeKey, TabMode, TabSafety } from "./store.js";
import { STORAGE_KEYS, changeSession } from "./store.js";

type Entries = Record<string, TabSafety>;
type OptionalField = "handover" | "cleared" | "secret_typed" | "history_move";

// What a worker start and a port loss keep (A26, R7 (4)). The state, the mode, and the
// sticky ids go back to the default. Each other field goes, also a field of a later issue,
// which adds its name here if it must stay.
const TEARDOWN_FIELDS = new Set([
  "state",
  "mode",
  "sticky",
  "masked",
  "secret_typed",
  "history_move",
]);
// The fields of the default entry. An entry with any other key is not the default.
const BASE_FIELDS = new Set(["state", "mode", "sticky", "masked"]);

// The stored fields win, so a field of a later issue stays.
function withDefaults(stored: TabSafety | undefined): TabSafety {
  return { state: "agent", mode: null, sticky: [], masked: [], ...stored };
}

function isDefault(entry: TabSafety): boolean {
  return (
    entry.state === "agent" &&
    entry.mode === null &&
    entry.sticky.length === 0 &&
    entry.masked.length === 0 &&
    Object.keys(entry).every((key) => BASE_FIELDS.has(key))
  );
}

// `undefined` removes the field, so no stored entry holds an undefined value.
function withField<K extends OptionalField>(
  entry: TabSafety,
  key: K,
  value: TabSafety[K] | undefined,
): TabSafety {
  const next = { ...entry };
  if (value === undefined) delete next[key];
  else next[key] = value;
  return next;
}

// A key of the top document has no `frame` property, so the stored form is one form for
// #255 and #259. Any other property of the caller's object stays out.
function keyOf({ frame, node }: NodeKey): NodeKey {
  return frame === undefined ? { node } : { frame, node };
}

function sameKey(a: NodeKey, b: NodeKey): boolean {
  return a.node === b.node && a.frame === b.frame;
}

// For a mode or a handover. Two equal values in another key order count as a change and
// cost one write, which does no harm.
function same(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

// One step over all entries. `change` returns its input for no change. An empty map
// removes the key. It gives the entries after the step.
function changeEntries(change: (entries: Entries) => Entries): Promise<Entries> {
  return changeSession(STORAGE_KEYS.tabSafety, (stored) => {
    const entries = stored ?? {};
    const next = change(entries);
    if (next === entries) return stored;
    return Object.keys(next).length === 0 ? undefined : next;
  }).then((entries) => entries ?? {});
}

// One step for one tab, on top of changeEntries: `change` gets the entry, or the default,
// and returns its input for no change.
function changeTab(tabId: number, change: (entry: TabSafety) => TabSafety): Promise<void> {
  return changeEntries((entries) => {
    const stored = entries[tabId];
    const entry = withDefaults(stored);
    const next = change(entry);
    if (next === entry) return entries;
    if (isDefault(next) && stored === undefined) return entries;
    const others = { ...entries };
    delete others[tabId];
    return isDefault(next) ? others : { ...others, [tabId]: next };
  }).then(() => undefined);
}

// A fresh copy, with the default for a tab with no entry.
export async function safetyOf(tabId: number): Promise<TabSafety> {
  return withDefaults((await changeEntries((entries) => entries))[tabId]);
}

export function setState(tabId: number, state: TabSafety["state"]): Promise<void> {
  return changeTab(tabId, (entry) => (entry.state === state ? entry : { ...entry, state }));
}

// null for no mode.
export function setMode(tabId: number, mode: TabMode | null): Promise<void> {
  return changeTab(tabId, (entry) => (same(entry.mode, mode) ? entry : { ...entry, mode }));
}

// null removes the record.
export function setHandover(tabId: number, handover: Handover | null): Promise<void> {
  return changeTab(tabId, (entry) =>
    same(entry.handover ?? null, handover)
      ? entry
      : withField(entry, "handover", handover ?? undefined),
  );
}

// The flag of A12: true for the document, absent for false.
export function setCleared(tabId: number, cleared: boolean): Promise<void> {
  return changeTab(tabId, (entry) =>
    (entry.cleared === true) === cleared
      ? entry
      : withField(entry, "cleared", cleared ? true : undefined),
  );
}

// Each key that is not there yet goes at the end, once.
export function addSticky(tabId: number, ...keys: NodeKey[]): Promise<void> {
  return changeTab(tabId, (entry) => {
    const sticky = [...entry.sticky];
    for (const key of keys) {
      if (!sticky.some((stored) => sameKey(stored, key))) sticky.push(keyOf(key));
    }
    return sticky.length === entry.sticky.length ? entry : { ...entry, sticky };
  });
}

export async function isSticky(tabId: number, key: NodeKey): Promise<boolean> {
  return (await safetyOf(tabId)).sticky.some((stored) => sameKey(stored, key));
}

export function maskNode(tabId: number, key: NodeKey): Promise<void> {
  return changeTab(tabId, (entry) =>
    entry.masked.some((stored) => sameKey(stored, key))
      ? entry
      : { ...entry, masked: [...entry.masked, keyOf(key)] },
  );
}

// #259 calls it at a field that is empty, and at a full tree read of the frame that has no
// node with the id (R7 (3)).
export function unmaskNode(tabId: number, ...keys: NodeKey[]): Promise<void> {
  return changeTab(tabId, (entry) => {
    const masked = entry.masked.filter((stored) => !keys.some((key) => sameKey(stored, key)));
    return masked.length === entry.masked.length ? entry : { ...entry, masked };
  });
}

// A type_secret ran on the tab (R7 (4)). The flag stays until the tab closes.
export function markSecretTyped(tabId: number): Promise<void> {
  return changeTab(tabId, (entry) =>
    entry.secret_typed === true ? entry : { ...entry, secret_typed: true },
  );
}

// The line of R7 (4) in the onCommitted listener. Only a tab with secret_typed keeps it, so
// a tab with no type_secret writes nothing.
function withHistoryMove(entry: TabSafety, historyMove: boolean): TabSafety {
  return entry.secret_typed !== true || (entry.history_move === true) === historyMove
    ? entry
    : withField(entry, "history_move", historyMove ? true : undefined);
}

export function setHistoryMove(tabId: number, historyMove: boolean): Promise<void> {
  return changeTab(tabId, (entry) => withHistoryMove(entry, historyMove));
}

// While it is true, #259 reads `***` for each textbox value of the tab, and screenshot
// returns secret_visible (R7 (4)).
export async function masksAllText(tabId: number): Promise<boolean> {
  const { secret_typed: typed, history_move: moved } = await safetyOf(tabId);
  return typed === true && moved === true;
}

// The state of one document: the sticky ids, the masked nodes, and `cleared`. The state,
// the mode, the handover, the two fields of R7 (4), and a field of a later issue stay.
function withoutDocument(entry: TabSafety): TabSafety {
  return entry.sticky.length === 0 && entry.masked.length === 0 && entry.cleared === undefined
    ? entry
    : withField({ ...entry, sticky: [], masked: [] }, "cleared", undefined);
}

export function clearDocument(tabId: number): Promise<void> {
  return changeTab(tabId, withoutDocument);
}

// A tab close ends the whole entry, secret_typed too.
export function dropSafety(tabId: number): Promise<void> {
  return changeEntries((entries) => {
    if (!(tabId in entries)) return entries;
    const others = { ...entries };
    delete others[tabId];
    return others;
  }).then(() => undefined);
}

// The form that a teardown leaves: the default state, no mode, no sticky id, and only the
// fields of TEARDOWN_FIELDS.
function teardownForm(entry: TabSafety): TabSafety {
  const kept = Object.entries(entry).filter(([key]) => TEARDOWN_FIELDS.has(key));
  return {
    ...(Object.fromEntries(kept) as Partial<TabSafety>),
    state: "agent",
    mode: null,
    sticky: [],
    masked: entry.masked,
  };
}

function inTeardownForm(entry: TabSafety): boolean {
  return (
    entry.state === "agent" &&
    entry.mode === null &&
    entry.sticky.length === 0 &&
    Object.keys(entry).every((key) => TEARDOWN_FIELDS.has(key))
  );
}

// Each entry keeps its masked nodes, secret_typed, and history_move, and drops the rest
// (A22, A26). An entry that is then the default goes, and the key goes with the last one.
export function dropAllSafety(): Promise<void> {
  return changeEntries((entries) => {
    const full = Object.entries(entries).map(
      ([tabId, entry]) => [tabId, withDefaults(entry)] as const,
    );
    if (full.every(([, entry]) => inTeardownForm(entry) && !isDefault(entry))) return entries;
    const next: Entries = {};
    for (const [tabId, entry] of full) {
      const kept = teardownForm(entry);
      if (!isDefault(kept)) next[tabId] = kept;
    }
    return next;
  }).then(() => undefined);
}

// The whole entry moves, a field of a later issue too, and replaces an entry of `to`
// (D78, a replaced tab).
export function moveSafety(from: number, to: number): Promise<void> {
  return changeEntries((entries) => {
    if (from === to || !(from in entries)) return entries;
    const next: Entries = { ...entries, [to]: entries[from] };
    delete next[from];
    return next;
  }).then(() => undefined);
}

// A worker start and a port loss empty each tab set, so no call reaches an old tab (A22,
// A31). The masked nodes and the two fields of R7 (4) stay, because a tab can come back
// through tab_add with the secret still in its field (A26). runTeardown never passes
// `stop`. The check keeps this hook right if that changes.
export async function teardownSafety(reason: TeardownReason): Promise<void> {
  if (reason !== "stop") await dropAllSafety();
}

type Commit = Pick<
  chrome.webNavigation.WebNavigationTransitionCallbackDetails,
  "tabId" | "frameId" | "transitionQualifiers"
>;

// A new document in the top frame (frameId 0) ends the sticky ids, the masked nodes, and
// the flag `cleared` of its tab. The state, the mode, and the handover stay (spec 17.4,
// Teardown and failure; A12, D32, D52). A navigation inside one document sends no
// onCommitted (from general knowledge, not tested live), so a route change of a one-page
// app keeps them. On a tab that got a type_secret, the same commit marks a history move
// (`forward_back`) and ends the mark at any other commit, because Chrome can put the
// typed value back after `back` while no masked node is left (R7 (4); from general
// knowledge, row J12 of #244 measures it). Both changes are one step on the store chain,
// because Chrome sends this event for each top-frame commit of each tab, an agent tab or
// not.
export function handleCommitted({ tabId, frameId, transitionQualifiers }: Commit): void {
  if (frameId !== 0) return;
  const historyMove = transitionQualifiers.includes("forward_back");
  // Each part gives its input for no change, so a commit with no change writes nothing.
  changeTab(tabId, (entry) => withHistoryMove(withoutDocument(entry), historyMove)).catch(
    console.error,
  );
}
