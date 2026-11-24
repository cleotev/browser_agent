// The step `site` of the pipeline (spec 17.4, Site permission, and Order of the checks, step
// 6; plan D19 to D26, A2, A3, R6): a page tool runs on a site only with a saved answer
// (perm_store.ts) or a grant of its call, and else the step asks with a `site` prompt. The
// frame site of an act target (frameSite), the rule for the site where a call lands
// (landedOk), and the answer rules of the kind `site` are here too. A handler turns the
// verdict of frameSite into a throw with `need` of pipeline.ts, so this module imports no
// value of the pipeline, and the import graph keeps no cycle.

import type { ToolCall } from "../dispatch.js";
import { answerOf, saveSite } from "../perm_store.js";
import type { ProtocolError } from "../proto.js";
import type { Ask, KindRules } from "../prompts.js";
import { siteKey } from "../site_key.js";
import { readTab } from "../tab_read.js";
import { frameOf } from "../tab_state.js";
import type { Check, Verdict } from "./pipeline.js";

// The tools that check the top site of their tab (D19). The inner secret_site of #259 takes
// the checks of an act. navigate and tab_open check their target URL, and each other tool
// has no gate: browser_status, tab_list, tab_close, hand_over, tab_add, and wait_for with
// `until: user_done`.
const TOP_TOOLS = ["act", "secret_site", "read_page", "page_text", "find", "screenshot", "wait_for"];

// D26, with the texts of spec 17.4, Error codes.
export function siteDeclinedError(): ProtocolError {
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

// A URL with no site key, as about:blank, passes, and so does a site with a saved answer.
async function askFor(site: string | null, show?: Record<string, unknown>): Promise<Verdict> {
  if (site === null || (await answerOf(site)) !== null) return null;
  return { ask: siteAsk(site, show) };
}

// The site of the top document: the committed URL of the tab, as the guard reads it.
async function topSite(tabId: number): Promise<string | null> {
  return siteKey((await readTab(tabId)).url ?? "");
}

function checksTop({ tool, args }: ToolCall): boolean {
  return TOP_TOOLS.includes(tool) && !(tool === "wait_for" && args.until === "user_done");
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
// then on the top site.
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
export async function frameSite(tabId: number, frameId: string): Promise<Verdict> {
  const site = siteOfFrame(tabId, frameId);
  if (site === null) return null;
  const top = await topSite(tabId);
  if (site === top) return null;
  return askFor(site, top === null ? {} : { top_site: top });
}

// A site that this call passed on a grant.
export function grantedSite(call: ToolCall, site: string): boolean {
  return (call.grants ?? []).some((grant) => grant.kind === "site" && grant.site === site);
}

// The site of the tab now when it has no saved answer and no grant of this call, else null.
async function unansweredTop(call: ToolCall, tabId: number): Promise<string | null> {
  const site = await topSite(tabId);
  if (site === null || grantedSite(call, site) || (await answerOf(site)) !== null) return null;
  return site;
}

// The rule for the site where a call lands (R6): true when the tab URL has no site key, when
// its site has a saved answer, or when the call used a site grant for that site. An act
// result shows content of the page only when this is true.
export async function landedOk(call: ToolCall, tabId: number): Promise<boolean> {
  return (await unansweredTop(call, tabId)) === null;
}

// The same rule for a read, after it read the page: a navigation that committed after the
// step `site`, as a redirect, can put the tab on another site, and then the read asks for
// that site and gives no content. A tool with no gate gets no ask. A handler turns the
// verdict into a throw with `need`.
export async function landedSite(call: ToolCall, tabId: number): Promise<Verdict> {
  if (!checksTop(call)) return null;
  const site = await unansweredTop(call, tabId);
  return site === null ? null : { ask: siteAsk(site) };
}
