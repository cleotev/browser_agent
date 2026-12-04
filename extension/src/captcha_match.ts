// The match of the CAPTCHA check (spec 17.4, Hand over and CAPTCHA, items 7, 8, and 14 (1)
// and (2); plan D62, A11, A28; the J9 record of #244): the frame URL patterns, the signs of a
// challenge, and the match on a read of a tab. It keeps no state, sends no CDP command, and
// starts nothing. captcha.ts starts a handover on a match, and handover.ts reads the stored
// tree with it at Done (#468), so the match is a module of its own that imports neither of
// them, and the two read it with no import cycle. #468 moved it from captcha.ts with no change
// of a rule.

import { text } from "./dispatch.js";
import { stateOf, topLoaderId } from "./tab_state.js";
import type { UnitTree } from "./tree.js";
import { tableOf } from "./tree.js";

// The frame URL patterns of D62: a host, and for reCAPTCHA a path. They decide no match
// (A28).
export const CAPTCHA_FRAMES = ["google.com/recaptcha/", "recaptcha.net/recaptcha/", "hcaptcha.com", "challenges.cloudflare.com"] as const;

// The signs of a challenge (A11). A name matches when it holds one, with no case. No sign:
// the name "reCAPTCHA" alone and the text "protected by reCAPTCHA", which the badge has, and
// the name "hCaptcha" alone, because the sign is the title of the widget.
export const CAPTCHA_SIGNS = [
  // The reCAPTCHA v2 checkbox (J9, verified).
  "I'm not a robot",
  // The title of the reCAPTCHA challenge frame (from general knowledge: J9 opened no
  // challenge).
  "recaptcha challenge",
  // In the Turnstile frame title "Widget containing a Cloudflare security challenge" (J9,
  // verified).
  "Cloudflare security challenge",
  // The titles of the two hCaptcha frames (from general knowledge: hCaptcha refuses loopback
  // hosts, so #244 read none, D66).
  "hCaptcha security challenge",
  "hCaptcha challenge",
  // The Turnstile checkbox "Verify you are human" (J9, verified), and a phrase.
  "verify you are human",
] as const;

const SIGNS = CAPTCHA_SIGNS.map((sign) => sign.toLowerCase());

const FRAME_PATTERNS = CAPTCHA_FRAMES.map((pattern) => {
  const slash = pattern.indexOf("/");
  return slash < 0 ? { host: pattern, path: "" } : { host: pattern.slice(0, slash), path: pattern.slice(slash) };
});

// A frame of a vendor: its host is the host of a pattern or ends with a dot and that host,
// and its path starts with the path of the pattern. A pattern in the query of another URL
// does not match, and a URL that does not parse matches none.
export function vendorFrame(url: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return false;
  }
  const { hostname, pathname } = parsed;
  return FRAME_PATTERNS.some(({ host, path }) => (hostname === host || hostname.endsWith(`.${host}`)) && pathname.startsWith(path));
}

// True when a name holds a sign. The frame URLs stay an input, and in M2.2 they decide no
// match (A28): the J9 record ties no sign to a vendor frame, and a sign matches with no
// frame, as the Turnstile title in the top document and the hand-written hCaptcha tree show.
export function captchaIn(frameUrls: Iterable<string>, names: Iterable<string>): boolean {
  for (const name of names) {
    const lower = name.toLowerCase();
    if (SIGNS.some((sign) => lower.includes(sign))) return true;
  }
  return false;
}

// The names of the nodes that are not ignored. A hidden node is ignored, and the J9 record
// read only the others, so a hidden frame of a badge page is no sign.
function* namesOf(units: readonly UnitTree[]): Generator<string> {
  for (const unit of units) {
    for (const node of unit.nodes) if (!node.ignored) yield text(node.name?.value);
  }
}

// The widget is in a read of the tab: its stored tree, or a read of wait_for, with the
// frame URLs of the frame map.
export function widgetIn(tabId: number, units: readonly UnitTree[]): boolean {
  const frameUrls = [...(stateOf(tabId)?.frames.values() ?? [])].map(({ url }) => url);
  return captchaIn(frameUrls, namesOf(units));
}

// The stored tree of the tab shows a sign: the match of checkCaptcha, with no start (#468).
// It sends no CDP command.
export function storedWidget(tabId: number): boolean {
  const table = tableOf(tabId);
  return table !== undefined && widgetIn(tabId, table.units);
}

// storedWidget, only for a stored tree of the top document that the tab shows now: its top
// unit (the first) has the loader id of that document. The stored tree stays through a
// top-frame commit, so a tree of an earlier document, as of a page that the person left
// during a hand_over, gives false, and its sign sets no flag on the new document (#468). The
// stored tree lives in the state of the debugger link, which each detach drops, so both ids
// are absent only when no top commit came on this link since the read: the same document.
export function documentWidget(tabId: number): boolean {
  const table = tableOf(tabId);
  return table !== undefined && table.units[0]?.loaderId === topLoaderId(tabId) && widgetIn(tabId, table.units);
}
