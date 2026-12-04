// The key events of act type and key (spec 17.3, Type and key, items 4 and 5, D12 and
// D14). One keyDown with `key`, `code`, `windowsVirtualKeyCode`, and `text`, then one
// keyUp, from a US layout table. Every key event and insertText goes out on the top
// session through `sendInput` (spec 17.3, Frames, and Dialogs, record item 10). A secret
// goes in as one insertText of the whole value, with no key event (insertWhole, #546).
//
// The layout rows come from the code rows of Puppeteer's USKeyboardLayout.ts
// (packages/puppeteer-core/src/common/USKeyboardLayout.ts, main at e82d6560, fetched
// 2026-11-17; Copyright 2017 Google Inc., Apache-2.0): each main key with its value
// and its value with Shift. Puppeteer's own rows for the characters * + - / give the
// numeric keypad, and this table gives the main keys. The macOS map is
// macEditingCommands.ts of Playwright (packages/playwright-core/src/server/, main at
// cb59312a, fetched 2026-11-17; Copyright 2017 Google Inc., modifications copyright
// Microsoft Corporation, Apache-2.0), used as crInput.ts uses it. See NOTICE.

import type { CdpSession } from "./cdp.js";
import { sendInput } from "./input.js";

export const KEY_METHOD = "Input.dispatchKeyEvent";
export const INSERT_METHOD = "Input.insertText";
export const LONG_TEXT = 200; // Code points. Longer text goes in one insertText (D12).
// The type-ahead of a <select> starts a new text after a pause of about 1 s between two
// key presses (between 935 and 1009 ms on Chrome 158), and this is that pause with a
// margin (spec 17.3, Select, the record of #199).
export const TYPE_AHEAD_MS = 1100;

// The CDP modifier bits (the CDP docs), as modifierMask in input.ts gives them.
const ALT = 1;
const CONTROL = 2;
const META = 4;
const SHIFT = 8;

// A key of the layout. `text` is the character that a key press types, if any.
export interface KeyDef {
  key: string;
  code: string;
  keyCode: number;
  text?: string;
}

// A main key: its code, its windowsVirtualKeyCode, its value, and its value with Shift.
type Row = readonly [code: string, keyCode: number, key: string, shifted: string];

const LETTERS = [..."abcdefghijklmnopqrstuvwxyz"].map(
  (key): Row => [`Key${key.toUpperCase()}`, key.toUpperCase().charCodeAt(0), key, key.toUpperCase()],
);
const DIGITS = [...")!@#$%^&*("].map((shifted, digit): Row => [`Digit${digit}`, 48 + digit, String(digit), shifted]);
const PUNCTUATION: readonly Row[] = [
  ["Semicolon", 186, ";", ":"],
  ["Equal", 187, "=", "+"],
  ["Comma", 188, ",", "<"],
  ["Minus", 189, "-", "_"],
  ["Period", 190, ".", ">"],
  ["Slash", 191, "/", "?"],
  ["Backquote", 192, "`", "~"],
  ["BracketLeft", 219, "[", "{"],
  ["Backslash", 220, "\\", "|"],
  ["BracketRight", 221, "]", "}"],
  ["Quote", 222, "'", '"'],
];

// The key names of spec 17.3, Tool inputs, field rule 4. Enter types "\r", as in
// Puppeteer, and Space types a space.
const NAMED: Readonly<Record<string, KeyDef>> = {
  Enter: { key: "Enter", code: "Enter", keyCode: 13, text: "\r" },
  Tab: { key: "Tab", code: "Tab", keyCode: 9 },
  Escape: { key: "Escape", code: "Escape", keyCode: 27 },
  Backspace: { key: "Backspace", code: "Backspace", keyCode: 8 },
  Delete: { key: "Delete", code: "Delete", keyCode: 46 },
  Space: { key: " ", code: "Space", keyCode: 32, text: " " },
  ArrowUp: { key: "ArrowUp", code: "ArrowUp", keyCode: 38 },
  ArrowDown: { key: "ArrowDown", code: "ArrowDown", keyCode: 40 },
  ArrowLeft: { key: "ArrowLeft", code: "ArrowLeft", keyCode: 37 },
  ArrowRight: { key: "ArrowRight", code: "ArrowRight", keyCode: 39 },
  Home: { key: "Home", code: "Home", keyCode: 36 },
  End: { key: "End", code: "End", keyCode: 35 },
  PageUp: { key: "PageUp", code: "PageUp", keyCode: 33 },
  PageDown: { key: "PageDown", code: "PageDown", keyCode: 34 },
};

// The characters of the table, each with its key and whether it needs Shift. "\n" and
// "\r" are Enter (spec 17.3, Type and key, item 4).
const CHARS = new Map<string, { def: KeyDef; shift: boolean }>([
  [" ", { def: NAMED.Space, shift: false }],
  ["\r", { def: NAMED.Enter, shift: false }],
  ["\n", { def: NAMED.Enter, shift: false }],
]);
for (const [code, keyCode, key, shifted] of [...LETTERS, ...DIGITS, ...PUNCTUATION]) {
  CHARS.set(key, { def: { key, code, keyCode, text: key }, shift: false });
  CHARS.set(shifted, { def: { key: shifted, code, keyCode, text: shifted }, shift: true });
}

// The macOS editing commands of Playwright, by chord: the modifiers in the order Shift,
// Control, Alt, Meta, then the code. The rows are as Playwright has them, also those of
// keys that act key does not take.
export const MAC_COMMANDS: Readonly<Record<string, string | readonly string[]>> = {
  Backspace: "deleteBackward:",
  Enter: "insertNewline:",
  NumpadEnter: "insertNewline:",
  Escape: "cancelOperation:",
  ArrowUp: "moveUp:",
  ArrowDown: "moveDown:",
  ArrowLeft: "moveLeft:",
  ArrowRight: "moveRight:",
  F5: "complete:",
  Delete: "deleteForward:",
  Home: "scrollToBeginningOfDocument:",
  End: "scrollToEndOfDocument:",
  PageUp: "scrollPageUp:",
  PageDown: "scrollPageDown:",
  "Shift+Backspace": "deleteBackward:",
  "Shift+Enter": "insertNewline:",
  "Shift+NumpadEnter": "insertNewline:",
  "Shift+Escape": "cancelOperation:",
  "Shift+ArrowUp": "moveUpAndModifySelection:",
  "Shift+ArrowDown": "moveDownAndModifySelection:",
  "Shift+ArrowLeft": "moveLeftAndModifySelection:",
  "Shift+ArrowRight": "moveRightAndModifySelection:",
  "Shift+F5": "complete:",
  "Shift+Delete": "deleteForward:",
  "Shift+Home": "moveToBeginningOfDocumentAndModifySelection:",
  "Shift+End": "moveToEndOfDocumentAndModifySelection:",
  "Shift+PageUp": "pageUpAndModifySelection:",
  "Shift+PageDown": "pageDownAndModifySelection:",
  "Shift+Numpad5": "delete:",
  "Control+Tab": "selectNextKeyView:",
  "Control+Enter": "insertLineBreak:",
  "Control+NumpadEnter": "insertLineBreak:",
  "Control+Quote": "insertSingleQuoteIgnoringSubstitution:",
  "Control+KeyA": "moveToBeginningOfParagraph:",
  "Control+KeyB": "moveBackward:",
  "Control+KeyD": "deleteForward:",
  "Control+KeyE": "moveToEndOfParagraph:",
  "Control+KeyF": "moveForward:",
  "Control+KeyH": "deleteBackward:",
  "Control+KeyK": "deleteToEndOfParagraph:",
  "Control+KeyL": "centerSelectionInVisibleArea:",
  "Control+KeyN": "moveDown:",
  "Control+KeyO": ["insertNewlineIgnoringFieldEditor:", "moveBackward:"],
  "Control+KeyP": "moveUp:",
  "Control+KeyT": "transpose:",
  "Control+KeyV": "pageDown:",
  "Control+KeyY": "yank:",
  "Control+Backspace": "deleteBackwardByDecomposingPreviousCharacter:",
  "Control+ArrowUp": "scrollPageUp:",
  "Control+ArrowDown": "scrollPageDown:",
  "Control+ArrowLeft": "moveToLeftEndOfLine:",
  "Control+ArrowRight": "moveToRightEndOfLine:",
  "Shift+Control+Enter": "insertLineBreak:",
  "Shift+Control+NumpadEnter": "insertLineBreak:",
  "Shift+Control+Tab": "selectPreviousKeyView:",
  "Shift+Control+Quote": "insertDoubleQuoteIgnoringSubstitution:",
  "Shift+Control+KeyA": "moveToBeginningOfParagraphAndModifySelection:",
  "Shift+Control+KeyB": "moveBackwardAndModifySelection:",
  "Shift+Control+KeyE": "moveToEndOfParagraphAndModifySelection:",
  "Shift+Control+KeyF": "moveForwardAndModifySelection:",
  "Shift+Control+KeyN": "moveDownAndModifySelection:",
  "Shift+Control+KeyP": "moveUpAndModifySelection:",
  "Shift+Control+KeyV": "pageDownAndModifySelection:",
  "Shift+Control+Backspace": "deleteBackwardByDecomposingPreviousCharacter:",
  "Shift+Control+ArrowUp": "scrollPageUp:",
  "Shift+Control+ArrowDown": "scrollPageDown:",
  "Shift+Control+ArrowLeft": "moveToLeftEndOfLineAndModifySelection:",
  "Shift+Control+ArrowRight": "moveToRightEndOfLineAndModifySelection:",
  "Alt+Backspace": "deleteWordBackward:",
  "Alt+Enter": "insertNewlineIgnoringFieldEditor:",
  "Alt+NumpadEnter": "insertNewlineIgnoringFieldEditor:",
  "Alt+Escape": "complete:",
  "Alt+ArrowUp": ["moveBackward:", "moveToBeginningOfParagraph:"],
  "Alt+ArrowDown": ["moveForward:", "moveToEndOfParagraph:"],
  "Alt+ArrowLeft": "moveWordLeft:",
  "Alt+ArrowRight": "moveWordRight:",
  "Alt+Delete": "deleteWordForward:",
  "Alt+PageUp": "pageUp:",
  "Alt+PageDown": "pageDown:",
  "Shift+Alt+Backspace": "deleteWordBackward:",
  "Shift+Alt+Enter": "insertNewlineIgnoringFieldEditor:",
  "Shift+Alt+NumpadEnter": "insertNewlineIgnoringFieldEditor:",
  "Shift+Alt+Escape": "complete:",
  "Shift+Alt+ArrowUp": "moveParagraphBackwardAndModifySelection:",
  "Shift+Alt+ArrowDown": "moveParagraphForwardAndModifySelection:",
  "Shift+Alt+ArrowLeft": "moveWordLeftAndModifySelection:",
  "Shift+Alt+ArrowRight": "moveWordRightAndModifySelection:",
  "Shift+Alt+Delete": "deleteWordForward:",
  "Shift+Alt+PageUp": "pageUp:",
  "Shift+Alt+PageDown": "pageDown:",
  "Control+Alt+KeyB": "moveWordBackward:",
  "Control+Alt+KeyF": "moveWordForward:",
  "Control+Alt+Backspace": "deleteWordBackward:",
  "Shift+Control+Alt+KeyB": "moveWordBackwardAndModifySelection:",
  "Shift+Control+Alt+KeyF": "moveWordForwardAndModifySelection:",
  "Shift+Control+Alt+Backspace": "deleteWordBackward:",
  "Meta+NumpadSubtract": "cancel:",
  "Meta+Backspace": "deleteToBeginningOfLine:",
  "Meta+ArrowUp": "moveToBeginningOfDocument:",
  "Meta+ArrowDown": "moveToEndOfDocument:",
  "Meta+ArrowLeft": "moveToLeftEndOfLine:",
  "Meta+ArrowRight": "moveToRightEndOfLine:",
  "Shift+Meta+NumpadSubtract": "cancel:",
  "Shift+Meta+Backspace": "deleteToBeginningOfLine:",
  "Shift+Meta+ArrowUp": "moveToBeginningOfDocumentAndModifySelection:",
  "Shift+Meta+ArrowDown": "moveToEndOfDocumentAndModifySelection:",
  "Shift+Meta+ArrowLeft": "moveToLeftEndOfLineAndModifySelection:",
  "Shift+Meta+ArrowRight": "moveToRightEndOfLineAndModifySelection:",
  "Meta+KeyA": "selectAll:",
  "Meta+KeyC": "copy:",
  "Meta+KeyX": "cut:",
  "Meta+KeyV": "paste:",
  "Meta+KeyZ": "undo:",
  "Shift+Meta+KeyZ": "redo:",
};

const CHORD_ORDER: readonly (readonly [string, number])[] = [
  ["Shift", SHIFT],
  ["Control", CONTROL],
  ["Alt", ALT],
  ["Meta", META],
];

// The key of act key: a key name of field rule 4, or one printable character. The
// daemon checks the name. A character that is not in the table has no code.
export function keyOf(name: string): KeyDef {
  if (Object.hasOwn(NAMED, name)) return NAMED[name];
  return CHARS.get(name)?.def ?? { key: name, code: "", keyCode: 0, text: name };
}

// The editing commands of a chord on macOS, as crInput.ts takes them from the map: no
// command that inserts text, and no trailing colon, to match the Chromium names.
export function commandsOf(code: string, modifiers: number): string[] {
  const parts = CHORD_ORDER.filter(([, bit]) => (modifiers & bit) !== 0).map(([name]) => name);
  const chord = [...parts, code].join("+");
  const found = Object.hasOwn(MAC_COMMANDS, chord) ? MAC_COMMANDS[chord] : [];
  return (typeof found === "string" ? [found] : found)
    .filter((command) => !command.startsWith("insert"))
    .map((command) => command.slice(0, -1));
}

export type ClipboardOp = "copy" | "cut" | "paste";

// The clipboard command of a chord of act key (#419; spec 17.5, clipboard and the chords, item
// 4): copy, cut, or paste for Meta alone with c, x, or v in any case, else null, so a chord
// with another modifier beside Meta is none, as the map has no row for it. It reads the map on
// every platform, because the copy check and the paste prompt hold also where the keyDown
// carries no command.
export function clipboardOp(key: unknown, modifiers: number): ClipboardOp | null {
  const [command] = commandsOf(keyOf(typeof key === "string" ? key : "").code, modifiers);
  return command === "copy" || command === "cut" || command === "paste" ? command : null;
}

// macOS, as the worker sees it. status.ts reads the same source for `os`.
export function onMac(): boolean {
  const nav = globalThis.navigator as { userAgentData?: { platform?: unknown } } | undefined;
  return nav?.userAgentData?.platform === "macOS";
}

// The time of the last key press that LBA sent to each tab, for the type-ahead pause.
const pressedAt = new Map<number, number>();

// The reset hook (spec 17.3, Reset): drops the time of the last key press of the tab.
export function dropKeys(tabId: number): void {
  pressedAt.delete(tabId);
}

// The ms of the type-ahead pause that are left on the tab since its last key press: 0
// when none came in the pause. A clock set back gives at most the whole pause.
export function typeAheadLeft(tabId: number): number {
  const at = pressedAt.get(tabId);
  if (at === undefined) return 0;
  const since = Date.now() - at;
  return since < 0 ? TYPE_AHEAD_MS : Math.max(0, TYPE_AHEAD_MS - since);
}

// One keyDown and one keyUp on the top session. A key with text also sets `text` and
// `unmodifiedText`, except with Meta or Control, because Blink makes a key press only
// from a keyDown with text (spec 17.3, Type and key, item 5). The end of such a keyDown
// sets the time of the last key press of the tab, also when it throws: a dialog that
// opened while it was out ends the send after the page took the key.
export async function pressKey(
  session: CdpSession,
  tabId: number,
  def: KeyDef,
  modifiers: number,
  commands: readonly string[] = [],
): Promise<void> {
  const base = { key: def.key, code: def.code, windowsVirtualKeyCode: def.keyCode, modifiers };
  const typed = def.text !== undefined && (modifiers & (META | CONTROL)) === 0;
  try {
    await sendInput(session, tabId, KEY_METHOD, {
      type: "keyDown",
      ...base,
      ...(typed ? { text: def.text, unmodifiedText: def.text } : {}),
      ...(commands.length === 0 ? {} : { commands }),
    });
  } finally {
    if (typed) pressedAt.set(tabId, Date.now());
  }
  await sendInput(session, tabId, KEY_METHOD, { type: "keyUp", ...base });
}

// Key presses only, one for each character: from the table, with Shift for an
// upper-case letter or a shifted symbol, and a character that is not in the table as
// act key sends one (spec 17.3, Type and key, record item 8). The type-ahead of a
// <select> reads only key presses (D13, the I8 record), and the select row of spec
// 17.3, CDP, has no insertText.
export async function pressText(session: CdpSession, tabId: number, value: string): Promise<void> {
  for (const char of value) {
    const found = CHARS.get(char);
    await pressKey(session, tabId, found?.def ?? keyOf(char), found?.shift ? SHIFT : 0);
  }
}

// The text of act type into the focused node: one key press for each character of the
// table, with Shift for an upper-case letter or a shifted symbol, and Input.insertText
// for each other character. Text over LONG_TEXT code points goes in one insertText. With
// `insertNewlines` (form_fill), "\n" and "\r" go in through Input.insertText too, so no Enter
// key goes out and nothing submits (spec 17.5, form_fill, item 5; AM24). A "\r\n" pair is one
// line break there, as the value of a textarea holds it, so it goes in as one "\n" and not as
// two inserts. act type keeps Enter.
export async function typeText(
  session: CdpSession,
  tabId: number,
  value: string,
  { insertNewlines = false }: { insertNewlines?: boolean } = {},
): Promise<void> {
  const text = insertNewlines ? value.replaceAll("\r\n", "\n") : value;
  const chars = [...text];
  if (chars.length > LONG_TEXT) return sendInput(session, tabId, INSERT_METHOD, { text });
  for (const char of chars) {
    const found = insertNewlines && (char === "\n" || char === "\r") ? undefined : CHARS.get(char);
    if (found === undefined) await sendInput(session, tabId, INSERT_METHOD, { text: char });
    else await pressKey(session, tabId, found.def, found.shift ? SHIFT : 0);
  }
}

// A text with no "\n" and no "\r", for a single-line field (#550, AM82): the value sanitization of
// an <input> drops them too (HTML, from general knowledge), and Input.insertText of "\n" into an
// <input> submits its form (Chrome 158.0.8127.108, the row CC1-newline of #408).
export function oneLine(value: string): string {
  return value.replaceAll("\r", "").replaceAll("\n", "");
}

// A whole text in one Input.insertText on the top session (#546, AM81): the page gets one input
// event and no key event, so it never holds a part of the text. It is no key press, so it sets no
// time of the type-ahead pause (spec 17.3, Select, the record of #199, item 1). An empty text sends
// nothing, as for typeText.
export async function insertWhole(session: CdpSession, tabId: number, text: string): Promise<void> {
  if (text !== "") await sendInput(session, tabId, INSERT_METHOD, { text });
}

// The select-all of a form_fill field before its text, so the field ends with only its value
// (spec 17.5, form_fill, item 5): one press of a with Meta, with the editing command of the chord
// on macOS (selectAll), and with none elsewhere, as act key sends Meta+a. The press has no text,
// so it sets no time of the type-ahead pause.
export async function selectAll(session: CdpSession, tabId: number): Promise<void> {
  const key = keyOf("a");
  await pressKey(session, tabId, key, META, onMac() ? commandsOf(key.code, META) : []);
}
