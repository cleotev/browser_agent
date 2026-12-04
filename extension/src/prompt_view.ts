// The table of views (spec 17.4, Prompt page; plan 7.1, measure 4; R8, R11): each prompt
// kind and each alert kind one time, with its view of #250 and its page message, for the
// side panel and for the prompt window. A view of #250 sends no message and has no clock:
// the `on` functions of this table send the message, and they hold the press delay. A
// surface shows only its oldest record. The record in storage is the prompt, so a page
// only reads it and sends the answer. All page and client strings go through textContent.

import type { Alert, AlertSurface } from "./alert_view.js";
import { renderAlert } from "./alert_view.js";
import type { AllowAnswer, DownloadView, ProtectedView, Queue, SiteView, TabPickerView } from "./prompt_kinds_view.js";
import {
  promptBlock,
  renderDownloadPrompt,
  renderProtectedPrompt,
  renderSitePrompt,
  renderTabPicker,
} from "./prompt_kinds_view.js";
import type {
  HandoverDoneMessage,
  ModeClearMessage,
  PromptAnswerMessage,
  PromptRecord,
  Prompts,
  RecordKind,
} from "./prompts.js";
import { paintOnChange } from "./repaint.js";
import type { Clients, Handover, TabMode, TabSafety } from "./store.js";
import { STORAGE_KEYS, UNKNOWN_CLIENT, handoversOn, modesOn } from "./store.js";
import { RECORD_NOTE, areaPainter, button, buttonRow, textElement } from "./view_parts.js";

// The buttons of a prompt take no press this long after the table built the block (R8):
// the next prompt of the queue shows in the same place, and the first button of each kind
// allows, so a double click on one prompt must not answer the next.
export const PRESS_DELAY_MS = 500;

type PageMessage = PromptAnswerMessage | HandoverDoneMessage | ModeClearMessage;
type Answer = Omit<PromptAnswerMessage, "type" | "id">;
type ViewRecord = Record<string, unknown>;
type PromptView = (doc: Document, view: ViewRecord, queue: Queue, send: (answer: Answer) => void) => HTMLElement;

interface BindView {
  label: string;
  profile_directory: string;
  client_name: string;
  client_path: string;
}

// The prompt that a surface shows, with its place in the queue of that surface.
export interface Shown {
  record: PromptRecord;
  queue: NonNullable<Queue>;
}

function post(message: PageMessage): void {
  chrome.runtime.sendMessage(message).catch(console.error);
}

// The view record of a prompt kind: the first waiter, each waiter in the order of the
// record (plan R12), the rule fields of the record, and each field of `show` under its own
// name. A field of `show` wins, so the feature issue of a kind writes the fields of its
// view there.
function viewOf(record: PromptRecord): ViewRecord {
  const [first] = record.waiters;
  return {
    client_name: first?.client_name ?? UNKNOWN_CLIENT,
    client_path: first?.client_path ?? "",
    clients: record.waiters.map(({ client_name, client_path }) => ({ client_name, client_path })),
    rules: record.rules,
    source: record.source,
    ...(record.site === undefined ? {} : { site: record.site }),
    ...record.show,
  };
}

// The bind block of M1, with the queue line first when more than one prompt is open.
function renderBindPrompt(
  doc: Document,
  view: BindView,
  queue: Queue,
  on: { answer: (answer: AllowAnswer) => void },
): HTMLElement {
  return promptBlock(doc, queue, [
    textElement(doc, "p", `Record this browser as ${view.label} (${view.profile_directory}) for ${view.client_name}?`),
    textElement(doc, "p", view.client_path, "path"),
    textElement(doc, "p", RECORD_NOTE),
    buttonRow(
      doc,
      button(doc, "Confirm", () => on.answer("allow")),
      button(doc, "Decline", () => on.answer("decline")),
    ),
  ]);
}

function as<T>(view: ViewRecord): T {
  return view as unknown as T;
}

// The `on` of a view with Allow and Decline.
function allowOrDecline(send: (answer: Answer) => void): { answer: (answer: AllowAnswer) => void } {
  return { answer: (answer) => send({ answer }) };
}

// Each prompt kind once. No feature issue adds a row (R11).
export const PROMPT_VIEWS: Record<RecordKind, PromptView> = {
  bind: (doc, view, queue, send) => renderBindPrompt(doc, as<BindView>(view), queue, allowOrDecline(send)),
  site: (doc, view, queue, send) =>
    renderSitePrompt(doc, as<SiteView>(view), queue, {
      answer: (answer) => send(answer === "decline" ? { answer } : { answer: "allow", choice: answer }),
    }),
  protected: (doc, view, queue, send) => renderProtectedPrompt(doc, as<ProtectedView>(view), queue, allowOrDecline(send)),
  download: (doc, view, queue, send) => renderDownloadPrompt(doc, as<DownloadView>(view), queue, allowOrDecline(send)),
  tab_add: (doc, view, queue, send) =>
    renderTabPicker(doc, as<TabPickerView>(view), queue, {
      pick: (pick) => send({ answer: "allow", pick }),
      decline: () => send({ answer: "decline" }),
    }),
};

// The block of a prompt record with its `on` in place. A press earlier than PRESS_DELAY_MS
// after `shownAt` does nothing. A caller builds again only when the record or its place
// changes, and promptPainter keeps the time of a block that only got a new file name.
export function renderPrompt(doc: Document, record: PromptRecord, queue: Queue, shownAt = Date.now()): HTMLElement {
  const send = (answer: Answer): void => {
    if (Date.now() - shownAt < PRESS_DELAY_MS) return;
    post({ type: "prompt_answer", id: record.id, ...answer });
  };
  return PROMPT_VIEWS[record.kind](doc, viewOf(record), queue, send);
}

// The record and the place of a shown prompt, with no file name of a download record. A new
// file name is the name of the file that the person answers for, not another question, so it
// keeps the press delay of the block that shows (spec 17.4, Downloads, item 10 (4); #373). Any
// other change, as a new waiter or another place in the queue, starts the delay again (R8).
function delayKey({ record, queue }: Shown): string {
  const show = record.kind === "download" ? { ...record.show, file_name: undefined } : record.show;
  return JSON.stringify({ record: { ...record, show }, queue });
}

// The block of a shown prompt, or null with none. A block of the same delayKey keeps the time
// of the block before it, so a new file name keeps the press delay. Each painter has its own.
function promptBuilder(doc: Document): (shown: Shown | null) => HTMLElement | null {
  let last: { key: string; at: number } | undefined;
  return (shown) => {
    if (shown === null) {
      last = undefined;
      return null;
    }
    const key = delayKey(shown);
    const at = last?.key === key ? last.at : Date.now();
    last = { key, at };
    return renderPrompt(doc, shown.record, shown.queue, at);
  };
}

// The prompt block of a surface: it builds again only when the shown record or its place
// changes, so a write of the store that changes neither does not start the press delay again,
// and a new file name keeps it (delayKey).
export function promptPainter(doc: Document, area: HTMLElement): (shown: Shown | null) => void {
  const build = promptBuilder(doc);
  return areaPainter(area, (shown: Shown | null) => {
    const block = build(shown);
    return block === null ? [] : [block];
  });
}

// The prompt block of the window, as promptPainter, with its button row in the answer area
// below the scroll part, so each button stays in view (#464; spec 17.4, Prompt page, item 7).
// Each view ends its block with its one .buttons row. The row moves as the same element, with
// its listeners and its press delay. The row that leaves gets disabled, so it sends nothing.
function windowPromptPainter(doc: Document, area: HTMLElement, answer: HTMLElement): (shown: Shown | null) => void {
  const build = promptBuilder(doc);
  return areaPainter(area, (shown: Shown | null) => {
    const block = build(shown);
    answer.querySelectorAll("button").forEach((old) => {
      old.disabled = true;
    });
    // Only a .buttons row moves: a view that broke the contract keeps its block whole.
    const last = block?.lastElementChild;
    const row = last?.className.split(" ").includes("buttons") ? last : null;
    answer.replaceChildren(...(row ? [row] : []));
    return block === null ? [] : [block];
  });
}

// An alert is not a prompt record: the Handover record of a tab entry of tab_safety (#251),
// with the name of its client, or the TabMode of a tab entry with the reason injection.
// #254 and #262 build it from tab_safety.
export type AlertRecord = { tab_id: number; handover: Handover; client_name: string } | { tab_id: number; mode: TabMode };
type HandoverRecord = Extract<AlertRecord, { handover: Handover }>;
type ModeRecord = Extract<AlertRecord, { mode: TabMode }>;
type AlertView = (doc: Document, record: AlertRecord, surface: AlertSurface) => HTMLElement[];

const NOTHING = (): void => {};

function handoverDone(tab_id: number): () => void {
  return () => post({ type: "handover_done", tab_id });
}

function handoverAlert(doc: Document, record: AlertRecord, surface: AlertSurface, alert: Alert): HTMLElement[] {
  return renderAlert(doc, alert, surface, { done: handoverDone(record.tab_id), clear: NOTHING });
}

// Each alert kind once. Done and Clear allow nothing, so an alert has no press delay.
export const ALERT_VIEWS: Record<Alert["kind"], AlertView> = {
  captcha: (doc, record, surface) => {
    const { handover, client_name } = record as HandoverRecord;
    return handoverAlert(doc, record, surface, { kind: "captcha", host: handover.host, client_name });
  },
  request: (doc, record, surface) => {
    const { handover, client_name } = record as HandoverRecord;
    const reason = handover.reason ?? "";
    return handoverAlert(doc, record, surface, { kind: "request", host: handover.host, client_name, reason });
  },
  injection: (doc, record, surface) => {
    const { mode, tab_id } = record as ModeRecord;
    const alert: Alert = { kind: "injection", host: mode.host ?? "", match: mode.match ?? "" };
    return renderAlert(doc, alert, surface, { done: NOTHING, clear: () => post({ type: "mode_clear", tab_id }) });
  },
};

function alertKind(record: AlertRecord): Alert["kind"] {
  return "handover" in record ? record.handover.kind : "injection";
}

// The elements of an alert record with its `on` in place.
export function renderAlertRecord(doc: Document, record: AlertRecord, surface: AlertSurface): HTMLElement[] {
  return ALERT_VIEWS[alertKind(record)](doc, record, surface);
}

// The alerts of a surface (R11): the handover alerts by the rule of handoversOn, each with the
// name of the client of its record (#254), then the injection alerts by the same rule
// (modesOn, #262).
export function alertRecords(
  entries: Record<string, TabSafety>,
  clients: Clients,
  surface: AlertSurface,
  windowId: number | null = null,
): AlertRecord[] {
  const handovers = handoversOn(entries, surface, windowId).map(({ tab_id, handover }) => ({
    tab_id,
    handover,
    client_name: clients[handover.client]?.client_name ?? UNKNOWN_CLIENT,
  }));
  return [...handovers, ...modesOn(entries, surface, windowId)];
}

// The alerts of a surface, in their own area (#254). An alert is outside the prompt queue:
// it has no queue line and does not count in "Request 1 of 2". Each alert shows, also while
// a prompt shows, and a change of the alerts does not build the prompt block again, so the
// press delay of plan R8 does not start again.
export function alertPainter(doc: Document, area: HTMLElement, surface: AlertSurface): (alerts: AlertRecord[]) => void {
  return areaPainter(area, (alerts: AlertRecord[]) => alerts.flatMap((record) => renderAlertRecord(doc, record, surface)));
}

// The oldest record of a surface by `opened_at`, and the count of records there (spec
// 17.4, Stop, exit, and several prompts, item 3). A panel record shows only in the panel of
// its window. Two records of one time keep the key order.
export function oldestOn(prompts: Prompts, surface: "panel" | "window", windowId: number | null = null): Shown | null {
  const records = Object.values(prompts).filter(
    (record) => record.surface === surface && (surface === "window" || record.panel_window_id === windowId),
  );
  if (records.length === 0) return null;
  const record = records.reduce((oldest, next) => (next.opened_at < oldest.opened_at ? next : oldest));
  return { record, queue: { position: 1, count: records.length } };
}

interface WindowView {
  alerts: AlertRecord[];
  shown: Shown | null;
}

// The two parts of the window that the fit measures (#464): the inner box of the scroll
// part, and the answer area. prompt.ts makes them before the first paint, so the fit
// observes them.
export interface WindowParts {
  inner: HTMLElement;
  answer: HTMLElement;
}

export function windowParts(doc: Document): WindowParts {
  const answer = Object.assign(doc.createElement("div"), { className: "answer-area" });
  return { inner: doc.createElement("div"), answer };
}

// The body of an open window is a column of the view height, as the side panel (#204), with
// the class prompt-window: the scroll part, whose inner box holds h1 "LBA", the alerts, and
// the prompt block, then the answer area with the buttons of the shown prompt, in normal flow
// (#464; spec 17.4, Prompt page, item 7). The alerts come after h1 "LBA" and before the
// prompt block, each with the help line of S4 (plan 6.1 and 6.2). With no prompt the answer
// area is not in the body. With neither, the window shows that the request ended, with no
// class.
function windowPainter(doc: Document, close: () => void, { inner, answer }: WindowParts): (view: WindowView) => void {
  const area = (className = ""): HTMLElement => Object.assign(doc.createElement("div"), { className });
  const [scroll, alertArea, promptArea] = [area("scroll-area"), area(), area()];
  scroll.append(inner);
  inner.append(textElement(doc, "h1", "LBA"), alertArea, promptArea);
  const showAlerts = alertPainter(doc, alertArea, "window");
  const showPrompt = windowPromptPainter(doc, promptArea, answer);
  const showBody = areaPainter(doc.body, (form: "prompt" | "alerts" | "ended") => {
    doc.body.className = form === "ended" ? "" : "prompt-window";
    if (form === "ended") return [textElement(doc, "p", "This request ended."), button(doc, "Close", close)];
    return form === "prompt" ? [scroll, answer] : [scroll];
  });
  return ({ alerts, shown }) => {
    showBody(shown !== null ? "prompt" : alerts.length > 0 ? "alerts" : "ended");
    showAlerts(alerts);
    showPrompt(shown);
  };
}

// The window builds the prompt block again only when the shown record or its place changes,
// so a write of the store that changes neither does not start the press delay again. It
// paints on a change of the prompts, of tab_safety (R11), and of the clients, which give
// the names of the alerts. prompt.ts passes the parts that its fit observes.
export async function bootPromptWindow(
  doc: Document,
  close: () => void,
  parts: WindowParts = windowParts(doc),
): Promise<void> {
  const keys = [STORAGE_KEYS.prompts, STORAGE_KEYS.tabSafety, STORAGE_KEYS.clients];
  const show = windowPainter(doc, close, parts);
  await paintOnChange(keys, async () => {
    const items = await chrome.storage.session.get(keys);
    const prompts = (items[STORAGE_KEYS.prompts] ?? {}) as Prompts;
    const entries = (items[STORAGE_KEYS.tabSafety] ?? {}) as Record<string, TabSafety>;
    const clients = (items[STORAGE_KEYS.clients] ?? {}) as Clients;
    show({ alerts: alertRecords(entries, clients, "window"), shown: oldestOn(prompts, "window") });
  });
}
