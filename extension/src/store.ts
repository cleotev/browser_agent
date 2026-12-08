// Worker state in chrome.storage. The worker's memory is only a cache, because
// Chrome can stop the worker at any time. Only the worker writes here.

import type {
  ActAction,
  Category,
  DownloadEntry,
  ErrorSource,
  EventHelloDaemon,
  Profile,
  PromptKind,
  PromptRule,
  ProtocolError,
} from "./proto.js";
import type { Prompts } from "./prompts.js";

export const STORAGE_KEYS = {
  browserId: "browser_id",
  clients: "clients",
  tabSets: "tab_sets",
  gone: "gone",
  hostError: "host_error",
  groups: "groups",
  clientColors: "client_colors",
  prompts: "prompts",
  promptWindow: "prompt_window",
  callRing: "call_ring",
  popups: "popups",
  leftGroup: "left_group",
  stopped: "stopped",
  shortcut: "shortcut",
  dialogTabs: "dialog_tabs",
  // M2.2 (spec 17.4, Storage). siteAlways and categoryAllow are in chrome.storage.local.
  // The others are in chrome.storage.session. tab_safety.ts reads and writes tabSafety
  // (#251), and the badge, the panel, and the prompt window read it (#254). grants.ts reads
  // and writes grants (#249), perm_store.ts reads and writes siteAlways and siteSession
  // (#252), checks/protected.ts writes declinedTargets (#255) and reads it (#256),
  // downloads.ts reads and writes heldDownloads (#260), categories.ts reads and writes
  // categoryAllow and writes categoryState, which the panel reads (#262), and secrets.ts reads
  // and writes secretAttempts (#259).
  siteAlways: "site_always",
  categoryAllow: "category_allow",
  siteSession: "site_session",
  grants: "grants",
  tabSafety: "tab_safety",
  declinedTargets: "declined_targets",
  secretAttempts: "secret_attempts",
  heldDownloads: "held_downloads",
  categoryState: "category_state",
  // M4 (spec 17.5, AM7, AM10): all in chrome.storage.session. page_scripts has pageScriptsOn and
  // setPageScripts here, and its readers and writers are in the header of page_scripts.ts (#406).
  // #407 writes download_log (downloads.ts, and addGone here) and reads it
  // (tools/downloadsList.ts). #414 writes network_tabs (network.ts), and the panel reads it. #415
  // writes recording_tabs (recording.ts), and the panel reads it.
  downloadLog: "download_log",
  pageScripts: "page_scripts",
  networkTabs: "network_tabs",
  recordingTabs: "recording_tabs",
} as const;

// What the badge reads, and so the keys whose change repaints it. The other keys
// change often and cannot change the badge. The call ring is one.
export const BADGE_KEYS = [
  STORAGE_KEYS.tabSets,
  STORAGE_KEYS.gone,
  STORAGE_KEYS.clients,
  STORAGE_KEYS.prompts,
  STORAGE_KEYS.stopped,
  STORAGE_KEYS.tabSafety, // The `!` of a tab in state user (#254).
] as const;

// What the side panel reads, and so the keys whose change repaints it.
export const PANEL_KEYS = [
  STORAGE_KEYS.clients,
  STORAGE_KEYS.tabSets,
  STORAGE_KEYS.gone,
  STORAGE_KEYS.hostError,
  STORAGE_KEYS.prompts,
  STORAGE_KEYS.callRing,
  STORAGE_KEYS.popups,
  STORAGE_KEYS.leftGroup,
  STORAGE_KEYS.stopped,
  STORAGE_KEYS.shortcut,
  STORAGE_KEYS.dialogTabs,
  STORAGE_KEYS.siteSession, // The block "Sites" (#252), with site_always of the local area.
  STORAGE_KEYS.tabSafety, // The alerts of a handover (#254) and of an injection mode (#262).
  STORAGE_KEYS.categoryState, // The block "Categories" (#262).
  STORAGE_KEYS.recordingTabs, // The rows "Recording" of the client block (#415, AM43).
  STORAGE_KEYS.networkTabs, // The rows "Network" of the client block (#414, AM43).
  STORAGE_KEYS.pageScripts, // The block "Page scripts" (#406, W1, W2).
] as const;

// The panel names its window in the port name, because a side-panel context has
// windowId -1 (from source, not tested live).
export const PANEL_PORT_PREFIX = "lba-panel:";

// The name of a client with no record, as after a tab_open before the first hello.
export const UNKNOWN_CLIENT = "unknown";

// The toolbar menu item and the command of the kill switch (spec 17.3, Stop, item 1).
export const STOP_COMMAND = "stop-agent";

// The text of the stop-agent shortcut in a commands.getAll list, empty when it has no
// key (spec 17.3, Stop, item 7).
export function shortcutOf(commands: chrome.commands.Command[]): string {
  return commands.find(({ name }) => name === STOP_COMMAND)?.shortcut ?? "";
}

export interface ClientRecord {
  client_name: string;
  client_path: string;
  label: string | null;
  profile_directory: string | null;
  paired: boolean;
  // The profiles of the last hello that had them (spec 17.3, Profile pick, item 1).
  profiles?: Profile[];
  // The key of the hello whose list is profiles: macOS refused the read of Local State
  // (spec 17.6, S19; #497).
  profiles_error?: "no_access";
  // The protocol and the release of the last daemon hello (spec 17.6, S5; #485). The panel shows
  // V1 or V2 for a protocol that is not PROTOCOL_VERSION.
  protocol_version?: number;
  lba_version?: string;
}

export interface ClientUpdate {
  client: string;
  previous: ClientRecord | null;
  record: ClientRecord;
}

export interface HostError {
  message: string;
  at: number;
  // Only while a pressed try runs (state H4 of the block "LBA program", #486).
  trying?: true;
}

export type HelloFields = Pick<
  EventHelloDaemon,
  | "client_name"
  | "client_path"
  | "label"
  | "profile_directory"
  | "paired"
  | "profiles"
  | "profiles_error"
  | "protocol_version"
  | "lba_version"
>;

// Client, then window id, then group id.
export type Groups = Record<string, Record<string, number>>;

interface TabPlace {
  windowId: number;
  groupId: number;
}

// A tab with no group: a popup where Chrome refused the group (spec 17.3, New tabs,
// D20). The panel lists it by the host of its URL.
interface PopupPlace {
  host: string;
}

// The stop state (spec 17.3, Stop, item 2): the time of the Stop. It holds for all
// clients until Resume.
export interface StopState {
  at: number;
}

// A press of the Stop or the Resume button of the side panel, for the worker.
export interface StopMessage {
  type: "stop_agent" | "resume_agent";
}

// A pick of the side panel, for the worker to send as a bind_pick.
export interface BindPickMessage {
  type: "bind_pick";
  profile_directory: string;
  label: string;
}

const LABEL_MAX = 40; // $defs/label maxLength in schema/messages.schema.json.

// The label rule of the pick (spec 17.3, Profile pick, item 2), in code points, as
// the schema maxLength and the daemon count them.
export function labelOk(label: string): boolean {
  const length = [...label].length;
  return length >= 1 && length <= LABEL_MAX;
}

// The action of an act (spec 17.3, UI state C1), or the op of a record_gif or a clipboard, for the
// tool cells "record_gif start" and "clipboard read" (plan 8.2, C2; #415, #416, AM17).
export type CallAction = ActAction | "start" | "stop" | "read" | "write";

// `action` is only on an act, a record_gif, and a clipboard (spec 17.3, UI state C1; plan 8.2,
// C2). `field` is the key name of a `type_secret` and never its value (plan 6.2, V), or the key
// names of the secret fields of a `form_fill`, joined with ", " (plan 8.2, C2; AM3). An entry
// still holds no args. A call that ended with `prompt` is `waiting` until its prompt ends, and
// `prompt` holds the prompt id while it waits (spec 17.4, Teardown and failure, the row "Log row
// waiting").
export interface CallEntry {
  id: string;
  client: string;
  client_name: string;
  tool: string;
  action?: CallAction;
  field?: string;
  // file_upload only: the file name, 80 characters at most, for the site cell (plan 8.2, C2;
  // AM25). #404 writes it.
  file?: string;
  site: string;
  started_at: number;
  ended_at: number | null;
  status: "running" | "waiting" | "ok" | "error" | "lost";
  code: string | null;
  prompt?: string;
}

export type Clients = Record<string, ClientRecord>;
type TabSets = Record<string, number[]>;
type Popups = Record<string, string>; // The host of each tab with no group, by tab id.
// The last tab that left the group of each client, by client (spec 17.3, New tabs, #227).
type LeftGroup = Record<string, number>;
// The title of each tab with a dialog mark, by tab id (spec 17.3, Dialogs, item 7). Page
// text: only the panel shows it.
type DialogTabs = Record<string, string>;

// The value types of the M2.2 keys (spec 17.4, Storage). A value is JSON, so each one
// is a list or a plain object, and a tab id is a string key.

// One entry of `grants`: a once grant, or a kept decline.
export interface KeptAnswer {
  client: string;
  key: string; // The prompt key.
  call: string; // The hash of the call.
  until: number; // 120 seconds after the answer.
  // The `grant` of the response.
  kind: PromptKind;
  rules: PromptRule[];
  source: ErrorSource;
  site?: string;
  pick?: number; // Only the grant of a tab_add prompt.
  error?: ProtocolError; // Only a kept decline: the error that the repeat gets.
}

export interface NodeKey {
  frame?: string;
  node: number;
}

// A masked node (#259): its key, and `password` when the node was an <input type="password"> at a
// type_secret into it (#309). A record with no `password`, as an older worker wrote it, is of a
// node that was no password field. `field` is the kind of the node at the type_secret (#419,
// AM45). An INPUT or a TEXTAREA holds its value apart from the document text. The text of an
// `other` node, as a contenteditable node, is document text, which a select-all can take. A record
// with no `field`, as a worker before #419 wrote it, counts as `other`.
export interface MaskedNode extends NodeKey {
  password?: true;
  field?: "input" | "textarea" | "other";
}

// The three surface fields are the surface of the injection alert, as in Handover.
// Only a mode with the reason injection has them.
export interface TabMode {
  mode: "ask_each";
  reason: string;
  match?: string;
  host?: string;
  source: ErrorSource;
  surface?: "panel" | "window";
  panel_window_id?: number;
  window_closed?: boolean;
}

export interface Handover {
  kind: "captcha" | "request";
  client: string;
  host: string;
  reason?: string;
  since: number;
  surface: "panel" | "window";
  panel_window_id?: number;
  window_closed?: boolean;
}

export interface TabSafety {
  state: "agent" | "user";
  mode: TabMode | null;
  sticky: NodeKey[];
  masked: MaskedNode[];
  handover?: Handover;
  cleared?: boolean;
  secret_typed?: boolean; // The tab got a type_secret.
  history_move?: boolean; // The last top navigation was a history move.
  captcha_done?: boolean; // Done ended a CAPTCHA handover, or a hand_over over a sign (#257, #468).
  secret_in_page?: boolean; // The document got a type_secret: eval_js refuses until the next top-frame commit (#544, AM80).
}

// The surface fields of an alert: a Handover record, or a TabMode with the reason injection
// (#262). A prompt record has the first two.
export type AlertPlace = Pick<TabMode, "surface" | "panel_window_id" | "window_closed">;

// The rule of the surfaces of an alert (#254; plan R11). The window shows each alert of the
// window that the person did not close. A panel shows each alert of its own window, and each
// alert whose window the person closed, so the alert stays in the side panel until Done or
// Clear (plan 6.2, S4).
function showsOn({ surface: on, panel_window_id, window_closed }: AlertPlace, surface: "panel" | "window", windowId: number | null): boolean {
  return surface === "window"
    ? on === "window" && window_closed !== true
    : (on === "panel" && panel_window_id === windowId) || (on === "window" && window_closed === true);
}

// The handover records that a surface shows (#254), oldest first, then by tab id. The pages
// and the close check of the prompt window read the same rule.
export function handoversOn(
  entries: Record<string, TabSafety>,
  surface: "panel" | "window",
  windowId: number | null = null,
): { tab_id: number; handover: Handover }[] {
  return Object.entries(entries)
    .flatMap(([tabId, { handover }]) =>
      handover !== undefined && showsOn(handover, surface, windowId) ? [{ tab_id: Number(tabId), handover }] : [],
    )
    .sort((a, b) => a.handover.since - b.handover.since || a.tab_id - b.tab_id);
}

// The injection modes that a surface shows (#262), by tab id, by the same rule. A category
// stores no mode, so it shows no alert.
export function modesOn(
  entries: Record<string, TabSafety>,
  surface: "panel" | "window",
  windowId: number | null = null,
): { tab_id: number; mode: TabMode }[] {
  return Object.entries(entries).flatMap(([tabId, { mode }]) =>
    mode?.reason === "injection" && showsOn(mode, surface, windowId) ? [{ tab_id: Number(tabId), mode }] : [],
  );
}

// The default of a tab_safety entry (#251): a tab with no entry reads it, and a change whose
// result is the default removes the entry. The stored fields win, so a field of a later issue
// stays, and an entry with any other key is not the default. tab_safety.ts writes by this rule,
// and shownChange reads by it.
const BASE_SAFETY_FIELDS = new Set(["state", "mode", "sticky", "masked"]);

export function safetyWithDefaults(stored: Partial<TabSafety> | undefined): TabSafety {
  return { state: "agent", mode: null, sticky: [], masked: [], ...stored };
}

export function isDefaultSafety(entry: TabSafety): boolean {
  return (
    entry.state === "agent" &&
    entry.mode === null &&
    entry.sticky.length === 0 &&
    entry.masked.length === 0 &&
    Object.keys(entry).every((key) => BASE_SAFETY_FIELDS.has(key))
  );
}

// The tab_safety entries as the surfaces read them: each with the default for an absent field
// and with no sticky ids, no masked nodes, and no flag of a type_secret, and none that is then
// the default. No surface reads these: the sticky ids (#255), the masked nodes,
// `secret_typed`, and `history_move` of the read-back mask (#259), and `secret_in_page` of the
// eval_js check (#544).
function shownSafety(value: unknown): string {
  const shown: Record<string, TabSafety> = {};
  if (typeof value === "object" && value !== null) {
    for (const [tabId, entry] of Object.entries(value as Record<string, Partial<TabSafety>>)) {
      const { secret_typed: _typed, history_move: _moved, secret_in_page: _inPage, ...rest } = safetyWithDefaults(entry);
      const kept = { ...rest, sticky: [], masked: [] };
      if (!isDefaultSafety(kept)) shown[tabId] = kept;
    }
  }
  return JSON.stringify(shown);
}

// A change of chrome.storage that a surface shows: a change of one of `keys`, except a write of
// tab_safety that the surfaces read the same. Each stored tree writes the sticky ids of its tab
// (#255), and a type_secret and a stored tree write the masked nodes (#259). Such a write
// changes neither the state, the mode, nor the handover record of a tab, so the badge and the
// pages skip the repaint for it (#254). Two equal values in another key order count as a
// change, which costs one repaint.
export function shownChange(changes: Record<string, unknown>, keys: readonly string[]): boolean {
  return keys.some((key) => {
    if (!(key in changes)) return false;
    if (key !== STORAGE_KEYS.tabSafety) return true;
    const { oldValue, newValue } = (changes[key] ?? {}) as { oldValue?: unknown; newValue?: unknown };
    return shownSafety(oldValue) !== shownSafety(newValue);
  });
}

export type SiteKeys = string[]; // site_always (local) and site_session.
export type CategoryAllow = Category[]; // category_allow (local).
export type DeclinedTargets = string[]; // The scheme, host, port, and path of a URL, with no query.
export type SecretAttempts = Record<string, number>; // By site key.
// A held download (#260): its source tab, the client, and the prompt id, which is empty until
// the prompt opens. `event` is there once download_pending went out, so the answer goes out as
// download_done (spec 17.4, Downloads, item 5): the case outlives a worker start.
export interface HeldDownload {
  tab_id: number;
  client: string;
  prompt: string;
  event?: true;
}
export type HeldDownloads = Record<string, HeldDownload>; // By download id.
// The value types of the M4 keys (spec 17.5, AM7, AM10). recording_tabs (#415), download_log
// (#407), network_tabs (#414), and page_scripts (#406) have a reader and a writer.
// tab_id (the tab of the source signal) and at (Date.now() at the hold) stay in the store only:
// no reader takes them out, and no tab end drops an entry (spec 17.5, downloads_list, item 2:
// the ends are 50 newer entries of the client id, client_gone, droppedExits of its id, a Chrome
// quit, and an extension reload). The page entry (DownloadEntry) has neither.
export interface DownloadLogEntry extends DownloadEntry {
  tab_id: number;
  at: number;
}
// download_log: one list for each client id (the client tag of the host, the daemon pid),
// newest first, 50 at most (D29, AM49).
export type DownloadLog = Record<string, DownloadLogEntry[]>;
export type PageScripts = boolean; // page_scripts: true while the person has Page scripts on (D17).
export type NetworkTabs = Record<string, string>; // network_tabs: by tab id, the client that started the list (D20).
export interface RecordingTab {
  client: string;
  frames: number;
  skipped: number;
}
// recording_tabs: by tab id (D26). The frames stay in memory.
export type RecordingTabs = Record<string, RecordingTab>;
export type CategoryStateValue = "ask" | "allowed" | "blocked_user" | "blocked_organization";
export type CategoryState = Record<string, CategoryStateValue>; // By category id.

export interface BadgeInputs {
  sets: TabSets;
  gone: string[];
  clients: Clients;
  prompts: Prompts;
  stopped: boolean;
  alert: boolean; // A tab is in state user (#254), or has an injection mode (#262).
}

interface SessionItems {
  [STORAGE_KEYS.hostError]: HostError;
  [STORAGE_KEYS.tabSets]: TabSets;
  [STORAGE_KEYS.gone]: string[];
  [STORAGE_KEYS.clients]: Clients;
  [STORAGE_KEYS.groups]: Groups;
  [STORAGE_KEYS.prompts]: Prompts;
  [STORAGE_KEYS.callRing]: CallEntry[];
  [STORAGE_KEYS.popups]: Popups;
  [STORAGE_KEYS.leftGroup]: LeftGroup;
  [STORAGE_KEYS.stopped]: StopState;
  [STORAGE_KEYS.shortcut]: string;
  [STORAGE_KEYS.dialogTabs]: DialogTabs;
  [STORAGE_KEYS.tabSafety]: Record<string, TabSafety>; // M2.2, the first key with a reader.
  [STORAGE_KEYS.grants]: KeptAnswer[]; // grants.ts (#249).
  [STORAGE_KEYS.siteSession]: SiteKeys; // perm_store.ts (#252).
  [STORAGE_KEYS.declinedTargets]: DeclinedTargets; // checks/protected.ts (#255 writes, #256 reads).
  [STORAGE_KEYS.heldDownloads]: HeldDownloads; // downloads.ts (#260).
  [STORAGE_KEYS.categoryState]: CategoryState; // categories.ts writes it, the panel reads it (#262).
  [STORAGE_KEYS.secretAttempts]: SecretAttempts; // secrets.ts (#259).
  [STORAGE_KEYS.recordingTabs]: RecordingTabs; // recording.ts writes it, the panel reads it (#415).
  [STORAGE_KEYS.downloadLog]: DownloadLog; // downloads.ts writes it, tools/downloadsList.ts reads it (#407).
  [STORAGE_KEYS.networkTabs]: NetworkTabs; // network.ts writes it, the panel reads it (#414).
  [STORAGE_KEYS.pageScripts]: PageScripts; // Its readers and writers: page_scripts.ts (#406).
}

// The keys of chrome.storage.local that a step of changeLocal reads and writes. browser_id
// has its own step (ensureBrowserId).
interface LocalItems {
  [STORAGE_KEYS.siteAlways]: SiteKeys; // perm_store.ts (#252).
  [STORAGE_KEYS.categoryAllow]: CategoryAllow; // categories.ts (#262).
}

export type PanelInputs = Partial<Pick<SessionItems, (typeof PANEL_KEYS)[number]>>;

// chrome.storage has no transaction, so every access takes a turn on one chain.
// Reads do too, so that a read sees the writes that came before it.
let tail: Promise<unknown> = Promise.resolve();

function enqueue<T>(step: () => Promise<T>): Promise<T> {
  const run = tail.then(step);
  tail = run.catch(() => undefined);
  return run;
}

async function readSession<T>(key: string): Promise<T | undefined> {
  const items = await chrome.storage.session.get(key);
  return items[key] as T | undefined;
}

async function readItems(...keys: (keyof SessionItems)[]): Promise<Partial<SessionItems>> {
  return (await chrome.storage.session.get(keys)) as Partial<SessionItems>;
}

function ownerIn(sets: TabSets, tabId: number): string | null {
  for (const [client, tabs] of Object.entries(sets)) {
    if (tabs.includes(tabId)) return client;
  }
  return null;
}

export function ensureBrowserId(): Promise<string> {
  return enqueue(async () => {
    const key = STORAGE_KEYS.browserId;
    const stored = (await chrome.storage.local.get(key))[key];
    if (typeof stored === "string") return stored;
    const id = crypto.randomUUID();
    await chrome.storage.local.set({ [key]: id });
    return id;
  });
}

export function updateSession<T>(key: string, change: (current: T | undefined) => T): Promise<T> {
  return enqueue(async () => {
    const next = change(await readSession<T>(key));
    await chrome.storage.session.set({ [key]: next });
    return next;
  });
}

// A step that writes only a change (#251): a change that returns its input writes
// nothing, and `undefined` removes the key. The input is a new copy of the stored value at
// each step, so a change builds a new value and does not edit its input: an edit in place
// that returns the input is lost. It gives the value after the step, so a change that
// returns its input is a read on the chain.
function changeIn<T>(
  area: "session" | "local",
  key: string,
  change: (current: T | undefined) => T | undefined,
): Promise<T | undefined> {
  return enqueue(async () => {
    const storage = chrome.storage[area];
    const current = (await storage.get(key))[key] as T | undefined;
    const next = change(current);
    if (next === current) return current;
    if (next === undefined) await storage.remove(key);
    else await storage.set({ [key]: next });
    return next;
  });
}

export function changeSession<K extends keyof SessionItems>(
  key: K,
  change: (current: SessionItems[K] | undefined) => SessionItems[K] | undefined,
): Promise<SessionItems[K] | undefined> {
  return changeIn("session", key, change);
}

// The same step on chrome.storage.local (#252).
export function changeLocal<K extends keyof LocalItems>(
  key: K,
  change: (current: LocalItems[K] | undefined) => LocalItems[K] | undefined,
): Promise<LocalItems[K] | undefined> {
  return changeIn("local", key, change);
}

// Both lists of the saved site answers in one step, so a read costs one turn of the chain.
export function readSites(): Promise<{ always: SiteKeys; session: SiteKeys }> {
  return enqueue(async () => {
    const [local, session] = await Promise.all([
      chrome.storage.local.get(STORAGE_KEYS.siteAlways),
      chrome.storage.session.get(STORAGE_KEYS.siteSession),
    ]);
    return {
      always: (local[STORAGE_KEYS.siteAlways] as SiteKeys | undefined) ?? [],
      session: (session[STORAGE_KEYS.siteSession] as SiteKeys | undefined) ?? [],
    };
  });
}

// The clients go with the ring in one read, because a call's start and end can
// come in one turn. The worker writes only a changed ring, so a change that returns
// its input costs no onChanged.
export function updateRing(
  change: (ring: CallEntry[], clients: Clients) => CallEntry[],
): Promise<void> {
  return enqueue(async () => {
    const { call_ring: ring = [], clients = {} } = await readItems(
      STORAGE_KEYS.callRing,
      STORAGE_KEYS.clients,
    );
    const next = change(ring, clients);
    if (next !== ring) await chrome.storage.session.set({ [STORAGE_KEYS.callRing]: next });
  });
}

// Frames are not checked against the schema here, so an entry that is not a
// directory and a name drops out and cannot break the panel. A value that is not a
// list is no list.
function profilesOf(value: unknown): Profile[] | undefined {
  if (!Array.isArray(value)) return undefined;
  return value.flatMap((entry: unknown) => {
    const { directory, name } = (entry ?? {}) as Partial<Record<keyof Profile, unknown>>;
    return typeof directory === "string" && typeof name === "string" ? [{ directory, name }] : [];
  });
}

// A list in the hello replaces the stored one, also an empty list, and a hello with
// no list keeps it, as with the label. The key profiles_error goes with the list of its
// hello (spec 17.6, S19): a hello with a list sets or clears it, and a hello with no list
// keeps both. The frame is not checked here, so another value is no key. The two versions
// are the ones that handleHello read for the version check, and each hello replaces both,
// so a hello with no release shows "unknown" and never a stale one (E9).
export function upsertClient(client: string, hello: HelloFields): Promise<ClientUpdate> {
  return enqueue(async () => {
    const { clients = {}, gone = [] } = await readItems(STORAGE_KEYS.clients, STORAGE_KEYS.gone);
    const previous = clients[client] ?? null;
    const listed = profilesOf(hello.profiles);
    const profiles = listed ?? previous?.profiles;
    const refused =
      listed === undefined ? previous?.profiles_error === "no_access" : hello.profiles_error === "no_access";
    const record: ClientRecord = {
      client_name: hello.client_name,
      client_path: hello.client_path,
      label: hello.label === undefined ? (previous?.label ?? null) : hello.label,
      profile_directory:
        hello.profile_directory === undefined
          ? (previous?.profile_directory ?? null)
          : hello.profile_directory,
      paired: hello.paired ?? previous?.paired ?? false,
      ...(profiles === undefined ? {} : { profiles }),
      ...(refused ? { profiles_error: "no_access" as const } : {}),
      protocol_version: hello.protocol_version,
      lba_version: hello.lba_version,
    };
    await chrome.storage.session.set({
      [STORAGE_KEYS.clients]: { ...clients, [client]: record },
      [STORAGE_KEYS.gone]: gone.filter((id) => id !== client),
    });
    return { client, previous, record };
  });
}

export function getClients(): Promise<Record<string, ClientRecord>> {
  return enqueue(async () => (await readSession<Clients>(STORAGE_KEYS.clients)) ?? {});
}

// The live clients: each client that is not gone, in the key order of clients.
export function liveIds(clients: Clients, gone: string[]): string[] {
  return Object.keys(clients).filter((id) => !gone.includes(id));
}

// Whether a daemon can hear a pick: a client that is not gone.
export function hasLiveClient(): Promise<boolean> {
  return enqueue(async () => {
    const { clients = {}, gone = [] } = await readItems(STORAGE_KEYS.clients, STORAGE_KEYS.gone);
    return liveIds(clients, gone).length > 0;
  });
}

// The gone check and the write share one step, so a client_gone cannot land
// between them (spec 17.1, Tabs and groups, item 7). `place` shares it too, so a
// group id or a host never outlives its set. A tab already in the set still writes
// `place`.
export function addTab(
  client: string,
  tabId: number,
  place?: TabPlace | PopupPlace,
): Promise<boolean> {
  return enqueue(async () => {
    const {
      gone = [],
      tab_sets: sets = {},
      groups = {},
      popups = {},
    } = await readItems(
      STORAGE_KEYS.gone,
      STORAGE_KEYS.tabSets,
      STORAGE_KEYS.groups,
      STORAGE_KEYS.popups,
    );
    if (gone.includes(client)) return false;
    const tabs = sets[client] ?? [];
    const items: Partial<SessionItems> = {};
    if (!tabs.includes(tabId)) {
      items[STORAGE_KEYS.tabSets] = { ...sets, [client]: [...tabs, tabId] };
    }
    if (place !== undefined && "host" in place) {
      items[STORAGE_KEYS.popups] = { ...popups, [tabId]: place.host };
    } else if (place !== undefined) {
      const windows = { ...groups[client], [place.windowId]: place.groupId };
      items[STORAGE_KEYS.groups] = { ...groups, [client]: windows };
    }
    if (Object.keys(items).length > 0) await chrome.storage.session.set(items);
    return true;
  });
}

// The step of changeSession for a client that is not gone: a gone client writes nothing. The
// gone check and the write share one step, as addTab, so a client_gone cannot land between them
// (spec 17.1, Tabs and groups, item 7). download_log uses it (#407).
export function changeLiveSession<K extends keyof SessionItems>(
  client: string,
  key: K,
  change: (current: SessionItems[K] | undefined) => SessionItems[K] | undefined,
): Promise<void> {
  return enqueue(async () => {
    const { gone = [], [key]: current } = await readItems(STORAGE_KEYS.gone, key);
    if (gone.includes(client)) return;
    const next = change(current);
    if (next === current) return;
    if (next === undefined) await chrome.storage.session.remove(key);
    else await chrome.storage.session.set({ [key]: next });
  });
}

// A record by tab id (a host, a dialog title, a tab_safety entry) without the tabs that
// leave it, or null when none of them has one.
export function withoutTabs<T>(
  entries: Record<string, T>,
  tabIds: number[],
): Record<string, T> | null {
  const left = Object.entries(entries).filter(([tabId]) => !tabIds.includes(Number(tabId)));
  return left.length === Object.keys(entries).length ? null : Object.fromEntries(left);
}

// The host and the dialog title of a tab go with the tab when it leaves its set.
export function removeTab(tabId: number): Promise<string | null> {
  return enqueue(async () => {
    const {
      tab_sets: sets = {},
      popups = {},
      dialog_tabs: titles = {},
    } = await readItems(STORAGE_KEYS.tabSets, STORAGE_KEYS.popups, STORAGE_KEYS.dialogTabs);
    const owner = ownerIn(sets, tabId);
    if (owner === null) return null;
    const tabs = sets[owner].filter((id) => id !== tabId);
    if (tabs.length > 0) sets[owner] = tabs;
    else delete sets[owner];
    const hosts = withoutTabs(popups, [tabId]);
    const marks = withoutTabs(titles, [tabId]);
    await chrome.storage.session.set({
      [STORAGE_KEYS.tabSets]: sets,
      ...(hosts === null ? {} : { [STORAGE_KEYS.popups]: hosts }),
      ...(marks === null ? {} : { [STORAGE_KEYS.dialogTabs]: marks }),
    });
    return owner;
  });
}

// A tab that left the group of a client because no set took it (#227). It is only a note
// of the panel, so a gone client gets none.
export function noteLeftGroup(client: string, tabId: number): Promise<void> {
  return enqueue(async () => {
    const { gone = [], left_group: left = {} } = await readItems(
      STORAGE_KEYS.gone,
      STORAGE_KEYS.leftGroup,
    );
    if (gone.includes(client) || left[client] === tabId) return;
    await chrome.storage.session.set({ [STORAGE_KEYS.leftGroup]: { ...left, [client]: tabId } });
  });
}

// A URL change of a tab with no group. It writes only a host that is still stored.
export function setPopupHost(tabId: number, host: string): Promise<void> {
  return enqueue(async () => {
    const popups = (await readSession<Popups>(STORAGE_KEYS.popups)) ?? {};
    if (!(tabId in popups) || popups[tabId] === host) return;
    await chrome.storage.session.set({ [STORAGE_KEYS.popups]: { ...popups, [tabId]: host } });
  });
}

// The title of a tab with a dialog mark (#223). The owner check shares the step, so a
// write after the tab left its set, a port loss, or a worker start leaves no entry. A tab
// that leaves its set later loses its entry with it (removeTab, takeTabSet), and the mark
// that stays in the worker writes no new entry, because the tab is in no set. A write
// with no change writes nothing.
export function setDialogTab(tabId: number, title: string): Promise<void> {
  return enqueue(async () => {
    const { tab_sets: sets = {}, dialog_tabs: titles = {} } = await readItems(
      STORAGE_KEYS.tabSets,
      STORAGE_KEYS.dialogTabs,
    );
    if (ownerIn(sets, tabId) === null || titles[tabId] === title) return;
    await chrome.storage.session.set({ [STORAGE_KEYS.dialogTabs]: { ...titles, [tabId]: title } });
  });
}

// The mark of the tab is gone. A tab with no entry writes nothing.
export function dropDialogTab(tabId: number): Promise<void> {
  return enqueue(async () => {
    const titles = (await readSession<DialogTabs>(STORAGE_KEYS.dialogTabs)) ?? {};
    if (!(tabId in titles)) return;
    delete titles[tabId];
    await chrome.storage.session.set({ [STORAGE_KEYS.dialogTabs]: titles });
  });
}

// A replaced tab (D78, A16; spec 17.4, Storage, item 3): Chrome gave the tab a new id.
// One step moves the id in the set of its owner, in the same place, so no owner check
// sees both ids or neither. The host of a tab with no group and the note of a tab that
// left a group move with it. The dialog title of the old id goes and does not move (#251):
// the worker drops the dialog mark of the old id, and the dialog went with the old page,
// so a moved title would have no mark behind it. Chrome fires the event for any tab, so a
// tab that no key names writes nothing. It gives the owner, or null.
export function replaceTab(added: number, removed: number): Promise<string | null> {
  return enqueue(async () => {
    const {
      tab_sets: sets = {},
      popups = {},
      dialog_tabs: titles = {},
      left_group: left = {},
    } = await readItems(
      STORAGE_KEYS.tabSets,
      STORAGE_KEYS.popups,
      STORAGE_KEYS.dialogTabs,
      STORAGE_KEYS.leftGroup,
    );
    const items: Partial<SessionItems> = {};
    const owner = ownerIn(sets, removed);
    if (owner !== null) {
      const tabs = sets[owner].map((id) => (id === removed ? added : id));
      items[STORAGE_KEYS.tabSets] = { ...sets, [owner]: [...new Set(tabs)] };
    }
    const hosts = withoutTabs(popups, [removed]);
    if (hosts !== null) items[STORAGE_KEYS.popups] = { ...hosts, [added]: popups[removed] };
    const marks = withoutTabs(titles, [removed]);
    if (marks !== null) items[STORAGE_KEYS.dialogTabs] = marks;
    const noted = Object.entries(left).filter(([, tabId]) => tabId === removed);
    if (noted.length > 0) {
      items[STORAGE_KEYS.leftGroup] = {
        ...left,
        ...Object.fromEntries(noted.map(([client]) => [client, added])),
      };
    }
    if (Object.keys(items).length > 0) await chrome.storage.session.set(items);
    return owner;
  });
}

export async function getTabs(client: string): Promise<number[]> {
  return (await getTabSets())[client] ?? [];
}

export function getTabSets(): Promise<Record<string, number[]>> {
  return enqueue(async () => (await readSession<TabSets>(STORAGE_KEYS.tabSets)) ?? {});
}

export async function ownerOf(tabId: number): Promise<string | null> {
  return ownerIn(await getTabSets(), tabId);
}

export interface TakenSet {
  tabs: number[];
  groupIds: number[];
}

// One step, so that a hello cannot land between the read and the drop. The group ids
// go out too, because the client's groups get the orphan title (spec 17.3, Orphans). The
// hosts and the dialog titles of the tabs, and the note of a tab that left a group of the
// client, go with the set.
export function takeTabSet(client: string): Promise<TakenSet> {
  return enqueue(async () => {
    const {
      tab_sets: sets = {},
      groups = {},
      popups = {},
      dialog_tabs: titles = {},
      left_group: left = {},
    } = await readItems(
      STORAGE_KEYS.tabSets,
      STORAGE_KEYS.groups,
      STORAGE_KEYS.popups,
      STORAGE_KEYS.dialogTabs,
      STORAGE_KEYS.leftGroup,
    );
    const tabs = sets[client];
    const windows = groups[client];
    const note = client in left;
    if (tabs === undefined && windows === undefined && !note) return { tabs: [], groupIds: [] };
    delete sets[client];
    delete groups[client];
    delete left[client];
    const hosts = withoutTabs(popups, tabs ?? []);
    const marks = withoutTabs(titles, tabs ?? []);
    await chrome.storage.session.set({
      [STORAGE_KEYS.tabSets]: sets,
      [STORAGE_KEYS.groups]: groups,
      ...(hosts === null ? {} : { [STORAGE_KEYS.popups]: hosts }),
      ...(marks === null ? {} : { [STORAGE_KEYS.dialogTabs]: marks }),
      ...(note ? { [STORAGE_KEYS.leftGroup]: left } : {}),
    });
    return { tabs: tabs ?? [], groupIds: Object.values(windows ?? {}) };
  });
}

// A group, a host, and the note of a tab that left a group are only the form of the set,
// so they go with the sets.
export function clearTabSets(): Promise<void> {
  return enqueue(() =>
    chrome.storage.session.remove([
      STORAGE_KEYS.dialogTabs, // A title shows only for a tab of a set.
      STORAGE_KEYS.tabSets,
      STORAGE_KEYS.groups,
      STORAGE_KEYS.popups,
      STORAGE_KEYS.leftGroup,
    ]),
  );
}

export interface GroupInputs {
  groups: Groups;
  clients: Clients;
  sets: TabSets;
}

// One get, so that a teardown reads the groups of each client in one step before the
// clear.
export function readGroupInputs(): Promise<GroupInputs> {
  return enqueue(async () => {
    const {
      groups = {},
      clients = {},
      tab_sets: sets = {},
    } = await readItems(STORAGE_KEYS.groups, STORAGE_KEYS.clients, STORAGE_KEYS.tabSets);
    return { groups, clients, sets };
  });
}

export function getGroups(): Promise<Groups> {
  return enqueue(async () => (await readSession<Groups>(STORAGE_KEYS.groups)) ?? {});
}

export function forgetGroup(groupId: number): Promise<void> {
  return enqueue(async () => {
    const groups = (await readSession<Groups>(STORAGE_KEYS.groups)) ?? {};
    let found = false;
    for (const [client, windows] of Object.entries(groups)) {
      for (const [windowId, id] of Object.entries(windows)) {
        if (id !== groupId) continue;
        delete windows[windowId];
        found = true;
      }
      if (Object.keys(windows).length === 0) delete groups[client];
    }
    if (found) await chrome.storage.session.set({ [STORAGE_KEYS.groups]: groups });
  });
}

// A moved group keeps its id (from source, not tested live), so the id leaves the
// client's old window here. A windowId of -1 names no window, so it writes nothing and
// the next event decides.
export function adoptGroup(client: string, windowId: number, groupId: number): Promise<void> {
  return enqueue(async () => {
    if (windowId === chrome.windows.WINDOW_ID_NONE) return;
    const { gone = [], groups = {} } = await readItems(STORAGE_KEYS.gone, STORAGE_KEYS.groups);
    if (gone.includes(client)) return;
    const others = Object.entries(groups[client] ?? {}).filter(([, id]) => id !== groupId);
    const windows = { ...Object.fromEntries(others), [windowId]: groupId };
    await chrome.storage.session.set({
      [STORAGE_KEYS.groups]: { ...groups, [client]: windows },
    });
  });
}

// An append-only list, because Object.keys(clients) sorts pid keys by number and
// not by arrival. A client keeps its index after client_gone and hello.
export function colorIndex(client: string): Promise<number> {
  return enqueue(async () => {
    const colors = (await readSession<string[]>(STORAGE_KEYS.clientColors)) ?? [];
    const index = colors.indexOf(client);
    if (index !== -1) return index;
    await chrome.storage.session.set({ [STORAGE_KEYS.clientColors]: [...colors, client] });
    return colors.length;
  });
}

// One get, so that the snapshot comes from one moment on the chain.
export function readBadgeInputs(): Promise<BadgeInputs> {
  return enqueue(async () => {
    const {
      tab_sets: sets = {},
      gone = [],
      clients = {},
      prompts = {},
      stopped,
      tab_safety: safety = {},
    } = await readItems(...BADGE_KEYS);
    const alert = Object.values(safety).some(({ state, mode }) => state === "user" || mode?.reason === "injection");
    return { sets, gone, clients, prompts, stopped: stopped !== undefined, alert };
  });
}

export function getPrompts(): Promise<Prompts> {
  return enqueue(async () => (await readSession<Prompts>(STORAGE_KEYS.prompts)) ?? {});
}

export function updatePrompts(change: (prompts: Prompts) => Prompts): Promise<Prompts> {
  return updateSession<Prompts>(STORAGE_KEYS.prompts, (prompts = {}) => change(prompts));
}

export function getPromptWindow(): Promise<number | null> {
  return enqueue(async () => (await readSession<number>(STORAGE_KEYS.promptWindow)) ?? null);
}

export function setPromptWindow(windowId: number | null): Promise<void> {
  const key = STORAGE_KEYS.promptWindow;
  return enqueue(() =>
    windowId === null
      ? chrome.storage.session.remove(key)
      : chrome.storage.session.set({ [key]: windowId }),
  );
}

const EXITED_MAX = 3; // The exited clients that keep a record.

// The gone clients whose records go (spec 17.3, Exited clients, #225). From the newest
// exit back, the first exit of each identity (the name and the path) stays. At most
// EXITED_MAX stay, and each other exit goes. An id with no record does not count. A live
// client is not on the gone list, so its record never goes.
function droppedExits(clients: Clients, gone: string[]): string[] {
  const kept = new Set<string>(); // The identities that keep a record.
  return gone.toReversed().filter((id) => {
    const record = clients[id];
    if (record === undefined) return false;
    const identity = JSON.stringify([record.client_name, record.client_path]);
    if (kept.size === EXITED_MAX || kept.has(identity)) return true;
    kept.add(identity);
    return false;
  });
}

// One step adds the ids to the gone list and drops the records, so the panel never shows
// too many exited clients. The order of the gone list is the order of the exits. The newest
// exit keeps its record, so the orphan title of a client_gone finds its name. The gone list
// keeps each id, because an id on it stops a late write of a handler (spec 17.1, Tabs and
// groups, item 7). The step writes clients only when a record goes, so a client_gone with
// no drop costs no onChanged of clients.
// AM62: the download_log list of each id whose record goes leaves in the same write, so a
// daemon that exited during a port loss, which never gets client_gone, loses its list when its
// record goes. The step writes download_log only when such a list goes.
function addGone(ids: (clients: Clients) => string[]): Promise<void> {
  return enqueue(async () => {
    const {
      clients = {},
      gone = [],
      download_log: log = {},
    } = await readItems(STORAGE_KEYS.clients, STORAGE_KEYS.gone, STORAGE_KEYS.downloadLog);
    const next = [...new Set([...gone, ...ids(clients)])];
    const dropped = droppedExits(clients, next);
    for (const id of dropped) delete clients[id];
    const lists = dropped.filter((id) => log[id] !== undefined);
    for (const id of lists) delete log[id];
    await chrome.storage.session.set({
      [STORAGE_KEYS.gone]: next,
      ...(dropped.length === 0 ? {} : { [STORAGE_KEYS.clients]: clients }),
      ...(lists.length === 0 ? {} : { [STORAGE_KEYS.downloadLog]: log }),
    });
  });
}

export function markGone(client: string): Promise<void> {
  return addGone(() => [client]);
}

// A lost link ends every client until its next hello, so a handler that ends
// later writes no set, as after client_gone. A daemon that still runs sends a new hello,
// and its record comes back.
export function markAllGone(): Promise<void> {
  return addGone(Object.keys);
}

export async function isGone(client: string): Promise<boolean> {
  return (await getGone()).includes(client);
}

export function getGone(): Promise<string[]> {
  return enqueue(async () => (await readSession<string[]>(STORAGE_KEYS.gone)) ?? []);
}

// On the store chain, so a read after the write of a Stop sees it.
export function isStopped(): Promise<boolean> {
  return enqueue(async () => (await readSession<StopState>(STORAGE_KEYS.stopped)) !== undefined);
}

// A second Stop keeps the time of the first (spec 17.3, UI state A3).
export function setStopped(at: number): Promise<void> {
  return enqueue(async () => {
    if ((await readSession<StopState>(STORAGE_KEYS.stopped)) !== undefined) return;
    await chrome.storage.session.set({ [STORAGE_KEYS.stopped]: { at } });
  });
}

export function clearStopped(): Promise<void> {
  return enqueue(() => chrome.storage.session.remove(STORAGE_KEYS.stopped));
}

// page_scripts (D17, #406): true while the person has Page scripts on; absent and false are off. On
// the store chain, so a read after the write of a press or of a Stop sees it.
export function pageScriptsOn(): Promise<boolean> {
  return enqueue(async () => (await readSession<PageScripts>(STORAGE_KEYS.pageScripts)) === true);
}

// A change step, so a press that gives the stored value writes nothing. Off writes false, so the
// stored value after a Stop is false (#406).
export async function setPageScripts(on: boolean): Promise<void> {
  await changeSession(STORAGE_KEYS.pageScripts, () => on);
}

export function setShortcut(shortcut: string): Promise<void> {
  return enqueue(() => chrome.storage.session.set({ [STORAGE_KEYS.shortcut]: shortcut }));
}

export function setHostError(message: string): Promise<void> {
  const error: HostError = { message, at: Date.now() };
  return enqueue(() => chrome.storage.session.set({ [STORAGE_KEYS.hostError]: error }));
}

export function clearHostError(): Promise<void> {
  return enqueue(() => chrome.storage.session.remove(STORAGE_KEYS.hostError));
}

// The mark of a pressed try on the stored fault (#486). A change step: with no stored fault it
// writes nothing, and neither does a value that is stored already. setHostError writes the whole
// value, so a new fault ends the mark in the same write.
export async function setHostTrying(on: boolean): Promise<void> {
  await changeSession(STORAGE_KEYS.hostError, (stored) => {
    if (stored === undefined || (stored.trying === true) === on) return stored;
    const { message, at } = stored;
    return on ? { message, at, trying: true } : { message, at };
  });
}
