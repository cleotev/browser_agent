// The protected rules of a target (spec 17.4, Protected actions, items 1, 3, 5 to 8, 13, and
// 15; plan D27, D28, D30 to D33, D36, R4): pattern, sticky, r_form, r_url, target_path, and
// declined_target, each with its source. matchRules makes no Chrome call: it reads what
// target.ts gives, the sticky ids of the tab, the unions of the hello lists of lists.ts (the one
// form, R4), and the declined targets. keepSticky writes the sticky ids at each stored tree, and
// declinedKey is the one form of a declined target, by which the step of checks/protected.ts
// and declined_target read declined_targets (#256).

import type { ClientLists } from "./lists.js";
import { highestSource, listsUnion, urlForm } from "./lists.js";
import type { ErrorSource, PromptRule } from "./proto.js";
import { PROMPT_RULES } from "./proto.js";
import type { NodeKey } from "./store.js";
import { addSticky, sameKey } from "./tab_safety.js";
import type { TargetInfo } from "./target.js";
import { nodeKey } from "./target.js";
import type { RefTable } from "./tree.js";

// One rule that matched, with the source of its entry: a built-in entry has `builtin`, a list
// entry its own source.
export interface RuleMatch {
  rule: PromptRule;
  source: ErrorSource;
}

// The lists that the rules read: the unions of names, autocomplete values, and path segments.
export type RuleLists = Pick<ClientLists, "names" | "autocomplete" | "paths">;

// D28. The list lives in the extension.
const BUILTIN_NAMES: readonly string[] = [
  "buy",
  "buy now",
  "purchase",
  "complete purchase",
  "place order",
  "order now",
  "confirm order",
  "pay",
  "pay now",
  "checkout",
  "check out",
  "subscribe",
  "sign up",
  "signup",
  "create account",
  "register",
  "join now",
];
const BUILTIN_AUTOCOMPLETE: readonly string[] = ["new-password", "cc-number", "cc-csc"]; // D30
const BUILTIN_PATHS: readonly string[] = ["signup", "register", "checkout", "cart"]; // D31

// The words of a text, in lower case: each run of letters, marks, and digits. So a whole-word
// match of a name ignores case, white space, and the marks around a word: "BUY NOW!" holds "buy
// now", "Pay $10" holds "pay", and "Payment" and "Paypal" do not hold "pay".
function wordsOf(value: string): string[] {
  return value.toLowerCase().match(/[\p{L}\p{N}\p{M}]+/gu) ?? [];
}

// The words of `entry` are a run of the words of `name`.
function holds(name: string[], entry: string[]): boolean {
  if (entry.length === 0) return false;
  for (let start = 0; start + entry.length <= name.length; start++) {
    if (entry.every((word, offset) => name[start + offset] === word)) return true;
  }
  return false;
}

// An entry of a list with its source: a built-in entry has `builtin`.
interface Valued {
  value: string;
  source: ErrorSource;
}

function builtin(values: readonly string[]): Valued[] {
  return values.map((value) => ({ value, source: "builtin" }));
}

// The highest source of the entries that match, or null.
function best(entries: readonly Valued[], matches: (value: string) => boolean): ErrorSource | null {
  return highestSource(entries.filter(({ value }) => matches(value)).map(({ source }) => source));
}

// The patterns of the rule `pattern` as words: D28 and the list `names`.
interface Pattern {
  words: string[];
  source: ErrorSource;
}

const BUILTIN_PATTERNS: readonly Pattern[] = BUILTIN_NAMES.map((name) => ({ words: wordsOf(name), source: "builtin" }));

// The patterns of a `names` list, once for each list: listsUnion keeps its lists until a change,
// and the rules read them at each click and at each stored tree.
const patternCache = new WeakMap<RuleLists["names"], Pattern[]>();

function patternsOf(names: RuleLists["names"]): Pattern[] {
  let patterns = patternCache.get(names);
  if (patterns === undefined) {
    patterns = [...BUILTIN_PATTERNS, ...names.map(({ text, source }) => ({ words: wordsOf(text), source }))];
    patternCache.set(names, patterns);
  }
  return patterns;
}

// The rule `pattern` on a name: the source of the best pattern whose words are a run of the
// words of the name, or null.
function patternSource(name: string, patterns: readonly Pattern[]): ErrorSource | null {
  const words = wordsOf(name);
  if (words.length === 0) return null;
  return highestSource(patterns.filter((pattern) => holds(words, pattern.words)).map(({ source }) => source));
}

export function nameSource(name: string, names: RuleLists["names"]): ErrorSource | null {
  return patternSource(name, patternsOf(names));
}

// The segments of the path of a URL, decoded as the block match decodes a path, in lower case.
// A URL that is not http or https has none.
function segmentsOf(url: string): string[] {
  return urlForm(url)?.path.toLowerCase().split("/") ?? [];
}

// R-url on the URLs of one rule: the source of the best segment of D31 or of the list `paths`
// that is a whole segment of one of them, or null.
function pathSource(urls: readonly string[], paths: RuleLists["paths"]): ErrorSource | null {
  const segments = new Set(urls.flatMap(segmentsOf));
  const entries = [...builtin(BUILTIN_PATHS), ...paths.map(({ segment, source }) => ({ value: segment, source }))];
  return best(entries, (value) => segments.has(value.toLowerCase()));
}

// R-form: a submit control of a form with a field whose `autocomplete` has a token of D30 or of
// the list `autocomplete`.
function formSource({ form }: TargetInfo, values: RuleLists["autocomplete"]): ErrorSource | null {
  if (form === undefined || !form.submit) return null;
  const tokens = new Set(form.autocomplete);
  return best([...builtin(BUILTIN_AUTOCOMPLETE), ...values], (value) => tokens.has(value.toLowerCase()));
}

// The names that the rule `pattern` reads: the name of the target, and the name of its nearest
// named parent (D35).
function namesOf({ name, parent }: TargetInfo): string[] {
  return parent === undefined || parent.name === name ? [name] : [name, parent.name];
}

// The name of the prompt: the first name of the target that matches a pattern, else its name.
export function matchedName(info: TargetInfo, names: RuleLists["names"]): string {
  const patterns = patternsOf(names);
  return namesOf(info).find((name) => patternSource(name, patterns) !== null) ?? info.name;
}

// The URLs that a click on the target can go to: the `href` of its link, and the `action` of its
// form when it is a submit control. The block check, `target_path`, and `declined_target` read
// each one.
export function targetUrls({ href, form }: TargetInfo): string[] {
  return [...(href === undefined ? [] : [href]), ...(form?.submit === true ? [form.action] : [])];
}

// The first of them, which the view of the prompt and the declined target read.
export function targetUrl(info: TargetInfo): string | undefined {
  return targetUrls(info)[0];
}

// The rules that match a target, one entry for each rule with the highest source of its
// entries, in the order of PROMPT_RULES. `pattern` and `sticky` read the target and its named
// parent (D35). `sticky` is the sticky ids of the tab. Each stored tree puts a node whose name
// matches in the set, so the rule `sticky` counts only for a name that no longer matches: it is
// the rule of a renamed node, and a "Buy now" of the last read asks with `pattern` alone. It has
// the source builtin, because the set keeps no source. A target path is the `href`, and the form
// `action` of a submit control, so a click on a field of a checkout form does not ask for that
// address (it asks for the page address by r_url when the page is there). `declined` is the list
// declined_targets (D33): a target URL whose declined key is in it gives declined_target with
// the source builtin (#256).
export function matchRules(info: TargetInfo, sticky: readonly NodeKey[], lists: RuleLists, declined: readonly string[]): RuleMatch[] {
  const patterns = patternsOf(lists.names);
  const pattern = highestSource(namesOf(info).flatMap((name) => patternSource(name, patterns) ?? []));
  const keys = [info.node, ...(info.parent === undefined ? [] : [info.parent.node])];
  const stuck = sticky.some((key) => keys.some((own) => sameKey(key, own)));
  const urls = targetUrls(info);
  const found: [PromptRule, ErrorSource | null][] = [
    ["pattern", pattern],
    ["sticky", pattern === null && stuck ? "builtin" : null],
    ["r_form", formSource(info, lists.autocomplete)],
    ["r_url", pathSource([info.frameUrl], lists.paths)],
    ["target_path", pathSource(urls, lists.paths)],
    ["declined_target", urls.some((url) => isDeclined(url, declined)) ? "builtin" : null],
  ];
  return found.flatMap(([rule, source]) => (source === null ? [] : [{ rule, source }]));
}

// The rules of several matches once each, in the fixed order of PROMPT_RULES.
export function ruleOrder(matches: readonly RuleMatch[]): PromptRule[] {
  const rules = new Set(matches.map(({ rule }) => rule));
  return PROMPT_RULES.filter((rule) => rules.has(rule));
}

// The source of a prompt: the highest source of its matches (D27). An empty list is builtin.
export function topSource(matches: readonly RuleMatch[]): ErrorSource {
  return highestSource(matches.map(({ source }) => source)) ?? "builtin";
}

// The key of a declined target (D33): the scheme, the host, the port, and the path of the URL,
// with no query and no fragment. The host and the path have the form of the block match of
// lists.ts: the host of the URL parser with one dot at its end dropped, and the path with its
// escapes decoded, in its case. null for a URL that does not parse or is not http or https.
export function declinedKey(url: string): string | null {
  const form = urlForm(url);
  if (form === null) return null;
  const { scheme, host, port, path } = form;
  return `${scheme}//${host}${port === "" ? "" : `:${port}`}${path}`;
}

// The declined key of a URL is in the list declined_targets (#256).
function isDeclined(url: string, declined: readonly string[]): boolean {
  const key = declinedKey(url);
  return key !== null && declined.includes(key);
}

// The sticky ids of a stored tree (D32): each row whose name matches a pattern, by the frame id
// of its session and its backend node id, on the store chain of tab_safety.ts, so a check that
// follows reads them. A tree with no new id writes nothing.
export function keepSticky(tabId: number, table: RefTable): Promise<void> | void {
  const patterns = patternsOf(listsUnion().names);
  const keys = table.rows
    .filter(({ name }) => patternSource(name, patterns) !== null)
    .map(({ sessionId, backendNodeId }) => nodeKey(tabId, sessionId, backendNodeId));
  if (keys.length > 0) return addSticky(tabId, ...keys);
}
