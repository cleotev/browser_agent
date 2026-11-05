// The bind prompt, as a block for the side panel and as the prompt window. The
// record in storage is the prompt, so a page only reads it and sends the answer.
// All page and client strings go through textContent.

import { coalesced } from "./repaint.js";
import type { PromptAnswerMessage, PromptRecord, Prompts } from "./store.js";
import { STORAGE_KEYS } from "./store.js";

type Answer = PromptAnswerMessage["answer"];
export type SendAnswer = (browser_id: string, answer: Answer) => void;
type OpenPrompt = [browser_id: string, record: PromptRecord];

export function sendAnswer(browser_id: string, answer: Answer): void {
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

function button(doc: Document, text: string, onClick: () => void): HTMLButtonElement {
  const element = textElement(doc, "button", text);
  element.addEventListener("click", onClick);
  return element;
}

// The first waiter is the client that the prompt names.
export function promptText({ label, profile_directory, waiters }: PromptRecord): string {
  return `Record this browser as ${label} (${profile_directory}) for ${waiters[0].client_name}?`;
}

export function renderPromptBlock(
  doc: Document,
  [browser_id, record]: OpenPrompt,
  answer: SendAnswer,
): HTMLElement {
  const buttons = doc.createElement("div");
  buttons.className = "buttons";
  buttons.append(
    button(doc, "Confirm", () => answer(browser_id, "confirmed")),
    button(doc, "Decline", () => answer(browser_id, "declined")),
  );
  const block = doc.createElement("section");
  block.className = "block";
  block.append(
    textElement(doc, "p", promptText(record)),
    textElement(doc, "p", record.waiters[0].client_path, "path"),
    textElement(doc, "p", "This records a name. It does not start or stop the agent."),
    buttons,
  );
  return block;
}

export function renderPromptWindow(
  doc: Document,
  open: OpenPrompt | undefined,
  answer: SendAnswer,
  close: () => void,
): HTMLElement[] {
  if (open === undefined) {
    return [textElement(doc, "p", "This request ended."), button(doc, "Close", close)];
  }
  return [textElement(doc, "h1", "LBA"), renderPromptBlock(doc, open, answer)];
}

function windowPrompt(prompts: Prompts): OpenPrompt | undefined {
  return Object.entries(prompts).find(([, record]) => record.surface === "window");
}

export async function bootPromptWindow(doc: Document, close: () => void): Promise<void> {
  const key = STORAGE_KEYS.prompts;
  const paint = coalesced(async () => {
    const prompts = ((await chrome.storage.session.get(key))[key] ?? {}) as Prompts;
    doc.body.replaceChildren(...renderPromptWindow(doc, windowPrompt(prompts), sendAnswer, close));
  });
  chrome.storage.session.onChanged.addListener((changes) => {
    if (key in changes) void paint();
  });
  await paint();
}
