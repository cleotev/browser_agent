# M1 investigation kit

This kit answers the 23 open items of M1 on a scratch Chrome, with no person (spec 17.1, "Gate runs", and `docs/M1_PROJECT_PLAN.md` section 6.1). Gate step G2 runs it once. `$LBA_GATE_OUT/records.md` gets one dated row for each item, and the orchestrator copies the rows into the spec.

Each item below has one section, one `Record:` line, and one run step in `run.sh`. The code is the source of truth. If this file and the code differ, fix this file.

**Status before the first run: unverified.** Before G2 ran, nothing here met a real Chrome. The AX names, the event orders, the transition numbers, and the claim that a host is a direct child of Chrome came from general knowledge or from source. Gate step G2 of M1 first ran this kit on 2026-11-06, on commit 9ba7f8d and Chrome 156.0.8078.80, and spec 17.2 has its records. It ran again on 2026-11-07, on commit 56424be (spec 17.2), and on 2026-11-15, on commit aa8c3dd and Chrome 157.0.8103.78 (`test/acceptance/M1.md`).

## Run

`make investigate` is the only way to a real run. It builds the tools and runs the preflight first. It starts real scratch Chromes beside the user's Chrome, so do not run `run.sh` by hand with no flag.

This kit is gate step G2 of M1. M2.1 has three make targets of its own. `make investigate-m2` runs the M2.1 investigation of spec 17.3 (#123), and `test/investigate/m2/README.md` is its run guide. `make acceptance-m2` runs gate step G1 of M2.1, and `make acceptance-m2-lifecycle` runs gate step G2 of M2.1 after G1. `test/README.md` and `test/gate/README.md` have their details.

These two forms touch no tool, and each needs no `M1_BIN`:

```sh
test/investigate/run.sh --dry-run            # prints each step, and checks this file
test/investigate/run.sh --snippets <dir>     # writes each snippet to <dir>/<name>.js
```

| Variable | Default | Meaning |
|---|---|---|
| `M1_BIN` | none | The folder of `scratch`, `uidrive`, `lba`, `probe`, `server`, and `investigate`. A real run needs it. |
| `INV_HOST_WAIT` | `20` | The seconds to wait for a host process, the end of a host, a server line, a visible height, or a read of the typed tab or of `History`. |
| `INV_QUIT_WAIT` | `15` | The seconds that Chrome has to end after the menu press. |
| `INV_SQLITE` | `/usr/bin/sqlite3` | The `sqlite3` program. |
| `INV_HISTORY_WAIT` | `12` | The seconds that Chrome keeps running after the typed visit, so that it writes `History`. The 10 s commit of `History` is from general knowledge, unverified. |

A run leaves these files in `$LBA_GATE_OUT`:

| Path | What it is |
|---|---|
| `records.md` | The rows. |
| `evidence/` | Results, reports, AX files, and images. A row names the file. `<snippet>.failed` holds the reason of a snippet that threw or gave `ok:false`. |
| `snippets/` | The snippets with the two tokens filled. |
| `server.log` | One JSON line for each request to the test server. |
| `<name>.json`, `<name>.out` | The probe list and output of each step. |
| `audit.jsonl` | A copy of the audit log, from `enable-column`. |

`inv_start` removes `records.md`, `evidence/`, and `snippets/`, and it truncates `server.log`, so no old row, result, or request counts.

## Order of a run

`INV-BIND` comes first and makes a pairing record. Then the debug items run, the `uidrive` items, the proof items, and the local items. `END` is the last step, and it shows that the real Chrome stayed untouched.

| Kind | What runs |
|---|---|
| `debug` | One snippet in the extension worker of a flagged `scratch debug` Chrome. |
| `proof` | A Chrome with no flags, driven by `probe` on `lba mcp`. |
| `uidrive` | The same, with presses or keys in the Chrome window. |
| `local` | No Chrome. |

A page in a flagged run can differ from a normal Chrome, for example in `navigator.webdriver`. The `Kind` column shows which rows came from such a run.

Each snippet gets its own `scratch debug`, because a run cannot last across two calls, and an evaluate past its limit ends that Chrome. So a late snippet costs no other item. The limit is 60 s, and 180 s for `page-text-method`.

## Record form

The columns of `records.md`:

```
| Date | Chrome | ID | Kind | Spec | Status | Record |
```

- `Status` is `verified` or `blocked`.
- `Record` is `k=v; k=v`, at most 800 characters. The fields come from the `Record:` line of the item.
- `Spec` comes from the `Record:` line of the item. A frame step (`INV-BIND`, `END`) shows `-`.

The form of a record line in this file is `` Record: `<id>` | <spec sections> | <k=<what>; k=<what>> ``, at the start of a line.

**One failed item loses no other.** A failed item writes a `blocked` row of the form `BLOCKED: <reason>. <fields so far>`. `m1_step` stops its Chrome, and the run goes on. The run exits 1 at the end if any step is blocked. An item with no row at the exit gets a `blocked` row that says the run stopped first.

**A locked screen stops the live part.** `m1_step` reads the lock with `uidrive check` when an item fails. With the screen locked, the row is `BLOCKED: the screen locked. The step saw: <reason>`, and each later item gets `BLOCKED: not run, the screen locked` with no run. `END` still runs `scratch stop --pass`. `make investigate` holds the display awake for the run. `test/gate/README.md` has both, under "Display hold" and "The lock in a run".

Items that share a snippet share its answer. A throw or `ok:false` blocks each of them with the one reason and no new Chrome. Only a run with no result line, which is a transport fault, gets a new try from the next item.

**A row holds no guess.** A value that the run could not measure prints `not measured: <reason>`. An empty value and a `null` from a snippet print it too. These fields are fixed text of the kit, not measures: `position`, `images`, `reads`, `file`, `note`, `moves`, `drag`, `method`, `first_tool`, and `profiles`. `first_tool` and `profiles` state what the step does: it makes no call before the host, and it asks for two profiles.

**A finding is not a failure.** If the code uses a method and the measure picks another, or a field leaks, the status stays `verified`, the row has `DEFECT=<what>`, and a `NOTE DEFECT <id>: ...` line prints. The exit code does not change. The gate files the defect.

`navigate-method` and `page-text-method` read the method of the code from `extension/src/nav_method.ts` and `extension/src/tools/pageText.ts`. If no method is found there, the row has `code=not measured: <why>` and is blocked.

## Snippets

A snippet is a fence of the form ```` ```js snippet=<name> ````. `run.sh` checks these rules before any step:

- Each snippet of the table in `run.sh` has one fence, and each fence has a user.
- The first code line starts `(async () => {` or `(() => {`, and the last line is `})();`. A `.js` file passes `node --check` with a top-level `return`, and `Runtime.evaluate` refuses it.
- `__LBA_BASE__` and `__LBA_CLOSED__` sit in string literals, so the raw text passes `node --check`.

Each snippet returns `{ok:true, records:{<id>:{...}}, detail:{...}}`, and it closes its tabs and detaches in `finally`. `defects`, by id, names a finding. Only the `complete-fires` snippet sends `Page.enable`.

## Prelude

`run.sh` passes this file before each snippet. `scratch debug` waits until the worker has `chrome.debugger` before it evaluates this file (#165), so the prelude has no wait of its own. It sets `globalThis.inv`. `textNames`, `isEditable`, `NOT_EDITABLE`, `TEXT_ROLE`, and `FIELD_ROLES` are copies of `extension/src/tools/pageText.ts`, and two tests compare the role set and the walk. `go` is `Page.navigate` in the typed form of `extension/src/nav_method.ts`, and `errorText` gives the text of a throw. `HIDDEN_DROP` and `FIELDS_DROP` are the one list of `DROP` markers of the snippets. `item` turns a throw or a late snippet into `{ok:false, error, log}`, below the limit of `scratch debug`.

```js snippet=prelude
(() => {
  const BASE = "__LBA_BASE__";
  const CLOSED = "__LBA_CLOSED__";
  const LOAD_MS = 20000;
  const FIELD_ROLES = new Set(["textbox", "searchbox", "combobox", "spinbutton"]);
  const NOT_EDITABLE = new Set([false, "false"]);
  const TEXT_ROLE = "StaticText";
  const HIDDEN_DROP = [
    "LBA-DROP-DISPLAY-NONE", "LBA-DROP-HIDDEN-INPUT", "LBA-DROP-PASSWORD", "LBA-DROP-TEXT-INPUT", "LBA-DROP-TEXTAREA",
    "LBA-DROP-STYLE-DISPLAY", "LBA-DROP-STYLE-VISIBILITY", "LBA-DROP-CONTENTEDITABLE", "8675309", "2187",
  ];
  const FIELDS_DROP = [
    "LBA-DROP-SEARCH", "LBA-DROP-COMBO-ROLE", "LBA-DROP-COMBO-LIST", "LBA-DROP-SELECT", "LBA-DROP-CE-PLAIN", "LBA-DROP-CE-ROLE",
  ];

  const yesNo = (flag) => (flag ? "yes" : "no");
  const errorText = (thrown) => String(thrown?.message ?? thrown);
  const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
  const send = (tabId, method, params) => chrome.debugger.sendCommand({ tabId }, method, params);
  const go = (tabId, url) => send(tabId, "Page.navigate", { url, transitionType: "typed" });
  const attach = (tabId) => chrome.debugger.attach({ tabId }, "1.3");

  const detach = async (tabId) => {
    try {
      await chrome.debugger.detach({ tabId });
    } catch {
      // It ended first.
    }
  };

  // The status of a new tab is read by a poll, so a complete cannot pass unseen.
  const openTab = async (url, { active = true, windowId, ms = LOAD_MS } = {}) => {
    const { id } = await chrome.tabs.create({ url, active, windowId });
    for (const end = Date.now() + ms; Date.now() < end; await sleep(100)) {
      const tab = await chrome.tabs.get(id);
      if (tab.status === "complete" && !tab.pendingUrl) return id;
    }
    await chrome.tabs.remove(id);
    throw new Error(`no complete for ${url} in ${ms} ms`);
  };

  const closeTab = async (tabId) => {
    await detach(tabId);
    try {
      await chrome.tabs.remove(tabId);
    } catch {
      // It is gone.
    }
  };

  // The listener goes on first, because a complete can come before the reply.
  const nextComplete = async (tabId, start, ms = LOAD_MS) => {
    let stop = () => {};
    const seen = new Promise((resolve, reject) => {
      const listener = (id, change) => {
        if (id === tabId && change.status === "complete") resolve();
      };
      const timer = setTimeout(() => reject(new Error(`no complete in ${ms} ms`)), ms);
      chrome.tabs.onUpdated.addListener(listener);
      stop = () => {
        clearTimeout(timer);
        chrome.tabs.onUpdated.removeListener(listener);
      };
    });
    seen.catch(() => {});
    try {
      const value = await start();
      await seen;
      return value;
    } finally {
      stop();
    }
  };

  const evalIn = async (tabId, expression) => {
    const reply = await send(tabId, "Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
    if (reply.exceptionDetails) throw new Error(reply.exceptionDetails.text);
    return reply.result.value;
  };

  const listen = (event, name, log) => {
    const listener = (...args) => log.push({ name, args });
    event.addListener(listener);
    return () => event.removeListener(listener);
  };

  // The same check as isEditable in pageText.ts.
  const isEditable = (node) => {
    const { properties } = node;
    if (properties === undefined) return false;
    if (!Array.isArray(properties)) return true;
    return properties.some((property) => property?.name === "editable" && !NOT_EDITABLE.has(property.value?.value));
  };

  // The same walk as textNames in pageText.ts. No snippet reads a skip, so `onSkip` has a default.
  const textNames = (nodes, onSkip = () => {}) => {
    const byId = new Map(nodes.map((node) => [node.nodeId, node]));
    const root = nodes.find((node) => node.parentId === undefined);
    const stack = root === undefined ? [] : [root];
    const names = [];
    for (let node = stack.pop(); node !== undefined; node = stack.pop()) {
      if (FIELD_ROLES.has(node.role?.value) || isEditable(node)) {
        onSkip(node);
        continue;
      }
      const name = node.name?.value;
      const isText = !node.ignored && node.role?.value === TEXT_ROLE;
      if (isText && typeof name === "string" && name.trim() !== "") names.push(name);
      const childIds = node.childIds ?? [];
      for (let index = childIds.length - 1; index >= 0; index--) {
        const child = byId.get(childIds[index]);
        if (child !== undefined) stack.push(child);
      }
    }
    return names;
  };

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

  globalThis.inv = {
    BASE, CLOSED, FIELD_ROLES, HIDDEN_DROP, FIELDS_DROP, yesNo, errorText, sleep, send, go, attach, detach, openTab,
    closeTab, nextComplete, evalIn, listen, textNames, item,
  };
  return true;
})();
```

# The eight items

The method of each comes from `docs/M1_PROJECT_PLAN.md` section 6.1.

## `debugger-bar`: Record the debugger bar and a press of Cancel

Record the bar text, its position, the effect on `innerHeight`, and the `canceled_by_user` detach after a click on Cancel.

1. `tab_open` loads `viewport.html?run=bar`, and the page reports `innerHeight` to the server log. `cmd+9` brings the tab to the front.
2. `page_text` attaches, and the bar opens. `uidrive` waits for the Cancel button, saves `evidence/bar-on.ax`, and takes `evidence/bar-on.png`.
3. Cancel is pressed. `evidence/bar-off.ax` and `evidence/bar-off.png` follow.
4. `browser_status` must carry a `debugger_detached` event with `canceled_by_user`, and the next `page_text` must give the code `debugger_detached`.

`uidrive read` prints no position, so the G2 subagent reads the position from `bar-on.png`.

Only lines with `vis=visible` count, because the load line of a background tab has another height. `inner_before` is the first such line, `inner_after` the lowest, and `inner_end` the last, because the page reports a resize when the bar opens and again when it closes. `inner_delta` is `inner_before` minus `inner_after`. If the first and last lines differ, the tab came to the front late, so `inner_before` and `inner_delta` print `not measured`. If each line has the same height, no line shows the bar, so `inner_after` prints `not measured` too. The step waits for a first visible line before the bar opens.

Failure: no Cancel button saves `evidence/bar-no-cancel.ax` and blocks.

Fallback: with no visible line the tab stayed in the back. Snippet `bar-height` then runs in a flagged Chrome, and the row has `inner_source=flagged`.

Record: `debugger-bar` | 12.1 | bar_text=<text|not measured: why>; position=<read from bar-on.png>; inner_before=<px|not measured: why>; inner_after=<px|not measured: why>; inner_end=<px>; inner_delta=<px|not measured: why>; inner_source=<proof|flagged>; detach=<reason>; bar_after_cancel=<yes|no>; images=<paths>

```js snippet=bar-height
(async () => {
  return inv.item(50000, async () => {
    const tab = await inv.openTab(`${inv.BASE}/viewport.html?run=bar-height`, { active: true });
    try {
      await inv.sleep(1000);
      await inv.attach(tab);
      await inv.sleep(2000);
      const inner = await inv.evalIn(tab, "window.innerHeight");
      await inv.detach(tab);
      await inv.sleep(1500);
      return { ok: true, records: { "debugger-bar": {} }, detail: { inner } };
    } finally {
      await inv.closeTab(tab);
    }
  });
})();
```

## `oi4-second-process`: Run a second Chrome process for an open and a closed profile

Run the launch command with Chrome open, for an open profile and for a closed profile. Record the output and the exit code.

`scratch second` is the only second process. It refuses unless a recorded Chrome holds the scratch lock, so the process cannot reach the real Chrome. `Default` is the open case, and `Profile 1` is the closed case. The results are `evidence/oi4-open.result` and `evidence/oi4-closed.result`.

`windows_*` count the lines of `uidrive windows` with `layer=0` and `onscreen=true`. That list also has each hidden window of the pid, and a tooltip or a bubble in another layer. `evidence/windows_before.txt` and `evidence/windows_after.txt` have the whole lists.

Failure: a refused verb, or a process that stayed at the limit, blocks and names the case. A failed window count gives `windows_*=not measured: <why>` and does not block.

Record: `oi4-second-process` | 7.6.1, 12 | open_exit=<n>; open_output=<text>; closed_exit=<n>; closed_output=<text>; windows_before=<on-screen n|not measured: why>; windows_after=<on-screen n|not measured: why>; lock_kept=<yes|no>

## `oi5-wake`: Find what wakes the extension at the start of Chrome

With Chrome closed, run the launch command, and look for the host process and `hello`.

`browser_status` must give `no_browser`. `browser_launch` starts Chrome, and `cc2_adopt` takes its pid. `started: true` with no code means that `onStartup` was the wake.

Fallback: `extension_missing` means that no port opened. The step then presses `cmd+n` and tries `browser_status` three times, then `cmd+t` the same way. `wake=none` blocks.

Each key goes as soon as `uidrive activate` returns, and `activate` waits for the front pid and the key focus (`test/gate/README.md`, "Key focus"). Before #106, a fixed 3 s came between `activate` and the key, also for this new Chrome. That wait is not needed for the start of Chrome: `extension_missing` comes only at the end of the launch window of `browser_launch`, 15 s (`launchWait` in `internal/daemon/lifecycle.go`), so Chrome has run that long before the first key. That a Chrome in front acts on `cmd+n` at once is not read by any check (unverified). A key with no effect gives no hello, and then the next key or `wake=none` follows.

Record: `oi5-wake` | 7.6.3, 12 | status_before=<code>; started=<bool>; hello=<yes|no>; host=<n>; wake=<onStartup|first-window|first-tab|none>

## `navigate-method`: Compare a typed url, Page.navigate, and chrome.tabs.update

Compare a typed URL, `Page.navigate` with `transitionType: "typed"`, and `chrome.tabs.update({url})`, then apply the rule of spec 18, item 9.3. `code` is the method in `extension/src/nav_method.ts`.

The proof part runs on a Chrome with no flags. `uidrive` types `text.html?via=typed` in the address bar, and a `navigate` call goes to `?via=page-navigate-proof`. Chrome runs on for `INV_HISTORY_WAIT` seconds, because it writes `History` late. Chrome stops, and `sqlite3` reads the core type of the typed visit from `History`.

The keys go to the recorded pid by `postToPid` since #73, but the server line shows only that some browser made the request. So `typed_tab` is a safety check: `uidrive list` on the recorded pid must show the typed URL in the address bar and `LBA text` as the title of the web area, and `evidence/nav-typed.ax` keeps the read. It adds no key. The probe cannot make this read, because `tab_list` gives only the tabs of its client, and a Chrome with no flags has no CDP.

The debug part runs the snippet below from `state.html`.

The rule compares `sfu,sfs,ref`, the headers `Sec-Fetch-User`, `Sec-Fetch-Site`, and `Referer`:

| Case | Winner |
|---|---|
| One method matches the typed line. | That method. |
| Both match. | The method of the code. |
| Neither matches. | `tabs-update` if it sends `sfu=?1`, else `page-navigate`, with `diff_12_5=yes`. |

`page_navigate` takes the proof value, and the flagged value if the proof part failed. `flag_effect=yes` means that the two differ, and with no proof line or no flagged line it prints `not measured`. A winner other than `code` gives `DEFECT`, and the gate files it.

Failure: no typed line, or `typed_tab` that is not `yes`, blocks after the other parts ran, so the row keeps their values. With no `typed_tab=yes`, `typed` prints `not measured`, because its server line can be from a prefetch or another browser. `END` still runs. The last line of a `via` value counts, because the address bar can also send a prefetch.

Fallback: an unreadable `History` gives `typed_type=not measured: <why>`, with the `sqlite3` error, and `evidence/history.err` keeps it. This is a limit of the row. The transition numbers are from general knowledge, so the row keeps the raw number.

Record: `navigate-method` | 18 item 9.3, 12.5 | code=<method|not measured: why>; typed=<sfu,sfs,ref|not measured: why>; typed_tab=<yes|no|not measured: why>; typed_type=<n|not measured: why>; page_navigate=<sfu,sfs,ref|not measured: why>; page_navigate_type=<t>; tabs_update=<sfu,sfs,ref|not measured: why>; tabs_update_type=<t>; history_keys=<keys>; winner=<method>; diff_12_5=<yes|no>; flag_effect=<yes|no|not measured: why>

```js snippet=navigate-method
(async () => {
  return inv.item(50000, async () => {
    const page = (via) => `${inv.BASE}/text.html?via=${via}`;
    const current = (history) => history.entries[history.currentIndex];
    const first = await inv.openTab(`${inv.BASE}/state.html`);
    const second = await inv.openTab(`${inv.BASE}/state.html`);
    try {
      await inv.attach(first);
      const url = page("page-navigate");
      const reply = await inv.nextComplete(first, () => inv.go(first, url));
      const byPage = await inv.send(first, "Page.getNavigationHistory");
      await inv.nextComplete(second, () => chrome.tabs.update(second, { url: page("tabs-update") }));
      await inv.attach(second);
      const byTabs = await inv.send(second, "Page.getNavigationHistory");
      return {
        ok: true,
        records: {
          "navigate-method": {
            page_navigate_type: current(byPage).transitionType,
            tabs_update_type: current(byTabs).transitionType,
            history_keys: Object.keys(current(byPage)).sort().join(","),
          },
        },
        detail: { reply_keys: Object.keys(reply), byPage, byTabs },
      };
    } finally {
      await inv.closeTab(first);
      await inv.closeTab(second);
    }
  });
})();
```

## `page-text-method`: Compare the AX tree and DOMSnapshot on the test pages and three real pages

Compare `Accessibility.getFullAXTree` and `DOMSnapshot.captureSnapshot` on the test pages and three real pages: text quality, size, hidden-text leaks, and time. Record whether `DOMSnapshot.enable` is necessary. `code` is the method in `extension/src/tools/pageText.ts`.

The test pages are `text`, `state`, `long`, `hidden`, and `fields`. The real pages are `https://example.com/`, `https://www.apache.org/licenses/LICENSE-2.0`, and `https://en.wikipedia.org/wiki/Web_browser`. These URLs are general knowledge, so `real_titles` shows what loaded.

The AX side applies the walk of `textNames`. The snapshot side reads only `nodeValue` of text nodes with a layout entry (spec 17.1, tool detail 8).

- `*_leaks` counts `DROP` markers in the text. `*_lost` counts `KEEP` markers not in the text.
- `order_ok` tells whether `LBA-LONG-P` markers came in order, for AX and for the snapshot.
- `enable_needed` tells whether `captureSnapshot` failed with no `enable` first. The snippet then sends `DOMSnapshot.disable` to capture its error text, which spec 17.1 tool detail 8 predicts.

The winner has fewer leaks plus lost markers. On a tie the method of the code stays. A winner other than `code` gives `DEFECT`. Order and time are for the reader.

Failure: `real_pages` below 3 blocks, and the test-page values stay in the row.

Record: `page-text-method` | 18.1 | code=<method>; winner=<method>; ax_leaks=<n>; snap_leaks=<n>; ax_lost=<n>; snap_lost=<n>; ax_chars=<n>; snap_chars=<n>; ax_ms=<max>; snap_ms=<max>; order_ok=<ax,snap>; enable_needed=<yes|no>; disable_error=<text>; real_pages=<n>/3; real_titles=<titles>

```js snippet=page-text-method
(async () => {
  return inv.item(165000, async (log) => {
    const hiddenKeep = ["LBA-KEEP-VISIBLE", "LBA-KEEP-OFFSCREEN-LEFT", "LBA-KEEP-OFFSCREEN-TOP"];
    const local = [
      { path: "text.html", keep: ["LBA-TEXT-MARKER-7"], drop: [] },
      { path: "state.html", keep: ["webdriver:"], drop: [] },
      { path: "long.html", keep: ["LBA-LONG-START", "LBA-LONG-END"], drop: [] },
      { path: "hidden.html", keep: hiddenKeep, drop: inv.HIDDEN_DROP },
      { path: "fields.html", keep: ["LBA-KEEP-FIELDS"], drop: inv.FIELDS_DROP },
    ];
    const pages = [
      ...local.map((page) => ({ ...page, url: `${inv.BASE}/${page.path}`, real: false })),
      ...["https://example.com/", "https://www.apache.org/licenses/LICENSE-2.0", "https://en.wikipedia.org/wiki/Web_browser"]
        .map((url) => ({ url, keep: [], drop: [], real: true })),
    ];
    const snapshotText = (reply) => {
      const texts = [];
      for (const doc of reply.documents) {
        const laidOut = new Set(doc.layout.nodeIndex);
        doc.nodes.nodeType.forEach((type, index) => {
          const at = doc.nodes.nodeValue[index];
          if (type !== 3 || !laidOut.has(index) || at < 0) return;
          const text = reply.strings[at];
          if (text.trim() !== "") texts.push(text);
        });
      }
      return texts.join("\n");
    };
    const inOrder = (text) => {
      const seen = text.match(/LBA-LONG-P[0-9]+/g) ?? [];
      return inv.yesNo(seen.length > 0 && seen.every((marker, index) => index === 0 || seen[index - 1] < marker));
    };
    const count = (text, page) => ({
      leaks: page.drop.filter((marker) => text.includes(marker)).length,
      lost: page.keep.filter((marker) => !text.includes(marker)).length,
    });
    const timed = async (fn) => {
      const begin = performance.now();
      const value = await fn();
      return [value, Math.round(performance.now() - begin)];
    };

    const total = { ax_leaks: 0, snap_leaks: 0, ax_lost: 0, snap_lost: 0, ax_chars: 0, snap_chars: 0, ax_ms: 0, snap_ms: 0 };
    const order = { ax: "no", snap: "no" };
    const titles = [];
    const rows = [];
    let enableNeeded;
    let disableError = "none";
    let enabled = false;
    let realPages = 0;

    const read = async (page) => {
      const tab = await inv.openTab(page.url);
      try {
        await inv.attach(tab);
        const [ax, axMs] = await timed(() => inv.send(tab, "Accessibility.getFullAXTree"));
        const capture = () => inv.send(tab, "DOMSnapshot.captureSnapshot", { computedStyles: [] });
        if (enableNeeded === undefined) {
          try {
            await capture();
            enableNeeded = "no";
            await inv.send(tab, "DOMSnapshot.disable").catch((thrown) => {
              disableError = inv.errorText(thrown);
            });
          } catch (thrown) {
            enableNeeded = "yes";
            log.push({ capture_with_no_enable: inv.errorText(thrown) });
            await inv.send(tab, "DOMSnapshot.enable");
            enabled = true;
          }
        } else if (enabled) {
          await inv.send(tab, "DOMSnapshot.enable");
        }
        const [snap, snapMs] = await timed(capture);
        const axText = inv.textNames(ax.nodes ?? []).join("\n");
        const snapText = snapshotText(snap);
        const axCount = count(axText, page);
        const snapCount = count(snapText, page);
        total.ax_leaks += axCount.leaks;
        total.snap_leaks += snapCount.leaks;
        total.ax_lost += axCount.lost;
        total.snap_lost += snapCount.lost;
        total.ax_chars += axText.length;
        total.snap_chars += snapText.length;
        total.ax_ms = Math.max(total.ax_ms, axMs);
        total.snap_ms = Math.max(total.snap_ms, snapMs);
        if (page.path === "long.html") {
          order.ax = inOrder(axText);
          order.snap = inOrder(snapText);
        }
        rows.push({ url: page.url, axMs, snapMs, axChars: axText.length, snapChars: snapText.length, axCount, snapCount });
        if (page.real) {
          const { title } = await chrome.tabs.get(tab);
          titles.push(title);
          if (!snap.strings[snap.documents[0].documentURL].startsWith("chrome-error:")) realPages++;
        }
      } finally {
        await inv.closeTab(tab);
      }
    };

    for (const page of pages) {
      try {
        await read(page);
      } catch (thrown) {
        if (!page.real) throw thrown;
        log.push({ url: page.url, error: inv.errorText(thrown) });
      }
    }
    return {
      ok: true,
      records: {
        "page-text-method": {
          ...total,
          order_ok: `${order.ax},${order.snap}`,
          enable_needed: enableNeeded,
          disable_error: disableError,
          real_pages: `${realPages}/3`,
          real_titles: titles.join(" / "),
        },
      },
      detail: { rows, log },
    };
  });
})();
```

## `focus-emulation`: Read a background tab before and after focus emulation

On a background tab, read `document.visibilityState`, `document.hasFocus()`, and the frame rate before and after `Emulation.setFocusEmulationEnabled`. This is an input to the hidden-tab decision of M2.

Tab A is `state.html` and tab B is `text.html`, so A is in the back. `fg` reads B, the foreground baseline, because a flagged window may not have the focus of the system. The frame rate is a count of `requestAnimationFrame` calls in one `setTimeout` of 1 s.

Record: `focus-emulation` | 12.5 | fg=<vis,focus,fps>; before=<vis,focus,fps>; after=<vis,focus,fps>; off=<vis,focus,fps>

```js snippet=focus-emulation
(async () => {
  return inv.item(50000, async () => {
    const probe = `new Promise((done) => {
      let frames = 0;
      let on = true;
      const tick = () => { frames++; if (on) requestAnimationFrame(tick); };
      requestAnimationFrame(tick);
      setTimeout(() => { on = false; done(document.visibilityState + "," + document.hasFocus() + "," + frames); }, 1000);
    })`;
    const back = await inv.openTab(`${inv.BASE}/state.html`);
    const front = await inv.openTab(`${inv.BASE}/text.html`);
    try {
      await inv.attach(back);
      await inv.attach(front);
      const fg = await inv.evalIn(front, probe);
      const before = await inv.evalIn(back, probe);
      await inv.send(back, "Emulation.setFocusEmulationEnabled", { enabled: true });
      const after = await inv.evalIn(back, probe);
      await inv.send(back, "Emulation.setFocusEmulationEnabled", { enabled: false });
      const off = await inv.evalIn(back, probe);
      return { ok: true, records: { "focus-emulation": { fg, before, after, off } }, detail: {} };
    } finally {
      await inv.closeTab(front);
      await inv.closeTab(back);
    }
  });
})();
```

## `enable-column`: Read the CDP list of each M1 tool from the audit log

Read the command log for each M1 tool. One list runs each tool with the client name `inv-enable`. The whole audit file of the run counts, so this item runs after each other Chrome item. `investigate enable` reads a copy in `$LBA_GATE_OUT/audit.jsonl` and writes `evidence/enable.txt`.

`note` is a fixed text of the kit, not a measure. In `rows`, a `+` joins the commands of one tool. `cdp: null` on an end line counts as unknown, never as no command.

`investigate enable` has a row for each M1 tool only. If the log has end lines of other tools, one line `other calls=<n>` counts them. Row T20 of G1 of M2.1 (`make acceptance-m2`) checks the commands of each tool, with `m2verdict`. Its client runs `read_page`, `find`, `screenshot`, `wait_for`, a `navigate` with the method `link_click`, and each action of `act`. Then `m2verdict` reads each end line of the audit log of the run. Each command must be in the command row of its tool or action (spec 17.3, CDP, and spec 18.1 for the M1 tools), or be `Page.enable`, `Target.setAutoAttach`, or `Emulation.setFocusEmulationEnabled`, which T20 accepts in any row. No call may send `Runtime.enable`, or another `.enable` than `Page.enable`.

Failure: an M1 tool with only `unknown` lines blocks.

Record: `enable-column` | 18.1 | rows=<tool:cdp:enable,...>; unknown=<tools>; note=<a fixed text: browser_launch has no row in spec 18.1>; file=evidence/enable.txt

## `tool-list-size`: Measure tools/list and project the P0 list

Record the bytes of `tools/list` and the count method. Project the full P0 list from draft schemas. Rule R5 keeps the list under 3,000 tokens, so if the projection is 3,000 tokens or more, report it before M2.

`investigate toolsize` needs no Chrome, and it makes its own root. The report is `evidence/toolsize.txt`. It measures the eight lists of D7 (screenshots, dev_tools, and eval_js), and the two lists with dev_tools and eval_js off keep the line forms of M2.2. Those two are the lists of `lba mcp` and of `lba mcp --screenshots`. `--dev-tools` turns dev_tools on, and the line `eval_js = true` in the config file of its root turns eval_js on, because eval_js has no flag. `bytes` and `tokens` are of the default list, with each switch off, and the report has each list. Each projection adds the drafts of `drafts.json` whose switch is on in its list. The record field `over_budget=yes` starts at 3,000 tokens. It stays `verified`, and a `NOTE REPORT` line prints. The lines of `evidence/toolsize.txt` write the same flag as `over_budget=true` or `over_budget=false`.

Row UC32 of G1 of M2.1 (`make acceptance-m2`) runs `investigate toolsize` again, on the `lba` that the gate run builds, and `m2verdict` reads the report. The row fails if `investigate toolsize` exits with a code that is not 0. It also fails if a `measured` or `projection` line, with the screenshots off or on, is missing or has 3,000 tokens or more, and on a `REPORT before M2` line.

Failure: a missing tool blocks this item only.

Record: `tool-list-size` | 5, 8 | bytes=<n>; tokens=<n>; method=bytes/4; projection_on=<n>; projection_off=<n>; over_budget=<yes|no>

# Live checks

## `onstartup-connect`: A host starts with no tool call

`cc2_start` starts Chrome, and no tool is called. The step waits for a child of Chrome that runs `lba`, then `browser_status` must find the browser.

Failure: `hosts=0` saves `evidence/onstartup-children.txt` and blocks. That the host is a direct child of Chrome is general knowledge.

Record: `onstartup-connect` | 7.6.3, 12 item 5 | host=<n>; s_to_host=<n|not measured: why>; first_tool=none; hello=<yes|no>

## `quit-eof`: The host ends when Chrome ends

A probe holds a daemon open. `uidrive` presses the Quit item of the menu bar, on the pid of the Chrome that this step started. The step polls for the end of Chrome, then polls `kill -0` on the host pid for `host_gone_s`. The next `browser_status` must give `no_browser`.

The host pid gets signal 0 and nothing else. It never reaches `uidrive` or `scratch`.

Fallback: a failed press, or no end in `INV_QUIT_WAIT` seconds, runs `scratch stop`, and the row has `how=sigterm`. A host that stays gives `host_gone_s=never` and `DEFECT`.

Record: `quit-eof` | 17.1 | how=<menu|sigterm>; host_gone_s=<n|never>; daemon_after=<code>

## `event-order`: Order the navigate reply and the load events

The source has no definition of this item, so this kit defines it: the order of the `Page.navigate` reply and the `chrome.tabs.onUpdated` statuses, and what a status read gives at the first `complete`. That is the open sentence of tool detail 3. The second load goes to `slow.html`, so the reply comes before the load ends.

`old_complete=yes` means that a read at the first `complete` still gave the old url.

Record: `event-order` | 17.1 detail 3 | fast=<seq>; slow=<seq>; read_at_complete=<status,url>; old_complete=<yes|no>

```js snippet=event-order
(async () => {
  return inv.item(50000, async () => {
    const tab = await inv.openTab(`${inv.BASE}/text.html`);
    const order = async (url) => {
      const seq = [];
      let first = null;
      const listener = (id, change) => {
        if (id !== tab || change.status === undefined) return;
        seq.push(change.status);
        if (change.status === "complete" && first === null) first = chrome.tabs.get(tab);
      };
      chrome.tabs.onUpdated.addListener(listener);
      try {
        await inv.go(tab, url);
        seq.push("reply");
        for (const end = Date.now() + 15000; Date.now() < end && first === null; await inv.sleep(50));
        await inv.sleep(500);
        const read = first === null ? { status: "none", url: "none" } : await first;
        return { seq: seq.join(">"), status: read.status, url: read.url, old: read.url !== url };
      } finally {
        chrome.tabs.onUpdated.removeListener(listener);
      }
    };
    try {
      await inv.attach(tab);
      const quick = await order(`${inv.BASE}/state.html`);
      const late = await order(`${inv.BASE}/slow.html`);
      return {
        ok: true,
        records: {
          "event-order": {
            fast: quick.seq,
            slow: late.seq,
            read_at_complete: `${late.status},${late.url}`,
            old_complete: inv.yesNo(quick.old || late.old),
          },
        },
        detail: { quick, late },
      };
    } finally {
      await inv.closeTab(tab);
    }
  });
})();
```

## `data-error-text`: Capture what Chrome says to a data url

The daemon refuses `data:` with `bad_args`, so a tool call cannot show this, and only a snippet can. The snippet sends `data:text/html,LBA` by `Page.navigate` and by `chrome.tabs.update`, and it captures each reply or throw. `net_form=yes` means that the text has the form `net::ERR_...`, which `failedLoad` in `nav_method.ts` passes on.

Record: `data-error-text` | 17.1 details 1, 4 | page_navigate=<text>; tabs_update=<text>; url_after=<url>; net_form=<yes|no>

```js snippet=data-error-text
(async () => {
  return inv.item(50000, async () => {
    const url = "data:text/html,LBA";
    const tab = await inv.openTab(`${inv.BASE}/text.html`);
    const answer = async (fn) => {
      try {
        const reply = await fn();
        return reply?.errorText ?? "no error";
      } catch (thrown) {
        return inv.errorText(thrown);
      }
    };
    try {
      await inv.attach(tab);
      const page_navigate = await answer(() => inv.go(tab, url));
      await inv.sleep(1500);
      const tabs_update = await answer(() => chrome.tabs.update(tab, { url }));
      await inv.sleep(1500);
      const { url: url_after } = await chrome.tabs.get(tab);
      const net_form = inv.yesNo(/^net::ERR_[A-Z0-9_]+$/.test(page_navigate));
      return { ok: true, records: { "data-error-text": { page_navigate, tabs_update, url_after, net_form } }, detail: {} };
    } finally {
      await inv.closeTab(tab);
    }
  });
})();
```

## `ax-values`: Read the AX values of each field

The source has no definition of "values", so this kit defines them: for each field, the `role`, `ignored`, top-level `value`, property names, and `StaticText` children. The snippet reads `hidden.html` and `fields.html` and builds a table by marker. It also runs the `textNames` walk and lists the leaks. It returns the records of this item, `ax-search-combobox`, and `ax-editable`, and `evidence/ax-values.result` has the table.

Failure: a leak is a finding, not a block. It gives `verified` with `DEFECT`.

Record: `ax-values` | 17.1 detail 7 | roles=<map>; value_roles=<roles>; password=<bullets|value|none>; date_role=<r>; number_role=<r>; ignored_field_role=<r>; leaks=<markers>

```js snippet=ax-values
(async () => {
  return inv.item(50000, async () => {
    const tree = async (name) => {
      const tab = await inv.openTab(`${inv.BASE}/${name}`);
      try {
        await inv.attach(tab);
        const { nodes = [] } = await inv.send(tab, "Accessibility.getFullAXTree");
        return nodes;
      } finally {
        await inv.closeTab(tab);
      }
    };
    const has = (value, marker) => typeof value === "string" && value.includes(marker);
    const textChildren = (node, byId) => (node.childIds ?? [])
      .map((id) => byId.get(id))
      .filter((child) => child?.role?.value === "StaticText");

    // The field of a marker: the node with the marker in its value, else the nearest
    // field role above the text, else the parent of the text.
    const holderOf = (nodes, marker, byId) => {
      const owner = nodes.find((node) => has(node.value?.value, marker));
      const text = nodes.find((node) => node.role?.value === "StaticText" && has(node.name?.value, marker));
      let holder = owner ?? byId.get(text?.parentId);
      for (let up = holder; owner === undefined && up !== undefined; up = byId.get(up.parentId)) {
        if (inv.FIELD_ROLES.has(up.role?.value)) {
          holder = up;
          break;
        }
      }
      return holder;
    };

    const factsOf = (nodes, marker) => {
      const byId = new Map(nodes.map((node) => [node.nodeId, node]));
      const holder = holderOf(nodes, marker, byId);
      if (holder === undefined) return { role: "absent", ignored: false, value: null, props: [], text: [], editable: false };
      const props = (holder.properties ?? []).map((property) => property.name);
      let editable = false;
      for (let up = holder; up !== undefined; up = byId.get(up.parentId)) {
        if ((up.properties ?? []).some((property) => property.name === "editable")) editable = true;
      }
      return {
        role: holder.role?.value ?? "none",
        ignored: holder.ignored === true,
        value: holder.value?.value ?? null,
        props,
        text: textChildren(holder, byId).map((child) => child.name?.value),
        editable,
      };
    };

    // The whole nodes of a contenteditable and its text, for issue 60. Only the two test
    // pages reach this, so a file of these nodes holds no other page data.
    const rawOf = (nodes, page, marker) => {
      const byId = new Map(nodes.map((node) => [node.nodeId, node]));
      const node = holderOf(nodes, marker, byId) ?? null;
      return { page, marker, node, text_children: node === null ? [] : textChildren(node, byId) };
    };

    const hidden = await tree("hidden.html");
    const fields = await tree("fields.html");
    const table = {};
    for (const marker of inv.HIDDEN_DROP) table[marker] = factsOf(hidden, marker);
    for (const marker of inv.FIELDS_DROP) table[marker] = factsOf(fields, marker);

    const list = (items) => (items.length === 0 ? "none" : items.join(","));
    const walked = [inv.textNames(hidden).join("\n"), inv.textNames(fields).join("\n")];
    const leaked = (markers) => markers.filter((marker) => walked.some((text) => text.includes(marker)));
    const valueRoles = new Set();
    for (const facts of Object.values(table)) {
      if (facts.value !== null) valueRoles.add(facts.role);
    }
    const bullets = hidden.some((node) => /^[•*]+$/.test(String(node.value?.value ?? "")));
    const pass = table["LBA-DROP-PASSWORD"];
    const hiddenLeaks = leaked(inv.HIDDEN_DROP.filter((marker) => marker !== "LBA-DROP-CONTENTEDITABLE"));
    const fieldLeaks = leaked(["LBA-DROP-SEARCH", "LBA-DROP-COMBO-ROLE", "LBA-DROP-COMBO-LIST", "LBA-DROP-SELECT"]);
    const plainLeaks = leaked(["LBA-DROP-CONTENTEDITABLE", "LBA-DROP-CE-PLAIN", "LBA-DROP-CE-ROLE"]);
    const defects = {};
    if (hiddenLeaks.length > 0) defects["ax-values"] = `field text in the walk: ${hiddenLeaks.join(",")}`;
    if (fieldLeaks.length > 0) defects["ax-search-combobox"] = `field text in the walk: ${fieldLeaks.join(",")}`;
    if (plainLeaks.length > 0) defects["ax-editable"] = `field text in the walk: ${plainLeaks.join(",")}`;
    return {
      ok: true,
      records: {
        "ax-values": {
          roles: Object.entries(table).map(([marker, facts]) => `${marker.replace("LBA-DROP-", "")}:${facts.role}`).join(","),
          value_roles: list([...valueRoles]),
          password: pass.value !== null && has(pass.value, "LBA-DROP-PASSWORD") ? "value" : bullets ? "bullets" : "none",
          date_role: table["2187"].role,
          number_role: table["8675309"].role,
          ignored_field_role: table["LBA-DROP-STYLE-VISIBILITY"].role,
          leaks: list(hiddenLeaks),
        },
        "ax-search-combobox": {
          search_role: table["LBA-DROP-SEARCH"].role,
          combo_role: table["LBA-DROP-COMBO-ROLE"].role,
          combo_list_role: table["LBA-DROP-COMBO-LIST"].role,
          select_role: table["LBA-DROP-SELECT"].role,
          leaks: list(fieldLeaks),
          fix_needed: inv.yesNo(fieldLeaks.length > 0),
        },
        "ax-editable": {
          ce_plain_role: table["LBA-DROP-CE-PLAIN"].role,
          ce_plain_editable: inv.yesNo(table["LBA-DROP-CE-PLAIN"].editable),
          ce_role_editable: inv.yesNo(table["LBA-DROP-CE-ROLE"].editable),
          leak_plain: inv.yesNo(plainLeaks.length > 0),
        },
      },
      defects,
      detail: {
        table,
        editable_nodes: [
          rawOf(hidden, "hidden.html", "LBA-DROP-CONTENTEDITABLE"),
          rawOf(fields, "fields.html", "LBA-DROP-CE-PLAIN"),
          rawOf(fields, "fields.html", "LBA-DROP-CE-ROLE"),
        ],
      },
    };
  });
})();
```

## `singleton-exit`: Read the exit codes of the second process

This item reads the two `oi4-*.result` files, so it starts no Chrome.

Failure: no file blocks with "no result from oi4-second-process".

Record: `singleton-exit` | 7.6.1, 12 item 4 | open_exit=<n>; closed_exit=<n>; nonzero=<yes|no>; message=<text>

## `host-per-profile`: Count the hosts of two open profiles

Chrome starts one host process for each port, and a profile with the extension opens one port (`docs/M1_PROJECT_PLAN.md` 6.5, note 1). `Default` runs, `scratch second` opens `Profile 1`, and the step counts the children of Chrome that run `lba`.

Failure: `hosts=0` saves `evidence/hosts-children.txt` and blocks.

Record: `host-per-profile` | M1 plan 6.5 note 1 | profiles=2; hosts=<n>; one_per_profile=<yes|no>

# Group, AX, and profile facts

## `group-move`: Move a tab group to another window through the API

A grouped tab in one new window moves to another new window by `chrome.tabGroups.move` with `index: -1`. The listeners cover `tabGroups` onCreated, onUpdated, onMoved, and onRemoved, and `tabs` onUpdated, onAttached, and onDetached.

This is an API move. A drag by a person belongs to G3.

Record: `group-move` | 17.1 Tabs and groups 2, 3 | same_id=<yes|no>; first_event=<name>; removed_fired=<yes|no>; onupdated_minus1=<yes|no>; final_window_ok=<yes|no>

```js snippet=group-move
(async () => {
  return inv.item(50000, async (log) => {
    const home = await chrome.windows.create({ focused: false, url: `${inv.BASE}/text.html` });
    const away = await chrome.windows.create({ focused: false, url: `${inv.BASE}/state.html` });
    const stops = [];
    try {
      const tab = await inv.openTab(`${inv.BASE}/text.html`, { active: false, windowId: away.id });
      const group = await chrome.tabs.group({ tabIds: [tab], createProperties: { windowId: away.id } });
      await chrome.tabGroups.update(group, { title: "inv-move" });
      stops.push(
        inv.listen(chrome.tabGroups.onCreated, "tabGroups.onCreated", log),
        inv.listen(chrome.tabGroups.onUpdated, "tabGroups.onUpdated", log),
        inv.listen(chrome.tabGroups.onMoved, "tabGroups.onMoved", log),
        inv.listen(chrome.tabGroups.onRemoved, "tabGroups.onRemoved", log),
        inv.listen(chrome.tabs.onUpdated, "tabs.onUpdated", log),
        inv.listen(chrome.tabs.onAttached, "tabs.onAttached", log),
        inv.listen(chrome.tabs.onDetached, "tabs.onDetached", log),
      );
      const moved = await chrome.tabGroups.move(group, { windowId: home.id, index: -1 });
      await inv.sleep(1500);
      const end = await chrome.tabs.get(tab);
      const minus1 = log.some((entry) => entry.name === "tabs.onUpdated" && entry.args[1]?.groupId === -1);
      // A late update of another tab is no part of the move.
      const moves = log.filter((entry) => entry.name !== "tabs.onUpdated" || entry.args[0] === tab);
      return {
        ok: true,
        records: {
          "group-move": {
            same_id: inv.yesNo(moved.id === group),
            first_event: moves[0]?.name ?? "none",
            removed_fired: inv.yesNo(log.some((entry) => entry.name === "tabGroups.onRemoved")),
            onupdated_minus1: inv.yesNo(minus1),
            final_window_ok: inv.yesNo(end.windowId === home.id && end.groupId === moved.id),
          },
        },
        detail: { events: log.map((entry) => entry.name) },
      };
    } finally {
      for (const stop of stops) stop();
      for (const { id } of [home, away]) await chrome.windows.remove(id).catch(() => {});
    }
  });
})();
```

## `tab-replaced`: Discard a tab and look for onReplaced

A background grouped tab with no debugger gets `chrome.tabs.discard`, and a `chrome.tabs.onReplaced` listener looks for a new id. The tab reloads at the end.

`fired=no` is a valid result, limited to this trigger, and the row says so in `trigger`.

Record: `tab-replaced` | 17.1 Tabs and groups | fired=<yes|no>; trigger=tabs.discard; old_id_alive=<yes|no>; new_id=<n|none>

```js snippet=tab-replaced
(async () => {
  return inv.item(50000, async () => {
    const tab = await inv.openTab(`${inv.BASE}/text.html`, { active: false });
    const front = await inv.openTab(`${inv.BASE}/state.html`);
    let added = null;
    const listener = (next, removed) => {
      if (removed === tab) added = next;
    };
    chrome.tabs.onReplaced.addListener(listener);
    try {
      await chrome.tabs.group({ tabIds: [tab] });
      const discarded = await chrome.tabs.discard(tab);
      await inv.sleep(2000);
      const alive = await chrome.tabs.get(tab).then(() => true, () => false);
      const now = added ?? discarded?.id ?? tab;
      await chrome.tabs.reload(now).catch(() => {});
      return {
        ok: true,
        records: {
          "tab-replaced": {
            fired: inv.yesNo(added !== null),
            trigger: "tabs.discard",
            old_id_alive: inv.yesNo(alive),
            new_id: added ?? "none",
          },
        },
        detail: { discarded_id: discarded?.id ?? null },
      };
    } finally {
      chrome.tabs.onReplaced.removeListener(listener);
      await inv.closeTab(added ?? tab);
      await inv.closeTab(front);
    }
  });
})();
```

## `ax-search-combobox`: Read the AX roles of search, combobox, and select fields

`fields.html` holds the fields that `hidden.html` lacks. This item shares the run of `ax-values`.

Failure: as `ax-values`.

Record: `ax-search-combobox` | 17.1 detail 7 | search_role=<r>; combo_role=<r>; combo_list_role=<r>; select_role=<r>; leaks=<markers>; fix_needed=<yes|no>

## `last-active-profiles`: Read the profile keys of Local State

`Default` runs, `scratch second` opens `Profile 1`, and Chrome stops, because it writes the file at its end. The read goes through `m1_scratch_file`, which refuses any home but the scratch home of this run.

Failure: the guard refuses a path outside the scratch home and reads nothing. A missing key shows as `null`, which is a result.

Record: `last-active-profiles` | 7.7.2 | last_used=<dir>; last_active_profiles=<list>; info_cache=<keys>

# Open questions

## `complete-fires`: Look for complete on about:blank, a same-document url, a 204, and back

`chrome.tabs.onUpdated` is logged for 5 s per case: `Page.navigate` to `about:blank`, to `#lba` on a loaded page, and to `/204`, then load A, load B, and go back by `Page.getNavigationHistory` and `Page.navigateToHistoryEntry`.

`Page.enable` runs only here, so a `Page.backForwardCacheNotUsed` event can tell whether the back used the back-forward cache. `bfcache_used=yes` needs a `Page.frameNavigated` of type `BackForwardCacheRestore`. Both names are from general knowledge.

Fallback: the test server sends `Cache-Control: no-store`, which can keep a page out of the cache. If the page was not restored, the pair runs again on `https://example.com/`. If that also fails, the row has `bfcache_used=no`, the reason, and `back_question=open`, so the question stays open.

Record: `complete-fires` | 17.1 details 3, 4 | about_blank=<yes|no>; same_doc=<yes|no>; back=<yes|no>; bfcache_used=<yes|no>; bfcache_reason=<text>; no_content=<errorText,events>; back_question=<open|closed>

```js snippet=complete-fires
(async () => {
  return inv.item(55000, async () => {
    const WATCH_MS = 5000;
    const tab = await inv.openTab(`${inv.BASE}/text.html`);
    const notUsed = [];
    let restored = false;
    const onEvent = (source, method, params) => {
      if (source.tabId !== tab) return;
      if (method === "Page.backForwardCacheNotUsed") {
        notUsed.push(...(params.notRestoredExplanations ?? []).map((reason) => reason.reason));
      }
      if (method === "Page.frameNavigated" && params.type === "BackForwardCacheRestore") restored = true;
    };
    const go = (url) => inv.go(tab, url);
    const watch = async (start) => {
      const statuses = [];
      const listener = (id, change) => {
        if (id === tab && change.status !== undefined) statuses.push(change.status);
      };
      chrome.tabs.onUpdated.addListener(listener);
      try {
        const reply = await start();
        await inv.sleep(WATCH_MS);
        return { reply, statuses };
      } finally {
        chrome.tabs.onUpdated.removeListener(listener);
      }
    };
    const pair = async (first, second) => {
      await inv.nextComplete(tab, () => go(first), 8000);
      await inv.nextComplete(tab, () => go(second), 8000);
      const { currentIndex, entries } = await inv.send(tab, "Page.getNavigationHistory");
      const entryId = entries[currentIndex - 1].id;
      return watch(() => inv.send(tab, "Page.navigateToHistoryEntry", { entryId }));
    };
    chrome.debugger.onEvent.addListener(onEvent);
    try {
      await inv.attach(tab);
      await inv.send(tab, "Page.enable");
      const blank = await watch(() => go("about:blank"));
      await inv.nextComplete(tab, () => go(`${inv.BASE}/text.html`), 8000);
      const sameDoc = await watch(() => go(`${inv.BASE}/text.html#lba`));
      const noContent = await watch(() => go(`${inv.BASE}/204`));
      let back = await pair(`${inv.BASE}/text.html?a=1`, `${inv.BASE}/state.html?b=1`);
      if (!restored) {
        try {
          back = await pair("https://example.com/?a=1", "https://example.com/?b=1");
        } catch (thrown) {
          notUsed.push(`example.com: ${inv.errorText(thrown)}`);
        }
      }
      return {
        ok: true,
        records: {
          "complete-fires": {
            about_blank: inv.yesNo(blank.statuses.includes("complete")),
            same_doc: inv.yesNo(sameDoc.statuses.includes("complete")),
            back: inv.yesNo(back.statuses.includes("complete")),
            bfcache_used: inv.yesNo(restored),
            bfcache_reason: restored ? "none" : [...new Set(notUsed)].join(",") || "no event",
            no_content: `${noContent.reply.errorText ?? "none"},${noContent.statuses.length}`,
            back_question: restored ? "closed" : "open",
          },
        },
        detail: { blank, sameDoc, noContent, back },
      };
    } finally {
      chrome.debugger.onEvent.removeListener(onEvent);
      await inv.closeTab(tab);
    }
  });
})();
```

## `ax-editable`: Read the AX facts of a contenteditable

The spec drops a contenteditable by its `editable` property. This item shares the run of `ax-values`, and `ce_plain_*` reads `fields.html`. `leak_plain` covers the contenteditable fields of `hidden.html` and `fields.html`.

`evidence/ax-editable-nodes.json` is the fixture of issue 60. It has one entry for each contenteditable of the two test pages: `page`, `marker`, the whole AX `node`, and `text_children`, the whole `StaticText` nodes under it. `raw_nodes` names the file, or prints `not measured` if a node or a text child is missing.

Failure: as `ax-values`.

Record: `ax-editable` | 17.1 detail 7 | ce_plain_role=<r>; ce_plain_editable=<yes|no>; ce_role_editable=<yes|no>; leak_plain=<yes|no>; raw_nodes=<path|not measured: why>

## `tab-read-drag`: Read a tab while the API moves it

While `chrome.tabs.move` sends a tab to another window, and again during `chrome.tabGroups.move`, a loop of `chrome.tabs.get` keeps each read. `evidence/tab-read-drag.result` has them under `detail`: `byTab.reads` and `byGroup.reads`, in order, with one entry for each run of equal reads. An entry has `groupId` and `windowId` or `error`, then `count`, `first_ms`, and `last_ms`.

`tabs_move_groupids` and `group_move_groupids` print the same order with no counts, so a `-1` in the middle shows a short gap and a `-1` at the end shows a tab that left its group. `tabs.move` takes the tab out of its group, so `read_min_groupid` can be -1 from that move alone. `group_min_groupid` covers only the group move.

Limit: this is an API move, not a real drag. A drag needs a flagless Chrome and `uidrive drag`, so no drag runs here, and G3 `PULLED-TAB` owns it through `minus1_adopt=`. The row says so in `drag`, and it stays `verified` for the API part.

Record: `tab-read-drag` | 17.1 Tabs and groups 3 | read_min_windowid=<n|not measured: why>; read_min_groupid=<n|not measured: why>; group_min_groupid=<n|not measured: why>; tabs_move_groupids=<id>...|not measured: why; group_move_groupids=<id>...|not measured: why; reads=evidence/tab-read-drag.result; moves=tabs.move,group.move; drag=G3 PULLED-TAB minus1_adopt

```js snippet=tab-read-drag
(async () => {
  return inv.item(50000, async () => {
    const home = await chrome.windows.create({ focused: false, url: `${inv.BASE}/text.html` });
    const away = await chrome.windows.create({ focused: false, url: `${inv.BASE}/state.html` });
    const during = async (tab, move) => {
      const reads = [];
      const begin = Date.now();
      const keep = (entry) => {
        const ms = Date.now() - begin;
        const last = reads.at(-1);
        if (last?.groupId === entry.groupId && last?.windowId === entry.windowId && last?.error === entry.error) {
          last.count++;
          last.last_ms = ms;
        } else {
          reads.push({ ...entry, count: 1, first_ms: ms, last_ms: ms });
        }
      };
      let running = true;
      const loop = (async () => {
        while (running) {
          await chrome.tabs.get(tab).then(
            (read) => keep({ groupId: read.groupId, windowId: read.windowId }),
            (thrown) => keep({ error: inv.errorText(thrown) }),
          );
        }
      })();
      try {
        await move();
        await inv.sleep(300);
      } finally {
        running = false;
        await loop;
      }
      return { reads };
    };
    // An error is no read of an id.
    const good = ({ reads }) => reads.filter((entry) => entry.error === undefined);
    // The groupId of each read, with a repeat dropped.
    const groupIds = (run) => good(run)
      .map((entry) => entry.groupId)
      .filter((id, index, ids) => index === 0 || id !== ids[index - 1])
      .join(">") || "not measured: no read gave a groupId";
    const lowest = (key, ...runs) => {
      const values = runs.flatMap((run) => good(run).map((entry) => entry[key]));
      return values.length > 0 ? Math.min(...values) : "not measured: no read gave a value";
    };
    try {
      const single = await inv.openTab(`${inv.BASE}/text.html`, { active: false, windowId: home.id });
      await chrome.tabs.group({ tabIds: [single], createProperties: { windowId: home.id } });
      const byTab = await during(single, () => chrome.tabs.move(single, { windowId: away.id, index: -1 }));
      const grouped = await inv.openTab(`${inv.BASE}/state.html`, { active: false, windowId: away.id });
      const group = await chrome.tabs.group({ tabIds: [grouped], createProperties: { windowId: away.id } });
      const byGroup = await during(grouped, () => chrome.tabGroups.move(group, { windowId: home.id, index: -1 }));
      return {
        ok: true,
        records: {
          "tab-read-drag": {
            read_min_windowid: lowest("windowId", byTab, byGroup),
            read_min_groupid: lowest("groupId", byTab, byGroup),
            group_min_groupid: lowest("groupId", byGroup),
            tabs_move_groupids: groupIds(byTab),
            group_move_groupids: groupIds(byGroup),
            reads: "evidence/tab-read-drag.result",
            moves: "tabs.move,group.move",
            drag: "G3 PULLED-TAB minus1_adopt",
          },
        },
        detail: { byTab, byGroup },
      };
    } finally {
      for (const { id } of [home, away]) await chrome.windows.remove(id).catch(() => {});
    }
  });
})();
```

## `history-dead-page`: Go back to the history entry of an error page

The snippet loads A, sends `Page.navigate` to a closed loopback port, which gives an error page, loads B, and then sends `Page.navigateToHistoryEntry` back to the error entry. It captures the reply, the events, the url, and the status. `error_text=yes` means that the history reply has `errorText`.

Record: `history-dead-page` | 17.1 detail 4 | reply=<json>; complete=<yes|no>; url_after=<url>; status_after=<s>; error_text=<yes|no>

```js snippet=history-dead-page
(async () => {
  return inv.item(50000, async () => {
    const dead = `http://127.0.0.1:${inv.CLOSED}/`;
    const tab = await inv.openTab(`${inv.BASE}/text.html`);
    const statuses = [];
    const listener = (id, change) => {
      if (id === tab && change.status !== undefined) statuses.push(change.status);
    };
    try {
      await inv.attach(tab);
      const failed = await inv.go(tab, dead);
      await inv.sleep(1500);
      const url = `${inv.BASE}/state.html`;
      await inv.nextComplete(tab, () => inv.go(tab, url));
      const { currentIndex, entries } = await inv.send(tab, "Page.getNavigationHistory");
      const entry = entries.find((candidate) => candidate.url === dead) ?? entries[currentIndex - 1];
      chrome.tabs.onUpdated.addListener(listener);
      const reply = await inv.send(tab, "Page.navigateToHistoryEntry", { entryId: entry.id });
      await inv.sleep(5000);
      const after = await chrome.tabs.get(tab);
      return {
        ok: true,
        records: {
          "history-dead-page": {
            reply: JSON.stringify(reply ?? {}),
            complete: inv.yesNo(statuses.includes("complete")),
            url_after: after.url,
            status_after: after.status,
            error_text: inv.yesNo(reply?.errorText !== undefined),
          },
        },
        detail: { first_reply: failed, statuses, entries },
      };
    } finally {
      chrome.tabs.onUpdated.removeListener(listener);
      await inv.closeTab(tab);
    }
  });
})();
```
