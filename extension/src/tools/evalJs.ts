// eval_js (spec 17.5, eval_js; plan D17, D18, AM5, AM44, AM57; #406, #527). The pipeline step stop
// refuses a call with script_off while Page scripts are off (AM9), and the steps state and site run
// for it (STATE_TOOLS, TOP_TOOLS). While a mask holds on the tab the call returns secret_visible before
// withCall, so nothing attaches (AM44). Else the page header comes from one read of the tab before the
// script (landedPage), so a landed ask comes before the script runs and an allow does not run it twice,
// and the value belongs to the document the header names. Then the switch is read again, because a
// Turn off can come while the call waits for the attach or the header (T15), and one Runtime.evaluate
// goes in the top session (no contextId: the top document, AM5), with no Runtime.enable (D18, INV J10).
//
// Recorded limits: a call with less than SCRIPT_TIMEOUT_MS + SCRIPT_GRACE_MS + SCRIPT_MARGIN_MS left
// waits only the time left less SCRIPT_MARGIN_MS and still gives NO_END, and one with SCRIPT_MARGIN_MS
// or less left sends no script and ends with timeout; and a retry unlink inside send (a new attach)
// counts toward the elapsed time of the -32603 reading.

import type { CdpSession } from "../cdp.js";
import { withCall, withinLimit } from "../cdp.js";
import { cutTo } from "../caps.js";
import { isEvaluateInternal, isNotByValue } from "../cdp_errors.js";
import { landedPage } from "../checks/pipeline.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, callTimeLeft, text, timeoutError } from "../dispatch.js";
import { scriptOffError } from "../page_scripts.js";
import { checkScript } from "../secrets.js";
import { pageScriptsOn } from "../store.js";
import type { PageHeader } from "../tab_read.js";

// The CDP timeout of the run of the script (D18).
const SCRIPT_TIMEOUT_MS = 10_000;
// Chrome ends a running script at its timeout with the CDP error -32603 "Internal error", not with
// exceptionDetails (verified 2026-12-03, Chrome 158.0.8127.108, INV J10: 1,007, 1,005, and 1,001 ms for
// a timeout of 1,000 ms). The handler timer, for a promise that the timeout does not cover (AM44), waits
// this much past the timeout, so Chrome's reply at the limit comes first.
const SCRIPT_GRACE_MS = 500;
// The time that the call keeps for its answer after the wait, as NETWORK_MARGIN_MS, so the call never
// ends with timeout because of the wait (spec 17.5, eval_js, item 3).
const SCRIPT_MARGIN_MS = 1_000;
// The cap of page.script, in code points, as the schema counts.
const SCRIPT_MAX = 20_000;
// The fixed texts of AM44.
const NOT_JSON = "The value is not JSON. Return JSON.stringify of a part of it.";
const NO_END = "The script did not end in 10 seconds.";

// The wait for the reply: the timeout and the grace, and never past the time left of the call less the
// margin. With less time left than that, the wait ends sooner and still gives NO_END (a recorded limit),
// and a wait of 0 or less sends no script (run).
export function scriptWaitMs(timeLeft: number): number {
  return Math.min(SCRIPT_TIMEOUT_MS + SCRIPT_GRACE_MS, timeLeft - SCRIPT_MARGIN_MS);
}

// A RemoteObject of the result or of a thrown value.
interface Remote {
  type?: string;
  value?: unknown;
  unserializableValue?: string;
  description?: string;
}

interface Reply {
  result?: Remote;
  exceptionDetails?: { text?: string; exception?: Remote };
}

type Answer = { tab_id: number; page: PageHeader & { script: string }; result: Record<string, never> };

// The exception text: the description of an object (an Error, with its stack). A thrown primitive gets
// Chrome's text ("Uncaught", "Uncaught (in promise)") and its value, so the model keeps the reason and
// can tell a throw from a returned value: a number has a description too ("42"), which alone reads as a
// return (from general knowledge of the CDP RemoteObject, not verified live).
function exceptionText({ text: uncaught = "", exception = {} }: NonNullable<Reply["exceptionDetails"]>): string {
  const { type, value, unserializableValue, description } = exception;
  if ((type === "object" || type === "function") && description !== undefined) return description;
  const shown = unserializableValue ?? (value === undefined ? description : JSON.stringify(value));
  return shown === undefined ? uncaught : `${uncaught} ${shown}`;
}

// The text of a reply (spec 17.5, eval_js, item 3; AM44, AM57): the exception text, Chrome's text of an
// unserializable value (NaN, -0, 12n), "undefined", or the JSON text of the value.
function scriptText({ result, exceptionDetails }: Reply): string {
  if (exceptionDetails !== undefined) return exceptionText(exceptionDetails);
  if (result?.unserializableValue !== undefined) return result.unserializableValue;
  return JSON.stringify(result?.value) ?? "undefined";
}

// A refusal of Chrome that ends the run with a fixed text (#527, AM44): a value that cannot go by value,
// and the internal error at or after the timeout. An earlier internal error, and each other refusal,
// throw on.
function refusalText(thrown: unknown, elapsed: number): string {
  if (thrown instanceof ToolError && isNotByValue(thrown.error)) return NOT_JSON;
  if (thrown instanceof ToolError && isEvaluateInternal(thrown.error) && elapsed >= SCRIPT_TIMEOUT_MS) return NO_END;
  throw thrown;
}

// The clock starts after the attach, so the time to a refusal is the time of the command. A late reply
// or refusal of a call that has its answer changes nothing. Both checks come after the attach, the last
// wait before the send: the switch, so a Turn off during the call runs no script (spec 17.5, eval_js,
// item 1), and the time left, because a script sent with no time for its reply runs on after NO_END,
// and a retry would run it twice.
async function run(call: ToolCall, session: CdpSession, tabId: number): Promise<string> {
  await session.ready(tabId);
  if (!(await pageScriptsOn())) throw new ToolError(scriptOffError());
  const wait = scriptWaitMs(callTimeLeft(call));
  if (wait <= 0) throw new ToolError(timeoutError("tool", call.tool));
  const params = {
    expression: text(call.args.script),
    returnByValue: true,
    awaitPromise: true,
    userGesture: false,
    timeout: SCRIPT_TIMEOUT_MS,
  };
  const sent = Date.now();
  const reply = session
    .send<Reply>(tabId, "Runtime.evaluate", params)
    .then(scriptText, (thrown: unknown) => refusalText(thrown, Date.now() - sent));
  if (await withinLimit(reply, wait)) return reply;
  reply.catch(() => undefined);
  return NO_END;
}

// The daemon checked the args: tab_id, and script of 1 to 10,000 characters, with no frame (AM5).
export const evalJs: ToolHandler = async (call) => {
  const tabId = call.args.tab_id as number;
  await checkScript(tabId);
  return withCall(call, async (session): Promise<Answer> => {
    const page = await landedPage(call, tabId);
    const script = cutTo(await run(call, session, tabId), SCRIPT_MAX);
    return { tab_id: tabId, page: { ...page, script }, result: {} };
  });
};
