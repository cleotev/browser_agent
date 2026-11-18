// navigate: go to a url, back, or forward in an agent tab. `chrome.tabs.onUpdated`
// gives the load status. Page is on from the attach for the dialog and frame events
// (spec 17.3, CDP), and navigate reads no Page event. The url of a link of a local test
// page is a click on that link (link_click, spec 18, item 9.2), and the load goes
// direct in the same call when the click does not get there.

import { type CdpSession, withCall } from "../cdp.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { dialogOpenError, ToolError } from "../dispatch.js";
import { clickAt } from "../input.js";
import { loadAfter, waitForLoad } from "../load_wait.js";
import { type DomNode, aimRef, attributeOf, describe } from "../locate.js";
import { goTo, type Link, linkTo, type Method, sameUrl } from "../nav_method.js";
import { newTabOf } from "../new_tab.js";
import { loadedPage, readTab } from "../tab_read.js";
import { runSteps } from "./act.js";

const SETTLE_MS = 5_000;

// The codes of a click that did not go out: a cover at the center of the link, a link
// with no box or out of view after the scroll, and a link that left the page (spec
// 17.3, Click, items 2 and 5, and Refs, item 2). The aim of the click gives them, before
// any input.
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

// The reply can carry errorText.
async function load(session: CdpSession, tabId: number, target: string): Promise<Method> {
  try {
    return await loadAfter(tabId, () => goTo(session, tabId, target));
  } catch (thrown) {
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

// The value of `work`, or undefined for a click that did not go out.
async function unlessMissed<T>(work: Promise<T>): Promise<T | undefined> {
  try {
    return await work;
  } catch (thrown) {
    if (thrown instanceof Missed) return undefined;
    throw thrown;
  }
}

// The link_click path (spec 18, item 9.2, and 17.3, Order in the extension, and its
// record of #137). The target check sends no input. Then focus emulation, the click
// steps of #131 (the box, the scroll, the hit test, the path, the press, and the
// release), and the quiet wait. True when the tab then shows the target, after its
// load, so `status` stays complete. False sends the call on to direct: a target that
// loads elsewhere, a click that did not go out, a tab that the click opened (spec 17.3,
// New tabs), or another URL after the wait. A dialog ends the call with dialog_open
// (spec 17.3, Dialogs, item 8), and nothing loads after it.
async function clickLink(session: CdpSession, call: ToolCall, link: Link, target: string): Promise<boolean> {
  const tabId = call.args.tab_id as number;
  const described = await unlessMissed(describe(session, tabId, link.node).catch(missedClick));
  if (described === undefined || !staysInTab(described)) return false;
  const raced = await unlessMissed(
    runSteps(session, call, async () => {
      const { at } = await aimRef(session, tabId, link.ref, link.node).catch(missedClick);
      await clickAt(session, tabId, at);
    }),
  );
  if (raced === undefined) return false;
  const dialog = "dialog" in raced ? raced.dialog : raced.value.quiet.dialog;
  if (dialog !== undefined) throw await dialogOpenError(call, tabId, dialog);
  if ((await newTabOf(call)) !== null) return false;
  const tab = await readTab(tabId);
  if (!sameUrl(tab.pendingUrl || tab.url, target)) return false;
  await waitForLoad(tabId);
  return true;
}

export const navigate: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const target = call.args.url as string;
    const link = await linkTo(tabId, target);
    const clicked = link !== undefined && (await clickLink(session, call, link, target));
    const method = clicked ? "link_click" : await load(session, tabId, target);
    const page = await loadedPage(call.client, tabId, method === "direct" ? target : undefined);
    return { tab_id: tabId, page, result: { status: "complete", method } };
  });
