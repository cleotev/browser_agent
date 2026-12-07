// eval_js: one Runtime.evaluate in the top document of an agent tab (spec 17.5, eval_js; plan D17,
// D18, AM5, AM44, AM57, AM80; #406, #527, #544, #548). The page header comes from one read of the tab
// before the script (landedPage), so a landed ask comes before the script runs, an allow does not run
// it twice, and the value belongs to the document that the header names.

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

// A call with less time left than the timeout, the grace, and the margin waits less and still gives
// NO_END (a recorded limit).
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

// Each check here comes after the attach, the last wait before the send.
async function run(call: ToolCall, session: CdpSession, tabId: number): Promise<string> {
  await session.ready(tabId);
  // The switch again: a Turn off can come while the call waits for the attach or the header, and then
  // no script runs (spec 17.5, eval_js, item 1; T15).
  if (!(await pageScriptsOn())) throw new ToolError(scriptOffError());
  // The secret check again: the calls of a tab run one at a time, but a commit is an event of Chrome,
  // so a history move of the person or of the page can come while the call waits for the attach or
  // the header (R7 (4)), and then no script runs (spec 17.5, eval_js, item 4; #544). A type_secret on
  // another tab of the client runs on the chain of that tab, so it can end during that wait too, and
  // this check sees it (#548).
  await checkScript(call.client, tabId);
  // With no time left for the reply, no script goes: it would run on after NO_END, and a retry would
  // run it twice.
  const wait = scriptWaitMs(callTimeLeft(call));
  if (wait <= 0) throw new ToolError(timeoutError("tool", call.tool));
  // No contextId, so the script runs in the top document (AM5), and no Runtime.enable (D18, INV J10).
  const params = {
    expression: text(call.args.script),
    returnByValue: true,
    awaitPromise: true,
    userGesture: false,
    timeout: SCRIPT_TIMEOUT_MS,
  };
  // The clock starts after the attach, so the elapsed time of a refusal is the time of the command. A
  // retry unlink inside send (a new attach) still counts toward it (a recorded limit).
  const sent = Date.now();
  const reply = session
    .send<Reply>(tabId, "Runtime.evaluate", params)
    .then(scriptText, (thrown: unknown) => refusalText(thrown, Date.now() - sent));
  if (await withinLimit(reply, wait)) return reply;
  // A late reply or refusal of a call that has its answer changes nothing.
  reply.catch(() => undefined);
  return NO_END;
}

// The daemon checked the args: tab_id, and script of 1 to 10,000 characters, with no frame (AM5).
export const evalJs: ToolHandler = async (call) => {
  const tabId = call.args.tab_id as number;
  await checkScript(call.client, tabId);
  return withCall(call, async (session): Promise<Answer> => {
    const page = await landedPage(call, tabId);
    const script = cutTo(await run(call, session, tabId), SCRIPT_MAX);
    return { tab_id: tabId, page: { ...page, script }, result: {} };
  });
};
