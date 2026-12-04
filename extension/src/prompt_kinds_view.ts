// The prompts of M2.2 (plan section 6, boards P, Q, R, and T): the site prompt, the
// protected action prompt, the download prompt, and the tab picker, each as one block
// for the side panel and for the prompt window. A view is a pure function of its record:
// it reads no storage, sends no message, and has no clock. A press calls a function of
// the caller, and the caller owns the press delay (plan R8). Every string goes through
// textContent.

import type { Category, ErrorSource, PromptChoice, PromptRule } from "./proto.js";
import { block, button, buttonRow, CATEGORY_NAMES, cutText, TEXT_MAX, textElement } from "./view_parts.js";
import { warnLine } from "./stop_view.js";

// The place of a prompt in the queue of open prompts, or null with no queue.
export type Queue = { position: number; count: number } | null;

interface Client {
  client_name: string;
  client_path: string;
}

// `top_site` is on the view of a frame from another site (P3). `clients` holds each
// waiting client, in order (plan R12).
export interface SiteView extends Client {
  site: string;
  top_site?: string;
  clients?: Client[];
}

// `target` is the host and the path of a `navigate` or a `tab_open`. `ask_each_reason`
// comes with the rule `ask_each` and says what set the mode (plan R12).
export interface ProtectedView extends Client {
  site: string;
  action: string;
  name?: string;
  key?: string;
  target?: string;
  rules: PromptRule[];
  source: ErrorSource;
  ask_each_reason?: "injection" | Category;
  // file_upload (Q5): the base name for the action text, and the line "<shown> · <size>" that the
  // worker built (checks/protected.ts, fileLine).
  file_name?: string;
  file_line?: string;
}

export interface DownloadView {
  client_name: string;
  exited: boolean;
  host: string;
  file_name: string;
}

export interface TabPickerView extends Client {
  tabs: { tab_id: number; title: string; host: string }[];
}

export type SiteAnswer = PromptChoice | "decline";
export type AllowAnswer = "allow" | "decline";

const SITE_NOTE =
  "The agent can read this site and act on it in its own tabs. It asks again before a purchase, a sign-up, or a download.";
const SAVED_NOTE = "A saved answer holds for every client on this computer.";
const DECLINED_BEFORE = "You declined this before.";
const INJECTION_REASON =
  "A page in this tab may hold instructions for the agent. Click Clear in the alert to end that.";
const TAB_GROUP = "lba-tab";

// The reason line of each rule with a fixed text. `declined_target` shows as the
// warning line, and `ask_each` has two forms (askEachReason).
const REASONS: Partial<Record<PromptRule, string>> = {
  pattern: "The name is a purchase or sign-up word.",
  sticky: "This control had a purchase or sign-up name before the page changed it.",
  r_form: "The form asks for a new password or for card data.",
  r_url: "The address of the page is a sign-up or checkout page.",
  target_path: "The target is a sign-up or checkout address.",
  no_focus: "LBA cannot see which control gets the key.",
  clipboard_read: "The clipboard can hold data from outside the browser.",
  file_upload: "The file leaves this computer.",
};

const SOURCES: Record<ErrorSource, string> = {
  builtin: "Source: built-in rule",
  user: "Source: your rule",
  organization: "Source: rule of your organization",
};

export function queueLine(doc: Document, queue: { position: number; count: number }): HTMLElement {
  return textElement(doc, "p", `Request ${queue.position} of ${queue.count}`, "help");
}

// A prompt block. The queue line is first, and only when more than one prompt is open. The
// bind block of prompt_view.ts uses it too.
export function promptBlock(doc: Document, queue: Queue, children: HTMLElement[]): HTMLElement {
  const head = queue !== null && queue.count > 1 ? [queueLine(doc, queue)] : [];
  return block(doc, ...head, ...children);
}

// "a", "a and b", or "a, b, and c".
function nameList(names: string[]): string {
  if (names.length <= 2) return names.join(" and ");
  return `${names.slice(0, -1).join(", ")}, and ${names[names.length - 1]}`;
}

// P1 to P3. With two or more waiting clients the text names each one, and each has its
// path line, in the order of `clients`.
export function renderSitePrompt(
  doc: Document,
  view: SiteView,
  queue: Queue,
  on: { answer: (answer: SiteAnswer) => void },
): HTMLElement {
  const clients: Client[] = view.clients !== undefined && view.clients.length > 1 ? view.clients : [view];
  const names = nameList(clients.map(({ client_name }) => client_name));
  const frame = view.top_site === undefined ? "" : ` in a frame of ${view.top_site}`;
  return promptBlock(doc, queue, [
    textElement(doc, "p", `Allow ${names} to use ${view.site}${frame}?`),
    ...clients.map(({ client_path }) => textElement(doc, "p", client_path, "path")),
    textElement(doc, "p", SITE_NOTE),
    textElement(doc, "p", SAVED_NOTE),
    buttonRow(
      doc,
      button(doc, "Allow once", () => on.answer("once")),
      button(doc, "Allow for this session", () => on.answer("session")),
      button(doc, "Always allow", () => on.answer("always")),
      button(doc, "Decline", () => on.answer("decline")),
    ),
  ]);
}

// The first text of Q. A view with `key` is a key press (Q4). A view with no name, as
// in the mode "ask each action" before the ref check (Q3), has the form with no name. The
// action clipboard_read is a clipboard read (Q6); a paste chord is a key, so it keeps Q4. The
// action file_upload with `file_name` (Q5) names the file with no quotes. The click of a
// file_upload control that a rule such as `pattern` matches asks with the action file_upload
// and the name of the control and no `file_name`, so it reads as the click that it is.
function actionText({ client_name, site, action, name, key, target, file_name }: ProtectedView): string {
  const wants = `${client_name} wants to`;
  if (action === "clipboard_read") return `${wants} read the clipboard on ${site}.`;
  if (action === "file_upload" && file_name !== undefined) return `${wants} upload ${cutText(file_name, TEXT_MAX)} to ${site}.`;
  if ((action === "navigate" || action === "tab_open") && target !== undefined) {
    return `${wants} open ${target}.`;
  }
  const verb = key !== undefined ? `press ${key}` : action === "file_upload" ? "click" : action;
  if (name === undefined || name === "") return `${wants} ${verb} on ${site}.`;
  // The word before the name: "press Enter on", "type into", "click".
  const link = key !== undefined ? " on" : action === "type" ? " into" : "";
  return `${wants} ${verb}${link} "${cutText(name, TEXT_MAX)}" on ${site}.`;
}

function askEachReason(reason: ProtectedView["ask_each_reason"]): string | undefined {
  if (reason === undefined) return undefined;
  if (reason === "injection") return INJECTION_REASON;
  return `This site is in the category ${CATEGORY_NAMES[reason]}. You can change this under Categories in the side panel.`;
}

// One line for each rule with a reason text, in the order of `rules`.
function reasons({ rules, ask_each_reason }: ProtectedView): string[] {
  return rules.flatMap((rule) => {
    const text = rule === "ask_each" ? askEachReason(ask_each_reason) : REASONS[rule];
    return text === undefined ? [] : [text];
  });
}

function reasonList(doc: Document, lines: string[]): HTMLElement {
  const list = doc.createElement("ul");
  list.append(...lines.map((line) => textElement(doc, "li", line)));
  return list;
}

// The file line of Q5 (plan 8.2): the class cut-start keeps it on one line and cuts its start,
// so the file name and the size stay in view. The bdi keeps the path left to right in the
// right-to-left value, and the title holds the full line, as pathRow of panel_view.ts (#224).
function fileLineOf(doc: Document, line: string): HTMLElement {
  const element = Object.assign(doc.createElement("p"), { className: "path cut-start" });
  element.setAttribute("title", line);
  element.append(textElement(doc, "bdi", line));
  return element;
}

// Q1 to Q7. The rule `declined_target` gives the warning line and no list line (Q2). The
// file line of a file_upload comes right after the client path line (Q5).
export function renderProtectedPrompt(
  doc: Document,
  view: ProtectedView,
  queue: Queue,
  on: { answer: (answer: AllowAnswer) => void },
): HTMLElement {
  const lines = reasons(view);
  return promptBlock(doc, queue, [
    textElement(doc, "p", actionText(view)),
    textElement(doc, "p", view.client_path, "path"),
    ...(view.file_line === undefined ? [] : [fileLineOf(doc, view.file_line)]),
    ...(view.rules.includes("declined_target") ? [warnLine(doc, textElement(doc, "span", DECLINED_BEFORE))] : []),
    ...(lines.length > 0 ? [reasonList(doc, lines)] : []),
    textElement(doc, "p", SOURCES[view.source], "help"),
    buttonRow(
      doc,
      button(doc, "Allow", () => on.answer("allow")),
      button(doc, "Decline", () => on.answer("decline")),
    ),
  ]);
}

// States R1 and R2 of board R. The path line holds the file name.
export function renderDownloadPrompt(
  doc: Document,
  view: DownloadView,
  queue: Queue,
  on: { answer: (answer: AllowAnswer) => void },
): HTMLElement {
  const client = view.exited ? `${view.client_name} (exited)` : view.client_name;
  return promptBlock(doc, queue, [
    textElement(doc, "p", `A tab of ${client} started a download from ${view.host}.`),
    textElement(doc, "p", cutText(view.file_name, TEXT_MAX), "path"),
    textElement(doc, "p", "The download is paused. A decline removes it."),
    buttonRow(
      doc,
      button(doc, "Allow download", () => on.answer("allow")),
      button(doc, "Decline", () => on.answer("decline")),
    ),
  ]);
}

// T1 to T3. "Add tab" is disabled until a radio is checked, and its press gives the
// tab id of the checked radio. With no tab (T2) the block has only "Decline".
export function renderTabPicker(
  doc: Document,
  view: TabPickerView,
  queue: Queue,
  on: { pick: (tab_id: number) => void; decline: () => void },
): HTMLElement {
  const head = [
    textElement(doc, "p", `${view.client_name} asks for one of your tabs.`),
    textElement(doc, "p", view.client_path, "path"),
  ];
  const decline = button(doc, "Decline", () => on.decline());
  if (view.tabs.length === 0) {
    return promptBlock(doc, queue, [
      ...head,
      textElement(doc, "p", "You have no tab that the agent can use."),
      buttonRow(doc, decline),
    ]);
  }
  let picked: number | null = null;
  const add = button(doc, "Add tab", () => {
    if (picked !== null) on.pick(picked);
  });
  add.disabled = true;
  const fieldset = doc.createElement("fieldset");
  fieldset.append(textElement(doc, "legend", "Your tabs"));
  for (const { tab_id, title, host } of view.tabs) {
    const radio = doc.createElement("input");
    radio.type = "radio";
    radio.name = TAB_GROUP;
    radio.addEventListener("change", () => {
      picked = tab_id;
      add.disabled = false;
    });
    const row = doc.createElement("label");
    row.append(radio, textElement(doc, "span", `${cutText(title, TEXT_MAX)} · ${host}`));
    fieldset.append(row);
  }
  return promptBlock(doc, queue, [
    ...head,
    fieldset,
    textElement(doc, "p", "The agent sees only the tab that you pick. The tab joins the group of the agent.", "help"),
    buttonRow(doc, add, decline),
  ]);
}
