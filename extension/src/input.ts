// The mouse of each tab (spec 17.3, Click, item 4, D12): the last pointer point and
// the buttons that are down, in worker memory. All mouse input goes to the top session
// in page coordinates (spec 17.3, Frames). resetTab drops the state of a tab through
// the hook in worker.ts (spec 17.3, Reset), Stop (#138) releases them with `releaseAll`,
// and a cancel of the client releases those of its tab with `releaseTab` (spec 17.5,
// Cancel of a call). Every input command goes out through `sendInput`, which races the
// dialog of the tab (spec 17.3, Dialogs, item 3), and the key events and insertText of
// #133 and the drag and wheel steps of #134 use it too.

import type { CdpSession } from "./cdp.js";
import { dialogOf, keepReply, raceDialog } from "./dialog.js";
import { topCommittedAt } from "./tab_state.js";

export const MOUSE_METHOD = "Input.dispatchMouseEvent";
export const CANCEL_DRAG_METHOD = "Input.cancelDragging";
// The first values of D12. M3 tunes them.
export const MOVE_STEPS = 5;
export const MOVE_MS = 75; // The whole path of the moves.
export const PRESS_MS = 60; // From mousePressed to mouseReleased, and between two pairs.
export const DRAG_STEPS = 10; // The moves of a drag with the button down (the I7 record).
export const WHEEL_DELTA = 120; // At most, on each axis, in one wheel step of scroll by dx and dy.

export type MouseButton = "left" | "right" | "middle";

export interface Point {
  x: number;
  y: number;
}

// The CDP bits of MouseEvent.buttons and of the modifiers (the CDP docs).
const BUTTON_BITS: Record<MouseButton, number> = { left: 1, right: 2, middle: 4 };
const MODIFIER_BITS: Record<string, number> = { Alt: 1, Control: 2, Meta: 4, Shift: 8 };

// With no move yet, the path starts at the top left corner of the viewport, as in
// Puppeteer and Playwright (from general knowledge).
const START: Point = { x: 0, y: 0 };

interface Pointer {
  at: Point;
  down: Set<MouseButton>;
  dragging: boolean;
}

// A send on the link of a tab that no call owns, as the release of Stop (cdp.ts sendRaw).
export type RawSend = (tabId: number, method: string, params?: object) => Promise<void>;

const pointers = new Map<number, Pointer>();

function pointerOf(tabId: number): Pointer {
  let pointer = pointers.get(tabId);
  if (pointer === undefined) {
    pointer = { at: START, down: new Set(), dragging: false };
    pointers.set(tabId, pointer);
  }
  return pointer;
}

// The buttons that are down on the tab, for the release of Stop (#138).
export function buttonsDown(tabId: number): MouseButton[] {
  return [...(pointers.get(tabId)?.down ?? [])];
}

// The drag state: dragTo sets it from its press to its end, so that Stop also cancels
// the drag (spec 17.3, Stop, item 2, D16). A reset clears it.
function setDragging(tabId: number, dragging: boolean): void {
  const pointer = dragging ? pointerOf(tabId) : pointers.get(tabId);
  if (pointer !== undefined) pointer.dragging = dragging;
}

export function isDragging(tabId: number): boolean {
  return pointers.get(tabId)?.dragging ?? false;
}

// The last pointer point of the tab, in page coordinates.
export function pointerAt(tabId: number): Point {
  return pointers.get(tabId)?.at ?? START;
}

// The reset hook (spec 17.3, Reset).
export function dropInput(tabId: number): void {
  pointers.delete(tabId);
}

// The daemon checks that `modifiers` is a list of distinct names of these four.
export function modifierMask(modifiers: unknown): number {
  if (!Array.isArray(modifiers)) return 0;
  return modifiers.reduce((mask: number, name: unknown) => mask | (MODIFIER_BITS[String(name)] ?? 0), 0);
}

// The CDP mask of the buttons that are down on the tab.
function buttonMask(tabId: number): number {
  let mask = 0;
  for (const button of pointers.get(tabId)?.down ?? []) mask |= BUTTON_BITS[button];
  return mask;
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// A dialog stopped the input of an action. The act or the link_click navigate that sent
// it has its answer from the dialog signal already (quiet.ts, runSteps), so this only
// ends the steps.
class DialogMet extends Error {}

// With a dialog open, no input goes out. A press or a release checks this before it
// changes the input state, so a button counts as down only when its press went out.
function refuseOnDialog(tabId: number): void {
  if (dialogOf(tabId) !== null) throw new DialogMet();
}

// A new document drops a key, an insertText, or a wheel step that comes before its first frame,
// and Chrome still answers the command with no error. In a tab that LBA opened, which is in
// the background, the first frame comes only after focus emulation is on, so the first act
// after a load lost the first keys of its text, or all of them on a loaded machine (#374,
// #375). A document older than about 500 ms dropped no input. A mouse move is not dropped:
// Chrome answers it after a frame of the page, and a click sends its moves before its press
// (spec 17.3, Type and key, item 15). So such input waits until INPUT_READY_MS after the
// commit of the top document.
export const INPUT_READY_MS = 1_000;

function dropsBeforeFrame(method: string, params: object): boolean {
  return method !== MOUSE_METHOD || (params as { type?: unknown }).type === "mouseWheel";
}

// The wait of a new document, raced with the dialog of the tab. A document that committed
// before the attach, or more than INPUT_READY_MS ago, waits for nothing.
async function inputReady(tabId: number): Promise<void> {
  const committed = topCommittedAt(tabId);
  const left = committed === undefined ? 0 : committed + INPUT_READY_MS - Date.now();
  if (left <= 0) return;
  if ("dialog" in (await raceDialog(tabId, sleep(left)))) throw new DialogMet();
}

// The one send of every input command, on the top session. With a dialog open, no input
// goes out, and input that a new document drops waits for it first (inputReady). A dialog
// that opens while the reply is out ends the action, and the reply, which Chrome holds
// until the dialog closes (I2), stays for act dialog. The input state stays as it is, so
// Stop (#138) still releases a button that is down.
export async function sendInput(session: CdpSession, tabId: number, method: string, params: object): Promise<void> {
  refuseOnDialog(tabId);
  if (dropsBeforeFrame(method, params)) await inputReady(tabId);
  const reply = session.send(tabId, method, params);
  if ("dialog" in (await raceDialog(tabId, reply))) {
    keepReply(tabId, reply);
    throw new DialogMet();
  }
}

export function mouseEvent(session: CdpSession, tabId: number, params: object): Promise<void> {
  return sendInput(session, tabId, MOUSE_METHOD, params);
}

// The release of one tab (spec 17.3, Stop, item 2, D16): one mouseReleased for each
// button that is down, at the last point, then Input.cancelDragging during a drag. The
// buttons count as up from this turn, and the abort of Stop or the end of the cancel that
// follows ends the call, so a handler that runs on sends no second release. No call owns
// these sends, so they do not go through mouseEvent. Stop releases each tab (releaseAll),
// and a cancel of the client the tab of its call (spec 17.5, Cancel of a call).
export function releaseTab(tabId: number, send: RawSend): Promise<void>[] {
  const pointer = pointers.get(tabId);
  if (pointer === undefined) return [];
  const sent: Promise<void>[] = [];
  for (const button of [...pointer.down]) {
    pointer.down.delete(button);
    const params = { type: "mouseReleased", ...pointer.at, modifiers: 0, button, buttons: buttonMask(tabId), clickCount: 1 };
    sent.push(send(tabId, MOUSE_METHOD, params));
  }
  if (pointer.dragging) {
    pointer.dragging = false;
    sent.push(send(tabId, CANCEL_DRAG_METHOD));
  }
  return sent;
}

// The release of Stop: each tab with a button down or a drag, before the abort.
export function releaseAll(send: RawSend): Promise<void>[] {
  return [...pointers.keys()].flatMap((tabId) => releaseTab(tabId, send));
}

// `steps` moves on a straight line from the last point, MOVE_MS / MOVE_STEPS apart,
// with the buttons that are down. A path has MOVE_STEPS moves and no button of the move
// itself (D12), and a drag has DRAG_STEPS moves with the left button (the I7 record).
// The point moves with each answered move, so a handler that a reset ended leaves no
// point behind.
export async function moveTo(
  session: CdpSession,
  tabId: number,
  to: Point,
  modifiers = 0,
  { steps = MOVE_STEPS, button = "none" }: { steps?: number; button?: MouseButton | "none" } = {},
): Promise<void> {
  const from = pointerAt(tabId);
  for (let step = 1; step <= steps; step++) {
    const at = {
      x: from.x + ((to.x - from.x) * step) / steps,
      y: from.y + ((to.y - from.y) * step) / steps,
    };
    await mouseEvent(session, tabId, { type: "mouseMoved", ...at, modifiers, button, buttons: buttonMask(tabId) });
    pointerOf(tabId).at = at;
    await sleep(MOVE_MS / MOVE_STEPS);
  }
}

function setButton(pointer: Pointer, button: MouseButton, down: boolean): void {
  if (down) pointer.down.add(button);
  else pointer.down.delete(button);
}

// A press or a release changes the state of its button from the turn it goes out, so a
// Stop during the reply releases a pressed button and sends no second release. When the
// send fails for a reason other than a dialog, the button gets back the state it had
// before: the call had ended (a Stop or the limit) and the event never went out, or
// Chrome refused it. So a failed press does not lift a button that an earlier call left
// down, and a failed release leaves the button down for Stop. An event that met a dialog
// went out, and Chrome holds its reply until the dialog closes (I2). After a reset, the
// old state goes to the pointer that the reset dropped, so it changes nothing.
async function buttonEvent(
  session: CdpSession,
  tabId: number,
  type: "mousePressed" | "mouseReleased",
  button: MouseButton,
  clickCount: number,
  modifiers: number,
): Promise<void> {
  refuseOnDialog(tabId);
  const pointer = pointerOf(tabId);
  const wasDown = pointer.down.has(button);
  setButton(pointer, button, type === "mousePressed");
  try {
    await mouseEvent(session, tabId, {
      type,
      ...pointer.at,
      modifiers,
      button,
      buttons: buttonMask(tabId),
      clickCount,
    });
  } catch (thrown) {
    if (!(thrown instanceof DialogMet)) setButton(pointer, button, wasDown);
    throw thrown;
  }
}

export function pressButton(
  session: CdpSession,
  tabId: number,
  button: MouseButton,
  clickCount: number,
  modifiers = 0,
): Promise<void> {
  return buttonEvent(session, tabId, "mousePressed", button, clickCount, modifiers);
}

export function releaseButton(
  session: CdpSession,
  tabId: number,
  button: MouseButton,
  clickCount: number,
  modifiers = 0,
): Promise<void> {
  return buttonEvent(session, tabId, "mouseReleased", button, clickCount, modifiers);
}

// The path to `at`, then `clicks` pairs of press and release with clickCount 1, 2, ...
// PRESS_MS apart. 0 clicks is a hover.
export async function clickAt(
  session: CdpSession,
  tabId: number,
  at: Point,
  { button = "left", clicks = 1, modifiers = 0 }: { button?: MouseButton; clicks?: number; modifiers?: number } = {},
): Promise<void> {
  await moveTo(session, tabId, at, modifiers);
  for (let count = 1; count <= clicks; count++) {
    if (count > 1) await sleep(PRESS_MS);
    await pressButton(session, tabId, button, count, modifiers);
    await sleep(PRESS_MS);
    await releaseButton(session, tabId, button, count, modifiers);
  }
}

// A drag (spec 17.3, Drag, D15, and the I7 record): the path to `from`, a press of the
// left button, DRAG_STEPS moves to `to` with the button down, and the release there.
// The drag state is on from the turn of the press, so a Stop during the drag sends
// Input.cancelDragging after its release (Stop, item 2, D16), and it goes off at the
// end of the drag on every way out.
export async function dragTo(session: CdpSession, tabId: number, from: Point, to: Point): Promise<void> {
  await moveTo(session, tabId, from);
  setDragging(tabId, true);
  try {
    await pressButton(session, tabId, "left", 1);
    await moveTo(session, tabId, to, 0, { steps: DRAG_STEPS, button: "left" });
    await releaseButton(session, tabId, "left", 1);
  } finally {
    setDragging(tabId, false);
  }
}

// One wheel step at `at`, with no move before it. The next path starts at `at`, where
// the wheel was.
export async function wheelAt(
  session: CdpSession,
  tabId: number,
  at: Point,
  deltaX: number,
  deltaY: number,
  modifiers = 0,
): Promise<void> {
  await mouseEvent(session, tabId, {
    type: "mouseWheel",
    ...at,
    modifiers,
    button: "none",
    buttons: buttonMask(tabId),
    deltaX,
    deltaY,
  });
  pointerOf(tabId).at = at;
}

// The wheel steps of scroll by dx and dy (spec 18, item 8.1): at most WHEEL_DELTA px
// on each axis, the rest in the last step, so dy 600 gives 5 steps of 120.
export function wheelSteps(dx: number, dy: number): [deltaX: number, deltaY: number][] {
  const part = (rest: number): number => Math.sign(rest) * Math.min(WHEEL_DELTA, Math.abs(rest));
  const steps: [number, number][] = [];
  for (let restX = dx, restY = dy; restX !== 0 || restY !== 0; ) {
    const step: [number, number] = [part(restX), part(restY)];
    steps.push(step);
    restX -= step[0];
    restY -= step[1];
  }
  return steps;
}
