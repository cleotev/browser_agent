// A replaced tab (D78, A16; spec 17.4, Storage, item 3, and Teardown and failure). Chrome
// gives a tab a new id, as at a discard (the tab-replaced row of the M1 record: the old id
// is gone). The store moves go on the store chain in the turn of the event, so an owner
// check after the event sees the new id. The two memory maps of the group code move in
// that turn too (plan R17). The hooks start after the moves, with both ids, so that a store
// of a later issue moves its ids there (#249, #254, #260).

import { runHook } from "./dispatch.js";
import { replacePopupTab } from "./group.js";
import { replacePlace } from "./group_lost.js";
import { replaceTab } from "./store.js";
import { moveSafety } from "./tab_safety.js";

export interface TabReplace {
  added: number;
  removed: number;
}

export type ReplaceHook = (replace: TabReplace) => void | Promise<void>;

const hooks: ReplaceHook[] = [];

export function onTabReplaced(hook: ReplaceHook): void {
  hooks.push(hook);
}

// replaceTab takes the ids in Chrome's order (added, removed), and the other moves take
// (from, to). A failed move is logged, and it stops neither the other move nor the hooks.
export async function handleReplaced(added: number, removed: number): Promise<void> {
  const moves = [replaceTab(added, removed), moveSafety(removed, added)];
  replacePlace(removed, added);
  replacePopupTab(removed, added);
  for (const result of await Promise.allSettled(moves)) {
    if (result.status === "rejected") console.error(result.reason);
  }
  for (const hook of hooks) runHook(hook, { added, removed });
}
