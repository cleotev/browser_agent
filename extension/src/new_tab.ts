// New tabs and popups (spec 17.3, New tabs; D19, D20, D45, D46). A tab that an agent
// click opens joins the agent tab set of that client, and the act result names it in
// `new_tab`. Chrome gives two events for such a tab, in either order: tabs.onCreated
// with `openerTabId`, and webNavigation.onCreatedNavigationTarget with `sourceTabId`.
// A Cmd+T of the person with an agent tab in front gets that tab as its opener too,
// but no navigation target (I10), so the rule needs both. The opener also needs an act
// or a navigate that is open or ended less than FOLLOW_MS before, because a tab of the
// person can have an agent tab as its opener. A tab with no opener is not followed
// (spec 18, item 12). A followed tab can take the front, as for a person, and LBA does
// not switch back (D46).

import type { ToolCall } from "./dispatch.js";
import { lastActionEnd, openActions } from "./dispatch.js";
import { followTab } from "./group.js";
import { ownerOf } from "./store.js";

export const FOLLOW_MS = 10_000;
export const PAIR_MS = 1_000;

// What the events of one new tab said so far. `at` is the time of the first event.
interface Seen {
  at: number;
  opener?: number;
  source?: number;
  url?: string;
  timer: ReturnType<typeof setTimeout>;
}

type Said = Pick<Seen, "opener" | "source" | "url">;

// By the id of the new tab. A worker stop drops it, and the sets with it.
const seen = new Map<number, Seen>();
// The first followed tab of each open act or navigate on the opener (spec 17.3, Results,
// item 3, and the link_click record of #137). It settles once a tab is in the set, or
// with null when none joined.
const newTabs = new WeakMap<ToolCall, Promise<number | null>>();

// The first event waits PAIR_MS for the second, and the second decides.
function meet(tabId: number, said: Said): void {
  const first = seen.get(tabId);
  if (first === undefined) {
    const timer = setTimeout(() => seen.delete(tabId), PAIR_MS);
    seen.set(tabId, { at: Date.now(), ...said, timer });
    return;
  }
  clearTimeout(first.timer);
  seen.delete(tabId);
  follow(tabId, { ...first, ...said });
}

// The calls are read when the second event comes, at most PAIR_MS after the first.
function acted(tabId: number, at: number): boolean {
  const end = lastActionEnd(tabId);
  return openActions(tabId).length > 0 || (end !== undefined && at - end < FOLLOW_MS);
}

// The source is checked as the opener is, so a pair of a person's tab and an agent tab
// is not followed.
async function decide(
  tabId: number,
  opener: number,
  source: number,
  url: string,
): Promise<number | null> {
  const [client, from] = await Promise.all([ownerOf(opener), ownerOf(source)]);
  if (client === null || from !== client) return null;
  return (await followTab(client, tabId, url)) ? tabId : null;
}

// The open acts and navigates are read in the turn of the decision, before the owner
// reads, so a call that answers during those reads still waits for the join. A tab that
// is not followed leaves `new_tab` to the next tab of the call.
function follow(tabId: number, { at, opener, source, url = "" }: Seen): void {
  if (opener === undefined || source === undefined || !acted(opener, at)) return;
  const joined = decide(tabId, opener, source, url).catch((thrown: unknown) => {
    console.error(thrown);
    return null;
  });
  for (const call of openActions(opener)) {
    const before = newTabs.get(call);
    newTabs.set(call, before === undefined ? joined : before.then((tab) => tab ?? joined));
  }
}

export function handleTabCreated(tab: chrome.tabs.Tab): void {
  if (tab.id === undefined || tab.openerTabId === undefined) return;
  meet(tab.id, { opener: tab.openerTabId });
}

export function handleNavigationTarget(
  details: chrome.webNavigation.WebNavigationSourceCallbackDetails,
): void {
  meet(details.tabId, { source: details.sourceTabId, url: details.url });
}

// `new_tab` of an act, and the new tab of a link_click navigate: the first tab that came
// during the call and joined the set.
export async function newTabOf(call: ToolCall): Promise<number | null> {
  return (await newTabs.get(call)) ?? null;
}
