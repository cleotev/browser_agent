// The toolbar badge and its tooltip. Both come from stored state only, so a worker
// start and a change take one path (spec 17.1, Tabs and groups, item 8).

import { coalesced } from "./repaint.js";
import type { BadgeInputs } from "./store.js";
import { BADGE_KEYS, UNKNOWN_CLIENT, readBadgeInputs } from "./store.js";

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

export const refreshBadge = coalesced(paint);

export function handleStorageChange(changes: Record<string, unknown>): void {
  if (BADGE_KEYS.some((key) => key in changes)) void refreshBadge();
}
