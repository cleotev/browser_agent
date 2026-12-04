// The quiet wait after an action (spec 17.3, Quiet wait, D17): read the tree every
// 300 ms until two reads in a row have the same node count and the same hash of the
// roles, names, values, and states (readNodes, #521), and no frame event came since
// the first of them, or until the quiet limit. The last tree becomes the stored tree,
// so the act items and the next find need no other read. The limit is a
// setTimeout deadline, so read time counts against it. wait_for polls the tree with
// the same loop and its own check (spec 17.3, Results, item 5). runSteps puts focus
// emulation and the wait around the steps of an act and of a link_click navigate. The
// load of a navigate and of a tab_open with a url ends with the same wait and no focus
// emulation (checkLoad in captcha.ts, #257). The wait that ends a call decides its result at
// the end of its limit, and the wait of an act ends then also while Chrome holds its first
// read during a load (closingWait, #333).

import type { CdpSession } from "./cdp.js";
import type { Raced } from "./dialog.js";
import { dialogOf, raceDialog } from "./dialog.js";
import type { ToolCall } from "./dispatch.js";
import { decideAt } from "./dispatch.js";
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

// `unread` is true when the cut ended the wait with no read, so the stored tree is of before
// the action (closingWait).
export interface QuietResult {
  pageChanged: boolean;
  generation: number;
  dialog?: FailureDialog;
  unread?: true;
}

// A check of a read, with the read before it (none for the first read). A throw ends
// the poll with that error.
export type TreeCheck = (next: NodesRead, last: NodesRead | undefined) => boolean | Promise<boolean>;

// The end of a poll: the last completed read, and whether its check held. A dialog
// ends the poll with no read.
export type Polled = { last: NodesRead; met: boolean } | { dialog: FailureDialog };

// A poll with a cut that ended at its limit before the first read had a reply (pollTree).
type Unread = { unread: true };

interface Step {
  read: NodesRead;
  met: boolean;
}

// Synchronous, so a caller takes it in the turn before its first input.
export function quietMark(tabId: number): QuietMark {
  const state = stateOf(tabId);
  return { state, table: state?.tree, events: state?.frameEvents ?? 0 };
}

// The quiet rule: the same node count and the same hash as the read before (#521), and no
// frame event since the read before began. The event count of `last` is from before its read,
// so this covers events during both reads and between them.
export function quietAfter(tabId: number): TreeCheck {
  return (next, last) =>
    last !== undefined && next.count === last.count && next.hash === last.hash && frameEventCount(tabId) === last.events;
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

// The least time that a first read gets before a cut can end it, so a short quiet_ms, as 0,
// still gives one read of a loading tab when its reply comes soon (spec 17.4, Downloads,
// item 11 (4)).
const FIRST_READ_MS = 1_000;

// The first read of a poll and its check. With no `cut` it always completes. With one, a read
// that has no reply after `cutMs` ends the poll with no read when `cut` gives true then; else
// the read still completes.
async function firstRead(
  step: Promise<Raced<Step>>,
  cutMs: number,
  cut?: () => Promise<boolean>,
): Promise<Raced<Step> | null> {
  if (cut === undefined) return step;
  let came = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const atCut = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, cutMs);
  }).then(async () => (!came && (await cut()) && !came ? null : step));
  step.then(
    () => {
      came = true;
      clearTimeout(timer);
    },
    () => clearTimeout(timer),
  );
  return Promise.race([step, atCut]);
}

// Read the tree every 300 ms until `check` holds or until the limit, and store
// nothing. The first read and its check always complete, because they are the page
// now, unless `cut` ends the poll at the limit, and not before FIRST_READ_MS (firstRead,
// closingWait). A later step
// races the limit, and no step starts after it. Each step and each sleep race the
// dialog of the tab, because Chrome does not answer a tree read while a dialog is open
// (I2). A dialog that is open at the start ends the poll at once, with no read.
export function pollTree(session: CdpSession, tabId: number, limitMs: number, check: TreeCheck): Promise<Polled>;
export function pollTree(
  session: CdpSession,
  tabId: number,
  limitMs: number,
  check: TreeCheck,
  cut?: () => Promise<boolean>,
): Promise<Polled | Unread>;
export async function pollTree(
  session: CdpSession,
  tabId: number,
  limitMs: number,
  check: TreeCheck,
  cut?: () => Promise<boolean>,
): Promise<Polled | Unread> {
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
    const first = await firstRead(nextStep(session, tabId, check), Math.max(limitMs, FIRST_READ_MS), cut);
    if (first === null) return { unread: true };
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

// The poll with the quiet rule. `page_changed` is true when the generation goes up, or when the
// hash of the last read differs from the hash of the stored tree of the mark (#521): a change of
// roles, names, values, or states alone keeps the generation and the refs. With no stored tree
// the generation goes up. A poll that `cut` ended with no read stores nothing, so the stored
// tree and its generation stay, and `page_changed` is false.
export async function quietWait(
  session: CdpSession,
  tabId: number,
  limitMs: number,
  mark: QuietMark = quietMark(tabId),
  cut?: () => Promise<boolean>,
): Promise<QuietResult> {
  const polled = await pollTree(session, tabId, limitMs, quietAfter(tabId), cut);
  if ("unread" in polled) return { pageChanged: false, generation: generationOf(tabId), unread: true };
  if ("dialog" in polled) return withDialog(tabId, polled.dialog);
  const { last } = polled;
  const before = generationOf(tabId);
  const table = commitTree(tabId, keptOf(last), changedSince(tabId, mark, last));
  return { pageChanged: table.generation !== before || mark.table?.hash !== last.hash, generation: table.generation };
}

// The quiet limit of a call: its quiet_ms (spec 17.3, field rule 7).
export function quietLimit(call: ToolCall): number {
  return (call.args.quiet_ms as number | undefined) ?? DEFAULT_QUIET_MS;
}

// The tab loads a document, as while the navigation of a click waits for its server.
// Chrome then holds the replies of the tree read and of focus emulation until the load ends
// (spec 17.4, Downloads, item 11). A gone tab does not load.
async function tabLoading(tabId: number): Promise<boolean> {
  try {
    return (await chrome.tabs.get(tabId)).status === "loading";
  } catch {
    return false;
  }
}

// The quiet wait that ends a call: the wait of an act after its steps or its dialog answer,
// and the wait after the load of a navigate and of a tab_open (checkLoad). The result of the
// call is decided at the end of its limit, so a download that starts later is no claim of
// the call (spec 17.4, Downloads, item 11; #333). With `cut`, as for an act, a first read
// that has no reply at the limit, and not before FIRST_READ_MS, while the tab loads ends the
// wait then, with no read.
export function closingWait(
  session: CdpSession,
  call: ToolCall,
  tabId: number,
  { mark, cut = false }: { mark?: QuietMark; cut?: boolean } = {},
): Promise<QuietResult> {
  const limit = quietLimit(call);
  decideAt(call, Date.now() + limit);
  return quietWait(session, tabId, limit, mark, cut ? () => tabLoading(tabId) : undefined);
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
// `ends` is true for an act, whose quiet wait ends the call (closingWait, with the cut), and
// which does not wait for the reply of focus emulation off while its tab loads. A link_click
// keeps the full wait: its load wait decides, and a load direct after a cut could load the
// target twice.
export async function runSteps<M>(
  session: CdpSession,
  call: ToolCall,
  steps: () => Promise<M | void>,
  { ends = false }: { ends?: boolean } = {},
): Promise<Stepped<M>> {
  const tabId = call.args.tab_id as number;
  const limit = quietLimit(call);
  // A dialog that opened after the checks of dispatch: no focus emulation goes out.
  const shown = dialogOf(tabId);
  if (shown !== null) return { quiet: withDialog(tabId, shown), method: undefined };
  const waitOff = ends ? async () => !(await tabLoading(tabId)) : undefined;
  const work = session.withFocus(
    tabId,
    async () => {
      const mark = quietMark(tabId); // In the turn before the first input.
      const method = (await steps()) ?? undefined;
      const quiet = ends
        ? await closingWait(session, call, tabId, { mark, cut: true })
        : await quietWait(session, tabId, limit, mark);
      return { quiet, method };
    },
    waitOff,
  );
  const raced = await raceDialog(tabId, work);
  return "dialog" in raced ? { quiet: withDialog(tabId, raced.dialog), method: undefined } : raced.value;
}
