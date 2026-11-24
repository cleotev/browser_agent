// The high-risk categories (spec 17.4, Injection, modes, categories, items 7 and 8; plan D70,
// A14, A24, A32, R4): the built-in site lists, the sites and the blocks of the policy lists of
// the live clients (lists.ts, #253), the allow setting of the side panel in
// chrome.storage.local, and the session key category_state that the panel reads. A page on a
// site of a category that is not allowed is in the mode ask_each (modeOf of tab_mode.ts), with
// no stored mode and no alert, so the mode ends when the tab leaves the site. A blocked
// category gives the block lists one entry for each of its sites, so blockOf and the session
// rules refuse it with site_blocked and the source of the block, and no text names the
// category. Only the panel allows a category, because a file must not turn a prompt off, and a
// block of the user or of the organization wins over an allow.

import { onChain } from "./dispatch.js";
import type { ClientLists } from "./lists.js";
import { highestSource, holdsHost, hostParts, listsUnion, setCategoryBlocks, urlForm } from "./lists.js";
import type { Category, ErrorSource, ListSource } from "./proto.js";
import { CATEGORIES } from "./proto.js";
import { siteKey } from "./site_key.js";
import type { CategoryAllow, CategoryState, CategoryStateValue } from "./store.js";
import { STORAGE_KEYS, changeLocal, changeSession } from "./store.js";

// The first built-in lists. They are from general knowledge and unverified, and they are data
// that a later issue can change. Each entry is a registered domain in lower case, in one list
// only, and equal to its own site key (test/categories.test.ts checks this).
export const BUILTIN_SITES: Record<Category, readonly string[]> = {
  financial: [
    "paypal.com",
    "venmo.com",
    "cash.app",
    "wise.com",
    "revolut.com",
    "stripe.com",
    "klarna.com",
    "affirm.com",
    "chase.com",
    "bankofamerica.com",
    "wellsfargo.com",
    "citi.com",
    "capitalone.com",
    "usbank.com",
    "pnc.com",
    "ally.com",
    "sofi.com",
    "americanexpress.com",
    "discover.com",
    "schwab.com",
    "fidelity.com",
    "vanguard.com",
    "etrade.com",
    "robinhood.com",
    "interactivebrokers.com",
    "coinbase.com",
    "binance.com",
    "kraken.com",
    "hsbc.com",
    "barclays.co.uk",
    "lloydsbank.com",
    "natwest.com",
    "monzo.com",
    "santander.com",
    "ing.com",
    "n26.com",
    "deutsche-bank.de",
    "ubs.com",
    "td.com",
    "rbcroyalbank.com",
    "commbank.com.au",
    "westpac.com.au",
  ],
  adult: [
    "pornhub.com",
    "xvideos.com",
    "xnxx.com",
    "xhamster.com",
    "redtube.com",
    "youporn.com",
    "spankbang.com",
    "eporner.com",
    "tube8.com",
    "brazzers.com",
    "onlyfans.com",
    "chaturbate.com",
    "stripchat.com",
    "bongacams.com",
    "livejasmin.com",
  ],
  piracy: [
    "thepiratebay.org",
    "1337x.to",
    "yts.mx",
    "eztv.re",
    "torrentgalaxy.to",
    "nyaa.si",
    "rutracker.org",
    "fitgirl-repacks.site",
    "libgen.is",
    "sci-hub.se",
  ],
};

// A category with the source of what put the page in it: builtin for a built-in entry, and the
// source of the `category_sites` item for a site of a policy file (A24).
export interface CategoryMatch {
  category: Category;
  source: ErrorSource;
}

// An entry with the host name and the port of its site, parsed once.
interface Entry extends CategoryMatch {
  site: string;
  name: string;
  port: string;
}

function entryOf(category: Category, site: string, source: ErrorSource): Entry {
  return { category, site, source, ...hostParts(site) };
}

const BUILTIN_ENTRIES: readonly Entry[] = CATEGORIES.flatMap((category) =>
  BUILTIN_SITES[category].map((site) => entryOf(category, site, "builtin")),
);
// The entries of a `category_sites` union, once for each union: listsUnion keeps its lists
// until a list changes, and each act on a tab reads them.
const entryCache = new WeakMap<ClientLists["category_sites"], Entry[]>();

function entries(): Entry[] {
  const sites = listsUnion().category_sites;
  let found = entryCache.get(sites);
  if (found === undefined) {
    found = [...BUILTIN_ENTRIES, ...sites.map(({ category, site, source }) => entryOf(category, site, source))];
    entryCache.set(sites, found);
  }
  return found;
}

// The categories of a page, in the order of CATEGORIES, each with the highest source of the
// entries that hold the page. An entry holds a page when it equals the site key of the URL, or
// when its host is the host of the URL or the host ends with a dot and the entry host, with an
// equal port when the entry has one (A14; the host rule of blockOf, lists.ts). The site of a
// list is in the one form of lists.ts (R4). A URL that is not http or https is in none.
export function categoryOf(url: string): CategoryMatch[] {
  const form = urlForm(url);
  if (form === null) return [];
  const key = siteKey(url);
  const matched = entries().filter((entry) => entry.site === key || holdsHost(form, entry));
  return CATEGORIES.flatMap((category) => {
    const source = highestSource(matched.filter((entry) => entry.category === category).map((entry) => entry.source));
    return source === null ? [] : [{ category, source }];
  });
}

// The highest source of the block items of a category, or null when no live client blocks it.
function blockSource(id: Category): ErrorSource | null {
  return highestSource(listsUnion().block_categories.flatMap(({ category, source }) => (category === id ? [source] : [])));
}

// The four states of A32. A block wins over an allow (A14), and the organization wins the name.
function stateIn(id: Category, allow: readonly Category[]): CategoryStateValue {
  const blocked = blockSource(id);
  if (blocked !== null) return blocked === "organization" ? "blocked_organization" : "blocked_user";
  return allow.includes(id) ? "allowed" : "ask";
}

// The setting `category_allow`, on the store chain: a change that returns its input is a read.
async function allowList(): Promise<CategoryAllow> {
  return (await changeLocal(STORAGE_KEYS.categoryAllow, (stored) => stored)) ?? [];
}

export async function categoryState(id: Category): Promise<CategoryStateValue> {
  return stateIn(id, await allowList());
}

// The category of the mode ask_each of a page, or null: of the categories of the page that are
// not allowed, the one with the highest source, then the first in the order of CATEGORIES. A
// page in no category reads no storage.
export async function categoryMode(url: string): Promise<{ reason: Category; source: ErrorSource } | null> {
  const matches = categoryOf(url);
  if (matches.length === 0) return null;
  const allow = await allowList();
  const asking = matches.filter(({ category }) => stateIn(category, allow) !== "allowed");
  const top = highestSource(asking.map(({ source }) => source));
  const picked = asking.find(({ source }) => source === top);
  return picked === undefined ? null : { reason: picked.category, source: picked.source };
}

// One block item for each site of each blocked category, the built-in sites and the sites of
// the lists, with the highest source of the block items of the category (#253,
// setCategoryBlocks).
function blockItems(): { host: string; source: ListSource }[] {
  return CATEGORIES.flatMap((category) => {
    const source = blockSource(category);
    if (source === null || source === "builtin") return [];
    return entries().flatMap((entry) => (entry.category === category ? [{ host: entry.site, source }] : []));
  });
}

// The writes of category_state and category_allow take turns on one chain, so a state never
// comes from an older setting than the one before it.
const chains = new Map<string, Promise<unknown>>();

function inOrder<T>(step: () => Promise<T>): Promise<T> {
  return onChain(chains, "categories", step);
}

// category_state for the panel: the three ids, each with one of the four values of A32, and no
// other value. A step with no change writes nothing. `allow` is the setting when the caller has
// just written it.
async function writeState(allow?: CategoryAllow): Promise<void> {
  const ids = allow ?? (await allowList());
  const next = Object.fromEntries(CATEGORIES.map((id) => [id, stateIn(id, ids)])) as CategoryState;
  await changeSession(STORAGE_KEYS.categoryState, (stored) => (JSON.stringify(stored) === JSON.stringify(next) ? stored : next));
}

// The worker start, and the hook of onListsChange (a hello, a client_gone, a teardown): the
// block entries of the blocked categories, then category_state.
export function refreshCategories(): Promise<void> {
  setCategoryBlocks(blockItems());
  return inOrder(() => writeState());
}

// The page messages of the block "Categories": Allow adds the id to category_allow, and Ask
// again removes it. They are not on the wire, so the schema has no form for them.
export interface CategoryMessage {
  type: "category_allow" | "category_ask";
  category: Category;
}

function isCategoryMessage(message: unknown): message is CategoryMessage {
  const { type, category } = (message ?? {}) as Partial<Record<keyof CategoryMessage, unknown>>;
  return (type === "category_allow" || type === "category_ask") && CATEGORIES.includes(category as Category);
}

// The onMessage handler of the block "Categories". A message with another form changes
// nothing, and so does a message for a blocked category, because a block wins over an allow
// (D70, A14). The worker writes, because a page writes no storage. It returns nothing, because a
// sendMessage waits on a listener that returns true.
export function handleCategoryMessage(message: unknown): void {
  if (!isCategoryMessage(message)) return;
  const { type, category } = message;
  inOrder(async () => {
    if (blockSource(category) !== null) return;
    const allow = await changeLocal(STORAGE_KEYS.categoryAllow, (stored) => {
      const ids = stored ?? [];
      if (type === "category_allow") return ids.includes(category) ? stored : [...ids, category];
      if (!ids.includes(category)) return stored;
      const left = ids.filter((id) => id !== category);
      return left.length === 0 ? undefined : left;
    });
    await writeState(allow ?? []);
  }).catch(console.error);
}
