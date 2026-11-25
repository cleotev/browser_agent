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

import { tabGone } from "./cdp_errors.js";
import type { ToolCall } from "./dispatch.js";
import { lastActionEnd, openActions } from "./dispatch.js";
import { dropFollow, noteDeciding, noteFollow } from "./downloads.js";
import { followTab, stripCall, ungroupStray } from "./group.js";
import { blockOf } from "./lists.js";
import { ownerOf } from "./store.js";

export const FOLLOW_MS = 10_000;

// How long the second of onCreated and the navigation target of a new tab can come after
// the first. The target came 1 ms after onCreated in the run of #202, and a Cmd+T gets
// none (I10).
export const TARGET_WAIT_MS = 1_000;

// The first followed tab of each open act or navigate on the source (spec 17.3, Results,
// item 3, and the link_click record of #137). It settles once a tab is in the set, or
// with null when none joined.
const newTabs = new WeakMap<ToolCall, Promise<number | null>>();

// The follow decision of the navigation target of each new tab, by tab id: the tab id when
// the tab joined a set, else null. The order of onCreated and the navigation target is
// not known (from reasoning: #202 saw onCreated first), so the first of the two events
// makes the entry and the second reads it. After TARGET_WAIT_MS an entry that no target
// settled settles with null, and the entry goes.
interface Decision {
  decided: Promise<number | null>;
  settle: (joined: number | null | Promise<number | null>) => void;
}
const decisions = new Map<number, Decision>();

// A settle with a promise follows that promise, so the null of the timer has no effect
// after a target and the wait lasts until a slow join ends.
function decisionOf(tabId: number): Decision {
  const known = decisions.get(tabId);
  if (known !== undefined) return known;
  let settle!: Decision["settle"];
  const decided = new Promise<number | null>((resolve) => {
    settle = resolve;
  });
  const decision = { decided, settle };
  decisions.set(tabId, decision);
  setTimeout(() => {
    settle(null);
    decisions.delete(tabId);
  }, TARGET_WAIT_MS);
  return decision;
}

// A first URL on a block list (spec 17.4, Policy files and block lists, item 11; ruling R13):
// the tab is not followed, and it closes. A tab joins its set only after this event and a
// storage read, so the session rules do not hold its first request (Recorded limits, item 2).
async function decide(tabId: number, source: number, url: string): Promise<number | null> {
  const client = await ownerOf(source);
  if (client === null) return null;
  if (blockOf(url) !== null) {
    await stripCall(() => chrome.tabs.remove(tabId)).catch((thrown: unknown) => {
      if (!tabGone(thrown)) console.error(thrown); // The page can close its tab first.
    });
    return null;
  }
  // Before the join, because the new tab of a target=_blank download closes at once, and its
  // download still needs this source (spec 17.4, Downloads, item 2; ruling R16). A tab that
  // stays open in no set loses the note, so its later close makes it no source (item 12).
  noteFollow(tabId, client, url);
  const end = await followTab(client, tabId, url);
  if (end === "not_followed") dropFollow(tabId);
  return end === "joined" ? tabId : null;
}

// The open acts and navigates are read in the turn of the event, before the owner read,
// so a call that answers during that read still waits for the join. A tab that is not
// followed leaves `new_tab` to the next tab of the call. A download of the origin of the
// target that starts during the decision waits for it in downloads.ts (#334).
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
  if (follows) noteDeciding(tabId, url, joined);
  decisionOf(tabId).settle(joined);
  for (const call of calls) {
    const before = newTabs.get(call);
    newTabs.set(call, before === undefined ? joined : before.then((tab) => tab ?? joined));
  }
}

// A tab that Chrome put in a group at its creation, as a target=_blank tab in the group of
// its source tab, or a Cmd+T next to a grouped tab (spec 17.3, New tabs, decision of
// 2026-11-21, #227). The wait starts in the turn of the event, because the navigation
// target can come next. After the follow decision, or TARGET_WAIT_MS with no target, a
// tab that joined no set goes to ungroupStray, which reads it again and decides. A tab
// that the person drags into a group later fires no onCreated, so it stays.
export function handleTabCreated(tab: chrome.tabs.Tab): void {
  const { id: tabId, groupId } = tab;
  if (tabId === undefined || groupId === chrome.tabGroups.TAB_GROUP_ID_NONE) return;
  decisionOf(tabId)
    .decided.then((joined) => (joined === null ? ungroupStray(tabId, groupId) : undefined))
    .catch(console.error);
}

// `new_tab` of an act, and the new tab of a link_click navigate: the first tab that came
// during the call and joined the set.
export async function newTabOf(call: ToolCall): Promise<number | null> {
  return (await newTabs.get(call)) ?? null;
}
