// The CAPTCHA check (spec 6, item 11.1, and 17.4, Hand over and CAPTCHA, items 4 and 6 to 8;
// plan D60, D62, A11, A28; the J9 record of #244). It runs on the stored tree after an act
// with page_changed, and after the quiet wait that ends the load of a navigate or of a
// tab_open with a url. A match needs a sign of a challenge in a name of the tree. A vendor
// frame alone is no match: many normal pages have the hidden reCAPTCHA badge, and the badge
// is such a frame. The J9 record shows it: the badge page has a reCAPTCHA frame and the
// names "reCAPTCHA" and "This site is protected by reCAPTCHA.", and no sign. The check itself
// reads the frame map and the stored tree, so it sends no CDP command and no
// Page.getFrameTree (spec 18.1, the row CAPTCHA check). The tree reads are those of the
// quiet wait before it (checkLoad here, or the steps of an act). On a match it starts a
// handover of kind `captcha` (handover.ts, #254), which sends captcha_detected. The widget
// reads of wait_for with `until: user_done` use widgetIn too.

import type { CdpSession } from "./cdp.js";
import { isMarked } from "./dialog.js";
import type { ToolCall } from "./dispatch.js";
import { text } from "./dispatch.js";
import { startHandover } from "./handover.js";
import { closingWait } from "./quiet.js";
import { stateOf } from "./tab_state.js";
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

// The check on the stored tree. A tab already in state `user` keeps its record and sends no
// second captcha_detected (handover.ts). A solved widget keeps its names, as the checked
// reCAPTCHA checkbox and the Turnstile frame title do. So after Done on a CAPTCHA handover,
// the document starts no new one until the top frame navigates (`captcha_done` of
// tab_safety.ts, which the start of handover.ts reads), as for the injection alert after
// Clear (A12).
export async function checkCaptcha(tabId: number, client: string): Promise<void> {
  const table = tableOf(tabId);
  if (table !== undefined && widgetIn(tabId, table.units)) await startHandover(tabId, client, "captcha");
}

// The end of the load of a navigate or of a tab_open with a url (spec 17.4, Hand over and
// CAPTCHA, item 6): the quiet wait with the quiet_ms of the call and no focus emulation,
// whose last read is the stored tree, then the check. A dialog, or the mark of a dialog that
// Chrome did not report (spec 17.3, Dialogs, items 7 and 9), ends it with no read, and then
// no check runs. The wait ends the call, so the result is decided at the end of its limit
// (closingWait; spec 17.4, Downloads, item 11).
export async function checkLoad(session: CdpSession, call: ToolCall, tabId: number): Promise<void> {
  if (isMarked(tabId)) return;
  const quiet = await closingWait(session, call, tabId);
  if (quiet.dialog === undefined) await checkCaptcha(tabId, call.client);
}
