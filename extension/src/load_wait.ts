// The wait for a page load. `navigate` must not read the status before its command,
// because the read would see the old page's `complete`, so it arms and then starts,
// and it reads only after the reply. `tab_open` learns the id only after
// `tabs.create`, so it arms and then reads. The listeners go up first in both, so
// that no event falls between the two steps.

import { tabFailure } from "./cdp_errors.js";
import { CALL_LIMIT_MS, TIMEOUT_FIX, ToolError, unknownTabError } from "./dispatch.js";

interface LoadWait {
  limitMs?: number;
  start?: () => Promise<unknown>;
}

// The text is fixed, so it holds no page content.
function loadTimeout(limitMs: number): ToolError {
  return new ToolError({
    code: "timeout",
    message: `The page did not finish loading in ${limitMs / 1_000} seconds.`,
    fix: TIMEOUT_FIX,
    source: "builtin",
  });
}

// A tab close fails a wait with unknown_tab (UC36). It returns the removal of the
// listener.
export function onTabClosed(tabId: number, fail: (error: ToolError) => void): () => void {
  const removed = (id: number): void => {
    if (id === tabId) fail(new ToolError(unknownTabError(tabId)));
  };
  chrome.tabs.onRemoved.addListener(removed);
  return () => chrome.tabs.onRemoved.removeListener(removed);
}

export function waitForLoad(
  tabId: number,
  { limitMs = CALL_LIMIT_MS, start }: LoadWait = {},
): Promise<void> {
  return new Promise((resolve, reject) => {
    const end = (settle: () => void): void => {
      clearTimeout(timer);
      chrome.tabs.onUpdated.removeListener(updated);
      offClosed();
      settle();
    };
    const fail = (thrown: unknown): void => end(() => reject(thrown));
    const updated = (id: number, change: { status?: string }): void => {
      if (id === tabId && change.status === "complete") end(resolve);
    };
    const timer = setTimeout(() => fail(loadTimeout(limitMs)), limitMs);
    chrome.tabs.onUpdated.addListener(updated);
    const offClosed = onTabClosed(tabId, fail);

    if (start !== undefined) {
      start().catch(fail);
      return;
    }
    // This trusts `complete` with no pendingUrl check. That the status of a new tab
    // already says loading here is from source, unverified.
    chrome.tabs.get(tabId).then(
      (tab) => {
        if (tab.status === "complete") end(resolve);
      },
      (thrown: unknown) => fail(new ToolError(tabFailure(thrown, tabId, "the page load"))),
    );
  });
}
