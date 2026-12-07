// The prompt window fits its height to its content (spec 17.4, Prompt page, item 7; #332).
// The worker opens it at PROMPT_WIDTH by PROMPT_HEIGHT, and the title bar and the debugger
// infobar take 88 px of that, so a prompt with its buttons is taller than the view. The page
// sets the height of its own window, because only the page has the layout, and a page
// message to the worker would add a round trip.

import type { PageSize } from "./prompt_size.js";
import { FIT_SETTLE_MS, fitBounds, fitDue } from "./prompt_size.js";
import { coalesced } from "./repaint.js";

// What the fit reads of the page. lib.dom has no `availTop`, and Chrome has it.
export type FitPage = Pick<Window, "innerWidth" | "innerHeight" | "outerHeight" | "addEventListener"> & {
  screen: Pick<Screen, "availHeight"> & { availTop?: number };
  ResizeObserver: typeof ResizeObserver;
};

// The parts of the window that hold the content (windowParts of prompt_view.ts, #464): the
// inner box of the scroll part and the answer area. The body has the height of the view.
export interface FitParts {
  inner: Element;
  answer: Element;
}

// The person or Chrome set these sizes, so the fit leaves them.
const KEPT_STATES: readonly string[] = ["maximized", "fullscreen", "locked-fullscreen"];

// The padding of the body above and below the parts: 12 px each (the rule body of lba.css,
// which pages.test.ts pins).
const BODY_PADDING = 24;

// The content is the height of the two parts, rounded up, with the padding of the body, and
// not the height of the body (#464). Neither part follows the height of the view, so a fit of
// our own keeps the content. A part that is not in the page reads 0.
function measure(page: FitPage, { inner, answer }: FitParts): PageSize {
  const height = inner.getBoundingClientRect().height + answer.getBoundingClientRect().height;
  return {
    content: Math.ceil(height) + BODY_PADDING,
    width: page.innerWidth,
    furniture: page.outerHeight - page.innerHeight,
  };
}

// A change of a part (the ResizeObserver, whose first report comes when the first paint puts
// the part in the page, and is the first measure) and a resize of the window start a check,
// after FIT_SETTLE_MS with no new trigger. The window id comes from getCurrent at each check,
// so the page reads no storage. `last` is the measure of the last check that the fit rules
// saw: a kept state, a window with no bounds, and a failed call leave it as it was, so a new
// content in a maximized window still fits after the person restores it, and a fit that
// Chrome refused is due again at the next trigger.
export function fitPromptWindow(page: FitPage, parts: FitParts): void {
  let last: PageSize | null = null;
  const check = coalesced(async () => {
    const now = measure(page, parts);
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
  const observer = new page.ResizeObserver(settle);
  observer.observe(parts.inner);
  observer.observe(parts.answer);
  page.addEventListener("resize", settle);
}
