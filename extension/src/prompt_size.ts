// The size of the prompt window and the rules of its fit (spec 17.4, Prompt page, item 7;
// #332). The worker opens the window and the page fits it, so both import this module. A page
// may import only page modules (PAGE_IMPORTS of pages.test.ts), so the sizes left the worker
// module prompt_router.ts, and this module imports nothing.

// The window opens at this size (M1), and a fit keeps this height as its least.
export const PROMPT_WIDTH = 420;
export const PROMPT_HEIGHT = 320;

// A check waits this long with no new trigger, so a drag of the person or a burst of
// repaints gives one check on settled values.
export const FIT_SETTLE_MS = 100;

// What the page reads, in CSS px: the height of the content, rounded up (the parts of the
// window with the padding of the body, #464), `innerWidth`, and `outerHeight` less
// `innerHeight`, the furniture (the title bar and each infobar).
export interface PageSize {
  content: number;
  width: number;
  furniture: number;
}

// A fit is due at the first measure, at new furniture, as when the debugger infobar comes
// or goes, and at a new content height with the same width, as a new prompt. A resize by the
// person keeps the furniture, and a new wrap after a width that the person changed is no
// cause, so the size of the person holds. A fit of our own keeps all three, so a fit starts
// no fit.
export function fitDue(last: PageSize | null, now: PageSize): boolean {
  if (last === null || now.furniture !== last.furniture) return true;
  return now.width === last.width && now.content !== last.content;
}

// A top and a height, in the coordinates of the bounds of chrome.windows.
export interface Span {
  top: number;
  height: number;
}

// The bounds that show `content` whole in a window whose view is `viewport` high, or null
// when they are the bounds of now. The furniture comes from the bounds, so it is in the
// units of windows.update, whatever `outerHeight` counts. The height is at least
// PROMPT_HEIGHT and at most the work area. The top moves only up, and only so far that the
// bottom stays in the area, never above the top of the area.
export function fitBounds(
  content: number,
  viewport: number,
  window: Span,
  area: Span,
): { height: number; top?: number } | null {
  const height = Math.min(Math.max(window.height - viewport + content, PROMPT_HEIGHT), area.height);
  const top = Math.min(window.top, Math.max(area.top, area.top + area.height - height));
  if (height === window.height && top === window.top) return null;
  return top === window.top ? { height } : { height, top };
}
