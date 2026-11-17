// The quiet wait after an action (spec 17.3, Quiet wait, D17): read the tree every
// 300 ms until two reads in a row have the same node count and no frame event came
// since the first of them, or until the quiet limit. The last tree becomes the stored
// tree, so the act items and the next find need no other read. The limit is a
// setTimeout deadline, so read time counts against it.

import type { CdpSession } from "./cdp.js";
import type { Raced } from "./dialog.js";
import { dialogOf, raceDialog } from "./dialog.js";
import type { FailureDialog } from "./proto.js";
import type { TabState } from "./tab_state.js";
import { frameEventCount, stateOf } from "./tab_state.js";
import type { NodesRead, RefTable } from "./tree.js";
import { commitTree, generationOf, keptOf, readNodes } from "./tree.js";

export const QUIET_PERIOD_MS = 300;

// The page before the action.
export interface QuietMark {
  state: TabState | undefined;
  table: RefTable | undefined;
  events: number;
}

export interface QuietResult {
  pageChanged: boolean;
  generation: number;
  dialog?: FailureDialog;
}

// Synchronous, so a caller takes it in the turn before its first input.
export function quietMark(tabId: number): QuietMark {
  const state = stateOf(tabId);
  return { state, table: state?.tree, events: state?.frameEvents ?? 0 };
}

// A dialog ends the wait at once, and nothing is stored (spec 17.3, Dialogs, item 3).
function withDialog(tabId: number, dialog: FailureDialog): QuietResult {
  return { pageChanged: false, generation: generationOf(tabId), dialog };
}

// A read that the limit or a dialog left behind can still fail, with no one to hear it.
function nextRead(session: CdpSession, tabId: number): Promise<Raced<NodesRead>> {
  const work = raceDialog(tabId, readNodes(session, tabId));
  work.catch(() => {});
  return work;
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// The page changed since the mark: the generation must go up, also for the same tree.
function changedSince(tabId: number, mark: QuietMark, last: NodesRead): boolean {
  const { table } = mark;
  return (
    table === undefined ||
    mark.state !== last.state ||
    last.url !== table.url ||
    last.count !== table.count ||
    frameEventCount(tabId) !== mark.events
  );
}

// The first read always completes, because it is the page after the action. A later
// read races the limit, and no read starts after it. Each read and each sleep race the
// dialog of the tab, because Chrome does not answer a tree read while a dialog is open
// (I2). `page_changed` is true each time the generation goes up.
export async function quietWait(
  session: CdpSession,
  tabId: number,
  limitMs: number,
  mark: QuietMark = quietMark(tabId),
): Promise<QuietResult> {
  const open = dialogOf(tabId);
  if (open !== null) return withDialog(tabId, open);
  // One timer for the whole wait. Each race gets its own promise of the limit, because
  // a race on one shared promise that stays pending would keep every read alive until
  // the end of the wait (a reaction for each race).
  let expired = false;
  let wake: (() => void) | undefined;
  const timer = setTimeout(() => {
    expired = true;
    wake?.();
  }, limitMs);
  const limit = (): Promise<null> =>
    new Promise((resolve) => {
      if (expired) resolve(null);
      else wake = () => resolve(null);
    });
  try {
    const first = await nextRead(session, tabId);
    if ("dialog" in first) return withDialog(tabId, first.dialog);
    let last = first.value;
    while (!expired) {
      const slept = await raceDialog(tabId, Promise.race([sleep(QUIET_PERIOD_MS), limit()]));
      if ("dialog" in slept) return withDialog(tabId, slept.dialog);
      if (expired) break;
      const next = await Promise.race([nextRead(session, tabId), limit()]);
      if (next === null) break; // The limit came first, and the last completed read counts.
      if ("dialog" in next) return withDialog(tabId, next.dialog);
      // The event count of `last` is from before its read, so this covers events during
      // both reads and between them.
      const quiet = next.value.count === last.count && frameEventCount(tabId) === last.events;
      last = next.value;
      if (quiet) break;
    }
    const before = generationOf(tabId);
    const table = commitTree(tabId, keptOf(last), changedSince(tabId, mark, last));
    return { pageChanged: table.generation !== before, generation: table.generation };
  } finally {
    clearTimeout(timer);
  }
}
