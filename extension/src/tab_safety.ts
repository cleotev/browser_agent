// The safety state of each tab, in the session key tab_safety (spec 17.4, Storage, and
// Teardown and failure; plan 5.1, 5.2, A22, A26, R7, and R17). It lives through a
// debugger detach, a Stop, and a tab that leaves its agent set. The features write it: the
// state and the handover (#254), the mode and `cleared` (#262), the sticky ids (#255),
// the masked nodes and `secret_typed` (#259), `captcha_done` (#257, #468), and
// `secret_in_page` (#544). Each access is one step on the store chain, so a read sees the
// writes before it.
//
// The rules of an entry (#251): a tab with no entry reads the default, and a change whose
// result is the default removes the entry, and the key goes with the last one. A field
// that this module does not know stays through each change. An optional field is present
// or absent, never undefined or false. A step with no change writes nothing. The default
// is in store.ts, because the repaint rule of the pages (shownChange) reads it too (#255).

import type { TeardownReason } from "./native.js";
import type { Handover, MaskedNode, NodeKey, TabMode, TabSafety } from "./store.js";
import { STORAGE_KEYS, changeSession, isDefaultSafety, safetyWithDefaults, withoutTabs } from "./store.js";

type Entries = Record<string, TabSafety>;
type OptionalField = "handover" | "cleared" | "secret_typed" | "history_move" | "captcha_done" | "secret_in_page";

// What a worker start and a port loss keep (A26, plan R7 (4)). The state, the mode, the
// sticky ids, and each other field go back to the default, also a field of a later issue,
// which adds its name here if it must stay. A teardown does not change the document, so the
// flag `secret_in_page` stays too (#544, AM80). It comes last, in the order of
// markSecretTyped, so a teardown of a kept entry sees no change.
const TEARDOWN_KEPT = ["masked", "secret_typed", "history_move", "secret_in_page"] as const;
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

// Two keys of one node. rules.ts reads the sticky ids with it (#255).
export function sameKey(a: NodeKey, b: NodeKey): boolean {
  return a.node === b.node && a.frame === b.frame;
}

// For a mode or a handover. Two equal values in another key order count as a change and
// cost one write, which does no harm.
function same(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

// The tabs in state `user` after the last step of changeEntries, a synchronous copy of the stored
// truth (#414): the event path of network.ts reads it in the turn of a CDP event, so it adds no
// entry while the person has the tab and keeps the order of the events, which an async read of
// the store would not. Each writer of tab_safety goes through changeEntries, so the copy holds the
// state after each step, in the order of the chain. Before the first step of a worker it is
// empty, and the teardown of a worker start (dropAllSafety) sets each state to `agent` anyway.
const userTabs = new Set<number>();

function mirrorUser(entries: Entries): void {
  userTabs.clear();
  for (const [tabId, { state }] of Object.entries(entries)) {
    if (state === "user") userTabs.add(Number(tabId));
  }
}

export function isUserTab(tabId: number): boolean {
  return userTabs.has(tabId);
}

// One step over all entries. `change` returns its input for no change. An empty map
// removes the key. It gives the entries after the step, and refreshes the copy of userTabs.
function changeEntries(change: (entries: Entries) => Entries): Promise<Entries> {
  return changeSession(STORAGE_KEYS.tabSafety, (stored) => {
    const entries = stored ?? {};
    const next = change(entries);
    if (next === entries) return stored;
    return Object.keys(next).length === 0 ? undefined : next;
  }).then((entries) => {
    const all = entries ?? {};
    mirrorUser(all);
    return all;
  });
}

// One step for one tab, on top of changeEntries: `change` gets the entry, or the default,
// and returns its input for no change.
function changeTab(tabId: number, change: (entry: TabSafety) => TabSafety): Promise<void> {
  return changeEntries((entries) => {
    const stored = entries[tabId];
    const entry = safetyWithDefaults(stored);
    const next = change(entry);
    if (next === entry) return entries;
    if (!isDefaultSafety(next)) return { ...entries, [tabId]: next };
    return withoutTabs(entries, [tabId]) ?? entries; // No entry and the default: no change.
  }).then(() => undefined);
}

// A fresh copy, with the default for a tab with no entry.
export async function safetyOf(tabId: number): Promise<TabSafety> {
  return safetyWithDefaults((await safetyEntries())[tabId]);
}

export function setState(tabId: number, state: TabSafety["state"]): Promise<void> {
  return changeTab(tabId, (entry) => (entry.state === state ? entry : { ...entry, state }));
}

// null for no mode.
export function setMode(tabId: number, mode: TabMode | null): Promise<void> {
  return changeTab(tabId, (entry) => (same(entry.mode, mode) ? entry : { ...entry, mode }));
}

// The start of an injection mode (#262): the mode in one step, unless the document has the
// flag `cleared` (A12) or the tab has an injection mode already, so a second control keeps the
// first alert. It gives true when it wrote the mode.
export async function beginMode(tabId: number, mode: TabMode): Promise<boolean> {
  let began = false;
  await changeTab(tabId, (entry) => {
    if (entry.cleared === true || entry.mode?.reason === "injection") return entry;
    began = true;
    return { ...entry, mode };
  });
  return began;
}

// Clear (#262, A12): the injection mode goes and the flag `cleared` of the document is set, in
// one step. It gives the mode that went, or null for a tab with no injection mode, which
// changes nothing.
export async function takeMode(tabId: number): Promise<TabMode | null> {
  let taken: TabMode | null = null;
  await changeTab(tabId, (entry) => {
    if (entry.mode?.reason !== "injection") return entry;
    taken = entry.mode;
    return { ...withField(entry, "cleared", true), mode: null };
  });
  return taken;
}

// null removes the record.
export function setHandover(tabId: number, handover: Handover | null): Promise<void> {
  return changeTab(tabId, (entry) =>
    same(entry.handover ?? null, handover)
      ? entry
      : withField(entry, "handover", handover ?? undefined),
  );
}

// Every entry, a fresh copy, for a read across tabs: the handover records (#254), and the eval_js
// check of the tabs of a client (secrets.ts, checkScript; #548).
export function safetyEntries(): Promise<Entries> {
  return changeEntries((entries) => entries);
}

// The start of a handover (#254): state `user` and the record in one step, so no read sees
// one without the other. A tab in state `user` keeps its first record, and this gives false.
export async function beginHandover(tabId: number, handover: Handover): Promise<boolean> {
  let began = false;
  await changeTab(tabId, (entry) => {
    if (entry.state === "user") return entry;
    began = true;
    return { ...withField(entry, "handover", handover), state: "user" };
  });
  return began;
}

// The end of a handover (#254): state `agent` and no record, in one step. The mode, the
// sticky ids, the masked nodes, and each other field stay. It gives the record, or null
// for a tab with none. With `done` (the Done of the person), the end of a CAPTCHA record
// also sets `captcha_done` in the same step (#257; captcha.ts says why), and so does the end
// of a request record when `done.sign` says that the stored tree of the tab showed a sign at
// Done (#468; handover.ts reads it). The kind is read here, in the step, so the rule is too.
export async function takeHandover(tabId: number, done?: { sign: boolean }): Promise<Handover | null> {
  let taken: Handover | null = null;
  await changeTab(tabId, (entry) => {
    taken = entry.handover ?? null;
    if (entry.state === "agent" && taken === null) return entry;
    const next: TabSafety = { ...withField(entry, "handover", undefined), state: "agent" };
    return done !== undefined && taken !== null && (taken.kind === "captcha" || done.sign) ? withField(next, "captcha_done", true) : next;
  });
  return taken;
}

// One step over the handover records (#254): `change` gives the new record, or its input
// for no change. It gives each tab id whose record changed, with the new record.
export async function updateHandovers(
  change: (handover: Handover, tabId: number) => Handover,
): Promise<[number, Handover][]> {
  const changed: [number, Handover][] = [];
  await changeEntries((entries) => {
    let next = entries;
    for (const [key, entry] of Object.entries(entries)) {
      if (entry.handover === undefined) continue;
      const handover = change(entry.handover, Number(key));
      if (handover === entry.handover) continue;
      changed.push([Number(key), handover]);
      next = { ...next, [key]: { ...entry, handover } };
    }
    return next;
  });
  return changed;
}

// The same step over the injection modes (#262), whose alerts share the surfaces of the
// handover records. It gives each tab id whose mode changed.
export async function updateModes(change: (mode: TabMode, tabId: number) => TabMode): Promise<number[]> {
  const changed: number[] = [];
  await changeEntries((entries) => {
    let next = entries;
    for (const [key, entry] of Object.entries(entries)) {
      if (entry.mode?.reason !== "injection") continue;
      const mode = change(entry.mode, Number(key));
      if (mode === entry.mode) continue;
      changed.push(Number(key));
      next = { ...next, [key]: { ...entry, mode } };
    }
    return next;
  });
  return changed;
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

// The kind of a masked node (#419, AM45; store.ts, MaskedNode).
export type FieldKind = NonNullable<MaskedNode["field"]>;

// The record of a type_secret (#259). `password` says that the node is an <input type="password">
// now, or that the record that the fill read had the mark (#309): a new record gets the mark, a
// stored record with none gets it, and a record keeps it once it has it, so a show-password toggle
// cannot take it away. `field` is the kind of the node at this type_secret (#419): a new record
// gets it, and a stored record gets it when it has none or another kind. Both changes of a stored
// record go in one write, and each other property of it stays. A call with no `field` writes none.
export function maskNode(tabId: number, key: NodeKey, password = false, field?: FieldKind): Promise<void> {
  const patch: Pick<MaskedNode, "password" | "field"> = {
    ...(password ? { password: true } : {}),
    ...(field === undefined ? {} : { field }),
  };
  return changeTab(tabId, (entry) => {
    const at = entry.masked.findIndex((stored) => sameKey(stored, key));
    if (at === -1) return { ...entry, masked: [...entry.masked, { ...keyOf(key), ...patch }] };
    const stored = entry.masked[at];
    if ((!password || stored.password === true) && (field === undefined || stored.field === field)) return entry;
    return { ...entry, masked: entry.masked.with(at, { ...stored, ...patch }) };
  });
}

export function unmaskNode(tabId: number, ...keys: NodeKey[]): Promise<void> {
  return unmaskWhere(tabId, (stored) => keys.some((key) => sameKey(stored, key)));
}

// The masked nodes that `ends` takes go, in one step, so a mask that a type_secret writes
// meanwhile cannot be lost between a read and a write. #259 runs it at each stored tree for a
// field that is empty, and for a full tree read of the frame that has no node with the id
// (R7 (3)).
export function unmaskWhere(tabId: number, ends: (key: NodeKey) => boolean): Promise<void> {
  return changeTab(tabId, (entry) => {
    const masked = entry.masked.filter((stored) => !ends(stored));
    return masked.length === entry.masked.length ? entry : { ...entry, masked };
  });
}

// A type_secret ran on the tab (R7 (4)) and in its document (#544, AM80). secret_typed stays until
// the tab closes. secret_in_page is a flag of the document (DOCUMENT_FLAGS): the next top-frame
// commit ends it, and eval_js refuses while it holds, on this tab and on each tab of the client
// on its site (secrets.ts, checkScript; #548).
export function markSecretTyped(tabId: number): Promise<void> {
  return changeTab(tabId, (entry) =>
    entry.secret_in_page === true ? entry : { ...entry, secret_typed: true, secret_in_page: true },
  );
}

// Sets history_move for a commit that is a history move, and ends it at any other commit
// (plan R7 (4)). Only an entry with secret_typed carries the mark, so a commit on any other
// tab writes nothing.
function withHistoryMove(entry: TabSafety, historyMove: boolean): TabSafety {
  return entry.secret_typed !== true || (entry.history_move === true) === historyMove
    ? entry
    : withField(entry, "history_move", historyMove ? true : undefined);
}

// While it is true, the mask of secrets.ts covers each text field of the tab, and screenshot
// returns secret_visible (plan R7 (4); spec 17.4, Secrets, item 18 (3)).
export function masksAll({ secret_typed: typed, history_move: moved }: TabSafety): boolean {
  return typed === true && moved === true;
}

export async function masksAllText(tabId: number): Promise<boolean> {
  return masksAll(await safetyOf(tabId));
}

// The flags of one document (A12, #257, #544).
const DOCUMENT_FLAGS = ["cleared", "captcha_done", "secret_in_page"] as const;

// Ends the state of one document: the sticky ids, the masked nodes, and the flags of
// DOCUMENT_FLAGS. The state, the mode, the handover, the two fields of plan R7 (4), and a
// field of a later issue stay.
function withoutDocument(entry: TabSafety): TabSafety {
  if (entry.sticky.length === 0 && entry.masked.length === 0 && DOCUMENT_FLAGS.every((key) => !(key in entry))) {
    return entry;
  }
  let next: TabSafety = { ...entry, sticky: [], masked: [] };
  for (const key of DOCUMENT_FLAGS) next = withField(next, key, undefined);
  return next;
}

export function clearDocument(tabId: number): Promise<void> {
  return changeTab(tabId, withoutDocument);
}

// A tab close ends the whole entry, secret_typed too.
export function dropSafety(tabId: number): Promise<void> {
  return changeEntries((entries) => withoutTabs(entries, [tabId]) ?? entries).then(
    () => undefined,
  );
}

// The form that a teardown leaves: the default, with only the fields of TEARDOWN_KEPT.
function teardownForm(entry: TabSafety): TabSafety {
  const kept = TEARDOWN_KEPT.filter((key) => key in entry).map((key) => [key, entry[key]]);
  return safetyWithDefaults(Object.fromEntries(kept));
}

// Each injection mode goes, in one step (#262): the end of a mode that a control wrote after
// dropAllSafety of a teardown. An entry that is then the default goes.
export function dropModes(): Promise<void> {
  return changeEntries((entries) => {
    let next = entries;
    for (const [key, entry] of Object.entries(entries)) {
      if (entry.mode?.reason !== "injection") continue;
      const left = { ...entry, mode: null };
      next = isDefaultSafety(left) ? (withoutTabs(next, [Number(key)]) ?? next) : { ...next, [key]: left };
    }
    return next;
  }).then(() => undefined);
}

// Each entry keeps the fields of TEARDOWN_KEPT and drops the rest (A22, A26). An entry that is
// then the default goes, and the key goes with the last one. An entry with another key order
// counts as a change and costs one write.
export function dropAllSafety(): Promise<void> {
  return changeEntries((entries) => {
    const next: Entries = {};
    for (const [tabId, entry] of Object.entries(entries)) {
      const kept = teardownForm(entry);
      if (!isDefaultSafety(kept)) next[tabId] = kept;
    }
    return same(next, entries) ? entries : next;
  }).then(() => undefined);
}

// The whole entry moves, a field of a later issue too, and replaces an entry of `to`
// (D78, a replaced tab).
export function moveSafety(from: number, to: number): Promise<void> {
  return changeEntries((entries) => {
    if (from === to || !(from in entries)) return entries;
    return { ...withoutTabs(entries, [from]), [to]: entries[from] };
  }).then(() => undefined);
}

// A worker start and a port loss empty each tab set, so no call reaches an old tab (A22,
// A31). The fields of TEARDOWN_KEPT stay, because a tab can come back through tab_add with
// the secret still in its field or in its page (A26, #544).
// runTeardown never passes `stop`. The check keeps this hook right if that changes.
export async function teardownSafety(reason: TeardownReason): Promise<void> {
  if (reason !== "stop") await dropAllSafety();
}

type Commit = Pick<
  chrome.webNavigation.WebNavigationTransitionCallbackDetails,
  "tabId" | "frameId" | "transitionQualifiers"
>;

// A new document in the top frame (frameId 0) ends the sticky ids, the masked nodes, and
// the flags of DOCUMENT_FLAGS of its tab. The state, the mode, and the handover stay (spec
// 17.4, Teardown and failure; A12, D32, D52; #544). A navigation inside one document sends
// no onCommitted (from general knowledge, not tested live), so a route change of a one-page
// app keeps them. A prerendered page commits with another frameId, and its activation may
// send no commit of frame 0, so it keeps them too (from general knowledge, not tested live;
// the safe direction). On a tab that got a type_secret, the same commit marks a history
// move (`forward_back`) and ends the mark at any other commit, because Chrome can put the
// typed value back after `back` while no masked node is left (plan R7 (4); from general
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
