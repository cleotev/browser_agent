// The step `site` of the pipeline (spec 17.4, Site permission, and Order of the checks, step
// 6; plan D19 to D26, A2, A3, R6): a page tool runs on a site only with a saved answer
// (perm_store.ts) or a grant of its call, and else the step asks with a `site` prompt. The
// frame site of an act target (frameSite), the rule for the site where a call lands
// (landedSite, landedOk), and the answer rules of the kind `site` are here too. A handler
// turns a verdict into a throw with `need` of pipeline.ts, so this module imports no value
// of the pipeline, and the import graph keeps no cycle.

import type { ToolCall } from "../dispatch.js";
import { answerOf, saveSite } from "../perm_store.js";
import type { ProtocolError } from "../proto.js";
import type { Ask, KindRules } from "../prompts.js";
import { siteKey } from "../site_key.js";
import { readTab } from "../tab_read.js";
import { frameOf } from "../tab_state.js";
import type { Check } from "./pipeline.js";

// The tools that check the top site of their tab (D19). The inner secret_site of #259 takes
// the checks of an act. navigate and tab_open check their target URL, and each other tool
// has no gate: browser_status, tab_list, tab_close, hand_over, tab_add, and wait_for with
// `until: user_done`. Each P1 tool issue adds its name here (D12); the pipeline table test
// reads this list (AM55). form_fill checks the top site as an act (#403). record_gif checks the
// top site only with op start, and a stop is not gated, as tab_list (D12, #415). clipboard checks
// the top site for both ops (#416). network_read checks the top site (D12, #414). eval_js checks the
// top site (D12, #406). console_read checks the top site (D12, #405). file_upload checks the top site
// (D12, #404), and its handler checks the frame of the target (D24).
export const TOP_TOOLS = ["act", "secret_site", "read_page", "page_text", "find", "screenshot", "wait_for", "form_fill", "record_gif", "clipboard", "network_read", "eval_js", "console_read", "file_upload"];

// D26, with the texts of spec 17.4, Error codes.
function siteDeclinedError(): ProtocolError {
  return {
    code: "site_not_allowed",
    message: "The user did not allow this site.",
    fix: "Ask the user before you try this site again.",
    source: "user",
  };
}

// The answer rules of the kind (plan 5.1): "Allow once" is a grant of the call, and
// "session" and "always" are saved before the prompt_result goes out, so the second send of
// each waiting client finds the answer.
export const SITE_KIND: KindRules = {
  declined: siteDeclinedError,
  grants: ({ choice }) => choice === "once",
  onAnswer: async ({ site }, { answer, choice }) => {
    if (answer !== "allow" || site === undefined) return;
    if (choice === "session" || choice === "always") await saveSite(site, choice);
  },
};

// The ask of a site. The view of #249 takes `site` from the record and the clients from its
// waiters, and `show` holds `top_site` for a frame (P3).
function siteAsk(site: string, show: Record<string, unknown> = {}): Ask {
  return { kind: "site", part: site, rules: ["site"], source: "builtin", site, show };
}

type SiteVerdict = { ask: Ask } | null;

// A URL with no site key, as about:blank, passes, and so does a site with a saved answer.
async function askFor(site: string | null, show?: Record<string, unknown>): Promise<SiteVerdict> {
  if (site === null || (await answerOf(site)) !== null) return null;
  return { ask: siteAsk(site, show) };
}

// The site of the top document: the committed URL of the tab (`url` of chrome.tabs.get; item 11
// (2)). The secret check of #259 reads it too, so both agree on the top site.
export async function topSite(tabId: number): Promise<string | null> {
  return siteKey((await readTab(tabId)).url ?? "");
}

// The calls that check the URL of their tab, for the site and for the block lists (#253).
export function checksTop({ tool, args }: ToolCall): boolean {
  return (
    TOP_TOOLS.includes(tool) &&
    !(tool === "wait_for" && args.until === "user_done") &&
    !(tool === "record_gif" && args.op !== "start")
  );
}

// A request with a target URL (navigate and tab_open with a `url`, and the URL of checkTarget)
// checks that URL and not the URL of its tab.
export const siteCheck: Check = async ({ call, tabId, target }) => {
  if (target !== undefined) return askFor(siteKey(target));
  if (tabId === null || !checksTop(call)) return null;
  return askFor(await topSite(tabId));
};

// The site of a frame by the rules of D22 and A3: the site key of its URL in the frame map,
// else of its nearest parent with a network URL. A frame at about:blank, about:srcdoc, data:,
// or blob:, and a frame with no URL in the frame map, take the site of that parent, because a
// frame from another site is in another process and has a session with its URL. null means
// that the walk found no network URL, as for a frame that is not in the map: the frame is
// then on the top site (item 11 (4)). The root of a frame session with no URL yet is in
// another process, so A3 does not hold for it: an act and secret_site refuse it with stale_ref
// before they get here (unknownFrame of tools/act.ts), and this walk does not test for it.
export function siteOfFrame(tabId: number, frameId: string): string | null {
  const seen = new Set<string>();
  for (let id: string | undefined = frameId; id !== undefined && !seen.has(id); ) {
    seen.add(id);
    const frame = frameOf(tabId, id);
    if (frame === undefined) return null;
    const site = siteKey(frame.url);
    if (site !== null) return site;
    id = frame.parentId;
  }
  return null;
}

// The frame site of a target (D22): null when the frame is on the top site, when the walk of
// siteOfFrame finds no site key, or when its site has a saved answer, else the ask of the
// frame site with the top site in `show`. So a call asks first for the top site, in the
// pipeline, and then for the frame site, each in its own prompt. A grant of the call for the
// frame site lets `need` pass.
export async function frameSite(tabId: number, frameId: string): Promise<SiteVerdict> {
  const site = siteOfFrame(tabId, frameId);
  if (site === null) return null;
  const top = await topSite(tabId);
  if (site === top) return null;
  return askFor(site, top === null ? {} : { top_site: top });
}

// A verdict that passes with no new prompt: none, or the ask of a site that this call holds
// a grant for. A check that must not ask, as a later wheel step, reads it.
export function passes(call: ToolCall, verdict: SiteVerdict): boolean {
  return verdict === null || (call.grants ?? []).some(({ kind, site }) => kind === "site" && site === verdict.ask.part);
}

// The rule for the site where a call lands (R6), on the committed URL of its tab after the
// call: the ask of that site when it has no saved answer and no grant of this call, else
// null. A read turns it into a throw (landedPage of pipeline.ts): a navigation that committed
// after the step `site`, as a redirect, can put the tab on another site, and then the read
// gives no content. A tool with no gate gets no ask.
export async function landedSite(call: ToolCall, url: string | undefined): Promise<SiteVerdict> {
  if (!checksTop(call)) return null;
  const verdict = await askFor(siteKey(url ?? ""));
  return passes(call, verdict) ? null : verdict;
}

// The same rule for an act result, which keeps its header and leaves out `items` and
// `more_cursor` when this is false.
export async function landedOk(call: ToolCall, url: string | undefined): Promise<boolean> {
  return (await landedSite(call, url)) === null;
}

// The site rule of a frame of a recording (spec 17.5, record_gif, item 3; D28, AM47): the top site
// of the tab has a saved answer, or this call holds a grant for it, or the URL has no site key.
// It reads the stored answer and opens no prompt, for each tool, gated or not, so it does not
// read checksTop.
export async function siteAllows(call: ToolCall, tabId: number): Promise<boolean> {
  return passes(call, await askFor(await topSite(tabId)));
}
