// file_upload (spec 17.5, file_upload, items 4 to 7; plan D23 to D25, AM4, AM25; INV J7, J9; #404).
// The ref, its frame site (D24), and the disabled check come first (targetOf), then DOM.describeNode
// tells an <input type="file"> from another control. The protected prompt file_upload asks before any
// command that changes the page. An input gets DOM.setFileInputFiles with its node. Another control
// first gets the one file input that fileInputOf of target.ts finds for it (#554), and that input
// gets DOM.setFileInputFiles as an input ref does, with no click and no intercept, so it works in a
// tab that is not shown (Chrome opens no chooser there). A control with no single input
// gets the chooser intercept in the session of its node, the click of act (aim, protected step,
// click), the node of Page.fileChooserOpened within 2 s, and DOM.setFileInputFiles there; the
// intercept holds the chooser, so the file panel of macOS never opens (Q9). A click that opens no
// chooser in a tab that is not shown gets the fix that names the tab (#554). Each path runs in the
// steps of act (actOn), so the result is the act result after the quiet wait, with file {name, size}.
//
// The pipeline ran the steps before this handler: the owner, Stop, the state (user_has_control), the
// dialog, the block lists, and the top site. file_upload is in no list of dispatch.ts, so a dialog
// during the call ends it with dialog_open (endForDialog), and the intercept goes off at that end.
//
// The first step of the handler is the file access of the extension (spec 17.6, S16; #496): with
// "Allow access to file URLs" off the call ends with file_access_off, before the ref, the prompt,
// and each CDP command of file_upload.

import { fileNameOf } from "../caps.js";
import type { CdpSession } from "../cdp.js";
import { onFileChooser, withCall } from "../cdp.js";
import { need, protectedStep } from "../checks/pipeline.js";
import { fileUploadVerdict } from "../checks/protected.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, callTimeLeft, text, timeoutError } from "../dispatch.js";
import { clickAt } from "../input.js";
import type { DomNode, NodeRef } from "../locate.js";
import { attributesOf, describe } from "../locate.js";
import type { ProtocolError } from "../proto.js";
import { readTab } from "../tab_read.js";
import { fileInputOf } from "../target.js";
import type { Target } from "./act.js";
import { actOn, targetOf } from "./act.js";

const CHOOSER_MS = 2_000; // Spec 17.5, file_upload, item 4 (D23).
// The time that the call keeps for its answer after the chooser wait, as REPLAY_MARGIN_MS of
// console_read: a click that opened no chooser gives bad_args, not timeout.
const CHOOSER_MARGIN_MS = 1_000;
// Plan 7.2, failure 2: the fix of a path that Chrome refused.
const FILE_GONE_FIX = "Check that the file exists, then call file_upload again.";

// Plan 7.2, failure 3, with the fix of spec 17.5, file_upload, item 4, or in a tab that is not
// shown the fix that names the tab (spec 17.5, End and failure rules, item 2 (3); #554). The code
// stays bad_args.
function noChooserError(shown: boolean): ProtocolError {
  return {
    code: "bad_args",
    message: "The ref did not open a file chooser.",
    fix: shown
      ? "Use read_page with filter all to find the file input."
      : "The tab is not shown, so Chrome opened no file chooser. Ask the user to show the tab, or use hand_over.",
    source: "builtin",
  };
}

// The extension has no file access when the person turned off "Allow access to file URLs". Without
// it Chrome answers DOM.setFileInputFiles with "Not allowed" (spec 17.6, S16; the message of AM11).
function fileAccessOffError(): ProtocolError {
  return {
    code: "file_access_off",
    message: "the LBA extension has no access to file URLs",
    fix: 'Ask the user to turn on "Allow access to file URLs" for the LBA extension on the Extensions page of Chrome.',
    source: "builtin",
  };
}

// Shown unless Chrome says that the tab is not the selected tab of its window. A tab with no
// `active`, or a read that fails, counts as shown (#554).
function tabShown(tabId: number): Promise<boolean> {
  return readTab(tabId).then((tab) => tab.active !== false, () => true);
}

// An INPUT with the type file, in any case (as isDateTimeInput of locate.ts).
function isFileInput(node: DomNode): boolean {
  return text(node.nodeName).toUpperCase() === "INPUT" && attributesOf(node, "type").some((type) => type.toLowerCase() === "file");
}

// One file, the path that the daemon checked (J7), in the session of the node. A refusal of Chrome
// (plan 7.2, failure 2) is bad_args with the mapped message: Chrome's own text never goes out (spec
// 17.1, MCP result; cdp_errors.ts). Each other code, as stale_ref, stays.
async function setFiles(session: CdpSession, call: ToolCall, tabId: number, node: NodeRef): Promise<void> {
  try {
    await session.send(tabId, "DOM.setFileInputFiles", { files: [text(call.args.path)], backendNodeId: node.backendNodeId }, node.sessionId);
  } catch (thrown) {
    if (thrown instanceof ToolError && thrown.error.code === "cdp_error") {
      throw new ToolError({ ...thrown.error, code: "bad_args", fix: FILE_GONE_FIX });
    }
    throw thrown;
  }
}

// The node of the first chooser of the tab, or null at the limit, armed at the start of the click
// (INV J9 measured from there). The wait is CHOOSER_MS, at most the time left of the call less
// CHOOSER_MARGIN_MS; with no time left for the wait, no click goes, so no click can open a chooser
// after the intercept went off.
function chooserOf(call: ToolCall, tabId: number): { opened: Promise<NodeRef | null>; remove: () => void } {
  const limit = Math.min(CHOOSER_MS, callTimeLeft(call) - CHOOSER_MARGIN_MS);
  if (limit <= 0) throw new ToolError(timeoutError("tool", call.tool));
  let resolve!: (node: NodeRef | null) => void;
  const opened = new Promise<NodeRef | null>((done) => (resolve = done));
  const off = onFileChooser((event) => {
    if (event.tabId === tabId) resolve({ backendNodeId: event.backendNodeId, ...(event.sessionId === undefined ? {} : { sessionId: event.sessionId }) });
  });
  const timer = setTimeout(() => resolve(null), limit);
  return {
    opened,
    remove: () => {
      off();
      clearTimeout(timer);
    },
  };
}

// A control (D23): the click of act with each check, the chooser, and the file to its node, which
// is in the session of the event.
async function viaChooser(session: CdpSession, call: ToolCall, tabId: number, target: Target): Promise<void> {
  const { at, node } = await target.aim(session);
  await protectedStep(session, call, [node]);
  const chooser = chooserOf(call, tabId);
  try {
    await clickAt(session, tabId, at, { button: "left", clicks: 1, modifiers: 0 });
    const opened = await chooser.opened;
    if (opened === null) throw new ToolError(noChooserError(await tabShown(tabId)));
    await setFiles(session, call, tabId, opened);
  } finally {
    chooser.remove();
  }
}

// The daemon sends tab_id, ref, path (resolved), shown, size, and quiet_ms. The input path has no
// aim and no protected step: it sends no input event, and the prompt file_upload is the word
// of the person for that file. The lookup of a control runs after the prompt, so the send that ends
// with the prompt sends only DOM.describeNode (spec 18.1). The click path runs the click of act with
// each check, inside the intercept in the session of the control. The file access check is an
// extension API and the first line here, so a refused call sends no command of its own, and on a
// tab with a mark the attach of withCall still comes before it (spec 17.3, Dialogs, item 17).
export const fileUpload: ToolHandler = (call) =>
  withCall(call, async (session) => {
    if (!(await chrome.extension.isAllowedFileSchemeAccess())) throw new ToolError(fileAccessOffError());
    const tabId = call.args.tab_id as number;
    const target = await targetOf(call, call.args);
    const node = target.node as NodeRef; // ref is required, so the target has its node.
    const input = isFileInput(await describe(session, tabId, node));
    await need(call, await fileUploadVerdict(call));
    const body = await actOn(session, call, async () => {
      const found = input ? node : await fileInputOf(session, tabId, node);
      if (found !== undefined) return setFiles(session, call, tabId, found);
      return session.withIntercept(tabId, () => viaChooser(session, call, tabId, target), node.sessionId);
    });
    const file = { name: fileNameOf(text(call.args.path)), size: call.args.size as number };
    return { ...body, result: { ...body.result, file } };
  });
