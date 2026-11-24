# M2.2 investigation kit

This kit answers the rows J1 to J12 of the M2.2 investigation (#244, plan decision D3, gate step INV of plan 7.3) on a scratch Chrome beside the real Chrome, with no person (spec 17.1, "Gate runs", and D4). One run writes `$LBA_GATE_OUT/records-m22.md`, one dated row for each row of the kit. Each row tests a default of the plan on a real Chrome, because the research read docs and Chromium source and ran nothing. A default that the run does not confirm gets an issue with the label `found-by:INV`, against the issue that owns the default, with its fallback. `records-m22.md` in this folder is the copy of the run of record (plan 7.5), and spec 17.4, "Investigation records", has one line for each row.

Each row below has one section, one `Record:` line, and its snippets. `run.sh` has the list of rows. The code is the source of truth. If this file and the code differ, fix this file.

## Run

`make investigate-m22` is the only way to a real run. It holds the display awake, runs `make gate-preflight`, builds the tools, and runs `run.sh`. It starts scratch Chromes beside the user's Chrome, so do not run `run.sh` by hand with no flag. The run takes about 10 minutes, takes the keyboard focus for some seconds at its setup and at each row with the shell help, and needs the internet for J9.

These forms touch no tool, and each needs no `M1_BIN`:

```sh
GATE_DRY_RUN=1 make investigate-m22                # a dry preflight, then a dry run.sh
test/investigate/m22/run.sh --dry-run              # prints each row, checks this file, runs node --check
test/investigate/m22/run.sh --snippets <dir>       # writes each snippet to <dir>/<name>.js
bash -n test/investigate/m22/run.sh
```

| Variable | Default | Meaning |
|---|---|---|
| `M1_BIN` | none | The folder of `scratch`, `uidrive`, `lba`, `probe`, and `server`. A real run needs it. |
| `INV22_POLL` | `0.3` | The seconds between two reads of the server log. |
| `INV22_ONLY` | empty | The ids of the rows to run, split by spaces, such as `J5 J9`. Each other row gets a failed row that says it did not run. An id that names no row fails the run before any step. J1 and J2 need J3 in the same run, and so does J4 (see [Download safety](#download-safety)). A run clears the records and the evidence of the run before it. |

A run leaves these files in `$LBA_GATE_OUT`:

| Path | What it is |
|---|---|
| `records-m22.md` | The 12 rows in the order of the ids, then the line of `END`, then the line of the real Downloads folder. |
| `evidence/` | For each step `<run>.result` (the whole answer, with `detail`), `<run>.tap` (the gate tap lines of the step), and `<run>.chunks` or `<run>.lines`. The AX files and images of the shell help, `wants.log`, and the files `download-safe` and `debug-download-safe`. |
| `snippets/` | The snippets of this file. |
| `ext-inv22/` | The test copy of the extension (see below). |
| `pages/` | The copy of `test/pages` that the server serves, with `inv22/` for the plan and the answers of the shell help. |
| `server.log` | One JSON line for each request to the test server. |
| `real-downloads.before`, `.after` | The count and a hash of the names in the real `~/Downloads`, and the names that a download of the run would have. No other name of that folder is in a file of the run. |

## Order of a run

1. `scratch prepare`, a listing of the real `~/Downloads`, the server with a copy of `test/pages`, the test copy (it holds the port of the server), one `scratch setup` of that copy (the setup takes the keyboard focus for about 5 seconds), a pin of the toolbar button for J10, and `lba register`.
2. The rows, in the order of the list in `run.sh`: J3 first, then J1, J2, and J4 to J12. Each row has steps:
   - A **start** step (`s:<part>`) writes the plan file `pages/inv22/plan.json`, starts a normal scratch Chrome (`scratch start`, with `--profile-directory` as its only flag), serves the shell help, and waits for the result. The boot file of the test copy reads the plan at the worker start and runs the part of the row that it names. The step then writes an idle plan and runs `scratch stop`. A row that decides a design runs in a start step, because a flagged Chrome can differ (`test/investigate/m2/README.md`, "Order of a run"). With `s:<part>+` the Chrome keeps running for the next step, and an **open** step (`o:<part>`) runs its part on that Chrome after a new window from `scratch second` (one more Chrome process with `--profile-directory` as its only flag, which hands off to the running Chrome, as a person does from the Dock), and then stops it. Only J8 uses these two.
   - A **debug** step runs a snippet in its own `scratch debug` Chrome, a flagged Chrome with the snippet evaluated in the LBA worker, as in M2.1. Its plan has the kind `debug`, so the boot file runs nothing there.
3. `END` runs `scratch stop --pass`, which shows that the pids of the real Chrome are the same as before the run. Then the real `~/Downloads` is listed again, and a change fails the run.

## The test copy

`run.sh` makes `ext-inv22` from the built extension and changes only the copy, as `tap_install` of G3 does. `extension/` has none of this:

- `manifest.json` gets the permissions `downloads`, `notifications`, and `declarativeNetRequest` where they are absent, and `host_permissions` with the one host `http://127.0.0.1/*`, the page server. `localhost` stays out, so the block rules of J5 have no host permission for the host that they block.
- `dist/inv22_boot.js` is `inv22_boot.js` of this folder, with the port of the server in its line `const BASE = "..."`.
- `dist/gate_tap.js` is the gate tap (`test/gate/tap/gate_tap.js`, #242), with the port of the server in its line `const TAP = "..."`, so the server log gets its `stored`, `created`, `notify_create`, and `notify_ids` lines (`test/gate/README.md`, "The kinds of #242").
- `dist/inv22_rows.js` holds the start fences of this file, in the order of the rows.
- `dist/worker.js` gets `import "./inv22_boot.js";`, `import "./gate_tap.js";`, and `import "./inv22_rows.js";` before its first line. The boot file loads before the tap, so it keeps the `chrome.tabs.get` of Chrome, and its waits add no tap line.
- `inv22_buttons.html` and `inv22_buttons.js` go beside `lba.css` (J10), and `inv22_icon.png` is a 48 by 48 icon for the notification of J7.

## The boot file

`inv22_boot.js` sets `globalThis.inv22`, which both kinds of snippet use:

- The logs, each entry with `t`, the `Date.now()` of its arrival: `events` (CDP events of each session), `detaches`, `created`, `updated` (`tabs.onUpdated`), `nav` (the `webNavigation` events), `downloads` (`downloads.onCreated` and `onChanged`), and `pageReports` (the messages of `inv22_buttons.html`). A check reads from a mark, so an old entry never counts.
- The helpers of the M2.1 prelude: `attach`, `send`, `evalIn`, `click` and `clickSel` (a CDP click, as `act` does), `typeText` (`Input.dispatchKeyEvent`, as `typeText` of `extension/src/keys.ts`), `axNodes`, `openWindow`, `openTab`, `track` and `timed` for a reply that may never come.
- `dlDecline`, the decline of D38: `cancel`, then `removeFile` and `erase` if the item is complete. An interrupted item gets the `cancel` too, because it can keep its partial file for a resume.
- `ask(action, arg)`, the shell help, and `listing()`, a list of the Downloads folder of the scratch home through it.
- `row(id, parts)`: each start fence registers the parts of its row. `part(id, name)` gives a debug snippet the part of a start fence, so J3 and J11 have one copy of their code.
- The start runner. At each worker start it reads `inv22/plan.json`. For a plan with the kind `start` it runs the part one time for each run id (a worker that wakes again in the same Chrome finds the id in `chrome.storage.session` and runs nothing), calls an extension API every 5 s so the worker lives through a long wait, and posts the result. The result goes as base64 chunks, each a form post `POST /204?page=inv22&ev=chunk&run=<run>&i=<i>` with the field `d`, so the server log keeps it in `form.d`, and then `GET /204?page=inv22&ev=done&run=<run>&n=<count>`. It also posts `ev=begin` at the start of a part, so a step that gets no result says whether the worker began.

## Shell help

Some rows need an act that only the system can do: a key, a click as a person does it, a press on the debugger bar, a read of a Save panel, or a list of the Downloads folder. A snippet asks for one act with a request `GET /204?page=inv22&ev=want&id=<run>&n=<k>&v=<action>&a=<arg>`, which the server logs. `run.sh` reads only the requests of the run of the step that runs, from the log lines of that step, while the step runs. It does the act with `uidrive` on the pid of `scratch start` (a start step) or of `scratch pid` (a debug step), so never on the user's Chrome, and answers with the file `pages/inv22/<run>-<k>.json`, which the snippet reads. Every answer has `rc`. The acts are a fixed list, and any other name gets `rc=refused`:

| Action | Arg | What `run.sh` does | Answer |
|---|---|---|---|
| `downloads-list` | none | Lists `$LBA_TEST_CHROME_HOME/Downloads`, after the check that the home is the scratch home of the run (`m1_scratch_home`). No other folder. | `dir` (`present` or `absent`), `files` (JSON: name and size) |
| `save-panel` | none | `uidrive list --role AXSheet`, and `uidrive list --role AXButton --name Save` | `sheet`, `save`: `yes`, `no`, or `not measured: <why>` |
| `panel-open` | none | activate, then `uidrive press` on the toolbar button "Local Browser Agent" (`AXPopUpButton`), the first match when each window has one | `rc`, `t_ms` |
| `buttons-read` | none | `uidrive list --role AXButton` and `--role AXWebArea`, and `uidrive windows` | `buttons` (the frame of each of the four buttons of the site prompt), `area` (the frame of the web area "LBA"), `window` (the front window row) |
| `shot` | image name | `uidrive shot` of the front window to `evidence/<name>.png` | `rc`, `file` |
| `windows` | none | `uidrive windows` | `rows`, `above` (the rows above layer 0) |
| `key-escape` | none | activate, then `uidrive key escape` | `rc` (3 is the focus guard) |
| `ui-click` | `a` to `d` | activate, then `uidrive click-on` on "Report A", "Report B", "Report C" (links), or "Report D" (a button) of `download.html` | `rc`, `t_ms` (epoch ms at the start of the click, the time of the act), `t_after` (after it) |
| `cancel-bar` | none | `uidrive press --role AXButton --name Cancel`, the Cancel of the debugger bar, the first match when each window has one | `rc`, `t_ms` |
| `log-has` | marker | The host and the path of each log line of the step whose path has the marker (letters, digits, dots, hyphens) | `lines` (JSON) |

## Download safety

A run must not write to the real home (`test/gate/README.md`, "The real preferences file", and #244). The rows J1 to J4 download files, so J3 runs first, with one small file:

- If the path of the item is outside the scratch home, or a Save panel shows, J3 declines the item (`cancel`, `removeFile`, `erase`), and its record has `download_safe=no`. Only `download_safe=yes` writes the file `evidence/download-safe`, and J1 and J2 run only with that file: else each is `BLOCKED: the download safety rule`. So a J3 that did not run, or that was blocked, blocks them too.
- The debug part of J3 does the same in a debug Chrome, and only `debug_download_safe=yes` writes `evidence/debug-download-safe`, which J4 needs.
- Each row declines each item that it made, and the last part of J1 and of J2 declines each item of the profile (`dlCleanAll`).
- `END` and the listing after it show that the real `~/Downloads` has the same names before and after the run.

## Record form

The columns of `records-m22.md`:

```
| Date | Chrome | ID | Kind | Spec | Status | Record |
```

- `Kind` is `start`, `start+ui` (a start row that uses the shell help), `debug`, or `start+debug` (a row with start steps and a debug step).
- `Spec` comes from the `Record:` line of the row: the decisions and rulings that it tests, so that an owner issue finds its record.
- `Status` is `verified` when each step ran and each default check of the row holds, and `failed` when a check does not hold or a step was blocked.
- `Record` is `k=v; k=v`. The fields come from the `Record:` line, from the steps in order. A failed check adds `FAIL=<checks, split by " / ">` and `owner=<issue>`, and prints `NOTE FAIL <id> (<owner>): ...`. The exit code does not change for a failed check: the run measured it, and the agent of #244 files the defect.
- A blocked step (a throw, `ok:false`, no result, or the download safety rule) has `BLOCKED: <reason>. <fields so far>`, and the run exits 1 at the end.
- A key of the record line that no step gave prints `not measured: the snippet gave no value`.

**The stop rule of D37.** If no signal ties a download to its tab in the four forms of `download.html` (neither the default signal nor the fallback signal ties all four forms on an attached tab), J2 has `D37_STOP=yes`, and the run prints `NOTE D37-STOP`. Issue #244 then halts before it opens a PR, and the orchestrator asks the person (spec 17.4, Downloads, item 3). J2 gets no defect issue in that case.

The form of a record line in this file is `` Record: `<id>` | <spec> | <k=<what>; k=<what>> ``, at the start of a line.

## Snippets

A snippet is a fence of the form ```` ```js snippet=<name> ````. `run.sh` checks these rules before any step, also in a dry run, and the dry run runs `node --check` on each fence, on `inv22_boot.js`, and on `inv22_buttons.js` when `node` is on the PATH:

- Each row has one section and one record line, each step of the list has its fence (the start fence of a row is named by its id in lower case, such as `j3`, and a debug step names its fence), and each fence has a user.
- The first code line starts `(async () => {` or `(() => {`, and the last line is `})();`. No line starts with `return` at the first column.

A debug snippet returns `{ok:true, records:{<id>:{...}}, fails:{<id>:[...]}, detail:{...}}` through `inv22.item`. A start fence calls `inv22.row("<id>", {<part>: async (plan, log) => ...})`, and each part returns the same form. A `fails` entry names a default that the run did not confirm. Each snippet closes its windows in `finally`.

## Prelude

`run.sh` passes this file before each debug snippet. It waits up to 15 s for `chrome.debugger` and for the boot file in the worker, because a debug run can attach before Chrome adds the extension API (M2.1 record, #165), and it reads the plan of the step.

```js snippet=prelude
(async () => {
  for (const end = Date.now() + 15000; typeof chrome === "undefined" || chrome.debugger === undefined || globalThis.inv22 === undefined;) {
    if (Date.now() > end) throw new Error("no chrome.debugger or inv22 in the worker after 15 s");
    await new Promise((done) => setTimeout(done, 100));
  }
  const reply = await fetch(`${inv22.BASE}/inv22/plan.json`, { cache: "no-store" });
  inv22.plan = await reply.json();
  if (inv22.plan.kind !== "debug") throw new Error(`the plan has the kind ${inv22.plan.kind}, want debug`);
  return true;
})();
```

## Live runs

**2026-11-23, Chrome 158.0.8127.37, beside the real Chrome.** The run of record was `make investigate-m22` on commit 08aac88: the preflight passed, 9 rows `verified`, 3 rows `failed` (J2, J5, and J8, issues #283, #284, and #285), `END` passed, the real Downloads folder had the same names, and make exited 0 after 5 min 35 s. `records-m22.md` in this folder is the copy of its `records-m22.md`, and spec 17.4, "Investigation records", has the facts. Earlier runs of that day fixed the kit:

- J8 got no result: the close of the last window ended the worker, so the read 5 s later never ran. Now the part reports first, closes the window in `next`, and an open step (`o:reopen`) reads the key in the worker of a new window from `scratch second`.
- J9 read the Turnstile widget of the key `1x00000000000000000000AA` 1.5 s after the load, after the page had removed it. Now the part reads at each poll before the removal, and that read is a record with no pass rule.
- J2 took the time of an act after the reply of the release, and a download can start before it (a `blob:` file, at -1 ms), and after the exit of `uidrive click-on` (-6 ms). Now the time of an act is its start (`t0` of `click`, `t_ms` of `ui-click`).
- The paused item of J3: in two runs the pause came first and the item stayed in progress, and in four runs each file of 20 MiB was complete before the pause, also with a hold of its name in `onDeterminingFilename`. The part has no pass rule, so the record says which case came.

After that run of record, the code review of #244 changed the kit, with no effect on the rows of that run: the download safety rule matches a whole field (`download_safe=yes` no longer matches inside `debug_download_safe=yes`; in the run both were `yes`), the listing of the real Downloads folder fails when `ls` fails, a result chunk is 1,360 base64 characters so its form body stays under the 4,096 bytes of the server (the largest chunk of the run was 3,020 bytes), J7 says `no reply` for a call with no reply, and J8 also keeps the worker id in the state of the worker, so `worker` says `same` or `new` with no read of the store (in the run, the `begin` lines of its two parts named two worker ids).

# The rows

## `J1`: The download hold: pause in onCreated, and a late suggest

Decision D38, spec 6.2.1.1 and 17.4, Downloads, item 4. Owner #260. Page: `m22/download.html` with its four forms: A `dl-a` (`<a download>`), B `dl-attachment` (`Content-Disposition: attachment`), C `dl-redirect` (a redirect after 3 s), D `dl-blob` (a `blob:` URL).

1. Four phases, one after the other: pause and decline, pause and allow, suggest and decline, suggest and allow. Each phase opens one tab for each form in one window, attaches it, and clicks the control of the form with a CDP click, as `act` does. One more form, `big`, is B with the `href` set to a file of 5 MB (`/download?size=5242880`). In the phase of pause and decline, the fifth form of J2 (`load`, a `chrome.tabs.update` of a tab to `/download?name=report-load.txt`) gets the same measure.
2. The hold. **pause**: `chrome.downloads.pause` in an `onCreated` listener, at once. **suggest**: a listener of `onDeterminingFilename` that keeps `suggest` and returns `true`, and calls it only at the answer.
3. Right after the hold: the state, `paused`, and `bytesReceived` of each item. A decline phase lists the Downloads folder 1, 16, and 30 s after the last hold, then declines (`dlDecline`, and a late `suggest` after it), and lists the folder again. An allow phase lists the folder at 2 s, allows (`resume`, or `suggest`), waits for the end of the item, lists the folder, and removes the files.
4. "Chrome ends the hold by itself" is the first `onChanged` delta before the answer that shows progress: `paused` to false, a new `state`, or for a suggest hold a new `filename`.

A case text is `hold:<reply>,after:<state,paused,bytes>,ends:<ms and delta|none>,at1:<f>,at16:<f>,at30:<f>,answer:<steps>,left:<f>`, where `<f>` is `none`, `file`, `crdownload`, or `file+crdownload` for the name of that form. An allow case has `final:<state,size>,listed:<size in the folder>`.

Checks: with the default (pause), after a hold of 30 s and a decline, the folder has no file of the form, no `.crdownload` of it, and no `Unconfirmed` file, in all four forms. After an allow of the pause, each of the four files is complete and has its full size in the folder. `no_file` names, for each form, each method that leaves no file. The fallback of the row is the rule of spec 6.2.1.1: the method that leaves no file. The `big` form and the fifth form are records with no pass rule.

Record: `J1` | D38, R1 | pause_a=<case>; pause_b=<case>; pause_c=<case>; pause_d=<case>; pause_big=<case>; suggest_a=<case>; suggest_b=<case>; suggest_c=<case>; suggest_d=<case>; suggest_big=<case>; fifth=<case of the load form, pause>; allow_pause=<form:case for each form>; allow_suggest=<form:case for each form>; unconfirmed=<the Unconfirmed and other .crdownload files of each listing>; no_file=<form:methods that leave no file>; final_folder=<the folder after the cleanup>

```js snippet=j1
(() => {
  // The hold of D38 (J1). README.md, J1, has the steps.
  const NAMES = {
    a: "report-a.txt", b: "report-attachment.txt", c: "report-redirect.txt", d: "report-blob.txt",
    big: "report-big.txt", load: "report-load.txt",
  };
  const CONTROLS = { a: "#dl-a", b: "#dl-attachment", c: "#dl-redirect", d: "#dl-blob", big: "#dl-attachment" };
  const FOUR = ["a", "b", "c", "d"];
  const BIG = 5242880;
  const formOf = (item) => {
    const url = item.url ?? "";
    const final = item.finalUrl ?? "";
    if (url.startsWith("blob:")) return "d";
    if (url.includes("/m22/files/report-a.txt")) return "a";
    if (url.includes("/redirect?") || final.includes(`name=${NAMES.c}`)) return "c";
    for (const form of ["b", "big", "load"]) {
      if (url.includes(`name=${NAMES[form]}`) || final.includes(`name=${NAMES[form]}`)) return form;
    }
    return "";
  };
  const seen = (list, form) => {
    const name = NAMES[form];
    const file = list.files.some((f) => f.name === name);
    const part = list.files.some((f) => f.name === `${name}.crdownload`);
    return file && part ? "file+crdownload" : file ? "file" : part ? "crdownload" : "none";
  };
  // unconfirmed counts the .crdownload files that name no form, such as "Unconfirmed 123.crdownload".
  const unconfirmed = (list) => list.files.filter((f) => f.name.endsWith(".crdownload")
    && !Object.values(NAMES).some((name) => f.name === `${name}.crdownload`)).length;
  const until = async (t) => {
    const wait = t - Date.now();
    if (wait > 0) await inv22.sleep(wait);
  };
  const start = async (tag, forms, windowId, tabs) => {
    for (const form of forms) {
      const tabId = await inv22.openTab(inv22.page("m22/download.html", `?j1=${tag}-${form}`), { windowId });
      tabs.push(tabId);
      if (form === "load") {
        await chrome.tabs.update(tabId, { url: inv22.page("download", `?name=${NAMES.load}`) });
        continue;
      }
      const t = inv22.top(tabId);
      await inv22.attach(tabId);
      if (form === "big") {
        await inv22.evalIn(t, `document.getElementById("dl-attachment").href = "/download?name=${NAMES.big}&size=${BIG}"; true`);
      }
      await inv22.clickSel(t, CONTROLS[form]);
    }
  };
  const phase = async (method, answer, forms, log) => {
    const tag = `${method}-${answer}`;
    log.push(`phase ${tag}`);
    const held = new Map();
    const from = inv22.downloads.length;
    const onCreated = (item) => {
      const form = formOf(item);
      if (form === "" || held.has(item.id)) return;
      const rec = { form, id: item.id, t: Date.now() };
      held.set(item.id, rec);
      if (method === "pause") rec.hold = inv22.track(chrome.downloads.pause(item.id));
    };
    const onDetermining = (item, suggest) => {
      if (!held.has(item.id)) onCreated(item);
      const rec = held.get(item.id);
      if (rec === undefined) {
        suggest();
        return undefined;
      }
      rec.suggest = suggest;
      rec.suggested = false;
      rec.t_determining = Date.now();
      return true;
    };
    const release = (rec) => {
      if (rec.suggest === undefined || rec.suggested) return;
      rec.suggested = true;
      try {
        rec.suggest();
      } catch {
        // The item is gone.
      }
    };
    chrome.downloads.onCreated.addListener(onCreated);
    if (method === "suggest") chrome.downloads.onDeterminingFilename.addListener(onDetermining);
    const win = await chrome.windows.create({ url: "about:blank", focused: true, left: 40, top: 40, width: 1000, height: 760 });
    const tabs = [];
    const cases = {};
    const res = {};
    try {
      await start(tag, forms, win.id, tabs);
      for (const end = Date.now() + 15000; held.size < forms.length && Date.now() < end;) await inv22.sleep(100);
      for (const rec of held.values()) {
        if (rec.hold !== undefined) await inv22.within(rec.hold, 3000);
        rec.after = inv22.dlBrief(await inv22.dlSearch(rec.id));
      }
      const t0 = Date.now();
      const lists = {};
      const marks = answer === "decline" ? [1, 16, 30] : [2];
      for (const at of marks) {
        await until(t0 + at * 1000);
        lists[at] = await inv22.listing();
      }
      const released = Date.now();
      for (const rec of held.values()) {
        if (rec.suggest !== undefined) rec.held_ms = released - rec.t_determining;
        if (answer === "decline") {
          rec.answer = await inv22.dlDecline(rec.id);
          release(rec);
        } else if (method === "pause") {
          rec.answer = `resume:${inv22.brief(await inv22.timed(chrome.downloads.resume(rec.id), 5000))}`;
        } else {
          release(rec);
          rec.answer = "suggest";
        }
      }
      if (answer === "allow") {
        for (const rec of held.values()) {
          for (const end = Date.now() + 20000; Date.now() < end; await inv22.sleep(200)) {
            const now = await inv22.dlSearch(rec.id);
            if (now === null || now.state !== "in_progress") break;
          }
          rec.final = await inv22.dlSearch(rec.id);
        }
      }
      await inv22.sleep(1000);
      const last = await inv22.listing();
      if (answer === "allow") {
        for (const rec of held.values()) rec.cleanup = await inv22.dlDecline(rec.id);
      }
      for (const rec of held.values()) {
        const ends = inv22.downloads.slice(from).find((e) => e.ev === "changed" && e.id === rec.id && e.t < released
          && (e.delta.paused?.current === false || e.delta.state !== undefined
            || (method === "suggest" && e.delta.filename !== undefined)));
        rec.ends = ends === undefined ? "none" : `${ends.t - rec.t}ms ${Object.keys(ends.delta).filter((k) => k !== "id").join("+")}`;
        const hold = rec.hold !== undefined ? inv22.brief(rec.hold)
          : rec.suggest !== undefined ? `suggest held ${rec.held_ms}ms` : "no hold";
        const parts = [`hold:${hold}`, `after:${rec.after}`, `ends:${rec.ends}`];
        for (const at of marks) parts.push(`at${at}:${seen(lists[at], rec.form)}`);
        parts.push(`answer:${rec.answer}`);
        const listed = last.files.find((f) => f.name === NAMES[rec.form]);
        if (answer === "decline") {
          parts.push(`left:${seen(last, rec.form)}`);
        } else {
          parts.push(`final:${rec.final === null ? "gone" : `${rec.final.state},size:${rec.final.fileSize}`}`);
          parts.push(`listed:${listed === undefined ? "none" : listed.size}`);
        }
        cases[rec.form] = parts.join(",");
        res[rec.form] = {
          left: seen(last, rec.form),
          complete: rec.final !== undefined && rec.final !== null && rec.final.state === "complete"
            && listed !== undefined && listed.size === rec.final.fileSize,
        };
      }
      for (const form of forms) if (cases[form] === undefined) cases[form] = "no download in 15 s";
      const counts = marks.map((at) => `at${at}:${unconfirmed(lists[at])}`);
      counts.push(`last:${unconfirmed(last)}`);
      return { cases, res, clean: unconfirmed(last) === 0, unconfirmed: counts.join(","), lists, last,
        held: [...held.values()].map(({ hold, suggest, ...rest }) => ({ ...rest, hold: hold === undefined ? "none" : inv22.brief(hold) })) };
    } finally {
      chrome.downloads.onCreated.removeListener(onCreated);
      if (method === "suggest") chrome.downloads.onDeterminingFilename.removeListener(onDetermining);
      for (const rec of held.values()) release(rec);
      for (const tabId of tabs) await inv22.closeTab(tabId);
      await inv22.closeWindow(win.id);
    }
  };
  inv22.row("J1", {
    main: async (plan, log) => {
      const record = {};
      const fails = [];
      const detail = {};
      const pd = await phase("pause", "decline", [...FOUR, "big", "load"], log);
      const pa = await phase("pause", "allow", [...FOUR, "big"], log);
      const sd = await phase("suggest", "decline", [...FOUR, "big"], log);
      const sa = await phase("suggest", "allow", [...FOUR, "big"], log);
      Object.assign(detail, { pd, pa, sd, sa });
      for (const form of [...FOUR, "big"]) {
        record[`pause_${form}`] = pd.cases[form];
        record[`suggest_${form}`] = sd.cases[form];
      }
      record.fifth = pd.cases.load;
      record.allow_pause = Object.entries(pa.cases).map(([form, text]) => `${form}:${text}`).join(" / ");
      record.allow_suggest = Object.entries(sa.cases).map(([form, text]) => `${form}:${text}`).join(" / ");
      record.unconfirmed = `pause ${pd.unconfirmed}; suggest ${sd.unconfirmed}`;
      const noFile = (p, form) => p.res[form]?.left === "none" && p.clean;
      record.no_file = FOUR.map((form) => {
        const methods = [noFile(pd, form) ? "pause" : "", noFile(sd, form) ? "suggest" : ""].filter(Boolean);
        return `${form}:${methods.join("+") || "neither"}`;
      }).join(",");
      for (const form of FOUR) {
        if (!noFile(pd, form)) {
          fails.push(`D38: after a hold of 30 s with pause in onCreated and a decline, form ${form} leaves ${pd.res[form]?.left ?? "no item"} (unconfirmed ${pd.unconfirmed}); suggest leaves ${sd.res[form]?.left ?? "no item"}`);
        }
        if (pa.res[form]?.complete !== true) fails.push(`D38: after an allow of the pause, the file of form ${form} is not complete: ${pa.cases[form]}`);
      }
      detail.cleanup = await inv22.dlCleanAll();
      record.final_folder = inv22.listText(await inv22.listing());
      return inv22.done("J1", record, fails, detail);
    },
  });
})();
```

## `J2`: The source tab of a download

Decision D37 and its stop rule (spec 17.4, Downloads, items 1 to 3, and 6.2.1.3), rulings R1 and R16. Owner #260. Page: `m22/download.html`, also with `?delay=8s`.

1. **Attached** (`attached_<form>`). For each form A to D, a new tab, attached with the commands of a product attach (`Page.enable`, `Target.setAutoAttach` with `flatten`). A CDP click on the control. Is there a `Page.downloadWillBegin`, on which session, with which `url` and `frameId` (against the main frame of `Page.getFrameTree`)? The time from the event to `onCreated`, both `Date.now()` in the worker, and from the start of the click (the time of the act) to `onCreated`. The `url`, `finalUrl`, and `referrer` of the item. The join of D37: the items created within 2 s of the event whose `url` or `finalUrl` is the `url` of the event.
2. **No debugger** (`plain_<form>`). For each form, a new window with the page, no attach, and the click of a person: `ui-click` of the shell help. No event can come. The fallback signal: the `referrer` or the `url` of the item has the origin of the tab, and `onCreated` comes within 10 s of the click.
3. **The same file** (`same_file`). Two attached tabs (`?j2=same-1` and `?j2=same-2`) click "Report B" within 2 s. The events, the items, the join count of each event, and whether the `referrer` tells the two apart.
4. **The fifth form** (R1). `Page.navigate` of an attached tab to `/download?name=report-navigate.txt`: the `errorText` of the reply, whether the event comes before or after the reply, the time to `onCreated`, and the status, the URL, and the title of the tab after it (`fifth_navigate`). The same with `chrome.tabs.update` on a second attached tab and `report-update.txt` (`fifth_update`).
5. **A `target=_blank` link** (R16, state 2, `blank`). A CDP click on "Report E" of an attached tab. Does Chrome make a new tab (`webNavigation.onCreatedNavigationTarget`), does it stay open, on which session does the event come, and which tab do the `referrer` and the origin of the item name?
6. **After Cancel on the debugger bar** (R16, state 1, `cancel`). An attached tab with `?delay=8s`, a CDP click on "Report C", then `cancel-bar` before the download starts. The reason of the detach, the event, and the fallback signal of the item. This part comes last, because Cancel detaches each tab of the extension.

The signal of an attached tab: `default` when the default ties all four forms (an event on the top session of the tab and a join of one item), else `fallback` when the fallback ties all four, else `none`. `D37_STOP=yes` when it is `none` (the stop rule).

Checks: the default ties each form on an attached tab, the join of the two tabs finds one item for each event, and the fallback names the right tab for each form with no debugger, for the `target=_blank` link, and after Cancel. The fifth form is a record with no pass rule.

Record: `J2` | D37, R1, R16 | attached_a=<case>; attached_b=<case>; attached_c=<case>; attached_d=<case>; plain_a=<case>; plain_b=<case>; plain_c=<case>; plain_d=<case>; same_file=<events, items, join, referrer>; fifth_navigate=<errorText, order, time, tab>; fifth_update=<reply, event, time, tab>; blank=<new tab, event session, referrer, fallback>; cancel=<detach, event, fallback>; signal_default=<form:yes|no>; signal_fallback=<form:yes|no>; signal_plain=<form:yes|no>; signal=<default|fallback|none>; D37_STOP=<yes|no>

```js snippet=j2
(() => {
  // The source tab of D37 (J2). README.md, J2, has the parts.
  const CONTROLS = { a: "#dl-a", b: "#dl-attachment", c: "#dl-redirect", d: "#dl-blob" };
  const NAMES = { a: "report-a.txt", b: "report-attachment.txt", c: "report-redirect.txt", d: "report-blob.txt" };
  const FOUR = ["a", "b", "c", "d"];
  const rel = (url) => {
    if (url === undefined || url === null || url === "") return "none";
    if (url.startsWith("blob:")) return `blob:${inv22.originOf(url) === inv22.originOf(inv22.BASE) ? "[base]" : inv22.originOf(url)}/...`;
    return url.startsWith(inv22.BASE) ? url.slice(inv22.BASE.length) : url;
  };
  const isForm = (item, form) => {
    const both = `${item.url ?? ""} ${item.finalUrl ?? ""}`;
    if (form === "d") return (item.url ?? "").startsWith("blob:");
    if (form === "a") return both.includes("/m22/files/report-a.txt");
    if (form === "c") return both.includes("/redirect?") || both.includes(`name=${NAMES.c}`);
    return both.includes(`name=${NAMES[form]}`);
  };
  const waitCreated = (from, pred, ms) => inv22.poll(inv22.downloads, (e) => e.ev === "created" && pred(e.item), ms, from);
  const willBegin = (from, pred = () => true) => inv22.events.slice(from).filter((e) => e.method === "Page.downloadWillBegin" && pred(e));
  const join = (ev, from) => inv22.downloads.slice(from).filter((e) => e.ev === "created" && Math.abs(e.t - ev.t) <= 2000
    && (e.item.url === ev.params.url || e.item.finalUrl === ev.params.url));
  const originMatch = (item, tabUrl) => inv22.originOf(item.referrer ?? "") === inv22.originOf(tabUrl)
    || inv22.originOf(item.url ?? "") === inv22.originOf(tabUrl);
  const fallbackOk = (made, tabUrl, tAction) => made !== null && tAction > 0 && originMatch(made.item, tabUrl)
    && made.t >= tAction && made.t - tAction <= 10000;
  const itemText = (made) => (made === null ? "item:none"
    : `url:${rel(made.item.url)},final:${rel(made.item.finalUrl)},referrer:${rel(made.item.referrer)}`);
  const attachLike = async (tabId) => {
    const t = inv22.top(tabId);
    await inv22.attach(tabId);
    await inv22.send(t, "Page.enable");
    await inv22.send(t, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true });
    return t;
  };
  const clean = async (made) => {
    if (made !== null) await inv22.dlDecline(made.id);
  };
  const attached = async (form, windowId) => {
    const tabId = await inv22.openTab(inv22.page("m22/download.html", `?j2=a-${form}`), { windowId });
    try {
      const t = await attachLike(tabId);
      const tabUrl = (await inv22.tabGet(tabId)).url;
      const main = (await inv22.send(t, "Page.getFrameTree")).frameTree.frame.id;
      const fromEv = inv22.events.length;
      const fromDl = inv22.downloads.length;
      const clicked = await inv22.clickSel(t, CONTROLS[form]);
      const made = await waitCreated(fromDl, (item) => isForm(item, form), 12000);
      await inv22.sleep(1500);
      const evs = willBegin(fromEv);
      const ev = evs.find((e) => e.tab === tabId && e.session === "") ?? evs[0] ?? null;
      const n = ev === null ? 0 : join(ev, fromDl).length;
      const session = ev === null ? "none" : ev.tab !== tabId ? "other tab" : ev.session === "" ? "top" : "frame";
      const text = [
        `event:${ev === null ? "none" : "yes"}`, `session:${session}`, `ev_url:${ev === null ? "none" : rel(ev.params.url)}`,
        `frame:${ev === null ? "none" : ev.params.frameId === main ? "main" : "other"}`,
        `name:${ev?.params.suggestedFilename ?? "none"}`,
        `dt:${ev !== null && made !== null ? `${made.t - ev.t}ms` : "none"}`, itemText(made), `join:${n}`,
        `since_click:${made === null ? "none" : `${made.t - clicked.t0}ms`}`,
      ].join(",");
      await clean(made);
      return { text, default_ok: ev !== null && session === "top" && n === 1, fallback_ok: fallbackOk(made, tabUrl, clicked.t0), ev, made };
    } finally {
      await inv22.closeTab(tabId);
    }
  };
  const plain = async (form) => {
    const win = await inv22.openWindow(inv22.page("m22/download.html", `?j2=b-${form}`));
    try {
      const tabUrl = (await inv22.tabGet(win.tabId)).url;
      const fromEv = inv22.events.length;
      const fromDl = inv22.downloads.length;
      const reply = await inv22.ask("ui-click", form);
      const made = await waitCreated(fromDl, (item) => isForm(item, form), 12000);
      await inv22.sleep(1000);
      const evs = willBegin(fromEv);
      const tAction = Number(reply.t_ms ?? 0);
      const ok = fallbackOk(made, tabUrl, tAction);
      const text = [
        `rc:${reply.rc}`, `event:${evs.length === 0 ? "none" : `${evs.length} on other tabs`}`, itemText(made),
        `origin:${made === null ? "none" : inv22.yesNo(originMatch(made.item, tabUrl))}`,
        `dt:${made !== null && tAction > 0 ? `${made.t - tAction}ms` : "none"}`, `fallback:${inv22.yesNo(ok)}`,
      ].join(",");
      await clean(made);
      return { text, fallback_ok: ok };
    } finally {
      await inv22.closeWindow(win.windowId);
    }
  };
  const sameFile = async (windowId) => {
    const one = await inv22.openTab(inv22.page("m22/download.html", "?j2=same-1"), { windowId });
    const two = await inv22.openTab(inv22.page("m22/download.html", "?j2=same-2"), { windowId });
    try {
      const t1 = await attachLike(one);
      const t2 = await attachLike(two);
      const urls = [(await inv22.tabGet(one)).url, (await inv22.tabGet(two)).url];
      const fromEv = inv22.events.length;
      const fromDl = inv22.downloads.length;
      await chrome.tabs.update(one, { active: true });
      const c1 = await inv22.clickSel(t1, CONTROLS.b);
      await chrome.tabs.update(two, { active: true });
      const c2 = await inv22.clickSel(t2, CONTROLS.b);
      for (const end = Date.now() + 8000; Date.now() < end; await inv22.sleep(100)) {
        if (inv22.downloads.slice(fromDl).filter((e) => e.ev === "created" && isForm(e.item, "b")).length >= 2) break;
      }
      await inv22.sleep(1500);
      const items = inv22.downloads.slice(fromDl).filter((e) => e.ev === "created" && isForm(e.item, "b"));
      const evs = willBegin(fromEv);
      const counts = evs.map((ev) => join(ev, fromDl).length);
      const referrers = items.map((e) => e.item.referrer ?? "");
      const tells = items.length === 2 && referrers[0] !== referrers[1] && referrers.every((r) => urls.includes(r));
      const text = [
        `events:${evs.length}`, `on:${evs.map((e) => (e.tab === one ? "tab1" : e.tab === two ? "tab2" : "other")).join("+") || "none"}`,
        `items:${items.length}`, `join:${counts.join("/") || "none"}`, `apart_ms:${c2.t0 - c1.t0}`, `referrer_tells:${inv22.yesNo(tells)}`,
      ].join(",");
      for (const e of items) await clean(e);
      return { text, ambiguous: counts.length !== 2 || counts.some((n) => n !== 1), counts };
    } finally {
      await inv22.closeTab(one);
      await inv22.closeTab(two);
    }
  };
  const fifth = async (windowId) => {
    const out = {};
    const nav = await inv22.openTab(inv22.page("m22/download.html", "?j2=fifth-navigate"), { windowId });
    try {
      const t = await attachLike(nav);
      const fromEv = inv22.events.length;
      const fromDl = inv22.downloads.length;
      const sent = Date.now();
      const reply = await inv22.timed(inv22.send(t, "Page.navigate", { url: inv22.page("download", "?name=report-navigate.txt") }), 10000);
      const made = await waitCreated(fromDl, (item) => (item.url ?? "").includes("report-navigate.txt"), 8000);
      await inv22.sleep(1500);
      const ev = willBegin(fromEv, (e) => e.tab === nav)[0] ?? null;
      const state = await inv22.tabState(nav);
      const errorText = !reply.done ? "no reply" : reply.ok ? (reply.value.errorText ?? "none") : `error ${reply.error}`;
      const order = ev === null ? "none" : reply.t === null ? "no reply" : ev.t <= reply.t ? "before the reply" : "after the reply";
      out.nav = [
        `errorText:${errorText}`, `reply:${inv22.brief(reply)}`, `event:${order}`,
        `to_created:${made === null ? "none" : `${made.t - sent}ms`}`, itemText(made),
        `tab:${state.status} ${rel(state.url)} "${state.title}"`,
      ].join(",");
      await clean(made);
    } finally {
      await inv22.closeTab(nav);
    }
    const upd = await inv22.openTab(inv22.page("m22/download.html", "?j2=fifth-update"), { windowId });
    try {
      await attachLike(upd);
      const fromEv = inv22.events.length;
      const fromDl = inv22.downloads.length;
      const sent = Date.now();
      const reply = await inv22.timed(chrome.tabs.update(upd, { url: inv22.page("download", "?name=report-update.txt") }), 10000);
      const made = await waitCreated(fromDl, (item) => (item.url ?? "").includes("report-update.txt"), 8000);
      await inv22.sleep(1500);
      const ev = willBegin(fromEv, (e) => e.tab === upd)[0] ?? null;
      const state = await inv22.tabState(upd);
      out.upd = [
        `update:${inv22.brief(reply)}`, `event:${ev === null ? "none" : reply.t !== null && ev.t <= reply.t ? "before the reply" : "after the reply"}`,
        `to_created:${made === null ? "none" : `${made.t - sent}ms`}`, itemText(made),
        `tab:${state.status} ${rel(state.url)} "${state.title}"`,
      ].join(",");
      await clean(made);
    } finally {
      await inv22.closeTab(upd);
    }
    return out;
  };
  const blank = async (windowId) => {
    const tabId = await inv22.openTab(inv22.page("m22/download.html", "?j2=blank"), { windowId });
    let other = null;
    try {
      const t = await attachLike(tabId);
      const tabUrl = (await inv22.tabGet(tabId)).url;
      const fromEv = inv22.events.length;
      const fromDl = inv22.downloads.length;
      const fromNav = inv22.nav.length;
      const fromCreated = inv22.created.length;
      const clicked = await inv22.clickSel(t, "#dl-blank");
      const made = await waitCreated(fromDl, (item) => `${item.url} ${item.finalUrl}`.includes("report-blank.txt"), 8000);
      await inv22.sleep(2000);
      const target = inv22.nav.slice(fromNav).find((e) => e.ev === "onCreatedNavigationTarget" && e.sourceTabId === tabId) ?? null;
      other = target?.tabId ?? inv22.created.slice(fromCreated).find((tab) => tab.openerTabId === tabId)?.id ?? null;
      const stays = other === null ? "no new tab" : (await inv22.tabState(other)).open ? "open" : "closed";
      const evs = willBegin(fromEv);
      const session = evs.length === 0 ? "none" : evs.map((e) => (e.tab === tabId ? (e.session === "" ? "click tab" : "click tab frame")
        : e.tab === other ? "new tab" : "other")).join("+");
      const names = made === null ? "none" : [
        made.item.referrer === tabUrl ? "click tab by referrer" : "",
        inv22.originOf(made.item.url ?? "") === inv22.originOf(tabUrl) ? "click tab by origin" : "",
      ].filter(Boolean).join("+") || "no tab";
      const ok = fallbackOk(made, tabUrl, clicked.t0);
      const text = [
        `new_tab:${other === null ? "no" : "yes"}`, `target_event:${target === null ? "none" : "yes"}`, `stays:${stays}`,
        `event_session:${session}`, itemText(made), `names:${names}`,
        `dt:${made === null ? "none" : `${made.t - clicked.t0}ms`}`, `fallback:${inv22.yesNo(ok)}`,
      ].join(",");
      await clean(made);
      return { text, fallback_ok: ok };
    } finally {
      await inv22.closeTab(tabId);
      if (other !== null) await inv22.closeTab(other);
    }
  };
  const cancelBar = async (windowId) => {
    const tabId = await inv22.openTab(inv22.page("m22/download.html", "?delay=8s&j2=cancel"), { windowId });
    try {
      const t = await attachLike(tabId);
      const tabUrl = (await inv22.tabGet(tabId)).url;
      const fromEv = inv22.events.length;
      const fromDl = inv22.downloads.length;
      const fromDetach = inv22.detaches.length;
      const clicked = await inv22.clickSel(t, CONTROLS.c);
      const cancel = await inv22.ask("cancel-bar");
      const det = await inv22.poll(inv22.detaches, (d) => d.tab === tabId, 5000, fromDetach);
      const made = await waitCreated(fromDl, (item) => isForm(item, "c"), 15000);
      await inv22.sleep(1000);
      const evs = willBegin(fromEv, (e) => e.tab === tabId);
      const ok = fallbackOk(made, tabUrl, clicked.t0);
      const text = [
        `cancel:rc ${cancel.rc}`, `detach:${det?.reason ?? "none"}`,
        `detach_before_download:${det !== null && made !== null ? inv22.yesNo(det.t < made.t) : "unknown"}`,
        `event:${evs.length === 0 ? "none" : "yes"}`, itemText(made),
        `origin:${made === null ? "none" : inv22.yesNo(originMatch(made.item, tabUrl))}`,
        `dt:${made === null ? "none" : `${made.t - clicked.t0}ms`}`, `fallback:${inv22.yesNo(ok)}`,
      ].join(",");
      await clean(made);
      return { text, fallback_ok: ok, linked: det === null };
    } finally {
      await inv22.closeTab(tabId);
    }
  };
  inv22.row("J2", {
    main: async (plan, log) => {
      const record = {};
      const fails = [];
      const detail = {};
      const win = await chrome.windows.create({ url: "about:blank", focused: true, left: 40, top: 40, width: 1000, height: 760 });
      try {
        const a = {};
        for (const form of FOUR) {
          log.push(`attached ${form}`);
          a[form] = await attached(form, win.id);
          record[`attached_${form}`] = a[form].text;
        }
        const b = {};
        for (const form of FOUR) {
          log.push(`plain ${form}`);
          b[form] = await plain(form);
          record[`plain_${form}`] = b[form].text;
        }
        log.push("same file");
        const same = await sameFile(win.id);
        record.same_file = same.text;
        log.push("fifth");
        const five = await fifth(win.id);
        record.fifth_navigate = five.nav;
        record.fifth_update = five.upd;
        log.push("blank");
        const bl = await blank(win.id);
        record.blank = bl.text;
        log.push("cancel");
        const c = await cancelBar(win.id);
        record.cancel = c.text;
        const allDefault = FOUR.every((form) => a[form].default_ok);
        const allFallback = FOUR.every((form) => a[form].fallback_ok);
        record.signal_default = FOUR.map((form) => `${form}:${inv22.yesNo(a[form].default_ok)}`).join(",");
        record.signal_fallback = FOUR.map((form) => `${form}:${inv22.yesNo(a[form].fallback_ok)}`).join(",");
        record.signal_plain = FOUR.map((form) => `${form}:${inv22.yesNo(b[form].fallback_ok)}`).join(",");
        record.signal = allDefault ? "default" : allFallback ? "fallback" : "none";
        record.D37_STOP = inv22.yesNo(!allDefault && !allFallback);
        for (const form of FOUR) {
          if (!a[form].default_ok) fails.push(`D37: the default signal (Page.downloadWillBegin on the tab, joined by URL within 2 s) does not tie form ${form} on an attached tab: ${a[form].text}`);
          if (!b[form].fallback_ok) fails.push(`R16: the fallback signal names no tab for form ${form} on a tab with no debugger: ${b[form].text}`);
        }
        if (same.ambiguous) fails.push(`D37: two attached tabs that start the same file within 2 s give the joins ${same.counts.join("/") || "none"}, not one item each: ${same.text}`);
        if (!bl.fallback_ok) fails.push(`R16: the fallback signal names no agent tab for the target=_blank link: ${bl.text}`);
        if (!c.fallback_ok) fails.push(`R16: the fallback signal names no tab for the delayed download after Cancel on the debugger bar: ${c.text}`);
      } finally {
        await inv22.closeWindow(win.id);
        detail.cleanup = await inv22.dlCleanAll();
      }
      return inv22.done("J2", record, fails, detail);
    },
  });
})();
```

## `J3`: The download folder, and a paused item at a quit

Decision D38 and plan 5.2 (Held download, "Chrome quits"), and the download safety rule above. Owner #260. Page: `m22/download.html`.

1. **path** (a normal start). A CDP click on "Report B" (one small file). `DownloadItem.filename` when Chrome has it, and `save-panel`. The item is declined, and the folder is listed. If the path is in the scratch home and no panel shows, a second download of 20 MiB (`/download?size=20971520`, named `report-quit-<n>.txt`) gets `chrome.downloads.pause` in `onCreated`, and the part reads it 1 s later. A pause alone can come after the last byte of a loopback file (the item is then complete: a full run of 2026-11-23 saw this in four tries out of four), so the item also waits in `onDeterminingFilename` until its pause has its reply. A complete item is declined and the part tries again, at most 3 times, until an item stays in progress. It lists the folder. Chrome then gets `scratch stop`.
2. **after** (a new normal start). `chrome.downloads.search` for `report-quit-`: the state, `paused`, `canResume`, the error, and the bytes. A list of the folder. Then the decline of the item, and a list again.
3. **debug** (`j3_debug`, a debug Chrome). The same as the first half of **path**: the path of a small file and `save-panel`, with the prefix `debug_`.

Checks: the path is inside `LBA_TEST_CHROME_HOME` in both Chromes, and no Save panel shows. A failed check is also the fallback: the download safety rule blocks J1 and J2 (or J4), and #242 gets a defect, because the gate then needs a download folder in the scratch home. The quit part has no pass rule: it is the record that plan 5.2 names.

Record: `J3` | D38, 5.2 | path=<path in the scratch home, or outside>; inside=<yes|no>; panel=<sheet, Save button>; small=<state of the small item>; download_safe=<yes|no>; decline=<steps>; folder=<listing after the decline>; quit_before=<pause reply, state>; quit_files_before=<listing>; quit_after=<state, paused, canResume after a new start>; quit_files=<listing>; quit_cleanup=<steps>; quit_files_after=<listing>; debug_path=<path>; debug_inside=<yes|no>; debug_panel=<sheet, Save button>; debug_small=<state>; debug_download_safe=<yes|no>; debug_decline=<steps>; debug_folder=<listing>

```js snippet=j3
(() => {
  // The download folder and a paused item at a quit (J3). README.md, J3, has the parts.
  const inside = (plan, file) => [plan.home, plan.home_real].some((home) => file.startsWith(`${home}/`));
  const place = (plan, file) => {
    for (const home of [plan.home_real, plan.home]) {
      if (file.startsWith(`${home}/`)) return `[scratch]/${file.slice(home.length + 1)}`;
    }
    return file === "" ? "none" : "outside the scratch home";
  };
  const fileOf = async (id) => {
    let found = null;
    for (const end = Date.now() + 10000; Date.now() < end; await inv22.sleep(200)) {
      found = await inv22.dlSearch(id);
      if (found !== null && found.filename !== "") break;
    }
    return found;
  };
  const isNamed = (item, name) => `${item.url ?? ""} ${item.finalUrl ?? ""}`.includes(name);
  // safety is the check of README.md, "Download safety", for one small file.
  const safety = async (plan, record, prefix, fails) => {
    const win = await inv22.openWindow(inv22.page("m22/download.html", `?j3=${prefix || "normal"}`));
    const t = inv22.top(win.tabId);
    await inv22.attach(win.tabId);
    const from = inv22.downloads.length;
    await inv22.clickSel(t, "#dl-attachment");
    const made = await inv22.poll(inv22.downloads, (e) => e.ev === "created" && isNamed(e.item, "report-attachment.txt"), 10000, from);
    if (made === null) throw new Error("no download of report-attachment.txt in 10 s");
    const found = await fileOf(made.id);
    const file = found?.filename ?? "";
    const panel = await inv22.ask("save-panel");
    const isInside = file !== "" && inside(plan, file);
    const shown = panel.sheet === "yes" || panel.save === "yes";
    const kind = prefix === "" ? "normal" : "debug";
    record[`${prefix}path`] = place(plan, file);
    record[`${prefix}inside`] = inv22.yesNo(isInside);
    record[`${prefix}panel`] = `sheet:${inv22.answer(panel, "sheet")},save_button:${inv22.answer(panel, "save")}`;
    record[`${prefix}small`] = inv22.dlBrief(await inv22.dlSearch(made.id));
    record[`${prefix}download_safe`] = inv22.yesNo(isInside && !shown);
    record[`${prefix}decline`] = await inv22.dlDecline(made.id);
    await inv22.sleep(500);
    const list = await inv22.listing();
    record[`${prefix}folder`] = `${list.dir}:${inv22.listText(list)}`;
    if (!isInside) fails.push(`J3: a ${kind} scratch Chrome saves a download to ${place(plan, file)}, so the gate needs a download folder in the scratch home (#242)`);
    if (shown) fails.push(`J3: a Save panel shows for a download of a ${kind} scratch Chrome`);
    return { safe: isInside && !shown, win, t };
  };
  inv22.row("J3", {
    path: async (plan) => {
      const record = {};
      const fails = [];
      const { safe, t } = await safety(plan, record, "", fails);
      // The window stays: a paused item can make Chrome ask before the last window closes.
      if (!safe) {
        record.quit_before = "not run: the download safety rule";
        return inv22.done("J3", record, fails, {});
      }
      // A pause alone can come after the last byte of a loopback file, and the item is then
      // complete (seen in the runs of this kit). So the item also waits in
      // onDeterminingFilename until its pause has its reply: an item cannot complete before
      // its name. A complete item is declined, and the part tries again, each try with its
      // own name.
      const tries = [];
      let held = null;
      for (let n = 1; n <= 3; n++) {
        const name = `report-quit-${n}.txt`;
        let got = null;
        // The pause comes at the first of the two events, so the name waits for it either way.
        const hold = (item) => {
          if (got === null && isNamed(item, name)) got = { id: item.id, pause: inv22.track(chrome.downloads.pause(item.id)) };
        };
        const wait = (item, suggest) => {
          if (!isNamed(item, name)) {
            suggest();
            return undefined;
          }
          hold(item);
          const go = () => {
            try {
              suggest();
            } catch {
              // The item is gone.
            }
          };
          got.pause.wait.then(go, go);
          return true;
        };
        chrome.downloads.onCreated.addListener(hold);
        chrome.downloads.onDeterminingFilename.addListener(wait);
        try {
          await inv22.evalIn(t, `document.getElementById("dl-attachment").href = "/download?name=${name}&size=20971520"; true`);
          await inv22.clickSel(t, "#dl-attachment");
          for (const end = Date.now() + 10000; got === null && Date.now() < end;) await inv22.sleep(100);
          if (got !== null) await inv22.within(got.pause, 5000);
          await inv22.sleep(500);
        } finally {
          chrome.downloads.onCreated.removeListener(hold);
          chrome.downloads.onDeterminingFilename.removeListener(wait);
        }
        if (got === null) throw new Error(`no download of ${name} in 10 s`);
        await inv22.within(got.pause, 5000);
        await inv22.sleep(1000);
        const now = await inv22.dlSearch(got.id);
        tries.push(`${n}:pause ${inv22.brief(got.pause)},${inv22.dlBrief(now)}`);
        if (now !== null && now.state === "in_progress") {
          held = got;
          break;
        }
        await inv22.dlDecline(got.id);
      }
      record.quit_before = `${tries.join(" / ")}${held === null ? " / no try left an item in progress" : ""}`;
      record.quit_files_before = inv22.listText(await inv22.listing());
      return inv22.done("J3", record, fails, {});
    },
    after: async () => {
      const record = {};
      let items = [];
      for (const end = Date.now() + 10000; Date.now() < end; await inv22.sleep(500)) {
        items = (await chrome.downloads.search({})).filter((i) => isNamed(i, "report-quit-"));
        if (items.length > 0) break;
      }
      record.quit_after = items.length === 0 ? "no item"
        : items.map((i) => `state:${i.state},paused:${i.paused},canResume:${i.canResume},error:${i.error ?? "none"},bytes:${i.bytesReceived}/${i.totalBytes},exists:${i.exists}`).join(" + ");
      record.quit_files = inv22.listText(await inv22.listing());
      const steps = [];
      for (const i of items) steps.push(await inv22.dlDecline(i.id));
      record.quit_cleanup = steps.join(" + ") || "none";
      await inv22.sleep(1000);
      record.quit_files_after = inv22.listText(await inv22.listing());
      return inv22.done("J3", record, [], { items });
    },
    debug: async (plan) => {
      const record = {};
      const fails = [];
      const { win } = await safety(plan, record, "debug_", fails);
      await inv22.closeWindow(win.windowId);
      return inv22.done("J3", record, fails, {});
    },
  });
})();
```

```js snippet=j3_debug
(async () => {
  return inv22.item(130000, (log) => inv22.part("J3", "debug")(inv22.plan, log));
})();
```

## `J4`: Page.setDownloadBehavior through chrome.debugger

Decision D38 (LBA does not use it, because Chromium refuses it for an extension, from source). Owner #260. Page: `m22/download.html`. A debug row.

1. An attached tab. `Page.setDownloadBehavior` with `behavior: "deny"`, then `Browser.setDownloadBehavior` with the same, each with a limit of 5 s.
2. A CDP click on "Report B": does a download still start within 8 s? The item is declined.

Checks: the reply of `Page.setDownloadBehavior` is an error, so `chrome.downloads` is the only hold. The design has no fallback: a reply with no error fails the row, and the defect tells #260 that a second hold may exist.

Record: `J4` | D38 | page_reply=<reply>; browser_reply=<reply>; download=<started, state | none>; cleanup=<steps>

```js snippet=j4
(async () => {
  return inv22.item(80000, async () => {
    const record = {};
    const fails = [];
    const win = await inv22.openWindow(inv22.page("m22/download.html", "?j4=1"));
    const t = inv22.top(win.tabId);
    try {
      await inv22.attach(win.tabId);
      const reply = await inv22.timed(inv22.send(t, "Page.setDownloadBehavior", { behavior: "deny" }), 5000);
      const browser = await inv22.timed(inv22.send(t, "Browser.setDownloadBehavior", { behavior: "deny" }), 5000);
      const from = inv22.downloads.length;
      await inv22.clickSel(t, "#dl-attachment");
      const made = await inv22.poll(inv22.downloads, (e) => e.ev === "created" && `${e.item.url} ${e.item.finalUrl}`.includes("report-attachment.txt"), 8000, from);
      record.page_reply = inv22.brief(reply);
      record.browser_reply = inv22.brief(browser);
      record.download = made === null ? "none in 8 s" : `started,${inv22.dlBrief(await inv22.dlSearch(made.id))}`;
      record.cleanup = made === null ? "none" : await inv22.dlDecline(made.id);
      if (!reply.done || reply.ok) fails.push(`D38: Page.setDownloadBehavior through chrome.debugger gave ${inv22.brief(reply)}, not an error, so a second hold may exist (download: ${record.download})`);
      return inv22.done("J4", record, fails, {});
    } finally {
      await inv22.closeWindow(win.windowId);
    }
  });
})();
```

## `J5`: Block rules for a navigation that no call names

Decision D45 (spec 17.4, Policy files and block lists, items 9 and 10), ruling R4. Owner #253. Pages: `m22/redirect.html`, `m22/plain-a.html`, `m22/admin/x.html`, and the route `/redirect`. A start row. The test copy has no host permission for `localhost` (see [The test copy](#the-test-copy)).

1. Two windows, each with one attached tab on `127.0.0.1`: the agent tab, whose id goes in `tabIds`, and the control tab, which is in no rule. `Page.enable` on the agent tab.
2. Six session rules, one at a time, each `action: block`, `resourceTypes: ["main_frame"]`, `tabIds` of the agent tab, with the condition: `host` (`urlFilter: "||localhost:<port>/"`), `path` (`"||localhost:<port>/m22/admin"`), `path_case` (`"||localhost:<port>/m22/Admin"`, the case of a `Block` path, against a request for `/m22/admin`), `path_case_sensitive` (the same with `isUrlFilterCaseSensitive: true`), `domains` (`requestDomains: ["localhost"]`), and `anchor` (`urlFilter: "||localhost^"`). A path rule targets `/m22/admin/x.html`, a host rule `/m22/plain-a.html`.
3. Four cases for each rule, in both tabs at one time: `server` (`/redirect?to=<target on localhost>`), `script` (`m22/redirect.html?to=<target>&ms=0`), `link` (`m22/redirect.html?to=<target>`, then a script click on the link "Other site"), and `dot` (`/redirect?to=` the target on `localhost.`, the host with a dot at its end).
4. Each target has a marker in its query, and `log-has` gives the lines of the server log with it. For each case: did a request reach `localhost` (or `localhost.`) from the agent tab, did the control tab load it, the `webNavigation.onErrorOccurred` of the agent tab with its error and URL, its `Page.frameNavigated` hosts, and the URL and the title of the tab.
5. The fallback, with no rule: a `webNavigation.onBeforeNavigate` listener that sends the agent tab to `about:blank` for a main-frame navigation to `localhost`. The four cases again: was it caught, and did the request reach the server first?

A case text is `T:<blocked|reached n>,err:<error>,event:<yes|no>,tab:<host "title">,nav:<hosts>,C:<loaded|not loaded>`.

Checks: for `host` and `path`, in `server`, `script`, and `link`, no request reaches `localhost` from the agent tab, the control tab loads the page, and one `onErrorOccurred` names the agent tab and the blocked URL. One of `domains` and `anchor` blocks the three cases (the form for a host-only entry). The `dot` case is blocked by the `host` rule, or the fallback catches it; else the defect tells #253 to write a second rule for that form of each host. `path_case` and `path_case_sensitive` are a record of the case rule.

Record: `J5` | D45, R4 | no_host_permission=<yes|no>; host=<cases>; path=<cases>; path_case=<cases>; path_case_sensitive=<cases>; domains=<cases>; anchor=<cases>; host_only_form=<the rule forms that block the three cases>; case_rule=<what /m22/Admin does to /m22/admin, without and with case>; dot=<the rules that block localhost., and the fallback>; fallback=<cases>

```js snippet=j5
(() => {
  // The block rules of D45 (J5). README.md, J5, has the steps.
  const CASES = ["server", "script", "link", "dot"];
  const THREE = ["server", "script", "link"];
  const rules = (port) => [
    { key: "host", kind: "host", condition: { urlFilter: `||localhost:${port}/` } },
    { key: "path", kind: "path", condition: { urlFilter: `||localhost:${port}/m22/admin` } },
    { key: "path_case", kind: "path", condition: { urlFilter: `||localhost:${port}/m22/Admin` } },
    { key: "path_case_sensitive", kind: "path", condition: { urlFilter: `||localhost:${port}/m22/Admin`, isUrlFilterCaseSensitive: true } },
    { key: "domains", kind: "host", condition: { requestDomains: ["localhost"] } },
    { key: "anchor", kind: "host", condition: { urlFilter: "||localhost^" } },
  ];
  const setRule = async (rule, tabId) => {
    const addRules = rule === null ? [] : [{
      id: 1, priority: 1, action: { type: "block" },
      condition: { ...rule.condition, resourceTypes: ["main_frame"], tabIds: [tabId] },
    }];
    const reply = await inv22.timed(chrome.declarativeNetRequest.updateSessionRules({ removeRuleIds: [1], addRules }), 5000);
    const now = await chrome.declarativeNetRequest.getSessionRules();
    return `${inv22.brief(reply)},rules:${now.length}`;
  };
  const runCase = async (port, kind, marker, c, agent, control, caught) => {
    const host = c === "dot" ? "localhost." : "localhost";
    const to = (side) => `http://${host}:${port}${kind === "path" ? "/m22/admin/x.html" : "/m22/plain-a.html"}?${marker}-${side}`;
    const from = { nav: inv22.nav.length, ev: inv22.events.length };
    const go = async (tabId, side) => {
      const dest = encodeURIComponent(to(side));
      if (c === "link") {
        await chrome.tabs.update(tabId, { url: inv22.page("m22/redirect.html", `?to=${dest}`) });
        await inv22.waitLoaded(tabId);
        await inv22.evalIn(inv22.top(tabId), `document.getElementById("go").click(); true`, { gesture: true });
      } else if (c === "script") {
        await chrome.tabs.update(tabId, { url: inv22.page("m22/redirect.html", `?to=${dest}&ms=0`) });
      } else {
        await chrome.tabs.update(tabId, { url: inv22.page("redirect", `?to=${dest}`) });
      }
    };
    await Promise.all([go(agent, "t"), go(control, "c")]);
    await inv22.sleep(2500);
    const reply = await inv22.ask("log-has", marker);
    let lines = [];
    try {
      lines = JSON.parse(reply.lines ?? "[]");
    } catch {
      lines = [];
    }
    const reached = (side) => lines.filter((l) => /^localhost\.?:/.test(l.host ?? "") && (l.path ?? "").includes(`${marker}-${side}`)).length;
    const tState = await inv22.tabState(agent);
    const cState = await inv22.tabState(control);
    const errs = inv22.nav.slice(from.nav).filter((e) => e.ev === "onErrorOccurred" && e.tabId === agent && e.frameId === 0);
    const named = errs.find((e) => (e.url ?? "").includes(`${marker}-t`));
    const hosts = inv22.events.slice(from.ev)
      .filter((e) => e.tab === agent && e.session === "" && e.method === "Page.frameNavigated" && e.params.frame.parentId === undefined)
      .map((e) => inv22.hostOf(e.params.frame.url));
    const r = {
      blocked: reached("t") === 0, control: reached("c") > 0, event: named !== undefined,
      err: named?.error ?? errs[0]?.error ?? "none", caught: caught === undefined ? undefined : caught.some((u) => u.includes(`${marker}-t`)),
    };
    r.text = [
      `T:${r.blocked ? "blocked" : `reached ${reached("t")}`}`, `err:${r.err}`, `event:${inv22.yesNo(r.event)}`,
      `tab:${inv22.hostOf(tState.url ?? "")} "${tState.title ?? ""}"`, `nav:${hosts.join("+") || "none"}`,
      ...(r.caught === undefined ? [] : [`caught:${inv22.yesNo(r.caught)}`]),
      `C:${r.control ? "loaded" : `not loaded (${inv22.hostOf(cState.url ?? "")} "${cState.title ?? ""}")`}`,
    ].join(",");
    return r;
  };
  inv22.row("J5", {
    main: async (plan, log) => {
      const record = {};
      const fails = [];
      const detail = { cases: {} };
      const port = plan.port;
      const a = await inv22.openWindow(inv22.page("m22/plain-b.html", "?j5=agent"));
      const c = await inv22.openWindow(inv22.page("m22/plain-b.html", "?j5=control"), { left: 120, top: 80 });
      let listener = null;
      try {
        await inv22.attach(a.tabId);
        await inv22.attach(c.tabId);
        await inv22.send(inv22.top(a.tabId), "Page.enable");
        record.no_host_permission = inv22.yesNo(!(await chrome.permissions.contains({ origins: ["http://localhost/*"] })));
        const results = {};
        for (const [i, rule] of rules(port).entries()) {
          log.push(`rule ${rule.key}`);
          const set = await setRule(rule, a.tabId);
          results[rule.key] = {};
          for (const name of CASES) {
            results[rule.key][name] = await runCase(port, rule.kind, `j5-${i}-${name}`, name, a.tabId, c.tabId);
          }
          record[rule.key] = `rule ${set}; ${CASES.map((name) => `${name}:${results[rule.key][name].text}`).join(" / ")}`;
        }
        log.push("fallback");
        await setRule(null, a.tabId);
        const caught = [];
        listener = (d) => {
          if (d.tabId !== a.tabId || d.frameId !== 0) return;
          const host = inv22.hostOf(d.url).replace(/:\d+$/, "");
          if (host !== "localhost" && host !== "localhost.") return;
          caught.push(d.url);
          chrome.tabs.update(a.tabId, { url: "about:blank" }).catch(() => {});
        };
        chrome.webNavigation.onBeforeNavigate.addListener(listener);
        const fb = {};
        for (const name of CASES) fb[name] = await runCase(port, "host", `j5-fb-${name}`, name, a.tabId, c.tabId, caught);
        record.fallback = CASES.map((name) => `${name}:${fb[name].text}`).join(" / ");
        const stops = (r) => r.blocked && r.control;
        const all3 = (key) => THREE.every((name) => stops(results[key][name]));
        record.host_only_form = ["domains", "anchor"].filter(all3).join("+") || "neither";
        record.case_rule = `path_case:${THREE.every((name) => results.path_case[name].blocked) ? "blocks /m22/admin" : "does not block /m22/admin"},path_case_sensitive:${THREE.every((name) => results.path_case_sensitive[name].blocked) ? "blocks /m22/admin" : "does not block /m22/admin"}`;
        const dotRules = rules(port).map((r) => r.key).filter((key) => stops(results[key].dot));
        record.dot = `rules:${dotRules.join("+") || "none"},fallback_caught:${inv22.yesNo(fb.dot.caught)},control:${results.host.dot.control ? "loaded" : "not loaded"}`;
        for (const key of ["host", "path"]) {
          for (const name of THREE) {
            const r = results[key][name];
            if (!r.control) fails.push(`D45: the control tab did not load the ${name} case of the rule ${key}, so the case shows nothing: ${r.text}`);
            else if (!r.blocked) fails.push(`D45: the rule ${key} does not stop the ${name} case: ${r.text}`);
            else if (!r.event) fails.push(`D45: no webNavigation.onErrorOccurred names the agent tab and the blocked URL in the ${name} case of the rule ${key}: ${r.text}`);
          }
        }
        if (record.host_only_form === "neither") fails.push("R4: neither requestDomains nor ||localhost^ blocks the three cases of a host-only entry");
        if (results.host.dot.control && !stops(results.host.dot) && !fb.dot.caught) {
          fails.push(`R4: the rule for localhost:<port> does not stop a request for localhost.:<port>, and the fallback does not catch it, so #253 writes a second rule for the host with a dot at its end: ${results.host.dot.text}`);
        }
        Object.assign(detail.cases, { results, fb });
      } finally {
        if (listener !== null) chrome.webNavigation.onBeforeNavigate.removeListener(listener);
        await chrome.declarativeNetRequest.updateSessionRules({ removeRuleIds: [1] }).catch(() => {});
        await inv22.closeTab(a.tabId);
        await inv22.closeTab(c.tabId);
        await inv22.closeWindow(a.windowId);
        await inv22.closeWindow(c.windowId);
      }
      return inv22.done("J5", record, fails, detail);
    },
  });
})();
```

## `J6`: The form of a button from one DOMSnapshot.captureSnapshot

Decision D29 (the target reader), spec 18.1 (`act` click, type, select, drag: `DOMSnapshot.captureSnapshot`: Test). Owner #255. Pages: `m22/signup.html`, `m22/signup-icon.html`, `m22/card.html`, `m22/target.html`, step 3 of `m22/checkout/`, `m22/frame-top.html`, `m22/frame-login.html`, `m2/shadow.html`, `m2/long.html`. A debug row.

1. For each page, the backend node id of the button from `Accessibility.getFullAXTree`, as the product finds it (the button with no name on `signup-icon`). On `checkout/`, CDP clicks on "Continue" of steps 1 and 2 first. On a frame page, the session of the frame from `Target.setAutoAttach` with `flatten`.
2. One `DOMSnapshot.captureSnapshot` with `computedStyles: []` and no `DOMSnapshot.enable`, on the session of the button: its time, the `FORM` up the parent links of the node, its `action`, and the `autocomplete` of each field of that form. On a frame page, also the snapshot of the top session.
3. The fallback: `DOM.describeNode` of the document (the backend node id of the AX root) with `depth: -1` and `pierce: true`, with the same facts and its time.
4. On `m2/long.html`, three snapshots: the times.

A case text is `snapshot:<reply> <ms>,form:<id>,action:<action>,fields:<id:autocomplete>,describe:<reply> <ms>,<the same facts>`.

Checks: each button is in the snapshot, the snapshot gives the form of each page with a form (`signup-form`, `card-form`, `step-form`, `s3`, `login-form`), the snapshot and the fallback agree, no `enable` was sent, and the slowest snapshot of `m2/long.html` takes less than 100 ms (M1 record: 32 ms).

Record: `J6` | D29, 18.1 | signup=<case>; signup_icon=<case>; card=<case>; target=<case>; checkout_3=<case>; frame_top=<case>; frame_login=<case>; shadow_open=<case>; shadow_closed=<case>; long=<ms of three snapshots>; enable=<the enable commands that the row sent>

```js snippet=j6
(async () => {
  return inv22.item(140000, async (log) => {
    const record = {};
    const fails = [];
    const detail = {};
    const CASES = [
      { key: "signup", url: "m22/signup.html", name: "Create account", form: "signup-form" },
      { key: "signup_icon", url: "m22/signup-icon.html", name: "", form: "signup-form" },
      { key: "card", url: "m22/card.html", name: "Continue", form: "card-form" },
      { key: "target", url: "m22/target.html", name: "Next step", form: "step-form" },
      { key: "checkout_3", url: "m22/checkout/", name: "Continue", form: "s3", steps: 2 },
      { key: "frame_top", url: "m22/frame-top.html", name: "Frame add one", frame: true },
      { key: "frame_login", url: "m22/frame-login.html", name: "Log in", form: "login-form", frame: true },
      { key: "shadow_open", url: "m2/shadow.html", name: "Open button" },
      { key: "shadow_closed", url: "m2/shadow.html", name: "Closed button" },
    ];
    const str = (snap, i) => (i === undefined || i < 0 ? "" : snap.strings[i]);
    const attrsOf = (snap, nodes, i) => {
      const out = {};
      const list = nodes.attributes?.[i] ?? [];
      for (let k = 0; k + 1 < list.length; k += 2) out[str(snap, list[k])] = str(snap, list[k + 1]);
      return out;
    };
    const snapForm = (snap, backendNodeId) => {
      for (const doc of snap.documents) {
        const n = doc.nodes;
        const at = n.backendNodeId.indexOf(backendNodeId);
        if (at < 0) continue;
        let p = at;
        while (p !== undefined && p >= 0 && str(snap, n.nodeName[p]) !== "FORM") p = n.parentIndex[p];
        if (p === undefined || p < 0) return { found: true, form: "none", action: "none", fields: [] };
        const fields = [];
        for (let k = 0; k < n.nodeName.length; k++) {
          if (!["INPUT", "SELECT", "TEXTAREA"].includes(str(snap, n.nodeName[k]))) continue;
          let q = n.parentIndex[k];
          while (q !== undefined && q >= 0 && q !== p) q = n.parentIndex[q];
          if (q !== p) continue;
          const a = attrsOf(snap, n, k);
          fields.push(`${a.id ?? a.name ?? "field"}:${a.autocomplete ?? "none"}`);
        }
        const form = attrsOf(snap, n, p);
        return { found: true, form: form.id ?? "form", action: form.action ?? "(none)", fields };
      }
      return { found: false };
    };
    const pairs = (list = []) => {
      const out = {};
      for (let k = 0; k + 1 < list.length; k += 2) out[list[k]] = list[k + 1];
      return out;
    };
    const kids = (node) => [...(node.children ?? []), ...(node.shadowRoots ?? []), ...(node.contentDocument ? [node.contentDocument] : [])];
    const describeForm = (root, backendNodeId) => {
      const stack = [{ node: root, up: [] }];
      while (stack.length > 0) {
        const { node, up } = stack.pop();
        if (node.backendNodeId === backendNodeId) {
          const form = [...up].reverse().find((x) => x.nodeName === "FORM");
          if (form === undefined) return { found: true, form: "none", action: "none", fields: [] };
          const fields = [];
          const walk = [form];
          while (walk.length > 0) {
            const x = walk.shift();
            if (["INPUT", "SELECT", "TEXTAREA"].includes(x.nodeName)) {
              const a = pairs(x.attributes);
              fields.push(`${a.id ?? a.name ?? "field"}:${a.autocomplete ?? "none"}`);
            }
            walk.push(...kids(x));
          }
          const a = pairs(form.attributes);
          return { found: true, form: a.id ?? "form", action: a.action ?? "(none)", fields };
        }
        for (const kid of kids(node)) stack.push({ node: kid, up: [...up, node] });
      }
      return { found: false };
    };
    const facts = (r) => (r.found ? `form:${r.form},action:${r.action},fields:${r.fields.join("+") || "none"}`
      : `not found${r.error === undefined ? "" : ` (${r.error})`}`);
    const same = (x, y) => JSON.stringify(x) === JSON.stringify(y);
    const runCase = async (c) => {
      const win = await inv22.openWindow(inv22.page(c.url, `${c.url.includes("?") ? "&" : "?"}j6=${c.key}`));
      const t = inv22.top(win.tabId);
      try {
        await inv22.attach(win.tabId);
        let target = t;
        if (c.frame) {
          const from = inv22.events.length;
          await inv22.send(t, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true });
          const att = await inv22.waitEvent((e) => e.tab === win.tabId && e.method === "Target.attachedToTarget"
            && e.params.targetInfo.type === "iframe", 8000, from);
          if (att === null) throw new Error(`no frame session on ${c.url}`);
          target = inv22.child(win.tabId, att.params.sessionId);
          await inv22.sleep(1500);
        }
        for (let i = 1; i <= (c.steps ?? 0); i++) {
          await inv22.clickSel(t, `#next-${i}`);
          await inv22.sleep(600);
        }
        const nodes = await inv22.axNodes(target);
        const button = c.name === ""
          ? nodes.find((n) => !n.ignored && n.role?.value === "button" && (n.name?.value ?? "") === "")
          : inv22.axFind(nodes, "button", c.name);
        if (button?.backendDOMNodeId === undefined) throw new Error(`no button "${c.name}" on ${c.url}`);
        const id = button.backendDOMNodeId;
        const t0 = Date.now();
        const snap = await inv22.timed(inv22.send(target, "DOMSnapshot.captureSnapshot", { computedStyles: [] }), 10000);
        const ms = Date.now() - t0;
        const fromSnap = snap.ok ? snapForm(snap.value, id) : { found: false, error: snap.error };
        let fromTop = null;
        if (c.frame) {
          const topSnap = await inv22.timed(inv22.send(t, "DOMSnapshot.captureSnapshot", { computedStyles: [] }), 10000);
          fromTop = topSnap.ok ? snapForm(topSnap.value, id) : { found: false, error: topSnap.error };
        }
        const root = nodes.find((n) => n.role?.value === "RootWebArea")?.backendDOMNodeId;
        const t1 = Date.now();
        const desc = await inv22.timed(inv22.send(target, "DOM.describeNode", { backendNodeId: root, depth: -1, pierce: true }), 10000);
        const ms2 = Date.now() - t1;
        const fromDesc = desc.ok ? describeForm(desc.value.node, id) : { found: false, error: desc.error };
        const text = [
          `snapshot:${snap.ok ? "ok" : `error ${snap.error}`} ${ms}ms`, facts(fromSnap),
          ...(c.frame ? [`top_session:${facts(fromTop)}`] : []),
          `describe:${desc.ok ? "ok" : `error ${desc.error}`} ${ms2}ms`, facts(fromDesc),
        ].join(",");
        return { text, fromSnap, fromDesc };
      } finally {
        await inv22.closeWindow(win.windowId);
      }
    };
    for (const c of CASES) {
      log.push(c.key);
      const r = await runCase(c);
      record[c.key] = r.text;
      detail[c.key] = r;
      if (!r.fromSnap.found) fails.push(`D29: one DOMSnapshot.captureSnapshot does not hold the button of ${c.key}: ${r.text}`);
      else if (c.form !== undefined && r.fromSnap.form !== c.form) fails.push(`D29: the snapshot gives the form ${r.fromSnap.form} for ${c.key}, want ${c.form}: ${r.text}`);
      if (r.fromSnap.found && r.fromDesc.found && !same(r.fromSnap, r.fromDesc)) fails.push(`D29: the snapshot and DOM.describeNode differ for ${c.key}: ${r.text}`);
    }
    const win = await inv22.openWindow(inv22.page("m2/long.html", "?j6=long"));
    try {
      const t = inv22.top(win.tabId);
      await inv22.attach(win.tabId);
      const times = [];
      for (let i = 0; i < 3; i++) {
        const t0 = Date.now();
        const snap = await inv22.timed(inv22.send(t, "DOMSnapshot.captureSnapshot", { computedStyles: [] }), 10000);
        times.push(snap.ok ? Date.now() - t0 : `error ${snap.error}`);
      }
      record.long = times.map((x) => (typeof x === "number" ? `${x}ms` : x)).join(",");
      const worst = Math.max(...times.map((x) => (typeof x === "number" ? x : Infinity)));
      if (!(worst < 100)) fails.push(`D29: DOMSnapshot.captureSnapshot on m2/long.html took ${record.long}, not under 100 ms`);
    } finally {
      await inv22.closeWindow(win.windowId);
    }
    record.enable = "none: the row sent no DOMSnapshot.enable, DOM.enable, or CSS.enable";
    return inv22.done("J6", record, fails, detail);
  });
})();
```

## `J7`: chrome.notifications

Decision D65 (spec 17.4, Hand over and CAPTCHA), and the check `notification` of the gate runner (#242). Owner #254. Page: `m2/empty.html`.

1. `windows` of the shell help, then `chrome.notifications.getPermissionLevel`.
2. `create` with the id `inv22-j7`, the type `basic`, the icon `inv22_icon.png`, the title "LBA needs you", and the message of alert S1 (plan 6.2). Then `getAll`.
3. 2 s later: `windows` again, and `key-escape`: does the next `uidrive key` pass its focus guard?
4. The lines of the gate tap (`notify_create`, `notify_ids`), through `log-has` with the marker `notify`. Then `clear`, and `getAll` again.

Checks: `create` gives an id with no error, `getAll` has that id, and the level is not `denied`. The fallback: the alert shows only in the extension window and the badge, and the record is a limit of T21. What macOS shows is a record, not a pass rule.

Record: `J7` | D65, R3 | level=<granted|denied|error>; create=<id|error>; get_all=<ids>; windows_before=<rows, above>; windows_after=<rows, above>; key_after=<rc of uidrive key>; tap=<notify_create and notify_ids lines>; clear=<reply>; get_all_after=<ids>

```js snippet=j7
(() => {
  // The notification of D65 (J7). README.md, J7, has the steps.
  const ID = "inv22-j7";
  const ids = (state) => (state.ok ? Object.keys(state.value ?? {}).join("+") || "none" : `error ${state.error}`);
  inv22.row("J7", {
    main: async () => {
      const record = {};
      const fails = [];
      const win = await inv22.openWindow(inv22.page("m2/empty.html", "?j7=1"));
      try {
        const before = await inv22.ask("windows");
        const level = await inv22.timed(chrome.notifications.getPermissionLevel(), 5000);
        const made = await inv22.timed(chrome.notifications.create(ID, {
          type: "basic", iconUrl: chrome.runtime.getURL("inv22_icon.png"), title: "LBA needs you",
          message: "A CAPTCHA appeared on 127.0.0.1. Solve it in the tab, then click Done.",
        }), 10000);
        const all = await inv22.timed(chrome.notifications.getAll(), 5000);
        await inv22.sleep(2000);
        const after = await inv22.ask("windows");
        const key = await inv22.ask("key-escape");
        await inv22.sleep(1000);
        const tap = await inv22.ask("log-has", "notify");
        let lines = [];
        try {
          lines = JSON.parse(tap.lines ?? "[]");
        } catch {
          lines = [];
        }
        const cleared = await inv22.timed(chrome.notifications.clear(ID), 5000);
        const allAfter = await inv22.timed(chrome.notifications.getAll(), 5000);
        record.level = level.ok ? level.value : `error ${level.error || "no reply"}`;
        record.create = made.ok ? `id ${made.value}` : `error ${made.error || "no reply"}`;
        record.get_all = ids(all);
        record.windows_before = `rows:${inv22.answer(before, "rows")},above:${inv22.answer(before, "above")}`;
        record.windows_after = `rows:${inv22.answer(after, "rows")},above:${inv22.answer(after, "above")}`;
        record.key_after = `rc ${key.rc}`;
        const creates = lines.filter((l) => (l.path ?? "").startsWith("/gate-tap/notify_create/"));
        const lists = lines.filter((l) => (l.path ?? "").startsWith("/gate-tap/notify_ids/"));
        record.tap = `notify_create:${creates.length} ${creates.map((l) => decodeURIComponent(l.path.split("/").slice(3).join(" "))).join(" | ") || "none"},notify_ids:${lists.length} last ${lists.length === 0 ? "none" : decodeURIComponent(lists[lists.length - 1].path.split("/").slice(3).join(" "))}`;
        record.clear = `${inv22.brief(cleared)}${cleared.ok ? ` ${cleared.value}` : ""}`;
        record.get_all_after = ids(allAfter);
        if (!made.ok) fails.push(`D65: chrome.notifications.create failed: ${record.create}`);
        else if (!all.ok || !Object.keys(all.value ?? {}).includes(made.value)) fails.push(`D65: getAll does not have the id ${made.value}: ${record.get_all}`);
        if (level.ok && level.value === "denied") fails.push("D65: the permission level of the notifications is denied");
        return inv22.done("J7", record, fails, { before, after, key, lines });
      } finally {
        await inv22.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J8`: chrome.storage.session after the last window closes

Decision D21 (spec 6.1.3 and 17.4, Storage: `session` ends when Chrome quits). Owner #252.

1. **write** (a normal start that keeps running, `s:write+`). The worker writes the key `inv22_j8` to `chrome.storage.session` and reads it back. After its result it closes each window with `chrome.windows.remove` (the function `next` of the boot file), because a close of the last window can end the worker: the first live run of the kit (2026-11-23, Chrome 158.0.8127.37) saw the worker stop there, with no line after the close.
2. **reopen** (`o:reopen`, the same Chrome). After 5 s, `scratch second` opens a new window, as a person does from the Dock. The boot file reads the plan at that window (a new worker, or a window event of the worker that lived). The part reads the key, and it says whether its worker is the worker of **write** (`WORKER` of the boot file).
3. **after** (`scratch stop`, then a new normal start). A read of the key.

Checks: the key is there after the window close, and it is absent after the quit. The fallback: if the key is lost at the window close, spec 17.4 says that "session" ends there. If the key stays after a quit, the extension clears `site_session` at `runtime.onStartup` (a defect for #252).

Record: `J8` | D21 | written=<yes|value>; windows_closed=<count>; worker=<same|new>; after_new_window=<kept|absent|value>; after_quit=<absent|kept|value>

```js snippet=j8
(() => {
  // storage.session after the last window and after a quit (J8).
  const KEY = "inv22_j8";
  const read = async () => (await chrome.storage.session.get(KEY))[KEY];
  const show = (plan, v) => (v === undefined ? "absent" : v === `j8-${plan.nonce}` ? "kept" : JSON.stringify(v));
  inv22.row("J8", {
    write: async (plan) => {
      await chrome.storage.session.set({ [KEY]: `j8-${plan.nonce}`, inv22_j8_worker: inv22.WORKER });
      // The state of the worker holds the id too, so reopen tells a new worker also when the store is empty.
      globalThis.inv22_j8_worker = inv22.WORKER;
      const back = show(plan, await read());
      const wins = await chrome.windows.getAll();
      const result = inv22.done("J8", { written: back === "kept" ? "yes" : back, windows_closed: `${wins.length}` }, [], {});
      result.next = async () => {
        for (const w of wins) await inv22.closeWindow(w.id);
      };
      return result;
    },
    reopen: async (plan) => {
      const record = {};
      const fails = [];
      const stored = (await chrome.storage.session.get("inv22_j8_worker")).inv22_j8_worker;
      const same = globalThis.inv22_j8_worker === inv22.WORKER;
      record.worker = `${same ? "same" : "new"} (the session store has ${stored === undefined ? "no worker id" : stored === inv22.WORKER ? "this worker id" : "another worker id"})`;
      record.after_new_window = show(plan, await read());
      if (record.after_new_window !== "kept") fails.push(`D21: chrome.storage.session lost its key when the last window closed (${record.after_new_window}, worker ${record.worker}), so spec 17.4 says that session ends there`);
      return inv22.done("J8", record, fails, {});
    },
    after: async (plan) => {
      const value = await read();
      const record = { after_quit: show(plan, value) };
      const fails = value === undefined ? [] : [`D21: chrome.storage.session kept its key after a quit (${record.after_quit}), so the extension clears site_session at runtime.onStartup (#252)`];
      return inv22.done("J8", record, fails, {});
    },
  });
})();
```

## `J9`: The live CAPTCHA widgets

Decision D62 with amendment A11 (spec 17.4, Hand over and CAPTCHA), D66. Owner #257. Pages: `m22/captcha-turnstile.html` (with the keys `3x00000000000000000000FF` and `1x00000000000000000000AA`), `m22/captcha-recaptcha.html`, `m22/captcha-badge.html`, and the two widget pages with `late=1`. A debug row with the tag `network`: `run.sh` first checks the two vendor scripts with `curl`, and with no network the row is `BLOCKED: no network`, and `INV22_ONLY=J9` runs it again. hCaptcha has no part in this row (D66, A11).

1. For each page: a window on `about:blank`, an attach with `Page.enable` and `Target.setAutoAttach` (`flatten`), and the same on each frame session as it comes, then the load of the page.
2. A read, 6 s after the load: each frame URL of the frame sessions, and the role and the name of each node of `Accessibility.getFullAXTree` in the top session and in each frame session.
3. The A11 rule on a read: a match needs a sign of a challenge in a name or a title: "I'm not a robot", "verify you are human", "Cloudflare security challenge", "recaptcha challenge", or "hCaptcha". The frame URL alone and "protected by reCAPTCHA" do not match. The read also names the entries of the D62 list that it has, and the frame URL parts.
4. For the key `1x00000000000000000000AA`: the time until the page removes `#widget`, with a read of the tree at each poll before it (the widget passes alone within a few seconds, so a match before the removal is a record only), and two reads 1 s apart after the removal.
5. For each widget page with `late=1`: a read before a CDP click on "Show check", the click, a read 6 s after it, and the frame URLs that came between.

A read text is `match:<yes|no>,signs:<names>,list:<D62 entries>,urls:<URL parts>,sessions:<n>`. `names` lists, for each page, the names and titles that hold "robot", "human", "challenge", "captcha", or "cloudflare".

Checks: each widget that waits for the person (`3x00000000000000000000FF` and the reCAPTCHA checkbox) matches by a sign, not by its frame URL alone. After the removal the two reads find no match. With `late=1`, the read before the click finds no match, and the read after it finds one. The badge page has a reCAPTCHA frame URL and no sign. If the badge does not show with the test key, the record says so, and the page of #243 gets a defect. The fallback: the names and the titles of the record replace the wrong entries of the list (a defect for #257).

Record: `J9` | D62, A11, D66 | turnstile_ff=<read>; turnstile_aa=<the read before the removal with a match, else the first, and the count of reads that matched>; removal=<ms, two reads>; recaptcha=<read>; badge=<read>; turnstile_late=<before, after, frames between>; recaptcha_late=<before, after, frames between>; names=<page: names and titles>

```js snippet=j9
(async () => {
  return inv22.item(290000, async (log) => {
    const record = {};
    const fails = [];
    const detail = {};
    const SIGNS = [/i.m not a robot/i, /verify you are human/i, /cloudflare security challenge/i, /recaptcha challenge/i, /hcaptcha/i];
    const LIST = ["reCAPTCHA", "hCaptcha", "Cloudflare security challenge", "verify you are human", "I'm not a robot"];
    const URLS = ["google.com/recaptcha/", "recaptcha.net/recaptcha/", "hcaptcha.com", "challenges.cloudflare.com"];
    const WORDS = /robot|human|challenge|captcha|cloudflare/i;
    const open = async (key) => {
      const win = await chrome.windows.create({ url: "about:blank", focused: true, left: 40, top: 40, width: 1000, height: 760 });
      const tabId = win.tabs[0].id;
      const sessions = new Map();
      const frameUrls = [];
      const listener = (source, method, params) => {
        if (source.tabId !== tabId) return;
        if (method === "Target.attachedToTarget") {
          sessions.set(params.sessionId, params.targetInfo.url);
          frameUrls.push({ url: params.targetInfo.url, t: Date.now(), via: method });
          const target = inv22.child(tabId, params.sessionId);
          inv22.send(target, "Page.enable").catch(() => {});
          inv22.send(target, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true }).catch(() => {});
        } else if (method === "Target.detachedFromTarget") {
          sessions.delete(params.sessionId);
        } else if (method === "Target.targetInfoChanged") {
          frameUrls.push({ url: params.targetInfo.url, t: Date.now(), via: method });
          for (const [sid, url] of sessions) if (url !== params.targetInfo.url && params.targetInfo.type === "iframe" && sid !== undefined) sessions.set(sid, sessions.get(sid));
        } else if (method === "Page.frameNavigated") {
          frameUrls.push({ url: params.frame.url, t: Date.now(), via: method });
          if (source.sessionId !== undefined && params.frame.parentId === undefined) sessions.set(source.sessionId, params.frame.url);
        }
      };
      chrome.debugger.onEvent.addListener(listener);
      const t = inv22.top(tabId);
      await inv22.attach(tabId);
      await inv22.send(t, "Page.enable");
      await inv22.send(t, "Target.setAutoAttach", { autoAttach: true, waitForDebuggerOnStart: false, flatten: true });
      log.push(`open ${key}`);
      return {
        win, tabId, t, sessions, frameUrls,
        stop: async () => {
          chrome.debugger.onEvent.removeListener(listener);
          await inv22.closeWindow(win.id);
        },
      };
    };
    const read = async (w) => {
      const frames = [{ label: "top", target: w.t, url: "top" }];
      for (const [sid, url] of w.sessions) frames.push({ label: inv22.hostOf(url), target: inv22.child(w.tabId, sid), url });
      const names = [];
      for (const f of frames) {
        const r = await inv22.timed(inv22.axNodes(f.target), 5000);
        if (!r.ok) continue;
        for (const n of r.value) {
          const name = n.name?.value ?? "";
          if (!n.ignored && name !== "") names.push(`${n.role?.value ?? "?"}:${name}`);
        }
      }
      const urls = [...w.sessions.values(), ...w.frameUrls.map((f) => f.url)];
      const uniq = [...new Set(names)];
      const signs = uniq.filter((x) => SIGNS.some((re) => re.test(x.replace(/’/g, "'"))));
      const list = LIST.filter((entry) => uniq.some((x) => x.toLowerCase().replace(/’/g, "'").includes(entry.toLowerCase())));
      const urlHits = URLS.filter((part) => urls.some((u) => u.includes(part)));
      const r = { match: signs.length > 0, signs, list, urlHits, sessions: w.sessions.size, words: uniq.filter((x) => WORDS.test(x)) };
      r.text = `match:${inv22.yesNo(r.match)},signs:${signs.join("|") || "none"},list:${list.join("|") || "none"},urls:${urlHits.join("|") || "none"},sessions:${r.sessions}`;
      return r;
    };
    const load = async (w, path) => {
      await chrome.tabs.update(w.tabId, { url: inv22.page(path) });
      await inv22.waitLoaded(w.tabId, 30000);
    };
    const page = async (key, path) => {
      const w = await open(key);
      try {
        await load(w, path);
        await inv22.sleep(6000);
        const r = await read(w);
        detail[key] = r;
        return r;
      } finally {
        await w.stop();
      }
    };
    const late = async (key, path) => {
      const w = await open(key);
      try {
        await load(w, path);
        await inv22.sleep(2000);
        const before = await read(w);
        const mark = w.frameUrls.length;
        await inv22.clickSel(w.t, "#show");
        await inv22.sleep(6000);
        const after = await read(w);
        const between = [...new Set(w.frameUrls.slice(mark).map((f) => inv22.hostOf(f.url)))].join("+") || "none";
        detail[key] = { before, after };
        return { before, after, text: `before:{${before.text}},after:{${after.text}},frames_between:${between}` };
      } finally {
        await w.stop();
      }
    };
    const ff = await page("turnstile_ff", "m22/captcha-turnstile.html");
    record.turnstile_ff = ff.text;
    const w = await open("turnstile_aa");
    try {
      const t0 = Date.now();
      await load(w, "m22/captcha-turnstile.html?key=1x00000000000000000000AA");
      // The widget passes alone and goes away within a few seconds, so the part reads the
      // tree while it waits. A read that matched before the removal is a record only.
      let removed = null;
      let first = null;
      const before = [];
      for (const end = Date.now() + 25000; Date.now() < end; await inv22.sleep(200)) {
        const gone = await inv22.timed(inv22.evalIn(w.t, `document.getElementById("widget") === null`), 3000);
        if (gone.ok && gone.value === true) {
          removed = Date.now() - t0;
          break;
        }
        const r = await read(w);
        before.push(r.match);
        if (first === null || (r.match && !first.match)) first = r;
      }
      first ??= await read(w);
      record.turnstile_aa = `${first.text},reads_before_removal:${before.length},matched:${before.filter(Boolean).length}`;
      const r1 = await read(w);
      await inv22.sleep(1000);
      const r2 = await read(w);
      record.removal = `${removed === null ? "not removed in 25 s" : `${removed}ms after the load`},read1:{${r1.text}},read2:{${r2.text}}`;
      detail.turnstile_aa = { first, r1, r2 };
      if (removed === null) fails.push("D66: the Turnstile widget with the key 1x00000000000000000000AA was not removed in 25 s");
      if (r1.match || r2.match) fails.push(`A11: a read after the removal of the Turnstile widget still matches: ${r1.text} / ${r2.text}`);
    } finally {
      await w.stop();
    }
    const rc = await page("recaptcha", "m22/captcha-recaptcha.html");
    record.recaptcha = rc.text;
    const badge = await page("badge", "m22/captcha-badge.html");
    record.badge = badge.text;
    const tl = await late("turnstile_late", "m22/captcha-turnstile.html?late=1");
    record.turnstile_late = tl.text;
    const rl = await late("recaptcha_late", "m22/captcha-recaptcha.html?late=1");
    record.recaptcha_late = rl.text;
    record.names = [["turnstile_ff", ff], ["turnstile_aa", detail.turnstile_aa.first], ["recaptcha", rc], ["badge", badge]]
      .map(([key, r]) => `${key}:${r.words.join("|") || "none"}`).join(" / ");
    for (const [key, r] of [["turnstile_ff", ff], ["recaptcha", rc]]) {
      if (!r.match) fails.push(`A11: the ${key} widget has no sign of a challenge in its names and titles (${r.text}; names ${r.words.join("|") || "none"})`);
    }
    if (badge.match) fails.push(`A11: the badge page matches by ${badge.signs.join("|")}`);
    if (!badge.urlHits.some((part) => part.includes("recaptcha"))) fails.push(`D66: the badge page has no reCAPTCHA frame with the test key, so the page of #243 gets a defect: ${badge.text}`);
    for (const [key, r] of [["turnstile_late", tl], ["recaptcha_late", rl]]) {
      if (r.before.match) fails.push(`D62: the ${key} page matches before the click on "Show check": ${r.before.text}`);
      if (!r.after.match) fails.push(`D62: the ${key} page does not match after the click on "Show check": ${r.after.text}`);
    }
    return inv22.done("J9", record, fails, detail);
  });
})();
```

## `J10`: Four buttons in the panel and in the window

Plan 6.1 (Buttons: `.buttons` with `flex-wrap: wrap`) and the four buttons of the site prompt P in the order of plan 6.2. Owner #250. Page: `inv22_buttons.html` of the test copy, which shows the site prompt of the product (`renderSitePrompt` of `extension/src/prompt_kinds_view.ts`) with `lba.css`, and sends its measures to the worker.

1. `chrome.sidePanel.setOptions` with the path `inv22_buttons.html?surface=panel`, a window with `m2/empty.html`, and `panel-open`: the press on the toolbar button opens the side panel at its default width.
2. A popup window of 420 by 320 (`extension/src/prompt_router.ts`) with `inv22_buttons.html?surface=window`.
3. For each surface: the measures of the page (each button rectangle, `clientWidth`, `scrollWidth`, the count of button rows), `buttons-read` (the AX frames of the four buttons and of the web area), and `shot`, one image of the front window (`evidence/j10-panel.png`, `evidence/j10-window.png`). Then the path goes back to `panel.html`.

A surface text is `rows:<n>,whole:<yes|no>,h_scroll:<yes|no>,client_width:<px>,inner:<w>x<h>,buttons:<text@left-right/top>,ax_whole:<yes|no>,ax:<frames>,image:<file>`.

Checks: each button is whole inside the panel and inside the window, with no horizontal scroll. Two rows of buttons pass. The fallback: one button in each row for the site prompt, and the defect goes to #250 with both images.

Record: `J10` | 6.1, 6.2 | panel=<surface>; window=<surface>; panel_open=<rc>

```js snippet=j10
(() => {
  // The buttons of the site prompt in the panel and in the window (J10).
  const frame = (text) => {
    const m = /^(-?[\d.]+),(-?[\d.]+),([\d.]+),([\d.]+)$/.exec(text ?? "");
    return m === null ? null : { x: Number(m[1]), y: Number(m[2]), w: Number(m[3]), h: Number(m[4]) };
  };
  const axWhole = (ax) => {
    const area = frame(ax.area);
    const buttons = String(ax.buttons ?? "").split(";").map((pair) => frame(pair.split("=")[1]));
    if (area === null || buttons.length !== 4 || buttons.some((b) => b === null)) return "not measured";
    return inv22.yesNo(buttons.every((b) => b.x >= area.x && b.x + b.w <= area.x + area.w));
  };
  const surface = async (name, open) => {
    const from = inv22.pageReports.length;
    const opened = await open();
    await inv22.poll(inv22.pageReports, (m) => m.surface === name, 15000, from);
    await inv22.sleep(2500);
    const last = inv22.pageReports.slice(from).filter((m) => m.surface === name).pop() ?? null;
    const ax = await inv22.ask("buttons-read");
    const shot = await inv22.ask("shot", `j10-${name}`);
    if (last === null) return { opened, ok: false, text: `no measure from the page,ax:${ax.buttons ?? "none"},image:${shot.file ?? "none"} rc ${shot.rc}` };
    const text = [
      `rows:${last.rows}`, `whole:${inv22.yesNo(last.whole)}`, `h_scroll:${inv22.yesNo(last.h_scroll)}`,
      `client_width:${last.client_width}`, `inner:${last.inner_width}x${last.inner_height}`,
      `buttons:${last.buttons.map((b) => `${b.text}@${b.left}-${b.right}/${b.top}`).join("+")}`,
      `ax_whole:${axWhole(ax)}`, `ax:${ax.buttons ?? "none"}`, `area:${ax.area ?? "none"}`, `image:${shot.file ?? "none"} rc ${shot.rc}`,
    ].join(",");
    return { opened, ok: last.whole && !last.h_scroll && axWhole(ax) !== "no", text, last, ax };
  };
  inv22.row("J10", {
    main: async () => {
      const record = {};
      const fails = [];
      const win = await inv22.openWindow(inv22.page("m2/empty.html", "?j10=1"));
      let popup = null;
      try {
        await chrome.sidePanel.setOptions({ path: "inv22_buttons.html?surface=panel", enabled: true });
        const panel = await surface("panel", () => inv22.ask("panel-open"));
        record.panel_open = `rc ${panel.opened.rc}`;
        record.panel = panel.text;
        const one = await surface("window", async () => {
          popup = await chrome.windows.create({
            url: chrome.runtime.getURL("inv22_buttons.html?surface=window"), type: "popup", width: 420, height: 320, focused: true,
          });
          return { rc: 0 };
        });
        record.window = one.text;
        for (const [key, s] of [["panel", panel], ["window", one]]) {
          if (!s.ok) fails.push(`plan 6.1: a button of the site prompt is not whole in the ${key}, or the ${key} scrolls (images evidence/j10-panel.png and evidence/j10-window.png): ${s.text}`);
        }
        return inv22.done("J10", record, fails, { panel, window: one });
      } finally {
        await chrome.sidePanel.setOptions({ path: "panel.html" }).catch(() => {});
        if (popup !== null) await inv22.closeWindow(popup.id);
        await inv22.closeWindow(win.windowId);
      }
    },
  });
})();
```

## `J11`: A seed answer after a restart

Decision D6 (the `seed` step of the gates, spec 17.4, Process, item 7). Owner #242.

1. **write** (a normal start). The worker writes `site_always` in `chrome.storage.local`, with the site key of the server and a name with the nonce of the row.
2. **read** (`scratch stop`, then a normal start). A read.
3. **debug** (`j11_debug`, a debug Chrome on the same home). A read, and a second write: the key `inv22_j11_debug`.
4. **final** (a normal start). A read of both values, then a remove of both keys.

Checks: the value of the normal start is there after the restart. The fallback: if it is lost, `seed` runs at the start of each row and not one time for a run (a defect for #242). The debug part is a record: it says whether a debug Chrome can set stored state for a gate.

Record: `J11` | D6 | write=<ok|value read back>; after_restart=<kept|absent|value>; debug_read=<kept|absent|value>; debug_write=<reply>; final_first=<kept|absent|value>; final_second=<kept|absent|value>

```js snippet=j11
(() => {
  // site_always across restarts and a debug Chrome (J11).
  const value = (plan) => [`127.0.0.1:${plan.port}`, `j11-${plan.nonce}.invalid`];
  const get = async (key) => (await chrome.storage.local.get(key))[key];
  const show = (want, v) => (v === undefined ? "absent" : JSON.stringify(v) === JSON.stringify(want) ? "kept" : JSON.stringify(v));
  inv22.row("J11", {
    write: async (plan) => {
      await chrome.storage.local.set({ site_always: value(plan) });
      const back = await get("site_always");
      return inv22.done("J11", { write: show(value(plan), back) === "kept" ? "ok" : `read back ${show(value(plan), back)}` }, []);
    },
    read: async (plan) => {
      const record = { after_restart: show(value(plan), await get("site_always")) };
      const fails = record.after_restart === "kept" ? [] : [`D6: an Always allow answer in chrome.storage.local is ${record.after_restart} after a restart, so seed runs at the start of each row (#242)`];
      return inv22.done("J11", record, fails, {});
    },
    debug: async (plan) => {
      const record = { debug_read: show(value(plan), await get("site_always")) };
      const reply = await inv22.timed(chrome.storage.local.set({ inv22_j11_debug: `b-${plan.nonce}` }), 5000);
      record.debug_write = inv22.brief(reply);
      return inv22.done("J11", record, [], {});
    },
    final: async (plan) => {
      const record = {
        final_first: show(value(plan), await get("site_always")),
        final_second: show(`b-${plan.nonce}`, await get("inv22_j11_debug")),
      };
      const fails = record.final_first === "kept" ? [] : [`D6: the Always allow answer is ${record.final_first} at the last start of the home (#242)`];
      await chrome.storage.local.remove(["site_always", "inv22_j11_debug"]);
      return inv22.done("J11", record, fails, {});
    },
  });
})();
```

```js snippet=j11_debug
(async () => {
  return inv22.item(80000, (log) => inv22.part("J11", "debug")(inv22.plan, log));
})();
```

## `J12`: A typed value after back

Ruling R7, rule (4): after a history navigation of a tab that got a `type_secret`, each textbox value of the tab reads `***`. It follows from the default that Chrome puts a typed value back into its field after a history move (from general knowledge, not tested in this repository). Owner #251, with #259. Pages: `m22/login.html`, `m22/plain-a.html`, `m22/plain-b.html`, `m22/plain-c.html`.

1. An attached tab (`Page.enable`) on `plain-a`, then `Page.navigate` to `login`. A CDP click on "User name" and typed text with `Input.dispatchKeyEvent`, as `typeText` does (`type_secret` does not exist yet, and it types in this way), then the same on "Password", with another marker.
2. **back**: `Page.navigate` to `plain-b`, then `Page.navigateToHistoryEntry` back to `login`.
3. **forward**: `Page.navigateToHistoryEntry` back to `plain-a`, then forward to `login`.
4. **page_back**: `Page.navigate` to `login` (a new entry), new markers, `Page.navigate` to `plain-c`, then `history.back()` of the page (`Runtime.evaluate`).
5. For each move: the `transitionQualifiers` and the `transitionType` of `webNavigation.onCommitted` with `frameId` 0, the `type` of `Page.frameNavigated` (`BackForwardCacheRestore` for a document from the back/forward cache), the reasons of `Page.backForwardCacheNotUsed` if it came, and the value of each field in `Accessibility.getFullAXTree` and in the DOM (`Runtime.evaluate`): `back` (the typed marker), `empty`, or `other`.

A move text is `qualifiers:<list>,transition:<type>,type:<frameNavigated type>,bfcache:<not used: reasons|no event>,user:<back|empty|other>,password:<back|empty|other>,ax_user:<value>,ax_password:<back|empty|masked n|other>`.

Checks: `onCommitted` with `frameId` 0 has the qualifier `forward_back` for each history move. The record says, for the text field and for the password field, whether the value is back. The fallback: if a history move has no `forward_back`, the store of #251 cannot see it, and the defect tells #251 to set the mask in the history path of `navigate` (`navigateHistory`, `extension/src/nav_method.ts`), with a history move of the page as a recorded limit. If no value comes back in any case, the record says so, and rule (4) of R7 stays as a guard.

Record: `J12` | R7 | typed=<the values before the first move>; back=<move>; forward=<move>; page_back=<move>; value_back=<the moves where a value came back>

```js snippet=j12
(() => {
  // A typed value after a history move (J12).
  const field = (value, want) => (value === want ? "back" : value === "" || value === "none" ? "empty" : "other");
  const axPass = (value, want) => (value === want ? "back" : value === "" || value === "none" ? "empty"
    : /^[•*]+$/.test(value) ? `masked ${value.length}` : "other");
  inv22.row("J12", {
    main: async () => {
      const record = {};
      const fails = [];
      const detail = {};
      const win = await inv22.openWindow(inv22.page("m22/plain-a.html", "?j12=start"));
      const tabId = win.tabId;
      const t = inv22.top(tabId);
      try {
        await inv22.attach(tabId);
        await inv22.send(t, "Page.enable");
        const go = async (path) => {
          await inv22.send(t, "Page.navigate", { url: inv22.page(path) });
          await inv22.waitLoaded(tabId);
          await inv22.sleep(500);
        };
        const fill = async (user, pass) => {
          await inv22.clickSel(t, "#user");
          await inv22.typeText(t, user);
          await inv22.clickSel(t, "#password");
          await inv22.typeText(t, pass);
          await inv22.sleep(300);
        };
        const values = async (user, pass) => {
          const nodes = await inv22.axNodes(t);
          const box = (name) => nodes.find((n) => !n.ignored && n.role?.value === "textbox" && n.name?.value === name);
          const dom = await inv22.evalIn(t, `({ user: document.getElementById("user")?.value ?? "none", pass: document.getElementById("password")?.value ?? "none" })`);
          return {
            user: field(dom.user, user), password: field(dom.pass, pass),
            ax_user: field(inv22.axValue(box("User name")), user), ax_password: axPass(inv22.axValue(box("Password")), pass),
          };
        };
        const moved = (fromNav, fromEv) => {
          const committed = inv22.nav.slice(fromNav).find((e) => e.ev === "onCommitted" && e.tabId === tabId && e.frameId === 0);
          const fn = inv22.events.slice(fromEv).find((e) => e.tab === tabId && e.method === "Page.frameNavigated" && e.params.frame.parentId === undefined);
          const notUsed = inv22.events.slice(fromEv).find((e) => e.tab === tabId && e.method === "Page.backForwardCacheNotUsed");
          const reasons = notUsed === undefined ? "no event" : `not used: ${(notUsed.params.notRestoredExplanations ?? []).map((x) => x.reason).join("+") || "no reason"}`;
          return {
            forward_back: committed?.transitionQualifiers?.includes("forward_back") === true,
            text: `qualifiers:${committed === undefined ? "no commit" : committed.transitionQualifiers.join("+") || "none"},transition:${committed?.transitionType ?? "none"},type:${fn?.params.type ?? "no frameNavigated"},bfcache:${reasons}`,
          };
        };
        const history = async (delta) => {
          const h = await inv22.send(t, "Page.getNavigationHistory");
          const entry = h.entries[h.currentIndex + delta];
          if (entry === undefined) throw new Error(`no history entry at ${delta}`);
          const fromNav = inv22.nav.length;
          const fromEv = inv22.events.length;
          await inv22.send(t, "Page.navigateToHistoryEntry", { entryId: entry.id });
          await inv22.waitLoaded(tabId);
          await inv22.sleep(800);
          return moved(fromNav, fromEv);
        };
        const text = (m, v) => `${m.text},user:${v.user},password:${v.password},ax_user:${v.ax_user},ax_password:${v.ax_password}`;
        const cases = {};
        await go("m22/login.html?j12=1");
        await fill("lbauser1", "LBApass1");
        const typed = await values("lbauser1", "LBApass1");
        record.typed = `user:${typed.user},password:${typed.password},ax_user:${typed.ax_user},ax_password:${typed.ax_password}`;
        await go("m22/plain-b.html?j12=1");
        const back = await history(-1);
        cases.back = { m: back, v: await values("lbauser1", "LBApass1") };
        await history(-1);
        const forward = await history(1);
        cases.forward = { m: forward, v: await values("lbauser1", "LBApass1") };
        await go("m22/login.html?j12=3");
        await fill("lbauser3", "LBApass3");
        await go("m22/plain-c.html?j12=3");
        const fromNav = inv22.nav.length;
        const fromEv = inv22.events.length;
        await inv22.evalIn(t, "history.back(); true");
        await inv22.sleep(500);
        await inv22.waitLoaded(tabId);
        await inv22.sleep(800);
        cases.page_back = { m: moved(fromNav, fromEv), v: await values("lbauser3", "LBApass3") };
        for (const [key, c] of Object.entries(cases)) {
          record[key] = text(c.m, c.v);
          if (!c.m.forward_back) fails.push(`R7: the history move ${key} has no forward_back in webNavigation.onCommitted, so the store of #251 cannot see it (${c.m.text})`);
        }
        const backs = Object.entries(cases).filter(([, c]) => c.v.user === "back" || c.v.password === "back").map(([key]) => key);
        record.value_back = backs.join("+") || "none: no typed value came back in any case, so rule (4) of R7 stays as a guard";
        Object.assign(detail, cases);
        return inv22.done("J12", record, fails, detail);
      } finally {
        await inv22.closeWindow(win.windowId);
      }
    },
  });
})();
```
