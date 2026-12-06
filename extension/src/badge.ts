// The toolbar badge and its tooltip. Both come from stored state only, so a worker
// start and a change take one path (spec 17.1, Tabs and groups, item 8).

import { coalesced } from "./repaint.js";
import type { BadgeInputs } from "./store.js";
import { BADGE_KEYS, UNKNOWN_CLIENT, readBadgeInputs, shownChange } from "./store.js";

// The colors of STOP (spec 17.3, UI state D1). The other states keep the colors of
// Chrome, as in M1: a color with alpha 0 gives them back (from general knowledge of
// the Chromium badge, not tested live). The colors are arrays, not hex strings: the
// real Chrome 158 refused the hex strings with "The color specification could not be
// parsed" on the extensions page (2026-12-06).
const STOP_BACKGROUND: [number, number, number, number] = [179, 38, 30, 255]; // #b3261e
const STOP_TEXT: [number, number, number, number] = [255, 255, 255, 255]; // #ffffff
// The other states give the background back to Chrome with alpha 0 (accepted, verified in the
// worker console of Chrome 158, 2026-12-06). The text cannot take alpha 0 (refused, verified
// the same day), so it takes opaque white, the text color that Chrome uses for its badge.
const CHROME_BACKGROUND: [number, number, number, number] = [0, 0, 0, 0];
const CHROME_TEXT: [number, number, number, number] = [255, 255, 255, 255];

// Object.keys gives pid keys in number order, so the oldest pid comes first.
function liveClients({ sets, gone }: BadgeInputs): string[] {
  return Object.keys(sets).filter((client) => sets[client].length > 0 && !gone.includes(client));
}

// STOP wins over ?, ? wins over !, and ! wins over ON (spec 17.3, Stop, item 6; 17.4, Hand
// over and CAPTCHA, item 10). ! keeps the colors of Chrome, as ? and ON (plan 6.2, V).
export function badgeText(inputs: BadgeInputs): string {
  if (inputs.stopped) return "STOP";
  if (Object.keys(inputs.prompts).length > 0) return "?";
  if (inputs.alert) return "!";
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
    chrome.action.setBadgeBackgroundColor({ color: inputs.stopped ? STOP_BACKGROUND : CHROME_BACKGROUND }),
    chrome.action.setBadgeTextColor({ color: inputs.stopped ? STOP_TEXT : CHROME_TEXT }),
    chrome.action.setTitle({ title: badgeTitle(inputs, chrome.runtime.getManifest().name) }),
  ]);
}

export const refreshBadge = coalesced(paint);

export function handleStorageChange(changes: Record<string, unknown>): void {
  if (shownChange(changes, BADGE_KEYS)) void refreshBadge();
}
