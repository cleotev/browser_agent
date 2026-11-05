// tab_open, tab_close, and tab_list. They use Chrome extension APIs only (spec
// 18.1), so each sends no CDP. Dispatch runs the owner check on a call with a
// `tab_id`, and tab_open has none, so it runs beside the tab's calls and a tab_close
// can reach a tab that is still loading.

import { stripFailure, tabFailure, tabGone } from "../cdp_errors.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError, unknownTabError } from "../dispatch.js";
import { joinGroup, stripCall } from "../group.js";
import { waitForLoad } from "../load_wait.js";
import { getGroups, getTabs, ownerOf, removeTab } from "../store.js";
import { type LiveTab, liveTabs, pageHeader } from "../tab_read.js";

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

// `joinGroup` gives false when the client is gone, and its tabs stay open. A tab
// that failed to join is in no set, so nothing else would ever close it.
async function joinTab(client: string, tabId: number, windowId: number): Promise<void> {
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
  await joinTab(client, id, tab.windowId);
  if (url !== BLANK) await waitForLoad(id);
  // The tab can leave the set after the join. Every returned id is in the set.
  if ((await ownerOf(id)) !== client) throw new ToolError(unknownTabError(id));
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
