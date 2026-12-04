// The call log. The ring is what the side panel shows, so it holds the host and
// never the path, the query, or the args; only the file name of a file_upload
// (CallEntry.file).

import { cutTo, fileNameOf } from "./caps.js";
import type { CallEvent, ToolCall } from "./dispatch.js";
import type { ClipboardArgs, ProtocolError, RecordGifArgs, ResponseError, ResponseOk, ResponsePrompt } from "./proto.js";
import { ACT_ACTIONS } from "./proto.js";
import type { PromptOutcome } from "./prompts.js";
import type { CallAction, CallEntry, Clients } from "./store.js";
import { UNKNOWN_CLIENT, updateRing } from "./store.js";

export const RING_SIZE = 200;

const RECORD_OPS: readonly RecordGifArgs["op"][] = ["start", "stop"];
const CLIPBOARD_OPS: readonly ClipboardArgs["op"][] = ["read", "write"];

// The ring keeps only a listed action, so a panel cell never shows other text: the action of an
// act, and the op of a record_gif or a clipboard, for the tool cells "record_gif start" and
// "clipboard read" (plan 8.2, C2). The text of a clipboard write is never in an entry.
function actionOf({ tool, args }: ToolCall): CallAction | undefined {
  if (tool === "act") return ACT_ACTIONS.find((listed) => listed === args.action);
  if (tool === "record_gif") return RECORD_OPS.find((op) => op === args.op);
  if (tool === "clipboard") return CLIPBOARD_OPS.find((op) => op === args.op);
  return undefined;
}

// The form of a key name of the secrets file (spec 17.4, Secrets, item 15; D55), as the daemon
// checks `field` (keyNamePattern of internal/daemon/fields.go).
const KEY_NAME = /^[A-Za-z0-9 _-]{1,40}$/;

const isKeyName = (field: unknown): field is string => typeof field === "string" && KEY_NAME.test(field);

// The key name of a type_secret, for the row `act type_secret · Password` (plan 6.2, V2), and
// only in that form, so the slot holds no other text. For a form_fill, the key names of its
// secret fields in field order, joined with ", ", for the row `form_fill` with the site cell
// "127.0.0.1:8371 · Username, Password", and none with no secret field (plan 8.2, C2; AM3). An
// entry never holds `secret`, a `value`, or an `option`.
function fieldOf(call: ToolCall, action: CallAction | undefined): string | undefined {
  const { field, fields } = call.args;
  if (call.tool === "form_fill") {
    const keys = (Array.isArray(fields) ? fields : []).map((item: unknown) => (item as { field?: unknown } | null)?.field).filter(isKeyName);
    return keys.length === 0 ? undefined : keys.join(", ");
  }
  return action === "type_secret" && isKeyName(field) ? field : undefined;
}

// CallEntry.file (plan 8.2, C2; AM25): 80 code points at most, cut at a code point border.
const FILE_MAX = 80;

// The file name of a file_upload, for the site cell "127.0.0.1:8765 · note.txt" (plan 8.2, C2;
// AM25), and only that: the entry never holds the folders of the path.
function fileOf({ tool, args }: ToolCall): string | undefined {
  if (tool !== "file_upload" || typeof args.path !== "string") return undefined;
  const name = cutTo(fileNameOf(args.path), FILE_MAX);
  return name === "" ? undefined : name;
}

export function hostOf(url: unknown): string {
  if (typeof url !== "string") return "";
  try {
    return new URL(url).host;
  } catch {
    return "";
  }
}

function pageHost(response: ResponseOk | ResponseError): string {
  if (!response.ok) return "";
  const page = response.result.page as { url?: unknown } | undefined;
  return hostOf(page?.url);
}

// A later hello can rename a client, so an entry keeps the name that its call had.
export function ringStart(
  ring: CallEntry[],
  call: ToolCall,
  clients: Clients,
  now: number,
): CallEntry[] {
  const action = actionOf(call);
  const field = fieldOf(call, action);
  const file = fileOf(call);
  const entry: CallEntry = {
    id: call.id,
    client: call.client,
    client_name: clients[call.client]?.client_name ?? UNKNOWN_CLIENT,
    tool: call.tool,
    ...(action === undefined ? {} : { action }),
    ...(field === undefined ? {} : { field }),
    ...(file === undefined ? {} : { file }),
    site: hostOf(call.args.url),
    started_at: now,
    ended_at: null,
    status: "running",
    code: null,
  };
  return [...ring, entry].slice(-RING_SIZE);
}

// An entry that has no end yet: a call that runs, or a call that waits on its prompt.
function isOpen({ status }: CallEntry): boolean {
  return status === "running" || status === "waiting";
}

function ended(entry: CallEntry, status: "error" | "lost", code: string | null, now: number): CallEntry {
  const { prompt: _, ...rest } = entry;
  return { ...rest, status, ended_at: now, code };
}

// Only an open entry matches, so a flight timer that outlives its link cannot turn `lost`
// back, and an evicted call changes nothing. A response with `ok: false` and `prompt` has
// no error: its entry waits on the prompt, and the end of the prompt ends it (spec 17.4,
// Teardown and failure, the row "Log row waiting").
export function ringEnd(
  ring: CallEntry[],
  call: ToolCall,
  response: ResponseOk | ResponseError | ResponsePrompt,
  now: number,
): CallEntry[] {
  const index = ring.findIndex(
    (entry) => entry.id === call.id && entry.client === call.client && isOpen(entry),
  );
  if (index === -1) return ring;
  if (!response.ok && "prompt" in response) {
    return ring.with(index, { ...ring[index], status: "waiting", prompt: response.prompt.id });
  }
  return ring.with(index, {
    ...ring[index],
    site: pageHost(response) || ring[index].site,
    ended_at: now,
    status: response.ok ? "ok" : "error",
    code: response.ok ? null : response.error.code,
  });
}

// The entries that `matches` takes end with `status` and `code`. No match gives the same
// array, so the worker writes nothing.
function endWhere(
  ring: CallEntry[],
  matches: (entry: CallEntry) => boolean,
  status: "error" | "lost",
  code: string | null,
  now: number,
): CallEntry[] {
  if (!ring.some(matches)) return ring;
  return ring.map((entry) => (matches(entry) ? ended(entry, status, code, now) : entry));
}

// An end with no event: a worker start and a port loss end each open entry (R17).
export function ringLost(ring: CallEntry[], now: number): CallEntry[] {
  return endWhere(ring, isOpen, "lost", null, now);
}

// The end of a prompt with its event. After an allow its waiting entries leave the ring,
// because the second send writes its own entry. Each other end gives the code of the error
// of the event.
export function ringPromptEnd(
  ring: CallEntry[],
  prompt: string,
  answer: PromptOutcome["answer"],
  code: string | null,
  now: number,
): CallEntry[] {
  const waits = (entry: CallEntry): boolean => entry.status === "waiting" && entry.prompt === prompt;
  if (answer !== "allow") return endWhere(ring, waits, "error", code, now);
  return ring.some(waits) ? ring.filter((entry) => !waits(entry)) : ring;
}

// A client_gone withdraw ends the waiting entries of the client with no event (R17).
export function ringClientLost(ring: CallEntry[], client: string, now: number): CallEntry[] {
  return endWhere(ring, (entry) => entry.status === "waiting" && entry.client === client, "lost", null, now);
}

// Dispatch does not wait for this, so a failed ring write cannot stop a call.
export async function recordCall(event: CallEvent): Promise<void> {
  if (event.call.inner) return;
  const now = Date.now();
  await updateRing((ring, clients) =>
    event.phase === "start"
      ? ringStart(ring, event.call, clients, now)
      : ringEnd(ring, event.call, event.response, now),
  );
}

export function markCallsLost(): Promise<void> {
  const now = Date.now();
  return updateRing((ring) => ringLost(ring, now));
}

export function endPromptCalls(prompt: string, answer: PromptOutcome["answer"], error?: ProtocolError): Promise<void> {
  const now = Date.now();
  return updateRing((ring) => ringPromptEnd(ring, prompt, answer, error?.code ?? null, now));
}

export function markClientLost(client: string): Promise<void> {
  const now = Date.now();
  return updateRing((ring) => ringClientLost(ring, client, now));
}
