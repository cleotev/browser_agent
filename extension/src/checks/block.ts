// The step `block` of the pipeline (spec 17.4, Policy files and block lists, item 9 (1), and
// Order of the checks, step 5; plan D41, D42, D45, R4): the block lists on the URL of the tab
// and on a target URL, before any request, with site_blocked and the source of the rule.

import type { ErrorSource, ProtocolError } from "../proto.js";
import { blockOf } from "../lists.js";
import { readTab } from "../tab_read.js";
import type { Check } from "./pipeline.js";
import { checksTop } from "./site.js";

// The texts of spec 17.4, Error codes. They name the source and no host, file, path, or list
// (section 17, Refusal text).
export function siteBlockedError(source: ErrorSource): ProtocolError {
  return {
    code: "site_blocked",
    message: `This site is blocked (source: ${source}).`,
    fix: "Do not open this site. Tell the user that it is blocked.",
    source,
  };
}

// The error of a URL on a block list, or null.
export function blockedError(url: string | undefined): ProtocolError | null {
  const source = blockOf(url ?? "");
  return source === null ? null : siteBlockedError(source);
}

// A request with a target URL (navigate and tab_open with a `url`, and the URL of checkTarget,
// as the history entry of back and forward) checks only that URL, so the agent can leave a
// blocked page. act, read_page, page_text, find, screenshot, the inner secret_site, and
// wait_for with a gate check the committed URL of their tab, as the step `site` does. The
// other tools pass: tab_close, tab_list, browser_status, hand_over, tab_add, and wait_for with
// `until: user_done`. The step runs before the handler, so tab_open makes no tab and navigate
// sends no Page.navigate.
export const blockCheck: Check = async ({ call, tabId, target }) => {
  const url = target ?? (tabId !== null && checksTop(call) ? (await readTab(tabId)).url : undefined);
  if (url === undefined) return null;
  const error = blockedError(url);
  return error === null ? null : { error };
};
