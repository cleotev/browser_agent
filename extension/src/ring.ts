// The call log. The ring is what the side panel shows, so it holds the host and
// never the path, the query, or the args.

import type { CallEvent, ToolCall } from "./dispatch.js";
import type { ResponseError, ResponseOk } from "./proto.js";
import type { CallEntry, Clients } from "./store.js";
import { UNKNOWN_CLIENT, updateRing } from "./store.js";

export const RING_SIZE = 200;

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
  if (call.inner) return ring;
  const entry: CallEntry = {
    id: call.id,
    client: call.client,
    client_name: clients[call.client]?.client_name ?? UNKNOWN_CLIENT,
    tool: call.tool,
    site: hostOf(call.args.url),
    started_at: now,
    ended_at: null,
    status: "running",
    code: null,
  };
  return [...ring, entry].slice(-RING_SIZE);
}

// Only a running entry matches, so a flight timer that outlives its link cannot
// turn `lost` back, and an evicted or inner call changes nothing.
export function ringEnd(
  ring: CallEntry[],
  call: ToolCall,
  response: ResponseOk | ResponseError,
  now: number,
): CallEntry[] {
  const index = ring.findIndex(
    (entry) => entry.id === call.id && entry.client === call.client && entry.status === "running",
  );
  if (index === -1) return ring;
  const next = [...ring];
  next[index] = {
    ...ring[index],
    site: pageHost(response) || ring[index].site,
    ended_at: now,
    status: response.ok ? "ok" : "error",
    code: response.ok ? null : response.error.code,
  };
  return next;
}

export function ringLost(ring: CallEntry[], now: number): CallEntry[] {
  if (!ring.some((entry) => entry.status === "running")) return ring;
  return ring.map((entry) =>
    entry.status === "running" ? { ...entry, status: "lost", ended_at: now } : entry,
  );
}

// Dispatch does not wait for this, so a failed ring write cannot stop a call.
export function recordCall(event: CallEvent): void {
  const now = Date.now();
  updateRing((ring, clients) =>
    event.phase === "start"
      ? ringStart(ring, event.call, clients, now)
      : ringEnd(ring, event.call, event.response, now),
  ).catch(console.error);
}

export function markCallsLost(): Promise<void> {
  const now = Date.now();
  return updateRing((ring) => ringLost(ring, now));
}
