// The second layer of the block lists (spec 17.4, Policy files and block lists, item 9 (2);
// plan D45): declarativeNetRequest session rules that block each main_frame request of an
// agent tab to a blocked site, also one that no call names (a redirect, a script, a form
// submit, a link). The rules need no host permission. A blocked load gives site_blocked to the
// open call. The forms come from the J5 record of #244 (Chrome 158.0.8127.37) and from #284.
//
// - An entry with a host only goes into one rule with `requestDomains`: it holds the
//   subdomains, each port, and the host with a dot at its end (J5: only requestDomains stopped
//   `localhost.`).
// - An entry with a port or a path gets a `urlFilter` rule `||host[:port]/path` (the J5 forms)
//   and a second one for the host with a dot at its end, `||host.[:port]/path` (#284; not
//   tested live). An IP address has no form with a dot. An entry with a path and no port gets
//   the same two with `:*` for any port too, so a host on another port does not pass.
// - A rule with a path has `isUrlFilterCaseSensitive: true`: urlFilter ignores case by default
//   (J5), and blockOf compares the path with its case (ruling R4). So the rule and blockOf
//   agree, and a blocked load is one that blockOf names.

import { blockedError } from "./checks/block.js";
import { endForBlock, ToolError } from "./dispatch.js";
import { type BlockItem, blockEntries, hostParts } from "./lists.js";
import { STORAGE_KEYS, getTabSets } from "./store.js";
import { readTab } from "./tab_read.js";

type Rule = chrome.declarativeNetRequest.Rule;
type Condition = chrome.declarativeNetRequest.RuleCondition;

// The error of a load that a rule stopped (J5): webNavigation.onErrorOccurred of the top frame
// names the agent tab and the blocked URL with this error.
export const BLOCKED_BY_CLIENT = "net::ERR_BLOCKED_BY_CLIENT";

// The URL parser writes each IPv4 form in this form, and an IPv6 host has its brackets.
const IPV4 = /^\d+\.\d+\.\d+\.\d+$/;
const UNRESERVED = /^[A-Za-z0-9._~-]$/;
// The characters that a rule path keeps as they are. `*`, `^`, and `|` have a meaning in a
// urlFilter, and Chrome can write each other character of a path as an escape.
const SAFE = /^[A-Za-z0-9._~!$&'()+,;=:@/-]$/;
const HEX = /^[0-9A-Fa-f]{2}$/;

// The path of a urlFilter, in the form of a request URL of Chrome: the URL parser writes a few
// characters as escapes and resolves the dot segments, then an escape of an unreserved
// character is decoded and the hex of each other escape is upper case (from general knowledge
// of the Chromium URL canonicalizer, not tested live). The path ends before the first character
// that is not SAFE, so a filter holds no pattern character. A shorter prefix blocks more of the
// host, never less.
export function rulePath(path: string): string {
  const parsed = new URL(`http://h${path}`).pathname;
  let out = "";
  for (let i = 0; i < parsed.length; ) {
    const hex = parsed.slice(i + 1, i + 3);
    if (parsed[i] === "%" && HEX.test(hex)) {
      const char = String.fromCharCode(parseInt(hex, 16));
      out += UNRESERVED.test(char) ? char : `%${hex.toUpperCase()}`;
      i += 3;
    } else if (SAFE.test(parsed[i])) {
      out += parsed[i];
      i += 1;
    } else {
      break;
    }
  }
  return out;
}

// The urlFilter conditions of an entry with a port or a path.
function filtersOf(name: string, port: string, path: string | undefined): Condition[] {
  const names = name.startsWith("[") || IPV4.test(name) ? [name] : [name, `${name}.`];
  const ports = port !== "" ? [`:${port}`] : path === undefined ? [""] : ["", ":*"];
  const tail = path === undefined ? "/" : rulePath(path);
  const sensitive = path === undefined ? {} : { isUrlFilterCaseSensitive: true };
  return names.flatMap((host) => ports.map((on) => ({ urlFilter: `||${host}${on}${tail}`, ...sensitive })));
}

// The rules of the entries for the agent tab ids, with the ids 1 to n. With no tab, or no
// entry, there is no rule. Chrome takes at most MAX_NUMBER_OF_SESSION_RULES session rules, and
// a call over it changes nothing, so the rules past the limit go, and the call logs it.
export function rulesOf(entries: readonly BlockItem[], tabIds: readonly number[]): Rule[] {
  if (tabIds.length === 0) return [];
  const domains = new Set<string>();
  const filters = new Map<string, Condition>();
  for (const { host, path } of entries) {
    const { name, port } = hostParts(host);
    if (port === "" && path === undefined) domains.add(name);
    else for (const filter of filtersOf(name, port, path)) filters.set(JSON.stringify(filter), filter);
  }
  const conditions: Condition[] = [
    ...(domains.size === 0 ? [] : [{ requestDomains: [...domains] }]),
    ...filters.values(),
  ];
  return conditions.map((condition, index) => ({
    id: index + 1,
    priority: 1,
    action: { type: "block" },
    condition: { ...condition, resourceTypes: ["main_frame"], tabIds: [...tabIds] },
  }));
}

function limited(rules: Rule[]): Rule[] {
  const limit = chrome.declarativeNetRequest.MAX_NUMBER_OF_SESSION_RULES;
  if (rules.length <= limit) return rules;
  console.error(`the block lists give ${rules.length} session rules, and Chrome takes ${limit}`);
  return rules.slice(0, limit);
}

// One write: the agent tab ids of each set, the entries, and the old rules are read in it, and
// one updateSessionRules removes each old rule and adds the new ones. Chrome changes all rules
// or none, so a failed call is logged, and the next rebuild writes each entry again.
async function writeRules(): Promise<void> {
  try {
    const sets = await getTabSets();
    const tabIds = [...new Set(Object.values(sets).flat())].sort((a, b) => a - b);
    const rules = limited(rulesOf(blockEntries(), tabIds));
    const old = await chrome.declarativeNetRequest.getSessionRules();
    if (old.length === 0 && rules.length === 0) return;
    await chrome.declarativeNetRequest.updateSessionRules({ removeRuleIds: old.map(({ id }) => id), addRules: rules });
  } catch (thrown) {
    console.error(thrown);
  }
}

// The rebuilds run on one chain, and a rebuild that has not started serves each caller that
// comes before it starts, because it reads the state when it starts. It never rejects.
let tail: Promise<void> = Promise.resolve();
let queued: Promise<void> | null = null;

// The rules again from the tab sets and the lists: at a change of tab_sets, at a change of the
// block entries, at each teardown (a worker start or a port loss: the read of the sets comes
// after their clear on the store chain, so the stale rules of a stopped worker go), and in
// tab_open before its load, so the rule holds the new tab before its first request.
export function syncRules(): Promise<void> {
  if (queued !== null) return queued;
  const run = tail.then(() => {
    queued = null;
    return writeRules();
  });
  queued = run;
  tail = run;
  return run;
}

// The part of the storage listener for the rules: a tab joins or leaves an agent set.
export function handleSetsChange(changes: Record<string, unknown>): void {
  if (STORAGE_KEYS.tabSets in changes) void syncRules();
}

// A load of the top frame that a rule stopped, with its URL on a block list, ends each open
// act, navigate, and wait_for of the tab with site_blocked and the source of the entry. With
// no open call, the next call on the tab meets the step `block` on the URL of the tab.
export function handleNavigationError(details: chrome.webNavigation.WebNavigationFramedErrorCallbackDetails): void {
  const { tabId, frameId, url, error } = details;
  if (frameId !== 0 || error !== BLOCKED_BY_CLIENT) return;
  const blocked = blockedError(url);
  if (blocked !== null) endForBlock(tabId, blocked);
}

// The block answer of tab_open after its load. tab_open has no tab id in the flight registry,
// and its tab is new, so the URL of the tab after the load is the URL of this load. A blocked
// load leaves the blocked URL on the tab (J5), so a redirect to a blocked site gives
// site_blocked, as does a page that loaded on a form that a rule did not stop.
export async function blockedLoad(tabId: number): Promise<void> {
  const blocked = blockedError((await readTab(tabId)).url);
  if (blocked !== null) throw new ToolError(blocked);
}
