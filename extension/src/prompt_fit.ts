// The prompt window fits its height to its content (spec 17.4, Prompt page, item 7; #332).
// The worker opens it at 420 by 320, and the title bar and the debugger infobar take 88 px
// of that, so a prompt with its buttons is taller than the view. The page sets the height of
// its own window, because only the page has the layout, and a page message to the worker
// would add a round trip.

import type { PageSize } from "./prompt_size.js";
import { FIT_SETTLE_MS, fitBounds, fitDue } from "./prompt_size.js";
import { coalesced } from "./repaint.js";

// What the fit reads of the page. lib.dom has no `availTop`, and Chrome has it.
export type FitPage = Pick<Window, "innerWidth" | "innerHeight" | "outerHeight" | "addEventListener"> & {
  screen: Pick<Screen, "availHeight"> & { availTop?: number };
  ResizeObserver: typeof ResizeObserver;
};

// The person chose these, so the fit leaves them.
const KEPT_STATES: readonly string[] = ["maximized", "fullscreen", "locked-fullscreen"];

function measure(page: FitPage, body: Element): PageSize {
  return {
    content: Math.ceil(body.getBoundingClientRect().height),
    width: page.innerWidth,
    furniture: page.outerHeight - page.innerHeight,
  };
}

// A change of the body (the ResizeObserver, whose first report is the first measure) and a
// resize of the window start a check, after FIT_SETTLE_MS with no new trigger. The checks
// run one at a time, and each reads the last state. The window id comes from getCurrent at
// each check, so the page reads no storage. A fit sends the height, and the top only when
// the window moves, never the width or the left. `last` is the measure of the last check
// that the fit rules saw: a kept state, a window with no bounds, and a failed call leave it
// as it was, so a new body in a maximized window still fits after the person restores it,
// and a fit that Chrome refused is due again at the next trigger.
export function fitPromptWindow(page: FitPage, body: Element): void {
  let last: PageSize | null = null;
  const check = coalesced(async () => {
    const now = measure(page, body);
    const { id, type, state, top, height } = await chrome.windows.getCurrent();
    // A prompt.html in a normal tab has no window of its own to fit.
    if (type !== "popup" || KEPT_STATES.includes(state ?? "")) return;
    if (id === undefined || top === undefined || height === undefined) return;
    const before = last;
    last = now;
    if (!fitDue(before, now)) return;
    const area = { top: page.screen.availTop ?? 0, height: page.screen.availHeight };
    const next = fitBounds(now.content, page.innerHeight, { top, height }, area);
    if (next === null) return;
    try {
      await chrome.windows.update(id, next);
    } catch (thrown) {
      last = before;
      throw thrown;
    }
  });
  let timer: ReturnType<typeof setTimeout> | undefined;
  const settle = () => {
    clearTimeout(timer);
    timer = setTimeout(() => void check(), FIT_SETTLE_MS);
  };
  new page.ResizeObserver(settle).observe(body);
  page.addEventListener("resize", settle);
}
