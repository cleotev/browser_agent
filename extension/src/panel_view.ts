// The side panel. It shows stored state and holds a port only to say that it is
// open. A worker stop closes the port, so the panel connects again.

import type { SendAnswer } from "./prompt_view.js";
import { renderPromptBlock, sendAnswer, textElement } from "./prompt_view.js";
import { coalesced } from "./repaint.js";
import type { CallEntry, Clients, HostError, PromptRecord, Prompts } from "./store.js";
import { PANEL_KEYS, PANEL_PORT_PREFIX } from "./store.js";

const RECONNECT_MS = 1_000;

export interface PanelInputs {
  clients?: Clients;
  tab_sets?: Record<string, number[]>;
  gone?: string[];
  host_error?: HostError;
  prompts?: Prompts;
  call_ring?: CallEntry[];
}

interface ClientView {
  name: string;
  path: string;
  label: string | null;
  tabs: number;
  exited: boolean;
}

export interface PanelView {
  hostError: boolean;
  noClient: boolean;
  stopNote: boolean;
  prompts: [string, PromptRecord][];
  clients: ClientView[];
  calls: CallEntry[];
}

function runningFirst(ring: CallEntry[]): CallEntry[] {
  const newest = ring.toReversed();
  const running = ({ status }: CallEntry): boolean => status === "running";
  return [...newest.filter(running), ...newest.filter((entry) => !running(entry))];
}

export function selectPanel(inputs: PanelInputs, windowId: number | null): PanelView {
  const { clients = {}, tab_sets: sets = {}, gone = [], prompts = {} } = inputs;
  const ring = inputs.call_ring ?? [];
  const isLive = (id: string): boolean => !gone.includes(id);
  const hasTrace = (id: string): boolean =>
    (sets[id]?.length ?? 0) > 0 || ring.some(({ client }) => client === id);
  const live = Object.keys(clients).filter(isLive);
  const shown = Object.keys(clients).filter((id) => isLive(id) || hasTrace(id));
  const hostError = inputs.host_error !== undefined && live.length === 0;
  return {
    hostError,
    noClient: !hostError && shown.length === 0 && ring.length === 0,
    stopNote: live.length > 0,
    prompts: Object.entries(prompts).filter(
      ([, record]) => record.surface === "panel" && record.panel_window_id === windowId,
    ),
    clients: shown.map((id) => ({
      name: clients[id].client_name,
      path: clients[id].client_path,
      label: clients[id].label,
      tabs: sets[id]?.length ?? 0,
      exited: !isLive(id),
    })),
    calls: runningFirst(ring),
  };
}

function clientRow(doc: Document, term: string, value: string): HTMLElement {
  const row = doc.createElement("div");
  row.append(textElement(doc, "dt", term), textElement(doc, "dd", value));
  return row;
}

function clientBlock(doc: Document, client: ClientView): HTMLElement {
  const block = doc.createElement("dl");
  block.className = "block";
  if (client.exited) {
    block.append(clientRow(doc, "Client", `${client.name} (exited)`));
    return block;
  }
  block.append(
    clientRow(doc, "Client", client.name),
    clientRow(doc, "Path", client.path),
    clientRow(doc, "Browser", client.label ?? "not recorded"),
    clientRow(doc, "Tabs", String(client.tabs)),
  );
  return block;
}

function callRow(doc: Document, entry: CallEntry): HTMLElement {
  const cells = [
    new Date(entry.started_at).toTimeString().slice(0, 8),
    entry.client_name,
    entry.tool,
    entry.site,
    entry.code ?? entry.status,
  ];
  const row = doc.createElement("tr");
  row.append(...cells.map((text) => textElement(doc, "td", text)));
  return row;
}

function callLog(doc: Document, calls: CallEntry[]): HTMLElement {
  const table = doc.createElement("table");
  table.append(...calls.map((entry) => callRow(doc, entry)));
  const log = doc.createElement("div");
  log.className = "log";
  log.append(table);
  return log;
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

function renderStatus(doc: Document, view: PanelView): HTMLElement[] {
  return [
    ...(view.hostError ? [textElement(doc, "p", HOST_TEXT)] : []),
    ...(view.noClient ? noClientNote(doc) : []),
    ...view.clients.map((client) => clientBlock(doc, client)),
    ...(view.calls.length > 0 ? [callLog(doc, view.calls)] : []),
    ...(view.stopNote ? [textElement(doc, "p", STOP_TEXT)] : []),
  ];
}

// The ring changes twice for each call. A rebuilt button drops a press that spans
// the repaint, and a rebuilt log loses its scroll, so the prompts have their own area
// that changes only with them, and the log keeps its place.
function panelPainter(doc: Document, answer: SendAnswer): (view: PanelView) => void {
  const promptArea = doc.createElement("div");
  const statusArea = doc.createElement("div");
  doc.body.replaceChildren(promptArea, statusArea);
  let shownPrompts = JSON.stringify([]);
  let log: HTMLElement | undefined;
  return (view) => {
    const prompts = JSON.stringify(view.prompts);
    if (prompts !== shownPrompts) {
      shownPrompts = prompts;
      promptArea.replaceChildren(...view.prompts.map((open) => renderPromptBlock(doc, open, answer)));
    }
    const status = renderStatus(doc, view);
    const top = log?.scrollTop ?? 0;
    log = status.find(({ className }) => className === "log");
    statusArea.replaceChildren(...status);
    if (log !== undefined) log.scrollTop = top;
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

// The listener comes first, so a change during the first paint repaints. With no
// window id the panel holds no port, because a prompt could not show here.
export async function bootPanel(doc: Document): Promise<void> {
  let windowId: number | null = null;
  const show = panelPainter(doc, sendAnswer);
  const paint = coalesced(async () => {
    const inputs = (await chrome.storage.session.get([...PANEL_KEYS])) as PanelInputs;
    show(selectPanel(inputs, windowId));
  });
  chrome.storage.session.onChanged.addListener((changes) => {
    if (PANEL_KEYS.some((key) => key in changes)) void paint();
  });
  await paint();
  windowId = await currentWindow();
  if (windowId === null) return;
  holdPort(windowId);
  await paint();
}
