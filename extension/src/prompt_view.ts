// The bind prompt, as a block for the side panel and as the prompt window. The
// record in storage is the prompt, so a page only reads it and sends the answer.
// All page and client strings go through textContent.

import type { Category } from "./proto.js";
import { paintOnChange } from "./repaint.js";
import type { PromptAnswerMessage, PromptRecord, Prompts } from "./store.js";
import { STORAGE_KEYS } from "./store.js";

type Answer = PromptAnswerMessage["answer"];
type OpenPrompt = [browser_id: string, record: PromptRecord];

function sendAnswer(browser_id: string, answer: Answer): void {
  const message: PromptAnswerMessage = { type: "prompt_answer", browser_id, answer };
  chrome.runtime.sendMessage(message).catch(console.error);
}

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

function promptText({ label, profile_directory, waiters }: PromptRecord): string {
  return `Record this browser as ${label} (${profile_directory}) for ${waiters[0].client_name}?`;
}

export function renderPromptBlock(doc: Document, [browser_id, record]: OpenPrompt): HTMLElement {
  return block(
    doc,
    textElement(doc, "p", promptText(record)),
    textElement(doc, "p", record.waiters[0].client_path, "path"),
    textElement(doc, "p", RECORD_NOTE),
    buttonRow(
      doc,
      button(doc, "Confirm", () => sendAnswer(browser_id, "confirmed")),
      button(doc, "Decline", () => sendAnswer(browser_id, "declined")),
    ),
  );
}

function renderPromptWindow(
  doc: Document,
  open: OpenPrompt | undefined,
  close: () => void,
): HTMLElement[] {
  if (open === undefined) {
    return [textElement(doc, "p", "This request ended."), button(doc, "Close", close)];
  }
  return [textElement(doc, "h1", "LBA"), renderPromptBlock(doc, open)];
}

function windowPrompt(prompts: Prompts): OpenPrompt | undefined {
  return Object.entries(prompts).find(([, record]) => record.surface === "window");
}

export async function bootPromptWindow(doc: Document, close: () => void): Promise<void> {
  const key = STORAGE_KEYS.prompts;
  await paintOnChange([key], async () => {
    const prompts = ((await chrome.storage.session.get(key))[key] ?? {}) as Prompts;
    doc.body.replaceChildren(...renderPromptWindow(doc, windowPrompt(prompts), close));
  });
}
