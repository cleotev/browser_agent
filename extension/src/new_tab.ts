// New tabs and popups (spec 17.3, New tabs; D19, D20, D45, D46, and the record of #202). A
// tab that an agent click opens joins the agent tab set of that client, and the act result
// names it in `new_tab`. webNavigation.onCreatedNavigationTarget names the tab whose page
// opened the new tab as `sourceTabId`, and it alone decides. The `openerTabId` of
// tabs.onCreated is not read: for a target=_blank link with no rel=opener, Chrome gives
// the active tab of the window as the opener, which is not the agent tab when that tab is
// in the back (#202). A Cmd+T of the person gets no navigation target (I10), so it is not
// followed. The source also needs an act or a navigate that is open or ended less than
// FOLLOW_MS before, because the person can open a tab from an agent tab too. A followed
// tab can take the front, as for a person, and LBA does not switch back (D46).

import type { ToolCall } from "./dispatch.js";
import { lastActionEnd, openActions } from "./dispatch.js";
import { followTab } from "./group.js";
import { ownerOf } from "./store.js";

export const FOLLOW_MS = 10_000;

// The first followed tab of each open act or navigate on the source (spec 17.3, Results,
// item 3, and the link_click record of #137). It settles once a tab is in the set, or
// with null when none joined.
const newTabs = new WeakMap<ToolCall, Promise<number | null>>();

function acted(tabId: number): boolean {
  const end = lastActionEnd(tabId);
  return openActions(tabId).length > 0 || (end !== undefined && Date.now() - end < FOLLOW_MS);
}

async function decide(tabId: number, source: number, url: string): Promise<number | null> {
  const client = await ownerOf(source);
  if (client === null) return null;
  return (await followTab(client, tabId, url)) ? tabId : null;
}

// The open acts and navigates are read in the turn of the event, before the owner read,
// so a call that answers during that read still waits for the join. A tab that is not
// followed leaves `new_tab` to the next tab of the call. A new tab has no URL until it
// commits, so the URL of the navigation target stands in (D20).
export function handleNavigationTarget(
  details: chrome.webNavigation.WebNavigationSourceCallbackDetails,
): void {
  const { tabId, sourceTabId: source, url } = details;
  if (!acted(source)) return;
  const joined = decide(tabId, source, url).catch((thrown: unknown) => {
    console.error(thrown);
    return null;
  });
  for (const call of openActions(source)) {
    const before = newTabs.get(call);
    newTabs.set(call, before === undefined ? joined : before.then((tab) => tab ?? joined));
  }
}

// `new_tab` of an act, and the new tab of a link_click navigate: the first tab that came
// during the call and joined the set.
export async function newTabOf(call: ToolCall): Promise<number | null> {
  return (await newTabs.get(call)) ?? null;
}
