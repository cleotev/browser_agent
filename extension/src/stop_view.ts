// The stop area of the side panel (spec 17.3, Stop, UI states A1 to A4): the Stop
// button, or the stopped notice and the Resume button, and the shortcut. The worker
// owns Stop and Resume, so a button only sends a message. Every string goes through
// textContent.

import { button, textElement } from "./prompt_view.js";
import type { PanelInputs, StopMessage } from "./store.js";
import { shortcutOf } from "./store.js";

const SVG_NS = "http://www.w3.org/2000/svg";
export const NO_KEY_TEXT = "The stop shortcut has no key. Set one in chrome://extensions/shortcuts.";

export interface StopView {
  stoppedAt: number | null;
  shortcut: string; // Empty when the command has no key (UC40).
}

export function selectStop(inputs: PanelInputs, shortcut: string): StopView {
  return { stoppedAt: inputs.stopped?.at ?? null, shortcut };
}

// The text of the stop-agent shortcut at the open of the panel (spec 17.3, Stop, item
// 7), or null when Chrome does not give it.
export async function readShortcut(): Promise<string | null> {
  try {
    return shortcutOf(await chrome.commands.getAll());
  } catch (thrown) {
    console.error(thrown);
    return null;
  }
}

function send(type: StopMessage["type"]): void {
  const message: StopMessage = { type };
  chrome.runtime.sendMessage(message).catch(console.error);
}

function wide(doc: Document, text: string, className: string, type: StopMessage["type"]): HTMLElement {
  const element = button(doc, text, () => send(type));
  element.className = className;
  return element;
}

// A 16 px warning triangle drawn with strokes, hidden from assistive technology.
function warnIcon(doc: Document): SVGSVGElement {
  const svg = doc.createElementNS(SVG_NS, "svg");
  const attributes = {
    width: "16",
    height: "16",
    viewBox: "0 0 16 16",
    fill: "none",
    stroke: "currentColor",
    "stroke-width": "1.5",
    "aria-hidden": "true",
  };
  for (const [name, value] of Object.entries(attributes)) svg.setAttribute(name, value);
  const path = doc.createElementNS(SVG_NS, "path");
  path.setAttribute("d", "M8 1.5 15 14.5H1ZM8 6v4M8 11.5v1");
  svg.append(path);
  return svg;
}

// A warning line: the icon, then its text. The stop area and the protected action
// prompt (Q2) put different text elements in it.
export function warnLine(doc: Document, text: HTMLElement): HTMLElement {
  const warning = doc.createElement("div");
  warning.className = "warn";
  warning.append(warnIcon(doc), text);
  return warning;
}

// UC40 (state A2).
function noKeyWarning(doc: Document): HTMLElement {
  return warnLine(doc, textElement(doc, "p", NO_KEY_TEXT));
}

function stoppedNotice(doc: Document, at: number): HTMLElement {
  const notice = doc.createElement("div");
  notice.className = "notice";
  notice.append(
    textElement(doc, "p", "The agent is stopped."),
    textElement(doc, "p", "Calls return stopped until you resume."),
    textElement(doc, "p", `Stopped at ${new Date(at).toTimeString().slice(0, 8)}`),
  );
  return notice;
}

// The shortcut only stops, so the stopped state says so when there is a key.
function shortcutLine(doc: Document, { stoppedAt, shortcut }: StopView): HTMLElement {
  if (shortcut === "") return textElement(doc, "p", "Shortcut: none");
  const only = stoppedAt === null ? "" : " (stops only)";
  return textElement(doc, "p", `Shortcut: ${shortcut}${only}`);
}

// A1 (A4 with no client), A2 with no key, and A3 while stopped.
export function renderStopArea(doc: Document, view: StopView): HTMLElement[] {
  const head =
    view.stoppedAt === null
      ? [
          wide(doc, "Stop agent", "stop", "stop_agent"),
          textElement(doc, "p", "Stop ends all agent calls in this browser."),
        ]
      : [stoppedNotice(doc, view.stoppedAt), wide(doc, "Resume agent", "resume", "resume_agent")];
  return [...head, shortcutLine(doc, view), ...(view.shortcut === "" ? [noKeyWarning(doc)] : [])];
}
