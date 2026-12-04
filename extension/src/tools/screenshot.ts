// screenshot: a PNG of the visible part of a tab, at most `max_width` pixels wide
// (spec 17.3, Screenshots). Page.captureScreenshot needs no host permission, and the
// capture of chrome.tabs does, so that one is not used. That the capture works on a
// tab that is not in front is from general knowledge, and gate G1 runs it live. The frame of a
// recording (recording.ts) takes the same two commands through measureView and captureView, as
// a JPEG, and keeps no shot.

import type { CdpSession } from "../cdp.js";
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

export interface Viewport {
  x: number;
  y: number;
  width: number;
  height: number;
  dpr: number;
}

// The image format of a capture: the PNG of screenshot, or the JPEG of a frame (D26).
export type ShotFormat = { format: "png" } | { format: "jpeg"; quality: number };

// The image as base64, its scale against the CSS size, and its size in pixels.
export interface Capture {
  data: string;
  scale: number;
  width: number;
  height: number;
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

// Page.getLayoutMetrics: the visible part of the tab in CSS pixels, and the dpr.
export async function measureView(session: Pick<CdpSession, "send">, tabId: number): Promise<Viewport> {
  return viewportOf(await session.send<LayoutMetrics>(tabId, "Page.getLayoutMetrics"));
}

// Page.captureScreenshot of `view`, at most `maxWidth` pixels wide. Chrome makes the image
// round(clip size × dpr × clip scale) pixels (review notes F3, from the Chromium 157 source), so
// the clip scale s / dpr gives the CSS size times s. It keeps no shot: only screenshot sets the
// pixel space of the points of act (keepShot).
export async function captureView(
  session: Pick<CdpSession, "send">,
  tabId: number,
  view: Viewport,
  maxWidth: number,
  shot: ShotFormat,
): Promise<Capture> {
  const scale = Math.min(1, maxWidth / view.width);
  const { data } = await session.send<{ data?: unknown }>(tabId, "Page.captureScreenshot", {
    ...shot,
    fromSurface: true,
    clip: { x: view.x, y: view.y, width: view.width, height: view.height, scale: scale / view.dpr },
  });
  if (typeof data !== "string" || data === "") throw noAnswer("image");
  return { data, scale, width: Math.round(view.width * scale), height: Math.round(view.height * scale) };
}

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
    const view = await measureView(session, tabId);
    // With no link before, this call made the link, and its new state has no loader id yet.
    const link = linked ?? stateOf(tabId);
    const { data, scale, width, height } = await captureView(session, tabId, view, maxWidth, { format: "png" });
    const page = await landedPage(call, tabId);
    keepShot(tabId, link, { scale, width, height, loaderId });
    return { tab_id: tabId, page, result: { width, height, data } };
  });
