// The step `protected` of the pipeline (spec 17.4, Order of the checks, step 9; A13), and the
// protected check of a handler, after the aim and before the first press (spec 17.4, Protected
// actions; plan D27 to D32, D35, A2, A5, A25, R19). The pipeline step runs for navigate,
// tab_open, each act, and the inner secret_site. For an action with no protected step in its
// handler (type, scroll, select, hover, dialog, other keys) the mode ask_each asks there,
// before the handler and before the ref check (#262). For an action with a protected step in
// its handler (a click, a drag, the link_click of navigate, and the keys of #256), the pipeline
// step lets the call pass, and the handler asks after the aim, so no call asks two times. A
// declined target of a navigate or a tab_open asks in the pipeline step (#256). Until #256 and
// #262 fill it, the pipeline step passes.
//
// The check of a handler is protectedVerdict here, and protectedStep of pipeline.ts turns it
// into a throw with `need`, as frameSite of site.ts does, so this module imports no value of
// the pipeline and the import graph keeps no cycle (spec 17.4, Prompt page, item 6 (1)).

import type { CdpSession } from "../cdp.js";
import type { ToolCall } from "../dispatch.js";
import { text } from "../dispatch.js";
import { listsUnion } from "../lists.js";
import type { ErrorSource, ProtocolError } from "../proto.js";
import type { Ask, KindRules } from "../prompts.js";
import type { RuleLists, RuleMatch } from "../rules.js";
import { declinedKey, matchRules, matchedName, ruleOrder, targetUrl, targetUrls, topSource } from "../rules.js";
import { siteKey } from "../site_key.js";
import { STORAGE_KEYS, changeSession } from "../store.js";
import { safetyOf } from "../tab_safety.js";
import { readTab } from "../tab_read.js";
import type { TargetInfo, TargetNode } from "../target.js";
import { readTarget } from "../target.js";
import { cutValue } from "../tree.js";
import { blockedError } from "./block.js";
import type { Check, Verdict } from "./pipeline.js";

export const protectedCheck: Check = async () => null;

// More matches for a target node, beside the click rules: the key rules of #256 for Enter and
// Space (A25). They run in the same step, so one prompt covers the click and the key.
export type KeyRules = (target: TargetInfo) => RuleMatch[] | Promise<RuleMatch[]>;

// D27, with the texts of spec 17.4, Error codes. The source is the source of the prompt.
function protectedDeclinedError(source: ErrorSource): ProtocolError {
  return {
    code: "protected_action_declined",
    message: `The user declined this action (source: ${source}).`,
    fix: "Do not try this action again. Ask the user what to do.",
    source,
  };
}

// The answer rules of the kind (plan 5.1): each allow is a grant of the call, and a decline, by
// a press or by a closed prompt window, keeps the target of a link or a form in
// declined_targets for all clients, until Chrome quits (D33). `stopped` keeps nothing.
export const PROTECTED_KIND: KindRules = {
  declined: ({ source }) => protectedDeclinedError(source),
  grants: () => true,
  onAnswer: async ({ show }, { answer }) => {
    const key = show.target_key;
    if (answer !== "decline" || typeof key !== "string") return;
    await changeSession(STORAGE_KEYS.declinedTargets, (stored) => {
      const keys = stored ?? [];
      return keys.includes(key) ? stored : [...keys, key];
    });
  },
};

// The host and the path of a URL, with no scheme, no query, and no fragment: the target line of
// the view of #250.
function hostPath(url: string): string | undefined {
  try {
    const { host, pathname } = new URL(url);
    return `${host}${pathname}`;
  } catch {
    return undefined;
  }
}

// The site of the prompt: the site key of the top page. A page with no site key, as
// about:blank, gives its scheme, because each prompt but tab_add has a site (spec 17.4,
// Response with a prompt, item 3).
function promptSite(url: string): string {
  const site = siteKey(url);
  if (site !== null) return site;
  try {
    return new URL(url).protocol.slice(0, -1);
  } catch {
    return "unknown";
  }
}

// The fields of the view of #250 (prompt_kinds_view.ts, ProtectedView): the action, the name
// (the one that matched a pattern, D35), and the target (the host and the path), with
// `target_key`, the declined target that a decline keeps. `show` stays in the extension: no
// field of a response holds a page string.
function showOf(call: ToolCall, target: TargetInfo, lists: RuleLists): Record<string, unknown> {
  const url = targetUrl(target);
  const shown = url === undefined ? undefined : hostPath(url);
  const key = url === undefined ? null : declinedKey(url);
  return {
    action: call.tool === "act" ? text(call.args.action) : call.tool,
    name: cutValue(matchedName(target, lists.names)),
    ...(shown === undefined ? {} : { target: shown }),
    ...(key === null ? {} : { target_key: key }),
  };
}

// The check of the nodes of an action, after the aim and before the first press (A5): the
// reader on each node, then the block lists on the URL of a link and on the action of a form
// that a submit control posts to (site_blocked with the source of the entry, and no prompt,
// UC29, R19), then the rules. With no match the verdict passes. Else it is one `protected` ask
// for the first node that matched, with the rules of each node in the fixed order and the
// highest source (D17, D27). `keyRules` adds the key rules of #256 for each node.
export async function protectedVerdict(
  session: CdpSession,
  call: ToolCall,
  nodes: readonly TargetNode[],
  keyRules?: KeyRules,
): Promise<Verdict> {
  const tabId = call.args.tab_id as number;
  const url = (await readTab(tabId)).url ?? "";
  // The reads of the nodes and of the sticky ids do not wait on each other.
  const [targets, { sticky }] = await Promise.all([
    Promise.all(nodes.map((node) => readTarget(session, tabId, node, url))),
    safetyOf(tabId),
  ]);
  for (const target of targets) {
    for (const link of targetUrls(target)) {
      const error = blockedError(link);
      if (error !== null) return { error };
    }
  }
  const lists = listsUnion();
  const matches: RuleMatch[] = [];
  let first: TargetInfo | undefined;
  for (const target of targets) {
    const found = [...matchRules(target, sticky, lists), ...((await keyRules?.(target)) ?? [])];
    if (found.length === 0) continue;
    first ??= target;
    matches.push(...found);
  }
  if (first === undefined) return null;
  const ask: Ask = {
    kind: "protected",
    part: `${tabId}:${first.node.frame ?? ""}:${first.node.node}`,
    rules: ruleOrder(matches),
    source: topSource(matches),
    site: promptSite(url),
    show: showOf(call, first, lists),
  };
  return { ask };
}
