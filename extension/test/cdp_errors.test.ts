import assert from "node:assert/strict";
import { test } from "node:test";
import {
  chromeText,
  detachAccepted,
  detachedError,
  groupGone,
  isEvaluateInternal,
  isNotByValue,
  isNotVisible,
  mapFailure,
  tabFailure,
  tabGone,
  tabStripBusy,
  tabStripError,
  windowGone,
} from "../dist/cdp_errors.js";
import { chromeFailure, DETACHED_TEXT, notAttachedText, TAB_STRIP_TEXT } from "./support.ts";

const TAB = 5;
const RETRY_FIX = "Call the tool again. If it fails again, tell the user.";

const POLICY_PAGE = {
  code: "policy_restricted",
  message: "An organization policy blocks the debugger on this page.",
  fix: "Tell the user that the organization's ExtensionSettings policy blocks this page.",
  source: "organization",
};
const OTHER_DEBUGGER = {
  code: "not_attachable",
  message: "Another debugger is attached to this tab.",
  fix: "Tell the user to close DevTools or the other debugger on this tab, then call again.",
  source: "builtin",
};
const RESTRICTED_PAGE = {
  code: "not_attachable",
  message: "Chrome does not allow the debugger on this page.",
  fix: "Call tab_open with an http or https url.",
  source: "builtin",
};
const STALE_REF = {
  code: "stale_ref",
  message: "The page changed since this ref was read.",
  fix: "Call read_page again.",
  source: "builtin",
};
const NOT_VISIBLE = {
  code: "bad_args",
  message: "The target is not visible.",
  fix: "Call read_page again.",
  source: "builtin",
};
const NO_DIALOG = {
  code: "bad_args",
  message: "No dialog is open.",
  fix: "No dialog is open. Call read_page.",
  source: "builtin",
};
const UNKNOWN_TAB = {
  code: "unknown_tab",
  message: `tab ${TAB} is not in this client's agent tab set`,
  fix: "Call tab_open to get a new tab.",
  source: "builtin",
};

function refused(label: string) {
  return {
    code: "cdp_error",
    message: `Chrome refused ${label}.`,
    fix: RETRY_FIX,
    source: "builtin",
  };
}

// Each row of the table and the fallback, with Chrome's text after it fills in the `*`.
const ROWS: [string, unknown][] = [
  ["Host access is restricted by policy.", POLICY_PAGE],
  [
    "Screenshot capture is restricted by policy.",
    {
      code: "policy_restricted",
      message: "An organization policy blocks the debugger.",
      fix: "Tell the user that the organization's DisableScreenshots policy blocks the debugger.",
      source: "organization",
    },
  ],
  [`No tab with given id ${TAB}.`, UNKNOWN_TAB],
  [notAttachedText(TAB), "retry"],
  [`Another debugger is already attached to the tab with id: ${TAB}.`, OTHER_DEBUGGER],
  [DETACHED_TEXT, "lost"],
  ["Cannot attach to this target.", RESTRICTED_PAGE],
  ["Cannot access a chrome:// URL", RESTRICTED_PAGE],
  ["The extensions gallery cannot be scripted.", RESTRICTED_PAGE],
  ["The New Tab Page cannot be scripted.", RESTRICTED_PAGE],
  ["Cannot access a chrome-extension:// URL of different extension", RESTRICTED_PAGE],
  [
    "Cannot access contents of the page. Extension manifest must request permission to access the respective host.",
    RESTRICTED_PAGE,
  ],
  [
    'Cannot access contents of url "devtools://devtools/x". Extension manifest must request permission to access this host.',
    RESTRICTED_PAGE,
  ],
  ["Inspected target navigated or closed", refused("attach")],
  ["No node found for given backend id", STALE_REF],
  ["Could not compute box model.", NOT_VISIBLE],
  ["No node found at given location", NOT_VISIBLE],
  ["No dialog is showing", NO_DIALOG],
  ["This page cannot be scripted due to an ExtensionsSettings policy.", POLICY_PAGE],
  [
    "Screenshot capture is restricted on this target.",
    {
      code: "policy_restricted",
      message: "An organization policy blocks the debugger on this page.",
      fix: "Tell the user that an organization policy blocks the debugger on this page.",
      source: "organization",
    },
  ],
];

const FORMS: [string, (text: string) => unknown][] = [
  ["plain", (text) => chromeFailure(text, "plain")],
  ["JSON", (text) => chromeFailure(text, "json")],
];

for (const [text, want] of ROWS) {
  for (const [form, make] of FORMS) {
    const name = typeof want === "string" ? want : (want as { code: string }).code;
    test(`${text} as ${form} maps to ${name}`, () => {
      assert.deepEqual(mapFailure(make(text), TAB, "attach"), want);
    });
  }
}

test("JSON wins over the outer text", () => {
  const thrown = new Error(JSON.stringify({ message: "No tab with given id 5.", note: "x" }));
  assert.equal(chromeText(thrown), "No tab with given id 5.");
  assert.deepEqual(mapFailure(thrown, TAB, "attach"), UNKNOWN_TAB);
});

test("a JSON field other than message cannot match a row", () => {
  const thrown = new Error(
    JSON.stringify({ message: "Some refusal", data: "Host access is restricted by policy." }),
  );
  assert.deepEqual(mapFailure(thrown, TAB, "Page.navigate"), refused("Page.navigate"));
});

test("bad JSON falls back to the plain text", () => {
  const text = '{"message": "Cannot attach to this target."';
  assert.equal(chromeText(new Error(text)), text);
  assert.deepEqual(mapFailure(new Error(text), TAB, "attach"), RESTRICTED_PAGE);
});

test("JSON with no string message falls back to the plain text", () => {
  for (const text of ['{"message": 7}', '{"code": -32000}', "null", "7", '"text"', "[]"]) {
    assert.equal(chromeText(new Error(text)), text);
    assert.deepEqual(mapFailure(new Error(text), TAB, "attach"), refused("attach"));
  }
});

test("an empty message gives cdp_error", () => {
  assert.deepEqual(mapFailure(new Error(""), TAB, "attach"), refused("attach"));
  const emptyJson = new Error(JSON.stringify({ message: "" }));
  assert.deepEqual(mapFailure(emptyJson, TAB, "attach"), refused("attach"));
});

test("a thrown string maps as a plain form", () => {
  assert.equal(mapFailure(DETACHED_TEXT, TAB, "attach"), "lost");
});

test("a thrown undefined gives cdp_error", () => {
  assert.deepEqual(mapFailure(undefined, TAB, "attach"), refused("attach"));
});

test("detach accepts not attached in both forms, including the tab id form", () => {
  const texts = ["Debugger is not attached.", notAttachedText(TAB)];
  for (const text of texts) {
    for (const [, make] of FORMS) assert.equal(detachAccepted(make(text)), true, text);
  }
});

test("detach does not accept other text", () => {
  for (const text of ["", "Cannot attach to this target.", "No tab with given id 5."]) {
    for (const [, make] of FORMS) assert.equal(detachAccepted(make(text)), false, text);
  }
});

test("cdp_error holds the label and no Chrome text", () => {
  const secret = "Node holds the page text hunter2";
  for (const [, make] of FORMS) {
    const failure = mapFailure(make(secret), TAB, "DOM.getBoxModel");
    assert.deepEqual(failure, refused("DOM.getBoxModel"));
    assert.doesNotMatch(JSON.stringify(failure), /hunter2/);
  }
});

test("detachedError names the tab and tells the model to ask the user", () => {
  assert.deepEqual(detachedError(TAB), {
    code: "debugger_detached",
    message: `The debugger was detached from tab ${TAB}.`,
    fix: "Ask the user whether to go on, then call again.",
    source: "builtin",
  });
});

test("tabGone matches Chrome's text in both forms and no other", () => {
  for (const [, make] of FORMS) {
    assert.equal(tabGone(make(`No tab with id: ${TAB}.`)), true);
    assert.equal(tabGone(make("No group with id: 9.")), false);
  }
});

test("groupGone matches Chrome's text in both forms and no other", () => {
  for (const [, make] of FORMS) {
    assert.equal(groupGone(make("No group with id: 9.")), true);
    for (const text of [`No tab with id: ${TAB}.`, "No window with id: 2.", TAB_STRIP_TEXT]) {
      assert.equal(groupGone(make(text)), false, text);
    }
  }
});

test("windowGone matches Chrome's text in both forms and no other", () => {
  for (const [, make] of FORMS) {
    assert.equal(windowGone(make("No window with id: 2.")), true);
    for (const text of [`No tab with id: ${TAB}.`, "No group with id: 9.", TAB_STRIP_TEXT]) {
      assert.equal(windowGone(make(text)), false, text);
    }
  }
});

test("tabStripBusy matches Chrome's text in both forms", () => {
  for (const [, make] of FORMS) assert.equal(tabStripBusy(make(TAB_STRIP_TEXT)), true);
});

test("tabStripBusy does not match other text", () => {
  const texts = ["", `No group with id: 7.`, "Grouping is not supported by tabs in this window."];
  for (const text of texts) {
    for (const [, make] of FORMS) assert.equal(tabStripBusy(make(text)), false, text);
  }
});

test("tabStripError asks the user to finish the drag", () => {
  assert.deepEqual(tabStripError(), {
    code: "cdp_error",
    message: "Chrome refused the tab change, because the tab strip cannot change now.",
    fix: "Ask the user to finish dragging a tab, then call again.",
    source: "builtin",
  });
});

const TAB_FAILURES: [string, unknown][] = [
  [`No tab with id: ${TAB}.`, UNKNOWN_TAB],
  ["No group with id: 7.", refused("tabs.group")],
  ["Grouping is not supported by tabs in this window.", refused("tabs.group")],
  ["", refused("tabs.group")],
];

for (const [text, want] of TAB_FAILURES) {
  for (const [form, make] of FORMS) {
    test(`tabFailure of "${text}" as ${form} maps to ${(want as { code: string }).code}`, () => {
      assert.deepEqual(tabFailure(make(text), TAB, "tabs.group"), want);
    });
  }
}

test("tabFailure holds the label and no Chrome text", () => {
  const failure = tabFailure(new Error("hunter2"), TAB, "tabs.group");
  assert.doesNotMatch(JSON.stringify(failure), /hunter2/);
});

test("tabFailure gives the drag error for a busy tab strip", () => {
  const thrown = chromeFailure(TAB_STRIP_TEXT);
  assert.deepEqual(tabFailure(thrown, TAB, "tabs.group"), tabStripError());
});

test("no message or fix names a file, a path, or a list", () => {
  const errors = [
    detachedError(TAB),
    tabStripError(),
    ...ROWS.map(([text]) => mapFailure(new Error(text), TAB, "attach")).filter(
      (failure) => typeof failure !== "string",
    ),
  ];
  for (const { message, fix } of errors) {
    for (const text of [message, fix]) {
      assert.doesNotMatch(text, /\.\w{2,4}\b/, "a file name");
      assert.doesNotMatch(text, /\w\/\w|^\/|:\/\//, "a path");
      assert.doesNotMatch(text, /\b\w*list\b|_hosts\b/i, "a list name");
    }
  }
});

test("isNotVisible takes the not-visible failure only, not the act error that names a ref", () => {
  assert.equal(isNotVisible(mapFailure(chromeFailure("Could not compute box model.", "json"), TAB, "DOM.getBoxModel") as any), true);
  assert.equal(isNotVisible({ ...NOT_VISIBLE, message: "e1 is not visible." } as any), false);
  assert.equal(isNotVisible(STALE_REF as any), false);
});

// The method rows of #406 and #527: "Internal error" is the generic JSON-RPC text, so it, and the
// two by-value texts, map to a named message only for Runtime.evaluate, with the code, fix, and
// source of each other refusal.
const EVALUATE_INTERNAL = "Chrome refused Runtime.evaluate with an internal error.";
const NOT_BY_VALUE = "Chrome refused Runtime.evaluate, because its value cannot go by value.";
const METHOD_TEXTS: [string, unknown, string][] = [
  ["Internal error", new Error(JSON.stringify({ code: -32603, message: "Internal error" })), EVALUATE_INTERNAL],
  ["Internal error", chromeFailure("Internal error", "plain"), EVALUATE_INTERNAL],
  ["Object reference chain is too long", chromeFailure("Object reference chain is too long", "json"), NOT_BY_VALUE],
  ["Object reference chain is too long", chromeFailure("Object reference chain is too long", "plain"), NOT_BY_VALUE],
  ["Object couldn't be returned by value", chromeFailure("Object couldn't be returned by value", "json"), NOT_BY_VALUE],
  ["Object couldn't be returned by value", chromeFailure("Object couldn't be returned by value", "plain"), NOT_BY_VALUE],
];

test("the rows of Runtime.evaluate hold only for that method", () => {
  for (const [text, thrown, message] of METHOD_TEXTS) {
    const failure = mapFailure(thrown, TAB, "Runtime.evaluate") as any;
    assert.deepEqual(failure, { ...refused("Runtime.evaluate"), message }, text);
    assert.equal(isEvaluateInternal(failure), message === EVALUATE_INTERNAL, text);
    assert.equal(isNotByValue(failure), message === NOT_BY_VALUE, text);
    for (const label of ["Page.navigate", "attach"]) {
      const other = mapFailure(thrown, TAB, label) as any;
      assert.deepEqual(other, refused(label), `${text} for ${label}`);
      assert.equal(isEvaluateInternal(other), false, `${text} for ${label}`);
      assert.equal(isNotByValue(other), false, `${text} for ${label}`);
    }
  }
  const plain = mapFailure(chromeFailure("Some other refusal", "json"), TAB, "Runtime.evaluate") as any;
  assert.deepEqual(plain, refused("Runtime.evaluate"));
  assert.equal(isEvaluateInternal(plain), false);
  assert.equal(isNotByValue(plain), false);
});
