// The toolbar badge and its tooltip. Both come from stored state only, so a worker
// start and a change take one path (spec 17.1, Tabs and groups, item 8).

import type { BadgeInputs } from "./store.js";
import { STORAGE_KEYS, UNKNOWN_CLIENT, readBadgeInputs } from "./store.js";

// The other keys change often and cannot change the badge. #15's call ring is one.
const WATCHED: readonly string[] = [
  STORAGE_KEYS.tabSets,
  STORAGE_KEYS.gone,
  STORAGE_KEYS.clients,
  STORAGE_KEYS.prompts,
];

// Object.keys gives pid keys in number order, so the oldest pid comes first.
function liveClients({ sets, gone }: BadgeInputs): string[] {
  return Object.keys(sets).filter((client) => sets[client].length > 0 && !gone.includes(client));
}

export function badgeText(inputs: BadgeInputs): string {
  if (Object.keys(inputs.prompts).length > 0) return "?";
  return liveClients(inputs).length > 0 ? "ON" : "";
}

// The lines follow the badge, so the tooltip explains `ON`, and a live client with
// no tab is not shown.
export function badgeTitle(inputs: BadgeInputs, fallback: string): string {
  const lines = liveClients(inputs).map((client) => {
    const { client_name = UNKNOWN_CLIENT, client_path = "" } = inputs.clients[client] ?? {};
    return client_path === "" ? client_name : `${client_name}: ${client_path}`;
  });
  return lines.length > 0 ? lines.join("\n") : fallback;
}

async function paint(): Promise<void> {
  const inputs = await readBadgeInputs();
  await Promise.all([
    chrome.action.setBadgeText({ text: badgeText(inputs) }),
    chrome.action.setTitle({ title: badgeTitle(inputs, chrome.runtime.getManifest().name) }),
  ]);
}

// A whole paint takes one turn on this chain, so a stale paint only runs before a
// newer one, and the last paint reads the final state.
let painted: Promise<void> = Promise.resolve();

export function refreshBadge(): Promise<void> {
  painted = painted.then(paint).catch(console.error);
  return painted;
}

export function handleStorageChange(changes: Record<string, unknown>): void {
  if (WATCHED.some((key) => key in changes)) void refreshBadge();
}
