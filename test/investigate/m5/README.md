# M5 investigation kit

The kit of gate step INV of M5 (#482; plan D25 and section 10.3, spec 17.6). It runs the rows K1 to K14 on scratch Chromes beside the real Chrome, with no model and no person. No research lens of M5 started Chrome, set a quarantine attribute, or ran a hostile peer, so each default of a row comes from a code read, from Chromium source, or from one measure on macOS 27.0.1. Each row tests one default and writes one record.

Each row below has one section and one `Record:` line. `run.sh` has the list of rows and one function for each row. The code is the source of truth. If this file and the code differ, fix this file.

## Run

```sh
make investigate-m5                       # the only way to a real run: the display hold, the preflight, the tools, the gate archives, then run.sh
GATE_DRY_RUN=1 make investigate-m5        # a dry preflight, then run.sh --dry-run: no Chrome
INV5_ONLY="K4 K8" make investigate-m5     # a rerun of some rows
```

`run.sh --dry-run` prints the prerequisites and one `STEP` line for each row. It checks this file (one section and one record line for each row, the form of each record line, and one function for each row) and the files of the kit, runs `bash -n` on each script and `node --check` on the boot file, and touches no tool. Any other argument gives the usage on stderr and exit 2.

A real run needs `M1_BIN` with `scratch`, `uidrive`, `lba` with the tag `lbatest`, `probe`, `server`, and the gate archives `release/v0.5.0` and `release/v0.5.1` of `make gate-archive`. The kit refuses an `lba` with no tag, also the `lba` of each archive: a build with no tag ignores the scratch variables and would reach the real Chrome. No row uses `lba-next`. Each row runs `lba` only with `LBA_TEST_ROOT` and `LBA_TEST_CHROME_HOME` of a prepared scratch home (plan AM2).

| Variable | Meaning |
|---|---|
| `M1_BIN` | The folder of the gate tools, as in `test/acceptance/m1_chrome.sh`. |
| `INV5_ONLY` | The ids of the rows to run, split by spaces. Each other row gets a failed row that says it did not run. Empty runs all. |
| `INV5_GUEST` | The name of the tart guest of K5 and K14, by default `tahoe-base`. Only a run on a computer that is no guest reads it. |
| `INV5_GUEST_REPO` | The path of the repository inside that guest, by default `/Volumes/My Shared Files/<account>/browser_agent`, where `<account>` is the account that runs the kit (`id -un`). K5 through `tart exec` reads it. The clone of K14 does not: `run.sh` gives the clone the folder above this repository as the share `lba-repo`, so the repository is the folder of its own name in that share. |
| `INV5_K14_CLONE` | `1` says that this computer is a clone of the guest image that goes after the run, so K14 runs each of its parts in place. |

## The files

| File | Use |
|---|---|
| `run.sh` | The section `inv5` of the frame in `test/acceptance/m1_chrome.sh`: the list of rows, the checks of the dry run, the record, and one function `inv5_k<n>` for each row. |
| `k5_guest.sh` | Row K5. It exits 1 with one line when `hw.model` does not start with `VirtualMac`, so it never runs on the host. |
| `k14_guest.sh` | Row K14. It exits 1 with one line and no change on a computer that is no guest. |
| `inv5_boot.js` | The boot file of K7: one `fetch` at each start of the worker of a test copy. |
| `k9_host.sh` | The fake host of K9, part c: native messaging with no `lba`. |
| `k13_host.sh` | The host wrapper of K13: it writes its arguments and runs `lba`. |
| `records-m5.md` | The copy of the records of each run of record, with `~` in the place of the home folder: the run of 2026-12-07 in the guest, the run of 2026-12-09 from the host, and the K5 row of the rerun of 2026-12-10. |

## The homes of a run

The frame makes one scratch home and root (`scratch prepare`), and this home gets no Chrome. Its list of the real Chrome pids is of the start of the run, so `scratch stop --pass` of END compares the start with the end. Each row makes its own homes beside it with `scratch prepare --home <base>/home-<name> --root <base>/root-<name>`, as `gaterun` does for a row with its own home. After a row that passed, `scratch stop --pass` removes each of its homes. After a blocked row the homes stay for a look, and the next prepare of the same name moves them aside.

The kit makes two copies of the extension in `$LBA_GATE_OUT`: `ext` (the plain copy) and `ext-tap` (the copy with `test/gate/tap/gate_tap.js` first in the worker). K7 makes three test copies more. The folder `extension/` of the repository never changes. The copy `ext-tap` has no key `content_security_policy` (#493).

**The text of Chrome for a host fault.** The worker stores the text of `chrome.runtime.lastError` at the disconnect of the native port in the session key `host_error` (`extension/src/native.ts`, `extension/src/store.ts`). The gate tap posts one `stored` line for each change of a storage key, and the page server logs it. So K2, K4, K5, and K8 run on the tap copy and read the first `stored` line of `host_error` with a value after the start of their Chrome.

**The pairing and the site answer.** A row that needs a tab answers the pairing prompt with a click on Confirm and the site prompt of the test server with a click on "Always allow", as T19 of the M1 gate does. The kit does not run `gaterun seed`: the answer comes from the same prompt.

**The fake extension.** K9 uses `test/fakeext`. No make target of the gate builds it, and the target `investigate-m5` does not change, so the row builds it into `$LBA_GATE_OUT/tools/` with `go build`, unless `M1_BIN` has a `fakeext`.

## Record form

`run.sh` writes `$LBA_GATE_OUT/records-m5.md`: one row for each item with the columns `Date`, `Chrome`, `macOS`, `ID`, `Spec`, `Status`, and `Record`. `Spec` names the decision of the row, from its record line below. `Record` has the fields of the row as `key=value; key=value`. The line of END follows the table.

- `verified`: each check of the row passed, so the record confirms the default.
- `failed` with `FAIL=` and `owner=` at the end of the record: a check failed. This is a finding, not a failure of the run: the exit code stays 0, the fallback of the row applies, and the issue files a defect with the label `found-by:INV`.
- `failed` with `BLOCKED:` at the start of the record: the row could not run to its end. The record keeps the fields that it had, and the run exits 1.

A record holds no path of the computer: `<root>`, `<home>`, `<bin>`, and `<out>` stand for the scratch root, the scratch home, the folder of the gate tools, and the output folder, and `[home]` and `~` for the home folder.

The form of a record line in this file is `` Record: `<id>` | <spec> | <k=<what>; k=<what>> ``, at the start of a line. `run.sh` checks that it has three fields split by `" | "`, and that each piece of the third field split by `"; "` starts with a key of letters, digits, and `_` and an `=`. So no description holds `"; "` or `" | "`. A key of the line that a row did not set gets `not measured: the row gave no value`.

## Live runs

The runs of record are in `records-m5.md`, and `test/acceptance/M5.md`, part INV, has the date, the commit, and the folder of each. Notes for a run:

- The setup run of each scratch home takes the keyboard focus for about 5 seconds. K3, K5, K6, K7, K9, K10, and K12 click or press with `uidrive`.
- K5 and K14 run only in a tart guest. On a guest, `run.sh` runs both scripts in place. On another computer it runs K5 through `tart exec <INV5_GUEST>`, and K14 in a clone of the guest image that it makes, starts, and deletes. The path through `tart` did not run in the run of 2026-12-07: the agents of P15 work inside the guest, where no `tart` is. It ran in the runs of 2026-12-09 and 2026-12-10 from the host (see the last note).
- K14 in place on a guest that is no clone runs only what changes no setting, and the row is blocked with the fields of the parts that ran (see the row).
- The run of 2026-12-07 (commit bb3f7b4, Chrome 158.0.8127.108, macOS 26.6.2 in the guest): 13 rows `verified`, K14 blocked, 716 s with the preflight and the builds. The rows alone take about 9 minutes, because a scratch Chrome starts in about 3 seconds. The plan estimate was 100 minutes.
- K2 waits for the second `stored` line of `host_error` before `lba register`. The worker tries one time more 1 second after its first failure, and a register in that second connects at once (2.1 s in a trial run), which is not the case of a person.
- K7: each window of the scratch Chrome has the toolbar button, so the press takes the first of two matches. The client name is also in the name of the button and of the tab group, so only a tool name shows that the panel is open.
- K9: `nc` ends at the end of its stdin, before the daemon answers, so the pipe stays open for 3 seconds. The fake extension has no answer of its own for the inner request `secret_site`, so the script names the fixture.
- K5 on the guest: no dialog of macOS opened, so step 5 pressed nothing. The guest has System Integrity Protection off (#596).
- The runs from the host (macOS 27.0.1, `project/15` at efb34a5, Chrome 159.0.8154.58, tart 2.42.0; `INV5_GUEST_REPO` named the path of the work tree of the run in the share). The run of 2026-12-09, 18:02:10Z to 18:15:21Z: K1 to K4 and K6 to K13 `verified`, K9 part a with the pass rule after #494. K5 was blocked: `tart exec tahoe-base` did not reach the agent of the guest. K14 ran in a clone and was blocked at part 4: `k14_guest.sh` ended with `no switch of Terminal in the Full Disk Access list: see settings-before.ax`, and that file went with the clone. Parts 1 to 3 have their measure. The rerun of K5 (`INV5_ONLY="K5"`, 2026-12-10, 01:09:14Z to 01:10:28Z): `verified` by its pass rule. Each `uidrive` call failed in the guest with exit 127: the guest kept a stale entry of the share after `swiftc` on the host replaced the file. `k5_guest.sh` sends that error to `/dev/null`, so the fields `q_dialog`, `h_dialog`, and `closed` of that run are no measure, and `records-m5.md` writes them as not measured. The run of 2026-12-07 has their measure. #636 has the two defects of the kit, for after the release. The decisions of the person of 2026-12-10 (`Q14: a` and `Q15: a`, #516): part 4 of K14 is a recorded limit with no measure, and K5 stays `verified` with the three fields not measured.

# The rows

## `K1`: The host through a linked path, and a rename under a live host

Questions 4, HB-G4, CIC-G2 (research). Decisions D2, E6, E8. Owners #489, #487.

**Question.** Does Chrome start the host when `path` of the registration file is a symbolic link? Does `lba register` through the link write the link path? What happens to a live host and a live daemon when a rename puts a new program at that path?

**Default.** Chrome needs only an absolute path (spec 17.1, Registration, from general knowledge). `register` writes `os.Executable` as it is (`TestRegisterFromSymlink`). The rename leaves the old program open for each process that runs it (E6).

**Steps.** `<root>/link/lba` is a symbolic link to `<root>/prog/lba`, the `lba` of the gate archive 0.5.0. `<root>/link/lba register`, then the `path` of the file. One scratch Chrome, and the command of its host child from `/bin/ps -o command=`. One `lba mcp` stays open through `probe`, through the link. Then `mv` puts the `lba` of the archive 0.5.1 at the target of the link (a rename). `browser_status` on the open daemon, then on a new daemon, then a stop and a start of the scratch Chrome and one call more.

**Pass.** `path` is the link path. The host runs, and its command is the link path. The open daemon still answers after the rename. The new daemon reports `lba_version` 0.5.1 and answers. After the Chrome start the host has another pid and a start time after the rename.

**Fallback.** If Chrome refuses a linked path, #489 writes the resolved path of the program, and the fault guide says that a link needs `lba register` after each move. If a live process fails after the rename, E6 does not hold: the defect goes to #489, and the upgrade text of #505 tells the person to close each client first.

Record: `K1` | D2, E6, E8 | reg_path=<the path of the registration file after register through the link>; host_command=<the command of the host child of Chrome>; open_daemon_after=<lba_version of the open daemon and its reply after the rename>; new_daemon=<the reply of a new daemon after the rename, with lba_version>; host_after_restart=<pid changed yes|no, seconds from the rename to the start of the new host, its command, host_version, and the reply>

## `K2`: A registration with no Chrome start

Contradiction A5, FRE-G2 (research). Decisions D10, CC6. Owners #486, #505.

**Question.** When the extension runs with no registration file and the person then runs `lba register`, does the worker connect with no Chrome start?

**Default.** Yes, in 30 seconds at most. `linkLost` tries one time after 1 second, and then the alarm calls `connect()` every 30 seconds (`extension/src/native.ts`). Spec section 7, item 1, and `docs/DEV_SETUP.md` say that the person starts Chrome again.

**Steps.** A home with the tap copy and `lba unregister` after its setup. The scratch Chrome starts, and the row waits for the `stored` line of `host_error`. Then `lba register`, and `browser_status` through `probe` with a new daemon for each try, until it returns a browser or 90 seconds end. A reply with no browser takes about 2 seconds, so the tries pace themselves. The row also waits 40 seconds for the tap line where `host_error` goes.

**Pass.** A success in 35 seconds or less, with the same Chrome pid as before the `register`.

**Fallback.** If no link comes in 90 seconds, the button "Try again" of #486 must still connect. If that also needs a Chrome start, the texts of H1 and H2 and the quick start say "then start Chrome again", and the defect tells #486 and #505.

Record: `K2` | D10, CC6 | host_error_before=<the text of Chrome with no registration file>; register_to_link_s=<seconds from lba register to the first browser_status with a browser, and the try>; chrome_pid=<the same before and after, or changed>; host_error_gone=<seconds from the register to the tap line where host_error goes, and the line>; unregister_exit=<the exit code of lba unregister after the setup>

## `K3`: The four first-call cases

Question 35, FRE-9 to FRE-12, FRE-G1 (research). Decisions D10, S6. Owners #486, #506.

**Question.** What does the first tool call return, and after how many milliseconds, in each case: (a) Chrome runs with no extension, (b) the extension runs with no registration file, (c) no Chrome process, (d) two profiles with the extension, both open, with no choice?

**Default.** (a) and (b) give `no_browser` after about 2 seconds, and `browser_launch` then gives `extension_missing` after about 15 seconds and one more Chrome window. (c) gives `no_browser`, and `browser_launch` starts Chrome. (d) gives `ambiguous_browser` with "more than one browser connected: 2 unpaired".

**Steps.** One scratch home for each case. (a) has a `scratch prepare`, a registration file, and no `scratch setup`. (b) has the extension and no registration file. (c) has both and no Chrome. (d) has the extension in `Default` and `Profile 1`, a start of `Default`, and a window of `Profile 1` from `scratch second`, and the row waits for two hosts. In each case one `probe` calls `browser_status` and then `browser_launch`, with no `--profile`, first with `launch = false` in `<root>/config/config` and then with no config file. The times are the `ms` of the audit log. The window count is that of `uidrive windows` at layer 0, before and after. While a launch has no reply, a Confirm button of a pairing prompt gets its click, and the field says so.

**Pass.** Each case gives the codes of the default with `launch` on. The runs with `launch = false` are a record with no pass rule.

**Fallback.** None in the design. A code that differs is a defect for #486, with the record. The texts and the times go to the fault guide (#506) as they are.

Record: `K3` | D10, S6 | a_off=<case a with launch = false: the reply and the ms of each call, the windows, and the pairing prompt>; a_on=<case a with launch on, the same>; b_off=<case b with launch = false>; b_on=<case b with launch on>; c_off=<case c with launch = false>; c_on=<case c with launch on>; d_off=<case d with launch = false>; d_on=<case d with launch on>

## `K4`: The text of Chrome for each host fault

Question 12, HB-G12, CIC-G10 (research). Plan 8.1, H1 to H3, AM51. Owner #486.

**Question.** What text does `chrome.runtime.lastError` have at the disconnect of the native port, for each fault of the host?

**Default.** The texts differ, so that the panel can tell three states: the host is not found (H1), access is forbidden (H2), and each other fault (H3).

**Steps.** One home with the tap copy. For each case the row sets the case, starts the scratch Chrome, reads the `message` of the first `stored` line of `host_error`, and stops that Chrome. The cases: (1) no registration file. (2) A file whose `path` names no file. (3) A file whose `path` names a copy of `lba` with mode 0644. (4) A file that is not JSON. (5) A file whose `allowed_origins` has another extension ID. (6) A host that exits with code 1 at once (a script). (7) A live host that gets SIGTERM while a client is connected: the row finds the one host child of the scratch Chrome by its command, as `cc7_host_pid` does, and reads the text after the signal. (8) A file whose `name` is not `lba.host`.

**Pass (plan AM51).** Each case has a text. The text of case 1 differs from the texts of cases 5, 6, and 7, and the text of case 5 differs from each other case. Cases 2, 3, 4, and 8 are records with no pass rule: the row writes the state that the map of #486 gives each. The map: the text of case 1 gives H1, the text of case 5 gives H2, and each other text gives H3. So `h1_match` and `h2_match` are the two fixed texts of the match rule.

**Fallback (plan AM51).** If the text of case 1 or of case 5 cannot be told from the others, the panel shows only the state H3, with `lba doctor` as its step, for each host fault. The defect tells #486. A text of case 2, 3, 4, or 8 that gets the state H3 is a record and no defect.

Record: `K4` | Plan 8.1, AM51 | c1=<the text of case 1, no registration file>; c2=<case 2, a path that names no file>; c3=<case 3, a file of mode 0644>; c4=<case 4, a file that is not JSON>; c5=<case 5, another extension ID>; c6=<case 6, a host that exits with 1>; c7=<case 7, SIGTERM of a live host>; c8=<case 8, another name>; h1_match=<the fixed text that gives H1, or that it is not usable>; h2_match=<the fixed text that gives H2>; states=<the state of each of the cases 2, 3, 4, and 8>

## `K5`: The quarantine attribute and a quarantined copy, in the tart guest

Questions 2 and 3, HB-G2, HB-G3 (research). Decisions D2, AM3, AM34. Owners #489, #506.

**Question.** On macOS 26, does a file that `curl` wrote have no quarantine attribute, and does the ad hoc signed `lba` then run? What does macOS do with a copy that has the attribute, from a shell and when Chrome starts it as the host?

**Default.** `curl` sets no attribute, and the ad hoc signature of the Go linker is sufficient for such a file (measured on macOS 27.0.1 only). With the attribute, macOS refuses the program, and Chrome reports a host that did not start.

**Steps.** `run.sh` runs `k5_guest.sh` and takes its `K5 key=value` lines. When `hw.model` of the computer starts with `VirtualMac`, the script runs in place, with the page server of the run. Else `run.sh` checks `tart exec <guest> sysctl -n hw.model` and runs the script through `tart exec`, and the script starts a page server of its own in the guest from the shared folder. In the guest:

1. `/usr/bin/curl` gets `lba-0.5.0-darwin-arm64.tar.gz` from the asset route of the page server into a new folder. `xattr -l` of the archive and of the `lba` after `tar -xzf`, `codesign -dv`, and `spctl --assess --type execute -vv`.
2. `./lba` with no argument. The usage text and exit 2 show that it ran.
3. A copy gets `xattr -w com.apple.quarantine "0081;<hex time>;curl;"`. The copy runs from the shell with a limit of 20 seconds (the limit gives exit 142). Each new window of the front pid and of the dialog agents of macOS is a record: its texts, its buttons, and one image.
4. In a scratch home, a registration file whose `path` is the copy, a scratch Chrome with a tap copy, and the text of `host_error`. Each new window again.
5. A dialog of a system agent of macOS (`CoreServicesUIAgent`, `UserNotificationCenter`, `SecurityAgent`) gets a press on Done, Cancel, or OK, and no other button: none that opens or allows the program. A new window of the app in front is a record only, and it gets no press. Then the copy goes, and `scratch stop --pass` stops the Chrome.

**Pass.** Steps 1 and 2: no attribute, and the program runs, on macOS 26. Steps 3 and 4 are a record with no pass rule.

**Fallback.** If `curl` sets the attribute or the program does not run on macOS 26, the issue halts and asks the person (plan AM34). `install.sh` does not remove the attribute by itself, because that step goes around Gatekeeper (spec section 14, item 3). If the guest cannot be reached, the row is blocked. The row never runs on the host: `k5_guest.sh` exits 1 there.

Record: `K5` | D2, AM3, AM34 | macos=<the macOS version of the guest>; model=<hw.model, which starts with VirtualMac>; gatekeeper=<spctl --status and csrutil status of the guest>; xattr_archive=<xattr -l of the archive after the download>; xattr_lba=<xattr -l of the lba after tar>; codesign=<codesign -dv of the lba>; spctl=<the exit code and the text of spctl --assess>; run=<the exit code and the first line of ./lba>; q_attr=<the attribute of the copy>; q_run=<the exit code, the signal, and the output of the copy from the shell>; q_dialog=<each new window of macOS after the run from the shell>; host_error=<the text of Chrome when it starts the copy as the host, or that none came, and whether the copy runs as the host>; h_dialog=<each new window of macOS after the Chrome start>; closed=<the button that closed each dialog>; cleanup=<the copy removed and the exit code of scratch stop --pass>

## `K6`: sandbox-exec with a profile that ends the process

Question 41, PNN-G2 (research). Decisions D17, CC7, AM16. Owner #493.

**Question.** Does a profile that ends a process at each network operation except on Unix sockets let `lba mcp` and `lba host` run a session? Does the same profile end a program that does connect?

**Default.** Yes to both. A try of 2026-11-30 (macOS 27.0.1, with `nc` and not with `lba`): a plain `(deny network*)` wrote no line that `log show` finds, so a deny line cannot be the proof (AM16). `(deny network* (with send-signal SIGKILL))` ended the process with exit 137, and a Unix socket passed with the two `allow` lines.

**Steps.** The profile below `<root>`:

```
(version 1)
(allow default)
(deny network* (with send-signal SIGKILL))
(allow network* (local unix-socket))
(allow network* (remote unix-socket))
```

A wrapper `lba-sb` (`exec /usr/bin/sandbox-exec -f <profile> <bin>/lba "$@"`), and a registration file whose `path` is the wrapper, so the host of the scratch Chrome is under the profile from its start. The pairing and the site answer go through a daemon with no profile, because `browser_launch` runs a Chrome process, which is no part of the session of the row. Then one session through `probe` with the wrapper as the program of the daemon: `browser_status`, `tab_open`, `navigate` to a loopback page, `read_page`, and `tab_close`. The pid of the daemon and of the host before the first call and after the last call. Then the control: `nc -z -w 2 127.0.0.1 <port>` against the page server under the profile, and the same with no profile. The count of the lines of `log show --last 5m --predicate 'sender == "Sandbox"'` that name `nc` is a fact with no pass rule.

**Pass.** Each call of the session passes, and no `lba` process ends: the two pids are the same after the last call. The control under the profile exits with 137, and the control with no profile exits with 0.

**Fallback (AM16).** If no profile lets a session run, or the profile does not end the control, #493 adds no row field `sandbox` and no row. The two source tests then prove UC12 alone, the limit is recorded in spec 17.6 and in the privacy statement (#507), and CC7 and row KS7 of INV-G have no harness. The defect tells #493, and the person rules on CC7.

Record: `K6` | D17, CC7, AM16 | profile=<the text of the profile that the row ran>; session=<the reply of each call of the session under the profile>; pids=<the pid of the daemon and of the host before the first call and after the last, whether each is alive, and the command of each>; control=<the exit code of nc under the profile and with no profile>; sandbox_log=<the count of the lines of log show that name nc>

## `K7`: connect-src none in the manifest

Question 40, PNN-G1 (research). Decisions D17, S18. Owner #493.

**Question.** Does Chrome accept `"content_security_policy": {"extension_pages": "script-src 'self'; object-src 'self'; connect-src 'none'"}`, does it stop a `fetch` of the worker, and does each part of LBA still work?

**Default.** Chrome accepts the key, it stops the `fetch`, and it does not touch `connectNative`, `chrome.debugger`, the side panel, or the prompt window.

**Steps.** Three test copies of the extension in `$LBA_GATE_OUT`: `ext-k7-csp` with the key, `ext-k7-plain` with no key, and `ext-k7-csptap` with the key and the gate tap. From #493 the product manifest has the key, so the copy `ext-k7-plain` removes it, and the copy `ext-k7-csptap` gets the key after the tap, because the tap copy removes it. Each gets `inv5_boot.js`, imported first in `dist/worker.js`, which calls `fetch("http://127.0.0.1:<port>/204?page=inv5&ev=fetch&copy=<name>")` one time at each worker start. The copy gets no host permission for it: the request is a no-cors GET. For the copies `csp` and `plain`: `scratch setup` (it prints the extension ID or fails), a start, then `browser_launch` (the pairing), `browser_status`, `tab_open`, `navigate` to `m2/buttons.html`, `read_page`, an `act` click on `e1`, and `screenshot` through one `probe`. The navigate opens the site prompt window: the row reads its AX tree and then clicks "Always allow". Then a press of the toolbar button and an AX read of the panel, which lists the calls: only the panel has the name of a tool, so the row looks for `read_page`. The server log gives the count of the fetch lines of each copy. The copy `csptap` only starts, and the row counts its tap lines.

**Pass.** With the key: the extension loads, each call passes, the prompt window shows its four buttons, the panel shows a call, and the server log has no fetch line. With no key: the log has the line.

**Fallback.** If the key breaks a part of LBA, the manifest gets no key (S18), and UC12 rests on the source test of the extension. If the key breaks only the gate tap, #493 adds the key, and the tap copy of the runner removes it. The defect tells #493 which case holds.

Record: `K7` | D17, S18 | key=<the key and its value>; csp=<the copy with the key: loaded, each call, the prompt window, the panel, and the fetch lines>; plain=<the copy with no key, the same>; tap_with_key=<the tap lines of the copy with the key and the tap, and whether the tap still reports>

## `K8`: The removal of the socket folder under a live host

Question 30, CIC-G3 (research). Decisions D9, E1, E2, AM22. Owners #488, #501.

**Question.** When the socket folder goes while a host runs, does the host end? Does it end also when the folder is empty and the removal is a plain `rmdir`? Does a later host start make the folder again? What does a daemon do when a program connects to its socket and sends nothing?

**Default.** The host ends at its next scan, because the read of the folder fails (`internal/host/watch.go`, `scan`). But the watch of the host fires only on a write in the folder (`NOTE_WRITE`), so a plain removal of an empty folder can leave the host in its wait (read from the code, not run). A new host makes the folder again (`internal/host/relay.go`, `Run`), so the registration file must go first (E1). A connection with no hello changes nothing in the daemon (E2).

**Steps.** One scratch Chrome with the tap copy for each part.

1. The order of E1 with a live daemon: one open `lba mcp` through `probe`. The registration file goes, then `rm -r <root>/state/sock`. The seconds until the host pid ends, the last stderr line of the host (from `gate/start.log` of the scratch home), the text of `host_error`, the reply of a `browser_status` on the open daemon, and whether the folder exists 60 seconds after the removal.
2. The plain removal of an empty folder (AM22): no daemon runs. The registration file goes, then `/bin/rmdir` of the folder. Whether the host pid ends in 60 seconds.
3. The removal of AM22 on a new start: `mv` of the folder to `sock.removed`, one empty file in it, and `rm -r`. The same measures.
4. The wrong order: the registration file stays, and `rm -r` removes only the folder. Whether a host makes it again in 60 seconds.
5. The live check of E2, with a new home and a live daemon: `/usr/bin/nc -U <pid>.sock` connects, sends nothing, and closes. Then `browser_status` on that daemon.

**Pass.** Part 1: the host ends in 35 seconds or less, and the folder is still gone after 60 seconds. Part 3: the host ends in 5 seconds or less. Part 5: the connect passes, and the daemon still answers as before it. Parts 2 and 4 are records with no pass rule: part 2 decides the form of step 3 of E1.

**Fallback (AM22).** If the host of part 2 does not end, step 3 of E1 is a rename, one write, and a removal, as part 3 ran it. If it ends, #488 can use the plain removal. If the host of part 3 also does not end, `lba uninstall` cannot rest on the folder: the defect tells #488 to tell the person to close Chrome, and the person rules. If the daemon of part 1 still answers a call through its open link, the record says so, and the text of E2 for `--force` gets a correction through #488. If the connect of part 5 harms a daemon, #488 reads the live daemons from the socket file names and `kill -0` of each pid.

Record: `K8` | D9, E1, E2, AM22 | part1=<the seconds until the host ended, its last stderr line, the text of host_error, the reply of the open daemon, and the folder after 60 s>; part2=<whether the host ended after the plain rmdir, and after how many seconds>; part3=<the seconds until the host ended after the rename, the write, and the removal>; e1_step3=<the form of step 3 of E1 that holds>; part4=<whether the folder came back, and the hosts>; part5=<the exit code of the connect with no hello, and the reply of the daemon after it>

## `K9`: The two same-user paths

Question 65, TMS-8, TMS-9, TMS-G7 (research). Decisions D19, AM6. Owners #494, #509.

**Question.** Can a program of the same user (a) take the calls of a daemon as a fake host, and (b) drive the extension with no daemon through a changed registration file?

**Default.** Part a is closed since #494: `lba` refuses each origin but the allowed origin, with the one stderr line `lba host: this origin is not the LBA extension` and the exit code 1, before it makes a folder or opens a socket (`install.AllowedOrigin`, `cmd/lba/main.go`). Parts b and c are open (readings of the code, not runs). The daemon takes each peer of the same user (`checkPeer`, `internal/daemon/socket.go`), and the extension trusts each frame of the native port.

**Steps.** A home with one pairing (a real Chrome, a click on Confirm, then that Chrome stops), so `pairing.json` has a `browser_id`.

- Part b, with no `lba`: `/usr/bin/nc -U` connects to the socket of a live daemon and sends one host hello line of protocol 5, and its stdin stays open for 3 seconds, because `nc` ends at the end of its stdin. The record has the line that the daemon sends back.
- Part a, through `lba` in host mode: first the row runs `<bin>/lba chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/` alone, with no standard input, and records its exit code and its stderr line. Then a live `lba mcp` with a secrets file of one test value (`## example.com`, `Password`), and no Chrome. The fake extension starts the host itself, with an origin that is not the allowed origin: `fakeext --script <file> --record <file> -- <bin>/lba chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/`. Its script gives the `browser_id` of `pairing.json`, and it answers the calls from the fixtures (the script names the fixture of `secret_site`, whose site is `example.com`). Through `probe`: `browser_status`, `tab_open`, and `act` with `type_secret`. From the record file of the fake peer: the keys of the daemon hello, each request, and whether a request held the test value.
- Part c, with no daemon: the registration file names `k9_host.sh`, which sends one host hello, one daemon hello, and one `tab_open` request for a loopback page, and writes each frame that it reads. The scratch Chrome starts. The record has each frame, whether the site prompt showed (an AX read), and the count of the requests of the page in the server log.

**Pass.** `verified` means that part a is closed as #494 made it, and parts b and c are open as the research read them (the answer of the person of 2026-12-08 on #509, `Q3: a`). A failed check of the row: part a when the path is open, that is, `lba` does not exit with code 1 and the one stderr line `lba host: this origin is not the LBA extension`, or `browser_status` returns a browser through the fake peer, or a request holds the test value; part b when the daemon sends no line back; and part c when the fake host reads no frame. The record states for each part what the peer reached and which protection still held.

**Fallback.** None. A part that the run shows closed or open is a record that says so. The run of 2026-12-07 (`records-m5.md`) was on the code before #494, and its part a gave #494 its before state: then the path was open, and part a counted as open. Since #494 part a expects the refusal, and parts b and c stay as they are. Each open path is a limit for the threat model (#509, `docs/user/SECURITY.md`). A path that a small change closes becomes a new issue (AM6).

Record: `K9` | D19, AM6 | b=<open or closed, and the line that the daemon sent back to a host hello of nc>; a=<closed or open, the exit code and the stderr line of lba with the origin of the fake peer, the reply of each call, the keys of the daemon hello, each request, and whether a request held the test value>; c=<open or closed, each frame that the fake host read, whether the site prompt showed, and the requests of the page>; held=<which protection still held in each part>

## `K10`: The storage files of the extension

Question 63, TMS-G1 (research). Decision D19. Owner #509.

**Question.** Can a program of the same user give a site the answer "Always allow" by a write to the storage files of the extension in the Chrome profile folder?

**Default.** Not known. Spec section 14, item 5, says that the site prompt stays as the defense against such a program.

**Steps.** Two scratch homes with the tap copy, so with the same extension ID. In home 1 the row answers the site prompt of `127.0.0.1` with "Always allow". Both Chromes stop. `cp -R` copies the folder `Default/Local Extension Settings/<ID>/` of home 1 over that of home 2. (That this folder holds `chrome.storage.local` is from general knowledge, and the row records the folder that it found.) The Chrome of home 2 starts, the row answers its pairing prompt, and `tab_open` of a loopback page goes through `probe`. The record has whether a site prompt showed (an AX read, and then a click on Decline), the reply, and the `stored` line of `site_always` in home 2.

**Pass.** `verified` means that the copy gave the answer: the call passed with no prompt. `failed` means that Chrome or the extension did not take the copied store.

**Fallback.** None. With `verified`, the threat model states that a same-user program can add a saved site answer, the limits page has the line, and spec section 14, item 5, gets a dated correction (#509). With `failed`, the claim of the spec stays for the site prompt, with this record as its source.

Record: `K10` | D19 | folder=<the folder of the store that the row found, and its file count>; prompt=<whether the site prompt showed in home 2>; reply=<the reply of tab_open in home 2>; stored=<the stored line of site_always in home 2, or that none came>; result=<the copy gave the answer, or not>

## `K11`: A registration before the first run of Chrome

Question 29, CIC-G1 (research). Decisions D2, CC1. Owners #489, #498.

**Question.** When `lba register` makes the folder chain `Library/Application Support/Google/Chrome/NativeMessagingHosts` with mode 0700 before Chrome ran one time, does Chrome then work?

**Default.** Yes. `Register` makes each missing folder with mode 0700 (`internal/install/install.go`; `TestRegisterMakesMissingFolder`), and Chrome keeps its data folder at mode 0700 (seen on one computer).

**Steps.** A new scratch home from `scratch prepare`. The row removes the folder `Library` of that home, which holds only the file `First Run`, and runs `lba register`. `stat -f '%Sp'` of each folder of the chain. The file `First Run` goes back. Then `scratch setup`, `scratch start`, and `browser_status` through `probe`. The modes again, and whether Chrome made its profile and the host link.

**Pass.** `scratch setup` prints the extension ID, the `browser_status` returns a browser, and each folder that `register` made still has its mode.

**Fallback.** If Chrome does not start or does not find the host, `lba register` makes no folder above `NativeMessagingHosts`: with no Chrome data folder it prints "Start Google Chrome one time, then run `lba register` again." and exits 1, and `install.sh` prints the same step. The defect tells #489.

Record: `K11` | D2, CC1 | modes_after_register=<the mode of each folder of the chain after lba register>; setup=<the extension ID that scratch setup printed, or its failure>; modes_after_chrome=<the modes after the Chrome start>; chrome=<whether Chrome made its profile, and the reply of browser_status>

## `K12`: The extension in the profile files, and the Chrome version from Info.plist

Plan AM14. Decision S9. Owner #487.

**Question.** Which files of a Chrome profile show that an extension is installed, and with which version? Does `Info.plist` of the Chrome application give the Chrome version with no start of Chrome?

**Default (from general knowledge).** (1) A store install has the folder `<profile>/Extensions/<ID>/<version>_<n>/`. (2) An unpacked install has no such folder. It has the key `extensions.settings.<ID>` in `<profile>/Secure Preferences` or in `<profile>/Preferences`, with an absolute `path`. (3) `Info.plist` of the application is an XML property list, and its key `CFBundleShortVersionString` is the Chrome version.

**Steps.** A scratch home with the unpacked extension in `Default` and `Profile 1`, after one start and one stop of the scratch Chrome. For each profile: the names in `Extensions/`, which of `Secure Preferences` and `Preferences` has `extensions.settings.<ID>` (with `jq`), the keys of that entry, its `path`, `location`, and `state`, and the `version` of `<path>/manifest.json`. Then the row removes the extension from `Profile 1` on `chrome://extensions` through `uidrive` (the address in a new window, the button Remove of the page, and the button Remove of the question of Chrome), stops Chrome, and records the same again. For the Chrome version: `file` and the first 8 bytes of `Info.plist`, `plutil -extract CFBundleShortVersionString raw`, and the version that the gate reads from the application (`PlistBuddy` in `m1_prereqs`). The row reads only the scratch home and the application folder. It never reads the real profile.

**Pass.** The unpacked extension shows in one of the two preference files of each profile, with a `path` whose manifest has the version. After the removal, `Profile 1` has no such entry, or the entry has a state that the record names: an entry that still has a `path` and no `state` is a failed check, because a removal that did not happen leaves the same. `Info.plist` is XML, and its value equals the version of the gate. The form of a store install is a record only: the row writes each name of `Extensions/` that a scratch profile has.

**Fallback.** `lba doctor` follows the record: #487 reads the file and the key that the row found, and it prints the version text `unknown` where the record has none. If `Info.plist` is not XML, row 3 of `lba doctor` prints a `note` with no version. The defect tells #487.

Record: `K12` | S9, AM14 | default=<the profile Default: the names in Extensions/, and for each preference file the entry, its keys, path, location, state, and manifest version>; profile1=<the profile Profile 1, the same>; profile1_removed=<Profile 1 after the removal on chrome://extensions>; info_plist=<the file kind, the first 8 bytes, the plutil value, and the version of the gate>

## `K13`: The arguments that Chrome gives the host

Plan AM14, AM23. Spec 17.1, Start of the host. Owner #494.

**Question.** What is the exact text of each argument that Chrome gives the program of the registration file? Does the first argument have a slash at its end?

**Default.** The first argument is the origin of the extension, `chrome-extension://<ID>/`, with the slash (Chrome docs). No run of the repository records it. On macOS Chrome gives no other argument (from general knowledge).

**Steps.** A registration file whose `path` is a copy of `k13_host.sh` below `<root>`. The script adds the count of its arguments, each argument on a line of its own, and the names of its environment variables with no value to `<root>/inv5/k13-args.txt`, and then runs `exec <bin>/lba "$@"`, so the link works. The scratch Chrome starts, the row waits for one `browser_status` with a browser, and reads the first block of the file. The Chrome stops and starts again, and the row reads the file again.

**Pass.** The first argument is `chrome-extension://<the extension ID of the home>/` at both starts, and the `browser_status` passes. The record has each other argument word for word.

**Fallback.** If the first argument has no slash, or has another form, #494 compares with the form of the record. Until the record is there, the check of #494 accepts the origin with and with no slash at its end (AM23). If Chrome gives more arguments, #494 reads only the first, and the record lists the others. The defect tells #494.

Record: `K13` | AM14, AM23 | first_start=<argc, each argument word for word, and the names of the environment variables, at the first start>; second_start=<the same at the second start>; link=<that browser_status passed through the wrapper, and how often Chrome started the host>

## `K14`: The read of Local State and the write of the registration file with no Full Disk Access, in the tart guest

Plan D29, AM63. #465. Owners #497, #489, #505, #506.

**Question.** On macOS 26, does macOS refuse a read of `~/Library/Application Support/Google/Chrome/Local State` and a write in `NativeMessagingHosts` by a program that an app with no Full Disk Access started? Does macOS show a prompt? Which grant is enough? Which grants has the context of `tart exec`, which the stranger test uses?

**Default.** The M3 record shows the refused read on macOS 27.0.1 from a terminal app with no Full Disk Access ("Operation not permitted"), and Full Disk Access fixed it (#465). No record shows the write. The plan takes the write to work, because `lba register` worked in each earlier gate (D2).

**Steps.** `k14_guest.sh`, in the guest only. The two commands are `/bin/cat "<Local State>" > /dev/null` and `/usr/bin/touch "<NativeMessagingHosts>/k14.tmp"` with `rm -f` of that file, each with a limit of 20 seconds, because a prompt of macOS holds a command. The record has no byte of `Local State`.

1. The rows of the service `kTCCServiceSystemPolicyAllFiles` (Full Disk Access) in the user and the system TCC databases, with a read-only `sqlite3` query, and the macOS version.
2. The two commands through `tart exec`.
3. Terminal with no grant: `tccutil reset SystemPolicyAllFiles com.apple.Terminal` in the clone, a Terminal window, and the two commands typed with `uidrive`, with their results in a file below `/tmp`. If macOS shows a prompt, the row records its text and its buttons and presses the button that gives no grant.
4. The grant of Terminal by real clicks in System Settings, Privacy & Security, Full Disk Access, with `uidrive` and the password of the guest account. The two commands again in the same Terminal window. Then Terminal ends, a new Terminal window opens, and they run a third time. The clone goes after the row, so the grant goes with it.

The two modes of the script: `--clone` runs each part, and it is only for a clone of the guest image that goes after the row. `run.sh` uses it when `INV5_K14_CLONE=1` says that the guest is such a clone, and on a computer with `tart`, where it makes the clone, runs the script through `tart exec`, and deletes the clone. `--in-place` is for a guest that stays: it runs part 1 and the two commands in the context of the caller, which it names (the app that started the session, from the variable `__CFBundleIdentifier`, and its Full Disk Access rows). It takes no grant away, gives none, and ends no app. After `--in-place` the row is blocked with the fields that it has, because parts 2 and 4 have no measure.

The controls of System Settings in part 4 are from general knowledge: no run checked their AX names. The first run in a clone keeps the whole tree of each step in the out folder, and a step that finds no control ends the script with its name.

**Pass.** A record with no pass rule. It has the macOS version, the grants of part 1, and the result of each command in each context.

**Decides.** If the write from Terminal fails, #482 halts for the person, because `install.sh` (D2) then needs the grant before `lba register`. If macOS 26 refuses nothing, the user documents say that the refusal is from macOS 27 (the M3 record), and the stranger test, which runs on macOS 26, cannot show state B9. Part 1 tells #511 whether the context of `tart exec` has the grant. If part 4 shows that the grant works in the same window, #497, #480, and #487 remove the words about the end and the new start of the app.

**Fallback.** None for the read. #497 builds S19 and S20 in each case, because the M3 record shows the refusal on macOS 27.

Record: `K14` | D29, AM63 | macos=<the macOS version of the guest>; model=<hw.model>; tcc_user=<the Full Disk Access rows of the user TCC database>; tcc_system=<the Full Disk Access rows of the system TCC database>; context=<the app that started the session of the run, and its Full Disk Access rows with a grant>; caller=<the result of the read and of the write in the context of an in-place run>; tart_exec=<the result of both through tart exec>; terminal_nogrant=<the result of both in a Terminal window with no grant>; terminal_grant_same=<the result of both in the same Terminal window after the grant>; terminal_grant_new=<the result of both in a new Terminal window after the end of Terminal>
