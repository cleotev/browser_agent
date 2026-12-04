// The CAPTCHA check (spec 6, item 11.1, and 17.4, Hand over and CAPTCHA, items 4 and 6 to 8;
// plan D60, D62, A11, A28; the J9 record of #244). It runs on the stored tree after an act
// with page_changed, after the quiet wait that ends the load of a navigate or of a tab_open
// with a url, and after the commit of each new full tree read of read_page, of find when it
// reads, and of wait_for with `until` text, ref, or idle (#468). The match is in
// captcha_match.ts: a match needs a sign of a challenge in a name of the tree. A vendor frame
// alone is no match: many normal pages have the hidden reCAPTCHA badge, and the badge is such
// a frame. The J9 record shows it: the badge page has a reCAPTCHA frame and the names
// "reCAPTCHA" and "This site is protected by reCAPTCHA.", and no sign. The check itself
// reads the frame map and the stored tree, so it sends no CDP command and no
// Page.getFrameTree (spec 18.1, the row CAPTCHA check). The tree reads are those before it
// (checkLoad here, the steps of an act, or the read of the read tool). On a match it starts
// a handover of kind `captcha` (handover.ts, #254), which sends captcha_detected. The widget
// reads of wait_for with `until: user_done` use the match too (widgetIn), and Done of a
// handover reads the stored tree of the current document with it (documentWidget, #468).

import { storedWidget } from "./captcha_match.js";
import type { CdpSession } from "./cdp.js";
import { isMarked } from "./dialog.js";
import type { ToolCall } from "./dispatch.js";
import { startHandover } from "./handover.js";
import { closingWait } from "./quiet.js";

// The check on the stored tree. The read handlers call it after their commit and before
// their response, so the response waits for the start of the handover (#468). A tab already
// in state `user` keeps its record and sends no second captcha_detected (handover.ts), so a
// read in state `user` starts nothing. A solved widget keeps its names, as the checked
// reCAPTCHA checkbox and the Turnstile frame title do. So after Done on a CAPTCHA handover,
// or on a hand_over whose stored tree showed a sign at Done (#468), the document starts no
// new one until the top frame navigates (`captcha_done` of tab_safety.ts, which the start of
// handover.ts reads), as for the injection alert after Clear (A12).
export async function checkCaptcha(tabId: number, client: string): Promise<void> {
  if (storedWidget(tabId)) await startHandover(tabId, client, "captcha");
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
