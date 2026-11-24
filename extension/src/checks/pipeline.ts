// The checks before a handler (spec 17.4, Order of the checks; plan 5.1, D8, D17, A13). One
// ordered list of steps, each a function of the call that gives a verdict: null to pass,
// an error, or an ask. An ask asks the person once: a kept answer of the client, the prompt
// key, and the hash of the call decides first (grants.ts), and with none the prompt opens
// or is joined, and the request ends with `prompt` and its handler does not run. A grant
// lets the step pass, and the next step runs. Each feature fills its own step module
// (state.ts, block.ts, site.ts, protected.ts), so no feature edits this list. worker.ts
// registers runChecks with dispatch, so dispatch does not import this module.

import type { Refusal, ToolCall } from "../dispatch.js";
import {
  AskError,
  STOP_FREE,
  ToolError,
  dialogAnswer,
  fixesAt,
  guardTop,
  isDialogAct,
  stoppedError,
  unknownTabError,
} from "../dispatch.js";
import { dialogOf } from "../dialog.js";
import { findKept, grantOf } from "../grants.js";
import { askPrompt } from "../prompt_router.js";
import type { FailureDialog, FailurePage, ProtocolError } from "../proto.js";
import type { Ask } from "../prompts.js";
import { callHash, promptKey } from "../prompts.js";
import type { KeptAnswer } from "../store.js";
import { getTabs, isStopped } from "../store.js";
import { blockCheck } from "./block.js";
import { protectedCheck } from "./protected.js";
import { siteCheck } from "./site.js";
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

export const STEP_ORDER = ["owner", "stop", "state", "dialog", "block", "guard", "site", "protected"] as const;
export type StepName = (typeof STEP_ORDER)[number];

// A request with no tab, such as tab_open, meets only the steps that need none.
const TAB_STEPS: readonly StepName[] = ["owner", "state", "dialog", "guard"];
// The guard of M2.1 holds for act until #264 (spec 17.3, Guard), and for the inner
// secret_site of #259, which takes the steps of an act (spec 17.4, Secrets).
const GUARD_TOOLS = ["act", "secret_site"];
// The protected step also runs for the inner secret_site of #259, which takes the steps of
// an act. No other tool joins this list.
const PROTECTED_TOOLS = ["navigate", "tab_open", "act", "secret_site"];
const TARGET_TOOLS = ["navigate", "tab_open"];
// The steps of a target URL that a handler checks (checkTarget).
const TARGET_STEPS: readonly StepName[] = ["block", "site", "protected"];
// secret_site reads a grant and does not end it, so the type_secret act after it passes
// on the same grant and ends it (A2).
const READS_ONLY = "secret_site";

// The M2.1 rules (spec 17.3, Order in the extension).
async function owner({ call, tabId }: CheckContext): Promise<Verdict> {
  if (tabId === null || (await getTabs(call.client)).includes(tabId)) return null;
  return { error: unknownTabError(tabId) };
}

async function stop({ call }: CheckContext): Promise<Verdict> {
  return !STOP_FREE.includes(call.tool) && (await isStopped()) ? { error: stoppedError() } : null;
}

async function dialog({ call, tabId, met }: CheckContext): Promise<Verdict> {
  if (tabId === null) return null;
  const open = met ?? dialogOf(tabId);
  if (open === null || isDialogAct(call)) return null;
  return dialogAnswer(call, tabId, open, await fixesAt(tabId));
}

async function guard({ tabId }: CheckContext): Promise<Verdict> {
  return tabId === null ? null : guardTop(tabId);
}

// The step of each name. A test swaps an entry, as registerTool swaps a tool.
export const steps: Record<StepName, Check> = {
  owner,
  stop,
  state: stateCheck,
  dialog,
  block: blockCheck,
  guard,
  site: siteCheck,
  protected: protectedCheck,
};

function applies(name: StepName, { call, tabId }: CheckContext): boolean {
  if (tabId === null && TAB_STEPS.includes(name)) return false;
  if (name === "guard") return GUARD_TOOLS.includes(call.tool);
  if (name === "protected") return PROTECTED_TOOLS.includes(call.tool);
  return true;
}

function targetOf({ tool, args }: ToolCall): string | undefined {
  const { url } = args;
  return TARGET_TOOLS.includes(tool) && typeof url === "string" && URL.canParse(url) ? url : undefined;
}

function tabOf({ args }: ToolCall): number | null {
  return Number.isInteger(args.tab_id) ? (args.tab_id as number) : null;
}

// A grant lets the check pass, and the call keeps it for its response. A kept decline ends
// the request with its error and `grant` (R14). With neither, the prompt of the key opens,
// or the request joins it. The prompt chain looks up the kept answer again, so an answer
// that lands between the first lookup and the open gives its kept answer here.
async function asked(call: ToolCall, tabId: number | null, ask: Ask): Promise<Refusal | null> {
  const key = promptKey(ask.kind, ask.part);
  const hash = await callHash(call);
  const lookup = (): Promise<KeptAnswer | null> => findKept(call.client, key, hash);
  const waiter = { client: call.client, call: hash, ...(tabId === null ? {} : { tab_id: tabId }) };
  const kept = (await lookup()) ?? (await askPrompt(ask, waiter, lookup));
  if ("id" in kept) return { prompt: kept };
  if (kept.error !== undefined) return { error: kept.error, grant: grantOf(kept) };
  const used = (call.grants ??= []);
  if (call.tool !== READS_ONLY && !used.some((one) => one.key === kept.key)) used.push(kept);
  return null;
}

function decided(context: CheckContext, verdict: Verdict): Promise<Refusal | null> {
  if (verdict === null) return Promise.resolve(null);
  if ("ask" in verdict) return asked(context.call, context.tabId, verdict.ask);
  return Promise.resolve(verdict);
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

// The steps `block`, `site`, and `protected` on a URL that a handler finds, as the history
// entry of navigate back or the href of a link click. It throws as need does.
export async function checkTarget(call: ToolCall, url: string): Promise<void> {
  const refusal = await runSteps({ call, tabId: tabOf(call), target: url }, TARGET_STEPS);
  if (refusal !== null) throw thrown(refusal);
}
