# Gate harness

These tools let a gate subagent drive a real scratch Chrome and its native window with no person (spec 17.1, "Gate runs"). The user's real Chrome stays open, and a run does not stop it or read its profile. Its preferences file is a case of its own: see [The real preferences file](#the-real-preferences-file). The code is the source of truth. If this file and the code differ, fix this file.

| Path | What it is |
|---|---|
| `test/gate/scratch` | Library. It starts, records, and stops a scratch Chrome. Tag `lbatest`. |
| `test/gate/scratch/cmd/scratch` | The `scratch` program. |
| `test/gate/scratch/cmd/fakechrome` | Fake Chrome for the tests. |
| `test/gate/internal/gatetest` | What the test packages share: `TestMain` setup, the fake Chrome log, and a fake app bundle. |
| `test/gate/internal/axtree` | Library, tag `lbatest`. The read of a `uidrive list`: the rows, the scope of each row (`chrome`, `page`, `panel`, `window`), and the place of a control among the matches of a select. It has no state and starts no program. `gaterun` and `clientrun` use it (#360 moved it out of `gaterun/ui.go`). |
| `test/gate/uidrive` | The `uidrive` program in Swift. It reads and drives the window of one pid. |
| `test/gate/stubext` | Stub extension for the self-test. It connects to the host `lba.gate.stub`, never to `lba`. Its worker starts its run on `runtime.onStartup` or on a timer, as the bar study worker does. See [Preflight](#preflight). |
| `test/gate/keystub` | Stub extension of row UC40 of G2 of M2.1 (#146). Its `commands` key claims `MacCtrl+Shift+S`, the key that `stop-agent` of LBA suggests, so an LBA set up after it in one profile gets no key. `m2_lifecycle.sh` sets it up first. |
| `test/gate/gaterun` | The `gaterun` program, the runner of the M2.2 gate table (#242). Tag `lbatest`. It runs the rows of `test/acceptance/m22/rows/`, of `test/acceptance/m3/rows/` (#350), of `test/acceptance/m4/rows/` (#399), and of `test/acceptance/m5/rows/` (#481), on scratch Chromes, through `scratch`, `uidrive`, `lba`, and `server`. See [`gaterun`](#gaterun). `test/README.md` has the form of the table. |
| `test/gate/archive.sh` | The script of `make gate-archive` (#481). It builds the gate archives of M5 and the program `lba-next` into `test/gate/bin`, and it starts no Chrome. See [The gate archives and `lba-next`](#the-gate-archives-and-lba-next). |
| `test/gate/m3base` | The `m3base` program, the base check of M3 (#347). Tag `lbatest`. `make m3-base` builds it with `lba`, `probe`, `investigate`, and `gaterun`, and runs it. It starts no Chrome and needs no `swiftc`. `test/README.md` has its lines. It is a record of M3, not kept runnable on the M4 code, and gate step G3 of M4 does not run it (Q5 of #402, AM13; `test/README.md`, "Run the tests"). |
| `test/gate/auditcount` | Library, tag `lbatest`. The counter of M3 (#351): `Count` reads one audit file and gives the calls, the loops, the bad arguments, the `repeated_failure` count, the count for each tool, and the T9 block. `test/gate/auditcount/cmd/auditcount` is the `auditcount` program, which `make gate-tools` builds. It starts no Chrome. `test/README.md` has its keys and rules. |
| `test/gate/clientrun` | The `clientrun` program, the runner of M3 (#352). Tag `lbatest`. `make gate-tools` builds it. It starts one real client (Hermes, Claude Code, or the scripted probe of the baseline) on a scratch Chrome through `scratch`, `lba register`, `server`, `probe`, `uidrive`, and `gaterun seed`, gives it one task, and writes one record. With `--real-profile` (#368) it runs in the real Chrome profile on the pages under `test/pages/` (#423), and `--dev-tools` (#423) gives `--dev-tools` to the `lba mcp` of its `tools/list` helper (`test/README.md`, "`test/gate/clientrun`", "The real profile"). See [The output files of `clientrun`](#the-output-files-of-clientrun). `test/README.md`, "`test/gate/clientrun`", has the tables, the templates, the record, the list file, and the lines. |
| `test/gate/tap/gate_tap.js` | The tap, a recorder that a gate adds to a scratch copy of the extension. G3 of M1 uses it, and `gaterun` uses it for a row with `tap: true`. See "The tap" in [The G3 script](#the-g3-script). `tap_test.go` runs it under `node` with a fake `chrome`. |
| `test/gate/awake.sh` | Holds the display awake while one pid lives. `make` runs it for each live gate target. See [Display hold](#display-hold). |
| `test/gate/static_test.go` | Static checks of the tree and the release binary. |
| `test/gate/awake_test.go` | The test of the display hold, on a fake run. |

A build with no tag holds none of this.

## Build

```sh
make gate-tools       # builds uidrive, scratch, gaterun, auditcount, and clientrun
make gate-preflight   # the same, then scratch preflight
make gate-archive     # the gate archives of M5 and lba-next (#481): no swiftc, no hold, and no Chrome
```

Each writes only to `test/gate/bin`, which git ignores. `GATE_BIN=<dir>` on the make line moves that folder. `make gate-tools` needs `swiftc`. The twenty live targets, `gate-preflight`, `acceptance-chrome`, `investigate`, `investigate-m2`, `investigate-m22`, `acceptance-lifecycle`, `acceptance-m2`, `acceptance-m2-lifecycle`, `acceptance-m22`, `acceptance-m22-lifecycle`, `acceptance-m3-rows`, `acceptance-m3-a`, `acceptance-m3-b`, `acceptance-m3-c`, `investigate-m4`, `acceptance-m4`, `acceptance-m4-lifecycle`, `investigate-m5`, `acceptance-m5`, and `acceptance-m5-lifecycle`, first hold the display awake until their make ends. `make gate-archive` is no live target: it has no hold of its own, and the hold of an M5 target covers it. See [Display hold](#display-hold).

Gate step G2 of M1 is the M1 investigation kit, and `make investigate` runs it after the preflight. `test/investigate/README.md` has the run guide. `make investigate-m2` runs the M2.1 investigation of spec 17.3 (#123) the same way, and `test/investigate/m2/README.md` has its guide. `make investigate-m22` runs the M2.2 investigation (#244, gate step INV of the M2.2 plan) the same way, and `test/investigate/m22/README.md` has its guide. The gates of M2.1 have their own targets (#146): G1 of M2.1 is `make acceptance-m2`, and G2 of M2.1 is `make acceptance-m2-lifecycle`, which runs after G1. `test/README.md` has what each one runs, and `test/acceptance/M2.1.md` is the record form of both. The gates of M2.2 run the gate table with `gaterun` (#242): G1 of M2.2 is `make acceptance-m22`, which runs the preflight and then the rows of step `g1`, and G2 of M2.2 is `make acceptance-m22-lifecycle`, which runs the rows of step `g2` after G1, with no preflight. See [`gaterun`](#gaterun). `make investigate` and `make investigate-m2` are records of M1 and M2.1, and they are not kept runnable on the M2.2 code (plan A1; spec 17.4, Process, item 7). The targets and their dry runs stay, and gate step G3 does not run them. `test/acceptance/M2.2.md` is the record form of the M2.2 gate steps INV, G1, G2, IMG, G3, and SIZE (plan 7.3), and gate step IMG reads the images that `$LBA_GATE_OUT/m22/images.md` names, after G1 and after G2 (spec 17.4, Gate table, item 9). G3 runs `make gate-preflight`, then `make acceptance-chrome`, `make acceptance-lifecycle`, `make acceptance-m2`, and `make acceptance-m2-lifecycle` on the M2.2 code, each with the `seed` step (#264). The gates of M4 run the M4 table with `gaterun` (#399): G1 of M4 is `make acceptance-m4`, which runs the preflight and then the rows of step `g1` of `test/acceptance/m4/rows`, G2 of M4 is `make acceptance-m4-lifecycle`, which runs the rows of step `g2` after G1, with no preflight, and both give the runner `--record M4.md --evidence m4`. Gate step INV of M4 is `make investigate-m4`, which runs the M4 investigation (#400, the rows J1 to J10, and J11 of #416) the same way as `make investigate-m22`, and `test/investigate/m4/README.md` has its guide. `test/acceptance/M4.md` is the record form of the M4 gate steps. `test/acceptance/M4.md`, "Gate steps", lists the M4 gate steps (#424, 2026-12-04). Gate step IMG reads the images that `$LBA_GATE_OUT/m4/images.md` names, and the frames of the GIF of CC7, after G1 and after G2. G3 of M4 runs the targets of G3 of M2.2 above, `make acceptance-m22`, `make acceptance-m22-lifecycle`, and `make acceptance-m3-rows` on the M4 code, each with the `seed` step, and not `make m3-base` (AM13). SIZE runs `make toolsize`. T23R, P, and HOST2 run `clientrun` on the remote Mac by the recipes of their parts in `M4.md`, P in the real profile with the person. HARN runs the harness checks of #471 with no Chrome. `M4.md` also has the parts D1 (#464) and D5 (#462), and "Changes of earlier rows". The gates of M5 run the M5 table with `gaterun` (#481): G1 of M5 is `make acceptance-m5`, which runs the preflight and then the rows of step `g1` of `test/acceptance/m5/rows`, G2 of M5 is `make acceptance-m5-lifecycle`, which runs the rows of step `g2` after G1, with no preflight, and both give the runner `--record M5.md --evidence m5`. Gate step INV of M5 is `make investigate-m5`, which runs the M5 investigation (#482, the rows K1 to K14) on the same frame as `make investigate-m4`, and `test/investigate/m5/README.md` has its guide. Each row makes its own scratch homes beside the home of the frame, and the rows K5 and K14 are guest rows: `k5_guest.sh` and `k14_guest.sh` run only on a computer whose `hw.model` starts with `VirtualMac`, in place when the run is in the tart guest, else through `tart exec`. Each of the three targets runs `make gate-archive` after `gate-run-tools`, also in a dry run (see [The gate archives and `lba-next`](#the-gate-archives-and-lba-next)). `test/acceptance/M5.md` is the record form of the M5 gate steps, and its part "Gate steps" lists them. The M5 gate steps of plan 10.3 and 14.4 are START, INV, G1, G2, IMG, G3, SIZE, REL, PUB, S1, and INV-G (AM59, AM71, AM72; #515). START has no target: it is the step of the person that starts the board, the merge of `origin/main` into `m5` (AM39). IMG has no target either: after G1 and after G2, a second subagent reads the images that `$LBA_GATE_OUT/m5/images.md` names. G3 of M5 runs `make gate-preflight`, the M1, M2.1, M2.2, and M4 targets, and `make acceptance-m3-rows` on the M5 code (D27), and SIZE runs `make toolsize`. REL and PUB run the steps of their parts in `docs/RELEASE.md`, S1 runs `test/acceptance/m5/STRANGER.md`, and INV-G runs `test/acceptance/m5/guest/INV-G.md`. S1, INV-G, and the guest rows K5 and K14 of INV run in a tart guest (see [The tart guest](#the-tart-guest)).

## The tart guest

A tart guest is a macOS virtual machine on the Mac that runs the gate. The steps that need one (#515):

- S1, the stranger test (#511): a new clone of the base image, with Chrome installed new and no repository mount, and the release build from the public release (plan D26, AM73).
- INV-G (#512): a new clone after S1, with the release 0.5.0 of the public repository and the copy of the extension from the zip (AM71).
- The guest rows of INV (#482): K5, the quarantine attribute, so that no dialog of Gatekeeper comes on the screen of the person (AM3), and K14, the read of `Local State` with no Full Disk Access (AM63). `run.sh` runs them in place when the run is in a guest. Else it runs K5 through `tart exec` in the guest `INV5_GUEST`, and K14 in a clone of the guest image that it makes and deletes.

The release build runs `install.sh`, `lba register`, and `lba uninstall` only in a guest, because it takes the home folder from the user record and not from `$HOME` (plan AM2). The guest has System Integrity Protection off, so that `uidrive` gets its grants with no person (plan D26). LBA itself needs no macOS grant, so this does not change the product under test, and a stranger has SIP on (`test/acceptance/m5/STRANGER.md`, part 9). At most two macOS guests run on one Mac, by the license of macOS (research, STE-8): `test/acceptance/m5/guest/INV-G.md` wants at most one running guest in `tart list` before its clone starts. One live run at a time holds on the host and in a guest (research, STE-20; `test/acceptance/M5.md`, "Notes for the gate runs").

## Usage

Run `preflight` once. Then a script goes like this:

```sh
BIN=$PWD/test/gate/bin
eval "$("$BIN/scratch" prepare)"
"$BIN/scratch" setup --ext "$EXT_DIR"       # prints the extension ID, Chrome ends
pid=$("$BIN/scratch" start --owner $$)
"$BIN/uidrive" list "$pid" --role AXButton
"$BIN/scratch" stop --pass
```

`eval "$(scratch prepare)"` sets `LBA_TEST_CHROME_HOME`, `LBA_TEST_ROOT`, and `LBA_GATE_OUT`. The verbs `setup`, `start`, `stop`, `debug`, `second`, `pid`, and `adopt` refuse to run unless the first two are set.

**A script passes `--owner $$` to `start` and `adopt`.** The default owner is the parent process. In `pid=$(scratch start)` the parent is a subshell that ends at once, so the watcher would stop Chrome within a second. `setup` and `debug` stay in the foreground and own themselves, so they need no `--owner`. `second` has no such flag, because it waits for its process and makes no record.

Only one Chrome holds a scratch folder. `start`, `setup`, and `debug` refuse a live lock, so run `stop` between them. They also refuse a home or root with no marker, before any Chrome runs, so `prepare` must make both folders. `second` is the reverse: it needs a live lock.

## `scratch`

| Exit code | Meaning |
|---|---|
| 0 | Success. |
| 1 | Failure. stderr has the reason. |
| 2 | Bad usage. |

| Verb | Flags | What it does |
|---|---|---|
| `prepare` | `--home`, `--root`, `--out` | Makes a clean run and prints the `export` lines. |
| `setup` | `--ext` (required), `--profile`, `--owner`, `--no-seed` | Loads an unpacked extension with a flagged Chrome: the CDP command `Extensions.loadUnpacked`, then a reload through `chrome.developerPrivate`, so the load lasts. A flagged Chrome, here and in `debug`, has `--user-data-dir`, `--remote-debugging-pipe`, `--enable-unsafe-extension-debugging`, and `--disable-features=KeychainKeyProviderUserDataDirProtection` ([Chrome 158 and the tracked preferences](#chrome-158-and-the-tracked-preferences)). It opens no file panel, sends no key, and needs no `uidrive`. See [The real preferences file](#the-real-preferences-file). It writes `gate/ext.json`, ends Chrome, sets a count in the `Preferences` of the profile (see [Debugger bar](#debugger-bar)), and prints the extension ID. With `--no-seed` it sets no count, so the next start can show the bar of the session restore. On Chrome 158 only the first normal start of a home showed it (see [The bar study](#the-bar-study)). The gates keep the seed. The manifest needs a `key`. |
| `start` | `--profile`, `--owner` | Starts Chrome with `--profile-directory=<profile>` as its only flag. The default profile is `Default`, and a profile must be one folder name. It prints the pid once the lock names it. The stdout and stderr of that Chrome go to `gate/start.log`. Each try of `start` removes the file and makes a new one, so it holds the output of the last try only, and a helper of an earlier Chrome that still runs writes to the removed file. If Chrome exits with no lock, `start` tries once more at once, unless Chrome handed off: an exit 0, or the text `Opening in existing browser session.` in its output. If the second try gets the lock, `start` prints its pid and writes one line to stderr: `scratch: NOTE pid <pid1> exited with no scratch lock (<record>); the second start, pid <pid2>, has the lock`. `gaterun` writes that line to `gaterun.log`, and `clientrun` to `clientrun.log`. `gaterun seed` keeps the stderr of `start` only for a failure, so it drops the line. The record of an exit is `exit <code>` or `signal <name>`, then `after <ms> ms; last output: <lines>`. `<ms>` is the time from the spawn to the exit. `<lines>` is the last 5 lines of the output that are not empty, each cut to 200 characters and joined with ` / `, or `none`. So after a second try, the lines of the first try are only in the record of the `NOTE` line or of the failure line. See [Guards](#guards). |
| `stop` | `--pass` | Stops all recorded pids. See [Teardown](#teardown). |
| `debug` | `--ext-id`, `--timeout`, `--profile`, `--owner`, then `<snippet.js>...` | Starts a flagged Chrome, waits until the extension worker has `chrome.debugger`, and evaluates each file there. It prints one JSON line for each file, `{"file":...,"value":...,"exception":...}`, and ends Chrome. It exits 1 if a snippet threw. The ID comes from `gate/ext.json` by default. `--timeout` is the limit of the evaluate of each file, 30 s by default. The search for the worker, the attach, and the wait for `chrome.debugger` have their own fixed limits. The extension needs the `debugger` permission, because with none the wait fails at its limit. |
| `second` | `--profile`, `--timeout` | Runs one more Chrome process beside the Chrome that holds the scratch lock, with `--profile-directory=<profile>` as its only flag. It prints one JSON line, `{"exit_code":N,"signal":"","output":"...","ms":N,"stayed":false,"lock_kept":true}`. Any exit of that process is a result, so the verb exits 0. It exits 1 on a refusal or a failed spawn, with an empty stdout. `exit_code` is -1 if a signal ended the process, and `signal` has the name. `--timeout` is the limit of the process, 20 s by default. At the limit the process gets SIGTERM and, after the stop wait, SIGKILL, both by its pid, and `stayed` is `true`. So read `stayed`, not the code. `lock_kept` says that the first Chrome still holds the lock. See [Guards](#guards). |
| `pid` | none | Prints the pid that holds the scratch lock. It exits 1 if no live process does. A process that started after the lock was written does not hold it, because it only reuses the pid of a dead Chrome. |
| `adopt` | `--owner` | Records the pid that holds the lock, by the rule of `pid`, and starts a watcher. Use it for a Chrome that `browser_launch` started. It prints the pid and exits 1 with no live lock. A recorded pid stays as it is. |
| `preflight` | none | See [Preflight](#preflight). |
| `barstudy` | `--hold` (55 s), `--every` (2 s), `--restarts` (0 to 3), `--restart-hold` (6 s), `--after` (6 s) | Runs the bar study in its own folders. See [The bar study](#the-bar-study). |
| `watch` | `--home`, `--owner` | Internal. `start`, `setup`, `debug`, and `adopt` run it. |

`setup`, `start`, `stop`, `debug`, `second`, `adopt`, `watch`, `preflight`, and `barstudy` also take `--lock-wait` (15 s) and `--stop-wait` (15 s). These are for tests. A debug run has no way to last across two calls, because its pipe dies with the process, so pass all snippets to one `debug`.

**The wait of `debug` (#165).** **Shown by live runs (2026-11-17, Chrome 157.0.8103.79, beside the real Chrome):** in a debug Chrome after the first one of a home, the first `Runtime.evaluate` in the worker saw `typeof chrome === "undefined"`, and an evaluate 3 s later saw `chrome` and `chrome.debugger`. That was two debug runs on one home. The first debug run after `setup` saw `chrome` at once. So Chrome can list the worker and take the attach before it adds the extension API. Why is not known. So after the attach, `debug` evaluates `typeof globalThis.chrome?.debugger` every 100 ms until it gives `"object"`, and only then the first file. The probe does not throw with no `chrome`. A probe that fails or gives another value counts as not yet. A closed pipe or a CDP message that does not parse ends the wait at once. The limit is that of the search for the worker, 20 s, and `--timeout` does not change it. Each probe has the time that is left, but at least one poll step of 100 ms, so a probe with no reply can stretch the wait by at most that step. At the limit, `debug` prints no line, ends Chrome, and exits 1 with `scratch: no chrome.debugger in the worker of <id> after 20s; last answer: <answer>`, where `<answer>` is the last value in quotes or the error of the last probe. Each kit passes its prelude as the first file, so the wait covers the M1 prelude, which has no wait of its own, and the M2.1 prelude, which keeps its wait of 15 s. **Shown by a live run (2026-11-18, Chrome 158.0.8127.36, beside the real Chrome, #196):** a `debug` run after a `setup` and a `start` on one home passed the wait and printed the value of its file. That run does not show whether the wait was needed.

**`prepare` refuses** a relative path, the real home, a root too long for the daemon sockets, and an `--out` inside the home, the root, or a repository. It refuses a folder that is not empty and has no marker. It also refuses a live lock that no record names, and the message has the pid. It keeps an absolute `LBA_GATE_OUT` that is already set.

| Variable | Meaning |
|---|---|
| `LBA_TEST_CHROME_HOME` | The scratch home. |
| `LBA_TEST_ROOT` | The scratch state folder of `lba`. |
| `LBA_GATE_OUT` | The output folder of a run. It must be outside the repository. |
| `LBA_GATE_CHROME` | The Chrome to run. The default is the path of the real Chrome. The tests set it to a path with no file. |
| `LBA_GATE_UIDRIVE` | The `uidrive` to run. The default is the file beside `scratch`. |
| `LBA_GATE_PREFS_HOME` | The home whose `Library/Preferences` the `NOTE` lines of `preflight` take the file times from. The default is the real home, from `user.Current()`. The tests set it to a path with no file. |
| `GATE_DRY_RUN` | The value `1` makes a dry `preflight`. `make investigate`, `make investigate-m2`, and `make investigate-m22` then also pass `--dry-run` to their `run.sh`, and `make acceptance-m2` passes it to `m2_chrome.sh`, so a dry preflight never leads to a real run. `make acceptance-lifecycle` and `make acceptance-m2-lifecycle` do not run `gate-preflight`, and with this value they pass `--dry-run` to `m1_lifecycle.sh` and `m2_lifecycle.sh`. `make acceptance-m22` runs the dry preflight and then passes `--dry-run` to `gaterun run`. `make acceptance-m22-lifecycle` runs no preflight and passes `--dry-run` too. `make acceptance-m3-rows` runs the dry preflight and passes `--dry-run` to `gaterun run`, and `make acceptance-m3-a` runs the same, and then passes `--dry-run` to both `clientrun grid` calls (#357), so it starts no Chrome, no client, and no model call. `make acceptance-m3-b` does the same for its four `clientrun grid` calls (#364). `make investigate-m4` runs the dry preflight and then passes `--dry-run` to its `run.sh`, `make acceptance-m4` runs the dry preflight and then passes `--dry-run` to `gaterun run`, and `make acceptance-m4-lifecycle` runs no preflight and passes `--dry-run` too. `make investigate-m5`, `make acceptance-m5`, and `make acceptance-m5-lifecycle` (#481) do the same as the three M4 targets, and each still runs `make gate-archive`, which builds and starts no Chrome. A dry preflight still reads the macOS grants and the screen, so a row issue does not use the target for its dry run: it calls `gaterun run` with `--dry-run` itself (`test/README.md`, "The dry run"). |

## File layout

```
$TMPDIR/lba-gate/          mode 0700
  home/                    LBA_TEST_CHROME_HOME
    gate/
      home-marker          only a marked folder is moved or removed
      pids.json            one record for each scratch pid
      pids.lock            flock for pids.json
      real-before          the real Chrome pids from prepare
      ext.json             written by setup
      watch.log            log of the watchers
      start.log            stdout and stderr of the Chrome of the last try of start
    Library/Application Support/Google/Chrome/
      First Run            stops the first-run dialog with no flag
  root/                    LBA_TEST_ROOT, with root-marker
  home-<n>/, root-<n>/     one more home and root of a gaterun run, from n = 2
  out/                     the default LBA_GATE_OUT
  failed-<UTC stamp>/      an old home and root, moved aside by prepare
  preflight/               home, root, and out of the self-test
  barstudy/                home, root, and out of the bar study
```

`preflight` and `barstudy` each have their own folders, so they never touch a run in progress.

## Guards

These come from spec 17.1, "Gate runs", item 4.

- Stop Chrome only by pid. Never signal or quit a program by its name. `test/gate/static_test.go` fails on such a line under `test/`, under `cmd/`, or in the `Makefile`.
- A signal needs three things: a record of the pid, the same process start time as in the record, and a scratch lock that names the pid. So a reused pid gets no signal. The SIGKILL step checks only the start time, because Chrome removes its lock during a SIGTERM exit.
- If the scratch `SingletonLock` does not name the pid within `--lock-wait`, `start` stops that pid and exits 1, with no second try. If the pid exits with no lock and did not hand off, `start` starts one more Chrome at once. That try runs each check of a start again. If it gets no lock either, `start` exits 1, and the line names both tries: `scratch: pid <pid1> exited with no scratch lock (<record>); the second start, pid <pid2>, exited with no scratch lock too (<record>). If CFFIXED_USER_HOME stopped working, Chrome handed off to another Chrome`. A second Chrome that hands off gets this line too. A second try that fails in another way, such as at `--lock-wait`, gives `scratch: pid <pid1> exited with no scratch lock (<record>); the second start: <reason>`. The row `start` in [`scratch`](#scratch) has the form of the record. `setup` and `debug` stop their pid in the same way, with one try. Their flagged Chrome writes to no file, so their line of an exit has no record.
- `start` starts no other Chrome after a hand-off. A second start would hand off too and open one more window in the Chrome that took the first, which can be the real Chrome. A hand-off is an exit 0, or the text `Opening in existing browser session.` in a line of `gate/start.log`. A hand-off of Chrome 156 exited 0 (spec section 7, item 6.1), and the line is a text of the user interface that can differ in another language (from general knowledge). So a Chrome that exits 0 for another reason gets no second start either. After a hand-off of the first Chrome, `start` exits 1 with `scratch: pid <pid> handed off to another Chrome (<record>). CFFIXED_USER_HOME did not keep it off the data folder of that Chrome, so start does not try again`.
- `second` spawns only beside a Chrome that shows the scratch environment works in this run. The lock holder must have a record with the same process start time, and that record must have the kind `start` or `adopt`. It refuses a holder of kind `debug` or `setup`, because `--user-data-dir` put that lock there, so it shows nothing about `CFFIXED_USER_HOME`. Without this check, the process could hand off to the real Chrome. So `Kind` in `pids.json` is not only evidence now: `second` reads it.
- A key or a click goes to the window only after a check of the front pid. An unknown front pid counts as a failure. See [Front pid](#front-pid). A key also needs no window of another pid above the pid. See [Key focus](#key-focus).
- On any exit, the watcher stops the scratch pids.
- `prepare` and each verb refuse the real home, also under another spelling of its path.

## Teardown

`stop` sends SIGTERM, waits 15 s, and then sends SIGKILL. With no record it exits 0, so it can run twice.

- A live recorded pid that no lock names gets no signal, and its record stays. The record drops once the pid dies.
- `stop` keeps the home as evidence. It logs a note for a pid that it left alive, and it exits 0.
- `stop --pass` fails on a live pid with no lock: it exits 1, names the pid, and keeps the home. It also compares the real Chrome pids with `real-before`. If one went away, it exits 1, names the pid, and keeps the home. A new real pid is only a note. If all agree, it removes the marked root and home.
- `stop --pass` with the home already gone exits 0.

**Watcher.** `start`, `setup`, `debug`, and `adopt` each start one detached `scratch watch` for their owner. A `start` with a second try starts two. It checks every 500 ms. When the owner is gone, it stops that owner's records once and keeps the home. So a script needs no trap: exit, crash, SIGTERM, and SIGKILL all end the same way. A watcher ends when no record of a live owner is left, or when the home is gone. A record that the stop left, such as a live pid with no lock, does not keep it running. It logs to `gate/watch.log`.

**Next-run rule.** `prepare` stops every recorded pid that it finds, and it moves a kept record aside with the old home. `start`, `setup`, and `debug` stop the records of a dead owner, wait for one that is still pending, and then refuse a live lock.

**A killed watcher.** If only the watcher dies, `stop` still works. If the owner dies too, the Chrome runs on until the next run. The next-run rule then stops it.

**Known gap.** If `start` gets SIGKILL between the spawn and the record, a Chrome stays with no record. The next `prepare` or `start` refuses to run beside it and names the pid. The process of `second` has no record at all, so if `second` dies first, that process stays.

## Preflight

`make gate-preflight` runs the checks. If they all pass, it runs the self-test. The self-test starts a real scratch Chrome. Since #75 its setup run opens no file panel and sends no key. A new Chrome window still takes the focus for a moment: in the live run of 2026-11-07, `uidrive front` every 250 ms showed the setup Chrome in front for about 0.75 s and the proof Chrome for about 1.75 s.

`GATE_DRY_RUN=1 make gate-preflight` runs only the checks. It starts no Chrome and writes no scratch folder. The exit is non-zero on any failed check, in both modes.

| Line | Meaning |
|---|---|
| `PASS <check>` or `PASS <check>: <detail>` | The check passed. |
| `FAIL <check>: <detail>` | The check failed. The detail can be missing. |
| `NEEDS PERSON: <what>` | The next step is for a person. It follows the `FAIL` line. |
| `SKIP self-test` | A dry run. |
| `SKIP self-test: a check failed` | No dry run, and a check failed. No Chrome started. |
| `NOTE prefs-file: <text>` and `NOTE panel-file: <text>` | The file time of a real preferences file, with `stat` only. See [The real preferences file](#the-real-preferences-file). A note never fails the run. |

The checks are `accessibility`, `screen recording`, `screen unlocked`, `default browser`, `Chrome version`, `cliclick`, and `front pid`, in this order. `uidrive check` answers all but the version, so with no `uidrive` those six lines fail. `front pid` runs the query of the focus guard. It fails if the query fails. No grant fixes that. A change of focus during the read also fails it, and then a new run passes. A Chrome below major 156 fails. A Chrome above 158.0.8127.36, the newest Chrome with a live pass of the self-test (#196), passes with a note. The version comes from the app bundle, so Chrome does not run.

**The check `default browser` (#242).** `uidrive check` prints `default_browser=<bundle id>`: the app that macOS opens an `http` link with, or `none`. It only reads the setting, and it opens no address. The check passes when the id is `com.google.Chrome`, with no case. Reason: on a seeded profile, a Chrome that is not the default browser shows the bar "Google Chrome isn't your default browser", and Chrome holds the debugger bar back behind it. Run 1 of G2 of M2.1 failed that way (`test/acceptance/M2.1.md`). The harness never changes the setting.

| Line | When |
|---|---|
| `PASS default browser` | The id is that of Chrome. |
| `FAIL default browser: <bundle id>`, then `NEEDS PERSON: make Google Chrome the default browser in System Settings` | Another app is the default browser, or the id is `none`. |
| `FAIL default browser: uidrive check printed no default_browser line, run make gate-tools` | The `uidrive` is of an older build. No `NEEDS PERSON` line follows, because no step in System Settings fixes that. |
| `FAIL default browser: <error>` | `uidrive check` failed. |

`gaterun` has one more check of its own, `gate binaries`, because `scratch preflight` runs before the gate tools of a target are built. See [The check `gate binaries`](#the-check-gate-binaries).

The self-test prints `PASS` lines for `setup run`, `lock pid`, `ps`, `host log`, `attached: <start>`, `Cancel press`, `detach:canceled_by_user`, and `real pids unchanged`. `<start>` is the first worker line that starts with `startup`: `startup by onStartup` or `startup by timer`, or `no startup line` if none came. Then it prints `PASS self-test`, or `FAIL self-test: <reason>` with the kept home in the reason. A failed self-test reads the lock again. With the screen locked, the line is `FAIL self-test: the screen locked; the self-test saw: <reason>`, and `NEEDS PERSON: unlock the screen` follows. See [The lock in a run](#the-lock-in-a-run).

**A failure after the host log.** While Chrome still runs, the self-test saves `selftest-failure.ax.txt` (the full `uidrive list`), `selftest-failure.windows.txt`, and `selftest-failure.png` (one window of the scratch pid) in the `gate` folder of the kept home. The reason names these files and has `bars shown:` with the text of each bar in the list, `<n> with no text`, `none` if the list has no bar, or `unknown, no list` if the list failed. A failed save is noted in the reason and does not replace the failure.

**The start of the stub worker (#165).** **Shown by live runs (2026-11-17, Chrome 157.0.8103.79, beside the real Chrome):** the self-test failed in 2 of 4 runs of `make gate-preflight`, with `FAIL self-test: scratch: no attached line in the port log after 30s; bars shown: none`. `host.log` showed that the stub host started, and `port.log` stayed empty, so the worker ran and never got `runtime.onStartup`. The window image showed one New Tab and no `data:` tab. Runs 3 and 4 passed. Run 3 of [the bar study](#the-bar-study) had the same failure on Chrome 156. Why is not known. So the stub worker now starts its run as the bar study worker does: on `runtime.onStartup`, or on a timer of 2 s. Step 3 of [the bar study](#the-bar-study) has the rule, and why a run in the setup Chrome does not count. `PASS attached: <start>` names the start. A failed run writes `run error <text>`. The self-test takes only a worker line that is `attached` or starts with `attached `, so an error text with that word does not pass. `TestWorkerStartRules` runs the start of both workers under `node` with a fake `chrome`. **Shown by live runs (2026-11-18, Chrome 158.0.8127.36, beside the real Chrome, #196):** run 2 of the three preflights in [Chrome 158 and the tracked preferences](#chrome-158-and-the-tracked-preferences) passed with `PASS attached: startup by timer`, and runs 1 and 3 with `startup by onStartup`.

**Shown by a live run (2026-11-05, Chrome 156.0.8078.80, beside the real Chrome).** The three lines on the file panel and its keys hold for the setup route of that date. Since #75, `setup` opens no file panel.

- The lock names the started pid.
- `CFFIXED_USER_HOME` works together with `--user-data-dir` in a setup run. The extension of that run starts in the proof run.
- The front pid stays the Chrome pid while the file panel is open.
- The file panel is a window of the Chrome pid, and the Accessibility tree of that pid reaches its controls.
- CGEvent keys reach the file panel through `.cghidEventTap`. `postToPid` does not reach it. See [Key delivery](#key-delivery).
- The Accessibility walk finds the debugger bar in a real window, and `press` on `cancel` finds one match.
- `frame=` reads on the buttons and groups of a real window.
- `click-on` clicks the Confirm and Decline buttons of the prompt window, and the click reaches the page. Its window check passes there, so the frame of the Accessibility window is within 1 point of the bounds in the window list. See [Press and click](#press-and-click).

**Not yet shown by a live run:**

- `uidrive drag` moves a Chrome tab: the tab strip takes the `cliclick` events, the three steps pass its drag threshold, a move of about 200 points detaches a tab, and the drag stays live with no move events during the hold.
- The front pid stays the Chrome pid while the `drag` button is down.
- `frame=` reads on the tabs and the group header of Chrome.
- A `press` with two matches. The Go `press` passes no `--index`, so it would fail on exit 5.
- The watcher stops a real Chrome.

**Answered (2026-11-07, #75):** the file panel opened in a folder of an earlier run, because it keeps its last folder in the real preferences file, not in the scratch home. See [The real preferences file](#the-real-preferences-file).

### Chrome 158 and the tracked preferences

**The failure (#196).** On 2026-11-18 the Chrome on disk changed from 157.0.8103.79 to 158.0.8127.36. Two runs of `make gate-preflight` in G1 then failed with `FAIL self-test: scratch: no native host line with the origin and the root after 30s`. The normal start had reset the tracked preferences that the setup run wrote. In `Default/Preferences`, `prefs.tracked_preferences_reset` listed `extensions.settings.<id>` of five extensions, the stub among them, and `extensions.ui.developer_mode`, `pinned_tabs`, and `schedule_to_flush_to_disk`. In `Secure Preferences` the stub kept only `{"disable_reasons": [16777216]}`. So the stub did not load and never started the host.

**The cause.** **Shown by live runs (2026-11-18, Chrome 158.0.8127.36, beside the real Chrome, each on a new scratch home):**

- Chrome keeps two hashes for each tracked preference under `protection.macs` in `Secure Preferences`: a hex MAC and `<name>_encrypted_hash`. For the same value, the setup run and the normal start wrote the same hex MAC. For `homepage` with the value null, it was `C006EFB5…` in both runs and in the home of the Chrome 157 control. The encrypted hashes differed: the setup run wrote `djEx…`, which is base64 for the prefix `v11`, and the normal start wrote `djEw…`, which is `v10`.
- Runs with one flag changed at a time, and no setup steps: `--user-data-dir` alone gave `v11`, with the path as `/var/folders/…` and as `/private/var/folders/…`. `--user-data-dir` with `--remote-debugging-pipe` gave `v11`. The pipe with no `--user-data-dir`, so with `CFFIXED_USER_HOME` only, gave `v10`, and Chrome refused the pipe: `DevTools remote debugging requires a non-default data directory. Specify this using --user-data-dir.`
- So with an explicit `--user-data-dir`, Chrome 158 encrypts these hashes with a different key. A normal start uses the default data folder and the default key, so it cannot check those hashes. It then resets each tracked preference that has a value. The path form, the pipe, and the seed of `setup` (see [Debugger bar](#debugger-bar)) are not the cause: with the fix below, the seed stays and the self-test passes.
- The framework of Chrome 158 has the names `kKeychainKeyProviderUserDataDirProtection`, `kUseKeychainKeyProvider`, `kEncryptedPrefHashing`, and `kDisallowLegacyPrefMacFallback` (string search, 2026-11-18). That `v11` is a keychain key bound to the data folder comes from these names and the runs, not from the source. Why Chrome 157 kept the extensions is not known. It can be that Chrome 157 did not check the encrypted hashes, or that it did not use the `v11` key.

**The fix.** Each flagged run adds `--disable-features=KeychainKeyProviderUserDataDirProtection`. That is the setup run of `setup`, of the self-test, and of `barstudy`, and the run of `debug`. **Shown by live runs (same date and version):** with the flag, a run with `--user-data-dir` and the pipe wrote `v10`, and its encrypted hash of `homepage` was equal, byte for byte, to that of a normal start. A `setup` and then a `start` left no `prefs.tracked_preferences_reset`, the stub at location 4, `developer_mode` true, and a `host.log` line from the start with `--profile-directory=Default`. A `debug` run and one more `start` on the same home kept all of it. `make gate-preflight` passed three times in a row with `PASS attached: <start>`. The normal start keeps R9: its argv is `--profile-directory=<profile>` only. A Chrome that does not know the feature name ignores it (from general knowledge). Chrome 156 and 157 are no longer installed on the gate Mac, so this is not checked. The flag turns off a protection of Chrome: a Chrome with `--user-data-dir`, which a debug pipe can drive, then gets the default key. If `CFFIXED_USER_HOME` does not move the keychain, that is the key that encrypts the data of the real Chrome (from general knowledge, unverified). A flagged run opens only the scratch profile, which has no data of the real Chrome. Keep the flag out of any run that opens a real profile.

**Checked (2026-11-21, after the M2.1 gate, Chrome 158.0.8127.36).** No kept scratch home (`barstudy`, `preflight/failed-*`, `failed-*`) has a `Library/Keychains` folder. So `CFFIXED_USER_HOME` does not move the keychain. A scratch Chrome keeps its key in the keychain of the user, in the same item as the real Chrome. This comes from the files and from general knowledge, and no key value was read, so it is strong and not proof. The same holds for each normal start since M1, because a normal start writes `v10` with no flag. The flag adds only the flagged runs, which a debug pipe drives. Only the harness holds the pipe, and no CDP command gives the key (from general knowledge). The flag `--use-mock-keychain` can keep a flagged run off the real key (from general knowledge, not tested). The normal start cannot have it (R9), so the two runs would again use two keys. So the flag stays, with the rule above.

**If it comes back.** A later Chrome can rename the feature or stop the fallback to the default key. The self-test then fails at `host log` again. Compare the first four letters of `protection.super_encrypted_hash` in `Secure Preferences` of the kept home after `setup` and after `start`. `djEx` after `setup` means that the flag no longer works.

### Debugger bar

The self-test presses Cancel on the real debugger bar, and it must see `detach:canceled_by_user`. Live runs of 2026-11-05 on Chrome 156.0.8078.80 (#62) show what can hide that bar:

- **The bar of the session restore.** After a setup run, the started Chrome shows the bar "Continue where you left off: Chrome can restore your tabs every time you restart". The debugger attach succeeds, the port log has `attached`, and the window shows that bar alone, for at least 30 s. Its `Close` is the `AXButton` at depth 9 at `1178,153`. The `gate` tab is the active tab.
- **The proof.** In a run with a side script, a press of that `Close` by `AXPress` was followed by `PASS Cancel press` and `PASS detach:canceled_by_user`. So the debugger bar waits behind the other bar, and it does not fail to appear.
- **The fix.** `setup` sets `browser.session_restore_infobar_times_shown` to 3 in the `Preferences` of its profile, after its Chrome ends. Chromium stops the bar at that count (`kSessionRestoreInfoBarMaxTimesToShow`, from source, Chromium `main`, fetched 2026-11-05). A profile that no `setup` ran on keeps the bar. If `setup` finds no `Preferences`, it writes none and logs a note.
- **The result.** Each home gets one arm of the study `CentralizedInfoBarFramework`, in `ChromeFeatureState`. In the arm `Control_20261103`, three runs with no seed failed with no Cancel, and three runs in a row with the seed passed. The count read 3 in the running profile, and the window showed the debugger bar alone. One more run with the seed passed in the arm `EnabledV1_20261103`.
- **Not in `prepare`.** The same value written before the first run left a profile with no `created_by_version`. In the one live run of that form, the host started, the port log stayed empty, and the worker never saw `runtime.onStartup`. One run does not show that the seed caused it, so the seed went after the setup run. Run 3 of the bar study (#72) had the same failure with no seed at all, so the seed is not the cause. Two self-tests of 2026-11-17 on Chrome 157.0.8103.79 had the same failure with the seed after the setup run (#165). See [Preflight](#preflight).

**Unverified.**

- Why the same self-test passed before, at 18:16 on 2026-11-05 and in the last two runs of #56. A pass removes the home, so no passing home exists to compare. Only `EnabledV1` lists `MigratedSessionRestore`, and all three kept homes of this failure have `Control`. So the arm may decide it. No run with no seed in the arm `EnabledV1` was seen, so that is a lead and no proof. On Chrome 158 (2026-11-21, #210) the arm `Control_20261116` lists `MigratedSessionRestore/true`, and with that variations seed applied no bar of the session restore showed (see [The bar study](#the-bar-study)). That fits the lead. The homes of 2026-11-05 are gone, so it stays unverified for Chrome 156. A second lead (#72): the order of the two bars at a start varies. In start 1 of run 1 of the bar study, the debugger bar showed first and alone, so a self-test with no seed can pass when its attach comes first.
- The same bar in a real profile. No run read a real profile. The bar study shows it on a new scratch profile in a normal start: see [The bar study](#the-bar-study).

**Answered (2026-11-07, #72):** the rule that keeps the debugger bar back is a queue of Chrome, from source at tag 156.0.8078.80, and the bar study shows it live. See [The bar study](#the-bar-study) and spec 12.1. The key or the count can still change in a later Chrome, and the seed then does nothing. The reason then names the bar under `bars shown:`.

**Answered in part (2026-11-21, #210):** on Chrome 158 the bar of the session restore showed only at the first normal start of a home. That start fetches the variations seed, and each later start of the home applies it. See [The bar study](#the-bar-study).

### The bar study

`scratch barstudy` shows what Chrome does with the debugger bar while another bar is in the window (#72, spec 12.1). It runs the extension in `test/gate/barstudy` on a profile that `setup --no-seed` made, so the bar of the session restore can show. It never runs on a real profile.

1. It checks the grants with `uidrive check`: Accessibility and an unlocked screen. With a failure it starts no Chrome and writes no folder. A window image needs Screen Recording too, and a missing image is only a `NOTE`.
2. It prepares `$TMPDIR/lba-gate/barstudy`, writes the stub host, runs `setup --no-seed`, and starts Chrome with `--profile-directory=Default` only.
3. The worker starts its run on `runtime.onStartup`, or 2 s after the worker starts if no `runtime.onInstalled` with the reason `install` came first, because run 3 below got no `runtime.onStartup`. The load of the setup run fires `runtime.onInstalled` with that reason. Its reload can fire it with `update`, so a run can start in the setup Chrome if that Chrome lasts 2 s more. That Chrome then closes, and each start clears the logs. The worker opens one background tab in a group `agent · barstudy`, as LBA does, and attaches the debugger to it. Then it changes the window at fixed times after the attach: at 15 s it navigates the front tab to `about:blank`, at 30 s it opens a new tab in front, and at 45 s it brings the agent tab to the front. It logs each step, and the height of the front tab on each change, because a bar above the page makes the page smaller. The stub worker of the self-test starts the same way since #165.
4. The study reads the window every `--every` for `--hold`, and prints one `READ` line for each read. Each change of state saves the full list and a window image of the scratch pid in the evidence folder.
5. Then it presses the close button of the first bar that is not the debugger bar, as a person would. It finds the button by its frame inside that bar in the last read, counts the `close` buttons before it in that list, and presses it by that `--index`, by the pid, with no second walk. A change of the window between that read and the press can still move the index to another button. The default holds keep the press away from the steps of the worker. If the bar or its button is gone at the press, a `NOTE no close pressed` line follows, and the Cancel step still decides. It reads until the debugger bar and Cancel show, for at most 15 s, and presses Cancel. `detach:canceled_by_user` must follow. Then it reads for `--after`, so a bar that waited behind the debugger bar can show.
6. It stops Chrome by the pid and reads the scratch `Preferences`. Each later start of `--restarts` does steps 4 to 6, with `--restart-hold` in place of `--hold`. That hold ends before the first step of the worker, so it shows the window as Chrome opened it. On Chrome 158 such a start showed no bar of the session restore, and the count went up (2026-11-21, below; that the variations seed of start 0 is the cause is not shown). That is a result, not a failure.
7. `stop --pass` ends the run, so the real Chrome pids are checked.

A press needs no key and no click, so the study moves neither the keyboard nor the pointer. Each start of Chrome still takes the focus for a moment.

| Line | Meaning |
|---|---|
| `CHROME <version>` | The version of the Chrome app, from its bundle. |
| `PREFS <start> times_shown=… restore_on_startup=… exit_type=…` | Values that the bar depends on, from the scratch `Preferences` after Chrome ended. `setup` is the value after the setup run. |
| `EVIDENCE <folder>` | The evidence folder of this run: `read-NN.ax.txt`, `read-NN.png`, and `port-<start>.log`. |
| `START <n> pid=<pid>` | A start of Chrome. |
| `ATTACHED <s> after the start` | The time from the lock of Chrome to the `attached` line of the worker. The order of two bars can follow it. |
| `READ +<s> <phase> other=<texts> debugger=<shown or hidden> cancel=<yes or no> group=<yes or no>` | One read. `other` holds the text of each bar that is not the debugger bar. `group` says that the tab group of the worker shows in the tab strip. The time counts from the first `attached` line. |
| `PRESS +<s> close of <text> index=<n>` | The press of the close button of that bar. |
| `SHOWN <s> after the close` | The debugger bar and Cancel showed. |
| `NOTE no other bar to close: …` | The window showed no other bar, which is a result too. |
| `NOTE <text>` | Any other fact that is no verdict, such as no image, no close pressed, or no debugger bar after the close. |
| `PASS <check>` | The setup run, the press of Cancel, `detach:canceled_by_user`, and the real Chrome pids at the end. |
| `WORKER <start> <±s> <text>` | A line of the worker, with its own time on the same base. A line before the first `attached` has a negative time, and a line with no time prints as it came. |

The exit is 0 when the run went through, whatever the window showed, and 1 on a failure of the run. A failure keeps the home and names it. A failure while Chrome runs also saves `barstudy-failure.ax.txt`, `.windows.txt`, and `.png` in the `gate` folder of that home, as the self-test does.

**Shown by live runs (2026-11-07, Chrome 156.0.8078.80, beside the real Chrome).** Three runs, each on a new scratch folder. Run 1 had no reads after Cancel and no `ATTACHED` line yet. Runs 1 and 2 started the worker on `runtime.onStartup` only.

| Run | Start | Count before, after | What the window showed |
|---|---|---|---|
| 1, 2 | setup | absent, 1 | The flagged setup run counts as a start that shows the bar. |
| 1, 2 | 0 | 1, 2 | The bar of the session restore alone, and no debugger bar and no Cancel, in each of 17 reads over 56.6 s. The steps at 15, 30, and 45 s changed nothing. The group label showed in each read. After the press of that bar's close, the debugger bar and Cancel showed at the next read, 1.6 s later in both runs. Cancel gave `detach:canceled_by_user`. In run 2, the 3 reads after Cancel showed no bar. |
| 1 | 1 | 2, 3 | The debugger bar and Cancel alone in 4 reads over 12 s. No bar of the session restore showed, and the count still went up. |
| 2 | 1 | 2, 3 | The worker attached 0.3 s after the start. The bar of the session restore alone in 4 reads, then the same as start 0: the debugger bar 1.7 s after the close, Cancel, and no bar after it. |
| 2 | 2 | 3, 3 | At the count of 3, no bar of the session restore. The debugger bar and Cancel alone, then no bar after Cancel. |
| 3 | 0 | 1, not read | The host started, the port log stayed empty, and no `attached` line came in 30 s: the worker never saw `runtime.onStartup`. The study stopped its Chrome and kept the home. |

`exit_type` read `SessionEnded` after each `stop` by SIGTERM, and the next start still showed the bar in run 2. The front tab height of the worker was 1099 on the New Tab page and 1133 on `about:blank` with either bar alone, and 1155 and 1189 with no bar. So both bars are 56 points high, the bookmarks bar of the New Tab page is 34, and the height cannot tell which bar shows. The evidence folders hold the lists and images. After each run, `ps -p` on each recorded scratch pid found none alive. Runs 1 and 2 ended with `PASS real pids unchanged`, and a `scratch stop --pass` on the kept home of run 3 exited 0, so no real Chrome pid went away.

Not shown: that the bar of the session restore waits behind the debugger bar, as source says, in start 1 of run 1. That run read nothing after a Cancel. The timer start of step 3 came after run 3 and has no live run yet.

**Shown by live runs (2026-11-21, Chrome 158.0.8127.36, beside the real Chrome, #210).** Each run was on a new scratch home, one scratch Chrome at a time. `scratch barstudy --hold 20s --restarts 1`:

| Start | Count before, after | What the window showed |
|---|---|---|
| setup | absent, 1 | `exit_type=Normal` after the flagged setup run. |
| 0 | 1, 2 | The worker attached 0.3 s after the start. The bar of the session restore alone, and no debugger bar and no Cancel, in each of 7 reads over 21.5 s. The group label showed in each read. After the press of that bar's close, the debugger bar and Cancel showed 1.7 s later. Cancel gave `detach:canceled_by_user`, and the 3 reads after it showed no bar. |
| 1 | 2, 3 | After `scratch stop` (SIGTERM, `exit_type=SessionEnded`): the debugger bar and Cancel alone in 3 reads, and no bar of the session restore. The count still went up. |

Three more runs did the steps of `test/acceptance/m2/cc4.sh` with `scratch prepare --home`, `setup`, `start`, and `stop`, with no daemon, so no debugger bar. Each read the window every 1 to 3 s for about 12 s after each start:

| Run | Steps | What the window of Profile 2 showed |
|---|---|---|
| The old order of cc4.sh | `setup` of Default and Profile 1 with the seed, a start of Default, `scratch stop`, `setup --no-seed --profile "Profile 2"`, the pin, then two starts of Profile 2 | No bar in any read, and no text of the bar in the AX tree. The count went from 1 to 2, and from 2 to 3 at the second start. `session.restore_on_startup` was absent, and `prefs.tracked_preferences_reset` was absent. |
| Profile 2 alone | `setup --no-seed --profile "Profile 2"`, then two starts | The bar of the session restore in each read from about 3 s after the start (1 to 2). At the second start, no bar (2 to 3). |
| CC4-noseed first | `setup` of Default and Profile 1 with the seed, `setup --no-seed --profile "Profile 2"`, the pin, a start of Profile 2, a start of Default, then Profile 2 again | The bar in each read of the first start (1 to 2). Default showed no bar (count 3). The second start of Profile 2 showed no bar (2 to 3). |

**The cause.** **Shown by these runs:** after the three setup runs, `Local State` had `variations_failed_to_fetch_seed_streak` 3 and no `variations_seed_date`, so the flagged runs fetched no variations seed. After the first normal start it had `variations_seed_date`, `variations_seed_serial_number`, `variations_last_fetch_time`, and the streak 0. In a start that applied that seed, `ChromeFeatureState` listed the study `CentralizedInfoBarFramework` in the arm `Control_20261116`, with the feature on and the parameter `MigratedSessionRestore/true`. **From source (tag 158.0.8127.36, read 2026-11-21):** with that parameter, `SessionRestoreInfoBarManager::ShowInfoBar` calls `ShowGlobally` on `BrowserInfoBarManager` and adds no bar to a tab, and the count goes up after `ShowInfoBar` on both branches. So the count rose and the window showed no bar. **Not shown:** in these runs each start with no bar came after a normal start that `scratch stop` ended, so the runs do not tell the variations seed apart from another trace of that start. The feature state and the source point to the seed. A run that removes the variations seed before the start of Profile 2 would tell them apart. Why the migrated branch shows nothing in the window is not known.

**The fix.** `test/acceptance/m2/cc4.sh` runs CC4-noseed first, so its start of Profile 2 is the first normal start of its home, after only the setup runs of `cc2_prepare` and its own. CC4-seed and UC34 come after it. `setup --no-seed` and `barstudy` stay the same. **Shown by the run of record (2026-11-21, 46b4874, `make acceptance-m2-lifecycle`, exit 0):** in each `cc4/noseed/<control>/before.ax`, both windows of Profile 2 had the bar of the session restore and no debugger bar, and T18 passed. Spec 12.1, item 6, has the record. `gaterun` gives a row with `profile_seed: false` the same order, with no live run yet (#329, see [The home of a row with `profile_seed: false`](#the-home-of-a-row-with-profile_seed-false)).

**If it comes back.** A later Chrome can fetch the variations seed in a flagged run, or apply one at the first start. T18 then says "nothing held it back" again. Repeat the runs above on a scratch home and keep the home: a `stop --pass` removes it. Read `variations_seed_date` in `Local State` after the setup runs, and the line of `CentralizedInfoBarFramework` in `ChromeFeatureState` after the start of Profile 2.

## The real preferences file

`~/Library/Preferences/com.google.Chrome.plist` belongs to the user, and the real Chrome uses it. No code of this harness writes, removes, restores, or copies it, and no code reads its contents. The same goes for the file of the panel service, `com.apple.appkit.xpc.openAndSavePanelService.plist`. `scratch preflight` takes only the file time of each, with `stat`, and `test/gate/scratch/prefsfile.go` is the one code file that names them. Static tests hold this.

**What the file panel changed (2026-11-07, Chrome 156.0.8078.80, beside the real Chrome, issue #75).** Up to #75, `setup` loaded the extension through the file panel of Load unpacked. Two live runs used that code, each on a new scratch folder. A watcher read the key names of the Chrome file and a SHA-256 of each value, in memory, and it took the file time of the panel file. It never printed or saved a value.

| Run | What ran | Chrome file | Panel file |
|---|---|---|---|
| No panel | 60 s with no scratch Chrome, then `scratch debug` (flagged), `scratch start` (no flag), `stop`, about 3 minutes in all | No move. | No move. |
| Panel | 60 s with no scratch Chrome, then `scratch setup`, 60 s with no Chrome, `scratch start`, `stop` | A move 5.7 s into `setup`, with no value changed. A move 3.3 s after `setup` ended, with `NSOSPLastRootDirectory` changed. | A move 3.2 s after `setup` ended. |

Nothing moved during a `start`, a `stop`, or a wait. The file has four keys: `LastRunAppBundlePath`, `NSNavPanelExpandedSizeForOpenMode`, `NSOSPLastRootDirectory`, and `NSWindow Frame GoToSheet`. The last three are strings of the macOS shared cache and not of the framework of Chrome 156.0.8078.80, and the first is a string of that framework (string search, 2026-11-06). So the second move of G3 on 2026-11-06 came after its setup run ended, and not from its first `start`.

**The writer: the file panel of the setup run.** The grade is "by timing and elimination": strong, and not proof. The key that changed is a key of the panel, it changed only in the run with a panel, and its second write came when no scratch Chrome ran, 0.1 s after the panel file moved. With no log of the preferences daemon, a write by AppKit inside the scratch Chrome is not told apart from a write by the panel service. The real Chrome ran through both runs (one pid in `real-before`) and moved nothing in the run with no panel or in any wait. That it did not write at that moment is not proven, only very unlikely.

**Why `CFFIXED_USER_HOME` did not keep it out.** Every scratch Chrome has it, and the file still moved. A small Swift probe (verified 2026-11-06, a read only, not Chrome) put a test domain under a scratch home: `CFFIXED_USER_HOME` moved `NSHomeDirectory()`, but a read of preferences still did not find the domain, and `__CFPREFERENCES_AVOID_DAEMON=1` changed nothing. So no setting of the scratch environment is known to move these writes.

**Is the change safe?** `NSOSPLastRootDirectory` is where the next file panel of the real Chrome opens, so it can open in a scratch folder. The other two panel keys hold a size and a frame of the panel. The recent places in the panel file can show a scratch folder in the panels of other apps too. All of this is from general knowledge and unverified, and no value was read. These keys hold no profile data, extension, or flag, and nothing in them acts before a file panel opens. The change stays after a run, because nothing restores it. A pick of a folder in any file panel of Chrome sets the key again. Runs before #75, G1 to G3 included, made the same change.

**The fix (#75).** `setup` loads the folder with the CDP command `Extensions.loadUnpacked` and then reloads it with `chrome.developerPrivate.reload`, so it opens no file panel and sends no key. **Shown by live runs (2026-11-07, Chrome 156.0.8078.80, beside the real Chrome):** `make gate-preflight` passed with `PASS host log`, `PASS detach:canceled_by_user`, and `PASS real pids unchanged`. So the extension of this route runs in the proof Chrome, which has no flag, after the setup Chrome ends. G1 (`make acceptance-chrome`) passed all 23 rows, with two setups on one folder and a setup after a folder move. G3 (`make acceptance-lifecycle`) passed all 15 steps, `EXT-RELOAD` included. In all three runs, and 20 s after each, a watcher that used only `stat` saw no move of either file, and both `NOTE` lines of the preflight read `no move during the preflight`.

**Why the reload makes the load last.** Chromium marks an extension that CDP loaded and drops it at the next start, and a reload loads the folder again as a plain unpacked extension with no mark (from source, Chromium `main`, fetched 2026-11-06, not the 156 build). The live runs above show that the load lasts on 156.0.8078.80. This goes around a rule that Chromium has on purpose, so a later Chrome may stop it. Then the self-test fails at `host log`, and `setup` itself still passes. The route with the file panel is in git before #75.

**The lines.** `preflight` stamps both files before its checks and prints one line for each:

| Line | Meaning |
|---|---|
| `NOTE <label>: last moved <time> (stat only, contents not read)` | A dry run, or a check failed. |
| `NOTE <label>: no move during the preflight, last moved <time> (stat only, contents not read)` | The file time did not change from the first stamp, before the checks, to the end of the self-test. |
| `NOTE <label>: moved during the preflight, <t1> to <t2> (stat only, contents not read, a stat names no writer)` | It changed. The real Chrome can also move it, so this is no failure. |
| `NOTE <label>: no such file (stat only)` | No file. A file that comes or goes is a move. |
| `NOTE <label>: unknown, <error> (stat only)` | The stat or the home failed. |

The label is `prefs-file` or `panel-file`. A time is UTC with nine digits. A move after the line prints does not show. `m1_lifecycle.sh` runs a dry preflight, so G3 shows only the first form.

## Press and click

`press` works on a control of Chrome's own window, such as Cancel on the debugger bar. It did not work on a button of a web page. This is from live runs on 2026-11-05, Chrome 156.0.8078.80, on the Confirm button of the prompt window (#58):

- `press` exited 0 and printed `AXPress`, with the window visible and focused. Capture listeners on the document saw no event, and the prompt stayed open. The same happened after `activate`.
- `click-on` gave trusted `pointerdown`, `mousedown`, `mouseup`, and `click` events with the target `BUTTON`, and the prompt answered.
- `click` takes window points, not screen points. The numbers of `frame=` are screen points, so `click` with those numbers lands somewhere else in the window. `click-on` does not have this trap.

So exit 0 from `press` gives no proof of a DOM event on a button of a web page. Why `AXPress` fires nothing is not known. Other web pages were not tried, so treat `press` on any web page as unproven until a run shows an effect. `m1_chrome.sh` uses `click-on` on the prompt window, and `m1_lifecycle.sh` uses it on Reload on the `chrome://extensions` page. `EXT-RELOAD` in G3 is what shows that second click. A click moves the pointer, and a press does not.

## The one case for a person

A person acts only for a missing macOS grant, a locked screen, or another default browser, and `preflight` names each with `NEEDS PERSON`:

- Grant Accessibility to the terminal.
- Grant Screen Recording to the terminal.
- Unlock the screen.
- Make Chrome the default browser in System Settings.

Everything else is for the subagent.

A run of M2.2 also has these needs, and `preflight` checks neither of them (`test/gate/scratch/preflight.go` names only the four cases above):

- The internet. The rows with the tag `network` (eight rows of step `g1` on 2026-11-24, in `cc1.json`, `cc6.json`, and `m22.json`) load a page or a CAPTCHA vendor script from the internet (plan 7.3, D4). G3 needs it for `example.com` and `iana.org`.
- No notification banner at a key. A banner, or any other window of another app above layer 0, refuses a key (see "It fails closed" in [Key focus](#key-focus), which has this case from general knowledge). A handover whose alert shows in the extension window, with the side panel closed, posts a system notification (`notifyHandover` of `extension/src/notification.ts`), and the row `CC6-closed` checks it. In the J7 record of #244 (spec 17.4, Investigation records), the next `uidrive key` after a notification passed its focus guard in the record run and was refused by it (exit 3) in an earlier run, so a gate row puts no key right after a notification. The record does not name the window that refused it. Whether macOS shows that notification as a banner on the gate computer is unverified.

A run of M4 also has this need, and `preflight` does not check it (#424, 2026-12-04):

- The pasteboard (plan D35, AM12). A scratch Chrome and the person share the system pasteboard of macOS. The clipboard rows of the M4 table and the kit of `make investigate-m4` (J2, J3, and J11) save its text and put it back (`test/README.md`, "The pasteboard of a clipboard row"; `test/investigate/m4/README.md`, "The pasteboard"), so no person is needed for it. A person at the computer copies nothing while G1 or INV runs. The two limits of D35 stay: an item that is not text is not saved, and a `gaterun run` stopped by a signal does not put the text back.

## Display hold

A live gate needs an unlocked screen for its whole run. On G3 of 57e5d05 (2026-11-07, #91), `pmset -g log` has `Display is turned off` at 13:21:06, with `displaysleep 10` in `pmset -g`. The screen locked, each later walk saw 2 nodes, each window image failed, and 7 of 15 steps failed. No code of the harness held the display awake, and G3 read the lock only at its start.

The live targets of [Build](#build) have the phony target `gate-awake` first. A target runs its recipe once for each make, so this runs once. It runs `test/gate/awake.sh` with the pid of make, which is the parent of the recipe shell. The script starts `/usr/bin/caffeinate -d -i -w <pid>` with no stdio, checks that it still runs 0.2 s later, and prints `HOLD display awake: caffeinate pid <C> ends with pid <P>`. So one hold covers the builds and the run, also the builds between the preflight and the script in `make investigate`, `make investigate-m2`, `make investigate-m22`, and `make acceptance-m2`, and between the preflight and the runner in `make acceptance-m22`, and in the same way in `make investigate-m4` and `make acceptance-m4` (#399), and in `make investigate-m5` and `make acceptance-m5` (#481), where it also covers `gate-archive`. If caffeinate does not start, the target fails before any Chrome. A dry run holds too. The hold ends with its make, and `make acceptance-chrome` has no dry run: `m1_chrome.sh` reads no `GATE_DRY_RUN`.

caffeinate(8) has no flag for the screen saver or for the lock. `-d` keeps the display from its idle sleep, `-i` keeps the system from its idle sleep, `-s` keeps the system awake on AC power only, and `-u` declares the user active, turns a display on, and lasts 5 s by default. `-w` is ignored when caffeinate runs a utility, so the hold runs none. The gate uses `-d` and `-i`.

| Fact | Grade |
|---|---|
| `-d -i -w <pid>` takes `PreventUserIdleDisplaySleep` and `PreventUserIdleSystemSleep` for that pid. | Verified 2026-11-07 with `pmset -g assertions`, and `TestGateAwake` reads the first. |
| The hold ends after a normal end, a failure, a SIGTERM, and a SIGKILL of make. | Verified by `TestGateAwake`, by the pid of the caffeinate. |
| The pid in the recipe is the pid of make, with GNU Make 3.81. | Verified 2026-11-07, and `TestGateAwake` checks it. |
| The assertion keeps the display on past `displaysleep`. | From general knowledge. No live run has held past 10 minutes of idle time yet. |
| The assertion also keeps the screen saver from starting. | From general knowledge, unverified. caffeinate(8) names no screen saver. |
| With no display sleep and no screen saver, macOS does not lock the screen for idle time. | From general knowledge, unverified. caffeinate(8) names no lock. |

A person can still lock the screen, and no hold stops that. So each live script reads the lock when a step fails: see [The lock in a run](#the-lock-in-a-run).

**Known gap.** A SIGKILL of the make pid alone ends the hold, and a script that make started runs on with no hold. Its scratch watcher still stops Chrome when the script ends.

**A direct run** of a script holds nothing. To hold one, put the hold on the pid of the shell that `exec` turns into the script:

```sh
GATE_BIN=$PWD/test/gate/bin bash -c 'test/gate/awake.sh $$ && exec bash test/acceptance/m1_lifecycle.sh --only UC15-GROUP'
```

## The lock in a run

`uidrive check` prints `screen_locked=`. Each live script reads it when a step fails, because a locked screen reads as no window, no match, and no image, and the step would name a product fault that it never saw. A read that fails counts as no lock, so the step keeps its own text. The read names no pid. In G3 it is the one call of `uidrive` outside `ui`, in `screen_locked`. In G1 and G2 it goes through `cc2_ui check`, which stays the one caller of `uidrive` and adds no pid for `check`. In `gaterun` it goes through `run` of `ui.go`, the one caller of `uidrive` there, which adds no pid for `check` too.

| Script | Where | Lines | Then |
|---|---|---|---|
| G3 `m1_lifecycle.sh` | `fail`, in a step | `FAIL <id>: the screen locked`, then `NOTE <id>: the step saw: <text>` | Each later step prints `FAIL <id>: not run, the screen locked`. The teardown still copies the evidence and runs `scratch stop --pass`. |
| G1 `m1_chrome.sh` and G2 `run.sh` | `m1_step` | `FAIL <id>: the screen locked`, `NOTE <id>: the step saw: <note>`, and a row with both | `m1_step` stops the scratch Chrome. Each later step prints `FAIL <id>: not run, the screen locked` and a row. `END` still runs, and it is never read as a lock, because it needs no screen and it is the proof for the real Chrome. |
| `gaterun run` | a failed row with a Chrome | `FAIL <id>: the screen locked`, then `NOTE <id>: the step saw: <reason>`, and a line in `M2.2.md` with both | The row has stopped its scratch Chrome. Each later row prints `FAIL <id>: not run, the screen locked` and gets a line. `END` still runs. No live run has reached this branch yet. |
| `scratch preflight` | a failed self-test | `FAIL self-test: the screen locked; the self-test saw: <reason>`, then `NEEDS PERSON: unlock the screen` | The self-test has stopped its Chrome. |

**A dark tree is no evidence.** A no match on a walk of 2 nodes or less read no window: on G3 of 57e5d05 such a walk let `UC15-TAB` read its tab as gone. In G3, `ui_seen` reads the count from the text `uidrive: no match in N nodes`, and `ui_absent` is true only for exit 4 with more than 2 nodes. A text with no count is no evidence too. `split_view` gives `unknown` on a read with no evidence, and that fails `PULLED-TAB`. In G1 and G2, `cc1_dump` refuses a full list of 2 rows or less. A full list has one row for each node but the menu bar, so the dark tree gave 1 row, and the limit of 2 leaves a margin. The readers of a missing row, `cc1_panel_gone` and `bar_after_cancel` of G2, read only such dumps. Each no match of the G3 runs that passed saw over 130 nodes, on 2026-11-06 and 2026-11-07. The retry loops, such as `press_cancel` of G3 and `cc2_find` of G1, wait on exit 4 as before, because a new Chrome can have no window for a moment. They fail at their limit, and the lock read then names the cause.

**A missing scope is no evidence (#559).** The check `ax` of `gaterun` reads the texts of one scope in a full list (`test/README.md`, "The checks"). A list with no row of that scope read nothing of it. So `contains` and `lacks` fail there and name the scope, as `no_text` in `panel` fails on a window with no panel. Up to #559 `lacks` passed there, so a row that wanted no prompt in the extension window passed on a read with no extension window. A row that means that the scope is gone, such as no extension window or a closed panel, says so with `absent: true`, which passes only on a list with no row of the scope. The `wait` for `control` with `gone: true` still takes a scope with no row as gone. That is the open issue #564 (filed on 2026-12-04, found by #559): such a wait passes when its scope is missing, and many of these steps mean "the window closed" on purpose, so each step needs a review before the rule can change.

`find_tab` empties `TAB_ROW` first. On G3 of 57e5d05, `PULLED-TAB` printed the row of `UC15-TAB` after a miss.

## `uidrive`

```sh
"$BIN/uidrive" <command> [args]
```

Every action names a pid. Nothing acts on an app name. A key goes to the named pid, and the guards require that pid to be in front, with no window of another pid above it. Usage is parsed in full before anything else runs.

| Exit code | Meaning |
|---|---|
| 0 | Success. |
| 1 | Error. |
| 2 | Bad usage. |
| 3 | Focus guard. The front pid differs or is unknown, a window of another pid is above the pid at a key, or the window at the point of a click is the wrong one, so no key or click went out. A `drag` that loses focus with the button down releases it first, and then exits 3. `activate` exits 3 when its wait ends at the limit: see [Key focus](#key-focus). |
| 4 | No match. stderr has `uidrive: no match in <N> nodes`, the nodes of the walk. The scripts read 2 nodes or less as no evidence: see [The lock in a run](#the-lock-in-a-run). |
| 5 | More than one match. stderr lists them. Use `--index`, or `--outer` for a node with a copy inside it. |

| Command | What it does |
|---|---|
| `check` | Prints `accessibility=`, `screen_recording=`, `screen_locked=`, `cliclick=`, `front_known=`, and `default_browser=`. The first five are `true` or `false`. The last is the bundle id of the app that opens an `http` link, or `none`. It never prompts. |
| `front` | Prints the front pid. It exits 3 if it cannot tell. |
| `guard <pid>` | Exits 3 unless the pid is the front pid. |
| `list <pid> [select]` | Prints each match, numbered from 0. |
| `read <pid> <select>` | Prints all attributes of one match. |
| `press <pid> <select>` | Performs an action on one match through the Accessibility API. It needs no guard. Exit 0 gives no proof of a DOM event on a button of a web page: see [Press and click](#press-and-click). |
| `windows <pid>` | Prints `id`, `x`, `y`, `w`, `h`, `scale`, `layer`, and `onscreen` for each window, front window first. |
| `shot <pid> <png> [id]` | Captures one window of the pid. It never captures the full screen. It refuses a path that is a folder. With no `id`, it takes the first window of the pid on the screen at layer 0, the front window. With an `id`, it takes that window, and it exits 1 when the window is no window of the pid. The `image` check of `gaterun` with `in` gives the `id` of the extension window or of a browser window (#579, `test/README.md`, "The checks"). |
| `activate <pid>` | Brings the pid to the front through the Accessibility API. It needs no guard. Then it waits until the front pid and the key-focus check of a key pass, read every 0.1 s, at most 30 times, and prints `activate <pid>: in front with key focus at read <n>, after <ms> ms`. At the limit it exits 3 with the last refusal. An AX error exits 1. See [Key focus](#key-focus). |
| `key <pid> <spec>` | Sends one key to the pid, such as `cmd+shift+g` or `return`. See [Key delivery](#key-delivery) and [Key focus](#key-focus). |
| `type <pid> <text>` | Sends text to the pid, with the guards before each character. It refuses control characters. |
| `click <pid> <x> <y> [--right]` | Clicks through `cliclick`. It refuses if a window of another pid is on top at that point, in any layer. The `Cursor` window of WindowServer and a window above layer 0 that covers each display at the point do not count. The menu bar and any other window in the cursor layer do count. See [Click point](#click-point). |
| `click-on <pid> <select>` | Clicks the center of one match through `cliclick`, at the screen points of its Accessibility frame. It has the guards of `click`, and the top window at that point must also have the frame of the window of the match, so a second window of the same pid with another frame cannot take the click. A match with no frame exits 4, because a retry can end that. It refuses `--menu`. It prints `click-on` and the match. Use it for a button of a web page: see [Press and click](#press-and-click). |
| `usage-check <verb> ...` | Parses a command line and exits 0, or 2 on bad usage. It has no path to input. |
| `front-parse <front> <info> <pid>` | Applies the decision of the guard to the given `lsappinfo` text. It exits 3 unless the text shows that the pid is the front pid. It has no path to input. |
| `key-focus-parse <pid> <rows>` | Applies the decision of the key-focus check to the given rows, one on each line, front to back: `window <id> <pid> <layer> <x> <y> <w> <h>` or `display <x> <y> <w> <h>`. It exits 3 if the check refuses, and 2 on a bad row. It has no path to input. |
| `click-point-parse <pid> <x> <y> <rows> [<match>]` | Applies the window check of `click` at the screen point `x`,`y` to the given rows, in the form of `key-focus-parse`. A window row can end with the word `cursor`, which stands for the names of the `Cursor` window of WindowServer. `<match>` is one argument `<x> <y> <w> <h>`: the frame of the window of a match, in screen points. With it, the check is that of `click-on`, so the top window at the point must also have that frame. A part of `<match>` can have a fraction, and `w` and `h` cannot be negative. It exits 3 if the check refuses, and 2 on bad usage, a bad row, or a bad match. It has no path to input. |
| `activate-parse <pid> <read> [<read> ...]` | Applies the wait of `activate` to the given reads, with no gap. Each read is a line `front <pid>` or `front unknown`, then a line `windows unknown` or rows in the form of `key-focus-parse`. Read n is the nth read, and the last read stands for each read after it. It prints and exits as `activate`, and 2 on bad usage, a bad read, or a bad row. All reads are parsed before the wait. It has no path to input. |
| `tree-parse <tree> <select>` | Applies the select and the one-match rule of `press` to the given tree, through the same walk as a pid. The tree has one node on each line in walk order: `<depth> <role>`, then a space and the `AXTitle` of the node, if it has one. The first line is the root at depth 0, and each line is at most one deeper than the line before. It prints the match as `press` does and acts on nothing. It exits as `press`, and 2 on bad usage, `--menu`, or a bad line. It has no path to input. |
| `drag <pid> <x1> <y1> <x2> <y2> [--hold <ms>]` | Presses at the first point, moves to the second in three steps, holds, and releases, through `cliclick`. The hold is 0 to 30000 ms, 3000 by default. It has the same guards as `click`, on both points, before the button goes down. It checks the front pid before each move and about every 250 ms of the hold. It prints `held <x>,<y>` in screen points at the start of the hold, and `released` after the release. |

| Select flag | Meaning |
|---|---|
| `--role <AXRole>` | Exact role. |
| `--name <prefix>` | Case-insensitive prefix of AXTitle, AXDescription, AXValue, or AXHelp. |
| `--contains <text>` | Case-insensitive part of the same four attributes. |
| `--menu` | Search the menu bar, not the windows. Not for `click-on`. |
| `--outer` | A match inside another match of the select, with the same text attributes, does not count: a copy. A group header on Chrome 158 needs it: see [The group header on Chrome 158](#the-group-header-on-chrome-158). Two matches side by side, or a match inside a match with other texts, still exit 5. |
| `--index <n>` | Take match n, counted from 0 in the order of `list`. |
| `--action <AXName>` | `press` only. The default is `AXPress`. `AXShowMenu` opens a context menu. |

`read`, `press`, and `click-on` need `--role`, `--name`, or `--contains`.

**Window coordinates.** `click` and `drag` take window points, relative to the front window of the pid. Point = image pixel / scale from `windows`.

**Match lines.** A line from `list`, `read`, `press`, or `click-on` has `role=`, `depth=`, the text attributes, and last ` frame=x,y,w,h`. The frame is rounded screen points from `AXPosition` and `AXSize`. The field is left out if the element lacks either one. Window point = frame point - `x`, `y` from `windows`.

**A held button.** Once the button goes down, every exit path sends the release first: a focus loss, a failed `cliclick`, and SIGTERM, SIGINT, or SIGHUP. Only then does the command report the failure. It ignores SIGPIPE, so a reader that goes away does not end the hold. Only SIGKILL can leave the button down. If the release fails twice, it exits 1, and the message says that the button may be down.

### Front pid

Every guard reads the front pid in the same way. It runs `/usr/bin/lsappinfo front`, then `lsappinfo info <ASN>`, with a limit of 2 s for each. Any other result than one ASN, a first line that ends with `<ASN> (in front)`, and one `pid = N` field reads as unknown, and an unknown front pid refuses. So a change of focus between the two calls refuses too.

- **Why not the Accessibility API.** The system-wide `kAXFocusedApplicationAttribute` returns -25204 on this macOS with any app in front, and `AXIsProcessTrusted` is true. The cause is not known.
- **Why not NSWorkspace.** `frontmostApplication` can go stale in a process with no run loop (from general knowledge, unverified). In the live runs it agreed with `lsappinfo`.
- **Why it is fresh.** Each read is a new process, so it holds no old state. The answer comes from `launchservicesd`. Over four live runs, a sampler compared it with NSWorkspace and the top window at each of 12 changes of focus. It followed each one within one sample, at most 85 ms. Each sample reads `uidrive front` first, so most of that is the order of the sample. A guard on a new Chrome also cannot pass on a stale read, because that pid did not exist before.

### Key delivery

Since #73, each key goes to the named pid with `postToPid`, so it can land only in that process. The global tap `.cghidEventTap` has no target, and only the file panel of the setup route before #75 needed it. `scratch` sends no key since #75, so the keys of `uidrive` are for the scripts. `TestKeysGoByPid` in `test/gate/static_test.go` holds that `main.swift` posts by pid only.

**Shown by live runs (2026-11-07, Chrome 156.0.8078.80, beside the real Chrome, #73).** In run 2, each key by pid had its effect on a scratch Chrome with no flag:

| Key | Caller | Proof |
|---|---|---|
| Text, then `return` | `navigate-method` of G2, the typed route of `EXT-RELOAD` in G3 | The address bar showed `chrome://version`, and the window title became `About Version - Google Chrome`. |
| `cmd+l`, text, `return` | The same | With the focus in the page, the address bar showed `chrome://extensions`, and the title became `Extensions - Google Chrome`. |
| `cmd+t`, `cmd+1`, `cmd+9` | `oi5-wake` and `inv_front_tab` of G2 | The tab count went from 1 to 2, and the title followed each tab. |
| `cmd+n` | `oi5-wake` | A second window opened. |
| `escape` | `menu_close` and the fallbacks of `UC15-*` in G3 | The tab menu from `AXShowMenu` closed: 3 `Close` rows, then none. |
| `cmd+shift+w`, then `cmd+t` and `cmd+n` with no window | `oi5-wake` | All windows closed, then each key opened one window. |

Run 5 repeated each key with the final `uidrive`, with the same result. In run 3, `debugger-bar`, `navigate-method`, and `oi5-wake` of G2 passed with these tools, with `typed_tab=yes` and `typed_type=1`. `oi5-wake` gave `wake=onStartup`, so it sent no key. G3 sends a key only on a failure path, and its run 4 sent none. No run sent `escape` to the bubble of a group header.

A key is held for 30 ms, and `key` waits 20 ms before it exits. During the hold, SIGTERM, SIGINT, and SIGHUP wait until the up event is out, so only SIGKILL can leave a key down. In the old file dialog, a run with no hold, no wait, and a wait of 0.5 s after the typed path typed it, but Return left the go-to sheet open. A run with the hold, the wait, and a wait of 1 s passed. The runs do not show which of the three changes did it.

### Key focus

A key goes to the window with key focus. A non-activating panel of another process can hold that focus while the front pid stays the same, so the front guard passes. So before each key, `uidrive` also reads the on-screen window list, front to back. It refuses with exit 3 if a window of another pid is above the top window of the pid in layer 0, in any layer, as `click` does at its point. It passes the menu bar and its items (layer 24 or 25, in the top 60 points of a display), any window in the cursor layer, and a window above layer 0 that covers a display, such as the Dock on this macOS. With no window of the pid, as for `cmd+n`, only the layers above 0 count. It reads no other process. A click passes fewer windows: see [Click point](#click-point).

**Shown by live runs (2026-11-07, runs 1, 2, 5, and 6 of #73).** A test panel of a separate process, non-activating, in layer 3 or in layer 0:

- With the panel key, `lsappinfo` still named the scratch pid. `uidrive key` and `uidrive type` exited 3, and the panel got no key.
- The control: one key through the global tap, sent only while the front pid was the scratch pid and the panel said that it was key, reached the panel. A listen-only tap at the annotated session read the pid of the panel as the target of that key. So the danger is real, and the refusal is no accident.
- The check also refuses a panel with no key focus, because the window list does not show key focus.
- In run 5, a panel in layer 0 had key focus, and the check passed. The run read no rows at that moment. The key went to the scratch pid: the `x` showed in its address bar, and the panel got no key. Run 6 did the same with a read: the panel was above the scratch window, and the check refused. A panel under the scratch window, the gap below, is the likely cause of run 5 (unverified).
- No read that the runs tried shows key focus. `AXFocused` read 0 on every window of the scratch Chrome and of the panel, with key focus or without it. The system-wide `kAXFocusedApplication` and `kAXFocusedUIElement` gave -25204. With a secure field of the panel in key focus, `kCGSSessionSecureInputPID` named the scratch pid, not the panel.

Not covered: a window with key focus under the top window of the pid or off screen, and a change of focus in the moment after the check. A key by pid cannot land in another process, so this check is a second wall.

**It fails closed.** Any window of another app above layer 0 refuses a key, also with no key focus: a notification banner, a volume overlay, or the floating window of a menu bar app. Such a refusal names the pid, the window, and the layer, and a new run passes once the window is gone. `preflight` does not run this check, so it shows only at a key. These cases are from general knowledge, and no run saw one.

**After an activate (#106, #113).** The front pid and the window order change some time after `AXFrontmost` returns, so a key or click right after it could get exit 3. So `activate` waits. It reads the front pid and then the key-focus check every 0.1 s, at most 30 times, which is about 3 s plus the reads (a read of the front pid took about 10 ms on 2026-11-10). The limit is a count: each `lsappinfo` call has its limit of 2 s ([Front pid](#front-pid)), so 30 reads that hang would end after about 2 minutes, and each guard read would be that slow too. G3 ends any `uidrive` call after 45 s. These are the calls of the key path of `postGuarded`, in its order and with its refusal texts (`keyReadFault` in `main.swift`). That path does not call `keyReadFault`, because the guards stay as they were, so a change to one needs the same change to the other. A window list that cannot be read is a refusal, and the wait goes on. It returns 0 at the first read where both pass. At the limit it exits 3 with `uidrive: activate: <refusal>, after 30 reads in <ms> ms`, and an AX error exits 1 as before.

The wait sends no input and is no guard. The guards still run at each key, click, and drag, and a click has its own check at its point ([Click point](#click-point)), which the wait does not read. Each script has one helper for `activate`: `cc2_activate` in `m1_chrome.sh` for G1 and G2, and `ui_activate` in `m1_lifecycle.sh` for G3. It reads exit 3 as no failure, so the key, click, or drag that comes next goes and its guards decide. A press needs no guard. Each caller keeps its path for any other code: G1 and the `navigate-method` part of G2 fail the step with `uidrive activate exited with <n>`, a key of G2 keeps the code for its note, and G3 returns 1. No script sleeps between an `activate` and the next key or click (`TestActivateNoSleepRule`), and `activate-parse` holds the wait on given reads (`TestActivateParse`). `CC2_SETTLE` keeps its other uses, such as the time a host needs to link to a new daemon.

### Click point

`click`, `click-on`, and `drag` read the on-screen window list before the button goes down. At each point, the top window in layer 0 must be a window of the pid, and for `click-on` it must have the frame of the window of the match. Then no window of another pid above layer 0 may hold the point, apart from two kinds (`passesClick` in `main.swift`):

- The cursor: the window named `Cursor` of the owner named `Window Server`, in the layer `CGWindowLevelForKey(.cursorWindow)`, which is 2147483630 on this macOS. The window name needs Screen Recording. With no name, the window is not the cursor, and the click refuses. The two names were read live on 2026-11-09. That they stay the same in other macOS versions and languages is unverified, and a change makes the click refuse again.
- A window above layer 0 that covers each display at the point, such as the Dock on this macOS.

A click has no second wall, because `cliclick` clicks at a point of the screen and not in a pid. So it passes only these two kinds. Any other window in the cursor layer still refuses a click, such as `StatusIndicator` below or a window of an app in that layer. The menu bar and its items refuse, because a click at their point lands in them. A window that covers another display and reaches the point refuses, and so does a window that covers only the smaller of two displays at the point. The key check passes all of these, because a key goes by pid. `click-point-parse` applies this check to given rows, where a last word `cursor` on a window row stands for the two names, and `TestClickPointParse` holds the cases. With a match window, it also applies the frame check of `click-on` (`sameFrame` in `main.swift`). That check passes a difference of up to 1 point in each of `x`, `y`, `w`, and `h`. The code gives the reason: the Accessibility frame and the window list can differ by a fraction of a point on a scaled display. That is unverified. `TestClickPointParse` holds the cases of that check too (#114).

**The cursor (#110).** WindowServer (pid 176) has a window named `Cursor` in the cursor layer, 42 by 61 points on this computer, with the hot spot about 8,6 points inside it. It is in the on-screen list only at some times. Live facts of 2026-11-09, Chrome 156.0.8078.80:

- G2 runs 2 and 3 of #106 failed at INV-BIND with `focus guard: pid 176 has layer 2147483630 over 115.0,215.0`, at the try and at the retry after `activate`. The click-on of run 1 had left the mouse at that point, the center of Confirm, and each later prompt opened at the same point. All later items failed with `no_browser`, because no pairing came.
- A read of the list with no Chrome showed the `Cursor` window on screen at 659,462, with the mouse at 666.8,468.0.
- A probe moved the mouse to a click point in a scratch Chrome with `cliclick m:` and no click. The `Cursor` window was off screen at its old place, `CGCursorIsDrawnInFramebuffer` read 0, and the `click` of the old `uidrive` passed at that point. So a move alone does not put the window there.
- The log of WindowServer has `Cursor disabled: failed set_cursor_surface` (category `com.apple.coreanimation:Cursor`) at 09:05:26 local time, 0.15 s after `Pointer movement started` from the trackpad, at 09:07:31 during run 1 of #106, and at 09:24:15 and 09:24:27 after a change of Space. Each run of #106 that failed came after such a line. That this state puts the window on screen is by timing, and unverified. What ends it is not known.
- With the first form of the new check, which passed any window in the cursor layer, G2 ran three times in a row, and each run passed with 39 `PASS` and 0 `FAIL` lines. The review then narrowed the click to the window named `Cursor`. The only click of G2 is on Confirm at 115,215, and the watcher of these runs saw no window of the cursor layer there, so both forms decide the same in these runs. A watcher read the window list every 250 ms and sent no input. In all three runs it saw the `Cursor` window off screen, and `CGCursorIsDrawnInFramebuffer` read 0 before and after each run. Runs 2 and 3 started with the mouse at 115,215, where the click on Confirm of the run before had left it. The log of WindowServer has no `Pointer movement started` between runs 2 and 3, and one between runs 1 and 2. So these runs show that G2 still passes with the new check. They do not show a click with the `Cursor` window over the point: `TestClickPointParse` holds that case, with the point of the failure and the live sizes of the two windows.
- Two windows of pid 176 named `StatusIndicator`, in the cursor layer and 28 by 28 points, showed at the top right corner of the display during each window image, for 3 to 4 s. The recording indicator is the likely source (unverified). They have no `Cursor` name, so a click there refuses, also with no menu bar under them. The key check passes them, as before.

## The G3 script

`test/acceptance/m1_lifecycle.sh` runs the 15 live steps of gate G3 on a scratch Chrome, with no person. `make acceptance-lifecycle` runs it after `TestLifecycle`. The live part took 277 seconds with 15 steps on 2026-11-06.

To run some steps, build the tools with `make gate-tools`, then run the script with `--only`. The setup still runs. Such a run holds no display: [Display hold](#display-hold) has the form with a hold. T3 and UC13 share a probe, and so do UC15-TAB and UC15-GROUP, so naming one of a pair runs both.

```sh
GATE_BIN=test/gate/bin bash test/acceptance/m1_lifecycle.sh --only UC15-GROUP,PULLED-TAB
```

| Line | Meaning |
|---|---|
| `PREREQ <what>` | What the run needs. These lines come first. |
| `STEP <id>: <title>` | One step, in a dry run only. |
| `TEARDOWN <what>` | The last action, in a dry run only. |
| `PASS <id>: <evidence>` | The step passed. |
| `FAIL <id>: <evidence>` | The step failed. The run goes on. |
| `FAIL <id>: the screen locked` | The step failed with the screen locked. A `NOTE <id>: the step saw: <text>` follows, and no later step runs. See [The lock in a run](#the-lock-in-a-run). |
| `FAIL <id>: not run, the screen locked` | An earlier step found the lock. |
| `NOTE <id>: <text>` | A fact that is no verdict, such as a read that missed, or `gap missed`. |
| `SUMMARY pass=N fail=M seconds=S log=<path>` | The last line. The exit is 1 on any FAIL. |

The steps run in this order: `T3 UC13 UC14 CANCEL-ORDER CANCEL-CLOSE UC15-TAB UC15-GROUP UC17 UC20-STDIN UC20-SIGKILL PULLED-TAB EXT-RELOAD HOST-STOP PORT-CLOSE PROMPT-QUIT`. The lines go to stdout and to `$LBA_GATE_OUT/m1_lifecycle.log`. The script never writes `M1.md`.

Each step has one verdict line. If setup fails, it prints `FAIL setup` and `FAIL <id>: setup failed` for each step. If the preflight fails, there is no `LBA_GATE_OUT` yet, so the lines go only to stdout.

**A failed window step.** It saves `<id>-list.txt`, `<id>-windows.txt`, and `<id>.png` in `$LBA_GATE_OUT`, then it restores Chrome for the next step. Teardown is `scratch stop --pass`, so it first copies `audit.jsonl`, `pairing.json`, and `watch.log` to `$LBA_GATE_OUT`.

**Pids.** All `uidrive` calls go through one shell function, `ui`. It takes its pid only from the variable set by `scratch start`. It refuses an empty pid, a pid that differs from `scratch pid`, and a pid in `real-before`. A signal goes only to a `$!` of the script or to a host that `find_host` proved. Chrome stops only through the Quit item or `scratch stop`.

**A press or click with more than one match.** After exit 5, the script logs the rows and applies a rule. With no fit, it acts on nothing. `ui_press` is for Chrome's own window, and `ui_click` is for a button of a web page.

| Rule | Use | Meaning |
|---|---|---|
| `same:Cancel` | The debugger bar | Every row has this exact text, so take the first. Each window shows one bar. |
| `exact:Close` | Menu items | Exactly one row has this exact text. |
| `deepest` | `Reload` on the extensions page, then the second try of `Extensions` | The one row of greatest depth. |
| `shallowest` | The first try of `Extensions` in the menu bar | The one row of least depth. |
| `none` | The Quit item | It never picks. |

**A press is no proof.** The exit of a press on a Chrome menu proves nothing either way. On G3 of 7fa3a6c, `close_tab` pressed `Close` with exit 0, and the tab stayed. A diagnostic run of #67 showed why: on the last tab of a group, `Close` left the tab open, and after `Close` and then `Close Tab` in the menu bar, the sheet `Close Tab and Delete Group?` was open, with `Cancel` and `Delete Group`. The run does not show which of the two presses opened the sheet. It is probably `Close`. `AXShowMenu` prints `AXError -25204`, and the menu opens all the same. So each menu press has its own proof, and a static row of `TestLifecycle/script/effects/menu_proofs` holds this list:

| Function | Menu item | The proof |
|---|---|---|
| `quit_chrome` | `Quit` | The pid ended. |
| `close_tab` | `Close`, then `Close Tab` in the menu bar | The tab left the strip. The menu bar item goes only when a window title shows this tab, because it closes the tab in front. That window gets `AXRaise` first, because the read matches any window and `PULLED-TAB` has two. No live run has reached this `AXRaise`. |
| `close_group` | `Close group` in the bubble of the group header. It is an `AXButton`, and its title also shows the shortcut. | Both tabs left the strip, and the header is gone. Then `tab_list` is empty, and the next tab has a new group id. |
| `open_extensions` | `Extensions` in the menu bar | The page shows a second `Reload` row. |

A tool error does not count as a closed tab. Only exit 4 of `list` on a walk of more than 2 nodes does, and a walk that stopped at its node limit with no match exits 1, not 4. `menu_close` ends a menu that stayed open with `AXCancel`, which needs no key, and then with the Escape key.

**The tap.** Some facts exist only in the worker: `windowId`, `groupId`, the badge text, and the time of a detach. AX cannot read them, and no tool result shows a tab that left the set. So `tap_install` adds `test/gate/tap/gate_tap.js` to the scratch copy of the extension, as the first import of `dist/worker.js`. The tap only records: each read gives the caller the value or the rejection of Chrome. A post is one GET to the page server, with the fields in the path, and `server.log` keeps each path. The header of the file lists the kinds of row.

The copy also gets `host_permissions` for the page server, so a local request from the worker needs no prompt (general knowledge, unverified). `extension/` has neither the tap nor that key, and a test holds this. So G3 runs the product code plus a recorder, and a release has no seam. From #493 the product manifest has `content_security_policy` with `connect-src 'none'`, which stops the `fetch` of the tap (row K7 of gate step INV of M5). So `tap_install` also removes the key `content_security_policy` from the copy.

**The kinds of #242.** The tap has four more kinds, for the rows of the M2.2 table, and #462 adds `download_created`. Each line has `seq` and `ms`, the `Date.now()` of the worker in epoch milliseconds, before its own keys.

| Kind | Keys | When |
|---|---|---|
| `stored` | `area`, `key`, and `value` or `gone=1` | `chrome.storage.onChanged`, one line for each key. `value` is the JSON of the new value. A value over 1,500 characters is cut there, and the line then has `clipped=1`. A cut inside a surrogate pair drops the half character, so such a value has 1,499 characters. A key with no new value gives `gone=1`. |
| `created` | `tab`, `window` | `chrome.tabs.onCreated`. |
| `notify_create` | `id`, `title` | A `chrome.notifications.create` that Chrome resolved. `id` is the id that Chrome gave, else the id that the caller chose. `title` is the title of the options of that call. A call that Chrome rejects gives no line. |
| `notify_ids` | `n`, `ids` | The ids of `chrome.notifications.getAll`, as a JSON array, after each `create`, each `clear`, and each `onClosed`. If that read fails, the line has `n=failed` and no `ids`. |
| `download_created` | `id`, `state`, `start`, `url` | `chrome.downloads.onCreated` (#462). `start` is the `startTime` of the item, else `none`. A `url` longer than 1,500 characters (a `data:` url) is cut, and the line gets `clipped=1`, as a `stored` value. |

The id list of Chrome holds no title, so the tap wraps `create` for the title and reads the list for the ids. The `notify_create` line of a call comes before its `notify_ids` line. The two notify kinds come only when `chrome.notifications` exists in the worker, so only when the manifest of the copy has the `notifications` permission. With no such API the tap wraps nothing there and posts no `wrap_failed` line. `tap_test.go` holds these kinds. `download_created` comes only when `chrome.downloads` exists, and no test holds it (spec 10.1, rule 4).

**The tap copy of `gaterun`.** For a home with the tap, `gaterun` copies `extension/` with no `node_modules` to `$LBA_GATE_OUT/m22/ext-tap` and changes the copy, as `tap_install` does (`tapcopy.go`):

- It copies `gate_tap.js` to `dist/gate_tap.js`. The file has the line `const TAP = "http://127.0.0.1:8765/gate-tap/";`, and `gaterun` rewrites the port of that line in its copy to the port of its page server. It finds the line by its start, `const TAP = "`, and it fails unless the file has one such line.
- It puts `import "./gate_tap.js";` first in `dist/worker.js`.
- It adds `http://127.0.0.1:<port>/*` after the `host_permissions` that the manifest has. `tap_install` of G3 sets the list to that one host.
- It removes the key `content_security_policy` from the manifest of the copy (#493, plan AM35). The product manifest has `connect-src 'none'`, and with it the tap gave no line (row K7 of gate step INV of M5).

The copy gets no other permission, so the tap reports what the product can do. The copy has no `connect-src` limit, so a row with `tap: true` does not show what that key stops. The product manifest has `notifications` since #254, so the tap copy has it and can post the notify lines. J7 of #244 recorded such lines with the tap, on a test copy of the extension in a live scratch Chrome (spec 17.4, Investigation records).

**Rows that read the tap.**

- `CANCEL-ORDER` waits 0.5 s after the three calls, past the batch time of 100 ms, then closes. So it counts the one event of the Cancel. A close may be the call that the blocked set refuses once, so both closes go twice, and the last `tab_list` is the proof. The row has `event_step`, `closes`, and `left`. The hold of a tab-lost answer (PR 69) also keeps the three calls open for up to 1 s, so on this tip the row does not depend on the order of the close and the flush. The wait does not lean on that hold.
- `CANCEL-CLOSE` sends both closes as soon as Cancel returns. The row says which case ran. The order cannot be forced, so it comes from the tap: `detach_to_close_ms` is the time from the first detach to each `tabs.onRemoved`.

| `order=` | Meaning | What it must give |
|---|---|---|
| `close_first` | Both tabs went within 80 ms of the first detach, before the flush of 100 ms. | `events=0`, because `flush` sends nothing for a tab with no owner. |
| `flush_first` | Both tabs went after 150 ms, or the blocked set refused the close. | `events=1`. A refused tab stays listed until the second close. |
| `edge` | Any other time. | At most one event. A time near the flush says nothing about the order. |

- `PULLED-TAB` drops the tab at the center of the window. A drop at 82% of the width gave `"LBA state - Right view"` on G3 of 7fa3a6c, which looks like a split view. The proof of a tear-off has three parts: a new on-screen window in `uidrive windows`, a window title that shows the tab, and a `windowId` from the tap that differs from that of the other tab. A title with `right view` or `left view`, or a `splitViewId` on the tab, fails the step. The step closes the new window at the end, because the next steps act on the front window.
- `PULLED-TAB` writes the reads of the tab to `pulled-reads.txt`, and the row has the counts. A `wrap_failed` row from the tap fails the step, because `tabs_get=0` then says nothing. `tabs_get` counts reads by product code, and `samples` counts changes that the tap read itself every 100 ms while the tab moved. `window_minus1` and `group_minus1` count reads with -1. `adopt_case` counts product reads with window -1 and a known group: that is the row `a read with window -1 and a known group keeps the window of the group` in `extension/test/group.test.ts`. `minus1_adopt=seen` means that the group id changed, or that the window has more than one group, and it fails the step through `group_same=no`.
- `PULLED-TAB` also says `left_at=hold` or `left_at=drop`. That is evidence, not a verdict.
- `UC20-*` read the badge from the tap, because the action is unpinned by default and G3 of 7fa3a6c found no such element in the AX tree. The row has `badge=ON->none`. A wrong read fails the row. With no tap line, the row says `badge=not read`, and a `NOTE` says why.
- `UC15-GROUP` finds the group header with `--role AXTabGroup --contains lba-uc15`, and its press adds `--outer` (see [The group header on Chrome 158](#the-group-header-on-chrome-158)). The title starts with `" group agent"`, so a prefix match found nothing. A tab has the name too, and so has the button of the saved group in the bookmarks bar, which stays after the close. One close for each tab is no route for a whole group, because of the sheet above. `EXT-RELOAD` presses `Extensions` in the menu bar. If that item has two rows, it tries the upper row and then the lower row, and last it types the address. A typed route prints a `NOTE`.

**Chrome saves the agent group.** With Chrome 156 and a new profile, each agent group also shows as a saved group in the bookmarks bar, with a button such as `agent · lba-probe group - Closed`, and that button stays after the group closes. This is why the sheet above comes up. Seen on the scratch profile. Whether this is so on a signed-in profile is not known. Spec 17.1, Tabs and groups, item 9 has the live runs of #74: which close keeps the button, and why `tab_close` ungroups the last tab of a group first.

**What the runs of #67 show (2026-11-06, two full runs).** A drop at the center of the window made a new window, with no split view. In these drags no read had window -1: the 100 ms samples and each `tabs.get` read the old window and the group, then the new window and group -1. The tab left the group at the same read as it left the window. `adopt_case` was 0, so the row in `group.test.ts` has no live case yet. `CANCEL-CLOSE` had `order=close_first`, with 11 and 14 ms in one run and 9 and 13 ms in the other, and it gave no event. `CANCEL-ORDER` got its one event on step 5, and both closes were refused once by the blocked set. `UC13` passed in both runs. The daemon log of the second has `closed 17ms after a tab-lost answer`, so the hold of PR 69 decided that result. Two passes are weak proof, because the order depends on timing.

### The group header on Chrome 158

**Shown by G2 and a live check (2026-11-20, Chrome 158.0.8127.36, scratch profile, beside the real Chrome, #205).** Each tab-group header is an `AXTabGroup` with a second `AXTabGroup` inside it, with the same `AXTitle` and `AXDescription`, such as `" group agent · cc5-alpha - 2 Tabs, •  LBA state, •  LBA hidden - Expanded"`. The outer node was at depth 9 with `frame=321,52,144,41`, the height of a tab, and the inner node at depth 10 with `frame=337,62,112,20`, the chip. The tab strip is an `AXTabGroup` with no title at depth 8. So a press with `--role AXTabGroup --contains <client>` stopped with `uidrive: 2 matches, use --index` (exit 5). That stopped UC36, CC5, and CC7-group on G2, and it would stop `UC15-GROUP` of G3. In the live check, `AXShowMenu` on the outer node and on the inner node each exited 0 and opened the bubble with `Close group`, and Escape closed it. A right click at the centre of either node, the same point, opened it too. G3 on Chrome 156 saw `AXError -25204` from `AXShowMenu` on the one header node, with the bubble open all the same.

So the header press of `cc5_header` in `test/acceptance/m2/cc5.sh` (UC36, CC5, CC7-group, and the frame read of CC7-drag) and of `close_group` in `test/acceptance/m1_lifecycle.sh` adds `--outer`, which drops the inner copy and takes the outer node. The fallback right click goes to the centre of the row of that select. On Chrome 156 and 157 the header was one node, so `--outer` changes nothing there. Two groups with one name side by side still exit 5, and so would a strip whose own text named the client, because the header inside it is no copy of it. `TestTreeParse` holds the rule on a tree of each form, and the stubs of the chain scripts and of G3 answer a header press with no `--outer` with exit 5. Whether Chrome 158 shows two nodes on a signed-in profile is not known.

### The confirm of an agent tab on Chrome 158

**Shown by a live check (2026-11-21, Chrome 158.0.8127.36, scratch profile, beside the real Chrome, #206).** CC7 opened `m2/dialog.html` with `tab_open`, and the `act` click on Ask returned the confirm `LBA-CONFIRM-1`. A whole read of the window after the click, after the Stop, and after the Resume had no OK button (146, 135, and 146 nodes). `tab_open` opens the agent tab in the back (spec 17.1, Tool details, item 2): the tab read `role=AXRadioButton depth=9 AXTitle="LBA dialog - Part of group agent · cc7-resume"` with `AXValue="0"`, and the New Tab read `AXValue="1"`. The window image showed a small dot on the tab and no dialog. After `activate` and an `AXPress` of that tab (exit 0), the tab read `AXValue="1"`, the read had `role=AXButton depth=7 AXTitle="OK"`, and the image showed the confirm with Cancel and OK. The press of OK answered it: the page reported `ev=confirm&v=true`. So in this check, Chrome showed the confirm of a tab only while the tab was in front. G2 on 8ae148f and the runs of #203 and #205 failed CC7-resume with `no OK button after 40 s` for that reason.

So `cc7_answer` in `test/acceptance/m2/cc7.sh` brings the scratch Chrome to the front, presses the tab of the confirm (`AXRadioButton`, else `AXTab`), and lists the OK button until it shows (`cc5_until`, with a new press on each try). Only then does it press OK. With no OK, it saves the whole tree, the windows, and an image as `no-ok.ax`, `no-ok.windows`, and `no-ok.png` in `cc7/resume`, and the part fails. Not known: whether the confirm shows in the front tab of a window in the back, and whether a signed-in profile behaves the same.

**The Stop button of the worker (the same check).** On `chrome://serviceworker-internals`, the `Stop` of the extension (`role=AXButton depth=13 AXTitle="Stop"`, after the scope `chrome-extension://<id>/`) was the first Stop button of the tree, because the workers before it were stopped. `cc7_sw_index` printed an awk counter with no value, so `click-on --index` got an empty value, and uidrive exited 2 (`uidrive: --index needs a value`) on the runs of #203 and #205. It now prints `n + 0`, and the click on index 0 stopped the worker. The CC7 stub has the same order.

## `gaterun`

`gaterun` runs the gate table of M2.2 (#242), the rows of M3 (#350), the table of M4 (#399), and the table of M5 (#481). `test/README.md`, "`test/acceptance/m22/rows` and `gaterun`", has the form of a row, the steps, the checks, the lines of a run, and the evidence files. This part has what belongs to the harness: the targets, the check `gate binaries`, the gate archives and `lba-next`, the copy `ext-next`, the sandbox profiles, the verb `seed`, the home of a row with `profile_seed: false`, and the output files. `--only <id>[,<id>...]` (#399, AM26) runs only the named rows of one step. An issue that adds rows to `test/acceptance/m4/rows/` runs them with it live on a scratch Chrome before its pull request (plan D43), and G1 and G2 of M4 run all the rows (`test/README.md`, "The M4 table"). An issue that adds rows to `test/acceptance/m5/rows/` does the same, after `make gate-run-tools gate-archive` (`test/README.md`, "The M5 table").

```sh
make acceptance-m22                            # G1 of M2.2: gate-awake, gate-preflight, gate-run-tools, then the rows of step g1
make acceptance-m22-lifecycle                  # G2 of M2.2, after G1: gate-awake, gate-run-tools, then the rows of step g2
GATE_DRY_RUN=1 make acceptance-m22             # a dry preflight, then gaterun run --dry-run
GATE_DRY_RUN=1 make acceptance-m22-lifecycle   # gaterun run --dry-run
make acceptance-m3-rows                        # the rows of M3 with no model: as acceptance-m22, on test/acceptance/m3/rows, with --record M3-rows.md --evidence m3-rows
make acceptance-m3-a                           # G-A of M3 (#357): acceptance-m3-rows, then clientrun grid --test T8 and --test T9 in one recipe line
make acceptance-m3-b                           # G-B of M3 (#364): acceptance-m3-rows, then clientrun grid --test T23, HARD, T25, and RETRY in one recipe line
make acceptance-m4                             # G1 of M4 (#399): as acceptance-m22, on test/acceptance/m4/rows, with --record M4.md --evidence m4
make acceptance-m4-lifecycle                   # G2 of M4, after G1: as acceptance-m22-lifecycle, on the same folder, with the same two flags
GATE_DRY_RUN=1 make acceptance-m4              # a dry preflight, then gaterun run --dry-run
GATE_DRY_RUN=1 make acceptance-m4-lifecycle    # gaterun run --dry-run
make gate-archive                              # the gate archives of M5 and lba-next (#481): test/gate/archive.sh, with no gate-awake and no Chrome
make acceptance-m5                             # G1 of M5 (#481): as acceptance-m4, with gate-archive after gate-run-tools, on test/acceptance/m5/rows, with --record M5.md --evidence m5
make acceptance-m5-lifecycle                   # G2 of M5, after G1: as acceptance-m4-lifecycle, with gate-archive after gate-run-tools, on the same folder, with the same two flags
GATE_DRY_RUN=1 make acceptance-m5              # a dry preflight, gate-archive, then gaterun run --dry-run
GATE_DRY_RUN=1 make acceptance-m5-lifecycle    # gate-archive, then gaterun run --dry-run
make investigate-m5                            # INV of M5 (#482): gate-awake, gate-preflight, gate-run-tools, gate-archive, then test/investigate/m5/run.sh, the rows K1 to K14
```

```
gaterun run  --table <folder> --step g1|g2 [--bin <dir>] [--record <file name>] [--evidence <folder name>] [--only <id>[,<id>...]] [--dry-run]
gaterun seed --bin <dir> --port <n> [--lba <path>] [--pid <chrome pid>] [--profile <name>] [--site <url>]... [--dry-run]
```

The exit code is 0 for a pass, 1 for a failure, and 2 for bad usage. The runner keeps the guards of this harness. It starts and stops Chrome only through the `scratch` program, each `scratch start` has `--owner` with the pid of `gaterun`, and END runs `scratch stop --pass` for each home. One function calls `uidrive` (`run` in `ui.go`), with the pid that `scratch start` printed or the `--pid` of the verb `seed`. It refuses a pid of 0, a text that is no plain pid, and a pid that is in `real-before` of the home. The runner sends a signal only to a child that it started itself: a daemon, a page server, or the command of a `cmd` step at its time limit. The one exception is the `ui` step `host_term`: one TERM to the native host, the one child of the scratch Chrome pid of the row whose program is the `lba` of `--bin`, and no signal when no such child, or more than one, is there.

### The check `gate binaries`

`scratch preflight` runs before `gate-run-tools` in a make target, so it cannot see the tools of the run. So `gaterun` checks them itself, before it starts any program of `--bin`. In `gaterun run` the check comes after the table passed its checks, in a live run and in a dry run with `--bin`. A dry run with no `--bin` skips it. In `gaterun seed` it is the first step, also with `--dry-run`.

Each program that the run starts from `--bin` must come from the build of `gaterun`:

| Program | Checked when | What it compares |
|---|---|---|
| `lba` | `run`: a row of the step has a Chrome or a `call` step. `seed`: no `--lba` is given. | The build settings `vcs.revision` and `vcs.modified` of the file (`debug/buildinfo`) equal those of the running `gaterun`. |
| `scratch` | `run`: a row of the step has a Chrome. `seed`: no `--pid` is given. | The same. |
| `server` | `run`: a row of the step has a Chrome. `seed`: never. | The same. |
| `uidrive` | `run`: a row of the step has a Chrome. `seed`: always. | The file is not older than `test/gate/uidrive/main.swift`, by the file times. |
| `lba-next` | `run`: a client, a file, a step, or a cleanup step of a row of the step names `$bin/lba-next` (#481). `seed`: never. | The same as `lba`. |
| `release` | `run`: a row of the step names `/release/` or `/release-bad/` in one of those places, as in `$base/release/v0.5.1/lba-0.5.1-darwin-arm64.tar.gz` or in `$bin/release/v0.5.0/install.sh` (#481). `seed`: never. | `<bin>/release` is a folder. It holds archives and no Go program, so the check compares no build. |

The verb `seed` does not check a program that `--lba` names: the script built that one.

| Line | Meaning |
|---|---|
| `PASS gate binaries` | Each needed program passed. The run goes on. |
| `NOTE gate binaries: no build settings in gaterun` | The running `gaterun` has no `vcs.revision`. The check then only wants each program to be there, and it still compares the file times of `uidrive`. |
| `NOTE gate binaries: no build settings in <name>` | That program has no `vcs.revision`, or it is no Go program, such as a shell wrapper. It passes. |
| `FAIL gate binaries: <name> is not in <bin>, run make gate-run-tools` | No such file. |
| `FAIL gate binaries: <name> is stale, run make gate-run-tools` | A Go program has another revision or another `vcs.modified`, or `uidrive` is older than its source. |
| `FAIL gate binaries: lba-next is not in <bin>, run make gate-archive` | No such file (#481). |
| `FAIL gate binaries: lba-next is stale, run make gate-archive` | `lba-next` has another revision or another `vcs.modified` than `gaterun`. |
| `FAIL gate binaries: release is not in <bin>, run make gate-archive` | `<bin>/release` is missing, or it is no folder. |
| `FAIL gate binaries: <text>` | Another fault, such as a file that cannot be read. |

After a `FAIL` line the runner exits 1, and nothing has started.

**Limit.** Two builds from one changed tree both have `vcs.modified=true`, so a source change between them does not show. Build the tools of a gate run from a clean commit, with one `make gate-run-tools`, and for a run of the M5 table with one `make gate-run-tools gate-archive`.

### The gate archives and `lba-next`

`make gate-archive` (#481; plan AM2, AM5, and AM14) builds what the M5 rows install and start: one gate archive for each version, and the program `lba-next`. Its recipe is `test/gate/archive.sh "$(GATE_BIN)" "$(VERSION_VAR)" "$(GATE_NEXT_VERSION)" $(GATE_VERSIONS)`. It needs no `swiftc`, starts no Chrome, and writes only below `<bin>`. `make investigate-m5`, `make acceptance-m5`, and `make acceptance-m5-lifecycle` run it after `gate-run-tools`.

| Make variable | Value | Meaning |
|---|---|---|
| `GATE_VERSIONS` | `0.5.0 0.5.1` by default | The versions of the gate archives. |
| `GATE_NEXT_VERSION` | `0.6.0` by default | The release of `lba-next`. The constant `nextRelease` of `gaterun/tapcopy.go`, the version of the copy `ext-next`, must equal it. No check ties the two values. |
| `VERSION_VAR` | `github.com/cleotev/browser_agent/internal/version.Release` | The Go variable that `-ldflags -X` stamps with the version. |

```
test/gate/archive.sh <bin> <version variable> <next version> <version>...
```

**The archives.** For each `<version>` the script removes the folder `<bin>/release/v<version>/` and writes it again. It builds `./cmd/lba` with `-trimpath -tags lbatest` and the stamp, copies `LICENSE` and `NOTICE` beside it, and writes `lba-<version>-darwin-arm64.tar.gz` with the three files at its root, the archive form of S12 (spec 17.6). Then `shasum -a 256` in that folder writes `lba-<version>-darwin-arm64.tar.gz.sha256`, one line `<hash>  <name>`. These are no release: each `lba` has the tag `lbatest`, so it reads the scratch variables. The stamp is `internal/version.Release`, so `browser_status` of that `lba` gives the version of the archive name as `lba_version`. `<bin>/release` is the folder that `gaterun` gives the page server as `--assets` (`test/README.md`, "`test/server`", the asset routes). Then `sed` writes `<bin>/release/v<version>/install.sh` from the `install.sh` of the repository root, with the line `LBA_VERSION="<version>"` in the place of the line that starts with `LBA_VERSION=` (#489, plan AM14), and the script fails unless the copy has exactly one such line, the rule of `extension/scripts/set_version.mjs`. So `$base/release/v0.5.0/install.sh` installs the gate archive 0.5.0, and `$base/release/v0.5.1/install.sh` installs the archive 0.5.1.

**`lba-next`.** `<bin>/lba-next` is an `lbatest` build with the next protocol number and the release `<next version>`. The script reads the one line `const ProtocolVersion = <n>` of `internal/proto/envelope.go` with `sed`, writes a copy of the file with `<n>` plus 1 to `<bin>/next-overlay/`, builds with `go build -overlay`, so that the build reads the copy in the place of the file, and removes that folder. `build_tools` of `test/acceptance/m1_lifecycle.sh` does the same. So the script is a third reader of that line, after `test/acceptance/lifecycle_test.go` and `m1_lifecycle.sh`, the two that the comment at the constant names: a change of the form of the line breaks all three. A row runs `lba-next` as the registered host, with `["$bin/lba-next", "register"]`, and as the daemon of a client, with `program`.

The script checks each build for the tag (the file holds the name `LBA_TEST_CHROME_HOME`). It prints one line `archive.sh: <path>` for each archive, and `archive.sh: <bin>/lba-next (protocol <n>, release <next version>)` at the end.

| Exit code | Line on stderr, after `archive.sh: ` |
|---|---|
| 2 | `usage: archive.sh <bin> <version variable> <next version> <version>...`, with fewer than four arguments. |
| 2 | `<bin> must be an absolute path, got <bin>`. So a relative `GATE_BIN=<dir>` on the make line fails the target. |
| 2 | `the version <v> has a character that is no digit and no dot`. |
| 1 | `the path of the repository or of <bin> has a quote or a backslash`: the overlay file is JSON that `printf` writes. |
| 1 | `<file> has no tag lbatest`. |
| 1 | `no one line const ProtocolVersion = <n> in <file>`, or `the sed of ProtocolVersion changed no line of <file>`. |
| 1 | `<bin>/release/v<version>/install.sh has no one line LBA_VERSION="<version>"` (#489). |

A failed `go build`, `tar`, or `shasum` also ends the script, with the status of that command (`set -eu`).

### The copy `ext-next`

A row with `ext: "next"` (#481; plan AM14 and AM45) loads a third copy of the extension, `$LBA_GATE_OUT/m22/ext-next`, beside `ext` and `ext-tap`. The setup of its home copies `extension/` there as for each copy, and `installNext` in `gaterun/tapcopy.go` then changes three lines of the copy. The extension folder of the repository never changes, and the `key` of the manifest stays, so the copy has the same extension ID.

| File of the copy | The line | The change |
|---|---|---|
| `dist/proto.js` | `export const PROTOCOL_VERSION = <n>;` | `<n>` plus 1. |
| `manifest.json` | `"version": "<v>",` | The version `0.6.0`, the constant `nextRelease`. |
| `dist/native.js` | `protocol_version: PROTOCOL_VERSION,` | One new line after it, with the same indent: `gate_next: true,`. So the hello of the copy has one field that no build knows. |

Each edit must find its line one time. With no such line the setup of the home fails with `the copy ext-next: no line <text>`, and with more than one with `the copy ext-next: <n> lines <text>, want 1`, where `<text>` is the line of the table. So a build of the extension that moved one of the three lines fails the row before its first step, and no row runs on a copy that is not the skew build. With `lba-next`, the copy is one of the two skew builds of M5: each has the next protocol number and the release `0.6.0`. `ext-next` is no id of a row, as `ext` and `ext-tap` (`test/README.md`, "One row").

### The sandbox profiles

A row with `sandbox` (#493; plan AM14, AM16, and AM63; `test/README.md`, "One row") runs the `lba` processes of the row under `/usr/bin/sandbox-exec` with one profile file of `test/gate/sandbox/`. The value of the field is the file name with no `.sb`, and `gaterun/sandbox.go` has the code.

| File | What it does | Who uses it |
|---|---|---|
| `no-network.sb` | It ends a process at each network operation that is not on a Unix socket. It is the profile of row K6 of gate step INV of M5 (spec 17.6, **Investigation records**). | The rows `A14-sandbox` (#493) and `CC7-session` (#504), and row KS7 of gate step INV-G, which copies the file into the guest (#512). So the file keeps this path and names no path of a computer. |
| `no-local-state.sb` | It denies `file-read*` of each path that ends in `/Local State`, so the read of `Local State` by `lba` gets "Operation not permitted", the error of a client app with no Full Disk Access (#465; spec 17.6, **State B9 (D29)**). The scratch Chrome runs with no profile and reads its own file. | The row `A18-no-access` (#497), and the row of case (d) of chain claim CC6 (#503). |

`no-network.sb`:

```
(version 1)
(allow default)
(deny network* (with send-signal SIGKILL))
(allow network* (local unix-socket))
(allow network* (remote unix-socket))
```

`no-local-state.sb` (#497):

```
(version 1)
(allow default)
(deny file-read* (regex #"/Local State$"))
```

- The daemons. For each client of the row, also at a `do: start`, the runner starts `/usr/bin/sandbox-exec -f <repo>/test/gate/sandbox/<value>.sb <bin>/lba mcp <flags>` (`startDaemon` in `gaterun/mcp.go`). `sandbox-exec` replaces itself with the program, so the pid of the child is the pid of the `lba mcp`, and the process list shows no `sandbox-exec`.
- The host. At the setup of the home, after `lba register`, the runner writes `<root>/sandbox-host` with mode 0755: the line `#!/bin/sh`, and then `exec '/usr/bin/sandbox-exec' '-f' '<profile>' '<bin>/lba' "$@"`. Then it writes the registration file again with `install.Register`, with the path of the wrapper as `path`. Chrome starts the wrapper with the origin as its one argument, and `lba` gets it. So each host of the home runs under the profile, also the host of the pairing and of the seed. After the two `exec` steps the host is the `lba` of `--bin`, so the `ui` step `host_term` still finds it.
- What has no profile. The ready loop, the pairing, and the seed of the runner start the plain `<bin>/lba mcp`, because `browser_launch` of the pairing runs a Chrome process. A `cmd` step has no profile: a control such as the one of `A14-sandbox` names `sandbox-exec` itself.
- `browser_launch`. A Chrome that a daemon under a profile starts gets the profile too. So with `no-network` the validation refuses a `browser_launch` call. With `no-local-state` it allows the call (#497): on a home with no pairing record, a call with no `profile` reads `Local State` before it starts Chrome, and the refused read ends it with the `launch_failed` of S20 (spec 17.6), so no Chrome starts. A call with a `profile`, or on a home whose record names a profile, goes on to the start of Chrome, and that Chrome would run under the profile (`chooseTarget` and `wantedTarget`, `internal/daemon/tool_launch.go`).
- The end. `scratch stop --pass` removes the root of the home, and the wrapper with it.
- A profile file that is absent is a table error (`test/README.md`, "The table"). The field has no test of its own (spec 10.1, rule 4): the row `A14-sandbox` is its check.

### The verb `seed`

`gaterun seed` runs the seed step of a `gaterun run` on a home that a script prepared, so that the M1 and M2.1 gate scripts can answer the site prompt for their hosts (#264 adds those calls). The client `gate-seed` calls `tab_open` for each target. When the control "Always allow" shows, the verb waits 600 ms and clicks it with `click-on`. The wait for the reply or the control is at most 60 s, and so is the wait for the reply after the click. The `tab_open` must return a success, and then a `tab_close` of the new tab must too. The targets are `http://<host>:<port>/m2/empty.html` for `127.0.0.1`, `localhost`, and `[::1]`, and then each `--site`.

| Flag | Meaning |
|---|---|
| `--bin <dir>` | Required. The folder of the gate tools. |
| `--port <n>` | Required, 1 to 65535. The port of the test server that the script started. The verb starts no server. |
| `--lba <path>` | The `lba` program that the verb starts as `lba mcp`. The default is `<bin>/lba`. A script that built and registered its own `lba` passes it, so that the daemon of the seed and the registered host come from one build. The program must have the tag `lbatest`. |
| `--pid <chrome pid>` | The pid of a scratch Chrome that already runs. The verb then uses that Chrome, calls `uidrive` only with that pid, and starts and stops no Chrome. With no `--pid` it starts its own scratch Chrome with `scratch start --profile <profile> --owner <pid of gaterun>`, and it stops that Chrome with `scratch stop` at its end, also after a failure. |
| `--profile <name>` | The profile directory of the Chrome that the verb starts. The default is `Default`. With `--pid` it has no effect. |
| `--site <url>` | One more site, an `http` or `https` URL. It can repeat. The seed opens the URL with `tab_open` and answers in the same way. |
| `--dry-run` | It prints `SEED <label> dry run` for each target and starts nothing. |

The verb needs `LBA_TEST_CHROME_HOME` and `LBA_TEST_ROOT` of a prepared home, and it does not pair: the script did. Before the seed it waits for the host link with the ready loop of a run. With `LBA_GATE_OUT` set to an absolute path, it writes `gaterun-seed.log` (each `uidrive` call) and `gaterun-seed.err` (the stderr of its daemons) there.

| Line | Meaning |
|---|---|
| `PASS gate binaries` | The check above, with its `NOTE` and `FAIL` lines. |
| `NOTE seed: uses Chrome <pid>` | With `--pid`. |
| `NOTE seed: started scratch Chrome <pid>` | With no `--pid`, after `scratch start`. |
| `SEED <label> answered` | The prompt showed, and the verb answered "Always allow". `<label>` is `<host>:<port>` for a loopback host, and the host of the URL for a `--site`. |
| `SEED <label> no prompt` | The `tab_open` returned with no prompt: the site already has a saved answer, as at a second seed of a home. Since #252 the first seed of a home gives `answered` for each target, because each target is a site with no saved answer. **Shown by a live run (2026-11-26, Chrome 158.0.8127.37, the tart VM, #352):** in the session of `clientrun run --cell baseline --task t9-variant`, the verb printed `SEED 127.0.0.1:<port> answered`, `SEED localhost:<port> answered`, and `SEED [::1]:<port> answered` (TBD-4 of the M3 plan). |
| `NOTE seed: stopped scratch Chrome <pid>` | With no `--pid`, after `scratch stop`. |
| `FAIL seed: <reason>` | One line, and exit 1. With no prepared home the reason is `run eval "$(scratch prepare)" first`. |

In a `gaterun run`, the `SEED` lines have the same form. A line of another home than the main one ends with ` [home <key>]`, and a line of the main home for another profile than `Default` ends with ` [profile <name>]`.

### The home of a row with `profile_seed: false`

A row with `own_home: true` and `profile_seed: false` (`T18-noseed` in `test/acceptance/m22/rows/m22.json`) needs its start to be the first normal start of its home. On Chrome 158 only that start shows the bar of the session restore, which holds the debugger bar back (see [The bar study](#the-bar-study), and spec 12.1, items 3 and 6). Up to #329 the runner gave each new home one start of its own for the pairing and the seed (`firstRun` in `homes.go`), so the start of such a row was the second normal start of its home, and its checks `lacks` "started debugging this browser" could fail on a correct extension (the review of #328).

So the runner does for such a row what the step `CC4-noseed` of `test/acceptance/m2/cc4.sh` does (#329):

1. The setup of the home is `scratch prepare`, the copy of the extension, `scratch setup --no-seed`, `lba register`, and the pin. It starts no Chrome, and the home has no pairing yet (`firstRuns` in `homes.go`).
2. The first start of the row (`rowRun.chromeStart` in `row.go`) is `scratch start`, the ready loop with no `--profile`, because the home has no record yet, and the pairing: `browser_launch` of the client `gate-pair` and a click on Confirm.
3. In that same start the seed step runs only when the row names a host of the page server: `$base`, `$local`, or `$port`. `T18-noseed` names only `$fresh`, `$fresh_local`, and `$fresh_port`, so it gets no seed and prints no `SEED` line.
4. Then come the ready loop with `--profile`, and only after it the marks of the two logs, the second server, the files, and the clients. So the lines of the pairing and of the seed are outside the scope of the row, as for each new home. A later `chrome_start` in the row does not pair again.
5. A tap home (`tap: true`, as `T18-noseed`) gets the tap copy `m22/ext-tap` in its `scratch setup --no-seed`, as each tap home does. So the first start of the row loads the tap, with no other start. The tap posts its `start` line once, when the worker loads. On such a home that line comes in item 2, before the pairing and before the marks of item 4 (#337).
   - Each read of the tap (`rowRun.tapOf` in `row.go`; `test/README.md` lists the checks and steps that need `tap: true`) fails with `the tap did not report` when the server log has no `start` line after the tap mark of the row (`marks.tap` in `logs.go`). That mark is the server mark, except on such a home. There it stays at the mark before the first start of the row.
   - A read still gets only the tap lines after the server mark. So the badge lines of the bind prompt of the pairing are not among them, and neither is the badge line `none` of the worker start, which a row on another home gets.
   - The tap posts a badge line only when the text changes, and a stored line only when a value changes. So on such a home a check `badge` finds no badge line until the row changes the badge, and a check `stored` finds no line for a key that only the start or the pairing wrote. `T18-noseed` checks the badge only after a prompt of the row or Stop agent changed it.
   - The `server.log` of the row folder starts at the server mark too. The `start` line of its tap is only in `$LBA_GATE_OUT/server.log`, before the lines of the row.

Each other row keeps the first run: for each profile of a new home, `scratch start`, the pairing, the seed, and `scratch stop`, and then the row starts its own Chrome. The dry run prints the acts of a row with `profile_seed: false` in a `HOME` line after its `CHROME` line, and no `HOME` line for another row:

```
HOME own:T18-noseed: setup --no-seed, then the row: start, pair
```

Such a row that names a host of the page server gets `then the row: start, pair, seed`. The test `TestOwnHomeChromeStarts` holds the order (see [Tests](#tests)).

**A bare row (#481).** A row with `profile_seed: false` that also has `registered: false`, `ext: "next"`, or `link: false` has a bare home (`ChromeSpec.bare` in `gaterun/table.go`): the runner never pairs it and never seeds it. With the first two options no call can pass at the first start, and with `link: false` the row wants daemons with no pairing record (plan AM63). The items 2 and 3 above do not run for such a row:

| Option | The setup of the home | The first start of the row | A later `chrome_start` with no `link` key | The text after `HOME own:<row id>: ` |
|---|---|---|---|---|
| `registered: false` | Item 1 with no `lba register` | `scratch start` and the wait for a window | `scratch start`, then the ready loop with no `--profile` | `setup --no-seed, no register, then the row: start` |
| `ext: "next"` | Item 1 with the copy `m22/ext-next` | `scratch start` and the wait for a window | The same as the first start | `setup --no-seed, ext-next, then the row: start` |
| `link: false` | Item 1 | `scratch start` and the wait for a window | The same as the first start | `setup --no-seed, then the row: start (no link, no pairing)` |

**The wait for a window (#481, 2026-12-07).** A start with no ready loop, on a bare home or with `link: false` on another home, returns from `scratch start` when the process is there. A `ui` step that comes at once then finds no AX application for the pid, and its press does nothing: the first live run of `M5-RUNNER-4` failed at its `chrome_quit` step, because the pid did not end in 15 s after the press. So such a start waits until the tree of the scratch Chrome has a window (`waitWindow` in `gaterun/ui.go`), at most 40 s, and else fails with `the scratch Chrome has no window 40s after its start: <reason>`. A start with the ready loop needs no such wait.

`registered: false` and `ext: "next"` go together, with the line `setup --no-seed, no register, ext-next, then the row: start`. After the first start come the marks of the two logs, the second server, the files, and the clients, as in item 4, so a `files` entry with the path `$registration` is written after the first start. A `chrome_start` step with `link: true` has the ready loop on each bare home. That loop names no profile, as the first loop of item 2, because the daemons of the home have no pairing record, and in a row with `ext: "next"` it cannot pass. No later start pairs the home, so a `browser_status` there has `paired: false`. A row with `link: false` on a shared home, or on an own home with the seed, is not bare: its home has the first run of each other row, and only the starts of the row leave the ready loop out. `TestOwnHomeChromeStarts` holds no order of a bare row. The rows `M5-RUNNER-3` (`ext: "next"`) and `M5-RUNNER-4` (`registered: false`) of `test/acceptance/m5/rows/runner.json` run one.

**The G2 run of 2026-11-24** (local time, 2026-11-25 UTC, on `project/12` at 298bd84) is the first live run of this order. It held items 1 to 4: `m22/gaterun.log` has `scratch setup --ext .../m22/ext-tap --no-seed`, one `scratch start`, the click on Confirm, one `scratch stop`, and `scratch stop --pass` for the home of `T18-noseed`. Steps 1 to 8 passed, and the screen tree at the failure (`m22/T18-noseed/fail.ax`) has no debugger bar. Step 9, the first read of the tap (`badge` `?`), failed with `the tap did not report`. The tap had run: `$LBA_GATE_OUT/server.log` has the lines of that tap from `start` with `seq=1` on, the badge `?` and `none` of the bind prompt, and the badge `?` of the site prompt of the row (`seq=43`), and the row's `server.log` starts at `seq=36`. Up to #337 a read of the tap looked for the `start` line only after the server mark, which the runner sets again after the pairing, so each read of the tap in `T18-noseed` failed. Item 5 is the fix.

**Shown by the run of record (2026-11-25, on `project/12` at 3c24a48, `make acceptance-m22-lifecycle`, exit 0):** the re-run of `T18-noseed` with item 5. The row passed, so step 9 and each later read of the tap (the three `badge` `STOP` checks) passed. `m22/gaterun.log` has `scratch setup --ext .../m22/ext-tap --no-seed`, one `scratch start`, the click on Confirm, one `scratch stop`, and `scratch stop --pass` for that home (the row has no `chrome_start`), and stdout has no `SEED` line with ` [home own:T18-noseed]`. In each read of the row (`step-04.ax` to `step-51.ax` in `m22/T18-noseed/`), both browser windows had the bar of the session restore and no debugger bar, so the two checks `lacks` "started debugging this browser" (`step-16.ax`, `step-23.ax`) passed. The prompt window, which the scope `chrome` of those checks leaves out, had the debugger bar and Cancel in each read after the first attach. Spec 12.1, item 6, has the record. Not as expected: `$LBA_GATE_OUT/server.log` has two tap `start` lines with `seq=1`, 0.6 s apart (09:58:58Z), after the one `scratch start` of that home and before the first line of `m22/T18-noseed/server.log` (09:59:22Z), where one line was expected. Why there are two is not known. If a later run shows the debugger bar in a browser window while the order above held, that is a finding about Chrome, not about the runner: see "If it comes back" in [The bar study](#the-bar-study).

### The output files

A `gaterun run` with a Chrome row writes to `LBA_GATE_OUT`, which its `scratch prepare` sets or keeps. It must be outside the repository. A run with no Chrome row uses `LBA_GATE_OUT` when it is set, and else a new temporary folder.

`--record` and `--evidence` of `gaterun run` set the names `M2.2.md` and `m22` in this table. `make acceptance-m3-rows` gives `M3-rows.md` and `m3-rows`, `make acceptance-m4` and `make acceptance-m4-lifecycle` give `M4.md` and `m4`, and `make acceptance-m5` and `make acceptance-m5-lifecycle` give `M5.md` and `m5` (#481).

| Path | What it is |
|---|---|
| `$LBA_GATE_OUT/M2.2.md` | One line for each row, and one line `END`: `\| Date \| Chrome \| ID \| Result \| Evidence \|`. The file is in append mode, so a second run adds lines. The Chrome version comes from the app bundle, so Chrome does not run for it. |
| `$LBA_GATE_OUT/m22/<row id>/` | The evidence of one row: each reply, the `initialize` results, the audit lines and the server-log lines of the row, the AX reads, the images, and `row.txt`. The runner empties the folder when the row starts. |
| `$LBA_GATE_OUT/m22/images.md` | The input of gate step IMG. Each `image` check adds one line `\| Step \| Row \| Image \| File \| Question \|`, with the path of the image file and the `question` of the check, and with no result of the row. A new run of a step first removes the lines of that step. |
| `$LBA_GATE_OUT/m22/gaterun.log` | Each `scratch` call and each `uidrive` call of the run, each `NOTE` line of a row, and the line of each `host_term`. |
| `$LBA_GATE_OUT/m22/ext`, `ext-tap`, `ext-next` | The copies of the extension that the homes load. `ext-next` is there only after a row with `ext: "next"` (#481, [The copy `ext-next`](#the-copy-ext-next)). |
| `$LBA_GATE_OUT/m22/audit-<step>-<home>.jsonl` | The audit log of a home, copied before its `scratch stop --pass`. |
| `$LBA_GATE_OUT/server.log` | The log of the page server, and of the second server of a row with a `$fresh` host. |

`test/README.md` lists each file of a row folder.

### The output files of `clientrun`

A `clientrun run` or `grid` writes to `LBA_GATE_OUT`, which its `scratch prepare` sets or keeps (`--out`). It must be outside the repository. A call with the cells of `chrome: false` takes `LBA_GATE_OUT` and `LBA_TEST_ROOT` of the environment.

| Path | What it is |
|---|---|
| `$LBA_GATE_OUT/m3/<run_id>/` | One run: `record.json`, `client.log`, `endpoint.log`, `server.log`, `audit.jsonl`, `tools.json` (a task with `needs`), `answers.jsonl` (the answers and the prompts of a run with Chrome), `lba-out.jsonl`, `window.ax`, `stop.log`, the files of the template, `home/` (the client home), and `work/` (the working directory). The folder of the actor of a pair run of T25 also has `groups.jsonl`, `audit-pair.jsonl`, `downloads.txt`, and `t25-verdict.json` (#360). |
| `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json` | The list file of one grid, and the source of each gate step. |
| `$LBA_GATE_OUT/m3/session.json` | The state of the live session, for the signal handler and `clientrun clean`. |
| `$LBA_GATE_OUT/m3/setup-audit.jsonl` | The audit lines of the session steps: the ready loops, the pairing, the seed, and each restart of Chrome. |
| `$LBA_GATE_OUT/m3/server.log`, `server.err` | The log of the test server of the session, and its stderr. |
| `$LBA_GATE_OUT/m3/clientrun.log` | Each `scratch`, `probe`, `uidrive`, and `gaterun seed` call of the session. |
| `$LBA_GATE_OUT/m3/ext` | The copy of the extension that the home loads. |
| `$LBA_GATE_OUT/gaterun-seed.log`, `gaterun-seed.err` | The files of `gaterun seed`. |

## A tagged `lba`

The gates prove a `lbatest` build (spec 17.1, "Gate runs", item 5). `make build` has no tag, so build it apart:

```sh
CGO_ENABLED=0 go build -tags lbatest -o "$LBA_GATE_OUT/lba" ./cmd/lba
```

`eval "$(scratch prepare)"` already points `LBA_TEST_ROOT` and `LBA_TEST_CHROME_HOME` at the scratch folders, and a child of that shell gets both. To set them by hand, use the values that `prepare` printed.

- With both set, `lba` runs the real Chrome path. `LocalStatePath` and the registration folder move under the scratch home.
- With only `LBA_TEST_ROOT` set, `lba` looks for a fake Chrome at `<root>/bin/chrome`.
- `paths.ChromeEnv` gives `CFFIXED_USER_HOME` (with a scratch home) and `LBA_TEST_ROOT` (when it is set, also for a fake Chrome) to the Chrome that `browser_launch` starts (`internal/launch/start.go`). That Chrome gets no other test variable of the shell, because `browser_launch` passes a fixed set of variables (spec 17.1, Chrome environment). The native host of that Chrome reads `LBA_TEST_ROOT` from it.
- A build with no tag ignores both variables.

**The rule of AM2 in the runner (#481).** A release build takes the home folder from the user record and not from `$HOME`, so no gate row on the host runs one: the release build runs `install.sh`, `lba register`, and `lba uninstall` only in the tart guest (`test/acceptance/M5.md`, "Notes for the gate runs"). A host row runs only an `lbatest` build, under the scratch variables: `<bin>/lba`, `<bin>/lba-next`, and the `lba` of a gate archive. So `gaterun` runs the tag check on each `lba` that a row starts (`needTag` in `gaterun/engine.go`: the file must hold the name `LBA_TEST_CHROME_HOME`):

- `<bin>/lba`, before the first home of a run with a Chrome row or with a `call` step. A file with no tag gives `FAIL prereq: <bin>/lba has no tag lbatest`.
- The `program` of a client, each time the client starts (`rowRun.gateProgram` in `gaterun/row.go`). The clean path must lie below the folder of `--bin`, the root, or the home of the row, else the fault is `the program <path> is outside the gate folders`. Then the file must have the tag, else `<path> has no tag lbatest`. A refused program starts no daemon.
- A `cmd` step whose `argv[0]` has the base name `lba` or `lba-next`: the same two checks, before the command. A refused program does not run.

A file that cannot be read fails the same check with `cannot read <path>: <reason>`. The table has the other part of the rule (`test/README.md`, "`env` of a `cmd` step"): an `LBA_TEST_ROOT` or an `LBA_TEST_CHROME_HOME` of `env` stays below `$root`, and a `cmd` step that runs `install.sh` gives the script a `HOME` that is `$home` or lies below `$home` or `$root`, else the table error is `install.sh needs a HOME below $root or $home`, and it gives `/usr/bin/env` no option, which could take that `HOME` or a scratch variable away. The limit of the two checks of a `cmd` step: they read only `argv[0]`, so an `lba` that `/usr/bin/env`, a shell, or `expect` starts gets no check. `make gate-archive` checks the tag of each build that it makes.

## Tests

```sh
go test -tags lbatest ./test/gate/...
go test -race -tags lbatest ./test/gate/...
```

The tests need no real Chrome, no grant, and no unlocked screen. `TestMain` points `LBA_GATE_CHROME` at a path with no file, so a test that forgets its fake fails. It also points `LBA_GATE_PREFS_HOME` at a path with no file, so no test takes the time of a real preferences file. The `uidrive` tests run usage errors, `guard 1`, `front`, `front-parse`, `key-focus-parse`, `click-point-parse`, and `activate-parse`. They never run `key`, `type`, `click`, `click-on`, `drag`, `press`, or `activate`. A usage test of `drag` or `click-on` goes through `usage-check`.

`FAKECHROME_MODE` sets what the fake Chrome does, and `test/gate/scratch/cmd/fakechrome/main.go` lists the modes in its header. The mode `handoff` is for `second`, and for a check by hand of the hand-off rule of `start` (#472). It prints `Opening in existing browser session.` and exits 7, before it touches the lock. That line and code are a stand-in: what a real Chrome does is what the item `oi4-second-process` of G2 records. With exit 7, only the line marks the hand-off. In `exit-early` the fake exits 1 with no output and no lock, so `TestStartChildExitsEarly` runs the second start of `start`.

`test/gate/gaterun` has two tests. `TestWrongResultFailsTheRun` runs the live engine on rows with no Chrome, with `test/fakeserver` as the server (`test/README.md`, "The test"). It is the one test of spec 10.1, rule 4. Its `ax` cases (#559) call `axVerdict` of `checks.go` directly and have no row (`test/README.md`, "The test"). `TestOwnHomeChromeStarts` (`homes_test.go`, #329) runs the setup of an own home and the start of its row with a recorder in the place of the acts on Chrome (`chromeActs` in `homes.go`), and it starts nothing. It holds the order of [The home of a row with `profile_seed: false`](#the-home-of-a-row-with-profile_seed-false): with `profile_seed: false` no start before the row, the pairing in the first start of the row, and the marks of the row after the pairing; with the seed, the first run before the row. Its row has the tap, and its recorder writes the tap lines of a tap copy to the server log: the `start` line in each start, and the badge lines of the bind prompt in the pairing (#337). So it also holds item 5: the read of the tap in the row passes on both homes, it gets no line of the pairing, and the badge check of the row passes; with a silent tap, and a `start` line of an earlier row before the marks, the read fails with `the tap did not report`. It is outside rule 4, and its reason (rule 7) is that the fault shows only as a false `FAIL` of `T18-noseed` in a live G2, and a dry run starts no Chrome: its `HOME` line is a text of `homeActs` in `dryrun.go`, not the acts of the live code. #481 adds no test (spec 10.1, rule 4): the two dry runs of `test/acceptance/m5/rows` and its four runner rows find the faults of the new fields, and both tests pass with no change of test code, because a row with none of the new options has the starts of before.

`TestWorkerStartRules` needs `node`, and it skips with none, as `test/gate/tap/tap_test.go` does. The fake modes `late-api`, `no-api`, and `api-close` are for the wait of `debug`.

**A short wait can end before the fake runs.** The fake logs its `start` line only when its `main` runs. Measured on 2026-11-08 (#96), on one macOS computer: the first exec of a new binary took 100 to 200 ms to that line, and a later exec of the same file took 4 to 11 ms. `TestMain` builds a new fake for each run, so the first test that runs it would pay that first exec, in parallel or not, and with `-run` or `-shuffle` that can be a test with a 100 to 300 ms lock wait. If the harness wait ends first, its SIGTERM stops the fake before it logs. So `gatetest.Run` runs the new fake once in `exit-early`, with no log, before the tests. With no such run, `-run '^TestSetupNoLockStopsChild$'` (a 100 ms wait) failed 9 of 10 runs with `pids = []` at a load average of 1.3, and with it, 10 of 10 passed. A test with a short wait also reads the pid from the verb, as `TestStartNoLockStopsChildExitsNonZero` reads it from the error of `start`, and not from the log alone.

**The last probe of a wait has one poll step (#179).** `waitValue` gives each probe the time that is left, but at least one poll step, and the probe at the limit has no time left. So in a test the poll step is the time that the fake has to answer the last probe. Measured on 2026-11-17, on one macOS computer with a second `make test` running (load average 13 to 58): with `Ready` 100 ms and `Poll` 10 ms, `TestDebugNoAPI` failed 3, 1, and 12 of 20 runs (the last with 24 CPU spinners added), with `last answer: scratch: no reply to Runtime.evaluate after 10ms`, or after the 22 to 44 ms that was left. The test now sets `Ready` and `Poll` to 1 s, so each probe and each call of the search has 1 s. A fake that answers in that time gives two probes, one at the start and one at the limit. On the same loads, 40 of 40 runs passed. The production values do not change: the error of a late last probe in a real run is its answer, as "The wait of `debug`" in [`scratch`](#scratch) says.
