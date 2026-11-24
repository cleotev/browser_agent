// screenshot: a PNG of the visible part of a tab, at most `max_width` pixels wide
// (spec 17.3, Screenshots). Page.captureScreenshot needs no host permission, and the
// capture of chrome.tabs does, so that one is not used. That the capture works on a
// tab that is not in front is from general knowledge, and gate G1 runs it live.

import { withCall } from "../cdp.js";
import { landedPage } from "../checks/pipeline.js";
import type { ToolHandler } from "../dispatch.js";
import { RETRY_FIX, ToolError } from "../dispatch.js";
import { checkShot } from "../secrets.js";
import { keepShot, stateOf, topLoaderId } from "../tab_state.js";

const DEFAULT_MAX_WIDTH = 1280;

// `cssVisualViewport` is in CSS pixels, and the deprecated `visualViewport` is in
// device pixels (the CDP docs, not tested live).
interface LayoutMetrics {
  cssVisualViewport?: { pageX?: unknown; pageY?: unknown; clientWidth?: unknown; clientHeight?: unknown };
  visualViewport?: { clientWidth?: unknown };
}

interface Viewport {
  x: number;
  y: number;
  width: number;
  height: number;
  dpr: number;
}

const isNumber = (value: unknown): value is number => typeof value === "number" && Number.isFinite(value);
const isSize = (value: unknown): value is number => isNumber(value) && value > 0;

// The message is fixed, as for every cdp_error (spec 17.1, MCP result).
function noAnswer(what: string): ToolError {
  return new ToolError({
    code: "cdp_error",
    message: `Chrome gave no ${what} for the screenshot.`,
    fix: RETRY_FIX,
    source: "builtin",
  });
}

// A size of 0 would divide by 0, so it ends the call before the capture.
function viewportOf({ cssVisualViewport: css = {}, visualViewport }: LayoutMetrics): Viewport {
  const { pageX, pageY, clientWidth, clientHeight } = css;
  const deviceWidth = visualViewport?.clientWidth;
  if (!isNumber(pageX) || !isNumber(pageY) || !isSize(clientWidth) || !isSize(clientHeight) || !isSize(deviceWidth)) {
    throw noAnswer("viewport size");
  }
  return { x: pageX, y: pageY, width: clientWidth, height: clientHeight, dpr: deviceWidth / clientWidth };
}

// Chrome makes the image round(clip size × dpr × clip scale) pixels (review notes F3,
// from the Chromium 157 source), so the clip scale s / dpr gives the CSS size times s.
// The daemon checks the range of `max_width`. While a mask of the tab holds, the call returns
// secret_visible before withCall, so no command goes out and nothing attaches (spec 17.4,
// Secrets, items 10 and 12).
export const screenshot: ToolHandler = async (call) => {
  await checkShot(call.args.tab_id as number);
  return capture(call);
};

const capture: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const maxWidth = (call.args.max_width as number | undefined) ?? DEFAULT_MAX_WIDTH;
    // Before the first command: a navigation during the call stamps the shot with the
    // old document, and the new document then has no shot (D42).
    const linked = stateOf(tabId);
    const loaderId = topLoaderId(tabId);
    const view = viewportOf(await session.send<LayoutMetrics>(tabId, "Page.getLayoutMetrics"));
    // With no link before, this call made the link, and its new state has no loader id yet.
    const link = linked ?? stateOf(tabId);
    const scale = Math.min(1, maxWidth / view.width);
    const { data } = await session.send<{ data?: unknown }>(tabId, "Page.captureScreenshot", {
      format: "png",
      fromSurface: true,
      clip: { x: view.x, y: view.y, width: view.width, height: view.height, scale: scale / view.dpr },
    });
    if (typeof data !== "string" || data === "") throw noAnswer("image");
    const width = Math.round(view.width * scale);
    const height = Math.round(view.height * scale);
    const page = await landedPage(call, tabId);
    keepShot(tabId, link, { scale, width, height, loaderId });
    return { tab_id: tabId, page, result: { width, height, data } };
  });
