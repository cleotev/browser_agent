// Worker state in chrome.storage. The worker's memory is only a cache, because
// Chrome can stop the worker at any time. Only the worker writes here.

import type { EventHelloDaemon } from "./proto.js";

export const STORAGE_KEYS = {
  browserId: "browser_id",
  clients: "clients",
  tabSets: "tab_sets",
  gone: "gone",
  hostError: "host_error",
} as const;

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

type Clients = Record<string, ClientRecord>;
type TabSets = Record<string, number[]>;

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
// between them (spec 17.1, Tabs and groups, item 7).
export function addTab(client: string, tabId: number): Promise<boolean> {
  return enqueue(async () => {
    const [gone = [], sets = {}] = await readTwo<string[], TabSets>(
      STORAGE_KEYS.gone,
      STORAGE_KEYS.tabSets,
    );
    if (gone.includes(client)) return false;
    const tabs = sets[client] ?? [];
    if (tabs.includes(tabId)) return true;
    await chrome.storage.session.set({
      [STORAGE_KEYS.tabSets]: { ...sets, [client]: [...tabs, tabId] },
    });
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

export async function dropTabSet(client: string): Promise<void> {
  await updateSession<TabSets>(STORAGE_KEYS.tabSets, (sets = {}) => {
    delete sets[client];
    return sets;
  });
}

export function clearTabSets(): Promise<void> {
  return enqueue(() => chrome.storage.session.remove(STORAGE_KEYS.tabSets));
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
