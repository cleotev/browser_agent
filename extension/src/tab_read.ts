// Reads of a tab that the tab tools share.

import { tabGone } from "./cdp_errors.js";

interface PageHeader {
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
