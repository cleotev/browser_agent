// The general prompt store (spec 17.4, Response with a prompt, Grant and kept answer, and
// Stop, exit, and several prompts; plan 5.1, D8, D10 to D17, A2, R14, R15). The session
// key `prompts` maps a prompt key, the kind and the part, to one record, so one prompt is
// open for each key, and the bind prompt of M1 is the kind `bind`. This module holds the
// record types, the keys, the hash of a call, the answer rules of each kind, and the pure
// steps on a record. prompt_router.ts does each step that needs a window, a panel, or an
// event, and it imports this module, so the import graph keeps no cycle.

import type { ErrorSource, Prompt, PromptChoice, PromptKind, PromptRule, ProtocolError } from "./proto.js";

export type RecordKind = PromptKind | "bind";

// What a check asks (plan 5.1). `part` is the site key, or the target of the kind. `show`
// holds the fields of the view of the kind beside these fields, by their names (#250).
export interface Ask {
  kind: PromptKind;
  part: string;
  rules: PromptRule[];
  source: ErrorSource;
  site?: string; // Absent only for tab_add.
  show: Record<string, unknown>;
}

// `call` is the hash of the request (callHash), absent for a bind and for a record that
// openFor opened. `tab_id` is the tab of the request, for the end of a closed tab.
export interface PromptWaiter {
  client: string;
  client_name: string;
  client_path: string;
  call?: string;
  tab_id?: number;
}

// One open prompt. `id` is the `prompt.id` of the wire, and `opened_at` the queue order.
// The first waiter is the client that the prompt names.
export interface PromptRecord {
  id: string;
  kind: RecordKind;
  key: string;
  opened_at: number;
  rules: PromptRule[];
  source: ErrorSource;
  site?: string;
  show: Record<string, unknown>;
  waiters: PromptWaiter[];
  surface: "panel" | "window";
  panel_window_id?: number;
}

export type Prompts = Record<string, PromptRecord>; // By prompt key.

// The fields of a record that its open sets, before the router adds the id, the time,
// the waiters, and the surface.
export type RecordFields = Pick<PromptRecord, "kind" | "key" | "rules" | "source" | "site" | "show">;

// The three page messages (spec 17.4, Prompt page, item 3). A page sends them to the
// worker, and no schema has them. `choice` is only for the allow of a site record, and
// `pick` only for the allow of a tab_add record.
export interface PromptAnswerMessage {
  type: "prompt_answer";
  id: string;
  answer: "allow" | "decline";
  choice?: PromptChoice;
  pick?: number;
}

export interface HandoverDoneMessage {
  type: "handover_done";
  tab_id: number;
}

export interface ModeClearMessage {
  type: "mode_clear";
  tab_id: number;
}

// How a record ended, for the answer rules of its kind.
export interface PromptOutcome {
  answer: "allow" | "decline" | "stopped";
  choice?: PromptChoice;
  pick?: number;
}

// The answer rules of a kind, which the feature issue of the kind registers. `declined` is
// the error of a decline, absent for download. `onAnswer` runs at a press, at a close of
// the prompt window (a decline), and at Stop (`stopped`), before the prompt_result goes
// out, and not at a closed tab, a client_gone, or a teardown. `grants` is true when the
// allow is good for one call. A kind with `keepAtClientGone` keeps its record when its last
// waiter goes, and through a worker start and a port loss (the download prompt of #260).
// `settle` gives the outcome that a press of the person stands for, before each other rule
// reads it: the pick of a tab that a tab_add record did not offer is a decline (#263).
export interface KindRules {
  declined?: (record: PromptRecord) => ProtocolError;
  onAnswer?: (record: PromptRecord, outcome: PromptOutcome) => void | Promise<void>;
  grants?: (outcome: PromptOutcome) => boolean;
  keepAtClientGone?: boolean;
  settle?: (record: PromptRecord, outcome: PromptOutcome) => PromptOutcome;
}

const kinds = new Map<PromptKind, KindRules>();

export function registerKind(kind: PromptKind, rules: KindRules): void {
  kinds.set(kind, rules);
}

// A bind and a kind with no registration have no rule.
export function kindRules(kind: RecordKind): KindRules {
  return kind === "bind" ? {} : (kinds.get(kind) ?? {});
}

export function promptKey(kind: RecordKind, part: string): string {
  return `${kind}:${part}`;
}

// The key of a bind record is `bind:<browser_id>`.
export function bindBrowserId({ key }: PromptRecord): string {
  return key.slice(promptKey("bind", "").length);
}

// The fields that the `prompt` of a response and a `grant` share, with no absent `site`.
export function ruleFields<K>({ kind, rules, source, site }: { kind: K; rules: PromptRule[]; source: ErrorSource; site?: string }) {
  return { kind, rules, source, ...(site === undefined ? {} : { site }) };
}

export function askFields(ask: Ask): RecordFields {
  return { ...ruleFields(ask), key: promptKey(ask.kind, ask.part), show: ask.show };
}

// A waiter of the same client with the same call is there already (R15: a second send of
// a waiter changes nothing). A bind has no call, so a client waits on it once.
export function withWaiter(record: PromptRecord, waiter: PromptWaiter): PromptRecord {
  const there = record.waiters.some(({ client, call }) => client === waiter.client && call === waiter.call);
  return there ? record : { ...record, waiters: [...record.waiters, waiter] };
}

// The `prompt` of a response. A bind never goes on the wire.
export function wirePrompt(record: PromptRecord): Prompt {
  return { id: record.id, ...ruleFields(record) } as Prompt;
}

export function recordById(prompts: Prompts, id: string): PromptRecord | undefined {
  return Object.values(prompts).find((record) => record.id === id);
}

interface HashedCall {
  tool: string;
  args: Record<string, unknown>;
}

// Both steps of type_secret hash one fixed form, so no hash comes from `secret` or from
// `field`, and the grant of secret_site serves the act after it (A2). A form_fill and each
// secret_site step of it also hash one fixed form, of their field `form_fill` (AM21, AM41).
function hashInput({ tool, args }: HashedCall): HashedCall {
  // A form_fill, and each secret_site step of it, hash the client input only (AM21, AM41):
  // no secret, no field, no index, and no quiet_ms. So one grant serves the steps and the
  // request, and no grant hash holds a secret.
  // A form_fill always takes this form, also with no list, so its hash never reads `fields`.
  if (tool === "form_fill" || (tool === "secret_site" && Array.isArray(args.form_fill))) {
    return { tool: "form_fill", args: { tab_id: args.tab_id, form_fill: args.form_fill } };
  }
  if (tool !== "secret_site" && !(tool === "act" && args.action === "type_secret")) return { tool, args };
  return { tool: "act", args: { action: "type_secret", tab_id: args.tab_id, ref: args.ref } };
}

// The keys sorted at each depth. JSON.stringify drops an undefined value, as for any key.
function canonical(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(canonical);
  if (typeof value !== "object" || value === null) return value;
  const entries = Object.entries(value).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
  return Object.fromEntries(entries.map(([key, item]) => [key, canonical(item)]));
}

// The hash of a request: SHA-256 of the canonical JSON of the tool and the arguments, as
// lower-case hex (plan 5.1).
export async function callHash(call: HashedCall): Promise<string> {
  const bytes = new TextEncoder().encode(JSON.stringify(canonical(hashInput(call))));
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
  return Array.from(digest, (byte) => byte.toString(16).padStart(2, "0")).join("");
}
