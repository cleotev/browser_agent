// The dialog state of each tab, outside the per-tab chain (spec 17.3, Dialogs). The
// event router sets and clears it, dispatch reads it before the chain, and a handler
// races its commands against the signal. A leaf module, so that dispatch and cdp can
// both import it.

import type { FailureDialog } from "./proto.js";

export type DialogListener = (tabId: number, client: string, dialog: FailureDialog) => void;

const open = new Map<number, FailureDialog>();
// A dialog that was open at a detach (spec 17.3, Dialogs, item 7). #135 decides
// from the I2 record whether a request then returns dialog_open.
const marks = new Map<number, FailureDialog>();
const listeners = new Set<DialogListener>();

export function dialogOf(tabId: number): FailureDialog | null {
  return open.get(tabId) ?? null;
}

export function dialogMark(tabId: number): FailureDialog | null {
  return marks.get(tabId) ?? null;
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
}

// A detach: the state clears, and an open dialog leaves its mark.
export function resetDialog(tabId: number): void {
  const dialog = open.get(tabId);
  if (dialog === undefined) return;
  open.delete(tabId);
  marks.set(tabId, dialog);
}

// A closed tab keeps nothing.
export function dropDialogMark(tabId: number): void {
  marks.delete(tabId);
}

export function onDialogOpen(listener: DialogListener): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export type Raced<T> = { value: T } | { dialog: FailureDialog };

// The first of `work` and the next dialog of the tab. The listener goes when either
// settles, so a long session keeps no listener for each command.
export function raceDialog<T>(tabId: number, work: Promise<T>): Promise<Raced<T>> {
  return new Promise((resolve, reject) => {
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
