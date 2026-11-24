// A chain for paints from stored state, for the badge and the pages.

import { shownChange } from "./store.js";

// A whole paint takes one turn on this chain, so a stale paint only runs before a
// newer one, and the last paint reads the final state. A paint that has not started
// reads that state too, so a burst of writes, as when a window closes, queues one.
export function coalesced(paint: () => Promise<void>): () => Promise<void> {
  let painted: Promise<void> = Promise.resolve();
  let queued = false;
  return () => {
    if (queued) return painted;
    queued = true;
    painted = painted
      .then(() => {
        queued = false;
        return paint();
      })
      .catch(console.error);
    return painted;
  };
}

// Paints now, and again when a key changes: `keys` of chrome.storage.session, and
// `localKeys` of chrome.storage.local (the block "Sites" reads site_always, #252). The
// listeners come first, so a change during the first paint repaints.
export function paintOnChange(
  keys: readonly string[],
  paint: () => Promise<void>,
  localKeys: readonly string[] = [],
): Promise<void> {
  const repaint = coalesced(paint);
  const on = (watched: readonly string[]) => (changes: Record<string, unknown>) => {
    if (shownChange(changes, watched)) void repaint();
  };
  chrome.storage.session.onChanged.addListener(on(keys));
  if (localKeys.length > 0) chrome.storage.local.onChanged.addListener(on(localKeys));
  return repaint();
}
