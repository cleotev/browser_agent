// browser_status. The inner form of this call counts as a hello for the daemon
// (spec 17.1, Late daemon), so it must answer even when the browser data fails.

import type { ToolHandler } from "../dispatch.js";
import { ensureBrowserId, getGroups, getTabs, isStopped } from "../store.js";
import { liveTabs } from "../tab_read.js";

export interface BrandVersion {
  brand: string;
  version: string;
}

// Not in lib.dom.d.ts or @types/chrome.
interface UserAgentData {
  brands: BrandVersion[];
  platform: string;
  getHighEntropyValues(hints: string[]): Promise<{ fullVersionList?: BrandVersion[] }>;
}

interface GroupItem {
  id: number;
  tab_ids: number[];
}

// Chrome varies the punctuation of its grease brand, and `_` is one of the
// separators, so \W alone misses it (from general knowledge, unverified here).
const GREASE_BRAND = /^[\W_]*not[\W_]+a[\W_]+brand[\W_]*$/i;

export function pickBrowser(brands: readonly BrandVersion[]): BrandVersion {
  const real = brands.filter(({ brand }) => !GREASE_BRAND.test(brand));
  return (
    real.find(({ brand }) => brand !== "Chromium") ??
    real[0] ?? { brand: "Google Chrome", version: "" }
  );
}

// Falls back to the low-entropy brands, which give only the major version.
async function readBrands(data: UserAgentData | undefined): Promise<readonly BrandVersion[]> {
  if (data === undefined) return [];
  try {
    const { fullVersionList } = await data.getHighEntropyValues(["fullVersionList"]);
    return fullVersionList?.length ? fullVersionList : data.brands;
  } catch (thrown) {
    console.error(thrown);
    return data.brands;
  }
}

// One item for each window. The stored id wins over the tab's own, so a tab with
// group -1 in a real window stays listed: what `tabs.get` reports during a group move
// is unverified, and the set is the truth.
async function windowGroups(client: string): Promise<GroupItem[]> {
  const [tabIds, groups] = await Promise.all([getTabs(client), getGroups()]);
  const known = groups[client] ?? {};
  const items = new Map<number, GroupItem>();
  for (const { id, tab } of await liveTabs(tabIds)) {
    const groupId = known[tab.windowId] ?? tab.groupId;
    if (groupId === chrome.tabGroups.TAB_GROUP_ID_NONE) continue;
    const item = items.get(tab.windowId);
    if (item === undefined) items.set(tab.windowId, { id: groupId, tab_ids: [id] });
    else item.tab_ids.push(id);
  }
  return [...items.values()];
}

async function readGroup(client: string): Promise<GroupItem[]> {
  try {
    return await windowGroups(client);
  } catch (thrown) {
    console.error(thrown);
    return [];
  }
}

// A failed read counts as running, so the answer still comes.
async function readStopped(): Promise<boolean> {
  try {
    return await isStopped();
  } catch (thrown) {
    console.error(thrown);
    return false;
  }
}

// `stopped: true` while the user has stopped the agent (spec 17.3, Stop, item 3).
export const browserStatus: ToolHandler = async (call) => {
  const data = (navigator as Navigator & { userAgentData?: UserAgentData }).userAgentData;
  const [brands, browserId, group, stopped] = await Promise.all([
    readBrands(data),
    ensureBrowserId(),
    readGroup(call.client),
    readStopped(),
  ]);
  const browser = pickBrowser(brands);
  return {
    result: {
      browser_id: browserId,
      name: browser.brand,
      os: data?.platform ?? "",
      chrome_version: browser.version,
      extension_version: chrome.runtime.getManifest().version,
      group,
      ...(stopped ? { stopped: true } : {}),
    },
    cdp: [],
  };
};
