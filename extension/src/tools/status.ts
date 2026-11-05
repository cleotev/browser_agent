// browser_status. The inner form of this call counts as a hello for the daemon
// (spec 17.1, Late daemon), so it must answer even when the browser data fails.

import type { ToolHandler } from "../dispatch.js";
import { ensureBrowserId } from "../store.js";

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

export const browserStatus: ToolHandler = async () => {
  const data = (navigator as Navigator & { userAgentData?: UserAgentData }).userAgentData;
  const [brands, browserId] = await Promise.all([readBrands(data), ensureBrowserId()]);
  const browser = pickBrowser(brands);
  return {
    result: {
      browser_id: browserId,
      name: browser.brand,
      os: data?.platform ?? "",
      chrome_version: browser.version,
      extension_version: chrome.runtime.getManifest().version,
      group: [],
    },
    cdp: [],
  };
};
