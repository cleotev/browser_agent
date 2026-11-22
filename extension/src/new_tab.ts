// New tabs and popups (spec 17.3, New tabs; D19, D20, D45, D46, and the record of #202). A
// tab that an agent click opens joins the agent tab set of that client, and the act result
// names it in `new_tab`. webNavigation.onCreatedNavigationTarget names the tab whose page
// opened the new tab as `sourceTabId`, and it alone decides. The `openerTabId` of
// tabs.onCreated is not read: for a target=_blank link with no rel=opener, Chrome gives
// the active tab of the window as the opener, which is not the agent tab when that tab is
// in the back (#202). A Cmd+T of the person gets no navigation target (I10), so it is not
// followed. The source also needs an act or a navigate that is open or ended less than
// FOLLOW_MS before, because the person can open a tab from an agent tab too. A followed
// tab can take the front, as for a person, and LBA does not switch back (D46). A tab that
// Chrome put in an agent group and that the rule does not take leaves that group (#227).

import type { ToolCall } from "./dispatch.js";
import { lastActionEnd, openActions } from "./dispatch.js";
import { followTab, ungroupStray } from "./group.js";
import { ownerOf } from "./store.js";

export const FOLLOW_MS = 10_000;

// How long a new tab in a group waits for its navigation target. The target came 1 ms
// after onCreated in the run of #202, and a Cmd+T gets none (I10).
export const TARGET_WAIT_MS = 1_000;

// The first followed tab of each open act or navigate on the source (spec 17.3, Results,
// item 3, and the link_click record of #137). It settles once a tab is in the set, or
// with null when none joined.
const newTabs = new WeakMap<ToolCall, Promise<number | null>>();

// The new tabs in a group that wait for their navigation target, by tab id. The entry
// takes the follow decision of the target.
const waiting = new Map<number, (decided: Promise<unknown>) => void>();

// The follow decision of a navigation target that came before onCreated of its tab, by
// tab id. The order of the two events is not known (from reasoning: #202 saw onCreated
// first). onCreated of the tab takes the entry, and TARGET_WAIT_MS removes an entry that
// no onCreated took.
const early = new Map<number, Promise<unknown>>();

async function decide(tabId: number, source: number, url: string): Promise<number | null> {
  const client = await ownerOf(source);
  if (client === null) return null;
  return (await followTab(client, tabId, url)) ? tabId : null;
}

// The open acts and navigates are read in the turn of the event, before the owner read,
// so a call that answers during that read still waits for the join. A tab that is not
// followed leaves `new_tab` to the next tab of the call.
export function handleNavigationTarget(
  details: chrome.webNavigation.WebNavigationSourceCallbackDetails,
): void {
  const { tabId, sourceTabId: source, url } = details;
  const calls = openActions(source);
  const end = lastActionEnd(source);
  const follows = calls.length > 0 || (end !== undefined && Date.now() - end < FOLLOW_MS);
  const joined = follows
    ? decide(tabId, source, url).catch((thrown: unknown) => {
        console.error(thrown);
        return null;
      })
    : Promise.resolve(null);
  const waiter = waiting.get(tabId);
  if (waiter !== undefined) waiter(joined);
  else {
    early.set(tabId, joined);
    setTimeout(() => {
      if (early.get(tabId) === joined) early.delete(tabId);
    }, TARGET_WAIT_MS);
  }
  for (const call of calls) {
    const before = newTabs.get(call);
    newTabs.set(call, before === undefined ? joined : before.then((tab) => tab ?? joined));
  }
}

// A tab that Chrome put in a group at its creation, as a target=_blank tab in the group of
// its source tab, or a Cmd+T next to a grouped tab (spec 17.3, New tabs, decision of
// 2026-11-21, #227). The wait starts in the turn of the event, because the navigation
// target can come next. After the follow decision, or TARGET_WAIT_MS with no target,
// ungroupStray reads the tab again and decides. A tab that the person drags into a group
// later fires no onCreated, so it stays.
export function handleTabCreated(tab: chrome.tabs.Tab): void {
  const { id: tabId, groupId } = tab;
  if (tabId === undefined) return;
  const target = early.get(tabId);
  early.delete(tabId);
  if (groupId === chrome.tabGroups.TAB_GROUP_ID_NONE) return;
  const decided =
    target ??
    new Promise<unknown>((resolve) => {
      const timer = setTimeout(resolve, TARGET_WAIT_MS);
      waiting.set(tabId, (joined) => {
        clearTimeout(timer);
        resolve(joined);
      });
    }).finally(() => waiting.delete(tabId));
  decided.then(() => ungroupStray(tabId, groupId)).catch(console.error);
}

// `new_tab` of an act, and the new tab of a link_click navigate: the first tab that came
// during the call and joined the set.
export async function newTabOf(call: ToolCall): Promise<number | null> {
  return (await newTabs.get(call)) ?? null;
}
