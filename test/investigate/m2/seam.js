// A test-only seam of the M2.1 investigation (#123), item I11. test/investigate/m2/run.sh
// copies this file into the test copy of the extension and imports it first in
// dist/worker.js. The extension folder of the repository never holds it, so a release
// does not either.
//
// It makes the menu item of the toolbar button that the Stop work (#138) will own (spec
// 17.3, Stop, item 1), so that I11 can open the menu and press the item. The snippet of
// I11 listens for the click. A worker start makes the item again, so the old one goes
// first, and an error of either call is read so that Chrome logs nothing.

chrome.contextMenus.removeAll(() => {
  void chrome.runtime.lastError;
  chrome.contextMenus.create({ id: "stop-agent", title: "Stop agent", contexts: ["action"] }, () => {
    void chrome.runtime.lastError;
  });
});
