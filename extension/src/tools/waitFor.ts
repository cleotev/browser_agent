// wait_for: read the tree every 300 ms until the condition holds, and return `met: true`
// at once, or `met: false` at the limit (spec 17.3, Results, item 5, and section 16).
// Focus emulation is on around the wait (spec 17.3, Click, item 1). The flight registry
// ends the call at once for a Stop (`stopped`) and a dialog (`dialog_open`), and the
// poll then stops at its next send, which the ended call refuses. A tab close ends the
// call with `unknown_tab` (UC36). The daemon checks `until`, `value`, and `timeout_ms`,
// and it forwards `quiet_ms`.

import { type CdpSession, withCall } from "../cdp.js";
import { staleRefError, staleSessionError } from "../cdp_errors.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { dialogOpenError, text, ToolError } from "../dispatch.js";
import { onTabClosed } from "../load_wait.js";
import type { TreeCheck } from "../quiet.js";
import { pollTree, quietAfter } from "../quiet.js";
import { loadedPage } from "../tab_read.js";
import { loaderIn, stateOf } from "../tab_state.js";
import type { RefTarget } from "../tree.js";
import { commitTree, keptOf, resolveRef, statesOf } from "../tree.js";

const DEFAULT_TIMEOUT_MS = 20_000;
const DEFAULT_QUIET_MS = 1_500; // The daemon default (D18). The daemon always sends one.
const BOX_METHOD = "DOM.getBoxModel";

interface BoxReply {
  model?: { width?: unknown; height?: unknown };
}

// `text` is met by a name of a node that is not ignored, with case. The name of a
// static text node is its text. The root of a document is left out, because its name
// is the title, which is not text of the page (the result header has the title).
function textCheck(value: string): TreeCheck {
  return (read) =>
    read.units.some((unit) =>
      unit.nodes.some(
        (node) => node.parentId !== undefined && !node.ignored && text(node.name?.value).includes(value),
      ),
    );
}

// The box of a wait_for ref: a width and a height above 0. Chrome refuses the command
// for a node with no layout box, and that counts as an empty box. A gone frame
// session, a detach, and an ended call still fail. #131 owns the box of act; the
// rollup can merge the two.
async function waitBoxShown(session: CdpSession, tabId: number, target: RefTarget): Promise<boolean> {
  try {
    const { model } = await session.send<BoxReply>(
      tabId,
      BOX_METHOD,
      { backendNodeId: target.backendNodeId },
      target.sessionId,
    );
    const { width, height } = model ?? {};
    return typeof width === "number" && width > 0 && typeof height === "number" && height > 0;
  } catch (thrown) {
    if (thrown instanceof ToolError && thrown.error.code === "cdp_error") return false;
    throw thrown;
  }
}

// `ref` is met when the node of the ref is in the read, not `disabled`, and has a box.
// The node is the same backend node id in the same session and document, also when
// the tree changed around it. A read with no unit for its session, or with a new
// document there, can never show it again, so the wait ends with stale_ref (spec
// 17.3, Refs, item 2).
function refCheck(session: CdpSession, tabId: number, target: RefTarget, loaderId?: string): TreeCheck {
  return async (read) => {
    const unit = read.units.find((each) => each.sessionId === target.sessionId);
    if (unit === undefined) throw new ToolError(staleSessionError());
    if (unit.loaderId !== loaderId) throw new ToolError(staleRefError());
    const node = unit.nodes.find((each) => each.backendDOMNodeId === target.backendNodeId);
    if (node === undefined || node.ignored || statesOf(node).includes("disabled")) return false;
    return waitBoxShown(session, tabId, target);
  };
}

// The check of `until`, with its limit. The ref resolves here, before focus emulation
// (spec 17.3, Order in the extension). `idle` is the quiet rule with the quiet limit
// (D18), and `timeout_ms` caps it as well.
function conditionOf(call: ToolCall, session: CdpSession, tabId: number): { check: TreeCheck; limitMs: number } {
  const value = text(call.args.value);
  const timeoutMs = (call.args.timeout_ms as number | undefined) ?? DEFAULT_TIMEOUT_MS;
  switch (call.args.until) {
    case "text":
      return { check: textCheck(value), limitMs: timeoutMs };
    case "ref": {
      const target = resolveRef(tabId, value);
      const loaderId = loaderIn(stateOf(tabId)!, target.frameId); // resolveRef found the state.
      return { check: refCheck(session, tabId, target, loaderId), limitMs: timeoutMs };
    }
    default: {
      // "idle"
      const quietMs = (call.args.quiet_ms as number | undefined) ?? DEFAULT_QUIET_MS;
      return { check: quietAfter(tabId), limitMs: Math.min(quietMs, timeoutMs) };
    }
  }
}

// A tab close ends the wait at once (UC36), as in the load wait. The work goes on
// until its next send, which the ended call refuses.
function untilClosed<T>(tabId: number, work: Promise<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    const off = onTabClosed(tabId, (error) => {
      off();
      reject(error);
    });
    work.then(resolve, reject).finally(off);
  });
}

// Only the tree of the result is stored, so a poll uses up no ref numbers (spec 17.3,
// Refs, record item 8). If the tree changed, the generation goes up.
export const waitFor: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const { check, limitMs } = conditionOf(call, session, tabId);
    const start = Date.now();
    const { polled, waited } = await untilClosed(
      tabId,
      session.withFocus(tabId, async () => {
        const polled = await pollTree(session, tabId, limitMs, check);
        return { polled, waited: Math.max(0, Date.now() - start) }; // A clock set back gives 0.
      }),
    );
    if ("dialog" in polled) throw dialogOpenError(call, tabId, polled.dialog);
    const page = await loadedPage(call.client, tabId);
    const table = commitTree(tabId, keptOf(polled.last));
    return { tab_id: tabId, page, result: { met: polled.met, waited_ms: waited, generation: table.generation } };
  });
