// The step `protected` of the pipeline (spec 17.4, Order of the checks, step 9; A13), and the
// protected check of a handler, after the aim and before the first press (spec 17.4, Protected
// actions, items 14 and 15; plan D27 to D33, D35, A2, A4, A5, A25, R19). The pipeline step runs
// for navigate, tab_open, each act, and the inner secret_site, and it asks for a declined target
// of the `url` of a navigate or a tab_open (#256). The handler steps are a click, a double or
// right click, a drag, the link_click of navigate, a key with a point, and Enter, Space, or a
// type with a newline (submitsByKey). For them the pipeline step lets the call pass, and the
// handler asks after the aim, so no call asks two times. #262 runs the mode ask_each in the
// pipeline step for the other act calls (type, scroll, select, hover, dialog, other keys), before
// the handler and before the ref check, and in protectedAsk for the handler steps.
//
// The check of a handler is protectedVerdict or noFocusVerdict here, and protectedStep of
// pipeline.ts or `need` turns it into a throw, as frameSite of site.ts does, so this module
// imports no value of the pipeline and the import graph keeps no cycle (spec 17.4, Prompt page,
// item 6 (1)).

import type { CdpSession } from "../cdp.js";
import type { ToolCall } from "../dispatch.js";
import { text } from "../dispatch.js";
import { keyOf } from "../keys.js";
import { listsUnion } from "../lists.js";
import type { ErrorSource, ProtocolError } from "../proto.js";
import type { KindRules } from "../prompts.js";
import { promptKey } from "../prompts.js";
import type { RuleLists, RuleMatch } from "../rules.js";
import { declinedKey, matchRules, matchedName, ruleOrder, targetUrl, targetUrls, topSource } from "../rules.js";
import { siteKey } from "../site_key.js";
import { STORAGE_KEYS, changeSession } from "../store.js";
import { safetyOf } from "../tab_safety.js";
import { readTab } from "../tab_read.js";
import type { ReadOptions, TargetInfo, TargetNode } from "../target.js";
import { readTargets } from "../target.js";
import { cutValue } from "../tree.js";
import { blockedError } from "./block.js";
import type { Check, Verdict } from "./pipeline.js";

// The reader options of a handler step: `keys` for Enter, Space, and a newline, and `names`
// for the names of the walk of a key with no target (#256).
export type StepOptions = Pick<ReadOptions, "keys" | "names">;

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
// declined_targets for all clients, until Chrome quits (D33). `stopped` keeps nothing. An allow
// of a declined target keeps the entry, so the next call to it asks again.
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

// The list declined_targets, on the store chain: a change that returns its input is a read
// (store.ts), so this module owns the key with its writer above.
async function declinedTargets(): Promise<readonly string[]> {
  return (await changeSession(STORAGE_KEYS.declinedTargets, (stored) => stored)) ?? [];
}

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

// The site of the prompt: the site key of the top page, or of the target of a declined target.
// A page with no site key, as about:blank, gives its scheme, because each prompt but tab_add has
// a site (spec 17.4, Response with a prompt, item 3).
function promptSite(url: string): string {
  const site = siteKey(url);
  if (site !== null) return site;
  try {
    return new URL(url).protocol.slice(0, -1);
  } catch {
    return "unknown";
  }
}

// The one builder of the asks of this module, for the nodes of an action, for no_focus, and for
// a declined target: the rules once each in the fixed order, and the highest source (D17, D27).
function protectedAsk(part: string, matches: readonly RuleMatch[], site: string, show: Record<string, unknown>): Verdict {
  return { ask: { kind: "protected", part, rules: ruleOrder(matches), source: topSource(matches), site, show } };
}

// The fields of the view of #250 (prompt_kinds_view.ts, ProtectedView): the action, the name
// (the one that matched a pattern, D35), the key of act key, and the target (the host and the
// path), with `target_key`, the declined target that a decline keeps. `show` stays in the
// extension: no field of a response holds a page string.
function showOf(call: ToolCall, target: TargetInfo, lists: RuleLists): Record<string, unknown> {
  const url = targetUrl(target);
  return {
    action: call.tool === "act" ? text(call.args.action) : call.tool,
    name: cutValue(matchedName(target, lists.names)),
    ...(call.tool === "act" && call.args.action === "key" ? { key: text(call.args.key) } : {}),
    ...(url === undefined ? {} : targetShow(url)),
  };
}

// The target line of the view (the host and the path) and `target_key`, the declined target
// that a decline keeps, for a URL.
function targetShow(url: string): { target?: string; target_key?: string } {
  const shown = hostPath(url);
  const key = declinedKey(url);
  return { ...(shown === undefined ? {} : { target: shown }), ...(key === null ? {} : { target_key: key }) };
}

// The check of the nodes of an action, after the aim and before the first press (A5): the
// reader on each node, then the block lists on the URL of a link and on the action of a form
// that a submit control posts to (site_blocked with the source of the entry, and no prompt,
// UC29, R19), then the rules with the declined targets. With no match the verdict passes. Else
// it is one `protected` ask for the first target that matched, with the rules of each target.
// `keys` reads each node as the target of Enter or Space, so a field submits its form and its
// default button is a target too, and `names` is the walk read of a key with no target (#256).
export async function protectedVerdict(
  session: CdpSession,
  call: ToolCall,
  nodes: readonly TargetNode[],
  options: StepOptions = {},
): Promise<Verdict> {
  const tabId = call.args.tab_id as number;
  const url = (await readTab(tabId)).url ?? "";
  // The reads of the nodes, of the sticky ids, and of the declined targets do not wait on each
  // other.
  const [reads, { sticky }, declined] = await Promise.all([
    Promise.all(nodes.map((node) => readTargets(session, tabId, node, { ...options, tabUrl: url }))),
    safetyOf(tabId),
    declinedTargets(),
  ]);
  const targets = reads.flat();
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
    const found = matchRules(target, sticky, lists, declined);
    if (found.length === 0) continue;
    first ??= target;
    matches.push(...found);
  }
  if (first === undefined) return null;
  return protectedAsk(`${tabId}:${first.node.frame ?? ""}:${first.node.node}`, matches, promptSite(url), showOf(call, first, lists));
}

// Enter or Space with no target and no focused node that the walk could find (spec 17.3, Type
// and key, item 11; #256): the rule no_focus on the top site. Enter and Space on one tab join
// one prompt, and a decline keeps no target.
export async function noFocusVerdict(call: ToolCall): Promise<Verdict> {
  const tabId = call.args.tab_id as number;
  const url = (await readTab(tabId)).url ?? "";
  return protectedAsk(`${tabId}:no_focus`, [{ rule: "no_focus", source: "builtin" }], promptSite(url), {
    action: "key",
    key: text(call.args.key),
  });
}

// The `url` of a navigate or a tab_open whose declined key is in declined_targets (D33, UC21):
// one prompt for the key, with no tab in its part, so two tabs or two clients meet one prompt
// (D12). The site is the site of the target, because tab_open has no tab.
async function declinedVerdict(call: ToolCall, url: string): Promise<Verdict> {
  const key = declinedKey(url);
  if (key === null || !(await declinedTargets()).includes(key)) return null;
  return protectedAsk(key, [{ rule: "declined_target", source: "builtin" }], promptSite(url), { action: call.tool, ...targetShow(url) });
}

// The step: the declined target of the URL of the request. An act and secret_site have no
// `target`, so they pass here until #262 adds ask_each.
export const protectedCheck: Check = ({ call, target }) => (target === undefined ? Promise.resolve(null) : declinedVerdict(call, target));

// The call holds the grant of the declined target of this URL from the step, so navigate loads it
// direct (D17; tools/navigate.ts).
export function allowedDeclined(call: ToolCall, url: string): boolean {
  const key = declinedKey(url);
  return key !== null && (call.grants?.some((grant) => grant.key === promptKey("protected", key)) ?? false);
}

// The key and type calls with the key rules (#256): Enter or Space by key code, with any
// modifiers (so also " " and "\r"), and a type whose text has "\n" or "\r", at any length.
export function submitsByKey(call: ToolCall): boolean {
  if (call.tool !== "act") return false;
  if (call.args.action === "key") {
    const { code } = keyOf(text(call.args.key));
    return code === "Enter" || code === "Space";
  }
  return call.args.action === "type" && /[\n\r]/.test(text(call.args.text));
}

// The protected step of a key or type call in its handler, or undefined for none (#256): `keys`
// for the calls of submitsByKey, and the click rules alone for any other key with a point,
// because its click is a click (A4). #262 reads it for the set of A13: a key or type call with no
// step here gets ask_each in the pipeline step.
export function keyStep(call: ToolCall): StepOptions | undefined {
  if (submitsByKey(call)) return { keys: true };
  return call.tool === "act" && call.args.action === "key" && call.args.point !== undefined ? {} : undefined;
}
