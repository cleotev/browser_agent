// The generic parts of the extension pages: a text element, a button, a row of buttons, a
// block, a cut of page text, the category names, a row of a dl, and the painter of an area.
// They are apart from prompt_view.ts, so that the table of views there imports the views of
// #250 with no import cycle. All page and client strings go through textContent.

import type { Category } from "./proto.js";

export function textElement<K extends keyof HTMLElementTagNameMap>(
  doc: Document,
  tag: K,
  text: string,
  className = "",
): HTMLElementTagNameMap[K] {
  const element = doc.createElement(tag);
  element.textContent = text;
  element.className = className;
  return element;
}

// The note of the bind prompt and of the pick form, one string so the two cannot drift.
export const RECORD_NOTE = "This records a name. It does not start or stop the agent.";

export function button(doc: Document, text: string, onClick: () => void): HTMLButtonElement {
  const element = textElement(doc, "button", text);
  element.addEventListener("click", onClick);
  return element;
}

export function buttonRow(doc: Document, ...buttons: HTMLElement[]): HTMLElement {
  const element = doc.createElement("div");
  element.className = "buttons";
  element.append(...buttons);
  return element;
}

export function block(doc: Document, ...children: HTMLElement[]): HTMLElement {
  const element = doc.createElement("section");
  element.className = "block";
  element.append(...children);
  return element;
}

// A name, a title, a file name, and a reason are page or model text, cut at TEXT_MAX
// code points. A matched text is cut at MATCH_MAX (plan 6.1, Page text).
export const TEXT_MAX = 80;
export const MATCH_MAX = 200;

// At most `max` code points of `text`, with "…" after a cut. A UTF-16 length is never
// less than the count of code points, so a short text needs no split.
export function cutText(text: string, max: number): string {
  if (text.length <= max) return text;
  const points = [...text];
  return points.length <= max ? text : `${points.slice(0, max).join("")}…`;
}

// The names of block U, which the `ask_each` reason of a category site also shows, one
// list so the two cannot drift. Block U lists them in this order.
export const CATEGORY_NAMES: Record<Category, string> = {
  financial: "Financial services",
  adult: "Adult content",
  piracy: "Pirated content",
};

// One row of a dl: a div that holds the term and its value. A value that is an element
// is the dd itself.
export function termRow(doc: Document, term: string, value: string | HTMLElement): HTMLElement {
  const element = doc.createElement("div");
  element.append(textElement(doc, "dt", term), typeof value === "string" ? textElement(doc, "dd", value) : value);
  return element;
}

// An area changes only when its content does. The ring changes twice for each call, a
// rebuilt button drops a press that spans the repaint, a rebuilt prompt starts its press
// delay again (plan R8), and a rebuilt scroller loses its place.
export function areaPainter<T>(area: HTMLElement, build: (value: T) => HTMLElement[]): (value: T) => void {
  let shown: string | undefined;
  return (value) => {
    const next = JSON.stringify(value);
    if (next === shown) return;
    shown = next;
    area.replaceChildren(...build(value));
  };
}
