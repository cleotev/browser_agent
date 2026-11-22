// The dialog state of each tab, outside the per-tab chain (spec 17.3, Dialogs). The
// event router sets and clears it, dispatch reads it before the chain, and a handler
// races its commands against the signal. A leaf module, so that dispatch and cdp can
// both import it.

import type { FailureDialog } from "./proto.js";

type DialogListener = (tabId: number, client: string, dialog: FailureDialog) => void;
type MarkListener = (tabId: number, marked: boolean) => void;

const open = new Map<number, FailureDialog>();
// A dialog that Chrome does not report (spec 17.3, Dialogs, items 7 and 9, the I2
// record): the dialog that was open at a detach, or null for one that kept the
// Page.enable of an attach from answering. A request on the tab returns dialog_open
// until the reply of a Page.enable shows that it is gone. A listener hears each mark
// that comes and goes, so that the side panel can name the tab (#223).
const marks = new Map<number, FailureDialog | null>();
// The input reply that was out when a dialog opened (spec 17.3, Dialogs, item 5).
// act dialog waits for it after the answer.
const replies = new Map<number, Promise<unknown>>();
const listeners = new Set<DialogListener>();
const markListeners = new Set<MarkListener>();

export function dialogOf(tabId: number): FailureDialog | null {
  return open.get(tabId) ?? null;
}

export function dialogMark(tabId: number): FailureDialog | null {
  return marks.get(tabId) ?? null;
}

export function isMarked(tabId: number): boolean {
  return marks.has(tabId);
}

function tellMark(tabId: number, marked: boolean): void {
  for (const listener of [...markListeners]) {
    try {
      listener(tabId, marked);
    } catch (thrown) {
      console.error(thrown);
    }
  }
}

// A new mark tells the listeners. A change of the dialog of a mark tells nothing.
function setMark(tabId: number, dialog: FailureDialog | null): void {
  const added = !marks.has(tabId);
  marks.set(tabId, dialog);
  if (added) tellMark(tabId, true);
}

// A Page.enable with no reply in time: a mark of a detach keeps its dialog.
export function markDialog(tabId: number): void {
  if (!marks.has(tabId)) setMark(tabId, null);
}

// `client` is the owner of the link that reported the dialog, so that a listener
// shows the page strings only to that client.
export function dialogOpened(tabId: number, client: string, dialog: FailureDialog): void {
  open.set(tabId, dialog);
  for (const listener of [...listeners]) {
    try {
      listener(tabId, client, dialog);
    } catch (thrown) {
      console.error(thrown);
    }
  }
}

export function dialogClosed(tabId: number): void {
  open.delete(tabId);
  replies.delete(tabId);
}

// A detach: the state clears, and an open dialog leaves its mark.
export function resetDialog(tabId: number): void {
  replies.delete(tabId);
  const dialog = open.get(tabId);
  if (dialog === undefined) return;
  open.delete(tabId);
  setMark(tabId, dialog);
}

// A failure of the kept reply belongs to the act that sent it, which has its answer.
export function keepReply(tabId: number, reply: Promise<unknown>): void {
  reply.catch(() => {});
  replies.set(tabId, reply);
}

export function takeReply(tabId: number): Promise<unknown> | undefined {
  const reply = replies.get(tabId);
  replies.delete(tabId);
  return reply;
}

// A closed tab keeps nothing, and a Page.enable reply shows that the dialog is gone.
// Each Page.enable reply comes here, so only a mark that goes tells the listeners.
export function dropDialogMark(tabId: number): void {
  if (marks.delete(tabId)) tellMark(tabId, false);
}

export function onDialogOpen(listener: DialogListener): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function onMarkChange(listener: MarkListener): () => void {
  markListeners.add(listener);
  return () => markListeners.delete(listener);
}

export type Raced<T> = { value: T } | { dialog: FailureDialog };

// The first of `work` and a dialog of the tab: one that is open now, or the next. The
// listener goes when either settles, so a long session keeps no listener for each
// command.
export function raceDialog<T>(tabId: number, work: Promise<T>): Promise<Raced<T>> {
  return new Promise((resolve, reject) => {
    const shown = open.get(tabId);
    if (shown !== undefined) {
      work.catch(() => {}); // The race is over, so a failure of the work has no one to hear it.
      resolve({ dialog: shown });
      return;
    }
    const off = onDialogOpen((openedOn, _client, dialog) => {
      if (openedOn !== tabId) return;
      off();
      resolve({ dialog });
    });
    work.then(
      (value) => {
        off();
        resolve({ value });
      },
      (thrown: unknown) => {
        off();
        reject(thrown);
      },
    );
  });
}
