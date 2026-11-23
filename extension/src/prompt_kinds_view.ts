// The prompts of M2.2 (plan section 6, boards P, Q, R, and T): the site prompt, the
// protected action prompt, the download prompt, and the tab picker, each as one block
// for the side panel and for the prompt window. A view is a pure function of its record:
// it reads no storage, sends no message, and has no clock. A press calls a function of
// the caller, and the caller owns the press delay (R8). Every string goes through
// textContent.

import type { Category, ErrorSource, PromptRule } from "./proto.js";
import { button, textElement } from "./prompt_view.js";
import { warnIcon } from "./stop_view.js";

// The place of a prompt in the queue of open prompts, or null with no queue.
export type Queue = { position: number; count: number } | null;

interface Client {
  client_name: string;
  client_path: string;
}

// `top_site` is on the view of a frame from another site (P3). `clients` holds each
// waiting client, in order (R12).
export interface SiteView extends Client {
  site: string;
  top_site?: string;
  clients?: Client[];
}

// `target` is the host and the path of a `navigate` or a `tab_open`. `ask_each_reason`
// comes with the rule `ask_each` and says what set the mode (R12).
export interface ProtectedView extends Client {
  site: string;
  action: string;
  name?: string;
  key?: string;
  target?: string;
  rules: PromptRule[];
  source: ErrorSource;
  ask_each_reason?: "injection" | Category;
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

export type SiteAnswer = "once" | "session" | "always" | "decline";
export type AllowAnswer = "allow" | "decline";

// A name, a title, a file name, and a reason are page or model text, cut at TEXT_MAX
// code points. A matched text is cut at MATCH_MAX (plan 6.1, Page text).
export const TEXT_MAX = 80;
export const MATCH_MAX = 200;

// The names of block U, which the `ask_each` reason of a category site also shows.
export const CATEGORY_NAMES: Record<Category, string> = {
  financial: "Financial services",
  adult: "Adult content",
  piracy: "Pirated content",
};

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
};

const SOURCES: Record<ErrorSource, string> = {
  builtin: "Source: built-in rule",
  user: "Source: your rule",
  organization: "Source: rule of your organization",
};

// At most `max` code points of `text`, with "…" after a cut.
export function cutText(text: string, max: number): string {
  const points = [...text];
  return points.length <= max ? text : `${points.slice(0, max).join("")}…`;
}

export function queueLine(doc: Document, queue: { position: number; count: number }): HTMLElement {
  return textElement(doc, "p", `Request ${queue.position} of ${queue.count}`, "help");
}

export function buttonRow(doc: Document, ...buttons: HTMLElement[]): HTMLElement {
  const row = doc.createElement("div");
  row.className = "buttons";
  row.append(...buttons);
  return row;
}

// A prompt block. The queue line is first, and only when more than one prompt is open.
function promptBlock(doc: Document, queue: Queue, children: HTMLElement[]): HTMLElement {
  const block = doc.createElement("section");
  block.className = "block";
  if (queue !== null && queue.count > 1) block.append(queueLine(doc, queue));
  block.append(...children);
  return block;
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
// in the mode "ask each action" before the ref check (Q3), has the form with no name.
function actionText({ client_name, site, action, name, key, target }: ProtectedView): string {
  const wants = `${client_name} wants to`;
  if ((action === "navigate" || action === "tab_open") && target !== undefined) {
    return `${wants} open ${target}.`;
  }
  const verb = key !== undefined ? `press ${key} on` : action === "type" ? "type into" : action;
  if (name !== undefined && name !== "") return `${wants} ${verb} "${cutText(name, TEXT_MAX)}" on ${site}.`;
  return key !== undefined ? `${wants} press ${key} on ${site}.` : `${wants} ${action} on ${site}.`;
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

function warning(doc: Document, text: string): HTMLElement {
  const line = doc.createElement("div");
  line.className = "warn";
  line.append(warnIcon(doc), textElement(doc, "span", text));
  return line;
}

function reasonList(doc: Document, lines: string[]): HTMLElement {
  const list = doc.createElement("ul");
  list.append(...lines.map((line) => textElement(doc, "li", line)));
  return list;
}

// Q1 to Q4. The rule `declined_target` gives the warning line and no list line (Q2).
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
    ...(view.rules.includes("declined_target") ? [warning(doc, DECLINED_BEFORE)] : []),
    ...(lines.length > 0 ? [reasonList(doc, lines)] : []),
    textElement(doc, "p", SOURCES[view.source], "help"),
    buttonRow(
      doc,
      button(doc, "Allow", () => on.answer("allow")),
      button(doc, "Decline", () => on.answer("decline")),
    ),
  ]);
}

// R1 and R2. The path line holds the file name.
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
