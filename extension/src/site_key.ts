// The site key of a URL (spec 17.4, Site permission, item 3; D20, D56). The site
// permission (#252), the secret match (D49), and the categories (A14) all take it from
// here. Only the worker loads this module. The rules come from the snapshot of the
// public suffix list in psl_data.ts, with the private part, so a.github.io and
// b.github.io are two sites.

import { PSL_RULES } from "./psl_data.js";

interface RuleSet {
  exact: Set<string>;
  wildcard: Set<string>; // `*.x` is kept as `x`.
  exception: Set<string>; // `!x` is kept as `x`.
}

let rules: RuleSet | null = null;

// Built once, at the first call. The import of psl_data.ts is still parsed at each start
// of a worker that loads this module (a few ms).
function ruleSet(): RuleSet {
  if (rules !== null) return rules;
  const built: RuleSet = { exact: new Set(), wildcard: new Set(), exception: new Set() };
  for (const rule of PSL_RULES) {
    if (rule.startsWith("!")) built.exception.add(rule.slice(1));
    else if (rule.startsWith("*.")) built.wildcard.add(rule.slice(2));
    else built.exact.add(rule);
  }
  rules = built;
  return built;
}

// The registered domain of a host by the algorithm of the list: an exception rule wins,
// then the matching rule with the most labels, then the rule `*` (the last label). It
// gives null for a name that is itself a public suffix, for a name with one label, and
// for a name with an empty label. `host` is a hostname as the URL parser gives it
// (lower case, ASCII), with no dot at the end.
export function registrableDomain(host: string): string | null {
  const labels = host.split(".");
  if (labels.includes("")) return null;
  const { exact, wildcard, exception } = ruleSet();
  const names = labels.map((_, i) => labels.slice(i).join(".")); // The name from label i on.
  // An exception rule wins over any rule. The suffix is the rule without its first label.
  const excepted = names.find((name) => exception.has(name));
  if (excepted !== undefined) return excepted;
  const found = names.findIndex(
    (name, i) => exact.has(name) || (i + 1 < names.length && wildcard.has(names[i + 1])),
  );
  const suffix = found === -1 ? labels.length - 1 : found; // -1 is the rule `*`.
  return suffix === 0 ? null : names[suffix - 1];
}

export const IPV4 = /^\d+\.\d+\.\d+\.\d+$/; // The URL parser writes each IPv4 form in this form.

// null for a text that does not parse, for a scheme other than http and https, and for
// a host with an empty label. An IP address, a name with one label, and a name under
// .localhost give the host with a port that is not the default. Any other name gives
// its registered domain, or the name itself when it is a public suffix (github.io). The
// scheme never counts. The URL parser gives a lower-case host in ASCII (xn--), and one
// dot at the end is dropped.
export function siteKey(url: string): string | null {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
  const { hostname, port } = parsed;
  const name = hostname.endsWith(".") ? hostname.slice(0, -1) : hostname;
  if (name === "" || name.split(".").includes("")) return null;
  if (name.startsWith("[") || IPV4.test(name) || !name.includes(".") || name.endsWith(".localhost")) {
    return port === "" ? name : `${name}:${port}`;
  }
  return registrableDomain(name) ?? name;
}

// The site of a prompt: the site key of the URL. A page with no site key, as about:blank,
// gives its scheme, because each prompt but tab_add has a site (spec 17.4, Response with a
// prompt, item 3). The protected prompt (#255) and the download prompt (#260) take it.
export function promptSite(url: string): string {
  const site = siteKey(url);
  if (site !== null) return site;
  try {
    return new URL(url).protocol.slice(0, -1);
  } catch {
    return "unknown";
  }
}
