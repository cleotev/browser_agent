// The row "Dialog open" of the side panel (spec 17.3, Dialogs, item 7, #223). Chrome 158
// shows the dialog of a tab in the back only when the tab comes to the front, so the
// panel names the tab. The title is page text, so only the panel shows it, as text, and
// a fix never holds it. Only the worker loads this module.

import { isMarked } from "./dialog.js";
import { dropDialogTab, setDialogTab } from "./store.js";

// A drop goes on the store chain at once. A title goes only when the tab still has its
// mark after the read, so a mark that goes during the read leaves no row.
export function showMarkRow(tabId: number, marked: boolean): void {
  if (!marked) {
    dropDialogTab(tabId).catch(console.error);
    return;
  }
  chrome.tabs
    .get(tabId)
    .then(
      (tab) => (isMarked(tabId) ? setDialogTab(tabId, tab.title ?? "") : undefined),
      () => undefined, // A gone tab, as in tabAlive (cdp.ts): its close drops the mark.
    )
    .catch(console.error);
}
