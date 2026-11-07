// The agent tab group of each client. Chrome owns tabs and groups, and the set is a
// model of them, so a tab event is a hint: the handler reads the truth and converges
// (spec 17.1, Tabs and groups).

import { detachTab } from "./cdp.js";
import { tabFailure, tabGone, tabStripBusy } from "./cdp_errors.js";
import { ToolError, onChain } from "./dispatch.js";
import type { ClientUpdate, Groups } from "./store.js";
import {
  UNKNOWN_CLIENT,
  addTab,
  adoptGroup,
  colorIndex,
  forgetGroup,
  getClients,
  getGroups,
  ownerOf,
  removeTab,
  takeTabSet,
} from "./store.js";

export const COLORS: readonly `${chrome.tabGroups.Color}`[] = [
  "blue",
  "red",
  "yellow",
  "green",
  "pink",
  "purple",
  "cyan",
  "orange",
  "grey",
];
const STRIP_RETRY_MS = 500;

const TITLE_PREFIX = "agent · ";

// The name stays first after the prefix, because Chrome cuts the end of a title.
function titleOf(name: string): string {
  return `${TITLE_PREFIX}${name}`;
}

// One chain for each client, so that two joins in one window make one group and a
// retitle waits for a group that is being made.
const chains = new Map<string, Promise<unknown>>();

export async function stripCall<T>(call: () => Promise<T>): Promise<T> {
  try {
    return await call();
  } catch (thrown) {
    if (!tabStripBusy(thrown)) throw thrown;
  }
  await new Promise((resolve) => setTimeout(resolve, STRIP_RETRY_MS));
  return call();
}

async function clientTitle(client: string): Promise<string> {
  const clients = await getClients();
  return titleOf(clients[client]?.client_name ?? UNKNOWN_CLIENT);
}

// A stale id must not block a window, so any failure that is not about the tab or
// the tab strip forgets the id, also if a Chrome text changes.
async function joinKnownGroup(tabId: number, groupId: number): Promise<boolean> {
  try {
    await stripCall(() => chrome.tabs.group({ tabIds: tabId, groupId }));
    return true;
  } catch (thrown) {
    if (tabStripBusy(thrown) || tabGone(thrown)) throw thrown;
    await forgetGroup(groupId);
    return false;
  }
}

// The close or the call that follows reports a gone tab and a busy strip.
function logEndFailure(thrown: unknown): void {
  if (!tabGone(thrown) && !tabStripBusy(thrown)) console.error(thrown);
}

// Chrome saves the group as soon as it exists, and tab_open closes a tab whose join
// failed. A close of the one tab of a window keeps a saved group, so the new group
// ends first (spec 17.1, Tabs and groups, item 9).
async function makeGroup(client: string, tabId: number, windowId: number): Promise<number> {
  const groupId = await stripCall(() =>
    chrome.tabs.group({ tabIds: tabId, createProperties: { windowId } }),
  );
  try {
    const title = await clientTitle(client);
    const color = COLORS[(await colorIndex(client)) % COLORS.length];
    await stripCall(() => chrome.tabGroups.update(groupId, { title, color }));
  } catch (thrown) {
    await stripCall(() => chrome.tabs.ungroup(tabId)).catch(logEndFailure);
    throw thrown;
  }
  return groupId;
}

// The ungroup of the last tab of a group deletes the saved group, also when the close
// that follows closes the window, which a remove alone does not (spec 17.1, Tabs and
// groups, item 9). Only the client's group in the window of the tab ends, so a tab
// that the user moved to a group of the user's own, before reconcile took it out of
// the set, never deletes that group. The ungroup fires onUpdated, and reconcile then
// detaches the tab and takes it out of the set. It never throws, because a saved
// group that stays must not block the close.
export async function endGroup(client: string, tabId: number): Promise<void> {
  try {
    const { groupId, windowId } = await chrome.tabs.get(tabId);
    if (groupId === chrome.tabGroups.TAB_GROUP_ID_NONE) return;
    if ((await chrome.tabs.query({ groupId })).length !== 1) return;
    if ((await getGroups())[client]?.[windowId] !== groupId) return;
    await stripCall(() => chrome.tabs.ungroup(tabId));
  } catch (thrown) {
    logEndFailure(thrown);
  }
}

async function join(client: string, tabId: number, windowId: number): Promise<boolean> {
  const existing = (await getGroups())[client]?.[windowId];
  const known = existing !== undefined && (await joinKnownGroup(tabId, existing));
  const groupId = known ? existing : await makeGroup(client, tabId, windowId);
  if (await addTab(client, tabId, { windowId, groupId })) {
    await reconcile(client, tabId);
    return true;
  }
  await detachTab(tabId);
  return false;
}

// It ends after the set write, so a tab_open can answer on it. False means that the
// client went gone. The tab is not in the set until the write, so any event of the
// join stops at the owner check, and the join looks again after the write. A tab
// that closed or left in that time is then not in the set, and the next call on it
// returns unknown_tab.
export function joinGroup(client: string, tabId: number, windowId: number): Promise<boolean> {
  return onChain(chains, client, async () => {
    try {
      return await join(client, tabId, windowId);
    } catch (thrown) {
      throw new ToolError(tabFailure(thrown, tabId, "the tab group change"));
    }
  });
}

// Both start in one turn, so a late call finds neither the session nor the tab.
async function leave(tabId: number): Promise<void> {
  await Promise.all([detachTab(tabId), removeTab(tabId)]);
}

function ownedByOther(groups: Groups, client: string, groupId: number): boolean {
  return Object.entries(groups).some(
    ([other, windows]) => other !== client && Object.values(windows).includes(groupId),
  );
}

async function reconcile(client: string, tabId: number): Promise<void> {
  let tab: chrome.tabs.Tab;
  try {
    tab = await chrome.tabs.get(tabId);
  } catch (thrown) {
    // onRemoved owns a close, but it finds nothing if the close beat the set write.
    if (tabGone(thrown)) await removeTab(tabId);
    else console.error(thrown);
    return;
  }
  const groups = await getGroups();
  const { groupId, windowId } = tab;
  // By window and not "any window", so that a stale entry from a drag there and
  // back is corrected, and tabs.group cannot pull a new tab into another window.
  if (groups[client]?.[windowId] === groupId) return;
  if (groupId === chrome.tabGroups.TAB_GROUP_ID_NONE || ownedByOther(groups, client, groupId)) {
    await leave(tabId);
    return;
  }
  // A failed read leaves the set alone, and the next event decides.
  const group = await chrome.tabGroups.get(groupId).catch(console.error);
  if (group === undefined) return;
  // A moved group keeps its id and its title (from source, not tested live). Any
  // other title is a group of the user, so the user took the tab.
  if (group.title === (await clientTitle(client))) await adoptGroup(client, windowId, groupId);
  else await leave(tabId);
}

// `groupId` in the event is -1 during a group move and before a close (from source,
// not tested live), so it only says to look again.
export async function handleTabUpdated(
  tabId: number,
  changeInfo: { groupId?: number },
): Promise<void> {
  if (changeInfo.groupId === undefined) return;
  try {
    const client = await ownerOf(tabId);
    if (client !== null) await onChain(chains, client, () => reconcile(client, tabId));
  } catch (thrown) {
    console.error(thrown);
  }
}

// The take goes on the store chain in this turn. It is not on the client chain, so
// a join in flight cannot delay the detach, and the join's addTab then sees the
// client on the gone list. No group changes: the tabs stay where they are.
export async function dropClient(client: string): Promise<void> {
  const tabs = await takeTabSet(client);
  await Promise.all(tabs.map((tabId) => detachTab(tabId)));
}

export async function retitleGroups({ client, previous, record }: ClientUpdate): Promise<void> {
  if (previous?.client_name === record.client_name) return;
  const title = titleOf(record.client_name);
  await onChain(chains, client, async () => {
    const ids = Object.values((await getGroups())[client] ?? {});
    // Together, so that a drag costs the chain one retry delay and not one for each.
    await Promise.all(
      ids.map((groupId) =>
        stripCall(() => chrome.tabGroups.update(groupId, { title })).catch(console.error),
      ),
    );
  });
}
