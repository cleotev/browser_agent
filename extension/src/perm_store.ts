// The saved answers of the site permission (spec 17.4, Site permission, items 4 and 7, and
// Storage; plan D21, D24): `site_always` in chrome.storage.local and `site_session` in
// chrome.storage.session, each a list of site keys. A decline is not stored, and every
// client reads the same two lists. Each access is one step on the store chain, so a check
// after an answer sees the answer. A `session` answer ends when Chrome quits, when the last
// window of the profile closes (the J8 record of 2026-11-23, #285), and at a reload or an
// update of the extension, because Chrome empties the session area then. Only the worker
// loads this module, and the panel reads the two keys itself.

import { siteKey } from "./site_key.js";
import type { SiteKeys } from "./store.js";
import { STORAGE_KEYS, changeLocal, changeSession, readSites } from "./store.js";

export type SavedAnswer = "always" | "session";

// The page message of a press of Remove in the block "Sites" (#252). A page sends it to the
// worker, and no schema has it.
export interface RemoveSiteMessage {
  type: "remove_site";
  site: string;
}

function added(keys: SiteKeys | undefined, site: string): SiteKeys {
  return keys?.includes(site) ? keys : [...(keys ?? []), site];
}

// A list with no key left goes, and a list without the site stays as it is, so a remove of
// a site that is not there writes nothing.
function removed(keys: SiteKeys | undefined, site: string): SiteKeys | undefined {
  if (keys === undefined || !keys.includes(site)) return keys;
  const left = keys.filter((key) => key !== site);
  return left.length === 0 ? undefined : left;
}

// The saved answer of a site key, or null. `always` wins when a site is in both lists.
export async function answerOf(site: string): Promise<SavedAnswer | null> {
  const { always, session } = await readSites();
  if (always.includes(site)) return "always";
  return session.includes(site) ? "session" : null;
}

// The site of a URL has a saved answer (`session` or `always`): the rule of the dialog fix
// (D25) and of the link_click path of navigate (A17). A once grant is for one call, so it does
// not count. No URL, and a URL with no site key, as about:blank, give false.
export async function savedFor(url: string | undefined): Promise<boolean> {
  const site = url === undefined ? null : siteKey(url);
  return site !== null && (await answerOf(site)) !== null;
}

export async function saveSite(site: string, choice: SavedAnswer): Promise<void> {
  if (choice === "always") await changeLocal(STORAGE_KEYS.siteAlways, (keys) => added(keys, site));
  else await changeSession(STORAGE_KEYS.siteSession, (keys) => added(keys, site));
}

// From both lists. A site in neither list writes nothing.
export async function removeSite(site: string): Promise<void> {
  await Promise.all([
    changeLocal(STORAGE_KEYS.siteAlways, (keys) => removed(keys, site)),
    changeSession(STORAGE_KEYS.siteSession, (keys) => removed(keys, site)),
  ]);
}

function isRemoveSite(message: unknown): message is RemoveSiteMessage {
  const { type, site } = (message ?? {}) as Partial<Record<keyof RemoveSiteMessage, unknown>>;
  return type === "remove_site" && typeof site === "string";
}

// The onMessage handler of the block "Sites". A message that is not a remove_site with a
// string site changes nothing, and so does a site that is in neither list. It returns
// nothing, because a sendMessage waits on a listener that returns true.
export function handleSiteMessage(message: unknown): void {
  if (isRemoveSite(message)) removeSite(message.site).catch(console.error);
}
