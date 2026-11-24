// The quiet wait after an action (spec 17.3, Quiet wait, D17): read the tree every
// 300 ms until two reads in a row have the same node count and no frame event came
// since the first of them, or until the quiet limit. The last tree becomes the stored
// tree, so the act items and the next find need no other read. The limit is a
// setTimeout deadline, so read time counts against it. wait_for polls the tree with
// the same loop and its own check (spec 17.3, Results, item 5). runSteps puts focus
// emulation and the wait around the steps of an act and of a link_click navigate. The
// load of a navigate and of a tab_open with a url ends with the same wait and no focus
// emulation (checkLoad in captcha.ts, #257).

import type { CdpSession } from "./cdp.js";
import type { Raced } from "./dialog.js";
import { dialogOf, raceDialog } from "./dialog.js";
import type { ToolCall } from "./dispatch.js";
import type { FailureDialog } from "./proto.js";
import type { TabState } from "./tab_state.js";
import { frameEventCount, stateOf } from "./tab_state.js";
import type { NodesRead, RefTable } from "./tree.js";
import { commitTree, generationOf, keptOf, readNodes } from "./tree.js";

export const QUIET_PERIOD_MS = 300;
// The daemon sends quiet_ms on every act and navigate (D18), and none on tab_open, which
// takes this default.
const DEFAULT_QUIET_MS = 1_500;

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

// A check of a read, with the read before it (none for the first read). A throw ends
// the poll with that error.
export type TreeCheck = (next: NodesRead, last: NodesRead | undefined) => boolean | Promise<boolean>;

// The end of a poll: the last completed read, and whether its check held. A dialog
// ends the poll with no read.
export type Polled = { last: NodesRead; met: boolean } | { dialog: FailureDialog };

interface Step {
  read: NodesRead;
  met: boolean;
}

// Synchronous, so a caller takes it in the turn before its first input.
export function quietMark(tabId: number): QuietMark {
  const state = stateOf(tabId);
  return { state, table: state?.tree, events: state?.frameEvents ?? 0 };
}

// The quiet rule: the same node count as the read before, and no frame event since
// the read before began. The event count of `last` is from before its read, so this
// covers events during both reads and between them.
export function quietAfter(tabId: number): TreeCheck {
  return (next, last) =>
    last !== undefined && next.count === last.count && frameEventCount(tabId) === last.events;
}

// A dialog ends the wait at once, and nothing is stored (spec 17.3, Dialogs, item 3).
// An act that a dialog ended in its steps gives the same.
export function withDialog(tabId: number, dialog: FailureDialog): QuietResult {
  return { pageChanged: false, generation: generationOf(tabId), dialog };
}

// A read and its check. A step that the limit or a dialog left behind can still fail,
// with no one to hear it. A later step that the limit left behind skips its check, so
// a check that sends (the box of `ref`) sends nothing after the limit.
function nextStep(
  session: CdpSession,
  tabId: number,
  check: TreeCheck,
  last?: NodesRead,
  expired: () => boolean = () => false,
): Promise<Raced<Step>> {
  const work = raceDialog(
    tabId,
    readNodes(session, tabId).then(async (read) => ({ read, met: !expired() && (await check(read, last)) })),
  );
  work.catch(() => {});
  return work;
}

export function sleep(ms: number): Promise<void> {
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

// Read the tree every 300 ms until `check` holds or until the limit, and store
// nothing. The first read and its check always complete, because they are the page
// now. A later step races the limit, and no step starts after it. Each step and each
// sleep race the dialog of the tab, because Chrome does not answer a tree read while
// a dialog is open (I2). A dialog that is open at the start ends the poll at once,
// with no read.
export async function pollTree(
  session: CdpSession,
  tabId: number,
  limitMs: number,
  check: TreeCheck,
): Promise<Polled> {
  const open = dialogOf(tabId);
  if (open !== null) return { dialog: open };
  // One timer for the whole poll. Each race gets its own promise of the limit, because
  // a race on one shared promise that stays pending would keep every step alive until
  // the end of the poll (a reaction for each race).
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
    const first = await nextStep(session, tabId, check);
    if ("dialog" in first) return first;
    let { read: last, met } = first.value;
    while (!met && !expired) {
      const slept = await raceDialog(tabId, Promise.race([sleep(QUIET_PERIOD_MS), limit()]));
      if ("dialog" in slept) return slept;
      if (expired) break;
      const next = await Promise.race([nextStep(session, tabId, check, last, () => expired), limit()]);
      if (next === null) break; // The limit came first, and the last completed read counts.
      if ("dialog" in next) return next;
      ({ read: last, met } = next.value);
    }
    return { last, met };
  } finally {
    clearTimeout(timer);
  }
}

// The poll with the quiet rule. `page_changed` is true each time the generation goes
// up.
export async function quietWait(
  session: CdpSession,
  tabId: number,
  limitMs: number,
  mark: QuietMark = quietMark(tabId),
): Promise<QuietResult> {
  const polled = await pollTree(session, tabId, limitMs, quietAfter(tabId));
  if ("dialog" in polled) return withDialog(tabId, polled.dialog);
  const { last } = polled;
  const before = generationOf(tabId);
  const table = commitTree(tabId, keptOf(last), changedSince(tabId, mark, last));
  return { pageChanged: table.generation !== before, generation: table.generation };
}

// The quiet limit of a call: its quiet_ms (spec 17.3, field rule 7).
export function quietLimit(call: ToolCall): number {
  return (call.args.quiet_ms as number | undefined) ?? DEFAULT_QUIET_MS;
}

// The end of runSteps: the quiet wait, or the dialog that ended the steps, and the
// method that the steps name.
interface Stepped<M> {
  quiet: QuietResult;
  method: M | undefined;
}

// The shared steps of an act and of a link_click navigate: focus emulation on, the mark
// of the quiet wait, the tool steps, the quiet wait with the quiet_ms of the call, and
// focus emulation off, also on a throw (spec 17.3, Click, item 1, and Order in the
// extension). A dialog that opens at any of them, also in a command that Chrome then
// does not answer, ends them at once with the dialog in `quiet` (spec 17.3, Dialogs,
// items 3 and 8). sendInput stops the input, and a send after the answer is refused.
export async function runSteps<M>(
  session: CdpSession,
  call: ToolCall,
  steps: () => Promise<M | void>,
): Promise<Stepped<M>> {
  const tabId = call.args.tab_id as number;
  const limit = quietLimit(call);
  // A dialog that opened after the checks of dispatch: no focus emulation goes out.
  const shown = dialogOf(tabId);
  if (shown !== null) return { quiet: withDialog(tabId, shown), method: undefined };
  const work = session.withFocus(tabId, async () => {
    const mark = quietMark(tabId); // In the turn before the first input.
    const method = (await steps()) ?? undefined;
    return { quiet: await quietWait(session, tabId, limit, mark), method };
  });
  const raced = await raceDialog(tabId, work);
  return "dialog" in raced ? { quiet: withDialog(tabId, raced.dialog), method: undefined } : raced.value;
}
