// tab_open, tab_close, and tab_list. They use Chrome extension APIs only (spec
// 18.1), so each sends no CDP. Dispatch runs the owner check on a call with a
// `tab_id`, and tab_open has none, so it runs beside the tab's calls and a tab_close
// can reach a tab that is still loading.

import { refused, tabFailure, tabGone, tabStripBusy, tabStripError } from "../cdp_errors.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError, unknownTabError } from "../dispatch.js";
import { joinGroup, stripCall } from "../group.js";
import { waitForLoad } from "../load_wait.js";
import { getGroups, getTabs, removeTab } from "../store.js";

const BLANK = "about:blank";

export interface PageHeader {
  untrusted: true;
  url: string;
  title: string;
}

export interface LiveTab {
  id: number;
  tab: chrome.tabs.Tab;
}

// A tab with a pending navigation has no `url` yet. The title of about:blank is
// unverified, so it passes as Chrome gives it.
export function pageHeader(tab: chrome.tabs.Tab, requested = ""): PageHeader {
  return {
    untrusted: true,
    url: tab.url || tab.pendingUrl || requested,
    title: tab.title ?? "",
  };
}

// The set gives the ids, because `Tab.id` is optional. A tab that is gone is
// skipped, and the set catches up on onRemoved.
export async function liveTabs(tabIds: readonly number[]): Promise<LiveTab[]> {
  const reads = await Promise.allSettled(tabIds.map((tabId) => chrome.tabs.get(tabId)));
  return reads.flatMap((read, index) => {
    if (read.status === "fulfilled") return [{ id: tabIds[index], tab: read.value }];
    if (!tabGone(read.reason)) console.error(read.reason);
    return [];
  });
}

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
  let tab: chrome.tabs.Tab | undefined;
  try {
    tab = await createTab(client, url);
  } catch (thrown) {
    throw new ToolError(tabStripBusy(thrown) ? tabStripError() : refused("the new tab"));
  }
  if (tab?.id === undefined) throw new ToolError(refused("the new tab"));
  return { id: tab.id, tab };
}

// False means that the client is gone, and its tabs stay open. A tab that failed
// to join is in no set, so nothing else would ever close it.
async function joinOrClose(client: string, tabId: number, windowId: number): Promise<void> {
  let joined: boolean;
  try {
    joined = await joinGroup(client, tabId, windowId);
  } catch (thrown) {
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
  await joinOrClose(client, id, tab.windowId);
  if (url !== BLANK) await waitForLoad(id);
  // The tab can leave the set during the wait. Every returned id is in the set.
  if (!(await getTabs(client)).includes(id)) throw new ToolError(unknownTabError(id));
  try {
    const page = pageHeader(await chrome.tabs.get(id), url);
    return { result: { tab_id: id, page, result: {} }, cdp: [] };
  } catch (thrown) {
    throw new ToolError(tabFailure(thrown, id, "the tab read"));
  }
};

// What `tabs.remove` does on a page with `beforeunload` is unverified. A hang ends
// at the dispatch limit with the tab still in the set, which is then true.
export const tabClose: ToolHandler = async ({ args }) => {
  const tabId = args.tab_id as number;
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
