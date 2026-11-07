// tab_open, tab_close, and tab_list. They use Chrome extension APIs only (spec
// 18.1), so each sends no CDP. Dispatch runs the owner check on a call with a
// `tab_id`, and tab_open has none, so it runs beside the tab's calls and a tab_close
// can reach a tab that is still loading.

import { stripFailure, tabFailure, tabGone, tabStripBusy } from "../cdp_errors.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError, unknownTabError } from "../dispatch.js";
import { joinGroup, stripCall } from "../group.js";
import { waitForLoad } from "../load_wait.js";
import { getGroups, getTabs, removeTab } from "../store.js";
import { type LiveTab, liveTabs, loadedPage, pageHeader } from "../tab_read.js";

const BLANK = "about:blank";

async function pickWindow(windows: chrome.windows.Window[], client: string): Promise<number> {
  const own = (await getGroups())[client] ?? {};
  const held = windows.find(({ id }) => id !== undefined && own[id] !== undefined);
  return (held ?? windows.find(({ focused }) => focused) ?? windows[0]).id as number;
}

// `tabs.create` refuses with no window, and only `normal` counts, because the
// default filter of `getAll` also gives popups. `active` and `focused` default to
// true, and the agent must not take the user's focus. `focused: false` with no
// window open on macOS is unverified, and so is that a background tab's load is
// never deferred.
async function createTab(client: string, url: string): Promise<chrome.tabs.Tab | undefined> {
  const windows = await chrome.windows.getAll({ windowTypes: ["normal"] });
  if (windows.length === 0) {
    const created = await chrome.windows.create({ url, focused: false, type: "normal" });
    return created?.tabs?.[0];
  }
  const windowId = await pickWindow(windows, client);
  return stripCall(() => chrome.tabs.create({ windowId, url, active: false }));
}

async function newTab(client: string, url: string): Promise<LiveTab> {
  try {
    const tab = await createTab(client, url);
    if (tab?.id === undefined) throw new Error("Chrome gave no tab");
    return { id: tab.id, tab };
  } catch (thrown) {
    throw new ToolError(stripFailure(thrown, "the new tab"));
  }
}

// Chrome saves every group, and the close of the last tab of a window keeps the saved
// group, with its button on the bookmarks bar. The ungroup of the last tab of a group
// deletes the saved group in each case (spec 17.1, Tabs and groups, item 9). The tab
// then fires onUpdated with no group, so the reconcile of group.ts detaches it and
// takes it out of the set, as for a tab that the user took back. With `client`, only
// a group of that client ends, so that a tab the user moved to a group of the user's
// own, before the reconcile took it out of the set, never deletes the user's group.
async function endGroupOf(tabId: number, client?: string): Promise<void> {
  const { groupId, windowId } = await chrome.tabs.get(tabId);
  if (groupId === chrome.tabGroups.TAB_GROUP_ID_NONE) return;
  if (client !== undefined && (await getGroups())[client]?.[windowId] !== groupId) return;
  if ((await chrome.tabs.query({ groupId })).length !== 1) return;
  await stripCall(() => chrome.tabs.ungroup(tabId));
}

// A failed end of the group must not block the close, and the remove reports a gone
// tab and a busy strip.
function endGroupFailed(thrown: unknown): void {
  if (!tabGone(thrown) && !tabStripBusy(thrown)) console.error(thrown);
}

// `joinGroup` gives false when the client is gone, and its tabs stay open. A tab
// that failed to join is in no set, so nothing else would ever close it. A join can
// fail after it made the group, as at the title update, and the tab is then the one
// tab of that new group.
async function joinTab(client: string, tabId: number, windowId: number): Promise<void> {
  let joined: boolean;
  try {
    joined = await joinGroup(client, tabId, windowId);
  } catch (thrown) {
    await endGroupOf(tabId).catch(endGroupFailed);
    await stripCall(() => chrome.tabs.remove(tabId)).catch(console.error);
    throw thrown;
  }
  if (!joined) throw new ToolError(unknownTabError(tabId));
}

// The wait for about:blank is skipped, because whether `complete` fires for it is
// unverified. A failed load ends as `complete` or as the limit (what an error page
// reports is unverified), so a client that needs the error calls navigate.
export const tabOpen: ToolHandler = async ({ client, args }) => {
  const url = (args.url as string | undefined) ?? BLANK;
  const { id, tab } = await newTab(client, url);
  await joinTab(client, id, tab.windowId);
  if (url !== BLANK) await waitForLoad(id);
  return { result: { tab_id: id, page: await loadedPage(client, id, url), result: {} }, cdp: [] };
};

// What `tabs.remove` does on a page with `beforeunload` is unverified. A hang ends at
// the dispatch limit, and the set is then true: the tab is in it, or it was the last
// tab of its group and is in no group and no set.
export const tabClose: ToolHandler = async ({ client, args }) => {
  const tabId = args.tab_id as number;
  await endGroupOf(tabId, client).catch(endGroupFailed);
  try {
    await stripCall(() => chrome.tabs.remove(tabId));
  } catch (thrown) {
    if (tabGone(thrown)) await removeTab(tabId);
    throw new ToolError(tabFailure(thrown, tabId, "the tab close"));
  }
  await removeTab(tabId);
  return { result: { tab_id: tabId, result: { ok: true } }, cdp: [] };
};

export const tabList: ToolHandler = async ({ client }) => {
  const live = await liveTabs(await getTabs(client));
  const tabs = live.map(({ id, tab }) => ({ tab_id: id, page: pageHeader(tab) }));
  return { result: { result: { tabs } }, cdp: [] };
};
