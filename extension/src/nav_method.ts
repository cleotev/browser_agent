// The one place that picks the CDP commands of `navigate` (spec 17.1, Tool details,
// item 6). G2 can replace the body of `navigateDirect` with nothing else changing.
// The URL check is `checkURL` in the daemon, so this file has none.

import type { CdpSession } from "./cdp.js";
import { ToolError } from "./dispatch.js";

export type Method = "direct" | "history";
type HistoryWord = "back" | "forward";

// `errorText` is from the spec. The shape of the history reply is from general
// knowledge, unverified.
interface NavigateReply {
  errorText?: string;
}

interface NavigationHistory {
  currentIndex: number;
  entries: { id: number }[];
}

const NET_ERROR = /^net::ERR_[A-Z0-9_]+$/;

// This is a reply field and not a rejected command, so it is not in cdp_errors.ts.
// Only a net error passes, because other Chrome text cannot be shown to hold no
// page content (spec 17.1, Tool details, item 4).
function failedLoad(errorText: string): ToolError {
  return new ToolError({
    code: "navigate_failed",
    message: NET_ERROR.test(errorText)
      ? `Chrome could not load the page: ${errorText}.`
      : "Chrome could not load the page.",
    fix: "Check the url, then call navigate again. If it fails again, tell the user.",
    source: "builtin",
  });
}

// It names no entry url, so no page text enters an error.
function noEntry(word: HistoryWord): ToolError {
  return new ToolError({
    code: "bad_args",
    message: `This tab has no history entry to go ${word} to.`,
    fix: "Call navigate with a url.",
    source: "builtin",
  });
}

async function navigateDirect(session: CdpSession, tabId: number, url: string): Promise<Method> {
  const { errorText } = await session.send<NavigateReply>(tabId, "Page.navigate", {
    url,
    transitionType: "typed",
  });
  if (errorText) throw failedLoad(errorText);
  return "direct";
}

async function navigateHistory(
  session: CdpSession,
  tabId: number,
  word: HistoryWord,
): Promise<Method> {
  const { currentIndex, entries } = await session.send<NavigationHistory>(
    tabId,
    "Page.getNavigationHistory",
  );
  const entry = entries[currentIndex + (word === "back" ? -1 : 1)];
  if (entry === undefined) throw noEntry(word);
  await session.send(tabId, "Page.navigateToHistoryEntry", { entryId: entry.id });
  return "history";
}

export function goTo(session: CdpSession, tabId: number, target: string): Promise<Method> {
  return target === "back" || target === "forward"
    ? navigateHistory(session, tabId, target)
    : navigateDirect(session, tabId, target);
}
