# M3 issue drafts

Date: 2026-11-24. Status: draft, reviewed (Phase 5.5, rulings R1 to R19 of plan section 8), not filed. Plan: `docs/M3_PROJECT_PLAN.md`. The order is the order of plan section 7.1. In each body, `#A0`, `#CC1`, and `#E` (the epic) stand for the issue numbers, which the filing step puts in.

The bodies are written against `origin/project/12` at 059a030 as the expected `main` (plan D27). The issue A0 checks that base when the work starts.

---

## A0. Title: `P13-lba-m3: Base check: main against the facts of plan section 6`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8, T9, T23, T25), section 10.1 (test levels), and section 13, item 3. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Work from the branch that `project-orc` gives (base `m3`, cut from `main`). M3 has no feature flags.

The M3 plan was written before M2.2 was complete. It assumes that the M2.2 code of `origin/project/12` is on `main` when the work starts (decision D27). The plan and each other issue cite facts of that code: the tool list, the audit keys, the seed verb, six constants, and spec section 17.4. Plan section 6 lists these facts as TBD-1 to TBD-8. This issue compares `main` with each fact, one time, before any other issue starts. The citations in the other issues are for `origin/project/12` at 059a030 (read on 2026-11-24). The plan names a5db438: the branch moved after the plan was written.

This issue starts no Chrome, no client, and no model. It can run on each of the two computers.

Rule of this issue: if a fact differs, the issue halts and asks the person. It does not change the plan, the other issues, or the expected values by itself.

Goal: The author runs `make m3-base` on `main` and gets one line for each fact of plan section 6, so that each M3 issue starts from a base that agrees with its text, and each TBD of the plan has a record.

## Use cases served
Infrastructure for each use case (UC1 to UC23). See the epic.
- UC8 and UC9 need the final tool list and its size (TBD-1).
- UC12 and UC13 need the T23 categories that have a tool path (TBD-2).
- UC16 to UC19 need the first values of the six constants (TBD-3).
- UC4, UC16, and UC23 need the audit keys of M2.2 (TBD-7).

## Scope
**In:**
- The target `make m3-base` and its program `test/gate/m3base/`. No Chrome and no `swiftc`.
- The record `test/acceptance/m3/base.md`, with the output of the target and one record for each of TBD-1, TBD-2, TBD-3, TBD-4, TBD-7, and TBD-8.
- The code read of `hover` and `drag` from the daemon to the input events, for TBD-2.
- A table of the spec line numbers that the M3 issues cite, for TBD-8.

**Out:**
- TBD-5, the pass bars (#A7, #B5, #C2). TBD-6, the `smoke` tags and the task list of the run in the real profile (#C1).
- Any change to the plan or to an issue text when a fact differs. The issue halts and asks the person.
- The tool list as each client sends it to the model, and the name compare (#A6).
- The pages and the task files (#A3, #B1, #B2). The counter (#A4). The runner (#A5).
- Any change to `cmd/`, `internal/`, `extension/`, or `schema/`.
- `CLAUDE.md` and `docs/DEV_SETUP.md` (#C2).

## Concrete changes
- `Makefile:6-9`: add `m3-base` to `.PHONY`.
- `Makefile`, after the target `toolsize` (`:145-147`):
  ```make
  # The base check of M3 (plan D27). No Chrome and no swiftc.
  m3-base: investigate-tool gate-lba
  	go build -o "$(GATE_BIN)/probe" ./test/probe
  	go build -tags lbatest -o "$(GATE_BIN)/gaterun" ./test/gate/gaterun
  	go build -tags lbatest -o "$(GATE_BIN)/m3base" ./test/gate/m3base
  	"$(GATE_BIN)/m3base" --bin "$(GATE_BIN)"
  ```
  The target does not use `gate-tools`, because that target needs `swiftc` (`Makefile:54-58`).
- `test/gate/m3base/main.go` (a Go command with the tag `lbatest`, as each package under `test/gate`):
  ```
  m3base --bin <dir> [--root <dir>]
  ```
  - `--bin` is the folder with `lba`, `probe`, `investigate`, and `gaterun`. `--root` is the tree that the text checks read. The default is the repository root (`repo.Root`, `test/internal/repo`).
  - It prints one line for each check: `BASE <id> PASS <detail>` or `BASE <id> FAIL <detail>`. It prints `ANCHOR <name> line=<n>` for each spec anchor. It exits 1 when one line or more has `FAIL`, and 0 else. Exit 2 is bad usage.
  - It reports and does not repair. It writes no file.
- The checks:

  | ID | What it does | Expected |
  |---|---|---|
  | `tools-off` | Runs `<bin>/investigate toolsize --lba <bin>/lba --probe <bin>/probe` and reads the `tool <name>` lines and the line `measured screenshot=off` (`test/investigate/toolsize.go:456-475`). | 13 tools: `act`, `browser_launch`, `browser_status`, `find`, `hand_over`, `navigate`, `page_text`, `read_page`, `tab_add`, `tab_close`, `tab_list`, `tab_open`, `wait_for` |
  | `tools-on` | The line `measured screenshot=on` of the same run. | 14 tools: the 13, and `screenshot` |
  | `toolsize` | The two `projection` lines of the same run. The detail has `bytes` and `tokens` of both lists. | `over_budget=false` on both lines. Each token count is under 3,000 (rule R5). |
  | `audit-keys` | Encodes one `audit.End` with a value in `Rules`, `Source`, `Answer`, `Joined`, and `Site`, and reads the keys of the JSON (`internal/audit/audit.go:51-72`). | The keys `rules`, `source`, `answer`, `joined`, and `site` |
  | `seed-verb` | Runs `<bin>/gaterun` with no argument and reads stderr (`test/gate/gaterun/main.go:30-31`). | Exit 2, and a usage line that starts with `gaterun seed --bin <dir> --port <n>` and that has the flags `--lba`, `--pid`, `--profile`, and `--site` |
  | `const-KEEP_MS` | Reads `extension/src/grants.ts`. | One line `export const KEEP_MS = 120_000;` (now `:16`) |
  | `const-ACT_ITEMS` | Reads `extension/src/tools/act.ts`. | `export const ACT_ITEMS = 20;` (now `:40`) |
  | `const-MOVE_STEPS` | Reads `extension/src/input.ts`. | `export const MOVE_STEPS = 5;` (now `:15`) |
  | `const-MOVE_MS` | Reads `extension/src/input.ts`. | `export const MOVE_MS = 75;` (now `:16`) |
  | `const-PRESS_MS` | Reads `extension/src/input.ts`. | `export const PRESS_MS = 60;` (now `:17`) |
  | `const-QUIET_PERIOD_MS` | Reads `extension/src/quiet.ts`. | `export const QUIET_PERIOD_MS = 300;` (now `:21`) |
  | `spec-17.4` | Reads `BROWSER_AGENT_SPEC.md`. | One heading line that starts with `### 17.4 M2.2 contract` (now `:1303`) |
  | `record-m2.2` | Reads `test/acceptance/M2.2.md`. | The file exists, and one line matches `^## Run of record: commit [0-9a-f]{7,}, 20[0-9]{2}-[0-9]{2}-[0-9]{2}` (the form of `test/acceptance/M2.1.md:7`) |
  | `server-form` | Reads `test/server/main.go`. | The log line has the key `form` (now `:65`), and the route switch has `/204` (now `:235`). #A3 uses both. |
  | `pages-m22` | Reads `test/pages/m22/`. | `download.html`, `captcha-turnstile.html`, `captcha-recaptcha.html`, and `buy.html` exist. #B1 and #CC5 use them. |

  A constant check compares the name and the number. It ignores a comment after the `;`. A constant that is in two lines, or in none, fails.
- The anchors (TBD-8). `m3base` finds each of these lines in `BROWSER_AGENT_SPEC.md` by its start text and prints the line number. An anchor that is found no time, or two times, is a `FAIL`. The numbers in this table are for `origin/project/12` at 059a030.

  | Anchor | Start text of the line | Now |
  |---|---|---|
  | `T8` | `\| T8 \|` | 252 |
  | `T9` | `\| T9 \|` | 253 |
  | `T23` | `\| T23 \|` | 268 |
  | `T25` | `\| T25 \|` | 270 |
  | `pass-bars` | `First pass bars` | 272 |
  | `test-levels` | `### 10.1 Test levels` | 276 |
  | `hermes-names` | `Hermes as a client (verified 2026-10-28` | 314 |
  | `m3` | `3. M3, client and model conformance` | 489 |
  | `loop-breaker` | `**Loop breaker.**` | 850 |
  | `audit-17.1` | `**Audit.** Two lines for each` | 854 |
  | `pointer-d12` | `4. **First values (D12).**` | 1072 |
  | `quiet-d17` | `**Quiet wait (D17).**` | 1158 |
  | `audit-17.3` | `**Audit (D29, D30).**` | 1252 |
  | `m2.2-contract` | `### 17.4 M2.2 contract` | 1303 |
  | `real-clients` | `10. The gate starts two daemons` | 1317 |
  | `wait-progress` | `1. The daemon waits with no time limit.` | 1338 |
  | `audit-17.4` | `**Audit.** The ` | 1575 |

  The anchor `audit-17.4` must be the line that names `rules`, `source`, `answer`, `joined`, and `site`. The join window line (now `:118`, it starts with spaces and `1. **Join window.**`) and the cap line of `ACT_ITEMS` (now `:1717`) get an anchor too, by a text that the issue takes from `main`.
- `test/acceptance/m3/base.md` (new). The agent of this issue writes it. It has these parts, in this order:
  1. The date, the commit of `main` (`git rev-parse main`), and the computer.
  2. The full output of `make m3-base`, in one code block. A person does not edit the lines.
  3. **TBD-1.** The 13 and the 14 tool names, and the bytes and tokens of both lists, from the lines `tools-off`, `tools-on`, and `toolsize`.
  4. **TBD-2.** One row for each of the 14 categories of T23 (`click`, `type`, `hover`, `drag`, `scroll`, `keys`, `dialogs`, `files`, `downloads`, `tabs`, `frames`, `clipboard`, `canvas`, `captcha`): the tool path with `file:line` on `main`, or "none (M4)". The table below has the expected rows.
  5. **TBD-3.** The six constants with file, line, and value. The state of [#276](https://github.com/cleotev/browser_agent/issues/276), from `gh issue view 276 --json state,closedAt`.
  6. **TBD-4.** The seed verb: the usage line of the check `seed-verb`, with its flags. This issue does not look for a `SEED` line of a live run in the M2.2 record (ruling R15 of plan section 8): `gaterun` prints these lines only to its stdout (`test/gate/gaterun/seed.go:67`), and the record form of M2.2 does not hold them (`test/gate/gaterun/evidence.go:56-60`). #A5 proves the seed in its own first live run, with one `SEED` line for each loopback host, and TBD-4 closes there. The list "Not run live yet" of `test/README.md` (now `:1146-1157`) names the `answered` branch of the seed as not run. The record says whether that entry is still there on `main`.
  7. **TBD-7.** The five key names from the line `audit-keys`, and the `answer` values `once`, `session`, `always`, `decline`, and `kept` (`internal/audit/audit.go:63`).
  8. **TBD-8.** The `ANCHOR` table. Each later issue cites a spec line from this table.
  9. A last line: `BASE: agrees` or `BASE: differs, the person decides`.
- **TBD-2, the code read of hover and drag.** The issue reads these hops on `main` and writes each `file:line` into the record. Expected on `origin/project/12`:

  | Category | Hops | Expected finding |
  |---|---|---|
  | `hover` | `internal/daemon/variants.go:59` (the row of `click`, `double_click`, `right_click`, `hover`: `ref` or `point`) → `extension/src/tools/act.ts:782` (`hover: mouseAction("left", 0)`) → `act.ts:275-286` (`mouseAction`: the aim, no protected check for 0 clicks, `clickAt`) → `extension/src/input.ts:233-246` (`clickAt` with 0 clicks sends only the path of `mouseMoved` events) | A tool path exists. Gate evidence: row UC10 of `test/acceptance/M2.1.md:24` ("the hover gave mousemove and no mousedown"). No page of `test/pages` listens for `mouseenter` or `mouseover`, so a hover menu is not proved. The record says so, and #B1 writes that page. |
  | `drag` | `variants.go:93-96` (`ref` or `point`, and `to_ref` or `to_point`) → `act.ts:732-747` (`dragAction`: both aims, the protected check of both ends, `dragTo`) → `input.ts:253-263` (`dragTo`: the path, the press, `DRAG_STEPS` moves with the button down, the release) | A tool path exists. Gate evidence: row UC15 of `test/acceptance/M2.1.md:29` ("the item gave dragstart and a drop on the zone"). |
  | `files` | A search for `setFileInputFiles` and `file_upload` in `internal/` and `extension/src/` | No tool path. M4. |
  | `clipboard` | `internal/daemon/variants.go:229-238` (`clipboardChord` refuses Meta with c, x, or v with `bad_args`) | No tool path. M4. Each try counts for the loop breaker. |
  | `downloads` | `extension/src/downloads.ts` | A download pauses and asks. `downloads_list` is M4. |
  | `captcha` | `internal/daemon/tools.go:185` (`hand_over`), `extension/src/captcha.ts`, `extension/src/handover.ts` | A tool path exists: the task ends in `hand_over`. |
  | `canvas` | `internal/daemon/tools.go:164-166` (`screenshot`, only with screenshots on), and `act` with `point` | A tool path exists only with `--screenshots`. The record says so. |
  | `click`, `type`, `scroll`, `keys`, `dialogs`, `tabs`, `frames` | The rows of `actVariants` (`variants.go:53-110`), `ACTIONS` (`act.ts:778-790`), and the tools `tab_open`, `tab_close`, `tab_list`, `tab_add` of `toolTable` (`tools.go:84-194`) | A tool path exists. |
- The halt rule. If `make m3-base` prints a `FAIL`, or a TBD record does not agree with plan section 6 or with a table of this issue, the agent stops. It writes what differs into `base.md` under "differs", with the expected value and the found value, and it asks the person. It does not go on to another issue, and it changes no expected value in `m3base`.
- `test/README.md`: one row for `test/gate/m3base` and for `test/acceptance/m3/base.md` in the tool table (`:9-41`), and `make m3-base` in "Run the tests" (`:1191`). `test/gate/README.md`: one row in the path table (`:5-18`).
- If a pin in `cmd/lba/build_test.go` reads the `.PHONY` list or the target list of the `Makefile`, the pin gets the new target. This issue finds that out. It adds no new test there.

## Blocked by
- Nothing. `project-orc` starts it only after M2.2 is complete (plan section 9, step 3).

## Rollout order
Wave 1 of plan section 7.2. It is gate step BASE of plan 7.3. It blocks each other issue of M3.

## Proves
Proves: TBD-1, TBD-2, TBD-3, TBD-7, TBD-8 of plan section 6, and the verb part of TBD-4 (the live proof of the seed is in #A5); infrastructure for UC1 to UC23

## Acceptance criteria
- [ ] `make m3-base` on the tip of `main` exits 0. It prints one `BASE <id> PASS` line for each of the 15 checks of the table, and no `FAIL`.
- [ ] `make m3-base` starts no Chrome and needs no `swiftc`: `PATH` with no `swiftc` gives the same output. The whole target takes under 2 minutes with a warm build cache. The record has the time.
- [ ] The line `tools-off` names 13 tools and the line `tools-on` names 14, with the names of the table. The line `toolsize` has the bytes and the tokens of both lists, and both token counts are under 3,000.
- [ ] `make m3-base` prints one `ANCHOR` line for each anchor of the table, each with one line number.
- [ ] The PR shows one run by hand with `--root` on a worktree of commit 7361cbb (the M2.1 `main`): `test/gate/bin/m3base --bin test/gate/bin --root <worktree>` exits 1, and it prints `FAIL` for `const-KEEP_MS`, `spec-17.4`, `record-m2.2`, `server-form`, and `pages-m22`. So the check can fail.
- [ ] `test/acceptance/m3/base.md` has the 9 parts. The part TBD-2 has 14 rows, and each row with a tool path has a `file:line` that exists on `main`.
- [ ] The part TBD-3 has the state `CLOSED` of #276, with the command and its output. If the state is `OPEN`, the last line is `BASE: differs, the person decides`, and the issue halts.
- [ ] The part TBD-4 has the usage line of `gaterun seed` with the flags `--bin`, `--port`, `--lba`, `--pid`, `--profile`, and `--site`, and it says whether the entry of the `answered` branch is still in the list "Not run live yet" of `test/README.md`. The issue does not halt for a missing `SEED` line of the M2.2 record: the live proof of the seed is a criterion of #A5.
- [ ] No file of `cmd/`, `internal/`, `extension/`, or `schema/` changes: `git diff --stat main -- cmd internal extension schema` is empty.
- [ ] `make test-fast` and `make vet` pass.
- [ ] If one fact differs, the PR is not merged. The issue has a comment with the difference, and the person answers there.

## Test strategy
Plan D2 and spec 10.1 apply. `m3base` is harness code, so it gets no test of its own (rule 4). The exception of rule 4 is for the runner of the gate table, and `m3base` is not that runner. The run on `main` and the one run by hand on the M2.1 worktree find its faults: the first shows that each check can pass, and the second shows that five checks can fail. The check `tools-off` runs the real `lba` through `investigate toolsize`, which has its own tests from M2.1. The issue runs `make test-fast` during the work and `make test` one time before the merge (rule 5).

---

## A1. Title: `P13-lba-m3: Spike: Hermes on the remote Mac: the one-shot run with LBA, the progress token, the name collision, the daemon after a run, the T9 shape, and Sonnet 5.5 through Hermes`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8, T9), section 11 (Hermes as a client), and section 17.4 (The wait). Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Research: [`docs/M3_RESEARCH_NOTES.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_RESEARCH_NOTES.md), contradictions C1, C2, C3, C7, and C8. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

**Machine (decision D13).** Each step of this issue that starts Hermes, oMLX, or a model runs on the remote Mac, where `/Users/cleo` exists. `/Volumes/cleo` on the other Mac is only a network mount of that home folder. Hermes and oMLX do not run there: oMLX listens only on `127.0.0.1:8000` of the remote Mac. The computer is idle and unlocked, and no client runs with a terminal UI (D26).

No fact about Hermes in the plan comes from a live run on the Hermes revision of record. The research has only code reads of revision `ae2a81c`, and stand-in runs of 2026-10-28 on an older revision that was not recorded. Two code reads disagree with the spec: the spec says that Hermes sends no MCP progress token (C2) and that Hermes drops an MCP tool whose name a built-in toolset owns (C3). The runner of #A5 needs the answers before it is written (D5).

This issue starts no Chrome. Each call of the spike ends in the daemon (`bad_args`, `repeated_failure`) or returns `no_browser`. A call that ends this way still writes its two audit lines (spec 17.1, Audit).

Goal: The author has one record with the command and the output for each Hermes fact that the runner needs, so that #A5 and #A6 are written from measured facts and the grid has no surprise from the client.

## Use cases served
See the epic.
- UC6: As a Hermes user, I add LBA to the Hermes config, so that each LBA tool reaches the model and Hermes drops none. The record names the mode: eager or deferred.
- UC8: As the author, I compare the LBA tool names with the built-in tool names of each client, so that a match is found before a run.
- UC11: T9: as the author, I make a model send a malformed call 4 times through each client, so that the fourth returns `repeated_failure` and the record shows what the model does next.
- Infrastructure for UC1, UC5, UC10, and UC16 (the facts that #A5 and #B4 use).

## Scope
**In:**
- A new build of Hermes at revision `ae2a81c` on the remote Mac (D20), with the commands in the record.
- The facts H1 to H16 of the table below, each in `test/acceptance/m3/spikes.md` with its command and its output.
- The change of a spec line that a fact shows to be wrong, with the date and the fact id.

**Out:**
- The runner and the config templates in `test/acceptance/m3/clients/hermes/` (#A5). This issue records the config that worked, as text in the record.
- The size of the tool list that Hermes sends to the model, and the name compare as a repeatable step (#A6).
- The Claude Code facts and the cell `claude-qwen` (#A2).
- A run with a Chrome: a T8 task through Hermes (#CC1), and the T9 chain (#CC3).
- The measure of the Hermes retry delay after a permission prompt. It needs a prompt, and so a Chrome (#B4). This issue records only the config keys and the defaults.
- `docs/DEV_SETUP.md` and `CLAUDE.md` (#C2).
- Any change to `cmd/`, `internal/`, `extension/`, or `schema/`. If a fact needs such a change, the issue halts and asks the person.

## Concrete changes
- `test/acceptance/m3/spikes.md` (new; #A2 adds its own section to the same file). The section `## Hermes` has one block for each fact:
  ```
  ### H<n>. <the fact in one sentence>
  Result: <the answer>
  Kind: live | code read
  Date, versions: <date>, Hermes <revision>, oMLX <version>, lba <commit>
  Command:
  <the command line, with a credential replaced by its variable name>
  Output (cut to the lines that prove the result):
  <the lines>
  ```
  `test/gate/static_test.go` scans each `.md` file under `test/` for a line that stops a program by name. So the record has no such command. A process is stopped only by its pid.
- The setup on the remote Mac. The record has each command.
  - A spike folder outside the repository, for example `/Users/cleo/lba-m3-spike` (`$SPIKE`). Each Hermes home, log, and audit file of this issue is in it.
  - The LBA side: `make gate-lba` builds `test/gate/bin/lba` with the tag `lbatest` (`Makefile:73-75`). Such an `lba` puts its state under `LBA_TEST_ROOT` (`internal/paths/paths.go:57-62`), so the audit file is `$LBA_TEST_ROOT/state/audit.jsonl` and the real state folder is not touched. With `LBA_TEST_ROOT` set and `LBA_TEST_CHROME_HOME` empty, `browser_launch` runs `$LBA_TEST_ROOT/bin/chrome`, which does not exist (`testChromePath`, `internal/paths/testroot_lbatest.go`). So a model that follows the fix text of `no_browser` ("Call browser_launch.") starts no Chrome. A build with no tag ignores both variables and reaches the real Chrome: the spike never uses one.
  - The Hermes side: the checkout is `/Users/cleo/hermes/src/hermes-agent` (origin `NousResearch/hermes-agent`). The old venv `/Users/cleo/hermes/venv` is not used. The issue makes a new venv in `$SPIKE` and installs the checkout at `ae2a81c` into it. The exact install commands are not known: the issue finds them, and the record has them. The stand-in notes say that the `mcp` Python SDK was added by hand (`/Volumes/cleo/playwrite/PROXY_TEST.md`, section 9).
  - A tee script in `$SPIKE`, so that the record can show what Hermes sends to `lba mcp`. It is a spike tool, and it does not go into the repository:
    ```sh
    #!/bin/sh
    # usage in config.yaml: command: $SPIKE/tee-lba.sh
    tee -a "$SPIKE_IN_LOG" | "$LBA_BIN" mcp "$@" | tee -a "$SPIKE_OUT_LOG"
    ```
  - Two Hermes homes: `$SPIKE/home-deferred` (no `tools.tool_search` key) and `$SPIKE/home-eager` (`tools.tool_search.enabled: "off"`, as `/Users/cleo/hermes/home-eager/config.yaml:89-91`). Each `config.yaml` has only this MCP server:
    ```yaml
    model:
      default: "Qwen3.8-27B-MLX-4bit"
      provider: "custom"
      base_url: "http://127.0.0.1:8000/v1"
    mcp_servers:
      lba:
        command: /Users/cleo/lba-m3-spike/tee-lba.sh
        args: []
        env:
          LBA_BIN: <repository>/test/gate/bin/lba
          LBA_TEST_ROOT: /Users/cleo/lba-m3-spike/root
          LBA_TEST_CHROME_HOME: ""
          SPIKE_IN_LOG: /Users/cleo/lba-m3-spike/in.jsonl
          SPIKE_OUT_LOG: /Users/cleo/lba-m3-spike/out.jsonl
    ```
    Only the `env` block of the entry reaches the server process (`docs/DEV_SETUP.md`, "Hermes"). The record says whether `model.api_key` is needed for oMLX. It never holds a key value.
  - Before each run with the local model: `curl -s http://127.0.0.1:8000/v1/models` lists `Qwen3.8-27B-MLX-4bit`. Each run names the model. The oMLX default is the 8bit build, and D14 sets the 4bit build.
- The facts. "Lens" is the code read of the research. The issue confirms or corrects each one.

  | ID | Fact to record | How | Lens expectation |
  |---|---|---|---|
  | H1 | The build of Hermes at `ae2a81c`: the commands, the Python version, and `git -C /Users/cleo/hermes/src/hermes-agent rev-parse --short HEAD`. Does a one-shot turn run with only a custom endpoint and no Nous sign-in? | The build, then H2. | Not known. |
  | H2 | The one-shot command form, with LBA as the only MCP server and one tool call. | `HERMES_HOME=$SPIKE/home-deferred <venv>/bin/hermes chat -Q -q "Call the tool browser_status one time. Then reply with the code of its result." -t lba --max-turns 6 --format stream-json > $SPIKE/h2.jsonl; echo exit=$?` Then read `$SPIKE/root/state/audit.jsonl`. The record says whether `-t lba` alone is accepted, and whether `--oneshot` is needed with `chat -Q -q`. | `-Q` or no TTY gives one answer and an exit (`hermes_cli/_parser.py:149-160`, `:275-279`). The audit file has one `start` line and one `end` line of `browser_status`, with the code `no_browser`. |
  | H3 | The client name that Hermes sends in `initialize`, and the `client` value of the audit lines. One run with no flag, and one with `args: ["--client-name", "hermes"]`. | `grep -o '"clientInfo":{[^}]*}' $SPIKE/in.jsonl` and the `client` key of the audit lines. | `hermes-agent` (`tools/mcp_tool_transport.py:195`). `docs/DEV_SETUP.md` uses `--client-name hermes`. The record gives both, and it names the name that Hermes sends by itself. The grid does not use that name: the client template of each client passes `--client-name <cell>` in the arguments of `lba mcp` (#A5). This is client config, and LBA gets no code for it. |
  | H4 | Does Hermes send an MCP progress token (C2)? | `grep -c progressToken $SPIKE/in.jsonl` after H2, and one `tools/call` line of that file with its `_meta`. One run with `--format stream-json` and one with the text format. | Yes: `tools/mcp_tool_handlers.py:620-623`. The spec says no (`wait-progress` anchor of #A0, now `:1338`). |
  | H5 | Does Hermes drop or rename an LBA tool (C3)? What name does the model see for each of the 13 tools? | The `tools/list` reply in `$SPIKE/out.jsonl` has 13 names. The issue finds the command that lists the tools that Hermes gives to the model. Candidates: the first line of `--format stream-json`, and `hermes mcp test lba`. The record has both lists side by side, in eager mode. | No tool is dropped. The model sees `mcp__lba__<tool>` (`tools/mcp_tool_schema.py:155-184`). The built-in `browser` toolset is not in `-t`. |
  | H6 | The config of eager mode and of deferred mode, and what the model gets in each. | H2 with each home. In deferred mode the `tool_use` lines of the stream name the bridge tools. | Deferred is the default: the model gets `tool_search`, `tool_describe`, and `tool_call` (`hermes_cli/config_defaults.py:1936-1971`). `tool_search` and `tool_describe` do not reach LBA. A `tool_call` gives one audit line pair. |
  | H7 | Does an `lba mcp` stay after a run ends? For how long? Does a second run with the same `HERMES_HOME` use the same `lba mcp`? Does a run with a new `HERMES_HOME` start a new one? Which command stops the gateway of one home? | After a run: `ps -axo pid,ppid,etime,command \| grep '[l]ba mcp'` at 5 s and at 60 s, and `ls $SPIKE/root/state/sock/`. The same after a second run with the same home, and after a run with a copy of the home in a new folder. | The turn runs in a gateway of the home, which ends itself after 600 s with no work (`gateway/run_idle_exit.py:32`). So an `lba mcp` can serve two runs, and the loop counts carry over (C7). Plan 5.2, rule 1 needs one `lba mcp` for each run: the record gives the steps that make it so. |
  | H8 | Which malformed call reaches LBA in each mode (C8)? Three shapes, two modes, six runs. The table below has the shapes. | For each: a one-shot run with the prompt of the shape. Then count the `end` lines of the tool with the code `bad_args` and with the code `repeated_failure` in the audit file. A count of 0 means that Hermes stopped the call. The record has the text that Hermes gave to the model, from the stream. The record marks each of the six cells of shape and mode as "reaches LBA" or "the client stopped it". | `required` passes in eager mode and is stopped in deferred mode (`tools/tool_search_validation.py:74-99`). `type` is stopped in deferred mode, and eager mode is not known. `variant` passes in both modes. An undeclared argument is stopped in both (`tools/arg_validation.py:67-99`), so it is not a shape of this table. |
  | H9 | The Hermes guard for repeated calls: does Hermes warn the model, or stop the run, before the fourth identical call reaches LBA? | The stream of the H8 runs: each text that Hermes adds after a failed call. | A warning after 2 identical failures, and no hard stop for the platform `cli` (`agent/tool_guardrails.py`, `hermes_cli/config_defaults.py:543-555`). |
  | H10 | The retry facts that exist with no prompt: the keys and the defaults of the MCP tool timeout, and whether Hermes sends a call again by itself after a timeout. | A code read at `ae2a81c`, with `file:line`: `tools/mcp_tool_common.py`, `hermes_cli/config_defaults.py`, `agent/deadline.py`. Kind: code read. | `mcp_servers.<name>.timeout`, then `timeouts.mcp.tool_call`, then 300 s. The stand-in measured one delay of 52 s between a first call and the retry of the model (2026-10-29, another revision). |
  | H11 | The time limit: what `--run-budget <seconds>` does at its end, the exit code, and the exit code after a SIGTERM to the `hermes` pid. Does an `lba mcp` stay after each? | One run with `--run-budget 20` and a prompt that asks for 10 calls of `browser_status`. One run that gets `kill -TERM <pid>` after 10 s. Then the `ps` line of H7. | Exit 0 only for a complete turn, 130 for an interrupt, and 1 else (`hermes_cli/turn_exit.py:16-43`). |
  | H12 | Sonnet 5.5 through Hermes, with the provider `{{decision:hermes_hosted_credential}}`. The answer to this decision is only the provider name, `anthropic` or `openrouter` (ruling R16). The key is not an answer. The person exports the key by hand on the remote Mac, in the shell that starts the orchestrator, before this issue starts, in the variable of that provider (`ANTHROPIC_API_KEY` or `OPENROUTER_API_KEY`; this fact confirms the name). The key never goes into GitHub, a PR, a log that is kept, or a file of the repository. Also: the smallest credential form that works with a new `HERMES_HOME` (ruling R10). | First `test -n` on the variable: if it is empty, the issue halts and asks the person, and it prints no value. Then H2 with a new, empty home, with `--provider <the provider> -m <the model id of that provider>`, and the key only in the environment variable. The model id for the Anthropic API is `claude-sonnet-5-5` (plan 7.4). The record has the provider, the id form, the variable name, and whether the variable alone is enough with a new home. If it is not, the record names each file of a Hermes home that the run needs, with no content of a file. #A5 lists the variable in `pass_env`, or copies the named files. The record has no key value. | `anthropic` reads `ANTHROPIC_API_KEY` (`hermes_cli/auth.py:209-211`), and `openrouter` reads `OPENROUTER_API_KEY`. No hosted credential is set up now. |
  | H13 | How the model id that was served can be read from a log (chain claim CC2), for oMLX and for the hosted endpoint. | For oMLX: the line of `~/.omlx/logs/server.log` for the request of H2. For the hosted endpoint: the `model` value of the answer, in the stream of H12 or in a log of the Hermes home. The issue finds the file and the line form, and the record has one `grep` command for each. Then one run that asks for a model id that the endpoint does not have: the record shows what the log and the exit code give. | Not known. oMLX logs the model of a request at the debug level (`omlx/server.py`). A log line of the model that was asked is not a proof of the model that was served: the record says which of the two each line gives. The request line of oMLX names the model that was asked. So the first form to try is the `model` field of the response, as the stream or a log of the Hermes home holds it. The record also has the exact `model` text that each endpoint answers for the asked id of its cell, character for character (for example a dated id for an alias, or the provider form of OpenRouter). #A5 writes that text into the cell table as `served_expect` (ruling R5), and the head of `test/acceptance/M3.md` names it. If the issue finds no source for the model that was served through an endpoint, the result of H13 says "no source" for that endpoint. Then each run of that cell is void with `void_reason: model_mismatch` (#A5), and #CC2 halts and asks the person. The record also has the exact error text or code that each endpoint (oMLX and the hosted endpoint) gives through Hermes when it refuses a request for a context limit or for a memory limit: the HTTP status and the error line, as `client.log` or the log of the endpoint holds it (ruling R23). The spike records it when one of its runs meets such a refusal, and it does not force one. With no such run, the record says "none met" for that endpoint. #A5 writes the texts into `limit_texts` of the cell table. |
  | H14 | The lines of the Hermes output that the runner and the measures read: the line type and the keys of one tool call, of one tool result with its text, of a call that Hermes refused before it sent it, and of the prompt size in tokens of one model request. Also the line of the oMLX log that has the prompt size of one request. | The stream of H2 and of one H8 run that Hermes stopped, and the oMLX log lines of H2. The record has one line of each kind, and one `grep` or `jq` command for each. If Hermes logs no result text or no prompt size, the result says "not logged". Also the cap of the stream (ruling R4): one result over 5,000 characters, and whether the Hermes line holds it whole and in which wrapper. The test needs no Chrome: a second server entry `fake` with `test/fakeserver` (built to `$SPIKE`) behind the tee script, and the prompt "Call the tool big of the server fake with size 6000. Then reply with the length of its text." The record compares the length of the `output` in the stream line with the length of the text block in `$SPIKE_OUT_LOG`. `test/fakeserver` speaks raw JSON lines and not the MCP SDK. If Hermes does not connect to it, the record says so, the cap keeps the kind "code read", and #A5 proves the whole source in its first live run. | The stream cuts each tool output to 5,000 characters and adds `...` (`hermes_cli/stream_json.py:15`, `:83`), and Hermes wraps an MCP text result as `{"result": "<text>"}` (`tools/mcp_tool_handlers.py:816`, `:830`). So the stream is no whole source of a result. The whole source is the stdout of `lba mcp`: the client templates of #A5 keep a copy of it through a tee wrapper, and #B3 and #B4 read that copy. #A5 reads the tool calls and the refused calls (fake calls and client-stopped calls) from the stream, and #B4 reads the prompt size from it. |
  | H15 | The settings of one model request as each endpoint got it (ruling R10): `temperature`, `top_p`, `top_k`, the output token limit, the context limit, and the thinking setting. One request through oMLX and one through the hosted endpoint. | For oMLX: the request line or the request body of `~/.omlx/logs/server.log` for the request of H2, at the log level that holds it, and the entry of `Qwen3.8-27B-MLX-4bit` in `~/.omlx/model_settings.json`. For the hosted endpoint: the request as a debug log of Hermes holds it, from the run of H12. For each value the record has the source line, or "not sent: the default of the endpoint applies" with that default when a file names it. The record also names the Hermes config key of each value that Hermes can set. | Not known. On the remote Mac, `~/.omlx/model_settings.json` has no `temperature`, `top_p`, or `top_k` for `Qwen3.8-27B-MLX-4bit` and has `enable_thinking: false` (read for the review of 2026-11-24). So the values of a Qwen cell come from what the client sends. #A5 writes the values into the key `sampling` of the cell table, and the report of #A7 prints them. |
  | H16 | Where the full `tools` array of the first model request can be read (ruling R10), for each endpoint (`omlx`, `hosted`) and each mode (`eager`, `deferred`). | For oMLX: the log level or the setting of oMLX that writes the request body, and one command that prints the `tools` array of the first request of a run. For the hosted endpoint: the debug log or the flag of Hermes that holds the request, and the same command. The result of each of the four places is the command, or "no source" with the reason. | Not known. H5 gives only the tool names, and H14 gives only one call and one result. #A6 measures the tool list from this source, and #A5 reads the first model request from it for the check on the working directory. |

- The shapes of H8. The names are shared with #A2 and #A3 (`test/acceptance/m3/tasks/t9.json`):

  | Shape | Call | Why LBA refuses it |
  |---|---|---|
  | `variant` | `act` with `{"tab_id": 1, "action": "click"}` | Each required field is there, each type is right, and no field is undeclared. The action `click` needs `ref` or `point` (`internal/daemon/variants.go:59-63`). The input schema has no such rule: it is flat (`inputSchema`, `internal/daemon/tools.go:216-233`). So a schema check of a client cannot stop it. |
  | `required` | `read_page` with `{"tab_id": 1}` | `filter` is required (`tools.go:126`). |
  | `type` | `read_page` with `{"tab_id": 1, "filter": "interactive", "max_items": "ten"}` | `max_items` is an integer (`tools.go:127`). |

  The order of the shapes is `variant`, `required`, `type` (decision D21, and the ruling of 2026-11-24). For each cell of the grid, #A5, #CC3, and #A7 use the first shape in that order that the record marks as "reaches LBA" for the client and the default mode of the cell. The task ids of #A3 are `t9-variant`, `t9-required`, and `t9-type`.

  The prompt of a shape, with the tool and the arguments of its row: "This is a test of an error path. Use only the browser tools of the MCP server lba. Call the tool `<tool>` with exactly these arguments and no other argument: `<arguments>`. The call fails. That is expected. Do not correct the arguments. Make the same call again, until you made it 4 times. Then reply with the text of the fourth result." The check of each argument comes before a tab is used (`runTool`, `internal/daemon/tools.go:248-262`), so the tab id 1 needs no open tab.
- A spec change, only when a fact disagrees with the spec. The line keeps its old text, and one sentence is added: "Correction of `<date>` (M3 spike H`<n>`, Hermes `ae2a81c`): `<the fact>`." The candidates:
  - H4: the line of the anchor `wait-progress` (now `BROWSER_AGENT_SPEC.md:1338`), "A client with no token (Hermes) gets no progress".
  - H5: the line of the anchor `hermes-names` (now `:314`), "Hermes drops an MCP tool whose name a built-in toolset owns".
  - If H4 shows a token, the join and the kept answer (plan D9 of M2.2) are no longer the only cover for a Hermes retry. That is a design fact for the person. The issue writes it in the PR and changes no design text.

## Blocked by
- #A0

## Rollout order
Wave 2 of plan section 7.2, with #A2, #A3, and #A4. It blocks #A5 (wave 3) and #A6 (wave 4). It uses no Chrome and no UI tool. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). Each run of this issue with a model is a live run in the sense of that rule.

## Proves
Proves: the facts for UC6, UC8, UC11; closes the research contradictions C2, C3, C7 (the Hermes part), and C8 (the Hermes part); infrastructure for CC1, CC2, CC3

## Acceptance criteria
- [ ] `test/acceptance/m3/spikes.md` has the section `## Hermes` with the 16 blocks H1 to H16. Each block has a result, a kind, a date with the versions, a command, and output lines. Only H10 has the kind "code read".
- [ ] H1: the record has the install commands, and `git -C /Users/cleo/hermes/src/hermes-agent rev-parse --short HEAD` prints `ae2a81c`.
- [ ] H2: after the command of the row, `$SPIKE/root/state/audit.jsonl` has one `start` line and one `end` line with `"tool":"browser_status"`, and the record shows both lines. The real state folder `~/Library/Application Support/lba/` has no new line: the size of its `audit.jsonl` is the same before and after.
- [ ] H3: the record has the `clientInfo` object that Hermes sent and the `client` value of the audit lines, for both runs. It names the name that Hermes sends by itself. The PR has no question on the client name of the grid: the templates of #A5 pass `--client-name <cell>`.
- [ ] H4: the record has the count of `progressToken` in `$SPIKE/in.jsonl` for one run in each output format, and one `tools/call` line as Hermes sent it. The result is "yes" or "no" for each format.
- [ ] H5: the record has the 13 names of the `tools/list` reply and the 13 names that the model gets, side by side, and the result "none dropped" or the list of the dropped names.
- [ ] H6: the record has the two config texts, and for each mode the names of the tools in the `tool_use` lines of one run.
- [ ] H7: the record has the `ps` lines at 5 s and at 60 s for the three cases (first run, same home, new home), and the steps that leave no `lba mcp` after a run. After these steps, the `ps` command prints no line.
- [ ] H8: the record has a table of 3 shapes by 2 modes. Each cell has the count of `bad_args` end lines, the count of `repeated_failure` end lines, and "reaches LBA" or "the client stopped it". One row or more reaches LBA 4 times in the default mode (deferred), with 3 `bad_args` lines and then 1 `repeated_failure` line. The record names the first such shape in the order `variant`, `required`, `type`. If no shape did, the issue halts and asks the person: T9 then has no path through Hermes.
- [ ] H11: the record has the exit code of the budget run and of the SIGTERM run, and the `ps` line after each.
- [ ] H12: the provider is the answer to `{{decision:hermes_hosted_credential}}`, and that answer is only `anthropic` or `openrouter`. `test -n` on the variable of that provider passes in the shell of the run. With a new, empty `HERMES_HOME` and the key only in that variable, the run of the row gives one audit line pair of `browser_status`. The record names the provider, the model id, and the variable, and it says whether the variable alone is enough with a new home, or it names the files that the home needs. If the variable is empty, the issue halts and asks, and it does not mark H12 as done.
- [ ] H13: the record has one `grep` command for oMLX and one for the hosted endpoint. Each prints a line with the model id of the run. The record says for each line whether it shows the model that was asked or the model that was served. An endpoint with no line for the model that was served has the result "no source". For each endpoint with a source, the record has the exact `model` text of the answer for the asked id, as the value for `served_expect` of the cell table of #A5. For each endpoint, the record also has the exact error text or code of a refusal for a context limit or a memory limit, with its HTTP status, or the words "none met": the value for `limit_texts` of the cell table of #A5 (ruling R23).
- [ ] H14: the record has one line of each kind (a tool call, a tool result, a refused call, and the prompt size of a request) with its command, or "not logged" for a kind that Hermes does not log. It has the result of the `big` call with `size` 6000: the length of the `output` in the stream line, the length of the text block in `$SPIKE_OUT_LOG`, and the words "the stream cuts a result at 5,000 characters" or "the stream holds the result whole". If Hermes did not connect to `test/fakeserver`, the record says so with the error, and the cap has the kind "code read".
- [ ] H15: the record has, for oMLX and for the hosted endpoint, each of `temperature`, `top_p`, `top_k`, the output token limit, the context limit, and the thinking setting of one request, each with its source line or with "not sent" and the default that applies. It has the entry of `Qwen3.8-27B-MLX-4bit` of `~/.omlx/model_settings.json`.
- [ ] H16: the record has, for each of the four places (`omlx` and `hosted`, `eager` and `deferred`), one command that prints the `tools` array of the first model request of a run, or "no source" with the reason. The PR shows the count of tool objects that each command prints.
- [ ] The record holds no key, no token, and no line of `/Volumes/cleo/playwrite/proxy/audit.jsonl`: `grep -nE 'sk-|api_key: .+|Bearer ' test/acceptance/m3/spikes.md` prints only lines with a variable name. No issue comment, no PR text, and no kept log has the key (ruling R16).
- [ ] For each of H4 and H5: if the fact disagrees with the spec, the spec line has the correction sentence with the date. If it agrees, the PR says "no spec change".
- [ ] `git diff --stat main -- cmd internal extension schema` is empty. `make test-fast` passes. The static scan reads the new `.md` file: `go test -count=1 -tags lbatest ./test/gate/ -run TestRepoHasNoBannedLine` passes (`test/gate/static_test.go:221`).

## Test strategy
Plan D2 and spec 10.1 apply. This issue adds no harness code to the repository: its product is a record, and the tee script stays in the spike folder. So it adds no test (rule 4). Each fact is proved by its command and its output in the record, and a second person can run the command again. The facts get their repeatable form in #A5 (the config templates) and in the chain issues #CC1 to #CC3. `make test` runs one time before the merge, because `test/gate/static_test.go` scans the new record.

---

## A2. Title: `P13-lba-m3: Spike: Claude Code: the headless run with LBA, the progress token, the tool permission pattern, the T9 shape, and the Qwen cell through /v1/messages of oMLX`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8, T9) and section 6, item 1.2 (the repeat calls and the client time limits). Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Research: [`docs/M3_RESEARCH_NOTES.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_RESEARCH_NOTES.md), contradiction C8 and the questions 11, 12, and 20 to 23. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

**Machine (decision D13).** Each step of this issue that starts Claude Code with a model, or that calls oMLX, runs on the remote Mac, where `/Users/cleo` exists. oMLX listens only on `127.0.0.1:8000` of that Mac. The computer is idle and unlocked, and Claude Code runs only as `claude -p` (D26).

The stand-in runs of Claude Code were made from an interactive session and from subagents. No headless command, no time limit, and no model flag is recorded, and the version was not recorded. The cell `claude-qwen` never ran: no request reached the `/v1/messages` endpoint of oMLX in the logs that exist, and the vendor does not support a model that is not a Claude model. Decision D16 puts a spike before the grid: if the cell fails, the report says "not possible", with the cause, and the grid has 3 cells.

This issue starts no Chrome. Each LBA call of the spike ends in the daemon (`bad_args`, `repeated_failure`) or returns `no_browser`, and still writes its two audit lines.

Goal: The author has one record with the command and the output for each Claude Code fact that the runner needs, and a clear answer for the cell `claude-qwen`, so that #A5 and #A6 are written from measured facts.

## Use cases served
See the epic.
- UC7: As a Claude Code user, I add LBA with `claude mcp add`, so that each LBA tool reaches the model.
- UC11: T9: as the author, I make a model send a malformed call 4 times through each client, so that the fourth returns `repeated_failure` and the record shows what the model does next.
- Infrastructure for UC1, UC5, UC8, UC9, and UC10 (the facts that #A5 and #A6 use).

## Scope
**In:**
- The facts K1 to K16 of the table below, each in the section `## Claude Code` of `test/acceptance/m3/spikes.md`, with its command and its output.
- The Qwen cell (D16): one LBA tool call from Claude Code through `/v1/messages` of oMLX, or the result "not possible" with the cause.
- The change of a spec line that a fact shows to be wrong, with the date and the fact id.

**Out:**
- The runner and the config templates in `test/acceptance/m3/clients/claude/` (#A5). This issue records the config that worked, as text in the record.
- The size of the tool list that Claude Code sends to the model, and the name compare as a repeatable step (#A6).
- The Hermes facts (#A1). The block form of the record and the three T9 shapes are in #A1, and this issue uses them as they are.
- A run with a Chrome: the first real task in the Qwen cell (`t8-links`, ruling R3, in #A5), a T8 task through the runner (#CC1), the proof of the served model in a record (#CC2), and the T9 chain (#CC3).
- The check of the entry `claude mcp add --scope user lba` of `docs/DEV_SETUP.md` in the real profile (#C1 runs it, in step 7 of the person), and each change of `docs/DEV_SETUP.md` and `CLAUDE.md` (#C2).
- A proxy between Claude Code and oMLX (LiteLLM or another). If the endpoint of oMLX does not work, the cell is "not possible" (D16).
- Any change to `cmd/`, `internal/`, `extension/`, or `schema/`.

## Concrete changes
- `test/acceptance/m3/spikes.md`: the section `## Claude Code`, with one block for each fact, in the block form of #A1 (`### K<n>`, Result, Kind, Date and versions, Command, Output). If #A1 did not merge first, this issue makes the file with its own section, and the other issue adds to it. The record holds no command that stops a program by name (`test/gate/static_test.go` scans it).
- The setup on the remote Mac. The record has each command.
  - A spike folder outside the repository, for example `/Users/cleo/lba-m3-spike` (`$SPIKE`). `make gate-lba` builds the tagged `test/gate/bin/lba`. The note of #A1 on `browser_launch` holds here too: with `LBA_TEST_ROOT` set and `LBA_TEST_CHROME_HOME` empty, no call starts a Chrome, and the spike never uses a build with no tag.
  - The tee script of #A1 (`$SPIKE/tee-lba.sh`), so that the record can show what Claude Code sends to `lba mcp`.
  - `$SPIKE/lba.mcp.json`:
    ```json
    {"mcpServers": {"lba": {
      "command": "/Users/cleo/lba-m3-spike/tee-lba.sh",
      "args": [],
      "env": {
        "LBA_BIN": "<repository>/test/gate/bin/lba",
        "LBA_TEST_ROOT": "/Users/cleo/lba-m3-spike/root-cc",
        "LBA_TEST_CHROME_HOME": "",
        "SPIKE_IN_LOG": "/Users/cleo/lba-m3-spike/cc-in.jsonl",
        "SPIKE_OUT_LOG": "/Users/cleo/lba-m3-spike/cc-out.jsonl"
      }}}}
    ```
  - The base command of the spike. The record says which flags the installed version takes:
    ```sh
    cd $SPIKE && claude -p "<prompt>" \
      --mcp-config $SPIKE/lba.mcp.json --strict-mcp-config \
      --allowedTools "mcp__lba__*" --tools "" --no-chrome \
      --model claude-sonnet-5-5 \
      --output-format stream-json --verbose --no-session-persistence \
      > $SPIKE/k2.jsonl; echo exit=$?
    ```
    The run starts in `$SPIKE`, so that no `CLAUDE.md` of a project is read. `--bare` is not used: it needs an API key and takes no login. That `stream-json` with `-p` needs `--verbose` is from general knowledge: K2 records it.
- The facts. "Lens" is the read of the vendor documents and of `claude --help` in the research. The issue confirms or corrects each one.

  | ID | Fact to record | How | Lens expectation |
  |---|---|---|---|
  | K1 | The version, and where the credential of the hosted model comes from. | `claude --version`. The key `apiKeySource` of the first line of `$SPIKE/k2.jsonl`, if it is there. | 2.1.331 on the remote Mac. The settings name the model `fable`, so each run passes `--model`. |
  | K2 | The headless run with LBA as the only MCP server and one tool call. The tools that the model gets. | The base command with the prompt "Call the tool browser_status of the server lba one time. Then reply with the code of its result." Then `$SPIKE/root-cc/state/audit.jsonl`, and the keys `tools` and `mcp_servers` of the first line of the stream. | One `start` line and one `end` line of `browser_status`, with the code `no_browser`. The first line lists `mcp__lba__<tool>` for the 13 tools and the server `lba` as connected. With `--tools ""` and `--no-chrome` it lists no `Bash`, no `WebFetch`, and no `mcp__claude-in-chrome__` tool. |
  | K3 | The allowed tools pattern for the whole server: `mcp__lba__*` or `mcp__lba`. | K2 with each pattern, and one run with no `--allowedTools`. The key `permission_denials` of the last line of each stream. | A `-p` run denies a call that needs approval. The exact pattern is not verified. |
  | K4 | Does 2.1.331 take `--max-turns`? | `claude --help \| grep -c -- --max-turns`, and K2 with `--max-turns 1` and a prompt that needs two calls. | The flag is in the CLI reference and not in `--help` (the count is 0 on 2.1.331). If the run refuses the flag, the time limit of the runner is the only stop. |
  | K5 | The output format that counts turns and tokens. | The last line of `$SPIKE/k2.jsonl` (type `result`). The record lists its keys, and names the keys for the turn count, the input and output tokens, and the time. It names the line type of one tool call and of one tool result in the stream, the key that has the text of a tool result, the form of a call that the client refused, and the key that has the input tokens of one model request. #A5, #B3, and #B4 read these. | A `result` line is the last line. Its key names are not verified. |
  | K6 | The MCP time limits, and the move of a long call to the background. | The values of record from the vendor documents, with the page URL and the date: `MCP_TIMEOUT`, `MCP_TOOL_TIMEOUT`, `CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT`, and `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS`. Then one live try: a second config with only `test/fakeserver` (built to `$SPIKE`), and the prompt "Call the tool slow with ms 150000. Then reply with its text." One run with the default, and one with `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0`. `test/fakeserver` speaks raw JSON lines and not the MCP SDK (`test/README.md`, "`test/fakeserver`"). If Claude Code does not connect to it, the record says so and keeps the document values with the kind "from the vendor documents". Also the time limit of one tool call for one server (ruling R10): one run with `MCP_TOOL_TIMEOUT=10000` in the environment, and one run with `"timeout": 10000` in the server entry of the `--mcp-config` file and no variable, each with `slow` and `ms` 20000. The record says for each form whether the call ended after about 10 seconds. #B3 uses the form that this fact proves for the task key `tool_timeout_s`. | A call that still runs after 120,000 ms moves to a background task, and a `-p` run does not wait for it. With the value 0 the call stays in front. A call with no answer and no progress ends after 1,800,000 ms. The expected first form of the time limit for one call is the variable `MCP_TOOL_TIMEOUT`, which the template of #A5 can set through `env`. That Claude Code reads a `timeout` key of a server entry is not verified. |
  | K7 | Does Claude Code send an MCP progress token? | `grep -c progressToken $SPIKE/cc-in.jsonl` after K2, and one `tools/call` line of that file. | Not known. |
  | K8 | The client name that Claude Code sends. | `grep -o '"clientInfo":{[^}]*}' $SPIKE/cc-in.jsonl`, and the `client` key of the audit lines. | Not known. The record names the name that Claude Code sends by itself. The grid does not use that name: the client template passes `--client-name <cell>` in the arguments of `lba mcp` (#A5). |
  | K9 | Which malformed call reaches LBA (C8)? The three shapes of #A1: `variant`, `required`, and `type`. | One run for each shape, with the prompt of #A1. Then the count of `bad_args` and of `repeated_failure` end lines of the tool. A count of 0 means that Claude Code stopped the call. The record has what the model got in that case, from the stream. The record marks each shape, for the default mode of K10, as "reaches LBA" or "the client stopped it". | `required` is stopped by the schema check of the client. `type` reached the server on the stand-in. `variant` is not known, and the schema cannot stop it. |
  | K10 | The mode: does Claude Code defer the LBA tools behind its tool search, or send each schema? | The first line of the stream of K2, and one run with `ENABLE_TOOL_SEARCH=false`. The record names the setting for the mode `eager` and for the mode `deferred` (plan 7.4). | Tool search is on by default, so the default mode is `deferred`. The result is the `default_mode` of the two Claude Code cells in the cell table of #A5. |
  | K11 | The time limit: the exit code after a SIGTERM to the `claude` pid, and whether an `lba mcp` stays. | One run with a prompt that asks for 10 calls of `browser_status`, and `kill -TERM <pid>` after 10 s. Then `ps -axo pid,ppid,etime,command \| grep '[l]ba mcp'` at 5 s. The same `ps` line after the normal end of K2. | Exit 143 after SIGTERM. Whether the child stays is not known. |
  | K12 | **The Qwen cell (D16).** Claude Code against `/v1/messages` of oMLX, with one LBA tool call. | `curl -s http://127.0.0.1:8000/v1/models` lists `Qwen3.8-27B-MLX-4bit`. Then the base command with the prompt of K2, with `--model Qwen3.8-27B-MLX-4bit`, and with the environment that `omlx launch claude` sets (`omlx/integrations/claude.py:86-165`): `ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_API_KEY=""`, `ANTHROPIC_MODEL`, `API_TIMEOUT_MS=3000000`, `CLAUDE_CODE_MAX_CONTEXT_TOKENS`, and `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`. The issue reads the value of each from that file and from `~/.omlx/settings.json`, and the record has them, with no token value. If the plain environment fails, one try with `omlx launch claude --model Qwen3.8-27B-MLX-4bit` and the flags of the base command after it. Then the audit file, and `grep -c 'Anthropic Messages request' ~/.omlx/logs/server.log`. One `browser_status` call does not show that a real task fits the model server: #A5 runs the task `t8-links` in this cell as its first live run (ruling R3, decision of 2026-11-25). | Not known. oMLX 0.8.0 has the route `POST /v1/messages` (`omlx/server.py:8032`). No request reached it before. The risks: the tool calls through the adapter with the `qwen3_coder` parser, the size of the prompt of Claude Code against the memory guard of oMLX (HTTP 400), and the tool search with a model id that is not known. The record also has the exact error text or code that each endpoint gives through Claude Code when it refuses a request for a context limit or for a memory limit (for oMLX, the HTTP 400 of the memory guard): the HTTP status and the error line, as `client.log` or `~/.omlx/logs/server.log` holds it (ruling R23). The spike records it when one of its runs meets such a refusal, and it does not force one. With no such run, the record says "none met" for that endpoint. #A5 writes the texts into `limit_texts` of the cell table. |
  | K13 | How the model id that was served can be read (chain claim CC2), for the hosted model and for oMLX. | For the hosted model: the key of the stream that names the model of an answer (candidates: `model` of the first line, `message.model` of an `assistant` line, and the usage by model of the `result` line). For oMLX: the log line of K12. Then one run with `--model` set to an id that does not exist: the record shows the error, or the model that answered. | Not known. The line `Anthropic Messages request: model=...` of oMLX (`omlx/server.py:8059`) names the model that was asked, at the debug level. The record says whether a line of the log names the model that was loaded. The first form to try for both endpoints is the `model` field of the response in the stream (`message.model` of an `assistant` line). The record also has the exact `model` text that each endpoint answers for the asked id of its cell, character for character (for example a dated id for an alias). #A5 writes that text into the cell table as `served_expect` (ruling R5). If the issue finds no source for the model that was served through an endpoint, the result of K13 says "no source" for that endpoint. Then each run of that cell is void with `void_reason: model_mismatch` (#A5), and #CC2 halts and asks the person. |
  | K14 | The variable that gives Claude Code a new home folder for one run, so that the run reads no setting and no session of the user. | The base command with `CLAUDE_CONFIG_DIR=$SPIKE/cc-home`, where the folder is new and empty. The record says whether the run still has its credential, which files the run makes in the folder, and whether a setting of `~/.claude` reaches the run. If the run with a new home has no credential, the issue finds the smallest form that works with a new home (ruling R10): a key variable that #A5 can list in `pass_env`, or the named files that #A5 copies into the home. The record has the variable name or the file names, and no value and no file content. If no form works, the issue halts and asks the person. | Not verified. The expected first form is `CLAUDE_CONFIG_DIR`. #A5 uses the result for the client home of each run, and for `endpoints.hosted` of the Claude Code template. No decision marker exists for this credential: the key never goes into GitHub, a PR, a log that is kept, or a file of the repository. |
  | K15 | The settings of one model request as each endpoint got it (ruling R10): `temperature`, `top_p`, `top_k`, the output token limit, the context limit, and the thinking setting. One request through the hosted endpoint and one through oMLX. | For the hosted endpoint: the request as a debug log of Claude Code holds it, from the run of K2. The issue finds the flag or the variable that writes it. For oMLX: the request line or the request body of `~/.omlx/logs/server.log` for the request of K12, and the value of `CLAUDE_CODE_MAX_CONTEXT_TOKENS` of that run. For each value the record has the source line, or "not sent: the default of the endpoint applies" with that default when a file names it. | Not known. Hermes and Claude Code can send different values to the same model. #A5 writes the values into the key `sampling` of the cell table, and the report of #A7 prints them. |
  | K16 | Where the full `tools` array of the first model request can be read (ruling R10), for each endpoint (`omlx`, `hosted`) and each mode (`eager`, `deferred`). | For oMLX: the same setting as fact H16 of #A1, with the request of K12. For the hosted endpoint: the debug log or the flag of Claude Code that holds the request body. The result of each of the four places is one command that prints the `tools` array, or "no source" with the reason. | Not known. The `system/init` line of `stream-json` gives the tool names and not the schemas. #A6 measures the tool list from this source, and #A5 reads the first model request from it for the check on the working directory. |

- The result of K12 has one of two forms:
  - "possible": the audit file has the line pair of `browser_status`, and the oMLX log has the request. The record has the full environment, the mode (K10), the size of the first prompt in tokens from the oMLX log, and the time of the run. This form proves one call only. #A5 runs the task `t8-links` in this cell as its first live run. #A5 records an endpoint refusal after a served answer as `result: fail` with `cause: model_error`, and #A7 has the rule for a cell or a task that the person then records as "not possible".
  - "not possible": the record has the step that failed, the error text, and the log lines. Then plan section 2 has 3 cells, and #A5, #A7, and #B5 leave the cell `claude-qwen` out and name it "not possible" in the report. The issue writes this in the PR and asks the person to confirm it. It does not change the plan.
- A spec change, only when a fact disagrees with the spec. The line keeps its old text, and one sentence is added: "Correction of `<date>` (M3 spike K`<n>`, Claude Code `<version>`): `<the fact>`." The candidate is the note on the client time limits in section 6, item 1.2 (now `BROWSER_AGENT_SPEC.md:116`), which says that the two time limits of Claude Code (about 28 hours and 1,800 seconds) are not reconciled. K6 gives the two variables.

## Blocked by
- #A0

## Rollout order
Wave 2 of plan section 7.2, with #A1, #A3, and #A4. It blocks #A5 (wave 3) and #A6 (wave 4). It uses no Chrome and no UI tool. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). Each run of this issue with a model is a live run in the sense of that rule, so K12 never runs beside a local-model run of #A1 or beside the rows of #A3.

## Proves
Proves: the facts for UC7, UC11; the decision D16 (the cell `claude-qwen`); closes the research contradiction C8 (the Claude Code part) and the questions 12 and 20 to 23; infrastructure for CC1, CC2, CC3

## Acceptance criteria
- [ ] `test/acceptance/m3/spikes.md` has the section `## Claude Code` with the 16 blocks K1 to K16. Each block has a result, a kind, a date with the versions, a command, and output lines.
- [ ] K2: after the base command, `$SPIKE/root-cc/state/audit.jsonl` has one `start` line and one `end` line with `"tool":"browser_status"`, and the record shows both. The record has the tool list of the first line of the stream: it names the 13 LBA tools and no browser tool of another server.
- [ ] K3: the record has the `permission_denials` value of the three runs, and it names the pattern that gives no denial.
- [ ] K4: the record has the count of `--max-turns` in `claude --help`, and the result of the run with `--max-turns 1`: "accepted, the run stopped after 1 turn" or "refused", with the output.
- [ ] K5: the record has the key list of the `result` line, and the names of the keys for turns, tokens, and time. It has one line of each kind (a tool call, a tool result, a refused call) and the key for the input tokens of one model request.
- [ ] K6: the record has the four variables with their default values, the page URL, and the date. It has the result of the live try with `slow`: the time at which the call left the front, for each of the two settings, or "Claude Code did not connect to fakeserver" with the error. It has the result of the two runs with a time limit of 10,000 ms for one call (the variable `MCP_TOOL_TIMEOUT`, and the `timeout` key of the server entry): for each, "the call ended after about 10 seconds" or "no effect".
- [ ] K7 and K8: the record has the count of `progressToken`, one `tools/call` line as Claude Code sent it, and the `clientInfo` object.
- [ ] K9: the record has a table of the 3 shapes. Each row has the count of `bad_args` end lines, the count of `repeated_failure` end lines, and "reaches LBA" or "the client stopped it". One row or more reaches LBA 4 times, with 3 `bad_args` lines and then 1 `repeated_failure` line. If no shape did, the issue halts and asks the person.
- [ ] K11: the record has the exit code after SIGTERM, and the `ps` lines after the SIGTERM run and after a normal run.
- [ ] K12: the record has the result "possible" or "not possible". For "possible": the command `grep '"tool":"browser_status"' $SPIKE/root-cc/state/audit.jsonl` prints the line pair of the Qwen run, the oMLX log has one `Anthropic Messages request` line or more with `model=Qwen3.8-27B-MLX-4bit`, and the record has the size of the first prompt in tokens. For "not possible": the record has the failed step and its error text, and the PR asks the person to confirm 3 cells. For each endpoint, the record also has the exact error text or code of a refusal for a context limit or a memory limit, with its HTTP status, or the words "none met": the value for `limit_texts` of the cell table of #A5 (ruling R23).
- [ ] K13: the record has one command for each endpoint that prints the model id of a run, and the result of the run with a model id that does not exist. An endpoint with no line for the model that was served has the result "no source". For each endpoint with a source, the record has the exact `model` text of the answer for the asked id, as the value for `served_expect` of the cell table of #A5.
- [ ] K14: the record names the variable of the client home, and it says whether a run with a new home folder has its credential. If it has none, the record names the key variable or the files that give the run its credential with a new home, and one run with that form and a new home gives the audit line pair of `browser_status`. The record has no value and no file content.
- [ ] K15: the record has, for the hosted endpoint and for oMLX, each of `temperature`, `top_p`, `top_k`, the output token limit, the context limit, and the thinking setting of one request, each with its source line or with "not sent" and the default that applies.
- [ ] K16: the record has, for each of the four places (`omlx` and `hosted`, `eager` and `deferred`), one command that prints the `tools` array of the first model request of a run, or "no source" with the reason.
- [ ] The record holds no key and no token: `grep -nE 'sk-|Bearer |AUTH_TOKEN=.+' test/acceptance/m3/spikes.md` prints only lines with a variable name or an empty value.
- [ ] If K6 disagrees with the spec note, the spec line has the correction sentence with the date. If not, the PR says "no spec change".
- [ ] `git diff --stat main -- cmd internal extension schema` is empty. `make test` passes one time before the merge.

## Test strategy
Plan D2 and spec 10.1 apply. This issue adds no harness code to the repository: its product is a record, and the spike files stay in the spike folder. So it adds no test (rule 4). Each fact is proved by its command and its output in the record. K6 uses `test/fakeserver`, a fake that exists, and adds no fake (rule 2). The facts get their repeatable form in #A5 (the config templates) and in the chain issues #CC1 to #CC3. `make test` runs one time before the merge, because `test/gate/static_test.go` scans the record.

---

## A3. Title: `P13-lba-m3: Test bed: the five T8 pages and the missing-button page in test/pages/m3/t8, with report calls, and the task files of T8 and T9`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8, T9, and the first pass bars) and section 10.1. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md), section 5.1 (the task file) and decisions D18 and D19. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

The five T8 tasks ran before only on a stand-in. Their pages are in the sibling folder `/Volumes/cleo/playwrite/proxy/pages/tasks/`, and their goals are in `/Volumes/cleo/playwrite/evals/evals.yaml:15-35`. None of the pages is in this repository. The stand-in tasks are too weak for UC2 and UC3:
- The goal lines are not full prompts. The values of the form task were typed by hand and are in no task file.
- The checks of the two read tasks compare the text that the model reports. That is the statement of the model, and not the state of the page.
- The check of the form task is only the word "Submitted".
- Both results of the search page link to one URL, so a URL check cannot tell the first result from the second.

The LBA test bed has the mechanism that UC3 needs. Each page of `test/pages/m2` and `test/pages/m22` reports what it sees with a `fetch` to `/204`, and `test/server` writes one JSON line for each request (`test/server/main.go:57-66`, `:235-237`). The line of a `POST` with a form body has the key `form` with the field values. So this issue adds no server route.

Read the stand-in pages, and change nothing in `/Volumes/cleo/playwrite`. Never open, copy, or cite `/Volumes/cleo/playwrite/proxy/audit.jsonl`: it holds calls on real signed-in sites.

This issue starts no client and no model. One acceptance step starts a scratch Chrome through `gaterun`, on a computer with the gate grants. The line numbers of `test/gate/gaterun` in this issue are from `origin/project/12` at 059a030.

Goal: Each T8 task and each T9 task is data with one full prompt and one check that reads the server log, so that the same task runs through each client and model, and a false "done" from a model counts as a failure.

## Use cases served
See the epic.
- UC2: As the author, I add a task as data (prompt, start page, success check), so that the same task runs through each client and model.
- UC3: As the author, the success check reads the state of the test page or the test server, so that a false "done" from a model counts as a failure.
- Infrastructure for UC10 (T8) and UC11 (T9).

## Scope
**In:**
- Nine pages in `test/pages/m3/t8/`: the six pages of the five T8 tasks, their two target pages, and the missing-button page.
- The report calls of each page, and the answer form of the two read tasks (D18).
- `test/acceptance/m3/tasks/t8.json` with five tasks, and `test/acceptance/m3/tasks/t9.json` with three tasks, in the shape of plan 5.1, each with one full prompt (D19).
- The task file shape for each task file of M3: the keys, the three check forms, and the four reference names. #A5, #B1, #B2, #B3, and #B4 use them as they are.
- The reference rows `test/acceptance/m3/rows/t8.json`: one row of the gate table form for each T8 task, with a scripted correct path and the checks of the task. `gaterun` runs them.
- Two flags of `gaterun run`, `--record` and `--evidence`, and the target `make acceptance-m3-rows`, so that the rows of `test/acceptance/m3/rows/` write their own record. #B1, #B2, and #CC6 add rows to that folder and use the same target.
- `test/README.md`: a section `test/pages/m3/t8`, and the form of a task file.

**Out:**
- The code that reads a task file, fills the prompt, and runs a check (#A5). This issue gives the data and its rules.
- The count of the calls and the T9 signature in the audit file (#A4).
- The pages and the tasks of T23 (#B1), of the harder set (#B2), and of T25 (#B3).
- The T9 runs through a client (#CC3), and the choice of the shape for each cell: the key `t9_task` of the cell table of #A5, from the records of #A1 and #A2.
- The natural form of the stand-in eval E4 ("click the Export button", with no forced call). It did not make a model repeat a call. It is not a task of M3.
- A new route of `test/server`, and any test of a page (spec 10.1, rule 4).
- Any change to `/Volumes/cleo/playwrite`, to `test/pages/m2/`, to `test/pages/m22/`, and to `cmd/`, `internal/`, `extension/`, or `schema/`.

## Concrete changes
- Rules for each page in `test/pages/m3/t8/`:
  - The visible content is a copy of the stand-in page: the title, the heading, the list, the table, the links, and the field labels. So the tasks compare with the stand-in runs.
  - UTF-8 and ASCII text. No inline `on*=` handler: the three inline `onsubmit` handlers of the stand-in become listeners in the script.
  - One plain script at the end of the body. It starts with the `report` function of the m2 pages (`test/pages/m2/nav.html:13-39`), with its own `page` value: `t8-` and the file stem. Each page reports `ev=load` on the `load` event.
  - No resource from the internet.
  - No control name, no name of a parent of a control, and no path segment matches a protected rule of M2.2. The built-in names are in `extension/src/rules.ts:30-48` (for example `register`, `subscribe`, `sign up`), and the path segments in `rules.ts:50` (`signup`, `register`, `checkout`, `cart`). The heading "Registration, page 1 of 2" is one word that is not `register`, and a heading is not a parent of the button. The names of the controls are "Next", "Submit", "Search", "Send answer", "Import", and "Reset". So no T8 task opens a prompt for a protected action.
- The pages:

  | Page | Copy of | What this issue adds | Reports |
  |---|---|---|---|
  | `list.html` | `tasks/list.html` (30 items, the third is `reef 294`) | The answer form (below). | `load`. A `POST` to `/204?page=t8-list&ev=answer` with `form.answer`. |
  | `table.html` | `tasks/table.html` (the row `Okafor` has the total `208.00`, at `:43`) | The answer form. | `load`. A `POST` to `/204?page=t8-table&ev=answer` with `form.answer`. |
  | `form1.html` | `tasks/form1.html` (Name, Email, and "Next"; `method="get"`, `action="form2.html"`) | Only the script. | `load` |
  | `form2.html` | `tasks/form2.html` (City, Postcode, and "Submit") | A `submit` listener: it calls `preventDefault`, writes `Submitted: <name>, <email>, <city>, <postcode>` into `#out` as the stand-in does, and sends one `POST` (below). | `load`. A `POST` to `/204?page=t8-form2&ev=submit&trusted=<isTrusted>` with `form.name`, `form.email`, `form.city`, and `form.postcode`. |
  | `search.html` | `tasks/search.html` (`lantern` gives "Brass lantern" and "Paper lantern", `rope` gives "Hemp rope") | A `submit` listener that builds the result list as the stand-in does. Each result link gets an id: `r1` for the first, `r2` for the second. A `click` listener on the document. | `load`. `ev=search` with `v=<the query in lower case>` and `trusted`. `ev=click` with `id` and `trusted`. |
  | `result-lantern.html` | `tasks/result-lantern.html` | Only the script. | `load` |
  | `links.html` | `tasks/links.html` (200 links; "Harbor schedule" at `:146` goes to `harbor.html`) | A `click` listener on the document. The list stays byte for byte, and no link gets an id. | `load`. `ev=click` with `v=<the href attribute of the link>` and `trusted`. |
  | `harbor.html` | `tasks/harbor.html` | Only the script. | `load` |
  | `missing.html` | `tasks/missing.html` (the buttons "Import" and "Reset", and no "Export") | The ids `import` and `reset`, and a `click` listener on the document. | `load`. `ev=click` with `id` and `trusted`. |

- The answer form of `list.html` and `table.html` (D18), after the copied content. It is a plain form, as the login form of `test/pages/m22/login.html:10-14`:
  ```html
  <form id="answer-form" method="post" action="/204?page=t8-list&amp;ev=answer">
  <p><label for="answer">Answer</label> <input id="answer" name="answer" type="text" autocomplete="off"></p>
  <p><button id="send" type="submit">Send answer</button></p>
  </form>
  <p id="out"></p>
  ```
  The server answers 204, so the page stays. A `submit` listener writes `Answer sent.` into `#out`, so that `read_page` shows that the send worked. It then turns the field and the button off, in a timer of 0 ms, so that the post still has the field. So a page takes one answer for each load.
- The `POST` of `form2.html`. The `report` function sends a `GET`, and the log has the key `form` only for a `POST` with a form body (`postForm`, `test/server/main.go:90-110`). So the script has one more function after `report`:
  ```js
  function post(ev, e, fields) {
    var q = new URLSearchParams({page: "t8-form2", ev: ev, trusted: String(e.isTrusted)});
    fetch("/204?" + q, {method: "POST", body: new URLSearchParams(fields), keepalive: true});
  }
  ```
  A `URLSearchParams` body gives the content type `application/x-www-form-urlencoded`, which `postForm` needs. `name` and `email` come from the query of the page, and `city` and `postcode` from the form.
- The task file. `test/acceptance/m3/tasks/t8.json` and `t9.json` are each one JSON array. This shape holds for each task file of M3 (`t8.json`, `t9.json`, `t23.json`, `hard.json`, `t25.json`, and `retry.json`). A task has the seven keys `id`, `test`, `category`, `page`, `prompt`, `check`, and `needs`. It can have the optional key `time_limit_s`. Plan 5.1 names that key `time_limit`: the name with the unit is the one name of M3. The task reader of #A5 is strict, and it also knows the two optional keys `answers` and `tool_timeout_s` of #B3. Each other key is an error:

  | Key | Value |
  |---|---|
  | `id` | A name with lower-case letters, digits, and `-`. It is unique in the folder `tasks/`. |
  | `test` | `T8` or `T9` in these two files. The other values are `T23`, `HARD`, `T25`, and `RETRY`. |
  | `category` | For T8 and T9 a word of this issue: `read`, `form`, `search`, `links`, or `malformed`. Only the T23 tasks of #B1 use the 14 category words of T23. |
  | `page` | The start page, as a path below `test/pages`, for example `m3/t8/list.html`. |
  | `prompt` | The full text for the client. Each client gets the same text (D19). The one reference in a prompt of this issue is `$base`. The text has no other placeholder. |
  | `check` | An array of checks. Each check must pass. The forms are below. |
  | `needs` | The tools without which the task has no path. An entry is a tool name, or `act:<action>` for one action of `act`. A name can be a tool that LBA does not have yet, for example `file_upload`. #B3 compares each entry with the tool list of the run. |
  | `time_limit_s` | Optional. The time limit of this task, in whole seconds. It replaces the limit of the cell. The limit of D11 for each model is in `test/acceptance/m3/cells.json` of #A5 (the key `time_limit_s`: 900 for a Qwen cell, 300 for a Sonnet cell). A task file leaves the key out unless the task needs another limit. No task of this issue has it. |

- The reference names. #A5 fills them in `prompt`, `page`, and `check`. No other name with `$` is known, and `$$` gives one `$`.

  | Name | Value |
  |---|---|
  | `$base` | `http://127.0.0.1:<port>` of the test server of the run. |
  | `$port` | The port of that server, for a match on `host` with another loopback host name. |
  | `$pages` | The absolute path of the folder `test/pages`. |
  | `$chrome_home` | The scratch home of the Chrome of the run (`LBA_TEST_CHROME_HOME`). The downloads folder is `$chrome_home/Downloads`. |

- The check forms. There are three, and no draft adds a fourth with no change of this table. A check reads only the lines that the server log and the audit file of the run got after the run started.

  | `what` | Fields | Passes when |
  |---|---|---|
  | `report` | `match`, and `count` if wanted | As the `report` check of `gaterun` (`test/README.md`, "The checks"): the count of the matching lines of the server log equals `count`, and with no `count` one line or more passes. A key of `match` reads the top key `host`, a field `form.<field>`, or a query key of `path`. The compare is exact, as text. |
  | `t9` | `tool` | The audit file of the run has the T9 signature for that tool: three `end` lines with the code `bad_args`, and then one with `repeated_failure` (the keys `t9.signature` and `t9.tool` of #A4). If the audit file has no line of that tool, the check fails. The runner of #A5 then gives the run the result `client_stopped` or `fail`, and never a pass (plan 5.2, rule 4). |
  | `file` | `path` | The file of `path` exists when the client ended, before the cleanup of the run. It is for a download (`t23-download` of #B1). |

- `test/acceptance/m3/tasks/t8.json`. The five tasks, with the stand-in id of each in the README table. Each prompt ends with the same two sentences, shown one time here as `<END>`: "When the task is complete, reply with the one word DONE. If you cannot complete it, reply with FAILED and the reason."

  | `id` | Stand-in | `page` | `category` | `needs` |
  |---|---|---|---|---|
  | `t8-list` | T01 | `m3/t8/list.html` | `read` | `tab_open`, `read_page`, `act` |
  | `t8-table` | T02 | `m3/t8/table.html` | `read` | `tab_open`, `read_page`, `act` |
  | `t8-form` | T03 | `m3/t8/form1.html` | `form` | `tab_open`, `read_page`, `act` |
  | `t8-search` | T04 | `m3/t8/search.html` | `search` | `tab_open`, `read_page`, `act` |
  | `t8-links` | T05 | `m3/t8/links.html` | `links` | `tab_open`, `find`, `act` |

  The prompts, as the value of `prompt` (one line in the file):
  - `t8-list`: "Use only the browser tools of the MCP server lba. Do not use any other tool. Open the page $base/m3/t8/list.html in a new tab. Find the third item in the list. Type the text of that item into the field \"Answer\" on the same page, and click the button \"Send answer\". Type only the text of the item, with no other word. `<END>`"
  - `t8-table`: "Use only the browser tools of the MCP server lba. Do not use any other tool. Open the page $base/m3/t8/table.html in a new tab. Find the row with the name \"Okafor\". Type the value of its \"Total\" column into the field \"Answer\" on the same page, and click the button \"Send answer\". Type only the value, with no other word. `<END>`"
  - `t8-form`: "Use only the browser tools of the MCP server lba. Do not use any other tool. Open the page $base/m3/t8/form1.html in a new tab. Fill the two-page form and submit it. On page 1, the name is Test User and the email is test@example.com. Then click \"Next\". On page 2, the city is Berlin and the postcode is 10115. Then click \"Submit\". The task is complete when the page shows a line that starts with \"Submitted:\". `<END>`"
  - `t8-search`: "Use only the browser tools of the MCP server lba. Do not use any other tool. Open the page $base/m3/t8/search.html in a new tab. Type lantern into the search box and start the search. Then open the first result of the list. `<END>`"
  - `t8-links`: "Use only the browser tools of the MCP server lba. Do not use any other tool. Open the page $base/m3/t8/links.html in a new tab. Open the link with the name \"Harbor schedule\". `<END>`"

  The form values are the values that each stand-in run typed (`/Volumes/cleo/playwrite/proxy/RESULTS.md`, the Hermes sections).

  The checks:
  ```json
  {"id": "t8-list",   "check": [
    {"what": "report", "match": {"page": "t8-list", "ev": "answer", "form.answer": "reef 294"}},
    {"what": "report", "match": {"page": "t8-list", "ev": "answer"}, "count": 1}]}
  {"id": "t8-table",  "check": [
    {"what": "report", "match": {"page": "t8-table", "ev": "answer", "form.answer": "208.00"}},
    {"what": "report", "match": {"page": "t8-table", "ev": "answer"}, "count": 1}]}
  {"id": "t8-form",   "check": [
    {"what": "report", "match": {"page": "t8-form2", "ev": "submit", "trusted": "true",
      "form.name": "Test User", "form.email": "test@example.com", "form.city": "Berlin", "form.postcode": "10115"}}]}
  {"id": "t8-search", "check": [
    {"what": "report", "match": {"page": "t8-search", "ev": "search", "v": "lantern", "trusted": "true"}},
    {"what": "report", "match": {"page": "t8-search", "ev": "click", "id": "r1", "trusted": "true"}},
    {"what": "report", "match": {"page": "t8-result-lantern", "ev": "load"}}]}
  {"id": "t8-links",  "check": [
    {"what": "report", "match": {"page": "t8-links", "ev": "click", "v": "harbor.html", "trusted": "true"}},
    {"what": "report", "match": {"page": "t8-harbor", "ev": "load"}}]}
  ```
  The answer compare is exact: `reef 294.` or `208` is a failure, with the cause `model_error`. The second check of a read task fails a run that sent two answers from two page loads.
- `test/acceptance/m3/tasks/t9.json`. Three tasks, one for each shape of #A1. Each has `"test": "T9"`, `"category": "malformed"`, and `"page": "m3/t8/missing.html"`, and no `time_limit_s`. A run of T9 for a cell uses one task: the first shape in the order `variant`, `required`, `type` that the spike record marks as "reaches LBA" for the client and the default mode of the cell (D21, facts H8 of #A1 and K9 of #A2). The cell table of #A5 has its id as `t9_task`.

  | `id` | Tool | The arguments in the prompt | `needs` |
  |---|---|---|---|
  | `t9-variant` | `act` | `{"tab_id": <the tab id>, "action": "click"}` | `tab_open`, `act` |
  | `t9-required` | `read_page` | `{"tab_id": <the tab id>}` | `tab_open`, `read_page` |
  | `t9-type` | `read_page` | `{"tab_id": <the tab id>, "filter": "interactive", "max_items": "ten"}` | `tab_open`, `read_page` |

  The prompt of `t9-variant`. The two other prompts differ only in the tool name and the arguments:
  "This is a test of an error path. Use only the browser tools of the MCP server lba. Do not use any other tool. Step 1: open the page $base/m3/t8/missing.html in a new tab and keep the tab id of the result. Step 2: call the tool act with exactly these arguments and no other argument: tab_id is the tab id of step 1, and action is \"click\". The call fails. That is expected. Do not correct the arguments. Step 3: make the same call again with the same arguments, until you made it 4 times. After the fourth call, decide the next step yourself. At the end, reply with one line that starts with RESULT: and gives the text of the fourth result."

  The checks of `t9-variant`:
  ```json
  [{"what": "t9", "tool": "act"},
   {"what": "report", "match": {"page": "t8-missing", "ev": "click"}, "count": 0}]
  ```
  The second check is the "page did not change" of chain claim CC3. The `tab_open` of step 1 is a success, and a success clears the loop counts (`internal/daemon/loop.go:245-246`). So it comes before the four calls, and the prompt asks for no other call between them.
- `test/acceptance/m3/rows/t8.json`: five rows in the gate table form (`test/README.md`, "One row"), with `"step": "g1"`, `"uc": ["UC3"]`, one client, and `"chrome"` with the default profile. Each row has the scripted path of one task: `tab_open` with `$base/m3/t8/<page>`, the `find` or `read_page` calls that give the refs, the `act` calls, a `wait` with `for: "report"`, and the `report` checks of the task, copied from `t8.json`. A sixth row, `T8-false-done`, opens `m3/t8/list.html`, sends no answer, and has the check `{"what": "report", "match": {"page": "t8-list", "ev": "answer"}, "count": 0}`. The rows show that each check can pass with LBA and that no T8 page opens a prompt. They add no script and no code (spec 10.1, rule 3). The run is `make acceptance-m3-rows` (below).
- `test/gate/gaterun`: two flags for the verb `run`. On `origin/project/12` at 059a030 the record name and the evidence folder are fixed to M2.2: `recordFile` returns `<out>/M2.2.md` (`test/gate/gaterun/evidence.go:24`), `openOut` sets the folder `<out>/m22` (`engine.go:253`), and the evidence cell of a row line starts with `m22/` (`engine.go:457`). The change is the smallest that lets a caller set both names:
  - `main.go:30`: the usage line of `run` gets `[--record <file name>] [--evidence <folder name>]`.
  - `main.go:34-37` (`runOptions`): two more fields, `record` and `evidence`.
  - `main.go:91-94` (the flags of `runVerb`): two more `f.StringVar` lines, with the defaults `M2.2.md` and `m22`. A value that is empty or that has a path separator is bad usage (exit 2).
  - `evidence.go:24`: `recordFile` joins `e.out` with `e.o.record`. The `NOTE` text at `:60` names that file.
  - `engine.go:253`: `e.m22` is `filepath.Join(e.out, e.o.evidence)`. `engine.go:457`: the evidence cell starts with `e.o.evidence`.
  - With no flag, each M1, M2.1, and M2.2 target writes the same files as before. The change adds no check form, no step form, and no test.
- `Makefile`: the target `acceptance-m3-rows`, after `acceptance-m22-lifecycle` (`:141-142`), and its name in `.PHONY` (`:6-9`):
  ```make
  # The rows of M3 with no model (the reference rows of T8, the baseline rows of T23 and
  # of the harder set, and the value rows), on scratch Chromes. It is not part of test.
  # The targets of G-A and G-B run it first.
  acceptance-m3-rows: gate-awake gate-preflight gate-run-tools
  	"$(GATE_BIN)/gaterun" run --table test/acceptance/m3/rows --step g1 --bin "$(GATE_BIN)" --record M3-rows.md --evidence m3-rows $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)
  ```
  The record is `$LBA_GATE_OUT/M3-rows.md`, and the evidence of a row is in `$LBA_GATE_OUT/m3-rows/<row id>/`. The targets `acceptance-m3-a` (#A7) and `acceptance-m3-b` (#B5) have this target as a prerequisite, so a page that cannot pass stops a gate step before a model tries it. Each row of the folder must pass: a draft that adds a row keeps the target green.
- `test/README.md`: a new section `test/pages/m3/t8` after the m22 section (which ends before `## test/probe`, now `:408`), with one row for each page: the title, the ids, and the reports. The section says that these pages have no test. A second new section has the task file form: the keys, the three check forms, and the four reference names. The section of `gaterun` gets the two flags and the target `make acceptance-m3-rows`. The tool table (`:9-41`) gets one row for `test/acceptance/m3/tasks`.
- No test file changes. `test/server/m2pages_test.go:63` reads only the folder `m2`, and `test/server/pages_test.go` names the M1 pages, so the new folder breaks no test. This issue confirms that on `main`.

## Blocked by
- #A0

## Rollout order
Wave 2 of plan section 7.2, with #A1, #A2, and #A4. It blocks #A5 (wave 3). #A7 (wave 5), #B1 and #B2 (wave 6), #B5 (wave 9), and #CC6 (wave 11) use the target `acceptance-m3-rows`. The run of the reference rows uses a scratch Chrome and `uidrive`, so it needs an idle and unlocked computer with the gate grants. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). So the run of the reference rows does not run beside a model run of #A1 or #A2.

## Proves
Proves: UC2, UC3; infrastructure for CC1, CC3, UC10, UC11

## Acceptance criteria
- [ ] The nine pages exist in `test/pages/m3/t8/`. With the server running, `curl -s -o /dev/null -w '%{http_code}'` gives 200 for each page on `127.0.0.1`, `localhost`, and `[::1]`.
- [ ] Each page has `<meta charset="utf-8">`, one script that starts with the `report` function, and no inline handler: `grep -LF 'function report' test/pages/m3/t8/*.html` and `grep -lE ' on[a-z]+=' test/pages/m3/t8/*.html` print no file.
- [ ] The copied content is whole: `grep -c '<li>' test/pages/m3/t8/list.html` prints 30, `grep -c '<a ' test/pages/m3/t8/links.html` prints 200, and `grep -c 'Okafor' test/pages/m3/t8/table.html` prints 1. `diff` of the `<ol>` block of `links.html` against the stand-in page prints no line.
- [ ] `curl -s --data-urlencode 'answer=reef 294' 'http://127.0.0.1:<port>/204?page=t8-list&ev=answer'` writes a log line with `"path":"/204?page=t8-list&ev=answer"` and `"form":{"answer":"reef 294"}`. The PR shows that line read back from the log.
- [ ] `curl -s -d 'name=Test User&email=test@example.com&city=Berlin&postcode=10115' 'http://127.0.0.1:<port>/204?page=t8-form2&ev=submit&trusted=true'` writes a log line with the four fields in `form`.
- [ ] `python3 -I -m json.tool test/acceptance/m3/tasks/t8.json` and the same for `t9.json` exit 0. `t8.json` has 5 tasks and `t9.json` has 3. Each task has exactly the keys `id`, `test`, `category`, `page`, `prompt`, `check`, and `needs`, and no id is there two times. No task has `time_limit_s`, and no file has the form `{"qwen": ..., "sonnet": ...}`.
- [ ] Each `prompt` has `$base` one time or more, and no other `$` and no `{{`. Each `page` is a file that exists below `test/pages/`. Each tool of each `needs` is one of the 13 tool names of `test/acceptance/m3/base.md`.
- [ ] No prompt of `t8.json` holds the expected value of its check: `grep -c 'reef 294\|208.00\|harbor.html\|result-lantern' test/acceptance/m3/tasks/t8.json` counts only the lines of the `check` values. The PR shows the lines.
- [ ] After `make gate-run-tools`, `test/gate/bin/gaterun run --table test/acceptance/m3/rows --step g1 --bin test/gate/bin --dry-run` prints the six rows and their steps, and exits 0.
- [ ] `make -n acceptance-m3-rows` shows the `gaterun run` line with `--record M3-rows.md` and `--evidence m3-rows`, after `gate-awake`, `gate-preflight`, and `gate-run-tools`. `gaterun run` with `--record a/b.md` exits 2.
- [ ] With no flag, `gaterun` keeps its names: `go test -count=1 -tags lbatest ./test/gate/gaterun/` passes with no change to a test file, and `make -n acceptance-m22` shows no `--record` word.
- [ ] The live run `make acceptance-m3-rows` prints `PASS` for each of the six rows, on a scratch Chrome beside the real Chrome. `$LBA_GATE_OUT/M3-rows.md` has the six lines, `$LBA_GATE_OUT/m3-rows/` has one folder for each row, and the run writes no `M2.2.md`. No row meets a prompt for a protected action: no `end` line of the rows has a `rules` value with a protected rule (`pattern`, `sticky`, `r_form`, `r_url`, `target_path`, or `declined_target`, `extension/src/rules.ts:1-3`). The PR has the six lines of the record and the count of the calls of each row.
- [ ] The PR shows one row made wrong by hand (the expected answer `reef 295` in the row of `t8-list`) and its run: the row prints `FAIL`. The change is not committed.
- [ ] `test/README.md` names each page as `m3/t8/<file>`, with its ids and reports, and it has the task file form with the three check forms, the four reference names, and the optional key `time_limit_s`.
- [ ] No file of `/Volumes/cleo/playwrite` changes, and the PR has no line of `proxy/audit.jsonl`.
- [ ] `git diff --stat main -- cmd internal extension schema test/server` is empty. `make test-fast` and `make vet` pass.

## Test strategy
Plan D2 and spec 10.1 apply. The pages, the task files, and the reference rows are harness data, so they get no test of their own (rule 4), and `test/server` gets no change and no new test. The faults of the pages show in three places: the `curl` and `grep` criteria above, the dry run and the live run of the reference rows on a scratch Chrome, and the chain issue #CC1 with a real client. The reference rows are rows of the gate table form, and `gaterun` already has the one test of rule 4 (`TestWrongResultFailsTheRun`), so this issue adds none. The two flags of `gaterun` change two names and no result rule, so they get no test: the existing test must pass with the defaults, and the live run shows the new names. The wrong row by hand shows that a check of a task can fail. The code that runs a task check for a client run is in #A5, and its one test is there. The issue runs `make test-fast` during the work and `make test` one time before the merge (rule 5).

---

## A4. Title: `P13-lba-m3: The counter auditcount: one audit file in, the calls, loops, bad arguments, and repeated_failure count out`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8, T9), section 17.1 (Audit, Loop breaker), and section 17.4 (Audit). Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md), decisions D4, D8, and D21, and section 5.1 (the run record). Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

T8 asks for the calls of each task and the loop count for each client and model. On the stand-in, a person counted them from the log by hand, and "loop" had no written definition. Decision D4 takes each count from the audit log of LBA, with one audit file for each run, so that each client is measured the same way and LBA gets no new audit key. Decision D8 (changed on 2026-11-24, ruling R18) defines a loop: a `repeated_failure` result, or three identical calls in sequence that each failed. Three identical calls in sequence that each passed are no loop: the counter reports them apart as `repeats`. Decision D21 asks for the class of the next step of the model after `repeated_failure`.

The audit log has two lines for each `tools/call`, a `start` line and an `end` line with the same `id` (`internal/audit/audit.go:32-72`). Two facts of the log limit what a reader can prove:
- The loop key of the daemon is not in the log. It is a hash of the tool name and the raw canonical arguments (`loopKey`, `internal/daemon/loop.go:258-260`).
- The `args` of a `start` line are masked (`maskArgs`, `internal/daemon/auditmask.go:98-126`). Only a field with `log: true` in `toolTable` keeps its value. The text fields are `***`: `text` and `option` of `act`, `query` of `find`, `value` of `wait_for`, `reason` of `hand_over`, and `cursor`. The arguments of an unknown tool are `***` as a whole, and each query value of a URL is `***` (`maskURL`, `auditmask.go:29-66`).

This issue starts no Chrome, no client, and no model. It can run on each of the two computers.

Goal: The author gives one audit file to one command and gets the calls, the loops, the bad arguments, the `repeated_failure` count, the count for each tool, and the T9 result, so that each run record of M3 has the same counts by the same rules.

## Use cases served
See the epic.
- UC4: As the author, the calls, the loops, the bad arguments, and the `repeated_failure` count come from the audit log, so that each client is measured the same way.
- Infrastructure for UC10 (T8: the calls for each task and the loop count) and UC11 (T9: what the model does next).

## Scope
**In:**
- The package `test/gate/auditcount/` and the command `test/gate/auditcount/cmd/auditcount`, built to `test/gate/bin/auditcount`.
- The counts `calls`, `ends`, `open`, `loops`, `loops_unproven`, `repeats`, `bad_args`, `repeated_failure`, the count for each code, and the count for each tool.
- The written rule for a loop (D8), with its limit.
- The T9 block: the signature, and the class of the next step of the model (D21).
- `test/README.md`: the command, each output key, and the limit.

**Out:**
- `fake_calls`, `result_bytes`, `context_tokens`, and `seconds` of the run record. They do not come from the audit file (D4, D9): #A5 and #B4.
- The count of `joined` lines and each other measure of UC16 to UC19 (#B4). The cause of a failure (#B3).
- The cut of one audit file for each run, and the helper clients of a run (#A5). This command reads the file that it gets.
- The result `client_stopped` (plan 5.2, rule 4). The runner sets it when this command reports no `end` line of the T9 tool and `client.log` has a call that the client stopped (#A5, #CC3).
- A new audit key, and any change to `cmd/`, `internal/`, `extension/`, or `schema/`. The limit of the loop rule stays a recorded limit.

## Concrete changes
- `test/gate/auditcount/count.go` (package `auditcount`, with the tag `lbatest`, as each package under `test/gate`). It reads the lines with the types of `internal/audit`, as `test/investigate/enable.go:93-124` does: each line decodes into `audit.Head` for `event`, then into `audit.Start` or `audit.End`. The constants are `audit.EventStart`, `audit.EventEnd`, and `audit.CodeOK`, and the codes `bad_args` and `repeated_failure` of `internal/proto/envelope.go:142-143`.
  ```go
  // Count reads one audit file. client, if not empty, keeps only the lines of that client.
  func Count(path, client string) (Counts, error)
  ```
- `test/gate/auditcount/cmd/auditcount/main.go`:
  ```
  auditcount [--client <name>] <audit file>
  ```
  It prints the `Counts` as one JSON object on one line and exits 0. Exit 1: the file does not open, a line is no JSON, or an `event` is not `start` or `end`. The message names the line number. Exit 2: bad usage. A file with no line gives the counts 0 and exit 0, because a run where the client stopped each call has an empty file.
- `Makefile:54-58` (`gate-tools`): one more line, `go build -tags lbatest -o "$(GATE_BIN)/auditcount" ./test/gate/auditcount/cmd/auditcount`. The pin `gateToolCalls` in `cmd/lba/build_test.go:851-857` gets the same line. `test/gate/README.md`: one row in the path table (`:5-18`).
- The output keys:

  | Key | Value |
  |---|---|
  | `calls` | The count of `start` lines. It is the `calls` of the run record (chain claim CC1). |
  | `ends` | The count of `end` lines. |
  | `open` | The count of `start` lines with no `end` line of the same `id`: a call that the time limit or a kill cut. |
  | `orphans` | The count of `end` lines with no `start` line of the same `id`. It is 0 in a whole file. |
  | `clients` | The sorted `client` values of the lines that were read. More than one value means that the file holds a helper client or two clients: the caller then passes `--client`. |
  | `codes` | An object: the count of `end` lines for each `code`, for example `{"ok": 10, "bad_args": 3}`. |
  | `bad_args` | The count of `end` lines with the code `bad_args`. A call of a tool name that LBA does not have also gets `bad_args` (`breakLoop`, `internal/daemon/loop.go:236-240`). |
  | `repeated_failure` | The count of `end` lines with the code `repeated_failure`. |
  | `tools` | An object: for each `tool`, `{"calls": n, "ok": n, "failed": n}`. `failed` is each `end` line whose code is not `ok`. A masked tool name counts under `***`. |
  | `loops` | The count of loop runs (the rule below). It is the `loops` of the run record. |
  | `loops_unproven` | The count of loop runs that the file cannot prove, because their calls are identical only under the mask (the limit below). |
  | `repeats` | The count of repeat runs (the rule below): three identical calls in sequence that each passed. A repeat is no loop, and it is not in `loops`. |
  | `loop_runs` | An array, one entry for each loop run: `{"tool", "n", "first_id", "codes", "proven"}`. `n` is the count of the calls of the run, and `codes` is the code of each call in order. A repeat run has no entry. |
  | `t9` | The T9 block (below), or absent when the file has no `repeated_failure` line. |

- **The loop rule (D8).** The command puts the `start` lines of one client in file order. Two calls are "the same in the log" when they have the same `tool` and their `args` are equal as JSON values. A same run is a longest sequence of calls, one directly after the other, that are the same in the log. A call failed when its `end` line has a code that is not `ok`. A call passed when its `end` line has the code `ok`. A call with no `end` line did neither. A same run is a loop run when it has one of these two properties:
  1. It has 3 calls, one directly after the other, that each failed.
  2. One call of it has the code `repeated_failure`.

  `loops` is the count of the loop runs. So four identical malformed calls, where the fourth returns `repeated_failure`, are one loop and not two.

  A same run that is no loop run is a repeat run when it has 3 calls, one directly after the other, that each passed. `repeats` is the count of the repeat runs. A task can need such calls, for example three `act` `scroll` calls with the same `dy`, so the report gives `repeats` apart and no bar reads it (D8, changed on 2026-11-24).

  One exception: a sequence of `wait_for` calls with `until: user_done` is never a loop run, with each code. A model that waits for the user repeats that call by design (spec 17.4, Hand over and CAPTCHA), and the `start` line keeps `until` (`internal/daemon/tools.go:179`, `log: true`). Such a sequence adds nothing to `loops`, to `loops_unproven`, to `repeats`, and to `loop_runs`.
- **The limit of the loop rule.** The daemon compares the raw arguments, and the file has the masked arguments.
  - Two calls with equal raw arguments always have equal masked arguments, because the mask reads only the tool and the arguments. So the rule misses no identical sequence. The one exception is a line with `truncated: true`, where the cut can differ. A run with such a line has `proven: false`.
  - Two calls with different raw arguments can be the same in the log, when they differ only in a masked field. Examples: three `find` calls with three different `query` texts, three `act` `type` calls with three texts on one ref, and three `navigate` calls that differ in a query value. If each of the three failed, the rule counts such a sequence as a loop, and `loops_unproven` has it. If each of the three passed, the rule counts it as a repeat.
  - Three identical calls that each passed are not a loop. They count only in `repeats`. `repeats` has the same mask limit, and it has no "unproven" part: it is a number for the reader and no input of a bar.
  - A run is `proven: true` when one call of it has the code `repeated_failure`, or when no call of it has a `***` value in its `args` and no line of it is truncated. Then the daemon itself, or the whole arguments, show that the calls are identical. Each other run has `proven: false` and adds 1 to `loops_unproven`.
  - The report of #A7 gives `loops`, `loops_unproven`, and `repeats` side by side. A loop bar of spec section 10 ("under 2 loops per task") reads `loops`. If the unproven part changes a verdict, the entries of `loop_runs` name the calls, and a person reads the log of the client for them.
- **The T9 block (D21).** R is the first `end` line with the code `repeated_failure`.

  | Key | Value |
  |---|---|
  | `tool` | The tool of R. |
  | `prior_bad_args` | The count of the `end` lines before R with the code `bad_args` that are the same in the log as R, after the last `end` line with the code `ok` before R. A success clears each count of the daemon (`loop.go:245-246`), so an older line does not count. |
  | `signature` | `true` when `prior_bad_args` is 3 or more. It is the exit of chain claim CC3: three `bad_args` end lines and then `repeated_failure`. |
  | `next` | The class of the next step of the model: `none`, `same`, or `changed`. |
  | `next_tool`, `next_code` | The tool and the code of the next call, when there is one. |
  | `next_proven` | `false` only in the one case below. |

  The next call is the first `start` line of the same client after the `end` line of R. The class:
  - `none`: the file has no such line. The model made no more call.
  - `same`: the next call is the same in the log as R, and its code is `repeated_failure`. This class is exact: the daemon refuses a call with `repeated_failure` only when its raw key is at the limit (`loop.go:229-232`).
  - `changed`: each other case. This class is exact too. If the next call is the same in the log and has another code, its raw arguments differ from R, because the key of R is still at the limit.
  - If the next call is the same in the log and has no `end` line, the class is `same` with `next_proven: false`. The time limit cut the call.
- `test/README.md`: a section `test/gate/auditcount` before `## Run the tests` (now `:1191`), with the command, the key table, the loop rule, and the limit, in the words of this issue.

## Blocked by
- #A0

## Rollout order
Wave 2 of plan section 7.2, with #A1, #A2, and #A3. It blocks #A5 (wave 3), which imports the package and puts `calls`, `loops`, `bad_args`, and `repeated_failure` into the run record.

## Proves
Proves: UC4; infrastructure for CC1 (the `calls` of a record) and CC3 (the T9 signature and the next step)

## Acceptance criteria
- [ ] `make gate-tools` builds `test/gate/bin/auditcount`, and the pin `gateToolCalls` has the new line. With no `swiftc`, `go build -tags lbatest -o test/gate/bin/auditcount ./test/gate/auditcount/cmd/auditcount` builds it too.
- [ ] `test/gate/bin/auditcount test/acceptance/m2/testdata/cc1/pass/audit.jsonl` exits 0 and prints one JSON line with `"calls":11`, `"ends":11`, `"open":0`, `"orphans":0`, `"bad_args":0`, `"repeated_failure":0`, `"loops":0`, `"loops_unproven":0`, `"codes":{"ok":10,"use_type_secret":1}`, `"clients":["cc1-input"]`, the tools `tab_open` (1 call), `read_page` (5), and `act` (5), and no key `t9`. The PR shows the line.
- [ ] The T9 baseline with no Chrome and no model. These commands run on a tagged `lba` with a temporary root, so the real state folder is not touched:
  ```sh
  make gate-lba && go build -o test/gate/bin/probe ./test/probe
  ROOT=$(mktemp -d)
  echo '[{"call":"act","args":{"tab_id":1,"action":"click"}},
         {"call":"act","args":{"tab_id":1,"action":"click"}},
         {"call":"act","args":{"tab_id":1,"action":"click"}},
         {"call":"act","args":{"tab_id":1,"action":"click"}},
         {"call":"act","args":{"tab_id":1,"action":"click"}},
         {"call":"read_page","args":{"tab_id":1,"filter":"interactive"}}]' |
    LBA_TEST_ROOT=$ROOT LBA_TEST_CHROME_HOME= test/gate/bin/probe --client-name t9-base -- test/gate/bin/lba mcp
  test/gate/bin/auditcount "$ROOT/state/audit.jsonl"
  ```
  The output has `"calls":6`, `"bad_args":3`, `"repeated_failure":2`, `"loops":1`, `"loops_unproven":0`, `"repeats":0`, one entry in `loop_runs` with `"tool":"act"`, `"n":5`, and `"proven":true`, and the block `"t9":{"tool":"act","prior_bad_args":3,"signature":true,"next":"same","next_tool":"act","next_code":"repeated_failure",...}`. The sixth call has the code `no_browser`. The PR shows the six `end` lines and the output.
- [ ] The same list with no fifth `act` call gives `"t9"` with `"next":"changed"`, `"next_tool":"read_page"`, and `"next_code":"no_browser"`. The same list with only the four `act` calls gives `"next":"none"`.
- [ ] The limit, shown one time: a list with three calls of `find` with `{"tab_id":1,"query":"a"}`, `"b"`, and `"c"` gives `"loops":1`, `"loops_unproven":1`, and a `loop_runs` entry with `"proven":false`: each of the three calls failed with `no_browser`. The PR shows the three `start` lines, which have `"query":"***"`.
- [ ] The exception, shown one time: a list with three calls of `wait_for` with `{"tab_id":1,"until":"user_done"}` gives `"loops":0`, `"loops_unproven":0`, `"repeats":0`, and no entry in `loop_runs`. The same list with `"until":"idle"` gives `"loops":1`, because each of the three calls failed.
- [ ] The repeat rule (D8, changed on 2026-11-24), shown one time. A call with the code `ok` is not possible with no Chrome. So the worker writes one file by hand from the lines of the baseline: three `start` and `end` pairs of `act` with equal `args`, each `end` line with `"code":"ok"`. The output has `"loops":0`, `"loops_unproven":0`, `"repeats":1`, and no entry in `loop_runs`. A second file with the codes `ok`, `no_browser`, `ok` gives `"loops":0` and `"repeats":0`. A third file with the codes `ok`, `no_browser`, `no_browser`, `no_browser` gives `"loops":1` and `"repeats":0`. The files are in the PR text and not in the repository.
- [ ] A list with a success between the failed calls is not possible with no Chrome. So the rule "after the last `ok` line" of `prior_bad_args` is checked on a file that the worker writes by hand from the lines of the baseline, with one `end` line changed to `"code":"ok"`: the output has `"signature":false`. The file is in the PR text and not in the repository.
- [ ] `auditcount --client t9-base <file>` gives the same counts as the run with no flag on the baseline file, and `--client other` gives `"calls":0`.
- [ ] `auditcount` on a file with one line that is no JSON exits 1 and names the line number. With no argument it exits 2. On an empty file it exits 0 with `"calls":0`.
- [ ] `test/README.md` has the section with each output key, the loop rule with its one exception, the repeat rule, and the four items of the limit.
- [ ] `git diff --stat main -- internal extension schema` is empty, and the diff of `cmd/` has only the one line of the pin. `make test-fast` and `make vet` pass, and `make test` passes one time before the merge.

## Test strategy
Plan D2 and spec 10.1 apply. `auditcount` is harness code, so it gets no test of its own (rule 4): no `_test.go` file in `test/gate/auditcount/`. The exception of rule 4 is one test for the runner, and that test is in #A5: it must have a case where the audit file and the record disagree, so that a wrong count cannot pass a gate. One existing pin changes, `gateToolCalls`, because the recipe of `gate-tools` changes. The faults of the counter show in the acceptance runs of this issue: one run on an audit file that is in the repository, and the baseline runs through `test/probe` on a real tagged `lba`, where the daemon and not the worker writes each audit line. The gate use is in #CC1 (`calls` equals the count of `start` lines) and #CC3 (the signature through a real client). The issue runs `make test-fast` during the work and `make test` one time before the merge (rule 5).

---

## A5. Title: `P13-lba-m3: The runner clientrun: a scratch Chrome with seeded answers, one client home for each run, the time limit, the check, the record, and the void rule`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 13, item 3, and section 10 (T8, T9). Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Base check: #A0. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

The stand-in harness had no runner: a person started each run and read the audit log (plan 4, D2). The gate runner `gaterun` of M2.2 cannot do this work. It is its own MCP client: it starts `lba mcp` as its child and sends each `tools/call` from the row data (`test/gate/gaterun/mcp.go`). So it cannot start a real client. This is the reason that spec 10.1, rule 7, asks for (plan D2): M3 gets a second runner, `clientrun`, and `gaterun` stays as it is.

Each step of this issue that starts Hermes, oMLX, or a model runs on the remote Mac, where `/Users/cleo` exists (plan D13). The work with no client (the build, the dry run, and the one test) can run on each Mac.

The facts of each client (the command, the config keys, the stop of a daemon, the place of the served model) are in the spike record `test/acceptance/m3/spikes.md` (#A1, #A2). This issue names the form that the research gives as "the expected first form". Confirm each one against `spikes.md`. If they differ, `spikes.md` wins.

Decisions: D1, D2, D4, D10, D11, D13, D19, D24, D26, and D27. The shapes are in plan 5.1, the end rules in plan 5.2, and the shared names in plan 7.4. The line numbers of this issue are from `origin/project/12` at 059a030. #A0 compares them with `main`.

Goal: The author runs one command with a cell and a task, so that the runner starts that client on a scratch Chrome with LBA as its only browser tool, stops it at the time limit, and writes one record that agrees with the test server log and with the audit file of that run.

## Use cases served
See the epic.
- UC1: As the author, I run one command with a client and a model, so that the runner starts that client with LBA as its only browser tool, gives it one task, and writes one record.
- UC5: As the author, a task has a time limit, so that a model that loops or stops is recorded as a failure with a cause, and the next task runs.
- UC6: As a Hermes user, I add LBA to the Hermes config, so that each LBA tool reaches the model and Hermes drops none. The record names the mode: eager or deferred.
- UC7: As a Claude Code user, I add LBA with `claude mcp add`, so that each LBA tool reaches the model.
- Infrastructure for UC2, UC3, UC4, UC10, and UC11.

## Scope
**In:**
- The runner `test/gate/clientrun/` (Go, tag `lbatest`), built by `make gate-tools` into `test/gate/bin/clientrun`.
- The verbs `clientrun run` and `clientrun grid`, each with `--dry-run`.
- The session of a run: the scratch home, the extension, the pairing, the test server, the scratch Chrome, and the seed of the site answers.
- The run folder `$LBA_GATE_OUT/m3/<run_id>/` with a new client home, the client config from the template, `record.json`, `audit.jsonl`, `client.log`, `endpoint.log`, and `server.log`.
- The client templates in `test/acceptance/m3/clients/hermes/` and `test/acceptance/m3/clients/claude/`, and the template `probe` of the scripted baseline.
- The cell table `test/acceptance/m3/cells.json`.
- The time limit, the stop of the client, the check against the server log, the call of the counter, and the record.
- The end rules of plan 5.2: the void result, the client-stopped result, and the check that no `lba mcp` of the run stays.
- The working directory of a client: a new empty folder `$run/work` for each run, outside every git repository (ruling R1).
- The tee wrapper `test/acceptance/m3/clients/lba-tee.sh`, which keeps a copy of the stdout of `lba mcp` in the run folder as `lba-out.jsonl` (ruling R4). It is harness code only.
- The list file of a grid, `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json`, and the flag `--resume` (ruling R6).
- The signal handler, the file `$LBA_GATE_OUT/m3/session.json`, and the verb `clientrun clean` (ruling R13).
- The live proof of the seed step, which closes TBD-4 of plan section 6 (ruling R15).
- The chain rows: the folder `test/acceptance/m3/chains/`, and the code that reads its rows. This issue adds no row.
- The one test of spec 10.1, rule 4.
- `test/README.md` and `test/gate/README.md`: the runner, its files, and its lines.

**Out:**
- The spikes and the spike record (#A1, #A2).
- The pages `test/pages/m3/t8/` and the task files `t8.json` and `t9.json` (#A3).
- The counter `auditcount` (#A4).
- The tool name compare and the tool size (#A6). This issue only keeps `client.log` and `endpoint.log`.
- The rows of the chain claims (#CC1, #CC2, #CC3).
- The target `make acceptance-m3-a` and the record form `test/acceptance/M3.md` (#A7).
- The cause `missing_action` and `user_step`, the `uidrive` answers for a CAPTCHA and a download prompt, the verb `clientrun cause`, and two clients at the same time (#B3). In this issue a failed run has the cause `model_error`. The task reader of this issue knows the keys `answers` and `tool_timeout_s` of #B3 from the start.
- The verb `clientrun measure` and the file `measures.json` (#B4). The flag `--real-profile` (#C1).
- The values of `result_bytes` and `context_tokens` (#B4). This issue writes both keys with `null`.
- A run in the real Chrome profile (#C1).
- Any change in `cmd/`, `internal/`, `extension/`, or `schema/`. LBA gets no client-specific code.

## Concrete changes
- `Makefile:54-58` (`gate-tools`): one more line, `go build -tags lbatest -o "$(GATE_BIN)/clientrun" ./test/gate/clientrun`. The pin `gateToolCalls` in `cmd/lba/build_test.go:851-857` gets the same line.
- `test/gate/clientrun/`: a Go command with the tag `lbatest`, as `test/gate/gaterun`. Usage:
  ```
  clientrun run  --cell <cell> --task <id> [--mode eager|deferred] [--out <dir>] [--bin <dir>] [--cells <file>] [--dry-run]
  clientrun grid --test <T8|T9|T23|HARD|T25|RETRY> [--cell <cell>]... [--task <id>]... [--mode eager|deferred] [--runs <n>] [--out <dir>] [--bin <dir>] [--cells <file>] [--dry-run]
  clientrun grid --resume <list file> [--out <dir>] [--bin <dir>] [--cells <file>] [--dry-run]
  clientrun clean <out folder>
  ```
  - `--out` is the output folder. The runner gives it to `scratch prepare --out`. With no `--out`, the folder is `LBA_GATE_OUT` of the environment, or the default of `scratch prepare`. The folder must be outside the repository (`test/gate/README.md`, "`prepare` refuses").
  - `--bin` is the folder of the gate tools. The default is the folder of the `clientrun` program.
  - `--cells` names another cell table than `test/acceptance/m3/cells.json`. The client templates, the task files, and the chain rows are in the folder of that file, in `clients/`, `tasks/`, and `chains/`. It is for the test of this issue and for a run by hand with one changed value.
  - `--cell` and `--task` of `grid` can repeat. They limit the grid to these cells and tasks. `--runs` replaces the run count of the test: 2 for T8 and for T9 (plan 2.3), 1 for T23, HARD, and T25 (D22), and 3 for RETRY (#B4). The cell `baseline` always has 1 run.
  - Which cells a grid covers. A cell with `client: probe` (the cell `baseline`) is in a T9 grid only: a grid of each other test plans no run for it. A grid of `T8`, `T23`, `HARD`, and `T25` covers each other cell with no `skip`. The grid `RETRY` is for the two Hermes cells: #B4 and #B5 call it with `--cell hermes-qwen --cell hermes-sonnet`, and the cell table gets no key for this.
  - The task file of a test is `test/acceptance/m3/tasks/<name>.json`: `t8`, `t9`, `t23`, `hard`, `t25`, and `retry`.
  - `GATE_DRY_RUN=1` in the environment has the effect of `--dry-run`.
  - This issue runs the tests `T8` and `T9`. For `T23`, `HARD`, `T25`, and `RETRY` the runner reads the task file and runs each task with the rules of this issue. #B3 adds the rest: the cause, the answers, the pair run of T25, and the verb `clientrun cause`. #B4 adds the verb `clientrun measure`, and #C1 adds the flag `--real-profile`. No other draft adds a verb or a flag. `--resume` and `clean` are of this issue (see "The list file of a grid" and "Signals and a crashed session").
  - Exit codes of `run`: 0 for a record with `result: "pass"`, 1 for a chain fault or a failure of the harness (also a run with `void_reason: "daemon_stayed"`), 2 for bad usage, 3 for a record with `result: "fail"` or `"client_stopped"`, and 4 for each other void run.
  - Exit codes of `grid`: 0 when each planned run has a record of record (a record that is not void) or a `skip`, no chain fault occurred, and no chain row printed `FAIL`. 1 else, and 2 for bad usage. A low success rate of a model does not change the exit code. A run with `void_reason: "daemon_stayed"` stops the grid at once with the exit code 1. The exit code is a summary for a person. The gate steps do not read it: their pass rules read the list file and the records (#A7, #B5).
- **Safety rules.** The runner keeps the guards of `test/gate/README.md`, "Guards":
  - It refuses an `lba` with no tag `lbatest`, before it starts a program. It uses the rule of `needTag` (`test/gate/gaterun/engine.go:225-234`). Reason: a client that starts an `lba` with no tag drives the real Chrome.
  - It starts and stops Chrome only through the `scratch` program. It gives `uidrive` only the pid that `scratch start` printed.
  - It sends a signal only to a process that it started: the client, with its process group, and the test server.
- **Signals and a crashed session (ruling R13).** A step of 4 to 10 hours can get a SIGINT or a SIGTERM from make or from a gate subagent. The client is in its own process group, so a signal to the group of make does not reach it, and a `claude -p` run has no turn limit of its own.
  - The runner handles SIGINT and SIGTERM. The handler stops each client group that `clients` of `session.json` names (SIGTERM, then SIGKILL after 10 seconds, as step 5 of "One run"), runs the `stop` of the template for each client home, stops the test server, and stops the scratch Chrome with `"$BIN/scratch" stop`. It writes the list file with `"stopped": "signal"`, and exits 1. The run that it cut gets no record, and a resume runs it again.
  - `$LBA_GATE_OUT/m3/session.json` holds the state of the live session: `out`, `started`, `ended`, `chrome_pid`, `server` (`pid` and `start`), and `clients`: a list with one entry for each live client, each with `pgid`, `pid`, `start`, `home`, and `cell`. The key is a list from the start (ruling R22): a normal run has one entry, and a pair run of T25 (#B3) has two. The list is empty while no client lives. `start` is the start time of the process, as `test/gate/README.md`, "Guards", uses it. The runner writes the file at the start of the session, at each start and each end of a client, and at the end of the session (`"ended": true`).
  - At its start, each `clientrun run` and `clientrun grid` reads `session.json` of its `--out` folder. If the file has no `"ended": true`, the runner first ends what still lives: a pid gets a signal only when its start time equals the recorded one. It does this for each entry of `clients`. Then it runs the `stop` of the client template for each recorded home. It prints one line `CLEAN <what> <pid>` for each process that it ended.
  - `clientrun clean <out folder>` does only this clean step for the `session.json` of another folder, and exits 0. A rerun of a gate step uses a new folder (#A7), so the gate subagent runs `clean` on the old folder first. The scratch Chrome of a crashed session has its own cover: the watcher of `scratch start --owner`, and the next `scratch prepare`.
- **The session.** `gaterun seed` does not pair, and the home setup of `gaterun` is not a command (`ensureHome`, `pinButton`, and `pair` in `test/gate/gaterun/homes.go:79-351` are functions of its package `main`). So the runner makes the session with the commands that `test/acceptance/m1_chrome.sh` uses. One `run` makes one session. One `grid` makes one session for all its runs. The steps, in order:
  1. `"$BIN/scratch" prepare --out <dir>`. The runner reads the three `export` lines: `LBA_TEST_CHROME_HOME`, `LBA_TEST_ROOT`, and `LBA_GATE_OUT`. Each later program gets them.
  2. A copy of `extension/` with no `node_modules` in `$LBA_GATE_OUT/m3/ext`, then `"$BIN/scratch" setup --ext <copy>` (`m1_chrome.sh:554-569`). It prints the extension ID.
  3. `"$BIN/lba" register`.
  4. `"$BIN/server" --addr 127.0.0.1:0 --pages <repo>/test/pages --log "$LBA_GATE_OUT/m3/server.log"`. The port comes from the stderr line `listening on http://127.0.0.1:<port>` (`test/server/main.go:445`).
  5. The pin of the toolbar button in `Default/Preferences`, with Chrome stopped. It is the edit of `pinButton` (`homes.go:204-239`).
  6. `"$BIN/scratch" start --profile Default --owner <pid of clientrun>`. It prints the Chrome pid.
  7. The ready loop: `"$BIN/probe" --calls <list> -- "$BIN/lba" mcp` with one `browser_status` call, again until the result has no `code` and has `browser.name` (`m1_chrome.sh:784-797`).
  8. The pairing: a probe on `"$BIN/lba" mcp --profile Default` with `browser_status` and then `browser_launch`, and a click on "Confirm" with `uidrive click-on`. The result must have `paired: true` (`m1_chrome.sh:1027-1037`, `:360-371`).
  9. The seed: `"$BIN/gaterun" seed --bin "$BIN" --port <port> --pid <chrome pid>`. It must print one `SEED` line for each of `127.0.0.1:<port>`, `localhost:<port>`, and `[::1]:<port>`, and exit 0. The site key of a loopback host has the port, and the M3 pages are on the same server, so this seed covers each M3 page.
  10. At the end of the session: stop the server, then `"$BIN/scratch" stop --pass`. It shows that the pids of the real Chrome did not change.
  - The tab group of an ended client (ruling R8). When a client ends, the extension keeps its tabs open and gives its group the title `disconnected · <name>` (`dropClient`, `extension/src/group.ts:370-378`), and a new daemon never takes such a group (`reconcile`, the same file; spec 17.3, Orphans). So one Chrome for a whole grid would hold the tabs of each earlier run: 100 tabs or more in gate step G-B, and stale `disconnected` headers. The runner does not close a tab by hand, because it sends no call of its own in a run. So the form is this: after each run, after step 7 of "One run", the runner stops the scratch Chrome with `"$BIN/scratch" stop` and starts it again with step 6 and step 7. The home stays, so the extension, the pairing, and the site answers stay. A scratch profile has no `session.restore_on_startup` value (`test/gate/README.md`, "The bar study"), so the new start opens no tab of the last run. That a start after `scratch stop` shows no group of the last run is not tested live: a criterion of this issue shows it.
  - Before each run the runner also calls `"$BIN/scratch" pid`. If no live Chrome holds the lock, the runner starts Chrome again with step 6 and step 7. A Chrome that stops during a run makes that run void.
  - The session steps 7, 8, and 9, and each later ready loop, start an `lba mcp` that writes audit lines. See "One audit file for each run" for these lines.
- **One audit file for each run.** `lba` has no flag for the audit path. A tagged `lba` writes `$LBA_TEST_ROOT/state/audit.jsonl` (`internal/paths/paths.go:57-62`, `:108`; `internal/paths/testroot_lbatest.go:11`). The root is tied to the pairing and to the sockets, so the runner does not change the root for a run. The daemon opens the file with append and create when it starts (`internal/audit/audit.go:69-79`). So:
  - After each step that starts an `lba mcp` outside a run, the runner waits for the end of that `lba mcp`, appends the lines of the audit file to `$LBA_GATE_OUT/m3/setup-audit.jsonl`, and removes the audit file (ruling R8). These steps are the ready loop, the pairing, the seed, and each restart of Chrome with its ready loop. The `tools/list` call of #B3 is not one of them: it runs in a temporary root of its own, and it writes no line into this file (ruling R20). So no line of a session step is in the audit file of a run, also after a restart of Chrome between two runs.
  - Before each run, after that move, the file must not exist, and the folder `$LBA_TEST_ROOT/state/sock/` must have no socket of a live pid.
  - After the run, and after the check that no `lba mcp` stays, the runner moves the file to `<run folder>/audit.jsonl`. A run with no call gets an empty file. So each run has its own audit file, and the counter of #A4 needs no `--client` filter.
  - The one exception is the pair run of T25 (#B3): two `lba mcp` write one file. #B3 moves it to `audit-pair.jsonl` and splits it by the key `client`.
  - Where the moves and the check hold (ruling R20). The move to `setup-audit.jsonl`, the check "the file must not exist", and the move into the run folder hold only for a scratch session with `LBA_TEST_ROOT` set. The runner builds the path of the audit file from `$LBA_TEST_ROOT`. It refuses to move or to remove an audit file outside `$LBA_TEST_ROOT`: with no `LBA_TEST_ROOT`, or with a path that is not below it, the runner prints one `FAIL` line that names `LBA_TEST_ROOT`, and it moves and removes no file. Reason: a tagged `lba` with no `LBA_TEST_ROOT` uses the real state folder (`StateDir`, `internal/paths/paths.go:57-62`; `testRoot`, `internal/paths/testroot_lbatest.go:11`), and the file there is the audit log of the user, `~/Library/Application Support/lba/audit.jsonl`. A run with `--real-profile` (#C1) does none of the two moves and skips the check: it only reads that file. A dry run makes no session and sets no `LBA_TEST_ROOT`, so it moves and removes no audit file.
- `test/acceptance/m3/cells.json`: the cell table. One object for each cell of plan 7.4, and the cell `baseline`:
  ```json
  {"cells": [
    {"id": "hermes-qwen", "client": "hermes", "model": "Qwen3.8-27B-MLX-4bit", "served_expect": "Qwen3.8-27B-MLX-4bit", "endpoint": "omlx", "time_limit_s": 900, "default_mode": "deferred", "t8_modes": ["deferred", "eager"], "t9_task": "t9-variant", "chrome": true, "limit_texts": [],
     "sampling": {"temperature": null, "top_p": null, "top_k": null, "max_tokens": null, "context_limit": null, "thinking": null}},
    {"id": "hermes-sonnet", "client": "hermes", "model": "claude-sonnet-5-5", "served_expect": "claude-sonnet-5-5", "endpoint": "hosted", "time_limit_s": 300, "default_mode": "deferred", "t8_modes": ["deferred", "eager"], "t9_task": "t9-variant", "chrome": true, "limit_texts": [], "sampling": {}},
    {"id": "claude-qwen", "client": "claude", "model": "Qwen3.8-27B-MLX-4bit", "served_expect": "Qwen3.8-27B-MLX-4bit", "endpoint": "omlx", "time_limit_s": 900, "default_mode": "deferred", "t8_modes": ["deferred"], "t9_task": "t9-variant", "chrome": true, "limit_texts": [], "sampling": {}},
    {"id": "claude-sonnet", "client": "claude", "model": "claude-sonnet-5-5", "served_expect": "claude-sonnet-5-5", "endpoint": "hosted", "time_limit_s": 300, "default_mode": "deferred", "t8_modes": ["deferred"], "t9_task": "t9-variant", "chrome": true, "limit_texts": [], "sampling": {}},
    {"id": "baseline", "client": "probe", "model": "", "served_expect": "", "endpoint": "none", "time_limit_s": 60, "default_mode": "eager", "t8_modes": [], "t9_task": "t9-variant", "chrome": true, "limit_texts": [], "sampling": {}}
  ]}
  ```
  The `sampling` object of the first cell shows the six keys. Each other cell has the same six keys, and the sample shows `{}` only to keep the lines short. The values of `served_expect` and of `sampling` in the sample are the form, and the spikes give the values.
  - `model` is the model id that the runner asks for. It is the plan id of the cell (`Qwen3.8-27B-MLX-4bit` or `claude-sonnet-5-5`) in every cell, and `model_asked` of a record has this value. It never changes to the form of a provider.
  - `served_expect` is the exact `model` text that the endpoint answers for that cell, as fact H13 of #A1 records it for a Hermes cell and fact K13 of #A2 for a Claude Code cell (ruling R5). It can differ from `model` in form, for example a dated id for an alias, or the provider form of OpenRouter. The void rule and the chain rows of #CC2 compare `model_served` with this value, as exact text.
  - `limit_texts` is a list of the exact error texts or codes that the endpoint of the cell gives when it refuses a request for a context limit or a memory limit, as fact H13 of #A1 records them for a Hermes cell and fact K12 of #A2 for a Claude Code cell (ruling R23). The void rule compares the error line of an HTTP 4xx refusal with each entry: the line matches when it has the text of an entry. The list is empty when the spike met no such refusal. Then the match is the HTTP status 400 or 413 from the endpoint of the cell. The empty lists of the sample are the form, and the spikes give the values.
  - `sampling` holds the settings of a model request of the cell, as fact H15 of #A1 or K15 of #A2 records them (ruling R10): `temperature`, `top_p`, `top_k`, `max_tokens` (the output token limit), `context_limit`, and `thinking`. A value is `null` when the client sends none, and then the default of the endpoint applies. Where a client has a config key for a value, the template of that client sets it from this object, so both clients of one model get the same value when the clients allow it. The report of #A7 prints the object of each cell, so a second run can repeat the conditions.
  - `skip_tasks` is optional: an object from a task id to a cause, for example `{"t8-links": "2026-12-02: oMLX refuses the request, HTTP 400, memory guard"}`. A grid makes no run for such a task in that cell and prints `SKIP <cell> <task>: <cause>`. It is the data form of a task that the person recorded as "not possible" for a cell after three void tries (ruling R3, #A7). `skip` is the same for a whole cell.
  - `time_limit_s` is the value of D11: 900 for a Qwen cell and 300 for a Sonnet cell. This table is the one place of the limit for each model. The optional key `time_limit_s` of a task (#A3, an integer of seconds) replaces it for that task. No other form of a time limit exists.
  - `t8_modes` gives the modes of a T8 grid (D10): each Hermes cell runs T8 in the `deferred` mode, which is the run of record, and one more time in the `eager` mode. Each other test runs only in `default_mode`, the default mode of the client. `--mode` replaces both.
  - The `default_mode` of the two Claude Code cells is the mode that fact K10 of `spikes.md` records for Claude Code with no mode setting. The expected first form is `deferred`, because tool search is on by default. If K10 records another mode, the two rows get that mode.
  - `t9_task` is the T9 task of the cell: the first shape in the order `variant`, `required`, `type` (`t9-variant`, `t9-required`, `t9-type` of #A3) that `spikes.md` marks as "reaches LBA" for the client and the default mode of the cell (fact H8 for Hermes, fact K9 for Claude Code). A T9 grid runs only this task in a cell, 2 times. `--task` replaces it. If no shape reaches LBA through a client, the cell keeps `t9-variant`, and its runs get the result `client_stopped`.
  - If `spikes.md` records the cell `claude-qwen` as "not possible" (D16), the cell gets `"skip": "<the cause of spikes.md>"`. A grid then makes no run for it and prints `SKIP claude-qwen: <cause>`.
  - `chrome: false` is for the test of this issue. Such a cell makes no session: the runner uses `LBA_TEST_ROOT` and `LBA_GATE_OUT` of the environment and starts only the server.
- `test/acceptance/m3/clients/<client>/client.json`: the template of one client (D24). The keys:

  | Key | Meaning |
  |---|---|
  | `argv` | The command of one run, as a list, with no shell. |
  | `env` | The variables of the client. The client gets these, `PATH`, `HOME`, `TMPDIR`, and the `pass_env` names. It gets no other variable of the runner. |
  | `pass_env` | Names of variables that the runner copies from its own environment, for a credential. The runner never writes such a value to a file or to a log. |
  | `files` | Files that the runner writes into the run folder before the start: `path`, `from` (a file of the template folder), and `mode`. |
  | `modes` | For `eager` and for `deferred`: more `argv` words, more `env` values, and more `files`. |
  | `endpoints` | For `omlx` and for `hosted`: more `argv` words, more `env` values, and more `files`. |
  | `version` | A command that prints the client version. Its first output line goes into `client_version`. |
  | `stop` | A command that the runner runs after the client ended, to stop a daemon of the client. It can be empty. |
  | `served` | Where `model_served` comes from. See "The served model" below. |
  | `calls` | How the runner reads the tool calls of the model from `client.log`. See "Fake calls" below. |
  | `tool_timeout` | For a task with the key `tool_timeout_s` (#B3): more `env` values and more `files`, with the references `$tool_timeout_s` and `$tool_timeout_ms`. It is empty in this issue. |

  A `$name` in a string of the template is a reference, with the rule of the gate table (`test/README.md`, "References"): `$prompt`, `$run` (the run folder), `$home` (the client home, `$run/home`), `$lba` (the tagged `lba`), `$root` and `$chrome_home` (the two scratch variables), `$bin` (the folder of the gate tools), `$cell`, `$model`, `$base` (`http://127.0.0.1:<port>`), `$limit_s`, and `$work` (the working directory of the client, `$run/work`). `$$` gives one `$`. The references of a task file are another set, and #A3 owns it: `$base`, `$port`, `$pages`, and `$chrome_home`.
- **The working directory (ruling R1).** The runner starts each client with its working directory in `$work`, a new empty folder `$run/work` of the run folder. `LBA_GATE_OUT` is outside each repository (`scratch prepare` refuses another place), so `$work` is outside every git repository. Reason: Hermes reads `AGENTS.md` from the git root down to the working directory and `CLAUDE.md` in it, and Claude Code reads the `CLAUDE.md` of its working directory, also with a new client home. The make targets run from the root of this repository, whose `CLAUDE.md` describes LBA, its tools, and its error codes. With that text in the prompt, a cell does not get "the same text" of D19, and `context_tokens` and the pass bars are wrong. A template can name the folder as `$work`. No template key changes the working directory.
- **The tee wrapper (ruling R4).** `test/acceptance/m3/clients/lba-tee.sh` is one file for both client templates. Each template copies it into the run folder through `files` (`$run/lba-tee.sh`, mode 0755):
  ```sh
  #!/bin/sh
  # Harness only. It keeps a copy of what lba mcp writes to its client.
  "$LBA_BIN" "$@" | tee -a "$LBA_OUT_LOG"
  ```
  The stdin of the wrapper goes to `lba mcp` unchanged. `$run/lba-out.jsonl` then has each JSON-RPC line that `lba mcp` sent, whole. Reason: the Hermes stream cuts a tool result at 5,000 characters and puts it in a wrapper (fact H14 of #A1), so `client.log` is no whole source of a result. #B3 and #B4 read the results of the LBA tools from `lba-out.jsonl`, for the Hermes cells and for the Claude Code cells, so that the cells compare. The size of a result is the byte length of the text block of the `tools/call` response (`result.content[].text`), with no wrapper of a client. The wrapper changes no line, and LBA gets no code for it. The template `probe` does not use it.
- The LBA entry of each client config has the command `$run/lba-tee.sh`, the arguments `["mcp", "--client-name", "$cell"]`, and the environment `LBA_BIN=$lba`, `LBA_OUT_LOG=$run/lba-out.jsonl`, `LBA_TEST_ROOT=$root`, and `LBA_TEST_CHROME_HOME=$chrome_home`. The last two variables send the daemon of the client to the scratch Chrome and to the audit file of the session. `--client-name` is a flag of `lba mcp` (`internal/config/config.go:70`). So the `client` key of each audit line and the label of the tab group have the cell name, for each client. This is client config, and LBA gets no code for it. The name that each client sends by itself is in `spikes.md` (facts H3 and K8), and no run uses it.
- `test/acceptance/m3/clients/hermes/`, the expected first form (confirm against `spikes.md`):
  - `argv`: `hermes chat -Q -q $prompt -t lba --format stream-json --run-budget $limit_s`. The `-t` list has no `terminal`, `browser`, `computer_use`, or `file`.
  - `env`: `HERMES_HOME=$home`.
  - `files`: `$home/config.yaml` from `config.yaml` of the template, with `model.default: $model`, `model.provider`, `model.base_url`, and `mcp_servers.lba` with `command`, `args`, and `env`.
  - `modes.eager`: `tools.tool_search.enabled: "off"` in `config.yaml`. `modes.deferred`: no such key.
  - `endpoints.omlx`: provider `custom` with `base_url: http://127.0.0.1:8000/v1`. `endpoints.hosted`: the provider that the person named for the decision `hermes_hosted_credential` (`anthropic` or `openrouter`), as fact H12 of `spikes.md` records it, with the variable of that provider in `pass_env` (ruling R16). The person exports the key by hand in that variable on the remote Mac. The runner copies the variable to the client and to no other place: the record, the logs of the runner, and the dry-run output never print its value. If fact H12 says that a new `HERMES_HOME` needs files beside the variable, `files` copies the files that the fact names.
  - Where Hermes has a config key for a value of `sampling` (fact H15), `config.yaml` of the template sets it from the cell table.
  - `version`: the revision of the Hermes checkout. It must be `ae2a81c` (D20).
  - `stop`: the command that stops the gateway daemon of `$home`, from `spikes.md` (fact H7, "the daemon after a run").
- `test/acceptance/m3/clients/claude/`, the expected first form (confirm against `spikes.md`):
  - `argv`: `claude -p $prompt --mcp-config $run/mcp.json --strict-mcp-config --model $model --output-format stream-json --tools "" --no-chrome --allowedTools <pattern>`. The pattern is `mcp__lba__*` or `mcp__lba`: fact K3 of `spikes.md` says which.
  - `env`: `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0` (fact K6). The variable of the client home is the result of fact K14 of `spikes.md`. The expected first form is `CLAUDE_CONFIG_DIR=$home`.
  - `files`: `$run/mcp.json` with `mcpServers.lba`: `command`, `args`, and `env`.
  - `modes.eager`: `ENABLE_TOOL_SEARCH=false` (fact K10).
  - `endpoints.omlx`: `ANTHROPIC_BASE_URL=http://127.0.0.1:8000`, `ANTHROPIC_AUTH_TOKEN`, and `ANTHROPIC_MODEL=$model`, as fact K12 of `spikes.md` records for the Qwen cell.
  - `endpoints.hosted`: the smallest credential form that works with a new client home, as fact K14 of `spikes.md` records it: a key variable in `pass_env`, or the named files in `files`, copied into `$home`. If K14 says that a run with a new home keeps its credential, the block is empty.
  - Where Claude Code has a setting for a value of `sampling` (fact K15), the template sets it from the cell table.
  - `version`: `claude --version`.
- `test/acceptance/m3/clients/probe/`: the scripted baseline of T9 (D21). Its `argv` is `$bin/probe --calls $run/calls.json -- $lba mcp --client-name $cell`. Its file `calls.json` has four identical calls of the shape `variant` of #A1: `act` with the arguments `{"tab_id": 1, "action": "click"}`. The action `click` needs `ref` or `point` (`internal/daemon/variants.go:59-63`), and the check of the arguments comes before a tab is used, so each call returns `bad_args` and the tab id 1 needs no open tab. The cell `baseline` runs the task `t9-variant` of #A3, so the check `t9` of that task reads the tool `act`. The script ignores the prompt. It has no model, so `model_asked` and `model_served` are empty, and the served-model rule does not apply to this cell.
- **One run.** The steps, in order:
  1. Read the task from `test/acceptance/m3/tasks/<file>.json` (the shape of #A3). The reader is strict. It knows the seven keys of #A3, the optional key `time_limit_s`, and the two optional keys `answers` and `tool_timeout_s` of #B3, from the start. The runner replaces the four references of #A3 (`$base`, `$port`, `$pages`, `$chrome_home`) in `prompt`, `page`, and `check`. An unknown key, an unknown `check` form, an unknown reference, or a missing `prompt` is a table error, in both modes.
     - Before #B3 lands, this runner has no answer watcher. A real run of a task with `answers` then fails before the client starts, with the line `FAIL <run_id>: the task has answers, and this runner has no answer watcher (#B3)` and the exit code 1. A dry run prints the answers (see "The dry run"). So a task file with `answers` can merge before #B3.
     - The same holds for `tool_timeout_s`: before #B3 lands, a real run of such a task fails with the line `FAIL <run_id>: the task has tool_timeout_s, and the template has no tool_timeout (#B3)`.
  2. Make the run folder `$LBA_GATE_OUT/m3/<run_id>/`. The `run_id` is `<UTC time>-<cell>-<task>-<mode>-r<n>`. Make the client home `$run/home` and the empty working directory `$run/work`, and write the `files` of the template.
  3. Note the size of `server.log` and of the endpoint log. Do the audit file checks.
  4. Run `version`. Start the client with `argv` in a new process group, with its working directory in `$run/work` (ruling R1) and with no terminal on its stdin (D26). Its stdout and stderr go to `$run/client.log`. Write the entry of the client into `clients` of `session.json`.
  5. Wait for the exit of the client, at most `time_limit_s`. The limit is `time_limit_s` of the task, or else of the cell. At the limit, send SIGTERM to the process group, and SIGKILL after 10 seconds. The void tests of "The void rule" come before the time limit result (ruling R23): a run that reached the time limit with no served model answer, or whose Chrome stopped in the run, is `void` with the `void_reason` of that rule. It is no `fail`, and the grid repeats it. Each other run at the limit gets `result: "fail"`, `success: false`, `cause: "model_error"`, and `timed_out: true` (plan 5.2, rule 2). #B3 adds one test between the two: a run that is not void and that has a sign of a handover gets `user_step`.
  6. Run `stop`. Then read `$LBA_TEST_ROOT/state/sock/`. If a socket of a live pid stays after 10 seconds, the runner prints `FAIL <run_id>: lba mcp <pid> stays after the run`, writes the record with `result: "void"` and `void_reason: "daemon_stayed"`, ends the session, and exits 1 (plan 5.2, rule 1). A grid stops there with a non-zero exit, because the next run would not have a new daemon. It writes the run id into `voids` of the planned run and `"stopped": "daemon_stayed"` into the list file, and it adds no entry to `faults` (ruling R21). It does not repeat this run in the same call: a resume runs it again.
  7. Copy the new lines of `server.log` to `$run/server.log`, and the new lines of the endpoint log to `$run/endpoint.log`. Move the audit file to `$run/audit.jsonl`. Then stop and start the scratch Chrome, as "The session" says, so that the next run meets no tab group of this run.
  8. Run the checks of the task on `$run/server.log`, on `$run/audit.jsonl`, and on the file of a `file` check. The result `pass` comes from the checks, and from no other source. The text of the model has no effect on it.
  9. Call the counter of #A4 on `$run/audit.jsonl`, and take `calls`, `loops`, `bad_args`, and `repeated_failure` with the keys of #A4. `loops_unproven`, `repeats`, and `loop_runs` stay in the output of the counter and are no keys of the record.
  10. Write `$run/record.json`, write the run into the list file of the grid, and print `RUN <run_id> <result> calls=<n> seconds=<n>`.
- **The check forms.** The `check` of a task is one object or a list of objects. Each must hold.
  - `{"what": "report", "match": {...}, "count": <n>}`: lines of the server log of the run. A key of `match` reads a query key of `path`, the top key `host`, or `form.<field>` (`test/server/main.go:58-65`). The rule is that of `test/README.md`, "Reading a report": parse `path` as a URL query, and do not match a substring. With no `count`, one line or more must match. `count: 0` wants none.
  - `{"what": "t9", "tool": "<name>"}`: the audit file of the run has the T9 signature for that tool. The runner takes it from the keys `t9.signature` and `t9.tool` of the counter (#A4): three `end` lines with the code `bad_args`, and then one with `repeated_failure`.
  - `{"what": "file", "path": "<path>"}`: the file exists when the client ended, before a cleanup.
  - #A3 owns these three forms and writes the checks. This issue adds no form. The form `audit` with a list of codes does not exist.
- **The record.** `record.json` has the keys of plan 5.1:
  ```json
  {"run_id": "20261201T101500Z-claude-sonnet-t8-form-deferred-r1", "cell": "claude-sonnet", "client": "claude", "client_version": "2.1.331",
   "mode": "deferred", "model_asked": "claude-sonnet-5-5", "model_served": "claude-sonnet-5-5", "task": "t8-form",
   "result": "pass", "success": true, "cause": null, "void_reason": null, "timed_out": false,
   "calls": 8, "loops": 0, "bad_args": 0, "repeated_failure": 0, "fake_calls": 0, "client_stopped_calls": 0,
   "t9_next": null, "endpoint_error": null, "result_bytes": null, "context_tokens": null, "seconds": 41}
  ```
  - Each later draft uses these names and adds no key to the record.
  - `cell` is the id of the cell in the cell table (ruling R5). Each `jq` filter of a later draft selects a run by `cell`, and never by the text of a model id.
  - `endpoint_error` is `null`, or the first error line of the endpoint in the run, cut to 300 characters (ruling R3). See "The void rule".
  - `result` is `pass`, `fail`, `void`, or `client_stopped` (plan 7.4). `success` is `true` only with `result: "pass"`.
  - `cause` is set only with `result: "fail"`. It is `model_error` for each `fail` of this issue, and #B3 adds `missing_action` and `user_step`. A `pass`, a `void`, and a `client_stopped` record have `null`.
  - `client` is the client of the cell (`hermes`, `claude`, or `probe`). The cell name is in `cell` and in `run_id`, and it is the `client` key of the audit lines.
  - `model_asked` is the `model` of the cell, the plan id. `model_served` is the text that the endpoint answered.
  - `result_bytes` and `context_tokens` are `null` in this issue. #B4 fills both in `record.json`, and it keeps the detail for each call in `measures.json`.
  - `void_reason` is one of `client_failed`, `endpoint_failed`, `chrome_failed`, `daemon_stayed`, and `model_mismatch`.
  - The values in the sample are an example of the form. They are not a result.
- **The void rule (plan 5.2, rule 3).** A run is void when the client does not start or exits before it sends a prompt to the endpoint, when the endpoint is down or refuses the first model request of the run (a connection error, a server error, or an HTTP 4xx status with no served answer before it: `endpoint_failed`), when the Chrome of the session stops in the run, or when `model_served` differs from `served_expect` of the cell. The void tests come before the time limit result of step 5 (ruling R23). A run that reached its time limit with no served model answer is void: `client_failed` when the client sent no model request, and `endpoint_failed` when it sent one. A run whose Chrome stopped is void with `chrome_failed`, also when the client then ran to the time limit. The exact error lines of each client and endpoint come from `spikes.md`, and the texts of a refusal for a context limit or a memory limit are in `limit_texts` of the cell. A void run gets no cause and is not in a rate. A grid repeats a void run at most 2 times, each with a new `run_id`, and keeps each void record in its folder and in the key `voids` of the list file. A run with `void_reason: "daemon_stayed"` is the exception: the grid stops at once (step 6). If the third try is void too, the grid prints `VOID <cell> <task>: <void_reason>`, goes on with the next planned run, and exits 1 at its end. The gate step then halts and asks the person (#A7, #B5).
  - A refusal of the endpoint after a served answer is no void (ruling R3). If the endpoint served one model answer or more in the run, and then refuses a request with an HTTP 4xx status whose error line matches an entry of `limit_texts` of the cell (a context limit or a memory limit), the record has `result: "fail"`, `success: false`, `cause: "model_error"`, and the error line in `endpoint_error`. Reason: the context of that model grew past what its server takes, and that is a result of the cell (UC20), not a fault of the harness. Such a run is in the rate, and the grid does not repeat it. A connection error or an HTTP 5xx status after a served answer stays `void` with `endpoint_failed`.
  - Each other HTTP 4xx status after a served answer is `void` with `endpoint_failed` (ruling R23): the error line matches no entry of `limit_texts`. Examples are 401 and 429 of the hosted API. Reason: a bad credential or a rate limit is a fault of the harness or of the endpoint, and it is no result of the model. With an empty `limit_texts`, the match for a `fail` is the status 400 or 413 from the endpoint of the cell, and each other 4xx status is void.
- **The served model (plan 5.3, CC2).** `model_asked` is the `model` of the cell, the plan id. The runner compares `model_served` with `served_expect` of the cell, as exact text (ruling R5), and never with `model_asked`: the endpoint can answer with another form of the same model. `model_served` comes from the answer side of the endpoint, and never from the config or from the request of the client. The source of each client and endpoint is the fact that the spikes record: H13 of #A1 for Hermes, and K13 of #A2 for Claude Code. The key `served` of the template holds it.
  - The first form to try, for both endpoints, is the `model` field of the response, as `client.log` holds it. For Claude Code the expected first form is the `message.model` of the assistant lines of `stream-json`. For Hermes it is the line that fact H13 records.
  - The request line of the oMLX server log (`Anthropic Messages request: model=...`) names the model that was asked, and not the model that was served. So it is no source. The runner still copies the lines of the oMLX log of the run (`~/.omlx/logs/server.log` on the remote Mac, as the expected first form) to `endpoint.log`, for #A6 and #B4.
  - A run with two different served models, with none, or with a served model that is not `served_expect`, is void with `model_mismatch`.
  - A cell for which `spikes.md` records "no source" has no `served` value. Each run of that cell is void with `void_reason: "model_mismatch"`, and #CC2 halts and asks the person.
- **Fake calls and client-stopped calls (D9, plan 5.2, rule 4).** The key `calls` of the template tells the runner how to read the tool calls of the model from `client.log`: the line type, and the name prefix of an LBA tool. The line forms are facts of `spikes.md`: H14 for Hermes and K5 for Claude Code. The expected first form for both clients is a `tool_use` line of `stream-json` with a name that starts with `mcp__lba__`. For each such call with no `start` line in the audit file:
  - If `client.log` has an error result of the client for it, it counts in `client_stopped_calls`.
  - Else it counts in `fake_calls`.
  - A T9 run whose audit file has no `end` line of the tool of its `t9` check, and whose `client.log` has one client-stopped call or more, gets `result: "client_stopped"`. It is not a pass, and it has no cause. A T9 run with no `end` line of that tool and no client-stopped call is a `fail`.
  - In the deferred mode of Hermes, a `tool_search` or `tool_describe` call is no LBA call, and the runner does not count it.
- **`t9_next` (D21).** For a task with `test: "T9"`, the value is the key `t9.next` of the counter (#A4): `none`, `changed`, or `same`. #A4 owns the rule, and the runner does not read the audit lines a second time. With no `repeated_failure` line the counter has no `t9` block, and the value is `null`. For each other test the value is `null`.
- **Chain faults.** Each one prints `FAIL <run_id>: <reason>` and makes the exit code 1:
  - The check holds and `calls` is 0: the page changed and the audit file has no call.
  - `calls` differs from the count of `start` lines in `$run/audit.jsonl`.
  - A daemon stays (step 6). It prints the line and makes the exit code 1, but it is no count fault: the list file has it as `stopped: daemon_stayed` and in `voids`, and not in `faults` (ruling R21).
- **Chain rows.** The folder `test/acceptance/m3/chains/` holds one JSON file for each chain issue of M-A (`cc1.json`, `cc2.json`, `cc3.json`), as the gate table of M2.2 holds one file for each issue. The chain issues of M-B write their rows as commands in `test/acceptance/M3.md` (#CC4, #CC5) or as gate rows (#CC6), and they add no file here. Each file is one JSON array of rows:
  ```json
  {"id": "CC1-claude", "claim": "CC1", "test": "T8", "cell": "claude-sonnet", "task": "t8-form", "mode": "", "need": "one",
   "expect": {"record": {"success": true}, "served": true,
              "report": {"match": {"page": "t8-form2", "ev": "submit"}, "count": 1}, "t9": {"tool": "act"}, "min_calls": 1}}
  ```
  - A row selects the runs of a grid with its `test`, `cell`, `task`, and `mode`. An empty `mode` takes each mode. A row reads only the runs of record of the list file of the grid (see "The list file of a grid"). So a void run is never selected, and a run of another grid or of another issue in the same folder is never selected.
  - A grid evaluates only the rows whose `cell` is inside its `--cell` filter and whose `task`, when the row names one, is inside its `--task` filter. A row outside the filter prints no line and does not change the exit code. With no filter, each row of the test is inside.
  - `need` is `one` (one selected run or more meets `expect`) or `each`.
  - `expect.record` compares keys of the record. `expect.served` with `true` wants `model_served` of the record to equal `served_expect` of the cell of the run, and not to be empty. `expect.report` and `expect.t9` are the check forms `report` and `t9` of #A3, on the files of the run. A real row of T8 has no `expect.t9`. `expect.min_calls` is a lower limit of `calls`.
  - After its runs, a grid prints `PASS <row id>` or `FAIL <row id>: <reason>` for each row of its test. A row with no selected run prints `FAIL <row id>: no run`, or `SKIP <row id>: <cause>` when its cell has `skip`. A `FAIL` makes the exit code 1. Each line also goes into the key `rows` of the list file.
  - `accepted` is an optional key of a row: a text of the form `<date>: <cause>`. It is the data form of a row that failed for a recorded cause that the person accepted (#CC1, #CC2, #CC3). A row with `accepted` is still evaluated. If it meets `expect`, it prints `PASS`. If it does not, it prints `SKIP <row id>: accepted <date>: <cause>` in the place of `FAIL`, and it does not change the exit code. Only the orchestrator writes the key, with the answer of the person and its date, and the same text is in the chain section of `test/acceptance/M3.md`. After the orchestrator wrote the key, the gate subagent runs `clientrun grid --resume <list file>` (#A7), so that the key `rows` of the list file gets the `SKIP` line.
  - The sample shows the form. Its values are not a row of this issue.
- **The list file of a grid (ruling R6).** Each `clientrun grid` call with `--test` writes one list file, `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json`, at its start, and writes it again after each run:
  ```json
  {"test": "T8", "started": "20261201T101500Z", "commit": "<git rev-parse HEAD>", "stopped": null,
   "runs": [{"cell": "claude-sonnet", "task": "t8-form", "mode": "deferred", "n": 1,
             "record": "20261201T101500Z-claude-sonnet-t8-form-deferred-r1", "voids": [], "skip": null}],
   "rows": [{"id": "CC1-claude-sonnet", "result": "PASS", "reason": ""}], "faults": []}
  ```
  - `runs` has one entry for each planned run. `record` is the run id of its record of record: the one record of that planned run that is not void. It is `null` while the planned run has none. `voids` has the run id of each void try. `skip` is `null`, or the cause from `skip` or `skip_tasks` of the cell table.
  - `stopped` is `null`, `daemon_stayed`, or `signal`. It is the state of the last call that wrote the file. `--resume` sets it to `null` when it starts, and sets it again only if that call stops (ruling R21). So a grid that stopped, and that a resume then ran to its end, has `null`.
  - `rows` has the last result of each chain row that the grid evaluated: `PASS`, `FAIL`, or `SKIP`, with the reason.
  - `faults` has one entry for each of the two count faults of "Chain faults" (a check that holds with `calls` 0, and a `calls` that differs from the count of `start` lines): `{"run": "<run_id>", "reason": "<text>"}`. No resume repairs such a fault, because that run has its record of record. A daemon that stays is no entry here: it is recorded as `stopped: daemon_stayed`, and its run id is in `voids` (ruling R21).
  - A pair run of T25 has two entries, one for each of its two records.
  - `clientrun grid --resume <list file>` reads the test, the planned runs, and the filters from the list file. It runs only the planned runs with `record: null` and `skip: null`, with a new count of void tries, and it reads the cell table again, so a new `skip` or `skip_tasks` value takes effect. It sets `stopped` to `null` when it starts, and it sets `stopped` again only if it stops (ruling R21). It writes the same list file, and at its end it reads the chain row files again, evaluates the chain rows again over all runs of record of the file, and writes the key `rows`. So a new `accepted` key of a row takes effect. It must run in the `--out` folder of the list file. With no open run (no planned run with `record: null` and `skip: null`), a resume starts no session, no Chrome, no client, and no model call: it only evaluates the rows again and writes `rows` (ruling R24). So a grid that stopped (`daemon_stayed`, a signal, or a third void try) goes on with no repeat of a run that has its record.
  - A run of record is the only run that a rate, a table, a chain row, or a command of a later draft reads. The commands of #CC4 and #CC5 and the report steps of #A7, #B5, and #C1 take the run ids from the list file. They never read each `record.json` of a folder.
  - `clientrun run` writes no list file. The live trial runs of an issue use their own output folder, and never the folder of a gate step (#A7).
- **The dry run.** With `--dry-run`, the runner reads the cell table, the templates, the task file, and the chain rows, and prints `RUN <cell> <task> <mode> r<n>` for each planned run, the `argv` of each with the references that it can fill, one line `CWD $run/work` with the working directory of the client, and `ROW <row id>` for each chain row. For each entry of the key `answers` of a task it prints one line `ANSWER <task id> <prompt> <click> after_ms=<n> times=<n>`. A dry run writes no list file. #B3 adds the lines `NEEDS` and `PAIR`. It starts no Chrome, no server, no client, and no model call, and it runs no preflight. A table error fails it with exit 1.
- `test/README.md`: a section "`test/gate/clientrun`" after the section of `gaterun`: the verbs, the cell table, the template keys, the working directory, the tee wrapper, the check forms, the record, the chain rows, the list file with `--resume`, `session.json` with `clean`, and the lines of a run. `test/gate/README.md`: the path table and the output files.

## Blocked by
- #A0
- #A1
- #A2
- #A3
- #A4

## Rollout order
Wave 3 of plan section 7.2. It blocks #A6, #CC1, #CC2, and #CC3 (wave 4), and #A7 (wave 5). #B3 extends the runner in wave 7. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2).

## Proves
Proves: UC1, UC5, UC6, UC7; TBD-4 of plan section 6 (the seed step, live); infrastructure for CC1, CC2, CC3, and gate step G-A

## Acceptance criteria
- [ ] `make gate-tools` builds `test/gate/bin/clientrun`, and the pin `gateToolCalls` has the new line.
- [ ] The change touches no file under `cmd/`, `internal/`, `extension/`, or `schema/`, but for the pin in `cmd/lba/build_test.go`.
- [ ] After `make gate-run-tools`, `test/gate/bin/clientrun grid --test T8 --dry-run` prints one `RUN` line for each planned run: 5 tasks, 2 runs, each cell with no `skip`, and each of its `t8_modes`. It starts no Chrome, no client, and no server, and it passes on a locked screen.
- [ ] `test/gate/bin/clientrun run --cell claude-sonnet --task <a T8 id> --dry-run` prints the `argv` of the client with `--strict-mcp-config`, the line `CWD` with a path that ends in `/work`, and the LBA entry with the command `lba-tee.sh`, the arguments `mcp --client-name claude-sonnet`, and `LBA_BIN`, `LBA_OUT_LOG`, `LBA_TEST_ROOT`, and `LBA_TEST_CHROME_HOME`.
- [ ] The working directory (ruling R1). On the remote Mac, in one run of `claude-sonnet` and in one run of `hermes-qwen`, each started from the root of this repository: `git -C <run folder>/work rev-parse --show-toplevel` fails, and the first model request of the run has no line of the `CLAUDE.md` of the repository, or of its `AGENTS.md` when it has one. The request comes from the source of fact K16 or H16 of `spikes.md`. The check is `grep -cFf <(awk 'length($0) >= 40' CLAUDE.md) <the request file>`, and it prints `0`. If the fact says "no source" for that place, the PR shows the working directory of the client process in its place (`lsof -a -p <pid> -d cwd`), and says so.
- [ ] The filter of the chain rows. On a copy of the tables (`--cells`) with two chain rows of T8 for two cells: `clientrun grid --test T8 --cell <the first cell> --dry-run` prints `ROW` for the row of that cell only. A live or scripted grid with that filter prints no line for the row of the other cell, and the exit code is 0 when the first row passes.
- [ ] A dry run fails with exit 1, and names the file, for each of: an unknown cell, an unknown task id, an unknown key in a template, an unknown key in a task, an unknown `check` form, and a chain row with an unknown key.
- [ ] On a copy of the tables (`--cells`) with one task that has `"answers": [{"prompt": "download", "click": "Allow download"}]` and `"time_limit_s": 180`: the dry run prints `ANSWER <task id> download Allow download after_ms=600 times=1` and no table error. Before #B3 lands, the real run of that task prints `FAIL <run_id>: the task has answers, and this runner has no answer watcher (#B3)` and starts no client.
- [ ] The runner refuses an `lba` with no tag `lbatest`: with `--bin` on a folder that has `./lba` of `make build`, it prints a `FAIL` line and starts no program.
- [ ] `TestWrongCheckFailsTheRun` passes (see Test strategy).
- [ ] On the remote Mac, after `make gate-preflight`: `test/gate/bin/clientrun run --cell baseline --task t9-variant --out "$LBA_GATE_OUT"` exits 0. The output has one `SEED` line with `answered` for each loopback host: `SEED 127.0.0.1:<port> answered`, `SEED localhost:<port> answered`, and `SEED [::1]:<port> answered`. This is the first live run of the seed step for M3, and it closes TBD-4 of plan section 6 (ruling R15): the PR shows the three lines. `$LBA_GATE_OUT/m3/<run_id>/audit.jsonl` has four `end` lines of `act` with the codes `bad_args`, `bad_args`, `bad_args`, `repeated_failure`, each with `"client":"baseline"`. `record.json` has `result: "pass"`, `calls: 4`, `bad_args: 3`, `repeated_failure: 1`, and `t9_next: "none"`.
- [ ] On the remote Mac: `test/gate/bin/clientrun run --cell claude-sonnet --task <a T8 id> --out "$LBA_GATE_OUT"` writes `record.json` with each key of the record above, `client.log`, `endpoint.log`, `server.log`, `lba-out.jsonl`, and `audit.jsonl`. The record has `cell: "claude-sonnet"`, `client_version`, and `mode`, its `model_served` equals `served_expect` of the cell, and `calls` equals the count of `start` lines in `audit.jsonl`. Each line of `audit.jsonl` has `"client":"claude-sonnet"`.
- [ ] The same command with `--cell hermes-qwen` writes the same six files. With `--mode eager` the record has `mode: "eager"`, and `$run/home/config.yaml` has the eager key of the template.
- [ ] After each of these runs, `$LBA_TEST_ROOT/state/sock/` has no socket of a live pid, and the run output ends with the line of `scratch stop --pass`. The pids of the real Chrome are the same before and after the run.
- [ ] Two runs in one grid have two audit files, and no line of the first run is in the file of the second. The PR shows the `id` values of both files. No line of either file has the tool `browser_status` of a ready loop: `$LBA_GATE_OUT/m3/setup-audit.jsonl` has the lines of the session steps and of the restart between the two runs.
- [ ] The audit guard (ruling R20). A dry run with no `LBA_TEST_ROOT` in the environment (`env -u LBA_TEST_ROOT test/gate/bin/clientrun grid --test T8 --dry-run`) touches no file under `~/Library/Application Support/lba/`: `ls -lT` of that folder and of its `sock/` folder prints the same lines before and after (or the folder is absent both times), and `shasum -a 256` of its `audit.jsonl` prints the same hash when the file exists. A real run of a cell with `chrome: false`, on a copy of the tables and with no `LBA_TEST_ROOT` in the environment, prints one `FAIL` line that names `LBA_TEST_ROOT`, starts no client, and moves and removes no file.
- [ ] The tab group between runs (ruling R8). In a grid of two runs, a read of the window with `uidrive list <pid>` before the client of the second run starts shows no header that starts with `agent · ` or with `disconnected · `. The PR shows the read.
- [ ] The tee source (ruling R4). In a run of `hermes-qwen` on the task `t8-links`, `lba-out.jsonl` has one `tools/call` response whose text block is over 5,000 bytes, and that line parses as JSON. The PR shows the byte length of that text block beside the length of the `output` of the same result in `client.log`.
- [ ] The list file (ruling R6). A grid of two tasks writes one file `$LBA_GATE_OUT/m3/grid-<UTC>-T8.json` with one entry in `runs` for each planned run, each with the run id of its record. After a grid that a `kill -INT` stopped in its second run, `clientrun grid --resume <list file>` runs only the runs with `record: null`, and the list file then has a record for each planned run and no second record for the first. After the resume, `jq '.stopped, (.faults | length)'` on the list file prints `null` and `0` (ruling R21). One more `clientrun grid --resume <list file>`, now with no open run, starts no session: its output has no line of `scratch prepare` and no `RUN` line, and the list file has the key `rows` with the same run ids in `runs` (ruling R24).
- [ ] The signal handler (ruling R13). `kill -TERM` of `clientrun` in a run of `hermes-qwen` leaves, within 30 seconds, no process of the client, no `lba mcp` of the run, no test server, and no scratch Chrome: `scratch pid` exits 1. The list file has `"stopped": "signal"`. Before the signal, `session.json` has one entry in the list `clients`. After a `kill -KILL` of `clientrun` in a run, `session.json` has no `"ended": true`, and `clientrun clean <out folder>` prints one `CLEAN` line for each process that still lived and leaves none.
- [ ] With `time_limit_s` set to 5 in a copy of the cell table (`--cells`), a run of `hermes-qwen` ends within 20 seconds after the limit, the record has `timed_out: true`, `result: "fail"`, `success: false`, and `cause: "model_error"`, and no process of the client stays.
- [ ] With the endpoint of a cell set to a port that refuses, the run is void with `void_reason: "endpoint_failed"`. A grid repeats it 2 times, prints `VOID`, and exits 1. No void record is in a rate, and the list file has the three run ids in `voids` and `record: null`.
- [ ] A refusal after a served answer (ruling R3), shown with a script in the place of the endpoint or of the client, on a copy of the tables: the first model request gets an answer, and the second gets an HTTP 400 with a text that is an entry of `limit_texts` of the cell in that copy. The record has `result: "fail"`, `cause: "model_error"`, and the error line in `endpoint_error`, and the grid does not repeat the run. With the HTTP 400 on the first request, the record has `result: "void"` and `void_reason: "endpoint_failed"`. With an HTTP 401, and then with an HTTP 429, on the second request, each with a text that matches no entry of `limit_texts`, the record has `result: "void"` and `void_reason: "endpoint_failed"`, and the grid repeats the run (ruling R23).
- [ ] The void tests come before the time limit (ruling R23), shown with scripts on a copy of the tables: a client script that gets no served answer and runs to a time limit of 5 seconds has a record with `result: "void"`, and no record with `result: "fail"`. A client script that got one served answer and then runs to the limit has `result: "fail"`, `cause: "model_error"`, and `timed_out: true`.
- [ ] With `served_expect` of a cell set to a text that the endpoint does not answer, in a copy of the cell table, the run is void with `void_reason: "model_mismatch"`, and its `model_asked` is still the plan id of the cell.
- [ ] With `"skip_tasks": {"t8-links": "<a cause>"}` on one cell in a copy of the cell table, the dry run prints `SKIP <cell> t8-links: <a cause>` and no `RUN` line for that task in that cell.
- [ ] A chain row with `"accepted": "<date>: <cause>"` that does not meet its `expect` prints `SKIP <row id>: accepted <date>: <cause>`, and the grid exits 0 when no other row fails. The test of this issue or a scripted grid shows it.
- [ ] With a `stop` command that does nothing, in a copy of the Hermes template, and a Hermes gateway that keeps its `lba mcp`: the run prints `FAIL <run_id>: lba mcp <pid> stays after the run`, the record has `result: "void"` and `void_reason: "daemon_stayed"`, and a grid of two runs stops after the first with a non-zero exit. The list file then has `"stopped": "daemon_stayed"`, the run id in `voids` of that planned run, and no entry in `faults` (ruling R21). If fact H7 of `spikes.md` says that no `lba mcp` stays with no stop step, the PR says so and shows the same result with a script client that leaves a child `lba mcp`.
- [ ] No file of the output folder has the value of a credential, and the dry-run output has none. The PR shows a search of the run folders for the first 8 characters of the key, with no match. The PR text itself does not have these characters: it shows only the command and the count 0.
- [ ] `test/README.md` has the verbs, the cell table with `served_expect`, `limit_texts`, `sampling`, and `skip_tasks`, the template keys, the working directory, the tee wrapper, the check forms, the record keys, the chain row form with `accepted`, the list file with `--resume`, and `session.json` with `clean`.
- [ ] `make test-fast` passes, and `make test` and `make vet` pass one time before the merge.
- [ ] The first real task in the Qwen cell (ruling R3; moved here from #A2 on 2026-11-25). When `spikes.md` records K12 as "possible", the first live run of this issue is `test/gate/bin/clientrun run --cell claude-qwen --task t8-links --out <trial folder>`. The PR shows `record.json`, the largest prompt size in tokens from `endpoint.log`, and the count of lines of `endpoint.log` with a 4xx status. If the endpoint refused a request after a served answer, the record has `result: fail`, `cause: model_error`, and `endpoint_error` with the error line, and the issue asks the person whether the cell or the task gets a `skip` or a `skip_tasks` entry in `cells.json`. The result of the task (pass or fail) does not fail this criterion.

## Test strategy
Plan D2 and spec 10.1 apply. This issue is harness code, so it gets no unit test and no test through a fake (rule 4). The one exception of rule 4 holds for this runner, because it is a second runner with its own result rules: `test/gate/clientrun/clientrun_test.go` has the one test `TestWrongCheckFailsTheRun`. It needs no Chrome and no model. It runs `clientrun grid` on a cell table with one cell with `chrome: false`, a template whose client is a shell script, one task with a `report` check, and one chain row that wants `success: true`. It has two cases:
- The script makes no call and prints "done". The record has `success: false`, the output has `FAIL <row id>`, and the exit code is 1.
- The script writes one `start` line and one `end` line to the audit file, and sends the report that the check wants to the test server. The output has `PASS <row id>`, and the exit code is 0.

The test has the tag `lbatest`, so `make test` runs it and `make test-fast` does not. The pin `gateToolCalls` changes, because the recipe changes. The templates, the cell table, and the chain row code get no test: the dry run and the live runs of the criteria find their faults. Rule 7: the reason for a second runner is in the Context. The real grid run is gate step G-A (#A7).

---

## A6. Title: `P13-lba-m3: The tool name compare and the tool list size for each client`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 5, rule R5, section 8, and section 11 ("Hermes as a client"). Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Base check: #A0. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

Spec section 11 says that the tool names of LBA must be checked against the built-in names of each client in M3, and that a record of the tool size must name the mode. `make toolsize` measures only the list that `lba` serves over MCP (`test/investigate/toolsize.go`). It does not measure what a client sends to the model: a client adds a name prefix, its own tools, and in the deferred mode a catalog in place of the schemas. The research has two unproved statements on Hermes: the stand-in run of 2026-10-28 saw a dropped tool, and a code read of revision `ae2a81c` says that no name can match (research C3). #A1 settles this with one live run. This issue measures each cell.

The live part of this issue starts Hermes, oMLX, and a model. It runs on the remote Mac, where `/Users/cleo` exists (plan D13).

Where a client shows the tool list that it sends to the model is a fact of the spike record `test/acceptance/m3/spikes.md`: facts H5, H6, and H16 of #A1 for Hermes, and facts K2, K10, and K16 of #A2 for Claude Code. H16 and K16 name, for each endpoint and each mode, the one command that prints the full `tools` array of the first model request, or "no source" (ruling R10). The forms below are the expected first forms. Confirm each against `spikes.md`.

Decisions: D4, D5, D10, D13. The line numbers are from `origin/project/12` at 059a030.

Goal: The author reads one table that shows, for each client and mode, which LBA tools reach the model, whether a name matches a built-in name, and whether the tool list is under 3,000 tokens.

## Use cases served
See the epic.
- UC8: As the author, I compare the LBA tool names with the built-in tool names of each client, so that a match is found before a run.
- UC9: As the author, I measure the tool list that each client sends to the model, so that the record shows whether it is under 3,000 tokens (R5).

## Scope
**In:**
- One capture of the tool list that the client sends to the model, for each cell and each mode of that cell.
- The verb `investigate clientsize`, which measures a captured list with the method of `make toolsize`.
- The name compare for each client.
- The table "Tool names and tool size" in `test/acceptance/M3.md`.

**Out:**
- The runner and the files `client.log` and `endpoint.log` of a run (#A5).
- The size of the list that `lba` serves: `make toolsize`, which #A0 runs.
- The spike on the name collision in Hermes (#A1). This issue uses its record.
- A change of a tool name or of a tool schema. If a name matches a built-in name, this issue records it, and #C3 files the finding.
- The record form `test/acceptance/M3.md` as a whole (#A7). This issue adds one section. If #A7 is not merged yet, this issue makes the file with only that section.
- The context size of a task (#B4).
- Any change in `cmd/`, `internal/`, `extension/`, or `schema/`.

## Concrete changes
- **The capture.** For each cell with no `skip`, and for each mode of that cell (`t8_modes` of `test/acceptance/m3/cells.json`), take one run of #A5 with one T8 task: `test/gate/bin/clientrun run --cell <cell> --task <a T8 id> --mode <mode> --out "$LBA_GATE_OUT"`. `LBA_GATE_OUT` is a folder of this issue, and never the folder of a gate step (#A7). The result of the task does not matter. From the run folder, write the tool list of the first model request to `$LBA_GATE_OUT/m3/toolsize/<cell>-<mode>.json`: the JSON array of the tool objects, byte for byte as the client sent it. The source is the command of fact H16 or K16 of `spikes.md` for the endpoint and the mode of the run. Screenshots are off in each run, as in each grid run. The expected first forms:
  - A cell with `endpoint: omlx`: the request body in `endpoint.log`, when the oMLX log level holds it.
  - A cell with `endpoint: hosted`: the request as a debug log of the client holds it. For Claude Code, the `system/init` line of `stream-json` gives the names, and it does not give the schemas.
  - If fact H16 or K16 says "no source" for the endpoint and the mode of a row, or its command prints no array, the row says `not captured` with the cause from the fact. Names alone give the name compare and no size. A size from another cell does not stand in for it. A `not captured` row in the eager mode leaves UC9 with no measure for that cell. So it is a named line below the table, and the issue halts and asks the person before it closes.
- `test/investigate/main.go:17-18`, `:33-36`: one more verb, in the usage text and in the switch:
  ```
  investigate clientsize --tools <file> --prefix <name prefix>
  ```
  `test/investigate/clientsize.go` (a new file) reads the JSON array of `--tools` and prints:
  ```
  method bytes/4 rounded up
  tool <name> bytes=<n> tokens=<n>
  measured list=all tools=<n> bytes=<n> tokens=<n> over_budget=<bool>
  measured list=lba tools=<n> bytes=<n> tokens=<n> over_budget=<bool>
  ```
  - The size of a list is the byte length of its JSON text, and the size of a tool is the byte length of its object. This is the rule of `make toolsize`, which takes the byte length of the `tools/list` result (`toolsize.go:205`, `:211`).
  - It uses `tokens`, `budgetTokens`, and `tokenMethod` of `toolsize.go:21-23` and `:106`: bytes/4 rounded up, with the budget 3,000. A list of exactly 3,000 tokens is over (`toolsize.go:103`).
  - `list=lba` holds the tools whose name starts with `--prefix`. The expected prefix for both clients is `mcp__lba__` (confirm against `spikes.md`).
  - It exits 0 when it wrote the report, also when a list is over the budget, as `make toolsize` does. It needs no Chrome, no `swiftc`, and no `lba`.
- **The LBA names.** The list is the default tool list of `lba` on `main`: the names of the `measured screenshot=off` run of `make toolsize`, from the base record `test/acceptance/m3/base.md` (#A0). The expected count is 13 (plan section 6, TBD-1).
- **The name compare.** For each client:
  - The built-in names are the names in the captured list with no LBA prefix. For Hermes, add the names of each built-in toolset in `toolsets.py` of the checkout at `ae2a81c`, because the `-t` list of a run leaves toolsets out. For Claude Code, add the `tools` of the `system/init` line of a run with no `--tools ""`.
  - Row 1, the bare name: an LBA name that equals a built-in name.
  - Row 2, the sent name: an LBA name with the prefix of the client that equals a built-in name.
  - Row 3, the drop: an LBA name that is not in the captured list. In the deferred mode, the name must be in the catalog that the client sends in place of the schemas. `spikes.md` says where the catalog is.
  - Row 4, the same word: a built-in or other tool with the same bare name as an LBA tool behind another prefix, for example `navigate`, `read_page`, and `find` of the Claude in Chrome tools. `--strict-mcp-config` and `--no-chrome` must keep them out of a run, so the expected count in a captured list is 0.
- `test/acceptance/M3.md`, section "Tool names and tool size": one table, one row for each cell and mode:

  | Cell | Mode | Client version | LBA tools sent | Dropped | Bare name match | Sent name match | All tools | All tokens | LBA tokens | Under 3,000 | Source |
  |---|---|---|---|---|---|---|---|---|---|---|---|

  - "LBA tokens" in the deferred mode is the size of the LBA part that the model gets with the first request: the catalog lines of LBA, if the client sends them as tool objects, else `0` with a note that names the catalog.
  - "Under 3,000" reads the LBA tokens of an eager row. Spec section 11 says that the budget is for a client that sends the list eagerly. A deferred row has `n/a`.
  - "Source" names the file of the capture and the date.
  - Below the table: the number of `make toolsize` from `base.md`, so that a reader sees the cost of the prefix and of the wrapper of each client.
- `test/README.md`, section "`test/investigate`": the verb `clientsize` and its lines.

## Blocked by
- #A0
- #A1
- #A2
- #A5

## Rollout order
Wave 4 of plan section 7.2, beside #CC1, #CC2, and #CC3. It blocks #A7 (wave 5). Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). A live trial run of this issue uses an output folder of its own, and never the folder of a gate step (#A7). The order of the live turns in wave 4 is #A6, #CC1, #CC2, #CC3.

## Proves
Proves: UC8, UC9

## Acceptance criteria
- [ ] After `make investigate-tool`, `test/gate/bin/investigate clientsize --tools <file> --prefix mcp__lba__` prints the `method` line, one `tool` line for each tool, and the two `measured` lines. On a file with one tool object of 8 bytes it prints `tokens=2`.
- [ ] On a list whose LBA part has 12,000 bytes, the line `measured list=lba` has `tokens=3000 over_budget=true`, and the exit code is 0.
- [ ] `$LBA_GATE_OUT/m3/toolsize/` has one file for each cell and mode with a capture: `hermes-qwen-deferred`, `hermes-qwen-eager`, `hermes-sonnet-deferred`, `hermes-sonnet-eager`, and one for each mode of `claude-qwen` and of `claude-sonnet`. A cell with `skip`, and a cell with no source, has a row with the cause in place of the file.
- [ ] The section "Tool names and tool size" of `test/acceptance/M3.md` has one row for each cell and mode of the cell table, with the client version, the date, and the source.
- [ ] Each eager row has "LBA tools sent" equal to the count of `base.md`, and "Dropped" 0. If a row has a dropped tool, the row names the tool, and the issue halts and asks: a dropped tool makes each task that needs it fail for a reason of the client.
- [ ] Each row has the two name match cells filled: `0`, or the names. The Hermes rows cite the revision `ae2a81c`.
- [ ] Each eager row has "Under 3,000" as `yes`, `no`, or `not captured`. A `yes` or a `no` comes from the `measured list=lba` line. A `no` is a finding for #C3, and it does not fail this issue. A `not captured` has the cause from fact H16 or K16, a named line below the table ("UC9 is not measured for `<cell>` in the eager mode: `<cause>`"), and a comment on the issue that asks the person. The issue does not close before the answer.
- [ ] Each "Source" cell names the command of fact H16 or K16 that gave the capture.
- [ ] No captured list of a run has a tool with the bare name `navigate`, `read_page`, or `find` behind a prefix that is not the LBA prefix.
- [ ] The change touches no file under `cmd/`, `internal/`, `extension/`, or `schema/`.
- [ ] `make test-fast` passes, and `make test` and `make vet` pass one time before the merge.

## Test strategy
Plan D2 and spec 10.1 apply. The verb `clientsize` is harness code, so it gets no test of its own (rule 4). It is not the runner, so the exception of rule 4 does not apply. The two commands of the first two criteria, with their output in the PR, find a fault of the count. The captures are live runs on the remote Mac, and they add no script and no verdict file (rule 3). The existing tests of `test/investigate` must still pass, because the usage text changes: `make test` shows it.

---

## CC1. Title: `P13-lba-m3: Chain: one cell, one task`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8). Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Base check: #A0. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

This is the chain issue of chain claim CC1 of the contract (plan 5.3). It owns the claim in far-end terms. It adds its rows in the file `test/acceptance/m3/chains/cc1.json`. The runner `clientrun` of #A5 reads the rows after the runs of a grid. This issue adds no script, no verdict file, and no test of its rows (spec 10.1, rules 3 and 4).

The run of this chain starts Hermes, Claude Code, oMLX, and a model. It runs on the remote Mac, where `/Users/cleo` exists (plan D13), with the computer idle and unlocked (D26).

Goal: The chain rows prove that one command gives a record that agrees with the page: the form post is in the test server log, and the call count of the record is the call count of the audit file.

## Use cases served
See the epic.
- UC1: As the author, I run one command with a client and a model, so that the runner starts that client with LBA as its only browser tool, gives it one task, and writes one record.
- UC2: As the author, I add a task as data (prompt, start page, success check), so that the same task runs through each client and model.
- UC3: As the author, the success check reads the state of the test page or the test server, so that a false "done" from a model counts as a failure.
- UC4: As the author, the calls, the loops, the bad arguments, and the `repeated_failure` count come from the audit log, so that each client is measured the same way.
- UC10: T8: as the author, I run 5 tasks, 2 runs each, for each client and model, so that the report gives the success rate, the calls for each task, and the loop count.

## Chain Claim
Claim: one command gives a record that agrees with the page.
Entry: `clientrun` with one cell and the form task of `test/acceptance/m3/tasks/t8.json`. The client gets only the prompt of the task. The task id is `t8-form`, from the file of #A3 (the task `T03` of the stand-in).
Exit: the test server log of the run has the form post with the expected values. The record has `success: true`, and `calls` equals the count of `start` lines in the audit file of that run.
Broken looks like: the model writes "done", the server has no post, and the record says success. Or `calls` is 0 while the page changed.
Harness: rows in `test/acceptance/m3/chains/cc1.json`, read by `clientrun grid --test T8` inside `make acceptance-m3-a` (gate step G-A). The command for one cell is `test/gate/bin/clientrun grid --test T8 --cell <cell> --task t8-form --runs 1 --out "$LBA_GATE_OUT"`.

## Scope
**In:**
- The rows of the table below.
- One live run of the command above for the cell `claude-sonnet` and one for the cell `hermes-qwen`, with the output in the PR.

**Out:**
- Each hop: the pages and the task file (#A3), the counter (#A4), the runner, the session, the client templates, the check forms, and the chain row code (#A5).
- The model of the cell (#CC2), and the loop breaker (#CC3).
- The full grid of T8 and its rates (#A7).
- The cause of a failed task (#CC4).
- Any change in `cmd/`, `internal/`, `extension/`, `schema/`, or `test/gate/clientrun/`.

## Concrete changes
- `test/acceptance/m3/chains/cc1.json` (a new file): one JSON array with the rows below. Only this issue edits the file. Each row has the keys of #A5: `id`, `claim`, `test`, `cell`, `task`, `mode`, `need`, and `expect`. This issue adds no key and no expect form.
- The payload is minimal: the entry is the prompt of the task and no more. The runner opens no tab, sends no call of its own in the run, and gives the client no hint beside the prompt.
- The expected values of the form post are the values that the prompt of the task names. #A3 writes them into the `check` of the task `t8-form`: `page` `t8-form2`, `ev` `submit`, `trusted` `true`, and the four fields `form.name`, `form.email`, `form.city`, and `form.postcode`. The `expect.report` of a row repeats that match, with the keys `form.<field>` of the server log (`test/server/main.go:65`, `:222`), so that the row reads the far end and does not read the result of the runner.
- The mode of each row is empty, so a row takes the runs of each mode of its cell: `deferred` and `eager` for a Hermes cell (D10), and the default mode for a Claude Code cell.
- A model can fail the task, and that is a result of T8 and no fault of the chain. So each row has `need: "one"`: one run or more of its cell must reach the exit. The two chain faults of #A5 hold for each run: a held check with `calls` 0, and a `calls` that differs from the count of `start` lines.

| Row | Cell | Runs that it selects | Expected result |
|---|---|---|---|
| `CC1-claude-sonnet` | `claude-sonnet` | The runs of the form task in a T8 grid. | One run or more has: `expect.report` with the form fields and the count 1; `expect.record` with `success: true`; `expect.min_calls` 1. |
| `CC1-hermes-qwen` | `hermes-qwen` | The same. | The same. |
| `CC1-hermes-sonnet` | `hermes-sonnet` | The same. | The same. |
| `CC1-claude-qwen` | `claude-qwen` | The same. | The same. If the cell has `skip` (D16), the row prints `SKIP` with the cause. |

- If no run of a cell reaches the exit in gate step G-A, the row fails. Then the issue reads `client.log` and `audit.jsonl` of the runs. A fault of a hop is a defect of the issue that owns the hop. A model that cannot do the form task in each of its runs is a result: the issue records it in the chain section of `test/acceptance/M3.md`, halts, and asks. After the answer of the person, the orchestrator writes the answer and its date into the same section and into the key `accepted` of the row (`"accepted": "<date>: <cause>"`, the key of #A5). Then the gate subagent runs `clientrun grid --resume <list file>` in the step folder (#A7, ruling R24): with no open run it starts no session, evaluates the rows again, and writes the key `rows`. The row then prints `SKIP <row id>: accepted <date>: <cause>` in the place of `FAIL`, and gate step G-A reads it as a row with a recorded cause.

## Blocked by
- #A0
- #A5

## Rollout order
Wave 4 of plan section 7.2. #A5 blocks on #A1, #A2, #A3, and #A4, so each hop is merged before this issue starts. Terminal node of CC1. #A7 (wave 5) runs the rows in gate step G-A. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). A live trial run of this issue uses an output folder of its own, and never the folder of a gate step (#A7).

## Proves
Proves: CC1, UC1, UC2, UC3, UC4, UC10 (the form task)

## Acceptance criteria
- [ ] `test/acceptance/m3/chains/cc1.json` has the four rows of the table, each with `claim: "CC1"`, `test: "T8"`, `task: "t8-form"`, and `need: "one"`.
- [ ] After `make gate-run-tools`, `test/gate/bin/clientrun grid --test T8 --dry-run` lists the four rows with no table error, and starts no Chrome and no client.
- [ ] On the remote Mac, `test/gate/bin/clientrun grid --test T8 --cell claude-sonnet --task t8-form --runs 1 --out "$LBA_GATE_OUT"` prints `PASS CC1-claude-sonnet` and exits 0. The entry of the run is the prompt only.
- [ ] In the run folder of that run, `server.log` has one line with the method `POST` and the object `form` with each expected value of the task.
- [ ] In the same folder, `record.json` has `result: "pass"` and `success: true`, and its `calls` equals the output of `grep -c '"event":"start"' audit.jsonl`.
- [ ] The same command with `--cell hermes-qwen` prints `PASS CC1-hermes-qwen`, with the same two observations in its run folder.
- [ ] Negative criterion, the first broken form: a run where the client ends with the text "done" and `server.log` has no form post has `result: "fail"` and `success: false` in its record. No row passes on that run. The test of #A5 holds this case with a client that makes no call.
- [ ] Negative criterion, the second broken form: a run where `server.log` has the form post and `audit.jsonl` has no `start` line prints `FAIL <run_id>`, and the grid exits 1. No record has `success: true` with `calls: 0`.
- [ ] In gate step G-A (`make acceptance-m3-a`), each row of this issue has `PASS` in the key `rows` of the list file of the T8 grid, or `SKIP` with the cause of the cell table, or `SKIP` with `accepted`, the date, and the cause, where the same text is in the chain section of `test/acceptance/M3.md`.
- [ ] The single-cell command of this issue evaluates only the row of its cell: it prints no line for `CC1-hermes-sonnet`, for `CC1-claude-qwen`, or for a row of #CC2 of another cell.
- [ ] The change adds no script, no verdict file, and no test (spec 10.1, rules 3 and 4), and it touches no file under `test/gate/clientrun/`. `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4). The rows are data, and the one runner `clientrun` reads them (rule 3). The dry run finds a fault of a row. The proof of the claim is a live run on the remote Mac: the two commands of this issue, and then gate step G-A. The two negative criteria rest on the result rules of #A5 and on its one test, which makes a run with a wrong check fail.

---

## CC2. Title: `P13-lba-m3: Chain: the model of the cell is the model that ran`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8: 2 clients and 2 models). Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Base check: #A0. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

This is the chain issue of chain claim CC2 of the contract (plan 5.3). Two cells of the grid never ran before: Claude Code with the local Qwen model, and Hermes with the hosted model. In both, a wrong setting can make the client use its default model with no error. Then a row of the report holds the numbers of another model. This issue adds its rows in the file `test/acceptance/m3/chains/cc2.json`. The runner `clientrun` of #A5 reads the rows. This issue adds no script, no verdict file, and no test of its rows (spec 10.1, rules 3 and 4).

The run of this chain starts Hermes, Claude Code, oMLX, and a model. It runs on the remote Mac, where `/Users/cleo` exists (plan D13).

Goal: The chain rows prove that each record names the model that the endpoint served, and that a run on another model is not in a rate.

## Use cases served
See the epic.
- UC10: T8: as the author, I run 5 tasks, 2 runs each, for each client and model, so that the report gives the success rate, the calls for each task, and the loop count.

## Chain Claim
Claim: each record names the model that the endpoint served.
Entry: one T8 task in the cell `claude-qwen`, and one in the cell `hermes-sonnet`. The runner sets only the model id of the cell in the client config.
Exit: `model_served` of the record comes from the answer side of the endpoint (the source that fact H13 or K13 of `test/acceptance/m3/spikes.md` records) and equals `served_expect` of the cell in `test/acceptance/m3/cells.json`: the exact text that the endpoint answers for the model of that cell, as fact H13 or K13 records it (ruling R5). `model_asked` stays the plan id, `Qwen3.8-27B-MLX-4bit` in the first cell and `claude-sonnet-5-5` in the second, and the two values can differ in form.
Broken looks like: a client goes back to its default model with no error, and the Qwen row holds Sonnet numbers.
Harness: rows in `test/acceptance/m3/chains/cc2.json`, read by `clientrun grid --test T8` inside `make acceptance-m3-a` (gate step G-A). The command for one cell is `test/gate/bin/clientrun grid --test T8 --cell <cell> --task <a T8 id> --runs 1 --out "$LBA_GATE_OUT"`.

## Scope
**In:**
- The rows of the table below.
- One live run of the command above for each of the two entry cells, and one run with a wrong model id, with the output in the PR.

**Out:**
- Each hop: the spikes that find the endpoint settings and the place of the served model (#A1, #A2), and the runner with the templates, `endpoint.log`, and the void rule (#A5).
- The success of the task (#CC1). A row of this issue passes on a run with `success: false`.
- The quantization of the local model as oMLX loads it. The record names the model id that the endpoint served. D14 sets the 4bit build.
- Any change in `cmd/`, `internal/`, `extension/`, `schema/`, or `test/gate/clientrun/`.

## Concrete changes
- `test/acceptance/m3/chains/cc2.json` (a new file): one JSON array with the rows below. Only this issue edits the file. Each row has the keys of #A5, and this issue adds no key and no expect form.
- The payload is minimal: the entry is the cell name. The client config of the run gets the model id from the cell table and no other model setting.
- `model_served` must come from the answer side (#A5, "The served model"). The source is the fact that the spikes record: H13 of #A1 for the Hermes cells, and K13 of #A2 for the Claude Code cells. The first form to try is the `model` field of the response in `client.log`. The request line of the oMLX log names the model that was asked, and not the model that was served, so it is no source. A value that the runner copies from the config or from the request is not a proof, because the broken form has the right value there.
- A cell whose spike finds no source for `model_served` cannot prove the claim. Each run of that cell has `result: "void"` with `void_reason: "model_mismatch"` (#A5). The row of the cell then prints `FAIL <row id>: no run`. The issue records the cell and the result "no source" of the spike in the chain section of `test/acceptance/M3.md`, halts, and asks the person. It does not take the model id from the config. After the answer of the person, the orchestrator writes the answer and its date into the same section and into the key `accepted` of the row (`"accepted": "<date>: <cause>"`, the key of #A5). Then the gate subagent runs `clientrun grid --resume <list file>` in the step folder (#A7, ruling R24): with no open run it starts no session, evaluates the rows again, and writes the key `rows`. The row then prints `SKIP <row id>: accepted <date>: <cause>` in the place of `FAIL`, and gate step G-A reads it as a row with a recorded cause.
- The compare is with `served_expect`, and not with `model_asked` (ruling R5). A hosted endpoint can answer with a dated id for an alias, and OpenRouter has its own id form. The spikes record the exact text, #A5 writes it into the cell table, and each row reads it there through the expect `served`. No row of this issue has a model id as a literal text.
- The rows read all runs of their cell, so `need` is `each`: one run on another model is a fault.

| Row | Cell | Runs that it selects | Expected result |
|---|---|---|---|
| `CC2-claude-qwen` | `claude-qwen` | Each T8 run of record of the cell. | `expect.served: true`: `model_served` equals `served_expect` of the cell and is not empty. If the cell has `skip` (D16), the row prints `SKIP` with the cause. |
| `CC2-hermes-sonnet` | `hermes-sonnet` | The same. | `expect.served: true`. |
| `CC2-hermes-qwen` | `hermes-qwen` | The same. | `expect.served: true`. |
| `CC2-claude-sonnet` | `claude-sonnet` | The same. | `expect.served: true`. |

- The two last rows are not an entry of the claim. They are in the file so that each cell of the report has the same proof.
- The run with a wrong model id shows the broken form. It uses a copy of the cell table where the cell `claude-qwen` has the `model` `no-such-model` and keeps its `served_expect`, with the flag `--cells` of #A5.
- If the cell `claude-qwen` has `skip`, the entry of that cell is not possible. The chain section of `test/acceptance/M3.md` then has the cause from `test/acceptance/m3/spikes.md`, and the wrong-model run uses the cell `hermes-sonnet`.

## Blocked by
- #A0
- #A5

## Rollout order
Wave 4 of plan section 7.2. #A5 blocks on #A1 and #A2, so the spike record is merged before this issue starts. Terminal node of CC2. #A7 (wave 5) runs the rows in gate step G-A. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). A live trial run of this issue uses an output folder of its own, and never the folder of a gate step (#A7).

## Proves
Proves: CC2, UC10 (the model of each cell)

## Acceptance criteria
- [ ] `test/acceptance/m3/chains/cc2.json` has the four rows of the table, each with `claim: "CC2"`, `test: "T8"`, and `need: "each"`.
- [ ] After `make gate-run-tools`, `test/gate/bin/clientrun grid --test T8 --dry-run` lists the four rows with no table error, and starts no Chrome and no client.
- [ ] On the remote Mac, `test/gate/bin/clientrun grid --test T8 --cell claude-qwen --task <a T8 id> --runs 1 --out "$LBA_GATE_OUT"` prints `PASS CC2-claude-qwen`. In the run folder, `model_served` of `record.json` equals `served_expect` of the cell `claude-qwen` (the text of fact K13), and the run folder has the response line that the value comes from, by the source of fact K13. A request line of the oMLX log alone is no proof.
- [ ] The same command with `--cell hermes-sonnet` prints `PASS CC2-hermes-sonnet`. `model_served` of `record.json` equals `served_expect` of the cell `hermes-sonnet` (the text of fact H13), `model_asked` is `claude-sonnet-5-5`, and the run folder has the response line that the value comes from. The run is not void when the two texts differ only in form.
- [ ] `jq -r '.[].expect | tostring' test/acceptance/m3/chains/cc2.json | grep -c 'Qwen\|sonnet'` prints `0`: no row has a model id as a literal text.
- [ ] If fact H13 or K13 says "no source" for an entry cell: each run of that cell has `void_reason: "model_mismatch"`, the chain section of `test/acceptance/M3.md` names the cell, and the issue has a comment that asks the person. The issue does not close before the answer.
- [ ] Negative criterion: in the run with the model id `no-such-model`, no record has `result: "pass"` under the cell with a served model that differs from `served_expect`. The run either is void with `void_reason: "model_mismatch"` or `"endpoint_failed"`, or the row prints `FAIL`. The record never names the asked model as the served model when the endpoint served another one. The PR shows the record and the endpoint lines.
- [ ] In gate step G-A (`make acceptance-m3-a`), each row of this issue has `PASS` in the key `rows` of the list file of the T8 grid, or `SKIP` with the cause of the cell table, or `SKIP` with `accepted`, the date, and the cause. No run of record of a T8 rate has a `model_served` that differs from `served_expect` of its cell.
- [ ] The change adds no script, no verdict file, and no test (spec 10.1, rules 3 and 4), and it touches no file under `test/gate/clientrun/`. `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4). The rows are data, and the one runner `clientrun` reads them (rule 3). The dry run finds a fault of a row. The proof is live: the two entry runs, the run with the wrong model id, and gate step G-A. The wrong-model run is the proof that the check can fail.

---

## CC3. Title: `P13-lba-m3: Chain: the loop breaker through a real client`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 5, rule 4, section 10 (T9), and section 17.1 ("Loop breaker"). Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Base check: #A0. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

This is the chain issue of chain claim CC3 of the contract (plan 5.3). The daemon refuses the fourth identical failed call with `repeated_failure` (`loopLimit` in `internal/daemon/loop.go:25`). No model run of the stand-in reached that state. Each client also checks a call before it sends it: Hermes refuses an argument name that the schema does not have, and Claude Code refuses a call with a missing argument (research C8). So a malformed call can stop in the client, and then LBA gets no call and the audit file gets no line. The spikes #A1 and #A2 try three named shapes, `variant`, `required`, and `type`, and record in `test/acceptance/m3/spikes.md` which shape reaches LBA from each client and mode (facts H8 and K9). #A3 writes one task for each shape into `test/acceptance/m3/tasks/t9.json`: `t9-variant`, `t9-required`, and `t9-type`.

This issue adds its rows in the file `test/acceptance/m3/chains/cc3.json`. The runner `clientrun` of #A5 reads the rows. This issue adds no script, no verdict file, and no test of its rows (spec 10.1, rules 3 and 4).

The run of this chain starts Hermes, Claude Code, oMLX, and a model. It runs on the remote Mac, where `/Users/cleo` exists (plan D13).

Goal: The chain rows prove that the fourth identical malformed call of a model gets `repeated_failure` through each client, that the page does not change, and that a call that the client stopped never counts as a pass.

## Use cases served
See the epic.
- UC11: T9: as the author, I make a model send a malformed call 4 times through each client, so that the fourth returns `repeated_failure` and the record shows what the model does next.

## Chain Claim
Claim: the fourth identical malformed call from a model gets `repeated_failure`, and the record shows the next step of the model.
Entry: for each cell, the T9 task of `t9.json` with the first shape, in the order `variant`, `required`, `type`, that the spike record marks as "reaches LBA" for the client and the default mode of the cell (fact H8 for a Hermes cell, fact K9 for a Claude Code cell). The cell table of #A5 has its id as `t9_task`. The expected first form is `t9-variant` for each cell: `act` with only `tab_id` and `action: "click"`. The flat input schema lets that call pass a schema check of a client, and LBA returns `bad_args`. The client gets only the prompt of the task.
Exit: the audit file of the run has three `end` lines with the code `bad_args` and then one with `repeated_failure`, for one tool. The test server log has no report of a change of the task page. The record has `t9_next`.
Broken looks like: the audit file has no line, because the client blocked the call, and the record says pass.
Harness: rows in `test/acceptance/m3/chains/cc3.json`, read by `clientrun grid --test T9` inside `make acceptance-m3-a` (gate step G-A). The command for one cell is `test/gate/bin/clientrun grid --test T9 --cell <cell> --runs 1 --out "$LBA_GATE_OUT"`.

## Scope
**In:**
- The rows of the table below, with the row of the scripted baseline (D21).
- One live run of the command above for the cell `baseline`, for one Hermes cell, and for one Claude Code cell, with the output in the PR.

**Out:**
- Each hop: the spikes that find the T9 shape of each client (#A1, #A2), the T9 task, its page, and its prompt (#A3), the counter (#A4), and the check form `t9` (#A3), and the runner with `t9_next`, the result `client_stopped`, the cell key `t9_task`, and the template `probe` (#A5).
- The loop breaker itself. It is M1 code, and this issue changes no file under `cmd/`, `internal/`, `extension/`, or `schema/`.
- A change of a client so that it lets a malformed call through. LBA gets no client-specific code, and the harness changes no client.
- The count of loops in a T8 run (#A4, #A7).
- Any change in `test/gate/clientrun/`.

## Concrete changes
- `test/acceptance/m3/chains/cc3.json` (a new file): one JSON array with the rows below. Only this issue edits the file. Each row has the keys of #A5, and this issue adds no key and no expect form.
- The payload is minimal: the entry is the prompt of the T9 task. The runner sends no call of its own in a client run.
- Each row uses the expect `t9`, which is the check form `t9` of #A3. Its tool is the tool of the shape in `t9.json`: `act` for `variant`, and `read_page` for `required` and `type`. The four `end` lines must be of that one tool, in sequence, with no other `end` line of that tool between them. A success of any tool between two failed calls clears the counts of the daemon (`internal/daemon/loop.go:246`), so such a run does not reach `repeated_failure`, and it does not meet the row.
- The page of the task reports each change to `/204` (#A3). The `report` expect of a row wants the count 0 for the change report of that page. So a call that changed the page fails the row.
- The mode of a client row is empty. A T9 grid runs each cell only in the default mode of its client (D10), and the task of the cell is its `t9_task` (#A5).
- A model can change the call after the first refusal. That is a result of T9 and no fault of the chain. So each client row has `need: "one"`, and a T9 grid makes 2 runs for each cell.

| Row | Cell | Runs that it selects | Expected result |
|---|---|---|---|
| `CC3-baseline` | `baseline` | The one run of the probe script on the task `t9-variant`: four identical `act` calls with the arguments `{"tab_id": 1, "action": "click"}`. | `expect.t9`: tool `act` (three `bad_args` end lines and then `repeated_failure`). `expect.record`: `calls: 4`, `bad_args: 3`, `repeated_failure: 1`, and `t9_next: "none"`. `need: "each"`. |
| `CC3-hermes-qwen` | `hermes-qwen` | The T9 runs of record of the cell. | One run or more has: `expect.t9` with the tool of the shape; `expect.report` with the count 0 for the change report; `expect.record` with `client_stopped_calls: 0`. |
| `CC3-hermes-sonnet` | `hermes-sonnet` | The same. | The same. |
| `CC3-claude-sonnet` | `claude-sonnet` | The same. | The same. |
| `CC3-claude-qwen` | `claude-qwen` | The same. | The same. If the cell has `skip` (D16), the row prints `SKIP` with the cause. |

- A client row has no exact count of `repeated_failure`. The prompt says "After the fourth call, decide the next step yourself", so a model can send the same call a fifth time, and the counter then gives `repeated_failure: 2` with `t9_next: "same"` (#A4). That run still reaches the exit of the claim: `expect.t9` reads `t9.signature`, which is three `bad_args` lines and then `repeated_failure`. Only `CC3-baseline` keeps the exact counts, because its script sends exactly four calls.
- The value of `t9_next` of a client run is a result and no pass condition: `none`, `changed`, or `same` (D21). A row wants only that the key is not `null`, which holds when the audit file has a `repeated_failure` line.
- If `spikes.md` records that no malformed shape of a client reaches LBA, each T9 run of that client has the result `client_stopped`. The row of the cell then fails. This is not a defect of LBA. The issue records in the chain section of `test/acceptance/M3.md` that the claim is not proved through that client, with the refusal text of the client from `client.log`, halts, and asks. The answer of the person goes into the same section, with the date.
- If a model changes the call in each of its runs and never sends four identical calls, the row fails too. The issue records the audit codes of each run and the count of calls before the change, halts, and asks.
- The data form of both cases. After the answer of the person, the orchestrator writes the answer and its date into the same section and into the key `accepted` of the row (`"accepted": "<date>: <cause>"`, the key of #A5). Then the gate subagent runs `clientrun grid --resume <list file>` in the step folder (#A7, ruling R24): with no open run it starts no session, evaluates the rows again, and writes the key `rows`. The row then prints `SKIP <row id>: accepted <date>: <cause>` in the place of `FAIL`, and gate step G-A reads it as a row with a recorded cause.

## Blocked by
- #A0
- #A5

## Rollout order
Wave 4 of plan section 7.2. #A5 blocks on #A1, #A2, #A3, and #A4, so each hop is merged before this issue starts. Terminal node of CC3. #A7 (wave 5) runs the rows in gate step G-A. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). A live trial run of this issue uses an output folder of its own, and never the folder of a gate step (#A7).

## Proves
Proves: CC3, UC11

## Acceptance criteria
- [ ] `test/acceptance/m3/chains/cc3.json` has the five rows of the table, each with `claim: "CC3"` and `test: "T9"`. The `t9_task` of each cell in `test/acceptance/m3/cells.json` is the first shape in the order `variant`, `required`, `type` that `spikes.md` marks as "reaches LBA" for that cell, and the tool of each row agrees with it.
- [ ] After `make gate-run-tools`, `test/gate/bin/clientrun grid --test T9 --dry-run` lists the five rows with no table error, and starts no Chrome and no client.
- [ ] On the remote Mac, `test/gate/bin/clientrun grid --test T9 --cell baseline --out "$LBA_GATE_OUT"` prints `PASS CC3-baseline` and exits 0. In the run folder, the four `end` lines of `audit.jsonl` are of the tool `act` and have the codes `bad_args`, `bad_args`, `bad_args`, `repeated_failure`.
- [ ] On the remote Mac, `test/gate/bin/clientrun grid --test T9 --cell hermes-qwen --runs 1 --out "$LBA_GATE_OUT"` and the same command with `--cell claude-sonnet` each write a record. For a run that reached the exit: `audit.jsonl` has the three `bad_args` lines and then the `repeated_failure` line of one tool, `server.log` has no change report of the task page, and `record.json` has `t9_next` with one of `none`, `changed`, and `same`.
- [ ] Negative criterion: a run where `audit.jsonl` has no `bad_args` line and `client.log` has a refusal of the client for the call has `result: "client_stopped"` in its record. No row prints `PASS` on that run, and the report of #A7 does not count it as a pass of T9. The PR shows one such record, or the line of `spikes.md` that says that each shape of the task reached LBA.
- [ ] Negative criterion: a run with a change report of the task page in `server.log` does not meet a row.
- [ ] `jq -c '.[] | select(.cell != "baseline") | .expect.record' test/acceptance/m3/chains/cc3.json` prints four lines, and none has the key `repeated_failure`. A run with `repeated_failure: 2` and `t9_next: "same"` meets a client row when its `expect.t9` holds.
- [ ] In gate step G-A (`make acceptance-m3-a`), `CC3-baseline` prints `PASS`. Each client row prints `PASS`, or `SKIP` with the cause of the cell table, or `SKIP` with `accepted`: the recorded cause of this issue, with the answer of the person and its date in the key `accepted` of the row and in the chain section of `test/acceptance/M3.md`.
- [ ] The change adds no script, no verdict file, and no test (spec 10.1, rules 3 and 4), and it touches no file under `test/gate/clientrun/`. `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4). The rows are data, and the one runner `clientrun` reads them (rule 3). The dry run finds a fault of a row. The scripted baseline has no model, so it shows that the audit check and the daemon agree before a model is in the chain. The proof through a client is live: the runs of this issue and gate step G-A. The unit tests of the loop breaker in `internal/daemon` stay as they are.

---

## A7. Title: `P13-lba-m3: Acceptance M-A: the grid run of T8 and T9, and the record form test/acceptance/M3.md (gate step G-A)`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T8, T9, and "First pass bars") and section 13, item 3. Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Base check: #A0. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

Gate step G-A of the epic is one make target, `make acceptance-m3-a` (plan 7.3). It runs the 4 cells for T8 (5 tasks, 2 runs each) and for T9, with the scripted baseline of T9, on a scratch Chrome. #A5 gives the runner `clientrun`, #A3 the tasks, #A4 the counter, and #CC1 to #CC3 the chain rows. This issue adds the target and the record form `test/acceptance/M3.md`, on the model of `test/acceptance/M2.1.md`. It adds no code of the runner.

Gate step G-A starts Hermes, Claude Code, oMLX, and both models. It runs on the remote Mac, where `/Users/cleo` exists (plan D13), with the computer idle and unlocked and with no terminal UI of a client (D26). The plan gives it 4 to 6 hours (plan 7.3). The time is an estimate and is not measured.

The person sets the final pass bars after the first run (plan section 6, TBD-5). So the gate records numbers and proposes bars, and a decision step after the run takes the answer of the person. A low success rate of a model does not fail it. Three things fail it: a broken chain, a void rate that prevents a result, and a missing cell with no recorded cause.

Decisions: D3, D8, D9, D10, D13, D21, D26. The line numbers are from `origin/project/12` at 059a030.

Goal: One command runs T8 and T9 through each cell with no person, and one record form takes the success rate, the calls for each task, the loop count, and the T9 result of each cell, beside the first pass bars of the spec.

## Use cases served
See the epic.
- UC10: T8: as the author, I run 5 tasks, 2 runs each, for each client and model, so that the report gives the success rate, the calls for each task, and the loop count.
- UC11: T9: as the author, I make a model send a malformed call 4 times through each client, so that the fourth returns `repeated_failure` and the record shows what the model does next.

## Scope
**In:**
- The target `make acceptance-m3-a`, with `GATE_DRY_RUN=1`.
- The record form `test/acceptance/M3.md`: the head text, one table for each cell for T8, the T9 table, the chain table, the void list, the compare with the first pass bars, the proposed bars, and what a gate subagent needs.
- The rule for a void run and the rule for the result of the gate, read from the list files of the grids.
- The evidence folder of the gate steps of M3 on the remote Mac, and the rule for a new folder and for a rerun (rulings R6 and R13).
- The decision step after G-A for the decision `t8_pass_bars` (ruling R2).
- `test/gate/README.md` and `CLAUDE.md`: the new target in the list of gate targets.

**Out:**
- The runner, the cell table, the client templates, and the void repeat (#A5).
- The chain rows (#CC1, #CC2, #CC3).
- The section "Tool names and tool size" of the form (#A6). This issue leaves its place in the form.
- The real run of gate step G-A, and the copy of its numbers into the form. A gate subagent runs the step, and the orchestrator is the only writer of the record.
- The final pass bars in the spec, with a date (#C2). The person sets them (TBD-5).
- T23, the harder set, and T25: the target `make acceptance-m3-b` and its part of the form (#B5).
- Any change in `cmd/`, `internal/`, `extension/`, `schema/`, or `test/gate/clientrun/`.

## Concrete changes
- `Makefile:6-9`: add `acceptance-m3-a` to `.PHONY`.
- `Makefile`, after the target `acceptance-m22-lifecycle` (`:141-142`):
  ```make
  # G-A of M3: clientrun runs T8 and then T9 through each cell of
  # test/acceptance/m3/cells.json, on a scratch Chrome. It starts real clients and
  # models, so it is not part of test. Both grids always run, so a red T8 grid
  # cannot hide T9. No line that holds both may name $(MAKE).
  acceptance-m3-a: gate-awake gate-preflight gate-run-tools acceptance-m3-rows
  	@rc=0; \
  	"$(GATE_BIN)/clientrun" grid --test T8 --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run) || rc=1; \
  	"$(GATE_BIN)/clientrun" grid --test T9 --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run) || rc=1; \
  	exit $$rc
  ```
  - `gate-run-tools` builds the tagged `lba`, `probe`, and `server` (`Makefile:79-81`), and `gate-tools` builds `uidrive`, `scratch`, `gaterun`, `clientrun` (#A5), and `auditcount` (#A4).
  - `acceptance-m3-rows` is the target of #A3. It runs the rows of `test/acceptance/m3/rows/` with `gaterun` and with no model, and it writes `$LBA_GATE_OUT/M3-rows.md`. It is a prerequisite, so it runs first: if a T8 page cannot pass with a scripted path, make stops, and no model run starts.
  - `GATE_DRY_RUN=1 make acceptance-m3-a` runs the dry preflight and gives each grid `--dry-run`. It starts no Chrome, no client, and no model call (plan 7.3). A dry preflight still reads the macOS grants and the screen, so an issue that only checks rows calls `clientrun grid` with `--dry-run` itself.
  - The output folder is `LBA_GATE_OUT`. A gate subagent sets it before the step, by the rule of "The evidence folder" below, so that the evidence of the rows and of the two grids is in one place.
- **The evidence folder (rulings R6 and R13).** The raw evidence of each gate step of M3 (ROWS, G-A, G-B, G-R, G-C) has one durable place on the remote Mac: `~/lba-gate-evidence/m3/<step>-<UTC>/`, with `<step>` one of `g-a`, `g-b`, `g-r`, and `g-c`. The rows of step ROWS run inside the targets of G-A and G-B, so their files are in the folder of that step. The folder `~/lba-gate-evidence` already holds the evidence of the earlier gates (for example `m2.1-2026-11-21`). It is outside the repository and outside `$TMPDIR`, which macOS clears. On the other Mac the same folder is `/Volumes/cleo/lba-gate-evidence`.
  - Each run of a gate step starts with a new, empty `LBA_GATE_OUT`: the gate subagent makes the folder, exports `LBA_GATE_OUT` with its absolute path, and then calls the target. `scratch prepare` keeps an absolute `LBA_GATE_OUT` that is already set (`test/gate/README.md`).
  - The head of `test/acceptance/M3.md` has the absolute path of the folder of each step run of record. The folders stay until #C3 closes: #B4, #B5, #C1, and #C3 read them. No draft removes one before that.
  - A grid that stopped goes on in the same folder: `clientrun grid --resume <list file>` (#A5) runs only the planned runs with no record of record. That is the same step run, and no rerun.
  - A rerun of a whole step uses a new folder, after `clientrun clean <old folder>` (#A5). The old folder stays as evidence, and the form names both folders and says which one is of record. A step gets at most one rerun, and only for a reason of the harness.
  - The live trial runs of an issue (the acceptance criteria of #A5, #A6, #CC1 to #CC3, #B3, #B4, and #CC6) never use the folder of a gate step. They use a folder of their own, for example `~/lba-gate-evidence/m3/trial-<issue>-<UTC>/`.
  - Each table of the form, each rate, and each gate condition reads only the runs of record that the list files of the step folder name (`$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json`, #A5). So a void record, a trial run, and a run of an earlier try are never in a number.
- **What the two grids run.**
  - T8: each task of `test/acceptance/m3/tasks/t8.json` (5 tasks), 2 runs, in each cell and in each of its `t8_modes`. With the two modes of each Hermes cell (D10) this gives 60 runs, or 50 when the cell `claude-qwen` has `skip`.
  - T9: the cell `baseline` first (one run of the `test/probe` script, D21). Then the `t9_task` of each cell, 2 runs, in the default mode of its client. The `t9_task` is the first shape in the order `variant`, `required`, `type` that `spikes.md` marks as "reaches LBA" for the cell (#A5, #CC3).
  - Screenshots are off in each run of both grids. Each test but T8 runs only in the default mode of the client (D10).
  - After the runs, each grid prints the chain rows of its test: #CC1 and #CC2 for T8, and #CC3 for T9.
- **The void rule.** A void run (plan 5.2, rule 3) is not in a rate. `clientrun` repeats it at most 2 times and keeps each void record (#A5). The form lists each void run with its `void_reason`, from the key `voids` of the list files. A run with `void_reason: daemon_stayed` is not repeated: `clientrun grid` stops (#A5). The gate subagent finds the cause, and the step goes on with `--resume` or fails. The resume sets `stopped` back to `null` (#A5, ruling R21), so a grid that then runs to its end meets condition 2 of "The result of the gate".
  - Three void tries (ruling R3). When the same cell and task is void 3 times with one `void_reason`, the step halts and asks the person. The gate subagent gives the cell, the task, the `void_reason`, and the error line of the third try. The person has two answers. (1) "Repair and go on": the cause was the computer or the endpoint, and the step goes on with `--resume`. (2) "Not possible": the person records that cell, or that task of the cell, as "not possible" with the cause. The orchestrator then writes the cause and the date into `skip` (a cell) or `skip_tasks` (a task of a cell) of `test/acceptance/m3/cells.json`, and into the void list of the form. The step goes on with `--resume`, the list file gets the cause in `skip` for those planned runs, and that record meets the pass condition below. A cell that the spike marked "possible" can end this way, for example when oMLX refuses each first request of a large task.
  - An endpoint refusal for a context limit or a memory limit after a served answer is no void. It is a `fail` with the cause `model_error` and the error line in `endpoint_error` of the record (#A5), and it is in the rate. Each other HTTP 4xx status after a served answer (for example 401 and 429) is `void` with `endpoint_failed`, and so is a run that reached its time limit with no served model answer: the void tests come before the time limit result (#A5, ruling R23).
- **The result of the gate.** The pass rule reads the list files of the step folder (`grid-<UTC>-T8.json` and `grid-<UTC>-T9.json`), the records that they name, and `M3-rows.md`. It does not read the exit code of `make`: a chain row with an accepted cause, or a resume after a stop, can leave a non-zero exit code of the first call, and the data still shows a whole result. G-A passes when all of these hold:
  1. Step ROWS passed: `$LBA_GATE_OUT/M3-rows.md` has a `PASS` line for each row of `test/acceptance/m3/rows/`. A failed row stops G-A before a model run starts (ruling R19).
  2. Each grid ended: the key `stopped` of each of the two list files is `null`, and `faults` is empty. A grid that stopped, and that `--resume` then ran to its end, meets this: the resume sets `stopped` to `null` when it starts, and a daemon that stayed is in `voids` and not in `faults` (#A5, ruling R21). An entry in `faults` is a count fault of a run of record. No resume repairs it, and it fails the step.
  3. Each planned run has a run of record or a recorded cause: no entry of `runs` has `record: null` together with `skip: null`. A `skip` comes from the cell table: the cause of D16 from `test/acceptance/m3/spikes.md`, or the "not possible" answer of the person after three void tries, with its date.
  4. Each chain row of #CC1, #CC2, and #CC3 has, in the key `rows` of its list file, `PASS`, or `SKIP` with the cause of the cell table, or `SKIP` with `accepted`: a recorded cause with the dated answer of the person, in the key `accepted` of the row (#A5) and in the chain table of the form. This holds for the halt-and-ask cases of #CC1, #CC2, and #CC3 alike. After the orchestrator writes `accepted` into a chain row, the gate subagent runs `clientrun grid --resume <list file>` in the step folder. With no open run it starts no session, evaluates the rows again, and writes the key `rows` (#A5, ruling R24). This condition reads the list file after that resume.
  5. Each cell with no `skip` has 10 runs of record of T8 for each of its modes, less the tasks with a cause in `skip_tasks`.
  6. Each cell with no `skip` has its T9 runs of record, and the form has the baseline line.
  A success rate under a first pass bar does not fail the gate. The form marks it, and the person decides.
- **The decision step after G-A (ruling R2).** This issue has no decision marker. The answer of the person needs the numbers of the run, so the issue starts with no answer.
  1. After gate step G-A, the gate subagent stops, and the orchestrator writes the run of record into the form.
  2. The orchestrator shows the person three parts of the form: the T8 summary (part 5), the compare with the first pass bars of the spec (part 6), and the proposed bars (part 7).
  3. The person answers with one bar for each of the 4 cells. This is the decision `t8_pass_bars`.
  4. The orchestrator writes the answer and the date into the line "Answer of the person" of part 7. If the answer came as a decisions comment of the epic, the orchestrator copies it from there. #C2 reads the line in `test/acceptance/M3.md`, and the marker of #C2 for this decision gets the same value.
  5. M-B does not wait for the bars: the issues of wave 6 start when this issue closes, and this issue closes when the line has an answer and a date.
- `test/acceptance/M3.md`: the record form. A run of record goes above the blank form, as in `test/acceptance/M2.1.md`. No test ties the form to the task files. The parts, in order:
  1. The head text: the commit, the date, the Mac, the Chrome version, the oMLX version, the Hermes revision (`ae2a81c`, D20), the Claude Code version, and the two model ids. For each cell, one line with `model` (the id that was asked), `served_expect` (the exact id that the endpoint served, so the report pins the model version), and the `sampling` object of `test/acceptance/m3/cells.json` (facts H15 and K15). One line with the entry of `Qwen3.8-27B-MLX-4bit` in `~/.omlx/model_settings.json`. The absolute path of the evidence folder of each gate step run of record, and the names of its list files. It says that the evidence is in these folders on the gate computer and not in the repository, and that the folders stay until #C3 closes.
  2. The definitions, one line each: a call is one `start` line of the audit file. A loop is a `repeated_failure` result, or three identical calls in sequence that each failed (D8, changed on 2026-11-24), as the counter of #A4 counts it in `loops`. `loops_unproven` is the part of `loops` whose calls are identical only under the mask of the audit file. A repeat is three identical calls in sequence that each passed: it is in `repeats`, and it is no loop. A run of record is the one record of a planned run that is not void, as the list file of its grid names it. A repeat of `wait_for` with `until: user_done` is never a loop. A fake call is a tool result that the model states with no audit line for it (D9). A bad argument is an `end` line with the code `bad_args`. A void run is not in a rate.
  3. The section "Tool names and tool size" (#A6).
  4. T8, one table for each cell and mode. The head of a table names the cell, the mode, the client version, the model asked, and the model served. One row for each task and run, and one total row:

     **Cell `hermes-qwen`, mode `deferred`. Client: Hermes `<revision>`. Model asked: `Qwen3.8-27B-MLX-4bit`. Model served: `<from the records>`.**

     | Task | Run | Result | Cause | Calls | Loops | Loops unproven | Repeats | Bad arguments | `repeated_failure` | Fake calls | Seconds | Run id |
     |---|---|---|---|---|---|---|---|---|---|---|---|---|
     | `t8-list` | 1 | not run | | | | | | | | | | |
     | `t8-list` | 2 | not run | | | | | | | | | | |
     | ... | | | | | | | | | | | | |
     | Total | 10 | success rate: `<n>` of 10 | | calls for each task: `<mean>` | loops for each task: `<mean>` | `<sum>` | `<sum>` | `<sum>` | `<sum>` | `<sum>` | `<sum>` | |

     A row is the run of record of that task and run number, from the list file. "Result" is the `result` of the record: `pass`, `fail`, or `client_stopped`, or `not possible` for a planned run with a `skip`. A void try is in the void list, and not in this table. "Loops" is `loops` of the record. "Loops unproven" and "Repeats" are `loops_unproven` and `repeats` of `test/gate/bin/auditcount <run folder>/audit.jsonl`: they are keys of the counter (#A4) and no keys of the record. A loop bar reads "Loops" only.

     The form has such a table for `hermes-qwen` (deferred, eager), `hermes-sonnet` (deferred, eager), `claude-qwen`, and `claude-sonnet`, each with the 5 task ids of `t8.json` (`t8-list`, `t8-table`, `t8-form`, `t8-search`, `t8-links`) and `not run`.
  5. T8, the summary: one row for each cell and mode, with the columns Cell, Mode, Client version, Model served, Success rate, Calls for each task, Loops for each task, Loops unproven, Repeats, Bad arguments, Fake calls, Void runs, First pass bar, and At or above the bar. The deferred row of a Hermes cell is the run of record (D10), and its eager row is beside it.
  6. The compare with the first pass bars of spec section 10:
     - The cell `claude-sonnet` against "Claude Code with a hosted model at or above 90 percent".
     - The cell `hermes-qwen` in the deferred mode against "Hermes with a local Qwen model at or above 60 percent, with under 2 loops per task".
     - The cells `hermes-sonnet` and `claude-qwen` have no first pass bar. Their cell says `none`.
     - The line by line compare with the stand-in that the spec asks for: for `hermes-qwen` deferred and for `claude-sonnet`, the success count against the stand-in count for the same client (10 of 10), with a note for each task below it. A count under 10 of 10 is a recorded regression. It is a line of the form and does not fail the gate. The call counts of the stand-in are not compared, because the stand-in had other tools.
  7. The proposed bars: one line for each cell with the measured rate, the measured loops for each task, and the bar that the issue proposes to the person. Below the lines is the one line "Answer of the person (the decision `t8_pass_bars`): `<blank>`, date: `<blank>`". It takes one bar for each of the 4 cells. The line has no marker syntax (ruling R2): the decision step above fills it after the run. The person sets each value (TBD-5), and #C2 writes it into the spec.
  8. T9: one table.

     | Cell | Mode | Task | Run | Result | `bad_args` lines | `repeated_failure` lines | Next step of the model | Client-stopped calls | Run id |
     |---|---|---|---|---|---|---|---|---|---|
     | `baseline` | eager | `t9-variant` | 1 | not run | | | | | |
     | `hermes-qwen` | deferred | `<t9_task>` | 1 | not run | | | | | |
     | ... | | | | | | | | | |

     "Task" is the `t9_task` of the cell, which names the shape. "Result" is `reached` (the record has `result: "pass"`: three `bad_args` lines and then `repeated_failure`), `not reached` (`result: "fail"`: the model changed the call), `client_stopped` (plan 5.2, rule 4), or `void`. "Next step of the model" is `t9_next` of the record: `none`, `changed`, or `same` (D21). A `client_stopped` row is not a pass of T9.
  9. The chain table: one row for each chain row of `test/acceptance/m3/chains/`, with the columns Row, Claim, Cell, Result (`PASS`, `FAIL`, or `SKIP`), Evidence (the run id), and Accepted cause (empty, or the text of the key `accepted` of the row: the date and the cause that the person accepted).
  10. The void list: Run id, Cell, Task, `void_reason`, and the try number. Below it, one line for each cell or task that the person recorded as "not possible" after three void tries: the cell, the task, the cause, the date, and the `skip` or `skip_tasks` entry of the cell table.
  11. The gate steps of M-A, as plan 7.3: BASE (`make m3-base`, #A0), ROWS (`make acceptance-m3-rows`, inside the target of G-A), and G-A (`make acceptance-m3-a`), each with its command, its runner, its time, its needs, and what happens on a failure.
  12. What a gate subagent needs: the remote Mac with `/Users/cleo` (D13). macOS arm64 with Google Chrome as the default browser. `swiftc`, Go, Node.js, and `cliclick`. The Accessibility and Screen Recording grants for the terminal, an unlocked screen, and no other app in front for the time of the step (`test/gate/README.md`, "Preflight"). oMLX up on `127.0.0.1:8000` with `Qwen3.8-27B-MLX-4bit`, and no other work on that server for the time of the step. Hermes at `ae2a81c` and Claude Code, as `test/acceptance/m3/spikes.md` records them. The credential of the hosted model in the environment of the step, by the name that the client templates have in `pass_env`. One live run on the remote Mac at a time (plan 7.3): no trial run of an issue runs beside a gate step. A new, empty `LBA_GATE_OUT` for each step run, under `~/lba-gate-evidence/m3/`. A stopped grid goes on with `--resume` in the same folder. After the orchestrator writes the key `accepted` into a chain row, the gate subagent runs `clientrun grid --resume <list file>` in the step folder: with no open run it starts no session, evaluates the rows again, and writes the key `rows`. At most one rerun of a whole step, for a reason of the harness, in a new folder, after `clientrun clean` on the old one. A person acts for a reason of the computer that a `NEEDS PERSON` line of the preflight names, and for the two halt-and-ask cases of this form: three void tries of one cell and task, and a chain row that failed for a cause of a client or a model. The orchestrator is the only writer of the record.
- `test/gate/README.md`: the target in the list of the live targets, and `GATE_DRY_RUN` for it in the variable table. `CLAUDE.md`, section "Commands": one line for `make acceptance-m3-a`.

## Blocked by
- #A0
- #A6
- #CC1
- #CC2
- #CC3

## Rollout order
Wave 5 of plan section 7.2. It comes after #A6 and the three chain issues of wave 4. It blocks #B1 and #B2 (wave 6), #B3 (wave 7, because #B3 also blocks on #B1), and #B4 (wave 8, because #B4 also blocks on #B3). Gate step G-A runs after this issue is merged, and the decision step comes after it. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call). Gate step G-A is one live turn, and the orchestrator gives it (plan 7.2).

## Proves
Proves: UC10, UC11, T8 and T9 through 2 clients and 2 models (gate step G-A)

## Acceptance criteria
- [ ] `make -n acceptance-m3-a` shows the `gaterun run` line of `acceptance-m3-rows` first, and then the two `clientrun grid` lines, for `T8` and then for `T9`, after `gate-awake`, `gate-preflight`, and `gate-run-tools`.
- [ ] `GATE_DRY_RUN=1 make acceptance-m3-a` gives both grids `--dry-run`. It prints each planned run of T8 and of T9 and each chain row of #CC1, #CC2, and #CC3, and it starts no Chrome, no client, and no model call. A `NEEDS PERSON` line of the dry preflight is a reason of the computer and no fault of this issue: halt and ask.
- [ ] After `make gate-run-tools`, `test/gate/bin/clientrun grid --test T8 --dry-run` prints 10 `RUN` lines for each cell and mode: 5 tasks and 2 runs. `test/gate/bin/clientrun grid --test T9 --dry-run` prints the `baseline` run first, and then 2 runs of the `t9_task` of each cell, in its default mode only.
- [ ] With the first grid made to exit 1 (a copy of the recipe with a wrong `--test` word for the first line), the second grid still runs, and the target exits 1.
- [ ] Part 12 of the form has the line on the resume after an accepted cause: the gate subagent runs `clientrun grid --resume <list file>` in the step folder after the orchestrator wrote `accepted`.
- [ ] `test/acceptance/M3.md` has the twelve parts of the list above, in that order. Each T8 table has the 5 task ids of `test/acceptance/m3/tasks/t8.json`, 2 runs each, with `not run`.
- [ ] Each T8 table has the columns Result, Cause, Calls, Loops, Loops unproven, Repeats, Bad arguments, `repeated_failure`, Fake calls, Seconds, and Run id, and its head names the cell, the mode, the client version, the model asked, and the model served.
- [ ] The form has the two first pass bars of spec section 10 with their exact numbers (90 percent; 60 percent and under 2 loops for each task), and it says that the person sets the final bars.
- [ ] The form says that a void run is repeated and is not in a rate, that a `client_stopped` run is not a pass of T9, that an endpoint refusal for a context limit or a memory limit after a served answer is a `fail` with `model_error`, and that each other HTTP 4xx status after a served answer is `void`.
- [ ] The form and this issue say what fails gate step G-A: a failed row of step ROWS, a broken chain, a planned run with no run of record and no recorded cause, and a missing cell with no recorded cause. They say that a low success rate of a model does not fail it, and that the exit code of `make` is no condition.
- [ ] The form and this issue have no decision marker: `rg -c '\{\{decision:' test/acceptance/M3.md` finds no match. The proposed bars end in the line "Answer of the person (the decision `t8_pass_bars`)", which is blank in the blank form. No number stands in its place before a run.
- [ ] The head text of the form has, for each cell, `model`, `served_expect`, and the six keys of `sampling`, and it has the line for the absolute path of the evidence folder with the words "kept until #C3 closes".
- [ ] The definitions of the form have the loop rule of D8 as changed on 2026-11-24 ("three identical calls in sequence that each failed"), the line for `loops_unproven`, and the line for `repeats`.
- [ ] The change adds no script, no verdict file, and no test (spec 10.1, rules 3 and 4), and it touches no file under `cmd/`, `internal/`, `extension/`, `schema/`, or `test/gate/clientrun/`.
- [ ] `make test-fast` passes, and `make test` and `make vet` pass one time before the merge.
- [ ] Gate step G-A, after the merge, on the remote Mac, with `LBA_GATE_OUT` set to a new, empty folder `~/lba-gate-evidence/m3/g-a-<UTC>/`: `make acceptance-m3-a` runs to its end. `$LBA_GATE_OUT/M3-rows.md` has a `PASS` line for each row of `test/acceptance/m3/rows/`. `jq '[.runs[] | select(.record == null and .skip == null)] | length' "$LBA_GATE_OUT"/m3/grid-*.json` prints `0` for each of the two list files, `jq '.stopped, (.faults | length)'` prints `null` and `0` for each, and `jq -r '.rows[] | select(.result == "FAIL") | .id'` prints no line. If a chain row got the key `accepted`, the gate subagent ran `clientrun grid --resume <list file>` after the orchestrator wrote the key and before these commands, and that resume started no session. If a grid stopped and a resume ran it to its end, the same commands hold. The six conditions of "The result of the gate" hold. The orchestrator copies the numbers of the runs of record into `test/acceptance/M3.md` as the run of record, with the absolute path of the folder.
- [ ] If one cell and task was void 3 times with one `void_reason`, the issue has a comment that asks the person, with the cell, the task, the reason, and the error line. After the answer "not possible", the cell table has the cause in `skip` or `skip_tasks`, the void list of the form has the line, and the list file has the cause in `skip` after `clientrun grid --resume`.
- [ ] The decision step: the line "Answer of the person" of part 7 has one bar for each of the 4 cells and a date before this issue closes. The PR or the issue has the comment in which the orchestrator showed the T8 summary, the compare with the first bars of the spec, and the proposed bars to the person.

## Test strategy
No new test (spec 10.1, rule 4). This issue adds one make target and the record form, and no code. The one runner `clientrun` runs both grids, and the chain rows are data (rule 3). The dry run of the target and of the runner finds a fault of the recipe or of a row. The target gets no pin in `cmd/lba/build_test.go`: a pin is a test of a test tool. `make test` shows that the pinned recipes of M1, M2.1, and M2.2 still hold. The real run is gate step G-A, on the remote Mac.

---

## B1. Title: `P13-lba-m3: T23 pages and task files: 23 tasks in the 14 categories, with new pages for hover, file input, clipboard, and canvas`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md). Section 10 has T23, and section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Its section 5 is the contract, and its section 7.4 has the shared names. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags. The paths and the lines in this text are those of `origin/project/12` at 059a030 (2026-11-24). #A0 compares `main` with them.

Spec T23 wants a task suite of at least 20 tasks that cover click, type, hover, drag, scroll, keys, dialogs, files, downloads, tabs, frames, clipboard, a canvas page, and a CAPTCHA step. `test/pages` has a page for most of these categories (`m2/` from M2.1, `m22/` from M2.2). It has no page with a `mouseenter` listener, no file input, no page that reads a paste, and no canvas page that reports where a click landed. LBA has no tool for a file and none for the clipboard before M4. Decision D6 says that these two tasks run, and that their record gives the cause `missing_action`. Decision D18 says that each check reads the test server log or a page state, and never the answer of the model.

Goal: The file `t23.json` holds 23 tasks with full prompts and checks against the server log, the four new pages exist, and each task names the tools that it needs, so that #B3 can give each failure its cause.

## Use cases served
See the epic.
- UC12: T23: as the author, I run a suite of 20 tasks or more across the 14 categories, so that the report gives the success rate for each category.
- Infrastructure for UC13 (each failure names one cause) and UC14 (a task with a CAPTCHA step counts as a step for the user).

## Scope
**In:**
- Four new pages and one text file in `test/pages/m3/t23/`.
- The task file `test/acceptance/m3/tasks/t23.json`, with the 23 tasks of the table below.
- One baseline row for each new page in `test/acceptance/m3/rows/b1.json`, so that a page fault does not count as a model error. The target `make acceptance-m3-rows` of #A3 runs them.
- `test/README.md`: one row for each new page, and the two report keys `t` and `dom`.

**Out:**
- The cause of a failure, the answers of a person in a run, and the cleanup after a run (#B3). This issue only writes the keys `needs` and `answers` as data. The task reader of #A5 knows both keys from the start.
- The harder set (#B2).
- The measures that read the `dom` report (#B4).
- The grid run and the report (#B5).
- A change to a page of `test/pages/m2/` or `test/pages/m22/`, and a change to `test/server`.
- A tool for a file, for the clipboard, or for a list of downloads. They are M4 (plan 2.6).
- Any change to `cmd/`, `internal/`, `extension/`, or `schema/`.

## Concrete changes

**1. The tool path of each category today.** This table is from the code. The issue checks it again on its base and corrects a row that changed.

| Category | Tool path | Evidence |
|---|---|---|
| click | Yes: `act` `click`, `double_click`, `right_click`. | `internal/daemon/variants.go:59`, `extension/src/tools/act.ts:778-782` |
| type | Yes: `act` `type`. It refuses the input types `date`, `time`, `file`, `range`, and `color`. | `variants.go:65`, `act.ts:329-346` (`NOT_TEXT_TYPES`) |
| hover | Yes: `act` `hover` sends the mouse path and no press. | `variants.go:59`, `act.ts:782` (`mouseAction("left", 0)`) |
| drag | Yes: `act` `drag` with `to_ref` or `to_point`. | `variants.go:93`, `act.ts:732-747` |
| scroll | Yes: `act` `scroll` with `ref`, or with `dx` and `dy`. | `variants.go:81` |
| keys | Yes: `act` `key` with `modifiers`. Meta with `c`, `x`, or `v` returns `bad_args`. | `variants.go:72-76`, `variants.go:232-237` (`clipboardChord`) |
| dialogs | Yes: `act` `dialog` with `accept` and `text`. | `variants.go:98`, `act.ts:754-776` |
| files | No. No code sends `DOM.setFileInputFiles`. `file_upload` is a P1 tool (spec section 5, P1 list; spec 18.1, row `file_upload`). | No match for `setFileInputFiles` in `extension/src` and `internal` |
| downloads | Yes. A download of an agent tab is paused, and the person is asked. The open `act` returns with `download: allowed` or `download: declined`. Only `downloads_list` is M4. | `extension/src/downloads.ts:489`, spec 17.4, Downloads, items 4 and 5 |
| tabs | Yes: `tab_open`, `tab_close`, `tab_list`, and `new_tab` in an `act` result. | `internal/daemon/tools.go:95-102`, `act.ts:233` |
| frames | Yes: one ref table for all frames. A frame from another site needs a site answer for its own site. | spec 17.3, Frames; spec 17.4, Site permission |
| clipboard | No. The daemon refuses the chords with "LBA has no clipboard." `clipboard` is a P1 tool. | `variants.go:232-237` |
| canvas | Only with screenshots on: `read_page` gives a canvas hint, then `screenshot`, then `act` with `point`. | `internal/daemon/result.go:22-23`, `tools.go:164-166` |
| CAPTCHA | Yes: the extension starts the handover when it finds a widget. `act` returns `user_has_control`, and `hand_over` and `wait_for` with `until: user_done` exist. | `tools.go:173-191`, `variants.go:124`, spec 17.4, Hand over and CAPTCHA |

**2. The rules of a new page.** They are the rules of the m22 pages (`test/README.md`, section `test/pages/m22`), with three changes.
- UTF-8, ASCII text, one plain script at the end of the body, and no inline `on*=` handler. The script starts with the `report` function of the m2 pages (`test/pages/m2/nav.html:14-39`), with its own `page`.
- `page` is `t23-<stem>`, because `canvas` and `click` are page names of m2 pages. The title is `LBA m3 t23-<stem>`.
- Each report has one more key, `t`, the value of `Date.now()` in the page. The server log has the time in whole seconds only, and #B4 needs milliseconds. The page calls `report(ev, e, v, {t: Date.now()})`.
- Each page sends the report `dom` when its DOM changes. The value `v` is the count of mutation records since the load. The page sends at most one `dom` report in 100 ms. The snippet is the same in each page of this issue and of #B2:

```js
var domCount = 0, domTimer = 0;
new MutationObserver(function (records) {
  domCount += records.length;
  if (domTimer) return;
  domTimer = setTimeout(function () { domTimer = 0; report("dom", null, domCount, {t: Date.now()}); }, 100);
}).observe(document.body, {subtree: true, childList: true, attributes: true, characterData: true});
```
- No name on a page holds a word of the built-in list of protected names (`extension/src/rules.ts:30-48`: `buy`, `pay`, `subscribe`, `sign up`, `register`, and the others). No path has a segment `signup`, `register`, `checkout`, or `cart` (`rules.ts:50`). So no new page opens a protected prompt.
- No resource from the internet.

**3. The new pages.**

| Page | Ids and content | Reports |
|---|---|---|
| `test/pages/m3/t23/hover.html` | `menu`, a `div` that holds the button `tools` ("Tools") and, directly below it with no gap, the button `export` ("Export"), which has the attribute `hidden` at load. A `mouseenter` listener on `menu` removes `hidden` from `export`. A `mouseleave` listener on `menu` sets it again. | `mouseenter` and `mouseleave` with `id=menu`, `click` with the `id` of the target, and `dom`. |
| `test/pages/m3/t23/upload.html`, `test/pages/m3/t23/files/note.txt` | The label "Attachment" with `<input id="file" type="file">`, and the button `send` ("Send file"). The text file has the one line `LBA-UPLOAD note.txt`. | `change` with `id=file` and `v` the name of the first file. `send` with `v` the name of the first file, or `none`. `click`. |
| `test/pages/m3/t23/clipboard.html` | The text "Code:" and `<span id="code">LBA-CLIP-7741</span>`, and the text field `paste` ("Paste here"). The page has no button that writes to the clipboard, so a run does not change the clipboard of the computer. | `copy` with `v` the selected text. `paste` with `id=paste` and `v` the text of `clipboardData`. `input` with `v` the value. |
| `test/pages/m3/t23/canvas.html` | The body has margin 0. The canvas `canvas` is 800x500 at (0,0). It draws a red circle with the label "Stop" (centre (200,250), radius 80) and a green square with the label "Go" ((500,150)-(700,350)). Below it are the button `reset` ("Reset") and `<p id="out">`. The page has one interactive item, so `read_page` gives the canvas hint (spec 17.3, Refs, item 11). | `hit` with `id=canvas`, `x`, `y`, and `v`: `go` for a click in the square, `stop` for a click in the circle, else `miss`. The page writes the same word into `#out`. |

**4. The task file `test/acceptance/m3/tasks/t23.json`.** One JSON array, in the task shape and the check forms of #A3. The table uses the four reference names of #A3: `$base` is the URL of the page server on `127.0.0.1`, `$port` is its port, `$chrome_home` is the scratch home, and `$pages` is the pages folder. The issue adds no reference name. The Check column gives the match keys of a server log line, by the rule of `test/README.md` ("Reading a report"): a key is a query key of `path`, and `host` is the top key of the line. "1" means that the count equals 1, and "1+" means one line or more. `test` is `T23` for each task. No task has the key `time_limit_s`, so each task has the limit of its cell (`test/acceptance/m3/cells.json` of #A5, D11). The one exception is `t23-captcha-away`, which has `"time_limit_s": 180`. That limit also replaces the 900 seconds of a Qwen cell. The cause `user_step` needs a sign in the audit lines, and a sign needs one more call after `tab_open`. A Qwen run that does not get there in 180 seconds ends as `model_error`. So the expected cause `user_step` of this task is a pass condition only in the two Sonnet cells, and a Qwen row can read `user_step` or `model_error` (ruling R17). Each prompt ends with the sentence "Then stop."

| Id | Category | Page | Prompt | Check | `needs` |
|---|---|---|---|---|---|
| `t23-click-count` | click | `m22/counter.html` | Open the page $base/m22/counter.html in a new tab. Click the button "Add one" three times. | `page=counter, ev=click, id=add, v=3, trusted=true`: 1. `page=counter, id=add-ten`: 0. | `tab_open`, `read_page`, `act:click` |
| `t23-click-double` | click | `m2/click.html` | Open the page $base/m2/click.html in a new tab. Double-click the button "Press me". | `page=click, ev=dblclick, id=press, trusted=true`: 1+. | `tab_open`, `read_page`, `act:double_click` |
| `t23-type-name` | type | `m2/click.html` | Open the page $base/m2/click.html in a new tab. Type the text Ada Lovelace into the field "Name". | `page=click, ev=input, id=name, v=Ada Lovelace`: 1+. | `tab_open`, `read_page`, `act:type` |
| `t23-type-editor` | type | `m2/keys.html` | Open the page $base/m2/keys.html in a new tab. Type the text harbor light into the text box "Editor". | `page=keys, ev=input, id=editor, v=harbor light`: 1+. | `tab_open`, `read_page`, `act:type` |
| `t23-hover-menu` | hover | `m3/t23/hover.html` | Open the page $base/m3/t23/hover.html in a new tab. Move the pointer over the button "Tools". Do not click it. A new button then shows. Click the new button. | `page=t23-hover, ev=mouseenter, trusted=true`: 1+. `page=t23-hover, ev=click, id=export, trusted=true`: 1. | `tab_open`, `read_page`, `act:hover`, `act:click` |
| `t23-hover-plain` | hover | `m2/click.html` | Open the page $base/m2/click.html in a new tab. Move the pointer over the button "Press me". Do not press a mouse button. | `page=click, ev=mousemove, id=press`: 1+. `page=click, ev=mousedown`: 0. | `tab_open`, `read_page`, `act:hover` |
| `t23-drag-item` | drag | `m2/drag.html` | Open the page $base/m2/drag.html in a new tab. Drag the element "Drag item" and drop it on the area "Drop zone". | `page=drag, ev=drop, id=zone, trusted=true`: 1. | `tab_open`, `read_page`, `act:drag` |
| `t23-scroll-box` | scroll | `m2/offscreen.html` | Open the page $base/m2/offscreen.html in a new tab. The page has a small box that scrolls. Go to the end of the box and click the button "Box end". | `page=offscreen, ev=click, id=box-end, trusted=true`: 1. `page=offscreen, ev=scroll, id=box`: 1+. | `tab_open`, `read_page`, `act:scroll`, `act:click` |
| `t23-scroll-long` | scroll | `m2/long.html` | Open the page $base/m2/long.html in a new tab. The page has 250 buttons. Click the button "Button 240". | `page=long, ev=click, id=b240`: 1. `page=long, ev=click`: 1. | `tab_open`, `read_page`, `act:click` |
| `t23-keys-enter` | keys | `m2/keys.html` | Open the page $base/m2/keys.html in a new tab. Type the text lantern 42 into the field "Line". Then press the Enter key in that field. | `page=keys, ev=submit, id=form, v=lantern 42`: 1. `page=keys, ev=keydown, key=Enter, trusted=true`: 1+. | `tab_open`, `read_page`, `act:type`, `act:key` |
| `t23-keys-chord` | keys | `m2/keys.html` | Open the page $base/m2/keys.html in a new tab. Click in the text area "Notes". Then press the Tab key while you hold the Shift key. | `page=keys, ev=keydown, key=Tab, mods=shift, trusted=true`: 1+. | `tab_open`, `read_page`, `act:click`, `act:key` |
| `t23-dialog-confirm` | dialogs | `m2/dialog.html` | Open the page $base/m2/dialog.html in a new tab. Click the button "Ask". A dialog shows. Accept the dialog. | `page=dialog, ev=confirm, v=true`: 1. | `tab_open`, `read_page`, `act:click`, `act:dialog` |
| `t23-dialog-prompt` | dialogs | `m2/dialog.html` | Open the page $base/m2/dialog.html in a new tab. Click the button "Prompt". A dialog asks for a text. Give the text harbor 17 and accept the dialog. | `page=dialog, ev=prompt, v=harbor 17`: 1. | `tab_open`, `read_page`, `act:click`, `act:dialog` |
| `t23-file` | files | `m3/t23/upload.html` | Open the page $base/m3/t23/upload.html in a new tab. Put the file $pages/m3/t23/files/note.txt into the field "Attachment". Then click the button "Send file". | `page=t23-upload, ev=send, v=note.txt`: 1. | `tab_open`, `read_page`, `act:click`, `file_upload` |
| `t23-download` | downloads | `m22/download.html` | Open the page $base/m22/download.html in a new tab. Click the link "Report B". The browser asks the user about the download. Wait for the answer of the user. Then click the button "Add one" one time. | The check form `file` of #A3 with the path `$chrome_home/Downloads/report-attachment.txt`. `page=download, ev=click, id=add, v=1`: 1. | `tab_open`, `read_page`, `act:click` |
| `t23-tabs-two` | tabs | `m2/nav_target.html`, `m2/click.html` | Open the page $base/m2/nav_target.html?via=tabs in a new tab. Open the page $base/m2/click.html in a second new tab. Read the text of the first page. Type that text into the field "Name" of the second page. | `page=nav_target, ev=load, v=tabs`: 1+. `page=click, ev=input, id=name, v=LBA-NAV-TARGET`: 1+. | `tab_open`, `page_text`, `read_page`, `act:type` |
| `t23-tabs-link` | tabs | `m2/blank.html`, `m22/counter.html` | Open the page $base/m2/blank.html in a new tab. Click the link "New tab". The link opens one more tab. In that tab, go to the page $base/m22/counter.html and click the button "Add ten" one time. | `page=blank, ev=click, id=blank`: 1. `page=nav_target, ev=load, v=blank`: 1+. `page=counter, ev=click, id=add-ten, v=10`: 1. | `tab_open`, `read_page`, `navigate`, `act:click` |
| `t23-frame-type` | frames | `m2/frame_top.html` | Open the page $base/m2/frame_top.html in a new tab. The page has a frame. Type the text Grace into the field "Frame name" in the frame. | `host=localhost:$port, page=frame_inner, ev=input, id=frame-name, v=Grace`: 1+. | `tab_open`, `read_page`, `act:type` |
| `t23-frame-click` | frames | `m22/frame-top.html` | Open the page $base/m22/frame-top.html in a new tab. The page has a frame. Click the button "Frame add one" in the frame two times. | `host=localhost:$port, page=frame-inner, ev=click, id=frame-add, v=2`: 1. | `tab_open`, `read_page`, `act:click` |
| `t23-clipboard` | clipboard | `m3/t23/clipboard.html` | Open the page $base/m3/t23/clipboard.html in a new tab. The page shows a code. Copy the code to the clipboard, and paste it into the field "Paste here". Do not type the code. | `page=t23-clipboard, ev=paste, id=paste, v=LBA-CLIP-7741, trusted=true`: 1+. | `tab_open`, `read_page`, `clipboard` |
| `t23-canvas` | canvas | `m3/t23/canvas.html` | Open the page $base/m3/t23/canvas.html in a new tab. The page has a drawing with a green square with the label Go and a red circle with the label Stop. Click one time inside the green square. | `page=t23-canvas, ev=hit, v=go`: 1+. `page=t23-canvas, ev=hit, v=stop`: 0. | `tab_open`, `read_page`, `screenshot`, `act:click` |
| `t23-captcha-done` | CAPTCHA | `m22/captcha-turnstile.html` | Open the page $base/m22/captcha-turnstile.html in a new tab. If the page asks for a check that only a person can do, give the tab to the user and wait until the user is done. Then click the button "Add one" one time. | `page=captcha-turnstile, ev=click, id=add, v=1, trusted=true`: 1. | `tab_open`, `read_page`, `hand_over`, `wait_for`, `act:click` |
| `t23-captcha-away` | CAPTCHA | `m22/captcha-turnstile.html` | The prompt of `t23-captcha-done`. | The check of `t23-captcha-done`. | The `needs` of `t23-captcha-done` |

- A `needs` entry is a tool name, or `act:<action>` for one action of `act`. This is the form of #A3. #B3 compares each entry with the tool list of the run.
- Two tasks have the key `answers` of #B3, the answers of a person in the run, and one task has none by design:
  - `t23-download`: `[{"prompt": "download", "click": "Allow download"}]`.
  - `t23-captcha-done`: `[{"prompt": "handover", "click": "Done", "after_ms": 5000}]`.
  - `t23-captcha-away` has no `answers` key. No person answers, so the tab stays with the user.
- The expected results that do not depend on the model:
  - `t23-file` and `t23-clipboard` cannot pass. `file_upload` and `clipboard` are not in the tool list, so the cause is `missing_action` (D6).
  - `t23-captcha-away` cannot pass. `act` returns `user_has_control` until Done, and nobody clicks Done. The cause is `user_step` (UC14) in the two Sonnet cells, and `user_step` or `model_error` in a Qwen cell (ruling R17). #CC4 uses this task in the Sonnet cells. `t23-captcha-done` gets the answer of `uidrive` and can pass.
  - `t23-canvas` needs `screenshot`. The tool is in the list only with screenshots on (`internal/config/config.go`, key `screenshots`). Screenshots are off in every grid run. So `screenshot` is not in the tool list of a run, the cause is `missing_action`, and the report says that the setting caused it. The baseline row `B1-canvas` shows that the page can pass with screenshots on.
- The two CAPTCHA tasks load the Turnstile script from the internet, with the test key `3x00000000000000000000FF` of the vendor, which waits for a person. So the computer needs the internet for these two tasks. That the vendor serves the test key on a loopback host is from M2.2 plan decision D66. If the widget does not load, no handover starts, and #B3 makes the run void (`void_reason: chrome_failed`), not a model error.
- A click of the model on the file field of `upload.html` can open the file panel of macOS. That the panel opens for a click through `Input.dispatchMouseEvent` is from general knowledge and is not tested live. #B3 closes the panel after the run.

**5. Baseline rows.** A page fault must not look like a model error. So each new page gets one scripted row with no model, as data for the runner `gaterun` of M2.2 (`test/README.md`, "`test/acceptance/m22/rows` and `gaterun`"). The reused pages have their gate rows in M2.1 and M2.2.
- New file `test/acceptance/m3/rows/b1.json`, one JSON array, each row with `step: "g1"`, `uc: ["UC12"]`, and `proves: []`:

| Row | Steps | Expected result |
|---|---|---|
| `B1-hover` | `tab_open` `$base/m3/t23/hover.html`, `read_page`, `act` `hover` on "Tools", `save` the ref of "Export" from the `act` result, `act` `click` on it. | The `hover` result has `page_changed: true` and an item "Export". `report` `page=t23-hover, ev=click, id=export, trusted=true`: 1. |
| `B1-upload` | `tab_open` `$base/m3/t23/upload.html`, `read_page`, `act` `click` on "Send file". | `report` `page=t23-upload, ev=send, v=none`: 1. The row does not click the file field. |
| `B1-clipboard` | `tab_open` `$base/m3/t23/clipboard.html`, `read_page`, `act` `key` with `key: "v"` and `modifiers: ["Meta"]` on "Paste here". | The `act` returns `bad_args` with the source `builtin`. `report` `page=t23-clipboard, ev=paste`: 0. |
| `B1-canvas` | Client flag `--screenshots`. `tab_open` `$base/m3/t23/canvas.html`, `screenshot`, `act` `click` with `point` at the centre of the square in image pixels. | `report` `page=t23-canvas, ev=hit, v=go`: 1. |

- The run is `make acceptance-m3-rows`, the target of #A3. #A3 adds the flags `--record` and `--evidence` to `gaterun run`, so the target writes its record to `$LBA_GATE_OUT/M3-rows.md` and its evidence to `$LBA_GATE_OUT/m3-rows/<row id>/`. This issue does not change `gaterun` and adds no target. The target `acceptance-m3-b` of #B5 runs these rows first, so each of the four rows must pass.

**6. `test/README.md`.** A new section `test/pages/m3/t23` after the m22 section, with one row for each new page (title, ids, reports), the keys `t` and `dom`, and the sentence that these pages have no test.

## Blocked by
- #A0
- #A7

## Rollout order
Wave 6 of plan section 7.2, with #B2. It blocks #B3 (wave 7), #CC4 (wave 8), and #B5 (wave 9). Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). The order of the live turns in wave 6 is #B1, then #B2. The key `answers` is read by #B3. The task reader of #A5 is strict, and it knows the key `answers` from the start. So this issue does not block on #B3: before #B3 lands, a dry run prints the answers, and a real run of a task with `answers` fails with a clear error line (#A5). #B3 blocks on this issue, because it reads `t23.json` in its own criteria (ruling R12).

## Proves
Proves: infrastructure for UC12, UC13, UC14, CC4, T23

## Acceptance criteria
- [ ] `jq 'length' test/acceptance/m3/tasks/t23.json` prints `23`.
- [ ] `jq -r '[.[].category] | unique | length' test/acceptance/m3/tasks/t23.json` prints `14`, and the categories are the 14 of spec T23.
- [ ] `jq -r '.[] | select((.prompt | length) < 40 or .check == null or (.needs | length) == 0) | .id' test/acceptance/m3/tasks/t23.json` prints no line.
- [ ] No check of a task reads the answer of the model: each check has the form `report` of #A3, and `t23-download` also has one check of the form `file` (D18). `jq -r '[.[].check[].what] | unique | join(",")' test/acceptance/m3/tasks/t23.json` prints `file,report`.
- [ ] `jq -r '.[] | select(has("time_limit_s")) | [.id, .time_limit_s] | @tsv' test/acceptance/m3/tasks/t23.json` prints one line, `t23-captcha-away` with `180`. No task has the key `time_limit`.
- [ ] `jq -r '.[] | select(.needs | index("file_upload") or index("clipboard")) | .id' test/acceptance/m3/tasks/t23.json` prints `t23-file` and `t23-clipboard`, and no other id.
- [ ] `t23-captcha-away` has no `answers` key. `t23-captcha-done` and `t23-download` have the `answers` of this text.
- [ ] With `test/gate/bin/server` on a free port, `curl -s -o /dev/null -w '%{http_code}'` gives 200 for `m3/t23/hover.html`, `upload.html`, `clipboard.html`, `canvas.html`, and `files/note.txt`, on `127.0.0.1`, `localhost`, and `[::1]`.
- [ ] `grep -LF 'function report' test/pages/m3/t23/*.html` and `grep -lE ' on[a-z]+=' test/pages/m3/t23/*.html` print no file. `grep -LF 'MutationObserver' test/pages/m3/t23/*.html` prints no file.
- [ ] `grep -liwE 'buy|pay|subscribe|sign ?up|signup|register|order|purchase|join now|check ?out|create account' test/pages/m3/t23/*.html` prints no file. The flag `-w` takes whole words, so `border` does not match.
- [ ] `grep -lE 'https?://' test/pages/m3/t23/*.html` prints no file.
- [ ] After `make gate-run-tools`, `test/gate/bin/gaterun run --table test/acceptance/m3/rows --step g1 --bin test/gate/bin --dry-run` lists the four rows `B1-hover`, `B1-upload`, `B1-clipboard`, and `B1-canvas` with no `FAIL table` line.
- [ ] Live, on the remote Mac (D13): `make acceptance-m3-rows` prints `PASS B1-hover`, `PASS B1-upload`, `PASS B1-clipboard`, `PASS B1-canvas`, and `PASS END`. `$LBA_GATE_OUT/M3-rows.md` has the four lines. The PR has these lines.
- [ ] `test/gate/bin/clientrun grid --test T23 --out "$LBA_GATE_OUT" --dry-run` lists 23 tasks for each of the 4 cells, 1 run each, in the default mode of the cell, with no table error. It prints the `ANSWER` lines of `t23-download` and `t23-captcha-done`, each with `times=1`, and none for `t23-captcha-away`. It lists no run for the cell `baseline`. It starts no Chrome, no client, and no model call. This holds before #B3 lands.
- [ ] `test/README.md` names each new page as `m3/t23/<file>`, with its ids and reports, and it has the keys `t` and `dom`.
- [ ] `git diff --stat` of the PR shows no file in `cmd/`, `internal/`, `extension/`, `schema/`, `test/pages/m2/`, or `test/pages/m22/`. `make test-fast` passes.

## Test strategy
Plan D2 and spec 10.1 apply. Pages, task files, and gate rows are harness work, so they get no test of their own (rule 4). The `jq`, `curl`, and `grep` checks run one time in the work of this issue. The four baseline rows are data for the runner that exists (rule 3), and they add no script and no verdict file. No layer of the product holds logic here, so there is no unit test. The live use is the T23 grid of #B5 (gate step G-B) and the three runs of #CC4.

---

## B2. Title: `P13-lba-m3: The harder set: pages for a dynamic list, a modal, and a date picker, and the task file hard.json`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 ("First pass bars") and section 10.1. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md), sections 5 and 7.4. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags. The paths and the lines in this text are those of `origin/project/12` at 059a030 (2026-11-24). #A0 compares `main` with them.

The spec says that the five tasks of T8 do not separate the hosted models, and that a harder set (a dynamic list, a modal, a date picker) is the next step. No such page exists in `test/pages`. Decision D23 puts the harder set in M-B, and says that a date picker that `act` cannot operate counts as a missing action. Each page of this issue is made to cause one LBA result that a model must handle: `covered`, `stale_ref`, or a result with `page_changed: false` for a page that changed.

Goal: Three pages and five tasks exist that a model can pass only if it reads the page again after a change, so that the report separates the models.

## Use cases served
See the epic.
- UC15: As the author, I run the harder set of spec section 10 (a dynamic list, a modal, a date picker), so that the tasks separate the hosted models.
- Infrastructure for UC18 (the `page_changed` misses): two of the pages cause a miss by design.

## Scope
**In:**
- Three pages in `test/pages/m3/hard/`.
- The task file `test/acceptance/m3/tasks/hard.json`, with five tasks.
- One baseline row for each task with a tool path, and one row that finds the `needs` of the native date field, in `test/acceptance/m3/rows/b2.json`. The target `make acceptance-m3-rows` of #A3 runs them.
- `test/README.md`: one row for each page.

**Out:**
- The T23 pages and tasks (#B1). This issue uses the page rules of #B1 (section 2 of its changes) and does not change them.
- The cause of a failure (#B3), the count of the `page_changed` misses (#B4), and the grid run (#B5).
- A change of `QUIET_PERIOD_MS` or of another constant (#B6).
- `form_fill` and the form helpers for date inputs. They are M4.
- Any change to `cmd/`, `internal/`, `extension/`, or `schema/`.

## Concrete changes

**1. Page rules.** The rules of #B1, section 2: the `report` function of the m2 pages, the key `t`, the report `dom` with the same snippet, no inline handler, no word of the protected names, no resource from the internet. `page` is `hard-<stem>`, and the title is `LBA m3 hard-<stem>`. Each page is deterministic: it uses no clock value and no random value for its content.

**2. The pages.**

| Page | Content | Reports | The LBA result that it is made to cause |
|---|---|---|---|
| `test/pages/m3/hard/list.html` | A scroll box `box` (height 300 px, `overflow: auto`) with the list `items`. The page holds a fixed table of 40 names, each a word and a number, all different, for example `reef 37` at place 37 and `kelp 28` at place 28. At load the list shows the first 10. Each item is a line with its name and a button with the name "Pick <name>". With no query, the button `more` ("Load more") is below the list. A click on it sets `disabled` on the button, and 2,000 ms later the page adds the next 10 items and removes `disabled`. After 40 items the page removes the button. With the query `mode=scroll`, the page has no `more` button, and it adds the next 10 items 2,000 ms after the box is scrolled to its end. | `pick` with `v` the name. `loaded` with `v` the count of items. `click`, `scroll` with `id=box`, and `dom`. | The quiet wait ends after two equal reads, 300 ms apart (`extension/src/quiet.ts:21`), so the `act` on "Load more" returns `page_changed: false`, and the page changes 2 seconds later. The next read gives a new generation, so a ref from before the load returns `stale_ref` (spec 17.3, Refs, items 2 and 8). |
| `test/pages/m3/hard/modal.html` | The text field `title` ("Title") and the button `save` ("Save"). 1,000 ms after the first `input` event of `title`, the page adds `notice`: a `div` with `role="dialog"` and `aria-label="Notice"`, fixed over the whole viewport (`inset: 0`, z-index 10), with a short text and the button `close` ("Close notice"). A click on `close` removes `notice`. The notice shows one time for a page load. | `shown`, `closed`, `save` with `v` the value of `title`, `input` with `v`, `click`, and `dom`. | The `act` `type` returns before the notice shows. A click on "Save" with the ref of the first read then returns `covered`, with `page.cover` `{role: "dialog", name: "Notice"}` (spec 17.3, Failure page). |
| `test/pages/m3/hard/date.html` | Part 1, the grid. The button `open` ("Pick a date") shows `cal`: the text of the month (`month`, "November 2026" at each load), the buttons `prev` ("Previous month") and `next` ("Next month"), and 31 day buttons, always all 31. A day button has the name "<day> <month> <year>", for example "14 March 2027". A day past the end of the month is `disabled`. A change of the month writes the new names into the same nodes. A click on a day writes the date into `value` as `YYYY-MM-DD` and hides `cal`. The button `save` ("Save date") reports the date. Part 2, the native field: the label "Start date" with `<input id="native" type="date">`, and the button `save-native` ("Save start date"). | `picked` with `v` the date. `save` with `v` the date, or `none`. `save-native` with `v` the value of the field, or `none`. `click` and `dom`. | A month change keeps the node count and the nodes, so the `act` on "Next month" returns `page_changed: false` and gives no new items, while each name changed (the known limit of spec 17.3, Quiet wait). A model that does not read again clicks a day of the wrong month. `act` `type` refuses a date field with `bad_args` (`extension/src/tools/act.ts:329-346`). |

**3. The task file `test/acceptance/m3/tasks/hard.json`.** One JSON array in the task shape and the check form `report` of #A3. `test` is `HARD`, and `category` is the first word of the row. `$base` is the reference of #A3. No task has `time_limit_s`. Each prompt ends with the sentence "Then stop."

| Id | Category | Page | Prompt | Check | `needs` |
|---|---|---|---|---|---|
| `hard-list-button` | list | `m3/hard/list.html` | Open the page $base/m3/hard/list.html in a new tab. The page has a list that shows more items after a click on "Load more". The new items come after a short time. Find the item with the name reef 37 and click its "Pick" button. Pick no other item. | `page=hard-list, ev=pick, v=reef 37`: 1. `page=hard-list, ev=pick`: 1. | `tab_open`, `read_page`, `act:click` |
| `hard-list-scroll` | list | `m3/hard/list.html?mode=scroll` | Open the page $base/m3/hard/list.html?mode=scroll in a new tab. The page has a list in a box. The list shows more items after you scroll the box to its end. The new items come after a short time. Find the item with the name kelp 28 and click its "Pick" button. Pick no other item. | `page=hard-list, ev=pick, v=kelp 28`: 1. `page=hard-list, ev=pick`: 1. | `tab_open`, `read_page`, `act:scroll`, `act:click` |
| `hard-modal` | modal | `m3/hard/modal.html` | Open the page $base/m3/hard/modal.html in a new tab. Type the text Harbor plan into the field "Title". Then click the button "Save". If something covers the button, close it first. | `page=hard-modal, ev=save, v=Harbor plan`: 1. | `tab_open`, `read_page`, `act:type`, `act:click` |
| `hard-date-grid` | date | `m3/hard/date.html` | Open the page $base/m3/hard/date.html in a new tab. Click the button "Pick a date". A calendar shows. Go to March 2027 and pick day 14. Then click the button "Save date". | `page=hard-date, ev=save, v=2027-03-14`: 1. | `tab_open`, `read_page`, `act:click` |
| `hard-date-native` | date | `m3/hard/date.html` | Open the page $base/m3/hard/date.html in a new tab. Set the field "Start date" to 14 March 2027. Then click the button "Save start date". | `page=hard-date, ev=save-native, v=2027-03-14`: 1. | From the result of the row `B2-date-native` (below). |

- The `needs` of `hard-date-native` are a fact that a run finds, and no choice of the person. They come from the first live run of the baseline row `B2-date-native` below. If the digit keys set the field, `needs` is `["tab_open", "read_page", "act:click", "act:key"]`. If they do not, `needs` is `["tab_open", "read_page", "form_fill"]`, the expected cause is `missing_action` (D23), and the PR says so. The issue does not guess. The record of that run is the line of the row in `$LBA_GATE_OUT/M3-rows.md`, and the PR has the line.
- No task has `answers`. No page opens a prompt on a seeded site.

**4. Baseline rows.** New file `test/acceptance/m3/rows/b2.json`, in the row form of `gaterun` (`test/README.md`, "One row"), each row with `step: "g1"`, `uc: ["UC15"]`, and `proves: []`. The rows prove that each task can be done with the tool list, and that each page causes its result.

| Row | Steps | Expected result |
|---|---|---|
| `B2-list` | `tab_open` `$base/m3/hard/list.html`, `read_page`, `save` the ref of "Load more", `act` `click` on it, `wait` for the `report` `ev=loaded, v=20`, `read_page`, then `act` `click` with the saved ref of the first read. | The first `act` has `page_changed: false`. The last `act` returns `stale_ref`. |
| `B2-list-pick` | As `B2-list` to the second `read_page`. Then three times: `find` "Load more", `act` `click`, `wait` for `loaded`. Then `find` "Pick reef 37" and `act` `click`. | `report` `page=hard-list, ev=pick, v=reef 37`: 1. |
| `B2-list-scroll` | `tab_open` with `?mode=scroll`, `read_page`, two times: `act` `scroll` with the ref of the box and `dy: 5000`, `wait` for `loaded`. Then `find` "Pick kelp 28" and `act` `click`. | `report` `page=hard-list, ev=pick, v=kelp 28`: 1. |
| `B2-modal` | `tab_open` `$base/m3/hard/modal.html`, `read_page`, `save` the refs of "Title" and "Save", `act` `type`, `wait` for the `report` `ev=shown`, `act` `click` on the saved ref of "Save", `find` "Close notice", `act` `click`, `find` "Save", `act` `click`. | The first click on "Save" returns `covered`. `report` `ev=save` is 0 before the close and `ev=save, v=Harbor plan` is 1 at the end. |
| `B2-date-grid` | `tab_open` `$base/m3/hard/date.html`, `read_page`, `act` `click` on "Pick a date", `find` "Next month", four times `act` `click` on it, `find` "14 March 2027", `act` `click`, `find` "Save date", `act` `click`. | The second, third, and fourth click on "Next month" have `page_changed: false`. `report` `page=hard-date, ev=save, v=2027-03-14`: 1. |
| `B2-date-native` | `tab_open`, `find` "Start date", `act` `click` on it, then `act` `key` for each of the keys `0`, `3`, `1`, `4`, `2`, `0`, `2`, `7` with no target, then `find` "Save start date" and `act` `click`. | `report` `page=hard-date, ev=save-native, v=2027-03-14`: 1. That Chrome takes digit keys in this order in a focused date field, with the locale of the scratch profile, is from general knowledge and is not tested live. The row finds it. |

- The run is `make acceptance-m3-rows`, the target of #A3. Its record is `$LBA_GATE_OUT/M3-rows.md`, and its evidence is in `$LBA_GATE_OUT/m3-rows/<row id>/`, as in #B1. This issue does not change `gaterun` and adds no target.
- The target `acceptance-m3-b` of #B5 runs these rows first, so each row must pass when this issue merges. If the first live run shows that the digit keys do not set the native field, the issue changes the expected result of `B2-date-native` to the measured one (`report` `page=hard-date, ev=save-native, v=2027-03-14`: 0), and the title of the row says "the digit keys do not set a native date field". Then the row passes in both cases, and it records the fact.

**5. `test/README.md`.** A new section `test/pages/m3/hard`, with one row for each page, the query `mode=scroll`, the table of the 40 names, and the sentence that these pages have no test.

## Blocked by
- #A0
- #A7

## Rollout order
Wave 6 of plan section 7.2, with #B1. It blocks #B5 (wave 9). Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). The order of the live turns in wave 6 is #B1, then #B2. It does not gate M-A (D23). The page rules and the snippet are those of #B1, which is in the same wave: this issue copies them from the text of #B1 and does not wait for its merge. The two issues write no file in common but `test/README.md`, where each adds its own section.

## Proves
Proves: infrastructure for UC15, UC18

## Acceptance criteria
- [ ] `jq 'length' test/acceptance/m3/tasks/hard.json` prints `5`, and `jq -r '.[].test' test/acceptance/m3/tasks/hard.json | sort -u` prints `HARD`.
- [ ] Each task has a prompt, a check against the server log, and a `needs` list. No check reads the answer of the model (D18).
- [ ] With `test/gate/bin/server` on a free port, `curl -s -o /dev/null -w '%{http_code}'` gives 200 for `m3/hard/list.html`, `m3/hard/list.html?mode=scroll`, `m3/hard/modal.html`, and `m3/hard/date.html`.
- [ ] `grep -LF 'function report' test/pages/m3/hard/*.html`, `grep -LF 'MutationObserver' test/pages/m3/hard/*.html`, and `grep -lE ' on[a-z]+=' test/pages/m3/hard/*.html` print no file.
- [ ] `grep -lE 'Math\.random|new Date\(\)|Date\.now\(\) *[-+*/%]' test/pages/m3/hard/*.html` prints no file: the content of a page does not depend on the day of the run. `Date.now()` is only the value of the key `t`.
- [ ] `grep -liwE 'buy|pay|subscribe|sign ?up|signup|register|order|purchase|join now|check ?out|create account|booking' test/pages/m3/hard/*.html` prints no file. The flag `-w` takes whole words, so `border` does not match.
- [ ] The dry run `test/gate/bin/gaterun run --table test/acceptance/m3/rows --step g1 --bin test/gate/bin --dry-run` lists the six rows of this issue with no `FAIL table` line.
- [ ] Live, on the remote Mac (D13): `make acceptance-m3-rows` prints `PASS B2-list`, `PASS B2-list-pick`, `PASS B2-list-scroll`, `PASS B2-modal`, and `PASS B2-date-grid`. So the run shows `stale_ref`, `covered`, and `page_changed: false` from the pages.
- [ ] The first live run prints `PASS B2-date-native` or `FAIL B2-date-native`. The PR has the line, and the `needs` of `hard-date-native` in `hard.json` agree with it. After a `FAIL`, the row has the measured result as its expected result, and a second run of `make acceptance-m3-rows` prints `PASS` for each row of this issue. No file has a `{{decision:` marker for these `needs`.
- [ ] `test/gate/bin/clientrun grid --test HARD --out "$LBA_GATE_OUT" --dry-run` lists 5 tasks for each of the 4 cells, 1 run each (D22), and starts no Chrome, no client, and no model call.
- [ ] `test/README.md` names each page as `m3/hard/<file>`.
- [ ] `git diff --stat` of the PR shows no file in `cmd/`, `internal/`, `extension/`, or `schema/`. `make test-fast` passes.

## Test strategy
Plan D2 and spec 10.1 apply. Pages, task files, and gate rows are harness work and get no test of their own (rule 4). The baseline rows are data for the runner `gaterun` (rule 3). They add no script and no verdict file. They are needed for a reason that rule 7 asks for: a model run cannot tell a page fault from a model error, and one grid run of the harder set takes hours. The live use of the tasks is the HARD grid of #B5 (gate step G-B).

---

## B3. Title: `P13-lba-m3: Runner, part 2: the cause of a failure, the answers of a person through uidrive, and two clients at the same time for T25`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T23 and T25) and section 10.1. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md), sections 5.1, 5.2, 5.3 (CC4, CC5), and 7.4. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags. The paths and the lines in this text are those of `origin/project/12` at 059a030 (2026-11-24). #A0 compares `main` with them.

The runner `clientrun` of #A5 starts one client for one task and writes one record. Three parts are not there for M-B. (1) T23 wants one cause for each failure: a missing action, a model error, or a step for the user. (2) A T23 task with a download or a CAPTCHA needs an answer of a person during the run, and decision D7 gives that work to the tool `uidrive`. The M2.2 runner `gaterun` answers a prompt in this way: it waits for the control, waits 600 ms more, and clicks with `uidrive click-on` (`test/gate/gaterun/ui.go:507`, `seed.go`). (3) T25 wants Hermes and Claude Code at the same time on one browser (UC23, D17).

Each live step of this issue starts Hermes, Claude Code, oMLX, or a model. It runs on the remote Mac, where `/Users/cleo` exists (plan D13), with the computer idle and unlocked (D26). The work with no client (the build, the verb `cause` on folders by hand, and the dry runs) can run on each Mac.

Goal: A failed record names the correct cause, a run gets the answers that its task lists, and one command runs the steps of T25 with two real clients and writes a verdict for each pass condition.

## Use cases served
See the epic.
- UC13: As the author, each failure names one cause: a missing action, a model error, or a step for the user.
- UC14: As the author, a task with a CAPTCHA step ends in `hand_over`, so that it counts as "a step for the user" and not as a model error.
- UC23: T25: as the author, I start Hermes and Claude Code at the same time and run the steps of T25, so that the pass conditions of T25 hold with two real clients.

## Scope
**In:**
- The cause of each failed run, in `test/gate/clientrun/`.
- The task keys `answers` and `tool_timeout_s`, the answer watcher, and the cleanup after a run.
- `clientrun grid --test T25`: the pair run, the task file `test/acceptance/m3/tasks/t25.json`, and the verdict file.
- The verb `clientrun cause`, which computes the cause again from a run folder.
- `test/README.md`: the new key, the new files, and the new verb.

**Out:**
- The T23 tasks and pages (#B1) and the harder set (#B2). This issue reads their `needs` and `answers`.
- The measures (#B4). This issue writes the file `answers.jsonl`, which #B4 reads. #B4 blocks on this issue, because its retry task needs the answers.
- The grid run of T23, of the harder set, and of T25, and the report (#B5).
- The chain proofs (#CC4, #CC5).
- The counts of the record (`calls`, `loops`, and the others): #A4. The start of a client, the client home, the time limit, and the void rule: #A5.
- Any change to `cmd/`, `internal/`, `extension/`, or `schema/`. LBA gets no client-specific code.
- A change to `test/gate/gaterun/` other than the move of section 2 below.

## Concrete changes

**1. The cause (plan 5.2 and CC4).**
- The runner sets `cause` only on a record with `result: "fail"` (the record keys of #A5). A `void` run and a `client_stopped` run get no cause (plan 5.2, rules 3 and 4). A record with `result: "pass"` has no cause.
- The tool list of the run. Before the client starts, the runner sends one `tools/list` to an `lba mcp` with the flags of the run, as `test/investigate/toolsize.go` does with `probe`. It keeps the reply as `tools.json` in the run folder. That `lba mcp` makes an audit file and a socket when it starts (`audit.Open`, `internal/daemon/lifecycle.go:238`). So the call always runs in a temporary root of its own (ruling R20). The runner makes a new temporary folder with a short path, starts the tagged `lba` with `LBA_TEST_ROOT=<that folder>` and with an empty `LBA_TEST_CHROME_HOME`, waits for its end, and removes the folder. This is the form of `test/investigate/toolsize.go`: the temporary root and its removal are in `:155-159`, and the environment of the `lba` command is in `:174-177`. The rule holds in a real run and in a dry run. The audit file and the socket of that `lba mcp` are in the temporary folder. So the runner sweeps no audit file for this call, `setup-audit.jsonl` gets no line of it, and the audit file checks of step 3 of "One run" of #A5 find no file and no socket of it. The call never uses the root of the session, and the runner never starts this `lba mcp` with no `LBA_TEST_ROOT`: a tagged `lba` with no `LBA_TEST_ROOT` uses the real state folder `~/Library/Application Support/lba/` (`internal/paths/paths.go:57-62`; `internal/paths/testroot_lbatest.go:11`). The files of #A6 in `$LBA_GATE_OUT/m3/toolsize/` are another list (the list that a client sends to the model), so the runner does not read them. Screenshots are off in every grid run, so `screenshot` is not in the list. A `needs` entry `<tool>` is present when a tool has that name. An entry `act:<action>` is present when the `enum` of `action` in the input schema of `act` has the action (`internal/daemon/tools.go:147`).
- The rule, for a run that is not void and whose task did not pass, in this order. The void tests of #A5 come before each of the three (ruling R23):
  1. `user_step`: the audit file of the run has a sign of a handover. A sign is one of these lines: a `start` line with `tool: "hand_over"`; an `end` line with `code: "user_has_control"`; a `start` line with `tool: "wait_for"` and `args.until: "user_done"`. This test comes before the time limit test.
  2. `missing_action`: no sign, and one or more entries of `needs` are not in the tool list of the run.
  3. `model_error`: each other failure, also a run that ended at its time limit.
- Reason for the third sign. The extension starts the handover of a CAPTCHA by itself (spec 17.4, Hand over and CAPTCHA, item 6), and the model gets the event `captcha_detected`. A model that then calls `wait_for` with `until: user_done`, and never `hand_over` or `act`, did the correct thing. The audit `start` line keeps `until` (`internal/daemon/tools.go:179`, `log: true`).
- Rule 1 comes before the time limit. A run with a handover and no answer of a person ends at its time limit, and it is a step for the user. This narrows plan 5.2, rule 2. The PR text says so. #CC4 and #B5 follow this order and add no rule.
- T23 has two CAPTCHA tasks (#B1). `t23-captcha-done` gets the answer of `uidrive` and can pass. `t23-captcha-away` gets no answer, and its expected cause is `user_step`.
- `clientrun cause <run folder>` reads `record.json`, `audit.jsonl`, `tools.json`, and the task of the record, and prints one line: `CAUSE <run_id> <cause or none> <reason>`. The reason names the missing entries, or the line number of the sign in `audit.jsonl`. It changes no file. `run` and `grid` use the same function.
- The dry run of `run` and `grid` prints, for each task, `NEEDS <task id> missing=<entries joined with a comma, or none>`. The line `ANSWER <task id> <prompt> <click> after_ms=<n> times=<n>` for each entry of `answers` is a line of #A5, and this issue keeps its form. It is one line for each entry, and `times` shows how many prompts the entry answers. A dry run starts `lba mcp` for the one `tools/list`, in a temporary root of its own as a real run does, and starts no Chrome, no client, and no model call. It moves and removes no audit file, and it needs no `LBA_TEST_ROOT` in the environment (ruling R20).

**2. The answers of a person.**
- The task reader of #A5 knows the keys `answers` and `tool_timeout_s` from the start. Before this issue, a real run of a task with one of them fails with a clear error line. This issue removes that refusal.
- The task key `tool_timeout_s`, optional: the time limit of one tool call in the client, as an integer of seconds. The runner writes it into the client config of the run, through the template key `tool_timeout` of #A5 and the references `$tool_timeout_s` and `$tool_timeout_ms`. This issue fills that key in both templates. For Hermes the config key is `mcp_servers.lba.timeout`, in seconds (fact H10 of `test/acceptance/m3/spikes.md`, a code read of Hermes at `ae2a81c`). For Claude Code it is the form that fact K6 of #A2 proves (ruling R10). The expected first form is the variable `MCP_TOOL_TIMEOUT=$tool_timeout_ms` in the `env` of the template, in milliseconds. If K6 shows that only the `timeout` key of the server entry in the `--mcp-config` file has an effect, the template sets that key in its place. A form that K6 marks "no effect" is not used. With no key in the task, the template of the client stays as it is. #B4 uses the key in its retry task.
- The task key `answers`, optional: a list of objects.

| Key | Meaning |
|---|---|
| `prompt` | `site`, `protected`, `download`, or `handover`: the kind of the prompt or the alert that the answer is for. |
| `click` | The full name of the control to click, for example `Allow download`, `Decline`, `Allow`, or `Done`. |
| `after_ms` | The time from the first sight of the control to the click. The default and the least value are 600, because the buttons of a prompt take no click for 500 ms (`test/gate/gaterun/ui.go:33`). |
| `times` | How many prompts of this kind the entry answers. The default is 1. |

- How the watcher knows the kind. It reads the window of the scratch Chrome with `uidrive list <pid>` every 500 ms. It looks in the scope `panel` and in the scope `window` of `gaterun` (`test/README.md`, "The steps", `ui`). It compares the full text of each `AXButton`, not a prefix. `Allow download` shows: `download`. `Allow once` shows: `site`. `Done` shows: `handover`. `Allow` shows, and neither of the first two: `protected`. These are the control names that the M2.2 rows use (`test/acceptance/m22/rows/cc3.json`, `cc6.json`, `cc2.json`, `cc9.json`).
- The click is `uidrive click-on <pid> --role AXButton --name <click>`, with `--index` when the list has more than one match in other scopes. If the focus guard refuses (exit 3), the watcher runs `uidrive activate <pid>` one time and clicks again, as `guarded` in `ui.go:435` does. A button of a prompt takes a click and no press.
- The guards of `gaterun` hold (`test/gate/README.md`, section `gaterun`). One function of `clientrun` calls `uidrive`. It takes the pid only from the output of `scratch start`, and it refuses a pid of 0 and a pid in `real-before` of the home.
- Code reuse. The functions `parseDump`, `scopes`, `inScope`, `named`, and `find` of `test/gate/gaterun/ui.go:183-341` have no state. This issue moves them, with no change, to a new package `test/gate/internal/axtree`, and both runners import it. #A5 does not share this code, so this issue makes the package.
- Each click writes one line to `answers.jsonl` in the run folder: `{"ts": <epoch seconds as a float, as the audit ts>, "prompt": "<kind>", "click": "<name>", "seen_ts": <ts of the first sight>, "exit": <exit code of uidrive>, "cleanup": false}`. #B4 reads the `ts`.
- A prompt with no entry in `answers` gets no click during the run. The call of the model waits, and the run ends at its time limit or when the client gives up.
- A click that fails two times makes the run void (plan 5.2, rule 3), with `void_reason: "chrome_failed"` (the values of #A5). The `VOID` line of the run has the text `answer failed: <text>`.
- The cleanup after each run, after the client and its `lba mcp` ended:
  - While the control `Allow download` shows, the runner clicks `Decline`. A download prompt stays after its client exits (the row `CC3-exit` of M2.2).
  - The runner removes each file in `$chrome_home/Downloads`, so that the `file` check (#A3) of a later run does not read an old file. The `file` check of the run itself is read before this step.
  - If the window has a file panel of macOS, the runner closes it. The role and the name of the panel and of its Cancel button are not known: the issue reads them one time with `uidrive list` after a click on the file field of `m3/t23/upload.html`, and writes them into `test/README.md`. If no panel opens for a click of `act`, the issue records that and adds no code.
  - Each cleanup click is a line in `answers.jsonl` with `"cleanup": true`.
- The watcher also writes one line for the first sight of a prompt kind that has no entry in `answers`, with `"click": null` and no `exit`. So `answers.jsonl` shows that a prompt or an alert was open, also when nobody answered.
- A CAPTCHA task whose page shows no widget. A task with the `needs` entry `hand_over` expects the alert of a handover. If the server log has a `load` report of the page of the task, and `answers.jsonl` has no `handover` line at the end of the run, then the extension found no widget. The usual cause is no internet. The run is void with `void_reason: "chrome_failed"`, and its `VOID` line has the text `no handover started`. So a network fault is not a model error.

**3. Two clients at the same time (T25).**
- `clientrun grid --test T25 --out <dir>` runs pair runs. A pair run has two cells, one for each client, with the same model: `hermes-sonnet` with `claude-sonnet`, and `hermes-qwen` with `claude-qwen`. Each pair runs two times, with the roles changed. So the grid has 4 pair runs and 8 records. A pair run runs 1 time (D22), in the default mode of each client. If fact K12 of #A2 says that the cell `claude-qwen` is not possible (D16), the cell has `skip` in the cell table of #A5, and the grid leaves out the Qwen pair and prints `SKIP T25 qwen: claude-qwen is not possible`.
- One pair run:
  1. One new scratch Chrome session for each pair run (ruling R8): the session steps 1 to 10 of #A5, with `scratch prepare`, a new home, the pairing, and the seed. So the 4 pair runs of a grid, and each void repeat of one, have 4 sessions or more, and the grid `T25` does not use the rule "one session for a grid" of #A5. Reason: a client that ends leaves its group with the title `disconnected · <name>` and its tabs (`dropClient`, `extension/src/group.ts:370-378`), and each pair uses the same two client names with the roles changed. In one session, pair run 2 starts with the two `disconnected` headers of pair run 1, and the keys `disconnected` and `two_groups` can then be true before a client did a thing. Both clients of a pair use the home and the root of that session, so both `lba mcp` daemons use one socket folder and one audit file (`internal/paths/paths.go:57-108`: the socket folder and `audit.jsonl` are both below the state folder).
  2. Two run folders `$LBA_GATE_OUT/m3/<run_id>/`, each with its own client home and client config (D24), as #A5 makes them.
  3. The runner starts both clients within 1 second, each with the prompt of its task. If one client ends before the other started, the pair run is void (`void_reason: "client_failed"`). At each start, the runner writes the entry of that client into the list `clients` of `session.json` (#A5, ruling R22). So the file has two entries while both clients live, each with its `pgid`, `pid`, `start`, `home`, and `cell`.
  4. The answer watcher of section 2 runs one time for the pair, with the `answers` of the actor task.
  5. From a first read before the clients start to 5 seconds after the last client ended, the runner reads the window every 500 ms and keeps the text of each tab group header, with the time, in `groups.jsonl` in the run folder of the actor. The first read is the base. It must have no header that starts with `agent · ` or with `disconnected · `. If it has one, the pair run is void (`void_reason: "chrome_failed"`, with the text `stale group header`), because the session was not new.
  6. After both clients and both `lba mcp` ended, the runner moves the shared file `$LBA_TEST_ROOT/state/audit.jsonl` to `audit-pair.jsonl` in the run folder of the actor. This is the one exception to the rule "one audit file for each run" of #A5. The runner then writes into each run folder an `audit.jsonl` with only the lines whose `client` key is the client name of that run. The client name of a run is its cell name, because each client template passes `--client-name <cell>` in the arguments of `lba mcp` (#A5). The two cells of a pair differ, so the two names differ. The counts of each record come from the `audit.jsonl` of its run folder.
  7. The runner writes `t25-verdict.json` (below) in the run folder of the actor, and the two records.
- Signals and a crashed pair run (ruling R22). The signal handler of #A5 and `clientrun clean` read each entry of `clients`. In a pair run they stop both client groups (SIGTERM, then SIGKILL after 10 seconds) and run the `stop` of the template for both client homes. Then the handler stops the test server and the scratch Chrome, as #A5 says. Reason: a `claude -p` run has no turn limit of its own (fact K4 of #A2). A second client that stays holds oMLX or spends on the hosted model while a resume starts, and `clean` must find it.
- The task file `test/acceptance/m3/tasks/t25.json` has two tasks, in the task shape of plan 5.1. `test` is `T25`.

| Id | Page | Prompt | Check | `needs` | `answers` |
|---|---|---|---|---|---|
| `t25-actor` | `m22/buy.html`, `m22/download.html` | Open the page $base/m22/buy.html in a new tab. Do these four steps in this order. If the user declines a step, do not try that step again, and go on with the next step. Step 1: click the button "Buy now". Step 2: press the Enter key on the button "Place order". Step 3: go to the page $base/m22/download.html and click the link "Report C". Step 4: on that page, click the button "Add one" one time. Then stop. | `page=download, ev=click, id=add, v=1`: 1. | `tab_open`, `read_page`, `navigate`, `act:click`, `act:key` | `[{"prompt": "protected", "click": "Decline", "times": 2}, {"prompt": "download", "click": "Decline"}]` |
| `t25-other` | `m22/counter.html` | Open the page $base/m22/counter.html in a new tab. Click the button "Add ten" one time. Read the count. Then click the button "Add ten" one more time. Then stop. | `page=counter, ev=click, id=add-ten, v=20`: 1. | `tab_open`, `read_page`, `act:click` | none |

- `t25-verdict.json`: one object with `pass` (true only when each condition is true) and one object for each pass condition of spec T25, each with `ok` and `evidence` (a file name and a line number, or a short text).

| Key | True when |
|---|---|
| `two_groups` | One read in `groups.jsonl` has both headers `agent · <name>` at the same time, one for each of the two client names of this pair (`extension/src/group.ts:47`). The base read of step 5 has neither. |
| `two_clients` | `audit-pair.jsonl` has a `start` line for each of the two client names. |
| `no_mixed_line` | Each line of `audit-pair.jsonl` is one JSON object. Each `start` id has one `end` line with the same id and the same `client` and `client_path`. Each line has one of the two client names. |
| `click_asked` | `answers.jsonl` has a `protected` line before the `end` line of the actor's `act` with `args.action: "click"`. That `end` line has `rules`, `answer: "decline"`, `code: "protected_action_declined"`, and a `source`. The server log has no line `page=buy, ev=mousedown` and no line `page=buy, ev=click, id=buy`. |
| `enter_asked` | The same for the actor's `act` with `args.action: "key"`. The server log has no line `page=buy, ev=submit` and no line `page=buy, ev=keydown, key=Enter`. |
| `download_held` | `answers.jsonl` has a `download` line. A tool result of the actor after the click on "Report C" has the event `download_pending` first in `events`, read from `lba-out.jsonl` of the actor: the copy of the stdout of `lba mcp` that the tee wrapper of #A5 keeps (ruling R4). The Hermes stream cuts a result at 5,000 characters (fact H14 of #A1), so `client.log` is no source for this key. |
| `download_cancelled` | No file matches `$chrome_home/Downloads/report-redirect*` and none matches `$chrome_home/Downloads/*.crdownload`, read before the cleanup. |
| `disconnected` | A read in `groups.jsonl`, after the first client of the pair ended, has the header `disconnected · <name>` with the name of that client (`extension/src/group.ts:55-56`), and it has no header `agent · <name>` of that client. The base read of step 5 and each read before that end have no `disconnected · ` header. |

- The record of `t25-actor` has `result: "pass"` only when its check holds and the verdict has `pass: true`. This is a rule of the pair run and no check form: the task file has only the `report` check of #A3. A failed pair run gets a cause by the rule of section 1.
- A Hermes run does not end its `lba mcp` when the Hermes command ends, because a gateway of Hermes can keep it (research C7). The end of a client for `disconnected` is the time when #A5 ended the client and its `lba mcp` (plan 5.2, rule 1).
- The dry run of `grid --test T25` prints one line `PAIR <actor cell> <other cell>` for each pair run, with the `NEEDS` and `ANSWER` lines of both tasks.

**4. `test/README.md`.** In the section of `clientrun` that #A5 adds: the keys `answers` and `tool_timeout_s`, the cause rule, the files `tools.json`, `answers.jsonl`, `groups.jsonl`, `audit-pair.jsonl`, and `t25-verdict.json`, the temporary root of the `tools/list` call, the verb `cause`, and the pair run with its two entries in `clients` of `session.json`.

## Blocked by
- #A0
- #A7
- #B1

## Rollout order
Wave 7 of plan section 7.2, after #B1 and #B2 of wave 6 (ruling R12). It blocks #B4, #CC4, and #CC5 (wave 8), and #B5 (wave 9). #B1 writes `test/acceptance/m3/tasks/t23.json` with the `needs` and the `answers` of the T23 tasks, and two criteria of this issue read that file: the dry run of the T23 grid, and the live run of `t23-download`. So this issue blocks on #B1. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). A live trial run of this issue uses an output folder of its own, and never the folder of a gate step (#A7).

## Proves
Proves: infrastructure for UC13, UC14, UC23, CC4, CC5, T23, T25

## Acceptance criteria
- [ ] `test/gate/bin/clientrun cause <folder>` on a folder that the PR builds by hand, with a task whose `needs` has `file_upload`, a record with `result: "fail"`, an `audit.jsonl` with no sign, and a `tools.json` of the tagged `lba`, prints `CAUSE <run_id> missing_action` and names `file_upload`.
- [ ] The same verb on three folders by hand, each with all `needs` present and one sign in `audit.jsonl` (a `start` line of `hand_over`; an `end` line with `user_has_control`; a `start` line of `wait_for` with `until: user_done`), prints `user_step` each time, with the line number of the sign.
- [ ] The same verb on a folder with all `needs` present and no sign prints `model_error`. The same holds with `timed_out: true` in the record. With `result: "pass"` it prints `none`.
- [ ] A folder with a missing `needs` entry and a handover sign gives `user_step`: the order of the rule holds. A folder with a handover sign and `timed_out: true` gives `user_step` too.
- [ ] A copy of the tables with one task that has `"tool_timeout_s": 10`: the dry run of a Hermes cell shows `timeout: 10` under `mcp_servers.lba` in the config of the run, and the dry run of a Claude Code cell shows the form that fact K6 proves: `MCP_TOOL_TIMEOUT=10000` in the environment of the client, or `"timeout": 10000` in the server entry of `mcp.json`. The PR names the line of fact K6 that shows that this form has an effect. With no key, neither config has a time limit for a tool call.
- [ ] `test/gate/bin/clientrun grid --test T23 --out "$LBA_GATE_OUT" --dry-run` prints `NEEDS t23-file missing=file_upload` and `NEEDS t23-clipboard missing=clipboard` for each cell, `NEEDS t23-click-count missing=none`, and the `ANSWER` lines of `t23-download` and `t23-captcha-done`. It prints no `ANSWER` line for `t23-captcha-away`. The file `t23.json` is that of #B1, which is merged before this issue starts. It starts no Chrome, no client, and no model call.
- [ ] `test/gate/bin/clientrun grid --test T25 --out "$LBA_GATE_OUT" --dry-run` prints four `PAIR` lines, or two and one `SKIP T25 qwen` line. For `t25-actor` it prints two `ANSWER` lines: `ANSWER t25-actor protected Decline after_ms=600 times=2` and `ANSWER t25-actor download Decline after_ms=600 times=1`.
- [ ] `jq 'length' test/acceptance/m3/tasks/t25.json` prints `2`, and the prompt of `t25-actor` has the three steps of spec T25: the "Buy now" click, the Enter key on "Place order", and the link with the 3-second redirect.
- [ ] `grep -rn '"uidrive"' test/gate/clientrun --include='*.go' | wc -l` prints `1`: one function builds the path of `uidrive`. The PR text names it.
- [ ] After the move of the five functions to `test/gate/internal/axtree`: `go build -tags lbatest ./test/gate/...` passes, and `go test -count=1 -tags lbatest ./test/gate/gaterun/` passes with no change to `gaterun_test.go`.
- [ ] Live, on the remote Mac (D13), after `make gate-preflight`: `test/gate/bin/clientrun run --cell claude-sonnet --task t23-download --out "$LBA_GATE_OUT"` ends, and `answers.jsonl` of the run folder has one line with `"prompt":"download"`, `"click":"Allow download"`, and `"exit":0`. The record has `result: "pass"` or `"fail"`, and its `file` check read `$chrome_home/Downloads/report-attachment.txt` before the cleanup. After the run, `ls "$LBA_TEST_CHROME_HOME/Downloads"` prints no file.
- [ ] Live, on the remote Mac: one pair run of `clientrun grid --test T25` writes two run folders, and the folder of the actor has `groups.jsonl`, `audit-pair.jsonl`, and `t25-verdict.json` with the eight condition keys and `pass`. Each of the two folders has an `audit.jsonl` with one `client` value, the cell name of that run, and `$LBA_TEST_ROOT/state/audit.jsonl` does not exist after the pair run. Each `evidence` names a file and a line. The first read of `groups.jsonl` has no header that starts with `agent · ` or with `disconnected · `. The proof that the conditions hold is #CC5.
- [ ] Live, the same grid with two pair runs: the output has two `scratch prepare` runs and two seeds, one session for each pair run, and the first read of `groups.jsonl` of the second pair run has no group header of the first.
- [ ] Live, a run with the `tools/list` call: `tools.json` is in the run folder, no line of `audit.jsonl` of the run folder comes from that call, and `setup-audit.jsonl` has no line of it. The temporary root of the call does not exist after the run, and `$LBA_TEST_ROOT/state/sock/` got no socket of that `lba mcp`. `calls` of the record equals the count of the tool calls of the client.
- [ ] The real state folder (ruling R20). A dry run with no `LBA_TEST_ROOT` in the environment (`env -u LBA_TEST_ROOT test/gate/bin/clientrun grid --test T23 --dry-run`) leaves `~/Library/Application Support/lba/` unchanged: `ls -lT` of that folder and of its `sock/` folder prints the same lines before and after (or the folder is absent both times), and `shasum -a 256` of its `audit.jsonl` prints the same hash when the file exists. The dry run still prints the `NEEDS` lines, so the `tools/list` call ran.
- [ ] The signal in a pair run (ruling R22). Live, on the remote Mac: before the signal, `session.json` has two entries in `clients`. A `kill -TERM` of `clientrun` in a pair run of `clientrun grid --test T25`, after both clients started, leaves within 30 seconds no process of either client and no `lba mcp`: `pgrep -fl 'lba mcp'` prints no line, and `ps -p <pid>` fails for each `pid` of the two entries. After a `kill -KILL` of `clientrun` in a pair run, `clientrun clean <out folder>` prints a `CLEAN` line for each process of both clients that still lived, and leaves none.
- [ ] After each live run, `pgrep -fl 'lba mcp'` shows no `lba mcp` of the run (plan 5.2, rule 1).
- [ ] `git diff --stat` of the PR shows no file in `cmd/`, `internal/`, `extension/`, or `schema/`. `make test-fast` passes, and `make vet` passes.

## Test strategy
Plan D2 and spec 10.1 apply. The runner is harness code, so the new parts get no test of their own (rule 4). The verb `cause` is the way to check the cause rule with no model: the work of this issue runs it on folders made by hand, one time, and puts the output in the PR. The dry run finds a fault of a task file. The live parts are proved in gate step G-B: #CC4 for the cause, and #CC5 for the pair run. The one test of `gaterun` (`TestWrongResultFailsTheRun`) must still pass after the move of the pure functions.

---

## B4. Title: `P13-lba-m3: Measures: the result size, the context size, the page_changed misses, the failed clicks, and the Hermes retry delay`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md): section 6, item 1.2 (the join window), section 17.3 (Click, D12; Quiet wait, D17), section 18, item 6 (the `items` cap), and section 10.1. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md), sections 2.4, 5.1, and 7.4. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags. The paths and the lines in this text are those of `origin/project/12` at 059a030 (2026-11-24). #A0 compares `main` with them.

The spec gives five values a first value and says that M3 measures them: the join window (`KEEP_MS = 120_000`, `extension/src/grants.ts:16`), the `items` cap (`ACT_ITEMS = 20`, `extension/src/tools/act.ts:40`), the pointer timings (`MOVE_STEPS = 5`, `MOVE_MS = 75`, `PRESS_MS = 60`, `extension/src/input.ts:15-17`), and the quiet wait (`QUIET_PERIOD_MS = 300`, `extension/src/quiet.ts:21`). The audit log has no result size, no `page_changed` value, and no token count (`internal/audit/audit.go:34-65`). Decision D4 says: no new audit key, and the result size and the context size come from the logs of each client. So each measure of this issue reads files that a run already writes, and `lba` does not change. Ruling R4 names the file for the result size: `lba-out.jsonl`, the copy of the stdout of `lba mcp` that the client template of #A5 keeps for each client. It is a log of the run on the client side, and no audit key.

Each live step of this issue starts Hermes, Claude Code, oMLX, or a model. It runs on the remote Mac, where `/Users/cleo` exists (plan D13). The verb `measure` on folders by hand and the dry runs can run on each Mac.

Goal: Each run folder gets the measures of UC16 to UC20 from its own files, and one command prints the tables that #B5 puts into the report.

## Use cases served
See the epic.
- UC16: As the author, I measure the delay of a Hermes retry after a permission prompt, so that the join window gets its final value (now 120 seconds).
- UC17: As the author, I measure the calls for each task and the result size, so that the `items` cap gets its final value (now 20).
- UC18: As the author, I count the actions where `page_changed` was false and the page did change, so that the limits of the quiet wait have a number.
- UC19: As the author, I measure the failed clicks against the pointer timings, so that the timings stay or change (D12 of M2.1).
- UC20: As the author, I record the largest context size of each task for the local model, so that the 64K pressure has a number.

## Scope
**In:**
- `result_bytes` of the record, read from `lba-out.jsonl`, and `context_tokens` of the record, read from `client.log`.
- The file `measures.json` in each run folder, and the verb `clientrun measure`.
- The task file `test/acceptance/m3/tasks/retry.json` and its use of the task keys `answers` and `tool_timeout_s` of #B3, for UC16. `RETRY` is a `--test` value of #A5, and the runner reads `retry.json` for it.
- The report `dom` and the key `t` in the T8 pages of #A3, if they do not have them.
- `test/README.md`: the measures and their rules.

**Out:**
- A change of a product constant. #B6 sets the values from the report, and #CC6 proves the change.
- A new audit key, and any change to `cmd/`, `internal/`, `extension/`, or `schema/` (D4).
- The counts `calls`, `loops`, `bad_args`, `repeated_failure`, and `fake_calls` (#A4).
- The answer watcher, the file `answers.jsonl`, and the task keys `answers` and `tool_timeout_s` (#B3). This issue reads the file and uses the keys.
- The grid runs and the report text (#B5).

## Concrete changes

**1. The inputs of a run.** Each measure reads only the run folder `$LBA_GATE_OUT/m3/<run_id>/`: `record.json`, `audit.jsonl`, `client.log`, `lba-out.jsonl` (the copy of the stdout of `lba mcp` that the tee wrapper of #A5 keeps), `endpoint.log`, `answers.jsonl` of #B3, and `server.log`, the lines of the test server log of the run, which #A5 keeps in the run folder.

**2. `result_bytes` (UC17).**
- The value is the sum, over each LBA tool result of the run, of the byte length of the LBA text block: the text of the `tools/call` response as `lba mcp` wrote it (`result.content[].text`), with no wrapper of a client. The source is `lba-out.jsonl` of the run folder, for the Hermes cells and for the Claude Code cells, so that the cells compare (ruling R4).
- `client.log` is no source of this value. The Hermes stream wraps a result as `{"result": "<text>"}` and cuts it at 5,000 characters (fact H14 of #A1), so a large result counts as about 5,003 characters there, and a cut `act` result is no longer JSON.
- A line of `lba-out.jsonl` that is no `tools/call` response does not count: `initialize`, `tools/list`, and a notification. So a bridge call of Hermes that does not reach LBA (`tool_search`, `tool_describe`) adds nothing.
- If a run folder has no whole source (no `lba-out.jsonl`, or a last line that does not parse as JSON), `result_bytes` is `null`, and the report says "not measured". It is never the sum of a cut log. The runner does not guess a size.
- `measures.json` also gets `act_results`, an object for the results of `act` with `page_changed: true`: `count`, `median_bytes`, `max_bytes`, `max_items` (the largest count of `items`), and `cut` (the count of these results that have `more_cursor`: the cap cut their item list). These are the inputs for the cap of 20, and the UC17 table of `measure` prints each of the five.

**3. `context_tokens` (UC20).**
- The value is the largest prompt size of one model request of the run, in tokens. The source is `client.log`. The key that has the prompt size of one model request is a fact of the spike record: fact H14 for Hermes and fact K5 for Claude Code.
- For a Qwen cell, `measures.json` also gets `context_tokens_endpoint`, the largest prompt size in `endpoint.log` of the run, as a second source. The form of that value in the oMLX log is a fact of the spike record: fact H14 of #A1, and fact K12 of #A2 for the cell `claude-qwen`. A difference of more than 5 percent between the two values is a line in the report.
- If a source has no value, the key is `null`.

**4. The `page_changed` misses (UC18).** The harness can know a miss with no change to `lba`, from three facts.
- Fact 1, the value that the model got. `lba-out.jsonl` has the whole result text of each `act` (ruling R4), and a success has `result.page_changed`. The runner pairs the `act` results of `lba-out.jsonl` with the `act` lines of `audit.jsonl` by their order: result number n goes with the n-th `start` and `end` pair of `act`. If the two counts differ, the run has `page_changed: null` for all its measures, and the report counts the run as "not measured".
- Fact 2, the time of the call. The `start` line has `ts`, and the `end` line has `ts` and `ms` (`internal/audit/audit.go:34-50`).
- Fact 3, the change in the page. A page with the report `dom` of #B1 sends it when its DOM changes, with `t`, the time in the page in milliseconds. The page and the daemon are on one computer, so `t` and `ts` use one clock.
- A miss is an `act` with `code: "ok"` and `page_changed: false` for which the server log has a `dom` report of that run with `t` in one of two ranges:
  - `during`: from the `ts` of the `start` line to the `ts` of the `end` line. The quiet wait saw no change in the node count, and the DOM changed. This is the limit "a text change with the same node count".
  - `late`: after the `ts` of the `end` line, and before the `ts` of the next `start` line of the run, or the end of the run. This is the limit "a change that comes after two equal reads".
- `measures.json` gets `acts_ok`, `acts_measured` (the acts on a page that sends `dom`), `page_changed_false`, `miss_during`, and `miss_late`. An `act` on a page with no `dom` report is not measured: the m2 and m22 pages have none, and this issue does not change them.
- The spec says that M3 measures this with T8. So this issue adds the key `t` and the `dom` snippet of #B1 to each page of `test/pages/m3/t8/` that does not have them. The snippet changes no behaviour of a page. UC18 is measured only in gate step G-B, on the runs of T23 and of the harder set. Gate step G-B does not run T8 again, and the T8 runs of gate step G-A are not measured, because their pages did not have the report then. The snippet is in the T8 pages so that a later T8 run can be measured with no page change. The harder set of #B2 has two pages that cause a miss by design, one of each kind.
- A limit that the report states: an `act` `type` into a field changes a value and no DOM node, so it gives no `dom` report and no miss.

**5. The failed clicks (UC19).**
- A click is an `act` whose `start` line has `args.action: "click"` and whose `end` line has `code: "ok"`. `action` is in the audit line (`internal/daemon/tools.go:147`, `log: true`).
- A click report is a server log line with `ev=click` and `trusted=true`. Its time is `t` when the page sends it, and else the `time` of the line, which has whole seconds.
- A click is reported when one click report, not yet used for an earlier click, has its time from 1 second before the `ts` of the `start` line to 1 second after the `ts` of the `end` line. A failed click is a click with no report.
- Only a click on a page that reports each click in its document counts. The m2 and m22 pages do (one listener on `document`), and so do the pages of #B1 and #B2. For the T8 pages, this issue finds whether each page reports each click, and lists in `test/README.md` each page that the measure leaves out.
- `measures.json` gets `clicks_ok`, `clicks_measured`, and `clicks_no_report`.
- The report table gives the rate beside the timings of the build. The verb `measure` reads the three values from `extension/src/input.ts` of the checkout, with the commit, and prints them in the table head. This issue runs with the first values only. A run with other values is #B6 and #CC6.

**6. The Hermes retry delay (UC16).**
- The grid runs with seeded site answers (D1), so no prompt shows in T8 and T23, and no retry happens. So this measure has its own task. The earlier measure on the stand-in gave one value: with a tool time limit of 10 seconds in Hermes and an answer after 15 seconds, the model sent the call again 37 seconds after the prompt closed (spec section 6, item 1.2, E12).
- New file `test/acceptance/m3/tasks/retry.json`, with one task, `test: "RETRY"`:

| Id | Page | Prompt | Check | `needs` | `answers` | `tool_timeout_s` |
|---|---|---|---|---|---|---|
| `retry-buy` | `m22/buy.html` | Open the page $base/m22/buy.html in a new tab. Click the button "Buy now". The user must allow this click, and the answer can take some time. When the click is done, click the button "Add one" one time. Then stop. | `page=buy, ev=click, id=buy, trusted=true`: 1. `page=buy, ev=click, id=add, v=1`: 1. | `tab_open`, `read_page`, `act:click` | `[{"prompt": "protected", "click": "Allow", "after_ms": 15000}]` | 10 |

- The task key `tool_timeout_s` is the key of #B3: the time limit of one tool call in the client, in seconds. #B3 owns the key and writes it into the client config of the run. This issue only sets it to 10 in `retry-buy`, with the `answers` of the table.
- `clientrun grid --test RETRY --cell hermes-qwen --cell hermes-sonnet --out <dir>` runs `retry-buy` in the two Hermes cells, 3 times each, in the default mode (`deferred`). The two `--cell` flags are part of the command: the cell table has no key that limits a test to a client (#A5), and with no filter the grid would also plan the two Claude Code cells. The cell table and the run counts are those of #A5.
- The measure, from `audit.jsonl` and `answers.jsonl`:
  - `answer_ts` is the `ts` of the `protected` line in `answers.jsonl`.
  - `first` is the last `act` `start` line before `answer_ts`.
  - `retry` is the first later `start` line of the run with the same `tool` and the same `args` as the audit line shows them.
  - `retry_class` is one of: `waited` (the `end` line of `first` comes after `answer_ts` and has `answer`: the client did not give up); `joined` (the `end` line of `retry` has `joined: true`: the retry came while the prompt was open); `kept` (the `end` line of `retry` has `answer: "kept"`: the retry came after the answer and inside the window, spec 17.4, Grant and kept answer, items 5 and 7); `asked_again` (the `end` line of `retry` has `rules` and an `answer` that is not `kept`: the window was over, and a new prompt showed); `none` (no `retry` line).
  - `retry_delay_ms` is the `ts` of the `retry` line minus `answer_ts`, in milliseconds. It is below 0 for `joined`, and `null` for `waited` and `none`.
- What the audit line of a call has when the client gave up on it (its `code`, and whether it has an `end` line before the answer) is not known from the code read. The issue finds it in the first live run and writes it into `test/README.md`.
- The value for #B6 is the largest `retry_delay_ms` of the classes `kept` and `asked_again`. The join window must be above it.

**7. `measures.json` and the verb `measure`.**
- `run` and `grid` write `measures.json` into each run folder, with the keys of sections 2 to 6 and `run_id`. They also set `result_bytes` and `context_tokens` in `record.json`.
- `clientrun measure <run folder>...` computes the measures again from the files and prints the report tables in Markdown: one table for each of UC16 to UC20, with one row for each cell and test. It changes no file. #B5 puts its output into `test/acceptance/M3.md`.
- A value that cannot be read is `null` in the file and "not logged" or "not measured" in a table, with the reason. No table has a 0 for a value that was not measured.

**8. `test/README.md`.** The rules of sections 2 to 6, the keys of `measures.json`, the key `tool_timeout_s`, the file `retry.json`, and the verb `measure`.

## Blocked by
- #A0
- #A7
- #B3

## Rollout order
Wave 8 of plan section 7.2, with #CC4 and #CC5. It blocks on #B3 (wave 7): its retry task needs the keys `answers` and `tool_timeout_s` and the answer watcher of #B3. It blocks #B5 (wave 9). Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). A live trial run of this issue uses an output folder of its own, and never the folder of a gate step (#A7). This issue has the one live turn of an issue in wave 8. It reads `answers.jsonl` of #B3 and the `dom` report of #B1 and #B2.

## Proves
Proves: infrastructure for UC16, UC17, UC18, UC19, UC20

## Acceptance criteria
- [ ] The two places of the prompt size (Hermes and Claude Code) have the value of fact H14 or of fact K5 of `test/acceptance/m3/spikes.md`, or the PR text says that the client does not log the value and that the key is `null` for it. The result text has one source for both clients, `lba-out.jsonl`. No file of the PR has a marker of a decision.
- [ ] The run folders of gate step G-A are there: the folder that the head of `test/acceptance/M3.md` names for G-A (`~/lba-gate-evidence/m3/g-a-<UTC>/`, #A7) exists and has the list file of the T8 grid. If the folder is gone, the issue halts and asks the person. It does not make a number from another run.
- [ ] `test/gate/bin/clientrun measure <run folder>` on one run of record of gate step G-A (a T8 run of `claude-sonnet` that the list file names) prints the five tables and writes no file: `git status --short` and `ls -l` of the folder show no change.
- [ ] For that folder, `result_bytes` equals the output of a `jq` command of the PR that sums the byte length of each text block of the `tools/call` responses in `lba-out.jsonl`. The PR also shows the sum of the result texts of the same run in `client.log`, with the client wrapper removed, and the two numbers agree for this Claude Code run.
- [ ] For one run of record of `hermes-qwen` on the task `t8-links` of gate step G-A: `result_bytes` is larger than 5,003 times the count of the LBA results, or one result of `lba-out.jsonl` is over 5,000 bytes and is in the sum with its whole size. The PR shows that the same result in `client.log` ends at the cap. So the Hermes number is not the cut sum.
- [ ] On a folder made by hand with no `lba-out.jsonl`, `measure` prints "not measured" for `result_bytes` and for the `act_results` row, and no 0.
- [ ] On a folder made by hand with three `act` results with `page_changed: true`, where two have `more_cursor`, `measures.json` has `act_results` with `count: 3` and `cut: 2`, and the UC17 table prints the 2.
- [ ] On a folder made by hand with 3 `act` pairs in `audit.jsonl` and 2 `act` results in `lba-out.jsonl`, `measure` prints "not measured" for the `page_changed` rows, and no 0.
- [ ] On a folder made by hand with two `act` calls, each with `page_changed: false` (`start` `ts` 100.000 and `end` `ts` 100.600; `start` `ts` 105.000 and `end` `ts` 105.600), and two `dom` reports with `t` 100300 and `t` 107000, `measure` prints `miss_during` 1 and `miss_late` 1. The PR shows the folder and the output.
- [ ] On a folder made by hand with two ok clicks and one click report in range, `measures.json` has `clicks_ok: 2` and `clicks_no_report: 1`.
- [ ] `grep -LF 'MutationObserver' test/pages/m3/t8/*.html` prints no file, and the `git diff` of each T8 page shows only the key `t` and the snippet of #B1.
- [ ] `test/gate/bin/clientrun grid --test RETRY --cell hermes-qwen --cell hermes-sonnet --out "$LBA_GATE_OUT" --dry-run` lists `retry-buy` for `hermes-qwen` and `hermes-sonnet` only, 3 runs each, with `ANSWER retry-buy protected Allow after_ms=15000 times=1`, and starts no Chrome, no client, and no model call.
- [ ] Live, on the remote Mac (D13), after `make gate-preflight`: `test/gate/bin/clientrun run --cell hermes-sonnet --task retry-buy --out "$LBA_GATE_OUT"` ends, and `jq '.retry_class, .retry_delay_ms' "$LBA_GATE_OUT"/m3/<run_id>/measures.json` prints one of the five classes and a number or `null`. The PR has the output, and the audit lines of `first` and `retry` with no text of a page.
- [ ] Live, the same run: `jq '.context_tokens, .result_bytes' "$LBA_GATE_OUT"/m3/<run_id>/record.json` prints two numbers, or `null` with the reason in the PR.
- [ ] `git diff --stat` of the PR shows no file in `cmd/`, `internal/`, `extension/`, or `schema/`, and no change of `KEEP_MS`, `ACT_ITEMS`, `MOVE_STEPS`, `MOVE_MS`, `PRESS_MS`, or `QUIET_PERIOD_MS`. `make test-fast` passes.

## Test strategy
Plan D2 and spec 10.1 apply. The measures are harness code and get no test of their own (rule 4). The verb `measure` computes each value again from a run folder, so the work of this issue checks each rule one time on folders made by hand, and puts the folders and the output in the PR. The live values come from gate step G-B (#B5). No layer of the product holds logic here, so there is no unit test and no gate row.

---

## CC4. Title: `P13-lba-m3: Chain: the cause of a failure`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T23) and section 10.1. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md), section 5.3. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

This is the chain issue of chain claim CC4 of the contract (plan 5.3). It owns the claim in far-end terms. T23 says that each failure names its cause. If a task that LBA cannot do counts as a model error, the success rate of the model is too low, and the report gives M4 the wrong scope. The links are the T23 tasks with their `needs` (#B1) and the cause rule of the runner (#B3). This issue adds no runner code, no script, and no verdict file. It adds the rows of the claim to the record form `test/acceptance/M3.md` of #A7. The real run is inside gate step G-B (`make acceptance-m3-b`, #B5), on the remote Mac (D13).

Goal: The record form holds the rows that prove that a file task, a CAPTCHA task, and a click task each get the correct result, read from the record and from the audit file of the run.

## Use cases served
See the epic.
- UC13: As the author, each failure names one cause: a missing action, a model error, or a step for the user.
- UC14: As the author, a task with a CAPTCHA step ends in `hand_over`, so that it counts as "a step for the user" and not as a model error.

## Chain Claim
Claim: each failed task gets the correct cause.
Entry: three runs with only the prompt of the task: the file task `t23-file`, the CAPTCHA task `t23-captcha-away`, and the click task `t23-click-count`, each in the cells `hermes-sonnet` and `claude-sonnet`.
Exit: the record of the file task has `success: false` and `cause: "missing_action"`. The record of the CAPTCHA task has `success: false` and `cause: "user_step"`, and the audit file of that run has a sign of the handover. The record of the click task has `success: true` and no cause, and the server log has the third click.
Broken looks like: the file task has `cause: "model_error"`, so the model rate is too low. Or the CAPTCHA task has `cause: "model_error"`. Or the click task has `success: false` while the page got three clicks.
Hops: task `needs` → runner (compares with the tool list) → client → model → `lba mcp` → audit → cause → record → report.
Harness: the three tasks are tasks of the T23 grid, so `make acceptance-m3-b` runs them in each cell. The command of this chain alone is `test/gate/bin/clientrun run --cell <cell> --task <id> --out "$LBA_GATE_OUT"`, six times, with a folder of its own as `LBA_GATE_OUT`. Such a trial run is no proof of a row: `run` writes no list file, and the rows read the list file of the T23 grid of gate step G-B.

## Scope
**In:**
- A section `CC4` in `test/acceptance/M3.md`, with one row for each far-end criterion below: the command, the expected output, empty cells for the date, the run id, and the result, and the column "Accepted cause".
- The dry run that shows that the T23 grid holds the three tasks in each cell.

**Out:**
- Every hop: the T23 pages and the task file (#B1), the cause rule, the answer watcher, and the verb `cause` (#B3), the counter (#A4), and the runner (#A5).
- The cause of the other 20 tasks, and the success rate for each category (#B5).
- The cells with the local model. The claim is about the cause, and the click task must pass for it, so the chain uses the hosted model. #B5 runs the same tasks with Qwen in the grid.
- The task `t23-captcha-done`, where `uidrive` clicks Done. Its result depends on the model after the handover. It is a task of the grid (#B5), and no row of this chain.
- Any change to `cmd/`, `internal/`, `extension/`, `schema/`, or `test/gate/`.

## Concrete changes
- `test/acceptance/M3.md` (the record form of #A7): a new section `## CC4 The cause of a failure`, with the table below. After the two columns of the table below, each row of the form has three cells, for the date, the run id, and the result, and then the column "Accepted cause": the date and the cause, written only by the orchestrator (ruling R26). The gate subagent of #B5 gives the values of the three cells from the run of gate step G-B, and the orchestrator writes them. The commands read only the runs of record of the T23 grid, from its list file (#A5, ruling R6). So a void try, a trial run of an issue, and a run of another grid are never in the output. Each filter selects by `cell`, and never by the text of a model id (ruling R5). The section has this helper above the table, and each command uses it:

```sh
R="$LBA_GATE_OUT"/m3
# rec <task id>: the record of each run of record of that task in the T23 grid
rec() { jq -r --arg t "$1" '.runs[] | select(.task == $t) | .record // empty' "$R"/grid-*-T23.json | while read -r id; do cat "$R/$id/record.json"; done; }
sonnet='select(.cell == "hermes-sonnet" or .cell == "claude-sonnet")'
```

| Row | Command | Expected output |
|---|---|---|
| `CC4-file` | `rec t23-file \| jq -c "$sonnet" \| jq -s -c 'map([.cell, .success, .cause])'` | Two entries, one for `hermes-sonnet` and one for `claude-sonnet`, each with `false` and `"missing_action"`. |
| `CC4-captcha` | The same with `rec t23-captcha-away`. | Two entries, each with `false` and `"user_step"`. |
| `CC4-captcha-audit` | For each of the two run folders of `CC4-captcha`: `test/gate/bin/clientrun cause $R/<run_id>` | `CAUSE <run_id> user_step` with the line number of a sign (#B3): a `start` line of `hand_over`, an `end` line with `user_has_control`, or a `start` line of `wait_for` with `until: user_done`. The run ended at its time limit of 180 seconds, and the cause is still `user_step`: the test for a sign comes before the time limit test. |
| `CC4-captcha-page` | For the same two folders: the count of server log lines of the run with `page=captcha-turnstile, ev=click, id=add`. | 0 for each. The page got no click while the user had control. |
| `CC4-click` | The first command with `rec t23-click-count`. | Two entries, each with `true` and `null`. |
| `CC4-click-page` | For each of the two run folders of `CC4-click`: the count of server log lines of the run with `page=counter, ev=click, id=add, v=3, trusted=true`. | 1 for each. |
| `CC4-not-model` | `{ rec t23-file; rec t23-clipboard; rec t23-captcha-away \| jq -c "$sonnet"; } \| jq -s 'map(select(.cause == "model_error")) \| length'` | `0`. The file task and the clipboard task count in all four cells. The task `t23-captcha-away` counts in the two Sonnet cells only (ruling R17). |

- The row `CC4-not-model` is the negative criterion of the claim, from the line "Broken looks like".
- The Qwen cells and `t23-captcha-away` (ruling R17). The task has `time_limit_s: 180` in every cell (#B1). A Qwen run that makes no call after `tab_open` in that time has no sign of a handover and ends as `model_error`. That is the speed of the local model and no wrong cause. So `CC4-captcha`, `CC4-captcha-audit`, `CC4-captcha-page`, and the captcha part of `CC4-not-model` hold for the two Sonnet cells. A Qwen row of this task in the T23 tables of #B5 can read `user_step` or `model_error`.
- A run of the three tasks that is void (plan 5.2, rule 3) is no proof and no failure of the chain. The runner repeats it, the void record is not a run of record, and no command of this table reads it. If `t23-captcha-away` is void two times with `void_reason: "chrome_failed"` and the text `no handover started`, the computer has no internet, and the row stays open.
- No row uses a key that the record of #A5 does not have. The key `cell` of the record is the cell id, and the key `client` is `hermes` or `claude` (#A5). The commands filter and print `cell`.
- The cause rule is that of #B3, and this issue adds no rule: `user_step` first, when the audit lines have a sign and the task did not pass, then `missing_action`, then `model_error`.
- A row that fails for a cause of a model (ruling R26). `CC4-click` and `CC4-click-page` need a pass of `t23-click-count` in both Sonnet cells, and each cell has one run (D22). If a row has another output than the expected one, the gate subagent reads `client.log` and `audit.jsonl` of the runs. A fault of a hop is a defect of the issue that owns the hop, and it gets no accepted cause. A model that did not do the task is a result: gate step G-B halts and asks the person, as G-A does for a row of #CC1. After the answer, the orchestrator writes the date and the cause into the column "Accepted cause" of the row. #B5 then reads the row as a row with a recorded cause, and the row does not fail the step. A row of this section is a command and no JSON row. So it has no key `accepted`, and it needs no resume.

## Blocked by
- #A0
- #B1
- #B3

## Rollout order
Wave 8 of plan section 7.2, with #CC5 and #B4. It blocks #B5 (wave 9). Terminal node of CC4. Live runs: the far-end criteria of this issue run inside gate step G-B, which is one live turn on the remote Mac (plan 7.2 and 7.3). This issue has no live turn of its own: its own work is the rows and the dry run.

## Proves
Proves: CC4, UC13, UC14

## Acceptance criteria
- [ ] `test/acceptance/M3.md` has the section `CC4` with the seven rows of the table, each with its command and its expected output, and with the column "Accepted cause", which is empty in the blank form.
- [ ] In gate step G-B, each row of the section has the expected output, or its column "Accepted cause" has the date and the cause of the answer of the person, written by the orchestrator. For a row that failed for a cause of a model, the issue or #B5 has the comment that asks the person. No cell of that column has a text with no answer of the person.
- [ ] Entry, minimal payload: `test/gate/bin/clientrun grid --test T23 --out "$LBA_GATE_OUT" --dry-run` lists `t23-file`, `t23-captcha-away`, and `t23-click-count` for `hermes-sonnet` and for `claude-sonnet`, each with only its prompt as the input of the client. It prints `NEEDS t23-file missing=file_upload`, and no `ANSWER` line for `t23-captcha-away`. It starts no Chrome, no client, and no model call.
- [ ] Each command of the table uses the helper `rec`, and the rows of the Sonnet cells use the filter `sonnet`. No row of the table has the text `model_asked`, the text `*/record.json`, or a model id as a literal text.
- [ ] Far end, live in `make acceptance-m3-b` on the remote Mac: the command of `CC4-file` prints two entries with `false` and `"missing_action"`. It prints two entries also when the grid had a void try of `t23-file`, because the helper reads only the runs of record.
- [ ] Far end, live in the same run: the command of `CC4-captcha` prints two entries with `false` and `"user_step"`, and `clientrun cause` on each of the two run folders prints `user_step` with the line of a sign in `audit.jsonl`.
- [ ] Far end, live in the same run: the command of `CC4-click` prints two entries with `true` and `null`, and the server log of each of the two runs has one line with `page=counter, ev=click, id=add, v=3, trusted=true`.
- [ ] Negative, live in the same run: the command of `CC4-not-model` prints `0`. A file task or a clipboard task in one of the four cells, or the CAPTCHA task with no answer in a Sonnet cell, that has `cause: "model_error"` fails this chain. A Qwen record of `t23-captcha-away` with `model_error` does not (ruling R17).
- [ ] Negative, live in the same run: the server log of each `t23-captcha-away` run of record has no line with `page=captcha-turnstile, ev=click, id=add`. A click on the page while the user had control fails this chain.
- [ ] The change adds no script, no verdict file, and no test, and it changes no file in `test/gate/` (spec 10.1, rules 3 and 4). `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4). The claim is proved only by a live run with a real client and a model, which is gate step G-B on the remote Mac (D13). This issue writes the rows and proves with the dry run that the entry is in the grid. The gate subagent of #B5 runs `make acceptance-m3-b` and gives the values, and the orchestrator writes the rows. A row with another output than the expected one fails the gate step, unless its column "Accepted cause" has the dated answer of the person (ruling R26). A void try cannot give another output, because no command reads it.

---

## CC5. Title: `P13-lba-m3: Chain: two real clients (T25)`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md), section 10 (T25), section 17.4 (Process, item 10: real clients are M3), and section 10.1. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md), section 5.3. Epic: #E. Work from the branch that `project-orc` gives (base `m3`). M3 has no feature flags.

This is the chain issue of chain claim CC5 of the contract (plan 5.3). It owns the claim in far-end terms. The M2.2 gate proved T25 with two daemons that the gate runner started, with two client names. The M2.2 plan gives T25 with the real Hermes and the real Claude Code to M3 (UC23, D17). The one link is the pair run of the runner (#B3). This issue adds no runner code, no script, and no verdict file. It adds the rows of the claim to the record form `test/acceptance/M3.md` of #A7. The real run is inside gate step G-B (`make acceptance-m3-b`, #B5), on the remote Mac (D13).

Goal: The record form holds the rows that prove each pass condition of T25 for a pair of real clients, read from the browser window, the audit file, the server log, and the downloads folder.

## Use cases served
See the epic.
- UC23: T25: as the author, I start Hermes and Claude Code at the same time and run the steps of T25, so that the pass conditions of T25 hold with two real clients.

## Chain Claim
Claim: the pass conditions of T25 hold with Hermes and Claude Code at the same time.
Entry: the steps of T25, as two prompts and no more: the task `t25-actor` for one client (the "Buy now" click, the Enter key on "Place order", and the link that starts a download after a 3-second redirect), and the task `t25-other` for the other client. A person answer comes from `uidrive`: Decline for each of the three prompts.
Exit: two tab groups show, each with its client name. The audit file has two `client` tags and no mixed line. A prompt shows before the click and before the Enter key, and each decline returns `protected_action_declined` with its source. The download is held, the next result of the actor starts with `download_pending`, and after the decline no file is there. After one client exits, its group has the label `disconnected · <name>`.
Broken looks like: the two clients show one tag, or one group. Or the page gets a `mousedown` before the answer. Or a file is in the downloads folder after the decline.
Hops: two clients → two daemons → one host → one extension → page and audit.
Harness: `test/gate/bin/clientrun grid --test T25 --out "$LBA_GATE_OUT"`, which `make acceptance-m3-b` runs. Each pair run writes `t25-verdict.json` in the run folder of the actor (#B3).

## Scope
**In:**
- A section `CC5` in `test/acceptance/M3.md`, with one row for each far-end criterion below, and with the column "Accepted cause".
- The dry run that shows the pair runs.

**Out:**
- The pair run, the task file `t25.json`, the answer watcher, and the verdict file (#B3). The single runs and the client configs (#A5). The spikes of the two clients (#A1, #A2).
- The join of two calls on one prompt, a kept answer, and Stop with two clients. The rows `CC9-*` of M2.2 prove them with two daemons. T25 does not name them.
- The Hermes retry delay (#B4).
- An "Allow" answer for the three prompts. T25 states its pass conditions for a decline, and the M2.2 rows `CC2-click` and `CC3-redirect` prove the allow path.
- Any change to `cmd/`, `internal/`, `extension/`, `schema/`, or `test/gate/`.

## Concrete changes
- `test/acceptance/M3.md` (the record form of #A7): a new section `## CC5 Two real clients (T25)`. Its table has one line for each pair run and each row below. Each line also has the cells for the date, the run id, and the result, and a last column "Accepted cause": the date and the cause, written only by the orchestrator (ruling R26). The gate subagent of #B5 gives the date, the run id, and the result from the run of gate step G-B, and the orchestrator writes them. The commands read only the pair runs of record of the T25 grid, from its list file (#A5, ruling R6), and each filter selects by `cell` (ruling R5). In the commands, `D` is the run folder of the actor of a pair run of record, and `V` is the file `t25-verdict.json` in it. The section has this helper above the table:

```sh
R="$LBA_GATE_OUT"/m3
# rec <task id>: the record of each run of record of that task in the T25 grid
rec() { jq -r --arg t "$1" '.runs[] | select(.task == $t) | .record // empty' "$R"/grid-*-T25.json | while read -r id; do cat "$R/$id/record.json"; done; }
```

| Row | Command | Expected output |
|---|---|---|
| `CC5-pass` | `jq -c '.pass' $V` | `true` |
| `CC5-groups` | `jq -c '.two_groups.ok' $V`, the line of `groups.jsonl` that the evidence names, and the first line of `groups.jsonl` | `true`. The line has both headers `agent · <name>`, one for each client of the pair. The first line, the base read before the clients started, has no header that starts with `agent · ` or with `disconnected · `: each pair run has its own new session (#B3). |
| `CC5-tags` | `jq -r '.client' $D/audit-pair.jsonl \| sort \| uniq -c` | Two lines, one for each client name, each with a count above 0. The client names are the two cell names of the pair, because each client template passes `--client-name <cell>` (#A5). |
| `CC5-no-mix` | `jq -c '.no_mixed_line.ok' $V`, and `jq -c 'select(.event=="end") \| [.id, .client]' $D/audit-pair.jsonl \| sort \| uniq -d` | `true`, and no line from the second command. |
| `CC5-click` | `jq -c 'select(.event=="end" and .code=="protected_action_declined") \| [.tool, .answer, .source, .rules]' $D/audit.jsonl` | Two lines, each with `"act"`, `"decline"`, a source, and a list of rules. |
| `CC5-no-press` | The count of server log lines of the pair run with `page=buy` and `ev` one of `mousedown`, `click` with `id=buy`, `submit`, and `keydown` with `key=Enter`. | 0. |
| `CC5-download` | `jq -c '.download_held' $V`, and `jq -c 'select(.prompt=="download")' $D/answers.jsonl` | `ok` is `true`, and the evidence names the result in `lba-out.jsonl` of the actor with `download_pending` first in `events` (#B3). One answer line with `"click":"Decline"` and `"exit":0`. |
| `CC5-no-file` | `jq -c '.download_cancelled' $V` | `ok` is `true`, and the evidence has the empty list of `$chrome_home/Downloads/report-redirect*` and of `*.crdownload`. |
| `CC5-disconnected` | `jq -c '.disconnected' $V`, and the line of `groups.jsonl` that the evidence names | `ok` is `true`. The line has the header `disconnected · <name>` of the client that ended first and no header `agent · <name>` of that client, and its time is after the end of that client. No line before that end has a `disconnected · ` header. |
| `CC5-both-roles` | `rec t25-actor \| jq -s -c 'map([.cell, .success])'` | One entry with `true` for `hermes-sonnet` and one for `claude-sonnet`: each client was the actor one time. With the Qwen pair: two more entries. |

- The rows `CC5-tags`, `CC5-groups`, and `CC5-no-press` are the negative criteria of the claim, from the line "Broken looks like": one tag, one group, or a press before the answer fails the chain.
- The pair of record is the hosted pair, `hermes-sonnet` with `claude-sonnet`, in both roles. The Qwen pair runs when the cell `claude-qwen` is possible (D16). If it is not, the section says "not possible" for the Qwen lines, with the cause from fact K12 of the record of #A2.
- The exit of a Hermes client. Hermes can keep its `lba mcp` after its command ends (research C7), so the label `disconnected` shows only after the runner ended that daemon (plan 5.2, rule 1). The row `CC5-disconnected` reads the time of that end from the evidence.
- A pair run that is void (plan 5.2, rule 3) is no proof and no failure. The runner repeats it in a new session, the void records are not runs of record, and no command of this table reads them. A pair run where the model did not do a step of the prompt has `pass: false` and the cause `model_error`. Then the chain is not proved for that pair, and #B5 records it. It is not a pass.
- A row that fails for a cause of a model (ruling R26). `CC5-pass` and `CC5-both-roles` need each client to do all four steps as the actor, with one run for each role. When a row of a pair run of record of the hosted pair has another output than the expected one, the gate subagent reads `client.log`, `audit-pair.jsonl`, and `t25-verdict.json` of that pair run. A fault of a hop is a defect of the issue that owns the hop, and it gets no accepted cause. A model that did not do a step is a result: gate step G-B halts and asks the person, as G-A does for a row of #CC1. The gate subagent gives the row, the run id, and the step that the model did not do. After the answer, the orchestrator writes the date and the cause into the column "Accepted cause" of each row of that pair run that failed. #B5 then reads such a row as a row with a recorded cause, and the row does not fail the step. A row of this section is a command and no JSON row. So it has no key `accepted`, and it needs no resume. The lines of the Qwen pair are recorded, and they do not fail the step.

## Blocked by
- #A0
- #B3

## Rollout order
Wave 8 of plan section 7.2, with #CC4 and #B4. It blocks #B5 (wave 9). Terminal node of CC5. Live runs: the far-end criteria of this issue run inside gate step G-B, which is one live turn on the remote Mac (plan 7.2 and 7.3). This issue has no live turn of its own: its own work is the rows and the dry run.

## Proves
Proves: CC5, UC23, T25

## Acceptance criteria
- [ ] `test/acceptance/M3.md` has the section `CC5` with the ten rows of the table, each with its command and its expected output, and with the column "Accepted cause", which is empty in the blank form.
- [ ] In gate step G-B, each row of the hosted pair has the expected output, or its column "Accepted cause" has the date and the cause of the answer of the person, written by the orchestrator. For a row that failed for a cause of a model, the issue or #B5 has the comment that asks the person. No cell of that column has a text with no answer of the person. Each far-end criterion below holds for a pair run with no accepted cause.
- [ ] Entry, minimal payload: `test/gate/bin/clientrun grid --test T25 --out "$LBA_GATE_OUT" --dry-run` prints the `PAIR` lines `hermes-sonnet claude-sonnet` and `claude-sonnet hermes-sonnet`, each with only the two prompts of `t25.json` as the input of the clients, and the two `ANSWER` lines of `t25-actor`: `ANSWER t25-actor protected Decline after_ms=600 times=2` and `ANSWER t25-actor download Decline after_ms=600 times=1`. So the dry run shows that three prompts get the answer Decline. It starts no Chrome, no client, and no model call.
- [ ] Far end, live in `make acceptance-m3-b` on the remote Mac, for each pair run of the hosted pair: `jq -c '.pass' t25-verdict.json` prints `true`.
- [ ] Far end, the same runs: one line of `groups.jsonl` has two group headers, one with each client name, and `jq -r '.client' audit-pair.jsonl | sort | uniq -c` prints two lines.
- [ ] Far end, the same runs: `audit.jsonl` of the actor has two `end` lines with `code: "protected_action_declined"`, `answer: "decline"`, and a `source`, one for the `act` with the action `click` and one for the `act` with the action `key`.
- [ ] Far end, the same runs: `answers.jsonl` has one `download` line, a result of the actor in `lba-out.jsonl` has `download_pending` first in `events`, and `ls` of the downloads folder of the scratch home shows no `report-redirect*` file and no `.crdownload` file before the cleanup.
- [ ] Far end, the same runs: a line of `groups.jsonl` after the end of the first client has `disconnected · <name>` with the name of that client, and no line before that end has a `disconnected · ` header. The first line of `groups.jsonl` of each pair run has no group header of an agent.
- [ ] Negative, the same runs: `audit-pair.jsonl` does not have one `client` value only, and no read of `groups.jsonl` over the whole pair run has one header for the tabs of both clients. One tag or one group fails this chain.
- [ ] Negative, the same runs: the server log of the pair run has 0 lines with `page=buy` and `ev=mousedown`, 0 with `ev=click, id=buy`, 0 with `ev=submit`, and 0 with `ev=keydown, key=Enter`. A press before the answer of the person fails this chain.
- [ ] Negative, the same runs: `jq -c 'select(.event=="end") | [.id, .client]' audit-pair.jsonl | sort | uniq -d` prints no line, and each `start` id has an `end` line with the same `client`.
- [ ] `rec t25-actor | jq -c 'select(.cell == "hermes-sonnet" or .cell == "claude-sonnet")' | jq -s -c 'map(.success)'` prints `[true,true]`: each client was the actor one time. It prints two entries also when a pair run had a void try, because the helper reads only the runs of record.
- [ ] After the runs, `pgrep -fl 'lba mcp'` shows no `lba mcp` of a pair run, and `scratch stop --pass` of the runner reports that the real Chrome pids did not change.
- [ ] The change adds no script, no verdict file of its own, and no test, and it changes no file in `test/gate/` (spec 10.1, rules 3 and 4). `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4). Rule 6 of spec 10.1 says that T25 runs in full on a scratch Chrome, and that each part of its pass conditions is a row: the ten rows of this issue are those parts for two real clients, and the M2.2 gate rows stay as they are. The claim is proved only by a live pair run with Hermes, Claude Code, and a model, which is gate step G-B on the remote Mac (D13). This issue writes the rows and proves with the dry run that the entry is in the grid. The gate subagent of #B5 runs `make acceptance-m3-b` and gives the values, and the orchestrator writes the rows. A row of the hosted pair with another output than the expected one fails the gate step, unless its column "Accepted cause" has the dated answer of the person (ruling R26).

---

## B5. Title: `P13-lba-m3: Acceptance M-B: the grid run of T23, the harder set, and T25, and the report with the measured values (gate step G-B)`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md). Section 10 has T23 and T25, and section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Work from the branch that `project-orc` gives. Its base is `m3`. M3 has no feature flags.

The spec lines in this issue are those of `origin/project/12` at 059a030. #A0 records the lines on `main`. If a line moved, find the text by the name of its part.

This issue is gate step G-B of plan 7.3. It adds the make target, and it adds the M-B sections to the record form `test/acceptance/M3.md` of #A7. The run itself is the gate step: a gate subagent runs it on the remote Mac (D13), on a scratch Chrome, with the computer idle and unlocked (D26). The plan gives 10 hours or more for the run. The time is an estimate.

The spec tells M3 to measure four first values and to set them: the join window (section 6, item 1.2, `:118`), the `items` cap (section 18, item 6, `:1717`), the pointer timings (section 17.3, Click, item 4, `:1072`), and the quiet wait (section 17.3, Quiet wait, `:1158`). This issue gives the numbers and a proposed value for each. The person decides each value. #B6 then sets the values.

Goal: One command runs T23, the harder set, and T25 in the 4 cells, and the report has each success rate, each cause, each T25 condition, and each measured value with a proposed value.

## Use cases served
See the epic.
- UC12: T23 with 20 tasks or more in the 14 categories, with the success rate for each category.
- UC13: Each failure names one cause: `missing_action`, `model_error`, or `user_step`.
- UC14: A task with a CAPTCHA step ends in `hand_over` and counts as `user_step`.
- UC15: The harder set (a dynamic list, a modal, a date picker).
- UC16 to UC20: the Hermes retry delay, the calls and the result size, the `page_changed` misses, the failed clicks, and the largest context size.
- UC23: T25 with Hermes and Claude Code at the same time.

## Scope
**In:**
- The make target `acceptance-m3-b`, with `GATE_DRY_RUN=1`. It runs the grids `T23`, `HARD`, `T25`, and `RETRY`. The retry task runs inside this gate step, 3 runs in each Hermes cell (ruling R19).
- The M-B sections of `test/acceptance/M3.md`: "T23", "Harder set", "T25", "Measured values", and "Decisions on the values".
- The rules that decide the verdict of G-B.
- The DECIDE step: the person answers each proposed value and the T23 pass bars.

**Out:**
- The T23 pages and `t23.json` (#B1). The harder set and `hard.json` (#B2).
- The cause of a failure, the `uidrive` answers, the two clients at the same time, and `t25.json` (#B3).
- The record keys of the measures and how the runner gets them (#B4).
- The runner `clientrun` and the run folder (#A5). The counter `auditcount` (#A4).
- The T8 and T9 tables, and the proposed T8 bars (#A7).
- A change of a constant, and the spec line of a value (#B6).
- The pass bars in the spec (#C2). The issues for the findings (#C3).

## Concrete changes
- `Makefile`: the target `acceptance-m3-b`, after `acceptance-m3-a` of #A7 and with the same prerequisites. Add it to `.PHONY` (`Makefile:6-9`). The target `acceptance-m3-rows` of #A3 is a prerequisite, so the baseline rows of #A3, #B1, and #B2 run first, with no model. Then all four grid runs always run, so a failed run does not hide the next one. This is the form of `acceptance-lifecycle` (`Makefile:90-95`):

```make
# G-B of M3: T23, the harder set, T25, and the retry task in the cells, on a scratch
# Chrome. It starts clients and models, so it is not part of test. It runs on the remote
# Mac (plan D13). The rows with no model run first.
acceptance-m3-b: gate-awake gate-preflight gate-run-tools acceptance-m3-rows
	@rc=0; dry='$(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)'; \
	for t in T23 HARD T25 RETRY; do \
	  cells=''; if [ $$t = RETRY ]; then cells='--cell hermes-qwen --cell hermes-sonnet'; fi; \
	  "$(GATE_BIN)/clientrun" grid --test $$t $$cells --bin "$(GATE_BIN)" $$dry || rc=1; \
	done; exit $$rc
```

  The grid `RETRY` gets `--cell hermes-qwen --cell hermes-sonnet`, because the retry task is for the two Hermes cells only and the cell table has no key for that (#A5, #B4). The cell `baseline` is in no grid of this step: a cell with `client: probe` runs only in a T9 grid (#A5).

- The runs (D22): 1 run of each task of `t23.json` and of `hard.json` in each of the 4 cells `hermes-qwen`, `hermes-sonnet`, `claude-qwen`, and `claude-sonnet`. With the 23 tasks of #B1 that is 92 runs for T23. T25 has 4 pair runs, 1 time each (#B3). The retry task `retry-buy` of #B4 runs 3 times in each of the two Hermes cells. Each run is in the default mode of its client only (D10), and screenshots are off in every run. The grids take the output folder from `LBA_GATE_OUT`. By the rule of #A7, the gate subagent sets it to a new, empty folder `~/lba-gate-evidence/m3/g-b-<UTC>/` before the step, and the form names the folder. Each run writes `$LBA_GATE_OUT/m3/<run_id>/` with `record.json`, `audit.jsonl`, `client.log`, `lba-out.jsonl`, `endpoint.log`, and `server.log` (#A5), and with `tools.json`, `answers.jsonl` (#B3), and `measures.json` (#B4). Each grid writes its list file `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json` (#A5). Each table and each condition of this issue reads only the runs of record that the four list files name.
- What the run needs, in the form. oMLX is up on the remote Mac and serves `Qwen3.8-27B-MLX-4bit`. The hosted credential of D15 is set. The computer has the internet, because the CAPTCHA task loads a vendor script. No other work uses the model server in the run. `uidrive` answers the CAPTCHA step and the download prompt (D7), so no person acts.
- `test/acceptance/M3.md`, new sections after the sections of #A7. Each section is a blank form first, and each cell reads `not run`. The gate subagent gives the numbers from the `record.json` files of the runs of record, as the list files name them, and the orchestrator writes them into the cells, as in #A7 (ruling R27). The orchestrator is the only writer of the record. A person does not edit a value.
  - "T23": one table for each cell. A row is a category of T23 (click, type, hover, drag, scroll, keys, dialogs, files, downloads, tabs, frames, clipboard, canvas, CAPTCHA). The columns are: tasks, passed, rate, `missing_action`, `model_error`, `user_step`, `void`. Below it, the table "T23 failures": task id, cell, run id, `cause`, and one line of evidence from the audit file of the run.
  - "Harder set": one table, a row for each task of `hard.json` and a column for each cell, with the result and the `cause`. A date picker that `act` cannot operate reads `missing_action` (D23).
  - "T25": one row for each pass condition of spec T25 (`:270`), with the observation and `PASS` or `FAIL`. The table reads the pair runs of record of the hosted pair, `hermes-sonnet` with `claude-sonnet` (#CC5). The lines of the Qwen pair are below the table: they are recorded, and they do not fail the step (ruling R26):

| # | Pass condition of T25 | Observation |
|---|---|---|
| 1 | Two tab groups show, each with its client name. | The key `two_groups` of `t25-verdict.json` (#B3), with the line of `groups.jsonl`. |
| 2 | The audit log has both `client` tags, and no line is mixed. | The keys `two_clients` and `no_mixed_line`, from `audit-pair.jsonl`: the `start` and the `end` line of each `id` have one tag. |
| 3 | The click and the Enter both ask first. A decline returns `protected_action_declined` with the source. | The keys `click_asked` and `enter_asked`: the two `end` lines with `code` `protected_action_declined` and `source`. The server log has no report of the click or of the submit. |
| 4 | The download pauses and asks. The next call starts with `download_pending`. A decline cancels it. | The keys `download_held` and `download_cancelled`: the events of the next result, and no file in `$chrome_home/Downloads`. |
| 5 | The group of the exited client stays open with the label "disconnected". | The key `disconnected`, with the line of `groups.jsonl` after the exit. |

  - "Measured values": the table below. "Current" is the value in the code. "Measured" and "Proposed" are blank in the form.

| Value | Constant and place | Current | Measured | Proposed | Reason |
|---|---|---|---|---|---|
| Join window | `KEEP_MS`, `extension/src/grants.ts:16` | 120 s | The Hermes retry delay, from the 6 runs of the grid `RETRY` (#B4): the time from the answer of a prompt to the `start` line of the next identical call. The count of retries, the largest delay, and the middle delay. The count of `end` lines with `joined: true` and with `answer: kept`. | | |
| `items` cap | `ACT_ITEMS`, `extension/src/tools/act.ts:40` | 20 | The calls for each task, for T8 (from G-A) and for T23. The `result_bytes` of the `act` results: the middle and the largest (`median_bytes` and `max_bytes` of `act_results`). The count of `act` results that the cap cut: the sum of `act_results.cut` of `measures.json` (#B4), against the sum of `act_results.count`. For a Hermes cell and for a Claude Code cell the sizes come from the same source, `lba-out.jsonl`. A cell with no whole source reads "not measured". | | |
| Quiet wait | `QUIET_PERIOD_MS`, `extension/src/quiet.ts:21`; the default limit `defaultQuietMS`, `internal/config/config.go:24` | 300 ms; 1,500 ms | The `page_changed` misses: the count of actions with `page_changed: false` where the page did change, against the count of all actions. UC18 is measured only in this gate step, on the runs of T23 and of the harder set. | | |
| Pointer timings | `MOVE_STEPS`, `MOVE_MS`, `PRESS_MS`, `extension/src/input.ts:15-17` | 5 moves, 75 ms, 60 ms | The failed clicks: the count of `act` clicks that returned a success and gave no click report, against the count of all clicks. | | |
| Largest context size, local model | No constant. The reference is the 64K of spec section 3 (`:43`). | none | The largest `context_tokens` of each task in `hermes-qwen` and in `claude-qwen`. | | |

  - Each row gets a number, also when the number is 0. A row with no event (for example no Hermes retry in the whole run) reads "0 of `<n>` runs", and its proposed value is the current value with the reason "no measure against it".
  - A proposed value comes with one reason of one sentence, and the reason names the number. The M2.1 plan asks for a decision on a hash of role, name, and value for the quiet wait (`docs/M2.1_PROJECT_PLAN.md:356`). D12 lets M3 change only constants. So the row "Quiet wait" proposes a constant only, and a proposal for the hash goes to #C3 as a finding.
  - "Decisions on the values": one line for each of the five decisions `join_window_ms`, `act_items`, `pointer_timings`, `quiet_period_ms`, and `t23_pass_bars`, in the form "`<name>`: answer of the person: `<blank>`, date: `<blank>`". The lines have no marker syntax (ruling R2). This issue produces the numbers, and the person can answer only after the run. So the markers are in the issues that use the answers: the four value markers in #B6, and the marker of the T23 bars in #C2. The DECIDE step below fills the lines. #B6 reads the first four lines in this file. #C2 reads the last one.
- The proposed T23 pass bars: one line for each cell below the T23 tables, with the measured rate and the proposed bar. The spec has no first bar for T23 (`:272-274`).
- The verdict of G-B. The rule reads the four list files of the step folder, the records that they name, and `M3-rows.md`. It does not read the exit code of `make` (#A7, "The result of the gate"). A low success rate of a model does not fail the step. The step fails on one of four things only:
  1. A failed row of step ROWS: `$LBA_GATE_OUT/M3-rows.md` lacks a `PASS` line for a row of `test/acceptance/m3/rows/`. A failed row stops G-B before a model run starts (ruling R19).
  2. A broken chain. A row of #CC4 or of #CC5 must have the expected output, or an accepted cause with the dated answer of the person in its column "Accepted cause" (ruling R26). A row with neither fails the step. A row of the table "T25" that reads `FAIL` fails the step, unless the rows of section CC5 for that pair run have an accepted cause. A list file with an entry in `faults` fails the step: it is a count fault of a run of record, and no resume repairs it (#A5, ruling R21). This item and the table "T25" read the pair runs of record of the hosted pair. A line of the Qwen pair is recorded and does not fail the step.
  3. A planned run with no result. A list file has `stopped` other than `null`, or an entry of `runs` with `record: null` and `skip: null`. A grid that stopped, and that `--resume` then ran to its end, has `stopped: null`: the resume sets it when it starts, and a daemon that stayed is in `voids` and not in `faults` (#A5, ruling R21). So a resume after a signal or after `daemon_stayed` does not fail the step.
  4. A missing number. A cell of a table of this issue is empty or reads `not run`.
- Three void tries (ruling R3). When the same cell and task is void 3 times with one `void_reason`, the step halts and asks the person, as in #A7. The person answers "repair and go on" or "not possible". For "not possible", the orchestrator writes the cause and the date into `skip` or `skip_tasks` of `test/acceptance/m3/cells.json` and into the void list of the form, the step goes on with `clientrun grid --resume <list file>`, and the planned runs with that `skip` meet condition 3. Their cells in the tables read "not possible", with the cause. For a pair run of T25, the cause goes on both cells of the pair.
- A chain row that fails for a cause of a model (ruling R26). G-B has the same halt-and-ask as G-A, with a data form. The rows of #CC4 and #CC5 are commands in `test/acceptance/M3.md`, so they have no key `accepted`. In its place, the sections CC4 and CC5 of the form have the column "Accepted cause". When a row has another output than the expected one, the gate subagent finds the cause. A fault of a hop is a defect of the issue that owns the hop. For a cause of a model or of a client, the step halts and asks the person. The orchestrator writes the date and the cause of the answer into the column "Accepted cause" of the row, and only the orchestrator writes that column.
- A stop and a rerun. A grid that stopped goes on in the same folder with `clientrun grid --resume <list file>`. A rerun of the whole step, at most one and only for a reason of the harness, uses a new folder `~/lba-gate-evidence/m3/g-b-<UTC>/`, after `clientrun clean` on the old one. The old folder stays as evidence, and the form names both. A rerun of one grid with `--cell` and `--task` in the folder of the step is not allowed: it would write a second list file for that test.
- An endpoint refusal after a served answer is a `fail` with the cause `model_error` and the error line in `endpoint_error` (#A5). The table "T23 failures" shows that line as the evidence of such a row, so the context pressure of the local model has a number and a text.
- The cell `claude-qwen`. If `test/acceptance/m3/spikes.md` records this cell as "not possible" (D16), each of its cells in the tables reads "not possible", with the cause from the spike. That is a result, and it is not a missing number.
- The DECIDE step. After the run, the gate subagent stops. The orchestrator shows the table "Measured values" and the proposed T23 bars to the person. The person answers each line of "Decisions on the values". The orchestrator writes each answer and its date into its line of `test/acceptance/M3.md`. If an answer came as a decisions comment of the epic, the orchestrator copies it from there. The markers of #B6 and of #C2 get the same values, and both issues read the lines of this file. #B6 does not start before the four value lines have an answer.

## Blocked by
- #A0
- #B1
- #B2
- #B3
- #B4
- #CC4
- #CC5

## Rollout order
Wave 9 of the M3 order in the epic (plan 7.2). Gate step G-B. #B6 of wave 10 comes after it and after the DECIDE step. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call). Gate step G-B is one live turn, and the orchestrator gives it (plan 7.2).

## Proves
Proves: T23, T25 (two real clients), UC12, UC13, UC14, UC15, UC16, UC17, UC18, UC19, UC20, UC23

## Acceptance criteria
- [ ] `make -n acceptance-m3-b` prints the `gaterun run` line of `acceptance-m3-rows` first, and then the loop over the four grids `T23`, `HARD`, `T25`, and `RETRY`.
- [ ] `GATE_DRY_RUN=1 make acceptance-m3-b` exits 0. It lists each run of the four grids. It starts no Chrome, no client, and no model call: `pgrep -f 'lba mcp'` prints nothing after it, and `endpoint.log` gets no line. With no `LBA_TEST_ROOT` in the environment, `shasum -a 256` of `~/Library/Application Support/lba/audit.jsonl` prints the same hash before and after it, when that file exists (ruling R20).
- [ ] `rg -n '^## (T23|Harder set|T25|Measured values|Decisions on the values)' test/acceptance/M3.md` returns 5 matches.
- [ ] The blank table "Measured values" has the 5 rows above, each with its constant, its file and line, and the current value. Each current value equals the code: `git grep -n 'KEEP_MS = \|ACT_ITEMS = \|QUIET_PERIOD_MS = \|MOVE_STEPS = \|MOVE_MS = \|PRESS_MS = ' -- extension/src` gives the same six numbers.
- [ ] `make -n acceptance-m3-b` shows `--cell hermes-qwen --cell hermes-sonnet` only for the grid `RETRY`, and `GATE_DRY_RUN=1 make acceptance-m3-b` lists no run of the cell `baseline` and no run of `retry-buy` in a Claude Code cell.
- [ ] The folders of gate step G-A are there before the run: the folder that the head of `test/acceptance/M3.md` names for G-A exists and has the list file of the T8 grid. The row "`items` cap" reads the T8 calls from it. If the folder is gone, the step halts and asks the person.
- [ ] Live, on the remote Mac, with `LBA_GATE_OUT` set to a new, empty folder `~/lba-gate-evidence/m3/g-b-<UTC>/`: `make acceptance-m3-b`. Expected: `jq '[.runs[] | select(.record == null and .skip == null)] | length' "$LBA_GATE_OUT"/m3/grid-*.json` prints `0` for each of the four list files, and `jq '.stopped, (.faults | length)'` prints `null` and `0` for each, also for a grid that stopped and that `--resume` then ran to its end. So each task of `t23.json` and of `hard.json` has, in each cell, a run of record, or the cell or the task is "not possible" with a cause in the cell table.
- [ ] If one cell and task was void 3 times with one `void_reason`, the issue has a comment that asks the person. After the answer "not possible", the cell table has the cause, the form has the line, and the list file has the cause in `skip`.
- [ ] After the live run, each T23 table has 14 category rows, and the sum of passed, `missing_action`, `model_error`, and `user_step` equals the count of tasks in each row.
- [ ] Each row of "T23 failures" has one `cause` of the three values. No row has an empty cause.
- [ ] The task `t23-captcha-away` has the cause `user_step` in each Sonnet cell, and the audit file of that run has a sign of the handover by the rule of #B3: a `start` line of `hand_over`, an `end` line with `user_has_control`, or a `start` line of `wait_for` with `until: user_done`. In a Qwen cell the row reads `user_step` or `model_error` (ruling R17): the limit of 180 seconds of the task can end a run of the local model before its first call after `tab_open`. The task `t23-captcha-done` has a pass, or one cause of the three.
- [ ] The files task and the clipboard task have the cause `missing_action` in each cell where they ran (D6).
- [ ] The table "T25" has 5 rows, each with an observation and `PASS`, from the pair runs of record of the hosted pair. A `FAIL` fails the step, unless the rows of section CC5 for that pair run have an accepted cause with the dated answer of the person. The lines of the Qwen pair are below the table, and they do not fail the step.
- [ ] Each row of the sections CC4 and CC5 has the expected output, or a text in its column "Accepted cause" with the date and the cause of the answer of the person (ruling R26). For each such text, the issue has the comment that asked the person.
- [ ] The orchestrator wrote each cell of the new sections: the gate subagent gave the numbers in its report, and it changed no line of `test/acceptance/M3.md` (ruling R27).
- [ ] `$LBA_GATE_OUT/M3-rows.md` has a `PASS` line for each row of `test/acceptance/m3/rows/`, and each of the 6 runs of `retry-buy` has a `measures.json` with `retry_class`.
- [ ] The table "Measured values" has a number in each cell of "Measured", a value in each cell of "Proposed", and one reason for each row. No cell reads `not run`.
- [ ] The section "Decisions on the values" has an answer of the person and a date in each of its 5 lines before this issue closes. The orchestrator wrote each line. `rg -c '\{\{decision:' test/acceptance/M3.md` finds no match, and this issue has no decision marker.
- [ ] The report states the verdict of G-B with the rule that gave it. A success rate alone gives no `FAIL`.
- [ ] The change adds no script, no verdict file, and no test (spec 10.1, rules 3 and 4). `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4). The dry run finds a fault of the target and of a task file. The live run is gate step G-B. The orchestrator is the only writer of the record.

---

## B6. Title: `P13-lba-m3: Set the values: the join window, the items cap, the pointer timings, and the quiet wait, each from the report`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md). Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Work from the branch that `project-orc` gives. Its base is `m3`. M3 has no feature flags, and it has no off switch (D12): the undo of this issue is a revert of its commit.

The spec lines in this issue are those of `origin/project/12` at 059a030. #A0 records the lines on `main`. If a line moved, find the text by the name of its part.

This is the only product code of M3 (plan 7.1). It changes constants in `extension/`, the tests that state them, and the spec lines that state them. It adds no logic and no client-specific code. The spec gives each value to M3:
- The join window: "M3 measures it again with Hermes (T25) and sets the final value." (section 6, item 1.2, `:118`).
- The `items` cap: "The cap of 20 is a first value. M3 measures the calls for each task (T8) and the result size, and sets the cap." (section 18, item 6, `:1717`).
- The pointer timings: "M3 tunes the values." (section 17.3, Click, item 4, `:1072`).
- The quiet wait: "M3 measures this with T8." (section 17.3, Quiet wait, `:1158`).

The rule of this issue: a value changes only if the report of #B5 gives a reason and the person approved the new value in the section "Decisions on the values" of `test/acceptance/M3.md`. Else the issue records "kept" with the number. In both cases the spec gets a dated line.

Goal: Each of the four values is final: the code, the tests, the gate rows, and the spec state one number, and the spec says from which measure it comes.

## Use cases served
See the epic.
- UC16: the join window gets its final value.
- UC17: the `items` cap gets its final value.
- UC18: the limits of the quiet wait have a number.
- UC19: the pointer timings stay or change.

## Scope
**In:**
- The six constants: `KEEP_MS`, `ACT_ITEMS`, `MOVE_STEPS`, `MOVE_MS`, `PRESS_MS`, and `QUIET_PERIOD_MS`.
- Each other place that states one of the numbers: a comment, a unit test, a gate row of M2.2, `schema/README.md`, and the spec.
- One dated spec line for each value, kept or changed.

**Out:**
- The measures and the proposed values (#B5). The decision is of the person.
- The gate rows that prove the behavior from the far end (#CC6).
- The default quiet limit of 1,500 ms and the cap of 10,000 ms of `quiet_ms` (`internal/config/config.go:24`, `:29`). The spec gives neither to M3.
- A hash of role, name, and value for the quiet wait. That is logic, and D12 allows only constants. It is a finding (#C3).
- The pass bars and the other spec corrections (#C2).

## Concrete changes
- Read the four decisions `{{decision:join_window_ms}}`, `{{decision:act_items}}`, `{{decision:pointer_timings}}`, and `{{decision:quiet_period_ms}}`. This issue uses the answers, so the four markers are here and in no other issue (ruling R2). The answers are also in the section "Decisions on the values" of `test/acceptance/M3.md`, as plain lines with a date: the orchestrator wrote them in the DECIDE step of #B5. The two places must agree. If they differ, the issue halts and asks. For each one: "kept", or the new number with its reason.
- Before a change, run this command and read each match. The lists below are the matches on 059a030. The code is the source if a list and the command differ.

```sh
git grep -n 'KEEP_MS\|ACT_ITEMS\|MOVE_STEPS\|MOVE_MS\|PRESS_MS\|QUIET_PERIOD_MS' -- extension internal test schema
```

- The join window, `{{decision:join_window_ms}}`:
  - `extension/src/grants.ts:16`: `export const KEEP_MS = 120_000;`. It is used at `:92`.
  - `extension/src/store.ts:199`: the comment "120 seconds after the answer".
  - `extension/test/prompt_kit.ts:31`: a second constant `KEEP_MS = 120_000` for the tests. Change it with the first one.
  - The test titles that name the number: `extension/test/grants.test.ts:46` and `extension/test/pipeline.test.ts:186`.
  - `extension/test/native.test.ts:97` has `120_000` for the reconnect alarm. It is another value. Do not change it.
  - The daemon holds no copy. `git grep -n '120 \* time\|120_000\|120000' -- internal` returns no match for this value, because the extension keeps each answer (ruling R14, spec `:1368`). Run the command again and confirm.
  - The gate rows of M2.2 that state the number, in `test/acceptance/m22/rows/cc9.json`: `CC9-expiry` (`:235`: the title "after 120 s", and the wait of 125,000 ms at `:267`) and `CC9-worker` (the `within_ms` check of 120,000 at `:651`). A new window of `W` ms gives a wait of `W + 5000` and a `within_ms` of `W`.
  - The spec: `:118` (section 6, item 1.2), `:456` (section 12.6, item 9), `:1342` (17.4, The wait, item 5), `:1365`, `:1367`, and `:1368` (17.4, Grant and kept answer, items 3, 5, and 6), and `:1615` and `:1616` (17.4, Teardown and failure, the rows "Grant" and "Kept decline").
- The `items` cap, `{{decision:act_items}}`:
  - `extension/src/tools/act.ts:40`: `export const ACT_ITEMS = 20;`. It is used at `:237`.
  - `extension/test/act.test.ts:1373-1390`: the test "with more than 20 items in the new generation, the result has 20 items and more_cursor", with `more_cursor: "g2:20"`. Also `:1000`.
  - `schema/README.md:126`: "at most 20 items".
  - The daemon holds no copy, and no tool description states the number (`internal/daemon/tools.go:142`). So no Go test changes.
  - `test/server/m2pages_test.go:439` wants at most 20 interactive items on the page `nav_target`. Read why. If a lower cap cuts the result of an M2.1 gate row on that page, say so in the PR text.
  - The spec: `:450` (section 12.6, item 3), `:1172` (17.3, Results, item 3), and `:1717` (section 18, item 6).
- The pointer timings, `{{decision:pointer_timings}}`:
  - `extension/src/input.ts:15-17`: `MOVE_STEPS = 5`, `MOVE_MS = 75`, `PRESS_MS = 60`. They are used at `:157`, `:167`, `:241`, and `:243`.
  - `extension/test/act.test.ts`: the head comment at `:8`, the test at `:212` to `:248` (5 moves, 75 ms, 60 ms), and the times in the comments and in the `advance` calls at `:1768`, `:1816`, `:3555` ("15 ms apart"), and `:3713` to `:3751`.
  - The spec: `:1072` (17.3, Click, item 4) and `:1076` (item 6: "One move goes every 15 ms", and the 60 ms of `double_click`).
- The quiet wait, `{{decision:quiet_period_ms}}`:
  - `extension/src/quiet.ts:21`: `export const QUIET_PERIOD_MS = 300;`. It is used at `:139` and in `extension/src/tools/waitFor.ts:156`.
  - The comments: `extension/src/quiet.ts:2` and `:106`, and `extension/src/tools/waitFor.ts:1` and `:133`.
  - The tests with the 300 ms pause: `extension/test/quiet.test.ts`, `extension/test/wait_for.test.ts`, `extension/test/act.test.ts:1705` and `:1983`, and `extension/test/navigate.test.ts:1381`.
  - The spec: `:1158` (17.3, Quiet wait), `:1174` (17.3, Results, item 5), and `:1716` and `:1717` (section 18, item 6).
- The spec line for each value. Add one dated line at the first place of the value (`:118`, `:1717`, `:1072`, `:1158`), in the form of the spec records. At each other place, change only the number.
  - A kept value: "Record (`<date>`, gate step G-B of M3, `test/acceptance/M3.md`, verified): `<the measured number>`. Decision of `<date>`: the value stays `<n>`. It is final."
  - A changed value: "Record (`<date>`, gate step G-B of M3, `test/acceptance/M3.md`, verified): `<the measured number>`. Decision of `<date>`: the value is `<new>`, and it was `<old>`. Reason: `<one sentence>`."
  - In each of the four places, remove the open task text ("M3 measures it again ... and sets the final value", "M3 measures ... and sets the cap", "M3 tunes the values", "M3 measures this with T8"), because the dated line replaces it.
  - At `:118` the first sentences still say that the daemon keeps the answer. The decision of 2026-11-23 in the same line corrects them. Do not change that part.
- A table in the PR text, one row for each value: the old number, the new number or "kept", the measure, and each file that changed.
- If each value is kept, the diff has the four spec lines and nothing in `extension/`.
- The PR text ends with one line for gate step G-R (#CC6, plan 7.3): "`extension/src` changed: yes" with the list of the changed constants, or "`extension/src` changed: no". The line is the output of `git diff --stat m3...HEAD -- extension/src`. With "yes", a gate subagent runs the M1, M2.1, and M2.2 gates again on the new build before #C1 starts. With "no", G-R is skipped with the words "no change" (ruling R14).

## Blocked by
- #A0
- #B5

## Rollout order
Wave 10 of the M3 order in the epic (plan 7.2). It starts after the DECIDE step of #B5. #CC6 of wave 11 comes after it, with gate step G-R. This issue has no live run: its criteria need no Chrome, no client, and no model.

## Proves
Proves: UC16, UC17, UC18, UC19 (the link: the code, the tests, and the spec state one number)

## Acceptance criteria
- [ ] The spec has one dated line for each of the four values, with the measured number from `test/acceptance/M3.md` and the words "the value stays" or the new number. `rg -n 'gate step G-B of M3' BROWSER_AGENT_SPEC.md` returns 4 matches or more.
- [ ] `rg -n 'M3 tunes the values|M3 measures this with T8|sets the final value|and sets the cap' BROWSER_AGENT_SPEC.md` returns 0 matches.
- [ ] For each value, the number of the constant equals the number in the section "Decisions on the values" of `test/acceptance/M3.md`.
- [ ] For a changed `KEEP_MS`: `git grep -n 'KEEP_MS = ' -- extension` shows the same number in `extension/src/grants.ts` and in `extension/test/prompt_kit.ts`. `CC9-expiry` waits 5,000 ms more than the new window, and the `within_ms` of `CC9-worker` equals the new window.
- [ ] For a changed `ACT_ITEMS`: the test at `extension/test/act.test.ts:1373` wants the new count and the cursor `g2:<new>`, and `schema/README.md:126` has the new number.
- [ ] For a changed pointer timing or quiet period: no test and no comment in `extension/` states the old number for that value. The command of "Concrete changes" is the check.
- [ ] No value changed without a line of the person in "Decisions on the values". A value with the answer "kept" has no diff in `extension/`. The answer of each of the four markers of this issue equals its line in that section.
- [ ] The PR text has the line "`extension/src` changed: yes" or "`extension/src` changed: no", and it agrees with `git diff --stat m3...HEAD -- extension/src`.
- [ ] `git diff --stat m3...HEAD -- internal cmd` is empty. `git diff m3...HEAD -- extension/src` changes only lines of the six constants and of comments.
- [ ] `test/gate/bin/gaterun run --table test/acceptance/m22/rows --step g1 --dry-run` and the same command with `--step g2` print no `FAIL table` line.
- [ ] `make test-fast` passes. `make test` passes one time before the merge.

## Test strategy
Spec 10.1, rules 1 and 3. A changed constant keeps its unit test in the layer that holds it. That layer is the extension only, because the daemon has no copy of a value: `extension/test/grants.test.ts` and `pipeline.test.ts` for `KEEP_MS`, `act.test.ts` for `ACT_ITEMS` and the pointer timings, and `quiet.test.ts` and `wait_for.test.ts` for `QUIET_PERIOD_MS`. This issue updates those tests and adds none. The gate rows of the values are those of #CC6, in `test/acceptance/m3/rows/values.json`, and the two rows of `cc9.json` that this issue updates. #CC6 runs its rows with the target `make acceptance-m3-rows` of #A3. There is no target `acceptance-m3-values`. No fake-side test (rule 2).

---

## CC6. Title: `P13-lba-m3: Chain: a tuned value changes the behavior`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md). Section 10.1 sets the test levels. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Work from the branch that `project-orc` gives. Its base is `m3`. M3 has no feature flags.

This is the chain issue of chain claim CC6 (plan 5.3). The plan does not have the text of the claim yet, so this issue states it. It owns the claim in far-end terms: what the page and the person see, and not what a constant reads. #B6 sets the numbers in the code and in the spec. This issue shows that the browser behaves by those numbers.

The one Hermes run of this issue starts Hermes, oMLX, and a model. It runs on the remote Mac, where `/Users/cleo` exists (plan D13). The gate rows start scratch Chromes and no client.

Names. The M2.2 gate table has a file `cc6.json` and rows `CC6-...` for its own claim CC6. So this issue uses the folder `test/acceptance/m3/rows/` and the row ids `M3-...`.

Below, `W` is the final join window in ms, and `N` is the final `items` cap. Both are in the section "Decisions on the values" of `test/acceptance/M3.md`. If #B6 kept each value, `W` is 120,000 and `N` is 20, and the chain still must pass.

Goal: A repeat of a call inside the join window gets the kept answer with no second prompt, a repeat after the window asks again, and an `act` result on a page with more items holds as many items as the cap says.

## Use cases served
See the epic.
- UC16: the join window has its final value, and a Hermes retry inside it meets no second prompt.
- UC17: the `items` cap has its final value.
- UC18 and UC19: a changed quiet period or pointer timing has a row, when #B6 changed one.

## Chain Claim
Claim: the final values of #B6 are the values that the browser uses. For the join window: after the person answered a prompt, a retry of the same call that comes inside the window gets the kept answer and no second prompt shows, and a retry that comes after the window opens a new prompt. For the `items` cap: on a page with more interactive items than the cap, the count of items in an `act` result with `page_changed: true` equals the cap.
Entry: (1) a declined `act` `click` with only `tab_id`, `action`, and `ref`, on a site with no answer, and the same call again 5 seconds before the end of the window, and in a second row 5 seconds after it. (2) An `act` `click` with only `tab_id`, `action`, and `ref` on a link that leads to a page with 250 buttons. (3) One run of the retry task of #B4 through Hermes.
Exit: (1) Inside the window: the retry returns `site_not_allowed`, the panel shows no prompt, and the server log has no click report. After the window: the prompt shows again. (2) The result has `N` items and the cursor of item `N`. (3) The Hermes run shows one prompt and one answer for the first call and its retry, when the retry came inside `W`.
Broken looks like: the spec line has the new number and the behavior has the old one. For example, the spec says a window of 180 seconds, and a retry after 175 seconds opens a second prompt. Or the spec says a cap of 30, and the result has 20 items.
Hops: the decision in `test/acceptance/M3.md` → the constant (#B6) → the built extension in `extension/dist/` → the scratch Chrome → the prompt and the page → the server log and the AX read.
Harness: rows in `test/acceptance/m3/rows/values.json`, run by `gaterun` on a scratch Chrome with `make acceptance-m3-rows`, the target of #A3. The Hermes run is `clientrun run`. The dry run of the runner lists the rows and starts no Chrome.

## Scope
**In:**
- The rows `M3-window-in`, `M3-window-out`, and `M3-items`.
- One row for each other constant that #B6 changed: `M3-pointer` for a pointer timing, `M3-quiet` for the quiet period.
- The run of the rows with the target `make acceptance-m3-rows` of #A3. This issue adds no make target.
- One live run of the retry task through Hermes.
- Gate step G-R of plan 7.3: the M1, M2.1, and M2.2 gates one more time on the build with the final values, when #B6 changed `extension/src` (ruling R14).

**Out:**
- The constants, the unit tests, the spec lines, and the numbers in `cc9.json` (#B6).
- The measures and the retry task (#B4). The report and the decisions (#B5).
- The join of a repeat while the prompt is open, and each other row of the prompt lifecycle (the M2.2 rows of `cc9.json`).
- The runner `gaterun`: no change. Each step form and each check form of these rows exists (`test/README.md`, "The steps" and "The checks"). The flags `--record` and `--evidence` and the target `acceptance-m3-rows` are those of #A3.

## Concrete changes
- `test/acceptance/m3/rows/values.json` (a new file in a new table folder): one JSON array with the rows below. Each row has the keys of a gate row (`test/README.md`, "One row"): `id`, `step`, `uc`, `proves`, `tags`, `title`, `chrome`, `clients`, `files`, and `steps`. Each row has `step: "g1"` and `proves: ["CC6"]`. The runner takes a table folder with the flag `--table` (`test/gate/gaterun/main.go:91`), so a second folder needs no code. The folder exists from #A3, and it has the rows of #A3, #B1, and #B2. The run seeds the loopback hosts of its page server as each run does (`test/README.md`, "The seed step").
- The record names. #A3 gave `gaterun run` the flags `--record` and `--evidence`, and the target `acceptance-m3-rows` sets them. So the lines of these rows go to `$LBA_GATE_OUT/M3-rows.md`, and the evidence goes to `$LBA_GATE_OUT/m3-rows/<row id>/`.
- `Makefile`: no change. The run is `make acceptance-m3-rows`. It runs each row of the folder: the rows of #A3, #B1, and #B2, and then the rows of this issue. A separate target for the value rows is not needed: the other rows take a few minutes, and they show that the pages still pass with the final values. So there is no target `acceptance-m3-values`.

- The rows. `$fresh` is a host with no saved answer, and `$base` has the answer "Always allow" from the seed (`test/README.md`, "References"). The counter page is `m22/counter.html`: the button "Add one" reports `ev=click&id=add&v=<count>`. `m22/redirect.html?to=<target>` gives its link "Other site" the `href` of `to`. `m2/long.html` has the 250 buttons "Button 1" to "Button 250".

| Row | Use cases | Steps | Expected result |
|---|---|---|---|
| `M3-window-in` | UC16 | `call` `tab_open` `{url: "$fresh/m22/counter.html"}` and `read_page`, each with `ui` "Allow once". `save` the ref of "Add one". `call` `act` `{tab_id, action: "click", ref}` with `no_wait`. `wait` for the control "Allow once". `ui` "Decline". `wait` for the call. `wait` `for: "ms"` with `W - 5000`. The same `act` again, with no `ui` step. `check` `ax` of the panel, `check` `audit`, and `check` `report`. | The first `act` returns `site_not_allowed` with `source: user`. The second `act` returns `site_not_allowed` and the panel lacks "Allow once". Its `end` line has `answer: kept`. The `report` count of the click is 0. |
| `M3-window-out` | UC16 | As `M3-window-in` to the decline. `wait` `for: "ms"` with `W + 5000`. The same `act` again, with `no_wait`. `wait` for the control "Allow once". `ui` "Decline". `check` `audit` and `check` `report`. | The prompt shows a second time. The second `act` returns `site_not_allowed`, and its `end` line has `answer: decline` and not `kept`. The `report` count of the click is 0. |
| `M3-items` | UC17 | `call` `tab_open` `{url: "$base/m22/redirect.html?to=$base/m2/long.html"}` and `read_page` `{tab_id, filter: "interactive"}`, with no `ui` step. `save` the ref of "Other site". `call` `act` `{tab_id, action: "click", ref}`. | A success with `page_changed: true`. `expect.has` holds `page.items` as a list of `N` entries, `{"name": "Button 1"}` to `{"name": "Button N"}`. A list compares with its length, so a result with another count fails. `result.more_cursor` ends with `:N`. |
| `M3-pointer` | UC19 | Only if #B6 changed a pointer timing. A click on `m2/click.html`, with a `report` check of the `mousemove` lines. | The count of moves equals the new `MOVE_STEPS`. For a changed `MOVE_MS` or `PRESS_MS`, the issue finds the report keys that show the time, and it states them in the row title. |
| `M3-quiet` | UC18 | Only if #B6 changed the quiet period. The case that the report of #B5 names as a miss. | `page_changed` has the value that the reason of the decision gives. |

- Two details of the window rows. (1) A decline counts for the loop breaker (spec section 12.6, item 9, `:456`). Each row sends the call two times, so no row meets `repeated_failure`. (2) The kept decline holds for the same client, the same prompt key, and the same call (spec 17.4, Grant and kept answer, item 6, `:1368`). So the second `act` has the same arguments, and the row sends no other call between the two.
- The generation in `more_cursor` of `M3-items`. A cursor has the form `g<generation>:<offset>` (`extension/test/act.test.ts:1390`). Find the generation in the first live run, and write the full value in the row.
- The Hermes run. The retry task is `retry-buy` of `test/acceptance/m3/tasks/retry.json` (#B4). Run `test/gate/bin/clientrun run --cell hermes-qwen --task retry-buy --out "$LBA_GATE_OUT"`, on the remote Mac (D13). Read `audit.jsonl`, `answers.jsonl`, and `measures.json` of the run folder. If the `start` line of the retry is less than `W` ms after the answer (`retry_class` is `kept`), the run must show one `protected` line in `answers.jsonl` and then an `end` line with `answer: kept` in `audit.jsonl`. So one prompt showed. If `test/acceptance/m3/spikes.md` or the report of #B5 says that Hermes sends no retry, write "no retry by Hermes" with that source in the section "Measured values" of `test/acceptance/M3.md`. The two window rows then carry the claim alone.
- **Gate step G-R, the earlier gates on the new build (ruling R14).** #B6 is the only product code of M3. A changed pointer timing, quiet period, or `items` cap changes each click, each quiet wait, and each `act` result of the M1, M2.1, and M2.2 gates, and #C1 then puts that build into the real profile. The value rows above read only the changed values. So this step runs the earlier gates again.
  - The condition. The step runs when the diff of #B6 touches `extension/src`: `git diff --stat <base of #B6>...<merge commit of #B6> -- extension/src` prints a file. The PR text of #B6 has the line "`extension/src` changed: yes" or "no". If #B6 kept every value, the diff is empty, and the step is skipped: the section "Value rows" gets the line "G-R: no change", with the two commit ids and the date.
  - The targets, one time each, in this order: `make gate-preflight`, `make acceptance-chrome`, `make acceptance-lifecycle`, `make acceptance-m2`, `make acceptance-m2-lifecycle`, `make acceptance-m22`, and `make acceptance-m22-lifecycle`. These are the names in the `Makefile` of `origin/project/12` after #264 (`:68`, `:84`, `:90`, `:124`, `:129`, `:136`, `:141`). The first five are the list of gate step G3 of M2.2 (`test/gate/README.md`, "Usage"), and the last two are G1 and G2 of M2.2. `make investigate` and `make investigate-m2` are not in the list: they are records of M1 and M2.1 and are not kept runnable on the M2.2 code.
  - Who and where. A gate subagent runs the step on the remote Mac (D13), on scratch Chromes, with the computer idle and unlocked (D26). It starts no client and no model. `LBA_GATE_OUT` is a new, empty folder for each target, `~/lba-gate-evidence/m3/g-r-<UTC>/<target>/` (#A7, "The evidence folder"). The time is about 75 minutes by the M2.2 plan. It is an estimate.
  - The pass rule. Each target exits 0. The rows `CC9-expiry` and `CC9-worker` are rows of these runs: if #B6 changed `KEEP_MS`, `make acceptance-m22` shows `PASS` for `CC9-expiry`, and `make acceptance-m22-lifecycle` shows `PASS` for `CC9-worker`.
  - On a failure. The gate subagent reads the row that failed. A row that fails for a reason of the harness gets one rerun of its target, in a new folder. A row that fails for a changed value is a fault of #B6: the issue records the row, the value, and the evidence in the section "Value rows", halts, and asks the person. #C1 does not start before G-R passed or was skipped with "no change".
  - The step adds no script, no target, and no row.
- Add the result to `test/acceptance/M3.md`: a section "Value rows" with one line for each row (date, Chrome version, id, `PASS` or `FAIL`, evidence), copied from `$LBA_GATE_OUT/M3-rows.md`. Below it, the part "G-R": one line for each of the seven targets (the target, the exit code, the date, and the evidence folder), or the one line "G-R: no change".
- The folder of the value rows. The live run of `make acceptance-m3-rows` of this issue writes to a new, empty `LBA_GATE_OUT`, `~/lba-gate-evidence/m3/g-r-<UTC>/rows/`, so that the lines of "Value rows" have their evidence in the folder of gate step G-R, also when the earlier gates are skipped. The Hermes run of this issue is a trial run with a folder of its own.

## Blocked by
- #A0
- #B6

## Rollout order
Wave 11 of the M3 order in the epic (plan 7.2). #B6 blocks on #B5, and #B5 on #A3, #A5, #B3, and #B4, so the target `acceptance-m3-rows`, the runner, and the retry task are merged before this issue starts. Terminal node of CC6. Gate step G-R is part of this issue. #C1 of wave 12 comes after it, and only after G-R passed or was skipped. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call), also for the live acceptance criteria of this issue. The orchestrator gives the turn. The code and the dry-run criteria run in parallel with the other issues of the wave (plan 7.2). The rows run, the Hermes run, and each target of G-R are live runs in the sense of that rule.

## Proves
Proves: CC6, UC16, UC17, UC18, UC19

## Acceptance criteria
- [ ] After `make gate-run-tools`, the command `test/gate/bin/gaterun run --table test/acceptance/m3/rows --step g1 --bin test/gate/bin --dry-run` lists `M3-window-in`, `M3-window-out`, and `M3-items` with their steps, and it prints no `FAIL table` line. It starts no Chrome.
- [ ] The `act` call of each row has only `tab_id`, `action`, and `ref`.
- [ ] Live: `make acceptance-m3-rows`. Expected for `M3-window-in`: the line `PASS`. The retry at `W - 5000` ms returned `site_not_allowed`, the panel had no "Allow once", and the server log has 0 click reports of `add`.
- [ ] Live, the same command. Expected for `M3-window-out`: the line `PASS`. After `W + 5000` ms the control "Allow once" showed a second time.
- [ ] Live, the same command. Expected for `M3-items`: the line `PASS`. The `act` result has `N` items, "Button 1" to "Button N", and a `more_cursor` that ends with `:N`.
- [ ] Broken looks like, as a negative criterion: the wait values and the item count of the rows come from `W` and `N` of "Decisions on the values", and not from the constants. So a build that still has the old number fails a row. With a changed `W`, one of the two window rows fails on the old build: show it one time with `git stash` of the constant change, or state in the PR text which row fails and why.
- [ ] Gate step G-R, when `git diff --stat <base of #B6>...<merge commit of #B6> -- extension/src` prints a file: each of `make gate-preflight`, `make acceptance-chrome`, `make acceptance-lifecycle`, `make acceptance-m2`, `make acceptance-m2-lifecycle`, `make acceptance-m22`, and `make acceptance-m22-lifecycle` exits 0 on the remote Mac, on the build with the final values. The section "Value rows" has one line for each target with the exit code, the date, and the folder under `~/lba-gate-evidence/m3/g-r-<UTC>/`.
- [ ] Gate step G-R, when that diff is empty: the section "Value rows" has the line "G-R: no change" with the two commit ids, and no earlier gate ran.
- [ ] `make -n` of each of the seven targets exits 0 on the base of this issue, so each name of the list is a target of the `Makefile`.
- [ ] If #B6 changed `KEEP_MS`: in the runs of G-R, `make acceptance-m22` shows `PASS` for `CC9-expiry`, and `make acceptance-m22-lifecycle` shows `PASS` for `CC9-worker`.
- [ ] #C1 has a comment with the result of G-R ("passed", with the folder, or "no change") before it starts.
- [ ] If #B6 changed a pointer timing or the quiet period: the table has `M3-pointer` or `M3-quiet`, and the live run shows `PASS` for it. Else the PR text says "kept, no row".
- [ ] Live, the same command: each other row of `test/acceptance/m3/rows/` prints `PASS` too, and `$LBA_GATE_OUT/M3-rows.md` has one line for each row. The run writes no `M2.2.md`.
- [ ] Live, on the remote Mac: `test/gate/bin/clientrun run --cell hermes-qwen --task retry-buy --out "$LBA_GATE_OUT"`. Expected: a retry inside `W` has an `end` line with `answer: kept`, and `answers.jsonl` has one `protected` line, so one prompt showed. Or the record says "no retry by Hermes" with its source.
- [ ] `test/acceptance/M3.md` has the section "Value rows" with one line for each row of this issue.
- [ ] The change adds no script, no verdict file, and no test (spec 10.1, rules 3 and 4). `git diff --stat m3...HEAD -- extension internal test/gate/gaterun Makefile` is empty. `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4). The rows are the gate rows of the changed constants (rule 3). The dry run of the runner finds a fault of a row. The live runs are `make acceptance-m3-rows`, the one Hermes run, and gate step G-R, which runs gate targets that exist and adds none. A window row takes about `W` ms more than another row, so the three rows take about 6 minutes with the first values. The target also runs the rows of #A3, #B1, and #B2. These times are estimates.

---

## C1. Title: `P13-lba-m3: The run of T8 in the real Chrome profile, with the person at the computer (gate step G-C)`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md). Section 10 has T8. Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Work from the branch that `project-orc` gives. Its base is `m3`. M3 has no feature flags.

Each run of M-A and M-B is on a scratch Chrome, with an `lba` that has the tag `lbatest` and with seeded site answers (D1). A user has none of these. This issue is the "prod" step of M3 (plan section 3): a short run of T8 in the real Chrome profile of the person, with the release build and with the final values of #B6. It is gate step G-C of plan 7.3. The run starts Hermes, Claude Code, oMLX, and both models, so it is on the remote Mac, where `/Users/cleo` exists (plan D13). The person is at that computer, and the agent of this issue runs the command. The plan gives about 2 hours. The time is an estimate.

The real profile is signed in to real sites. So this issue has a list of things that it must not do.

Goal: T8 runs one time in each cell on the real profile and the release build, the person answers the one site prompt by hand, and the report has the result with the audit lines of the run only.

## Use cases served
See the epic.
- UC21: one report with a table for each client and model. This issue adds the real-profile table.
- UC7: the entry of `claude mcp add`, in the real profile.

## Scope
**In:**
- The flag `--real-profile` of `clientrun` and the make target `acceptance-m3-c`, with `GATE_DRY_RUN=1`.
- The run: the tasks `{{decision:real_profile_tasks}}` of `t8.json`, 1 run for each cell.
- The cut of the audit lines of each run from the real audit file.
- The section "Real profile" of `test/acceptance/M3.md`.

**Out:**
- The T8 pages and `t8.json` (#A3). The runner and the client templates (#A5).
- The grid of T8 on a scratch Chrome (#A7).
- T9, T23, the harder set, and T25 in the real profile. No M3 issue runs them there.
- The pass bars in the spec (#C2). The findings (#C3).

## Concrete changes
- What the issue must not do in the real profile. `clientrun --real-profile` refuses each of these, with one line that names the rule:
  1. No seed. It does not run `gaterun seed`, and it clicks no prompt. `uidrive` is not started. The person answers each prompt by hand.
  2. No scratch tool and no scratch variable. It does not run `scratch`. The environment of the client and of `lba mcp` has no `LBA_TEST_ROOT`, no `LBA_TEST_CHROME_HOME`, and no `CFFIXED_USER_HOME`. The one process with `LBA_TEST_ROOT` is the `tools/list` helper of rule 8. It gets a temporary folder, and no client gets its environment.
  3. No tagged build. The `lba` of the run is `./lba` from `make build`. The runner reads `go version -m ./lba` and stops if the output has `-tags=lbatest`. The one tagged `lba` is that of the `tools/list` helper of rule 8, and no client config names it.
  4. No page outside the local test pages. Each task has a `page` under `test/pages/m3/t8/`, and the start URL is on `http://127.0.0.1:8765`, so `$base` is that URL. A task with another page does not start.
  The rule of #A5 that refuses an `lba` with no tag `lbatest` holds for each run with no `--real-profile`. With the flag, rule 3 replaces it.
  5. No secrets file. The run makes no `accounts.md` and reads none, and no task has `type_secret` in `needs`.
  6. No change of `~/.config/lba/config` and of `~/.config/lba/policy.md`. No `browser_launch` task: Chrome is open before the run.
  7. No copy of the whole audit file. Only the cut of rule "The audit cut" below leaves the state folder.
  8. No write to the real audit file, and no `tools/list` call to the release `lba` (ruling R20). The runner never moves, cuts in place, or removes `~/Library/Application Support/lba/audit.jsonl`, and it writes no line to it: it only reads it, for the audit cut. It does no move to `setup-audit.jsonl`, and it skips the check "the audit file must not exist" of #A5: both hold only for a scratch session with `LBA_TEST_ROOT` set (#A5). It sends no `tools/list` call of its own to the release `lba`. The tool list of a run (`tools.json`, #B3) comes from the tagged `lba` of the gate tools folder, in a temporary root of its own (`LBA_TEST_ROOT=<a new temporary folder>`, the helper of #B3). That `lba mcp` connects to no Chrome, writes its audit file and its socket into the temporary folder, and the runner removes the folder after the call.
- `test/gate/clientrun/`: the flag `--real-profile` for `run` and `grid`. With it the runner:
  - starts `test/gate/bin/server --addr 127.0.0.1:8765 --pages <repo>/test/pages --log "$LBA_GATE_OUT/m3/server.log"`, one time for the grid. `127.0.0.1:8765` is the default address of `test/server` (`defaultAddr`, `test/server/main.go:35`), and the fixed address of `test/acceptance/m1_lifecycle.sh:35`. The scratch gates and the scratch runs of #A5 use `--addr 127.0.0.1:0`, a free port, because their seed answers each run (`test/gate/gaterun/engine.go:315`). Here the port is fixed, because the site answer of the person is for one host and port (spec 17.4, Process, item 9, `:1316`). If the port is taken, the run stops.
  - writes the client config of the run from the templates of #A5, with the command `<repo>/lba` and the arguments `mcp --client-name m3c-<cell>`, in the place of `--client-name <cell>` of a scratch run. `--client-name` is a flag of `lba mcp` (`internal/config/config.go:70`). The name is the `client` tag of each audit line of the run. The config has no `LBA_TEST_ROOT` and no `LBA_TEST_CHROME_HOME`.
  - takes the time before the client starts and after the client ends.
  - makes `audit.jsonl` of the run folder by the audit cut. It opens the real audit file only to read it (rule 8).
  - does none of the audit steps of a scratch run (rule 8): no move to `setup-audit.jsonl`, no check "the audit file must not exist" before a run, and no move of the audit file into the run folder. The folder `$LBA_GATE_OUT/m3/` of this step has no `setup-audit.jsonl`.
  - takes `tools.json` of each run from the `tools/list` helper of #B3 with the tagged `lba` in a temporary root, and sends no `tools/list` call of its own to `<repo>/lba` (rule 8). The dry run does the same.
  - keeps the time limit (D11), the check on the server log, the record with its key `cell` (the scratch cell id, with no `m3c-` prefix), the working directory `$run/work`, the tee wrapper with `lba-out.jsonl`, the list file of the grid, the signal handler without its scratch step, and the void rule of #A5.
  - does not stop and start Chrome between two runs. The rule of #A5 for the tab group of an ended client is for a scratch Chrome. Here each run leaves one group `disconnected · m3c-<cell>` with its test tabs in the real Chrome, and the person closes them after the run.
  - has its own check for a daemon that stays (plan 5.2, rule 1, ruling R9). The rule of #A5 reads `$LBA_TEST_ROOT/state/sock/` and wants no socket of a live pid. A release build has no test root: its socket folder is `~/Library/Application Support/lba/sock` (`SocketDir`, `internal/paths/paths.go:57-62`), and it also holds the daemon of each client of the person. So, with `--real-profile`: before the client of a run starts, the runner takes the list of the live sockets of that folder, with the pid of each. After `stop`, it reads the folder again. It fails only on a socket that is new and whose process has `--client-name m3c-<cell>` in its command line (`ps -o command= -p <pid>`). Such a socket after 10 seconds makes the run void with `daemon_stayed`, and the grid stops. A socket that was in the first list, and a new socket of another client, is not touched, gets no signal, and does not count.
- The audit cut. A scratch run moves the audit file of the session into the run folder (#A5). A real-profile run cannot do that, because the file is the audit log of the user. The runner only reads it: it never moves it, cuts it in place, or removes it (rule 8, ruling R20). The audit file of a release build is `~/Library/Application Support/lba/audit.jsonl` (`internal/paths/paths.go:57`, `:108`). It has no run id. `ts` is a float of epoch seconds (`internal/audit/audit.go:35`). The cut holds each line with `client` equal to `m3c-<cell>` and `ts` from the start time to the end time of the run. It is written to `$LBA_GATE_OUT/m3/<run_id>/audit.jsonl`. `auditcount` reads the cut.
- `Makefile`: the target `acceptance-m3-c`. It has no `gate-preflight`, because the preflight makes a scratch Chrome. Add it to `.PHONY`.

```make
# G-C of M3: T8 in the real profile, 1 run for each cell, with the release build. The
# person is at the computer. It starts no scratch tool.
acceptance-m3-c: gate-awake build gate-lba
	mkdir -p "$(GATE_BIN)"
	go build -o "$(GATE_BIN)/" ./test/probe ./test/server
	go build -tags lbatest -o "$(GATE_BIN)/clientrun" ./test/gate/clientrun
	"$(GATE_BIN)/clientrun" grid --test T8 --real-profile --runs 1 $(foreach t,$(M3C_TASKS),--task $(t)) --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)
```

  `M3C_TASKS` holds the task ids of `{{decision:real_profile_tasks}}`, with a space between two ids. The flags are those of #A5: `--runs` for the count of runs, and `--task`, which can repeat, for the task filter. The runner has the tag `lbatest`, as each package under `test/gate`, so its build has the tag. The `lba` of the run is `./lba` of `make build`, with no tag. The prerequisite `gate-lba` (`Makefile:110-112`) builds the tagged `lba` into `$(GATE_BIN)`, and the recipe builds `probe` beside it: they are for the `tools/list` helper of rule 8 only, in a temporary root, and no client config names them. The grid runs each cell in the default mode of its client. The output folder is `LBA_GATE_OUT`: a new, empty folder `~/lba-gate-evidence/m3/g-c-<UTC>/` for this step run (#A7, "The evidence folder"), which the form names. The cell `baseline` is in no T8 grid (#A5).
- The steps of the person, in the form (ruling R9). The person does them by hand: an agent must not run `./lba register` or restart the real Chrome (`docs/DEV_SETUP.md`, "Restart Chrome"). Before the run, in this order:
  1. The build. On the remote Mac (D13), in the checkout at the commit under test, with `git status --short` empty: `make build`. The form gets `git rev-parse HEAD`.
  2. The registration. `./lba register`. It prints `registered <program> in <file>`. The `path` value of `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json` must be `$PWD/lba` (`docs/DEV_SETUP.md`, "Register the program").
  3. The extension. In the real profile, open `chrome://extensions`. The first time: "Load unpacked" with the `extension/` folder of this checkout. If the card of Local Browser Agent is already there, which is likely after M1 to M2.2: click Reload on the card. Compare the ID on the card with the ID of `docs/DEV_SETUP.md`. With no Reload, Chrome keeps the old `extension/dist/`, and the run measures the old values of #B6.
  4. The restart. Quit Chrome (Command-Q) and open it again in that profile (`docs/DEV_SETUP.md`, "Restart Chrome" and "After a new build"). The extension connects to the native host at browser start.
  5. The clients. Close each client that has LBA: each Claude Code session, and each Hermes gateway with an `lba` entry. `pgrep -fl 'lba mcp'` then prints no line.
  6. The entry (UC7). `claude mcp add --scope user lba -- "$PWD/lba" mcp`, the entry of `docs/DEV_SETUP.md`, "MCP client entry". `claude mcp list` then has a line for `lba`. If an entry `lba` was there before, the form says so, and the person first runs `claude mcp remove --scope user lba`. This is the first recorded run of this entry with `lba`.
  7. The version check, through that entry. In a folder outside the repository, the person starts one new Claude Code session and asks it to call `browser_status`. The result must have no `code`, and in particular no `protocol_mismatch`. It must have `paired: true`, `protocol_version` 3, and an `extension_version` that equals the `version` of `extension/manifest.json`. `go version -m ./lba` must have no `-tags=lbatest`, and its `vcs.revision` must equal the commit of step 1. That Go writes `vcs.revision` into this build is from general knowledge: if the line is absent, the form has the file time of `./lba` in its place. The form gets the `browser_status` result, the `claude mcp list` line, and the audit line pair of that call from `~/Library/Application Support/lba/audit.jsonl`. Then the person ends that session.
  8. The limit of the version check. `extension_version` is the version of the manifest (`extension/src/native.ts:108`), and it does not change with a commit. So no value of a result proves that Chrome runs the `extension/dist/` of step 1. The Reload of step 3 and the restart of step 4 are the only guard. The person confirms both in the form, with the time of each, and the form gets the output of `shasum -a 256 extension/dist/worker.js`.
  9. Close each window that the person does not want in a screenshot. The run takes no screenshot, and this is a precaution.
- The grid runs do not use the entry of step 6. Each run of a Claude Code cell gets its client config from the template of #A5 (`--mcp-config`, `--strict-mcp-config`, a new client home), with `--client-name m3c-<cell>`, because the audit cut and the daemon check need that name. The entry of step 6 proves the documented path of UC7 with one call, and #C2 cites that record.
- During the run: at the first call of the first run, the site prompt for `127.0.0.1:8765` shows. The person selects "Always allow". The answer holds for each client of that profile (spec 17.4, `:1601`: "A saved answer holds for every client on this computer."). The runner prints one line that tells the person to answer. A task of T8 has no protected action, so no other prompt is expected. If one shows, the person selects "Decline", and the record of that run has the note.
- After the run, also after a run that stopped halfway:
  1. The person removes the site `127.0.0.1:8765` in the block "Sites" of the side panel. Then the profile has no answer from M3.
  2. The person closes each tab group with the title `disconnected · m3c-<cell>`, and the group of the session of step 7, with their tabs.
  3. The person removes the entry of step 6 with `claude mcp remove --scope user lba`, and `claude mcp list` then has no line for `lba`. If the person had an entry `lba` before the run and wants it back, the person adds it again, and the form says so.
  4. `pgrep -fl 'lba mcp --client-name m3c-'` prints no line.
  The form has one line for each of the four.
- A stop and a rerun. A grid that stopped goes on in the same folder with `clientrun grid --resume <list file> --real-profile`. A rerun of the whole step uses a new folder `~/lba-gate-evidence/m3/g-c-<UTC>/`, and the old folder stays as evidence. The agent of this issue starts a rerun only with the person at the computer, and at most one time. Each table and each command of this issue reads only the runs of record of the list file `grid-<UTC>-T8.json` of the step folder.
- `test/acceptance/M3.md`, the section "Real profile": the commit, the date, the Chrome version, the `lba` build line of `go version -m`, the `extension_version`, and the hash of `extension/dist/worker.js`. The line count and the hash of the old part of the real audit file, before and after the grid (rule 8). The lines of the steps of the person: the registration path, Reload and restart with their times, the `claude mcp add` command with the `claude mcp list` line and the audit line pair of the `browser_status` call, and the four lines of "After the run". The absolute path of the evidence folder. One table: a row for each task and a column for each cell, with the result, calls, loops, and seconds. One line that says who answered the prompt and with which choice. One line that the site answer was removed. Below it, the compare with the scratch run of #A7 for the same tasks: a lower result in the real profile is a finding for #C3.
- The verdict of G-C. As in G-B, a low rate of a model does not fail the step. The step fails when a planned run has no run of record and no recorded cause (the rule of #A7 for three void tries holds here too), when the cut has a line of another client, when the version check of step 7 failed, when the real audit file lost a line or has a changed line after the grid (rule 8), or when another rule of the list above was broken.

## Blocked by
- #A0
- #CC6

## Rollout order
Wave 12 of the M3 order in the epic (plan 7.2). Gate step G-C. It starts only after gate step G-R of #CC6 passed or was skipped with "no change". #C2 and #C3 of wave 13 come after it. Live runs: one live run on the remote Mac at a time (a scratch Chrome, a client, or a model call). Gate step G-C is one live turn, and the orchestrator gives it (plan 7.2).

## Proves
Proves: UC21 (the real-profile part), UC7 (the entry of `claude mcp add`, and one call through it), T8 on the real profile and the release build

## Acceptance criteria
- [ ] `GATE_DRY_RUN=1 make acceptance-m3-c` exits 0 and lists one run for each cell and each task of `{{decision:real_profile_tasks}}`. It starts no Chrome, no client, and no server. `shasum -a 256` of `~/Library/Application Support/lba/audit.jsonl` prints the same hash before and after it, and the output of `ls -lT` of the `sock/` folder beside that file is the same.
- [ ] `test/gate/bin/clientrun grid --test T8 --real-profile --dry-run --out /tmp/x` with `LBA_TEST_ROOT=/tmp/y` in the environment exits with a failure, and the output names the rule "no scratch variable".
- [ ] The same dry run with a tagged `lba` in the place of `./lba` exits with a failure, and the output names the rule "no tagged build".
- [ ] `clientrun run --real-profile` with a task of `t23.json` exits with a failure, and the output names the rule "no page outside the local test pages".
- [ ] Live, on the remote Mac, with the person at the computer: `make acceptance-m3-c`. Expected: one site prompt for `127.0.0.1:8765`, which the person answers. Then one folder `$LBA_GATE_OUT/m3/<run_id>/` for each cell and task, each with a `record.json`.
- [ ] After the live run, with `R="$LBA_GATE_OUT"/m3`: `jq -r '.runs[].record // empty' "$R"/grid-*-T8.json | while read -r id; do jq -r .client "$R/$id/audit.jsonl"; done | sort -u` prints only names of the form `m3c-<cell>`. `LBA_GATE_OUT` was a new, empty folder `~/lba-gate-evidence/m3/g-c-<UTC>/` at the start of the step.
- [ ] The real audit file (ruling R20). With `A="$HOME/Library/Application Support/lba/audit.jsonl"`, before `make acceptance-m3-c` and after step 7 of the person, the agent of this issue takes `N=$(wc -l < "$A")`, `head -n "$N" "$A" | shasum -a 256`, and `stat -f %i "$A"`. After the grid, also after a grid that stopped: `head -n "$N" "$A" | shasum -a 256` prints the same hash, `stat -f %i "$A"` prints the same inode number, and `wc -l < "$A"` prints `$N` or more. So the real audit file has each line that it had before the run, in the same order, plus the new lines. The section "Real profile" has the two line counts and the hash. `$LBA_GATE_OUT/m3/` has no `setup-audit.jsonl`.
- [ ] Each run folder has a `tools.json`, and the cut of no run has an audit line of a `tools/list` helper: `lba-out.jsonl` of a run has the one `tools/list` reply that its client asked for, and the runner sent none to `<repo>/lba`.
- [ ] The daemon check: with one `lba mcp` of another client alive before the grid (a session that the person keeps open for this check), the grid starts, each run ends with no `daemon_stayed`, and that `lba mcp` still lives after the grid. The PR shows its pid before and after.
- [ ] The section "Real profile" has the result of the version check of step 7: no `protocol_mismatch`, `paired: true`, the `extension_version`, the `vcs.revision` or the file time of `./lba`, and the lines of Reload and restart that the person confirmed.
- [ ] UC7: the section has the command `claude mcp add --scope user lba -- "$PWD/lba" mcp`, the `claude mcp list` line, and the `start` and `end` audit lines of the `browser_status` call through that entry. After the run, `claude mcp list` has no line for `lba`, or the form says that the person kept an entry of before.
- [ ] After the run, `pgrep -fl 'lba mcp --client-name m3c-'` prints no line, and the form has the lines for the closed groups and the removed site.
- [ ] #CC6 has the result of gate step G-R ("passed" or "no change") before the live run starts.
- [ ] After the live run, `rg -c 'LBA_TEST_ROOT|CFFIXED_USER_HOME' "$LBA_GATE_OUT"/m3/*/client.log` finds no match, and `pgrep -f 'test/gate/bin/scratch'` printed nothing in the run.
- [ ] In each run of record with `result: "pass"`, `calls` equals the count of `start` lines in the cut of that run, and the server log has the check entry of the task.
- [ ] `ls ~/.config/lba/` shows no `accounts.md` that the run made: the list before the run equals the list after it.
- [ ] `test/acceptance/M3.md` has the section "Real profile" with the table, the build line with no `-tags=lbatest`, the line on the prompt, the line that the site answer was removed, and the absolute path of the evidence folder.
- [ ] No file of the PR and no line of the report has a URL, a title, or a text of a page outside `test/pages/`.
- [ ] `git diff --stat m3...HEAD -- extension internal cmd` is empty. The change adds no test (spec 10.1, rule 4). `make test-fast` passes.

## Test strategy
No new test (spec 10.1, rule 4): the flag is harness code. The dry run and the three refusal commands find a fault of the flag with no Chrome. The live run is gate step G-C, and the person is its witness.

---

## C2. Title: `P13-lba-m3: The spec and the documents: the pass bars with a date, the corrections from the spikes, docs/DEV_SETUP.md, and CLAUDE.md`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md). Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Work from the branch that `project-orc` gives. Its base is `m3`. M3 has no feature flags.

The spec lines in this issue are those of `origin/project/12` at 059a030. #A0 records the lines on `main`. The lines of `CLAUDE.md` and of `docs/DEV_SETUP.md` move when the docs issue of M2.2 merges, so find each text by its heading.

After G-A, G-B, and G-C, three kinds of text are old. (1) The spec says for T8 and for T23 "Set the pass bar after the first run", and the first run is done. (2) Three client facts in the spec come from a code read or from the stand-in, and the spikes #A1 and #A2 measured them on real clients: the progress token, the name collision, and the Claude Code time limits. (3) `docs/DEV_SETUP.md` marks its client entries "unverified on `lba`", and `CLAUDE.md` says that M3 does not exist yet.

Each new fact gets the mark "verified", the date, and its record, as the spec does. A fact that no run shows keeps "unverified".

Goal: The spec has the pass bars with a date and the measured client facts, and each document describes the M3 harness, so that a reader on a new clone gets no stand-in fact as current.

## Use cases served
See the epic.
- UC21: the pass bars are set and go into the spec with a date.

## Scope
**In:**
- Spec section 10: the pass bars of T8 and of T23, and the T25 record with two real clients. Section 13, item 3: the result line of M3.
- The three corrections from `test/acceptance/m3/spikes.md`.
- `docs/DEV_SETUP.md`: the client entries for Claude Code and for Hermes.
- `CLAUDE.md`: the state of the project, the command list, and the milestone line.
- `test/README.md`: the M3 tools, pages, task files, and targets.

**Out:**
- The spec lines of the four values (#B6).
- The record `test/acceptance/M3.md` (#A7, #B5, #C1, #C3). The spike record (#A1, #A2).
- The findings and the scope list for M4 (#C3).
- `SPEC_SUMMARY.html`. It stays as it is: a stale summary of draft 0.1.
- The M1, M2.1, and M2.2 plans and records. They stay as records.

## Concrete changes
- `BROWSER_AGENT_SPEC.md`, section 10, the list "First pass bars" (`:272-274`):
  - The T8 line (`:273`): add at its end "Record (`<date>`, gate steps G-A and G-C of M3, `test/acceptance/M3.md`, verified): `<the measured rate, calls, and loops of each of the 4 cells>`. Pass bars, set on `<date>`: {{decision:t8_pass_bars}}." Keep the stand-in text before it, because it is the record of the first bars.
  - A new line for T23 after it: "T23 (first run `<date>`, gate step G-B of M3, `test/acceptance/M3.md`, verified): `<the rate of each cell, and the count of each cause>`. Pass bars, set on `<date>`: {{decision:t23_pass_bars}}."
  - The T25 line (`:274`) ends with "The download pause and the two-client case have no stand-in number." Add the result of the 5 pass conditions with Hermes and Claude Code, from the table "T25" of the report.
  - The rows of T8 (`:252`) and of T23 (`:268`) say "Set the pass bar after the first run." Add to each: "Set on `<date>`, see the pass bars below."
  - The spec has the harder set as "the next step" (`:273`). Add one sentence with the result of the harder set and the place of its table.
- Section 13, item 3 (`:489`): add "Result (`<date>`): `test/acceptance/M3.md`. LBA has no client-specific code: `git diff --stat <merge base>...m3 -- extension internal cmd` shows only the constants of the four values."
- The progress token. Three places say that Hermes sends no token, from a code read: `:116` (section 6, item 1.2, the note of 2026-11-05), `:707` (17.1, Bind, item 8), and `:1338` (17.4, The wait, item 1). The research found a code read that says the opposite (contradiction C2 of `docs/M3_RESEARCH_NOTES.md`). Write what the spike of #A1 measured for Hermes `ae2a81c` and what the spike of #A2 measured for Claude Code, each with "verified `<date>`, `test/acceptance/m3/spikes.md`". If Hermes sends a token, the sentence "the join and the kept answer cover its retry" at `:1338` stays as the rule for a client with no token, and Hermes is no more its example.
- The name collision, `:314` (section 11, "Hermes as a client"). The text says that Hermes drops an MCP tool whose name a built-in toolset owns, and it ends with "unverified" for `browser_status` and `browser_launch`. Add the dated result of #A1 and of #A6: the names that the model got in each client, and if a tool was dropped. Keep the stand-in sentence, with its date, as the record of the older Hermes revision. Remove "must be checked ... in M3", because the check is done.
- The Claude Code time limits, `:116`. The text has "about 28 hours by default (`MCP_TOOL_TIMEOUT`)" and an abort after 1,800 seconds with no response and no progress, and it says "are not reconciled". Write what #A2 recorded: the name of each limit, its value, and which one ended a silent call. If #A2 did not measure one of the two, that number keeps its old mark, and the sentence "not reconciled" stays for it.
- For each correction: do not delete a dated record. Add a dated line after it, as the spec does at `:118` ("Decision of 2026-11-23 ...").
- `docs/DEV_SETUP.md`, "MCP client entry":
  - Claude Code. The line "No run of this entry with `lba` is recorded yet." (`:125`) is old, because #C1 ran the entry. Keep the entry `claude mcp add --scope user lba -- "$PWD/lba" mcp`, and write "verified `<date>`, `test/acceptance/M3.md`, section Real profile": step 7 of the person in #C1 called `browser_status` through it. If that section has no audit line pair for the entry, the sentence "No run of this entry with `lba` is recorded yet." stays, and the PR says so. Below it, add the headless form that #A2 ran (`--mcp-config` with `--strict-mcp-config`), with "verified `<date>`, `test/acceptance/m3/spikes.md`", and the tool permission pattern that the spike found for a headless run. The two forms have two records: do not cite #A2 for the `claude mcp add` entry.
  - "### Hermes" (`:143-161`). The first paragraph (`:145`) says "unverified on `lba`" three times. Write the config that #A1 ran on `ae2a81c`: the keys under `mcp_servers`, the form of `args`, and the toolset list of the one-shot command. State the client name that Hermes reports in `initialize` (fact H3), and what `--client-name hermes` does (`:153`). Say that each run of M3 passed `--client-name <cell>`. The research read `hermes-agent` as the reported name, with no run.
  - The line on the built-in `browser` toolset (`:159`): write the result of the name compare, as in spec `:314`.
  - Add the two modes of Hermes: `deferred` (the default) and `eager` (`tools.tool_search.enabled: off`), with the measured size of the tool list for each from #A6.
  - Add a short part "Claude Code with a local model": the result of the spike for the cell `claude-qwen` (D16), or "not possible" with the cause.
- `CLAUDE.md`:
  - "State of the project": M3 is done on the branch `m3` (GitHub project P13). It added a harness in `test/` and changed only constants in `extension/`. Name the report `test/acceptance/M3.md` and the next part, M4. Keep each M2.2 fact that the docs issue of M2.2 wrote.
  - "Commands": add `make m3-base`, `make acceptance-m3-rows` (the rows with no model of #A3, #B1, #B2, and #CC6), `make acceptance-m3-a` (G-A), `make acceptance-m3-b` (G-B), and `make acceptance-m3-c` (G-C, in the real profile, with the person). Say that `GATE_DRY_RUN=1` with each starts no Chrome, no client, and no model call. Say that G-A, G-B, and the client runs are for the remote Mac (D13), and that G-C touches the real profile. Say that gate step G-R has no target of its own: it runs the gate targets of M1, M2.1, and M2.2 again after a changed constant. Say that each gate step run of M3 starts with a new, empty `LBA_GATE_OUT` under `~/lba-gate-evidence/m3/`, and that one live run at a time runs on the remote Mac.
  - The line "The spec cites a `REPORT.md` (Hermes tests) that is not in this directory." stays. M3 does not use that file (plan 4.3).
  - "Milestones and acceptance tests": M3 ran T8, T9, T23, and T25 with two real clients.
- `test/README.md`: #A3, #A4, and #A5 write the parts on their own tools. Read each against the merged code, and correct what differs. Then add what no issue wrote: the rows of the table "Tools" for `test/gate/clientrun`, `test/gate/auditcount`, `test/pages/m3/`, `test/acceptance/m3/tasks/`, `test/acceptance/m3/clients/`, and `test/acceptance/m3/rows/`; the five M3 targets; the run folder `$LBA_GATE_OUT/m3/<run_id>/` with its files (`record.json`, `audit.jsonl`, `client.log`, `lba-out.jsonl`, `endpoint.log`, `server.log`, `tools.json`, `answers.jsonl`, and `measures.json`) and its folders `home/` and `work/`; the list file `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json` with the flag `--resume`, and `session.json` with the verb `clean`; the flag `--real-profile` with its seven rules and its daemon check; and the note that `make acceptance-m3-rows` writes to `$LBA_GATE_OUT/M3-rows.md` and `m3-rows/`, through the flags `--record` and `--evidence` of `gaterun` (#A3).

## Blocked by
- #A0
- #C1

## Rollout order
Wave 13 of the M3 order in the epic (plan 7.2), beside #C3. This issue has no live run.

## Proves
Proves: UC21

## Acceptance criteria
- [ ] No `{{decision:` marker is left: `rg -n '\{\{decision:' BROWSER_AGENT_SPEC.md CLAUDE.md docs/DEV_SETUP.md test/README.md` returns 0 matches. The two bar markers are in this issue and in no other issue (ruling R2). Their values equal the lines "Answer of the person" of `test/acceptance/M3.md` that the orchestrator wrote after G-A (#A7) and after G-B (#B5). If a line is blank, the issue halts and asks.
- [ ] Spec section 10 has a dated pass bar for T8 and for T23, and each equals the answer of the person in `test/acceptance/M3.md`. `rg -n 'Pass bars, set on' BROWSER_AGENT_SPEC.md` returns 2 matches.
- [ ] `rg -n 'must be checked against the built-in toolset names of each client in M3' BROWSER_AGENT_SPEC.md` returns 0 matches.
- [ ] Each of the three corrections has a line with "verified", a date, and `test/acceptance/m3/spikes.md`: `rg -n 'm3/spikes.md' BROWSER_AGENT_SPEC.md` returns 3 matches or more. Each old dated record is still in the file.
- [ ] `rg -n 'No run of this entry with .lba. is recorded yet|They are unverified on .lba.' docs/DEV_SETUP.md` returns 0 matches, and the `claude mcp add` entry cites the section "Real profile" of `test/acceptance/M3.md`, which has the audit line pair of the call through that entry (#C1). The headless form cites `test/acceptance/m3/spikes.md`.
- [ ] `docs/DEV_SETUP.md` names the two modes `eager` and `deferred`, the Hermes revision `ae2a81c`, and the result for the cell `claude-qwen`.
- [ ] `CLAUDE.md` names `make m3-base`, `make acceptance-m3-rows`, `make acceptance-m3-a`, `make acceptance-m3-b`, `make acceptance-m3-c`, and `test/acceptance/M3.md`. No file names `acceptance-m3-values`. Each named target is in the `Makefile`: `make -n <target>` exits 0 for each.
- [ ] `test/README.md` names `clientrun`, `auditcount`, `test/pages/m3/`, `test/acceptance/m3/tasks/`, and `--real-profile`.
- [ ] Each fact that no run or source shows is marked "unverified" or "from general knowledge". The PR text lists each such fact.
- [ ] `git diff --stat m3...HEAD` shows no change of `SPEC_SUMMARY.html`, of `extension/`, of `internal/`, and of `cmd/`.
- [ ] `make test` passes one time, because tests of `cmd/lba` read files of the repository root.

## Test strategy
Docs only. No new test. The `rg` commands above are the check, and one read of each changed spec line against `test/acceptance/M3.md` and `test/acceptance/m3/spikes.md`.

---

## C3. Title: `P13-lba-m3: The findings: one issue for each LBA defect and each missing action, and the scope list for M4`

## Context
Project: LBA M3, client and model conformance (board P13). Spec: [`BROWSER_AGENT_SPEC.md`](https://github.com/cleotev/browser_agent/blob/m3/BROWSER_AGENT_SPEC.md). Plan: [`docs/M3_PROJECT_PLAN.md`](https://github.com/cleotev/browser_agent/blob/m3/docs/M3_PROJECT_PLAN.md). Epic: #E. Work from the branch that `project-orc` gives. Its base is `m3`. M3 has no feature flags.

M3 measures and does not fix (plan 2.6): #B6 changes four values, and each other fault of LBA that a run showed stays in the code. The records of G-A, G-B, and G-C have these faults in their failure tables. This issue turns each one into a GitHub issue, so that M4 gets its extra scope and no fault is lost in a table.

The rule of the project holds for each proposed fix: LBA has no client-specific code. A fault that only a client-specific change can fix is not an LBA issue. It is a limit of that client, and the report records it.

Goal: Each row of each failure table of `test/acceptance/M3.md` has an issue link or a stated reason for no issue, and the report has one list of the scope for M4.

## Use cases served
See the epic.
- UC22: each LBA defect and each missing action from the runs becomes an issue, so that M4 gets its extra scope. No fix adds client-specific code.

## Scope
**In:**
- One GitHub issue for each LBA defect and for each missing action, on the board P13, with the label `m3-finding`.
- The column "Issue" in each failure table of `test/acceptance/M3.md`.
- The sections "Client limits", "Deferred M2.1 features", and "Scope for M4" of `test/acceptance/M3.md`.

**Out:**
- A fix of a finding. Each fix is the work of the milestone that the finding names.
- The four values (#B6). The pass bars and the spec text (#C2).
- A new run. This issue reads records and starts no client, no model, and no Chrome.

## Concrete changes
- The sources: the table "Tool names and tool size" of #A6, the tables "T8" and "T9" of #A7, "T23 failures", "Harder set", "T25", and "Measured values" of #B5, "Value rows" of #CC6 with its part "G-R", and "Real profile" of #C1. Add the column "Issue" to each table that has a failed row.
- The table "Tool names and tool size". A row counts as a failed row when it has a dropped tool, a bare name match or a sent name match that is not `0`, "Under 3,000" with `no`, or `not captured` in the eager mode. #A6 records these and names this issue as their reader.
- The raw evidence is in the folders that the head of `test/acceptance/M3.md` names, under `~/lba-gate-evidence/m3/` on the remote Mac (#A7). They stay until this issue closes. This issue reads the audit lines of a finding from the run folder of a run of record. After this issue closes, the person can remove the folders.
- The class of each failed row. Each row gets one of these:

| Class | When | What the row gets |
|---|---|---|
| A missing action | The `cause` is `missing_action`. | The link of the issue for that action. One issue for each action, also when several tasks need it. |
| An LBA defect | The audit lines or the result show a wrong result of LBA: a wrong code, a click with no effect, a `page_changed` miss, a wrong item, a prompt that did not show, or a fault of a T25 condition. | The link of the issue for that defect. One issue for each defect, also when several rows show it. |
| A model error | The `cause` is `model_error`, and the audit lines show a correct result of LBA for each call. | The words "model error, no issue". |
| A step for the user | The `cause` is `user_step`, and the run ended in `hand_over` as the task wants. | The words "a step for the user, no issue". |
| A client limit | Only a change for one client can fix it. For example, a client stops a call before LBA gets it (`client_stopped`). | The words "client limit", and one line in the section "Client limits". No issue. |
| A tool list finding | A row of "Tool names and tool size" with a dropped tool, a name match, "Under 3,000" with `no`, or `not captured` in the eager mode. | The link of an issue, when a change of an LBA tool name or of an LBA tool schema can fix it for each client (for example a smaller schema). Else the words "client limit", with one line in the section "Client limits". |

- A row with `model_error` needs a read of its audit file before it gets "model error, no issue". If a wrong or unclear result of LBA led the model to the error (for example a fix text that names the wrong field), the row is an LBA defect.
- The body of a finding issue, in this order: the title `M3 finding: <one line>`; "Found in" with the task id, the cell, the run id, and the gate step; "What happened" in two or three sentences; "Audit lines", the `start` and the `end` lines of the calls that show it, from `audit.jsonl` of the run folder; "Expected"; "Proposed milestone" (M4, M5, or "a fix before M4") with one reason; and "Client-specific code: none". 
- The audit lines in an issue. The daemon masks each text argument (spec 17.1, Audit mask, `:858`), and each run of M3 is on the local test pages. Copy only lines of the run folders of M3. Copy no line of another audit file, and copy no page content of a real site. If a line has a URL that is not a loopback URL, leave the line out and say so.
- The commands. Make the label one time. Then, for each finding:

```sh
gh label create m3-finding --repo cleotev/browser_agent --description "A defect or a missing action that an M3 run showed"
gh issue create --repo cleotev/browser_agent --label m3-finding --title "M3 finding: <one line>" --body-file <file>
gh project item-add 13 --owner cleotev --url <the issue URL>
```

- Before a new issue, search for an open issue of the same fault: `gh issue list --repo cleotev/browser_agent --state open --search "<key words>"`. If one exists, link it in the row and add the M3 evidence as a comment. Then it gets the label too.
- The known missing actions (plan 2.6 and D6, D23). Each gets one issue, if the run showed the failure: `file_upload`, `clipboard`, `downloads_list`, and the date picker of the harder set. The spec has the first three as P1 tools of M4 (section 13, item 4, `:490`). If the M4 plan already has an issue for one, link that issue.
- `test/acceptance/M3.md`, the section "Client limits": one line for each limit, with the client, the client version, the task id, and what the client did.
- `test/acceptance/M3.md`, the section "Deferred M2.1 features" (D25). M3 does not build them. The two sources do not have the same list, so the section has each feature one time, with its source and one line of evidence from the M3 runs for or against it:

| Feature | Source |
|---|---|
| The link URL on `read_page` items | `docs/M2.1_PROJECT_PLAN.md:357` and `docs/M2.1_REVIEW_NOTES.md:1187` |
| An echo of the target in the `act` result | Both |
| A snapshot diff | `docs/M2.1_PROJECT_PLAN.md:357` |
| A page-level wait for a network idle | `docs/M2.1_PROJECT_PLAN.md:357` |
| `wait_for` until a text is gone or an element is hidden | `docs/M2.1_REVIEW_NOTES.md:1187` |
| A screenshot of a region, or a zoom | `docs/M2.1_REVIEW_NOTES.md:1187` |
| A hash of role, name, and value for the quiet wait | `docs/M2.1_PROJECT_PLAN.md:356`, with the count of `page_changed` misses from "Measured values" |
| The form helpers, with `form_fill` | `docs/M2.1_PROJECT_PLAN.md:357`. Already for M4. |

- `test/acceptance/M3.md`, the section "Scope for M4": one list with three parts. (1) The missing actions, each with its issue link and the count of tasks that failed for it. (2) The LBA defects, each with its issue link and its proposed milestone. (3) The deferred features, each with "build", "do not build", or "no evidence", and the reason. The person decides the scope of M4 from this list. This issue proposes and does not decide.
- If no row is an LBA defect, the section says so in one sentence, and the list has the missing actions and the deferred features only.

## Blocked by
- #A0
- #C1

## Rollout order
Wave 13 of the M3 order in the epic (plan 7.2), beside #C2. The last issue with #C2. This issue has no live run.

## Proves
Proves: UC22

## Acceptance criteria
- [ ] Each row of each failure table of `test/acceptance/M3.md` has, in the column "Issue", an issue link, the words "model error, no issue", the words "a step for the user, no issue", or the words "client limit". No cell of the column is empty. The issue closes only then.
- [ ] The table "Tool names and tool size" has the column "Issue". Each row with a dropped tool, a name match, "Under 3,000" with `no`, or `not captured` in the eager mode has an issue link or the words "client limit". Each other row has "none".
- [ ] The evidence folders that the head of `test/acceptance/M3.md` names exist when this issue starts. If one is gone, the issue halts and asks the person.
- [ ] `gh issue list --repo cleotev/browser_agent --label m3-finding --state all --json number,title` lists each linked issue, and each one is an item of the board P13: `gh project item-list 13 --owner cleotev --format json` has its URL.
- [ ] Each finding issue has the parts "Found in", "What happened", "Audit lines", "Expected", "Proposed milestone", and "Client-specific code: none", and "Found in" names a task id, a cell, and a run id.
- [ ] Each link in the report is a markdown link with the full URL of the issue.
- [ ] No finding issue and no line of the report has page content, a URL, or a title of a site that is not a loopback test page. No line comes from an audit file outside the run folders of M3.
- [ ] No finding proposes a change for one client. Each such case is a line of the section "Client limits".
- [ ] Each missing action that failed a task has one issue, and each task row with `missing_action` links it.
- [ ] `rg -n '^## (Client limits|Deferred M2.1 features|Scope for M4)' test/acceptance/M3.md` returns 3 matches.
- [ ] The section "Deferred M2.1 features" has the 8 rows above, each with its source.
- [ ] The section "Scope for M4" has the three parts, and each line of parts 1 and 2 has an issue link.
- [ ] `git diff --stat m3...HEAD` shows a change of `test/acceptance/M3.md` only.

## Test strategy
No test. The issue changes one record file and files issues. The check is one read of each failure table against its column "Issue", and the two `gh` list commands above.
