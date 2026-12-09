# M3 base check

The record of gate step BASE of M3 (plan 7.3, D27, #347). `make m3-base` compares the tree and the built programs with the facts of plan section 6 that the M3 issues cite (`docs/M3_PROJECT_PLAN.md`). The checks compare names and values, so a moved line number is not a difference: Parts 4, 5, and 8 record the numbers on this tree. The orchestrator and the agent of #347 are the only writers of this file.

## 1. Run

- Date: 2026-11-26, 05:55Z to 06:19Z (`date -u`). That is 2026-11-25 in the local time of the computer (PST).
- `main`: a672bd5c8026f1ce2fd734ba6b630192c1cbff25 (`git rev-parse main`).
- The tip of `project/13`: b55a7fe9d2076f0e2054e2f121182ec2b67f709f (`git rev-parse origin/project/13`), "P13-lba-m3 [docs]: merge the M3 plan files of m3-plan into m3 (plan D27)". It is `main` plus one merge, and its first parent is `main`. `git diff --stat main origin/project/13` lists four files, `docs/M3_ISSUE_DRAFTS.md`, `docs/M3_PROJECT_PLAN.md`, `docs/M3_RESEARCH_NOTES.md`, and `docs/M3_REVIEW_NOTES.md`, and no other file. So the run stands for the tip of `main`.
- The tree of the run: the branch of #347 at 534c2cd. It is the tip of `project/13` and the commits of this issue: c690e08 adds `test/gate/m3base` and the target `make m3-base`, af2b9eb adds this record and the README rows, and 72abc88 and 534c2cd are the fixes of the review of `m3base`. A later commit of this issue changes only this record. Over the tip of `project/13`, the tree changes only `Makefile`, `test/README.md`, `test/gate/README.md`, `test/gate/m3base/main.go`, and this record, and `m3base` reads none of them as a fact. `git diff --stat main -- cmd internal extension schema` is empty.
- Computer: the tart VM `Manageds-Virtual-Machine.local` (`hostname`), macOS 26.6.2, build 25G83 (`sw_vers`), arm64 (`uname -m`), user `admin` (`whoami`), and `go version go1.27.3 darwin/arm64`. It is not the remote Mac: this computer has no home folder of the account of the remote Mac (`test -d` with that folder gave status 1).

## 2. Output of `make m3-base`

From the worktree root, at 534c2cd: `make m3-base > m3base-record.txt 2>&1`. The whole file, with the lines that `make` echoes:

```
mkdir -p "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin"
go build -o "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin/investigate" ./test/investigate
mkdir -p "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin"
go build -tags lbatest -o "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin/lba" ./cmd/lba
go build -o "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin/probe" ./test/probe
go build -tags lbatest -o "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin/gaterun" ./test/gate/gaterun
go build -tags lbatest -o "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin/m3base" ./test/gate/m3base
"/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin/m3base" --bin "/Volumes/My Shared Files/<account>/browser_agent/.claude/worktrees/issue-347/test/gate/bin"
BASE tools-off PASS tools=13 act,browser_launch,browser_status,find,hand_over,navigate,page_text,read_page,tab_add,tab_close,tab_list,tab_open,wait_for
BASE tools-on PASS tools=14 act,browser_launch,browser_status,find,hand_over,navigate,page_text,read_page,screenshot,tab_add,tab_close,tab_list,tab_open,wait_for
BASE toolsize PASS off tools=13 bytes=7286 tokens=1822 over_budget=false; on tools=14 bytes=7702 tokens=1926 over_budget=false
BASE audit-keys PASS keys=rules,source,answer,joined,site
BASE seed-verb PASS exit=2 gaterun seed --bin <dir> --port <n> [--lba <path>] [--pid <chrome pid>] [--profile <name>] [--site <url>]... [--dry-run]
BASE const-KEEP_MS PASS extension/src/grants.ts:16 value=120_000
BASE const-ACT_ITEMS PASS extension/src/tools/act.ts:40 value=20
BASE const-MOVE_STEPS PASS extension/src/input.ts:16 value=5
BASE const-MOVE_MS PASS extension/src/input.ts:17 value=75
BASE const-PRESS_MS PASS extension/src/input.ts:18 value=60
BASE const-QUIET_PERIOD_MS PASS extension/src/quiet.ts:24 value=300
BASE spec-17.4 PASS BROWSER_AGENT_SPEC.md:1309 ### 17.4 M2.2 contract (decisions of 2026-11-22, rulings of 2026-11-23)
BASE record-m2.2 PASS test/acceptance/M2.2.md:58 ## Run of record: commit 3c24a48, 2026-11-25
BASE server-form PASS test/server/main.go:65 key form, test/server/main.go:235 route /204
BASE pages-m22 PASS test/pages/m22: download.html captcha-turnstile.html captcha-recaptcha.html buy.html
ANCHOR T8 line=252
ANCHOR T9 line=253
ANCHOR T23 line=268
ANCHOR T25 line=270
ANCHOR pass-bars line=272
ANCHOR test-levels line=277
ANCHOR hermes-names line=315
ANCHOR m3 line=491
ANCHOR loop-breaker line=852
ANCHOR audit-17.1 line=856
ANCHOR pointer-d12 line=1074
ANCHOR quiet-d17 line=1164
ANCHOR audit-17.3 line=1258
ANCHOR m2.2-contract line=1309
ANCHOR real-clients line=1323
ANCHOR wait-progress line=1344
ANCHOR audit-17.4 line=1583
ANCHOR join-window line=118
ANCHOR act-items-cap line=1755
```

- Exit status 0. The file has 15 `BASE ... PASS` lines, 19 `ANCHOR ... line=` lines, and no `FAIL` (`grep -c`).
- Time. One timed run came after the run above, which was the warm-up, so the build cache was warm. In zsh 5.9, `{ time make m3-base > "$S/final-timed.txt" 2>&1 ; }` printed this line, and the run exited 0 with the same `BASE` and `ANCHOR` lines:

  ```
  make m3-base > "$S/final-timed.txt" 2>&1  0.39s user 0.71s system 87% cpu 1.256 total
  ```

  So the whole target took 1.256 s, under 2 minutes. The runs at c690e08, before the review fixes, took 1.249 s and 1.252 s.
- No `swiftc`. One run at 534c2cd had a `PATH` with no `swiftc`. The `PATH` was a folder of links to each program of `/usr/bin`, `/bin`, `/usr/sbin`, and `/sbin` except those whose names start with `swift`, and then `/opt/homebrew/bin`. With it, `command -v swiftc` found nothing (status 1), and it found `go`, `make`, and `git`. `make m3-base` exited 0. Its 34 `BASE` and `ANCHOR` lines were the same as those of a run with the normal `PATH` (`diff` gave no line), and those are the same as the lines above.

### Run with `--root` on 7361cbb (the M2.1 `main`)

At 534c2cd, the programs of `test/gate/bin` ran with the text checks on a worktree of 7361cbb: `test/gate/bin/m3base --bin test/gate/bin --root <worktree of 7361cbb>; echo "exit=$?"`, so the last line is the exit status.

```
BASE tools-off PASS tools=13 act,browser_launch,browser_status,find,hand_over,navigate,page_text,read_page,tab_add,tab_close,tab_list,tab_open,wait_for
BASE tools-on PASS tools=14 act,browser_launch,browser_status,find,hand_over,navigate,page_text,read_page,screenshot,tab_add,tab_close,tab_list,tab_open,wait_for
BASE toolsize PASS off tools=13 bytes=7286 tokens=1822 over_budget=false; on tools=14 bytes=7702 tokens=1926 over_budget=false
BASE audit-keys PASS keys=rules,source,answer,joined,site
BASE seed-verb PASS exit=2 gaterun seed --bin <dir> --port <n> [--lba <path>] [--pid <chrome pid>] [--profile <name>] [--site <url>]... [--dry-run]
BASE const-KEEP_MS FAIL open <worktree of 7361cbb>/extension/src/grants.ts: no such file or directory
BASE const-ACT_ITEMS PASS extension/src/tools/act.ts:30 value=20
BASE const-MOVE_STEPS PASS extension/src/input.ts:15 value=5
BASE const-MOVE_MS PASS extension/src/input.ts:16 value=75
BASE const-PRESS_MS PASS extension/src/input.ts:17 value=60
BASE const-QUIET_PERIOD_MS PASS extension/src/quiet.ts:19 value=300
BASE spec-17.4 FAIL BROWSER_AGENT_SPEC.md found=0
BASE record-m2.2 FAIL open <worktree of 7361cbb>/test/acceptance/M2.2.md: no such file or directory
BASE server-form FAIL test/server/main.go key form found=0, test/server/main.go:116 route /204
BASE pages-m22 FAIL test/pages/m22 lacks download.html captcha-turnstile.html captcha-recaptcha.html buy.html
ANCHOR T8 line=251
ANCHOR T9 line=252
ANCHOR T23 line=267
ANCHOR T25 line=269
ANCHOR pass-bars line=271
ANCHOR test-levels line=275
ANCHOR hermes-names line=313
ANCHOR m3 line=488
ANCHOR loop-breaker line=846
ANCHOR audit-17.1 line=850
ANCHOR pointer-d12 line=1068
ANCHOR quiet-d17 line=1154
ANCHOR audit-17.3 line=1248
ANCHOR m2.2-contract FAIL found=0
ANCHOR real-clients FAIL found=0
ANCHOR wait-progress FAIL found=0
ANCHOR audit-17.4 FAIL found=0
ANCHOR join-window line=117
ANCHOR act-items-cap line=1313
exit=1
```

The path of that worktree, a folder in the scratch folder of the session, reads `<worktree of 7361cbb>` in the block, and that is the only edit. The run exits 1 with `FAIL` for `const-KEEP_MS`, `spec-17.4`, `record-m2.2`, `server-form`, and `pages-m22`, and for the four anchors of section 17.4, so it shows that the checks can fail.

## 3. TBD-1: the tool lists

From the lines `tools-off`, `tools-on`, and `toolsize`:

| List | Tools | Names | Bytes | Tokens |
|---|---|---|---|---|
| Screenshots off (the default) | 13 | `act`, `browser_launch`, `browser_status`, `find`, `hand_over`, `navigate`, `page_text`, `read_page`, `tab_add`, `tab_close`, `tab_list`, `tab_open`, `wait_for` | 7,286 | 1,822 |
| Screenshots on | 14 | The 13, and `screenshot` | 7,702 | 1,926 |

The budget is 3,000 tokens (rule R5). Both projection lines have `over_budget=false`. The values agree with the record of M2.2 (`test/acceptance/M2.2.md:243`).

## 4. TBD-2: the categories of T23

Each `file:line` below was checked on this tree with `sed -n`.

| Category | Tool path on this tree | Finding |
|---|---|---|
| `click` | `internal/daemon/variants.go:59` (the row of `click`, `double_click`, `right_click`, and `hover`) → `extension/src/tools/act.ts:781` (`click: mouseAction("left", 1)`) → `act.ts:275-286` (`mouseAction`) → `extension/src/input.ts:259-272` (`clickAt`) | A tool path exists. |
| `type` | `variants.go:65` → `act.ts:785` (`type: typeAction`) → `act.ts:396` (`typeAction`) | A tool path exists. |
| `hover` | `variants.go:59` → `act.ts:784` (`hover: mouseAction("left", 0)`) → `act.ts:275-286` (`mouseAction`: the protected check only when `clicks > 0`, `:282`, then `clickAt`, `:283`) → `input.ts:259-272` (`clickAt` with 0 clicks sends only the path of `moveTo`, `input.ts:178-195`, which is `mouseMoved` events) | A tool path exists. Gate evidence: row UC10 of `test/acceptance/M2.1.md:24` ("the hover gave mousemove and no mousedown"). No page of `test/pages` listens for `mouseenter` or `mouseover` (search 2 below), so a hover menu is not proved. #358 writes that page. |
| `drag` | `variants.go:92-96` (`ref` or `point`, and `to_ref` or `to_point`) → `act.ts:790` (`drag: dragAction`) → `act.ts:734-749` (`dragAction`: both aims, the protected check of both ends, `:746`, then `dragTo`, `:747`) → `input.ts:279-289` (`dragTo`: the path, the press, `DRAG_STEPS` moves with the button down, the release; `DRAG_STEPS = 10` at `input.ts:19`) | A tool path exists. Gate evidence: row UC15 of `M2.1.md:29` ("the item gave dragstart and a drop on the zone"). |
| `scroll` | `variants.go:81` → `act.ts:788` (`scroll: scrollAction`) → `act.ts:601` (`scrollAction`) | A tool path exists. |
| `keys` | `variants.go:72` → `act.ts:787` (`key: keyAction`) → `act.ts:555` (`keyAction`) | A tool path exists. |
| `dialogs` | `variants.go:98` → `act.ts:791` (`dialog: answerDialog`) → `act.ts:756` (`answerDialog`) | A tool path exists. |
| `files` | A search for `setFileInputFiles` and `file_upload` in `internal` and `extension/src` found no line (search 1 below). | No tool path: none (M4). |
| `downloads` | `extension/src/downloads.ts:522-553` (`hold`: the pause, `:529`, then the prompt, `:545`). A search for `downloads_list` in `internal` and `extension/src` found no line (search 3 below). | A download pauses and asks. `downloads_list` is M4. |
| `tabs` | `internal/daemon/tools.go:95` (`tab_open`), `:101` (`tab_close`), `:102` (`tab_list`), `:193` (`tab_add`) | A tool path exists. |
| `frames` | `tools.go:122` (`read_page`) → `extension/src/tree.ts:369` (`framesOf`), and `act` with a `ref` (`tools.go:148`) | A tool path exists. Gate evidence: row UC8 of `M2.1.md:22`. |
| `clipboard` | `variants.go:229-240` (`clipboardChord` refuses Meta with c, x, or v with `bad_args`; it is the rule of the `key` row, `:76`) | No tool path: none (M4). Each try counts for the loop breaker. |
| `canvas` | `tools.go:163-171` (`screenshot`, only with `s.Screenshots`, `:166`), and `act` with `point` (`tools.go:149`) | A tool path exists only with `--screenshots`. Gate evidence: row UC21 of `M2.1.md:32`. |
| `captcha` | `tools.go:185` (`hand_over`), `extension/src/captcha.ts:101` (`checkCaptcha`), `extension/src/handover.ts:74` (`startHandover`) | A tool path exists: the task ends in `hand_over`. |

The three searches, from the worktree root. Each printed no line and exited 1:

```sh
grep -rn 'setFileInputFiles\|file_upload' internal extension/src   # search 1
grep -rln 'mouseenter\|mouseover' test/pages                     # search 2
grep -rn 'downloads_list' internal extension/src                 # search 3
```

The hops agree with the expected findings of #347. Only line numbers moved since 059a030: for example `ACTIONS` is at `act.ts:780-792`, `clickAt` at `input.ts:259-272`, and `dragTo` at `input.ts:279-289`.

## 5. TBD-3: the first values

From the `const-*` lines:

| Constant | File:line | Value |
|---|---|---|
| `KEEP_MS` | `extension/src/grants.ts:16` | `120_000` |
| `ACT_ITEMS` | `extension/src/tools/act.ts:40` | `20` |
| `MOVE_STEPS` | `extension/src/input.ts:16` | `5` |
| `MOVE_MS` | `extension/src/input.ts:17` | `75` |
| `PRESS_MS` | `extension/src/input.ts:18` | `60` |
| `QUIET_PERIOD_MS` | `extension/src/quiet.ts:24` | `300` |

The spec lines state the same first values: `join-window` (line 118, 120 seconds), `pointer-d12` (line 1074, 5 `mouseMoved` events over about 75 ms, and 60 ms from `mousePressed` to `mouseReleased`), `quiet-d17` (line 1164, every 300 ms), and `act-items-cap` (line 1755, at most 20 items).

The state of #276:

```sh
gh issue view 276 --json state,closedAt
```

```
{"closedAt":"2026-11-25T20:12:15Z","state":"CLOSED"}
```

TBD-3 closes: the M2.2 gate record exists (`record-m2.2` passed, `test/acceptance/M2.2.md:58`), and #276 is `CLOSED`.

## 6. TBD-4: the seed verb

The usage line of the line `seed-verb`, after `gaterun` with no argument exited 2:

```
gaterun seed --bin <dir> --port <n> [--lba <path>] [--pid <chrome pid>] [--profile <name>] [--site <url>]... [--dry-run]
```

It has the flags `--bin`, `--port`, `--lba`, `--pid`, `--profile`, and `--site`.

Ruling R15 of `docs/M3_PROJECT_PLAN.md`, section 8: this record looks for no `SEED` line of a live run. `gaterun` prints these lines only to its stdout (`test/gate/gaterun/seed.go:67`), and the record form of M2.2 does not hold them (`rowLine`, `test/gate/gaterun/evidence.go:55-62`). #352 proves the seed in its first live run, and TBD-4 closes there.

**The live proof (#352, 2026-11-26, Chrome 158.0.8127.37, the tart VM, Phase V of ruling R28).** After `make gate-preflight`, `test/gate/bin/clientrun run --cell baseline --task t9-variant --out <trial folder>` exited 0. Its session ran `gaterun seed --bin <bin> --port <port> --pid <scratch Chrome pid>`, which printed one line with `answered` for each loopback host, and TBD-4 closes:

```
SEED 127.0.0.1:54190 answered
SEED localhost:54190 answered
SEED [::1]:54190 answered
```

The evidence is in `~/lba-gate-evidence/m3/trial-352-20261126T1430Z/l1-baseline/` of the remote Mac.

**The live proof on the remote Mac (step R3 of #384, 2026-12-01, Chrome 158.0.8127.107, commit `b4fd655`).** After `make gate-preflight`, `test/gate/bin/clientrun run --cell baseline --task t9-variant --out ~/lba-gate-evidence/m3/r3-20261201T225209Z` exited 0 with `RUN 20261201T231411Z-baseline-t9-variant-eager-r1 pass calls=4 seconds=0` and `PASS END: scratch stop --pass found the real Chrome pids unchanged`. Its seed printed:

```
SEED 127.0.0.1:64205 answered
SEED localhost:64205 answered
SEED [::1]:64205 answered
```

The record has `result: "pass"`, `calls: 4`, `bad_args: 3`, `repeated_failure: 1`, and `t9_next: "none"`, and `audit.jsonl` has the four `end` lines of `act` with `bad_args`, `bad_args`, `bad_args`, `repeated_failure`, each with `"client":"baseline"`. Each of the eleven sessions of step R3 in that folder that reached the seed printed the same three lines with its own port (a twelfth session stopped at the pairing, before the seed: the overlay of `test/acceptance/M3.md`, part 12). TBD-4 is closed on the remote Mac.

The entry of the `answered` branch is still in the list "Not run live yet" of `test/README.md` (the heading at line 1158, the entries at lines 1162 to 1169). Line 1167:

> - The `answered` branch of the seed: #242 had no site prompt to answer, and the extension has one since #252 ("The seed step").

## 7. TBD-7: the audit keys

The line `audit-keys` names the five keys `rules`, `source`, `answer`, `joined`, and `site`. The `answer` values are `once`, `session`, `always`, `decline`, and `kept` (`internal/audit/audit.go:63`). The anchor `audit-17.4` is line 1583 of the spec, and that line names the five keys and the five values.

## 8. TBD-8: the spec anchors

From the `ANCHOR` lines. Each later issue cites a spec line from this table.

| Anchor | Start text of the line | Line on 059a030 (#347) | Line on this tree |
|---|---|---|---|
| `T8` | `\| T8 \|` | 252 | 252 |
| `T9` | `\| T9 \|` | 253 | 253 |
| `T23` | `\| T23 \|` | 268 | 268 |
| `T25` | `\| T25 \|` | 270 | 270 |
| `pass-bars` | `First pass bars` | 272 | 272 |
| `test-levels` | `### 10.1 Test levels` | 276 | 277 |
| `hermes-names` | `Hermes as a client (verified 2026-10-28` | 314 | 315 |
| `m3` | `3. M3, client and model conformance` | 489 | 491 |
| `loop-breaker` | `**Loop breaker.**` | 850 | 852 |
| `audit-17.1` | `**Audit.** Two lines for each` | 854 | 856 |
| `pointer-d12` | `4. **First values (D12).**` | 1072 | 1074 |
| `quiet-d17` | `**Quiet wait (D17).**` | 1158 | 1164 |
| `audit-17.3` | `**Audit (D29, D30).**` | 1252 | 1258 |
| `m2.2-contract` | `### 17.4 M2.2 contract` | 1303 | 1309 |
| `real-clients` | `10. The gate starts two daemons` | 1317 | 1323 |
| `wait-progress` | `1. The daemon waits with no time limit.` | 1338 | 1344 |
| `audit-17.4` | `**Audit.** The ` | 1575 | 1583 |
| `join-window` | `1. **Join window.**` | 118 | 118 |
| `act-items-cap` | `Decision of 2026-11-15 (section 12.6, item 3).` | 1717 | 1755 |

A line matches when it starts with the start text after its leading spaces. `audit-17.4` must also name the five keys of Part 7 in backticks. The heading of section 17.4 is also the line of the check `spec-17.4`, `BROWSER_AGENT_SPEC.md:1309`.

## 9. Result

Each fact agrees with plan section 6 and with the tables of #347. Only line numbers moved.

BASE: agrees
