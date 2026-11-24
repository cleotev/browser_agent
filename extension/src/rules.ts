// The protected rules of a target (spec 17.4, Protected actions, items 1, 3, 5 to 8, and 13;
// plan D27, D28, D30 to D32, D36, R4): pattern, sticky, r_form, r_url, and target_path, each
// with its source. matchRules makes no Chrome call: it reads what target.ts gives, the sticky
// ids of the tab, and the unions of the hello lists of lists.ts (the one form, R4). keepSticky
// writes the sticky ids at each stored tree, and declinedKey is the one form of a declined
// target (#256 reads declined_targets with it).

import type { ClientLists } from "./lists.js";
import { decoded, listsUnion, withoutEndDot } from "./lists.js";
import type { ErrorSource, PromptRule } from "./proto.js";
import { PROMPT_RULES } from "./proto.js";
import type { NodeKey } from "./store.js";
import { addSticky } from "./tab_safety.js";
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
export const BUILTIN_NAMES: readonly string[] = [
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
export const BUILTIN_AUTOCOMPLETE: readonly string[] = ["new-password", "cc-number", "cc-csc"]; // D30
export const BUILTIN_PATHS: readonly string[] = ["signup", "register", "checkout", "cart"]; // D31

// organization, then user, then builtin (D27).
const RANK: Record<ErrorSource, number> = { organization: 3, user: 2, builtin: 1 };

// The words of a text, in lower case: each run of letters, marks, and digits. So a whole-word match of a
// name ignores case, white space, and the marks around a word: "BUY NOW!" holds "buy now", "Pay
// $10" holds "pay", and "Payment" and "Paypal" do not hold "pay".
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

// The highest source of the entries that match, or null.
function best<T>(entries: readonly T[], matches: (entry: T) => boolean, sourceOf: (entry: T) => ErrorSource): ErrorSource | null {
  let found: ErrorSource | null = null;
  for (const entry of entries) {
    if (!matches(entry)) continue;
    const source = sourceOf(entry);
    if (found === null || RANK[source] > RANK[found]) found = source;
  }
  return found;
}

function builtin<T extends string>(values: readonly T[]): { value: T; source: ErrorSource }[] {
  return values.map((value) => ({ value, source: "builtin" }));
}

// The patterns of the rule `pattern` as words: D28 and the list `names`.
interface Pattern {
  words: string[];
  source: ErrorSource;
}

const BUILTIN_PATTERNS: readonly Pattern[] = BUILTIN_NAMES.map((name) => ({ words: wordsOf(name), source: "builtin" }));

function patternsOf(names: RuleLists["names"]): Pattern[] {
  return [...BUILTIN_PATTERNS, ...names.map(({ text, source }) => ({ words: wordsOf(text), source }))];
}

// The rule `pattern` on a name: the source of the best pattern whose words are a run of the
// words of the name, or null.
function patternSource(name: string, patterns: readonly Pattern[]): ErrorSource | null {
  const words = wordsOf(name);
  if (words.length === 0) return null;
  return best(patterns, (pattern) => holds(words, pattern.words), ({ source }) => source);
}

export function nameSource(name: string, names: RuleLists["names"]): ErrorSource | null {
  return patternSource(name, patternsOf(names));
}

// The segments of the path of a URL, decoded as the block match decodes a path, in lower case.
// A URL that does not parse has none.
function segmentsOf(url: string | undefined): string[] {
  if (url === undefined) return [];
  try {
    return decoded(new URL(url).pathname).toLowerCase().split("/");
  } catch {
    return [];
  }
}

// R-url on the URLs of one rule: the source of the best segment of D31 or of the list `paths`
// that is a whole segment of one of them, or null.
function pathSource(urls: (string | undefined)[], paths: RuleLists["paths"]): ErrorSource | null {
  const segments = new Set(urls.flatMap(segmentsOf));
  const entries = [...builtin(BUILTIN_PATHS), ...paths.map(({ segment, source }) => ({ value: segment, source }))];
  return best(entries, ({ value }) => segments.has(value.toLowerCase()), ({ source }) => source);
}

// R-form: a submit control of a form with a field whose `autocomplete` has a token of D30 or of
// the list `autocomplete`.
function formSource({ form }: TargetInfo, values: RuleLists["autocomplete"]): ErrorSource | null {
  if (form === undefined || !form.submit) return null;
  const tokens = new Set(form.autocomplete);
  const entries = [...builtin(BUILTIN_AUTOCOMPLETE), ...values];
  return best(entries, ({ value }) => tokens.has(value.toLowerCase()), ({ source }) => source);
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

function sameKey(a: NodeKey, b: NodeKey): boolean {
  return a.node === b.node && a.frame === b.frame;
}

// The URL that a click on the target goes to: the `href` of its link, else the `action` of its
// form when it is a submit control. The view of the prompt and the declined target read it.
export function targetUrl({ href, form }: TargetInfo): string | undefined {
  return href ?? (form?.submit === true ? form.action : undefined);
}

// The rules that match a target, one entry for each rule with the highest source of its
// entries, in the order of PROMPT_RULES. `pattern` and `sticky` read the target and its named
// parent (D35). `sticky` is the sticky ids of the tab. Each stored
// tree puts a node whose name matches in the set, so the rule `sticky` counts only for a name
// that no longer matches: it is the rule of a renamed node, and a "Buy now" of the last read
// asks with `pattern` alone. It has the source builtin, because the set keeps no source. A
// target path is the `href`, and the form `action` of a submit control, so a click on a field
// of a checkout form does not ask for that address (it asks for the page address by r_url when
// the page is there).
export function matchRules(info: TargetInfo, sticky: readonly NodeKey[], lists: RuleLists): RuleMatch[] {
  const patterns = patternsOf(lists.names);
  const sources = namesOf(info).flatMap((name) => patternSource(name, patterns) ?? []);
  const pattern = best(sources, () => true, (source) => source);
  const keys = [info.node, ...(info.parent === undefined ? [] : [info.parent.node])];
  const stuck = sticky.some((key) => keys.some((own) => sameKey(key, own)));
  const found: [PromptRule, ErrorSource | null][] = [
    ["pattern", pattern],
    ["sticky", pattern === null && stuck ? "builtin" : null],
    ["r_form", formSource(info, lists.autocomplete)],
    ["r_url", pathSource([info.frameUrl], lists.paths)],
    ["target_path", pathSource([info.href, info.form?.submit === true ? info.form.action : undefined], lists.paths)],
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
  return best(matches, () => true, ({ source }) => source) ?? "builtin";
}

// The key of a declined target (D33): the scheme, the host, the port, and the path of the URL,
// with no query and no fragment. The host and the path have the form of the block match of
// lists.ts: the host of the URL parser with one dot at its end dropped, and the path with its
// escapes decoded, in its case. null for a URL that does not parse or is not http or https.
export function declinedKey(url: string): string | null {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
  const host = withoutEndDot(parsed.hostname);
  const port = parsed.port === "" ? "" : `:${parsed.port}`;
  return `${parsed.protocol}//${host}${port}${decoded(parsed.pathname)}`;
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
