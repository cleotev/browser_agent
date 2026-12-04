// The step `state` of the pipeline (spec 17.4, Order of the checks, step 3; D57): a tab in
// the state `user` refuses act, navigate, and tab_close with user_has_control (#254). The
// inner secret_site takes the steps of an act (spec 17.4, Secrets), and form_fill changes a
// page as an act does (spec 17.5, Rules for each P1 tool, item 1). clipboard reads or changes the
// system clipboard for an agent tab, so the state user refuses both ops (#416). eval_js runs page
// script, so the state user refuses it (#406). file_upload gives a file to a page, so the state user
// refuses it (#404). The read tools, and hand_over and wait_for, pass, so a second hand_over gives the
// same result and a wait for user_done can run.

import type { ProtocolError } from "../proto.js";
import { safetyOf } from "../tab_safety.js";
import type { Check } from "./pipeline.js";

const STATE_TOOLS = ["act", "navigate", "tab_close", "secret_site", "form_fill", "clipboard", "eval_js", "file_upload"];

// The texts of spec 17.4, Error codes.
function userHasControlError(): ProtocolError {
  return {
    code: "user_has_control",
    message: "The user has control of this tab.",
    fix: "Call `wait_for` with `until: user_done`.",
    source: "builtin",
  };
}

export const stateCheck: Check = async ({ call, tabId }) => {
  if (tabId === null || !STATE_TOOLS.includes(call.tool)) return null;
  return (await safetyOf(tabId)).state === "user" ? { error: userHasControlError() } : null;
};
