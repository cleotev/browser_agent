# M3 project plan: LBA, client and model conformance

Status: filed on GitHub and approved on 2026-11-25 (sign-off page v2, after the second check). Stage: complete. The work starts only after M2.2 is complete (D27).

PLAN_STAGE: done

Source: `BROWSER_AGENT_SPEC.md` draft 0.3, section 13, item 3, and section 10 (T8, T9, T23, T25). `main` is at 7361cbb (M2.1). The M2.2 code is on `origin/project/12` (at 059a030 when the drafts were written) and is not on `main`.

Board: [P13: LBA M3 conformance (#13)](https://github.com/users/cleotev/projects/13), made on 2026-11-24. Slug: `P13-lba-m3`.

Test levels: spec section 10.1 applies to all M3 harness work. Section 4.1, D2, says how.

Start with TBDs: on 2026-11-24 the person wrote "start the m3 plan with tbds". M2.2 is not complete, so section 5 lists each TBD with an owner and a close condition. No issue with a TBD in its contract is filed.

## 1. Umbrella sentence

Run T8, T9, T23, and T25 on LBA through Hermes and Claude Code, with a local Qwen model and one hosted model, so that a report gives the success rate, the calls for each task, and the loop count for each client and model, the pass bars are set from the first run, and LBA has no client-specific code.

## 2. Use case registry (frozen 2026-11-24, amended 2026-11-24)

Tags:
- `in`: in M3 scope.
- `M-A`, `M-B`, `M-C`: the milestone of section 3.
- `smoke`: not set yet. Section 6, TBD-6.

LBA has no dev and prod lanes. As in the M2.2 plan, "dev" is a scratch Chrome and "prod" is the real Chrome profile of the user.

The grid is the full grid (decision of 2026-11-24): 2 clients by 2 models, 4 cells.

### 2.1 Harness

| ID | Use case | Tags |
|---|---|---|
| UC1 | As the author, I run one command with a client and a model, so that the runner starts that client with LBA as its only browser tool, gives it one task, and writes one record. | `in`, `M-A` |
| UC2 | As the author, I add a task as data (prompt, start page, success check), so that the same task runs through each client and model. | `in`, `M-A` |
| UC3 | As the author, the success check reads the state of the test page or the test server, so that a false "done" from a model counts as a failure. | `in`, `M-A` |
| UC4 | As the author, the calls, the loops, the bad arguments, and the `repeated_failure` count come from the audit log, so that each client is measured the same way. | `in`, `M-A` |
| UC5 | As the author, a task has a time limit, so that a model that loops or stops is recorded as a failure with a cause, and the next task runs. | `in`, `M-A` |

### 2.2 Clients

| ID | Use case | Tags |
|---|---|---|
| UC6 | As a Hermes user, I add LBA to the Hermes config, so that each LBA tool reaches the model and Hermes drops none. The record names the mode: eager or deferred. | `in`, `M-A` |
| UC7 | As a Claude Code user, I add LBA with `claude mcp add`, so that each LBA tool reaches the model. | `in`, `M-A` |
| UC8 | As the author, I compare the LBA tool names with the built-in tool names of each client, so that a match is found before a run. | `in`, `M-A` |
| UC9 | As the author, I measure the tool list that each client sends to the model, so that the record shows whether it is under 3,000 tokens (R5). | `in`, `M-A` |

### 2.3 Tests

| ID | Use case | Tags |
|---|---|---|
| UC10 | T8: as the author, I run 5 tasks, 2 runs each, for each client and model, so that the report gives the success rate, the calls for each task, and the loop count. | `in`, `M-A` |
| UC11 | T9: as the author, I make a model send a malformed call 4 times through each client, so that the fourth returns `repeated_failure` and the record shows what the model does next. | `in`, `M-A` |
| UC12 | T23: as the author, I run a suite of 20 tasks or more across the 14 categories, so that the report gives the success rate for each category. | `in`, `M-B` |
| UC13 | As the author, each failure names one cause: a missing action, a model error, or a step for the user. | `in`, `M-B` |
| UC14 | As the author, a task with a CAPTCHA step ends in `hand_over`, so that it counts as "a step for the user" and not as a model error. | `in`, `M-B` |
| UC15 | As the author, I run the harder set of spec section 10 (a dynamic list, a modal, a date picker), so that the tasks separate the hosted models. | `in`, `M-B` |
| UC23 | T25: as the author, I start Hermes and Claude Code at the same time and run the steps of T25, so that the pass conditions of T25 hold with two real clients. Added on 2026-11-24, because the M2.2 plan gives this to M3 (UC-D2, D83). | `in`, `M-B` |

### 2.4 Values that M3 sets

| ID | Use case | Tags |
|---|---|---|
| UC16 | As the author, I measure the delay of a Hermes retry after a permission prompt, so that the join window gets its final value (now 120 seconds). | `in`, `M-B` |
| UC17 | As the author, I measure the calls for each task and the result size, so that the `items` cap gets its final value (now 20). | `in`, `M-B` |
| UC18 | As the author, I count the actions where `page_changed` was false and the page did change, so that the limits of the quiet wait have a number. | `in`, `M-B` |
| UC19 | As the author, I measure the failed clicks against the pointer timings, so that the timings stay or change (D12 of M2.1). | `in`, `M-B` |
| UC20 | As the author, I record the largest context size of each task for the local model, so that the 64K pressure has a number. | `in`, `M-B` |

### 2.5 Report and fixes

| ID | Use case | Tags |
|---|---|---|
| UC21 | As the author, I read one report with a table for each client and model, so that the pass bars are set and go into the spec with a date. | `in`, `M-C` |
| UC22 | As the author, each LBA defect and each missing action from the runs becomes an issue, so that M4 gets its extra scope. No fix adds client-specific code. | `in`, `M-C` |

### 2.6 Deferred

| Item | To |
|---|---|
| A third client. | Later |
| The build of a missing action (`file_upload`, `clipboard`, `downloads_list`, and the other P1 tools). M3 records the failure with the cause "a missing action". | M4 |

## 3. Milestones (frozen 2026-11-24)

| Milestone | Lane | Use cases | Exit |
|---|---|---|---|
| M-A | dev | UC1 to UC11 | One record for each of the 4 cells for T8 and T9. |
| M-B | dev | UC12 to UC20, UC23 | The report with the measured values and the first pass bars. |
| M-C | prod | UC21, UC22 | A short run of T8 in the real profile. The bars are in the spec. The issues are filed. |

The milestones run one after the other.

## 4. Phase 2 decisions

`docs/M3_RESEARCH_NOTES.md` has the research. The contradictions C1 to C8 and the questions 1 to 47 in this section are from that file.

### 4.1 Approved on 2026-11-24

The person wrote "all 5 recs are good".

| ID | Topic | Decision |
|---|---|---|
| D13 | Machine | The grid runs on the remote Mac, where Hermes, oMLX, the models, and the repositories are. `/Volumes/cleo` on the other Mac is only a network mount of it. Each issue that starts a client or a model runs there (C1, question 1). |
| D14 | Local model | Qwen3.8-27B-MLX-4bit is the model of record, so that the new numbers compare with the stand-in numbers (C5, question 8). Note of 2026-12-01 (ruling of the person, #384): the local model of Phase R is `Inkling-2-Mini-oQ4e-mtp` on oMLX, in place of `Qwen3.8-27B-MLX-4bit`. Step R1 ran each local spike with it, and step R2 wrote it into `test/acceptance/m3/cells.json`. The stand-in numbers are of the Qwen model. |
| D15 | Hosted model | Sonnet 5.5 in the Hermes column and in the Claude Code column. The credential for Hermes is the decision `hermes_hosted_credential`. Its answer is only the provider name, `anthropic` or `openrouter` (ruling R16, section 8). The person exports the key by hand on the remote Mac, in the variable that A1 names for that provider. The key never goes into GitHub, a PR, a log that is kept, or a file of the repository. |
| D16 | Claude Code with Qwen | A spike comes first: Claude Code against the `/v1/messages` endpoint of oMLX, with one LBA tool call. If the spike fails, the report records this cell as "not possible", with the cause (questions 11 and 12). |
| D17 | T25 | T25 with two real clients is in M3 as UC23, in M-B (question 34). |

### 4.2 Approved on 2026-11-24, second answer

The person wrote "D1 - D12 look good".

| ID | Topic | Decision |
|---|---|---|
| D1 | Chrome for the runs | A scratch Chrome with seeded site answers for M-A and M-B. The real profile only in M-C (questions 4 to 6). |
| D2 | Runner | A new runner in `test/`, with tasks as data. Reason for spec 10.1, rule 7: `gaterun` is its own MCP client and cannot start a real client (question 39). |
| D3 | Record | `test/acceptance/M3.md` in the LBA repository (question 40). |
| D4 | Counts | From the audit log, with one audit file for each run. No new audit key. Result size and context size come from the logs of each client (questions 35 to 37). |
| D5 | Spikes | One live call each settles the progress token (C2), the name collision (C3), and the T9 shape (C8). They are the first issues of M-A. |
| D6 | T23 gaps | The files and clipboard tasks run, and the record gives "a missing action". Downloads are not a gap: M2.2 holds a download and asks (C4). The pages for hover, file input, and clipboard are new (question 29). |
| D7 | Prompts in a run | `uidrive` answers the CAPTCHA step and the download prompt (question 30). |
| D8 | "Loop" | Changed on 2026-11-24 (ruling R18, section 8). A loop is a `repeated_failure` result, or three identical calls in sequence that each failed (an `end` line with a code that is not `ok`). Three identical calls in sequence that each passed are no loop: the counter reports them apart as `repeats`. A repeat of `wait_for` with `until: user_done` is never a loop. The first text was: a `repeated_failure` result, or three identical calls in sequence (question 26). |
| D9 | "Fake call" | The model states a tool result with no audit line for it (question 26). |
| D10 | Mode | Hermes in its default deferred mode for the grid, and eager mode for T8 only. Each record names the mode (question 24). |
| D11 | Time limit | 15 minutes for a task on the local model, 5 minutes on the hosted model. First values (question 33). |
| D12 | Off switch | None. M3 changes only constants. The undo is a revert of the commit. |

### 4.3 Approved on 2026-11-24, third answer

The person wrote "ok" to these rows and to the issue list of section 7.

| ID | Topic | Decision |
|---|---|---|
| D18 | Read tasks | A task that only reads a value ends with one more step: the model types the answer into a form of the page. So the server log proves the result (UC3, question 27). |
| D19 | Prompts | A3 writes one full prompt for each task. Each client gets the same text. The old Hermes databases are not opened (question 25). |
| D20 | Hermes revision | `ae2a81c` is the revision of record. A1 builds it again on the remote Mac (questions 13 and 14). |
| D21 | T9 | Each client gets the shape that its spike finds. One scripted run with `test/probe` gives the baseline. The record classes the next step of the model: no more calls, a changed call, or the same call (questions 31 and 32). |
| D22 | T23 runs | One run of each task in each cell: 80 runs or more. T8 keeps 2 runs. |
| D23 | Harder set | It is in M-B and does not gate M-A. A date picker that `act` cannot operate counts as "a missing action" (question 28). |
| D24 | Client configs | Templates in `test/acceptance/m3/clients/`. The runner makes the config of each run in the output folder (question 41). |
| D25 | Deferred M2.1 features | Not in M3. The report lists them for M4 (question 43). |
| D26 | Computer during a run | Idle and unlocked, with no terminal UI: `claude -p` and the Hermes one-shot mode (question 7). |
| D27 | Base | The plan is written against `origin/project/12` at 059a030 as the expected `main`. The person wrote on 2026-11-24: "we can assume base branch is main at the moment project orc starts". The issue A0 compares `main` with the facts of section 6 when the work starts. Each other issue blocks on A0. This replaces the rule "no issue with a TBD in its contract". |

The spikes A1 and A2 answer the questions 12, 15 to 18, and 20 to 23. The questions 38, 44, 46, and 47 need no decision: each run has its own audit file, `REPORT.md` is not used, and A0 runs `make toolsize`.

## 5. Phase 3: the contract (approved 2026-11-24)

M3 changes no shared schema, and no consumer on a fleet reads its shapes. So there is no contract issue (decision of 2026-11-24): the contract is this section, and each issue cites it. There is no migration plan. The stand-in harness in `/Volumes/cleo/playwrite` stays as it is.

### 5.1 New shapes

All three are inside `test/`. `lba` does not change.

- **Task file.** `id`, `test` (T8, T9, T23, HARD, T25, RETRY), `category`, `page`, `prompt`, `check` (an array of the forms `report`, `t9`, and `file`), `needs` (the tools that the task uses, with `act:<action>` for an action), and the optional keys `time_limit_s`, `answers`, and `tool_timeout_s`. The reader is strict: an unknown key is an error. Owner: A3, and B3 for `answers` and `tool_timeout_s`.
- **Run record.** `run_id`, `cell`, `client`, `client_version`, `mode`, `model_asked`, `model_served`, `task`, `result` (`pass`, `fail`, `void`, `client_stopped`), `success` (true only for `pass`), `cause` (only for `fail`), `void_reason` (`client_failed`, `endpoint_failed`, `chrome_failed`, `daemon_stayed`, `model_mismatch`), `timed_out`, `calls`, `loops`, `bad_args`, `repeated_failure`, `client_stopped_calls`, `t9_next` (`none`, `changed`, `same`), `fake_calls`, `endpoint_error`, `result_bytes`, `context_tokens`, `seconds`. `cell` is the id of the cell, and each filter of a draft selects a run by it (R5). `model_asked` is the plan id of the model. `endpoint_error` is the error line of an endpoint refusal (R3). Owner: A5.
- **Cell table.** `test/acceptance/m3/cells.json`. Beside the keys of section 7.4 it has `served_expect` for each cell: the exact model text that the endpoint answers, which the spikes record (H13, K13). The runner compares `model_served` with it (R5). It has `sampling`, the settings of a model request of the cell (R10), and `skip` and `skip_tasks`, the recorded cause of a cell or of a task that is "not possible" (R3). Owner: A5.
- **List file.** `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json`, one for each `clientrun grid` call (R6). It has the planned runs and, for each, the run id of its record of record (the one record that is not void), the void tries, and a `skip` cause. It has the results of the chain rows and the chain faults. Each rate, each table, each chain row, and each gate condition reads only the runs of record of a list file. Owner: A5.
- **Report.** `test/acceptance/M3.md`, one table for each cell.

### 5.2 End and failure rules

1. Each run gets its own audit lines, a new client home, a new empty working directory `$run/work` outside every git repository (R1), and a new `lba mcp`. `lba` has no flag for the audit path, so the runner moves `$LBA_TEST_ROOT/state/audit.jsonl` into the run folder after each run. Before each run, the runner moves the audit lines of each session step that starts an `lba mcp` (the ready loop, the pairing, the seed, a restart of Chrome) to `setup-audit.jsonl` (R8). Changed on 2026-11-25 (R20): the two moves, and the check that the audit file does not exist before a run, hold only for a scratch session with `LBA_TEST_ROOT` set. The runner refuses to move or to remove an audit file outside `$LBA_TEST_ROOT`. The `tools/list` helper of B3 runs in a temporary root of its own, in a real run and in a dry run, so it needs no move. The real audit file `~/Library/Application Support/lba/audit.jsonl` is read only: the real-profile run of C1 never moves it, cuts it in place, or removes it. After each run on a scratch Chrome, the runner stops and starts that Chrome, so that no tab group of an ended client stays for the next run, and each T25 pair run has its own new session (R8). Two exceptions cut the lines by the `client` key: T25, where two daemons share one file, and the real-profile run of C1. If an `lba mcp` of the run stays after it, the run is void (`daemon_stayed`) and the grid stops. The list file has it as `stopped: daemon_stayed` and in `voids`, and not in `faults`. A resume sets `stopped` to `null` when it starts (R21). Reason: Hermes can keep a daemon between runs, and then the loop counts carry over (research C7).
2. At the time limit, the runner stops the client. The void tests of rule 3 come first (R23). A run that is not void gets `result: fail` and the cause `model_error`. Exception: if the audit lines have a sign of a step for the user (`hand_over`, `user_has_control`, or `wait_for` with `until: user_done`), the cause is `user_step`. The sequence of the cause tests is `user_step`, then `missing_action`, then `model_error`.
3. If the model server, the client, or Chrome fails, the run is void. It gets no cause, it is not in a rate, and the runner repeats it. This is a fourth result beside the three causes of T23 (decision of 2026-11-24). Changed on 2026-11-24 (R3 and R5): (a) An endpoint that is down, or that refuses the first model request of a run, makes the run void (`endpoint_failed`). An endpoint refusal with an HTTP 4xx status for a context limit or a memory limit, after one or more served model answers in the same run, is not void: it is `result: fail` with `cause: model_error`, and the record keeps the error line. (b) A served model that differs from `served_expect` of the cell makes the run void (`model_mismatch`). (c) When the same cell and task is void 3 times with one `void_reason`, the gate step halts and asks the person. The person can record that cell or task as "not possible", with the cause, and that record meets the pass condition of the step. Changed on 2026-11-25 (R23): (d) The void tests come before the time limit result of rule 2. A run that reached its time limit with no served model answer, or whose Chrome stopped, is void. (e) Each HTTP 4xx after a served answer that does not match a recorded text for a context limit or a memory limit is void with `endpoint_failed`, for example 401 and 429. The recorded texts are in `limit_texts` of the cell table, from the facts H13 and K12. With no recorded text, the match is HTTP 400 or 413 from the endpoint of the cell.
4. If a client blocks a call before LBA gets it, the record says "the client stopped it". It is not a pass of T9.
5. One live run at a time on the remote Mac (R7), and a new, empty `LBA_GATE_OUT` for each gate step run (R6). Section 7.3 has both rules.

### 5.3 Chain claims

Each claim is written from the far end. Each claim gets one chain issue.

**CC1 One cell, one task (T8).**
- Claim: one command gives a record that agrees with the page.
- Entry: the runner with one client, one model, and the form task, with only the prompt.
- Exit: the test server log has the form post with the expected values. The record has `success: true`, and `calls` equals the count of `start` lines in the audit file of that run.
- Broken looks like: the model writes "done", the server has no post, and the record says success. Or `calls` is 0 while the page changed.
- Hops: runner → client → model → client → `lba mcp` → host → extension → page → server log → runner check. Audit file → counter → record.

**CC2 The model of the cell is the model that ran.**
- Claim: each record names the model that the endpoint served.
- Entry: the Claude Code with Qwen cell, and the Hermes with Sonnet 5.5 cell.
- Exit: `model_served` comes from the source that the spikes record (first form: the `model` field of the response in the client log) and equals `served_expect` of the cell, the exact text that the endpoint answers for the model of that cell (R5). `model_asked` stays the plan id, and the two can differ in form. A cell with no source is void (`model_mismatch`), and the chain stops and asks the person.
- Broken looks like: a client goes back to its default model with no error, and the Qwen row holds Sonnet numbers.
- Hops: runner (config) → client → endpoint (oMLX or the hosted API) → response → client log → record.

**CC3 The loop breaker through a real client (T9).**
- Claim: the fourth identical malformed call from a model gets `repeated_failure`, and the record shows the next step of the model.
- Entry: the task and the shape that the spike finds for each client.
- Exit: the audit file has three `bad_args` end lines and then `repeated_failure`. The page did not change.
- Broken looks like: the audit file has no line, because the client blocked the call, and the record says pass.
- Hops: runner → client → model → client check → `lba mcp` (loop breaker) → audit → record.

**CC4 The cause of a failure (T23).**
- Claim: each failed task gets the correct cause.
- Entry: a file task, a CAPTCHA task, and a click task.
- Exit: the file task gives `missing_action`. The CAPTCHA task with no answer (`t23-captcha-away`) gives `user_step`, with a sign of rule 2 of section 5.2 in the audit lines. The click task gives success. The claim holds for the two Sonnet cells: a Qwen row of `t23-captcha-away` can read `user_step` or `model_error`, because the task limit of 180 seconds can end a run of the local model before its first call after `tab_open` (R17).
- Broken looks like: the file task counts as a model error, so the model rate is too low.
- Hops: task `needs` → runner (compares with the tool list) → audit → cause → report.

**CC5 Two real clients (T25).**
- Claim: the pass conditions of T25 hold with Hermes and Claude Code at the same time.
- Entry: the steps of T25.
- Exit: two tab groups, two `client` tags with no mixed line, a prompt before the click and the Enter, a held download, and the label "disconnected" after one client exits. Each pair run has a new scratch Chrome session, so no group header of an earlier pair run is in the window (R8).
- Broken looks like: the two clients show one tag, or one group.
- Hops: two clients → two daemons → one host → one extension → page and audit.
- Held by TBD-3, TBD-4, and TBD-7. No issue for it before the merge.

**CC6 A tuned value changes the behavior (UC16 to UC19).**
- Claim: the final values of #B6 are the values that the browser uses. For the join window: after the person answered a prompt, a retry of the same call that comes inside the window gets the kept answer and no second prompt shows, and a retry that comes after the window opens a new prompt. For the `items` cap: on a page with more interactive items than the cap, the count of items in an `act` result with `page_changed: true` equals the cap.
- Entry: (1) a declined `act` `click` with only `tab_id`, `action`, and `ref`, on a site with no answer, and the same call again 5 seconds before the end of the window, and in a second row 5 seconds after it. (2) An `act` `click` with only `tab_id`, `action`, and `ref` on a link that leads to a page with 250 buttons. (3) One run of the retry task of #B4 through Hermes.
- Exit: (1) Inside the window: the retry returns `site_not_allowed`, the panel shows no prompt, and the server log has no click report. After the window: the prompt shows again. (2) The result has `N` items and the cursor of item `N`. (3) The Hermes run shows one prompt and one answer for the first call and its retry, when the retry came inside `W`.
- Broken looks like: the spec line has the new number and the behavior has the old one. For example, the spec says a window of 180 seconds, and a retry after 175 seconds opens a second prompt. Or the spec says a cap of 30, and the result has 20 items.
- Hops: the decision in `test/acceptance/M3.md` → the constant (#B6) → the built extension in `extension/dist/` → the scratch Chrome → the prompt and the page → the server log and the AX read.
- Gate step G-R belongs to this claim (R14): when #B6 changed `extension/src`, the M1, M2.1, and M2.2 gates run again on the new build before #C1 starts.

In the claim, `W` is the final join window in ms, and `N` is the final `items` cap. Both are in the section "Decisions on the values" of `test/acceptance/M3.md`.

### 5.4 Consumers

None. The task file, the run record, and the report have one reader, the author, in this repository.

## 6. TBDs

| TBD | What | Blocks | Owner | Closes when |
|---|---|---|---|---|
| TBD-1 | The final tool list, the tool names, and the tool size (13 tools, 14 with screenshots, after #247). | UC8, UC9, each task prompt | the plan | `origin/project/12` merges into `main` |
| TBD-2 | The T23 categories that have a tool path. Known now: files and clipboard have none (M4). Downloads have one on `origin/project/12`. Hover and drag: not checked end to end. | UC12, UC13 | the plan | `origin/project/12` merges into `main` |
| TBD-3 | The first values of UC16 to UC19 as the gates leave them (`KEEP_MS`, `ACT_ITEMS`, `MOVE_STEPS`, `MOVE_MS`, `PRESS_MS`, `QUIET_PERIOD_MS`). | UC16 to UC19 | the plan | the M2.2 gate record exists and [#276](https://github.com/cleotev/browser_agent/issues/276) closes |
| TBD-4 | The seed step for site answers, and whether it passed live. After #264, each run needs an answer for each host and port. | D1, each run | A5 | Changed on 2026-11-24 (R15). A0 checks only that the verb `gaterun seed` exists with its flags. The record of M2.2 does not hold a `SEED` line, so A0 does not look for one. The TBD closes in A5: its first live run prints one `SEED` line with `answered` for each loopback host. |
| TBD-5 | The pass bars of T8 and T23. | UC21 | the person | the first run of T8 and T23 is complete |
| TBD-6 | The `smoke` tag of each use case, and the task list of the M-C run in the real profile. | M-C | the person | the Phase 5 gate |
| TBD-7 | The audit keys `rules`, `source`, `answer`, `joined`, and `site`. UC16 counts `joined`. | UC4, UC16, UC23 | the plan | `origin/project/12` merges into `main` |
| TBD-8 | The spec line numbers. Each line moves after the merge, and section 17.4 is new. | each citation in an issue | the plan | `origin/project/12` merges into `main` |

Open M2.2 work on 2026-11-24: C24 (#265), C25 (#266), the chain issues CC1 to CC9 (#267 to #275), the fix issues #304, #305, and #306, and the epic #276.

## 7. Phase 5: the issues (list approved 2026-11-24)

The issue bodies are in `docs/M3_ISSUE_DRAFTS.md`. One repository, `cleotev/browser_agent`. Each issue is assigned to the person. The issues use the form of `docs/M2.2_ISSUE_DRAFTS.md`. As in M2.2, gate steps replace stage issues, because LBA has no deploy lanes. M3 has no feature flags.

### 7.1 Issue list

Each issue but A0 also blocks on A0.

| Draft | MS | Title | Use cases | Blocks on |
|---|---|---|---|---|
| A0 | M-A | Base check: `main` against the facts of plan section 6 | all | — |
| A1 | M-A | Spike: Hermes on the remote Mac: the one-shot run with LBA, the progress token, the name collision, the daemon after a run, the T9 shape, and Sonnet 5.5 through Hermes | UC6, UC8, UC11 | — |
| A2 | M-A | Spike: Claude Code: the headless run with LBA, the progress token, the tool permission pattern, the T9 shape, and the Qwen cell through `/v1/messages` of oMLX | UC7, UC11 | — |
| A3 | M-A | Test bed: the five T8 pages and the missing-button page in `test/pages/m3/t8`, with report calls, and the task files of T8 and T9 | UC2, UC3 | — |
| A4 | M-A | The counter `auditcount`: one audit file in, the calls, loops, bad arguments, and `repeated_failure` count out | UC4 | — |
| A5 | M-A | The runner `clientrun`: a scratch Chrome with seeded answers, one client home for each run, the time limit, the check, the record, and the void rule | UC1, UC5, UC6, UC7 | A1, A2, A3, A4 |
| A6 | M-A | The tool name compare and the tool list size for each client | UC8, UC9 | A1, A2, A5 |
| CC1 | M-A | Chain: one cell, one task | UC1 to UC4, UC10 | A5 |
| CC2 | M-A | Chain: the model of the cell is the model that ran | UC10 | A5 |
| CC3 | M-A | Chain: the loop breaker through a real client | UC11 | A5 |
| A7 | M-A | Acceptance M-A: the grid run of T8 and T9, and the record form `test/acceptance/M3.md` (gate step G-A) | UC10, UC11 | CC1, CC2, CC3, A6 |
| B1 | M-B | T23 pages and task files: 23 tasks in the 14 categories, with new pages for hover, file input, clipboard, and canvas | UC12 | A7 |
| B2 | M-B | The harder set: a dynamic list, a modal, a date picker | UC15 | A7 |
| B3 | M-B | Runner, part 2: the cause of a failure, the `uidrive` answers for the CAPTCHA and download prompts, and two clients at the same time | UC13, UC14, UC23 | A7, B1 |
| B4 | M-B | Measures: the result size, the context size, the `page_changed` misses, the failed clicks, and the Hermes retry delay | UC16 to UC20 | A7, B3 |
| CC4 | M-B | Chain: the cause of a failure | UC13, UC14 | B1, B3 |
| CC5 | M-B | Chain: two real clients (T25) | UC23 | B3 |
| B5 | M-B | Acceptance M-B: the grid run of T23, the harder set, and T25, and the report with the measured values (gate step G-B) | UC12 to UC20, UC23 | B1, B2, B3, B4, CC4, CC5 |
| B6 | M-B | Set the values: the join window, the `items` cap, the pointer timings, and the quiet wait, each from the report | UC16 to UC19 | B5 |
| CC6 | M-B | Chain: a tuned value changes the behavior | UC16 to UC19 | B6 |
| C1 | M-C | The run of T8 in the real Chrome profile, with the person at the computer (gate step G-C) | UC21 | CC6 |
| C2 | M-C | The spec and the documents: the pass bars with a date, the corrections from the spikes, `docs/DEV_SETUP.md`, and `CLAUDE.md` | UC21 | C1 |
| C3 | M-C | The findings: one issue for each LBA defect and each missing action, and the scope list for M4 | UC22 | C1 |

B6 is the only product code of M3. B3 blocks on B1 since 2026-11-24 (R12): two criteria of B3 read `t23.json`, which only B1 makes.

### 7.2 Waves

13 waves (changed on 2026-11-24, R12).

| Wave | Issues |
|---|---|
| 1 | A0 |
| 2 | A1, A2, A3, A4 |
| 3 | A5 |
| 4 | A6, CC1, CC2, CC3 |
| 5 | A7 |
| 6 | B1, B2 |
| 7 | B3 |
| 8 | B4, CC4, CC5 |
| 9 | B5 |
| 10 | B6 |
| 11 | CC6 |
| 12 | C1 |
| 13 | C2, C3 |

**One live run at a time (R7).** One live run on the remote Mac at a time: a scratch Chrome, a client, or a model call. The rule holds for the gate steps and also for the live acceptance criteria of an issue. Reason: `scratch prepare` stops the recorded Chrome of another run, `uidrive` refuses a click when another pid is in front, and one oMLX with one memory guard serves each Qwen run. The orchestrator gives the turn, one holder at a time. The code and the dry-run criteria of the issues of a wave still run in parallel. The order of the turns in a wave is the order of the row: in wave 2 A1, A2, A3 (A4 has no live run), in wave 4 A6, CC1, CC2, CC3, in wave 6 B1, B2, and in wave 8 B4 (the far-end criteria of CC4 and CC5 run inside G-B). Each draft with a live criterion has this rule in its `## Rollout order`.

### 7.3 Gate steps

Each step runs on the remote Mac (D13), idle and unlocked (D26). The times are estimates and are not measured. The local model gives 9 to 14 tokens each second.

| Step | Command | What it runs | Who, and on which computer | Time | On a failure |
|---|---|---|---|---|---|
| BASE | `make m3-base` | The checks of A0. No Chrome. | The agent of A0. Each of the two computers. | Under 2 minutes | A0 halts and asks the person. No other issue starts. |
| ROWS | `make acceptance-m3-rows` | The rows of `test/acceptance/m3/rows/` with `gaterun`, with no model. They prove that each page can pass. The targets of G-A and G-B run this step first. | A gate subagent, inside G-A and G-B. The remote Mac. | Minutes | A failed row stops G-A and G-B before a model run starts (R19). The issue that owns the row repairs it. |
| G-A | `make acceptance-m3-a` | T8: 5 tasks, 2 runs, in the 4 cells, and again in eager mode in the 2 Hermes cells (60 runs). T9: 2 runs in each cell, and the scripted baseline. On a scratch Chrome. | A gate subagent. The remote Mac. | 4 to 6 hours | A grid that stopped goes on in the same folder with `clientrun grid --resume`. A resume sets `stopped` to `null` when it starts, and a daemon that stayed is in `voids` and not in `faults` (R21). Three void tries of one cell and task with one `void_reason`: the step halts and asks the person, who answers "repair and go on" or "not possible" (R3). A chain row that fails: its chain issue halts and asks, and an accepted cause goes into the key `accepted` of the row. Then the gate subagent runs `clientrun grid --resume <list file>`: with no open run it starts no session, evaluates the rows again, and writes the key `rows` (R24). At most one rerun of the whole step, for a reason of the harness, in a new folder. |
| G-B | `make acceptance-m3-b` | The 4 cells for T23 (23 tasks) and the harder set (5 tasks), 1 run each, T25 (4 pair runs, each with a new scratch Chrome session), and the retry task (3 runs in each Hermes cell, R19). | A gate subagent. The remote Mac. | 10 hours or more | As G-A, with another data form for a chain row (R26): a row of CC4 or CC5 is a command in `test/acceptance/M3.md` and has no key `accepted`. A row that fails for a cause of a model: the step halts and asks, and the orchestrator writes the date and the cause into the column "Accepted cause" of the row in the section CC4 or CC5. No resume is needed for it. The table "T25" and the rows of CC5 read the hosted pair, and the lines of the Qwen pair do not fail the step. |
| G-R | No target of its own: `make gate-preflight`, `make acceptance-chrome`, `make acceptance-lifecycle`, `make acceptance-m2`, `make acceptance-m2-lifecycle`, `make acceptance-m22`, `make acceptance-m22-lifecycle` | The M1, M2.1, and M2.2 gates one more time, on the build with the final values of B6, before C1 starts (R14). It runs only when the diff of B6 touches `extension/src`. If B6 kept every value, the step is skipped with the words "no change". CC6 owns the step. | A gate subagent. The remote Mac. No client and no model. | About 75 minutes (the number of the M2.2 plan) | One rerun of a target for a reason of the harness. A row that fails for a changed value: CC6 halts and asks the person, and C1 does not start. |
| G-C | `make acceptance-m3-c` | T8 in the real profile, 1 run for each cell, on the release build. | The person, with the agent of C1. The remote Mac. | About 2 hours | A grid that stopped goes on with `--resume`. A failed version check or a broken rule of the real profile fails the step. The runner only reads the real audit file `~/Library/Application Support/lba/audit.jsonl`: a lost or changed line of it fails the step (R20). At most one rerun, with the person at the computer. |

`GATE_DRY_RUN=1` with each target starts no Chrome, no client, and no model call.

Rules for each step (2026-11-24):
- **One live run at a time (R7).** A gate step is one live turn on the remote Mac. No live criterion of an issue runs beside it. Section 7.2 has the rule.
- **A new folder for each step run (R6, R13).** Each run of ROWS, G-A, G-B, G-R, and G-C starts with a new, empty `LBA_GATE_OUT`: `~/lba-gate-evidence/m3/<step>-<UTC>/` on the remote Mac, with `<step>` one of `g-a`, `g-b`, `g-r`, and `g-c` (the rows of ROWS are in the folder of their step). The folder is outside the repository and outside `$TMPDIR`. The head of `test/acceptance/M3.md` has its absolute path, and the folders stay until C3 closes. A rerun of a step uses a new folder, and the old one stays as evidence. The live trial runs of an issue never use the folder of a gate step.
- **The pass rule reads data (R11).** The pass rule of G-A and of G-B reads the list files of the step folder and the records that they name, and not only the exit code of `make`. An accepted cause of a chain row and a "not possible" cell or task each have a data form: the key `accepted` of the row (G-A) or the column "Accepted cause" of the sections CC4 and CC5 of `test/acceptance/M3.md` (G-B, R26), and `skip` or `skip_tasks` of the cell table. Only the orchestrator writes the record and these two forms (R27).
- **The decision steps (R2).** After G-A, the orchestrator shows the T8 summary, the compare with the first bars of the spec, and the proposed bars to the person, and writes the answer (the decision `t8_pass_bars`) and the date into `test/acceptance/M3.md`. After G-B, the DECIDE step of B5 does the same for the four values and the T23 bars. B6 and C2 read the answers from that file.

### 7.4 Names that the issues share

The owner of a name is the draft that builds the thing. Each other draft uses the name as it is.

**Base, cells, and models**

| Name | Value | Owner draft |
|---|---|---|
| Code of record | `origin/project/12` at 059a030. The line numbers of each draft are from this commit. | A0 |
| Base branch | `m3`, cut from `main` when the work starts (D27) | plan 7.4 |
| Machine | Each draft that starts a client or a model runs on the remote Mac, where `/Users/cleo` exists (D13) | plan D13 |
| Cells | `hermes-qwen`, `hermes-sonnet`, `claude-qwen`, `claude-sonnet`, and the scripted cell `baseline`. Note of 2026-12-01 (answer of the person, #384): from step R2 on, the cell ids `hermes-qwen` and `claude-qwen` are `hermes-inkling` and `claude-inkling`, also in the `--cell` flags of the grid `RETRY` in the next row and in each later text of this plan that names a Qwen cell. The pair name of T25 comes from the id, so the dry-run line `SKIP T25 qwen: <cause>` of the table "Dry-run lines" is `SKIP T25 inkling: <cause>`. | plan 7.4, A5 |
| Cells of a grid | The cell `baseline` (client `probe`) runs only in a T9 grid. The grid `RETRY` is called with `--cell hermes-qwen --cell hermes-sonnet`. Each other grid covers each other cell with no `skip`. | A5, B4, B5 |
| Model ids | `Qwen3.8-27B-MLX-4bit`, `claude-sonnet-5-5`. They are the plan ids, and `model_asked` has them. The text that an endpoint serves is `served_expect` of the cell table. Note of 2026-12-01 (ruling of the person, #384): the id of the local model is `Inkling-2-Mini-oQ4e-mtp`, in place of `Qwen3.8-27B-MLX-4bit`. | plan 7.4, A5 |
| `mode` values | `eager`, `deferred` | plan 7.4 |
| Modes of a run | Each Hermes cell runs T8 in `deferred` (the run of record) and again in `eager`. Each other test runs only in the default mode of the client. | A5 (D10) |
| Run counts | T8: 2. T9: 2 (the cell `baseline`: 1). T23, HARD, T25: 1. RETRY: 3. | A5 (D22) |
| Screenshots | Off in every grid run. `screenshot` is not in the tool list of a run. | A5, B1 |
| Client name of a run | The cell name. Each client template passes `--client-name <cell>` in the arguments of `lba mcp`. For the real-profile run: `m3c-<cell>`. | A5, C1 |
| Hermes revision | `ae2a81c` (D20) | A1 |

**Files and folders in the repository**

| Name | Value | Owner draft |
|---|---|---|
| Base record | `test/acceptance/m3/base.md` | A0 |
| Base program | `test/gate/m3base/`, built to `test/gate/bin/m3base` | A0 |
| Spike record | `test/acceptance/m3/spikes.md`, with the sections `## Hermes` (A1) and `## Claude Code` (A2) | A1 |
| Spike fact ids | `H1` to `H16` (Hermes), `K1` to `K16` (Claude Code) | A1, A2 |
| Facts that other drafts cite | H3 and K8 (the client name that the client sends), H5 and K2 (the tool names), H6 and K10 (the modes), H7 (the daemon after a run), H8 and K9 (the T9 shapes), H10 and K6 (the tool time limits), K3 (the allowed tools pattern), K12 (the Qwen cell), H13 and K13 (the served model), H14 and K5 (the log lines of a call, a result, and the prompt size), K14 (the client home variable) | A1, A2 |
| New and extended facts (R3, R4, R5, R10) | H12 and K14: the smallest credential form that works with a new client home (a key variable for `pass_env`, or named files to copy). H13 and K13: the exact served model text, for `served_expect`. H14: the cap of 5,000 characters of the Hermes stream, with one result over 5,000 characters. H15 and K15 (new): the sampling settings, the output token limit, the context limit, and the thinking setting of one model request for each endpoint. H16 and K16 (new): where the full `tools` array of the first model request can be read, for each endpoint and mode. K6: the time limit of one tool call for one server (`MCP_TOOL_TIMEOUT` through `env`, or the `timeout` key of the server entry). H13 and K12 (R23): also the exact error text or code that each endpoint gives for a context limit or a memory limit, or "none met", for `limit_texts`. K12 has the results "possible" (one call) and "not possible"; the first real task in the Qwen cell, `t8-links`, is the first live run of #A5 (decision of 2026-11-25). | A1, A2 |
| T8 pages | `test/pages/m3/t8/` (9 pages; the report `page` values are `t8-<stem>`) | A3 |
| T23 pages | `test/pages/m3/t23/` (`page` values `t23-<stem>`) | B1 |
| Harder set pages | `test/pages/m3/hard/` (`page` values `hard-<stem>`) | B2 |
| Page report keys | `t` (the time in the page, in ms) and the report `dom` | B1 |
| Task files | `test/acceptance/m3/tasks/t8.json`, `t9.json` (A3), `t23.json` (B1), `hard.json` (B2), `t25.json` (B3), `retry.json` (B4) | A3 (the shape) |
| Rows with no model | `test/acceptance/m3/rows/`: `t8.json` (A3), `b1.json` (B1), `b2.json` (B2), `values.json` (CC6) | A3 |
| Chain rows of M-A | `test/acceptance/m3/chains/cc1.json`, `cc2.json`, `cc3.json` | A5 (the form), CC1, CC2, CC3 (the rows) |
| Cell table | `test/acceptance/m3/cells.json` | A5 |
| Client templates | `test/acceptance/m3/clients/hermes/`, `clients/claude/`, `clients/probe/`, each with `client.json` | A5 |
| Tee wrapper | `test/acceptance/m3/clients/lba-tee.sh`, harness only. It keeps a copy of the stdout of `lba mcp` as `lba-out.jsonl` in the run folder. Its variables are `LBA_BIN` and `LBA_OUT_LOG`. It is the source of `result_bytes` and of the `act` result fields, for the Hermes cells and for the Claude Code cells (R4). | A5 |
| Runner | `test/gate/clientrun/`, built by `make gate-tools` into `test/gate/bin/clientrun` | A5 |
| Counter | `test/gate/auditcount/` (the package) and `test/gate/auditcount/cmd/auditcount`, built to `test/gate/bin/auditcount` | A4 |
| Shared AX code | `test/gate/internal/axtree` (five functions of `test/gate/gaterun/ui.go`, moved with no change) | B3 |
| Size verb | `investigate clientsize --tools <file> --prefix <name prefix>` (`test/investigate/clientsize.go`) | A6 |
| Report | `test/acceptance/M3.md` | A7 |

**Task file (owner A3)**

| Name | Value | Owner draft |
|---|---|---|
| Task keys | `id`, `test`, `category`, `page`, `prompt`, `check`, `needs` | A3 |
| Optional task keys | `time_limit_s` (integer seconds; it replaces the limit of the cell) | A3 |
| Optional task keys of the runner, part 2 | `answers` (a list of `prompt`, `click`, `after_ms`, `times`), `tool_timeout_s` (integer seconds) | B3 |
| `test` values | `T8`, `T9`, `T23`, `HARD`, `T25`, `RETRY` | A3, A5 |
| `needs` entry | A tool name, or `act:<action>` | A3 |
| Check forms | `{"what": "report", "match", "count"}`, `{"what": "t9", "tool"}`, `{"what": "file", "path"}` | A3 |
| Reference names in a task | `$base`, `$port`, `$pages`, `$chrome_home` | A3 |
| T8 task ids | `t8-list`, `t8-table`, `t8-form`, `t8-search`, `t8-links` | A3 |
| T9 task ids and shapes | `t9-variant`, `t9-required`, `t9-type`. The order is `variant`, `required`, `type`. A cell uses the first shape that `spikes.md` marks as "reaches LBA". | A3 (the ids), A1 (the shapes) |
| T23 task ids | `t23-click-count`, `t23-click-double`, `t23-type-name`, `t23-type-editor`, `t23-hover-menu`, `t23-hover-plain`, `t23-drag-item`, `t23-scroll-box`, `t23-scroll-long`, `t23-keys-enter`, `t23-keys-chord`, `t23-dialog-confirm`, `t23-dialog-prompt`, `t23-file`, `t23-download`, `t23-tabs-two`, `t23-tabs-link`, `t23-frame-type`, `t23-frame-click`, `t23-clipboard`, `t23-canvas`, `t23-captcha-done`, `t23-captcha-away` (23 tasks) | B1 |
| Harder set task ids | `hard-list-button`, `hard-list-scroll`, `hard-modal`, `hard-date-grid`, `hard-date-native` | B2 |
| T25 task ids | `t25-actor`, `t25-other` | B3 |
| Retry task id | `retry-buy` | B4 |
| `answers` prompt kinds | `site`, `protected`, `download`, `handover` | B3 |

**Counter output (owner A4)**

| Name | Value | Owner draft |
|---|---|---|
| Command | `auditcount [--client <name>] <audit file>`; exit 0, 1 (a bad file), 2 (bad usage) | A4 |
| Output keys | `calls`, `ends`, `open`, `orphans`, `clients`, `codes`, `bad_args`, `repeated_failure`, `tools`, `loops`, `loops_unproven`, `repeats`, `loop_runs`, `t9` | A4 |
| `t9` block keys | `tool`, `prior_bad_args`, `signature`, `next`, `next_tool`, `next_code`, `next_proven` | A4 |
| Loop rule | D8, changed on 2026-11-24 (R18). A loop is a `repeated_failure` result, or three identical calls in sequence that each failed. `loops` counts the loops. `loops_unproven` counts the loops whose calls are identical only under the mask. `repeats` counts three identical calls in sequence that each passed: they are no loop. A repeat of `wait_for` with `until: user_done` is never a loop and never a repeat. | A4 |

**Runner (owner A5)**

| Name | Value | Owner draft |
|---|---|---|
| Verbs | `clientrun run --cell <cell> --task <id>`, `clientrun grid --test <T8\|T9\|T23\|HARD\|T25\|RETRY>`, `clientrun grid --resume <list file>`, `clientrun clean <out folder>` | A5 |
| Flags | `--cell`, `--task` (both can repeat for `grid`), `--mode eager\|deferred`, `--runs <n>`, `--out <dir>`, `--bin <dir>`, `--cells <file>`, `--dry-run`, `--resume <list file>` (it runs only the planned runs with no record of record) | A5 |
| Later verbs and flags | `clientrun cause <run folder>` (B3), `clientrun measure <run folder>...` (B4), `--real-profile` (C1) | B3, B4, C1 |
| Dry-run variable | `GATE_DRY_RUN=1` has the effect of `--dry-run` | A5 |
| Exit codes of `run` | 0 `pass`; 1 a chain fault, a harness failure, or `daemon_stayed`; 2 bad usage; 3 `fail` or `client_stopped`; 4 each other void run | A5 |
| Exit codes of `grid` | 0 each planned run has a record of record or a `skip`, no chain fault, and no chain row with `FAIL`; 1 else; 2 bad usage. The gate steps read the list file, and not this code. | A5 |
| Cell table keys | `id`, `client`, `model`, `served_expect` (the exact model text that the endpoint answers), `endpoint` (`omlx`, `hosted`, `none`), `time_limit_s` (900 for a Qwen cell, 300 for a Sonnet cell), `default_mode`, `t8_modes`, `t9_task`, `chrome`, `limit_texts`, `sampling`, `skip`, `skip_tasks` (an object from a task id to a cause) | A5 |
| `limit_texts` | A key of each cell: the list of the exact error texts or codes that the endpoint of the cell gives for a context limit or a memory limit (R23). An HTTP 4xx after a served answer is `fail` with `model_error` only when its error line has the text of an entry. An empty list: the match is HTTP 400 or 413 from the endpoint of the cell. | A5 (the values: H13, K12) |
| `sampling` keys | `temperature`, `top_p`, `top_k`, `max_tokens`, `context_limit`, `thinking`. `null` means that the client sends none. The report prints the object of each cell. | A5 (the values: H15, K15) |
| Client template keys | `argv`, `env`, `pass_env`, `files`, `modes`, `endpoints`, `version`, `stop`, `served`, `calls`, `tool_timeout` | A5 |
| Template references | `$prompt`, `$run`, `$home` (the client home, `$run/home`), `$work` (the working directory of the client, `$run/work`), `$lba`, `$root`, `$chrome_home`, `$bin`, `$cell`, `$model`, `$base`, `$limit_s`, `$tool_timeout_s`, `$tool_timeout_ms` | A5 |
| Working directory of a client | `$work`: a new empty folder `$run/work` for each run, outside every git repository, so that no `CLAUDE.md` and no `AGENTS.md` of a repository reaches the model (R1) | A5 |
| Run output folder | `$LBA_GATE_OUT/m3/<run_id>/`; `run_id` is `<UTC time>-<cell>-<task>-<mode>-r<n>` | A5 |
| Run folder files | `record.json`, `audit.jsonl`, `client.log`, `lba-out.jsonl`, `endpoint.log`, `server.log`, `lba-tee.sh`, `home/`, `work/` | A5 |
| Run folder files, later | `tools.json`, `answers.jsonl`, `groups.jsonl`, `audit-pair.jsonl`, `t25-verdict.json` (B3); `measures.json` (B4) | B3, B4 |
| Session files | `$LBA_GATE_OUT/m3/server.log`, `$LBA_GATE_OUT/m3/setup-audit.jsonl` (the audit lines of each session step that starts an `lba mcp`), `$LBA_GATE_OUT/m3/ext`, `$LBA_GATE_OUT/m3/session.json` (the pids of the live session, for the signal handler and for `clean`) | A5 |
| `session.json` keys | `out`, `started`, `ended`, `chrome_pid`, `server` (`pid`, `start`), `clients` (a list from the start, R22: one entry for a normal run and two for a pair run of T25, each with `pgid`, `pid`, `start`, `home`, `cell`). The signal handler and `clientrun clean` stop each client group of the list and run `stop` for each home. | A5, B3 |
| List file | `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json`, one for each `clientrun grid --test` call. Keys: `test`, `started`, `commit`, `stopped` (`null`, `daemon_stayed`, `signal`), `runs` (each with `cell`, `task`, `mode`, `n`, `record`, `voids`, `skip`), `rows` (each with `id`, `result`, `reason`), `faults` (each with `run`, `reason`). `stopped` is the state of the last call: `--resume` sets it to `null` when it starts, and sets it again only if it stops. `faults` holds only the two count faults, which no resume repairs. A daemon that stays is `stopped: daemon_stayed` and in `voids`, and not in `faults` (R21). | A5 |
| Resume | `clientrun grid --resume <list file>` runs only the planned runs with `record: null` and `skip: null`, and reads the cell table and the chain rows again. With no open run it starts no session: it evaluates the chain rows again and writes the key `rows` (R24). The gate subagent runs it after the orchestrator writes `accepted` into a chain row. | A5, A7 |
| Run of record | The one record of a planned run that is not void: the key `record` of its entry in the list file. Each table, rate, chain row, and gate condition reads only runs of record. | A5 |
| Evidence folder | `~/lba-gate-evidence/m3/<step>-<UTC>/` on the remote Mac, with `<step>` one of `g-a`, `g-b`, `g-r`, `g-c`. A new, empty one is the `LBA_GATE_OUT` of each gate step run. A trial run of an issue uses `~/lba-gate-evidence/m3/trial-<issue>-<UTC>/`. Kept until C3 closes. | A7 |
| Scratch Chrome between runs | The runner stops and starts the scratch Chrome after each run. A T25 pair run has a new session of its own. | A5, B3 |
| Tool size captures | `$LBA_GATE_OUT/m3/toolsize/<cell>-<mode>.json` | A6 |
| Audit file of a run | The runner moves `$LBA_TEST_ROOT/state/audit.jsonl` into the run folder as `audit.jsonl` after each run. Before each run it moves the lines of the session steps to `setup-audit.jsonl`. Both moves, and the check that the file does not exist before a run, hold only for a scratch session with `LBA_TEST_ROOT` set: the runner refuses to move or to remove an audit file outside `$LBA_TEST_ROOT` (R20). T25: the shared file is kept as `audit-pair.jsonl` and split by the key `client`. Real profile: a cut by `client` and `ts`. | A5, B3, C1 |
| `tools/list` helper | The one `tools/list` call of the runner for `tools.json`. It always runs the tagged `lba` in a temporary root of its own (`LBA_TEST_ROOT=<a new temporary folder>`, as `test/investigate/toolsize.go:155-177`), in a real run, in a dry run, and with `--real-profile`. It needs no move of an audit file. With `--real-profile`, the runner sends no `tools/list` call of its own to the release `lba` (R20). | B3, C1 |
| Real audit file | `~/Library/Application Support/lba/audit.jsonl`. The runner only reads it, for the cut of C1: it never moves it, cuts it in place, or removes it. The criterion of C1: the same inode, and each old line in the same order (a line count and a hash of the old part, before and after the grid), plus the new lines (R20). | C1, A5 |
| Stray daemon in the real profile | With `--real-profile`, the runner takes the live sockets before the client starts and fails only on a new socket whose process has `--client-name m3c-<cell>` | C1 |
| `record.json` keys | `run_id`, `cell`, `client`, `client_version`, `mode`, `model_asked`, `model_served`, `task`, `result`, `success`, `cause`, `void_reason`, `timed_out`, `calls`, `loops`, `bad_args`, `repeated_failure`, `fake_calls`, `client_stopped_calls`, `t9_next`, `endpoint_error`, `result_bytes`, `context_tokens`, `seconds` | A5 |
| `result` values | `pass`, `fail`, `void`, `client_stopped`. `success` is true only with `pass`. | A5 |
| `cause` values | `user_step`, `missing_action`, `model_error`, in this test order. Set only with `result: "fail"`. | B3 |
| `void_reason` values | `client_failed`, `endpoint_failed`, `chrome_failed`, `daemon_stayed`, `model_mismatch` | A5 |
| `t9_next` values | `none`, `changed`, `same` (the key `t9.next` of the counter) | A5, A4 |
| Served model | The source is fact H13 or K13. The first form is the `model` field of the response in `client.log`. The runner compares `model_served` with `served_expect` of the cell, as exact text. No source, or another text: `void` with `model_mismatch`. | A5, CC2 |
| Endpoint refusal | Down, or a refusal of the first request: `void` with `endpoint_failed`. An HTTP 4xx after a served answer whose error line matches an entry of `limit_texts` (a context or memory limit): `fail` with `model_error`, and the error line in `endpoint_error`. Each other HTTP 4xx after a served answer, for example 401 and 429: `void` with `endpoint_failed` (R23). | A5 |
| Void tests and the time limit | The void tests come before the time limit result (R23). A run at its time limit with no served model answer is `void` (`client_failed` with no model request, `endpoint_failed` else). A run whose Chrome stopped is `void` with `chrome_failed`. Each other run at the limit: the cause tests of B3, then `fail` with `model_error` and `timed_out: true`. | A5, B3 |
| Three void tries | The same cell and task void 3 times with one `void_reason`: the gate step halts and asks. "Not possible" goes into `skip` or `skip_tasks` of the cell table, with the date and the cause. | A7, B5 |
| Stray `lba mcp` | The run is `void` with `daemon_stayed`, and `clientrun grid` stops with a non-zero exit. The list file has `stopped: daemon_stayed` and the run id in `voids`, and no entry in `faults`. A resume runs the planned run again (R21). | A5 |
| Run lines | `RUN <run_id> <result> calls=<n> seconds=<n>`, `FAIL <run_id>: <reason>`, `VOID <cell> <task>: <void_reason>`, `SKIP <cell>: <cause>`, `SKIP <cell> <task>: <cause>`, `PASS <row id>`, `FAIL <row id>: <reason>`, `SKIP <row id>: <cause>`, `SKIP <row id>: accepted <date>: <cause>`, `CLEAN <what> <pid>` | A5 |
| Dry-run lines | `RUN <cell> <task> <mode> r<n>`, `CWD $run/work`, `ROW <row id>`, `ANSWER <task id> <prompt> <click> after_ms=<n> times=<n>` (A5); `NEEDS <task id> missing=<entries>`, `PAIR <actor cell> <other cell>`, `SKIP T25 qwen: <cause>` (B3) | A5, B3 |
| Cause line | `CAUSE <run_id> <cause or none> <reason>` | B3 |
| Chain row keys | `id`, `claim`, `test`, `cell`, `task`, `mode`, `need` (`one`, `each`), `expect` (`record`, `served`, `report`, `t9`, `min_calls`), and the optional `accepted` (`<date>: <cause>`, written only by the orchestrator: the row then prints `SKIP` in the place of `FAIL`). A grid evaluates only the rows inside its `--cell` and `--task` filter. | A5 |
| Chain row ids | `CC1-<cell>`, `CC2-<cell>`, `CC3-<cell>`, `CC3-baseline` | CC1, CC2, CC3 |
| T25 verdict keys | `pass`, `two_groups`, `two_clients`, `no_mixed_line`, `click_asked`, `enter_asked`, `download_held`, `download_cancelled`, `disconnected` | B3 |

**Measures (owner B4)**

| Name | Value | Owner draft |
|---|---|---|
| Keys in `record.json` | `result_bytes`, `context_tokens` (B4 fills them; A5 writes `null`). `result_bytes` is the sum of the byte length of the LBA text blocks in `lba-out.jsonl`. With no whole source it is `null` ("not measured"), never the sum of a cut log. | B4 |
| Tool time limit of a task | Hermes: `mcp_servers.lba.timeout`. Claude Code: the form that fact K6 proves, first `MCP_TOOL_TIMEOUT=$tool_timeout_ms` through `env`. | B3 |
| `act_results` keys | `count`, `median_bytes`, `max_bytes`, `max_items`, `cut` (the count of `act` results with `page_changed: true` that have `more_cursor`) | B4 |
| Keys in `measures.json` | `run_id`, `act_results`, `context_tokens_endpoint`, `acts_ok`, `acts_measured`, `page_changed_false`, `miss_during`, `miss_late`, `clicks_ok`, `clicks_measured`, `clicks_no_report`, `retry_class`, `retry_delay_ms` | B4 |
| `retry_class` values | `waited`, `joined`, `kept`, `asked_again`, `none` | B4 |
| UC18 | Measured only in gate step G-B | B4, B5 |

**Gate rows with `gaterun`**

| Name | Value | Owner draft |
|---|---|---|
| `gaterun run` flags | `--record <file name>` (default `M2.2.md`), `--evidence <folder name>` (default `m22`) | A3 |
| Rows record | `$LBA_GATE_OUT/M3-rows.md`, evidence in `$LBA_GATE_OUT/m3-rows/<row id>/` | A3 |
| Row ids | The five T8 reference rows and `T8-false-done` (A3); `B1-hover`, `B1-upload`, `B1-clipboard`, `B1-canvas` (B1); `B2-list`, `B2-list-pick`, `B2-list-scroll`, `B2-modal`, `B2-date-grid`, `B2-date-native` (B2); `M3-window-in`, `M3-window-out`, `M3-items`, `M3-pointer`, `M3-quiet` (CC6) | A3, B1, B2, CC6 |

**Make targets and gate steps**

| Name | Value | Owner draft |
|---|---|---|
| `make m3-base` | Gate step BASE | A0 |
| `make acceptance-m3-rows` | The rows of `test/acceptance/m3/rows/` with no model. The targets of G-A and G-B run it first. | A3 |
| `make acceptance-m3-a` | Gate step G-A: the grids `T8` and `T9` | A7 |
| `make acceptance-m3-b` | Gate step G-B: the grids `T23`, `HARD`, `T25`, and `RETRY` | B5 |
| `make acceptance-m3-c` | Gate step G-C: T8 in the real profile; the variable `M3C_TASKS` | C1 |
| Gate step G-R | No target of its own. `make gate-preflight`, `make acceptance-chrome`, `make acceptance-lifecycle`, `make acceptance-m2`, `make acceptance-m2-lifecycle`, `make acceptance-m22`, and `make acceptance-m22-lifecycle`, when the diff of B6 touches `extension/src`. Else "G-R: no change". | CC6 |
| Real-profile entry | `claude mcp add --scope user lba -- "$PWD/lba" mcp`, for the version check by hand (UC7). It is removed after the run with `claude mcp remove --scope user lba`. | C1 |
| No target | `acceptance-m3-values` does not exist. CC6 uses `acceptance-m3-rows`. | CC6 |
| Real-profile server address | `127.0.0.1:8765`, the default of `test/server`. Each scratch run uses `--addr 127.0.0.1:0`. | C1, A5 |

**Sections of `test/acceptance/M3.md`**

| Name | Value | Owner draft |
|---|---|---|
| The file and its first parts | The head text (with `served_expect` and `sampling` of each cell, and the absolute path of each evidence folder), the definitions, the T8 tables (with the columns "Loops", "Loops unproven", and "Repeats"), the T8 summary, the compare with the first pass bars, the proposed bars with the line "Answer of the person (the decision `t8_pass_bars`)", the T9 table, the chain table with the column "Accepted cause", the void list with the "not possible" lines, the gate steps of M-A, what a gate subagent needs | A7 |
| "Tool names and tool size" | One row for each cell and mode | A6 |
| "CC4 The cause of a failure" | Rows `CC4-file`, `CC4-captcha`, `CC4-captcha-audit`, `CC4-captcha-page`, `CC4-click`, `CC4-click-page`, `CC4-not-model`. The last column is "Accepted cause". | CC4 |
| "CC5 Two real clients (T25)" | Rows `CC5-pass`, `CC5-groups`, `CC5-tags`, `CC5-no-mix`, `CC5-click`, `CC5-no-press`, `CC5-download`, `CC5-no-file`, `CC5-disconnected`, `CC5-both-roles`. The last column is "Accepted cause". | CC5 |
| Column "Accepted cause" | The last column of the sections CC4 and CC5: the date and the cause of the answer of the person for a row that failed for a cause of a model. Only the orchestrator writes it. A row passes G-B with the expected output or with this cell (R26). It is the G-B form of the key `accepted` of a chain row of M-A, and the chain table of A7 has a column with the same name for that key. | CC4, CC5, B5 |
| "T23", "T23 failures", "Harder set", "T25", "Measured values", "Decisions on the values" | The M-B sections | B5 |
| "Value rows" | One line for each value row, and the part "G-R": one line for each of the seven targets, or "G-R: no change" | CC6 |
| "Real profile" | The table of gate step G-C, the lines of the steps of the person, the result of the version check, and the line count and the hash of the old part of the real audit file before and after the grid | C1 |
| "Client limits", "Deferred M2.1 features", "Scope for M4", and the column "Issue" | The findings | C3 |

**Labels and decision markers**

A marker stays only in the draft that uses the answer (R2). Each other draft names the decision in plain text, for example "the decision `t8_pass_bars`", with no marker syntax. The owner column names the one draft with the marker.

| Name | Value | Owner draft |
|---|---|---|
| Label | `m3-finding` | C3 |
| Finding title | `M3 finding: <one line>` | C3 |
| `{{decision:hermes_hosted_credential}}` | Only the provider name for Sonnet 5.5 through Hermes, `anthropic` or `openrouter` (D15, R16). The key is no answer: the person exports it by hand on the remote Mac in the variable that A1 names. A5 lists the variable in `pass_env`, and no record prints it. | A1 |
| `{{decision:t8_pass_bars}}` | The pass bars of T8, one for each cell. The person answers in the decision step after G-A, and the orchestrator writes the answer into `test/acceptance/M3.md` (A7). | C2 |
| `{{decision:t23_pass_bars}}` | The pass bars of T23. The person answers in the DECIDE step after G-B (B5). | C2 |
| `{{decision:real_profile_tasks}}` | The T8 tasks of the real-profile run | C1 |
| `{{decision:join_window_ms}}` | The final join window. The person answers in the DECIDE step after G-B (B5). | B6 |
| `{{decision:act_items}}` | The final `items` cap. As above. | B6 |
| `{{decision:pointer_timings}}` | The final pointer timings. As above. | B6 |
| `{{decision:quiet_period_ms}}` | The final quiet period. As above. | B6 |
| No other marker | Each other value is a fact of `spikes.md` (a fact id) or of the record of a run. The hosted credential of Claude Code has no marker: fact K14 names its form. | all |

## 8. Phase 5.5 outcome (2026-11-24)

The second-pass review ran its eleven checks over the 23 drafts. It gave 67 findings. The verifiers refuted 26, and 41 were kept: 3 blockers, 36 to fix, and 2 to defer. `docs/M3_REVIEW_NOTES.md` has each finding (F1 to F41) with its place and its fix. The person approved each finding and each fix on 2026-11-24, with the rulings below where a finding gave a choice. The drafts and this plan have the fixes.

| ID | Findings | Ruling |
|---|---|---|
| R1 | F2 | Each run starts the client with its working directory in a new empty folder `$run/work`, outside every git repository. A5 owns the reference `$work`, the line in the dry run, and the criterion that the first model request has no line of the repository `CLAUDE.md` or `AGENTS.md`. |
| R2 | F16 | A `{{decision:...}}` marker stays only in the issue that uses the answer: the four value markers in B6, both bar markers in C2, `real_profile_tasks` in C1, `hermes_hosted_credential` in A1. A7 gets a decision step after G-A, and the orchestrator writes each answer and its date into `test/acceptance/M3.md`. |
| R3 | F19 | An endpoint refusal (HTTP 4xx for a context or memory limit) after a served answer is `fail` with `model_error`, and the record keeps the error line. `void` with `endpoint_failed` stays for an endpoint that is down or that refuses the first request. Three void tries of one cell and task with one `void_reason`: the step halts and asks, and the person can record "not possible". #A5 runs `t8-links` in the Qwen cell as its first live run (moved from #A2 on 2026-11-25). |
| R4 | F1, F35 | `result_bytes` and the `act` result fields come from a copy of the stdout of `lba mcp` that a tee wrapper of the client template makes (harness only, A5), for each cell. The size is that of the LBA text block. With no whole source the value is `null`, never the cut sum. H14 records the cap of 5,000 characters of the Hermes stream. |
| R5 | F4, F25, F32 | `cells.json` gets `served_expect` for each cell: the exact model text that the endpoint answers (H13, K13). The void rule and the CC2 rows compare `model_served` with it. `model_asked` stays the plan id. Each `jq` filter selects by `cell`, a new key of `record.json`. |
| R6 | F5, F11, F20, F27, F41 | Each `clientrun grid` call writes one list file `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json` with the planned runs, the run of record of each, and the void tries. `--resume <list file>` runs only the planned runs with no record of record. Each gate step run starts with a new, empty `LBA_GATE_OUT`. The chain commands and the report steps read the runs of record from the list file. |
| R7 | F22, F40 | One live run on the remote Mac at a time, also for the live criteria of an issue. The orchestrator gives the turn. The code and the dry-run criteria of a wave still run in parallel. |
| R8 | F21, F26, F34 | A5 moves the audit lines of each session step that starts an `lba mcp` to `setup-audit.jsonl` before each run. The runner stops and starts the scratch Chrome after each run, because an ended client leaves its tabs in a `disconnected` group that no new daemon takes. B3 makes one new scratch Chrome session for each T25 pair run. |
| R9 | F17, F23, F28, F30 | C1 has the exact steps by hand (build, register, load or reload the card, restart Chrome, a version check), the entry `claude mcp add --scope user lba -- "$PWD/lba" mcp` for UC7 with its removal, and a daemon check for `--real-profile` that fails only on a new socket of a process with `--client-name m3c-<cell>`. |
| R10 | F3, F7, F15, F31 | New or extended spike facts, each with an id (section 7.4): the sampling settings, the output token limit, the context limit, and the thinking setting (H15, K15); the smallest credential form with a new client home (H12, K14); where the full `tools` array can be read (H16, K16); the time limit of one tool call for Claude Code (K6). `cells.json` holds `sampling`, and the report prints it. |
| R11 | F8, F9, F10, F12, F13, F14, F33, F38 | Each fix as written. A grid evaluates only the chain rows inside its filter. The cell `baseline` runs only in a T9 grid, and RETRY gets two `--cell` flags. `act_results` gets `cut`. C3 reads the table of A6. The combined criterion leaves A2. The `ANSWER` line gets `times=<n>`. The client rows of CC3 drop `repeated_failure: 1`. The pass rule of G-A and G-B reads the list file and the records, and an accepted cause has the data form `accepted`. |
| R12 | F36 | B3 is blocked by B1. The waves are 13: 6 is B1, B2; 7 is B3; 8 is B4, CC4, CC5; 9 is B5; 10 is B6; 11 is CC6; 12 is C1; 13 is C2, C3. |
| R13 | F6, F29 | A7 names one durable evidence folder on the remote Mac for the gate steps, `~/lba-gate-evidence/m3/<step>-<UTC>/`, writes its path into the head of `M3.md`, and keeps it until C3 closes. A5 gets a signal handler (SIGINT, SIGTERM) and `$LBA_GATE_OUT/m3/session.json`, so that a later start can clean a crashed session. |
| R14 | F39 | New gate step G-R (section 7.3, CC6): when the diff of B6 touches `extension/src`, a gate subagent runs the M1, M2.1, and M2.2 gates again on the new build before C1 starts. If B6 kept every value, G-R is skipped with the words "no change". |
| R15 | F37 | A0 drops the check for a `SEED` line in the M2.2 record and still checks the verb `gaterun seed` with its flags. A5 proves the seed in its first live run. TBD-4 closes in A5. |
| R16 | F18 | The answer to `hermes_hosted_credential` is only the provider name. The person exports the key by hand in the variable that A1 names. The key never goes into GitHub, a PR, a kept log, or a file of the repository. |
| R17 | F24 | `CC4-not-model` and the B5 criterion for `t23-captcha-away` hold for the Sonnet cells. A Qwen row can read `user_step` or `model_error`. |
| R18 | D8 | D8 changed: a loop is a `repeated_failure` result, or three identical calls in sequence that each failed. Three identical calls that each passed are `repeats`. A4 owns `loops`, `loops_unproven`, and `repeats`. |
| R19 | confirmed | T23 has 23 tasks. A failed row of step ROWS stops G-A and G-B. The retry task runs inside G-B, 3 runs in each Hermes cell. |

The two findings to defer (F15, F41) are fixed by R10 and R6.

Names that the rulings add and that no ruling spelled (section 7.4 has each): the verb `clientrun clean`, the tee wrapper `lba-tee.sh` with `lba-out.jsonl`, the cell keys `sampling` and `skip_tasks`, the record key `endpoint_error`, the chain row keys `expect.served` and `accepted`, and the list file key `faults`.

### Second run (2026-11-25)

The checks 6, 7, and 11 ran one more time on the filed issues after the fix pass. 10 findings stayed, 7 were refuted, and 1 is a blocker (F42 to F51 in `docs/M3_REVIEW_NOTES.md`); F49 repeats F43, and F50 repeats F47. The person approved each fix on 2026-11-25.

| ID | Findings | Ruling |
|---|---|---|
| R20 | F42 | The `tools/list` helper of B3 always runs the tagged `lba` in a temporary root of its own, in a real run, in a dry run, and with `--real-profile`. The audit moves and the check "must not exist" of A5 hold only for a scratch session with `LBA_TEST_ROOT` set, and the real audit file is read only: C1 proves it with a line count and a hash of the old part. |
| R21 | F43, F49 | `--resume` sets `stopped` to `null` when it starts and sets it again only if it stops. A daemon that stays is `stopped: daemon_stayed` and in `voids`, and `faults` keeps only the count faults that no resume repairs. The pass conditions of A7 and B5 agree with this. |
| R22 | F44 | `session.json` has a list `clients` from the start: one entry for a normal run and two for a pair run. The signal handler and `clientrun clean` stop both client groups and run `stop` for both client homes. |
| R23 | F45 | The void tests come before the time limit result. Each HTTP 4xx after a served answer that matches no recorded text for a context limit or a memory limit is `void` with `endpoint_failed`. H13 and K12 record the texts, and `limit_texts` of `cells.json` holds them. |
| R24 | F46 | After the orchestrator writes `accepted` into a chain row, the gate subagent runs `clientrun grid --resume <list file>` in the step folder. A resume with no open run starts no session, evaluates the rows again, and writes `rows`. |
| R25 | F47, F50 | C1 serves UC7 and proves it: the entry of `claude mcp add` in the real profile, and one call through it. The UC7 rows of the epic (registry and gate criteria) get C1 and G-C. |
| R26 | F48 | G-B has the same halt-and-ask as G-A. The sections CC4 and CC5 of `test/acceptance/M3.md` get the column "Accepted cause", and a row passes with the expected output or with an accepted cause. The table "T25" reads the hosted pair, and the lines of the Qwen pair do not fail the step. |
| R27 | F51 | In B5, the gate subagent gives the numbers, and the orchestrator writes them into the cells. The orchestrator is the only writer of the record. |

Names that these rulings add (section 7.4 has each): the list `clients` of `session.json` (in the place of `client`), the cell key `limit_texts`, and the column "Accepted cause" of the sections CC4 and CC5.

## 9. Filed on GitHub (2026-11-25)

The person approved the bodies on 2026-11-25 ("all approved"), with five more decisions: the first real task of the Qwen cell moves from A2 to A5; in C1 the entry of `claude mcp add` is for the check by hand only; the orchestrator edits `cells.json` after a "not possible" answer; the names that the fix step made stay; the hosted credential of Claude Code has no decision marker.

Epic: [#371](https://github.com/cleotev/browser_agent/issues/371). The board [P13](https://github.com/users/cleotev/projects/13) holds the 24 items, with the Priority field (P0: A0 and the epic, P1: waves 2 to 11, P2: waves 12 and 13). Each issue is assigned to the person and is a sub-issue of the epic. The issues on GitHub are the current copy of the drafts. The epic has the gate criteria table (T8, T9, T23, T25, and UC1 to UC23) with `approval: person`, and the decisions comment with the eight decisions.

#366 is a second copy of B6 from a retry after a GitHub server error. It is closed as "not planned".

| Draft | Issue |
|---|---|
| A0 | #347 |
| A1 | #348 |
| A2 | #349 |
| A3 | #350 |
| A4 | #351 |
| A5 | #352 |
| A6 | #353 |
| CC1 | #354 |
| CC2 | #355 |
| CC3 | #356 |
| A7 | #357 |
| B1 | #358 |
| B2 | #359 |
| B3 | #360 |
| B4 | #361 |
| CC4 | #362 |
| CC5 | #363 |
| B5 | #364 |
| B6 | #365 |
| CC6 | #367 |
| C1 | #368 |
| C2 | #369 |
| C3 | #370 |
| E | #371 |

No branch `m3` exists yet (D27). Until it exists, the links to `blob/m3/` in the issues do not open. The plan files are on the branch `m3-plan`.

## 10. Approval (2026-11-25)

Sign-off page v1: [LBA M3 Sign-off](https://claude.ai/artifact/7ub29XkrJyxq2Yd9TazCfF), published on 2026-11-25. The page is private. The epic #371 has the link and the comment `<!-- plan-approved -->`.

The person wrote "approved" on 2026-11-25 to the page and to the recommendation of each of its seven questions:

| Question | Answer |
|---|---|
| Q1 `approval` of each gate report | `person` |
| Q2 `merge_policy` | `auto` |
| Q3 `--merge-rollup` | Off. The person merges `project/13` into `m3`, and `m3` into `main`. |
| Q4 The plan files | Committed on the branch `m3-plan`, cut from `main`, and pushed. |
| Q5 The cost of the runs | Accepted: 14 hours or more of the remote Mac for G-A and G-B (not measured), and the hosted model in two cells, with no cost number. |
| Q6 A second check after the fixes | The review checks 6, 7, and 11 ran one more time on the filed issues. Section 11 has the result. |
| Q7 The result `void` | Kept. |

## 11. Second check and sign-off page v2 (2026-11-25)

The second check (Q6) ran the review checks 6, 7, and 11 on the filed issues. It found 8 new faults, 1 of them a blocker (F42: the runner could move and remove the real audit log of the person). Section 8 has the rulings R20 to R27, and `docs/M3_REVIEW_NOTES.md` has the findings F42 to F51.

The person saw the eight faults and their fixes in the chat and wrote "apply to m3 plan". The fixes are in the issues on GitHub (each body was read back and equals the local text), in the epic #371 (the UC7 rows now name #368 and G-C), and in the plan files on the branch `m3-plan`. Sign-off page v2 has the same URL. The epic has a new sign-off comment and a new `<!-- plan-approved -->` comment for v2.

No check ran on these eight fixes. The body of #352 (A5) has 65,553 bytes, near the limit of GitHub for an issue body (65,536 characters). A later change to it must make it shorter, or move text to the plan.

## 12. Next step

`project-orc` starts only after M2.2 is complete: `origin/project/12` is merged into `main`, the epic [#276](https://github.com/cleotev/browser_agent/issues/276) is closed, and `test/acceptance/M2.2.md` has a run of record. Then the branch `m3` is cut from `main`, and the branch `m3-plan` is merged into it. Start `/project-orc 13` on the remote Mac, with the base-branch override `browser_agent=m3` and with no `--merge-rollup`.

The decision `hermes_hosted_credential` has its answer on the epic: `openrouter` (2026-11-25).
