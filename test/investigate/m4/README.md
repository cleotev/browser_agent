# M4 investigation kit

This kit answers the rows J1 to J10 of the M4 investigation (#400, plan decision D4, gate step INV of plan 9.3), and the row J11 of #416, the clipboard read that the person chose after J2 (#528), on scratch Chromes beside the real Chrome, with no model and no person. No research lens of M4 started Chrome, so each "INV" default of plan section 6 comes from Chromium source or from docs. Each row tests one default on Chrome 158, the gate Chrome (D5). One run writes `$LBA_GATE_OUT/records-m4.md`, one dated row for each row of the kit, `verified` or `failed`. A default that the run does not confirm gets an issue with the label `found-by:INV`, against the issue that owns the default, with its fallback. `records-m4.md` in this folder is the copy of the run of record of #400, with the J11 line of the run of #416 after J10, and spec 17.5, "Investigation records", has one line for each row.

Each row below has one section, one `Record:` line, and one start snippet. `run.sh` has the list of rows. The code is the source of truth. If this file and the code differ, fix this file.

## Run

`make investigate-m4` is the only way to a real run. It holds the display awake, runs `make gate-preflight`, builds the tools, and runs `run.sh`. It starts scratch Chromes beside the user's Chrome, so do not run `run.sh` by hand with no flag. The run takes about 8 minutes (27 at worst), takes the keyboard focus for about 5 seconds at its setup, and uses the pasteboard of the computer in J2, J3, and J11 (see [The pasteboard](#the-pasteboard)). No row leaves the computer.

These forms touch no tool and no pasteboard, and each needs no `M1_BIN`:

```sh
GATE_DRY_RUN=1 make investigate-m4               # a dry preflight, then a dry run.sh
test/investigate/m4/run.sh --dry-run             # prints each row, checks this file, runs node --check
test/investigate/m4/run.sh --snippets <dir>      # writes each snippet to <dir>/<name>.js
bash -n test/investigate/m4/run.sh
```

| Variable | Default | Meaning |
|---|---|---|
| `M1_BIN` | none | The folder of `scratch`, `uidrive`, `lba`, `probe`, and `server`. A real run needs it. |
| `INV4_POLL` | `0.3` | The seconds between two reads of the server log. |
| `INV4_ONLY` | empty | The ids of the rows to run, split by spaces, such as `J5 J9`. Each other row gets a failed row that says it did not run. An id that names no row fails the run before any step. A run clears the records and the evidence of the run before it. |

A run leaves these files in `$LBA_GATE_OUT`:

| Path | What it is |
|---|---|
| `records-m4.md` | The 11 rows in the order of the ids, then the line of `END`, then the line of the pasteboard. |
| `evidence/` | For each step `<run>.result` (the whole answer, with `detail`) and `<run>.chunks`, and `<run>.second` for the open step of J2 and of J11. The files of the shell help: `<key>-windows.txt`, `<key>-bubble.ax`, and `wants.log` (each answer). The fields, keys, and fails of each row. |
| `snippets/` | The snippets of this file. |
| `ext-inv4/` | The test copy of the extension (see below). |
| `pages/` | The copy of `test/pages` that the server serves, with `inv4/` for the plan and the answers of the shell help. |
| `server.log` | One JSON line for each request to the test server. |
| `note-link.txt` | The symbolic link to `pages/m4/files/note.txt`, for J7. |
| `pasteboard.saved` | The text of the pasteboard before the first clipboard row, mode 0600. It is there only while it is not put back: a good restore removes it. |

## Order of a run

1. `scratch prepare`, the server with a copy of `test/pages`, the file facts of J7 (the four paths and the SHA-256 of `note.txt`), the test copy (it holds the port of the server), one `scratch setup` of that copy (the setup takes the keyboard focus for about 5 seconds), and `lba register`.
2. The rows J1 to J11, in the order of the list in `run.sh`. Every row is a start row (decision 1 of #400): it has no debug step, and the kit runs no `scratch debug`.
   - A **start** step (`s:<part>`) writes the plan file `pages/inv4/plan.json`, starts a normal scratch Chrome (`scratch start`, with `--profile-directory` as its only flag), serves the shell help, and waits for the result. The boot file of the test copy reads the plan at the worker start and runs the part of the row that it names. The step then writes an idle plan and runs `scratch stop`. A row that decides a design runs in a normal start, because a flagged Chrome can differ (`test/investigate/m2/README.md`, "Order of a run").
   - Only J2 and J11 have two steps. `s:j2+` (`s:j11+`) opens the agent window and keeps that Chrome running. The **open** step `o:j2b` (`o:j11b`) waits 5 s, runs `scratch second` (one more Chrome process with `--profile-directory` as its only flag, which hands off to the running Chrome and opens a window in front, as a person does from the Dock), runs its part on that Chrome, and then stops it.
   - The pasteboard is saved before the first clipboard row that runs (J2, or J3 or J11 with `INV4_ONLY`) and put back after the last one.
3. `END` runs `scratch stop --pass`, which shows that the pids of the real Chrome are the same as before the run. The exit hook puts the pasteboard back if a row did not, and writes `records-m4.md`.

## The test copy

`run.sh` makes `ext-inv4` from the built extension and changes only the copy (decision 6 of #400). `extension/` has none of this:

- `manifest.json` gets `host_permissions` with the one host `http://127.0.0.1/*`, the page server, for the reports of the boot file. The manifest of the product has no host permission, and no other permission is added. `localhost`, the host of the frame of J4 and J5, has no host permission in the copy either. No row is known to depend on the host permission: the clipboard, file access, and the CDP events are not gated by it. The copy has no key `content_security_policy` (#493): the boot file reports through `fetch`.
- `dist/inv4_boot.js` is `inv4_boot.js` of this folder, with the port of the server in its line `const BASE = "..."`.
- `dist/inv4_rows.js` holds the start fences of this file, in the order of the rows. It starts with `import { readClipboard } from "./clipboard_read.js";` and sets `globalThis.inv4_read_clipboard`, so J11 calls the shipped read of the clipboard (#416), the built `extension/src/clipboard_read.ts`. A module worker has no `import()`.
- The copy keeps the permissions of the product, `clipboardRead` and `offscreen` among them, and its `key`, and it holds `offscreen.html` and `dist/offscreen.js`, the page of the read. `run.sh` stops the setup if one of the three files is missing.
- `dist/worker.js` gets `import "./inv4_boot.js";` and `import "./inv4_rows.js";` before its first line.

The copy has no gate tap, no pin of the toolbar button, and no listing of a Downloads folder: no row needs them.

## The boot file

`inv4_boot.js` sets `globalThis.inv4`, which each snippet uses:

- The logs, each entry with `t`, the `Date.now()` of its arrival: `events` (the CDP events of each session, with `tab`, `session` (`""` is the top session), `method`, and `params`). A check reads from a mark (`mark()`), so an old entry never counts. `pick({tab, session, prefix, from, to})` lists the events of one tab, one session (or any), and some method prefixes, and `counts(list)` gives `Method:n,Method:n` or `none`.
- The helpers of the M2.2 boot: `openWindow`, `openTab`, `closeWindow`, `evalIn` (`Runtime.evaluate`, which needs no `Runtime.enable`), `click` and `clickSel` (a CDP click, as `act` does), `typeText`, and `track` and `timed` for a reply that may never come.
- `link(tabId)`: the attach of the product (spec 18.1: each attach sends `Page.enable` and `Target.setAutoAttach`). It attaches, sends `Page.enable` and `Target.setAutoAttach` (`flatten`) on the top session, and the same on each frame session as it comes (`Target.attachedToTarget`). `frames()` lists the live frame sessions, `frame(urlPart, ms)` waits for one by the URL of its target (else by `location.href` of each frame session), and `stop()` detaches.
- `raw(target, method, params, ms)`: the raw path, one `chrome.debugger.sendCommand` on `{tabId}` or `{tabId, sessionId}` with no product call around it, as `rawDisable` and `focusOff` of `extension/src/cdp.ts` send it, with a deadline. Its `at.index` is the mark at the reply. `replyText` gives `{}`-style JSON, `error <text>`, or `no reply in <ms> ms`.
- `evaluate(target, expression, {gesture, timeout, ms})` and `outcome(state, map)`: `Runtime.evaluate` with `returnByValue` and `awaitPromise`, read as `resolved` (with the value, mapped by `map`), `rejected <name>: <message>` (from `exceptionDetails`), `pending`, or `cdp error`.
- `chord(target, code, command)`: one `keyDown` with Meta and `commands: [command]` and no text, and one `keyUp`, as `pressKey` of `extension/src/keys.ts` sends a chord. `focusEmu(target, on)`, `nodeOf(target, selector)` (`DOM.getDocument`, `DOM.querySelector`, `DOM.describeNode`), `navTo`, `reload`, and `capture(target)` (`Page.getLayoutMetrics` and `Page.captureScreenshot` as JPEG of quality 60, as `extension/src/tools/screenshot.ts` takes the view, with the SHA-256 of the image).
- `attempt(fn, ms)` runs one measure with a deadline and never throws, and `blank(keys)` gives a record with each key of the record line in its order. So a CDP error in one measure keeps its text in its own key, and the rest of the row goes on.
- `clipClass(value)`: `lba-inv-clip-1`, `lba-inv-clip-2`, `empty`, or `other`.
- `ask(action, arg)`, the shell help, and its wrappers `pbRead`, `pbWrite`, `bubble`, `logForm`, `waitLog`, and `windowsRead`.
- `row(id, parts)`: each start fence registers the parts of its row.
- The start runner. At each worker start, and at each new window (`chrome.windows.onCreated`, for the open steps of J2 and J11), it reads `inv4/plan.json`. For a plan with the kind `start` it runs the part one time for each run id (a worker that wakes again in the same Chrome finds the id in `chrome.storage.session` and runs nothing), calls an extension API every 5 s so the worker lives through a long wait, and posts the result. The result goes as base64 chunks, each a form post `POST /204?page=inv4&ev=chunk&run=<run>&i=<i>` with the field `d`, so the server log keeps it in `form.d`, and then `GET /204?page=inv4&ev=done&run=<run>&n=<count>`. It also posts `ev=begin` at the start of a part, so a step that gets no result says whether the worker began (decision 5 of #400).

## Shell help

Some rows need an act that only the system can do: a read of the windows or of the AX tree of the scratch Chrome, a key, a read or a write of the pasteboard, or a read of the server log. A snippet asks for one act with a request `GET /204?page=inv4&ev=want&id=<run>&n=<k>&v=<action>&a=<arg>`, which the server logs. `run.sh` reads only the requests of the run of the step that runs, from the log lines of that step, while the step runs. It does the act with `uidrive` on the pid of `scratch start`, so never on the user's Chrome, and answers with the file `pages/inv4/<run>-<k>.json`, which the snippet reads. Every answer has `rc`. The acts are a fixed list, and any other name gets `rc=refused`:

| Action | Arg | What `run.sh` does | Answer |
|---|---|---|---|
| `windows` | none | `uidrive windows` of the scratch pid to `evidence/<key>-windows.txt`. A file panel of Chrome is a window of the Chrome pid. | `rows` (the onscreen rows), `above` (the onscreen rows above layer 0) |
| `key-escape` | none | activate, then `uidrive key escape` | `rc` (3 is the focus guard) |
| `bubble` | none | One full AX list of the scratch pid (`uidrive list` with no select, as `cc1_save_ax`), with the home path and the host name replaced, into `evidence/<key>-bubble.ax`. Then the lines that match the words of a prompt of Chrome itself (`INV4_BUBBLE_RE` of `run.sh`: "wants to", "copied to the clipboard", "clipboard blocked" or "clipboard access", or a button "Allow", "Block", or "Never allow"). | `shown` (`yes`, `no`, `not measured: uidrive list exited with <rc>`, or `not measured: a dark tree` for a list of `CC1_DARK_ROWS` rows or less), `rows`, `nodes` (JSON: at most 10 lines, each cut to 240 characters) |
| `log-form` | marker | The host, the path, and the form of each log line of the step whose path has the marker (letters, digits, dots, hyphens; else `rc=refused`) | `lines` (JSON) |
| `pb-read` | none | Only in a clipboard row (J2, J3, J11), else `rc=refused`. `pbpaste`, compared byte for byte. | `class`: `lba-inv-clip-1`, `lba-inv-clip-2`, `empty`, or `other`; `rc=1` with no class when `pbpaste` fails |
| `pb-write` | `lba-inv-clip-1` or `lba-inv-clip-2` | Only those two texts, only in a clipboard row, and only while the text of the person is saved (else `rc=refused` with `why`). `pbcopy` of the text. | `rc`, `t_ms` |

**The privacy rule.** The text on the pasteboard is never printed, logged, put in an answer, an evidence file, or a record: `pb-read` answers only its class. In the worker, each value that can come from the pasteboard (a `readText` result, the text of a read through the offscreen document, a field value after a paste or a cut) goes through `inv4.clipClass` before it enters a record, a `detail`, or a log, and the raw reply of a read is dropped at once. The line of the restore names no text and no size.

## The pasteboard

A scratch Chrome and the person share the pasteboard of macOS (plan D35). The kit keeps the text of the person through J2, J3, and J11 (decision 4 of #400):

- Before the first clipboard row that runs, the main shell saves the output of `pbpaste` to `$LBA_GATE_OUT/pasteboard.saved` with mode 0600 and prints `PASTEBOARD saved before <id> (mode 0600)`. A failed `pbpaste` leaves nothing saved: each clipboard row is then `BLOCKED: the pasteboard rule (D35): no saved pasteboard`, and no `pb-write` runs.
- Each clipboard row writes only the two fixed texts `lba-inv-clip-1` and `lba-inv-clip-2`, through `pb-write`, which refuses any other text and any write with no saved text.
- After the last clipboard row, whatever its status (a failed check and a blocked step both come back to the loop), the main shell puts the saved text back with `pbcopy`, checks it with `pbpaste`, and removes the file. The line `PASS pasteboard: put back at the end of <id>, ...` goes to the end of `records-m4.md`. A restore that fails prints `FAIL pasteboard: ...`, keeps the file, and makes the run exit 1.
- The exit hook runs the restore again first, before anything else, and it does nothing if the text is already back. While a saved text waits, the hook first runs `scratch stop`, so the Chrome of a row that a signal cut cannot write the pasteboard after the restore. `HUP`, `INT`, and `TERM` exit the main shell (codes 129, 130, 143), so the exit hook runs on a signal too. `INT` (Ctrl-C) reaches the whole process group and acts at once. `TERM` or `HUP` to the main shell acts when the running row ends, at most its limit later, because bash runs the trap after the child. The watcher of the scratch Chrome stops the Chrome of a row that a signal cut. The gaterun rows of M4 do not restore the pasteboard on a signal (`test/acceptance/M4.md`, "Notes for the gate runs"), and this kit does.
- A run that finds a `pasteboard.saved` of an earlier run in its `LBA_GATE_OUT` stops before any row: put the text back with `pbcopy` and remove the file, or use a new `LBA_GATE_OUT`.
- `pbpaste` and `pbcopy` keep only text, as UTF-8 (`LC_ALL=en_US.UTF-8`). With no text on the pasteboard, or an item that is not text (an image, a file), the save is empty and the restore puts back an empty text: a recorded limit of D35, and the line of the restore says "saved: no text".
- Do not copy anything while the run goes: J2, J3, and J11 read the pasteboard and count any other text as `other`.

## Record form

The columns of `records-m4.md`:

```
| Date | Chrome | ID | Kind | Spec | Status | Record |
```

- `Kind` is `start`, or `start+ui` for a start row whose shell help uses `uidrive` (J2, J9, and J11). J3 uses only the pasteboard and the server log, so it is `start`.
- `Spec` comes from the `Record:` line of the row: the decisions that it tests, so that an owner issue finds its record.
- `Status` is `verified` when each step ran and each default check of the row holds, and `failed` when a check does not hold or a step was blocked.
- `Record` is `k=v; k=v`. The fields come from the `Record:` line, from the steps in order. A failed check adds `FAIL=<checks, split by " / ">` and `owner=<issue>`, and prints `NOTE FAIL <id> (<owner>): ...`. A check that starts with `not measured:` says that the row could not measure its default. The exit code does not change for a failed check: the run measured it, and the agent of #400 files the defect.
- A blocked step (a throw, `ok:false`, no result, or the pasteboard rule) has `BLOCKED: <reason>. <fields so far>`, and the run exits 1 at the end.
- A key of the record line that no step gave prints `not measured: the snippet gave no value`, and a key that the part did not reach prints `not measured: the part stopped before this measure`.
- After the rows: the line of `END`, then the line of the pasteboard (`PASS pasteboard: ...`, `FAIL pasteboard: ...`, or `pasteboard: no clipboard row ran, so the kit did not touch it.`).

**The stop rule of D33.** If Chrome refuses the read or the write of J2, does not answer it, resolves a write that never reaches the pasteboard, or shows its own prompt after either, J2 has `D33_STOP=yes`, and the run prints `NOTE D33-STOP`. A refused write is the same case as a refused read (AM30), because its fallback (the permission `clipboardWrite`) also changes R8. Issue #400 then halts before it opens a PR, and the orchestrator asks the person (plan D33). J2 gets no defect issue in that case. Only #416, and so #419 and #420, waits.

The form of a record line in this file is `` Record: `<id>` | <spec> | <k=<what>; k=<what>> ``, at the start of a line. `run.sh` checks that it has three fields split by `" | "`, and that each piece of the third field split by `"; "` starts with a key of letters, digits, and `_` and an `=`. So no description holds `"; "` or `" | "`.

## Snippets

A snippet is a fence of the form ```` ```js snippet=<name> ````. `run.sh` checks these rules before any step, also in a dry run, and the dry run runs `node --check` on each fence and on `inv4_boot.js` when `node` is on the PATH:

- Each row has one section and one record line, each row has its start fence (named by its id in lower case, such as `j3`), and each fence has a user. A row with a debug step is a fault: the kit has none.
- The first code line starts `(async () => {` or `(() => {`, and the last line is `})();`. No line starts with `return` at the first column.

A start fence calls `inv4.row("<id>", {<part>: async (plan, log) => ...})`, and each part returns `inv4.done(id, record, fails, detail)`: `{ok:true, records:{<id>:{...}}, fails:{<id>:[...]}, detail:{...}}`. A `fails` entry names a default that the run did not confirm. Each part detaches and closes its windows in `finally`, and it puts no value of the pasteboard anywhere but through `inv4.clipClass`.

## Live runs

**2026-12-03, Chrome 158.0.8127.108, beside the real Chrome.** The run of record was `make investigate-m4` on commit 9d78cfd, from 02:08:19Z to 02:10:30Z of 2026-12-04 (the records have the local date): the preflight passed, 7 rows `verified`, 3 rows `failed` (J2 with `D33_STOP=yes` and no defect issue, J6 with #526, and J10 with #527), `END` passed, the pasteboard line was `PASS pasteboard: put back at the end of J3, ...` with "saved: no text", and make exited 0 after 131 s. The pid of the real Chrome, the SHA-256 of `pbpaste`, and `git status --short extension` (empty) were the same before and after the run. `records-m4.md` in this folder is the byte copy of its `records-m4.md`, and spec 17.5, "Investigation records", has the facts. J2 stopped by the rule of D33, so #400 halts before its PR, and the orchestrator asks the person.

An earlier run of that day, on ea8eaae (123 s, the same statuses), fixed the kit:

- J10 said "the loop did not stop", although the reply of the loop came after 1,005 ms: the reply was a CDP error, not `exceptionDetails`. Now (9d78cfd) the fail names the error and its time ("gave <error> after <ms> ms, not exceptionDetails"), and J10 records `after_loop` (the title once more, after the loop) and `fallback_loop` (the loop inside `Runtime.enable` and `Runtime.disable`), the measure of the fallback of D18.

The stop check of the pasteboard ran after the run of record, in a new `LBA_GATE_OUT`. A marker text went on the pasteboard first. Then `INV4_ONLY=J3 make investigate-m4` ran, and SIGINT went to the two `run.sh` processes after the first `pb-write` of J3, when the pasteboard held a test text. `run.sh` exited 130 (make 2). J3 was `failed` with `BLOCKED: the run stopped before this row`, the 9 other rows said `not run: INV4_ONLY is J3`, and the last line was `PASS pasteboard: put back at the exit, the same text as before the first clipboard row`. `pbpaste` gave the marker again, no scratch Chrome was left, the pid of the real Chrome was the same, and no `pasteboard.saved` was left.

After the review fixes (ec64766) and the simplify pass (f1bbbe9), a confirmation run on f1bbbe9 (126 s) gave the same 10 statuses, the same fails, END, and the pasteboard line.

The evidence of the four runs is in `lba-gate-evidence/m4/`: `trial-400-20261204T020819Z/` (the run of record), `trial-400-20261204T020408Z/` (the earlier run), `trial-400-j3-20261204T021041Z/` (the stop check), and `trial-400-20261204T023735Z-final/` (the confirmation run). A command line in this section must not use the banned words of `test/gate/static_test.go`.

**2026-12-04, Chrome 158.0.8127.108, J11 (#416).** `INV4_ONLY=J11 make investigate-m4` on commit f03acdf, with `LBA_GATE_OUT` at `~/lba-gate-evidence/m4/trial-416-20261204T091634Z/`, from 09:16:34Z, about 30 s: the preflight passed, J11 `verified`, `END` passed, the pasteboard line was `PASS pasteboard: put back at the end of J11, ...` with "saved: no text", and make exited 0. The SHA-1 of `pbpaste` and `git status --short extension` (empty) were the same before and after the run. Both reads through the offscreen document resolved with `ok true` and the fixed text on the pasteboard (27 ms, then 11 ms), with no bubble, the window of the person in front before and after the reads, no debugger on the agent tab, and no offscreen document before or after. The J11 line of `records-m4.md` in this folder is the line of that run. A copy of the evidence is in `lba-gate-evidence/m4/` of the share.

An earlier J11 run of that day, with `LBA_GATE_OUT` on the share (`/Volumes/My Shared Files/...`), was `BLOCKED: no result of J11-j11b-... in 150 s`: `run.sh` read the server log of the share late, so it saw the done of j11 about 2 minutes after the worker sent it and answered no request of the shell help of j11b. Keep `LBA_GATE_OUT` on the local disk, as the run of record of #400 did, and copy the evidence to the share after the run.

# The rows

## `J1`: The console replay of Runtime.enable and Log.enable

Question Q1 (research). Decision D19. Owner #405. Page: `m4/console.html` (at load, in order: `console.error("lba-console-load-error")`, `console.log("lba-console-info")`, a `console.error` of 516 characters from `lba-console-long-` to `lba-console-tail`, and a `setTimeout` that throws `Error("lba-console-throw")`).

**Default.** `Runtime.enable` sends again, as `Runtime.consoleAPICalled` and `Runtime.exceptionThrown`, the console messages and the exceptions that came before it, until a navigation. `Log.enable` sends again the entries collected so far as `Log.entryAdded` (chrome-apis 4, 5).

**Steps.**

1. Open the page, wait 2 s, and `link` the tab. J1 reads only the top session.
2. One measure of an enable: the events of the top session from the send to the reply ("before the reply"), and in 500 ms after it, each with its method, type, text, URL path, and timestamp. The record shortens the long message to `long(<length>)`, and `detail` has the whole lists.
3. `Runtime.enable`, then `Runtime.disable`. `Log.enable`, then `Log.disable`. `Runtime.enable` a second time on the same document (the second `console_read` of a model), then `Runtime.disable`.
4. `Page.navigate` to the same URL, the load, 1 s for the throw, then `Runtime.enable` and `Runtime.disable`.

**Pass.** The first and the second enable each give `lba-console-load-error`, `lba-console-info`, the long message, and `lba-console-throw`, in the order of the page, and the long message whole: 516 characters with its tail (the cut of D19 is the work of #405). After the navigation, each of the four comes once and each timestamp is after the navigation. `log` and the split before and after the reply are records with no pass rule.

**Fallback (D19).** `console_read` reads only the messages of the call time, and its description says so. The defect tells #405.

Record: `J1` | D19 | first=<count before the reply, count in 500 ms after it, then method:type:text in arrival order>; first_order=<yes|no: load-error, info, long, throw in page order>; long=<length of the long message, tail yes|no>; log=<Log.entryAdded of Log.enable: count, then level:source:text>; second=<as first, for the second Runtime.enable>; second_order=<yes|no>; nav=<as first, for the Runtime.enable after Page.navigate>; nav_only_new=<yes|no: each message once, each timestamp after the navigate>; replies=<the reply of each enable, disable, and Page.navigate>

```js snippet=j1
(() => {
  // The console replay of Runtime.enable and Log.enable (J1). README.md, J1, has the steps.
  const LOAD_ERROR = "lba-console-load-error";
  const INFO = "lba-console-info";
  const LONG = "lba-console-long-";
  const TAIL = "lba-console-tail";
  const THROW = "lba-console-throw";
  const LONG_LENGTH = 516;
  const KINDS = ["Runtime.consoleAPICalled", "Runtime.exceptionThrown", "Log.entryAdded"];
  const NAMES = ["load-error", "info", "long", "throw"];
  const TESTS = [
    (m) => m.method === "consoleAPICalled" && m.text === LOAD_ERROR,
    (m) => m.method === "consoleAPICalled" && m.text === INFO,
    (m) => m.method === "consoleAPICalled" && m.text.startsWith(LONG),
    (m) => m.method === "exceptionThrown" && m.text.includes(THROW),
  ];
  const pathOf = (url) => {
    try {
      return new URL(url).pathname;
    } catch {
      return String(url ?? "");
    }
  };
  // One message of a replay: method, type, text, URL path, and timestamp.
  const entry = (e) => {
    const p = e.params;
    if (e.method === "Runtime.consoleAPICalled") {
      const a = p.args?.[0];
      return { method: "consoleAPICalled", type: String(p.type), text: String(a?.value ?? a?.description ?? ""), url: pathOf(p.stackTrace?.callFrames?.[0]?.url), stamp: p.timestamp };
    }
    if (e.method === "Runtime.exceptionThrown") {
      const d = p.exceptionDetails ?? {};
      const description = d.exception?.description;
      const text = typeof description === "string" ? description.split("\n")[0] : String(d.text ?? "");
      return { method: "exceptionThrown", type: "exception", text, url: pathOf(d.url ?? d.stackTrace?.callFrames?.[0]?.url), stamp: p.timestamp };
    }
    const x = p.entry ?? {};
    return { method: "entryAdded", type: String(x.level), source: String(x.source), text: String(x.text ?? ""), url: pathOf(x.url), stamp: x.timestamp };
  };
  const short = (text) => (text.startsWith(LONG) ? `long(${text.length})` : text);
  const line = (list) => list.map((m) => `${m.method}:${m.type}:${short(m.text)}`).join(",") || "none";
  // measure sends one enable on the top session and splits its events at the reply.
  const measure = async (L, method) => {
    const m0 = inv4.mark();
    const reply = await inv4.raw(L.t, method);
    const m1 = reply.at.index ?? inv4.mark();
    await inv4.sleep(500);
    const m2 = inv4.mark();
    const of = (from, to) => inv4.pick({ tab: L.tabId, session: "", prefix: KINDS, from, to }).map(entry);
    const before = of(m0, m1);
    const after = of(m1, m2);
    return { reply: inv4.replyText(reply), before, after, all: [...before, ...after] };
  };
  const text = (r) => `${r.before.length} before the reply, ${r.after.length} in 500 ms after it, ${line(r.all)}`;
  const runtimeOf = (r) => r.all.filter((m) => m.method !== "entryAdded");
  const order = (list) => {
    const at = TESTS.map((test) => list.findIndex(test));
    const missing = NAMES.filter((_, i) => at[i] < 0);
    const ok = missing.length === 0 && at.every((v, i) => i === 0 || v > at[i - 1]);
    const said = ok ? "yes" : missing.length > 0 ? `no, missing ${missing.join(",")}` : `no, at ${at.join(",")}`;
    return { ok, missing, text: said };
  };
  inv4.row("J1", {
    main: async () => {
      const record = inv4.blank(["first", "first_order", "long", "log", "second", "second_order", "nav", "nav_only_new", "replies"]);
      const fails = [];
      const detail = {};
      const replies = [];
      const url = inv4.page("m4/console.html");
      const win = await inv4.openWindow(url);
      let L = null;
      try {
        await inv4.sleep(2000);
        L = await inv4.link(win.tabId);
        replies.push(L.replies);
        const off = async (method) => {
          replies.push(`${method} ${inv4.replyText(await inv4.raw(L.t, method))}`);
        };
        const first = await measure(L, "Runtime.enable");
        replies.push(`Runtime.enable ${first.reply}`);
        await off("Runtime.disable");
        const log = await measure(L, "Log.enable");
        replies.push(`Log.enable ${log.reply}`);
        await off("Log.disable");
        const second = await measure(L, "Runtime.enable");
        replies.push(`Runtime.enable ${second.reply}`);
        await off("Runtime.disable");
        const tNav = Date.now();
        const moved = await inv4.navTo(L, url);
        replies.push(`Page.navigate ${moved.text}`);
        await inv4.sleep(1000);
        const nav = await measure(L, "Runtime.enable");
        replies.push(`Runtime.enable ${nav.reply}`);
        await off("Runtime.disable");

        const firstOrder = order(runtimeOf(first));
        const secondOrder = order(runtimeOf(second));
        const long = runtimeOf(first).find(TESTS[2]);
        const entries = log.all.filter((m) => m.method === "entryAdded");
        const navList = runtimeOf(nav);
        const tally = TESTS.map((test) => navList.filter(test).length);
        const old = navList.filter((m) => typeof m.stamp === "number" && m.stamp < tNav - 50);
        const once = tally.every((n) => n === 1);
        record.first = text(first);
        record.first_order = firstOrder.text;
        record.long = long === undefined ? "none" : `${long.text.length}, tail ${inv4.yesNo(long.text.endsWith(TAIL))}`;
        record.log = entries.length === 0 ? "0" : `${entries.length}, ${entries.map((m) => `${m.type}:${m.source}:${short(m.text)}`).join(",")}`;
        record.second = text(second);
        record.second_order = secondOrder.text;
        record.nav = text(nav);
        record.nav_only_new = `${inv4.yesNo(once && old.length === 0)}, counts ${tally.join(",")}, old ${old.length}`;
        record.replies = replies.join(", ");

        for (const [name, o] of [["first", firstOrder], ["second", secondOrder]]) {
          if (!o.ok) fails.push(`D19: the ${name} Runtime.enable gave no replay of ${o.missing.length > 0 ? o.missing.join(", ") : "the four messages"} in page order (${o.text})`);
        }
        if (long !== undefined && (long.text.length !== LONG_LENGTH || !long.text.endsWith(TAIL))) fails.push(`D19: the long message is cut: ${record.long}`);
        const lacking = NAMES.filter((_, i) => tally[i] === 0);
        if (lacking.length > 0) fails.push(`D19: after the navigation the replay lacks ${lacking.join(", ")}`);
        if (tally.some((n) => n > 1) || old.length > 0) {
          fails.push(`D19: after the navigation the replay has old messages: counts ${tally.join(",")}, old ${old.map((m) => short(m.text)).join(",") || "none"}`);
        }
        Object.assign(detail, { first: first.all, log: log.all, second: second.all, nav: nav.all, t_nav: tNav });
        return inv4.done("J1", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J2`: navigator.clipboard under focus emulation in a background agent window

Question Q2 (research), contradiction C7. Decisions D31, D32, D33, and AM30. Owner #416. Page: `m4/clipboard.html`. Kind `start+ui`, steps `s:j2+,o:j2b`. It has the stop rule of D33 (see [Record form](#record-form)).

**Default.** In a background agent window, `Runtime.evaluate` of `navigator.clipboard.writeText("lba-inv-clip-1")` and of `navigator.clipboard.readText()`, each with `userGesture: true` and `awaitPromise: true`, inside `Emulation.setFocusEmulationEnabled` on, with no `Runtime.enable`, both resolve, and Chrome shows no prompt of its own.

**Steps.**

1. **j2** (`s:j2+`, the Chrome keeps running): open the agent window on the page, and keep its window id and tab id in the state of the worker and in `chrome.storage.session` (`inv4_j2`). No attach yet.
2. `run.sh` waits 5 s and runs `scratch second`: a window in front, as a window of the person.
3. **j2b** (`o:j2b`, started by `chrome.windows.onCreated`): after 1.5 s, find the agent window (the state of the worker, else the store, else a tab query), and record which window Chrome focused last and `windows`.
4. `pb-write lba-inv-clip-2`, so a failed write leaves a fixed text, and no read can return the text of the person.
5. `link` the agent tab and turn the focus emulation on.
6. The write, with a deadline of 5 s, then 1 s, `pb-read`, `bubble`, and `windows`.
7. The read, with a deadline of 5 s (its value goes through `clipClass` at once), then 1 s, `pb-read`, `bubble`, and `windows`.
8. If the read did not resolve or a bubble showed: `Page.reload`, which ends a pending prompt and the pending promise.
9. The front case, a record only: `chrome.windows.update` of the agent window with `focused: true`, 1 s, a write of `lba-inv-clip-2`, `pb-read`, a read, and `bubble`.
10. The focus emulation off, then the checks. `finally` detaches and closes the agent window, and `run.sh` stops Chrome after the step.

**Pass.** The write resolves and `pbpaste` gives `lba-inv-clip-1`. The read resolves with the text on the pasteboard. No bubble shows after either. The case with the window in front is a record, with no pass rule. A bubble read that is `not measured` is a failed check, not a stop (run `INV4_ONLY=J2` again), and so is an agent window that Chrome focused last before the write: the row then did not measure a background window.

**Stop rule (D33, AM30).** `D33_STOP=yes` when the write or the read does not resolve, when the write resolves but `pbpaste` gives another class (a write that never reaches the pasteboard is a refused write), or when a bubble shows after the write or the read. The fallbacks (`clipboardRead`, `clipboardWrite`, `offscreen`) change R8, so the kit does not try them.

Record: `J2` | D31, D32, D33, AM30 | agent_window=<window id, tab id>; front=<the window in front at the write: second or agent, rows and above of windows>; pb_base=<rc of pb-write lba-inv-clip-2>; focus=<replies of the focus emulation on and off>; write=<resolved, rejected name: message, pending, or cdp error, and ms>; pb_after_write=<class>; bubble_write=<yes, no, or not measured, with nodes>; read=<resolved class, rejected name: message, pending, or cdp error, and ms>; pb_at_read=<class>; bubble_read=<yes, no, or not measured, with nodes>; windows_read=<rows, above>; dismiss=<none, or the reload reply>; front_write=<as write, agent window in front>; front_pb=<class>; front_read=<as read>; front_bubble=<yes, no, or not measured>; D33_STOP=<yes|no>

```js snippet=j2
(() => {
  // navigator.clipboard under focus emulation in a background agent window (J2). README.md,
  // J2, has the steps. A value that can come from the pasteboard enters the record only
  // through inv4.clipClass.
  const KEY = "inv4_j2";
  const PAGE = "m4/clipboard.html";
  const READ = "navigator.clipboard.readText()";
  const writeOf = (text) => `navigator.clipboard.writeText(${JSON.stringify(text)})`;
  const known = (c) => inv4.CLASSES.includes(c);
  const bubbleText = (b) => (b.nodes.length === 0 ? b.shown : `${b.shown}, ${b.nodes.join(" / ")}`);
  const findAgent = async () => {
    if (globalThis.inv4_j2 !== undefined) return { ...globalThis.inv4_j2, from: "worker" };
    const stored = (await chrome.storage.session.get(KEY))[KEY];
    if (stored !== undefined) return { ...stored, from: "storage" };
    const tab = (await chrome.tabs.query({})).find((t) => (t.url ?? "").includes(`/${PAGE}`));
    return tab === undefined ? null : { windowId: tab.windowId, tabId: tab.id, from: "query" };
  };
  // call runs one clipboard call and keeps only its outcome: the raw reply goes at once.
  const call = async (L, expression, map) => {
    const state = await inv4.evaluate(L.t, expression, { gesture: true, ms: 5000 });
    const o = inv4.outcome(state, map);
    state.value = null;
    return o;
  };
  inv4.row("J2", {
    j2: async () => {
      const win = await inv4.openWindow(inv4.page(PAGE));
      const ids = { windowId: win.windowId, tabId: win.tabId };
      globalThis.inv4_j2 = ids;
      await chrome.storage.session.set({ [KEY]: ids });
      return inv4.done("J2", { agent_window: `window ${ids.windowId}, tab ${ids.tabId}` }, [], {});
    },
    j2b: async () => {
      const record = inv4.blank(["front", "pb_base", "focus", "write", "pb_after_write", "bubble_write", "read", "pb_at_read",
        "bubble_read", "windows_read", "dismiss", "front_write", "front_pb", "front_read", "front_bubble", "D33_STOP"]);
      const fails = [];
      const detail = {};
      let L = null;
      let agent = null;
      try {
        await inv4.sleep(1500);
        agent = await findAgent();
        if (agent === null) throw new Error(`no agent window with ${PAGE}`);
        detail.agent = `${agent.from}: window ${agent.windowId}, tab ${agent.tabId}`;
        const last = await inv4.attempt(() => inv4.frontWindow(), 5000);
        const inFront = last.ok ? (last.value === agent.windowId ? "agent" : "second") : `not measured: ${last.error}`;
        record.front = `${inFront}, ${(await inv4.windowsRead()).text}`;
        record.pb_base = await inv4.pbWrite(inv4.CLIP2);
        L = await inv4.link(agent.tabId);
        const on = await inv4.focusEmu(L.t, true);

        const write = await call(L, writeOf(inv4.CLIP1));
        record.write = `${write.text}, ${write.ms} ms`;
        await inv4.sleep(1000);
        const pbW = await inv4.pbRead();
        record.pb_after_write = pbW;
        const bW = await inv4.bubble();
        record.bubble_write = bubbleText(bW);
        detail.windows_write = (await inv4.windowsRead()).text;

        const read = await call(L, READ, inv4.clipClass);
        record.read = `${read.text}, ${read.ms} ms`;
        await inv4.sleep(1000);
        const pbR = await inv4.pbRead();
        record.pb_at_read = pbR;
        const bR = await inv4.bubble();
        record.bubble_read = bubbleText(bR);
        record.windows_read = (await inv4.windowsRead()).text;
        record.dismiss = read.kind !== "resolved" || bW.shown === "yes" || bR.shown === "yes"
          ? `Page.reload ${(await inv4.reload(L, 10000)).text}`
          : "none";

        // The front case: a record with no pass rule.
        const raised = await inv4.attempt(() => chrome.windows.update(agent.windowId, { focused: true }), 5000);
        await inv4.sleep(1000);
        const frontWrite = await call(L, writeOf(inv4.CLIP2));
        record.front_write = `${frontWrite.text}, ${frontWrite.ms} ms, ${raised.ok ? "agent window focused" : `no focus: ${raised.error}`}`;
        record.front_pb = await inv4.pbRead();
        const frontRead = await call(L, READ, inv4.clipClass);
        record.front_read = `${frontRead.text}, ${frontRead.ms} ms`;
        record.front_bubble = bubbleText(await inv4.bubble());
        const off = await inv4.focusEmu(L.t, false);
        record.focus = `on ${inv4.replyText(on)}, off ${inv4.replyText(off)}`;

        const wOk = write.kind === "resolved";
        const rOk = read.kind === "resolved";
        const wrongPb = wOk && known(pbW) && pbW !== inv4.CLIP1;
        if (inFront !== "second") fails.push(`not measured: the window that Chrome focused last before the write was ${inFront}, so the row did not measure a background window`);
        if (!wOk) fails.push(`D31: the write did not resolve in a background agent window: ${write.text}`);
        else if (!known(pbW)) fails.push(`not measured: the pb-read after the write: ${pbW}`);
        else if (wrongPb) fails.push(`D31: the write resolved, but pbpaste gave ${pbW}`);
        if (!rOk) fails.push(`D32: the read did not resolve: ${read.text}`);
        else if (read.value !== (known(pbR) ? pbR : inv4.CLIP1)) fails.push(`D32: the read gave ${read.value}, the pasteboard held ${pbR}`);
        for (const [when, b] of [["write", bW], ["read", bR]]) {
          if (b.shown === "yes") fails.push(`D33: Chrome showed its own prompt after the ${when}: ${b.nodes.join(" / ")}`);
          else if (b.shown !== "no") fails.push(`not measured: the bubble read after the ${when}: ${b.shown}`);
        }
        record.D33_STOP = inv4.yesNo(!wOk || !rOk || wrongPb || bW.shown === "yes" || bR.shown === "yes");
        return inv4.done("J2", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        if (agent !== null) await inv4.closeWindow(agent.windowId);
      }
    },
  });
})();
```

## `J3`: The copy, cut, and paste chords and the pasteboard

Question Q3 (research). Decisions D34 and D35. Owner #419. Page: `m4/clipboard.html` ("Paste here" `#paste`, "User name" `#user`; it reports `ev=paste` with `trusted`, and no text). Kind `start`: it uses only the pasteboard and the server log.

**Default.** An `Input.dispatchKeyEvent` `keyDown` of `Meta+KeyC` with `commands: ["copy"]` on a selected text writes the pasteboard of macOS, `Meta+KeyX` with `["cut"]` writes it and removes the text, and `Meta+KeyV` with `["paste"]` puts the pasteboard text into the focused field with a trusted `paste` event and no prompt (C6). A scratch Chrome and the person share one pasteboard.

**Steps.** Each inside the focus emulation, in a background agent window:

1. Open the page, then a cover window (`m4/script.html`, focused). `behind` says whether the agent window is not the window that Chrome focused last. `link` the agent tab and turn the focus emulation on.
2. Click "User name", type `lba-inv-clip-2`, and read its class.
3. `Meta+KeyA` with `["selectAll"]`, and the selection of the field (want `0-14`).
4. `pb-write lba-inv-clip-1` (a baseline), the copy chord, 300 ms, and `pb-read` (want `lba-inv-clip-2`).
5. `pb-write lba-inv-clip-1`, select all, the cut chord, 300 ms, `pb-read` (want `lba-inv-clip-2`), and the class of the field (want `empty`).
6. `pb-write lba-inv-clip-1` (the text of the shell), click "Paste here", the paste chord, 300 ms, the class of the field (want `lba-inv-clip-1`), and the line `ev=paste` of the server log (3 s): `trusted` from its path.
7. The focus emulation off. `finally` detaches and closes both windows.

**Pass.** Copy and cut give the text in `pbpaste`, the cut empties the field, and paste gives a trusted `paste` event with the text. A `pb-write` that fails makes the row `not measured`, and the paste chord is not sent after a failed `pb-write`, so no text of the person goes into the page. An agent window that is the last focused window (`behind` other than `yes`) makes the row `not measured` too. The record says `shared=yes` when the text of the shell reached the page.

**Fallback.** If a chord does not reach the pasteboard, the defect tells #419 to keep `bad_args` for that chord, with a recorded limit: the field of each chord shows which one. If `shared=yes`, the rule of D35 holds for each clipboard row (that is the default).

Record: `J3` | D34, D35 | behind=<yes|no: the agent window is not the last focused window>; focus=<replies of the focus emulation on and off>; typed=<class of the #user value after the typing>; select_all=<reply, selectionStart-selectionEnd of #user>; copy=<reply of the chord, pb-read class after it>; cut=<reply of the chord, pb-read class, class of the #user value after it>; paste=<reply of the chord, class of the #paste value, paste event trusted true, false, or none>; pb_writes=<rc of each pb-write>; shared=<yes|no>

```js snippet=j3
(() => {
  // The copy, cut, and paste chords and the pasteboard (J3). README.md, J3, has the steps.
  // A value that can come from the pasteboard enters the record only through inv4.clipClass.
  const SELECTION = '(() => { const u = document.getElementById("user"); return `${u.selectionStart}-${u.selectionEnd}`; })()';
  const fieldClass = async (T, id) => {
    const got = await inv4.attempt(() => inv4.evalIn(T, `document.getElementById(${JSON.stringify(id)}).value`), 5000);
    return got.ok ? inv4.clipClass(got.value) : `error ${got.error}`;
  };
  const clickText = (got) => (got.ok ? `release ${inv4.brief(got.value.release)}` : `error ${got.error}`);
  inv4.row("J3", {
    main: async () => {
      const record = inv4.blank(["behind", "focus", "typed", "select_all", "copy", "cut", "paste", "pb_writes", "shared"]);
      const fails = [];
      const detail = {};
      let L = null;
      let cover = null;
      const win = await inv4.openWindow(inv4.page("m4/clipboard.html"));
      try {
        cover = await inv4.openWindow(inv4.page("m4/script.html"), { left: 60, top: 60 });
        const last = await inv4.attempt(() => inv4.frontWindow(), 5000);
        record.behind = last.ok ? inv4.yesNo(last.value !== win.windowId) : `not measured: ${last.error}`;
        L = await inv4.link(win.tabId);
        const T = L.t;
        const on = await inv4.focusEmu(T, true);

        detail.click_user = clickText(await inv4.attempt(() => inv4.clickSel(T, "#user")));
        const typed = await inv4.typeText(T, inv4.CLIP2);
        detail.typed_keys_failed = typed.filter((r) => !r.d.ok || !r.u.ok).length;
        record.typed = await fieldClass(T, "user");
        const all = await inv4.chord(T, "KeyA", "selectAll");
        const sel = await inv4.attempt(() => inv4.evalIn(T, SELECTION), 5000);
        record.select_all = `${all.text}, ${sel.ok ? sel.value : `error ${sel.error}`}`;

        const writes = [];
        writes.push(await inv4.pbWrite(inv4.CLIP1));
        const copy = await inv4.chord(T, "KeyC", "copy");
        await inv4.sleep(300);
        const pbCopy = await inv4.pbRead();
        record.copy = `${copy.text}, pb ${pbCopy}`;

        writes.push(await inv4.pbWrite(inv4.CLIP1));
        detail.select_all_again = (await inv4.chord(T, "KeyA", "selectAll")).text;
        const cut = await inv4.chord(T, "KeyX", "cut");
        await inv4.sleep(300);
        const pbCut = await inv4.pbRead();
        const userAfter = await fieldClass(T, "user");
        record.cut = `${cut.text}, pb ${pbCut}, field ${userAfter}`;

        const shellText = await inv4.pbWrite(inv4.CLIP1);
        writes.push(shellText);
        detail.click_paste = clickText(await inv4.attempt(() => inv4.clickSel(T, "#paste")));
        // With no shell text on the pasteboard, a paste could put the text of the person
        // into the page, so the chord is not sent.
        const paste = shellText === "rc 0" ? await inv4.chord(T, "KeyV", "paste") : { text: `not sent: pb-write ${shellText}` };
        await inv4.sleep(300);
        const pasted = await fieldClass(T, "paste");
        const lines = await inv4.waitLog("paste", (l) => (l.path ?? "").startsWith("/204?page=clipboard&ev=paste&"), 3000);
        const path = lines.length === 0 ? "" : String(lines[0].path);
        const trusted = /[?&]trusted=true(&|$)/.test(path) ? "true" : /[?&]trusted=false(&|$)/.test(path) ? "false" : "none";
        record.paste = `${paste.text}, field ${pasted}, trusted ${trusted}`;
        record.pb_writes = writes.join(",");
        record.shared = inv4.yesNo(pasted === inv4.CLIP1);
        const off = await inv4.focusEmu(T, false);
        record.focus = `on ${inv4.replyText(on)}, off ${inv4.replyText(off)}`;
        detail.paste_lines = lines.map((l) => l.path);

        if (writes.some((w) => w !== "rc 0")) fails.push(`not measured: a pb-write of the shell failed: ${record.pb_writes}`);
        if (record.behind !== "yes") fails.push(`not measured: the agent window was the last focused window (behind ${record.behind}), so the row did not measure a background window`);
        if (pbCopy !== inv4.CLIP2) fails.push(`D34: the copy chord did not write the pasteboard: ${pbCopy}`);
        if (pbCut !== inv4.CLIP2 || userAfter !== "empty") fails.push(`D34: the cut chord did not write the pasteboard or did not empty the field: pb ${pbCut}, field ${userAfter}`);
        if (pasted !== inv4.CLIP1) fails.push(`D34: the paste chord did not put the pasteboard text into the field: ${pasted}`);
        if (trusted !== "true") fails.push(`D34: the paste event was not trusted: ${trusted}`);
        return inv4.done("J3", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        if (cover !== null) await inv4.closeWindow(cover.windowId);
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J4`: An off command after the time limit

Question Q4 (research), contradiction C3. Decision D14. Owner #401. Page: `m4/console.html` with its frame on `localhost:<port>` (another site, a frame session of its own). The raw path is a direct `chrome.debugger.sendCommand`, as `focusOff` (`extension/src/cdp.ts:358-368`) and `rawDisable` (`:372-380`) send it. The row adds `Log` to `Runtime` and `Network`, because the default names `Log.disable` too.

**Default.** A `Runtime.disable`, a `Log.disable`, or a `Network.disable` sent raw with no call answers with no error on the top session and on a frame session, and Chrome sends no event of that domain after the reply.

**Steps.**

1. Open the page, wait 1 s, `link` the tab, and find the frame session (5 s).
2. On the top session and on the frame session: `Runtime.enable`, `Log.enable`, and `Network.enable`. A control: a `fetch` of `/204` in each document through `Runtime.evaluate` (which needs no enable), then 1 s, and the events of each domain on each session.
3. Wait past `CALL_LIMIT_MS` (`extension/src/dispatch.ts:24`; the plan carries it as `call_limit_ms`) plus 1 s from the last enable.
4. Each `disable` raw, on the top session, then on the frame session.
5. In each document, `console.error("lba-j4-after")` and a `fetch` of `/204?...&ev=j4-after`, then 2 s: the events of each domain on each session after its own `disable`, and the two lines of the server log.
6. Remove the frame (`document.getElementById("frame").remove()` through `Runtime.evaluate`), wait for `Target.detachedFromTarget` of its session (3 s), and send each `disable` raw to that session, each with a deadline of 5 s.

**Pass.** Each `disable` answers `{}`, and no event of its domain comes after it. Each `disable` to the session of the removed frame gives an error, which the raw path swallows: a reply or no reply there is a failed check.

**Fallback.** If a `disable` on a frame session fails while the frame lives, the domain stays on until the frame or the debugger goes, and the defect gives #401 a recorded limit for spec 17.5: `disable_frame` and `after_frame` are its measure.

Record: `J4` | D14 | frame=<frame session yes|no, host>; enables=<top and frame: reply of Runtime.enable, Log.enable, Network.enable>; control=<top and frame: Runtime, Log, Network events between the enables and the wait>; waited=<ms from the last enable to the first disable>; disable_top=<reply of Runtime.disable, Log.disable, Network.disable>; disable_frame=<the same on the frame session>; after_top=<Runtime, Log, Network events in 2 s after the replies>; after_frame=<the same>; fetch_seen=<top yes|no, frame yes|no>; removed=<ms to Target.detachedFromTarget, then the reply or error text of each disable on the session of the removed frame>

```js snippet=j4
(() => {
  // An off command after the time limit (J4). README.md, J4, has the steps.
  const DOMAINS = ["Runtime", "Log", "Network"];
  const pageOf = (s) => (s.name === "top" ? "console" : "console-frame");
  inv4.row("J4", {
    main: async (plan) => {
      const record = inv4.blank(["frame", "enables", "control", "waited", "disable_top", "disable_frame", "after_top", "after_frame", "fetch_seen", "removed"]);
      const fails = [];
      const detail = {};
      let L = null;
      const win = await inv4.openWindow(inv4.page("m4/console.html"));
      const tabId = win.tabId;
      try {
        await inv4.sleep(1000);
        L = await inv4.link(tabId);
        const F = await L.frame("console-frame.html", 5000);
        record.frame = F === null ? "no" : `yes, ${inv4.hostOf(F.url)}, by ${F.how}`;
        const sessions = [{ name: "top", target: L.t, id: "" }];
        if (F === null) {
          fails.push("not measured: no frame session");
          record.disable_frame = "not measured: no frame session";
          record.after_frame = "not measured: no frame session";
          record.removed = "not measured: no frame session";
        } else {
          sessions.push({ name: "frame", target: inv4.child(tabId, F.sessionId), id: F.sessionId });
        }
        const count = (s, domain, from, to) => inv4.pick({ tab: tabId, session: s.id, prefix: `${domain}.`, from, to }).length;

        const m0 = inv4.mark();
        const enables = [];
        for (const s of sessions) {
          const parts = [];
          for (const d of DOMAINS) parts.push(`${d}.enable ${inv4.replyText(await inv4.raw(s.target, `${d}.enable`))}`);
          enables.push(`${s.name}: ${parts.join(", ")}`);
        }
        const tEnabled = Date.now();
        record.enables = enables.join(" / ");
        for (const s of sessions) {
          const sent = await inv4.evaluate(s.target, `fetch("/204?page=${pageOf(s)}&ev=j4-before").then((r) => r.status)`, { ms: 5000 });
          detail[`before_${s.name}`] = inv4.outcome(sent).text;
        }
        await inv4.sleep(1000);
        record.control = sessions.map((s) => `${s.name} ${DOMAINS.map((d) => `${d}:${count(s, d, m0)}`).join(" ")}`).join(", ");
        for (const s of sessions) {
          if (count(s, "Network", m0) === 0) fails.push(`not measured: the enable gave no event on the ${s.name} session`);
        }

        // The wait past the time limit of a call.
        await inv4.sleep(Math.max(0, tEnabled + plan.call_limit_ms + 1000 - Date.now()));
        const waited = Date.now() - tEnabled;
        record.waited = `${waited}`;
        const offAt = {};
        for (const s of sessions) {
          const parts = [];
          offAt[s.name] = {};
          for (const d of DOMAINS) {
            const reply = await inv4.raw(s.target, `${d}.disable`);
            offAt[s.name][d] = reply.at.index ?? inv4.mark();
            const said = inv4.replyText(reply);
            parts.push(`${d}.disable ${said}`);
            if (said !== "{}") fails.push(`D14: ${d}.disable on the ${s.name} session after ${waited} ms gave ${said}`);
          }
          record[`disable_${s.name}`] = parts.join(", ");
        }

        for (const s of sessions) {
          const sent = await inv4.evaluate(s.target, `console.error("lba-j4-after"); fetch("/204?page=${pageOf(s)}&ev=j4-after").then((r) => r.status)`, { ms: 5000 });
          detail[`after_${s.name}_fetch`] = inv4.outcome(sent).text;
        }
        await inv4.sleep(2000);
        for (const s of sessions) {
          const parts = [];
          for (const d of DOMAINS) {
            const n = count(s, d, offAt[s.name][d]);
            parts.push(`${d}:${n}`);
            if (n > 0) fails.push(`D14: ${n} ${d} events on the ${s.name} session after the disable`);
          }
          record[`after_${s.name}`] = parts.join(" ");
        }
        const seen = await inv4.logForm("j4-after");
        const has = (prefix, host) => seen.some((l) => String(l.path ?? "").startsWith(prefix) && String(l.host ?? "").startsWith(host));
        record.fetch_seen = `top ${inv4.yesNo(has("/204?page=console&ev=j4-after", "127.0.0.1"))}, frame ${inv4.yesNo(has("/204?page=console-frame&ev=j4-after", "localhost"))}`;

        if (F !== null) {
          const m = inv4.mark();
          const t0 = Date.now();
          detail.remove = inv4.outcome(await inv4.evaluate(L.t, 'document.getElementById("frame").remove()', { ms: 5000 })).text;
          const gone = await inv4.waitEvent((e) => e.tab === tabId && e.method === "Target.detachedFromTarget" && e.params.sessionId === F.sessionId, 3000, m);
          const parts = [gone === null ? "no Target.detachedFromTarget in 3 s" : `detached after ${gone.t - t0} ms`];
          for (const d of DOMAINS) {
            const reply = await inv4.raw(inv4.child(tabId, F.sessionId), `${d}.disable`, {}, 5000);
            const said = inv4.replyText(reply);
            parts.push(`${d}.disable ${said}`);
            if (reply.ok || !reply.done) fails.push(`D14: a disable on the session of a removed frame gave no error: ${d}.disable ${said}`);
          }
          record.removed = parts.join(", ");
        }
        return inv4.done("J4", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J5`: Network and Runtime in a frame session

Question Q5 (research). Decisions D19 and D20. Owners #405 and #414. Page: `m4/console.html` with its frame on `localhost:<port>` (another site, so an out-of-process frame with its own auto-attached session). The classes of a URL: `doc` holds `/m4/console-frame.html` (the document of the frame), and `sub` holds `/204?page=console-frame` (a request of the frame document). The record splits them on each session, so the defect can be exact: Chrome can report the navigation request of a frame on the session of its parent.

**Default.** A frame from another site needs its own `Network.enable` and its own `Runtime.enable`. The top session does not see its requests or its console.

**Steps.**

1. Open the page, wait 1 s, `link` the tab, and find the frame session (5 s).
2. `Network.enable` on the top session only. Reload the frame through `Page.navigate` of the frame session, wait for its load line in the server log (5 s), and 500 ms. Count the `doc` and `sub` URLs of `Network.requestWillBeSent` and `Network.responseReceived` on the top session and on the frame sessions.
3. `Network.enable` on the frame session too, and the same reload and counts.
4. `Runtime.enable` on each session, 500 ms, and which session gives `lba-console-frame-error`. Then `Runtime.disable` and `Network.disable` on both.

**Pass.** The requests and the message of the frame come only on the frame session, after its own enable: no `doc` or `sub` on the top session in either phase, none on the frame session before its own enable, at least one after it, and `lba-console-frame-error` only on the frame session.

**Fallback.** If the top session also sees the frame, #405 and #414 send the enable on the top session only, and spec 17.5 records it: the top counts of both phases are its measure. If only `doc` comes on the top session, that fallback is wrong for `sub`, and the defect says so.

Record: `J5` | D19, D20 | frame=<the frame session after each reload: kept or new, host>; reload_1=<Page.navigate reply on the frame session, load line seen yes|no>; top_only=<Network.enable on the top only: top doc and sub counts, frame doc and sub counts>; reload_2=<as reload_1>; both=<Network.enable on both: top doc and sub counts, frame doc and sub counts>; runtime=<Runtime.enable on each: lba-console-frame-error on top yes|no, on frame yes|no>

```js snippet=j5
(() => {
  // Network and Runtime in a frame session (J5). README.md, J5, has the steps.
  const REQ = ["Network.requestWillBeSent", "Network.responseReceived"];
  const isDoc = (url) => typeof url === "string" && url.includes("/m4/console-frame.html");
  const isSub = (url) => typeof url === "string" && url.includes("/204?page=console-frame");
  const urlOf = (e) => e.params.request?.url ?? e.params.response?.url;
  const said = (t) => `top doc ${t.top.doc} sub ${t.top.sub}, frame doc ${t.frame.doc} sub ${t.frame.sub}`;
  inv4.row("J5", {
    main: async (plan) => {
      const record = inv4.blank(["frame", "reload_1", "top_only", "reload_2", "both", "runtime"]);
      const fails = [];
      const detail = {};
      let L = null;
      const win = await inv4.openWindow(inv4.page("m4/console.html"));
      const tabId = win.tabId;
      const frameUrl = `http://localhost:${plan.port}/m4/console-frame.html`;
      try {
        await inv4.sleep(1000);
        L = await inv4.link(tabId);
        const F = await L.frame("console-frame.html", 5000);
        if (F === null) {
          record.frame = "no frame session";
          fails.push("not measured: no frame session");
          return inv4.done("J5", record, fails, detail);
        }
        const loads = async () => (await inv4.logForm("console-frame")).filter((l) => String(l.path ?? "").startsWith("/204?page=console-frame&ev=load")).length;
        // tally counts the doc and sub URLs since m on the top session and on the frame sessions.
        const tally = (m) => {
          const list = inv4.pick({ tab: tabId, prefix: REQ, from: m }).filter((e) => REQ.includes(e.method));
          const of = (onTop) => {
            const own = list.filter((e) => (e.session === "") === onTop);
            return { doc: own.filter((e) => isDoc(urlOf(e))).length, sub: own.filter((e) => isSub(urlOf(e))).length };
          };
          return { top: of(true), frame: of(false) };
        };
        const reloadFrame = async (sessionId) => {
          const m = inv4.mark();
          const n0 = await loads();
          const nav = await inv4.raw(inv4.child(tabId, sessionId), "Page.navigate", { url: frameUrl }, 5000);
          let seen = false;
          for (const end = Date.now() + 5000; !seen && Date.now() < end; await inv4.sleep(250)) seen = (await loads()) > n0;
          await inv4.sleep(500);
          const now = await L.frame("console-frame.html", 3000);
          return { m, now, text: `Page.navigate ${inv4.replyText(nav)}, load line ${inv4.yesNo(seen)}` };
        };
        const kept = (before, now) => (now === null ? "none" : `${now.sessionId === before.sessionId ? "kept" : "new"} ${inv4.hostOf(now.url)}`);

        detail.network_top = inv4.replyText(await inv4.raw(L.t, "Network.enable"));
        const r1 = await reloadFrame(F.sessionId);
        const t1 = tally(r1.m);
        record.reload_1 = r1.text;
        record.top_only = said(t1);
        const F1 = r1.now ?? F;
        detail.network_frame = inv4.replyText(await inv4.raw(inv4.child(tabId, F1.sessionId), "Network.enable"));
        const r2 = await reloadFrame(F1.sessionId);
        const t2 = tally(r2.m);
        record.reload_2 = r2.text;
        record.both = said(t2);
        const F2 = r2.now ?? F1;
        record.frame = `reload 1 ${kept(F, r1.now)}, reload 2 ${kept(F1, r2.now)}`;

        const mR = inv4.mark();
        const S = inv4.child(tabId, F2.sessionId);
        detail.runtime_replies = `top ${inv4.replyText(await inv4.raw(L.t, "Runtime.enable"))}, frame ${inv4.replyText(await inv4.raw(S, "Runtime.enable"))}`;
        await inv4.sleep(500);
        const logged = (onTop) => inv4.pick({ tab: tabId, prefix: "Runtime.consoleAPICalled", from: mR })
          .filter((e) => (e.session === "") === onTop)
          .some((e) => (e.params.args ?? []).some((a) => a.value === "lba-console-frame-error"));
        const onTop = logged(true);
        const onFrame = logged(false);
        record.runtime = `lba-console-frame-error on top ${inv4.yesNo(onTop)}, on frame ${inv4.yesNo(onFrame)}`;
        const offs = [];
        for (const target of [L.t, S]) {
          for (const method of ["Runtime.disable", "Network.disable"]) offs.push(`${method} ${inv4.replyText(await inv4.raw(target, method))}`);
        }
        detail.offs = offs.join(", ");

        for (const [phase, t] of [["top_only", t1], ["both", t2]]) {
          for (const kind of ["doc", "sub"]) {
            if (t.top[kind] > 0) fails.push(`D19/D20: the top session saw the frame request ${kind} (${phase})`);
          }
        }
        if (t1.frame.doc + t1.frame.sub > 0) fails.push("D20: the frame session gave requests with no enable of its own");
        if (t2.frame.doc + t2.frame.sub === 0) fails.push("D20: the frame session gave no request after its own Network.enable");
        if (onTop) fails.push("D19: the top session gave lba-console-frame-error, the message of the frame");
        if (!onFrame) fails.push("D19: the frame session gave no lba-console-frame-error after its own Runtime.enable");
        return inv4.done("J5", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J6`: The headers that Network shows

Questions Q6 and Q27 (research). Decisions D20 and AM36. Owner #414. Page: `m4/network.html` ("Load data" `#load` sets the cookie `lba_m4_in=lba-cookie-in` and fetches `/auth?page=network&ev=data` with `Authorization: Bearer lba-test-token`; the server answers with `Set-Cookie: lba_session=lba-test-token` and logs only `ok`, `missing`, or `wrong`).

The mask of D20 (`docs/M4_PROJECT_PLAN.md`) is the four header names `Authorization`, `Proxy-Authorization`, `Cookie`, and `Set-Cookie`, compared with no case, in these header maps: `params.request.headers` (`requestWillBeSent`), `params.response.headers` and `params.response.requestHeaders` (`responseReceived`), and `params.headers` (`requestWillBeSentExtraInfo`, `responseReceivedExtraInfo`). Every other place is outside, for example `headersText`, `requestHeadersText`, `associatedCookies`, `blockedCookies`, `exemptedCookies`, or a URL.

**Default.** The value of `Authorization` that a page script set is in `Network.requestWillBeSent` `request.headers`. `Cookie` is in `Network.requestWillBeSentExtraInfo` `headers` and `associatedCookies`. `Set-Cookie` is in `Network.responseReceivedExtraInfo` `headers` and `headersText`, and maybe in `Network.responseReceived` `response.headers`.

**Steps.**

1. Open the page, `link` the tab, `Network.enable` on the top session, and a mark.
2. Click "Load data" (a CDP click). Wait for `Network.loadingFinished` or `Network.loadingFailed` of the request to `/auth?page=network` (5 s), then 1 s for late ExtraInfo events. `auth` is the form of its line in the server log.
3. Walk the `params` of each `Network.*` event of the tab since the mark (any session and any request, so a leak in another event counts) with a JSON path. Each string that holds `lba-test-token` or `lba-cookie-in`, and each key that holds one, is a place: the marker, the event, the path, and the header name when its parent is a header map.
4. `outside` lists the places whose parent is not a header map or whose header name is not one of the four. `blocked_cookies` lists each cookie of the ExtraInfo arrays: its name, its `blockedReasons` or `exemptionReason`, and whether it holds a marker (its value is not recorded). Then `Network.disable`.

**Pass.** The record names each place that holds a value, and each place is in the mask of D20. A place outside the four header names (such as `headersText` or `associatedCookies`) fails the row, and the defect tells #414 to mask it or to drop that field before the store. `auth` other than `ok`, or no place at all, is `not measured`.

**Fallback.** The mask of #414 drops each field of the record that holds a value and is not a header map: `outside` is its measure.

Record: `J6` | D20, AM36 | auth=<form.auth of the /auth line: ok, missing, wrong, or no line>; events=<Network events of the /auth request: method:count>; places=<for each place with lba-test-token or lba-cookie-in: the marker, the event, the path in the event, and the header name>; outside=<the places outside the header maps of D20, or none>; blocked_cookies=<associatedCookies, blockedCookies, exemptedCookies: cookie name, reasons, value present yes|no>

```js snippet=j6
(() => {
  // The headers that Network shows (J6). README.md, J6, has the steps.
  const MARKERS = ["lba-test-token", "lba-cookie-in"];
  const MAPS = ["params.request.headers", "params.response.headers", "params.response.requestHeaders", "params.headers"];
  const MASK = ["authorization", "proxy-authorization", "cookie", "set-cookie"];
  const short = (method) => method.replace(/^Network\./, "");
  // walk lists each place of an event that holds a marker: a string value, or a key.
  const walk = (value, path, method, out) => {
    if (typeof value === "string") {
      for (const marker of MARKERS) if (value.includes(marker)) out.push({ marker, method, path, key: false });
      return;
    }
    if (value === null || typeof value !== "object") return;
    for (const [name, inner] of Object.entries(value)) {
      const at = Array.isArray(value) ? `${path}[${name}]` : `${path}.${name}`;
      for (const marker of MARKERS) if (name.includes(marker)) out.push({ marker, method, path: at, key: true });
      walk(inner, at, method, out);
    }
  };
  const placeOf = (p) => {
    const cut = p.path.lastIndexOf(".");
    const parent = p.path.slice(0, cut);
    const header = !p.key && MAPS.includes(parent) ? p.path.slice(cut + 1) : "";
    return { ...p, header, inside: header !== "" && MASK.includes(header.toLowerCase()) };
  };
  const cookiesOf = (e) => {
    if (e.method === "Network.requestWillBeSentExtraInfo") return [["associatedCookies", e.params.associatedCookies], ["blockedCookies", e.params.blockedCookies]];
    if (e.method === "Network.responseReceivedExtraInfo") return [["blockedCookies", e.params.blockedCookies], ["exemptedCookies", e.params.exemptedCookies]];
    return [];
  };
  inv4.row("J6", {
    main: async () => {
      const record = inv4.blank(["auth", "events", "places", "outside", "blocked_cookies"]);
      const fails = [];
      const detail = {};
      let L = null;
      const win = await inv4.openWindow(inv4.page("m4/network.html"));
      const tabId = win.tabId;
      try {
        L = await inv4.link(tabId);
        detail.enable = inv4.replyText(await inv4.raw(L.t, "Network.enable"));
        const m = inv4.mark();
        const clicked = await inv4.attempt(() => inv4.clickSel(L.t, "#load"));
        detail.click = clicked.ok ? `release ${inv4.brief(clicked.value.release)}` : `error ${clicked.error}`;
        const sent = await inv4.waitEvent((e) => e.tab === tabId && e.method === "Network.requestWillBeSent" && String(e.params.request?.url ?? "").includes("/auth?page=network"), 5000, m);
        const id = sent?.params.requestId;
        const end = id === undefined ? null : await inv4.waitEvent((e) => e.tab === tabId && (e.method === "Network.loadingFinished" || e.method === "Network.loadingFailed") && e.params.requestId === id, 5000, m);
        detail.end = end === null ? "none" : short(end.method);
        await inv4.sleep(1000);
        const lines = (await inv4.logForm("auth")).filter((l) => String(l.path ?? "").startsWith("/auth?page=network"));
        record.auth = lines.length === 0 ? "no line" : String(lines[0].form?.auth ?? "no form");

        const list = inv4.pick({ tab: tabId, prefix: "Network.", from: m });
        record.events = id === undefined ? "none: no requestWillBeSent of /auth" : inv4.counts(list.filter((e) => e.params.requestId === id).map((e) => ({ method: short(e.method) })));
        const found = [];
        for (const e of list) walk(e.params, "params", e.method, found);
        const places = found.map(placeOf);
        record.places = places.length === 0 ? "none" : places.map((p) => `${p.marker} ${short(p.method)} ${p.path}${p.header === "" ? "" : ` header ${p.header}`}${p.key ? " (key)" : ""}`).join(", ");
        const outside = places.filter((p) => !p.inside);
        record.outside = outside.length === 0 ? "none" : outside.map((p) => `${p.marker} ${short(p.method)} ${p.path}`).join(", ");
        const cookies = [];
        for (const e of list) {
          for (const [field, items] of cookiesOf(e)) {
            if (!Array.isArray(items)) continue;
            for (const c of items) {
              const name = c.cookie?.name ?? String(c.cookieLine ?? "").split("=")[0];
              const reasons = [...(c.blockedReasons ?? []), ...(c.exemptionReason === undefined ? [] : [c.exemptionReason])].join("+") || "none";
              const whole = JSON.stringify(c);
              cookies.push(`${short(e.method)} ${field}: ${name || "unnamed"} ${reasons} value present ${inv4.yesNo(MARKERS.some((marker) => whole.includes(marker)))}`);
            }
          }
        }
        record.blocked_cookies = cookies.length === 0 ? "none" : cookies.join(", ");
        detail.disable = inv4.replyText(await inv4.raw(L.t, "Network.disable"));
        detail.places = places;

        if (record.auth !== "ok") fails.push(`not measured: the /auth request had no token (${record.auth})`);
        if (places.length === 0) fails.push("not measured: no event held a marker");
        for (const p of outside) fails.push(`D20: ${p.marker} in ${short(p.method)} ${p.path}, outside the header maps`);
        return inv4.done("J6", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J7`: DOM.setFileInputFiles with the gate extension

Question Q7 (research). Decisions D22 and D23. Owner #404 (a "Not allowed" defect goes to #399, with #404 waiting). Page: `m4/upload.html?plain=1` (a visible file input `#file`, and "Send" `#send`, which posts the form to `/upload`; the server logs `file.name`, `file.size`, and `file.sha256`). The plan gives the four paths (`run.sh`, `inv4_files`): `abs`, the resolved absolute path of `pages/m4/files/note.txt` in `$LBA_GATE_OUT`; `rel`, `pages/m4/files/note.txt` (relative to `$LBA_GATE_OUT`, which is not the working folder of Chrome); `link`, `$LBA_GATE_OUT/note-link.txt`, a symbolic link to `abs`; and `missing`, a path in the same folder that does not exist.

**Default.** The unpacked extension of the gate (its ID comes from the manifest `key`) has file access by default, so `DOM.setFileInputFiles` with a `backendNodeId` gives no "Not allowed" (chrome-apis 10).

**Steps.** For each case `abs`, `rel`, `link`, `missing`, in that order:

1. A fresh document: the first case opens the page and `link`s the tab, each later case loads it again with `Page.navigate`, so no file of an earlier case stays in the input.
2. The `backendNodeId` of `#file` (`nodeOf`), then `DOM.setFileInputFiles` with the path of the case.
3. The files of the input (`name:size`), through `Runtime.evaluate`.
4. Click "Send" and wait for a new `/upload` line in the server log (5 s): its name, size, and whether its SHA-256 is the one of `note.txt`.
5. After the four cases, `DOM.disable` (`DOM.getDocument` turned the DOM agent on). `finally` detaches and closes the window.

**Pass.** The absolute path works, and the log has `note.txt` with its SHA-256.

**Fallback.** None in the design. If Chrome says "Not allowed", the row is `failed`, and the defect goes to #399 (the scratch setup must turn on "Allow access to file URLs") with #404 waiting. `rel`, `link`, and `missing` are a record for D22 (the daemon sends only an absolute, resolved path), with no pass rule.

Record: `J7` | D22, D23 | node=<backendNodeId of #file>; abs=<reply or error text, #file files, upload line name size and sha256 same yes|no, or none>; rel=<the same for the relative path>; link=<the same for the symbolic link>; missing=<the same for the path that does not exist>; not_allowed=<yes|no: an error text with Not allowed>

```js snippet=j7
(() => {
  // DOM.setFileInputFiles with the gate extension (J7). README.md, J7, has the steps.
  const CASES = ["abs", "rel", "link", "missing"];
  const FILES = '(() => { const f = document.getElementById("file").files; return f.length === 0 ? "none" : [...f].map((x) => `${x.name}:${x.size}`).join("+"); })()';
  const isUpload = (l) => String(l.path ?? "").startsWith("/upload?");
  inv4.row("J7", {
    main: async (plan) => {
      const record = inv4.blank(["node", "abs", "rel", "link", "missing", "not_allowed"]);
      const fails = [];
      const detail = {};
      const url = inv4.page("m4/upload.html", "?plain=1");
      let L = null;
      const win = await inv4.openWindow(url);
      try {
        L = await inv4.link(win.tabId);
        const nodes = [];
        const sets = [];
        let seen = (await inv4.logForm("upload")).filter(isUpload).length;
        for (const [i, name] of CASES.entries()) {
          if (i > 0) detail[`nav_${name}`] = (await inv4.navTo(L, url)).text;
          const node = await inv4.attempt(() => inv4.nodeOf(L.t, "#file"), 5000);
          nodes.push(`${name} ${node.ok ? node.value.backendNodeId : `error ${node.error}`}`);
          const set = node.ok ? await inv4.raw(L.t, "DOM.setFileInputFiles", { files: [plan.files[name]], backendNodeId: node.value.backendNodeId }) : null;
          const setText = set === null ? "not sent: no node" : inv4.replyText(set);
          sets.push(setText);
          const files = await inv4.attempt(() => inv4.evalIn(L.t, FILES), 5000);
          const sent = await inv4.attempt(() => inv4.clickSel(L.t, "#send"));
          const lines = await inv4.waitLog("upload", isUpload, 5000, seen + 1);
          const line = lines.length > seen ? lines[lines.length - 1] : null;
          seen = Math.max(seen, lines.length);
          const form = line?.form ?? null;
          const same = form !== null && form["file.sha256"] === plan.files.sha256;
          const up = line === null ? "none" : form === null || form["file.name"] === undefined ? "a line with no file" : `${form["file.name"]} ${form["file.size"]} sha256 same ${inv4.yesNo(same)}`;
          record[name] = `set ${setText}, files ${files.ok ? files.value : `error ${files.error}`}, send ${sent.ok ? "ok" : `error ${sent.error}`}, upload ${up}`;
          if (name === "abs") {
            if (!node.ok) fails.push(`not measured: no node of #file: ${node.error}`);
            else if (!set.done || !set.ok) fails.push(`D23: DOM.setFileInputFiles with an absolute path failed: ${setText}`);
            if (form === null || form["file.name"] !== plan.files.name || !same) fails.push(`D23: the server got no note.txt with its SHA-256: ${up}`);
          }
        }
        record.node = nodes.join(", ");
        record.not_allowed = inv4.yesNo(sets.some((text) => text.includes("Not allowed")));
        detail.dom_off = inv4.replyText(await inv4.raw(L.t, "DOM.disable"));
        return inv4.done("J7", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J8`: Page.captureScreenshot on a background tab

Question Q8 (research). Decision D26. Owner #415. Page: `m4/steps.html` ("Step 1" `#step1` writes "Step 1 done" in a large colored block `#done`).

**Default.** An agent tab that is not the front tab of its window, and an agent window behind another window, each give a new frame after a change of the page, with `Page.captureScreenshot` (JPEG, quality 60, `clip` from `Page.getLayoutMetrics`).

**Steps.** One shot in each case: a frame, `document.visibilityState`, a CDP click on "Step 1", 500 ms, and if `#done` does not say "Step 1 done", a click through `Runtime.evaluate` (the record says which click), then a second frame. The SHA-256 of the two images, and the time and the size of each capture (each command has a deadline of 10 s, because a hidden tab can stall a capture). A first capture that fails skips the rest of its case, so two stalled cases stay inside the limit of the part.

1. `front`: the front tab of the front window.
2. `background_tab`: a second tab on the page in that window, then a third tab (`m4/script.html`, active), so the second is a background tab.
3. `behind_window`: a new window on the page, then a window on `m4/script.html` over it.

A case that throws records its error and the next case runs. `finally` detaches each tab and closes each window.

**Pass.** The two frames differ in each case.

**Fallback.** If a case gives the same frame, #415 counts that frame in `skipped`, and spec 17.5 records the case as a limit of T16: the `differ` of each case is its measure.

Record: `J8` | D26 | front=<ms of each capture, bytes of each, differ yes|no, click cdp or evaluate, visibilityState>; background_tab=<the same>; behind_window=<the same>

```js snippet=j8
(() => {
  // Page.captureScreenshot on a background tab (J8). README.md, J8, has the steps.
  const DONE = 'document.getElementById("done").textContent';
  const one = (c) => (c.ok ? `${c.ms} ms ${c.bytes} bytes` : `failed ${c.error}`);
  const shot = async (T) => {
    const a = await inv4.capture(T);
    const vis = await inv4.attempt(() => inv4.evalIn(T, "document.visibilityState"), 5000);
    const visText = vis.ok ? vis.value : `visibility error ${vis.error}`;
    // A first capture that failed (a hidden tab can stall it) skips the rest of the case,
    // so two stalled cases stay inside the limit of the part.
    if (!a.ok) return { a, b: a, differ: false, text: `first ${one(a)}, second skipped, differ no, click none, ${visText}` };
    const clicked = await inv4.attempt(() => inv4.clickSel(T, "#step1", { limit: 3000 }), 15000);
    await inv4.sleep(500);
    let how = "cdp";
    const after = await inv4.attempt(() => inv4.evalIn(T, DONE), 5000);
    if (!after.ok || after.value !== "Step 1 done") {
      how = "evaluate";
      await inv4.attempt(() => inv4.evalIn(T, 'document.getElementById("step1").click()'), 5000);
      await inv4.sleep(300);
    }
    const b = await inv4.capture(T);
    const differ = a.ok && b.ok && a.sha !== b.sha;
    const clickText = clicked.ok ? "" : ` (cdp click error ${clicked.error})`;
    return { a, b, differ, text: `first ${one(a)}, second ${one(b)}, differ ${inv4.yesNo(differ)}, click ${how}${clickText}, ${visText}` };
  };
  inv4.row("J8", {
    main: async () => {
      const record = inv4.blank(["front", "background_tab", "behind_window"]);
      const fails = [];
      const detail = {};
      const links = [];
      const windows = [];
      const url = inv4.page("m4/steps.html");
      // run gives one case its record and its check, and a throw of the case fails only it.
      const run = async (name, setup) => {
        try {
          const T = await setup();
          const r = await shot(T);
          record[name] = r.text;
          detail[name] = { a: r.a, b: r.b };
          if (!r.a.ok || !r.b.ok) fails.push(`D26: the ${name} capture failed: ${r.a.ok ? r.b.error : r.a.error}`);
          else if (!r.differ) fails.push(`D26: the ${name} gave the same frame after a change of the page`);
        } catch (thrown) {
          record[name] = `not measured: ${inv4.errorText(thrown)}`;
          fails.push(`not measured: the ${name} case: ${inv4.errorText(thrown)}`);
        }
      };
      const linked = async (tabId) => {
        const L = await inv4.link(tabId);
        links.push(L);
        return L.t;
      };
      let w1 = null;
      try {
        await run("front", async () => {
          w1 = await inv4.openWindow(url);
          windows.push(w1.windowId);
          return linked(w1.tabId);
        });
        await run("background_tab", async () => {
          if (w1 === null) throw new Error("no front window");
          const t2 = await inv4.openTab(url, { windowId: w1.windowId });
          await inv4.openTab(inv4.page("m4/script.html"), { windowId: w1.windowId });
          return linked(t2);
        });
        await run("behind_window", async () => {
          const w2 = await inv4.openWindow(url, { left: 80, top: 80 });
          windows.push(w2.windowId);
          const T = await linked(w2.tabId);
          const w3 = await inv4.openWindow(inv4.page("m4/script.html"), { left: 80, top: 80 });
          windows.push(w3.windowId);
          return T;
        });
        return inv4.done("J8", record, fails, detail);
      } finally {
        for (const L of links) await L.stop();
        for (const id of windows) await inv4.closeWindow(id);
      }
    },
  });
})();
```

## `J9`: The file chooser intercept

Question Q10 (research). Decisions D23 and AM30. Owner #404. Page: `m4/upload.html` (the button mode: "Choose file" `#choose` clicks the hidden file input `#file`). Kind `start+ui`. The row never clicks with the intercept off, so no file panel of macOS opens: it does not measure Q9 (AM30).

**Default.** `Page.setInterceptFileChooserDialog` with `enabled: true` works through `chrome.debugger`. A click on a control that opens a file chooser then gives `Page.fileChooserOpened` with a `backendNodeId` in 2 seconds, and no file panel of macOS opens.

**Steps.**

1. Open the page, `link` the tab, and the `backendNodeId` of the hidden `#file`.
2. The intercept on. If it fails: no click at all, and the row goes to step 7.
3. `windows` before the click.
4. A CDP click on "Choose file" (the click of `act`; the page calls `file.click()`), and a wait for `Page.fileChooserOpened` up to 4 s from the start of the click. The time from the start of the click, `mode`, and `backendNodeId`.
5. `windows` again: a panel is a new onscreen window of the Chrome pid, or a new one above layer 0. With no event: `key-escape` (it closes a panel if one opened), `windows` again into `detail`, and no `DOM.setFileInputFiles`.
6. With the event: `DOM.setFileInputFiles` with `note.txt` on the `backendNodeId` of the event, then "Send", and the `/upload` line of the server log, as in J7.
7. The intercept off, and `DOM.disable`. `finally` detaches and closes the window.

**Pass.** The event comes in 2 s with the `backendNodeId` of the hidden file input, no panel shows while the intercept is on, and the server gets `note.txt` with its SHA-256.

**Fallback (D23).** Only an input ref works, and another ref gets `bad_args` with the fix "Use read_page with filter all to find the file input." The defect tells #404. The fallback never clicks a control, so it opens no file panel either. Its measure is the `abs` case of J7.

Record: `J9` | D23, AM30 | node=<backendNodeId of the hidden #file>; intercept_on=<reply>; windows_before=<rows, above>; opened=<ms from the start of the click, mode, backendNodeId, same node yes|no, or none in 4 s>; windows_during=<rows, above>; panel=<no|yes>; escape=<rc of key-escape, or not needed>; files=<reply of DOM.setFileInputFiles on the event node>; upload=<name, size, sha256 same yes|no, or none>; intercept_off=<reply>

```js snippet=j9
(() => {
  // The file chooser intercept (J9). README.md, J9, has the steps. The row never clicks
  // with the intercept off, so no file panel of macOS opens (AM30).
  const isUpload = (l) => String(l.path ?? "").startsWith("/upload?");
  inv4.row("J9", {
    main: async (plan) => {
      const record = inv4.blank(["node", "intercept_on", "windows_before", "opened", "windows_during", "panel", "escape", "files", "upload", "intercept_off"]);
      const fails = [];
      const detail = {};
      let L = null;
      const win = await inv4.openWindow(inv4.page("m4/upload.html"));
      const tabId = win.tabId;
      try {
        L = await inv4.link(tabId);
        const node = await inv4.attempt(() => inv4.nodeOf(L.t, "#file"), 5000);
        record.node = node.ok ? String(node.value.backendNodeId) : `error ${node.error}`;
        const on = await inv4.raw(L.t, "Page.setInterceptFileChooserDialog", { enabled: true });
        record.intercept_on = inv4.replyText(on);
        if (!on.done || !on.ok) {
          for (const key of ["windows_before", "opened", "windows_during", "panel", "escape", "files", "upload"]) {
            record[key] = "not measured: the intercept failed, so no click";
          }
          fails.push(`D23: Page.setInterceptFileChooserDialog gave ${record.intercept_on} through chrome.debugger, so the row made no click`);
        } else {
          const before = await inv4.windowsRead();
          record.windows_before = before.text;
          const m = inv4.mark();
          const t0 = Date.now();
          const clicked = await inv4.attempt(() => inv4.clickSel(L.t, "#choose"));
          const start = clicked.ok ? clicked.value.t0 : t0;
          detail.click = clicked.ok ? `press ${inv4.brief(clicked.value.press)}, release ${inv4.brief(clicked.value.release)}` : `error ${clicked.error}`;
          const ev = await inv4.waitEvent((e) => e.tab === tabId && e.method === "Page.fileChooserOpened", Math.max(0, start + 4000 - Date.now()), m);
          const waited = Date.now() - start;
          const during = await inv4.windowsRead();
          record.windows_during = during.text;
          const read = [before.rows, before.above, during.rows, during.above].every(Number.isFinite);
          const panel = read && (during.rows > before.rows || during.above > before.above);
          record.panel = read ? inv4.yesNo(panel) : "not measured: no windows read";
          if (ev === null) {
            record.opened = `none in ${waited} ms`;
            record.escape = `rc ${(await inv4.ask("key-escape", "", 15000)).rc}`;
            detail.windows_after_escape = (await inv4.windowsRead()).text;
            record.files = "not sent: no event";
            record.upload = "none";
            fails.push(`D23: no Page.fileChooserOpened in ${waited} ms through chrome.debugger`);
          } else {
            const p = ev.params;
            const ms = ev.t - start;
            const same = node.ok && p.backendNodeId === node.value.backendNodeId;
            record.opened = `${ms} ms, mode ${p.mode}, node ${p.backendNodeId ?? "none"}, same node ${inv4.yesNo(same)}`;
            record.escape = "not needed";
            if (ms > 2000) fails.push(`D23: Page.fileChooserOpened came after ${ms} ms, over 2 s`);
            if (!same) fails.push(`D23: the event names node ${p.backendNodeId ?? "none"}, the hidden file input is ${record.node}`);
            const seen = (await inv4.logForm("upload")).filter(isUpload).length;
            record.files = inv4.replyText(await inv4.raw(L.t, "DOM.setFileInputFiles", { files: [plan.files.abs], backendNodeId: p.backendNodeId }));
            const sent = await inv4.attempt(() => inv4.clickSel(L.t, "#send"));
            detail.send = sent.ok ? "ok" : `error ${sent.error}`;
            const lines = await inv4.waitLog("upload", isUpload, 5000, seen + 1);
            const line = lines.length > seen ? lines[lines.length - 1] : null;
            const form = line?.form ?? null;
            const sha = form !== null && form["file.sha256"] === plan.files.sha256;
            record.upload = line === null ? "none" : form === null || form["file.name"] === undefined ? "a line with no file" : `${form["file.name"]} ${form["file.size"]} sha256 same ${inv4.yesNo(sha)}`;
            if (form === null || form["file.name"] !== plan.files.name || !sha) fails.push("D23: the server got no note.txt after setFileInputFiles on the event node");
          }
          if (panel) fails.push("D23: a file panel showed with the intercept on");
        }
        record.intercept_off = inv4.replyText(await inv4.raw(L.t, "Page.setInterceptFileChooserDialog", { enabled: false }));
        detail.dom_off = inv4.replyText(await inv4.raw(L.t, "DOM.disable"));
        return inv4.done("J9", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J10`: Runtime.evaluate with no Runtime.enable

Contradiction C1, question Q11 (research). Decisions D18, D31, and AM5. Owners #406 and #416. Page: `m4/script.html` (title "LBA m4 script"). `eval_js` has no `frame` (AM5), so the row runs only in the top session.

**Default.** `Runtime.evaluate` with `returnByValue: true`, `awaitPromise: true`, `userGesture: false`, and `timeout: 10000` answers with no `Runtime.enable`, and sends no `Runtime` event (chrome-apis 3).

**Steps.**

1. Open the page, `link` the tab, and a mark. No command of the part turns `Runtime` on.
2. Four evaluations, each with a deadline of 15 s: `document.title`; a promise that resolves to `lba-j10-late` after 100 ms; `throw new Error("LBA-THROW-1")`; and last `while (true) {}` with `timeout: 1000` (a renderer that ignores the timeout hangs, so it goes last). Each reply, its `exceptionDetails`, and its time.
3. `document.title` once more, with `timeout: 10000`: it shows whether the page still answers after the time limit of the loop.
4. 500 ms, then each `Runtime` event of the tab since the mark, on each session.
5. The measure of the fallback: `Runtime.enable`, the loop `while (true) {}` with `timeout: 1000` again, then `Runtime.disable`. It comes after step 4, so its events do not count there.

**Pass.** Each call answers with no enable. The title comes back, and the promise gives its value after 100 ms or more. The throw and the time limit give `exceptionDetails`. No `Runtime` event comes.

**Fallback (D18).** `Runtime.enable` and `Runtime.disable` inside the call, as the old 18.1 row says. The defect tells #406 and #416. `fallback_loop` is its measure for the time limit.

Record: `J10` | D18, D31, AM5 | title=<value or error, ms>; promise=<value or error, ms>; throw=<exceptionDetails text, ms>; loop=<exceptionDetails text or no reply, ms>; after_loop=<value or error, ms>; runtime_events=<Runtime events on each session of the tab: method:count, or none>; fallback_loop=<the loop inside Runtime.enable and Runtime.disable: exceptionDetails text or no reply, ms, and the two replies>

```js snippet=j10
(() => {
  // Runtime.evaluate with no Runtime.enable (J10). README.md, J10, has the steps. No
  // command of this part turns Runtime on.
  const valueText = (o) => (o.kind === "resolved" ? `${JSON.stringify(o.value)}, ${o.ms} ms` : `${o.text}, ${o.ms} ms`);
  inv4.row("J10", {
    main: async () => {
      const record = inv4.blank(["title", "promise", "throw", "loop", "after_loop", "runtime_events", "fallback_loop"]);
      const fails = [];
      const detail = {};
      let L = null;
      const win = await inv4.openWindow(inv4.page("m4/script.html"));
      const tabId = win.tabId;
      try {
        L = await inv4.link(tabId);
        const m = inv4.mark();
        const run = async (expression, timeout) => inv4.outcome(await inv4.evaluate(L.t, expression, { timeout, ms: 15000 }));
        const title = await run("document.title", 10000);
        const promise = await run('new Promise((done) => setTimeout(() => done("lba-j10-late"), 100))', 10000);
        const thrown = await run('throw new Error("LBA-THROW-1")', 10000);
        const loop = await run("while (true) {}", 1000);
        const after = await run("document.title", 10000);
        await inv4.sleep(500);
        record.title = valueText(title);
        record.promise = valueText(promise);
        record.throw = `${thrown.text}, ${thrown.ms} ms`;
        record.loop = `${loop.text}, ${loop.ms} ms`;
        record.after_loop = valueText(after);
        record.runtime_events = inv4.counts(inv4.pick({ tab: tabId, prefix: "Runtime.", from: m }));
        // The measure of the fallback (D18), after the count above.
        const on = await inv4.raw(L.t, "Runtime.enable", {}, 5000);
        const loopOn = await run("while (true) {}", 1000);
        const off = await inv4.raw(L.t, "Runtime.disable", {}, 5000);
        record.fallback_loop = `${loopOn.text}, ${loopOn.ms} ms, Runtime.enable ${inv4.replyText(on)}, Runtime.disable ${inv4.replyText(off)}`;

        for (const [name, o] of [["title", title], ["promise", promise]]) {
          if (o.kind !== "resolved") fails.push(`C1: Runtime.evaluate with no enable gave ${o.text} for the ${name}`);
        }
        if (thrown.kind === "pending" || thrown.kind === "cdp error") fails.push(`C1: Runtime.evaluate with no enable gave ${thrown.text} for the throw`);
        if (title.kind === "resolved" && title.value !== "LBA m4 script") fails.push(`C1: the title came back as ${JSON.stringify(title.value)}`);
        if (promise.kind === "resolved" && (promise.value !== "lba-j10-late" || promise.ms < 100)) fails.push(`C1: the promise gave ${JSON.stringify(promise.value)} after ${promise.ms} ms`);
        if (thrown.kind !== "rejected" || !thrown.text.includes("LBA-THROW-1")) fails.push(`C1: the throw gave no exceptionDetails with LBA-THROW-1: ${thrown.text}`);
        if (loop.kind === "pending") fails.push(`D18: the timeout of 1000 ms did not stop the loop: ${loop.text}`);
        else if (loop.kind !== "rejected") fails.push(`D18: the timeout of 1000 ms gave ${loop.text} after ${loop.ms} ms, not exceptionDetails`);
        if (after.kind !== "resolved") fails.push(`D18: after the loop the page gave ${after.text} for the title`);
        if (record.runtime_events !== "none") fails.push(`C1: Runtime.evaluate with no enable sent ${record.runtime_events}`);
        return inv4.done("J10", record, fails, detail);
      } finally {
        if (L !== null) await L.stop();
        await inv4.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J11`: The clipboard read through the offscreen document in a background agent window

Question: the fallback of D33 that the person chose after J2 (#528, option 1). Decisions D32, D33, and AM30. Owner #416. Page: `m4/clipboard.html`. Kind `start+ui`, steps `s:j11+,o:j11b`. The row runs the read path that ships: `readClipboard` of the built `extension/src/clipboard_read.ts`, which the rows file of the test copy imports (see [The test copy](#the-test-copy)), with the permissions `clipboardRead` and `offscreen` of the product manifest. The read opens `offscreen.html`, which pastes into a textarea of its own (`extension/src/offscreen.ts`), and closes it.

**Default.** In a background agent window, a read through the offscreen document with `clipboardRead` resolves with the text on the pasteboard, and Chrome shows no prompt of its own.

**Steps.**

1. **j11** (`s:j11+`, the Chrome keeps running): open the agent window on the page, and keep its window id and tab id in the state of the worker and in `chrome.storage.session` (`inv4_j11`).
2. `run.sh` waits 5 s and runs `scratch second`: a window in front, as a window of the person.
3. **j11b** (`o:j11b`, started by `chrome.windows.onCreated`): after 1.5 s, find the agent window (the state of the worker, else the store, else a tab query), and record which window Chrome focused last and `windows`.
4. `pb-write lba-inv-clip-1`, then the count of the offscreen documents of the extension (`chrome.runtime.getContexts` with `OFFSCREEN_DOCUMENT`).
5. The read: `inv4_read_clipboard()` with a deadline of 10 s. Its `ok` and the class of its text (through `clipClass` at once) go to the record, with its time. Then whether a debugger is attached to the agent tab (`chrome.debugger.getTargets`), 1 s, `pb-read`, `bubble`, and `windows`.
6. The warm read: `pb-write lba-inv-clip-2`, the read again, 1 s, `pb-read`, and `bubble`.
7. Which window Chrome focused last, the count of the offscreen documents again, and the permission names of the manifest of the test copy (`chrome.runtime.getManifest().permissions`). The part sends no CDP command: no attach and no focus emulation. `finally` closes the agent window, and `run.sh` stops Chrome after the step.

**Pass.** Both reads resolve with `ok: true` and the class of the text on the pasteboard (`lba-inv-clip-1`, then `lba-inv-clip-2`). No bubble shows after either. No offscreen document is left after the reads. A bubble read that is `not measured` is a failed check (run `INV4_ONLY=J11` again), and so is an agent window that Chrome focused last before the read: the row then did not measure a background window. `contexts_before`, `cdp`, `windows_read`, `front_after`, and `permissions` are records with no pass rule.

**Fallback.** None in the kit. A failed J11 goes to #416, and the orchestrator asks the person (#528).

Record: `J11` | D32, D33, AM30, #528 | agent_window=<window id, tab id>; front=<the window in front at the read: second or agent, rows and above of windows>; pb_write_1=<rc of pb-write lba-inv-clip-1>; contexts_before=<count of offscreen documents before the read>; read=<resolved with ok and the class, rejected with the error, or pending, and ms>; cdp=<none sent by the part, and whether a debugger is attached to the agent tab at the read>; pb_at_read=<class>; bubble_read=<yes, no, or not measured, with nodes>; windows_read=<rows, above>; pb_write_2=<rc of pb-write lba-inv-clip-2>; warm_read=<as read>; pb_at_warm=<class>; bubble_warm=<yes, no, or not measured, with nodes>; front_after=<the window in front after the reads: second or agent>; contexts_after=<count of offscreen documents after the reads>; permissions=<the permission names of the manifest of the test copy>

```js snippet=j11
(() => {
  // The clipboard read through the offscreen document in a background agent window (J11).
  // README.md, J11, has the steps. The read is readClipboard of the built
  // extension/src/clipboard_read.ts, which the rows file imports. A text that can come from
  // the pasteboard enters the record only through inv4.clipClass. The part sends no CDP
  // command.
  const KEY = "inv4_j11";
  const PAGE = "m4/clipboard.html";
  const READ_MS = 10000;
  const known = (c) => inv4.CLASSES.includes(c);
  const bubbleText = (b) => (b.nodes.length === 0 ? b.shown : `${b.shown}, ${b.nodes.join(" / ")}`);
  const findAgent = async () => {
    if (globalThis.inv4_j11 !== undefined) return { ...globalThis.inv4_j11, from: "worker" };
    const stored = (await chrome.storage.session.get(KEY))[KEY];
    if (stored !== undefined) return { ...stored, from: "storage" };
    const tab = (await chrome.tabs.query({})).find((t) => (t.url ?? "").includes(`/${PAGE}`));
    return tab === undefined ? null : { windowId: tab.windowId, tabId: tab.id, from: "query" };
  };
  const inFrontOf = async (agent) => {
    const last = await inv4.attempt(() => inv4.frontWindow(), 5000);
    return last.ok ? (last.value === agent.windowId ? "agent" : "second") : `not measured: ${last.error}`;
  };
  // offscreen counts the offscreen documents of the extension.
  const offscreen = async () => {
    const got = await inv4.attempt(() => chrome.runtime.getContexts({ contextTypes: ["OFFSCREEN_DOCUMENT"] }), 5000);
    return got.ok ? String(got.value.length) : `not measured: ${got.error}`;
  };
  const attached = async (tabId) => {
    const got = await inv4.attempt(() => chrome.debugger.getTargets(), 5000);
    if (!got.ok) return `not measured: ${got.error}`;
    const target = got.value.find((t) => t.tabId === tabId);
    return target === undefined ? "no target" : inv4.yesNo(target.attached);
  };
  // read runs one readClipboard with a deadline and keeps only ok and the class of the
  // text: the raw reply goes at once.
  const read = async () => {
    const state = await inv4.timed(Promise.resolve().then(() => globalThis.inv4_read_clipboard()), READ_MS);
    const reply = state.value;
    state.value = null;
    if (!state.done) return { kind: "pending", ms: READ_MS, text: `pending, no reply in ${READ_MS} ms` };
    if (!state.ok) return { kind: "rejected", ms: state.ms, text: `rejected ${state.error}` };
    const ok = reply?.ok === true;
    const cls = inv4.clipClass(reply?.text);
    return { kind: "resolved", ms: state.ms, ok, cls, text: `resolved ok ${ok}, ${cls}` };
  };
  inv4.row("J11", {
    j11: async () => {
      const win = await inv4.openWindow(inv4.page(PAGE));
      const ids = { windowId: win.windowId, tabId: win.tabId };
      globalThis.inv4_j11 = ids;
      await chrome.storage.session.set({ [KEY]: ids });
      return inv4.done("J11", { agent_window: `window ${ids.windowId}, tab ${ids.tabId}` }, [], {});
    },
    j11b: async () => {
      const record = inv4.blank(["front", "pb_write_1", "contexts_before", "read", "cdp", "pb_at_read", "bubble_read", "windows_read",
        "pb_write_2", "warm_read", "pb_at_warm", "bubble_warm", "front_after", "contexts_after", "permissions"]);
      const fails = [];
      const detail = {};
      let agent = null;
      try {
        await inv4.sleep(1500);
        agent = await findAgent();
        if (agent === null) throw new Error(`no agent window with ${PAGE}`);
        detail.agent = `${agent.from}: window ${agent.windowId}, tab ${agent.tabId}`;
        const inFront = await inFrontOf(agent);
        record.front = `${inFront}, ${(await inv4.windowsRead()).text}`;
        record.pb_write_1 = await inv4.pbWrite(inv4.CLIP1);
        record.contexts_before = await offscreen();

        const first = await read();
        record.read = `${first.text}, ${first.ms} ms`;
        record.cdp = `none sent by the part, agent tab attached ${await attached(agent.tabId)}`;
        await inv4.sleep(1000);
        const pbR = await inv4.pbRead();
        record.pb_at_read = pbR;
        const bR = await inv4.bubble();
        record.bubble_read = bubbleText(bR);
        record.windows_read = (await inv4.windowsRead()).text;

        record.pb_write_2 = await inv4.pbWrite(inv4.CLIP2);
        const warm = await read();
        record.warm_read = `${warm.text}, ${warm.ms} ms`;
        await inv4.sleep(1000);
        const pbW = await inv4.pbRead();
        record.pb_at_warm = pbW;
        const bW = await inv4.bubble();
        record.bubble_warm = bubbleText(bW);
        record.front_after = await inFrontOf(agent);
        record.contexts_after = await offscreen();
        record.permissions = (chrome.runtime.getManifest().permissions ?? []).join(",");

        if (inFront !== "second") fails.push(`not measured: the window that Chrome focused last before the read was ${inFront}, so the row did not measure a background window`);
        for (const [name, r, pb, want] of [["read", first, pbR, inv4.CLIP1], ["warm read", warm, pbW, inv4.CLIP2]]) {
          if (r.kind !== "resolved") fails.push(`#528: the ${name} through the offscreen document did not resolve: ${r.text}`);
          else if (!r.ok) fails.push(`#528: the ${name} gave ok false, class ${r.cls}`);
          else if (r.cls !== (known(pb) ? pb : want)) fails.push(`#528: the ${name} gave ${r.cls}, the pasteboard held ${pb}`);
          else if (r.cls !== want) fails.push(`not measured: the pasteboard held ${pb} at the ${name}, not ${want}`);
        }
        for (const [when, b] of [["read", bR], ["warm read", bW]]) {
          if (b.shown === "yes") fails.push(`#528: Chrome showed its own prompt after the ${when}: ${b.nodes.join(" / ")}`);
          else if (b.shown !== "no") fails.push(`not measured: the bubble read after the ${when}: ${b.shown}`);
        }
        if (record.contexts_after !== "0") fails.push(`#528: offscreen documents after the reads: ${record.contexts_after}, not 0`);
        return inv4.done("J11", record, fails, detail);
      } finally {
        if (agent !== null) await inv4.closeWindow(agent.windowId);
      }
    },
  });
})();
```
