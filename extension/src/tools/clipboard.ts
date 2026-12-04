// clipboard (spec 17.5, clipboard and the chords, items 1 and 2; plan D31, D32, D36, AM64; #528).
// write runs navigator.clipboard.writeText through Runtime.evaluate inside focus emulation, with
// no prompt and no enable of the domain. read asks the person first (clipboardVerdict, the rule
// clipboard_read, Q6), and after an allow the offscreen document reads the system clipboard
// (clipboard_read.ts): no CDP command and no focus emulation. The text of a write is only in the
// expression; no store, ring entry, or response holds it. A refusal of Chrome gives
// clipboard_denied. A rejected offscreen read throws on to dispatch (cdp_error, RETRY_FIX).
//
// Both ops run in withCall, so a tab with a mark gives dialog_open before the prompt of a read,
// as for each tab tool. A read on a tab with no mark attaches nothing.

import type { CdpSession } from "../cdp.js";
import { withCall } from "../cdp.js";
import { landedPage, need } from "../checks/pipeline.js";
import { clipboardVerdict } from "../checks/protected.js";
import { readClipboard } from "../clipboard_read.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, advance, callOpen, text } from "../dispatch.js";
import type { ProtocolError } from "../proto.js";
import type { PageHeader } from "../tab_read.js";

// The cap of page.clipboard (spec 17.5, clipboard, item 2), in code points, as the schema counts.
export const CLIPBOARD_MAX = 20_000;

// The texts of spec 17.5, Error codes (D36).
function clipboardDeniedError(): ProtocolError {
  return {
    code: "clipboard_denied",
    message: "Chrome did not give the clipboard to the page.",
    fix: "Use hand_over so that the person can copy or paste.",
    source: "builtin",
  };
}

type Done = { tab_id: number; page: PageHeader & { clipboard?: string }; result: { ok: true } };

// The page header comes after the effect, as for record_gif and form_fill, so a result goes out
// only with a header that passed the rules for the site where the call landed.
async function write(session: CdpSession, call: ToolCall, tabId: number): Promise<Done> {
  const expression = `navigator.clipboard.writeText(${JSON.stringify(text(call.args.text))})`;
  const params = { expression, awaitPromise: true, userGesture: true, returnByValue: true };
  const reply = await session.withFocus(tabId, () => session.send<{ exceptionDetails?: unknown }>(tabId, "Runtime.evaluate", params));
  if (reply.exceptionDetails !== undefined) throw new ToolError(clipboardDeniedError());
  return { tab_id: tabId, page: await landedPage(call, tabId), result: { ok: true } };
}

// The text is cut at a code point border, with no ellipsis, so it keeps the schema cap.
async function read(call: ToolCall, tabId: number): Promise<Done> {
  await need(call, await clipboardVerdict(call));
  const { ok, text: value } = await readClipboard(() => callOpen(call));
  if (!ok) throw new ToolError(clipboardDeniedError());
  const page = await landedPage(call, tabId);
  return { tab_id: tabId, page: { ...page, clipboard: value.slice(0, advance(value, 0, CLIPBOARD_MAX)) }, result: { ok: true } };
}

// The daemon sends only `read` or `write`, and `text` only with `write`.
export const clipboard: ToolHandler = (call) =>
  withCall(call, (session) => {
    const tabId = call.args.tab_id as number;
    return call.args.op === "write" ? write(session, call, tabId) : read(call, tabId);
  });
