// The agent tab group of each client. Chrome owns tabs and groups, and the set is a
// model of them, so a tab event is a hint: the handler reads the truth and converges
// (spec 17.1, Tabs and groups).

import { detachTab } from "./cdp.js";
import { groupGone, tabFailure, tabGone, tabStripBusy, windowGone } from "./cdp_errors.js";
import { ToolError, onChain } from "./dispatch.js";
import {
  copyPlaces,
  dropTab,
  forgetClient,
  movePlace,
  notePopupGroup,
  placeTab,
  placesOf,
} from "./group_lost.js";
import type { TeardownReason } from "./native.js";
import type { ClientRecord, ClientUpdate, Groups } from "./store.js";
import {
  UNKNOWN_CLIENT,
  addTab,
  adoptGroup,
  colorIndex,
  forgetGroup,
  getClients,
  getGroups,
  getTabSets,
  ownerOf,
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
const DISCONNECTED_PREFIX = "disconnected · ";

// The name stays first after the prefix, because Chrome cuts the end of a title.
function titleOf(name: string): string {
  return `${TITLE_PREFIX}${name}`;
}

// The title of a group that no agent controls (spec 17.3, Orphans).
function disconnectedTitle(name: string): string {
  return `${DISCONNECTED_PREFIX}${name}`;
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

function nameOf(clients: Record<string, ClientRecord>, client: string): string {
  return clients[client]?.client_name ?? UNKNOWN_CLIENT;
}

async function clientTitle(client: string): Promise<string> {
  return titleOf(nameOf(await getClients(), client));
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

// A login popup often closes itself, so a group there gives no group_lost (D47). The
// type is read before the group, because the window can be gone when its last tab is.
// A failed read counts as a normal window, so that a loss is still told (R7). A gone
// window is not logged, because the group call that follows fails on its gone tab.
async function inPopup(windowId: number): Promise<boolean> {
  try {
    return (await chrome.windows.get(windowId)).type === "popup";
  } catch (thrown) {
    if (!windowGone(thrown)) console.error(thrown);
    return false;
  }
}

// Chrome saves the group as soon as it exists, and tab_open closes a tab whose join
// failed. A close of the one tab of a window keeps a saved group, so the new group
// ends first (spec 17.1, Tabs and groups, item 9).
async function makeGroup(client: string, tabId: number, windowId: number): Promise<number> {
  const popup = await inPopup(windowId);
  const groupId = await stripCall(() =>
    chrome.tabs.group({ tabIds: tabId, createProperties: { windowId } }),
  );
  if (popup) notePopupGroup(groupId);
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
// group that stays must not block the close. True when the ungroup ran, so reconcile
// takes the tab out of the set.
export async function endGroup(client: string, tabId: number): Promise<boolean> {
  try {
    const { groupId, windowId } = await chrome.tabs.get(tabId);
    if (groupId === chrome.tabGroups.TAB_GROUP_ID_NONE) return false;
    if ((await chrome.tabs.query({ groupId })).length !== 1) return false;
    if ((await getGroups())[client]?.[windowId] !== groupId) return false;
    await stripCall(() => chrome.tabs.ungroup(tabId));
    return true;
  } catch (thrown) {
    logEndFailure(thrown);
    return false;
  }
}

async function join(client: string, tabId: number, windowId: number): Promise<boolean> {
  const existing = (await getGroups())[client]?.[windowId];
  const known = existing !== undefined && (await joinKnownGroup(tabId, existing));
  const groupId = known ? existing : await makeGroup(client, tabId, windowId);
  if (await addTab(client, tabId, { windowId, groupId })) {
    placeTab(tabId, groupId);
    await reconcile(client, tabId);
    return true;
  }
  // The client went gone during the join. A tab in no set must not stay in a group of
  // an agent, and a new group ends with it, so no `agent ·` title stays (spec 17.3,
  // Orphans).
  await stripCall(() => chrome.tabs.ungroup(tabId)).catch(logEndFailure);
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
  await Promise.all([detachTab(tabId), dropTab(tabId)]);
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
    if (tabGone(thrown)) await dropTab(tabId);
    else console.error(thrown);
    return;
  }
  const groups = await getGroups();
  const { groupId, windowId } = tab;
  // By window and not "any window", so that a stale entry from a drag there and
  // back is corrected, and tabs.group cannot pull a new tab into another window.
  if (groups[client]?.[windowId] === groupId) {
    movePlace(tabId, groupId);
    return;
  }
  // A -1 read in a drag (unverified) also gives a false group_lost here.
  if (groupId === chrome.tabGroups.TAB_GROUP_ID_NONE || ownedByOther(groups, client, groupId)) {
    await leave(tabId);
    return;
  }
  // A failed read leaves the set alone, and the next event decides.
  const group = await chrome.tabGroups.get(groupId).catch(console.error);
  if (group === undefined) return;
  // A moved group keeps its id and its title (from source, not tested live). Any
  // other title is a group of the user, so the user took the tab. A `disconnected ·`
  // title never matches, because it does not start with TITLE_PREFIX, so a new daemon
  // never takes an orphan group (spec 17.3, Orphans).
  if (group.title === (await clientTitle(client))) {
    await adoptGroup(client, windowId, groupId);
    movePlace(tabId, groupId);
  } else {
    await leave(tabId);
  }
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

// A group that the person closed has no title to change.
function logRetitleFailure(thrown: unknown): void {
  if (!groupGone(thrown)) console.error(thrown);
}

// Together, so that a drag costs one retry delay and not one for each. A title-only
// update keeps the color.
async function retitleEach(titles: Iterable<[number, string]>): Promise<void> {
  await Promise.all(
    [...titles].map(([groupId, title]) =>
      stripCall(() => chrome.tabGroups.update(groupId, { title })).catch(logRetitleFailure),
    ),
  );
}

function retitleAll(groupIds: Iterable<number>, title: string): Promise<void> {
  return retitleEach([...groupIds].map((groupId): [number, string] => [groupId, title]));
}

// The take and the name read go on the store chain in this turn, so a hello that
// follows changes neither. They are not on the client chain, so a join in flight
// cannot delay them, and the join's addTab then sees the client on the gone list.
// The tabs stay open, and their groups show that no agent controls them (spec 17.3,
// Orphans). Known limit (from reasoning, not tested): the busy-strip retry of a hello
// rename already in flight can land after this title.
export async function dropClient(client: string): Promise<void> {
  const [{ tabs, groupIds }, clients] = await Promise.all([takeTabSet(client), getClients()]);
  const placed = forgetClient(client, tabs);
  const title = disconnectedTitle(nameOf(clients, client));
  await Promise.all([
    ...tabs.map((tabId) => detachTab(tabId)),
    retitleAll(new Set([...groupIds, ...placed]), title),
  ]);
}

export async function retitleGroups({ client, previous, record }: ClientUpdate): Promise<void> {
  if (previous?.client_name === record.client_name) return;
  const title = titleOf(record.client_name);
  await onChain(chains, client, async () => {
    await retitleAll(Object.values((await getGroups())[client] ?? {}), title);
  });
}

// After a browser restart or an extension reload the store is empty, so at a start
// only the title tells which groups were agent groups.
async function queryGroups(): Promise<chrome.tabGroups.TabGroup[]> {
  try {
    return await chrome.tabGroups.query({});
  } catch (thrown) {
    console.error(thrown);
    return [];
  }
}

// Each client goes gone in a teardown, so each group in the store is an orphan (spec
// 17.3, Orphans). The reads go on the store chain before the first await, because the
// clear is next. It writes no storage. A stop keeps the clients.
export async function orphanGroups(reason: TeardownReason): Promise<void> {
  if (reason === "stop") return;
  // Before the first await, because forgetLosses clears the places in this turn.
  const placed = copyPlaces();
  const stored = Promise.all([getGroups(), getClients(), getTabSets()]);
  const found: Promise<chrome.tabGroups.TabGroup[]> =
    reason === "worker_start" ? queryGroups() : Promise.resolve([]);
  const [[groups, clients, sets], all] = await Promise.all([stored, found]);
  // By group id, so that no group changes twice and the stored name wins.
  const titles = new Map<number, string>();
  for (const client of new Set([...Object.keys(groups), ...Object.keys(sets)])) {
    const title = disconnectedTitle(nameOf(clients, client));
    const ids = [...Object.values(groups[client] ?? {}), ...placesOf(sets[client] ?? [], placed)];
    for (const groupId of ids) titles.set(groupId, title);
  }
  for (const { id, title = "" } of all) {
    if (titles.has(id) || !title.startsWith(TITLE_PREFIX)) continue;
    titles.set(id, disconnectedTitle(title.slice(TITLE_PREFIX.length)));
  }
  await retitleEach(titles);
}
