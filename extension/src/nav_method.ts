// The one place that picks the method of `navigate` and the CDP commands of direct and
// history (spec 17.1, Tool details, item 6). G2 can replace the body of `navigateDirect`
// with nothing else changing. The URL check is `checkURL` in the daemon. The checks of a
// target URL on a history entry are `checkTarget` of the pipeline, before the move (#252).
// `linkTo` picks the link_click path before direct (spec 18, item 9.2), and
// tools/navigate.ts clicks.

import type { CdpSession } from "./cdp.js";
import { checkTarget } from "./checks/pipeline.js";
import type { ToolCall } from "./dispatch.js";
import { ToolError } from "./dispatch.js";
import type { NodeRef } from "./locate.js";
import { savedFor } from "./perm_store.js";
import { topLoaderId } from "./tab_state.js";
import { readTab } from "./tab_read.js";
import { tableOf } from "./tree.js";

export type Method = "direct" | "history" | "link_click";
type HistoryWord = "back" | "forward";

// A link of the stored tree that the link_click path clicks.
export interface Link {
  ref: string;
  node: NodeRef;
}

// `errorText` is from the spec. The shape of the history reply is from general
// knowledge, unverified.
interface NavigateReply {
  errorText?: string;
}

interface NavigationHistory {
  currentIndex: number;
  entries: { id: number; url: string }[];
}

const NET_ERROR = /^net::ERR_[A-Z0-9_]+$/;

// The error text of a load that committed no document: a 204, and a load that became a
// download (the J2 record of #244; ruling R1).
export const ABORTED = "net::ERR_ABORTED";

// This is a reply field and not a rejected command, so it is not in cdp_errors.ts.
// Only a net error passes, because other Chrome text cannot be shown to hold no
// page content (spec 17.1, Tool details, item 4). `errorText` stays for navigate, which
// reads ABORTED (spec 17.4, Downloads, item 6).
export class LoadFailure extends ToolError {
  constructor(readonly errorText: string) {
    super({
      code: "navigate_failed",
      message: NET_ERROR.test(errorText)
        ? `Chrome could not load the page: ${errorText}.`
        : "Chrome could not load the page.",
      fix: "Check the url, then call navigate again. If it fails again, tell the user.",
      source: "builtin",
    });
  }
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
  if (errorText) throw new LoadFailure(errorText);
  return "direct";
}

// The URL of the entry gets the checks of a target URL before the move (spec 17.4, Site
// permission, item 1): a site with no answer ends the call with a `site` prompt, and no
// move goes out.
async function navigateHistory(session: CdpSession, call: ToolCall, word: HistoryWord): Promise<Method> {
  const tabId = call.args.tab_id as number;
  const { currentIndex, entries } = await session.send<NavigationHistory>(
    tabId,
    "Page.getNavigationHistory",
  );
  const entry = entries[currentIndex + (word === "back" ? -1 : 1)];
  if (entry === undefined) throw noEntry(word);
  await checkTarget(call, entry.url);
  await session.send(tabId, "Page.navigateToHistoryEntry", { entryId: entry.id });
  return "history";
}

// A URL as the URL parser writes it (the host in lower case, "/" for a bare origin), or
// undefined for one that does not parse, as "back".
function hrefOf(url: string | undefined): string | undefined {
  if (url === undefined) return undefined;
  try {
    return new URL(url).href;
  } catch {
    return undefined;
  }
}

// Two URLs are the same after the URL parser. One that does not parse matches none.
export function sameUrl(url: string | undefined, target: string): boolean {
  const href = hrefOf(url);
  return href !== undefined && href === hrefOf(target);
}

// The link of the link_click path (spec 18, item 9.2, and 17.3, Guard, items 2 and 5, with
// the decision of 2026-11-22; A17): the first link of the top document in the stored tree
// whose `url` property is the target, if its row is of the current document (the loader
// check of Refs, item 2) and the site of the page (the committed URL of the tab) has a saved
// answer, so the click runs only where an act could run with no prompt. A once grant does
// not count, and a page with no saved answer goes direct. A link in a frame loads its frame,
// so only the top document counts. A target that is the page URL already goes direct,
// because the URL check after the click could not tell a click that loaded nothing. With no
// such row, nothing is read, so navigate sends what M1 sent.
export async function linkTo(tabId: number, target: string): Promise<Link | undefined> {
  const href = hrefOf(target);
  if (href === undefined) return undefined;
  const row = tableOf(tabId)?.rows.find(
    (entry) => entry.role === "link" && entry.sessionId === undefined && entry.frameId === undefined && hrefOf(entry.url) === href,
  );
  if (row === undefined || row.loaderId !== topLoaderId(tabId)) return undefined;
  const { url } = await readTab(tabId);
  if (hrefOf(url) === href || !(await savedFor(url))) return undefined;
  return { ref: row.ref, node: { backendNodeId: row.backendNodeId } };
}

// The `url` of the call: a URL, back, or forward.
export function goTo(session: CdpSession, call: ToolCall): Promise<Method> {
  const target = call.args.url as string;
  return target === "back" || target === "forward"
    ? navigateHistory(session, call, target)
    : navigateDirect(session, call.args.tab_id as number, target);
}
