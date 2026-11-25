// The system notification of a handover (spec 17.4, Hand over and CAPTCHA, item 11; D59,
// D65; plan 6.2, V): one for each handover, when its alert first shows in the prompt
// window. A click on it does nothing in M2.2. Its id names the tab, so Done, a teardown,
// and a replaced tab find it (R17). Chrome gives the ids only, through getAll (R3).

import type { Handover } from "./store.js";
import { UNKNOWN_CLIENT, getClients } from "./store.js";

const NOTE_PREFIX = "lba-handover-";
const NOTE_TITLE = "LBA needs you";
const ICON = "icon128.png"; // 128 by 128, beside manifest.json.

function noteId(tabId: number): string {
  return `${NOTE_PREFIX}${tabId}`;
}

// The first sentence pair of S1, or the first sentence of S2 (plan 6.2, V).
function noteMessage(handover: Handover, clientName: string): string {
  return handover.kind === "captcha"
    ? `A CAPTCHA appeared on ${handover.host}. Solve it in the tab, then click Done.`
    : `${clientName} asks you to do a step on ${handover.host}.`;
}

// A failed create is only logged: the alert still shows, and the badge shows `!`.
export async function notifyHandover(tabId: number, handover: Handover): Promise<void> {
  const name = (await getClients())[handover.client]?.client_name ?? UNKNOWN_CLIENT;
  try {
    await chrome.notifications.create(noteId(tabId), {
      type: "basic",
      iconUrl: chrome.runtime.getURL(ICON),
      title: NOTE_TITLE,
      message: noteMessage(handover, name),
    });
  } catch (thrown) {
    console.error(thrown);
  }
}

// It gives true when Chrome held the notification.
export async function clearHandoverNote(tabId: number): Promise<boolean> {
  try {
    return await chrome.notifications.clear(noteId(tabId));
  } catch (thrown) {
    console.error(thrown);
    return false;
  }
}

// A worker start and a port loss (A22, A26, A31): each handover notification goes, also
// one of a worker that stopped, because Chrome keeps it. A failure is only logged.
export async function clearAllHandoverNotes(): Promise<void> {
  try {
    const ids = Object.keys(await chrome.notifications.getAll()).filter((id) => id.startsWith(NOTE_PREFIX));
    await Promise.all(ids.map((id) => chrome.notifications.clear(id)));
  } catch (thrown) {
    console.error(thrown);
  }
}

// A replaced tab (R17): the notification of the old id shows again under the new id, so
// Done on the new tab clears it. With none for the old id, nothing shows.
export async function moveHandoverNote(from: number, to: number, handover: Handover): Promise<void> {
  if (await clearHandoverNote(from)) await notifyHandover(to, handover);
}
