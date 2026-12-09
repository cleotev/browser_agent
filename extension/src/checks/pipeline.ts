// The checks before a handler (spec 17.4, Order of the checks; plan 5.1, D8, D17, A13). One
// ordered list of steps, each a function of the call that gives a verdict: null to pass,
// an error, or an ask. An ask asks the person once: a kept answer of the client, the prompt
// key, and the hash of the call decides first (grants.ts), and with none the prompt opens
// or is joined, and the request ends with `prompt` and its handler does not run. A grant
// lets the step pass, and the next step runs. Each feature fills its own step module
// (state.ts, block.ts, site.ts, protected.ts), so no feature edits this list. worker.ts
// registers runChecks with dispatch, so dispatch does not import this module.

import type { CdpSession } from "../cdp.js";
import type { Refusal, ToolCall } from "../dispatch.js";
import {
  AskError,
  STOP_FREE,
  ToolError,
  dialogAnswer,
  fixesAt,
  isDialogAct,
  stoppedError,
  unknownTabError,
} from "../dispatch.js";
import { dialogOf } from "../dialog.js";
import { findKept, grantOf } from "../grants.js";
import { scriptOffError } from "../page_scripts.js";
import { askPrompt } from "../prompt_router.js";
import type { FailureDialog, FailurePage, ProtocolError } from "../proto.js";
import type { Ask } from "../prompts.js";
import { callHash, promptKey } from "../prompts.js";
import { siteKey } from "../site_key.js";
import { getTabs, isStopped, pageScriptsOn } from "../store.js";
import type { PageHeader } from "../tab_read.js";
import { ownedTab, pageHeader } from "../tab_read.js";
import type { TargetNode } from "../target.js";
import { blockCheck, refuseLanded } from "./block.js";
import type { StepOptions } from "./protected.js";
import { protectedCheck, protectedVerdict } from "./protected.js";
import { landedSite, siteCheck } from "./site.js";
import { stateCheck } from "./state.js";

export type { Ask };

export type Verdict = null | { error: ProtocolError; page?: FailurePage } | { ask: Ask };

// `target` is the URL that the call names: the `url` of navigate and tab_open, or the URL
// that a handler checks with checkTarget. `met` is a dialog that was open when the request
// came, and the request answers with it also if the dialog closed since.
export interface CheckContext {
  call: ToolCall;
  tabId: number | null;
  target?: string;
  met?: FailureDialog | null;
}

export type Check = (context: CheckContext) => Promise<Verdict>;

export const STEP_ORDER = ["owner", "stop", "state", "dialog", "block", "site", "protected"] as const;
export type StepName = (typeof STEP_ORDER)[number];

// A request with no tab, such as tab_open, skips these steps.
const NEEDS_TAB: readonly StepName[] = ["owner", "state", "dialog"];
// The steps that run only for some tools. The step `site` is the only site rule, for each
// page tool (checks/site.ts). The inner secret_site of #259 takes the steps of an act (spec
// 17.4, Secrets). form_fill joins the step `protected` for the rule ask_each of a tab mode,
// before its first field (spec 17.5, Rules for each P1 tool, item 2; AM22), and no other tool
// joins this list.
const STEP_TOOLS: Partial<Record<StepName, readonly string[]>> = {
  protected: ["navigate", "tab_open", "act", "secret_site", "form_fill"],
};
const TARGET_TOOLS = ["navigate", "tab_open"];
// The steps of a target URL that a handler checks (checkTarget). A history entry of back and
// forward gets no declined target check (#256; spec 17.4, Recorded limits, item 9).
const TARGET_STEPS: readonly StepName[] = ["block", "site"];
// secret_site reads a grant and does not end it, so the type_secret act after it passes
// on the same grant and ends it (A2), as the form_fill request after the secret_site steps
// of a form_fill does (AM41).
const READS_ONLY = "secret_site";

// The M2.1 rules (spec 17.3, Order in the extension).
async function owner({ call, tabId }: CheckContext): Promise<Verdict> {
  if (tabId === null || (await getTabs(call.client)).includes(tabId)) return null;
  return { error: unknownTabError(tabId) };
}

// Stop first, so a stopped agent gives stopped. Page scripts come in this step, before the steps
// block and site, so a refused eval_js opens no prompt and sends no command (spec 17.5, Rules for
// each P1 tool, item 4; AM9).
async function stop({ call }: CheckContext): Promise<Verdict> {
  if (!STOP_FREE.includes(call.tool) && (await isStopped())) return { error: stoppedError() };
  if (call.tool === "eval_js" && !(await pageScriptsOn())) return { error: scriptOffError() };
  return null;
}

async function dialog({ call, tabId, met }: CheckContext): Promise<Verdict> {
  if (tabId === null) return null;
  const open = met ?? dialogOf(tabId);
  if (open === null || isDialogAct(call)) return null;
  return dialogAnswer(call, tabId, open, await fixesAt(tabId));
}

// The step of each name. A test swaps an entry, as registerTool swaps a tool.
export const steps: Record<StepName, Check> = {
  owner,
  stop,
  state: stateCheck,
  dialog,
  block: blockCheck,
  site: siteCheck,
  protected: protectedCheck,
};

function applies(name: StepName, { call, tabId }: CheckContext): boolean {
  if (tabId === null && NEEDS_TAB.includes(name)) return false;
  return STEP_TOOLS[name]?.includes(call.tool) ?? true;
}

function targetOf({ tool, args }: ToolCall): string | undefined {
  const { url } = args;
  return TARGET_TOOLS.includes(tool) && typeof url === "string" && URL.canParse(url) ? url : undefined;
}

function tabOf({ args }: ToolCall): number | null {
  return Number.isInteger(args.tab_id) ? (args.tab_id as number) : null;
}

// The hash of each call, once: a call can ask in a step and again in its handler.
const hashes = new WeakMap<ToolCall, Promise<string>>();

function hashOf(call: ToolCall): Promise<string> {
  let hash = hashes.get(call);
  if (hash === undefined) {
    hash = callHash(call);
    hashes.set(call, hash);
  }
  return hash;
}

// A grant lets the check pass, and the call keeps it for its response. A kept decline ends
// the request with its error and `grant` (R14). With neither, the prompt of the key opens,
// or the request joins it. The first lookup here spares the prompt chain for a call that
// passes on a grant, and askPrompt looks up again on that chain (prompt_router.ts).
async function asked(call: ToolCall, tabId: number | null, ask: Ask): Promise<Refusal | null> {
  const hash = await hashOf(call);
  const waiter = { client: call.client, call: hash, ...(tabId === null ? {} : { tab_id: tabId }) };
  const kept = (await findKept(call.client, promptKey(ask.kind, ask.part), hash)) ?? (await askPrompt(ask, waiter));
  if ("id" in kept) return { prompt: kept };
  if (kept.error !== undefined) return { error: kept.error, grant: grantOf(kept) };
  const used = (call.grants ??= []);
  if (call.tool !== READS_ONLY && !used.some((one) => one.key === kept.key)) used.push(kept);
  return null;
}

async function decided(context: CheckContext, verdict: Verdict): Promise<Refusal | null> {
  if (verdict === null) return null;
  if ("ask" in verdict) return asked(context.call, context.tabId, verdict.ask);
  return verdict;
}

async function runSteps(context: CheckContext, names: readonly StepName[]): Promise<Refusal | null> {
  for (const name of names) {
    if (!applies(name, context)) continue;
    const refusal = await decided(context, await steps[name](context));
    if (refusal !== null) return refusal;
  }
  return null;
}

// The registered checks of dispatch.
export function runChecks(call: ToolCall, tabId: number | null, met: FailureDialog | null): Promise<Refusal | null> {
  return runSteps({ call, tabId, target: targetOf(call), met }, STEP_ORDER);
}

function thrown(refusal: Refusal): Error {
  if ("prompt" in refusal) return new AskError(refusal.prompt);
  const error = new ToolError(refusal.error, undefined, refusal.page);
  if (refusal.grant !== undefined) error.grant = refusal.grant;
  return error;
}

// A check inside a handler, as the frame site of an act: the same lookup as a step. It
// returns when the verdict passes or a grant decides, and it throws a ToolError for an
// error or a kept decline, and an AskError for an open prompt.
export async function need(call: ToolCall, verdict: Verdict): Promise<void> {
  const refusal = await decided({ call, tabId: tabOf(call) }, verdict);
  if (refusal !== null) throw thrown(refusal);
}

// The end of a read: the page header, from one read of the tab, after the rules for the block
// lists and for the site where the call landed (spec 17.4, Site permission, item 11 (7), and
// Policy files and block lists, item 13 (5)). It throws as need does.
export async function landedPage(call: ToolCall, tabId: number): Promise<PageHeader> {
  return (await landedTop(call, tabId)).page;
}

// landedPage with the site key of the URL that its rules checked, from the same read of the tab,
// so a navigation after the read cannot give a site that no rule of the call saw (network_read
// lists only the entries of that site, #414).
export async function landedTop(call: ToolCall, tabId: number): Promise<{ page: PageHeader; top: string | null }> {
  const tab = await ownedTab(call.client, tabId);
  refuseLanded(call, tab.url);
  await need(call, await landedSite(call, tab.url));
  return { page: pageHeader(tab), top: siteKey(tab.url ?? "") };
}

// The steps `block` and `site` on a URL that a handler finds, as the history entry of navigate
// back. It throws as need does.
export async function checkTarget(call: ToolCall, url: string): Promise<void> {
  const refusal = await runSteps({ call, tabId: tabOf(call), target: url }, TARGET_STEPS);
  if (refusal !== null) throw thrown(refusal);
}

// The protected check of a handler (spec 17.4, Protected actions, and Order of the checks, step
// 9): after the aim, so a `covered` or a `stale_ref` opens no prompt, and before the first move
// or press (A5). A blocked `href` or form `action` throws site_blocked, a match throws the
// `protected` prompt, and a grant of the call lets it pass. A click, a double or right click,
// a drag (both ends), the link_click of navigate, a key with a point, a type with a point (#620),
// and Enter, Space, or a type with a newline call it, the keys with `keys` (A4, A25; #256). It
// throws as need does.
export async function protectedStep(
  session: CdpSession,
  call: ToolCall,
  nodes: readonly TargetNode[],
  options?: StepOptions,
): Promise<void> {
  await need(call, await protectedVerdict(session, call, nodes, options));
}
