// The boot file of the M2.2 investigation kit (#244). run.sh copies it into the test copy
// of the extension as dist/inv22_boot.js and imports it first in dist/worker.js, before
// the gate tap and the rows file, so it loads in the worker of each scratch Chrome of the
// run. test/investigate/m22/README.md, "The boot file", has the rest.
//
// It sets globalThis.inv22: the helpers that the start snippets and the debug snippets
// share, the event logs, the shell help, and the row registry. In a normal start
// (scratch start) it reads inv22/plan.json from the page server and runs the part of the
// row that the plan names, then posts the result in chunks. In a debug Chrome the plan
// has the kind "debug", and the boot runs nothing: the prelude and the snippet come
// through scratch debug.
//
// The extension folder of the repository never holds this file, so a release does not
// either.

// run.sh rewrites the line below in its copy, to the port of its page server. It finds
// the line by its start, so keep the line whole and keep only one such line.
const BASE = "http://127.0.0.1:8765";
const LOAD_MS = 20000;
// A base64 chunk of n characters is at most 2 + 3n bytes as a form body, since "+", "/",
// and "=" each take three, and the server keeps a form of 4096 bytes at most.
const CHUNK = 1360;
const BUTTONS = { none: 0, left: 1, right: 2, middle: 4 };
const ALT = 1;
const CONTROL = 2;
const META = 4;
const SHIFT = 8;

// WORKER names this worker, so a part can tell a new worker from the one of an earlier part.
const WORKER = Math.random().toString(36).slice(2, 10);

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
const errorText = (thrown) => String(thrown?.message ?? thrown);
const yesNo = (flag) => (flag ? "yes" : "no");
const page = (path, query = "") => `${BASE}/${path}${query}`;
const originOf = (url) => {
  try {
    return new URL(url).origin;
  } catch {
    return "";
  }
};
const hostOf = (url) => {
  try {
    return new URL(url).host;
  } catch {
    return String(url);
  }
};

// The gate tap wraps chrome.tabs.get and posts a line for each call. The boot loads first,
// so it keeps the call of Chrome, and a wait of a snippet adds no tap line.
const tabGet = chrome.tabs.get.bind(chrome.tabs);

const top = (tabId) => ({ tabId });
const child = (tabId, sessionId) => ({ tabId, sessionId });
const send = (target, method, params = {}) => chrome.debugger.sendCommand(target, method, params);
const attach = (tabId) => chrome.debugger.attach({ tabId }, "1.3");
const detach = async (tabId) => {
  try {
    await chrome.debugger.detach({ tabId });
  } catch {
    // It ended first.
  }
};

// The logs of the worker, in order, each entry with t, the Date.now() of its arrival. A
// check reads from a mark, so an old entry never counts.
const events = []; // CDP events of each session.
const detaches = [];
const created = [];
const updated = [];
const nav = []; // webNavigation events.
const downloads = []; // downloads.onCreated and onChanged.
const pageReports = []; // runtime messages of inv22_buttons.html.

chrome.debugger.onEvent.addListener((source, method, params) => {
  events.push({ tab: source.tabId, session: source.sessionId ?? "", method, params: params ?? {}, t: Date.now() });
});
chrome.debugger.onDetach.addListener((source, reason) => {
  detaches.push({ tab: source.tabId, reason, t: Date.now() });
});
chrome.tabs.onCreated.addListener((tab) => created.push({ ...tab, t: Date.now() }));
chrome.tabs.onUpdated.addListener((tabId, info, tab) => {
  updated.push({ tab: tabId, info, url: tab.url ?? "", title: tab.title ?? "", status: tab.status ?? "", t: Date.now() });
});
for (const name of ["onBeforeNavigate", "onCommitted", "onCompleted", "onErrorOccurred", "onCreatedNavigationTarget"]) {
  chrome.webNavigation[name].addListener((details) => nav.push({ ev: name, ...details, t: Date.now() }));
}
if (chrome.downloads !== undefined) {
  chrome.downloads.onCreated.addListener((item) => downloads.push({ ev: "created", id: item.id, item, t: Date.now() }));
  chrome.downloads.onChanged.addListener((delta) => downloads.push({ ev: "changed", id: delta.id, delta, t: Date.now() }));
}
chrome.runtime.onMessage.addListener((message) => {
  if (message !== null && typeof message === "object" && message.inv22 === "buttons") {
    pageReports.push({ ...message, t: Date.now() });
  }
});
// The product wakes on onStartup too. This one keeps the boot in each normal start if
// the product drops its listener.
chrome.runtime.onStartup.addListener(() => {});

const poll = async (list, pred, ms, from = 0) => {
  for (const end = Date.now() + ms; ; await sleep(50)) {
    const hit = list.slice(from).find(pred);
    if (hit !== undefined) return hit;
    if (Date.now() > end) return null;
  }
};
const waitEvent = (pred, ms, from = 0) => poll(events, pred, ms, from);
const since = (list, from, pred = () => true) => list.slice(from).filter(pred);

// track keeps a promise that may never settle, so a check can look at it later.
const track = (promise) => {
  const t0 = Date.now();
  const state = { done: false, ok: false, ms: null, value: undefined, error: "", t: null };
  state.wait = Promise.resolve(promise).then(
    (value) => Object.assign(state, { done: true, ok: true, ms: Date.now() - t0, value, t: Date.now() }),
    (thrown) => Object.assign(state, { done: true, ok: false, ms: Date.now() - t0, error: errorText(thrown), t: Date.now() }),
  );
  return state;
};
const within = async (state, ms) => {
  await Promise.race([state.wait, sleep(ms)]);
  return state.done;
};
const timed = async (promise, ms) => {
  const state = track(promise);
  await within(state, ms);
  return state;
};
const brief = (state) => (!state.done ? "pending" : state.ok ? `ok ${state.ms}ms` : `error ${state.error}`);

// Windows and tabs.
const waitLoaded = async (tabId, ms = LOAD_MS) => {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(100)) {
    const tab = await tabGet(tabId);
    if (tab.status === "complete" && !tab.pendingUrl) return tab;
  }
  throw new Error(`no complete for tab ${tabId} in ${ms} ms`);
};
const openWindow = async (url, options = {}) => {
  const win = await chrome.windows.create({
    url, focused: true, type: "normal", left: 40, top: 40, width: 1000, height: 760, ...options,
  });
  const tabId = win.tabs[0].id;
  await waitLoaded(tabId);
  return { windowId: win.id, tabId };
};
const openTab = async (url, { active = true, windowId, wait = true } = {}) => {
  const { id } = await chrome.tabs.create({ url, active, windowId });
  if (wait) await waitLoaded(id);
  return id;
};
const closeWindow = async (windowId) => {
  await timed(chrome.windows.remove(windowId).catch(() => {}), 5000);
};
const closeTab = async (tabId) => {
  await timed(detach(tabId), 5000);
  await timed(chrome.tabs.remove(tabId).catch(() => {}), 5000);
};
const tabState = async (tabId) => {
  try {
    const tab = await tabGet(tabId);
    return { open: true, status: tab.status ?? "", url: tab.url ?? "", title: tab.title ?? "", pending: tab.pendingUrl ?? "" };
  } catch (thrown) {
    return { open: false, error: errorText(thrown) };
  }
};

// The page side. Runtime.evaluate needs no Runtime.enable.
const evalIn = async (target, expression, { gesture = false } = {}) => {
  const reply = await send(target, "Runtime.evaluate", {
    expression, awaitPromise: true, returnByValue: true, userGesture: gesture,
  });
  if (reply.exceptionDetails) {
    throw new Error(reply.exceptionDetails.exception?.description ?? reply.exceptionDetails.text);
  }
  return reply.result.value;
};
const center = (target, selector) => evalIn(target, `(() => {
  const el = document.querySelector(${JSON.stringify(selector)});
  if (el === null) throw new Error("no element " + ${JSON.stringify(selector)});
  el.scrollIntoView({ block: "center" });
  const r = el.getBoundingClientRect();
  return { x: r.left + r.width / 2, y: r.top + r.height / 2, w: r.width, h: r.height };
})()`);

// Input. A CDP click is the click of act. t0 is the start of the click, the time of the
// act for the fallback signal of D37: a download can start before the reply of the
// release comes, and t is the time of that reply.
const mouse = (target, type, x, y, extra = {}) => send(target, "Input.dispatchMouseEvent", { type, x, y, ...extra });
const click = async (target, x, y, { button = "left", count = 1, limit = 5000 } = {}) => {
  const t0 = Date.now();
  const move = await timed(mouse(target, "mouseMoved", x, y, { button: "none", buttons: 0 }), limit);
  const press = await timed(mouse(target, "mousePressed", x, y, { button, buttons: BUTTONS[button], clickCount: count }), limit);
  const release = await timed(mouse(target, "mouseReleased", x, y, { button, buttons: 0, clickCount: count }), limit);
  return { move, press, release, t0, t: Date.now() };
};
const clickSel = async (target, selector, options) => {
  const at = await center(target, selector);
  return click(target, at.x, at.y, options);
};
const keyOf = (ch) => {
  if (ch === " ") return { key: " ", code: "Space", vk: 32, text: " ", shift: false };
  if (ch === "\r" || ch === "\n") return { key: "Enter", code: "Enter", vk: 13, text: "\r", shift: false };
  if (ch === "-") return { key: "-", code: "Minus", vk: 189, text: "-", shift: false };
  if (/^[a-z]$/.test(ch)) return { key: ch, code: `Key${ch.toUpperCase()}`, vk: ch.toUpperCase().charCodeAt(0), text: ch, shift: false };
  if (/^[A-Z]$/.test(ch)) return { key: ch, code: `Key${ch}`, vk: ch.charCodeAt(0), text: ch, shift: true };
  if (/^[0-9]$/.test(ch)) return { key: ch, code: `Digit${ch}`, vk: ch.charCodeAt(0), text: ch, shift: false };
  return { key: ch, code: "", vk: 0, text: ch, shift: false };
};
// A key with Meta or Control has no text (spec 17.3, Type and key, item 5).
const keyPress = async (target, k, { modifiers = 0, limit = 5000 } = {}) => {
  const mods = modifiers | (k.shift ? SHIFT : 0);
  const down = { type: "keyDown", key: k.key, code: k.code, windowsVirtualKeyCode: k.vk, modifiers: mods };
  if (k.text !== undefined && (mods & (META | CONTROL)) === 0) {
    down.text = k.text;
    down.unmodifiedText = k.text;
  }
  const d = await timed(send(target, "Input.dispatchKeyEvent", down), limit);
  const u = await timed(send(target, "Input.dispatchKeyEvent", {
    type: "keyUp", key: k.key, code: k.code, windowsVirtualKeyCode: k.vk, modifiers: mods,
  }), limit);
  return { d, u };
};
const typeText = async (target, text, options) => {
  const replies = [];
  for (const ch of text) replies.push(await keyPress(target, keyOf(ch), options));
  return replies;
};

// The AX tree, as the product reads it.
const axNodes = async (target) => (await send(target, "Accessibility.getFullAXTree")).nodes;
const axFind = (nodes, role, name) => nodes.find((n) => !n.ignored && n.role?.value === role && n.name?.value === name);
const axId = async (target, role, name) => {
  const node = axFind(await axNodes(target), role, name);
  if (node === undefined || node.backendDOMNodeId === undefined) throw new Error(`no ${role} "${name}" in the AX tree`);
  return node.backendDOMNodeId;
};
const axValue = (node) => {
  const value = node?.value?.value;
  return value === undefined ? "none" : String(value);
};

// Downloads. A decline is cancel, then removeFile and erase if the item is complete. An
// interrupted item can keep its partial file for a resume, so it gets the cancel too.
const dlSearch = async (id) => (await chrome.downloads.search({ id }))[0] ?? null;
const dlBrief = (item) => (item === null
  ? "gone"
  : `state:${item.state},paused:${item.paused},bytes:${item.bytesReceived}/${item.totalBytes},error:${item.error ?? "none"}`);
const dlDecline = async (id) => {
  const steps = [];
  const item = await dlSearch(id);
  if (item === null) return "gone";
  if (item.state !== "complete") steps.push(`cancel:${brief(await timed(chrome.downloads.cancel(id), 5000))}`);
  const after = await dlSearch(id);
  if (after !== null && after.state === "complete" && after.exists) {
    steps.push(`removeFile:${brief(await timed(chrome.downloads.removeFile(id), 5000))}`);
  }
  steps.push(`erase:${brief(await timed(chrome.downloads.erase({ id }), 5000))}`);
  return steps.join("/");
};
// dlCleanAll declines each item that the profile holds, so no file of the run stays in
// the folder.
const dlCleanAll = async () => {
  if (chrome.downloads === undefined) return [];
  const steps = [];
  for (const found of await chrome.downloads.search({})) steps.push(`${found.id}:${await dlDecline(found.id)}`);
  return steps;
};

// The shell help: one request in the server log, and one answer file. The id is the run
// of the plan, so an answer of an earlier run never counts.
let asked = 0;
const ask = async (action, arg = "", ms = 60000) => {
  const id = inv22.plan?.run ?? "none";
  const n = ++asked;
  const query = `page=inv22&ev=want&id=${encodeURIComponent(id)}&n=${n}&v=${encodeURIComponent(action)}&a=${encodeURIComponent(arg)}`;
  try {
    await fetch(`${BASE}/204?${query}`, { cache: "no-store" });
  } catch {
    // The poll below ends at its limit.
  }
  for (const end = Date.now() + ms; Date.now() < end; await sleep(250)) {
    try {
      const reply = await fetch(`${BASE}/inv22/${id}-${n}.json`, { cache: "no-store" });
      if (reply.ok) return { ...(await reply.json()), t_answer: Date.now() };
    } catch {
      // Try again.
    }
  }
  return { rc: "none", why: `no answer to ${action} in ${ms} ms` };
};
const answer = (reply, key) => reply[key] ?? `not measured: ${reply.why ?? `rc ${reply.rc}`}`;

// listing reads the Downloads folder of the scratch home through the shell help.
const listing = async () => {
  const reply = await ask("downloads-list");
  let files = [];
  try {
    files = JSON.parse(reply.files ?? "[]");
  } catch {
    files = [];
  }
  return { rc: reply.rc, dir: reply.dir ?? "unknown", files, t: Date.now() };
};
const listText = (list) => (list.files.length === 0 ? "empty" : list.files.map((f) => `${f.name}:${f.size}`).join("+"));

const item = async (limitMs, fn) => {
  const log = [];
  let timer;
  const deadline = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(`the snippet passed ${limitMs} ms`)), limitMs);
  });
  try {
    return await Promise.race([fn(log), deadline]);
  } catch (thrown) {
    return { ok: false, error: errorText(thrown), log };
  } finally {
    clearTimeout(timer);
  }
};
const done = (id, record, fails, detail = {}) => ({ ok: true, records: { [id]: record }, fails: { [id]: fails }, detail });

// The start runner. Each start fence of the README registers the parts of its row.
const rows = new Map();
const row = (id, parts) => {
  rows.set(id, parts);
};
// part gives a debug snippet the part of a start fence, so a row that runs in both kinds
// of Chrome has one copy of its code. The rows file loads in a debug Chrome too.
const part = (id, name) => {
  const fn = rows.get(id)?.[name];
  if (fn === undefined) throw new Error(`no part ${name} of row ${id} in inv22_rows.js`);
  return fn;
};

const get = async (path) => {
  for (let i = 0; i < 3; i++) {
    try {
      await fetch(`${BASE}${path}`, { cache: "no-store" });
      return true;
    } catch {
      await sleep(200);
    }
  }
  return false;
};

// report posts the result as base64 chunks, each a form post of at most 4096 bytes, so
// the server log keeps it in form.d. The done line comes after the last chunk.
const report = async (run, result) => {
  let text;
  try {
    text = JSON.stringify(result);
  } catch (thrown) {
    text = JSON.stringify({ ok: false, error: `no JSON for the result: ${errorText(thrown)}` });
  }
  const bytes = new TextEncoder().encode(text);
  let binary = "";
  for (let i = 0; i < bytes.length; i += 4096) binary += String.fromCharCode(...bytes.subarray(i, i + 4096));
  const b64 = btoa(binary);
  const n = Math.max(1, Math.ceil(b64.length / CHUNK));
  for (let i = 0; i < n; i++) {
    const body = new URLSearchParams({ d: b64.slice(i * CHUNK, (i + 1) * CHUNK) });
    for (let tries = 0; tries < 3; tries++) {
      try {
        await fetch(`${BASE}/204?page=inv22&ev=chunk&run=${encodeURIComponent(run)}&i=${i}`, { method: "POST", body, cache: "no-store" });
        break;
      } catch {
        await sleep(200);
      }
    }
  }
  await get(`/204?page=inv22&ev=done&run=${encodeURIComponent(run)}&n=${n}`);
};

// An extension API call every 5 s keeps the worker alive through a long wait.
const keepAlive = () => {
  const timer = setInterval(() => {
    chrome.runtime.getPlatformInfo().catch(() => {});
  }, 5000);
  return () => clearInterval(timer);
};

const readPlan = async () => {
  for (let i = 0; i < 20; i++) {
    try {
      const reply = await fetch(`${BASE}/inv22/plan.json`, { cache: "no-store" });
      if (reply.ok) return await reply.json();
    } catch {
      // The server can be slow at the first start.
    }
    await sleep(500);
  }
  return null;
};

// boot runs the part of a start plan one time for each run id: a worker that wakes again
// in the same Chrome finds the id in storage.session, and a second boot of the same worker
// finds it in started, so neither runs it again. A part can return a function next with
// its result: it runs after the report, for an act that can end the worker, such as the
// close of the last window of J8.
const started = new Set();
const boot = async () => {
  const plan = await readPlan();
  if (plan === null) return;
  inv22.plan = plan;
  if (plan.kind !== "start" || typeof plan.run !== "string" || started.has(plan.run)) return;
  started.add(plan.run);
  const key = "inv22_ran";
  const seen = await chrome.storage.session.get(key);
  if (seen[key] === plan.run) return;
  await chrome.storage.session.set({ [key]: plan.run });
  await get(`/204?page=inv22&ev=begin&run=${encodeURIComponent(plan.run)}&worker=${WORKER}`);
  const parts = rows.get(plan.row);
  const fn = parts === undefined ? undefined : parts[plan.part];
  const stop = keepAlive();
  let result;
  try {
    result = fn === undefined
      ? { ok: false, error: `no part ${plan.part} of row ${plan.row} in inv22_rows.js` }
      : await item(plan.limit_ms ?? 120000, (log) => fn(plan, log));
  } finally {
    stop();
  }
  await report(plan.run, result);
  if (typeof result?.next === "function") await result.next();
};

const inv22 = {
  BASE, ALT, CONTROL, META, SHIFT, WORKER, plan: null,
  sleep, errorText, yesNo, page, originOf, hostOf, tabGet, top, child, send, attach, detach,
  events, detaches, created, updated, nav, downloads, pageReports, poll, waitEvent, since,
  track, within, timed, brief, waitLoaded, openWindow, openTab, closeWindow, closeTab, tabState,
  evalIn, center, mouse, click, clickSel, keyOf, keyPress, typeText, axNodes, axFind, axId, axValue,
  dlSearch, dlBrief, dlDecline, dlCleanAll, ask, answer, listing, listText, item, done, row, part, get,
};
globalThis.inv22 = inv22;

const bootLogged = () => {
  boot().catch((thrown) => {
    get(`/204?page=inv22&ev=boot_error&v=${encodeURIComponent(errorText(thrown))}`);
  });
};
bootLogged();
// A new window of a person (scratch second) reads the plan again, also in a worker that
// lived through the close of the last window.
chrome.windows.onCreated.addListener(bootLogged);
