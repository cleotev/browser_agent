// The one place that picks the CDP commands of `navigate` (spec 17.1, Tool details,
// item 6). G2 can replace the body of `navigateDirect` with nothing else changing.
// The URL check is `checkURL` in the daemon, so this file has none.

import type { CdpSession } from "./cdp.js";
import { ToolError } from "./dispatch.js";
import type { ProtocolError } from "./proto.js";

export type Method = "direct" | "history";
export type HistoryWord = "back" | "forward";

// `errorText` is from the spec. The shape of the history reply is from general
// knowledge, unverified, because the CDP docs could not be read (2026-11-05).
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
// page content (spec 17.1, Tool details, item 5).
function failedLoad(errorText: string): ProtocolError {
  return {
    code: "navigate_failed",
    message: NET_ERROR.test(errorText)
      ? `Chrome could not load the page: ${errorText}.`
      : "Chrome could not load the page.",
    fix: "Check the url, then call navigate again. If it fails again, tell the user.",
    source: "builtin",
  };
}

// It names no entry url, so no page text enters an error.
function noEntry(word: HistoryWord): ProtocolError {
  return {
    code: "bad_args",
    message: `This tab has no history entry to go ${word} to.`,
    fix: "Call navigate with a url.",
    source: "builtin",
  };
}

export async function navigateDirect(session: CdpSession, tabId: number, url: string): Promise<"direct"> {
  const { errorText } = await session.send<NavigateReply>(tabId, "Page.navigate", {
    url,
    transitionType: "typed",
  });
  if (errorText) throw new ToolError(failedLoad(errorText));
  return "direct";
}

export async function navigateHistory(
  session: CdpSession,
  tabId: number,
  word: HistoryWord,
): Promise<"history"> {
  const { currentIndex, entries } = await session.send<NavigationHistory>(
    tabId,
    "Page.getNavigationHistory",
  );
  const entry = entries[currentIndex + (word === "back" ? -1 : 1)];
  if (entry === undefined) throw new ToolError(noEntry(word));
  await session.send(tabId, "Page.navigateToHistoryEntry", { entryId: entry.id });
  return "history";
}
