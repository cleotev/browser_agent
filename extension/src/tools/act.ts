// act: the one entry of every action (spec 17.3, Order in the extension, Click, Quiet
// wait, and Results, item 3). The checks of the pipeline ran the owner check, the dialog
// state, and the site permission of the top site. Here come the ref, the rule for a frame
// session with no URL yet (unknownFrame) and the site permission of its frame (spec 17.4, Site
// permission, item 5), focus emulation around the steps and the quiet wait, the protected check of a press after the aim (spec 17.4, Protected
// actions; #255) and of Enter, Space, a newline, and a key with a point (#256) or a type with a
// point (#620), the copy check and
// the paste prompt of the clipboard chords of key (#419), and the result.
// This build has the mouse actions, type and key (#133), scroll, select, and drag (#134),
// dialog, and type_secret (#259). A dialog ends every action at once (spec 17.3, Dialogs).
// form_fill (#403, formFill.ts) runs the checks and the fills of type, select, and type_secret
// through the exports of this module, so both tools run one code.

import { checkCaptcha } from "../captcha.js";
import type { CdpSession } from "../cdp.js";
import { withCall } from "../cdp.js";
import { detachedError, isNoDialog, noDialogError, staleSessionError } from "../cdp_errors.js";
import { refuseLanded } from "../checks/block.js";
import { need, protectedStep } from "../checks/pipeline.js";
import { chordOp, keyStep, noFocusVerdict, pasteVerdict } from "../checks/protected.js";
import { frameSite, landedOk, passes } from "../checks/site.js";
import { dialogClosed, dialogOf, keepReply, raceDialog, takeReply } from "../dialog.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, text } from "../dispatch.js";
import type { MouseButton, Point } from "../input.js";
import { clickAt, dragTo, modifierMask, wheelAt, wheelSteps } from "../input.js";
import type { ClipboardOp } from "../keys.js";
import { commandsOf, insertWhole, keyOf, onMac, pressKey, pressText, selectAll, typeAheadLeft, typeText } from "../keys.js";
import type { DomNode, HitNode, NodeRef, Viewport } from "../locate.js";
import { DATE_TIME_TYPES, IFRAME_ROLE, WHEEL_PAUSE_MS, aimPoint, aimRef, attributeOf, attributesOf, collapse, describe, isDateTimeInput, optionsOf, scrollRef, viewportOf } from "../locate.js";
import { newTabOf } from "../new_tab.js";
import type { ItemState, ProtocolError } from "../proto.js";
import type { QuietResult } from "../quiet.js";
import type { TargetNode } from "../target.js";
import { nodeKey } from "../target.js";
import { closingWait, quietMark, runSteps, withDialog } from "../quiet.js";
import type { CopyNodes, Secret } from "../secrets.js";
import { checkSites, isPasswordKey, maskedRecord, noSecretError, passwordKeyError, readMask, refuseSecretCopy, takeAttempt, takeSecret } from "../secrets.js";
import type { FieldKind } from "../tab_safety.js";
import { markSecretTyped, maskNode } from "../tab_safety.js";
import type { Shot } from "../tab_state.js";
import { frameOf, frameSession, hasFrameSessions, sessionOfFrame, shotOf, stateOf } from "../tab_state.js";
import { ownedTab, pageHeader } from "../tab_read.js";
import type { AXNode, NameSource, UnitTree } from "../tree.js";
import { NO_MASK, currentNode, cutValue, hasState, mayBeCut, namesIn, nodeOf, pageItems, readNodes, resolveRef, rowOf, shownName, tableOf } from "../tree.js";

export const ACT_ITEMS = 20; // At most, with page_changed (spec 17.3, Results, item 3).

export type ActBody = {
  tab_id: number;
  page: Record<string, unknown>;
  result: Record<string, unknown>;
};

export type ActStep = (session: CdpSession, call: ToolCall) => Promise<ActBody>;

// The `method` of an act result (spec 17.3, Results, item 3). The I8 record confirms
// type-ahead, so `script` never comes (the record of #134).
type ActMethod = "fallback" | "keys";

// A target after the checks that send nothing (targetOf). A ref has its node, role, states,
// and frame from the tree, and a point has none of them. `aim` runs inside focus emulation
// and gives the page point and the node there: the ref node, or the node of the hit
// test of a point. `moved` is true when the aim scrolled the page. form_fill takes it for each
// field (formFill.ts).
export interface Target {
  ref?: string;
  role?: string;
  state?: readonly ItemState[];
  node?: NodeRef;
  frameId?: string;
  aim(session: CdpSession): Promise<{ at: Point; node: TargetNode; moved: boolean }>;
}

// A ref after the checks that send nothing: the ref, and the checks of its frame. `frameId` is
// the frame of a node below the top document, for the site keys of secret_site (#259).
interface RefTarget {
  ref: string;
  role: string;
  state: readonly ItemState[];
  node: NodeRef;
  frameId?: string;
}

function disabledError(ref: string): ProtocolError {
  return {
    code: "bad_args",
    message: `${ref} is disabled.`,
    fix: `${ref} is disabled. Call wait_for with until ref, then act again.`,
    source: "builtin",
  };
}

// A point outside the last screenshot (spec 17.3, Tool inputs, field rule 2).
function outsideImageError(shot: Shot): ProtocolError {
  return {
    code: "bad_args",
    message: "The point is outside the last screenshot.",
    fix: `Use a point inside the screenshot of ${shot.width} by ${shot.height} pixels.`,
    source: "builtin",
  };
}

function noActionError(action: string): ProtocolError {
  const names = Object.keys(ACTIONS);
  return {
    code: "cdp_error",
    message: `no handler for act action ${JSON.stringify(action)}`,
    fix: `Use act with ${names.slice(0, -1).join(", ")}, or ${names.at(-1)}.`,
    source: "builtin",
  };
}

// A frame whose site is not known yet (spec 17.4, Migration, item 5 (2)): the root of a frame
// session with no URL in the frame map, as between a Target.attachedToTarget with an empty url
// and its Target.targetInfoChanged (spec 17.3, Frames). Such a frame is in another process, so
// the rule of A3 (the site of the nearest parent with a network URL, siteOfFrame) does not hold
// for it, and an act on it gives stale_ref before any input. A same-process frame with no URL
// has no session of its own and keeps A3, and a frame that is not in the frame map and is no
// session root is on the top site (spec 17.4, Site permission, item 11 (4)): the top frame of a
// tab attached after its load is not in the map either, and a hit test names it.
function unknownFrame(tabId: number, frameId: string): boolean {
  return sessionOfFrame(tabId, frameId) !== undefined && !frameOf(tabId, frameId)?.url;
}

// The site permission of the frame of a target (D22, D23), after the rule of unknownFrame.
// The top page passed the step `site` of the pipeline. A frame site with no answer ends the
// call with its prompt, or passes on a grant of the call (`need`), before any input.
async function checkFrame(call: ToolCall, frameId: string | undefined): Promise<void> {
  if (frameId === undefined) return;
  const tabId = call.args.tab_id as number;
  if (unknownFrame(tabId, frameId)) throw new ToolError(staleSessionError());
  await need(call, await frameSite(tabId, frameId));
}

// D42: a point is in the pixels of the last screenshot of the current document, else
// in CSS pixels of the viewport. The daemon checks that x and y are numbers.
export function cssPoint(tabId: number, point: unknown): Point {
  const { x, y } = point as Point;
  const shot = shotOf(tabId);
  if (shot === undefined) return { x, y };
  if (x >= shot.width || y >= shot.height) throw new ToolError(outsideImageError(shot));
  return { x: x / shot.scale, y: y / shot.scale };
}

// The target of an action (spec 17.3, Order in the extension). The ref, the checks of
// its frame, and the disabled check (D44) come now, before focus emulation, unless
// `checkDisabled` is false because the caller runs it later; the point rule of D42 too.
// `aim` finds the page point inside the focus: the box, the scroll, and the hit test
// for a ref, and the viewport check, the hit test, and the checks of the hit frame for a
// point. The hit node of a point is marked, so the protected check runs its rules on it and
// on its nearest parent with a name (D35). The daemon sends exactly one of ref and point.
// `args` holds the target, which is the `to_ref` or the `to_point` of a drag for its second
// end, or the `ref` of a field of form_fill.
export async function targetOf(call: ToolCall, args: Record<string, unknown>, { checkDisabled = true } = {}): Promise<Target> {
  const tabId = call.args.tab_id as number;
  if (typeof args.ref === "string") {
    const target = await refTarget(call, args.ref);
    const { ref, node } = target;
    if (checkDisabled && target.state.includes("disabled")) throw new ToolError(disabledError(ref));
    return { ...target, aim: async (session) => ({ ...(await aimRef(session, tabId, ref, node)), node }) };
  }
  const point = cssPoint(tabId, args.point);
  return {
    aim: async (session) => ({ at: point, node: { ...(await pointNode(session, call, point)), point: true }, moved: false }),
  };
}

// The ref of the stored tree (stale_ref), then the checks of its frame (checkFrame): stale_ref
// for a frame session with no URL yet, and the site of the frame. secret_site runs the same
// checks as the act after it (spec 17.4, Secrets, item 2).
export async function refTarget(call: ToolCall, ref: string): Promise<RefTarget> {
  const target = resolveRef(call.args.tab_id as number, ref);
  await checkFrame(call, target.frameId);
  const { frameId } = target;
  return {
    ref,
    role: target.role,
    state: target.state,
    node: { sessionId: target.sessionId, backendNodeId: target.backendNodeId },
    ...(frameId === undefined ? {} : { frameId }),
  };
}

// The frames of the node at a point that get a frame site: the root of its frame session (the
// top session has none), which gives stale_ref when the session is gone or its URL is not known
// yet (unknownFrame), and the frame that the hit test names when it is another frame below the
// top document. A same-process frame has no session of its own, so only the hit test names it
// (spec 17.4, Site permission, item 11 (8)).
function hitFrames(tabId: number, hit: HitNode): string[] {
  const frames: string[] = [];
  if (hit.sessionId !== undefined) {
    const frame = frameSession(tabId, hit.sessionId);
    if (frame === undefined || unknownFrame(tabId, frame.frameId)) throw new ToolError(staleSessionError());
    frames.push(frame.frameId);
  }
  const named = hit.frameId;
  if (named !== undefined && named !== stateOf(tabId)?.topFrameId && !frames.includes(named)) frames.push(named);
  return frames;
}

// A point in CSS pixels of the viewport: the viewport check, the hit test, and the
// checks of the frames there (spec 17.3, Click, record item 12). It gives the hit node.
async function pointNode(session: CdpSession, call: ToolCall, point: Point, view?: Viewport): Promise<NodeRef> {
  const tabId = call.args.tab_id as number;
  const hit = await aimPoint(session, tabId, point, view);
  for (const frameId of hitFrames(tabId, hit)) await need(call, await frameSite(tabId, frameId));
  return hit;
}

// The frames pass with no new prompt: each has no ask, or a grant of this call.
async function framesPass(call: ToolCall, frameIds: string[]): Promise<boolean> {
  const tabId = call.args.tab_id as number;
  const verdicts = await Promise.all(frameIds.map((frameId) => frameSite(tabId, frameId)));
  return verdicts.every((verdict) => passes(call, verdict));
}

// A wheel step of a scroll by dx and dy after the first: the checks of the point again, with
// no new prompt, because wheel steps went out already and a send after an answer would
// scroll again. False ends the scroll before the step, and the next scroll asks at its first
// step (spec 17.4, Site permission, item 11 (9)).
async function wheelGoesOn(session: CdpSession, call: ToolCall, at: Point): Promise<boolean> {
  const tabId = call.args.tab_id as number;
  return framesPass(call, hitFrames(tabId, await aimPoint(session, tabId, at)));
}

// Spec 17.3, Results, item 3. With page_changed, the page block holds at most
// ACT_ITEMS interactive items of the stored tree and `more_cursor` past them. The
// generation stays when only the hash of the quiet wait changed (#521). A
// dialog that ended the quiet wait gives `dialog` and the page dialog. A tab that the
// action opened gives `new_tab` (spec 17.3, New tabs). `method` is the method of the
// steps, when they name one. A page on a site with no answer and no grant of this call
// shows no items and no `more_cursor` (R6): the header keeps its URL and title, and the
// next read asks. A page on a blocked site gives site_blocked (spec 17.4, Policy files and
// block lists, item 13 (5)). A changed page gets the CAPTCHA check on its stored tree, and a
// match starts the handover inside this call, with no change to the result (D62). The items
// show a masked field as `***` (spec 17.4, Secrets, item 10).
export async function actResult(call: ToolCall, tabId: number, quiet: QuietResult, method?: ActMethod): Promise<ActBody> {
  const table = quiet.pageChanged ? tableOf(tabId) : undefined;
  if (quiet.pageChanged && table === undefined) throw new ToolError(detachedError(tabId));
  const newTab = await newTabOf(call);
  const tab = await ownedTab(call.client, tabId);
  refuseLanded(call, tab.url);
  if (quiet.pageChanged) await checkCaptcha(tabId, call.client);
  const shown = table !== undefined && (await landedOk(call, tab.url));
  const listed = shown ? pageItems(table, "interactive", 0, ACT_ITEMS, await readMask(tabId)) : undefined;
  const header = pageHeader(tab);
  const { dialog } = quiet;
  const pageDialog =
    dialog === undefined
      ? {}
      : { dialog: { message: dialog.message, ...(dialog.default_prompt === undefined ? {} : { default_prompt: dialog.default_prompt }) } };
  return {
    tab_id: tabId,
    page: { ...header, ...(listed === undefined ? {} : { items: listed.items }), ...pageDialog },
    result: {
      ok: true,
      page_changed: quiet.pageChanged,
      generation: quiet.generation,
      ...(listed?.moreCursor === undefined ? {} : { more_cursor: listed.moreCursor }),
      ...(method === undefined ? {} : { method }),
      ...(newTab === null ? {} : { new_tab: newTab }),
      ...(dialog === undefined ? {} : { dialog: dialog.type }),
    },
  };
}

// The shared steps (quiet.ts, runSteps), then the result. A dialog returns the act at
// once with the dialog (spec 17.3, Dialogs, items 3 and 8).
export async function actOn(
  session: CdpSession,
  call: ToolCall,
  steps: () => Promise<ActMethod | void>,
): Promise<ActBody> {
  const { quiet, method } = await runSteps(session, call, steps, { ends: true });
  return actResult(call, call.args.tab_id as number, quiet, method);
}

// click, double_click, right_click, and hover (spec 17.3, Click, item 4): the path to
// the hit-tested center, then `clicks` pairs of press and release. hover sends only
// the path. A press gets the protected check after the aim, on the node there (the ref
// node, or the hit node of a point, D35), so a `covered` opens no prompt and no move goes
// out before an allow (spec 17.4, Protected actions, item 2). hover gets no check.
function mouseAction(button: MouseButton, clicks: number): ActStep {
  return async (session, call) => {
    const tabId = call.args.tab_id as number;
    const modifiers = modifierMask(call.args.modifiers);
    const target = await targetOf(call, call.args);
    return actOn(session, call, async () => {
      const { at, node } = await target.aim(session);
      if (clicks > 0) await protectedStep(session, call, [node]);
      await clickAt(session, tabId, at, { button, clicks, modifiers });
    });
  };
}

// The name of a target in a fix: its ref, or the node at a point.
function nameOf(target: Target): string {
  return target.ref ?? "The node at the point";
}

// D33 (spec 17.3, Type and key, item 1), with the texts of spec 17.4, Secrets, item 14 (A10).
function useTypeSecretError(): ProtocolError {
  return {
    code: "use_type_secret",
    message: "This is a password field.",
    fix: "Call `act` with `action: type_secret` and `field` set to the key name, for example `Password`.",
    source: "builtin",
  };
}

// D34 (spec 17.3, Type and key, item 2, and Select, UC37): the fix names the role and
// the path, `next`, which is the rest of the fix. A node that came after the last read
// has no role here, so it is `none`, and the fix names no page text.
function wrongNodeError(name: string, role: string | undefined, none: string, next: string): ProtocolError {
  const what = role === undefined ? none : `${/^[aeiou]/i.test(role) ? "an" : "a"} ${role}`;
  return {
    code: "bad_args",
    message: `${name} is ${what}.`,
    fix: `${name} is ${what}. ${next}`,
    source: "builtin",
  };
}

// The path of a date or time field, or of a spinbutton that is no text field (#466): type
// does not fill it, because the order of the parts of a date depends on the locale, so a
// date text has no one key order (#402).
const SPIN_PATH =
  "type cannot fill a date, time, or spin field. Click the first spinbutton of the field from read_page, then send each digit with act action key.";

// D44 (spec 17.3, Click, item 5).
function readOnlyError(name: string): ProtocolError {
  return {
    code: "bad_args",
    message: `${name} is read only.`,
    fix: `${name} is read only. Call find to get another field.`,
    source: "builtin",
  };
}

// The input types of HTML that are not a text field (spec 17.3, Type and key, item 2,
// and the record of #175), with the date and time types of locate.ts, so the two lists
// cannot drift (#466). An INPUT with another type, also one that HTML does not know, as
// `datetime`, is a text box (the HTML rule).
const NOT_TEXT_TYPES = new Set([
  "hidden",
  "password",
  "checkbox",
  "radio",
  "file",
  "submit",
  "image",
  "reset",
  "button",
  "range",
  "color",
  ...DATE_TIME_TYPES,
]);

// The checks of a type target before any key (spec 17.3, Type and key, items 1 to 3,
// and Click, item 5). DOM.describeNode needs no DOM.enable, and gives the `type` as
// the page wrote it, so the password check ignores case (the I6 record). Each `type`
// pair counts, because a namespaced one can come first (the record of #175). A
// password field sets `masked` on the response, so the audit line says that the text
// was for one. A point has the tree state of its hit node, as a ref has its own. A
// text field is a text INPUT, a TEXTAREA, or a node with contenteditable. A field is
// disabled or read only by the tree state, and a text INPUT or a TEXTAREA also by its
// DOM attribute. With `secret` (type_secret, #259) a password field passes as a text INPUT,
// and the check gives `password` true for it. It gives the kind of the node too (fieldKind), which
// the masked record of a type_secret keeps (#419). A date or time INPUT and a spinbutton that is
// no text field get the fix of SPIN_PATH, after the disabled check (#466). form_fill runs it for
// each value and secret field.
export async function checkField(
  session: CdpSession,
  call: ToolCall,
  target: Target,
  node: NodeRef,
  secret = false,
): Promise<{ password: boolean; kind: FieldKind }> {
  const tabId = call.args.tab_id as number;
  const described = await describe(session, tabId, node);
  const tag = text(described.nodeName).toUpperCase();
  const password = tag === "INPUT" && typesOf(described).includes("password");
  if (password && !secret) {
    call.masked = true;
    throw new ToolError(useTypeSecretError());
  }
  const state = target.state ?? rowOf(tabId, node.sessionId, node.backendNodeId)?.state ?? [];
  const kind = fieldKind(described);
  const formField = kind !== "other";
  if (state.includes("disabled") || (formField && attributeOf(described, "disabled") !== undefined)) {
    throw new ToolError(disabledError(nameOf(target)));
  }
  const editable = attributeOf(described, "contenteditable")?.toLowerCase();
  if (!formField && (editable === undefined || editable === "false")) {
    const role = target.role ?? nodeOf(tabId, node.sessionId, node.backendNodeId)?.role;
    const spin = isDateTimeInput(described) || role === "spinbutton";
    const next = spin ? SPIN_PATH : "type needs a textbox. Call find to get one.";
    throw new ToolError(wrongNodeError(nameOf(target), role, "not a text field", next));
  }
  if (state.includes("readonly") || (formField && attributeOf(described, "readonly") !== undefined)) {
    throw new ToolError(readOnlyError(nameOf(target)));
  }
  return { password, kind };
}

// The `type` pairs of a node in lower case: each counts, because a namespaced one can come first.
function typesOf(described: DomNode): string[] {
  return attributesOf(described, "type").map((type) => type.toLowerCase());
}

// The kind of a node for a masked record and for the copy check of a chord (#419, AM45): a text
// INPUT or a password INPUT is `input`, a TEXTAREA is `textarea`, and each other node, as a
// contenteditable node or an INPUT that is no text field, is `other` (store.ts, MaskedNode).
function fieldKind(described: DomNode): FieldKind {
  const tag = text(described.nodeName).toUpperCase();
  if (tag === "TEXTAREA") return "textarea";
  const types = typesOf(described);
  return tag === "INPUT" && (types.includes("password") || !types.some((type) => NOT_TEXT_TYPES.has(type))) ? "input" : "other";
}

// DOM.focus goes to the session of the node, and the key events and the insertText after it to
// the top session (spec 17.3, Frames).
export async function focusNode(session: CdpSession, tabId: number, node: NodeRef): Promise<void> {
  await session.send(tabId, "DOM.focus", { backendNodeId: node.backendNodeId }, node.sessionId);
}

// The text for a field of its kind (#550, AM82): a single-line field, a text or password INPUT (the
// kind `input` of checkField), gets no "\n" and no "\r", because Input.insertText of "\n" there
// submits its form (Chrome 158.0.8127.108, the row CC1-newline of #408), and the value sanitization
// of an <input> drops them anyway (HTML, from general knowledge). A TEXTAREA and an editable node
// keep each newline. act type does not come here.
function fieldText(kind: FieldKind, value: string): string {
  return kind === "input" ? value.replace(/[\r\n]/g, "") : value;
}

// The text of a form_fill field (spec 17.5, form_fill, item 5): DOM.focus, a select-all, and the
// keys of the value with each newline as text, so the field ends with only its value and no Enter
// key goes out (AM24). A single-line field gets no newline (#550, AM82). The 200 code points of
// LONG_TEXT count the text after that drop.
export async function replaceText(session: CdpSession, tabId: number, node: NodeRef, value: string, kind: FieldKind): Promise<void> {
  await focusNode(session, tabId, node);
  await selectAll(session, tabId);
  await typeText(session, tabId, fieldText(kind, value), { insertNewlines: true });
}

// type (spec 17.3, Type and key, items 1 to 4): the checks of the node, then a ref gets the
// box, the scroll, the hit test, and DOM.focus, and a point is clicked, and the text goes to
// the focused node. The disabled check is in checkField, after the password check, so a
// disabled password field also gives use_type_secret (the record of #175). A text with a
// newline submits like Enter, so it gets the protected step of keyStep after the field checks
// and the aim, and before the focus or the click (#256). A point with no newline gets the click
// rules of that step before its click (#620). A ref with no newline reads nothing.
const typeAction: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  const value = text(call.args.text);
  const step = keyStep(call);
  const target = await targetOf(call, call.args, { checkDisabled: false });
  return actOn(session, call, async () => {
    if (target.node !== undefined) {
      await checkField(session, call, target, target.node);
      const { node } = await target.aim(session);
      if (step !== undefined) await protectedStep(session, call, [node], step);
      await focusNode(session, tabId, node);
    } else {
      const { at, node } = await target.aim(session);
      await checkField(session, call, target, node);
      if (step !== undefined) await protectedStep(session, call, [node], step);
      await clickAt(session, tabId, at);
    }
    await typeText(session, tabId, value);
  });
};

// type_secret (spec 17.4, Secrets, items 2, 5 to 12, and 18 (2); plan 5.1, the order of #259):
// `secret` leaves the args at the start of the handler. Then the ref and the checks of its frame
// (stale_ref, the frame site), and both site keys again against the site of the
// secret, before any command (secret_site_mismatch). In the steps: the field checks of type,
// where a password field passes, and the rule for a password key (R7 (1)), then the aim
// (covered), the masked node, and secret_typed (R7 (4)), so no read sees the value before the
// record. Right before the input: the site keys once more, then the attempt of a password
// fill (secret_attempts, A8), so the count goes up only for a fill that types. A password fill is
// a fill of a password field, of a node whose masked record says that it was a password field
// at an earlier type_secret of this document, so a show-password toggle that turns the field into
// a text field neither resets nor skips the count (item 19 (1), #305), or of a key with "password",
// which reaches the count only for a password field or a masked node (item 20 (2), #312). A second
// fill of a text field with another key, as Username, does not count (item 20, #309). The record is
// read before this fill writes its own, so only an earlier fill makes a node masked for the rule of
// a password key, and a fill of a password key into a node that is no password field writes no
// mark. Then DOM.focus and one Input.insertText of the whole value (#546, AM81), with no newline
// for a single-line field (#550, AM82). The result is the normal act form (D50), whose
// items show the field as `***`. The rule ask_each ran in the step `protected` of the pipeline, on
// the grant of secret_site (A2). form_fill runs the same two parts for a secret field
// (secretCheck, secretFill).
const typeSecretAction: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  const secret = takeSecret(call);
  if (secret === null) throw new ToolError(noSecretError());
  // type_secret takes a ref only (the daemon checks it), so a missing one is stale.
  const target = await targetOf(call, { ref: text(call.args.ref) }, { checkDisabled: false });
  await checkSites(tabId, target.frameId, secret);
  const field = text(call.args.field);
  const node = target.node!;
  return actOn(session, call, async () => {
    const mark = await secretCheck(session, call, target, node, field);
    await secretFill(session, call, target, node, secret, mark);
  });
};

// The marks of a secret fill from its checks: `marked` for the masked record that the fill
// writes (a password field, or a node whose record says that it was one), `counts` for a fill
// that takes an attempt (a marked node, or a key with "password"), and `kind`, the kind of the
// node, which the record keeps for the copy check of a chord (#419) and which picks the text with
// no newline for a single-line field (#550, AM82).
export interface SecretMark {
  marked: boolean;
  counts: boolean;
  kind: FieldKind;
}

// The checks of a secret fill before the aim: the field checks of type, where a password field
// passes, and the rule for a password key (R7 (1)) on the key name `field`.
export async function secretCheck(session: CdpSession, call: ToolCall, target: Target, node: NodeRef, field: string): Promise<SecretMark> {
  const tabId = call.args.tab_id as number;
  const passwordKey = isPasswordKey(field);
  const { password, kind } = await checkField(session, call, target, node, true);
  // A password field counts and takes a password key anyway, so only another field reads its record.
  const record = password ? undefined : await maskedRecord(tabId, node);
  if (passwordKey && !password && record === undefined) throw new ToolError(passwordKeyError());
  // The mark of the record read here goes in too: a read during the aim can end that record (an
  // empty field), and the record that this fill writes in its place must keep the mark (#309).
  const marked = password || record?.password === true;
  return { marked, counts: marked || passwordKey, kind };
}

// The fill of a secret after its checks: the aim (covered), the masked node, secret_typed (R7 (4)),
// and secret_in_page (#544), both site keys again, the attempt, DOM.focus, and one Input.insertText
// of the whole value (#546, AM81), so the page never holds a part of it, with no "\n" and no "\r"
// for a single-line field (#550, AM82). With `replace` (form_fill) a select-all comes before the
// insert, so the value replaces the text of the field. act type_secret clears nothing.
export async function secretFill(
  session: CdpSession,
  call: ToolCall,
  target: Target,
  node: NodeRef,
  secret: Secret,
  mark: SecretMark,
  { replace = false }: { replace?: boolean } = {},
): Promise<void> {
  const tabId = call.args.tab_id as number;
  await target.aim(session);
  await maskNode(tabId, nodeKey(tabId, node.sessionId, node.backendNodeId), mark.marked, mark.kind);
  await markSecretTyped(tabId);
  // The aim and the store writes await, so a navigation can commit after the first check (item
  // 5). A refusal here leaves a mask with no new text, which the next read ends for an empty field.
  await checkSites(tabId, target.frameId, secret);
  if (mark.counts) await takeAttempt(secret.site);
  await focusNode(session, tabId, node);
  if (replace) await selectAll(session, tabId);
  await insertWhole(session, tabId, fieldText(mark.kind, secret.value));
}

// The focused node of a key with no target is not known (the record of #175).
function focusUnknownError(): ProtocolError {
  return {
    code: "bad_args",
    message: "LBA cannot find the focused node.",
    fix: "LBA cannot find the focused node. Use key with a ref or a point.",
    source: "builtin",
  };
}

// The focused nodes of a unit other than its root, in the session of the unit: a focus on the
// root is on the document itself.
function focusedRefs(sessionId: string | undefined, focused: AXNode[]): NodeRef[] {
  return focused.flatMap(({ parentId, backendDOMNodeId }) =>
    parentId === undefined || backendDOMNodeId === undefined ? [] : [{ ...(sessionId === undefined ? {} : { sessionId }), backendNodeId: backendDOMNodeId }],
  );
}

// The frames that these nodes own: none when the focus is on a node of the document itself.
async function focusedFrames(session: CdpSession, tabId: number, nodes: NodeRef[]): Promise<string[]> {
  const frames: string[] = [];
  for (const node of nodes) {
    const frameId = text((await describe(session, tabId, node)).frameId);
    if (frameId !== "") frames.push(frameId);
  }
  return frames;
}

// The end of the walk: the units of its read, and the focused nodes of the unit that holds the
// focus other than its root.
interface FocusEnd {
  units: readonly UnitTree[];
  nodes: TargetNode[];
}

// The walk of the record of #175, item 11 (spec 17.3, Type and key): one read of the tree,
// then from the top tree to the focused frame, with the checks of each frame on the way. A
// same-process frame is a unit of the read of its own (#164), so the walk goes on into it too.
// It ends at a unit with a focused node that owns no frame, and gives undefined when no unit
// has the focus, two focused nodes own frames, or a frame has no tree.
async function focusWalk(session: CdpSession, call: ToolCall): Promise<FocusEnd | undefined> {
  const tabId = call.args.tab_id as number;
  const { units } = await readNodes(session, tabId);
  let unit: UnitTree | undefined = units[0];
  // A frame owner leads to another unit, so the walk has at most one step for each.
  for (let step = 0; unit !== undefined && step < units.length; step++) {
    const focused = unit.nodes.filter((node) => hasState(node, "focused"));
    const nodes = focusedRefs(unit.sessionId, focused);
    const frames = await focusedFrames(session, tabId, nodes);
    for (const frameId of frames) await checkFrame(call, frameId);
    if (frames.length === 0 && focused.length > 0) return { units, nodes };
    if (frames.length !== 1) break;
    unit = units.find((entry) => entry.frameId === frames[0]);
  }
  return undefined;
}

// The checks of the frame of the focused node, before the first key event of key (spec 17.3,
// Type and key, item 11; 17.4, Site permission, items 5 and 11 (3)): key events on the top
// session go to the frame that has the focus (the I3 record), also after the DOM.focus of a ref
// that owns a frame. It takes the early return (focusFramesPass), else the walk, where a focus only
// on the root of a document passes too.
async function focusCheck(session: CdpSession, call: ToolCall): Promise<void> {
  if (await focusFramesPass(call)) return;
  if ((await focusWalk(session, call)) === undefined) throw new ToolError(focusUnknownError());
}

// The early return of focusCheck, which sends nothing. A frame of another Chrome site has a frame
// session (I3), so it holds when the URL of each frame session root is known (unknownFrame) and
// each such root and each frame of the frame map passes its frame site with no new prompt (the top
// site, a saved answer, or a grant of this call; a same-process frame can have another site key).
async function focusFramesPass(call: ToolCall): Promise<boolean> {
  const tabId = call.args.tab_id as number;
  const state = stateOf(tabId);
  // A root with a URL is in the frame map, so the frames of the map cover the roots.
  const known = [...(state?.sessions.values() ?? [])].every(({ frameId }) => !unknownFrame(tabId, frameId));
  return known && (await framesPass(call, [...(state?.frames.keys() ?? [])]));
}

// The nodes of a clipboard chord (#419), with the names of the read that found them: the target
// node of a ref or a point, else the focused nodes of the walk.
interface ChordNodes extends CopyNodes {
  nodes: readonly TargetNode[];
  names: NameSource;
}

// The focused nodes of a clipboard chord with no target (#419): the walk always runs, also on a
// tab whose frames pass the early return of focusCheck, because the copy check and the name of the
// paste prompt need the focused node. A walk that finds no focused node has the rule of focusCheck:
// it passes with no node and `focusMayMove` when the frames pass, and else gives the focus_unknown
// bad_args. A focus only on the root of a document gives no node.
async function chordFocus(session: CdpSession, call: ToolCall): Promise<ChordNodes> {
  const end = await focusWalk(session, call);
  if (end !== undefined) return { nodes: end.nodes, names: namesIn(end.units) };
  if (!(await focusFramesPass(call))) throw new ToolError(focusUnknownError());
  return { nodes: [], names: () => undefined, focusMayMove: true };
}

// The name of the first node of a chord, through the mask of each reader of the tree, as the
// prompt of ask_each shows a name (#305), or undefined for none.
async function chordName(tabId: number, { nodes, names }: ChordNodes): Promise<string | undefined> {
  const [first] = nodes;
  if (first === undefined) return undefined;
  const found = names(first.sessionId, first.backendNodeId);
  if (found === undefined || found.name === "") return undefined;
  return shownName({ ...found, sessionId: first.sessionId }, await readMask(tabId));
}

// A clipboard chord with no target walks for the name of the paste prompt, and for the copy check
// on a tab with a mask. A copy or a cut on a tab with no mask passes that check on any node, so it
// takes focusCheck and reads nothing more.
async function chordWalks(tabId: number, op: ClipboardOp): Promise<boolean> {
  return op === "paste" || (await readMask(tabId)) !== NO_MASK;
}

// The checks of a clipboard chord before its first key event (#419; spec 17.5, clipboard and the
// chords, item 4; D34, AM16, AM45): the paste chord asks with clipboard_read (pasteVerdict), and
// the copy and the cut chords get the copy check of secrets.ts, with the kind of a node from
// DOM.describeNode, a command of the row of act key. With a target it runs after the aim and the
// protected step and before the focus or the click, so a refusal or a prompt sends no input, and
// the send after an allow runs the same steps again.
async function clipboardCheck(session: CdpSession, call: ToolCall, op: ClipboardOp, chord: ChordNodes): Promise<void> {
  const tabId = call.args.tab_id as number;
  if (op === "paste") return need(call, await pasteVerdict(call, await chordName(tabId, chord)));
  await refuseSecretCopy(tabId, chord, async (node) => fieldKind(await describe(session, tabId, node)));
}

// The protected check of Enter or Space with no target (spec 17.3, Type and key, item 11; 17.4,
// Protected actions, item 15): the walk always runs, also on a tab whose frames all pass the
// early return of focusCheck, then the rules of #255 with `keys` on each focused node of the end
// of the walk, so a tree with two focused nodes cannot skip one, with the names of the read of
// the walk at no extra command. No such node (a focus on the root only, or none) gives
// no_focus. The walk ran the checks of each frame, so no focusCheck follows it.
async function keyCheck(session: CdpSession, call: ToolCall): Promise<void> {
  const end = await focusWalk(session, call);
  if (end === undefined || end.nodes.length === 0) await need(call, await noFocusVerdict(call));
  else await protectedStep(session, call, end.nodes, { keys: true, names: namesIn(end.units) });
}

// key (spec 17.3, Type and key, item 5): a ref gets the focus, a point is clicked, and
// the key goes to the focused node, after the checks of its frame. On macOS the keyDown
// has the editing command of the chord. The protected step of keyStep runs with no target on
// the focused nodes for Enter and Space, and with a ref or a point on the target after the aim
// and before the focus or the click (A25), for a point with each key (A4). A clipboard chord
// (chordOp: Meta alone with c, x, or v) gets clipboardCheck next: on the target, or with no
// target on the focused nodes of the walk (chordFocus) in place of focusCheck (#419), unless it is
// a copy or a cut on a tab with no mask (chordWalks). Each other key reads nothing more.
const keyAction: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  const modifiers = modifierMask(call.args.modifiers);
  const key = keyOf(text(call.args.key));
  const commands = onMac() ? commandsOf(key.code, modifiers) : [];
  const op = chordOp(call);
  const step = keyStep(call);
  const target = call.args.ref === undefined && call.args.point === undefined ? undefined : await targetOf(call, call.args);
  return actOn(session, call, async () => {
    if (target === undefined) {
      if (step?.keys === true) await keyCheck(session, call);
      else if (op !== null && (await chordWalks(tabId, op))) await clipboardCheck(session, call, op, await chordFocus(session, call));
      else await focusCheck(session, call);
    } else {
      const { at, node } = await target.aim(session);
      if (step !== undefined) await protectedStep(session, call, [node], step);
      if (op !== null) {
        const names: NameSource = (sessionId, backendNodeId) => currentNode(tabId, sessionId, backendNodeId);
        // The click of a point can move the focus, and the DOM.focus of the ref of an <iframe> moves
        // it into its frame, to a focused node there that the chord does not name.
        const focusMayMove = target.node === undefined || target.role === IFRAME_ROLE;
        await clipboardCheck(session, call, op, { nodes: [node], names, focusMayMove });
      }
      if (target.node !== undefined) await focusNode(session, tabId, node);
      else await clickAt(session, tabId, at);
      await focusCheck(session, call);
    }
    await pressKey(session, tabId, key, modifiers, commands);
  });
};

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// The wheel point of scroll by dx and dy: `point`, or the center of the viewport. It
// gets the checks of a point target, so a wheel over a frame of a site with no answer asks,
// and one over a frame session with no URL yet is refused, before any wheel.
async function wheelPoint(session: CdpSession, call: ToolCall, point: Point | undefined): Promise<Point> {
  const view = await viewportOf(session, call.args.tab_id as number);
  const at = point ?? { x: Math.floor(view.width / 2), y: Math.floor(view.height / 2) };
  await pointNode(session, call, at, view);
  return at;
}

// scroll (spec 18, item 8): with a ref, the wheel steps of #131 toward the node, and
// DOM.scrollIntoViewIfNeeded with method fallback after WHEEL_STEPS or when another node
// is at its center (scrollRef). A scroll does not act on the node, so a disabled ref
// scrolls too. With dx and dy, wheel steps of at
// most WHEEL_DELTA px at the wheel point. A step can bring a frame of another site
// under the point, and such a frame has its own session (the I3 record), so on a tab
// with frame sessions each step gets the checks of the point again, WHEEL_PAUSE_MS after
// the step before, so that its scroll shows in the hit test (wheelGoesOn). A tab with only
// same-process frames gets no such check, so a later step over a same-process frame of
// another site key (another port) is not checked again, a known limit.
const scrollAction: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  const { ref } = call.args;
  if (typeof ref === "string") {
    const { node } = await refTarget(call, ref);
    return actOn(session, call, async () => ((await scrollRef(session, tabId, ref, node)) ? "fallback" : undefined));
  }
  const point = call.args.point === undefined ? undefined : cssPoint(tabId, call.args.point);
  const dx = (call.args.dx as number | undefined) ?? 0;
  const dy = (call.args.dy as number | undefined) ?? 0;
  return actOn(session, call, async () => {
    const at = await wheelPoint(session, call, point);
    for (const [index, [deltaX, deltaY]] of wheelSteps(dx, dy).entries()) {
      if (index > 0 && hasFrameSessions(tabId)) {
        await sleep(WHEEL_PAUSE_MS);
        if (!(await wheelGoesOn(session, call, at))) break;
      }
      await wheelAt(session, tabId, at, deltaX, deltaY);
    }
  });
};

// A <select> option with a label or a value that is not on the list (spec 17.3, Select).
function noOptionError(): ProtocolError {
  return {
    code: "bad_args",
    message: "No option has that label.",
    fix: "No option has that label. Call read_page with filter all.",
    source: "builtin",
  };
}

// An option that type-ahead cannot single out: it has no label, or another option has
// the same label in any case, because type-ahead ignores case, or the same first
// code points that the tree keeps of a value, because the check of the tree could not
// tell them apart.
function untypableError(ref: string): ProtocolError {
  return {
    code: "bad_args",
    message: "Type-ahead cannot choose that option.",
    fix: `That option of ${ref} has no label, or another option has the same label. Tell the user.`,
    source: "builtin",
  };
}

// The tree shows another value after the type-ahead.
function notChosenError(ref: string): ProtocolError {
  return {
    code: "bad_args",
    message: `${ref} shows another option.`,
    fix: `${ref} did not take that option. Call read_page with filter all.`,
    source: "builtin",
  };
}

// The value of the <select> in the stored tree, or undefined for a node that is no
// longer in the tree, as after a navigation by its change handler, or a list box, which
// has no value.
function shownValue(tabId: number, node: NodeRef): string | undefined {
  const row = rowOf(tabId, node.sessionId, node.backendNodeId);
  return row?.role === "combobox" ? (row.value ?? "") : undefined;
}

// A value of the tree shows a label. The tree cuts a value before its white space
// collapses (spec 17.3, Results, item 1), so a cut value shows the start of the label.
function showsLabel(value: string, label: string): boolean {
  const shown = collapse(value);
  return mayBeCut(value) ? label.startsWith(shown) : shown === label;
}

// select (spec 17.3, Select, D13, and the I8 record): the node must be a <select> with
// an option of that label or value, which type-ahead can single out. Then DOM.focus in
// the session of the node, and a key press for each character of the label on the top
// session (type-ahead), unless the tree shows that option already: type-ahead moves
// off the current option at the first key, as for a one-letter label. Before the focus
// of a select that types, it waits for the rest of the type-ahead pause since the last
// key press on the tab, so the keys start a new text and do not continue the text of an
// act just before (the record of #199). The wait comes before the focus, so the page
// cannot move the focus between the focus and the keys. The row of select has no box,
// scroll, or hit test. After the quiet wait, the stored tree must show the label. form_fill
// runs the same three parts for an option field (optionLabel, typeOption, checkChosen).
const selectAction: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  const target = await targetOf(call, call.args); // select takes a ref only (the daemon checks it).
  const ref = target.ref!;
  const node = target.node!;
  const wanted = text(call.args.option);
  let label = "";
  const stepped = await runSteps(session, call, async () => {
    label = await optionLabel(session, call, target, wanted);
    await typeOption(session, tabId, node, label);
    return "keys" as const;
  }, { ends: true });
  const body = await actResult(call, tabId, stepped.quiet, stepped.method);
  // With no dialog, the steps ran to their end and set the label. A wait that the cut ended
  // with no read left the tree of before the steps, so it cannot show the label (#333).
  if (body.result.dialog === undefined && stepped.quiet.unread !== true) checkChosen(tabId, node, ref, label);
  return body;
};

// The checks of a select target before any key: the node is a <select> with an option of the
// label or the value `wanted`, which type-ahead can single out. It gives the label of the option.
// A ref target has its node and its ref.
export async function optionLabel(session: CdpSession, call: ToolCall, target: Target, wanted: string): Promise<string> {
  const tabId = call.args.tab_id as number;
  const ref = target.ref!;
  // The options are children of the <select>, so the read does not pierce.
  const described = await describe(session, tabId, target.node!, true, false);
  if (text(described.nodeName).toUpperCase() !== "SELECT") {
    throw new ToolError(wrongNodeError(ref, target.role, "not a select list", "select needs a <select> list. Call find to get one."));
  }
  const options = optionsOf(described);
  const option = options.find((entry) => entry.label === wanted || entry.value === wanted);
  if (option === undefined) throw new ToolError(noOptionError());
  const key = (entry: { label: string }): string => cutValue(entry.label.toLowerCase());
  if (option.label === "" || options.some((other) => other !== option && key(other) === key(option))) {
    throw new ToolError(untypableError(ref));
  }
  return option.label;
}

// The keys of a select: the wait for the rest of the type-ahead pause, DOM.focus, and a key press
// for each character of the label, unless the stored tree shows that option already.
export async function typeOption(session: CdpSession, tabId: number, node: NodeRef, label: string): Promise<void> {
  const before = shownValue(tabId, node);
  const types = before === undefined || !showsLabel(before, label);
  const left = types ? typeAheadLeft(tabId) : 0;
  if (left > 0) await sleep(left);
  await focusNode(session, tabId, node);
  if (types) await pressText(session, tabId, label);
}

// After the quiet wait, the stored tree must show the label: another value gives the not-chosen
// bad_args. A node that is no longer in the tree, or a list box, has no value and passes.
export function checkChosen(tabId: number, node: NodeRef, ref: string, label: string): void {
  const after = shownValue(tabId, node);
  if (after !== undefined && !showsLabel(after, label)) throw new ToolError(notChosenError(ref));
}

// A scroll for the target moved the source of a drag out of view, or a source point.
function apartError(): ProtocolError {
  return {
    code: "bad_args",
    message: "The two ends of the drag are not in view together.",
    fix: "The two ends of the drag are not in view together. Drag to a target that is in view with the source.",
    source: "builtin",
  };
}

// drag (spec 17.3, Drag, D15, and the I7 record): both ends get the checks of a target
// and the box, the scroll, and the hit test before any input (#131). A scroll for the
// target moves the source, so the source is aimed again then, with no scroll of its
// own, so the page does not move back. Then the protected check of both ends, which asks
// for a match at either end (spec 17.4, Protected actions), and the path to the source, the
// press, the moves with the button down, and the release at the target.
const dragAction: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  const from = await targetOf(call, call.args);
  const to = await targetOf(call, { ref: call.args.to_ref, point: call.args.to_point });
  return actOn(session, call, async () => {
    const source = await from.aim(session);
    let start = source.at;
    const end = await to.aim(session);
    if (end.moved) {
      if (from.ref === undefined) throw new ToolError(apartError());
      start = (await aimRef(session, tabId, from.ref, from.node!, { scroll: false, outOfView: apartError() })).at;
    }
    await protectedStep(session, call, [source.node, end.node]);
    await dragTo(session, tabId, start, end.at);
  });
};

// The answer to a JavaScript dialog (spec 17.3, Dialogs, item 5). No focus emulation,
// because Page.handleJavaScriptDialog is a browser command (Click, item 1). Then the
// input reply of the act that met the dialog, if one is out, and the quiet wait. A
// dialog that Chrome did not report, as one open before Page.enable or at a detach, is
// a mark, and withCall returns dialog_open for it before this step (items 7 and 9).
const answerDialog: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  if (dialogOf(tabId) === null) throw new ToolError(noDialogError());
  const mark = quietMark(tabId);
  const reply = takeReply(tabId); // Before the answer, because the closed event drops it.
  const prompt = typeof call.args.text === "string" ? { promptText: call.args.text } : {};
  try {
    await session.send(tabId, "Page.handleJavaScriptDialog", { accept: call.args.accept === true, ...prompt });
  } catch (thrown) {
    // Chrome has no dialog, as when the person answered it first: the state is stale.
    if (thrown instanceof ToolError && isNoDialog(thrown.error)) dialogClosed(tabId);
    // Any other failure leaves the dialog open, so the next act dialog waits for the reply.
    else if (reply !== undefined && dialogOf(tabId) !== null) keepReply(tabId, reply);
    throw thrown;
  }
  // The reply means that the dialog closed, and its closed event can come later.
  dialogClosed(tabId);
  // A page can open the next dialog before the reply of its input comes. A failure of
  // the reply belongs to the act that sent it, and a detach meets the quiet wait too.
  const raced = await raceDialog(tabId, Promise.resolve(reply).catch(() => undefined));
  const quiet = "dialog" in raced ? withDialog(tabId, raced.dialog) : await closingWait(session, call, tabId, { mark, cut: true });
  return actResult(call, tabId, quiet);
};

const ACTIONS: Record<string, ActStep> = {
  click: mouseAction("left", 1),
  double_click: mouseAction("left", 2),
  right_click: mouseAction("right", 1),
  hover: mouseAction("left", 0),
  type: typeAction,
  type_secret: typeSecretAction,
  key: keyAction,
  scroll: scrollAction,
  select: selectAction,
  drag: dragAction,
  dialog: answerDialog,
};

export const act: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const action = text(call.args.action);
    if (!Object.hasOwn(ACTIONS, action)) throw new ToolError(noActionError(action));
    return ACTIONS[action](session, call);
  });
