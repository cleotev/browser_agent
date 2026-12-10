// The side panel. It shows stored state and holds a port only to say that it is
// open. A worker stop closes the port, so the panel connects again.

import type { BrowserView } from "./browser_view.js";
import { browserPainter, selectBrowser } from "./browser_view.js";
import type { CategoryMessage } from "./categories.js";
import type { HostRetryMessage } from "./native.js";
import type { PageScriptsMessage } from "./page_scripts.js";
import type { RemoveSiteMessage } from "./perm_store.js";
import type { ProgramView } from "./program_view.js";
import { renderProgram, selectHost, selectVersion } from "./program_view.js";
import type { Category } from "./proto.js";
import type { AlertRecord, Shown } from "./prompt_view.js";
import { alertPainter, alertRecords, oldestOn, promptPainter } from "./prompt_view.js";
import { paintOnChange } from "./repaint.js";
import type { CategoryLine, SavedSite } from "./sites_view.js";
import { renderCategories, renderPageScripts, renderSites, siteLines } from "./sites_view.js";
import type { StopView } from "./stop_view.js";
import { readShortcut, renderStopArea, selectStop } from "./stop_view.js";
import type { CallEntry, PanelInputs, SiteKeys } from "./store.js";
import { PANEL_KEYS, PANEL_PORT_PREFIX, STORAGE_KEYS, liveIds } from "./store.js";
import { areaPainter, termRow, textElement } from "./view_parts.js";

const RECONNECT_MS = 1_000;

// The panel reads site_always from chrome.storage.local beside the session keys (#252).
const LOCAL_KEYS = [STORAGE_KEYS.siteAlways] as const;
type PanelData = PanelInputs & { [STORAGE_KEYS.siteAlways]?: SiteKeys };

interface ClientView {
  name: string;
  path: string;
  label: string | null;
  tabs: number;
  // The row text of each tab with a dialog mark (spec 17.3, Dialogs, item 7, #223).
  dialogs: string[];
  popups: string[]; // The host of each tab with no group (spec 17.3, New tabs, D20).
  leftGroup: number | null; // The last tab that left the group of the client (#227).
  // One row "Network" for each listening tab of the client, by tab id (board X; spec 17.5, Copy,
  // item 2; #414).
  listening: number[];
  // One row "Recording" for each recording tab of the client, with its frame count (board X;
  // spec 17.5, Copy, item 2; #415).
  recordings: { tab: number; frames: number }[];
  exited: boolean;
}

interface StatusView {
  program: ProgramView | null; // The block "LBA program" (plan section 8, boards H and V; #486, #485).
  noClient: boolean;
  clients: ClientView[];
  sites: SavedSite[]; // The block "Sites" (plan section 6, board U).
  categories: CategoryLine[]; // The block "Categories" (U1, U2), from category_state (#262).
  pageScripts: boolean; // The block "Page scripts" (W1, W2), from page_scripts (#406).
}

interface PanelView extends StatusView {
  stop: StopView;
  alerts: AlertRecord[]; // The alerts of the panel of this window (#254).
  prompt: Shown | null; // The oldest prompt of the panel of this window.
  browser: BrowserView;
  calls: CallEntry[];
}

// A call that waits on its prompt has no end yet, as a running one.
function runningFirst(ring: CallEntry[]): CallEntry[] {
  const newest = ring.toReversed();
  const running = ({ status }: CallEntry): boolean => status === "running" || status === "waiting";
  return [...newest.filter(running), ...newest.filter((entry) => !running(entry))];
}

// The title is page text. An empty title gives the tab id, so that the row is not empty.
function markTitle(tabId: number, title: string): string {
  return title.trim() === "" ? `Tab ${tabId} (no title)` : title;
}

function selectPanel(inputs: PanelData, windowId: number | null, shortcut: string, extension: string): PanelView {
  const {
    clients = {},
    tab_sets: sets = {},
    gone = [],
    prompts = {},
    call_ring: ring = [],
    dialog_tabs: dialogTabs = {},
    popups = {},
    left_group: leftGroup = {},
    site_always: always = [],
    site_session: session = [],
    tab_safety: safety = {},
    category_state: categoryState = {},
    recording_tabs: recordingTabs = {},
    network_tabs: networkTabs = {},
    page_scripts: pageScripts,
  } = inputs;
  const tabCount = (id: string): number => sets[id]?.length ?? 0;
  const hostsOf = (id: string): string[] =>
    (sets[id] ?? []).flatMap((tabId) => (tabId in popups ? [popups[tabId]] : []));
  const dialogsOf = (id: string): string[] =>
    (sets[id] ?? []).flatMap((tabId) => (tabId in dialogTabs ? [markTitle(tabId, dialogTabs[tabId])] : []));
  // An integer key comes in ascending order, so the rows of both go by tab id.
  const recordingsOf = (id: string): ClientView["recordings"] =>
    Object.entries(recordingTabs).flatMap(([tab, { client, frames }]) =>
      client === id ? [{ tab: Number(tab), frames }] : [],
    );
  const listeningOf = (id: string): number[] =>
    Object.entries(networkTabs).flatMap(([tab, client]) => (client === id ? [Number(tab)] : []));
  const live = liveIds(clients, gone);
  const isLive = (id: string): boolean => live.includes(id);
  const hasTrace = (id: string): boolean =>
    tabCount(id) > 0 || ring.some(({ client }) => client === id);
  const shown = Object.keys(clients).filter((id) => isLive(id) || hasTrace(id));
  // A skew needs a live client and a fault of the port needs none, so the two never meet.
  const program = selectVersion(clients, live, extension) ?? selectHost(inputs.host_error, live);
  return {
    program,
    noClient: program === null && shown.length === 0 && ring.length === 0,
    stop: selectStop(inputs, shortcut),
    alerts: alertRecords(safety, clients, "panel", windowId),
    prompt: oldestOn(prompts, "panel", windowId),
    browser: selectBrowser(clients, live),
    clients: shown.map((id) => ({
      name: clients[id].client_name,
      path: clients[id].client_path,
      label: clients[id].label,
      tabs: tabCount(id),
      dialogs: dialogsOf(id),
      popups: hostsOf(id),
      leftGroup: leftGroup[id] ?? null,
      listening: listeningOf(id),
      recordings: recordingsOf(id),
      exited: !isLive(id),
    })),
    sites: siteLines(always, session),
    // renderCategories puts the three lines in their order, with `ask` for one with no state.
    categories: Object.entries(categoryState).map(([id, state]) => ({ id: id as Category, state })),
    pageScripts: pageScripts === true,
    calls: runningFirst(ring),
  };
}

// The line of a tab that Chrome put in the group of the client and that no agent call
// opened (spec 17.3, New tabs, #227). It names the tab by its id only, so no page text
// shows (spec 6.12).
function leftGroupNote(tabId: number): string {
  return `Tab ${tabId} left the group: no agent call opened it.`;
}

// The value of a row "Recording": the tab and the frame count, with "1 frame" for one (spec 17.5,
// Copy, item 2). The dot is U+00B7 with a space on each side, as in siteCell.
function recordingText(tab: number, frames: number): string {
  return `Tab ${tab} · ${frames} ${frames === 1 ? "frame" : "frames"}`;
}

// The value of a row "Network": the tab that listens (spec 17.5, Copy, item 2). The dot is U+00B7
// with a space on each side, as in recordingText.
function networkText(tab: number): string {
  return `Tab ${tab} · listening`;
}

// The rows "Network" and then "Recording" go where spec 17.5, Copy, item 2 (board X) puts them:
// after the rows "Tabs", "Dialog open", and "Popup", and before the row "Note" (#414, #415).
function clientBlock(doc: Document, client: ClientView): HTMLElement {
  const block = doc.createElement("dl");
  block.className = "block";
  if (client.exited) {
    block.append(termRow(doc, "Client", `${client.name} (exited)`));
    return block;
  }
  block.append(
    termRow(doc, "Client", client.name),
    pathRow(doc, client.path),
    termRow(doc, "Browser", client.label ?? "not recorded"),
    termRow(doc, "Tabs", String(client.tabs)),
    ...client.dialogs.map((title) => termRow(doc, "Dialog open", title)),
    ...client.popups.map((host) => termRow(doc, "Popup", host)),
    ...client.listening.map((tab) => termRow(doc, "Network", networkText(tab))),
    ...client.recordings.map(({ tab, frames }) => termRow(doc, "Recording", recordingText(tab, frames))),
    ...(client.leftGroup === null ? [] : [termRow(doc, "Note", leftGroupNote(client.leftGroup))]),
  );
  return block;
}

// The class cut-start (lba.css) keeps the path on one line, and the title holds the full
// path (#224). The bdi keeps the path left to right in the right-to-left value, so the
// first "/" stays at the start.
function pathRow(doc: Document, path: string): HTMLElement {
  const value = Object.assign(doc.createElement("dd"), { className: "cut-start" });
  value.setAttribute("title", path);
  value.append(textElement(doc, "bdi", path));
  return termRow(doc, "Path", value);
}

// The tool cell of an act names the action, as "act click" (UI state C1), and the one of a
// record_gif or a clipboard its op, as "record_gif start" or "clipboard read" (plan 8.2, C2).
function toolCell(entry: CallEntry): string {
  return entry.action === undefined ? entry.tool : `${entry.tool} ${entry.action}`;
}

// The site cell of a `type_secret` row names the key too, as "example.com · Password"
// (plan section 6, state V2), and the one of a `form_fill` row the key of each secret field, as
// "127.0.0.1:8371 · Username, Password" (plan 8.2, C2; AM3), and the one of a file_upload row the
// file name, as "127.0.0.1:8765 · note.txt" (plan 8.2, C2; AM25). A file_upload row that has no
// site yet, while it waits on its prompt or after a decline, shows the file name alone. The row
// keeps its five cells.
function siteCell(entry: CallEntry): string {
  if (entry.file !== undefined) return [entry.site, entry.file].filter((part) => part !== "").join(" · ");
  return entry.field === undefined || entry.field === "" ? entry.site : `${entry.site} · ${entry.field}`;
}

// The cells keep the M1 order and one text each, because the gates read them so, as
// AXValue="act click". The class puts each cell in its place on the two lines (lba.css),
// and the title holds the full value of a cell that ends in an ellipsis (#224).
function callRow(doc: Document, entry: CallEntry): HTMLElement {
  const cells: [string, string][] = [
    ["time", new Date(entry.started_at).toTimeString().slice(0, 8)],
    ["client", entry.client_name],
    ["tool", toolCell(entry)],
    ["site", siteCell(entry)],
    ["status", entry.code ?? entry.status],
  ];
  const row = doc.createElement("tr");
  for (const [className, text] of cells) {
    const cell = textElement(doc, "td", text, className);
    cell.setAttribute("title", text);
    row.append(cell);
  }
  return row;
}

function callTable(doc: Document, calls: CallEntry[]): HTMLElement {
  const table = doc.createElement("table");
  table.append(...calls.map((entry) => callRow(doc, entry)));
  return table;
}

// Two lines (plan 6.2, U).
function noClientNote(doc: Document): HTMLElement[] {
  return [textElement(doc, "h1", "LBA"), textElement(doc, "p", "No client is connected.")];
}

// A press of Remove asks the worker, and the next paint shows what the store did.
function sendRemove(site: string): void {
  const message: RemoveSiteMessage = { type: "remove_site", site };
  chrome.runtime.sendMessage(message).catch(console.error);
}

// A press of Allow or Ask again of a category asks the worker, which writes category_allow
// and category_state (#262), and the next paint shows what it did.
function sendCategory(type: CategoryMessage["type"], category: Category): void {
  const message: CategoryMessage = { type, category };
  chrome.runtime.sendMessage(message).catch(console.error);
}

const CATEGORY_ON = {
  allow: (id: Category) => sendCategory("category_allow", id),
  askAgain: (id: Category) => sendCategory("category_ask", id),
};

// A press of Turn on or Turn off asks the worker, which writes page_scripts (#406), and the next
// paint shows what it did.
function sendPageScripts(on: boolean): void {
  const message: PageScriptsMessage = { type: "page_scripts", on };
  chrome.runtime.sendMessage(message).catch(console.error);
}

// A press of Try again asks the worker for one connect now (#486), and the next paint shows what
// the worker stored: the mark of the try, then the new fault or no fault.
function sendRetry(): void {
  const message: HostRetryMessage = { type: "host_retry" };
  chrome.runtime.sendMessage(message).catch(console.error);
}

// The block "LBA program" is the first, before the client blocks (plan 8.2). The blocks Sites,
// Categories, and Page scripts come after the client blocks in every state, also with no client.
function renderStatus(doc: Document, view: StatusView): HTMLElement[] {
  return [
    ...(view.program === null ? [] : [renderProgram(doc, view.program, { retry: sendRetry })]),
    ...(view.noClient ? noClientNote(doc) : []),
    ...view.clients.map((client) => clientBlock(doc, client)),
    renderSites(doc, view.sites, { remove: sendRemove }),
    renderCategories(doc, view.categories, CATEGORY_ON),
    renderPageScripts(doc, view.pageScripts, sendPageScripts),
  ];
}

// The block "This browser" has its own area at the top of the status, because its
// form keeps state that a repaint of the status must not rebuild. The stop area is the
// last, outside the scroll area that holds the other four, so it stays in view in every
// state (spec 17.3, Stop, decision of 2026-11-20, #204). The scroll area is made once,
// so a repaint keeps its place. The log is in a frame that takes the free height. The
// log rounds the height of the frame down to whole rows (100cqh in lba.css), and a cqh
// unit reads a parent container, not the element itself, so the log cannot be its own
// frame (#224).
function panelPainter(doc: Document): (view: PanelView) => void {
  const area = (className = ""): HTMLElement => Object.assign(doc.createElement("div"), { className });
  const [scrollArea, promptArea, browserArea, statusArea, logFrame, logArea, stopArea] = [
    area("scroll-area"),
    area(),
    area(),
    area(),
    area("log-frame"),
    area("log"),
    area("stop-area"),
  ];
  logFrame.append(logArea);
  scrollArea.replaceChildren(promptArea, browserArea, statusArea, logFrame);
  doc.body.className = "panel";
  doc.body.replaceChildren(scrollArea, stopArea);
  // The alerts come before the prompt block, in the prompt area (#254; plan 6.1).
  const [alertArea, blockArea] = [area(), area()];
  promptArea.replaceChildren(alertArea, blockArea);
  const showAlerts = alertPainter(doc, alertArea, "panel");
  // The prompt builds again only when the record or its place changes, so the press delay
  // of plan R8 does not start again at a repaint, nor at a new file name (promptPainter).
  const showPrompt = promptPainter(doc, blockArea);
  const showBrowser = browserPainter(doc, browserArea);
  const showStatus = areaPainter(statusArea, (view: StatusView) => renderStatus(doc, view));
  const showLog = areaPainter(logArea, (calls: CallEntry[]) =>
    calls.length > 0 ? [callTable(doc, calls)] : [],
  );
  const showStop = areaPainter(stopArea, (view: StopView) => renderStopArea(doc, view));
  return ({ program, noClient, clients, sites, categories, pageScripts, alerts, prompt, browser, calls, stop }) => {
    showAlerts(alerts);
    showPrompt(prompt);
    showBrowser(browser);
    showStatus({ program, noClient, clients, sites, categories, pageScripts });
    showLog(calls);
    showStop(stop);
  };
}

function holdPort(windowId: number): void {
  const port = chrome.runtime.connect({ name: `${PANEL_PORT_PREFIX}${windowId}` });
  port.onDisconnect.addListener(() => {
    void chrome.runtime.lastError; // Read, or Chrome logs it as unchecked.
    setTimeout(() => holdPort(windowId), RECONNECT_MS);
  });
}

async function currentWindow(): Promise<number | null> {
  try {
    return (await chrome.windows.getCurrent()).id ?? null;
  } catch (thrown) {
    console.error(thrown);
    return null;
  }
}

// With no window id the panel holds no port, because a prompt could not show here.
// The panel reads the shortcut at its open, and the read of a later worker start, in
// the key `shortcut`, replaces it (spec 17.3, Stop, item 7). The listener comes before
// the paint listener, so the paint of that change reads the key.
export async function bootPanel(doc: Document): Promise<void> {
  const [windowId, opened] = await Promise.all([currentWindow(), readShortcut()]);
  // The release of this extension for the row Extension of V1 and V2 (#485). It does not
  // change while the page is open.
  const extension = chrome.runtime.getManifest().version;
  let shortcut = opened;
  const show = panelPainter(doc);
  chrome.storage.session.onChanged.addListener((changes) => {
    if (STORAGE_KEYS.shortcut in changes) shortcut = null;
  });
  await paintOnChange(
    PANEL_KEYS,
    async () => {
      const [session, local] = await Promise.all([
        chrome.storage.session.get([...PANEL_KEYS]) as Promise<PanelInputs>,
        chrome.storage.local.get([...LOCAL_KEYS]) as Promise<PanelData>,
      ]);
      const inputs: PanelData = { ...session, ...local };
      show(selectPanel(inputs, windowId, shortcut ?? inputs.shortcut ?? "", extension));
    },
    LOCAL_KEYS,
  );
  if (windowId !== null) holdPort(windowId);
}
