// navigate: go to a url, back, or forward in an agent tab. `chrome.tabs.onUpdated`
// gives the load status. Page is on from the attach for the dialog and frame events
// (spec 17.3, CDP), and navigate reads no Page event. The url of a link of a page whose
// site has a saved answer is a click on that link (link_click, spec 18, item 9.2; A17), and
// the load goes direct in the same call when the click does not get there.

import { checkCaptcha, checkLoad } from "../captcha.js";
import { type CdpSession, withCall } from "../cdp.js";
import { refuseLanded } from "../checks/block.js";
import { protectedStep } from "../checks/pipeline.js";
import { allowedDeclined } from "../checks/protected.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { dialogOpenError, ToolError } from "../dispatch.js";
import { DOWNLOAD_WAIT_MS, heldWithin, holdOf } from "../downloads.js";
import { clickAt } from "../input.js";
import { loadAfter, waitForLoad } from "../load_wait.js";
import { type DomNode, aimRef, attributeOf, describe } from "../locate.js";
import { ABORTED, goTo, type Link, LoadFailure, linkTo, type Method, sameUrl } from "../nav_method.js";
import { newTabOf } from "../new_tab.js";
import { runSteps } from "../quiet.js";
import { ownedTab, pageHeader, readTab } from "../tab_read.js";

const SETTLE_MS = 5_000;

// The codes of a click that did not go out: a cover at the center of the link, a link
// with no box or out of view after the scroll, and a link that left the page (spec
// 17.3, Click, items 2 and 5, and Refs, item 2). The target check and the aim give them,
// before any input.
const MISSED = new Set(["covered", "bad_args", "stale_ref"]);

// The `target` values that load in the tab of a link of the top document. HTML keywords
// ignore ASCII case, and an empty target is `_self`. `_blank` opens a new tab, and a
// name loads in the frame or the tab of that name: the name of the top frame is not
// known with these commands, so any name goes direct (spec 17.3, Guard, item 2).
const IN_TAB = new Set(["", "_self", "_parent", "_top"]);

function codeOf(thrown: unknown): string | undefined {
  return thrown instanceof ToolError ? thrown.error.code : undefined;
}

// With no `start`, the wait reads the status: a 204 on a settled tab ends at once, a
// complete that beat the reply ends at once, and an error page that still loads is
// waited for. Only a closed tab changes the answer. What an error page fires, and
// when, is unverified.
async function settle(tabId: number): Promise<void> {
  try {
    await waitForLoad(tabId, { limitMs: SETTLE_MS });
  } catch (thrown) {
    if (codeOf(thrown) === "unknown_tab") throw thrown;
  }
}

// The reply can carry errorText. A history move checks the URL of its entry first
// (nav_method.ts), so it can end with a prompt before it sends the move. A load that became a
// download replies with net::ERR_ABORTED, and its download comes after the reply (the J2
// record of #244), so the load waits for the hold of a download of the tab in this call for
// DOWNLOAD_WAIT_MS. A held download gives "download", with no settle wait. With none, the
// reply is a load that committed no document, as a 204, and gives navigate_failed (ruling R1;
// spec 17.4, Downloads, item 6).
async function load(session: CdpSession, call: ToolCall): Promise<Method | "download"> {
  const tabId = call.args.tab_id as number;
  try {
    return await loadAfter(tabId, () => goTo(session, call));
  } catch (thrown) {
    if (thrown instanceof LoadFailure && thrown.errorText === ABORTED && (await heldWithin(call, DOWNLOAD_WAIT_MS))) {
      return "download";
    }
    if (codeOf(thrown) === "navigate_failed") await settle(tabId);
    throw thrown;
  }
}

// A link whose click loads its url in the tab: a `target` of IN_TAB, and no `download`
// attribute, because that click saves the file and loads no page, so a fallback would
// save it twice.
function staysInTab(link: DomNode): boolean {
  return IN_TAB.has((attributeOf(link, "target") ?? "").toLowerCase()) && attributeOf(link, "download") === undefined;
}

// A click that did not go out. Only the target check and the aim throw it, so a code of
// MISSED after the press (the quiet wait) fails the call and loads nothing again.
class Missed extends Error {}

function missedClick(thrown: unknown): never {
  throw MISSED.has(codeOf(thrown) ?? "") ? new Missed() : thrown;
}

// A Missed click sends the call on to direct.
function directOnMissed(thrown: unknown): false {
  if (thrown instanceof Missed) return false;
  throw thrown;
}

// A link click that reached its target. `loaded` tells that the load wait ran after the
// quiet wait, so the stored tree can be of before the load.
interface Click {
  loaded: boolean;
}

// The link_click path (spec 18, item 9.2, and 17.3, Order in the extension, and its
// record of #137). The target check sends no input. Then focus emulation, the click
// steps of #131 with the protected check after the aim (spec 17.4, Protected actions), and
// the quiet wait. It gives a Click when the tab then shows the target, after its load, so
// `status` stays complete. False, or a Missed click, sends the call on to direct: a target
// that loads elsewhere, a click that did not go out, a tab that the click opened (spec 17.3,
// New tabs), or another URL after the wait. A dialog ends the call with dialog_open (spec
// 17.3, Dialogs, item 8), and nothing loads after it. A `protected` prompt or a site_blocked
// of the protected check ends the call too: it is not a Missed click, so nothing loads direct.
async function clickLink(session: CdpSession, call: ToolCall, link: Link, target: string): Promise<Click | false> {
  const tabId = call.args.tab_id as number;
  if (!staysInTab(await describe(session, tabId, link.node).catch(missedClick))) return false;
  const { quiet } = await runSteps(session, call, async () => {
    const { at } = await aimRef(session, tabId, link.ref, link.node).catch(missedClick);
    await protectedStep(session, call, [link.node]);
    await clickAt(session, tabId, at);
  });
  if (quiet.dialog !== undefined) throw await dialogOpenError(call, tabId, quiet.dialog);
  // A link that started a download of the tab got there: the tab stays on its page, and a
  // load direct would start the download again (spec 17.4, Downloads, item 6).
  if (await holdOf(call)) return { loaded: false };
  if ((await newTabOf(call)) !== null) return false;
  const tab = await readTab(tabId);
  if (!sameUrl(tab.pendingUrl || tab.url, target)) return false;
  const loaded = tab.status !== "complete";
  if (loaded) await waitForLoad(tabId);
  return { loaded };
}

// After the load, the tree of the page is the stored tree, and the CAPTCHA check runs on it
// (spec 17.4, Hand over and CAPTCHA, item 6; D62). direct and history end with the quiet
// wait of checkLoad. The quiet wait of a link_click stored the tree, and it runs again only
// when the load wait came after it. The header is of the tab read before the wait.
export const navigate: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const target = call.args.url as string;
    // A url that the person allowed as a declined target in the step `protected` loads direct,
    // so the call keeps one protected step: a click on a link of the page would be a second
    // protected action with its own rules (D17; spec 17.4, Protected actions, item 15 (7)).
    const link = allowedDeclined(call, target) ? undefined : await linkTo(tabId, target);
    const clicked = link !== undefined && (await clickLink(session, call, link, target).catch(directOnMissed));
    const method = clicked ? "link_click" : await load(session, call);
    // A load that ends on a blocked site, as after a redirect that no rule stopped, gives
    // site_blocked and no page (spec 17.4, Policy files and block lists, item 13 (5)), and
    // no tree read.
    const tab = await ownedTab(call.client, tabId);
    refuseLanded(call, tab.url);
    // A load that became a download left the tab on its page (J2), so the header is of the tab
    // as it is, and no tree read follows: the page did not change.
    if (method === "download") {
      return { tab_id: tabId, page: pageHeader(tab), result: { status: "complete", method: "direct" } };
    }
    if (clicked && !clicked.loaded) await checkCaptcha(tabId, call.client);
    else await checkLoad(session, call, tabId);
    const page = pageHeader(tab, method === "direct" ? target : undefined);
    return { tab_id: tabId, page, result: { status: "complete", method } };
  });
