// The side panel. It shows stored state and holds a port only to say that it is
// open. A worker stop closes the port, so the panel connects again.

import type { BrowserView } from "./browser_view.js";
import { browserPainter, selectBrowser } from "./browser_view.js";
import { renderPromptBlock, termRow, textElement } from "./prompt_view.js";
import { paintOnChange } from "./repaint.js";
import type { CallEntry, PanelInputs, PromptRecord } from "./store.js";
import { PANEL_KEYS, PANEL_PORT_PREFIX, liveIds } from "./store.js";

const RECONNECT_MS = 1_000;

interface ClientView {
  name: string;
  path: string;
  label: string | null;
  tabs: number;
  popups: string[]; // The host of each tab with no group (spec 17.3, New tabs, D20).
  exited: boolean;
}

interface StatusView {
  hostError: boolean;
  noClient: boolean;
  clients: ClientView[];
}

interface PanelView extends StatusView {
  stopNote: boolean;
  prompts: [string, PromptRecord][];
  browser: BrowserView;
  calls: CallEntry[];
}

function runningFirst(ring: CallEntry[]): CallEntry[] {
  const newest = ring.toReversed();
  const running = ({ status }: CallEntry): boolean => status === "running";
  return [...newest.filter(running), ...newest.filter((entry) => !running(entry))];
}

function selectPanel(inputs: PanelInputs, windowId: number | null): PanelView {
  const {
    clients = {},
    tab_sets: sets = {},
    gone = [],
    prompts = {},
    call_ring: ring = [],
    popups = {},
  } = inputs;
  const tabCount = (id: string): number => sets[id]?.length ?? 0;
  const hostsOf = (id: string): string[] =>
    (sets[id] ?? []).flatMap((tabId) => (tabId in popups ? [popups[tabId]] : []));
  const live = liveIds(clients, gone);
  const isLive = (id: string): boolean => live.includes(id);
  const hasTrace = (id: string): boolean =>
    tabCount(id) > 0 || ring.some(({ client }) => client === id);
  const shown = Object.keys(clients).filter((id) => isLive(id) || hasTrace(id));
  const hostError = inputs.host_error !== undefined && live.length === 0;
  return {
    hostError,
    noClient: !hostError && shown.length === 0 && ring.length === 0,
    stopNote: live.length > 0,
    prompts: Object.entries(prompts).filter(
      ([, record]) => record.surface === "panel" && record.panel_window_id === windowId,
    ),
    browser: selectBrowser(clients, live),
    clients: shown.map((id) => ({
      name: clients[id].client_name,
      path: clients[id].client_path,
      label: clients[id].label,
      tabs: tabCount(id),
      popups: hostsOf(id),
      exited: !isLive(id),
    })),
    calls: runningFirst(ring),
  };
}

function clientBlock(doc: Document, client: ClientView): HTMLElement {
  const block = doc.createElement("dl");
  block.className = "block";
  if (client.exited) {
    block.append(termRow(doc, "Client", `${client.name} (exited)`));
    return block;
  }
  block.append(
    termRow(doc, "Client", client.name),
    termRow(doc, "Path", client.path),
    termRow(doc, "Browser", client.label ?? "not recorded"),
    termRow(doc, "Tabs", String(client.tabs)),
    ...client.popups.map((host) => termRow(doc, "Popup", host)),
  );
  return block;
}

// The tool cell of an act names the action, as "act click" (UI state C1).
function toolCell(entry: CallEntry): string {
  return entry.action === undefined ? entry.tool : `${entry.tool} ${entry.action}`;
}

function callRow(doc: Document, entry: CallEntry): HTMLElement {
  const cells = [
    new Date(entry.started_at).toTimeString().slice(0, 8),
    entry.client_name,
    toolCell(entry),
    entry.site,
    entry.code ?? entry.status,
  ];
  const row = doc.createElement("tr");
  row.append(...cells.map((text) => textElement(doc, "td", text)));
  return row;
}

function callTable(doc: Document, calls: CallEntry[]): HTMLElement {
  const table = doc.createElement("table");
  table.append(...calls.map((entry) => callRow(doc, entry)));
  return table;
}

function noClientNote(doc: Document): HTMLElement[] {
  return [
    textElement(doc, "h1", "LBA"),
    textElement(doc, "p", "No client is connected."),
    textElement(doc, "p", "This build has no site permissions. Use test pages."),
  ];
}

const HOST_TEXT = "The LBA host is not set up. Run lba register, then restart Chrome.";
const STOP_TEXT =
  "To stop: quit the client or quit Chrome. Closing the tab group ends only these tabs.";

function renderStatus(doc: Document, view: StatusView): HTMLElement[] {
  return [
    ...(view.hostError ? [textElement(doc, "p", HOST_TEXT)] : []),
    ...(view.noClient ? noClientNote(doc) : []),
    ...view.clients.map((client) => clientBlock(doc, client)),
  ];
}

// An area changes only when its content does. The ring changes twice for each call,
// and a rebuilt button drops a press that spans the repaint, and a rebuilt scroller
// loses its place.
function areaPainter<T>(area: HTMLElement, build: (value: T) => HTMLElement[]): (value: T) => void {
  let shown: string | undefined;
  return (value) => {
    const next = JSON.stringify(value);
    if (next === shown) return;
    shown = next;
    area.replaceChildren(...build(value));
  };
}

// The block "This browser" has its own area at the top of the status, because its
// form keeps state that a repaint of the status must not rebuild.
function panelPainter(doc: Document): (view: PanelView) => void {
  const area = (): HTMLElement => doc.createElement("div");
  const [promptArea, browserArea, statusArea, logArea, stopArea] = [
    area(),
    area(),
    area(),
    area(),
    area(),
  ];
  logArea.className = "log";
  doc.body.replaceChildren(promptArea, browserArea, statusArea, logArea, stopArea);
  const showPrompts = areaPainter(promptArea, (prompts: PanelView["prompts"]) =>
    prompts.map((open) => renderPromptBlock(doc, open)),
  );
  const showBrowser = browserPainter(doc, browserArea);
  const showStatus = areaPainter(statusArea, (view: StatusView) => renderStatus(doc, view));
  const showLog = areaPainter(logArea, (calls: CallEntry[]) =>
    calls.length > 0 ? [callTable(doc, calls)] : [],
  );
  const showStop = areaPainter(stopArea, (stopNote: boolean) =>
    stopNote ? [textElement(doc, "p", STOP_TEXT)] : [],
  );
  return ({ hostError, noClient, clients, prompts, browser, calls, stopNote }) => {
    showPrompts(prompts);
    showBrowser(browser);
    showStatus({ hostError, noClient, clients });
    showLog(calls);
    showStop(stopNote);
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
export async function bootPanel(doc: Document): Promise<void> {
  const windowId = await currentWindow();
  const show = panelPainter(doc);
  await paintOnChange(PANEL_KEYS, async () => {
    const inputs = (await chrome.storage.session.get([...PANEL_KEYS])) as PanelInputs;
    show(selectPanel(inputs, windowId));
  });
  if (windowId !== null) holdPort(windowId);
}
