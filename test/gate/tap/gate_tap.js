// A test-only seam of gate G3 (issue 67). test/acceptance/m1_lifecycle.sh copies this
// file into the scratch copy of the extension and imports it first in dist/worker.js.
// The extension folder of the repository never holds it, so a release does not either.
//
// It only records. Each read gives the caller the value or the rejection of Chrome,
// and each listener only posts. A post is one GET with its fields in the path, and the
// page server logs the path of each request, also of a 404. So the log of the run holds
// what the worker read, as lines of the form
//   /gate-tap/<kind>/seq=<n>/ms=<Date.now>/<field>=<value>...
//
// Kinds:
//   start        The worker loaded this file.
//   wrap_failed  A call could not be wrapped: name. Its lines cannot come.
//   tabs_get     A read by product code: tab, window, group, or gone=1.
//   sample       A read by this file while a tab moves: tab, window, group, or gone=1.
//   updated      tabs.onUpdated with a group change: tab, group.
//   detach       debugger.onDetach: tab, reason.
//   removed      tabs.onRemoved: tab.
//   windows      A window list: n, the number of normal windows.
//   snap         One tab of that window list: tab, window, group, split.
//   badge        A change of the badge: text, or none for an empty badge.

const TAP = "http://127.0.0.1:8765/gate-tap/";
const SETTLE_MS = 200;
const SAMPLE_GAP_MS = 100;
const SAMPLE_FOR_MS = 12000;

let seq = 0;

function post(kind, fields = {}) {
  const parts = [kind, `seq=${++seq}`, `ms=${Date.now()}`];
  for (const [key, value] of Object.entries(fields)) {
    parts.push(`${key}=${encodeURIComponent(String(value))}`);
  }
  fetch(TAP + parts.join("/"), { mode: "no-cors", cache: "no-store", credentials: "omit" }).catch(
    () => {},
  );
}

const realGet = chrome.tabs.get.bind(chrome.tabs);

function place(tab) {
  return { tab: tab.id, window: tab.windowId, group: tab.groupId };
}

function recorded(tabId) {
  return realGet(tabId).then(
    (tab) => {
      post("tabs_get", place(tab));
      return tab;
    },
    (thrown) => {
      post("tabs_get", { tab: tabId, gone: 1 });
      throw thrown;
    },
  );
}

// A form other than the one the product uses goes to Chrome as it is.
function wrappedGet(...args) {
  return args.length === 1 ? recorded(args[0]) : realGet(...args);
}

function wrap(owner, name, wrapped) {
  try {
    owner[name] = wrapped;
    if (owner[name] === wrapped) return;
    Object.defineProperty(owner, name, { value: wrapped, configurable: true });
    if (owner[name] === wrapped) return;
  } catch {
    // The line below reports it.
  }
  post("wrap_failed", { name });
}

// One sampler for each tab. It posts a change only, so a long hold gives few lines. A
// new event on the tab gives it a new end.
const samplers = new Map();

function sample(tabId) {
  const open = samplers.get(tabId);
  if (open !== undefined) {
    open.end = Date.now() + SAMPLE_FOR_MS;
    return;
  }
  const state = { end: Date.now() + SAMPLE_FOR_MS, last: "" };
  samplers.set(tabId, state);
  const stop = (timer) => {
    clearInterval(timer);
    samplers.delete(tabId);
  };
  const timer = setInterval(() => {
    if (Date.now() > state.end) {
      stop(timer);
      return;
    }
    realGet(tabId).then(
      (tab) => {
        const now = `${tab.windowId} ${tab.groupId}`;
        if (now === state.last) return;
        state.last = now;
        post("sample", place(tab));
      },
      () => {
        post("sample", { tab: tabId, gone: 1 });
        stop(timer);
      },
    );
  }, SAMPLE_GAP_MS);
}

let windowsTimer = null;

// A snap posts on a change only, so the last one of a tab is still its place.
const snaps = new Map();

async function postWindows() {
  const windows = await chrome.windows.getAll({ populate: true, windowTypes: ["normal"] });
  post("windows", { n: windows.length });
  for (const { tabs = [] } of windows) {
    for (const tab of tabs) {
      const fields = { ...place(tab), split: tab.splitViewId ?? "none" };
      const now = JSON.stringify(fields);
      if (snaps.get(tab.id) === now) continue;
      snaps.set(tab.id, now);
      post("snap", fields);
    }
  }
}

function windowsSoon() {
  if (windowsTimer !== null) clearTimeout(windowsTimer);
  windowsTimer = setTimeout(() => {
    windowsTimer = null;
    postWindows().catch(() => post("windows", { n: "failed" }));
  }, SETTLE_MS);
}

let lastBadge = null;

async function postBadge() {
  const text = await chrome.action.getBadgeText({});
  if (text === lastBadge) return;
  lastBadge = text;
  post("badge", { text: text === "" ? "none" : text });
}

const realSetBadge = chrome.action.setBadgeText.bind(chrome.action);

// The caller gets the promise of Chrome itself, and the read comes after the paint.
function recordedBadge(...args) {
  const done = realSetBadge(...args);
  done.then(postBadge).catch(() => {});
  return done;
}

post("start");
wrap(chrome.tabs, "get", wrappedGet);
wrap(chrome.action, "setBadgeText", recordedBadge);

chrome.debugger.onDetach.addListener(({ tabId }, reason) => {
  post("detach", { tab: tabId ?? "none", reason });
});
chrome.tabs.onRemoved.addListener((tabId) => {
  post("removed", { tab: tabId });
  windowsSoon();
});
chrome.tabs.onUpdated.addListener((tabId, changeInfo) => {
  if (changeInfo.groupId === undefined) return;
  post("updated", { tab: tabId, group: changeInfo.groupId });
  sample(tabId);
  windowsSoon();
});
chrome.tabs.onCreated.addListener(windowsSoon);
for (const event of [chrome.tabs.onAttached, chrome.tabs.onDetached]) {
  event.addListener((tabId) => {
    sample(tabId);
    windowsSoon();
  });
}
for (const event of [chrome.windows.onCreated, chrome.windows.onRemoved]) {
  event.addListener(windowsSoon);
}
