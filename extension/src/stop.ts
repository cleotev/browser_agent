// The kill switch (spec 17.3, Stop; D16, D23 to D25). Three controls call stop(): the
// Stop button of the side panel (a message), the toolbar menu item, and the command.
// None needs the side panel or the debugger bar. The stop state is the session key
// `stopped`, for all clients, so it outlives a worker stop. While it is set, dispatch
// refuses each request but browser_status and tab_list, and cdp.ts refuses each attach.

import { detachAll, sendRaw } from "./cdp.js";
import { abort, onChain } from "./dispatch.js";
import { stopDownloads } from "./downloads.js";
import { stopHandovers } from "./handover.js";
import { releaseAll } from "./input.js";
import { stopPrompts } from "./prompt_router.js";
import { stopRecordings } from "./recording.js";
import type { StopMessage } from "./store.js";
import { STOP_COMMAND, clearStopped, isStopped, setPageScripts, setShortcut, setStopped, shortcutOf } from "./store.js";

const STOP_TITLE = "Stop agent";
const RESUME_TITLE = "Resume agent";
// A release can get no reply while a dialog is open (spec 17.3, I2), so the detach
// waits for the releases this long at most.
export const RELEASE_LIMIT_MS = 500;

// One chain, so that the menu of a worker start and the steps of Stop and Resume keep
// their order.
const chains = new Map<string, Promise<unknown>>();

function inOrder<T>(step: () => Promise<T>): Promise<T> {
  return onChain(chains, "stop", step);
}

async function setTitle(title: string): Promise<void> {
  try {
    await chrome.contextMenus.update(STOP_COMMAND, { title });
  } catch (thrown) {
    console.error(thrown);
  }
}

function settled(sends: Promise<void>[], limitMs: number): Promise<void> {
  if (sends.length === 0) return Promise.resolve();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const limit = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, limitMs);
  });
  return Promise.race([Promise.allSettled(sends), limit]).then(() => clearTimeout(timer));
}

// Spec 17.3, Stop, item 2, and 17.4, Stop, exit, and several prompts, item 1. The key goes
// first, so a request either is open at the abort or reads the key. The release goes out
// before any answer, and the detach waits for it. A failed write still stops what runs
// now. The end of the prompts and of the handovers runs on the chain of the prompts, so a
// slow prompt step cannot hold this chain. A handover ends with no event, and its tab stays
// open (spec 17.4, Hand over and CAPTCHA, item 5; UC44). The answer `stopped` of each
// download prompt cancels its item, and stopDownloads then ends a held download whose prompt
// is gone, so no held download is left (D15). Each recording ends with no file after the abort,
// so a capture that ends later writes nothing (spec 17.5, record_gif, item 5). Page scripts go off
// (D38), so the next eval_js after Resume gets script_off (#406). The store chain keeps its order,
// so the write of false comes before the clearStopped of a later Resume.
async function stopStep(): Promise<void> {
  await setStopped(Date.now()).catch(console.error);
  const released = releaseAll(sendRaw);
  abort("stopped");
  stopPrompts().catch(console.error);
  stopDownloads().catch(console.error);
  stopHandovers().catch(console.error);
  stopRecordings().catch(console.error);
  setPageScripts(false).catch(console.error);
  await settled(released, RELEASE_LIMIT_MS);
  await detachAll("stop");
  await setTitle(RESUME_TITLE);
}

// Spec 17.3, Stop, item 4: the next call attaches again.
async function resumeStep(): Promise<void> {
  await clearStopped();
  await setTitle(STOP_TITLE);
}

export function stop(): Promise<void> {
  return inOrder(stopStep);
}

export function resume(): Promise<void> {
  return inOrder(resumeStep);
}

// The menu item stops a running agent and resumes a stopped one (D24).
export function toggle(): Promise<void> {
  return inOrder(async () => ((await isStopped()) ? resumeStep() : stopStep()));
}

// Chrome keeps the items of an extension across a worker stop, so the old item goes
// first (spec 17.3, Stop, item 1). The title follows the stored state.
async function makeMenu(): Promise<void> {
  await chrome.contextMenus.removeAll();
  const title = (await isStopped()) ? RESUME_TITLE : STOP_TITLE;
  await new Promise<void>((resolve, reject) => {
    chrome.contextMenus.create({ id: STOP_COMMAND, title, contexts: ["action"] }, () => {
      const error = chrome.runtime.lastError;
      if (error === undefined) resolve();
      else reject(new Error(error.message));
    });
  });
}

// UC40: the panel warns when the shortcut has no key (spec 17.3, Stop, item 7).
async function storeShortcut(): Promise<void> {
  await setShortcut(shortcutOf(await chrome.commands.getAll()));
}

// At each worker start.
export function startKillSwitch(): void {
  inOrder(makeMenu).catch(console.error);
  storeShortcut().catch(console.error);
}

export function handleMenuClick(info: chrome.contextMenus.OnClickData): void {
  if (info.menuItemId === STOP_COMMAND) toggle().catch(console.error);
}

// The shortcut only stops (D24).
export function handleCommand(command: string): void {
  if (command === STOP_COMMAND) stop().catch(console.error);
}

function isStopMessage(message: unknown): message is StopMessage {
  const { type } = (message ?? {}) as Partial<StopMessage>;
  return type === "stop_agent" || type === "resume_agent";
}

// The Stop and Resume buttons of the side panel.
export function handleStopMessage(message: unknown): void {
  if (!isStopMessage(message)) return;
  (message.type === "stop_agent" ? stop() : resume()).catch(console.error);
}
