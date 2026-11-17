// act: the one entry of every action (spec 17.3, Order in the extension, Click, Quiet
// wait, and Results, item 3). The gate of dispatch ran the owner check, the dialog
// state, and the guard of the top page. Here come the ref, the guard of its frame,
// focus emulation around the steps and the quiet wait, and the result. This build has
// the mouse actions, type and key (#133), scroll, select, and drag (#134), and dialog.
// A dialog ends every action at once (spec 17.3, Dialogs).

import type { CdpSession } from "../cdp.js";
import { withCall } from "../cdp.js";
import { detachedError, isNoDialog, noDialogError, staleSessionError } from "../cdp_errors.js";
import { dialogClosed, dialogOf, keepReply, raceDialog, takeReply } from "../dialog.js";
import type { ToolCall, ToolHandler } from "../dispatch.js";
import { ToolError, objectOf, text } from "../dispatch.js";
import { isLoopback, siteNotAllowedError } from "../guard.js";
import type { MouseButton, Point } from "../input.js";
import { clickAt, dragTo, modifierMask, wheelAt, wheelSteps } from "../input.js";
import { commandsOf, keyOf, onMac, pressKey, pressText, typeText } from "../keys.js";
import type { DomNode, NodeRef, Viewport } from "../locate.js";
import { aimPoint, aimRef, attributeOf, describe, scrollRef, viewportOf } from "../locate.js";
import { newTabOf } from "../new_tab.js";
import type { ItemState, ProtocolError } from "../proto.js";
import type { QuietResult } from "../quiet.js";
import { quietMark, quietWait, withDialog } from "../quiet.js";
import type { Shot } from "../tab_state.js";
import { frameOf, frameSession, shotOf, stateOf } from "../tab_state.js";
import { loadedPage } from "../tab_read.js";
import { VALUE_LIMIT, nodeOf, pageItems, resolveRef, tableOf } from "../tree.js";

export const DEFAULT_QUIET_MS = 1_500; // The daemon sends quiet_ms on every act (D18).
export const ACT_ITEMS = 20; // At most, with page_changed (spec 17.3, Results, item 3).

export type ActBody = {
  tab_id: number;
  page: Record<string, unknown>;
  result: Record<string, unknown>;
};

export type ActStep = (session: CdpSession, call: ToolCall) => Promise<ActBody>;

// The `method` of an act result (spec 17.3, Results, item 3).
export type ActMethod = "fallback" | "keys" | "script";

// The page point of a target, found inside focus emulation.
export type Aim = (session: CdpSession) => Promise<Point>;

// A target after the checks that send nothing (aimOf). A ref has its node, role, and
// states from the tree. `aim` runs inside focus emulation and gives the page point and
// the node there: the ref node, or the node of the hit test of a point. `moved` is true
// when the aim scrolled the page, and with `scroll` false a ref does not scroll.
interface Target {
  ref?: string;
  role?: string;
  state: readonly ItemState[];
  node?: NodeRef;
  aim(session: CdpSession, scroll?: boolean): Promise<{ at: Point; node: NodeRef; moved: boolean }>;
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

// The guard of the frame of a target (spec 17.3, Guard, item 1). A frame with no url
// in the frame map is not a local test page.
export function guardFrame(tabId: number, frameId: string | undefined): void {
  if (frameId === undefined) return; // The top page passed the gate of dispatch.
  if (!isLoopback(frameOf(tabId, frameId)?.url)) throw new ToolError(siteNotAllowedError());
}

// The guard of the frame of a node of a session: the top session has no frame.
export function guardSession(tabId: number, sessionId: string | undefined): void {
  if (sessionId === undefined) return;
  const frame = frameSession(tabId, sessionId);
  if (frame === undefined) throw new ToolError(staleSessionError());
  guardFrame(tabId, frame.frameId);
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

// The target of an action (spec 17.3, Order in the extension). The ref, the guard of
// its frame, and the disabled check (D44) come now, before focus emulation; the point
// rule of D42 too. `aim` finds the page point inside the focus: the box, the scroll,
// and the hit test for a ref, and the viewport check, the hit test, and the guard of
// the hit frame for a point. The daemon sends exactly one of ref and point.
function targetOf(tabId: number, args: Record<string, unknown>): Target {
  if (typeof args.ref === "string") {
    const ref = args.ref;
    const target = resolveRef(tabId, ref);
    guardFrame(tabId, target.frameId);
    if (target.state.includes("disabled")) throw new ToolError(disabledError(ref));
    const node = { sessionId: target.sessionId, backendNodeId: target.backendNodeId };
    return {
      ref,
      role: target.role,
      state: target.state,
      node,
      aim: async (session, scroll) => ({ ...(await aimRef(session, tabId, ref, node, scroll)), node }),
    };
  }
  const point = cssPoint(tabId, args.point);
  return {
    state: [],
    aim: async (session) => ({ at: point, node: await guardPoint(session, tabId, point), moved: false }),
  };
}

// A point in CSS pixels of the viewport: the viewport check, the hit test, and the
// guard of the frame there (spec 17.3, Click, record item 12). It gives the hit node.
async function guardPoint(session: CdpSession, tabId: number, point: Point, view?: Viewport): Promise<NodeRef> {
  const hit = await aimPoint(session, tabId, point, view);
  guardSession(tabId, hit.sessionId);
  return hit;
}

export function aimOf(tabId: number, args: Record<string, unknown>): Aim {
  const target = targetOf(tabId, args);
  return async (session) => (await target.aim(session)).at;
}

// Spec 17.3, Results, item 3. With page_changed, the page block holds at most
// ACT_ITEMS interactive items of the new generation and `more_cursor` past them. A
// dialog that ended the quiet wait gives `dialog` and the page dialog. A tab that the
// action opened gives `new_tab` (spec 17.3, New tabs). `method` is the method of the
// steps, when they name one.
export async function actResult(call: ToolCall, tabId: number, quiet: QuietResult, method?: ActMethod): Promise<ActBody> {
  const table = quiet.pageChanged ? tableOf(tabId) : undefined;
  if (quiet.pageChanged && table === undefined) throw new ToolError(detachedError(tabId));
  const listed = table === undefined ? undefined : pageItems(table, "interactive", 0, ACT_ITEMS);
  const newTab = await newTabOf(call);
  const header = await loadedPage(call.client, tabId);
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

function quietLimit(call: ToolCall): number {
  return (call.args.quiet_ms as number | undefined) ?? DEFAULT_QUIET_MS;
}

// The shared steps of an action: focus emulation on, the mark of the quiet wait, the
// tool steps, the quiet wait, and focus emulation off, also on a throw (spec 17.3,
// Click, item 1, and Order in the extension). Then the result. A dialog that opens at
// any of them, also in a command that Chrome then does not answer, returns the act at
// once with the dialog (spec 17.3, Dialogs, items 3 and 8). sendInput stops the input,
// and a send after the answer is refused. Steps that end can name the method of the
// result.
export async function actOn(
  session: CdpSession,
  call: ToolCall,
  steps: () => Promise<ActMethod | void>,
): Promise<ActBody> {
  const tabId = call.args.tab_id as number;
  const limit = quietLimit(call);
  // A dialog that opened after the gate of dispatch: no focus emulation goes out.
  const shown = dialogOf(tabId);
  if (shown !== null) return actResult(call, tabId, withDialog(tabId, shown));
  const work = session.withFocus(tabId, async () => {
    const mark = quietMark(tabId); // In the turn before the first input.
    const method = (await steps()) ?? undefined;
    return { quiet: await quietWait(session, tabId, limit, mark), method };
  });
  const raced = await raceDialog(tabId, work);
  if ("dialog" in raced) return actResult(call, tabId, withDialog(tabId, raced.dialog));
  return actResult(call, tabId, raced.value.quiet, raced.value.method);
}

// click, double_click, right_click, and hover (spec 17.3, Click, item 4): the path to
// the hit-tested center, then `clicks` pairs of press and release. hover sends only
// the path.
function mouseAction(button: MouseButton, clicks: number): ActStep {
  return (session, call) => {
    const tabId = call.args.tab_id as number;
    const modifiers = modifierMask(call.args.modifiers);
    const aim = aimOf(tabId, call.args);
    return actOn(session, call, async () => {
      await clickAt(session, tabId, await aim(session), { button, clicks, modifiers });
    });
  };
}

// The name of a target in a fix: its ref, or the node at a point.
function nameOf(target: Target): string {
  return target.ref ?? "The node at the point";
}

// D33 (spec 17.3, Type and key, item 1).
function useTypeSecretError(): ProtocolError {
  return {
    code: "use_type_secret",
    message: "The target is a password field.",
    fix: "This is a password field. Ask the user to type the password.",
    source: "builtin",
  };
}

// D34 (spec 17.3, Type and key, item 2, and Select, UC37): the fix names the role and
// find. A node that came after the last read has no role here, so it is `none`, and
// the fix names no page text.
function wrongNodeError(name: string, role: string | undefined, none: string, needs: string): ProtocolError {
  const what = role === undefined ? none : `${/^[aeiou]/i.test(role) ? "an" : "a"} ${role}`;
  return {
    code: "bad_args",
    message: `${name} is ${what}.`,
    fix: `${name} is ${what}. ${needs} Call find to get one.`,
    source: "builtin",
  };
}

// D44 (spec 17.3, Click, item 5).
function readOnlyError(name: string): ProtocolError {
  return {
    code: "bad_args",
    message: `${name} is read only.`,
    fix: `${name} is read only. Call find to get another field.`,
    source: "builtin",
  };
}

// The input types of a text field (spec 17.3, Type and key, item 2). "" is no type.
const TEXT_TYPES = new Set(["", "text", "search", "email", "url", "tel", "number"]);

// The checks of a type target before any key (spec 17.3, Type and key, items 1 to 3,
// and Click, item 5). DOM.describeNode needs no DOM.enable, and gives the `type` as
// the page wrote it, so the password check ignores case (the I6 record). A password
// field sets `masked` on the response, so the audit line says that the text was for
// one. A text field is a text INPUT, a TEXTAREA, or a node with contenteditable. A
// field is read only by the tree state of the ref or by the DOM attribute.
async function checkField(session: CdpSession, call: ToolCall, target: Target, node: NodeRef): Promise<void> {
  const tabId = call.args.tab_id as number;
  const described = await describe(session, tabId, node);
  const tag = text(described.nodeName).toUpperCase();
  const type = (attributeOf(described, "type") ?? "").toLowerCase();
  if (tag === "INPUT" && type === "password") {
    call.masked = true;
    throw new ToolError(useTypeSecretError());
  }
  const formField = (tag === "INPUT" && TEXT_TYPES.has(type)) || tag === "TEXTAREA";
  const editable = attributeOf(described, "contenteditable")?.toLowerCase();
  if (!formField && (editable === undefined || editable === "false")) {
    const role = target.role ?? nodeOf(tabId, node.sessionId, node.backendNodeId)?.role;
    throw new ToolError(wrongNodeError(nameOf(target), role, "not a text field", "type needs a textbox."));
  }
  if (target.state.includes("readonly") || (formField && attributeOf(described, "readonly") !== undefined)) {
    throw new ToolError(readOnlyError(nameOf(target)));
  }
}

// The focus of a ref target: the box, the scroll, and the hit test, then DOM.focus in
// the session of the node. Key events go to the top session (spec 17.3, Frames).
async function focusRef(session: CdpSession, tabId: number, target: Target): Promise<void> {
  await focusNode(session, tabId, (await target.aim(session)).node);
}

// DOM.focus in the session of the node.
async function focusNode(session: CdpSession, tabId: number, node: NodeRef): Promise<void> {
  await session.send(tabId, "DOM.focus", { backendNodeId: node.backendNodeId }, node.sessionId);
}

// type (spec 17.3, Type and key, items 1 to 4): the checks of the node, then a ref
// gets DOM.focus, and a point is clicked, and the text goes to the focused node.
const typeAction: ActStep = (session, call) => {
  const tabId = call.args.tab_id as number;
  const value = text(call.args.text);
  const target = targetOf(tabId, call.args);
  return actOn(session, call, async () => {
    if (target.node !== undefined) {
      await checkField(session, call, target, target.node);
      await focusRef(session, tabId, target);
    } else {
      const { at, node } = await target.aim(session);
      await checkField(session, call, target, node);
      await clickAt(session, tabId, at);
    }
    await typeText(session, tabId, value);
  });
};

// key (spec 17.3, Type and key, item 5): a ref gets the focus, a point is clicked, and
// with no target the key goes to the focused node. On macOS the keyDown has the editing
// command of the chord.
const keyAction: ActStep = (session, call) => {
  const tabId = call.args.tab_id as number;
  const modifiers = modifierMask(call.args.modifiers);
  const key = keyOf(text(call.args.key));
  const commands = onMac() ? commandsOf(key.code, modifiers) : [];
  const target = call.args.ref === undefined && call.args.point === undefined ? undefined : targetOf(tabId, call.args);
  return actOn(session, call, async () => {
    if (target?.node !== undefined) await focusRef(session, tabId, target);
    else if (target !== undefined) await clickAt(session, tabId, (await target.aim(session)).at);
    await pressKey(session, tabId, key, modifiers, commands);
  });
};

// The wheel point of scroll by dx and dy: `point`, or the center of the viewport. It
// gets the checks of a point target, so a wheel over a frame of another site is refused.
async function wheelPoint(session: CdpSession, tabId: number, point: Point | undefined): Promise<Point> {
  if (point !== undefined) {
    await guardPoint(session, tabId, point);
    return point;
  }
  const view = await viewportOf(session, tabId);
  const center = { x: Math.floor(view.width / 2), y: Math.floor(view.height / 2) };
  await guardPoint(session, tabId, center, view);
  return center;
}

// scroll (spec 18, item 8): with a ref, the wheel steps of #131 toward the node, then
// DOM.scrollIntoViewIfNeeded after WHEEL_STEPS, with method fallback. A scroll does not
// act on the node, so a disabled ref scrolls too. With dx and dy, wheel steps of at
// most WHEEL_DELTA px at the wheel point. A step can bring a frame of another site
// under the point, and such a frame has its own session (the I3 record), so on a tab
// with frame sessions each step gets the checks of the point again.
const scrollAction: ActStep = (session, call) => {
  const tabId = call.args.tab_id as number;
  const { ref } = call.args;
  if (typeof ref === "string") {
    const target = resolveRef(tabId, ref);
    guardFrame(tabId, target.frameId);
    const node = { sessionId: target.sessionId, backendNodeId: target.backendNodeId };
    return actOn(session, call, async () => ((await scrollRef(session, tabId, ref, node)) ? "fallback" : undefined));
  }
  const point = call.args.point === undefined ? undefined : cssPoint(tabId, call.args.point);
  const dx = (call.args.dx as number | undefined) ?? 0;
  const dy = (call.args.dy as number | undefined) ?? 0;
  return actOn(session, call, async () => {
    const at = await wheelPoint(session, tabId, point);
    for (const [index, [deltaX, deltaY]] of wheelSteps(dx, dy).entries()) {
      if (index > 0 && (stateOf(tabId)?.sessions.size ?? 0) > 0) await guardPoint(session, tabId, at);
      await wheelAt(session, tabId, at, deltaX, deltaY);
    }
  });
};

// An option of a <select>: its label and its value, as HTMLOptionElement gives them.
interface SelectOption {
  label: string;
  value: string;
}

// The HTML white space of a label collapses to one space, with none at the ends. Other
// white space, as a no-break space, stays.
function collapse(value: string): string {
  return value.replace(/[\t\n\f\r ]+/g, " ").replace(/^ | $/g, "");
}

function childrenOf(node: DomNode): DomNode[] {
  return Array.isArray(node.children) ? node.children.map((child) => objectOf(child) as DomNode) : [];
}

// The text of the text nodes under a described node.
function textOf(node: DomNode): string {
  return text(node.nodeName) === "#text" ? text(node.nodeValue) : childrenOf(node).map(textOf).join("");
}

// The options of a described <select> in page order, also in an <optgroup>. The label
// is the label attribute, else the text, and the value is the value attribute, else the
// text (the HTML spec, from general knowledge).
function optionsOf(select: DomNode): SelectOption[] {
  const options: SelectOption[] = [];
  for (const child of childrenOf(select)) {
    if (text(child.nodeName).toUpperCase() !== "OPTION") {
      options.push(...optionsOf(child));
      continue;
    }
    const own = collapse(textOf(child));
    options.push({ label: collapse(attributeOf(child, "label") ?? "") || own, value: attributeOf(child, "value") ?? own });
  }
  return options;
}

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
// the same label in any case, because type-ahead ignores case.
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
  const row = tableOf(tabId)?.rows.find(
    (entry) => entry.backendNodeId === node.backendNodeId && entry.sessionId === node.sessionId,
  );
  return row?.role === "combobox" ? (row.value ?? "") : undefined;
}

// A value of the tree shows a label. The tree cuts a value at VALUE_LIMIT code points
// (spec 17.3, Results, item 1), so a value that long shows the start of the label.
function showsLabel(value: string, label: string): boolean {
  const shown = collapse(value);
  return [...value].length >= VALUE_LIMIT ? label.startsWith(shown) : shown === label;
}

// select (spec 17.3, Select, D13, and the I8 record): the node must be a <select> with
// an option of that label or value, which type-ahead can single out. Then DOM.focus in
// the session of the node, and a key press for each character of the label on the top
// session (type-ahead), unless the tree shows that option already: type-ahead moves
// off the current option at the first key, as for a one-letter label. The row of
// select has no box, scroll, or hit test. After the quiet wait, the stored tree must
// show the label.
const selectAction: ActStep = async (session, call) => {
  const tabId = call.args.tab_id as number;
  const target = targetOf(tabId, call.args);
  const ref = target.ref!; // select takes a ref only (the daemon checks it).
  const node = target.node!;
  const wanted = text(call.args.option);
  let label: string | undefined;
  const body = await actOn(session, call, async () => {
    const described = await describe(session, tabId, node, true);
    if (text(described.nodeName).toUpperCase() !== "SELECT") {
      throw new ToolError(wrongNodeError(ref, target.role, "not a select list", "select needs a <select> list."));
    }
    const options = optionsOf(described);
    const option = options.find((entry) => entry.label === wanted || entry.value === wanted);
    if (option === undefined) throw new ToolError(noOptionError());
    const folded = option.label.toLowerCase();
    if (folded === "" || options.some((other) => other !== option && other.label.toLowerCase() === folded)) {
      throw new ToolError(untypableError(ref));
    }
    await focusNode(session, tabId, node);
    label = option.label;
    const shown = shownValue(tabId, node);
    if (shown === undefined || !showsLabel(shown, label)) await pressText(session, tabId, label);
    return "keys";
  });
  const shown = label === undefined || body.result.dialog !== undefined ? undefined : shownValue(tabId, node);
  if (shown !== undefined && !showsLabel(shown, label!)) throw new ToolError(notChosenError(ref));
  return body;
};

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
// own, so the page does not move back. Then the path to the source, the press, the
// moves with the button down, and the release at the target.
const dragAction: ActStep = (session, call) => {
  const tabId = call.args.tab_id as number;
  const from = targetOf(tabId, call.args);
  const to = targetOf(tabId, { ref: call.args.to_ref, point: call.args.to_point });
  return actOn(session, call, async () => {
    let start = await from.aim(session);
    const end = await to.aim(session);
    if (end.moved) {
      if (from.ref === undefined) throw new ToolError(apartError());
      start = await from.aim(session, false).catch((thrown: unknown) => {
        // The only bad_args of the aim of a ref is the source out of view.
        throw thrown instanceof ToolError && thrown.error.code === "bad_args" ? new ToolError(apartError()) : thrown;
      });
    }
    await dragTo(session, tabId, start.at, end.at);
  });
};

// The answer to a JavaScript dialog (spec 17.3, Dialogs, item 5). No focus emulation,
// because Page.handleJavaScriptDialog is a browser command (Click, item 1). Then the
// input reply of the act that met the dialog, if one is out, and the quiet wait. A
// dialog that Chrome did not report, as one open before Page.enable or at a detach (the
// mark), has no state here and gets bad_args; #163 decides its answer.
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
  const quiet = "dialog" in raced ? withDialog(tabId, raced.dialog) : await quietWait(session, tabId, quietLimit(call), mark);
  return actResult(call, tabId, quiet);
};

const ACTIONS: Record<string, ActStep> = {
  click: mouseAction("left", 1),
  double_click: mouseAction("left", 2),
  right_click: mouseAction("right", 1),
  hover: mouseAction("left", 0),
  type: typeAction,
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
