// navigate: go to a url, back, or forward in an agent tab. `chrome.tabs.onUpdated`
// gives the load status, so the Page domain stays off (spec 18.1).

import { type CdpSession, withCall } from "../cdp.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError } from "../dispatch.js";
import { waitForLoad } from "../load_wait.js";
import { type Method, navigateDirect, navigateHistory } from "../nav_method.js";
import { loadedPage } from "../tab_read.js";

const SETTLE_MS = 5_000;

function codeOf(thrown: unknown): string | undefined {
  return thrown instanceof ToolError ? thrown.error.code : undefined;
}

function goTo(session: CdpSession, tabId: number, target: string): Promise<Method> {
  return target === "back" || target === "forward"
    ? navigateHistory(session, tabId, target)
    : navigateDirect(session, tabId, target);
}

// In read mode: a 204 on a settled tab ends at once, a complete that beat the reply
// ends at once, and an error page that still loads is waited for. Only a closed tab
// changes the answer. What an error page fires, and when, is unverified.
async function settle(tabId: number): Promise<void> {
  try {
    await waitForLoad(tabId, { limitMs: SETTLE_MS });
  } catch (thrown) {
    if (codeOf(thrown) === "unknown_tab") throw thrown;
  }
}

// The wait is up before the command goes out, so no event falls between them. A
// complete can come before the reply, and the reply can carry errorText. The read
// after the reply catches a complete of the old page: the reply means that the
// navigation has started, so the status is the new page's (unverified).
async function load(session: CdpSession, tabId: number, target: string): Promise<Method> {
  let sent!: Promise<Method>; // `start` runs in the executor, so this is set.
  try {
    await waitForLoad(tabId, { start: () => (sent = goTo(session, tabId, target)) });
    const method = await sent;
    await waitForLoad(tabId);
    return method;
  } catch (thrown) {
    if (codeOf(thrown) === "navigate_failed") await settle(tabId);
    throw thrown;
  }
}

export const navigate: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const target = call.args.url as string;
    const method = await load(session, tabId, target);
    const page = await loadedPage(call.client, tabId, method === "direct" ? target : undefined);
    return { tab_id: tabId, page, result: { status: "complete", method } };
  });
