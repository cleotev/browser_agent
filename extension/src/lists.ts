// The block lists and the other policy lists of the daemon hello (spec 17.4, Policy files and
// block lists; plan D41, D42, R4). The typed `lists` of each live client are in worker memory,
// by client, and in no storage key: a client_gone drops the lists of that client, and a
// teardown drops all of them, because each client is gone until its next hello. The extension
// uses the union of each list over the live clients, with the built-in block list beside it.
// block_rules.ts writes the session rules from blockEntries, the step `block` of the pipeline
// reads blockOf, and the rules of #255 and categories.ts (#262) read the unions.
//
// The one form of a host and of a path (ruling R4): each host goes through the URL parser,
// which gives the lower-case ASCII host (xn--) with a port that is not the default, and one dot
// at the end of the host name is dropped, the rule of siteKey (#251). The percent escapes of a
// path are decoded before a match. So another spelling of a listed site does not pass.

import { objectOf, runHook } from "./dispatch.js";
import type { Category, ErrorSource, ListSource, Lists } from "./proto.js";
import { CATEGORIES, LIST_SOURCES } from "./proto.js";

// An item of a block list in the one form. `host` is the host with its port, and `path` is the
// path prefix as the daemon sent it, with its case.
export interface BlockItem {
  host: string;
  path?: string;
  source: ErrorSource;
}

// The six lists of a client in the one form (plan 5.1). Each key is there, maybe empty.
export type ClientLists = Required<Lists>;

// The built-in block list of M2.2 (D42).
const BUILTIN_BLOCK: readonly BlockItem[] = [{ host: "passwords.google.com", source: "builtin" }];

// A match with more than one entry gives the highest source: organization, then user, then
// builtin (D27). The rules of #255 use the same order.
const RANK: Record<ErrorSource, number> = { organization: 3, user: 2, builtin: 1 };

// The highest of some sources, or null for none.
export function highestSource(sources: Iterable<ErrorSource>): ErrorSource | null {
  let found: ErrorSource | null = null;
  for (const source of sources) if (found === null || RANK[source] > RANK[found]) found = source;
  return found;
}

const byClient = new Map<string, ClientLists>();
let categoryBlocks: ClientLists["block"] = [];
const listHooks: (() => void | Promise<void>)[] = [];
const blockHooks: (() => void | Promise<void>)[] = [];

// The entries of blockOf in the form of a match, built again after each change.
interface Entry {
  name: string;
  port: string;
  prefix?: string; // The decoded path.
  source: ErrorSource;
}
let entries: Entry[] | null = null;
let unions: ClientLists | null = null; // listsUnion, built again after each change of a list.

function isText(value: unknown): value is string {
  return typeof value === "string" && value !== "";
}

function isSource(value: unknown): value is ListSource {
  return LIST_SOURCES.includes(value as ListSource);
}

function isCategory(value: unknown): value is Category {
  return CATEGORIES.includes(value as Category);
}

// One dot at the end of a host name goes, the rule of siteKey (#251).
function withoutEndDot(name: string): string {
  return name.endsWith(".") ? name.slice(0, -1) : name;
}

// The host name and the port of a host in the one form, as the URL parser gives them. The name
// of an IPv6 host keeps its brackets.
export function hostParts(host: string): { name: string; port: string } {
  const { hostname, port } = new URL(`http://${host}`);
  return { name: hostname, port };
}

// The one form of a host of a list (R4): the `host` of the URL parser, with one dot at the end
// of the name dropped, or null for a text that is not a host with an optional port. A text
// with a path, a query, a fragment, or a user name is null too, and so is a name with an empty
// label. So each host in the one form is ASCII, which a block rule of Chrome needs ("The
// entries must consist of only ascii characters"), and one bad entry cannot fail the whole
// rule update. A default port of http or https (80, 443) goes, as in a site key: a URL to a
// default port has no port, so `x:443` would block nothing on `https://x/`. The entry then
// holds each port of the host, which blocks more of the named host, never less.
export function hostForm(text: string): string | null {
  let parsed: URL;
  try {
    parsed = new URL(`http://${text}`);
  } catch {
    return null;
  }
  const { hostname, pathname, search, hash, username, password } = parsed;
  if (pathname !== "/" || search !== "" || hash !== "" || username !== "" || password !== "") return null;
  const name = withoutEndDot(hostname);
  if (name === "" || name.split(".").includes("")) return null;
  const port = parsed.port === "443" ? "" : parsed.port; // The parser drops 80 itself.
  return port === "" ? name : `${name}:${port}`;
}

// A block path as the daemon checks it (#248, spec 17.4, Policy files, item 5): it starts with
// "/" and has no space, no control character, no byte that is not ASCII, and no "*", "?", or
// "#". So a hello of another daemon build cannot put another path into a rule either.
function pathOk(path: string): boolean {
  return path.startsWith("/") && ![...path].some((c) => c <= " " || c >= "\x7f" || c === "*" || c === "?" || c === "#");
}

const ESCAPES = /(?:%[0-9A-Fa-f]{2})+/g;
const UTF8 = new TextDecoder(); // Not fatal: a byte that is not UTF-8 gives U+FFFD.

// The decoded form of a path for a match (R4). Each run of escapes decodes on its own as UTF-8,
// and a "%" with no two hex digits stays, so one bad escape cannot keep the rest of a path in
// its escaped form. The URL and the entry get the same form.
function decoded(path: string): string {
  return path.replace(ESCAPES, (run) => UTF8.decode(Uint8Array.from(run.slice(1).split("%"), (hex) => parseInt(hex, 16))));
}

type ListBlockItem = ClientLists["block"][number];

// A block item of the hello or of setCategoryBlocks in the one form, or null. Its source is
// `user` or `organization`: no built-in entry is on the wire.
function blockItem(value: unknown): ListBlockItem | null {
  const { host: text, path, source } = objectOf(value);
  if (!isSource(source) || typeof text !== "string") return null;
  const host = hostForm(text);
  if (host === null) return null;
  if (path === undefined) return { host, source };
  return typeof path === "string" && pathOk(path) ? { host, path, source } : null;
}

// Each item of a list that has the right form, the others left out, as a bad profile is
// (store.ts, profilesOf). A value that is not a list is no list.
function itemsOf<T>(value: unknown, item: (entry: unknown) => T | null): T[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((entry: unknown) => {
    const kept = item(entry);
    return kept === null ? [] : [kept];
  });
}

function textItem<K extends string>(key: K) {
  return (entry: unknown): ({ [P in K]: string } & { source: ListSource }) | null => {
    const { [key]: text, source } = objectOf(entry);
    if (!isSource(source) || !isText(text)) return null;
    return { [key]: text, source } as { [P in K]: string } & { source: ListSource };
  };
}

// The six lists of a hello in the one form. A `site` of `category_sites` is a host with an
// optional port, the form of a site key (`mybank.example`, `localhost:8765`), and it gets the
// parse of a host, so categories.ts (#262) can compare it with the site key of a page.
export function listsForm(value: unknown): ClientLists {
  const lists = objectOf(value);
  return {
    block: itemsOf(lists.block, blockItem),
    names: itemsOf(lists.names, textItem("text")),
    autocomplete: itemsOf(lists.autocomplete, textItem("value")),
    paths: itemsOf(lists.paths, textItem("segment")),
    block_categories: itemsOf(lists.block_categories, (entry) => {
      const { category, source } = objectOf(entry);
      return isSource(source) && isCategory(category) ? { category, source } : null;
    }),
    category_sites: itemsOf(lists.category_sites, (entry) => {
      const { category, site: text, source } = objectOf(entry);
      const site = typeof text === "string" ? hostForm(text) : null;
      return isSource(source) && isCategory(category) && site !== null ? { category, site, source } : null;
    }),
  };
}

function runHooks(hooks: readonly (() => void | Promise<void>)[]): void {
  for (const hook of hooks) runHook(hook, undefined);
}

// A change of the lists of a client: the match entries go, then the hooks of the lists and of
// the block entries run (refreshCategories of categories.ts builds its block entries in its hook).
function listsChanged(): void {
  entries = null;
  unions = null;
  runHooks(listHooks);
  runHooks(blockHooks);
}

// A hook that runs after a hello or a client_gone changed a list, and after a teardown dropped
// one (#262).
export function onListsChange(hook: () => void | Promise<void>): void {
  listHooks.push(hook);
}

// A hook that runs after the block entries changed: a change of the lists, or setCategoryBlocks.
// block_rules.ts writes the session rules again in it.
export function onBlocksChange(hook: () => void | Promise<void>): void {
  blockHooks.push(hook);
}

// The lists of a daemon hello, in the turn of the frame, so the first request of the client
// meets them. A hello with the lists that the client has changes nothing.
export function setClientLists(client: string, value: unknown): void {
  const lists = listsForm(value);
  const known = byClient.get(client);
  if (known !== undefined && JSON.stringify(known) === JSON.stringify(lists)) return;
  byClient.set(client, lists);
  listsChanged();
}

// client_gone: the lists of that client go.
export function dropClientLists(client: string): void {
  if (byClient.delete(client)) listsChanged();
}

// A teardown (a worker start or a port loss): each client is gone until its next hello.
export function dropAllLists(): void {
  if (byClient.size === 0) return;
  byClient.clear();
  listsChanged();
}

// Each item once, in the order of the clients.
function union<T>(lists: T[][]): T[] {
  const seen = new Set<string>();
  return lists.flat().filter((item) => {
    const key = JSON.stringify(item);
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
}

// The union of each list over the live clients (#255, #262), with no built-in item. It is kept
// until a list changes, because the rules of #255 read it at each click and each stored tree, so
// a caller must not change it.
export function listsUnion(): ClientLists {
  if (unions !== null) return unions;
  const all = [...byClient.values()];
  unions = {
    block: union(all.map((lists) => lists.block)),
    names: union(all.map((lists) => lists.names)),
    autocomplete: union(all.map((lists) => lists.autocomplete)),
    paths: union(all.map((lists) => lists.paths)),
    block_categories: union(all.map((lists) => lists.block_categories)),
    category_sites: union(all.map((lists) => lists.category_sites)),
  };
  return unions;
}

// The block entries that come from no hello (#262): one for each site of a blocked category,
// with the source of its block item. They replace the ones before, and blockOf and the rules
// use them with the others. They run no hook of onListsChange, because categories.ts sets them
// there.
export function setCategoryBlocks(items: readonly unknown[]): void {
  const next = itemsOf(items, blockItem);
  if (JSON.stringify(next) === JSON.stringify(categoryBlocks)) return;
  categoryBlocks = next;
  entries = null;
  runHooks(blockHooks);
}

// Each block entry: the built-in list, the union of the hello lists, and the category entries.
export function blockEntries(): BlockItem[] {
  return union<BlockItem>([[...BUILTIN_BLOCK], listsUnion().block, categoryBlocks]);
}

function matchEntries(): Entry[] {
  entries ??= blockEntries().map(({ host, path, source }) => ({
    ...hostParts(host),
    ...(path === undefined ? {} : { prefix: decoded(path) }),
    source,
  }));
  return entries;
}

// The one form of an http or https URL for a match (R4): the scheme, the host name of the URL
// parser with one dot at its end dropped, the port that is not the default, and the decoded path
// in its case. null for a URL that does not parse or has another scheme. blockOf and the
// declined targets of #255 (declinedKey of rules.ts) read it.
export function urlForm(url: string): { scheme: string; host: string; port: string; path: string } | null {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
  return { scheme: parsed.protocol, host: withoutEndDot(parsed.hostname), port: parsed.port, path: decoded(parsed.pathname) };
}

// The source of the block entry that matches the URL, or null (spec 17.4, Policy files and block
// lists, items 9 and 10). A URL with a scheme other than http or https gives null. An entry
// matches when the host of the URL is the entry host or ends with a dot and the entry host,
// when the port is equal if the entry has one, and when the decoded path starts with the
// decoded entry path if it has one. The path compare keeps the case. With several matches
// the source is organization, then user, then builtin.
export function blockOf(url: string): ErrorSource | null {
  const form = urlForm(url);
  if (form === null) return null;
  const { path } = form;
  const matched = matchEntries().filter((entry) => holdsHost(form, entry) && (entry.prefix === undefined || path.startsWith(entry.prefix)));
  return highestSource(matched.map(({ source }) => source));
}

// The host rule of an entry (blockOf, and the categories of #262, A14): the host of the URL is
// the entry host or ends with a dot and the entry host, and the port is equal when the entry has
// one. `form` is a urlForm, and the entry has the parts of hostParts.
export function holdsHost(form: { host: string; port: string }, entry: { name: string; port: string }): boolean {
  if (form.host !== entry.name && !form.host.endsWith(`.${entry.name}`)) return false;
  return entry.port === "" || form.port === entry.port;
}
