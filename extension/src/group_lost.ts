// The group_lost producer (spec 17.3, Events). No Chrome event says that the person
// closed a group: tabGroups.onRemoved also fires on an ungroup and a move. So the
// worker keeps the group of each set tab, counts the one removal that takes a tab out
// of the set, and after a short window sends one event for each group of a client
// that has no set tab left. Each worker start clears the sets, so this state is in
// memory, as `links` in cdp.ts. Known limit (from reasoning, not tested): a group
// whose tabs leave over more than the window gives one event with only the later tabs.

import { runHook } from "./dispatch.js";
import { sendEvent } from "./native.js";
import { getTabSets, removeTab } from "./store.js";

export const LOST_BATCH_MS = 100;

// A tab that left the set of its owner: a close (tabs.onRemoved), a tab_close, or a leave
// of reconcile when the person drags the tab out of the agent group (plan R17).
export interface TabDrop {
  tabId: number;
  owner: string;
}

export type DropHook = (drop: TabDrop) => void | Promise<void>;

const dropHooks: DropHook[] = [];

// The group of each set tab. The removal needs it, because Chrome deletes the group
// before tabs.onRemoved, and a pulled tab already shows its new window.
const places = new Map<number, number>();
// A login popup often closes itself, so its group gives no event (D47).
const popupGroups = new Set<number>();
// The tabs of a tab_close in flight. The agent's own close gives no event. The removal
// that takes the tab out of the set uses the mark up. After its ungroup, tab_close
// keeps the mark, because reconcile can take the tab out after the call ends. Known
// limits (from reasoning, not tested): a remove that never ends, or a failed reconcile
// read after the ungroup when the remove fails too, keeps the mark, and a later close
// of that tab by the person then gives no group_lost.
const closing = new Set<number>();
// The removals that wait for the flush, by client and group.
const pending = new Map<string, { client: string; groupId: number; tabIds: number[] }>();
let timer: ReturnType<typeof setTimeout> | null = null;

// Each path that adds a tab to a set calls this, or the loss of its group cannot be told.
export function placeTab(tabId: number, groupId: number): void {
  places.set(tabId, groupId);
}

// A reconcile that ends after its client went gone cannot add a place back.
export function movePlace(tabId: number, groupId: number): void {
  if (places.has(tabId)) places.set(tabId, groupId);
}

// A replaced tab keeps its group (plan R17, D78). Without the move, a close of the new id
// would send no group_lost, and the flush would count the group as empty while the tab is
// still in it.
export function replacePlace(from: number, to: number): void {
  const groupId = places.get(from);
  if (groupId === undefined) return;
  places.delete(from);
  places.set(to, groupId);
}

export function notePopupGroup(groupId: number): void {
  popupGroups.add(groupId);
}

export function markClose(tabId: number): void {
  closing.add(tabId);
}

export function unmarkClose(tabId: number): void {
  closing.delete(tabId);
}

// Each store whose state ends when a tab leaves its set registers here: the prompts
// (#249) and the handover (#254). A hook runs once for each removal that had an owner.
export function onTabDropped(hook: DropHook): void {
  dropHooks.push(hook);
}

// Every removal from the set comes here. Only the step that took the tab out gets
// the owner, so a tab counts once, also when onRemoved, reconcile, and tab_close race.
export async function dropTab(tabId: number): Promise<void> {
  const owner = await removeTab(tabId);
  if (owner === null) return;
  noteRemoval(owner, tabId);
  for (const hook of dropHooks) runHook(hook, { tabId, owner });
}

// The mark goes before any return, so that it is always used up.
function noteRemoval(client: string, tabId: number): void {
  const groupId = places.get(tabId);
  places.delete(tabId);
  const closed = closing.delete(tabId);
  if (closed || groupId === undefined || popupGroups.has(groupId)) return;
  const key = `${client} ${groupId}`;
  const entry = pending.get(key);
  if (entry === undefined) pending.set(key, { client, groupId, tabIds: [tabId] });
  else entry.tabIds.push(tabId);
  // The window runs from the first removal, as for debugger_detached.
  timer ??= setTimeout(() => {
    flush().catch(console.error);
  }, LOST_BATCH_MS);
}

// The read waits for the removals already on the store chain, so the tabs of one
// close go in one event. The batch is taken after the read, so that a removal during
// the read joins it. A group with a set tab left is not lost. The timer clears first,
// as in cdp.ts, so that a teardown during the read cannot lose the handle of a new one.
async function flush(): Promise<void> {
  timer = null;
  const sets = await getTabSets();
  const batch = [...pending.values()];
  pending.clear();
  for (const { client, groupId, tabIds } of batch) {
    if ((sets[client] ?? []).some((id) => places.get(id) === groupId)) continue;
    sendEvent({ name: "group_lost", client, tab_ids: tabIds }); // False means no port: drop it.
  }
}

// The groups that hold these tabs. A group that left the `groups` key, as a second
// group in one window after a move, is still a group of the client (spec 17.3, Orphans).
export function placesOf(tabIds: Iterable<number>, from: ReadonlyMap<number, number>): number[] {
  const ids: number[] = [];
  for (const tabId of tabIds) {
    const groupId = from.get(tabId);
    if (groupId !== undefined) ids.push(groupId);
  }
  return ids;
}

// A teardown clears the sets with no removal, so the places go too. The caller gets
// them, to find the groups of the tabs.
export function takePlaces(): ReadonlyMap<number, number> {
  const taken = new Map(places);
  places.clear();
  return taken;
}

// client_gone took the set, so its places, marks, and waiting removals go too. The
// client is gone, so an event would reach no daemon. It gives the groups of the tabs.
export function forgetClient(client: string, tabIds: number[]): number[] {
  const groupIds = placesOf(tabIds, places);
  for (const tabId of tabIds) {
    places.delete(tabId);
    closing.delete(tabId);
  }
  for (const [key, entry] of pending) {
    if (entry.client === client) pending.delete(key);
  }
  return groupIds;
}

// A teardown clears the sets with no removal, and the port is gone. orphanGroups takes
// the places.
export function forgetLosses(): void {
  popupGroups.clear();
  closing.clear();
  pending.clear();
  if (timer !== null) clearTimeout(timer);
  timer = null;
}
