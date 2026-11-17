// The wait for a page load. `navigate` and `tab_open` with a url must not read the
// status before their command, because the read would see the old page's `complete`,
// so loadAfter arms and then starts, and it reads only after the reply. The listeners
// go up first, so that no event falls between the two steps.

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

export function waitForLoad(
  tabId: number,
  { limitMs = CALL_LIMIT_MS, start }: LoadWait = {},
): Promise<void> {
  return new Promise((resolve, reject) => {
    const end = (settle: () => void): void => {
      clearTimeout(timer);
      chrome.tabs.onUpdated.removeListener(updated);
      chrome.tabs.onRemoved.removeListener(removed);
      settle();
    };
    const fail = (thrown: unknown): void => end(() => reject(thrown));
    const updated = (id: number, change: { status?: string }): void => {
      if (id === tabId && change.status === "complete") end(resolve);
    };
    const removed = (id: number): void => {
      if (id === tabId) fail(new ToolError(unknownTabError(tabId)));
    };
    const timer = setTimeout(() => fail(loadTimeout(limitMs)), limitMs);
    chrome.tabs.onUpdated.addListener(updated);
    chrome.tabs.onRemoved.addListener(removed);

    if (start !== undefined) {
      start().catch(fail);
      return;
    }
    // This trusts `complete` with no pendingUrl check. That the status already says
    // loading after the reply of the command is from source, unverified.
    chrome.tabs.get(tabId).then(
      (tab) => {
        if (tab.status === "complete") end(resolve);
      },
      (thrown: unknown) => fail(new ToolError(tabFailure(thrown, tabId, "the page load"))),
    );
  });
}

// A load that `start` begins. A complete can come before the reply, and the read after
// the reply catches a complete of the old page: the reply means that the load has
// started, so the status is the new page's (unverified).
export async function loadAfter<T>(tabId: number, start: () => Promise<T>): Promise<T> {
  let sent!: Promise<T>; // `start` runs in the executor, so this is set.
  await waitForLoad(tabId, { start: () => (sent = start()) });
  const value = await sent;
  await waitForLoad(tabId);
  return value;
}
