// tab_open, tab_close, and tab_list. They use Chrome extension APIs (spec 18.1), and
// only tab_open with a url sends CDP: the commands of the attach, and the tree reads of the
// quiet wait after the load. Dispatch runs the owner check on a call with a `tab_id`, and
// tab_open has none, so it runs beside the tab's calls and a tab_close can reach a tab that
// is still loading.

import { syncRules } from "../block_rules.js";
import { checkLoad } from "../captcha.js";
import { attachFor, withCall } from "../cdp.js";
import { refuseLanded } from "../checks/block.js";
import { stripFailure, tabFailure, tabGone } from "../cdp_errors.js";
import { raceDialog } from "../dialog.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError, nameDownloadTab, unknownTabError } from "../dispatch.js";
import { heldIn } from "../downloads.js";
import { endGroup, joinGroup, stripCall } from "../group.js";
import { dropTab, markClose, unmarkClose } from "../group_lost.js";
import { loadAfter } from "../load_wait.js";
import { getGroups, getTabs } from "../store.js";
import { type LiveTab, liveTabs, ownedTab, pageHeader } from "../tab_read.js";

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

async function startLoad(tabId: number, url: string): Promise<void> {
  try {
    await stripCall(() => chrome.tabs.update(tabId, { url }));
  } catch (thrown) {
    throw new ToolError(tabFailure(thrown, tabId, "the page load"));
  }
}

// The wait for about:blank is skipped, because whether `complete` fires for it is
// unverified. A failed load ends as `complete` or as the limit (what an error page
// reports is unverified), so a client that needs the error calls navigate. With a url,
// the tab opens at about:blank and the attach turns Page on before the load, so that
// Chrome reports a dialog of the load (D7, spec 17.3, Dialogs, items 9 and 18). Such a
// dialog ends the wait, and the next request on the tab returns dialog_open. The step `block`
// checked the url before the tab was made. After the join, the block rules are written again
// with the new tab, so they hold it before its first request, and a call right after a
// tab_open with no url meets them too. After the load, the block answer comes first: a load
// that ends on a blocked site, as after a redirect, gives site_blocked, and the tab stays in the
// set (spec 17.4, Policy files and block lists, item 13 (5)). Then the quiet wait with the
// default limit (the daemon sends no quiet_ms on tab_open), whose last read is the stored
// tree, and the CAPTCHA check on it (spec 17.4, Hand over and CAPTCHA, item 6; D62). Its reads
// are in the list of the call. A dialog of the load ends the wait with no read and no check.
// The new tab is the tab of the call for a download (spec 17.4, Downloads, item 6): a load
// that becomes a download leaves the tab on about:blank, and the hold of its download ends the
// load wait, because Chrome may give such a load no complete (not tested live). The response
// carries the prompt of the hold (dispatch.ts).
export const tabOpen: ToolHandler = async (call) => {
  const { client, args } = call;
  const url = (args.url as string | undefined) ?? BLANK;
  const { id, tab } = await newTab(client, BLANK);
  await joinTab(client, id, tab.windowId);
  nameDownloadTab(call, id);
  await syncRules();
  if (url !== BLANK) {
    await attachFor(call, id);
    const loaded = loadAfter(id, () => startLoad(id, url));
    loaded.catch(() => undefined); // A load that a hold outran ends on its own.
    await raceDialog(id, Promise.race([loaded, heldIn(call)]));
  }
  const landed = await ownedTab(client, id);
  refuseLanded(call, landed.url);
  if (url !== BLANK) await withCall(call, (session) => checkLoad(session, call, id));
  return { result: { tab_id: id, page: pageHeader(landed, url), result: {} }, cdp: [...call.cdp] };
};

async function removeOwnTab(tabId: number): Promise<void> {
  try {
    await stripCall(() => chrome.tabs.remove(tabId));
  } catch (thrown) {
    if (tabGone(thrown)) await dropTab(tabId);
    throw new ToolError(tabFailure(thrown, tabId, "the tab close"));
  }
  await dropTab(tabId);
}

// The group ends first, so that Chrome keeps no saved group of it. What `tabs.remove`
// does on a page with `beforeunload` is unverified. A hang ends at the dispatch limit,
// and the set is then true: the tab is in it, or it was the last tab of its group and
// is in no group and no set. The mark keeps this close from giving group_lost (spec
// 17.3, Events, item 2). With no ungroup, no removal of this close comes after the end.
export const tabClose: ToolHandler = async ({ client, args }) => {
  const tabId = args.tab_id as number;
  markClose(tabId);
  let ungrouped = false;
  try {
    ungrouped = await endGroup(client, tabId);
    await removeOwnTab(tabId);
  } finally {
    if (!ungrouped) unmarkClose(tabId);
  }
  return { result: { tab_id: tabId, result: { ok: true } }, cdp: [] };
};

export const tabList: ToolHandler = async ({ client }) => {
  const live = await liveTabs(await getTabs(client));
  const tabs = live.map(({ id, tab }) => ({ tab_id: id, page: pageHeader(tab) }));
  return { result: { result: { tabs } }, cdp: [] };
};
