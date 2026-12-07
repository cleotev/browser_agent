// The one table from a chrome.debugger failure to a protocol error (spec 17.1,
// Tool details, item 5). It is pure, so that a test can drive every row with no
// Chrome. The two rows that need Chrome end in cdp.ts.

import type { ProtocolError } from "./proto.js";
import { RETRY_FIX, unknownTabError } from "./dispatch.js";

// "retry" asks for one attach and one more send. "lost" means that the session
// ended under the command, and only chrome.tabs.get can tell which error follows.
type Failure = ProtocolError | "retry" | "lost";

const POLICY_BLOCKS_PAGE: ProtocolError = {
  code: "policy_restricted",
  message: "An organization policy blocks the debugger on this page.",
  fix: "Tell the user that the organization's ExtensionSettings policy blocks this page.",
  source: "organization",
};

const POLICY_BLOCKS_SCREENSHOTS: ProtocolError = {
  code: "policy_restricted",
  message: "An organization policy blocks the debugger.",
  fix: "Tell the user that the organization's DisableScreenshots policy blocks the debugger.",
  source: "organization",
};

// Chromium's text for this rule names no policy, so the fix cannot name one.
const POLICY_BLOCKS_TARGET: ProtocolError = {
  code: "policy_restricted",
  message: "An organization policy blocks the debugger on this page.",
  fix: "Tell the user that an organization policy blocks the debugger on this page.",
  source: "organization",
};

const OTHER_DEBUGGER: ProtocolError = {
  code: "not_attachable",
  message: "Another debugger is attached to this tab.",
  fix: "Tell the user to close DevTools or the other debugger on this tab, then call again.",
  source: "builtin",
};

// tab_open and not navigate, because a tab with no debugger cannot navigate. tab_add gives
// its own fix in place of this one (isRestrictedPage, tools/tabAdd.ts).
const RESTRICTED_PAGE: ProtocolError = {
  code: "not_attachable",
  message: "Chrome does not allow the debugger on this page.",
  fix: "Call tab_open with an http or https url.",
  source: "builtin",
};

// A command on a frame session that is gone (spec 17.3, Reset).
const STALE_SESSION: ProtocolError = {
  code: "stale_ref",
  message: "The frame of this ref is gone.",
  fix: "Call read_page again.",
  source: "builtin",
};

// A ref or a cursor of an older table or document (spec 17.3, Refs, items 2 and 3).
// The message names nothing from the page.
const STALE_REF: ProtocolError = { ...STALE_SESSION, message: "The page changed since this ref was read." };

// A node with no layout box, or a point with no node (spec 17.3, Click, item 5). The
// act handler gives the fix with the ref (#131).
const NOT_VISIBLE: ProtocolError = {
  code: "bad_args",
  message: "The target is not visible.",
  fix: "Call read_page again.",
  source: "builtin",
};

// act dialog with no dialog open (spec 17.3, Dialogs, item 5). Chrome says "No dialog
// is showing" to Page.handleJavaScriptDialog with none (verified 2026-11-17, Chrome
// 157.0.8103.79, investigation I2 and I12), as when the person answered it first.
const NO_DIALOG: ProtocolError = {
  code: "bad_args",
  message: "No dialog is open.",
  fix: "No dialog is open. Call read_page.",
  source: "builtin",
};

// Chrome fills in the `*` of its texts, so a row is a substring and not the whole
// text (verified 2026-11-05 by a string search of the Chrome 156.0.8078.80
// framework binary). The two session rows are in the Chrome 157.0.8103.79 binary
// (string search, 2026-11-16): devtools_session.cc answers a message for an unknown
// session, and target_handler.cc answers a Target command. Which one
// chrome.debugger gives for a gone `sessionId` is from source, not tested live.
// The three DOM rows are from the Chromium source (inspector_dom_agent.cc), not
// tested live: a backend node id with no node, DOM.getBoxModel of a node with no
// layout, and DOM.getNodeForLocation at a point with no node.
const ROWS: ReadonlyArray<readonly [string, Failure | typeof unknownTabError]> = [
  ["Session with given id not found.", STALE_SESSION],
  ["No session with given id", STALE_SESSION],
  ["No node found for given backend id", STALE_REF],
  ["Could not compute box model.", NOT_VISIBLE],
  ["No node found at given location", NOT_VISIBLE],
  ["No dialog is showing", NO_DIALOG],
  ["Host access is restricted by policy.", POLICY_BLOCKS_PAGE],
  ["This page cannot be scripted due to an ExtensionsSettings policy.", POLICY_BLOCKS_PAGE],
  ["Screenshot capture is restricted by policy.", POLICY_BLOCKS_SCREENSHOTS],
  ["Screenshot capture is restricted on this target.", POLICY_BLOCKS_TARGET],
  ["No tab with given id", unknownTabError],
  ["Debugger is not attached", "retry"],
  ["Another debugger is already attached", OTHER_DEBUGGER],
  ["Detached while handling command.", "lost"],
  ["Cannot attach to this target.", RESTRICTED_PAGE],
  ["Cannot access a chrome:// URL", RESTRICTED_PAGE],
  ["Cannot access a chrome-extension:// URL", RESTRICTED_PAGE],
  ["Cannot access contents of", RESTRICTED_PAGE],
  ["The extensions gallery cannot be scripted.", RESTRICTED_PAGE],
  ["The New Tab Page cannot be scripted.", RESTRICTED_PAGE],
];

// Rows that hold for one CDP method only (#406, #527), because the text is generic or names a rule of
// that method. mapFailure reads them after ROWS, with its label. Each gives cdp_error with the source
// builtin and RETRY_FIX, so another caller of the method (the clipboard write) keeps its code and source.
// "Internal error" (-32603) is verified live: Chrome 158.0.8127.108 ended `while (true) {}` at its
// `timeout` with it (INV J10, 2026-12-03). The two by-value texts are from the V8 source
// (value-mirror.cc, toProtocolValue); gate row A9-value verified on 2026-12-04 that `window` and a
// cyclic object each meet one of them (Chrome 158.0.8127.108), not which one.
const EVALUATE_INTERNAL = "Chrome refused Runtime.evaluate with an internal error.";
const NOT_BY_VALUE = "Chrome refused Runtime.evaluate, because its value cannot go by value.";
const METHOD_ROWS: Readonly<Record<string, ReadonlyArray<readonly [string, string]>>> = {
  "Runtime.evaluate": [
    ["Internal error", EVALUATE_INTERNAL],
    ["Object reference chain is too long", NOT_BY_VALUE],
    ["Object couldn't be returned by value", NOT_BY_VALUE],
  ],
};

// A failure rejects with a plain string or with the protocol error as JSON. The
// parse comes first, so that a `data` field cannot match a row.
export function chromeText(thrown: unknown): string {
  const raw = thrown instanceof Error ? thrown.message : String(thrown);
  try {
    const parsed = JSON.parse(raw) as { message?: unknown } | null;
    if (typeof parsed?.message === "string") return parsed.message;
  } catch {
    // Not JSON, so the raw text is the plain form.
  }
  return raw;
}

// The message is fixed, because Chrome's own text cannot be shown to hold no page
// content (spec 17.1, MCP result).
function refused(label: string): ProtocolError {
  return {
    code: "cdp_error",
    message: `Chrome refused ${label}.`,
    fix: RETRY_FIX,
    source: "builtin",
  };
}

// `label` is "attach" or the CDP method.
export function mapFailure(thrown: unknown, tabId: number, label: string): Failure {
  const text = chromeText(thrown);
  for (const [needle, failure] of ROWS) {
    if (!text.includes(needle)) continue;
    return typeof failure === "function" ? failure(tabId) : failure;
  }
  const row = METHOD_ROWS[label]?.find(([needle]) => text.includes(needle));
  return row === undefined ? refused(label) : { ...refused(label), message: row[1] };
}

// Chrome says "Debugger is not attached to the tab with id: 5." when a session
// ended first, and the detach wanted exactly that end.
export function detachAccepted(thrown: unknown): boolean {
  return chromeText(thrown).includes("not attached");
}

export function staleSessionError(): ProtocolError {
  return { ...STALE_SESSION };
}

export function staleRefError(): ProtocolError {
  return { ...STALE_REF };
}

// The not-visible failure of a DOM command, which the act handler names with its ref.
export function isNotVisible(error: ProtocolError): boolean {
  return error.code === NOT_VISIBLE.code && error.message === NOT_VISIBLE.message;
}

export function noDialogError(): ProtocolError {
  return { ...NO_DIALOG };
}

export function isNoDialog(error: ProtocolError): boolean {
  return error.code === NO_DIALOG.code && error.message === NO_DIALOG.message;
}

// The refusal of a page that Chrome allows no debugger on, which tab_add names with its own fix.
export function isRestrictedPage(error: ProtocolError): boolean {
  return error.code === RESTRICTED_PAGE.code && error.message === RESTRICTED_PAGE.message;
}

// The internal error of Runtime.evaluate, which eval_js reads as the end of the script by its time
// limit when it comes at or after the timeout (#527), and else returns.
export function isEvaluateInternal(error: ProtocolError): boolean {
  return error.code === "cdp_error" && error.message === EVALUATE_INTERNAL;
}

// A value that Runtime.evaluate cannot return by value (AM44).
export function isNotByValue(error: ProtocolError): boolean {
  return error.code === "cdp_error" && error.message === NOT_BY_VALUE;
}

export function detachedError(tabId: number): ProtocolError {
  return {
    code: "debugger_detached",
    message: `The debugger was detached from tab ${tabId}.`,
    fix: "Ask the user whether to go on, then call again.",
    source: "builtin",
  };
}

// A drag in any window of the profile blocks tab strip changes (from source, not
// tested live). The text is in the Chrome 156 binary (verified 2026-11-05 by a
// string search).
export function tabStripBusy(thrown: unknown): boolean {
  return chromeText(thrown).includes("Tabs cannot be edited right now");
}

// cdp_error is the catch-all. user_has_control belongs to tab state `user`, and
// timeout means that a limit passed.
export function tabStripError(): ProtocolError {
  return {
    code: "cdp_error",
    message: "Chrome refused the tab change, because the tab strip cannot change now.",
    fix: "Ask the user to finish dragging a tab, then call again.",
    source: "builtin",
  };
}

export function tabGone(thrown: unknown): boolean {
  return chromeText(thrown).includes("No tab with id");
}

// Chrome's texts for a gone group and a gone window (verified 2026-11-17 by a string
// search of the Chrome 157.0.8103.79 framework binary).
export function groupGone(thrown: unknown): boolean {
  return chromeText(thrown).includes("No group with id");
}

export function windowGone(thrown: unknown): boolean {
  return chromeText(thrown).includes("No window with id");
}

// For a call with no tab id yet, as tabs.create.
export function stripFailure(thrown: unknown, label: string): ProtocolError {
  return tabStripBusy(thrown) ? tabStripError() : refused(label);
}

// For chrome.tabs and chrome.tabGroups, whose texts differ from the table's.
export function tabFailure(thrown: unknown, tabId: number, label: string): ProtocolError {
  return tabGone(thrown) ? unknownTabError(tabId) : stripFailure(thrown, label);
}
