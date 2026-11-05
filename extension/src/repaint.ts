// A chain for paints from stored state, for the badge and the pages.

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
