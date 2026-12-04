// The boot file of the M4 investigation kit (#400). run.sh copies it into the test copy
// of the extension as dist/inv4_boot.js and imports it first in dist/worker.js, before
// the rows file, so it loads in the worker of each scratch Chrome of the run.
// test/investigate/m4/README.md, "The boot file", has the rest.
//
// It sets globalThis.inv4: the helpers that the start snippets share, the event logs, the
// shell help, and the row registry. Every row is a start row (decision 1 of #400): at each
// worker start, and at each new window, it reads inv4/plan.json from the page server and
// runs the part of the row that the plan names, then posts the result in chunks.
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
const CONTROL = 2;
const META = 4;
const SHIFT = 8;
// The two fixed texts of the pasteboard rule (D35). No other text goes to the pasteboard.
const CLIP1 = "lba-inv-clip-1";
const CLIP2 = "lba-inv-clip-2";

// WORKER names this worker, so a part can tell a new worker from the one of an earlier part.
const WORKER = Math.random().toString(36).slice(2, 10);

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
const errorText = (thrown) => String(thrown?.message ?? thrown);
const yesNo = (flag) => (flag ? "yes" : "no");
const page = (path, query = "") => `${BASE}/${path}${query}`;
const hostOf = (url) => {
  try {
    return new URL(url).host;
  } catch {
    return String(url);
  }
};

// The boot loads first, so it keeps the call of Chrome.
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
const events = []; // CDP events of each session: tab, session ("" is the top session), method, params, t.
const detaches = [];

chrome.debugger.onEvent.addListener((source, method, params) => {
  events.push({ tab: source.tabId, session: source.sessionId ?? "", method, params: params ?? {}, t: Date.now() });
});
chrome.debugger.onDetach.addListener((source, reason) => {
  detaches.push({ tab: source.tabId, reason, t: Date.now() });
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

// attempt runs fn with a deadline and never throws, so one failed measure keeps its error
// text in its own key and the rest of the row goes on.
const attempt = async (fn, ms = 10000) => {
  const state = await timed(Promise.resolve().then(fn), ms);
  if (!state.done) return { ok: false, error: `no reply in ${ms} ms` };
  return state.ok ? { ok: true, value: state.value } : { ok: false, error: state.error };
};

// blank gives a record with each key of the record line in its order, so a key that the
// part did not reach says so.
const blank = (keys) => Object.fromEntries(keys.map((key) => [key, "not measured: the part stopped before this measure"]));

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
// frontWindow is the window that Chrome focused last: a background agent window is not it.
const frontWindow = async () => (await chrome.windows.getLastFocused()).id;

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

// Input. A CDP click is the click of act. t0 is the start of the click, and t is the time
// of the reply of the release.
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

// The shell help: one request in the server log, and one answer file. The id is the run
// of the plan, so an answer of an earlier run never counts.
let asked = 0;
const ask = async (action, arg = "", ms = 30000) => {
  const id = inv4.plan?.run ?? "none";
  const n = ++asked;
  const query = `page=inv4&ev=want&id=${encodeURIComponent(id)}&n=${n}&v=${encodeURIComponent(action)}&a=${encodeURIComponent(arg)}`;
  try {
    await fetch(`${BASE}/204?${query}`, { cache: "no-store" });
  } catch {
    // The poll below ends at its limit.
  }
  for (const end = Date.now() + ms; Date.now() < end; await sleep(250)) {
    try {
      const reply = await fetch(`${BASE}/inv4/${id}-${n}.json`, { cache: "no-store" });
      if (reply.ok) return { ...(await reply.json()), t_answer: Date.now() };
    } catch {
      // Try again.
    }
  }
  return { rc: "none", why: `no answer to ${action} in ${ms} ms` };
};
const answer = (reply, key) => reply[key] ?? `not measured: ${reply.why ?? `rc ${reply.rc}`}`;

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
        await fetch(`${BASE}/204?page=inv4&ev=chunk&run=${encodeURIComponent(run)}&i=${i}`, { method: "POST", body, cache: "no-store" });
        break;
      } catch {
        await sleep(200);
      }
    }
  }
  await get(`/204?page=inv4&ev=done&run=${encodeURIComponent(run)}&n=${n}`);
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
      const reply = await fetch(`${BASE}/inv4/plan.json`, { cache: "no-store" });
      if (reply.ok) return await reply.json();
    } catch {
      // The server can be slow at the first start.
    }
    await sleep(500);
  }
  return null;
};

// === The new helpers of the M4 kit ===

// clipClass is the only form in which a value that can come from the pasteboard enters a
// record, a detail, or a log: one of the two fixed texts, empty, or other.
const clipClass = (value) => (value === CLIP1 ? CLIP1 : value === CLIP2 ? CLIP2 : value === "" ? "empty" : "other");

// mark is the index of the next event. pick lists the events from a mark with that tab,
// that session ("" is the top session, undefined is any session), and a method that
// starts with one of prefix (a string or a list).
const mark = () => events.length;
const pick = ({ tab, session, prefix = "", from = 0, to } = {}) => {
  const prefixes = Array.isArray(prefix) ? prefix : [prefix];
  return events.slice(from, to).filter((e) => (tab === undefined || e.tab === tab)
    && (session === undefined || e.session === session)
    && prefixes.some((p) => e.method.startsWith(p)));
};
const counts = (list) => {
  const n = new Map();
  for (const e of list) n.set(e.method, (n.get(e.method) ?? 0) + 1);
  return n.size === 0 ? "none" : [...n].map(([method, count]) => `${method}:${count}`).join(",");
};

// raw is the raw path: one chrome.debugger.sendCommand on {tabId} or {tabId, sessionId}
// with no product call around it, and a deadline. at.index is the mark at its reply, so
// a check can split the events before the reply from those after it.
const raw = async (target, method, params = {}, ms = 5000) => {
  const at = { index: null };
  const state = await timed(send(target, method, params).finally(() => {
    at.index = events.length;
  }), ms);
  state.limit = ms;
  state.at = at;
  return state;
};
const replyText = (state) => {
  if (!state.done) return `no reply in ${state.limit ?? "the"} ms`;
  if (!state.ok) return `error ${state.error}`;
  return JSON.stringify(state.value ?? {});
};

// evaluate is Runtime.evaluate with returnByValue and awaitPromise, through raw, so it
// never throws. outcome reads its reply: resolved (with the value, mapped by map),
// rejected <name>: <message> from exceptionDetails, pending, or cdp error.
const evaluate = (target, expression, { gesture = false, timeout, ms = 15000 } = {}) => {
  const params = { expression, returnByValue: true, awaitPromise: true, userGesture: gesture };
  if (timeout !== undefined) params.timeout = timeout;
  return raw(target, "Runtime.evaluate", params, ms);
};
const outcome = (state, map) => {
  const ms = state.done ? state.ms : state.limit;
  if (!state.done) return { kind: "pending", ms, text: `pending, no reply in ${state.limit} ms` };
  if (!state.ok) return { kind: "cdp error", ms, text: `cdp error ${state.error}` };
  const reply = state.value ?? {};
  const details = reply.exceptionDetails;
  if (details) {
    const description = details.exception?.description;
    const first = typeof description === "string" ? description.split("\n")[0] : "";
    const cut = first.indexOf(":");
    const name = cut > 0 ? first.slice(0, cut) : String(details.exception?.className ?? "Error");
    const message = cut > 0 ? first.slice(cut + 1).trim() : first || String(details.exception?.value ?? details.text ?? "");
    return { kind: "rejected", ms, name, message, text: `rejected ${name}: ${message}` };
  }
  const value = reply.result?.value;
  if (map !== undefined) {
    const mapped = map(value);
    return { kind: "resolved", ms, value: mapped, text: `resolved ${mapped}` };
  }
  return { kind: "resolved", ms, value, text: "resolved" };
};

// link is the attach of the product (spec 18.1: each attach sends Page.enable and
// Target.setAutoAttach), on the top session and on each frame session as it comes.
// frames() lists the live iframe sessions, frame(urlPart, ms) waits for one whose URL
// holds urlPart, and stop() ends the link.
const AUTO = { autoAttach: true, waitForDebuggerOnStart: false, flatten: true };
const link = async (tabId) => {
  const from = events.length;
  const onEvent = (source, method, params) => {
    if (source.tabId !== tabId || method !== "Target.attachedToTarget" || typeof params?.sessionId !== "string") return;
    const target = child(tabId, params.sessionId);
    send(target, "Page.enable").catch(() => {});
    send(target, "Target.setAutoAttach", AUTO).catch(() => {});
  };
  chrome.debugger.onEvent.addListener(onEvent);
  try {
    await attach(tabId);
  } catch (thrown) {
    chrome.debugger.onEvent.removeListener(onEvent);
    throw thrown;
  }
  const t = top(tabId);
  const pageOn = await raw(t, "Page.enable");
  const autoOn = await raw(t, "Target.setAutoAttach", AUTO);
  const frames = () => {
    const live = new Map();
    for (const e of events.slice(from)) {
      if (e.tab !== tabId) continue;
      if (e.method === "Target.attachedToTarget" && e.params.targetInfo?.type === "iframe") {
        live.set(e.params.sessionId, { sessionId: e.params.sessionId, targetId: e.params.targetInfo.targetId, url: e.params.targetInfo.url ?? "" });
      } else if (e.method === "Target.detachedFromTarget") {
        live.delete(e.params.sessionId);
      } else if (e.method === "Target.targetInfoChanged") {
        for (const f of live.values()) if (f.targetId === e.params.targetInfo?.targetId) f.url = e.params.targetInfo.url ?? f.url;
      }
    }
    return [...live.values()];
  };
  // frame finds the session by the URL of its target, and else by location.href of each
  // frame session, which Runtime.evaluate reads with no enable.
  const frame = async (urlPart, ms = 5000) => {
    for (const end = Date.now() + ms; ; await sleep(100)) {
      const hit = frames().find((f) => f.url.includes(urlPart));
      if (hit !== undefined) return { ...hit, how: "target" };
      if (Date.now() > end) break;
    }
    for (const f of frames()) {
      const href = await attempt(() => evalIn(child(tabId, f.sessionId), "location.href"), 2000);
      if (href.ok && String(href.value).includes(urlPart)) return { ...f, url: String(href.value), how: "location" };
    }
    return null;
  };
  const stop = async () => {
    chrome.debugger.onEvent.removeListener(onEvent);
    await timed(detach(tabId), 5000);
  };
  return { tabId, t, from, replies: `Page.enable ${replyText(pageOn)}, Target.setAutoAttach ${replyText(autoOn)}`, frames, frame, stop };
};

// loadAfter waits for the load event of the top session after the mark m.
const loadAfter = async (L, m, ms) => {
  const hit = await waitEvent((e) => e.tab === L.tabId && e.session === "" && e.method === "Page.loadEventFired", ms, m);
  return hit !== null;
};
// navTo and reload change the document of the top session through the raw path and wait
// for its load event.
const navTo = async (L, url, ms = LOAD_MS) => {
  const m = mark();
  const reply = await raw(L.t, "Page.navigate", { url }, 10000);
  const loaded = await loadAfter(L, m, ms);
  return { reply, loaded, text: `${replyText(reply)}, load ${yesNo(loaded)}` };
};
const reload = async (L, ms = LOAD_MS) => {
  const m = mark();
  const reply = await raw(L.t, "Page.reload", {}, 10000);
  const loaded = await loadAfter(L, m, ms);
  return { reply, loaded, text: `${replyText(reply)}, load ${yesNo(loaded)}` };
};

// chord is one keyDown with Meta and an editing command, and one keyUp, with no text, as
// pressKey of extension/src/keys.ts sends a chord.
const CHORDS = { KeyA: { key: "a", vk: 65 }, KeyC: { key: "c", vk: 67 }, KeyX: { key: "x", vk: 88 }, KeyV: { key: "v", vk: 86 } };
const chord = async (target, code, command, { limit = 5000 } = {}) => {
  const k = CHORDS[code];
  const base = { key: k.key, code, windowsVirtualKeyCode: k.vk, modifiers: META };
  const down = await timed(send(target, "Input.dispatchKeyEvent", { type: "keyDown", ...base, commands: [command] }), limit);
  const up = await timed(send(target, "Input.dispatchKeyEvent", { type: "keyUp", ...base }), limit);
  return { down, up, text: `down ${brief(down)} up ${brief(up)}` };
};

const focusEmu = (target, on) => raw(target, "Emulation.setFocusEmulationEnabled", { enabled: on });

// nodeOf reads the node of a selector. DOM.getDocument turns the DOM agent on, so a part
// that calls it sends DOM.disable before it detaches.
const nodeOf = async (target, selector) => {
  const doc = await send(target, "DOM.getDocument", { depth: 0 });
  const found = await send(target, "DOM.querySelector", { nodeId: doc.root.nodeId, selector });
  if (!found?.nodeId) throw new Error(`no node ${selector}`);
  const described = await send(target, "DOM.describeNode", { nodeId: found.nodeId });
  return { nodeId: found.nodeId, backendNodeId: described.node.backendNodeId };
};

const sha256 = async (base64) => {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return { hex: [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join(""), bytes: bytes.length };
};

// capture takes one frame as extension/src/tools/screenshot.ts does: the view of
// Page.getLayoutMetrics, and Page.captureScreenshot as JPEG of quality 60 (D26), with a
// deadline of 10 s for each command. It never throws.
const capture = async (target, maxWidth = 800) => {
  const t0 = Date.now();
  const fail = (error) => ({ ok: false, ms: Date.now() - t0, bytes: 0, sha: "", error });
  try {
    const metrics = await raw(target, "Page.getLayoutMetrics", {}, 10000);
    if (!metrics.done || !metrics.ok) return fail(`Page.getLayoutMetrics ${replyText(metrics)}`);
    const { pageX, pageY, clientWidth, clientHeight } = metrics.value?.cssVisualViewport ?? {};
    const device = metrics.value?.visualViewport?.clientWidth;
    if (![pageX, pageY, clientWidth, clientHeight, device].every((n) => typeof n === "number" && Number.isFinite(n)) || clientWidth <= 0 || clientHeight <= 0) {
      return fail("no view in Page.getLayoutMetrics");
    }
    const dpr = device / clientWidth;
    const scale = Math.min(1, maxWidth / clientWidth);
    const shot = await raw(target, "Page.captureScreenshot", {
      format: "jpeg", quality: 60, fromSurface: true,
      clip: { x: pageX, y: pageY, width: clientWidth, height: clientHeight, scale: scale / dpr },
    }, 10000);
    if (!shot.done || !shot.ok) return fail(`Page.captureScreenshot ${replyText(shot)}`);
    const data = shot.value?.data;
    if (typeof data !== "string" || data === "") return fail("Page.captureScreenshot gave no data");
    const sum = await sha256(data);
    return { ok: true, ms: Date.now() - t0, bytes: sum.bytes, sha: sum.hex, error: "" };
  } catch (thrown) {
    return fail(errorText(thrown));
  }
};

// The shell help of the M4 kit. pbRead gives only a class, never a text.
const CLASSES = [CLIP1, CLIP2, "empty", "other"];
const pbRead = async () => {
  const reply = await ask("pb-read", "", 15000);
  return CLASSES.includes(reply.class) ? reply.class : `not measured: ${reply.why ?? `rc ${reply.rc}`}`;
};
const pbWrite = async (text) => {
  const reply = await ask("pb-write", text, 15000);
  return reply.why === undefined ? `rc ${reply.rc}` : `rc ${reply.rc} (${reply.why})`;
};
const bubble = async () => {
  const reply = await ask("bubble", "", 30000);
  let nodes = [];
  try {
    nodes = JSON.parse(reply.nodes ?? "[]");
  } catch {
    nodes = [];
  }
  return { shown: reply.shown ?? `not measured: ${reply.why ?? `rc ${reply.rc}`}`, rows: reply.rows ?? "none", nodes: Array.isArray(nodes) ? nodes : [] };
};
const logForm = async (marker) => {
  const reply = await ask("log-form", marker, 10000);
  try {
    const lines = JSON.parse(reply.lines ?? "[]");
    return Array.isArray(lines) ? lines : [];
  } catch {
    return [];
  }
};
// waitLog polls logForm until at least `least` lines pass pred, and returns those lines,
// or the lines that pass at the deadline.
const waitLog = async (marker, pred, ms, least = 1) => {
  let hits = [];
  for (const end = Date.now() + ms; ; await sleep(250)) {
    hits = (await logForm(marker)).filter(pred);
    if (hits.length >= least || Date.now() > end) return hits;
  }
};
// A read with an rc other than 0 gives NaN counts, so no check takes the rows of a failed
// uidrive windows as a measure.
const windowsRead = async () => {
  const reply = await ask("windows", "", 15000);
  const read = String(reply.rc) === "0";
  const rows = read ? Number.parseInt(reply.rows, 10) : Number.NaN;
  const above = read ? Number.parseInt(reply.above, 10) : Number.NaN;
  const text = read ? `rows:${answer(reply, "rows")},above:${answer(reply, "above")}` : `not measured: ${reply.why ?? `rc ${reply.rc}`}`;
  return { rc: reply.rc, rows, above, text };
};

// boot runs the part of a start plan one time for each run id: a worker that wakes again
// in the same Chrome finds the id in storage.session, and a second boot of the same worker
// finds it in started, so neither runs it again. A part can return a function next with
// its result: it runs after the report, for an act that can end the worker.
const started = new Set();
const boot = async () => {
  const plan = await readPlan();
  if (plan === null) return;
  inv4.plan = plan;
  if (plan.kind !== "start" || typeof plan.run !== "string" || started.has(plan.run)) return;
  started.add(plan.run);
  const key = "inv4_ran";
  const seen = await chrome.storage.session.get(key);
  if (seen[key] === plan.run) return;
  await chrome.storage.session.set({ [key]: plan.run });
  await get(`/204?page=inv4&ev=begin&run=${encodeURIComponent(plan.run)}&worker=${WORKER}`);
  const fn = rows.get(plan.row)?.[plan.part];
  const stop = keepAlive();
  let result;
  try {
    result = fn === undefined
      ? { ok: false, error: `no part ${plan.part} of row ${plan.row} in inv4_rows.js` }
      : await item(plan.limit_ms ?? 120000, (log) => fn(plan, log));
  } finally {
    stop();
  }
  await report(plan.run, result);
  if (typeof result?.next === "function") await result.next();
};

const inv4 = {
  BASE, CONTROL, META, SHIFT, WORKER, CLIP1, CLIP2, plan: null,
  sleep, errorText, yesNo, page, hostOf, tabGet, top, child, send, attach, detach,
  events, detaches, poll, waitEvent, track, within, timed, brief, attempt, blank,
  waitLoaded, openWindow, openTab, closeWindow, closeTab, tabState, frontWindow,
  evalIn, center, mouse, click, clickSel, keyOf, keyPress, typeText, ask, answer, item, done, row, get,
  clipClass, mark, pick, counts, raw, replyText, evaluate, outcome, link, navTo, reload, chord, focusEmu,
  nodeOf, sha256, capture, pbRead, pbWrite, bubble, logForm, waitLog, windowsRead,
};
globalThis.inv4 = inv4;

const bootLogged = () => {
  boot().catch((thrown) => {
    get(`/204?page=inv4&ev=boot_error&v=${encodeURIComponent(errorText(thrown))}`);
  });
};
bootLogged();
// A new window of a person (scratch second) reads the plan again, also in a worker that
// lived through an earlier step: the open step of J2 starts there.
chrome.windows.onCreated.addListener(bootLogged);
