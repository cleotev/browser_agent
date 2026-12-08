// The step `protected` of the pipeline (spec 17.4, Order of the checks, step 9; A13), and the
// protected check of a handler, after the aim and before the first press (spec 17.4, Protected
// actions, items 14 and 15; plan D27 to D33, D35, A2, A4, A5, A25, R19). The pipeline step runs
// for navigate, tab_open, each act, the inner secret_site, and form_fill, and it asks for a
// declined target of the `url` of a navigate or a tab_open (#256). The handler steps are a
// click, a double or right click, a drag, the link_click of navigate, a key with a point (A4) or
// a type with a point (#620), and Enter, Space, or a type with a newline (submitsByKey). For them
// the pipeline step lets the call pass, and the handler asks after the aim, so the pipeline step
// and the handler never both ask. The rule ask_each of a tab mode (#262; spec 17.4, Injection,
// modes, categories, item 5; A13) joins the rules of the handler steps in their one ask, and the
// pipeline step asks it for each other act call (type with a ref and no newline, scroll, select,
// hover, dialog, other keys), for secret_site, and for form_fill (AM22), before the handler and
// so before the ref check. hasHandlerStep says which path a call takes. The read of clipboard
// asks in its handler too, with the rule clipboard_read and ask_each in one ask
// (clipboardVerdict, #416). clipboard is no tool of the pipeline step, so a read asks once
// and a write asks nothing. The paste chord of act key asks in its handler with the same rule,
// after the aim or the focus walk and before the focus, the click, or the key (pasteVerdict,
// #419), so it takes the handler path too. file_upload asks in its handler with the rule
// file_upload (fileUploadVerdict, #404), before any command that changes the page, so it takes the
// handler path too.
//
// A check of a handler here returns a Verdict, and protectedStep of pipeline.ts or `need` turns
// it into a throw, as frameSite of site.ts does, so this module imports no value of the pipeline
// and the import graph keeps no cycle (spec 17.4, Prompt page, item 6 (1)).

import { fileNameOf } from "../caps.js";
import type { CdpSession } from "../cdp.js";
import type { ToolCall } from "../dispatch.js";
import { text } from "../dispatch.js";
import { modifierMask } from "../input.js";
import type { ClipboardOp } from "../keys.js";
import { clipboardOp, keyOf } from "../keys.js";
import { listsUnion } from "../lists.js";
import type { ErrorSource, PromptRule, ProtocolError } from "../proto.js";
import type { KindRules } from "../prompts.js";
import { promptKey } from "../prompts.js";
import type { RuleLists, RuleMatch } from "../rules.js";
import { declinedKey, matchRules, matchedName, ruleOrder, targetUrl, targetUrls, topSource } from "../rules.js";
import { maskOf } from "../secrets.js";
import { promptSite } from "../site_key.js";
import type { TabSafety } from "../store.js";
import { STORAGE_KEYS, changeSession } from "../store.js";
import type { ModeReason } from "../tab_mode.js";
import { modeOf } from "../tab_mode.js";
import { safetyOf } from "../tab_safety.js";
import { readTab } from "../tab_read.js";
import type { ReadOptions, TargetInfo, TargetNode } from "../target.js";
import { readTargets } from "../target.js";
import type { ReadMask } from "../tree.js";
import { cutValue, shownName, tableOf } from "../tree.js";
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

// The one builder of the asks of this module, for the nodes of an action, for a builtin rule of
// the top site (topRuleVerdict), and for a declined target: the rules once each in the fixed order, and the highest source (D17, D27).
// The site of each ask is promptSite of site_key.ts (#260): the top page, or the target of a
// declined target.
function protectedAsk(part: string, matches: readonly RuleMatch[], site: string, show: Record<string, unknown>): Verdict {
  return { ask: { kind: "protected", part, rules: ruleOrder(matches), source: topSource(matches), site, show } };
}

// The rule ask_each of a tab mode, with the source of what set the mode (D69, A24), or none.
function askEachRules(mode: ModeReason | null): RuleMatch[] {
  return mode === null ? [] : [{ rule: "ask_each", source: mode.source }];
}

// `show` with `ask_each_reason`, which picks the reason line of ask_each in the view (R12):
// `injection`, or the id of the category. It stays in the extension, as all of `show`.
function withReason(show: Record<string, unknown>, mode: ModeReason | null): Record<string, unknown> {
  return mode === null ? show : { ...show, ask_each_reason: mode.reason };
}

// The action of a prompt: the `action` of an act, type_secret for secret_site, whose act runs on
// the same grant (A2), and form_fill for a secret_site step of a form_fill, which carries the list
// `form_fill` and shares the grant of the form_fill request (AM41), click for a file_upload, whose
// one protected step is the click of its control (its file prompt has its own show, Q5), else the
// tool, as `navigate` for a link_click and `form_fill` for a form_fill.
function actionOf(call: ToolCall): string {
  if (call.tool === "secret_site") return Array.isArray(call.args.form_fill) ? "form_fill" : "type_secret";
  if (call.tool === "file_upload") return "click";
  return call.tool === "act" ? text(call.args.action) : call.tool;
}

// The key text of act key in a prompt (AM16, AM26): with modifiers, each modifier in the order of
// the call, then the key, joined with "+", and a key of one character in upper case ("Meta+V");
// a named key keeps its name ("Shift+Enter"), and " " reads "Space" ("Shift+Space"). A key with no
// modifier is the key ("Enter").
export function keyText(key: unknown, modifiers: unknown): string {
  const name = text(key);
  const names = Array.isArray(modifiers) ? modifiers.filter((entry): entry is string => typeof entry === "string") : [];
  if (names.length === 0) return name;
  const shown = name === " " ? "Space" : [...name].length === 1 ? name.toUpperCase() : name;
  return [...names, shown].join("+");
}

const keyShow = (call: ToolCall) =>
  call.tool === "act" && call.args.action === "key" ? { key: keyText(call.args.key, call.args.modifiers) } : {};

// The fields of the view of #250 (prompt_kinds_view.ts, ProtectedView): the action, the name
// (the one that matched a pattern, D35, as shownOf gives it), the key of act key, and the target
// (the host and the path), with `target_key`, the declined target that a decline keeps. `show`
// stays in the extension: no field of a response holds a page string.
function showOf(call: ToolCall, target: TargetInfo, name: string): Record<string, unknown> {
  const url = targetUrl(target);
  return {
    action: actionOf(call),
    name: cutValue(name),
    ...keyShow(call),
    ...(url === undefined ? {} : targetShow(url)),
  };
}

// The name that a prompt shows for a target (D35), through the mask of each reader of the tree:
// `***` for a node in a masked field, and in each text field after a history move (spec 17.4,
// Secrets, item 19 (2); #305). The rules match the name as the page gives it, so the mask changes
// only what the person sees and what the prompt record holds.
function shownOf(target: TargetInfo, lists: RuleLists, mask: ReadMask): string {
  return shownName({ ...target, name: matchedName(target, lists.names) }, mask);
}

// The fields of a prompt with no target: ask_each with no other rule (Q3), no_focus, and the paste
// chord. They are the action, the name of the node when it has one, and the key of act key. There
// is no target and no `target_key`, so a decline keeps no declined target: the person declined an
// action, not a target.
function modeShow(call: ToolCall, name: string | undefined): Record<string, unknown> {
  return { action: actionOf(call), ...(name === undefined || name === "" ? {} : { name: cutValue(name) }), ...keyShow(call) };
}

// The part of the key of a prompt with ask_each and no other rule: the actions of one tab in
// the mode join one prompt, as Enter and Space join one no_focus prompt.
const askEachPart = (tabId: number): string => `${tabId}:ask_each`;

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
// An act on a tab in a mode adds ask_each to the same ask, and with no other match it asks
// ask_each alone, with the name of its first target (#262, D17). The link_click of navigate gets
// no ask_each (D69).
export async function protectedVerdict(
  session: CdpSession,
  call: ToolCall,
  nodes: readonly TargetNode[],
  options: StepOptions = {},
): Promise<Verdict> {
  const tabId = call.args.tab_id as number;
  const url = (await readTab(tabId)).url ?? "";
  // The reads of the nodes, of the entry of the tab, and of the declined targets do not wait on
  // each other. The entry gives the sticky ids and the mode.
  const [reads, safety, declined] = await Promise.all([
    Promise.all(nodes.map((node) => readTargets(session, tabId, node, { ...options, tabUrl: url }))),
    safetyOf(tabId),
    declinedTargets(),
  ]);
  const mode = hasHandlerStep(call) ? await modeOf(tabId, url, safety) : null;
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
    const found = matchRules(target, safety.sticky, lists, declined);
    if (found.length === 0) continue;
    first ??= target;
    matches.push(...found);
  }
  const rules = [...matches, ...askEachRules(mode)];
  if (rules.length === 0) return null;
  const mask = maskOf(tabId, safety);
  const shown = (target: TargetInfo): string => shownOf(target, lists, mask);
  if (first === undefined) {
    const name = targets[0] === undefined ? undefined : shown(targets[0]);
    return protectedAsk(askEachPart(tabId), rules, promptSite(url), withReason(modeShow(call, name), mode));
  }
  const part = `${tabId}:${first.node.frame ?? ""}:${first.node.node}`;
  return protectedAsk(part, rules, promptSite(url), withReason(showOf(call, first, shown(first)), mode));
}

// The URL of the top page and the mode of the tab, with the tab and its entry read at once, and
// the entry, for the mask of a name.
async function topMode(tabId: number): Promise<{ url: string; mode: ModeReason | null; safety: TabSafety }> {
  const [tab, safety] = await Promise.all([readTab(tabId), safetyOf(tabId)]);
  const url = tab.url ?? "";
  return { url, mode: await modeOf(tabId, url, safety), safety };
}

// A builtin rule on the top site of the tab, and ask_each in the same ask on a tab in a mode
// (#262). The part is <tab>:<part>, so the calls of one tab join one prompt, and a decline keeps
// no target: show has no target_key (PROTECTED_KIND).
async function topRuleVerdict(call: ToolCall, rule: PromptRule, part: string, show: Record<string, unknown>): Promise<Verdict> {
  const tabId = call.args.tab_id as number;
  const { url, mode } = await topMode(tabId);
  const rules: RuleMatch[] = [{ rule, source: "builtin" }, ...askEachRules(mode)];
  return protectedAsk(`${tabId}:${part}`, rules, promptSite(url), withReason(show, mode));
}

// Enter or Space with no target and no focused node that the walk could find (spec 17.3, Type
// and key, item 11; #256): the rule no_focus.
export function noFocusVerdict(call: ToolCall): Promise<Verdict> {
  return topRuleVerdict(call, "no_focus", "no_focus", modeShow(call, undefined));
}

// clipboard read (spec 17.5, clipboard, item 2; D32, D37): the rule clipboard_read. The paste
// chord asks with the same rule and the part paste (pasteVerdict), so a paste and a read are two
// prompts (AM16).
export function clipboardVerdict(call: ToolCall): Promise<Verdict> {
  return topRuleVerdict(call, "clipboard_read", "clipboard_read", { action: "clipboard_read" });
}

// The size of a file in the prompt Q5 (AM4): bytes under 1,000, else KB under 1,000,000, else MB,
// with 1 KB = 1,000 bytes and one decimal that is cut, not rounded, so 999,999 reads "999.9 KB".
// The arithmetic is on integers, so no float can round a digit up.
export function sizeText(bytes: number): string {
  if (bytes < 1_000) return `${bytes} bytes`;
  const [unit, step] = bytes < 1_000_000 ? ["KB", 100] : ["MB", 100_000];
  const tenths = Math.floor(bytes / step);
  return `${Math.floor(tenths / 10)}.${tenths % 10} ${unit}`;
}

// The file line of Q5 (plan 8.2; AM4): the path with ~ for the home folder, as the daemon sent it,
// and the size.
export function fileLine(shown: string, size: number): string {
  return `${shown} · ${sizeText(size)}`;
}

// file_upload (spec 17.5, file_upload, item 6; D25, AM4, AM25): the rule file_upload, the part
// <tab>:file_upload:<path>, so two files are two prompts, and show with the file name and the file
// line. show has no target_key, so a decline keeps no declined target (PROTECTED_KIND). The grant is
// a once grant of the hash of the call, which holds the path and the size.
export function fileUploadVerdict(call: ToolCall): Promise<Verdict> {
  const path = text(call.args.path);
  return topRuleVerdict(call, "file_upload", `file_upload:${path}`, {
    action: "file_upload",
    file_name: fileNameOf(path),
    file_line: fileLine(text(call.args.shown), call.args.size as number),
  });
}

// The paste chord of act key (#419; spec 17.5, clipboard and the chords, item 4; D34, AM16, Q7):
// the rule clipboard_read, the part <tab>:paste, and the key text, with `name`, the name of the
// target node or of the first focused node, when it has one. The view reads "<client> wants to
// press Meta+V on "<name>" on <site>.".
export function pasteVerdict(call: ToolCall, name?: string): Promise<Verdict> {
  return topRuleVerdict(call, "clipboard_read", "paste", modeShow(call, name));
}

// The clipboard command of an act key call (clipboardOp), else null: the one read of the chord for
// the path of the pipeline step (hasHandlerStep) and for the handler, as keyStep is.
export function chordOp(call: ToolCall): ClipboardOp | null {
  return call.tool === "act" && call.args.action === "key" ? clipboardOp(call.args.key, modifierMask(call.args.modifiers)) : null;
}

// The `url` of a navigate or a tab_open whose declined key is in declined_targets (D33, UC21):
// one prompt for the key, with no tab in its part, so two tabs or two clients meet one prompt
// (D12). The site is the site of the target, because tab_open has no tab.
async function declinedVerdict(call: ToolCall, url: string): Promise<Verdict> {
  const key = declinedKey(url);
  if (key === null || !(await declinedTargets()).includes(key)) return null;
  return protectedAsk(key, [{ rule: "declined_target", source: "builtin" }], promptSite(url), { action: call.tool, ...targetShow(url) });
}

// The act calls whose handler runs the protected step after the aim (#255, #256): a click, a
// double or right click, a drag, and the key and type calls of keyStep. Each of them reaches
// protectedVerdict or noFocusVerdict before its first move, press, or key.
const CLICK_ACTIONS = ["click", "double_click", "right_click", "drag"];

// The one test of the path of ask_each (A13): true for a call whose handler step asks it, false
// for each other act, for secret_site, and for form_fill, which the pipeline step asks, so the
// pipeline step and the handler never both ask, and no call runs with no ask. The link_click of
// navigate is no act, so it gets no ask_each. The paste chord asks ask_each with clipboard_read in
// its handler (#419, R21). A paste chord with a point also keeps the click step of keyStep, so on a
// tab in a mode, or on a protected node, its handler asks two times: the click, then the paste, a
// known and deliberate order.
function hasHandlerStep(call: ToolCall): boolean {
  return call.tool === "act" && (CLICK_ACTIONS.includes(text(call.args.action)) || keyStep(call) !== undefined || chordOp(call) === "paste");
}

// ask_each in the pipeline step (A13): the mode of the top page, before the handler, so the ask
// comes before the ref check and a stale ref shows only after the allow. The name is the one of
// the row of a ref in the stored tree, when the tree has the ref, as read_page shows it: `***` for
// a row in a masked field (#305). The inner secret_site asks here, and the type_secret act after
// it runs on the same grant, because both hash one form (A2). A form_fill asks here one time for
// the whole fill, before its first field, with no name, also when a secret_site step of it asks
// first, so the prompt reads "<client> wants to form_fill on <site>." (AM22, AM41).
async function askEachVerdict(call: ToolCall, tabId: number): Promise<Verdict> {
  const { url, mode, safety } = await topMode(tabId);
  if (mode === null) return null;
  const ref = actionOf(call) === "form_fill" ? undefined : call.args.ref;
  const row = typeof ref === "string" ? tableOf(tabId)?.byRef.get(ref) : undefined;
  const name = row === undefined ? undefined : shownName(row, maskOf(tabId, safety));
  return protectedAsk(askEachPart(tabId), askEachRules(mode), promptSite(url), withReason(modeShow(call, name), mode));
}

// The step: the declined target of the URL of a navigate or a tab_open, and ask_each for an act
// with no handler step, for secret_site, and for form_fill (AM22). A navigate or a tab_open with
// no `url` passes.
export const protectedCheck: Check = ({ call, tabId, target }) => {
  if (target !== undefined) return declinedVerdict(call, target);
  const asks = call.tool === "secret_site" || call.tool === "form_fill" || (call.tool === "act" && !hasHandlerStep(call));
  return tabId === null || !asks ? Promise.resolve(null) : askEachVerdict(call, tabId);
};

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
// for the calls of submitsByKey, and the click rules alone for any other key or type with a
// point, because the click of its point is a click (A4; for type, #620). #262 reads it for the
// set of A13: a key or type call with no step here gets ask_each in the pipeline step.
export function keyStep(call: ToolCall): StepOptions | undefined {
  if (submitsByKey(call)) return { keys: true };
  const clicksPoint = call.tool === "act" && (call.args.action === "key" || call.args.action === "type") && call.args.point !== undefined;
  return clicksPoint ? {} : undefined;
}
