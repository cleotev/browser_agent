// wait_for: read the tree every 300 ms until the condition holds, and return `met: true`
// at once, or `met: false` at the limit (spec 17.3, Results, item 5, and section 16).
// Focus emulation is on around the wait (spec 17.3, Click, item 1). The flight registry
// ends the call at once for a Stop (`stopped`), a dialog (`dialog_open`), a tab close
// (`unknown_tab`, UC36), and a detach by Chrome (`endForTab`), and the poll then stops
// at its next send, which the ended call refuses. The daemon checks `until`, `value`,
// and `timeout_ms`.
// It also forwards `quiet_ms`, which wait_for does not use.
// With `until` text, ref, or idle, the CAPTCHA check runs on the tree that the wait stores,
// after the commit and before the response (#468; spec 17.4, Hand over and CAPTCHA, item 6).
// `until: user_done` (#254; spec 17.4, Hand over and CAPTCHA, item 4; D60) reads the state
// of the tab in tab_safety. In a handover of kind `request` that is all, and it sends no
// CDP command. In a CAPTCHA handover it also reads the tree for the widget (#257).

import { checkCaptcha } from "../captcha.js";
import { widgetIn } from "../captcha_match.js";
import { type CdpSession, withCall } from "../cdp.js";
import { staleRefError, staleSessionError } from "../cdp_errors.js";
import { landedPage } from "../checks/pipeline.js";
import { raceDialog } from "../dialog.js";
import type { ToolCall, ToolHandler, ToolResult } from "../dispatch.js";
import { dialogOpenError, openCalls, text, timeoutError, ToolError } from "../dispatch.js";
import { endHandover } from "../handover.js";
import { boxOf } from "../locate.js";
import type { TreeCheck } from "../quiet.js";
import { pollTree, QUIET_PERIOD_MS, quietAfter, sleep } from "../quiet.js";
import { readMask } from "../secrets.js";
import { safetyOf } from "../tab_safety.js";
import { loaderIn, stateOf } from "../tab_state.js";
import type { ReadMask, RefTarget } from "../tree.js";
import { MASK, commitTree, framePresent, generationOf, keptOf, readNodes, resolveRef, statesOf, underMask } from "../tree.js";

const DEFAULT_TIMEOUT_MS = 20_000;
// `text` is met by a name of a node that is not ignored, with case. The name of a
// static text node is its text. The root of a document is left out, because its name
// is the title, which is not text of the page (the result header has the title). A node
// under a masked node reads `***`, so `met` cannot confirm a guessed value (spec 17.4,
// Secrets, item 10; A9).
function textCheck(value: string, mask: ReadMask): TreeCheck {
  return (read) =>
    read.units.some((unit) => {
      const masked = underMask(unit, mask);
      return unit.nodes.some((node) => {
        if (node.parentId === undefined || node.ignored) return false;
        const name = text(node.name?.value);
        // The walk up runs only for a node that can meet the text.
        return (name.includes(value) || MASK.includes(value)) && (masked(node) ? MASK : name).includes(value);
      });
    });
}

// The box of a wait_for ref: the border box of act (#131), with a width and a height
// above 0. A node with no layout box has none. Any other refusal of the box read
// counts as no box too (a review note of #132), so the wait goes on to its limit. A
// node that is gone gives stale_ref (spec 17.3, Refs, item 2), and a gone frame
// session, a detach, and an ended call still fail.
async function boxShown(session: CdpSession, tabId: number, target: RefTarget): Promise<boolean> {
  try {
    return (await boxOf(session, tabId, target)) !== null;
  } catch (thrown) {
    if (thrown instanceof ToolError && thrown.error.code === "cdp_error") return false;
    throw thrown;
  }
}

// `ref` is met when the node of the ref is in the read, not `disabled`, and has a box.
// The node is the same backend node id in the same session and document, also when
// the tree changed around it. A frame of the ref that left its place (the frame map, as
// for resolveRef) or a new document there can never show it again, so the wait ends
// with stale_ref (spec 17.3, Refs, item 2). A read can leave out a frame that is still
// in place, as a same-process frame whose read Chrome refused (spec 17.3, Frames, the
// record of #164, item 3), and then the wait reads again.
function refCheck(session: CdpSession, tabId: number, target: RefTarget, loaderId?: string): TreeCheck {
  return async (read) => {
    if (!framePresent(tabId, target)) throw new ToolError(staleSessionError());
    const unit = read.units.find((each) => each.sessionId === target.sessionId && each.frameId === target.frameId);
    if (unit === undefined) return false;
    if (unit.loaderId !== loaderId) throw new ToolError(staleRefError());
    const node = unit.nodes.find((each) => each.backendDOMNodeId === target.backendNodeId);
    if (node === undefined || node.ignored || statesOf(node).includes("disabled")) return false;
    return boxShown(session, tabId, target);
  };
}

// The check of `until`. The ref resolves here, before focus emulation (spec 17.3, Order
// in the extension). `idle` is met by the quiet rule, and its limit is `timeout_ms`, as
// for text and ref (UC19; decision of 2026-11-17, #132): the quiet limit of an action
// would end a wait on a busy page at 1.5 s, and a quiet_ms of 0 would never meet it. The
// mask of `text` is read once, before the wait.
async function checkOf(call: ToolCall, session: CdpSession, tabId: number): Promise<TreeCheck> {
  const value = text(call.args.value);
  switch (call.args.until) {
    case "text":
      return textCheck(value, await readMask(tabId));
    case "ref": {
      const target = resolveRef(tabId, value);
      const loaderId = loaderIn(stateOf(tabId)!, target.frameId); // resolveRef found the state.
      return refCheck(session, tabId, target, loaderId);
    }
    default: // "idle"
      return quietAfter(tabId);
  }
}

// In a CAPTCHA handover, the tree is read too, at the start of the wait and then each
// 1,000 ms, with no focus emulation, and nothing is stored (spec 17.4, Hand over and CAPTCHA,
// item 4; D60). Two reads in a row with no widget end the handover with widget_gone, which
// raises the generation and sends user_done (handover.ts). A read with the widget starts
// the count again.
const WIDGET_READ_MS = 1_000;
const GONE_READS = 2;

// The read races the dialog of the tab, because Chrome does not answer a tree read while a
// dialog is open (I2). Such a call has its answer, dialog_open, so the read counts as one
// with the widget, and the poll stops at its next turn. A read that fails counts as one with
// the widget too, so only reads that answered end the handover, and the poll of the state
// goes on: a call that the failure ended stops at its next turn. The read also races the
// rest of the limit, so a slow read does not keep the call past `timeout_ms`.
async function widgetShown(call: ToolCall, tabId: number, leftMs: number): Promise<boolean> {
  const read = raceDialog(tabId, withCall(call, (session) => readNodes(session, tabId))).then(
    (raced) => "dialog" in raced || widgetIn(tabId, raced.value.result.units),
    () => true,
  );
  let timer: ReturnType<typeof setTimeout> | undefined;
  const limit = new Promise<boolean>((resolve) => {
    timer = setTimeout(() => resolve(true), Math.max(0, leftMs));
  });
  try {
    return await Promise.race([read, limit]);
  } finally {
    clearTimeout(timer);
  }
}

// State `agent` meets it at once with waited_ms 0. Else the entry of the tab is read each
// 300 ms until its state is `agent` (met) or the limit (not met), and the same read tells a
// CAPTCHA handover, which also has its widget reads. A call that Stop, a tab close, or a
// dialog ended has its answer, so the poll stops at its next turn. The generation is the one
// of now, with no read: Done or the end of the widget raised it.
async function waitUserDone(call: ToolCall): Promise<ToolResult> {
  const tabId = call.args.tab_id as number;
  const limitMs = (call.args.timeout_ms as number | undefined) ?? DEFAULT_TIMEOUT_MS;
  const start = Date.now();
  const elapsed = (): number => Math.max(0, Date.now() - start); // A clock set back gives 0.
  const open = (): boolean => openCalls(tabId).includes(call);
  let safety = await safetyOf(tabId);
  const waited = safety.state === "agent" ? 0 : null;
  let nextRead = 0; // The time of the next widget read.
  let gone = 0; // The reads in a row with no widget.
  while (safety.state !== "agent" && elapsed() < limitMs && open()) {
    // After a read the loop checks again, so a read that the limit cut ends the wait now.
    if (safety.handover?.kind === "captcha" && elapsed() >= nextRead) {
      nextRead = elapsed() + WIDGET_READ_MS;
      gone = (await widgetShown(call, tabId, limitMs - elapsed())) ? 0 : gone + 1;
      if (gone >= GONE_READS && open()) await endHandover(tabId, "widget_gone");
    } else {
      // The pause of the tree poll, cut at the next widget read and at the limit.
      const untilRead = nextRead - elapsed();
      const pause = Math.min(QUIET_PERIOD_MS, limitMs - elapsed());
      await sleep(untilRead > 0 ? Math.min(pause, untilRead) : pause);
    }
    safety = await safetyOf(tabId);
  }
  const met = safety.state === "agent";
  // A call that has its answer reads no page, so its site check opens no prompt. The
  // throw goes nowhere, as the refused send of an ended call (cdp.ts).
  if (!open()) throw new ToolError(timeoutError("tool", call.tool));
  const page = await landedPage(call, tabId);
  const result = { met, waited_ms: waited ?? elapsed(), generation: generationOf(tabId) };
  return { result: { tab_id: tabId, page, result }, cdp: [...call.cdp] };
}

// Only the tree of the result is stored, so a poll uses up no ref numbers (spec 17.3,
// Refs, record item 8). If the tree changed, the generation goes up. The CAPTCHA check runs
// on that stored tree after the commit, met or not, and the response waits for the start of
// a handover (#468). The polls before it store nothing and check nothing.
const waitTree: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const check = await checkOf(call, session, tabId);
    const limitMs = (call.args.timeout_ms as number | undefined) ?? DEFAULT_TIMEOUT_MS;
    const start = Date.now();
    const { polled, waited } = await session.withFocus(tabId, async () => {
      const polled = await pollTree(session, tabId, limitMs, check);
      return { polled, waited: Math.max(0, Date.now() - start) }; // A clock set back gives 0.
    });
    if ("dialog" in polled) throw await dialogOpenError(call, tabId, polled.dialog);
    const page = await landedPage(call, tabId);
    const table = commitTree(tabId, keptOf(polled.last));
    await checkCaptcha(tabId, call.client);
    return { tab_id: tabId, page, result: { met: polled.met, waited_ms: waited, generation: table.generation } };
  });

export const waitFor: ToolHandler = (call) => (call.args.until === "user_done" ? waitUserDone(call) : waitTree(call));
