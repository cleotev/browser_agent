// The kept answers of the prompts (spec 17.4, Grant and kept answer; plan D11, D13, A2,
// R14), in the session key `grants`. A grant is an allow that is good for one call: it
// ends when the response of its call goes out with no `prompt` (endGrants), or at
// `until`. A kept decline is the error that the same call gets again, while the same check
// asks with the same key: a use does not end it, only `until` does. Both are found by the
// client, the prompt key, and the hash of the call, and Stop, client_gone, a worker start,
// and a port loss drop them. Each access is one step on the store chain, so a check after
// an answer sees the answer.

import type { Grant, PromptKind, ProtocolError } from "./proto.js";
import type { PromptRecord } from "./prompts.js";
import type { KeptAnswer } from "./store.js";
import { STORAGE_KEYS, changeSession } from "./store.js";

export const KEEP_MS = 120_000;

type Triple = Pick<KeptAnswer, "client" | "key" | "call">;

function sameCall(a: Triple, b: Triple): boolean {
  return a.client === b.client && a.key === b.key && a.call === b.call;
}

function live(entry: KeptAnswer, now: number): boolean {
  return now < entry.until;
}

// One step over the list. `change` returns its input for no change, and an empty list
// removes the key. It gives the list after the step.
function changeEntries(change: (entries: KeptAnswer[], now: number) => KeptAnswer[]): Promise<KeptAnswer[]> {
  return changeSession(STORAGE_KEYS.grants, (stored) => {
    const entries = stored ?? [];
    const next = change(entries, Date.now());
    if (next === entries) return stored;
    return next.length === 0 ? undefined : next;
  }).then((entries) => entries ?? []);
}

// The live entry of a client, a key, and a call, or null. It writes nothing.
export async function findKept(client: string, key: string, call: string): Promise<KeptAnswer | null> {
  const entries = await changeEntries((stored) => stored);
  const now = Date.now();
  return entries.find((entry) => sameCall(entry, { client, key, call }) && live(entry, now)) ?? null;
}

// A new answer replaces the entry of the same client, key, and call. The step drops each
// entry past its `until`.
export function keepAnswers(added: KeptAnswer[]): Promise<void> {
  if (added.length === 0) return Promise.resolve();
  return changeEntries((entries, now) => [
    ...entries.filter((entry) => live(entry, now) && !added.some((one) => sameCall(one, entry))),
    ...added,
  ]).then(() => undefined);
}

// The grants that a call used end with its response. A kept decline stays.
export function endGrants(used: readonly KeptAnswer[]): Promise<void> {
  if (used.length === 0) return Promise.resolve();
  return changeEntries((entries) => {
    const left = entries.filter(
      (entry) => entry.error !== undefined || !used.some((one) => sameCall(one, entry)),
    );
    return left.length === entries.length ? entries : left;
  }).then(() => undefined);
}

export function dropClientGrants(client: string): Promise<void> {
  return changeEntries((entries) => {
    const left = entries.filter((entry) => entry.client !== client);
    return left.length === entries.length ? entries : left;
  }).then(() => undefined);
}

export function dropAllGrants(): Promise<void> {
  return changeEntries((entries) => (entries.length === 0 ? entries : [])).then(() => undefined);
}

// The `grant` of a response: the prompt fields with no id.
export function grantOf({ kind, rules, source, site }: KeptAnswer): Grant {
  return { kind, rules, source, ...(site === undefined ? {} : { site }) } as Grant;
}

// One entry for each waiter with a call: a grant with an optional pick, or a kept decline
// with its error. A waiter with no call (a bind, an openFor record) has no request to keep.
export function keptFor(
  record: PromptRecord,
  now: number,
  extra: { pick?: number; error?: ProtocolError },
): KeptAnswer[] {
  const { key, rules, source, site } = record;
  return record.waiters.flatMap(({ client, call }) =>
    call === undefined
      ? []
      : [
          {
            client,
            key,
            call,
            until: now + KEEP_MS,
            kind: record.kind as PromptKind,
            rules,
            source,
            ...(site === undefined ? {} : { site }),
            ...extra,
          },
        ],
  );
}
