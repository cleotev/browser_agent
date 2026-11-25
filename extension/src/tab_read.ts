// Reads of a tab that the tools share.

import { tabFailure, tabGone } from "./cdp_errors.js";
import { ToolError, unknownTabError } from "./dispatch.js";
import { ownerOf } from "./store.js";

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

// The tab now, or the mapped error of the read.
export async function readTab(tabId: number): Promise<chrome.tabs.Tab> {
  try {
    return await chrome.tabs.get(tabId);
  } catch (thrown) {
    throw new ToolError(tabFailure(thrown, tabId, "the tab read"));
  }
}

// The tab at the end of a tool. The tab can leave the set during the call, and every
// returned id is in the set.
export async function ownedTab(client: string, tabId: number): Promise<chrome.tabs.Tab> {
  if ((await ownerOf(tabId)) !== client) throw new ToolError(unknownTabError(tabId));
  return readTab(tabId);
}

export async function loadedPage(client: string, tabId: number, requested?: string): Promise<PageHeader> {
  return pageHeader(await ownedTab(client, tabId), requested);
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
