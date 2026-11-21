# M2.1 investigation kit

This kit answers the items I1 to I12 of spec 17.3 ("Investigation") on a scratch Chrome, with no person (spec 17.1, "Gate runs", and decision D2 of `docs/M2.1_PROJECT_PLAN.md`). One run writes `$LBA_GATE_OUT/records-m2.md`, one dated row for each item, and the orchestrator copies the rows into spec 17.3 and 18.1. Each item tests a default of spec 17.3. A default that the run does not confirm gets an issue with the label `found-by:INV`, against the issue that owns the default.

Each item below has one section, one `Record:` line, and one snippet. `run.sh` has the list of items. The code is the source of truth. If this file and the code differ, fix this file.

## Run

`make investigate-m2` is the only way to a real run. It holds the display awake, runs `make gate-preflight`, builds the tools, and runs `run.sh`. It starts scratch Chromes beside the user's Chrome, so do not run `run.sh` by hand with no flag.

These forms touch no tool, and each needs no `M1_BIN`:

```sh
GATE_DRY_RUN=1 make investigate-m2                # a dry preflight, then a dry run.sh
test/investigate/m2/run.sh --dry-run              # prints each step, and checks this file
test/investigate/m2/run.sh --snippets <dir>       # writes each snippet to <dir>/<name>.js
```

| Variable | Default | Meaning |
|---|---|---|
| `M1_BIN` | none | The folder of `scratch`, `uidrive`, `lba`, `probe`, and `server`. A real run needs it. |
| `INV2_POLL` | `0.3` | The seconds between two reads of the server log for a request of a snippet. |
| `INV2_ONLY` | empty | The ids of the items to run, split by spaces, such as `I3 I7`. Each other item gets a failed row that says it did not run. An id that names no item fails the run before any step. A run clears the records and the evidence of the run before it. |

A run leaves these files in `$LBA_GATE_OUT`:

| Path | What it is |
|---|---|
| `records-m2.md` | The 12 rows, then one line with the result of `END`. |
| `evidence/` | `<snippet>.result` (the whole answer of a snippet, with `detail`), `<snippet>.lines`, the AX files of the shell help, and `wants.log`. |
| `snippets/` | The snippets with the token filled. |
| `ext-inv/` | The test copy of the extension (see below). |
| `pages/` | The copy of `test/pages` that the server serves, with `inv/` for the answers of the shell help. |
| `server.log` | One JSON line for each request to the test server. |

## Order of a run

1. `scratch prepare`, then the test copy, then one `scratch setup` of that copy (the setup takes the keyboard focus for about 5 seconds), then a pin of the toolbar button, `lba register`, and the server.
2. The items, in the order of the list. Each item runs its snippet in its own `scratch debug` Chrome: a flagged Chrome beside the user's Chrome, with the snippet evaluated in the LBA worker, so every command goes through `chrome.debugger` with the permissions of the extension, as in the saved-group study of 2026-11-07 (spec 17.1, Tabs and groups, item 9).
3. `END` runs `scratch stop --pass`, which shows that the pids of the real Chrome are the same as before the run.

A page in a flagged Chrome can differ from a normal Chrome, for example in `navigator.webdriver`. So I1 records `source=debug Chrome only`: the gate tap (`test/gate/tap/gate_tap.js`) only records, and it cannot send a `chrome.debugger` command in a Chrome with no flags. Gate G1 of M2.1 confirms UC24 in the product.

## The test copy

`run.sh` makes `ext-inv` from the built extension, as `tap_install` of G3 does, and changes only the copy: it adds `host_permissions` for `http://127.0.0.1/*` and `http://localhost/*` to the manifest, so the worker can read the answers of the shell help. `extension/` has none of this.

The product has all else that I10 and I11 use, so the copy adds nothing more, and the items measure the product: the permissions `contextMenus` and `webNavigation` (decision D45), the command `stop-agent` with `suggested_key` `{"default": "Alt+Shift+S", "mac": "MacCtrl+Shift+S"}`, and the toolbar menu item `stop-agent` that the worker makes at each start (spec 17.3, Stop, item 1; #136 and #138). Until #207 the copy also added the command, the two permissions, and a seam (`seam.js`) that made its own item "Stop agent". The item of the product replaced it, and the seam is gone.

## Shell help

Some items need an act that only the system can do: a read of a native menu, a key, or the cursor over the page. A snippet asks for one act with a request `GET /204?page=inv&ev=want&id=<item>&n=<k>&v=<action>`, which the server logs. `run.sh` truncates the log before the server starts, and it reads only the requests of the item that runs, while its snippet runs. It does the act with `uidrive` on the pid of `scratch pid` (the process that holds the lock of the scratch home, so never the user's Chrome), and answers with the file `pages/inv/<item>-<k>.json`, which the snippet reads. Every answer has `rc`. The acts are a fixed list, and any other name gets `rc=refused`:

| Action | What `run.sh` does | Answer |
|---|---|---|
| `menu-read` | `uidrive list --role AXMenu` | `menu`: `yes`, `no`, or `not measured: <why>` |
| `escape` | activate, then `uidrive key escape` | `rc` |
| `cursor` | activate, then a click at the bottom middle of the front window, so the cursor of the system is over the page | `rc` |
| `right-click` | the same with a right click, the control of the native menu of I1 | `rc` |
| `windows` | `uidrive windows` | `rows`, `above` (the rows above layer 0) |
| `cmd-t` | activate, then `uidrive key cmd+t` | `rc` |
| `stop-key` | activate, then `uidrive key ctrl+shift+s` | `rc` |
| `action-menu` | `uidrive press --action AXShowMenu` on the toolbar button, then a read of the item "Stop agent", the title while the agent runs | `rc`, `item` |
| `action-menu-stopped` | the same, with the item "Resume agent", the title while the agent is stopped | `rc`, `item` |
| `stop-item` | `uidrive press --role AXMenuItem --name "Stop agent"` | `rc` |
| `resume-item` | `uidrive press --role AXMenuItem --name "Resume agent"` | `rc` |

## Record form

The columns of `records-m2.md`:

```
| Date | Chrome | ID | Kind | Spec | Status | Record |
```

- `Kind` is `debug`, or `debug+ui` for an item that uses the shell help.
- `Spec` comes from the `Record:` line of the item: the decisions that it tests.
- `Status` is `verified` when the snippet ran and each default check of the item holds, and `failed` when a check does not hold or the step was blocked.
- `Record` is `k=v; k=v`. The fields come from the `Record:` line. A failed check adds `FAIL=<checks, split by " / ">` and `owner=<issue>`, and prints `NOTE FAIL <id>: ...`. The exit code does not change for a failed check: the run measured it, and the orchestrator files the defect.
- A blocked step (a throw, `ok:false`, or no result line) has `BLOCKED: <reason>. <fields so far>`, and the run exits 1 at the end.
- A value that the run could not measure prints `not measured: <reason>`. A key of the record line that the snippet left out prints `not measured: the snippet gave no value`.

**The stop rule of D4.** If I1 shows that input does not reach a background tab under option (b), the row has `b_background=no` and `D4_STOP=yes`, and the run prints `NOTE D4-STOP`. The plan then stops and asks the person (spec 17.3, Click, item 1).

The form of a record line in this file is `` Record: `<id>` | <spec> | <k=<what>; k=<what>> ``, at the start of a line.

## Snippets

A snippet is a fence of the form ```` ```js snippet=<name> ````. `run.sh` checks the first two rules before any step, also in a dry run, and `TestInvestigateM2Snippets` checks the third with `node --check`:

- Each item has one section and one record line, and each snippet of the list has one fence, and each fence has a user.
- The first code line starts `(async () => {` or `(() => {`, and the last line is `})();`. No line starts with `return` at the first column.
- `__LBA_BASE__` sits in a string literal, so the raw text passes `node --check`.

Each snippet returns `{ok:true, records:{<id>:{...}}, fails:{<id>:[...]}, detail:{...}}`, and it closes its windows in `finally`. A `fails` entry names a default of spec 17.3 that the run did not confirm.

## Live runs

**2026-11-17, Chrome 157.0.8103.79, beside the real Chrome.** The run of record was `make investigate-m2` on commit 4071b4f: the preflight passed, 10 rows `verified`, 2 rows `failed` (I2 and I3, issues #163 and #164), `END` passed, and make exited 0. The pid of the real Chrome was the same before and after each run. Spec 17.3, "Investigation records", has the facts. Earlier runs of that day fixed the kit:

- The preflight self-test failed 2 of 4 times with an empty port log: the stub worker got no `runtime.onStartup` (#165). A new preflight passed.
- In a debug Chrome after the first one of a home, the first evaluate in the worker saw no `chrome`, and an evaluate 3 s later saw it. So the prelude waits for `chrome.debugger` (since #165, `scratch debug` waits for it too, before the first file).
- The shell help first read the whole server log, so a later item replayed the requests of an earlier one. Now `run.sh` truncates the log and reads only the requests of the item that runs.
- I2 hung on a close of a tab whose dialog no session could answer. Now that part runs last, and each close has a limit of 5 s.
- The toolbar button of I11 shows once in each window, so a press by name gave two matches. Now the press takes the first match, the window of the snippet.

After that run of record, the code review of #123 changed the kit and one snippet, with no effect on the rows of that run: an `INV2_ONLY` id that names no item stops the run, a key of a record line that a snippet leaves out prints `not measured`, only a `debug+ui` item reads the server log, and I12 counts getter calls as a trace only when none came between its two snapshots before `Page.enable` (the run had 0 calls in each snapshot).

**2026-11-20 and 2026-11-21, Chrome 158.0.8127.36.** The INV rerun at the gate on 8ae148f gave I11 `failed` with `item=no`, a fault of the kit, and the I11 rerun of #207 gave I11 `verified`. The I11 section has the facts.

## Prelude

`run.sh` passes this file before each snippet. It first waits up to 15 s for `chrome.debugger` in the worker, because a debug run can attach before Chrome adds the extension API (seen live on Chrome 157.0.8103.79). `scratch debug` now waits for it before it evaluates the prelude (#165), so this wait is a second guard. It sets `globalThis.inv`. `events` keeps every CDP event of the run, and a check reads from a `mark`, so an old event never counts. `track` keeps a command that may never answer, so a check can look at it later. `spy` adds capture listeners on `window` of the page, which keep the type, `isTrusted`, the target id, `visibilityState`, and `hasFocus()` of each event, and `spyRead` takes them. `ask` is the shell help. `item` turns a throw or a late snippet into `{ok:false, error, log}`, below the limit of `scratch debug`.

```js snippet=prelude
(async () => {
  // A debug run can attach to the worker before Chrome adds the extension API to it: the
  // first evaluate saw no chrome, and one 3 s later saw it (Chrome 157.0.8103.79). So the
  // prelude waits for the API first.
  for (const end = Date.now() + 15000; typeof chrome === "undefined" || chrome.debugger === undefined;) {
    if (Date.now() > end) throw new Error("no chrome.debugger in the worker after 15 s");
    await new Promise((done) => setTimeout(done, 100));
  }
  const BASE = "__LBA_BASE__";
  const LOAD_MS = 20000;
  const BUTTONS = { none: 0, left: 1, right: 2, middle: 4 };
  const ALT = 1;
  const CONTROL = 2;
  const META = 4;
  const SHIFT = 8;

  const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
  const errorText = (thrown) => String(thrown?.message ?? thrown);
  const yesNo = (flag) => (flag ? "yes" : "no");
  const page = (name, query = "") => `${BASE}/m2/${name}.html${query}`;
  const hostOf = (url) => {
    try {
      return new URL(url).host;
    } catch {
      return String(url);
    }
  };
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

  // Every CDP event and every new tab of the run, in order.
  const events = [];
  chrome.debugger.onEvent.addListener((source, method, params) => {
    events.push({ tab: source.tabId, session: source.sessionId ?? "", method, params: params ?? {}, t: Date.now() });
  });
  const created = [];
  chrome.tabs.onCreated.addListener((tab) => created.push({ ...tab, t: Date.now() }));
  const mark = () => events.length;
  const since = (from, pred) => events.slice(from).filter(pred);
  const poll = async (list, pred, ms, from) => {
    for (const end = Date.now() + ms; ; await sleep(50)) {
      const hit = list.slice(from).find(pred);
      if (hit !== undefined) return hit;
      if (Date.now() > end) return null;
    }
  };
  const waitEvent = (pred, ms, from = 0) => poll(events, pred, ms, from);
  const waitCreated = (pred, ms, from = 0) => poll(created, pred, ms, from);

  // track keeps a promise that may never settle, so a check can look at it later.
  const track = (promise) => {
    const t0 = Date.now();
    const state = { done: false, ok: false, ms: null, value: undefined, error: "" };
    state.wait = Promise.resolve(promise).then(
      (value) => Object.assign(state, { done: true, ok: true, ms: Date.now() - t0, value }),
      (thrown) => Object.assign(state, { done: true, ok: false, ms: Date.now() - t0, error: errorText(thrown) }),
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
  const briefAll = (replies) => Object.values(replies).map(brief).join("/");

  // Windows and tabs. A window of the snippet has fixed bounds, so a second one covers it.
  const waitLoaded = async (tabId, ms = LOAD_MS) => {
    for (const end = Date.now() + ms; Date.now() < end; await sleep(100)) {
      const tab = await chrome.tabs.get(tabId);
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
  // A close gets 5 s: a tab with a dialog that no session can answer may not close, and
  // the end of the debug run ends its Chrome in any case.
  const closeWindow = async (windowId) => {
    await timed(chrome.windows.remove(windowId).catch(() => {}), 5000);
  };
  const closeTab = async (tabId) => {
    await timed(detach(tabId), 5000);
    await timed(chrome.tabs.remove(tabId).catch(() => {}), 5000);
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
  const spyCode = (types) => `(() => {
    window.__inv = window.__inv || [];
    window.__invTypes = window.__invTypes || {};
    for (const type of ${JSON.stringify(types)}) {
      if (window.__invTypes[type]) continue;
      window.__invTypes[type] = true;
      window.addEventListener(type, (e) => {
        const t = e.target;
        window.__inv.push({ type, trusted: e.isTrusted, id: (t && t.id) || "", vis: document.visibilityState,
          focus: document.hasFocus(), key: e.key, button: e.button, x: e.clientX, y: e.clientY,
          value: t && typeof t.value === "string" ? t.value : undefined, ms: Math.round(performance.now()) });
      }, true);
    }
    return true;
  })()`;
  const spy = (target, types) => evalIn(target, spyCode(types));
  const spyRead = (target) => evalIn(target, "(() => { const list = window.__inv || []; window.__inv = []; return list; })()");
  const center = (target, selector) => evalIn(target, `(() => {
    const r = document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2, w: r.width, h: r.height };
  })()`);
  const frameOffset = (target, selector) => evalIn(target, `(() => {
    const f = document.querySelector(${JSON.stringify(selector)});
    const r = f.getBoundingClientRect();
    return { x: r.left + f.clientLeft, y: r.top + f.clientTop };
  })()`);
  const pageState = (target) => evalIn(target, "({ vis: document.visibilityState, focus: document.hasFocus() })");

  // Input.
  const mouse = (target, type, x, y, extra = {}) => send(target, "Input.dispatchMouseEvent", { type, x, y, ...extra });
  const click = async (target, x, y, { button = "left", count = 1, limit = 5000 } = {}) => {
    const move = await timed(mouse(target, "mouseMoved", x, y, { button: "none", buttons: 0 }), limit);
    const press = await timed(mouse(target, "mousePressed", x, y, { button, buttons: BUTTONS[button], clickCount: count }), limit);
    const release = await timed(mouse(target, "mouseReleased", x, y, { button, buttons: 0, clickCount: count }), limit);
    return { move, press, release };
  };
  const keyOf = (ch) => {
    if (ch === " ") return { key: " ", code: "Space", vk: 32, text: " ", shift: false };
    if (ch === "\r" || ch === "\n") return { key: "Enter", code: "Enter", vk: 13, text: "\r", shift: false };
    if (/^[a-z]$/.test(ch)) return { key: ch, code: `Key${ch.toUpperCase()}`, vk: ch.toUpperCase().charCodeAt(0), text: ch, shift: false };
    if (/^[A-Z]$/.test(ch)) return { key: ch, code: `Key${ch}`, vk: ch.charCodeAt(0), text: ch, shift: true };
    if (/^[0-9]$/.test(ch)) return { key: ch, code: `Digit${ch}`, vk: ch.charCodeAt(0), text: ch, shift: false };
    return { key: ch, code: "", vk: 0, text: ch, shift: false };
  };
  // A key with Meta or Control has no text, as spec 17.3 (Type and key, item 5) says.
  const keyPress = async (target, k, { modifiers = 0, commands, limit = 5000 } = {}) => {
    const mods = modifiers | (k.shift ? SHIFT : 0);
    const down = { type: "keyDown", key: k.key, code: k.code, windowsVirtualKeyCode: k.vk, modifiers: mods };
    if (k.text !== undefined && (mods & (META | CONTROL)) === 0) {
      down.text = k.text;
      down.unmodifiedText = k.text;
    }
    if (commands !== undefined) down.commands = commands;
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
  const boxCenter = async (target, backendNodeId) => {
    const { model } = await send(target, "DOM.getBoxModel", { backendNodeId });
    const q = model.content;
    return { x: (q[0] + q[2] + q[4] + q[6]) / 4, y: (q[1] + q[3] + q[5] + q[7]) / 4 };
  };
  const attrOf = (node, name) => {
    const list = node.attributes ?? [];
    for (let i = 0; i < list.length; i += 2) if (list[i] === name) return list[i + 1];
    return undefined;
  };

  // The shell help: one request in the server log, and one answer file.
  let asked = 0;
  const ask = async (id, action, ms = 60000) => {
    const n = ++asked;
    try {
      await fetch(`${BASE}/204?page=inv&ev=want&id=${id}&n=${n}&v=${action}`, { cache: "no-store" });
    } catch {
      // The poll below ends at its limit.
    }
    for (const end = Date.now() + ms; Date.now() < end; await sleep(250)) {
      try {
        const reply = await fetch(`${BASE}/inv/${id}-${n}.json`, { cache: "no-store" });
        if (reply.ok) return await reply.json();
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

  globalThis.inv = {
    BASE, ALT, CONTROL, META, SHIFT, sleep, errorText, yesNo, page, hostOf, top, child, send, attach, detach,
    events, created, mark, since, waitEvent, waitCreated, track, within, timed, brief, briefAll, waitLoaded,
    openWindow, openTab, closeWindow, closeTab, evalIn, spy, spyRead, center, frameOffset, pageState, mouse,
    click, keyOf, keyPress, typeText, axNodes, axFind, axId, boxCenter, attrOf, ask, answer, item, done,
  };
  return true;
})();
```

# The items

## `I1`: Input to a background tab, a covered window, and a native menu

Decision D4 and its stop rule (spec 17.3, Click, item 1), UC24. Pages: `m2/click.html`, `m2/empty.html`, `m2/rightclick_plain.html`.

1. One window has `empty.html` in front. For each help, a new `click.html` tab opens in the back: `none` (no help), `b` (`Emulation.setFocusEmulationEnabled` on, the tab stays in the back), and `a` (`chrome.tabs.update` with `active: true`, then `Page.bringToFront`). The snippet clicks "Press me", clicks "Name", and types one key, with CDP input on the top session. The page spy keeps each event with `isTrusted` and `visibilityState`. The field value is the effect of the key.
2. Two windows with `click.html`, then a third window with the same bounds over them: the active tab of a covered window. Help `none`, then help `b`.
3. A window with `rightclick_plain.html` in front, which has no `contextmenu` handler. A CDP right click on "Right click me", then `menu-read`. While the menu is open, `Runtime.evaluate`, `Accessibility.getFullAXTree`, and `chrome.tabs.get` each get 5 s. Then `menu-read`, `escape`, and `menu-read`. The control: `right-click` (a right click of the system on the page), then `menu-read` and `escape`, which shows that a native menu reads as `AXMenu`.

A case text is `click:<yes|no>,key:<yes|no>,trusted:<yes|no>,events:<n>,vis_before:<state>,vis_events:<states>,replies:<move/press/release of the first click>`.

Checks: under (b) the click and the key reach a tab in the back (`b_background`, the stop rule) and the active tab of a covered window. With a native menu open, CDP answers.

Record: `I1` | D4 | none=<case>; b=<case>; a=<case>; covered_none=<case>; covered_b=<case>; b_background=<yes|no>; right_click=<replies>; contextmenu=<trusted|none>; menu=<yes|no|not measured: why>; cdp_menu=<eval, ax, tabs replies>; menu_after_cdp=<yes|no>; escape=<rc>; menu_after_escape=<yes|no>; menu_control=<rc, menu>; source=debug Chrome only

```js snippet=i1
(async () => {
  return inv.item(230000, async () => {
    const fails = [];
    const detail = {};
    const windows = [];
    const tabs = [];
    const TYPES = ["mousedown", "mouseup", "click", "keydown", "keyup", "input"];
    const caseText = (c) => `click:${c.clicked},key:${c.typed},trusted:${c.trusted},events:${c.events},vis_before:${c.before},vis_events:${c.vis},replies:${c.replies}`;
    // runCase acts on one tab with one help, and reads what the page saw.
    const runCase = async (tabId, help, ch) => {
      const t = inv.top(tabId);
      await inv.attach(tabId);
      tabs.push(tabId);
      await inv.spy(t, TYPES);
      const before = await inv.pageState(t);
      const press = await inv.center(t, "#press");
      const name = await inv.center(t, "#name");
      if (help === "b") await inv.send(t, "Emulation.setFocusEmulationEnabled", { enabled: true });
      if (help === "a") {
        await chrome.tabs.update(tabId, { active: true });
        await inv.send(t, "Page.bringToFront");
        await inv.sleep(500);
      }
      const during = await inv.pageState(t);
      const c1 = await inv.click(t, press.x, press.y);
      const c2 = await inv.click(t, name.x, name.y);
      const keys = await inv.typeText(t, ch);
      await inv.sleep(500);
      const seen = (await inv.timed(inv.spyRead(t), 5000)).value ?? [];
      const value = (await inv.timed(inv.evalIn(t, "document.getElementById('name').value"), 5000)).value ?? "";
      if (help === "b") await inv.send(t, "Emulation.setFocusEmulationEnabled", { enabled: false });
      const c = {
        clicked: inv.yesNo(seen.some((e) => e.type === "click" && e.id === "press")),
        typed: inv.yesNo(value.includes(ch)),
        trusted: inv.yesNo(seen.length > 0 && seen.every((e) => e.trusted)),
        events: seen.length,
        before: before.vis,
        vis: [...new Set(seen.map((e) => e.vis))].join("+") || "none",
        replies: inv.briefAll(c1),
      };
      detail[`${help}-${tabId}`] = { before, during, seen, value, replies: [inv.briefAll(c1), inv.briefAll(c2), keys.map(inv.briefAll).join(" ")] };
      return c;
    };
    try {
      const front = await inv.openWindow(inv.page("empty", "?i1=front"));
      windows.push(front.windowId);
      const cases = {};
      for (const [help, ch] of [["none", "n"], ["b", "b"], ["a", "a"]]) {
        const tabId = await inv.openTab(inv.page("click", `?i1=${help}`), { active: false, windowId: front.windowId });
        cases[help] = await runCase(tabId, help, ch);
        if (help === "a") await chrome.tabs.update(front.tabId, { active: true });
      }
      const coveredNone = await inv.openWindow(inv.page("click", "?i1=covered-none"));
      const coveredB = await inv.openWindow(inv.page("click", "?i1=covered-b"));
      const cover = await inv.openWindow(inv.page("empty", "?i1=cover"));
      windows.push(coveredNone.windowId, coveredB.windowId, cover.windowId);
      await inv.sleep(1500); // Chrome finds a covered window after a delay (from general knowledge).
      cases.covered_none = await runCase(coveredNone.tabId, "none", "c");
      cases.covered_b = await runCase(coveredB.tabId, "b", "d");
      // An event that came after its case.
      for (const tabId of tabs) {
        const late = (await inv.timed(inv.spyRead(inv.top(tabId)), 3000)).value ?? [];
        if (late.length > 0) detail[`late-${tabId}`] = late;
      }

      const menuWin = await inv.openWindow(inv.page("rightclick_plain", "?i1=menu"));
      windows.push(menuWin.windowId);
      const m = inv.top(menuWin.tabId);
      await inv.attach(menuWin.tabId);
      await inv.spy(m, ["contextmenu", "mousedown", "mouseup"]);
      const plain = await inv.center(m, "#plain");
      const right = await inv.click(m, plain.x, plain.y, { button: "right" });
      await inv.sleep(800);
      const menu1 = await inv.ask("I1", "menu-read");
      const evalReply = await inv.timed(inv.evalIn(m, "1 + 1"), 5000);
      const axReply = await inv.timed(inv.send(m, "Accessibility.getFullAXTree"), 5000);
      const tabsReply = await inv.timed(chrome.tabs.get(menuWin.tabId), 5000);
      const menu2 = await inv.ask("I1", "menu-read");
      const escape = await inv.ask("I1", "escape");
      await inv.sleep(500);
      const menu3 = await inv.ask("I1", "menu-read");
      const menuSeen = (await inv.timed(inv.spyRead(m), 5000)).value ?? [];
      const context = menuSeen.filter((e) => e.type === "contextmenu");
      const control = await inv.ask("I1", "right-click");
      await inv.sleep(800);
      const menu4 = await inv.ask("I1", "menu-read");
      if (menu4.menu === "yes") await inv.ask("I1", "escape");
      detail.menu = { menu1, menu2, escape, menu3, menuSeen, control, menu4 };

      const reached = (c) => c.clicked === "yes" && c.typed === "yes";
      const record = {
        none: caseText(cases.none),
        b: caseText(cases.b),
        a: caseText(cases.a),
        covered_none: caseText(cases.covered_none),
        covered_b: caseText(cases.covered_b),
        b_background: inv.yesNo(reached(cases.b)),
        right_click: inv.briefAll(right),
        contextmenu: context.length === 0 ? "none" : context.every((e) => e.trusted) ? "trusted" : "untrusted",
        menu: inv.answer(menu1, "menu"),
        cdp_menu: `eval ${inv.brief(evalReply)}, ax ${inv.brief(axReply)}, tabs ${inv.brief(tabsReply)}`,
        menu_after_cdp: inv.answer(menu2, "menu"),
        escape: String(escape.rc),
        menu_after_escape: inv.answer(menu3, "menu"),
        menu_control: `rc ${control.rc}, menu=${inv.answer(menu4, "menu")}`,
        source: "debug Chrome only",
      };
      if (!reached(cases.b)) fails.push("D4: input does not reach a tab in the back under (b)");
      if (!reached(cases.covered_b)) fails.push("D4: input does not reach the active tab of a covered window under (b)");
      if (menu1.menu === "yes" && !(evalReply.ok && axReply.ok)) fails.push("CDP does not answer while the native menu of a right click is open");
      return inv.done("I1", record, fails, detail);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I2`: Dialogs: replies, reports, frames, beforeunload, and Stop

Decisions D6 and D7 (spec 17.3, Dialogs). Pages: `m2/dialog.html`, `m2/dialog_onload.html`, `m2/deferred_alert.html`, `m2/frame_top.html` with `m2/frame_inner.html` from `localhost`, `m2/click.html`, `m2/empty.html`.

1. **Kinds.** `dialog.html` in front, with `Page.enable`. For Alert, Ask, and Prompt: a CDP click, with `mouseReleased` held open while the snippet waits for `Page.javascriptDialogOpening`. `reply` is `waits` when the release has no answer 1 s after the event. While the alert is open: `Emulation.setFocusEmulationEnabled` and `Accessibility.getFullAXTree` get 3 s each, and a click goes to a second tab of the same page process (`window.open` from the page with a user gesture, so it shares the browsing instance, with focus emulation on). Then `Page.handleJavaScriptDialog`, and the replies after it.
2. **A tab in the back.** `deferred_alert.html` in the back, with `Page.enable`; a script click on "Alert later". Does the event come, does the renderer still answer `Runtime.evaluate`, and did Chrome bring the tab to the front?
3. **A frame from another site.** `frame_top.html`, `Page.enable` and `Target.setAutoAttach` on the top session, then `Page.enable` on the frame session. A CDP click on "Frame alert" in page coordinates. Which session reports the dialog, and does `Page.handleJavaScriptDialog` on that session close it? Then a `location.replace` in the frame: which session reports `Page.frameNavigated`?
4. **`beforeunload`.** A CDP click on "Arm leave", then `Page.navigate`: does the dialog come? The control arms the page with a script click, with no user gesture.
5. **Before `Page.enable`.** `dialog_onload.html` opens, the alert shows at load, and then the snippet attaches and sends `Page.enable`.
6. **Stop and Resume.** A CDP click on Alert, then a detach (as Stop), an attach, and `Page.enable` (as Resume). Is the dialog reported again, and does `Page.handleJavaScriptDialog` close it?

Parts 5 and 6 can leave a dialog that no session can answer, so they come last, and a close of a tab or a window gets 5 s. The `log` of the answer names the start of each part, so a late snippet shows where it stopped.

A kind text is `event:<type|none>,reply:<waits|returned <ms>|...>,handle:<reply>,after_handle:<reply>`.

Checks: each kind is reported; a dialog that opened before `Page.enable` is reported (D7); the dialog of a frame from another site is reported on a session, and that session handles it; a dialog that was open at a Stop is reported after Resume (else the mark rule of Dialogs, item 7, applies).

Record: `I2` | D6, D7 | alert=<kind>; confirm=<kind>; prompt=<kind>; open_dialog_cmds=<emulation, ax replies>; other_tab=<reply during, after, click>; before_enable=<reported|not reported, replies>; background=<event, renderer, activated>; frame_dialog=<sessions, handle>; frame_nav=<sessions, new targets>; beforeunload=<cdp click, script click>; stop_resume=<before, after, handle>

```js snippet=i2
(async () => {
  return inv.item(230000, async (log) => {
    const fails = [];
    const detail = {};
    const windows = [];
    const record = {};
    const step = (name) => log.push(`${name} at ${Date.now()}`);
    const isDialog = (tabId) => (e) => e.tab === tabId && e.method === "Page.javascriptDialogOpening";
    const sessionName = (e, frame) => (e.session === "" ? "top" : e.session === frame ? "frame" : "other");
    // pressAndHold sends move and press, and keeps the release open, so a dialog can block it.
    const pressAndHold = async (target, x, y) => {
      await inv.timed(inv.mouse(target, "mouseMoved", x, y, { button: "none", buttons: 0 }), 3000);
      await inv.timed(inv.mouse(target, "mousePressed", x, y, { button: "left", buttons: 1, clickCount: 1 }), 3000);
      return inv.track(inv.mouse(target, "mouseReleased", x, y, { button: "left", buttons: 0, clickCount: 1 }));
    };
    try {
      const win = await inv.openWindow(inv.page("empty", "?i2=front"));
      windows.push(win.windowId);

      // 1. Kinds, commands while a dialog is open, and a tab of the same process.
      step("kinds");
      const D = await inv.openTab(inv.page("dialog", "?i2=kinds"), { windowId: win.windowId });
      const d = inv.top(D);
      await inv.attach(D);
      await inv.timed(inv.send(d, "Page.enable"), 3000);
      const fromSame = inv.created.length;
      const opened = await inv.evalIn(d, `window.open(location.origin + "/m2/click.html?i2=same", "_blank") ? "yes" : "no"`, { gesture: true });
      const same = await inv.waitCreated((tab) => tab.openerTabId === D, 5000, fromSame);
      let s = null;
      let samePress = null;
      if (same !== null) {
        await inv.waitLoaded(same.id);
        s = inv.top(same.id);
        await inv.attach(same.id);
        await inv.spy(s, ["click"]);
        samePress = await inv.center(s, "#press");
      }
      await chrome.tabs.update(D, { active: true });
      await inv.sleep(300);
      const kinds = {};
      for (const [kind, selector] of [["alert", "#alert"], ["confirm", "#ask"], ["prompt", "#prompt"]]) {
        const c = await inv.center(d, selector);
        const from = inv.mark();
        const release = await pressAndHold(d, c.x, c.y);
        const ev = await inv.waitEvent(isDialog(D), 3000, from);
        await inv.within(release, 1000);
        const k = { event: ev === null ? "none" : ev.params.type, reply: ev === null ? inv.brief(release) : release.done ? `returned ${release.ms}ms` : "waits" };
        let emulation = null;
        let ax = null;
        let other = null;
        if (ev !== null && kind === "alert") {
          emulation = inv.track(inv.send(d, "Emulation.setFocusEmulationEnabled", { enabled: true }));
          ax = inv.track(inv.send(d, "Accessibility.getFullAXTree"));
          await inv.within(emulation, 3000);
          await inv.within(ax, 3000);
          record.open_dialog_cmds = `emulation ${inv.brief(emulation)}, ax ${inv.brief(ax)}`;
          if (s !== null) {
            inv.track(inv.send(s, "Emulation.setFocusEmulationEnabled", { enabled: true }));
            inv.track(inv.mouse(s, "mouseMoved", samePress.x, samePress.y, { button: "none", buttons: 0 }));
            inv.track(inv.mouse(s, "mousePressed", samePress.x, samePress.y, { button: "left", buttons: 1, clickCount: 1 }));
            other = inv.track(inv.mouse(s, "mouseReleased", samePress.x, samePress.y, { button: "left", buttons: 0, clickCount: 1 }));
            await inv.within(other, 2000);
            k.other_during = inv.brief(other);
          }
        }
        if (ev !== null) {
          const params = kind === "prompt" ? { accept: true, promptText: "LBA-ANSWER" } : { accept: true };
          const handle = await inv.timed(inv.send(d, "Page.handleJavaScriptDialog", params), 3000);
          await inv.within(release, 3000);
          k.handle = inv.brief(handle);
          k.after_handle = inv.brief(release);
        } else {
          fails.push(`D6: no Page.javascriptDialogOpening for ${kind}`);
        }
        if (emulation !== null) {
          await inv.within(emulation, 2000);
          await inv.within(ax, 2000);
          record.open_dialog_cmds += `; after the handle: emulation ${inv.brief(emulation)}, ax ${inv.brief(ax)}`;
          await inv.timed(inv.send(d, "Emulation.setFocusEmulationEnabled", { enabled: false }), 3000);
        }
        if (other !== null) {
          await inv.within(other, 3000);
          await inv.sleep(500);
          const clicks = ((await inv.timed(inv.spyRead(s), 3000)).value ?? []).filter((e) => e.type === "click");
          record.other_tab = `during ${k.other_during}, after ${inv.brief(other)}, click ${clicks.length > 0 ? "came" : "lost"}`;
        }
        kinds[kind] = k;
      }
      if (record.other_tab === undefined) record.other_tab = `not measured: window.open gave ${opened}, new tab ${inv.yesNo(same !== null)}`;
      for (const kind of ["alert", "confirm", "prompt"]) {
        const k = kinds[kind];
        record[kind] = `event:${k.event},reply:${k.reply},handle:${k.handle ?? "none"},after_handle:${k.after_handle ?? "none"}`;
      }

      // 2. A tab in the back.
      step("background");
      const B = await inv.openTab(inv.page("deferred_alert", "?i2=back"), { active: false, windowId: win.windowId });
      const b = inv.top(B);
      await inv.attach(B);
      await inv.timed(inv.send(b, "Page.enable"), 3000);
      const fromB = inv.mark();
      await inv.evalIn(b, "document.getElementById('later-alert').click(), 'ok'");
      const evB = await inv.waitEvent(isDialog(B), 5000, fromB);
      const answersB = await inv.timed(inv.evalIn(b, "1"), 2000);
      const tabB = await chrome.tabs.get(B);
      const handleB = await inv.timed(inv.send(b, "Page.handleJavaScriptDialog", { accept: true }), 3000);
      record.background = `event:${inv.yesNo(evB !== null)},renderer:${answersB.done ? "answers" : "blocked"},activated:${inv.yesNo(tabB.active)},handle:${inv.brief(handleB)}`;
      await inv.closeTab(B);

      // 3. A frame from another site.
      step("frame");
      const F = await inv.openTab(inv.page("frame_top", "?i2=frame"), { windowId: win.windowId });
      const f = inv.top(F);
      await inv.attach(F);
      await inv.timed(inv.send(f, "Page.enable"), 3000);
      const fromF = inv.mark();
      await inv.send(f, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true });
      const at = await inv.waitEvent((e) => e.tab === F && e.method === "Target.attachedToTarget", 3000, fromF);
      if (at === null) {
        record.frame_dialog = "not measured: no target for the localhost frame";
        record.frame_nav = "not measured: no target for the localhost frame";
        fails.push("D6: not measured, the localhost frame has no target");
      } else {
        const frameSession = at.params.sessionId;
        const fs = inv.child(F, frameSession);
        await inv.timed(inv.send(fs, "Page.enable"), 3000);
        const off = await inv.frameOffset(f, "#frame");
        const button = await inv.center(fs, "#frame-alert");
        const fromD = inv.mark();
        const release = await pressAndHold(f, off.x + button.x, off.y + button.y);
        const first = await inv.waitEvent(isDialog(F), 3000, fromD);
        await inv.sleep(500);
        const reporters = inv.since(fromD, isDialog(F)).map((e) => sessionName(e, frameSession));
        let handleText = "none";
        if (first !== null) {
          const via = reporters.includes("frame") ? fs : f;
          const handle = await inv.timed(inv.send(via, "Page.handleJavaScriptDialog", { accept: true }), 3000);
          handleText = `${via === fs ? "frame" : "top"} ${inv.brief(handle)}`;
          if (!handle.ok) fails.push(`D6: Page.handleJavaScriptDialog on the ${via === fs ? "frame" : "top"} session does not close the frame dialog`);
        } else {
          fails.push("D6: no session reports the dialog of a frame from another site");
        }
        await inv.within(release, 3000);
        record.frame_dialog = `${reporters.join("+") || "none"}, handle ${handleText}, release ${inv.brief(release)}`;
        const fromN = inv.mark();
        await inv.timed(inv.evalIn(fs, "location.replace(location.pathname + '?i2=nav'), 'ok'"), 3000);
        await inv.sleep(2500);
        const navs = inv.since(fromN, (e) => e.tab === F && e.method === "Page.frameNavigated").map((e) => sessionName(e, frameSession));
        const targets = inv.since(fromN, (e) => e.tab === F && e.method === "Target.attachedToTarget").length;
        record.frame_nav = `${navs.join("+") || "none"}, new_targets=${targets}`;
      }
      await inv.closeTab(F);

      // 4. beforeunload, from a CDP click and from a script click.
      step("beforeunload");
      const leave = async (query, armWith) => {
        const H = await inv.openTab(inv.page("dialog", query), { windowId: win.windowId });
        const h = inv.top(H);
        await inv.attach(H);
        await inv.timed(inv.send(h, "Page.enable"), 3000);
        await armWith(h);
        await inv.sleep(300);
        const from = inv.mark();
        const nav = inv.track(inv.send(h, "Page.navigate", { url: inv.page("empty", "?i2=left"), transitionType: "typed" }));
        const ev = await inv.waitEvent((e) => isDialog(H)(e) && e.params.type === "beforeunload", 3000, from);
        if (ev !== null) await inv.timed(inv.send(h, "Page.handleJavaScriptDialog", { accept: true }), 3000);
        await inv.within(nav, 3000);
        await inv.closeTab(H);
        return `${ev === null ? "none" : "dialog"} (navigate ${inv.brief(nav)})`;
      };
      const cdpClick = await leave("?i2=leave-cdp", async (h) => {
        const arm = await inv.center(h, "#arm");
        await inv.click(h, arm.x, arm.y);
      });
      const scriptClick = await leave("?i2=leave-script", (h) => inv.evalIn(h, "document.getElementById('arm').click(), 'ok'"));
      record.beforeunload = `cdp_click:${cdpClick}, script_click:${scriptClick}`;

      // 5. A dialog that opened before Page.enable. This part and the next leave a dialog that no
      // session can answer, so they come last.
      step("before_enable");
      const E = await inv.openTab(inv.page("dialog_onload", "?i2=before"), { windowId: win.windowId, wait: false });
      await inv.sleep(2500);
      await inv.attach(E);
      const fromE = inv.mark();
      const enableE = await inv.timed(inv.send(inv.top(E), "Page.enable"), 3000);
      const evE = await inv.waitEvent(isDialog(E), 3000, fromE);
      const handleE = await inv.timed(inv.send(inv.top(E), "Page.handleJavaScriptDialog", { accept: true }), 3000);
      record.before_enable = `${evE === null ? "not reported" : "reported"}, enable ${inv.brief(enableE)}, handle ${inv.brief(handleE)}`;
      if (evE === null) fails.push("D7: a dialog that opened before Page.enable is not reported");
      await inv.closeTab(E);

      // 6. Stop and Resume.
      step("stop_resume");
      const J = await inv.openTab(inv.page("dialog", "?i2=stop"), { windowId: win.windowId });
      const j = inv.top(J);
      await inv.attach(J);
      await inv.timed(inv.send(j, "Page.enable"), 3000);
      const alertJ = await inv.center(j, "#alert");
      const fromJ = inv.mark();
      await pressAndHold(j, alertJ.x, alertJ.y);
      const evJ = await inv.waitEvent(isDialog(J), 3000, fromJ);
      await inv.detach(J);
      await inv.sleep(500);
      await inv.attach(J);
      const fromJ2 = inv.mark();
      const enableJ = await inv.timed(inv.send(j, "Page.enable"), 3000);
      const evJ2 = await inv.waitEvent(isDialog(J), 3000, fromJ2);
      const handleJ = await inv.timed(inv.send(j, "Page.handleJavaScriptDialog", { accept: true }), 3000);
      record.stop_resume = `before_stop:${evJ === null ? "none" : "reported"},after_resume:${evJ2 === null ? "not reported" : "reported"},enable:${inv.brief(enableJ)},handle:${inv.brief(handleJ)}`;
      if (evJ !== null && evJ2 === null) fails.push("Dialogs item 7: a dialog that was open at a Stop is not reported after a new Page.enable, so the mark rule applies");
      await inv.closeTab(J);
      detail.kinds = kinds;
      return inv.done("I2", record, fails, detail);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I3`: Frames, nested frames, and shadow roots

Decision D8 (spec 17.3, Frames). Pages: `m2/frame_top.html`, `m2/frame_same.html`, `m2/frame_nested.html` (a `localhost` frame with a `[::1]` frame in it), `m2/shadow.html`.

1. `frame_top.html` on `127.0.0.1`: `Target.setAutoAttach` (`autoAttach: true`, `waitForDebuggerOnStart: false`, `flatten: true`) on the top session. Is the `localhost` frame a target of its own? Then `Target.setAutoAttach` and `Page.enable` on the frame session. `DOM.focus` on "Frame name" (the backend node id from the AX tree of the frame session), then three key events on the top session. The field value shows if they reached the frame.
2. `frame_same.html`: is "Frame name" in the AX tree of the top session, and does auto-attach give a target?
3. `frame_nested.html`: auto-attach on the top session and on the middle session. The AX tree of the inner session has "Frame name". `DOM.getNodeForLocation` in each session, with the point in the coordinates of that frame, then a CDP click on the top session at the page point.
4. `shadow.html`: the buttons of the open root, the closed root, and the slot are in the AX tree. `DOM.getNodeForLocation` at the centre of each host must give the button (the host fits its button), and `DOM.getBoxModel` of each button must answer.

Checks: the `localhost` frame has its own target through `chrome.debugger`; keys on the top session reach the frame after `DOM.focus` in its session; the same-process frame is in the root tree; the nested frames read, hit test, and take a click; each shadow button reads and hit tests to itself.

Record: `I3` | D8 | auto_attach=<reply, targets>; oopif=<yes|no>; child_session=<setAutoAttach, Page.enable>; keys_to_frame=<focus, value, top keydowns>; top_tree_has_frame=<yes|no>; same_frame=<in root tree, targets>; nested_targets=<hosts>; nested_read=<yes|no>; nested_hit=<top, mid, inner, rule>; nested_click=<yes|no>; shadow=<per button: read, hit, box>

```js snippet=i3
(async () => {
  return inv.item(140000, async () => {
    const fails = [];
    const detail = {};
    const windows = [];
    const record = {};
    const autoAttach = (target) => inv.send(target, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true });
    const attachedIn = (tabId, from, session) => inv.since(from, (e) => e.tab === tabId && e.method === "Target.attachedToTarget" && e.session === session);
    const nodeAt = async (target, x, y) => {
      try {
        const hit = await inv.send(target, "DOM.getNodeForLocation", { x: Math.round(x), y: Math.round(y) });
        const { node } = await inv.send(target, "DOM.describeNode", { backendNodeId: hit.backendNodeId });
        return { id: hit.backendNodeId, name: node.nodeName };
      } catch (thrown) {
        return { id: null, name: `error ${inv.errorText(thrown)}` };
      }
    };
    try {
      // 1. A frame from another site.
      const win = await inv.openWindow(inv.page("frame_top", "?i3=keys"));
      windows.push(win.windowId);
      const K = win.tabId;
      const k = inv.top(K);
      await inv.attach(K);
      await inv.spy(k, ["keydown"]);
      const fromK = inv.mark();
      const auto = await inv.timed(autoAttach(k), 3000);
      await inv.waitEvent((e) => e.tab === K && e.method === "Target.attachedToTarget", 3000, fromK);
      const kids = attachedIn(K, fromK, "");
      record.auto_attach = `${inv.brief(auto)}, targets=${kids.map((e) => `${e.params.targetInfo.type}:${inv.hostOf(e.params.targetInfo.url)}`).join("+") || "none"}`;
      const frame = kids.find((e) => inv.hostOf(e.params.targetInfo.url).startsWith("localhost"));
      record.oopif = inv.yesNo(frame !== undefined);
      if (frame === undefined) {
        fails.push("D8: the localhost frame of a 127.0.0.1 page has no target of its own through Target.setAutoAttach");
      } else {
        const ks = inv.child(K, frame.params.sessionId);
        const childAuto = await inv.timed(autoAttach(ks), 3000);
        const childPage = await inv.timed(inv.send(ks, "Page.enable"), 3000);
        record.child_session = `setAutoAttach ${inv.brief(childAuto)}, Page.enable ${inv.brief(childPage)}`;
        const field = await inv.axId(ks, "textbox", "Frame name");
        const focus = await inv.timed(inv.send(ks, "DOM.focus", { backendNodeId: field }), 3000);
        await inv.typeText(k, "key");
        await inv.sleep(300);
        const value = await inv.evalIn(ks, "document.getElementById('frame-name').value");
        const topKeys = (await inv.spyRead(k)).filter((e) => e.type === "keydown").length;
        record.keys_to_frame = `focus ${inv.brief(focus)}, value=${value || "empty"}, top_keydowns=${topKeys}`;
        if (value !== "key") fails.push("D8: key events on the top session do not reach the frame after DOM.focus in its session");
        record.top_tree_has_frame = inv.yesNo(inv.axFind(await inv.axNodes(k), "textbox", "Frame name") !== undefined);
      }

      // 2. A frame of the same origin.
      const L = await inv.openTab(inv.page("frame_same", "?i3=same"), { windowId: win.windowId });
      const l = inv.top(L);
      await inv.attach(L);
      const fromL = inv.mark();
      await inv.timed(autoAttach(l), 3000);
      await inv.sleep(1000);
      const inRoot = inv.axFind(await inv.axNodes(l), "textbox", "Frame name") !== undefined;
      record.same_frame = `in_root_tree=${inv.yesNo(inRoot)}, targets=${attachedIn(L, fromL, "").length}`;
      if (!inRoot) fails.push("D8: the content of a same-process frame is not in the root tree");

      // 3. Nested frames: localhost, then [::1].
      const M = await inv.openTab(inv.page("frame_nested", "?i3=nested"), { windowId: win.windowId });
      await inv.sleep(1500); // The script loads the frames after the load of the page.
      const m = inv.top(M);
      await inv.attach(M);
      const fromM = inv.mark();
      await autoAttach(m);
      const mid = await inv.waitEvent((e) => e.tab === M && e.method === "Target.attachedToTarget" && e.session === "", 3000, fromM);
      if (mid === null) {
        record.nested_targets = "none";
        fails.push("D8: the middle frame of frame_nested has no target");
      } else {
        const ms = inv.child(M, mid.params.sessionId);
        const fromM2 = inv.mark();
        await autoAttach(ms);
        const inner = await inv.waitEvent((e) => e.tab === M && e.method === "Target.attachedToTarget" && e.session === ms.sessionId, 3000, fromM2);
        record.nested_targets = `mid:${inv.hostOf(mid.params.targetInfo.url)}, inner:${inner === null ? "none" : inv.hostOf(inner.params.targetInfo.url)}`;
        if (inner === null) {
          fails.push("D8: the inner frame of frame_nested has no target through the middle session");
        } else {
          const is = inv.child(M, inner.params.sessionId);
          const field = await inv.timed(inv.axId(is, "textbox", "Frame name"), 3000);
          record.nested_read = inv.yesNo(field.ok);
          if (!field.ok) fails.push(`D8: no "Frame name" in the AX tree of the inner session: ${field.error}`);
          const o1 = await inv.frameOffset(m, "#frame");
          const o2 = await inv.frameOffset(ms, "#frame");
          const fc = await inv.center(is, "#frame-name");
          const p = { x: o1.x + o2.x + fc.x, y: o1.y + o2.y + fc.y };
          const h0 = await nodeAt(m, p.x, p.y);
          const h1 = await nodeAt(ms, p.x - o1.x, p.y - o1.y);
          const h2 = await nodeAt(is, fc.x, fc.y);
          const h2page = await nodeAt(is, p.x, p.y);
          const isField = (h) => field.ok && h.id === field.value;
          const rule = isField(h2) ? "frame coordinates" : isField(h2page) ? "page coordinates" : "none";
          record.nested_hit = `top=${h0.name}, mid=${h1.name}, inner=${isField(h2) ? "the field" : h2.name}, rule=${rule}`;
          if (rule !== "frame coordinates") fails.push("D8: DOM.getNodeForLocation in the inner session does not give the field at the point in frame coordinates");
          await inv.spy(is, ["mousedown", "click"]);
          await inv.click(m, p.x, p.y);
          await inv.sleep(300);
          const got = await inv.spyRead(is);
          const clicked = got.some((e) => e.type === "click" && e.id === "frame-name");
          record.nested_click = inv.yesNo(clicked);
          if (!clicked) fails.push("D8: a click on the top session at the page point does not reach the inner frame");
        }
      }

      // 4. Shadow roots.
      const N = await inv.openTab(inv.page("shadow", "?i3=shadow"), { windowId: win.windowId });
      const n = inv.top(N);
      await inv.attach(N);
      const tree = await inv.axNodes(n);
      const parts = [];
      for (const [label, host, name] of [["open", "#open-host", "Open button"], ["closed", "#closed-host", "Closed button"], ["slot", "#slot-host", "Slotted label"]]) {
        const node = inv.axFind(tree, "button", name);
        if (node === undefined) {
          parts.push(`${label}:no read`);
          fails.push(`D8: the ${label} shadow button is not in the AX tree`);
          continue;
        }
        const c = await inv.center(n, host);
        const hit = await nodeAt(n, c.x, c.y);
        const what = hit.id === node.backendDOMNodeId ? "the button" : hit.name;
        const box = await inv.timed(inv.boxCenter(n, node.backendDOMNodeId), 3000);
        parts.push(`${label}:read,hit=${what},box=${box.ok ? "ok" : "error"}`);
        if (what !== "the button") fails.push(`D8: DOM.getNodeForLocation at the ${label} shadow button gives ${what}, not the button`);
        if (!box.ok) fails.push(`D8: DOM.getBoxModel of the ${label} shadow button fails`);
      }
      record.shadow = parts.join(" ");
      return inv.done("I3", record, fails, detail);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I4`: The point of DOM.getNodeForLocation on a scrolled page

Decision D11 (spec 17.3, Click, item 3). Page: `m2/scrolled.html`, which scrolls to y 800 at load, so the centre of "Spot" is at (160, 220) in the viewport and (160, 1020) in the document.

The snippet reads the content quad of "Spot" with `DOM.getBoxModel`, and hit tests its centre as it is, minus the scroll offset, and plus the scroll offset. The rule is the first form that gives "Spot". Then a CDP click at the box centre.

Checks: one form gives the node, and a click at the box centre reaches it.

Record: `I4` | D11 | scroll_y=<px>; rect_center=<x,y>; box_center=<x,y>; layout=<page y of the layout and visual viewports>; hit_at_box=<spot|other|error>; hit_at_box_minus_scroll=<spot|other|error>; hit_at_box_plus_scroll=<spot|other|error>; rule=<text>; click_at_box=<yes|no>

```js snippet=i4
(async () => {
  return inv.item(80000, async () => {
    const fails = [];
    const windows = [];
    try {
      const win = await inv.openWindow(inv.page("scrolled", "?i4=1"));
      windows.push(win.windowId);
      const s = inv.top(win.tabId);
      await inv.attach(win.tabId);
      await inv.sleep(500);
      const scrollY = await inv.evalIn(s, "Math.round(window.scrollY)");
      const rect = await inv.center(s, "#spot");
      const spot = await inv.axId(s, "button", "Spot");
      const box = await inv.boxCenter(s, spot);
      const metrics = await inv.send(s, "Page.getLayoutMetrics");
      const hitAt = async (x, y) => {
        try {
          const hit = await inv.send(s, "DOM.getNodeForLocation", { x: Math.round(x), y: Math.round(y) });
          return hit.backendNodeId === spot ? "spot" : "other";
        } catch (thrown) {
          return `error ${inv.errorText(thrown)}`;
        }
      };
      const atBox = await hitAt(box.x, box.y);
      const atMinus = await hitAt(box.x, box.y - scrollY);
      const atPlus = await hitAt(box.x, box.y + scrollY);
      await inv.spy(s, ["click"]);
      await inv.click(s, box.x, box.y);
      await inv.sleep(300);
      const clicked = (await inv.spyRead(s)).some((e) => e.type === "click" && e.id === "spot");
      let rule = "none";
      if (atBox === "spot") rule = "the box centre as it is";
      else if (atMinus === "spot") rule = "the box centre minus the scroll offset";
      else if (atPlus === "spot") rule = "the box centre plus the scroll offset";
      const record = {
        scroll_y: scrollY,
        rect_center: `${rect.x},${rect.y}`,
        box_center: `${box.x},${box.y}`,
        layout: `layout_page_y=${metrics.cssLayoutViewport?.pageY}, visual_page_y=${metrics.cssVisualViewport?.pageY}`,
        hit_at_box: atBox,
        hit_at_box_minus_scroll: atMinus,
        hit_at_box_plus_scroll: atPlus,
        rule,
        click_at_box: inv.yesNo(clicked),
      };
      if (rule === "none") fails.push("D11: no point from the box hits the node");
      if (!clicked) fails.push("D11: a click at the box centre does not reach the node");
      return inv.done("I4", record, fails, { metrics });
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I5`: isTrusted of CDP mouse and key events

UC10 and UC12. Page: `m2/click.html`, in front.

A click, a double click, and a right click on "Press me", a click on "Name", two key events, and `Input.insertText`. The page stops the context menu.

Checks: each event type comes, and each event has `isTrusted: true`.

Record: `I5` | UC10, UC12 | events=<type:trusted/total, ...>; insert_text=<trusted|untrusted|none>; value=<field value>

```js snippet=i5
(async () => {
  return inv.item(80000, async () => {
    const fails = [];
    const windows = [];
    const TYPES = ["mousemove", "mousedown", "mouseup", "click", "dblclick", "contextmenu", "keydown", "keyup", "input"];
    try {
      const win = await inv.openWindow(inv.page("click", "?i5=1"));
      windows.push(win.windowId);
      const c = inv.top(win.tabId);
      await inv.attach(win.tabId);
      await inv.spy(c, TYPES);
      const press = await inv.center(c, "#press");
      const name = await inv.center(c, "#name");
      await inv.click(c, press.x, press.y);
      await inv.click(c, press.x, press.y, { count: 1 });
      await inv.click(c, press.x, press.y, { count: 2 });
      await inv.click(c, press.x, press.y, { button: "right" });
      await inv.click(c, name.x, name.y);
      await inv.typeText(c, "ab");
      await inv.sleep(200);
      const typed = await inv.spyRead(c);
      await inv.send(c, "Input.insertText", { text: "cd" });
      await inv.sleep(300);
      const inserted = (await inv.spyRead(c)).filter((e) => e.type === "input");
      const value = await inv.evalIn(c, "document.getElementById('name').value");
      const parts = [];
      for (const type of TYPES) {
        const list = typed.filter((e) => e.type === type);
        const good = list.filter((e) => e.trusted).length;
        parts.push(`${type}:${good}/${list.length}`);
        if (list.length === 0) fails.push(`UC10: no ${type} event from CDP input`);
        else if (good !== list.length) fails.push(`UC10: a ${type} event from CDP input has isTrusted false`);
      }
      let insertText = "none";
      if (inserted.length > 0) insertText = inserted.every((e) => e.trusted) ? "trusted" : "untrusted";
      if (insertText !== "trusted") fails.push(`UC12: the input event of Input.insertText is ${insertText}`);
      return inv.done("I5", { events: parts.join(", "), insert_text: insertText, value }, fails, { typed, inserted });
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I6`: DOM.describeNode with no DOM.enable

Spec section 6, item 5.5, and the password check of spec 17.3 (Type and key, item 1). Pages: `m2/click.html`, `m2/password_toggle.html`, `m2/keys.html`, `m2/frame_top.html`.

No snippet sends `DOM.enable`. Each node comes from the AX tree by role and name, as in the product, and `DOM.describeNode` takes its backend node id. The cases: the password field, a text field, the read-only field, the password field after a script sets `type` to `PASSWORD`, the field of `password_toggle.html` before and after the script of "Show" changes its type, a `textarea`, a `contenteditable` with `role="textbox"`, and the field of a `localhost` frame through its session.

Checks: each call answers with no `DOM.enable`, and each case gives the expected `nodeName` and `type`.

Record: `I6` | 6 item 5.5 | password=<nodeName/type>; text=<...>; readonly=<...>; upper=<...>; toggle_before=<...>; toggle_after=<...>; textarea=<...>; editable=<nodeName/contenteditable>; frame=<...>; dom_enable=none sent

```js snippet=i6
(async () => {
  return inv.item(110000, async () => {
    const fails = [];
    const windows = [];
    const record = {};
    // describe reads one node and checks nodeName and one attribute.
    const describe = async (field, target, backendNodeId, wantName, attr, wantValue) => {
      const reply = await inv.timed(inv.send(target, "DOM.describeNode", { backendNodeId }), 3000);
      if (!reply.ok) {
        record[field] = `error ${reply.error || "pending"}`;
        fails.push(`6 item 5.5: DOM.describeNode fails for ${field} with no DOM.enable`);
        return;
      }
      const node = reply.value.node;
      const value = inv.attrOf(node, attr);
      record[field] = `${node.nodeName}/${value ?? "none"}`;
      if (node.nodeName !== wantName || value !== wantValue) fails.push(`6 item 5.5: ${field} gives ${record[field]}, want ${wantName}/${wantValue}`);
    };
    try {
      const win = await inv.openWindow(inv.page("click", "?i6=1"));
      windows.push(win.windowId);
      const c = inv.top(win.tabId);
      await inv.attach(win.tabId);
      const password = await inv.axId(c, "textbox", "Password");
      await describe("password", c, password, "INPUT", "type", "password");
      await describe("text", c, await inv.axId(c, "textbox", "Name"), "INPUT", "type", "text");
      await describe("readonly", c, await inv.axId(c, "textbox", "Code"), "INPUT", "type", "text");
      await inv.evalIn(c, "document.getElementById('password').setAttribute('type', 'PASSWORD'), 'ok'");
      await describe("upper", c, password, "INPUT", "type", "PASSWORD");

      const T = await inv.openTab(inv.page("password_toggle", "?i6=toggle"), { windowId: win.windowId });
      const t = inv.top(T);
      await inv.attach(T);
      const toggle = await inv.axId(t, "textbox", "Password");
      await describe("toggle_before", t, toggle, "INPUT", "type", "password");
      await inv.evalIn(t, "document.getElementById('show').click(), 'ok'");
      await describe("toggle_after", t, toggle, "INPUT", "type", "text");

      const K = await inv.openTab(inv.page("keys", "?i6=keys"), { windowId: win.windowId });
      const k = inv.top(K);
      await inv.attach(K);
      await describe("textarea", k, await inv.axId(k, "textbox", "Notes"), "TEXTAREA", "id", "area");
      await describe("editable", k, await inv.axId(k, "textbox", "Editor"), "DIV", "contenteditable", "true");

      const F = await inv.openTab(inv.page("frame_top", "?i6=frame"), { windowId: win.windowId });
      const f = inv.top(F);
      await inv.attach(F);
      const from = inv.mark();
      await inv.send(f, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true });
      const at = await inv.waitEvent((e) => e.tab === F && e.method === "Target.attachedToTarget", 3000, from);
      if (at === null) {
        record.frame = "not measured: no target for the localhost frame";
        fails.push("6 item 5.5: not measured, the localhost frame has no target");
      } else {
        const fs = inv.child(F, at.params.sessionId);
        await describe("frame", fs, await inv.axId(fs, "textbox", "Frame name"), "INPUT", "type", "text");
      }
      record.dom_enable = "none sent";
      return inv.done("I6", record, fails);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I7`: A drag with mouse events only

Decision D15 (spec 17.3, Drag). Page: `m2/drag.html`.

A drag from CDP input can start a drag session of the system, and its drop lands where the cursor of the system is. So the snippet first asks for `cursor`: `run.sh` clicks the bottom of the page, and the snippet waits for that trusted `mousedown`. With no such event it does not drag, and the row says why.

1. Mouse only: move to "Drag item", press, ten `mouseMoved` steps with the left button to "Drop zone", release. Then `windows` (a drag image shows as a window above layer 0), and `Input.cancelDragging`. The spy keeps `dragstart`, `drop`, and `dragend`.
2. The other route of D15, on a new tab: `Input.setInterceptDrags`, the same mouse steps, then `Input.dispatchDragEvent` (`dragEnter`, `dragOver`, `drop`) at the zone with the data of `Input.dragIntercepted`.

Checks: mouse events alone give a `drop` on the zone.

Record: `I7` | D15 | cursor=<rc, real click>; mouse_drag=<dragstart, drop, dragend, replies>; os_drag=<windows above layer 0>; cancel=<reply>; intercept=<intercepted, drop>

```js snippet=i7
(async () => {
  return inv.item(170000, async () => {
    const fails = [];
    const detail = {};
    const windows = [];
    const record = {};
    const TYPES = ["mousedown", "mouseup", "dragstart", "dragend", "drop"];
    const has = (list, type, id) => list.some((e) => e.type === type && (id === undefined || e.id === id));
    // drag sends the mouse steps from the item to the zone.
    const drag = async (target, from, to) => {
      const replies = [];
      replies.push(await inv.timed(inv.mouse(target, "mouseMoved", from.x, from.y, { button: "none", buttons: 0 }), 3000));
      replies.push(await inv.timed(inv.mouse(target, "mousePressed", from.x, from.y, { button: "left", buttons: 1, clickCount: 1 }), 3000));
      for (let i = 1; i <= 10; i++) {
        const x = from.x + ((to.x - from.x) * i) / 10;
        const y = from.y + ((to.y - from.y) * i) / 10;
        replies.push(await inv.timed(inv.mouse(target, "mouseMoved", x, y, { button: "left", buttons: 1 }), 3000));
      }
      return replies;
    };
    const release = (target, to) => inv.timed(inv.mouse(target, "mouseReleased", to.x, to.y, { button: "left", buttons: 0, clickCount: 1 }), 3000);
    const summary = (replies) => `${replies.filter((r) => r.ok).length}/${replies.length} ok`;
    try {
      const win = await inv.openWindow(inv.page("drag", "?i7=mouse"));
      windows.push(win.windowId);
      const d = inv.top(win.tabId);
      await inv.attach(win.tabId);
      await inv.spy(d, TYPES);
      const cursor = await inv.ask("I7", "cursor");
      await inv.sleep(500);
      const real = (await inv.spyRead(d)).some((e) => e.type === "mousedown" && e.trusted);
      record.cursor = `rc ${cursor.rc}, real_click=${inv.yesNo(real)}`;
      const item = await inv.center(d, "#item");
      const zone = await inv.center(d, "#zone");
      if (!real) {
        record.mouse_drag = "not measured: the cursor of the system is not over the page";
        fails.push("D15: not measured, the cursor of the system was not over the page");
      } else {
        const replies = await drag(d, item, zone);
        const up = await release(d, zone);
        await inv.sleep(1000);
        const shown = await inv.ask("I7", "windows");
        const cancel = await inv.timed(inv.send(d, "Input.cancelDragging"), 3000);
        await inv.sleep(500);
        const seen = (await inv.timed(inv.spyRead(d), 3000)).value ?? [];
        detail.mouse = { seen, shown };
        const drops = seen.filter((e) => e.type === "drop").map((e) => e.id || "page");
        record.mouse_drag = `dragstart=${inv.yesNo(has(seen, "dragstart"))}, drop=${drops.join("+") || "none"}, dragend=${inv.yesNo(has(seen, "dragend"))}, steps=${summary(replies)}, release=${inv.brief(up)}`;
        record.os_drag = `above_layer_0=${inv.answer(shown, "above")}`;
        record.cancel = inv.brief(cancel);
        if (!has(seen, "drop", "zone")) fails.push("D15: mouse events alone give no HTML drop on the zone");
      }

      const I = await inv.openTab(inv.page("drag", "?i7=intercept"), { windowId: win.windowId });
      const t = inv.top(I);
      await inv.attach(I);
      await inv.spy(t, TYPES);
      const item2 = await inv.center(t, "#item");
      const zone2 = await inv.center(t, "#zone");
      await inv.send(t, "Input.setInterceptDrags", { enabled: true });
      const from = inv.mark();
      await drag(t, item2, zone2);
      const caught = await inv.waitEvent((e) => e.tab === I && e.method === "Input.dragIntercepted", 3000, from);
      if (caught !== null) {
        for (const type of ["dragEnter", "dragOver", "drop"]) {
          await inv.timed(inv.send(t, "Input.dispatchDragEvent", { type, x: zone2.x, y: zone2.y, data: caught.params.data }), 3000);
        }
      }
      await release(t, zone2);
      await inv.send(t, "Input.setInterceptDrags", { enabled: false });
      await inv.sleep(300);
      const seen2 = (await inv.timed(inv.spyRead(t), 3000)).value ?? [];
      record.intercept = `intercepted=${inv.yesNo(caught !== null)}, drop=${seen2.filter((e) => e.type === "drop").map((e) => e.id || "page").join("+") || "none"}`;
      return inv.done("I7", record, fails, detail);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I8`: Type-ahead on a select

Decision D13 (spec 17.3, Select). Page: `m2/select.html`, in front.

For each text, a script sets the value back to `apple`, then `DOM.focus` on "Fruit" (from the AX tree), then one key event per character. Then `menu-read` looks for a native popup, and `escape` closes one. The texts: `c` (Cherry), `Blood orange` (an option with a space), and `ban` (Banana). Then the fallback of D13: `DOM.resolveNode` and `Runtime.callFunctionOn` with no `Runtime.enable`.

Checks: each text picks its option, with an `input` and a `change` event.

Record: `I8` | D13 | cherry=<value, input, change, popup, ax value>; blood_orange=<...>; banana=<...>; script=<reply, value, events>

```js snippet=i8
(async () => {
  return inv.item(140000, async () => {
    const fails = [];
    const detail = {};
    const windows = [];
    const record = {};
    try {
      const win = await inv.openWindow(inv.page("select", "?i8=1"));
      windows.push(win.windowId);
      const s = inv.top(win.tabId);
      await inv.attach(win.tabId);
      await inv.spy(s, ["keydown", "input", "change"]);
      const fruit = await inv.axId(s, "combobox", "Fruit");
      const reset = async () => {
        await inv.evalIn(s, "document.getElementById('fruit').value = 'apple', 'ok'");
        await inv.spyRead(s);
      };
      for (const [field, text, want] of [["cherry", "c", "cherry"], ["blood_orange", "Blood orange", "blood-orange"], ["banana", "ban", "banana"]]) {
        await reset();
        const focus = await inv.timed(inv.send(s, "DOM.focus", { backendNodeId: fruit }), 3000);
        await inv.typeText(s, text);
        await inv.sleep(400);
        const popup = await inv.ask("I8", "menu-read");
        if (popup.menu === "yes") await inv.ask("I8", "escape");
        const value = (await inv.timed(inv.evalIn(s, "document.getElementById('fruit').value"), 3000)).value ?? "not read";
        const seen = (await inv.timed(inv.spyRead(s), 3000)).value ?? [];
        const inputs = seen.filter((e) => e.type === "input").length;
        const changes = seen.filter((e) => e.type === "change").length;
        const node = inv.axFind(await inv.axNodes(s), "combobox", "Fruit");
        record[field] = `value=${value}, input=${inputs}, change=${changes}, popup=${inv.answer(popup, "menu")}, ax_value=${node?.value?.value ?? "none"}, focus=${inv.brief(focus)}`;
        detail[field] = seen;
        if (value !== want) fails.push(`D13: type-ahead "${text}" gives ${value}, want ${want}`);
        else if (inputs === 0 || changes === 0) fails.push(`D13: type-ahead "${text}" gives no input or no change event`);
      }
      await reset();
      const resolved = await inv.timed(inv.send(s, "DOM.resolveNode", { backendNodeId: fruit }), 3000);
      let call = null;
      if (resolved.ok) {
        call = await inv.timed(inv.send(s, "Runtime.callFunctionOn", {
          objectId: resolved.value.object.objectId,
          functionDeclaration: "function (v) { this.value = v; this.dispatchEvent(new Event('input', { bubbles: true })); this.dispatchEvent(new Event('change', { bubbles: true })); return this.value; }",
          arguments: [{ value: "blood-orange" }],
          returnByValue: true,
        }), 3000);
      }
      const seen = (await inv.timed(inv.spyRead(s), 3000)).value ?? [];
      record.script = `resolve ${inv.brief(resolved)}, call ${call === null ? "none" : inv.brief(call)}, value=${call?.value?.result?.value ?? "none"}, events=${seen.map((e) => `${e.type}:${e.trusted ? "trusted" : "untrusted"}`).join("+") || "none"}`;
      return inv.done("I8", record, fails, detail);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I9`: macOS chords with commands

Decision D14 (spec 17.3, Type and key, item 5). Page: `m2/keys.html`, in front.

In "Notes": type `abc`, then Meta+A with `commands: ["selectAll"]` and a key `x`, then Meta+Z with `commands: ["undo"]`. The control: a script puts the caret at the end (undo leaves the old text selected), then Meta+A with no `commands`, then a key `y`. In "Editor" (a `contenteditable`): type `hi`, then the select-all chord and a key `q`. In "Line": type `go`, then Enter with `text: "\r"`, which submits the form.

Checks: select all and undo with `commands` edit the text, in the `textarea` and in the editable node.

Record: `I9` | D14 | typed=<value>; select_all=<value after x>; undo=<value>; no_commands=<value after y>; editor=<text>; enter_submit=<yes|no>

```js snippet=i9
(async () => {
  return inv.item(80000, async () => {
    const fails = [];
    const windows = [];
    const record = {};
    try {
      const win = await inv.openWindow(inv.page("keys", "?i9=1"));
      windows.push(win.windowId);
      const k = inv.top(win.tabId);
      await inv.attach(win.tabId);
      await inv.spy(k, ["submit"]);
      const read = (expression) => inv.evalIn(k, expression);
      const area = "document.getElementById('area').value";
      const chord = (letter, command) => inv.keyPress(k, { key: letter, code: `Key${letter.toUpperCase()}`, vk: letter.toUpperCase().charCodeAt(0), text: letter, shift: false }, {
        modifiers: inv.META, commands: command === undefined ? undefined : [command],
      });
      await inv.send(k, "DOM.focus", { backendNodeId: await inv.axId(k, "textbox", "Notes") });
      await inv.typeText(k, "abc");
      record.typed = await read(area);
      await chord("a", "selectAll");
      await inv.typeText(k, "x");
      record.select_all = await read(area);
      await chord("z", "undo");
      record.undo = await read(area);
      // Undo leaves the old text selected, so the control starts with a caret at the end.
      await read("document.getElementById('area').setSelectionRange(3, 3), 'ok'");
      await chord("a");
      await inv.typeText(k, "y");
      record.no_commands = await read(area);
      await inv.send(k, "DOM.focus", { backendNodeId: await inv.axId(k, "textbox", "Editor") });
      await inv.typeText(k, "hi");
      await chord("a", "selectAll");
      await inv.typeText(k, "q");
      record.editor = await read("document.getElementById('editor').textContent");
      await inv.send(k, "DOM.focus", { backendNodeId: await inv.axId(k, "textbox", "Line") });
      await inv.typeText(k, "go\r");
      await inv.sleep(300);
      record.enter_submit = inv.yesNo((await inv.spyRead(k)).some((e) => e.type === "submit"));
      if (record.select_all !== "x") fails.push(`D14: Meta+A with commands selectAll does not select the text (value ${record.select_all})`);
      if (record.undo !== "abc") fails.push(`D14: Meta+Z with commands undo does not undo (value ${record.undo})`);
      if (record.editor !== "q") fails.push(`D14: select all with commands does not work in a contenteditable (text ${record.editor})`);
      return inv.done("I9", record, fails);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I10`: Opener, groups, and focus of new tabs and popups

Decisions D19, D20, and D45 (spec 17.3, New tabs). Pages: `m2/blank.html`, `m2/popup_open.html`, `m2/nav_target.html`, `m2/popup.html`. Needs `webNavigation` in the test copy.

The agent tab is in a group. A CDP click on each link of `blank.html` ("New tab", and "New tab with opener" with `rel="opener"`), and on "Open popup" of `popup_open.html` (a `window.open` popup window). For each new tab: `openerTabId`, `webNavigation.onCreatedNavigationTarget` and its `sourceTabId`, the group, `active`, and whether its window has the focus. For the popup, the window type and a try of `chrome.tabs.group`. Last, `cmd-t` with the agent tab in front: the new tab of the person.

Checks: `openerTabId` names the agent tab for `target=_blank` and for `window.open`; `onCreatedNavigationTarget` names the agent tab for both; it does not fire for Cmd+T, so the D45 rule leaves a tab of the person out.

Record: `I10` | D19, D20, D45 | blank=<opener, nav_target, group, active, focused>; blank_opener=<...>; popup=<opener, nav_target, window type, active, focused>; popup_group=<reply>; cmd_t=<key, new tab, opener, nav_target, group>

```js snippet=i10
(async () => {
  return inv.item(170000, async () => {
    const fails = [];
    const detail = {};
    const windows = [];
    const record = {};
    const navTargets = [];
    chrome.webNavigation.onCreatedNavigationTarget.addListener((details) => navTargets.push({ ...details, t: Date.now() }));
    const who = (id, agent) => (id === undefined ? "none" : id === agent ? "agent tab" : `tab ${id}`);
    // follow runs one act and reads the new tab that it makes.
    const follow = async (agent, group, act) => {
      const fromC = inv.created.length;
      const fromN = navTargets.length;
      await act();
      const tab = await inv.waitCreated(() => true, 8000, fromC);
      if (tab === null) return { tab: null, text: "no new tab" };
      await inv.sleep(1500);
      const now = await chrome.tabs.get(tab.id).catch(() => null);
      const win = now === null ? null : await chrome.windows.get(now.windowId);
      const nav = navTargets.slice(fromN).find((n) => n.tabId === tab.id);
      const where = now === null ? "gone" : now.groupId === -1 ? "none" : now.groupId === group ? "the agent group" : `group ${now.groupId}`;
      const text = `opener=${who(tab.openerTabId, agent)}, nav_target=${nav === undefined ? "none" : who(nav.sourceTabId, agent)}, group=${where}, active=${inv.yesNo(now?.active)}, focused=${inv.yesNo(win?.focused)}, window=${win?.type ?? "gone"}`;
      return { tab, now, win, nav, text };
    };
    try {
      const win = await inv.openWindow(inv.page("blank", "?i10=1"));
      windows.push(win.windowId);
      const O = win.tabId;
      const o = inv.top(O);
      await inv.attach(O);
      const group = await chrome.tabs.group({ tabIds: [O] });
      for (const [field, selector] of [["blank", "#blank"], ["blank_opener", "#blank-opener"]]) {
        const link = await inv.center(o, selector);
        const r = await follow(O, group, () => inv.click(o, link.x, link.y));
        record[field] = r.text;
        if (r.tab === null || r.tab.openerTabId !== O) fails.push(`D19: the ${field} tab has no openerTabId of the agent tab`);
        if (r.nav === undefined || r.nav.sourceTabId !== O) fails.push(`D45: onCreatedNavigationTarget does not name the agent tab for ${field}`);
        if (r.tab !== null) await inv.closeTab(r.tab.id);
        await chrome.tabs.update(O, { active: true });
      }

      const P = await inv.openTab(inv.page("popup_open", "?i10=popup"), { windowId: win.windowId });
      const p = inv.top(P);
      await chrome.tabs.group({ tabIds: [P], groupId: group });
      await inv.attach(P);
      const open = await inv.center(p, "#open");
      const r = await follow(P, group, () => inv.click(p, open.x, open.y));
      record.popup = r.text;
      if (r.tab === null || r.tab.openerTabId !== P) fails.push("D19: the window.open tab has no openerTabId of the agent tab");
      if (r.nav === undefined || r.nav.sourceTabId !== P) fails.push("D45: onCreatedNavigationTarget does not name the agent tab for window.open");
      if (r.tab !== null) {
        const grouped = await inv.timed(chrome.tabs.group({ tabIds: [r.tab.id] }), 3000);
        record.popup_group = grouped.ok ? `ok, group ${grouped.value}` : inv.brief(grouped);
        if (r.win !== null) windows.push(r.win.id);
      } else {
        record.popup_group = "not measured: no popup";
      }

      await chrome.windows.update(win.windowId, { focused: true });
      await chrome.tabs.update(O, { active: true });
      await inv.sleep(500);
      const fromC = inv.created.length;
      const fromN = navTargets.length;
      const key = await inv.ask("I10", "cmd-t");
      const tabT = await inv.waitCreated(() => true, 8000, fromC);
      await inv.sleep(1500);
      if (tabT === null) {
        record.cmd_t = `key rc ${key.rc}, no new tab`;
        fails.push("D45: not measured, Cmd+T from uidrive opened no tab");
      } else {
        const nowT = await chrome.tabs.get(tabT.id).catch(() => null);
        const navT = navTargets.slice(fromN).find((n) => n.tabId === tabT.id);
        record.cmd_t = `key rc ${key.rc}, opener=${who(tabT.openerTabId, O)}, nav_target=${navT === undefined ? "none" : who(navT.sourceTabId, O)}, group=${nowT === null || nowT.groupId === -1 ? "none" : nowT.groupId === group ? "the agent group" : nowT.groupId}`;
        if (navT !== undefined && navT.sourceTabId === O) fails.push("D45: Cmd+T fires onCreatedNavigationTarget with the agent tab, so a tab of the person can join the set");
        await inv.closeTab(tabT.id);
      }
      detail.navTargets = navTargets;
      return inv.done("I10", record, fails, detail);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I11`: The stop-agent shortcut and the toolbar menu

Decisions D24 and D25, and the T18 gate (spec 17.3, Stop, item 1). Page: `m2/empty.html`. Runs on the test copy (`ext-inv`, see above). The product makes the menu item `stop-agent` at each worker start, and its title follows the stop state (D24): "Stop agent" while the agent runs, and "Resume agent" while it is stopped.

1. `chrome.commands.getAll()` gives the shortcut that Chrome gave `stop-agent` on the scratch profile, where no other extension asked for it.
2. `stop-key`: `uidrive` sends Control+Shift+S to the scratch Chrome. Does `chrome.commands.onCommand` fire? The product then stops the agent.
3. `uidrive press --action AXShowMenu` on the toolbar button (pinned by `run.sh`), and a read of the item by the title of the stop state after the key. A fired command stopped the agent, so the snippet asks for `action-menu-stopped` ("Resume agent") and then `resume-item`. With no command it asks for `action-menu` ("Stop agent") and then `stop-item`. `title` is the title that it reads for, also when `item=no`. Does `chrome.contextMenus.onClicked` fire? A press of "Resume agent" resumes the agent (D24).

Checks: the shortcut is set, the key fires the command, and the menu item shows with the title of the stop state and fires.

Record: `I11` | D24, D25, T18 | copy=ext-inv; shortcut=<text|empty|no command>; key=<rc>; command=<fired|none>; title=<Stop agent|Resume agent>; menu=<rc>; item=<yes|no>; item_press=<rc>; menu_click=<fired|none>

Live facts:

- 2026-11-17, Chrome 157.0.8103.79, kit 4071b4f (before #138): the row was `verified`. The seam of the test copy made the item, with the title "Stop agent" in each state.
- 2026-11-20, Chrome 158.0.8127.36, the INV rerun at the gate on 8ae148f: the row was `failed` with `item=no`. The shortcut was `⌃⇧S`, the key fired the command, and `AXShowMenu` opened the menu (rc 0). The menu had the items "Local Browser Agent", "Resume agent", "This Can Read and Change Site Data", "Remove from Chrome", "Unpin", "Open Side Panel", "Manage Extension", "View Web Permissions", and "Inspect Popup", and no "Stop agent". The cause was in the kit, not in Chrome: since #138 the product owns the item, the stop key changed its title to "Resume agent" (D24), and the kit read "Stop agent". The press and `contextMenus.onClicked` were not measured (#207).
- 2026-11-21, Chrome 158.0.8127.36, the run of record of #207: `INV2_ONLY="I11" make investigate-m2` on b06add9, beside the real Chrome. The preflight passed, and the row was `verified`: `shortcut=⌃⇧S; key=0; command=fired; title=Resume agent; menu=0; item=yes; item_press=0; menu_click=fired`. After the key, `AXShowMenu` opened the menu, the read found one item "Resume agent" (an AXMenuItem), and `AXPress` on it fired `chrome.contextMenus.onClicked` with `stop-agent`. `END` passed: the pids of the real Chrome were the same before and after the run.

```js snippet=i11
(async () => {
  return inv.item(170000, async () => {
    const fails = [];
    const windows = [];
    const record = { copy: "ext-inv" };
    const fired = [];
    const clicks = [];
    chrome.commands.onCommand.addListener((name) => fired.push(name));
    chrome.contextMenus.onClicked.addListener((info) => clicks.push(info.menuItemId));
    try {
      const all = await chrome.commands.getAll();
      const command = all.find((c) => c.name === "stop-agent");
      record.shortcut = command === undefined ? "no command" : command.shortcut || "empty";
      if (command === undefined || !command.shortcut) fails.push("D25: Chrome did not set the stop-agent shortcut on a clean profile");
      const win = await inv.openWindow(inv.page("empty", "?i11=1"));
      windows.push(win.windowId);
      const key = await inv.ask("I11", "stop-key");
      await inv.sleep(1500);
      record.key = String(key.rc);
      record.command = fired.includes("stop-agent") ? "fired" : "none";
      if (record.command !== "fired") fails.push("T18: the stop-agent command does not fire on the key from uidrive");
      // The item has the title of the stop state (D24): the key stopped the agent if the
      // command fired.
      const stopped = record.command === "fired";
      record.title = stopped ? "Resume agent" : "Stop agent";
      const menu = await inv.ask("I11", stopped ? "action-menu-stopped" : "action-menu");
      record.menu = String(menu.rc);
      record.item = inv.answer(menu, "item");
      if (menu.item === "yes") {
        const press = await inv.ask("I11", stopped ? "resume-item" : "stop-item");
        record.item_press = String(press.rc);
        await inv.sleep(1500);
      } else {
        record.item_press = "not run";
        await inv.ask("I11", "escape");
      }
      record.menu_click = clicks.includes("stop-agent") ? "fired" : "none";
      if (menu.item !== "yes") fails.push(`T18: the toolbar menu from AXShowMenu has no ${record.title} item`);
      else if (record.menu_click !== "fired") fails.push(`T18: a press of ${record.title} in the toolbar menu does not fire contextMenus.onClicked`);
      return inv.done("I11", record, fails);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```

## `I12`: A page-visible trace of Page.enable, and the enable column

Decision D5 (spec 17.3, Dialogs, and spec 12.5). Page: `m2/click.html`.

1. The page gets a detector by `Runtime.evaluate`: every 100 ms it logs an `Error` with a `stack` getter through `console.debug`, a known test for a client that reads the console, and it counts the calls of the getter. A snapshot also reads the count of window properties, `navigator.webdriver`, `visibilityState`, `hasFocus()`, and the count of performance entries. Two snapshots before, one after `Page.enable`, and, as the positive control, one after `Runtime.enable`, which the product never sends. Getter calls count as a trace of `Page.enable` only when none came between the two snapshots before it. If the control gives no getter call, the detector cannot see a client in this Chrome, and the row says so.
2. The enable column of spec 18.1: on a new tab with no `enable` of any domain, each command of the M2.1 rows of 18.1 once, with its reply.

Checks: `Page.enable` changes no value of the snapshot.

Record: `I12` | D5, 18.1 | before=<snapshot>; after_page_enable=<snapshot>; after_runtime_enable=<snapshot>; page_enable_trace=<yes|no>; control=<text>; no_enable=<command:reply, ...>

```js snippet=i12
(async () => {
  return inv.item(110000, async () => {
    const fails = [];
    const detail = {};
    const windows = [];
    const record = {};
    const DETECT = `(() => {
      window.__det = { hits: 0 };
      const probe = () => {
        const e = new Error("lba");
        Object.defineProperty(e, "stack", { get() { window.__det.hits++; return ""; } });
        console.debug(e);
      };
      window.__det.timer = setInterval(probe, 100);
      return true;
    })()`;
    const SNAP = `({ hits: window.__det.hits, props: Object.getOwnPropertyNames(window).length,
      webdriver: navigator.webdriver, vis: document.visibilityState, focus: document.hasFocus(),
      entries: performance.getEntries().length })`;
    const text = (s) => `hits=${s.hits},props=${s.props},webdriver=${s.webdriver},vis=${s.vis},focus=${s.focus},entries=${s.entries}`;
    try {
      const win = await inv.openWindow(inv.page("click", "?i12=trace"));
      windows.push(win.windowId);
      const t = inv.top(win.tabId);
      await inv.attach(win.tabId);
      await inv.evalIn(t, DETECT);
      await inv.sleep(1000);
      const s0 = await inv.evalIn(t, SNAP);
      await inv.sleep(1000);
      const s0b = await inv.evalIn(t, SNAP);
      const pageEnable = await inv.timed(inv.send(t, "Page.enable"), 3000);
      await inv.sleep(1500);
      const s1 = await inv.evalIn(t, SNAP);
      const runtimeEnable = await inv.timed(inv.send(t, "Runtime.enable"), 3000);
      await inv.sleep(1500);
      const s2 = await inv.evalIn(t, SNAP);
      await inv.timed(inv.send(t, "Runtime.disable"), 3000);
      record.before = text(s0b);
      record.after_page_enable = `${text(s1)} (Page.enable ${inv.brief(pageEnable)})`;
      record.after_runtime_enable = `${text(s2)} (Runtime.enable ${inv.brief(runtimeEnable)})`;
      const changed = ["props", "webdriver", "vis", "focus", "entries"].filter((key) => s1[key] !== s0b[key]);
      // A detector that counted calls before Page.enable already sees a client, so a new
      // call after it says nothing about Page.enable.
      const drift = s0b.hits > s0.hits;
      if (!drift && s1.hits > s0b.hits) changed.unshift("hits");
      record.page_enable_trace = changed.length === 0 ? "no" : `yes: ${changed.join(",")}`;
      if (drift) record.control = `not measured: the detector counted ${s0b.hits - s0.hits} getter calls before Page.enable`;
      else record.control = s2.hits > s1.hits ? `the detector sees Runtime.enable (${s2.hits - s1.hits} getter calls)` : "the detector saw no client in this Chrome, so no trace is weak evidence";
      if (changed.length > 0) fails.push(`D5: Page.enable leaves a trace that a page can see: ${changed.join(", ")}`);
      detail.snapshots = { s0, s0b, s1, s2 };

      const E = await inv.openTab(inv.page("click", "?i12=enable"), { windowId: win.windowId });
      const e = inv.top(E);
      await inv.attach(E);
      const cmds = [];
      const run = async (name, fn) => {
        const reply = await inv.timed(fn(), 3000);
        cmds.push(`${name}:${reply.ok ? "ok" : reply.done ? `error ${reply.error}` : "pending"}`);
        return reply;
      };
      const tree = await run("Accessibility.getFullAXTree", () => inv.send(e, "Accessibility.getFullAXTree"));
      const nodes = tree.ok ? tree.value.nodes : [];
      const press = inv.axFind(nodes, "button", "Press me")?.backendDOMNodeId;
      const name = inv.axFind(nodes, "textbox", "Name")?.backendDOMNodeId;
      const box = await run("DOM.getBoxModel", () => inv.boxCenter(e, press));
      await run("DOM.describeNode", () => inv.send(e, "DOM.describeNode", { backendNodeId: press }));
      await run("DOM.scrollIntoViewIfNeeded", () => inv.send(e, "DOM.scrollIntoViewIfNeeded", { backendNodeId: press }));
      await run("DOM.getNodeForLocation", () => inv.send(e, "DOM.getNodeForLocation", { x: Math.round(box.value?.x ?? 10), y: Math.round(box.value?.y ?? 10) }));
      await run("DOM.focus", () => inv.send(e, "DOM.focus", { backendNodeId: name }));
      const resolved = await run("DOM.resolveNode", () => inv.send(e, "DOM.resolveNode", { backendNodeId: name }));
      await run("Runtime.callFunctionOn", () => inv.send(e, "Runtime.callFunctionOn", {
        objectId: resolved.value?.object?.objectId, functionDeclaration: "function () { return this.id; }", returnByValue: true,
      }));
      await run("Page.getLayoutMetrics", () => inv.send(e, "Page.getLayoutMetrics"));
      await run("Page.captureScreenshot", () => inv.send(e, "Page.captureScreenshot", {
        format: "png", fromSurface: true, clip: { x: 0, y: 0, width: 100, height: 100, scale: 1 },
      }));
      await run("Input.dispatchMouseEvent", () => inv.mouse(e, "mouseMoved", 5, 5, { button: "none", buttons: 0 }));
      await run("Input.dispatchKeyEvent", () => inv.send(e, "Input.dispatchKeyEvent", { type: "keyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, text: "a" }));
      await inv.send(e, "Input.dispatchKeyEvent", { type: "keyUp", key: "a", code: "KeyA", windowsVirtualKeyCode: 65 });
      await run("Input.insertText", () => inv.send(e, "Input.insertText", { text: "b" }));
      await run("Emulation.setFocusEmulationEnabled", () => inv.send(e, "Emulation.setFocusEmulationEnabled", { enabled: true }));
      await inv.send(e, "Emulation.setFocusEmulationEnabled", { enabled: false });
      await run("Target.setAutoAttach", () => inv.send(e, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true }));
      await run("Input.setInterceptDrags", () => inv.send(e, "Input.setInterceptDrags", { enabled: true }));
      await inv.send(e, "Input.setInterceptDrags", { enabled: false });
      await run("Input.cancelDragging", () => inv.send(e, "Input.cancelDragging"));
      await run("Page.handleJavaScriptDialog", () => inv.send(e, "Page.handleJavaScriptDialog", { accept: true }));
      record.no_enable = cmds.join(", ");
      return inv.done("I12", record, fails, detail);
    } finally {
      for (const id of windows) await inv.closeWindow(id);
    }
  });
})();
```
