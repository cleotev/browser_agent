// Worker state in chrome.storage. The worker's memory is only a cache, because
// Chrome can stop the worker at any time. Only the worker writes here.

import type { EventHelloDaemon } from "./proto.js";

export const STORAGE_KEYS = {
  browserId: "browser_id",
  clients: "clients",
  tabSets: "tab_sets",
  gone: "gone",
  hostError: "host_error",
  groups: "groups",
  clientColors: "client_colors",
  prompts: "prompts",
} as const;

// The name of a client with no record, as after a tab_open before the first hello.
export const UNKNOWN_CLIENT = "unknown";

export interface ClientRecord {
  client_name: string;
  client_path: string;
  label: string | null;
  profile_directory: string | null;
  paired: boolean;
}

export interface ClientUpdate {
  client: string;
  previous: ClientRecord | null;
  record: ClientRecord;
}

export interface HostError {
  message: string;
  at: number;
}

export type HelloFields = Pick<
  EventHelloDaemon,
  "client_name" | "client_path" | "label" | "profile_directory" | "paired"
>;

// Client, then window id, then group id.
export type Groups = Record<string, Record<string, number>>;

export interface TabPlace {
  windowId: number;
  groupId: number;
}

type Clients = Record<string, ClientRecord>;
type TabSets = Record<string, number[]>;
type Prompts = Record<string, unknown>; // The record shape belongs to the writer.

export interface BadgeInputs {
  sets: TabSets;
  gone: string[];
  clients: Clients;
  prompts: Prompts;
}

interface SessionItems {
  [STORAGE_KEYS.tabSets]: TabSets;
  [STORAGE_KEYS.gone]: string[];
  [STORAGE_KEYS.clients]: Clients;
  [STORAGE_KEYS.groups]: Groups;
  [STORAGE_KEYS.prompts]: Prompts;
}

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

async function readTwo<A, B>(a: string, b: string): Promise<[A | undefined, B | undefined]> {
  const items = await chrome.storage.session.get([a, b]);
  return [items[a] as A | undefined, items[b] as B | undefined];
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

export function upsertClient(client: string, hello: HelloFields): Promise<ClientUpdate> {
  return enqueue(async () => {
    const [clients = {}, gone = []] = await readTwo<Clients, string[]>(
      STORAGE_KEYS.clients,
      STORAGE_KEYS.gone,
    );
    const previous = clients[client] ?? null;
    const record: ClientRecord = {
      client_name: hello.client_name,
      client_path: hello.client_path,
      label: hello.label === undefined ? (previous?.label ?? null) : hello.label,
      profile_directory:
        hello.profile_directory === undefined
          ? (previous?.profile_directory ?? null)
          : hello.profile_directory,
      paired: hello.paired ?? previous?.paired ?? false,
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

// The gone check and the write share one step, so a client_gone cannot land
// between them (spec 17.1, Tabs and groups, item 7). `place` shares it too, so a
// group id never outlives its set. A tab already in the set still writes `place`.
export function addTab(client: string, tabId: number, place?: TabPlace): Promise<boolean> {
  return enqueue(async () => {
    const {
      gone = [],
      tab_sets: sets = {},
      groups = {},
    } = await readItems(STORAGE_KEYS.gone, STORAGE_KEYS.tabSets, STORAGE_KEYS.groups);
    if (gone.includes(client)) return false;
    const tabs = sets[client] ?? [];
    const items: Partial<SessionItems> = {};
    if (!tabs.includes(tabId)) {
      items[STORAGE_KEYS.tabSets] = { ...sets, [client]: [...tabs, tabId] };
    }
    if (place !== undefined) {
      const windows = { ...groups[client], [place.windowId]: place.groupId };
      items[STORAGE_KEYS.groups] = { ...groups, [client]: windows };
    }
    if (Object.keys(items).length > 0) await chrome.storage.session.set(items);
    return true;
  });
}

export function removeTab(tabId: number): Promise<string | null> {
  return enqueue(async () => {
    const sets = (await readSession<TabSets>(STORAGE_KEYS.tabSets)) ?? {};
    const owner = ownerIn(sets, tabId);
    if (owner === null) return null;
    const tabs = sets[owner].filter((id) => id !== tabId);
    if (tabs.length > 0) sets[owner] = tabs;
    else delete sets[owner];
    await chrome.storage.session.set({ [STORAGE_KEYS.tabSets]: sets });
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

// One step, so that a hello cannot land between the read and the drop.
export function takeTabSet(client: string): Promise<number[]> {
  return enqueue(async () => {
    const [sets = {}, groups = {}] = await readTwo<TabSets, Groups>(
      STORAGE_KEYS.tabSets,
      STORAGE_KEYS.groups,
    );
    const tabs = sets[client];
    if (tabs === undefined && groups[client] === undefined) return [];
    delete sets[client];
    delete groups[client];
    await chrome.storage.session.set({
      [STORAGE_KEYS.tabSets]: sets,
      [STORAGE_KEYS.groups]: groups,
    });
    return tabs ?? [];
  });
}

// A group is only the form of the set, so its ids go with the sets.
export function clearTabSets(): Promise<void> {
  return enqueue(() =>
    chrome.storage.session.remove([STORAGE_KEYS.tabSets, STORAGE_KEYS.groups]),
  );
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
// client's old window here.
export function adoptGroup(client: string, windowId: number, groupId: number): Promise<void> {
  return enqueue(async () => {
    const [gone = [], groups = {}] = await readTwo<string[], Groups>(
      STORAGE_KEYS.gone,
      STORAGE_KEYS.groups,
    );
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
    } = await readItems(
      STORAGE_KEYS.tabSets,
      STORAGE_KEYS.gone,
      STORAGE_KEYS.clients,
      STORAGE_KEYS.prompts,
    );
    return { sets, gone, clients, prompts };
  });
}

export async function markGone(client: string): Promise<void> {
  await updateSession<string[]>(STORAGE_KEYS.gone, (gone = []) =>
    gone.includes(client) ? gone : [...gone, client],
  );
}

// A lost link ends every client until its next hello, so a handler that ends
// later writes no set, as after client_gone.
export function markAllGone(): Promise<void> {
  return enqueue(async () => {
    const [clients = {}, gone = []] = await readTwo<Clients, string[]>(
      STORAGE_KEYS.clients,
      STORAGE_KEYS.gone,
    );
    await chrome.storage.session.set({
      [STORAGE_KEYS.gone]: [...new Set([...gone, ...Object.keys(clients)])],
    });
  });
}

export async function isGone(client: string): Promise<boolean> {
  return (await getGone()).includes(client);
}

export function getGone(): Promise<string[]> {
  return enqueue(async () => (await readSession<string[]>(STORAGE_KEYS.gone)) ?? []);
}

export function setHostError(message: string): Promise<void> {
  const error: HostError = { message, at: Date.now() };
  return enqueue(() => chrome.storage.session.set({ [STORAGE_KEYS.hostError]: error }));
}

export function clearHostError(): Promise<void> {
  return enqueue(() => chrome.storage.session.remove(STORAGE_KEYS.hostError));
}
